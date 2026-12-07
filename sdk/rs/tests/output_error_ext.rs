//! `CliResultExt`: adopter errors to `CliError`, classification kept.

#![cfg(feature = "output")]
#![allow(clippy::result_large_err)]

use std::fmt;

use hop_top_kit::output::{
    render_error, CliError, CliResultExt, CODE_CONFLICT, CODE_GENERIC, CODE_NOT_FOUND,
    CODE_RATE_LIMITED, EXIT_RATE_LIMITED, TRANSIENCE_PERMANENT, TRANSIENCE_TRANSIENT,
    TRANSIENCE_UNKNOWN,
};

#[derive(Debug)]
enum AppError {
    Missing(String),
    Busy,
}

impl fmt::Display for AppError {
    fn fmt(&self, f: &mut fmt::Formatter<'_>) -> fmt::Result {
        match self {
            AppError::Missing(n) => write!(f, "{n} is missing"),
            AppError::Busy => f.write_str("busy"),
        }
    }
}

impl std::error::Error for AppError {}

/// An error that carries another one as its source.
#[derive(Debug)]
struct Layered(Box<dyn std::error::Error + Send + Sync>);

impl fmt::Display for Layered {
    fn fmt(&self, f: &mut fmt::Formatter<'_>) -> fmt::Result {
        f.write_str("layer")
    }
}

impl std::error::Error for Layered {
    fn source(&self) -> Option<&(dyn std::error::Error + 'static)> {
        Some(&*self.0)
    }
}

fn plain(e: &CliError) -> String {
    let mut buf = Vec::new();
    render_error(&mut buf, "", e).unwrap();
    String::from_utf8(buf).unwrap()
}

#[test]
fn cli_wrap_adds_message_and_keeps_original_as_cause() {
    let r: Result<(), AppError> = Err(AppError::Missing("cfg".into()));
    let e = r.cli_wrap("loading settings").unwrap_err();
    assert_eq!(e.message, "loading settings");
    assert_eq!(e.cause, "cfg is missing");
    assert_eq!(e.code, CODE_GENERIC);
    assert_eq!(e.exit_code, 1);
    assert_eq!(e.transience, TRANSIENCE_UNKNOWN);
    assert_eq!(
        plain(&e),
        "GENERIC: loading settings\nCause: cfg is missing\n"
    );
}

#[test]
fn cli_wrap_passes_ok_through() {
    let r: Result<u8, AppError> = Ok(7);
    assert_eq!(r.cli_wrap("never").unwrap(), 7);
}

#[test]
fn cli_wrap_with_is_lazy() {
    let mut calls = 0;
    let ok: Result<u8, AppError> = Ok(1);
    assert!(ok
        .cli_wrap_with(|| {
            calls += 1;
            "x".to_string()
        })
        .is_ok());
    assert_eq!(calls, 0);

    let bad: Result<u8, AppError> = Err(AppError::Busy);
    let e = bad
        .cli_wrap_with(|| {
            calls += 1;
            format!("attempt {calls}")
        })
        .unwrap_err();
    assert_eq!(calls, 1);
    assert_eq!(e.message, "attempt 1");
    assert_eq!(e.cause, "busy");
}

#[test]
fn cli_wrap_as_sets_code_exit_and_derived_transience() {
    let r: Result<(), AppError> = Err(AppError::Missing("job".into()));
    let e = r.cli_wrap_as(CODE_NOT_FOUND, 3).unwrap_err();
    assert_eq!(e.code, CODE_NOT_FOUND);
    assert_eq!(e.exit_code, 3);
    assert_eq!(e.transience, TRANSIENCE_PERMANENT);
    assert_eq!(e.message, "job is missing");

    let r: Result<(), AppError> = Err(AppError::Busy);
    let e = r
        .cli_wrap_as(CODE_RATE_LIMITED, EXIT_RATE_LIMITED)
        .unwrap_err();
    assert_eq!(e.transience, TRANSIENCE_TRANSIENT);
}

#[test]
fn source_chain_lands_in_cause() {
    let r: Result<(), Layered> = Err(Layered(Box::new(AppError::Busy)));
    let e = r.cli_wrap("outer").unwrap_err();
    assert_eq!(e.cause, "layer: busy");
}

#[test]
fn wrapping_a_cli_error_keeps_its_classification() {
    let original = CliError::conflict("version moved")
        .with_fix("re-read and retry")
        .with_alternatives(["app get"]);
    let r: Result<(), CliError> = Err(original.clone());
    let e = r.cli_wrap("saving record").unwrap_err();
    assert_eq!(e.code, CODE_CONFLICT);
    assert_eq!(e.exit_code, 4);
    assert_eq!(e.transience, TRANSIENCE_PERMANENT);
    assert_eq!(e.suggested_fix, "re-read and retry");
    assert_eq!(e.alternatives, vec!["app get".to_string()]);
    assert_eq!(e.message, "saving record");
    assert_eq!(e.cause, "CONFLICT: version moved");
}

#[test]
fn a_cli_error_deeper_in_the_chain_is_found() {
    let inner = CliError::rate_limited("slow down");
    let r: Result<(), Layered> = Err(Layered(Box::new(inner)));
    let e = r.cli_wrap("calling api").unwrap_err();
    assert_eq!(e.code, CODE_RATE_LIMITED);
    assert_eq!(e.exit_code, EXIT_RATE_LIMITED);
    assert_eq!(e.transience, TRANSIENCE_TRANSIENT);
    assert_eq!(e.message, "calling api");
}

#[test]
fn cli_wrap_with_no_message_on_cli_error_is_unchanged() {
    let original = CliError::not_found("gone").with_cause("db");
    let r: Result<(), CliError> = Err(original.clone());
    assert_eq!(r.cli_wrap_as(CODE_NOT_FOUND, 3).unwrap_err(), original);
}

#[test]
fn cli_wrap_as_reclassifies_a_cli_error() {
    let r: Result<(), CliError> = Err(CliError::transient("flaky"));
    let e = r.cli_wrap_as(CODE_NOT_FOUND, 3).unwrap_err();
    assert_eq!(e.code, CODE_NOT_FOUND);
    assert_eq!(e.transience, TRANSIENCE_PERMANENT);
    assert_eq!(e.message, "flaky");
}

#[test]
fn chained_wraps_keep_classification_and_stack_causes() {
    let r: Result<(), AppError> = Err(AppError::Busy);
    let e = r
        .cli_wrap_as(CODE_RATE_LIMITED, EXIT_RATE_LIMITED)
        .cli_wrap("step two")
        .unwrap_err();
    assert_eq!(e.code, CODE_RATE_LIMITED);
    assert_eq!(e.message, "step two");
    assert_eq!(e.cause, "RATE_LIMITED: busy");
}

// An adopter's own `From<AppError> for CliError` coexists with the trait:
// the kit adds no blanket `From<E: Error>` that would collide with it.
impl From<AppError> for CliError {
    fn from(e: AppError) -> CliError {
        match e {
            AppError::Missing(_) => CliError::not_found(e.to_string()),
            AppError::Busy => CliError::transient(e.to_string()),
        }
    }
}

#[test]
fn adopter_from_impl_and_trait_coexist() {
    fn run(r: Result<(), AppError>) -> Result<(), CliError> {
        r?;
        Ok(())
    }
    assert_eq!(run(Err(AppError::Busy)).unwrap_err().code, "TRANSIENT");
    let r: Result<(), AppError> = Err(AppError::Busy);
    // The trait does not consult `From`: it classes by what it is told.
    assert_eq!(r.cli_wrap("x").unwrap_err().code, CODE_GENERIC);
}
