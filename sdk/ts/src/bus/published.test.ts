import { describe, expect, it, vi } from "vitest";

import { Outbox, published } from "./published";

describe("published", () => {
  it("has nothing to wait for when publish answers nothing", async () => {
    await published(undefined, 1);
  });

  it("gives up on a publisher that never answers", async () => {
    await expect(published(new Promise(() => {}), 20)).rejects.toThrow(/not published after 20 ms/);
  });

  it("leaves no unhandled rejection when the publisher fails after that", async () => {
    let fail!: (error: Error) => void;
    const late = new Promise<void>((_, reject) => (fail = reject));
    await expect(published(late, 1)).rejects.toThrow(/not published/);
    fail(new Error("late"));
    await new Promise((resolve) => setImmediate(resolve));
  });

  it("stops waiting on a signal, leaving no timer behind", async () => {
    vi.useFakeTimers();
    try {
      const outbox = new Outbox();
      const failed = vi.fn();
      const again = new AbortController();
      outbox.send(() => new Promise(() => {}), failed);
      const flushed = outbox.flush(again.signal);
      again.abort();
      await flushed;
      expect(failed).toHaveBeenCalledOnce();
      expect(vi.getTimerCount()).toBe(0);
    } finally {
      vi.useRealTimers();
    }
  });

  it("tells of a throw and of a rejection, and waits for the rest", async () => {
    const outbox = new Outbox();
    const failed = vi.fn();
    let done = false;
    outbox.send(() => {
      throw new Error("thrown");
    }, failed);
    outbox.send(() => Promise.reject(new Error("rejected")), failed);
    outbox.send(() => new Promise<void>((r) => setTimeout(r, 30)).then(() => (done = true)), failed);
    await outbox.flush();
    expect(done).toBe(true);
    expect(failed.mock.calls.map(([error]) => (error as Error).message)).toEqual(["thrown", "rejected"]);
  });
});
