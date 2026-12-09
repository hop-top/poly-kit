package cli

import (
	"errors"
	"io"

	"github.com/hop-top/fang/v2"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
	"hop.top/kit/go/console/output"
)

// asCLIError is the conversion interface used by the RunE middleware.
// Adopter-defined typed errors implement this for full control over the
// rendered Code / ExitCode / Cause / SuggestedFix.
type asCLIError interface {
	AsCLIError() *output.Error
}

// toCLIError converts err to an *output.Error: typed errors implementing AsCLIError() pass through; bare
// errors are wrapped with CodeGeneric / ExitCode 1. Either way the
// originating error is retained so errors.Is keeps matching sentinels
// across the conversion.
func toCLIError(err error) *output.Error {
	if err == nil {
		return nil
	}
	var ce asCLIError
	if errors.As(err, &ce) {
		if out := ce.AsCLIError(); out != nil {
			// The adopter owns every rendered field; reattach err so the
			// conversion doesn't sever errors.Is. Sentinel-bearing types
			// (e.g. conformance.UsageError) document that identity holds,
			// and that promise has to survive the envelope too.
			out = out.Retaining(err)
			if out.Transience == "" {
				// Unset (not adopter-chosen) transience defaults from
				// the code so passthrough envelopes predating the field
				// still classify on the wire. WithTransience copies, so
				// shared package-level envelopes stay untouched.
				out = out.WithTransience(output.TransienceForCode(out.Code))
			}
			return out
		}
	}
	// WrapError retains err so errors.Is still matches sentinels after the
	// middleware converts a handler failure into the envelope.
	return output.WrapError(err, output.CodeGeneric, 1)
}

// activeFormat returns the --format value visible to cmd. Empty when the
// flag isn't registered (e.g. Disable.Format = true).
func activeFormat(cmd *cobra.Command) string {
	for c := cmd; c != nil; c = c.Parent() {
		if pf := c.PersistentFlags().Lookup("format"); pf != nil {
			return pf.Value.String()
		}
		if pf := c.Flags().Lookup("format"); pf != nil {
			return pf.Value.String()
		}
	}
	return ""
}

// isMachineFormat reports whether format produces a structured document
// that a caller parses rather than reads. Under these formats stderr
// must carry exactly one envelope and nothing else, so human-only
// affordances (previews, prompts, banners) have to be suppressed or
// folded into the envelope.
func isMachineFormat(format string) bool {
	return format == output.JSON || format == output.YAML
}

// wrapRunE returns a RunE that runs orig and, on error, materializes an
// *output.Error envelope and writes it to cmd's stderr. The original
// error is returned so cobra/fang still see a non-nil error and the
// process exits non-zero.
func wrapRunE(orig func(*cobra.Command, []string) error) func(*cobra.Command, []string) error {
	if orig == nil {
		return nil
	}
	return func(cmd *cobra.Command, args []string) error {
		err := orig(cmd, args)
		if err == nil {
			return nil
		}
		ce := toCLIError(err)
		format := activeFormat(cmd)
		// Errors go to stderr regardless of format. Data still goes
		// to stdout.
		_ = output.RenderError(cmd.ErrOrStderr(), format, ce)
		// Silence cobra/fang's own error printer so we don't double-render.
		cmd.SilenceErrors = true
		cmd.SilenceUsage = true
		// Preserve sentinel-bearing wrappers (e.g. flagValidationError)
		// so outer middleware can still match via errors.Is. The render
		// already used toCLIError to extract the envelope.
		if errors.Is(err, errFlagValidation) {
			return markRendered(err)
		}
		return markRendered(ce)
	}
}

// WrapRunE walks cmd's subtree and wraps every leaf RunE with kit's
// RunE middleware chain (outer-to-inner):
//
//  1. Policy enforcement. Runs the --confirm matrix, prompts on
//     destructive commands when needed, gates against the loaded
//     --policy, and accounts the --max-ops budget after success.
//  2. Idempotency replay (when r.IdemStore is non-nil and the
//     command is conditional-idempotent + write/destructive). Hits
//     replay recorded output; misses tee stdout into the store.
//  3. Error envelope rendering. Errors are rendered to stderr as
//     output.Error.
//
// Calling WrapRunE more than once is a no-op for already-wrapped
// commands (the wrapper is idempotent — marked by an annotation). Each
// call also clears the context cobra copied onto every subcommand
// during a previous execution, so a Root executed again runs its
// leaves under the new call's context (see resetSubcommandContexts).
//
// The middleware behavior:
//   - If RunE returns nil, nothing is written to stderr.
//   - If RunE returns an error implementing AsCLIError(), the returned
//     envelope is rendered as-is; the originating error is reattached so
//     errors.Is still matches sentinels, without altering any rendered field.
//   - Otherwise, the error is wrapped with Code=CodeGeneric, ExitCode=1.
//   - In JSON/YAML mode the envelope is rendered structurally; in
//     table/plaintext mode it's rendered as "Code: Message\nFix: ...".
//   - Policy refusals come back as UNAUTHORIZED (exit 5) or
//     RATE_LIMITED (exit 64).
//   - Cobra's own validation of the invocation — positional arity,
//     unknown or malformed flags, required flags, flag groups — is
//     USAGE (exit 2). Those errors are raised before RunE, so they
//     are classified at cobra's seams (see installUsageClassification)
//     rather than in the RunE chain.
func (r *Root) WrapRunE() {
	// Auto-apply idempotency defaults so the conditional-idempotent
	// flag installer sees adopter intent. Validate would do this
	// itself when EnforceValidate=true; do it here too so flag
	// auto-registration works in the common opt-out case.
	applyDefaultIdempotency(r.Cmd)
	installIdempotencyKeyFlag(r.Cmd)
	installConfirmTokenFlag(r.Cmd)
	r.installUsageClassification()
	resetSubcommandContexts(r.Cmd)
	r.wrapRunESubtree(r.Cmd)
}

// resetSubcommandContexts clears the context cobra copied onto every
// subcommand during a previous execution of root.
//
// Cobra copies the root's context onto the command it dispatches only
// when that command has none, so a subcommand executed once keeps its
// first context for the life of the tree: a Root executed again runs
// its leaves under the previous call's context, not the new one. For a
// long-running command such as `serve` that is a run that stops at once
// when the old context is already canceled, or one that never observes
// the new cancellation when it is not. Kit's own pre-run hooks derive
// the leaf context from whatever is there, so they compound the
// staleness rather than repair it.
//
// Called from WrapRunE, which Execute runs before every dispatch, so
// each execution starts from the root's context as cobra intends. The
// root itself is left alone: ExecuteContext sets it.
func resetSubcommandContexts(root *cobra.Command) {
	walk(root, func(cmd *cobra.Command) {
		if cmd != root {
			cmd.SetContext(nil) //nolint:staticcheck // nil is cobra's "copy the root's context at dispatch" state
		}
	})
}

const wrappedAnnotation = "kit.cli.runE.wrapped"

func (r *Root) wrapRunESubtree(cmd *cobra.Command) {
	if cmd == nil {
		return
	}
	if cmd.Annotations == nil || cmd.Annotations[wrappedAnnotation] != "true" {
		r.liftRunToRunE(cmd)
		if cmd.RunE != nil {
			// Innermost (adopter) → flag-validator → error-render →
			// idempotency → deprecation-warn → policy. Flag
			// validators sit inside error-render so their
			// *output.Error returns route through RenderError and
			// honor --format. Validators run AFTER policy/idempotency
			// only because we want the error envelope to wrap them;
			// in practice a flag-shape rejection short-circuits before
			// any meaningful adopter work runs.
			adopter := r.wrapOutputGuard(wrapFlagValidatorRunE(cmd.RunE, r.flagValidators))
			inner := wrapIdempotencyRunE(wrapRunE(adopter), r.IdemStore)
			inner = wrapDeprecationRunE(inner)
			cmd.RunE = r.wrapPolicyRunE(cmd, inner)
			cmd.PreRunE = r.wrapPreRunUsage(cmd)
			if cmd.Annotations == nil {
				cmd.Annotations = make(map[string]string)
			}
			cmd.Annotations[wrappedAnnotation] = "true"
		}
	}
	r.guardUserHooks(cmd)
	for _, c := range cmd.Commands() {
		r.wrapRunESubtree(c)
	}
}

// Cobra validates an invocation before it reaches RunE: pflag's parse
// errors are handed to the command's FlagErrorFunc, the Args validator
// checks positional arity, and required flags and flag groups are
// checked between PreRun and RunE. All of them leave cobra as errors
// the RunE chain never sees, so without classification they reach
// Execute bare and every surface reads them as GENERIC (exit 1).
//
// They are the caller's mistake, which the taxonomy names USAGE (exit
// 2), so kit hooks each seam and classifies there. No message matching
// is involved: pflag's errors are typed, and an error returned by an
// Args validator or by cobra's own ValidateRequiredFlags and
// ValidateFlagGroups is a validation failure by construction. The
// originating error is retained, so errors.As still reaches the pflag
// type for a caller that wants the offending flag.
const (
	usageFlagHookAnnotation = "kit.cli.usage.flagErrorFunc"
	usageArgsHookAnnotation = "kit.cli.usage.args"
)

// installUsageClassification hooks the FlagErrorFunc on the root and
// wraps the Args validator of every command in the tree. Idempotent:
// each hook is recorded in an annotation and installed once.
//
// A FlagErrorFunc the adopter installed still runs first; kit
// classifies whatever it returns bare. A command whose Args is nil is
// left alone: cobra's ArbitraryArgs never fails, and a nil Args is
// also what makes cobra's Find fall back to its legacy unknown-command
// check, which a wrapper would suppress.
//
// The hook is a three-stage chain over one seam, innermost first:
//
//  1. prev — the adopter's own FlagErrorFunc, or cobra's default.
//  2. flagParseError — recognizes pflag's typed parse errors and
//     enriches them into a USAGE envelope carrying the flag-name
//     suggestion or the flag's legal value set. Anything it does not
//     recognize passes through unchanged. See errcorrect.go.
//  3. usageError — classifies whatever is still bare as USAGE, then
//     writes the envelope, whatever its origin, to stderr and marks it
//     rendered. Stage 3 is the single writer for this seam on every
//     driver, fang or not; see usageError.
//
// Chained rather than installed separately: cobra resolves one
// FlagErrorFunc per invocation, so a second install would shadow this
// one, and two installs that each render would double the stderr this
// seam exists to keep single.
func (r *Root) installUsageClassification() {
	root := r.Cmd
	if root.Annotations == nil || root.Annotations[usageFlagHookAnnotation] != "true" {
		prev := root.FlagErrorFunc()
		// The kit-owned plumbing flags that leaf --help advertises. The
		// suggester needs them so a typo of --dry-run is corrected
		// rather than answered with a help pointer to the very page
		// that lists it.
		hiddenDefault := r.hiddenDefaultFlagSet()
		root.SetFlagErrorFunc(func(cmd *cobra.Command, err error) error {
			// Stage 0: record a rewrite when cli.autocorrect asked for
			// one. Reads the bare pflag error ahead of the enricher.
			// See autocorrect_capture.go.
			bare := prev(cmd, err)
			if r.captureCorrection(cmd, bare) {
				// A re-dispatch on the corrected argv is coming, and it
				// will report the rewrite itself. Returning the error
				// silenced rather than rendered keeps stderr to one
				// envelope: the suggest-only one would otherwise sit
				// there claiming exit_code 2 next to a run that
				// succeeds, and two JSON documents on stderr parse as
				// neither. Execute reads r.pending, not this error.
				cmd.SilenceErrors = true
				cmd.SilenceUsage = true
				return markRendered(bare)
			}
			return usageError(cmd, flagParseError(cmd, hiddenDefault, bare))
		})
		annotate(root, usageFlagHookAnnotation)
	}
	walk(root, func(cmd *cobra.Command) {
		if cmd.Args == nil {
			return
		}
		if cmd.Annotations != nil && cmd.Annotations[usageArgsHookAnnotation] == "true" {
			return
		}
		orig := cmd.Args
		cmd.Args = func(cmd *cobra.Command, args []string) error {
			return usageError(cmd, orig(cmd, args))
		}
		annotate(cmd, usageArgsHookAnnotation)
	})
}

// wrapPreRunUsage returns a PreRunE that runs cobra's required-flag
// and flag-group checks ahead of the adopter's pre-run hook and
// classifies a failure as USAGE. Cobra runs the same two checks itself
// right after PreRun and returns their errors bare, with no seam to
// hook; running them one step earlier is the only typed way to reach
// them. A hook that fails here fails the same invocation cobra would
// have failed, one hook sooner.
//
// The adopter's PreRunE, or PreRun when that is what they set, runs
// afterwards exactly as cobra would have run it.
func (r *Root) wrapPreRunUsage(cmd *cobra.Command) func(*cobra.Command, []string) error {
	preRunE, preRun := cmd.PreRunE, cmd.PreRun
	return func(c *cobra.Command, args []string) error {
		if err := c.ValidateRequiredFlags(); err != nil {
			return usageError(c, err)
		}
		if err := c.ValidateFlagGroups(); err != nil {
			return usageError(c, err)
		}
		if r.kitPreviewsDryRun(c) {
			return nil
		}
		if preRunE != nil {
			return preRunE(c, args)
		}
		if preRun != nil {
			preRun(c, args)
		}
		return nil
	}
}

// usageError classifies err, raised by cobra while validating the
// invocation of cmd, as USAGE and renders it the way wrapRunE renders
// a handler failure, so the caller sees one envelope shape whichever
// layer refused. nil and help requests pass through untouched.
//
// Every non-nil error leaves here rendered, marked, and silenced —
// including one that already carried an envelope when it arrived (an
// adopter's own FlagErrorFunc, or the parse-time enricher ahead of
// this stage in the chain). Deferring that rendering to
// kitErrorHandler would mean only the fang Execute path ever writes
// it: Root.Prepare + Cmd.ExecuteContext, the in-process runner behind
// the served surfaces, and the conformance harness all drive cobra
// directly and install no fang handler, so they would emit cobra's
// plaintext "Error: USAGE: unknown flag --count" and lose the JSON
// envelope and its Fix. Rendering here instead makes the seam itself
// the single writer on every driver; the marker keeps the fang handler
// quiet so nothing is doubled where fang does run.
func usageError(cmd *cobra.Command, err error) error {
	if err == nil || errors.Is(err, pflag.ErrHelp) {
		return err
	}
	// An error that already carries an envelope keeps it, and keeps its
	// own identity too: the arriving error is what comes back, so an
	// adopter's typed error stays matchable by its own type and the
	// envelope stays reachable through errors.As.
	var ce asCLIError
	if errors.As(err, &ce) {
		if out := ce.AsCLIError(); out != nil {
			renderUsage(cmd, out)
			return markRendered(err)
		}
	}
	out := output.WrapError(err, output.CodeUsage, int(ExitUsage))
	out.SuggestedFix = "run '" + cmd.CommandPath() + " --help' for usage"
	renderUsage(cmd, out)
	return markRendered(out)
}

// renderUsage writes one envelope to cmd's stderr in the active format
// and silences cobra's own printer so nothing doubles it.
func renderUsage(cmd *cobra.Command, out *output.Error) {
	_ = output.RenderError(cmd.ErrOrStderr(), activeFormat(cmd), out)
	cmd.SilenceErrors = true
	cmd.SilenceUsage = true
}

// annotate records a kit-owned marker on cmd.
func annotate(cmd *cobra.Command, key string) {
	if cmd.Annotations == nil {
		cmd.Annotations = make(map[string]string)
	}
	cmd.Annotations[key] = "true"
}

// --- fang error handler --------------------------------------------------
//
// fang always calls its error handler when root.ExecuteContext returns
// non-nil (fang.go:172); cobra's SilenceErrors is set by fang itself and
// does not reach that call. So wrapRunE, which already renders the
// envelope to stderr and returns the error so the process exits non-zero,
// got its output printed a second time in fang's styling:
//
//	GENERIC: unknown status "BOGUS"; valid values: A, B
//	   ERROR
//	  Generic: unknown status "BOGUS"; valid values: A, B.
//
// One failure, two renderings, disagreeing on capitalization. An agent
// parsing stderr sees two errors.
//
// kitErrorHandler is the single stderr writer for a failed run. Errors the
// RunE middleware already rendered are suppressed here; everything else —
// notably parse-time flag errors, which fail before any RunE and so never
// reach the middleware — is rendered through the same
// output.RenderError path, so --format json|yaml callers get the envelope
// instead of fang's prose.

// renderedMarker is attached to an error the RunE middleware has already
// written to stderr. The fang handler tests for it and stays quiet rather
// than printing the same failure in a second format.
type renderedMarker struct{ error }

func (e renderedMarker) Unwrap() error { return e.error }

// errAlreadyRendered is the sentinel carried by renderedMarker.
var errAlreadyRendered = errors.New("kit/cli: error already rendered to stderr")

// Is reports errAlreadyRendered in addition to whatever the wrapped error
// matches, so the marker is transparent to sentinel checks either way.
func (e renderedMarker) Is(target error) bool { return target == errAlreadyRendered }

// markRendered tags err as already written to stderr. Returns err
// unchanged when nil so callers can wrap unconditionally.
func markRendered(err error) error {
	if err == nil {
		return nil
	}
	return renderedMarker{error: err}
}

// kitErrorHandler returns the fang error handler for r.
//
// format is resolved from the command the invocation named, not from the
// root, so a --format the failing command owns is honored. The root's
// persistent --format is the usual source and activeFormat finds it by
// walking up from wherever it starts; a command that registers a
// --format of its own (kit's `config` parent does) would otherwise have
// its value ignored and the envelope rendered as plaintext.
func (r *Root) kitErrorHandler() func(io.Writer, fang.Styles, error) {
	return func(w io.Writer, styles fang.Styles, err error) {
		if err == nil {
			return
		}
		if errors.Is(err, errAlreadyRendered) {
			// The RunE middleware owns this one's stderr. Printing again
			// would be the double-render.
			return
		}
		var ce asCLIError
		if !errors.As(err, &ce) {
			// Not a kit envelope (cobra's own "unknown command", a raw
			// adopter error escaping a non-wrapped path). fang's styling
			// is the best available rendering, so keep it.
			fang.DefaultErrorHandler(w, styles, err)
			return
		}
		env := toCLIError(err)
		if env == nil {
			fang.DefaultErrorHandler(w, styles, err)
			return
		}
		_ = output.RenderError(w, activeFormat(r.failedCommand()), env)
	}
}

// failedCommand returns the command the invocation named, so the error
// handler reads --format from the same place every other renderer does.
//
// Resolution is cobra's own Find over the argv about to be (or already)
// parsed, which is what cobra itself used to pick the command. A parse
// failure can leave Find with nothing to go on; the root is then the
// answer, and its persistent --format is what activeFormat would have
// found anyway.
func (r *Root) failedCommand() *cobra.Command {
	if r == nil || r.Cmd == nil {
		return nil
	}
	cmd, _, err := r.Cmd.Find(r.resolveArgs())
	if err != nil || cmd == nil {
		return r.Cmd
	}
	return cmd
}

// liftRunToRunE turns a leaf's cobra Run into an equivalent RunE so the
// RunE middleware (confirm and policy gates, the --dry-run preview)
// wraps it too. A Run leaf is otherwise outside every gate. Cobra's own
// built-ins (help, completion) keep their Run.
func (r *Root) liftRunToRunE(cmd *cobra.Command) {
	if cmd.RunE != nil || cmd.Run == nil || cmd == r.Cmd ||
		!isLeaf(cmd) || isCobraBuiltin(cmd) {
		return
	}
	run := cmd.Run
	cmd.Run = nil
	cmd.RunE = func(c *cobra.Command, args []string) error {
		run(c, args)
		return nil
	}
}

const hooksGuardedAnnotation = "kit.cli.hooks.guarded"

// kitPreviewsDryRun reports whether kit renders the --dry-run preview
// for the command being executed, so no user-defined code may run for
// it: kit's --dry-run is on, the leaf's policy allows it, and kit (not
// the handler) renders it (see kitRendersDryRun).
func (r *Root) kitPreviewsDryRun(c *cobra.Command) bool {
	return r.globalDryRun() && c != nil && isLeaf(c) && !isCobraBuiltin(c) &&
		resolveDryRunPolicy(c) == dryRunPolicyAllow && kitRendersDryRun(c)
}

// guardUserHooks wraps the adopter's PostRun and persistent hooks on a
// non-root command so they are skipped when kit previews the run itself.
// (PreRun is skipped in wrapPreRunUsage.) The root's persistent chain is
// kit's own and is left alone. Idempotent.
func (r *Root) guardUserHooks(cmd *cobra.Command) {
	if cmd == r.Cmd || cmd.Annotations[hooksGuardedAnnotation] == "true" {
		return
	}
	if cmd.PostRun == nil && cmd.PostRunE == nil && cmd.PersistentPreRun == nil &&
		cmd.PersistentPreRunE == nil && cmd.PersistentPostRun == nil &&
		cmd.PersistentPostRunE == nil {
		return
	}
	skip := r.kitPreviewsDryRun
	if f := cmd.PostRun; f != nil {
		cmd.PostRun = func(c *cobra.Command, a []string) {
			if !skip(c) {
				f(c, a)
			}
		}
	}
	if f := cmd.PostRunE; f != nil {
		cmd.PostRunE = func(c *cobra.Command, a []string) error {
			if skip(c) {
				return nil
			}
			return f(c, a)
		}
	}
	if f := cmd.PersistentPreRun; f != nil {
		cmd.PersistentPreRun = func(c *cobra.Command, a []string) {
			if !skip(c) {
				f(c, a)
			}
		}
	}
	if f := cmd.PersistentPreRunE; f != nil {
		cmd.PersistentPreRunE = func(c *cobra.Command, a []string) error {
			if skip(c) {
				return nil
			}
			return f(c, a)
		}
	}
	if f := cmd.PersistentPostRun; f != nil {
		cmd.PersistentPostRun = func(c *cobra.Command, a []string) {
			if !skip(c) {
				f(c, a)
			}
		}
	}
	if f := cmd.PersistentPostRunE; f != nil {
		cmd.PersistentPostRunE = func(c *cobra.Command, a []string) error {
			if skip(c) {
				return nil
			}
			return f(c, a)
		}
	}
	if cmd.Annotations == nil {
		cmd.Annotations = make(map[string]string)
	}
	cmd.Annotations[hooksGuardedAnnotation] = "true"
}
