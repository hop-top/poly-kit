"""
hop_top_kit.sqldb — SQLite connection setup with kit's standard pragmas.

Port of the Go ``storage/sqldb`` package on the standard-library
:mod:`sqlite3` module (no native dependency beyond the SQLite that ships
with Python). :func:`open` creates or opens a database with the pragma set
every kit SDK applies; :func:`migrate` runs numbered migrations once each.

Defaults, as in Go:

- ``journal_mode=WAL`` (``Options.wal``, default on): readers never block
  the writer, and several processes can share one file.
- ``busy_timeout`` 5000 ms (``Options.busy_timeout``): a writer waits for
  the lock instead of failing at once with ``SQLITE_BUSY``.
- ``foreign_keys=on``.
- Missing parent directories are created with mode ``0o750``; the database
  file and its ``-wal``/``-shm`` companions get SQLite's own mode (``0o644``
  less the umask), the same file the Go and Rust ports create.

Where Python's :mod:`sqlite3` differs from Go's ``database/sql``:

- **Transactions.** The module's legacy default opens a transaction
  implicitly before DML and holds it until ``commit()``; Go commits each
  statement on its own. :func:`open` passes ``isolation_level=None``, so a
  statement commits when it finishes, as in Go, and a multi-statement
  transaction is an explicit ``BEGIN`` ... ``COMMIT``.
- **Pool versus connection.** Go returns a pool and sets pragmas per pooled
  connection through the DSN. :func:`open` returns one connection with the
  pragmas applied; a caller that keeps its own pool runs
  :func:`apply_pragmas` on each connection it creates.
- **Threads.** A :class:`sqlite3.Connection` refuses use from a thread
  other than its creator unless opened with ``check_same_thread=False``;
  ``Options.check_same_thread`` passes that through (default ``True``, the
  module's own default). Sharing one connection across threads also shares
  its transaction state, so a caller that does must serialise use itself
  (:mod:`hop_top_kit.kv` does, with a lock).

Concurrent first opens of one rollback-journal file race to switch it to
WAL, and SQLite answers the loser with ``SQLITE_BUSY`` at once, whatever
the busy timeout. :func:`open` retries a BUSY or LOCKED failure, detected
by SQLite result code, with backoff (10 ms doubling to 200 ms), as Go does;
any other error is raised at once. That setup runs under the busy timeout
but never less than :data:`DEFAULT_BUSY_TIMEOUT_MS`, so a short timeout does
not fail the losers of the race; the connection returned carries the
caller's busy timeout.

Example::

    from hop_top_kit import sqldb

    conn = sqldb.open(sqldb.Options(path="state.db"))
    sqldb.migrate(conn, "schema_versions", {1: "CREATE TABLE items (id TEXT PRIMARY KEY)"})
"""

from __future__ import annotations

import os
import re
import sqlite3
import time
from collections.abc import Callable, Mapping
from dataclasses import dataclass, replace

__all__ = [
    "DEFAULT_BUSY_TIMEOUT_MS",
    "MEMORY",
    "Options",
    "SqlDbError",
    "apply_pragmas",
    "migrate",
    "must_open",
    "open",
]

MEMORY = ":memory:"
"""In-memory database path, the SQLite sentinel."""

DEFAULT_BUSY_TIMEOUT_MS = 5000
"""Busy timeout used when ``Options.busy_timeout`` is zero or negative, and
the least :func:`open`'s setup waits."""

_DIR_MODE = 0o750

# SQLite primary result codes treated as transient while opening.
_SQLITE_BUSY = 5
_SQLITE_LOCKED = 6

_BACKOFF_START = 0.010
_BACKOFF_MAX = 0.200

_VALID_TABLE = re.compile(r"[a-zA-Z_][a-zA-Z0-9_]{0,63}")


class SqlDbError(Exception):
    """Raised by :func:`open` and :func:`migrate`; the cause is chained."""


@dataclass
class Options:
    """Configures :func:`open`.

    Attributes:
        path: Database file, or :data:`MEMORY`. A path carrying a ``?query``
            (``"file:x.db?mode=ro"``, ``":memory:?cache=shared"``) opens as a
            SQLite URI.
        wal: WAL journal mode. Default ``True``.
        busy_timeout: Milliseconds a connection waits on a locked database.
            Zero or negative means :data:`DEFAULT_BUSY_TIMEOUT_MS`.
            :func:`open`'s own setup waits at least that default, whatever
            this is.
        synchronous: ``""`` leaves ``PRAGMA synchronous`` at SQLite's
            default. The only other value is ``"OFF"``, for throwaway test
            databases: it trades crash durability for speed.
        check_same_thread: Passed to :func:`sqlite3.connect`.
    """

    path: str = ""
    wal: bool = True
    busy_timeout: int = 0
    synchronous: str = ""
    check_same_thread: bool = True

    def busy_timeout_ms(self) -> int:
        """Resolved busy timeout in milliseconds."""
        return self.busy_timeout if self.busy_timeout > 0 else DEFAULT_BUSY_TIMEOUT_MS

    def synchronous_mode(self) -> str:
        """Validated ``synchronous`` value: ``""`` or ``"OFF"``.

        Raises:
            SqlDbError: For any other value. It lands in a pragma, so it is
                checked against an allowlist rather than interpolated.
        """
        mode = self.synchronous.strip().upper()
        if mode not in ("", "OFF"):
            raise SqlDbError(
                f'sqldb: unsupported synchronous mode {self.synchronous!r}: want "" or "OFF"'
            )
        return mode


def _split_path(path: str) -> tuple[str, str | None]:
    base, sep, query = path.partition("?")
    return base, (query if sep else None)


def _is_busy(err: BaseException) -> bool:
    code = getattr(err, "sqlite_errorcode", None)
    return isinstance(code, int) and (code & 0xFF) in (_SQLITE_BUSY, _SQLITE_LOCKED)


def apply_pragmas(conn: sqlite3.Connection, opts: Options) -> None:
    """Apply the standard pragma set to an open connection.

    :func:`open` calls it; a caller holding its own pool of connections
    calls it on each one, so every connection carries the same state.

    Raises:
        SqlDbError: A pragma failed; the :class:`sqlite3.Error` is the cause.
    """
    sync = opts.synchronous_mode()
    pragmas = [f"busy_timeout={opts.busy_timeout_ms()}", "foreign_keys=on"]
    if opts.wal:
        pragmas.append("journal_mode=WAL")
    if sync:
        pragmas.append(f"synchronous={sync}")
    for pragma in pragmas:
        # journal_mode answers with the mode it settled on; a database that
        # cannot take WAL (in-memory reports "memory") is not an error, as
        # in Go.
        try:
            conn.execute(f"PRAGMA {pragma}").fetchall()
        except sqlite3.Error as err:
            raise SqlDbError(f"sqldb: pragma {pragma}: {err}") from err


def _connect(opts: Options) -> sqlite3.Connection:
    base, query = _split_path(opts.path)
    timeout = opts.busy_timeout_ms() / 1000
    if base == MEMORY and query is not None:
        # A bare ":memory:" is a sentinel, not a URI: SQLite reads a ?query
        # only from a file: URI opened with the URI flag.
        target, uri = f"file::memory:?{query}", True
    elif query is not None or base.startswith("file:"):
        target, uri = opts.path, True
    else:
        target, uri = opts.path, False
    return sqlite3.connect(
        target,
        timeout=timeout,
        isolation_level=None,
        check_same_thread=opts.check_same_thread,
        uri=uri,
    )


def _open_once(setup: Options, busy_timeout_ms: int) -> sqlite3.Connection:
    # Pragmas (the WAL switch among them) run under *setup*'s busy timeout;
    # the connection is handed back with *busy_timeout_ms*.
    try:
        conn = _connect(setup)
    except sqlite3.Error as err:
        raise SqlDbError(f"sqldb: open: {err}") from err
    try:
        apply_pragmas(conn, setup)
        # Smoke-check so a misconfigured path fails here, not at first query.
        try:
            conn.execute("SELECT 1").fetchone()
        except sqlite3.Error as err:
            raise SqlDbError(f"sqldb: ping: {err}") from err
        if busy_timeout_ms != setup.busy_timeout_ms():
            pragma = f"busy_timeout={busy_timeout_ms}"
            try:
                conn.execute(f"PRAGMA {pragma}").fetchall()
            except sqlite3.Error as err:
                raise SqlDbError(f"sqldb: pragma {pragma}: {err}") from err
    except BaseException:
        conn.close()
        raise
    return conn


def _retry_open(
    window: float,
    attempt: Callable[[], sqlite3.Connection],
    sleep: Callable[[float], None] = time.sleep,
    clock: Callable[[], float] = time.monotonic,
) -> sqlite3.Connection:
    deadline = clock() + window
    delay = _BACKOFF_START
    while True:
        try:
            return attempt()
        except SqlDbError as err:
            cause = err.__cause__
            if cause is None or not _is_busy(cause) or clock() > deadline:
                raise
        sleep(delay)
        delay = min(delay * 2, _BACKOFF_MAX)


def _mkdir_all(path: str) -> None:
    # os.makedirs applies its mode to the leaf alone; Go's MkdirAll gives
    # every directory it creates the same mode, and so does this.
    if os.path.isdir(path):
        return
    head = os.path.dirname(path)
    if head and head != path:
        _mkdir_all(head)
    try:
        os.mkdir(path, _DIR_MODE)
    except FileExistsError:
        if not os.path.isdir(path):
            raise


def open(opts: Options) -> sqlite3.Connection:
    """Create or open a SQLite database with the standard pragmas applied.

    The connection is in autocommit mode (``isolation_level=None``) and
    carries ``Options.busy_timeout``. The setup before that (the pragmas,
    the WAL switch among them, and the retries of a busy first open) waits
    at least :data:`DEFAULT_BUSY_TIMEOUT_MS`, however short
    ``busy_timeout`` is: every process opening a new file at once races to
    switch it to WAL, and a short timeout would fail the losers.

    Raises:
        SqlDbError: The path is empty, the parent directory cannot be
            created, the database cannot be opened, or a pragma fails. A busy
            first open is retried for up to that setup wait first.
    """
    if not opts.path:
        raise SqlDbError("sqldb: path required")
    opts.synchronous_mode()

    base, _ = _split_path(opts.path)
    if base != MEMORY and not base.startswith("file:"):
        parent = os.path.dirname(base)
        if parent:
            try:
                _mkdir_all(parent)
            except OSError as err:
                raise SqlDbError(f"sqldb: mkdir: {err}") from err

    busy_timeout_ms = opts.busy_timeout_ms()
    setup = replace(opts, busy_timeout=max(busy_timeout_ms, DEFAULT_BUSY_TIMEOUT_MS))
    window = setup.busy_timeout_ms() / 1000
    return _retry_open(window, lambda: _open_once(setup, busy_timeout_ms))


def must_open(opts: Options) -> sqlite3.Connection:
    """Like :func:`open`, but a failure is a :class:`RuntimeError`."""
    try:
        return open(opts)
    except SqlDbError as err:
        raise RuntimeError(str(err)) from err


def migrate(conn: sqlite3.Connection, table: str, migrations: Mapping[int, str]) -> None:
    """Apply numbered migrations, each once, in ascending version order.

    Applied versions are recorded in *table* (``version INTEGER PRIMARY KEY,
    applied_at TEXT``). Each migration and its record commit together. The
    record is written first, inside ``BEGIN IMMEDIATE``, so two processes
    migrating one file at once apply each version exactly once: the second
    waits for the write lock, then finds the version taken and rolls back.

    *conn* must be in autocommit mode with no transaction open (as
    :func:`open` returns it). A migration may hold several statements, but
    not its own ``BEGIN`` or ``COMMIT``.

    Migrations are setup, like :func:`open`'s: they run with the
    connection's busy timeout raised to at least
    :data:`DEFAULT_BUSY_TIMEOUT_MS`, so processes migrating one new file at
    once wait for each other however short ``Options.busy_timeout`` is. The
    connection's own timeout is restored before this returns.

    Raises:
        SqlDbError: *table* is not a plain identifier, or a migration fails;
            the failed version is rolled back and earlier ones stay applied.
    """
    if not _VALID_TABLE.fullmatch(table):
        raise SqlDbError(f"sqldb: invalid table name: {table!r}")
    if conn.in_transaction:
        raise SqlDbError("sqldb: migrate: connection has an open transaction")

    try:
        prev = conn.execute("PRAGMA busy_timeout").fetchone()[0]
        if prev < DEFAULT_BUSY_TIMEOUT_MS:
            conn.execute(f"PRAGMA busy_timeout={DEFAULT_BUSY_TIMEOUT_MS}").fetchall()
    except sqlite3.Error as err:
        raise SqlDbError(f"sqldb: migrate: busy_timeout: {err}") from err
    try:
        _migrate(conn, table, migrations)
    finally:
        if prev < DEFAULT_BUSY_TIMEOUT_MS:
            conn.execute(f"PRAGMA busy_timeout={prev}").fetchall()


def _migrate(conn: sqlite3.Connection, table: str, migrations: Mapping[int, str]) -> None:
    try:
        conn.execute(
            f"CREATE TABLE IF NOT EXISTS {table} "
            "(version INTEGER PRIMARY KEY, applied_at TEXT NOT NULL)"
        )
    except sqlite3.Error as err:
        raise SqlDbError(f"sqldb: create migrations table: {err}") from err

    for version in sorted(migrations):
        if not isinstance(version, int) or isinstance(version, bool):
            raise SqlDbError(f"sqldb: migration version must be an int: {version!r}")
        try:
            applied = conn.execute(
                f"SELECT COUNT(*) FROM {table} WHERE version = ?", (version,)
            ).fetchone()[0]
        except sqlite3.Error as err:
            raise SqlDbError(f"sqldb: check version {version}: {err}") from err
        if applied:
            continue
        _apply_one(conn, table, version, migrations[version])


def _apply_one(conn: sqlite3.Connection, table: str, version: int, statement: str) -> None:
    # executescript, not execute: a migration may hold several statements.
    # The whole transaction goes in one script because executescript
    # commits any transaction already open before it runs.
    script = (
        "BEGIN IMMEDIATE;\n"
        f"INSERT INTO {table} (version, applied_at) VALUES ({int(version)}, datetime('now'));\n"
        f"{statement}\n;\n"
        "COMMIT;"
    )
    try:
        conn.executescript(script)
    except sqlite3.IntegrityError as err:
        _rollback(conn)
        if _recorded(conn, table, version):
            return  # another connection applied it first
        raise SqlDbError(f"sqldb: migrate v{version}: {err}") from err
    except sqlite3.Error as err:
        _rollback(conn)
        raise SqlDbError(f"sqldb: migrate v{version}: {err}") from err


def _rollback(conn: sqlite3.Connection) -> None:
    if conn.in_transaction:
        conn.execute("ROLLBACK")


def _recorded(conn: sqlite3.Connection, table: str, version: int) -> bool:
    row = conn.execute(f"SELECT COUNT(*) FROM {table} WHERE version = ?", (version,)).fetchone()
    return bool(row[0])
