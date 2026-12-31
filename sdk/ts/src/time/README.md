# time

## What it answers

What date is it in this place, when does its day, week or month start and end in UTC, and when does a local time next come around? Wrong module for dates written in words: use `Intl.DateTimeFormat` and `Intl.RelativeTimeFormat`.

## Use it when

- a report is bounded by someone's days → `periodBounds`, `daysIn`, `namedPeriod`
- a person types a date or time → `parseTime`, then `localToMoment`
- something runs at a local time → `nextOccurrences`
- a screen says "3 hours ago" or "tomorrow" → `distanceFrom`

## Quick start

```ts
import { namedPeriod } from '@hop-top/kit/time';

const week = namedPeriod('last-week', new Date('2021-03-15T12:00:00Z'), 'America/Toronto');
console.log(week.from, week.start.toISOString(), week.end.toISOString());
// 2021-03-08 2021-03-08T05:00:00.000Z 2021-03-15T04:00:00.000Z
```

## Contract

- Runs in browsers and Node: importing this subpath loads no other module of the package, no dependency and no Node API. It ships CommonJS like the rest of the package, so a bundler takes the whole module, not single functions.
- Zone rules come from the runtime's `Intl`; none are shipped, so an old runtime has old rules and refuses a zone newer than its database (`invalid_zone`; Node 22.12 lacks `America/Coyhaique`).
- A browser may report its zone as `+00:00` or another offset, which is refused: a screen that reads the browser's zone needs a fallback such as `UTC`.
- Dates run from 1970-01-01 to 2999-12-31.
- Every function is pure: "now" is a parameter. Dates are `YYYY-MM-DD` strings; moments are `Date`.
- Refusals throw `TimeError`; branch on `code`.
- Rules and codes, shared with Go: [`contracts/time-v1`](../../../../contracts/time-v1/README.md).

## Neighbours

- Go: [`go/core/civiltime`](../../../../go/core/civiltime/README.md)
- the Python, Rust and PHP kits do not have it yet
