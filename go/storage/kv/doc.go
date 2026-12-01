// Package kv defines a minimal key-value storage abstraction.
//
// # Selecting a backend
//
// Open resolves Config.Backend against a registry that drivers populate from
// their own init functions. Importing a driver is what makes its name valid:
//
//	import (
//		"hop.top/kit/go/storage/kv"
//		_ "hop.top/kit/go/storage/kv/sqlite"
//	)
//
//	store, err := kv.Open(kv.Config{Backend: "sqlite", Path: "cache.db"})
//
// kit ships five drivers, each registering the matching backend name:
//
//	kv/memory    "memory"    in-process, bounded, also a TTLStore
//	kv/sqlite    "sqlite"    file-backed, also a TTLStore
//	kv/badger    "badger"    directory-backed, also a TTLStore
//	kv/etcd      "etcd"      distributed etcd cluster
//	kv/tidb      "tidb"      TiDB or any MySQL-compatible server
//
// # Atomic updates
//
// A value several processes update cannot be kept with Get then Put: two
// writers read the same value and one write is lost. Three optional
// interfaces make the update one atomic step; assert the one you need
// and treat its absence as a backend that cannot do it:
//
//	TTLInserter        PutIfAbsentWithTTL   memory, sqlite, badger
//	CompareAndSwapper  CompareAndSwap       memory, sqlite
//	Incrementer        Increment            memory, sqlite
//
// An expired entry counts as absent for all three. CompareAndSwap
// compares value bytes; Increment keeps a canonical ASCII decimal int64
// (EncodeInt, DecodeInt) in an ordinary value and refuses a positive
// delta that would pass its ceiling. memory is atomic within its
// process; sqlite across every process sharing the file. The shared
// fixture is contracts/kv-v1/atomic.json.
//
// # Network policy
//
// OpenContext honors the network policy carried by its context, including
// on the initial connect: an --offline run refuses a remote tidb or etcd
// while loopback, unix sockets and the local file backends stay reachable.
//
// Drivers opt in by registering with RegisterBackendContext rather than
// RegisterBackend, and all five shipped drivers do. Open keeps its
// signature and simply supplies a background context, so it connects
// without consulting the policy; prefer OpenContext wherever a context is
// at hand. A third-party driver registered the old way still works —
// OpenContext falls back to its Opener — but connects unpoliced, which is
// the cost of leaving Opener intact.
//
// The two network drivers reach the policy by different seams, because
// their libraries differ. tidb routes Config.DialFunc through
// netpolicy.GuardDial, which the MySQL driver invokes with the context of
// the query that triggered the dial. etcd cannot use that seam: gRPC dials
// on its own background context, so the marker never arrives, and
// clientv3.New returns before connecting at all. Its endpoints are instead
// checked with netpolicy.CheckDial at open time, before the client exists.
//
// Registration is by import rather than by build tag so that a binary only
// carries the dependencies of the backends it actually opens. That matters
// most for etcd, which brings in gRPC, protobuf and zap; a program that only
// opens a SQLite file never links them. Open names the package to import
// when it is handed a known backend whose driver is absent, so the omission
// is self-correcting rather than silent.
package kv
