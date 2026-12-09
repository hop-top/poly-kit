// Package sqldb provides shared SQLite connection management with
// sensible defaults (WAL mode, busy timeout, foreign keys).
package sqldb

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	_ "modernc.org/sqlite" // registers the "sqlite" driver
)

var validTable = regexp.MustCompile(`^[a-zA-Z_][a-zA-Z0-9_]{0,63}$`)

func validateTable(name string) error {
	if !validTable.MatchString(name) {
		return fmt.Errorf("invalid table name: %q", name)
	}
	return nil
}

// Options configures the SQLite connection.
type Options struct {
	// Path to the database file. Use ":memory:" for in-memory.
	Path string

	// WAL enables WAL journal mode. Default true.
	WAL *bool

	// BusyTimeout in milliseconds. Zero or negative means
	// DefaultBusyTimeout. It is the SQLite busy_timeout of every
	// connection the pool hands out. Open's own setup waits at least
	// DefaultBusyTimeout however short this is (see Open).
	BusyTimeout int

	// Synchronous sets PRAGMA synchronous. Empty leaves it unset, so
	// the database keeps SQLite's own default (FULL, or NORMAL under
	// WAL) — that is what every production caller wants and gets.
	//
	// The only supported non-empty value is "OFF", and the only
	// supported use is a throwaway test database: it trades crash
	// durability for the fsync per commit that dominates wall-clock
	// on a t.TempDir() store. Never set it on a database whose
	// contents must survive a power loss.
	Synchronous string
}

func (o Options) wal() bool {
	if o.WAL == nil {
		return true
	}
	return *o.WAL
}

// synchronous validates and normalizes the Synchronous option. The
// value lands in a DSN pragma, so it is checked against an allowlist
// rather than interpolated: an unrecognized mode is a caller bug, and
// silently ignoring it would leave a test believing fsync was off.
func (o Options) synchronous() (string, error) {
	switch strings.ToUpper(strings.TrimSpace(o.Synchronous)) {
	case "":
		return "", nil
	case "OFF":
		return "OFF", nil
	default:
		return "", fmt.Errorf("unsupported synchronous mode %q: want \"\" or \"OFF\"", o.Synchronous)
	}
}

// DefaultBusyTimeout is the busy timeout, in milliseconds, used when
// Options.BusyTimeout is zero or negative, and the least Open's setup
// waits whatever BusyTimeout says.
const DefaultBusyTimeout = 5000

func (o Options) busyTimeout() int {
	if o.BusyTimeout <= 0 {
		return DefaultBusyTimeout
	}
	return o.BusyTimeout
}

// setupBusyTimeout is the busy timeout Open's setup runs under: the
// caller's, but never less than DefaultBusyTimeout.
func (o Options) setupBusyTimeout() int {
	return max(o.busyTimeout(), DefaultBusyTimeout)
}

// Open creates or opens a SQLite database with standard pragmas applied.
//
// Pragmas travel via DSN _pragma query parameters so every connection
// the database/sql pool opens inherits them. A previous shape applied
// pragmas with db.Exec after sql.Open, but database/sql may dispatch
// that single statement on any one pooled connection — subsequent
// connections in the pool started fresh without busy_timeout, foreign
// keys or WAL, and returned SQLITE_BUSY (5) immediately under
// contention. The conformance suite (engine/store
// TestVersionStoreConformance/sqlite/ConcurrencySmoke) surfaced this.
// modernc.org/sqlite's _pragma= param applies its arguments inside
// the driver's per-connection Connect path, so every pool entry
// inherits identical PRAGMA state.
//
// Concurrent first opens of one rollback-journal file race to switch
// it to WAL, and the loser gets SQLITE_BUSY at once, busy_timeout or
// not. Open therefore retries a BUSY or LOCKED failure (detected by
// SQLite result code) with backoff, closing the half-opened pool
// between attempts; other errors return immediately.
//
// That setup (the WAL switch and the retries) waits at least the
// 5000 ms default, however short BusyTimeout is: every process opening
// a new file at once races to switch it, and a short timeout would fail
// the losers. When BusyTimeout is shorter, Open first opens and closes
// one connection under the longer wait, then returns a pool whose every
// connection carries BusyTimeout. On a file already in WAL mode, the
// pool's own journal_mode pragma changes nothing and takes no write lock.
func Open(opts Options) (*sql.DB, error) {
	if opts.Path == "" {
		return nil, fmt.Errorf("sqldb: path required")
	}

	if opts.Path != ":memory:" {
		if err := os.MkdirAll(filepath.Dir(opts.Path), 0o750); err != nil {
			return nil, fmt.Errorf("sqldb: mkdir: %w", err)
		}
	}

	dsn, err := buildDSN(opts)
	if err != nil {
		return nil, fmt.Errorf("sqldb: build dsn: %w", err)
	}
	setup := opts
	setup.BusyTimeout = opts.setupBusyTimeout()
	setupDSN, err := buildDSN(setup)
	if err != nil {
		return nil, fmt.Errorf("sqldb: build dsn: %w", err)
	}

	window := time.Duration(setup.BusyTimeout) * time.Millisecond
	return retryOpen(window, func() (*sql.DB, error) {
		if setupDSN != dsn {
			db, err := openOnce(setupDSN)
			if err != nil {
				return nil, err
			}
			_ = db.Close()
		}
		return openOnce(dsn)
	})
}

// openOnce opens the pool and smoke-checks one connection, so a
// misconfigured DSN surfaces here, not at first query. The half-opened
// pool is closed on failure.
func openOnce(dsn string) (*sql.DB, error) {
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("sqldb: open: %w", err)
	}
	if err := db.Ping(); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("sqldb: ping: %w", err)
	}
	return db, nil
}

// SQLite primary result codes treated as transient while opening.
const (
	sqliteBusy   = 5 // SQLITE_BUSY
	sqliteLocked = 6 // SQLITE_LOCKED
)

// isBusy reports whether err carries a SQLite BUSY or LOCKED result
// code, extended codes included (the primary code is the low byte).
// It matches on the driver's typed error, never on message text.
func isBusy(err error) bool {
	var coded interface{ Code() int }
	if !errors.As(err, &coded) {
		return false
	}
	switch coded.Code() & 0xff {
	case sqliteBusy, sqliteLocked:
		return true
	}
	return false
}

// retryOpen runs attempt until it succeeds, fails with a non-busy
// error, or window elapses, backing off 10ms doubling to 200ms.
//
// busy_timeout alone is not enough on first open: when several
// openers switch a rollback-journal file to WAL at once, each holds a
// shared lock while waiting for exclusive, and SQLite returns BUSY to
// the loser immediately because running the busy handler there could
// deadlock. Retrying after the winner finishes the switch succeeds.
// The last busy error is returned once the window closes; the total
// wait can exceed window by at most one backoff step and one attempt (itself bounded by
// busy_timeout).
func retryOpen(window time.Duration, attempt func() (*sql.DB, error)) (*sql.DB, error) {
	deadline := time.Now().Add(window)
	for delay := 10 * time.Millisecond; ; delay = min(delay*2, 200*time.Millisecond) {
		db, err := attempt()
		if err == nil {
			return db, nil
		}
		if !isBusy(err) || time.Now().After(deadline) {
			return nil, err
		}
		time.Sleep(delay)
	}
}

// buildDSN assembles the connection string for modernc.org/sqlite,
// appending _pragma= query parameters for every pragma we want every
// pooled connection to inherit. The driver applies _pragma values in
// its per-connection Connect hook (with busy_timeout sorted first),
// so this is the safe way to configure pool-wide PRAGMA state.
//
// The path may already carry query parameters (callers occasionally
// pass DSNs like ":memory:?cache=shared" or "file:foo?mode=ro"); we
// preserve them and append our pragmas alongside.
func buildDSN(opts Options) (string, error) {
	pragmas := []string{
		fmt.Sprintf("busy_timeout=%d", opts.busyTimeout()),
		"foreign_keys=on",
	}
	if opts.wal() {
		pragmas = append(pragmas, "journal_mode=WAL")
	}
	sync, err := opts.synchronous()
	if err != nil {
		return "", err
	}
	if sync != "" {
		pragmas = append(pragmas, "synchronous="+sync)
	}

	path := opts.Path
	// Split any existing query string off so we can merge cleanly.
	base, query := path, ""
	if i := strings.Index(path, "?"); i >= 0 {
		base, query = path[:i], path[i+1:]
	}

	values, err := url.ParseQuery(query)
	if err != nil {
		return "", err
	}
	for _, p := range pragmas {
		values.Add("_pragma", p)
	}

	return base + "?" + values.Encode(), nil
}

// MustOpen is like Open but panics on error.
func MustOpen(opts Options) *sql.DB {
	db, err := Open(opts)
	if err != nil {
		panic(err)
	}
	return db
}

// Migrate applies numbered migrations to the database. It tracks applied
// versions in a table named by the table parameter. Each migration is
// keyed by version number and executed in ascending order. Already-applied
// versions are skipped (idempotent). Versions need not be contiguous: a
// map holding 1, 2 and 5 applies all three, in that order.
//
// Each version commits with its record in one transaction that takes the
// write lock before it checks whether the version is applied, so processes
// migrating one file at once run each version exactly once.
//
// Migrations are setup, like Open's: they run on one connection whose
// busy_timeout is raised to at least DefaultBusyTimeout for the duration,
// so processes migrating one new file at once wait for each other however
// short Options.BusyTimeout is. The connection's own timeout is restored
// before it returns to the pool.
func Migrate(db *sql.DB, table string, migrations map[int]string) error {
	if err := validateTable(table); err != nil {
		return err
	}

	ctx := context.Background()
	conn, err := db.Conn(ctx)
	if err != nil {
		return fmt.Errorf("sqldb: migrate: conn: %w", err)
	}
	defer func() { _ = conn.Close() }()
	restore, err := raiseBusyTimeout(ctx, conn)
	if err != nil {
		return err
	}
	defer restore()

	create := fmt.Sprintf(
		`CREATE TABLE IF NOT EXISTS %s (version INTEGER PRIMARY KEY, applied_at TEXT NOT NULL)`,
		table,
	)
	if _, err := conn.ExecContext(ctx, create); err != nil {
		return fmt.Errorf("sqldb: create migrations table: %w", err)
	}

	versions := make([]int, 0, len(migrations))
	for v := range migrations {
		versions = append(versions, v)
	}
	slices.Sort(versions)
	for _, v := range versions {
		if err := applyVersion(ctx, conn, table, v, migrations[v]); err != nil {
			return err
		}
	}

	return nil
}

// applyVersion applies one migration under BEGIN IMMEDIATE. The write
// lock comes first, so the check for an already-applied version and the
// version's own statements run with no other process able to commit in
// between: of several processes migrating one file, each version runs in
// exactly one, and the rest wait, find the row, and skip it. The row and
// the migration commit together.
func applyVersion(ctx context.Context, conn *sql.Conn, table string, v int, stmt string) error {
	if _, err := conn.ExecContext(ctx, "BEGIN IMMEDIATE"); err != nil {
		return fmt.Errorf("sqldb: begin tx v%d: %w", v, err)
	}
	rollback := func() { _, _ = conn.ExecContext(context.WithoutCancel(ctx), "ROLLBACK") }

	var exists int
	if err := conn.QueryRowContext(ctx,
		fmt.Sprintf("SELECT COUNT(*) FROM %s WHERE version = ?", table), v,
	).Scan(&exists); err != nil {
		rollback()
		return fmt.Errorf("sqldb: check version %d: %w", v, err)
	}
	if exists > 0 {
		rollback()
		return nil
	}
	if _, err := conn.ExecContext(ctx, stmt); err != nil {
		rollback()
		return fmt.Errorf("sqldb: migrate v%d: %w", v, err)
	}
	if _, err := conn.ExecContext(ctx,
		fmt.Sprintf("INSERT INTO %s (version, applied_at) VALUES (?, datetime('now'))", table), v,
	); err != nil {
		rollback()
		return fmt.Errorf("sqldb: record v%d: %w", v, err)
	}
	if _, err := conn.ExecContext(ctx, "COMMIT"); err != nil {
		rollback()
		return fmt.Errorf("sqldb: commit v%d: %w", v, err)
	}
	return nil
}

// raiseBusyTimeout sets conn's busy_timeout to at least DefaultBusyTimeout
// and returns a function that puts the previous value back. Should that
// fail, the connection is dropped from the pool rather than handed out
// with the longer wait.
func raiseBusyTimeout(ctx context.Context, conn *sql.Conn) (restore func(), err error) {
	var prev int
	if err := conn.QueryRowContext(ctx, "PRAGMA busy_timeout").Scan(&prev); err != nil {
		return nil, fmt.Errorf("sqldb: read busy_timeout: %w", err)
	}
	if prev >= DefaultBusyTimeout {
		return func() {}, nil
	}
	if _, err := conn.ExecContext(ctx, fmt.Sprintf("PRAGMA busy_timeout = %d", DefaultBusyTimeout)); err != nil {
		return nil, fmt.Errorf("sqldb: raise busy_timeout: %w", err)
	}
	return func() {
		if _, err := conn.ExecContext(ctx, fmt.Sprintf("PRAGMA busy_timeout = %d", prev)); err != nil {
			_ = conn.Raw(func(any) error { return driver.ErrBadConn })
		}
	}, nil
}
