package kitinit

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

// The rendered Version() resolves the stamped value through
// cli.BuildVersion at call time, so `go install ...@vX` builds report
// the module version while -X stamping keeps working.
func TestBootstrap_CLIGo_VersionUsesBuildVersion(t *testing.T) {
	target, _ := runBootstrapFor(t, "cli-go")
	b, err := os.ReadFile(filepath.Join(target, "internal", "version", "version.go"))
	require.NoError(t, err)
	src := string(b)
	require.Contains(t, src, `"hop.top/kit/go/console/cli"`)
	require.Contains(t, src, "cli.BuildVersion(ver)")
	require.Contains(t, src, `ver    = "dev"`, "var stays a plain string so -X can stamp it")
}
