# report

## What it answers

How a command handler says "this failed, I carried on": a degraded path
that should leave a trace and a test seam, but must not change the exit
code. Fatal failures are returned from `RunE` and rendered by
`hop.top/kit/go/console/cli`; telemetry is `go/runtime/telemetry`.

## Use it when

- a handler recovers from an error and continues → `report.Error(cmd.Context(), err)`
- a test must prove a degraded path was (or was not) taken → `harness.RecordReports(root)` then `harness.AssertNothingReported` / `AssertReportedWhere` / `AssertReportedCount`
- your tool routes non-fatal errors elsewhere → implement `report.Reporter`, install with `report.WithReporter(ctx, r)`
- a unit test needs the recorded errors directly → `report.NewRecorder()`

## Quick start

```go
rec := report.NewRecorder()
ctx := report.WithReporter(context.Background(), rec)

report.Error(ctx, output.TransientError("mirror unreachable"))

r := rec.Reports()[0]
fmt.Println(r.Code, r.Transience)
// Output: TRANSIENT transient
```

## Contract

- `Error` with a nil error is a no-op. It never panics (a panicking reporter is recovered) and returns nothing: the exit code is whatever the handler returns.
- The reporter is read from the context; with none installed `From` returns the default log reporter. `cli.New` does not install one, so handlers get the default unless a test or the tool sets one.
- Default reporter: one warn-level record through the kit logger (`"non-fatal error"`, attrs `error`, and `code` + `transience` when classified). `--quiet` raises the logger above warn, so the record is suppressed.
- The kit logger applies no redaction of its own. The default reporter runs the error text through `core/redact` (`redact.Default()`, or `WithRedactor`) before logging.
- Classification is read, never assigned: an `*output.Error` in the chain, or one from an `AsCLIError()` implementer, supplies code and transience (unset transience defaults from the code, as the error renderer does). Any other error carries none and the record omits both attrs.
- `Recorder` is safe for concurrent use and keeps the original `error` for `errors.Is` / `errors.As`.

## Neighbours

- `go/console/progress`: same context-reporter shape, for phase events.
- `go/console/output`: error envelope and transience classes read here.
- `go/console/log`, `go/core/redact`: the logger and redaction the default reporter uses.
- `go/conformance/harness`: `RecordReports` and the three assertions.

## See also

- [report-non-fatal-errors.md](../../../docs/adopters/guides/report-non-fatal-errors.md)
