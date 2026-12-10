package upgrade

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/spf13/cobra"
	"github.com/spf13/viper"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"

	"hop.top/kit/go/console/output"
)

func upgradeCmd(c *Checker, opts CLIOptions) (*cobra.Command, *bytes.Buffer, *bytes.Buffer) {
	v := viper.New()
	cmd := &cobra.Command{
		Use: "upgrade",
		RunE: func(cmd *cobra.Command, _ []string) error {
			return RenderCLI(cmd, v, c, opts)
		},
	}
	output.RegisterFlags(cmd, v)
	var stdout, stderr bytes.Buffer
	cmd.SetOut(&stdout)
	cmd.SetErr(&stderr)
	return cmd, &stdout, &stderr
}

func checkerFor(t *testing.T, latest string) *Checker {
	t.Helper()
	srv := newReleaseServer(t, latest)
	return New(
		WithBinary("mytool", "1.0.0"),
		WithReleaseURL(srv.URL),
		WithStateDir(t.TempDir()),
	)
}

func TestRenderCLI_JSON_UpdateAvailable(t *testing.T) {
	cmd, stdout, stderr := upgradeCmd(checkerFor(t, "2.0.0"), CLIOptions{})
	cmd.SetArgs([]string{"--format", "json"})
	require.NoError(t, cmd.Execute())

	var got CLIResult
	require.NoError(t, json.Unmarshal(stdout.Bytes(), &got), stdout.String())
	assert.Equal(t, CLIResult{
		Current: "1.0.0", Latest: "2.0.0", UpdateAvailable: true,
		Notes: "release notes", URL: "http://example.invalid/asset.tar.gz",
		Action: ActionSkipped,
	}, got)
	assert.Empty(t, stderr.String(), "no prose on stderr under json")
}

func TestRenderCLI_YAML_UpToDate(t *testing.T) {
	cmd, stdout, stderr := upgradeCmd(checkerFor(t, "1.0.0"), CLIOptions{Quiet: true})
	cmd.SetArgs([]string{"--format", "yaml"})
	require.NoError(t, cmd.Execute())

	var got CLIResult
	require.NoError(t, yaml.Unmarshal(stdout.Bytes(), &got), stdout.String())
	assert.Equal(t, ActionUpToDate, got.Action)
	assert.False(t, got.UpdateAvailable)
	assert.Equal(t, "1.0.0", got.Current)
	assert.Empty(t, stderr.String())
}

func TestRenderCLI_Table_KeepsProse(t *testing.T) {
	cmd, stdout, stderr := upgradeCmd(checkerFor(t, "2.0.0"), CLIOptions{In: strings.NewReader("n\n")})
	require.NoError(t, cmd.Execute())

	assert.Empty(t, stdout.String())
	assert.Contains(t, stderr.String(), "Update available: 1.0.0 → 2.0.0")
	assert.Contains(t, stderr.String(), "Skipped.")
}

func TestRenderCLI_JSON_CheckError(t *testing.T) {
	c := New(
		WithBinary("mytool", "1.0.0"),
		WithReleaseURL("http://127.0.0.1:1"),
		WithStateDir(t.TempDir()),
	)
	cmd, stdout, _ := upgradeCmd(c, CLIOptions{})
	cmd.SetArgs([]string{"--format", "json"})
	cmd.SilenceErrors, cmd.SilenceUsage = true, true
	err := cmd.Execute()
	require.Error(t, err)
	assert.Contains(t, err.Error(), "upgrade check")
	assert.Empty(t, stdout.String())
}

func TestRun_NeverPrompts(t *testing.T) {
	res, err := Run(context.Background(), checkerFor(t, "2.0.0"), CLIOptions{In: strings.NewReader("y\n")})
	require.NoError(t, err)
	assert.Equal(t, ActionSkipped, res.Action)
}

func TestRunCLI_Snooze(t *testing.T) {
	var out bytes.Buffer
	err := RunCLI(context.Background(), checkerFor(t, "2.0.0"),
		CLIOptions{Out: &out, In: strings.NewReader("snooze\n")})
	require.NoError(t, err)
	assert.Contains(t, out.String(), "Snoozed for")
}
