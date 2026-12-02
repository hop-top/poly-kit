#!/usr/bin/env bats
# Tests for scripts/ci/diff-osv.sh.
#
# Fixtures are trimmed osv-scanner JSON reports in
# .github/tests/fixtures/osv-diff/. base.json holds two findings: lodash
# (npm, GHSA-aaaa-0001) in pnpm-lock.yaml and golang.org/x/net (Go) in
# go.mod. Each head-*.json is that report after one kind of change.
#
# Run: bats .github/tests/diff-osv.bats

SCRIPT="$BATS_TEST_DIRNAME/../../scripts/ci/diff-osv.sh"
FX="$BATS_TEST_DIRNAME/fixtures/osv-diff"

setup() {
    TMP="$(mktemp -d)"
}

teardown() {
    rm -rf "$TMP"
}

@test "same advisories on both sides pass" {
    run "$SCRIPT" "$FX/base.json" "$FX/base.json"
    [ "$status" -eq 0 ]
    [[ "$output" == *"No advisory introduced"* ]]
    [[ "$output" == *"already on base"* ]]
}

@test "new advisory on an existing package fails and is named" {
    run "$SCRIPT" "$FX/base.json" "$FX/head-new-advisory.json"
    [ "$status" -eq 1 ]
    [[ "$output" == *"GHSA-bbbb-0002"* ]]
    [[ "$output" == *"New in this change"* ]]
}

@test "version bump still vulnerable to the same advisory passes" {
    run "$SCRIPT" "$FX/base.json" "$FX/head-bump.json"
    [ "$status" -eq 0 ]
}

@test "same advisory under a different id (alias) passes" {
    run "$SCRIPT" "$FX/base.json" "$FX/head-alias.json"
    [ "$status" -eq 0 ]
}

@test "new vulnerable package in an existing lockfile fails" {
    run "$SCRIPT" "$FX/base.json" "$FX/head-new-package.json"
    [ "$status" -eq 1 ]
    [[ "$output" == *"left-pad"* ]]
}

@test "new lockfile with findings fails, even for an id seen elsewhere" {
    run "$SCRIPT" "$FX/base.json" "$FX/head-new-lockfile.json"
    [ "$status" -eq 1 ]
    [[ "$output" == *"svc/uv.lock"* ]]
}

@test "advisories fixed in head pass" {
    run "$SCRIPT" "$FX/base.json" "$FX/head-fixed.json"
    [ "$status" -eq 0 ]
}

@test "empty base and empty head pass" {
    run "$SCRIPT" "$FX/empty.json" "$FX/empty.json"
    [ "$status" -eq 0 ]
}

@test "findings against an empty base all count as new" {
    run "$SCRIPT" "$FX/empty.json" "$FX/base.json"
    [ "$status" -eq 1 ]
}

@test "checkout prefixes are stripped before comparing paths" {
    run "$SCRIPT" --base-prefix /work/base --head-prefix /work/head \
        "$FX/base-prefixed.json" "$FX/head-prefixed.json"
    [ "$status" -eq 0 ]
}

@test "without prefix stripping, absolute paths differ and fail" {
    run "$SCRIPT" "$FX/base.json" "$FX/head-prefixed.json"
    [ "$status" -eq 1 ]
}

@test "summary names the base label" {
    run "$SCRIPT" --base-label next "$FX/base.json" "$FX/base.json"
    [ "$status" -eq 0 ]
    [[ "$output" == *"already on next"* ]]
}

@test "zero-byte head report fails loudly" {
    : > "$TMP/zero.json"
    run "$SCRIPT" "$FX/base.json" "$TMP/zero.json"
    [ "$status" -eq 2 ]
    [[ "$output" == *"diff-osv:"* ]]
}

@test "zero-byte base report fails loudly" {
    : > "$TMP/zero.json"
    run "$SCRIPT" "$TMP/zero.json" "$FX/base.json"
    [ "$status" -eq 2 ]
}

@test "malformed JSON fails loudly" {
    run "$SCRIPT" "$FX/base.json" "$FX/malformed.txt"
    [ "$status" -eq 2 ]
}

@test "report without a results key fails loudly" {
    run "$SCRIPT" "$FX/base.json" "$FX/no-results.json"
    [ "$status" -eq 2 ]
}

@test "report whose results is not an array fails loudly" {
    run "$SCRIPT" "$FX/base.json" "$FX/results-object.json"
    [ "$status" -eq 2 ]
}

@test "missing report file fails loudly" {
    run "$SCRIPT" "$FX/base.json" "$TMP/absent.json"
    [ "$status" -eq 2 ]
}

@test "wrong argument count is a usage error" {
    run "$SCRIPT" "$FX/base.json"
    [ "$status" -eq 2 ]
    [[ "$output" == *"usage"* ]]
}
