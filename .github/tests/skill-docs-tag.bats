#!/usr/bin/env bats
# Tests for the docs-tag.sh script of each port skill (go, ts, py, rs, php).
#
# The script finds the kit release installed in a project, maps it to the
# release tag of this repository and prints "key: value" lines (version,
# tag, tree, docs). Each test builds a throwaway project whose dependency
# state the port's own tool reads: a go.mod against a file:// module proxy,
# a node_modules tree, a dist-info directory on PYTHONPATH, a cargo path
# dependency (a stub cargo answers for registry and git sources) and a
# composer install from a local zip. A test whose tool is absent is skipped
# with a message.
#
# Run: bats .github/tests/skill-docs-tag.bats
# Or:  make test-bats

bats_require_minimum_version 1.5.0

ROOT="$BATS_TEST_DIRNAME/../.."
SCRIPT_go="$ROOT/skills/hop-top-kit-go/scripts/docs-tag.sh"
SCRIPT_ts="$ROOT/sdk/ts/skills/hop-top-kit-ts/scripts/docs-tag.sh"
SCRIPT_py="$ROOT/sdk/py/skills/hop-top-kit-py/scripts/docs-tag.sh"
SCRIPT_rs="$ROOT/sdk/rs/skills/hop-top-kit-rs/scripts/docs-tag.sh"
SCRIPT_php="$ROOT/sdk/experimental/php/skills/hop-top-kit-php/scripts/docs-tag.sh"
REPO=https://github.com/hop-top/poly-kit

setup() {
    TMP="$(mktemp -d)"
    DIR="$TMP/app"
    mkdir -p "$DIR" "$TMP/bin"
}

teardown() {
    chmod -R u+w "$TMP" 2> /dev/null || true
    rm -rf "$TMP"
}

need() { command -v "$1" > /dev/null 2>&1 || skip "$1 is not installed"; }

# docs_tag <port> [dir]: run the port's script; stdout in $output, stderr in $stderr.
docs_tag() { run --separate-stderr sh "$(eval echo "\$SCRIPT_$1")" "${2:-$DIR}"; }

# expect <prefix> <version>: the four output lines of a release.
expect() {
    printf 'version: %s\ntag: %s/v%s\ntree: %s/tree/%s/v%s\ndocs: %s/tree/%s/v%s/docs' \
        "$2" "$1" "$2" "$REPO" "$1" "$2" "$REPO" "$1" "$2"
}

# ---- fixtures -------------------------------------------------------------

# go_project <require line or ->: a module depending on hop.top/kit, with a
# file:// proxy that serves the .mod/.info of versions in $GO_VERSIONS.
go_project() {
    need go
    mkdir -p "$TMP/proxy/hop.top/kit/@v"
    # fv, not v: the tests keep the released version in $v across this call
    for fv in v0.5.0-beta.20 v0.5.0 v0.5.1-0.20260101120000-abcdef123456; do
        printf 'module hop.top/kit\n\ngo 1.21\n' > "$TMP/proxy/hop.top/kit/@v/$fv.mod"
        printf '{"Version":"%s","Time":"2026-01-01T00:00:00Z"}' "$fv" > "$TMP/proxy/hop.top/kit/@v/$fv.info"
    done
    export GOMODCACHE="$TMP/modcache" GOPROXY="file://$TMP/proxy" GOSUMDB=off GOFLAGS=-mod=mod
    printf 'module example.com/app\n\ngo 1.21\n' > "$DIR/go.mod"
    [ "$1" = - ] || printf '\n%s\n' "$1" >> "$DIR/go.mod"
}

# ts_project <version>: kit in node_modules, declared in package.json.
ts_project() {
    need node
    printf '{"name":"app","dependencies":{"@hop-top/kit":"^%s"}}\n' "$1" > "$DIR/package.json"
    mkdir -p "$DIR/node_modules/@hop-top/kit"
    printf '{"name":"@hop-top/kit","version":"%s"}\n' "$1" > "$DIR/node_modules/@hop-top/kit/package.json"
}

# py_project <pep440 version> [direct_url.json]: kit's dist-info on PYTHONPATH.
py_project() {
    need python3
    site="$TMP/site"
    info="$site/hop_top_kit-$1.dist-info"
    mkdir -p "$info"
    printf 'Metadata-Version: 2.1\nName: hop-top-kit\nVersion: %s\n' "$1" > "$info/METADATA"
    [ -z "${2-}" ] || printf '%s' "$2" > "$info/direct_url.json"
    export PYTHONPATH="$site"
    unset PYTHON
}

# rs_project: a crate with no dependencies. rs_lock writes its Cargo.lock
# with the real cargo; rs_path_dep adds kit as a path dependency.
rs_project() {
    mkdir -p "$DIR/src"
    printf '[package]\nname = "app"\nversion = "0.1.0"\nedition = "2021"\n' > "$DIR/Cargo.toml"
    : > "$DIR/src/lib.rs"
}
rs_lock() {
    need cargo
    export CARGO_HOME="$TMP/cargo-home"
    (cd "$DIR" && cargo generate-lockfile --offline > /dev/null 2>&1)
}
rs_path_dep() {
    mkdir -p "$TMP/kit/src"
    printf '[package]\nname = "hop-top-kit"\nversion = "%s"\nedition = "2021"\n' "$1" > "$TMP/kit/Cargo.toml"
    : > "$TMP/kit/src/lib.rs"
    printf '\n[dependencies]\nhop-top-kit = { path = "../kit" }\n' >> "$DIR/Cargo.toml"
    rs_lock
}
# stub_cargo <package id>: a cargo that answers `pkgid` with that id.
stub_cargo() {
    printf '#!/bin/sh\necho "%s"\n' "$1" > "$TMP/bin/cargo"
    chmod +x "$TMP/bin/cargo"
    PATH="$TMP/bin:$PATH"
}

# php_project <version>: composer installs kit from a local zip (a "package"
# repository), so composer itself reports version and source.
php_project() {
    need composer
    need python3
    mkdir -p "$TMP/kitsrc"
    echo '<?php' > "$TMP/kitsrc/a.php"
    (cd "$TMP/kitsrc" && python3 -m zipfile -c "$TMP/kit.zip" a.php)
    printf '{"name":"example/app","version":"1.0.0","minimum-stability":"dev","repositories":[{"type":"package","package":{"name":"hop-top/kit","version":"%s","dist":{"type":"zip","url":"%s"}}},{"packagist.org":false}],"require":{"hop-top/kit":"*"}}\n' \
        "$1" "$TMP/kit.zip" > "$DIR/composer.json"
    (cd "$DIR" && COMPOSER_HOME="$TMP/composer-home" composer install --no-interaction --no-scripts > /dev/null 2>&1)
    export COMPOSER_HOME="$TMP/composer-home"
}

# ---- Go: module hop.top/kit, proxy version v<x> is tag kit/v<x> --------------

@test "go: a release version maps to its kit/v tag, tree and docs URLs" {
    go_project 'require hop.top/kit v0.5.0-beta.20'
    docs_tag go
    [ "$status" -eq 0 ]
    [ "$output" = "$(expect kit 0.5.0-beta.20)" ]
    [ -z "$stderr" ]
}

# go_cached <version> [docs]: the release extracted in the module cache, as
# go leaves it after a download; with "docs", carrying a docs directory.
go_cached() {
    mkdir -p "$GOMODCACHE/hop.top/kit@$1" "$GOMODCACHE/cache/download/hop.top/kit/@v"
    printf 'module hop.top/kit\n\ngo 1.21\n' > "$GOMODCACHE/hop.top/kit@$1/go.mod"
    printf 'h1:fixture=\n' > "$GOMODCACHE/cache/download/hop.top/kit/@v/$1.ziphash"
    [ "${2-}" != docs ] || mkdir "$GOMODCACHE/hop.top/kit@$1/docs"
}

@test "go: a release in the module cache adds its docs directory as local:" {
    go_project 'require hop.top/kit v0.5.0-beta.20'
    go_cached v0.5.0-beta.20 docs
    docs_tag go
    [ "$status" -eq 0 ]
    [ "$output" = "$(expect kit 0.5.0-beta.20)
local: $GOMODCACHE/hop.top/kit@v0.5.0-beta.20/docs" ]
}

@test "go: a cached release without a docs directory prints no local: line" {
    go_project 'require hop.top/kit v0.5.0-beta.20'
    go_cached v0.5.0-beta.20
    docs_tag go
    [ "$status" -eq 0 ]
    [ "$output" = "$(expect kit 0.5.0-beta.20)" ]
}

@test "go: a stable release maps the same way" {
    go_project 'require hop.top/kit v0.5.0'
    docs_tag go
    [ "$status" -eq 0 ]
    [ "$output" = "$(expect kit 0.5.0)" ]
}

@test "go: a module that does not require kit is not installed" {
    go_project -
    docs_tag go
    [ "$status" -eq 1 ]
    [ -z "$output" ]
    [[ "$stderr" == *"hop.top/kit is not a dependency"* ]]
}

@test "go: a replace directive has no matching tag" {
    go_project $'require hop.top/kit v0.5.0-beta.20\nreplace hop.top/kit => ../kit'
    mkdir -p "$TMP/kit"
    printf 'module hop.top/kit\n' > "$TMP/kit/go.mod"
    docs_tag go
    [ "$status" -eq 3 ]
    [ -z "$output" ]
    [[ "$stderr" == *"replace directive"* ]]
    [[ "$stderr" == *"no release tag matches"* ]]
}

@test "go: a pseudo-version has no matching tag" {
    go_project 'require hop.top/kit v0.5.1-0.20260101120000-abcdef123456'
    docs_tag go
    [ "$status" -eq 3 ]
    [ -z "$output" ]
    [[ "$stderr" == *"pseudo-version"* ]]
}

@test "go: kit's own module is not a dependency" {
    need go
    printf 'module hop.top/kit\n\ngo 1.21\n' > "$DIR/go.mod"
    docs_tag go
    [ "$status" -eq 3 ]
    [[ "$stderr" == *"hop.top/kit itself"* ]]
}

@test "go: a missing go is a toolchain failure" {
    go_project 'require hop.top/kit v0.5.0'
    run --separate-stderr env PATH="$TMP/bin" /bin/sh "$SCRIPT_go" "$DIR"
    [ "$status" -eq 2 ]
    [[ "$stderr" == *"go is not on PATH"* ]]
}

# ---- TypeScript: @hop-top/kit, version x is tag kit-ts/v<x> ----------------

@test "ts: a release version maps to its kit-ts/v tag, tree and docs URLs" {
    ts_project 0.5.0-alpha.15
    docs_tag ts
    [ "$status" -eq 0 ]
    [ "$output" = "$(expect kit-ts 0.5.0-alpha.15)" ]
    [ -z "$stderr" ]
}

@test "ts: found from a subdirectory of the project" {
    ts_project 0.5.0-alpha.15
    mkdir -p "$DIR/src/deep"
    docs_tag ts "$DIR/src/deep"
    [ "$status" -eq 0 ]
    [ "$output" = "$(expect kit-ts 0.5.0-alpha.15)" ]
}

@test "ts: a pnpm layout (symlink into .pnpm) is a release" {
    need node
    printf '{"name":"app","dependencies":{"@hop-top/kit":"0.5.0-alpha.15"}}\n' > "$DIR/package.json"
    store="$DIR/node_modules/.pnpm/@hop-top+kit@0.5.0-alpha.15/node_modules/@hop-top/kit"
    mkdir -p "$store" "$DIR/node_modules/@hop-top"
    printf '{"name":"@hop-top/kit","version":"0.5.0-alpha.15"}\n' > "$store/package.json"
    ln -s "../.pnpm/@hop-top+kit@0.5.0-alpha.15/node_modules/@hop-top/kit" "$DIR/node_modules/@hop-top/kit"
    docs_tag ts
    [ "$status" -eq 0 ]
    [ "$output" = "$(expect kit-ts 0.5.0-alpha.15)" ]
}

@test "ts: kit absent from node_modules is not installed" {
    need node
    printf '{"name":"app"}\n' > "$DIR/package.json"
    docs_tag ts
    [ "$status" -eq 1 ]
    [ -z "$output" ]
    [[ "$stderr" == *"@hop-top/kit is not installed"* ]]
}

@test "ts: a linked local package has no matching tag" {
    need node
    printf '{"name":"app","dependencies":{"@hop-top/kit":"link:../kit"}}\n' > "$DIR/package.json"
    mkdir -p "$TMP/kit" "$DIR/node_modules/@hop-top"
    printf '{"name":"@hop-top/kit","version":"0.5.0-alpha.15"}\n' > "$TMP/kit/package.json"
    ln -s "$TMP/kit" "$DIR/node_modules/@hop-top/kit"
    docs_tag ts
    [ "$status" -eq 3 ]
    [ -z "$output" ]
    [[ "$stderr" == *"linked local package"* ]]
}

@test "ts: a git dependency has no matching tag" {
    ts_project 0.5.0-alpha.15
    printf '{"name":"app","dependencies":{"@hop-top/kit":"github:hop-top/kit-ts#main"}}\n' > "$DIR/package.json"
    docs_tag ts
    [ "$status" -eq 3 ]
    [ -z "$output" ]
    [[ "$stderr" == *"non-registry dependency"* ]]
}

@test "ts: a missing node is a toolchain failure" {
    ts_project 0.5.0-alpha.15
    run --separate-stderr env PATH="$TMP/bin" /bin/sh "$SCRIPT_ts" "$DIR"
    [ "$status" -eq 2 ]
    [[ "$stderr" == *"node is not on PATH"* ]]
}

# ---- Python: hop-top-kit, 0.5.0a12 is tag kit-py/v0.5.0-alpha.12 ------------

@test "py: an alpha release maps back to the -alpha. tag form" {
    py_project 0.5.0a12
    docs_tag py
    [ "$status" -eq 0 ]
    [ "$output" = "$(expect kit-py 0.5.0-alpha.12)" ]
    [ -z "$stderr" ]
}

@test "py: beta and rc releases map back to -beta. and -rc." {
    py_project 0.6.0b3
    docs_tag py
    [ "$output" = "$(expect kit-py 0.6.0-beta.3)" ]
    rm -rf "$TMP/site"
    py_project 0.6.0rc1
    docs_tag py
    [ "$output" = "$(expect kit-py 0.6.0-rc.1)" ]
}

@test "py: a stable release is its own tag" {
    py_project 0.5.0
    docs_tag py
    [ "$status" -eq 0 ]
    [ "$output" = "$(expect kit-py 0.5.0)" ]
}

@test "py: the project's .venv interpreter is preferred" {
    need python3
    mkdir -p "$DIR/.venv/bin"
    printf '#!/bin/sh\necho used-venv >&2\nexit 1\n' > "$DIR/.venv/bin/python"
    chmod +x "$DIR/.venv/bin/python"
    unset PYTHON
    docs_tag py
    [ "$status" -eq 1 ]
    [[ "$stderr" == *".venv/bin/python"* ]]
}

@test "py: kit not installed" {
    need python3
    export PYTHONPATH="$TMP/empty"
    unset PYTHON
    docs_tag py
    [ "$status" -eq 1 ]
    [ -z "$output" ]
    [[ "$stderr" == *"hop-top-kit is not installed"* ]]
}

@test "py: an editable install has no matching tag" {
    py_project 0.5.0a12 '{"url":"file:///src/kit","dir_info":{"editable":true}}'
    docs_tag py
    [ "$status" -eq 3 ]
    [ -z "$output" ]
    [[ "$stderr" == *"editable install"* ]]
}

@test "py: a git install has no matching tag" {
    py_project 0.5.0a12 '{"url":"https://github.com/hop-top/kit-py","vcs_info":{"vcs":"git","commit_id":"abc"}}'
    docs_tag py
    [ "$status" -eq 3 ]
    [[ "$stderr" == *"git install"* ]]
}

@test "py: a dev version is not a release" {
    py_project 0.5.0.dev1
    docs_tag py
    [ "$status" -eq 3 ]
    [[ "$stderr" == *"not a release version"* ]]
}

@test "py: an unavailable interpreter is a toolchain failure" {
    run --separate-stderr env PYTHON="$TMP/bin/no-such-python" /bin/sh "$SCRIPT_py" "$DIR"
    [ "$status" -eq 2 ]
    [[ "$stderr" == *"is not available"* ]]
}

# ---- Rust: hop-top-kit, version x is tag kit-rs/v<x> ------------------------

@test "rs: a registry release maps to its kit-rs/v tag, tree and docs URLs" {
    rs_project
    stub_cargo 'registry+https://github.com/rust-lang/crates.io-index#hop-top-kit@0.5.0-alpha.12'
    docs_tag rs
    [ "$status" -eq 0 ]
    [ "$output" = "$(expect kit-rs 0.5.0-alpha.12)" ]
    [ -z "$stderr" ]
}

@test "rs: a sparse registry id is a release too" {
    rs_project
    stub_cargo 'sparse+https://index.crates.io/#hop-top-kit@0.5.0-alpha.12'
    docs_tag rs
    [ "$status" -eq 0 ]
    [ "$output" = "$(expect kit-rs 0.5.0-alpha.12)" ]
}

@test "rs: kit absent from the dependency graph is not installed" {
    rs_project
    rs_lock
    docs_tag rs
    [ "$status" -eq 1 ]
    [ -z "$output" ]
    [[ "$stderr" == *"hop-top-kit is not a dependency"* ]]
}

@test "rs: a path dependency has no matching tag" {
    rs_project
    rs_path_dep 0.5.0-alpha.12
    docs_tag rs
    [ "$status" -eq 3 ]
    [ -z "$output" ]
    [[ "$stderr" == *"path, git or patched dependency"* ]]
}

@test "rs: a git dependency has no matching tag" {
    rs_project
    stub_cargo 'git+https://github.com/hop-top/kit-rs?branch=main#hop-top-kit@0.5.0-alpha.12'
    docs_tag rs
    [ "$status" -eq 3 ]
    [ -z "$output" ]
    [[ "$stderr" == *"path, git or patched dependency"* ]]
}

@test "rs: a missing cargo is a toolchain failure" {
    run --separate-stderr env PATH="$TMP/bin" /bin/sh "$SCRIPT_rs" "$DIR"
    [ "$status" -eq 2 ]
    [[ "$stderr" == *"cargo is not on PATH"* ]]
}

# ---- PHP: hop-top/kit, version x is tag kit-php/v<x> ------------------------

@test "php: a release version maps to its kit-php/v tag, tree and docs URLs" {
    php_project v0.5.0-alpha.8
    docs_tag php
    [ "$status" -eq 0 ]
    [ "$output" = "$(expect kit-php 0.5.0-alpha.8)" ]
    [ -z "$stderr" ]
}

@test "php: kit not installed" {
    need composer
    printf '{"name":"example/app","version":"1.0.0"}\n' > "$DIR/composer.json"
    docs_tag php
    [ "$status" -eq 1 ]
    [ -z "$output" ]
    [[ "$stderr" == *"hop-top/kit is not installed"* ]]
}

@test "php: a dev branch version has no matching tag" {
    php_project dev-main
    docs_tag php
    [ "$status" -eq 3 ]
    [ -z "$output" ]
    [[ "$stderr" == *"branch dependency"* ]]
}

@test "php: a path repository has no matching tag" {
    need composer
    mkdir -p "$TMP/kit"
    printf '{"name":"hop-top/kit","version":"0.5.0-alpha.8"}\n' > "$TMP/kit/composer.json"
    printf '{"name":"example/app","version":"1.0.0","minimum-stability":"alpha","repositories":[{"type":"path","url":"../kit"}],"require":{"hop-top/kit":"*"}}\n' > "$DIR/composer.json"
    (cd "$DIR" && COMPOSER_HOME="$TMP/composer-home" composer install --no-interaction --no-scripts > /dev/null 2>&1)
    export COMPOSER_HOME="$TMP/composer-home"
    docs_tag php
    [ "$status" -eq 3 ]
    [[ "$stderr" == *"path repository"* ]]
}

@test "php: a missing composer is a toolchain failure" {
    run --separate-stderr env PATH="$TMP/bin" /bin/sh "$SCRIPT_php" "$DIR"
    [ "$status" -eq 2 ]
    [[ "$stderr" == *"composer is not on PATH"* ]]
}

# ---- every port -------------------------------------------------------------

@test "every script is POSIX sh: dash parses it and the header names the contract" {
    for p in go ts py rs php; do
        f="$(eval echo "\$SCRIPT_$p")"
        [ -x "$f" ]
        [ "$(head -n 1 "$f")" = "#!/bin/sh" ]
        if command -v dash > /dev/null 2>&1; then dash -n "$f"; else sh -n "$f"; fi
        if command -v shellcheck > /dev/null 2>&1; then shellcheck -s sh "$f"; fi
    done
}

@test "every script rejects a missing directory and prints usage for -h" {
    for p in go ts py rs php; do
        docs_tag "$p" "$TMP/nope"
        [ "$status" -eq 2 ]
        run sh "$(eval echo "\$SCRIPT_$p")" -h
        [ "$status" -eq 0 ]
        [[ "$output" == "usage: docs-tag.sh [dir]" ]]
    done
}

@test "the five scripts differ only in their variables and detection step" {
    for p in ts py rs php; do
        # Everything outside the header comment, the variable block and
        # detect() is the same text as the Go script's.
        strip() { awk '/^# detect:/ { skip = 1 } !skip { print } /^# end detect$/ { skip = 0 }' "$1" | sed -e '/^#/d' -e '/^PKG=/d' -e '/^TAG_PREFIX=/d'; }
        [ "$(strip "$SCRIPT_go")" = "$(strip "$(eval echo "\$SCRIPT_$p")")" ]
    done
}

# ---- the printed tag exists in this repository -------------------------------

# manifest_version <port>: the version the port's manifest declares now.
manifest_version() {
    case $1 in
        go) sed -n 's/^  "\.": "\(.*\)",\{0,1\}$/\1/p' "$ROOT/.github/.release-please-manifest.json" | head -n 1 ;;
        ts) sed -n 's/^  "version": "\(.*\)",$/\1/p' "$ROOT/sdk/ts/package.json" | head -n 1 ;;
        py) sed -n 's/^version = "\(.*\)"$/\1/p' "$ROOT/sdk/py/pyproject.toml" | head -n 1 ;;
        rs) sed -n 's/^version = "\(.*\)"$/\1/p' "$ROOT/sdk/rs/Cargo.toml" | head -n 1 ;;
        php) sed -n 's/^  "version": "\(.*\)",$/\1/p' "$ROOT/sdk/experimental/php/composer.json" | head -n 1 ;;
    esac
}

# released_version <port>: the manifest version once it is tagged; on a release
# branch, where the manifest is bumped before the tag is cut, the newest tag of
# the port instead.
released_version() {
    v="$(manifest_version "$1")"
    case $1 in
        go) prefix=kit ;;
        *) prefix="kit-$1" ;;
    esac
    git -C "$ROOT" rev-parse --git-dir > /dev/null 2>&1 || { printf '%s\n' "$v"; return; }
    if [ -n "$(git -C "$ROOT" tag -l "$prefix/v$v")" ]; then
        printf '%s\n' "$v"
        return
    fi
    latest="$(git -C "$ROOT" -c versionsort.suffix=-alpha -c versionsort.suffix=-beta -c versionsort.suffix=-rc \
        tag -l "$prefix/v*" --sort=-v:refname | head -n 1)"
    if [ -n "$latest" ]; then printf '%s\n' "${latest#"$prefix"/v}"; else printf '%s\n' "$v"; fi
}

# assert_tag_exists <port>: the tag line printed for the released version is a tag here.
assert_tag_exists() {
    git -C "$ROOT" rev-parse --git-dir > /dev/null 2>&1 || skip "not a git checkout: no tags to compare"
    [ -n "$(git -C "$ROOT" tag -l | head -n 1)" ] || skip "this checkout has no tags (fetch with --tags)"
    tag="$(printf '%s\n' "$output" | sed -n 's/^tag: //p')"
    [ -n "$tag" ]
    [ "$(git -C "$ROOT" tag -l "$tag")" = "$tag" ]
}

@test "go: the tag printed for the released version exists in git tag -l" {
    v="$(released_version go)"
    [ -n "$v" ]
    go_project "require hop.top/kit v$v"
    # the file proxy serves the fixture versions only; serve this one too
    printf 'module hop.top/kit\n\ngo 1.21\n' > "$TMP/proxy/hop.top/kit/@v/v$v.mod"
    printf '{"Version":"v%s","Time":"2026-01-01T00:00:00Z"}' "$v" > "$TMP/proxy/hop.top/kit/@v/v$v.info"
    docs_tag go
    [ "$status" -eq 0 ]
    assert_tag_exists go
}

@test "ts: the tag printed for the released version exists in git tag -l" {
    v="$(released_version ts)"
    [ -n "$v" ]
    ts_project "$v"
    docs_tag ts
    [ "$status" -eq 0 ]
    assert_tag_exists ts
}

@test "py: the tag printed for the released version exists in git tag -l" {
    v="$(released_version py)"
    [ -n "$v" ]
    py_project "$(printf '%s' "$v" | sed -e 's/-alpha\./a/' -e 's/-beta\./b/' -e 's/-rc\./rc/')"
    docs_tag py
    [ "$status" -eq 0 ]
    assert_tag_exists py
}

@test "rs: the tag printed for the released version exists in git tag -l" {
    v="$(released_version rs)"
    [ -n "$v" ]
    rs_project
    stub_cargo "registry+https://github.com/rust-lang/crates.io-index#hop-top-kit@$v"
    docs_tag rs
    [ "$status" -eq 0 ]
    assert_tag_exists rs
}

@test "php: the tag printed for the released version exists in git tag -l" {
    v="$(released_version php)"
    [ -n "$v" ]
    php_project "v$v"
    docs_tag php
    [ "$status" -eq 0 ]
    assert_tag_exists php
}
