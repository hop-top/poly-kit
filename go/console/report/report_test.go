package report_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	charmlog "charm.land/log/v2"
	"github.com/spf13/viper"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	kitlog "hop.top/kit/go/console/log"
	"hop.top/kit/go/console/output"
	"hop.top/kit/go/console/report"
)

func bufLogger() (*charmlog.Logger, *bytes.Buffer) {
	v := viper.New()
	v.Set("no-color", true)
	l := kitlog.New(v)
	var buf bytes.Buffer
	l.SetOutput(&buf)
	return l, &buf
}

func TestError_NilIsNoop(t *testing.T) {
	rec := report.NewRecorder()
	ctx := report.WithReporter(context.Background(), rec)
	report.Error(ctx, nil)
	assert.Equal(t, 0, rec.Len())
}

func TestError_RoutesToContextReporter(t *testing.T) {
	rec := report.NewRecorder()
	ctx := report.WithReporter(context.Background(), rec)
	boom := errors.New("cache unavailable")
	report.Error(ctx, boom)

	got := rec.Reports()
	require.Len(t, got, 1)
	assert.ErrorIs(t, got[0].Err, boom)
	assert.Empty(t, got[0].Code, "unclassified error carries no invented code")
	assert.Empty(t, got[0].Transience)
}

func TestError_KeepsExistingClassification(t *testing.T) {
	rec := report.NewRecorder()
	ctx := report.WithReporter(context.Background(), rec)

	report.Error(ctx, fmt.Errorf("wrap: %w", output.TransientError("upstream busy")))
	report.Error(ctx, output.NotFoundError("no such thing").
		WithTransience(output.TransienceUnknown))

	got := rec.Reports()
	require.Len(t, got, 2)
	assert.Equal(t, output.CodeTransient, got[0].Code)
	assert.Equal(t, output.TransienceTransient, got[0].Transience)
	assert.Equal(t, output.CodeNotFound, got[1].Code)
	assert.Equal(t, output.TransienceUnknown, got[1].Transience)
}

type typed struct{}

func (typed) Error() string { return "typed" }
func (typed) AsCLIError() *output.Error {
	return &output.Error{Code: output.CodeConflict, Message: "typed", ExitCode: 4}
}

func TestError_ClassifiesAsCLIErrorImplementers(t *testing.T) {
	rec := report.NewRecorder()
	report.Error(report.WithReporter(context.Background(), rec), typed{})
	got := rec.Reports()
	require.Len(t, got, 1)
	assert.Equal(t, output.CodeConflict, got[0].Code)
	assert.Equal(t, output.TransienceForCode(output.CodeConflict), got[0].Transience)
}

type panicky struct{}

func (panicky) Report(context.Context, error) { panic("reporter bug") }

func TestError_NeverPanics(t *testing.T) {
	ctx := report.WithReporter(context.Background(), panicky{})
	assert.NotPanics(t, func() { report.Error(ctx, errors.New("x")) })
}

func TestError_NoReporterUsesDefaultAndDoesNotPanic(t *testing.T) {
	assert.NotPanics(t, func() {
		report.Error(context.Background(), errors.New("degraded"))
		report.Error(nil, errors.New("nil ctx")) //nolint:staticcheck
	})
}

func TestLogReporter_WarnRecordWithClassification(t *testing.T) {
	l, buf := bufLogger()
	r := report.NewLogReporter(l)
	r.Report(context.Background(), output.TransientError("upstream busy"))

	out := buf.String()
	assert.Contains(t, out, "WARN")
	assert.Contains(t, out, "upstream busy")
	assert.Contains(t, out, "code=")
	assert.Contains(t, out, output.CodeTransient)
	assert.Contains(t, out, "transience=")
	assert.Contains(t, out, output.TransienceTransient)
	assert.Equal(t, 1, strings.Count(strings.TrimSpace(out), "\n")+1, "one record")
}

func TestLogReporter_UnclassifiedOmitsCodeFields(t *testing.T) {
	l, buf := bufLogger()
	report.NewLogReporter(l).Report(context.Background(), errors.New("plain"))
	out := buf.String()
	assert.Contains(t, out, "plain")
	assert.NotContains(t, out, "code=")
	assert.NotContains(t, out, "transience=")
}

func TestLogReporter_RedactsSecrets(t *testing.T) {
	// Built at runtime so no provider-format literal lands in the repo.
	secret := "gh" + "p_" + strings.Repeat("aB3dE5gH7j", 4)[:36]
	l, buf := bufLogger()
	report.NewLogReporter(l).Report(context.Background(),
		fmt.Errorf("push failed using token %s", secret))

	out := buf.String()
	assert.Contains(t, out, "push failed using token")
	assert.NotContains(t, out, secret, "secret must not reach the log")
	assert.Contains(t, out, "REDACTED")
}

func TestLogReporter_NilLoggerFallsBackToKitLogger(t *testing.T) {
	assert.NotPanics(t, func() {
		report.NewLogReporter(nil).Report(context.Background(), errors.New("x"))
	})
}

func TestFrom_ReturnsInstalledReporter(t *testing.T) {
	rec := report.NewRecorder()
	assert.Same(t, rec, report.From(report.WithReporter(context.Background(), rec)))
	assert.NotNil(t, report.From(context.Background()))
}

func TestWithReporter_NilKeepsDefault(t *testing.T) {
	ctx := report.WithReporter(context.Background(), nil)
	assert.NotNil(t, report.From(ctx))
}
