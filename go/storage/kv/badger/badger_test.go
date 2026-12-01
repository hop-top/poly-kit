package badger_test

import (
	"context"
	"fmt"
	"math"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"hop.top/kit/go/storage/kv"
	"hop.top/kit/go/storage/kv/badger"
)

func newStore(t *testing.T) *badger.Store {
	t.Helper()
	s, err := badger.New(t.TempDir())
	require.NoError(t, err)
	t.Cleanup(func() { s.Close() })
	return s
}

func TestPutGetRoundtrip(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()

	require.NoError(t, s.Put(ctx, "k1", []byte("v1")))
	val, ok, err := s.Get(ctx, "k1")
	require.NoError(t, err)
	assert.True(t, ok)
	assert.Equal(t, []byte("v1"), val)
}

func TestGetMissing(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()

	val, ok, err := s.Get(ctx, "missing")
	require.NoError(t, err)
	assert.False(t, ok)
	assert.Nil(t, val)
}

func TestDelete(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()

	require.NoError(t, s.Put(ctx, "k1", []byte("v1")))
	require.NoError(t, s.Delete(ctx, "k1"))

	_, ok, err := s.Get(ctx, "k1")
	require.NoError(t, err)
	assert.False(t, ok)
}

func TestListPrefix(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()

	require.NoError(t, s.Put(ctx, "app/a", []byte("1")))
	require.NoError(t, s.Put(ctx, "app/b", []byte("2")))
	require.NoError(t, s.Put(ctx, "other/c", []byte("3")))

	keys, err := s.List(ctx, "app/")
	require.NoError(t, err)
	assert.ElementsMatch(t, []string{"app/a", "app/b"}, keys)
}

// The two sides of a TTL assertion need opposite budgets. "Still live"
// must hold however long the runner stalls between the write and the
// read, so it gets a TTL no CI box will sleep through; "expired" only
// needs the sleep to exceed the TTL, so it gets a tiny one. Badger
// stores expiry at second granularity and treats expires_at <= now as
// expired, so a millisecond TTL is gone as soon as the sleep returns.
const (
	liveTTL   = 60 * time.Second
	dyingTTL  = time.Millisecond
	pastDying = 10 * time.Millisecond
)

func TestPutWithTTL(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()

	require.NoError(t, s.PutWithTTL(ctx, "ttl-key", []byte("val"), liveTTL))

	val, ok, err := s.Get(ctx, "ttl-key")
	require.NoError(t, err)
	assert.True(t, ok)
	assert.Equal(t, []byte("val"), val)

	require.NoError(t, s.PutWithTTL(ctx, "ttl-key", []byte("val"), dyingTTL))
	time.Sleep(pastDying)

	_, ok, err = s.Get(ctx, "ttl-key")
	require.NoError(t, err)
	assert.False(t, ok, "expected key to expire after TTL")
}

// A ttl of zero or less stores the entry already expired, as sqlite
// does, the most negative included: badger keeps expiry as unsigned
// Unix seconds, where an expiry before 1970 would wrap into the future.
func TestNonPositiveTTLStoresExpired(t *testing.T) {
	ctx := context.Background()
	for _, ttl := range []time.Duration{0, -time.Millisecond, time.Duration(math.MinInt64)} {
		s := newStore(t)
		require.NoError(t, s.Put(ctx, "k", []byte("live")))
		require.NoError(t, s.PutWithTTL(ctx, "k", []byte("v"), ttl))
		_, ok, err := s.Get(ctx, "k")
		require.NoError(t, err)
		assert.False(t, ok, "ttl %v: PutWithTTL entry must read as absent", ttl)

		inserted, err := s.PutIfAbsentWithTTL(ctx, "c", []byte("v"), ttl)
		require.NoError(t, err)
		assert.True(t, inserted, "ttl %v", ttl)
		_, ok, err = s.Get(ctx, "c")
		require.NoError(t, err)
		assert.False(t, ok, "ttl %v: PutIfAbsentWithTTL entry must read as absent", ttl)
	}
}

func TestConcurrentAccess(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()

	var wg sync.WaitGroup
	for i := range 20 {
		wg.Add(1)
		go func(n int) {
			defer wg.Done()
			key := fmt.Sprintf("key-%d", n)
			_ = s.Put(ctx, key, []byte("val"))
			_, _, _ = s.Get(ctx, key)
		}(i)
	}
	wg.Wait()
}

var _ kv.TTLInserter = (*badger.Store)(nil)

func TestPutIfAbsentWithTTL(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()

	ok, err := s.PutIfAbsentWithTTL(ctx, "once", []byte("first"), liveTTL)
	require.NoError(t, err)
	assert.True(t, ok)
	ok, err = s.PutIfAbsentWithTTL(ctx, "once", []byte("second"), liveTTL)
	require.NoError(t, err)
	assert.False(t, ok)
	val, found, err := s.Get(ctx, "once")
	require.NoError(t, err)
	assert.True(t, found)
	assert.Equal(t, []byte("first"), val)

	ok, err = s.PutIfAbsentWithTTL(ctx, "dying", []byte("a"), dyingTTL)
	require.NoError(t, err)
	require.True(t, ok)
	time.Sleep(pastDying)
	ok, err = s.PutIfAbsentWithTTL(ctx, "dying", []byte("b"), liveTTL)
	require.NoError(t, err)
	assert.True(t, ok)
}

func TestPutIfAbsentWithTTLOneWinner(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()
	var wg sync.WaitGroup
	var wins atomic.Int32
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			ok, err := s.PutIfAbsentWithTTL(ctx, "race", []byte("v"), liveTTL)
			assert.NoError(t, err)
			if ok {
				wins.Add(1)
			}
		}()
	}
	wg.Wait()
	assert.EqualValues(t, 1, wins.Load())
}
