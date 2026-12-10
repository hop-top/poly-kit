#!/usr/bin/env bash
#
# check-template-builds.sh — build a project generated from the cli-go
# template, in one of two modes.
#
#   --source (default)  against this tree's own kit source: the generated
#                       go.mod gets `replace hop.top/kit => <repo root>`,
#                       as the cmd/kit/init e2e tests do.
#   --pin               against the kit release the template pins, resolved
#                       from the module proxy with no replace.
#
# Why two modes. A kit release PR bumps the template's pin to the release
# it cuts (release-please extra-files: templates/cli-go/ and its
# internal/template/builtins/ copy), so a released kit vX always embeds a
# template pinned to vX and consistent with it. The pin lags the source
# only on the development branch between releases, so a template change
# that uses new kit API cannot build against the old pin there. Every
# change is therefore checked in --source mode: the template must build
# against the kit it ships with. --pin runs where the pin is meaningful:
# on the kit release PR (port release PRs keep the old pin) and after the
# release is published (the publish
# workflow), where it proves the published tag builds from the proxy.
#
# --pin skips (exit 0, notice on stderr) while the pin is a release the
# proxy does not serve yet, as on the release PR before its tag is pushed.
#
# `make check-template-kit-pin` holds the pin fresh; this holds the
# template compatible with the kit it ships with.
#
# Usage: scripts/check-template-builds.sh [--source | --pin]
# Env:   PROXY (default https://proxy.golang.org)
set -euo pipefail

mode=source
case "${1:-}" in
  "" | --source) mode=source ;;
  --pin) mode=pin ;;
  *)
    echo "usage: check-template-builds.sh [--source | --pin]" >&2
    exit 2 ;;
esac

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
proxy="${PROXY:-https://proxy.golang.org}"
gomod="$root/templates/cli-go/go.mod.tmpl"

pin="$(sed -n 's|^[[:space:]]*hop\.top/kit \(v[^[:space:]]*\).*|\1|p' "$gomod")"
if [ "$(printf '%s\n' "$pin" | grep -c .)" -ne 1 ]; then
  echo "check-template-builds: expected one hop.top/kit pin in $gomod, got: '$pin'" >&2
  exit 1
fi

if [ "$mode" = pin ]; then
  code="$(curl -s -o /dev/null -w '%{http_code}' "$proxy/hop.top/kit/@v/$pin.info")"
  case "$code" in
    200) ;;
    404 | 410)
      echo "check-template-builds: skip: kit $pin is not on $proxy yet (release in flight)" >&2
      exit 0 ;;
    *)
      echo "check-template-builds: $proxy answered $code for kit $pin" >&2
      exit 1 ;;
  esac
fi

tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT

(cd "$root" && go build -o "$tmp/kit" ./cmd/kit)

# Isolated config, data and cache dirs; the module cache is the caller's.
# The isolated HOME has no git identity, so init's initial commit gets one
# from the environment.
# init bootstraps a tlc store when tlc is on PATH; CI has none, so run
# without it.
path=""
IFS=: read -ra dirs <<<"$PATH"
for d in "${dirs[@]}"; do
  [ -x "$d/tlc" ] || path="${path:+$path:}$d"
done
mkdir -p "$tmp/home" "$tmp/out"
gomodcache="$(go env GOMODCACHE)"
(
  cd "$tmp/out"
  PATH="$path" HOME="$tmp/home" XDG_CONFIG_HOME="$tmp/home/.config" \
    XDG_DATA_HOME="$tmp/home/.data" XDG_CACHE_HOME="$tmp/home/.cache" \
    GIT_AUTHOR_NAME=CI GIT_AUTHOR_EMAIL=ci@example.com \
    GIT_COMMITTER_NAME=CI GIT_COMMITTER_EMAIL=ci@example.com \
    "$tmp/kit" init demo --from "$root/templates/cli-go" --yes --no-github --no-push --hop=false \
      --runtime go --module example.com/demo --description demo \
      --author "CI" --email ci@example.com --account-type none >/dev/null
)

cd "$tmp/out/demo"
if grep -q '^[[:space:]]*replace\b' go.mod; then
  echo "check-template-builds: generated go.mod carries a replace; the template must not ship one" >&2
  exit 1
fi
if [ "$mode" = source ]; then
  go mod edit -replace "hop.top/kit=$root"
fi

export GOWORK=off GOFLAGS=-mod=mod GOMODCACHE="$gomodcache" GOPROXY="$proxy,direct"
go mod tidy
go build ./...
go vet ./...
if [ "$mode" = source ]; then
  echo "check-template-builds: generated project builds against the kit source in $root"
else
  echo "check-template-builds: generated project builds against kit $pin"
fi
