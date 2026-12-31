# time-v1

## What it answers

What every language must compute about the dates and clocks of places: zone names, local time to UTC and back, days, weeks and periods, schedules, distance, and the exact forms a time is written in. Wrong place for dates written in words; that is the runtime's formatter or [`i18n-v1`](../i18n-v1/README.md).

## Use it when

- you port or change `kit/core/civiltime` or `@hop-top/kit/time`: run both runners
- you change behaviour: add a case to `generate.py`, regenerate, then make every port pass it

## Quick start

```sh
make test-parity-time
python3 contracts/time-v1/generate.py   # rewrite the vectors
```

## Contract

The vectors are the source of truth. They were made with zone database **2026f** (`tzdata` in `names.json`). `generate.py` computes them from Python's `zoneinfo` and shares no code with a port:

- **brute force** (`oracle.py`, UTC searched in 30 second steps): offsets, whether a reading is normal, skipped or doubled, the moments of a normal or doubled one, the moment a clock changes, whether a date exists
- **written rules**: the two readings of a skipped time, which date a day is named by, weeks, months, quarters and years, named periods, schedules, distance
- **written by hand**: which names and texts are accepted or refused and with which code, and the zone name mapping (`zone_names.py`, checked against every name of the database)

Clock changes in them are past ones: future rules can change. The vectors at the upper limit use dates no rule change touches.

| Rule | Behaviour |
|------|-----------|
| zone | an `Area/Location` place or `UTC`; other names the database has for a place (`US/Eastern`, `Australia/NSW`, `Asia/Calcutta`) become the current one; `GMT`, `UCT`, `Zulu`, `Universal`, `Greenwich` and their `Etc/` forms become `UTC`; numeric offsets, `Etc/GMT+5`, abbreviations and rule names (`EST`, `EST5EDT`, `CET`) are refused |
| zone spelling | any capitalisation of a name in `names.json`, folding A to Z only |
| local time | `skipped` and `doubled` readings are refused unless the caller picks `earlier` or `later`; for a skipped one these read it under the offset after and before the change |
| day | `[start, end)`, named by the date it starts on; a day start that does not exist is the change itself, one that comes twice the first |
| skipped date | a date a zone never had is an empty day: left out of day lists and of counts in "last N days" and "yesterday" |
| week | first day Monday unless said otherwise |
| options | left out or empty is the default |
| schedule | one occurrence per date, strictly after the given moment; a skipped time runs at the change, a doubled one the first time |
| distance | `second`, `minute`, `hour` or `day`, rounded toward zero; `days` counts the business days the zone has between the two, so it agrees with `yesterday`, `last-N-days` and day lists |
| parsing | `YYYY-MM-DD`, `YYYY-MM-DDTHH:MM[:SS]`, RFC 3339, period tokens; nothing else |
| range | dates 1970-01-01 to 2999-12-31 (zone databases disagree before), moments to the millisecond |

### Limits

- A period may end on `3000-01-01` (exclusive), and a day list may be asked up to it. A week that crosses either limit is `out_of_range`.
- Where a zone is given, a moment is accepted when the date it has there is in range: the calendar date for local readings and schedules, the business day for days, named periods and distance.
- Parsing has no zone: it accepts any moment within one day of the range, as far as a zone's date in range reaches.

Period tokens: `today`, `yesterday`, `tomorrow`, `this-`, `last-` and `next-` `week`, `month`, `quarter`, `year`, and `last-N-days-before-today` or `last-N-days-through-today` (N 1 to 3660).

Error codes: `invalid_zone`, `invalid_date`, `invalid_time`, `invalid_option`, `skipped_time`, `doubled_time`, `unrecognized`, `out_of_range`.

Zone rules come from each runtime's database, so two machines can differ for dates their databases disagree on.

## Runners

| Port | Runner |
|------|--------|
| Go | `go/core/civiltime/conformance_test.go` (`TestConformanceTime*`) |
| TypeScript | `sdk/ts/src/time/conformance.test.ts` |

Both are strict: an unknown field, a `version` other than `v1` and a vector file no runner reads all fail.

## See also

- [`go/core/civiltime`](../../go/core/civiltime/README.md)
- [`sdk/ts/src/time`](../../sdk/ts/src/time/README.md): part of the TypeScript kit; the Python, Rust and PHP kits do not have it yet
