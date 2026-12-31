// Package civiltime computes with the dates and clocks of places: zone
// names, a local time to a UTC moment and back, days, weeks and periods as
// [start, end) bounds, the next occurrence of a local time, the distance
// between two moments and the few exact forms a time is written in.
//
// Every function is pure: "now" is always a parameter. Dates are
// "YYYY-MM-DD" strings and moments are time.Time, returned in UTC. The
// rules of each zone come from time.LoadLocation; a binary that may run
// where no zone database is installed should import time/tzdata.
//
// Behavior is bound across languages by contracts/time-v1.
package civiltime
