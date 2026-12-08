package cascade

import "fmt"

// OverrideOp describes the mutation an explicit CLI or API override requests.
type OverrideOp string

const (
	// OpSet sets or replaces the target field with Value.
	OpSet OverrideOp = "set"
	// OpClear clears the target field to empty/null.
	OpClear OverrideOp = "clear"
	// OpRemove removes Value (or the field itself) from a set or map.
	OpRemove OverrideOp = "remove"
)

// Override represents one explicit runtime override (for example, a CLI flag)
// to validate fail-closed against a resolved cascade Result.
type Override struct {
	Flag  string
	Path  string
	Value any
	Op    OverrideOp
}

// OverrideError reports an explicit override rejected by a cascade governance rule.
type OverrideError struct {
	Flag       string
	Path       string
	Mode       Mode
	GovernedBy string
	Reason     string
}

func (e *OverrideError) Error() string {
	if e.Flag != "" {
		return fmt.Sprintf("cascade: override %s (%s) violates %s constraint from %q: %s",
			e.Flag, e.Path, e.Mode, e.GovernedBy, e.Reason)
	}
	return fmt.Sprintf("cascade: override %s violates %s constraint from %q: %s",
		e.Path, e.Mode, e.GovernedBy, e.Reason)
}

// ValidateOverrides checks each explicit override fail-closed against the
// governance constraints recorded in res and schema.
func ValidateOverrides(res *Result, schema Schema, overrides []Override) error {
	if len(overrides) == 0 {
		return nil
	}
	if res == nil {
		return fmt.Errorf("cascade: nil result")
	}

	for _, ov := range overrides {
		if err := validateOneOverride(res, schema, ov); err != nil {
			return err
		}
	}
	return nil
}

func validateOneOverride(res *Result, schema Schema, ov Override) error {
	op := ov.Op
	if op == "" {
		op = OpSet
	}

	// 1. ModeFinal: reject any override targeting a locked path or clearing locked descendants.
	if owner := res.LockedBy(ov.Path); owner != "" {
		return &OverrideError{
			Flag:       ov.Flag,
			Path:       ov.Path,
			Mode:       ModeFinal,
			GovernedBy: owner,
			Reason:     "path is locked as final",
		}
	}
	if op == OpClear || op == OpRemove {
		if lockedPath, owner := res.lockedDescendant(ov.Path); owner != "" {
			return &OverrideError{
				Flag:       ov.Flag,
				Path:       ov.Path,
				Mode:       ModeFinal,
				GovernedBy: owner,
				Reason:     fmt.Sprintf("descendant %q is locked as final", lockedPath),
			}
		}
	}

	// 2. ModeNarrow: check catalog selectors, catalog child paths, and FieldRule kinds.
	if err := validateNarrowOverride(res, schema, ov, op); err != nil {
		return err
	}

	// 3. ModeRequire: prevent clearing or removing required fields or items.
	if err := validateRequireOverride(res, schema, ov, op); err != nil {
		return err
	}

	return nil
}

func validateNarrowOverride(res *Result, schema Schema, ov Override, op OverrideOp) error {
	// Catalog selector path (e.g. llm.default_model governed by narrowed llm.options).
	if catRule, isSel := schema.catalogRuleForSelector(ov.Path); isSel {
		owner := res.NarrowOwner(ov.Path)
		if owner == "" {
			owner = res.NarrowOwner(catRule.Path)
		}
		if owner != "" {
			catRaw, ok := lookupPath(res.Effective, catRule.Path)
			if ok {
				if catMap, ok := catRaw.(map[string]any); ok {
					if op == OpClear || op == OpRemove {
						return &OverrideError{
							Flag:       ov.Flag,
							Path:       ov.Path,
							Mode:       ModeNarrow,
							GovernedBy: owner,
							Reason:     fmt.Sprintf("cannot clear selector for narrowed catalog %q", catRule.Path),
						}
					}
					if !selectorAllowedInCatalog(ov.Value, catMap, catRule.AltMatchField) {
						return &OverrideError{
							Flag:       ov.Flag,
							Path:       ov.Path,
							Mode:       ModeNarrow,
							GovernedBy: owner,
							Reason:     fmt.Sprintf("selector %v is not in narrowed catalog %q", ov.Value, catRule.Path),
						}
					}
				}
			}
		}
	}

	// Path inside a narrowed catalog map (e.g. llm.options.rogue or llm.options.rogue.model).
	if catRule, entryKey, ok := schema.catalogEntryForPath(ov.Path); ok {
		if owner := res.NarrowOwner(catRule.Path); owner != "" {
			if catRaw, ok := lookupPath(res.Effective, catRule.Path); ok {
				if catMap, ok := catRaw.(map[string]any); ok {
					if _, exists := catMap[entryKey]; !exists {
						return &OverrideError{
							Flag:       ov.Flag,
							Path:       ov.Path,
							Mode:       ModeNarrow,
							GovernedBy: owner,
							Reason:     fmt.Sprintf("catalog key %q is not in narrowed catalog %q", entryKey, catRule.Path),
						}
					}
				}
			}
		}
	}

	owner := res.NarrowOwner(ov.Path)
	if owner == "" {
		return nil
	}
	rule, hasRule := schema.ruleFor(ov.Path)
	if !hasRule {
		return nil
	}

	effVal, hasEff := lookupPath(res.Effective, ov.Path)

	switch effectiveKind(rule) {
	case KindOrderedEnum:
		if op == OpClear || op == OpRemove || ov.Value == nil {
			if hasEff && effVal != nil {
				return &OverrideError{
					Flag:       ov.Flag,
					Path:       ov.Path,
					Mode:       ModeNarrow,
					GovernedBy: owner,
					Reason:     "cannot clear narrowed enum floor",
				}
			}
			return nil
		}
		valStr, ok := ov.Value.(string)
		if !ok {
			return &OverrideError{
				Flag:       ov.Flag,
				Path:       ov.Path,
				Mode:       ModeNarrow,
				GovernedBy: owner,
				Reason:     fmt.Sprintf("expected string enum, got %T", ov.Value),
			}
		}
		valRank, ok := enumRank(rule.Order, valStr)
		if !ok {
			return &OverrideError{
				Flag:       ov.Flag,
				Path:       ov.Path,
				Mode:       ModeNarrow,
				GovernedBy: owner,
				Reason:     fmt.Sprintf("unknown enum token %q", valStr),
			}
		}
		if hasEff && effVal != nil {
			effStr, ok := effVal.(string)
			if !ok {
				return &OverrideError{
					Flag:       ov.Flag,
					Path:       ov.Path,
					Mode:       ModeNarrow,
					GovernedBy: owner,
					Reason:     fmt.Sprintf("effective value is not a string enum (%T)", effVal),
				}
			}
			effRank, ok := enumRank(rule.Order, effStr)
			if !ok || valRank < effRank {
				return &OverrideError{
					Flag:       ov.Flag,
					Path:       ov.Path,
					Mode:       ModeNarrow,
					GovernedBy: owner,
					Reason:     fmt.Sprintf("enum %q is below effective floor %q", valStr, effStr),
				}
			}
		}

	case KindOrderedBool:
		effBool, _ := effVal.(bool)
		if op == OpClear || op == OpRemove || ov.Value == nil {
			if hasEff && effBool {
				return &OverrideError{
					Flag:       ov.Flag,
					Path:       ov.Path,
					Mode:       ModeNarrow,
					GovernedBy: owner,
					Reason:     "cannot clear narrowed true boolean",
				}
			}
			return nil
		}
		valBool, ok := ov.Value.(bool)
		if !ok {
			return &OverrideError{
				Flag:       ov.Flag,
				Path:       ov.Path,
				Mode:       ModeNarrow,
				GovernedBy: owner,
				Reason:     fmt.Sprintf("expected bool, got %T", ov.Value),
			}
		}
		if hasEff && effBool && !valBool {
			return &OverrideError{
				Flag:       ov.Flag,
				Path:       ov.Path,
				Mode:       ModeNarrow,
				GovernedBy: owner,
				Reason:     "cannot weaken boolean floor from true to false",
			}
		}

	case KindCeiling:
		if op == OpClear || op == OpRemove || ov.Value == nil {
			if hasEff && effVal != nil {
				effC, err := parseCeilingValue(effVal)
				if err == nil && effC.positive() {
					return &OverrideError{
						Flag:       ov.Flag,
						Path:       ov.Path,
						Mode:       ModeNarrow,
						GovernedBy: owner,
						Reason:     "cannot clear positive ceiling",
					}
				}
			}
			return nil
		}
		valC, err := parseCeilingValue(ov.Value)
		if err != nil {
			return &OverrideError{
				Flag:       ov.Flag,
				Path:       ov.Path,
				Mode:       ModeNarrow,
				GovernedBy: owner,
				Reason:     err.Error(),
			}
		}
		if hasEff && effVal != nil {
			effC, err := parseCeilingValue(effVal)
			if err != nil || effC.isDuration != valC.isDuration {
				return &OverrideError{
					Flag:       ov.Flag,
					Path:       ov.Path,
					Mode:       ModeNarrow,
					GovernedBy: owner,
					Reason:     "incompatible ceiling type",
				}
			}
			if effC.positive() && (!valC.positive() || valC.greaterThan(effC)) {
				return &OverrideError{
					Flag:       ov.Flag,
					Path:       ov.Path,
					Mode:       ModeNarrow,
					GovernedBy: owner,
					Reason:     fmt.Sprintf("value %v exceeds or clears ceiling %v", ov.Value, effVal),
				}
			}
		}

	case KindSet:
		var effItems []string
		if hasEff && effVal != nil {
			var ok bool
			var err error
			effItems, ok, err = parseStringSlice(effVal)
			if err != nil || !ok {
				return &OverrideError{
					Flag:       ov.Flag,
					Path:       ov.Path,
					Mode:       ModeNarrow,
					GovernedBy: owner,
					Reason:     "effective value is not a string set",
				}
			}
		}
		if op == OpClear {
			if hasEff && len(effItems) > 0 {
				return &OverrideError{
					Flag:       ov.Flag,
					Path:       ov.Path,
					Mode:       ModeNarrow,
					GovernedBy: owner,
					Reason:     "cannot clear narrowed set",
				}
			}
			return nil
		}
		if op == OpRemove {
			if rule.DisallowEmpty && len(effItems) > 0 {
				remItems, err := parseOverrideStrings(ov.Value)
				if err != nil {
					return &OverrideError{
						Flag:       ov.Flag,
						Path:       ov.Path,
						Mode:       ModeNarrow,
						GovernedBy: owner,
						Reason:     err.Error(),
					}
				}
				remSet := make(map[string]struct{}, len(remItems))
				for _, s := range remItems {
					remSet[s] = struct{}{}
				}
				remaining := 0
				for _, item := range effItems {
					if _, rm := remSet[item]; !rm {
						remaining++
					}
				}
				if remaining == 0 {
					return &OverrideError{
						Flag:       ov.Flag,
						Path:       ov.Path,
						Mode:       ModeNarrow,
						GovernedBy: owner,
						Reason:     "removing items would empty disallowed-empty set",
					}
				}
			}
			return nil
		}
		valItems, err := parseOverrideStrings(ov.Value)
		if err != nil {
			return &OverrideError{
				Flag:       ov.Flag,
				Path:       ov.Path,
				Mode:       ModeNarrow,
				GovernedBy: owner,
				Reason:     err.Error(),
			}
		}
		if hasEff {
			match := rule.Match
			if match == nil {
				match = func(pattern, value string) bool { return pattern == value }
			}
			for _, item := range valItems {
				if !admittedBySet(effItems, item, match) {
					return &OverrideError{
						Flag:       ov.Flag,
						Path:       ov.Path,
						Mode:       ModeNarrow,
						GovernedBy: owner,
						Reason:     fmt.Sprintf("item %q is not admitted by effective set", item),
					}
				}
			}
			if rule.DisallowEmpty && len(effItems) > 0 && len(valItems) == 0 {
				return &OverrideError{
					Flag:       ov.Flag,
					Path:       ov.Path,
					Mode:       ModeNarrow,
					GovernedBy: owner,
					Reason:     "empty set is disallowed for narrowed set",
				}
			}
		}

	case KindCatalogMap:
		effMap, hasEffMap := effVal.(map[string]any)
		if !hasEff || !hasEffMap {
			return nil
		}
		if op == OpClear {
			if len(effMap) > 0 {
				return &OverrideError{
					Flag:       ov.Flag,
					Path:       ov.Path,
					Mode:       ModeNarrow,
					GovernedBy: owner,
					Reason:     "cannot clear narrowed catalog map",
				}
			}
			return nil
		}
		if op == OpRemove {
			return nil
		}
		switch tv := ov.Value.(type) {
		case string:
			if !selectorAllowedInCatalog(tv, effMap, rule.AltMatchField) {
				return &OverrideError{
					Flag:       ov.Flag,
					Path:       ov.Path,
					Mode:       ModeNarrow,
					GovernedBy: owner,
					Reason:     fmt.Sprintf("value %q is not in narrowed catalog", tv),
				}
			}
		case map[string]any:
			for _, k := range sortedKeys(tv) {
				if _, exists := effMap[k]; !exists {
					return &OverrideError{
						Flag:       ov.Flag,
						Path:       ov.Path,
						Mode:       ModeNarrow,
						GovernedBy: owner,
						Reason:     fmt.Sprintf("catalog key %q is not in narrowed catalog", k),
					}
				}
			}
		default:
			return &OverrideError{
				Flag:       ov.Flag,
				Path:       ov.Path,
				Mode:       ModeNarrow,
				GovernedBy: owner,
				Reason:     fmt.Sprintf("expected catalog key or map, got %T", ov.Value),
			}
		}
	}

	return nil
}

func validateRequireOverride(res *Result, schema Schema, ov Override, op OverrideOp) error {
	if op == OpClear || op == OpRemove {
		if reqPath, owner := res.requiredDescendant(ov.Path); owner != "" {
			return &OverrideError{
				Flag:       ov.Flag,
				Path:       ov.Path,
				Mode:       ModeRequire,
				GovernedBy: owner,
				Reason:     fmt.Sprintf("descendant %q is required", reqPath),
			}
		}
	}

	owner := res.RequireOwner(ov.Path)
	if owner == "" {
		return nil
	}

	effVal, hasEff := lookupPath(res.Effective, ov.Path)
	rule, hasRule := schema.ruleFor(ov.Path)
	isSet := hasRule && effectiveKind(rule) == KindSet

	switch op {
	case OpClear:
		return &OverrideError{
			Flag:       ov.Flag,
			Path:       ov.Path,
			Mode:       ModeRequire,
			GovernedBy: owner,
			Reason:     "cannot clear required field",
		}

	case OpRemove:
		if ov.Value == nil {
			return &OverrideError{
				Flag:       ov.Flag,
				Path:       ov.Path,
				Mode:       ModeRequire,
				GovernedBy: owner,
				Reason:     "cannot remove required field",
			}
		}
		if hasEff && effVal != nil {
			if isSet {
				effItems, ok, err := parseStringSlice(effVal)
				if err == nil && ok {
					remItems, err := parseOverrideStrings(ov.Value)
					if err != nil {
						return &OverrideError{
							Flag:       ov.Flag,
							Path:       ov.Path,
							Mode:       ModeRequire,
							GovernedBy: owner,
							Reason:     err.Error(),
						}
					}
					effSet := make(map[string]struct{}, len(effItems))
					for _, s := range effItems {
						effSet[s] = struct{}{}
					}
					for _, r := range remItems {
						if _, exists := effSet[r]; exists {
							return &OverrideError{
								Flag:       ov.Flag,
								Path:       ov.Path,
								Mode:       ModeRequire,
								GovernedBy: owner,
								Reason:     fmt.Sprintf("cannot remove required item %q", r),
							}
						}
					}
					return nil
				}
			}
			if effMap, ok := effVal.(map[string]any); ok {
				if keyStr, ok := ov.Value.(string); ok {
					if _, exists := effMap[keyStr]; exists {
						return &OverrideError{
							Flag:       ov.Flag,
							Path:       ov.Path,
							Mode:       ModeRequire,
							GovernedBy: owner,
							Reason:     fmt.Sprintf("cannot remove required key %q", keyStr),
						}
					}
					return nil
				}
			}
		}
		return &OverrideError{
			Flag:       ov.Flag,
			Path:       ov.Path,
			Mode:       ModeRequire,
			GovernedBy: owner,
			Reason:     "cannot remove required value",
		}

	case OpSet:
		if ov.Value == nil {
			return &OverrideError{
				Flag:       ov.Flag,
				Path:       ov.Path,
				Mode:       ModeRequire,
				GovernedBy: owner,
				Reason:     "cannot clear required field to null",
			}
		}
		if s, ok := ov.Value.(string); ok && s == "" {
			return &OverrideError{
				Flag:       ov.Flag,
				Path:       ov.Path,
				Mode:       ModeRequire,
				GovernedBy: owner,
				Reason:     "cannot clear required field to empty string",
			}
		}
		if isSet && hasEff && effVal != nil {
			effItems, ok, err := parseStringSlice(effVal)
			if err == nil && ok && len(effItems) > 0 {
				valItems, err := parseOverrideStrings(ov.Value)
				if err != nil {
					return &OverrideError{
						Flag:       ov.Flag,
						Path:       ov.Path,
						Mode:       ModeRequire,
						GovernedBy: owner,
						Reason:     err.Error(),
					}
				}
				valSet := make(map[string]struct{}, len(valItems))
				for _, s := range valItems {
					valSet[s] = struct{}{}
				}
				for _, req := range effItems {
					if _, present := valSet[req]; !present {
						return &OverrideError{
							Flag:       ov.Flag,
							Path:       ov.Path,
							Mode:       ModeRequire,
							GovernedBy: owner,
							Reason:     fmt.Sprintf("cannot drop required item %q", req),
						}
					}
				}
			}
		}
	}

	return nil
}

func parseOverrideStrings(v any) ([]string, error) {
	if s, ok := v.(string); ok {
		return []string{s}, nil
	}
	items, ok, err := parseStringSlice(v)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, fmt.Errorf("expected string or string slice, got %T", v)
	}
	return items, nil
}
