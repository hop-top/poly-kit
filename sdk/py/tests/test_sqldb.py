"""Tests for hop_top_kit.sqldb — the Go storage/sqldb port."""

from __future__ import annotations

import os
import sqlite3
import stat
import subprocess
import sys
import threading
import time
from pathlib import Path

import pytest

from hop_top_kit import sqldb
from hop_top_kit.sqldb import Options, SqlDbError


def pragma(conn: sqlite3.Connection, name: str) -> object:
    return conn.execute(f"PRAGMA {name}").fetchone()[0]


# ---------------------------------------------------------------------------
# open: defaults
# ---------------------------------------------------------------------------


def test_open_creates_file_and_parent_dirs(tmp_path: Path) -> None:
    path = tmp_path / "a" / "b" / "db.sqlite"
    conn = sqldb.open(Options(path=str(path)))
    conn.close()
    assert path.is_file()
    want = 0o750 & ~_umask()
    assert stat.S_IMODE((tmp_path / "a").stat().st_mode) == want
    assert stat.S_IMODE((tmp_path / "a" / "b").stat().st_mode) == want


def _umask() -> int:
    mask = os.umask(0)
    os.umask(mask)
    return mask


def test_open_in_memory() -> None:
    conn = sqldb.open(Options(path=sqldb.MEMORY))
    assert conn.execute("SELECT 1").fetchone() == (1,)
    conn.close()


def test_defaults_wal_busy_timeout_foreign_keys(tmp_path: Path) -> None:
    conn = sqldb.open(Options(path=str(tmp_path / "db.sqlite")))
    try:
        assert pragma(conn, "journal_mode") == "wal"
        assert pragma(conn, "busy_timeout") == 5000
        assert pragma(conn, "foreign_keys") == 1
    finally:
        conn.close()


def test_custom_busy_timeout(tmp_path: Path) -> None:
    conn = sqldb.open(Options(path=str(tmp_path / "db.sqlite"), busy_timeout=1234))
    try:
        assert pragma(conn, "busy_timeout") == 1234
    finally:
        conn.close()


def test_wal_disabled(tmp_path: Path) -> None:
    conn = sqldb.open(Options(path=str(tmp_path / "db.sqlite"), wal=False))
    try:
        assert pragma(conn, "journal_mode") == "delete"
    finally:
        conn.close()


def test_autocommit_each_statement_visible_to_other_connection(tmp_path: Path) -> None:
    path = str(tmp_path / "db.sqlite")
    a = sqldb.open(Options(path=path))
    b = sqldb.open(Options(path=path))
    try:
        assert a.isolation_level is None
        a.execute("CREATE TABLE t (x INTEGER)")
        a.execute("INSERT INTO t VALUES (1)")
        assert not a.in_transaction
        assert b.execute("SELECT x FROM t").fetchall() == [(1,)]
    finally:
        a.close()
        b.close()


def test_default_synchronous_is_left_alone(tmp_path: Path) -> None:
    conn = sqldb.open(Options(path=str(tmp_path / "db.sqlite")))
    try:
        # SQLite's default under WAL is FULL (2) unless compiled otherwise;
        # either way it is not OFF (0).
        assert pragma(conn, "synchronous") != 0
    finally:
        conn.close()


def test_synchronous_off(tmp_path: Path) -> None:
    conn = sqldb.open(Options(path=str(tmp_path / "db.sqlite"), synchronous=" off "))
    try:
        assert pragma(conn, "synchronous") == 0
    finally:
        conn.close()


def test_synchronous_rejects_unknown_mode(tmp_path: Path) -> None:
    with pytest.raises(SqlDbError, match="unsupported synchronous mode"):
        sqldb.open(Options(path=str(tmp_path / "db.sqlite"), synchronous="NORMAL"))
    assert not (tmp_path / "db.sqlite").exists()


def test_path_required() -> None:
    with pytest.raises(SqlDbError, match="path required"):
        sqldb.open(Options())


def test_memory_with_query_is_uri_not_file(tmp_path: Path, monkeypatch) -> None:
    monkeypatch.chdir(tmp_path)
    conn = sqldb.open(Options(path=":memory:?cache=shared"))
    conn.close()
    assert list(tmp_path.iterdir()) == []


def test_file_uri_query(tmp_path: Path) -> None:
    path = tmp_path / "db.sqlite"
    sqldb.open(Options(path=str(path))).close()
    ro = sqldb.open(Options(path=f"file:{path}?mode=ro", wal=False))
    try:
        with pytest.raises(sqlite3.OperationalError, match="readonly"):
            ro.execute("CREATE TABLE t (x)")
    finally:
        ro.close()


def test_check_same_thread_passed_through(tmp_path: Path) -> None:
    conn = sqldb.open(Options(path=str(tmp_path / "db.sqlite"), check_same_thread=False))
    errs: list[BaseException] = []

    def use() -> None:
        try:
            conn.execute("SELECT 1").fetchone()
        except BaseException as err:
            errs.append(err)

    t = threading.Thread(target=use)
    t.start()
    t.join()
    conn.close()
    assert errs == []


def test_must_open_raises_runtime_error() -> None:
    with pytest.raises(RuntimeError, match="path required"):
        sqldb.must_open(Options())


def test_apply_pragmas_on_foreign_connection(tmp_path: Path) -> None:
    conn = sqlite3.connect(tmp_path / "db.sqlite")
    try:
        sqldb.apply_pragmas(conn, Options(path="unused", busy_timeout=777))
        assert pragma(conn, "busy_timeout") == 777
        assert pragma(conn, "journal_mode") == "wal"
    finally:
        conn.close()


# ---------------------------------------------------------------------------
# open: busy retry
# ---------------------------------------------------------------------------


def busy_error() -> SqlDbError:
    cause = sqlite3.OperationalError("database is locked")
    cause.sqlite_errorcode = 5  # type: ignore[attr-defined]
    err = SqlDbError("sqldb: pragma journal_mode=WAL: database is locked")
    err.__cause__ = cause
    return err


def test_is_busy_matches_primary_and_extended_codes() -> None:
    for code, want in [(5, True), (6, True), (5 | (1 << 8), True), (262, True), (1, False)]:
        err = sqlite3.OperationalError("x")
        err.sqlite_errorcode = code  # type: ignore[attr-defined]
        assert sqldb._is_busy(err) is want, code
    assert sqldb._is_busy(sqlite3.OperationalError("database is locked")) is False


def test_retry_open_busy_then_ok() -> None:
    calls = 0
    sentinel = object()

    def attempt():
        nonlocal calls
        calls += 1
        if calls < 3:
            raise busy_error()
        return sentinel

    assert sqldb._retry_open(5.0, attempt, sleep=lambda _s: None) is sentinel
    assert calls == 3


def test_retry_open_non_busy_not_retried() -> None:
    calls = 0

    def attempt():
        nonlocal calls
        calls += 1
        raise SqlDbError("sqldb: open: nope") from sqlite3.OperationalError("nope")

    with pytest.raises(SqlDbError, match="nope"):
        sqldb._retry_open(5.0, attempt, sleep=lambda _s: None)
    assert calls == 1


def test_retry_open_gives_up_at_deadline() -> None:
    now = [0.0]
    delays: list[float] = []

    def sleep(s: float) -> None:
        delays.append(s)
        now[0] += s

    def attempt():
        raise busy_error()

    with pytest.raises(SqlDbError, match="locked"):
        sqldb._retry_open(1.0, attempt, sleep=sleep, clock=lambda: now[0])
    assert delays[:5] == [0.01, 0.02, 0.04, 0.08, 0.16]
    assert max(delays) == 0.2
    assert sum(delays) <= 1.0 + 0.2


def prepare_rollback_journal_db(path: Path) -> None:
    raw = sqlite3.connect(path)
    raw.execute("PRAGMA journal_mode=DELETE")
    raw.execute("CREATE TABLE IF NOT EXISTS t (id INTEGER)")
    raw.commit()
    raw.close()


def hold_write_lock(path: Path, hold: float) -> threading.Thread:
    raw = sqlite3.connect(path, isolation_level=None, check_same_thread=False)
    raw.execute("BEGIN EXCLUSIVE")

    def release() -> None:
        time.sleep(hold)
        raw.execute("COMMIT")
        raw.close()

    t = threading.Thread(target=release)
    t.start()
    return t


def test_concurrent_open_waits_for_writer(tmp_path: Path) -> None:
    path = tmp_path / "db.sqlite"
    prepare_rollback_journal_db(path)
    holder = hold_write_lock(path, 0.7)
    errs: list[BaseException] = []

    def opener() -> None:
        try:
            sqldb.open(Options(path=str(path))).close()
        except BaseException as err:
            errs.append(err)

    threads = [threading.Thread(target=opener) for _ in range(8)]
    for t in threads:
        t.start()
    for t in threads:
        t.join()
    holder.join()
    assert errs == []


OPEN_CHILD = """
import sys
from hop_top_kit import sqldb
sqldb.open(sqldb.Options(path=sys.argv[1])).close()
"""


def test_concurrent_open_across_processes(tmp_path: Path) -> None:
    path = tmp_path / "db.sqlite"
    prepare_rollback_journal_db(path)
    holder = hold_write_lock(path, 1.5)
    procs = [
        subprocess.Popen(
            [sys.executable, "-c", OPEN_CHILD, str(path)],
            stdout=subprocess.PIPE,
            stderr=subprocess.STDOUT,
        )
        for _ in range(8)
    ]
    outs = [(p.wait(timeout=60), p.stdout.read() if p.stdout else b"") for p in procs]
    for p in procs:
        if p.stdout:
            p.stdout.close()
    holder.join()
    assert [rc for rc, _ in outs] == [0] * 8, outs


def test_open_outwaits_a_short_busy_timeout(tmp_path: Path) -> None:
    # Another connection holds the write lock on a new file for 300 ms: the
    # WAL switch waits for it, however short the caller's busy timeout.
    path = tmp_path / "db.sqlite"
    holder = hold_write_lock(path, 0.3)
    try:
        conn = sqldb.open(Options(path=str(path), busy_timeout=1))
    finally:
        holder.join()
    try:
        assert pragma(conn, "journal_mode") == "wal"
        assert pragma(conn, "busy_timeout") == 1
    finally:
        conn.close()


def test_busy_timeout_bounds_statements_after_open(tmp_path: Path) -> None:
    path = tmp_path / "db.sqlite"
    conn = sqldb.open(Options(path=str(path), busy_timeout=50))
    holder = sqlite3.connect(path, isolation_level=None)
    try:
        holder.execute("BEGIN IMMEDIATE")
        start = time.monotonic()
        with pytest.raises(sqlite3.OperationalError, match="locked"):
            conn.execute("CREATE TABLE t (x INTEGER)")
        assert time.monotonic() - start < 2
    finally:
        holder.close()
        conn.close()


def test_open_gives_up_after_the_setup_wait(tmp_path: Path) -> None:
    # A lock outlasting the setup wait (the default busy timeout, which a
    # shorter caller timeout does not cut) fails the open near that deadline.
    path = tmp_path / "db.sqlite"
    prepare_rollback_journal_db(path)
    holder = hold_write_lock(path, 6.5)
    try:
        start = time.monotonic()
        with pytest.raises(SqlDbError, match="locked"):
            sqldb.open(Options(path=str(path), busy_timeout=300))
        elapsed = time.monotonic() - start
        assert elapsed >= sqldb.DEFAULT_BUSY_TIMEOUT_MS / 1000
        assert elapsed <= sqldb.DEFAULT_BUSY_TIMEOUT_MS / 1000 + 1.2
    finally:
        holder.join()


NEW_FILE_OPEN_CHILD = """
import os, sys, time
from hop_top_kit import sqldb
path, barrier, ident = sys.argv[1:4]
open(os.path.join(barrier, "ready-" + ident), "w").close()
deadline = time.monotonic() + 60
while not os.path.exists(os.path.join(barrier, "go")):
    if time.monotonic() > deadline:
        sys.exit("barrier: timed out")
    time.sleep(0.0005)
try:
    sqldb.open(sqldb.Options(path=path, busy_timeout=1)).close()
except sqldb.SqlDbError as err:
    print(f"failed: {err}", flush=True)
else:
    print("opened", flush=True)
"""


def test_processes_opening_a_new_file_at_once_all_succeed(tmp_path: Path) -> None:
    # Every opener switches the new file to WAL; with a 1 ms busy timeout the
    # losers of that race used to fail. They wait at a file barrier so they
    # all start together.
    procs, rounds = 40, 3
    for round_ in range(rounds):
        barrier = tmp_path / f"barrier{round_}"
        barrier.mkdir()
        path = str(tmp_path / f"db{round_}.sqlite")
        children = [
            subprocess.Popen(
                [sys.executable, "-c", NEW_FILE_OPEN_CHILD, path, str(barrier), str(i)],
                stdout=subprocess.PIPE,
                stderr=subprocess.PIPE,
                text=True,
            )
            for i in range(procs)
        ]
        deadline = time.monotonic() + 60
        while len(list(barrier.glob("ready-*"))) < procs:
            assert time.monotonic() < deadline, "openers never reached the barrier"
            assert all(c.poll() is None for c in children), "an opener exited early"
            time.sleep(0.005)
        (barrier / "go").touch()
        outs = []
        for child in children:
            out, err = child.communicate(timeout=120)
            assert child.returncode == 0, err
            outs.append(out.strip())
        failed = [o for o in outs if o != "opened"]
        assert not failed, f"round {round_}: {len(failed)} of {procs} failed: {failed[0]}"


# ---------------------------------------------------------------------------
# migrate
# ---------------------------------------------------------------------------

MIGRATIONS = {
    1: "CREATE TABLE items (id TEXT PRIMARY KEY)",
    2: "ALTER TABLE items ADD COLUMN name TEXT; CREATE INDEX idx_items_name ON items(name)",
}


def test_migrate_idempotent(tmp_path: Path) -> None:
    conn = sqldb.open(Options(path=str(tmp_path / "db.sqlite")))
    try:
        sqldb.migrate(conn, "schema_versions", MIGRATIONS)
        sqldb.migrate(conn, "schema_versions", MIGRATIONS)
        versions = conn.execute("SELECT version FROM schema_versions ORDER BY version").fetchall()
        assert versions == [(1,), (2,)]
        conn.execute("INSERT INTO items (id, name) VALUES ('a', 'b')")
        assert not conn.in_transaction
    finally:
        conn.close()


def test_migrate_applies_versions_in_order_with_gaps(tmp_path: Path) -> None:
    conn = sqldb.open(Options(path=str(tmp_path / "db.sqlite")))
    try:
        sqldb.migrate(
            conn,
            "v",
            {10: "INSERT INTO log VALUES ('ten')", 1: "CREATE TABLE log (x TEXT)"},
        )
        assert conn.execute("SELECT x FROM log").fetchall() == [("ten",)]
        assert conn.execute("SELECT version FROM v ORDER BY version").fetchall() == [(1,), (10,)]
    finally:
        conn.close()


def test_migrate_failure_rolls_back_that_version_only(tmp_path: Path) -> None:
    conn = sqldb.open(Options(path=str(tmp_path / "db.sqlite")))
    try:
        with pytest.raises(SqlDbError, match="migrate v2"):
            sqldb.migrate(
                conn,
                "v",
                {
                    1: "CREATE TABLE a (x INTEGER)",
                    2: "CREATE TABLE b (x INTEGER); INSERT INTO nope VALUES (1)",
                },
            )
        assert not conn.in_transaction
        assert conn.execute("SELECT version FROM v").fetchall() == [(1,)]
        tables = {r[0] for r in conn.execute("SELECT name FROM sqlite_master WHERE type='table'")}
        assert "a" in tables
        assert "b" not in tables
    finally:
        conn.close()


@pytest.mark.parametrize("table", ["", "9start", "bad name", "drop; --", "a" * 65])
def test_migrate_rejects_unsafe_table(table: str) -> None:
    conn = sqldb.open(Options(path=sqldb.MEMORY))
    try:
        with pytest.raises(SqlDbError, match="invalid table name"):
            sqldb.migrate(conn, table, {})
    finally:
        conn.close()


def test_migrate_refuses_open_transaction() -> None:
    conn = sqldb.open(Options(path=sqldb.MEMORY))
    try:
        conn.execute("BEGIN")
        with pytest.raises(SqlDbError, match="open transaction"):
            sqldb.migrate(conn, "v", {1: "CREATE TABLE t (x)"})
    finally:
        conn.close()


MIGRATE_CHILD = """
import sys
from hop_top_kit import sqldb
conn = sqldb.open(sqldb.Options(path=sys.argv[1]))
sqldb.migrate(conn, "v", {
    1: "CREATE TABLE seen (n INTEGER); INSERT INTO seen VALUES (1)",
    2: "INSERT INTO seen VALUES (2)",
})
print("migrated", flush=True)
conn.close()
"""


def test_migrate_from_racing_processes_applies_each_version_once(tmp_path: Path) -> None:
    path = tmp_path / "db.sqlite"
    setup = sqldb.open(Options(path=str(path)))
    sqldb.migrate(setup, "v", {})
    setup.execute("CREATE TABLE hold (x INTEGER)")
    # Hold the write lock while the racers start: under WAL they still read,
    # so each one finds version 1 unapplied before any of them can write.
    setup.execute("BEGIN IMMEDIATE")
    setup.execute("INSERT INTO hold VALUES (1)")
    procs = [
        subprocess.Popen(
            [sys.executable, "-c", MIGRATE_CHILD, str(path)],
            stdout=subprocess.PIPE,
            stderr=subprocess.STDOUT,
        )
        for _ in range(4)
    ]
    time.sleep(1.5)
    setup.execute("COMMIT")
    setup.close()
    outs = [(p.wait(timeout=60), p.stdout.read() if p.stdout else b"") for p in procs]
    for p in procs:
        if p.stdout:
            p.stdout.close()
    assert [rc for rc, _ in outs] == [0] * 4, outs
    conn = sqldb.open(Options(path=str(path)))
    try:
        assert conn.execute("SELECT n FROM seen ORDER BY n").fetchall() == [(1,), (2,)]
        assert conn.execute("SELECT version FROM v ORDER BY version").fetchall() == [(1,), (2,)]
    finally:
        conn.close()


def test_migrate_outwaits_a_short_busy_timeout(tmp_path: Path) -> None:
    # Another connection holds the write lock for 300 ms; the migration waits
    # for it under a 1 ms busy timeout, which the connection keeps afterwards.
    path = tmp_path / "db.sqlite"
    conn = sqldb.open(Options(path=str(path), busy_timeout=1))
    try:
        holder = hold_write_lock(path, 0.3)
        try:
            sqldb.migrate(conn, "v", {1: "CREATE TABLE items (id TEXT PRIMARY KEY)"})
        finally:
            holder.join()
        assert pragma(conn, "busy_timeout") == 1
        assert conn.execute("SELECT version FROM v").fetchall() == [(1,)]
    finally:
        conn.close()


def test_migrate_keeps_a_longer_busy_timeout(tmp_path: Path) -> None:
    conn = sqldb.open(Options(path=str(tmp_path / "db.sqlite"), busy_timeout=9000))
    try:
        sqldb.migrate(conn, "v", {1: "CREATE TABLE items (id TEXT PRIMARY KEY)"})
        assert pragma(conn, "busy_timeout") == 9000
    finally:
        conn.close()


NEW_FILE_MIGRATE_CHILD = """
import os, sys, time
from hop_top_kit import sqldb
path, barrier, ident = sys.argv[1:4]
open(os.path.join(barrier, "ready-" + ident), "w").close()
deadline = time.monotonic() + 60
while not os.path.exists(os.path.join(barrier, "go")):
    if time.monotonic() > deadline:
        sys.exit("barrier: timed out")
    time.sleep(0.0005)
try:
    conn = sqldb.open(sqldb.Options(path=path, busy_timeout=1))
    sqldb.migrate(conn, "v", {
        1: "CREATE TABLE items (id TEXT PRIMARY KEY)",
        2: "CREATE INDEX idx_items ON items (id)",
    })
    conn.close()
except sqldb.SqlDbError as err:
    print(f"failed: {err}", flush=True)
else:
    print("migrated", flush=True)
"""


def test_processes_migrating_a_new_file_at_once_all_succeed(tmp_path: Path) -> None:
    # Each process opens a new file with a 1 ms busy timeout and migrates it;
    # every migration waits for the others' locks, and each version is
    # applied once.
    procs, rounds = 40, 3
    for round_ in range(rounds):
        barrier = tmp_path / f"barrier{round_}"
        barrier.mkdir()
        path = str(tmp_path / f"db{round_}.sqlite")
        children = [
            subprocess.Popen(
                [sys.executable, "-c", NEW_FILE_MIGRATE_CHILD, path, str(barrier), str(i)],
                stdout=subprocess.PIPE,
                stderr=subprocess.PIPE,
                text=True,
            )
            for i in range(procs)
        ]
        deadline = time.monotonic() + 60
        while len(list(barrier.glob("ready-*"))) < procs:
            assert time.monotonic() < deadline, "migrators never reached the barrier"
            assert all(c.poll() is None for c in children), "a migrator exited early"
            time.sleep(0.005)
        (barrier / "go").touch()
        outs = []
        for child in children:
            out, err = child.communicate(timeout=120)
            assert child.returncode == 0, err
            outs.append(out.strip())
        failed = [o for o in outs if o != "migrated"]
        assert not failed, f"round {round_}: {len(failed)} of {procs} failed: {failed[0]}"
        conn = sqldb.open(Options(path=path))
        try:
            assert conn.execute("SELECT version FROM v ORDER BY version").fetchall() == [(1,), (2,)]
        finally:
            conn.close()
