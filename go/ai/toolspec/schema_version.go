package toolspec

import (
	"strconv"
	"strings"
)

// LatestSchemaVersion is the manifest schema version kit emits. Kit
// owns the manifest format: every manifest, from `<tool> spec` and
// `kit toolspec` alike, carries this label. Adopters do not declare
// one.
//
// 1.1 adds per-command fields that surface kit's command
// annotations; 1.2 adds per-flag `required` and `choices` and
// per-argument `variadic`. Each is additive over the one before, so
// a reader that ignores unknown fields reads any of them.
const LatestSchemaVersion = "1.2"

// knownSchemaVersions lists every manifest schema version kit has
// ever labeled a manifest with, oldest first. The manifest builder
// emits one layout (LatestSchemaVersion's); every older entry is a
// subset of it.
var knownSchemaVersions = []string{"1.0", "1.1", LatestSchemaVersion}

// KnownSchemaVersion reports whether s is a manifest schema version
// kit has published (exactly MAJOR.MINOR, no surrounding space).
// Conformance checks use it to reject manifests labeled with an
// adopter's own version.
func KnownSchemaVersion(s string) bool {
	if _, ok := parseSchemaVersion(s); !ok || strings.TrimSpace(s) != s {
		return false
	}
	for _, v := range knownSchemaVersions {
		if v == s {
			return true
		}
	}
	return false
}

// schemaVersion is a parsed MAJOR.MINOR pair.
type schemaVersion struct{ major, minor int }

// parseSchemaVersion accepts exactly MAJOR.MINOR, both unsigned
// decimal integers, after trimming surrounding whitespace.
func parseSchemaVersion(s string) (schemaVersion, bool) {
	majorStr, minorStr, found := strings.Cut(strings.TrimSpace(s), ".")
	if !found {
		return schemaVersion{}, false
	}
	major, ok := parseUint(majorStr)
	if !ok {
		return schemaVersion{}, false
	}
	minor, ok := parseUint(minorStr)
	if !ok {
		return schemaVersion{}, false
	}
	return schemaVersion{major, minor}, true
}

func parseUint(s string) (int, bool) {
	if s == "" || strings.TrimLeft(s, "0123456789") != "" {
		return 0, false
	}
	n, err := strconv.Atoi(s)
	return n, err == nil
}
