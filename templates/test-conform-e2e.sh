#!/usr/bin/env bash
set -euo pipefail

# test-conform-e2e.sh — conform.sh --remote against a real GitHub repo.
#
# Requires GH_TEST_TOKEN (token with admin on GH_TEST_REPO) and
# GH_TEST_REPO (owner/name of a throwaway public repo you own).
# Also needs KIT_RULESETS_REF (hop-top/.github tag) or
# KIT_BRANCH_PROTECTION_CMD (local apply-rulesets.sh). Skips cleanly
# (exit 0) when any is unset.

if [[ -z "${GH_TEST_TOKEN:-}" || -z "${GH_TEST_REPO:-}" ]]; then
  echo "SKIP: GH_TEST_TOKEN and GH_TEST_REPO required"
  exit 0
fi
if [[ -z "${KIT_BRANCH_PROTECTION_CMD:-}" && -z "${KIT_RULESETS_REF:-}" ]]; then
  echo "SKIP: KIT_RULESETS_REF or KIT_BRANCH_PROTECTION_CMD required"
  exit 0
fi

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
TMP="$(mktemp -d)"
trap 'rm -rf "$TMP"' EXIT

export GH_TOKEN="$GH_TEST_TOKEN"
git init -q "$TMP/proj"
git -C "$TMP/proj" remote add origin "https://github.com/$GH_TEST_REPO.git"

out="$("$HERE/conform.sh" --path "$TMP/proj" --no-tlc \
  --no-managed-refresh --remote --report "$TMP/report.md" 2>&1)" || true
echo "$out"
grep -Eq "$GH_TEST_REPO: .*(CREATE|UPDATE|up to date)" <<<"$out" || {
  echo "FAIL: no ruleset status line for $GH_TEST_REPO" >&2
  exit 1
}
echo "PASS"
