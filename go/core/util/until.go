package util

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/tj/go-naturaldate"
)

// weekdays maps lowercase weekday names to time.Weekday values.
var weekdays = map[string]time.Weekday{
	"sunday":    time.Sunday,
	"monday":    time.Monday,
	"tuesday":   time.Tuesday,
	"wednesday": time.Wednesday,
	"thursday":  time.Thursday,
	"friday":    time.Friday,
	"saturday":  time.Saturday,
}

// ParseUntil parses a forward-looking date string relative to
// time.Now(). See ParseUntilAt for supported formats.
func ParseUntil(s string) (time.Time, error) {
	return ParseUntilAt(s, time.Now())
}

// ParseUntilAt parses a forward-looking date string relative to the
// given reference time. Day, week and "tomorrow" offsets are calendar
// offsets (same wall clock, reference zone), so across a DST change they
// span 23h or 25h. Supported formats:
//
//   - "tomorrow"
//   - "in N day(s)/week(s)/month(s)/year(s)/hour(s)/minute(s)/second(s)"
//   - "in Nd", "in N d" (compact units, as below: "m" minutes, "M" months)
//   - Short relative: "+Nd", "+Nh", "+Nm", "+Nw", "+NM", "+Ny"
//   - Weekday names: "monday", "friday" (next occurrence)
//   - Natural language: "next monday", "next week"
//   - Month names: "May 1", "May 1 2026", "1 May 2026"
//   - ISO 8601 & variants: "2006-01-02", "2006-01-02T15:04:05Z",
//     "2006-01-02 15:04:05", "2006-01-02 15:04", "2006-01-02T15:04"
func ParseUntilAt(s string, now time.Time) (time.Time, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return time.Time{}, fmt.Errorf("timeutil: empty input")
	}

	if s == "tomorrow" {
		return now.AddDate(0, 0, 1), nil
	}

	// "in N <unit>"
	if strings.HasPrefix(s, "in ") {
		return parseForward(s, now)
	}

	// "+3d", "+24h", etc.
	if strings.HasPrefix(s, "+") {
		if t, err := parseShortForward(s, now); err == nil {
			return t, nil
		}
	}

	// weekday name
	if t, err := parseNextWeekday(s, now); err == nil {
		return t, nil
	}

	// natural language (next monday, next week, etc.) + ISO 8601
	return parseNaturalForward(s, now)
}

// parseNaturalForward tries tj/go-naturaldate for relative expressions like
// "next monday", "next week", etc. Falls back to parseISO for absolute dates.
func parseNaturalForward(s string, now time.Time) (time.Time, error) {
	// Only try naturaldate if it looks like a date phrase (contains spaces and date-like chars)
	if strings.Contains(s, " ") && looksLikeDate(s) {
		if t, err := naturaldate.Parse(s, now); err == nil {
			// naturaldate returns 'now' unchanged when it can't parse
			// so only accept if the result is meaningfully different
			if !t.Equal(now) {
				return t, nil
			}
		}
	}
	// Fallback to ISO/absolute date parsing
	return parseISO(s)
}

func parseForward(s string, now time.Time) (time.Time, error) {
	s = strings.TrimPrefix(s, "in ")
	var countStr, unitStr string
	if i := strings.IndexByte(s, ' '); i >= 0 {
		// "in 3 days", "in 3 d"
		countStr, unitStr = s[:i], s[i+1:]
	} else if k := compactSplit(s); k > 0 {
		// "in 3d": compact count+suffix, same letters as "+3d"
		countStr, unitStr = s[:k], s[k:]
	} else {
		return time.Time{},
			fmt.Errorf("timeutil: invalid forward format %q", "in "+s)
	}
	n, err := strconv.Atoi(countStr)
	if err != nil || n <= 0 {
		return time.Time{},
			fmt.Errorf("timeutil: invalid count %q", countStr)
	}
	// single-letter unit: compact suffix ("m" minutes, "M" months)
	if len(unitStr) == 1 {
		t, err := addShortUnit(now, n, unitStr[0])
		if errors.Is(err, errUnknownSuffix) {
			return time.Time{},
				fmt.Errorf("timeutil: unknown unit %q", unitStr)
		}
		return t, err
	}
	unit := strings.TrimSuffix(unitStr, "s")
	switch unit {
	case "second":
		return addDuration(now, 1, n, time.Second)
	case "minute":
		return addDuration(now, 1, n, time.Minute)
	case "hour":
		return addDuration(now, 1, n, time.Hour)
	case "day":
		return now.AddDate(0, 0, n), nil
	case "week":
		return now.AddDate(0, 0, n*7), nil
	case "month":
		return addMonthsClamped(now, n), nil
	case "year":
		return addYearsClamped(now, n), nil
	default:
		return time.Time{},
			fmt.Errorf("timeutil: unknown unit %q", unitStr)
	}
}

// compactSplit returns the index splitting "3d" into count "3" and unit "d":
// an optional sign, one or more ASCII digits, then exactly one character.
// It returns 0 when s has any other shape.
func compactSplit(s string) int {
	i := 0
	if i < len(s) && (s[i] == '+' || s[i] == '-') {
		i++
	}
	start := i
	for i < len(s) && s[i] >= '0' && s[i] <= '9' {
		i++
	}
	if i == start || utf8.RuneCountInString(s[i:]) != 1 {
		return 0
	}
	return i
}

var errUnknownSuffix = errors.New("unknown suffix")

// addShortUnit adds n of the compact unit suffix (s m h d w M y) to now.
// An unrecognized suffix is errUnknownSuffix.
func addShortUnit(now time.Time, n int, suffix byte) (time.Time, error) {
	switch suffix {
	case 's':
		return addDuration(now, 1, n, time.Second)
	case 'm':
		return addDuration(now, 1, n, time.Minute)
	case 'h':
		return addDuration(now, 1, n, time.Hour)
	case 'd':
		return now.AddDate(0, 0, n), nil
	case 'w':
		return now.AddDate(0, 0, n*7), nil
	case 'M':
		return addMonthsClamped(now, n), nil
	case 'y':
		return addYearsClamped(now, n), nil
	}
	return time.Time{}, errUnknownSuffix
}

// parseShortForward parses "+Nd", "+Nh", etc.
func parseShortForward(s string, now time.Time) (time.Time, error) {
	s = strings.TrimPrefix(s, "+")
	if len(s) < 2 {
		return time.Time{}, fmt.Errorf("too short")
	}
	n, err := strconv.Atoi(s[:len(s)-1])
	if err != nil || n <= 0 {
		return time.Time{}, fmt.Errorf("invalid")
	}
	return addShortUnit(now, n, s[len(s)-1])
}

// parseNextWeekday returns the next occurrence of the named weekday.
func parseNextWeekday(s string, now time.Time) (time.Time, error) {
	target, ok := weekdays[strings.ToLower(s)]
	if !ok {
		return time.Time{},
			fmt.Errorf("timeutil: not a weekday %q", s)
	}
	current := now.Weekday()
	days := int(target - current)
	if days <= 0 {
		days += 7
	}
	return now.AddDate(0, 0, days), nil
}
