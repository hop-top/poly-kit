// The next times a local time comes around.
import {
  DAY_MS,
  type Weekday,
  formatDate,
  inRange,
  momentMs,
  timeOfDay,
  toWeekdayIndex,
  weekdayIndex,
} from "./calendar.js";
import { TimeError } from "./errors.js";
import { type LocalKind, localDay, resolveWall } from "./local.js";
import { resolveZone } from "./zone.js";

export interface Schedule {
  /** "HH:MM" on the zone's clock. */
  at: string;
  /** The weekdays it runs on. Left out: every day. */
  weekdays?: readonly Weekday[];
}

export interface Occurrence {
  /** The date it was due. */
  date: string;
  moment: Date;
  /**
   * "skipped": that time did not exist, `moment` is the next one that did.
   * "doubled": it came twice, `moment` is the first.
   */
  kind: LocalKind;
}

/** The first `count` occurrences strictly after a moment, one per date. */
export function nextOccurrences(schedule: Schedule, zone: string, after: Date, count = 1): Occurrence[] {
  const name = resolveZone(zone);
  const m = /^(\d{2}):(\d{2})$/.exec(schedule.at);
  const at = m ? timeOfDay(m[1], m[2]) : undefined;
  if (at === undefined) throw new TimeError("invalid_time", `want HH:MM, got ${JSON.stringify(schedule.at)}`);
  const days = schedule.weekdays?.map(toWeekdayIndex);
  if (days?.length === 0) throw new TimeError("invalid_option", "no weekdays");
  if (!Number.isInteger(count) || count < 1 || count > 1000) {
    throw new TimeError("out_of_range", `count ${count}: want 1 to 1000`);
  }
  let last = momentMs(after);
  const out: Occurrence[] = [];
  // A change can move an occurrence past its date, so start a little back.
  for (let day = inRange(localDay(name, last)) - 3; out.length < count; day++) {
    if (days && !days.includes(weekdayIndex(day))) continue;
    const found = resolveWall(name, day * DAY_MS + at);
    if (found.next <= last) continue;
    last = found.next;
    out.push({ date: formatDate(inRange(day)), moment: new Date(last), kind: found.kind });
  }
  return out;
}
