package cli_test

import (
	"bytes"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"hop.top/kit/go/console/cli"
	"hop.top/kit/go/console/cli/cmdmeta"
	"hop.top/kit/go/console/output"
)

type guardRow struct {
	ID string `table:"ID" json:"id"`
}

type guardRun struct {
	stdout, stderr string
	err            error
}

// runGuard builds a root with one leaf `do`, runs it with args, and
// returns what reached each stream.
func runGuard(t *testing.T, cfg cli.Config, mark bool, body func(*cobra.Command, *cli.Root) error, args ...string) guardRun {
	t.Helper()
	cfg.Name, cfg.Version, cfg.Short = "guardtool", "0.0.0", "guard test tool"
	cfg.DisableValidate = true
	r := cli.New(cfg)
	leaf := &cobra.Command{
		Use:         "do",
		Short:       "do thing",
		Annotations: map[string]string{"kit/side-effect": "false"},
		RunE:        func(cmd *cobra.Command, _ []string) error { return body(cmd, r) },
	}
	if mark {
		leaf.Annotations[cmdmeta.KeyRawOutput] = "true"
	}
	r.Cmd.AddCommand(leaf)
	var so, se bytes.Buffer
	r.Cmd.SetOut(&so)
	r.Cmd.SetErr(&se)
	r.Cmd.SetArgs(append([]string{"do"}, args...))
	r.WrapRunE()
	err := r.Cmd.Execute()
	return guardRun{so.String(), se.String(), err}
}

func prose(cmd *cobra.Command, _ *cli.Root) error {
	fmt.Fprintln(cmd.OutOrStdout(), "hello there")
	return nil
}

func renders(cmd *cobra.Command, r *cli.Root) error {
	return output.Dispatch(cmd, r.Viper, []guardRow{{ID: "a"}})
}

func silent(*cobra.Command, *cli.Root) error { return nil }

const diag = "unrendered output"

func TestGuard_ProseUnderJSON_DiagnosticOnly(t *testing.T) {
	for _, f := range []string{"json", "yaml", "csv"} {
		res := runGuard(t, cli.Config{}, false, prose, "--format", f)
		require.NoError(t, res.err, f)
		assert.Equal(t, "hello there\n", res.stdout, f+": stdout untouched")
		assert.Equal(t, 1, strings.Count(res.stderr, "\n"), f+": one line: %q", res.stderr)
		assert.Contains(t, res.stderr, "guardtool do", f)
		assert.Contains(t, res.stderr, diag, f)
	}
}

func TestGuard_Rendered_Silent(t *testing.T) {
	for _, f := range []string{"json", "yaml", "csv"} {
		res := runGuard(t, cli.Config{}, false, renders, "--format", f)
		require.NoError(t, res.err, f)
		assert.NotEmpty(t, res.stdout, f)
		assert.Empty(t, res.stderr, f)
	}
}

func TestGuard_NoOutput_Skipped(t *testing.T) {
	res := runGuard(t, cli.Config{StrictOutput: true}, false, silent, "--format", "json")
	require.NoError(t, res.err)
	assert.Empty(t, res.stdout)
	assert.Empty(t, res.stderr)
}

func TestGuard_OptOutMarker_Silent(t *testing.T) {
	res := runGuard(t, cli.Config{StrictOutput: true}, true, prose, "--format", "json")
	require.NoError(t, res.err)
	assert.Equal(t, "hello there\n", res.stdout)
	assert.Empty(t, res.stderr)
}

func TestGuard_HumanFormats_Inactive(t *testing.T) {
	for _, args := range [][]string{nil, {"--format", "table"}, {"--format", "text"}, {"--format", "human"}} {
		res := runGuard(t, cli.Config{StrictOutput: true}, false, prose, args...)
		require.NoError(t, res.err, "%v", args)
		assert.Equal(t, "hello there\n", res.stdout)
		assert.Empty(t, res.stderr, "%v", args)
	}
}

func TestGuard_StrictConfig_ExitsUsage(t *testing.T) {
	res := runGuard(t, cli.Config{StrictOutput: true}, false, prose, "--format", "json")
	require.Error(t, res.err)
	var oe *output.Error
	require.True(t, errors.As(res.err, &oe), "%T", res.err)
	assert.Equal(t, 2, oe.ExitCode)
	assert.Equal(t, output.CodeUsage, oe.Code)
	assert.Equal(t, "hello there\n", res.stdout, "stdout untouched in strict")
	assert.Contains(t, res.stderr, diag)
	assert.Contains(t, res.stderr, "guardtool do")
}

func TestGuard_StrictEnv_ExitsUsage(t *testing.T) {
	t.Setenv("KIT_STRICT_OUTPUT", "1")
	res := runGuard(t, cli.Config{}, false, prose, "--format", "json")
	require.Error(t, res.err)
	assert.Contains(t, res.stderr, diag)
}

func TestGuard_StrictKeepsAdopterError(t *testing.T) {
	boom := errors.New("boom")
	res := runGuard(t, cli.Config{StrictOutput: true}, false,
		func(cmd *cobra.Command, _ *cli.Root) error {
			fmt.Fprintln(cmd.OutOrStdout(), "partial")
			return boom
		}, "--format", "json")
	require.Error(t, res.err)
	assert.True(t, errors.Is(res.err, boom))
	assert.Contains(t, res.stderr, diag)
}

func TestGuard_MixedRenderedAndProse_Flagged(t *testing.T) {
	res := runGuard(t, cli.Config{}, false,
		func(cmd *cobra.Command, r *cli.Root) error {
			if err := renders(cmd, r); err != nil {
				return err
			}
			fmt.Fprintln(cmd.OutOrStdout(), "trailing prose")
			return nil
		}, "--format", "json")
	require.NoError(t, res.err)
	assert.Contains(t, res.stderr, diag)
}

func TestGuard_RenderHelper_Silent(t *testing.T) {
	res := runGuard(t, cli.Config{StrictOutput: true}, false,
		func(cmd *cobra.Command, _ *cli.Root) error {
			return output.Render(cmd.OutOrStdout(), output.JSON, []guardRow{{ID: "a"}})
		}, "--format", "json")
	require.NoError(t, res.err)
	assert.Empty(t, res.stderr)
	assert.Contains(t, res.stdout, `"id"`)
}
