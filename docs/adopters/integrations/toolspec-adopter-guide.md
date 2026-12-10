# Publish your kit-powered CLI's manifest

Status: published
Audience: adopters building a kit-powered CLI who want to expose
their tool's capability manifest to AI harnesses (Claude Code, MCP
hosts, agent frameworks) per the
[toolspec contract](claude-code-permissions.md#what-the-contract-gives-you).

## TL;DR — one line

If your CLI already calls `cli.New(...)` and registers cobra
subcommands with `kit/side-effect` annotations, you're already
publishing the manifest. Add this once, after registering all
your commands:

```go
cli.RegisterSpecCommand(root, "1.0") // version argument: ignored, deprecated
```

The second argument is deprecated and ignored: kit owns the schema
version and will remove the parameter in a future release. Pass any
string.

Your binary now serves `<your-tool> spec --dialect kit-manifest`
and harnesses can consume it. That's the whole adoption.

TypeScript (commander) CLIs call
`registerSpecCommand(program, "1.0")` from `@hop-top/kit/toolspec`
and get the same bytes; see the
[TS API reference](../../../sdk/ts/docs/ts-api-reference.md#capability-manifest-spec).

## Publishing surfaces

`<tool> spec` is the one you serve; `kit toolspec` ships with kit.
Both emit the same manifest shape.

### `<tool> spec`

The default. `cli.RegisterSpecCommand` adds it.

```sh
$ mytool spec --dialect kit-manifest | head
{
  "tool": "mytool",
  "version": "1.0.0",
  "schema_version": "1.2",
  "commands": [...]
}
```

### No `<tool> manifest` subcommand

The `<tool> manifest` subcommand was retired with schema 1.1. Serve
the manifest from `<tool> spec`; `--dialect manifest` is accepted as
an alias of `--dialect kit-manifest`.

### `kit toolspec` (kit binary only)

This is the bootstrap manifest of the kit binary itself. Adopters
don't wire it; it ships when kit ships. Useful for harnesses that
need to confirm the kit-toolspec contract is installed at all.

## Annotate every leaf

Without `kit/side-effect`, the policy gate cannot resolve your
commands and falls back to `prompt` for every call. Annotate every
runnable leaf:

```go
import kitcli "hop.top/kit/go/console/cli"

cmd := &cobra.Command{Use: "list", RunE: ...}
kitcli.SetSideEffect(cmd, kitcli.SideEffectRead)
kitcli.SetIdempotency(cmd, kitcli.IdempotencyYes)
```

Or set annotations directly:

```go
cmd.Annotations = map[string]string{
    "kit/side-effect": "read",
    "kit/idempotent":  "yes",
}
```

`kit/side-effect` accepts the six-tier ladder `read`, `write-local`,
`write-shared`, `destructive-local`, `destructive-shared`,
`interactive`. The legacy four-class values (`write`, `destructive`)
still work; see [Migrate to the six-tier ladder](#migrate-to-the-six-tier-ladder).

## Migrate to the six-tier ladder

Most adopters need no change. Existing values keep working: the walker
maps bare `write` to `write-shared` and bare `destructive` to
`destructive-shared`, the conservative reading. Declare `write-local` or
`destructive-local` explicitly when you mean CWD-local state.

What a change buys you today:

- `write` → `write-local`: `Safety.Level` stays `caution`, but the
  permission token narrows from `kit:fs:write:shared` to
  `kit:fs:write:local`, so a harness reading permissions can scope the
  command to the working tree.
- `destructive` → `destructive-local`: `Safety.Level` stays `dangerous`,
  confirmation is still required, and the token narrows to
  `kit:fs:destructive:local`.
- A `read` that reaches an internal control plane: add
  `kit/network: egress:private`. This sets `RequiresConfirmation=true`
  and emits `kit:network:egress:private`.
- A long-running `serve`: declare `kit/network: ingress`, which also
  forces confirmation.

What it does not change yet: the shipped policy table keys on the four
classes and the `none` / `local-only` / `egress` network axis. A
six-tier value has no rule there and resolves to the fail-safe prompt,
and the manifest carries the value you wrote rather than kit's
normalisation of it. See
[Default policy table](../reference/toolspec-api.md#default-policy-table)
for the exact resolution rules.

Annotations are plain cobra `Annotations` map entries:

```go
cmd.Annotations = map[string]string{
    "kit/side-effect": "write-local",
    "kit/network":     "none",
    "kit/idempotent":  "yes",
}
```

## Schema versioning

`schema_version` is the contract surface and kit owns it: you do not
declare one. The version argument of `cli.RegisterSpecCommand` is
ignored and deprecated. `cli.RegisterSpecCommand` always emits the newest layout
(`toolspec.LatestSchemaVersion`), independent of your binary's semver
and of your own CLI API version. Semver describes the binary's
behaviour; `schema_version` describes the manifest layout.

Three versions exist: `"1.0"`, the original layout; `"1.1"`, which
adds per-command fields surfacing kit's command annotations; and
`"1.2"`, which adds per-flag `required` (`MarkFlagRequired`) and
`choices` (`Root.WithFlagEnum`) and per-argument `variadic` (a
`kit/args` entry ending in `...`). Each is additive, so harnesses that
ignore unknown fields read any of them. `kit toolspec` itself emits
`"1.2"`.

Every `<tool> spec` and `kit toolspec` answers `"1.2"`. The
`KIT_TOOLSPEC_SCHEMA` variable some harnesses set is not read: kit
never emits a lower label than the layout it builds. Each version is
a subset of the next, so a harness that reads 1.0 or 1.1 and ignores
unknown fields reads a 1.2 manifest unchanged. Check a CLI's manifest
with `kit conformance verify-toolspec --toolspec <file>`.

## Optional: curate

Beyond the auto-walked tree, RegisterSpecCommand accepts curation
options to layer richer knowledge on top:

```go
cli.RegisterSpecCommand(root, "1.0",
    cli.WithErrorPatterns([]toolspec.ErrorPattern{...}),
    cli.WithWorkflows([]toolspec.Workflow{...}),
    cli.WithStateIntrospection(&toolspec.StateIntrospection{
        ConfigCommands: []string{"mytool config path"},
        EnvVars:        []string{"MYTOOL_DATA_PATH"},
    }),
)
```

Curation surfaces in the broader `ToolSpec` shape consumed by
adapters that want it (e.g. MCP renderer), and the kit-manifest
output (`<tool> spec`, json and yaml) carries it verbatim as the
top-level `error_patterns`, `workflows` and `state_introspection`
fields, each omitted when not curated. Callers of `BuildManifest` /
`EmitManifest` get no curation (there is no registration to read it
from) and may set those exported `toolspec.Manifest` fields
themselves.

## Optional: register additional format adapters

If you ship to a community that consumes a non-kit format (OpenAPI,
LangChain tools, your-corp-internal-format), publish it:

```go
cli.RegisterSpecCommand(root, "1.0",
    cli.WithFormatAdapter(myCorpAdapter()),
)
```

Then `mytool spec --format my-corp-name` dispatches to your custom
adapter alongside the built-in `kit-manifest` and `mcp` formats.

## Verifying your publish

Run your tool's `spec` command and pipe through the kit policy
inspector:

```sh
$ mytool spec --dialect kit-manifest > /tmp/manifest.json
$ kit toolspec policy
# (printed table reflects the default policy that will gate every
#  command in your manifest)
```

Or run the round-trip test against your own fixtures (see
`go/ai/toolspec/adapters/integration_test.go` for the pattern).

## Common pitfalls

- **Forgetting to annotate.** `kit/side-effect` missing →
  EnforceMCPRequest fails safe to "destructive" → every command
  prompts. Annotate every leaf.
- **Hand-authored side-effects.** Use the
  `kitcli.SetSideEffect(...)` helper; it mirrors the closed enum
  Root.Validate enforces.
- **Serving your own `toolspec` or `spec` subcommand.** A
  hand-rolled manifest carries a label kit does not vouch for. Mount
  `cli.RegisterSpecCommand`; `kit conformance verify-toolspec` fails a
  CLI that serves its own `toolspec` subcommand or a `schema_version`
  kit never published.
- **Two version strings.** Keep `cli.Config.Version` (binary
  semver) and your own API version out of the manifest; neither is
  its `schema_version`.

## See also

- [claude-code-permissions.md](claude-code-permissions.md) — the contract
- [harness consumption guide](toolspec-harness-guide.md) — the
  other side of the integration
- [Claude Code worked example](claude-code-permissions.md) — what a
  harness does with your manifest
- [toolspec-api.md](../reference/toolspec-api.md) — the manifest
  schema
