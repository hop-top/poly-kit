package cli_test

import (
	"bytes"
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"hop.top/kit/go/ai/toolspec"
	speccli "hop.top/kit/go/ai/toolspec/cli"
	kitcli "hop.top/kit/go/console/cli"
)

// runSpecOut registers `spec` and runs it with args, returning stdout.
func runSpecOut(t *testing.T, args ...string) string {
	t.Helper()
	r := fixtureRoot(t)
	addLeaf(r.Cmd, "list", "list things", kitcli.SideEffectRead, kitcli.IdempotencyYes)
	require.NoError(t, speccli.RegisterSpecCommand(r, "0.1"))

	var outBuf, errBuf bytes.Buffer
	r.Cmd.SetOut(&outBuf)
	r.Cmd.SetErr(&errBuf)
	r.Cmd.SetArgs(append([]string{"spec"}, args...))
	r.WrapRunE()
	require.NoError(t, r.Cmd.Execute(), "stderr=%q", errBuf.String())
	return outBuf.String()
}

// TestSpecCommand_KitOwnsSchemaVersion pins that the manifest label
// is kit's, not the adopter's or the harness's: every run, the full
// manifest and the --version probe alike, answers the latest version
// whatever KIT_TOOLSPEC_SCHEMA holds and whatever (ignored, deprecated)
// version the adopter passes to RegisterSpecCommand ("0.1" here).
func TestSpecCommand_KitOwnsSchemaVersion(t *testing.T) {
	for _, env := range []string{"", "1.0", "1.1", "1.2", "0.9", "9.9", "garbage"} {
		t.Run("env="+env, func(t *testing.T) {
			t.Setenv("KIT_TOOLSPEC_SCHEMA", env)

			var m toolspec.Manifest
			require.NoError(t, json.Unmarshal([]byte(runSpecOut(t, "--format=json")), &m))
			assert.Equal(t, toolspec.LatestSchemaVersion, m.SchemaVersion)

			var v struct {
				SchemaVersion string `json:"schema_version"`
			}
			require.NoError(t, json.Unmarshal([]byte(runSpecOut(t, "--version")), &v))
			assert.Equal(t, toolspec.LatestSchemaVersion, v.SchemaVersion)
		})
	}
}

// TestEmitManifest_CarriesLatest pins the in-process builders to the
// same kit-owned label whatever (ignored, deprecated) version is passed.
func TestEmitManifest_CarriesLatest(t *testing.T) {
	r := fixtureRoot(t)
	assert.Equal(t, toolspec.LatestSchemaVersion, speccli.EmitManifest(r, "0.1").SchemaVersion)
	assert.Equal(t, toolspec.LatestSchemaVersion, speccli.BuildManifest(r, "0.1", true).SchemaVersion)
	assert.Equal(t, toolspec.LatestSchemaVersion, speccli.BuildManifest(nil, "0.1", false).SchemaVersion)
}
