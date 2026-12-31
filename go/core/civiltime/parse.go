package civiltime

import (
	"regexp"
	"time"
)

// ParsedKind says what a text was.
type ParsedKind string

const (
	ParsedDate   ParsedKind = "date"
	ParsedLocal  ParsedKind = "local-date-time"
	ParsedMoment ParsedKind = "moment"
	ParsedPeriod ParsedKind = "period"
)

// Parsed is a recognized text. Value is the date, YYYY-MM-DDTHH:MM:SS, the
// moment in UTC as RFC 3339 (to the millisecond), or the period token.
type Parsed struct {
	Kind  ParsedKind
	Value string
}

var rfc3339Pattern = regexp.MustCompile(
	`^(\d{4}-\d{2}-\d{2})[Tt](\d{2}):(\d{2}):(\d{2})(?:\.(\d+))?(?:[Zz]|([+-])(\d{2}):(\d{2}))$`)

// formatMoment writes a moment in UTC, with milliseconds only when it has
// any.
func formatMoment(t time.Time) string {
	t = t.UTC().Truncate(time.Millisecond)
	if t.Nanosecond() == 0 {
		return t.Format(time.RFC3339)
	}
	return t.Format("2006-01-02T15:04:05.000Z07:00")
}

// Parse says what a text is, or refuses it. Only exact forms are accepted:
// a date, a local date and time, an RFC 3339 moment, a period token.
func Parse(text string) (Parsed, error) {
	if datePattern.MatchString(text) {
		if _, err := parseDate(text); err != nil {
			return Parsed{}, err
		}
		return Parsed{ParsedDate, text}, nil
	}
	if m := localPattern.FindStringSubmatch(text); m != nil {
		if _, err := parseLocal(text); err != nil {
			return Parsed{}, err
		}
		if m[4] == "" {
			text += ":00"
		}
		return Parsed{ParsedLocal, text}, nil
	}
	if m := rfc3339Pattern.FindStringSubmatch(text); m != nil {
		return parseMoment(text, m)
	}
	if IsPeriodToken(text) {
		return Parsed{ParsedPeriod, text}, nil
	}
	return Parsed{}, refuse(CodeUnrecognized, "%q", text)
}

func parseMoment(text string, m []string) (Parsed, error) {
	day, err := readDate(m[1])
	if err != nil {
		return Parsed{}, err
	}
	clock, ok := timeOfDay(m[2], m[3], m[4])
	offset, okOffset := timeOfDay(m[7], m[8], "")
	if !ok || !okOffset {
		return Parsed{}, refuse(CodeInvalidTime, "no such time %s", text)
	}
	if m[6] == "-" {
		offset = -offset
	}
	millis := atoi((m[5] + "000")[:3])
	moment := time.Unix(int64(day)*daySeconds+int64(clock-offset), int64(millis)*int64(time.Millisecond))
	if err := checkMoment(moment); err != nil {
		return Parsed{}, err
	}
	return Parsed{ParsedMoment, formatMoment(moment)}, nil
}
