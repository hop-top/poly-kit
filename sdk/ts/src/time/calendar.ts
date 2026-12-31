// Calendar dates without a zone, held as day numbers: days since 1970-01-01.
import { TimeError } from "./errors.js";

export const DAY_MS = 86_400_000;
// Before 1970 zone databases disagree, so the range starts there.
export const FIRST_DAY = 0;
/** 2999-12-31. */
export const LAST_DAY = Date.UTC(2999, 11, 31) / DAY_MS;

export type Weekday = "monday" | "tuesday" | "wednesday" | "thursday" | "friday" | "saturday" | "sunday";

const WEEKDAYS: Weekday[] = ["monday", "tuesday", "wednesday", "thursday", "friday", "saturday", "sunday"];

/** 0 for Monday. 1970-01-01 was a Thursday. */
export function weekdayIndex(day: number): number {
  return (((day + 3) % 7) + 7) % 7;
}

export function weekdayOf(day: number): Weekday {
  return WEEKDAYS[weekdayIndex(day)];
}

export function toWeekdayIndex(name: string): number {
  const index = WEEKDAYS.indexOf(name as Weekday);
  if (index < 0) throw new TimeError("invalid_option", `weekday ${JSON.stringify(name)}`);
  return index;
}

/** Day number of a year, month (1-12, overflow carries) and day. */
export function dayNumber(year: number, month: number, day: number): number {
  // setUTCFullYear, not Date.UTC, which reads the years 0 to 99 as 1900 on.
  return new Date(0).setUTCFullYear(year, month - 1, day) / DAY_MS;
}

export function civil(day: number): { year: number; month: number; day: number } {
  const d = new Date(day * DAY_MS);
  return { year: d.getUTCFullYear(), month: d.getUTCMonth() + 1, day: d.getUTCDate() };
}

export function formatDate(day: number): string {
  return new Date(day * DAY_MS).toISOString().slice(0, 10);
}

/** Refuses a date outside 1970-01-01 to 2999-12-31; returns it otherwise. */
export function inRange(day: number, what = formatDate(day)): number {
  if (day < FIRST_DAY || day > LAST_DAY) {
    throw new TimeError("out_of_range", `${what}: want 1970-01-01 to 2999-12-31`);
  }
  return day;
}

/** The day number of a `YYYY-MM-DD` date that exists in the calendar. */
export function readDate(text: string): number {
  const m = /^(\d{4})-(\d{2})-(\d{2})$/.exec(text);
  if (!m) throw new TimeError("invalid_date", `want YYYY-MM-DD, got ${JSON.stringify(text)}`);
  const [year, month, day] = [Number(m[1]), Number(m[2]), Number(m[3])];
  const n = dayNumber(year, month, day);
  const back = civil(n);
  if (back.year !== year || back.month !== month || back.day !== day) {
    throw new TimeError("invalid_date", `no such date ${text}`);
  }
  return n;
}

/** The day number of a `YYYY-MM-DD` date in range. */
export function parseDate(text: string): number {
  return inRange(readDate(text), text);
}

/** The exclusive end of a range of dates: may also be 3000-01-01. */
export function parseEndDate(text: string): number {
  const day = readDate(text);
  return day === LAST_DAY + 1 ? day : inRange(day, text);
}

/** Milliseconds after midnight of `HH:MM` or `HH:MM:SS`; undefined if not a time of day. */
export function timeOfDay(hour: string, minute: string, second = "00"): number | undefined {
  const [h, m, s] = [Number(hour), Number(minute), Number(second)];
  if (h > 23 || m > 59 || s > 59) return undefined;
  return ((h * 60 + m) * 60 + s) * 1000;
}

/**
 * A moment as epoch milliseconds, within a day of the range: as far as any
 * zone's date in range reaches. Callers that have a zone check its date too.
 */
export function momentMs(moment: Date): number {
  const ms = moment.getTime();
  if (Number.isNaN(ms)) throw new TimeError("invalid_time", "not a moment");
  if (ms < (FIRST_DAY - 1) * DAY_MS || ms >= (LAST_DAY + 2) * DAY_MS) {
    throw new TimeError("out_of_range", `moment ${moment.toISOString()}`);
  }
  return ms;
}
