# Adopter documentation

You're building an app on top of kit — a CLI, a service, or both. These
docs explain how to use kit's primitives without needing to understand
how kit itself is implemented.

## Sections

- **[Quickstart](quickstart.md)** — 10-minute tutorial: scaffold a kit
  CLI, add a command, expose it over REST.
- **[Concepts](concepts/)** — the mental models you need: CLI contract,
  bus topics, engine sidecar, storage layers, themes, output hints,
  policy engine. Read these before reaching for a guide.
- **[Guides](guides/)** — task-oriented how-tos. "How do I add shell
  completion?", "How do I wire a secret backend?", "How do I publish
  events to the bus?".
- **[Reference](reference/)** — exact details: annotations, flags, exit
  codes, config shapes, JSON schemas, API signatures.
- **[Integrations](integrations/)** — connecting kit to specific tools
  (Claude Code permissions, repo hosts, toolspec adopter/harness flows).

## Key entry points

**Concepts**

- [`concepts/bus-overview.md`](concepts/bus-overview.md) — in-process pub/sub primer
- [`concepts/engine-overview.md`](concepts/engine-overview.md) — sidecar engine: what it is, when to run it
- [`concepts/notifications-overview.md`](concepts/notifications-overview.md) — outbound notification recipes
- [`concepts/storage-abstractions.md`](concepts/storage-abstractions.md) — pick the right storage layer
- [`concepts/spaced-showcase.md`](concepts/spaced-showcase.md) — sample-app architecture walk

**Guides**

- [`guides/getting-started-cli.md`](guides/getting-started-cli.md) — extended walkthrough
- [`guides/kit-init.md`](guides/kit-init.md) — `kit init` flow + flag reference
- [`guides/create-cli-project.md`](guides/create-cli-project.md) — scaffold a new CLI (a scaffolded project ships its own `AGENTS.md`: how an agent discovers and calls it over REST, the socket, MCP and gRPC)
- [`guides/build-a-transport-service.md`](guides/build-a-transport-service.md) — put your own transport in front of your command tree
- [`guides/add-a-protocol-surface.md`](guides/add-a-protocol-surface.md) — serve an extra wire contract beside REST on the api service
- [`guides/expose-cli-over-grpc.md`](guides/expose-cli-over-grpc.md) — serve your commands to Connect, gRPC and gRPC-Web clients with the built-in `rpc` service
- [`guides/expose-cli-over-mcp.md`](guides/expose-cli-over-mcp.md) — serve your commands as MCP tools with the built-in `mcp` service
- [`guides/expose-cli-over-rest.md`](guides/expose-cli-over-rest.md) — serve your commands as a versioned REST API with OpenAPI
- [`guides/hook-cli-into-bus.md`](guides/hook-cli-into-bus.md) — first publish/subscribe
- [`guides/manage-the-service-lifecycle.md`](guides/manage-the-service-lifecycle.md) — `service start|list|status|stop|restart`, your own `service` leaves, and migrating from `serve`
- [`guides/migrate-to-cli-service.md`](guides/migrate-to-cli-service.md) — move a serving tool's options from `go/console/cli` to `go/console/cli/service`, and the SQLite stores and peers to their opt-in packages
- [`guides/migrate-to-served-commands.md`](guides/migrate-to-served-commands.md) — replace a hand-written `serve` or manual `cmdsurface` mounting with the built-in services
- [`guides/run-the-engine.md`](guides/run-the-engine.md) — start the engine sidecar
- [`guides/secure-remote-serving.md`](guides/secure-remote-serving.md) — auth beyond loopback, one permission gate, one audit trail
- [`guides/serve-cli-over-unix-socket.md`](guides/serve-cli-over-unix-socket.md) — serve your commands over a local Unix socket
- [`guides/serve-mcp-from-any-sdk.md`](guides/serve-mcp-from-any-sdk.md) — serve MCP from the TypeScript, Python, Rust or PHP SDK
- [`guides/serve-mcp-with-the-sdk.md`](guides/serve-mcp-with-the-sdk.md) — serve your command tree over MCP with the official SDK
- [`guides/secret-management-guide.md`](guides/secret-management-guide.md) — secret backend recipes
- [`guides/telemetry.md`](guides/telemetry.md) — anonymous-usage telemetry: what we collect, opt-out, inspect, reset
- [`guides/tui-component-gallery.md`](guides/tui-component-gallery.md) — TUI components catalog

**Reference**

- [`reference/capability-index.md`](reference/capability-index.md) — every kit capability by area, with usage docs and its status in each SDK ([parity matrix](reference/capability-parity.md))
- [`reference/go-primitives.md`](reference/go-primitives.md) — index of every Go primitive kit ships, grouped by what you are trying to do
- [`reference/cli-api-reference.md`](reference/cli-api-reference.md) — Go CLI factory
- [`sdk/ts/docs/ts-api-reference.md`](../../sdk/ts/docs/ts-api-reference.md) — TypeScript CLI factory
- [`sdk/py/docs/py-api-reference.md`](../../sdk/py/docs/py-api-reference.md) — Python CLI factory
- [`reference/bus-api.md`](reference/bus-api.md) — bus types, methods, sinks
- [`reference/served-middleware.md`](reference/served-middleware.md) — served middleware keys, order and refusals
- [`reference/engine-protocol.md`](reference/engine-protocol.md) — HTTP/WS wire format
- [`reference/engine-security.md`](reference/engine-security.md) — identity, trust, encryption
- [`reference/compliance-api.md`](reference/compliance-api.md) — 12-factor checker

**Integrations**

- [`integrations/README.md`](integrations/README.md) — AI harness, Claude Code and repo host integrations
- [`integrations/repohost/README.md`](integrations/repohost/README.md) — provider auth behind the repohost facade

## Reference: which audience am I?

If you're modifying kit itself (touching `go/`, `incubator/`, `sdk/`,
`engine/`, ADRs, or contributor specs), you're a contributor — see
[`../contributors/`](../contributors/) instead.
