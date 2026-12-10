# Changelog

## [0.5.0-alpha.9](https://github.com/hop-top/poly-kit/compare/kit-php/v0.5.0-alpha.8...kit-php/v0.5.0-alpha.9) (2026-12-10)

The hop-top team is happy to announce Kit's PHP SDK 0.5.0-alpha.9. This release includes new features and bug fixes.


### Features

* **skills:** map installed kit version to its release tag ([b87eb20](https://github.com/hop-top/poly-kit/commit/b87eb20630234aeec17b2a4ac0dfb1fa47f2a048))


### Bug Fixes

* **cli:** refuse unregistered --format value as usage error ([ac32848](https://github.com/hop-top/poly-kit/commit/ac328480d4ea06327b485d3d6809545b440ec6e2))

Full diff: [kit-php/v0.5.0-alpha.8...kit-php/v0.5.0-alpha.9](https://github.com/hop-top/poly-kit/compare/kit-php/v0.5.0-alpha.8...kit-php/v0.5.0-alpha.9)

## [0.5.0-alpha.8](https://github.com/hop-top/poly-kit/compare/kit-php/v0.5.0-alpha.7...kit-php/v0.5.0-alpha.8) (2026-12-01)

The hop-top team is happy to announce Kit's PHP SDK 0.5.0-alpha.8. This release includes new features.


### Features

* **sdk/py:** kv port on sqldb, cross-language kv gate ([795bf03](https://github.com/hop-top/poly-kit/commit/795bf03a0edb3db2d82140cd8f337a750a4faa5c))

Full diff: [kit-php/v0.5.0-alpha.7...kit-php/v0.5.0-alpha.8](https://github.com/hop-top/poly-kit/compare/kit-php/v0.5.0-alpha.7...kit-php/v0.5.0-alpha.8)

## [0.5.0-alpha.7](https://github.com/hop-top/poly-kit/compare/kit-php/v0.5.0-alpha.6...kit-php/v0.5.0-alpha.7) (2026-11-28)

The hop-top team is happy to announce Kit's PHP SDK 0.5.0-alpha.7. This release includes new features and bug fixes.


### ⚠ BREAKING CHANGES

* **php:** a failed up restores the backup instead of being left applied

### Features

* **php:** upgrade Migrator, ConfigFile and FsDir drivers ([e33633f](https://github.com/hop-top/poly-kit/commit/e33633fdb6ee27c50cdb1cb3e753ed5fdf390cff))
* **php:** upgrade namespace, document migrator, conformance runner ([3d56b55](https://github.com/hop-top/poly-kit/commit/3d56b55026c280e0834f7cd33def6423ce52e5d5))
* **php:** upgrade sqlite and postgres drivers over PDO ([8e32451](https://github.com/hop-top/poly-kit/commit/8e324518b6fa2f96091935f11d76c8919b1be413))
* **skills:** each skill states the release it expects and how to update itself ([431e0a2](https://github.com/hop-top/poly-kit/commit/431e0a27d5ff943f7f961b28157fb29cc066a3d2))
* **skills:** hop-top-kit-php skill ([eb84e1d](https://github.com/hop-top/poly-kit/commit/eb84e1dc440b29848b7c372adb3a57323f5e779e))
* **skills:** probed install and update commands per channel ([fcfea33](https://github.com/hop-top/poly-kit/commit/fcfea3387bf3bd7f029ed35db462d3bb50e99016))


### Bug Fixes

* **php:** a failed up restores the backup instead of being left applied ([ce073ca](https://github.com/hop-top/poly-kit/commit/ce073ca9d5391057c06a786801fa476513d0d9ba))
* **skills:** descriptions on one frontmatter line ([cc7f856](https://github.com/hop-top/poly-kit/commit/cc7f8560981c0c639543b92e875a654e137ddc22))
* **skills:** docs links follow the poly-kit default branch ([91c472f](https://github.com/hop-top/poly-kit/commit/91c472f2a7ef5c8b5a6e895cc3161c57838ac641))

Full diff: [kit-php/v0.5.0-alpha.6...kit-php/v0.5.0-alpha.7](https://github.com/hop-top/poly-kit/compare/kit-php/v0.5.0-alpha.6...kit-php/v0.5.0-alpha.7)

## [0.5.0-alpha.6](https://github.com/hop-top/poly-kit/compare/kit-php/v0.5.0-alpha.5...kit-php/v0.5.0-alpha.6) (2026-11-15)

The hop-top team is happy to announce Kit's PHP SDK 0.5.0-alpha.6. This release includes maintenance release with bug fixes.


### Bug Fixes

* **php/serve:** read cancel afresh after a tick ([0272e4a](https://github.com/hop-top/poly-kit/commit/0272e4a98dc2ac2a2e220d96379b98c1e6e024a3))
* **php/serve:** skip stopped on finish once run cancelled ([b164ebc](https://github.com/hop-top/poly-kit/commit/b164ebcbd2853b25377178dfb15e4b407405f962))

Full diff: [kit-php/v0.5.0-alpha.5...kit-php/v0.5.0-alpha.6](https://github.com/hop-top/poly-kit/compare/kit-php/v0.5.0-alpha.5...kit-php/v0.5.0-alpha.6)

## [0.5.0-alpha.5](https://github.com/hop-top/poly-kit/compare/kit-php/v0.5.0-alpha.4...kit-php/v0.5.0-alpha.5) (2026-11-15)

The hop-top team is happy to announce Kit's PHP SDK 0.5.0-alpha.5. This release includes new features and bug fixes.


### ⚠ BREAKING CHANGES

* **php/mcp:** unannotated destructive-named leaves now blocked on remote surfaces

### Features

* **php/cli:** kit CLI root with delegation gate ([a464966](https://github.com/hop-top/poly-kit/commit/a4649661817dbd556ed6659f3f41a556410c0484))
* **php/mcp:** infer destructive from leaf name in safety gate ([cdb2259](https://github.com/hop-top/poly-kit/commit/cdb225983f86eb231e8b5b7020c65d45fb760566))


### Bug Fixes

* **php:** register scaffold commands with addCommand ([03ed043](https://github.com/hop-top/poly-kit/commit/03ed043b551e63aaf1c8cd460feece12372720c6))

Full diff: [kit-php/v0.5.0-alpha.4...kit-php/v0.5.0-alpha.5](https://github.com/hop-top/poly-kit/compare/kit-php/v0.5.0-alpha.4...kit-php/v0.5.0-alpha.5)

## [0.5.0-alpha.4](https://github.com/hop-top/poly-kit/compare/kit-php/v0.5.0-alpha.3...kit-php/v0.5.0-alpha.4) (2026-10-30)

The hop-top team is happy to announce Kit's PHP SDK 0.5.0-alpha.4. This release includes new features and bug fixes.


### Features

* **mcp:** toolNameSeparator mount option in php sdk ([04b9577](https://github.com/hop-top/poly-kit/commit/04b957797a953e2c8a4242e1701adf9f99ba61cd))
* **php/mcp:** audit mount hook for refusals ([220df04](https://github.com/hop-top/poly-kit/commit/220df04bf79a18da6292cedd8df939ab1fdaab3b))
* **php/mcp:** stdio transport ([97852f1](https://github.com/hop-top/poly-kit/commit/97852f1e14ceb442cc46bc7863769717b95f8854))


### Bug Fixes

* **mcp:** no reply to notifications; ping returns {} ([f24c097](https://github.com/hop-top/poly-kit/commit/f24c09796642894a2329a6170a160283a15c38af))

Full diff: [kit-php/v0.5.0-alpha.3...kit-php/v0.5.0-alpha.4](https://github.com/hop-top/poly-kit/compare/kit-php/v0.5.0-alpha.3...kit-php/v0.5.0-alpha.4)

## [0.5.0-alpha.3](https://github.com/hop-top/poly-kit/compare/kit-php/v0.5.0-alpha.2...kit-php/v0.5.0-alpha.3) (2026-10-27)

The hop-top team is happy to announce Kit's PHP SDK 0.5.0-alpha.3. This release includes maintenance release with bug fixes.


### Bug Fixes

* **php:** omit query, fragment, userinfo from offline refusal ([668bc0a](https://github.com/hop-top/poly-kit/commit/668bc0a33cca5ec46eb15bf98bafd0245c28ddb8))

Full diff: [kit-php/v0.5.0-alpha.2...kit-php/v0.5.0-alpha.3](https://github.com/hop-top/poly-kit/compare/kit-php/v0.5.0-alpha.2...kit-php/v0.5.0-alpha.3)

## [0.5.0-alpha.2](https://github.com/hop-top/poly-kit/compare/kit-php/v0.5.0-alpha.1...kit-php/v0.5.0-alpha.2) (2026-09-05)

The hop-top team is happy to announce Kit's PHP SDK 0.5.0-alpha.2. This release includes new features and bug fixes.


### Features

* **php:** EXIT_GENERIC and CliError::generic for the exit-1 class
* **php:** port serve supervisor and service selector
* **php:** port the serve supervisor and service selector
* **php:** serve --enable/--disable and timeout flags
* **sdk:** EXIT_GENERIC and generic error constructor in all SDKs


### Bug Fixes

* **parity:** record and implement serve --enable/--disable and timeout flags

Full diff: [kit-php/v0.5.0-alpha.1...kit-php/v0.5.0-alpha.2](https://github.com/hop-top/poly-kit/compare/kit-php/v0.5.0-alpha.1...kit-php/v0.5.0-alpha.2)

## [0.5.0-alpha.1](https://github.com/hop-top/poly-kit/compare/kit-php/v0.5.0-alpha.0...kit-php/v0.5.0-alpha.1) (2026-09-04)

The hop-top team is happy to announce Kit's PHP SDK 0.5.0-alpha.1. This release includes new features and bug fixes.


### ⚠ BREAKING CHANGES

* **ai/llm:** `Request.Temperature` type changes from `float64` to `*float64`. Callers setting a literal must pass a pointer; zero-value construction (unset) keeps behaving as before via nil.
* **php:** `HttpsSink` no longer follows redirects; a 3xx from the ingestor now drops the batch instead of trailing the `Location` header. `ApiClient` refuses redirects to plain http and preserves method/body across 301/302.
* **output:** callers passing a ColumnSpec list whose order differs from payload key order see columns reorder; payload keys absent from the schema stop being emitted.
* **output:** ColumnSpec with header != key now throws InvalidArgumentException at construction.

### Features

* merge offline-transport
* merge offline-transport
* **output:** add php csv + text formatters
* **php:** enforce `--offline` beneath Guzzle and PSR-18
* **php:** host the MCP surface on PSR-15 and gate confirmations via MRTR
* **php:** serve the dual-spec MCP surface
* **sdk/php:** add structured error envelope with transience class


### Bug Fixes

* **ai/llm:** send explicit zero temperature on the wire
* **build:** realign php composer.lock, guard drift in CI
* **deps:** clear 16 php advisories via in-range lock update
* **output:** enforce header == key on php ColumnSpec
* **output:** preserve CR and LF verbatim in php csv fields
* **output:** thread ColumnSpec to php formatters, honor its order
* **php:** correct types flagged by static analysis
* **php:** stop guzzle redirects leaking request bodies
* **telemetry:** report unsupported KIT_TELEMETRY_SINK values

Full diff: [kit-php/v0.5.0-alpha.0...kit-php/v0.5.0-alpha.1](https://github.com/hop-top/poly-kit/compare/kit-php/v0.5.0-alpha.0...kit-php/v0.5.0-alpha.1)

## [0.5.0-alpha.0](https://github.com/hop-top/poly-kit/compare/kit-php/v0.4.0-alpha.2...kit-php/v0.5.0-alpha.0) (2026-06-07)

The hop-top team is happy to announce Kit's PHP SDK 0.5.0-alpha.0. This release includes miscellaneous improvements.


### Refactored

* migrate uri+hdl to cite across Go/TS/Py/Rs/PHP

Full diff: [kit-php/v0.4.0-alpha.2...kit-php/v0.5.0-alpha.0](https://github.com/hop-top/poly-kit/compare/kit-php/v0.4.0-alpha.2...kit-php/v0.5.0-alpha.0)

## [0.4.0-alpha.2](https://github.com/hop-top/poly-kit/compare/kit-php/v0.4.0-alpha.1...kit-php/v0.4.0-alpha.2) (2026-05-23)

The hop-top team is happy to announce Kit's PHP SDK 0.4.0-alpha.2. This release includes new features and bug fixes.


### Features

* **contracts:** typeid-v1 cross-language parity fixtures
* **init:** add php & rs templates
* initial public release
* **php:** kit-sdk/Id — typeid primitive
* **telemetry:** consenting telemetry stack across kit-go + 4 SDKs


### Bug Fixes

* **sdk/php:** rename SemVer pre-release identifier experimental.1 -&gt; alpha.1 (T-0183)

Full diff: [kit-php/v0.4.0-alpha.1...kit-php/v0.4.0-alpha.2](https://github.com/hop-top/poly-kit/compare/kit-php/v0.4.0-alpha.1...kit-php/v0.4.0-alpha.2)

## [Unreleased]

### Changed

- **Output column ordering is now driven by the `ColumnSpec` list.** Previously
  the schema passed to `Dispatcher::dispatch()` / `KitCommand::render()` /
  `KitOutput::columns()` was consumed only to validate `--cols` and then
  dropped; every formatter fell back to payload key order. It now supplies the
  default column order, the header labels, and the column *selection*.
  **User-visible:** callers that already pass a `ColumnSpec` list whose order
  differs from their payload key order will see columns reorder, and payload
  keys absent from the schema will stop being emitted. Precedence is `--cols`
  (user order always wins, it reorders as well as selects), else `ColumnSpec`
  order, else payload key order. Applies to the `table`, `json`, and `yaml`
  built-ins alike, so `json`/`yaml` serialized key order follows the same rule.
  `Formatter::render()` is unchanged — the Dispatcher collapses `--cols` and
  the `ColumnSpec` list into one ordered list and passes it through the
  existing `$cols` parameter, so **third-party formatters keep working and
  pick up correct ordering with no code change**. This collapse is sound only
  because `header === key`; a split would have forced the `ColumnSpec` objects
  themselves through to every formatter.
- **`--template` honors the schema too.** The minimal renderer gained a `{*}`
  placeholder that expands to every resolved column's value, tab-separated, in
  schema order — the counterpart of the ordered `cols` variable the Python
  SDK's Jinja path exposes. Plain `{key}` substitution is unchanged.
- **Zero rows emits nothing** from the `table` formatter — not even a bare
  header row. Emptiness is decided by row count, never by column count. This
  fixes a live bug: an empty payload previously emitted a stray blank line,
  and `--cols name,count` on an empty payload printed a bare `name  count`
  header row. A `ColumnSpec` list would have triggered the same lone header
  line once it became a header source.
- **`ColumnSpec` now requires `header === key`**, enforced in the constructor,
  which throws `InvalidArgumentException` on a mismatch. Validation and row
  lookup are one operation on one name. Go cannot express a header/key split
  through its `table:""` struct tags, so no SDK may. `priority` is still
  accepted and stored but remains ignored outside Go.

### Known limitations

- `csv` and `text` formatters are not implemented in this SDK. Only `table`,
  `json` and `yaml` are portable across all five kit runtimes, so callers
  cannot assume `--format csv` exists.
- `{*}` is a PHP-only spelling for ordered columns on the template path. Go
  exposes `.Cols` and Python and TS expose `cols` — iterable column *names* —
  whereas `{*}` yields pre-joined row *values*. The shared spelling for the
  minimal-renderer tier is undecided.

### Fixed

- **CSV fields containing CR or LF are now preserved verbatim.** With `crlf`
  set, the encoder previously DROPPED a lone carriage return and rewrote an
  embedded LF to CRLF inside the quoted field — both silent, both
  irrecoverable, and the CR drop applied on the `quote-all` path too. A field
  holding CR and/or LF is quoted and its bytes pass through untouched in both
  line-ending modes and both quoting paths; `crlf` now changes the record
  terminator and nothing else. RFC 4180 lists `CR` and `LF` as separate
  alternatives inside the `escaped` production, so a bare CR between quotes
  is legal, and W3C CSV on the Web states that line endings within escaped
  cells are not normalised.
  **User-visible:** csv output for values containing `\r` changes under the
  `crlf` option, and such values now survive a `str_getcsv` round-trip.
- **Leading-whitespace quoting matches the documented rule.** The check was
  `str_starts_with($field, ' ')`, which left a leading TAB, vertical tab or
  NBSP unquoted; it is now a unicode whitespace test on the first character,
  as the class docblock claimed. A field equal to `\.` is also quoted, since
  that sequence alone on a line terminates a PostgreSQL `COPY` stream.

### Added

- `HopTop\Kit\Output\Formatter\Projection` — shared column-resolution and
  row-projection helpers used by both the Dispatcher and the built-in
  formatters, so no two of them can drift apart.
  `Projection::resolveEffectiveCols()` is the single home of the precedence
  rule.
- Telemetry module under `HopTop\Kit\Telemetry`:
  - `Mode` enum, env-precedence resolver, `install_id` sharing, consent reader.
  - `JsonlSink` (default; FPM-safe via `register_shutdown_function`).
  - `HttpsSink` (opt-in; Guzzle-backed; FPM block-on-flush caveat documented).
  - `NullSink` (selected by `KIT_TELEMETRY_SINK=none`).
  - Best-effort `Redactor` (email, IPv4/IPv6, `$HOME`, token prefixes) with
    custom-callback escape hatch.
  - `Telemetry` facade now wires consent gating, mode-aware envelope shaping,
    redaction, and sink selection via `KIT_TELEMETRY_SINK`.
- PHP SDK is publish-only (no bus consumer).

## [0.4.0-alpha.1](https://github.com/hop-top/poly-kit/compare/kit-php/v0.4.0-experimental.1...kit-php/v0.4.0-alpha.1) (2026-05-11)

The hop-top team is renaming Kit's PHP SDK pre-release identifier from `experimental.N` to `alpha.N`.

Composer's version parser rejects `experimental` as a pre-release identifier — its recognized stability list is `dev | alpha | beta | RC | stable` — so any downstream PHP consumer requiring `hop-top/kit:0.4.0-experimental.1` failed `composer install` with `Invalid version string`. Renaming to `alpha.1` unblocks `composer install` (T-0183).

Other Kit SDKs (kit-rs, kit-ts, kit-py) keep `experimental.N` — Cargo, npm, and PyPI accept it under strict SemVer 2.0.

### Bug Fixes

* rename SemVer pre-release identifier `experimental.1` -> `alpha.1` so Composer can parse the version constraint (T-0183)

## [0.4.0-experimental.1](https://github.com/hop-top/poly-kit/compare/kit-php/v0.4.0-experimental.0...kit-php/v0.4.0-experimental.1) (2026-05-17)

The hop-top team is happy to announce Kit's PHP SDK 0.4.0-experimental.1. This release includes new features.


### Features

* initial public release

Full diff: [kit-php/v0.4.0-experimental.0...kit-php/v0.4.0-experimental.1](https://github.com/hop-top/poly-kit/compare/kit-php/v0.4.0-experimental.0...kit-php/v0.4.0-experimental.1)

## [0.2.0-experimental.0](https://github.com/hop-top/poly-kit/compare/sdk/php/v0.1.0-experimental.0...sdk/php/v0.2.0-experimental.0) (2026-05-16)

The hop-top team is happy to announce kit 0.2.0-experimental.0. This release includes new features.


### Features

* initial public release

Full diff: [sdk/php/v0.1.0-experimental.0...sdk/php/v0.2.0-experimental.0](https://github.com/hop-top/poly-kit/compare/sdk/php/v0.1.0-experimental.0...sdk/php/v0.2.0-experimental.0)
