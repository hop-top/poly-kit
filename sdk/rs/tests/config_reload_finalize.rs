//! Ports reload_finalize_test.go: `Options::finalize` resolves the
//! config in every load, so reload compares resolved values.
#![cfg(feature = "config")]

mod common_config;

use std::path::{Path, PathBuf};
use std::sync::{Arc, Mutex};

use common_config::{wait_for, Recorder};
use hop_top_kit::config::{
    load, ErrorKind, Field, Map, Options, ReloadFields, ReloadOptions, Reloadable, Value,
};
use serde::{Deserialize, Serialize};

/// `data_dir` and `port` are filled after the merge; both immutable.
#[derive(Debug, Default, Clone, PartialEq, Serialize, Deserialize)]
#[serde(default)]
struct ResolvedCfg {
    data_dir: String,
    port: i64,
    api_key: String,
    level: String,
}

impl ReloadFields for ResolvedCfg {
    fn reload_fields() -> Vec<Field> {
        vec![
            Field::leaf("data_dir"),
            Field::leaf("port"),
            Field::leaf("api_key"),
            Field::leaf("level").reloadable(),
        ]
    }
}

fn resolve(c: &mut ResolvedCfg) -> Result<(), String> {
    if c.level == "bad" {
        return Err("level rejected by finalize".into());
    }
    if c.data_dir.is_empty() {
        c.data_dir = "/resolved/data".into();
    }
    if c.port == 0 {
        c.port = 8080;
    }
    Ok(())
}

fn write(dir: &Path, level: &str) -> PathBuf {
    let p = dir.join("config.yaml");
    std::fs::write(&p, format!("api_key: file-api-key-value\nlevel: {level}\n")).unwrap();
    p
}

fn opts(dir: &Path, level: &str) -> Options {
    Options {
        project_config_path: write(dir, level),
        ..Options::default()
    }
    .finalize_for(resolve)
}

#[test]
fn finalize_runs_after_overrides() {
    let dir = tempfile::tempdir().unwrap();
    let seen = Arc::new(Mutex::new(String::new()));
    let s2 = seen.clone();
    let mut ov = Map::new();
    ov.insert("level".into(), Value::from("warn"));
    let o = Options {
        project_config_path: write(dir.path(), "info"),
        overrides: Some(ov),
        ..Options::default()
    }
    .finalize_for(move |c: &mut ResolvedCfg| {
        *s2.lock().unwrap() = c.level.clone();
        resolve(c)
    });
    let mut cfg = ResolvedCfg::default();
    load(&mut cfg, &o).unwrap();
    assert_eq!(*seen.lock().unwrap(), "warn", "finalize sees overrides");
    assert_eq!(cfg.data_dir, "/resolved/data");
    assert_eq!(cfg.port, 8080);
}

#[test]
fn finalize_error_fails_load() {
    let dir = tempfile::tempdir().unwrap();
    let mut cfg = ResolvedCfg::default();
    let err = load(&mut cfg, &opts(dir.path(), "bad")).unwrap_err();
    assert_eq!(
        err.to_string(),
        "finalize config: level rejected by finalize"
    );
}

#[test]
fn finalized_snapshot_reloads_mutable_change() {
    let dir = tempfile::tempdir().unwrap();
    let o = opts(dir.path(), "info");
    let mut loaded = ResolvedCfg::default();
    load(&mut loaded, &o).unwrap();
    let rec = Arc::new(Recorder::default());
    let r = Reloadable::new(
        loaded,
        o.clone(),
        ReloadOptions::default().publisher(rec.clone()),
    );
    write(dir.path(), "debug");
    r.reload(o)
        .expect("resolved fields must not read as immutable changes");
    let s = r.snapshot();
    assert_eq!(s.level, "debug");
    assert_eq!(s.data_dir, "/resolved/data");
    assert_eq!(s.port, 8080);
    let ev = wait_for(&rec, "kit.config.snapshot.reloaded", 1);
    assert_eq!(ev[0].payload["changed"], serde_json::json!(["level"]));
}

#[test]
fn finalize_error_keeps_snapshot() {
    let dir = tempfile::tempdir().unwrap();
    let o = opts(dir.path(), "info");
    let mut loaded = ResolvedCfg::default();
    load(&mut loaded, &o).unwrap();
    let rec = Arc::new(Recorder::default());
    let r = Reloadable::new(
        loaded,
        o.clone(),
        ReloadOptions::default().publisher(rec.clone()),
    );
    let pre = r.snapshot();
    write(dir.path(), "bad");
    let err = r.reload(o).unwrap_err();
    assert!(!err.is(ErrorKind::ImmutableChanged));
    assert!(err.to_string().contains("finalize config: level rejected"));
    assert!(Arc::ptr_eq(&pre, &r.snapshot()));
    let ev = wait_for(&rec, "kit.config.snapshot.reload_failed", 1);
    assert!(err.is(ErrorKind::Finalize));
    assert_eq!(ev[0].payload["reason"], "finalize_error");
    assert_eq!(ev[0].payload["error"], "config reload: finalize failed");
    assert!(!ev[0].payload.to_string().contains("file-api-key-value"));
}

#[test]
fn finalize_for_mismatched_type_fails_load() {
    let dir = tempfile::tempdir().unwrap();
    let o = Options {
        project_config_path: write(dir.path(), "info"),
        ..Options::default()
    }
    .finalize_for(|_: &mut String| Ok::<(), String>(()));
    let mut cfg = ResolvedCfg::default();
    let err = load(&mut cfg, &o).unwrap_err();
    assert!(err.is(ErrorKind::Finalize));
    assert_eq!(
        err.to_string(),
        "finalize config: FinalizeFor[alloc::string::String] got another type"
    );
}

#[test]
fn finalize_error_event_carries_no_cause_text() {
    for secret in [
        "hunter2SecretPw",
        "pw7Kq9x",
        "postgres://app:s3cr3tPw@db:5432/app",
        "0123456789abcdef0123456789abcdef",
    ] {
        let dir = tempfile::tempdir().unwrap();
        let o = Options {
            project_config_path: write(dir.path(), "info"),
            ..Options::default()
        }
        .finalize_for(move |c: &mut ResolvedCfg| {
            if c.level == "bad" {
                Err(format!("cannot resolve {secret}"))
            } else {
                Ok(())
            }
        });
        let mut loaded = ResolvedCfg::default();
        load(&mut loaded, &o).unwrap();
        let rec = Arc::new(Recorder::default());
        let r = Reloadable::new(
            loaded,
            o.clone(),
            ReloadOptions::default().publisher(rec.clone()),
        );
        write(dir.path(), "bad");
        let err = r.reload(o).unwrap_err();
        assert!(err.to_string().contains(secret));
        let ev = wait_for(&rec, "kit.config.snapshot.reload_failed", 1);
        assert_eq!(ev[0].payload["error"], "config reload: finalize failed");
        let mut p = ev[0].payload.clone();
        p["source_paths"] = serde_json::json!([]);
        let js = p.to_string();
        assert!(!js.contains(secret) && !js.contains(&secret[..7]), "{js}");
    }
}
