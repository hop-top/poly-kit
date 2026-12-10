package conformance

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/spf13/cobra"
	"github.com/spf13/viper"

	"hop.top/kit/go/ai/toolspec"
	"hop.top/kit/go/console/output"
)

// Finding rules reported by verify-toolspec.
const (
	ruleUnknownSchemaVersion = "unknown-schema-version"
	ruleOwnToolspecCommand   = "own-toolspec-command"
)

// kitToolName is the one tool allowed to serve a `toolspec`
// subcommand: it is kit's own discovery anchor.
const kitToolName = "kit"

// verifyToolspecCmd checks a tool's `<tool> spec` output: kit owns
// the manifest format, so the manifest must carry a schema version
// kit published and the tool must not serve a hand-rolled `toolspec`
// subcommand of its own.
func verifyToolspecCmd() *cobra.Command {
	var path string
	v := viper.New()
	cmd := &cobra.Command{
		Use:   "verify-toolspec",
		Short: "Check a tool's spec manifest is kit-owned",
		Long: `Read the manifest a tool prints for "<tool> spec --format json"
and fail when:

  1. schema_version is not one kit published (an adopter's own API
     version such as 0.1, or a three-part semver, is rejected).
  2. the tool serves its own "toolspec" subcommand instead of
     mounting cli.RegisterSpecCommand (only the kit binary itself
     serves "kit toolspec").

Pass the manifest with --toolspec <file>, or --toolspec - for stdin.`,
		Args: cobra.NoArgs,
		Example: `  mytool spec --format json > spec.json
  kit conformance verify-toolspec --toolspec spec.json
  mytool spec | kit conformance verify-toolspec --toolspec - --format=json`,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if pf := cmd.Flags().Lookup("format"); pf != nil && !pf.Changed {
				v.Set("format", output.Human)
			}
			return runVerifyToolspec(cmd, v, path)
		},
	}
	cmd.Flags().StringVar(&path, "toolspec", "", "manifest file from `<tool> spec --format json` (- for stdin)")
	output.RegisterFlags(cmd, v)
	return cmd
}

// vtFinding is one verify-toolspec finding.
type vtFinding struct {
	Rule         string `json:"rule"`
	Message      string `json:"message"`
	SuggestedFix string `json:"suggested_fix,omitempty"`
}

// vtReport is the verify-toolspec output document.
type vtReport struct {
	Tool     string      `json:"tool"`
	Target   string      `json:"target,omitempty"`
	Findings []vtFinding `json:"findings"`
}

// RenderHuman implements output.HumanRenderer.
func (r *vtReport) RenderHuman(w io.Writer) error {
	if len(r.Findings) == 0 {
		_, err := fmt.Fprintf(w, "verify-toolspec: %s: 0 findings\n", r.Target)
		return err
	}
	fmt.Fprintf(w, "verify-toolspec: %s: %d finding(s)\n\n", r.Target, len(r.Findings))
	for _, f := range r.Findings {
		fmt.Fprintf(w, "  ✘ rule: %s — %s\n", f.Rule, f.Message)
		if f.SuggestedFix != "" {
			fmt.Fprintf(w, "    suggestion: %s\n", f.SuggestedFix)
		}
		fmt.Fprintln(w)
	}
	return nil
}

func runVerifyToolspec(cmd *cobra.Command, v *viper.Viper, path string) error {
	if path == "" {
		return UsageError("verify-toolspec: --toolspec <file|-> is required")
	}
	var (
		data []byte
		err  error
	)
	if path == "-" {
		data, err = io.ReadAll(cmd.InOrStdin())
	} else {
		data, err = os.ReadFile(path)
	}
	if err != nil {
		return IOError("toolspec read failed", err.Error(), "verify the path exists and is readable")
	}
	var m toolspec.Manifest
	if err := json.Unmarshal(data, &m); err != nil {
		return ConfigError("toolspec is not a manifest", err.Error(),
			`pass the JSON printed by "<tool> spec --format json"`)
	}

	findings := checkManifest(m)
	report := &vtReport{Tool: "verify-toolspec", Target: path, Findings: findings}
	if report.Findings == nil {
		report.Findings = []vtFinding{}
	}
	if err := output.Dispatch(cmd, v, report); err != nil {
		if strings.Contains(err.Error(), "unknown output format") {
			return UsageError(err.Error())
		}
		return IOError("render failed", err.Error(), "")
	}
	if len(findings) > 0 {
		return LeakDetectedError(fmt.Sprintf("verify-toolspec: %d finding(s) in %s", len(findings), path))
	}
	return nil
}

// checkManifest returns the findings for m.
func checkManifest(m toolspec.Manifest) []vtFinding {
	var out []vtFinding
	if !toolspec.KnownSchemaVersion(m.SchemaVersion) {
		out = append(out, vtFinding{
			Rule: ruleUnknownSchemaVersion,
			Message: fmt.Sprintf("schema_version %q is not a manifest schema version kit published (latest %s)",
				m.SchemaVersion, toolspec.LatestSchemaVersion),
			SuggestedFix: "mount cli.RegisterSpecCommand(root); kit owns the label, do not declare or hand-write one",
		})
	}
	if m.Tool != kitToolName {
		for _, c := range m.Commands {
			if len(c.Path) > 1 && c.Path[1] == "toolspec" {
				out = append(out, vtFinding{
					Rule:         ruleOwnToolspecCommand,
					Message:      fmt.Sprintf("%s serves its own %q subcommand", m.Tool, strings.Join(c.Path[:2], " ")),
					SuggestedFix: "remove it and mount cli.RegisterSpecCommand(root), which serves `<tool> spec`",
				})
				break
			}
		}
	}
	return out
}
