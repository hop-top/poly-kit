package cascade_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"hop.top/kit/go/core/config/cascade"
)

// Runs the shared corpus in contracts/cascade-v1. The vectors are the source
// of truth: a failure here means this implementation drifted from the contract,
// not that a vector should be edited to fit.

const cascadeConfDir = "../../../../contracts/cascade-v1"

var cascadeConfFiles = map[string]bool{
	"vectors.json": true,
}

type cascadeVectorFile struct {
	Version     string              `json:"version"`
	Description string              `json:"description"`
	Cases       []cascadeVectorCase `json:"cases"`
}

type cascadeVectorCase struct {
	Name              string                   `json:"name"`
	Description       string                   `json:"description"`
	Schema            cascadeVectorSchema      `json:"schema"`
	Layers            []cascadeVectorLayer     `json:"layers"`
	Expect            cascadeVectorExpect      `json:"expect"`
	ValidateOverrides []cascadeVectorOverrides `json:"validate_overrides"`
}

type cascadeVectorSchema struct {
	NonLeafForbidden []string                       `json:"non_leaf_forbidden"`
	NonLeafPolicy    string                         `json:"non_leaf_policy"`
	Fields           []cascadeVectorFieldRule       `json:"fields"`
	InlineDirectives []cascadeVectorInlineDirective `json:"inline_directives"`
}

type cascadeVectorFieldRule struct {
	Path          string   `json:"path"`
	Kind          string   `json:"kind"`
	Order         []string `json:"order"`
	Matcher       string   `json:"matcher"`
	DisallowEmpty bool     `json:"disallow_empty"`
	SelectorPath  string   `json:"selector_path"`
	AltMatchField string   `json:"alt_match_field"`
}

type cascadeVectorInlineDirective struct {
	Path               string `json:"path"`
	Mode               string `json:"mode"`
	TargetPath         string `json:"target_path"`
	InvertBool         bool   `json:"invert_bool"`
	StripFromEffective bool   `json:"strip_from_effective"`
}

type cascadeVectorLayer struct {
	Source  string         `json:"source"`
	Leaf    bool           `json:"leaf"`
	Data    map[string]any `json:"data"`
	YAML    *string        `json:"yaml"`
	Final   []string       `json:"final"`
	Narrow  []string       `json:"narrow"`
	Require []string       `json:"require"`
}

type cascadeVectorExpect struct {
	Error      *cascadeVectorError            `json:"error"`
	Effective  map[string]any                 `json:"effective"`
	Layers     []string                       `json:"layers"`
	FinalLocks map[string]string              `json:"final_locks"`
	NarrowedBy map[string]string              `json:"narrowed_by"`
	RequiredBy map[string]string              `json:"required_by"`
	Provenance map[string]cascade.FieldOrigin `json:"provenance"`
	Decisions  []cascadeVectorDecision        `json:"decisions"`
}

type cascadeVectorError struct {
	Kind       string `json:"kind"`
	Layer      string `json:"layer"`
	Key        string `json:"key"`
	Path       string `json:"path"`
	GovernedBy string `json:"governed_by"`
}

type cascadeVectorDecision struct {
	Kind       string `json:"kind"`
	Path       string `json:"path"`
	Layer      string `json:"layer"`
	GovernedBy string `json:"governed_by"`
}

type cascadeVectorOverrides struct {
	Name      string                    `json:"name"`
	Overrides []cascadeVectorOverride   `json:"overrides"`
	OK        bool                      `json:"ok"`
	Error     *cascadeVectorOverrideErr `json:"error"`
}

type cascadeVectorOverride struct {
	Flag  string `json:"flag"`
	Path  string `json:"path"`
	Op    string `json:"op"`
	Value any    `json:"value"`
}

type cascadeVectorOverrideErr struct {
	Kind       string `json:"kind"`
	Flag       string `json:"flag"`
	Path       string `json:"path"`
	Mode       string `json:"mode"`
	GovernedBy string `json:"governed_by"`
}

func TestConformanceCascade(t *testing.T) {
	checkAllCascadeCorpusFilesConsumed(t)

	raw, err := os.ReadFile(filepath.Join(filepath.FromSlash(cascadeConfDir), "vectors.json"))
	if err != nil {
		t.Fatalf("read vectors.json: %v", err)
	}
	var corpus cascadeVectorFile
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&corpus); err != nil {
		t.Fatalf("decode vectors.json: %v", err)
	}
	if corpus.Version != "v1" {
		t.Fatalf("version = %q, want %q", corpus.Version, "v1")
	}
	if corpus.Description == "" {
		t.Fatal("description must be non-empty")
	}
	if len(corpus.Cases) == 0 {
		t.Fatal("vectors.json contains no cases")
	}

	seenNames := make(map[string]bool, len(corpus.Cases))
	for _, tc := range corpus.Cases {
		if tc.Name == "" {
			t.Fatal("case has empty name")
		}
		if seenNames[tc.Name] {
			t.Fatalf("duplicate case name %q", tc.Name)
		}
		seenNames[tc.Name] = true

		t.Run(tc.Name, func(t *testing.T) {
			runCascadeVectorCase(t, tc)
		})
	}
}

func checkAllCascadeCorpusFilesConsumed(t *testing.T) {
	t.Helper()
	entries, err := os.ReadDir(filepath.FromSlash(cascadeConfDir))
	if err != nil {
		t.Fatalf("read corpus dir: %v", err)
	}
	seen := make(map[string]bool)
	for _, e := range entries {
		if e.IsDir() || filepath.Ext(e.Name()) != ".json" {
			continue
		}
		seen[e.Name()] = true
		if !cascadeConfFiles[e.Name()] {
			t.Errorf("unconsumed corpus file %s", e.Name())
		}
	}
	for name := range cascadeConfFiles {
		if !seen[name] {
			t.Errorf("registered corpus file %s is missing", name)
		}
	}
}

func runCascadeVectorCase(t *testing.T, tc cascadeVectorCase) {
	t.Helper()
	schema := buildVectorSchema(t, tc.Schema)
	layers, parseErr := buildVectorLayers(t, tc.Layers)

	if tc.Expect.Error != nil {
		if len(tc.ValidateOverrides) > 0 {
			t.Fatal("error case must not define validate_overrides")
		}
		if parseErr != nil {
			assertCascadeError(t, parseErr, true, tc.Expect.Error)
			return
		}
		res, err := cascade.Resolve(layers, schema)
		if err == nil {
			t.Fatalf("Resolve succeeded (%+v), want error kind %q", res, tc.Expect.Error.Kind)
		}
		assertCascadeError(t, err, false, tc.Expect.Error)
		return
	}

	if parseErr != nil {
		t.Fatalf("unexpected ParseYAML error: %v", parseErr)
	}

	res, err := cascade.Resolve(layers, schema)
	if err != nil {
		t.Fatalf("Resolve unexpected error: %v", err)
	}

	assertEffectiveEqual(t, res.Effective, tc.Expect.Effective)
	assertStringSliceEqual(t, "layers", res.Layers, tc.Expect.Layers)
	assertStringMapEqual(t, "final_locks", res.Locks, tc.Expect.FinalLocks)
	assertStringMapEqual(t, "narrowed_by", res.NarrowedBy, tc.Expect.NarrowedBy)
	assertStringMapEqual(t, "required_by", res.RequiredBy, tc.Expect.RequiredBy)
	assertProvenanceEqual(t, res.Provenance, tc.Expect.Provenance)
	assertDecisionsEqual(t, res.Decisions, tc.Expect.Decisions)

	for _, ovCase := range tc.ValidateOverrides {
		t.Run("override/"+ovCase.Name, func(t *testing.T) {
			runOverrideVectorCase(t, res, schema, ovCase)
		})
	}
}

func buildVectorSchema(t *testing.T, vs cascadeVectorSchema) cascade.Schema {
	t.Helper()
	var policy cascade.NonLeafPolicy
	switch vs.NonLeafPolicy {
	case "", "reject":
		policy = cascade.NonLeafReject
	case "strip":
		policy = cascade.NonLeafStrip
	default:
		t.Fatalf("unknown non_leaf_policy %q", vs.NonLeafPolicy)
	}

	fields := make([]cascade.FieldRule, 0, len(vs.Fields))
	for _, f := range vs.Fields {
		kind := cascade.FieldKind(f.Kind)
		switch kind {
		case "", cascade.KindScalar, cascade.KindOrderedEnum, cascade.KindOrderedBool,
			cascade.KindCeiling, cascade.KindSet, cascade.KindCatalogMap:
		default:
			t.Fatalf("unknown field kind %q on %q", f.Kind, f.Path)
		}
		rule := cascade.FieldRule{
			Path:          f.Path,
			Kind:          kind,
			Order:         f.Order,
			Match:         buildSetMatcher(t, f.Matcher),
			DisallowEmpty: f.DisallowEmpty,
			SelectorPath:  f.SelectorPath,
			AltMatchField: f.AltMatchField,
		}
		fields = append(fields, rule)
	}

	dirs := make([]cascade.InlineDirective, 0, len(vs.InlineDirectives))
	for _, d := range vs.InlineDirectives {
		mode := cascade.Mode(d.Mode)
		switch mode {
		case cascade.ModeFinal, cascade.ModeNarrow, cascade.ModeRequire:
		default:
			t.Fatalf("unknown inline directive mode %q on %q", d.Mode, d.Path)
		}
		dirs = append(dirs, cascade.InlineDirective{
			Path:               d.Path,
			Mode:               mode,
			TargetPath:         d.TargetPath,
			InvertBool:         d.InvertBool,
			StripFromEffective: d.StripFromEffective,
		})
	}

	return cascade.Schema{
		NonLeafForbidden: vs.NonLeafForbidden,
		NonLeafPolicy:    policy,
		Fields:           fields,
		InlineDirectives: dirs,
	}
}

func buildSetMatcher(t *testing.T, name string) func(pattern, value string) bool {
	t.Helper()
	switch name {
	case "", "exact":
		return nil
	case "prefix":
		return func(pattern, value string) bool {
			return strings.HasPrefix(value, pattern)
		}
	case "glob":
		return globMatch
	default:
		t.Fatalf("unknown set matcher %q", name)
		return nil
	}
}

func globMatch(pattern, value string) bool {
	if !strings.Contains(pattern, "*") {
		return pattern == value
	}
	parts := strings.Split(pattern, "*")
	if !strings.HasPrefix(value, parts[0]) {
		return false
	}
	rest := value[len(parts[0]):]
	for _, part := range parts[1 : len(parts)-1] {
		idx := strings.Index(rest, part)
		if idx < 0 {
			return false
		}
		rest = rest[idx+len(part):]
	}
	return strings.HasSuffix(rest, parts[len(parts)-1])
}

func buildVectorLayers(t *testing.T, rawLayers []cascadeVectorLayer) ([]cascade.Layer, error) {
	t.Helper()
	layers := make([]cascade.Layer, 0, len(rawLayers))
	for _, rl := range rawLayers {
		if rl.YAML != nil && rl.Data != nil {
			t.Fatalf("layer %q cannot specify both yaml and data", rl.Source)
		}
		var data map[string]any
		if rl.YAML != nil {
			parsed, err := cascade.ParseYAML([]byte(*rl.YAML))
			if err != nil {
				return nil, err
			}
			data = parsed
		} else {
			data = rl.Data
		}
		layers = append(layers, cascade.Layer{
			Source:  rl.Source,
			Leaf:    rl.Leaf,
			Data:    data,
			Final:   rl.Final,
			Narrow:  rl.Narrow,
			Require: rl.Require,
		})
	}
	return layers, nil
}

func assertCascadeError(t *testing.T, err error, fromParse bool, want *cascadeVectorError) {
	t.Helper()
	switch want.Kind {
	case "forbidden_key":
		var fe *cascade.ForbiddenKeyError
		if !errors.As(err, &fe) {
			t.Fatalf("error %v is not *ForbiddenKeyError", err)
		}
		if fe.Layer != want.Layer || fe.Key != want.Key {
			t.Fatalf("ForbiddenKeyError = {layer:%q key:%q}, want {layer:%q key:%q}",
				fe.Layer, fe.Key, want.Layer, want.Key)
		}
	case "narrow_empty":
		var ne *cascade.NarrowEmptyError
		if !errors.As(err, &ne) {
			t.Fatalf("error %v is not *NarrowEmptyError", err)
		}
		if ne.Layer != want.Layer || ne.Path != want.Path || ne.GovernedBy != want.GovernedBy {
			t.Fatalf("NarrowEmptyError = {layer:%q path:%q governed_by:%q}, want {layer:%q path:%q governed_by:%q}",
				ne.Layer, ne.Path, ne.GovernedBy, want.Layer, want.Path, want.GovernedBy)
		}
	case "parse_error":
		var fe *cascade.ForbiddenKeyError
		var ne *cascade.NarrowEmptyError
		if errors.As(err, &fe) || errors.As(err, &ne) {
			t.Fatalf("expected parse_error, got typed lattice error %T: %v", err, err)
		}
	case "resolve_error":
		if fromParse {
			t.Fatalf("expected resolve_error, got ParseYAML error: %v", err)
		}
		var fe *cascade.ForbiddenKeyError
		var ne *cascade.NarrowEmptyError
		if errors.As(err, &fe) || errors.As(err, &ne) {
			t.Fatalf("expected resolve_error, got typed lattice error %T: %v", err, err)
		}
	default:
		t.Fatalf("unknown expected error kind %q", want.Kind)
	}
}

func runOverrideVectorCase(t *testing.T, res *cascade.Result, schema cascade.Schema, tc cascadeVectorOverrides) {
	t.Helper()
	overrides := make([]cascade.Override, 0, len(tc.Overrides))
	for _, ov := range tc.Overrides {
		overrides = append(overrides, cascade.Override{
			Flag:  ov.Flag,
			Path:  ov.Path,
			Op:    cascade.OverrideOp(ov.Op),
			Value: ov.Value,
		})
	}

	err := cascade.ValidateOverrides(res, schema, overrides)
	if tc.OK {
		if tc.Error != nil {
			t.Fatal("ok override case must not define error")
		}
		if err != nil {
			t.Fatalf("ValidateOverrides unexpected error: %v", err)
		}
		return
	}

	if tc.Error == nil {
		t.Fatal("failing override case must define error")
	}
	if tc.Error.Kind != "override_error" {
		t.Fatalf("override error kind = %q, want %q", tc.Error.Kind, "override_error")
	}
	var ovErr *cascade.OverrideError
	if !errors.As(err, &ovErr) {
		t.Fatalf("ValidateOverrides error = %v, want *OverrideError", err)
	}
	if ovErr.Flag != tc.Error.Flag ||
		ovErr.Path != tc.Error.Path ||
		string(ovErr.Mode) != tc.Error.Mode ||
		ovErr.GovernedBy != tc.Error.GovernedBy {
		t.Fatalf("OverrideError = {flag:%q path:%q mode:%q governed_by:%q}, want {flag:%q path:%q mode:%q governed_by:%q}",
			ovErr.Flag, ovErr.Path, ovErr.Mode, ovErr.GovernedBy,
			tc.Error.Flag, tc.Error.Path, tc.Error.Mode, tc.Error.GovernedBy)
	}
	if ovErr.Error() == "" {
		t.Fatal("OverrideError.Error() must be non-empty")
	}
}

func assertEffectiveEqual(t *testing.T, got, want map[string]any) {
	t.Helper()
	if want == nil {
		want = map[string]any{}
	}
	gotNorm := normalizeJSONValue(t, got)
	wantNorm := normalizeJSONValue(t, want)
	if !reflect.DeepEqual(gotNorm, wantNorm) {
		gotJSON, _ := json.MarshalIndent(gotNorm, "", "  ")
		wantJSON, _ := json.MarshalIndent(wantNorm, "", "  ")
		t.Errorf("effective mismatch:\ngot:\n%s\nwant:\n%s", gotJSON, wantJSON)
	}
}

func normalizeJSONValue(t *testing.T, v any) any {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("marshal value for comparison: %v", err)
	}
	var out any
	if err := json.Unmarshal(b, &out); err != nil {
		t.Fatalf("unmarshal normalized value: %v", err)
	}
	return out
}

func assertStringSliceEqual(t *testing.T, field string, got, want []string) {
	t.Helper()
	if got == nil {
		got = []string{}
	}
	if want == nil {
		want = []string{}
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("%s = %v, want %v", field, got, want)
	}
}

func assertStringMapEqual(t *testing.T, field string, got, want map[string]string) {
	t.Helper()
	if got == nil {
		got = map[string]string{}
	}
	if want == nil {
		want = map[string]string{}
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("%s = %v, want %v", field, got, want)
	}
}

func assertProvenanceEqual(t *testing.T, got, want map[string]cascade.FieldOrigin) {
	t.Helper()
	if got == nil {
		got = map[string]cascade.FieldOrigin{}
	}
	if want == nil {
		want = map[string]cascade.FieldOrigin{}
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("provenance mismatch:\ngot:  %+v\nwant: %+v", got, want)
	}
}

func assertDecisionsEqual(t *testing.T, got []cascade.Decision, want []cascadeVectorDecision) {
	t.Helper()
	gotSummary := make([]cascadeVectorDecision, 0, len(got))
	for _, d := range got {
		if d.Reason == "" {
			t.Errorf("decision %+v has empty Reason", d)
		}
		gotSummary = append(gotSummary, cascadeVectorDecision{
			Kind:       string(d.Kind),
			Path:       d.Path,
			Layer:      d.Layer,
			GovernedBy: d.GovernedBy,
		})
	}
	if want == nil {
		want = []cascadeVectorDecision{}
	}
	if !reflect.DeepEqual(gotSummary, want) {
		t.Errorf("decisions mismatch:\ngot:  %+v\nwant: %+v", gotSummary, want)
	}
}
