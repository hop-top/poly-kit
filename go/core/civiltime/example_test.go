package civiltime_test

import (
	"fmt"
	"time"

	"hop.top/kit/go/core/civiltime"
)

func ExampleNamed() {
	now := time.Date(2021, 3, 15, 12, 0, 0, 0, time.UTC)
	week, err := civiltime.Named("last-week", now, "America/Toronto", civiltime.Options{})
	if err != nil {
		panic(err)
	}
	fmt.Println(week.From, week.Start.Format(time.RFC3339), week.End.Format(time.RFC3339))
	// Output: 2021-03-08 2021-03-08T05:00:00Z 2021-03-15T04:00:00Z
}

func ExampleLocalToMoment() {
	got, err := civiltime.LocalToMoment("2021-03-14T02:30", "America/Toronto", civiltime.Later)
	if err != nil {
		panic(err)
	}
	fmt.Println(got.Moment.Format(time.RFC3339), got.Kind)
	// Output: 2021-03-14T07:30:00Z skipped
}

func ExampleNext() {
	after := time.Date(2021, 3, 13, 12, 0, 0, 0, time.UTC)
	next, err := civiltime.Next(civiltime.Schedule{At: "02:30"}, "America/Toronto", after, 1)
	if err != nil {
		panic(err)
	}
	fmt.Println(next[0].Date, next[0].Moment.Format(time.RFC3339), next[0].Kind)
	// Output: 2021-03-14 2021-03-14T07:00:00Z skipped
}
