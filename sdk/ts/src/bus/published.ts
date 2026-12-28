/** Waiting on someone else's publisher; not part of the public surface. */

/** How long a kit module waits for one event of its own. */
export const PUBLISH_WAIT_MS = 10_000;

/**
 * Waits for what a `publish` call returned, when that is a promise: a
 * publisher that answers nothing has finished already. Rejects with the
 * publisher's error, once `ms` have passed, or when a canceller put in
 * `cancels` is called; a later rejection is then ignored, never unhandled.
 */
export async function published(
  result: unknown,
  ms = PUBLISH_WAIT_MS,
  cancels?: Set<() => void>,
): Promise<void> {
  if (typeof (result as PromiseLike<unknown> | undefined)?.then !== "function") return;
  let timer: NodeJS.Timeout | undefined;
  let cancel!: () => void;
  const late = new Promise<never>((_, reject) => {
    timer = setTimeout(() => reject(new Error(`still not published after ${ms} ms`)), ms);
    cancel = () => reject(new Error("not published, and no longer waited for"));
  });
  cancels?.add(cancel);
  try {
    await Promise.race([result, late]);
  } finally {
    clearTimeout(timer);
    cancels?.delete(cancel);
  }
}

/** The events one run has out, so it can wait for them before it returns. */
export class Outbox {
  private out: Promise<void>[] = [];
  private readonly cancels = new Set<() => void>();

  /** Publishes without waiting; `failed` hears of a throw, rejection or timeout. */
  send(publish: () => unknown, failed: (error: unknown) => void): void {
    try {
      const result = publish();
      this.out.push(published(result, PUBLISH_WAIT_MS, this.cancels).catch(failed));
    } catch (error) {
      failed(error);
    }
  }

  /**
   * Resolves once every event sent is published or reported. Never rejects.
   * When `abort` aborts, those still out are reported and not waited for.
   */
  async flush(abort?: AbortSignal): Promise<void> {
    const cancel = (): void => this.cancels.forEach((one) => one());
    if (abort?.aborted) cancel();
    else abort?.addEventListener("abort", cancel, { once: true });
    await Promise.all(this.out.splice(0));
    abort?.removeEventListener("abort", cancel);
  }
}
