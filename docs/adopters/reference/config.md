# Config Reference

> Hierarchical configuration loading and validation
> (`hop.top/kit/go/core/config`): the `-c` / `--config` wiring, layer
> merge rules, typed writes with `Set` vs `SetValue`, `ParseScalar`
> coercion rules, and signal-driven hot reload with `Reloadable[T]`.

## Who this is for

Go authors of kit-built CLIs loading a typed config struct from layered
files, env and overrides, writing values back from a `config set`
command, or reloading on `SIGHUP` without restarting.

## Kit CLI integration

Kit-powered CLIs should not register their own `-c` / `--config` flag. The
console root already owns that global as a repeatable flag, where each token is
either an extra config file path or a dotted `key=value` override.

Adopters should keep the command-side wiring to the same few lines:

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

Values computed from the merged config (paths resolved against a data
dir, derived ports, defaults that depend on other keys) belong in
`Options.Finalize`, which `Load` runs last, after `Overrides`:

```go
opts.Finalize = config.FinalizeFor(func(c *AppConfig) error {
    if c.DataDir == "" {
        c.DataDir = filepath.Join(xdgData, "app")
    }
    return nil
})
```

An error fails the load as `finalize config: ...`. Every `Load` runs it,
including each hot reload, so resolve there rather than after `Load`
returns: a reload compares its candidate against the live snapshot, and
a value filled only at startup reads as an immutable change. For the
same reason it must be deterministic: a finalizer that resolves the
same input to different values (a timestamp, a random port) makes every
reload of an immutable field fail. `FinalizeFor` fails the load when
the destination is not `*AppConfig`; it never skips silently.

If a product has a compatibility wrapper around this package, expose one
adapter there and pass `root.ConfigArgs()` through directly. Avoid reading
`viper.GetString("config")` or re-parsing the flag in each binary; that loses
repeatable config layers and key overrides, and can collide with Kit's built-in
flag registration.

## Legacy user config locations

A tool that shipped its own loader before adopting this package can keep
its users' existing file. List the old locations in order:

```go
opts := config.OptionsForTool("mytool")
opts.LegacyUserConfigPaths = []string{
    config.LegacyDotConfigPath("mytool", "config.json"), // ~/.config/mytool/config.json
    config.LegacyDotConfigPath("mytool", "config.yaml"),
}
opts.OnLegacyConfig = func(used, canonical string) {
    fmt.Fprintf(os.Stderr, "mytool: reading %s; new location is %s\n", used, canonical)
}
```

- Consulted only when no file exists at `UserConfigPath`. The first existing
  regular file becomes the user layer: same merge, `Migrations`, `PathKeys`
  (relative values resolve against the legacy file's directory) and
  `LoadWithOrigins` entries (`File` is the legacy path). Later candidates are
  not read; when `UserConfigPath` exists, none are.
- The file may be any format yaml.v3 parses, JSON included.
- A candidate that is a directory, unreadable or unparseable is an error
  naming it; the next candidate is not tried.
- `""` is skipped, `~` and `~/` expand to the home directory, other entries
  (relative too) are used as written. An empty `UserConfigPath` disables the
  user layer and the legacy list with it.
- `OnLegacyConfig(used, canonical)` fires once per `Load`, `LoadWithOrigins`
  or `Reloadable` reload that uses a legacy file, not from `Get`, `List`,
  `Set`, `Unset` or path listings.
- `MigrateOptions.WriteBack` never rewrites a legacy file; the migration
  still applies in memory.
- `Set`, `SetValue` and `Unset` on `ScopeUser` write `UserConfigPath`,
  seeded from the legacy file's content first, so an unset key stays unset.
  The legacy file is never modified, moved or deleted. Once the canonical
  file exists it shadows the legacy one.
- `config.PathsForToolWithLegacy(cwd, tool, legacy)` (or
  `config.WithLegacyUserPaths(chain, legacy)` for a marker-parameterized
  chain) lists the candidates as `user-legacy` entries after `user`.
  `Paths` and `PathsForTool` are unchanged. Project markers have no
  equivalent.
- A CLI built on `cli.Root` declares the list once, as
  `cli.Config.LegacyUserConfigPaths`. `serve` reads the user file's
  `services.*` block from the same effective file
  (`config.EffectiveUserPath(opts)` returns it and whether it is a legacy
  file), and `kitcliconfig.WithRootConfig(cfg)` gives `config path` /
  `config paths` a chain with the `user-legacy` entries, so `config path`
  prints the legacy file while it is the one in use. The tool's own loader
  takes the list from `cfg.ConfigOptions()` (`cfg.ConfigOptionsFrom(cwd)`
  with an explicit directory): `Options` for `cfg.Name` with system, user
  and project paths (`ProjectMarker` when set) and the legacy list. Set
  `Defaults`, `Migrations`, `OnLegacyConfig` or `Viper` on the returned value:

  ```go
  opts := rootCfg.ConfigOptions()
  opts.Defaults = defaults
  err := config.Load(&cfg, opts)
  ```

  An empty `Name` returns zero `Options`; an empty list means no legacy
  lookup. A host with its own resolver passed to `kitcliconfig.WithResolver`
  adds the list with `config.WithLegacyUserPaths(chain, legacy)`.

## Layer merge rules

Each layer (defaults, files, `-c` overrides) decodes into the same struct
with yaml.v3, so what a later layer does depends on the target field's type:

| Target field | Later layer's value |
|--------------|---------------------|
| struct | merges field by field, at any depth |
| scalar | replaces; a null leaves it unchanged |
| slice | replaces whole (`[]` empties it); a null clears it |
| `map[K]V` | keys merge; each entry is replaced whole, even when `V` is itself a map; a null clears the map |
| `any` | replaces whole; a null clears it |
| typed field given the wrong kind (a map into a `string`) | decode error naming the file |

To get a nested merge, declare the nested block as a struct, not as
`map[string]any`. The shared vectors in `contracts/config-v1/load.json` pin
these rules for every port.

The TypeScript `load` from `@hop-top/kit/config` has no field types, so it
merges every plain object recursively (Go's struct rule), replaces arrays
and scalars, and lets a null clear objects and arrays but not scalars.
Unlike Go, a value of a different kind replaces the earlier one instead of
failing, and a nested object is merged where Go would replace a map entry or
an `any` value.

The Python `load` from `hop_top_kit.config` merges a plain `dict` the same
way as the TypeScript defaults: nested dicts merge key by key at every
depth, lists and scalars are replaced, and a null clears a dict or list but
leaves a scalar. It runs the struct-field vectors of
`contracts/config-v1/load.json` in `sdk/py/tests/test_config.py`.

These are the TypeScript defaults. `mergeLayers(layers, opts)` applies them
to objects you already parsed, and `load(dst, {merge, parse})` takes the
same options plus a parser for non-YAML files (one function for every file,
or a map from lowercased extension, `""` for an extensionless dotfile). The
options act only where a later layer's key meets an existing one; anything
else is copied as is:

| Option | Default | Alternatives |
|--------|---------|--------------|
| `nullPolicy` | `"clear"`: the rule above | `"keep-lower"`: a null is skipped, so the earlier value stays and an absent key stays absent |
| `maxDepth` | `Infinity`: merge at every depth | `n`: merge objects up to `n` levels below the root, replace deeper ones (`1` merges `db` but replaces `db.opts`; `0` is `Object.assign`) |
| `arrayPolicy` | `"replace"` | `"concat"`; `"union"` (first of equal items wins; objects and arrays compare by content) |
| `arrayPolicyByPath` | none | dotted path (`"scope.hints"`, split on every dot like Go's keys) to a policy or a `(lower, higher, path)` function; a `*` segment matches any one key (`"scopes.*.hints"`) |

In `arrayPolicyByPath`, only a whole `*` segment is a wildcard: it matches
exactly one key, never zero or several, so a pattern only matches paths
with the same number of segments. `a*` is a literal key and `**` throws.
When several entries match a path, the exact path wins, then the pattern
with the fewest `*`, then the lexically smallest pattern (UTF-16 order, so
`*.b.c` beats `a.*.c`). A function entry receives the concrete path
(`scopes.dev.hints`), not the pattern.

`envOverride` runs after the merge and assigns plainly; no policy applies
to it. Go, Python and Rust have no equivalent options.

Both ports bound alias expansion per file. Go fails with `yaml: document
contains excessive aliasing` once more than 100 nodes were decoded inside
alias expansions and more than 1000 in total, and the share inside aliases
exceeds 0.99 (up to 400k nodes, falling linearly to 0.10 at 4M); it counts
only fields the target reads, so aliases under ignored keys cost nothing.
TypeScript applies the same budget to every key, since it has no target,
and throws `config: failed to parse <path>: document contains excessive
aliasing`. TypeScript also caps nesting at 100 collections, counted through
aliases (`config: failed to parse <path>: nesting exceeded maxDepth (100)`);
Go's parser allows 10000 levels of text nesting.

## Project-layer restrictions

A project file is committed next to the code, so a repo you clone can set
keys the file's author should not control. `Options.Project` takes a
`*ProjectRules` that applies only to `ProjectConfigPath` (the nearest cwd or
walked-up project marker). System, user, `-c` files, env and `-c key=value`
overrides are never checked, and the precedence order does not change.

```go
err := config.Load(&cfg, config.Options{
    UserConfigPath:    userPath,
    ProjectConfigPath: projectPath,
    Project: &config.ProjectRules{
        Forbidden: []string{"owner_profile", "bos"},
        SecretKey: regexp.MustCompile(`(?i)secret|token|passw|api[_-]?key`),
        Narrow: []config.NarrowKey{
            {Key: "ai.models.deny", Mode: config.Union},
            {Key: "ai.models.allow", Mode: config.Intersect, Match: globMatch},
        },
    },
})
```

| Rule | Behaviour |
|------|-----------|
| `Forbidden` | Exact dotted key or prefix on whole segments (`bos` forbids `bos` and `bos.url`, not `bosun`). Load returns `*ErrProjectForbidden` with `File`, `Key` and a `Suggestion` naming `UserConfigPath`. |
| `SecretKey` | Regexp matched against each key segment; a hit is forbidden the same way (`Secret` is true). |
| `Narrow` + `Union` | Deny-style list: project entries are added to the list the lower layers produced, without repeats. |
| `Narrow` + `Intersect` | Allow-style list: a project entry survives when a lower entry admits it, a lower entry when a project entry admits it, so the result never permits more than the lower list. `Match(pattern, value)` defaults to equality; pass a glob or URI matcher. |

Lower layers are defaults, system and user, merged as usual. With no lower
list the project list stands. A project `null` for a narrow key is ignored,
since it would clear the lower list. A narrow key that is not a list of
scalars is an error naming the file.

An `Intersect` that leaves nothing returns `*ErrNarrowEmpty` (file, key,
both lists). It is never turned into an empty list, which a tool would read
as "no limit". A tool that wants "deny all" maps the error itself.

A non-string key (`1:`, `? [a]`) anywhere in a project file is refused with `ErrProjectForbidden` (`NonString`), since rules cannot judge it; rules also descend list elements, where `a.b` covers `a: [{b: x}]`. A rejected project file merges nothing. `ProjectRules.OnNarrow` receives a
`Narrowed` record (file, key, lower, project, result) per narrowed key, for
`config show` style output; `Resolved` and `Origin` are unchanged.

## Writing values

Use `SetValue` when the value has a Go type; use `Set` only when the value
is genuinely a string.

```go
// typed write — emits keyword_threshold: 0.9
config.SetValue("keyword_threshold", 0.9, config.ScopeUser, opts)

// string write — emits name: "release"
config.Set("name", "release", config.ScopeUser, opts)
```

`Set(key, value string, scope, opts)` writes every scalar with the yaml tag
`!!str`. yaml.v3 then quotes anything that would otherwise resolve to a
non-string, so `Set("keyword_threshold", "0.9", ...)` writes
`keyword_threshold: "0.9"`. A consumer unmarshalling that key into a
`float64` fails to decode. Because config typically loads in
`PersistentPreRunE`, one such write breaks every later invocation of the
binary — including diagnostic commands — and recovery means hand-editing
the file.

`SetValue(key string, value any, scope, opts)` infers the yaml tag from the
Go type instead:

| Go type   | yaml tag  | emitted     |
|-----------|-----------|-------------|
| `float64` | `!!float` | `k: 0.9`    |
| `int`     | `!!int`   | `k: 123`    |
| `bool`    | `!!bool`  | `k: true`   |
| `nil`     | `!!null`  | `k: null`   |
| `string`  | `!!str`   | `k: abc`, and `k: "0.9"` when the text would otherwise resolve to a non-string |

### CLI path: raw arg to YAML

A CLI receives every value as a string, so it has no Go type to hand
`SetValue`. `ParseScalar(s string) any` bridges that gap — it converts the
raw arg to a typed value, which then feeds `SetValue`:

```go
// kit config set keyword_threshold 0.9
func runSet(key, raw string, opts config.Options) error {
    return config.SetValue(key, config.ParseScalar(raw), config.ScopeUser, opts)
}
```

```
raw arg "0.9"  →  ParseScalar → float64(0.9)  →  SetValue → keyword_threshold: 0.9
raw arg "true" →  ParseScalar → true          →  SetValue → verbose: true
raw arg "prod" →  ParseScalar → "prod"        →  SetValue → env: "prod"
```

### Type coercion

`ParseScalar` recognises floats, ints, bools, and null (`null` / `~`) only.
Everything else stays a string. The narrow surface is deliberate: a bare
`yaml.Unmarshal` of the arg would also convert `0x1F` to an int and
`2024-01-01` to a timestamp, which is lossy and surprising for a value the
user typed literally. `ParseScalar` leaves both as strings.

Inference is never allowed to change the value. A number too large to
represent exactly therefore stays a string rather than rounding through
`float64`: `9223372036854775808` does not fit in an `int`, and writing it
as `9.223372036854776e+18` would put a different number in the file than
the one typed. The same applies to oversized float spellings like `1e400`.

`yes`, `on`, `off`, and `no` also stay strings, but the two write paths
emit them differently:

| written via | emitted    | safe under YAML 1.1? |
|-------------|------------|----------------------|
| `SetValue`  | `k: "yes"` | yes — quoted         |
| `Set`       | `k: yes`   | no — bare token      |

`SetValue` routes through `yaml.Node.Encode`, which double-quotes exactly
these YAML 1.1 lookalikes, so the file is unambiguous to any reader.

`Set` hand-builds a `!!str` node with no style, and yaml.v3 emits the bare
token: under the YAML 1.2 core schema `yes` is already a string, so no
quoting is required. yaml.v3 decodes it back as a string and Go-to-Go
round-trips stay consistent — but a parser applying YAML 1.1 semantics will
read `yes` as a boolean. Prefer `SetValue` when the file may be read by a
non-yaml.v3 consumer.

Dropping the tag entirely is not a safe blanket fix either: without a tag,
inference happens at emit time and the caller loses control over whether a
value lands as a string or a number. Caller-supplied type intent is the
design.

### Migrating existing `Set` callers

Callers writing numerics or booleans through `Set` are producing quoted
scalars today, and consumers decoding those keys into non-string fields
fail. The fix is one line at each call site:

```go
// before — writes threshold: "0.9"
config.Set("threshold", raw, config.ScopeUser, opts)

// after — writes threshold: 0.9
config.SetValue("threshold", config.ParseScalar(raw), config.ScopeUser, opts)
```

`Set` is unchanged and remains correct for values that are strings.
Already-written files keep their quoted values until the key is rewritten.

## Hot reload

`Reloadable[T]` wraps a typed config snapshot in an `atomic.Pointer[T]`
and exposes `Snapshot() *T` for lock-free reads. `Reload(newOpts)`
re-runs `Load`, partitions the struct into mutable / immutable fields,
refuses to apply changes to immutable fields, and atomically swaps the
held pointer on success.

```go
var cfg AppConfig
if err := config.Load(&cfg, opts); err != nil { return err }
r, err := config.New(&cfg, opts, config.WithReloadPublisher(pub))
if err != nil { return err }

// Readers use Snapshot(); never cache *AppConfig directly.
endpoint := r.Snapshot().Endpoint

// SIGHUP-driven reload (typical production wiring):
ctx, cancel := context.WithCancel(context.Background())
defer cancel()
go r.WatchSignal(ctx, syscall.SIGHUP)
```

### Mutable vs immutable: the `reload:"true"` tag

A field is mutable across reloads only when explicitly opted in:

```go
type AppConfig struct {
    ListenAddr string `yaml:"listen_addr"`               // immutable
    Endpoint   string `yaml:"endpoint" reload:"true"`    // mutable
}
```

The default-immutable bias is intentional: hot-reloading an unknown
field surface is more dangerous than refusing to reload one. Reload
returns `*ErrImmutableChanged` (without swapping the snapshot) when any
non-tagged field differs between the held and freshly-loaded snapshots.
A struct field tagged `reload:"true"` short-circuits — every nested
field beneath it is treated as mutable.

Add `,public` to let reload events show a field's old and new values:

```go
type AppConfig struct {
    APIKey   string `yaml:"api_key" reload:"true"`          // values never published
    LogLevel string `yaml:"log_level" reload:"true,public"` // values published
}
```

`public` inherits to every leaf beneath a struct field, independent of
mutability: a struct tagged `reload:",public"` stays immutable itself,
yet each reloadable leaf beneath it is public. Only reloadable leaves
are ever published; an immutable leaf's values never leave the process.
`,private` opts a field, or a struct and everything beneath it, back
out under a public branch; a descendant may opt in again with
`,public`, and on one tag `private` wins:

```go
type Limits struct {
    Rate   int    `yaml:"rate"`                            // public (inherited)
    APIKey string `yaml:"api_key" reload:",private"`       // private again
}

type AppConfig struct {
    Limits Limits `yaml:"limits" reload:"true,public"`
}
```

Leave `public` off any field that may hold a secret.

Embedded structs traverse recursively. Anonymous embeds with no yaml
tag inline at the parent level (matching yaml's "inline" behavior).

Maps and slices are leaves: a single tag governs the whole value, and
diffing uses `reflect.DeepEqual`. Per-element opt-in is out of scope.

### Validating a reload

`WithReloadValidate` checks every snapshot before it goes live: `New`
runs it on the initial snapshot and returns its error (no Reloadable),
so the live snapshot is always one it accepted. A reload runs, in
order: `Load` (files, env, overrides, `Options.Finalize`), the
validator, the immutable-field check, the swap. A failure at any step
keeps the old snapshot:

```go
r, err := config.New(&cfg, opts,
    config.WithReloadPublisher(pub),
    config.WithReloadValidate(func(c *AppConfig) error {
        if c.Workers < 1 {
            return errors.New("workers must be at least 1")
        }
        return nil
    }),
)
```

An error keeps the old snapshot and Options. `Reload` returns it
wrapped (`config reload: validate: ...`; `errors.Is` and `errors.As`
see the validator's error), and a `reload_failed` event with reason
`validation_error` is published. Because the validator runs first, it
also sees candidates the immutable check would refuse, and its error
then wins: an invalid candidate that also changes an immutable field
fails with the validation error, not `ErrImmutableChanged`.

The validator's type must be `func(*T) error` for the Reloadable's `T`,
a typed nil included; `New` panics otherwise. A nil validator clears an
earlier one. The validator and `Options.Finalize` run under the reload
lock: neither may call `Reload` or `Options` on the same Reloadable
(that deadlocks); `Snapshot` is safe.

### Atomic snapshot swap

Readers calling `Snapshot()` are never blocked by an in-flight reload.
They observe either the pre-reload pointer or the post-reload pointer —
never a partial state. Reload calls are serialised through an internal
mutex.

Consumers must treat each returned `*T` as immutable: a future reload
replaces it with a new pointer rather than mutating the live snapshot.
A typical reader takes `r.Snapshot()` once per operation.

### Bus events

Reload outcomes publish on two topics (when a publisher is attached via
`WithReloadPublisher`):

| Topic                                  | Payload                | When                              |
|----------------------------------------|------------------------|-----------------------------------|
| `kit.config.snapshot.reloaded`         | `ReloadedPayload`      | snapshot swapped successfully     |
| `kit.config.snapshot.reload_failed`    | `ReloadFailedPayload`  | immutable veto, Load, Finalize or validator failure, recovered panic |

Events carry field paths, not config values:

- `ReloadedPayload.Changed` lists, sorted, every reloadable path whose
  value changed (empty, never null, on a no-op reload).
  `ReloadedPayload.Values` holds `{from, to}` only for the changed paths
  tagged `reload:"true,public"`.
- `ReloadFailedPayload.Reason` is `immutable_changed`, `load_error`,
  `finalize_error`, `validation_error` or `aborted`. `Offending` lists
  the immutable paths that vetoed the reload; no value is published for
  them. `Error` is the `ErrImmutableChanged` text (paths only) for a
  veto and otherwise a fixed summary per reason (`config reload: load
  failed`, `config reload: finalize failed`, ...). The cause text, which
  a decoder, Finalize or a validator may fill with a config value, is
  never published; only the error `Reload` returns carries it.

Both payloads include the ordered `SourcePaths` Load considered
(system, user, project, then ExtraConfigPaths) so subscribers can
attribute the change.

Topics may be overridden per adopter via `WithReloadTopics` or
`WithReloadTopicPrefix`. The default prefix `kit.config.snapshot`
satisfies `bus.ValidateTopic`.

### Signal watcher

`WatchSignal(ctx, sigs...)` blocks the calling goroutine, calling
`Reload(currentOpts)` on every signal. Errors from Reload are dropped
on purpose — the bus failure event is the operator-facing channel. A
reload that panics (in `Options.Finalize` or the validator) is
recovered and published with reason `aborted`; the watch goes on. The
signal set is caller-supplied: production wiring uses `syscall.SIGHUP`,
tests use `SIGUSR1` / `SIGUSR2`.

## Related pages

- [`go/core/config/README.md`](../../../go/core/config/README.md): package README
- [`go/core/config/pkl/README.md`](../../../go/core/config/pkl/README.md): PKL schema, wizard, completion and validation
- [inspect-config-paths.md](../guides/inspect-config-paths.md): which file wins, and why
- [xdg.md](xdg.md): where config, data, cache and state files resolve
- [go-primitives.md](go-primitives.md#i-need-configuration-and-paths): configuration and paths index
