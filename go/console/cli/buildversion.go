package cli

import (
	"runtime/debug"
)

// devVersion is the placeholder adopters conventionally compile in for
// builds that carry no release stamp.
const devVersion = "dev"

// BuildVersion resolves the version a CLI should report. stamped is the
// value injected with -ldflags "-X main.version=..." (or "" / "dev" when
// the build was not stamped). A real stamp always wins. Otherwise the
// module version recorded by the Go toolchain is used, which is what
// `go install <module>@<version>` produces; for local builds with VCS
// metadata it falls back to "dev+<revision>". Returns stamped (or "dev"
// when empty) when nothing better is known.
func BuildVersion(stamped string) string {
	info, ok := debug.ReadBuildInfo()
	return resolveBuildVersion(stamped, info, ok)
}

func resolveBuildVersion(stamped string, info *debug.BuildInfo, ok bool) string {
	if stamped != "" && stamped != devVersion {
		return stamped
	}
	fallback := stamped
	if fallback == "" {
		fallback = devVersion
	}
	if !ok || info == nil {
		return fallback
	}
	if v := info.Main.Version; v != "" && v != "(devel)" {
		return v
	}
	var rev string
	var dirty bool
	for _, s := range info.Settings {
		switch s.Key {
		case "vcs.revision":
			rev = s.Value
		case "vcs.modified":
			dirty = s.Value == "true"
		}
	}
	if rev == "" {
		return fallback
	}
	if len(rev) > 12 {
		rev = rev[:12]
	}
	v := devVersion + "+" + rev
	if dirty {
		v += ".dirty"
	}
	return v
}
