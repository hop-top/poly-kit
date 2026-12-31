package civiltime

import (
	"slices"
	"time"
)

// Schedule is a local time, on every day or on some weekdays.
type Schedule struct {
	At       string    // "HH:MM" on the zone's clock
	Weekdays []Weekday // nil: every day
}

// Occurrence is one time a schedule comes around.
type Occurrence struct {
	Date   string // the date it was due
	Moment time.Time
	// Skipped: that time did not exist, Moment is the next one that did.
	// Doubled: it came twice, Moment is the first.
	Kind Kind
}

// Next returns the first count occurrences strictly after a moment, one per
// date.
func Next(s Schedule, zone string, after time.Time, count int) ([]Occurrence, error) {
	_, l, err := loadZone(zone)
	if err != nil {
		return nil, err
	}
	at, ok := parseClock(s.At)
	if !ok {
		return nil, refuse(CodeInvalidTime, "want HH:MM, got %q", s.At)
	}
	var days []int
	for _, w := range s.Weekdays {
		i, err := toWeekdayIndex(w)
		if err != nil {
			return nil, err
		}
		days = append(days, i)
	}
	if s.Weekdays != nil && len(days) == 0 {
		return nil, refuse(CodeInvalidOption, "no weekdays")
	}
	if count < 1 || count > 1000 {
		return nil, refuse(CodeOutOfRange, "count %d: want 1 to 1000", count)
	}
	if err := checkMoment(after); err != nil {
		return nil, err
	}
	start := localDay(l, after.Unix())
	if err := inRange(start); err != nil {
		return nil, err
	}
	last := after
	out := make([]Occurrence, 0, count)
	// A change can move an occurrence past its date, so start a little back.
	for day := start - 3; len(out) < count; day++ {
		if days != nil && !slices.Contains(days, weekdayIndex(day)) {
			continue
		}
		found := resolveWall(l, int64(day)*daySeconds+int64(at))
		moment := utc(found.next)
		if !moment.After(last) {
			continue
		}
		if err := inRange(day); err != nil {
			return nil, err
		}
		last = moment
		out = append(out, Occurrence{Date: formatDate(day), Moment: moment, Kind: found.kind})
	}
	return out, nil
}
