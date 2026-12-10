// Shared test doubles for white-box tests in package kitinit.
// Recording runners satisfy HookRunner / GitRunner / GitHubRunner; capture
// invocation arguments without shelling out. Single source replaces the
// per-file stubHookRunner / noopHookRunner / stubGitRunner / stubGitHubRunner
// duplicates that bootstrap_test.go and augment_test.go used to carry.
package kitinit

import (
	"context"
	"io"

	tmpl "hop.top/kit/internal/template"
)

// hookCall captures one HookRunner.Run invocation.
type hookCall struct {
	phase   string
	scripts []string
}

// recordingHookRunner satisfies HookRunner; records phase + scripts; never errors.
type recordingHookRunner struct {
	calls []hookCall
}

func (r *recordingHookRunner) Run(_ context.Context, phase string, scripts []string,
	_ string, _ tmpl.HookContext, _ io.Writer,
) error {
	r.calls = append(r.calls, hookCall{phase: phase, scripts: scripts})
	return nil
}

// recordingGitRunner satisfies GitRunner; records call dirs; never invokes real git.
type recordingGitRunner struct {
	initCalls   []string
	commitCalls []string
	pushCalls   []string
	log         *[]string // shared call-order log; nil = off
}

func (r *recordingGitRunner) Init(_ context.Context, dir string, _ bool, _ string, _ bool) (GitInitOutcome, error) {
	r.initCalls = append(r.initCalls, dir)
	return GitInitOutcome{}, nil
}

func (r *recordingGitRunner) InitialCommit(_ context.Context, dir, _ string) error {
	r.commitCalls = append(r.commitCalls, dir)
	return nil
}

func (r *recordingGitRunner) Push(_ context.Context, dir string) error {
	r.pushCalls = append(r.pushCalls, dir)
	if r.log != nil {
		*r.log = append(*r.log, "push")
	}
	return nil
}

// recordingGitHubRunner satisfies GitHubRunner; records calls; returns synthetic
// info; never shells out.
type recordingGitHubRunner struct {
	createCalls  []RepoConfig
	rulesetCalls []string
	rulesetErr   error
	labelCalls   []labelCall
	labelErr     error

	defaultBranchCalls []string
	log                *[]string // shared call-order log; nil = off
}

type labelCall struct {
	repo   string
	labels []RepoLabel
}

func (r *recordingGitHubRunner) CreateLabels(_ context.Context, fullName string, labels []RepoLabel) error {
	r.labelCalls = append(r.labelCalls, labelCall{repo: fullName, labels: labels})
	return r.labelErr
}

func (r *recordingGitHubRunner) Create(_ context.Context, _ string, cfg RepoConfig) (RepoInfo, error) {
	r.createCalls = append(r.createCalls, cfg)
	return RepoInfo{
		Repo:       cfg.Owner + "/" + cfg.Name,
		URL:        "https://github.com/" + cfg.Owner + "/" + cfg.Name,
		Visibility: cfg.Visibility,
	}, nil
}

func (r *recordingGitHubRunner) ApplyOrgRulesets(_ context.Context, fullName string, _ io.Writer) error {
	r.rulesetCalls = append(r.rulesetCalls, fullName)
	if r.log != nil {
		*r.log = append(*r.log, "rulesets")
	}
	return r.rulesetErr
}

func (r *recordingGitHubRunner) SetDefaultBranch(_ context.Context, fullName, branch string) error {
	r.defaultBranchCalls = append(r.defaultBranchCalls, fullName+"@"+branch)
	if r.log != nil {
		*r.log = append(*r.log, "default-branch")
	}
	return nil
}
