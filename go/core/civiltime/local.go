package civiltime

import (
	"regexp"
	"slices"
	"time"
)

// Kind says whether a clock reading exists once, never or twice.
type Kind string

const (
	Normal  Kind = "normal"
	Skipped Kind = "skipped"
	Doubled Kind = "doubled"
)

// Choice says what to do with a skipped or doubled reading. The zero value
// refuses it.
type Choice string

const (
	Refuse  Choice = "refuse"
	Earlier Choice = "earlier"
	Later   Choice = "later"
)

// Moment is the moment a clock reading names, and which case the reading was.
type Moment struct {
	Moment time.Time
	Kind   Kind
}

// Local is what the clock and calendar of a zone read at a moment.
type Local struct {
	DateTime      string // YYYY-MM-DDTHH:MM:SS
	Date          string // YYYY-MM-DD
	Time          string // HH:MM:SS
	OffsetSeconds int
	Weekday       Weekday
}

var localPattern = regexp.MustCompile(`^(\d{4}-\d{2}-\d{2})T(\d{2}):(\d{2})(?::(\d{2}))?$`)

// wallTimes are the Unix seconds of a clock reading. Skipped: earlier and
// later are the reading under the offset after and before the change, and
// next is the change itself.
type wallTimes struct {
	kind                 Kind
	earlier, later, next int64
}

// resolveWall takes wall: the clock reading as if it were UTC.
func resolveWall(l *time.Location, wall int64) wallTimes {
	before := offsetAt(l, wall-2*daySeconds)
	after := offsetAt(l, wall+2*daySeconds)
	var hits []int64
	for _, offset := range []int64{before, offsetAt(l, wall), after} {
		if t := wall - offset; t+offsetAt(l, t) == wall && !slices.Contains(hits, t) {
			hits = append(hits, t)
		}
	}
	if len(hits) > 0 {
		slices.Sort(hits)
		kind := Normal
		if len(hits) > 1 {
			kind = Doubled
		}
		return wallTimes{kind: kind, earlier: hits[0], later: hits[len(hits)-1], next: hits[0]}
	}
	earlier, later := wall-after, wall-before
	low, high := earlier, later
	for high-low > 1 {
		middle := low + (high-low)/2
		if offsetAt(l, middle) == after {
			high = middle
		} else {
			low = middle
		}
	}
	return wallTimes{kind: Skipped, earlier: earlier, later: later, next: high}
}

func utc(unix int64) time.Time { return time.Unix(unix, 0).UTC() }

// localDay is the day number of the date a zone shows at a Unix second.
func localDay(l *time.Location, unix int64) int {
	wall := unix + offsetAt(l, unix)
	day := wall / daySeconds
	if wall%daySeconds < 0 {
		day--
	}
	return int(day)
}

func parseLocal(text string) (int64, error) {
	m := localPattern.FindStringSubmatch(text)
	if m == nil {
		return 0, refuse(CodeInvalidTime, "want YYYY-MM-DDTHH:MM[:SS], got %q", text)
	}
	day, err := parseDate(m[1])
	if err != nil {
		return 0, err
	}
	seconds, ok := timeOfDay(m[2], m[3], m[4])
	if !ok {
		return 0, refuse(CodeInvalidTime, "no such time %s", text)
	}
	return int64(day)*daySeconds + int64(seconds), nil
}

// LocalToMoment returns the moment a local date and time names in a zone.
func LocalToMoment(local, zone string, choice Choice) (Moment, error) {
	if choice == "" {
		choice = Refuse
	}
	if choice != Refuse && choice != Earlier && choice != Later {
		return Moment{}, refuse(CodeInvalidOption, "choice %q", choice)
	}
	name, l, err := loadZone(zone)
	if err != nil {
		return Moment{}, err
	}
	wall, err := parseLocal(local)
	if err != nil {
		return Moment{}, err
	}
	found := resolveWall(l, wall)
	if found.kind != Normal && choice == Refuse {
		code := CodeSkippedTime
		if found.kind == Doubled {
			code = CodeDoubledTime
		}
		return Moment{}, refuse(code, "%s in %s", local, name)
	}
	unix := found.earlier
	if choice == Later {
		unix = found.later
	}
	return Moment{Moment: utc(unix), Kind: found.kind}, nil
}

// MomentToLocal returns what a zone's clock and calendar read at a moment.
func MomentToLocal(moment time.Time, zone string) (Local, error) {
	_, l, err := loadZone(zone)
	if err != nil {
		return Local{}, err
	}
	if err := checkMoment(moment); err != nil {
		return Local{}, err
	}
	unix := moment.Unix()
	day := localDay(l, unix)
	if err := inRange(day); err != nil {
		return Local{}, err
	}
	offset := offsetAt(l, unix)
	text := utc(unix + offset).Format("2006-01-02T15:04:05")
	return Local{
		DateTime:      text,
		Date:          text[:10],
		Time:          text[11:],
		OffsetSeconds: int(offset),
		Weekday:       weekdays[weekdayIndex(day)],
	}, nil
}
