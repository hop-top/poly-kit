"""Tests for the kv atomic operations: compare-and-swap and bounded increment.

The behaviour every port shares is replayed from ``contracts/kv-v1/atomic.json``
in ``test_kv_crosslang.py``; this file covers the Python surface, the SQLite
transaction handling and the races between processes sharing one file.
"""

from __future__ import annotations

import sqlite3
import subprocess
import sys
import time
from datetime import timedelta
from pathlib import Path
from typing import Any

import pytest

from hop_top_kit import kv
from hop_top_kit.kv import (
    NO_CEILING,
    IntegerOverflowError,
    KvError,
    NotIntegerError,
    SqliteStore,
    add_int,
    decode_int,
    encode_int,
)

INT64_MAX = (1 << 63) - 1
INT64_MIN = -(1 << 63)


@pytest.fixture
def store(tmp_path: Path):
    s = SqliteStore(str(tmp_path / "kv.db"))
    yield s
    s.close()


# ---------------------------------------------------------------------------
# Integer encoding
# ---------------------------------------------------------------------------


def test_encode_int() -> None:
    assert encode_int(0) == b"0"
    assert encode_int(-7) == b"-7"
    assert encode_int(INT64_MAX) == b"9223372036854775807"
    assert encode_int(INT64_MIN) == b"-9223372036854775808"
    with pytest.raises(ValueError):
        encode_int(INT64_MAX + 1)
    with pytest.raises(TypeError):
        encode_int(True)
    with pytest.raises(TypeError):
        encode_int("1")  # type: ignore[arg-type]


@pytest.mark.parametrize(
    "raw", [b"0", b"42", b"-7", b"9223372036854775807", b"-9223372036854775808"]
)
def test_decode_int_round_trips(raw: bytes) -> None:
    assert encode_int(decode_int(raw)) == raw


@pytest.mark.parametrize(
    "raw",
    [
        b"",
        b"-",
        b"-0",
        b"+1",
        b"007",
        b" 1",
        b"1 ",
        b"1_000",
        b"1.5",
        b"0x10",
        b"9223372036854775808",
        b"-9223372036854775809",
        "\u0661".encode(),  # a non-ASCII digit int() would accept
        b"1" * 4400,
    ],
)
def test_decode_int_refuses_non_canonical(raw: bytes) -> None:
    with pytest.raises(NotIntegerError):
        decode_int(raw)


def test_add_int() -> None:
    assert add_int(5, 3, NO_CEILING) == (8, True)
    assert add_int(8, 3, 10) == (8, False)
    assert add_int(8, 2, 10) == (10, True)
    assert add_int(15, -2, 10) == (13, True)
    assert add_int(15, 0, 10) == (15, True)
    with pytest.raises(IntegerOverflowError):
        add_int(INT64_MAX, 1, 10)  # overflow is checked before the ceiling
    with pytest.raises(IntegerOverflowError):
        add_int(INT64_MIN, -1, NO_CEILING)


def test_errors_are_kv_errors() -> None:
    assert issubclass(NotIntegerError, KvError)
    assert issubclass(IntegerOverflowError, KvError)
    assert NO_CEILING == INT64_MAX


# ---------------------------------------------------------------------------
# SqliteStore
# ---------------------------------------------------------------------------


def test_satisfies_atomic_protocols(store: SqliteStore) -> None:
    assert isinstance(store, kv.CompareAndSwapper)
    assert isinstance(store, kv.Incrementer)


def test_protocols_check_their_method() -> None:
    class OnlyTTL:
        def put(self, key: Any, value: Any) -> None: ...
        def get(self, key: Any) -> None: ...
        def delete(self, key: Any) -> None: ...
        def list(self, prefix: Any = "") -> list[str]:
            return []

        def close(self) -> None: ...
        def put_with_ttl(self, key: Any, value: Any, ttl: Any) -> None: ...

    assert isinstance(OnlyTTL(), kv.TTLStore)
    assert not isinstance(OnlyTTL(), kv.CompareAndSwapper)
    assert not isinstance(OnlyTTL(), kv.Incrementer)


def column_types(path: Path, key: str) -> tuple[str, bytes]:
    raw = sqlite3.connect(path)
    try:
        return raw.execute(
            "SELECT typeof(value), CAST(value AS BLOB) FROM kv WHERE key = ?", (key,)
        ).fetchone()
    finally:
        raw.close()


def test_increment_stores_blob(store: SqliteStore, tmp_path: Path) -> None:
    # A TEXT counter would never equal a compare-and-swap expectation, which
    # binds as BLOB in every port.
    store.increment("n", 42)
    assert column_types(tmp_path / "kv.db", "n") == ("blob", b"42")
    store.compare_and_swap("c", None, b"7")
    assert column_types(tmp_path / "kv.db", "c") == ("blob", b"7")


def test_str_and_bytes_keys_are_one_counter(store: SqliteStore) -> None:
    assert store.increment("café", 1) == (1, True)
    assert store.increment("café".encode(), 1) == (2, True)
    assert store.compare_and_swap(b"caf\xc3\xa9", b"2", b"3")
    assert store.get("café") == b"3"


def test_ttl_forms(store: SqliteStore) -> None:
    assert store.compare_and_swap("a", None, b"1", timedelta(milliseconds=1))
    assert store.increment("b", 1, ttl=0.001) == (1, True)
    assert store.compare_and_swap("c", None, b"1", timedelta(seconds=-1))  # no expiry
    assert store.increment("d", 1, ttl=0) == (1, True)  # no expiry
    time.sleep(0.05)
    assert store.get("a") is None
    assert store.get("b") is None
    assert store.get("c") == b"1"
    assert store.get("d") == b"1"


def test_increment_checks_arguments_before_writing(store: SqliteStore) -> None:
    with pytest.raises(TypeError):
        store.increment("n", 1.5)  # type: ignore[arg-type]
    with pytest.raises(TypeError):
        store.increment("n", True)
    with pytest.raises(ValueError):
        store.increment("n", INT64_MAX + 1)
    with pytest.raises(ValueError):
        store.increment("n", 1, INT64_MIN - 1)
    with pytest.raises(TypeError):
        store.increment("n", 1, ttl="1s")  # type: ignore[arg-type]
    with pytest.raises(TypeError):
        store.compare_and_swap("n", "old", b"new")  # type: ignore[arg-type]
    assert store.get("n") is None


def test_errors_change_nothing(store: SqliteStore) -> None:
    store.put("n", b"abc")
    with pytest.raises(NotIntegerError):
        store.increment("n", 1)
    assert store.get("n") == b"abc"
    store.put("m", encode_int(INT64_MAX))
    with pytest.raises(IntegerOverflowError):
        store.increment("m", 1, 10)
    assert store.get("m") == encode_int(INT64_MAX)


@pytest.fixture
def other(tmp_path: Path):
    """A second connection to the store's file, with a short busy timeout:
    it fails fast if the store left its write lock held."""
    conn = sqlite3.connect(tmp_path / "kv.db", timeout=0.2, isolation_level=None)
    yield conn
    conn.close()


def other_writes(other: sqlite3.Connection, step: str) -> None:
    try:
        other.execute("INSERT OR REPLACE INTO kv (key, value) VALUES ('other', x'31')")
    except sqlite3.OperationalError as err:
        pytest.fail(f"after {step}: write lock still held ({err})")


def test_increment_failures_release_write_lock(
    store: SqliteStore, other: sqlite3.Connection
) -> None:
    store.put("n", b"abc")
    with pytest.raises(NotIntegerError):
        store.increment("n", 1)
    other_writes(other, "not an integer")

    store.put("m", encode_int(1 << 62))
    with pytest.raises(IntegerOverflowError):
        store.increment("m", 1 << 62)
    other_writes(other, "overflow")

    assert store.increment("x", 5, 1) == (0, False)
    other_writes(other, "refusal")
    assert store.get("x") is None

    other.execute(
        "CREATE TRIGGER boom BEFORE INSERT ON kv WHEN NEW.key = 'boom' "
        "BEGIN SELECT RAISE(ABORT, 'refused by trigger'); END"
    )
    with pytest.raises(KvError, match="refused by trigger"):
        store.increment("boom", 1)
    other_writes(other, "a failed statement")

    assert store.increment("x", 1, 1) == (1, True)
    other_writes(other, "success")
    assert not store._conn.in_transaction


def test_increment_exception_mid_transaction_releases_write_lock(
    store: SqliteStore, other: sqlite3.Connection, monkeypatch: pytest.MonkeyPatch
) -> None:
    class Interrupted(BaseException):
        pass

    def interrupted(*_args: object) -> tuple[int, bool]:
        raise Interrupted

    monkeypatch.setattr(kv, "add_int", interrupted)
    with pytest.raises(Interrupted):
        store.increment("n", 1)
    other_writes(other, "an exception")
    monkeypatch.undo()
    assert store.increment("n", 1) == (1, True)


class FailingRollback:
    """Wraps a connection so ROLLBACK and one INSERT fail: the transaction
    stays open after the rollback attempt."""

    def __init__(self, conn: sqlite3.Connection) -> None:
        self.conn = conn

    def execute(self, sql: str, *args: Any) -> Any:
        if sql == "ROLLBACK" or sql.startswith("INSERT OR REPLACE"):
            raise sqlite3.OperationalError(f"injected: {sql.split()[0]}")
        return self.conn.execute(sql, *args)

    def __getattr__(self, name: str) -> Any:
        return getattr(self.conn, name)


def test_failed_rollback_discards_the_connection(
    store: SqliteStore, other: sqlite3.Connection
) -> None:
    real = store._conn
    store._conn = FailingRollback(real)  # type: ignore[assignment]
    with pytest.raises(KvError, match="injected: INSERT"):
        store.increment("n", 1)
    other_writes(other, "a failed rollback")
    assert store._conn is not real
    assert store.increment("n", 1) == (1, True)


# ---------------------------------------------------------------------------
# Several processes on one file
# ---------------------------------------------------------------------------

# Each helper waits at a file barrier so they start together, runs its
# operation, and prints how many it had accepted.
HELPER = """
import os, sys, time
from hop_top_kit.kv import NO_CEILING, SqliteStore
path, barrier, ident, mode, each = sys.argv[1:6]
s = SqliteStore(path)
open(os.path.join(barrier, "ready-" + ident), "w").close()
deadline = time.monotonic() + 60
while not os.path.exists(os.path.join(barrier, "go")):
    if time.monotonic() > deadline:
        sys.exit("barrier: timed out")
    time.sleep(0.001)
accepted = 0
for _ in range(int(each)):
    if mode == "incr":
        _, ok = s.increment("counter", 1, NO_CEILING)
    elif mode == "bounded":
        value, ok = s.increment("budget", 1, 150)
        if value > 150:
            sys.exit(f"budget {value} passed its ceiling")
    elif mode == "cas":
        ok = s.compare_and_swap("slot", b"start", ("won-" + ident).encode())
    else:
        sys.exit("unknown mode " + mode)
    accepted += ok
s.close()
print(accepted, flush=True)
"""


def run_helpers(path: str, barrier: Path, mode: str, procs: int, each: int) -> int:
    barrier.mkdir()
    children = [
        subprocess.Popen(
            [sys.executable, "-c", HELPER, path, str(barrier), str(i), mode, str(each)],
            stdout=subprocess.PIPE,
            stderr=subprocess.PIPE,
            text=True,
        )
        for i in range(procs)
    ]
    deadline = time.monotonic() + 60
    while len(list(barrier.glob("ready-*"))) < procs:
        assert time.monotonic() < deadline, "helpers never reached the barrier"
        assert all(c.poll() is None for c in children), "a helper exited early"
        time.sleep(0.005)
    (barrier / "go").touch()
    total = 0
    for i, child in enumerate(children):
        out, err = child.communicate(timeout=240)
        assert child.returncode == 0, f"helper {i}: {err}"
        total += int(out.strip())
    return total


def shared_store(tmp_path: Path) -> str:
    # The schema and the WAL switch exist before the helpers race.
    path = str(tmp_path / "shared.db")
    SqliteStore(path).close()
    return path


def test_processes_incrementing_lose_nothing(tmp_path: Path) -> None:
    procs, each = 4, 250
    path = shared_store(tmp_path)
    accepted = run_helpers(path, tmp_path / "barrier", "incr", procs, each)
    assert accepted == procs * each
    with SqliteStore(path) as s:
        assert s.get("counter") == encode_int(procs * each), "increments lost across processes"


def test_bounded_increment_race_accepts_exactly_the_ceiling(tmp_path: Path) -> None:
    procs, each, ceiling = 4, 100, 150
    path = shared_store(tmp_path)
    accepted = run_helpers(path, tmp_path / "barrier", "bounded", procs, each)
    assert accepted == ceiling
    with SqliteStore(path) as s:
        assert s.get("budget") == encode_int(ceiling), "budget passed its ceiling"


def test_compare_and_swap_race_has_one_winner(tmp_path: Path) -> None:
    procs = 8
    path = shared_store(tmp_path)
    with SqliteStore(path) as s:
        s.put("slot", b"start")
    wins = run_helpers(path, tmp_path / "barrier", "cas", procs, 1)
    assert wins == 1, "swaps won from one expectation"
    with SqliteStore(path) as s:
        assert (s.get("slot") or b"").startswith(b"won-")
