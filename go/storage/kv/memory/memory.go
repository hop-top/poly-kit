// Package memory is the in-process kv driver: a bounded map that lives
// as long as the process, with expiry and least-recently-used eviction.
//
// It is the store for data that is cheap to lose — a result cache, a
// short-lived session table — in a process that has no file to keep it
// in. A restart empties it; nothing is shared with another process.
package memory

import (
	"bytes"
	"container/list"
	"context"
	"errors"
	"sort"
	"strings"
	"sync"
	"time"

	"hop.top/kit/go/storage/kv"
)

// DefaultMaxBytes is the budget a Store holds when [WithMaxBytes] does
// not set one: 64 MiB of keys and values together.
const DefaultMaxBytes int64 = 64 << 20

// ErrValueTooLarge is returned by Put and PutWithTTL for an entry whose
// key and value together exceed the store's whole budget. Nothing is
// evicted for it.
var ErrValueTooLarge = errors.New("kv memory: entry larger than the store's budget")

// ErrClosed is returned by every call on a Store after Close.
var ErrClosed = errors.New("kv memory: store closed")

// Option configures [New].
type Option func(*Store)

// WithMaxBytes bounds the bytes of keys and values the store holds.
// When a write would pass the bound, expired entries go first, then the
// least recently used. Zero or less keeps [DefaultMaxBytes].
func WithMaxBytes(n int64) Option {
	return func(s *Store) {
		if n > 0 {
			s.maxBytes = n
		}
	}
}

// Store implements kv.Store, kv.TTLStore, kv.TTLInserter,
// kv.CompareAndSwapper and kv.Incrementer in memory. Safe for
// concurrent use.
type Store struct {
	mu       sync.Mutex
	maxBytes int64
	used     int64
	items    map[string]*list.Element
	lru      *list.List // front = most recently used
	now      func() time.Time
	closed   bool
}

type entry struct {
	key     string
	value   []byte
	expires time.Time // zero = never
}

func (e *entry) cost() int64 { return int64(len(e.key) + len(e.value)) }

// New returns an empty Store.
func New(opts ...Option) *Store {
	s := &Store{
		maxBytes: DefaultMaxBytes,
		items:    map[string]*list.Element{},
		lru:      list.New(),
		now:      time.Now,
	}
	for _, o := range opts {
		if o != nil {
			o(s)
		}
	}
	return s
}

// Put stores value under key with no expiry.
func (s *Store) Put(ctx context.Context, key string, value []byte) error {
	return s.put(ctx, key, value, 0)
}

// PutWithTTL stores value under key until ttl has passed. A ttl of
// zero or less stores it already expired, as the sqlite backend does:
// it replaces any entry under key and reads as absent.
func (s *Store) PutWithTTL(ctx context.Context, key string, value []byte, ttl time.Duration) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return ErrClosed
	}
	return s.putExpiringLocked(key, value, ttl)
}

// PutIfAbsentWithTTL stores value under key until ttl has passed, unless
// a live entry already holds the key, and reports whether it stored. The
// check and the write happen under one lock. A ttl of zero or less
// stores it already expired, as [Store.PutWithTTL] does.
func (s *Store) PutIfAbsentWithTTL(ctx context.Context, key string, value []byte, ttl time.Duration) (bool, error) {
	if err := ctx.Err(); err != nil {
		return false, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return false, ErrClosed
	}
	if el, ok := s.items[key]; ok {
		if !s.expired(el.Value.(*entry)) {
			return false, nil
		}
		s.remove(el)
	}
	return true, s.putExpiringLocked(key, value, ttl)
}

func (s *Store) put(ctx context.Context, key string, value []byte, ttl time.Duration) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return ErrClosed
	}
	return s.putLocked(key, value, ttl)
}

// CompareAndSwap stores value under key until ttl has passed (zero or
// less: no expiry) if the key's live entry matches the expectation —
// absent when exists is false, equal to old when it is true — and
// reports whether it stored. The check and the write happen under one
// lock.
func (s *Store) CompareAndSwap(ctx context.Context, key string, old []byte, exists bool, value []byte, ttl time.Duration) (bool, error) {
	if err := ctx.Err(); err != nil {
		return false, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return false, ErrClosed
	}
	e := s.liveLocked(key)
	if (e != nil) != exists || (e != nil && !bytes.Equal(e.value, old)) {
		return false, nil
	}
	if err := s.putLocked(key, value, ttl); err != nil {
		return false, err
	}
	return true, nil
}

// Increment adds delta to the integer under key, refusing a positive
// delta that would pass ceiling, as [kv.Incrementer] specifies. The
// read and the write happen under one lock.
func (s *Store) Increment(ctx context.Context, key string, delta, ceiling int64, ttl time.Duration) (int64, bool, error) {
	if err := ctx.Err(); err != nil {
		return 0, false, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return 0, false, ErrClosed
	}
	var cur int64
	var expires time.Time
	if e := s.liveLocked(key); e != nil {
		n, err := kv.DecodeInt(e.value)
		if err != nil {
			return 0, false, err
		}
		cur, expires = n, e.expires
	} else if ttl > 0 {
		expires = s.now().Add(ttl)
	}
	next, applied, err := kv.AddInt(cur, delta, ceiling)
	if err != nil || !applied {
		return next, applied, err
	}
	if err := s.storeLocked(&entry{key: key, value: kv.EncodeInt(next), expires: expires}); err != nil {
		return 0, false, err
	}
	return next, true, nil
}

// liveLocked returns the live entry under key, or nil, dropping an
// expired one; s.mu is held.
func (s *Store) liveLocked(key string) *entry {
	el, ok := s.items[key]
	if !ok {
		return nil
	}
	e := el.Value.(*entry)
	if s.expired(e) {
		s.remove(el)
		return nil
	}
	return e
}

// putExpiringLocked is the write of the two TTL puts: putLocked for a
// positive ttl; for zero or less, an entry expired on arrival, which
// replaces any entry under key and, being dropped at once, holds no
// space and evicts nothing. s.mu is held and the store is open.
func (s *Store) putExpiringLocked(key string, value []byte, ttl time.Duration) error {
	if ttl > 0 {
		return s.putLocked(key, value, ttl)
	}
	if e := (&entry{key: key, value: value}); e.cost() > s.maxBytes {
		return ErrValueTooLarge
	}
	if el, ok := s.items[key]; ok {
		s.remove(el)
	}
	return nil
}

// putLocked stores the entry (zero or less: no expiry); s.mu is held
// and the store is open.
func (s *Store) putLocked(key string, value []byte, ttl time.Duration) error {
	e := &entry{key: key, value: append([]byte(nil), value...)}
	if ttl > 0 {
		e.expires = s.now().Add(ttl)
	}
	return s.storeLocked(e)
}

// storeLocked inserts e, replacing any entry under its key; s.mu is held
// and the store is open.
func (s *Store) storeLocked(e *entry) error {
	if e.cost() > s.maxBytes {
		return ErrValueTooLarge
	}
	key := e.key
	if el, ok := s.items[key]; ok {
		s.remove(el)
	}
	s.makeRoom(e.cost())
	s.items[key] = s.lru.PushFront(e)
	s.used += e.cost()
	return nil
}

// Get returns the value stored under key. An expired entry reads as
// absent and is dropped.
func (s *Store) Get(ctx context.Context, key string) ([]byte, bool, error) {
	if err := ctx.Err(); err != nil {
		return nil, false, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return nil, false, ErrClosed
	}
	el, ok := s.items[key]
	if !ok {
		return nil, false, nil
	}
	e := el.Value.(*entry)
	if s.expired(e) {
		s.remove(el)
		return nil, false, nil
	}
	s.lru.MoveToFront(el)
	return append([]byte(nil), e.value...), true, nil
}

// Delete removes key. Deleting an absent key is not an error.
func (s *Store) Delete(ctx context.Context, key string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return ErrClosed
	}
	if el, ok := s.items[key]; ok {
		s.remove(el)
	}
	return nil
}

// List returns the unexpired keys starting with prefix, sorted.
func (s *Store) List(ctx context.Context, prefix string) ([]string, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return nil, ErrClosed
	}
	var out []string
	for k, el := range s.items {
		if strings.HasPrefix(k, prefix) && !s.expired(el.Value.(*entry)) {
			out = append(out, k)
		}
	}
	sort.Strings(out)
	return out, nil
}

// Close drops every entry. Later calls return [ErrClosed].
func (s *Store) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.closed = true
	s.items = map[string]*list.Element{}
	s.lru.Init()
	s.used = 0
	return nil
}

func (s *Store) expired(e *entry) bool {
	return !e.expires.IsZero() && !s.now().Before(e.expires)
}

func (s *Store) remove(el *list.Element) {
	e := s.lru.Remove(el).(*entry)
	delete(s.items, e.key)
	s.used -= e.cost()
}

// makeRoom frees space for an entry costing need: expired entries
// first, then the least recently used.
func (s *Store) makeRoom(need int64) {
	if s.used+need <= s.maxBytes {
		return
	}
	for el := s.lru.Back(); el != nil; {
		prev := el.Prev()
		if s.expired(el.Value.(*entry)) {
			s.remove(el)
		}
		el = prev
	}
	for s.used+need > s.maxBytes {
		back := s.lru.Back()
		if back == nil {
			return
		}
		s.remove(back)
	}
}
