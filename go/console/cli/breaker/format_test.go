package breaker_test

import (
	"bytes"
	"encoding/json"
	"testing"

	"github.com/spf13/viper"
	"github.com/stretchr/testify/require"

	kitcli "hop.top/kit/go/console/cli"
	bcmd "hop.top/kit/go/console/cli/breaker"
	bpkg "hop.top/kit/go/core/breaker"
)

// runUnderRoot runs the breaker tree under a kit root, where --format
// is bound to the root's viper rather than the global one.
func runUnderRoot(t *testing.T, args ...string) string {
	t.Helper()
	viper.Reset()
	t.Cleanup(viper.Reset)
	root := kitcli.New(kitcli.Config{Name: "tool", Version: "0.0.0", DisableValidate: true})
	root.Cmd.AddCommand(bcmd.Cmd())
	var buf bytes.Buffer
	root.Cmd.SetOut(&buf)
	root.Cmd.SetErr(&bytes.Buffer{})
	root.Cmd.SetArgs(append([]string{"breaker"}, args...))
	require.NoError(t, root.Cmd.Execute())
	return buf.String()
}

func TestShow_FormatJSONUnderKitRoot(t *testing.T) {
	const name = "fmt-show-test"
	t.Cleanup(func() { bpkg.Unregister(name) })
	bpkg.New(name)

	var doc map[string]any
	out := runUnderRoot(t, "show", name, "--format", "json")
	require.NoError(t, json.Unmarshal([]byte(out), &doc), "stdout: %q", out)
	require.Equal(t, name, doc["name"])
}

func TestReset_FormatJSON(t *testing.T) {
	const name = "fmt-reset-test"
	t.Cleanup(func() { bpkg.Unregister(name) })
	b := bpkg.New(name)
	b.Trip("test")

	var doc map[string]any
	out := runUnderRoot(t, "reset", name, "--format", "json")
	require.NoError(t, json.Unmarshal([]byte(out), &doc), "stdout: %q", out)
	require.Equal(t, name, doc["name"])
	require.Equal(t, "closed", doc["state"])
	require.Equal(t, "reset", doc["action"])
}

func TestReset_AllFormatJSON(t *testing.T) {
	const name = "fmt-reset-all-test"
	t.Cleanup(func() { bpkg.Unregister(name) })
	bpkg.New(name).Trip("test")

	var docs []map[string]any
	out := runUnderRoot(t, "reset", "--all", "--yes", "--format", "json")
	require.NoError(t, json.Unmarshal([]byte(out), &docs), "stdout: %q", out)
	found := false
	for _, d := range docs {
		if d["name"] == name {
			found = true
			require.Equal(t, "reset", d["action"])
		}
	}
	require.True(t, found, "docs: %v", docs)
}
