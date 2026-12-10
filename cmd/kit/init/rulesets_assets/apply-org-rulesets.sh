#!/usr/bin/env bash
# apply-org-rulesets.sh — apply the hop-top org branch rulesets to a repo.
#
# usage: apply-org-rulesets.sh [--dry-run] <owner/repo>
#
# Branch-protection policy is owned by hop-top/.github (scripts/
# apply-rulesets.sh + templates/rulesets/*.json). This script fetches
# that script and its templates at the pinned ref below and runs it;
# kit keeps no policy of its own. No live-branch fetch.
#
# Behaviour:
#   - private repo: skipped with a warning and the exact command to run
#     once the repo is public (rulesets need a paid plan on private
#     repos); exit 0.
#   - required status checks are dropped from the fetched guardrail
#     template: the scaffold does not emit the org's `preflight /
#     preflight` and `ci-ok / gate` jobs yet, and a required check that
#     never reports blocks every merge. Set KIT_ORG_RULESETS_CHECKS
#     (comma-separated contexts) to require specific checks instead.
#   - the conventional-commits ruleset applies as in the org template.
#
# env:
#   KIT_RULESETS_REF         ref to fetch instead of the pin (tag or sha)
#   KIT_RULESETS_REPO        org repo to fetch (owner/name or github URL;
#                            default hop-top/.github)
#   KIT_BRANCH_PROTECTION_CMD  local script run as `<cmd> <owner/repo>`
#                            instead of fetching anything (no checks
#                            stripping: the script owns its policy)
#   KIT_ORG_RULESETS_CHECKS  contexts passed to the org script as --checks
#   KIT_ORG_RULESETS_SRC     directory laid out like hop-top/.github
#                            (scripts/apply-rulesets.sh, templates/rulesets/);
#                            used instead of fetching (tests, offline)
#
# exit: 0 applied or skipped, 1 failed, 2 usage

set -euo pipefail

# --- Pin -----------------------------------------------
# The one place the org ref lives. Immutable commit SHA of a
# hop-top/.github release; the tag is in the trailing comment.
# To bump: pick the new release tag, resolve it with
#   gh api repos/hop-top/.github/commits/<tag> --jq .sha
# paste the SHA and tag here, then run `make sync-managed-assets`
# (kit init embeds a copy of this file; a Go test fails on drift).
ORG_RULESETS_REPO="hop-top/.github"
ORG_RULESETS_REF="044306326b92a863a2b3e887b391fde08e51e40c" # v0.21.0
# Env overrides (same names conform --remote uses).
ORG_RULESETS_REF="${KIT_RULESETS_REF:-$ORG_RULESETS_REF}"
ORG_RULESETS_REPO="${KIT_RULESETS_REPO:-$ORG_RULESETS_REPO}"
ORG_RULESETS_REPO="${ORG_RULESETS_REPO#https://github.com/}"
ORG_RULESETS_REPO="${ORG_RULESETS_REPO%.git}"

err() { printf 'error: %s\n' "$*" >&2; }

usage() {
  echo "usage: apply-org-rulesets.sh [--dry-run] <owner/repo>" >&2
  exit 2
}

dry=()
slug=""
while [ "$#" -gt 0 ]; do
  case "$1" in
    -n | --dry-run) dry=(--dry-run) ;;
    -h | --help) usage ;;
    -*) err "unknown option: $1"; usage ;;
    *) [ -z "$slug" ] || usage; slug="$1" ;;
  esac
  shift
done
[[ "$slug" =~ ^[^/]+/[^/]+$ ]] || usage

for tool in gh jq tar; do
  command -v "$tool" >/dev/null 2>&1 || { err "$tool not found"; exit 1; }
done

# jq filter dropping the required-status-checks rule from a template.
DROP_CHECKS='del(.rules[] | select(.type == "required_status_checks"))'

# The command that applies the same rulesets by hand (no kit needed).
manual_cmd() {
  # shellcheck disable=SC2016  # the printed command expands in the user's shell
  printf 'd=$(mktemp -d) && gh api repos/%s/tarball/%s | tar -xz -C "$d" --strip-components=1 && for f in "$d"/templates/rulesets/*.json; do jq '"'"'%s'"'"' "$f" >"$f.n" && mv "$f.n" "$f"; done && "$d"/scripts/apply-rulesets.sh %s' \
    "$ORG_RULESETS_REPO" "$ORG_RULESETS_REF" "$DROP_CHECKS" "$slug"
}

if ! private="$(gh api "repos/$slug" --jq .private 2>/dev/null)"; then
  err "cannot read $slug"
  exit 1
fi
if [ "$private" = "true" ]; then
  echo "warn: $slug is private; branch rulesets skipped (private repos need a paid plan)." >&2
  echo "warn: once the repo is public, run:" >&2
  echo "  $(manual_cmd)" >&2
  exit 0
fi

if [ -n "${KIT_BRANCH_PROTECTION_CMD:-}" ]; then
  exec "$KIT_BRANCH_PROTECTION_CMD" ${dry[@]+"${dry[@]}"} "$slug"
fi

work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT

if [ -n "${KIT_ORG_RULESETS_SRC:-}" ]; then
  mkdir -p "$work/src"
  cp -R "$KIT_ORG_RULESETS_SRC"/. "$work/src/"
else
  mkdir -p "$work/src"
  if ! gh api "repos/$ORG_RULESETS_REPO/tarball/$ORG_RULESETS_REF" >"$work/org.tgz" ||
    ! tar -xzf "$work/org.tgz" -C "$work/src" --strip-components=1; then
    err "cannot fetch $ORG_RULESETS_REPO@$ORG_RULESETS_REF"
    exit 1
  fi
fi
script="$work/src/scripts/apply-rulesets.sh"
[ -f "$script" ] || { err "pinned source lacks scripts/apply-rulesets.sh"; exit 1; }

args=()
if [ -n "${KIT_ORG_RULESETS_CHECKS:-}" ]; then
  args+=(--checks "$KIT_ORG_RULESETS_CHECKS")
else
  for f in "$work/src/templates/rulesets/"*.json; do
    jq "$DROP_CHECKS" "$f" >"$f.new"
    mv "$f.new" "$f"
  done
fi

bash "$script" ${dry[@]+"${dry[@]}"} ${args[@]+"${args[@]}"} "$slug"
