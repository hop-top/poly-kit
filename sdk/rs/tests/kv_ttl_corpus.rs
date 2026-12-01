//! Replays `contracts/kv-v1/ttl.json`, the put-if-absent-with-TTL
//! sequences and the zero-ttl puts the Go memory, sqlite and badger
//! backends and the Python `SqliteStore` replay too.
#![cfg(feature = "kv")]

use std::fs;
use std::path::Path;
use std::thread::sleep;
use std::time::Duration;

use hop_top_kit::kv::{SqliteStore, Store, TtlInserter, TtlStore};
use serde_json::Value;

fn unhex(s: &str) -> Vec<u8> {
    assert!(s.len().is_multiple_of(2), "odd-length hex: {s:?}");
    (0..s.len())
        .step_by(2)
        .map(|i| u8::from_str_radix(&s[i..i + 2], 16).expect("hex digit"))
        .collect()
}

fn corpus() -> Value {
    let mut dir: &Path = Path::new(env!("CARGO_MANIFEST_DIR"));
    for _ in 0..10 {
        let p = dir.join("contracts/kv-v1/ttl.json");
        if p.exists() {
            let v: Value = serde_json::from_str(&fs::read_to_string(p).unwrap()).unwrap();
            assert_eq!(v["version"], "v1");
            return v;
        }
        dir = dir.parent().expect("contracts/kv-v1/ttl.json not found");
    }
    panic!("contracts/kv-v1/ttl.json not found");
}

/// Whether a step carries a negative ttl (`ttl_ms` or `ttl_ns` below 0).
fn negative_ttl(st: &Value) -> bool {
    ["ttl_ms", "ttl_ns"]
        .iter()
        .any(|f| st[f].as_i64().is_some_and(|n| n < 0))
}

/// The step's ttl: `ttl_ms` plus `ttl_ns`, both non-negative here.
fn ttl(st: &Value) -> Duration {
    Duration::from_millis(st["ttl_ms"].as_u64().unwrap())
        + Duration::from_nanos(st["ttl_ns"].as_u64().unwrap_or(0))
}

fn replay(mut open: impl FnMut() -> SqliteStore) {
    let c = corpus();
    let scenarios = c["scenarios"].as_array().unwrap();
    assert!(!scenarios.is_empty());
    let mut replayed = 0;
    for sc in scenarios {
        let name = sc["name"].as_str().unwrap();
        let steps = sc["steps"].as_array().unwrap();
        // The ttl here is a std::time::Duration, which cannot be negative:
        // no caller of this API can pass the ttl such a scenario pins, so
        // it is skipped whole (its zero-ttl twin still runs).
        if steps.iter().any(negative_ttl) {
            continue;
        }
        replayed += 1;
        let store = open();
        for (i, st) in steps.iter().enumerate() {
            let key = st["key_hex"].as_str().map(unhex).unwrap_or_default();
            let val = st["value_hex"].as_str().map(unhex);
            match st["op"].as_str().unwrap() {
                "put_if_absent" => {
                    let got = store
                        .put_if_absent_with_ttl(&key, &val.unwrap(), ttl(st))
                        .unwrap();
                    assert_eq!(got, st["inserted"].as_bool().unwrap(), "{name} step {i}");
                }
                "put_with_ttl" => store.put_with_ttl(&key, &val.unwrap(), ttl(st)).unwrap(),
                "put" => store.put(&key, &val.unwrap()).unwrap(),
                "sleep_ms" => sleep(Duration::from_millis(st["ms"].as_u64().unwrap())),
                "get" => assert_eq!(store.get(&key).unwrap(), val, "{name} step {i}"),
                op => panic!("{name} step {i}: unknown op {op}"),
            }
        }
    }
    assert!(replayed > 0, "every scenario skipped");
}

#[test]
fn ttl_corpus_file_store() {
    let dir = tempfile::tempdir().unwrap();
    let mut n = 0;
    replay(|| {
        n += 1;
        SqliteStore::new(dir.path().join(format!("{n}.db")).to_str().unwrap()).unwrap()
    });
}
