package cascade

import (
	"fmt"
	"math"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

// Resolve merges layers from outermost to innermost under schema's monotonic
// lattice rules without mutating caller input maps.
func Resolve(layers []Layer, schema Schema) (*Result, error) {
	res := &Result{
		Effective:  map[string]any{},
		Layers:     make([]string, 0, len(layers)),
		Locks:      map[string]string{},
		NarrowedBy: map[string]string{},
		RequiredBy: map[string]string{},
		Provenance: map[string]FieldOrigin{},
	}

	for _, layer := range layers {
		res.Layers = append(res.Layers, layer.Source)

		data := CloneMap(layer.Data)
		if data == nil {
			data = map[string]any{}
		}

		if !layer.Leaf && len(schema.NonLeafForbidden) > 0 {
			switch schema.NonLeafPolicy {
			case NonLeafStrip:
				stripForbiddenMap(layer.Source, "", data, schema.NonLeafForbidden, &res.Decisions)
			default:
				if err := schema.ValidateNonLeafLayer(layer.Source, data); err != nil {
					return nil, err
				}
			}
		}

		extFinal, extNarrow, extRequire, err := ExtractLayerDirectives(data, schema)
		if err != nil {
			return nil, fmt.Errorf("cascade: layer %q: %w", layer.Source, err)
		}
		finalPaths := dedupeStrings(append(extFinal, layer.Final...))
		narrowPaths := dedupeStrings(append(extNarrow, layer.Narrow...))
		requirePaths := dedupeStrings(append(extRequire, layer.Require...))

		// Strip top-level meta-keys so inner directives never overwrite outer meta-keys.
		delete(data, "final")
		delete(data, "narrow")
		delete(data, "require")
		stripInlineDirectiveKeys(data, schema.InlineDirectives)

		// Defer catalog selector paths until after the rest of the layer merges,
		// so selectors validate against this layer's updated catalog map.
		var deferredSelectors []deferredSelector
		if err := mergeMapInto(res.Effective, data, "", layer.Source, res, schema, &deferredSelectors); err != nil {
			return nil, err
		}
		for _, ds := range deferredSelectors {
			if err := applyDeferredSelector(ds, layer.Source, res, schema); err != nil {
				return nil, err
			}
		}

		// Apply monotonic governance directives from this layer.
		for _, p := range finalPaths {
			if p == "" || res.LockedBy(p) != "" {
				continue
			}
			res.Locks[p] = layer.Source
		}
		for _, p := range narrowPaths {
			if p == "" || res.LockedBy(p) != "" || res.NarrowOwner(p) != "" {
				continue
			}
			res.NarrowedBy[p] = layer.Source
		}
		for _, p := range requirePaths {
			if p == "" || res.LockedBy(p) != "" || res.RequireOwner(p) != "" {
				continue
			}
			res.RequiredBy[p] = layer.Source
		}
	}

	finalizeProvenance(res, schema)
	return res, nil
}

// Decode marshals res.Effective to YAML and unmarshals it into dst.
func Decode[T any](res *Result, dst *T) error {
	if res == nil {
		return fmt.Errorf("cascade: nil result")
	}
	if dst == nil {
		return fmt.Errorf("cascade: nil destination")
	}
	raw, err := yaml.Marshal(res.Effective)
	if err != nil {
		return fmt.Errorf("cascade: marshal effective config: %w", err)
	}
	if err := yaml.Unmarshal(raw, dst); err != nil {
		return fmt.Errorf("cascade: decode effective config: %w", err)
	}
	return nil
}

type deferredSelector struct {
	parent  map[string]any
	key     string
	path    string
	val     any
	catRule FieldRule
}

func mergeMapInto(dst, src map[string]any, prefix, layerSource string, res *Result, schema Schema, deferred *[]deferredSelector) error {
	for _, k := range sortedKeys(src) {
		p := joinPath(prefix, k)
		innerVal := src[k]

		if owner := res.LockedBy(p); owner != "" {
			res.Decisions = append(res.Decisions, Decision{
				Kind:       DecisionIgnoredFinal,
				Path:       p,
				Layer:      layerSource,
				GovernedBy: owner,
				Reason:     "path is locked as final",
			})
			continue
		}

		if catRule, isSel := schema.catalogRuleForSelector(p); isSel && deferred != nil {
			*deferred = append(*deferred, deferredSelector{
				parent:  dst,
				key:     k,
				path:    p,
				val:     innerVal,
				catRule: catRule,
			})
			continue
		}

		outerVal, hasOuter := dst[k]
		if err := mergeEntry(dst, k, p, outerVal, hasOuter, innerVal, layerSource, res, schema, deferred); err != nil {
			return err
		}
	}
	return nil
}

func applyDeferredSelector(ds deferredSelector, layerSource string, res *Result, schema Schema) error {
	// Re-check lock in case an earlier sibling or parent check didn't run.
	if owner := res.LockedBy(ds.path); owner != "" {
		res.Decisions = append(res.Decisions, Decision{
			Kind:       DecisionIgnoredFinal,
			Path:       ds.path,
			Layer:      layerSource,
			GovernedBy: owner,
			Reason:     "path is locked as final",
		})
		return nil
	}

	outerVal, hasOuter := ds.parent[ds.key]
	narrowOwner := res.NarrowOwner(ds.path)
	if narrowOwner == "" {
		narrowOwner = res.NarrowOwner(ds.catRule.Path)
	}
	if narrowOwner != "" {
		if catRaw, ok := lookupPath(res.Effective, ds.catRule.Path); ok {
			if catMap, ok := catRaw.(map[string]any); ok {
				if !selectorAllowedInCatalog(ds.val, catMap, ds.catRule.AltMatchField) {
					res.Decisions = append(res.Decisions, Decision{
						Kind:       DecisionClampedNarrow,
						Path:       ds.path,
						Layer:      layerSource,
						GovernedBy: narrowOwner,
						Reason:     fmt.Sprintf("selector %v is not in narrowed catalog %q", ds.val, ds.catRule.Path),
					})
					return nil
				}
			}
		}
	}

	return mergeEntry(ds.parent, ds.key, ds.path, outerVal, hasOuter, ds.val, layerSource, res, schema, nil)
}

func mergeEntry(dst map[string]any, key, path string, outerVal any, hasOuter bool, innerVal any, layerSource string, res *Result, schema Schema, deferred *[]deferredSelector) error {
	rule, hasRule := schema.ruleFor(path)
	kind := effectiveKind(rule)
	narrowOwner := res.NarrowOwner(path)
	reqOwner := res.RequireOwner(path)

	// Guard against wiping a map containing locked or required descendants with a non-map or nil.
	if hasOuter {
		if _, outerIsMap := outerVal.(map[string]any); outerIsMap {
			if _, innerIsMap := innerVal.(map[string]any); !innerIsMap {
				if lockedPath, owner := res.lockedDescendant(path); owner != "" {
					res.Decisions = append(res.Decisions, Decision{
						Kind:       DecisionIgnoredFinal,
						Path:       path,
						Layer:      layerSource,
						GovernedBy: owner,
						Reason:     fmt.Sprintf("cannot overwrite map with locked descendant %q", lockedPath),
					})
					return nil
				}
				if innerVal == nil {
					if reqPath, owner := res.requiredDescendant(path); owner != "" {
						res.Decisions = append(res.Decisions, Decision{
							Kind:       DecisionMergedRequire,
							Path:       path,
							Layer:      layerSource,
							GovernedBy: owner,
							Reason:     fmt.Sprintf("cannot clear map with required descendant %q", reqPath),
						})
						return nil
					}
				}
			}
		}
	}

	// Narrow mode for non-scalar kinds.
	if narrowOwner != "" && hasRule && kind != KindScalar {
		switch kind {
		case KindOrderedEnum:
			return mergeNarrowOrderedEnum(dst, key, path, outerVal, hasOuter, innerVal, layerSource, narrowOwner, rule, res)
		case KindOrderedBool:
			return mergeNarrowOrderedBool(dst, key, path, outerVal, hasOuter, innerVal, layerSource, narrowOwner, res)
		case KindCeiling:
			return mergeNarrowCeiling(dst, key, path, outerVal, hasOuter, innerVal, layerSource, narrowOwner, res)
		case KindSet:
			return mergeNarrowSet(dst, key, path, outerVal, hasOuter, innerVal, layerSource, narrowOwner, reqOwner, rule, res)
		case KindCatalogMap:
			return mergeNarrowCatalogMap(dst, key, path, outerVal, hasOuter, innerVal, layerSource, narrowOwner, res, schema, deferred)
		}
	}

	// Require mode.
	if reqOwner != "" {
		if kind == KindSet {
			return mergeRequireSet(dst, key, path, outerVal, hasOuter, innerVal, layerSource, reqOwner, res)
		}
		if hasOuter && isClearingValue(outerVal, innerVal) {
			res.Decisions = append(res.Decisions, Decision{
				Kind:       DecisionMergedRequire,
				Path:       path,
				Layer:      layerSource,
				GovernedBy: reqOwner,
				Reason:     "cannot clear required field",
			})
			return nil
		}
	}

	// Default mode: deep-merge maps, replace scalars/slices.
	if innerMap, innerIsMap := innerVal.(map[string]any); innerIsMap {
		if hasOuter {
			if outerMap, outerIsMap := outerVal.(map[string]any); outerIsMap {
				return mergeMapInto(outerMap, innerMap, path, layerSource, res, schema, deferred)
			}
		}
		// Replacing a non-map (or inserting a new map): clear stale provenance at path and recurse.
		delete(res.Provenance, path)
		newMap := map[string]any{}
		dst[key] = newMap
		if len(innerMap) == 0 {
			setOrigin(res, path, layerSource)
			return nil
		}
		return mergeMapInto(newMap, innerMap, path, layerSource, res, schema, deferred)
	}

	pruneProvenance(res, path)
	dst[key] = cloneValue(innerVal)
	setOrigin(res, path, layerSource)
	return nil
}

func mergeNarrowOrderedEnum(dst map[string]any, key, path string, outerVal any, hasOuter bool, innerVal any, layerSource, narrowOwner string, rule FieldRule, res *Result) error {
	if innerVal == nil {
		if hasOuter && outerVal != nil {
			res.Decisions = append(res.Decisions, Decision{
				Kind:       DecisionClampedNarrow,
				Path:       path,
				Layer:      layerSource,
				GovernedBy: narrowOwner,
				Reason:     "cannot clear narrowed enum floor",
			})
			return nil
		}
		dst[key] = nil
		setOrigin(res, path, layerSource)
		return nil
	}
	innerStr, ok := innerVal.(string)
	if !ok {
		return fmt.Errorf("cascade: layer %q field %q expects string enum, got %T", layerSource, path, innerVal)
	}
	innerRank, ok := enumRank(rule.Order, innerStr)
	if !ok {
		return fmt.Errorf("cascade: layer %q field %q has unknown enum token %q", layerSource, path, innerStr)
	}
	if hasOuter && outerVal != nil {
		outerStr, ok := outerVal.(string)
		if !ok {
			return fmt.Errorf("cascade: field %q outer value expects string enum, got %T", path, outerVal)
		}
		outerRank, ok := enumRank(rule.Order, outerStr)
		if !ok {
			return fmt.Errorf("cascade: field %q outer value has unknown enum token %q", path, outerStr)
		}
		if innerRank < outerRank {
			res.Decisions = append(res.Decisions, Decision{
				Kind:       DecisionClampedNarrow,
				Path:       path,
				Layer:      layerSource,
				GovernedBy: narrowOwner,
				Reason:     fmt.Sprintf("enum %q is below floor %q", innerStr, outerStr),
			})
			return nil
		}
	}
	pruneProvenance(res, path)
	dst[key] = innerStr
	setOrigin(res, path, layerSource)
	return nil
}

func mergeNarrowOrderedBool(dst map[string]any, key, path string, outerVal any, hasOuter bool, innerVal any, layerSource, narrowOwner string, res *Result) error {
	if innerVal == nil {
		if hasOuter {
			if ob, ok := outerVal.(bool); ok && ob {
				res.Decisions = append(res.Decisions, Decision{
					Kind:       DecisionClampedNarrow,
					Path:       path,
					Layer:      layerSource,
					GovernedBy: narrowOwner,
					Reason:     "cannot clear narrowed true boolean",
				})
				return nil
			}
		}
		dst[key] = nil
		setOrigin(res, path, layerSource)
		return nil
	}
	innerBool, ok := innerVal.(bool)
	if !ok {
		return fmt.Errorf("cascade: layer %q field %q expects bool, got %T", layerSource, path, innerVal)
	}
	if hasOuter && outerVal != nil {
		outerBool, ok := outerVal.(bool)
		if !ok {
			return fmt.Errorf("cascade: field %q outer value expects bool, got %T", path, outerVal)
		}
		if outerBool && !innerBool {
			res.Decisions = append(res.Decisions, Decision{
				Kind:       DecisionClampedNarrow,
				Path:       path,
				Layer:      layerSource,
				GovernedBy: narrowOwner,
				Reason:     "cannot weaken boolean floor from true to false",
			})
			return nil
		}
	}
	pruneProvenance(res, path)
	dst[key] = innerBool
	setOrigin(res, path, layerSource)
	return nil
}

func mergeNarrowCeiling(dst map[string]any, key, path string, outerVal any, hasOuter bool, innerVal any, layerSource, narrowOwner string, res *Result) error {
	if innerVal == nil {
		if hasOuter && outerVal != nil {
			outerC, err := parseCeilingValue(outerVal)
			if err != nil {
				return fmt.Errorf("cascade: field %q outer ceiling: %w", path, err)
			}
			if outerC.positive() {
				res.Decisions = append(res.Decisions, Decision{
					Kind:       DecisionClampedNarrow,
					Path:       path,
					Layer:      layerSource,
					GovernedBy: narrowOwner,
					Reason:     "cannot clear positive ceiling",
				})
				return nil
			}
		}
		dst[key] = nil
		setOrigin(res, path, layerSource)
		return nil
	}
	innerC, err := parseCeilingValue(innerVal)
	if err != nil {
		return fmt.Errorf("cascade: layer %q field %q: %w", layerSource, path, err)
	}
	if hasOuter && outerVal != nil {
		outerC, err := parseCeilingValue(outerVal)
		if err != nil {
			return fmt.Errorf("cascade: field %q outer ceiling: %w", path, err)
		}
		if outerC.isDuration != innerC.isDuration {
			return fmt.Errorf("cascade: layer %q field %q ceiling type mismatch", layerSource, path)
		}
		if outerC.positive() && (!innerC.positive() || innerC.greaterThan(outerC)) {
			res.Decisions = append(res.Decisions, Decision{
				Kind:       DecisionClampedNarrow,
				Path:       path,
				Layer:      layerSource,
				GovernedBy: narrowOwner,
				Reason:     fmt.Sprintf("value %v exceeds or clears ceiling %v", innerVal, outerVal),
			})
			return nil
		}
	}
	pruneProvenance(res, path)
	dst[key] = cloneValue(innerVal)
	setOrigin(res, path, layerSource)
	return nil
}

func mergeNarrowSet(dst map[string]any, key, path string, outerVal any, hasOuter bool, innerVal any, layerSource, narrowOwner, reqOwner string, rule FieldRule, res *Result) error {
	if innerVal == nil {
		if hasOuter && outerVal != nil {
			outerItems, ok, err := parseStringSlice(outerVal)
			if err != nil || !ok {
				return fmt.Errorf("cascade: field %q outer value expects string slice", path)
			}
			if len(outerItems) > 0 {
				if rule.DisallowEmpty {
					return &NarrowEmptyError{Layer: layerSource, Path: path, GovernedBy: narrowOwner}
				}
				res.Decisions = append(res.Decisions, Decision{
					Kind:       DecisionClampedNarrow,
					Path:       path,
					Layer:      layerSource,
					GovernedBy: narrowOwner,
					Reason:     "cannot clear narrowed set",
				})
				return nil
			}
		}
		dst[key] = nil
		setOrigin(res, path, layerSource)
		return nil
	}

	innerItems, ok, err := parseStringSlice(innerVal)
	if err != nil {
		return fmt.Errorf("cascade: layer %q field %q: %w", layerSource, path, err)
	}
	if !ok {
		return fmt.Errorf("cascade: layer %q field %q expects string slice, got %T", layerSource, path, innerVal)
	}

	if !hasOuter || outerVal == nil {
		deduped := dedupeStrings(innerItems)
		if deduped == nil {
			deduped = []string{}
		}
		pruneProvenance(res, path)
		dst[key] = deduped
		setOrigin(res, path, layerSource)
		return nil
	}

	outerItems, ok, err := parseStringSlice(outerVal)
	if err != nil || !ok {
		return fmt.Errorf("cascade: field %q outer value expects string slice, got %T", path, outerVal)
	}

	match := rule.Match
	if match == nil {
		match = func(pattern, value string) bool { return pattern == value }
	}

	kept := make([]string, 0, len(innerItems))
	seen := make(map[string]struct{}, len(innerItems))
	for _, item := range innerItems {
		if _, dup := seen[item]; dup {
			continue
		}
		seen[item] = struct{}{}
		if admittedBySet(outerItems, item, match) {
			kept = append(kept, item)
		} else {
			res.Decisions = append(res.Decisions, Decision{
				Kind:       DecisionClampedNarrow,
				Path:       path,
				Layer:      layerSource,
				GovernedBy: narrowOwner,
				Reason:     fmt.Sprintf("item %q not admitted by outer set", item),
			})
		}
	}

	// If also governed by require mode, preserve outer required entries.
	if reqOwner != "" {
		omitted := false
		for _, o := range outerItems {
			if _, ok := seen[o]; !ok {
				omitted = true
				kept = append(kept, o)
			}
		}
		if omitted {
			res.Decisions = append(res.Decisions, Decision{
				Kind:       DecisionMergedRequire,
				Path:       path,
				Layer:      layerSource,
				GovernedBy: reqOwner,
				Reason:     "preserved required outer entries in narrowed set",
			})
		}
	}

	if rule.DisallowEmpty && len(outerItems) > 0 && len(kept) == 0 {
		return &NarrowEmptyError{Layer: layerSource, Path: path, GovernedBy: narrowOwner}
	}

	pruneProvenance(res, path)
	dst[key] = kept
	setOrigin(res, path, layerSource)
	return nil
}

func mergeNarrowCatalogMap(dst map[string]any, key, path string, outerVal any, hasOuter bool, innerVal any, layerSource, narrowOwner string, res *Result, schema Schema, deferred *[]deferredSelector) error {
	if innerVal == nil {
		if hasOuter && outerVal != nil {
			res.Decisions = append(res.Decisions, Decision{
				Kind:       DecisionClampedNarrow,
				Path:       path,
				Layer:      layerSource,
				GovernedBy: narrowOwner,
				Reason:     "cannot clear narrowed catalog map",
			})
			return nil
		}
		dst[key] = nil
		setOrigin(res, path, layerSource)
		return nil
	}

	innerMap, ok := innerVal.(map[string]any)
	if !ok {
		return fmt.Errorf("cascade: layer %q field %q expects map for catalog, got %T", layerSource, path, innerVal)
	}

	if !hasOuter || outerVal == nil {
		delete(res.Provenance, path)
		newMap := map[string]any{}
		dst[key] = newMap
		if len(innerMap) == 0 {
			setOrigin(res, path, layerSource)
			return nil
		}
		return mergeMapInto(newMap, innerMap, path, layerSource, res, schema, deferred)
	}

	outerMap, ok := outerVal.(map[string]any)
	if !ok {
		return fmt.Errorf("cascade: field %q outer value expects map for catalog, got %T", path, outerVal)
	}

	for _, entryKey := range sortedKeys(innerMap) {
		entryPath := joinPath(path, entryKey)
		entryVal := innerMap[entryKey]

		outerEntry, allowed := outerMap[entryKey]
		if !allowed {
			res.Decisions = append(res.Decisions, Decision{
				Kind:       DecisionClampedNarrow,
				Path:       entryPath,
				Layer:      layerSource,
				GovernedBy: narrowOwner,
				Reason:     fmt.Sprintf("catalog key %q is not in outer catalog", entryKey),
			})
			continue
		}

		if owner := res.LockedBy(entryPath); owner != "" {
			res.Decisions = append(res.Decisions, Decision{
				Kind:       DecisionIgnoredFinal,
				Path:       entryPath,
				Layer:      layerSource,
				GovernedBy: owner,
				Reason:     "path is locked as final",
			})
			continue
		}

		// Explicit null on an allowed catalog entry narrows the catalog by removing it,
		// unless the entry has a locked or required descendant or is itself required.
		if entryVal == nil {
			if lockedPath, owner := res.lockedDescendant(entryPath); owner != "" {
				res.Decisions = append(res.Decisions, Decision{
					Kind:       DecisionIgnoredFinal,
					Path:       entryPath,
					Layer:      layerSource,
					GovernedBy: owner,
					Reason:     fmt.Sprintf("cannot remove catalog entry with locked descendant %q", lockedPath),
				})
				continue
			}
			if owner := res.RequireOwner(entryPath); owner != "" {
				res.Decisions = append(res.Decisions, Decision{
					Kind:       DecisionMergedRequire,
					Path:       entryPath,
					Layer:      layerSource,
					GovernedBy: owner,
					Reason:     "cannot remove required catalog entry",
				})
				continue
			}
			if reqPath, owner := res.requiredDescendant(entryPath); owner != "" {
				res.Decisions = append(res.Decisions, Decision{
					Kind:       DecisionMergedRequire,
					Path:       entryPath,
					Layer:      layerSource,
					GovernedBy: owner,
					Reason:     fmt.Sprintf("cannot remove catalog entry with required descendant %q", reqPath),
				})
				continue
			}
			delete(outerMap, entryKey)
			pruneProvenance(res, entryPath)
			continue
		}

		if err := mergeEntry(outerMap, entryKey, entryPath, outerEntry, true, entryVal, layerSource, res, schema, deferred); err != nil {
			return err
		}
	}
	return nil
}

func mergeRequireSet(dst map[string]any, key, path string, outerVal any, hasOuter bool, innerVal any, layerSource, reqOwner string, res *Result) error {
	if innerVal == nil {
		if hasOuter && outerVal != nil {
			outerItems, ok, err := parseStringSlice(outerVal)
			if err != nil || !ok {
				return fmt.Errorf("cascade: field %q outer value expects string slice", path)
			}
			if len(outerItems) > 0 {
				res.Decisions = append(res.Decisions, Decision{
					Kind:       DecisionMergedRequire,
					Path:       path,
					Layer:      layerSource,
					GovernedBy: reqOwner,
					Reason:     "cannot clear required set",
				})
				return nil
			}
		}
		dst[key] = nil
		setOrigin(res, path, layerSource)
		return nil
	}

	innerItems, ok, err := parseStringSlice(innerVal)
	if err != nil {
		return fmt.Errorf("cascade: layer %q field %q: %w", layerSource, path, err)
	}
	if !ok {
		return fmt.Errorf("cascade: layer %q field %q expects string slice, got %T", layerSource, path, innerVal)
	}

	if !hasOuter || outerVal == nil {
		deduped := dedupeStrings(innerItems)
		if deduped == nil {
			deduped = []string{}
		}
		pruneProvenance(res, path)
		dst[key] = deduped
		setOrigin(res, path, layerSource)
		return nil
	}

	outerItems, ok, err := parseStringSlice(outerVal)
	if err != nil || !ok {
		return fmt.Errorf("cascade: field %q outer value expects string slice, got %T", path, outerVal)
	}

	innerSet := make(map[string]struct{}, len(innerItems))
	for _, s := range innerItems {
		innerSet[s] = struct{}{}
	}
	omitted := false
	for _, o := range outerItems {
		if _, present := innerSet[o]; !present {
			omitted = true
			break
		}
	}

	merged := dedupeStrings(append(append([]string(nil), outerItems...), innerItems...))
	if merged == nil {
		merged = []string{}
	}
	if omitted {
		res.Decisions = append(res.Decisions, Decision{
			Kind:       DecisionMergedRequire,
			Path:       path,
			Layer:      layerSource,
			GovernedBy: reqOwner,
			Reason:     "preserved required outer entries in union",
		})
	}
	pruneProvenance(res, path)
	dst[key] = merged
	setOrigin(res, path, layerSource)
	return nil
}

func finalizeProvenance(res *Result, schema Schema) {
	for path, orig := range res.Provenance {
		orig.Mode, orig.GovernedBy = effectiveGovernance(res, schema, path)
		res.Provenance[path] = orig
	}
}

func effectiveGovernance(res *Result, schema Schema, path string) (Mode, string) {
	if owner := res.LockedBy(path); owner != "" {
		return ModeFinal, owner
	}
	if owner := res.NarrowOwner(path); owner != "" {
		return ModeNarrow, owner
	}
	if catRule, isSel := schema.catalogRuleForSelector(path); isSel {
		if owner := res.NarrowOwner(catRule.Path); owner != "" {
			return ModeNarrow, owner
		}
	}
	if owner := res.RequireOwner(path); owner != "" {
		return ModeRequire, owner
	}
	return ModeDefault, ""
}

func setOrigin(res *Result, path, layerSource string) {
	res.Provenance[path] = FieldOrigin{
		Path:         path,
		WinningLayer: layerSource,
		Mode:         ModeDefault,
	}
}

func pruneProvenance(res *Result, path string) {
	delete(res.Provenance, path)
	dotPrefix := path + "."
	for k := range res.Provenance {
		if strings.HasPrefix(k, dotPrefix) {
			delete(res.Provenance, k)
		}
	}
}

func enumRank(order []string, token string) (int, bool) {
	for i, v := range order {
		if v == token {
			return i, true
		}
	}
	return -1, false
}

func admittedBySet(outer []string, item string, match func(pattern, value string) bool) bool {
	for _, pat := range outer {
		if match(pat, item) {
			return true
		}
	}
	return false
}

func selectorAllowedInCatalog(val any, catalog map[string]any, altMatchField string) bool {
	s, ok := val.(string)
	if !ok || s == "" {
		return false
	}
	if _, exists := catalog[s]; exists {
		return true
	}
	if altMatchField != "" {
		for _, rawEntry := range catalog {
			entry, ok := rawEntry.(map[string]any)
			if !ok {
				continue
			}
			if alt, ok := entry[altMatchField].(string); ok && alt == s {
				return true
			}
		}
	}
	return false
}

func isClearingValue(outerVal, innerVal any) bool {
	if outerVal == nil {
		return false
	}
	if innerVal == nil {
		return true
	}
	if s, ok := innerVal.(string); ok && s == "" {
		if os, ok := outerVal.(string); ok && os != "" {
			return true
		}
	}
	return false
}

func lookupPath(m map[string]any, path string) (any, bool) {
	if m == nil || path == "" {
		return nil, false
	}
	segs := strings.Split(path, ".")
	var cur any = m
	for _, seg := range segs {
		cm, ok := cur.(map[string]any)
		if !ok {
			return nil, false
		}
		next, exists := cm[seg]
		if !exists {
			return nil, false
		}
		cur = next
	}
	return cur, true
}

type ceilingValue struct {
	isDuration bool
	dur        time.Duration
	isInt      bool
	i64        int64
	f64        float64
}

func parseCeilingValue(v any) (ceilingValue, error) {
	switch tv := v.(type) {
	case int:
		return ceilingValue{isInt: true, i64: int64(tv), f64: float64(tv)}, nil
	case int8:
		return ceilingValue{isInt: true, i64: int64(tv), f64: float64(tv)}, nil
	case int16:
		return ceilingValue{isInt: true, i64: int64(tv), f64: float64(tv)}, nil
	case int32:
		return ceilingValue{isInt: true, i64: int64(tv), f64: float64(tv)}, nil
	case int64:
		return ceilingValue{isInt: true, i64: tv, f64: float64(tv)}, nil
	case uint:
		if uint64(tv) <= math.MaxInt64 {
			return ceilingValue{isInt: true, i64: int64(tv), f64: float64(tv)}, nil
		}
		return ceilingValue{f64: float64(tv)}, nil
	case uint8:
		return ceilingValue{isInt: true, i64: int64(tv), f64: float64(tv)}, nil
	case uint16:
		return ceilingValue{isInt: true, i64: int64(tv), f64: float64(tv)}, nil
	case uint32:
		return ceilingValue{isInt: true, i64: int64(tv), f64: float64(tv)}, nil
	case uint64:
		if tv <= math.MaxInt64 {
			return ceilingValue{isInt: true, i64: int64(tv), f64: float64(tv)}, nil
		}
		return ceilingValue{f64: float64(tv)}, nil
	case float32:
		f := float64(tv)
		if math.IsNaN(f) || math.IsInf(f, 0) {
			return ceilingValue{}, fmt.Errorf("invalid ceiling float %v", tv)
		}
		return ceilingValue{f64: f}, nil
	case float64:
		if math.IsNaN(tv) || math.IsInf(tv, 0) {
			return ceilingValue{}, fmt.Errorf("invalid ceiling float %v", tv)
		}
		return ceilingValue{f64: tv}, nil
	case time.Duration:
		return ceilingValue{isDuration: true, dur: tv}, nil
	case string:
		d, err := time.ParseDuration(tv)
		if err != nil {
			return ceilingValue{}, fmt.Errorf("invalid ceiling duration %q: %w", tv, err)
		}
		return ceilingValue{isDuration: true, dur: d}, nil
	default:
		return ceilingValue{}, fmt.Errorf("unsupported ceiling type %T", v)
	}
}

func (c ceilingValue) positive() bool {
	if c.isDuration {
		return c.dur > 0
	}
	if c.isInt {
		return c.i64 > 0
	}
	return c.f64 > 0
}

func (c ceilingValue) greaterThan(other ceilingValue) bool {
	if c.isDuration {
		return c.dur > other.dur
	}
	if c.isInt && other.isInt {
		return c.i64 > other.i64
	}
	return c.f64 > other.f64
}
