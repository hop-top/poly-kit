/** What the broker tests share; they run only with KIT_BUS_KAFKA_BROKERS set. */
import { Kafka, logLevel, type Admin } from "kafkajs";

import type { Bus, Report } from "./bus";
import { sleep } from "./contract.testkit";
import { createEvent, type Event } from "./event";
import { createKafkaBus, type KafkaBusOptions } from "./kafka";

export const E = process.env;
export const brokers = E.KIT_BUS_KAFKA_BROKERS?.split(",") ?? [];
/** Fresh for every test file, which load this module each on their own. */
export const run = Date.now().toString(36) + Math.random().toString(36).slice(2, 5);
export const retry = { retries: 2, initialRetryTime: 100, maxRetryTime: 1000 };
export const client = () => new Kafka({ brokers, logLevel: logLevel.NOTHING });
let n = 0;

export interface TopicOptions {
  partitions?: number;
  /** The broker holding every partition: the second one can be stopped. */
  on?: number;
  config?: Record<string, string>;
}

export async function createTopic(name: string, { partitions = 3, on = 1, config = {} }: TopicOptions = {}): Promise<void> {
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

export async function untilLed(admin: Admin, topic: string): Promise<void> {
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

export async function prefix(partitions = 3, options: TopicOptions = {}): Promise<string> {
  const name = `it${run}.t${++n}`;
  await createTopic(name, { partitions, ...options });
  return name;
}

/**
 * `docker start` returns seconds before the broker listens: whoever restarts
 * one waits here, so that the next test does not meet a booting broker.
 */
export async function untilUp(on = 1): Promise<void> {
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

export async function committed(group: string, topic: string): Promise<string[]> {
  const admin = client().admin();
  await admin.connect();
  const [offsets] = await admin.fetchOffsets({ groupId: group, topics: [topic] });
  await admin.disconnect();
  return offsets!.partitions.map((p) => p.offset);
}

const buses: Bus[] = [];
export const reports: Report[] = [];
export const open = (options: Partial<KafkaBusOptions> = {}): Bus => {
  const bus = createKafkaBus({ brokers, retry, onReport: (r) => reports.push(r), ...options });
  buses.push(bus);
  return bus;
};
export const event = (p: string, value: number, subject = "s1") =>
  createEvent(`${p}.record.created`, "kit.test", { n: value }, { subject });
export const value = (e: Event) => (e.payload as { n: number }).n;
export const closeAll = async () => {
  await Promise.all(buses.splice(0).map((b) => b.close()));
  reports.length = 0;
};
