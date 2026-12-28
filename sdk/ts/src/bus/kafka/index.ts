/**
 * The Kafka carrier (kafkajs, an optional peer: only this entry loads it).
 *
 * Kafka topic: the first two parts of the name. Key: the subject. Value: the
 * CloudEvents document. Delivery is at least once: the offset is committed
 * after the handler succeeds.
 */
import { Kafka, logLevel, type RetryOptions } from "kafkajs";

import { BusClosedError, type Bus, type ReportHandler } from "../bus";
import { duration, encodeForPublish, reporter, resolveSubscription, routeOf, type Sub } from "../delivery";
import type { KafkaConnection } from "./config";
import { createSenders } from "./senders";
import { KafkaSubscription, type Settings } from "./subscription";

export { kafkaConfigFromEnv, type KafkaConnection } from "./config";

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
  const senders = createSenders(kafka);
  const subscriptions = new Map<KafkaSubscription, Sub>();
  const publishing = new Set<Promise<void>>();
  let closing = false;
  let done = false;
  let closed: Promise<void> | undefined;

  return {
    async publish(event) {
      if (done) throw new BusClosedError();
      const value = encodeForPublish(event);
      const sending = senders.send(routeOf(event.topic), event.subject || null, value);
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
        await senders.disconnect();
      })();
      return closed;
    },
  };
}
