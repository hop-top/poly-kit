#!/usr/bin/env bats
# Tests for scripts/check-template-builds.sh.
#
# Each test runs a copy of the script in a throwaway repo root holding a
# fixture cli-go go.mod.tmpl, with stub `go`, `curl` and `kit` binaries on
# PATH that log their calls. Nothing touches the network or builds kit.
#
# Run: bats .github/tests/check-template-builds.bats
# Or:  make test-lint-scripts

SCRIPT="$BATS_TEST_DIRNAME/../../scripts/check-template-builds.sh"

setup() {
    REPO="$(mktemp -d)"
    BIN="$(mktemp -d)"
    LOG="$BIN/calls.log"
    : > "$LOG"
    mkdir -p "$REPO/scripts" "$REPO/templates/cli-go"
    cp "$SCRIPT" "$REPO/scripts/"
    printf 'module {{.Module}}\n\nrequire (\n\thop.top/kit v0.5.0-beta.21 {{- /* x-release-please-version */}}\n)\n' \
        > "$REPO/templates/cli-go/go.mod.tmpl"

    # curl: answers with $CURL_CODE (default 200) and logs the URL.
    cat > "$BIN/curl" <<'STUB'
#!/usr/bin/env bash
echo "curl $*" >> "$LOG"
printf '%s' "${CURL_CODE:-200}"
STUB
    # go: `build -o X` writes a fake kit; `env` answers; `mod edit` is
    # logged and applied as a replace line; everything else is logged.
    cat > "$BIN/go" <<'STUB'
#!/usr/bin/env bash
echo "go $*" >> "$LOG"
case "$1" in
  build)
    if [ "$2" = -o ]; then
      cat > "$3" <<'KIT'
#!/usr/bin/env bash
mkdir -p demo
printf 'module example.com/demo\n\nrequire hop.top/kit v0.5.0-beta.21\n' > demo/go.mod
[ -z "${TEMPLATE_REPLACE:-}" ] || printf 'replace hop.top/kit => ../x\n' >> demo/go.mod
KIT
      chmod +x "$3"
    fi ;;
  env) echo "$TMPDIR/modcache" ;;
  mod)
    if [ "$2" = edit ]; then
      printf 'replace %s\n' "${4/=/ => }" >> go.mod
    fi ;;
esac
exit 0
STUB
    chmod +x "$BIN/curl" "$BIN/go"
    export LOG
}

teardown() {
    rm -rf "$REPO" "$BIN"
}

run_check() {
    run env PATH="$BIN:$PATH" LOG="$LOG" bash -c "cd '$REPO' && scripts/check-template-builds.sh $*" 2>&1
}

@test "default mode builds against the branch source through a replace" {
    run_check
    [ "$status" -eq 0 ]
    grep -q "^go mod edit -replace hop.top/kit=$REPO\$" "$LOG"
    grep -q '^go build \./\.\.\.$' "$LOG"
    [[ "$output" == *"against the kit source"* ]]
}

@test "--source never asks the proxy" {
    run env PATH="$BIN:$PATH" LOG="$LOG" CURL_CODE=404 bash -c "cd '$REPO' && scripts/check-template-builds.sh --source" 2>&1
    [ "$status" -eq 0 ]
    ! grep -q '^curl' "$LOG"
}

@test "source mode builds although the pin is not on the proxy" {
    run env PATH="$BIN:$PATH" LOG="$LOG" CURL_CODE=404 bash -c "cd '$REPO' && scripts/check-template-builds.sh --source" 2>&1
    [ "$status" -eq 0 ]
    grep -q '^go build \./\.\.\.$' "$LOG"
}

@test "--pin builds against the pin with no replace" {
    run_check --pin
    [ "$status" -eq 0 ]
    grep -q '^curl .*/hop.top/kit/@v/v0.5.0-beta.21.info$' "$LOG"
    ! grep -q '^go mod edit' "$LOG"
    grep -q '^go build \./\.\.\.$' "$LOG"
    [[ "$output" == *"against kit v0.5.0-beta.21"* ]]
}

@test "--pin skips while the pin is not on the proxy" {
    run env PATH="$BIN:$PATH" LOG="$LOG" CURL_CODE=404 bash -c "cd '$REPO' && scripts/check-template-builds.sh --pin" 2>&1
    [ "$status" -eq 0 ]
    [[ "$output" == *"skip: kit v0.5.0-beta.21 is not on"* ]]
    ! grep -q '^go ' "$LOG"
}

@test "--pin fails on an unexpected proxy answer" {
    run env PATH="$BIN:$PATH" LOG="$LOG" CURL_CODE=500 bash -c "cd '$REPO' && scripts/check-template-builds.sh --pin" 2>&1
    [ "$status" -eq 1 ]
    [[ "$output" == *"answered 500"* ]]
}

@test "a template that ships a replace fails in both modes" {
    for m in --source --pin; do
        run env PATH="$BIN:$PATH" LOG="$LOG" TEMPLATE_REPLACE=1 bash -c "cd '$REPO' && scripts/check-template-builds.sh $m" 2>&1
        [ "$status" -eq 1 ]
        [[ "$output" == *"must not ship one"* ]]
    done
}

@test "two pins in the template fail" {
    printf '\thop.top/kit v0.5.0-beta.20\n' >> "$REPO/templates/cli-go/go.mod.tmpl"
    run_check
    [ "$status" -eq 1 ]
    [[ "$output" == *"expected one hop.top/kit pin"* ]]
}

@test "unknown argument is a usage error" {
    run_check --bogus
    [ "$status" -eq 2 ]
    [[ "$output" == *"usage:"* ]]
}
