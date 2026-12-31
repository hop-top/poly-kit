// The business day: it starts at a time of day and is named by the date it
// starts on.
import {
  DAY_MS,
  type Weekday,
  formatDate,
  inRange,
  momentMs,
  parseDate,
  parseEndDate,
  timeOfDay,
  toWeekdayIndex,
} from "./calendar.js";
import { TimeError } from "./errors.js";
import { localDay, resolveWall } from "./local.js";
import { offsetAt, resolveZone } from "./zone.js";

/** How far apart offsets are sampled, and what counts as skipping a day. */
const STEP = 90 * DAY_MS;
const JUMP = 20 * 3_600_000;

export interface PeriodOptions {
  /** First day of a week. Default "monday". */
  weekStart?: Weekday;
  /** When a day starts, "HH:MM" on the zone's clock. Default "00:00". */
  dayStart?: string;
}

/** One day: `[start, end)`. */
export interface Day {
  date: string;
  start: Date;
  end: Date;
}

/** A zone and the options, checked once. Null or empty options are the defaults. */
export function context(zone: string, options?: PeriodOptions | null) {
  const name = resolveZone(zone);
  const weekStart = toWeekdayIndex(options?.weekStart || "monday");
  const text = options?.dayStart || "00:00";
  const m = /^(\d{2}):(\d{2})$/.exec(text);
  const dayStart = m ? timeOfDay(m[1], m[2]) : undefined;
  if (dayStart === undefined) throw new TimeError("invalid_option", `day start ${JSON.stringify(text)}`);

  const starts = new Map<number, number>();
  /** The midnight of a date, or undefined for a date the zone skipped whole. */
  const midnightOf = (day: number) => {
    const midnight = resolveWall(name, day * DAY_MS);
    return midnight.kind !== "skipped" || localDay(name, midnight.next) === day ? midnight : undefined;
  };
  const exists = (day: number) => midnightOf(day) !== undefined;
  /** Epoch ms at which the day of a date starts. Computed once per date. */
  const start = (day: number): number => {
    let at = starts.get(day);
    if (at === undefined) {
      const midnight = midnightOf(day);
      if (!midnight) at = start(day + 1);
      else at = dayStart === 0 ? midnight.next : resolveWall(name, day * DAY_MS + dayStart).next;
      starts.set(day, at);
    }
    return at;
  };
  const has = (day: number) => start(day) < start(day + 1);
  /** The day number of the day a moment belongs to, in range or not. */
  const dayAt = (ms: number): number => {
    let day = localDay(name, ms);
    while (ms < start(day)) day--;
    while (ms >= start(day + 1)) day++;
    return day;
  };
  return {
    zone: name,
    weekStart,
    start,
    has,
    /** The day of a moment; out_of_range when its date is. */
    dayAt: (ms: number): number => inRange(dayAt(ms)),
    /** The nearest day before (-1) or after (1) that has any time in it. */
    step(day: number, by: 1 | -1): number {
      do day = inRange(day + by);
      while (!has(day));
      return day;
    },
    day(n: number): Day {
      return { date: formatDate(n), start: new Date(start(n)), end: new Date(start(n + 1)) };
    },
    /**
     * The dates after `first` up to `last` that the zone has. Skips of a whole
     * day are found by the jump in offset, so the cost grows with months, not
     * days.
     */
    daysBetween(first: number, last: number): number {
      let count = last - first;
      const end = (last + 2) * DAY_MS;
      for (let from = (first - 2) * DAY_MS; from < end; from += STEP) {
        const to = Math.min(from + STEP, end);
        const before = offsetAt(name, from);
        if (offsetAt(name, to) - before < JUMP) continue;
        let low = from;
        let high = to;
        while (high - low > 3_600_000) {
          const middle = low + Math.floor((high - low) / 2000) * 1000;
          if (offsetAt(name, middle) - before < JUMP) low = middle;
          else high = middle;
        }
        const near = localDay(name, high);
        for (let day = near - 2; day <= near; day++) {
          if (day > first && day <= last && !exists(day)) count--;
        }
      }
      return count;
    },
  };
}

/** The day a moment belongs to. */
export function dayOf(moment: Date, zone: string, options?: PeriodOptions): Day {
  const c = context(zone, options);
  return c.day(c.dayAt(momentMs(moment)));
}

/**
 * The days of `[from, to)`, two dates; `to` may be 3000-01-01. A date the zone
 * skipped is not listed.
 */
export function daysIn(from: string, to: string, zone: string, options?: PeriodOptions): Day[] {
  const c = context(zone, options);
  const first = parseDate(from);
  const after = parseEndDate(to);
  if (after < first || after - first > 3700) {
    throw new TimeError("out_of_range", `days from ${from} to ${to}: want 0 to 3700`);
  }
  const days: Day[] = [];
  for (let n = first; n < after; n++) {
    if (c.has(n)) days.push(c.day(n));
  }
  return days;
}
