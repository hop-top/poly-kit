package toolspec_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"hop.top/kit/go/ai/toolspec"
)

func TestLatestSchemaVersion(t *testing.T) {
	assert.Equal(t, "1.2", toolspec.LatestSchemaVersion)
}

func TestKnownSchemaVersion(t *testing.T) {
	for _, v := range []string{"1.0", "1.1", "1.2", toolspec.LatestSchemaVersion} {
		assert.True(t, toolspec.KnownSchemaVersion(v), v)
	}
	// An adopter's own API version, a three-part semver, a label from
	// the future, and malformed values are all unknown.
	for _, v := range []string{"", "0.1", "1.0.0", "1.3", "2.0", "1", "v1.2", " 1.2", "1.2 ", "garbage"} {
		assert.False(t, toolspec.KnownSchemaVersion(v), "%q", v)
	}
}
