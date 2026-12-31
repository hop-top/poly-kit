package civiltime

import "time"

// DistanceUnit is the unit of a Distance.
type DistanceUnit string

const (
	Seconds DistanceUnit = "second"
	Minutes DistanceUnit = "minute"
	Hours   DistanceUnit = "hour"
	DaysOf  DistanceUnit = "day"
)

// Distance is how far a moment is from now, in numbers; wording is the
// caller's.
type Distance struct {
	Value int64 // whole units, rounded toward zero; negative in the past
	Unit  DistanceUnit
	Days  int // days the zone has between the two: -1 is yesterday
}

// DistanceFrom returns the distance from now to moment.
func DistanceFrom(moment, now time.Time, zone string, o Options) (Distance, error) {
	c, err := newCalendar(zone, o)
	if err != nil {
		return Distance{}, err
	}
	for _, t := range []time.Time{moment, now} {
		if err := checkMoment(t); err != nil {
			return Distance{}, err
		}
	}
	// Milliseconds, as in the other ports: a time.Duration stops at 292 years.
	diff := moment.UnixMilli() - now.UnixMilli()
	unit, size := Seconds, int64(1000)
	for _, step := range []struct {
		unit DistanceUnit
		size int64
	}{{DaysOf, daySeconds * 1000}, {Hours, 3_600_000}, {Minutes, 60_000}} {
		if diff >= step.size || diff <= -step.size {
			unit, size = step.unit, step.size
			break
		}
	}
	to, err := c.dayAt(moment.Unix())
	if err != nil {
		return Distance{}, err
	}
	from, err := c.dayAt(now.Unix())
	if err != nil {
		return Distance{}, err
	}
	days := c.daysBetween(min(from, to), max(from, to))
	if to < from {
		days = -days
	}
	return Distance{Value: diff / size, Unit: unit, Days: days}, nil
}
