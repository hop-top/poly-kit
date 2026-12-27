/**
 * Against real brokers; skipped without them. test/brokers.sh starts two and
 * prints what to set; `make test-ts-bus-broker` does both.
 *
 *   KIT_BUS_KAFKA_BROKERS     plaintext listener; runs everything here
 *   KIT_BUS_KAFKA_STOP/START  shell commands stopping and starting that
 *                             broker; adds the outage tests
 *   KIT_BUS_KAFKA_STOP2/START2
 *                             the same for a second broker of the cluster;
 *                             adds the leaderless tests
 *   KIT_BUS_KAFKA_TLS_BROKERS, KIT_BUS_KAFKA_CA_FILE,
 *   KIT_BUS_KAFKA_USERNAME, KIT_BUS_KAFKA_PASSWORD
 *                             a SASL over TLS listener; adds the login tests
 */
import { execSync } from "node:child_process";
import { Kafka, logLevel, Partitioners, type Admin } from "kafkajs";
import { afterEach, describe, expect, it, vi } from "vitest";

import type { Bus, PublishError, Report } from "./bus";
import { decodeCloudEvent, encodeCloudEvent } from "./cloudevents";
import { describeContract, sleep, until } from "./contract.testkit";
import { createEvent, type Event } from "./event";
import { createKafkaBus, kafkaConfigFromEnv, type KafkaBusOptions } from "./kafka";

const E = process.env;
const brokers = E.KIT_BUS_KAFKA_BROKERS?.split(",") ?? [];
const run = Date.now().toString(36);
const retry = { retries: 2, initialRetryTime: 100, maxRetryTime: 1000 };
const client = () => new Kafka({ brokers, logLevel: logLevel.NOTHING });
let n = 0;

interface TopicOptions {
  partitions?: number;
  /** The broker holding every partition: the second one can be stopped. */
  on?: number;
  config?: Record<string, string>;
}

async function createTopic(name: string, { partitions = 3, on = 1, config = {} }: TopicOptions = {}): Promise<void> {
  const admin = client().admin();
  await admin.connect();
  await admin.createTopics({
    waitForLeaders: false,
    topics: [
      {
        topic: name,
        replicaAssignment: Array.from({ length: partitions }, (_, partition) => ({ partition, replicas: [on] })),
        configEntries: Object.entries(config).map(([k, v]) => ({ name: k, value: v })),
      },
    ],
  });
  // Metadata names a leader before the leader has the partition: ask the leader.
  await untilLed(admin, name);
  await admin.disconnect();
}

async function untilLed(admin: Admin, topic: string): Promise<void> {
  for (let attempt = 1; ; attempt++) {
    try {
      await admin.fetchTopicOffsets(topic);
      return;
    } catch (error) {
      if (attempt === 200) throw error;
      await sleep(100);
    }
  }
}

async function prefix(partitions = 3, options: TopicOptions = {}): Promise<string> {
  const name = `it${run}.t${++n}`;
  await createTopic(name, { partitions, ...options });
  return name;
}

/**
 * `docker start` returns seconds before the broker listens: whoever restarts
 * one waits here, so that the next test does not meet a booting broker.
 */
async function untilUp(on = 1): Promise<void> {
  const end = Date.now() + 120_000;
  for (;;) {
    try {
      await prefix(1, { on });
      return;
    } catch (error) {
      if (Date.now() > end) throw error;
      await sleep(500);
    }
  }
}

async function committed(group: string, topic: string): Promise<string[]> {
  const admin = client().admin();
  await admin.connect();
  const [offsets] = await admin.fetchOffsets({ groupId: group, topics: [topic] });
  await admin.disconnect();
  return offsets!.partitions.map((p) => p.offset);
}

const buses: Bus[] = [];
const reports: Report[] = [];
const open = (options: Partial<KafkaBusOptions> = {}): Bus => {
  const bus = createKafkaBus({ brokers, retry, onReport: (r) => reports.push(r), ...options });
  buses.push(bus);
  return bus;
};
const event = (p: string, value: number, subject = "s1") =>
  createEvent(`${p}.record.created`, "kit.test", { n: value }, { subject });
const value = (e: Event) => (e.payload as { n: number }).n;
const closeAll = async () => {
  await Promise.all(buses.splice(0).map((b) => b.close()));
  reports.length = 0;
};

describe.skipIf(brokers.length === 0)("[broker] kafka carrier", { timeout: 120_000 }, () => {
  describeContract("kafka", {
    bus: (onReport, options) => createKafkaBus({ brokers, retry, onReport, ...options }),
    prefix,
    reset: () => {},
  });

  describe("on the wire", () => {
    afterEach(closeAll);

    it("joins and delivers with the longest time it accepts", async () => {
      const p = await prefix(1);
      const bus = open({ closeTimeoutMs: 2_147_453_647 });
      const got: Event[] = [];
      const sub = await bus.subscribe(`${p}.#`, (e) => void got.push(e), {
        group: `${p}.g`,
        slowAfterMs: 2_147_453_647,
      });
      await sub.ready;
      await bus.publish(event(p, 1));
      await until(() => got.length === 1);
      expect(reports).toEqual([]);
    });

    it("keys by subject and writes a structured CloudEvent", async () => {
      const p = await prefix();
      const sent = createEvent(`${p}.record.created`, "kit.test", { n: 1 }, { subject: "order-42" });
      await open().publish(sent);
      const consumer = client().consumer({ groupId: `${p}.raw` });
      await consumer.connect();
      await consumer.subscribe({ topics: [p], fromBeginning: true });
      let raw: { key: string; type: string; value: Buffer } | undefined;
      await consumer.run({
        eachMessage: async ({ message }) => {
          raw = { key: String(message.key), type: String(message.headers!["content-type"]), value: message.value! };
        },
      });
      await until(() => raw !== undefined);
      await consumer.disconnect();
      expect(raw!.key).toBe("order-42");
      expect(raw!.type).toBe("application/cloudevents+json; charset=utf-8");
      expect(decodeCloudEvent(raw!.value)).toEqual({ ...sent, dataContentType: "application/json" });
    });

    it("reports and skips what it cannot read", async () => {
      const p = await prefix(1);
      const producer = client().producer({ createPartitioner: Partitioners.DefaultPartitioner });
      await producer.connect();
      await producer.send({ topic: p, messages: [{ value: "secret-not-json" }, { value: null }, { value: '{"specversion":"secret-version"}' }] });
      await producer.disconnect();
      const bus = open();
      await bus.publish(event(p, 1));
      const got: Event[] = [];
      await bus.subscribe(`${p}.#`, (e) => void got.push(e), { group: `${p}.g` });
      await until(() => got.length === 1);
      const unreadable = reports.filter((r) => r.kind === "unreadable");
      expect(unreadable.map((r) => [r.offset, r.action])).toEqual([["0", "skip"], ["1", "skip"], ["2", "skip"]]);
      expect(JSON.stringify(reports)).not.toContain("secret");
    });

    it("holds back only the partition whose handler fails", async () => {
      const p = await prefix(3);
      const bus = open();
      const seen: string[] = [];
      await bus.subscribe(
        `${p}.#`,
        (e) => {
          seen.push(e.subject!);
          if (e.subject === "a") throw new Error("nope");
        },
        { group: `${p}.g`, retry: { initialMs: 60_000 } },
      );
      // "a" and "lead-123" land on different partitions of three.
      await bus.publish(event(p, 1, "a"));
      await until(() => seen.includes("a"));
      await bus.publish(event(p, 2, "a"));
      await bus.publish(event(p, 3, "lead-123"));
      await until(() => seen.includes("lead-123"));
      await sleep(1000);
      expect(seen).toEqual(["a", "lead-123"]);
    });

    it("subscribes to a topic made only later, and never makes one", async () => {
      const name = `it${run}.late`;
      const bus = open();
      const got: Event[] = [];
      await bus.subscribe(`${name}.#`, (e) => void got.push(e), { group: `${name}.g`, retry: { initialMs: 200, maxMs: 500 } });
      await until(() => reports.some((r) => r.kind === "carrier_error"), 60_000);
      await expect(bus.publish(event(name, 1))).rejects.toThrow(/publish to .* failed/);
      // The broker would make it for a client that asked.
      const admin = client().admin();
      await admin.connect();
      expect(await admin.listTopics()).not.toContain(name);
      await admin.disconnect();
      await createTopic(name);
      await bus.publish(event(name, 2));
      await until(() => got.length === 1, 60_000);
      expect(value(got[0]!)).toBe(2);
    });

    it("keeps its place while a handler outlasts the session timeout", async () => {
      const p = await prefix(3);
      const calls: number[] = [];
      for (let i = 0; i < 2; i++) {
        const bus = open({ sessionTimeoutMs: 6000 });
        const sub = await bus.subscribe(
          `${p}.#`,
          async (e) => {
            calls.push(value(e));
            await sleep(20_000);
          },
          { group: `${p}.g` },
        );
        if (i === 0) await sub.ready;
      }
      await open().publish(event(p, 1));
      await until(() => calls.length === 1);
      await sleep(25_000);
      expect(calls).toEqual([1]);
      expect(reports).toEqual([]);
    });

    it("lets a second copy join while the first is busy, without giving it the same event", async () => {
      const p = await prefix(3);
      const calls: number[] = [];
      const handler = async (e: Event) => {
        calls.push(value(e));
        if (value(e) === 1) await sleep(10_000);
      };
      const first = open();
      await (await first.subscribe(`${p}.#`, handler, { group: `${p}.g` })).ready;
      await first.publish(event(p, 1));
      await until(() => calls.length === 1);
      const second = await open().subscribe(`${p}.#`, handler, { group: `${p}.g` });
      await second.ready;
      for (let i = 2; i <= 7; i++) await first.publish(event(p, i, `subject-${i}`));
      await until(() => new Set(calls).size === 7);
      await sleep(1000);
      expect([...calls].sort()).toEqual([1, 2, 3, 4, 5, 6, 7]);
    });
  });

  describe('a "latest" group', () => {
    afterEach(closeAll);

    it("has a position on every partition once ready", async () => {
      const p = await prefix(3);
      const sub = await open().subscribe(`${p}.#`, () => {}, { group: `${p}.g`, start: "latest" });
      await sub.ready;
      expect(await committed(`${p}.g`, p)).toEqual(["0", "0", "0"]);
    });

    it("pauses longer each time when it cannot fix its position", async () => {
      const p = await prefix(1);
      // A right the login lacks: asking for positions fails, for good.
      const asked: number[] = [];
      const admin = vi.spyOn(Kafka.prototype, "admin").mockReturnValue({
        connect: async () => {},
        disconnect: async () => {},
        fetchOffsets: async () => {
          asked.push(Date.now());
          throw Object.assign(new Error("denied"), { type: "GROUP_AUTHORIZATION_FAILED" });
        },
      } as unknown as Admin);
      try {
        const bus = open();
        const sub = await bus.subscribe(`${p}.#`, () => {}, {
          group: `${p}.g`,
          start: "latest",
          retry: { initialMs: 100, maxMs: 1600 },
        });
        await until(() => asked.length >= 6, 30_000, "six attempts");
        const pauses = asked.slice(1, 6).map((at, i) => at - asked[i]!);
        [90, 190, 390, 790, 1590].forEach((at, i) => expect(pauses[i]).toBeGreaterThanOrEqual(at));
        const errors = reports.filter((r) => r.kind === "carrier_error");
        expect(errors.slice(0, 5).map((r) => r.retryInMs)).toEqual([100, 200, 400, 800, 1600]);
        expect(sub.state).toBe("starting");
        const started = Date.now();
        await bus.close();
        expect(Date.now() - started).toBeLessThan(10_000);
      } finally {
        admin.mockRestore();
      }
    });

    it("reads a partition added later from its start", async () => {
      const p = await prefix(1);
      const first = open();
      const sub = await first.subscribe(`${p}.#`, () => {}, { group: `${p}.g`, start: "latest" });
      await sub.ready;
      await first.close();
      const admin = client().admin();
      await admin.connect();
      await admin.createPartitions({ topicPartitions: [{ topic: p, count: 2, assignments: [[1]] }] });
      await untilLed(admin, p);
      await admin.disconnect();
      const producer = client().producer({ createPartitioner: Partitioners.DefaultPartitioner });
      await producer.connect();
      await producer.send({ topic: p, messages: [{ partition: 1, value: encodeCloudEvent(event(p, 7)) }] });
      await producer.disconnect();
      const got: number[] = [];
      await open().subscribe(`${p}.#`, (e) => void got.push(value(e)), { group: `${p}.g`, start: "latest" });
      await until(() => got.length === 1);
      expect(got).toEqual([7]);
    });
  });

  describe('a "latest" group of several', () => {
    afterEach(closeAll);

    it("reads partitions added under it from their start, in every member", async () => {
      const p = await prefix(1);
      const got: number[] = [];
      const join = async () => {
        const sub = await open().subscribe(`${p}.#`, (e) => void got.push(value(e)), {
          group: `${p}.g`,
          start: "latest",
        });
        await sub.ready;
      };
      await join();
      await join();
      const admin = client().admin();
      await admin.connect();
      await admin.createPartitions({ topicPartitions: [{ topic: p, count: 7, assignments: Array(6).fill([1]) }] });
      await untilLed(admin, p);
      await admin.disconnect();
      const producer = client().producer({ createPartitioner: Partitioners.DefaultPartitioner });
      await producer.connect();
      const added = [1, 2, 3, 4, 5, 6];
      await producer.send({
        topic: p,
        messages: added.map((n) => ({ partition: n, value: encodeCloudEvent(event(p, n)) })),
      });
      await producer.disconnect();
      // A third member makes the group rejoin and see the new partitions.
      await join();
      await until(() => new Set(got).size === added.length, 60_000, "every added partition");
    });
  });

  describe("one bad topic", () => {
    afterEach(closeAll);

    it("deleted after use, does not stop publishing to the others", async () => {
      const [a, b, d] = [await prefix(), await prefix(), await prefix()];
      const bus = open();
      await bus.publish(event(a, 1));
      await bus.publish(event(b, 1));
      const admin = client().admin();
      await admin.connect();
      await admin.deleteTopics({ topics: [b] });
      await admin.disconnect();
      await sleep(1000);
      // A first use of a topic refreshes what the producer knows.
      await bus.publish(event(d, 1));
      await bus.publish(event(a, 2));
      await expect(bus.publish(event(b, 2))).rejects.toThrow(/publish to/);
      await bus.publish(event(a, 3));
    });

    it("says whether the broker refused the event or could not be asked", async () => {
      const small = await prefix(1, { config: { "max.message.bytes": "1000" } });
      const clock = await prefix(1, { config: { "message.timestamp.after.max.ms": "60000" } });
      const bus = open();
      const kind = async (e: Event) => {
        const error = (await bus.publish(e).catch((x: unknown) => x)) as PublishError;
        return [error?.kind, error?.cause?.code];
      };
      const large = createEvent(`${small}.record.created`, "kit.test", "x".repeat(5000));
      expect(await kind(large)).toEqual(["refused", "MESSAGE_TOO_LARGE"]);
      // A publisher whose clock is an hour ahead: not the event's fault.
      const real = Date.now.bind(Date);
      const fast = vi.spyOn(Date, "now").mockImplementation(() => real() + 3_600_000);
      try {
        expect(await kind(event(clock, 1))).toEqual(["unknown", "INVALID_TIMESTAMP"]);
      } finally {
        fast.mockRestore();
      }
    });
  });

  describe.skipIf(!E.KIT_BUS_KAFKA_STOP2 || !E.KIT_BUS_KAFKA_START2)("a leaderless topic", () => {
    const start = () => execSync(E.KIT_BUS_KAFKA_START2!, { stdio: "ignore" });
    afterEach(async () => {
      start();
      await untilUp(2);
      await closeAll();
    }, 300_000);

    it("does not stop publishing to or consuming from the healthy ones", async () => {
      const [a, b, c] = [await prefix(), await prefix(3, { on: 2 }), await prefix()];
      const bus = open();
      const got: string[] = [];
      for (const p of [a, b]) {
        const sub = await bus.subscribe(`${p}.#`, (e) => void got.push(`${p} ${value(e)}`), {
          group: `${p}.g`,
          retry: { initialMs: 200, maxMs: 1000 },
        });
        await sub.ready;
      }
      await bus.publish(event(a, 1));
      await bus.publish(event(b, 1));
      await until(() => got.length === 2);
      execSync(E.KIT_BUS_KAFKA_STOP2!, { stdio: "ignore" });
      // Until the cluster has noticed.
      await sleep(20_000);
      // The healthy ones first: a first use refreshes what a producer knows.
      await bus.publish(event(c, 1));
      await bus.publish(event(a, 2));
      const error = (await bus.publish(event(b, 2)).catch((x: unknown) => x)) as PublishError;
      expect(error?.kind).toBe("unreachable");
      await until(() => got.includes(`${a} 2`), 60_000);

      start();
      const end = Date.now() + 90_000;
      for (;;) {
        try {
          await bus.publish(event(b, 3));
          break;
        } catch (e) {
          if (Date.now() > end) throw e;
          await sleep(500);
        }
      }
      await until(() => got.includes(`${b} 3`), 90_000);
    }, 600_000);
  });

  describe.skipIf(!E.KIT_BUS_KAFKA_STOP || !E.KIT_BUS_KAFKA_START)("broker away", () => {
    const stop = () => execSync(E.KIT_BUS_KAFKA_STOP!, { stdio: "ignore" });
    const start = () => execSync(E.KIT_BUS_KAFKA_START!, { stdio: "ignore" });
    const publishEventually = async (bus: Bus, e: Event) => {
      const end = Date.now() + 90_000;
      for (;;) {
        try {
          return await bus.publish(e);
        } catch (error) {
          if (Date.now() > end) throw error;
          await sleep(500);
        }
      }
    };
    afterEach(async () => {
      start();
      if (E.KIT_BUS_KAFKA_START2) execSync(E.KIT_BUS_KAFKA_START2, { stdio: "ignore" });
      await untilUp();
      if (E.KIT_BUS_KAFKA_START2) await untilUp(2);
      await closeAll();
    }, 300_000);

    it("at start and again later is survived by the same bus", async () => {
      const p = await prefix(3);
      stop();
      const bus = open();
      const got: number[] = [];
      await bus.subscribe(`${p}.#`, (e) => void got.push(value(e)), {
        group: `${p}.g`,
        retry: { initialMs: 200, maxMs: 1000 },
      });
      await expect(bus.publish(event(p, 1))).rejects.toThrow(/publish to/);
      await expect(bus.publish(event(p, 1))).rejects.toThrow(/publish to/);
      start();
      await publishEventually(bus, event(p, 2));
      await until(() => got.includes(2), 90_000);

      stop();
      await expect(bus.publish(event(p, 3))).rejects.toThrow(/publish to/);
      await sleep(20_000);
      start();
      await publishEventually(bus, event(p, 4));
      await until(() => got.includes(4), 90_000);
      expect(got).not.toContain(1);
      expect(got).not.toContain(3);
      expect(reports.some((r) => r.kind === "carrier_error")).toBe(true);
    }, 900_000);

    it("does not keep a hanging handler from being reported at close", async () => {
      const p = await prefix(1);
      const bus = open({ closeTimeoutMs: 1000 });
      let calls = 0;
      await bus.subscribe(
        `${p}.#`,
        () => {
          calls++;
          return new Promise<void>(() => {});
        },
        { group: `${p}.g`, slowAfterMs: 300 },
      );
      await bus.publish(event(p, 1));
      await until(() => calls === 1 && reports.some((r) => r.kind === "handler_slow"));
      // Both brokers: the group's coordinator may be on either, and a consumer
      // whose only partition is paused hears of no other loss.
      stop();
      if (E.KIT_BUS_KAFKA_STOP2) execSync(E.KIT_BUS_KAFKA_STOP2, { stdio: "ignore" });
      try {
        // The consumer has died and is between two lives.
        await until(() => reports.some((r) => r.kind === "carrier_error"), 200_000);
        await bus.close();
        expect(reports.filter((r) => r.kind === "abandoned")).toHaveLength(1);
      } finally {
        start();
      }
    }, 600_000);

    it("does not stop a close", async () => {
      const p = await prefix(1);
      const bus = open();
      const sub = await bus.subscribe(`${p}.#`, () => {}, { group: `${p}.g` });
      await sub.ready;
      await bus.publish(event(p, 1));
      stop();
      await sleep(3000);
      const started = Date.now();
      await bus.close();
      console.log(`close with the broker away: ${Date.now() - started} ms`);
      expect(Date.now() - started).toBeLessThan(60_000);
    }, 600_000);
  });

  describe.skipIf(!E.KIT_BUS_KAFKA_TLS_BROKERS)("SASL over TLS", () => {
    const connection = (mechanism: string, password = E.KIT_BUS_KAFKA_PASSWORD!) =>
      kafkaConfigFromEnv({
        KAFKA_BROKERS: E.KIT_BUS_KAFKA_TLS_BROKERS,
        KAFKA_TLS: "true",
        KAFKA_TLS_CA_FILE: E.KIT_BUS_KAFKA_CA_FILE,
        KAFKA_SASL_MECHANISM: mechanism,
        KAFKA_SASL_USERNAME: E.KIT_BUS_KAFKA_USERNAME,
        KAFKA_SASL_PASSWORD: password,
      });
    afterEach(closeAll);

    it.each(["SCRAM-SHA-512", "SCRAM-SHA-256", "PLAIN"])("publishes and receives with %s", async (mechanism) => {
      const p = await prefix(1);
      const bus = open(connection(mechanism));
      const got: Event[] = [];
      await bus.subscribe(`${p}.#`, (e) => void got.push(e), { group: `${p}.g` });
      await bus.publish(event(p, 1));
      await until(() => got.length === 1);
    });

    it("refuses a wrong password and an unknown authority, saying neither", async () => {
      const p = await prefix(1);
      const { ssl: _ssl, ...rest } = connection("PLAIN");
      for (const options of [connection("PLAIN", "wrong-secret"), { ...rest, ssl: true }]) {
        const error = await open(options)
          .publish(event(p, 1))
          .then(
            () => undefined,
            (e: Error) => e,
          );
        expect(error?.message).toMatch(/publish to .* failed/);
        expect(String(error?.stack)).not.toMatch(/wrong-secret/);
      }
    });
  });
});
