package scope_test

import (
	"bytes"
	"encoding/json"
	"testing"

	"github.com/spf13/viper"
	"github.com/stretchr/testify/require"

	kitcli "hop.top/kit/go/console/cli"
	scopecmd "hop.top/kit/go/console/cli/scope"
	scopepkg "hop.top/kit/go/core/scope"
)

// TestShow_FormatFlagUnderKitRoot guards the --format flag reaching a
// subcommand that is mounted under a real kit root. The flag is bound
// to the root's viper, so a command reading the global viper alone
// would silently render the table.
func TestShow_FormatFlagUnderKitRoot(t *testing.T) {
	viper.Reset()
	t.Cleanup(viper.Reset)
	t.Setenv("HOME", t.TempDir())
	restore := scopepkg.SetDefault(scopepkg.New().Allow("/tmp/x/**"))
	t.Cleanup(restore)

	root := kitcli.New(kitcli.Config{
		Name:            "tool",
		Version:         "0.0.0",
		DisableValidate: true,
	})
	root.Cmd.AddCommand(scopecmd.Cmd())

	var buf bytes.Buffer
	root.Cmd.SetOut(&buf)
	root.Cmd.SetErr(&bytes.Buffer{})
	root.Cmd.SetArgs([]string{"scope", "show", "--format", "json"})
	require.NoError(t, root.Cmd.Execute())

	var doc struct {
		Mode  string `json:"mode"`
		Rules []any  `json:"rules"`
	}
	require.NoError(t, json.Unmarshal(buf.Bytes(), &doc), "stdout: %q", buf.String())
	require.NotEmpty(t, doc.Rules)
}
