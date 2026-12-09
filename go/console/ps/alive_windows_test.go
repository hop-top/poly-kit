//go:build windows

package ps_test

import (
	"os/exec"
	"testing"

	"github.com/stretchr/testify/require"
	"hop.top/kit/go/console/ps"
)

func TestIsAlive_Windows_RunningChild(t *testing.T) {
	cmd := exec.Command("ping", "-n", "300", "127.0.0.1")
	require.NoError(t, cmd.Start())
	t.Cleanup(func() { _ = cmd.Process.Kill(); _, _ = cmd.Process.Wait() })
	require.True(t, ps.IsAlive(cmd.Process.Pid))
}

func TestIsAlive_Windows_ExitedChild(t *testing.T) {
	cmd := exec.Command("cmd", "/c", "exit", "0")
	require.NoError(t, cmd.Run())
	require.False(t, ps.IsAlive(cmd.Process.Pid))
}
