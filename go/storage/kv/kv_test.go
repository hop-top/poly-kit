package kv_test

import (
	"math"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"hop.top/kit/go/storage/kv"
	"hop.top/kit/go/storage/kv/badger"
	"hop.top/kit/go/storage/kv/etcd"
	"hop.top/kit/go/storage/kv/sqlite"
	"hop.top/kit/go/storage/kv/tidb"
)

// Compile-time interface assertions.
var (
	_ kv.Store    = (*sqlite.Store)(nil)
	_ kv.TTLStore = (*sqlite.Store)(nil)
	_ kv.Store    = (*badger.Store)(nil)
	_ kv.TTLStore = (*badger.Store)(nil)
	_ kv.Store    = (*etcd.Store)(nil)
	_ kv.Store    = (*tidb.Store)(nil)

	_ kv.CompareAndSwapper = (*sqlite.Store)(nil)
	_ kv.Incrementer       = (*sqlite.Store)(nil)
)

func TestIntEncodingRoundTrips(t *testing.T) {
	for _, n := range []int64{0, 1, -1, 42, -42, math.MaxInt64, math.MinInt64} {
		b := kv.EncodeInt(n)
		got, err := kv.DecodeInt(b)
		require.NoError(t, err, "%s", b)
		assert.Equal(t, n, got)
	}
	assert.Equal(t, "-9223372036854775808", string(kv.EncodeInt(math.MinInt64)))
}

func TestDecodeIntRefusesNonCanonical(t *testing.T) {
	for _, s := range []string{"", "-", "abc", "007", "+1", " 1", "1 ", "-0", "1.5", "1e3", "0x10",
		"9223372036854775808", "-9223372036854775809", "١"} {
		_, err := kv.DecodeInt([]byte(s))
		assert.ErrorIs(t, err, kv.ErrNotInteger, "%q", s)
	}
}

func TestAddInt(t *testing.T) {
	cases := []struct {
		name                string
		cur, delta, ceiling int64
		want                int64
		applied             bool
		err                 error
	}{
		{"plain", 1, 2, kv.NoCeiling, 3, true, nil},
		{"negative", 1, -3, kv.NoCeiling, -2, true, nil},
		{"reaches ceiling", 8, 2, 10, 10, true, nil},
		{"passes ceiling", 9, 2, 10, 9, false, nil},
		{"decrement above ceiling", 15, -1, 10, 14, true, nil},
		{"zero above ceiling", 15, 0, 10, 15, true, nil},
		{"max", math.MaxInt64 - 1, 1, kv.NoCeiling, math.MaxInt64, true, nil},
		{"overflow", math.MaxInt64, 1, kv.NoCeiling, 0, false, kv.ErrOverflow},
		{"overflow beats ceiling", math.MaxInt64, 1, 10, 0, false, kv.ErrOverflow},
		{"underflow", math.MinInt64, -1, kv.NoCeiling, 0, false, kv.ErrOverflow},
		{"min plus max", math.MinInt64, math.MaxInt64, kv.NoCeiling, -1, true, nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, applied, err := kv.AddInt(c.cur, c.delta, c.ceiling)
			if c.err != nil {
				assert.ErrorIs(t, err, c.err)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, c.want, got)
			assert.Equal(t, c.applied, applied)
		})
	}
}
