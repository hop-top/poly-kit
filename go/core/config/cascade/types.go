// Package cascade resolves multi-layer configuration through a monotonic
// 4-operator lattice (default, final, narrow, require) with per-key provenance
// and fail-closed explicit override validation.
package cascade

import "strings"

// Mode is one of the four monotonic governance operators in the cascade lattice.
type Mode string

const (
	// ModeDefault deep-merges maps and replaces scalars or slices.
	ModeDefault Mode = "default"
	// ModeFinal locks a path and its descendants against inner-layer changes.
	ModeFinal Mode = "final"
	// ModeNarrow allows inner layers to tighten a field monotonically according to its FieldKind.
	ModeNarrow Mode = "narrow"
	// ModeRequire preserves required outer entries or non-empty values across inner layers.
	ModeRequire Mode = "require"
)

// Layer is one raw authored configuration layer in outermost-to-innermost order.
type Layer struct {
	// Source identifies the layer in provenance, governance maps, and decisions.
	Source string
	// Leaf marks the layer as exempt from Schema.NonLeafForbidden checks.
	Leaf bool
	// Data holds the raw parsed YAML/JSON mapping for this layer.
	Data map[string]any
	// Final lists paths locked by this layer in addition to inline or top-level directives.
	Final []string
	// Narrow lists paths narrowed by this layer in addition to inline or top-level directives.
	Narrow []string
	// Require lists paths required by this layer in addition to inline or top-level directives.
	Require []string
}

// FieldOrigin records where an effective leaf value came from and how it is governed.
type FieldOrigin struct {
	Path         string `json:"path" yaml:"path"`
	WinningLayer string `json:"winning_layer" yaml:"winning_layer"`
	Mode         Mode   `json:"mode" yaml:"mode"`
	GovernedBy   string `json:"governed_by,omitempty" yaml:"governed_by,omitempty"`
}

// DecisionKind classifies an enforcement action taken during Resolve.
type DecisionKind string

const (
	// DecisionIgnoredFinal records an inner value dropped because a path is locked final.
	DecisionIgnoredFinal DecisionKind = "ignored_final"
	// DecisionClampedNarrow records an inner value clamped or dropped under narrow mode.
	DecisionClampedNarrow DecisionKind = "clamped_narrow"
	// DecisionMergedRequire records outer entries or values preserved under require mode.
	DecisionMergedRequire DecisionKind = "merged_require"
	// DecisionStrippedNonLeaf records a forbidden key stripped from a non-leaf layer.
	DecisionStrippedNonLeaf DecisionKind = "stripped_non_leaf"
)

// Decision records one enforcement event emitted during Resolve.
type Decision struct {
	Kind       DecisionKind `json:"kind" yaml:"kind"`
	Path       string       `json:"path" yaml:"path"`
	Layer      string       `json:"layer" yaml:"layer"`
	GovernedBy string       `json:"governed_by,omitempty" yaml:"governed_by,omitempty"`
	Reason     string       `json:"reason,omitempty" yaml:"reason,omitempty"`
}

// Result holds the resolved effective configuration, governance state, provenance,
// and enforcement decisions.
type Result struct {
	Effective  map[string]any         `json:"effective" yaml:"effective"`
	Layers     []string               `json:"layers" yaml:"layers"`
	Locks      map[string]string      `json:"final_locks,omitempty" yaml:"final_locks,omitempty"`
	NarrowedBy map[string]string      `json:"narrowed_by,omitempty" yaml:"narrowed_by,omitempty"`
	RequiredBy map[string]string      `json:"required_by,omitempty" yaml:"required_by,omitempty"`
	Provenance map[string]FieldOrigin `json:"provenance,omitempty" yaml:"provenance,omitempty"`
	Decisions  []Decision             `json:"decisions,omitempty" yaml:"decisions,omitempty"`
}

// LockedBy returns the layer source locking path via exact match, ancestor
// dot-prefix, or "*", or "" if path is not locked.
func (r *Result) LockedBy(path string) string {
	if r == nil {
		return ""
	}
	return lookupGovOwner(r.Locks, path)
}

// NarrowOwner returns the layer source governing path under narrow mode via
// exact match, ancestor dot-prefix, or "*", or "" if path is not narrowed.
func (r *Result) NarrowOwner(path string) string {
	if r == nil {
		return ""
	}
	return lookupGovOwner(r.NarrowedBy, path)
}

// RequireOwner returns the layer source governing path under require mode via
// exact match, ancestor dot-prefix, or "*", or "" if path is not required.
func (r *Result) RequireOwner(path string) string {
	if r == nil {
		return ""
	}
	return lookupGovOwner(r.RequiredBy, path)
}

func lookupGovOwner(owners map[string]string, path string) string {
	if len(owners) == 0 {
		return ""
	}
	cur := path
	for cur != "" {
		if owner, ok := owners[cur]; ok && owner != "" {
			return owner
		}
		idx := strings.LastIndexByte(cur, '.')
		if idx < 0 {
			break
		}
		cur = cur[:idx]
	}
	if owner, ok := owners["*"]; ok && owner != "" {
		return owner
	}
	return ""
}

func (r *Result) lockedDescendant(prefix string) (string, string) {
	if r == nil {
		return "", ""
	}
	return findDescendantOwner(r.Locks, prefix)
}

func (r *Result) requiredDescendant(prefix string) (string, string) {
	if r == nil {
		return "", ""
	}
	return findDescendantOwner(r.RequiredBy, prefix)
}

func findDescendantOwner(owners map[string]string, prefix string) (string, string) {
	if len(owners) == 0 || prefix == "" {
		return "", ""
	}
	dotPrefix := prefix + "."
	bestPath := ""
	bestOwner := ""
	for p, owner := range owners {
		if owner == "" || !strings.HasPrefix(p, dotPrefix) {
			continue
		}
		if bestPath == "" || p < bestPath {
			bestPath = p
			bestOwner = owner
		}
	}
	return bestPath, bestOwner
}
