package redact_test

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"hop.top/kit/go/core/redact"
)

// A rule whose floor is 3 and whose "lo=" prefix lowers it to 2, for
// the value [a-h]{8}.
func entropyRule(ov ...redact.EntropyOverride) redact.RuleSpec {
	return redact.RuleSpec{
		ID: "e", Regex: `[a-z]+=([a-h]{8})`, SecretGroup: 1, Entropy: 3,
		ApplyEntropy: ov,
	}
}

func TestApplyEntropy_RejectedWhenInvalid(t *testing.T) {
	ok := redact.EntropyOverride{Regex: `^lo=`, Entropy: 2}
	for name, mod := range map[string]func(*redact.RuleSpec){
		"entry at the rule floor":    func(s *redact.RuleSpec) { s.ApplyEntropy[0].Entropy = 3 },
		"entry above the rule floor": func(s *redact.RuleSpec) { s.ApplyEntropy[0].Entropy = 3.5 },
		"negative entry":             func(s *redact.RuleSpec) { s.ApplyEntropy[0].Entropy = -0.5 },
		"no rule floor":              func(s *redact.RuleSpec) { s.Entropy = 0 },
		"no secret group":            func(s *redact.RuleSpec) { s.SecretGroup = 0 },
		"bad regex":                  func(s *redact.RuleSpec) { s.ApplyEntropy[0].Regex = `(` },
		"distinctive rule":           func(s *redact.RuleSpec) { s.Regex = `lok_([a-h]{8})` },
		"second entry out of range": func(s *redact.RuleSpec) {
			s.ApplyEntropy = append(s.ApplyEntropy, redact.EntropyOverride{Regex: `x`, Entropy: 9})
		},
		"second entry has a bad regex": func(s *redact.RuleSpec) {
			s.ApplyEntropy = append(s.ApplyEntropy, redact.EntropyOverride{Regex: `[`, Entropy: 1})
		},
	} {
		t.Run(name, func(t *testing.T) {
			s := entropyRule(ok)
			mod(&s)
			_, err := redact.CompileRule(s)
			require.Error(t, err)
			_, err = redact.NewFromPolicy(redact.Policy{Rules: []redact.RuleSpec{s}})
			require.Error(t, err)
		})
	}
	_, err := redact.CompileRule(entropyRule(ok, redact.EntropyOverride{Regex: `x`, Entropy: 0}))
	require.NoError(t, err)
}

func entropyRedactor(t *testing.T, ov ...redact.EntropyOverride) *redact.Redactor {
	t.Helper()
	r, err := redact.NewFromPolicy(redact.Policy{Rules: []redact.RuleSpec{entropyRule(ov...)}})
	require.NoError(t, err)
	return r
}

func TestApplyEntropy_ApplyOnlyScanKeepsTheFloor(t *testing.T) {
	r := entropyRedactor(t, redact.EntropyOverride{Regex: `^lo=`, Entropy: 2})
	in := "lo=aabbcdef" // entropy 2.5
	assert.Equal(t, "lo=***REDACTED***", r.Apply(in))
	assert.Equal(t, "lo=***REDACTED***", string(r.ApplyBytes([]byte(in))))
	assert.Len(t, r.Spans(in), 1)
	assert.Empty(t, r.Scan(in))
}

func TestApplyEntropy_FirstMatchingEntryDecides(t *testing.T) {
	r := entropyRedactor(t,
		redact.EntropyOverride{Regex: `^lo=`, Entropy: 2.7},
		redact.EntropyOverride{Regex: `^lo`, Entropy: 1},
	)
	assert.Equal(t, "lo=aabbcdef", r.Apply("lo=aabbcdef"), "2.5 is under the first entry's 2.7")
	r = entropyRedactor(t,
		redact.EntropyOverride{Regex: `^hi=`, Entropy: 2.7},
		redact.EntropyOverride{Regex: `^lo`, Entropy: 1},
	)
	assert.Equal(t, "lo=***REDACTED***", r.Apply("lo=aabbcdef"), "the second entry matches")
}

func TestApplyEntropy_ZeroFloorDropsNothing(t *testing.T) {
	r := entropyRedactor(t, redact.EntropyOverride{Regex: `^lo=`, Entropy: 0})
	assert.Equal(t, "lo=***REDACTED***", r.Apply("lo=aaaaaaaa"), "entropy 0 too")
	assert.Equal(t, "hi=aaaaaaaa", r.Apply("hi=aaaaaaaa"))
}

func TestApplyEntropy_PolicyRoundTrip(t *testing.T) {
	s := entropyRule(redact.EntropyOverride{Regex: `^lo=`, Entropy: 0})
	b, err := json.Marshal(s)
	require.NoError(t, err)
	assert.Contains(t, string(b), `"apply_entropy":[{"regex":"^lo=","entropy":0}]`)
	r := entropyRedactor(t, s.ApplyEntropy...)
	spec := r.Policy().Rules[0]
	require.Len(t, spec.ApplyEntropy, 1)
	spec.ApplyEntropy[0].Entropy = 1
	assert.Equal(t, 0.0, r.Policy().Rules[0].ApplyEntropy[0].Entropy, "Policy returns copies")
}
