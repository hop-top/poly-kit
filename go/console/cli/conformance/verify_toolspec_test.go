package conformance_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/spf13/viper"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"hop.top/kit/go/console/cli/conformance"
	"hop.top/kit/go/console/output"
)

func runVerifyToolspec(t *testing.T, args ...string) (stdout *bytes.Buffer, err error) {
	t.Helper()
	root := conformance.Cmd()
	output.RegisterFlags(root, viper.New())
	root.SetArgs(append([]string{"verify-toolspec"}, args...))
	stdout = &bytes.Buffer{}
	root.SetOut(stdout)
	root.SetErr(&bytes.Buffer{})
	err = root.Execute()
	return
}

func manifestFile(t *testing.T, tool, schema string, paths ...[]string) string {
	t.Helper()
	cmds := make([]map[string]any, 0, len(paths))
	for _, p := range paths {
		cmds = append(cmds, map[string]any{"path": p})
	}
	b, err := json.Marshal(map[string]any{
		"tool": tool, "version": "1.2.3", "schema_version": schema, "commands": cmds,
	})
	require.NoError(t, err)
	p := filepath.Join(t.TempDir(), "spec.json")
	require.NoError(t, os.WriteFile(p, b, 0o644))
	return p
}

func TestVerifyToolspecClean(t *testing.T) {
	p := manifestFile(t, "mytool", "1.2", []string{"mytool", "list"}, []string{"mytool", "spec"})
	stdout, err := runVerifyToolspec(t, "--toolspec", p)
	require.NoError(t, err)
	assert.Contains(t, stdout.String(), "0 findings")
}

func TestVerifyToolspecKitOwnToolspecIsAllowed(t *testing.T) {
	// `kit toolspec` is the bootstrap anchor kit itself serves.
	p := manifestFile(t, "kit", "1.2", []string{"kit", "toolspec"})
	_, err := runVerifyToolspec(t, "--toolspec", p)
	require.NoError(t, err)
}

func TestVerifyToolspecUnknownSchemaVersionFails(t *testing.T) {
	for _, v := range []string{"0.1", "1.0.0", "", "2.0", "1.3"} {
		t.Run(v, func(t *testing.T) {
			p := manifestFile(t, "mytool", v, []string{"mytool", "list"})
			stdout, err := runVerifyToolspec(t, "--toolspec", p, "--format=json")
			require.Error(t, err)
			assert.True(t, errors.Is(err, conformance.ErrLeakDetected), "got %v", err)
			assert.Contains(t, stdout.String(), "unknown-schema-version")
		})
	}
}

func TestVerifyToolspecOwnToolspecCommandFails(t *testing.T) {
	p := manifestFile(t, "aps", "1.2", []string{"aps", "toolspec"}, []string{"aps", "toolspec", "policy"})
	stdout, err := runVerifyToolspec(t, "--toolspec", p, "--format=json")
	require.Error(t, err)
	assert.True(t, errors.Is(err, conformance.ErrLeakDetected), "got %v", err)
	var got struct {
		Findings []struct {
			Rule string `json:"rule"`
		} `json:"findings"`
	}
	require.NoError(t, json.NewDecoder(stdout).Decode(&got))
	require.Len(t, got.Findings, 1, "one finding per tool, not per subcommand")
	assert.Equal(t, "own-toolspec-command", got.Findings[0].Rule)
}

func TestVerifyToolspecBadInput(t *testing.T) {
	_, err := runVerifyToolspec(t)
	require.Error(t, err)
	assert.True(t, errors.Is(err, conformance.ErrUsage), "got %v", err)

	_, err = runVerifyToolspec(t, "--toolspec", filepath.Join(t.TempDir(), "missing.json"))
	require.Error(t, err)
	assert.True(t, errors.Is(err, conformance.ErrIO), "got %v", err)

	bad := filepath.Join(t.TempDir(), "bad.json")
	require.NoError(t, os.WriteFile(bad, []byte("{not json"), 0o644))
	_, err = runVerifyToolspec(t, "--toolspec", bad)
	require.Error(t, err)
	assert.True(t, errors.Is(err, conformance.ErrConfig), "got %v", err)
}
