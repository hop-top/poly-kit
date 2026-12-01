"""Python half of the kv-v1 cross-language gate (``contracts/kv-v1``).

A suite that round-trips within one language passes whatever the key
binding, so the gate crosses the boundary: another port writes a SQLite
file and this one reads it back, and the reverse.

* ``test_harness_write`` / ``test_harness_read`` act on the file named by
  ``KV_CROSSLANG_DB``; ``go/storage/kv/sqlite/crosslang_test.go`` runs them
  as a subprocess under ``make test-parity-kv``. Without the variable they
  skip. ``test_harness_atomic_*`` do the same for counters: the three steps
  alternate between two ports, so each increments and compare-and-swaps
  what the other wrote.
* The rest always run: the corpus round-trip, the storage class of the key
  column and the BINARY collation order, the atomic steps within Python, plus
  replays of ``ttl.json`` and ``atomic.json``.
"""

from __future__ import annotations

import json
import os
import sqlite3
import time
from pathlib import Path
from typing import Any

import pytest

from hop_top_kit.kv import (
    NO_CEILING,
    IntegerOverflowError,
    NotIntegerError,
    SqliteStore,
    encode_int,
)


def contract(name: str) -> dict[str, Any]:
    here = Path(__file__).resolve()
    for parent in here.parents:
        candidate = parent / "contracts" / "kv-v1" / name
        if candidate.is_file():
            data = json.loads(candidate.read_text())
            assert data["version"] == "v1"
            return data
    raise FileNotFoundError(f"contracts/kv-v1/{name}: not found walking up from {here}")


KEYS = contract("keys.json")


def write_corpus(path: str) -> None:
    with SqliteStore(path) as s:
        for case in KEYS["cases"]:
            s.put(bytes.fromhex(case["key_hex"]), bytes.fromhex(case["value_hex"]))


def read_corpus(path: str) -> None:
    with SqliteStore(path) as s:
        for case in KEYS["cases"]:
            got = s.get(bytes.fromhex(case["key_hex"]))
            assert got == bytes.fromhex(case["value_hex"]), (
                f"get {case['name']} ({case['key_hex']}): a storage-class mismatch "
                "reads as a silent miss, not an error"
            )
        # list issues no ORDER BY: compare as sets.
        for scan in KEYS["prefix_scans"]:
            got_keys = {k.hex() for k in s.list(bytes.fromhex(scan["prefix_hex"]))}
            assert got_keys == set(scan["expect_hex"]), f"{scan['name']}: {scan['note']}"
            # The str form of the same prefix finds the same keys.
            prefix = bytes.fromhex(scan["prefix_hex"]).decode("utf-8", "surrogateescape")
            as_str = {k.encode("utf-8", "surrogateescape").hex() for k in s.list(prefix)}
            assert as_str == got_keys, scan["name"]


def key_types(path: str) -> list[str]:
    raw = sqlite3.connect(path)
    try:
        return [r[0] for r in raw.execute("SELECT DISTINCT typeof(key) FROM kv")]
    finally:
        raw.close()


def value_types(path: str) -> list[str]:
    raw = sqlite3.connect(path)
    try:
        return [r[0] for r in raw.execute("SELECT DISTINCT typeof(value) FROM kv")]
    finally:
        raw.close()


# Counters across ports, in three steps the driver alternates between two
# ports: first (one port), second (the other), third (the first again). Each
# port increments a counter the other wrote and compare-and-swaps one with
# the other's bytes as the expectation; a counter bound as TEXT by either
# fails the swap. The Go half is atomicFirst/Second/Third in
# crosslang_test.go.


def atomic_first(path: str) -> None:
    with SqliteStore(path) as s:
        assert s.increment(b"a", 41) == (41, True)
        assert s.increment(b"b", 7) == (7, True)


def atomic_second(path: str) -> None:
    with SqliteStore(path) as s:
        assert s.compare_and_swap(b"a", encode_int(41), encode_int(100)), (
            "the other port's counter must equal its decimal bytes bound as BLOB"
        )
        assert s.increment(b"b", 1) == (8, True)
    assert value_types(path) == ["blob"]


def atomic_third(path: str) -> None:
    with SqliteStore(path) as s:
        assert s.compare_and_swap(b"b", encode_int(8), b"done"), (
            "the other port's counter must equal its decimal bytes bound as BLOB"
        )
        assert s.increment(b"a", 1) == (101, True)
        assert s.get(b"a") == b"101"
    assert value_types(path) == ["blob"]


def driver_db() -> str:
    path = os.environ.get("KV_CROSSLANG_DB", "")
    if not path:
        pytest.skip("KV_CROSSLANG_DB unset: driven by the Go cross-language test")
    return path


def test_harness_read() -> None:
    path = driver_db()
    read_corpus(path)
    assert key_types(path) == ["text"], "keys written by the other port must read back as TEXT"


def test_harness_write() -> None:
    path = driver_db()
    write_corpus(path)
    read_corpus(path)  # fail here rather than in the other port's reader


def test_harness_atomic_first() -> None:
    atomic_first(driver_db())


def test_harness_atomic_second() -> None:
    atomic_second(driver_db())


def test_harness_atomic_third() -> None:
    atomic_third(driver_db())


def test_python_atomic_steps(tmp_path: Path) -> None:
    path = str(tmp_path / "kv.db")
    atomic_first(path)
    atomic_second(path)
    atomic_third(path)


def test_python_writes_python_reads(tmp_path: Path) -> None:
    path = str(tmp_path / "kv.db")
    write_corpus(path)
    read_corpus(path)


def test_key_column_is_text(tmp_path: Path) -> None:
    path = str(tmp_path / "kv.db")
    write_corpus(path)
    assert key_types(path) == ["text"]


def test_binary_collation_order(tmp_path: Path) -> None:
    path = str(tmp_path / "kv.db")
    write_corpus(path)
    raw = sqlite3.connect(path)
    try:
        ordered = [
            bytes(r[0]).hex() for r in raw.execute("SELECT CAST(key AS BLOB) FROM kv ORDER BY key")
        ]
    finally:
        raw.close()
    assert ordered == KEYS["list_order"], "ORDER BY key must be byte-wise (memcmp) order"
    by_bytes = sorted(bytes.fromhex(c["key_hex"]) for c in KEYS["cases"])
    assert [k.hex() for k in by_bytes] == KEYS["list_order"]


@pytest.mark.parametrize("scenario", contract("ttl.json")["scenarios"], ids=lambda s: s["name"])
def test_ttl_corpus(scenario: dict[str, Any], tmp_path: Path) -> None:
    with SqliteStore(str(tmp_path / "kv.db")) as s:
        for i, step in enumerate(scenario["steps"]):
            where = f"{scenario['name']} step {i}"
            key = bytes.fromhex(step.get("key_hex", ""))
            value = step.get("value_hex")
            op = step["op"]
            ttl = step.get("ttl_ms", 0) / 1_000 + step.get("ttl_ns", 0) / 1_000_000_000
            if op == "put_if_absent":
                got = s.put_if_absent_with_ttl(key, bytes.fromhex(value), ttl)
                assert got is step["inserted"], where
            elif op == "put_with_ttl":
                s.put_with_ttl(key, bytes.fromhex(value), ttl)
            elif op == "put":
                s.put(key, bytes.fromhex(value))
            elif op == "sleep_ms":
                time.sleep(step["ms"] / 1000)
            elif op == "get":
                want = None if value is None else bytes.fromhex(value)
                assert s.get(key) == want, where
            else:
                pytest.fail(f"{where}: unknown op {op}")


ATOMIC_ERRORS: dict[str, type[Exception]] = {
    "not_integer": NotIntegerError,
    "overflow": IntegerOverflowError,
}


@pytest.mark.parametrize("scenario", contract("atomic.json")["scenarios"], ids=lambda s: s["name"])
def test_atomic_corpus(scenario: dict[str, Any], tmp_path: Path) -> None:
    # int64 fields are decimal strings in the fixture, so they stay exact.
    with SqliteStore(str(tmp_path / "kv.db")) as s:
        for i, step in enumerate(scenario["steps"]):
            where = f"{scenario['name']} step {i}"
            key = bytes.fromhex(step.get("key_hex", ""))
            value = step.get("value_hex")
            ttl = step.get("ttl_ms", 0) / 1_000 + step.get("ttl_ns", 0) / 1_000_000_000
            op = step["op"]
            if op == "cas":
                expected = step["expected_hex"]
                got = s.compare_and_swap(
                    key,
                    None if expected is None else bytes.fromhex(expected),
                    bytes.fromhex(value),
                    ttl,
                )
                assert got is step["swapped"], where
            elif op == "incr":
                ceiling = NO_CEILING if step.get("ceiling") is None else int(step["ceiling"])
                if "error" in step:
                    with pytest.raises(ATOMIC_ERRORS[step["error"]]):
                        s.increment(key, int(step["delta"]), ceiling, ttl)
                    continue
                got_value, applied = s.increment(key, int(step["delta"]), ceiling, ttl)
                assert (got_value, applied) == (int(step["value"]), step["applied"]), where
            elif op == "put":
                s.put(key, bytes.fromhex(value))
            elif op == "sleep_ms":
                time.sleep(step["ms"] / 1000)
            elif op == "get":
                want = None if value is None else bytes.fromhex(value)
                assert s.get(key) == want, where
            else:
                pytest.fail(f"{where}: unknown op {op}")
