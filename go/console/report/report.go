package report

import (
	"context"
	"errors"

	"hop.top/kit/go/console/output/envelope"
)

// Reporter receives a non-fatal error. Implementations must be safe
// for concurrent use and must not retain the context past the call.
type Reporter interface {
	Report(ctx context.Context, err error)
}

type reporterKey struct{}

// WithReporter returns a context whose [Error] calls go to r. A nil r
// returns ctx unchanged, so the default reporter stays in effect.
func WithReporter(ctx context.Context, r Reporter) context.Context {
	if r == nil {
		return ctx
	}
	if ctx == nil {
		ctx = context.Background()
	}
	return context.WithValue(ctx, reporterKey{}, r)
}

// From returns the reporter installed on ctx, or the default log
// reporter when none is. It never returns nil.
func From(ctx context.Context) Reporter {
	if ctx != nil {
		if r, ok := ctx.Value(reporterKey{}).(Reporter); ok && r != nil {
			return r
		}
	}
	return defaultReporter{}
}

// Error reports err as non-fatal and returns. A nil err is a no-op. It
// recovers from a panicking reporter and has no effect on the command's
// exit code: the handler decides that by what it returns.
func Error(ctx context.Context, err error) {
	if err == nil {
		return
	}
	defer func() { _ = recover() }()
	From(ctx).Report(ctx, err)
}

// asCLIError mirrors the conversion interface console/cli uses to
// render handler failures, so a typed error is classified the same way
// whether it is returned or reported.
type asCLIError interface {
	AsCLIError() *envelope.Error
}

// Classify returns the code and transience err already carries: an
// *envelope.Error in the chain, or one produced by an AsCLIError
// implementer. An unset transience defaults from the code, as the
// error renderer does. An error with no classification yields empty
// strings; kit invents no second taxonomy here.
func Classify(err error) (code, transience string) {
	var env *envelope.Error
	if errors.As(err, &env) && env != nil {
		return fromEnvelope(env)
	}
	var ce asCLIError
	if errors.As(err, &ce) {
		if env = ce.AsCLIError(); env != nil {
			return fromEnvelope(env)
		}
	}
	return "", ""
}

func fromEnvelope(e *envelope.Error) (string, string) {
	t := e.Transience
	if t == "" {
		t = envelope.TransienceForCode(e.Code)
	}
	return e.Code, t
}
