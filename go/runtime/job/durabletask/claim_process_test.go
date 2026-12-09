package durabletask_test

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"hop.top/kit/go/runtime/job"
	"hop.top/kit/go/runtime/job/durabletask"
)

const (
	envClaimDB    = "DURABLETASK_CLAIM_DB"
	envClaimGate  = "DURABLETASK_CLAIM_GATE"
	envClaimWho   = "DURABLETASK_CLAIM_WORKER"
	claimMarker   = "CLAIMED "
	claimProcs    = 6
	claimJobCount = 40
)

// TestClaimHelperProcess is the child side of
// TestClaimAcrossProcesses; it does nothing in a normal run.
func TestClaimHelperProcess(t *testing.T) {
	dbPath := os.Getenv(envClaimDB)
	if dbPath == "" {
		t.Skip("helper process only")
	}
	// Spin on the gate so every child starts claiming together.
	gate := os.Getenv(envClaimGate)
	for {
		if _, err := os.Stat(gate); err == nil {
			break
		}
		time.Sleep(time.Millisecond)
	}
	e, err := durabletask.New(dbPath)
	require.NoError(t, err)
	defer e.Close()

	for {
		j, err := e.Claim(context.Background(), "q", os.Getenv(envClaimWho))
		require.NoError(t, err)
		if j == nil {
			return
		}
		fmt.Println(claimMarker + j.ID)
	}
}

// Several processes claim from one database file. Every job must be
// handed to exactly one of them.
func TestClaimAcrossProcesses(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "jobs.db")
	gate := filepath.Join(dir, "go")

	e, err := durabletask.New(dbPath)
	require.NoError(t, err)
	want := map[string]bool{}
	for range claimJobCount {
		id, err := e.Enqueue(context.Background(),
			job.EnqueueOpts{Queue: "q", Type: "t"})
		require.NoError(t, err)
		want[id] = true
	}
	require.NoError(t, e.Close())

	type child struct {
		cmd *exec.Cmd
		out *bytes.Buffer
	}
	var kids []child
	for i := range claimProcs {
		cmd := exec.Command(os.Args[0],
			"-test.run=^TestClaimHelperProcess$", "-test.v")
		cmd.Env = append(os.Environ(),
			envClaimDB+"="+dbPath,
			envClaimGate+"="+gate,
			fmt.Sprintf("%s=w%d", envClaimWho, i),
		)
		out := &bytes.Buffer{}
		cmd.Stdout, cmd.Stderr = out, out
		require.NoError(t, cmd.Start())
		kids = append(kids, child{cmd, out})
	}
	require.NoError(t, os.WriteFile(gate, nil, 0o600))

	got := map[string]int{}
	for _, k := range kids {
		require.NoError(t, k.cmd.Wait(), k.out.String())
		sc := bufio.NewScanner(k.out)
		for sc.Scan() {
			if id, ok := strings.CutPrefix(sc.Text(), claimMarker); ok {
				got[id]++
			}
		}
	}

	for id, n := range got {
		require.Equal(t, 1, n, "job %s claimed by %d processes", id, n)
		require.True(t, want[id], "unknown job %s", id)
	}
	require.Len(t, got, claimJobCount, "every job claimed exactly once")

	e, err = durabletask.New(dbPath)
	require.NoError(t, err)
	defer e.Close()
	for id := range want {
		j, err := e.Get(context.Background(), id)
		require.NoError(t, err)
		require.Equal(t, 1, j.Attempts, "job %s attempts", id)
	}
}
