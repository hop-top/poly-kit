package bus

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"
)

// gateSink blocks every Drain until release is closed, or, when ctxAware,
// until its Drain context is canceled.
type gateSink struct {
	spySink
	started  chan struct{} // receives one value per Drain entered
	release  chan struct{}
	ctxAware bool
	exited   chan struct{} // closed when a ctx-aware Drain returned
	once     sync.Once
}

func newGateSink(ctxAware bool) *gateSink {
	return &gateSink{
		started: make(chan struct{}, 1024), release: make(chan struct{}),
		ctxAware: ctxAware, exited: make(chan struct{}),
	}
}

func (g *gateSink) Drain(ctx context.Context, e Event) error {
	g.started <- struct{}{}
	if g.ctxAware {
		select {
		case <-ctx.Done():
			g.once.Do(func() { close(g.exited) })
			return ctx.Err()
		case <-g.release:
		}
	} else {
		<-g.release
	}
	return g.spySink.Drain(ctx, e)
}

func (g *gateSink) open() {
	select {
	case <-g.release:
	default:
		close(g.release)
	}
}

type errLog struct {
	mu   sync.Mutex
	errs []error
}

func (l *errLog) fn(err error) { l.mu.Lock(); l.errs = append(l.errs, err); l.mu.Unlock() }
func (l *errLog) all() []error {
	l.mu.Lock()
	defer l.mu.Unlock()
	return append([]error(nil), l.errs...)
}

func teeWithin(t *testing.T, d time.Duration, what string, f func()) {
	t.Helper()
	done := make(chan struct{})
	go func() { defer close(done); f() }()
	select {
	case <-done:
	case <-time.After(d):
		t.Fatalf("%s did not return within %v", what, d)
	}
}

func teeWait(t *testing.T, ch <-chan struct{}, what string) {
	t.Helper()
	select {
	case <-ch:
	case <-time.After(5 * time.Second):
		t.Fatalf("timed out waiting for %s", what)
	}
}

func TestTeeBus_HungSinkDoesNotBlockPublishOrOtherSinks(t *testing.T) {
	hung := newGateSink(false)
	t.Cleanup(hung.open)
	good := &spySink{}
	tb := NewTeeBusWith(New(), []Sink{hung, good}, nil, WithSinkCloseTimeout(50*time.Millisecond))

	for i := 0; i < 20; i++ {
		teeWithin(t, 2*time.Second, "Publish", func() {
			if err := tb.Publish(context.Background(), NewEvent("a.b", "t", i)); err != nil {
				t.Errorf("publish: %v", err)
			}
		})
	}
	// The good sink gets everything while the first is stuck.
	deadline := time.After(5 * time.Second)
	for len(good.Events()) < 20 {
		select {
		case <-deadline:
			t.Fatalf("good sink saw %d events, want 20", len(good.Events()))
		case <-time.After(time.Millisecond):
		}
	}
	hung.open()
	if err := tb.Close(context.Background()); err != nil {
		t.Fatalf("close: %v", err)
	}
}

func TestTeeBus_PublishAckedDoesNotWaitForSinks(t *testing.T) {
	hung := newGateSink(false)
	t.Cleanup(hung.open)
	tb := NewTeeBusWith(New(), []Sink{hung}, nil, WithSinkCloseTimeout(50*time.Millisecond))
	teeWithin(t, 2*time.Second, "PublishAcked", func() {
		if _, err := tb.PublishAcked(context.Background(), NewEvent("a.b", "t", nil)); err != nil {
			t.Errorf("PublishAcked: %v", err)
		}
	})
	hung.open()
	_ = tb.Close(context.Background())
}

func TestTeeBus_OverflowDropsAndReports(t *testing.T) {
	hung := newGateSink(false)
	t.Cleanup(hung.open)
	var log errLog
	tb := NewTeeBusWith(New(), []Sink{&spySink{}, hung}, log.fn, WithSinkQueue(2),
		WithSinkCloseTimeout(50*time.Millisecond))

	ctx := context.Background()
	if err := tb.Publish(ctx, NewEvent("a.b", "t", 0)); err != nil {
		t.Fatal(err)
	}
	teeWait(t, hung.started, "hung sink to take event 0") // in flight; queue empty
	for i := 1; i <= 4; i++ {                             // 2 queue, 2 overflow
		if err := tb.Publish(ctx, NewEvent("a.b", "t", i)); err != nil {
			t.Fatalf("publish %d: %v", i, err)
		}
	}
	var overflow []*SinkError
	for _, err := range log.all() {
		var se *SinkError
		if !errors.Is(err, ErrSinkOverflow) || !errors.As(err, &se) {
			t.Fatalf("unexpected error %v", err)
		}
		overflow = append(overflow, se)
	}
	if len(overflow) != 2 {
		t.Fatalf("got %d overflow reports, want 2", len(overflow))
	}
	for _, se := range overflow {
		if se.Index != 1 || se.Sink != Sink(hung) {
			t.Errorf("overflow names sink %d (%T), want index 1 hung sink", se.Index, se.Sink)
		}
	}
	hung.open()
	if err := tb.Close(context.Background()); err != nil {
		t.Fatalf("close: %v", err)
	}
	// Events 0,1,2 were delivered; 3,4 were dropped.
	got := hung.Events()
	if len(got) != 3 {
		t.Fatalf("hung sink delivered %d events, want 3", len(got))
	}
	for i, e := range got {
		if e.Payload != i {
			t.Errorf("event %d payload %v: order broken", i, e.Payload)
		}
	}
}

func TestTeeBus_PerSinkOrderPreserved(t *testing.T) {
	a, b := &spySink{}, &spySink{}
	tb := NewTeeBusWith(New(), []Sink{a, b}, nil, WithSinkQueue(1000))
	const n = 500
	for i := 0; i < n; i++ {
		if err := tb.Publish(context.Background(), NewEvent("a.b", "t", i)); err != nil {
			t.Fatal(err)
		}
	}
	flushTee(t, tb)
	for name, s := range map[string]*spySink{"a": a, "b": b} {
		ev := s.Events()
		if len(ev) != n {
			t.Fatalf("sink %s got %d events, want %d", name, len(ev), n)
		}
		for i, e := range ev {
			if e.Payload != i {
				t.Fatalf("sink %s: position %d holds %v", name, i, e.Payload)
			}
		}
	}
}

func TestTeeBus_CloseDrainsQueuedEvents(t *testing.T) {
	g := newGateSink(false)
	tb := NewTeeBus(New(), []Sink{g})
	for i := 0; i < 5; i++ {
		if err := tb.Publish(context.Background(), NewEvent("a.b", "t", i)); err != nil {
			t.Fatal(err)
		}
	}
	go func() { time.Sleep(20 * time.Millisecond); g.open() }()
	flushTee(t, tb)
	if got := len(g.Events()); got != 5 {
		t.Fatalf("delivered %d events, want 5", got)
	}
	if !g.closed {
		t.Error("sink not closed after drain")
	}
}

func TestTeeBus_CloseAbandonsHungSink(t *testing.T) {
	hung := newGateSink(true) // honors its Drain ctx
	good := &spySink{}
	var log errLog
	tb := NewTeeBusWith(New(), []Sink{hung, good}, log.fn, WithSinkCloseTimeout(50*time.Millisecond))
	if err := tb.Publish(context.Background(), NewEvent("a.b", "t", 1)); err != nil {
		t.Fatal(err)
	}
	teeWait(t, hung.started, "hung sink to start")

	var err error
	teeWithin(t, 2*time.Second, "Close", func() { err = tb.Close(context.Background()) })
	var se *SinkError
	if !errors.Is(err, ErrSinkAbandoned) || !errors.As(err, &se) || se.Index != 0 {
		t.Fatalf("Close = %v, want ErrSinkAbandoned for sink 0", err)
	}
	reported := false
	for _, e := range log.all() {
		reported = reported || errors.Is(e, ErrSinkAbandoned)
	}
	if !reported {
		t.Error("abandon not reported through onErr")
	}
	if len(good.Events()) != 1 || !good.closed {
		t.Errorf("healthy sink: %d events, closed=%v; want 1, true", len(good.Events()), good.closed)
	}
	// The abandoned worker is released by ctx cancellation: no leak.
	teeWait(t, hung.exited, "abandoned Drain to see its ctx canceled")
}

func TestTeeBus_CloseHonorsContextDeadline(t *testing.T) {
	hung := newGateSink(false)
	t.Cleanup(hung.open)
	tb := NewTeeBus(New(), []Sink{hung}) // default 5s timeout; ctx is tighter
	if err := tb.Publish(context.Background(), NewEvent("a.b", "t", 1)); err != nil {
		t.Fatal(err)
	}
	teeWait(t, hung.started, "hung sink to start")
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer cancel()
	var err error
	teeWithin(t, 2*time.Second, "Close", func() { err = tb.Close(ctx) })
	if !errors.Is(err, ErrSinkAbandoned) {
		t.Fatalf("Close = %v, want ErrSinkAbandoned", err)
	}
}

func TestTeeBus_DrainCtxCarriesPublisherValues(t *testing.T) {
	type key struct{}
	got := make(chan any, 1)
	tb := NewTeeBus(New(), []Sink{sinkFunc(func(ctx context.Context, _ Event) error {
		got <- ctx.Value(key{})
		return nil
	})})
	ctx, cancel := context.WithCancel(context.WithValue(context.Background(), key{}, "v"))
	if err := tb.Publish(ctx, NewEvent("a.b", "t", nil)); err != nil {
		t.Fatal(err)
	}
	cancel() // publisher gone; the sink must still deliver
	flushTee(t, tb)
	if v := <-got; v != "v" {
		t.Fatalf("ctx value = %v, want v", v)
	}
}

type sinkFunc func(context.Context, Event) error

func (f sinkFunc) Drain(ctx context.Context, e Event) error { return f(ctx, e) }
func (sinkFunc) Close() error                               { return nil }
