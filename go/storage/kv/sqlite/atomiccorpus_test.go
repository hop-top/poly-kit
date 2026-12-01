package sqlite_test

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"hop.top/kit/go/storage/kv/internal/atomiccorpus"
	"hop.top/kit/go/storage/kv/sqlite"
)

// TestAtomicCorpus replays contracts/kv-v1/atomic.json: compare-and-swap
// and bounded increment as every port must behave.
func TestAtomicCorpus(t *testing.T) {
	atomiccorpus.Run(t, func(t *testing.T) atomiccorpus.Store {
		t.Helper()
		s, err := sqlite.New(filepath.Join(t.TempDir(), "atomic.db"))
		require.NoError(t, err)
		t.Cleanup(func() { s.Close() })
		return s
	})
}
