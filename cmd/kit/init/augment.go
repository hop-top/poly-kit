// Package kitinit — augment.go runs the augment flow described in
// docs/adopters/guides/kit-init.md#augment-tiers.
//
// Unlike bootstrap, augment operates on an existing project directory: it
// renders the requested template tier into cwd, surfacing differing files
// as .kit-suggested.<name> siblings (engine contract). It does NOT init a
// git repo, create a GitHub repo, or push — those steps are bootstrap-only.
package kitinit

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"hop.top/kit/cmd/kit/init/buswf"
	tmpl "hop.top/kit/internal/template"
)

// maxDirtyLines bounds the `git status --porcelain` excerpt embedded in
// a HopDirtyError; longer listings collapse to the first N lines.
const maxDirtyLines = 10

// runAugment renders the tier-filtered template into cwd. Existing files
// that differ become .kit-suggested.<name> siblings; identical content is
// a silent no-op (engine contract). Hooks run only outside DryRun.
func runAugment(ctx context.Context, deps Deps, in Inputs, cwd string) (Summary, error) {
	// Step 0: hop-mode guard (bare-worktree layout, in.Mode set by the
	// caller from Detect). The hop tree may carry uncommitted changes
	// from another branch — refuse to merge kit-template files into it
	// unless the user opted in via --yes/--force. The branch is
	// captured either way so the summary reports exactly which
	// branch's tree was modified.
	var hopBranch string
	if in.Mode == ModeHopAugment {
		branch, berr := gitCurrentBranch(cwd)
		if berr != nil {
			return Summary{}, fmt.Errorf("augment: current branch: %w", berr)
		}
		hopBranch = branch
		if !in.Force && !in.Yes {
			dirty, derr := gitStatusPorcelain(cwd)
			if derr != nil {
				return Summary{}, fmt.Errorf("augment: git status: %w", derr)
			}
			if dirty != "" {
				return Summary{}, NewHopDirtyError(hopBranch, truncateLines(dirty, maxDirtyLines))
			}
		}
	}

	// Step 1: name fallback. In production Gather already applies the
	// basename(cwd) → KIT_NAME chain, but tests call runAugment directly
	// with hand-built Inputs. Why: keep this as a defense-in-depth net so
	// callers who skip Gather don't trip the engine on an empty {{.name}}.
	if in.Name == "" {
		in.Name = filepath.Base(cwd)
	}

	// Step 2: module fallback from existing go.mod.
	if in.Module == "" {
		if mod, err := readGoModule(cwd); err == nil && mod != "" {
			in.Module = mod
			if in.Vars != nil {
				in.Vars["module"] = mod
			}
		}
	}

	// Step 3: resolve template + parse manifest.
	if in.Template == "" {
		in.Template = "cli-go"
	}
	src, err := deps.Registry.Resolve(ctx, in.Template)
	if err != nil {
		return Summary{}, fmt.Errorf("augment: resolve template %q: %w", in.Template, err)
	}
	manifest, err := parseManifestFS(src)
	if err != nil {
		return Summary{}, fmt.Errorf("augment: %w", err)
	}

	// Step 4: vars (Mode + Tier) layered on top of resolved Inputs.Vars.
	// Mirror Name/Module under both the lowercase and PascalCase keys so
	// templates keep parity with Gather's setVar convention. Why: cli-go
	// templates reference {{.Name}}; missing the PascalCase key here would
	// render an empty project name even though in.Name is populated.
	vars := cloneVars(in.Vars)
	vars["mode"] = "augment"
	vars["tier"] = in.Tier
	vars["name"] = in.Name
	vars["Name"] = in.Name
	if in.Module != "" {
		vars["module"] = in.Module
		vars["Module"] = in.Module
	}

	// Step 5: tiers.yaml + engine.
	tiers, err := tmpl.LoadTiers(src)
	if err != nil {
		return Summary{}, fmt.Errorf("augment: load tiers: %w", err)
	}
	engine := tmpl.NewEngineWithRules(src, cwd, vars, manifest.Files, manifest.RenderRules, tiers, in.Tier, in.Force)

	// Step 6: render (or dry-run).
	var result tmpl.Result
	if in.DryRun {
		result, err = engine.DryRun(ctx)
	} else {
		result, err = engine.Render(ctx)
	}
	if err != nil {
		return Summary{}, fmt.Errorf("augment: render: %w", err)
	}

	// Step 6b: after-PR-open hook generation (kit-init-pr-wiring.md §5, §6, §8).
	// Honors the same non-destructive semantics in augment mode:
	// differing existing → .kit-suggested sibling.
	postHookSummary, posterr := GeneratePostPROpenHook(cwd, in.WithGithookPostPROpen, in.DryRun)
	if posterr != nil {
		return Summary{}, fmt.Errorf("augment: post-pr-open hook: %w", posterr)
	}

	// Steps 7-8: side-effects skipped under --dry-run.
	if !in.DryRun {
		hookCtx := tmpl.HookContext{
			Vars:      vars,
			Mode:      "augment",
			Tier:      in.Tier,
			TargetDir: cwd,
		}
		root := resolveTemplateRoot(src)
		if err := deps.Hooks.Run(ctx, "post_render", manifest.Hooks.PostRender, root, hookCtx, deps.Output); err != nil {
			return Summary{}, fmt.Errorf("augment: post_render hook: %w", err)
		}

		// Step 8: write .kit/version. We already errored on
		// ModeAlreadyKit upstream so overwrite is fine; the explicit
		// write keeps the invariant after a successful augment.
		if err := writeKitVersion(cwd, manifest.Name); err != nil {
			return Summary{}, fmt.Errorf("augment: %w", err)
		}
	}

	// Render `.github/workflows/*-caller.yml` stubs in augment mode.
	// Step 6c: compose the built-in shared template (CI, gitignore,
	// LICENSE, contribution docs, release scripts) at the requested
	// tier. Non-destructive: differing existing files become
	// .kit-suggested siblings, same as the engine's own contract.
	sharedSum, serr := renderShared(ctx, deps, in, cwd, in.Tier, in.DryRun)
	if serr != nil {
		return Summary{}, fmt.Errorf("augment: shared: %w", serr)
	}

	// Step 6d: emit kit-managed blocks (mise.toml, devcontainer, env)
	// when the tier includes CI workflows — the scaffolded ci-<lang>
	// jobs run `mise run install` and are red without mise.toml.
	// Best-effort: failure degrades to a warning + `kit init --update`.
	var managedWarning string
	if !in.DryRun && in.Tier >= 2 {
		if merr := RunManaged(ctx, ManagedOptions{
			Cwd:   cwd,
			Name:  in.Name,
			Langs: strings.Join(in.Runtime, ","),
			// --runtime defaults to go; never shrink an existing
			// multi-language managed block to it.
			KeepExistingLangs: true,
			// Emitter chatter must never contaminate stdout: under
			// --format json the summary is the only stdout payload.
			Stdout: os.Stderr,
			Stderr: os.Stderr,
		}); merr != nil {
			managedWarning = merr.Error()
		}
	}

	// The renderer reads `.kit/generated.json` and honors the
	// .kit-suggested fallback when a tracked file diverges from the
	// recorded hash.
	var workflowActions []WorkflowAction
	if in.WithGitHubWorkflows {
		wfActions, werr := renderWorkflows(cwd, in.Runtime, in, nil)
		if werr != nil {
			return Summary{}, fmt.Errorf("augment: render github workflows: %w", werr)
		}
		workflowActions = wfActions
		if in.WithReleasePlease {
			rpActions, rerr := renderReleasePlease(cwd, in, nil)
			if rerr != nil {
				return Summary{}, fmt.Errorf("augment: render release-please caller: %w", rerr)
			}
			workflowActions = append(workflowActions, rpActions...)
			pfActions, perr := renderPreflight(cwd, in, nil)
			if perr != nil {
				return Summary{}, fmt.Errorf("augment: render release-please preflight caller: %w", perr)
			}
			workflowActions = append(workflowActions, pfActions...)
		}
	}

	// Steps 9-10: NO git.Init, NO github.Create — existing repo.

	// Existing hook is either refreshed (manifest hash matches) or
	// surfaced as a .kit-suggested sibling (user-edited). Dry-run
	// produces the same report shape without writes.
	var preprResult *PrePrResult
	if in.WithPrePrHook {
		pr, perr := GeneratePrePrHook(cwd, in.DryRun, time.Now().UTC())
		if perr != nil {
			return Summary{}, fmt.Errorf("augment: pre-pr hook: %w", perr)
		}
		preprResult = &pr
	}

	// Step 11: tlc init (best-effort). Skipped when tlc is missing or
	// when running under --dry-run.
	var tlcSkipped bool
	if !in.DryRun {
		var terr error
		tlcSkipped, terr = runTLCInit(ctx, cwd)
		if terr != nil {
			return Summary{}, fmt.Errorf("augment: %w", terr)
		}
	}

	var busPlan buswf.Plan
	if in.WithBusWorkflows {
		opts := buswf.Defaults(cwd)
		opts.DryRun = in.DryRun
		plan, err := buswf.WriteAll(opts)
		if err != nil {
			return Summary{}, fmt.Errorf("augment: bus workflows: %w", err)
		}
		busPlan = plan
	}

	summary := Summary{
		Mode:           "augment",
		Name:           in.Name,
		Target:         cwd,
		HopBranch:      hopBranch,
		Template:       in.Template,
		Result:         result,
		Shared:         &sharedSum,
		ManagedWarning: managedWarning,
		ModuleNote:     moduleNote(in),
		TLCSkipped:     tlcSkipped,
		PrePrHook:      preprResult,
		Workflows:      workflowActions,
		BusWorkflows:   busPlan.Entries,
		NextSteps:      NextSteps("augment", in.Name, nil),
	}
	applyPostHookToSummary(&summary, postHookSummary)
	return summary, nil
}

// gitStatusPorcelain returns the trimmed `git status --porcelain`
// output for dir. Empty means the tree is clean.
func gitStatusPorcelain(dir string) (string, error) {
	return runGitIn(dir, "status", "--porcelain")
}

// gitCurrentBranch returns the branch checked out in dir (empty on a
// detached HEAD).
func gitCurrentBranch(dir string) (string, error) {
	return runGitIn(dir, "branch", "--show-current")
}

// runGitIn executes git in dir with GIT_* env scrubbed — an inherited
// GIT_DIR (e.g. under a git hook) would silently retarget the command
// away from dir — and returns trimmed stdout.
func runGitIn(dir string, args ...string) (string, error) {
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	for _, kv := range os.Environ() {
		if !strings.HasPrefix(kv, "GIT_") {
			cmd.Env = append(cmd.Env, kv)
		}
	}
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("git %s: %w", strings.Join(args, " "), err)
	}
	return strings.TrimSpace(string(out)), nil
}

// truncateLines caps s at max lines, appending an elision marker with
// the count of hidden lines.
func truncateLines(s string, max int) string {
	lines := strings.Split(s, "\n")
	if len(lines) <= max {
		return s
	}
	return strings.Join(lines[:max], "\n") +
		fmt.Sprintf("\n... (%d more)", len(lines)-max)
}

// readGoModule returns the module path declared in <dir>/go.mod. Missing
// file or absent "module" line yields ("", nil) so callers can decide
// whether to fall back to other sources without treating absence as fatal.
func readGoModule(dir string) (string, error) {
	f, err := os.Open(filepath.Join(dir, "go.mod"))
	if err != nil {
		if os.IsNotExist(err) {
			return "", nil
		}
		return "", fmt.Errorf("augment: read go.mod: %w", err)
	}
	defer f.Close()

	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if !strings.HasPrefix(line, "module ") {
			continue
		}
		path := strings.TrimSpace(strings.TrimPrefix(line, "module "))
		if i := strings.Index(path, "//"); i >= 0 {
			path = strings.TrimSpace(path[:i])
		}
		path = strings.Trim(path, `"`)
		return path, nil
	}
	if err := scanner.Err(); err != nil {
		return "", fmt.Errorf("augment: scan go.mod: %w", err)
	}
	return "", nil
}

// moduleNote explains a derived module path: no go.mod supplied one, so
// the path was built from owner and name and may not match the project.
func moduleNote(in Inputs) string {
	if !in.ModuleDerived || in.Module == "" {
		return ""
	}
	return fmt.Sprintf("no go.mod found; module path %q derived from owner and name (pass --module to override)", in.Module)
}
