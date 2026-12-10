package kitinit_test

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	kitinit "hop.top/kit/cmd/kit/init"
	tmpl "hop.top/kit/internal/template"
)

func TestInit_EmptyBranchStartsOnNext(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not on PATH")
	}
	dir := t.TempDir()
	_, err := kitinit.Init(context.Background(), dir, false, "", true)
	require.NoError(t, err)
	head, err := os.ReadFile(filepath.Join(dir, ".git", "HEAD"))
	require.NoError(t, err)
	assert.Contains(t, string(head), "refs/heads/next")
}

func TestGather_DefaultBranchIsNext(t *testing.T) {
	clearKitEnv(t)
	isolateGit(t, "", "")
	in, err := kitinit.Gather(context.Background(), nil, nil, tmpl.Manifest{}, kitinit.Defaults{}, nil)
	require.NoError(t, err)
	assert.Equal(t, "next", in.DefaultBranch)
}
