# kv-v1

## What it answers

How a key/value pair written by one SDK's `kv` SQLite backend must bind so that any other SDK reads it back byte-for-byte from the same file. Wrong place for httpcache envelopes (`../httpcache-v1/`) or key derivation (`../identity-v1/`).

## Use it when

- you add or change a `kv` SQLite backend in any SDK: run the corpus in both directions
- you touch key binding, ordering or prefix scans: add a case here first, then make every port pass it

## Quick start

```sh
make test-parity-kv
```

Runs `TestCrossLang*` in `go/storage/kv/sqlite` with `KV_CROSSLANG=1`; the Go test drives the Rust half (`sdk/rs/tests/kv_crosslang.rs`, feature `kv`) as a `cargo test` subprocess and the Python half (`sdk/py/tests/test_kv_crosslang.py`) as a `uv run pytest` subprocess, so Go, Rust and Python toolchains are required. Each pair runs both ways: Go and Rust, Go and Python, Rust and Python.

## Contract

`keys.json` pins:

- `cases`: 16 key/value pairs in hex that every port writes and every other port reads back with the exact value bytes
- `list_order`: the expected `ORDER BY key` sequence for the corpus
- `prefix_scans`: 6 prefix queries with the keys they must return

`ttl.json` pins put-if-absent-with-TTL (`TTLInserter` in Go and Python, `TtlInserter` in Rust) as ordered scenarios replayed against a fresh store: absent is stored, present is refused (value untouched), expired is stored, a live no-expiry entry is refused, keys are independent, an empty value is a live entry. Go memory, sqlite and badger, the Rust `SqliteStore` and the Python `SqliteStore` all replay it (`go test ./go/storage/kv/...`, `cargo test --features kv --test kv_ttl_corpus`, `pytest tests/test_kv_crosslang.py` in `sdk/py`); no cross-process step, since the claim is an in-store operation. Expiry uses real time (1 ms TTL, 50 ms sleep) because badger expires at second granularity and no backend takes a clock.

The `kv.key` column is TEXT in every implementation. SQLite compares storage class before value, so a BLOB-bound key silently misses a TEXT-bound one; a suite that round-trips within one language cannot catch this, which is why each SDK writes and another reads.

The fixtures are edited by hand. `make lint-config` checks it parses; `make test-parity-kv` checks every port still agrees.

## Neighbours

- `go/storage/kv/sqlite/crosslang_test.go`: Go loader and the cross-process driver
- `sdk/rs/tests/kv_crosslang.rs`: Rust loader
- `sdk/py/tests/test_kv_crosslang.py`: Python loader and `ttl.json` replayer
- `go/storage/kv/internal/ttlcorpus`, `sdk/rs/tests/kv_ttl_corpus.rs`: `ttl.json` replayers
- `../httpcache-v1/`: on-store envelope layered on top of `kv`

## See also

- [`go/storage/kv/README.md`](../../go/storage/kv/README.md)
- [`sdk/rs/README.md`](../../sdk/rs/README.md)
- [Python SDK reference, Storage](../../docs/adopters/reference/py-sdk.md#storage)
