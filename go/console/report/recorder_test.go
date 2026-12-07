package report_test

import (
	"context"
	"errors"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"

	"hop.top/kit/go/console/report"
)

func TestRecorder_ReportsIsACopy(t *testing.T) {
	rec := report.NewRecorder()
	rec.Report(context.Background(), errors.New("a"))
	got := rec.Reports()
	got[0].Code = "mutated"
	assert.Empty(t, rec.Reports()[0].Code)
}

func TestRecorder_Reset(t *testing.T) {
	rec := report.NewRecorder()
	rec.Report(context.Background(), errors.New("a"))
	rec.Reset()
	assert.Equal(t, 0, rec.Len())
}

func TestRecorder_ConcurrentSafe(t *testing.T) {
	rec := report.NewRecorder()
	var wg sync.WaitGroup
	for i := 0; i < 50; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			rec.Report(context.Background(), errors.New("x"))
		}()
	}
	wg.Wait()
	assert.Equal(t, 50, rec.Len())
}

func TestRecorder_NilErrorIgnored(t *testing.T) {
	rec := report.NewRecorder()
	rec.Report(context.Background(), nil)
	assert.Equal(t, 0, rec.Len())
}
