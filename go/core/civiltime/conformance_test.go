package civiltime

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"
	"time"
)

// Runs the shared corpus in contracts/time-v1. The vectors are the source
// of truth: a failure here means this implementation drifted from the
// contract, not that the vector should be edited to fit.

const confDir = "../../../contracts/time-v1"

// confFiles is every vector file this runner consumes; the corpus
// directory must match it exactly.
var confFiles = []string{
	"distance.json", "local.json", "names.json", "parse.json",
	"periods.json", "schedule.json", "zones.json",
}

type confHeader struct {
	Version     string `json:"version"`
	Description string `json:"description"`
}

type confSpan struct {
	From  string `json:"from"`
	To    string `json:"to"`
	Start string `json:"start"`
	End   string `json:"end"`
}

type confDay struct {
	Date  string `json:"date"`
	Start string `json:"start"`
	End   string `json:"end"`
}

type confOpts struct {
	WeekStart string `json:"week_start"`
	DayStart  string `json:"day_start"`
}

func (o confOpts) options() Options {
	return Options{WeekStart: Weekday(o.WeekStart), DayStart: o.DayStart}
}

func confLoad(t *testing.T, file string, into any) {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(filepath.FromSlash(confDir), file))
	if err != nil {
		t.Fatal(err)
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(into); err != nil {
		t.Fatalf("parse %s: %v", file, err)
	}
}

func confMoment(t *testing.T, text string) time.Time {
	t.Helper()
	m, err := time.Parse(time.RFC3339Nano, text)
	if err != nil {
		t.Fatalf("vector moment %q: %v", text, err)
	}
	return m
}

func confZ(m time.Time) string { return formatMoment(m) }

func confDayOf(d Day) confDay { return confDay{d.Date, confZ(d.Start), confZ(d.End)} }

func confSpanOf(p Period) confSpan {
	return confSpan{p.From, p.To, confZ(p.Start), confZ(p.End)}
}

// confCheck compares one row: the refusal code when the row names one,
// otherwise the answer.
func confCheck(t *testing.T, name, code string, got, want any, err error) {
	t.Helper()
	if code != "" {
		var e *Error
		if !errors.As(err, &e) || string(e.Code) != code {
			t.Errorf("%s: error %v, want %s", name, err, code)
		}
		return
	}
	if err != nil {
		t.Errorf("%s: %v", name, err)
		return
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("%s: got %+v, want %+v", name, got, want)
	}
}

func confSection(t *testing.T, header confHeader, sizes ...int) {
	t.Helper()
	if header.Version != "v1" {
		t.Fatalf("version = %q, want v1", header.Version)
	}
	if slices.Contains(sizes, 0) {
		t.Fatal("a section is empty")
	}
}

func TestConformanceTimeFiles(t *testing.T) {
	entries, err := os.ReadDir(filepath.FromSlash(confDir))
	if err != nil {
		t.Fatal(err)
	}
	var found []string
	for _, e := range entries {
		if filepath.Ext(e.Name()) == ".json" {
			found = append(found, e.Name())
		}
	}
	if !slices.Equal(found, confFiles) {
		t.Fatalf("vector files %v, want %v", found, confFiles)
	}
}

func TestConformanceTimeNames(t *testing.T) {
	var f struct {
		confHeader
		Tzdata  string            `json:"tzdata"`
		Names   []string          `json:"names"`
		Renames map[string]string `json:"renames"`
		UTC     []string          `json:"utc"`
	}
	confLoad(t, "names.json", &f)
	confSection(t, f.confHeader, len(f.Tzdata), len(f.Names), len(f.Renames), len(f.UTC))
	if got := zoneNames(); !slices.Equal(got, f.Names) {
		t.Errorf("embedded names differ from names.json: %d, want %d", len(got), len(f.Names))
	}
	if !reflect.DeepEqual(renamed, f.Renames) {
		t.Error("embedded renames differ from names.json")
	}
	if !slices.Equal(utcNames, f.UTC) {
		t.Error("embedded UTC names differ from names.json")
	}
	for _, name := range f.Names {
		if got, err := ResolveZone(name); err != nil || got != name {
			t.Errorf("%s: %q, %v", name, got, err)
		}
	}
}

func TestConformanceTimeZones(t *testing.T) {
	var f struct {
		confHeader
		Zone []struct {
			Name  string `json:"name"`
			Input string `json:"input"`
			Zone  string `json:"zone"`
			Error string `json:"error"`
		} `json:"zone"`
		Shared []struct {
			Name  string   `json:"name"`
			Zones []string `json:"zones"`
			Zone  *string  `json:"zone"`
			Error string   `json:"error"`
		} `json:"shared"`
	}
	confLoad(t, "zones.json", &f)
	confSection(t, f.confHeader, len(f.Zone), len(f.Shared))
	for _, c := range f.Zone {
		got, err := ResolveZone(c.Input)
		confCheck(t, c.Name, c.Error, got, c.Zone, err)
		if IsZone(c.Input) != (c.Error == "") {
			t.Errorf("%s: IsZone = %v", c.Name, IsZone(c.Input))
		}
	}
	for _, c := range f.Shared {
		got, ok, err := SharedZone(c.Zones...)
		want := ""
		if c.Zone != nil {
			want = *c.Zone
		}
		confCheck(t, c.Name, c.Error, got, want, err)
		if ok != (c.Zone != nil) {
			t.Errorf("%s: ok = %v", c.Name, ok)
		}
	}
}

func TestConformanceTimeLocal(t *testing.T) {
	type answer struct{ Moment, Kind string }
	type reading struct {
		DateTime, Date, Time string
		Offset               int
		Weekday              string
	}
	var f struct {
		confHeader
		ToMoment []struct {
			Name   string `json:"name"`
			Local  string `json:"local"`
			Zone   string `json:"zone"`
			Choice string `json:"choice"`
			Moment string `json:"moment"`
			Kind   string `json:"kind"`
			Error  string `json:"error"`
		} `json:"to_moment"`
		ToLocal []struct {
			Name          string `json:"name"`
			Moment        string `json:"moment"`
			Zone          string `json:"zone"`
			Local         string `json:"local"`
			OffsetSeconds int    `json:"offset_seconds"`
			Weekday       string `json:"weekday"`
			Error         string `json:"error"`
		} `json:"to_local"`
	}
	confLoad(t, "local.json", &f)
	confSection(t, f.confHeader, len(f.ToMoment), len(f.ToLocal))
	for _, c := range f.ToMoment {
		got, err := LocalToMoment(c.Local, c.Zone, Choice(c.Choice))
		var a answer
		if err == nil {
			a = answer{confZ(got.Moment), string(got.Kind)}
		}
		confCheck(t, c.Name, c.Error, a, answer{c.Moment, c.Kind}, err)
	}
	for _, c := range f.ToLocal {
		got, err := MomentToLocal(confMoment(t, c.Moment), c.Zone)
		if c.Error != "" {
			confCheck(t, c.Name, c.Error, nil, nil, err)
			continue
		}
		confCheck(t, c.Name, "",
			reading{got.DateTime, got.Date, got.Time, got.OffsetSeconds, string(got.Weekday)},
			reading{c.Local, c.Local[:10], c.Local[11:], c.OffsetSeconds, c.Weekday}, err)
	}
}

func TestConformanceTimePeriods(t *testing.T) {
	var f struct {
		confHeader
		Bounds []struct {
			Name  string `json:"name"`
			Unit  string `json:"unit"`
			Date  string `json:"date"`
			Zone  string `json:"zone"`
			Error string `json:"error"`
			confOpts
			confSpan
		} `json:"bounds"`
		DayOf []struct {
			Name     string `json:"name"`
			Moment   string `json:"moment"`
			Zone     string `json:"zone"`
			DayStart string `json:"day_start"`
			Error    string `json:"error"`
			confDay
		} `json:"day_of"`
		Days []struct {
			Name     string    `json:"name"`
			From     string    `json:"from"`
			To       string    `json:"to"`
			Zone     string    `json:"zone"`
			DayStart string    `json:"day_start"`
			Days     []confDay `json:"days"`
			Error    string    `json:"error"`
		} `json:"days"`
		Named []struct {
			Name  string `json:"name"`
			Token string `json:"token"`
			Now   string `json:"now"`
			Zone  string `json:"zone"`
			Error string `json:"error"`
			confOpts
			confSpan
		} `json:"named"`
	}
	confLoad(t, "periods.json", &f)
	confSection(t, f.confHeader, len(f.Bounds), len(f.DayOf), len(f.Days), len(f.Named))
	for _, c := range f.Bounds {
		got, err := Bounds(Unit(c.Unit), c.Date, c.Zone, c.options())
		confCheck(t, c.Name, c.Error, confSpanOf(got), c.confSpan, err)
	}
	for _, c := range f.DayOf {
		got, err := DayOf(confMoment(t, c.Moment), c.Zone, Options{DayStart: c.DayStart})
		confCheck(t, c.Name, c.Error, confDayOf(got), c.confDay, err)
	}
	for _, c := range f.Days {
		got, err := Days(c.From, c.To, c.Zone, Options{DayStart: c.DayStart})
		rows := []confDay{}
		for _, d := range got {
			rows = append(rows, confDayOf(d))
		}
		confCheck(t, c.Name, c.Error, rows, c.Days, err)
	}
	for _, c := range f.Named {
		got, err := Named(c.Token, confMoment(t, c.Now), c.Zone, c.options())
		confCheck(t, c.Name, c.Error, confSpanOf(got), c.confSpan, err)
	}
}

func TestConformanceTimeSchedule(t *testing.T) {
	type row struct {
		Date   string `json:"date"`
		Moment string `json:"moment"`
		Kind   string `json:"kind"`
	}
	var f struct {
		confHeader
		Next []struct {
			Name        string    `json:"name"`
			Zone        string    `json:"zone"`
			At          string    `json:"at"`
			Weekdays    []Weekday `json:"weekdays"`
			After       string    `json:"after"`
			Count       int       `json:"count"`
			Occurrences []row     `json:"occurrences"`
			Error       string    `json:"error"`
		} `json:"next"`
	}
	confLoad(t, "schedule.json", &f)
	confSection(t, f.confHeader, len(f.Next))
	for _, c := range f.Next {
		got, err := Next(Schedule{At: c.At, Weekdays: c.Weekdays}, c.Zone, confMoment(t, c.After), c.Count)
		var rows []row
		for _, o := range got {
			rows = append(rows, row{o.Date, confZ(o.Moment), string(o.Kind)})
		}
		confCheck(t, c.Name, c.Error, rows, c.Occurrences, err)
	}
}

func TestConformanceTimeDistance(t *testing.T) {
	var f struct {
		confHeader
		Distance []struct {
			Name     string `json:"name"`
			Moment   string `json:"moment"`
			Now      string `json:"now"`
			Zone     string `json:"zone"`
			DayStart string `json:"day_start"`
			Value    int64  `json:"value"`
			Unit     string `json:"unit"`
			Days     int    `json:"days"`
			Error    string `json:"error"`
		} `json:"distance"`
	}
	confLoad(t, "distance.json", &f)
	confSection(t, f.confHeader, len(f.Distance))
	for _, c := range f.Distance {
		got, err := DistanceFrom(confMoment(t, c.Moment), confMoment(t, c.Now), c.Zone,
			Options{DayStart: c.DayStart})
		confCheck(t, c.Name, c.Error, got, Distance{Value: c.Value, Unit: DistanceUnit(c.Unit), Days: c.Days}, err)
	}
}

func TestConformanceTimeParse(t *testing.T) {
	var f struct {
		confHeader
		Parse []struct {
			Name  string `json:"name"`
			Input string `json:"input"`
			Kind  string `json:"kind"`
			Value string `json:"value"`
			Error string `json:"error"`
		} `json:"parse"`
	}
	confLoad(t, "parse.json", &f)
	confSection(t, f.confHeader, len(f.Parse))
	for _, c := range f.Parse {
		got, err := Parse(c.Input)
		confCheck(t, c.Name, c.Error, got, Parsed{Kind: ParsedKind(c.Kind), Value: c.Value}, err)
	}
}
