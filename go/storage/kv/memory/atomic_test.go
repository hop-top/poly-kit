package memory_test

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"hop.top/kit/go/storage/kv"
	"hop.top/kit/go/storage/kv/memory"
)

var (
	_ kv.CompareAndSwapper = (*memory.Store)(nil)
	_ kv.Incrementer       = (*memory.Store)(nil)
)

func TestIncrementConcurrentLandsExactly(t *testing.T) {
	ctx := context.Background()
	s := memory.New()
	const workers, each = 16, 200
	var wg sync.WaitGroup
	for range workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for range each {
				if _, _, err := s.Increment(ctx, "n", 1, kv.NoCeiling, 0); err != nil {
					t.Error(err)
					return
				}
			}
		}()
	}
	wg.Wait()
	v, _, _ := s.Get(ctx, "n")
	if n, err := kv.DecodeInt(v); err != nil || n != workers*each {
		t.Fatalf("counter = %q (%v), want %d", v, err, workers*each)
	}
}

func TestIncrementBoundedConcurrentStopsAtCeiling(t *testing.T) {
	ctx := context.Background()
	s := memory.New()
	const workers, each, ceiling = 16, 50, 300
	var accepted atomic.Int64
	var wg sync.WaitGroup
	for range workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for range each {
				v, ok, err := s.Increment(ctx, "budget", 1, ceiling, 0)
				if err != nil {
					t.Error(err)
					return
				}
				if v > ceiling {
					t.Errorf("value %d passed ceiling %d", v, ceiling)
				}
				if ok {
					accepted.Add(1)
				}
			}
		}()
	}
	wg.Wait()
	if accepted.Load() != ceiling {
		t.Fatalf("%d increments accepted, want %d", accepted.Load(), ceiling)
	}
}

func TestCompareAndSwapOneWinner(t *testing.T) {
	ctx := context.Background()
	s := memory.New()
	if err := s.Put(ctx, "k", []byte("start")); err != nil {
		t.Fatal(err)
	}
	var wins atomic.Int32
	var wg sync.WaitGroup
	for range 32 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			ok, err := s.CompareAndSwap(ctx, "k", []byte("start"), true, []byte("won"), 0)
			if err != nil {
				t.Error(err)
			}
			if ok {
				wins.Add(1)
			}
		}()
	}
	wg.Wait()
	if wins.Load() != 1 {
		t.Fatalf("%d swaps won, want exactly 1", wins.Load())
	}
}

// TestIncrementKeepsLiveExpiry pins, on a fake clock, that only the
// increment creating an entry sets its expiry.
func TestIncrementKeepsLiveExpiry(t *testing.T) {
	ctx := context.Background()
	c := &clock{t: time.Unix(1_000, 0)}
	s := memory.New()
	s.SetClock(c.now)
	if _, _, err := s.Increment(ctx, "w", 1, kv.NoCeiling, time.Minute); err != nil {
		t.Fatal(err)
	}
	c.add(50 * time.Second)
	if v, _, err := s.Increment(ctx, "w", 1, kv.NoCeiling, time.Hour); err != nil || v != 2 {
		t.Fatalf("second increment = %d, %v; want 2", v, err)
	}
	c.add(11 * time.Second)
	if _, ok, _ := s.Get(ctx, "w"); ok {
		t.Fatal("counter outlived the expiry set when it was created")
	}
	if v, _, _ := s.Increment(ctx, "w", 1, kv.NoCeiling, 0); v != 1 {
		t.Fatalf("after expiry = %d, want 1", v)
	}
}

func TestAtomicOpsClosed(t *testing.T) {
	s := memory.New()
	_ = s.Close()
	ctx := context.Background()
	if _, err := s.CompareAndSwap(ctx, "k", nil, false, nil, 0); !errors.Is(err, memory.ErrClosed) {
		t.Fatalf("CompareAndSwap err = %v, want ErrClosed", err)
	}
	if _, _, err := s.Increment(ctx, "k", 1, kv.NoCeiling, 0); !errors.Is(err, memory.ErrClosed) {
		t.Fatalf("Increment err = %v, want ErrClosed", err)
	}
}
