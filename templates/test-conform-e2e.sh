#!/usr/bin/env bash
set -euo pipefail

# test-conform-e2e.sh — conform.sh --remote against a real GitHub repo.
#
# Requires GH_TEST_TOKEN (token with admin on GH_TEST_REPO) and
# GH_TEST_REPO (owner/name of a throwaway repo you own). Skips
# cleanly (exit 0) when either is unset. Needs
# KIT_BRANCH_PROTECTION_CMD pointing at the protection backend.

if [[ -z "${GH_TEST_TOKEN:-}" || -z "${GH_TEST_REPO:-}" ]]; then
  echo "SKIP: GH_TEST_TOKEN and GH_TEST_REPO required"
  exit 0
fi
if [[ -z "${KIT_BRANCH_PROTECTION_CMD:-}" ]]; then
  echo "SKIP: KIT_BRANCH_PROTECTION_CMD not set"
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
grep -Eq "^(SET|UPDATED): $GH_TEST_REPO" <<<"$out" || {
  echo "FAIL: no SET/UPDATED line for $GH_TEST_REPO" >&2
  exit 1
}
echo "PASS"
