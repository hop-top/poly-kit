package civiltime_test

import (
	"errors"
	"testing"
	"time"

	"hop.top/kit/go/core/civiltime"
)

func TestRefusalsMatchSentinels(t *testing.T) {
	_, err := civiltime.LocalToMoment("2021-03-14T02:30", "America/Toronto", "")
	if !errors.Is(err, civiltime.ErrSkippedTime) || errors.Is(err, civiltime.ErrDoubledTime) {
		t.Fatalf("got %v, want skipped_time only", err)
	}
}

// A distance longer than a time.Duration holds must not be cut short.
func TestDistanceAcrossCenturies(t *testing.T) {
	early := time.Date(1970, 1, 1, 0, 0, 0, 0, time.UTC)
	late := time.Date(2900, 1, 1, 0, 0, 0, 0, time.UTC)
	got, err := civiltime.DistanceFrom(late, early, "UTC", civiltime.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if got.Value != 339676 || got.Days != 339676 {
		t.Errorf("got %+v, want 339676 days", got)
	}
}

func TestEmptyWeekdaysRefused(t *testing.T) {
	_, err := civiltime.Next(civiltime.Schedule{At: "09:00", Weekdays: []civiltime.Weekday{}},
		"UTC", time.Date(2021, 1, 1, 0, 0, 0, 0, time.UTC), 1)
	if !errors.Is(err, civiltime.ErrInvalidOption) {
		t.Fatalf("got %v, want invalid_option", err)
	}
}
