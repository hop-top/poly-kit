package redact

import (
	_ "embed"
	"fmt"
	"io"
	"os"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"sync"

	"github.com/BurntSushi/toml"
	scoperules "hop.top/kit/go/core/scope/rules"
)

//go:embed rules/presidio-pii.toml
var embeddedPresidio []byte

// embedSentinel signals "use the embedded bytes" rather than a real path.
// DefaultGitleaksPath returns this when KIT_REDACT_RULES_PATH is unset so
// LoadGitleaks knows to read from the embed.
const embedSentinel = "embed:"

// gitleaksFile mirrors the gitleaks config schema the engine honors:
// rules with keywords, secretGroup, entropy and allowlists, plus the
// global [allowlist] / [[allowlists]] (targetRules included). Composite
// rules ([[rules.required]]) and skipReport are not modeled.
type gitleaksFile struct {
	Allowlist  *gitleaksAllowlist  `toml:"allowlist"`
	Allowlists []gitleaksAllowlist `toml:"allowlists"`
	Rules      []gitleaksRule      `toml:"rules"`
}

type gitleaksAllowlist struct {
	Description string   `toml:"description"`
	Condition   string   `toml:"condition"`
	RegexTarget string   `toml:"regexTarget"`
	Regexes     []string `toml:"regexes"`
	StopWords   []string `toml:"stopwords"`
	Paths       []string `toml:"paths"`
	Commits     []string `toml:"commits"`
	TargetRules []string `toml:"targetRules"`
}

func (a gitleaksAllowlist) spec() AllowlistSpec {
	return AllowlistSpec{
		Description: a.Description, Condition: a.Condition, RegexTarget: a.RegexTarget,
		Regexes: a.Regexes, StopWords: a.StopWords, Paths: a.Paths, Commits: a.Commits,
	}
}

type gitleaksRule struct {
	ID          string   `toml:"id"`
	Description string   `toml:"description"`
	Regex       string   `toml:"regex"`
	SecretGroup int      `toml:"secretGroup"`
	Entropy     float64  `toml:"entropy"`
	Keywords    []string `toml:"keywords"`
	Tags        []string `toml:"tags"`
	// Path scopes a rule to files. Path-only rules are dropped; on
	// regex rules it is kept as data and never consulted.
	Path       string              `toml:"path"`
	Allowlist  *gitleaksAllowlist  `toml:"allowlist"`
	Allowlists []gitleaksAllowlist `toml:"allowlists"`
}

// corpusPatch is a kit-side fix to the vendored corpus, applied at
// load time so the vendored file stays verbatim. rule "" targets the
// global allowlists. A patch rewrites old to new in an allowlist
// regex; or, with rx set, in the rule's own regex (rule must be set;
// old must occur exactly once there, so a refreshed upstream whose
// text moved is left alone, not misapplied); or, with add set, appends
// add to the rule's allowlists; or, with addRule set, appends that
// rule; or, with floor set, adds it to the
// rule's ApplyEntropy, but only to a rule that can carry it (entropy
// above the override's, a secret group, not distinctive): an upstream
// that changed those leaves the rule as it is, not invalid.
type corpusPatch struct {
	rule, old, new string
	rx             bool
	add            *AllowlistSpec
	floor          *EntropyOverride
	// addRule appends a rule (applies once; skipped when a rule with
	// its id exists, or when allowFrom names a rule that is absent).
	// allowFrom copies that rule's allowlists, as patched so far and
	// without stopwords, into the new one.
	addRule   *RuleSpec
	allowFrom string
	// unless sets ApplyUnless on the rule's allowlist that holds the
	// regex old as one of its own (rule must be set); skipped when it
	// is set already.
	unless string
	// kw appends keywords to the rule's gate, the ones it lacks;
	// skipped when it has them all.
	kw []string
}

// strongNameFloor lowers generic-api-key's entropy floor in redaction
// when the name right before the separator is password, passwd,
// secret or secret_key (client_secret, existingSecret and db.password
// count; password_hash, secretName and passwordless do not). The
// regex is tried on the match text before the value.
var strongNameFloor = EntropyOverride{Regex: `(?i:` + strongNames + `)` + strongSep, Entropy: 2.0}

// strongNames are the names right before the separator that make a
// value a password or secret; strongSep is what follows the name.
// barePass is the name "pass" with a boundary before it: a line start
// or a character that is neither a letter nor '=' (db_pass, --pass, but
// not bypass, and not the value in enum=pass,enum=fail).
const barePass = `(?:^|[^a-z=])pass`

const (
	strongNames = `passw(?:or)?d|passphrase|pwd|` + barePass + `|secret(?:[_.-]?key)?`
	strongSep   = `["'\x60]?[ \t]{0,3}(?::{1,3}=?|=>?|\?=|,)`
)

// shortSecretRule finds 7-9 character values under a strong name, which
// generic-api-key's 10-character minimum leaves out. It is a rule of its
// own because a shorter minimum on the generic rule would let a 7
// character key name ("api_key" after a keyword-bearing value, as in
// "Authors","api_key":"...") be read as a value and consume the
// quote the next match starts after. Its floor of 3.5 is out of reach
// for a value under 12 characters, so Scan finds nothing; redaction
// lowers it as the generic rule does.
var shortSecretRule = RuleSpec{
	ID:          "generic-short-secret",
	Description: "kit: a 7-9 character value under a password or secret name (redaction only)",
	Regex: `(?i)[\w.-]{0,50}?(?:` + strongNames + `)` + strongSep +
		`[\x60'"\s=]{0,5}([\w.=-][\w.=!-]{6,8})(?:[\x60'"\s;)]|\\[nr]|$)`,
	SecretGroup:  1,
	Entropy:      3.5,
	ApplyEntropy: []EntropyOverride{strongNameFloor},
	Keywords:     []string{"password", "passwd", "secret", "pass", "pwd"},
}

// Pieces of a generic-api-key match, for the reference allowlist: the
// operator and the characters around the value, as the rule matches
// them.
const (
	refOp   = `[\s'"]{0,3}(?::{1,3}=?|=>?|\?=)[\x60'"\s=]{0,5}`
	refTerm = `(?:[\x60'"\s;]|\\[nr])?`
)

// gitleaksPatches close upstream allowlist entries that exempt live
// secrets, let generic-api-key keep values that name a secret rather
// than hold one, let its value end at a closing parenthesis and hold a
// '!', and lower its entropy floor in redaction under strong secret
// names. A
// rewrite whose text is absent (a custom corpus, a refreshed upstream)
// or an addition whose rule is absent is skipped; TestGitleaksPatchesApply pins the vendored corpus.
var gitleaksPatches = []corpusPatch{
	// The alternation escaped its anchors: any secret containing
	// "false" anywhere was exempt.
	{rule: "", old: `(?i)^true|false|null$`, new: `(?i)^(?:true|false|null)$`},
	// "author" also matches "Authorization"; "primary key" names real
	// credentials (Azure storage PrimaryKey).
	{rule: "generic-api-key", old: `|author|X-MS-Exchange-Organization-Auth|`, new: `|X-MS-Exchange-Organization-Auth|`},
	{rule: "generic-api-key", old: `|natural|primary|pub(?:lic)?|`, new: `|natural|pub(?:lic)?|`},
	// The value must end at a quote, whitespace, ';', an escaped newline
	// or the end of input; add ')' so "(password=X)" and "f(token: X)"
	// are found. Only this rule: the terminator is shared by 150 other
	// rules, which stay as upstream has them.
	{rule: "generic-api-key", rx: true, old: `\s;]|\\[nr]|$)`, new: `\s;)]|\\[nr]|$)`},
	// A value may hold and end with '!' ("Summer2024!", "a!b..."), which
	// the value class left out; it may not start with one (YAML tags,
	// negations).
	{rule: "generic-api-key", rx: true, old: `[\w.=-]{10,150}`, new: `[\w.=-][\w.=!-]{9,149}`},
	// passphrase, pwd and pass are names of secrets that neither the
	// regex nor the keyword gate knew. Bare "pass" needs a non-letter
	// before it (db_pass, --pass, a line start; not a letter or '='):
	// bypass, compass, enum=pass are not names. The gate gets pass (it holds passphrase) and pwd.
	{rule: "generic-api-key", rx: true, old: `passw(?:or)?d|secret`, new: `passw(?:or)?d|passphrase|pwd|` + barePass + `|secret`},
	{rule: "generic-api-key", kw: []string{"pass", "pwd"}},
	// Redaction only (Scan ignores it): a 10-11 character value or a
	// word passphrase scores under 3.5 whatever its name; under a name
	// that says "password" or "secret" a floor of 2.0 still drops
	// repeated-character filler.
	{rule: "generic-api-key", floor: &strongNameFloor},
	// Values that are references by their shape alone: a Terraform
	// reference (var.x, data.x.y.z, a resource attribute) and a
	// lower-case file name with a key, certificate or config extension.
	// A mixed-case random stem stays a secret.
	{rule: "generic-api-key", add: &AllowlistSpec{
		Description: "kit: values that name a secret: Terraform references, file names",
		Regexes: []string{
			`^(?:(?:var|local|module|data)\.[a-z_][\w.-]*|[a-z][a-z0-9]*_[a-z0-9_]+\.[\w-]+\.[a-z_]\w*(?:\.[a-z_]\w*)*)$`,
			`^[a-z0-9][a-z0-9_.-]*\.(?:pem|key|crt|cer|csr|der|p12|pfx|jks|keystore|json|ya?ml|toml|ini|conf|cfg|txt|env|asc|gpg|pub|secret)$`,
		},
	}},
	// Names that by convention hold a reference, with a value of the
	// referenced kind: a Kubernetes Secret name (lower-case RFC 1123,
	// two parts or more) under existingSecret, secretName, secretRef or
	// secretKeyRef; an environment variable name under *_env, *EnvVar,
	// *_var_name. Any other value under these names is still a secret.
	{rule: "generic-api-key", add: &AllowlistSpec{
		Description: "kit: names that hold a reference, with a reference value",
		RegexTarget: "match",
		Regexes: []string{
			`^(?i)[\w.-]*(?:existing[_.-]?secret(?:[\w.-]*key)?|secret[_.-]?(?:name|ref|key[_.-]?ref))` +
				refOp + `(?-i:[a-z0-9]+(?:[-.][a-z0-9]+)+)` + refTerm + `$`,
			`^(?i)[\w.-]*?(?:env(?:[_.-]?var(?:iable)?)?|var(?:iable)?)(?:[_.-]?name)?` +
				refOp + `(?-i:[A-Z][A-Z0-9]*(?:_[A-Z0-9]+)+)` + refTerm + `$`,
		},
	}},
	// Upstream exempts any value of letters, hyphens, dots and
	// underscores ("purple-monkey-dishwasher"). Under a strong name, in
	// redaction, skip that allowlist, and add one that keeps the short
	// shapes:
	// One word, or two joined by a hyphen (with hyphens at either end),
	// stays exempt everywhere: "changeme", "kit-secret", "--format",
	// "runtime-". Three words or more under a
	// strong name are a passphrase ("correct-horse-battery-staple").
	{rule: "generic-api-key", old: `^[a-zA-Z_.-]+$`, unless: strongNameFloor.Regex},
	{rule: "generic-api-key", add: &AllowlistSpec{
		Description: "kit: one word or two, under a strong name too",
		Regexes:     []string{`^-*[a-zA-Z_.]+(?:-+[a-zA-Z_.]+)?-*$`},
	}},
	// Sourcegraph's bare 40-hex alternative matches every git object id
	// near the vendor's name; only the sgp_ forms are tokens.
	{rule: "sourcegraph-access-token", rx: true, old: `|[a-fA-F0-9]{40})\b)`, new: `)\b)`},
	{addRule: &bearerHeaderRule},
	// 7-9 character values under strong names: a rule of its own, with
	// generic-api-key's allowlists as patched above.
	{addRule: &shortSecretRule, allowFrom: "generic-api-key"},
}

// bearerHeaderRule finds the credential of an Authorization: Bearer
// header outside a curl command (HTTP traces, JSON or map headers,
// env style). The scheme stays readable; an 8 character minimum leaves
// placeholders such as "Bearer token" or "Bearer <token>" alone.
var bearerHeaderRule = RuleSpec{
	ID:          "authorization-bearer-header",
	Description: "kit: the credential of an Authorization: Bearer header",
	Regex: `(?i)\bauthorization["'\x60]?[ \t]{0,5}[:=][ \t]{0,5}["'\x60]?bearer[ \t]+` +
		`([a-z0-9\-._~+/]{8,}=*)`,
	SecretGroup: 1,
	Keywords:    []string{"authorization"},
}

// applyPatches rewrites allowlist and rule regexes in place, appends added
// allowlists a rule does not hold yet, and returns how many patches
// changed something.
func applyPatches(global []AllowlistSpec, ruleSet *[]RuleSpec, patches []corpusPatch) int {
	applied := 0
	for _, p := range patches {
		rules := *ruleSet
		if p.floor != nil {
			for i := range rules {
				r := &rules[i]
				if r.ID == p.rule && r.SecretGroup > 0 && !isDistinctive(r.Regex) &&
					r.Entropy > p.floor.Entropy && !slices.Contains(r.ApplyEntropy, *p.floor) {
					r.ApplyEntropy = append(r.ApplyEntropy, *p.floor)
					applied++
				}
			}
			continue
		}
		if p.unless != "" {
			hit := false
			for i := range rules {
				if rules[i].ID != p.rule {
					continue
				}
				for j := range rules[i].Allowlists {
					a := &rules[i].Allowlists[j]
					if a.ApplyUnless == "" && slices.Contains(a.Regexes, p.old) {
						a.ApplyUnless = p.unless
						hit = true
					}
				}
			}
			if hit {
				applied++
			}
			continue
		}
		if len(p.kw) > 0 {
			for i := range rules {
				if rules[i].ID != p.rule {
					continue
				}
				n := 0
				for _, k := range p.kw {
					if !slices.Contains(rules[i].Keywords, k) {
						rules[i].Keywords = append(rules[i].Keywords, k)
						n++
					}
				}
				if n > 0 {
					applied++
				}
			}
			continue
		}
		if p.addRule != nil {
			if slices.ContainsFunc(rules, func(r RuleSpec) bool { return r.ID == p.addRule.ID }) {
				continue
			}
			add := p.addRule.clone()
			add.Distinctive = isDistinctive(add.Regex)
			if p.allowFrom != "" {
				i := slices.IndexFunc(rules, func(r RuleSpec) bool { return r.ID == p.allowFrom })
				if i < 0 {
					continue
				}
				// Stopwords are left out: they never hold in redaction, and
				// the rule's floor keeps Scan from finding anything.
				for _, a := range rules[i].Allowlists {
					a = a.clone()
					a.StopWords = nil
					if len(a.Regexes)+len(a.Paths)+len(a.Commits) > 0 {
						add.Allowlists = append(add.Allowlists, a)
					}
				}
			}
			*ruleSet = append(*ruleSet, add)
			applied++
			continue
		}
		if p.add != nil {
			for i := range rules {
				if rules[i].ID == p.rule && !slices.ContainsFunc(rules[i].Allowlists, func(a AllowlistSpec) bool {
					return reflect.DeepEqual(a, *p.add)
				}) {
					rules[i].Allowlists = append(rules[i].Allowlists, p.add.clone())
					applied++
				}
			}
			continue
		}
		if p.rx {
			for i := range rules {
				if rules[i].ID == p.rule && strings.Count(rules[i].Regex, p.old) == 1 {
					rules[i].Regex = strings.Replace(rules[i].Regex, p.old, p.new, 1)
					rules[i].Distinctive = isDistinctive(rules[i].Regex)
					applied++
				}
			}
			continue
		}
		lists := global
		if p.rule != "" {
			lists = nil
			for i := range rules {
				if rules[i].ID == p.rule {
					lists = rules[i].Allowlists
				}
			}
		}
		hit := false
		for i := range lists {
			for j, re := range lists[i].Regexes {
				if strings.Contains(re, p.old) {
					lists[i].Regexes[j] = strings.Replace(re, p.old, p.new, 1)
					hit = true
				}
			}
		}
		if hit {
			applied++
		}
	}
	return applied
}

func readRules(path string, embedded []byte, kind string) ([]byte, error) {
	if path == embedSentinel {
		return embedded, nil
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("redact: read %s rules %q: %w", kind, path, err)
	}
	return b, nil
}

// LoadGitleaksPolicy parses the gitleaks TOML at path (the embedded
// copy when path is the embed sentinel) into a Policy: its rules and
// its global allowlists, with the kit corpus patches applied. Rules
// whose regex does not compile under RE2 are skipped; the vendored
// corpus is RE2-clean (verified in test). An unset secretGroup
// resolves to 1 when the pattern has exactly one capture group, and to
// the whole match otherwise.
func LoadGitleaksPolicy(path string) (Policy, error) {
	data, err := readRules(path, scoperules.GitleaksContent, "gitleaks")
	if err != nil {
		return Policy{}, err
	}
	p, err := parseGitleaks(data)
	if err != nil {
		return Policy{}, err
	}
	applyPatches(p.Allowlists, &p.Rules, gitleaksPatches)
	return p, nil
}

// parseGitleaks converts gitleaks TOML to a Policy, unpatched.
func parseGitleaks(data []byte) (Policy, error) {
	var f gitleaksFile
	if _, err := toml.Decode(string(data), &f); err != nil {
		return Policy{}, fmt.Errorf("redact: parse gitleaks rules: %w", err)
	}
	p := Policy{Version: PolicyVersion}
	targeted := map[string][]AllowlistSpec{}
	globals := f.Allowlists
	if f.Allowlist != nil {
		globals = append([]gitleaksAllowlist{*f.Allowlist}, globals...)
	}
	for _, a := range globals {
		if len(a.TargetRules) == 0 {
			p.Allowlists = append(p.Allowlists, a.spec())
			continue
		}
		for _, id := range a.TargetRules {
			targeted[id] = append(targeted[id], a.spec())
		}
	}
	for _, gr := range f.Rules {
		if gr.ID == "" || gr.Regex == "" {
			continue // path-only entries or malformed
		}
		re, err := regexp.Compile(gr.Regex)
		if err != nil {
			continue // RE2-incompatible upstream rule
		}
		spec := RuleSpec{
			ID: gr.ID, Description: gr.Description, Regex: gr.Regex,
			SecretGroup: gr.SecretGroup, Entropy: gr.Entropy,
			Keywords: gr.Keywords, Tags: gr.Tags, Path: gr.Path,
		}
		spec.Distinctive = isDistinctive(gr.Regex)
		if spec.SecretGroup == 0 && re.NumSubexp() == 1 {
			spec.SecretGroup = 1
		}
		if gr.Allowlist != nil {
			spec.Allowlists = append(spec.Allowlists, gr.Allowlist.spec())
		}
		for _, a := range gr.Allowlists {
			spec.Allowlists = append(spec.Allowlists, a.spec())
		}
		spec.Allowlists = append(spec.Allowlists, targeted[gr.ID]...)
		p.Rules = append(p.Rules, spec)
	}
	return p, nil
}

// LoadGitleaks returns the compiled rules of the gitleaks TOML at
// path; see LoadGitleaksPolicy. The global allowlists are not part of
// the result: install them with Redactor.AddAllowlists, or build from
// the whole policy with NewFromPolicy.
func LoadGitleaks(path string) ([]Rule, error) {
	p, err := LoadGitleaksPolicy(path)
	if err != nil {
		return nil, err
	}
	return compileSpecs(p.Rules, true)
}

// compileSpecs compiles specs; lenient skips the ones that fail.
func compileSpecs(specs []RuleSpec, lenient bool) ([]Rule, error) {
	out := make([]Rule, 0, len(specs))
	for _, s := range specs {
		rule, err := CompileRule(s)
		if err != nil {
			if lenient {
				continue
			}
			return nil, err
		}
		out = append(out, rule)
	}
	return out, nil
}

// DefaultGitleaksPath returns the path LoadGitleaks should read by
// default. Honors KIT_REDACT_RULES_PATH for ops overrides; otherwise
// returns the embed sentinel so the embedded vendored copy is used.
func DefaultGitleaksPath() string {
	if p := os.Getenv("KIT_REDACT_RULES_PATH"); p != "" {
		return p
	}
	return embedSentinel
}

// presidioFile mirrors rules/presidio-pii.toml. Schema uses [[rule]]
// (singular) per the kit-native spec; keep it distinct from the gitleaks
// [[rules]] schema we don't own.
type presidioFile struct {
	Rule []presidioRule `toml:"rule"`
}

type presidioRule struct {
	ID          string `toml:"id"`
	Description string `toml:"description"`
	Pattern     string `toml:"pattern"`
	Replacement string `toml:"replacement"`
	// AllowlistExact is compared against the whole match. The former
	// substring-matched `allowlist` key was removed: a match embedding an
	// entry escaped redaction entirely.
	AllowlistExact []string `toml:"allowlist_exact"`
	MinConfidence  float64  `toml:"min_confidence"`
}

// loadPresidioSpecs parses the Presidio TOML at path. Presidio rules
// redact the whole match.
func loadPresidioSpecs(path string) ([]RuleSpec, error) {
	data, err := readRules(path, embeddedPresidio, "presidio")
	if err != nil {
		return nil, err
	}
	return parsePresidio(data)
}

// parsePresidio decodes Presidio TOML into specs; shared by the path
// and reader loaders.
func parsePresidio(data []byte) ([]RuleSpec, error) {
	var f presidioFile
	if _, err := toml.Decode(string(data), &f); err != nil {
		return nil, fmt.Errorf("redact: parse presidio rules: %w", err)
	}
	out := make([]RuleSpec, 0, len(f.Rule))
	for _, pr := range f.Rule {
		if pr.ID == "" || pr.Pattern == "" {
			continue
		}
		out = append(out, RuleSpec{
			ID: pr.ID, Description: pr.Description, Regex: pr.Pattern,
			Replacement: pr.Replacement, AllowlistExact: pr.AllowlistExact,
			Distinctive: isDistinctive(pr.Pattern),
		})
	}
	return out, nil
}

// LoadPresidio parses the vendored Presidio PII TOML at path. Same
// semantics as LoadGitleaks. RE2-incompatible patterns are skipped
// silently (the corpus is curated to be RE2-clean).
func LoadPresidio(path string) ([]Rule, error) {
	specs, err := loadPresidioSpecs(path)
	if err != nil {
		return nil, err
	}
	return compileSpecs(specs, true)
}

// LoadPresidioReader is LoadPresidio for a TOML document read from r:
// the same layout, the same RE2 skipping and the same compiled rules.
// It reads r to EOF and does not close it. Use it for rules held in
// memory, embedded in another module or fetched without a file.
func LoadPresidioReader(r io.Reader) ([]Rule, error) {
	data, err := io.ReadAll(r)
	if err != nil {
		return nil, fmt.Errorf("redact: read presidio rules: %w", err)
	}
	specs, err := parsePresidio(data)
	if err != nil {
		return nil, err
	}
	return compileSpecs(specs, true)
}

// DefaultPresidioPath returns the path LoadPresidio should read by
// default. Honors KIT_REDACT_PII_RULES_PATH for ops overrides;
// otherwise returns the embed sentinel.
func DefaultPresidioPath() string {
	if p := os.Getenv("KIT_REDACT_PII_RULES_PATH"); p != "" {
		return p
	}
	return embedSentinel
}

// defaultOnce guards Default() initialization.
var (
	defaultOnce sync.Once
	defaultRdc  *Redactor
)

// Default returns the package-singleton Redactor. First call eagerly loads
// the vendored gitleaks rule corpus, its global allowlists and the
// Presidio PII pack, honoring KIT_REDACT_RULES_PATH and
// KIT_REDACT_PII_RULES_PATH. Subsequent calls return the same instance.
// NewEmbedded builds the same policy from the embedded corpora only.
//
// Rule-id collision policy: gitleaks loads first and wins. Conflicting
// Presidio rule ids get the suffix "-pii" appended at load time.
//
// On parse error: panics. Broken vendored rules are a build-time bug,
// not a runtime decision.
func Default() *Redactor {
	defaultOnce.Do(func() {
		p, err := buildPolicy(DefaultGitleaksPath(), DefaultPresidioPath())
		if err != nil {
			panic(fmt.Sprintf("redact.Default: %v", err))
		}
		r, err := NewFromPolicy(p)
		if err != nil {
			panic(fmt.Sprintf("redact.Default: %v", err))
		}
		defaultRdc = r
	})
	return defaultRdc
}

// buildPolicy assembles the default policy: gitleaks rules and global
// allowlists, then Presidio rules with colliding ids suffixed "-pii".
func buildPolicy(gitleaksPath, presidioPath string) (Policy, error) {
	p, err := LoadGitleaksPolicy(gitleaksPath)
	if err != nil {
		return Policy{}, fmt.Errorf("load gitleaks rules: %w", err)
	}
	seen := make(map[string]bool, len(p.Rules))
	for _, s := range p.Rules {
		seen[s.ID] = true
	}
	pii, err := loadPresidioSpecs(presidioPath)
	if err != nil {
		return Policy{}, fmt.Errorf("load presidio rules: %w", err)
	}
	for _, s := range pii {
		if _, err := regexp.Compile(s.Regex); err != nil {
			continue
		}
		if seen[s.ID] {
			if s.Replacement == "<"+s.ID+">" {
				s.Replacement = ""
			}
			s.ID += "-pii"
		}
		seen[s.ID] = true
		p.Rules = append(p.Rules, s)
	}
	return p, nil
}
