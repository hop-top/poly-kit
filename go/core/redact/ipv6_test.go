package redact_test

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
	"hop.top/kit/go/core/redact"
)

// The redact-v1 vectors that run the ipv6 rule alone (so the ipv4 rule
// cannot fill in a dotted tail) carry it inline. Each inline copy must
// be the embedded rule verbatim, or those vectors would pin a pattern
// the corpus no longer ships.
func TestIPv6InlineVectorsCarryEmbeddedRule(t *testing.T) {
	p, err := redact.EmbeddedPolicy()
	require.NoError(t, err)
	var want *redact.RuleSpec
	for i := range p.Rules {
		if p.Rules[i].ID == "ipv6" {
			want = &p.Rules[i]
		}
	}
	require.NotNil(t, want, "embedded policy must carry an ipv6 rule")

	var f confFile
	strictDecode(t, filepath.Join(redactConfDir, "vectors.json"), &f)
	n := 0
	for _, v := range f.Vectors {
		for _, r := range v.Rules {
			if r.ID != "ipv6" {
				continue
			}
			n++
			require.Equal(t, want.Regex, r.Regex, "vector %q: inline ipv6 regex", v.Name)
			require.Equal(t, want.Replacement, r.Replacement, "vector %q: inline ipv6 replacement", v.Name)
		}
	}
	require.NotZero(t, n, "vectors.json must run the ipv6 rule alone")
}
