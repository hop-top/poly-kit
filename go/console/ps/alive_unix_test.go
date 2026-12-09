//go:build !windows

package ps_test

import (
	"os/exec"
	"testing"

	"github.com/stretchr/testify/require"
	"hop.top/kit/go/console/ps"
)

// pid 1 is owned by another user (EPERM on signal 0) or by us (root);
// either way it is alive.
func TestIsAlive_Unix_OtherUserProcess(t *testing.T) {
	require.True(t, ps.IsAlive(1))
}

func TestIsAlive_Unix_ExitedChild(t *testing.T) {
	cmd := exec.Command("true")
	require.NoError(t, cmd.Run())
	require.False(t, ps.IsAlive(cmd.Process.Pid))
}
