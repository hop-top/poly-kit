package redact

import (
	"math/rand"
	"regexp/syntax"
	"strings"
	"testing"

	scoperules "hop.top/kit/go/core/scope/rules"
)

func embedded(t testing.TB) *Redactor {
	t.Helper()
	r, err := NewEmbedded()
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// Every rule's findings on generated keys (seeded, from the rule's own
// pattern) leave no fragment behind: the secret of each finding is
// gone from the output of the full default policy.
func TestCorpus_GeneratedKeysLeaveNoFragments(t *testing.T) {
	r := embedded(t)
	rnd := rand.New(rand.NewSource(1667))
	found := 0
	for _, rule := range r.rules {
		re, err := syntax.Parse(rule.spec.Regex, syntax.Perl)
		if err != nil {
			t.Fatal(err)
		}
		re = re.Simplify()
		hitRule := false
		for range 12 {
			var sb strings.Builder
			genMatch(re, rnd, &sb)
			in := "log: " + strings.Join(rule.spec.Keywords, " ") + " " + sb.String() + " end"
			out := r.Apply(in)
			for _, m := range r.Scan(in) {
				if m.RuleID == rule.spec.ID {
					hitRule = true
				}
				if len(m.Original) >= 6 && strings.Contains(out, m.Original) {
					t.Errorf("rule %s: finding %q of %s survives in %q", rule.spec.ID, m.Original, m.RuleID, out)
				}
			}
		}
		if hitRule {
			found++
		}
	}
	if found < len(r.rules)*8/10 {
		t.Fatalf("only %d of %d rules found their generated keys", found, len(r.rules))
	}
}

// A rule with a secret group reports exactly that group's span, not
// the whole match.
func TestCorpus_SecretGroupSpan(t *testing.T) {
	r := embedded(t)
	rnd := rand.New(rand.NewSource(1829))
	checked := 0
	for _, rule := range r.rules {
		g := rule.spec.SecretGroup
		if g == 0 {
			continue
		}
		single := New().AddRules(rule)
		re, _ := syntax.Parse(rule.spec.Regex, syntax.Perl)
		re = re.Simplify()
		for range 6 {
			var sb strings.Builder
			genMatch(re, rnd, &sb)
			s := strings.Join(rule.spec.Keywords, " ") + " " + sb.String()
			sub := rule.re.FindStringSubmatchIndex(s)
			found := single.Scan(s)
			if sub == nil || len(found) == 0 || sub[2*g] < 0 || sub[2*g+1] == sub[2*g] {
				continue
			}
			if strings.ContainsRune(s[sub[0]:sub[1]], '\n') {
				continue // trimmed matches clip the group; covered by vectors
			}
			if found[0].Start != sub[2*g] || found[0].End != sub[2*g+1] {
				t.Errorf("rule %s: span [%d,%d), group %d is [%d,%d) in %q",
					rule.spec.ID, found[0].Start, found[0].End, g, sub[2*g], sub[2*g+1], s)
			}
			checked++
		}
	}
	if checked < 100 {
		t.Fatalf("only %d secret-group findings checked", checked)
	}
}

func TestGitleaksPatchesApply(t *testing.T) {
	p, err := parseGitleaks(scoperules.GitleaksContent)
	if err != nil {
		t.Fatal(err)
	}
	if n := applyPatches(p.Allowlists, &p.Rules, gitleaksPatches); n != len(gitleaksPatches) {
		t.Fatalf("%d of %d corpus patches applied to the vendored corpus", n, len(gitleaksPatches))
	}
	if n := applyPatches(p.Allowlists, &p.Rules, gitleaksPatches); n != 0 {
		t.Fatalf("%d patches still find their text once applied", n)
	}
}

// A rule-regex patch applies only when its text occurs exactly once:
// a refreshed upstream that moved or repeated the text is left alone.
func TestApplyPatches_RegexRewriteNeedsOneMatch(t *testing.T) {
	patch := []corpusPatch{{rule: "r", rx: true, old: "a]", new: "a)]"}}
	for _, tc := range []struct {
		regex, want string
		n           int
	}{
		{`x[a]+`, `x[a)]+`, 1},
		{`x[b]+`, `x[b]+`, 0},
		{`x[a]a]`, `x[a]a]`, 0},
	} {
		rules := []RuleSpec{{ID: "r", Regex: tc.regex}, {ID: "other", Regex: tc.regex}}
		if n := applyPatches(nil, &rules, patch); n != tc.n || rules[0].Regex != tc.want {
			t.Errorf("%q: applied %d, regex %q; want %d, %q", tc.regex, n, rules[0].Regex, tc.n, tc.want)
		}
		if rules[1].Regex != tc.regex {
			t.Errorf("%q: other rule rewritten to %q", tc.regex, rules[1].Regex)
		}
	}
}

// An entropy-override patch lands only on a rule that can carry it; a
// refreshed upstream whose rule no longer can is left as it is, not
// made invalid (a lenient loader would drop such a rule).
func TestApplyPatches_EntropyOverrideNeedsAFitRule(t *testing.T) {
	ov := EntropyOverride{Regex: `^x`, Entropy: 2}
	patch := []corpusPatch{{rule: "r", floor: &ov}}
	for _, tc := range []struct {
		name string
		spec RuleSpec
		n    int
	}{
		{"fit", RuleSpec{ID: "r", Regex: `[a-z]+=(\w+)`, SecretGroup: 1, Entropy: 3.5}, 1},
		{"floor at the override", RuleSpec{ID: "r", Regex: `[a-z]+=(\w+)`, SecretGroup: 1, Entropy: 2}, 0},
		{"no floor", RuleSpec{ID: "r", Regex: `[a-z]+=(\w+)`, SecretGroup: 1}, 0},
		{"no secret group", RuleSpec{ID: "r", Regex: `[a-z]+=\w+`, Entropy: 3.5}, 0},
		{"distinctive", RuleSpec{ID: "r", Regex: `abc_(\w+)`, SecretGroup: 1, Entropy: 3.5}, 0},
	} {
		rules := []RuleSpec{tc.spec, {ID: "other", Regex: tc.spec.Regex, SecretGroup: tc.spec.SecretGroup, Entropy: tc.spec.Entropy}}
		if n := applyPatches(nil, &rules, patch); n != tc.n || len(rules[0].ApplyEntropy) != tc.n {
			t.Errorf("%s: applied %d, entries %v; want %d", tc.name, n, rules[0].ApplyEntropy, tc.n)
		}
		if len(rules[1].ApplyEntropy) != 0 {
			t.Errorf("%s: other rule patched", tc.name)
		}
		if tc.n == 1 {
			if n := applyPatches(nil, &rules, patch); n != 0 || len(rules[0].ApplyEntropy) != 1 {
				t.Errorf("%s: applied again (%d, %v)", tc.name, n, rules[0].ApplyEntropy)
			}
		}
	}
}

// The keyword scanner agrees exactly with the reference gate.
func TestKeywordScanner_MatchesReference(t *testing.T) {
	r := embedded(t)
	rnd := rand.New(rand.NewSource(42))
	inputs := []string{"", "KEY", "Key", "İnfo", "twitter TWITTER", "\xff\xfe slack"}
	for _, rule := range r.rules[:60] {
		inputs = append(inputs, samples(rule.spec.Regex, rnd, 1)...)
	}
	for _, in := range inputs {
		lower, _ := keywordText(in)
		kw := make([]uint64, r.pf.words())
		candidates(r.kw, lower.(string), kw)
		full := r.candidates(in, nil, detect)
		red := r.candidates(in, nil, redactQuiet)
		lit := make([]uint64, r.pf.words())
		candidates(r.pf, in, lit)
		for i := range r.rules {
			if has(full, i) != (has(lit, i) && has(kw, i)) {
				t.Errorf("%q: rule %s combined screen disagrees with literal AND keyword", in, r.rules[i].spec.ID)
			}
			if has(red, i) != (has(lit, i) && (has(kw, i) || r.rules[i].spec.Distinctive)) {
				t.Errorf("%q: rule %s redaction screen disagrees with literal AND (keyword OR distinctive)", in, r.rules[i].spec.ID)
			}
			if want := keywordGate(r.rules[i].spec.Keywords, lower); has(kw, i) != want {
				t.Errorf("%q: rule %s keyword scanner %v, reference %v", in, r.rules[i].spec.ID, has(kw, i), want)
			}
		}
	}
}

// An added rule lands once, after the rules, with the allowlists of the
// rule it takes them from; it is skipped when its id is taken or that
// rule is absent.
func TestApplyPatches_AddRule(t *testing.T) {
	add := RuleSpec{ID: "new", Regex: `x=(\w+)`, SecretGroup: 1}
	patch := []corpusPatch{{addRule: &add, allowFrom: "src"}}
	al := AllowlistSpec{Regexes: []string{`^a$`}, StopWords: []string{"stop"}}
	for _, tc := range []struct {
		name  string
		rules []RuleSpec
		n     int
	}{
		{"fits", []RuleSpec{{ID: "src", Regex: `a`, Allowlists: []AllowlistSpec{al}}}, 1},
		{"id taken", []RuleSpec{{ID: "src", Regex: `a`}, {ID: "new", Regex: `b`}}, 0},
		{"source absent", []RuleSpec{{ID: "other", Regex: `a`}}, 0},
	} {
		rules := tc.rules
		if n := applyPatches(nil, &rules, patch); n != tc.n {
			t.Errorf("%s: applied %d, want %d", tc.name, n, tc.n)
		}
		if tc.n == 1 {
			last := rules[len(rules)-1]
			if last.ID != "new" || len(last.Allowlists) != 1 || last.Allowlists[0].Regexes[0] != `^a$` || len(last.Allowlists[0].StopWords) != 0 {
				t.Errorf("%s: added %+v", tc.name, last)
			}
			rules[0].Allowlists[0].Regexes[0] = "changed"
			if last.Allowlists[0].Regexes[0] != `^a$` {
				t.Errorf("%s: allowlists are shared with the source rule", tc.name)
			}
			if n := applyPatches(nil, &rules, patch); n != 0 || len(rules) != 2 {
				t.Errorf("%s: applied again (%d, %d rules)", tc.name, n, len(rules))
			}
		} else if len(rules) != len(tc.rules) {
			t.Errorf("%s: rules changed", tc.name)
		}
	}
}

// A keyword patch adds the keywords a rule lacks, to that rule only,
// and counts once; a rule that has them all is left as it is.
func TestApplyPatches_Keywords(t *testing.T) {
	patch := []corpusPatch{{rule: "r", kw: []string{"pass", "pwd"}}}
	rules := []RuleSpec{{ID: "r", Keywords: []string{"key", "pass"}}, {ID: "other", Keywords: []string{"key"}}}
	if n := applyPatches(nil, &rules, patch); n != 1 {
		t.Errorf("applied %d, want 1", n)
	}
	if got := rules[0].Keywords; len(got) != 3 || got[2] != "pwd" {
		t.Errorf("keywords %v, want key pass pwd", got)
	}
	if len(rules[1].Keywords) != 1 {
		t.Errorf("other rule patched: %v", rules[1].Keywords)
	}
	if n := applyPatches(nil, &rules, patch); n != 0 || len(rules[0].Keywords) != 3 {
		t.Errorf("applied again (%d, %v)", n, rules[0].Keywords)
	}
}

// An apply_unless patch lands on the allowlist that holds the regex,
// of that rule only, and once.
func TestApplyPatches_ApplyUnless(t *testing.T) {
	patch := []corpusPatch{{rule: "r", old: `^[a-z]+$`, unless: `^x=`}}
	mk := func() []RuleSpec {
		return []RuleSpec{
			{ID: "r", Allowlists: []AllowlistSpec{{Regexes: []string{`^[a-z]+$`}}, {Regexes: []string{`^[0-9]+$`}}}},
			{ID: "other", Allowlists: []AllowlistSpec{{Regexes: []string{`^[a-z]+$`}}}},
		}
	}
	rules := mk()
	if n := applyPatches(nil, &rules, patch); n != 1 {
		t.Errorf("applied %d, want 1", n)
	}
	if rules[0].Allowlists[0].ApplyUnless != `^x=` || rules[0].Allowlists[1].ApplyUnless != "" || rules[1].Allowlists[0].ApplyUnless != "" {
		t.Errorf("patched the wrong lists: %+v", rules)
	}
	if n := applyPatches(nil, &rules, patch); n != 0 {
		t.Errorf("applied again (%d)", n)
	}
	rules = []RuleSpec{{ID: "r", Allowlists: []AllowlistSpec{{Regexes: []string{`^[a-z]+$`, `^[0-9]+$`}}}}}
	if n := applyPatches(nil, &rules, patch); n != 1 || rules[0].Allowlists[0].ApplyUnless != `^x=` {
		t.Errorf("a list holding the regex among others is not patched: %d %+v", n, rules)
	}
}
