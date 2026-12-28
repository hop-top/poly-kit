/** What every carrier does with an event; not part of the public surface. */
import {
  PublishError,
  type Handler,
  type PublishErrorKind,
  type Report,
  type ReportHandler,
  type SubscribeOptions,
} from "./bus";
import { decodeCloudEvent, encodeCloudEvent, CloudEventError } from "./cloudevents";
import type { Event } from "./event";
import { matchTopic, validate, validateTopic } from "./topic";

export interface Sub {
  pattern: string;
  handler: Handler;
  group: string;
  start: "earliest" | "latest";
  initialMs: number;
  maxMs: number;
  limit?: { attempts: number; then: "stop" | "skip" };
  slowAfterMs: number;
}

/**
 * The first two parts of a name or pattern, which a carrier routes by. Both
 * carriers hold to this, so a test refuses what a broker would.
 */
export function routeOf(name: string): string {
  const [first, second] = name.split(".");
  const literal = /^[a-z][a-z0-9_]*$/;
  if (!first || !second || !literal.test(first) || !literal.test(second)) {
    throw new Error("bus: the first two parts of a name or pattern must be names, without wildcards");
  }
  // Kafka refuses two topics that differ only in "." and "_".
  if (second.includes("_")) throw new Error("bus: the second part of a name or pattern must not contain _");
  return `${first}.${second}`;
}

/** Refuses a pattern no published name can match: its events would be lost. */
function checkPattern(pattern: string): void {
  const parts = pattern.split(".");
  const open = parts.at(-1) === "#";
  if (open) parts.pop();
  const fail = (): never => {
    throw new Error(
      "bus: the pattern can match no event: names are four parts of a-z, 0-9 and _, the last past tense",
    );
  };
  if (open ? parts.length > 4 : parts.length !== 4) fail();
  if (!parts.every((part) => part === "*" || /^[a-z][a-z0-9_]*$/.test(part))) fail();
  const action = parts[3];
  if (action && action !== "*") {
    try {
      validateTopic(`a.b.c.${action}`);
    } catch {
      fail();
    }
  }
}

export const positive = (n: unknown, name: string): number => {
  if (typeof n !== "number" || !Number.isInteger(n) || n < 1) {
    throw new Error(`bus: ${name} must be a positive integer`);
  }
  return n;
};

// A timer past 2^31-1 ms fires at once. 30 s short of that: the Kafka carrier
// adds as much to slowAfterMs for the broker, which takes 32 bits.
const LONGEST_MS = 2 ** 31 - 1 - 30_000;

/** A positive number of milliseconds a timer can hold. */
export const duration = (n: unknown, name: string): number => {
  const ms = positive(n, name);
  if (ms > LONGEST_MS) throw new Error(`bus: ${name} must be at most ${LONGEST_MS} ms (about 24 days)`);
  return ms;
};

export function resolveSubscription(pattern: string, handler: Handler, options: SubscribeOptions): Sub {
  const { group, start = "earliest", retry = {}, limit } = options;
  routeOf(pattern);
  checkPattern(pattern);
  const slowAfterMs = duration(options.slowAfterMs ?? 60_000, "slowAfterMs");
  if (!group) throw new Error("bus: subscribe needs a group");
  if (start !== "earliest" && start !== "latest") {
    throw new Error('bus: start must be "earliest" or "latest"');
  }
  const initialMs = duration(retry.initialMs ?? 1000, "retry.initialMs");
  const maxMs = duration(retry.maxMs ?? Math.max(30_000, initialMs), "retry.maxMs");
  if (limit) {
    positive(limit.attempts, "limit.attempts");
    if (limit.then !== "stop" && limit.then !== "skip") {
      throw new Error('bus: limit.then must be "stop" or "skip"');
    }
  }
  return { pattern, handler, group, start, initialMs, maxMs, limit, slowAfterMs };
}

/** Doubling pause before the attempt after `attempt`. */
export const backoff = (attempt: number, initialMs: number, maxMs: number): number =>
  Math.min(maxMs, initialMs * 2 ** Math.min(attempt - 1, 30));

/** Refuses a name Kit would not publish. */
export function checkName(topic: string): void {
  validate(topic);
  validateTopic(topic);
  routeOf(topic);
}

/**
 * Encodes an event for publishing, refusing names Kit would not make. What
 * fails here will fail every time: "refused".
 */
export function encodeForPublish(event: Event): string {
  try {
    checkName(event.topic);
    return encodeCloudEvent(event);
  } catch (error) {
    const { message } = error as Error;
    throw new PublishError(`publish refused: ${message}`, "refused", { name: errorSummary(error).errorName });
  }
}

const token = (value: unknown): string | undefined =>
  typeof value === "string" && /^[A-Za-z0-9_]{1,64}$/.test(value) ? value : undefined;

/** An error's class and code: its text may hold anything. */
export function errorSummary(error: unknown): { errorName: string; errorCode?: string } {
  const e = (error ?? {}) as { name?: unknown; type?: unknown; code?: unknown; cause?: any };
  const errorCode = token(e.type) ?? token(e.code) ?? token(e.cause?.type) ?? token(e.cause?.code);
  return { errorName: token(e.name) ?? "Error", ...(errorCode && { errorCode }) };
}

// The broker's answer about the event itself: it will not change.
const REFUSED = new Set([
  "MESSAGE_TOO_LARGE",
  "RECORD_LIST_TOO_LARGE",
  "INVALID_RECORD",
  "POLICY_VIOLATION",
  "INVALID_TOPIC_EXCEPTION",
]);
const UNREACHABLE = new Set([
  ..."ECONNREFUSED ECONNRESET ETIMEDOUT EHOSTUNREACH ENETUNREACH ENOTFOUND EAI_AGAIN EPIPE".split(" "),
  "LEADER_NOT_AVAILABLE",
  "NOT_LEADER_FOR_PARTITION",
  "BROKER_NOT_AVAILABLE",
  "NOT_ENOUGH_REPLICAS",
  "NOT_ENOUGH_REPLICAS_AFTER_APPEND",
  "REQUEST_TIMED_OUT",
  "NETWORK_EXCEPTION",
]);
const UNREACHABLE_ERRORS = new Set(
  ["ConnectionError", "ConnectionClosedError", "RequestTimeoutError", "BrokerNotFound", "MetadataNotLoaded"].map(
    (name) => `KafkaJS${name}`,
  ),
);

export function publishKind(error: unknown): PublishErrorKind {
  const { errorName, errorCode } = errorSummary(error);
  if (errorCode) {
    if (REFUSED.has(errorCode)) return "refused";
    return UNREACHABLE.has(errorCode) ? "unreachable" : "unknown";
  }
  const cause = errorSummary((error as { cause?: unknown } | undefined)?.cause).errorName;
  return UNREACHABLE_ERRORS.has(errorName) || UNREACHABLE_ERRORS.has(cause) ? "unreachable" : "unknown";
}

export function publishError(to: string, error: unknown): PublishError {
  const { errorName, errorCode } = errorSummary(error);
  const code = errorCode ? ` (${errorCode})` : "";
  return new PublishError(`publish to ${to} failed: ${errorName}${code}`, publishKind(error), {
    name: errorName,
    ...(errorCode && { code: errorCode }),
  });
}

export type Emit = (report: Omit<Report, "message">) => void;

const WHAT: Record<Report["kind"], string> = {
  handler_failed: "handler failed",
  handler_slow: "handler still running",
  abandoned: "left a handler running at close",
  gave_up: "gave up on an event",
  unreadable: "skipped an unreadable message",
  carrier_error: "carrier error",
  dropped: "dropped events",
};

export function reporter(onReport: ReportHandler = (r) => console.warn(r.message)): Emit {
  return (fields) => {
    const details = Object.entries(fields)
      .filter(([key, value]) => key !== "kind" && value !== undefined)
      .map(([key, value]) => `${key}=${String(value)}`);
    const report: Report = { ...fields, message: `bus: ${WHAT[fields.kind]}: ${details.join(" ")}` };
    const failed = (error: unknown): void =>
      console.warn(`${report.message} (the report handler threw ${errorSummary(error).errorName})`);
    try {
      // An async report handler must not take the process down.
      const result = onReport(report) as unknown;
      if (typeof (result as PromiseLike<void> | undefined)?.then === "function") {
        (result as PromiseLike<void>).then(undefined, failed);
      }
    } catch (error) {
      failed(error);
    }
  };
}

export type Outcome = { kind: "done" } | { kind: "retry"; delayMs: number } | { kind: "stop" };

/** What a report says about the event being handled. */
export type About = Omit<Report, "kind" | "message">;

export interface Watch {
  handling(about: About): void;
  /** The handler has run for `slowAfterMs`. */
  slow(): void;
}

export interface Position {
  carrierTopic?: string;
  partition?: number;
  offset?: string;
}

/** Reads one message and hands it to the handler; says what comes next. */
export async function deliver(
  sub: Sub,
  value: string | Uint8Array | null,
  attempt: number,
  at: Position,
  emit: Emit,
  watch: Watch,
): Promise<Outcome> {
  let event: Event;
  try {
    if (value === null) throw new CloudEventError("", "no value");
    event = decodeCloudEvent(value);
  } catch (error) {
    // The reason quotes values from the message: keep the rule only.
    const errorCode = error instanceof CloudEventError ? error.reason.replace(/ ".*/s, "") : undefined;
    emit({
      kind: "unreadable",
      group: sub.group,
      ...at,
      action: "skip",
      errorName: errorSummary(error).errorName,
      errorCode,
    });
    return { kind: "done" };
  }
  if (!matchTopic(event.topic, sub.pattern)) return { kind: "done" };
  // Taken before the handler runs, which may change the event.
  const about = {
    group: sub.group,
    ...at,
    eventId: /^evt_[0-9a-z]{26}$/.test(event.id ?? "") ? event.id : undefined,
    topic: /^[a-z0-9_.]{1,128}$/.test(event.topic) ? event.topic : undefined,
    attempt,
  };
  watch.handling(about);
  const slow = setTimeout(() => {
    emit({ kind: "handler_slow", ...about });
    watch.slow();
  }, sub.slowAfterMs);
  slow.unref();
  try {
    await sub.handler(event);
    return { kind: "done" };
  } catch (error) {
    const failed = { ...about, ...errorSummary(error) };
    if (sub.limit && attempt >= sub.limit.attempts) {
      emit({ kind: "gave_up", action: sub.limit.then, ...failed });
      return sub.limit.then === "skip" ? { kind: "done" } : { kind: "stop" };
    }
    const delayMs = backoff(attempt, sub.initialMs, sub.maxMs);
    emit({ kind: "handler_failed", action: "retry", retryInMs: delayMs, ...failed });
    return { kind: "retry", delayMs };
  } finally {
    clearTimeout(slow);
  }
}
