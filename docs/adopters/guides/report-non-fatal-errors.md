# Report non-fatal errors

> Audience: Go adopters whose command can fail part-way, carry on, and still owe the operator
> (and the test suite) a trace. Package: `hop.top/kit/go/console/report`. Package README:
> [report](../../../go/console/report/README.md).

A fatal error is returned from `RunE` and kit renders it with an exit code. A non-fatal one is
reported and the handler continues; the exit code is untouched.

## 1. Report and continue

```go
func syncCmd(cmd *cobra.Command, _ []string) error {
    if err := warmCache(cmd.Context()); err != nil {
        report.Error(cmd.Context(), err) // degraded: carry on without the cache
    }
    return doSync(cmd.Context())
}
```

A nil error is ignored. Errors that already carry a kit code and transience (`output.TransientError`,
or any `AsCLIError()` implementer) keep them; others are reported unclassified.

## 2. Where it goes

By default one warn-level record on stderr through the kit logger, with the error text redacted
by `core/redact` first. `--quiet` suppresses it. To route elsewhere, implement
`report.Reporter` and install it:

```go
ctx = report.WithReporter(ctx, myReporter)
```

## 3. Assert in tests

```go
func TestSync_FallsBackWhenCacheDown(t *testing.T) {
    root := buildRoot().Cmd
    rec := harness.RecordReports(root)

    // drive root as usual (harness.PlanApplyReplay, root.Execute, ...)

    harness.AssertReportedCount(t, rec, 1)
    harness.AssertReportedWhere(t, rec, func(r report.Report) bool {
        return r.Transience == output.TransienceTransient
    })
}
```

`harness.AssertNothingReported(t, rec)` pins the happy path. `RecordReports` sets the context on the
root command, so handlers must read `cmd.Context()`.

## SDK coverage

Go only. The other SDKs have no equivalent; see
[capability parity](../reference/capability-parity.md).
