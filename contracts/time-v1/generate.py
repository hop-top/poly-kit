#!/usr/bin/env python3
"""Writes the time-v1 vector files next to this script.

Expected values come from Python's zoneinfo, by brute force over UTC
minutes (oracle.py), and share no code with any port. Cases name inputs
only; the scripts compute the answers. Past dates only.

Run: python3 contracts/time-v1/generate.py
"""
import datetime as dt
import json
import os
import sys

sys.dont_write_bytecode = True

from oracle import DAY, UTC, WEEKDAYS, date, day_of, has, moment, resolve, span, tz, options, z  # noqa: E402
from period_cases import bounds, day_of_cases, days_cases, named, schedule  # noqa: E402
from zone_names import RENAMES, UTC_NAMES, database, names  # noqa: E402

HERE = os.path.dirname(os.path.abspath(__file__))


# ---- zones -------------------------------------------------------------

def zones():
    ok = [
        ("plain", "America/Toronto", "America/Toronto"),
        ("half hour", "America/St_Johns", "America/St_Johns"),
        ("deep name", "America/Argentina/Buenos_Aires", "America/Argentina/Buenos_Aires"),
        ("UTC", "UTC", "UTC"),
        ("UTC lower case", "utc", "UTC"),
        ("Etc/UTC", "Etc/UTC", "UTC"),
        ("lower case", "america/toronto", "America/Toronto"),
        ("upper case", "EUROPE/PARIS", "Europe/Paris"),
        ("renamed Calcutta", "Asia/Calcutta", "Asia/Kolkata"),
        ("renamed Katmandu", "Asia/Katmandu", "Asia/Kathmandu"),
        ("renamed Kiev", "Europe/Kiev", "Europe/Kyiv"),
        ("renamed lower case", "asia/calcutta", "Asia/Kolkata"),
        ("renamed Buenos Aires", "America/Buenos_Aires", "America/Argentina/Buenos_Aires"),
        ("former name of a place", "America/Montreal", "America/Toronto"),
        ("former state name", "australia/nsw", "Australia/Sydney"),
        ("US name", "US/Eastern", "America/New_York"),
        ("US name lower case", "us/pacific", "America/Los_Angeles"),
        ("Canada name", "Canada/Eastern", "America/Toronto"),
        ("country name", "Iceland", "Atlantic/Reykjavik"),
        ("country name upper case", "JAPAN", "Asia/Tokyo"),
        ("region name", "NZ-CHAT", "Pacific/Chatham"),
        ("short country name", "GB", "Europe/London"),
    ] + [("means UTC: " + n, n, "UTC") for n in UTC_NAMES] + [
        ("means UTC: gmt", "gmt", "UTC"),
    ]
    bad = ["", "EST", "EDT", "CET", "IST", "Z", "Local", "EST5EDT", "Etc/GMT+5", "Etc/GMT-14",
           "MST", "HST", "CST6CDT", "PST8PDT", "MET", "WET", "EET", "US/Nowhere", "+00:00", "-00:00",
           "Europe/\u0130stanbul", "Asia/\u212aolkata", "toString", "constructor", "__proto__",
           "+05:30", "-0500", "UTC+1", "GMT-04:00", "Europe",
           "Europe/", "Europe/Atlantis", "/etc/localtime", "America/../UTC", " Europe/Paris",
           "Europe/Paris ", "America/New York", "Factory"]
    out = [{"name": n, "input": i, "zone": o} for n, i, o in ok]
    out += [{"name": "refuse %r" % i, "input": i, "error": "invalid_zone"} for i in bad]
    shared = [
        {"name": "one", "zones": ["Europe/Paris"], "zone": "Europe/Paris"},
        {"name": "same twice", "zones": ["America/Toronto", "America/Toronto"], "zone": "America/Toronto"},
        {"name": "same under two spellings", "zones": ["Asia/Calcutta", "asia/kolkata"], "zone": "Asia/Kolkata"},
        {"name": "UTC spellings", "zones": ["UTC", "Etc/UTC"], "zone": "UTC"},
        {"name": "GMT and UTC", "zones": ["GMT", "UTC"], "zone": "UTC"},
        {"name": "US name of the same place", "zones": ["US/Eastern", "America/New_York"],
         "zone": "America/New_York"},
        {"name": "different", "zones": ["America/Toronto", "Europe/Paris"], "zone": None},
        {"name": "same clock, different place", "zones": ["America/Toronto", "America/New_York"], "zone": None},
        {"name": "empty set", "zones": [], "zone": None},
        {"name": "one refused", "zones": ["Europe/Paris", "EST"], "error": "invalid_zone"},
    ]
    return {"zone": out, "shared": shared}


# ---- local time <-> moment ----------------------------------------------

LOCALS = [
    ("America/Toronto", ["2021-03-14T01:59", "2021-03-14T02:00", "2021-03-14T02:30", "2021-03-14T02:59",
                         "2021-03-14T03:00", "2021-11-07T00:59", "2021-11-07T01:00", "2021-11-07T01:30",
                         "2021-11-07T01:59", "2021-11-07T02:00", "2021-06-15T12:34:56", "2020-02-29T23:59:59"]),
    ("America/St_Johns", ["2021-03-14T01:59", "2021-03-14T02:30", "2021-03-14T03:00", "2021-11-07T01:30",
                          "2010-11-06T23:00", "2010-11-06T23:30", "2010-11-07T00:00", "2010-11-07T00:01"]),
    ("Europe/Paris", ["2021-03-28T01:59", "2021-03-28T02:30", "2021-03-28T03:00",
                      "2021-10-31T02:00", "2021-10-31T02:30", "2021-10-31T03:00"]),
    ("Asia/Kolkata", ["2021-03-14T02:30", "2021-01-01T00:00"]),
    ("Asia/Kathmandu", ["1985-12-31T23:59", "1986-01-01T00:00", "1986-01-01T00:10", "1986-01-01T00:15",
                        "2021-01-01T00:00"]),
    ("Australia/Lord_Howe", ["2021-10-03T01:59", "2021-10-03T02:00", "2021-10-03T02:15", "2021-10-03T02:30",
                             "2021-04-04T01:29", "2021-04-04T01:30", "2021-04-04T01:45", "2021-04-04T02:00"]),
    ("Pacific/Apia", ["2011-12-29T23:59", "2011-12-30T00:00", "2011-12-30T12:00", "2011-12-31T00:00",
                      "2021-04-04T03:30"]),
    ("America/Sao_Paulo", ["2018-11-03T23:59", "2018-11-04T00:00", "2018-11-04T00:30", "2018-11-04T01:00",
                           "2019-02-16T23:00", "2019-02-16T23:30", "2019-02-17T00:00"]),
    ("UTC", ["2021-03-14T02:30", "2020-02-29T00:00", "1970-01-01T00:00", "2999-12-31T23:59:59"]),
    ("Asia/Tokyo", ["1970-01-01T00:00", "2999-12-31T23:59"]),
    ("America/Toronto", ["1970-01-01T00:00", "2999-12-31T23:59"]),
    # 44 minutes 30 seconds behind UTC until January 1972.
    ("Africa/Monrovia", ["1971-06-15T12:00", "1971-06-15T12:00:30", "1972-01-06T23:59",
                         "1972-01-07T00:00", "1972-01-07T00:20", "1972-01-07T00:44",
                         "1972-01-07T00:44:30", "1972-01-07T00:45"]),
]

# Moments that are not an answer of the table above.
READINGS = [("2021-03-14T06:59:59.999Z", "America/Toronto"), ("2021-03-14T07:00:00.001Z", "America/Toronto"),
            ("1970-01-01T00:00:00Z", "UTC"), ("1970-01-01T05:00:00Z", "America/Toronto"),
            ("3000-01-01T04:59:59.999Z", "America/Toronto"), ("2999-12-31T14:59:59.999Z", "Asia/Tokyo"),
            ("1972-01-07T00:44:29.999Z", "Africa/Monrovia")]


def full(text):
    return text if len(text) == 19 else text + ":00"


def local():
    to_moment, to_local, seen = [], [], set()
    for zone, texts in LOCALS:
        for text in texts:
            w = dt.datetime.fromisoformat(text)
            kind, earlier, later, _ = resolve(w, zone)
            choices = [None]
            if kind != "normal":
                choices = [None, "refuse", "earlier", "later"]
            for choice in choices:
                case = {"name": "%s %s %s" % (zone, text, choice or "default"), "local": text, "zone": zone}
                if choice:
                    case["choice"] = choice
                if kind != "normal" and choice in (None, "refuse"):
                    case["error"] = kind + "_time"
                else:
                    t = later if choice == "later" else earlier
                    case["moment"], case["kind"] = z(t), kind
                    seen.add((t, zone))
                to_moment.append(case)
    seen |= {(moment(t), zone) for t, zone in READINGS}
    for t, zone in sorted(seen, key=lambda p: (p[1], p[0])):
        a = t.astimezone(tz(zone))
        to_local.append({"name": "%s %s" % (zone, z(t)), "moment": z(t), "zone": zone,
                         "local": a.strftime("%Y-%m-%dT%H:%M:%S"),
                         "offset_seconds": int(a.utcoffset().total_seconds()),
                         "weekday": WEEKDAYS[a.weekday()]})
    bad = [("2021-02-29T10:00", "invalid_date"), ("2021-13-01T10:00", "invalid_date"),
           ("2021-01-01T24:00", "invalid_time"), ("2021-01-01T10:60", "invalid_time"),
           ("2021-01-01 10:00", "invalid_time"), ("2021-01-01T10:00Z", "invalid_time"),
           ("2021-01-01", "invalid_time"), ("1969-12-31T23:59", "out_of_range"),
           ("3000-01-01T00:00", "out_of_range"), ("0099-13-01T10:00", "invalid_date"),
           ("0099-01-01T10:00", "out_of_range")]
    for text, code in bad:
        to_moment.append({"name": "refuse " + text, "local": text, "zone": "UTC", "error": code})
    to_moment.append({"name": "refuse zone", "local": "2021-01-01T10:00", "zone": "EST", "error": "invalid_zone"})
    to_moment.append({"name": "refuse choice", "local": "2021-01-01T10:00", "zone": "UTC",
                      "choice": "compatible", "error": "invalid_option"})
    for choice in ["toString", "constructor", "__proto__"]:
        to_moment.append({"name": "refuse choice " + choice, "local": "2021-01-01T10:00", "zone": "UTC",
                          "choice": choice, "error": "invalid_option"})
    to_moment.append({"name": "empty choice is the default", "local": "2021-01-01T10:00", "zone": "UTC",
                      "choice": "", "moment": "2021-01-01T10:00:00Z", "kind": "normal"})
    to_moment.append({"name": "empty choice refuses a skipped time", "local": "2021-03-14T02:30",
                      "zone": "America/Toronto", "choice": "", "error": "skipped_time"})
    for t, zone in [("1970-01-01T00:00:00Z", "America/Toronto"), ("1969-12-31T14:59:59Z", "Asia/Tokyo"),
                    ("1969-12-31T23:59:59.999Z", "UTC"), ("2999-12-31T15:00:00Z", "Asia/Tokyo"),
                    ("3000-01-01T00:00:00Z", "UTC")]:
        to_local.append({"name": "refuse %s %s" % (zone, t), "moment": t, "zone": zone,
                         "error": "out_of_range"})
    return {"to_moment": to_moment, "to_local": to_local}


# ---- distance ----------------------------------------------------------

def distance():
    out = []
    for name, t, now, zone, day_start in [
        ("same moment", "2021-03-14T12:00:00Z", "2021-03-14T12:00:00Z", "UTC", None),
        ("under a second ago", "2021-03-14T11:59:59.500Z", "2021-03-14T12:00:00Z", "UTC", None),
        ("seconds ago", "2021-03-14T11:59:01Z", "2021-03-14T12:00:00Z", "UTC", None),
        ("a minute ago", "2021-03-14T11:59:00Z", "2021-03-14T12:00:00Z", "UTC", None),
        ("minutes ahead", "2021-03-14T12:59:59Z", "2021-03-14T12:00:00Z", "UTC", None),
        ("three hours ago", "2021-03-14T09:00:00Z", "2021-03-14T12:00:00Z", "America/Toronto", None),
        ("hours across midnight", "2021-03-15T03:00:00Z", "2021-03-15T05:00:00Z", "America/Toronto", None),
        ("same instants, other zone", "2021-03-15T03:00:00Z", "2021-03-15T05:00:00Z", "UTC", None),
        ("in two days", "2021-03-16T12:00:00Z", "2021-03-14T12:00:00Z", "UTC", None),
        ("short day is not a full day", "2021-03-15T04:00:00Z", "2021-03-14T05:00:00Z", "America/Toronto", None),
        ("long day", "2021-11-08T05:00:00Z", "2021-11-07T04:00:00Z", "America/Toronto", None),
        ("weeks in days", "2020-01-01T00:00:00Z", "2021-01-01T00:00:00Z", "Europe/Paris", None),
        ("over the skipped date", "2011-12-30T10:00:00Z", "2011-12-30T09:00:00Z", "Pacific/Apia", None),
        ("day start", "2021-03-14T07:00:00Z", "2021-03-14T09:00:00Z", "America/Toronto", "04:00"),
        ("previous day across the skipped date", "2011-12-29T22:00:00Z", "2011-12-30T22:00:00Z",
         "Pacific/Apia", None),
        ("next day across the skipped date", "2011-12-30T22:00:00Z", "2011-12-29T22:00:00Z",
         "Pacific/Apia", None),
        ("across the skipped date, late day start", "2011-12-29T22:00:00Z", "2011-12-30T22:00:00Z",
         "Pacific/Apia", "04:00"),
        ("years across the skipped date", "2010-01-01T12:00:00Z", "2013-01-01T12:00:00Z",
         "Pacific/Apia", None),
        ("skipped date of 1994", "1995-01-01T12:00:00Z", "1994-12-30T12:00:00Z", "Pacific/Kiritimati", None),
        ("skipped date of 1993", "1993-08-19T12:00:00Z", "1993-08-22T12:00:00Z", "Pacific/Kwajalein", None),
        ("first moment", "1970-01-01T00:00:00Z", "1970-01-02T00:00:00Z", "UTC", None),
        ("sub-second across midnight", "2021-03-13T23:59:59.999Z", "2021-03-14T00:00:00.001Z", "UTC", None),
    ]:
        ds = day_start or "00:00"
        diff = (moment(t) - moment(now)) // dt.timedelta(milliseconds=1)
        for unit, size in [("day", 86400000), ("hour", 3600000), ("minute", 60000), ("second", 1000)]:
            if abs(diff) >= size or unit == "second":
                break
        value = abs(diff) // size * (1 if diff >= 0 else -1)
        case = {"name": name, "moment": t, "now": now, "zone": zone}
        case.update(options(day_start=day_start))
        first, last = sorted([day_of(moment(now), zone, ds), day_of(moment(t), zone, ds)])
        days = 0
        while first < last:
            first += DAY
            days += has(first, zone, ds)
        case.update({"value": value, "unit": unit,
                     "days": days if moment(t) >= moment(now) else -days})
        out.append(case)
    for t, now, zone in [("1970-01-01T00:00:00Z", "2021-01-01T00:00:00Z", "America/Toronto"),
                         ("2021-01-01T00:00:00Z", "3000-01-01T00:00:00Z", "UTC")]:
        out.append({"name": "refuse %s %s %s" % (t, now, zone), "moment": t, "now": now, "zone": zone,
                    "error": "out_of_range"})
    return out


# ---- parsing -----------------------------------------------------------

def parse():
    out = []

    def ok(text, kind, value):
        out.append({"name": "%s %s" % (kind, text), "input": text, "kind": kind, "value": value})

    def bad(text, code="unrecognized"):
        out.append({"name": "refuse %r" % text, "input": text, "error": code})

    for d in ["2021-03-14", "2020-02-29", "1970-01-01", "2999-12-31"]:
        ok(d, "date", d)
    for text in ["2021-03-14T02:30", "2021-03-14T23:59:59"]:
        ok(text, "local-date-time", full(text))
    for text, value in [
        ("2021-03-14T07:00:00Z", "2021-03-14T07:00:00Z"),
        ("2021-03-14t07:00:00z", "2021-03-14T07:00:00Z"),
        ("2021-03-14T02:00:00-05:00", "2021-03-14T07:00:00Z"),
        ("2021-03-14T12:45:00+05:45", "2021-03-14T07:00:00Z"),
        ("2021-01-01T00:00:00+14:00", "2020-12-31T10:00:00Z"),
        ("2021-03-14T07:00:00.5Z", "2021-03-14T07:00:00.500Z"),
        ("2021-03-14T07:00:00.123999Z", "2021-03-14T07:00:00.123Z"),
        ("2021-03-14T07:00:00-00:00", "2021-03-14T07:00:00Z"),
        # A day each side of the range: where some zone still reads a date in it.
        ("1969-12-31T00:00:00Z", "1969-12-31T00:00:00Z"),
        ("3000-01-01T23:59:59Z", "3000-01-01T23:59:59Z"),
    ]:
        ok(text, "moment", value)
    for token in ["today", "yesterday", "tomorrow", "last-week", "next-quarter",
                  "last-90-days-before-today", "last-3660-days-through-today"]:
        ok(token, "period", token)
    for text in ["", " 2021-03-14", "2021-03-14 ", "2021-3-14", "20210314", "14/03/2021",
                 "2021-03-14 02:30", "2021-03-14T2:30", "2021-03-14T02", "2021-03-14T07:00Z",
                 "2021-03-14T07:00:00+0500", "2021-03-14T07:00:00+05", "2021-03-14T07:00:00.Z",
                 "2021-03-14T02:30.5", "next tuesday", "in 3 hours", "Yesterday", "last-7-days",
                 "1615705200"]:
        bad(text)
    bad("2021-02-29", "invalid_date")
    bad("2021-00-10", "invalid_date")
    bad("2021-04-31T10:00", "invalid_date")
    bad("2021-02-30T10:00:00Z", "invalid_date")
    bad("2021-03-14T25:00", "invalid_time")
    bad("2021-03-14T23:59:60Z", "invalid_time")
    bad("2021-03-14T07:00:00+24:00", "invalid_time")
    bad("1969-12-31", "out_of_range")
    bad("3000-01-01", "out_of_range")
    bad("1969-12-31T10:00", "out_of_range")
    bad("1969-12-30T23:59:59.999Z", "out_of_range")
    bad("3000-01-02T00:00:00Z", "out_of_range")
    bad("0099-13-01", "invalid_date")
    bad("0099-13-01T00:00:00Z", "invalid_date")
    bad("0099-01-01", "out_of_range")
    bad("0099-01-01T00:00:00Z", "out_of_range")
    bad("toString")
    bad("__proto__")
    return out


def write(filename, description, body):
    doc = {"version": "v1", "description": description}
    doc.update(body)
    lines = ["{"]
    keys = list(doc)
    for i, key in enumerate(keys):
        value = doc[key]
        comma = "," if i < len(keys) - 1 else ""
        if isinstance(value, list) and value:
            lines.append("  %s: [" % json.dumps(key))
            rows = ["    " + json.dumps(row) for row in value]
            lines.append(",\n".join(rows))
            lines.append("  ]" + comma)
        else:
            lines.append("  %s: %s%s" % (json.dumps(key), json.dumps(value), comma))
    lines.append("}")
    with open(os.path.join(HERE, filename), "w", encoding="utf-8") as f:
        f.write("\n".join(lines) + "\n")


def main():
    write("names.json", "Zone names matched in any capitalisation (ASCII letters only): places, "
          "other names of them, and names of UTC. No clock rules. tzdata is the database version the "
          "vectors were made with.",
          {"tzdata": database()[0], "names": names(), "renames": RENAMES, "utc": UTC_NAMES})
    write("zones.json", "Which names are usable zones, their present-day spelling, and the one "
          "zone a set shares.", zones())
    write("local.json", "Local date and time to a UTC moment and back, with the skipped and the "
          "doubled hour.", local())
    write("periods.json", "Bounds [start, end) of days, weeks, months, quarters and years; the day "
          "of a moment; the days of a range; named periods.",
          {"bounds": bounds(), "day_of": day_of_cases(), "days": days_cases(), "named": named()})
    write("schedule.json", "Next occurrences of a local time on some or all weekdays.",
          {"next": schedule()})
    write("distance.json", "Value, unit and calendar days between a moment and now.",
          {"distance": distance()})
    write("parse.json", "What each accepted text is, and the code each refused one gets.",
          {"parse": parse()})


if __name__ == "__main__":
    main()
