package kitinit

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func rulesetInputs(name string) Inputs {
	in := labelBootstrapInputs(name)
	in.NoPush = false
	return in
}

func TestBootstrap_OrgPush_AppliesOrgRulesets(t *testing.T) {
	gh := &recordingGitHubRunner{}
	bootstrapWith(t, rulesetInputs("rs1"), gh)
	assert.Equal(t, []string{"acme/rs1"}, gh.rulesetCalls)
}

func TestBootstrap_OrgNoPush_SkipsRulesets(t *testing.T) {
	gh := &recordingGitHubRunner{}
	in := rulesetInputs("rs2")
	in.NoPush = true
	bootstrapWith(t, in, gh)
	assert.Empty(t, gh.rulesetCalls)
}

func TestBootstrap_Personal_SkipsRulesets(t *testing.T) {
	gh := &recordingGitHubRunner{}
	in := rulesetInputs("rs3")
	in.AccountType = "personal"
	in.Org = ""
	bootstrapWith(t, in, gh)
	assert.Empty(t, gh.rulesetCalls)
}

func TestBootstrap_NoGitHub_SkipsRulesets(t *testing.T) {
	gh := &recordingGitHubRunner{}
	in := rulesetInputs("rs4")
	in.NoGitHub = true
	bootstrapWith(t, in, gh)
	assert.Empty(t, gh.rulesetCalls)
}

func TestBootstrap_RulesetFailure_IsNotFatal(t *testing.T) {
	gh := &recordingGitHubRunner{rulesetErr: assert.AnError}
	sum := bootstrapWith(t, rulesetInputs("rs5"), gh)
	require.Len(t, gh.rulesetCalls, 1)
	assert.NotNil(t, sum.GitHub)
}
