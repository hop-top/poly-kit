package upgrade

import (
	"context"
	"fmt"
	"io"
	"os"

	"github.com/spf13/cobra"
	"github.com/spf13/viper"

	kitcli "hop.top/kit/go/console/cli"
	"hop.top/kit/go/console/output"
)

// Upgrade actions reported in [CLIResult.Action].
const (
	ActionUpToDate  = "up_to_date"
	ActionSkipped   = "skipped"
	ActionSnoozed   = "snoozed"
	ActionInstalled = "installed"
)

// CLIResult is the machine-readable outcome of an upgrade run. Render it
// through output.Dispatch so --format json|yaml yield one document.
type CLIResult struct {
	Current         string `json:"current" yaml:"current"`
	Latest          string `json:"latest" yaml:"latest"`
	UpdateAvailable bool   `json:"update_available" yaml:"update_available"`
	Notes           string `json:"notes,omitempty" yaml:"notes,omitempty"`
	URL             string `json:"url,omitempty" yaml:"url,omitempty"`
	// Action is one of ActionUpToDate, ActionSkipped, ActionSnoozed,
	// ActionInstalled.
	Action string `json:"action" yaml:"action"`
}

// CLIOptions configure the interactive CLI upgrade check.
type CLIOptions struct {
	AutoUpgrade bool
	Quiet       bool
	Out         io.Writer
	// In supplies the y/N/snooze answer; defaults to os.Stdin.
	In io.Reader
	// NonInteractive never prompts: without AutoUpgrade an available
	// update is reported as skipped.
	NonInteractive bool
}

// RunCLI checks for updates and optionally upgrades, printing human-readable
// messages to opts.Out (default stderr).
func RunCLI(ctx context.Context, c *Checker, opts CLIOptions) error {
	out := opts.Out
	if out == nil {
		out = os.Stderr
	}
	_, err := run(ctx, c, opts, out, true)
	return err
}

// Run performs the same check and optional install as RunCLI but prints
// nothing and returns the outcome. It never prompts: an available update
// is installed only when opts.AutoUpgrade is set, else reported skipped.
func Run(ctx context.Context, c *Checker, opts CLIOptions) (*CLIResult, error) {
	opts.NonInteractive = true
	return run(ctx, c, opts, io.Discard, false)
}

// RenderCLI runs the upgrade command for cmd. Under --format json|yaml it
// never prompts or prints prose and renders a [CLIResult] through
// output.Dispatch; for table/text it keeps the prose flow of RunCLI on
// stderr. Errors are returned for kit's error envelope.
func RenderCLI(cmd *cobra.Command, v *viper.Viper, c *Checker, opts CLIOptions) error {
	switch kitcli.ActiveFormat(cmd, v) {
	case output.JSON, output.YAML:
		res, err := Run(cmd.Context(), c, opts)
		if err != nil {
			return err
		}
		return output.Dispatch(cmd, v, res)
	}
	if opts.Out == nil {
		opts.Out = cmd.ErrOrStderr()
	}
	return RunCLI(cmd.Context(), c, opts)
}

func run(ctx context.Context, c *Checker, opts CLIOptions, out io.Writer, prose bool) (*CLIResult, error) {
	r := c.Check(ctx)
	if r.Err != nil {
		return nil, fmt.Errorf("upgrade check: %w", r.Err)
	}
	res := &CLIResult{
		Current: r.Current, Latest: r.Latest, UpdateAvailable: r.UpdateAvail,
		Notes: r.Notes, URL: r.URL, Action: ActionUpToDate,
	}

	if !r.UpdateAvail {
		if prose && !opts.Quiet {
			fmt.Fprintf(out, "%s is up to date (%s)\n", c.cfg.BinaryName, r.Current)
		}
		return res, nil
	}

	fmt.Fprintf(out, "Update available: %s → %s\n", r.Current, r.Latest)
	if r.Notes != "" {
		fmt.Fprintln(out, r.Notes)
	}

	install := func() error {
		fmt.Fprintf(out, "Installing %s %s…\n", c.cfg.BinaryName, r.Latest)
		if err := c.Upgrade(ctx); err != nil {
			return err
		}
		res.Action = ActionInstalled
		fmt.Fprintf(out, "Upgraded to %s. Restart to use the new version.\n", r.Latest)
		return nil
	}

	if opts.AutoUpgrade {
		if err := install(); err != nil {
			return nil, err
		}
		return res, nil
	}
	if opts.NonInteractive {
		res.Action = ActionSkipped
		fmt.Fprintln(out, "Skipped.")
		return res, nil
	}

	fmt.Fprintf(out, "Upgrade now? [y/N/snooze]: ")
	in := opts.In
	if in == nil {
		in = os.Stdin
	}
	var ans string
	if _, err := fmt.Fscan(in, &ans); err != nil {
		ans = "n"
	}
	switch ans {
	case "y", "Y", "yes":
		if err := install(); err != nil {
			return nil, err
		}
	case "snooze", "s":
		if err := c.Snooze(); err != nil {
			return nil, err
		}
		res.Action = ActionSnoozed
		fmt.Fprintf(out, "Snoozed for %s.\n", c.cfg.SnoozeDuration)
	default:
		res.Action = ActionSkipped
		fmt.Fprintln(out, "Skipped.")
	}
	return res, nil
}

// NotifyIfAvailable prints a one-liner banner when an update is available and
// the user has not snoozed. Uses a single Check call to avoid redundant
// network requests.
func NotifyIfAvailable(ctx context.Context, c *Checker, out io.Writer) {
	if out == nil {
		out = os.Stderr
	}
	r := c.Check(ctx)
	if r.Err != nil || !r.UpdateAvail {
		return
	}
	snoozed, _ := isSnoozed(c.cfg.StateDir, c.cfg.BinaryName)
	if snoozed {
		return
	}
	fmt.Fprintf(out, "[%s] update available: %s → %s  (run `%s upgrade` to install)\n",
		c.cfg.BinaryName, r.Current, r.Latest, c.cfg.BinaryName)
}
