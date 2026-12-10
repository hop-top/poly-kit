#!/usr/bin/env bats

load test_helper

SCRIPT_DIR=""

setup() {
  SCRIPT_DIR="${BATS_TEST_DIRNAME}/.."
  TEST_DIR="$(mktemp -d)"
}

teardown() {
  rm -rf "$TEST_DIR"
}

# ----------------------------------------------------------
# Helpers
# ----------------------------------------------------------

create_go_project() {
  local dir="$1"
  mkdir -p "$dir/cmd/testapp"

  cat > "$dir/go.mod" <<'EOF'
module hop.top/testapp

go 1.26
EOF

  cat > "$dir/cmd/testapp/main.go" <<'EOF'
package main

import "fmt"

func main() { fmt.Println("hello") }
EOF

  cat > "$dir/Makefile" <<'EOF'
test:
	go test ./...
EOF

  (
    cd "$dir"
    git init -q
    git config user.email "test@test.com"
    git config user.name "Test"
    git add -A
    git commit -q -m "init"
  )
}

# mtime <file>: modification time in epoch seconds, GNU or BSD stat.
# GNU stat first: BSD rejects -c with no output, but GNU reads `-f` as
# "filesystem status" and prints volume stats (free blocks and all) before
# failing, which a BSD-first chain would capture as the "mtime".
mtime() {
  stat -c '%Y' "$1" 2>/dev/null || stat -f '%m' "$1"
}

init_git_repo() {
  local dir="$1"
  (
    cd "$dir"
    git init -q
    git config user.email "test@test.com"
    git config user.name "Test"
    git add -A
    git commit -q -m "init"
  )
}

# ----------------------------------------------------------
# Test 1: Fresh Go project
# ----------------------------------------------------------

@test "conform: fresh go project creates expected files" {
  local d="$TEST_DIR/t1"
  create_go_project "$d"

  run "$SCRIPT_DIR/conform.sh" --path "$d" --no-tlc
  [ "$status" -eq 2 ]

  assert_file_exists "$d/.golangci.yml"
  assert_file_exists "$d/.trivyignore"
  assert_file_exists "$d/CONTRIBUTING.md"
  assert_file_exists "$d/SECURITY.md"
  assert_file_exists "$d/CHANGELOG.md"
  assert_file_exists "$d/.github/workflows/ci.yml"
  assert_file_exists "$d/.goreleaser.yaml"
  assert_file_exists "$d/scripts/promote-release.sh"
  assert_file_exists "$d/internal/version/version.go"
  assert_file_exists "$d/docs/RELEASING.md"
}

@test "conform: .tmpl sources render tokens like scaffold" {
  local d="$TEST_DIR/t1tok"
  create_go_project "$d"

  run "$SCRIPT_DIR/conform.sh" --path "$d" --no-tlc
  [ "$status" -eq 2 ]

  assert_file_contains "$d/.github/workflows/ci.yml" 'go build -o "testapp"'
  assert_file_not_contains "$d/.github/workflows/ci.yml" "{{.Name}}"

  assert_file_contains "$d/.goreleaser.yaml" 'binary: "testapp"'
  assert_file_contains "$d/.goreleaser.yaml" \
    "hop.top/testapp/internal/version.ver={{ .Version }}"
  assert_file_not_contains "$d/.goreleaser.yaml" '{{.Module}}'
  assert_file_not_contains "$d/.goreleaser.yaml" '{{`'

  assert_file_contains "$d/CONTRIBUTING.md" "testapp"
  assert_file_not_contains "$d/CONTRIBUTING.md" "{{.Name}}"
  assert_file_contains "$d/SECURITY.md" "test@test.com"
  assert_file_not_contains "$d/SECURITY.md" "{{.Email}}"
}

@test "conform: rejects app name with sed/shell metacharacters" {
  local d="$TEST_DIR/t1badname"
  create_go_project "$d"
  printf 'module hop.top/a|b&c\n\ngo 1.26\n' >"$d/go.mod"

  run "$SCRIPT_DIR/conform.sh" --path "$d" --no-tlc
  [ "$status" -eq 1 ]
  [[ "$output" == *"invalid app name"* ]] || false
  assert_file_not_exists "$d/.github/workflows/ci.yml"
  assert_file_not_exists "$d/.goreleaser.yaml"
}

@test "conform: rejects module prefix with sed/shell metacharacters" {
  local d="$TEST_DIR/t1badprefix"
  create_go_project "$d"
  printf 'module ex|am&ple.com/testapp\n\ngo 1.26\n' >"$d/go.mod"

  run "$SCRIPT_DIR/conform.sh" --path "$d" --no-tlc
  [ "$status" -eq 1 ]
  [[ "$output" == *"invalid module prefix"* ]] || false
  assert_file_not_exists "$d/.goreleaser.yaml"
}

@test "conform: token values render literally (& | \\ escaped)" {
  local d="$TEST_DIR/t1esc"
  create_go_project "$d"
  git -C "$d" config user.email 'a&b|c\d@x.io'

  run "$SCRIPT_DIR/conform.sh" --path "$d" --no-tlc
  [ "$status" -eq 2 ]
  assert_file_contains "$d/SECURITY.md" '**a&b|c\d@x.io**'
}

@test "conform: fresh go project merges Makefile targets" {
  local d="$TEST_DIR/t1mk"
  create_go_project "$d"

  run "$SCRIPT_DIR/conform.sh" --path "$d" --no-tlc
  [ "$status" -eq 2 ]

  assert_file_contains "$d/Makefile" "kit conform targets"
  assert_file_contains "$d/Makefile" "build:"
  assert_file_contains "$d/Makefile" "release:"
}

@test "conform: fresh go project generates report with tasks" {
  local d="$TEST_DIR/t1rpt"
  create_go_project "$d"

  run "$SCRIPT_DIR/conform.sh" --path "$d" --no-tlc
  [ "$status" -eq 2 ]

  assert_file_exists "$d/conform-report.md"
  assert_file_contains "$d/conform-report.md" "tasks:"
}

@test "conform: AGENTS.md flagged as review, not created" {
  local d="$TEST_DIR/t1agents"
  create_go_project "$d"

  run "$SCRIPT_DIR/conform.sh" --path "$d" --no-tlc
  assert_file_not_exists "$d/AGENTS.md"
}

# ----------------------------------------------------------
# Test 2: Go + Python project
# ----------------------------------------------------------

@test "conform: go+python project creates both CI workflows" {
  local d="$TEST_DIR/t2"
  mkdir -p "$d/cmd/testapp"

  cat > "$d/go.mod" <<'EOF'
module hop.top/testapp

go 1.26
EOF

  cat > "$d/cmd/testapp/main.go" <<'EOF'
package main

import "fmt"

func main() { fmt.Println("hello") }
EOF

  echo "flask>=3.0" > "$d/requirements.txt"

  cat > "$d/Makefile" <<'EOF'
test:
	go test ./...
EOF

  init_git_repo "$d"

  run "$SCRIPT_DIR/conform.sh" --path "$d" --no-tlc

  assert_file_exists "$d/.github/workflows/ci.yml"
  assert_file_exists "$d/.github/workflows/ci-py.yml"
  assert_file_exists "$d/.github/dependabot.yml"
  assert_file_contains "$d/.github/dependabot.yml" "gomod"
  assert_file_contains "$d/.github/dependabot.yml" "pip"
}

# ----------------------------------------------------------
# Test 3: Idempotency
# ----------------------------------------------------------

@test "conform: second run does not modify existing files" {
  local d="$TEST_DIR/t3"
  create_go_project "$d"

  "$SCRIPT_DIR/conform.sh" --path "$d" --no-tlc 2>&1 || true

  local idem_files=".golangci.yml .trivyignore CONTRIBUTING.md
SECURITY.md CHANGELOG.md .github/workflows/ci.yml
.goreleaser.yaml scripts/promote-release.sh
internal/version/version.go docs/RELEASING.md
Makefile .gitignore"

  local mtime_snap="$TEST_DIR/mtimes"
  for f in $idem_files; do
    local target="$d/$f"
    if [ -f "$target" ]; then
      local mt
      mt="$(mtime "$target")"
      echo "$f $mt" >> "$mtime_snap"
    fi
  done

  sleep 1

  run "$SCRIPT_DIR/conform.sh" --path "$d" --no-tlc
  [ "$status" -eq 2 ]

  local modified=0
  while IFS=' ' read -r f mt_before; do
    local target="$d/$f"
    if [ -f "$target" ]; then
      local mt_after
      mt_after="$(mtime "$target")"
      if [ "$mt_after" != "$mt_before" ]; then
        modified=$((modified + 1))
      fi
    fi
  done < "$mtime_snap"

  [ "$modified" -eq 0 ]
}

@test "conform: idempotent report has Skipped section" {
  local d="$TEST_DIR/t3skip"
  create_go_project "$d"

  "$SCRIPT_DIR/conform.sh" --path "$d" --no-tlc 2>&1 || true
  "$SCRIPT_DIR/conform.sh" --path "$d" --no-tlc 2>&1 || true

  assert_file_contains "$d/conform-report.md" "Skipped"
}

# ----------------------------------------------------------
# Test 4: Dry run
# ----------------------------------------------------------

@test "conform: dry run creates no project files" {
  local d="$TEST_DIR/t4"
  mkdir -p "$d"
  cat > "$d/go.mod" <<'EOF'
module hop.top/testapp

go 1.26
EOF
  init_git_repo "$d"

  run "$SCRIPT_DIR/conform.sh" \
    --path "$d" --dry-run --no-tlc

  assert_file_not_exists "$d/.golangci.yml"
  assert_file_not_exists "$d/CONTRIBUTING.md"
  assert_file_not_exists "$d/.github/workflows/ci.yml"
  assert_file_not_exists "$d/.goreleaser.yaml"
  assert_file_not_exists "$d/internal/version/version.go"
}

@test "conform: dry run still creates report" {
  local d="$TEST_DIR/t4rpt"
  mkdir -p "$d"
  cat > "$d/go.mod" <<'EOF'
module hop.top/testapp

go 1.26
EOF
  init_git_repo "$d"

  run "$SCRIPT_DIR/conform.sh" \
    --path "$d" --dry-run --no-tlc

  assert_file_exists "$d/conform-report.md"
  assert_file_contains "$d/conform-report.md" "dry run"
}

# ----------------------------------------------------------
# Test 5: go.mod replace detection
# ----------------------------------------------------------

@test "conform: detects go.mod replace directives" {
  local d="$TEST_DIR/t5"
  mkdir -p "$d"
  cat > "$d/go.mod" <<'EOF'
module hop.top/testapp

go 1.26

require hop.top/kit v0.1.0

replace hop.top/kit => ../kit
EOF
  init_git_repo "$d"

  run "$SCRIPT_DIR/conform.sh" \
    --path "$d" --no-tlc

  assert_file_contains \
    "$d/conform-report.md" "go.mod replace"
  assert_file_contains \
    "$d/go.mod" "replace hop.top/kit => ../kit"
}

# ----------------------------------------------------------
# Test 6: kit init --update wrapper
# ----------------------------------------------------------
#
# These tests exercise the new managed-block refresh
# delegation. They use a stub KIT_BIN so they don't depend
# on the real kit binary being on PATH.
#
# To make the detection ladder deterministic (the dev's
# real `kit` and `go` live next to each other in
# ~/.local/bin and ~/.local/share/mise), we sanitize PATH
# to strip those two locations. The remainder retains the
# tools conform.sh needs (git, grep, sed, awk, etc.) so
# the additive-merge checks still run.
sanitized_path() {
  echo "$PATH" \
    | tr ':' '\n' \
    | grep -v '\.local/bin' \
    | grep -v 'mise/installs/go' \
    | paste -sd: -
}

# Write a stub kit binary that records its invocation
# arguments and emits a managed.go-style "refreshed N
# managed file(s)" stdout block.
write_kit_stub() {
  local stub="$1" record="$2" exit_code="${3:-0}"
  cat > "$stub" <<EOF
#!/usr/bin/env bash
echo "\$@" > "$record"
cat <<OUT
kit init: refreshed 2 managed file(s):
  - mise.toml
  - .devcontainer/devcontainer.json
OUT
exit $exit_code
EOF
  chmod +x "$stub"
}

@test "conform: --no-managed-refresh skips kit init" {
  local d="$TEST_DIR/t6no"
  create_go_project "$d"

  # If kit were invoked, this stub would fail.
  local stub="$TEST_DIR/kit-stub-fail"
  local record="$TEST_DIR/kit-stub-fail.log"
  write_kit_stub "$stub" "$record" 99

  run env KIT_BIN="$stub" PATH="$(sanitized_path)" \
    "$SCRIPT_DIR/conform.sh" \
    --path "$d" --no-tlc --no-managed-refresh

  # Stub should NOT have been called.
  [ ! -f "$record" ]
  # Report should reflect the skip (anchor on a literal
  # substring that doesn't start with --).
  assert_file_contains "$d/conform-report.md" \
    "no-managed-refresh"
}

@test "conform: KIT_BIN env var is used when kit not on PATH" {
  local d="$TEST_DIR/t6env"
  create_go_project "$d"

  local stub="$TEST_DIR/kit-stub-env"
  local record="$TEST_DIR/kit-stub-env.log"
  write_kit_stub "$stub" "$record" 0

  run env KIT_BIN="$stub" PATH="$(sanitized_path)" \
    "$SCRIPT_DIR/conform.sh" \
    --path "$d" --no-tlc

  # Stub must have been called with `init --update --quiet`.
  [ -f "$record" ]
  grep -q -- "init --update --quiet" "$record"

  # Report should list the managed files the stub emitted.
  assert_file_contains "$d/conform-report.md" \
    "Managed Blocks"
  assert_file_contains "$d/conform-report.md" "mise.toml"
}

@test "conform: --dry-run uses kit init --check (no drift)" {
  local d="$TEST_DIR/t6dry"
  create_go_project "$d"

  local stub="$TEST_DIR/kit-stub-dry"
  local record="$TEST_DIR/kit-stub-dry.log"
  # Exit 0 — no drift.
  write_kit_stub "$stub" "$record" 0

  run env KIT_BIN="$stub" PATH="$(sanitized_path)" \
    "$SCRIPT_DIR/conform.sh" \
    --path "$d" --no-tlc --dry-run

  # Stub fires with --check.
  [ -f "$record" ]
  grep -q -- "init --check --quiet" "$record"

  # Managed status reflects "ok" in the report.
  assert_file_contains "$d/conform-report.md" "Status: ok"
}

@test "conform: --dry-run reports drift in report" {
  local d="$TEST_DIR/t6drift"
  create_go_project "$d"

  local stub="$TEST_DIR/kit-stub-drift"
  local record="$TEST_DIR/kit-stub-drift.log"
  # exit 1 = drift detected by kit init --check
  write_kit_stub "$stub" "$record" 1

  run env KIT_BIN="$stub" PATH="$(sanitized_path)" \
    "$SCRIPT_DIR/conform.sh" \
    --path "$d" --no-tlc --dry-run

  # Stub fires with --check.
  [ -f "$record" ]
  grep -q -- "init --check --quiet" "$record"

  # Managed status reflects "drift" in the report.
  assert_file_contains "$d/conform-report.md" "Status: drift"
}

@test "conform: missing kit + go src warns + continues" {
  local d="$TEST_DIR/t6miss"
  create_go_project "$d"

  # Stage conform.sh + sibling sources in a fake
  # templates dir WITHOUT scaffold.sh so detection rule
  # #3 (in-repo build) misses. PATH stripped of kit/go
  # so #1 and #3 both fail; KIT_BIN unset so #2 misses.
  local fake_templates="$TEST_DIR/fake-templates"
  mkdir -p "$fake_templates"
  cp "$SCRIPT_DIR/lib.sh" "$fake_templates/"
  cp "$SCRIPT_DIR/conform-actions.sh" "$fake_templates/"
  cp "$SCRIPT_DIR/conform.sh" "$fake_templates/"
  # Copy any blueprint dirs the action helpers need so
  # the additive-merge checks don't fail looking for
  # source files. (conform-actions.sh resolves these
  # relative to its own SCRIPT_DIR.)
  if [ -d "$SCRIPT_DIR/shared" ]; then
    cp -R "$SCRIPT_DIR/shared" "$fake_templates/"
  fi
  if [ -d "$SCRIPT_DIR/ci" ]; then
    cp -R "$SCRIPT_DIR/ci" "$fake_templates/"
  fi

  run env -u KIT_BIN PATH="$(sanitized_path)" \
    "$fake_templates/conform.sh" \
    --path "$d" --no-tlc

  # Report exists; additive-merge checks still ran.
  assert_file_exists "$d/conform-report.md"
  # Report should note that managed refresh was skipped.
  assert_file_contains "$d/conform-report.md" \
    "kit binary not found"
}

# ----------------------------------------------------------
# --remote
# ----------------------------------------------------------

# remote_setup: project $d with a github origin, a copy of the
# templates dir, a `gh` shim (GH_PRIVATE=true|false answers the
# private query) and a stub org script (KIT_BRANCH_PROTECTION_CMD)
# recording its arguments to $BP_LOG. Never touches the network.
remote_setup() {
  d="$TEST_DIR/proj"
  create_go_project "$d"
  git -C "$d" remote add origin https://github.com/hop-top/testapp.git
  T="$TEST_DIR/tpl"
  cp -R "$SCRIPT_DIR" "$T"
  BP_LOG="$TEST_DIR/bp.log"
  : > "$BP_LOG"
  export BP_LOG
  mkdir -p "$TEST_DIR/bin"
  printf '#!/usr/bin/env bash\necho "${GH_PRIVATE:-false}"\n' > "$TEST_DIR/bin/gh"
  chmod +x "$TEST_DIR/bin/gh"
  PATH="$TEST_DIR/bin:$PATH"
  cat > "$TEST_DIR/bp-stub" <<'STUB'
#!/usr/bin/env bash
echo "$*" >> "$BP_LOG"
echo "CREATE: ${@: -1}"
STUB
  chmod +x "$TEST_DIR/bp-stub"
  export KIT_BRANCH_PROTECTION_CMD="$TEST_DIR/bp-stub"
}

@test "conform: remote off by default, never calls the backend" {
  remote_setup
  run "$T/conform.sh" --path "$d" --no-tlc --no-managed-refresh
  echo "$output"
  [ ! -s "$BP_LOG" ]
  [[ "$output" != *"Branch protection"* ]]
}

@test "conform: --remote applies rulesets to the origin slug" {
  remote_setup
  run "$T/conform.sh" --path "$d" --no-tlc --no-managed-refresh --remote
  echo "$output"
  [ "$(cat "$BP_LOG")" = "hop-top/testapp" ]
  assert_file_contains "$d/conform-report.md" "Branch protection (remote)"
}

@test "conform: -r is short for --remote" {
  remote_setup
  run "$T/conform.sh" --path "$d" --no-tlc --no-managed-refresh -r
  [ "$(cat "$BP_LOG")" = "hop-top/testapp" ]
}

@test "conform: --remote passes org script flags through" {
  remote_setup
  run "$T/conform.sh" --path "$d" --no-tlc --no-managed-refresh --remote \
    --checks a,b --add-check c --add-check d --bypass-user 7 --only conventional-commits
  echo "$output"
  [ "$(cat "$BP_LOG")" = \
    "--checks a,b --add-check c --add-check d --bypass-user 7 --only conventional-commits hop-top/testapp" ]
}

@test "conform: pass-through flags without --remote are rejected" {
  remote_setup
  run "$T/conform.sh" --path "$d" --no-tlc --no-managed-refresh --checks a
  [ "$status" -eq 1 ]
  [ ! -s "$BP_LOG" ]
}

@test "conform: --remote under --dry-run calls the script with --dry-run" {
  remote_setup
  run "$T/conform.sh" --path "$d" --no-tlc --no-managed-refresh \
    --remote --dry-run
  [ "$(cat "$BP_LOG")" = "--dry-run hop-top/testapp" ]
}

@test "conform: --remote skips private repos with a warning, not a failure" {
  remote_setup
  GH_PRIVATE=true run "$T/conform.sh" --path "$d" --no-tlc \
    --no-managed-refresh --remote
  echo "$output"
  [ ! -s "$BP_LOG" ]
  # skipped, not a review item (exit 2 here comes from unrelated review items)
  ! sed -n '/^## Needs Review/,$p' "$d/conform-report.md" | grep -q "Branch protection"
  [[ "$output" == *"private"*"apply-rulesets.sh hop-top/testapp"* ]]
}

@test "conform: --remote script failure becomes a review item" {
  remote_setup
  printf '#!/usr/bin/env bash\necho "error: boom"; exit 1\n' > "$TEST_DIR/bp-stub"
  run "$T/conform.sh" --path "$d" --no-tlc --no-managed-refresh --remote
  [ "$status" -eq 2 ]
  assert_file_contains "$d/conform-report.md" "apply-rulesets failed"
}

@test "conform: --remote without a github origin is a review item" {
  remote_setup
  git -C "$d" remote remove origin
  run "$T/conform.sh" --path "$d" --no-tlc --no-managed-refresh --remote
  [ "$status" -eq 2 ]
  [ ! -s "$BP_LOG" ]
}

@test "conform: --remote with no pin and no script is a review item" {
  remote_setup
  unset KIT_BRANCH_PROTECTION_CMD KIT_RULESETS_REF
  run "$T/conform.sh" --path "$d" --no-tlc --no-managed-refresh --remote
  [ "$status" -eq 2 ]
  [ ! -s "$BP_LOG" ]
  assert_file_contains "$d/conform-report.md" "Cannot obtain the org ruleset script"
}
