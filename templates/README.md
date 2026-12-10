# templates

scaffolding and conformance tools for kit projects.

## Tools

- [scaffold.sh](scaffold.sh): create new project from templates.
- [conform.sh](conform.sh): bring existing repo to kit standards.
- [apply-org-rulesets.sh](apply-org-rulesets.sh): apply the hop-top org
  branch rulesets to a repo (see [Branch rulesets](#branch-rulesets)).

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

## Branch rulesets

Branch-protection policy is owned by
[hop-top/.github](https://github.com/hop-top/.github)
(`scripts/apply-rulesets.sh`, `templates/rulesets/*.json`); kit keeps
none. A new GitHub repo under an org (`scaffold.sh --forge github
--org ORG`, or `kit init --account-type=org`) gets the org rulesets
right after the initial push, via `apply-org-rulesets.sh`, which
fetches that script at a pinned commit.

- Applied: `production-branch-guardrail` and `conventional-commits`
  (default branch, `main`, `release/*`; admin role bypasses).
- Required status checks are left off for now. The org guardrail
  requires `preflight / preflight` and `ci-ok / gate`, which the
  scaffold does not emit yet; a required check that never reports
  blocks every merge. Once the templates produce those jobs, drop the
  stripping in `apply-org-rulesets.sh` so the full set applies. To
  require specific checks today: `KIT_ORG_RULESETS_CHECKS=a,b`.
- Private repos are skipped with a warning and the exact command to
  run once the repo is public. A failed apply warns and never fails
  the scaffold. `--no-push` and `--forge none` skip the step.
- Pin: `ORG_RULESETS_REF` at the top of `apply-org-rulesets.sh`
  (a hop-top/.github commit SHA, release tag in the trailing comment).
  Bump: resolve the new tag with
  `gh api repos/hop-top/.github/commits/<tag> --jq .sha`, paste it,
  run `make sync-managed-assets` (`kit init` embeds a copy; a Go test
  fails on drift). Overrides: `KIT_RULESETS_REF`, `KIT_RULESETS_REPO`,
  `KIT_BRANCH_PROTECTION_CMD`.
- Existing repos: run `apply-org-rulesets.sh --dry-run ORG/REPO` to
  preview, without `--dry-run` to apply.

## Tests

- [test-scaffold-e2e.sh](test-scaffold-e2e.sh): e2e tests for scaffold.sh.
- [test-apply-org-rulesets.sh](test-apply-org-rulesets.sh): unit tests for
  `apply-org-rulesets.sh` (shimmed `gh`, no network).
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

See [folder-structure.md §4](folder-structure.md#4-what-scaffoldsh--kit-init-emits)
for the full layout, [shared/README.md](shared/README.md) for the emitter API.

## Bring an old project up to date

See [RUNBOOK-UPGRADE.md](RUNBOOK-UPGRADE.md) (`kit init --check` / `--update`).
