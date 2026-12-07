package report

import (
	"context"
	"sync"
)

// Report is one recorded non-fatal error.
type Report struct {
	// Err is the reported error, unmodified.
	Err error
	// Code and Transience are the classification Err already carried;
	// empty when it carried none.
	Code       string
	Transience string
}

// Recorder is a [Reporter] that keeps what it receives, for tests. It
// is safe for concurrent use. The harness assertions in
// go/conformance/harness take one.
type Recorder struct {
	mu   sync.Mutex
	list []Report
}

// NewRecorder returns an empty recorder.
func NewRecorder() *Recorder { return &Recorder{} }

// Report implements [Reporter]. A nil err is ignored.
func (r *Recorder) Report(_ context.Context, err error) {
	if err == nil {
		return
	}
	code, tr := Classify(err)
	r.mu.Lock()
	r.list = append(r.list, Report{Err: err, Code: code, Transience: tr})
	r.mu.Unlock()
}

// Reports returns a copy of what was recorded, in order.
func (r *Recorder) Reports() []Report {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]Report(nil), r.list...)
}

// Len returns how many errors were recorded.
func (r *Recorder) Len() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.list)
}

// Reset discards everything recorded.
func (r *Recorder) Reset() {
	r.mu.Lock()
	r.list = nil
	r.mu.Unlock()
}
