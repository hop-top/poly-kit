package cascade

import (
	"bytes"
	"fmt"
	"os"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

// ParseYAML decodes raw YAML or JSON bytes into a normalized map[string]any,
// preserving authored key presence including explicit false, 0, "", and null
// without any struct round-trip. Empty documents return an empty map.
func ParseYAML(b []byte) (map[string]any, error) {
	if len(bytes.TrimSpace(b)) == 0 {
		return map[string]any{}, nil
	}
	var raw any
	if err := yaml.Unmarshal(b, &raw); err != nil {
		return nil, fmt.Errorf("cascade: parse YAML: %w", err)
	}
	if raw == nil {
		return map[string]any{}, nil
	}
	norm := normalizeValue(raw)
	m, ok := norm.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("cascade: expected top-level mapping, got %T", norm)
	}
	return m, nil
}

// ParseFile reads and parses a YAML or JSON configuration file using ParseYAML.
func ParseFile(path string) (map[string]any, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("cascade: read %q: %w", path, err)
	}
	m, err := ParseYAML(b)
	if err != nil {
		return nil, fmt.Errorf("cascade: parse %q: %w", path, err)
	}
	return m, nil
}

// CloneMap returns a deep copy of m, normalizing any nested map[any]any to map[string]any.
func CloneMap(m map[string]any) map[string]any {
	if m == nil {
		return nil
	}
	out := make(map[string]any, len(m))
	for k, v := range m {
		out[k] = cloneValue(v)
	}
	return out
}

// UnwrapKey returns the nested mapping at m[key] if present, or m itself when
// key is absent. When key is the sole entry and its value is nil, it returns an
// empty mapping. Returned maps are deep copies.
func UnwrapKey(m map[string]any, key string) map[string]any {
	if m == nil {
		return nil
	}
	if key == "" {
		return CloneMap(m)
	}
	val, ok := m[key]
	if !ok {
		return CloneMap(m)
	}
	if val == nil && len(m) == 1 {
		return map[string]any{}
	}
	if sub, ok := normalizeValue(val).(map[string]any); ok {
		return CloneMap(sub)
	}
	return CloneMap(m)
}

func normalizeValue(v any) any {
	switch tv := v.(type) {
	case map[string]any:
		out := make(map[string]any, len(tv))
		for k, val := range tv {
			out[k] = normalizeValue(val)
		}
		return out
	case map[any]any:
		out := make(map[string]any, len(tv))
		for k, val := range tv {
			out[fmt.Sprint(k)] = normalizeValue(val)
		}
		return out
	case []any:
		out := make([]any, len(tv))
		for i, item := range tv {
			out[i] = normalizeValue(item)
		}
		return out
	default:
		return v
	}
}

func cloneValue(v any) any {
	switch tv := v.(type) {
	case map[string]any:
		return CloneMap(tv)
	case map[any]any:
		out := make(map[string]any, len(tv))
		for k, val := range tv {
			out[fmt.Sprint(k)] = cloneValue(val)
		}
		return out
	case []any:
		out := make([]any, len(tv))
		for i, item := range tv {
			out[i] = cloneValue(item)
		}
		return out
	case []string:
		out := make([]string, len(tv))
		copy(out, tv)
		return out
	case []int:
		out := make([]int, len(tv))
		copy(out, tv)
		return out
	case []float64:
		out := make([]float64, len(tv))
		copy(out, tv)
		return out
	case []bool:
		out := make([]bool, len(tv))
		copy(out, tv)
		return out
	default:
		return v
	}
}

// ExtractLayerDirectives extracts canonical final, narrow, and require paths from
// top-level meta-keys ("final", "narrow", "require") and schema.InlineDirectives.
func ExtractLayerDirectives(data map[string]any, schema Schema) (finalPaths, narrowPaths, requirePaths []string, err error) {
	if len(data) == 0 {
		return nil, nil, nil, nil
	}

	if v, ok := data["final"]; ok {
		paths, err := parseTopLevelDirective("final", v, true)
		if err != nil {
			return nil, nil, nil, err
		}
		finalPaths = append(finalPaths, paths...)
	}
	if v, ok := data["narrow"]; ok {
		paths, err := parseTopLevelDirective("narrow", v, true)
		if err != nil {
			return nil, nil, nil, err
		}
		narrowPaths = append(narrowPaths, paths...)
	}
	if v, ok := data["require"]; ok {
		paths, err := parseTopLevelDirective("require", v, false)
		if err != nil {
			return nil, nil, nil, err
		}
		requirePaths = append(requirePaths, paths...)
	}

	for _, dir := range schema.InlineDirectives {
		if dir.Path == "" {
			continue
		}
		switch dir.Mode {
		case ModeFinal, ModeNarrow, ModeRequire:
		default:
			return nil, nil, nil, fmt.Errorf("cascade: inline directive %q has unsupported mode %q", dir.Path, dir.Mode)
		}
		matches := findInlineMatches(data, strings.Split(dir.Path, "."), nil)
		for _, m := range matches {
			targets, err := evalInlineDirective(dir, m)
			if err != nil {
				return nil, nil, nil, err
			}
			switch dir.Mode {
			case ModeFinal:
				finalPaths = append(finalPaths, targets...)
			case ModeNarrow:
				narrowPaths = append(narrowPaths, targets...)
			case ModeRequire:
				requirePaths = append(requirePaths, targets...)
			}
		}
	}

	return dedupeStrings(finalPaths), dedupeStrings(narrowPaths), dedupeStrings(requirePaths), nil
}

func parseTopLevelDirective(name string, v any, allowBool bool) ([]string, error) {
	if v == nil {
		return nil, nil
	}
	if allowBool {
		if b, ok := v.(bool); ok {
			if b {
				return []string{"*"}, nil
			}
			return nil, nil
		}
	}
	items, ok, err := parseNonEmptyStringSlice(v)
	if err != nil {
		return nil, fmt.Errorf("cascade: directive %q: %w", name, err)
	}
	if !ok {
		if allowBool {
			return nil, fmt.Errorf("cascade: directive %q expects bool or string slice, got %T", name, v)
		}
		return nil, fmt.Errorf("cascade: directive %q expects string slice, got %T", name, v)
	}
	return items, nil
}

type inlineMatch struct {
	path     string
	value    any
	captures []string
}

func findInlineMatches(m map[string]any, segs []string, captures []string) []inlineMatch {
	if len(m) == 0 || len(segs) == 0 {
		return nil
	}
	head := segs[0]
	rest := segs[1:]

	var out []inlineMatch
	if head == "*" {
		for _, k := range sortedKeys(m) {
			nextCaps := append(append([]string(nil), captures...), k)
			val := m[k]
			if len(rest) == 0 {
				out = append(out, inlineMatch{path: k, value: val, captures: nextCaps})
				continue
			}
			if sub, ok := val.(map[string]any); ok {
				for _, child := range findInlineMatches(sub, rest, nextCaps) {
					child.path = k + "." + child.path
					out = append(out, child)
				}
			}
		}
		return out
	}

	val, exists := m[head]
	if !exists {
		return nil
	}
	if len(rest) == 0 {
		return []inlineMatch{{path: head, value: val, captures: captures}}
	}
	sub, ok := val.(map[string]any)
	if !ok {
		return nil
	}
	for _, child := range findInlineMatches(sub, rest, captures) {
		child.path = head + "." + child.path
		out = append(out, child)
	}
	return out
}

func evalInlineDirective(dir InlineDirective, m inlineMatch) ([]string, error) {
	if m.value == nil {
		return nil, nil
	}
	target := expandCaptures(dir.TargetPath, m.captures)
	if b, ok := m.value.(bool); ok {
		triggered := (dir.InvertBool && !b) || (!dir.InvertBool && b)
		if !triggered {
			return nil, nil
		}
		if target == "" {
			return []string{"*"}, nil
		}
		return []string{target}, nil
	}
	if dir.InvertBool {
		return nil, fmt.Errorf("cascade: inline directive %q expects bool, got %T", m.path, m.value)
	}
	items, ok, err := parseNonEmptyStringSlice(m.value)
	if err != nil {
		return nil, fmt.Errorf("cascade: inline directive %q: %w", m.path, err)
	}
	if !ok {
		return nil, fmt.Errorf("cascade: inline directive %q expects bool or string slice, got %T", m.path, m.value)
	}
	out := make([]string, 0, len(items))
	for _, item := range items {
		switch {
		case target == "" || target == "*":
			out = append(out, item)
		case item == "*":
			out = append(out, target)
		default:
			out = append(out, target+"."+item)
		}
	}
	return out, nil
}

func stripInlineDirectiveKeys(data map[string]any, dirs []InlineDirective) {
	for _, dir := range dirs {
		if !dir.StripFromEffective || dir.Path == "" {
			continue
		}
		stripPathPattern(data, strings.Split(dir.Path, "."))
	}
}

func stripPathPattern(m map[string]any, segs []string) bool {
	if len(m) == 0 || len(segs) == 0 {
		return false
	}
	head := segs[0]
	rest := segs[1:]
	changed := false

	if head == "*" {
		for _, k := range sortedKeys(m) {
			if len(rest) == 0 {
				delete(m, k)
				changed = true
				continue
			}
			if sub, ok := m[k].(map[string]any); ok {
				wasEmpty := len(sub) == 0
				if stripPathPattern(sub, rest) {
					changed = true
					if !wasEmpty && len(sub) == 0 {
						delete(m, k)
					}
				}
			}
		}
		return changed
	}

	val, exists := m[head]
	if !exists {
		return false
	}
	if len(rest) == 0 {
		delete(m, head)
		return true
	}
	sub, ok := val.(map[string]any)
	if !ok {
		return false
	}
	wasEmpty := len(sub) == 0
	if stripPathPattern(sub, rest) {
		if !wasEmpty && len(sub) == 0 {
			delete(m, head)
		}
		return true
	}
	return false
}

func expandCaptures(target string, captures []string) string {
	out := target
	for i, c := range captures {
		out = strings.ReplaceAll(out, "$"+strconv.Itoa(i+1), c)
	}
	return out
}

func parseNonEmptyStringSlice(v any) ([]string, bool, error) {
	switch tv := v.(type) {
	case []string:
		out := make([]string, 0, len(tv))
		for i, s := range tv {
			if s == "" {
				return nil, true, fmt.Errorf("element %d is empty", i)
			}
			out = append(out, s)
		}
		return out, true, nil
	case []any:
		out := make([]string, 0, len(tv))
		for i, raw := range tv {
			s, ok := raw.(string)
			if !ok {
				return nil, true, fmt.Errorf("element %d expects string, got %T", i, raw)
			}
			if s == "" {
				return nil, true, fmt.Errorf("element %d is empty", i)
			}
			out = append(out, s)
		}
		return out, true, nil
	default:
		return nil, false, nil
	}
}

func parseStringSlice(v any) ([]string, bool, error) {
	switch tv := v.(type) {
	case []string:
		out := make([]string, len(tv))
		copy(out, tv)
		return out, true, nil
	case []any:
		out := make([]string, 0, len(tv))
		for i, raw := range tv {
			s, ok := raw.(string)
			if !ok {
				return nil, true, fmt.Errorf("element %d expects string, got %T", i, raw)
			}
			out = append(out, s)
		}
		return out, true, nil
	default:
		return nil, false, nil
	}
}

func dedupeStrings(in []string) []string {
	if len(in) == 0 {
		return nil
	}
	seen := make(map[string]struct{}, len(in))
	out := make([]string, 0, len(in))
	for _, s := range in {
		if _, ok := seen[s]; ok {
			continue
		}
		seen[s] = struct{}{}
		out = append(out, s)
	}
	return out
}
