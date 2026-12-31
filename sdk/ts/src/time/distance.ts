// How far a moment is from now, in numbers; wording is the caller's.
import { momentMs } from "./calendar.js";
import { type PeriodOptions, context } from "./day.js";

export interface Distance {
  /** Whole units, rounded toward zero; negative in the past. */
  value: number;
  unit: "second" | "minute" | "hour" | "day";
  /** Days the zone has between the two: -1 is yesterday, 1 is tomorrow. */
  days: number;
}

/** The distance from `now` to `moment`. */
export function distanceFrom(moment: Date, now: Date, zone: string, options?: PeriodOptions): Distance {
  const c = context(zone, options);
  const to = momentMs(moment);
  const from = momentMs(now);
  const sizes = [
    ["day", 86_400_000],
    ["hour", 3_600_000],
    ["minute", 60_000],
  ] as const;
  const [last, first] = [c.dayAt(to), c.dayAt(from)];
  const days = c.daysBetween(Math.min(first, last), Math.max(first, last));
  const [unit, size] = sizes.find(([, ms]) => Math.abs(to - from) >= ms) ?? (["second", 1000] as const);
  return {
    // Adding 0 turns -0 into 0.
    value: Math.trunc((to - from) / size) + 0,
    unit,
    // Adding 0 turns -0 into 0.
    days: (last < first ? -days : days) + 0,
  };
}
