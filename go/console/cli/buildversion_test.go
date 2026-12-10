package cli

import (
	"runtime/debug"
	"testing"
)

func TestResolveBuildVersion(t *testing.T) {
	withMain := func(v string, settings ...debug.BuildSetting) *debug.BuildInfo {
		return &debug.BuildInfo{Main: debug.Module{Version: v}, Settings: settings}
	}
	rev := debug.BuildSetting{Key: "vcs.revision", Value: "0123456789abcdef0123"}
	dirty := debug.BuildSetting{Key: "vcs.modified", Value: "true"}

	cases := []struct {
		name    string
		stamped string
		info    *debug.BuildInfo
		ok      bool
		want    string
	}{
		{"ldflags wins over module version", "1.2.3", withMain("v9.9.9"), true, "1.2.3"},
		{"dev stamp uses module version", "dev", withMain("v0.4.0"), true, "v0.4.0"},
		{"empty stamp uses module version", "", withMain("v0.4.0"), true, "v0.4.0"},
		{"devel ignored, vcs revision", "dev", withMain("(devel)", rev), true, "dev+0123456789ab"},
		{"dirty revision", "dev", withMain("(devel)", rev, dirty), true, "dev+0123456789ab.dirty"},
		{"devel without vcs", "dev", withMain("(devel)"), true, "dev"},
		{"empty everything", "", withMain(""), true, "dev"},
		{"no build info", "dev", nil, false, "dev"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := resolveBuildVersion(tc.stamped, tc.info, tc.ok); got != tc.want {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
		})
	}
}
