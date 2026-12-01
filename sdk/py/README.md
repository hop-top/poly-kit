# hop-top-kit (Python SDK)

Python implementation of the hop-top kit library: a Typer-based CLI factory, output formatting
with a `Formatter` Protocol and registry, XDG paths, config files, a dual-spec MCP surface, a
serve lifecycle, a URI facade, consent-gated telemetry and versioned state migrations.

## Install

```bash
pip install hop-top-kit
```

Optional extras, so adopters who do not use a surface do not carry it:

| Extra | Pulls in | Install when |
|-------|----------|--------------|
| `mcp` | `mcp>=2.0,<3`, `mcp-types>=2.0,<3` | you serve the Model Context Protocol |
| `telemetry-https` | `httpx>=0.27` | you emit telemetry to a remote NDJSON collector |
| `dev` | pytest, ruff | you develop against the SDK |

## Quick start

```python
import typer
from hop_top_kit.cli import create_app
from hop_top_kit.output.cli import register_output_flags
from hop_top_kit.output.dispatch import dispatch
from hop_top_kit.output.formatter import ColumnSpec

app, _theme = create_app(name="mytool", version="1.0.0", help="does things")
register_output_flags(app)


@app.command("list")
def list_items(ctx: typer.Context) -> None:
    rows = [{"name": "alpha", "count": 1}, {"name": "beta", "count": 2}]
    cols = [
        ColumnSpec(header="name", key="name", priority=9),
        ColumnSpec(header="count", key="count", priority=7),
    ]
    dispatch(ctx, rows, columns=cols)
```

```bash
mytool list                 # table
mytool list --format json
mytool list --cols count    # --cols reorders as well as selects
mytool list -o out.csv      # extension infers the formatter
```

## Modules

| Path | What it is | Start here when |
|------|------------|-----------------|
| [`hop_top_kit/output/`](hop_top_kit/output/README.md) | `Formatter` Protocol, registry, built-ins and the Typer flag suite | a command renders one payload as table, json, yaml, csv or text |
| [`hop_top_kit/mcp/`](hop_top_kit/mcp/README.md) | dual-spec MCP surface over a bridged command tree (extra `mcp`) | MCP clients must call your commands as tools |
| [`hop_top_kit/telemetry/`](hop_top_kit/telemetry/README.md) | consent-gated usage events, redaction, sinks | you record usage under user consent |
| [`hop_top_kit/id/`](hop_top_kit/id/README.md) | TypeID primitive, cross-language | you mint or parse prefixed identifiers |
| [`hop_top_kit/tui/`](hop_top_kit/tui/README.md) | TUI toolkit | you build an interactive terminal surface |
| [`hop_top_kit/upgrade/`](hop_top_kit/upgrade/README.md) | release check, `Migrator` with configfile, fsdir, sqlite and postgres drivers | a tool migrates its stores across versions: [guide](../../docs/adopters/guides/upgrade-and-migrate.md) |

Non-directory modules: `hop_top_kit.cli` (CLI factory), `hop_top_kit.serve` (serve hierarchy and service lifecycle, cross-language, see [the contract](../../docs/contracts/serve-lifecycle.md)), `hop_top_kit.uri` (facade over `hop-top-cite`), `hop_top_kit.safety` (the Factor 10 `--force` TTY check), `hop_top_kit.gate` / `hop_top_kit.policy` / `hop_top_kit.sideeffect` (the root delegation gate: `--confirm`, `--confirm-token`, `--max-ops`, `--policy`, `--dry-run`, destructive-by-name inference; see [Delegation gate](../../docs/adopters/reference/py-sdk.md#delegation-gate)), `hop_top_kit.llm` (LLM types, client, the `anthropic://`, `openai://` (and OpenAI-compatible) and `routellm://` adapters with tool calling; see [LLM messages](../../docs/adopters/reference/py-sdk.md#llm-messages) and [Provider adapters](../../docs/adopters/reference/py-sdk.md#provider-adapters)), `hop_top_kit.llm_toolnames` (provider tool-name rules and the reversible sanitizer; see [Tool names](../../docs/adopters/reference/py-sdk.md#tool-names)), `hop_top_kit.llm_events` (metadata-only llm event payloads; see [Provider adapters](../../docs/adopters/reference/py-sdk.md#provider-adapters)), `hop_top_kit.netpolicy` (the `--offline` guard beneath `urllib`; see [Offline enforcement](../../docs/adopters/reference/py-sdk.md#offline-enforcement)), `hop_top_kit.sqldb` (SQLite connection with WAL, a 5000 ms busy timeout and foreign keys, numbered migrations; safe for several processes on one file), `hop_top_kit.kv` (`Store`/`TTLStore`/`TTLInserter`/`CompareAndSwapper`/`Incrementer` with a SQLite backend whose file, counters included, Go and Rust read too; any positive ttl expires, a non-finite one is `KvError`, and `busy_timeout` (on `SqliteStore` or `Config`) bounds each call while opening a new file outwaits a short one; `kv` and `hop_top_kit.sqlstore` both name their table `kv` but store bytes and JSON text respectively, so they never share a file and each refuses the other's; see [Storage](../../docs/adopters/reference/py-sdk.md#storage)). The package init is lazy (PEP 562): `import hop_top_kit.sqlstore` loads that module alone, not Typer, Rich or the LLM stack; `from hop_top_kit import create_app` imports `hop_top_kit.cli` on first use.

## Contract

- Five built-in formatters (`json`, `yaml`, `table`, `csv`, `text`), the same set every kit SDK ships.
- Column order comes from the `columns=` `ColumnSpec` list; `--cols` reorders as well as selects; `header` must equal `key` or `ColumnSpec` raises `ValueError`.
- Zero rows emits nothing, not even a bare header row.
- Destructive commands are gated by the root: `--confirm` (no terminal means no), a typed `--confirm-token` where annotated, `--policy`, `--max-ops`; an unannotated `delete`/`remove`/`rm`/`destroy`/`purge`/`drop` leaf counts as destructive, and a malformed `kit/side-effect` fails closed.
- MCP exposure is default-closed: `default_policy()` leaves `allow_destructive_on` empty, and empty means block-all.
- Telemetry is default-denied: nothing emits without both a granted consent decision and a non-`off` `KIT_TELEMETRY_MODE`.
- Migrations: `Migrator.run(cancel)` is synchronous; the Postgres driver needs a `connect` callable that supplies two connections at once; `migrate` CLI and `tidb` driver are not ported.

## See also

- [Python SDK reference](https://github.com/hop-top/poly-kit/blob/next/docs/adopters/reference/py-sdk.md): the MCP mount, the URI facade, output formatting rules and worked examples, custom formatters, offline enforcement, the telemetry envelope, LLM messages and tool calls
- [Python CLI API reference](https://github.com/hop-top/poly-kit/blob/next/docs/adopters/reference/py-api-reference.md), [CLI parity guide](https://github.com/hop-top/poly-kit/blob/next/docs/adopters/guides/cli-parity-guide.md)
- [Agent skill](skills/hop-top-kit-py/SKILL.md): when to use this port and what it covers, for coding agents

<!-- release: track hop-top-cite >=0.1.0 -->
