# Output API Reference

> Reference for `hop.top/kit/go/console/output`: the `--format`
> renderer behind every kit CLI. Built-in formatters: `table`, `json`,
> `yaml`, `csv`, `text`. Go is the reference implementation of the
> cross-runtime column contract; the TS, Python, Rust and PHP ports
> mirror it.

## Public API

| Symbol                         | Purpose                                         |
|--------------------------------|-------------------------------------------------|
| `Formatter` (interface)        | Encode `data` to an `io.Writer`                 |
| `OptionSpec`                   | Describes one `--format-opt` key                |
| `Options` / `ParseOptions`     | Validated option map + parser                   |
| `Registry` / `NewRegistry`     | Formatter container                             |
| `Default`                      | Package-level `Registry`; built-ins register here |
| `RegistryOption`               | Functional option for `RegisterFlagsWith`       |
| `WithRegistry(r)`              | Bind flags to a custom `Registry`               |
| `DisableOutputFlag()`          | Suppress `--output` / `-o`                      |
| `RegisterFlags(cmd, v)`        | Add the standard output flag set                |
| `RegisterFlagsWith(cmd, v, …)` | Same, with options                              |
| `Dispatch(cmd, v, data)`       | Resolve flags and render                        |
| `Render(w, format, data)`      | Backward-compat shim (no flag awareness)        |
| `TableHeaders(t)`              | Reflect-based header list for a struct type     |
| `WithTableStyle(s)`            | Render-call opt-in to lipgloss-backed table (TTY only) |
| `TableStyle`                   | Theme-data envelope used by `WithTableStyle`    |
| `RowEmphasis(i, kind)`         | Mark row `i` for primary/secondary/muted color  |
| `EmphasisKind`                 | Enum: `EmphasisNone/Primary/Secondary/Muted`    |
| `Error`                        | Structured error envelope (code, message, exit code) |
| `WrapError(err, code, exit)`   | Build an envelope that retains `err` for `errors.Is` |
| `(*Error).Retaining(err)`      | Copy of the envelope that also retains `err`    |

Format keys are also exposed as constants: `Table`, `JSON`, `YAML`,
`CSV`, `Text`.

## Adopter quickstart

Plain wiring (uses `Default`, all built-ins registered):

```go
output.RegisterFlags(cmd, v)
// ...
return output.Dispatch(cmd, v, data)
```

Replace a built-in:

```go
output.Default.Override(myJSONFormatter{})
```

Isolated registry (e.g. multi-CLI binary):

```go
r := output.NewRegistry()
r.Register(output.JSONFormatter{}) // pseudo: register what you need
r.Register(myFancyFormatter{})
output.RegisterFlagsWith(cmd, v, output.WithRegistry(r))
return output.Dispatch(cmd, v, data)
```

Stream-only command (no `-o`):

```go
output.RegisterFlagsWith(cmd, v, output.DisableOutputFlag())
```

Themed tables (lipgloss-backed; TTY-only — non-TTY writers stay
on the plain tabwriter renderer):

```go
output.Render(w, output.Table, rows,
    output.WithTableStyle(root.TableStyle()),
    output.RowEmphasis(0, output.EmphasisPrimary),
)
```

`TableStyle` takes `color.Color` values directly so the package
stays a leaf. Adopters using `kit/console/cli` should call
`Root.TableStyle()` to lift colors from the active theme.

## Column ordering

This package is the reference implementation of the cross-runtime column
contract. Go needs no `ColumnSpec` type: a row is a struct, and the
`table:""` tags in declaration order *are* the spec. The four payload
SDKs (TS, Python, Rust, PHP) carry a `ColumnSpec` list because a map has
no declaration order to read.

Five rules bind every runtime.

**1. Default order.** Column order and header names come from the
`table:""` tags in struct field declaration order. `TableHeaders(t)`
returns exactly that list.

```go
type task struct {
    Name   string `json:"name"   yaml:"name"   table:"name,priority=9"`
    Count  int    `json:"count"  yaml:"count"  table:"count,priority=7"`
    Status string `json:"status" yaml:"status" table:"status,priority=5"`
}

output.Render(w, output.Table, []task{{"alpha", 3, "ready"}, {"beta", 8, "held"}})
```

```text
name   count  status
alpha  3      ready
beta   8      held
```

Fields with no `table:""` tag, or `table:"-"`, never appear.

**2. `--cols` reorders as well as selects.** The user's sequence wins
over declaration order: `--cols status,name` renders `status` then
`name`, in every format. `filterColumns` walks the requested names and
emits in that order, and `json`/`yaml` project through an ordered
carrier (`orderedmap.go`) rather than a plain map, so key order survives
serialization too.

**3. `header == key`.** One name labels the column, matches `--cols`,
and locates the value. Go cannot express a split: a `table:""` tag
supplies the header while the value comes from the struct field it sits
on. That inexpressibility is the *reason* the rule is universal — no SDK
may carry a capability the reference runtime cannot mirror, so the
payload SDKs reject a `ColumnSpec` whose `key` differs from its
`header`.

**4. Zero rows emits nothing** — not even a bare header row. Emptiness
is decided by row count, never column count.

```go
output.Render(w, output.Table, []task{})  // writes nothing at all
```

**5. `priority` hides columns on overflow; it never reorders them.**
`table:"name,priority=9"` marks a column as worth keeping when the
terminal is too narrow. `selectVisibleColumns` (renderer.go:290) drops
the lowest-priority column repeatedly until the row fits, breaking ties
rightmost-first (`lowestPriorityIndex`, renderer.go:314); the tag itself
is parsed by `parseTableTag` (renderer.go:262), which defaults missing
values and clamps to `[0,9]`. Surviving columns keep their relative
order. This is a Go-only feature today.

**6. Width fitting only happens on a terminal; `id` columns are never
ellipsized.** When the writer is not a terminal (pipe, file, buffer),
every column renders with every cell whole, so `cmd | grep <id>` works.
On a terminal, overlong cells are ellipsized widest-first to fit, except
columns tagged with the bare `id` option, which keep their full width:
`table:"ID,priority=9,id"`. Other columns shrink first; if the `id`
columns plus the others' minimum widths still overflow, non-`id` columns
drop lowest priority first, and `id` columns only after all of those.
`id` is Go-only and independent of `priority`.

### Go vs the payload SDKs

| Capability | Go (reference) | py / ts | rs / php |
|---|---|---|---|
| Column order source | `table:""` tags, declaration order | `ColumnSpec` list order | `ColumnSpec` list order |
| `priority` hide-on-overflow | implemented (renderer.go:262, :290, :314) | accepted, stored, ignored | accepted, stored, ignored |
| `header != key` | inexpressible via `table:""` | rejected at construction | rejected at construction |
| json/yaml key order | follows the resolved order (via `orderedmap.go`) | follows the resolved column order | follows the resolved column order |
| `--cols` reorders | yes, all five formats | yes | yes |
| Built-in formats | `table`, `json`, `yaml`, `csv`, `text` (+ `human`) | same five | same five |
| Ordered columns on the template path | `.Cols` (dispatch.go:299-306) | `cols` | `{*}` (php); none (rs) |

### Conformance status

All five rules hold in Go across all five formats. All five built-in
formats exist in all five runtimes: rs ships `csv.rs` and `text.rs`
under `sdk/rs/src/output/builtins/` (registered in
`builtins.rs`), php ships `CsvFormatter.php` and `TextFormatter.php`
under `sdk/experimental/php/src/Output/Formatter/Builtin/`, and both
SDKs test all five. The fixture set
`sdk/tests/cross-lang/expected/ordering.json` also pins `human` in go
and rs; py, ts and php have no such formatter and carry the
`py-ts-php-no-human` skip entry.

One gap remains open in the payload SDKs, and matters when writing
portable code:

- **rs has no ordered-column affordance on the `--template` path.**
  Go exposes `.Cols` and py and ts expose `cols`; php has a `{*}`
  placeholder yielding pre-joined values. The spelling for rs is an open
  decision.

The cross-runtime fixtures at `sdk/tests/cross-lang/` execute this
contract against all five runtimes. They compare the **column order
re-parsed from each runtime's own output**, never raw bytes: table
padding and YAML block style differ legitimately between runtimes, so
byte comparison was never viable. Byte-level formatting parity is
therefore pinned by each SDK's own unit tests, not by the cross-language
suite. `csv` output agrees byte-for-byte across go/py/ts in the default
LF mode; the `crlf` option exposes known quoting divergences.

## Errors

`Error` is the structured envelope rendered by `RenderError`. Every
standard code has a constructor that pins its exit code and transience
class, so adopters never hand-roll the numbers:

| Constructor | Code | Exit | Transience |
|---|---|---|---|
| `GenericError(msg)` | `GENERIC` | 1 (`ExitGeneric`) | permanent |
| `UsageError(msg)` | `USAGE` | 2 | permanent |
| `NotFoundError(msg)` | `NOT_FOUND` | 3 | permanent |
| `ConflictError(msg)` | `CONFLICT` | 4 | permanent |
| `UnauthorizedError(msg)` | `UNAUTHORIZED` | 5 | permanent |
| `TransientError(msg)` | `TRANSIENT` | 6 (`ExitTransient`) | transient |
| `ConsentRefusedError(msg)` | `CONSENT_REFUSED` | 7 (`ExitConsentRefused`) | transient |
| `RateLimitedError(msg)` | `RATE_LIMITED` | 64 (`ExitRateLimited`) | transient |
| `ProvenanceMissingError(detail)` | `PROVENANCE_MISSING` | 65 (`ExitProvenanceMissing`) | permanent |
| `PrerequisiteError(msg)` | `PREREQUISITE` | 70 (`ExitPrerequisite`) | transient |

These numbers predate the 12-factor AI-CLI spec: they come from an older
cross-tool convention kit already implemented. The spec has since been
aligned to them, so kit and the spec now agree on 0-6 — including
`CONFLICT` 4 and `UNAUTHORIZED` 5, which an earlier draft of the spec had
in the opposite order. An older copy of that draft is not a mismatch to
fix here.

The TS, Python, Rust and PHP ports mirror this table, constructor for
constructor, and pin it in their own test suites. Kit's Go tree is the
reference: `envelope.ExitCodeForClass` is the single source of truth, and
`envelope.ExtensionBand()` records the >6 band so a new slot cannot
silently collide.

`CONSENT_REFUSED` and `UNAUTHORIZED` both mean "kit declined to run the
command", but they differ in what clears them, which is why they carry
different exit codes. `UNAUTHORIZED` is permanent: the caller lacks
credentials, or a policy forbids the operation, and retrying the same
invocation cannot help. `CONSENT_REFUSED` is transient: a confirmation
gate declined (`--confirm=no`, the non-TTY default, a missing or
mismatched `--confirm-token`, or `N` at the prompt), and re-invoking
with `--confirm=yes` or the matching token clears it. An agent can act
on `$?` alone without parsing the envelope.

`PREREQUISITE` marks a declared external dependency kit could not
contact: nothing listening on the configured endpoint, connection
refused, dial timeout. It separates two things that otherwise both land
on exit 1. `GENERIC` means stop — the failure is uncharacterized and a
retry may make matters worse. `PREREQUISITE` means the invocation was
correct and kit's own logic never ran, so the caller repairs the
environment (starts the datastore, opens the port) and re-runs the
identical command.

It is also deliberately not `TRANSIENT`. `TRANSIENT` says a retry may
clear the failure on its own; a dependency that is not running never
comes up by itself, so a backoff loop against it exhausts its budget
and fails anyway. `PREREQUISITE` tells the caller to stop backing off
and surface the problem to an operator. Both classify `transient` — the
exit code is what distinguishes them.

Keep the class narrow, or it stops carrying one answer: a missing
binary is `NOT_FOUND`, an unsupported platform is `USAGE` or `GENERIC`,
a dependency that answered and then failed is `GENERIC`, and one that
was never configured is `USAGE`. Only the contact failure belongs here.
For a prerequisite that genuinely cannot be satisfied on the current
host, override with `.WithTransience(output.TransiencePermanent)`.

Note that a driver can only classify this at whichever call first
attempts contact, and that is not always `Open`. kit's own tidb kv
driver forces the connection with an explicit ping at open time, while
etcd's `clientv3.New` returns before connecting at all and reaches the
server only on first use.

Build it with a struct literal when there is no underlying error:

```go
return &output.Error{
    Code:     output.CodeNotFound,
    Message:  "workspace not found",
    ExitCode: 3,
}
```

Use `WrapError` when converting an existing error, so callers can still
classify it by sentinel:

```go
return output.WrapError(err, output.CodeGeneric, 1)
```

The retained error is unexported and never reaches the wire — JSON and
YAML output is byte-identical either way. `Cause` remains the
human-readable serialized form; the retained error is the
machine-matchable one.

`kit/console/cli` wraps handler failures this way, so sentinels survive
the RunE middleware boundary:

```go
if err := root.Execute(); err != nil {
    if errors.Is(err, myPkg.ErrNoConfig) { // matches through the envelope
        // ...
    }
}
```

`errors.As` still reaches `*output.Error` itself, so renderers can pull
the exit code and suggested fix off it.

Adopter errors implementing `AsCLIError() *output.Error` are rendered as
the envelope they return, and the middleware reattaches the originating
error via `Retaining` so `errors.Is` survives that path too. `Retaining`
copies rather than mutates, so returning a shared package-level envelope
from `AsCLIError` stays safe.

## Unrendered-output guard

Rendering is opt-in per command, so a command can accept `--format json`
and still print prose. The root command's RunE middleware reports it.

When a command runs under a structured `--format` (`json`, `yaml`,
`csv`, or any other registered formatter; not `table`, `text`, `human`)
its stdout writer is wrapped. `output.Dispatch`, `output.Render` and
`output.RenderFormatHelp` write past the wrapper (`output.Rendered`),
so only bytes that bypassed the renderer are counted. If any were:

- default: one line on stderr naming the command path; stdout and the
  exit code are untouched.
- strict: the same diagnostic, rendered as the standard error envelope
  (`USAGE`, exit 2), and the command fails. A command that already
  failed keeps its own error.

A command that writes nothing to stdout is skipped. Human formats are
never wrapped, so the guard costs nothing there. Output is passed
through as written, never buffered.

| Control | Where |
|---------|-------|
| `KIT_STRICT_OUTPUT=1` (`true`, `yes`, `on`) | environment, any kit tool |
| `cli.Config{StrictOutput: true}` | adopter, when building the root |
| `kit/raw-output: "true"` (`cmdmeta.KeyRawOutput`) | per command: stdout is intentionally not a rendered document (interactive, streaming, child-process passthrough, raw artifact such as a generated script) |

Exempt without a marker: cobra's `help` and `completion` commands;
help and version output never reach RunE.

Caught: writes through `cmd.OutOrStdout()` of the running command
(`fmt.Fprintf(cmd.OutOrStdout(), ...)`, `cmd.OutOrStdout().Write`).
Not caught: writes to `os.Stdout` (`fmt.Println`, a child process
wired to `os.Stdout`), writes to another command's writer
(`cmd.Root().OutOrStdout()`), output sent to an `--output` file, and a
format selected only by an `--output` extension.

## Related pages

- [`cli-api-reference.md`](cli-api-reference.md): the CLI factory that registers the output flags and wraps handler errors
- [`go-primitives.md`](go-primitives.md): where `output` sits among the Go primitives
- [`../guides/getting-started-cli.md`](../guides/getting-started-cli.md): output wiring in a first tool
- Ports: [`sdk/ts/src/output`](../../../sdk/ts/src/output/README.md), [`sdk/py/hop_top_kit/output`](../../../sdk/py/hop_top_kit/output/README.md), [`sdk/rs/src/output`](../../../sdk/rs/src/output/README.md), [`sdk/experimental/php/src/Output`](../../../sdk/experimental/php/src/Output/README.md)
