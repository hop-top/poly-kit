# civiltime

## What it answers

What date is it in this place, when does its day, week or month start and end in UTC, and when does a local time next come around? Wrong place for timers or injecting "now": every function here takes it as a parameter.

## Use it when

- a report is bounded by someone's days → `Bounds`, `Days`, `Named`
- a person types a date or time → `Parse`, then `LocalToMoment`
- something runs at a local time → `Next`
- a screen says "3 hours ago" or "tomorrow" → `DistanceFrom`, then word it yourself

## Quick start

```go
now := time.Date(2021, 3, 15, 12, 0, 0, 0, time.UTC)
week, err := civiltime.Named("last-week", now, "America/Toronto", civiltime.Options{})
if err != nil {
	panic(err)
}
fmt.Println(week.From, week.Start.Format(time.RFC3339), week.End.Format(time.RFC3339))
// 2021-03-08 2021-03-08T05:00:00Z 2021-03-15T04:00:00Z
```

## Contract

Bound to the TypeScript port by [`contracts/time-v1`](../../../contracts/time-v1/README.md): rules and error codes are there. Refusals are `*Error`; match them with `errors.Is(err, civiltime.ErrSkippedTime)`.

Dates run from 1970-01-01 to 2999-12-31.

Standard library only. Zone rules come from `time.LoadLocation`; import `time/tzdata` where the host may have no zone database.

## Neighbours

- TypeScript kit: [`@hop-top/kit/time`](../../../sdk/ts/src/time/README.md)
- relative durations such as `-7d`: [`util`](../util/README.md)
