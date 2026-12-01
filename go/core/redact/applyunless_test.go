package redact_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"hop.top/kit/go/core/redact"
)

// A rule for [a-z]{6} values after "k=", whose allowlist exempts any
// all-letter secret, except in redaction after the prefix "lo=".
func unlessRule(unless string) redact.RuleSpec {
	return redact.RuleSpec{
		ID: "u", Regex: `[a-z]+=([a-z]{6})`, SecretGroup: 1,
		Allowlists: []redact.AllowlistSpec{{Regexes: []string{`^[a-z]+$`}, ApplyUnless: unless}},
	}
}

func unlessRedactor(t *testing.T, unless string) *redact.Redactor {
	t.Helper()
	r, err := redact.NewFromPolicy(redact.Policy{Rules: []redact.RuleSpec{unlessRule(unless)}})
	require.NoError(t, err)
	_, err = r.SetReplacement(redact.Tag)
	require.NoError(t, err)
	return r
}

func TestApplyUnless_RejectedWhenInvalid(t *testing.T) {
	_, err := redact.CompileRule(unlessRule(`(`))
	require.Error(t, err)
	_, err = redact.NewFromPolicy(redact.Policy{Rules: []redact.RuleSpec{unlessRule(`[`)}})
	require.Error(t, err)
	_, err = redact.CompileRule(unlessRule(`^lo=`))
	require.NoError(t, err)
}

// The allowlist still exempts everywhere in Scan and in Apply outside
// the prefix; inside it, Apply redacts.
func TestApplyUnless_SkipsTheAllowlistInRedactionOnly(t *testing.T) {
	r := unlessRedactor(t, `^lo=`)
	assert.Equal(t, "lo=<u>", r.Apply("lo=abcdef"))
	assert.Len(t, r.Spans("lo=abcdef"), 1)
	assert.Empty(t, r.Scan("lo=abcdef"), "Scan keeps the allowlist")
	assert.Equal(t, "hi=abcdef", r.Apply("hi=abcdef"))
	assert.Equal(t, []byte("hi=abcdef"), r.ApplyBytes([]byte("hi=abcdef")))
	assert.Equal(t, []byte("lo=<u>"), r.ApplyBytes([]byte("lo=abcdef")))
}

// The regex is tried on the text before the secret, not on the secret.
func TestApplyUnless_PrefixOnly(t *testing.T) {
	r := unlessRedactor(t, `abc`)
	assert.Equal(t, "hi=abcdef", r.Apply("hi=abcdef"), "the value holds abc, the prefix hi= does not")
	assert.Equal(t, "abc=<u>", r.Apply("abc=ghijkl"))
}

func TestApplyUnless_RoundTrips(t *testing.T) {
	p := redact.Policy{Rules: []redact.RuleSpec{unlessRule(`^lo=`)}}
	r, err := redact.NewFromPolicy(p)
	require.NoError(t, err)
	assert.Equal(t, `^lo=`, r.Policy().Rules[0].Allowlists[0].ApplyUnless)
}
