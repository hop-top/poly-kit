# sqlite

## What it answers

The default `kv` driver: one SQLite file, table `kv(key TEXT PRIMARY KEY, value BLOB, expires_at INTEGER)`,
opened through `go/storage/sqldb`. Wrong package for write-heavy Go-only state (`kv/badger`) or shared hosts (`kv/etcd`, `kv/tidb`).

## Use it when

- `kv.Config{Backend: "sqlite", Path: "cache.db"}` after a blank import of this package; `Path` is required. `BusyTimeout` (or `WithBusyTimeout` on `New`) bounds each call's wait on another process's lock in milliseconds (zero: 5000); opening still waits at least 5000 ms, so many processes can open one new file at once
- `PutWithTTL`: `*Store` is a `kv.TTLStore`; expired rows are swept lazily on writes. The only cross-language `kv` backend.
- counters or values several processes update: `*Store` is a `kv.CompareAndSwapper` (one `UPDATE`/upsert statement) and `kv.Incrementer` (one `BEGIN IMMEDIATE` transaction), atomic across processes sharing the file under WAL
- many goroutines writing through one `*Store`: they take turns inside the process (in arrival order, honoring ctx) instead of polling SQLite's busy handler, so none waits out the busy timeout behind its neighbours; the timeout governs waits on other processes only

## Quick start

```go
dir, _ := os.MkdirTemp("", "kv-sqlite")
defer os.RemoveAll(dir)

store, err := sqlite.New(filepath.Join(dir, "cache.db"))
if err != nil {
	panic(err)
}
defer store.Close()

ctx := context.Background()
_ = store.PutWithTTL(ctx, "session", []byte("abc"), time.Hour)
keys, _ := store.List(ctx, "sess")
fmt.Println(keys)
// Output: [session]
```

## Contract

- Registered as `"sqlite"` via `kv.RegisterBackendContext`. No dial, so an offline context never refuses it. Tests: embedded, `go test ./go/storage/kv/sqlite/`.
- Values, counters included, bind as BLOB; a counter is ASCII decimal (`"42"`), so `Get` and other ports read it. `atomic_test.go` races helper processes on one file. Corpus: [`contracts/kv-v1/atomic.json`](../../../../contracts/kv-v1/atomic.json).
- Keys bind as TEXT, never BLOB. Corpus: [`contracts/kv-v1/keys.json`](../../../../contracts/kv-v1/keys.json); `crosslang_test.go` exchanges it with Rust under `KV_CROSSLANG=1` (`make test-parity-kv`, needs `cargo`). The storage-class case always runs.
- `crosslang_test.go` also exchanges the corpus with Python (`sdk/py/tests/test_kv_crosslang.py`) under the same gate, which then needs `uv` too, and takes turns with Python on one counter file: each side increments and compare-and-swaps the other's counters.

## Neighbours

- `hop.top/kit/go/storage/sqldb`: the connection this driver opens. `hop.top/kit/go/storage/kv`: the interface and `Open`; see [Keys bind as TEXT](../../../../docs/adopters/concepts/storage-abstractions.md#keys-bind-as-text).
