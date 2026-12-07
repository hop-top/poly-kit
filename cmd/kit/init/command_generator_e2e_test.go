// Gate for `kit template command`: a command it generates into the
// rendered cli-go scaffold compiles, registers itself, and passes
// kit's own tree validation.
//
// The validator is the real one, not a stand-in: cli.Root.Execute
// validates the whole tree before it dispatches and exits 2 on a
// missing annotation, so every invocation below that succeeds proves
// the generated files carry what kit requires. `spec coverage --min
// 100` then measures the side-effect annotation on every leaf.
package kitinit

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	kittmpl "hop.top/kit/cmd/kit/template"
)

func TestGenerateCommand_IntoRenderedScaffoldPassesValidation(t *testing.T) {
	target := renderCLIGoAgainstCheckout(t)

	for _, spec := range []kittmpl.CommandSpec{
		{Path: []string{"ghost"}, Summary: "List ghosts", SideEffect: "read"},
		{Path: []string{"haunt"}, Summary: "Haunt a house", SideEffect: "write-local"},
		{Path: []string{"db", "migrate"}, Summary: "Run migrations", SideEffect: "write-shared"},
		{Path: []string{"db", "drop-all"}, Summary: "Drop every table", SideEffect: "destructive-shared"},
		{Path: []string{"db", "shell"}, Summary: "Open a database shell", SideEffect: "interactive"},
	} {
		spec.Dir = target
		res, err := kittmpl.GenerateCommand(spec, false)
		require.NoError(t, err, "%v", spec.Path)
		require.True(t, res.Registered, "%v: the scaffold's root is a registration point", spec.Path)
		require.Equal(t, "demo "+strings.Join(spec.Path, " "), res.Command)
	}

	bin := buildRenderedProject(t, target)

	stdout, stderr, code := runRendered(t, bin, "spec", "coverage", "--min", "100")
	require.Equal(t, 0, code, "spec coverage:\nstdout: %s\nstderr: %s", stdout, stderr)

	// Each generated command runs, in the shape its tier allows.
	stdout, stderr, code = runRendered(t, bin, "ghost", "--format", "json")
	require.Equal(t, 0, code, "ghost: %s", stderr)
	require.Contains(t, stdout, `"command": "ghost"`)

	stdout, stderr, code = runRendered(t, bin, "db", "migrate", "--dry-run", "--format", "json")
	require.Equal(t, 0, code, "db migrate --dry-run: %s", stderr)
	require.Contains(t, stdout, `"command": "demo db migrate"`)
	require.Contains(t, stdout, `"effects"`)

	// Both db leaves share one group; it was created once.
	stdout, stderr, code = runRendered(t, bin, "db", "--help")
	require.Equal(t, 0, code, "db --help: %s", stderr)
	for _, leaf := range []string{"migrate", "drop-all", "shell"} {
		require.Contains(t, stdout, leaf)
	}

	// The generator refuses to replace what it wrote.
	_, err := kittmpl.GenerateCommand(kittmpl.CommandSpec{
		Path: []string{"ghost"}, Summary: "again", SideEffect: "read", Dir: target,
	}, false)
	require.Error(t, err)
	_, statErr := os.Stat(filepath.Join(target, "cmd", "ghost.go"))
	require.NoError(t, statErr)
}

// A scaffold older than the registration point, or any project whose
// cmd package is shaped differently, gets the file and a hint, and the
// file still compiles as a package member.
func TestGenerateCommand_WithoutRootWritesFileAndHint(t *testing.T) {
	dir := t.TempDir()
	res, err := kittmpl.GenerateCommand(kittmpl.CommandSpec{
		Path: []string{"ghost"}, Summary: "List ghosts", SideEffect: "read", Dir: dir,
	}, false)
	require.NoError(t, err)
	require.False(t, res.Registered)
	require.Equal(t, "root.Cmd.AddCommand(ghostCmd())", res.RegistrationHint)
	entries, err := os.ReadDir(dir)
	require.NoError(t, err)
	require.Len(t, entries, 1, "only the cmd directory is created")
}
