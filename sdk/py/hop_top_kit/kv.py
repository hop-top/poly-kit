"""
hop_top_kit.kv — minimal key-value storage with a SQLite backend.

Port of the Go ``storage/kv`` package and its ``kv/sqlite`` driver.
:class:`Store` is the base contract, :class:`TTLStore` adds expiry,
:class:`TTLInserter` adds the atomic put-if-absent a dedupe store needs, and
:class:`SqliteStore` implements all three on :mod:`hop_top_kit.sqldb`.

The SQLite file is the one the Go and Rust ports write: table ``kv(key TEXT
PRIMARY KEY, value BLOB NOT NULL, expires_at INTEGER)``, expiry in Unix
milliseconds, so a file written by one port is read by any other
(``contracts/kv-v1``).

Keys are bytes, stored as TEXT
------------------------------
Go keys are ``string``, an arbitrary byte sequence (``"data\\xff"`` is a
valid key). A key here is ``bytes`` or ``str``; a ``str`` is encoded as
UTF-8 with ``surrogateescape``, so a key read back as ``str`` and written
again keeps its bytes, as with :func:`os.fsencode`. Either way the bytes
bind as SQLite TEXT, never BLOB: SQLite compares storage class before value,
so a BLOB-bound key would never match a TEXT-bound one written by another
port. :meth:`SqliteStore.list` answers in the type of its prefix, as
:func:`os.listdir` does: ``list("app/")`` gives ``str`` keys,
``list(b"app/")`` gives ``bytes``.

Not the same table as :mod:`hop_top_kit.sqlstore`
--------------------------------------------------
``sqlstore`` keeps JSON text in a table also named ``kv`` (``value TEXT``).
The two do not share a file: each checks the table's shape when it opens
and refuses the other's.

Example::

    from hop_top_kit import kv

    store = kv.open(kv.Config(backend="sqlite", path="cache.db"))
    store.put("app/a", b"1")
    store.put_with_ttl("tmp", b"x", 60)
    store.get("app/a")      # b"1"
    store.list("app/")      # ["app/a"]
    store.close()
"""

from __future__ import annotations

import builtins
import os
import sqlite3
import threading
import time
from collections.abc import Callable, Iterator
from contextlib import contextmanager, suppress
from dataclasses import dataclass
from datetime import timedelta
from typing import Protocol, overload, runtime_checkable

from hop_top_kit import sqldb

__all__ = [
    "Config",
    "Key",
    "KvError",
    "Opener",
    "SqliteStore",
    "Store",
    "TTLInserter",
    "TTLStore",
    "backends",
    "open",
    "register_backend",
]

Key = str | bytes
"""A key: ``bytes`` as stored, or ``str`` encoded UTF-8 with surrogateescape."""

TTL = timedelta | float
"""A time to live: a :class:`~datetime.timedelta`, or seconds."""

SWEEP_INTERVAL = 100
"""Expired rows are deleted once every this many successful writes, as in Go."""

_INT64_MAX = (1 << 63) - 1


class KvError(Exception):
    """Raised by the kv layer; a driver error is chained as the cause."""


@runtime_checkable
class Store(Protocol):
    """Minimal key-value storage contract."""

    def put(self, key: Key, value: bytes) -> None:
        """Store *value* under *key*, replacing any entry and its expiry."""
        ...

    def get(self, key: Key) -> bytes | None:
        """The value under *key*, or ``None`` when absent or expired."""
        ...

    def delete(self, key: Key) -> None:
        """Remove *key*; a missing key is not an error."""
        ...

    @overload
    def list(self, prefix: str = "") -> builtins.list[str]: ...
    @overload
    def list(self, prefix: bytes) -> builtins.list[bytes]: ...
    def list(self, prefix: Key = "") -> builtins.list[str] | builtins.list[bytes]:
        """Every live key starting with *prefix*, as a set (no order)."""
        ...

    def close(self) -> None:
        """Release the store."""
        ...


@runtime_checkable
class TTLStore(Store, Protocol):
    """A :class:`Store` with time-to-live support."""

    def put_with_ttl(self, key: Key, value: bytes, ttl: TTL) -> None:
        """Store *value* under *key*, expiring after *ttl*."""
        ...


@runtime_checkable
class TTLInserter(TTLStore, Protocol):
    """The atomic "claim a key": a get then a put lets two callers both see
    the key absent. Optional beside :class:`TTLStore`; a backend that cannot
    make the claim atomic does not implement it."""

    def put_if_absent_with_ttl(self, key: Key, value: bytes, ttl: TTL) -> bool:
        """Store *value* under *key*, expiring after *ttl*, only if no live
        entry holds the key, and report whether it did. An expired entry
        counts as absent; on ``False`` the existing entry is untouched."""
        ...


# ---------------------------------------------------------------------------
# Key, value and time helpers
# ---------------------------------------------------------------------------


def _key(key: Key) -> bytes:
    if isinstance(key, str):
        return key.encode("utf-8", "surrogateescape")
    if isinstance(key, bytes | bytearray | memoryview):
        return bytes(key)
    raise TypeError(f"kv: key must be str or bytes, not {type(key).__name__}")


def _value(value: bytes) -> bytes:
    if isinstance(value, bytes | bytearray | memoryview):
        return bytes(value)
    raise TypeError(f"kv: value must be bytes, not {type(value).__name__}")


def _ttl_ns(ttl: TTL) -> int:
    if isinstance(ttl, timedelta):
        return (ttl.days * 86_400 + ttl.seconds) * 1_000_000_000 + ttl.microseconds * 1_000
    if isinstance(ttl, int | float) and not isinstance(ttl, bool):
        return int(ttl * 1_000_000_000)
    raise TypeError(f"kv: ttl must be timedelta or seconds, not {type(ttl).__name__}")


def _now_ns() -> int:
    return time.time_ns()


def _expires_at(ttl: TTL, now_ns: int) -> int:
    # Unix milliseconds, as Go's time.Now().Add(ttl).UnixMilli(); clamped to
    # SQLite's INTEGER range so an absurd TTL saturates instead of failing.
    ms = (now_ns + _ttl_ns(ttl)) // 1_000_000
    return max(-_INT64_MAX - 1, min(ms, _INT64_MAX))


def _prefix_end(prefix: bytes) -> bytes | None:
    """The exclusive upper bound of the keys starting with *prefix*.

    Increments the last byte below ``0xff``, dropping trailing ``0xff``
    bytes. ``None`` when *prefix* is empty or all ``0xff``: there is no
    successor, and the scan is bounded below only.
    """
    end = bytearray(prefix)
    while end:
        if end[-1] < 0xFF:
            end[-1] += 1
            return bytes(end)
        end.pop()
    return None


# ---------------------------------------------------------------------------
# SQLite backend
# ---------------------------------------------------------------------------

_CREATE = """
CREATE TABLE IF NOT EXISTS kv (
    key        TEXT PRIMARY KEY,
    value      BLOB NOT NULL,
    expires_at INTEGER
)
"""

_INDEX = "CREATE INDEX IF NOT EXISTS idx_kv_expires ON kv(expires_at) WHERE expires_at IS NOT NULL"

# (name, declared type, not null, primary key) per column, in order.
_SHAPE = [("key", "TEXT", 0, 1), ("value", "BLOB", 1, 0), ("expires_at", "INTEGER", 0, 0)]

# Keys bind through CAST(? AS TEXT): sqlite3 binds bytes as BLOB and cannot
# bind a str holding non-UTF-8 bytes at all; the cast hands SQLite the raw
# bytes as TEXT, unvalidated, which is what Go's driver does with a string.
# Keys read back through CAST(key AS BLOB), since sqlite3 would decode TEXT
# as UTF-8 and fail on the keys other ports may write.
_K = "CAST(? AS TEXT)"
_LIVE = "(expires_at IS NULL OR expires_at > ?)"


def _check_shape(conn: sqlite3.Connection) -> None:
    """Raise :class:`KvError` unless table ``kv`` is absent or has this
    package's shape (``hop_top_kit.sqlstore`` uses the same name for JSON)."""
    cols = [
        (r[1], str(r[2]).upper(), r[3], r[5])
        for r in conn.execute("SELECT * FROM pragma_table_info('kv')").fetchall()
    ]
    if cols and cols != _SHAPE:
        shape = ", ".join(f"{name} {decl}" for name, decl, _n, _p in cols)
        raise KvError(
            f"sqlite kv: table kv has columns ({shape}), want (key TEXT, value BLOB, "
            "expires_at INTEGER); the file belongs to another store (hop_top_kit.sqlstore "
            "keeps JSON in a table of the same name) and cannot be shared"
        )


class SqliteStore:
    """SQLite-backed :class:`Store`, :class:`TTLStore` and :class:`TTLInserter`.

    Opens its connection through :func:`hop_top_kit.sqldb.open`, so it gets
    WAL, the busy timeout and foreign keys, and several processes can share
    the file. One instance may be shared between threads: calls are
    serialised on a lock.
    """

    def __init__(self, path: str, *, busy_timeout: int = 0) -> None:
        """Open (or create) the database at *path* and ensure the schema.

        Raises:
            KvError: The database cannot be opened, or its ``kv`` table has
                another shape.
        """
        try:
            conn = sqldb.open(
                sqldb.Options(path=path, busy_timeout=busy_timeout, check_same_thread=False)
            )
        except sqldb.SqlDbError as err:
            raise KvError(f"sqlite kv: open: {err}") from err
        try:
            _check_shape(conn)
            conn.execute(_CREATE)
            _check_shape(conn)
            conn.execute(_INDEX)
        except sqlite3.Error as err:
            conn.close()
            raise KvError(f"sqlite kv: migrate: {err}") from err
        except BaseException:
            conn.close()
            raise
        self._conn = conn
        self._lock = threading.Lock()
        self._writes = 0

    def __enter__(self) -> SqliteStore:
        return self

    def __exit__(self, *_exc: object) -> None:
        self.close()

    @contextmanager
    def _locked(self) -> Iterator[sqlite3.Connection]:
        with self._lock:
            try:
                yield self._conn
            except sqlite3.Error as err:
                raise KvError(f"sqlite kv: {err}") from err

    def put(self, key: Key, value: bytes) -> None:
        k, v = _key(key), _value(value)
        with self._locked() as conn:
            conn.execute(
                f"INSERT OR REPLACE INTO kv (key, value, expires_at) VALUES ({_K}, ?, NULL)",
                (k, v),
            )
            self._maybe_sweep(conn)

    def put_with_ttl(self, key: Key, value: bytes, ttl: TTL) -> None:
        k, v = _key(key), _value(value)
        exp = _expires_at(ttl, _now_ns())
        with self._locked() as conn:
            conn.execute(
                f"INSERT OR REPLACE INTO kv (key, value, expires_at) VALUES ({_K}, ?, ?)",
                (k, v, exp),
            )
            self._maybe_sweep(conn)

    def put_if_absent_with_ttl(self, key: Key, value: bytes, ttl: TTL) -> bool:
        # One statement checks and writes, so no other writer, in this
        # process or another, can claim the key in between: an expired row
        # is taken over, a live one (including one with no expiry) is left.
        k, v = _key(key), _value(value)
        now = _now_ns()
        with self._locked() as conn:
            cur = conn.execute(
                f"INSERT INTO kv (key, value, expires_at) VALUES ({_K}, ?, ?) "
                "ON CONFLICT(key) DO UPDATE SET value = excluded.value, "
                "expires_at = excluded.expires_at "
                "WHERE kv.expires_at IS NOT NULL AND kv.expires_at <= ?",
                (k, v, _expires_at(ttl, now), now // 1_000_000),
            )
            inserted = cur.rowcount > 0
            if inserted:
                self._maybe_sweep(conn)
        return inserted

    def get(self, key: Key) -> bytes | None:
        k = _key(key)
        with self._locked() as conn:
            row = conn.execute(
                f"SELECT value FROM kv WHERE key = {_K} AND {_LIVE}",
                (k, _now_ns() // 1_000_000),
            ).fetchone()
        return None if row is None else bytes(row[0])

    def delete(self, key: Key) -> None:
        k = _key(key)
        with self._locked() as conn:
            conn.execute(f"DELETE FROM kv WHERE key = {_K}", (k,))

    @overload
    def list(self, prefix: str = "") -> builtins.list[str]: ...
    @overload
    def list(self, prefix: bytes) -> builtins.list[bytes]: ...
    def list(self, prefix: Key = "") -> builtins.list[str] | builtins.list[bytes]:
        """Every live key starting with *prefix*; ``""`` lists all.

        Keys come back as ``str`` for a ``str`` prefix (non-UTF-8 bytes as
        surrogates) and as ``bytes`` for a ``bytes`` prefix. The result is a
        set: no ``ORDER BY`` is issued, as in Go.
        """
        p = _key(prefix)
        now = _now_ns() // 1_000_000
        end = _prefix_end(p)
        sql = "SELECT CAST(key AS BLOB) FROM kv WHERE "
        params: tuple[object, ...]
        if not p:
            sql, params = sql + _LIVE, (now,)
        elif end is None:
            sql, params = sql + f"key >= {_K} AND {_LIVE}", (p, now)
        else:
            sql, params = sql + f"key >= {_K} AND key < {_K} AND {_LIVE}", (p, end, now)
        with self._locked() as conn:
            keys = [bytes(r[0]) for r in conn.execute(sql, params).fetchall()]
        if isinstance(prefix, str):
            return [k.decode("utf-8", "surrogateescape") for k in keys]
        return keys

    def close(self) -> None:
        """Close the connection. Further calls raise :class:`KvError`."""
        with self._lock:
            self._conn.close()

    def _maybe_sweep(self, conn: sqlite3.Connection) -> None:
        # Expiry is enforced on read; the sweep only reclaims space, so a
        # failure here is ignored, as in Go.
        self._writes += 1
        if self._writes % SWEEP_INTERVAL:
            return
        with suppress(sqlite3.Error):
            conn.execute(
                "DELETE FROM kv WHERE expires_at IS NOT NULL AND expires_at <= ?",
                (_now_ns() // 1_000_000,),
            )


# ---------------------------------------------------------------------------
# Backend selection
# ---------------------------------------------------------------------------


@dataclass
class Config:
    """Which backend :func:`open` uses.

    Attributes:
        backend: Registered backend name; ``"sqlite"`` ships with the SDK.
        path: Database file (``sqlite``), or :data:`hop_top_kit.sqldb.MEMORY`.
    """

    backend: str
    path: str = ""


Opener = Callable[[Config], Store]
"""Creates a :class:`Store` from a :class:`Config`; see :func:`register_backend`."""

_backends: dict[str, Opener] = {}

# Backends the Go package ships that this SDK does not, so naming one says so
# instead of reading as a typo.
_GO_ONLY = ("badger", "etcd", "memory", "tidb")


def register_backend(name: str, opener: Opener) -> None:
    """Register *opener* under *name*, replacing any earlier one."""
    _backends[name] = opener


def backends() -> builtins.list[str]:
    """Registered backend names, sorted."""
    return sorted(_backends)


def open(config: Config) -> Store:
    """Open the store *config* names.

    Raises:
        KvError: The backend is not registered, or it fails to open.
    """
    opener = _backends.get(config.backend)
    if opener is None:
        available = ", ".join(backends())
        if config.backend in _GO_ONLY:
            raise KvError(
                f"kv: backend {config.backend!r} is not available in the Python SDK "
                f"(available: {available})"
            )
        raise KvError(f"kv: unknown backend {config.backend!r} (available: {available})")
    return opener(config)


def _open_sqlite(config: Config) -> Store:
    if not config.path:
        raise KvError("kv: sqlite backend requires path")
    return SqliteStore(os.fspath(config.path))


register_backend("sqlite", _open_sqlite)
