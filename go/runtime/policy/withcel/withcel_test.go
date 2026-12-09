package withcel_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"hop.top/kit/go/runtime/policy"
	"hop.top/kit/go/runtime/policy/withcel"
)

// TestNew_ListExtension pins that the CEL list extension (flatten,
// slice, sort) is available to policy expressions built via New.
func TestNew_ListExtension(t *testing.T) {
	const topic = "kit.runtime.entity.pre_persisted"
	cases := map[string]string{
		"flatten":       `payload.nested.flatten() == [1, 2, 3, 4]`,
		"flatten depth": `[1, [2, [3, [4]]]].flatten(2) == [1, 2, 3, [4]]`,
		"slice":         `payload.nested.flatten().slice(1, 3) == [2, 3]`,
		"sort":          `[3, 1, 2].sort() == [1, 2, 3]`,
	}
	for name, when := range cases {
		t.Run(name, func(t *testing.T) {
			cfg, err := policy.ParseConfig([]byte("policies:\n" +
				"  - name: p\n" +
				"    on: " + topic + "\n" +
				"    when: '" + when + "'\n" +
				"    effect: allow\n" +
				"    otherwise: deny\n"))
			require.NoError(t, err)
			eng, err := withcel.New(cfg)
			require.NoError(t, err, "expression must compile")

			err = eng.Decide(topic, map[string]any{
				"principal": map[string]any{},
				"resource":  map[string]any{},
				"context":   map[string]any{},
				"payload": map[string]any{
					"nested": []any{[]any{int64(1), int64(2)}, []any{int64(3)}, int64(4)},
				},
			})
			assert.NoError(t, err, "expression must evaluate true")
		})
	}
}
