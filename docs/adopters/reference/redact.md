# Redact Reference

> Egress filter for kit-based tools (`hop.top/kit/go/core/redact`).
> API table, RE2 engine choice, replacement strategies, allowlists,
> examples, rule sources, limits, and how the PII rule pack is
> maintained.

## Who this is for

Go authors stripping secrets, tokens, and PII from text before it leaves
the process — log lines, telemetry payloads, LLM prompts, error reports,
anything user-facing that may have absorbed sensitive data.

## When to use

| Situation | API |
|-----------|-----|
| Build a redactor in code | `redact.New().AddRule(...)` |
| Use the package-level default (gitleaks + Presidio loaded) | `redact.Default()` (shared: see below) |
| Build a variant of the default policy | `redact.NewEmbedded()`, or `NewFromPolicy(p)` with `EmbeddedPolicy()` |
| Redact a string | `Redactor.Apply(s)` |
| Redact bytes (no string conversion) | `Redactor.ApplyBytes(b)` |
| Audit-mode: find without replacing (gitleaks detection) | `Redactor.Scan(s)` |
| Exactly the regions `Apply` replaces | `Redactor.Spans(s)` |
| Default policy, ignoring the env overrides | `redact.NewEmbedded()`, `redact.EmbeddedPolicy()` |
| Build from / dump to data | `redact.NewFromPolicy(p)`, `Redactor.Policy()` |
| Rule with gitleaks fields (secret group, entropy, keywords, allowlists) | `redact.CompileRule(redact.RuleSpec{...})` |
| Read rule internals | `Redactor.Rules()`, `Rule.Spec()`, `Rule.Regexp()` |
| Allowlists for every rule | `Redactor.AddAllowlists(specs...)` |
| Pick a replacement strategy | `Redactor.SetReplacement(redact.Tag)` |
| Pass-through known-safe values | `Redactor.AllowExact("AKIAIOSFODNN7EXAMPLE")` |
| Check a PII match beyond its regex (checksum, structure) | `redact.New(redact.WithValidator(ruleID, fn))` with `ValidateIBAN`, `ValidatePhone`, `ValidateNIR`, `ValidateSIN` |
| Normalise a phone number to E.164 | `redact.NormalizeE164(s)` |
| Load Presidio-layout TOML from memory | `redact.LoadPresidioReader(r)` |
| Audit hook (per match) | `Redactor.OnMatch(func(m){...})` |
| Audit hook (allowlisted pass-through) | `Redactor.OnAllowed(func(m){...})` |
| Snapshot counters | `Redactor.Stats()` |
| Add a rule from a Go literal | `Redactor.AddRule(id, pattern, replacement)` |
| Bulk-add pre-compiled rules | `Redactor.AddRules(rules...)` |
| Override embedded gitleaks corpus | `KIT_REDACT_RULES_PATH=/path/to/file.toml` |
| Override embedded Presidio corpus | `KIT_REDACT_PII_RULES_PATH=/path/to/file.toml` |
| Redact served-command audit records | automatic: `cmdsurface.SinkSet.Emit` applies `Default()`; see [cmdsurface Redaction](cmdsurface.md#redaction) |

## Engine choice (RE2)

The engine is stdlib `regexp` (RE2). Linear-time matching is the entire
reason this can run on adversarial input — LLM outputs, scraped pages,
attacker-supplied prompts. PCRE-style features (backrefs, lookaround) are
intentionally absent: they enable catastrophic backtracking, which is a
remote DoS vector when the redactor sits on every log line.

Trade-offs:

- A handful of upstream gitleaks / Presidio patterns use RE2-incompatible
  features. Loader skips them silently rather than refusing the corpus.
  See `loader.go::LoadGitleaks` for the policy.
- No PCRE / Hyperscan / `go-regexp/v2` dependency. Zero new runtime deps
  beyond what kit/scope already pulls in (`BurntSushi/toml`).
- Allowlist regexes come from the vendored corpus or a `Policy`; they run
  under the same RE2 engine, so they stay linear-time.

## Rule semantics

`Apply` finds every rule's spans on the original input, merges them and
replaces once: a replacement is never scanned again. Overlapping and
adjacent spans merge; the earliest start wins, ties go to the longest,
then to the rule added first. Rules follow gitleaks v8.30.1:

- **Keywords**: a rule runs only when the lower-cased input contains one.
- **Secret group**: only that capture group is replaced. The loader sets
  an unset `secretGroup` to 1 when the pattern has exactly one group;
  with several groups the whole match is replaced.
- **Entropy**: a secret at or below the floor is not a finding.
- **Two modes**: `Scan` is detection with the vendored gitleaks rules plus the kit
  corpus patches below.
  `Apply`, `ApplyBytes` and `Spans` fail closed: stopwords never exempt,
  a regex exempts only when it matches the whole target, and a
  distinctive rule skips the keyword gate and the entropy floor. A rule
  is distinctive (`Rule.Distinctive()`) when every match starts with a
  literal of at least 3 characters (`ghp_`, `xoxb-`, `AKIA`, `sk-ant-`);
  of the 234 default rules 113 are, 121 are generic and keep both
  checks. Path and commit checks never hold on text.
- Kit patches the vendored corpus at load time, so a refresh keeps the
  patches: two upstream allowlist entries (an unanchored
  `true|false|null`, and the `author`/`primary` key names in
  `generic-api-key`), three regex patches and a keyword addition on `generic-api-key` (a
  value may end at `)`, and hold and end with `!`; `passphrase`, `pwd` and
  `pass` are names; the terminator and value class
  shared by the other rules are untouched, and a patch is skipped if the
  upstream text moved), two
  `generic-api-key` allowlists for values that name a secret rather than
  hold one, a regex patch on `sourcegraph-access-token` that drops its bare
  40-hex alternative (it matched every git object id near the vendor's name;
  only the `sgp_` forms are tokens), and two added rules:
  `generic-short-secret` (below) and `authorization-bearer-header`, the
  credential of an `Authorization: Bearer` header outside a curl command
  (the scheme stays readable; under 8 characters, such as `Bearer token`, is
  no credential). Rules scoped to a `path`
  run on all text; the scope is kept as data.

### The generic key rule

`generic-api-key` finds a secret-looking name assigned a value
(`password: …`, `api_key = "…"`, `db:password=…`). `Apply` keeps a
value that is a reference by its name and shape, and redacts anything
else under the same name:

| Kept | Example |
|------|---------|
| Kubernetes Secret name (lower-case, two parts or more) under `existingSecret*`, `*SecretName`, `secret_name`, `*SecretRef`, `secretKeyRef` | `existingSecret: postgresql-credentials-2024` |
| environment variable name under `*_env`, `*EnvVar`, `*_variable`, `*_var_name` | `password_env: DB_PASSWORD_V2` |
| Terraform reference | `password = var.db_password_v2` |
| lower-case file name with a key, certificate or config extension | `api_key_path: key-2024.pem` |

The same value under `password` is redacted
(`password: db-credentials-2024`), and so is a random value under
`secretName`.

The entropy floor is 3.5 in `Scan`. In `Apply`, `ApplyBytes` and
`Spans` it is 2.0 when the name right before the separator is
`password`, `passwd`, `passphrase`, `pwd`, `pass`, `secret` or
`secret_key` (`client_secret`, `db.password`, `db_pass`; not `password_hash`, `secretName`, `token`, `api_key`),
so `password: correct-horse-battery-41` and `PASSWORD=w8Kq2Zr5Lm` are
redacted although `Scan` reports nothing. A placeholder with digits
under those names (`min-8-chars`, `test-password-1`) is redacted too:
the redactor fails closed.

A value of 7 to 9 characters under those names (`PASSWORD=hunter2`) is
found by `generic-short-secret`, a rule of its own that starts only at a
strong name and takes the generic rule's allowlists, so
`existingSecret: db-creds` and `password: ${DB_PASS}` stay. Its floor is
3.5, which no value under 12 characters reaches: `Scan` finds nothing,
`Apply` redacts under the 2.0 floor. It is separate because a shorter
minimum on `generic-api-key` would read a short key name after a
keyword-bearing value (`"Authors","api_key":"…"`) as a value, and the
match would consume the quote the real secret's match starts after.

Upstream exempts any value of letters, hyphens, dots and underscores,
so `passphrase: purple-monkey-dishwasher` was kept. Under those names,
in redaction, three words or more joined by hyphens are redacted
(`apply_unless` on that allowlist, below); one word or two stay
(`password: changeme`), and so does the same value under `api_key` or
`token`. A placeholder such as `password: your-password-here` is
redacted too: the redactor fails closed. `Scan` keeps upstream's
behaviour.

Known limits: a value must end at a quote, whitespace, `;`, `)`, an
escaped newline or the end of input, so one followed by `,`, `]` or
`}` is missed, as are values under 7 characters, a value that starts
with `!`, and passphrases of one word or two, or joined by `_` or `.`;
and the name after `secret:` in a Secrets Manager ARN is redacted,
since the rule's match holds nothing of the ARN.

### Lowering the floor in your own rule

`RuleSpec.ApplyEntropy` (`apply_entropy` in a policy) is a list of
`{regex, entropy}`. It applies in redaction only. When a secret's
entropy is at or below the rule's floor, the first entry whose regex
finds the text of the match before the secret group sets the floor for
that match instead (0 means none). The rule needs `Entropy > 0` and a
`SecretGroup`, must not be distinctive, and every entry needs
`0 <= entropy < rule entropy`; otherwise `CompileRule` and
`NewFromPolicy` fail. An entry can only widen redaction.

`AllowlistSpec.ApplyUnless` (`apply_unless`) is an RE2 pattern tried, in
redaction only, on the same prefix: where it finds a match the allowlist
does not hold. It must compile. `Scan` ignores it.

## Replacement strategies

Per-Redactor, not per-Rule. Pick one:

| Strategy | Output for `OPENAI_API_KEY=sk-abc123def...` | Use when |
|----------|---------------------------------------------|----------|
| `Mask` (default) | `OPENAI_API_KEY=***REDACTED***` | Compliance / aggressive scrub |
| `Tag` | `OPENAI_API_KEY=<openai-api-key>` | Diagnosable logs (recommended) |
| `Hash` | `OPENAI_API_KEY=sha256:6ca13d52` | Log correlation across runs |
| `Custom` | user-supplied `func(Match) string` | Bespoke routing / metrics |

`Tag` reads each rule's preferred label (e.g. `<OPENAI_KEY>`) from the
loaded TOML when present; otherwise falls back to `<rule-id>`. `Custom`
panics are recovered and degraded to `Mask` so a buggy formatter cannot
take down the egress path.

## Allowlists

Comparison is literal, never regex — regex allowlists invite ReDoS back in
via the side door.

1. **Global** — `Redactor.AllowExact("AKIAIOSFODNN7EXAMPLE")`. A match is
   exempted only when it equals an entry **in full**.
2. **Per-rule** — loaded from TOML `allowlist_exact = [...]` keys. Same
   semantics, scoped to that rule.

Use for:

- Documentation examples (`AKIAIOSFODNN7EXAMPLE`).
- Local-dev placeholders, fixture data in tests.

Exempted matches are reported to `OnAllowed` observers and counted in
`Stats().Allowed`. An allowlisted value leaves the process unredacted, so
treat unexpected growth in that counter as a leak signal.

Never use an allowlist to whitelist a real customer's secret — that is a
backdoor disguised as ergonomics.

### The default instance is shared

`Default()` is one process-wide instance that telemetry, the notify sinks
and `cmdsurface` redact through. Do not call `AddRule`, `AddRules`,
`AllowExact`, `SetReplacement` or `OnMatch` on it: the change reaches
every other user of the package. To adjust rules, allowlists or the
strategy, build your own instance and keep it:

```go
r, err := redact.NewEmbedded()          // the default policy, private to you
r.AllowExact("AKIAIOSFODNN7EXAMPLE")
r, err = r.SetReplacement(redact.Hash)
```

Or load the corpora yourself: `LoadGitleaks(DefaultGitleaksPath())` and
`LoadPresidio(DefaultPresidioPath())`, then `redact.New().AddRules(...)`.

### Removed: substring allowlists

`Redactor.Allow(...)` and the TOML `allowlist = [...]` key matched by
**substring**, which was a redaction bypass: the comparison ran against
the matched secret, so any credential that merely embedded an entry
escaped redaction entirely.

```go
r.Allow("sk-test")      // also exempted the live key sk-testGENUINEPRODKEY...
r.Allow("@example.com") // also exempted victim@example.com.evil.tld
r.Allow("10.")          // also exempted Bearer abcdef10.0123456789abcdefgh
```

The last case was not hypothetical — token charsets admit digits and
dots, so a bare RFC1918 prefix exempted live bearer tokens in a
downstream consumer.

Both are gone. `Allow` no longer compiles; the `allowlist` TOML key is
ignored (rule packs still load, but the key exempts nothing — verify
anything relying on it). Migration is usually mechanical: replace the
prefix with the full literal value it stood in for.

```go
r.Allow("sk-test")                                // before
r.AllowExact("sk-test-fixture-key-0123456789")    // after
```

## Examples

### Log line redaction (slog handler wrap)

Pseudocode:

```
// Wrap any io.Writer (e.g. os.Stderr) so writes pass through Default().
type RedactWriter struct{ inner io.Writer }
func (w RedactWriter) Write(p []byte) (int, error) {
    return w.inner.Write(redact.Default().ApplyBytes(p))
}

handler := slog.NewTextHandler(RedactWriter{os.Stderr}, nil)
slog.SetDefault(slog.New(handler))
```

> [!CAUTION]
> Short lines cost microseconds, but a 4KB line still costs about 1.6ms
> (about 30x the 50µs budget). Measure before wrapping a high-volume
> emitter of long lines. See [PERF.md](../../../go/core/redact/PERF.md).

### LLM prompt cleaning

Pseudocode:

```
func sendPrompt(p string) (string, error) {
    cleaned := redact.Default().Apply(p)
    return llmClient.Complete(cleaned)
}
```

Prompts can absorb env vars, file contents, and prior tool output. The
default policy catches gitleaks-tracked secrets + Presidio PII before
they reach the model.

### Telemetry filtering with audit observer

Pseudocode:

```
r := redact.Default().OnMatch(func(m redact.Match) {
    // Never log m.Original — that defeats the point.
    metrics.Counter("redact.match", "rule", m.RuleID).Inc()
})

batch := buildTelemetryBatch()
clean := r.Apply(batch)
telemetryClient.Send(clean)
```

The observer fires once per merged region, after allowlist filtering and
before substitution, so it sees the actual matched text. Treat that text as toxic — increment
counters, never persist it.

### Custom strategy (route by rule)

Pseudocode:

```
r := redact.New()
r.AddRule("internal-id", `INTERNAL-\d{8}`, "")
r.SetReplacement(redact.Custom, func(m redact.Match) string {
    if m.RuleID == "internal-id" {
        return lookupAnonymisedAlias(m.Original) // hashed externally
    }
    return "***REDACTED***"
})
```

## Rule sources

| Corpus | Path | Refresh |
|--------|------|---------|
| Gitleaks content rules (~211) | [`go/core/scope/rules/gitleaks-content.toml`](../../../go/core/scope/rules/gitleaks-content.toml) (shared with kit/scope) | `make refresh-secret-rules` |
| Presidio PII pack (~11) | [`go/core/redact/rules/presidio-pii.toml`](../../../go/core/redact/rules/presidio-pii.toml) | `make refresh-pii-rules` |

`Default()` loads both at first use via `sync.Once`. Gitleaks loads
first; conflicting Presidio rule ids get the `-pii` suffix.

## Limits

- **Performance** — a literal prefilter skips the rules that cannot
  match an input before any regex runs, and never one that would. A
  short field costs microseconds; a 4KB clean payload about 1.6ms with
  the full default policy, still about 30x the design budget. Roadmap
  in [PERF.md](../../../go/core/redact/PERF.md).
- **No verified-secret check** — pattern matching only. We do not call
  provider APIs to confirm a match is a live key. That is trufflehog's
  territory, deliberately out of scope.
- **No volume / rate limiting** — kit/breaker (separate primitive) owns
  egress rate control.
- **No path/host filtering** — kit/scope owns FS guardrails;
  kit/netscope (future) owns network host filtering.
- **No structured-field awareness** — `Apply` operates on flat strings.
  Callers wrapping a structured logger should redact the value side
  only, not keys (per kit/log conventions).
- **Cross-language ports do not use RE2-equivalent engines.** v1 ships
  with documented input-size guidance.

## Maintaining PII rules

The Presidio PII pack lives at `rules/presidio-pii.toml`. It is
auto-generated by `internal/tools/vendor-presidio` and refreshed via:

```
make refresh-pii-rules
```

The refresh fetches the latest tagged Presidio release, stamps its tag
into the rule file's provenance header, and rewrites
`rules/{presidio-pii.toml,SOURCES.md,NOTICE,LICENSE}`. Same tag +
unchanged `internal/tools/vendor-presidio/curated.go` → byte-identical output.

### When to refresh

- New Presidio release announces a new recognizer covering a pattern
  class we don't already redact (e.g. a new national-ID format).
- Quarterly hygiene: bump the pin even with no curated changes so the
  attribution + LICENSE bytes stay current.
- After a leak postmortem identifies a pattern we missed.

### How to vet diffs

1. Read the upstream changelog at
   <https://github.com/microsoft/presidio/releases> for new recognizers.
2. If a new pattern is added: edit
   `internal/tools/vendor-presidio/curated.go` to include it. Verify it is
   RE2-clean by running `go test ./go/core/redact/...` after refresh.
3. Watch for over-broad patterns: anything that would redact common
   non-PII text (e.g. a 9-digit-number rule that swallows phone numbers
   AND order IDs). Either tighten the regex with anchors / word
   boundaries, or exempt the specific known-safe values via
   `Redactor.AllowExact(...)`. Prefer tightening the pattern: an
   allowlist entry is a standing exemption, not a fix.
4. If the upstream TOML schema or recognizer API changes (it has been
   stable since 2.x), update `loader.go::presidioRule` to match.

### How to handle Presidio API changes

The `vendor-presidio` tool deliberately does not parse Python source.
Recognizer files are scattered across
`presidio-analyzer/presidio_analyzer/predefined_recognizers/` in
inconsistent shapes; auto-extraction is brittle and pulls in a Python
toolchain at vendor time. Instead, the curated rule body lives in
`internal/tools/vendor-presidio/curated.go` and the tool stamps provenance
headers around it.

Trade-off: refresh is partly manual (must read the changelog and update
`curated.go` for new recognizers). Benefit: the tool is dependency-free
and idempotent — same tag → byte-identical output.

## Refreshing all rule corpora

```
make refresh-rules     # gitleaks + Presidio in one step
```

Both refresh targets are independent and safe to run in any order.

## Related pages

- [`go/core/redact/README.md`](../../../go/core/redact/README.md): package README
- [`go/core/redact/PERF.md`](../../../go/core/redact/PERF.md): performance budget + optimization roadmap
- [`go/core/redact/rules/README.md`](../../../go/core/redact/rules/README.md): the embedded Presidio pack
- [cmdsurface.md#redaction](cmdsurface.md#redaction): the audit sink pipeline, which applies `Default()` to every record
- [scope.md](scope.md): sibling guardrail for FS paths
- [breaker.md](breaker.md): egress volume and rate control
- [go-primitives.md](go-primitives.md#i-need-guardrails-on-what-my-tool-can-do): guardrail primitives index

## Caller validators

`WithValidator(ruleID, fn)` narrows one rule: a match is redacted only when `fn(match)` is true, with `match` the secret span (`Match.Original`). It runs in addition to the checks kit applies itself (token boundary, Luhn, SSN and ITIN structure), never instead, so a validator on a kit rule id only removes findings. Ids compare exactly (a Presidio rule renamed at load is `-pii` suffixed). Several validators on one id must all accept. A panicking `fn` counts as accepting (fail closed).

Validators are set at `New` and read-only afterwards, so a `Redactor` stays safe for concurrent `Apply`, `Scan` and `Spans` and `fn` must be concurrency-safe. There is no runtime registration: `AddRule` is already unsafe alongside `Apply`. `New` panics on an empty id or nil `fn`. `NewEmbedded(opts...)` and `NewFromPolicy(p, opts...)` forward options, so `redact.NewEmbedded(redact.WithValidator("iban", redact.ValidateIBAN))` is the way to checksum the built-in IBAN rule. Only `Default()` has none. Validators are not part of a `Policy`: `NewFromPolicy(r.Policy())` drops them, which redacts more than `r` did. No built-in rule uses the exported validators, so default output and the cross-SDK vectors are unchanged.

| Validator | Accepts |
|-----------|---------|
| `ValidateIBAN(s)` | registry country and length (SWIFT release 101), check digits 02-98, ISO 7064 mod-97-10; spaces and case ignored; territory prefixes GF, GP, MQ, RE, YT, PM, BL, MF, NC, PF, TF, WF (as FR), GG, IM, JE (as GB) and AX (as FI) use the parent's length and accept the parent's or their own check |
| `ValidatePhone(s)` | digits plus space, hyphen, dot, non-empty parentheses, optional leading `+`; 7-15 digits with `+`, else 8-15; one leading `00` not counted; `+0...` and `+00...` rejected |
| `NormalizeE164(s)` | `+` or single `00` prefixed input to `+<digits>`, same digit counts as `ValidatePhone`, country code not 0; national numbers report false |
| `ValidateNIR(s)` | FR NIR: 13 characters plus key `97 - (n mod 97)`, Corsica 2A/2B as 19/18; spaces and dots ignored; first digit 1, 2, 7 or 8; month 01-12, 20-42 or 50-99 |
| `ValidateSIN(s)` | CA SIN: 9 digits, Luhn, first digit not 0 or 8; spaces and hyphens ignored |

```go
r := redact.New(redact.WithValidator("iban", redact.ValidateIBAN))
r.AddRule("iban", `\b[A-Z]{2}\d{2}[A-Z0-9]{11,30}\b`, "")
```

`LoadPresidioReader(r io.Reader)` parses the same TOML layout as `LoadPresidio(path)` from any reader and compiles it the same way.
