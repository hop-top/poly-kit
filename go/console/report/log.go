package report

import (
	"context"

	charmlog "charm.land/log/v2"
	"github.com/spf13/viper"

	kitlog "hop.top/kit/go/console/log"
	"hop.top/kit/go/core/redact"
)

// message is the log record's message.
const message = "non-fatal error"

// LogReporter writes one structured warn-level record per reported
// error through a kit logger. The error text passes through kit's
// content redaction before it reaches the logger, which applies none
// of its own. Code and transience appear only when the error carries
// them.
type LogReporter struct {
	logger   *charmlog.Logger
	redactor *redact.Redactor
}

// LogOption configures a [LogReporter].
type LogOption func(*LogReporter)

// WithRedactor overrides the redactor applied to the error text. The
// default is [redact.Default].
func WithRedactor(r *redact.Redactor) LogOption {
	return func(l *LogReporter) {
		if r != nil {
			l.redactor = r
		}
	}
}

// NewLogReporter returns a reporter writing to l. A nil l resolves a
// kit logger from the global viper at report time, so --quiet and
// --no-color apply.
func NewLogReporter(l *charmlog.Logger, opts ...LogOption) *LogReporter {
	r := &LogReporter{logger: l}
	for _, o := range opts {
		o(r)
	}
	return r
}

// Report implements [Reporter].
func (l *LogReporter) Report(_ context.Context, err error) {
	if err == nil {
		return
	}
	logger := l.logger
	if logger == nil {
		logger = kitlog.New(viper.GetViper())
	}
	rd := l.redactor
	if rd == nil {
		rd = redact.Default()
	}
	kv := []any{"error", rd.Apply(err.Error())}
	if code, tr := Classify(err); code != "" {
		kv = append(kv, "code", code, "transience", tr)
	}
	logger.Warn(message, kv...)
}

// defaultReporter is what [From] returns when nothing is installed.
type defaultReporter struct{}

func (defaultReporter) Report(ctx context.Context, err error) {
	NewLogReporter(nil).Report(ctx, err)
}
