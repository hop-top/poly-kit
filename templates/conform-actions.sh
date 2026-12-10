#!/usr/bin/env bash
# conform-actions.sh — Action functions for conform.sh
# Sourced by conform.sh; do not run directly.
#
# Expects: SCRIPT_DIR, DRY_RUN, APP_NAME, MODULE_PREFIX,
#   EMAIL, DETECTED_LANGS, log_applied, log_skipped,
#   log_review, ensure_dir, sedi, HAS_GO, HAS_PY, HAS_TS

# Guard against double-sourcing
[[ -n "${_KIT_CONFORM_ACTIONS_LOADED:-}" ]] && return 0
_KIT_CONFORM_ACTIONS_LOADED=1

# ==========================================================
# Language helpers
# ==========================================================

has_lang() {
  local needle="$1"
  local l
  for l in "${DETECTED_LANGS[@]}"; do
    [[ "$l" == "$needle" ]] && return 0
  done
  return 1
}

# ==========================================================
# Safe copy-from-template actions
# ==========================================================

# Copy a template file if target is missing.
# Usage: copy_template_if_missing <target> <source> [tok=val ...]
# <source> may omit the `.tmpl` suffix: the plain path wins,
# else `<source>.tmpl` is used (same resolution as
# ci_workflow_src in lib.sh). Tokens use the Go dot-notation
# placeholders that init.sh renders (e.g. {{.Name}}).
copy_template_if_missing() {
  local target="$1" source="$2"
  shift 2

  if [ ! -f "$source" ] && [ -f "${source}.tmpl" ]; then
    source="${source}.tmpl"
  fi

  if [ -f "$target" ]; then
    log_skipped "$target" "Already exists"
    return 0
  fi

  if [ "$DRY_RUN" = true ]; then
    log_applied "$target" "Would copy from $source (dry run)"
    return 0
  fi

  if [ ! -f "$source" ]; then
    log_skipped "$target" "Template source missing: $source"
    return 0
  fi

  ensure_dir "$(dirname "$target")"
  cp "$source" "$target"

  # Replace tokens: each remaining arg is token=value.
  # Values are sed_escape'd (& | / \) like replace_token in
  # lib.sh, so they render literally, same as scaffold.
  local pair tok val
  for pair in "$@"; do
    tok="${pair%%=*}"
    val="$(sed_escape "${pair#*=}")"
    sedi "s|${tok}|${val}|g" "$target"
  done

  log_applied "$target" "Copied from $source"
}

run_copy_actions() {
  local tpl="$SCRIPT_DIR"
  local module="${MODULE_PREFIX:+${MODULE_PREFIX}/}${APP_NAME}"

  # --- Go-only files ---
  if has_lang go; then
    copy_template_if_missing \
      ".golangci.yml" \
      "$tpl/cli-go/.golangci.yml"

    copy_template_if_missing \
      ".trivyignore" \
      "$tpl/cli-go/.trivyignore"

    copy_template_if_missing \
      ".goreleaser.yaml" \
      "$tpl/cli-go/.goreleaser.yaml" \
      "{{.Module}}=$module" \
      "{{.Name}}=$APP_NAME" \
      '{{`=' \
      '`}}='

    copy_template_if_missing \
      ".github/workflows/ci.yml" \
      "$tpl/shared/ci/ci-go.yml" \
      "{{.Name}}=$APP_NAME"
  fi

  # --- Python-only files ---
  if has_lang py; then
    # resolve python subdir
    local _py_dir="."
    for _e in "${DETECTED_LANG_PATHS[@]}"; do
      case "$_e" in py:*) _py_dir="${_e#py:}" ;; esac
    done
    if [ "$_py_dir" = "." ]; then
      copy_template_if_missing \
        ".github/workflows/ci-py.yml" \
        "$tpl/shared/ci/ci-py.yml"
    else
      # subdir Python: CI paths need customization
      if [ ! -f ".github/workflows/ci-py.yml" ]; then
        log_review ".github/workflows/ci-py.yml" \
          "Python detected in $_py_dir/ (not root).
CI template assumes root-level Python.
Action: copy ci-py.yml and update paths
filter to $_py_dir/**.py and working-directory
to $_py_dir/." S P1
      else
        log_skipped ".github/workflows/ci-py.yml" \
          "exists"
      fi
    fi
  fi

  # --- Shared files ---
  copy_template_if_missing \
    "CONTRIBUTING.md" \
    "$tpl/shared/CONTRIBUTING.md" \
    "{{.Name}}=$APP_NAME"

  copy_template_if_missing \
    "SECURITY.md" \
    "$tpl/shared/SECURITY.md" \
    "{{.Email}}=$EMAIL"

  copy_template_if_missing \
    "docs/RELEASING.md" \
    "$tpl/shared/RELEASING.md" \
    "{{app_name}}=$APP_NAME" \
    "{{module_prefix}}=$MODULE_PREFIX"

  # CHANGELOG.md (go-gated, template may not exist yet)
  if has_lang go; then
    copy_template_if_missing \
      "CHANGELOG.md" \
      "$tpl/cli-go/CHANGELOG.md" \
      "{{app_name}}=$APP_NAME"
  fi

  # promote-release script (template may not exist yet)
  copy_template_if_missing \
    "scripts/promote-release.sh" \
    "$tpl/shared/scripts/promote-release.sh"

  # --- Go version package ---
  if has_lang go && [ ! -d "internal/version" ]; then
    if [ "$DRY_RUN" = true ]; then
      log_applied "internal/version/version.go" \
        "Would generate version package (dry run)"
    else
      ensure_dir "internal/version"
      cat >"internal/version/version.go" <<'GOVEOF'
package version

var (
	ver    = "dev"
	commit = "none"
	date   = "unknown"
)

func Version() string { return ver }
func Commit() string  { return commit }
func Date() string    { return date }
GOVEOF
      log_applied "internal/version/version.go" \
        "Generated version package"
    fi
  fi
}

# ==========================================================
# Safe generated actions
# ==========================================================

# Build a dependabot ecosystem block; github-actions gets the shared
# entry every generated dependabot.yml carries (lib.sh).
_dependabot_block() {
  local ecosystem="$1"
  if [ "$ecosystem" = github-actions ]; then
    echo
    dependabot_actions_entry
    return
  fi
  cat <<DEOF

  - package-ecosystem: $ecosystem
    directory: "/"
    schedule:
      interval: weekly
    commit-message:
      prefix: "build(deps):"
DEOF
}

run_generated_actions() {
  # --- dependabot.yml ---
  local dbot=".github/dependabot.yml"
  if [ ! -f "$dbot" ]; then
    if [ "$DRY_RUN" = true ]; then
      log_applied "$dbot" \
        "Would generate dependabot config (dry run)"
    else
      ensure_dir ".github"
      {
        echo "version: 2"
        echo "updates:"
      } >"$dbot"

      has_lang go && _dependabot_block "gomod" >>"$dbot"
      has_lang py && _dependabot_block "pip" >>"$dbot"
      has_lang ts && _dependabot_block "npm" >>"$dbot"

      # always include github-actions
      _dependabot_block "github-actions" >>"$dbot"

      log_applied "$dbot" \
        "Generated from detected languages"
    fi
  else
    # Check for missing ecosystems
    local missing=()
    has_lang go &&
      ! grep -q "gomod" "$dbot" &&
      missing+=("gomod")
    has_lang py &&
      ! grep -q "pip" "$dbot" &&
      missing+=("pip")
    has_lang ts &&
      ! grep -q "npm" "$dbot" &&
      missing+=("npm")
    ! grep -q "github-actions" "$dbot" &&
      missing+=("github-actions")

    if [ ${#missing[@]} -gt 0 ]; then
      if [ "$DRY_RUN" = true ]; then
        log_applied "$dbot" \
          "Would append: ${missing[*]} (dry run)"
      else
        for eco in "${missing[@]}"; do
          _dependabot_block "$eco" >>"$dbot"
        done
        log_applied "$dbot" \
          "Appended ecosystems: ${missing[*]}"
      fi
    else
      log_skipped "$dbot" "All ecosystems present"
    fi
  fi

  # --- Release-please ---
  # `kit init` owns the release-please wiring (the caller of the
  # hop-top/.github release-please-on-push reusable workflow). The
  # config + manifest shape (tag form, channel, labels) is a
  # per-repo decision, so conform only reports its absence.
  if [ -f ".github/release-please-config.json" ] ||
    [ -f "release-please-config.json" ]; then
    log_skipped "release-please" "Config already exists"
  else
    log_skipped "release-please" \
      "No config: run \`kit init --mode augment\` for the caller; config shape per hop-top/.github docs/bootstrap-checklist.md (section 5)"
  fi
}

# ==========================================================
# Additive merge actions
# ==========================================================

run_merge_actions() {
  _merge_makefile
  _merge_gitignore
}

_merge_makefile() {
  local mkfile="Makefile"
  local marker="# --- kit conform targets ---"

  if [ ! -f "$mkfile" ]; then
    if [ "$DRY_RUN" = true ]; then
      log_applied "$mkfile" \
        "Would create with kit targets (dry run)"
      return 0
    fi
    cat >"$mkfile" <<'MKEOF'
APP_NAME := $(shell basename $(CURDIR))

# --- kit conform targets ---

build:
	mkdir -p bin
	go build -o bin/$(APP_NAME) ./cmd/$(APP_NAME)

clean:
	rm -rf bin/ dist/

release:
	goreleaser release --clean

promote:
	@scripts/promote-release.sh

promote-alpha promote-beta promote-rc promote-release:
	@scripts/promote-release.sh $(subst promote-,,$@)

links:
	@if command -v lychee >/dev/null 2>&1; then \
		lychee --no-progress .; \
	else \
		echo "lychee not installed; skipping link check"; \
	fi
MKEOF
    log_applied "$mkfile" "Created with kit targets"
    return 0
  fi

  # Marker present => already merged
  if grep -qF "$marker" "$mkfile"; then
    log_skipped "$mkfile" "Kit targets already present"
    return 0
  fi

  # Check which targets are missing
  local targets=(
    build clean release promote
    promote-alpha promote-beta promote-rc
    promote-release links
  )
  local missing=()
  for t in "${targets[@]}"; do
    if ! grep -qE "^${t}:" "$mkfile"; then
      missing+=("$t")
    fi
  done

  if [ ${#missing[@]} -eq 0 ]; then
    log_skipped "$mkfile" "All kit targets exist"
    return 0
  fi

  if [ "$DRY_RUN" = true ]; then
    log_applied "$mkfile" \
      "Would append missing: ${missing[*]} (dry run)"
    return 0
  fi

  {
    echo ""
    echo "$marker"
  } >>"$mkfile"

  _append_kit_targets "${missing[@]}" >>"$mkfile"
  log_applied "$mkfile" "Appended missing: ${missing[*]}"
}

# Emit kit target blocks for targets listed in args
_append_kit_targets() {
  local want_list=" $* "

  _wants() { [[ "$want_list" == *" $1 "* ]]; }

  _wants build && cat <<'EOF'

build:
	mkdir -p bin
	go build -o bin/$(APP_NAME) ./cmd/$(APP_NAME)
EOF
  _wants clean && cat <<'EOF'

clean:
	rm -rf bin/ dist/
EOF
  _wants release && cat <<'EOF'

release:
	goreleaser release --clean
EOF
  _wants promote && cat <<'EOF'

promote:
	@scripts/promote-release.sh
EOF
  _wants promote-alpha && cat <<'EOF'

promote-alpha promote-beta promote-rc promote-release:
	@scripts/promote-release.sh $(subst promote-,,$@)
EOF
  _wants links && cat <<'EOF'

links:
	@if command -v lychee >/dev/null 2>&1; then \
		lychee --no-progress .; \
	else \
		echo "lychee not installed; skipping link check"; \
	fi
EOF
}

_merge_gitignore() {
  local gi=".gitignore"
  local marker="# kit conform"
  local entries=("bin/" "dist/" "*.db"
    "coverage.out" "coverage_e2e.out")

  if [ -f "$gi" ] && grep -qF "$marker" "$gi"; then
    log_skipped "$gi" "Kit entries already present"
    return 0
  fi

  local missing=()
  for e in "${entries[@]}"; do
    if [ ! -f "$gi" ] ||
      ! grep -qxF "$e" "$gi"; then
      missing+=("$e")
    fi
  done

  if [ ${#missing[@]} -eq 0 ]; then
    log_skipped "$gi" "All kit entries present"
    return 0
  fi

  if [ "$DRY_RUN" = true ]; then
    log_applied "$gi" \
      "Would append: ${missing[*]} (dry run)"
    return 0
  fi

  {
    echo ""
    echo "$marker"
    for e in "${missing[@]}"; do
      echo "$e"
    done
  } >>"$gi"

  log_applied "$gi" "Appended: ${missing[*]}"
}

# ==========================================================
# LLM review item detection
# ==========================================================

run_review_checks() {
  _review_agents_md
  _review_go_replace
  _review_makefile_conflicts
  _review_py_requirements
}

_review_agents_md() {
  [ -f "AGENTS.md" ] && return 0
  local ep="" pkgs="" pyd="" td="" docs=""
  has_lang go && {
    ep="$(find . -path '*/cmd/*/main.go' \
      2>/dev/null | head -10 | tr '\n' ',')"
    pkgs="$(find . -path './internal/*' -type d \
      -maxdepth 2 2>/dev/null | head -10 | tr '\n' ',')"
  }
  has_lang py && pyd="$(find . -name '__init__.py' \
    ! -path '*/.git/*' ! -path '*/node_modules/*' \
    -exec dirname {} \; 2>/dev/null |
    head -10 | tr '\n' ',')"
  td="$(find . -type d -name '*test*' \
    ! -path '*/.git/*' ! -path '*/node_modules/*' \
    2>/dev/null | head -10 | tr '\n' ',')"
  [ -d "docs" ] && docs="$(find ./docs -type f \
    2>/dev/null | head -10 | tr '\n' ',')"
  log_review "AGENTS.md" \
    "Context: ${DETECTED_LANGS[*]:-unknown} project $APP_NAME.
Entry points: ${ep:-none}
Packages: ${pkgs:-none}
Python dirs: ${pyd:-none}
Test dirs: ${td:-none}
Docs: ${docs:-none}
Current state: missing
Expected: project-specific agent instructions
Action: create AGENTS.md with build, structure,
conventions, test commands." M P1
}

_review_go_replace() {
  has_lang go || return 0
  [ -f "go.mod" ] || return 0

  local replaces
  replaces="$(grep '^replace' go.mod 2>/dev/null || true)"
  [ -z "$replaces" ] && return 0

  local prompt
  prompt="go.mod contains replace directives:

$replaces

Review each directive. Local path replaces should
be removed before release. Remote replaces may be
intentional forks — confirm or remove."

  log_review "go.mod replace directives" "$prompt" S P2
}

_review_makefile_conflicts() {
  [ -f "Makefile" ] || return 0

  local kit_targets=(
    build clean release promote links
  )
  local marker="# --- kit conform targets ---"

  # Only check if marker NOT present (pre-existing targets)
  grep -qF "$marker" "Makefile" && return 0

  for t in "${kit_targets[@]}"; do
    if grep -qE "^${t}:" "Makefile"; then
      local existing
      existing="$(sed -n "/^${t}:/,/^[^\t]/p" \
        Makefile | head -5)"
      local prompt
      prompt="Makefile target '$t' already exists with body:

$existing

Kit expects a standard '$t' target. Compare and
decide whether to keep existing, replace, or merge."

      log_review "Makefile: $t conflict" "$prompt" S P2
    fi
  done
}

_review_py_requirements() {
  has_lang py || return 0

  # resolve python subdir from DETECTED_LANG_PATHS
  local py_dir="."
  for entry in "${DETECTED_LANG_PATHS[@]}"; do
    case "$entry" in py:*)
      py_dir="${entry#py:}"
      ;;
    esac
  done

  local req="$py_dir/requirements.txt"
  [ -f "$req" ] || return 0
  [ -f "$py_dir/pyproject.toml" ] && return 0
  log_review "requirements.txt -> pyproject.toml" \
    "Python detected in $py_dir/ via requirements.txt
but no pyproject.toml found. First 30 lines:
$(head -30 "$req")
Action: create $py_dir/pyproject.toml with [project]
deps. Consider uv for dependency management." M P2
}

# ==========================================================
# Remote actions (opt-in via conform.sh --remote)
# ==========================================================

# Registry: each entry NAME runs _remote_NAME. Add a remote
# step by appending here and defining the function.
REMOTE_ACTIONS=(branch_protection)

run_remote_actions() {
  local name
  for name in "${REMOTE_ACTIONS[@]}"; do
    "_remote_$name"
  done
}

# _remote_slug — owner/name of the origin remote ("" if none)
_remote_slug() {
  local url
  url="$(git remote get-url origin 2>/dev/null)" || return 0
  url="${url%.git}"
  case "$url" in
    *github.com[:/]*/*)
      url="${url#*github.com[:/]}"
      printf '%s\n' "$url"
      ;;
  esac
}

# Org ruleset script (hop-top/.github scripts/apply-rulesets.sh),
# fetched at a pinned ref. $KIT_RULESETS_REF is the pin (a release
# tag of hop-top/.github). $KIT_BRANCH_PROTECTION_CMD overrides the
# fetch with a local executable of the same CLI (tests, air-gapped).
_remote_rulesets_cmd() {
  if [ -n "${KIT_BRANCH_PROTECTION_CMD:-}" ]; then
    printf '%s\n' "$KIT_BRANCH_PROTECTION_CMD"
    return 0
  fi
  [ -n "${KIT_RULESETS_REF:-}" ] || return 1
  local dir="${TMPDIR:-/tmp}/kit-rulesets-$$"
  rm -rf "$dir"
  git clone -q --depth 1 --branch "$KIT_RULESETS_REF" \
    "${KIT_RULESETS_REPO:-https://github.com/hop-top/.github.git}" \
    "$dir" >/dev/null 2>&1 || return 1
  printf '%s\n' "$dir/scripts/apply-rulesets.sh"
}

# Expects REMOTE_ARGS (--checks/--add-check/--bypass-user/--only
# pairs, from conform.sh).
_remote_branch_protection() {
  local title="Branch protection (remote)"
  local slug
  slug="$(_remote_slug)"
  if [ -z "$slug" ]; then
    log_review "$title" \
      "No GitHub origin remote found; branch protection not applied." S P2
    return 0
  fi

  # Org rulesets need a paid plan; private repos are out of scope
  # until they go public.
  local private
  private="$(gh api "repos/$slug" --jq .private 2>/dev/null || true)"
  if [ "$private" = "true" ]; then
    echo "Warning: $slug is private; skipping branch rulesets." >&2
    echo "  Once public: apply-rulesets.sh $slug (hop-top/.github)" >&2
    log_skipped "$title" \
      "$slug is private; once public run scripts/apply-rulesets.sh $slug from hop-top/.github"
    return 0
  fi

  local cmd
  if ! cmd="$(_remote_rulesets_cmd)"; then
    log_review "$title" \
      "Cannot obtain the org ruleset script (set KIT_RULESETS_REF to a hop-top/.github tag, or KIT_BRANCH_PROTECTION_CMD); $slug not changed." S P2
    return 0
  fi

  local args=()
  [ "$DRY_RUN" = true ] && args+=(--dry-run)
  [ ${#REMOTE_ARGS[@]} -gt 0 ] && args+=("${REMOTE_ARGS[@]}")

  local out rc=0
  out="$("$cmd" ${args[@]+"${args[@]}"} "$slug" 2>&1)" || rc=$?
  echo "$out"
  if [ "$rc" -ne 0 ]; then
    log_review "$title" "apply-rulesets failed (exit $rc): $out" S P1
  elif [ "$DRY_RUN" = true ]; then
    log_skipped "$title" "dry-run diff for $slug: $out"
  else
    log_applied "$title" "$out"
  fi
}
