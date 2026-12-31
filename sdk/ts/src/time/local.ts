// A clock reading in a zone to a moment and back.
import { DAY_MS, type Weekday, inRange, momentMs, parseDate, timeOfDay, weekdayOf } from "./calendar.js";
import { TimeError } from "./errors.js";
import { offsetAt, resolveZone } from "./zone.js";

/** Whether a clock reading exists once, never (skipped) or twice (doubled). */
export type LocalKind = "normal" | "skipped" | "doubled";

/** What to do with a skipped or doubled reading. */
export type Choice = "refuse" | "earlier" | "later";

/**
 * The moments of a clock reading `wall` (the reading taken as if it were UTC).
 * Skipped: `earlier` and `later` are the reading under the offset after and
 * before the change, and `next` is the change itself.
 */
export function resolveWall(zone: string, wall: number) {
  const before = offsetAt(zone, wall - 2 * DAY_MS);
  const after = offsetAt(zone, wall + 2 * DAY_MS);
  const offsets = new Set([before, offsetAt(zone, wall), after]);
  const hits = [...offsets]
    .map((offset) => wall - offset)
    .filter((t) => t + offsetAt(zone, t) === wall)
    .sort((a, b) => a - b);
  if (hits.length > 0) {
    const earlier = hits[0];
    const later = hits[hits.length - 1];
    const kind: LocalKind = hits.length > 1 ? "doubled" : "normal";
    return { kind, earlier, later, next: earlier };
  }
  const earlier = wall - after;
  const later = wall - before;
  let low = earlier;
  let high = later;
  while (high - low > 1000) {
    const middle = low + Math.floor((high - low) / 2000) * 1000;
    if (offsetAt(zone, middle) === after) high = middle;
    else low = middle;
  }
  return { kind: "skipped" as LocalKind, earlier, later, next: high };
}

/** `YYYY-MM-DDTHH:MM[:SS]` to the wall value of `resolveWall`. */
function parseLocal(text: string): number {
  const m = /^(\d{4}-\d{2}-\d{2})T(\d{2}):(\d{2})(?::(\d{2}))?$/.exec(text);
  if (!m) throw new TimeError("invalid_time", `want YYYY-MM-DDTHH:MM[:SS], got ${JSON.stringify(text)}`);
  const day = parseDate(m[1]);
  const time = timeOfDay(m[2], m[3], m[4]);
  if (time === undefined) throw new TimeError("invalid_time", `no such time ${text}`);
  return day * DAY_MS + time;
}

/** The moment a local date and time names in a zone. */
export function localToMoment(local: string, zone: string, choice?: Choice) {
  const chosen = choice || "refuse";
  if (!["refuse", "earlier", "later"].includes(chosen)) {
    throw new TimeError("invalid_option", `choice ${JSON.stringify(choice)}`);
  }
  const name = resolveZone(zone);
  const found = resolveWall(name, parseLocal(local));
  if (found.kind !== "normal" && chosen === "refuse") {
    throw new TimeError(`${found.kind}_time`, `${local} in ${name}`);
  }
  return { moment: new Date(chosen === "later" ? found.later : found.earlier), kind: found.kind };
}

/** What the clock and calendar of a zone read at a moment. */
export function momentToLocal(moment: Date, zone: string) {
  const name = resolveZone(zone);
  const ms = momentMs(moment);
  const day = inRange(localDay(name, ms));
  const offset = offsetAt(name, ms);
  const dateTime = new Date(Math.floor(ms / 1000) * 1000 + offset).toISOString().slice(0, 19);
  const weekday: Weekday = weekdayOf(day);
  return {
    dateTime,
    date: dateTime.slice(0, 10),
    time: dateTime.slice(11),
    offsetSeconds: offset / 1000,
    weekday,
  };
}

/** The calendar date, as a day number, that a zone shows at a moment. */
export function localDay(zone: string, ms: number): number {
  return Math.floor((ms + offsetAt(zone, ms)) / DAY_MS);
}
