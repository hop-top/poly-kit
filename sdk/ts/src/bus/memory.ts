/**
 * The carrier inside the process. It refuses what the Kafka carrier refuses
 * and keeps the same promises while the process lives: order per subject, at
 * least once. As in Go's in-process bus, nothing outlives the process, close()
 * first delivers what publish() took, and it never keeps a process alive on
 * its own. It keeps the newest events only, and reports each one it gives up.
 */
import { AsyncLocalStorage } from "node:async_hooks";

import { BusClosedError, type Bus, type ReportHandler, type Subscription, type SubscriptionState } from "./bus";
import {
  deliver,
  encodeForPublish,
  duration,
  positive,
  reporter,
  resolveSubscription,
  type About,
  type Emit,
  type Sub,
} from "./delivery";
import { matchTopic } from "./topic";

interface Entry {
  value: string;
  topic: string;
  /** Events of one lane are delivered in order; here, one per subject. */
  lane: string;
}

interface Run {
  entry: Entry;
  lane: string;
  done: Promise<void>;
  about?: About;
  abandoned: boolean;
  detach(): void;
}

interface Member {
  sub: Sub;
  emit: Emit;
  /** Which bus's handlers these are. */
  owner: object;
  runs: Set<Run>;
  /** Attempts at failed events, and the pause each is waiting out. */
  retries: Map<Entry, { attempt: number; timer?: NodeJS.Timeout }>;
  /** Events close() has already tried once more. */
  hurried: Set<Entry>;
  stop(): void;
}

interface Group {
  name: string;
  pattern: string;
  pending: Entry[];
  members: Member[];
  /** Lanes with a handler running or an event waiting for its retry. */
  busy: Set<string>;
  /** Never dropped: being handled, or left unhandled by a "stop" limit. */
  held: Set<Entry>;
  /** Reported as "abandoned", and so not to be reported as dropped too. */
  reported: Set<Entry>;
  delivering: boolean;
}

/** The events and group positions buses share. */
export interface MemoryCarrier {
  /** @internal */
  log: Entry[];
  /** @internal */
  groups: Map<string, Group>;
  /** @internal */
  retain: number;
  /** @internal Events ever published, to tell apart those without a subject. */
  published: number;
  /** @internal Events the log let go, counted by name. */
  trimmed: Map<string, number>;
}

const RETAIN = 1000;

/**
 * `retain` (default 1000) bounds what is kept for later: the events a new
 * group starts with, and those waiting for a group that has no member.
 */
export const createMemoryCarrier = ({ retain = RETAIN }: { retain?: number } = {}): MemoryCarrier => ({
  log: [],
  groups: new Map(),
  retain: positive(retain, "retain"),
  published: 0,
  trimmed: new Map(),
});

/** Whether losing the event is news to the group. */
const unsaid = (group: Group, entry: Entry): boolean =>
  matchTopic(entry.topic, group.pattern) && !group.reported.has(entry);

/** Drops a memberless group's oldest events over `retain`; says how many are news. */
function trim(group: Group, retain: number): number {
  let news = 0;
  for (let i = 0; group.pending.length > retain && i < group.pending.length; ) {
    const entry = group.pending[i]!;
    if (group.held.has(entry)) {
      i++;
      continue;
    }
    group.pending.splice(i, 1);
    if (unsaid(group, entry)) news++;
    group.reported.delete(entry);
  }
  return news;
}

/**
 * What code runs for: a bus's handler, until it settles, or a "dropped" report.
 * Carried into whatever that code starts.
 */
const context = new AsyncLocalStorage<{ owner?: object; running?: boolean; reporting?: boolean }>();

const hash = (text: string): number => [...text].reduce((h, c) => (h * 31 + c.charCodeAt(0)) >>> 0, 0);

async function handle(group: Group, member: Member, entry: Entry, run: Run): Promise<void> {
  const attempt = (member.retries.get(entry)?.attempt ?? 0) + 1;
  const scope = { owner: member.owner, running: true };
  const outcome = await context.run(scope, () =>
    deliver(member.sub, entry.value, attempt, {}, member.emit, {
      handling: (about) => (run.about = about),
      slow: run.detach,
    }),
  );
  scope.running = false;
  if (run.abandoned) return;
  if (outcome.kind !== "stop") group.held.delete(entry);
  member.runs.delete(run);
  if (outcome.kind === "retry" && group.members.includes(member)) {
    const retry: { attempt: number; timer?: NodeJS.Timeout } = { attempt };
    retry.timer = setTimeout(() => {
      retry.timer = undefined;
      group.busy.delete(entry.lane);
      void pump(group);
    }, outcome.delayMs);
    // Like the rest of this carrier, a pause does not outlive the process.
    retry.timer.unref();
    member.retries.set(entry, retry);
    return;
  }
  member.retries.delete(entry);
  group.busy.delete(entry.lane);
  const at = group.pending.indexOf(entry);
  if (outcome.kind === "done" && at >= 0) group.pending.splice(at, 1);
  if (outcome.kind === "stop") member.stop();
  void pump(group);
}

async function pump(group: Group): Promise<void> {
  if (group.delivering) return;
  group.delivering = true;
  for (;;) {
    // Never from inside publish() or subscribe(), and between two events too:
    // handlers that never wait would hold back every timer, close()'s with it.
    await new Promise((resolve) => setImmediate(resolve));
    const entry = group.members.length > 0 ? group.pending.find((e) => !group.busy.has(e.lane)) : undefined;
    if (!entry) break;
    const member = group.members[hash(entry.lane) % group.members.length]!;
    group.busy.add(entry.lane);
    group.held.add(entry);
    group.reported.delete(entry);
    let detach!: () => void;
    const detached = new Promise<void>((resolve) => (detach = resolve));
    const run: Run = { entry, lane: entry.lane, done: Promise.resolve(), abandoned: false, detach };
    member.runs.add(run);
    run.done = handle(group, member, entry, run);
    await Promise.race([run.done, detached]);
  }
  group.delivering = false;
}

export function createMemoryBus(
  options: { carrier?: MemoryCarrier; onReport?: ReportHandler; closeTimeoutMs?: number } = {},
): Bus {
  const carrier = options.carrier ?? createMemoryCarrier();
  const emit = reporter(options.onReport);
  const closeTimeoutMs = duration(options.closeTimeoutMs ?? 30_000, "closeTimeoutMs");
  /** How to close each subscription still open or closing. */
  const subscriptions = new Set<(as: "closed", waitMs: number) => Promise<void>>();
  let closing = false;
  let closed: Promise<void> | undefined;
  let done = false;

  const owner = {};
  /** Every group this bus has had a member in. */
  const joinedGroups = new Set<Group>();
  /** Members on their way out, whose handlers may still be at work. */
  const leaving = new Set<Member>();
  /** Drops not yet reported. */
  const lost = new Map<Group, number>();
  let reportDue = false;

  /** One "dropped" report for each group that lost events. */
  const report = (): void => {
    reportDue = false;
    const counts = [...lost];
    lost.clear();
    context.run({ reporting: true }, () => {
      for (const [group, count] of counts) emit({ kind: "dropped", group: group.name, count });
    });
  };

  /**
   * Counts a loss, reported once the burst is over. What the report handler's
   * own publish drops waits for the next report or close(), so that a report
   * handler cannot feed itself.
   */
  const drop = (group: Group, count: number): void => {
    if (count === 0) return;
    lost.set(group, (lost.get(group) ?? 0) + count);
    if (reportDue || context.getStore()?.reporting) return;
    reportDue = true;
    setImmediate(report);
  };

  /** The groups only this bus delivers to; another bus's members finish theirs. */
  const alone = (): Group[] =>
    [...carrier.groups.values()].filter(
      (group) => group.members.length > 0 && group.members.every((member) => member.owner === owner),
    );

  /** Whether an event this bus alone can deliver is still on its way. */
  const undelivered = (): boolean =>
    // A handler on its way out may still publish.
    [...leaving].some((member) => member.runs.size > 0) ||
    alone().some(
      (group) =>
        group.members.some((member) => member.runs.size > 0) ||
        // Behind a failed event, waiting its pause out, is not on its way.
        group.pending.some((entry) => !group.busy.has(entry.lane)),
    );

  /**
   * Ends a retry pause once per group and event, so that close() makes one more attempt
   * before it gives the event up.
   */
  const hurry = (): void => {
    for (const group of alone()) {
      for (const member of group.members) {
        for (const [entry, retry] of member.retries) {
          if (retry.timer === undefined || member.hurried.has(entry)) continue;
          member.hurried.add(entry);
          clearTimeout(retry.timer);
          retry.timer = undefined;
          group.busy.delete(entry.lane);
          void pump(group);
        }
      }
    }
  };

  /** Waits for the member's handlers, and reports those it leaves running. */
  const drain = async (group: Group, member: Member, waitMs: number): Promise<void> => {
    let timer: NodeJS.Timeout | undefined;
    await Promise.race([
      Promise.allSettled([...member.runs].map((run) => run.done)),
      new Promise<void>((resolve) => (timer = setTimeout(resolve, waitMs))),
    ]);
    clearTimeout(timer);
    for (const run of member.runs) {
      run.abandoned = true;
      emit({ kind: "abandoned", group: member.sub.group, ...run.about });
      group.busy.delete(run.lane);
      group.held.delete(run.entry);
      group.reported.add(run.entry);
      run.detach();
    }
    member.runs.clear();
  };

  const join = (sub: Sub): Subscription => {
    let group = carrier.groups.get(sub.group);
    if (group && group.members.length > 0 && group.pattern !== sub.pattern) {
      throw new Error(`bus: group ${sub.group} already has another pattern`);
    }
    if (!group) {
      const pending = sub.start === "latest" ? [] : [...carrier.log];
      const [name, pattern] = [sub.group, sub.pattern];
      const [busy, held, reported] = [new Set<string>(), new Set<Entry>(), new Set<Entry>()];
      group = { name, pattern, pending, members: [], busy, held, reported, delivering: false };
      carrier.groups.set(sub.group, group);
      if (sub.start === "earliest") {
        const gone = [...carrier.trimmed].filter(([topic]) => matchTopic(topic, pattern));
        drop(group, gone.reduce((sum, [, count]) => sum + count, 0));
      }
    }
    group.pattern = sub.pattern;
    const joined = group;
    let state: SubscriptionState = "running";
    let finished: Promise<void> | undefined;
    const end = (as: "stopped" | "closed", waitMs = closeTimeoutMs): Promise<void> => {
      if (finished) return finished;
      state = as;
      joined.members.splice(joined.members.indexOf(member), 1);
      for (const [entry, retry] of member.retries) {
        // Only a pause still running holds the lane. After it, whoever has
        // the lane took it since, and may still be at work.
        if (retry.timer === undefined) continue;
        clearTimeout(retry.timer);
        joined.busy.delete(entry.lane);
      }
      member.retries.clear();
      leaving.add(member);
      finished = drain(joined, member, waitMs).then(() => {
        subscriptions.delete(end);
        leaving.delete(member);
        if (joined.members.length === 0) drop(joined, trim(joined, carrier.retain));
        void pump(joined);
      });
      return finished;
    };
    const member: Member = {
      sub,
      emit,
      owner,
      runs: new Set(),
      retries: new Map(),
      hurried: new Set(),
      stop: () => void end("stopped"),
    };
    joined.members.push(member);
    joinedGroups.add(joined);
    const subscription: Subscription = {
      get state() {
        return state;
      },
      ready: Promise.resolve(),
      close: () => end("closed"),
    };
    subscriptions.add(end);
    void pump(joined);
    return subscription;
  };

  return {
    async publish(event) {
      // Once close() is called, only a handler it waits for may publish: any
      // other event could be taken and never delivered.
      const scope = context.getStore();
      if (done || (closing && !(scope?.running && scope.owner === owner))) throw new BusClosedError();
      const value = encodeForPublish(event);
      const entry: Entry = { value, topic: event.topic, lane: event.subject || `#${carrier.published++}` };
      carrier.log.push(entry);
      if (carrier.log.length > carrier.retain) {
        const { topic } = carrier.log.shift()!;
        carrier.trimmed.set(topic, (carrier.trimmed.get(topic) ?? 0) + 1);
      }
      for (const group of carrier.groups.values()) {
        group.pending.push(entry);
        // Nothing a member will get is dropped, only what waits for one.
        if (group.members.length === 0) drop(group, trim(group, carrier.retain));
        void pump(group);
      }
    },

    async subscribe(pattern, handler, subscribeOptions) {
      if (closing) throw new BusClosedError();
      return join(resolveSubscription(pattern, handler, subscribeOptions));
    },

    close() {
      closing = true;
      closed ??= (async () => {
        const deadline = Date.now() + closeTimeoutMs;
        // An event may fail for the first time while close() delivers.
        while ((hurry(), undelivered()) && Date.now() < deadline) {
          await new Promise((resolve) => setTimeout(resolve, 5));
        }
        const left = Math.max(0, deadline - Date.now());
        await Promise.all([...subscriptions].map((end) => end("closed", left)));
        done = true;
        // What no member is left to take ends with the process: say so.
        for (const group of joinedGroups) {
          if (group.members.length > 0) continue;
          drop(group, group.pending.filter((entry) => unsaid(group, entry)).length);
        }
        report();
      })();
      return closed;
    },
  };
}
