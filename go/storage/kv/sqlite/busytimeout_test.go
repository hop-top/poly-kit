package sqlite

import (
	"bytes"
	"context"
	"database/sql"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"hop.top/kit/go/storage/kv"
	"hop.top/kit/go/storage/sqldb"
)

// openConfig opens a sqlite kv store through kv.Open.
func openConfig(t *testing.T, path string, busyTimeout int) *Store {
	t.Helper()
	s, err := kv.Open(kv.Config{Backend: "sqlite", Path: path, BusyTimeout: busyTimeout})
	if err != nil {
		t.Fatalf("kv.Open: %v", err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s.(*Store)
}

// pooledBusyTimeouts reads busy_timeout from n connections held at once,
// so each comes from a different pool slot.
func pooledBusyTimeouts(t *testing.T, db *sql.DB, n int) []int {
	t.Helper()
	ctx := context.Background()
	got := make([]int, n)
	for i := range got {
		c, err := db.Conn(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer c.Close()
		if err := c.QueryRowContext(ctx, "PRAGMA busy_timeout").Scan(&got[i]); err != nil {
			t.Fatal(err)
		}
	}
	return got
}

// holdWriteLock takes the write lock on path and releases it after hold
// (or at cleanup when hold is zero). The returned channel closes once
// released.
func holdWriteLock(t *testing.T, path string, hold time.Duration) <-chan struct{} {
	t.Helper()
	ctx := context.Background()
	raw, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	conn, err := raw.Conn(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := conn.ExecContext(ctx, "BEGIN EXCLUSIVE"); err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	release := func() {
		_, _ = conn.ExecContext(ctx, "COMMIT")
		_ = conn.Close()
		_ = raw.Close()
		close(done)
	}
	if hold == 0 {
		t.Cleanup(release)
	} else {
		go func() {
			time.Sleep(hold)
			release()
		}()
	}
	return done
}

func TestConfigBusyTimeoutDefault(t *testing.T) {
	s := openConfig(t, filepath.Join(t.TempDir(), "kv.db"), 0)
	for i, ms := range pooledBusyTimeouts(t, s.db, 3) {
		if ms != sqldb.DefaultBusyTimeout {
			t.Errorf("pooled connection %d: busy_timeout = %d, want %d", i, ms, sqldb.DefaultBusyTimeout)
		}
	}
}

// TestConfigBusyTimeoutBoundsBlockedWrite: a write blocked by another
// connection's lock fails within about Config.BusyTimeout, not after the
// 5000ms default.
func TestConfigBusyTimeoutBoundsBlockedWrite(t *testing.T) {
	path := filepath.Join(t.TempDir(), "kv.db")
	s := openConfig(t, path, 50)
	for i, ms := range pooledBusyTimeouts(t, s.db, 3) {
		if ms != 50 {
			t.Errorf("pooled connection %d: busy_timeout = %d, want 50", i, ms)
		}
	}
	holdWriteLock(t, path, 0)
	start := time.Now()
	if err := s.Put(context.Background(), "k", []byte("v")); err == nil {
		t.Fatal("Put succeeded while another connection held the write lock")
	}
	if elapsed := time.Since(start); elapsed > 2*time.Second {
		t.Errorf("blocked Put failed after %v, want about the 50ms BusyTimeout", elapsed)
	}
}

// TestConfigShortBusyTimeoutSetupOutwaitsLock: another connection holds
// the write lock on a new file for 300ms; the open, schema included, waits
// for it with a 1ms BusyTimeout.
func TestConfigShortBusyTimeoutSetupOutwaitsLock(t *testing.T) {
	path := filepath.Join(t.TempDir(), "kv.db")
	done := holdWriteLock(t, path, 300*time.Millisecond)
	s, err := kv.Open(kv.Config{Backend: "sqlite", Path: path, BusyTimeout: 1})
	<-done
	if err != nil {
		t.Fatalf("kv.Open under a held lock with BusyTimeout 1: %v", err)
	}
	defer s.Close()
	ctx := context.Background()
	if err := s.Put(ctx, "k", []byte("v")); err != nil {
		t.Fatal(err)
	}
}

const (
	openHelperEnv    = "KV_SQLITE_OPEN_HELPER"
	openBarrierEnv   = "KV_SQLITE_OPEN_BARRIER"
	openIdentityEnv  = "KV_SQLITE_OPEN_ID"
	openProcs        = 16
	openRounds       = 3
	openBarrierLimit = 60 * time.Second
)

// TestOpenHelperProcess is the child half of
// TestProcessesOpeningNewFileWithShortBusyTimeout; a no-op in a normal run.
func TestOpenHelperProcess(t *testing.T) {
	path := os.Getenv(openHelperEnv)
	if path == "" {
		t.Skip("helper process only")
	}
	barrier := os.Getenv(openBarrierEnv)
	_ = os.WriteFile(filepath.Join(barrier, "ready-"+os.Getenv(openIdentityEnv)), nil, 0o600)
	deadline := time.Now().Add(openBarrierLimit)
	for {
		if _, err := os.Stat(filepath.Join(barrier, "go")); err == nil {
			break
		}
		if time.Now().After(deadline) {
			fmt.Fprintln(os.Stderr, "barrier: timed out")
			os.Exit(4)
		}
		time.Sleep(500 * time.Microsecond)
	}
	s, err := kv.Open(kv.Config{Backend: "sqlite", Path: path, BusyTimeout: 1})
	if err != nil {
		fmt.Fprintf(os.Stderr, "open: %v\n", err)
		os.Exit(3)
	}
	_ = s.Close()
}

// TestProcessesOpeningNewFileWithShortBusyTimeout: processes opening one
// new file at once through kv.Open with a 1ms BusyTimeout all succeed:
// the WAL switch and the schema wait out each other's locks. They wait at
// a file barrier so they all start together.
func TestProcessesOpeningNewFileWithShortBusyTimeout(t *testing.T) {
	for round := range openRounds {
		dir := t.TempDir()
		barrier := filepath.Join(dir, "barrier")
		if err := os.Mkdir(barrier, 0o750); err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(dir, "kv.db")
		cmds := make([]*exec.Cmd, openProcs)
		outs := make([]*bytes.Buffer, openProcs)
		for i := range cmds {
			cmd := exec.CommandContext(context.Background(), os.Args[0], "-test.run=^TestOpenHelperProcess$")
			cmd.Env = append(os.Environ(),
				openHelperEnv+"="+path,
				openBarrierEnv+"="+barrier,
				fmt.Sprintf("%s=%d", openIdentityEnv, i))
			outs[i] = new(bytes.Buffer)
			cmd.Stdout, cmd.Stderr = outs[i], outs[i]
			if err := cmd.Start(); err != nil {
				t.Fatal(err)
			}
			cmds[i] = cmd
		}
		deadline := time.Now().Add(openBarrierLimit)
		for {
			ready, _ := filepath.Glob(filepath.Join(barrier, "ready-*"))
			if len(ready) == openProcs {
				break
			}
			if time.Now().After(deadline) {
				t.Fatalf("round %d: %d of %d openers reached the barrier", round, len(ready), openProcs)
			}
			time.Sleep(5 * time.Millisecond)
		}
		if err := os.WriteFile(filepath.Join(barrier, "go"), nil, 0o600); err != nil {
			t.Fatal(err)
		}
		var failed []string
		for i, cmd := range cmds {
			if err := cmd.Wait(); err != nil {
				failed = append(failed, fmt.Sprintf("%v: %s", err, bytes.TrimSpace(outs[i].Bytes())))
			}
		}
		if len(failed) > 0 {
			t.Fatalf("round %d: %d of %d openers failed; first: %s", round, len(failed), openProcs, failed[0])
		}
	}
}

// TestInProcessWritersTakeTurns: writers in one process queue for the
// store's write turn instead of polling SQLite's busy handler, so even a
// 1ms busy timeout never fails one of them. Without the queue, the busy
// handler's backoff lets some writers lose every race until the timeout.
func TestInProcessWritersTakeTurns(t *testing.T) {
	s := openConfig(t, filepath.Join(t.TempDir(), "kv.db"), 1)
	ctx := context.Background()
	const workers, each = 8, 50
	var wg sync.WaitGroup
	errs := make(chan error, workers*each*3)
	for w := range workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			key := fmt.Sprintf("w%d", w)
			for range each {
				if _, _, err := s.Increment(ctx, "n", 1, kv.NoCeiling, 0); err != nil {
					errs <- fmt.Errorf("increment: %w", err)
				}
				if err := s.Put(ctx, key, []byte("v")); err != nil {
					errs <- fmt.Errorf("put: %w", err)
				}
				if _, err := s.CompareAndSwap(ctx, key, []byte("v"), true, []byte("w"), 0); err != nil {
					errs <- fmt.Errorf("compare-and-swap: %w", err)
				}
			}
		}()
	}
	wg.Wait()
	close(errs)
	failed := 0
	for err := range errs {
		if failed++; failed <= 3 {
			t.Error(err)
		}
	}
	if failed > 0 {
		t.Fatalf("%d of %d writes failed under a 1ms busy timeout", failed, workers*each*3)
	}
	v, _, err := s.Get(ctx, "n")
	if err != nil {
		t.Fatal(err)
	}
	if want := fmt.Sprint(workers * each); string(v) != want {
		t.Errorf("counter = %s, want %s", v, want)
	}
}
