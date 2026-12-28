/** What a carrier promises; see the package README. */
import type { Event } from "./event";

export type Handler = (event: Event) => void | Promise<void>;

export interface SubscribeOptions {
  /** Members of a group share its events; a group has one pattern. */
  group: string;
  /** Where a group with no position starts. Default "earliest". */
  start?: "earliest" | "latest";
  /** Pauses before a failed event is given again: doubling, capped. */
  retry?: { initialMs?: number; maxMs?: number };
  /**
   * Give up on an event after this many attempts: "skip" it, or "stop" the
   * subscription with the event unhandled. Without a limit, retry for ever.
   */
  limit?: { attempts: number; then: "stop" | "skip" };
  /**
   * A handler still running after this is reported, and no longer holds back
   * events that need not wait for it. Default 60 s.
   */
  slowAfterMs?: number;
}

/**
 * "starting": not joined, or joining again after a fault. "stopped": gave up
 * on an event with `then: "stop"`, and delivers nothing more.
 */
export type SubscriptionState = "starting" | "running" | "stopped" | "closed";

export interface Subscription {
  readonly state: SubscriptionState;
  /**
   * Resolves when the subscription has joined and, for "latest", its position
   * is fixed. Rejects with BusClosedError if closed before that.
   */
  readonly ready: Promise<void>;
  /** Stops delivery, waiting for running handlers for a bounded time. */
  close(): Promise<void>;
}

export interface Bus {
  /** Resolves only once the carrier has the event. */
  publish(event: Event): Promise<void>;
  subscribe(pattern: string, handler: Handler, options: SubscribeOptions): Promise<Subscription>;
  /**
   * Waits for publishes and, up to `closeTimeoutMs`, for running handlers,
   * then disconnects. An event whose handler is left running is reported and
   * not committed. The memory carrier, which has nowhere to leave an event,
   * first delivers what it has taken, tries what failed once more, reports
   * what is left, and refuses a publish that no handler it waits for made.
   */
  close(): Promise<void>;
}

/**
 * What a bus reports. Never holds a payload, subject, key, address, login
 * or the text of an error.
 */
export interface Report {
  kind: "handler_failed" | "handler_slow" | "abandoned" | "gave_up" | "unreadable" | "carrier_error" | "dropped";
  message: string;
  group: string;
  /** Where the carrier holds the event. */
  carrierTopic?: string;
  partition?: number;
  offset?: string;
  eventId?: string;
  topic?: string;
  attempt?: number;
  action?: "retry" | "skip" | "stop";
  retryInMs?: number;
  errorName?: string;
  errorCode?: string;
  /** How many events a "dropped" report is about. */
  count?: number;
}

export type ReportHandler = (report: Report) => void;

export class BusClosedError extends Error {
  constructor() {
    super("bus: closed");
    this.name = "BusClosedError";
  }
}

/**
 * "refused": the broker will not take this event as it is. "unreachable": it
 * could not be asked. "unknown": anything else. Only "refused" is final.
 */
export type PublishErrorKind = "refused" | "unreachable" | "unknown";

export class PublishError extends Error {
  declare readonly cause: { name: string; code?: string };

  constructor(
    message: string,
    readonly kind: PublishErrorKind,
    /** The carrier error's class and code; its text is left out. */
    cause: { name: string; code?: string },
  ) {
    super(message, { cause });
    this.name = "PublishError";
  }
}
