// Weeks, months, quarters, years and the named periods around now.
import { civil, dayNumber, formatDate, inRange, momentMs, parseDate, parseEndDate, weekdayIndex } from "./calendar.js";
import { type PeriodOptions, context } from "./day.js";
import { TimeError } from "./errors.js";

export type Unit = "day" | "week" | "month" | "quarter" | "year";

/** `[start, end)`; `from` is the first date and `to` the date after the last. */
export interface Period {
  from: string;
  to: string;
  start: Date;
  end: Date;
}

// A Map: an object would answer for "toString" too.
const MONTHS_IN = new Map<string, number>([
  ["month", 1],
  ["quarter", 3],
  ["year", 12],
]);

/** The first date of the unit holding `day`, and of the one after it. */
function unitDays(unit: Unit, day: number, weekStart: number): [number, number] {
  if (unit === "day") return [day, day + 1];
  if (unit === "week") {
    const first = day - ((weekdayIndex(day) - weekStart + 7) % 7);
    return [first, first + 7];
  }
  const months = MONTHS_IN.get(unit);
  if (months === undefined) throw new TimeError("invalid_option", `unit ${JSON.stringify(unit)}`);
  const { year, month } = civil(day);
  const first = month - ((month - 1) % months);
  return [dayNumber(year, first, 1), dayNumber(year, first + months, 1)];
}

function period(c: ReturnType<typeof context>, [first, after]: [number, number]): Period {
  const from = formatDate(inRange(first));
  const to = formatDate(after);
  parseEndDate(to);
  return {
    from,
    to,
    start: new Date(c.start(first)),
    end: new Date(c.start(after)),
  };
}

/** The bounds of the day, week, month, quarter or year holding a date. */
export function periodBounds(unit: Unit, date: string, zone: string, options?: PeriodOptions): Period {
  const c = context(zone, options);
  return period(c, unitDays(unit, parseDate(date), c.weekStart));
}

const RELATIVE = /^(this|last|next)-(week|month|quarter|year)$/;
const LAST_DAYS = /^last-([1-9]\d{0,3})-days-(before|through)-today$/;

/** Whether a text is the token of a named period. */
export function isPeriodToken(token: string): boolean {
  if (token === "today" || token === "yesterday" || token === "tomorrow") return true;
  const many = LAST_DAYS.exec(token);
  return RELATIVE.test(token) || (many !== null && Number(many[1]) <= 3660);
}

/**
 * A named period relative to now: today, yesterday, tomorrow,
 * this-, last- or next- week, month, quarter or year, and
 * last-N-days-before-today or last-N-days-through-today.
 */
export function namedPeriod(token: string, now: Date, zone: string, options?: PeriodOptions): Period {
  const c = context(zone, options);
  if (!isPeriodToken(token)) throw new TimeError("unrecognized", `period ${JSON.stringify(token)}`);
  const today = c.dayAt(momentMs(now));
  const one = (day: number) => period(c, [day, day + 1]);
  if (token === "today") return one(today);
  if (token === "yesterday") return one(c.step(today, -1));
  if (token === "tomorrow") return one(c.step(today, 1));
  const many = LAST_DAYS.exec(token);
  if (many) {
    const through = many[2] === "through";
    let first = today;
    for (let left = Number(many[1]) - (through ? 1 : 0); left > 0; left--) first = c.step(first, -1);
    return period(c, [first, through ? today + 1 : today]);
  }
  const [, which, unit] = RELATIVE.exec(token)!;
  let days = unitDays(unit as Unit, today, c.weekStart);
  if (which !== "this") days = unitDays(unit as Unit, which === "last" ? days[0] - 1 : days[1], c.weekStart);
  return period(c, days);
}
