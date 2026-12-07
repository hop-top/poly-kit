//! `cli_error_map!`: variants to code and exit class.

#![cfg(feature = "output")]
#![allow(clippy::result_large_err)]

use hop_top_kit::output::{CliError, CODE_NOT_FOUND, CODE_TRANSIENT, EXIT_TRANSIENT};

#[derive(Debug)]
enum StoreError {
    NoSuchKey(String),
    Timeout,
}

impl std::fmt::Display for StoreError {
    fn fmt(&self, f: &mut std::fmt::Formatter<'_>) -> std::fmt::Result {
        match self {
            StoreError::NoSuchKey(k) => write!(f, "no key {k}"),
            StoreError::Timeout => f.write_str("timed out"),
        }
    }
}

impl std::error::Error for StoreError {}

hop_top_kit::cli_error_map! {
    StoreError {
        StoreError::NoSuchKey(_) => (CODE_NOT_FOUND, 3),
        StoreError::Timeout => (CODE_TRANSIENT, EXIT_TRANSIENT),
    }
}

#[test]
fn variants_map_to_code_exit_and_transience() {
    let e: CliError = StoreError::NoSuchKey("a".into()).into();
    assert_eq!((e.code.as_str(), e.exit_code), (CODE_NOT_FOUND, 3));
    assert_eq!(e.transience, "permanent");
    assert_eq!(e.message, "no key a");

    fn run() -> Result<(), CliError> {
        Err(StoreError::Timeout)?
    }
    let e = run().unwrap_err();
    assert_eq!((e.code.as_str(), e.exit_code), (CODE_TRANSIENT, 6));
    assert_eq!(e.transience, "transient");
}
