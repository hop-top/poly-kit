#!/bin/sh
# docs-tag.sh - map the kit npm package release INSTALLED in a project to its git
# tag and print where that tag's docs live.
#
# Usage: docs-tag.sh [dir]        dir defaults to the current directory.
#
# Lookup: node_modules/@hop-top/kit found from dir upward (npm, pnpm and yarn
#         layouts), through its real path. A linked or git dependency is not a
#         release.
#
# Read the docs at the printed tag, not from a branch: they describe the
# version the project actually runs. The script writes nothing and makes no
# request of its own; it asks the ecosystem's tool about local state only.
# The URLs it prints need network access, or a checkout of the repository
# at the tag.
#
# Output on stdout, one "key: value" line each, in this order:
#   version: <release version, no leading v>
#   tag: <tag prefix><version>
#   tree: <repository>/tree/<tag>
#   docs: <repository>/tree/<tag>/<docs directory>
#   local: <directory holding the same docs on disk>   only when detect found one
#
# Exit codes (message on stderr for every non-zero exit):
#   0  printed
#   1  the package is not installed in dir
#   2  usage error, or the toolchain the lookup needs is absent
#   3  the installed version is not a release: no tag matches it

PKG=@hop-top/kit
REPO=https://github.com/hop-top/poly-kit
TAG_PREFIX=kit-ts/v
DOCS_DIR=docs

LC_ALL=C
export LC_ALL

usage() {
    echo "usage: docs-tag.sh [dir]" >&2
    exit 2
}

# fail <code> <message>
fail() {
    echo "docs-tag: $2" >&2
    exit "$1"
}

# detect: set ver (and why when it is not a release) from node_modules.
detect() {
    command -v node > /dev/null 2>&1 || fail 2 "node is not on PATH"
    out=$(
        cd "$dir" && node -e '
const fs = require("fs");
const path = require("path");
const name = process.argv[1];
for (let d = process.cwd(); ; d = path.dirname(d)) {
  const file = path.join(d, "node_modules", name, "package.json");
  if (fs.existsSync(file)) {
    const root = path.dirname(fs.realpathSync(file));
    const pkg = JSON.parse(fs.readFileSync(file, "utf8"));
    let why = "";
    if (!root.split(path.sep).includes("node_modules")) {
      why = "a linked local package";
    } else {
      try {
        const own = JSON.parse(fs.readFileSync(path.join(d, "package.json"), "utf8"));
        const spec = [own.dependencies, own.devDependencies, own.optionalDependencies]
          .map((m) => (m || {})[name]).find(Boolean) || "";
        if (/^(git|github:|gitlab:|bitbucket:|file:|link:|portal:|workspace:|https?:)|^[\w.-]+\/[\w.-]+(#.*)?$/.test(spec)) {
          why = "a non-registry dependency (" + spec + ")";
        }
      } catch (e) {
        // no project manifest beside node_modules
      }
    }
    console.log(pkg.version || "");
    console.log(why);
    process.exit(0);
  }
  if (d === path.dirname(d)) process.exit(1);
}
' "$PKG" 2> /dev/null
    ) || fail 1 "$PKG is not installed in $dir (pnpm add $PKG)"
    ver=$(printf '%s\n' "$out" | sed -n 1p)
    why=$(printf '%s\n' "$out" | sed -n 2p)
}
# end detect

case ${1-} in
-h | --help)
    echo "usage: docs-tag.sh [dir]"
    exit 0
    ;;
-*) usage ;;
esac
[ $# -le 1 ] || usage
dir=${1:-.}
[ -d "$dir" ] || fail 2 "not a directory: $dir"

ver=
why=
local_docs=
detect

ver=${ver#v}
if [ -z "$why" ]; then
    if [ -z "$ver" ]; then
        why="no version could be read"
    elif printf '%s\n' "$ver" | grep -Eq '[-.][0-9]{14}-[0-9a-f]{12}$'; then
        why="a pseudo-version ($ver), which names a commit"
    elif ! printf '%s\n' "$ver" | grep -Eq '^[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.-]+)?$'; then
        why="version $ver, which is not a release version"
    fi
fi
if [ -n "$why" ]; then
    fail 3 "$PKG in $dir is not a release ($why); no release tag matches it. Read the docs in the source it was built from, or in a checkout of the release you want."
fi

tag=$TAG_PREFIX$ver
printf 'version: %s\ntag: %s\ntree: %s/tree/%s\ndocs: %s/tree/%s/%s\n' \
    "$ver" "$tag" "$REPO" "$tag" "$REPO" "$tag" "$DOCS_DIR"
[ -z "$local_docs" ] || printf 'local: %s\n' "$local_docs"
