/**
 * A carrier inside the process, for tests. It refuses what the Kafka carrier
 * refuses and keeps the same promises: order per subject, at least once. Its
 * log lives as long as the carrier.
 */
import { BusClosedError, type Bus, type ReportHandler, type Subscription, type SubscriptionState } from "./bus";
import {
  deliver,
  encodeForPublish,
  duration,
  reporter,
  resolveSubscription,
  type About,
  type Emit,
  type Sub,
} from "./delivery";

interface Entry {
  value: string;
  /** Events of one lane are delivered in order; here, one per subject. */
  lane: string;
}

interface Run {
  lane: string;
  done: Promise<void>;
  about?: About;
  abandoned: boolean;
  detach(): void;
}

interface Member {
  sub: Sub;
  emit: Emit;
  runs: Set<Run>;
  /** Attempts at failed events, and the pause each is waiting out. */
  retries: Map<Entry, { attempt: number; timer?: NodeJS.Timeout }>;
  stop(): void;
}

interface Group {
  pattern: string;
  pending: Entry[];
  members: Member[];
  /** Lanes with a handler running or an event waiting for its retry. */
  busy: Set<string>;
  delivering: boolean;
}

/** The events and group positions buses share. */
export interface MemoryCarrier {
  /** @internal */
  log: Entry[];
  /** @internal */
  groups: Map<string, Group>;
}

export const createMemoryCarrier = (): MemoryCarrier => ({ log: [], groups: new Map() });

const hash = (text: string): number => [...text].reduce((h, c) => (h * 31 + c.charCodeAt(0)) >>> 0, 0);

async function handle(group: Group, member: Member, entry: Entry, run: Run): Promise<void> {
  const attempt = (member.retries.get(entry)?.attempt ?? 0) + 1;
  const outcome = await deliver(member.sub, entry.value, attempt, {}, member.emit, {
    handling: (about) => (run.about = about),
    slow: run.detach,
  });
  if (run.abandoned) return;
  member.runs.delete(run);
  if (outcome.kind === "retry" && group.members.includes(member)) {
    const retry: { attempt: number; timer?: NodeJS.Timeout } = { attempt };
    retry.timer = setTimeout(() => {
      retry.timer = undefined;
      group.busy.delete(entry.lane);
      void pump(group);
    }, outcome.delayMs);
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
  // Never deliver from inside publish() or subscribe().
  await new Promise((resolve) => setImmediate(resolve));
  for (;;) {
    const entry = group.members.length > 0 ? group.pending.find((e) => !group.busy.has(e.lane)) : undefined;
    if (!entry) break;
    const member = group.members[hash(entry.lane) % group.members.length]!;
    group.busy.add(entry.lane);
    let detach!: () => void;
    const detached = new Promise<void>((resolve) => (detach = resolve));
    const run: Run = { lane: entry.lane, done: Promise.resolve(), abandoned: false, detach };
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
  const subscriptions = new Set<Subscription>();
  let closing = false;
  let closed: Promise<void> | undefined;
  let done = false;

  /** Waits for the member's handlers, and reports those it leaves running. */
  const drain = async (group: Group, member: Member): Promise<void> => {
    let timer: NodeJS.Timeout | undefined;
    await Promise.race([
      Promise.allSettled([...member.runs].map((run) => run.done)),
      new Promise<void>((resolve) => (timer = setTimeout(resolve, closeTimeoutMs))),
    ]);
    clearTimeout(timer);
    for (const run of member.runs) {
      run.abandoned = true;
      emit({ kind: "abandoned", group: member.sub.group, ...run.about });
      group.busy.delete(run.lane);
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
      group = { pattern: sub.pattern, pending, members: [], busy: new Set(), delivering: false };
      carrier.groups.set(sub.group, group);
    }
    group.pattern = sub.pattern;
    const joined = group;
    let state: SubscriptionState = "running";
    let finished: Promise<void> | undefined;
    const end = (as: "stopped" | "closed"): Promise<void> => {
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
      finished = drain(joined, member).then(() => {
        subscriptions.delete(subscription);
        void pump(joined);
      });
      return finished;
    };
    const member: Member = { sub, emit, runs: new Set(), retries: new Map(), stop: () => void end("stopped") };
    joined.members.push(member);
    const subscription: Subscription = {
      get state() {
        return state;
      },
      ready: Promise.resolve(),
      close: () => end("closed"),
    };
    subscriptions.add(subscription);
    void pump(joined);
    return subscription;
  };

  return {
    async publish(event) {
      if (done) throw new BusClosedError();
      const value = encodeForPublish(event);
      const entry: Entry = { value, lane: event.subject || `#${carrier.log.length}` };
      carrier.log.push(entry);
      for (const group of carrier.groups.values()) {
        group.pending.push(entry);
        void pump(group);
      }
    },

    async subscribe(pattern, handler, subscribeOptions) {
      if (closing) throw new BusClosedError();
      return join(resolveSubscription(pattern, handler, subscribeOptions));
    },

    close() {
      closing = true;
      closed ??= Promise.all([...subscriptions].map((s) => s.close())).then(() => {
        done = true;
      });
      return closed;
    },
  };
}
