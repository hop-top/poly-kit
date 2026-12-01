package kv

import (
	"bytes"
	"context"
	"errors"
	"math"
	"strconv"
	"time"
)

// Store is a minimal key-value storage interface.
type Store interface {
	Put(ctx context.Context, key string, value []byte) error
	Get(ctx context.Context, key string) ([]byte, bool, error)
	Delete(ctx context.Context, key string) error
	List(ctx context.Context, prefix string) ([]string, error)
	Close() error
}

// TTLStore extends Store with time-to-live support.
type TTLStore interface {
	Store
	// PutWithTTL stores value under key, expiring after ttl. A ttl of
	// zero or less stores it already expired: it replaces any entry
	// under key and reads as absent. Put is the write with no expiry.
	PutWithTTL(ctx context.Context, key string, value []byte, ttl time.Duration) error
}

// TTLInserter is the atomic "claim a key" operation a dedupe store
// needs: a get followed by a put lets two callers both see the key
// absent. Optional beside [TTLStore]; a backend that cannot make the
// claim atomic does not implement it.
type TTLInserter interface {
	TTLStore
	// PutIfAbsentWithTTL stores value under key, expiring after ttl, only
	// if no live entry holds the key, and reports whether it did. An
	// expired entry counts as absent. When it returns false the existing
	// entry is left untouched. A ttl of zero or less stores the entry
	// already expired, as [TTLStore.PutWithTTL] does.
	PutIfAbsentWithTTL(ctx context.Context, key string, value []byte, ttl time.Duration) (inserted bool, err error)
}

// CompareAndSwapper is the atomic compare-and-swap a consumer needs to
// update a value from several processes: a get followed by a put loses
// whichever write lands first. Optional beside [TTLStore]; a backend
// that cannot make the swap atomic does not implement it.
//
// The expectation is the value bytes, not a version: every backend can
// compare bytes in one atomic step, and no backend needs a column or
// field beyond the value to do it. Equal bytes written twice compare
// equal (the ABA case); a caller that must tell them apart puts a
// counter or nonce in the value.
type CompareAndSwapper interface {
	TTLStore
	// CompareAndSwap stores value under key, expiring after ttl (zero or
	// less: no expiry), only if the key's live entry matches the
	// expectation, and reports whether it did. The expectation mirrors
	// what Get returns: exists false expects no live entry (old is
	// ignored); exists true expects a live entry whose value equals old
	// byte for byte, where nil and empty are the same empty value. An
	// expired entry counts as absent. When it returns false nothing
	// changes.
	CompareAndSwap(ctx context.Context, key string, old []byte, exists bool, value []byte, ttl time.Duration) (swapped bool, err error)
}

// NoCeiling is the ceiling that bounds [Incrementer.Increment] by the
// int64 range alone: no result above it is representable, so nothing is
// refused, and a result past it is [ErrOverflow].
const NoCeiling int64 = math.MaxInt64

// ErrNotInteger is returned by [Incrementer.Increment] when the live
// value is not an int64 in the store's integer encoding (see
// [DecodeInt]). Nothing changes.
var ErrNotInteger = errors.New("kv: value is not a decimal int64")

// ErrOverflow is returned by [Incrementer.Increment] when the result
// would fall outside int64. Nothing changes; the value never wraps.
var ErrOverflow = errors.New("kv: increment overflows int64")

// Incrementer is the atomic bounded counter a consumer needs to keep a
// count or a budget from several processes. Optional beside
// [TTLStore]; a backend that cannot make the increment atomic does not
// implement it.
//
// A counter is an ordinary value holding the integer as canonical ASCII
// decimal ([EncodeInt]): Get reads it, Put and CompareAndSwap may write
// it.
type Incrementer interface {
	TTLStore
	// Increment adds delta to the int64 held under key and returns the
	// result with applied true. A missing or expired key counts as 0.
	// A positive delta whose result would exceed ceiling is refused:
	// nothing changes and the current value comes back with applied
	// false. A zero or negative delta is never refused; pass
	// [NoCeiling] for no bound. ttl (zero or less: no expiry) applies
	// only when the increment creates the entry; a live entry keeps its
	// expiry. A result outside int64 is [ErrOverflow], checked before
	// the ceiling; a live value that is not an integer is
	// [ErrNotInteger]. Either error changes nothing.
	Increment(ctx context.Context, key string, delta, ceiling int64, ttl time.Duration) (value int64, applied bool, err error)
}

// EncodeInt is the integer encoding every [Incrementer] stores: the
// canonical ASCII decimal of n, as strconv.FormatInt writes it.
func EncodeInt(n int64) []byte {
	return strconv.AppendInt(nil, n, 10)
}

// DecodeInt parses a value in the integer encoding: an optional '-',
// then digits without leading zeros, within int64, and nothing else.
// "-0", "+1", "007", " 1" and "" are not integers. It returns
// [ErrNotInteger] for anything else.
func DecodeInt(b []byte) (int64, error) {
	n, err := strconv.ParseInt(string(b), 10, 64)
	if err != nil || !bytes.Equal(b, EncodeInt(n)) {
		return 0, ErrNotInteger
	}
	return n, nil
}

// AddInt applies the [Incrementer] rule to cur: it returns cur+delta
// and true, or cur and false when a positive delta would pass ceiling,
// or [ErrOverflow] when the sum leaves int64. Backends that compute the
// increment outside the store share it.
func AddInt(cur, delta, ceiling int64) (int64, bool, error) {
	next := cur + delta
	if (delta > 0 && next < cur) || (delta < 0 && next > cur) {
		return 0, false, ErrOverflow
	}
	if delta > 0 && next > ceiling {
		return cur, false, nil
	}
	return next, true, nil
}
