import { describe, expect, it, vi } from "vitest";

import { describeContract, gate, sleep, until } from "./contract.testkit";
import { createEvent } from "./event";
import { createMemoryBus, createMemoryCarrier } from "./memory";

let shared = createMemoryCarrier();
let n = 0;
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
