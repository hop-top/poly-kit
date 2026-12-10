// Tests for the new-repo branch model: a scaffolded repo starts on
// `next` (initial and default branch); `main` is created later, at the
// first stable release.
package kitinit

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDefaultReleasePleaseSettings_NextAlsoWatchesMain(t *testing.T) {
	in := Inputs{DefaultBranch: "next"}
	s := defaultReleasePleaseSettings(t.TempDir(), in)
	assert.Equal(t, []string{"next", "main"}, s.Branches,
		"the caller must already trigger on main for the first stable promotion")
	assert.Equal(t, []string{"main"},
		defaultReleasePleaseSettings(t.TempDir(), Inputs{DefaultBranch: "main"}).Branches)
}

func TestRenderWorkflowCaller_TestTriggersOnNextAndMain(t *testing.T) {
	content := renderWorkflowCaller(workflowSpec{OutFile: "test-go-caller.yml", Upstream: "ci.yml", Trigger: "test"})
	doc := parseWorkflow(t, content)
	push := doc["on"].(map[string]any)["push"].(map[string]any)
	assert.Equal(t, []any{"next", "main"}, push["branches"])
}

func TestBootstrap_OrgPush_DefaultBranchSetBetweenPushAndRulesets(t *testing.T) {
	if !builtinAvailable(t, "cli-go") {
		t.Skip("cli-go template not available")
	}
	var log []string
	gh := &recordingGitHubRunner{log: &log}
	in := rulesetInputs("db1")
	in.DefaultBranch = "next"
	t.Chdir(t.TempDir())
	deps := e2eDeps()
	deps.GitHub = gh
	deps.Git = &recordingGitRunner{log: &log}
	_, err := runBootstrap(t.Context(), deps, in)
	require.NoError(t, err)
	assert.Equal(t, []string{"acme/db1@next"}, gh.defaultBranchCalls)
	assert.Equal(t, []string{"push", "default-branch", "rulesets"}, log)
}

func TestBootstrap_NoPush_DoesNotSetDefaultBranch(t *testing.T) {
	gh := &recordingGitHubRunner{}
	in := rulesetInputs("db2")
	in.NoPush = true
	bootstrapWith(t, in, gh)
	assert.Empty(t, gh.defaultBranchCalls)
}
