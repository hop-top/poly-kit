//! Typed flag and positional access on `Invocation`: methods over the
//! string storage, usage-class errors naming the flag or index.

#![cfg(feature = "cli")]
#![allow(clippy::result_large_err)]

use std::sync::{Arc, Mutex};

use hop_top_kit::cli::{ArgSpec, CommandSpec, Config, FlagSpec, Invocation, Root};
use hop_top_kit::output::CliError;

type Outcome = Arc<Mutex<Option<Result<String, CliError>>>>;

/// Runs `go <args>` and returns what `probe` computed from the
/// invocation, plus the exit code.
fn run<F>(args: &[&str], probe: F) -> (i32, Result<String, CliError>)
where
    F: Fn(&Invocation) -> Result<String, CliError> + Send + Sync + 'static,
{
    let outcome: Outcome = Arc::default();
    let sink = outcome.clone();
    let mut cfg = Config::new("t", "0.0.1", "t");
    cfg.disable_validate = true;
    let mut root = Root::with_config(cfg);
    root.add_command(
        CommandSpec::new("go")
            .about("go")
            .flag(FlagSpec::int("n"))
            .flag(FlagSpec::uint("u"))
            .flag(FlagSpec::float("f"))
            .flag(FlagSpec::string("name"))
            .flag(FlagSpec::strings("tag"))
            .flag(FlagSpec::bool("preview"))
            .arg(ArgSpec::new("first"))
            .arg(ArgSpec::new("rest").variadic())
            .handler(move |inv, _, _| {
                *sink.lock().unwrap() = Some(probe(inv));
                Ok(())
            }),
    );
    let argv: Vec<String> = std::iter::once("t")
        .chain(std::iter::once("go"))
        .chain(args.iter().copied())
        .map(Into::into)
        .collect();
    let (mut out, mut err) = (Vec::new(), Vec::new());
    let code = root.run(argv, &mut out, &mut err);
    let got = outcome.lock().unwrap().take().expect("handler ran");
    (code, got)
}

fn ok(args: &[&str], probe: fn(&Invocation) -> Result<String, CliError>) -> String {
    let (code, got) = run(args, probe);
    assert_eq!(code, 0);
    got.expect("probe ok")
}

fn bad(args: &[&str], probe: fn(&Invocation) -> Result<String, CliError>) -> CliError {
    run(args, probe).1.expect_err("probe fails")
}

#[test]
fn flag_as_parses_each_declared_kind() {
    let got = ok(
        &["--n", "-5", "--u", "7", "--f", "2.5", "--name", "x"],
        |i| {
            Ok(format!(
                "{:?} {:?} {:?} {:?}",
                i.flag_as::<i64>("n")?,
                i.flag_as::<u64>("u")?,
                i.flag_as::<f64>("f")?,
                i.flag_as::<String>("name")?
            ))
        },
    );
    assert_eq!(got, r#"Some(-5) Some(7) Some(2.5) Some("x")"#);
}

#[test]
fn flag_as_absent_is_none() {
    let got = ok(&[], |i| Ok(format!("{:?}", i.flag_as::<i64>("n")?)));
    assert_eq!(got, "None");
}

#[test]
fn flag_as_takes_the_last_value() {
    let got = ok(&["--tag", "1", "--tag", "2"], |i| {
        Ok(i.flag_as::<i32>("tag")?.unwrap().to_string())
    });
    assert_eq!(got, "2");
}

#[test]
fn unparsable_value_is_usage_naming_flag_and_value() {
    // A string flag read as an integer: clap cannot catch it.
    let e = bad(&["--name", "abc"], |i| {
        i.flag_as::<i64>("name").map(|v| format!("{v:?}"))
    });
    assert_eq!(e.code, "USAGE");
    assert_eq!(e.exit_code, 2);
    assert!(e.message.contains(r#""abc""#), "{}", e.message);
    assert!(e.message.contains(r#""--name""#), "{}", e.message);
}

#[test]
fn flag_required_errors_when_absent() {
    let e = bad(&[], |i| i.flag_required::<i64>("n").map(|v| v.to_string()));
    assert_eq!(e.code, "USAGE");
    assert_eq!(e.exit_code, 2);
    assert!(e.message.contains("--n"), "{}", e.message);
    let got = ok(&["--n", "3"], |i| {
        i.flag_required::<i64>("n").map(|v| v.to_string())
    });
    assert_eq!(got, "3");
}

#[test]
fn flag_all_parses_every_value_in_order() {
    let got = ok(&["--tag", "1", "--tag", "2", "--tag", "3"], |i| {
        Ok(format!("{:?}", i.flag_all::<i32>("tag")?))
    });
    assert_eq!(got, "[1, 2, 3]");
    assert_eq!(
        ok(&[], |i| Ok(format!("{:?}", i.flag_all::<i32>("tag")?))),
        "[]"
    );
}

#[test]
fn flag_all_names_the_bad_value() {
    let e = bad(&["--tag", "1", "--tag", "zz"], |i| {
        i.flag_all::<i32>("tag").map(|v| format!("{v:?}"))
    });
    assert_eq!(e.exit_code, 2);
    assert!(e.message.contains(r#""zz""#) && e.message.contains(r#""--tag""#));
}

#[test]
fn flag_bool_reads_a_switch() {
    assert_eq!(
        ok(&["--preview"], |i| Ok(i.flag_bool("preview")?.to_string())),
        "true"
    );
    assert_eq!(
        ok(&[], |i| Ok(i.flag_bool("preview")?.to_string())),
        "false"
    );
}

#[test]
fn flag_bool_rejects_garbage() {
    let e = bad(&["--name", "maybe"], |i| {
        i.flag_bool("name").map(|b| b.to_string())
    });
    assert_eq!(e.exit_code, 2);
    assert!(e.message.contains(r#""maybe""#) && e.message.contains(r#""--name""#));
}

#[test]
fn arg_as_and_arg_required_by_index() {
    let got = ok(&["42", "7", "8"], |i| {
        Ok(format!(
            "{:?} {:?} {:?}",
            i.arg_as::<i64>(0)?,
            i.arg_as::<i64>(2)?,
            i.arg_as::<i64>(3)?
        ))
    });
    assert_eq!(got, "Some(42) Some(8) None");
    let e = bad(&[], |i| i.arg_required::<i64>(0).map(|v| v.to_string()));
    assert_eq!(e.exit_code, 2);
    assert!(e.message.contains('0'), "{}", e.message);
}

#[test]
fn arg_parse_failure_names_index_and_value() {
    let e = bad(&["nope"], |i| i.arg_as::<i64>(0).map(|v| format!("{v:?}")));
    assert_eq!(e.code, "USAGE");
    assert_eq!(e.exit_code, 2);
    assert!(
        e.message.contains(r#""nope""#) && e.message.contains("argument 0"),
        "{}",
        e.message
    );
}
