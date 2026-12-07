package harness_test

import (
	"context"
	"errors"
	"testing"

	"github.com/spf13/cobra"

	"hop.top/kit/go/conformance/harness"
	"hop.top/kit/go/console/output"
	"hop.top/kit/go/console/report"
)

// fakeTB captures Errorf so a failing assertion can be observed.
type fakeTB struct {
	testing.TB
	failed bool
	msg    string
}

func (f *fakeTB) Helper() {}
func (f *fakeTB) Errorf(format string, args ...any) {
	f.failed = true
	f.msg = format
}
func (f *fakeTB) Fatalf(format string, args ...any) { f.Errorf(format, args...) }

func TestAssertNothingReported(t *testing.T) {
	rec := report.NewRecorder()
	harness.AssertNothingReported(t, rec)

	rec.Report(context.Background(), errors.New("x"))
	ft := &fakeTB{TB: t}
	harness.AssertNothingReported(ft, rec)
	if !ft.failed {
		t.Fatal("want failure when something was reported")
	}
}

func TestAssertReportedWhere(t *testing.T) {
	rec := report.NewRecorder()
	rec.Report(context.Background(), output.TransientError("busy"))

	harness.AssertReportedWhere(t, rec, func(r report.Report) bool {
		return r.Transience == output.TransienceTransient
	})

	ft := &fakeTB{TB: t}
	harness.AssertReportedWhere(ft, rec, func(r report.Report) bool {
		return r.Code == output.CodeNotFound
	})
	if !ft.failed {
		t.Fatal("want failure when no report matches")
	}
}

func TestAssertReportedCount(t *testing.T) {
	rec := report.NewRecorder()
	rec.Report(context.Background(), errors.New("a"))
	rec.Report(context.Background(), errors.New("b"))
	harness.AssertReportedCount(t, rec, 2)

	ft := &fakeTB{TB: t}
	harness.AssertReportedCount(ft, rec, 1)
	if !ft.failed {
		t.Fatal("want failure on count mismatch")
	}
}

func TestRecordReports_DrivesHandlerThroughCobra(t *testing.T) {
	cmd := &cobra.Command{
		Use: "sync",
		RunE: func(c *cobra.Command, _ []string) error {
			report.Error(c.Context(), output.TransientError("mirror unreachable"))
			return nil
		},
	}
	rec := harness.RecordReports(cmd)

	cmd.SetArgs(nil)
	if err := cmd.Execute(); err != nil {
		t.Fatalf("execute: %v", err)
	}
	harness.AssertReportedCount(t, rec, 1)
	harness.AssertReportedWhere(t, rec, func(r report.Report) bool {
		return r.Code == output.CodeTransient
	})
}
