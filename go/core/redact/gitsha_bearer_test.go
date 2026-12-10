package redact_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

// A bare 40-hex string is a git object id far more often than a
// Sourcegraph token; only the prefixed form is a finding.
func TestSourcegraph_BareHexIsNotAToken(t *testing.T) {
	r := cardRedactor(t)
	sha := "0a1b2c3d4e5f60718293a4b5c6d7e8f9a0b1c2d3"
	for _, in := range []string{
		sha,
		"commit " + sha,
		"https://github.com/hop-top/kit/commit/" + sha,
		// the keyword gate opens when the text names the vendor
		"https://github.com/sourcegraph/sourcegraph/commit/" + sha,
		"sourcegraph rev " + sha + "\n",
		"git checkout " + sha + "\n",
		`"sha":"` + sha + `"`,
	} {
		assert.Equal(t, in, r.Apply(in), in)
	}
}

func TestSourcegraph_PrefixedFormStillRedacted(t *testing.T) {
	r := cardRedactor(t)
	hex := "0a1b2c3d4e5f60718293a4b5c6d7e8f9a0b1c2d3"
	for _, tok := range []string{
		"sgp_" + hex,
		"sgp_0a1b2c3d4e5f6071_" + hex,
		"sgp_local_" + hex,
	} {
		out := r.Apply("token " + tok + " end")
		assert.NotContains(t, out, hex, tok)
		assert.Contains(t, out, "***REDACTED***", tok)
	}
}

// An Authorization header carries its credential outside a curl line.
func TestAuthorizationBearerHeader(t *testing.T) {
	r := cardRedactor(t)
	tok := "q7Vx2LmK9pTz4RwBn8Yc"
	for _, in := range []string{
		"Authorization: Bearer " + tok,
		"authorization:bearer " + tok,
		"> Authorization: Bearer " + tok + "\r\n> Accept: */*",
		`{"Authorization": "Bearer ` + tok + `"}`,
		`headers = {'Authorization': 'Bearer ` + tok + `'}`,
		"Authorization=Bearer " + tok,
	} {
		out := r.Apply(in)
		assert.NotContains(t, out, tok, in)
		assert.True(t, strings.Contains(out, "***REDACTED***"), in)
	}
	// Scheme and header name stay readable.
	assert.Equal(t, "Authorization: Bearer ***REDACTED***", r.Apply("Authorization: Bearer "+tok))
}

func TestAuthorizationBearerHeader_NoTokenNoMatch(t *testing.T) {
	r := cardRedactor(t)
	for _, in := range []string{
		"Authorization: Bearer",
		"Authorization: Bearer ${TOKEN}",
		"Authorization: Bearer <token>",
		"Authorization: Bearer token",
		"Authorization: Basic",
		"Send an Authorization header with a Bearer scheme.",
	} {
		assert.Equal(t, in, r.Apply(in), in)
	}
}
