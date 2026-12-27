/**
 * The delivery promises every carrier keeps, run against the memory carrier
 * and, where there is a broker, against the Kafka carrier.
 */
import { inspect } from "node:util";
import { afterEach, describe, expect, it } from "vitest";

import { BusClosedError, PublishError, type Bus, type Report } from "./bus";
import { createEvent, type Event } from "./event";

export interface Carrier {
  /** A new bus; buses of one test share the carrier's events and groups. */
  bus(onReport: (r: Report) => void, options?: { closeTimeoutMs?: number }): Bus;
  /** A topic prefix (two segments) nothing has used yet. */
  prefix(): Promise<string>;
  /** Reset between tests. */
  reset(): void;
}

export const sleep = (ms: number): Promise<void> => new Promise((r) => setTimeout(r, ms));

export async function until(cond: () => boolean, ms = 20_000, what = "condition"): Promise<void> {
  const end = Date.now() + ms;
  while (!cond()) {
    if (Date.now() > end) throw new Error(`timeout waiting for ${what}`);
    await sleep(10);
  }
}

export function gate(): { open: () => void; opened: Promise<void> } {
  let open!: () => void;
  const opened = new Promise<void>((r) => (open = r));
  return { open, opened };
}

/** What an untyped caller can put in an event's attributes. */
export const wrongTypes: Record<string, unknown>[] = [
  { subject: 42 },
  { subject: 0 },
  { subject: { id: 1 } },
  { source: 42 },
  { id: 42 },
  { timestamp: new Date(0) },
  { dataContentType: 42 },
  { dataSchema: 42 },
  { workspaceId: 42 },
  { extensions: "ab" },
  { extensions: ["a"] },
  { extensions: new Map([["tenantid", "t1"]]) },
];

export function describeContract(name: string, carrier: Carrier): void {
  describe(`${name}: delivery contract`, () => {
    const buses: Bus[] = [];
    const reports: Report[] = [];
    const bus = (options?: { closeTimeoutMs?: number }): Bus => {
      const b = carrier.bus((r) => reports.push(r), options);
      buses.push(b);
      return b;
    };
    afterEach(async () => {
      await Promise.all(buses.splice(0).map((b) => b.close()));
      reports.length = 0;
      carrier.reset();
    });

    const fast = { initialMs: 50, maxMs: 400 };
    const ids = (events: Event[]) => events.map((e) => (e.payload as { n: number }).n);
    const send = async (b: Bus, prefix: string, ...ns: number[]) => {
      for (const n of ns) {
        await b.publish(createEvent(`${prefix}.record.created`, "kit.test", { n }, { subject: "s1" }));
      }
    };

    it("delivers the event as published, filtered by the pattern", async () => {
      const b = bus();
      const p = await carrier.prefix();
      const got: Event[] = [];
      await b.subscribe(`${p}.record.*`, (e) => void got.push(e), { group: `${p}.g` });
      const other = createEvent(`${p}.other.created`, "kit.test", null);
      const event = createEvent(`${p}.record.created`, "kit.test", { n: 1 }, {
        subject: "s1",
        extensions: { tenantid: "t1" },
      });
      await b.publish(other);
      await b.publish(event);
      await until(() => got.length > 0);
      await sleep(100);
      expect(got).toEqual([{ ...event, dataContentType: "application/json" }]);
    });

    it("refuses a topic that is not four parts ending in the past tense", async () => {
      const b = bus();
      const p = await carrier.prefix();
      await expect(b.publish(createEvent(`${p}.record.create`, "kit.test", 1))).rejects.toThrow(/not past-tense/);
      await expect(b.publish(createEvent(`${p}.created`, "kit.test", 1))).rejects.toThrow(/4 segments/);
      await expect(b.publish(createEvent(`${p}.Record.created`, "kit.test", 1))).rejects.toThrow(/segment/);
    });

    it("rejects an event it will never take as refused", async () => {
      const b = bus();
      const p = await carrier.prefix();
      for (const [event, name] of [
        [createEvent(`${p}.record.create`, "kit.test", 1), "Error"],
        [createEvent(`${p}.created`, "kit.test", 1), "InvalidTopicError"],
        [createEvent(`${p}.record.created`, "kit.test", 1n), "CloudEventError"],
      ] as const) {
        const error = await b.publish(event).catch((e: unknown) => e);
        expect(error).toBeInstanceOf(PublishError);
        expect([(error as PublishError).kind, (error as PublishError).cause.name]).toEqual(["refused", name]);
      }
    });

    it("refuses an attribute of the wrong type, delivering nothing", async () => {
      const b = bus();
      const p = await carrier.prefix();
      const got: Event[] = [];
      await b.subscribe(`${p}.record.*`, (e) => void got.push(e), { group: `${p}.g` });
      const event = createEvent(`${p}.record.created`, "kit.test", { n: 1 }, { subject: "s1" });
      for (const wrong of wrongTypes) {
        const error = await b.publish({ ...event, ...wrong } as Event).catch((e: unknown) => e);
        expect(error, inspect(wrong)).toBeInstanceOf(PublishError);
        expect((error as PublishError).kind, inspect(wrong)).toBe("refused");
      }
      await send(b, p, 2);
      await until(() => got.length > 0);
      expect(ids(got)).toEqual([2]);
    });

    it("takes a null attribute as unset", async () => {
      const b = bus();
      const p = await carrier.prefix();
      const got: Event[] = [];
      await b.subscribe(`${p}.record.*`, (e) => void got.push(e), { group: `${p}.g` });
      const event = createEvent(`${p}.record.created`, "kit.test", { n: 1 });
      const unset = { subject: null, dataSchema: null, workspaceId: null, extensions: null };
      await b.publish({ ...event, ...unset } as unknown as Event);
      await until(() => got.length > 0);
      expect(got).toEqual([{ ...event, dataContentType: "application/json" }]);
    });

    it("starts a new group at the earliest event by default, or at the latest", async () => {
      const b = bus();
      const p = await carrier.prefix();
      await send(b, p, 1);
      const early: Event[] = [];
      const late: Event[] = [];
      await b.subscribe(`${p}.#`, (e) => void early.push(e), { group: `${p}.early` });
      const sub = await b.subscribe(`${p}.#`, (e) => void late.push(e), { group: `${p}.late`, start: "latest" });
      await sub.ready;
      // Ready means the position is fixed: what comes next is not missed.
      await send(b, p, 2);
      await until(() => early.length === 2 && late.length === 1);
      expect(ids(late)).toEqual([2]);
    });

    describe('a "latest" group keeps what it has been handed', () => {
      const failing = async (p: string, options: object = {}) => {
        const b = bus();
        const calls: number[] = [];
        const sub = await b.subscribe(
          `${p}.#`,
          (e) => {
            calls.push((e.payload as { n: number }).n);
            throw new Error("nope");
          },
          { group: `${p}.g`, start: "latest", retry: { initialMs: 60_000 }, ...options },
        );
        await sub.ready;
        await send(b, p, 1);
        await until(() => calls.length > 0);
        return { b, calls };
      };
      const succeeding = async (p: string) => {
        const b = bus();
        const got: Event[] = [];
        const sub = await b.subscribe(`${p}.#`, (e) => void got.push(e), { group: `${p}.g`, start: "latest" });
        await sub.ready;
        return { b, got };
      };

      it("over a restart, with what was published meanwhile", async () => {
        const p = await carrier.prefix();
        const first = await failing(p);
        await send(first.b, p, 2);
        await first.b.close();
        const next = await succeeding(p);
        await until(() => next.got.length === 2);
        expect(ids(next.got)).toEqual([1, 2]);
      });

      it("when a second copy joins and the first goes", async () => {
        const p = await carrier.prefix();
        const first = await failing(p);
        const second = await succeeding(p);
        await first.b.close();
        await until(() => second.got.length === 1);
        expect(ids(second.got)).toEqual([1]);
      });

      it("after it stopped on the event", async () => {
        const p = await carrier.prefix();
        const first = await failing(p, { retry: fast, limit: { attempts: 2, then: "stop" } });
        await until(() => reports.some((r) => r.kind === "gave_up"));
        await first.b.close();
        const next = await succeeding(p);
        await until(() => next.got.length === 1);
        expect(ids(next.got)).toEqual([1]);
      });
    });

    it.each([
      "a.b.c",
      "a.b.*",
      "a.b.record.create",
      "a.b.Record.*",
      "a.b.rec*.created",
      "a.b.#.created",
      "a.b.record.*.created",
      "a.b.record.created.extra.#",
    ])("refuses the pattern %s, which no event can match", async (pattern) => {
      await expect(bus().subscribe(pattern, () => {}, { group: "g" })).rejects.toThrow(/pattern/);
    });

    it.each(["#", "a.#", "a.*.c.created", "*.b.c.created"])(
      "refuses the pattern %s: the first two parts must be names",
      async (pattern) => {
        await expect(bus().subscribe(pattern, () => {}, { group: "g" })).rejects.toThrow(/first two parts/);
      },
    );

    it("refuses _ in the second part, of a pattern or a name", async () => {
      const b = bus();
      await expect(b.subscribe("kit.bill_ing.#", () => {}, { group: "g" })).rejects.toThrow(/_/);
      await expect(b.publish(createEvent("kit.bill_ing.invoice.created", "kit.test", 1))).rejects.toThrow(/_/);
    });

    // "a" and "lead-123" are on different partitions of three.
    const about = (b: Bus, p: string, subject: string, n: number) =>
      b.publish(createEvent(`${p}.record.created`, "kit.test", { n }, { subject }));

    it("reports a handler that hangs, goes on elsewhere, and closes leaving it uncommitted", async () => {
      const b = bus({ closeTimeoutMs: 1000 });
      const p = await carrier.prefix();
      const release = gate();
      const seen: number[] = [];
      await b.subscribe(
        `${p}.#`,
        async (e) => {
          seen.push((e.payload as { n: number }).n);
          if (e.subject === "a") await release.opened;
        },
        { group: `${p}.g`, slowAfterMs: 300 },
      );
      await about(b, p, "a", 1);
      await until(() => seen.includes(1));
      await about(b, p, "lead-123", 2);
      await about(b, p, "a", 3);
      await until(() => seen.includes(2));
      expect(seen).toEqual([1, 2]);
      expect(reports.filter((r) => r.kind === "handler_slow")).toHaveLength(1);

      const started = Date.now();
      await b.close();
      expect(Date.now() - started).toBeLessThan(15_000);
      expect(reports.filter((r) => r.kind === "abandoned").map((r) => r.topic)).toEqual([`${p}.record.created`]);
      release.open();
      await sleep(200);

      const again: Event[] = [];
      await bus().subscribe(`${p}.#`, (e) => void again.push(e), { group: `${p}.g` });
      await until(() => again.length === 2);
      expect(ids(again)).toEqual([1, 3]);
    });

    it("keeps one subject in order behind a slow handler, and commits it when done", async () => {
      const b = bus();
      const p = await carrier.prefix();
      const log: string[] = [];
      await b.subscribe(
        `${p}.#`,
        async (e) => {
          const n = (e.payload as { n: number }).n;
          log.push(`start ${n}`);
          if (n === 1) await sleep(1500);
          log.push(`end ${n}`);
        },
        { group: `${p}.g`, slowAfterMs: 200 },
      );
      await about(b, p, "a", 1);
      await about(b, p, "a", 2);
      await until(() => log.includes("end 2"));
      expect(log).toEqual(["start 1", "end 1", "start 2", "end 2"]);
      await b.close();
      const next = bus();
      const again: Event[] = [];
      await next.subscribe(`${p}.#`, (e) => void again.push(e), { group: `${p}.g` });
      await about(next, p, "a", 3);
      await until(() => again.length > 0);
      expect(ids(again)).toEqual([3]);
    });

    it("shows whether a subscription runs, has stopped or is closed", async () => {
      const b = bus();
      const p = await carrier.prefix();
      const handler = (e: Event) => {
        if ((e.payload as { n: number }).n === 1) throw new Error("nope");
      };
      const sub = await b.subscribe(`${p}.#`, handler, {
        group: `${p}.g`,
        retry: fast,
        limit: { attempts: 1, then: "stop" },
      });
      await sub.ready;
      expect(sub.state).toBe("running");
      await send(b, p, 1);
      await until(() => sub.state === "stopped");
      expect(reports.filter((r) => r.kind === "gave_up").map((r) => r.action)).toEqual(["stop"]);
      const other = await b.subscribe(`${p}.other.*`, () => {}, { group: `${p}.h` });
      await other.ready;
      await other.close();
      expect(other.state).toBe("closed");
    });

    it("splits a group's events between its members, each once", async () => {
      const b = bus();
      const p = await carrier.prefix();
      const got: Event[] = [];
      for (let i = 0; i < 2; i++) {
        const sub = await b.subscribe(`${p}.#`, (e) => void got.push(e), { group: `${p}.g` });
        await sub.ready;
      }
      await send(b, p, 1, 2, 3, 4, 5);
      await until(() => got.length >= 5);
      await sleep(200);
      expect([...ids(got)].sort()).toEqual([1, 2, 3, 4, 5]);
    });

    it("gives a failing handler the same event again, with growing pauses, then carries on", async () => {
      const b = bus();
      const p = await carrier.prefix();
      const calls: { n: number; at: number }[] = [];
      await b.subscribe(
        `${p}.#`,
        (e) => {
          const n = (e.payload as { n: number }).n;
          calls.push({ n, at: Date.now() });
          if (n === 1 && calls.length <= 3) throw new TypeError("secret-value-in-handler-error");
        },
        { group: `${p}.g`, retry: { initialMs: 100, maxMs: 2000 } },
      );
      await send(b, p, 1, 2);
      await until(() => calls.some((c) => c.n === 2));
      expect(calls.map((c) => c.n)).toEqual([1, 1, 1, 1, 2]);
      expect(calls[1]!.at - calls[0]!.at).toBeGreaterThanOrEqual(90);
      expect(calls[2]!.at - calls[1]!.at).toBeGreaterThanOrEqual(190);
      expect(calls[3]!.at - calls[2]!.at).toBeGreaterThanOrEqual(390);
      const failed = reports.filter((r) => r.kind === "handler_failed");
      expect(failed.map((r) => [r.attempt, r.retryInMs, r.errorName])).toEqual([
        [1, 100, "TypeError"],
        [2, 200, "TypeError"],
        [3, 400, "TypeError"],
      ]);
      expect(JSON.stringify(reports)).not.toContain("secret-value");
    });

    it("skips and reports after the limit, when told to skip", async () => {
      const b = bus();
      const p = await carrier.prefix();
      const calls: number[] = [];
      await b.subscribe(
        `${p}.#`,
        (e) => {
          const n = (e.payload as { n: number }).n;
          calls.push(n);
          if (n === 1) throw new Error("nope");
        },
        { group: `${p}.g`, retry: fast, limit: { attempts: 3, then: "skip" } },
      );
      await send(b, p, 1, 2);
      await until(() => calls.includes(2));
      expect(calls).toEqual([1, 1, 1, 2]);
      expect(reports.filter((r) => r.kind === "gave_up").map((r) => [r.action, r.attempt])).toEqual([["skip", 3]]);
    });

    it("stops and reports after the limit, when told to stop, losing nothing", async () => {
      const b = bus();
      const p = await carrier.prefix();
      const calls: number[] = [];
      await b.subscribe(
        `${p}.#`,
        (e) => {
          calls.push((e.payload as { n: number }).n);
          throw new Error("nope");
        },
        { group: `${p}.g`, retry: fast, limit: { attempts: 2, then: "stop" } },
      );
      await send(b, p, 1, 2);
      await until(() => reports.some((r) => r.kind === "gave_up"));
      await sleep(600);
      expect(calls).toEqual([1, 1]);
      expect(reports.filter((r) => r.kind === "gave_up").map((r) => r.action)).toEqual(["stop"]);

      const again: Event[] = [];
      await b.subscribe(`${p}.#`, (e) => void again.push(e), { group: `${p}.g` });
      await until(() => again.length === 2);
      expect(ids(again)).toEqual([1, 2]);
    });

    it("waits for a running handler on close, and keeps its event handled", async () => {
      const b = bus();
      const p = await carrier.prefix();
      const release = gate();
      const started = gate();
      let finished = false;
      await b.subscribe(
        `${p}.#`,
        async () => {
          started.open();
          await release.opened;
          finished = true;
        },
        { group: `${p}.g` },
      );
      await send(b, p, 1);
      await started.opened;
      let closed = false;
      const closing = b.close().then(() => (closed = true));
      await sleep(200);
      expect(closed).toBe(false);
      release.open();
      await closing;
      expect(finished).toBe(true);

      const next = bus();
      const got: Event[] = [];
      await next.subscribe(`${p}.#`, (e) => void got.push(e), { group: `${p}.g` });
      await send(next, p, 2);
      await until(() => got.length > 0);
      expect(ids(got)).toEqual([2]);
    });

    it("redelivers an event whose handler had not succeeded at close", async () => {
      const b = bus();
      const p = await carrier.prefix();
      let calls = 0;
      await b.subscribe(
        `${p}.#`,
        () => {
          calls++;
          throw new Error("nope");
        },
        { group: `${p}.g`, retry: { initialMs: 60_000, maxMs: 60_000 } },
      );
      await send(b, p, 1);
      await until(() => calls === 1);
      await b.close();
      const next = bus();
      const got: Event[] = [];
      await next.subscribe(`${p}.#`, (e) => void got.push(e), { group: `${p}.g` });
      await until(() => got.length === 1);
      expect(ids(got)).toEqual([1]);
    });

    it("refuses publish and subscribe once closed", async () => {
      const b = bus();
      const p = await carrier.prefix();
      await b.close();
      await expect(send(b, p, 1)).rejects.toBeInstanceOf(BusClosedError);
      await expect(b.subscribe(`${p}.#`, () => {}, { group: "g" })).rejects.toBeInstanceOf(BusClosedError);
    });

    it("refuses options that would drop events silently", async () => {
      const b = bus();
      const p = await carrier.prefix();
      const sub = (options: object) => b.subscribe(`${p}.#`, () => {}, options as never);
      await expect(sub({})).rejects.toThrow(/group/);
      await expect(sub({ group: "g", start: "newest" })).rejects.toThrow(/start/);
      await expect(sub({ group: "g", limit: { attempts: 3 } })).rejects.toThrow(/stop.*skip/);
      await expect(sub({ group: "g", limit: { attempts: 0, then: "skip" } })).rejects.toThrow(/attempts/);
      await expect(sub({ group: "g", retry: { initialMs: 0 } })).rejects.toThrow(/initialMs/);
    });

    it("refuses a second pattern in one group", async () => {
      const b = bus();
      const p = await carrier.prefix();
      await b.subscribe(`${p}.record.*`, () => {}, { group: `${p}.g` });
      await expect(b.subscribe(`${p}.other.*`, () => {}, { group: `${p}.g` })).rejects.toThrow(/pattern/);
    });
  });
}
