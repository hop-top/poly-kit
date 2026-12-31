package civiltime

import (
	"regexp"
	"strings"
	"sync"
	"time"
)

// place matches the names of places. Everything else but UTC is refused.
var place = regexp.MustCompile(
	`^(Africa|America|Antarctica|Arctic|Asia|Atlantic|Australia|Europe|Indian|Pacific)(/[A-Z][A-Za-z0-9_+-]*)+$`)

var spellings = sync.OnceValue(func() map[string]string {
	m := map[string]string{}
	for _, name := range zoneNames() {
		m[fold(name)] = name
	}
	for old, now := range renamed {
		m[fold(old)] = now
	}
	for _, name := range utcNames {
		m[fold(name)] = "UTC"
	}
	return m
})

// olderSpelling is what a zone database from before a rename calls a place.
var olderSpelling = map[string]string{
	"America/Nuuk":     "America/Godthab",
	"Asia/Ho_Chi_Minh": "Asia/Saigon",
	"Asia/Kathmandu":   "Asia/Katmandu",
	"Asia/Kolkata":     "Asia/Calcutta",
	"Asia/Yangon":      "Asia/Rangoon",
	"Atlantic/Faroe":   "Atlantic/Faeroe",
	"Europe/Kyiv":      "Europe/Kiev",
	"Pacific/Kanton":   "Pacific/Enderbury",
}

var locations sync.Map // present-day name to *time.Location

// location loads a present-day name; an older zone database knows only its
// old one.
func location(name string) (*time.Location, bool) {
	if l, ok := locations.Load(name); ok {
		return l.(*time.Location), true
	}
	l, err := time.LoadLocation(name)
	if old, ok := olderSpelling[name]; ok && err != nil {
		l, err = time.LoadLocation(old)
	}
	if err != nil {
		return nil, false
	}
	locations.Store(name, l)
	return l, true
}

// fold lowers A to Z only, so that every language matches the same names.
func fold(text string) string {
	return strings.Map(func(r rune) rune {
		if r >= 'A' && r <= 'Z' {
			return r + 'a' - 'A'
		}
		return r
	}, text)
}

// ResolveZone returns the present-day name of a place zone, or UTC.
// Numeric offsets, abbreviations and Etc/GMT+5 style names are refused.
func ResolveZone(input string) (string, error) {
	name, ok := spellings()[fold(input)]
	if !ok && place.MatchString(input) {
		name, ok = input, true
	}
	if ok {
		_, ok = location(name)
	}
	if !ok {
		return "", refuse(CodeInvalidZone, "%q", input)
	}
	return name, nil
}

// IsZone reports whether ResolveZone accepts a name.
func IsZone(input string) bool {
	_, err := ResolveZone(input)
	return err == nil
}

// SharedZone returns the one zone every name stands for; ok is false when
// there is none. A refused name is an error.
func SharedZone(names ...string) (zone string, ok bool, err error) {
	same := len(names) > 0
	for i, input := range names {
		name, err := ResolveZone(input)
		if err != nil {
			return "", false, err
		}
		if i == 0 {
			zone = name
		}
		same = same && name == zone
	}
	if !same {
		return "", false, nil
	}
	return zone, true, nil
}

func loadZone(input string) (string, *time.Location, error) {
	name, err := ResolveZone(input)
	if err != nil {
		return "", nil, err
	}
	l, _ := location(name) // ResolveZone loaded it
	return name, l, nil
}

// offsetAt is what a zone's clock is ahead of UTC at a Unix second.
func offsetAt(l *time.Location, unix int64) int64 {
	_, offset := time.Unix(unix, 0).In(l).Zone()
	return int64(offset)
}
