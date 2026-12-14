package config

// ReloadFailReason enumerates the failure modes Reloadable surfaces on
// the reload_failed topic. Future reasons should be additive; existing
// values must not be repurposed because subscribers may match on them.
type ReloadFailReason string

const (
	// ReloadFailReasonImmutableChanged means Reload was vetoed because at
	// least one field not tagged `reload:"true"` differs between the held
	// snapshot and the freshly-loaded one.
	ReloadFailReasonImmutableChanged ReloadFailReason = "immutable_changed"

	// ReloadFailReasonLoadError means Load itself failed (file parse
	// error, missing required path, partition error). The snapshot is
	// unchanged.
	ReloadFailReasonLoadError ReloadFailReason = "load_error"

	// ReloadFailReasonValidationError means the validator installed with
	// WithReloadValidate rejected the freshly-loaded snapshot. The
	// snapshot is unchanged.
	ReloadFailReasonValidationError ReloadFailReason = "validation_error"

	// ReloadFailReasonFinalizeError means Options.Finalize failed on the
	// freshly-loaded snapshot. The snapshot is unchanged.
	ReloadFailReasonFinalizeError ReloadFailReason = "finalize_error"

	// ReloadFailReasonAborted means a reload started by WatchSignal
	// panicked (in Finalize or the validator, say); the watcher
	// recovered. The snapshot is unchanged.
	ReloadFailReasonAborted ReloadFailReason = "aborted"
)

// ReloadedPayload is the bus payload for kit.config.snapshot.reloaded.
//
// Events never carry a config value unless the field opts in. Changed
// lists, sorted, every reloadable dotted path whose value changed in the
// new snapshot; it never holds values. Values carries the before/after
// pair only for the changed paths tagged `reload:"true,public"` (or below
// a struct so tagged); a secret field is reported in Changed and nowhere
// else. When nothing changed, Changed is empty (never nil) and the event
// still fires so subscribers can observe the no-op reload (e.g. for
// liveness probes).
//
// SourcePaths records the file paths Load consulted, in layer order
// (system, user, project, then ExtraConfigPaths). Empty layers stay as
// "" placeholders so subscribers can identify which slot was unset.
type ReloadedPayload struct {
	Changed     []string             `json:"changed"`
	Values      map[string]FieldDiff `json:"values,omitempty"`
	SourcePaths []string             `json:"source_paths"`
}

// ReloadFailedPayload is the bus payload for kit.config.snapshot.reload_failed.
//
// Reason categorizes the failure. Offending lists, sorted, the dotted
// paths of the immutable fields whose change triggered the veto when
// Reason == ReloadFailReasonImmutableChanged; it is empty otherwise. A
// failure event carries no field values, public or not.
//
// Error is a value-free summary for human inspection; subscribers should
// not parse it. For immutable_changed it is the ErrImmutableChanged text
// (paths only); for every other reason it is a fixed text per reason
// ("config reload: load failed", ...), never the cause, since a decoder,
// Finalize or a validator may quote a config value. The error Reload
// returns carries the full text.
type ReloadFailedPayload struct {
	Reason      ReloadFailReason `json:"reason"`
	Offending   []string         `json:"offending,omitempty"`
	Error       string           `json:"error"`
	SourcePaths []string         `json:"source_paths"`
}
