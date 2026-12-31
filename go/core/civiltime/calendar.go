package civiltime

import (
	"regexp"
	"slices"
	"strconv"
	"time"
)

// Calendar dates without a zone are held as day numbers: days since
// 1970-01-01.

const (
	daySeconds = 86400
	// Before 1970 zone databases disagree, so the range starts there.
	firstDay = 0
	lastDay  = 376199 // 2999-12-31
)

// Weekday is a day of the week by its English name in lower case.
type Weekday string

const (
	Monday    Weekday = "monday"
	Tuesday   Weekday = "tuesday"
	Wednesday Weekday = "wednesday"
	Thursday  Weekday = "thursday"
	Friday    Weekday = "friday"
	Saturday  Weekday = "saturday"
	Sunday    Weekday = "sunday"
)

var weekdays = []Weekday{Monday, Tuesday, Wednesday, Thursday, Friday, Saturday, Sunday}

var (
	datePattern  = regexp.MustCompile(`^(\d{4})-(\d{2})-(\d{2})$`)
	clockPattern = regexp.MustCompile(`^(\d{2}):(\d{2})$`)
)

// weekdayIndex is 0 for Monday. 1970-01-01 was a Thursday.
func weekdayIndex(day int) int { return ((day+3)%7 + 7) % 7 }

func toWeekdayIndex(name Weekday) (int, error) {
	i := slices.Index(weekdays, name)
	if i < 0 {
		return 0, refuse(CodeInvalidOption, "weekday %q", name)
	}
	return i, nil
}

// dayNumber takes a month and day that may overflow; they carry.
func dayNumber(year, month, day int) int {
	return int(time.Date(year, time.Month(month), day, 0, 0, 0, 0, time.UTC).Unix() / daySeconds)
}

func civil(day int) (year int, month time.Month, dayOfMonth int) {
	return time.Unix(int64(day)*daySeconds, 0).UTC().Date()
}

func formatDate(day int) string {
	return time.Unix(int64(day)*daySeconds, 0).UTC().Format(time.DateOnly)
}

// inRange refuses a day outside 1970-01-01 to 2999-12-31.
func inRange(day int) error {
	if day < firstDay || day > lastDay {
		return refuse(CodeOutOfRange, "%s: want 1970-01-01 to 2999-12-31", formatDate(day))
	}
	return nil
}

// checkMoment accepts a moment within a day of the range: as far as any
// zone's date in range reaches. Callers that have a zone check its date too.
func checkMoment(t time.Time) error {
	if u := t.Unix(); u < (firstDay-1)*daySeconds || u >= (lastDay+2)*daySeconds {
		return refuse(CodeOutOfRange, "moment %s", t.UTC().Format(time.RFC3339))
	}
	return nil
}

// readDate returns the day number of a YYYY-MM-DD date that exists in the
// calendar.
func readDate(text string) (int, error) {
	m := datePattern.FindStringSubmatch(text)
	if m == nil {
		return 0, refuse(CodeInvalidDate, "want YYYY-MM-DD, got %q", text)
	}
	year, month, day := atoi(m[1]), atoi(m[2]), atoi(m[3])
	n := dayNumber(year, month, day)
	if y, mo, d := civil(n); y != year || int(mo) != month || d != day {
		return 0, refuse(CodeInvalidDate, "no such date %s", text)
	}
	return n, nil
}

// parseDate returns the day number of a YYYY-MM-DD date in range.
func parseDate(text string) (int, error) {
	n, err := readDate(text)
	if err != nil {
		return 0, err
	}
	return n, inRange(n)
}

// parseEndDate reads the exclusive end of a range of dates, which may also be
// 3000-01-01.
func parseEndDate(text string) (int, error) {
	n, err := readDate(text)
	if err != nil || n == lastDay+1 {
		return n, err
	}
	return n, inRange(n)
}

func atoi(digits string) int {
	n, _ := strconv.Atoi(digits) // callers pass matched digits
	return n
}

// timeOfDay is the seconds after midnight; second may be empty.
func timeOfDay(hour, minute, second string) (int, bool) {
	h, m, s := atoi(hour), atoi(minute), atoi(second)
	if h > 23 || m > 59 || s > 59 {
		return 0, false
	}
	return (h*60+m)*60 + s, true
}

// parseClock reads HH:MM.
func parseClock(text string) (int, bool) {
	m := clockPattern.FindStringSubmatch(text)
	if m == nil {
		return 0, false
	}
	return timeOfDay(m[1], m[2], "")
}
