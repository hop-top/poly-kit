package report_test

import (
	"context"
	"fmt"

	"hop.top/kit/go/console/output"
	"hop.top/kit/go/console/report"
)

func ExampleError() {
	rec := report.NewRecorder()
	ctx := report.WithReporter(context.Background(), rec)

	report.Error(ctx, output.TransientError("mirror unreachable"))

	r := rec.Reports()[0]
	fmt.Println(r.Code, r.Transience)
	// Output: TRANSIENT transient
}
