# config

## What it answers

How does a kit-built Rust tool load one typed config struct from layered YAML files, env and
`-c key=value` overrides, read and write single keys, and hot-reload? Port of Go
`go/core/config`.

## Use it when

- load at startup → `config::load(&mut cfg, &opts)` with `opts` from `options_for_tool("tool")`
- split `-c` tokens → `parse_config_args(&args, &[])` into `extra_config_paths` / `overrides`
- read or write one key → `get`, `list`, `set`, `set_value`, `unset`
- hot reload → `Reloadable::new(cfg, opts, ReloadOptions::default().publisher(bus))`, mutability from `ReloadFields`
- vet a reload before it applies → `Reloadable::with_validate(|c: &Cfg| ...)`
- fill computed values after the merge → `Options::default().finalize_for(|c: &mut Cfg| ...)`
- let events show a reloadable field's values → `Field::leaf("level").reloadable().public()`

## Quick start

```rust
use hop_top_kit::config::{load, Options};

#[derive(Default, serde::Serialize, serde::Deserialize)]
#[serde(default)]
struct Cfg { name: String, port: i64 }

let mut cfg = Cfg::default();
load(&mut cfg, &Options::default()).unwrap();
```

## Contract

- Feature `config`; files, paths, set/unset and reload are off wasm32.
- Merge, precedence, scalar typing and error texts follow Go; deviations are listed in the
  module docs (`hop_top_kit::config`).
- Reload events carry no config values: `reloaded` lists `changed` paths and `values` only for
  public reloadable leaves (`Field::public()`, inherited into structs, `Field::private()` opts
  out); `reload_failed` names the vetoing immutable paths in `offending`, and its `error` is the
  veto text or a fixed per-reason summary, never the cause.
- `finalize` runs last in every `load`, after overrides, and must be deterministic; `finalize_for`
  on the wrong type is an error. A reload runs load (with finalize), the validator, the immutable
  check, then the swap, so resolve in `finalize`, not after `load`.
- `with_validate` checks the current snapshot first. A validator rejection keeps the old snapshot
  and options, fails with `ErrorKind::Validation` and publishes `reload_failed` with reason
  `validation_error`; its error wins over an immutable change. Finalize and the validator must not
  call `reload` or `options` on the same `Reloadable` (deadlock).

## Neighbours

- `yaml/`: the yaml.v3-shaped model underneath
- `hop_top_kit::xdg` (src/xdg/): config home resolution
- `hop_top_kit::bus`: reload events; `EnvLookup` and `Value` implement `ConfigGetter`

## See also

- [`go/core/config`](../../../../go/core/config/README.md), the Go reference
