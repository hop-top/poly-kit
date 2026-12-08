# cascade-v1

## What it answers

How `kit/core/config/cascade` resolves multi-layer YAML/JSON configuration through its monotonic 4-operator lattice (`default`, `final`, `narrow`, `require`), records per-key provenance and enforcement decisions, enforces non-leaf key restrictions, and validates explicit runtime overrides fail-closed. File discovery and typed app loading stay in `config-v1`.

## Use it when

- you add or change cascade merge, directive, or override behaviour in any port: add a vector first, then make every runner pass it
- you port `config/cascade` to another SDK (TypeScript, Python, Rust): load `vectors.json` before anything else

## Quick start

```sh
make test-parity-cascade
# or directly in Go:
go test ./go/core/config/cascade/ -run '^TestConformanceCascade' -count=1
```

## Contract

Go is canonical. The vectors are the source of truth: a runner failure means the implementation drifted, not that a vector should be edited. Every file carries `version: "v1"` and a `description` stating the rules it pins. Runners are strict: unknown fields, a `version` other than `"v1"`, and any `.json` file in this directory that no runner consumes all fail the run.

### vectors.json

Top-level fields: `version` (`"v1"`), `description`, `cases[]`. Each case has:

| Field | Schema |
|-------|--------|
| `name`, `description?` | unique case name and optional summary |
| `schema?` | `{non_leaf_forbidden?: string[], non_leaf_policy?: "reject" \| "strip", fields?: FieldRule[], inline_directives?: InlineDirective[]}` |
| `layers[]` | `{source, leaf?, data?, yaml?, final?, narrow?, require?}` in outermost-to-innermost order; `yaml` is parsed via raw YAML parsing without struct zero-value loss |
| `expect` | `{error?}` or `{effective, layers, final_locks?, narrowed_by?, required_by?, provenance, decisions?}` |
| `validate_overrides?` | `[{name, overrides: [{flag?, path, op?, value?}], ok, error?}]` run against the resolved result |

`FieldRule`: `{path, kind?, order?, matcher?, disallow_empty?, selector_path?, alt_match_field?}`. `kind` is `"scalar"` (default), `"ordered_enum"`, `"ordered_bool"`, `"ceiling"`, `"set"`, or `"catalog_map"`.

`InlineDirective`: `{path, mode, target_path, invert_bool?, strip_from_effective?}`.

Named `set` matchers (`FieldRule.matcher`):

- `"exact"` (default when omitted): `pattern == value`
- `"prefix"`: `value` starts with `pattern`
- `"glob"`: `*` matches zero or more of any character; all other characters match literally

Error expectations:

- `expect.error`: `{kind, layer?, key?, path?, governed_by?}` where `kind` is `"forbidden_key"` (`layer`, `key`), `"narrow_empty"` (`layer`, `path`, `governed_by`), `"parse_error"`, or `"resolve_error"`.
- `validate_overrides[].error`: `{kind: "override_error", flag?, path, mode, governed_by}`.

Omitted `final_locks`, `narrowed_by`, `required_by`, and `decisions` assert empty maps/lists. Decisions compare exact ordered `(kind, path, layer, governed_by)`; human-readable `reason` text is non-empty but not pinned verbatim. `effective` values compare after JSON-compatible numeric/slice normalization (preserving `false`, `0`, `""`, `null`, and key presence).

## Runners

| Port | Runner |
|------|--------|
| Go | `go/core/config/cascade/conformance_test.go` (`TestConformanceCascade`) |

## See also

- [`go/core/config/cascade/README.md`](../../go/core/config/cascade/README.md)
- [`contracts/config-v1/README.md`](../config-v1/README.md)
