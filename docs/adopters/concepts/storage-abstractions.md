# How kit storage is layered

Concept page. Explains the five storage layers kit provides, how
they compose, and which one fits which access pattern.

## Who this is for

Authors choosing where to persist data inside a kit-based tool.

> **Looking for a decision table you can act on?** Use
> [Choose the right abstraction](#choose-the-right-abstraction)
> below. A standalone decision page (`docs/choose-storage-abstraction.md`)
> is tracked as a follow-up.

## Layers at a glance

| Layer | Interface                          | Use when                          |
|-------|-------------------------------------|-----------------------------------|
| 1     | `kv.Store`                          | Raw bytes by key                  |
| 2     | `blob.Store`                        | Files / large objects / backups   |
| 3     | `sqldb.Open()`                      | Direct SQL against local DB       |
| 4     | `secret.Store` / `MutableStore`     | Credentials, tokens, API keys     |
| 5     | `domain.Repository[T]`              | Typed CRUD on domain objects      |

## Layer detail

### 1. `kv.Store` — key-value

Interface: `Put` / `Get` / `Delete` / `List` / `Close`.

- Values are `[]byte`; caller serialises.
- Optional `TTLStore` extension for expiration; optional atomic
  extensions `TTLInserter`, `CompareAndSwapper` and `Incrementer` (see
  [Atomic updates](#atomic-updates)).
- Backend selection via factory; importing a driver registers its name,
  so a binary only links the backends it opens.

```go
import (
    "hop.top/kit/go/storage/kv"
    _ "hop.top/kit/go/storage/kv/sqlite"
)

store, err := kv.Open(kv.Config{
    Backend: "sqlite",     // sqlite | badger | etcd | tidb
    Path:    "cache.db",   // sqlite file / badger directory
})
```

Config carries only the fields a given backend reads: `Path` for
sqlite and badger, `BusyTimeout` for sqlite, `Endpoints` plus `Prefix` for etcd (and `Username`,
`Password`, `TLS` when the cluster has auth on), `DSN` plus `Table` for
tidb. Opening a backend whose driver was not imported reports the
package to import.

`BusyTimeout` (milliseconds; zero keeps the 5000 ms default) bounds how
long each sqlite call waits on another process's lock, for a consumer
that shares one file between processes and gives each call a deadline.
Opening still waits at least 5000 ms, so many processes can open one new
file at once. Every other backend ignores it, as each ignores the fields
it does not read. Python's `kv.Config(busy_timeout=...)` is the same
option, in the same unit.

Credentials never go in an etcd endpoint: the etcd client ignores URL
userinfo, so the driver rejects it and names the fields to use. Fetch
the password from a `secret.Store` (below) into `Config.Password`;
printing a Config redacts it.

Use when: caching, session state, config persistence, sync queue.

#### Keys bind as TEXT

The SQLite driver declares `key TEXT PRIMARY KEY`, and every implementation
must bind keys as TEXT rather than BLOB. This is a correctness requirement,
not a style preference.

SQLite treats TEXT and BLOB as distinct storage classes and compares
storage class before value, so a key written as a BLOB never equals the
same bytes written as TEXT. Nothing raises an error when this goes wrong.
Instead, reads become silent misses, `INSERT OR REPLACE` writes a shadow
row beside the one it should have replaced, and prefix scans return
disjoint sets.

Two consequences are easy to miss:

- **The column declaration is not what carries the contract; the bind type
  is.** The table is created with `CREATE TABLE IF NOT EXISTS`, so whichever
  process opens the file first wins and any other implementation's
  declaration is inert. Declaring `TEXT` proves nothing about what a peer
  actually binds.
- **Keys are arbitrary byte sequences.** Go models them as `string`, which
  admits bytes that are not valid UTF-8. A port whose string type cannot
  hold those bytes must take a byte slice and bind it as TEXT without UTF-8
  validation rather than reaching for BLOB.

TEXT also gives the ordering callers rely on: the default `BINARY`
collation is `memcmp` over stored bytes, which matches Go string
comparison, so ordered scans agree across languages even for non-UTF-8
keys. Note that `List` itself issues no `ORDER BY`; its result is a set.

A test suite that round-trips within a single language cannot catch a
binding mismatch, because both sides agree with themselves. The gate that
crosses the boundary is driven from the shared corpus in
[`contracts/kv-v1/keys.json`](../../../contracts/kv-v1/keys.json):
`go/storage/kv/sqlite/crosslang_test.go` writes the corpus and has the Rust
and Python implementations read it back, has each of them write it for Go
and for the other to read, and checks every pair both ways. It needs all
three toolchains, so it runs in the parity job (`make test-parity-kv`, which sets
`KV_CROSSLANG=1`) rather than in `go test ./...`. The remaining cases in
that file, including the one pinning the key column's storage class,
always run.

#### Atomic updates

A value that several processes update, such as a counter or a budget,
cannot be kept with `Get` then `Put`: two writers read the same value
and one write is lost. Three optional interfaces make the update one
atomic step. Each embeds `TTLStore`; assert the one you need and treat
its absence as "this backend cannot do it", never fall back to
`Get`/`Put`.

| Interface | Operation | memory | sqlite | badger | etcd | tidb | Python sqlite | Rust sqlite |
|-----------|-----------|--------|--------|--------|------|------|---------------|-------------|
| `TTLInserter` | `PutIfAbsentWithTTL`: claim a key | yes | yes | yes | no | no | yes | yes |
| `CompareAndSwapper` | `CompareAndSwap`: replace only the value you read | yes | yes | no | no | no | yes | no |
| `Incrementer` | `Increment`: add to an int64, optionally under a ceiling | yes | yes | no | no | no | yes | no |

The first five columns are the Go backends. The Python SDK's
`SqliteStore` implements the three protocols of the same names
(`put_if_absent_with_ttl`, `compare_and_swap`, `increment`) on the same
file, so Go and Python processes can share one counter.

```go
inc, ok := store.(kv.Incrementer)
if !ok {
    return errors.New("budget store needs an atomic increment")
}
spent, applied, err := inc.Increment(ctx, "budget:"+team, cost, limit, 0)
// applied false: the debit would pass limit; spent is the current total.
```

What the operations promise, on every backend that implements them:

- An expired entry counts as absent.
- To `CompareAndSwap` and `Increment` a ttl of zero or less means no
  expiry; `PutIfAbsentWithTTL`, like `PutWithTTL`, stores such an entry
  already expired. Any positive ttl expires, however short (1 ns expires
  at once). The Python SDK rounds a positive ttl under a nanosecond up
  to one and refuses an infinite or NaN ttl with `KvError`.
- `CompareAndSwap` compares value bytes. Pass what `Get` returned,
  `(value, ok)`: `ok` false expects the key absent. A refusal changes
  nothing; the new value takes the ttl passed with it.
- `Increment` keeps the integer as canonical ASCII decimal (`"42"`,
  `"-7"`) in an ordinary value, so `Get` reads it and `kv.DecodeInt`
  parses it. A missing key counts as 0; deltas may be negative. A
  positive delta that would pass the ceiling is refused, changes
  nothing and returns the current value. Overflow (`kv.ErrOverflow`)
  and a value that is not an integer (`kv.ErrNotInteger`) are errors
  and change nothing. The ttl applies when the increment creates the
  entry; a live counter keeps its expiry, which makes a fixed window.
- Callers choose the unit: an int64 of cents or micro-units, never a
  float.

`memory` is atomic within one process only, and its eviction may drop
a counter when the store is full. `sqlite` is atomic across every
process sharing the file under WAL: `CompareAndSwap` is one statement,
`Increment` one `BEGIN IMMEDIATE` transaction. The shared fixture is
[`contracts/kv-v1/atomic.json`](../../../contracts/kv-v1/atomic.json).

### 2. `blob.Store` — object/blob

Interface: `Put` / `Get` / `Delete` / `List` / `Exists`.

- Streaming via `io.Reader` / `io.ReadCloser`; no full-buffer
  requirement.
- Adapters: `blob/local` (filesystem), `blob/s3` (AWS S3).
- Serves as destination for automated backups via the backup
  scheduler.
- `blob/local` writes atomically: contents are staged in a temp file and
  renamed into place, so a concurrent `Get` never sees a partial blob and
  a failed write leaves the previous value intact.

Use when: file storage, backups, large payloads, media.

### 3. `sqldb` — shared SQLite connection

`sqldb.Open()` — shared connection management (not an interface).

- Opens with standard pragmas (WAL, busy_timeout, foreign_keys).
- Retries BUSY/LOCKED (by SQLite result code) during open, so concurrent
  first opens survive the WAL switch race. That setup waits at least
  5000 ms however short `BusyTimeout` is; every connection the pool then
  hands out uses `BusyTimeout`. Python's `sqldb.open` does the same.
- Migration helper included; `Migrate` waits like the open, at least
  5000 ms, then puts the connection back on `BusyTimeout`.
- Used by `domain/sqlite`, `store` (kit serve), `core/upgrade`,
  `runtime/bus/sqlite`.

Use when: any package needs raw SQL against the local database.

### 4. `secret.Store` — secrets

Read-only interface: `Get` / `List` / `Exists`. Extended
`MutableStore` adds `Set` / `Delete`.

- Values are `*Secret` with `Key`, `Value []byte`, `Metadata`.
- Optional `Keeper` interface for encryption at rest.
- Backend selection via factory.

```go
store, err := secret.Open(secret.Config{
    Backend: "env",      // env | file | keyring | openbao
    Prefix:  "MYAPP_",   //   | infisical | memory
})
```

Use when: credentials, API keys, tokens, any sensitive value.
See [Secret Management Guide](../guides/secret-management-guide.md).

### 5. `domain.Repository[T]` — typed entities

Generic CRUD: `Create` / `Get` / `List` / `Update` / `Delete`.

- Typed entity operations with validation/auditing.
- Backed by `sqldb` under the hood (via `domain/sqlite`).

Use when: CRUD on domain objects with schema enforcement.

## How they compose

```
App code
  │ uses
domain.Repository[T]  ◄─ typed CRUD (highest level)
  │ backed by
sqldb.Open()          ◄─ shared SQLite connection

kv.Open(Config)       ◄─ raw key-value (mid level)
  │ dispatches to
kv/sqlite, kv/badger, kv/etcd, kv/tidb

blob.Store            ◄─ object storage (files/backups)
  │ adapters
blob/local, blob/s3

secret.Open(Config)   ◄─ credentials / sensitive values
  │ dispatches to
secret/env, secret/file, secret/keyring,
secret/openbao, secret/infisical, secret/memory

store.DocumentStore   ◄─ kit serve's generic JSON store
  │ backed by
sqldb.Open()
```

## Choose the right abstraction

| Need                          | Use                    |
|-------------------------------|------------------------|
| Typed CRUD with validation    | `domain.Repository[T]` |
| Raw bytes by key              | `kv.Open(Config)`      |
| Files / large objects         | `blob.Store`           |
| Automated backups             | `blob.Store` as dest   |
| Credentials / API keys        | `secret.Open(Config)`  |
| Generic JSON documents        | `store.DocumentStore`  |
| Raw SQL (local)               | `sqldb.Open()` direct  |

## Network policy in the kv backends

`kv.OpenContext` consults the offline marker before a network driver
dials; `kv.Open` keeps its signature and supplies a background context,
so it connects without consulting the policy. Prefer `OpenContext`
wherever a context is at hand.

A third-party driver registered through the older `kv.Opener` still
works, because `OpenContext` falls back to it, but it connects
unpoliced. Register through `kv.RegisterBackendContext` to be covered;
all four shipped drivers do.

The two network drivers reach the policy by different seams:

- `tidb` routes the MySQL driver's `Config.DialFunc` through
  `netpolicy.GuardDial`.
- `etcd` cannot use that seam, because gRPC dials on its own background
  context so the marker never arrives, and `clientv3.New` returns before
  connecting at all. Its endpoints are checked with `netpolicy.CheckDial`
  at open time.

Registration is by import rather than by build tag, so a binary carries
only the dependencies of the backends it opens.

## Reference: package list

| Package           | Type   | Backend                          |
|-------------------|--------|----------------------------------|
| `blob/local`      | blob   | Local filesystem                 |
| `blob/s3`         | blob   | AWS S3                           |
| `kv/badger`       | kv     | Embedded Badger (high-throughput)|
| `kv/etcd`         | kv     | Distributed etcd cluster         |
| `kv/sqlite`       | kv     | Embedded SQLite (default)        |
| `kv/tidb`         | kv     | TiDB / MySQL-compatible          |
| `secret/env`      | secret | Environment variables            |
| `secret/file`     | secret | Encrypted files on disk          |
| `secret/infisical`| secret | Infisical cloud/self-hosted      |
| `secret/keyring`  | secret | OS keychain                      |
| `secret/memory`   | secret | In-memory (testing)              |
| `secret/openbao`  | secret | OpenBao / Vault                  |

## Related pages

- [`secret-management-guide.md`](../guides/secret-management-guide.md) — secret backend recipes
- [`architecture.md`](../../contributors/architecture/architecture.md) — full package map
- `docs/choose-storage-abstraction.md` *(planned decision page)*
