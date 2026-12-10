package cli_test

import (
	"bytes"
	"encoding/json"
	"io"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"

	"hop.top/kit/go/ai/toolspec"
	"hop.top/kit/go/ai/toolspec/adapters"
	speccli "hop.top/kit/go/ai/toolspec/cli"
	kitcli "hop.top/kit/go/console/cli"
)

// collidingAdapter is a minimal stub used to drive
// RegisterSpecCommand collision tests at the public-API surface
// (the internal-package collision tests live in
// register_options_test.go).
type collidingAdapter struct{ name string }

func (c collidingAdapter) Name() string        { return c.name }
func (c collidingAdapter) Aliases() []string   { return nil }
func (c collidingAdapter) Description() string { return "stub" }
func (c collidingAdapter) ContentType() string { return "text/plain" }
func (c collidingAdapter) Render(_ io.Writer, _ *toolspec.ToolSpec, _ ...adapters.RenderOption) error {
	return nil
}

// runSpecWithOpts invokes `<tool> spec` against r using the supplied
// RegisterSpecCommand options, returning stdout/stderr/err. Lets
// adapter-dispatch tests opt into curation, custom adapters, etc.
func runSpecWithOpts(
	t *testing.T,
	r *kitcli.Root,
	opts []speccli.RegisterOption,
	args ...string,
) (stdout, stderr string, err error) {
	t.Helper()
	require.NoError(t, speccli.RegisterSpecCommand(r, "1.0", opts...))

	var outBuf, errBuf bytes.Buffer
	r.Cmd.SetOut(&outBuf)
	r.Cmd.SetErr(&errBuf)

	full := append([]string{"spec"}, args...)
	r.Cmd.SetArgs(full)
	r.WrapRunE()
	err = r.Cmd.Execute()
	return outBuf.String(), errBuf.String(), err
}

// --- Default adapter (kit-manifest) -------------------------------

func TestAdapterDispatch_DefaultIsKitManifest(t *testing.T) {
	r := fixtureRoot(t)
	addLeaf(r.Cmd, "list", "list things", kitcli.SideEffectRead, kitcli.IdempotencyYes)

	// No --format → kit-manifest by default. Output should contain
	// the "tool" + "schema_version" envelope (Manifest shape).
	stdout, stderr, err := runSpecWithOpts(t, r, nil)
	require.NoError(t, err, "stderr=%q", stderr)

	var got map[string]any
	require.NoError(t, json.Unmarshal([]byte(stdout), &got), "stdout=%q", stdout)
	assert.Equal(t, "fixturetool", got["tool"])
	assert.Equal(t, toolspec.LatestSchemaVersion, got["schema_version"])
}

// --- Format aliases dispatch correctly ---------------------------

func TestAdapterDispatch_FormatAliasesKitManifest(t *testing.T) {
	for _, alias := range []string{"kit-manifest", "kit", "manifest"} {
		t.Run(alias, func(t *testing.T) {
			r := fixtureRoot(t)
			addLeaf(r.Cmd, "list", "list", kitcli.SideEffectRead, kitcli.IdempotencyYes)
			stdout, stderr, err := runSpecWithOpts(t, r, nil, "--dialect", alias)
			require.NoError(t, err, "stderr=%q", stderr)

			var got map[string]any
			require.NoError(t, json.Unmarshal([]byte(stdout), &got))
			assert.Equal(t, "fixturetool", got["tool"], "%s alias dispatched to kit-manifest", alias)
		})
	}
}

func TestAdapterDispatch_FormatAliasesMCP(t *testing.T) {
	for _, alias := range []string{"mcp", "prompt"} {
		t.Run(alias, func(t *testing.T) {
			r := fixtureRoot(t)
			addLeaf(r.Cmd, "list", "list", kitcli.SideEffectRead, kitcli.IdempotencyYes)
			stdout, stderr, err := runSpecWithOpts(t, r, nil, "--dialect", alias)
			require.NoError(t, err, "stderr=%q", stderr)

			var got map[string]any
			require.NoError(t, json.Unmarshal([]byte(stdout), &got))
			// The MCP adapter emits a per-leaf tools array; the
			// kit-manifest adapter emits a "tool" key. The presence
			// of "tools" is what identifies the dispatch target.
			assert.Contains(t, got, "tools",
				"%s alias dispatched to MCP (tools array, not a manifest)", alias)
			assert.NotContains(t, got, "tool",
				"%s alias did not land on kit-manifest", alias)
		})
	}
}

// --- Legacy --format json/yaml/table back-compat -----------------

func TestAdapterDispatch_LegacyJSONFallsThroughToKitManifest(t *testing.T) {
	r := fixtureRoot(t)
	addLeaf(r.Cmd, "list", "list", kitcli.SideEffectRead, kitcli.IdempotencyYes)

	stdout, stderr, err := runSpecWithOpts(t, r, nil, "--format", "json")
	require.NoError(t, err, "stderr=%q", stderr)

	// `--format json` should produce kit-manifest output
	// (envelope has "tool", not MCP's "name").
	var got map[string]any
	require.NoError(t, json.Unmarshal([]byte(stdout), &got))
	assert.Equal(t, "fixturetool", got["tool"])
}

func TestAdapterDispatch_LegacyYAMLFallsThroughToKitManifest(t *testing.T) {
	r := fixtureRoot(t)
	addLeaf(r.Cmd, "list", "list", kitcli.SideEffectRead, kitcli.IdempotencyYes)

	stdout, stderr, err := runSpecWithOpts(t, r, nil, "--format", "yaml")
	require.NoError(t, err, "stderr=%q", stderr)
	// YAML output starts with `tool: fixturetool` (Manifest shape)
	// not `name: fixturetool` (MCP shape).
	assert.Contains(t, stdout, "tool: fixturetool")
}

// --- Unknown format errors --------------------------------------

func TestAdapterDispatch_UnknownFormatErrors(t *testing.T) {
	r := fixtureRoot(t)
	addLeaf(r.Cmd, "list", "list", kitcli.SideEffectRead, kitcli.IdempotencyYes)

	_, stderr, err := runSpecWithOpts(t, r, nil, "--dialect", "definitely-not-a-format")
	require.Error(t, err)
	// Error message lists registered adapters and legacy formats.
	combined := stderr + err.Error()
	assert.Contains(t, combined, "definitely-not-a-format")
	assert.Contains(t, combined, "kit-manifest")
	assert.Contains(t, combined, "mcp")
}

// --- WithoutAdapter excludes built-ins ---------------------------

func TestAdapterDispatch_WithoutMCP(t *testing.T) {
	r := fixtureRoot(t)
	addLeaf(r.Cmd, "list", "list", kitcli.SideEffectRead, kitcli.IdempotencyYes)

	opts := []speccli.RegisterOption{
		speccli.WithoutAdapter("mcp"),
	}
	_, _, err := runSpecWithOpts(t, r, opts, "--dialect", "mcp")
	require.Error(t, err, "mcp adapter excluded; should error")
}

func TestAdapterDispatch_WithoutKitManifest(t *testing.T) {
	r := fixtureRoot(t)
	addLeaf(r.Cmd, "list", "list", kitcli.SideEffectRead, kitcli.IdempotencyYes)

	opts := []speccli.RegisterOption{
		speccli.WithoutAdapter("kit-manifest"),
	}
	// Default fallback should now hit MCP (the next adapter in
	// registration order).
	stdout, stderr, err := runSpecWithOpts(t, r, opts)
	require.NoError(t, err, "stderr=%q", stderr)

	var got map[string]any
	require.NoError(t, json.Unmarshal([]byte(stdout), &got))
	assert.Contains(t, got, "tools", "fell through to MCP")
}

// --- WithDefaultFormat overrides registry default ---------------

func TestAdapterDispatch_WithDefaultFormat(t *testing.T) {
	r := fixtureRoot(t)
	addLeaf(r.Cmd, "list", "list", kitcli.SideEffectRead, kitcli.IdempotencyYes)

	opts := []speccli.RegisterOption{
		speccli.WithDefaultFormat("mcp"),
	}
	stdout, stderr, err := runSpecWithOpts(t, r, opts) // no --format
	require.NoError(t, err, "stderr=%q", stderr)

	var got map[string]any
	require.NoError(t, json.Unmarshal([]byte(stdout), &got))
	assert.Contains(t, got, "tools", "default → MCP")
}

// --- RegisterSpecCommand surfaces collision errors ---------------

func TestRegisterSpecCommand_CleanRegistrationReturnsNoError(t *testing.T) {
	r := fixtureRoot(t)
	addLeaf(r.Cmd, "list", "list", kitcli.SideEffectRead, kitcli.IdempotencyYes)
	require.NoError(t, speccli.RegisterSpecCommand(r, "1.0"))
}

func TestRegisterSpecCommand_CollisionWithBuiltinReturnsError(t *testing.T) {
	r := fixtureRoot(t)
	addLeaf(r.Cmd, "list", "list", kitcli.SideEffectRead, kitcli.IdempotencyYes)

	err := speccli.RegisterSpecCommand(r, "1.0",
		speccli.WithFormatAdapter(collidingAdapter{name: "kit-manifest"}))
	require.Error(t, err, "WithFormatAdapter colliding with kit-manifest must surface")
	assert.Contains(t, err.Error(), "kit-manifest",
		"error must name the colliding adapter")

	// The subcommand still mounted so the binary remains usable.
	assert.NotNil(t, r.Cmd.Commands(), "spec subcommand still mounts despite collision")
}

// --- Curation reaches the default manifest -----------------------

func curationOpts() []speccli.RegisterOption {
	return []speccli.RegisterOption{
		speccli.WithErrorPatterns([]toolspec.ErrorPattern{
			{Pattern: "boom", Fix: "duck", Cause: "gravity"},
		}),
		speccli.WithWorkflows([]toolspec.Workflow{
			{Name: "ship", Steps: []string{"build", "push"}},
		}),
		speccli.WithStateIntrospection(&toolspec.StateIntrospection{
			ConfigCommands: []string{"fixturetool config"},
			EnvVars:        []string{"FIXTURE_HOME"},
		}),
	}
}

func TestAdapterDispatch_KitManifestCarriesCuration(t *testing.T) {
	for _, args := range [][]string{nil, {"--format", "json"}, {"--dialect", "kit-manifest"}} {
		r := fixtureRoot(t)
		addLeaf(r.Cmd, "list", "list", kitcli.SideEffectRead, kitcli.IdempotencyYes)
		stdout, stderr, err := runSpecWithOpts(t, r, curationOpts(), args...)
		require.NoError(t, err, "stderr=%q", stderr)

		var got toolspec.Manifest
		require.NoError(t, json.Unmarshal([]byte(stdout), &got), "stdout=%q", stdout)
		require.Len(t, got.ErrorPatterns, 1)
		assert.Equal(t, "boom", got.ErrorPatterns[0].Pattern)
		assert.Equal(t, "gravity", got.ErrorPatterns[0].Cause)
		require.Len(t, got.Workflows, 1)
		assert.Equal(t, []string{"build", "push"}, got.Workflows[0].Steps)
		require.NotNil(t, got.StateIntrospection)
		assert.Equal(t, []string{"FIXTURE_HOME"}, got.StateIntrospection.EnvVars)
	}
}

func TestAdapterDispatch_KitManifestCurationYAML(t *testing.T) {
	r := fixtureRoot(t)
	addLeaf(r.Cmd, "list", "list", kitcli.SideEffectRead, kitcli.IdempotencyYes)
	stdout, stderr, err := runSpecWithOpts(t, r, curationOpts(), "--format", "yaml")
	require.NoError(t, err, "stderr=%q", stderr)

	var got toolspec.Manifest
	require.NoError(t, yaml.Unmarshal([]byte(stdout), &got), "stdout=%q", stdout)
	require.Len(t, got.ErrorPatterns, 1)
	assert.Equal(t, "boom", got.ErrorPatterns[0].Pattern)
	require.Len(t, got.Workflows, 1)
	assert.Equal(t, "ship", got.Workflows[0].Name)
	require.NotNil(t, got.StateIntrospection)
	assert.Equal(t, []string{"FIXTURE_HOME"}, got.StateIntrospection.EnvVars)
}

func TestAdapterDispatch_KitManifestUncuratedOmitsFields(t *testing.T) {
	r := fixtureRoot(t)
	addLeaf(r.Cmd, "list", "list", kitcli.SideEffectRead, kitcli.IdempotencyYes)
	stdout, stderr, err := runSpecWithOpts(t, r, nil)
	require.NoError(t, err, "stderr=%q", stderr)
	var got map[string]any
	require.NoError(t, json.Unmarshal([]byte(stdout), &got))
	for _, k := range []string{"error_patterns", "workflows", "state_introspection"} {
		assert.NotContains(t, got, k)
	}
}
