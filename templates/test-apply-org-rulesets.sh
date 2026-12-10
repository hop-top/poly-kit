#!/usr/bin/env bash
set -euo pipefail

# test-apply-org-rulesets.sh — unit tests for apply-org-rulesets.sh.
# `gh` is a shim on PATH and the org source is a local fixture; never
# touches the network.
#
# Shim controls (env): GH_PRIVATE true|false|error, GH_FIXTURE dir tarred
# for the pinned tarball fetch. Shim records every call in $GH_LOG.

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
SUT="$HERE/apply-org-rulesets.sh"
TMP="$(mktemp -d)"
trap 'rm -rf "$TMP"' EXIT
PASS=0
FAIL=0

ok() { PASS=$((PASS + 1)); printf '[PASS] %s\n' "$1"; }
bad() { FAIL=$((FAIL + 1)); printf '[FAIL] %s\n' "$1"; }
check() { # check <label> <command...>
  local label="$1"; shift
  if "$@" >/dev/null 2>&1; then ok "$label"; else bad "$label"; fi
}

# Fixture laid out like hop-top/.github.
FIX="$TMP/fixture"
mkdir -p "$FIX/scripts" "$FIX/templates/rulesets"
cat > "$FIX/scripts/apply-rulesets.sh" <<'STUB'
#!/usr/bin/env bash
d="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
echo "args: $*" >> "$APPLY_LOG"
for f in "$d"/templates/rulesets/*.json; do
  echo "rules $(basename "$f"): $(jq -c '[.rules[].type]' "$f")" >> "$APPLY_LOG"
done
STUB
chmod +x "$FIX/scripts/apply-rulesets.sh"
cat > "$FIX/templates/rulesets/production-branch-guardrail.json" <<'J'
{"name":"production-branch-guardrail","rules":[{"type":"deletion"},{"type":"required_status_checks","parameters":{"required_status_checks":[{"context":"ci-ok / gate","integration_id":15368}]}}]}
J
cat > "$FIX/templates/rulesets/conventional-commits.json" <<'J'
{"name":"conventional-commits","rules":[{"type":"commit_message_pattern","parameters":{}}]}
J
cp "$FIX/templates/rulesets/production-branch-guardrail.json" "$TMP/guardrail.orig"

mkdir -p "$TMP/bin"
cat > "$TMP/bin/gh" <<'SHIM'
#!/usr/bin/env bash
echo "$*" >> "$GH_LOG"
case "$*" in
  *"/tarball/"*) tar -czf - -C "$(dirname "$GH_FIXTURE")" --transform 's,^fixture,org-root,' fixture 2>/dev/null \
      || tar -czf - -s ',^fixture,org-root,' -C "$(dirname "$GH_FIXTURE")" fixture ;;
  *"--jq .private"*)
    case "${GH_PRIVATE:-false}" in
      error) echo "HTTP 404" >&2; exit 1 ;;
      *) echo "${GH_PRIVATE:-false}" ;;
    esac ;;
  *) exit 0 ;;
esac
SHIM
chmod +x "$TMP/bin/gh"
export PATH="$TMP/bin:$PATH"
export GH_LOG="$TMP/gh.log" APPLY_LOG="$TMP/apply.log" GH_FIXTURE="$FIX"

run() { : > "$GH_LOG"; : > "$APPLY_LOG"; "$SUT" "$@" >"$TMP/out" 2>"$TMP/err"; }

# 1. public repo, fetch pinned tarball: org script runs, checks dropped
GH_PRIVATE=false run org/app && rc=0 || rc=$?
check "public: exit 0" test "$rc" -eq 0
pin="$(sed -n 's/^ORG_RULESETS_REF="\([0-9a-f]\{40\}\)".*/\1/p' "$SUT")"
check "pin is a 40-hex commit sha" test -n "$pin"
check "public: fetches tarball at the pinned sha" grep -q "repos/hop-top/.github/tarball/$pin" "$GH_LOG"
check "public: org script gets the slug" grep -q '^args: org/app$' "$APPLY_LOG"
check "public: guardrail has no required_status_checks" grep -q 'guardrail.json: \["deletion"\]' "$APPLY_LOG"
check "public: conventional-commits kept" grep -q 'conventional-commits.json: \["commit_message_pattern"\]' "$APPLY_LOG"
check "public: no write call made by the wrapper" bash -c "! grep -q -- '-X' '$GH_LOG'"

# 2. private repo: skipped, warns with the manual command, no fetch
GH_PRIVATE=true run org/app && rc=0 || rc=$?
check "private: exit 0" test "$rc" -eq 0
check "private: no tarball fetch" bash -c "! grep -q tarball '$GH_LOG'"
check "private: org script not run" test ! -s "$APPLY_LOG"
check "private: warns skipped" grep -q 'private; branch rulesets skipped' "$TMP/err"
check "private: prints manual command with pin and slug" \
  bash -c "grep -q 'tarball/$pin' '$TMP/err' && grep -q 'apply-rulesets.sh org/app' '$TMP/err'"

# 3. unreadable repo fails
GH_PRIVATE=error run org/app && rc=0 || rc=$?
check "unreadable repo: exit 1" test "$rc" -eq 1

# 4. checks override keeps rules and passes --checks
GH_PRIVATE=false KIT_ORG_RULESETS_CHECKS="a,b" KIT_ORG_RULESETS_SRC="$FIX" run org/app && rc=0 || rc=$?
check "checks override: exit 0" test "$rc" -eq 0
check "checks override: passes --checks" grep -q '^args: --checks a,b org/app$' "$APPLY_LOG"
check "checks override: rule kept" grep -q 'guardrail.json: \["deletion","required_status_checks"\]' "$APPLY_LOG"
check "src override: no fetch" bash -c "! grep -q tarball '$GH_LOG'"

# 5. dry-run flag forwarded; source fixture never mutated
GH_PRIVATE=false KIT_ORG_RULESETS_SRC="$FIX" run --dry-run org/app || true
check "dry-run forwarded" grep -q '^args: --dry-run org/app$' "$APPLY_LOG"
check "source templates untouched" cmp -s "$TMP/guardrail.orig" "$FIX/templates/rulesets/production-branch-guardrail.json"

# 5b. ref/repo/cmd overrides
GH_PRIVATE=false KIT_RULESETS_REF=v9.9.9 KIT_RULESETS_REPO=https://github.com/acme/.github.git run org/app || true
check "KIT_RULESETS_REF/REPO override the pin" grep -q 'repos/acme/.github/tarball/v9.9.9' "$GH_LOG"
# shellcheck disable=SC2016
printf '#!/usr/bin/env bash\necho "cmd: $*" >> "$APPLY_LOG"\n' > "$TMP/cmd.sh"; chmod +x "$TMP/cmd.sh"
GH_PRIVATE=false KIT_BRANCH_PROTECTION_CMD="$TMP/cmd.sh" run org/app || true
check "KIT_BRANCH_PROTECTION_CMD runs instead of fetching" bash -c "grep -q '^cmd: org/app$' '$APPLY_LOG' && ! grep -q tarball '$GH_LOG'"

# 6. usage errors
run && rc=0 || rc=$?
check "no slug: exit 2" test "$rc" -eq 2
run notaslug && rc=0 || rc=$?
check "bad slug: exit 2" test "$rc" -eq 2

printf '\n%d passed, %d failed\n' "$PASS" "$FAIL"
[ "$FAIL" -eq 0 ]
