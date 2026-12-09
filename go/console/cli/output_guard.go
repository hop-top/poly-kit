package cli

import (
	"fmt"
	"io"
	"os"
	"strings"
	"sync/atomic"

	"github.com/spf13/cobra"
	"hop.top/kit/go/console/cli/cmdmeta"
	"hop.top/kit/go/console/output"
)

// strictOutputEnv turns the unrendered-output guard strict, like
// Config.StrictOutput. Truthy values: 1, true, yes, on.
const strictOutputEnv = "KIT_STRICT_OUTPUT"

// Rendering is opt-in per command, so a command can accept --format json
// and still print prose. The guard reports it.
//
// When a command runs under a structured --format (anything but table,
// text, human) its stdout writer is wrapped. The output renderer
// unwraps it ([output.Rendered]) and writes to the destination
// directly, so only bytes that did not come through the renderer are
// counted. If any were, the command is named on stderr; under strict
// mode the invocation also fails USAGE (exit 2). stdout is never
// altered or buffered.
//
// Not caught: writes to os.Stdout (fmt.Println, a child process wired
// to os.Stdout) or to another command's writer (cmd.Root().OutOrStdout()),
// since those never touch the wrapped writer; output that went to a
// --output file; a format chosen only by an --output extension.
// Skipped: commands that wrote nothing, commands marked
// cmdmeta.KeyRawOutput, and cobra's help and completion commands.
// Help and version never reach RunE.

// guardWriter counts what is written to it and passes it through.
type guardWriter struct {
	w io.Writer
	n atomic.Int64
}

func (g *guardWriter) Write(p []byte) (int, error) {
	n, err := g.w.Write(p)
	g.n.Add(int64(n))
	return n, err
}

// RenderedWriter lets the output renderer write past the counter.
func (g *guardWriter) RenderedWriter() io.Writer { return g.w }

// guardedFormat reports whether format is a structured document a
// caller parses. The human-facing formats are exempt; anything else,
// including formatters an adopter registered, is guarded.
func guardedFormat(format string) bool {
	switch format {
	case "", output.Table, output.Text, output.Human:
		return false
	}
	return true
}

func (r *Root) strictOutput() bool {
	if r.Config.StrictOutput {
		return true
	}
	switch strings.ToLower(strings.TrimSpace(os.Getenv(strictOutputEnv))) {
	case "1", "true", "yes", "on":
		return true
	}
	return false
}

func (r *Root) guardFormat(cmd *cobra.Command) string {
	if r.Viper != nil {
		if f := r.Viper.GetString("format"); f != "" {
			return f
		}
	}
	return activeFormat(cmd)
}

// wrapOutputGuard returns orig wrapped by the unrendered-output guard.
// It is inert (one string comparison per run) unless the active format
// is structured.
func (r *Root) wrapOutputGuard(orig func(*cobra.Command, []string) error) func(*cobra.Command, []string) error {
	if orig == nil {
		return nil
	}
	return func(cmd *cobra.Command, args []string) error {
		format := r.guardFormat(cmd)
		if !guardedFormat(format) || cmdmeta.IsRawOutput(cmd) || isCobraBuiltin(cmd) {
			return orig(cmd, args)
		}
		prior := cmd.OutOrStdout()
		gw := &guardWriter{w: prior}
		cmd.SetOut(gw)
		defer restoreOut(cmd, prior)

		err := orig(cmd, args)
		if gw.n.Load() == 0 {
			return err
		}
		msg := fmt.Sprintf("%s: stdout carried unrendered output under --format %s "+
			"(not written through the kit output renderer)", cmd.CommandPath(), format)
		if r.strictOutput() && err == nil {
			// The envelope the RunE middleware renders is the diagnostic.
			return output.UsageError(msg)
		}
		fmt.Fprintln(cmd.ErrOrStderr(), msg)
		return err
	}
}
