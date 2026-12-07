# templates

scaffolding and conformance tools for kit projects.

## Tools

- [scaffold.sh](scaffold.sh): create new project from templates.
- [conform.sh](conform.sh): bring existing repo to kit standards.

## Shared

- [lib.sh](lib.sh): shared utilities (sourced by scaffold + conform; shipped
  beside init.sh in each built template, removed after init).
- [shared/](shared/README.md): common infrastructure (CI, docs, scripts).
- [ci/](ci/README.md): drop-in CI workflows for the `kit conformance` leaves.

## Blueprints

Single-lang sources (one per language):

- [cli-go/](cli-go/): Go CLI template.
- [cli-py/](cli-py/): Python CLI template.
- [cli-ts/](cli-ts/): TypeScript CLI template.
- [cli-rs/](cli-rs/): Rust CLI template.
- [cli-php/](cli-php/): PHP CLI template.

Built dists (produced by [`build.sh`](build.sh)):

- `cli-template-<lang>` (one per language) — full single-lang dist
  consumed by `scaffold.sh app --lang <lang>`. Unchanged.
- `cli-template-base` — lang-agnostic skeleton: `shared/`, scripts,
  `LICENSE`, `.devcontainer/`, common-only `.gitignore` /
  `.gitattributes`, no per-lang content, no `dependabot.yml`.
  Consumed by `scaffold.sh app --langs <csv>` (any 2+ langs).

### Scaffold-time composition (polyglot)

`scaffold.sh app --langs <csv>` (2+ langs) reads `cli-template-base`
as the skeleton, then overlays per-lang dirs from the matching
single-lang sources and composes `.gitignore`, `.gitattributes`,
`dependabot.yml`, `Makefile`, and `README.md` from per-lang
fragments. Section / dir order follows the order of `--langs`
(`LANG_ARRAY` pass order), not a fixed canonical order. Polyglot
means "any 2+ langs you chose", not "all 5".

## Tests

- [test-scaffold-e2e.sh](test-scaffold-e2e.sh): e2e tests for scaffold.sh.
- [test-kit-init-idempotency.sh](test-kit-init-idempotency.sh): idempotency tests for `kit init`.
- [test-e2e.sh](test-e2e.sh): top-level e2e harness (build, init dists,
  scaffold polyglot subsets); CI job `templates-e2e` runs it on template changes.

## What scaffold emits

Every new project (and every existing one refreshed with
`kit init --update`) gets:

- `mise.toml` — SOT for tool versions; pinned from
  [`shared/tool-versions.toml`](shared/README.md).
  Contributor entry point is `mise run install`.
- `.devcontainer/devcontainer.json` + `docker-compose.yml` +
  `otel-config.yaml` — compose-mode, no Dockerfile. `mise` feature
  installs the toolchain. otel-collector + jaeger always on; Jaeger
  UI at <http://localhost:16686>.
- `.env.example` — five kit-managed blocks (`telemetry`, `storage`,
  `queue`, `log`, `config`). Defaults to SQLite + local XDG paths.
- `.github/workflows/*.yml` — CI uses `jdx/mise-action` + the project's
  `mise.toml`; every `uses:` SHA-pinned, kept current by Dependabot.

Opt-in catalog (`scaffold.sh --services <list>` or
`kit init --add-service <name>`): `postgres`, `redis`, `minio`,
`mailpit`, `redpanda`. Service data persists in
`./.data/<service>/` bind mounts.

`kit template command <name> --summary ... --side-effect <tier>` adds one
annotated command file to a project scaffolded from `cli-go` (registered
from an `init` on the scaffold's `root`); see the
[kit README](../cmd/kit/README.md#add-a-command-to-a-go-project).

See [folder-structure.md §4](folder-structure.md#4-what-scaffoldsh--kit-init-emits)
for the full layout, [shared/README.md](shared/README.md) for the emitter API.

## Bring an old project up to date

See [RUNBOOK-UPGRADE.md](RUNBOOK-UPGRADE.md) (`kit init --check` / `--update`).
