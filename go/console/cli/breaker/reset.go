package breaker

import (
	"errors"

	"github.com/spf13/cobra"
	"github.com/spf13/viper"
	kitcli "hop.top/kit/go/console/cli"
	"hop.top/kit/go/console/output"

	bpkg "hop.top/kit/go/core/breaker"
)

func resetCmd() *cobra.Command {
	var (
		all bool
		yes bool
	)
	cmd := &cobra.Command{
		Use:   "reset [<name>]",
		Short: "Reset (close) a breaker, or all with --all",
		Long: "Close the named breaker, returning it to the closed state. " +
			"Pass --all (plus --yes) to reset every registered breaker at " +
			"once. Effects this process only — IPC is required to reach " +
			"breakers in other processes.",
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			switch {
			case all:
				if !yes {
					return errors.New("breaker reset --all requires --yes")
				}
				if kitcli.IsDryRun(cmd) {
					return planReset(cmd, bpkg.List())
				}
				bs := bpkg.List()
				bpkg.ResetAll()
				if structured(cmd) {
					rows := make([]resetRow, 0, len(bs))
					for _, b := range bs {
						rows = append(rows, newResetRow(b))
					}
					return output.Dispatch(cmd, viper.GetViper(), rows)
				}
				cmd.Println("reset all breakers")
				return nil
			case len(args) == 1:
				b, err := lookupOrError(args[0])
				if err != nil {
					return err
				}
				if kitcli.IsDryRun(cmd) {
					return planReset(cmd, []bpkg.Breaker{b})
				}
				b.Reset()
				if structured(cmd) {
					return output.Dispatch(cmd, viper.GetViper(), newResetRow(b))
				}
				cmd.Printf("reset breaker %q\n", b.Name())
				return nil
			default:
				return errors.New("usage: kit breaker reset <name> | --all [--yes]")
			}
		},
	}
	cmd.Flags().BoolVar(&all, "all", false, "Reset every registered breaker")
	cmd.Flags().BoolVar(&yes, "yes", false, "Confirm --all (required)")
	kitcli.SetSideEffect(cmd, kitcli.SideEffectWrite)
	kitcli.SetIdempotency(cmd, kitcli.IdempotencyYes)
	return cmd
}

// resetRow is one breaker after reset: the list row for it, plus the
// action taken.
type resetRow struct {
	Name       string `table:"NAME"   json:"name"        yaml:"name"`
	State      string `table:"STATE"  json:"state"       yaml:"state"`
	Trips      uint64 `table:"TRIPS"  json:"trips"       yaml:"trips"`
	LastReason string `table:"REASON" json:"last_reason" yaml:"last_reason"`
	Action     string `table:"-"      json:"action"      yaml:"action"`
}

func newResetRow(b bpkg.Breaker) resetRow {
	s := b.Stats()
	return resetRow{Name: b.Name(), State: b.State().String(), Trips: s.Trips,
		LastReason: s.LastTripReason, Action: "reset"}
}

// structured reports whether the active --format asks for a document
// rather than the human line.
func structured(cmd *cobra.Command) bool {
	return kitcli.ActiveFormat(cmd, viper.GetViper()) != output.Table
}

// planReset is breaker reset under --dry-run: one effect per breaker
// the reset would close, with the state it would leave.
func planReset(cmd *cobra.Command, bs []bpkg.Breaker) error {
	plan := kitcli.Plan{Effects: []kitcli.Effect{}}
	for _, b := range bs {
		plan.Effects = append(plan.Effects, kitcli.Effect{Kind: "update",
			Target: "breaker:" + b.Name(), Reversible: false,
			Detail: b.State().String() + " -> closed"})
	}
	return kitcli.RenderPlan(cmd, plan)
}
