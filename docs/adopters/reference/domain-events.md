# Domain Event Topic Catalog

Catalog of the bus topics kit packages publish by default. Every topic
follows the 4-segment form `[Source].[Category].[Object].[Action]` — see
[bus-api.md](bus-api.md) for the grammar and the two validators.

Each package exposes its topics as a `Topics` struct plus a
`DefaultTopics` value. Adopters override one action with `WithTopics`, or
re-prefix the whole set with `WithTopicPrefix` (3-segment prefix,
`source.category.object`). Empty fields in a `WithTopics` value fall back
to the package default.

## `go/ai/llm`

`llm.Topics`, defaults in `llm.DefaultTopics`. Package-level vars
(`llm.TopicRequestStart`, …) read from the same struct.

| Field          | Default topic                | Payload struct         |
|----------------|------------------------------|------------------------|
| `RequestStart` | `kit.ai.request.started`     | `RequestStartPayload`  |
| `RequestEnd`   | `kit.ai.response.received`   | `RequestEndPayload`    |
| `RequestError` | `kit.ai.request.errored`     | `RequestErrorPayload`  |
| `Fallback`     | `kit.ai.fallback.applied`    | `FallbackPayload`      |
| `Route`        | `kit.ai.route.selected`      | `RoutePayload`         |
| `EvaResult`    | `kit.ai.eva.evaluated`       | `EvaResultPayload`     |

Payload fields:

| Struct                | Fields |
|-----------------------|--------|
| `RequestStartPayload` | metadata only: `Op`, `Model`, `Messages`, `Roles`, `Parts`, `ContentBytes`, `Tools`, `MaxTokens`, `HasTemperature`, `Thinking`, `StopSequences`, `ExtensionKeys`; `Request *Request` only with `llm.WithRequestContent` |
| `RequestEndPayload`   | metadata only: `Op`, `Duration` (json `duration_ms`), `FinishReason`, `Usage`, `ContentBytes`, `ToolCalls`; `Response *Response` only with `llm.WithResponseContent` |
| `RequestErrorPayload` | `Err error` (json `-`), `ErrMessage string` (json `error`) |
| `FallbackPayload`     | `From int`, `To int`, `Err error` (json `-`), `ErrMessage string` (json `error`) |
| `RoutePayload`        | `Router string`, `Score float64`, `Model string` |
| `EvaResultPayload`    | `Contract string`, `Passed bool`, `Violations []string` |

`Err` is `json:"-"`: it does not cross a process boundary. Cross-process
subscribers read `ErrMessage`.

The request and response events carry no prompt or reply content by
default, so a bus that forwards or stores events never holds it; the
`llm.OnRequest` / `llm.OnResponse` hooks get the full values in process.
See [LLM bus topics](llm.md#bus-topics).

## `cmd/kit` - engine documents

Defaults in `DefaultDocumentTopics`; override with `WithTopics` or
`WithTopicPrefix` on `registerDocumentRoutes`. `kit serve` also forwards
the defaults to the `/events` WebSocket (see
[engine-protocol.md](engine-protocol.md#websocket-events)).

| Field     | Default topic                  | Payload                 |
|-----------|--------------------------------|-------------------------|
| `Created` | `kit.engine.document.created`  | `DocumentEventPayload`  |
| `Updated` | `kit.engine.document.updated`  | `DocumentEventPayload`  |
| `Deleted` | `kit.engine.document.deleted`  | `DocumentEventPayload` (`type`, `id` only) |

## `go/runtime/domain` — Service[T] CRUD

`domain.Topics`, defaults in `domain.DefaultTopics`.

| Field          | Default topic                        | Phase |
|----------------|--------------------------------------|-------|
| `PreValidated` | `kit.runtime.entity.pre_validated`   | sync, before validation; error vetoes |
| `PrePersisted` | `kit.runtime.entity.pre_persisted`   | sync, after validation and before the repo write; error vetoes |
| `Created`      | `kit.runtime.entity.created`         | post-write, best effort |
| `Updated`      | `kit.runtime.entity.updated`         | post-write, best effort |
| `Deleted`      | `kit.runtime.entity.deleted`         | post-write, best effort |

Pre-events are shared across create, update and delete. Their payload
carries an `Op` field so subscribers discriminate on
`payload.op == "delete"`. Subscriber errors on the post events are
swallowed: they are notifications, not gates.

## `go/runtime/domain` — StateMachine

`domain.StateMachineTopics`, defaults in
`domain.DefaultStateMachineTopics`.

| Field              | Default topic                             | Phase |
|--------------------|-------------------------------------------|-------|
| `PreTransitioned`  | `kit.runtime.state.pre_transitioned`      | sync, veto-able |
| `PostTransitioned` | `kit.runtime.state.post_transitioned`     | fire-and-forget |

## `go/runtime/job` — job lifecycle

Constants `job.Topic*`; source `kit.runtime.job`; payload `job.JobEvent`.
Published by the `mock` and `durabletask` engines, fire-and-forget.

| Constant | Topic |
|----------|-------|
| `TopicCreated`       | `kit.runtime.job.created` |
| `TopicClaimed`       | `kit.runtime.job.claimed` |
| `TopicHeartbeat`     | `kit.runtime.job.heartbeat_recorded` |
| `TopicSucceeded`     | `kit.runtime.job.succeeded` |
| `TopicRetried`       | `kit.runtime.job.retried` |
| `TopicFailed`        | `kit.runtime.job.failed` |
| `TopicDeadLetter`    | `kit.runtime.job.dead_lettered` |
| `TopicTimeout`       | `kit.runtime.job.timed_out` |
| `TopicCancelled`     | `kit.runtime.job.canceled` |
| `TopicStaleReleased` | `kit.runtime.job.stale_released` |

## `go/core/stage`

`stage.Topics`, defaults in `stage.DefaultTopics`. Validated by
`bus.ValidateTopic` in `init()`, so a typo in a default fails at load.

| Field          | Default topic                     |
|----------------|-----------------------------------|
| `Proposed`     | `kit.runtime.stage.proposed`      |
| `Transitioned` | `kit.runtime.stage.transitioned`  |
| `Entered`      | `kit.runtime.stage.entered`       |
| `Expired`      | `kit.runtime.stage.expired`       |
| `Violated`     | `kit.runtime.stage.violated`      |

## `go/core/upgrade`

`upgrade.Topics`, defaults in `upgrade.DefaultTopics`.

| Field        | Default topic                    | Meaning |
|--------------|----------------------------------|---------|
| `Released`   | `kit.core.upgrade.released`      | `Check` observed a new latest version |
| `Downloaded` | `kit.core.upgrade.downloaded`    | asset fetched |
| `Installed`  | `kit.core.upgrade.installed`     | running binary replaced |
| `Snoozed`    | `kit.core.upgrade.snoozed`       | user deferred the notification |

`upgrade.MigrationTopics`, defaults in `upgrade.DefaultMigrationTopics`, published by a
`Migrator` built `WithEventPublisher` (synchronously, in order; Rust: `hop_top_kit::upgrade`).
Payloads: `MigrationRunPayload` and `MigrationPayload`.

| Field          | Default topic                        | Meaning |
|----------------|--------------------------------------|---------|
| `RunStarted`   | `kit.core.migration.run_started`     | `Run` began |
| `RunCompleted` | `kit.core.migration.run_completed`   | every schema is current (`applied` count) |
| `RunFailed`    | `kit.core.migration.run_failed`      | a schema stopped the run (`schema`, `error`) |
| `Started`      | `kit.core.migration.started`         | a migration's `Up` is about to run |
| `Applied`      | `kit.core.migration.applied`         | its `Up` succeeded |
| `Verified`     | `kit.core.migration.verified`        | its `Verify`, or the final verify (`final`), passed |
| `Failed`       | `kit.core.migration.failed`          | `stage`: `up`, `verify`, `final` or `canceled` |
| `Reverted`     | `kit.core.migration.reverted`        | a rollback succeeded (`method`: `down` or `restore`) |

## `go/core/breaker`

`breaker.Topics`, defaults in `breaker.DefaultTopics`.

| Field        | Default topic                      |
|--------------|------------------------------------|
| `Tripped`    | `kit.core.breaker.tripped`         |
| `Opened`     | `kit.core.breaker.opened`          |
| `Closed`     | `kit.core.breaker.closed`          |
| `HalfOpened` | `kit.core.breaker.half_opened`     |

## `go/core/config` — reloadable snapshots

`config.ReloadTopics`, defaults in `config.DefaultReloadTopics`.

| Field          | Default topic                          |
|----------------|----------------------------------------|
| `Reloaded`     | `kit.config.snapshot.reloaded`         |
| `ReloadFailed` | `kit.config.snapshot.reload_failed`    |

## `go/transport/api` — HTTP middleware

`api.Topics`, defaults in `api.DefaultTopics`.

| Field          | Default topic               |
|----------------|-----------------------------|
| `RequestStart` | `kit.api.request.started`   |
| `RequestEnd`   | `kit.api.request.ended`     |

The middleware previously emitted `api.request.start` and
`api.request.end`. Both were non-conformant (3 segments, present tense)
and were removed with no back-compat alias.

## Overriding topics

```go
// Re-prefix a whole set from a 3-segment prefix.
svc := domain.NewService(repo,
    domain.WithTopicPrefix[Workspace]("wsm.runtime.workspace"))

// Override a single action; the rest keep their defaults.
svc := domain.NewService(repo,
    domain.WithTopics[Workspace](domain.Topics{
        Created: "wsm.runtime.workspace.created",
    }))
```

`WithTopicPrefix` panics when the prefix fails `bus.PrefixTopics`.
Constructors are wired at boot, so a bad prefix is a programmer error;
failing loudly beats silently falling back and leaving subscribers with
no events.

## Publishing

`domain.EventPublisher` is the interface kit packages publish through:

```go
type EventPublisher interface {
    Publish(ctx context.Context, topic, source string, payload any) error
}
```

Implementations may wrap `bus` or any other pub/sub. Publish after a
successful state change, never before.

## Related pages

- [`bus-api.md`](bus-api.md) — bus package reference, topic grammar
- [`docs/adopters/concepts/bus-overview.md`](../concepts/bus-overview.md) — concepts
