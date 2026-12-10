package cli_test

import (
	"bytes"
	"errors"
	"testing"

	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"hop.top/kit/go/console/cli"
	"hop.top/kit/go/console/output"
)

func formatRoot(t *testing.T) (*cli.Root, *int, *bytes.Buffer) {
	t.Helper()
	r := cli.New(cli.Config{Name: "fmttool", Version: "0.0.0", Short: "t", DisableValidate: true})
	ran := 0
	r.Cmd.AddCommand(&cobra.Command{
		Use:         "do",
		Short:       "do",
		Annotations: map[string]string{"kit/side-effect": "false"},
		RunE: func(cmd *cobra.Command, _ []string) error {
			ran++
			cmd.Println("plain output")
			return nil
		},
	})
	var stderr bytes.Buffer
	r.Cmd.SetOut(&bytes.Buffer{})
	r.Cmd.SetErr(&stderr)
	return r, &ran, &stderr
}

func TestFormatFlag_UnknownValueIsUsageError(t *testing.T) {
	r, ran, stderr := formatRoot(t)
	r.WrapRunE()
	r.Cmd.SetArgs([]string{"do", "--format", "xml"})
	err := r.Cmd.Execute()
	require.Error(t, err)
	assert.Zero(t, *ran, "leaf must not run on an unknown format")
	assert.Contains(t, stderr.String(), "unknown output format")
	assert.Contains(t, stderr.String(), "json")

	var oe *output.Error
	require.True(t, errors.As(err, &oe), "want *output.Error, got %T", err)
	assert.Equal(t, output.ExitUsage, oe.ExitCode)
	assert.Equal(t, output.CodeUsage, oe.Code)
}

func TestFormatFlag_UnknownValueListsValidFormats(t *testing.T) {
	r, _, stderr := formatRoot(t)
	r.WrapRunE()
	r.Cmd.SetArgs([]string{"do", "--format=nope"})
	require.Error(t, r.Cmd.Execute())
	assert.Contains(t, stderr.String(), `"nope"`)
	for _, k := range output.Default.Keys() {
		assert.Contains(t, stderr.String(), k)
	}
}

func TestFormatFlag_KnownValuesAndDefaultPass(t *testing.T) {
	for _, args := range [][]string{{"do"}, {"do", "--format", "json"}, {"do", "--format", "table"}} {
		r, ran, _ := formatRoot(t)
		r.WrapRunE()
		r.Cmd.SetArgs(args)
		require.NoError(t, r.Cmd.Execute(), "%v", args)
		assert.Equal(t, 1, *ran)
	}
}
