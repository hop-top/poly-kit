# runtime/policy — declarative guard engine

CEL-backed policy engine wired to kit's pre-* event seams. Adopters
declare expression rules in YAML; the engine subscribes via
`runtime/bus` and vetoes mutating ops by returning `PolicyDeniedError`
(wraps `domain.ErrConflict`).

Three veto-able topics are watched:

- `kit.runtime.state.pre_transitioned`  (state machine)
- `kit.runtime.entity.pre_validated`    (entity CRUD, raw input)
- `kit.runtime.entity.pre_persisted`    (entity CRUD, validated)

Default for events with zero matching policies: ALLOW. Composition
across N matching policies is deny-overrides; first-deny wins. The
principal fails closed: no env role unless `WithEnvPrincipal()`, and a
resolver error denies ([policy identity](../../../docs/adopters/reference/policy-identity.md)).

The core package is evaluator-agnostic: callers MUST supply an
`Evaluator`. Use the `policy/withcel` subpackage for the CEL backend, or
pass `WithEvaluator` to plug Cedar/OPA/etc. Rust: `hop_top_kit::policy`
(feature `policy`) follows this package; see [its README](../../../sdk/rs/src/policy/README.md).

## Wiring

```go
cfg, _ := policy.LoadConfig("policies.yaml")
eng,  _ := withcel.New(cfg) // CEL backend
policy.Wire(b, eng)         // b is bus.Bus
```

## Stage-driven policies

The CEL `stage` binding, populated by `policy.WithStageResolver`,
exposes the active operating mode for the resource's scope (see
`go/core/stage`). Policies that reference `stage.mode` automatically
emit `kit.runtime.stage.violated` on denial — adopters wire
`policy.WithViolationPublisher` to receive the events.

Binding shape:

```yaml
stage:
  mode:   "active" | "public_feedback" | "feature_freeze" | "maintenance" | "sunset" | "archived"
  since:  <RFC3339 timestamp>
  until:  <RFC3339 timestamp or null>
  reason: <string>
  allow:  <list of strings>
  deny:   <list of strings>
```

Default ruleset `runtime/policy/stage.yaml` covers all 6 stages: include
verbatim or copy-and-customize; later loaders replace entries by `name`.

The `entity` binding (also new) is populated automatically by the
policy subscriber from `domain.PreEntityPayload`:

```yaml
entity:
  kind:       "track" | "task" | ...
  op:         "create" | "update" | "delete"
  track_type: "feature" | "fix" | "chore" | "docs" | "feedback"
```

See `go/core/stage/README.md` for the full primitive overview, and
`runtime/policy/stage.yaml` for the ruleset.

## Served invocations

The same rules gate served commands. A tool's `--policy` file carries
them under `permissions:` (same fields, no `on`), and
[`celpermission`](../../console/cli/celpermission/README.md) compiles
them with this CEL evaluator into the permission gate, binding caller,
tenant, scopes, command, tier, surface, client address, args and flags
onto `principal`, `resource`, `context` and `payload`.

## Sub-packages

- [`cel/`](cel/README.md): the CEL evaluator, isolated so other engines never pull `cel-go`.
- [`withcel/`](withcel/README.md): `withcel.New(cfg)`, the one-line CEL-backed `policy.Engine` for the wiring layer.
