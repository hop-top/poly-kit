package kitinit_test

import (
	"context"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	kitinit "hop.top/kit/cmd/kit/init"
)

func setupStubGh(t *testing.T) (logPath string) {
	t.Helper()
	fixtureSrc := "testdata/stub-gh.sh"
	if _, err := os.Stat(fixtureSrc); err != nil {
		t.Fatalf("stub-gh fixture missing: %v", err)
	}
	binDir := t.TempDir()
	dst := filepath.Join(binDir, "gh")
	src, err := os.ReadFile(fixtureSrc)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(dst, src, 0o755))

	logPath = filepath.Join(t.TempDir(), "gh.log")
	t.Setenv("PATH", binDir+string(os.PathListSeparator)+"/usr/bin:/bin")
	t.Setenv("STUB_GH_LOG", logPath)
	return logPath
}

func readLog(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return string(data)
}

func TestCreate_None_NoOp(t *testing.T) {
	logPath := setupStubGh(t)
	dir := t.TempDir()
	info, err := kitinit.Create(context.Background(), dir, kitinit.RepoConfig{
		AccountType: "none",
		Name:        "foo",
	})
	require.NoError(t, err)
	assert.Equal(t, kitinit.RepoInfo{}, info)
	assert.Empty(t, readLog(t, logPath), "gh should not be invoked for AccountType=none")
}

func TestCreate_Personal_PublicArgs(t *testing.T) {
	logPath := setupStubGh(t)
	dir := t.TempDir()
	_, err := kitinit.Create(context.Background(), dir, kitinit.RepoConfig{
		AccountType: "personal",
		Name:        "mytool",
		Visibility:  "public",
	})
	require.NoError(t, err)
	log := readLog(t, logPath)
	assert.Contains(t, log, "repo create mytool --public --source="+dir+" --remote=origin --push")
}

func TestCreate_Org_InternalArgs(t *testing.T) {
	logPath := setupStubGh(t)
	dir := t.TempDir()
	_, err := kitinit.Create(context.Background(), dir, kitinit.RepoConfig{
		AccountType: "org",
		Owner:       "acme",
		Name:        "mytool",
		Visibility:  "internal",
	})
	require.NoError(t, err)
	log := readLog(t, logPath)
	assert.Contains(t, log, "repo create acme/mytool --internal --source="+dir+" --remote=origin --push")
}

func TestCreate_NoPush(t *testing.T) {
	logPath := setupStubGh(t)
	dir := t.TempDir()
	_, err := kitinit.Create(context.Background(), dir, kitinit.RepoConfig{
		AccountType: "personal",
		Name:        "mytool",
		Visibility:  "public",
		NoPush:      true,
	})
	require.NoError(t, err)
	log := readLog(t, logPath)
	assert.NotContains(t, log, "--push")
}

func TestCreate_GhMissing(t *testing.T) {
	t.Setenv("PATH", "/nonexistent")
	dir := t.TempDir()
	_, err := kitinit.Create(context.Background(), dir, kitinit.RepoConfig{
		AccountType: "personal",
		Name:        "x",
		Visibility:  "public",
	})
	require.Error(t, err)
	msg := err.Error()
	assert.Contains(t, msg, "gh not found")
	assert.Contains(t, msg, "https://cli.github.com")
}

// The embedded script must match templates/apply-org-rulesets.sh (the
// copy scaffold.sh runs); `make sync-managed-assets` refreshes it.
func TestApplyOrgRulesetsScript_MatchesTemplatesCopy(t *testing.T) {
	want, err := os.ReadFile("../../../templates/apply-org-rulesets.sh")
	require.NoError(t, err)
	got, err := os.ReadFile("rulesets_assets/apply-org-rulesets.sh")
	require.NoError(t, err)
	assert.Equal(t, string(want), string(got),
		"rulesets_assets/apply-org-rulesets.sh drifted; run make sync-managed-assets")
}

// A private repo is skipped by the script with the manual command; no
// ruleset write happens and the call succeeds.
func TestApplyOrgRulesets_PrivateRepoSkipped(t *testing.T) {
	for _, tool := range []string{"jq", "tar"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skipf("%s not available", tool)
		}
	}
	logPath := setupStubGh(t)
	t.Setenv("STUB_GH_OUT", "true")
	var out strings.Builder
	err := kitinit.ApplyOrgRulesets(context.Background(), "foo/bar", &out)
	require.NoError(t, err)
	log := readLog(t, logPath)
	assert.Contains(t, log, "api repos/foo/bar --jq .private")
	assert.NotContains(t, log, "tarball")
	assert.NotContains(t, log, "-X")
	assert.Contains(t, out.String(), "private; branch rulesets skipped")
	assert.Contains(t, out.String(), "apply-rulesets.sh foo/bar")
}

func TestApplyOrgRulesets_GhMissing(t *testing.T) {
	t.Setenv("PATH", "/nonexistent")
	err := kitinit.ApplyOrgRulesets(context.Background(), "foo/bar", io.Discard)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "gh not found")
}

func TestCreate_ParsesURL(t *testing.T) {
	setupStubGh(t)
	t.Setenv("STUB_GH_OUT", "https://github.com/owner/repo")
	dir := t.TempDir()
	info, err := kitinit.Create(context.Background(), dir, kitinit.RepoConfig{
		AccountType: "personal",
		Name:        "repo",
		Visibility:  "public",
	})
	require.NoError(t, err)
	assert.Equal(t, "https://github.com/owner/repo", info.URL)
}

// TestCreate_SourceArg covers the cwd-vs-non-cwd branching of `--source`:
// when the target dir is the current working directory we want `--source=.`
// (parity with `gh repo create --source . --push --private`); otherwise we
// pass the absolute path through unchanged.
func TestCreate_SourceArg(t *testing.T) {
	cases := []struct {
		name      string
		setupDir  func(t *testing.T) string // returns dir passed to Create
		chdirToIt bool                      // whether to t.Chdir(dir) first
		wantArg   func(dir string) string   // expected --source=<value>
	}{
		{
			name: "dir_equals_cwd_uses_dot",
			setupDir: func(t *testing.T) string {
				return t.TempDir()
			},
			chdirToIt: true,
			wantArg: func(_ string) string {
				return "--source=."
			},
		},
		{
			name: "dir_differs_from_cwd_uses_absolute",
			setupDir: func(t *testing.T) string {
				return t.TempDir()
			},
			chdirToIt: false,
			wantArg: func(dir string) string {
				return "--source=" + dir
			},
		},
		{
			name: "relative_dir_resolving_to_cwd_uses_dot",
			setupDir: func(t *testing.T) string {
				// Caller passes "." (relative) while cwd is a temp dir.
				t.Chdir(t.TempDir())
				return "."
			},
			chdirToIt: false, // already chdir'd above
			wantArg: func(_ string) string {
				return "--source=."
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			logPath := setupStubGh(t)
			dir := tc.setupDir(t)
			if tc.chdirToIt {
				t.Chdir(dir)
			}
			_, err := kitinit.Create(context.Background(), dir, kitinit.RepoConfig{
				AccountType: "personal",
				Name:        "mytool",
				Visibility:  "private",
			})
			require.NoError(t, err)
			assert.Contains(t, readLog(t, logPath), tc.wantArg(dir))
		})
	}
}

func TestCreateLabels_ForceCreatesEachLabel(t *testing.T) {
	logPath := setupStubGh(t)
	err := kitinit.CreateLabels(context.Background(), "acme/demo", []kitinit.RepoLabel{
		{Name: "status:release-pending", Color: "ededed", Description: "Release PR awaiting merge"},
		{Name: "status:release-tagged", Color: "ededed", Description: "Release tagged"},
	})
	require.NoError(t, err)
	lines := strings.Split(strings.TrimSpace(readLog(t, logPath)), "\n")
	require.Len(t, lines, 2)
	// --force: update-or-create, so an existing label never fails.
	assert.Equal(t, "label create status:release-pending --repo acme/demo --color ededed --description Release PR awaiting merge --force", lines[0])
	assert.Equal(t, "label create status:release-tagged --repo acme/demo --color ededed --description Release tagged --force", lines[1])
}

func TestCreateLabels_GhFailureSurfaces(t *testing.T) {
	setupStubGh(t)
	t.Setenv("STUB_GH_FAIL", "1")
	err := kitinit.CreateLabels(context.Background(), "acme/demo", []kitinit.RepoLabel{{Name: "x", Color: "ededed"}})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "x")
}
