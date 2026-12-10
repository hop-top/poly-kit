#!/usr/bin/env bats
# Tests for scripts/test-scope.sh (with path-refs.awk and go-affected.awk):
# which tests a change needs, per suite.
#
# Each test builds a throwaway repo holding copies of the scope scripts
# and a small Go module with a dependency chain (low <- mid <- top, plus
# an unrelated leaf and a package outside the race scope), SDK package
# dirs and contract vectors; origin/next is a plain remote-tracking ref,
# so nothing touches the network. Needs go on PATH.
#
# Run: bats .github/tests/test-scope.bats

SRC="$BATS_TEST_DIRNAME/../../scripts"
# Engine SDK dir, kept apart from the package names: a literal package path
# in this file would run this suite on a change to that real file.
E=engine/sdk

setup() {
    REPO="$(mktemp -d)"
    git -C "$REPO" init -q -b next
    git -C "$REPO" config user.email t@example.com
    git -C "$REPO" config user.name t
    mkdir -p "$REPO/scripts"
    cp "$SRC/changed-files.sh" "$SRC/lint-changed.sh" "$SRC/test-scope.sh" \
        "$SRC/test-affected.sh" "$SRC/path-refs.awk" "$SRC/go-affected.awk" "$REPO/scripts/"

    w go.mod 'module example.com/fx

go 1.22
'
    w go/low/low.go 'package low

import _ "embed"

//go:embed banner.txt
var Banner string

func Low() int { return 1 }
'
    w go/low/banner.txt 'hi'
    w go/low/low_test.go 'package low

import "testing"

func TestLow(t *testing.T) { _ = Low() }
'
    w go/low/testdata/case.json '{}'
    w go/mid/mid.go 'package mid

import "example.com/fx/go/low"

func Mid() int { return low.Low() }
'
    w go/top/top.go 'package top

import "example.com/fx/go/mid"

func Top() int { return mid.Mid() }
'
    w go/leaf/leaf.go 'package leaf

func Leaf() int { return 3 }
'
    # Imports low from its test only: still a reverse dependency.
    w go/tested/tested.go 'package tested
'
    w go/tested/tested_test.go 'package tested

import (
	"testing"

	"example.com/fx/go/low"
)

func TestTested(t *testing.T) { _ = low.Low() }
'
    # Names a contract vector from its test.
    w go/core/id/id.go 'package id
'
    w go/core/id/id_test.go 'package id

import (
	"os"
	"testing"
)

func TestContract(t *testing.T) { _, _ = os.ReadFile("../../../contracts/x-v1/v.json") }
'
    # Outside the race scope (go/, cmd/, internal/, examples/).
    w engine/store/store.go 'package store

import "example.com/fx/go/leaf"

func Store() int { return leaf.Leaf() }
'
    w go/user/user.go 'package user

import "example.com/fx/engine/store"

func User() int { return store.Store() }
'
    w contracts/x-v1/v.json '[]'
    w contracts/y-v1/v.json '[]'
    w sdk/ts/src/a.ts 'export const a = 1;'
    w sdk/ts/src/contract.test.ts 'const p = "../../../contracts/x-v1/v.json";'
    w sdk/py/kit/a.py 'A = 1'
    w sdk/rs/src/lib.rs 'pub fn a() {}'
    w sdk/experimental/php/src/A.php '<?php'
    w $E/ts-kit-engine/src/a.ts 'export const a = 1;'
    w $E/py-kit-engine/kit_engine/a.py 'A = 1'
    w $E/php-kit-engine/src/A.php '<?php'
    w $E/php-kit-engine/composer.json '{}'
    w $E/rs-kit-engine/src/lib.rs 'pub fn a() {}'
    w $E/rs-kit-engine/Cargo.toml '[package]'
    w docs/guide.md '# guide'
    # The template package embeds the builtin trees; init renders a
    # template by name; cmd/kit and cmd/kit/template only import it.
    w internal/template/embed.go 'package template

import "embed"

//go:embed all:builtins/*
var FS embed.FS
'
    w internal/template/embed_test.go 'package template

import "testing"

func TestEmbed(t *testing.T) { _, _ = FS.ReadDir("builtins") }
'
    for t in cli-go cli-ts cli-py cli-php cli-rs; do
        w internal/template/builtins/$t/kit-template.yaml "name: $t"
    done
    w internal/template/builtins/cli-ts/package.json.tmpl '{"kit": "1.0.0"}'
    w internal/template/builtins/cli-py/pyproject.toml.tmpl 'kit = "1.0.0"'
    w internal/template/builtins/cli-php/composer.json.tmpl '{"kit": "1.0.0"}'
    w internal/template/builtins/cli-rs/Cargo.toml.tmpl 'kit = "1.0.0"'
    w internal/template/builtins/cli-go/go.mod.tmpl 'module x'
    w templates/cli-ts/package.json.tmpl '{"kit": "1.0.0"}'
    w templates/cli-py/pyproject.toml.tmpl 'kit = "1.0.0"'
    w templates/cli-php/composer.json.tmpl '{"kit": "1.0.0"}'
    w templates/cli-rs/Cargo.toml.tmpl 'kit = "1.0.0"'
    w templates/cli-go/go.mod.tmpl 'module x'
    w cmd/kit/main.go 'package main

import _ "example.com/fx/internal/template"

func main() {}
'
    w cmd/kit/template/template.go 'package kittemplate

import _ "example.com/fx/internal/template"
'
    w cmd/kit/template/template_test.go 'package kittemplate

import "testing"

func TestList(t *testing.T) {}
'
    w cmd/kit/init/init.go 'package kitinit

import _ "example.com/fx/internal/template"
'
    w cmd/kit/init/init_test.go 'package kitinit

import "testing"

func TestTS(t *testing.T) { bootstrap(t, "cli-ts") }
func TestPY(t *testing.T) { bootstrap(t, "cli-py") }
func TestPHP(t *testing.T) { bootstrap(t, "cli-php") }
func TestGo(t *testing.T) { bootstrap(t, "cli-go") }

func bootstrap(t *testing.T, name string) {}
'
    w cmd/kit/init/rs_test.go 'package kitinit

import (
	"os"
	"testing"
)

func TestRSPin(t *testing.T) {
	_, _ = os.ReadFile("../../../internal/template/builtins/cli-rs/Cargo.toml.tmpl")
}
'
    # Names SDK dirs to run their harness (opt-in), links to docs.
    w go/storage/kv/sqlite/kv.go 'package sqlite
'
    w go/storage/kv/sqlite/kv_test.go 'package sqlite

import (
	"path/filepath"
	"testing"
)

func TestCrossLang(t *testing.T) {
	root := "."
	_ = filepath.Join(root, "sdk", "rs")
	_ = filepath.Join(root, "sdk", "py")
}
'
    w go/storage/kv/sqlite/README.md 'See [keys](../../../../docs/adopters/concepts/storage-abstractions.md).'
    # Prose naming a doc, in a generated header.
    w go/transport/cmdsurface/surface.go 'package cmdsurface
'
    w go/transport/cmdsurface/surface_test.go 'package cmdsurface

import "testing"

var header = []string{
	"See docs/adopters/guides/serve-mcp-from-any-sdk.md for the surface design and",
	"docs/adopters/guides/expose-cli-over-mcp.md, and a port that routes wrongly fails.",
}

func TestSurface(t *testing.T) { _ = header }
'
    # Engine SDK tests that read the release manifest.
    w $E/ts-kit-engine/tests/pin.test.ts 'const m = "../../../.github/.release-please-manifest.json";'
    w $E/py-kit-engine/tests/test_pin.py 'M = "../../../.github/.release-please-manifest.json"'
    w .github/.release-please-manifest.json '{}'
    w sdk/rs/docs/rs-sdk.md '# rs sdk'
    w docs/adopters/reference/config.md '# config'
    w docs/adopters/guides/serve-mcp-from-any-sdk.md '# serve'
    w .github/tests/a.bats '#!/usr/bin/env bats
@test "a" { true; }'
    w .github/tests/b.bats '#!/usr/bin/env bats
@test "b" { cat docs/guide.md; }'
    w .github/tests/c.bats '#!/usr/bin/env bats
@test "c" { go build ./...; }'
    w Makefile 'test-parity: test-parity-typeid test-parity-mcp test-parity-new test-parity-engine test-parity-cross-lang ## parity
'
    w sdk/tests/cross-lang/run.sh '#!/usr/bin/env bash'
    git -C "$REPO" add -A
    git -C "$REPO" commit -qm base
    git -C "$REPO" update-ref refs/remotes/origin/next HEAD
    git -C "$REPO" switch -qc work
    unset LINT_ALL LINT_BASE LINT_HEAD LINT_BASE_REF TEST_ALL
}

teardown() {
    rm -rf "$REPO"
}

# w <path> <content>: write a fixture file.
w() {
    mkdir -p "$REPO/$(dirname "$1")"
    printf '%s\n' "$2" >"$REPO/$1"
}

# touch_ <path>...: append a line to each (a modification).
touch_() {
    local f
    for f in "$@"; do printf '\n' >>"$REPO/$f"; done
}

ts() {
    run bash -c "cd '$REPO' && scripts/test-scope.sh $*"
}

pkgs() {
    printf '%s\n' "$output" | cut -f2 | sed 's|^example.com/fx/||' | sort | tr '\n' ' ' | sed 's/ $//'
}

# change_ <path>...: modify each path, creating it when missing (a release
# PR's file list, as `gh pr view --json files` gives it).
change_() {
    local f
    for f in "$@"; do
        mkdir -p "$REPO/$(dirname "$f")"
        printf 'x\n' >>"$REPO/$f"
    done
}

# scope_ <suite>...: "<suite>=<units>" lines, units sorted and space-joined.
scope_() {
    local s
    for s in "$@"; do
        ts "$s"
        printf '%s=%s\n' "$s" "$(pkgs | sed 's/ *$//')"
    done
}

# --- no change, whole-suite paths -----------------------------------------

@test "no change: every suite empty, exit 0" {
    for s in go go-race rs rs-engine ts py php bats parity; do
        ts "$s"
        [ "$status" -eq 0 ]
        [ -z "$output" ]
    done
}

@test "TEST_ALL=1: whole suite (exit 3)" {
    TEST_ALL=1 ts go
    [ "$status" -eq 3 ]
    [[ "$output" == *"TEST_ALL=1"* ]]
}

@test "a change to the scope script or Makefile runs every suite whole" {
    touch_ scripts/test-scope.sh
    for s in go ts bats parity; do
        ts "$s"
        [ "$status" -eq 3 ]
    done
    git -C "$REPO" checkout -q -- scripts/test-scope.sh
    touch_ Makefile
    ts py
    [ "$status" -eq 3 ]
}

@test "unknown base: whole suite, never a silent skip" {
    LINT_BASE=0123456789abcdef0123456789abcdef01234567 ts go
    [ "$status" -eq 3 ]
}

@test "root go.mod change: whole Go suite" {
    touch_ go.mod
    ts go
    [ "$status" -eq 3 ]
    ts go-race
    [ "$status" -eq 3 ]
}

@test "unknown suite or option: usage error" {
    ts nope
    [ "$status" -eq 2 ]
    ts --nope go
    [ "$status" -eq 2 ]
}

# --- Go: reverse dependencies ----------------------------------------------

@test "go: a leaf change runs the leaf and its importers only" {
    touch_ go/top/top.go
    ts go
    [ "$status" -eq 0 ]
    [ "$(pkgs)" = "go/top" ]
}

@test "go: a low-level change runs every reverse dependency, test imports included" {
    touch_ go/low/low.go
    ts go
    [ "$status" -eq 0 ]
    [ "$(pkgs)" = "go/low go/mid go/tested go/top" ]
}

@test "go: a _test.go change runs that package alone" {
    touch_ go/low/low_test.go
    ts go
    [ "$status" -eq 0 ]
    [ "$(pkgs)" = "go/low" ]
}

@test "go: testdata runs its package alone" {
    touch_ go/low/testdata/case.json
    ts go
    [ "$status" -eq 0 ]
    [ "$(pkgs)" = "go/low" ]
}

@test "go: an embedded file is part of the build: reverse deps run" {
    touch_ go/low/banner.txt
    ts go
    [ "$status" -eq 0 ]
    [ "$(pkgs)" = "go/low go/mid go/tested go/top" ]
}

@test "go: a new package runs; a deleted one runs the whole module" {
    w go/fresh/fresh.go 'package fresh'
    ts go
    [ "$status" -eq 0 ]
    [ "$(pkgs)" = "go/fresh" ]
    rm -rf "$REPO/go/fresh"
    git -C "$REPO" rm -rq go/leaf
    ts go
    [ "$status" -eq 0 ]
    [ "$output" = ".	ALL" ]
}

@test "go: only real packages are units, never a parent of subpackages" {
    # `go test` on a directory with no Go files of its own, or whose only
    # file was deleted, fails with "[setup failed]".
    w go/README.md '# go'
    touch_ go/low/low_test.go
    ts go
    [ "$status" -eq 0 ]
    [ "$(pkgs)" = "go/low" ]
    git -C "$REPO" rm -qf go/low/low_test.go
    ts go
    [ "$(pkgs)" = "go/low" ]
}

@test "go: a contract vector runs the package whose test names it" {
    touch_ contracts/x-v1/v.json
    ts go
    [ "$status" -eq 0 ]
    [ "$(pkgs)" = "go/core/id" ]
    git -C "$REPO" checkout -q -- contracts
    touch_ contracts/y-v1/v.json
    ts go
    [ "$status" -eq 0 ]
    [ -z "$output" ]
}

@test "go: TS-only and docs-only changes run no Go" {
    touch_ sdk/ts/src/a.ts docs/guide.md
    ts go
    [ "$status" -eq 0 ]
    [ -z "$output" ]
    ts --gate go
    [ "$status" -eq 0 ]
    [ -z "$output" ]
}

@test "go-race: keeps to the race scope, through packages outside it" {
    touch_ go/leaf/leaf.go
    ts go
    [ "$(pkgs)" = "engine/store go/leaf go/user" ]
    ts go-race
    [ "$status" -eq 0 ]
    [ "$(pkgs)" = "go/leaf go/user" ]
}

@test "go: committed range only with LINT_HEAD" {
    touch_ go/top/top.go
    git -C "$REPO" commit -qam c1
    touch_ go/low/low.go
    LINT_HEAD=HEAD ts go
    [ "$(pkgs)" = "go/top" ]
}

# --- release pull requests ------------------------------------------------
# The changed-file lists below are the five release-please PRs of one
# release round (a port's version files, its skill mirrors, its template
# pin in templates/ and in the embedded copy). A release must test its
# own port and the template package, never an unrelated Go package.

@test "release kit-ts: the ts suites, template package and init; no unrelated Go" {
    change_ .github/.release-please-manifest.json \
        internal/template/builtins/cli-ts/package.json.tmpl \
        sdk/ts/CHANGELOG.md sdk/ts/package.json \
        sdk/ts/skills/hop-top-kit-ts/.claude-plugin/plugin.json \
        sdk/ts/skills/hop-top-kit-ts/SKILL.md templates/cli-ts/package.json.tmpl
    run scope_ go go-race ts py php rs rs-engine
    [ "$output" = "go=cmd/kit/init internal/template
go-race=cmd/kit/init internal/template
ts=$E/ts-kit-engine sdk/ts
py=$E/py-kit-engine
php=
rs=
rs-engine=" ]
    ts bats
    [ "$status" -eq 3 ]
}

@test "release kit-py: the py suites, template package and init; no unrelated Go" {
    change_ .github/.release-please-manifest.json \
        internal/template/builtins/cli-py/pyproject.toml.tmpl \
        sdk/py/CHANGELOG.md sdk/py/pyproject.toml sdk/py/uv.lock \
        sdk/py/skills/hop-top-kit-py/.claude-plugin/plugin.json \
        sdk/py/skills/hop-top-kit-py/SKILL.md templates/cli-py/pyproject.toml.tmpl
    run scope_ go go-race ts py php rs rs-engine
    [ "$output" = "go=cmd/kit/init internal/template
go-race=cmd/kit/init internal/template
ts=$E/ts-kit-engine
py=$E/py-kit-engine sdk/py
php=
rs=
rs-engine=" ]
    ts bats
    [ "$status" -eq 3 ]
}

@test "release kit-php: the php suite, template package and init; no unrelated Go" {
    change_ .github/.release-please-manifest.json \
        internal/template/builtins/cli-php/composer.json.tmpl \
        sdk/experimental/php/CHANGELOG.md sdk/experimental/php/composer.json \
        sdk/experimental/php/composer.lock \
        sdk/experimental/php/skills/hop-top-kit-php/.claude-plugin/plugin.json \
        sdk/experimental/php/skills/hop-top-kit-php/SKILL.md \
        templates/cli-php/composer.json.tmpl
    run scope_ go go-race ts py php rs rs-engine
    [ "$output" = "go=cmd/kit/init internal/template
go-race=cmd/kit/init internal/template
ts=$E/ts-kit-engine
py=$E/py-kit-engine
php=sdk/experimental/php
rs=
rs-engine=" ]
    ts bats
    [ "$status" -eq 3 ]
}

@test "release kit-rs: the rs suite, template package and init; docs and sdk dirs pull no Go" {
    change_ .github/.release-please-manifest.json \
        docs/adopters/guides/serve-mcp-from-any-sdk.md \
        internal/template/builtins/cli-rs/Cargo.toml.tmpl \
        sdk/rs/CHANGELOG.md sdk/rs/Cargo.lock sdk/rs/Cargo.toml sdk/rs/docs/rs-sdk.md \
        sdk/rs/skills/hop-top-kit-rs/.claude-plugin/plugin.json \
        sdk/rs/skills/hop-top-kit-rs/SKILL.md templates/cli-rs/Cargo.toml.tmpl
    run scope_ go go-race ts py php rs rs-engine
    [ "$output" = "go=cmd/kit/init internal/template
go-race=cmd/kit/init internal/template
ts=$E/ts-kit-engine
py=$E/py-kit-engine
php=
rs=sdk/rs
rs-engine=" ]
    ts bats
    [ "$status" -eq 3 ]
}

@test "release kit (go): the template package, init and the engine sdks it edits" {
    change_ .github/.release-please-manifest.json CHANGELOG.md \
        $E/py-kit-engine/kit_engine/_binary.py $E/ts-kit-engine/package.json \
        internal/template/builtins/cli-go/go.mod.tmpl \
        internal/template/builtins/cli-go/kit-template.yaml \
        skills/hop-top-kit-go/.claude-plugin/plugin.json \
        skills/hop-top-kit-go/SKILL.md templates/cli-go/go.mod.tmpl \
        templates/cli-go/kit-template.yaml
    run scope_ go go-race ts py php rs rs-engine
    [ "$output" = "go=cmd/kit/init internal/template
go-race=cmd/kit/init internal/template
ts=$E/ts-kit-engine
py=$E/py-kit-engine
php=
rs=
rs-engine=" ]
    ts bats
    [ "$status" -eq 3 ]
}

@test "go: a doc under docs/adopters alone puts no Go package in scope" {
    change_ docs/adopters/reference/config.md \
        docs/adopters/guides/serve-mcp-from-any-sdk.md
    for s in go go-race; do
        ts "$s"
        [ "$status" -eq 0 ]
        [ -z "$output" ]
    done
    ts --gate go
    [ -z "$output" ]
}

@test "go: a doc a test opens still runs that test" {
    w go/docread/docread.go 'package docread
'
    w go/docread/docread_test.go 'package docread

import (
	"os"
	"testing"
)

func TestDoc(t *testing.T) { _, _ = os.ReadFile("../../docs/adopters/reference/config.md") }
'
    git -C "$REPO" add -A
    git -C "$REPO" commit -qm docread
    git -C "$REPO" update-ref refs/remotes/origin/next HEAD
    change_ docs/adopters/reference/config.md
    ts go
    [ "$status" -eq 0 ]
    [ "$(pkgs)" = "go/docread" ]
}

@test "go: a template file runs its package's tests and the tests that name it, not importers" {
    change_ internal/template/builtins/cli-ts/package.json.tmpl
    ts go
    [ "$status" -eq 0 ]
    [ "$(pkgs)" = "cmd/kit/init internal/template" ]
    git -C "$REPO" checkout -q -- internal
    # A tree no test names: the template package alone.
    change_ internal/template/builtins/cli-rs/kit-template.yaml
    ts go
    [ "$(pkgs)" = "internal/template" ]
}

@test "go: a real source change to the template package still runs its importers" {
    change_ internal/template/embed.go
    ts go
    [ "$(pkgs)" = "cmd/kit cmd/kit/init cmd/kit/template internal/template" ]
}

# --- SDK packages ----------------------------------------------------------

@test "ts: a change under the package; py untouched" {
    touch_ sdk/ts/src/a.ts
    ts ts
    [ "$status" -eq 0 ]
    [ "$output" = "sdk/ts" ]
    ts py
    [ -z "$output" ]
    ts --gate ts
    [ "$output" = "sdk/ts/src/a.ts" ]
}

@test "ts: a contract vector its sources name; not an unrelated one" {
    touch_ contracts/x-v1/v.json
    ts ts
    [ "$output" = "sdk/ts" ]
    git -C "$REPO" checkout -q -- contracts
    touch_ contracts/y-v1/v.json
    ts ts
    [ -z "$output" ]
}

@test "ts: the pnpm lockfile runs the whole suite" {
    w pnpm-lock.yaml 'lockfileVersion: 9'
    ts ts
    [ "$status" -eq 3 ]
}

# --- engine SDKs -------------------------------------------------------------

@test "engine php: runs the php suite and the engine parity target, nothing else" {
    touch_ $E/php-kit-engine/src/A.php
    ts php
    [ "$status" -eq 0 ]
    [ "$output" = "$E/php-kit-engine" ]
    ts --gate php
    [ "$output" = "$E/php-kit-engine/src/A.php" ]
    for s in rs rs-engine ts py go bats; do
        ts "$s"
        [ "$status" -eq 0 ]
        [ -z "$output" ]
    done
    ts parity
    [ "$status" -eq 0 ]
    [ "$output" = "test-parity-new
test-parity-engine" ]
}

@test "engine php: the composer manifest counts; the experimental php sdk stays apart" {
    touch_ $E/php-kit-engine/composer.json
    ts php
    [ "$output" = "$E/php-kit-engine" ]
    git -C "$REPO" checkout -q -- engine
    touch_ sdk/experimental/php/src/A.php
    ts php
    [ "$output" = "sdk/experimental/php" ]
    ts rs-engine
    [ -z "$output" ]
}

@test "engine rs: runs rs-engine and the engine parity target; the rs sdk jobs stay out" {
    touch_ $E/rs-kit-engine/src/lib.rs
    ts rs-engine
    [ "$status" -eq 0 ]
    [ "$output" = "$E/rs-kit-engine" ]
    ts --gate rs-engine
    [ "$output" = "$E/rs-kit-engine/src/lib.rs" ]
    for s in rs php ts py go bats; do
        ts "$s"
        [ "$status" -eq 0 ]
        [ -z "$output" ]
    done
    ts parity
    [ "$output" = "test-parity-new
test-parity-engine" ]
}

@test "engine rs: a Cargo.toml change counts; the rs sdk does not reach rs-engine" {
    touch_ $E/rs-kit-engine/Cargo.toml
    ts rs-engine
    [ "$output" = "$E/rs-kit-engine" ]
    git -C "$REPO" checkout -q -- engine
    touch_ sdk/rs/src/lib.rs
    ts rs-engine
    [ -z "$output" ]
    ts rs
    [ "$output" = "sdk/rs" ]
}

@test "engine ts and py: still map to their own suites only" {
    touch_ $E/ts-kit-engine/src/a.ts $E/py-kit-engine/kit_engine/a.py
    ts ts
    [ "$output" = "$E/ts-kit-engine" ]
    ts py
    [ "$output" = "$E/py-kit-engine" ]
    for s in rs rs-engine php; do
        ts "$s"
        [ -z "$output" ]
    done
}

# --- bats --------------------------------------------------------------------

@test "bats: a changed suite; a suite naming a changed file; Go builders on Go" {
    touch_ .github/tests/a.bats
    ts bats
    [ "$output" = ".github/tests/a.bats" ]
    git -C "$REPO" checkout -q -- .github
    touch_ docs/guide.md
    ts bats
    [ "$output" = ".github/tests/b.bats" ]
    git -C "$REPO" checkout -q -- docs
    touch_ go/leaf/leaf.go
    ts bats
    [ "$output" = ".github/tests/c.bats" ]
    git -C "$REPO" checkout -q -- go
    touch_ go/low/low_test.go
    ts bats
    [ -z "$output" ]
}

@test "bats: a shell script change runs every suite" {
    w scripts/x.sh 'echo x'
    ts bats
    [ "$status" -eq 3 ]
}

# --- parity ------------------------------------------------------------------

@test "parity: an SDK change runs the targets with that SDK; unknown targets always" {
    touch_ sdk/py/kit/a.py
    ts parity
    [ "$status" -eq 0 ]
    [ "$output" = "test-parity-typeid
test-parity-mcp
test-parity-new
test-parity-cross-lang" ]
}

@test "parity: a cross-language harness change runs its target, unknown targets always" {
    touch_ sdk/tests/cross-lang/run.sh
    ts parity
    [ "$status" -eq 0 ]
    [ "$output" = "test-parity-new
test-parity-cross-lang" ]
    ts --gate parity
    [ "$output" = "sdk/tests/cross-lang/run.sh" ]
}

@test "parity: a Go change runs the targets whose Go half it reaches" {
    touch_ go/core/id/id.go
    ts parity
    [ "$output" = "test-parity-typeid
test-parity-new" ]
}

@test "parity: any contracts change runs every target" {
    touch_ contracts/y-v1/v.json
    ts parity
    [ "$status" -eq 3 ]
}

# --- test-affected.sh --gate -------------------------------------------------

@test "test-affected --gate: run=false with a skip summary, run=true otherwise" {
    touch_ docs/guide.md
    out="$REPO/out" sum="$REPO/sum"
    run bash -c "cd '$REPO' && GITHUB_OUTPUT='$out' GITHUB_STEP_SUMMARY='$sum' scripts/test-affected.sh --gate go"
    [ "$status" -eq 0 ]
    [ "$(cat "$out")" = "run=false" ]
    grep -q 'go: skipped' "$sum"
    touch_ go/leaf/leaf.go
    run bash -c "cd '$REPO' && GITHUB_OUTPUT='$out.2' scripts/test-affected.sh --gate go"
    [ "$(cat "$out.2")" = "run=true" ]
}
