package sqlite

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"strings"
	"sync/atomic"
	"time"

	"hop.top/kit/go/storage/kv"
	"hop.top/kit/go/storage/sqldb"
)

// Store implements kv.Store, kv.TTLStore, kv.TTLInserter,
// kv.CompareAndSwapper and kv.Incrementer backed by SQLite.
type Store struct {
	db     *sql.DB
	writes atomic.Int64
	// gate admits one of this process's writers to SQLite at a time.
	// SQLite's busy handler polls with a growing sleep (up to 100 ms per
	// try) rather than queueing, so under steady in-process contention a
	// writer that has backed off can miss every free moment until its
	// busy timeout ends, while writers that just arrived retry within a
	// millisecond. Waiting here instead, writers take turns (blocked
	// senders on a channel are served in order) and honor ctx; the busy
	// timeout still governs waits on other processes.
	gate chan struct{}
}

// lockWrites waits for this process's turn to write and returns the
// function that ends it.
func (s *Store) lockWrites(ctx context.Context) (func(), error) {
	select {
	case s.gate <- struct{}{}:
		return func() { <-s.gate }, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// Option configures how New and NewContext open the database.
type Option func(*options)

type options struct {
	busyTimeout int
}

// WithBusyTimeout sets how long, in milliseconds, each call waits on
// another connection's lock before failing (SQLite's busy_timeout). Zero
// or less keeps sqldb.DefaultBusyTimeout. Opening still waits at least
// that default, however short ms is: every process opening a new file at
// once races to switch it to WAL and create the table, and a short
// timeout would fail the losers.
func WithBusyTimeout(ms int) Option {
	return func(o *options) {
		o.busyTimeout = ms
	}
}

// New opens (or creates) a SQLite database at path and ensures the kv table exists.
//
// It is NewContext with a background context, kept for callers that have
// none to offer.
func New(path string, opts ...Option) (*Store, error) {
	return NewContext(context.Background(), path, opts...)
}

// NewContext opens (or creates) a SQLite database at path and ensures the
// kv table exists, honoring cancellation on ctx.
//
// There is no network policy to enforce here: sqldb.Open takes a filesystem
// path and opens a file-backed database, so this driver has no dial to
// refuse and an offline context does not restrict it. ctx bounds the
// migration statements, and the context-aware shape is what lets kv.Open
// route every shipped driver through one registration path.
//
// The schema statements run under at least sqldb.DefaultBusyTimeout. With
// a shorter WithBusyTimeout the store then reopens the file, so every
// pooled connection carries the shorter timeout.
func NewContext(ctx context.Context, path string, opts ...Option) (*Store, error) {
	var o options
	for _, opt := range opts {
		opt(&o)
	}
	call := o.busyTimeout
	if call <= 0 {
		call = sqldb.DefaultBusyTimeout
	}
	setup := max(call, sqldb.DefaultBusyTimeout)
	db, err := sqldb.Open(sqldb.Options{Path: path, BusyTimeout: setup})
	if err != nil {
		return nil, fmt.Errorf("sqlite kv: open: %w", err)
	}
	if err := ensureSchema(ctx, db); err != nil {
		db.Close()
		return nil, err
	}
	// An in-memory database is private to its connection: reopening would
	// lose the schema, and no other process can hold its lock anyway.
	if call < setup && !strings.HasPrefix(path, ":memory:") {
		db.Close()
		if db, err = sqldb.Open(sqldb.Options{Path: path, BusyTimeout: call}); err != nil {
			return nil, fmt.Errorf("sqlite kv: open: %w", err)
		}
	}
	return &Store{db: db, gate: make(chan struct{}, 1)}, nil
}

// ensureSchema creates the kv table and its expiry index if missing.
func ensureSchema(ctx context.Context, db *sql.DB) error {
	if _, err := db.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS kv (
		key   TEXT PRIMARY KEY,
		value BLOB NOT NULL,
		expires_at INTEGER
	)`); err != nil {
		return fmt.Errorf("sqlite kv: migrate: %w", err)
	}
	if _, err := db.ExecContext(ctx,
		`CREATE INDEX IF NOT EXISTS idx_kv_expires ON kv(expires_at) WHERE expires_at IS NOT NULL`,
	); err != nil {
		return fmt.Errorf("sqlite kv: index: %w", err)
	}
	return nil
}

func (s *Store) Put(ctx context.Context, key string, value []byte) error {
	release, err := s.lockWrites(ctx)
	if err != nil {
		return err
	}
	defer release()
	_, err = s.db.ExecContext(ctx,
		`INSERT OR REPLACE INTO kv (key, value, expires_at) VALUES (?, ?, NULL)`,
		key, value)
	if err == nil {
		s.maybeSweep(ctx)
	}
	return err
}

func (s *Store) PutWithTTL(ctx context.Context, key string, value []byte, ttl time.Duration) error {
	release, err := s.lockWrites(ctx)
	if err != nil {
		return err
	}
	defer release()
	exp := time.Now().Add(ttl).UnixMilli()
	_, err = s.db.ExecContext(ctx,
		`INSERT OR REPLACE INTO kv (key, value, expires_at) VALUES (?, ?, ?)`,
		key, value, exp)
	if err == nil {
		s.maybeSweep(ctx)
	}
	return err
}

// PutIfAbsentWithTTL stores value under key until ttl has passed, unless
// a live entry already holds the key, and reports whether it stored. One
// statement does the check and the write: an expired row is taken over, a
// live one (including one with no expiry) is left alone.
func (s *Store) PutIfAbsentWithTTL(ctx context.Context, key string, value []byte, ttl time.Duration) (bool, error) {
	release, err := s.lockWrites(ctx)
	if err != nil {
		return false, err
	}
	defer release()
	now := time.Now().UnixMilli()
	res, err := s.db.ExecContext(ctx,
		`INSERT INTO kv (key, value, expires_at) VALUES (?, ?, ?)
		 ON CONFLICT(key) DO UPDATE SET value = excluded.value, expires_at = excluded.expires_at
		 WHERE kv.expires_at IS NOT NULL AND kv.expires_at <= ?`,
		key, value, time.Now().Add(ttl).UnixMilli(), now)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, err
	}
	if n > 0 {
		s.maybeSweep(ctx)
	}
	return n > 0, nil
}

// CompareAndSwap stores value under key until ttl has passed (zero or
// less: no expiry) if the key's live entry matches the expectation, and
// reports whether it stored. Each expectation is one statement, so the
// check and the write share SQLite's write lock across every process on
// the file: a value expectation is an UPDATE matching the live row's
// bytes, an absent expectation the insert PutIfAbsentWithTTL uses.
func (s *Store) CompareAndSwap(ctx context.Context, key string, old []byte, exists bool, value []byte, ttl time.Duration) (bool, error) {
	release, err := s.lockWrites(ctx)
	if err != nil {
		return false, err
	}
	defer release()
	now := time.Now().UnixMilli()
	exp := expiresAt(now, ttl)
	value = nonNil(value)
	var res sql.Result
	if exists {
		res, err = s.db.ExecContext(ctx,
			`UPDATE kv SET value = ?, expires_at = ?
			 WHERE key = ? AND value = ? AND (expires_at IS NULL OR expires_at > ?)`,
			value, exp, key, nonNil(old), now)
	} else {
		res, err = s.db.ExecContext(ctx,
			`INSERT INTO kv (key, value, expires_at) VALUES (?, ?, ?)
			 ON CONFLICT(key) DO UPDATE SET value = excluded.value, expires_at = excluded.expires_at
			 WHERE kv.expires_at IS NOT NULL AND kv.expires_at <= ?`,
			key, value, exp, now)
	}
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, err
	}
	if n > 0 {
		s.maybeSweep(ctx)
	}
	return n > 0, nil
}

// Increment adds delta to the integer under key, refusing a positive
// delta that would pass ceiling, as kv.Incrementer specifies. It runs in
// one BEGIN IMMEDIATE transaction on one connection: the write lock is
// taken before the read, so no other process can write between them.
// One statement could apply the sum, but not report why it did not (a
// refusal, a non-integer, an overflow) nor the value a refusal leaves.
func (s *Store) Increment(ctx context.Context, key string, delta, ceiling int64, ttl time.Duration) (int64, bool, error) {
	release, err := s.lockWrites(ctx)
	if err != nil {
		return 0, false, err
	}
	defer release()
	conn, err := s.db.Conn(ctx)
	if err != nil {
		return 0, false, err
	}
	defer func() { _ = conn.Close() }()
	if _, err := conn.ExecContext(ctx, "BEGIN IMMEDIATE"); err != nil {
		return 0, false, err
	}
	done := false
	defer func() {
		if !done {
			rollback(conn)
		}
	}()

	now := time.Now().UnixMilli()
	var raw []byte
	var exp sql.NullInt64
	var cur int64
	err = conn.QueryRowContext(ctx,
		`SELECT value, expires_at FROM kv WHERE key = ? AND (expires_at IS NULL OR expires_at > ?)`,
		key, now).Scan(&raw, &exp)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		exp = expiresAt(now, ttl)
	case err != nil:
		return 0, false, err
	default:
		if cur, err = kv.DecodeInt(raw); err != nil {
			return 0, false, err
		}
	}
	next, applied, err := kv.AddInt(cur, delta, ceiling)
	if err != nil || !applied {
		return next, applied, err
	}
	if _, err := conn.ExecContext(ctx,
		`INSERT OR REPLACE INTO kv (key, value, expires_at) VALUES (?, ?, ?)`,
		key, kv.EncodeInt(next), exp); err != nil {
		return 0, false, err
	}
	if _, err := conn.ExecContext(ctx, "COMMIT"); err != nil {
		return 0, false, err
	}
	done = true
	s.maybeSweep(ctx)
	return next, true, nil
}

// rollback ends the transaction open on conn. A connection whose
// rollback fails may still hold it, so it is discarded rather than
// returned to the pool.
func rollback(conn *sql.Conn) {
	if _, err := conn.ExecContext(context.Background(), "ROLLBACK"); err != nil {
		_ = conn.Raw(func(any) error { return driver.ErrBadConn })
	}
}

// expiresAt is the expires_at column for a write at now with ttl: NULL
// (no expiry) for zero or less.
func expiresAt(now int64, ttl time.Duration) sql.NullInt64 {
	if ttl <= 0 {
		return sql.NullInt64{}
	}
	return sql.NullInt64{Int64: now + ttl.Milliseconds(), Valid: true}
}

// nonNil keeps an empty value a zero-length BLOB: a nil slice binds as
// NULL, which the NOT NULL value column refuses and no comparison
// matches.
func nonNil(b []byte) []byte {
	if b == nil {
		return []byte{}
	}
	return b
}

func (s *Store) Get(ctx context.Context, key string) ([]byte, bool, error) {
	row := s.db.QueryRowContext(ctx,
		`SELECT value FROM kv WHERE key = ? AND (expires_at IS NULL OR expires_at > ?)`,
		key, time.Now().UnixMilli())
	var val []byte
	if err := row.Scan(&val); err == sql.ErrNoRows {
		return nil, false, nil
	} else if err != nil {
		return nil, false, err
	}
	return val, true, nil
}

func (s *Store) Delete(ctx context.Context, key string) error {
	release, err := s.lockWrites(ctx)
	if err != nil {
		return err
	}
	defer release()
	_, err = s.db.ExecContext(ctx, `DELETE FROM kv WHERE key = ?`, key)
	return err
}

func (s *Store) List(ctx context.Context, prefix string) ([]string, error) {
	var rows *sql.Rows
	var err error
	now := time.Now().UnixMilli()
	if prefix == "" {
		rows, err = s.db.QueryContext(ctx,
			`SELECT key FROM kv WHERE (expires_at IS NULL OR expires_at > ?)`, now)
	} else if end := prefixEnd(prefix); end == "" {
		// All-0xff prefix: no upper bound, match everything >= prefix.
		rows, err = s.db.QueryContext(ctx,
			`SELECT key FROM kv WHERE key >= ? AND (expires_at IS NULL OR expires_at > ?)`,
			prefix, now)
	} else {
		rows, err = s.db.QueryContext(ctx,
			`SELECT key FROM kv WHERE key >= ? AND key < ? AND (expires_at IS NULL OR expires_at > ?)`,
			prefix, end, now)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var keys []string
	for rows.Next() {
		var k string
		if err := rows.Scan(&k); err != nil {
			return nil, err
		}
		keys = append(keys, k)
	}
	return keys, rows.Err()
}

func (s *Store) Close() error {
	return s.db.Close()
}

func (s *Store) maybeSweep(ctx context.Context) {
	if s.writes.Add(1)%100 == 0 {
		_, _ = s.db.ExecContext(ctx,
			"DELETE FROM kv WHERE expires_at IS NOT NULL AND expires_at <= ?",
			time.Now().UnixMilli())
	}
}

func prefixEnd(p string) string {
	b := []byte(p)
	for i := len(b) - 1; i >= 0; i-- {
		if b[i] < 0xFF {
			b[i]++
			return string(b[:i+1])
		}
	}
	return "" // all 0xFF — match everything
}
