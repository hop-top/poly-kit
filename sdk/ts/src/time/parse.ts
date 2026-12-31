// The few exact forms a time may be written in; no natural language.
import { DAY_MS, momentMs, parseDate, readDate, timeOfDay } from "./calendar.js";
import { TimeError } from "./errors.js";
import { isPeriodToken } from "./period.js";

export interface Parsed {
  kind: "date" | "local-date-time" | "moment" | "period";
  /**
   * The date, `YYYY-MM-DDTHH:MM:SS`, the moment in UTC as RFC 3339 (to the
   * millisecond), or the period token.
   */
  value: string;
}

const LOCAL = /^(\d{4}-\d{2}-\d{2})T(\d{2}):(\d{2})(?::(\d{2}))?$/;
const RFC3339 =
  /^(\d{4}-\d{2}-\d{2})[Tt](\d{2}):(\d{2}):(\d{2})(?:\.(\d+))?(?:[Zz]|([+-])(\d{2}):(\d{2}))$/;

function clock(text: string, hour: string, minute: string, second?: string): number {
  const time = timeOfDay(hour, minute, second);
  if (time === undefined) throw new TimeError("invalid_time", `no such time ${text}`);
  return time;
}

/** Says what a text is, or refuses it. */
export function parseTime(text: string): Parsed {
  if (/^\d{4}-\d{2}-\d{2}$/.test(text)) {
    parseDate(text);
    return { kind: "date", value: text };
  }
  const local = LOCAL.exec(text);
  if (local) {
    parseDate(local[1]);
    clock(text, local[2], local[3], local[4]);
    return { kind: "local-date-time", value: local[4] ? text : `${text}:00` };
  }
  const m = RFC3339.exec(text);
  if (m) {
    const [, date, hour, minute, second, fraction = "", sign, offsetHour = "00", offsetMinute = "00"] = m;
    const wall = readDate(date) * DAY_MS + clock(text, hour, minute, second);
    const offset = clock(text, offsetHour, offsetMinute) * (sign === "-" ? -1 : 1);
    const ms = momentMs(new Date(wall - offset + Number(fraction.slice(0, 3).padEnd(3, "0"))));
    return { kind: "moment", value: new Date(ms).toISOString().replace(".000Z", "Z") };
  }
  if (isPeriodToken(text)) return { kind: "period", value: text };
  throw new TimeError("unrecognized", JSON.stringify(text));
}
