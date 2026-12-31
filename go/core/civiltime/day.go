package civiltime

import "time"

// Options shape days and weeks. The zero value is a Monday week and days
// that start at midnight.
type Options struct {
	WeekStart Weekday // default Monday
	DayStart  string  // "HH:MM" on the zone's clock, default "00:00"
}

// Day is one business day, [Start, End). It starts at the day start and is
// named by the date it starts on.
type Day struct {
	Date       string
	Start, End time.Time
}

// calendar is a zone and the options, checked once.
type calendar struct {
	zone      *time.Location
	weekStart int
	dayStart  int // seconds after midnight
	starts    map[int]int64
}

func newCalendar(zone string, o Options) (calendar, error) {
	_, l, err := loadZone(zone)
	if err != nil {
		return calendar{}, err
	}
	c := calendar{zone: l, starts: map[int]int64{}}
	if o.WeekStart != "" {
		if c.weekStart, err = toWeekdayIndex(o.WeekStart); err != nil {
			return calendar{}, err
		}
	}
	if o.DayStart != "" {
		var ok bool
		if c.dayStart, ok = parseClock(o.DayStart); !ok {
			return calendar{}, refuse(CodeInvalidOption, "day start %q", o.DayStart)
		}
	}
	return c, nil
}

// midnightOf is the midnight of a date; ok is false for a date the zone
// skipped whole.
func (c calendar) midnightOf(day int) (wallTimes, bool) {
	midnight := resolveWall(c.zone, int64(day)*daySeconds)
	return midnight, midnight.kind != Skipped || localDay(c.zone, midnight.next) == day
}

// start is the Unix second at which the day of a date starts, computed once
// per date.
func (c calendar) start(day int) int64 {
	if at, ok := c.starts[day]; ok {
		return at
	}
	var at int64
	switch midnight, ok := c.midnightOf(day); {
	case !ok:
		at = c.start(day + 1)
	case c.dayStart == 0:
		at = midnight.next
	default:
		at = resolveWall(c.zone, int64(day)*daySeconds+int64(c.dayStart)).next
	}
	c.starts[day] = at
	return at
}

func (c calendar) has(day int) bool { return c.start(day) < c.start(day+1) }

// dayOfMoment is the day number of the day a moment belongs to, in range or
// not.
func (c calendar) dayOfMoment(unix int64) int {
	day := localDay(c.zone, unix)
	for unix < c.start(day) {
		day--
	}
	for unix >= c.start(day+1) {
		day++
	}
	return day
}

// dayAt is dayOfMoment, refused when its date is out of range.
func (c calendar) dayAt(unix int64) (int, error) {
	day := c.dayOfMoment(unix)
	return day, inRange(day)
}

// step is the nearest day before (-1) or after (1) that has any time in it.
func (c calendar) step(day, by int) (int, error) {
	for {
		day += by
		if err := inRange(day); err != nil || c.has(day) {
			return day, err
		}
	}
}

// How far apart offsets are sampled, and what counts as skipping a day.
const (
	sampleStep = 90 * daySeconds
	dayJump    = 20 * 3600
)

// daysBetween counts the dates after first up to last that the zone has.
// Skips of a whole day are found by the jump in offset, so the cost grows
// with months, not days.
func (c calendar) daysBetween(first, last int) int {
	count := last - first
	end := int64(last+2) * daySeconds
	for from := int64(first-2) * daySeconds; from < end; from += sampleStep {
		to := min(from+sampleStep, end)
		before := offsetAt(c.zone, from)
		if offsetAt(c.zone, to)-before < dayJump {
			continue
		}
		low, high := from, to
		for high-low > 3600 {
			middle := low + (high-low)/2
			if offsetAt(c.zone, middle)-before < dayJump {
				low = middle
			} else {
				high = middle
			}
		}
		near := localDay(c.zone, high)
		for day := near - 2; day <= near; day++ {
			if _, ok := c.midnightOf(day); !ok && day > first && day <= last {
				count--
			}
		}
	}
	return count
}

func (c calendar) day(n int) Day {
	return Day{Date: formatDate(n), Start: utc(c.start(n)), End: utc(c.start(n + 1))}
}

// DayOf returns the day a moment belongs to.
func DayOf(moment time.Time, zone string, o Options) (Day, error) {
	c, err := newCalendar(zone, o)
	if err != nil {
		return Day{}, err
	}
	if err := checkMoment(moment); err != nil {
		return Day{}, err
	}
	day, err := c.dayAt(moment.Unix())
	if err != nil {
		return Day{}, err
	}
	return c.day(day), nil
}

// Days returns the days of [from, to), two dates; to may be 3000-01-01. A
// date the zone skipped is not listed.
func Days(from, to, zone string, o Options) ([]Day, error) {
	c, err := newCalendar(zone, o)
	if err != nil {
		return nil, err
	}
	first, err := parseDate(from)
	if err != nil {
		return nil, err
	}
	after, err := parseEndDate(to)
	if err != nil {
		return nil, err
	}
	if after < first || after-first > 3700 {
		return nil, refuse(CodeOutOfRange, "days from %s to %s: want 0 to 3700", from, to)
	}
	var days []Day
	for n := first; n < after; n++ {
		if c.has(n) {
			days = append(days, c.day(n))
		}
	}
	return days, nil
}
