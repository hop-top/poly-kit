# redact

## What it answers

What text may leave the process: secrets, tokens and PII stripped from log
lines, telemetry payloads, LLM prompts and error reports. Which paths may be
touched is `go/core/scope`; how much and how fast an operation may run is
`go/core/breaker`.

## Use it when

- build a redactor in code → `redact.New().AddRule(id, pattern, replacement)`, `AddRules(rules...)`
- use the package default (gitleaks + Presidio loaded) → `redact.Default()`
- redact text → `Redactor.Apply(s)`, `Redactor.ApplyBytes(b)`
- audit without replacing → `Redactor.Scan(s)` (gitleaks detection); the regions `Apply` replaces → `Redactor.Spans(s)`
- rule internals and policy as data → `Redactor.Rules()`, `Rule.Spec()`, `Redactor.Policy()`, `NewFromPolicy(p)`, `CompileRule(spec)`
- default policy with no env override → `redact.NewEmbedded()`
- choose a strategy → `Redactor.SetReplacement(redact.Mask | Tag | Hash | Custom)`
- pass through a known-safe literal → `Redactor.AllowExact("AKIAIOSFODNN7EXAMPLE")`
- validate a PII match beyond its regex → `redact.New(redact.WithValidator(id, redact.ValidateIBAN))`; also `ValidatePhone`, `NormalizeE164`, `ValidateNIR`, `ValidateSIN`
- load Presidio TOML from a reader → `redact.LoadPresidioReader(r)`
- observe matches and counters → `Redactor.OnMatch`, `Redactor.OnAllowed`, `Redactor.Stats()`
- swap a rule corpus → `KIT_REDACT_RULES_PATH`, `KIT_REDACT_PII_RULES_PATH`

## Quick start

```go
clean := redact.Default().Apply(prompt)
resp, err := llmClient.Complete(clean)
```

## Contract

- The engine is stdlib `regexp` (RE2): linear-time by design, so backrefs and lookaround are absent. Upstream patterns using them are skipped silently by `loader.go::LoadGitleaks`; `NewFromPolicy` fails on them.
- Single pass: spans from every rule are found on the original text, overlapping and adjacent ones merged (earliest start wins, then the longest, then the rule added first), and replaced once. No rule sees another's placeholder.
- gitleaks v8.30.1 rule semantics: keyword gate, secret group (unset → the only group, else the whole match), inclusive entropy floor, global and per-rule allowlists. Kit patches (`gitleaksPatches` in `loader.go`, applied at load so a refresh keeps them; a patch whose upstream text moved is skipped, not misapplied) fix upstream allowlist entries that exempt live secrets, let a `generic-api-key` value end at `)` and hold and end with `!` (two regex patches, that rule only), make `passphrase`, `pwd` and `pass` names (a regex patch and a keyword addition), add its Apply-only floor entry, skip its all-letter allowlist under strong names (`apply_unless`; three hyphen-joined words or more are then redacted), add the Apply-only rule `generic-short-secret` (7-9 character values under strong names; it takes the generic rule's allowlists), and drop the bare 40-hex alternative of `sourcegraph-access-token` (every git object id matched; only the `sgp_` forms stay), add the rule `authorization-bearer-header`, and give `generic-api-key` two allowlists for values that name a secret: a Kubernetes Secret name under `existingSecret`/`secretName`/`secretRef`, a variable name under `*_env`, a Terraform reference, a lower-case file name. A random value under those names is still redacted.
- `generic-api-key` floor: 3.5 in `Scan`; in `Apply`/`ApplyBytes`/`Spans` it is 2.0 right after `password`, `passwd`, `passphrase`, `pwd`, `pass`, `secret` or `secret_key` (`client_secret`, `db.password`, `db_pass`; bare `pass` needs a non-letter, non-`=` before it, so `bypass` is no name; not `password_hash`, `secretName`, `token`, `api_key`), so a 10-11 character value or a passphrase there is redacted, and `generic-short-secret` redacts a 7-9 character one (its floor of 3.5 is out of reach under 12 characters, so `Scan` finds none). Placeholders such as `min-8-chars` and `test-password-1` under those names are redacted too (fail closed). Limits: values under 7 characters, starting with `!` or or closed by `,` are missed, as are passphrases of one word or two or joined by `_` or `.`; an ARN's name after `secret:` is redacted.
- `AllowlistSpec.ApplyUnless` (`apply_unless` in a policy): an RE2 pattern, Apply-only (`Scan` ignores it), tried on the match text before the secret group; where it finds a match the allowlist does not hold. Must compile.
- `RuleSpec.ApplyEntropy` (`apply_entropy` in a policy): `[{regex, entropy}]`, Apply-only, `Scan` ignores it. When a secret's entropy is at or below the rule floor, the first entry whose regex finds the match text before the secret group sets the floor for that match (0 = none). Compile fails unless `0 <= entropy < rule floor`, the rule has a secret group and is not distinctive: an entry can only widen redaction.
- Two modes. `Scan` is detection with the vendored gitleaks rules plus the kit patches: keyword gate, entropy floor, substring allowlist regexes and stopwords. `Apply`/`ApplyBytes`/`Spans` fail closed: stopwords never exempt, a regex exempts only when it matches the whole target, and a distinctive rule (`Rule.Distinctive()`: every match starts with a literal of 3+ characters, such as `ghp_` or `AKIA`) skips the keyword gate and the entropy floor. Generic rules keep both. Paths and commits never hold on text; rules scoped to a path still run.
- Allowlists are literal, never regex, and match only in full. `Redactor.Allow` and the TOML `allowlist` key were substring-based redaction bypasses; `Allow` no longer compiles and the key is ignored, so migrate to `AllowExact` with the full literal.
- Replacement strategy is per-Redactor, not per-Rule. `Tag` reads each rule's preferred label from the TOML, else `<rule-id>`. A panicking `Custom` formatter is recovered and degraded to `Mask`.
- Allowlisted matches leave the process unredacted, fire `OnAllowed` and count in `Stats().Allowed`; unexpected growth there is a leak signal.
- `OnMatch` fires once per merged region, after allowlist filtering and before substitution, so it sees the matched secret. Count it, never persist it.
- `Default()` loads both corpora once via `sync.Once`: gitleaks first, then Presidio, with conflicting ids suffixed `-pii`. `contracts/redact-v1/rules.json` is that policy as data, embedded by the ports. The instance is shared (telemetry, notify sinks and cmdsurface use it): do not call `AddRule`, `AllowExact`, `SetReplacement` or `OnMatch` on it. For a variant, build your own with `NewEmbedded()` or `NewFromPolicy(p)` (from `EmbeddedPolicy()`), or `New()` plus `LoadGitleaks`/`LoadPresidio` and `AddRules`.
- `rules/presidio-pii.toml` is auto-generated by `internal/tools/vendor-presidio`; edit `curated.go`, not the TOML. Same upstream tag plus unchanged `curated.go` gives byte-identical output.
- A literal prefilter skips rules that cannot match before any regex runs; it never skips a rule that would match. A short field costs microseconds; a 4KB line still costs about 1.4ms with the full default policy, about 30x the 50µs budget. Measure before redacting multi-KB text per call on a latency-critical path; see [PERF.md](PERF.md).

- `WithValidator` is construction-time only (`NewEmbedded` and `NewFromPolicy` forward it; `Policy()` does not carry it) and narrows a rule (runs after kit's own checks); the exported validators are in no built-in rule, so `Default()` and `contracts/redact-v1` are unaffected. A panicking validator counts as accepting.

## Neighbours

- `go/core/scope`: FS path guardrails, and the shared home of `rules/gitleaks-content.toml`.
- `go/core/breaker`: egress volume and rate control.
- `contracts/redact-v1`: cross-SDK vectors; the Rust port is `sdk/rs/src/redact`.
- `internal/tools/vendor-presidio`: the vendoring tool behind `make refresh-pii-rules`.
- Network host filtering (`kit/netscope`) is future work and does not live here.

## See also

- [Redact reference](../../../docs/adopters/reference/redact.md): API table, RE2 rationale, strategies, allowlists, examples, rule sources, limits, PII pack maintenance
- [PERF.md](PERF.md): performance budget and optimization roadmap
- [Scope reference](../../../docs/adopters/reference/scope.md): sibling guardrail for FS paths
