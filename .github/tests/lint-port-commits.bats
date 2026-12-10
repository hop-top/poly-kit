#!/usr/bin/env bats
# Tests for scripts/lint-port-commits.sh.
#
# Each test builds a throwaway git repo holding a copy of the script, a
# release config and a base commit, adds one commit on a branch, and
# asserts the exit code and the report.
#
# Run: bats .github/tests/lint-port-commits.bats
# Or:  make test-lint-scripts

SCRIPT="$BATS_TEST_DIRNAME/../../scripts/lint-port-commits.sh"

setup() {
    REPO="$(mktemp -d)"
    git -C "$REPO" init -q -b next
    git -C "$REPO" config user.email t@example.com
    git -C "$REPO" config user.name t
    mkdir -p "$REPO/scripts" "$REPO/.github"
    cp "$SCRIPT" "$REPO/scripts/"
    cat > "$REPO/.github/release-please-config.json" <<'JSON'
{"packages": {
  ".": {"component": "kit", "exclude-paths": ["sdk/rs", "engine/sdk/rs-kit-engine", "incubator"]},
  "sdk/rs": {"component": "kit-rs"},
  "sdk/experimental/php": {"component": "kit-php"}
}}
JSON
    echo base > "$REPO/README.md"
    git -C "$REPO" add -A
    git -C "$REPO" commit -qm "chore: base"
    BASE=$(git -C "$REPO" rev-parse HEAD)
}

teardown() {
    rm -rf "$REPO"
}

# commit <message> <path>...: write each path and commit them.
commit() {
    local msg=$1; shift
    local p
    for p in "$@"; do
        mkdir -p "$(dirname "$REPO/$p")"
        echo "$RANDOM" >> "$REPO/$p"
    done
    git -C "$REPO" add -A
    git -C "$REPO" commit -qm "$msg"
}

run_lint() {
    run bash -c "cd '$REPO' && scripts/lint-port-commits.sh '$BASE' HEAD 2>&1"
}

@test "no commits passes" {
    run_lint
    [ "$status" -eq 0 ]
}

@test "port feat inside port paths passes" {
    commit "feat(rs): new thing" sdk/rs/src/lib.rs engine/sdk/rs-kit-engine/Cargo.lock
    run_lint
    [ "$status" -eq 0 ]
}

@test "port feat touching a root-owned doc fails and names the file" {
    commit "feat(rs): new thing" sdk/rs/src/lib.rs docs/adopters/reference/config.md
    run_lint
    [ "$status" -eq 1 ]
    [[ "$output" == *"feat(rs): new thing"* ]]
    [[ "$output" == *"docs/adopters/reference/config.md"* ]]
    [[ "$output" != *"sdk/rs/src/lib.rs"* ]]
}

@test "port feat touching the port's own docs passes" {
    commit "feat(rs): new thing" sdk/rs/src/lib.rs sdk/rs/docs/rs-sdk.md
    run_lint
    [ "$status" -eq 0 ]
}

@test "port fix touching a shared lockfile fails" {
    commit "fix(ts): bump" sdk/rs/x.txt pnpm-lock.yaml
    run_lint
    [ "$status" -eq 1 ]
    [[ "$output" == *"pnpm-lock.yaml"* ]]
}

@test "breaking port commit of a hidden type fails" {
    commit "refactor(rs)!: rename" sdk/rs/src/lib.rs docs/x.md
    run_lint
    [ "$status" -eq 1 ]
}

@test "docs(rs) commit touching root files passes" {
    commit "docs(rs): describe" docs/adopters/reference/config.md
    run_lint
    [ "$status" -eq 0 ]
}

@test "test and build types pass" {
    commit "test(rs): cover" sdk/tests/cross-lang/bus-network/gonode/main.go
    commit "build(ts): bump" pnpm-lock.yaml
    run_lint
    [ "$status" -eq 0 ]
}

@test "go scoped commit touching root files passes" {
    commit "feat(bus): add" go/bus/x.go docs/x.md
    run_lint
    [ "$status" -eq 0 ]
}

@test "scope list with a port is checked" {
    commit "feat(rs,ts): both" sdk/rs/a docs/x.md
    run_lint
    [ "$status" -eq 1 ]
}

@test "scope that merely contains a port name is not a port" {
    commit "feat(rsync): sync" docs/x.md
    run_lint
    [ "$status" -eq 0 ]
}

@test "second package path counts as port-owned" {
    commit "feat(php): thing" sdk/experimental/php/src/A.php
    run_lint
    [ "$status" -eq 0 ]
}

@test "shared-paths entry allows a file" {
    printf '# shared\ndocs/adopters/reference/capability-parity.md  # matrix\n' > "$REPO/.github/port-commit-shared-paths"
    git -C "$REPO" add -A && git -C "$REPO" commit -qm "chore: allow"
    BASE=$(git -C "$REPO" rev-parse HEAD)
    commit "feat(rs): x" sdk/rs/a docs/adopters/reference/capability-parity.md
    run_lint
    [ "$status" -eq 0 ]
}

@test "shared-paths entry does not cover a sibling file" {
    printf 'docs/adopters/reference/capability-parity.md\n' > "$REPO/.github/port-commit-shared-paths"
    git -C "$REPO" add -A && git -C "$REPO" commit -qm "chore: allow"
    BASE=$(git -C "$REPO" rev-parse HEAD)
    commit "feat(rs): x" sdk/rs/a docs/adopters/reference/config.md
    run_lint
    [ "$status" -eq 1 ]
}

@test "every offending commit is reported" {
    commit "feat(rs): one" docs/a.md
    commit "fix(ts): two" docs/b.md
    run_lint
    [ "$status" -eq 1 ]
    [[ "$output" == *"feat(rs): one"* ]]
    [[ "$output" == *"fix(ts): two"* ]]
}

@test "unknown base is a scan error" {
    run bash -c "cd '$REPO' && scripts/lint-port-commits.sh deadbeefdeadbeef HEAD 2>&1"
    [ "$status" -eq 2 ]
}
