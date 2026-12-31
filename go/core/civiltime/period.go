package civiltime

import (
	"regexp"
	"time"
)

// Unit is a calendar unit.
type Unit string

const (
	UnitDay     Unit = "day"
	UnitWeek    Unit = "week"
	UnitMonth   Unit = "month"
	UnitQuarter Unit = "quarter"
	UnitYear    Unit = "year"
)

// Period is [Start, End). From is the first date, To the date after the last.
type Period struct {
	From, To   string
	Start, End time.Time
}

var monthsIn = map[Unit]int{UnitMonth: 1, UnitQuarter: 3, UnitYear: 12}

// unitDays is the first date of the unit holding day, and of the one after.
func unitDays(unit Unit, day, weekStart int) (first, after int, err error) {
	switch unit {
	case UnitDay:
		return day, day + 1, nil
	case UnitWeek:
		first = day - (weekdayIndex(day)-weekStart+7)%7
		return first, first + 7, nil
	}
	months, ok := monthsIn[unit]
	if !ok {
		return 0, 0, refuse(CodeInvalidOption, "unit %q", unit)
	}
	year, month, _ := civil(day)
	start := int(month) - (int(month)-1)%months
	return dayNumber(year, start, 1), dayNumber(year, start+months, 1), nil
}

// period refuses one that begins before the range or ends after 3000-01-01.
func (c calendar) period(first, after int) (Period, error) {
	if err := inRange(first); err != nil {
		return Period{}, err
	}
	if after > lastDay+1 {
		return Period{}, inRange(after)
	}
	return Period{
		From:  formatDate(first),
		To:    formatDate(after),
		Start: utc(c.start(first)),
		End:   utc(c.start(after)),
	}, nil
}

// Bounds returns the day, week, month, quarter or year holding a date.
func Bounds(unit Unit, date, zone string, o Options) (Period, error) {
	c, err := newCalendar(zone, o)
	if err != nil {
		return Period{}, err
	}
	day, err := parseDate(date)
	if err != nil {
		return Period{}, err
	}
	first, after, err := unitDays(unit, day, c.weekStart)
	if err != nil {
		return Period{}, err
	}
	return c.period(first, after)
}

var (
	relativeToken = regexp.MustCompile(`^(this|last|next)-(week|month|quarter|year)$`)
	lastDaysToken = regexp.MustCompile(`^last-([1-9]\d{0,3})-days-(before|through)-today$`)
)

// IsPeriodToken reports whether a text is the token of a named period.
func IsPeriodToken(token string) bool {
	if token == "today" || token == "yesterday" || token == "tomorrow" {
		return true
	}
	if m := lastDaysToken.FindStringSubmatch(token); m != nil {
		return atoi(m[1]) <= 3660
	}
	return relativeToken.MatchString(token)
}

// Named returns a period relative to now: today, yesterday, tomorrow,
// this-, last- or next- week, month, quarter or year, and
// last-N-days-before-today or last-N-days-through-today.
func Named(token string, now time.Time, zone string, o Options) (Period, error) {
	c, err := newCalendar(zone, o)
	if err != nil {
		return Period{}, err
	}
	if !IsPeriodToken(token) {
		return Period{}, refuse(CodeUnrecognized, "period %q", token)
	}
	if err := checkMoment(now); err != nil {
		return Period{}, err
	}
	today, err := c.dayAt(now.Unix())
	if err != nil {
		return Period{}, err
	}
	switch token {
	case "today":
		return c.period(today, today+1)
	case "yesterday", "tomorrow":
		by := 1
		if token == "yesterday" {
			by = -1
		}
		day, err := c.step(today, by)
		if err != nil {
			return Period{}, err
		}
		return c.period(day, day+1)
	}
	if m := lastDaysToken.FindStringSubmatch(token); m != nil {
		first, after, left := today, today, atoi(m[1])
		if m[2] == "through" {
			after, left = today+1, left-1
		}
		for ; left > 0; left-- {
			if first, err = c.step(first, -1); err != nil {
				return Period{}, err
			}
		}
		return c.period(first, after)
	}
	m := relativeToken.FindStringSubmatch(token)
	which, unit := m[1], Unit(m[2])
	first, after, err := unitDays(unit, today, c.weekStart)
	if err != nil {
		return Period{}, err
	}
	switch which {
	case "last":
		first, after, err = unitDays(unit, first-1, c.weekStart)
	case "next":
		first, after, err = unitDays(unit, after, c.weekStart)
	}
	if err != nil {
		return Period{}, err
	}
	return c.period(first, after)
}
