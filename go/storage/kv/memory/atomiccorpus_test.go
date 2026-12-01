package memory_test

import (
	"testing"

	"hop.top/kit/go/storage/kv/internal/atomiccorpus"
	"hop.top/kit/go/storage/kv/memory"
)

// TestAtomicCorpus replays contracts/kv-v1/atomic.json: compare-and-swap
// and bounded increment as every port must behave.
func TestAtomicCorpus(t *testing.T) {
	atomiccorpus.Run(t, func(t *testing.T) atomiccorpus.Store {
		t.Helper()
		return memory.New()
	})
}
