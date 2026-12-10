#!/usr/bin/env bash
#
# lint-port-commits.sh — fail when a user-facing commit scoped to a port
# touches files the Go kit release owns.
#
# release-please files a commit under every package whose paths it
# touches. The Go package (".") owns everything that is not a package
# path of its own or listed in its exclude-paths, so a feat(rs) commit
# that also edits docs/adopters/reference/config.md, a shared lockfile or
# a Go test node lands in the Go kit's release notes. Exclusion works on
# directories only, and only drops a commit when EVERY file it touches
# sits in an excluded path; one root-owned file keeps it in the notes.
#
# Checked: commits in BASE..HEAD, merge commits skipped, whose type is
# feat, fix or perf (or whose header carries "!") and whose scope names a
# port (rs, ts, py, php, kit-rs, kit-ts, kit-py, kit-php; a scope list
# such as rs,ts counts when any entry is a port). Hidden types (docs,
# test, build, ci, chore, refactor) never reach the notes and pass.
#
# A file is fine when it lives under a package path of the release config
# other than "." (sdk/rs, ...), under an exclude-paths entry of ".", or
# matches an entry of the shared-paths file (default
# .github/port-commit-shared-paths: one path or directory prefix per
# line, # comments). Everything else is owned by ".": move it into its
# own `docs(<port>)` or `test(<port>)` commit.
#
# Range: BASE and HEAD arguments, else LINT_BASE / LINT_HEAD resolved as
# scripts/changed-files.sh does (merge-base with origin/next by default).
#
# Environment (tests): PORT_COMMITS_CONFIG, PORT_COMMITS_SHARED,
# PORT_COMMITS_SCOPES (space-separated port scopes).
#
# Usage: scripts/lint-port-commits.sh [BASE [HEAD]]   (from inside the repo)
# Exit:  0 clean, 1 findings, 2 usage or scan error.
set -euo pipefail

cd "$(git rev-parse --show-toplevel)"

config=${PORT_COMMITS_CONFIG:-.github/release-please-config.json}
shared_file=${PORT_COMMITS_SHARED:-.github/port-commit-shared-paths}
scopes=${PORT_COMMITS_SCOPES:-"rs ts py php kit-rs kit-ts kit-py kit-php"}

command -v jq >/dev/null 2>&1 || { echo "lint-port-commits: jq not on PATH" >&2; exit 2; }
[ -f "$config" ] || { echo "lint-port-commits: $config not found" >&2; exit 2; }

head_rev=${2:-HEAD}
if [ $# -ge 1 ]; then
    base=$1
else
    base=$(scripts/changed-files.sh --base 2>/dev/null) || {
        echo "lint-port-commits: no base commit (fetch origin, or pass BASE); skipped" >&2
        exit 0
    }
fi
git rev-parse --verify --quiet "$base^{commit}" >/dev/null || { echo "lint-port-commits: unknown base '$base'" >&2; exit 2; }
git rev-parse --verify --quiet "$head_rev^{commit}" >/dev/null || { echo "lint-port-commits: unknown head '$head_rev'" >&2; exit 2; }

# Directory prefixes not owned by ".": the other packages, the exclusions.
owned_elsewhere=()
while IFS= read -r p; do
    [ -n "$p" ] && owned_elsewhere+=("${p%/}/")
done < <(jq -r '
    (.packages | keys[] | select(. != ".")),
    (.packages["."]["exclude-paths"] // [])[]' "$config")

shared=()
if [ -f "$shared_file" ]; then
    while IFS= read -r line; do
        line=${line%%#*}
        line=$(printf '%s' "$line" | tr -d '[:space:]')
        [ -n "$line" ] && shared+=("$line")
    done < "$shared_file"
fi

has_prefix() { # path prefix...
    local f=$1 p; shift
    for p in "$@"; do
        case "$f" in "$p"*) return 0 ;; esac
    done
    return 1
}

is_shared() { # path: exact entry or directory prefix
    local f=$1 e
    for e in ${shared[@]+"${shared[@]}"}; do
        [ "$f" = "${e%/}" ] && return 0
        case "$f" in "${e%/}/"*) return 0 ;; esac
    done
    return 1
}

is_port_scope() { # scope list such as "rs" or "rs,ts"
    local s=$1 part port
    for part in $(printf '%s' "$s" | tr ',/' '  '); do
        for port in $scopes; do
            [ "$part" = "$port" ] && return 0
        done
    done
    return 1
}

hdr_re='^([a-z]+)(\(([^)]*)\))?(!)?:'
bad=0
while IFS= read -r sha; do
    subject=$(git log -1 --format=%s "$sha")
    [[ $subject =~ $hdr_re ]] || continue
    type=${BASH_REMATCH[1]}
    scope=${BASH_REMATCH[3]}
    breaking=${BASH_REMATCH[4]}
    case "$type" in feat|fix|perf) ;; *) [ -n "$breaking" ] || continue ;; esac
    [ -n "$scope" ] || continue
    is_port_scope "$scope" || continue

    leaked=()
    while IFS= read -r f; do
        [ -n "$f" ] || continue
        has_prefix "$f" "${owned_elsewhere[@]}" && continue
        is_shared "$f" && continue
        leaked+=("$f")
    done < <(git diff-tree -r --root --no-commit-id --name-only --no-renames "$sha")

    if [ ${#leaked[@]} -gt 0 ]; then
        bad=1
        printf 'lint-port-commits: %s %s\n' "$(git rev-parse --short "$sha")" "$subject" >&2
        printf '  touches files the Go kit release owns:\n' >&2
        printf '    %s\n' "${leaked[@]}" >&2
    fi
done < <(git rev-list --no-merges --reverse "$base..$head_rev")

if [ "$bad" -ne 0 ]; then
    cat >&2 <<'MSG'

A port commit that touches a file owned by the Go package is listed in the
Go kit release notes. Keep the commit to the port's own paths and move the
rest (docs, shared lockfiles, Go-side tests) into separate commits with a
hidden type: docs(<port>), test(<port>), build(<port>). See CONTRIBUTING.md,
"Commit messages".
MSG
    exit 1
fi
echo "lint-port-commits: ok"
