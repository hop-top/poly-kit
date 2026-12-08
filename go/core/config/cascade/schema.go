package cascade

import (
	"fmt"
	"sort"
	"strings"
)

// FieldKind defines how narrow and require modes operate on a field.
type FieldKind string

const (
	// KindScalar is an unordered scalar or generic value (default when Kind is empty).
	KindScalar FieldKind = "scalar"
	// KindOrderedEnum is a string token ordered from lowest to highest in FieldRule.Order.
	KindOrderedEnum FieldKind = "ordered_enum"
	// KindOrderedBool is a boolean ordered false < true.
	KindOrderedBool FieldKind = "ordered_bool"
	// KindCeiling is a positive numeric or duration upper bound (smaller positive value is tighter).
	KindCeiling FieldKind = "ceiling"
	// KindSet is a string slice supporting intersection under narrow and union under require.
	KindSet FieldKind = "set"
	// KindCatalogMap is a named map of allowed entries with an optional paired SelectorPath.
	KindCatalogMap FieldKind = "catalog_map"
)

// FieldRule describes monotonic merge and override semantics for a dotted path pattern.
type FieldRule struct {
	// Path is a dotted path; "*" matches one path segment.
	Path string
	// Kind selects the lattice semantics for this field. Empty defaults to KindScalar.
	Kind FieldKind
	// Order lists tokens from lowest to highest for KindOrderedEnum.
	Order []string
	// Match reports whether pattern admits value for KindSet; nil means exact equality.
	Match func(pattern, value string) bool
	// DisallowEmpty returns *NarrowEmptyError when narrowing a non-empty KindSet empties it.
	DisallowEmpty bool
	// SelectorPath is the dotted path of a selector paired with a KindCatalogMap.
	SelectorPath string
	// AltMatchField is an optional subfield inside each catalog entry that SelectorPath may match.
	AltMatchField string
}

// InlineDirective maps a domain-specific inline YAML field to a canonical cascade mode.
type InlineDirective struct {
	// Path is a dotted path supporting "*" single-segment wildcards.
	Path string
	// Mode is the canonical governance mode applied to TargetPath (ModeFinal, ModeNarrow, or ModeRequire).
	Mode Mode
	// TargetPath is the governed path; "$1", "$2", ... expand "*" captures from Path.
	TargetPath string
	// InvertBool triggers Mode when a boolean value is false instead of true.
	InvertBool bool
	// StripFromEffective removes the matched inline directive key from the effective config.
	StripFromEffective bool
}

// NonLeafPolicy controls how Resolve handles Schema.NonLeafForbidden keys in non-leaf layers.
type NonLeafPolicy int

const (
	// NonLeafReject returns *ForbiddenKeyError when a non-leaf layer sets a forbidden key.
	NonLeafReject NonLeafPolicy = iota
	// NonLeafStrip removes forbidden keys from non-leaf layers and records DecisionStrippedNonLeaf.
	NonLeafStrip
)

// ForbiddenKeyError reports that a non-leaf layer set a key forbidden by Schema.NonLeafForbidden.
type ForbiddenKeyError struct {
	Layer string
	Key   string
}

func (e *ForbiddenKeyError) Error() string {
	return fmt.Sprintf("cascade: layer %q sets forbidden non-leaf key %q", e.Layer, e.Key)
}

// NarrowEmptyError reports that narrowing a non-empty KindSet with DisallowEmpty produced an empty set.
type NarrowEmptyError struct {
	Layer      string
	Path       string
	GovernedBy string
}

func (e *NarrowEmptyError) Error() string {
	return fmt.Sprintf("cascade: layer %q narrowed %q (governed by %q) to an empty set", e.Layer, e.Path, e.GovernedBy)
}

// Schema configures non-leaf key restrictions, field lattice rules, and inline directives.
type Schema struct {
	NonLeafForbidden []string
	NonLeafPolicy    NonLeafPolicy
	Fields           []FieldRule
	InlineDirectives []InlineDirective
}

// ValidateNonLeafLayer returns *ForbiddenKeyError if data contains any key matching
// Schema.NonLeafForbidden (exact match, ancestor prefix, or single-segment "*" wildcard).
func (s Schema) ValidateNonLeafLayer(layerSource string, data map[string]any) error {
	if len(s.NonLeafForbidden) == 0 || len(data) == 0 {
		return nil
	}
	return validateForbiddenMap(layerSource, "", data, s.NonLeafForbidden)
}

func validateForbiddenMap(layerSource, prefix string, m map[string]any, forbidden []string) error {
	for _, k := range sortedKeys(m) {
		p := joinPath(prefix, k)
		if matchesAnyForbidden(p, forbidden) {
			return &ForbiddenKeyError{Layer: layerSource, Key: p}
		}
		if sub, ok := m[k].(map[string]any); ok {
			if err := validateForbiddenMap(layerSource, p, sub, forbidden); err != nil {
				return err
			}
		}
	}
	return nil
}

func stripForbiddenMap(layerSource, prefix string, m map[string]any, forbidden []string, decisions *[]Decision) bool {
	if len(m) == 0 {
		return false
	}
	changed := false
	for _, k := range sortedKeys(m) {
		p := joinPath(prefix, k)
		if matchesAnyForbidden(p, forbidden) {
			delete(m, k)
			changed = true
			*decisions = append(*decisions, Decision{
				Kind:   DecisionStrippedNonLeaf,
				Path:   p,
				Layer:  layerSource,
				Reason: "forbidden in non-leaf layer",
			})
			continue
		}
		if sub, ok := m[k].(map[string]any); ok {
			wasEmpty := len(sub) == 0
			if stripForbiddenMap(layerSource, p, sub, forbidden, decisions) {
				changed = true
				if !wasEmpty && len(sub) == 0 {
					delete(m, k)
				}
			}
		}
	}
	return changed
}

func matchesAnyForbidden(path string, patterns []string) bool {
	for _, pat := range patterns {
		if pat == "" {
			continue
		}
		if matchPathOrPrefix(pat, path) {
			return true
		}
	}
	return false
}

// matchPathOrPrefix reports whether path matches pat exactly or as a descendant of pat.
// "*" in pat matches any single dot-separated segment.
func matchPathOrPrefix(pat, path string) bool {
	if pat == "*" {
		return true
	}
	patSegs := strings.Split(pat, ".")
	pathSegs := strings.Split(path, ".")
	if len(pathSegs) < len(patSegs) {
		return false
	}
	for i, ps := range patSegs {
		if ps != "*" && ps != pathSegs[i] {
			return false
		}
	}
	return true
}

// matchPathPattern reports whether path matches pat with the same segment count.
// Wildcard "*" segments are captured in order.
func matchPathPattern(pat, path string) ([]string, bool) {
	if pat == "" || path == "" {
		return nil, false
	}
	patSegs := strings.Split(pat, ".")
	pathSegs := strings.Split(path, ".")
	if len(patSegs) != len(pathSegs) {
		return nil, false
	}
	var captures []string
	for i, ps := range patSegs {
		if ps == "*" {
			captures = append(captures, pathSegs[i])
			continue
		}
		if ps != pathSegs[i] {
			return nil, false
		}
	}
	return captures, true
}

func (s Schema) ruleFor(path string) (FieldRule, bool) {
	for _, r := range s.Fields {
		if r.Path == path {
			return r, true
		}
	}
	for _, r := range s.Fields {
		if _, ok := matchPathPattern(r.Path, path); ok {
			return r, true
		}
	}
	return FieldRule{}, false
}

func (s Schema) catalogRuleForSelector(path string) (FieldRule, bool) {
	for _, r := range s.Fields {
		if r.Kind != KindCatalogMap || r.SelectorPath == "" {
			continue
		}
		if r.SelectorPath == path {
			return r, true
		}
		if _, ok := matchPathPattern(r.SelectorPath, path); ok {
			return r, true
		}
	}
	return FieldRule{}, false
}

func (s Schema) catalogEntryForPath(path string) (FieldRule, string, bool) {
	for _, r := range s.Fields {
		if r.Kind != KindCatalogMap || r.Path == "" {
			continue
		}
		patSegs := strings.Split(r.Path, ".")
		pathSegs := strings.Split(path, ".")
		if len(pathSegs) <= len(patSegs) {
			continue
		}
		matched := true
		for i, ps := range patSegs {
			if ps != "*" && ps != pathSegs[i] {
				matched = false
				break
			}
		}
		if matched {
			return r, pathSegs[len(patSegs)], true
		}
	}
	return FieldRule{}, "", false
}

func effectiveKind(r FieldRule) FieldKind {
	if r.Kind == "" {
		return KindScalar
	}
	return r.Kind
}

func joinPath(prefix, key string) string {
	if prefix == "" {
		return key
	}
	return prefix + "." + key
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
