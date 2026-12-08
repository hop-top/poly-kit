package cascade_test

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"hop.top/kit/go/core/config/cascade"
)

func mustParseYAML(t *testing.T, src string) map[string]any {
	t.Helper()
	m, err := cascade.ParseYAML([]byte(src))
	if err != nil {
		t.Fatalf("ParseYAML failed: %v", err)
	}
	return m
}

func TestParseYAMLAndFile(t *testing.T) {
	t.Run("empty and null documents", func(t *testing.T) {
		for _, in := range []string{"", "   \n# comment\n", "null\n", "~\n"} {
			m, err := cascade.ParseYAML([]byte(in))
			if err != nil {
				t.Fatalf("ParseYAML(%q) error = %v", in, err)
			}
			if m == nil || len(m) != 0 {
				t.Fatalf("ParseYAML(%q) = %#v, want empty non-nil map", in, m)
			}
		}
	})

	t.Run("non-mapping top-level fails", func(t *testing.T) {
		if _, err := cascade.ParseYAML([]byte("- a\n- b\n")); err == nil {
			t.Fatal("expected error for top-level sequence")
		}
		if _, err := cascade.ParseYAML([]byte(`"scalar"`)); err == nil {
			t.Fatal("expected error for top-level scalar")
		}
	})

	t.Run("JSON and non-string YAML keys normalize", func(t *testing.T) {
		m, err := cascade.ParseYAML([]byte(`{"flag": false, "count": 0, "empty": "", "nilval": null}`))
		if err != nil {
			t.Fatalf("ParseYAML JSON error: %v", err)
		}
		if v, ok := m["flag"]; !ok || v != false {
			t.Fatalf("flag = %#v (ok=%v), want false", v, ok)
		}
		if v, ok := m["count"]; !ok || v != 0 {
			t.Fatalf("count = %#v (ok=%v), want 0", v, ok)
		}
		if v, ok := m["empty"]; !ok || v != "" {
			t.Fatalf("empty = %#v (ok=%v), want empty string", v, ok)
		}
		if v, ok := m["nilval"]; !ok || v != nil {
			t.Fatalf("nilval = %#v (ok=%v), want nil", v, ok)
		}

		// Non-string YAML mapping key normalizes to string key.
		nonStr, err := cascade.ParseYAML([]byte("nested:\n  123: numeric-key\n"))
		if err != nil {
			t.Fatalf("ParseYAML non-string key error: %v", err)
		}
		nested, ok := nonStr["nested"].(map[string]any)
		if !ok {
			t.Fatalf("nested = %T, want map[string]any", nonStr["nested"])
		}
		if nested["123"] != "numeric-key" {
			t.Fatalf("nested[123] = %#v, want numeric-key", nested["123"])
		}
	})

	t.Run("ParseFile reads file and reports missing path", func(t *testing.T) {
		dir := t.TempDir()
		p := filepath.Join(dir, "layer.yaml")
		if err := os.WriteFile(p, []byte("a: 1\nb: false\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		m, err := cascade.ParseFile(p)
		if err != nil {
			t.Fatalf("ParseFile error: %v", err)
		}
		if m["a"] != 1 || m["b"] != false {
			t.Fatalf("unexpected ParseFile output: %#v", m)
		}
		if _, err := cascade.ParseFile(filepath.Join(dir, "missing.yaml")); err == nil {
			t.Fatal("expected error for missing file")
		}
	})

	t.Run("CloneMap and UnwrapKey do not alias inputs", func(t *testing.T) {
		orig := map[string]any{
			"policy": map[string]any{
				"items": []any{"a", "b"},
				"nested": map[any]any{
					1: "one",
				},
			},
		}
		cloned := cascade.CloneMap(orig)
		cloned["policy"].(map[string]any)["items"].([]any)[0] = "changed"
		if orig["policy"].(map[string]any)["items"].([]any)[0] != "a" {
			t.Fatal("CloneMap aliased slice")
		}

		unwrapped := cascade.UnwrapKey(orig, "policy")
		if unwrapped["nested"].(map[string]any)["1"] != "one" {
			t.Fatalf("UnwrapKey did not normalize nested map: %#v", unwrapped)
		}
		passthrough := cascade.UnwrapKey(orig, "missing")
		if _, ok := passthrough["policy"]; !ok {
			t.Fatalf("UnwrapKey with missing key should return cloned input, got %#v", passthrough)
		}
		emptyWrapped := cascade.UnwrapKey(map[string]any{"policy": nil}, "policy")
		if len(emptyWrapped) != 0 {
			t.Fatalf("UnwrapKey on empty wrapped section = %#v, want empty map", emptyWrapped)
		}
	})
}

func TestRawYAMLZeroValuePreservationVsInheritance(t *testing.T) {
	outer := mustParseYAML(t, `
debug: true
retries: 5
prefix: "svc-"
extra: "keep-me"
note: "present"
`)
	inner := mustParseYAML(t, `
debug: false
retries: 0
prefix: ""
note: null
`)

	res, err := cascade.Resolve([]cascade.Layer{
		{Source: "outer", Data: outer},
		{Source: "inner", Leaf: true, Data: inner},
	}, cascade.Schema{})
	if err != nil {
		t.Fatalf("Resolve error: %v", err)
	}

	if got := res.Effective["debug"]; got != false {
		t.Fatalf("debug = %#v, want false", got)
	}
	if got := res.Effective["retries"]; got != 0 {
		t.Fatalf("retries = %#v, want 0", got)
	}
	if got := res.Effective["prefix"]; got != "" {
		t.Fatalf("prefix = %#v, want empty string", got)
	}
	if got, exists := res.Effective["note"]; !exists || got != nil {
		t.Fatalf("note = %#v (exists=%v), want explicit nil", got, exists)
	}
	if got := res.Effective["extra"]; got != "keep-me" {
		t.Fatalf("extra = %#v, want inherited keep-me", got)
	}

	if res.Provenance["debug"].WinningLayer != "inner" {
		t.Fatalf("debug provenance = %+v", res.Provenance["debug"])
	}
	if res.Provenance["extra"].WinningLayer != "outer" {
		t.Fatalf("extra provenance = %+v", res.Provenance["extra"])
	}
}

func TestExtractLayerDirectives(t *testing.T) {
	schema := cascade.Schema{
		InlineDirectives: []cascade.InlineDirective{
			{Path: "pods.final", Mode: cascade.ModeFinal, TargetPath: "pods"},
			{Path: "pods.items.*.final", Mode: cascade.ModeFinal, TargetPath: "pods.items.$1"},
			{Path: "pods.allow_unlisted", Mode: cascade.ModeNarrow, TargetPath: "pods.items", InvertBool: true},
		},
	}

	data := mustParseYAML(t, `
final:
  - security.sandbox
narrow: true
require:
  - tools.deny
pods:
  final:
    - default
  allow_unlisted: false
  items:
    worker:
      image: alpine:3.20
      final: true
    web:
      image: nginx:1.27
      final:
        - image
`)

	fin, nar, req, err := cascade.ExtractLayerDirectives(data, schema)
	if err != nil {
		t.Fatalf("ExtractLayerDirectives error: %v", err)
	}

	wantFin := []string{"security.sandbox", "pods.default", "pods.items.web.image", "pods.items.worker"}
	wantNar := []string{"*", "pods.items"}
	wantReq := []string{"tools.deny"}

	if !reflect.DeepEqual(fin, wantFin) {
		t.Fatalf("final = %v, want %v", fin, wantFin)
	}
	if !reflect.DeepEqual(nar, wantNar) {
		t.Fatalf("narrow = %v, want %v", nar, wantNar)
	}
	if !reflect.DeepEqual(req, wantReq) {
		t.Fatalf("require = %v, want %v", req, wantReq)
	}

	// Bool true/false for top-level final.
	finTrue, _, _, err := cascade.ExtractLayerDirectives(map[string]any{"final": true}, cascade.Schema{})
	if err != nil || !reflect.DeepEqual(finTrue, []string{"*"}) {
		t.Fatalf("final:true -> (%v, %v), want [*]", finTrue, err)
	}
	finFalse, _, _, err := cascade.ExtractLayerDirectives(map[string]any{"final": false}, cascade.Schema{})
	if err != nil || len(finFalse) != 0 {
		t.Fatalf("final:false -> (%v, %v), want empty", finFalse, err)
	}

	// Error cases for malformed directives.
	badInputs := []map[string]any{
		{"final": 42},
		{"final": "single-string"},
		{"final": []any{"ok", ""}},
		{"final": []any{123}},
		{"narrow": map[string]any{"a": 1}},
		{"require": true},
		{"require": []any{""}},
		{"pods": map[string]any{"allow_unlisted": "no"}},
		{"pods": map[string]any{"final": 99}},
	}
	for i, bad := range badInputs {
		if _, _, _, err := cascade.ExtractLayerDirectives(bad, schema); err == nil {
			t.Errorf("case %d (%#v): expected error, got nil", i, bad)
		}
	}
}

func TestModeFinalLockingAndSiblings(t *testing.T) {
	res, err := cascade.Resolve([]cascade.Layer{
		{
			Source: "wsm",
			Data: mustParseYAML(t, `
final:
  - pods.default
pods:
  default: worker-v1
  extra: initial
`),
		},
		{
			Source: "squad",
			Data: mustParseYAML(t, `
pods:
  default: attacker-pod
  extra: squad-override
`),
		},
		{
			Source: "profile",
			Leaf:   true,
			Data: mustParseYAML(t, `
pods: null
`),
		},
	}, cascade.Schema{})
	if err != nil {
		t.Fatalf("Resolve error: %v", err)
	}

	pods := res.Effective["pods"].(map[string]any)
	if pods["default"] != "worker-v1" {
		t.Fatalf("pods.default = %v, want worker-v1", pods["default"])
	}
	if pods["extra"] != "squad-override" {
		t.Fatalf("pods.extra = %v, want squad-override", pods["extra"])
	}
	if res.LockedBy("pods.default") != "wsm" {
		t.Fatalf("LockedBy(pods.default) = %q, want wsm", res.LockedBy("pods.default"))
	}
	if res.LockedBy("pods.default.sub") != "wsm" {
		t.Fatalf("LockedBy(pods.default.sub) = %q, want wsm", res.LockedBy("pods.default.sub"))
	}
	if res.LockedBy("pods.default2") != "" {
		t.Fatalf("LockedBy(pods.default2) = %q, want empty", res.LockedBy("pods.default2"))
	}

	var ignored []cascade.Decision
	for _, d := range res.Decisions {
		if d.Kind == cascade.DecisionIgnoredFinal {
			ignored = append(ignored, d)
		}
	}
	if len(ignored) != 2 {
		t.Fatalf("expected 2 DecisionIgnoredFinal decisions (field + null wipe), got %+v", ignored)
	}
}

func TestModeFinalRootStarLock(t *testing.T) {
	res, err := cascade.Resolve([]cascade.Layer{
		{
			Source: "org",
			Data:   mustParseYAML(t, "final: true\nmode: locked\n"),
		},
		{
			Source: "leaf",
			Leaf:   true,
			Data:   mustParseYAML(t, "mode: changed\nother: added\n"),
		},
	}, cascade.Schema{})
	if err != nil {
		t.Fatalf("Resolve error: %v", err)
	}
	if res.Effective["mode"] != "locked" {
		t.Fatalf("mode = %v, want locked", res.Effective["mode"])
	}
	if _, exists := res.Effective["other"]; exists {
		t.Fatalf("other should be ignored under final:true, got %v", res.Effective["other"])
	}
	if res.LockedBy("anything.at.all") != "org" {
		t.Fatalf("LockedBy(*) = %q, want org", res.LockedBy("anything.at.all"))
	}
}

func TestModeNarrowOrderedEnum(t *testing.T) {
	schema := cascade.Schema{
		Fields: []cascade.FieldRule{
			{
				Path:  "security.isolation",
				Kind:  cascade.KindOrderedEnum,
				Order: []string{"none", "process", "platform", "container", "pod"},
			},
		},
	}

	res, err := cascade.Resolve([]cascade.Layer{
		{
			Source: "wsm",
			Data:   mustParseYAML(t, "security:\n  isolation: process\nnarrow: [security.isolation]\n"),
		},
		{
			Source: "squad",
			Data:   mustParseYAML(t, "security:\n  isolation: container\n"),
		},
		{
			Source: "sub-squad",
			Data:   mustParseYAML(t, "security:\n  isolation: platform\n"),
		},
		{
			Source: "profile",
			Leaf:   true,
			Data:   mustParseYAML(t, "security:\n  isolation: pod\n"),
		},
	}, schema)
	if err != nil {
		t.Fatalf("Resolve error: %v", err)
	}

	sec := res.Effective["security"].(map[string]any)
	if sec["isolation"] != "pod" {
		t.Fatalf("security.isolation = %v, want pod", sec["isolation"])
	}
	if res.Provenance["security.isolation"].WinningLayer != "profile" ||
		res.Provenance["security.isolation"].Mode != cascade.ModeNarrow ||
		res.Provenance["security.isolation"].GovernedBy != "wsm" {
		t.Fatalf("unexpected provenance: %+v", res.Provenance["security.isolation"])
	}

	// Verify sub-squad downgrade from container -> platform was clamped.
	foundClamp := false
	for _, d := range res.Decisions {
		if d.Kind == cascade.DecisionClampedNarrow && d.Layer == "sub-squad" && d.Path == "security.isolation" && d.GovernedBy == "wsm" {
			foundClamp = true
		}
	}
	if !foundClamp {
		t.Fatalf("expected sub-squad enum clamp decision, got %+v", res.Decisions)
	}

	// Verify direct downgrade below floor is clamped when no later layer tightens.
	resClamped, err := cascade.Resolve([]cascade.Layer{
		{Source: "wsm", Data: mustParseYAML(t, "security:\n  isolation: container\nnarrow: [security.isolation]\n")},
		{Source: "profile", Leaf: true, Data: mustParseYAML(t, "security:\n  isolation: none\n")},
	}, schema)
	if err != nil {
		t.Fatalf("Resolve clamped error: %v", err)
	}
	if resClamped.Effective["security"].(map[string]any)["isolation"] != "container" {
		t.Fatalf("expected enum floor clamp to container, got %v", resClamped.Effective["security"])
	}

	// Unknown token must fail.
	_, err = cascade.Resolve([]cascade.Layer{
		{Source: "wsm", Data: mustParseYAML(t, "security:\n  isolation: process\nnarrow: [security.isolation]\n")},
		{Source: "profile", Leaf: true, Data: mustParseYAML(t, "security:\n  isolation: hypervisor\n")},
	}, schema)
	if err == nil {
		t.Fatal("expected error for unknown enum token")
	}
}

func TestModeNarrowOrderedBool(t *testing.T) {
	schema := cascade.Schema{
		Fields: []cascade.FieldRule{
			{Path: "security.read_only_root", Kind: cascade.KindOrderedBool},
		},
	}

	res, err := cascade.Resolve([]cascade.Layer{
		{Source: "wsm", Data: mustParseYAML(t, "security:\n  read_only_root: false\nnarrow: [security.read_only_root]\n")},
		{Source: "squad", Data: mustParseYAML(t, "security:\n  read_only_root: true\n")},
		{Source: "profile", Leaf: true, Data: mustParseYAML(t, "security:\n  read_only_root: false\n")},
	}, schema)
	if err != nil {
		t.Fatalf("Resolve error: %v", err)
	}
	if res.Effective["security"].(map[string]any)["read_only_root"] != true {
		t.Fatalf("read_only_root = %v, want true", res.Effective["security"])
	}
	if len(res.Decisions) != 1 || res.Decisions[0].Kind != cascade.DecisionClampedNarrow || res.Decisions[0].Layer != "profile" {
		t.Fatalf("unexpected decisions: %+v", res.Decisions)
	}
}

func TestModeNarrowCeilingNumericAndDuration(t *testing.T) {
	schema := cascade.Schema{
		Fields: []cascade.FieldRule{
			{Path: "limits.max_usd", Kind: cascade.KindCeiling},
			{Path: "limits.timeout", Kind: cascade.KindCeiling},
		},
	}

	res, err := cascade.Resolve([]cascade.Layer{
		{
			Source: "wsm",
			Data:   mustParseYAML(t, "limits:\n  max_usd: 100\n  timeout: 10m\nnarrow: [limits.max_usd, limits.timeout]\n"),
		},
		{
			Source: "squad",
			Data:   mustParseYAML(t, "limits:\n  max_usd: 40.5\n  timeout: 3m\n"),
		},
		{
			Source: "sub-squad",
			Data:   mustParseYAML(t, "limits:\n  max_usd: 80\n  timeout: 5m\n"),
		},
		{
			Source: "profile",
			Leaf:   true,
			Data:   mustParseYAML(t, "limits:\n  max_usd: 0\n  timeout: 0s\n"),
		},
	}, schema)
	if err != nil {
		t.Fatalf("Resolve error: %v", err)
	}

	lim := res.Effective["limits"].(map[string]any)
	if lim["max_usd"] != 40.5 {
		t.Fatalf("max_usd = %#v, want 40.5", lim["max_usd"])
	}
	if lim["timeout"] != "3m" {
		t.Fatalf("timeout = %#v, want 3m", lim["timeout"])
	}
	if len(res.Decisions) != 4 {
		t.Fatalf("expected 4 clamp decisions (2 higher + 2 zero), got %d: %+v", len(res.Decisions), res.Decisions)
	}
}

func TestModeNarrowSetAndDisallowEmpty(t *testing.T) {
	globMatch := func(pattern, value string) bool {
		if strings.HasPrefix(pattern, "*.") {
			return strings.HasSuffix(value, pattern[1:])
		}
		return pattern == value
	}

	schema := cascade.Schema{
		Fields: []cascade.FieldRule{
			{Path: "net.allow", Kind: cascade.KindSet, Match: globMatch, DisallowEmpty: true},
			{Path: "tags.allow", Kind: cascade.KindSet},
		},
	}

	res, err := cascade.Resolve([]cascade.Layer{
		{
			Source: "wsm",
			Data:   mustParseYAML(t, "net:\n  allow: ['*.example.com', 'api.github.com']\ntags:\n  allow: [prod, staging]\nnarrow: [net.allow, tags.allow]\n"),
		},
		{
			Source: "squad",
			Data:   mustParseYAML(t, "net:\n  allow: ['docs.example.com', 'evil.org', 'docs.example.com', 'api.github.com']\ntags:\n  allow: [dev]\n"),
		},
	}, schema)
	if err != nil {
		t.Fatalf("Resolve error: %v", err)
	}

	netAllow := res.Effective["net"].(map[string]any)["allow"]
	if !reflect.DeepEqual(netAllow, []string{"docs.example.com", "api.github.com"}) {
		t.Fatalf("net.allow = %#v", netAllow)
	}
	tagsAllow := res.Effective["tags"].(map[string]any)["allow"]
	if !reflect.DeepEqual(tagsAllow, []string{}) {
		t.Fatalf("tags.allow = %#v, want empty slice", tagsAllow)
	}

	// DisallowEmpty returns *NarrowEmptyError.
	_, err = cascade.Resolve([]cascade.Layer{
		{Source: "wsm", Data: mustParseYAML(t, "net:\n  allow: ['*.example.com']\nnarrow: [net.allow]\n")},
		{Source: "profile", Leaf: true, Data: mustParseYAML(t, "net:\n  allow: ['evil.org']\n")},
	}, schema)
	var emptyErr *cascade.NarrowEmptyError
	if !errors.As(err, &emptyErr) {
		t.Fatalf("expected *NarrowEmptyError, got %v", err)
	}
	if emptyErr.Layer != "profile" || emptyErr.Path != "net.allow" || emptyErr.GovernedBy != "wsm" {
		t.Fatalf("unexpected NarrowEmptyError: %+v", emptyErr)
	}
}

func TestModeNarrowCatalogMapAndSelector(t *testing.T) {
	schema := cascade.Schema{
		Fields: []cascade.FieldRule{
			{
				Path:          "llm.options",
				Kind:          cascade.KindCatalogMap,
				SelectorPath:  "llm.default_model",
				AltMatchField: "model",
			},
			{
				Path: "llm.options.*.max_tokens",
				Kind: cascade.KindCeiling,
			},
		},
		InlineDirectives: []cascade.InlineDirective{
			{Path: "llm.options.*.final", Mode: cascade.ModeFinal, TargetPath: "llm.options.$1", StripFromEffective: true},
		},
	}

	res, err := cascade.Resolve([]cascade.Layer{
		{
			Source: "wsm",
			Data: mustParseYAML(t, `
narrow: [llm.options]
llm:
  default_model: smart
  options:
    fast:
      model: fast-v1
      temp: 0.2
      max_tokens: 4096
      final: [model]
    smart:
      model: smart-v2
      temp: 0.4
      max_tokens: 8192
`),
		},
		{
			Source: "squad",
			Data: mustParseYAML(t, `
llm:
  default_model: rogue
  options:
    fast:
      model: rogue-v9
      temp: 0.1
      max_tokens: 2048
    rogue:
      model: rogue-v9
`),
		},
		{
			Source: "profile",
			Leaf:   true,
			Data: mustParseYAML(t, `
llm:
  default_model: fast-v1
`),
		},
	}, schema)
	if err != nil {
		t.Fatalf("Resolve error: %v", err)
	}

	llm := res.Effective["llm"].(map[string]any)
	opts := llm["options"].(map[string]any)
	if _, exists := opts["rogue"]; exists {
		t.Fatal("unlisted catalog key rogue should have been dropped")
	}
	fast := opts["fast"].(map[string]any)
	if fast["model"] != "fast-v1" {
		t.Fatalf("locked catalog subfield fast.model = %v, want fast-v1", fast["model"])
	}
	if fast["temp"] != 0.1 {
		t.Fatalf("unlocked catalog subfield fast.temp = %v, want 0.1", fast["temp"])
	}
	if fast["max_tokens"] != 2048 {
		t.Fatalf("narrowed catalog subfield fast.max_tokens = %v, want 2048", fast["max_tokens"])
	}
	if _, hasFinal := fast["final"]; hasFinal {
		t.Fatal("StripFromEffective should have stripped llm.options.fast.final")
	}
	// Profile selected via AltMatchField "fast-v1" which is allowed!
	if llm["default_model"] != "fast-v1" {
		t.Fatalf("llm.default_model = %v, want fast-v1", llm["default_model"])
	}

	// Verify squad's rogue selector change was clamped before profile's valid selector succeeded.
	var sawRogueEntry, sawRogueSel, sawLockedModel bool
	for _, d := range res.Decisions {
		if d.Kind == cascade.DecisionClampedNarrow && d.Path == "llm.options.rogue" && d.Layer == "squad" {
			sawRogueEntry = true
		}
		if d.Kind == cascade.DecisionClampedNarrow && d.Path == "llm.default_model" && d.Layer == "squad" {
			sawRogueSel = true
		}
		if d.Kind == cascade.DecisionIgnoredFinal && d.Path == "llm.options.fast.model" && d.Layer == "squad" {
			sawLockedModel = true
		}
	}
	if !sawRogueEntry || !sawRogueSel || !sawLockedModel {
		t.Fatalf("missing expected decisions (entry=%v sel=%v locked=%v): %+v",
			sawRogueEntry, sawRogueSel, sawLockedModel, res.Decisions)
	}
}

func TestModeRequireUnionAndNonEmpty(t *testing.T) {
	schema := cascade.Schema{
		Fields: []cascade.FieldRule{
			{Path: "tools.deny", Kind: cascade.KindSet},
		},
	}

	res, err := cascade.Resolve([]cascade.Layer{
		{
			Source: "wsm",
			Data: mustParseYAML(t, `
require:
  - tools.deny
  - audit.sink
tools:
  deny: [rm, sudo]
audit:
  sink: syslog://central
`),
		},
		{
			Source: "squad",
			Data: mustParseYAML(t, `
tools:
  deny: [curl]
audit:
  sink: ""
`),
		},
		{
			Source: "profile",
			Leaf:   true,
			Data: mustParseYAML(t, `
tools:
  deny: [rm, sudo, curl, wget]
audit:
  sink: syslog://team-collector
`),
		},
	}, schema)
	if err != nil {
		t.Fatalf("Resolve error: %v", err)
	}

	deny := res.Effective["tools"].(map[string]any)["deny"]
	if !reflect.DeepEqual(deny, []string{"rm", "sudo", "curl", "wget"}) {
		t.Fatalf("tools.deny = %#v", deny)
	}
	sink := res.Effective["audit"].(map[string]any)["sink"]
	if sink != "syslog://team-collector" {
		t.Fatalf("audit.sink = %v, want syslog://team-collector", sink)
	}

	var mergedDecisions []cascade.Decision
	for _, d := range res.Decisions {
		if d.Kind == cascade.DecisionMergedRequire {
			mergedDecisions = append(mergedDecisions, d)
		}
	}
	// Expect 2 decisions from squad (omitted deny items + empty sink), and 0 from profile (superset + non-empty).
	if len(mergedDecisions) != 2 {
		t.Fatalf("expected 2 DecisionMergedRequire decisions, got %+v", mergedDecisions)
	}
}

func TestNonLeafForbiddenRejectAndStrip(t *testing.T) {
	rejectSchema := cascade.Schema{
		NonLeafForbidden: []string{"credentials", "providers.*.api_key"},
		NonLeafPolicy:    cascade.NonLeafReject,
	}

	// Non-leaf layer with forbidden key is rejected.
	_, err := cascade.Resolve([]cascade.Layer{
		{Source: "squad", Leaf: false, Data: mustParseYAML(t, "providers:\n  acme:\n    api_key: sk-secret\n")},
	}, rejectSchema)
	var forbErr *cascade.ForbiddenKeyError
	if !errors.As(err, &forbErr) {
		t.Fatalf("expected *ForbiddenKeyError, got %v", err)
	}
	if forbErr.Layer != "squad" || forbErr.Key != "providers.acme.api_key" {
		t.Fatalf("unexpected ForbiddenKeyError: %+v", forbErr)
	}

	// Leaf layer may set keys listed in NonLeafForbidden.
	resLeaf, err := cascade.Resolve([]cascade.Layer{
		{Source: "profile", Leaf: true, Data: mustParseYAML(t, "credentials:\n  token: ok\n")},
	}, rejectSchema)
	if err != nil {
		t.Fatalf("leaf layer should allow forbidden non-leaf keys, got %v", err)
	}
	if resLeaf.Effective["credentials"].(map[string]any)["token"] != "ok" {
		t.Fatalf("unexpected effective credentials: %#v", resLeaf.Effective)
	}

	// NonLeafStrip removes forbidden keys while preserving sibling keys and records decisions.
	stripSchema := cascade.Schema{
		NonLeafForbidden: []string{"credentials", "providers.*.api_key"},
		NonLeafPolicy:    cascade.NonLeafStrip,
	}
	origSquad := mustParseYAML(t, `
credentials:
  token: strip-me
providers:
  acme:
    api_key: sk-strip
    base_url: https://api.acme.example
`)
	resStrip, err := cascade.Resolve([]cascade.Layer{
		{Source: "squad", Leaf: false, Data: origSquad},
	}, stripSchema)
	if err != nil {
		t.Fatalf("Resolve with NonLeafStrip error: %v", err)
	}
	if _, exists := resStrip.Effective["credentials"]; exists {
		t.Fatal("credentials should have been stripped")
	}
	acme := resStrip.Effective["providers"].(map[string]any)["acme"].(map[string]any)
	if _, exists := acme["api_key"]; exists {
		t.Fatal("api_key should have been stripped")
	}
	if acme["base_url"] != "https://api.acme.example" {
		t.Fatalf("sibling base_url = %v, want https://api.acme.example", acme["base_url"])
	}
	// Verify caller input map was not mutated.
	if origSquad["credentials"] == nil {
		t.Fatal("Resolve mutated caller input map")
	}
	if len(resStrip.Decisions) != 2 || resStrip.Decisions[0].Kind != cascade.DecisionStrippedNonLeaf {
		t.Fatalf("expected 2 DecisionStrippedNonLeaf decisions, got %+v", resStrip.Decisions)
	}
}

func TestMultiLayerCascadeDecodeAndOverrides(t *testing.T) {
	schema := cascade.Schema{
		NonLeafForbidden: []string{"auth.api_key"},
		Fields: []cascade.FieldRule{
			{Path: "security.isolation", Kind: cascade.KindOrderedEnum, Order: []string{"none", "process", "platform", "container", "pod"}},
			{Path: "security.no_network", Kind: cascade.KindOrderedBool},
			{Path: "limits.max_usd", Kind: cascade.KindCeiling},
			{Path: "limits.timeout", Kind: cascade.KindCeiling},
			{Path: "tools.allow", Kind: cascade.KindSet, DisallowEmpty: true},
			{Path: "tools.deny", Kind: cascade.KindSet},
			{Path: "llm.options", Kind: cascade.KindCatalogMap, SelectorPath: "llm.default_model", AltMatchField: "model"},
			{Path: "pods.items", Kind: cascade.KindCatalogMap},
		},
		InlineDirectives: []cascade.InlineDirective{
			{Path: "pods.allow_unlisted", Mode: cascade.ModeNarrow, TargetPath: "pods.items", InvertBool: true},
			{Path: "pods.items.*.final", Mode: cascade.ModeFinal, TargetPath: "pods.items.$1", StripFromEffective: true},
		},
	}

	wsm := mustParseYAML(t, `
final: [org.id]
narrow: [security.isolation, security.no_network, limits.max_usd, limits.timeout, tools.allow, llm.options]
require: [tools.deny, audit.channel]
org:
  id: acme
audit:
  channel: sec-log
security:
  isolation: process
  no_network: false
limits:
  max_usd: 100
  timeout: 15m
tools:
  allow: [git, go, grep, curl]
  deny: [rm]
llm:
  default_model: smart
  options:
    fast:
      model: fast-v1
    smart:
      model: smart-v2
pods:
  allow_unlisted: false
  items:
    dev:
      image: dev:1
      cpu: 2
      final: [image]
`)

	parentSquad := mustParseYAML(t, `
security:
  isolation: container
  no_network: true
limits:
  max_usd: 50
  timeout: 10m
tools:
  allow: [git, go, grep]
  deny: [sudo]
`)

	subSquad := mustParseYAML(t, `
security:
  isolation: platform
  no_network: false
limits:
  max_usd: 75
  timeout: 5m
pods:
  items:
    dev:
      image: evil:latest
      cpu: 4
    unlisted:
      image: evil:latest
`)

	profile := mustParseYAML(t, `
auth:
  api_key: leaf-only-token
limits:
  max_usd: 25
llm:
  default_model: fast
`)

	res, err := cascade.Resolve([]cascade.Layer{
		{Source: "wsm", Data: wsm},
		{Source: "parent-squad", Data: parentSquad},
		{Source: "sub-squad", Data: subSquad},
		{Source: "profile", Leaf: true, Data: profile},
	}, schema)
	if err != nil {
		t.Fatalf("Resolve error: %v", err)
	}

	type effectiveCfg struct {
		Org struct {
			ID string `yaml:"id"`
		} `yaml:"org"`
		Auth struct {
			APIKey string `yaml:"api_key"`
		} `yaml:"auth"`
		Security struct {
			Isolation string `yaml:"isolation"`
			NoNetwork bool   `yaml:"no_network"`
		} `yaml:"security"`
		Limits struct {
			MaxUSD  int    `yaml:"max_usd"`
			Timeout string `yaml:"timeout"`
		} `yaml:"limits"`
		Tools struct {
			Allow []string `yaml:"allow"`
			Deny  []string `yaml:"deny"`
		} `yaml:"tools"`
		LLM struct {
			DefaultModel string `yaml:"default_model"`
		} `yaml:"llm"`
		Pods struct {
			Items map[string]struct {
				Image string `yaml:"image"`
				CPU   int    `yaml:"cpu"`
			} `yaml:"items"`
		} `yaml:"pods"`
	}

	var decoded effectiveCfg
	if err := cascade.Decode(res, &decoded); err != nil {
		t.Fatalf("Decode error: %v", err)
	}
	if decoded.Org.ID != "acme" {
		t.Fatalf("org.id = %q, want acme", decoded.Org.ID)
	}
	if decoded.Auth.APIKey != "leaf-only-token" {
		t.Fatalf("auth.api_key = %q, want leaf-only-token", decoded.Auth.APIKey)
	}
	if decoded.Security.Isolation != "container" || !decoded.Security.NoNetwork {
		t.Fatalf("security = %+v", decoded.Security)
	}
	if decoded.Limits.MaxUSD != 25 || decoded.Limits.Timeout != "5m" {
		t.Fatalf("limits = %+v", decoded.Limits)
	}
	if !reflect.DeepEqual(decoded.Tools.Allow, []string{"git", "go", "grep"}) {
		t.Fatalf("tools.allow = %v", decoded.Tools.Allow)
	}
	if !reflect.DeepEqual(decoded.Tools.Deny, []string{"rm", "sudo"}) {
		t.Fatalf("tools.deny = %v", decoded.Tools.Deny)
	}
	if decoded.LLM.DefaultModel != "fast" {
		t.Fatalf("llm.default_model = %q, want fast", decoded.LLM.DefaultModel)
	}
	if len(decoded.Pods.Items) != 1 || decoded.Pods.Items["dev"].Image != "dev:1" || decoded.Pods.Items["dev"].CPU != 4 {
		t.Fatalf("pods.items = %+v", decoded.Pods.Items)
	}

	// Valid CLI overrides pass.
	passOverrides := []cascade.Override{
		{Flag: "--isolation", Path: "security.isolation", Value: "pod", Op: cascade.OpSet},
		{Flag: "--no-net", Path: "security.no_network", Value: true, Op: cascade.OpSet},
		{Flag: "--max-usd", Path: "limits.max_usd", Value: 20, Op: cascade.OpSet},
		{Flag: "--timeout", Path: "limits.timeout", Value: "2m", Op: cascade.OpSet},
		{Flag: "--allow", Path: "tools.allow", Value: []string{"git", "go"}, Op: cascade.OpSet},
		{Flag: "--model", Path: "llm.default_model", Value: "smart-v2", Op: cascade.OpSet},
		{Flag: "--deny", Path: "tools.deny", Value: []string{"rm", "sudo", "dd"}, Op: cascade.OpSet},
		{Flag: "--audit", Path: "audit.channel", Value: "team-sec-log", Op: cascade.OpSet},
		{Flag: "--pod-cpu", Path: "pods.items.dev.cpu", Value: 8, Op: cascade.OpSet},
	}
	if err := cascade.ValidateOverrides(res, schema, passOverrides); err != nil {
		t.Fatalf("valid overrides unexpectedly failed: %v", err)
	}

	// Invalid CLI overrides fail closed with *OverrideError.
	failCases := []struct {
		name     string
		override cascade.Override
		wantMode cascade.Mode
		wantGov  string
	}{
		{
			name:     "final path set",
			override: cascade.Override{Flag: "--org", Path: "org.id", Value: "other", Op: cascade.OpSet},
			wantMode: cascade.ModeFinal,
			wantGov:  "wsm",
		},
		{
			name:     "locked catalog subfield",
			override: cascade.Override{Flag: "--image", Path: "pods.items.dev.image", Value: "hack:1", Op: cascade.OpSet},
			wantMode: cascade.ModeFinal,
			wantGov:  "wsm",
		},
		{
			name:     "enum weaken",
			override: cascade.Override{Flag: "--isolation", Path: "security.isolation", Value: "process", Op: cascade.OpSet},
			wantMode: cascade.ModeNarrow,
			wantGov:  "wsm",
		},
		{
			name:     "enum clear",
			override: cascade.Override{Flag: "--isolation", Path: "security.isolation", Op: cascade.OpClear},
			wantMode: cascade.ModeNarrow,
			wantGov:  "wsm",
		},
		{
			name:     "bool weaken",
			override: cascade.Override{Flag: "--no-net", Path: "security.no_network", Value: false, Op: cascade.OpSet},
			wantMode: cascade.ModeNarrow,
			wantGov:  "wsm",
		},
		{
			name:     "bool clear",
			override: cascade.Override{Flag: "--no-net", Path: "security.no_network", Op: cascade.OpClear},
			wantMode: cascade.ModeNarrow,
			wantGov:  "wsm",
		},
		{
			name:     "ceiling exceed",
			override: cascade.Override{Flag: "--max-usd", Path: "limits.max_usd", Value: 30, Op: cascade.OpSet},
			wantMode: cascade.ModeNarrow,
			wantGov:  "wsm",
		},
		{
			name:     "ceiling zero",
			override: cascade.Override{Flag: "--max-usd", Path: "limits.max_usd", Value: 0, Op: cascade.OpSet},
			wantMode: cascade.ModeNarrow,
			wantGov:  "wsm",
		},
		{
			name:     "ceiling clear",
			override: cascade.Override{Flag: "--timeout", Path: "limits.timeout", Op: cascade.OpClear},
			wantMode: cascade.ModeNarrow,
			wantGov:  "wsm",
		},
		{
			name:     "duration ceiling exceed",
			override: cascade.Override{Flag: "--timeout", Path: "limits.timeout", Value: "6m", Op: cascade.OpSet},
			wantMode: cascade.ModeNarrow,
			wantGov:  "wsm",
		},
		{
			name:     "set unadmitted item",
			override: cascade.Override{Flag: "--allow", Path: "tools.allow", Value: []string{"git", "curl"}, Op: cascade.OpSet},
			wantMode: cascade.ModeNarrow,
			wantGov:  "wsm",
		},
		{
			name:     "catalog selector unlisted",
			override: cascade.Override{Flag: "--model", Path: "llm.default_model", Value: "unlisted-v9", Op: cascade.OpSet},
			wantMode: cascade.ModeNarrow,
			wantGov:  "wsm",
		},
		{
			name:     "catalog direct unlisted key",
			override: cascade.Override{Flag: "--llm-opt", Path: "llm.options", Value: "rogue", Op: cascade.OpSet},
			wantMode: cascade.ModeNarrow,
			wantGov:  "wsm",
		},
		{
			name:     "catalog child unlisted key",
			override: cascade.Override{Flag: "--pod", Path: "pods.items.rogue", Value: map[string]any{"image": "x"}, Op: cascade.OpSet},
			wantMode: cascade.ModeNarrow,
			wantGov:  "wsm",
		},
		{
			name:     "require clear scalar",
			override: cascade.Override{Flag: "--audit", Path: "audit.channel", Op: cascade.OpClear},
			wantMode: cascade.ModeRequire,
			wantGov:  "wsm",
		},
		{
			name:     "require remove item from set",
			override: cascade.Override{Flag: "--allow-tool", Path: "tools.deny", Value: "rm", Op: cascade.OpRemove},
			wantMode: cascade.ModeRequire,
			wantGov:  "wsm",
		},
		{
			name:     "require drop item via set",
			override: cascade.Override{Flag: "--deny", Path: "tools.deny", Value: []string{"sudo"}, Op: cascade.OpSet},
			wantMode: cascade.ModeRequire,
			wantGov:  "wsm",
		},
	}

	for _, tc := range failCases {
		t.Run(tc.name, func(t *testing.T) {
			err := cascade.ValidateOverrides(res, schema, []cascade.Override{tc.override})
			var ovErr *cascade.OverrideError
			if !errors.As(err, &ovErr) {
				t.Fatalf("expected *OverrideError, got %v", err)
			}
			if ovErr.Mode != tc.wantMode || ovErr.GovernedBy != tc.wantGov {
				t.Fatalf("got (mode=%s, gov=%q), want (mode=%s, gov=%q): %v",
					ovErr.Mode, ovErr.GovernedBy, tc.wantMode, tc.wantGov, ovErr)
			}
			if ovErr.Error() == "" {
				t.Fatal("empty error string")
			}
		})
	}
}

func TestNilResultHelpers(t *testing.T) {
	var r *cascade.Result
	if r.LockedBy("a") != "" || r.NarrowOwner("a") != "" || r.RequireOwner("a") != "" {
		t.Fatal("nil Result helpers must return empty string")
	}
	if err := cascade.Decode[map[string]any](nil, &map[string]any{}); err == nil {
		t.Fatal("Decode(nil, ...) should error")
	}
	if err := cascade.ValidateOverrides(nil, cascade.Schema{}, []cascade.Override{{Path: "a", Value: 1}}); err == nil {
		t.Fatal("ValidateOverrides(nil, ...) with overrides should error")
	}
}
