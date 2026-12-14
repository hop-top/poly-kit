# config

## What it answers

How a kit-built CLI loads one typed config struct from layered files, env
and `-c key=value` overrides, writes values back with the right YAML type,
and hot-reloads on a signal. Where the files resolve is `go/core/xdg`; the
`config path | paths` subcommands are `go/console/cli/config`; a typed
schema with wizard, completion and validation is [`pkl/`](pkl/README.md);
schema-agnostic monotonic multi-layer governance (`default | final | narrow | require`)
is [`cascade/`](cascade/README.md).

## Use it when

- load in `PersistentPreRunE` → `config.Load(&cfg, config.Options{...})` fed by `root.ConfigArgs()`
- write a value that has a Go type → `config.SetValue(key, value, scope, opts)`; a genuine string → `config.Set(...)`
- write a value typed from a raw CLI arg → `config.SetValue(key, config.ParseScalar(raw), scope, opts)`
- keep a committed project file from setting secrets or widening a policy → `Options.Project: &config.ProjectRules{...}` (forbidden keys, narrow-only lists)
- a key holds a filesystem path → `Options.PathKeys: []string{"data.dir"}`; relative values resolve against the supplying file, not the cwd
- a tool already shipped its own user file (old dir, or another name like `config.json`) → `Options.LegacyUserConfigPaths: []string{config.LegacyDotConfigPath(tool, "config.json")}`; `Options.OnLegacyConfig` for a notice; `config.PathsForToolWithLegacy` for `config paths`
- show where a value came from → `config.LoadWithOrigins(&cfg, opts, keys...)`
- load into a `map[string]any` with nested maps merging across layers → `Options.DeepMergeMaps: true`
- enforce monotonic multi-layer locks, narrowing, requirements, provenance and override checks → [`cascade/`](cascade/README.md)
- hot reload → `r, err := config.New(&cfg, opts, config.WithReloadPublisher(pub))`, read via `Snapshot()`, `go r.WatchSignal(ctx, syscall.SIGHUP)`
- vet a reload before it applies → `config.WithReloadValidate(func(c *Cfg) error { ... })`
- fill computed values after the merge (resolved paths, ports, derived defaults) → `Options.Finalize: config.FinalizeFor(func(c *Cfg) error { ... })`

## Quick start

```go
paths, overrides, err := root.ConfigArgs()
if err != nil { return err }
err = config.Load(&cfg, config.Options{
    UserConfigPath:   userPath,
    ProjectConfigPath: projectPath,
    ExtraConfigPaths: paths,
    Overrides:        overrides,
})
```

## Contract

- Do not register your own `-c` / `--config` flag: the console root owns it as a repeatable flag (extra config file path or dotted `key=value` override). Pass `root.ConfigArgs()` through; never re-read `viper.GetString("config")`.
- Layers merge as yaml.v3 decodes into an existing value: struct fields merge per field at any depth; scalars, slices, each map entry and `any` values are replaced whole; a null clears pointer, slice, map and `any` fields only; a wrong-kind value for a typed field is an error. Pinned by `contracts/config-v1/load.json`.
- `Set` writes every scalar as `!!str`, so `Set("k", "0.9", ...)` emits `k: "0.9"` and a consumer decoding into `float64` fails at the next load. `SetValue` infers the tag from the Go type.
- `ParseScalar` recognises floats, ints, bools and null only; oversized numbers (`9223372036854775808`, `1e400`) and YAML 1.1 lookalikes (`yes`, `on`, `off`, `no`) stay strings.
- `Options.Project` restricts `ProjectConfigPath` only; system, user, `-c` files, env and overrides merge as usual, and precedence is unchanged. A forbidden key (exact, prefix or secret-name segment) returns `*ErrProjectForbidden` naming file, key and the user config path. A `Narrow` list key merges against what the layers below project produced: `Union` adds, `Intersect` keeps entries both sides admit (`Match` defaults to equality). No lower list: the project list stands. Empty `Intersect` returns `*ErrNarrowEmpty`, never "no limit". A null project list cannot clear a lower one.
- Rules match the case-folded key path (`strings.ToLower` per segment, rule and key alike): `Owner_Profile` hits a `owner_profile` rule and `AI: {MODELS: {ALLOW: ...}}` is narrowed by `ai.models.allow`, because viper-based tools lower-case keys on merge. Every case variant present in the project file is narrowed. `ProjectRules.CaseSensitive` turns folding off. Kit's own struct decode is case-sensitive (yaml.v3), so folding only refuses or narrows more, never less.
- A mapping key containing `.` is read as its dotted path. `Forbidden` and `SecretKey` apply to that path. A dotted key overlapping a `Narrow` key is refused (`ErrProjectForbidden.Dotted`): write it nested. Other dotted keys (host names as map keys) pass.
- `Options.PathKeys` (dotted keys, case-folded per segment, `*` matches one segment; value a string or list of strings): a relative value becomes absolute. A file layer resolves against the directory of the file that supplied it, except a project `.tool/config.yaml` (named `config.yaml` inside a dot-directory), which resolves against the project root, the parent of `.tool`; `.tool.yaml` and `tool.yaml` resolve against their own directory. `EnvOverride` changes and `Overrides` (`-c key=value`) resolve against the cwd. Absolute and `~`-prefixed values are left as written; empty stays empty.
- `LoadWithOrigins` returns `map[string]KeyOrigin{Key, Layer, File}`; `Load` is unchanged. Layers: `default`, `system`, `user`, `project`, `extra`, `env`, `override`; `File` is set for file layers. No keys: every leaf (scalars, lists) that reached dst. With keys: those only; a mapping key reports the highest layer beneath it; unset keys are absent. Env is found by diffing dst around `EnvOverride`. Keys dst drops (unknown field, `omitempty`) are not reported.
- `Options.DeepMergeMaps` applies only when dst is `*map[string]any`: nested mappings merge key by key at any depth across defaults, files and overrides (project rules still apply); scalars, lists and nulls replace. Off by default, so the whole-entry rule above and `contracts/config-v1/load.json` (struct dst) are untouched. A struct dst ignores it. Path keys, origin, deep merge and legacy user paths are Go-only; the Rust runner has no counterpart and no vector pins them.
- `Options.LegacyUserConfigPaths`: tried in order only when no file exists at `UserConfigPath`; the first existing regular file is the user layer (merge, `Migrations`, `PathKeys` against its own dir, `LoadWithOrigins` reporting its real path), the rest are not read, and when `UserConfigPath` exists they are ignored entirely. Any format yaml.v3 reads works (JSON included). A candidate that is a directory, unreadable or unparseable is an error naming it, never a fall-through. `""` is skipped; `~` and `~/` expand to home; other entries (relative too) are used as written. Needs a non-empty `UserConfigPath`. No defaults: `OptionsForTool` never adds legacy paths; the tool opts in. `LegacyDotConfigPath(tool, name)` is `~/.config/<tool>/<name>`, the pre-adoption macOS location.
- Legacy file in use: `Get`/`List`/`Load`/`LoadWithOrigins`/reload all read it through one resolver. `OnLegacyConfig(used, canonical)` fires once per `Load`, `LoadWithOrigins` or reload that takes the user layer from a legacy file (after it merged), never from `Get`, `List`, `Set`, `Unset` or path listing. `MigrateOptions.WriteBack` is skipped for the legacy file (it would rewrite another tool's file, possibly JSON, as YAML); in-memory migration still applies. `Set`/`SetValue`/`Unset` on `ScopeUser` write the canonical file seeded from the legacy content (block-style YAML); the legacy file is never touched, and once canonical exists it shadows legacy. `Unset` of an absent key creates nothing.
- `Paths`/`PathsForTool` are unchanged. `PathsForToolWithLegacy(cwd, tool, legacy)` and `WithLegacyUserPaths(chain, legacy)` add `ResolvedPath` entries with `Source` `"user-legacy"` right after `"user"`, `Exists` real; they show every candidate, including ones a present canonical file makes inert. Reload `SourcePaths` carries the file in use in the user slot.
- Reload: fields are immutable unless tagged `reload:"true"`; a changed immutable field returns `*ErrImmutableChanged` and keeps the old snapshot. Treat every `*T` from `Snapshot()` as immutable.
- `Options.Finalize` runs last in every `Load` (after `EnvOverride` and `Overrides`); an error fails the load as `finalize config: ...`. A Reloadable re-runs it on each reload, so the immutable check compares resolved values: resolve in Finalize, not after `Load`, or every reload of a resolved field reads as an immutable change. It must be deterministic for the same reason. `FinalizeFor[T]` is the typed form; loading into any other type is an error (`FinalizeFor[T] got *X`), never a silent skip. `LoadWithOrigins` does not record what Finalize changes.
- Reload order: load (files, env, overrides, Finalize) → validator → immutable check → swap. A failure at any step keeps the old snapshot and Options.
- Reload validator (`WithReloadValidate`): `New` runs it on the initial snapshot and returns its error (no Reloadable); `Reload` runs it on the resolved candidate before the immutable check and the swap, so it also sees candidates the check would refuse, and its error then masks the immutable change. An error keeps the old snapshot and Options, comes back wrapped (`errors.Is`/`As` see it) and publishes `reload_failed` with reason `validation_error`. Its type must be `func(*T) error` for the Reloadable's `T`, a typed nil included; `New` panics otherwise. A nil validator clears an earlier one.
- Finalize and the validator run under the reload lock: they must not call `Reload` or `Options` on the same Reloadable (deadlock); `Snapshot` is safe. `WatchSignal` recovers a panic in either and publishes `reload_failed` with reason `aborted`.
- Reload events `kit.config.snapshot.reloaded` / `kit.config.snapshot.reload_failed` publish only when `WithReloadPublisher` is set; `SourcePaths` order is system, user, project, then `ExtraConfigPaths`.
- Reload events carry no config values by default. `ReloadedPayload.Changed` lists the changed reloadable paths; `Values` holds from/to only for reloadable leaves that are public: tagged `reload:"true,public"`, or below a struct tagged `,public` (mutable or not) without a `,private` in between. `ReloadFailedPayload` carries the vetoing immutable paths in `Offending` and never a value; its `Error` is a fixed summary per reason (`config reload: load failed`, `... validation failed`, `... finalize failed`, `... aborted by a panic`), never the cause text, which only the returned error carries. `ErrImmutableChanged` names paths, not values.

## Neighbours

- [`cascade/`](cascade/README.md): monotonic 4-operator cascade lattice, provenance, and fail-closed override checks.
- [`pkl/`](pkl/README.md): PKL schema, onboarding wizard, completion, value validation.
- `go/core/xdg`: base directories the config paths resolve under.
- `go/console/cli`: owns the global `-c` / `--config` flag.
- `go/console/cli/config`: `config path` / `config paths` subcommands.

## See also

- [Config reference](../../../docs/adopters/reference/config.md): CLI integration, `Set` vs `SetValue`, type coercion, migration, hot reload, bus events
- [Inspect config paths](../../../docs/adopters/guides/inspect-config-paths.md): precedence chain and which file wins
