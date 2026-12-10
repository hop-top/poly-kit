// Package kitinit — github.go wraps the `gh` CLI for repository creation
// and org branch rulesets. AccountType="none" is a no-op. Personal accounts
// pass the bare name (gh resolves to authenticated user); org accounts
// prefix with the org name. ApplyOrgRulesets is intended for org repos only;
// callers gate the invocation.
package kitinit

import (
	"context"
	_ "embed"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
)

// RepoConfig describes the gh repo-create invocation.
type RepoConfig struct {
	AccountType string // "personal" | "org" | "none"
	Owner       string // username for personal; org name for org
	Name        string
	Visibility  string // "public" | "private" | "internal"
	NoPush      bool
}

// RepoInfo summarizes the created repository.
type RepoInfo struct {
	Repo       string // "<owner>/<name>"
	URL        string // https://github.com/<owner>/<name>
	Visibility string
}

// Create runs `gh repo create` per cfg. Returns RepoInfo on success.
// AccountType="none" returns RepoInfo{}, nil (no-op).
// gh missing on PATH returns clear error with install hint.
func Create(ctx context.Context, dir string, cfg RepoConfig) (RepoInfo, error) {
	if cfg.AccountType == "none" {
		return RepoInfo{}, nil
	}
	if _, err := exec.LookPath("gh"); err != nil {
		return RepoInfo{}, fmt.Errorf("gh not found on PATH: install from https://cli.github.com")
	}

	var repoArg string
	if cfg.AccountType == "org" {
		if cfg.Owner == "" {
			return RepoInfo{}, fmt.Errorf("org account-type requires Owner (org name)")
		}
		repoArg = cfg.Owner + "/" + cfg.Name
	} else {
		// personal: bare name; gh resolves to authenticated user
		repoArg = cfg.Name
	}

	args := []string{"repo", "create", repoArg, "--" + cfg.Visibility, "--source=" + sourceArg(dir), "--remote=origin"}
	if !cfg.NoPush {
		args = append(args, "--push")
	}

	cmd := exec.CommandContext(ctx, "gh", args...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return RepoInfo{}, fmt.Errorf("gh repo create: %s: %w", strings.TrimSpace(string(out)), err)
	}

	return parseGhCreateOutput(string(out), cfg), nil
}

// sourceArg returns the value for `--source=` on `gh repo create`. When
// dir resolves to the current working directory we prefer `.` for parity
// with the documented `gh repo create --source . --push --private` flow;
// otherwise the absolute path is returned. Any error in cwd resolution
// (or in absolutising dir) falls back to the original dir so the caller
// never breaks on an inability to compare paths.
func sourceArg(dir string) string {
	cwd, err := os.Getwd()
	if err != nil {
		return dir
	}
	absDir, err := filepath.Abs(dir)
	if err != nil {
		return dir
	}
	absCwd, err := filepath.Abs(cwd)
	if err != nil {
		return dir
	}
	if absDir == absCwd {
		return "."
	}
	return dir
}

// parseGhCreateOutput extracts the repo URL from gh's output (typically
// printed on the last non-empty line). Falls back to constructing the
// "owner/name" form from cfg when the URL is absent.
func parseGhCreateOutput(out string, cfg RepoConfig) RepoInfo {
	info := RepoInfo{Visibility: cfg.Visibility}
	re := regexp.MustCompile(`https://github\.com/[\w.-]+/[\w.-]+`)
	if m := re.FindString(out); m != "" {
		info.URL = m
		parts := strings.Split(strings.TrimPrefix(m, "https://github.com/"), "/")
		if len(parts) == 2 {
			info.Repo = parts[0] + "/" + parts[1]
		}
	}
	if info.Repo == "" {
		if cfg.AccountType == "org" {
			info.Repo = cfg.Owner + "/" + cfg.Name
		} else {
			info.Repo = cfg.Name
		}
	}
	return info
}

// RepoLabel is one GitHub issue / PR label.
type RepoLabel struct {
	Name        string
	Color       string // hex, no leading '#'
	Description string
}

// CreateLabels creates (or, with --force, updates) each label on
// fullName ("<owner>/<name>"). Idempotent: an existing label is updated
// in place instead of failing.
func CreateLabels(ctx context.Context, fullName string, labels []RepoLabel) error {
	if _, err := exec.LookPath("gh"); err != nil {
		return fmt.Errorf("gh not found on PATH")
	}
	for _, l := range labels {
		args := []string{"label", "create", l.Name, "--repo", fullName, "--color", l.Color}
		if l.Description != "" {
			args = append(args, "--description", l.Description)
		}
		args = append(args, "--force")
		if out, err := exec.CommandContext(ctx, "gh", args...).CombinedOutput(); err != nil {
			return fmt.Errorf("gh label create %s: %s: %w", l.Name, strings.TrimSpace(string(out)), err)
		}
	}
	return nil
}

// SetDefaultBranch makes branch the default branch of fullName
// ("<owner>/<name>"). The branch must exist on the remote.
func SetDefaultBranch(ctx context.Context, fullName, branch string) error {
	if _, err := exec.LookPath("gh"); err != nil {
		return fmt.Errorf("gh not found on PATH")
	}
	out, err := exec.CommandContext(ctx, "gh", "repo", "edit", fullName, "--default-branch", branch).CombinedOutput()
	if err != nil {
		return fmt.Errorf("gh repo edit %s: %s: %w", fullName, strings.TrimSpace(string(out)), err)
	}
	return nil
}

//go:embed rulesets_assets/apply-org-rulesets.sh
var applyOrgRulesetsScript []byte

// ApplyOrgRulesets applies the hop-top org branch rulesets to fullName
// ("<owner>/<name>") by running the embedded apply-org-rulesets.sh,
// which fetches hop-top/.github's rulesets at a pinned ref. Policy
// lives there; kit holds none. Private repos are skipped by the script
// with a warning that carries the manual command. Script stdout and
// stderr stream to out.
func ApplyOrgRulesets(ctx context.Context, fullName string, out io.Writer) error {
	if _, err := exec.LookPath("gh"); err != nil {
		return fmt.Errorf("gh not found on PATH")
	}
	dir, err := os.MkdirTemp("", "kit-init-rulesets-*")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(dir) }()
	script := filepath.Join(dir, "apply-org-rulesets.sh")
	if err := os.WriteFile(script, applyOrgRulesetsScript, 0o755); err != nil {
		return err
	}
	cmd := exec.CommandContext(ctx, "bash", script, fullName)
	cmd.Stdout = out
	cmd.Stderr = out
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("apply org rulesets to %s: %w", fullName, err)
	}
	return nil
}
