package main

import "fmt"

// piiBody is the curated rule TOML body, byte-identical to what we want
// committed under go/core/redact/rules/presidio-pii.toml minus the
// AUTO-GENERATED provenance header (which is stamped per-tag at render
// time).
//
// Edit this when refreshing for a new Presidio release: review the
// upstream changelog at https://github.com/microsoft/presidio/releases
// for new recognizers, add corresponding rules here, then re-run the
// tool. Patterns must be RE2-clean — verify in
// go/core/redact/loader_test.go (patterns that fail to compile are
// skipped silently at load time, but tests should still pass).
const piiBody = `
[[rule]]
id = "email"
description = "Email address (RFC 5322 simplified)."
pattern = '''([a-zA-Z0-9._%+\-]+@[a-zA-Z0-9.\-]+\.[a-zA-Z]{2,})'''
replacement = "<EMAIL>"

[[rule]]
id = "phone-e164"
description = "International phone number in E.164 format (+CCNNNNNNNNN); token boundary checked in code."
pattern = '''\+[1-9]\d{6,14}'''
replacement = "<PHONE>"

[[rule]]
id = "phone-us"
description = "US phone number with optional country code, dashes/dots/parens; token boundary checked in code."
pattern = '''(?:\+?1[\s.\-]?)?\(?\d{3}\)?[\s.\-]\d{3}[\s.\-]\d{4}'''
replacement = "<PHONE>"

[[rule]]
id = "us-ssn"
description = "US Social Security Number (NNN-NN-NNNN; token boundary and area/group/serial checked in code)."
pattern = '''\d{3}-\d{2}-\d{4}'''
replacement = "<SSN>"

[[rule]]
id = "us-itin"
description = "US Individual Taxpayer Identification Number (9XX-NN-NNNN; token boundary and IRS group range checked in code)."
pattern = '''9\d{2}-\d{2}-\d{4}'''
replacement = "<ITIN>"

[[rule]]
id = "credit-card"
description = "Credit card number (Visa/MC/Amex/Discover; 13-19 digits with optional separators; Luhn and token boundary checked in code)."
pattern = '''(?:\d[ \-]?){12,18}\d'''
replacement = "<CREDIT_CARD>"

[[rule]]
id = "iban"
description = "International Bank Account Number (ISO 13616, 15-34 alphanumeric chars after country prefix)."
pattern = '''\b[A-Z]{2}\d{2}[A-Z0-9]{11,30}\b'''
replacement = "<IBAN>"

[[rule]]
id = "ipv4"
description = "IPv4 dotted-quad address."
pattern = '''\b(?:(?:25[0-5]|2[0-4]\d|1\d\d|[1-9]?\d)\.){3}(?:25[0-5]|2[0-4]\d|1\d\d|[1-9]?\d)\b'''
replacement = "<IP>"

[[rule]]
id = "ipv6"
description = "IPv6 address: full, compressed (::) with any split of groups around it, IPv4-embedded or -mapped, optional zone id. A bare :: is left alone (upstream scores it near zero). Alternatives run longest form first; boundaries stand in for upstream lookaround."
pattern = '''\b(?:[0-9a-fA-F]{1,4}:){6}(?:(?:25[0-5]|2[0-4]\d|1\d\d|[1-9]?\d)\.){3}(?:25[0-5]|2[0-4]\d|1\d\d|[1-9]?\d)\b|\b(?:[0-9a-fA-F]{1,4}:){1,5}:(?:[0-9a-fA-F]{1,4}:){0,4}(?:(?:25[0-5]|2[0-4]\d|1\d\d|[1-9]?\d)\.){3}(?:25[0-5]|2[0-4]\d|1\d\d|[1-9]?\d)\b|\B::(?:[fF]{4}(?::0{1,4})?:)?(?:(?:25[0-5]|2[0-4]\d|1\d\d|[1-9]?\d)\.){3}(?:25[0-5]|2[0-4]\d|1\d\d|[1-9]?\d)\b|\b(?:[0-9a-fA-F]{1,4}:){7}[0-9a-fA-F]{1,4}(?:%[0-9a-zA-Z._-]+)?\b|\b[0-9a-fA-F]{1,4}:(?::[0-9a-fA-F]{1,4}){1,6}(?:%[0-9a-zA-Z._-]+)?\b|\b(?:[0-9a-fA-F]{1,4}:){1,2}(?::[0-9a-fA-F]{1,4}){1,5}(?:%[0-9a-zA-Z._-]+)?\b|\b(?:[0-9a-fA-F]{1,4}:){1,3}(?::[0-9a-fA-F]{1,4}){1,4}(?:%[0-9a-zA-Z._-]+)?\b|\b(?:[0-9a-fA-F]{1,4}:){1,4}(?::[0-9a-fA-F]{1,4}){1,3}(?:%[0-9a-zA-Z._-]+)?\b|\b(?:[0-9a-fA-F]{1,4}:){1,5}(?::[0-9a-fA-F]{1,4}){1,2}(?:%[0-9a-zA-Z._-]+)?\b|\b(?:[0-9a-fA-F]{1,4}:){1,6}:[0-9a-fA-F]{1,4}(?:%[0-9a-zA-Z._-]+)?\b|\B:(?::[0-9a-fA-F]{1,4}){1,7}(?:%[0-9a-zA-Z._-]+)?\b|\b(?:[0-9a-fA-F]{1,4}:){1,7}:(?:%[0-9a-zA-Z._-]+\b|\B)'''
replacement = "<IP>"

[[rule]]
id = "us-passport"
description = "US passport number (9 digits, may be prefixed with letter; token boundary checked in code)."
pattern = '''[A-Z]?\d{9}'''
replacement = "<US_PASSPORT>"

[[rule]]
id = "us-driver-license"
description = "US driver license — generic 7-13 alphanumeric. State-specific patterns vary widely; this is a coarse catch; token boundary checked in code."
pattern = '''[A-Z]\d{7,13}'''
replacement = "<US_DRIVER_LICENSE>"
`

func renderTOML(tag string) string {
	return fmt.Sprintf(`# Vendored Presidio PII patterns. AUTO-GENERATED — refresh via
# `+"`make refresh-pii-rules`"+` when bumping the Presidio pin.
#
# Source:  github.com/%s/%s @ %s
# License: MIT (see LICENSE in this dir; original Microsoft Presidio © 2020)
# Refresh: make refresh-pii-rules
#
# Patterns hand-curated from
# presidio-analyzer/presidio_analyzer/predefined_recognizers/*.py and
# verified RE2-clean. Patterns that used backrefs or lookaround in
# upstream were dropped (see SOURCES.md "Dropped patterns" section),
# except ipv6. Its lookaround is approximated with \b and \B, pinned by
# the redact-v1 vector ipv6-rule-boundary-approximation; upstream's
# bare-"::" pattern is dropped, pinned by
# default-pii-ipv6-not-bare-unspecified and
# ipv6-rule-not-parenthesised-unspecified. SOURCES.md
# "Provenance Note" lists every deviation and the vectors that pin it.
%s`, owner, repo, tag, piiBody)
}

func renderSources(tag string) string {
	return fmt.Sprintf(`# Vendored Sources

| File              | Source                                                  | License |
|-------------------|---------------------------------------------------------|---------|
| presidio-pii.toml | github.com/%s/%s @ %s                 | MIT     |
| LICENSE           | github.com/%s/%s @ %s                 | MIT     |

## Pinned Commit

- Tag:    %s
- URL:    https://github.com/%s/%s/tree/%s/presidio-analyzer/presidio_analyzer/predefined_recognizers

## Refresh

`+"```"+`
make refresh-pii-rules
`+"```"+`

The Makefile target re-runs `+"`internal/tools/vendor-presidio`"+` against the latest
tagged release. Same tag → byte-identical output (idempotent). See
`+"`docs/adopters/reference/redact.md`"+` "Maintaining PII rules" for vetting guidance.

## Coverage (v1)

email, phone (US + E.164; token boundary checked in code), us-ssn and us-itin
(token boundary and structure checked in code), credit-card (Luhn and
token-boundary checked in code), iban, ipv4, ipv6, us-passport and us-driver-license (token boundary checked
in code).

## Dropped Patterns

The following upstream Presidio patterns were dropped because they use
RE2-incompatible features (backreferences or lookaround) or because
their false-positive rate in unstructured text is unacceptable:

- `+"`CRYPTO`"+` (Bitcoin/Eth address detection): too noisy without context
  classifier; bring back when we have entropy filtering.
- `+"`MEDICAL_LICENSE`"+`: state-specific patterns differ wildly; punt to v2.
- `+"`UK_NHS`"+`: locale-specific; not in v1 coverage target.
- `+"`URL`"+`: belongs to a separate URL-redact rule, not PII.
- The bare-`+"`::`"+` pattern of the IP recognizer (the unspecified
  address alone, scored 0.1 upstream): kit rules carry no score, and as a
  match it rewrites code and prose (`+"`f :: Int`"+`, `+"`a :: b`"+`) while the
  address holds no personal data. Pinned by the redact-v1 vectors
  `+"`default-pii-ipv6-not-bare-unspecified`"+`, `+"`default-pii-ipv6-not-type-signature`"+`,
  `+"`default-pii-ipv6-not-spaced-separator`"+` and `+"`ipv6-rule-not-parenthesised-unspecified`"+`.

## Conflict Resolution

When loaded alongside the gitleaks corpus, rule-id collisions resolve
in favour of gitleaks (its corpus is broader and updated more often).
PII rules with conflicting ids get the suffix `+"`-pii`"+` at load time
(see `+"`loader.go::Default()`"+`).

## Provenance Note

Patterns were hand-translated rather than mined automatically because
Presidio's recognizers are Python `+"`Pattern`"+` objects, not portable
regex strings. The TS + Python ports of kit/redact load this same TOML
verbatim — keeps the three runtimes in sync without re-derivation.

Deviations from upstream in retained patterns:

- `+"`ipv6`"+`: upstream wraps its IPv6 alternatives in lookaround, which RE2
  lacks: no word character or `+"`:`"+` before, and no word character, `+"`:`"+`,
  or `+"`.`"+` followed by a digit after. Each alternative here starts with `+"`\\b`"+`
  (or `+"`\\B`"+` before a leading `+"`::`"+`) and ends with `+"`\\b`"+` (or `+"`\\B`"+` after a trailing
  `+"`::`"+`). Where the two differ, this rule redacts an address next to a
  colon or before a dot and digit that upstream rejects (`+"`x:fe80::1`"+`,
  `+"`fe80::1.5`"+`), pinned by `+"`ipv6-rule-boundary-approximation`"+`. Scope resolution between
  identifiers that are not all hex digits is left alone either way,
  pinned by `+"`default-pii-ipv6-not-scope-resolution`"+`, `+"`ipv6-rule-not-rust-path-call`"+` and
  `+"`ipv6-rule-not-rust-self-path`"+`.
- `+"`ipv6`"+` known false positives, matched upstream too: code whose tokens
  around `+"`::`"+` are all hex digits, such as `+"`x[::2]`"+`, `+"`::face()`"+`, `+"`<f64 as Add>::add`"+`,
  `+"`cc::add`"+` and `+"`dead::beef`"+`. `+"`ipv6-rule-known-false-positive-slice`"+` and
  `+"`ipv6-rule-known-false-positive-hex-path`"+` pin two of them.
- `+"`ipv6`"+` zone id: upstream takes `+"`%%[0-9a-zA-Z]+`"+`; here `+"`%%[0-9a-zA-Z._-]+`"+`, also after a
  trailing `+"`::`"+`, pinned by `+"`ipv6-rule-zone-dotted`"+` and
  `+"`ipv6-rule-zone-after-trailing-compressed`"+`.
- `+"`ipv6`"+` prefix length: upstream also takes a trailing `+"`/nn`"+`; this rule
  stops before it.
`, owner, repo, tag, owner, repo, tag, tag, owner, repo, tag)
}

func renderNotice(tag string) string {
	return fmt.Sprintf(`kit/redact vendored PII rules

This directory contains regex patterns hand-translated from the
Microsoft Presidio project (https://github.com/%s/%s), pinned to
release %s.

Original work Copyright (c) Microsoft Corporation. Licensed under the
MIT License (see LICENSE).

Modifications by the kit project: regex strings extracted from
Presidio's Python recognizers and reformatted into a Go-friendly TOML
schema. RE2-incompatible patterns dropped (see SOURCES.md). Retained
patterns keep upstream semantics, except where SOURCES.md lists a
deviation (ipv6).
`, owner, repo, tag)
}
