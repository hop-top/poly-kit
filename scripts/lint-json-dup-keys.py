#!/usr/bin/env python3
"""lint-json-dup-keys.py -- fail when a JSON object repeats a key.

JSON parsers keep the last duplicate silently, so the first one is dead
config: a release-please package that declares `extra-files` twice never
stamps the files in the first list. json.load() hides that; this parses
with an object_pairs_hook that sees every pair.

Usage: scripts/lint-json-dup-keys.py [FILE...]
  default files: .github/release-please-config.json
                 .github/.release-please-manifest.json
Exit 0 clean, 1 duplicate key (path and key printed), 2 unreadable file
or invalid JSON.
"""
import json
import sys

DEFAULTS = [
    ".github/release-please-config.json",
    ".github/.release-please-manifest.json",
]


def check(path):
    dups = []

    def hook(pairs):
        seen = set()
        for key, _ in pairs:
            if key in seen:
                dups.append((key, [k for k, _ in pairs][:4]))
            seen.add(key)
        return dict(pairs)

    with open(path, encoding="utf-8") as fh:
        text = fh.read()
    json.loads(text, object_pairs_hook=hook)
    return dups


def main(argv):
    files = argv or DEFAULTS
    rc = 0
    for path in files:
        try:
            dups = check(path)
        except (OSError, ValueError) as err:
            print(f"lint-json-dup-keys: {path}: {err}", file=sys.stderr)
            return 2
        for key, sibs in dups:
            print(
                f"lint-json-dup-keys: {path}: duplicate key {key!r}"
                f" in object starting {sibs}",
                file=sys.stderr,
            )
            rc = 1
    return rc


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
