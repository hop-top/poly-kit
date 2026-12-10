# Serve MCP from any SDK

Every kit SDK — Go, TypeScript, Python, Rust, PHP — can project its
command tree onto the Model Context Protocol from **one mount that
serves both protocol revisions**: `2024-11-05` (the `initialize`
handshake) and `2026-07-28` (the stateless per-request envelope). The
era is detected per request; you never pick one.

All five ports are byte-identical on the wire. That is not an
aspiration — it is a gate, enforced by shared fixtures on every build.

## Who this is for

You have a kit CLI in TypeScript, Python, Rust, or PHP and you want to
expose its commands as MCP tools. If you are in Go, read
[expose-cli-over-mcp.md](expose-cli-over-mcp.md) instead — it is the
reference implementation and covers the same surface in more depth.

## The 90% path

Three steps in every language:

1. Build a **bridge** over your command tree.
2. Create the **handler** with mount options.
3. Bind the handler to your HTTP stack.

Step 3 is yours. Every port exports a transport-agnostic request
handler, never an HTTP server — kit does not own your HTTP stack, and a
pure function from request to response is testable against the fixtures
with no socket open. For hosts that spawn the tool, every port also
ships a stdio server over the same dispatch (see "stdio transport" under
the port differences).

## Pick your language

| Language | Package | Protocol layer | Mount call |
|---|---|---|---|
| Go | `hop.top/kit` | `modelcontextprotocol/go-sdk` v1.8.0 | `cmdsurface.MountMCP` |
| PHP | `hop-top/kit` | implemented directly — see below | `new RequestHandler(...)` |
| Python | `hop-top-kit[mcp]` | `mcp>=2.0,<3` + `mcp-types>=2.0,<3` | `mount_mcp` |
| Rust | `hop-top-kit` feature `mcp` | implemented directly (vocabulary pinned by test) | `Surface::mount` |
| TypeScript | `@hop-top/kit/mcp` | `@modelcontextprotocol/core` + `@modelcontextprotocol/server` 2.3.1 | `createMcpHandler` |

### TypeScript

**Use the v2 scoped packages.** `@modelcontextprotocol/core` and
`@modelcontextprotocol/server`, both pinned at `2.3.1`. They are already
dependencies of `@hop-top/kit`; you do not add them yourself.

**Do not reach for `@modelcontextprotocol/sdk`.** That is the v1
package. It is legacy-era only — its `LATEST_PROTOCOL_VERSION` is
`2025-11-25` and `2026-07-28` appears nowhere in it. It cannot serve the
modern era. It is the name every search result and tutorial reaches for,
and it is the single most likely mistake on this page: code that imports
it will pass the legacy fixtures and fail every modern one.

```ts
import { createMcpHandler, commanderBridge } from '@hop-top/kit/mcp';

const bridge = commanderBridge(rootCommand, {
  run: async (inv, cmd) => ({ stdout: await execute(cmd, inv.args ?? [], inv.flags), exitCode: 0 }),
});

const handler = createMcpHandler(bridge, {
  serverInfo: { name: 'my-cli', version: '1.4.0' },
});
```

`handler` is `(req: McpHttpRequest) => Promise<McpHttpResponse>`, where
both sides are `{ method, headers, body }` / `{ status, headers, body }`
with the body as raw bytes. Bind it to node:http, hono, express,
fastify, or a Worker:

```ts
// hono
app.post('/mcp', async (c) => {
  const res = await handler({
    method: 'POST',
    headers: Object.fromEntries(c.req.raw.headers),
    body: await c.req.text(),
  });
  return c.body(res.body, res.status, res.headers);
});
```

For a host that spawns the tool, `serveStdio(bridge)` serves the same
surface over newline-delimited stdin/stdout and resolves `done` when the
host closes stdin; see the
[TypeScript reference](../../../sdk/ts/docs/ts-api-reference.md#hosting-over-stdio).

### Python

Install the extra — the MCP dependencies are optional so adopters who do
not serve MCP do not carry them:

```bash
pip install 'hop-top-kit[mcp]'
```

```python
from hop_top_kit.mcp import Bridge, Command, Result, mount_mcp

root = Command(name="app", children=[
    Command(
        name="ping",
        short="Ping the server",
        run=lambda flags: Result(stdout="pong\n"),
        annotations={"kit/side-effect": "read"},
    ),
])

app = mount_mcp(Bridge(root), server_name="my-cli", server_version="1.4.0")
```

`mount_mcp` returns an `McpSurface`. It is an ASGI callable, so mount it
under uvicorn, hypercorn, or a Starlette route directly. ASGI rather
than WSGI is deliberate: the modern era's streaming affordances are not
expressible in WSGI.

For a framework-free binding, `McpSurface.handle(request) -> Response`
is the whole contract — a pure function, no socket.

For a host that spawns the tool, `serve_stdio(bridge)` serves the same
surface over newline-delimited stdin/stdout; `wait()` returns when the
host closes stdin. See the
[Python reference](../../../sdk/py/docs/py-sdk.md#hosting-over-stdio).

### Rust

The surface is behind the `mcp` cargo feature, so consumers who do not
serve MCP compile none of it:

```toml
[dependencies]
hop-top-kit = { version = "0.5.0-alpha.13", features = ["mcp"] } # x-release-please-version
```

```rust
use hop_top_kit::mcp::{Bridge, CallResult, HttpRequest, Leaf, MountOptions, Surface};

let bridge = Bridge::new().leaf(Leaf::new(&["ping"], "Ping the server", |_| {
    Ok(CallResult::ok("pong\n"))
}));
let surface = Surface::mount(bridge, MountOptions::default())?;

let response = surface.call(&HttpRequest::post("/mcp", body));
```

`Surface::call(&self, req: &HttpRequest) -> Response` is the
`tower::Service`-shaped function. Wire it to axum, hyper, or warp.

For a host that spawns the tool,
`surface.serve_stdio(stdin().lock(), stdout(), stderr())` serves the same
mount over newline-delimited stdin/stdout and returns when the host
closes stdin; see the
[Rust reference](../../../sdk/rs/docs/rs-sdk.md#hosting-over-stdio).

### PHP

**PHP implements the protocol layer directly** — it does not depend on
an official SDK, and `mcp/sdk` is deliberately absent from
`composer.json`. The released `mcp/sdk` v0.7.1 carries revisions
`2024-11-05` through `2026-01-26` and does not implement `2026-07-28`;
that revision exists only on the project's unreleased `main`. Its
`Error` type also rejects the `null` JSON-RPC id that the legacy era
must round-trip. Declaring a dependency that cannot serve half the
surface, and hand-rolling the modern era anyway, is strictly worse than
implementing the layer.

This is revisited when a release ships `2026-07-28`.

The surface is a PSR-15 `RequestHandlerInterface`. The PSR-17 factories
are injected rather than discovered, so it works in a stack with no
discovery package installed:

```php
use HopTop\Kit\Mcp\{Bridge, Mount, Policy, RequestHandler, ServerInfo};
use Nyholm\Psr7\Factory\Psr17Factory;

$factory = new Psr17Factory();

$handler = new RequestHandler(
    new Bridge($root, Policy::default()),
    new Mount(serverInfo: new ServerInfo('my-cli', '1.4.0')),
    $factory,   // PSR-17 response factory
    $factory,   // PSR-17 stream factory
);

$app->post('/mcp', $handler);   // Slim, Mezzio, Laminas
```

The full PHP walkthrough — including the php-fpm superglobal bridge and
the two PSR-7 pitfalls that break parity — is in the
[PHP SDK README](../../../sdk/experimental/php/README.md).

For a host that spawns the tool, `StdioServer::serve($bridge)` serves the
same surface over newline-delimited stdin/stdout, answering requests one
at a time, and returns when the host closes stdin; see the
[PHP reference](../../../sdk/experimental/php/docs/php-sdk.md#hosting-stdio).

## Option reference

The option **set** is normative across every port; only the spelling is
idiomatic. Defaults match Go exactly.

| Go option | TS | Python | Rust | PHP | Default |
|---|---|---|---|---|---|
| `WithMCPPath` | `path` | `path` | `path` | `path` | `/mcp` |
| `WithMCPServerInfo` | `serverInfo` | `server_name` / `server_version` | `server_name` / `server_version` | `serverInfo` | `cmdsurface` / `0.0.0` |
| `WithMCPSpecVersions` | `specVersions` | `spec_versions` | `spec_versions` | `specVersions` | both eras |
| `WithMCPCacheHints` | `cacheHints` | `cache_ttl_ms` / `cache_scope` | `cache_ttl_ms` / `cache_scope` | `cacheHints` | `0` / `private` |
| `WithMCPOriginAllowlist` | `originAllowlist` | `origin_allowlist` | `origin_allowlist` | `originAllowlist` | no check |
| `WithMCPConfirmationKey` | `confirmationKey` | `confirmation_key` | `confirmation_key` | `confirmationKey` | header gate |
| `api.Auth` on the router | `verifier` | `verifier` | `verifier` | `verifier` | none: every `kit/auth-required` leaf refused |
| none (`mcpsdk.WithToolNameSeparator`) | `toolNameSeparator` | `tool_name_separator` | `tool_name_separator` | `toolNameSeparator` | `.` |
| `WithSinks` on the bridge | `audit` | `audit=` | `MountOptions.audit` | `Mount(audit:)` | none: refusals are not recorded |

### Name tools for hosts that refuse dots

A tool is named by its leaf path joined with `.` (`widget.add`). Some
MCP hosts and model tool APIs admit only `^[A-Za-z0-9_-]{1,64}$` and
refuse or rewrite that name. The tool-name separator joins with another
string, and the mount resolves calls through the same one:

```ts
createMcpHandler(bridge, { toolNameSeparator: '_' }); // widget_add
```

```python
mount_mcp(bridge, tool_name_separator="_")
```

```php
new Mount(toolNameSeparator: '_'); // widget_add
```

Rust sets `MountOptions { tool_name_separator: "_".into(), ..MountOptions::default() }`;
Go sets it on the SDK-backed mount, `mcpsdk.Mount(b, r, mcpsdk.WithToolNameSeparator("_"))`.
`cmdsurface.MountMCP` is frozen and has no such option: it always joins
with `.`.

The mount refuses a separator any command name contains (other than the
default `.`): under `_`, the leaves `data_sync` and `data sync` would
share a name, so neither is guessed. Rename the command or choose
another separator. `-` is refused the same way for a tree with
hyphenated commands. Names are not otherwise rewritten or
length-checked.

### Admit authenticated callers

A `kit/auth-required` leaf runs only for a caller your **verifier**
established. The verifier is a function you supply: it receives the
request, checks a credential it presents (a bearer token, a signed
header), and returns the caller, or nothing to refuse. The mount calls
it once per `tools/call`.

```ts
createMcpHandler(bridge, {
  verifier: async (req) => {
    const token = String(req.headers?.authorization ?? '').replace(/^Bearer /, '');
    const user = token ? await sessions.lookup(token) : undefined;
    return user ? { caller: user.id, tenant: user.org, scopes: user.scopes } : null;
  },
});
```

```python
def verify(request: Request) -> Identity | None:
    user = sessions.lookup(request.headers.get("authorization").removeprefix("Bearer "))
    return Identity(caller=user.id, tenant=user.org, scopes=tuple(user.scopes)) if user else None

app = mount_mcp(bridge, verifier=verify)
```

Rust takes `MountOptions { verifier: Some(Verifier::new(|req| ...)), ..MountOptions::default() }`
returning `Option<Identity>`; PHP takes
`new Mount(verifier: fn (Request $r): ?Identity => ...)`.

What the gate never accepts, in any port or era:

- **An `Authorization` header on its own.** Presence is not
  verification. Without a verifier, every `kit/auth-required` leaf is
  refused, whatever the request carries.
- **A caller the request names.** A `caller`, `tenant`, or `scopes`
  in `params._meta` or the arguments is a claim; only the verifier's
  answer becomes identity.
- **A verifier that fails.** Returning nothing, returning something
  that is not an identity, or throwing all refuse the call.

A refusal is the same bytes Go answers: HTTP `401` with
`WWW-Authenticate: Bearer`, and an `isError` result reading
`authentication required` (stamped with the modern envelope on the
`2026-07-28` era). Rust hands the challenge back as
`Response::www_authenticate` for your binding to write as a header.

Leaves without `kit/auth-required` run whether or not the verifier
accepts the caller. TypeScript and Python pass the verified caller,
tenant, and scopes to the bridge on the invocation's meta; the Rust and
PHP bridges carry no invocation meta, so there the verifier gates the
call and nothing more.

### Audit

Go's `mcpsdk` audits every refusal its MCP surface makes, before
adopter code runs, on the bridge's sinks. `cmdsurface.MountMCP` does
not audit its auth refusal, its `X-Confirm-Token` refusal or a
declined elicitation (see
[Confirmation verdicts](../reference/cmdsurface.md#confirmation-verdicts)).
The ports have no sink registry, so each
takes one mount-level hook instead: `audit` in TypeScript, `audit=` in
Python, `MountOptions.audit` in Rust, `Mount(audit:)` in PHP. It is
called once per refusal with a record carrying the leaf path, the
surface `mcp`, when the refusal was decided, the spec version serving
the request, Go's sentinel error message verbatim, and an extra bag
with `mcp_spec_version` always. Five events are recorded: auth refused,
confirmation required, confirmation declined, confirmation state
rejected (which adds `mcp_confirm_rejection:
request_state_verification_failed`), and the destructive ceiling. The
hook runs after the refusal is decided and before the response is
returned, and it is best-effort: a throwing hook never changes the wire
response. A call that ran, an unknown tool, malformed arguments, and an
authentic but expired `requestState` record nothing.

### Mount-time errors are refused, not absorbed

Two misconfigurations fail the mount in every port rather than starting
a server that quietly serves nothing:

- **An explicitly empty spec-version set.** Absent means "both eras";
  an empty list means "no eras", which is never what anyone wants.
- **A negative cache ttl, or an unrecognized cache scope.**

Go, TypeScript, Python, and Rust also reject an empty confirmation key.
PHP does not carry that check. The ports with a tool-name separator
(TypeScript, Python, Rust, PHP, Go's `mcpsdk`) reject an empty one, and
one a command name contains.

Error spelling differs by port and is not part of the contract: Go, TS,
and PHP prefix messages `cmdsurface:` and keep Go's `WithMCP*` option
names; Python and Rust prefix `mcp:` and use their own option spellings.
Match on the error *type*, never on the message text.

### Where the ports genuinely differ

Everything on the wire is identical. These are host-side API
differences, and they are real:

| | Go | TS | Python | Rust | PHP |
|---|---|---|---|---|---|
| `tasks/*` extension | `mcpsdk` only, opt-in | no | **opt-in** | declared, not served | no |
| stdio transport | `mcpsdk.ServeStdio` | `serveStdio` | `serve_stdio` | `Surface::serve_stdio` | `StdioServer::serve` |
| tool-name separator | `mcpsdk` only | yes | yes | yes | yes |
| refusal audit hook | bridge sinks | yes | yes | yes | yes |

Two mounts serve `tasks/*` methods, on the `2026-07-28` era and only
when asked to, and advertise the extension under
`capabilities.extensions`:

- **Go's `mcpsdk`**, with `WithTasks`: `tasks/get`, `tasks/update` and
  `tasks/cancel`; see the
  [mcpsdk reference](../reference/mcpsdk.md#tasks-extension-sep-2663-experimental).
- **Python**, with `mount_mcp(bridge, extensions=(TasksExtension(),))`:
  `tasks/get`, plus `tasks/list` and `tasks/cancel` unless turned off.

Rust's `tasks_enabled` adds the extension to `server/discover` and
nothing else: no `tasks/*` method is served either way. Everywhere
else (`cmdsurface.MountMCP`, TypeScript, PHP, and Python or `mcpsdk`
without the opt-in), and for the methods an opted-in mount does not
serve, `tasks/*` answers `-32601` and, with the extension off, no
`extensions` map is advertised. Below `2026-07-28`, `mcpsdk` answers a
method it does not serve the way the SDK does: HTTP 400, not
`-32601`.

One Rust naming trap: `mcp::Surface` is the **mounted handler**, while
the safety enum is re-exported as `mcp::SurfaceKind`. Every other port
uses `Surface` for the safety enum alone.

## Safety: `Policy.Allowed`, not `--force`

Exposure is gated by the **policy gate** — `Policy.Allowed(SafetyClass,
Surface)` in Go, and its per-language equivalents (`policyAllowed`,
`Policy.allowed`, `Policy::allowed`).

This is **not** the Factor 10 `safetyGuard` / `safety.ts` / `safety.py`
`--force` helper. That one is a CLI-time check keyed on TTY-ness, for
delegation safety. The two are unrelated, and confusing them is a real
trap: `--force` has no bearing on what a remote caller may invoke.

The rules, identical in all five ports:

1. `cli` and `lib` surfaces are always allowed (local runtime).
2. Non-destructive commands are allowed on every other surface.
3. Destructive commands are allowed only when the surface is listed in
   `allowDestructiveOn`.

**The default blocks every remote destructive invocation.** The default
policy sets `defaultEnabled = [cli, lib, mcp]` and leaves
`allowDestructiveOn` **empty** — and empty means block-all, not
allow-all. Opt a surface in explicitly:

```python
Policy(allow_destructive_on=(Surface.MCP,))
```

A blocked call comes back as an `isError` result at **HTTP 200**, not a
transport error. The call was understood and declined, not malformed —
and clients need to be able to tell those apart.

Leaves are classified from `kit/*` annotations: `kit/side-effect`
(`destructive`, `destructive-local`, `destructive-shared`),
`kit/auth-required`, and `kit/requires-confirmation`.

## Era detection: two things that look like markers and aren't

You never route by hand; the mount detects the era from the request. The
full normative rules are ported literally into every SDK, and the two
non-markers are where silent divergence hides:

- **A bare `params._meta` is not a modern marker.** `2024-11-05` clients
  legitimately send `_meta.progressToken` and OTel `traceparent`. Only
  the reserved `io.modelcontextprotocol/protocolVersion` key signals
  modern.
- **The `MCP-Protocol-Version` header is not a modern marker.** It
  predates `2026-07-28`, so clients that negotiated *down* to legacy
  send it on every subsequent request. Treating it as a modern signal
  serves their handshake and then bricks the session.

A port that gets either wrong still passes a naive smoke test and fails
against real clients. Both cases are pinned by fixtures.

A malformed modern-looking request is answered with modern spec errors —
never silently demoted to legacy. That is what dual-era clients rely on
to avoid falling back incorrectly.

## The parity contract

Wire behaviour is pinned by
[`sdk/tests/cross-lang/fixtures/mcp-wire.json`](../../../sdk/tests/cross-lang/fixtures/mcp-wire.json),
generated from the Go surface and compared as **raw bytes** — no JSON
decode/re-encode before comparing. Go emits objects with
lexicographically sorted keys and a trailing newline; a runtime whose
serializer differs must reorder to match, not normalize the comparison.

Run the gate:

```bash
make test-parity-mcp
```

Where this page and the fixtures disagree, **the fixtures win** and this
page is wrong.

### The fixture has two sections, and both matter

This is the non-obvious part, and it was learned the hard way.

- **`cases`** (23 of them) each get a **fresh mount**. No case can
  observe state left by another. A case's `mount` tokens configure that
  mount; the one in use, `verifier=bearer:<token>`, installs a verifier
  that accepts exactly `Authorization: Bearer <token>`.
- **`sequences`** are the deliberate exception: ordered steps replayed
  against **one long-lived mount**, which is how adopters actually
  deploy.

Two real defect classes pass every single case and are caught only by
the sequence:

1. **A port that caches its leaf set.** `tools/list` must re-read the
   bridge's leaves every time. Go's `Leaf` wraps a live cobra command
   and re-walks its flags per request.
2. **A port that attaches lazy flags non-idempotently.** Cobra attaches
   `--help` to a command on its *first execution*, so two byte-identical
   `tools/list` requests on one mount legitimately differ across an
   intervening `tools/call` — and must differ *consistently*.

The shipped sequence, `legacy/lazy-help-flag-on-long-lived-mount`,
replays exactly that: list, invoke, list, invoke, list. A cache passes
every case and fails step 3. Non-idempotent attachment passes every case
and step 3, then fails step 5.

Run both sections. A runner that only replays `cases` is not testing the
contract.

## What is not implemented

Deprecated upstream features — Roots, Sampling, Logging, HTTP+SSE —
are unimplemented in every port, matching Go. The `tasks/*` extension
is opt-in where a port has it at all (see
[Where the ports genuinely differ](#where-the-ports-genuinely-differ));
without it the extension methods answer `-32601`, and per spec the
surface advertises no `extensions` map in `server/discover`, which *is*
the conformant way to not support it.

Ports do not implement the `2026-07-28` auth hardening stack (RFC 9207
issuer validation, CIMD, `application_type` registration). No SDK-side
OAuth surface exists in TypeScript, Python, Rust, or PHP today, and
inventing one per language guarantees four incompatible designs. Auth
server integration stays adopter-provided.

What *is* ported, because it is wire-visible and fixture-pinned: the
refusal of a `kit/auth-required` leaf for any caller the mount's
verifier did not establish (see
[Admit authenticated callers](#admit-authenticated-callers)), exactly
as Go refuses any request an `api.Auth` did not verify, and the
`X-Confirm-Token` gate on `kit/requires-confirmation` leaves. The MRTR
confirmation round-trip and its `requestState` HMAC ride along in every
port: a mount given a confirmation key prompts `2026-07-28` clients that
declare form elicitation, and every other client keeps the header gate.

## Related pages

- [expose-cli-over-mcp.md](expose-cli-over-mcp.md) — the Go reference
  surface, in depth: MRTR confirmation, origin validation, cache hints
- [serve-mcp-with-the-sdk.md](serve-mcp-with-the-sdk.md) — Go's
  SDK-backed alternative mount (prompts, resources, subscriptions)
- [cli-parity-guide.md](cli-parity-guide.md) — the wider cross-language
  behaviour contract
- [PHP SDK README](../../../sdk/experimental/php/README.md) — PSR-15
  hosting walkthrough
- [parity contracts](../../../contracts/parity/README.md) — every
  cross-language contract, including this one
- MCP specification:
  <https://modelcontextprotocol.io/specification/2026-07-28>
