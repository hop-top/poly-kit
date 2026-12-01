"""
hop_top_kit.kv — minimal key-value storage with a SQLite backend.

Port of the Go ``storage/kv`` package and its ``kv/sqlite`` driver.
:class:`Store` is the base contract, :class:`TTLStore` adds expiry, and three
optional protocols make an update one atomic step: :class:`TTLInserter` (the
put-if-absent a dedupe store needs), :class:`CompareAndSwapper` and
:class:`Incrementer` (a counter or budget kept by several processes).
:class:`SqliteStore` implements all of them on :mod:`hop_top_kit.sqldb`.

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

Counters are values
-------------------
:meth:`SqliteStore.increment` keeps an int64 as canonical ASCII decimal
(:func:`encode_int`) in an ordinary value, stored as BLOB like every value,
so :meth:`~SqliteStore.get` reads it, :func:`decode_int` parses it and
:meth:`~SqliteStore.compare_and_swap` can expect it, from this port or any
other (``contracts/kv-v1/atomic.json``).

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
    store.get("app/a")                           # b"1"
    store.list("app/")                           # ["app/a"]
    store.increment("hits", 1)                   # (1, True)
    store.compare_and_swap("app/a", b"1", b"2")  # True
    store.close()
"""

from __future__ import annotations

import builtins
import math
import os
import sqlite3
import threading
import time
from collections.abc import Callable, Iterator
from contextlib import contextmanager, suppress
from dataclasses import dataclass, replace
from datetime import timedelta
from typing import Protocol, overload, runtime_checkable

from hop_top_kit import sqldb

__all__ = [
    "NO_CEILING",
    "CompareAndSwapper",
    "Config",
    "Incrementer",
    "IntegerOverflowError",
    "Key",
    "KvError",
    "NotIntegerError",
    "Opener",
    "SqliteStore",
    "Store",
    "TTLInserter",
    "TTLStore",
    "add_int",
    "backends",
    "decode_int",
    "encode_int",
    "open",
    "register_backend",
]

Key = str | bytes
"""A key: ``bytes`` as stored, or ``str`` encoded UTF-8 with surrogateescape."""

TTL = timedelta | float
"""A time to live: a :class:`~datetime.timedelta`, or seconds. A positive
ttl shorter than a nanosecond counts as one; an infinite or NaN ttl is
:class:`KvError`."""

SWEEP_INTERVAL = 100
"""Expired rows are deleted once every this many successful writes, as in Go."""

_INT64_MAX = (1 << 63) - 1
_INT64_MIN = -(1 << 63)

NO_CEILING = _INT64_MAX
"""The ceiling that bounds :meth:`Incrementer.increment` by the int64 range
alone: nothing is refused, and a result past it is
:class:`IntegerOverflowError`."""


class KvError(Exception):
    """Raised by the kv layer; a driver error is chained as the cause."""


class NotIntegerError(KvError):
    """The live value is not an int64 in the integer encoding
    (:func:`decode_int`). Raised by :meth:`Incrementer.increment`, which
    changes nothing."""


class IntegerOverflowError(KvError):
    """The increment's result falls outside int64. Raised by
    :meth:`Incrementer.increment`, which changes nothing; the value never
    wraps."""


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


@runtime_checkable
class CompareAndSwapper(TTLStore, Protocol):
    """The atomic compare-and-swap a value updated from several processes
    needs: a get then a put loses whichever write lands first. Optional
    beside :class:`TTLStore`; a backend that cannot make the swap atomic does
    not implement it.

    The expectation is the value bytes, not a version. Equal bytes written
    twice compare equal; a caller that must tell them apart puts a counter or
    nonce in the value."""

    def compare_and_swap(
        self, key: Key, expected: bytes | None, value: bytes, ttl: TTL | None = None
    ) -> bool:
        """Store *value* under *key* only if the key's live entry matches
        *expected*, and report whether it did.

        *expected* is what :meth:`~Store.get` returns: ``None`` expects no
        live entry, bytes expect a live entry holding exactly those bytes
        (``b""`` is an empty value, not absence). An expired entry counts as
        absent. The new value expires after *ttl*; ``None`` or zero or less
        means no expiry. On ``False`` nothing changes."""
        ...


@runtime_checkable
class Incrementer(TTLStore, Protocol):
    """The atomic bounded counter a count or budget kept by several
    processes needs. Optional beside :class:`TTLStore`; a backend that cannot
    make the increment atomic does not implement it.

    A counter is an ordinary value holding the integer as canonical ASCII
    decimal (:func:`encode_int`): :meth:`~Store.get` reads it,
    :meth:`~Store.put` and :meth:`CompareAndSwapper.compare_and_swap` may
    write it."""

    def increment(
        self, key: Key, delta: int, ceiling: int = NO_CEILING, ttl: TTL | None = None
    ) -> tuple[int, bool]:
        """Add *delta* to the int64 under *key*; return ``(value, applied)``.

        A missing or expired key counts as 0. A positive *delta* whose result
        would exceed *ceiling* is refused: nothing changes, nothing is
        created, and the current value comes back with ``applied`` false. A
        zero or negative delta is never refused; :data:`NO_CEILING` bounds by
        the int64 range alone. *ttl* (``None`` or zero or less: no expiry)
        applies only when the increment creates the entry; a live entry keeps
        its expiry.

        Raises:
            IntegerOverflowError: The result is outside int64; checked before
                the ceiling.
            NotIntegerError: The live value is not an integer.
            TypeError, ValueError: *delta* or *ceiling* is not an int64.
        """
        ...


# ---------------------------------------------------------------------------
# Integer encoding
# ---------------------------------------------------------------------------


def _int64(name: str, n: int) -> int:
    if not isinstance(n, int) or isinstance(n, bool):
        raise TypeError(f"kv: {name} must be int, not {type(n).__name__}")
    if not _INT64_MIN <= n <= _INT64_MAX:
        raise ValueError(f"kv: {name} {n} is outside int64")
    return n


def encode_int(n: int) -> bytes:
    """The integer encoding every :class:`Incrementer` stores: the canonical
    ASCII decimal of int64 *n* (``b"42"``, ``b"-7"``).

    Raises:
        TypeError: *n* is not an ``int``.
        ValueError: *n* is outside int64.
    """
    return str(_int64("value", n)).encode("ascii")


def decode_int(value: bytes) -> int:
    """Parse a value in the integer encoding: an optional ``-``, then digits
    without leading zeros, within int64, and nothing else. ``b"-0"``,
    ``b"+1"``, ``b"007"``, ``b" 1"`` and ``b""`` are not integers.

    Raises:
        NotIntegerError: For anything else.
    """
    raw = _value(value)
    # 20 bytes hold "-9223372036854775808"; the bound keeps int() cheap.
    if len(raw) <= 20 and raw.isascii():
        try:
            n = int(raw)
        except ValueError:
            pass
        else:
            if _INT64_MIN <= n <= _INT64_MAX and str(n).encode("ascii") == raw:
                return n
    raise NotIntegerError(f"kv: value is not a decimal int64: {raw[:32]!r}")


def add_int(current: int, delta: int, ceiling: int) -> tuple[int, bool]:
    """Apply the :class:`Incrementer` rule to *current*: ``(current + delta,
    True)``, or ``(current, False)`` when a positive *delta* would pass
    *ceiling*. A backend that computes the increment outside the store
    shares it.

    Raises:
        IntegerOverflowError: The sum is outside int64.
    """
    nxt = current + delta
    if not _INT64_MIN <= nxt <= _INT64_MAX:
        raise IntegerOverflowError(f"kv: increment overflows int64: {current} + {delta}")
    if delta > 0 and nxt > ceiling:
        return current, False
    return nxt, True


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
    """*ttl* in whole nanoseconds, Go's ``time.Duration`` unit, rounded up:
    a positive ttl never becomes the zero that means no expiry to
    compare-and-swap and increment.

    Raises:
        KvError: *ttl* is an infinite or NaN float.
        TypeError: *ttl* is neither a timedelta nor a number of seconds.
    """
    if isinstance(ttl, timedelta):
        return (ttl.days * 86_400 + ttl.seconds) * 1_000_000_000 + ttl.microseconds * 1_000
    if isinstance(ttl, int) and not isinstance(ttl, bool):
        return ttl * 1_000_000_000
    if isinstance(ttl, float):
        if not math.isfinite(ttl):
            raise KvError(f"kv: ttl must be finite, not {ttl}")
        ns = ttl * 1_000_000_000
        # Past ~1.8e299 s the product overflows to inf; the whole seconds
        # are exact there, and _expires_at saturates the result anyway.
        return math.ceil(ns) if math.isfinite(ns) else int(ttl) * 1_000_000_000
    raise TypeError(f"kv: ttl must be timedelta or seconds, not {type(ttl).__name__}")


def _now_ns() -> int:
    return time.time_ns()


def _expires_at(ttl: TTL, now_ns: int) -> int:
    # Unix milliseconds, as Go's time.Now().Add(ttl).UnixMilli(); clamped to
    # SQLite's INTEGER range so an absurd TTL saturates instead of failing.
    ms = (now_ns + _ttl_ns(ttl)) // 1_000_000
    return max(-_INT64_MAX - 1, min(ms, _INT64_MAX))


def _expiry(ttl: TTL | None, now_ns: int) -> int | None:
    """The ``expires_at`` column for a write at *now_ns*: ``None`` (no
    expiry) for a ttl of ``None`` or zero or less."""
    if ttl is None or _ttl_ns(ttl) <= 0:
        return None
    return _expires_at(ttl, now_ns)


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
    """SQLite-backed :class:`Store`, :class:`TTLStore`, :class:`TTLInserter`,
    :class:`CompareAndSwapper` and :class:`Incrementer`.

    Opens its connection through :func:`hop_top_kit.sqldb.open`, so it gets
    WAL, the busy timeout and foreign keys, and several processes can share
    the file; the atomic operations hold across all of them. One instance
    may be shared between threads: calls are serialised on a lock.

    A ttl of zero or less makes :meth:`put_with_ttl` and
    :meth:`put_if_absent_with_ttl` store the entry already expired, as Go's
    sqlite backend does; :meth:`compare_and_swap` and :meth:`increment` read
    it as no expiry.
    """

    def __init__(self, path: str, *, busy_timeout: int = 0) -> None:
        """Open (or create) the database at *path* and ensure the schema.

        *busy_timeout* (milliseconds; zero or less:
        :data:`hop_top_kit.sqldb.DEFAULT_BUSY_TIMEOUT_MS`) bounds how long
        each call waits on another process's lock. Opening waits at least
        the default: on a new file every opener races to switch it to WAL
        and create the table, and a short timeout would fail the losers.

        Raises:
            KvError: The database cannot be opened, or its ``kv`` table has
                another shape.
        """
        self._opts = sqldb.Options(path=path, busy_timeout=busy_timeout, check_same_thread=False)
        call_ms = self._opts.busy_timeout_ms()
        setup = replace(self._opts, busy_timeout=max(call_ms, sqldb.DEFAULT_BUSY_TIMEOUT_MS))
        try:
            conn = sqldb.open(setup)
        except sqldb.SqlDbError as err:
            raise KvError(f"sqlite kv: open: {err}") from err
        try:
            _check_shape(conn)
            conn.execute(_CREATE)
            _check_shape(conn)
            conn.execute(_INDEX)
            conn.execute(f"PRAGMA busy_timeout={call_ms}").fetchall()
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
        exp = _expires_at(ttl, now)
        with self._locked() as conn:
            cur = conn.execute(
                f"INSERT INTO kv (key, value, expires_at) VALUES ({_K}, ?, ?) "
                "ON CONFLICT(key) DO UPDATE SET value = excluded.value, "
                "expires_at = excluded.expires_at "
                "WHERE kv.expires_at IS NOT NULL AND kv.expires_at <= ?",
                (k, v, exp, now // 1_000_000),
            )
            inserted = cur.rowcount > 0
            if inserted:
                self._maybe_sweep(conn)
        return inserted

    def compare_and_swap(
        self, key: Key, expected: bytes | None, value: bytes, ttl: TTL | None = None
    ) -> bool:
        # One statement per expectation, as in Go, so the check and the
        # write share SQLite's write lock across every process on the file.
        # Both sides of the value comparison bind as BLOB, the class every
        # port stores values in.
        k, v = _key(key), _value(value)
        old = None if expected is None else _value(expected)
        now = _now_ns()
        exp = _expiry(ttl, now)
        with self._locked() as conn:
            if old is None:
                cur = conn.execute(
                    f"INSERT INTO kv (key, value, expires_at) VALUES ({_K}, ?, ?) "
                    "ON CONFLICT(key) DO UPDATE SET value = excluded.value, "
                    "expires_at = excluded.expires_at "
                    "WHERE kv.expires_at IS NOT NULL AND kv.expires_at <= ?",
                    (k, v, exp, now // 1_000_000),
                )
            else:
                cur = conn.execute(
                    f"UPDATE kv SET value = ?, expires_at = ? WHERE key = {_K} AND value = ? "
                    f"AND {_LIVE}",
                    (v, exp, k, old, now // 1_000_000),
                )
            swapped = cur.rowcount > 0
            if swapped:
                self._maybe_sweep(conn)
        return swapped

    def increment(
        self, key: Key, delta: int, ceiling: int = NO_CEILING, ttl: TTL | None = None
    ) -> tuple[int, bool]:
        # One BEGIN IMMEDIATE transaction: the write lock is taken before the
        # read, so no other process writes between them. One statement could
        # apply the sum but not say why it did not, nor return the value a
        # refusal leaves. The connection is in autocommit mode, so the
        # transaction is managed here and ended on every path out.
        k = _key(key)
        delta, ceiling = _int64("delta", delta), _int64("ceiling", ceiling)
        if ttl is not None:
            _ttl_ns(ttl)  # a bad type fails before the transaction opens
        with self._locked() as conn:
            conn.execute("BEGIN IMMEDIATE")
            try:
                now = _now_ns()  # after the lock wait, as in Go
                row = conn.execute(
                    f"SELECT CAST(value AS BLOB), expires_at FROM kv WHERE key = {_K} AND {_LIVE}",
                    (k, now // 1_000_000),
                ).fetchone()
                if row is None:
                    current, exp = 0, _expiry(ttl, now)
                else:
                    current, exp = decode_int(bytes(row[0])), row[1]
                result, applied = add_int(current, delta, ceiling)
                if applied:
                    # bytes bind as BLOB, as Go stores the counter: a TEXT
                    # counter would never equal a compare-and-swap expectation.
                    conn.execute(
                        f"INSERT OR REPLACE INTO kv (key, value, expires_at) VALUES ({_K}, ?, ?)",
                        (k, encode_int(result), exp),
                    )
                    conn.execute("COMMIT")
            finally:
                if conn.in_transaction:
                    self._rollback(conn)
            if applied:
                self._maybe_sweep(conn)
        return result, applied

    def _rollback(self, conn: sqlite3.Connection) -> None:
        # Ends the open transaction, releasing the write lock. A connection
        # whose rollback fails may still hold it, so it is closed (which
        # releases it) and replaced, as Go discards such a connection from
        # its pool. Errors here never replace the one being raised.
        with suppress(sqlite3.Error):
            conn.execute("ROLLBACK")
        if not conn.in_transaction:
            return
        with suppress(sqlite3.Error):
            conn.close()
        with suppress(sqldb.SqlDbError):
            self._conn = sqldb.open(self._opts)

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
        busy_timeout: Milliseconds each ``sqlite`` call waits on another
            process's lock, as :class:`SqliteStore` takes it (zero or less:
            :data:`hop_top_kit.sqldb.DEFAULT_BUSY_TIMEOUT_MS`). Opening waits
            at least that default whatever this is. Other backends ignore it.
    """

    backend: str
    path: str = ""
    busy_timeout: int = 0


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
    return SqliteStore(os.fspath(config.path), busy_timeout=config.busy_timeout)


register_backend("sqlite", _open_sqlite)
