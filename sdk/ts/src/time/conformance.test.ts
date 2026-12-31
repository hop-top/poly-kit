// Runs the shared corpus in contracts/time-v1. The vectors are the source of
// truth: a failure here means this implementation drifted from the contract,
// not that the vector should be edited to fit.
import { readdirSync, readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";
import { describe, expect, it } from "vitest";

import {
  TimeError,
  dayOf,
  daysIn,
  distanceFrom,
  localToMoment,
  momentToLocal,
  namedPeriod,
  nextOccurrences,
  parseTime,
  periodBounds,
  resolveZone,
  sharedZone,
} from "./index.js";
import { renamedZones, utcNames, zoneNames } from "./zone-names.js";

const dir = new URL("../../../../contracts/time-v1/", import.meta.url);

type Row = Record<string, any>;

/** Keys each section may hold; an unknown one fails the run. */
const FILES: Record<string, Record<string, string[]>> = {
  "names.json": { tzdata: [], names: [], renames: [], utc: [] },
  "zones.json": {
    zone: ["name", "input", "zone", "error"],
    shared: ["name", "zones", "zone", "error"],
  },
  "local.json": {
    to_moment: ["name", "local", "zone", "choice", "moment", "kind", "error"],
    to_local: ["name", "moment", "zone", "local", "offset_seconds", "weekday", "error"],
  },
  "periods.json": {
    bounds: ["name", "unit", "date", "zone", "week_start", "day_start", "from", "to", "start", "end", "error"],
    day_of: ["name", "moment", "zone", "day_start", "date", "start", "end", "error"],
    days: ["name", "from", "to", "zone", "day_start", "days", "error"],
    named: ["name", "token", "now", "zone", "week_start", "day_start", "from", "to", "start", "end", "error"],
  },
  "schedule.json": {
    next: ["name", "zone", "at", "weekdays", "after", "count", "occurrences", "error"],
  },
  "distance.json": {
    distance: ["name", "moment", "now", "zone", "day_start", "value", "unit", "days", "error"],
  },
  "parse.json": { parse: ["name", "input", "kind", "value", "error"] },
};

function load(file: string): Row {
  const doc = JSON.parse(readFileSync(new URL(file, dir), "utf8")) as Row;
  expect(doc.version).toBe("v1");
  const sections = FILES[file];
  expect(Object.keys(doc).sort()).toEqual(["description", "version", ...Object.keys(sections)].sort());
  for (const [section, allowed] of Object.entries(sections)) {
    if (allowed.length === 0) continue;
    expect(doc[section].length, `${file} ${section} is empty`).toBeGreaterThan(0);
    for (const row of doc[section] as Row[]) {
      const unknown = Object.keys(row).filter((k) => !allowed.includes(k));
      expect(unknown, `${file} ${section} ${row.name}`).toEqual([]);
    }
  }
  return doc;
}

/** Zones newer than the database of a supported runtime (Node 22.12). */
const NEWER_ZONES = ["America/Coyhaique"];

function runtimeKnows(name: string): boolean {
  try {
    new Intl.DateTimeFormat("en-US", { timeZone: name });
    return true;
  } catch {
    return false;
  }
}

function z(d: Date): string {
  return d.toISOString().replace(".000Z", "Z");
}

const opts = (row: Row) => ({ weekStart: row.week_start, dayStart: row.day_start });
const bounded = (p: { from: string; to: string; start: Date; end: Date }) => ({
  from: p.from,
  to: p.to,
  start: z(p.start),
  end: z(p.end),
});
const day = (d: { date: string; start: Date; end: Date }) => ({ date: d.date, start: z(d.start), end: z(d.end) });

/** One test per row: the answer, or the refusal code, must match. */
function cases(file: string, section: string, run: (row: Row) => unknown, want: (row: Row) => unknown) {
  describe(`${file} ${section}`, () => {
    for (const row of load(file)[section] as Row[]) {
      it(row.name, () => {
        if (row.error !== undefined) {
          let thrown: unknown;
          try {
            run(row);
          } catch (e) {
            thrown = e;
          }
          expect(thrown).toBeInstanceOf(TimeError);
          expect((thrown as TimeError).code).toBe(row.error);
          return;
        }
        expect(run(row)).toEqual(want(row));
      });
    }
  });
}

describe("contracts/time-v1", () => {
  it("has a runner for every vector file", () => {
    const found = readdirSync(fileURLToPath(dir)).filter((f) => f.endsWith(".json"));
    expect(found.sort()).toEqual(Object.keys(FILES).sort());
  });

  it("embeds exactly the names of names.json", () => {
    const doc = load("names.json");
    expect(zoneNames()).toEqual(doc.names);
    expect(Object.fromEntries(renamedZones())).toEqual(doc.renames);
    expect(utcNames()).toEqual(doc.utc);
  });

  it("can compute in every listed zone", () => {
    const failed = zoneNames().filter((name) => {
      try {
        return resolveZone(name) !== name;
      } catch (e) {
        // Only a listed newer zone may be refused, and only by a runtime without it.
        const tolerated = NEWER_ZONES.includes(name) && !runtimeKnows(name);
        return !(tolerated && (e as TimeError).code === "invalid_zone");
      }
    });
    expect(failed).toEqual([]);
  });
});

cases("zones.json", "zone", (r) => resolveZone(r.input), (r) => r.zone);
cases("zones.json", "shared", (r) => sharedZone(r.zones) ?? null, (r) => r.zone);
cases(
  "local.json",
  "to_moment",
  (r) => {
    const got = localToMoment(r.local, r.zone, r.choice);
    return { moment: z(got.moment), kind: got.kind };
  },
  (r) => ({ moment: r.moment, kind: r.kind }),
);
cases(
  "local.json",
  "to_local",
  (r) => {
    const got = momentToLocal(new Date(r.moment), r.zone);
    return { local: got.dateTime, offset: got.offsetSeconds, weekday: got.weekday, date: got.date, time: got.time };
  },
  (r) => ({
    local: r.local,
    offset: r.offset_seconds,
    weekday: r.weekday,
    date: r.local.slice(0, 10),
    time: r.local.slice(11),
  }),
);
cases("periods.json", "bounds", (r) => bounded(periodBounds(r.unit, r.date, r.zone, opts(r))), (r) => ({
  from: r.from,
  to: r.to,
  start: r.start,
  end: r.end,
}));
cases("periods.json", "day_of", (r) => day(dayOf(new Date(r.moment), r.zone, opts(r))), (r) => ({
  date: r.date,
  start: r.start,
  end: r.end,
}));
cases("periods.json", "days", (r) => daysIn(r.from, r.to, r.zone, opts(r)).map(day), (r) => r.days);
cases("periods.json", "named", (r) => bounded(namedPeriod(r.token, new Date(r.now), r.zone, opts(r))), (r) => ({
  from: r.from,
  to: r.to,
  start: r.start,
  end: r.end,
}));
cases(
  "schedule.json",
  "next",
  (r) =>
    nextOccurrences({ at: r.at, weekdays: r.weekdays }, r.zone, new Date(r.after), r.count).map((o) => ({
      date: o.date,
      moment: z(o.moment),
      kind: o.kind,
    })),
  (r) => r.occurrences,
);
cases(
  "distance.json",
  "distance",
  (r) => distanceFrom(new Date(r.moment), new Date(r.now), r.zone, opts(r)),
  (r) => ({ value: r.value, unit: r.unit, days: r.days }),
);
cases("parse.json", "parse", (r) => parseTime(r.input), (r) => ({ kind: r.kind, value: r.value }));

describe("moments", () => {
  it("refuses a date that is not one", () => {
    for (const call of [
      () => momentToLocal(new Date("nope"), "UTC"),
      () => dayOf(new Date(NaN), "UTC"),
      () => distanceFrom(new Date(0), new Date(NaN), "UTC"),
      () => nextOccurrences({ at: "09:00" }, "UTC", new Date(NaN)),
    ]) {
      expect(call).toThrowError(expect.objectContaining({ code: "invalid_time" }));
    }
  });

  it("treats null options and a null choice as none", () => {
    const none = null as unknown as undefined;
    expect(localToMoment("2021-01-01T10:00", "UTC", none).kind).toBe("normal");
    expect(dayOf(new Date(0), "UTC", none).date).toBe("1970-01-01");
    expect(daysIn("2021-01-01", "2021-01-02", "UTC", none)).toHaveLength(1);
    expect(periodBounds("day", "2021-01-01", "UTC", none).from).toBe("2021-01-01");
    expect(namedPeriod("today", new Date(0), "UTC", none).from).toBe("1970-01-01");
    expect(distanceFrom(new Date(0), new Date(0), "UTC", none).days).toBe(0);
    const nulls = { weekStart: none, dayStart: none };
    expect(periodBounds("week", "2021-03-17", "UTC", nulls).from).toBe("2021-03-15");
  });

  it("returns one occurrence when no count is given", () => {
    expect(nextOccurrences({ at: "09:00" }, "UTC", new Date("2021-01-01T00:00:00Z"))).toHaveLength(1);
  });
});
