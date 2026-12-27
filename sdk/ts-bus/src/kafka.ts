/**
 * The Kafka carrier (kafkajs, an optional peer: only this entry loads it).
 *
 * Kafka topic: the first two parts of the name. Key: the subject. Value: the
 * CloudEvents document. Delivery is at least once: the offset is committed
 * after the handler succeeds.
 */
import { X509Certificate } from "node:crypto";
import { readFileSync } from "node:fs";
import type { ConnectionOptions } from "node:tls";
import {
  Kafka,
  logLevel,
  Partitioners,
  type Admin,
  type Consumer,
  type ConsumerGroupJoinEvent,
  type EachMessagePayload,
  type Producer,
  type RetryOptions,
  type SASLOptions,
} from "kafkajs";

import { BusClosedError, type Bus, type ReportHandler, type Subscription, type SubscriptionState } from "./bus";
import {
  backoff,
  deliver,
  encodeForPublish,
  errorSummary,
  duration,
  publishError,
  reporter,
  resolveSubscription,
  routeOf,
  type About,
  type Emit,
  type Sub,
} from "./delivery";

export interface KafkaConnection {
  brokers: string[];
  ssl?: boolean | ConnectionOptions;
  sasl?: SASLOptions;
}

export interface KafkaBusOptions extends KafkaConnection {
  clientId?: string;
  /** kafkajs's own retries within one connect or request. */
  retry?: RetryOptions;
  /** How long a silent member keeps its partitions. Default 30 s. */
  sessionTimeoutMs?: number;
  /** How long close() waits for running handlers. Default 30 s. */
  closeTimeoutMs?: number;
  onReport?: ReportHandler;
}

const MECHANISMS = { "PLAIN": "plain", "SCRAM-SHA-256": "scram-sha-256", "SCRAM-SHA-512": "scram-sha-512" } as const;

/**
 * Reads KAFKA_BROKERS, KAFKA_TLS, KAFKA_TLS_CA_FILE, KAFKA_SASL_MECHANISM,
 * KAFKA_SASL_USERNAME and KAFKA_SASL_PASSWORD. Errors name the variable and
 * never its value.
 */
export function kafkaConfigFromEnv(env: Record<string, string | undefined> = process.env): KafkaConnection {
  const get = (name: string): string => env[name]?.trim() ?? "";
  const fail = (message: string): never => {
    throw new Error(`kafka bus: ${message}`);
  };
  const brokers = get("KAFKA_BROKERS")
    .split(",")
    .map((b) => b.trim())
    .filter(Boolean);
  if (brokers.length === 0) fail("KAFKA_BROKERS is not set");

  const tls = get("KAFKA_TLS").toLowerCase();
  if (!["", "true", "false", "1", "0"].includes(tls)) fail("KAFKA_TLS: want true or false");
  const caFile = get("KAFKA_TLS_CA_FILE");
  const useTls = tls === "true" || tls === "1";
  if (caFile && !useTls) fail("KAFKA_TLS_CA_FILE is set but KAFKA_TLS is not true");
  const config: KafkaConnection = { brokers, ssl: useTls ? { rejectUnauthorized: true } : false };
  if (caFile) {
    let pem = "";
    try {
      pem = readFileSync(caFile, "utf8");
    } catch (error) {
      fail(`KAFKA_TLS_CA_FILE cannot be read (${errorSummary(error).errorCode ?? "error"})`);
    }
    try {
      new X509Certificate(pem);
    } catch {
      fail("KAFKA_TLS_CA_FILE holds no PEM certificate");
    }
    config.ssl = { ca: [pem], rejectUnauthorized: true };
  }

  const mechanism = get("KAFKA_SASL_MECHANISM").toUpperCase();
  const username = get("KAFKA_SASL_USERNAME");
  // Not trimmed: a password may end in a space.
  const password = env.KAFKA_SASL_PASSWORD ?? "";
  const known = Object.keys(MECHANISMS).join(", ");
  if (!mechanism) {
    if (username || password) fail(`a SASL login needs KAFKA_SASL_MECHANISM (one of ${known})`);
    return config;
  }
  if (!Object.hasOwn(MECHANISMS, mechanism)) fail(`KAFKA_SASL_MECHANISM: want one of ${known}`);
  if (!username) fail("KAFKA_SASL_MECHANISM needs KAFKA_SASL_USERNAME");
  if (!password) fail("KAFKA_SASL_MECHANISM needs KAFKA_SASL_PASSWORD");
  config.sasl = {
    mechanism: MECHANISMS[mechanism as keyof typeof MECHANISMS],
    username,
    password,
  } as SASLOptions;
  return config;
}

interface Settings {
  kafka: Kafka;
  retry: RetryOptions;
  sessionTimeout: number;
  closeTimeout: number;
  emit: Emit;
}

/** A handler at work on the event at `offset`. */
interface Run {
  offset: string;
  done: Promise<void>;
  about?: About;
  /** Running past `slowAfterMs`: out of the fetch loop, its partition paused. */
  detached: boolean;
  /** Left running at close: nothing is committed for it. */
  abandoned: boolean;
  detach(): void;
}

/** A failed event; `timer` is set while its partition waits. */
interface Retry {
  offset: string;
  attempt: number;
  timer?: NodeJS.Timeout;
}

// How long a member waits for the leader to fix positions before doing it.
const LEADER_WAIT_MS = 10_000;

/** One subscription: a consumer, rebuilt whenever it dies. */
class KafkaSubscription implements Subscription {
  state: SubscriptionState = "starting";
  readonly ready: Promise<void>;
  private joined!: () => void;
  private unjoined!: (error: Error) => void;
  private consumer?: Consumer;
  private admin?: Admin;
  private stopping = false;
  /** Ends whatever the supervisor is waiting for. */
  private wake = (): void => {};
  /** Counts joins, so that work for an earlier one gives up. */
  private epoch = 0;
  private assigned = new Set<number>();
  /** "latest" partitions whose start position is not yet committed. */
  private readonly unpositioned = new Set<number>();
  private readonly runs = new Map<number, Run>();
  private readonly retries = new Map<number, Retry>();
  private handling: Promise<unknown> = Promise.resolve();
  private failures = 0;
  private readonly finished: Promise<void>;

  constructor(
    private readonly settings: Settings,
    private readonly sub: Sub,
    private readonly topic: string,
    private readonly onClosed: () => void,
  ) {
    this.ready = new Promise<void>((resolve, reject) => {
      this.joined = resolve;
      this.unjoined = reject;
    });
    this.ready.catch(() => {}); // nobody has to wait for it
    this.finished = this.supervise();
  }

  close(): Promise<void> {
    return this.end("closed");
  }

  private end(state: "stopped" | "closed"): Promise<void> {
    if (!this.stopping) {
      this.stopping = true;
      this.state = state;
      this.wake();
    }
    return this.finished;
  }

  private report(error: unknown, more: object = {}): void {
    this.settings.emit({
      kind: "carrier_error",
      group: this.sub.group,
      carrierTopic: this.topic,
      ...more,
      ...errorSummary(error),
    });
  }

  private async supervise(): Promise<void> {
    while (!this.stopping) {
      const consumer = this.build();
      this.consumer = consumer;
      let starting!: Promise<void>;
      const error = await new Promise<unknown>((resolve) => {
        this.wake = () => resolve(undefined);
        consumer.on(consumer.events.CRASH, (event) => resolve(event.payload.error));
        consumer.on(consumer.events.GROUP_JOIN, (event) => this.join(event));
        starting = this.start(consumer);
        starting.catch(resolve);
      });
      this.epoch++;
      if (!this.stopping) {
        this.state = "starting";
        this.failures++;
        this.report(error, { action: "retry", retryInMs: this.backoff() });
        // A handler and its commit first: disconnecting loses the commit.
        await this.handling.catch(() => {});
      }
      if (this.stopping) await this.drain();
      for (const retry of this.retries.values()) {
        clearTimeout(retry.timer);
        retry.timer = undefined;
      }
      this.consumer = undefined;
      await consumer.disconnect().catch(() => {});
      // A connect still under way must not outlive the subscription.
      void starting.then(() => consumer.disconnect()).catch(() => {});
      if (!this.stopping) await this.sleep(this.backoff());
    }
    // Closed between two consumers: handlers may still be running.
    await this.drain();
    await this.admin?.disconnect().catch(() => {});
    this.unjoined(new BusClosedError());
    this.onClosed();
  }

  /** Waits for running handlers, and reports those it leaves running. */
  private async drain(): Promise<void> {
    if (this.runs.size === 0) return;
    let timer: NodeJS.Timeout | undefined;
    await Promise.race([
      Promise.allSettled([...this.runs.values()].map((run) => run.done)),
      new Promise<void>((resolve) => (timer = setTimeout(resolve, this.settings.closeTimeout))),
    ]);
    clearTimeout(timer);
    for (const [partition, run] of this.runs) {
      run.abandoned = true;
      this.settings.emit({
        kind: "abandoned",
        group: this.sub.group,
        carrierTopic: this.topic,
        partition,
        offset: run.offset,
        ...run.about,
      });
      run.detach();
    }
    this.runs.clear();
  }

  private backoff(): number {
    return backoff(this.failures, this.sub.initialMs, this.sub.maxMs);
  }

  private sleep(ms: number): Promise<void> {
    return new Promise((resolve) => {
      const timer = setTimeout(resolve, ms);
      this.wake = () => {
        clearTimeout(timer);
        resolve();
      };
    });
  }

  private build(): Consumer {
    const { kafka, retry, sessionTimeout } = this.settings;
    return kafka.consumer({
      groupId: this.sub.group,
      sessionTimeout,
      // Longer than a handler stays in the fetch loop.
      rebalanceTimeout: Math.max(60_000, this.sub.slowAfterMs + 30_000),
      heartbeatInterval: Math.min(3000, Math.floor(sessionTimeout / 3)),
      allowAutoTopicCreation: false,
      // One way back from a crash: ours.
      retry: { ...retry, restartOnFailure: async () => false },
    });
  }

  private async start(consumer: Consumer): Promise<void> {
    await consumer.connect();
    if (this.stopping) return;
    await consumer.subscribe({ topics: [this.topic], fromBeginning: this.sub.start === "earliest" });
    if (this.stopping) return;
    await consumer.run({
      autoCommit: false,
      partitionsConsumedConcurrently: 1,
      eachMessage: (payload) => {
        const handling = this.receive(payload);
        this.handling = handling;
        return handling;
      },
    });
  }

  /** Whether the partition must not be fetched from. */
  private held(partition: number): boolean {
    return (
      this.unpositioned.has(partition) ||
      this.runs.get(partition)?.detached === true ||
      this.retries.get(partition)?.timer !== undefined
    );
  }

  /** Pauses or resumes the partition, and moves it if told where. */
  private steer(partition: number, offset?: string): void {
    const partitions = [{ topic: this.topic, partitions: [partition] }];
    try {
      if (offset !== undefined) this.consumer?.seek({ topic: this.topic, partition, offset });
      if (this.held(partition)) this.consumer?.pause(partitions);
      else this.consumer?.resume(partitions);
    } catch {
      // The consumer is going away; the next one starts from the commit.
    }
  }

  // Called before the first fetch of a join: what is paused here stays unread.
  private join({ payload }: ConsumerGroupJoinEvent): void {
    if (this.stopping) return;
    const epoch = ++this.epoch;
    this.assigned = new Set(payload.memberAssignment[this.topic] ?? []);
    this.unpositioned.clear();
    if (this.sub.start === "latest") for (const p of this.assigned) this.unpositioned.add(p);
    for (const p of this.assigned) this.steer(p);
    if (this.unpositioned.size === 0) this.running();
    else void this.position(epoch, payload.isLeader);
  }

  private running(): void {
    this.failures = 0;
    this.state = "running";
    this.joined();
  }

  /**
   * Commits where a "latest" group starts, before anything is read: what it
   * is handed afterwards is then never skipped. The leader does it for every
   * partition: at the end for a new group, at the start for a partition added
   * since.
   */
  private async position(epoch: number, leader: boolean): Promise<void> {
    const deadline = Date.now() + LEADER_WAIT_MS;
    const { kafka } = this.settings;
    let failed = 0;
    while (epoch === this.epoch && !this.stopping) {
      // Waiting for the leader is quick; a fault that lasts is not hammered.
      let pause = 200;
      try {
        if (!this.admin) {
          const admin = kafka.admin({ retry: this.settings.retry });
          await admin.connect();
          // Closed meanwhile: nothing else would disconnect it.
          if (this.stopping) return await admin.disconnect();
          this.admin = admin;
        }
        const [offsets] = await this.admin.fetchOffsets({ groupId: this.sub.group, topics: [this.topic] });
        const all = offsets!.partitions;
        const missing = all.filter((p) => p.offset === "-1");
        const mine = all.filter((p) => this.unpositioned.has(p.partition));
        if (epoch !== this.epoch || this.stopping) return;
        if (mine.every((p) => p.offset !== "-1") && (!leader || missing.length === 0)) {
          for (const { partition, offset } of mine) {
            this.unpositioned.delete(partition);
            this.steer(partition, offset);
          }
          this.running();
          return;
        }
        if (leader || Date.now() > deadline) {
          const ends = await this.admin.fetchTopicOffsets(this.topic);
          const fresh = missing.length === all.length;
          // Read back above: a commit can be dropped without an error.
          await this.consumer?.commitOffsets(
            missing.map(({ partition }) => {
              const end = ends.find((e) => e.partition === partition)!;
              return { topic: this.topic, partition, offset: fresh ? end.high : end.low };
            }),
          );
        }
      } catch (error) {
        pause = backoff(++failed, this.sub.initialMs, this.sub.maxMs);
        this.report(error, { action: "retry", retryInMs: pause });
      }
      // Not what keeps a closed process alive.
      await new Promise((resolve) => setTimeout(resolve, pause).unref());
    }
  }

  private async receive({ partition, message, heartbeat }: EachMessagePayload): Promise<void> {
    if (this.stopping) return; // neither handled nor committed
    let detach!: () => void;
    const detached = new Promise<void>((resolve) => (detach = resolve));
    const run: Run = { offset: message.offset, done: Promise.resolve(), detached: false, abandoned: false, detach };
    this.runs.set(partition, run);
    // Heartbeats while the fetch loop waits for the handler.
    const beat = setInterval(() => void heartbeat().catch(() => {}), 1000);
    try {
      run.done = this.handle(partition, message.value, run);
      await Promise.race([run.done, detached]);
    } finally {
      clearInterval(beat);
    }
    if (this.runs.get(partition) === run) {
      run.detached = true;
      this.steer(partition);
    }
  }

  private async handle(partition: number, value: Buffer | null, run: Run): Promise<void> {
    const { offset } = run;
    const retry = this.retries.get(partition);
    const attempt = retry?.offset === offset ? retry.attempt + 1 : 1;
    const at = { carrierTopic: this.topic, partition, offset };
    const outcome = await deliver(this.sub, value, attempt, at, this.settings.emit, {
      handling: (about) => (run.about = about),
      slow: run.detach,
    });
    if (run.abandoned) return;
    if (outcome.kind === "stop") {
      this.runs.delete(partition);
      void this.end("stopped");
    } else if (outcome.kind === "retry") {
      // Back to the same offset, and no fetching it until the pause is over.
      const next: Retry = { offset, attempt };
      next.timer = setTimeout(() => {
        next.timer = undefined;
        this.steer(partition);
      }, outcome.delayMs);
      this.retries.set(partition, next);
      this.runs.delete(partition);
      this.steer(partition, offset);
    } else {
      this.retries.delete(partition);
      const next = (BigInt(offset) + 1n).toString();
      try {
        // A partition given away meanwhile is its new member's to commit.
        if (this.assigned.has(partition)) {
          await this.consumer?.commitOffsets([{ topic: this.topic, partition, offset: next }]);
        }
      } catch (error) {
        this.report(error, { partition, offset });
        // kafkajs rejoins and gives the event again.
        if (!run.detached) throw error;
      } finally {
        this.runs.delete(partition);
        if (run.detached) this.steer(partition, next);
      }
    }
  }
}

/** A producer for one topic: a topic gone bad does not reach the others. */
interface Sender {
  producer: Producer;
  connected?: Promise<void>;
  uses: number;
  failed: boolean;
}

export function createKafkaBus(options: KafkaBusOptions): Bus {
  const retry = options.retry ?? {};
  const kafka = new Kafka({
    brokers: options.brokers,
    ssl: options.ssl,
    sasl: options.sasl,
    clientId: options.clientId ?? "kit-bus",
    retry,
    // kafkajs logs error texts, and KAFKAJS_LOG_LEVEL overrides a level.
    logLevel: logLevel.NOTHING,
    logCreator: () => () => {},
  });
  const settings: Settings = {
    kafka,
    retry,
    sessionTimeout: options.sessionTimeoutMs ?? 30_000,
    closeTimeout: duration(options.closeTimeoutMs ?? 30_000, "closeTimeoutMs"),
    emit: reporter(options.onReport),
  };
  const senders = new Map<string, Sender>();
  const subscriptions = new Map<KafkaSubscription, Sub>();
  const publishing = new Set<Promise<void>>();
  let closing = false;
  let done = false;
  let closed: Promise<void> | undefined;

  const sender = (topic: string): Sender => {
    let found = senders.get(topic);
    if (!found) {
      const producer = kafka.producer({
        allowAutoTopicCreation: false,
        createPartitioner: Partitioners.DefaultPartitioner,
      });
      found = { producer, uses: 0, failed: false };
      senders.set(topic, found);
    }
    return found;
  };

  const send = async (topic: string, key: string | null, value: string): Promise<void> => {
    const used = sender(topic);
    used.uses++;
    try {
      used.connected ??= used.producer.connect();
      await used.connected;
      await used.producer.send({
        topic,
        acks: -1,
        messages: [{ key, value, headers: { "content-type": "application/cloudevents+json; charset=utf-8" } }],
      });
    } catch (error) {
      // What a producer keeps after a failure is not to be trusted: the next
      // publish gets a new one.
      used.failed = true;
      if (senders.get(topic) === used) senders.delete(topic);
      throw publishError(topic, error);
    } finally {
      // Not before the other sends on it are over.
      if (--used.uses === 0 && used.failed) void used.producer.disconnect().catch(() => {});
    }
  };

  return {
    async publish(event) {
      if (done) throw new BusClosedError();
      const value = encodeForPublish(event);
      const sending = send(routeOf(event.topic), event.subject || null, value);
      publishing.add(sending);
      try {
        await sending;
      } finally {
        publishing.delete(sending);
      }
    },

    async subscribe(pattern, handler, subscribeOptions) {
      if (closing) throw new BusClosedError();
      const sub = resolveSubscription(pattern, handler, subscribeOptions);
      for (const [other, its] of subscriptions) {
        if (its.group === sub.group && its.pattern !== pattern && other.state !== "stopped") {
          throw new Error(`bus: group ${sub.group} already has another pattern`);
        }
      }
      const subscription: KafkaSubscription = new KafkaSubscription(settings, sub, routeOf(pattern), () =>
        subscriptions.delete(subscription),
      );
      subscriptions.set(subscription, sub);
      return subscription;
    },

    close() {
      closing = true;
      closed ??= (async () => {
        await Promise.all([...subscriptions.keys()].map((s) => s.close()));
        done = true;
        await Promise.allSettled([...publishing]);
        await Promise.all([...senders.values()].map((s) => s.producer.disconnect().catch(() => {})));
      })();
      return closed;
    },
  };
}
