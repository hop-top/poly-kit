package sqlite_test

import (
	"bufio"
	"context"
	"database/sql"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"hop.top/kit/go/storage/kv"
	"hop.top/kit/go/storage/kv/sqlite"
	"hop.top/kit/go/storage/sqldb"
)

var (
	_ kv.CompareAndSwapper = (*sqlite.Store)(nil)
	_ kv.Incrementer       = (*sqlite.Store)(nil)
)

// TestIncrementStoresBlob pins the storage class of a counter: BLOB,
// like every other value, so a compare-and-swap binding the expected
// bytes as a BLOB matches it. A TEXT counter would never compare equal.
func TestIncrementStoresBlob(t *testing.T) {
	path := filepath.Join(t.TempDir(), "class.db")
	s, err := sqlite.New(path)
	require.NoError(t, err)
	t.Cleanup(func() { s.Close() })
	_, _, err = s.Increment(context.Background(), "n", 42, kv.NoCeiling, 0)
	require.NoError(t, err)

	db, err := sqldb.Open(sqldb.Options{Path: path})
	require.NoError(t, err)
	t.Cleanup(func() { db.Close() })
	var class, text string
	require.NoError(t, db.QueryRow(`SELECT typeof(value), CAST(value AS TEXT) FROM kv WHERE key = 'n'`).Scan(&class, &text))
	assert.Equal(t, "blob", class)
	assert.Equal(t, "42", text)
}

func TestIncrementConcurrentConnections(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()
	const workers, each = 8, 50
	var wg sync.WaitGroup
	for range workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for range each {
				_, _, err := s.Increment(ctx, "n", 1, kv.NoCeiling, 0)
				assert.NoError(t, err)
			}
		}()
	}
	wg.Wait()
	v, _, err := s.Get(ctx, "n")
	require.NoError(t, err)
	assert.Equal(t, strconv.Itoa(workers*each), string(v))
}

// TestIncrementFailuresReleaseWriteLock checks that a refused or failed
// increment ends its transaction: a pooled connection left holding the
// write lock would refuse every other writer on the file.
func TestIncrementFailuresReleaseWriteLock(t *testing.T) {
	path := filepath.Join(t.TempDir(), "lock.db")
	s, err := sqlite.New(path)
	require.NoError(t, err)
	t.Cleanup(func() { s.Close() })
	other, err := sqldb.Open(sqldb.Options{Path: path, BusyTimeout: 200})
	require.NoError(t, err)
	t.Cleanup(func() { other.Close() })
	otherWrites := func(step string) {
		t.Helper()
		_, err := other.Exec(`INSERT OR REPLACE INTO kv (key, value) VALUES ('other', x'31')`)
		require.NoError(t, err, "after %s: write lock still held", step)
	}

	bg := context.Background()
	canceled, cancel := context.WithCancel(bg)
	cancel()
	_, _, err = s.Increment(canceled, "n", 1, kv.NoCeiling, 0)
	require.Error(t, err)
	otherWrites("canceled")

	require.NoError(t, s.Put(bg, "n", []byte("abc")))
	_, _, err = s.Increment(bg, "n", 1, kv.NoCeiling, 0)
	require.ErrorIs(t, err, kv.ErrNotInteger)
	otherWrites("not an integer")

	require.NoError(t, s.Put(bg, "m", kv.EncodeInt(1<<62)))
	_, _, err = s.Increment(bg, "m", 1<<62, kv.NoCeiling, 0)
	require.ErrorIs(t, err, kv.ErrOverflow)
	otherWrites("overflow")

	_, applied, err := s.Increment(bg, "x", 5, 1, 0)
	require.NoError(t, err)
	require.False(t, applied)
	otherWrites("refusal")

	v, applied, err := s.Increment(bg, "x", 1, 1, 0)
	require.NoError(t, err)
	require.True(t, applied)
	assert.EqualValues(t, 1, v)
	otherWrites("success")
}

// Cross-process races: the test binary re-executes itself as helper
// processes sharing one database file under WAL. Each helper waits at a
// file barrier so they start together, runs its operation and prints
// one result line.

const (
	helperEnv    = "KV_ATOMIC_HELPER"
	helperPrefix = "kv-atomic-helper:"
)

func TestAtomicCrossProcessIncrement(t *testing.T) {
	if os.Getenv(helperEnv) != "" {
		return
	}
	const procs, each = 4, 250
	path, s := sharedStore(t)
	accepted := runHelpers(t, path, "incr", procs, each)
	assert.EqualValues(t, procs*each, accepted)
	v, _, err := s.Get(context.Background(), "counter")
	require.NoError(t, err)
	assert.Equal(t, strconv.Itoa(procs*each), string(v), "increments lost across processes")
}

func TestAtomicCrossProcessBoundedIncrement(t *testing.T) {
	if os.Getenv(helperEnv) != "" {
		return
	}
	const procs, each, ceiling = 4, 100, 150
	path, s := sharedStore(t)
	accepted := runHelpers(t, path, "bounded", procs, each)
	assert.EqualValues(t, ceiling, accepted, "accepted increments")
	v, _, err := s.Get(context.Background(), "budget")
	require.NoError(t, err)
	assert.Equal(t, strconv.Itoa(ceiling), string(v), "budget passed its ceiling")
}

func TestAtomicCrossProcessCompareAndSwap(t *testing.T) {
	if os.Getenv(helperEnv) != "" {
		return
	}
	const procs = 8
	path, s := sharedStore(t)
	require.NoError(t, s.Put(context.Background(), "slot", []byte("start")))
	wins := runHelpers(t, path, "cas", procs, 1)
	assert.EqualValues(t, 1, wins, "swaps won from one expectation")
	v, _, err := s.Get(context.Background(), "slot")
	require.NoError(t, err)
	assert.True(t, strings.HasPrefix(string(v), "won-"), "slot = %q", v)
}

// TestHelperAtomicProcess is the child of the cross-process tests.
func TestHelperAtomicProcess(t *testing.T) {
	mode := os.Getenv(helperEnv)
	if mode == "" {
		t.Skip("helper process")
	}
	s, err := sqlite.New(os.Getenv("KV_ATOMIC_DB"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	each, _ := strconv.Atoi(os.Getenv("KV_ATOMIC_EACH"))
	id := os.Getenv("KV_ATOMIC_ID")
	barrier := os.Getenv("KV_ATOMIC_BARRIER")
	if err := os.WriteFile(filepath.Join(barrier, "ready-"+id), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	waitFor(t, func() bool { _, err := os.Stat(filepath.Join(barrier, "go")); return err == nil })

	ctx := context.Background()
	accepted := 0
	for range each {
		var ok bool
		var err error
		switch mode {
		case "incr":
			_, ok, err = s.Increment(ctx, "counter", 1, kv.NoCeiling, 0)
		case "bounded":
			var v int64
			v, ok, err = s.Increment(ctx, "budget", 1, 150, 0)
			if err == nil && v > 150 {
				t.Fatalf("budget %d passed its ceiling", v)
			}
		case "cas":
			ok, err = s.CompareAndSwap(ctx, "slot", []byte("start"), true, []byte("won-"+id), 0)
		default:
			t.Fatalf("unknown mode %q", mode)
		}
		if err != nil {
			t.Fatal(err)
		}
		if ok {
			accepted++
		}
	}
	fmt.Printf("%s%d\n", helperPrefix, accepted)
}

// sharedStore creates the database the helpers open, so the schema and
// WAL switch exist before they race.
func sharedStore(t *testing.T) (string, *sqlite.Store) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "shared.db")
	s, err := sqlite.New(path)
	require.NoError(t, err)
	t.Cleanup(func() { s.Close() })
	var mode string
	db, err := sql.Open("sqlite", path)
	require.NoError(t, err)
	defer db.Close()
	require.NoError(t, db.QueryRow(`PRAGMA journal_mode`).Scan(&mode))
	require.Equal(t, "wal", mode)
	return path, s
}

// runHelpers starts procs helper processes in mode, releases them
// together, and returns the sum of their accepted operations.
func runHelpers(t *testing.T, path, mode string, procs, each int) int {
	t.Helper()
	barrier := t.TempDir()
	cmds := make([]*exec.Cmd, procs)
	outs := make([]*strings.Builder, procs)
	for i := range procs {
		cmd := exec.Command(os.Args[0], "-test.run=^TestHelperAtomicProcess$", "-test.count=1")
		cmd.Env = append(os.Environ(),
			helperEnv+"="+mode,
			"KV_ATOMIC_DB="+path,
			"KV_ATOMIC_BARRIER="+barrier,
			fmt.Sprintf("KV_ATOMIC_ID=%d", i),
			fmt.Sprintf("KV_ATOMIC_EACH=%d", each))
		outs[i] = &strings.Builder{}
		cmd.Stdout, cmd.Stderr = outs[i], outs[i]
		require.NoError(t, cmd.Start())
		cmds[i] = cmd
	}
	waitFor(t, func() bool {
		ready, _ := filepath.Glob(filepath.Join(barrier, "ready-*"))
		return len(ready) == procs
	})
	require.NoError(t, os.WriteFile(filepath.Join(barrier, "go"), nil, 0o600))

	total := 0
	for i, cmd := range cmds {
		if err := cmd.Wait(); err != nil {
			t.Errorf("helper %d: %v\n%s", i, err, outs[i])
			continue
		}
		n, ok := helperResult(outs[i].String())
		if !ok {
			t.Errorf("helper %d printed no result\n%s", i, outs[i])
			continue
		}
		total += n
	}
	return total
}

func helperResult(out string) (int, bool) {
	sc := bufio.NewScanner(strings.NewReader(out))
	for sc.Scan() {
		if rest, ok := strings.CutPrefix(sc.Text(), helperPrefix); ok {
			n, err := strconv.Atoi(rest)
			return n, err == nil
		}
	}
	return 0, false
}

func waitFor(t *testing.T, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(60 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatal("barrier: timed out")
		}
		time.Sleep(time.Millisecond)
	}
}
