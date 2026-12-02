# cmdsurface reference

Package reference for
[`go/transport/cmdsurface`](../../../go/transport/cmdsurface/README.md):
concepts, command reflection, execution, the surface matrix, every
`Mount*` function and its options, sinks, the telemetry sink, the
safety matrix, policy and YAML configuration, adopter
responsibilities, common patterns, and the threat model.

## Why

Adopters who build a kit-based binary already get a unified command tree
via cobra (see `go/console/cli/`). That tree is projected onto the CLI
surface (the binary itself) and the MCP surface (via
`go/ai/toolspec/adapters`). Adopters who also want REST, ConnectRPC, a
WebSocket fan-out, SSE streaming, webhook ingress, bus subscribers,
cron, OAuth callbacks, signed one-shot exec links, or a FaaS deploy end
up writing the same command logic three or four times — once per
transport, kept in sync by hand.

`cmdsurface` removes the duplication. A `Bridge` wraps a `*cobra.Command`
root; each `Mount*` function projects the leaves of that tree onto one
transport. The same safety annotations (`kit/side-effect`,
`kit/auth-required`, `kit/requires-confirmation`) gate every surface
through a single `Policy`. The same `Runner` executes every invocation.
A leaf's enablement on each surface is a per-leaf toggle, controllable
in YAML or via `Bridge.Expose` / `Bridge.Hide`.

The package layers on top of existing kit transports rather than
replacing them: REST uses `api.Router`, RPC uses `connectrpc.com/connect`
on top of `transport/rpc`, MCP serves JSON-RPC over the same router,
Bus consumes adopter-supplied `Subscriber` impls, and FaaS adapters wrap
the same Runner under provider invocation contracts.

## Concepts

- **Bridge** — wraps a cobra root, owns the `Runner` and `Policy`, and
  tracks per-leaf surface enablement.
- **Leaf** — one runnable cobra command in the tree, discovered at
  `New` time. Carries its `Path`, the resolved `*cobra.Command`, a
  snapshot `SafetyClass`, a per-surface `Enabled` map, and the
  `Descriptor` it was built from.
- **Descriptor** — the canonical reflection of one command, from
  `go/ai/cmdreflect`. See [Command reflection](#command-reflection).
- **Surface** — a transport projection identified by a string constant
  (`SurfaceREST`, `SurfaceMCP`, etc.). Fourteen surfaces are declared.
  `Surface`, its constants, `AllSurfaces`, `Surface.IsValid` and
  `Surface.String`, and `Establishment` with its three constants, are
  declared and documented in the leaf package
  `go/transport/cmdsurface/admitted`; cmdsurface aliases every one of
  them under the same name, so `cmdsurface.SurfaceREST` and
  `admitted.SurfaceREST` are the same value. The leaf also carries the
  caller of a served run (`admitted.Caller`, read with
  `admitted.CallerFrom`) and `admitted.ScopeIdempotencyKey`, so a
  command, and kit's own RunE middleware, can read them without
  linking the bridge.
- **Invocation** — the transport-agnostic call envelope: `Path`,
  `Args`, `Flags`, `Meta`. Every surface decodes its wire format into
  this shape. `Args` are positional however they are spelled: `-x` is
  an argument, not a flag (see
  [Arguments](../../contracts/serve-lifecycle.md#arguments)).
- **Result** — the unified return value (`ExitCode`, `Stdout`,
  `Stderr`, optional `Data`). Surfaces map it onto their wire format.
  See [Execution](#execution) for how `Data` is populated.
- **Event** — one streaming frame (`stdout` / `stderr` / `progress` /
  `done`) produced by `Runner.Stream`.
- **Runner** — executes an `Invocation`. The default
  `InProcessRunner(root)` re-enters the cobra tree in-process, one
  invocation at a time; `InProcessRunner(nil, WithRootFactory(f))`
  builds a tree per invocation and runs them in parallel;
  `SubprocessRunner(binary)` spawns a process per invocation.
- **Sink** — fan-out target for completed invocations (log, file,
  webhook, bus). Orthogonal to surfaces.
- **Policy** — the destructive ceiling. Conservative default: no remote
  surface can invoke a `kit/side-effect=destructive` leaf unless the
  surface is listed in `Policy.AllowDestructiveOn`.
- **Mapping** — adopter-supplied binding from an external trigger
  (webhook slug, Lambda event, signed token) to a leaf, with optional
  template-driven flag extraction.

## Command reflection

The bridge does not walk the cobra tree itself. `go/ai/cmdreflect` is
kit's single reflector: `cmdreflect.Reflect(root)` returns a `Tree`
holding one `Descriptor` per command, and `New` builds the bridge's
leaves from it.

One descriptor feeds every consumer — the `<tool> spec` manifest,
OpenAPI projection, the MCP tool list, and every surface in this
package. Before it existed, each of those derived its own view of the
same tree and dropped a different subset of commands with no record of
why; a command could appear on one surface and silently vanish from
another.

A `Descriptor` carries the command's path, use/short/long text,
aliases, flags (types, defaults, required-ness, hidden and deprecated
markers), declared positional args, output schema, resolved safety
(side-effect tier, permission tokens, confirmation, exit codes), and
surface metadata (hidden, deprecated, reserved, transport
annotations).

**Nothing is dropped.** Every command in the tree gets a descriptor.
A command a surface must not expose is still described, with
`Invocable` false and a `NonInvocableReason` naming the rule:

| Reason | Meaning |
|--------|---------|
| `not-runnable` | a command group: has subcommands, no action of its own |
| `builtin` | cobra/fang framework command (`help`, `completion`, `man`, `__complete`) |
| `hidden-internal` | `Hidden` is set: not part of the supported surface |
| `deprecated` | carries a deprecation marker; withheld from projected surfaces |
| `interactive` | `kit/side-effect=interactive`: needs a terminal and a human |
| `unauthorized-destructive` | destructive and not authorized on this surface |
| `management-only` | reserved to the tool's own management surface (e.g. `spec`) |
| `self-hosting` | any command carrying `kit/self-hosting` (kit marks `service start`, `service stop` and `service restart`), a command named `serve` or under one, or `kit/network=ingress`: runs from the CLI only |
| `malformed-schema` | declared metadata does not resolve (bad side-effect value, invalid output schema) |

Exactly one reason is recorded per command; when several rules apply
the most specific wins, so the answer to "why can't I call this?" does
not depend on walk order.

`Bridge.Leaves()` returns the invocable commands.
`Bridge.NonInvocable()` returns the rest with their reasons, and
`Bridge.Descriptors()` returns both — use those to build a capability
endpoint that advertises the whole surface rather than only the
callable part.

The bridge reflects with `AllowInteractive` and `AllowReserved`, so
interactive and management-only commands are leaves — describable,
and withheld per surface — and `Invoke` refuses an interactive leaf
with `ErrNotInvocable` before the destructive ceiling, whatever the
surface. Nothing lifts `self-hosting`: those commands are never
leaves, and a call to one is an unknown command. The runner refuses
both again as a backstop — see [Execution](#execution).

`Classify(cmd)` still works and is unchanged in behavior, but it
reflects one command in isolation. Prefer `Leaf.Descriptor`.

## Execution

The runner is where an invocation becomes a command execution. The
normative rules are in the
[serve-lifecycle contract](../../contracts/serve-lifecycle.md#execution);
this is the package view.

### Runners

```go
func InProcessRunner(root *cobra.Command, opts ...RunnerOption) Runner
func WithRootFactory(newRoot func() *cobra.Command) RunnerOption
func SubprocessRunner(binaryPath string) Runner
```

| Runner | Isolation | Concurrency |
|--------|-----------|-------------|
| `InProcessRunner(root)` | one shared tree; flag chain reset to its baseline around every invocation, leaf context set explicitly, empty stdin, writers and argv restored | serialized: one invocation at a time per tree, across every runner (every service of an instance) built over the same root |
| `InProcessRunner(nil, WithRootFactory(f))` | a fresh tree per invocation; nothing shared, nothing reset | parallel |
| `SubprocessRunner(binary)` | a process per invocation; cancellation kills the process group | parallel |

The **baseline** the shared runner resets to is the flag state at
construction. `cmdsurface.New(root)` builds the runner when the
bridge is built — at service start for a kit root — so the
operator's own command line (`--no-color`, `-c key=val`) is what every
served invocation starts from, plus only the flags it carries.

A root factory must return a tree sharing no mutable state with the
ones before it: no flag bound to a package-level variable, no
closure over a shared struct. A tree from `cli.New` is gated only
once prepared: `cli.Root.Prepare` installs what `Root.Execute`
installs before parsing — the RunE middleware with the confirmation
and policy gates, the kit-managed flags, validation — without
executing, so a factory over a kit root is
`func() *cobra.Command { r := newRoot(); _ = r.Prepare(); return r.Cmd }`
(check the error in real code). The kit-shipped `api` and `socket`
services build exactly that from `service.WithRootFactory(newRoot)` and
replay the operator's root flags onto each tree; a bridge wired by
hand does the same.

What no runner isolates: process-wide effects of the command's own
code or the tree's hooks — the working directory, the environment,
package-level variables, `cobra.OnInitialize` state.

`SubprocessRunner` hands the child the invocation's trace context:
when `Meta.Traceparent` is set, the child's environment carries it as
`TRACEPARENT` (and `Meta.Tracestate` as `TRACESTATE`), replacing any
the server inherited, so a traced child continues the caller's trace.
Without it the environment passes through untouched.

`WithRunnerMiddleware(mw...)` wraps whichever runner is in force —
the default, or one from `WithRunner` — first given outermost. A
middleware sees exactly the invocations the gates admitted, on both
`Invoke` and the streaming surfaces that call `Bridge.Runner()`;
refusals never reach it, so observe those through a sink. It is the
seam [served-observability.md](served-observability.md) uses for the
invocation span and the in-flight gauge.

### Structured output

`Result.Data` is populated by decoding, never by scraping text:

| Command declares a schema | Invocation `flags.format` | `Stdout` | `Data` |
|---------------------------|---------------------------|----------|--------|
| yes | absent | empty | decoded from the command's `--format=json` output |
| yes | `json` | the JSON text | decoded |
| yes | any other | that rendering | nil |
| no  | anything | as the command produced it | nil |

Decoding requires standard output to be exactly one JSON document;
numbers arrive as `json.Number`, so a transport re-encodes the digits
the command wrote. A command that writes text after its document
leaves `Data` nil and the streams intact.

### Cancellation

The invocation's context is the command's `cmd.Context()`. In
process, cancellation is cooperative — a command that never reads its
context runs to completion. In a subprocess, the child's process
group is killed (Unix) or the child itself (Windows). A command that
fails while the context is done is reported through the runner's
error, wrapping `context.Canceled` or `context.DeadlineExceeded`,
alongside the partial `Result`; under `Stream` the `done` event is
delivered first.

### Deadlines

A command can bound how long one served call may run:

```go
cmd.Annotations[cmdsurface.AnnotationTimeout] = "30s" // "kit/timeout"
```

`WithCommandTimeout(d)` sets the bound for every leaf that declares
none; the kit-shipped services set it from
`services.<svc>.timeouts.command`. The annotation wins over it. Neither
is set by default, so nothing is bounded unless you ask.

The deadline is armed by `Admission.Run` and `Admission.Stream`, when
the admitted call is about to run, and covers the run (and any queue
wait ahead of it). Time spent between `Admit` and the run — a person
answering a confirmation — does not count. A caller whose context
already carries an earlier deadline keeps it (a Connect or gRPC client's
own timeout, a library caller's `context.WithTimeout`): a call can
shorten the bound, never lengthen it.

When it passes, the runner cancels the command as described under
[Cancellation](#cancellation), and a command that fails because of it
is returned as `ErrDeadlineExceeded` (it wraps
`context.DeadlineExceeded`), with the partial `Result`. The message
names the command and the bound. A command that ignores its context
and completes anyway is a completion. Under `Stream` the `done` event
is delivered first. Each surface answers with the code
`deadline_exceeded`:

| Surface | Answer |
|---|---|
| REST projection, `MountREST` | `504`, `APIError` code `deadline_exceeded`; a stream route's terminal `error` frame carries the same |
| RPC | `CodeDeadlineExceeded` |
| MCP (`mcpsdk`) | `isError` result, text starting `deadline_exceeded:`, `_meta["hop.top/refusal"].code` |
| Socket | `DEADLINE_EXCEEDED` |
| WebSocket | error frame code `deadline_exceeded` |

A malformed annotation is ignored by the bridge (the default applies)
and refused by the kit-shipped services at validation, exit `2`;
`ValidateCommandTimeouts(root)` runs the same check.

A long-running command is better served as a stream than given a
large deadline: the HTTP servers' write timeout (10s by default) cuts a
request/reply response that takes longer, whatever the deadline, while
stream responses are exempt from it.

### Refusals

`ErrAuthRefused` is the unauthenticated class. The bridge returns it
for a leaf declaring `kit/auth-required` on a remote surface when the
invocation's `Meta` carries no established identity, after
invocability and before the destructive ceiling, so an
unauthenticated caller never learns what the policy would say. Only
the transport establishes an identity, by setting
`Meta.Established`: `EstablishedVerified` when a verifier accepted a
credential (an `api.Auth`, a socket `Authenticator`, a webhook
signature, a signed URL, a consumed OAuth state), or
`EstablishedTransport` when the transport proves the caller itself
(the socket's owner-only file, the stdio spawn, a platform's IAM, the
operator's cron opt-in). `Meta.Authenticated()` reports either. The
field is never serialized, so no body, frame or payload can set it,
and a claimed `Caller` never satisfies the gate. The CLI and library
surfaces are the operator's own and pass. Transports answer it 401
`unauthenticated` with `WWW-Authenticate` over HTTP, `Unauthenticated`
over Connect, `UNAUTHENTICATED` over the socket; a transport that
refuses a failed credential before the bridge reports the same
sentinel through `Bridge.Audit`.

`ErrBodyTooLarge` is never returned by the bridge: a transport
reports it through `Bridge.Audit` (`Bridge.AuditBodyTooLarge` builds
the record from the HTTP request) when it refuses a body over its
cap, so oversized calls land in the same audit stream as the rest.
Every HTTP surface caps bodies by default; see
[Body limits](#body-limits).

`ErrNotInvocable` is returned for a leaf that can never execute
through a transport: an interactive command (no terminal here) or a
self-hosting one (the runner is the process it would start a server
inside of, or replace). `Bridge.Invoke` returns it first, before the
destructive ceiling and the permission gate, so every surface is
covered; the in-process runner returns it again as a backstop for
callers that reach a runner directly. The message names the
reflector's reason. `SubprocessRunner` holds no tree and cannot
classify; discovery and the bridge withhold both classes before it is
reached.

### Idempotency replay

`WithIdempotency(ledger, ttl)` turns replay on: a remote call whose
`Meta.IdempotencyKey` its principal already used for the same
invocation is answered with the recorded `Result`, `Replayed` set, and
nothing runs. A key still running is refused `ErrIdempotencyConflict`
(wraps `domain.ErrConflict`); a key used for another invocation,
`ErrIdempotencyKeyReused` (wraps `domain.ErrValidation`).
`IdempotencyRefusalCode(err)` names either. A run that succeeds is
recorded; a failed one is not.

```go
ledger := cmdsurface.NewIdempotencyLedger(idemstore.Memory())
b := cmdsurface.New(root, cmdsurface.WithIdempotency(ledger, time.Hour))
```

Share one ledger between bridges that answer for the same keys; the
kit-shipped services share one per process
(`service.WithServeIdempotencyStore` sets its store).
`Admission.Replayed()` tells a surface before the run that nothing
will run, so it asks no person; `Admission.Abandon()` frees the key of
an admission that will not run. Rules, markers and keys:
[contract, Idempotency](../../contracts/serve-lifecycle.md#idempotency).

### Admission

`Bridge.Invoke` is two halves a streaming transport uses apart.
`Bridge.Admit(ctx, inv)` applies every gate above, in the same order
with the same errors, audits a refusal exactly as `Invoke` does, and
runs nothing; it returns an `*Admission` carrying the normalized
invocation (surface defaulted, `RequestedAt` stamped, idempotency key
forwarded). `Admission.Stream(ctx, out)` then runs it through the
Runner's `Stream`, forwards every event (the `done` event included),
closes `out`, and audits the outcome once on a remote surface — a
client that disconnected appears as a cancellation. A transport that
must answer a refusal before it commits to a stream — an HTTP status
rather than a frame inside a `200` — admits first.

The `api` service's streaming routes, `MountSSE`, `MountWS`, RPC
`InvokeStream` and `StreamArgs` all admit before they stream. A
streamed call passes the same gates, is refused with the same errors,
is audited the same way, and gets the same idempotency-key forwarding
as `Invoke`. `Bridge.Runner()` still
returns the Runner, but calling its `Run` or `Stream` directly skips
every gate and the audit.

### Result cache

`WithResultCache(store kv.TTLStore)` turns on the read-tier result
cache, off by default on a bare bridge (the `api` service turns it on
with a memory store; see
[result cache](transport-api.md#result-cache)). It reaches `rest`
only, and a leaf only when it declares `kit/side-effect: read` and
`AnnotationCacheTTL` (`kit/cache-ttl`, a Go duration greater than
zero); `Leaf.CacheTTL()` reports it. `Admit` looks the call up after
the permission gate (invocation slot 8); on a hit `Run` answers the
stored result without running, and `Stream` answers it as the `done`
event. On a miss `Run` runs once for every identical call in flight
and stores a successful result. `Admission.Cache()` then returns a
`CacheInfo` (ETag, remaining max-age, private, hit) for the transport
to render. Every call is audited; one answered without running carries
`Meta.Extra["cache"]` of `hit` or `coalesced`.

## Body limits

Every HTTP entry point caps the request body by default at
`api.DefaultMaxBodyBytes` (1 MiB); `0` on any option keeps it,
a negative value disables it.

| Entry point | Option | Over the cap | Audited |
|---|---|---|---|
| `MountProjection` (routes and streams) | `WithProjectionMaxBodyBytes` | 413 `body_too_large` | yes |
| `MountREST` | `WithRESTMaxBodyBytes` | 413 `body_too_large` | yes |
| `MountMCP` | `WithMCPMaxBodyBytes` | 413, JSON-RPC `-32600` | yes |
| `mcpsdk.Mount` / `Handler` | `mcpsdk.WithMaxBodyBytes` | 413, SDK plain text | no |
| `MountRPC` | `WithRPCMaxBodyBytes` | `CodeResourceExhausted` | no |
| `rpc.RPCResource` | `connect.WithReadMaxBytes` in opts | `CodeResourceExhausted` | no |
| `MountWebhooks` | `WithWebhookMaxBody` | 413 `payload_too_large` | no |
| `MountWS` (per message) | `WithWSMaxMessageBytes` (32 KiB) | close `1009` | yes |
| `service.WithAPI` service | `APIConfig.MaxBodyBytes`; `services.api.body_limit.*`, `services.all.body_limit.*` | 413 `body_too_large` | yes |
| `mcpserve` service (HTTP) | `services.mcp.body_limit.*`, `services.all.body_limit.*` | 413, JSON-RPC `-32600` | no |
| `rpcserve` service | `rpcserve.Config.MaxBodyBytes` (4 MiB); `services.rpc.body_limit.*`, `services.all.body_limit.*` | `CodeResourceExhausted` | no |

A declared `Content-Length` over the cap is refused before any handler
runs; a chunked or HTTP/2 body is refused on the read that crosses
it. SSE, OAuth and signed-URL routes are GET-only and read no body.

## Surface matrix

| Surface         | Direction           | Mount function   | Typical use                             | Reuses                          |
|-----------------|---------------------|------------------|-----------------------------------------|---------------------------------|
| `cli`           | local invocation    | (cobra itself)   | adopter's binary                        | `go/console/cli`                |
| `rest`          | request / reply     | `service.WithAPI` (`service start api`), `MountProjection`; `MountREST` deprecated | machine-to-machine calls over HTTP | the command projection under `/v1/commands` |
| `ws`            | bidirectional       | `MountWS`        | interactive streaming clients           | `api.Hub` + `coder/websocket`   |
| `sse`           | server-stream       | `MountSSE`       | one-way streaming to browsers           | `api.Router`                    |
| `rpc`           | request / reply + server-stream | `rpcserve.With` (`service start rpc`), `MountRPC` | typed clients: Connect, gRPC, gRPC-Web  | `transport/rpc` (ConnectRPC)    |
| `mcp`           | discovery + exec    | `mcpserve.With` (`service start mcp`), `mcpsdk.Mount`; `MountMCP` deprecated | LLM tool calls | official MCP Go SDK (`transport/mcpsdk`) |
| `webhook`       | inbound HTTP        | `MountWebhooks`  | third-party push (GitHub, Stripe, …)    | `api.Router` + `text/template`  |
| `bus`           | pub/sub             | `MountBus`       | async workflows, fan-in                 | `transport/api.EventPublisher`  |
| `cron`          | scheduled           | `MountCron`      | recurring jobs                          | `robfig/cron/v3` (pluggable)    |
| `lib`           | in-process Go API   | `InvokeArgs` / `StreamArgs` | REPLs, tests, internal automation | the `Runner` itself             |
| `oauth-cb`      | inbound HTTP        | `MountOAuth`     | OAuth provider callback                 | `api.Router` + `StateStore`     |
| `signed`        | inbound HTTP        | `MountSigned`    | one-shot magic-link exec                | `api.Router` + `NonceStore`     |
| `faas`          | provider-driven     | `LambdaHandler` / `RunCloudRun` | Lambda + Cloud Run               | aws-lambda-go, `net/http`       |
| `socket`        | request / reply     | `service.WithSocket` (`service start socket`) | local daemons, sidecars, agents on the host | `transport/socket` + `transportsvc` |

REST and MCP each have one canonical implementation. REST is the
[command projection](transport-api.md#command-projection): the `api`
service mounts it for a kit root, `MountProjection` on a bare bridge;
a client that wants a call envelope rather than one
route per command uses `rpc`, whose Connect JSON `Invoke` takes the
same `Invocation` and returns the same `Result`. MCP is the official
SDK: the `mcp` service for a kit root
([serve-lifecycle contract](../../contracts/serve-lifecycle.md#the-mcp-service)),
[`mcpsdk`](mcpsdk.md) on a bare bridge. `MountREST` and `MountMCP` are
deprecated and frozen; see [Status](#status) for what they remain for
and when they go.

## Quick start

```go
import (
    "hop.top/kit/go/transport/api"
    "hop.top/kit/go/transport/cmdsurface"
    "hop.top/kit/go/transport/mcpsdk"
)

// 1. Build the cobra tree (your existing CLI).
root := buildCobraTree()

// 2. Build the Bridge.
b := cmdsurface.New(root)

// 3. Expose leaves on the surfaces you want, then mount.
b.Expose("*", cmdsurface.SurfaceREST, cmdsurface.SurfaceMCP,
    cmdsurface.SurfaceWS, cmdsurface.SurfaceSSE)

r := api.NewRouter()
_ = cmdsurface.MountProjection(b, r) // REST under /v1/commands
_ = mcpsdk.Mount(b, r)
_ = cmdsurface.MountWS(b, r)
_ = cmdsurface.MountSSE(b, r)

// 4. Serve.
_ = http.ListenAndServe(":8080", r)
```

One line per surface. Same cobra tree, same handlers, same policy.
A tree built with `cli.New` skips all of this for REST and MCP:
`service.WithAPI` and `mcpserve.With` serve them under `<tool> service start`.

## Per-surface reference

### REST

```go
func MountProjection(b *Bridge, r *api.Router, opts ...ProjectionOption) error
func Projection(b *Bridge, opts ...ProjectionOption) (api.ProjectionConfig, error)
```

A kit root gets REST from `service.WithAPI` with no mounting code. A bare
cobra tree mounts the same
[command projection](transport-api.md#command-projection) from its
bridge: one route per command under `/v1/commands` at the method its
side-effect class selects, a `/stream` twin, the discovery listing at
`GET /v1/commands`, and the OpenAPI description (added to the
router's spec under `api.WithOpenAPI`, a minimal `/openapi.json`
otherwise). The `api` service mounts through this same function.

```go
b := cmdsurface.New(root)
b.Expose("*", cmdsurface.SurfaceREST) // REST is off by default
b.Hide("widget delete", cmdsurface.SurfaceREST)

r := api.NewRouter(api.WithMiddleware(api.RequestID(), api.Recovery(nil)))
err := cmdsurface.MountProjection(b, r,
    cmdsurface.WithProjectionTool("widgets", version),
    cmdsurface.WithProjectionAuth(verifyBearer),
)
```

```bash
curl -X POST http://localhost:8080/v1/commands/widget/add \
  -H 'content-type: application/json' -d '{"flags":{"name":"foo"}}'
```

Every command is described; one is served only when it does not
withhold itself from REST (else `withheld-by-command`), its leaf is
exposed on REST (else `withheld-by-config`), the destructive ceiling
allows REST (else `unauthorized-destructive`), and the permission
gate does not refuse every caller (else `permission-denied`). Calls
run through the bridge with `Meta.Surface = rest`, so the gates and
the audit are the ones every surface uses.

Options:

- `WithProjectionTool(name, version)` — label the discovery document.
- `WithProjectionAuth(api.AuthFunc)` — authenticate every projection
  route (other routes on the router are untouched); a refusal is a
  401, audited to the bridge's sinks as `ErrAuthRefused`.
- `WithProjectionRouterAuth()` — the router authenticates, with its
  own `api.Auth`. It vouches for nobody: an auth-required command
  still runs only for a request an `api.Auth` verified, loopback
  included, and is refused per call (401 `unauthenticated`)
  otherwise.
- `WithProjectionReserved(lookup)` — withhold a kit root's reserved
  verbs as `management-only`.
- `WithProjectionStopping(ch)`, `WithProjectionHeartbeat(d)` — end
  open streams on shutdown; set the stream keep-alive.

`MountProjection` refuses to mount a served command declaring
`kit/auth-required` when neither auth option says who authenticates
it. A router with its own `api.Auth` passes
`api.OnAuthRefused(cmdsurface.ProjectionAuthRefusal(b))` so its
refusals land in the same audit stream.

#### MountREST (deprecated)

```go
func MountREST(b *Bridge, r *api.Router, opts ...RESTOption) error
```

**Deprecated.** Use `MountProjection` (or `service.WithAPI`); send a call
envelope over `rpc` instead. Frozen until removal; see
[Status](#status).

Wire shape: `POST {prefix}/{path}` with a JSON `Invocation` body,
returns a JSON `Result`. `prefix` defaults to `/cmd`; path segments are
the leaf's cobra path joined with `/`.

Options:

- `WithRESTPrefix(prefix string)` — change the URL prefix.
- `WithRESTAuth(api.AuthFunc)` — wire auth for leaves where
  `Class.AuthRequired` is true.
- `WithRESTMiddleware(...func(http.Handler) http.Handler)` — install
  outermost middleware.
- `WithRESTOpenAPI(humaAPI any)` — register one OpenAPI operation per
  mounted leaf (no second handler installed).
- `WithRESTMaxBodyBytes(n int64)` — request body cap; `0` keeps
  `api.DefaultMaxBodyBytes` (1 MiB), negative disables. Wraps
  outermost, ahead of auth and `WithRESTMiddleware`.

```bash
curl -X POST http://localhost:8080/cmd/widget/add \
  -H 'content-type: application/json' \
  -d '{"flags":{"name":"foo"}}'
```

Sentinel-error mapping: `ErrUnknownCommand` → 404 `unknown_command`,
`ErrSurfaceNotEnabled` → 404 `not_enabled`, `ErrNotInvocable` → 404
`not_invocable`, `ErrDestructiveBlocked` → 403 `destructive_blocked`,
`ErrPermissionDenied` → 403 `permission_denied`, body over the cap →
413 `body_too_large` (a declared `Content-Length` or a chunked body
crossing the cap mid-read, audited as `ErrBodyTooLarge`); any other
error goes through `api.MapError`. Confirmation-required leaves require an
`X-Confirm-Token` header (presence-only, value not validated). See
`go/transport/cmdsurface/surface_rest_test.go`.

### RPC

```go
func MountRPC(b *Bridge, s rpcServerMount, opts ...RPCOption) error
```

To serve the tool's own tree under `<tool> service start` with no mounting
code, register the built-in service instead:
`rpcserve.With(rpcserve.Config{})` from `go/console/cli/rpcserve`
([task guide](../guides/expose-cli-over-grpc.md)). It calls `MountRPC`
with every option below wired to the shared auth, permission gate and
audit sinks. This section is for mounting by hand.

Wire shape: the `cmdsurface.v1.Commands` service at
`RPCServicePath = "/cmdsurface.v1.Commands/"`. Two procedures:
`Invoke` (unary) and `InvokeStream` (server-streaming).

**Schema.**
[`contracts/proto/cmdsurface/v1/commands.proto`](../../../contracts/proto/cmdsurface/v1/commands.proto)
is the source of truth; the Go types `Invocation`, `Meta`, `Result`
and `Event` mirror it. Go stubs are committed in
`go/transport/cmdsurface/gen/cmdsurfacev1`; other languages generate
their own from the proto file. The server offers no reflection
service, so clients are given the schema. Commands are addressed by
`Invocation.path`, not by procedure, so the schema does not change
when the command tree does.

**Codecs and protocols.** The handler is the generated Connect
handler, so it answers every protocol connect-go serves: Connect with
binary proto (`application/proto`) or JSON (`application/json`),
gRPC (`application/grpc`) and gRPC-Web (`application/grpc-web+proto`).
JSON keys are snake_case (`exit_code`, `request_id`, `data_json`), the
Go struct tags' names; parsers accept lowerCamelCase too.

**Transport.** gRPC needs HTTP/2. `rpc.ListenAndServe`, and
`rpc.Server.HTTPServer` for a caller that binds its own listener,
serve HTTP/1.1 and unencrypted HTTP/2 with prior knowledge (h2c) on
one port, so all three protocols share it without TLS. Their write
timeout (10s) cuts an `InvokeStream` that runs longer; lift it per
call with `http.ResponseController.SetWriteDeadline`, as the `rpc`
service does.

**Clients.**

```go
// connect-go, Connect protocol over HTTP/1.1 or HTTP/2
client := cmdsurfacev1connect.NewCommandsClient(http.DefaultClient, "http://127.0.0.1:8082")
res, err := client.Invoke(ctx, connect.NewRequest(&cmdsurfacev1.Invocation{
    Path: []string{"widget", "list"},
}))

// native gRPC: connect.WithGRPC() and an h2c HTTP client
p := new(http.Protocols)
p.SetUnencryptedHTTP2(true)
grpcClient := cmdsurfacev1connect.NewCommandsClient(
    &http.Client{Transport: &http.Transport{Protocols: p}},
    "http://127.0.0.1:8082", connect.WithGRPC(),
)
```

```bash
# any protocol from a shell: --protocol connect (default), grpc, grpcweb
buf curl --schema contracts/proto/cmdsurface/v1 \
  --protocol grpc --http2-prior-knowledge \
  --data '{"path":["widget","list"]}' \
  http://127.0.0.1:8082/cmdsurface.v1.Commands/Invoke
```

```ts
// gRPC-Web from a browser, stubs from protoc-gen-es
const client = createClient(Commands, createGrpcWebTransport({ baseUrl: "http://127.0.0.1:8082" }));
const res = await client.invoke({ path: ["widget", "list"] });
```

`RPCClientOptions()` is deprecated and kept for clients built on the
Go structs with `connect.NewClient`.

Options:

- `WithRPCInterceptors(ic ...connect.Interceptor)` — append
  interceptors on top of the server's own. Authenticate with
  `rpc.Authenticate`, which covers streaming calls;
  `rpc.AuthInterceptor` wraps unary calls only.
- `WithRPCCallMeta(fn)` — supply each call's `Meta` from what the host
  verified, `Established` included. `fn` receives the Meta the client
  claimed in the body and returns the one to run with; `Surface`
  stays pinned. Without it the claimed Meta is used as sent, caller
  included, and is never established.
- `WithRPCAuthenticated(fn)` — the predicate the `kit/auth-required`
  gate asks; a call it accepts runs as `EstablishedVerified`. Without
  it the gate reads the `Meta` `WithRPCCallMeta` returned. An
  `Authorization` header or a claimed caller is never enough, so a
  bare `MountRPC` refuses every auth-required leaf.
- `WithRPCHandlerOptions(opts ...connect.HandlerOption)` — handler
  options such as `connect.WithReadMaxBytes`, which overrides
  `WithRPCMaxBodyBytes`.
- `WithRPCAdmittedInterceptors(ic ...connect.Interceptor)` —
  interceptors that see only calls every gate admitted, around the
  run. A refused call never reaches them; a call they refuse does not
  run and is audited with their error. The request they see is the
  body as sent, so its `meta` is a claim; a streaming interceptor's
  conn replays the request message once.
- `WithRPCMaxBodyBytes(n int64)` — per-message cap after
  decompression, through `connect.WithReadMaxBytes`; `0` keeps 1 MiB,
  negative disables. connect-go refuses an oversized message itself
  with `CodeResourceExhausted` on every protocol. The refusal happens
  before any interceptor or handler, so it is not audited.

Per-leaf gates: `WithRPCAuthenticated`, or by default an established
`Meta`, when `Class.AuthRequired`; `X-Confirm-Token` header when
`Class.RequiresConfirmation`. Both procedures then pass the bridge's
gates through `Bridge.Admit` — `InvokeStream` before the first
message — so a streamed refusal is the
stream's error with no event sent. Error mapping: unknown /
not-enabled / not-invocable → `CodeNotFound`, destructive-blocked and
permission-denied → `CodePermissionDenied` (the message names which),
unauthenticated → `CodeUnauthenticated`, confirmation missing →
`CodeFailedPrecondition`. See
`go/transport/cmdsurface/surface_rpc_test.go` and
`surface_stream_gates_test.go`.

### MCP

```go
func MountMCP(b *Bridge, r *api.Router, opts ...MCPOption) error
```

**Deprecated.** Serve MCP with the `mcp` service (`mcpserve.With`) or
mount [`mcpsdk`](mcpsdk.md) on a bridge. Frozen until removal; see
[Status](#status).

Wire shape: MCP JSON-RPC 2.0 at the configured path (default `/mcp`),
serving **both protocol revisions from the one mount**:

- **2024-11-05** — `initialize`, `ping`, `tools/list`, `tools/call`;
  plain JSON-RPC bodies, no required headers. A notification (no `id`
  member) is never answered: HTTP 202, empty body, not processed.
- **2026-07-28** — stateless per-request `_meta` (reserved
  `io.modelcontextprotocol/*` keys), `server/discover`, header
  routing with `MCP-Protocol-Version` / `Mcp-Method` / `Mcp-Name`
  header-body validation (`-32020` on mismatch), `resultType` +
  serverInfo-stamped result envelopes, `ttlMs` / `cacheScope` cache
  hints on list results, and GET / DELETE answered with 405.

Each POST routes to exactly one revision's handler by per-request
detection: `initialize` is always legacy; a modern marker
(`Mcp-Method` / `Mcp-Name` header, the reserved `_meta`
protocolVersion key, or `method: "server/discover"`) routes modern;
everything else takes the legacy path byte-for-byte unchanged. Full
precedence rules, edge cases and the modern validation order:
[Expose your CLI over MCP](../guides/expose-cli-over-mcp.md#routing-precedence).

Tool name is the dotted leaf path (e.g. `widget.add`). Flag schema is
derived from the leaf's pflag set; positional arguments declared in
`kit/args` ride in one `args` property, an array of strings in
declared order (see
[positional arguments](../guides/expose-cli-over-mcp.md#positional-arguments)).
`Result.Stdout` becomes a text content block, non-zero `ExitCode` sets
`isError: true`. The modern path additionally emits `Result.Data` as
`structuredContent`.

Options:

- `WithMCPPath(path string)` — override `/mcp`.
- `WithMCPServerInfo(name, version string)` — identity returned by
  `initialize`, reported by `server/discover`, and stamped into every
  modern result's `_meta` serverInfo.
- `WithMCPSpecVersions(versions ...MCPSpecVersion)` — pin the enabled
  revision set (`MCPSpec20241105`, `MCPSpec20260728`); absent = both.
  An empty call or an unrecognized version fails the mount.
- `WithMCPCacheHints(ttl time.Duration, scope MCPCacheScope)` — set
  `ttlMs` / `cacheScope` on modern `server/discover` and `tools/list`
  results; absent = `0` / `"private"`. A negative ttl or unknown
  scope fails the mount.
- `WithMCPOriginAllowlist(origins ...string)` — exact-match `Origin`
  validation on the modern path (403 on mismatch); absent = no check.
  Configure it (or bind to localhost) on any routable deployment.
- `WithMCPMaxBodyBytes(n int64)` — request body cap, applied before
  either revision's handler; `0` keeps 1 MiB, negative disables. Over
  it: HTTP 413 with a JSON-RPC error, code `-32600`,
  `data: {"reason":"body_too_large","limit":<n>}`, `id: null`,
  audited as `ErrBodyTooLarge`.
- `WithMCPConfirmationKey(key []byte)` — enable the spec 2026-07-28
  MRTR confirmation flow for `kit/requires-confirmation` leaves on
  the modern path: clients declaring the `elicitation` capability get
  a `resultType: "input_required"` round-trip with an HMAC-SHA-256
  protected `requestState` instead of the `X-Confirm-Token` header
  gate (which remains for everyone else). Key must be non-empty and
  shared across instances; mount fails on an empty key.

The declarative `mcp:` config block (`MCPConfig`) mirrors these
options field-for-field and is deprecated with them; see
[Declarative surface blocks](#declarative-surface-blocks).

Protocol reference: <https://modelcontextprotocol.io/specification>.
Adopter walkthrough:
[expose-cli-over-mcp.md](../guides/expose-cli-over-mcp.md).
See `go/transport/cmdsurface/surface_mcp_test.go`,
`surface_mcp_dispatch_test.go`, `surface_mcp_modern_test.go`, and
`surface_mcp_modern_confirm_test.go`.

### WebSocket

```go
func MountWS(b *Bridge, r *api.Router, opts ...WSOption) error
```

Wire shape: GET `/ws/cmd` upgrade. JSON frames in both directions:

```
client → server  {"op":"invoke","id":"<corr-id>","invocation":{...}}
client → server  {"op":"cancel","id":"<corr-id>"}
server → client  {"op":"event","id":"<corr-id>","event":{...}}
server → client  {"op":"result","id":"<corr-id>","result":{...}}
server → client  {"op":"error","id":"<corr-id>","error":{"code":"...","message":"..."}}
```

Options:

- `WithWSPath(path string)` — override `/ws/cmd`.
- `WithWSHub(*api.Hub)` — bring your own hub (caller owns lifecycle).
- `WithWSContext(ctx context.Context)` — bound the lifetime of the hub
  goroutine MountWS starts when no hub is supplied.
- `WithWSAcceptOrigins(origins ...string)` — allow non-same-origin
  upgrades.
- `WithWSAuth(api.AuthFunc)` — authenticate every upgrade through
  `api.Auth`; its claims are the identity of every invocation on the
  connection, replacing the caller a frame names. Without it an
  `api.Auth` on the router is the only verifier.
- `WithWSMaxMessageBytes(n int64)` — per-message read cap; `0` keeps
  `DefaultWSMaxMessageBytes` (32 KiB, the websocket library's own
  default), negative disables. A message over it closes the
  connection with status `1009` (message too big), audited as
  `ErrBodyTooLarge`.

Safety gates fire at upgrade time using the aggregate matrix of every
WS-enabled leaf (strictest wins): an auth-required leaf needs a
verified upgrade request (401 `unauthenticated` otherwise; a bare
`Authorization` header is not verification). Each `invoke` frame is then admitted
through `Bridge.Admit`, with the gates, errors and audit of `Invoke`.
A refusal is the invocation's only frame, an `error` frame for its id
(`unknown_command`, `not_enabled`, `not_invocable`,
`destructive_blocked`, `permission_denied`); the connection stays
open for other invocations. See
`go/transport/cmdsurface/surface_ws_test.go`.

### SSE

```go
func MountSSE(b *Bridge, r *api.Router, opts ...SSEOption) error
```

Wire shape: `GET {prefix}/{path}/stream?arg=<v>&flag.<name>=<v>`.
Response is `text/event-stream` carrying `event` frames followed by
exactly one terminal `result` (success) or `error` (failure) frame.
A 15-second comment heartbeat keeps idle streams alive through proxies.

Options:

- `WithSSEPrefix(prefix string)` — change the URL prefix.
- `WithSSEAuth(api.AuthFunc)` — auth for leaves with
  `Class.AuthRequired`; its claims are the call's identity. Unset,
  those leaves answer 401.
- `WithSSEMiddleware(...func(http.Handler) http.Handler)` — install
  outermost middleware.

```bash
curl -N 'http://localhost:8080/cmd/widget/list/stream?flag.format=json'
```

The request is admitted through `Bridge.Admit` before the stream
opens, with the gates, errors and audit of `Invoke`, so a refusal is
an HTTP status with a JSON body, never a frame inside a `200`:
`unknown_command` / `not_enabled` / `not_invocable` → 404,
`destructive_blocked` / `permission_denied` → 403; the route's auth
and confirmation checks answer 401 / 428 before that. Once the stream
has begun, every further error is an `event: error` frame. See
`go/transport/cmdsurface/surface_sse_test.go`.

A client already using the REST projection streams through its
`<route>/stream` twins instead: same frames, the command's projected
method. `MountSSE` is the choice for a browser `EventSource` (every
leaf a `GET`) or for streaming a command that is not on REST; see
[Status](#status).

### Bus

```go
func MountBus(
    b *Bridge,
    sub Subscriber,
    pub api.EventPublisher,
    bindings []BusBinding,
    opts ...BusOption,
) (cleanup func(), err error)
```

Wire shape: per `BusBinding`, the surface subscribes to `RequestTopic`,
decodes each message payload as `{args, flags, meta}` JSON, invokes the
bridge, and publishes the `Result` (or error envelope) to
`ResponseTopic` when set. `Subscriber` is the adopter's pub/sub adapter
(Kafka, NATS, Redis Streams, in-process). A message is authenticated
only by the `BusAuthenticator` given with `WithBusAuth`; the
confirmation gate inspects `msg.Headers["x-confirm-token"]`.

Options:

- `WithBusContext(ctx context.Context)` — parent context for every
  subscription.
- `WithBusLogger(fn)` — printf-style logger for non-fatal errors.
- `WithBusAuth(fn BusAuthenticator)` — verify every message (typically
  its `authorization` header) and return claims; the message runs as
  their principal, tenant and scopes, established. A message `fn`
  refuses is answered `unauthenticated` and audited with
  `ErrAuthRefused`. Without it nothing on the bus is authenticated
  and `kit/auth-required` leaves are refused.

All application failures (decode, bridge refusal, runner error) are
conveyed as `{"error":{"code":"...","message":"..."}}` on the response
topic. Refusal codes: `unauthenticated`, `unknown_command`,
`not_enabled`, `not_invocable`, `destructive_blocked`,
`permission_denied`; anything else is `internal`. The handler returns
`nil` to the subscriber in every case — bus protocols do not signal
app errors via redelivery. Without `WithBusAuth` the permission gate
sees the `meta.caller` the message carries, which the publisher
chooses, as an unestablished claim; with it, the verified principal. See
`go/transport/cmdsurface/surface_bus_test.go`.

### Cron

```go
func MountCron(
    b *Bridge,
    engine CronEngine,
    schedules []CronSchedule,
    opts ...CronOption,
) (cleanup func(), err error)
```

Wire shape: per `CronSchedule`, the engine fires at `Expr` in
`Timezone`, calling `Bridge.Invoke` with `Meta.Caller = "cron"`. The
default engine is `DefaultCronEngine()`, backed by `robfig/cron/v3`
(5-field expression, per-schedule timezone via `CRON_TZ=` prefix).
`AuthRequired` leaves are refused at mount unless opted in with
`WithCronAllowAuth(true)`.

Options:

- `WithCronContext(ctx context.Context)` — context handed to each
  `Bridge.Invoke`.
- `WithCronResultSink(fn)` — callback for each completed run.
- `WithCronAutostart(autostart bool)` — control engine.Start lifecycle.
- `WithCronLogger(fn)` — printf-style diagnostic logger.
- `WithCronAllowAuth(allow bool)` — permit auth-required leaves.

Adopters wanting River, Temporal, or a hosted scheduler implement
`CronEngine` and pass it instead of `DefaultCronEngine()`. See
`go/transport/cmdsurface/surface_cron_test.go`.

### Library (in-process Go API)

```go
func InvokeArgs(ctx context.Context, b *Bridge, argv []string, opts ...InvokeOption) (Result, error)
func StreamArgs(ctx context.Context, b *Bridge, argv []string, out chan<- Event, opts ...InvokeOption) error
```

Parses `argv` as the same shape cobra parses on the command line,
forces `Meta.Surface = SurfaceLib`, and dispatches via the bridge:
`InvokeArgs` through `Bridge.Invoke`, `StreamArgs` through
`Bridge.Admit` and `Admission.Stream`, so both return the same
refusals (`ErrPermissionDenied`, `ErrNotInvocable`, …). A refused
`StreamArgs` leaves `out` open; an admitted one closes it when the
run ends. In-process calls are not audited.

Options:

- `WithFlag(name string, value any)` — override / inject a typed flag.
- `WithCaller(string)` — set `Meta.Caller`.
- `WithTraceID(string)` — set `Meta.TraceID`.
- `WithExtra(key, value string)` — add to `Meta.Extra`.

```go
res, err := cmdsurface.InvokeArgs(ctx, b,
    []string{"widget", "add", "--name", "foo"},
    cmdsurface.WithCaller("test"))
```

See `go/transport/cmdsurface/surface_lib_test.go` and
`go/transport/cmdsurface/example_lib_test.go`.

### Webhook (inbound)

```go
func MountWebhooks(b *Bridge, r *api.Router, mappings []WebhookMapping, opts ...WebhookOption) error
```

Wire shape: `POST {prefix}/{Name}` per mapping. The handler reads up to
`WithWebhookMaxBody` (default 1 MiB), runs `mapping.Auth.Verify(r, body)`
(`AuthNone` / `AuthHMAC` / `AuthBearer`), executes `FlagMap` and
`ArgsTemplate` against a root of `{.body, .headers, .query, .path}`,
invokes the bridge, and responds 202 Accepted on success.

Options:

- `WithWebhookPrefix(prefix string)` — change the URL prefix.
- `WithWebhookMaxBody(n int64)` — cap inbound body size.
- `WithWebhookResultLog(fn)` — synchronous callback after every invoke.
- `WithWebhookAllowConfirmation()` — accept mappings on leaves with
  `Class.RequiresConfirmation` (the `Auth` scheme is the gate).

```go
m := cmdsurface.WebhookMapping{
    Name:    "widget-create",
    Path:    []string{"widget", "add"},
    FlagMap: map[string]string{"name": "{{ .body.title }}"},
    Auth: cmdsurface.AuthHMAC{
        Header: "X-Hub-Signature-256",
        Prefix: "sha256=",
        Secret: []byte(os.Getenv("WIDGET_HOOK_SECRET")),
    },
}
```

`AuthHMAC` and `AuthBearer` use constant-time comparison. Mappings
targeting auth-required leaves with `AuthNone` are refused at mount.

Bridge refusals: the mapping names the leaf, so a leaf the server
cannot run here is the server's fault — `500 unknown_command`,
`500 not_invocable` — while `403 not_enabled`,
`403 destructive_blocked` and `403 permission_denied` refuse the call.
Anything else goes through `api.MapError`. The permission gate sees
the mapping's `Name` as the caller. See
`go/transport/cmdsurface/surface_webhook_test.go`.

### OAuth callback

```go
func MountOAuth(b *Bridge, r *api.Router, providers []OAuthProvider, store StateStore, opts ...OAuthOption) error
```

Wire shape: `GET {prefix}/{Name}/authorize` issues a state nonce and
redirects to the upstream provider's authorize URL; `GET
{prefix}/{Name}/callback` validates the state via `StateStore.Consume`,
extracts query parameters into flags per `FlagFromQuery`, and invokes
the leaf. Validated state IS the authentication — the bridge skips
`Class.AuthRequired` gates on the OAuth callback surface.

Options:

- `WithOAuthPrefix(prefix string)` — change the URL prefix.
- `WithOAuthStateTTL(d time.Duration)` — state lifetime (default 10m).
- `WithOAuthAuthorizeFn(fn func(provider string) (string, error))` —
  return the upstream provider's authorize URL.

RFC 9207 issuer validation: set `OAuthProvider.ExpectedIssuer` to
the provider's issuer identifier (absolute URL, no query/fragment —
checked at mount) and the callback requires an `iss` query parameter
equal to it (simple string comparison) on every response, error
responses included, rejecting with `missing_iss` / `issuer_mismatch`
before provider-error handling and state consumption. The validated
issuer rides `Meta.Extra["oauth_issuer"]`; map `"iss"` in
`FlagFromQuery` to hand it to the leaf. Unset = check disabled. See
`go/transport/cmdsurface/surface_oauth_iss_test.go`.

`InMemoryStateStore` is provided for single-process adopters; multi-
replica deployments wire a shared store. Leaves with
`Class.RequiresConfirmation` are refused at mount (redirect flow has
no token-prompt surface).

Bridge refusals render as `OAuth callback error: <code>` (or a 302 to
`ErrorRedirect` with `?error=<code>`): `unknown_command`,
`not_enabled` and `not_invocable` are 500 (the provider names the
leaf, so it is the server's fault), `destructive_blocked` and
`permission_denied` are 403, anything else `500 internal_error`. The
permission gate sees the provider's `Name` as the caller. See
`go/transport/cmdsurface/surface_oauth_test.go`.

### Signed URL

```go
func MountSigned(b *Bridge, r *api.Router, key []byte, store NonceStore, opts ...SignedOption) error
```

Wire shape: `GET {prefix}/{token}` (default prefix `/x`). The token is
`base64url(SignedToken JSON) "." base64url(HMAC-SHA256 tag)`. The
verifier consumes the nonce via `store.Consume`, builds the invocation
from the token's baked-in `Path` / `Args` / `Flags`, and dispatches.
Issuance is separate from verification (`SignedIssuer.Issue` /
`IssueViaBridge`) — a job worker can mint URLs while only the public
router mounts the verifier.

Options:

- `WithSignedPrefix(prefix string)` — change the URL prefix.
- `WithSignedSuccessRedirect(url string)` — respond with 302 instead of
  200 + JSON on success.
- `WithSignedErrorRedirect(url string)` — respond with 302
  `?error=<code>` instead of the default plain JSON error.

The signed URL IS the auth (effectively a bearer token):
`Class.AuthRequired` and `Class.RequiresConfirmation` gates are skipped.
Destructive leaves still require `Policy.AllowDestructiveOn` to include
`SurfaceSigned` — otherwise MountSigned refuses to mount.
`InMemoryNonceStore` is provided for single-process adopters; multi-
replica deployments need a shared backend (Redis, DB).

Token failures answer `400 malformed`, `401 bad_signature` /
`expired` / `nonce_used` (or a 302 to the error redirect). Bridge
refusals use the [REST](#rest) mapping — `404 not_invocable`,
`403 permission_denied` among them — as JSON, whatever the error
redirect. The permission gate sees the token's `Caller`, which the
issuer signed. See `go/transport/cmdsurface/surface_signed_test.go`.

### FaaS — AWS Lambda

```go
func LambdaHandler(b *Bridge, cfg LambdaConfig) (func(ctx context.Context, event json.RawMessage) (json.RawMessage, error), error)
```

Returns a Lambda handler closure. `LambdaConfig.Event` selects the
event family:

- `EventAPIGatewayV2`, `EventAPIGatewayV1` — HTTP-triggered.
- `EventEventBridge` — scheduled / event-rule.
- `EventSQS` — one bridge call per record, with per-record
  `BatchItemFailures` for redelivery.
- `EventDirect` — the event JSON IS the `Invocation`.

`Mapping` (ignored for `EventDirect`) declares the leaf and
template-driven flag / args extraction; the template engine matches the
Webhook surface. Validation happens at handler-build time: unknown
leaves, leaves without `SurfaceFaaS` enabled, destructive leaves
without policy opt-in, and confirmation-required leaves all return
errors. The bridge captures into the closure once and is reused across
warm invocations.

An API Gateway request is established only when a gateway authorizer
(JWT, IAM, Lambda, Cognito) verified it; without one an auth-required
leaf answers `401 unauthenticated`. EventBridge, SQS and direct
events are invoked by a principal IAM let invoke the function, and are
established by the platform.

Bridge refusals on the API Gateway families answer
`{"code","message"}`: `401 unauthenticated`, `500 unknown_command`, `500 not_invocable` (the
`Mapping` names the leaf, so it is the deployment's fault),
`403 not_enabled`, `403 destructive_blocked`, `403 permission_denied`,
anything else `500 internal_error`. EventBridge and direct events
return the error itself; SQS reports the record in
`BatchItemFailures`, so a refusal is redelivered until the queue's
redrive policy stops it. The permission gate sees `lambda` as the
caller. See `go/transport/cmdsurface/adapter_lambda_test.go`.

### FaaS — Cloud Run

```go
func RunCloudRun(b *Bridge, cfg CloudRunConfig) error
```

Starts a Cloud Run-shaped HTTP server: reads `$PORT` (override via
`cfg.Port`), serves until SIGTERM with `cfg.ShutdownGrace` (default 9s),
mounts the surfaces named in `cfg.Surfaces` (`Projection`, `SSE`,
`WS`) with default options, then runs `cfg.Mounts` in order on the
same router. A `MountFunc` (`func(*Bridge, *api.Router) error`) is the
seam for MCP — `mcpsdk` imports this package, so the adapter takes
the mount from the caller — and for any surface that needs options:

```go
err := cmdsurface.RunCloudRun(b, cmdsurface.CloudRunConfig{
    Surfaces: cmdsurface.CloudRunSurfaces{Projection: true, SSE: true},
    Mounts: []cmdsurface.MountFunc{
        func(b *cmdsurface.Bridge, r *api.Router) error {
            return mcpsdk.Mount(b, r, mcpsdk.WithStateless())
        },
    },
})
```

A failing mount stops startup before the listener binds. `REST` and
`MCP` in `CloudRunSurfaces` are deprecated with the mounts they call.
Webhook / OAuth / Signed go through `Mounts` too, or through a
pre-built `cfg.Router`. See
`go/transport/cmdsurface/adapter_cloudrun_test.go` and
`examples/cmdsurface-faas/cmd/cloudrun`.

## Sinks

Sinks are orthogonal fan-out targets. `Sink.Emit(ctx, inv, res, err)`
is the contract; `SinkSet` is a slice of `SinkSpec` filters (by
surface, path pattern, success/error).

Two paths reach a sink:

- **Bridge-registered sinks** (`WithSinks` — from Go, or from a YAML
  `sinks:` list through
  [`Config.SinkSpecs`](#declarative-surface-blocks) — or the telemetry
  sink `FromConfig` adds). `Bridge.Invoke` (and `Bridge.Admit` /
  `Admission.Stream`) emits to them for every refusal
  — unknown command, surface not enabled, the destructive ceiling,
  the permission gate — and for every execution on a remote surface
  (every surface but `cli` and `lib`). A transport reports its own
  pre-bridge refusals through `Bridge.Audit`, with
  `ErrAuthRefused` for a failed authentication, so one stream carries
  every verdict with the same `Meta` (`MountMCP` does not report its
  auth refusal). The MCP confirmation gates emit here too; see
  [Confirmation verdicts](#confirmation-verdicts).
- **Runner-wrapping sinks** (the `sinkRunner` pattern below) observe
  only invocations that reach the `Runner`, on every surface including
  the local ones. They are the adopter's own path and are unaffected.

An audit record's verdict is `err` when the call was refused before
running and `res.ExitCode` when it ran. `SinkSpec.OnError` matches
either (`err != nil || res.ExitCode != 0`); `OnOK` matches neither.
Where a confirmation refusal lands depends on which gate refused; see
[Confirmation verdicts](#confirmation-verdicts).

Built-in implementations:

- `LogSink` — `log/slog` records.
- `FileSink` — JSON-Lines append to an `io.Writer`.
- `WebhookSink` — POST `{invocation, result, error}` envelope to a URL,
  with optional HMAC signing via `Sign func(body) (header, value)`.
- `BusSink` — publish the same envelope via an `api.EventPublisher`.
- `ChainSink` — append to a tamper-evident, hash-chained log
  (`security.AuditLog`): who ran what, with args, flags and the
  verdict, never the output. Each record carries the SHA-256 of the
  one before it; `security.VerifyAuditLog` reports the first record
  that was edited, deleted, reordered or inserted. Kit-shipped
  services open one from `services.<svc>.audit.sinks: [chain]`, and
  `service.WithAuditCommand` mounts `<tool> audit verify`; see
  [the secure serving guide](../guides/secure-remote-serving.md#keep-a-tamper-evident-trail).
- `TelemetrySink` — fan-out into the kit-telemetry pipeline. See the
  "Telemetry sink" section below.

### Confirmation verdicts

The bridge has no confirmation gate: confirmation is the command's own
flag, so a command that refuses for want of it has run, and its record
carries `err == nil` and a non-zero `res.ExitCode`. A surface that
gates confirmation itself refuses before the bridge. Of those, only
the MCP surfaces emit a record, with the verdict in `err` and an empty
`Result`:

| Surface | Event | `err` | `Extra` |
|---|---|---|---|
| `mcpsdk` | no `X-Confirm-Token`, and no elicitation the client can answer | `mcpsdk.ErrConfirmationRequired` | no `mcp_*` key |
| `mcpsdk` | the user declined or dismissed the elicitation | `mcpsdk.ErrConfirmationDeclined` | no `mcp_*` key |
| `mcpsdk` | a presented `requestState` failed verification | `mcpsdk.ErrConfirmationStateRejected` | no `mcp_*` key |
| `MountMCP`, `2026-07-28` | a presented `requestState` failed verification | unexported; message `cmdsurface: mcp confirmation requestState failed verification` | `mcp_spec_version`, `mcp_confirm_rejection: request_state_verification_failed` |

Match the `mcpsdk` records with `errors.Is` against its sentinels;
redaction keeps their identity. `MountMCP`'s sentinel is not exported,
so match its record on `Extra["mcp_confirm_rejection"]`. On the calls
it hands the bridge, `MountMCP`'s `2026-07-28` era also stamps
`mcp_spec_version`, plus `mcp_client_name` and `mcp_client_version`
when the request carried client info; its legacy era and `mcpsdk`
stamp no `mcp_*` key.

Nothing is recorded when a header gate refuses a call without
`X-Confirm-Token` (`MountMCP` on either era, `MountREST`, `MountSSE`,
`MountWS`, `MountRPC`, `MountBus`), when `MountMCP`'s elicitation is
declined, when the `mcpsdk` tasks path asks or is declined, or when an
authentic `requestState` has expired, which re-asks the question on
both MCP surfaces.

### Redaction

`SinkSet.Emit` is the one redaction point: every sink in the set
receives the same redacted copy of `inv`, `res` and `err`, and the
caller's values are left untouched. Both paths above go through it —
`Bridge.Invoke`, `Bridge.Audit`, and a `sinkRunner` calling
`SinkSet.Emit`. Calling a `Sink`'s own `Emit` directly bypasses it.
Redaction has no off switch.

Four checks find a secret:

| Check | Catches | Result |
|---|---|---|
| `kit/secret` annotation (`MarkFlagSecret`), or `AuditRedaction.SecretFlags` | a flag, by declaration | value masked |
| `kit/secret-output` annotation (`MarkOutputSecret`) | a field of the command's output, or all of it, by declaration | value masked; stdout and stderr not kept |
| Name reads as secret | flags, `Meta.Extra` keys, `--name=value` and `--name value` args, map keys in `Data` | value masked |
| Content rules: `redact.Default()`, then `AuditRedaction.Rules` | credential- or PII-shaped text in any other flag value, arg, `Extra` value, stdout, stderr, `Data` string, or error message | the match masked |

A value masked by the first three checks is also replaced wherever it
recurs in the record (a command echoing its `--dsn`, an error quoting
a token), once it is at least 4 bytes and not `true`/`false`.

The name check matches, after lowercasing and dropping separators:
`token`, `passw`, `passphrase`, `secret`, `credential`, `bearer`,
`cookie`, and `apikey`/`accesskey`/`privatekey`/`signingkey`/
`encryptionkey`/`masterkey`/`sessionkey`/`clientkey` anywhere in the
name; `auth`, `authorization`, `pwd`, `otp`, `jwt`, `session`, `creds`
as a whole word; `key`, `pass`, `pin` only as the whole name. It errs
toward masking: `--max-tokens` is masked, `--sort-key` and
`--idempotency-key` are not. Map keys in `Data` mask only string and
nested values; numbers and booleans stay.

Also:

- `Meta.Caller`, `Tenant`, `RequestID`, `TraceID` and
  `IdempotencyKey` are provenance and pass through. The `Extra` keys
  kit's own transports stamp (`remote_addr`, `peer_addr`, `http_method`,
  `http_path`, `scopes`, `oauth_issuer`, the `mcp_*` keys) skip the
  content rules, which would otherwise mask the remote address.
- A field longer than 4 KiB, or `Data` whose strings total more, is
  replaced by `[withheld from audit: …]` rather than shipped
  unscanned. `AuditRedaction.MaxFieldBytes` (config
  `services.<svc>.audit.redact.max_field_bytes`) moves the limit.
- The error keeps its identity for `errors.Is` (`ErrAuthRefused`
  still matches) but has no `Unwrap`: unwrapping would reach the
  unredacted message.
- When every matching sink ignores output — `FileSink` with the
  default format, `LogSink` above debug level, `TelemetrySink` —
  `Stdout`, `Stderr` and `Data` are dropped instead of scanned.
- Cost: a typical record of short flags and output costs about
  50 µs; the redact package skips rules whose literals are absent
  before running any regex. A 4 KiB field costs a few milliseconds at
  most (see `go/core/redact/PERF.md`), so raising the limit trades
  latency on every invocation for longer outputs kept.

#### Secret output

A command that returns a secret to its caller (a decrypted identifier,
a minted credential) declares which part of its output that is. The
declaration is the output-side twin of `MarkFlagSecret`, and sits
beside the output schema it refers to:

```go
_ = cli.SetOutputSchema(cmd, cli.OutputSchema{Type: &revealed{}, Version: "1.0"})
_ = cmdsurface.MarkOutputSecret(cmd, "value")   // fields of the structured output
_ = cmdsurface.MarkOutputSecret(printsText)     // no field: the whole output
```

Field names are keys of the structured output (the property names the
output schema declares). A key is matched wherever it appears in the
result, nested objects and lists of rows included, and a command's
records never carry the value under it: it is replaced by
`***REDACTED***`, as are copies of it elsewhere in the record. The
name check above keeps working beside it.

For a command declaring anything secret:

- A record keeps no `Stdout` or `Stderr` (they become the marker, or
  stay empty), because text cannot be parsed for the value. The same
  goes for the lines of a streamed run: no record is made from them.
- A declaration of the whole output also masks all of `Data`.
- The error a run fails with is recorded as a marker, with its
  identity kept for `errors.Is`, unless the toolkit raised it around
  the run (a deadline, an overload, a cancellation). The caller is
  returned the error as it was.
- The result cache does not store the result, and the idempotency
  ledger does not record the run (a retry under its key runs again):
  either would keep a copy of the answer.
- A cron job's result callback (`WithCronResultSink`) receives the
  redacted result: a job has no caller who asked for the value.

What does not change: the response to the caller, on every transport
(the REST body, the gRPC `data_json`, MCP `structuredContent` and text
blocks, the socket envelope, streamed events, the bus reply
topic), byte for byte. Redaction happens in `SinkSet.Emit` before any
sink, a custom one included, receives the record; a `Sink`'s own `Emit`
called directly, or `SinkSet.Emit` called without the context the
bridge stamps, sees only what it is handed.

A field the output schema does not declare, a declaration that is
not `*` or a JSON array of names, or field names with no output
schema at all, is a registration error: `MarkOutputSecret` fails when
the schema is already set, `Root.Validate` reports it, and the bridge
leaves the command off every served surface
(`cmdreflect.ReasonMalformedSchema`, listed by `Bridge.NonInvocable`).
A typo therefore never leaves a value unredacted without a sound.
`Leaf.SecretOutput` reports what a leaf declares.

Declare a flag secret in code with `MarkFlagSecret`; the annotation
lives on the flag, so a persistent flag marked on the root is secret
on every command that inherits it. Add flags or rules for one bridge
with `WithAuditRedaction(cmdsurface.AuditRedaction{...})`; kit-shipped
services read `services.<svc>.audit.redact.secret_flags`, `.patterns`
and `.max_field_bytes` (then `services.all.audit.redact.*`) into it.
The block cannot switch redaction off; it has no `enabled` key, and an
unknown key is refused at validation.

## Telemetry sink

The telemetry sink fans every cmdsurface invocation completion into the
kit-telemetry pipeline so operators can observe what their binary is
doing without each adopter rebuilding identity, redaction, consent, and
transport. It is the first (and currently the only) sink type that
`FromConfig` constructs on the bridge's behalf; the other sinks need
backends only the adopter holds, so `Config.SinkSpecs` builds them and
the adopter passes them to `WithSinks` (or wraps the Runner). The
telemetry sink is the exception because the kit-telemetry pipeline owns
contracts (identity, redaction, mode, consent) that should not be
re-implemented per command.

### Default disabled

`Config.Telemetry` is `nil` by default. Adopters opt in by setting
`Telemetry.Enabled = true` (in YAML or in Go) and supplying a
`TelemetryEmitterProvider`. With the block absent the bridge constructs
nothing telemetry-related — no goroutines, no consent checks, no extra
bus subscribers. A non-nil block with `Enabled = false` round-trips
through config inspection but is otherwise inert.

### Anon vs Full

`Mode: "anon"` (the default when enabled) ships only the canonical
bounded fields — `command_path`, `exit_code`, `duration_ms`,
`occurred_at`, `kit_version`, and an optional `trace_id`. Args and
flags are dropped before the event is queued, so there is no path by
which a user-supplied value can reach the wire. Anon is the right tier
for fleet health, error rates, and version tracking; it is the safe
default for telemetry returned to the kit operator.

`Mode: "full"` additionally ships the post-redact `args` and `flags`
plus a synthetic `flags["_surface"]` stamp (kit-telemetry's canonical
`Event` has no `surface` column, so the sink folds the originating
surface into `flags` rather than dropping it). Every value passes
through `telemetry.MustLoadRedactor()` inside the emitter before
publish. Full is the right tier when the adopter needs to slice on
flag values during incident response. The values reach the sink
already redacted by `SinkSet.Emit` (see [Redaction](#redaction)), so
secret-marked and secret-named flags are masked before the emitter's
content rules run as a second layer.

### Size cap

`MaxBytes` (default `8192`) is the per-event ceiling applied after
translation and after redaction. The sink marshals the
`telemetry.Event` once — that JSON is the same payload the bus codec
will produce — and drops oversize events whole rather than truncating
them. Truncation could leak the prefix of a redacted token straddling
the cut point; whole-event drop is observable via
`Stats().DroppedOversize`.

### Trace correlation

`Invocation.Meta.TraceID` propagates verbatim into
`telemetry.Event.TraceID` (`omitempty`, so an unset trace ID disappears
from the wire). Surfaces that already populate `Meta.TraceID` (RPC
interceptors, REST middleware, signed-URL token claims) light up
trace-joined telemetry with no extra wiring. The full W3C span context
travels beside it in `Meta.Traceparent` and `Meta.Tracestate` (REST and
RPC read them from the `traceparent` / `tracestate` headers). OpenTelemetry
spans for served invocations — request, invocation, child process —
are [served-observability.md](served-observability.md).

### Non-blocking guarantee

`Sink.Emit` returns within ~1ms regardless of downstream pressure.
Internally the sink hands the event to a single buffered channel
(`ChannelCap` defaults to `256`) and a single drain goroutine ships
them in order to the emitter. A saturated channel surfaces as
`Stats().DroppedFull`; an emitter error (bus publish failure,
validator rejection that escapes the soft-refuse path) surfaces as
`Stats().DroppedDenied`. The producer's hot path never sees telemetry
backpressure — by design.

### Opt-in example

```go
cfg := cmdsurface.Config{
    // ... existing surfaces / commands / sinks ...
    Telemetry: &cmdsurface.TelemetryConfig{
        Enabled:    true,
        Mode:       "anon",
        ChannelCap: 256,
        MaxBytes:   8192,
    },
    TelemetryEmitterProvider: func() (*telemetry.Emitter, error) {
        // Adopters wire bus + redactor + topic prefix here.
        return telemetry.New(
            telemetry.WithBus(myBus),
            telemetry.WithTopicPrefix("myapp.telemetry.event"),
            telemetry.WithKitVersion(buildVersion),
        )
    },
}
bridge, err := cmdsurface.FromConfig(rootCmd, cfg)
if err != nil { /* ... */ }
defer bridge.Close(ctx) // flushes the drain goroutine
```

The provider is a factory (not a `*telemetry.Emitter` directly) so the
emitter and its bus are only built when the block resolves to enabled.
`Bridge.Close(ctx)` drains in-flight events through the emitter within
`ctx`'s deadline; adopters running long-lived servers should call it
during graceful shutdown.

### Verifying captured events

`kit telemetry inspect` reads spooled events post-redaction; use it to
confirm what is actually leaving the binary on a given machine before
shipping a config change. The same subcommand family
(`kit telemetry disable | enable | inspect | reset | status`) drives the
user-facing consent UX — see the adopter guide cross-link below.

### Cross-references

- kit-telemetry package:
  [`go/runtime/telemetry/README.md`](../../../go/runtime/telemetry/README.md)
- Adopter consent flow + `kit telemetry` subcommands:
  [`docs/adopters/guides/telemetry.md`](../guides/telemetry.md)
- Working wiring example:
  [`examples/cmdsurface/telemetry.go`](../../../examples/cmdsurface/telemetry.go)

## Safety matrix

How cobra annotations gate each surface:

| Annotation                     | CLI / Lib | REST / SSE / WS    | RPC                | MCP   | Webhook              | OAuth     | Signed              | Bus                   | Cron               | FaaS                 |
|--------------------------------|-----------|--------------------|--------------------|-------|----------------------|-----------|---------------------|-----------------------|--------------------|----------------------|
| `kit/side-effect=destructive`  | allowed   | `Policy.AllowDestructiveOn` | same | same  | same                 | same      | same                | same                  | same               | same                 |
| `kit/auth-required=true`       | n/a       | a verifying `api.Auth` (`WithRESTAuth`, `WithSSEAuth`, `WithWSAuth`, or the router's); 401 otherwise | `WithRPCAuthenticated` or an established `WithRPCCallMeta` | an `api.Auth` on the router | `WebhookAuth.Verify` is the gate; `AuthNone` is refused | state IS auth | signed URL IS auth | `WithBusAuth` | refused unless `WithCronAllowAuth(true)` | a gateway authorizer; IAM for queue, rule and direct events |
| `kit/requires-confirmation=true` | n/a     | `X-Confirm-Token` header (428 when missing) | same | n/a | refused unless `WithWebhookAllowConfirmation()` | refused at mount | skipped | `headers.x-confirm-token` | (cron has no confirm channel — refused if also auth-required without opt-in) | refused at mount |
| `kit/permissions=<csv>`        | allowed | every scope listed, from the verified credential; 403 `insufficient_scope` otherwise | same (`CodePermissionDenied`) | same (`isError`) | same | same | same | same | allowed (operator's schedule) | same; allowed for IAM-invoked events |

`kit/permissions` is parsed into `Leaf.Class.Permissions` and enforced
by the bridge itself, in the permission gate after the destructive
ceiling and before the Runner. On a remote surface the leaf runs only
when every listed scope is among the caller's: the comma-joined
`Meta.Extra["scopes"]` of a caller whose `Meta.Established` is
`verified`, which the transports fill from the verifier's claims
(`api.Claims.Scopes`, a socket `Identity.Scopes`). A caller the
transport established (`transport`: the `0600` socket file, MCP over
stdio, a cron schedule, an IAM-invoked Lambda) holds the owner's
authority and is not asked; an unestablished caller holds no scopes,
whatever its request claimed. Matching is exact. A leaf with no
`kit/permissions` is not checked.

Beside the scopes, a verified caller's `Meta.Extra` records how it was
verified, from the verifier's `api.Claims` (`api.AuthExtraOf`), each
entry only when non-empty:

| Key | Value |
|---|---|
| `auth.method` | the serve auth mode that accepted the credential: `jwt`, `jwks`, `oidc`, `apikey`, `mtls`, `session` |
| `auth.iss` | the token's `iss` |
| `auth.jti` | the token's `jti` |
| `auth.kid` | the `kid` of the key that verified the signature |
| `auth.azp` | the token's `azp`: the client it was issued to |
| `auth.act` | the token's `act` (RFC 8693 §4.1), the delegation chain, as compact JSON |

Every `auth.*` key (`api.IsAuthExtraKey`) is the verifier's alone: a
transport drops any a client wrote, verified or not, as it drops a
claimed `scopes`. They reach the audit record unmasked: they are
provenance, not credentials.

The refusal is an `*InsufficientScopeError` wrapping
`ErrInsufficientScope`, which wraps `ErrPermissionDenied`;
`RequiredScopes(err)` reads the annotation's scopes, which HTTP
surfaces name in `WWW-Authenticate: Bearer error="insufficient_scope",
scope="…"`.

The `PermissionFunc` (`WithPermission`) runs after the scope check and
is asked only about calls it admitted: the adopter's decision can
narrow the answer, never widen it. The default, `PermitAll`, adds
nothing.

A refusal is `ErrPermissionDenied` (403, `DENIED`, `permission_denied`),
unless the decision sets `PermissionDecision.Unauthenticated`: the
transport verified a credential, but the host does not admit the
principal behind it (it maps to nobody, or to an inactive account), so
the host does not know who is asking. The bridge then refuses with
`ErrAuthRefused`, the class a failed credential gets, and every
transport answers it as it answers one: 401 `unauthenticated` with
`WWW-Authenticate` over REST, SSE, the webhook, signed and OAuth
callback surfaces and the MCP HTTP surfaces that set a status, `Unauthenticated`
over Connect, gRPC and gRPC-Web, `UNAUTHENTICATED` over the socket, the
bus and WebSocket `unauthenticated` code, an `isError` result over MCP
stdio and the MCP SDK surface. The error wraps one sentinel, never
both. The decision's `Reason` travels with it to the caller and to
audit sinks; the credential never does. The refusal comes before the
rate limiter, so it spends no token and is not counted, as a failure
of the authentication stage is not. `Bridge.Verdict`, which discovery
asks, keeps the class. Ignored when `Allowed`.

`WithRateLimit(cfg)` adds the rate-limit gate right after it: one
token bucket per caller and side-effect tier (`RateTierRead`,
`RateTierWrite`, `RateTierDestructive`; `DefaultRateLimit` holds the
defaults), counted on remote surfaces only. A caller is `Meta.Caller`
with `Meta.Tenant`, else the client address in
`Meta.Extra["remote_addr"]` (behind a trusted proxy, the client it
forwarded; see `services.<svc>.trusted_proxies`), else the surface.
The refusal is a
`*RateLimitedError` wrapping `ErrRateLimited`; `RetryAfter(err)` reads
its hint. Without the option there is no limit; the kit-shipped
services install it from `services.<svc>.rate_limit`.

`WithQuota(q, ledger)` adds the quota gate (slot 9), after any idempotency replay
or result cache hit: `q.Ops` calls and `q.Bytes` output bytes per caller per
fixed `q.Window`, counted `q.Per` principal or tenant in a
`UsageLedger` over a `kv.Store` (`NewUsageLedger`); the counts survive a
restart only when that store does (the kit-shipped services count in memory
unless `service.WithUsageFile` or `WithUsageStore` says otherwise). A run that completes without error is counted afterwards;
a replay or a cache hit is not. The refusal is a `*QuotaExceededError` wrapping
`ErrQuotaExceeded`, which wraps `ErrRateLimited`; `RetryAfter(err)`
reads the time to the window's reset, and `QuotaKey(q, meta)` names
the caller's count. The kit-shipped services install it from
`services.<svc>.quota`.

`WithConcurrency(cfg)` adds the capacity gate, which a call passes
when it is about to run — in `Admission.Run` or `Admission.Stream`,
after any confirmation a surface asks for: `MaxInflight` calls run at
once and `MaxQueue` more wait, first come first served
(`DefaultConcurrency` holds the defaults, 32 and 64), counted on
remote surfaces only. The per-command deadline is armed before a call
queues, so waiting counts against it; a caller that goes away gives
its place up. Over the shared-tree `InProcessRunner`, which runs one
invocation at a time, one runs and the rest queue; with
`WithRootFactory` up to `MaxInflight` run in parallel;
`Bridge.Capacity()` reports the bound in force. The refusal is an
`*OverloadedError` wrapping `ErrOverloaded`, with a retry hint
`RetryAfter(err)` reads. A streaming transport calls
`Admission.Reserve` before it commits, so an overload is answered
with a status rather than inside the stream. `WithQueueObserver`
counts calls in and out of the queue. The kit-shipped services
install it from `services.<svc>.concurrency`.

The mappings of bridge sentinel errors to wire format are uniform:

| Bridge sentinel        | REST / SSE        | RPC               | WS / Bus / Webhook / Signed | OAuth        | Lambda            |
|------------------------|-------------------|-------------------|------------------------------|--------------|-------------------|
| `ErrUnknownCommand`    | 404 `unknown_command` | `CodeNotFound`  | `unknown_command`            | 500 (mount-time refusal) | event-type response |
| `ErrSurfaceNotEnabled` | 404 `not_enabled` | `CodeNotFound`    | `not_enabled`                | (mount-time refusal)     | (mount-time refusal) |
| `ErrDestructiveBlocked`| 403 `destructive_blocked` | `CodePermissionDenied` | `destructive_blocked` | 403 / (mount-time refusal) | (mount-time refusal) |
| `ErrNotInvocable`      | 404 `not_invocable` (projection: withheld at mount; SSE) | `CodeNotFound`; `NOT_INVOCABLE` (socket) | `not_invocable` (WS); passthrough | (mount-time refusal) | (mount-time refusal) |
| `ErrInsufficientScope` | 403 `insufficient_scope` + `WWW-Authenticate` (projection; SSE; REST) | `CodePermissionDenied`; `DENIED` (socket) | `insufficient_scope` (WS, Bus); 403 (Webhook) | 403 `insufficient_scope` | 403 `insufficient_scope` |
| `ErrPermissionDenied`  | 403 `permission_denied` (projection; SSE) | `CodePermissionDenied`; `DENIED` (socket) | `permission_denied` (WS); passthrough | passthrough | passthrough |
| `ErrQuotaExceeded`     | 429 `quota_exceeded` + `Retry-After` (projection); else as `ErrRateLimited` | `CodeResourceExhausted` + `Retry-After` metadata; `QUOTA_EXCEEDED` + `retry_after_ms` (socket) | as `ErrRateLimited` | as `ErrRateLimited` | as `ErrRateLimited` |
| `ErrRateLimited`       | 429 `rate_limited` + `Retry-After` | `CodeResourceExhausted` + `Retry-After` metadata; `RATE_LIMITED` + `retry_after_ms` (socket) | `rate_limited` (WS, Bus); 429 (Webhook) | 429 + `Retry-After` | 429 `rate_limited` |
| `ErrOverloaded`        | 503 `overloaded` + `Retry-After` | `CodeUnavailable` + `Retry-After` metadata; `OVERLOADED` + `retry_after_ms` (socket) | `overloaded` (WS, Bus); 503 (Webhook) | 503 + `Retry-After` | 503 `overloaded` |

Cross-references: `go/transport/cmdsurface/surface_rest.go`,
`go/transport/cmdsurface/safety.go`,
`go/transport/cmdsurface/bridge.go`.

## Policy and configuration

`Policy` carries the destructive ceiling and the package-default
enablement set:

```go
type Policy struct {
    AllowDestructiveOn []Surface // surfaces on which destructive leaves are allowed
    DefaultEnabled     []Surface // per-leaf default when config omits enabled
}
```

`DefaultPolicy()` returns `{DefaultEnabled: [cli, lib, mcp]}` — no
remote destructive invocations, conservative enablement.

`Config` is the YAML shape `Load` / `LoadFile` decode and `FromConfig`
turns into a `Bridge`. The `surfaces.commands.<pattern>` map accepts
exact paths (`"widget add"`), prefix wildcards (`"widget *"`), and
catch-all (`"*"`).

```yaml
surfaces:
  defaults: [cli, lib, mcp]
  commands:
    "widget add":
      enabled: [cli, rest, ws, sse, rpc, mcp, lib]
    "widget delete":
      enabled: [cli, lib]      # destructive: locked down
    "admin *":
      enabled: [cli]

policy:
  destructive_default: deny_remote   # or "allow" to lift the ceiling
```

`destructive_default: allow` lifts the destructive ceiling for every
surface listed in a leaf's `enabled` set. The default `deny_remote`
keeps `Policy.AllowDestructiveOn` empty; programmatic callers add
specific surfaces:

```go
b := cmdsurface.New(root, cmdsurface.WithPolicy(cmdsurface.Policy{
    AllowDestructiveOn: []cmdsurface.Surface{cmdsurface.SurfaceREST},
    DefaultEnabled:     []cmdsurface.Surface{cmdsurface.SurfaceCLI, cmdsurface.SurfaceLib},
}))
```

`WithRunner` / `WithPolicy` layered on top of `FromConfig` override
the YAML — explicit options always win.

### Command-declared withholding

A command can keep itself off named surfaces with
`AnnotationWithholdFrom` (`kit/withhold-from`, a comma-separated
surface list; `cli.SetWithholdFrom` writes it):

```go
cmd.Annotations[cmdsurface.AnnotationWithholdFrom] = "rest,sse,rpc,mcp"
```

The named surfaces are never in the leaf's `Enabled` set: the default
set, `Expose` and `surfaces.commands.<path>.enabled` all skip them,
while `Hide` still narrows the rest. `Leaf.Withheld(s)` reports one.
Every surface then answers as it does for a hidden leaf — no route,
no tool, `ErrSurfaceNotEnabled` on a call (its message names the
annotation) — except that REST discovery gives the reason
`withheld-by-command` (`ReasonWithheldByCommand`) instead of
`withheld-by-config`. `ParseWithholdFrom` parses a value and
`ValidateWithholdFrom(root)` names every command whose value names an
unknown surface; the kit-shipped services run it before they bind. A
leaf whose value does not parse is withheld from every surface but
`cli` and `lib`.

### Declarative surface blocks

A command entry can also declare the webhook, bus subscription or
schedule that reaches it. `FromConfig` mounts nothing — each surface
needs something only you hold (a router, a `Subscriber`, a
`CronEngine`, secrets) — so three methods on `Config` turn the blocks
into exactly what the mounts take:

```yaml
surfaces:
  commands:
    "widget add":
      enabled: [cli, webhook, bus]
      webhook:
        name: widget-create
        map: { name: "{{ .body.title }}" }
        auth: hmac                     # none | hmac | bearer
        header: X-Hub-Signature-256
        prefix: "sha256="
        secret_env: WIDGET_HOOK_SECRET # bearer: token_env
      bus:
        request_topic: widgets.create.req
        response_topic: widgets.create.resp
    "report daily":
      enabled: [cli, cron]
      cron:
        expr: "0 9 * * *"
        timezone: America/New_York
```

```go
cfg, _ := cmdsurface.LoadFile(path)
b, _ := cmdsurface.FromConfig(root, cfg)

hooks, err := cfg.WebhookMappings(os.LookupEnv)
// ...
err = cmdsurface.MountWebhooks(b, r, hooks)

bindings, err := cfg.BusBindings()
stopBus, err := cmdsurface.MountBus(b, sub, pub, bindings)

schedules, err := cfg.CronSchedules()
stopCron, err := cmdsurface.MountCron(b, cmdsurface.DefaultCronEngine(), schedules)
```

Each method refuses, with the command pattern in the error:

- a block under a wildcard pattern (`"widget *"`, `"*"`): a block
  binds exactly one command;
- a block missing its required key (`webhook.name`,
  `bus.request_topic`, `cron.expr`) while setting another;
- a webhook `auth` other than `none`, `hmac` or `bearer`, a key that
  belongs to another scheme, and a `secret_env` / `token_env`
  variable that `lookupEnv` reports unset or empty — at startup, not
  as a 401 on every request.

The mount then checks the rest: the command exists, the surface is
enabled on it, the destructive ceiling, auth and confirmation rules.

The per-command `sinks:` list reaches the bridge the same way, through
`Config.SinkSpecs` and the `WithSinks` option. Unlike the blocks
above it may sit under any pattern: the pattern is the sink's path
filter.

```yaml
surfaces:
  commands:
    "*":
      sinks:
        - { type: log, level: warn, on: [error] }
    "widget *":
      sinks:
        - { type: bus, topic: widgets.audit }
        - { type: webhook, url: https://audit.example/x, headers: { X-Team: core } }
        - { type: file, path: /var/log/widgets.jsonl, surfaces: [rest, mcp] }
```

```go
sinks, err := cfg.SinkSpecs(cmdsurface.SinkDeps{
    Publisher: pub, // type: bus
    OpenFile: func(p string) (io.Writer, error) { // type: file; you close these
        return os.OpenFile(p, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
    },
})
b, err := cmdsurface.FromConfig(root, cfg, cmdsurface.WithSinks(sinks...))
```

`SinkSpecs` refuses, with the pattern and entry index in the error, a
missing or unknown `type`, a type's required key missing (`url`,
`topic`, `path`), a key that belongs to another type, an `on` token
other than `success` / `error`, an unknown surface, a `paths` key
under any pattern but `"*"`, and a type whose dependency `SinkDeps`
lacks. Files open only after every entry is valid.

The top-level `mcp:` block (`Config.MCP`) is deprecated with
`MountMCP`, which it configures, and nothing reads it. The `mcp`
service reads its own keys: `path` is `services.mcp.path`;
`origin_allowlist` is superseded by the served-command Origin check,
`services.mcp.origin_check.allow`; `spec_versions`, `cache_ttl_ms` and
`cache_scope` have no equivalent, because the SDK negotiates protocol
versions and sets cache hints itself.

## Adopter responsibilities

The package projects a cobra tree onto surfaces. Adopters supply:

- **Runner** — default `InProcessRunner(root)` works; swap in your own
  for sandboxing, subprocess isolation, or sink fan-out.
- **Surface selection** — call `Mount*` for the surfaces you want.
  Nothing mounts by default.
- **Webhook auth validators** — `WebhookAuth` impls. `AuthHMAC` and
  `AuthBearer` are built in; provider-specific (Stripe signature,
  Slack `v0=`, etc.) is yours to implement.
- **StateStore / NonceStore impls** — `InMemoryStateStore` and
  `InMemoryNonceStore` ship; multi-replica deployments wire Redis or
  a database.
- **CronEngine impl** — `DefaultCronEngine()` ships; River, Temporal,
  or hosted schedulers are adopter wiring.
- **Subscriber impl** — there is no default. The Bus surface accepts
  any `Subscriber`; adopters wire Kafka, NATS, Redis Streams, or
  in-process channels.
- **EventPublisher** — Bus responses and `BusSink` publish via
  `api.EventPublisher`. Adopters bring the backend.
- **Secrets** — HMAC secrets, OAuth client_id/secret, signed-URL
  signing keys: load from env at construction time. Nothing in the
  package reads env directly.
- **Authentication wiring** — `WithProjectionAuth(api.AuthFunc)` /
  `WithSSEAuth(api.AuthFunc)`. The bridge does not assume any
  identity provider.

## Common patterns

### Sink fan-out via Runner wrapper

The package does not call sinks automatically. Wrap your Runner:

```go
type sinkRunner struct {
    inner cmdsurface.Runner
    sinks cmdsurface.SinkSet
}

func (s *sinkRunner) Run(ctx context.Context, inv cmdsurface.Invocation) (cmdsurface.Result, error) {
    res, err := s.inner.Run(ctx, inv)
    _ = s.sinks.Emit(ctx, inv, res, err)
    return res, err
}

func (s *sinkRunner) Stream(ctx context.Context, inv cmdsurface.Invocation, out chan<- cmdsurface.Event) error {
    return s.inner.Stream(ctx, inv, out)
}

b := cmdsurface.New(root, cmdsurface.WithRunner(&sinkRunner{
    inner: cmdsurface.InProcessRunner(root),
    sinks: cmdsurface.SinkSet{
        {Sink: &cmdsurface.LogSink{}, OnOK: true, OnError: true},
        {Sink: &cmdsurface.WebhookSink{URL: os.Getenv("AUDIT_URL")},
            OnError: true, Paths: []string{"widget *"}},
    },
}))
```

See [`examples/cmdsurface/sinkrunner.go`](../../../examples/cmdsurface/sinkrunner.go).

### Per-environment surface toggling

Switch surfaces per environment via YAML without recompiling:

```yaml
# dev.yaml
surfaces:
  defaults: [cli, lib, mcp, rest, ws, sse]
  commands:
    "*":
      enabled: [cli, lib, mcp, rest, ws, sse]

policy:
  destructive_default: allow   # dev: anything goes
```

```yaml
# prod.yaml
surfaces:
  defaults: [cli, lib, mcp]
  commands:
    "report *":
      enabled: [cli, lib, mcp, rest]
    "widget delete":
      enabled: [cli, lib]      # destructive: never remote in prod

policy:
  destructive_default: deny_remote
```

```go
cfg, _ := cmdsurface.LoadFile(os.Getenv("KIT_CONFIG"))
b, _ := cmdsurface.FromConfig(root, cfg)
```

### Migrating an existing kit-CLI to REST/MCP

The migration is additive — no cobra handler changes. Make the tree a
kit root (`cli.New`) and register the services: `service.WithAPI` serves
REST under `/v1/commands`, `mcpserve.With` serves MCP, both under
`<tool> service start`, with the root factory, the permission gate and audit
wired for you. Walkthrough:
[migrate-to-served-commands.md](../guides/migrate-to-served-commands.md).

A tree that stays a bare cobra root mounts `MountProjection(b, r)` for
REST and `mcpsdk.Mount(b, r)` for MCP. Destructive leaves stay unreachable on REST and MCP unless
`Policy.AllowDestructiveOn` names the surface.

## Threat model

Four primary risks the bridge defends against:

1. **Destructive remote exposure.** A `widget delete` leaf reachable
   on REST without auth = data loss. Defense:
   `kit/side-effect=destructive` blocks every remote surface unless
   the surface is listed in `Policy.AllowDestructiveOn`; YAML
   `destructive_default: deny_remote` is the conservative default.
2. **Webhook spoofing.** `POST /hooks/widget-create` from an attacker
   triggers writes. Defense: `WebhookAuth.Verify` runs before
   template execution; `AuthHMAC` (constant-time HMAC-SHA256) and
   `AuthBearer` (constant-time bearer) are built in. Mappings
   targeting auth-required leaves with `AuthNone` are refused at
   mount.
3. **Signed URL replay / privilege escalation.** A one-shot exec
   link is shared or replayed. Defense: signed URLs carry single-use
   nonces (`NonceStore.Consume`), expiry (`SignedToken.Exp`), the
   exact `Invocation` baked into the token (path + args + flags, not
   user-supplied), and a revocation list (`NonceStore.Revoke`).
   `Class.AuthRequired` and `Class.RequiresConfirmation` are skipped
   because the signed URL IS the auth; the destructive ceiling
   still applies.
4. **Secrets persisted by the audit trail.** A `--token` passed over
   REST lands verbatim in a log file, a webhook, or a bus topic.
   Defense: `SinkSet.Emit` redacts every record before any sink sees
   it, with no off switch (see [Redaction](#redaction)).

The surface matrix above is the full surface inventory.

## Status

Implemented (this package):

- Foundation: `Bridge`, `Leaf`, `Invocation` / `Result` / `Event`,
  `Runner` / `InProcessRunner`, `SafetyClass` / `Policy`, YAML
  `Config` / `LoadFile` / `FromConfig`, and the block translators
  `WebhookMappings` / `BusBindings` / `CronSchedules` / `SinkSpecs`.
- Surfaces: CLI (cobra), REST, RPC, MCP, WS, SSE, Bus, Cron, Lib,
  Webhook, OAuth callback, Signed URL.
- FaaS adapters: AWS Lambda (5 event types), Cloud Run.
- Sinks: Log, File, Webhook, Bus.
- Trace context: W3C `traceparent` / `tracestate` carried in
  `Invocation.Meta` from REST and RPC headers into sinks and a
  subprocess's environment; OpenTelemetry spans and metrics through
  `WithRunnerMiddleware` and a sink, in
  [`go/transport/observability`](served-observability.md).

Deprecated — frozen, fixes only, no new options:

| Deprecated | Use instead | Remains for, until removal |
|------------|-------------|----------------------------|
| `MountREST`, `RESTOption`, `WithREST*` | `MountProjection` on a bare bridge, `service.WithAPI` on a kit root (both the `/v1/commands` projection); `MountRPC` for a call envelope | existing callers |
| `MountMCP`, `MCPOption`, `WithMCP*` | `mcpserve.With` (`service start mcp`); `mcpsdk.Mount` / `Handler` / `ServeStdio` on a bare bridge | existing callers |
| `CloudRunSurfaces.REST`, `CloudRunSurfaces.MCP` | `CloudRunSurfaces.Projection`; `mcpsdk.Mount` in a `CloudRunConfig.Mounts` entry | existing callers |
| `Config.MCP`, `MCPConfig` (the `mcp:` block) | `services.mcp.*` on the `mcp` service | existing configs; nothing mounts from it |

The deprecation notice ships in the first release after 0.5.0-alpha.15.
Removal comes no earlier than kit 0.6.0, at least one release after
that notice, as a breaking change with the migration in its release
notes, and only once each replacement covers what the mount still
does:

| Precondition | Status |
|--------------|--------|
| REST: a bridge-level projection mount, so a bare cobra tree gets `/v1/commands` without a kit root | done: `MountProjection`; the `api` service mounts through it |
| REST: `RunCloudRun` off `MountREST` | done: `CloudRunSurfaces.Projection` |
| REST + MCP: `examples/cmdsurface` off both mounts | done: `MountProjection` and `mcpsdk.Mount`, e2e-tested |
| MCP: `RunCloudRun` can serve the SDK surface (this package cannot import `mcpsdk`) | done: `CloudRunConfig.Mounts`; `examples/cmdsurface-faas` mounts `mcpsdk` through it |
| MCP: the wire-fixture generator needs no exported mount | done: it mounts through the unexported handlers, and a test refuses the exported names in it |
| MCP: the `mcp` service serves the 2026-07-28 revision over HTTP | done: sessions through 2025-11-25 and 2026-07-28 statelessly on one endpoint, as `MountMCP` serves both revisions on one path |
| MCP: Origin validation on the `mcp` service, replacing `WithMCPOriginAllowlist` | open: arrives with the served-command Origin check (`services.mcp.origin_check.allow`) |

`MountSSE` is not deprecated. The projection's `<route>/stream` twins
stream every served command with the same frames, and they are the
streaming route for a client of the projection. `MountSSE` stays for
what they do not cover: every leaf as a `GET` a browser `EventSource`
can open (a write command's projected stream is a `POST`), and a
separate `sse` surface to enable and gate, so a command can stream
without being callable over REST.

What goes with the deprecated MCP mount: gate refusals mirrored as
HTTP 401 / 428 (the SDK reports `isError` only), zero-dependency MCP
(a tool serving MCP links the SDK; one that does not, does not), and
the `ttlMs` / `cacheScope` knobs.

Runners: `InProcessRunner` (shared tree, serialized, isolated per
invocation), `InProcessRunner` with `WithRootFactory` (tree per
invocation, parallel), `SubprocessRunner` (process per invocation,
process-group cancellation on Unix). See [Execution](#execution).

Deferred (out of scope):

- GraphQL surface (schema mismatch is severe; defer until requested).
- Slack slash command / inbound email (build on Webhook).
- Multi-tenant signed-URL issuance with per-tenant keys.
- Trace context on the socket wire and in MCP `_meta` (the socket
  carries `trace_id` only).

## Testing and end-to-end

Every surface has a `*_test.go` covering the happy path plus
sentinel-error denial cases. The working example
`examples/cmdsurface/` exercises every surface together in one
binary; the `examples/cmdsurface-faas/` companion exercises the
Lambda + Cloud Run adapters. End-to-end tests in both directories
are gated by the `e2e` build tag — run with `go test -tags e2e
./examples/cmdsurface/...`.

Cross-references: `go/transport/cmdsurface/bridge_test.go`,
`go/transport/cmdsurface/safety_test.go`,
`go/transport/cmdsurface/runner_test.go`,
`go/transport/cmdsurface/config_test.go`,
`go/transport/cmdsurface/sink_test.go`,
`examples/cmdsurface/main.go`,
`examples/cmdsurface/setup.go`,
`examples/cmdsurface/sinkrunner.go`.

## Related pages

- [expose-cli-over-rest.md](../guides/expose-cli-over-rest.md): the
  automatic REST projection
- [expose-cli-over-mcp.md](../guides/expose-cli-over-mcp.md): the
  hand-rolled MCP surface (deprecated), both revisions
- [serve-mcp-with-the-sdk.md](../guides/serve-mcp-with-the-sdk.md):
  the SDK-backed MCP surface
- [secure-remote-serving.md](../guides/secure-remote-serving.md): the
  permission gate and the audit trail
- [build-a-transport-service.md](../guides/build-a-transport-service.md):
  a new transport on the `transportsvc` seam
- [serve lifecycle contract](../../contracts/serve-lifecycle.md)
