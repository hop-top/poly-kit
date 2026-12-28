/**
 * Against real brokers; skipped without them. test/bus/brokers.sh starts two
 * and prints what to set; `make test-ts-bus-broker` does both. Stopped
 * brokers and logins: kafka.outage.broker.test.ts.
 *
 *   KIT_BUS_KAFKA_BROKERS     plaintext listener; runs everything here
 */
import { Kafka, Partitioners, type Admin } from "kafkajs";
import { afterEach, describe, expect, it, vi } from "vitest";

import type { PublishError } from "./bus";
import { decodeCloudEvent, encodeCloudEvent } from "./cloudevents";
import { describeContract, sleep, until } from "./contract.testkit";
import { createEvent, type Event } from "./event";
import { createKafkaBus } from "./kafka";
import {
  brokers,
  client,
  closeAll,
  committed,
  createTopic,
  event,
  open,
  prefix,
  reports,
  retry,
  run,
  untilLed,
  value,
} from "./kafka.testkit";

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
});
