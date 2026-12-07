package harness

import (
	"context"
	"testing"

	"github.com/spf13/cobra"

	"hop.top/kit/go/console/report"
)

// RecordReports installs a fresh [report.Recorder] on root's context
// and returns it. Handlers that call report.Error(cmd.Context(), err)
// under root then record instead of logging. Use it before driving the
// command, then assert with [AssertNothingReported],
// [AssertReportedWhere] or [AssertReportedCount].
func RecordReports(root *cobra.Command) *report.Recorder {
	rec := report.NewRecorder()
	base := root.Context()
	if base == nil {
		base = context.Background()
	}
	root.SetContext(report.WithReporter(base, rec))
	return rec
}

// AssertNothingReported fails t when rec holds any reported error.
func AssertNothingReported(t testing.TB, rec *report.Recorder) {
	t.Helper()
	if n := rec.Len(); n != 0 {
		t.Errorf("harness: want no reported errors, got %d: %v",
			n, rec.Reports()[0].Err)
	}
}

// AssertReportedWhere fails t unless some reported error satisfies pred.
func AssertReportedWhere(t testing.TB, rec *report.Recorder, pred func(report.Report) bool) {
	t.Helper()
	for _, r := range rec.Reports() {
		if pred(r) {
			return
		}
	}
	t.Errorf("harness: no reported error matched the predicate (%d reported)", rec.Len())
}

// AssertReportedCount fails t unless exactly n errors were reported.
func AssertReportedCount(t testing.TB, rec *report.Recorder, n int) {
	t.Helper()
	if got := rec.Len(); got != n {
		t.Errorf("harness: want %d reported errors, got %d", n, got)
	}
}
