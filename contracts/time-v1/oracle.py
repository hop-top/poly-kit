"""Clock readings and moments, found by searching UTC in 30 second steps.

Brute force: offsets, how often a reading occurs, the moments of a normal or
doubled one, the moment the clock changes and whether a date exists. Written
rules: the two readings of a skipped time, which date a day is named by and
the calendar arithmetic of weeks, months, quarters and years."""
import datetime as dt
import zoneinfo

UTC = dt.timezone.utc
MINUTE = dt.timedelta(minutes=1)
# Some zones were a number of seconds off a whole minute after 1970.
STEP = dt.timedelta(seconds=30)
DAY = dt.timedelta(days=1)
SPAN = dt.timedelta(hours=50)
WEEKDAYS = ["monday", "tuesday", "wednesday", "thursday", "friday", "saturday", "sunday"]
def tz(name):
    return zoneinfo.ZoneInfo("UTC" if name == "UTC" else name)


def z(t):
    text = t.astimezone(UTC).strftime("%Y-%m-%dT%H:%M:%S")
    if t.microsecond:
        text += ".%03d" % (t.microsecond // 1000)
    return text + "Z"


def moment(text):
    return dt.datetime.fromisoformat(text.replace("Z", "+00:00"))


def wall(t, zone):
    return t.astimezone(tz(zone)).replace(tzinfo=None)


def around(w):
    t = w.replace(tzinfo=UTC) - SPAN
    end = w.replace(tzinfo=UTC) + SPAN
    while t <= end:
        yield t
        t += STEP


_cache = {}


def resolve(w, zone):
    """(kind, earlier, later, next valid) of the local time w."""
    key = (w, zone)
    if key not in _cache:
        hits = [t for t in around(w) if wall(t, zone) == w]
        if len(hits) == 1:
            _cache[key] = ("normal", hits[0], hits[0], hits[0])
        elif hits:
            _cache[key] = ("doubled", hits[0], hits[-1], hits[0])
        else:
            aw = w.replace(tzinfo=UTC)
            before = (aw - SPAN).astimezone(tz(zone)).utcoffset()
            after = (aw + SPAN).astimezone(tz(zone)).utcoffset()
            nxt = next(t for t in around(w) if wall(t, zone) > w)
            _cache[key] = ("skipped", aw - after, aw - before, nxt)
    return _cache[key]


def date(text):
    return dt.date.fromisoformat(text)


def at(d, hhmm):
    return dt.datetime.combine(d, dt.time.fromisoformat(hhmm))


def exists(d, zone):
    return wall(resolve(at(d, "00:00"), zone)[3], zone).date() == d


def start(d, zone, day_start="00:00"):
    while not exists(d, zone):
        d += DAY
    return resolve(at(d, day_start), zone)[3]


def day_of(t, zone, day_start="00:00"):
    d = wall(t, zone).date()
    while t < start(d, zone, day_start):
        d -= DAY
    while t >= start(d + DAY, zone, day_start):
        d += DAY
    return d


def has(d, zone, day_start):
    return start(d, zone, day_start) < start(d + DAY, zone, day_start)


def step(d, zone, day_start, by):
    d += by
    while not has(d, zone, day_start):
        d += by
    return d


def add_months(d, n):
    y, m = divmod(d.year * 12 + d.month - 1 + n, 12)
    return dt.date(y, m + 1, 1)


def unit_dates(unit, d, week_start="monday"):
    if unit == "day":
        return d, d + DAY
    if unit == "week":
        first = d - DAY * ((d.weekday() - WEEKDAYS.index(week_start)) % 7)
        return first, first + 7 * DAY
    months = {"month": 1, "quarter": 3, "year": 12}[unit]
    first = dt.date(d.year, (d.month - 1) // months * months + 1, 1)
    return first, add_months(first, months)


def span(first, after, zone, day_start):
    return {"from": first.isoformat(), "to": after.isoformat(),
            "start": z(start(first, zone, day_start)), "end": z(start(after, zone, day_start))}


def options(week_start=None, day_start=None):
    out = {}
    if week_start:
        out["week_start"] = week_start
    if day_start:
        out["day_start"] = day_start
    return out
