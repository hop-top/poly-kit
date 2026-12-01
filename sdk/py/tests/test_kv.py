"""Tests for hop_top_kit.kv — the Go storage/kv and kv/sqlite port."""

from __future__ import annotations

import sqlite3
import subprocess
import sys
import threading
import time
from datetime import timedelta
from pathlib import Path

import pytest

from hop_top_kit import kv, sqlstore
from hop_top_kit.kv import Config, KvError, SqliteStore


@pytest.fixture
def store(tmp_path: Path):
    s = SqliteStore(str(tmp_path / "kv.db"))
    yield s
    s.close()


# ---------------------------------------------------------------------------
# Store
# ---------------------------------------------------------------------------


def test_put_get_delete(store: SqliteStore) -> None:
    assert store.get("k") is None
    store.put("k", b"v")
    assert store.get("k") == b"v"
    store.put("k", b"w")
    assert store.get("k") == b"w"
    store.delete("k")
    assert store.get("k") is None
    store.delete("k")  # missing key is not an error


def test_empty_value_is_present(store: SqliteStore) -> None:
    store.put("e", b"")
    assert store.get("e") == b""


def test_str_and_bytes_keys_are_the_same_key(store: SqliteStore) -> None:
    store.put("café", b"1")
    assert store.get("café".encode()) == b"1"
    store.put(b"data\xff", b"2")
    assert store.get("data\udcff") == b"2"  # surrogateescape form of the same bytes


def test_value_types(store: SqliteStore) -> None:
    store.put("a", bytearray(b"x"))
    store.put("b", memoryview(b"y"))
    assert (store.get("a"), store.get("b")) == (b"x", b"y")
    with pytest.raises(TypeError):
        store.put("c", "text")  # type: ignore[arg-type]
    with pytest.raises(TypeError):
        store.put(3, b"x")  # type: ignore[arg-type]


def test_list_prefix_and_return_type(store: SqliteStore) -> None:
    for k in ["app/a", "app/b", "apq", "b"]:
        store.put(k, b"1")
    store.put(b"app/\xff", b"1")
    assert sorted(store.list("app/")) == ["app/a", "app/b", "app/\udcff"]
    assert sorted(store.list(b"app/")) == [b"app/a", b"app/b", b"app/\xff"]
    assert sorted(store.list()) == sorted(["app/a", "app/b", "app/\udcff", "apq", "b"])
    for key in store.list("app/"):
        assert store.get(key) == b"1"  # str keys round-trip, non-UTF-8 included


def test_prefix_end() -> None:
    pe = kv._prefix_end
    assert pe(b"") is None
    assert pe(b"abc") == b"abd"
    assert pe(b"ab\xff") == b"ac"
    assert pe(b"a\xff\xff") == b"b"
    assert pe(b"\xff") is None
    assert pe(b"\xff\xff\xff") is None
    assert pe(b"\x00") == b"\x01"


def test_keys_bind_as_text(store: SqliteStore, tmp_path: Path) -> None:
    store.put(b"data\xff", b"1")
    store.put_with_ttl("t", b"1", 60)
    store.put_if_absent_with_ttl("p", b"1", 60)
    raw = sqlite3.connect(tmp_path / "kv.db")
    try:
        assert raw.execute("SELECT DISTINCT typeof(key) FROM kv").fetchall() == [("text",)]
        assert raw.execute("SELECT DISTINCT typeof(value) FROM kv").fetchall() == [("blob",)]
    finally:
        raw.close()


def test_schema_matches_go(tmp_path: Path) -> None:
    SqliteStore(str(tmp_path / "kv.db")).close()
    raw = sqlite3.connect(tmp_path / "kv.db")
    try:
        cols = [(r[1], r[2], r[3], r[5]) for r in raw.execute("PRAGMA table_info(kv)").fetchall()]
        assert cols == [
            ("key", "TEXT", 0, 1),
            ("value", "BLOB", 1, 0),
            ("expires_at", "INTEGER", 0, 0),
        ]
        idx = raw.execute(
            "SELECT sql FROM sqlite_master WHERE type='index' AND name='idx_kv_expires'"
        ).fetchone()
        assert idx is not None
        assert raw.execute("PRAGMA journal_mode").fetchone() == ("wal",)
    finally:
        raw.close()


def test_closed_store_raises_kv_error(tmp_path: Path) -> None:
    s = SqliteStore(str(tmp_path / "kv.db"))
    s.close()
    with pytest.raises(KvError):
        s.get("k")


def test_context_manager_closes(tmp_path: Path) -> None:
    with SqliteStore(str(tmp_path / "kv.db")) as s:
        s.put("k", b"v")
    with pytest.raises(KvError):
        s.put("k", b"v")


def test_satisfies_protocols(store: SqliteStore) -> None:
    assert isinstance(store, kv.Store)
    assert isinstance(store, kv.TTLStore)
    assert isinstance(store, kv.TTLInserter)


def test_shared_between_threads(store: SqliteStore) -> None:
    def work(n: int) -> None:
        for i in range(50):
            store.put(f"t{n}/{i}", b"x")

    threads = [threading.Thread(target=work, args=(n,)) for n in range(8)]
    for t in threads:
        t.start()
    for t in threads:
        t.join()
    assert len(store.list("t")) == 400


# ---------------------------------------------------------------------------
# TTL
# ---------------------------------------------------------------------------


def test_put_with_ttl_expires(store: SqliteStore) -> None:
    store.put_with_ttl("k", b"v", timedelta(milliseconds=1))
    store.put_with_ttl("live", b"v", 60)
    time.sleep(0.05)
    assert store.get("k") is None
    assert store.list("") == ["live"]


def test_put_clears_expiry(store: SqliteStore) -> None:
    store.put_with_ttl("k", b"v", 0.001)
    store.put("k", b"w")
    time.sleep(0.05)
    assert store.get("k") == b"w"


def test_expiry_is_unix_millis(store: SqliteStore, tmp_path: Path) -> None:
    before = time.time_ns() // 1_000_000
    store.put_with_ttl("k", b"v", 60)
    after = time.time_ns() // 1_000_000
    raw = sqlite3.connect(tmp_path / "kv.db")
    try:
        (exp,) = raw.execute("SELECT expires_at FROM kv WHERE key = 'k'").fetchone()
    finally:
        raw.close()
    assert before + 60_000 <= exp <= after + 60_000


def test_absurd_ttl_saturates(store: SqliteStore) -> None:
    store.put_with_ttl("k", b"v", timedelta.max)
    assert store.get("k") == b"v"


def test_sweep_every_hundred_writes(store: SqliteStore, tmp_path: Path) -> None:
    store.put_with_ttl("old", b"v", 0.001)
    time.sleep(0.01)

    def rows() -> int:
        raw = sqlite3.connect(tmp_path / "kv.db")
        try:
            return raw.execute("SELECT COUNT(*) FROM kv WHERE key = 'old'").fetchone()[0]
        finally:
            raw.close()

    for i in range(98):
        store.put(f"k{i}", b"v")
    assert rows() == 1  # 99 writes so far
    store.put("k99", b"v")
    assert rows() == 0  # the 100th write swept it


def test_put_if_absent(store: SqliteStore) -> None:
    assert store.put_if_absent_with_ttl("k", b"1", 60) is True
    assert store.put_if_absent_with_ttl("k", b"2", 60) is False
    assert store.get("k") == b"1"


def write_with_ttl(store: SqliteStore, op: str, key: str, ttl: object) -> None:
    """Create *key* through *op*, one of the four TTL-taking operations."""
    if op == "put_with_ttl":
        store.put_with_ttl(key, b"v", ttl)  # type: ignore[arg-type]
    elif op == "put_if_absent":
        assert store.put_if_absent_with_ttl(key, b"v", ttl)  # type: ignore[arg-type]
    elif op == "cas":
        assert store.compare_and_swap(key, None, b"v", ttl)  # type: ignore[arg-type]
    else:
        assert store.increment(key, 1, ttl=ttl) == (1, True)  # type: ignore[arg-type]


TTL_OPS = ["put_with_ttl", "put_if_absent", "cas", "incr"]


@pytest.mark.parametrize("ttl", [1e-10, 5e-324, 1e-9])
def test_positive_ttl_below_resolution_still_expires(store: SqliteStore, ttl: float) -> None:
    # A positive ttl rounds up to a whole nanosecond; it never reads as the
    # "zero or less" that means no expiry to compare_and_swap and increment.
    for op in TTL_OPS:
        write_with_ttl(store, op, op, ttl)
    time.sleep(0.05)
    assert {op: store.get(op) for op in TTL_OPS} == dict.fromkeys(TTL_OPS)


@pytest.mark.parametrize("ttl", [float("inf"), float("-inf"), float("nan")])
@pytest.mark.parametrize("op", TTL_OPS)
def test_non_finite_ttl_is_refused(store: SqliteStore, op: str, ttl: float) -> None:
    with pytest.raises(KvError, match="ttl must be finite") as info:
        write_with_ttl(store, op, "k", ttl)
    assert type(info.value) is KvError
    assert store.get("k") is None


@pytest.mark.parametrize("ttl", [1e300, sys.float_info.max, 10**30, timedelta.max])
def test_huge_finite_ttl_saturates(store: SqliteStore, ttl: object) -> None:
    for op in TTL_OPS:
        write_with_ttl(store, op, op, ttl)
    assert all(store.get(op) is not None for op in TTL_OPS)


@pytest.mark.parametrize("ttl", [0, -1, -1e-10, timedelta(0), timedelta(seconds=-1)])
def test_non_positive_ttl(store: SqliteStore, ttl: object) -> None:
    # As in Go's sqlite backend: a put stores the entry already expired;
    # compare_and_swap and increment store it with no expiry.
    for op in TTL_OPS:
        write_with_ttl(store, op, op, ttl)
    assert store.get("put_with_ttl") is None
    assert store.get("put_if_absent") is None
    assert store.get("cas") == b"v"
    assert store.get("incr") == b"1"


# ---------------------------------------------------------------------------
# Busy timeout
# ---------------------------------------------------------------------------


def test_setup_outwaits_a_short_busy_timeout(tmp_path: Path) -> None:
    # A new file whose write lock another connection holds for 300 ms: the
    # schema setup waits for it, whatever busy timeout the caller chose.
    path = tmp_path / "kv.db"
    holder = sqlite3.connect(path, isolation_level=None, check_same_thread=False)
    holder.execute("PRAGMA journal_mode=WAL").fetchall()
    holder.execute("BEGIN IMMEDIATE")
    release = threading.Timer(0.3, holder.execute, ("COMMIT",))
    release.start()
    try:
        with SqliteStore(str(path), busy_timeout=1) as s:
            s.put("k", b"v")
            assert s.get("k") == b"v"
    finally:
        release.join()
        holder.close()


def test_busy_timeout_applies_to_calls_after_open(tmp_path: Path) -> None:
    path = tmp_path / "kv.db"
    with SqliteStore(str(path), busy_timeout=50) as s:
        assert s._conn.execute("PRAGMA busy_timeout").fetchone()[0] == 50
        holder = sqlite3.connect(path, isolation_level=None)
        holder.execute("BEGIN IMMEDIATE")
        try:
            start = time.monotonic()
            with pytest.raises(KvError, match="locked"):
                s.put("k", b"v")
            assert time.monotonic() - start < 2
        finally:
            holder.close()


def test_default_busy_timeout(tmp_path: Path) -> None:
    with SqliteStore(str(tmp_path / "kv.db")) as s:
        assert s._conn.execute("PRAGMA busy_timeout").fetchone()[0] == 5000


def test_config_busy_timeout_default(tmp_path: Path) -> None:
    with kv.open(Config(backend="sqlite", path=str(tmp_path / "kv.db"))) as s:
        assert isinstance(s, SqliteStore)
        assert s._conn.execute("PRAGMA busy_timeout").fetchone()[0] == 5000


def test_config_busy_timeout_bounds_blocked_write(tmp_path: Path) -> None:
    path = tmp_path / "kv.db"
    with kv.open(Config(backend="sqlite", path=str(path), busy_timeout=50)) as s:
        holder = sqlite3.connect(path, isolation_level=None)
        holder.execute("BEGIN IMMEDIATE")
        try:
            start = time.monotonic()
            with pytest.raises(KvError, match="locked"):
                s.put("k", b"v")
            assert time.monotonic() - start < 2
        finally:
            holder.close()


def test_config_short_busy_timeout_setup_outwaits_lock(tmp_path: Path) -> None:
    path = tmp_path / "kv.db"
    holder = sqlite3.connect(path, isolation_level=None, check_same_thread=False)
    holder.execute("BEGIN EXCLUSIVE")
    release = threading.Timer(0.3, holder.execute, ("COMMIT",))
    release.start()
    try:
        with kv.open(Config(backend="sqlite", path=str(path), busy_timeout=1)) as s:
            s.put("k", b"v")
            assert s.get("k") == b"v"
    finally:
        release.join()
        holder.close()


# ---------------------------------------------------------------------------
# sqlstore and kv never share a file
# ---------------------------------------------------------------------------


def test_kv_refuses_sqlstore_file(tmp_path: Path) -> None:
    path = tmp_path / "shared.db"
    s = sqlstore.open(str(path))
    s.put("k", {"a": 1})
    s.close()
    with pytest.raises(KvError, match="value TEXT"):
        SqliteStore(str(path))
    raw = sqlite3.connect(path)
    try:
        assert raw.execute("SELECT key, value FROM kv").fetchall() == [("k", '{"a": 1}')]
    finally:
        raw.close()


def test_sqlstore_refuses_kv_file(tmp_path: Path) -> None:
    path = tmp_path / "shared.db"
    with SqliteStore(str(path)) as s:
        s.put("k", b"\x00raw")
    with pytest.raises(sqlite3.DatabaseError, match="value BLOB"):
        sqlstore.open(str(path))
    with SqliteStore(str(path)) as s:
        assert s.get("k") == b"\x00raw"


# ---------------------------------------------------------------------------
# Backend selection
# ---------------------------------------------------------------------------


def test_open_sqlite(tmp_path: Path) -> None:
    s = kv.open(Config(backend="sqlite", path=str(tmp_path / "kv.db")))
    try:
        assert isinstance(s, SqliteStore)
    finally:
        s.close()


def test_open_sqlite_requires_path() -> None:
    with pytest.raises(KvError, match="requires path"):
        kv.open(Config(backend="sqlite"))


def test_open_go_only_backend_says_not_available() -> None:
    with pytest.raises(KvError, match="'badger' is not available in the Python SDK"):
        kv.open(Config(backend="badger", path="x"))


def test_open_unknown_backend_lists_available() -> None:
    with pytest.raises(KvError, match=r"unknown backend 'redis' \(available: .*sqlite"):
        kv.open(Config(backend="redis"))


def test_register_backend(monkeypatch: pytest.MonkeyPatch) -> None:
    monkeypatch.setattr(kv, "_backends", dict(kv._backends))
    sentinel = object()
    kv.register_backend("custom", lambda cfg: sentinel)  # type: ignore[arg-type,return-value]
    assert "custom" in kv.backends()
    assert kv.open(Config(backend="custom")) is sentinel


# ---------------------------------------------------------------------------
# Several processes on one file
# ---------------------------------------------------------------------------

PUT_CHILD = """
import sys, time
from hop_top_kit.kv import SqliteStore
path, tag, n, start = sys.argv[1], sys.argv[2], int(sys.argv[3]), float(sys.argv[4])
s = SqliteStore(path)
while time.time() < start:
    time.sleep(0.001)
for i in range(n):
    s.put(f"{tag}/{i}", tag.encode())
s.close()
"""

CLAIM_CHILD = """
import sys, time
from hop_top_kit.kv import SqliteStore
path, start = sys.argv[1], float(sys.argv[2])
s = SqliteStore(path)
while time.time() < start:
    time.sleep(0.0005)
won = s.put_if_absent_with_ttl("claim", sys.argv[3].encode(), 60)
print("won" if won else "lost", flush=True)
s.close()
"""


def run_children(code: str, args: list[list[str]]) -> list[str]:
    procs = [
        subprocess.Popen(
            [sys.executable, "-c", code, *a],
            stdout=subprocess.PIPE,
            stderr=subprocess.PIPE,
            text=True,
        )
        for a in args
    ]
    outs = []
    for p in procs:
        out, err = p.communicate(timeout=120)
        assert p.returncode == 0, err
        outs.append(out.strip())
    return outs


def test_processes_writing_distinct_keys_lose_nothing(tmp_path: Path) -> None:
    path = str(tmp_path / "kv.db")
    SqliteStore(path).close()
    n, procs = 300, 4
    start = str(time.time() + 1.0)
    run_children(PUT_CHILD, [[path, f"p{i}", str(n), start] for i in range(procs)])
    with SqliteStore(path) as s:
        for i in range(procs):
            keys = s.list(f"p{i}/")
            assert len(keys) == n, f"p{i}: {len(keys)} of {n}"
            assert {s.get(k) for k in keys} == {f"p{i}".encode()}


OPEN_CHILD = """
import os, sys, time
from hop_top_kit import kv
from hop_top_kit.kv import KvError, SqliteStore
path, barrier, ident, via = sys.argv[1:5]
open(os.path.join(barrier, "ready-" + ident), "w").close()
deadline = time.monotonic() + 60
while not os.path.exists(os.path.join(barrier, "go")):
    if time.monotonic() > deadline:
        sys.exit("barrier: timed out")
    time.sleep(0.0005)
try:
    if via == "config":
        kv.open(kv.Config(backend="sqlite", path=path, busy_timeout=1)).close()
    else:
        SqliteStore(path, busy_timeout=1).close()
except KvError as err:
    print(f"failed: {err}", flush=True)
else:
    print("opened", flush=True)
"""


@pytest.mark.parametrize("via", ["store", "config"])
def test_processes_opening_a_new_file_at_once_all_succeed(tmp_path: Path, via: str) -> None:
    # Every opener switches the new file to WAL and creates the table; with a
    # 1 ms busy timeout the losers of that race used to fail. They wait at a
    # file barrier so they all start together. "config" opens through
    # kv.open(Config(busy_timeout=1)), "store" through SqliteStore.
    procs, rounds = 32, 3
    for round_ in range(rounds):
        barrier = tmp_path / f"barrier{round_}"
        barrier.mkdir()
        path = str(tmp_path / f"kv{round_}.db")
        children = [
            subprocess.Popen(
                [sys.executable, "-c", OPEN_CHILD, path, str(barrier), str(i), via],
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


def test_put_if_absent_admits_exactly_one_racing_process(tmp_path: Path) -> None:
    path = str(tmp_path / "kv.db")
    for round_ in range(5):
        with SqliteStore(path) as s:
            s.delete("claim")
        start = str(time.time() + 0.5)
        outs = run_children(CLAIM_CHILD, [[path, start, "a"], [path, start, "b"]])
        assert sorted(outs) == ["lost", "won"], f"round {round_}: {outs}"
        winner = "a" if outs[0] == "won" else "b"
        with SqliteStore(path) as s:
            assert s.get("claim") == winner.encode()
