//! Processes migrating one file at once: every process succeeds and each
//! version runs exactly once. The parent holds the write lock while the
//! children start, then releases it so they all contend together.

#![cfg(all(feature = "sqldb", unix))]

use std::collections::BTreeMap;
use std::path::Path;
use std::process::{Command, Stdio};
use std::thread::sleep;
use std::time::{Duration, Instant};

use hop_top_kit::sqldb::{migrate, open, Options};

const PATH_ENV: &str = "KIT_SQLDB_MIGRATE_PATH";
const BARRIER_ENV: &str = "KIT_SQLDB_MIGRATE_BARRIER";
const ID_ENV: &str = "KIT_SQLDB_MIGRATE_ID";
const PROCS: usize = 12;
const ROUNDS: usize = 6;

fn race_migrations() -> BTreeMap<i64, String> {
    let mut m = BTreeMap::new();
    m.insert(1, "CREATE TABLE ran (v INTEGER)".to_string());
    m.insert(
        2,
        "CREATE TABLE a (id INTEGER); INSERT INTO ran VALUES (2)".to_string(),
    );
    m.insert(
        3,
        "CREATE TABLE b (id INTEGER); INSERT INTO ran VALUES (3)".to_string(),
    );
    m.insert(
        7,
        "CREATE TABLE c (id INTEGER); INSERT INTO ran VALUES (7)".to_string(),
    );
    m
}

/// Child half of `processes_migrating_one_file_each_version_runs_once`; a
/// no-op in a normal run.
#[test]
fn migrate_helper() {
    let (Ok(path), Ok(barrier), Ok(id)) = (
        std::env::var(PATH_ENV),
        std::env::var(BARRIER_ENV),
        std::env::var(ID_ENV),
    ) else {
        return;
    };
    std::fs::write(Path::new(&barrier).join(format!("ready-{id}")), b"").unwrap();
    let db = open(Options::new(&path)).unwrap_or_else(|e| {
        eprintln!("open: {e}");
        std::process::exit(3)
    });
    if let Err(e) = migrate(&db, "schema_versions", &race_migrations()) {
        eprintln!("migrate: {e}");
        std::process::exit(5);
    }
    std::process::exit(0);
}

fn ints(db: &rusqlite::Connection, q: &str) -> Vec<i64> {
    db.prepare(q)
        .unwrap()
        .query_map([], |r| r.get(0))
        .unwrap()
        .map(Result::unwrap)
        .collect()
}

#[test]
fn processes_migrating_one_file_each_version_runs_once() {
    for round in 0..ROUNDS {
        let dir = tempfile::tempdir().unwrap();
        let barrier = dir.path().join("barrier");
        std::fs::create_dir(&barrier).unwrap();
        let path = dir.path().join("db.sqlite");
        let db = open(Options::new(path.to_str().unwrap())).unwrap();
        db.execute_batch("BEGIN IMMEDIATE").unwrap();

        let children: Vec<_> = (0..PROCS)
            .map(|i| {
                Command::new(std::env::current_exe().unwrap())
                    .args([
                        "--exact",
                        "migrate_helper",
                        "--test-threads=1",
                        "--nocapture",
                    ])
                    .env(PATH_ENV, &path)
                    .env(BARRIER_ENV, &barrier)
                    .env(ID_ENV, i.to_string())
                    .stdout(Stdio::piped())
                    .stderr(Stdio::piped())
                    .spawn()
                    .unwrap()
            })
            .collect();

        let deadline = Instant::now() + Duration::from_secs(60);
        while std::fs::read_dir(&barrier).unwrap().count() < PROCS {
            assert!(
                Instant::now() < deadline,
                "round {round}: children did not start"
            );
            sleep(Duration::from_millis(5));
        }
        sleep(Duration::from_millis(200)); // children now block on the lock
        db.execute_batch("COMMIT").unwrap();

        let mut failed = Vec::new();
        for c in children {
            let out = c.wait_with_output().unwrap();
            if !out.status.success() {
                failed.push(String::from_utf8_lossy(&out.stderr).into_owned());
            }
        }
        assert!(
            failed.is_empty(),
            "round {round}: {} of {PROCS} migrators failed; first: {}",
            failed.len(),
            failed[0]
        );
        assert_eq!(
            ints(&db, "SELECT version FROM schema_versions ORDER BY version"),
            vec![1, 2, 3, 7]
        );
        assert_eq!(ints(&db, "SELECT v FROM ran ORDER BY v"), vec![2, 3, 7]);
    }
}
