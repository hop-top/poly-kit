# Vendored Sources

| File              | Source                                                  | License |
|-------------------|---------------------------------------------------------|---------|
| presidio-pii.toml | github.com/microsoft/presidio @ 2.2.366                 | MIT     |
| LICENSE           | github.com/microsoft/presidio @ 2.2.366                 | MIT     |

## Pinned Commit

- Tag:    2.2.366
- URL:    https://github.com/microsoft/presidio/tree/2.2.366/presidio-analyzer/presidio_analyzer/predefined_recognizers

## Refresh

```
make refresh-pii-rules
```

The Makefile target re-runs `internal/tools/vendor-presidio` against the latest
tagged release. Same tag → byte-identical output (idempotent). See
`docs/adopters/reference/redact.md` "Maintaining PII rules" for vetting guidance.

## Coverage (v1)

email, phone (US + E.164; token boundary checked in code), us-ssn and us-itin
(token boundary and structure checked in code), credit-card (Luhn and
token-boundary checked in code), iban, ipv4, ipv6, us-passport and us-driver-license (token boundary checked
in code).

## Dropped Patterns

The following upstream Presidio patterns were dropped because they use
RE2-incompatible features (backreferences or lookaround) or because
their false-positive rate in unstructured text is unacceptable:

- `CRYPTO` (Bitcoin/Eth address detection): too noisy without context
  classifier; bring back when we have entropy filtering.
- `MEDICAL_LICENSE`: state-specific patterns differ wildly; punt to v2.
- `UK_NHS`: locale-specific; not in v1 coverage target.
- `URL`: belongs to a separate URL-redact rule, not PII.
- The bare-`::` pattern of the IP recognizer (the unspecified
  address alone, scored 0.1 upstream): kit rules carry no score, and as a
  match it rewrites code and prose (`f :: Int`, `a :: b`) while the
  address holds no personal data. Pinned by the redact-v1 vectors
  `default-pii-ipv6-not-bare-unspecified`, `default-pii-ipv6-not-type-signature`,
  `default-pii-ipv6-not-spaced-separator` and `ipv6-rule-not-parenthesised-unspecified`.

## Conflict Resolution

When loaded alongside the gitleaks corpus, rule-id collisions resolve
in favour of gitleaks (its corpus is broader and updated more often).
PII rules with conflicting ids get the suffix `-pii` at load time
(see `loader.go::Default()`).

## Provenance Note

Patterns were hand-translated rather than mined automatically because
Presidio's recognizers are Python `Pattern` objects, not portable
regex strings. The TS + Python ports of kit/redact load this same TOML
verbatim — keeps the three runtimes in sync without re-derivation.

Deviations from upstream in retained patterns:

- `ipv6`: upstream wraps its IPv6 alternatives in lookaround, which RE2
  lacks: no word character or `:` before, and no word character, `:`,
  or `.` followed by a digit after. Each alternative here starts with `\b`
  (or `\B` before a leading `::`) and ends with `\b` (or `\B` after a trailing
  `::`). Where the two differ, this rule redacts an address next to a
  colon or before a dot and digit that upstream rejects (`x:fe80::1`,
  `fe80::1.5`), pinned by `ipv6-rule-boundary-approximation`. Scope resolution between
  identifiers that are not all hex digits is left alone either way,
  pinned by `default-pii-ipv6-not-scope-resolution`, `ipv6-rule-not-rust-path-call` and
  `ipv6-rule-not-rust-self-path`.
- `ipv6` known false positives, matched upstream too: code whose tokens
  around `::` are all hex digits, such as `x[::2]`, `::face()`, `<f64 as Add>::add`,
  `cc::add` and `dead::beef`. `ipv6-rule-known-false-positive-slice` and
  `ipv6-rule-known-false-positive-hex-path` pin two of them.
- `ipv6` zone id: upstream takes `%[0-9a-zA-Z]+`; here `%[0-9a-zA-Z._-]+`, also after a
  trailing `::`, pinned by `ipv6-rule-zone-dotted` and
  `ipv6-rule-zone-after-trailing-compressed`.
- `ipv6` prefix length: upstream also takes a trailing `/nn`; this rule
  stops before it.
