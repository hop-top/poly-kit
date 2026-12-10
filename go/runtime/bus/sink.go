package bus

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"
)

// Sink receives events for side-effect processing (logging, metrics, tracing).
// Sink errors never block publish or handler delivery, and neither does a
// slow or hung Drain: [TeeBus] hands each sink its own bounded queue and
// worker goroutine.
//
// A Drain receives a context that carries the values of the publisher's
// context but not its cancellation (the publish has returned by the time
// Drain runs). The context is canceled when [TeeBus.Close] abandons the
// sink. Drain calls on one sink never overlap and arrive in publish order;
// different sinks run concurrently.
type Sink interface {
	Drain(ctx context.Context, e Event) error
	Close() error
}

// DefaultSinkQueue is the per-sink queue depth of a [TeeBus] built without
// [WithSinkQueue].
const DefaultSinkQueue = 1024

// DefaultSinkCloseTimeout bounds how long [TeeBus.Close] waits for sink
// queues to drain when ctx carries no earlier deadline.
const DefaultSinkCloseTimeout = 5 * time.Second

// ErrSinkOverflow is reported (wrapped in a [*SinkError]) when a sink's
// queue is full and the event is dropped for that sink.
var ErrSinkOverflow = errors.New("bus: sink queue full, event dropped")

// ErrSinkAbandoned is reported (wrapped in a [*SinkError]) when
// [TeeBus.Close] gives up waiting for a sink to drain its queue.
var ErrSinkAbandoned = errors.New("bus: sink did not drain before close deadline, abandoned")

// SinkError identifies the sink an overflow or abandon error belongs to.
// Index is the position of the sink in the slice given to [NewTeeBus].
// errors.Is matches the wrapped sentinel.
type SinkError struct {
	Index int
	Sink  Sink
	Err   error
}

func (e *SinkError) Error() string {
	return fmt.Sprintf("bus: sink[%d] (%T): %v", e.Index, e.Sink, e.Err)
}
func (e *SinkError) Unwrap() error { return e.Err }

// TeeOption configures a [TeeBus] built with [NewTeeBusWith].
type TeeOption func(*TeeBus)

// WithSinkQueue sets the per-sink queue depth (default [DefaultSinkQueue]).
// Values below 1 are ignored.
func WithSinkQueue(n int) TeeOption {
	return func(t *TeeBus) {
		if n > 0 {
			t.queue = n
		}
	}
}

// WithSinkCloseTimeout sets how long [TeeBus.Close] waits for sink queues
// to drain (default [DefaultSinkCloseTimeout]). The context given to Close
// bounds it too; the earlier of the two wins. Values below 1 are ignored.
func WithSinkCloseTimeout(d time.Duration) TeeOption {
	return func(t *TeeBus) {
		if d > 0 {
			t.closeTimeout = d
		}
	}
}

// TeeBus wraps a Bus and fans published events to a set of Sinks.
// Subscribe/SubscribeAsync delegate to the wrapped bus.
//
// Each sink has a bounded queue and one worker goroutine, started on first
// publish. Publish enqueues and returns; it never waits for a sink. When a
// sink's queue is full the event is dropped for that sink and
// [ErrSinkOverflow] is reported. Sink errors are reported via ErrFunc,
// possibly from a worker goroutine, so the ErrFunc must be safe for
// concurrent use. Events reach each sink in publish order.
//
// Close drains the queues, bounded by a deadline, then abandons a sink
// that has not finished. A worker stuck in a Drain that ignores its
// context outlives Close; that goroutine is the only one that can leak.
type TeeBus struct {
	bus          Bus
	sinks        []Sink
	onErr        ErrFunc
	queue        int
	closeTimeout time.Duration

	once    sync.Once
	mu      sync.RWMutex // guards closed and sends vs. channel close
	closed  bool
	workers []*sinkWorker
}

type sinkWorker struct {
	idx    int
	sink   Sink
	ch     chan teeItem
	done   chan struct{}
	ctx    context.Context // canceled on abandon
	cancel context.CancelFunc
}

type teeItem struct {
	ctx context.Context
	e   Event
}

// valueCtx carries the values of vals and the lifetime of its embedded
// context.
type valueCtx struct {
	context.Context
	vals context.Context
}

func (c valueCtx) Value(k any) any {
	if v := c.vals.Value(k); v != nil {
		return v
	}
	return c.Context.Value(k)
}

// NewTeeBus returns a TeeBus wrapping bus, fanning to the given sinks.
// The optional onErr receives sink errors; nil errors are silently dropped.
func NewTeeBus(bus Bus, sinks []Sink, onErr ...ErrFunc) *TeeBus {
	var f ErrFunc
	if len(onErr) > 0 {
		f = onErr[0]
	}
	return NewTeeBusWith(bus, sinks, f)
}

// NewTeeBusWith is [NewTeeBus] with options.
func NewTeeBusWith(bus Bus, sinks []Sink, onErr ErrFunc, opts ...TeeOption) *TeeBus {
	t := &TeeBus{
		bus: bus, sinks: sinks, onErr: onErr,
		queue: DefaultSinkQueue, closeTimeout: DefaultSinkCloseTimeout,
	}
	for _, o := range opts {
		o(t)
	}
	return t
}

func (t *TeeBus) report(err error) {
	if err != nil && t.onErr != nil {
		t.onErr(err)
	}
}

func (t *TeeBus) start() {
	t.once.Do(func() {
		t.mu.Lock()
		defer t.mu.Unlock()
		t.workers = make([]*sinkWorker, len(t.sinks))
		for i, s := range t.sinks {
			ctx, cancel := context.WithCancel(context.Background())
			w := &sinkWorker{
				idx: i, sink: s, ch: make(chan teeItem, t.queue),
				done: make(chan struct{}), ctx: ctx, cancel: cancel,
			}
			t.workers[i] = w
			go t.run(w)
		}
	})
}

func (t *TeeBus) run(w *sinkWorker) {
	defer close(w.done)
	for it := range w.ch {
		t.report(w.sink.Drain(valueCtx{Context: w.ctx, vals: it.ctx}, it.e))
	}
}

// fan enqueues e for every sink without blocking.
func (t *TeeBus) fan(ctx context.Context, e Event) {
	if len(t.sinks) == 0 {
		return
	}
	t.start()
	t.mu.RLock()
	if t.closed {
		t.mu.RUnlock()
		return
	}
	var overflowed []*sinkWorker
	for _, w := range t.workers {
		select {
		case w.ch <- teeItem{ctx: ctx, e: e}:
		default:
			overflowed = append(overflowed, w)
		}
	}
	t.mu.RUnlock()
	for _, w := range overflowed {
		t.report(&SinkError{Index: w.idx, Sink: w.sink, Err: ErrSinkOverflow})
	}
}

// Publish delivers the event to the wrapped bus first, then queues the
// event for every sink and returns without waiting for them. Sink errors
// are reported via ErrFunc and do not affect the publish result.
func (t *TeeBus) Publish(ctx context.Context, e Event) error {
	if err := t.bus.Publish(ctx, e); err != nil {
		return err
	}
	t.fan(ctx, e)
	return nil
}

// Subscribe delegates to the wrapped bus.
func (t *TeeBus) Subscribe(pattern string, h Handler) Unsubscribe {
	return t.bus.Subscribe(pattern, h)
}

// SubscribeAsync delegates to the wrapped bus.
func (t *TeeBus) SubscribeAsync(pattern string, h AsyncHandler) Unsubscribe {
	return t.bus.SubscribeAsync(pattern, h)
}

// Close closes the wrapped bus, stops accepting sink events, waits for the
// sink queues to drain until ctx is done or the close timeout elapses
// (see [WithSinkCloseTimeout]), then closes the sinks. A sink that has not
// drained by then is abandoned: its Drain context is canceled, it is not
// closed, and [ErrSinkAbandoned] is reported and returned. Other errors:
// the first one encountered is returned; remaining sinks are still closed.
func (t *TeeBus) Close(ctx context.Context) error {
	busErr := t.bus.Close(ctx)
	t.start()
	t.mu.Lock()
	already := t.closed
	t.closed = true
	if !already {
		for _, w := range t.workers {
			close(w.ch)
		}
	}
	t.mu.Unlock()
	if already {
		return busErr
	}

	timer := time.NewTimer(t.closeTimeout)
	defer timer.Stop()
	var firstErr error
	expired := false
	for _, w := range t.workers {
		if !expired {
			select {
			case <-w.done:
			case <-ctx.Done():
				expired = true
			case <-timer.C:
				expired = true
			}
		}
		if !expired {
			if err := w.sink.Close(); err != nil && firstErr == nil {
				firstErr = err
			}
			continue
		}
		select {
		case <-w.done: // finished while others were being waited on
			if err := w.sink.Close(); err != nil && firstErr == nil {
				firstErr = err
			}
		default:
			w.cancel()
			err := &SinkError{Index: w.idx, Sink: w.sink, Err: ErrSinkAbandoned}
			t.report(err)
			if firstErr == nil {
				firstErr = err
			}
		}
	}
	if busErr != nil {
		return busErr
	}
	return firstErr
}
