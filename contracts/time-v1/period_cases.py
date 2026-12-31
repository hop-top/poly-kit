"""Cases for periods.json and schedule.json: inputs only, answered by oracle.py."""
import datetime as dt
import re

from oracle import (DAY, MINUTE, WEEKDAYS, at, date, day_of, has, moment, resolve, span, start, step,
                    unit_dates, options, wall, z)

# ---- periods -----------------------------------------------------------

CHANGE_DAYS = [
    ("America/Toronto", ["2021-03-13", "2021-03-14", "2021-11-06", "2021-11-07"]),
    ("America/St_Johns", ["2021-03-14", "2021-11-07", "2010-11-06", "2010-11-07"]),
    ("Europe/Paris", ["2021-03-28", "2021-10-31"]),
    ("Asia/Kolkata", ["2021-03-14"]),
    ("Asia/Kathmandu", ["1985-12-31", "1986-01-01"]),
    ("Australia/Lord_Howe", ["2021-04-03", "2021-04-04", "2021-10-02", "2021-10-03"]),
    ("Pacific/Apia", ["2011-12-29", "2011-12-30", "2011-12-31"]),
    ("America/Sao_Paulo", ["2018-11-03", "2018-11-04", "2019-02-16", "2019-02-17"]),
    ("UTC", ["2021-03-14"]),
]
DAY_STARTS = ["00:00", "04:00", "06:15", "02:30"]


def bounds():
    out = []

    def add(unit, d, zone, week_start=None, day_start=None):
        first, after = unit_dates(unit, date(d), week_start or "monday")
        case = {"name": " ".join(filter(None, [zone, unit, d, week_start, day_start])),
                "unit": unit, "date": d, "zone": zone}
        case.update(options(week_start, day_start))
        case.update(span(first, after, zone, day_start or "00:00"))
        out.append(case)

    for zone, days in CHANGE_DAYS:
        for d in days:
            for day_start in DAY_STARTS:
                add("day", d, zone, day_start=None if day_start == "00:00" else day_start)
    for d in ["2021-10-02", "2021-10-03"]:
        add("day", d, "Australia/Lord_Howe", day_start="02:15")
    for d in ["2021-11-06", "2021-11-07"]:
        add("day", d, "America/Toronto", day_start="01:30")
    for zone, d in [("America/Toronto", "2021-03-14"), ("America/Toronto", "2021-11-07"),
                    ("Europe/Paris", "2021-03-28"), ("Pacific/Apia", "2011-12-30"),
                    ("America/Sao_Paulo", "2018-11-04"), ("UTC", "2021-03-14")]:
        for week_start in [None, "sunday", "saturday"]:
            add("week", d, zone, week_start)
        add("week", d, zone, "sunday", "04:00")
    for zone in ["America/Toronto", "Asia/Kathmandu", "UTC"]:
        for d in ["2020-02-29", "2021-02-28", "2021-03-31", "2021-12-31", "2021-01-01"]:
            for unit in ["month", "quarter", "year"]:
                add(unit, d, zone)
        add("month", "2020-02-15", zone, day_start="06:15")
        add("day", "2020-02-29", zone)
        add("week", "2020-12-31", zone)
    add("month", "2011-12-15", "Pacific/Apia")
    add("month", "2018-11-15", "America/Sao_Paulo")
    add("quarter", "2021-11-07", "America/St_Johns", day_start="02:30")
    for zone in ["UTC", "Asia/Tokyo", "America/Toronto"]:
        for unit, d in [("day", "1970-01-01"), ("month", "1970-01-01"), ("year", "1970-06-15"),
                        ("day", "2999-12-31"), ("month", "2999-12-01"), ("quarter", "2999-12-31"),
                        ("year", "2999-01-01")]:
            add(unit, d, zone)
    add("week", "1970-01-01", "UTC", "thursday")
    add("week", "2999-12-31", "UTC", "wednesday")
    add("day", "1971-06-15", "Africa/Monrovia")
    add("day", "1972-01-07", "Africa/Monrovia")
    out.append({"name": "empty options are the defaults", "unit": "week", "date": "2021-03-17",
                "zone": "UTC", "week_start": "", "day_start": "",
                **span(date("2021-03-15"), date("2021-03-22"), "UTC", "00:00")})
    for unit, d, zone, extra, code in [
        ("day", "2021-02-29", "UTC", {}, "invalid_date"),
        ("day", "2021-1-1", "UTC", {}, "invalid_date"),
        ("day", "1969-12-31", "UTC", {}, "out_of_range"),
        ("week", "1970-01-01", "UTC", {}, "out_of_range"),
        ("week", "2999-12-31", "UTC", {}, "out_of_range"),
        ("day", "0099-13-01", "UTC", {}, "invalid_date"),
        ("toString", "2021-01-01", "UTC", {}, "invalid_option"),
        ("constructor", "2021-01-01", "UTC", {}, "invalid_option"),
        ("__proto__", "2021-01-01", "UTC", {}, "invalid_option"),
        ("hasOwnProperty", "2021-01-01", "UTC", {}, "invalid_option"),
        ("week", "2021-01-01", "UTC", {"week_start": "toString"}, "invalid_option"),
        ("day", "2021-01-01", "UTC", {"day_start": "toString"}, "invalid_option"),
        ("day", "3000-01-01", "UTC", {}, "out_of_range"),
        ("fortnight", "2021-01-01", "UTC", {}, "invalid_option"),
        ("week", "2021-01-01", "UTC", {"week_start": "mon"}, "invalid_option"),
        ("day", "2021-01-01", "UTC", {"day_start": "24:00"}, "invalid_option"),
        ("day", "2021-01-01", "UTC", {"day_start": "4:00"}, "invalid_option"),
        ("day", "2021-01-01", "EST", {}, "invalid_zone"),
    ]:
        case = {"name": "refuse %s %s %s %s" % (unit, d, zone, sorted(extra.values())),
                "unit": unit, "date": d, "zone": zone, "error": code}
        case.update(extra)
        out.append(case)
    return out


def day_of_cases():
    out = []
    probes = []
    # Both sides of both midnights of every change day, and of each day start.
    for zone, days in CHANGE_DAYS:
        for d in days:
            for day_start in DAY_STARTS:
                for edge in [start(date(d), zone, day_start), start(date(d) + DAY, zone, day_start)]:
                    probes.append((edge - MINUTE, zone, day_start))
                    probes.append((edge, zone, day_start))
    # The second pass of a repeated hour.
    probes += [(moment("2010-11-07T03:00:00Z"), "America/St_Johns", "00:00"),
               (moment("2021-11-07T06:15:00Z"), "America/Toronto", "01:30")]
    for t, zone, day_start in sorted(set(probes), key=lambda p: (p[1], p[2], p[0])):
        d = day_of(t, zone, day_start)
        case = {"name": "%s %s start %s" % (zone, z(t), day_start), "moment": z(t), "zone": zone}
        case.update(options(day_start=None if day_start == "00:00" else day_start))
        case.update({"date": d.isoformat(), "start": z(start(d, zone, day_start)),
                     "end": z(start(d + DAY, zone, day_start))})
        out.append(case)
    for t, zone, day_start in [("2021-03-14T04:59:59.999Z", "America/Toronto", "00:00"),
                               ("2021-03-14T05:00:00.001Z", "America/Toronto", "00:00"),
                               ("1970-01-01T00:00:00Z", "UTC", "00:00"),
                               ("2999-12-31T23:59:59.999Z", "UTC", "00:00"),
                               ("1969-12-31T15:00:00Z", "Asia/Tokyo", "00:00"),
                               ("1972-01-07T00:44:29.999Z", "Africa/Monrovia", "00:00")]:
        d = day_of(moment(t), zone, day_start)
        out.append({"name": "%s %s limits and fractions" % (zone, t), "moment": t, "zone": zone,
                    "date": d.isoformat(), "start": z(start(d, zone, day_start)),
                    "end": z(start(d + DAY, zone, day_start))})
    out.append({"name": "empty day start is midnight", "moment": "2021-06-15T12:00:00Z", "zone": "UTC",
                "day_start": "", "date": "2021-06-15", "start": "2021-06-15T00:00:00Z",
                "end": "2021-06-16T00:00:00Z"})
    for t, zone, extra, code in [
            ("1970-01-01T00:00:00Z", "America/Toronto", {}, "out_of_range"),
            ("1970-01-01T02:00:00Z", "UTC", {"day_start": "04:00"}, "out_of_range"),
            ("3000-01-01T00:00:00Z", "UTC", {}, "out_of_range"),
            ("2021-01-01T00:00:00Z", "UTC", {"day_start": "constructor"}, "invalid_option")]:
        out.append({"name": "refuse %s %s %s" % (zone, t, sorted(extra.values())), "moment": t,
                    "zone": zone, "error": code, **extra})
    return out


def days_cases():
    out = []
    for name, first, after, zone, day_start in [
        ("spring forward", "2021-03-13", "2021-03-16", "America/Toronto", "00:00"),
        ("fall back", "2021-11-06", "2021-11-09", "America/Toronto", "06:15"),
        ("skipped date left out", "2011-12-28", "2012-01-02", "Pacific/Apia", "00:00"),
        ("skipped date, late day start", "2011-12-28", "2012-01-02", "Pacific/Apia", "04:00"),
        ("only the skipped date", "2011-12-30", "2011-12-31", "Pacific/Apia", "00:00"),
        ("missing midnight", "2018-11-03", "2018-11-06", "America/Sao_Paulo", "00:00"),
        ("half hour change", "2021-10-02", "2021-10-05", "Australia/Lord_Howe", "02:30"),
        ("leap day", "2020-02-28", "2020-03-02", "UTC", "00:00"),
        ("empty range", "2021-01-01", "2021-01-01", "UTC", "00:00"),
        ("first days", "1970-01-01", "1970-01-03", "Asia/Tokyo", "00:00"),
        ("last days, to the day after the range", "2999-12-30", "3000-01-01", "UTC", "00:00"),
        ("sub-minute offset ends", "1972-01-05", "1972-01-09", "Africa/Monrovia", "00:00"),
        ("skipped date at the end of 1994", "1994-12-29", "1995-01-03", "Pacific/Kiritimati", "00:00"),
    ]:
        d, rows = date(first), []
        while d < date(after):
            if has(d, zone, day_start):
                rows.append({"date": d.isoformat(), "start": z(start(d, zone, day_start)),
                             "end": z(start(d + DAY, zone, day_start))})
            d += DAY
        case = {"name": name, "from": first, "to": after, "zone": zone}
        case.update(options(day_start=None if day_start == "00:00" else day_start))
        case["days"] = rows
        out.append(case)
    out.append({"name": "refuse reversed", "from": "2021-01-02", "to": "2021-01-01", "zone": "UTC",
                "error": "out_of_range"})
    out.append({"name": "refuse too long", "from": "1970-01-01", "to": "2999-01-01", "zone": "UTC",
                "error": "out_of_range"})
    for first, after in [("1969-12-31", "1970-01-02"), ("2999-12-31", "3000-01-02"),
                         ("3000-01-01", "3000-01-01")]:
        out.append({"name": "refuse %s to %s" % (first, after), "from": first, "to": after, "zone": "UTC",
                    "error": "out_of_range"})
    out.append({"name": "empty day start is midnight", "from": "2021-01-01", "to": "2021-01-02",
                "zone": "UTC", "day_start": "",
                "days": [{"date": "2021-01-01", "start": "2021-01-01T00:00:00Z",
                          "end": "2021-01-02T00:00:00Z"}]})
    return out


def named_dates(token, today, zone, day_start, week_start):
    def walk(d, by, n):
        for _ in range(n):
            d = step(d, zone, day_start, by)
        return d

    if token == "today":
        return today, today + DAY
    if token in ("yesterday", "tomorrow"):
        d = step(today, zone, day_start, DAY if token == "tomorrow" else -DAY)
        return d, d + DAY
    m = re.fullmatch(r"last-(\d+)-days-(before|through)-today", token)
    if m:
        n, mode = int(m.group(1)), m.group(2)
        if mode == "before":
            return walk(today, -DAY, n), today
        return walk(today, -DAY, n - 1), today + DAY
    which, unit = token.split("-")
    first, after = unit_dates(unit, today, week_start)
    if which == "last":
        first, after = unit_dates(unit, first - DAY, week_start)
    elif which == "next":
        first, after = unit_dates(unit, after, week_start)
    return first, after


TOKENS = ["today", "yesterday", "tomorrow", "this-week", "last-week", "next-week", "this-month",
          "last-month", "next-month", "this-quarter", "last-quarter", "next-quarter", "this-year",
          "last-year", "next-year", "last-1-days-before-today", "last-7-days-before-today",
          "last-7-days-through-today", "last-1-days-through-today", "last-30-days-before-today"]


def named():
    out = []

    def add(token, now, zone, week_start=None, day_start=None):
        ds, ws = day_start or "00:00", week_start or "monday"
        today = day_of(moment(now), zone, ds)
        first, after = named_dates(token, today, zone, ds, ws)
        case = {"name": " ".join(filter(None, [token, now, zone, week_start, day_start])),
                "token": token, "now": now, "zone": zone}
        case.update(options(week_start, day_start))
        case.update(span(first, after, zone, ds))
        out.append(case)

    for token in TOKENS:
        add(token, "2021-03-15T12:00:00Z", "America/Toronto")
    for token in ["today", "yesterday", "this-week", "last-week", "this-month", "last-month",
                  "this-year", "last-7-days-through-today"]:
        add(token, "2021-01-01T03:00:00Z", "America/Toronto")
        add(token, "2021-01-01T03:00:00Z", "Europe/Paris", "sunday", "04:00")
    for week_start in ["sunday", "saturday"]:
        for token in ["this-week", "last-week", "next-week"]:
            add(token, "2021-11-07T12:00:00Z", "America/Toronto", week_start)
    # Around the skipped date.
    for token in ["yesterday", "last-7-days-before-today", "last-7-days-through-today"]:
        add(token, "2011-12-30T12:00:00Z", "Pacific/Apia")
    add("tomorrow", "2011-12-29T22:00:00Z", "Pacific/Apia")
    add("today", "2011-12-30T09:59:00Z", "Pacific/Apia")
    add("today", "2011-12-30T10:00:00Z", "Pacific/Apia")
    # Before the day starts, today is still yesterday's date.
    add("today", "2021-03-14T07:59:00Z", "America/Toronto", day_start="04:00")
    add("today", "2021-03-14T08:00:00Z", "America/Toronto", day_start="04:00")
    add("today", "2021-03-01T04:00:00Z", "America/Toronto", day_start="06:15")
    add("last-month", "2020-03-01T04:00:00Z", "America/Toronto", day_start="06:15")
    add("today", "2021-03-14T04:59:59.999Z", "America/Toronto")
    add("today", "2021-03-14T05:00:00.001Z", "America/Toronto")
    add("today", "1970-01-01T00:00:00Z", "UTC")
    add("today", "2999-12-31T23:59:59.999Z", "UTC")
    add("this-month", "2999-12-31T12:00:00Z", "UTC")
    add("this-year", "2999-06-15T12:00:00Z", "UTC")
    out.append({"name": "empty options are the defaults", "token": "this-week",
                "now": "2021-03-17T12:00:00Z", "zone": "UTC", "week_start": "", "day_start": "",
                **span(date("2021-03-15"), date("2021-03-22"), "UTC", "00:00")})
    for token, now, zone in [("yesterday", "1970-01-01T12:00:00Z", "UTC"),
                             ("last-week", "1970-01-01T12:00:00Z", "UTC"),
                             ("this-week", "1970-01-01T12:00:00Z", "UTC"),
                             ("last-1-days-before-today", "1970-01-01T12:00:00Z", "UTC"),
                             ("today", "1970-01-01T00:00:00Z", "America/Toronto"),
                             ("tomorrow", "2999-12-31T12:00:00Z", "UTC"),
                             ("next-year", "2999-06-15T12:00:00Z", "UTC"),
                             ("today", "3000-01-01T00:00:00Z", "UTC")]:
        out.append({"name": "refuse %s %s %s" % (token, now, zone), "token": token, "now": now,
                    "zone": zone, "error": "out_of_range"})
    for token in ["", "Today", "this week", "last-days", "last-7-days", "last-0-days-before-today",
                  "last-07-days-before-today", "last-3661-days-before-today", "last-fortnight",
                  "toString", "constructor", "__proto__", "this-toString"]:
        out.append({"name": "refuse %r" % token, "token": token, "now": "2021-03-15T12:00:00Z",
                    "zone": "UTC", "error": "unrecognized"})
    return out


# ---- schedules ---------------------------------------------------------

def occurrences(hhmm, weekdays, zone, after, count):
    d = wall(after, zone).date() - 3 * DAY
    out, last = [], after
    while len(out) < count:
        if weekdays is None or WEEKDAYS[d.weekday()] in weekdays:
            kind, _, _, nxt = resolve(at(d, hhmm), zone)
            if nxt > last:
                out.append({"date": d.isoformat(), "moment": z(nxt), "kind": kind})
                last = nxt
        d += DAY
    return out


def schedule():
    out = []

    def add(name, zone, hhmm, after, count=3, weekdays=None):
        case = {"name": "%s %s %s" % (zone, hhmm, name), "zone": zone, "at": hhmm, "after": after,
                "count": count}
        if weekdays:
            case["weekdays"] = weekdays
        case["occurrences"] = occurrences(hhmm, weekdays, zone, moment(after), count)
        out.append(case)

    add("over spring forward", "America/Toronto", "09:00", "2021-03-12T15:00:00Z")
    add("skipped hour", "America/Toronto", "02:30", "2021-03-13T00:00:00Z")
    add("skipped hour, asked at the moved moment", "America/Toronto", "02:30", "2021-03-14T07:00:00Z")
    add("skipped hour, asked just before", "America/Toronto", "02:30", "2021-03-14T06:59:00Z")
    add("doubled hour", "America/Toronto", "01:30", "2021-11-06T00:00:00Z")
    add("doubled hour, asked between the passes", "America/Toronto", "01:30", "2021-11-07T05:45:00Z")
    add("exactly at an occurrence", "America/Toronto", "09:00", "2021-06-01T13:00:00Z")
    add("over fall back", "Europe/Paris", "02:30", "2021-10-29T12:00:00Z", 4)
    add("over spring forward", "Europe/Paris", "02:00", "2021-03-27T12:00:00Z")
    add("early change", "America/St_Johns", "00:00", "2010-11-05T12:00:00Z")
    add("early change repeat", "America/St_Johns", "23:30", "2010-11-06T12:00:00Z")
    add("half hour skipped", "Australia/Lord_Howe", "02:15", "2021-10-01T00:00:00Z")
    add("half hour doubled", "Australia/Lord_Howe", "01:45", "2021-04-02T00:00:00Z")
    add("skipped date", "Pacific/Apia", "09:00", "2011-12-29T00:00:00Z", 4)
    add("skipped date midnight", "Pacific/Apia", "00:00", "2011-12-29T00:00:00Z")
    add("skipped date weekly", "Pacific/Apia", "09:00", "2011-12-24T00:00:00Z", 3, ["friday"])
    add("missing midnight", "America/Sao_Paulo", "00:00", "2018-11-02T12:00:00Z")
    add("offset change", "Asia/Kathmandu", "00:10", "1985-12-30T12:00:00Z")
    add("no changes", "Asia/Kolkata", "09:00", "2021-03-13T00:00:00Z")
    add("leap day", "UTC", "23:59", "2020-02-27T23:59:00Z")
    add("a millisecond before", "UTC", "09:00", "2021-06-01T08:59:59.999Z", 1)
    add("a millisecond after", "UTC", "09:00", "2021-06-01T09:00:00.001Z", 1)
    add("first day", "Asia/Tokyo", "00:00", "1969-12-31T15:00:00Z", 2)
    add("last day", "UTC", "09:00", "2999-12-30T12:00:00Z", 1)
    add("sub-minute offset", "Africa/Monrovia", "00:20", "1972-01-05T12:00:00Z", 3)
    add("weekdays", "America/Toronto", "09:00", "2021-03-11T15:00:00Z", 6,
        ["monday", "wednesday", "friday"])
    add("weekly on the change day", "America/Toronto", "02:30", "2021-03-01T00:00:00Z", 3, ["sunday"])
    add("year end", "Europe/Paris", "00:00", "2021-12-30T12:00:00Z", 3, ["saturday", "sunday"])
    for name, hhmm, extra, code in [
        ("bad time", "24:00", {}, "invalid_time"),
        ("seconds", "09:00:00", {}, "invalid_time"),
        ("no weekdays", "09:00", {"weekdays": []}, "invalid_option"),
        ("bad weekday", "09:00", {"weekdays": ["mon"]}, "invalid_option"),
        ("prototype weekday", "09:00", {"weekdays": ["toString"]}, "invalid_option"),
        ("after before the first day", "09:00", {"after": "1969-12-31T23:59:59Z"}, "out_of_range"),
        ("past the last day", "09:00", {"after": "2999-12-31T12:00:00Z"}, "out_of_range"),
        ("running past the last day", "09:00", {"after": "2999-12-30T12:00:00Z", "count": 2},
         "out_of_range"),
        ("zero count", "09:00", {"count": 0}, "out_of_range"),
        ("huge count", "09:00", {"count": 1001}, "out_of_range"),
    ]:
        case = {"name": "refuse " + name, "zone": "UTC", "at": hhmm, "after": "2021-01-01T00:00:00Z",
                "count": 1, "error": code}
        case.update(extra)
        out.append(case)
    return out
