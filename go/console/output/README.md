# output

## What it answers

How a kit CLI renders one result set in every `--format` (`table`, `json`,
`yaml`, `csv`, `text`) with one column order, and how it reports failures
as a structured error envelope with a pinned exit code. Wrong package when
you need the root flags, theme or handler middleware
(`hop.top/kit/go/console/cli`) or a port for another runtime (see
Neighbours).

## Use it when

- a command prints rows → `output.RegisterFlags(cmd, v)` then `output.Dispatch(cmd, v, data)`
- you need a custom or replaced formatter → `output.Default.Override(f)` or `output.NewRegistry()` + `output.WithRegistry(r)`
- a command streams and must not take `-o` → `output.RegisterFlagsWith(cmd, v, output.DisableOutputFlag())`
- you render a themed table on a TTY → `output.Render(w, output.Table, rows, output.WithTableStyle(root.TableStyle()))`
- a command prints non-rendered bytes under `--format json` → the root reports it; opt out with `kit/raw-output` ([guard](../../../docs/adopters/reference/output.md#unrendered-output-guard))
- you return a failure with an exit code → `output.NotFoundError(msg)` or `output.WrapError(err, code, exit)`

## Quick start

```go
output.RegisterFlags(cmd, v)
// ...
return output.Dispatch(cmd, v, data)
```

## Contract

- Column order and header names come from `table:""` tags in struct
  declaration order; `--cols` reorders as well as selects; `header == key`;
  zero rows emits nothing; `priority` hides columns on overflow and never
  reorders them. Full rules and the per-runtime capability table:
  [Column ordering](../../../docs/adopters/reference/output.md#column-ordering).
- Error constructors pin code, exit and transience; the retained error
  never reaches the wire. `ExitCodeForClass` is the table — read it
  rather than a list in prose, including this one: the line that used to
  sit here named eight classes and had already gone stale on
  `CONSENT_REFUSED` 7 and `PREREQUISITE` 70. Constructor table and
  `errors.Is` semantics:
  [Errors](../../../docs/adopters/reference/output.md#errors).
- The resolved format has one accessor for commands that branch on it:
  `cli.ActiveFormat(cmd, v)`. `--format` is bound to the root's viper,
  not the global one, so `viper.GetString("format")` returns nothing
  under a kit root; `ActiveFormat` reads the flag off `cmd` first.
- The cross-runtime fixtures in `sdk/tests/cross-lang/` compare column
  order re-parsed from each runtime's output, never raw bytes.

## Neighbours

- [`envelope/`](envelope/README.md): the error envelope itself, as a leaf
  with no lipgloss — import it from library code that must not link the
  renderers; every name is aliased back into this package
- `hop.top/kit/go/console/cli`: registers these flags on the root, wraps
  handler errors with `WrapError`, exposes `Root.TableStyle()`
- [`sdk/ts/src/output`](../../../sdk/ts/src/output/README.md),
  [`sdk/py/hop_top_kit/output`](../../../sdk/py/hop_top_kit/output/README.md),
  [`sdk/rs/src/output`](../../../sdk/rs/src/output/README.md),
  [`sdk/experimental/php/src/Output`](../../../sdk/experimental/php/src/Output/README.md):
  the ports carrying a `ColumnSpec` list

## See also

- [Output API reference](../../../docs/adopters/reference/output.md):
  public API table, quickstart variants, column ordering, errors
- [Go CLI API reference](../../../docs/adopters/reference/cli-api-reference.md)
