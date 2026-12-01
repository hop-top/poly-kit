# kv-v1

## What it answers

How a key/value pair written by one SDK's `kv` SQLite backend must bind so that any other SDK reads it back byte-for-byte from the same file, and how the atomic operations (put-if-absent, compare-and-swap, bounded increment) behave on every backend that offers them. Wrong place for httpcache envelopes (`../httpcache-v1/`) or key derivation (`../identity-v1/`).

## Use it when

- you add or change a `kv` SQLite backend in any SDK: run the corpus in both directions
- you touch key binding, ordering or prefix scans: add a case here first, then make every port pass it
- you implement `TTLInserter`, `CompareAndSwapper` or `Incrementer` on a backend or port: replay `ttl.json` or `atomic.json`

## Quick start

```sh
make test-parity-kv
```

Runs `TestCrossLang*` in `go/storage/kv/sqlite` with `KV_CROSSLANG=1`; the Go test drives the Rust half (`sdk/rs/tests/kv_crosslang.rs`, feature `kv`) as a `cargo test` subprocess and the Python half (`sdk/py/tests/test_kv_crosslang.py`) as a `uv run pytest` subprocess, so Go, Rust and Python toolchains are required. Each pair runs both ways: Go and Rust, Go and Python, Rust and Python. Go and Python, the two ports with the atomic operations, also take turns on one counter file: each increments a counter the other wrote and compare-and-swaps one with the other's bytes as the expectation.

## Contract

`keys.json` pins:

- `cases`: 16 key/value pairs in hex that every port writes and every other port reads back with the exact value bytes
- `list_order`: the expected `ORDER BY key` sequence for the corpus
- `prefix_scans`: 6 prefix queries with the keys they must return

`ttl.json` pins put-if-absent-with-TTL (`TTLInserter` in Go and Python, `TtlInserter` in Rust) as ordered scenarios replayed against a fresh store: absent is stored, present is refused (value untouched), expired is stored, a live no-expiry entry is refused, keys are independent, an empty value is a live entry; and a ttl of zero or less, the most negative Go duration included, makes `PutWithTTL` and `PutIfAbsentWithTTL` store the entry already expired. Go memory, sqlite and badger, the Rust `SqliteStore` and the Python `SqliteStore` all replay it (`go test ./go/storage/kv/...`, `cargo test --features kv --test kv_ttl_corpus`, `pytest tests/test_kv_crosslang.py` in `sdk/py`); no cross-process step, since the claim is an in-store operation. Expiry uses real time (1 ms TTL, 50 ms sleep) because badger expires at second granularity and no backend takes a clock.

`atomic.json` pins compare-and-swap (`CompareAndSwapper` in Go and Python) and bounded int64 increment (`Incrementer`) as ordered scenarios in the same form: absent and value expectations, expired = absent, refusals change nothing, the swapped value's ttl, key independence; increment from missing or expired = 0, negative deltas, the ceiling (positive deltas only; a refusal reports the current value and creates nothing), overflow and non-integer errors that change nothing, a ttl that applies only on creation, increment and compare-and-swap reading each other's bytes, and the ttl boundaries (zero or less, the most negative included, is no expiry; the smallest positive ttl, `ttl_ns` 1, expires; the largest whole-millisecond Go duration stores a live entry). Go memory and sqlite and the Python `SqliteStore` replay it (`internal/atomiccorpus`, `pytest tests/test_kv_crosslang.py` in `sdk/py`); `go/storage/kv/sqlite/atomic_test.go` and `sdk/py/tests/test_kv_atomic.py` add the cross-process races (N processes × M increments land exactly N×M; a bounded race accepts exactly the ceiling; one compare-and-swap winner).

Decisions, binding on every port:

- **Expectation is value bytes, not a version.** Every backend can compare bytes atomically: SQLite and SQL servers in a conditional `UPDATE ... WHERE value = ?`, etcd in a transaction comparing `Value`, badger by reading in the transaction it commits (a conflict aborts it), Redis in a short script. A version needs a column or field beyond the value that every writer must bump; a port that has not adopted this fixture would write rows without bumping it and break the swap, and the SQLite table would change shape. Rejected for that. Cost: equal bytes compare equal (ABA); a caller that cares puts a counter in the value.
- **Integers are canonical ASCII decimal in the value** (`-?(0|[1-9][0-9]*)`, int64 range, no `+`, spaces or `-0`). SQLite and MySQL can `CAST` it and add in one statement, Redis `INCRBY` uses exactly this form, etcd and badger values are bytes anyway, and `Get` stays readable by every port. Fixed-width binary (big-endian int64) was rejected: no SQL dialect adds to a blob in one statement and Redis cannot increment it. In SQLite the counter is stored as a BLOB like any value, never TEXT: a TEXT counter never equals a BLOB-bound expectation.
- **Same contract version.** Both operations are optional capabilities beside `TTLInserter`; no existing fixture, column or behaviour changes and a port that ignores them still reads and writes the same file. Additive, like `ttl.json`, so it stays in `kv-v1`.
- **A positive ttl always expires.** Go's ttl is a `time.Duration`, so its shortest positive ttl is 1 ns, and it expires at once under the store's millisecond resolution; zero or less means no expiry to compare-and-swap and increment. A port whose ttl type is finer (Python seconds as a float) rounds a positive ttl under a nanosecond up to one, never down to the zero that would mean no expiry, and refuses a ttl no duration holds (infinite or NaN) with its kv error before writing anything; refusing was chosen over reading infinity as no expiry, which zero already says. No fixture value carries a sub-nanosecond or non-finite ttl to Go, so those cases live in the port's own tests (`sdk/py/tests/test_kv.py`).
- **A ttl of zero or less: already expired to the puts, no expiry to the atomic updates.** `PutWithTTL` and `PutIfAbsentWithTTL` store the entry already expired (a read misses, the next claim wins); `CompareAndSwap` and `Increment` read the same ttl as no expiry. The puts have `Put` for an entry without expiry, so a ttl there is a lifetime, and one of zero or less is over before it starts; compare-and-swap and increment have no form without a ttl, so zero is how a caller asks for none. The most negative ttl is included: a backend whose expiry is unsigned (badger keeps Unix seconds) must not let it wrap into the future. Rust's ttl is a `Duration`, which cannot be negative, so its replayer skips the negative scenario and replays the zero one.
- **SQLite form.** `CompareAndSwap` is one statement. `Increment` is one `BEGIN IMMEDIATE` transaction: one statement can apply the sum but cannot say why it did not (refusal, non-integer, overflow) nor return the value a refusal leaves.

The `kv.key` column is TEXT in every implementation. SQLite compares storage class before value, so a BLOB-bound key silently misses a TEXT-bound one; a suite that round-trips within one language cannot catch this, which is why each SDK writes and another reads.

The fixtures are edited by hand (int64 fields in `atomic.json` are decimal strings so JSON parsers keep them exact). `make lint-config` checks it parses; `make test-parity-kv` checks every port still agrees.

## Neighbours

- `go/storage/kv/sqlite/crosslang_test.go`: Go loader and the cross-process driver
- `sdk/rs/tests/kv_crosslang.rs`: Rust loader
- `sdk/py/tests/test_kv_crosslang.py`: Python loader, `ttl.json` and `atomic.json` replayer
- `go/storage/kv/internal/ttlcorpus`, `sdk/rs/tests/kv_ttl_corpus.rs`: `ttl.json` replayers
- `go/storage/kv/internal/atomiccorpus`: Go `atomic.json` replayer
- `../httpcache-v1/`: on-store envelope layered on top of `kv`

## See also

- [`go/storage/kv/README.md`](../../go/storage/kv/README.md)
- [`sdk/rs/README.md`](../../sdk/rs/README.md)
- [Python SDK reference, Storage](../../docs/adopters/reference/py-sdk.md#storage)
