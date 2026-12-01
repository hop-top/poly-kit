// Package atomiccorpus replays contracts/kv-v1/atomic.json against any
// store that is both a kv.CompareAndSwapper and a kv.Incrementer, so the
// memory and sqlite backends share one definition of compare-and-swap
// and bounded increment with every port.
package atomiccorpus

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"hop.top/kit/go/storage/kv"
)

// Store is what the corpus exercises.
type Store interface {
	kv.CompareAndSwapper
	kv.Incrementer
}

type step struct {
	Op          string  `json:"op"`
	KeyHex      string  `json:"key_hex"`
	ValueHex    *string `json:"value_hex"`
	ExpectedHex *string `json:"expected_hex"`
	TTLMs       int64   `json:"ttl_ms"`
	TTLNs       int64   `json:"ttl_ns"`
	Swapped     bool    `json:"swapped"`
	Delta       string  `json:"delta"`
	Ceiling     *string `json:"ceiling"`
	Applied     bool    `json:"applied"`
	Value       string  `json:"value"`
	Error       string  `json:"error"`
	Ms          int64   `json:"ms"`
}

type scenario struct {
	Name  string `json:"name"`
	Steps []step `json:"steps"`
}

type corpus struct {
	Version   string     `json:"version"`
	Scenarios []scenario `json:"scenarios"`
}

func load(t *testing.T) corpus {
	t.Helper()
	dir, err := os.Getwd()
	require.NoError(t, err)
	for range 10 {
		p := filepath.Join(dir, "contracts", "kv-v1", "atomic.json")
		if raw, err := os.ReadFile(p); err == nil {
			var c corpus
			require.NoError(t, json.Unmarshal(raw, &c))
			require.Equal(t, "v1", c.Version)
			require.NotEmpty(t, c.Scenarios)
			return c
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}
	t.Fatal("contracts/kv-v1/atomic.json: not found walking up from working directory")
	return corpus{}
}

func unhex(t *testing.T, s string) []byte {
	t.Helper()
	b, err := hex.DecodeString(s)
	require.NoError(t, err)
	return b
}

func int64Of(t *testing.T, s string) int64 {
	t.Helper()
	n, err := strconv.ParseInt(s, 10, 64)
	require.NoError(t, err)
	return n
}

var errorKinds = map[string]error{
	"not_integer": kv.ErrNotInteger,
	"overflow":    kv.ErrOverflow,
}

// Run replays every scenario, each against a fresh store from open.
func Run(t *testing.T, open func(t *testing.T) Store) {
	t.Helper()
	ctx := context.Background()
	for _, sc := range load(t).Scenarios {
		t.Run(sc.Name, func(t *testing.T) {
			s := open(t)
			for i, st := range sc.Steps {
				key := string(unhex(t, st.KeyHex))
				ttl := time.Duration(st.TTLMs)*time.Millisecond + time.Duration(st.TTLNs)
				switch st.Op {
				case "cas":
					var old []byte
					if st.ExpectedHex != nil {
						old = unhex(t, *st.ExpectedHex)
					}
					got, err := s.CompareAndSwap(ctx, key, old, st.ExpectedHex != nil,
						unhex(t, *st.ValueHex), ttl)
					require.NoError(t, err, "step %d", i)
					assert.Equal(t, st.Swapped, got, "step %d swapped", i)
				case "incr":
					ceiling := kv.NoCeiling
					if st.Ceiling != nil {
						ceiling = int64Of(t, *st.Ceiling)
					}
					val, applied, err := s.Increment(ctx, key, int64Of(t, st.Delta), ceiling, ttl)
					if st.Error != "" {
						want, ok := errorKinds[st.Error]
						require.True(t, ok, "step %d: unknown error kind %q", i, st.Error)
						assert.ErrorIs(t, err, want, "step %d", i)
						continue
					}
					require.NoError(t, err, "step %d", i)
					assert.Equal(t, st.Applied, applied, "step %d applied", i)
					assert.Equal(t, int64Of(t, st.Value), val, "step %d value", i)
				case "put":
					require.NoError(t, s.Put(ctx, key, unhex(t, *st.ValueHex)), "step %d", i)
				case "sleep_ms":
					time.Sleep(time.Duration(st.Ms) * time.Millisecond)
				case "get":
					val, ok, err := s.Get(ctx, key)
					require.NoError(t, err, "step %d", i)
					if st.ValueHex == nil {
						assert.False(t, ok, "step %d: want absent", i)
						continue
					}
					require.True(t, ok, "step %d: want present", i)
					assert.True(t, bytes.Equal(unhex(t, *st.ValueHex), val),
						"step %d value: got %q", i, val)
				default:
					t.Fatalf("step %d: unknown op %q", i, st.Op)
				}
			}
		})
	}
}
