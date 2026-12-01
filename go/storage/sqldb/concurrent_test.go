package sqldb_test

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

	"hop.top/kit/go/storage/sqldb"
)

const openHelperEnv = "SQLDB_OPEN_HELPER"

// TestOpenHelperProcess is the child half of
// TestConcurrentOpenAcrossProcesses; it is a no-op in a normal run.
func TestOpenHelperProcess(t *testing.T) {
	path := os.Getenv(openHelperEnv)
	if path == "" {
		t.Skip("helper process only")
	}
	db, err := sqldb.Open(sqldb.Options{Path: path})
	if err != nil {
		fmt.Fprintf(os.Stderr, "open: %v\n", err)
		os.Exit(3)
	}
	_ = db.Close()
}

// prepareRollbackJournalDB creates a DB and leaves it in rollback-journal
// mode, the state an older file is in before its first WAL switch.
func prepareRollbackJournalDB(t *testing.T, path string) {
	t.Helper()
	raw, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatalf("prepare raw: %v", err)
	}
	defer raw.Close()
	for _, q := range []string{
		"PRAGMA journal_mode=DELETE",
		"CREATE TABLE IF NOT EXISTS t (id INTEGER)",
	} {
		if _, err := raw.ExecContext(context.Background(), q); err != nil {
			t.Fatalf("prepare %q: %v", q, err)
		}
	}
}

// holdWriteLock takes an exclusive lock on path and releases it after hold.
// The returned channel closes once released.
func holdWriteLock(t *testing.T, path string, hold time.Duration) <-chan struct{} {
	t.Helper()
	raw, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatalf("open holder: %v", err)
	}
	conn, err := raw.Conn(context.Background())
	if err != nil {
		t.Fatalf("holder conn: %v", err)
	}
	if _, err := conn.ExecContext(context.Background(), "BEGIN EXCLUSIVE"); err != nil {
		t.Fatalf("holder begin: %v", err)
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		time.Sleep(hold)
		_, _ = conn.ExecContext(context.Background(), "COMMIT")
		_ = conn.Close()
		_ = raw.Close()
	}()
	return done
}

// TestConcurrentOpenWaitsForWriter: goroutines opening a rollback-journal
// DB while a writer holds the lock all succeed once it releases.
func TestConcurrentOpenWaitsForWriter(t *testing.T) {
	path := filepath.Join(t.TempDir(), "db.sqlite")
	prepareRollbackJournalDB(t, path)
	done := holdWriteLock(t, path, 700*time.Millisecond)

	const n = 8
	var wg sync.WaitGroup
	errs := make(chan error, n)
	for range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			db, err := sqldb.Open(sqldb.Options{Path: path})
			if err != nil {
				errs <- err
				return
			}
			_ = db.Close()
		}()
	}
	wg.Wait()
	<-done
	close(errs)
	for err := range errs {
		t.Errorf("open failed while writer held lock: %v", err)
	}
}

// TestConcurrentOpenAcrossProcesses: same as above with separate OS
// processes, the shape of parallel CLI invocations.
func TestConcurrentOpenAcrossProcesses(t *testing.T) {
	path := filepath.Join(t.TempDir(), "db.sqlite")
	prepareRollbackJournalDB(t, path)
	done := holdWriteLock(t, path, 1500*time.Millisecond)

	const n = 8
	type result struct {
		out []byte
		err error
	}
	results := make(chan result, n)
	for range n {
		go func() {
			cmd := exec.CommandContext(context.Background(), os.Args[0], "-test.run=^TestOpenHelperProcess$")
			cmd.Env = append(os.Environ(), openHelperEnv+"="+path)
			out, err := cmd.CombinedOutput()
			results <- result{out, err}
		}()
	}
	for range n {
		if r := <-results; r.err != nil {
			t.Errorf("child open failed: %v\n%s", r.err, r.out)
		}
	}
	<-done
}

// TestOpenGivesUpAfterSetupWait: a lock outlasting the setup wait (the
// 5000 ms default, which a shorter BusyTimeout does not cut) makes Open
// fail near that deadline with a busy error, not hang or return early.
func TestOpenGivesUpAfterSetupWait(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "db.sqlite")
	prepareRollbackJournalDB(t, path)
	done := holdWriteLock(t, path, 6500*time.Millisecond)
	defer func() { <-done }()

	start := time.Now()
	db, err := sqldb.Open(sqldb.Options{Path: path, BusyTimeout: 300})
	elapsed := time.Since(start)
	if err == nil {
		_ = db.Close()
		t.Fatal("Open succeeded while lock held past the setup wait")
	}
	if elapsed < 5*time.Second {
		t.Errorf("gave up after %v, before the 5000ms setup wait", elapsed)
	}
	if elapsed > 6200*time.Millisecond {
		t.Errorf("gave up after %v, well past the 5000ms setup wait", elapsed)
	}
}

// TestOpenOutwaitsShortBusyTimeout: another connection holds the write
// lock on a new file for 300ms while Open runs with a 1ms BusyTimeout. The
// WAL switch waits for it; afterwards the pool uses the caller's timeout.
func TestOpenOutwaitsShortBusyTimeout(t *testing.T) {
	path := filepath.Join(t.TempDir(), "db.sqlite")
	done := holdWriteLock(t, path, 300*time.Millisecond)
	db, err := sqldb.Open(sqldb.Options{Path: path, BusyTimeout: 1})
	<-done
	if err != nil {
		t.Fatalf("Open under a held lock with BusyTimeout 1: %v", err)
	}
	defer db.Close()
	var mode string
	if err := db.QueryRow("PRAGMA journal_mode").Scan(&mode); err != nil {
		t.Fatal(err)
	}
	if mode != "wal" {
		t.Errorf("journal_mode = %q, want wal", mode)
	}
}

// TestBusyTimeoutBoundsStatementsAfterOpen: every connection the pool
// hands out carries the caller's BusyTimeout, not the longer setup wait,
// so a write blocked by another connection fails within about that time.
func TestBusyTimeoutBoundsStatementsAfterOpen(t *testing.T) {
	path := filepath.Join(t.TempDir(), "db.sqlite")
	db, err := sqldb.Open(sqldb.Options{Path: path, BusyTimeout: 50})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	ctx := context.Background()
	conns := make([]*sql.Conn, 3)
	for i := range conns {
		c, err := db.Conn(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer c.Close()
		conns[i] = c
		var ms int
		if err := c.QueryRowContext(ctx, "PRAGMA busy_timeout").Scan(&ms); err != nil {
			t.Fatal(err)
		}
		if ms != 50 {
			t.Errorf("pooled connection %d: busy_timeout = %d, want 50", i, ms)
		}
	}

	holder, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer holder.Close()
	hc, err := holder.Conn(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer hc.Close()
	if _, err := hc.ExecContext(ctx, "BEGIN IMMEDIATE"); err != nil {
		t.Fatal(err)
	}
	defer func() { _, _ = hc.ExecContext(ctx, "ROLLBACK") }()

	start := time.Now()
	if _, err := conns[2].ExecContext(ctx, "CREATE TABLE t (x INTEGER)"); err == nil {
		t.Fatal("write succeeded while another connection held the write lock")
	}
	if elapsed := time.Since(start); elapsed > 2*time.Second {
		t.Errorf("blocked write failed after %v, want about the 50ms BusyTimeout", elapsed)
	}
}

const (
	newFileHelperEnv    = "SQLDB_NEW_FILE_HELPER"
	newFileBarrierEnv   = "SQLDB_NEW_FILE_BARRIER"
	newFileIdentityEnv  = "SQLDB_NEW_FILE_ID"
	newFileProcs        = 40
	newFileRounds       = 3
	newFileBusyTimeout  = 1
	newFileBarrierLimit = 60 * time.Second
)

// TestNewFileHelperProcess is the child half of
// TestProcessesOpeningNewFileAtOnce; it is a no-op in a normal run.
func TestNewFileHelperProcess(t *testing.T) {
	path := os.Getenv(newFileHelperEnv)
	if path == "" {
		t.Skip("helper process only")
	}
	barrier := os.Getenv(newFileBarrierEnv)
	_ = os.WriteFile(filepath.Join(barrier, "ready-"+os.Getenv(newFileIdentityEnv)), nil, 0o600)
	deadline := time.Now().Add(newFileBarrierLimit)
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
	db, err := sqldb.Open(sqldb.Options{Path: path, BusyTimeout: newFileBusyTimeout})
	if err != nil {
		fmt.Fprintf(os.Stderr, "open: %v\n", err)
		os.Exit(3)
	}
	_ = db.Close()
}

// TestProcessesOpeningNewFileAtOnce: processes opening one new file at
// the same moment with a 1ms BusyTimeout all succeed. Each switches the
// file to WAL; the losers of that race used to fail. They wait at a file
// barrier so they all start together.
func TestProcessesOpeningNewFileAtOnce(t *testing.T) {
	for round := range newFileRounds {
		dir := t.TempDir()
		barrier := filepath.Join(dir, "barrier")
		if err := os.Mkdir(barrier, 0o750); err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(dir, "db.sqlite")
		cmds := make([]*exec.Cmd, newFileProcs)
		outs := make([]*bytes.Buffer, newFileProcs)
		for i := range cmds {
			cmd := exec.CommandContext(context.Background(), os.Args[0], "-test.run=^TestNewFileHelperProcess$")
			cmd.Env = append(os.Environ(),
				newFileHelperEnv+"="+path,
				newFileBarrierEnv+"="+barrier,
				fmt.Sprintf("%s=%d", newFileIdentityEnv, i))
			outs[i] = new(bytes.Buffer)
			cmd.Stdout, cmd.Stderr = outs[i], outs[i]
			if err := cmd.Start(); err != nil {
				t.Fatal(err)
			}
			cmds[i] = cmd
		}
		deadline := time.Now().Add(newFileBarrierLimit)
		for {
			ready, _ := filepath.Glob(filepath.Join(barrier, "ready-*"))
			if len(ready) == newFileProcs {
				break
			}
			if time.Now().After(deadline) {
				t.Fatalf("round %d: %d of %d openers reached the barrier", round, len(ready), newFileProcs)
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
			t.Fatalf("round %d: %d of %d openers failed; first: %s", round, len(failed), newFileProcs, failed[0])
		}
	}
}

// TestMigrateOutwaitsShortBusyTimeout: another connection holds the write
// lock for 300ms while Migrate runs on a pool opened with a 1ms
// BusyTimeout. The migration waits for it; afterwards every pooled
// connection is back on the caller's timeout.
func TestMigrateOutwaitsShortBusyTimeout(t *testing.T) {
	path := filepath.Join(t.TempDir(), "db.sqlite")
	db, err := sqldb.Open(sqldb.Options{Path: path, BusyTimeout: 1})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	done := holdWriteLock(t, path, 300*time.Millisecond)
	err = sqldb.Migrate(db, "schema_versions", map[int]string{
		1: "CREATE TABLE items (id TEXT PRIMARY KEY)",
	})
	<-done
	if err != nil {
		t.Fatalf("Migrate under a held lock with BusyTimeout 1: %v", err)
	}

	ctx := context.Background()
	for i := range 3 {
		c, err := db.Conn(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer c.Close()
		var ms int
		if err := c.QueryRowContext(ctx, "PRAGMA busy_timeout").Scan(&ms); err != nil {
			t.Fatal(err)
		}
		if ms != 1 {
			t.Errorf("pooled connection %d after Migrate: busy_timeout = %d, want 1", i, ms)
		}
	}
}
