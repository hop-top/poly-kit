// Zone names, and the offset of a zone at a moment. Intl holds the rules.
import { TimeError } from "./errors.js";
import { renamedZones, utcNames, zoneNames } from "./zone-names.js";

/** Areas whose names are places. Everything else but UTC is refused. */
const PLACE =
  /^(Africa|America|Antarctica|Arctic|Asia|Atlantic|Australia|Europe|Indian|Pacific)(\/[A-Z][A-Za-z0-9_+-]*)+$/;

/** What a runtime from before a rename calls a place. */
const OLDER_SPELLING = new Map([
  ["America/Nuuk", "America/Godthab"],
  ["Asia/Ho_Chi_Minh", "Asia/Saigon"],
  ["Asia/Kathmandu", "Asia/Katmandu"],
  ["Asia/Kolkata", "Asia/Calcutta"],
  ["Asia/Yangon", "Asia/Rangoon"],
  ["Atlantic/Faroe", "Atlantic/Faeroe"],
  ["Europe/Kyiv", "Europe/Kiev"],
  ["Pacific/Kanton", "Pacific/Enderbury"],
]);

let spellings: Map<string, string> | undefined;
const formats = new Map<string, Intl.DateTimeFormat>();

function known(): Map<string, string> {
  if (!spellings) {
    spellings = new Map(zoneNames().map((name) => [fold(name), name]));
    for (const [old, now] of renamedZones()) spellings.set(fold(old), now);
    for (const name of utcNames()) spellings.set(fold(name), "UTC");
  }
  return spellings;
}

function build(name: string): Intl.DateTimeFormat | undefined {
  try {
    return new Intl.DateTimeFormat("en-US", {
      timeZone: name,
      hourCycle: "h23",
      year: "numeric",
      month: "numeric",
      day: "numeric",
      hour: "numeric",
      minute: "numeric",
      second: "numeric",
    });
  } catch {
    return undefined;
  }
}

/** The formatter of a present-day name. */
function formatter(name: string): Intl.DateTimeFormat | undefined {
  let format = formats.get(name);
  if (format) return format;
  const older = OLDER_SPELLING.get(name);
  format = build(name) ?? (older ? build(older) : undefined);
  if (format) formats.set(name, format);
  return format;
}

/** Folds A to Z only, so that every language matches the same names. */
function fold(text: string): string {
  return text.replace(/[A-Z]/g, (c) => c.toLowerCase());
}

/**
 * The present-day name of a place zone, or UTC.
 * Numeric offsets (also "+00:00", which some browsers report), abbreviations
 * and `Etc/GMT+5` style names are refused.
 */
export function resolveZone(input: string): string {
  const name = known().get(fold(String(input))) ?? (PLACE.test(input) ? input : undefined);
  if (name === undefined || !formatter(name)) {
    throw new TimeError("invalid_zone", JSON.stringify(input));
  }
  return name;
}

export function isZone(input: string): boolean {
  try {
    resolveZone(input);
    return true;
  } catch (e) {
    if (e instanceof TimeError) return false;
    throw e;
  }
}

/** The one zone every name stands for, or undefined. A refused name throws. */
export function sharedZone(names: readonly string[]): string | undefined {
  const all = new Set(names.map(resolveZone));
  return all.size === 1 ? [...all][0] : undefined;
}

/** What the clock of a resolved zone is ahead of UTC at a moment, in ms. */
export function offsetAt(zone: string, ms: number): number {
  const whole = Math.floor(ms / 1000) * 1000;
  const parts: Record<string, number> = {};
  for (const { type, value } of formatter(zone)!.formatToParts(whole)) parts[type] = Number(value);
  return Date.UTC(parts.year, parts.month - 1, parts.day, parts.hour, parts.minute, parts.second) - whole;
}
