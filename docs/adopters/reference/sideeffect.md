# Side-Effect Reference

> Dry-run and test seam for kit-based tools
> (`hop.top/kit/go/runtime/sideeffect`). Interfaces, the three
> implementations, the `--dry-run` flag and its policy table, adoption and
> opt-out, migration, bus auto-tagging, and what dry-run does and does not
> guarantee.

## Who this is for

Go authors whose commands write files, make mutating HTTP calls, publish
events or spawn subprocesses, and who want `--dry-run` and unit tests to
intercept all four without duplicating logic.

Shared interfaces cover the four side-effect categories that account for
essentially all kit CLI mutations: `FS`, `HTTP`, `Bus`, `Exec`. Three
implementations of each live in sub-packages so the same seam serves both
dry-run preview and test mocking: `real`, `dryrun`, `testfake`.

## Why this exists

A `--dry-run` flag installed without an interception layer is
silently ignored by every command. Adopters write directly to
`os.WriteFile`, dial `*http.Client`, exec subprocesses, and
publish events through whatever publisher they hold; the kit cli
has no way to swap them for "preview-only" equivalents.

This package is the swap point. Adopters consume the interfaces
via dependency injection. The kit cli (or the adopter's own
wiring) picks `real` in production, `dryrun` when `--dry-run` is
set, and `testfake` in unit tests.

## Interfaces

```go
type FS interface {
    WriteFile(path string, data []byte, perm os.FileMode) error
    MkdirAll(path string, perm os.FileMode) error
    Rename(oldpath, newpath string) error
    Remove(path string) error
}

type HTTP interface {
    Do(req *http.Request) (*http.Response, error)
}

type Bus interface {
    Publish(ctx context.Context, topic, source string, payload any) error
}

type Exec interface {
    Run(cmd *exec.Cmd) error
    Output(cmd *exec.Cmd) ([]byte, error)
}
```

Reads (`os.ReadFile`, `os.Stat`, `http.Get`, `http.Head`) pass
through to stdlib unchanged. Dry-run does not pretend reads are
unsafe.

## Implementations

| Sub-package | When to use | Behaviour |
|-------------|-------------|-----------|
| `real` | Production | Delegates to stdlib + kit primitives. Zero overhead. |
| `dryrun` | `--dry-run` mode | Prints a human-readable line per call to a configurable `io.Writer` (default `os.Stderr`). Returns plausibly-shaped synthetic responses. Never blocks; never fails on a "would-be" call. |
| `testfake` | Unit tests | Records every call into a slice. `Calls()`, `AssertCalled`, `AssertNotCalled` helpers. Optional `Allow(...)` predicates fail loudly on unexpected calls via `t.Fatalf`. |

### `real`

```go
import (
    "hop.top/kit/go/runtime/sideeffect"
    "hop.top/kit/go/runtime/sideeffect/real"
)

var fs sideeffect.FS = real.FS{}
var h  sideeffect.HTTP = real.NewHTTP(http.DefaultClient)
var b  sideeffect.Bus  = real.NewBus(myEventPublisher)
var e  sideeffect.Exec = real.Exec{}
```

### `dryrun`

```go
import (
    "os"
    "hop.top/kit/go/runtime/sideeffect/dryrun"
)

fs := dryrun.NewFS(dryrun.WithWriter(os.Stderr))
h  := dryrun.NewHTTP(http.DefaultClient) // GET/HEAD pass through
b  := dryrun.NewBus()                     // augments bus.Qualifiers.Mechanism
e  := dryrun.NewExec()                    // prints argv, returns zero
```

The `Bus` impl augments `Mechanism: "dry_run"` on payloads that
embed `bus.Qualifiers`. Payloads without the embed
are described without augmentation; the gap is logged once per
Bus.

### `testfake`

```go
import (
    "testing"
    "hop.top/kit/go/runtime/sideeffect/testfake"
)

func TestMyCommand(t *testing.T) {
    fs := testfake.NewFS(t).Allow(func(c testfake.Call) bool {
        return c.Method == "FS.WriteFile"
    })
    if err := myCommand(fs); err != nil { ... }

    testfake.AssertCalled(t, fs.Calls(), func(c testfake.Call) bool {
        return c.Method == "FS.WriteFile"
    })
}
```

`Allow` predicates are aggregated: a call is rejected when at least
one predicate is registered AND none match. Default (no Allow)
accepts every call.

## The `--dry-run` global flag

`cli.New` registers `--dry-run` as a kit-managed persistent flag
on the root command, bound to viper key `kit.dry_run`. The cli
wrapper installs a `PersistentPreRunE` hook that resolves an
[policy table](#policy-table) per dispatched leaf, then tags the command's
context via `sideeffect.WithDryRun(ctx, true)` when the policy
allows. Inside RunE (or any library code), check the flag:

```go
import "hop.top/kit/go/runtime/sideeffect"

if sideeffect.IsDryRun(cmd.Context()) {
    // pick the dryrun impl ...
}
```

`sideeffect.IsDryRun` lives in the sideeffect package, **not**
in `cli`, so library code can branch on dry-run without taking a
cli dependency. Inside a command, `cli.IsDryRun(cmd)` answers the
same question: true for the flag and for a context kit tagged, which
is how `kit.dry_run` arrives when a tool sets it on the root's viper
from its own config. No environment variable is bound to it.

A command that previews answers with a `cli.Plan`, written by
`cli.RenderPlan` in the active `--format` (json and yaml serialize
it, any other format prints the plan table):

```go
if cli.IsDryRun(cmd) {
    return cli.RenderPlan(cmd, cli.Plan{Effects: []cli.Effect{
        {Kind: "delete", Target: "pattern:" + name},
    }})
}
```

`RenderPlan` fills in `command` (the command path) and
`generated_at`. Validate the invocation first, as the real run
would, so a dry run fails where the run would; return the plan
before the first side effect.

## Policy table

| `kit/side-effect` | `--dry-run` behaviour |
|-------------------|------------------------|
| `read`            | silent no-op (flag accepted, ctx untagged) |
| `write`           | supported by default                       |
| `destructive`     | supported by default                       |
| `interactive`     | rejected with friendly diagnostic          |

A command with no `kit/side-effect`, or one kit does not recognize,
rejects `--dry-run`: see below. The exception is an unannotated leaf
named `delete`, `remove`, `rm`, `destroy`, `purge` or `drop`: it is
gated as `destructive-shared`, and `--dry-run` previews it: kit renders
the `Plan` itself and does not call the handler (the leaf never
promised to honor `--dry-run`), so nothing mutates. A leaf that calls
`cli.SupportsDryRun` runs its own handler instead. In Go, none of the
leaf's user code runs for the preview (`Run`, `PreRun`, `PostRun` and
persistent hooks included); `Run`-only leaves are wrapped like `RunE`
ones.

A rejection is a `USAGE` envelope (exit 2) with a `suggested_fix`,
rendered in the active `--format` and raised before the command's
RunE. A leaf marked `kit/exempt-validation` is still a command: the
table applies to it. Only help and completion are exempt.

When a tool suppresses kit's flag (`Disable.DryRun`) and declares a
`--dry-run` of its own, kit makes no promise for it: the flag is
the tool's, the policy table does not apply, and the confirm gate
below stays on.

Plus two annotation overrides:

| Annotation                | Set via                     | Effect                                  |
|---------------------------|-----------------------------|------------------------------------------|
| `kit/dry-run: opted-out`  | `cli.OptOutDryRun(cmd)`     | Reject, point at the explicit decision  |
| `kit/dry-run: supported`  | `cli.SupportsDryRun(cmd)`   | Allow (legacy opt-in; one-time warn)    |

## How `kit/side-effect` resolves

What kit does with each form of the annotation. `--dry-run` follows
the same resolution for the `inferred` row only; an `unannotated` or
`malformed` command is never opted in by a guess.

| `kit/side-effect` | Kit treats it as | Source | `--dry-run` | `spec coverage` |
|-------------------|------------------|--------|-------------|-----------------|
| a six-tier value (`read` … `interactive`) | as written | `declared` | per the policy table above | annotated |
| legacy `write` / `destructive` | `write-shared` / `destructive-shared` | `declared` | supported | annotated |
| absent or empty, name `delete`, `remove`, `rm`, `destroy`, `purge` or `drop` | destructive (heuristic) | `inferred` | kit-rendered `Plan`, handler not run | unannotated |
| absent or empty, any other name | unannotated: never read | `unannotated` | rejected: missing tag | unannotated |
| a value kit does not recognize | a declaration defect | `malformed` | rejected: missing tag | unannotated |

The CLI's `--confirm`, policy and `--max-ops` gates act on the same
resolution: the `inferred` row is gated like a declared destructive
tier, in the Go and Rust CLIs alike; `--dry-run` previews it without
running the handler.

How each row reaches REST, the manifest and `Root.Validate` is in the
[command reflection reference](cmdreflect.md#how-kitside-effect-resolves).
Run `<tool> spec coverage` to list the commands in the last three rows.

## Adoption

The `kit/side-effect` convention (sections 3.5 and 3.6 of the CLI
conventions) is
self-sufficient: declare `kit/side-effect` and adopters get
`--dry-run` for free on `write|destructive` leaves. No second
opt-in call is required.

```go
import (
    "github.com/spf13/cobra"
    "hop.top/kit/go/console/cli"
    "hop.top/kit/go/runtime/sideeffect"
    "hop.top/kit/go/runtime/sideeffect/dryrun"
    "hop.top/kit/go/runtime/sideeffect/real"
)

func MyCmd(root *cli.Root) *cobra.Command {
    cmd := &cobra.Command{
        Use: "do",
        RunE: func(cmd *cobra.Command, _ []string) error {
            fs := pickFS(cmd)
            return runDoWithFS(cmd.Context(), fs)
        },
    }
    cli.SetSideEffect(cmd, cli.SideEffectWrite) // opts the leaf in
    return cmd
}

func pickFS(cmd *cobra.Command) sideeffect.FS {
    if sideeffect.IsDryRun(cmd.Context()) {
        return dryrun.NewFS(dryrun.WithWriter(cmd.ErrOrStderr()))
    }
    return real.FS{}
}
```

`cli help <cmd>` shows a "Dry-run support: this command honors
`--dry-run`" line when the resolved policy is `allow` (i.e.
`write|destructive` tier without an opt-out, or the legacy
`SupportsDryRun` annotation).

### Opting out

A `write|destructive` command that genuinely cannot honor
`--dry-run` (compound state half-applied, downstream API without
preview semantics, etc.) calls `cli.OptOutDryRun(cmd)`:

```go
cli.SetSideEffect(cmd, cli.SideEffectDestructive)
cli.OptOutDryRun(cmd) // and document why in a comment
```

The pre-execution hook rejects `--dry-run` with a diagnostic that
points at the explicit decision rather than implying the command
is unmigrated. Adopter doc-comments should explain why the opt-out
is necessary so the audit trail survives.

### Migration from per-command opt-in

Adopters that already shipped commands with the original
default-deny opt-in have two cleanup paths:

1. **Drop the explicit opt-in.** If the command is already tagged
   `kit/side-effect: write|destructive`, delete the
   `cli.SupportsDryRun(cmd)` line. Behavior is unchanged; a
   one-time deprecation warning fires at startup until you
   migrate.
2. **Keep the legacy annotation.** `cli.SupportsDryRun(cmd)` and
   the `kit/dry-run: supported` annotation continue to work as
   back-compat synonyms for the duration of the deprecation
   window (one minor cycle). The pre-execution hook treats both
   exactly like the tier-driven `allow` path.

The pilots in `cmd/kit/...` (`kit symlink`, `kit init`) take path
(1): they were the only commands shipping with explicit opt-in
under the original opt-in and now opt in via the side-effect tier alone.

### `--dry-run` and the confirm gate

A `destructive` leaf asks for confirmation (`--confirm`, or the
prompt on a terminal) before it runs. Under `--dry-run` the question
is skipped only when the policy table resolves **allow** for the
leaf: kit's `--dry-run` is on and the leaf took it by tier, or by
the legacy annotation. Taking it is the leaf's promise to preview,
not act, so there is nothing to confirm.

| Leaf under `--dry-run` | Confirm gate | RunE |
|------------------------|--------------|------|
| `write`/`destructive`, not opted out | skipped | runs as a preview |
| opted out, `interactive`, untagged, malformed | not reached | not run: rejected |
| `read` | not asked (reads never are) | runs normally |
| `--dry-run` the tool declared itself (`Disable.DryRun`) | asked | runs |

The rule holds when kit's pre-execution hook did not run — a command
group whose own `PersistentPreRunE` shadows kit's chain: the RunE
policy gate resolves the table again, refuses a leaf that does not
take `--dry-run`, and tags the context for one that does.

A leaf that takes `--dry-run` by tier but ignores it in RunE acts for
real, unconfirmed: kit trusts the tier. Preview in RunE, or call
`cli.OptOutDryRun`. In tests, `harness.AssertDryRunNoMutation` (in
`hop.top/kit/go/conformance/harness`, see
[conformance.md](conformance.md)) checks a leaf makes no mutating
call under `--dry-run`; kit runs a check of its own over the leaves
it ships (see [What kit's own commands do](#what-kits-own-commands-do)).

### Bus auto-tagging

Adopters that publish events get the `Mechanism: "dry_run"`
qualifier automatically by wrapping their `domain.EventPublisher`:

```go
pub = sideeffect.NewDryRunPublisher(pub)
```

The wrapper is a passthrough when the publish-time ctx is **not**
dry-run: no reflection cost, no payload mutation. When ctx is
dry-run AND payload embeds `bus.Qualifiers`, the wrapper sets
`Mechanism = "dry_run"` (preserving any existing non-empty
Mechanism).

Pointer payloads (`*MyEvent`) get in-place augmentation. Value
payloads (`MyEvent`) are best-effort and pass through unchanged,
because the wrapper does not clone-and-augment because subscriber pipelines
may rely on the caller's struct identity. Pass `*T` to guarantee
the tag.

### Test pattern

```go
func TestMyCommand_DryRun_DoesNotWrite(t *testing.T) {
    fs := testfake.NewFS(t)
    if err := runDoWithFS(ctx, fs); err != nil { t.Fatal(err) }
    testfake.AssertNotCalled(t, fs.Calls(), func(c testfake.Call) bool {
        return c.Method == "FS.WriteFile"
    })
}
```

## What `--dry-run` guarantees

For commands that have opted in:

- **No real FS writes** routed through `sideeffect.FS`.
- **No real mutating HTTP calls** routed through `sideeffect.HTTP`.
  Safe verbs (GET, HEAD) still hit the network because the preview
  needs the actual response shape.
- **No real subprocess invocations** routed through
  `sideeffect.Exec`.
- **Bus events tagged** with `Mechanism: "dry_run"` (when payload
  embeds `bus.Qualifiers` and is passed by pointer).

## What kit's own commands do

Every runnable leaf kit ships declares its `kit/side-effect` tier, so
the confirm gate, the policy table and `--policy` classes apply to it.
The tiers of the command packages that are not obvious from the verb:

| Command | Tier | Under `--dry-run` |
|---------|------|-------------------|
| `router start` | `write-local` | plans the server spawn and pid file |
| `router stop` | `destructive-local` (asks first) | checks the process, plans the SIGTERM |
| `router list`, `router config` | `read` | — |
| `stage set` | `write` | plans the stage change; the propose step is not run |
| `stage show`, `stage list`, `stage why` | `read` | — |
| `migrate run` | `write-local` | plans each schema with pending migrations |
| `migrate rollback` | `destructive-local` (asks first) | names the backup each schema would be restored from |
| `migrate status`, `migrate history` | `read` | — |
| pkl config wizard (`init`) | `write-local` | its own preview |
| `ps` | `read` | — |
| extension plugins (`dispatch.Register`) | `write`, opted out | refused: kit cannot preview another program |
| `conformance install-hooks` | `write-local` | its own preview |
| `conformance verify-no-leak`, `verify-stories`, `verify-toolspec`, `static`, `generate-stories` | `read` | — |

Every `write` and `destructive` leaf kit ships previews under
`--dry-run`, plugins excepted: also `alias add|delete`,
`peer trust|block|revoke`, `quota reset`, `token key create|revoke`,
`serve` (the services it would start), `breaker reset`,
`conformance badge|grade|harness record|svc serve|svc token
mint|revoke`, `uxp run|resume --exec`, and in the kit binary `init`,
`symlink`, `telemetry enable|disable|reset`. Each validates its
input, then prints a Plan (`init`, `symlink`, `telemetry
enable|disable`, the pkl wizard and `install-hooks` print their own
preview lines) and changes nothing. Tree-walk tests fail when a new
kit leaf has no tier, or neither previews nor opts out.

## What `--dry-run` does not guarantee

- **Subprocess containment.** A child process spawned outside
  `sideeffect.Exec` (or by a tool the command shells out to) makes
  its own decisions. We print the argv and skip invocation; we do
  not chase children.
- **Compound state correctness.** A `dryrun.HTTP.POST` returning
  a synthetic `201 Created` with empty body means
  create-then-read flows work in dry-run only as deeply as the
  synthesised state goes. Print a banner in your command when in
  dry-run mode so users mentally discount downstream output.
- **Coverage of un-migrated code paths.** A command's RunE that
  bypasses `sideeffect.FS` and calls `os.WriteFile` directly is
  invisible to the swap. Migrate every mutating call site.

## Tier-driven default: every `write|destructive` leaf inherits `--dry-run`

Replaces the original default-deny opt-in. The
`kit/side-effect` tier kit already validates is the single source
of truth. Adopters who follow that spec get `--dry-run`
support automatically; the rare command that cannot honor it
declares `cli.OptOutDryRun(cmd)` with a doc-comment explaining
why.

The pilots in `cmd/kit/...` (`kit init`, `kit symlink`) shipped
under the original opt-in; they now opt in via the side-effect tier alone.
Adopter CLIs (`tlc`, `ctxt`, `wsm`, `hop`) inherit `--dry-run`
support automatically once they sync to the kit version that
includes the tier-driven default, with no migration step required if their leaves
already carry the side-effect tag.

## Related pages

- [`go/runtime/sideeffect/README.md`](../../../go/runtime/sideeffect/README.md): package README
- [cli-api-reference.md](cli-api-reference.md): `cli.SetSideEffect`, `cli.OptOutDryRun`, `cli.SupportsDryRun`
- [go-primitives.md](go-primitives.md): Go primitives index
- [bus-overview.md](../concepts/bus-overview.md#qualifiers-convention): the `Qualifiers` payload convention whose reserved `Mechanism: "dry_run"` slot the dry-run bus fills
