package telemetry

import (
	"github.com/spf13/cobra"
	"github.com/spf13/viper"

	"hop.top/kit/go/console/cli"
	"hop.top/kit/go/console/output"
)

// consentChange is the document the write verbs (enable, disable,
// reset) render under a structured --format: the consent decision now
// in effect, in the shape `telemetry status` uses, plus the action.
// Identity is set only when the verb rotated the installation id.
type consentChange struct {
	Consent  ConsentInfo   `json:"consent"            yaml:"consent"`
	Identity *IdentityInfo `json:"identity,omitempty" yaml:"identity,omitempty"`
	Action   string        `json:"action"             yaml:"action"`
	DryRun   bool          `json:"dry_run,omitempty"  yaml:"dry_run,omitempty"`
}

// structuredFormat reports whether the active --format asks for a
// document rather than the table (human) rendering.
func structuredFormat(cmd *cobra.Command) bool {
	return cli.ActiveFormat(cmd, viper.GetViper()) != output.Table
}

func renderChange(cmd *cobra.Command, doc consentChange) error {
	return output.Dispatch(cmd, viper.GetViper(), doc)
}
