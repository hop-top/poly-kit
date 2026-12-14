//! Ports reload_redact_test.go: reload events carry paths, values only
//! for public fields, and the reload validator.
#![cfg(feature = "config")]

mod common_config;

use std::path::{Path, PathBuf};
use std::sync::atomic::{AtomicUsize, Ordering};
use std::sync::{Arc, Mutex};

use common_config::{wait_for, Recorder};
use hop_top_kit::config::{
    check_reload_fields, load, ErrorKind, Field, Map, Options, ReloadFields, ReloadOptions,
    Reloadable, Value,
};
use serde::{Deserialize, Serialize};
use serde_json::json;

#[derive(Debug, Default, Clone, PartialEq, Serialize, Deserialize)]
#[serde(default)]
struct Limits {
    rate: i64,
}

#[derive(Debug, Default, Clone, PartialEq, Serialize, Deserialize)]
#[serde(default)]
struct Tuning {
    workers: i64,
    token: String,
}

/// Go's secretCfg: only `log_level`, `limits.*` and `tuning.workers`
/// are public.
#[derive(Debug, Default, Clone, PartialEq, Serialize, Deserialize)]
#[serde(default)]
struct SecretCfg {
    region: String,
    db_pass: String,
    api_key: String,
    log_level: String,
    limits: Limits,
    tuning: Tuning,
}

impl ReloadFields for SecretCfg {
    fn reload_fields() -> Vec<Field> {
        vec![
            Field::leaf("region"),
            Field::leaf("db_pass"),
            Field::leaf("api_key").reloadable(),
            Field::leaf("log_level").reloadable().public(),
            Field::nested("limits", vec![Field::leaf("rate")])
                .reloadable()
                .public(),
            Field::nested(
                "tuning",
                vec![Field::leaf("workers").public(), Field::leaf("token")],
            )
            .reloadable(),
        ]
    }
}

fn base() -> SecretCfg {
    SecretCfg {
        region: "eu-west".into(),
        db_pass: "old-db-pass-value".into(),
        api_key: "old-api-key-value".into(),
        log_level: "info".into(),
        limits: Limits { rate: 10 },
        tuning: Tuning {
            workers: 2,
            token: "old-tuning-token".into(),
        },
    }
}

fn write(dir: &Path, c: &SecretCfg) -> PathBuf {
    let p = dir.join("config.yaml");
    std::fs::write(
        &p,
        format!(
            "region: {}\ndb_pass: {}\napi_key: {}\nlog_level: {}\nlimits:\n  rate: {}\n\
             tuning:\n  workers: {}\n  token: {}\n",
            c.region,
            c.db_pass,
            c.api_key,
            c.log_level,
            c.limits.rate,
            c.tuning.workers,
            c.tuning.token
        ),
    )
    .unwrap();
    p
}

struct Fixture {
    dir: tempfile::TempDir,
    opts: Options,
    rec: Arc<Recorder>,
}

fn fixture(c: &SecretCfg) -> (Fixture, SecretCfg) {
    let dir = tempfile::tempdir().unwrap();
    let opts = Options {
        project_config_path: write(dir.path(), c),
        ..Options::default()
    };
    let mut loaded = SecretCfg::default();
    load(&mut loaded, &opts).unwrap();
    (
        Fixture {
            dir,
            opts,
            rec: Arc::new(Recorder::default()),
        },
        loaded,
    )
}

fn reloadable(f: &Fixture, loaded: SecretCfg) -> Reloadable<SecretCfg> {
    Reloadable::new(
        loaded,
        f.opts.clone(),
        ReloadOptions::default().publisher(f.rec.clone()),
    )
}

#[test]
fn secret_cfg_fields_match_serde() {
    check_reload_fields::<SecretCfg>().unwrap();
}

#[test]
fn reloaded_event_omits_values_by_default() {
    let (f, loaded) = fixture(&base());
    let r = reloadable(&f, loaded);
    let mut up = base();
    up.api_key = "new-api-key-value".into();
    up.log_level = "debug".into();
    up.limits.rate = 20;
    up.tuning = Tuning {
        workers: 4,
        token: "new-tuning-token".into(),
    };
    write(f.dir.path(), &up);
    r.reload(f.opts.clone()).unwrap();

    let ev = wait_for(&f.rec, "kit.config.snapshot.reloaded", 1);
    let p = &ev[0].payload;
    assert_eq!(
        p["changed"],
        json!([
            "api_key",
            "limits.rate",
            "log_level",
            "tuning.token",
            "tuning.workers"
        ])
    );
    assert_eq!(
        p["values"],
        json!({
            "limits.rate": {"from": 10, "to": 20},
            "log_level": {"from": "info", "to": "debug"},
            "tuning.workers": {"from": 2, "to": 4},
        })
    );
    assert!(p.get("mutable_diff").is_none());
    let js = p.to_string();
    for v in [
        "old-api-key-value",
        "new-api-key-value",
        "old-tuning-token",
        "new-tuning-token",
    ] {
        assert!(!js.contains(v), "{v} leaked: {js}");
    }
}

#[test]
fn no_op_reload_reports_empty_changed() {
    let (f, loaded) = fixture(&base());
    let r = reloadable(&f, loaded);
    r.reload(f.opts.clone()).unwrap();
    let ev = wait_for(&f.rec, "kit.config.snapshot.reloaded", 1);
    assert_eq!(ev[0].payload["changed"], json!([]));
    assert!(ev[0].payload.get("values").is_none());
}

#[test]
fn veto_event_carries_paths_not_values() {
    let (f, loaded) = fixture(&base());
    let r = reloadable(&f, loaded);
    let mut up = base();
    up.db_pass = "new-db-pass-value".into();
    up.api_key = "new-api-key-value".into();
    up.log_level = "debug".into();
    write(f.dir.path(), &up);

    let err = r.reload(f.opts.clone()).unwrap_err();
    assert!(err.is(ErrorKind::ImmutableChanged));
    assert_eq!(err.immutable_paths(), ["db_pass"]);
    for v in [
        "old-db-pass-value",
        "new-db-pass-value",
        "new-api-key-value",
    ] {
        assert!(!err.to_string().contains(v));
    }

    let ev = wait_for(&f.rec, "kit.config.snapshot.reload_failed", 1);
    let p = &ev[0].payload;
    assert_eq!(p["reason"], "immutable_changed");
    assert_eq!(p["offending"], json!(["db_pass"]));
    let js = p.to_string();
    for v in [
        "old-db-pass-value",
        "new-db-pass-value",
        "old-api-key-value",
        "new-api-key-value",
        "\"info\"",
        "\"debug\"",
    ] {
        assert!(!js.contains(v), "{v} leaked: {js}");
    }
}

#[test]
fn validate_rejects_candidate() {
    let (f, loaded) = fixture(&base());
    let seen = Arc::new(Mutex::new(String::new()));
    let s2 = seen.clone();
    let r = reloadable(&f, loaded)
        .with_validate(move |c: &SecretCfg| {
            *s2.lock().unwrap() = c.log_level.clone();
            if c.log_level == "bogus" {
                Err("log_level not allowed")
            } else {
                Ok(())
            }
        })
        .unwrap();
    let pre = r.snapshot();
    let mut up = base();
    up.log_level = "bogus".into();
    up.api_key = "new-api-key-value".into();
    write(f.dir.path(), &up);
    let mut new_opts = f.opts.clone();
    new_opts.extra_config_paths = vec![f.dir.path().join("config.yaml")];

    let err = r.reload(new_opts).unwrap_err();
    assert!(err.is(ErrorKind::Validation));
    assert_eq!(
        err.to_string(),
        "config reload: validate: log_level not allowed"
    );
    assert_eq!(
        *seen.lock().unwrap(),
        "bogus",
        "validator sees the candidate"
    );
    assert!(Arc::ptr_eq(&pre, &r.snapshot()), "old snapshot stays");
    assert!(
        r.options().extra_config_paths.is_empty(),
        "old options stay"
    );

    let ev = wait_for(&f.rec, "kit.config.snapshot.reload_failed", 1);
    let p = &ev[0].payload;
    assert_eq!(p["reason"], "validation_error");
    assert!(p.get("offending").is_none());
    assert_eq!(p["error"], "config reload: validation failed");
    let js = p.to_string();
    assert!(!js.contains("new-api-key-value") && !js.contains("old-api-key-value"));
    assert!(f
        .rec
        .0
        .lock()
        .unwrap()
        .iter()
        .all(|e| e.topic != "kit.config.snapshot.reloaded"));
}

#[test]
fn validate_accepts_candidate() {
    let (f, loaded) = fixture(&base());
    let calls = Arc::new(AtomicUsize::new(0));
    let c2 = calls.clone();
    let r = reloadable(&f, loaded)
        .with_validate(move |_: &SecretCfg| {
            c2.fetch_add(1, Ordering::SeqCst);
            Ok::<(), String>(())
        })
        .unwrap();
    let mut up = base();
    up.log_level = "debug".into();
    write(f.dir.path(), &up);
    r.reload(f.opts.clone()).unwrap();
    assert_eq!(r.snapshot().log_level, "debug");
    assert_eq!(
        calls.load(Ordering::SeqCst),
        2,
        "initial snapshot, then the candidate"
    );
}

#[test]
fn validate_runs_before_immutable_compare() {
    let (f, loaded) = fixture(&base());
    let calls = Arc::new(AtomicUsize::new(0));
    let c2 = calls.clone();
    let r = reloadable(&f, loaded)
        .with_validate(move |c: &SecretCfg| {
            c2.fetch_add(1, Ordering::SeqCst);
            if c.log_level == "bogus" {
                Err("region rejected")
            } else {
                Ok(())
            }
        })
        .unwrap();
    let mut up = base();
    up.region = "us-east".into();
    write(f.dir.path(), &up);
    let err = r.reload(f.opts.clone()).unwrap_err();
    assert!(err.is(ErrorKind::ImmutableChanged));
    assert_eq!(
        calls.load(Ordering::SeqCst),
        2,
        "initial snapshot, then the candidate before the veto"
    );

    up.log_level = "bogus".into();
    write(f.dir.path(), &up);
    let err = r.reload(f.opts.clone()).unwrap_err();
    assert!(
        err.is(ErrorKind::Validation),
        "validation error wins over the immutable veto: {err}"
    );
}

/// Go's portCfg: a string at `port` fails to decode, and the decoder's
/// error quotes (part of) the value.
#[derive(Debug, Default, Clone, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct PortCfg {
    pub port: i64,
    pub level: String,
}

impl ReloadFields for PortCfg {
    fn reload_fields() -> Vec<Field> {
        vec![Field::leaf("port"), Field::leaf("level").reloadable()]
    }
}

/// Config values no redaction pattern would catch.
pub const NO_VALUE_SECRETS: [&str; 4] = [
    "hunter2SecretPw",
    "pw7Kq9x",
    "postgres://app:s3cr3tPw@db:5432/app",
    "0123456789abcdef0123456789abcdef",
];

/// Fails when the failure event shows `secret`, or the first characters
/// a decoder keeps of a long value.
pub fn assert_no_secret(payload: &serde_json::Value, secret: &str) {
    let mut p = payload.clone();
    p["source_paths"] = json!([]); // temp paths are not config values
    let js = p.to_string();
    assert!(!js.contains(secret), "{secret} leaked: {js}");
    if secret.len() > 7 {
        assert!(!js.contains(&secret[..7]), "{secret} prefix leaked: {js}");
    }
}

fn port_reloadable(opts: &Options) -> (Reloadable<PortCfg>, Arc<Recorder>) {
    let mut loaded = PortCfg::default();
    load(&mut loaded, opts).unwrap();
    let rec = Arc::new(Recorder::default());
    let r = Reloadable::new(
        loaded,
        opts.clone(),
        ReloadOptions::default().publisher(rec.clone()),
    );
    (r, rec)
}

#[test]
fn failure_events_carry_no_cause_text() {
    for secret in NO_VALUE_SECRETS {
        // Via a file.
        let dir = tempfile::tempdir().unwrap();
        let path = dir.path().join("config.yaml");
        std::fs::write(&path, "port: 1\nlevel: info\n").unwrap();
        let opts = Options {
            project_config_path: path.clone(),
            ..Options::default()
        };
        let (r, rec) = port_reloadable(&opts);
        std::fs::write(&path, format!("port: {secret}\n")).unwrap();
        r.reload(opts.clone()).unwrap_err();
        let ev = wait_for(&rec, "kit.config.snapshot.reload_failed", 1);
        assert_eq!(ev[0].payload["reason"], "load_error");
        assert_eq!(ev[0].payload["error"], "config reload: load failed");
        assert_no_secret(&ev[0].payload, secret);

        // Via a -c override.
        std::fs::write(&path, "port: 1\n").unwrap();
        let (r, rec) = port_reloadable(&opts);
        let mut ov = Map::new();
        ov.insert("port".into(), Value::from(secret));
        let bad = Options {
            overrides: Some(ov),
            ..opts.clone()
        };
        r.reload(bad).unwrap_err();
        let ev = wait_for(&rec, "kit.config.snapshot.reload_failed", 1);
        assert_eq!(ev[0].payload["error"], "config reload: load failed");
        assert_no_secret(&ev[0].payload, secret);

        // Via a validator message.
        std::fs::write(&path, "level: info\n").unwrap();
        let (r, rec) = port_reloadable(&opts);
        let r = r
            .with_validate(move |c: &PortCfg| {
                if c.level == "bad" {
                    Err(format!("rejected {secret}"))
                } else {
                    Ok(())
                }
            })
            .unwrap();
        std::fs::write(&path, "level: bad\n").unwrap();
        let err = r.reload(opts.clone()).unwrap_err();
        assert!(
            err.to_string().contains(secret),
            "the returned error keeps its text"
        );
        let ev = wait_for(&rec, "kit.config.snapshot.reload_failed", 1);
        assert_eq!(ev[0].payload["error"], "config reload: validation failed");
        assert_no_secret(&ev[0].payload, secret);
    }
}

#[test]
fn with_validate_checks_initial_snapshot() {
    let (f, loaded) = fixture(&base());
    let err = reloadable(&f, loaded)
        .with_validate(|_: &SecretCfg| Err("initial rejected"))
        .err()
        .expect("initial snapshot is validated");
    assert!(err.is(ErrorKind::Validation));
    assert_eq!(
        err.to_string(),
        "config: validate initial snapshot: initial rejected"
    );
}

#[derive(Debug, Default, Clone, PartialEq, Serialize, Deserialize)]
#[serde(default)]
struct Hidden {
    token: String,
    shown: String,
}

#[derive(Debug, Default, Clone, PartialEq, Serialize, Deserialize)]
#[serde(default)]
struct PublicBranch {
    level: String,
    secret: String,
    hidden: Hidden,
}

#[derive(Debug, Default, Clone, PartialEq, Serialize, Deserialize)]
#[serde(default)]
struct Frozen {
    region: String,
    level: String,
}

/// Go's privacyCfg.
#[derive(Debug, Default, Clone, PartialEq, Serialize, Deserialize)]
#[serde(default)]
struct PrivacyCfg {
    public: PublicBranch,
    frozen: Frozen,
}

impl ReloadFields for PrivacyCfg {
    fn reload_fields() -> Vec<Field> {
        vec![
            Field::nested(
                "public",
                vec![
                    Field::leaf("level"),
                    Field::leaf("secret").private(),
                    Field::nested(
                        "hidden",
                        vec![Field::leaf("token"), Field::leaf("shown").public()],
                    )
                    .private(),
                ],
            )
            .reloadable()
            .public(),
            Field::nested(
                "frozen",
                vec![Field::leaf("region"), Field::leaf("level").reloadable()],
            )
            .public(),
        ]
    }
}

fn write_privacy(path: &Path, v: &str) {
    std::fs::write(
        path,
        format!(
            "public:\n  level: l{v}\n  secret: s{v}\n  hidden:\n    token: t{v}\n    shown: w{v}\n\
             frozen:\n  region: eu\n  level: f{v}\n"
        ),
    )
    .unwrap();
}

#[test]
fn private_opts_out_under_public_branch() {
    check_reload_fields::<PrivacyCfg>().unwrap();
    let dir = tempfile::tempdir().unwrap();
    let path = dir.path().join("config.yaml");
    write_privacy(&path, "1");
    let opts = Options {
        project_config_path: path.clone(),
        ..Options::default()
    };
    let mut loaded = PrivacyCfg::default();
    load(&mut loaded, &opts).unwrap();
    let rec = Arc::new(Recorder::default());
    let r = Reloadable::new(
        loaded,
        opts.clone(),
        ReloadOptions::default().publisher(rec.clone()),
    );
    write_privacy(&path, "2");
    r.reload(opts).unwrap();
    let ev = wait_for(&rec, "kit.config.snapshot.reloaded", 1);
    assert_eq!(
        ev[0].payload["changed"],
        json!([
            "frozen.level",
            "public.hidden.shown",
            "public.hidden.token",
            "public.level",
            "public.secret"
        ])
    );
    assert_eq!(
        ev[0].payload["values"],
        json!({
            "frozen.level": {"from": "f1", "to": "f2"},
            "public.hidden.shown": {"from": "w1", "to": "w2"},
            "public.level": {"from": "l1", "to": "l2"},
        })
    );
}
