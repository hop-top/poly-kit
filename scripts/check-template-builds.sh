#!/usr/bin/env bash
#
# check-template-builds.sh — build a project generated from the cli-go
# template against the kit release the template pins.
#
# The template may only import kit API that exists in that release: the
# generated project resolves hop.top/kit from the module proxy, with no
# replace to this tree. `make check-template-kit-pin` holds the pin fresh;
# this holds the template compatible with it.
#
# The release PR bumps the pin to the release it is cutting, which the
# proxy does not serve until the tag is pushed. Until then there is nothing
# to resolve against and the check skips (exit 0, notice on stderr).
#
# Usage: scripts/check-template-builds.sh
# Env:   PROXY (default https://proxy.golang.org)
set -euo pipefail

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
proxy="${PROXY:-https://proxy.golang.org}"
gomod="$root/templates/cli-go/go.mod.tmpl"

pin="$(sed -n 's|^[[:space:]]*hop\.top/kit \(v[^[:space:]]*\).*|\1|p' "$gomod")"
if [ "$(printf '%s\n' "$pin" | grep -c .)" -ne 1 ]; then
  echo "check-template-builds: expected one hop.top/kit pin in $gomod, got: '$pin'" >&2
  exit 1
fi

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
  echo "check-template-builds: generated go.mod carries a replace; it must build against the pin" >&2
  exit 1
fi

export GOWORK=off GOFLAGS=-mod=mod GOMODCACHE="$gomodcache" GOPROXY="$proxy,direct"
go mod tidy
go build ./...
go vet ./...
echo "check-template-builds: generated project builds against kit $pin"
