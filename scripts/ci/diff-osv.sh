#!/usr/bin/env bash
#
# diff-osv.sh — compare two osv-scanner JSON reports; fail only on advisories
# the head has and the base does not.
#
# A pull request should not go red because an advisory landed against a
# dependency already on the base branch. The vulnerability-scan workflow
# scans the base and the head and hands both reports here.
#
# A finding is (lockfile path, ecosystem, package name, advisory). Versions
# are left out of the key on purpose: a bump that stays vulnerable to the
# same advisory is not a new finding, while a package newly added, newly in
# a vulnerable version, or in a new lockfile has no base finding to match.
# Tradeoff: a second copy of an already-vulnerable package in the same
# lockfile (another version) matches the first and passes.
#
# An advisory matches when its id, or any alias, equals the id or an alias of
# a base finding for the same package in the same lockfile, so GHSA-/CVE-/
# GO- ids for one flaw count as one.
#
# Paths: osv-scanner prints lockfile paths as scanned, which differ between
# two checkouts. --base-prefix / --head-prefix strip a checkout directory
# (and a leading ./ or /) so the same lockfile compares equal.
#
# Output: Markdown on stdout (for the job summary): findings new in the head,
# then findings already on the base.
#
# A report that is empty, not JSON, or lacks a `results` array is an error,
# never an empty result: a scan that produced nothing must not pass.
#
# Usage: scripts/ci/diff-osv.sh [--base-prefix DIR] [--head-prefix DIR]
#                               [--base-label NAME] BASE.json HEAD.json
# Exit:  0 nothing new, 1 new findings in the head, 2 usage or bad report.
set -euo pipefail

die() { echo "diff-osv: $*" >&2; exit 2; }

base_prefix="" head_prefix="" label="base"
while [ $# -gt 0 ]; do
    case "$1" in
        --base-prefix) [ $# -ge 2 ] || die "--base-prefix needs a value"; base_prefix=$2; shift 2 ;;
        --head-prefix) [ $# -ge 2 ] || die "--head-prefix needs a value"; head_prefix=$2; shift 2 ;;
        --base-label)  [ $# -ge 2 ] || die "--base-label needs a value"; label=$2; shift 2 ;;
        --) shift; break ;;
        -*) die "unknown flag: $1" ;;
        *) break ;;
    esac
done
[ $# -eq 2 ] || die "usage: diff-osv.sh [--base-prefix DIR] [--head-prefix DIR] [--base-label NAME] BASE.json HEAD.json"
base=$1 head=$2

command -v jq >/dev/null 2>&1 || die "jq not on PATH"

# check <file> <what>: the report is a non-empty JSON object whose `results`
# is an array (osv-scanner may print null for none).
check() {
    [ -f "$1" ] || die "$2 report not found: $1"
    [ -s "$1" ] || die "$2 report is empty: $1"
    jq -e 'type == "object" and has("results") and (.results == null or (.results | type == "array"))' \
        "$1" >/dev/null 2>&1 || die "$2 report is not an osv-scanner JSON report: $1"
}
check "$base" base
check "$head" head

# rows <file> <prefix>: one object per (path, ecosystem, package, advisory);
# ids is the advisory id plus its aliases.
rows() {
    jq -c --arg prefix "$2" '
        def norm: (if $prefix != "" and startswith($prefix) then .[($prefix | length):] else . end)
                  | sub("^\\./"; "") | sub("^/+"; "");
        [ (.results // [])[] as $r
          | ($r.packages // [])[] as $p
          | ($p.vulnerabilities // [])[]
          | { path: ($r.source.path // "" | norm),
              eco: ($p.package.ecosystem // ""),
              name: ($p.package.name // ""),
              version: ($p.package.version // ""),
              id: .id,
              ids: ([.id] + (.aliases // []) | unique) } ]
        | unique_by([.path, .eco, .name, .id])' "$1"
}
base_rows=$(rows "$base" "$base_prefix") || die "cannot read base report: $base"
head_rows=$(rows "$head" "$head_prefix") || die "cannot read head report: $head"

# split: findings of the head without / with a base match.
split=$(jq -n --argjson b "$base_rows" --argjson h "$head_rows" '
    def seen($x): any($b[]; .path == $x.path and .eco == $x.eco and .name == $x.name
                           and ((.ids - $x.ids) | length) < (.ids | length));
    { new: [$h[] | select(seen(.) | not)], old: [$h[] | select(seen(.))] }')

table() { # table <key>: Markdown rows for one side of the split
    jq -r --arg k "$1" '.[$k][] | "| `\(.path)` | \(.eco) | `\(.name)` | \(.version) | \(.id) |"' <<<"$split"
}
n_new=$(jq '.new | length' <<<"$split")
n_old=$(jq '.old | length' <<<"$split")
head_row='| Lockfile | Ecosystem | Package | Version | Advisory |
| --- | --- | --- | --- | --- |'

echo "## Advisories introduced by this change"
echo
if [ "$n_new" -eq 0 ]; then
    echo "No advisory introduced: every finding in the head is already on $label, or there are none."
else
    echo "New in this change ($n_new, failing):"
    echo
    echo "$head_row"
    table new
fi
echo
if [ "$n_old" -gt 0 ]; then
    echo "Present in the head and already on $label ($n_old, not blocking):"
    echo
    echo "$head_row"
    table old
fi

[ "$n_new" -eq 0 ]
