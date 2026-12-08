# cascade

## What it answers

How to resolve multi-layer YAML/JSON configuration through a monotonic
4-operator lattice (`default`, `final`, `narrow`, `require`) with per-key
provenance, enforcement decisions, and fail-closed runtime override validation.
File discovery and typed single-app loading are `go/core/config`; PKL schemas
and wizards are `go/core/config/pkl`.

## Use it when

- parse raw YAML/JSON layers preserving explicit `false`, `0`, `""`, and `null` -> `cascade.ParseYAML` / `cascade.ParseFile`
- unwrap an optional root section key before layering -> `cascade.UnwrapKey(raw, "section")`
- merge outermost-to-innermost layers with monotonic locks, narrowing, and requirements -> `cascade.Resolve(layers, schema)`
- decode the resolved effective map into a typed Go struct -> `cascade.Decode(res, &cfg)`
- validate explicit CLI or API overrides fail-closed against resolved governance -> `cascade.ValidateOverrides(res, schema, overrides)`
- reject or strip forbidden keys on non-leaf layers -> `Schema.NonLeafForbidden` + `Schema.NonLeafPolicy`

## Quick start

```go
schema := cascade.Schema{
    Fields: []cascade.FieldRule{
        {Path: "security.isolation", Kind: cascade.KindOrderedEnum, Order: []string{"none", "process", "container", "pod"}},
        {Path: "limits.timeout", Kind: cascade.KindCeiling},
        {Path: "tools.deny", Kind: cascade.KindSet},
    },
}
res, err := cascade.Resolve([]cascade.Layer{
    {Source: "org", Data: orgMap, Narrow: []string{"security.isolation", "limits.timeout"}, Require: []string{"tools.deny"}},
    {Source: "profile", Leaf: true, Data: profileMap},
}, schema)
if err != nil { return err }
if err := cascade.ValidateOverrides(res, schema, overrides); err != nil { return err }
```

## Contract

- Layers resolve outermost to innermost without mutating caller input maps. Raw YAML parsing avoids struct round-trips so omitted keys inherit while explicit `false`, `0`, `""`, and `null` override under `ModeDefault`.
- Governance is monotonic: an outer owner in `Locks`, `NarrowedBy`, or `RequiredBy` is never replaced by an inner layer, and `ModeFinal` dominates `ModeNarrow` and `ModeRequire`.
- `ModeFinal` ignores inner changes at the locked path or any descendant (recording `DecisionIgnoredFinal`) while still merging unlocked sibling keys.
- `ModeNarrow` ratchets monotonically by `FieldKind`: `KindOrderedEnum` clamps below floor and errors on unknown tokens; `KindOrderedBool` ratchets `false < true`; `KindCeiling` tightens positive numeric or `time.ParseDuration` upper bounds; `KindSet` intersects via `FieldRule.Match` (default exact equality) and returns `*NarrowEmptyError` when `DisallowEmpty` empties a non-empty outer set; `KindCatalogMap` drops unlisted keys, merges unlocked subfields of allowed entries recursively, and clamps paired `SelectorPath` changes that match neither a catalog key nor `AltMatchField`.
- `ModeRequire` unions `KindSet` entries (preserving all outer entries and recording `DecisionMergedRequire` when omitted) and refuses clearing required scalars or maps to `nil`/empty.
- `ExtractLayerDirectives` reads top-level `final`, `narrow` (bool or non-empty string slice), and `require` (non-empty string slice), plus `Schema.InlineDirectives` with `*` single-segment wildcards, `$1` target captures, `InvertBool`, relative slice subpaths, and optional `StripFromEffective`.
- `Schema.NonLeafForbidden` runs on every layer with `!Layer.Leaf`: `NonLeafReject` (default) returns `*ForbiddenKeyError`; `NonLeafStrip` removes matching keys and records `DecisionStrippedNonLeaf`.
- `ValidateOverrides` checks explicit `OpSet`, `OpClear`, and `OpRemove` overrides fail-closed against `ModeFinal`, `ModeNarrow` (including narrowed catalog selectors), and `ModeRequire`, returning `*OverrideError` on violation.

## Neighbours

- [`config`](../README.md): layered CLI config loader, `SetValue`, path keys, and hot reload.
- [`pkl`](../pkl/README.md): PKL schema parsing, onboarding wizard, and completion.

## See also

- [config/README.md](../README.md)
