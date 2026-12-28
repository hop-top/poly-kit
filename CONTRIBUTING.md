# Contributing to kit

Thanks for your interest in contributing!

Org-wide policy — Conventional Commit types, the release model, and
sign-off expectations — lives in
[hop-top/.github `CONTRIBUTING.md`](https://github.com/hop-top/.github/blob/main/CONTRIBUTING.md).
This file covers only what is specific to this repository.

## Getting Started

1. Fork the repository
2. Clone your fork locally
3. Create a feature branch: `git checkout -b feat/my-change`
4. Make your changes
5. Run tests: `make test`
6. Push and open a Pull Request

Commit and PR titles follow the org convention; see
[Commit messages](#commit-messages) below.

## Development Setup

See [.devcontainer/README.md](.devcontainer/README.md) for detailed
instructions on setting up your environment — devcontainer, manual
toolchain versions, and per-language dependency bootstrap.

Quick start:

```sh
make setup
```

### Toolchain versions

Two mise config files pin every tool this repo builds, lints and tests
with, and CI installs the same versions from them. With
[mise](https://mise.jdx.dev) installed, `mise trust && mise install` at
the repo root gives you what CI runs.

- `mise.toml` holds the tools kit's scaffolds share (Go, Node.js, pnpm,
  Python, uv, Rust, golangci-lint, ruff, lychee, ...). Its pins sit in a
  block emitted from `templates/shared/tool-versions.toml`, so bump a
  tool there and in `mise.toml` together, then run `make
  sync-managed-assets builtins-sync`.
- `.config/mise.toml` holds tools only this repo's CI uses (buf,
  markdownlint-cli2). Bump them there; they never go in the scaffold
  manifest, or every generated project would install them.
- CI picks up either file; no workflow edit needed.
- A few files carry their own copy and must move with it: the `go`
  directive in `go.mod`, `channel` in
  `sdk/rs/rust-toolchain.toml`, the locked `ruff` in the
  `uv.lock` files, the devcontainer's Nix attributes, and its
  Dockerfile's `NODE_VERSION`, `PNPM_VERSION`, `PYTHON_VERSION` and uv
  image tag.
  `make check-toolchain-parity` names each one that disagrees; it runs
  in CI (the `toolchain-parity` step of the `repo-lint` job) and in the
  pre-push hook.
- PHP is the exception: mise would build it from source, so CI installs
  the version `sdk/experimental/php/composer.json` requires, and the
  check holds each workflow's `php-version` to that.
- The check also fails when `mise.toml` and the scaffold manifest
  disagree, when the manifest lists a `.config/mise.toml`-only tool, or
  when the two mise files pin one tool differently.
- Every pin is an exact release (`node = "24.22.1"`, not `"24"`), so a
  new release reaches CI only through a bump that passed the age gate;
  the check rejects a partial pin. `.nvmrc` / `.python-version` may
  name the pinned line (`24`, `3.14`) or the exact pin, not another
  patch release. The devcontainer's Nix attributes are held to the line only
  (nixpkgs picks the patch release); its Node, pnpm and Python
  (`NODE_VERSION`, `PNPM_VERSION`, `PYTHON_VERSION`, installed outside
  Nix) and uv image tag are held to the exact pins.

## Git Hooks

This repo ships Git hooks in `.githooks/` to catch common mistakes locally before they hit CI:

- `pre-push` — refuses direct pushes to `main`/`master` (open a PR instead) and runs the affected linters on the commits being pushed (changed files only, see [Linting](#linting)). Bypass with `git push --no-verify` for emergencies.

To install (per-clone, idempotent):

```sh
bash scripts/install-hooks.sh
```

This sets `core.hooksPath=.githooks` for the current clone. CI does not require it.

## Code Style

- Follow existing conventions in the codebase
- Run linters before submitting: `make lint`
- Keep changes focused; one concern per PR

## Linting

`make lint` and every `lint-*` target lint **only what your change
touches**: files changed since the merge-base with `origin/next`, plus
staged, unstaged and untracked ones. A linter with nothing relevant
prints a skip line. CI lints a pull request against its base commit and
a push against the commit it replaced; the pre-push hook lints the
pushed commits. All three use one definition of "changed",
[`scripts/changed-files.sh`](scripts/changed-files.sh).

| Run | Lints |
| --- | --- |
| `make lint` | the changed files, per linter |
| `make lint-all` (or `LINT_ALL=1 make <target>`) | the whole tree |
| `make lint-go LINT_BASE=<rev>` | the change measured against `<rev>` |
| `scripts/changed-files.sh` | prints the changed set (`--base`: the base commit) |

Scope per linter:

- File-level linters (eslint, ruff, markdownlint, lychee, the
  `lint-*-refs` and `lint-sdk-paths` guards, JSON syntax,
  `lint-actions-pinned`) get the changed files.
- `lint-go` runs golangci-lint on the packages holding changed Go files,
  per module; a module whose `go.mod`/`go.sum` changed is linted whole.
  It is capped at `GOLANGCI_LINT_CONCURRENCY` (4) workers and a
  `GOLANGCI_LINT_GOMEMLIMIT` (2GiB) soft heap limit, and a second
  concurrent run waits for the first instead of failing.
- Package-level tools (tsc, clippy, phpstan, the lock and audit checks,
  `check-toolchain-parity`) run when their package or inputs changed.
- A change to a linter's config, lockfile or tool pin (`.golangci.yml`,
  `ruff.toml`, `eslint.config.mjs`, `mise.toml`, ...) or to the scope
  scripts lints everything for that linter. So does a base that cannot
  be resolved: an unknown base never skips.
- `lint-links` checks every doc when a file is deleted or renamed, and
  `lint-readmes` runs when a README changed or a path was added or
  removed.

The trade-off: an issue in a file nobody touched (a new linter rule, a
removed symbol an untouched package still uses) surfaces only on
`make lint-all` or when that file next changes.

So the whole tree is linted in CI once a week:
[`lint-full`](.github/workflows/lint-full.yml) runs every linter with
`LINT_ALL=1` on `next` each Sunday (and on manual dispatch). It is not a
pull request gate. A failure opens one tracking issue, `lint-full:
whole-tree lint failing on the default branch` (later failures comment
on it), and the next green run closes it. Reproduce a failing linter
with `LINT_ALL=1 make <target>`; there is no need to run `make lint-all`
locally.

## Tests

`make test` is the everyday gate. The CI test jobs run these targets in
full, and you can run any of them locally (one heavy suite at a time):

| Target | Covers |
| --- | --- |
| `make test-go-integration` | Every Go module, testcontainer suites included. The `go-test` job. |
| `make test-go-integration PROPERTY_ITERATIONS=100` | Same, with the `engine/store` property tests at 100 iterations instead of 1000: what the `go-test` job runs on pull requests. Pushes and the nightly schedule keep the full count. |
| `make test-go-race` | `go/`, `cmd/`, `internal/` and `examples/` under `-race`. The `go-race` job. |
| `make test-ts`, `test-py`, `test-rs`, `test-php` | The SDK suites (`test-ts-sdk`, `test-ts-engine`, `test-py-sdk`, `test-py-engine`, `test-php-sdk`, `test-php-engine` per package). The Rust engine SDK is `make test-rs-engine`, its own CI job. `make test-ts-bus-broker` runs the `sdk/ts` bus against brokers in Docker: the `ts-bus-broker` job, on changes to the bus, `sdk/ts/package.json`, `contracts/bus-v1` or `ci.yml`. |
| `make test-parity` | Every cross-language parity target. The `parity` job. |

`test-go-race` exists because a concurrency guard is invisible to a
plain `go test`: the parallel-invocation and flag-isolation tests behind
`serve` pass whether or not the code they guard is still correct, and
only the race detector tells them apart. Add a test that spawns a
goroutine and it is covered the moment it lands — the target takes the
whole of those trees, so there is no list to add yourself to. It runs
alongside `test-go-integration` rather than after it; nothing is
excluded, and the Makefile target says why it should stay that way.

### Secrets in tests

Unit and integration tests never need a real credential: network tests
run against loopback mock servers, and fake keys, tokens and
certificates are built at runtime (never written as literals). Real
provider keys are only for opt-in live runs, declared in
[`.env.schema`](.env.schema) and injected with
[varlock](https://varlock.dev):

```sh
pnpm dlx varlock@1.23.0 load            # show what resolves (values redacted)
pnpm dlx varlock@1.23.0 run -- cargo test --all-features -- --ignored
```

Keep values in the shell, a git-ignored `.env.local`, or a secret store
wired into the schema locally. Never commit a `.env` file.

### Affected tests: pull requests and `make test-affected`

Pull requests test **only what the change reaches**, the way lint does.
[`scripts/test-scope.sh`](scripts/test-scope.sh) decides, on the same
changed set as lint ([`scripts/changed-files.sh`](scripts/changed-files.sh)),
and `make test-affected` runs the same scope locally:

- **Go** (`go-test`, `go-race`): the packages holding changed files and
  every package whose build or tests import one of them, transitively
  (`go list -test` dependencies, per module). A `_test.go` file,
  `testdata/`, or a file only a test reads affects its own package
  alone; an embedded file counts as source, except the template trees
  under `internal/template/builtins/`: those are data, so a change runs
  the template package's tests and the tests that name the tree or
  its template (`"cli-go"`), not every importer of the package. A file
  outside a package counts when Go code names its path (a contract
  vector, a fixture, a doc a test opens;
  [`scripts/path-refs.awk`](scripts/path-refs.awk)). A doc path inside
  a sentence is a link, not an input, and a test that names an SDK
  package dir to run its harness does not follow that SDK's files (the
  SDK suites and parity targets cover it).
  A changed `go.mod`/`go.sum` or a deleted package runs the module whole.
- **SDKs** (`ts-test`, `ts-node-floor`, `py-test`, `py-floor`, `rs-*`, `rs-engine-test`, `php-test`): a package runs
  when a file under it changed or a file its sources name by path
  (contracts, shared fixtures). The package is the unit for every
  language, the engine SDKs (`engine/sdk/*-kit-engine`) included. The
  Rust engine crate has its own scope (`rs-engine`), so the `sdk/rs`
  wasm, mobile and feature jobs do not run for it; the PHP engine SDK
  shares `php-test`.
- **bats**: a changed suite, a suite naming a changed file, and the
  suites that build kit when non-test Go changed. Any shell, template,
  hook, workflow or `scripts/` change runs every suite.
- **parity**: the `test-parity-*` targets whose Go half or SDK runner the
  change reaches; any `contracts/` change runs them all, and a target
  the table in `test-scope.sh` does not know always runs.

A suite runs **whole** when TEST_ALL is set, the base is unknown, or a
shared input changed: the scope scripts, the Makefile, the mise pins,
`ci.yml`, the root `go.mod`/`go.sum`, the pnpm lockfile or workspace,
`uv.toml`. A `changes` job asks `scripts/test-affected.sh --gate <suite>`
once per suite; a test job whose suite nothing reached is skipped at the
job level (no runner starts) and shows as skipped, which counts as
passing. The reason is in the `changes` job summary. The lint, test and
parity jobs run in parallel once `changes` is done; none waits on another.

Branch protection requires one check, `ci-ok / gate`: the last job of
`ci.yml`, which needs every other job, fails when one failed or was
cancelled and passes when each succeeded or was skipped. A new `ci.yml`
job goes into its `needs:`; no ruleset edit follows.

| Run | Tests |
| --- | --- |
| `make test-affected` | what the change reaches, every suite |
| `scripts/test-affected.sh go-race ts` | the named suites only |
| `TEST_ALL=1 make test-affected` | every suite in full |
| `make test-affected LINT_BASE=<rev>` | the change measured against `<rev>` |
| `scripts/test-scope.sh [--gate] <suite>` | prints the scope (exit 3: whole suite) |

The scope errs toward running more: a coupling it cannot see (a path
built at run time, a dependency outside the import graph) is what the
full runs are for. Pushes, manual dispatch and the nightly run of
[`ci.yml`](.github/workflows/ci.yml) on `next` run every suite in full.
A failing night opens one tracking issue, `CI nightly: full test suites
failing on the default branch` (later failures comment on it), and the
next green night closes it. Reproduce a suite with `TEST_ALL=1
scripts/test-affected.sh <suite>`, one heavy suite at a time.

### Shell suites (bats)

`make test-bats` runs every `*.bats` suite in the repo: template scripts
(`templates/`, and the embed mirror under `internal/template/builtins/`),
the pre-push hook, workflow `run:` logic and the repo's lint and sync
scripts. Suites are found with `git ls-files`, so a new suite needs no
registration. They run several at a time (`BATS_JOBS=<n>` caps it; the
default is the CPU count) and print whole, in path order; on a 10-core
laptop the set takes under three minutes, bounded by the pre-push hook
suite. bats is pinned in `.config/mise.toml`; `mise install` gets it.

`make test` includes it; `make test-affected` and the `bats-tests` CI
job run the affected suites (above), all of them when a change touches
shell, `templates/`, `scripts/`, `.githooks/` or a workflow. The
narrower targets (`test-templates`, `lint-templates`, `test-workflow`,
`test-hook`, `test-lint-scripts`) still run their subsets. Pre-push does
not run it, for the reason it runs no tests (see `.githooks/pre-push`).

`templates/test-e2e.sh` builds the templates, runs `init.sh` in the
built copies outside the repo and scaffolds the polyglot subsets. The
`templates-e2e` CI job runs it when a change touches `templates/` (and on
pushes and the nightly run); it needs only bash and git.

## Vulnerability scans

`.github/workflows/vulnerability-scan.yml` runs every scan on pushes to
`main` and `next` and weekly; there any advisory fails, so `next` turns red
when a new one lands. A pull request runs osv-scanner alone, and only when a
lockfile (or `go.mod`/`go.sum`), `osv-scanner.toml` or the workflow changed;
otherwise its jobs are skipped. It scans the base and the merged head and
fails only on advisories the change introduces
(`scripts/ci/diff-osv.sh`); findings already on the base are listed in the
job summary, not failed. The same scans, at the
same pinned versions, run locally (network needed; not part of
`make check`):

| Target | Covers |
| --- | --- |
| `make vuln` | All three scans below; runs each before failing. |
| `make vuln-osv` | osv-scanner over every lockfile (the full scan CI runs on `next`); outside `examples/` gates, `examples/` reports only. Ignores: `osv-scanner.toml`. |
| `make vuln-go` | govulncheck source scan of every tracked Go module; fails on called vulnerable code. |
| `make vuln-go-binary` | govulncheck binary scan of a bare `cli.Root` (`rootprobe`). |

## Commit messages

Conventional Commits, per the
[org-wide policy](https://github.com/hop-top/.github/blob/main/CONTRIBUTING.md#conventional-commits) —
including which types are user-facing and the `ci:` rule. Nothing in
this repo overrides it.

Two rules keep the Go kit's release notes about the Go kit:

- **Code and docs go in separate commits.** Code with its tests is one
  commit (`feat`, `fix`, `perf`, ...); the docs it needs are another,
  typed `docs(<scope>)`. `docs` is a hidden type, so documentation
  never reaches the release notes of a package it does not describe.
- **Port commits stay in the port's paths.** release-please files a
  commit under every package whose files it touches, and the Go
  package owns every path that is not a port's own. A `feat`, `fix` or
  `perf` commit scoped to a port (`rs`, `ts`, `py`, `php`) that also
  edits a Go-owned file (a shared doc such as
  `docs/adopters/reference/capability-parity.md`, a root lockfile, a Go
  test node under `sdk/tests/cross-lang/`) is listed in the Go kit's
  notes too. Put those edits in their own `docs(<port>)`,
  `test(<port>)` or `build(<port>)` commit. A lockfile bump that serves
  one port is `build(deps)`, not `fix(deps)`.
  A port's own long-form docs and scripts live under its directory
  (`sdk/<port>/docs/`, `sdk/rs/scripts/`), so they never count as
  Go-owned files.

`make lint-port-commits` ([`scripts/lint-port-commits.sh`](scripts/lint-port-commits.sh))
checks the commits of a change against the paths in
`.github/release-please-config.json` and fails on a port commit that
breaks the second rule; the `repo-lint` job runs it on pull requests.

## Releases

Branch model, prerelease channels, and how a stable version is cut are
documented in [RELEASING.md](RELEASING.md). The org-wide shape of the
release process is in the
[org-wide policy](https://github.com/hop-top/.github/blob/main/CONTRIBUTING.md#release-model).

## Pull Requests

- Fill in the PR template (`.github/PULL_REQUEST_TEMPLATE.md`)
- Reference related issues in the PR description
- Keep PRs small and reviewable
- Ensure CI passes before requesting review
- Update documentation if behavior changes

## Templates Mirror Sync

The `templates/` tree (canonical source) and `internal/template/builtins/`
(Go embed mirror used by `kit init` at runtime) must stay in sync: the
mirror is exactly what `make builtins-sync` produces, a verbatim copy
except that a relative Markdown link leaving a template tree (say
`../../docs/...` in `templates/shared/README.md`) is rebased so it
resolves from the mirror as well. The `mirror-sync` workflow enforces
this on every PR touching either path.

Scaffolder-only files (e.g. `build.sh`, `scaffold.sh`, `test-*.sh`,
`lib.sh`, `tests/`, `dist/`) live in `templates/` and are intentionally
NOT mirrored.

When editing `templates/cli-*/...` or `templates/shared/...`, regenerate
the mirror rather than editing `internal/template/builtins/...` by hand.
Locally:

```sh
make check-mirror-sync     # verify
make builtins-sync         # regenerate the embed mirror from templates/
```

## Protobuf stubs

Generated stubs for `contracts/proto/{cmdsurface,crud,routellm}/v1` are
committed. After editing a `.proto`, run `make proto` and commit the
result; `make proto-check` (the `proto-check` CI job) lints, regenerates
and fails on drift.

Code generation uses remote plugins on the Buf Schema Registry, pinned
by version in each `buf.gen.yaml`. The registry rate-limits anonymous
callers, so two runs in a row can fail with `resource_exhausted: too
many requests`. Authenticate to lift the limit:

- locally: `buf registry login`, or export `BUF_TOKEN` for one shell
- in CI: the `proto-check` job reads a repository secret named
  `BUF_TOKEN`. A maintainer creates a Buf API token and adds it under
  Settings → Secrets and variables → Actions. Without the secret (and on
  pull requests from forks, which never see secrets) the job runs
  anonymously and can hit the limit; re-run it.

Remote plugins stay because the TypeScript stubs need
`protoc-gen-connect-es` 1.x, whose peers (`@connectrpc/connect` 1.x,
`@bufbuild/protobuf` 1.x) conflict with the 2.x runtime `sdk/ts`
ships, so pinning it locally would mean a second, conflicting Node
toolchain just for code generation.

## Issues

- Search existing issues before opening a new one
- Use the issue forms in `.github/ISSUE_TEMPLATE/`
- Provide reproduction steps for bugs

## Code of Conduct

See [CODE_OF_CONDUCT.md](CODE_OF_CONDUCT.md).
