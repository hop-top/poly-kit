import { describe, expect, it, vi } from "vitest";

import { BusClosedError, type Bus, type Report } from "./bus";
import { describeContract, gate, sleep, until } from "./contract.testkit";
import { createEvent } from "./event";
import { createMemoryBus, createMemoryCarrier } from "./memory";

let shared = createMemoryCarrier();
let n = 0;
// These wait on real pauses.
vi.setConfig({ testTimeout: 30_000 });

describeContract("memory", {
  bus: (onReport, options) => createMemoryBus({ carrier: shared, onReport, ...options }),
  prefix: async () => `kit.mem${++n}`,
  reset: () => (shared = createMemoryCarrier()),
});

describe("memory bus reports", () => {
  it("reports to the console when no reporter is given, without the error's text", async () => {
    const warn = vi.spyOn(console, "warn").mockImplementation(() => {});
    const bus = createMemoryBus();
    await bus.subscribe(
      "kit.test.#",
      () => {
        throw new Error("secret-value");
      },
      { group: "g", limit: { attempts: 1, then: "skip" } },
    );
    await bus.publish(createEvent("kit.test.record.created", "kit.test", { n: 1 }, { subject: "secret-subject" }));
    await until(() => warn.mock.calls.length > 0);
    const text = warn.mock.calls.flat().join(" ");
    expect(text).toContain("kit.test.record.created");
    expect(text).not.toContain("secret");
    await bus.close();
    warn.mockRestore();
  });

  it("keeps delivering when the reporter throws", async () => {
    const warn = vi.spyOn(console, "warn").mockImplementation(() => {});
    const bus = createMemoryBus({
      onReport: () => {
        throw new Error("reporter broke");
      },
    });
    let calls = 0;
    await bus.subscribe(
      "kit.test.#",
      () => {
        if (++calls === 1) throw new Error("once");
      },
      { group: "g", retry: { initialMs: 10 } },
    );
    await bus.publish(createEvent("kit.test.record.created", "kit.test", 1));
    await until(() => calls === 2);
    await bus.close();
    warn.mockRestore();
  });
});

describe("memory bus", () => {
  it("survives a reporter that rejects", async () => {
    const warn = vi.spyOn(console, "warn").mockImplementation(() => {});
    const bus = createMemoryBus({ onReport: (async () => Promise.reject(new Error("reporter broke"))) as never });
    let calls = 0;
    await bus.subscribe(
      "kit.test.#",
      () => {
        if (++calls === 1) throw new Error("once");
      },
      { group: "g", retry: { initialMs: 10 } },
    );
    await bus.publish(createEvent("kit.test.record.created", "kit.test", 1));
    await until(() => calls === 2 && warn.mock.calls.length > 0);
    await bus.close();
    warn.mockRestore();
  });

  it.each([new Map([["a", 1]]), new Set([1]), new ArrayBuffer(2), new DataView(new ArrayBuffer(2))])(
    "refuses a payload that would arrive empty: %o",
    async (payload) => {
      const bus = createMemoryBus();
      for (const value of [payload, { nested: payload }]) {
        await expect(bus.publish(createEvent("kit.test.record.created", "kit.test", value))).rejects.toThrow(
          /not JSON-encodable/,
        );
      }
      await bus.close();
    },
  );
});

describe("memory bus, two members", () => {
  it("loses nothing when the member that first failed an event leaves", async () => {
    const carrier = createMemoryCarrier();
    const first = createMemoryBus({ carrier, onReport: () => {} });
    const second = createMemoryBus({ carrier, onReport: () => {} });
    const publish = (n: number) =>
      first.publish(createEvent("kit.test.record.created", "kit.test", { n }, { subject: "a" }));
    let failed = 0;
    await first.subscribe(
      "kit.test.#",
      () => {
        failed++;
        throw new Error("once");
      },
      { group: "g", retry: { initialMs: 50 } },
    );
    await publish(1);
    await until(() => failed === 1);
    // Subject "a" belongs to the second member of two, so the retry is its.
    const release = gate();
    const handled: number[] = [];
    await second.subscribe(
      "kit.test.#",
      async (e) => {
        handled.push((e.payload as { n: number }).n);
        if (handled.length === 1) await release.opened;
      },
      { group: "g", slowAfterMs: 50 },
    );
    await until(() => handled.length === 1);
    await publish(2);
    await publish(3);
    await first.close();
    await sleep(100);
    release.open();
    await until(() => handled.includes(3), 3000, "the last event");
    await sleep(100);
    expect(handled).toEqual([1, 2, 3]);
    await second.close();
  });
});

describe("a time no timer can hold", () => {
  const never = 2 ** 31 - 30_000;
  const message = /at most 2147453647 ms/;

  it("is refused as closeTimeoutMs", () => {
    expect(() => createMemoryBus({ closeTimeoutMs: never })).toThrow(message);
  });

  it.each([
    { slowAfterMs: never },
    { retry: { initialMs: never } },
    { slowAfterMs: 2 ** 31 },
    { retry: { maxMs: never } },
    { slowAfterMs: Number.MAX_SAFE_INTEGER },
  ])("is refused in %o", async (options) => {
    const bus = createMemoryBus();
    await expect(bus.subscribe("kit.test.#", () => {}, { group: "g", ...options })).rejects.toThrow(message);
    await bus.close();
  });

  it("is not refused at the limit", async () => {
    const bus = createMemoryBus({ closeTimeoutMs: 2_147_453_647 });
    await bus.subscribe("kit.test.#", () => {}, { group: "g", slowAfterMs: 2_147_453_647 });
    await bus.close();
  });
});

describe("memory bus as the in-process bus", () => {
  const event = (n: number, subject?: string) =>
    createEvent("kit.test.record.created", "kit.test", { n }, subject ? { subject } : {});

  it("delivers what publish took before close resolves", async () => {
    const bus = createMemoryBus();
    const got: number[] = [];
    await bus.subscribe(
      "kit.test.#",
      async (e) => {
        await sleep(5);
        got.push((e.payload as { n: number }).n);
      },
      { group: "g" },
    );
    for (const n of [1, 2, 3]) await bus.publish(event(n));
    await bus.close();
    expect(got).toEqual([1, 2, 3]);
  });

  it("does not wait at close for a failed event's pause, or what is behind it", async () => {
    const bus = createMemoryBus({ onReport: () => {} });
    let calls = 0;
    await bus.subscribe(
      "kit.test.#",
      () => {
        calls++;
        throw new Error("nope");
      },
      { group: "g", retry: { initialMs: 60_000 } },
    );
    await bus.publish(event(1, "a"));
    await bus.publish(event(2, "a"));
    const started = Date.now();
    await bus.close();
    expect(Date.now() - started).toBeLessThan(2000);
    expect(calls).toBe(2);
  });

  it("keeps only the newest events for a group that is not there", async () => {
    const carrier = createMemoryCarrier({ retain: 2 });
    const bus = createMemoryBus({ carrier });
    const gone = await bus.subscribe("kit.test.#", () => {}, { group: "gone" });
    await gone.close();
    for (const n of [1, 2, 3, 4]) await bus.publish(event(n));
    const late: number[] = [];
    const back: number[] = [];
    await bus.subscribe("kit.test.#", (e) => void late.push((e.payload as { n: number }).n), { group: "late" });
    await bus.subscribe("kit.test.#", (e) => void back.push((e.payload as { n: number }).n), { group: "gone" });
    await until(() => late.length === 2 && back.length === 2);
    expect([late, back]).toEqual([
      [3, 4],
      [3, 4],
    ]);
    await bus.close();
  });

  it("holds no event back behind a failed one without a subject", async () => {
    const bus = createMemoryBus({ carrier: createMemoryCarrier({ retain: 1 }), onReport: () => {} });
    const seen: number[] = [];
    await bus.subscribe(
      "kit.test.#",
      (e) => {
        const n = (e.payload as { n: number }).n;
        seen.push(n);
        if (n === 1) throw new Error("nope");
      },
      { group: "g", retry: { initialMs: 60_000 } },
    );
    for (const n of [1, 2, 3]) await bus.publish(event(n));
    await until(() => seen.length === 3, 2000, "every event");
    expect(seen).toEqual([1, 2, 3]);
    await bus.close();
  });

  it.each([0, -1, 1.5])("refuses to retain %s events", (retain) => {
    expect(() => createMemoryCarrier({ retain })).toThrow(/retain/);
  });
});

describe("memory bus: nothing lost without a word", () => {
  const event = (n: number, subject?: string) =>
    createEvent("kit.test.record.created", "kit.test", { n }, subject ? { subject } : {});
  const numbers = (into: number[]) => (e: { payload?: unknown }) => void into.push((e.payload as { n: number }).n);
  const fail = () => {
    throw new Error("nope");
  };
  /** Holds the thread, as a handler without I/O does. */
  const spin = (ms: number): void => {
    const end = performance.now() + ms;
    while (performance.now() < end);
  };
  const reporting = () => {
    const reports: Report[] = [];
    return {
      onReport: (r: Report) => void reports.push(r),
      dropped: () => reports.filter((r) => r.kind === "dropped").map((r) => [r.group, r.count]),
      lost: () => reports.filter((r) => r.kind === "dropped").reduce((n, r) => n + r.count!, 0),
    };
  };

  it("refuses a publish made once close() is called", async () => {
    const bus = createMemoryBus();
    const got: number[] = [];
    await bus.subscribe("kit.test.#", numbers(got), { group: "g" });
    const closing = bus.close();
    await expect(bus.publish(event(1))).rejects.toBeInstanceOf(BusClosedError);
    await closing;
    expect(got).toEqual([]);
  });

  it("refuses one from outside while close() delivers, and takes a handler's", async () => {
    const bus = createMemoryBus();
    const got: number[] = [];
    const release = gate();
    await bus.subscribe(
      "kit.test.#",
      async (e) => {
        const n = (e.payload as { n: number }).n;
        got.push(n);
        if (n === 1) {
          await release.opened;
          await bus.publish(event(2));
        }
      },
      { group: "g" },
    );
    await bus.publish(event(1));
    await until(() => got.length === 1);
    const closing = bus.close();
    await expect(bus.publish(event(3))).rejects.toBeInstanceOf(BusClosedError);
    release.open();
    await closing;
    expect(got).toEqual([1, 2]);
  });

  it("reports what it drops for a group that is not there, and what a new group never gets", async () => {
    const r = reporting();
    const bus = createMemoryBus({ carrier: createMemoryCarrier({ retain: 2 }), onReport: r.onReport });
    await (await bus.subscribe("kit.test.#", () => {}, { group: "gone" })).close();
    for (const n of [1, 2, 3, 4, 5]) await bus.publish(event(n));
    await sleep(20);
    expect(r.dropped()).toEqual([["gone", 3]]);
    await bus.subscribe("kit.test.#", () => {}, { group: "late" });
    await sleep(20);
    expect(r.dropped().at(-1)).toEqual(["late", 3]);
    await bus.subscribe("kit.other.#", () => {}, { group: "other" });
    await sleep(20);
    expect(r.dropped()).toHaveLength(2);
    await bus.close();
  });

  it("keeps the event a stop limit left unhandled, whatever it drops", async () => {
    const r = reporting();
    const bus = createMemoryBus({ carrier: createMemoryCarrier({ retain: 3 }), onReport: r.onReport });
    const sub = await bus.subscribe("kit.test.#", fail, { group: "g", limit: { attempts: 1, then: "stop" } });
    await bus.publish(event(1, "a"));
    await until(() => sub.state === "stopped");
    for (const n of [2, 3, 4, 5, 6]) await bus.publish(event(n, "a"));
    const got: number[] = [];
    await bus.subscribe("kit.test.#", numbers(got), { group: "g" });
    await until(() => got.length === 3);
    expect(got).toEqual([1, 5, 6]);
    expect(r.lost()).toBe(3);
    await bus.close();
  });

  it("bounds the backlog a group's last member leaves, and says so", async () => {
    const r = reporting();
    const bus = createMemoryBus({ carrier: createMemoryCarrier({ retain: 2 }), onReport: r.onReport });
    const sub = await bus.subscribe("kit.test.#", fail, { group: "g", retry: { initialMs: 60_000 } });
    for (const n of [1, 2, 3, 4, 5, 6]) await bus.publish(event(n, "a"));
    await sleep(20);
    await sub.close();
    await sleep(20);
    expect(r.dropped()).toEqual([["g", 4]]);
    const got: number[] = [];
    await bus.subscribe("kit.test.#", numbers(got), { group: "g" });
    await until(() => got.length === 2);
    expect(got).toEqual([5, 6]);
    await bus.close();
  });

  it("tries a failed event once more at close, so a passing fault loses nothing", async () => {
    const r = reporting();
    const bus = createMemoryBus({ onReport: r.onReport });
    const got: number[] = [];
    let failed = false;
    await bus.subscribe(
      "kit.test.#",
      (e) => {
        if (!failed) {
          failed = true;
          throw new Error("once");
        }
        numbers(got)(e);
      },
      { group: "g", retry: { initialMs: 60_000 } },
    );
    for (const n of [1, 2, 3, 4]) await bus.publish(event(n, "a"));
    await bus.close();
    expect(got).toEqual([1, 2, 3, 4]);
    expect(r.lost()).toBe(0);
  });

  it("does so too for an event that had failed before close", async () => {
    const bus = createMemoryBus({ onReport: () => {} });
    let calls = 0;
    await bus.subscribe(
      "kit.test.#",
      () => {
        if (++calls === 1) throw new Error("once");
      },
      { group: "g", retry: { initialMs: 60_000 } },
    );
    await bus.publish(event(1));
    await until(() => calls === 1);
    await bus.close();
    expect(calls).toBe(2);
  });

  it("reports, at close, what each group is left with", async () => {
    const r = reporting();
    const bus = createMemoryBus({ onReport: r.onReport });
    await bus.subscribe("kit.test.#", fail, { group: "g", retry: { initialMs: 60_000 } });
    await bus.subscribe("kit.test.#", () => {}, { group: "fine" });
    for (const n of [1, 2, 3, 4]) await bus.publish(event(n, "a"));
    await bus.close();
    expect(r.dropped()).toEqual([["g", 4]]);
  });

  it("holds closeTimeoutMs against a handler that never waits", async () => {
    const r = reporting();
    const bus = createMemoryBus({ closeTimeoutMs: 50, onReport: r.onReport });
    let handled = 0;
    await bus.subscribe(
      "kit.test.#",
      () => {
        handled++;
        spin(1);
      },
      { group: "g" },
    );
    for (let n = 0; n < 1500; n++) await bus.publish(event(n));
    const started = Date.now();
    await bus.close();
    expect(Date.now() - started).toBeLessThan(700);
    expect(handled + r.lost()).toBe(1500);
  });

  it("closes although a handler publishes again for every event", async () => {
    const bus = createMemoryBus({ closeTimeoutMs: 50, onReport: () => {} });
    let handled = 0;
    await bus.subscribe(
      "kit.test.#",
      async () => {
        spin(0.2);
        // Bounded so that a bus that cannot close fails here, not hangs.
        if (++handled < 10_000) await bus.publish(event(handled));
      },
      { group: "g" },
    );
    await bus.publish(event(0));
    const started = Date.now();
    await bus.close();
    expect(Date.now() - started).toBeLessThan(700);
  });
});

describe("memory bus: close() and reports, across groups", () => {
  const event = (n: number, object = "record") =>
    createEvent(`kit.test.${object}.created`, "kit.test", { n }, { subject: "a" });
  const n = (e: { payload?: unknown }) => (e.payload as { n: number }).n;
  const collect = () => {
    const reports: Report[] = [];
    return { reports, onReport: (r: Report) => void reports.push(r) };
  };
  const of = (reports: Report[], kind: Report["kind"]) =>
    reports.filter((r) => r.kind === kind).map((r) => [r.group, r.count]);

  it("tries a failed event once more for every group", async () => {
    const { reports, onReport } = collect();
    const bus = createMemoryBus({ onReport });
    const got: Record<string, number[]> = { mail: [], audit: [] };
    for (const group of ["mail", "audit"]) {
      let failed = false;
      await bus.subscribe(
        "kit.test.#",
        (e) => {
          if (!failed) {
            failed = true;
            throw new Error("once");
          }
          got[group]!.push(n(e));
        },
        { group, retry: { initialMs: 60_000 } },
      );
    }
    await bus.publish(event(1));
    await bus.publish(event(2));
    await bus.close();
    expect(got).toEqual({ mail: [1, 2], audit: [1, 2] });
    expect(of(reports, "dropped")).toEqual([]);
  });

  it("delivers what a handler of a subscription already closing publishes", async () => {
    const { reports, onReport } = collect();
    const bus = createMemoryBus({ onReport });
    const release = gate();
    const started = gate();
    const next: number[] = [];
    const first = await bus.subscribe(
      "kit.test.record.*",
      async () => {
        started.open();
        await release.opened;
        await bus.publish(event(2, "follow"));
      },
      { group: "first" },
    );
    await bus.subscribe("kit.test.follow.*", (e) => void next.push(n(e)), { group: "next" });
    await bus.publish(event(1));
    await started.opened;
    const leaving = first.close();
    const closing = bus.close();
    await sleep(20);
    release.open();
    await Promise.all([leaving, closing]);
    expect(next).toEqual([2]);
    expect(of(reports, "dropped")).toEqual([]);
  });

  it("reports a burst of drops once per group, and the rest at close", async () => {
    const { reports, onReport } = collect();
    const bus = createMemoryBus({ carrier: createMemoryCarrier({ retain: 2 }), onReport });
    for (const group of ["a", "b"]) await (await bus.subscribe("kit.test.#", () => {}, { group })).close();
    for (let i = 0; i < 500; i++) await bus.publish(event(i));
    await sleep(20);
    expect(of(reports, "dropped")).toEqual([
      ["a", 498],
      ["b", 498],
    ]);
    await bus.publish(event(500));
    await bus.close();
    // The one dropped, and the two still waiting.
    expect(of(reports, "dropped").slice(2)).toEqual([
      ["a", 3],
      ["b", 3],
    ]);
  });

  it("does not loop when the report handler publishes what gets dropped", async () => {
    let drops = 0;
    let published = 0;
    const bus: Bus = createMemoryBus({
      carrier: createMemoryCarrier({ retain: 1 }),
      onReport: async (r) => {
        // Bounded so that a bus that loops fails here, not hangs.
        if (r.kind !== "dropped" || ++drops > 200) return;
        published++;
        await bus.publish(event(-1));
      },
    });
    await (await bus.subscribe("kit.test.#", () => {}, { group: "gone" })).close();
    await bus.publish(event(1));
    await bus.publish(event(2));
    await sleep(100);
    expect([drops, published]).toEqual([1, 1]);
    await bus.close();
    // What the handler's own publish pushed out is counted at close.
    expect(drops).toBe(2);
  });

  it("reports a hung handler's event once", async () => {
    const { reports, onReport } = collect();
    const bus = createMemoryBus({ onReport, closeTimeoutMs: 50 });
    let calls = 0;
    await bus.subscribe(
      "kit.test.#",
      () => {
        calls++;
        return new Promise<void>(() => {});
      },
      { group: "g" },
    );
    await bus.publish(event(1));
    await until(() => calls === 1);
    await bus.publish(event(2));
    await bus.close();
    expect(reports.filter((r) => r.kind === "abandoned")).toHaveLength(1);
    expect(of(reports, "dropped")).toEqual([["g", 1]]);
  });
});
