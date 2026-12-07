//! In-process command testing: run a [`Root`] with an argv and assert on
//! what it did, without hand-rolling output buffers.
//!
//! [`run`] executes the command in this process and returns an
//! [`Outcome`] holding the exit code and the separately captured stdout
//! and stderr. The assertion methods return `&Outcome`, so they chain,
//! and a failed one panics with the argv, the exit code and both
//! captured streams.
//!
//! ```
//! use hop_top_kit::cli::{testing, CommandSpec, Root};
//!
//! let mut root = Root::new(CommandSpec::new("mytool"));
//! root.add_command(CommandSpec::new("hello").handler(|_inv, out, _err| {
//!     writeln!(out, "hello").ok();
//!     Ok(())
//! }));
//!
//! testing::run(&root, ["mytool", "hello"])
//!     .assert_success()
//!     .assert_stdout_contains("hello")
//!     .assert_stderr_empty();
//! ```
//!
//! Prompts (the `--confirm` question of a destructive command, the
//! autocorrect question) are answered from a script with
//! [`run_with_answers`]:
//!
//! ```
//! use hop_top_kit::cli::{testing, CommandSpec, Config, Root};
//!
//! let mut cfg = Config::new("mytool", "1.0.0", "demo");
//! cfg.disable_validate = true;
//! let mut root = Root::with_config(cfg);
//! root.add_command(
//!     CommandSpec::new("purge")
//!         .side_effect("destructive")
//!         .handler(|_inv, out, _err| {
//!             writeln!(out, "purged").ok();
//!             Ok(())
//!         }),
//! );
//!
//! testing::run_with_answers(&mut root, ["mytool", "purge"], ["y"])
//!     .assert_success()
//!     .assert_stdout_contains("purged");
//! testing::run_with_answers(&mut root, ["mytool", "purge"], ["n"]).assert_failed();
//! ```

use super::gate::PromptSource;
use super::root::Root;

/// What one in-process run did: the exit code and the captured streams.
#[derive(Clone, Debug)]
pub struct Outcome {
    argv: Vec<String>,
    code: i32,
    stdout: String,
    stderr: String,
}

/// Runs `argv` (program name first) against `root` in this process and
/// captures the result. The root's prompt source is used as is; see
/// [`run_with_answers`] to script the answers.
pub fn run<I, T>(root: &Root, argv: I) -> Outcome
where
    I: IntoIterator<Item = T>,
    T: Into<String>,
{
    let argv: Vec<String> = argv.into_iter().map(Into::into).collect();
    let (mut out, mut err) = (Vec::new(), Vec::new());
    let code = root.run(argv.clone(), &mut out, &mut err);
    Outcome {
        argv,
        code,
        stdout: String::from_utf8_lossy(&out).into_owned(),
        stderr: String::from_utf8_lossy(&err).into_owned(),
    }
}

/// Like [`run`], with prompts answered from `answers`, one per question
/// in the order asked (see [`PromptSource::from_answers`]). The root's
/// own prompt source is put back before returning, so the answers apply
/// to this call only.
pub fn run_with_answers<I, T, S>(
    root: &mut Root,
    argv: I,
    answers: impl IntoIterator<Item = S>,
) -> Outcome
where
    I: IntoIterator<Item = T>,
    T: Into<String>,
    S: Into<String>,
{
    let prev = std::mem::replace(&mut root.prompt_source, PromptSource::from_answers(answers));
    let outcome = run(root, argv);
    root.prompt_source = prev;
    outcome
}

impl Outcome {
    /// The exit code: the error's `exit_code`, 0 on success.
    pub fn exit_code(&self) -> i32 {
        self.code
    }

    /// Everything the command wrote to stdout.
    pub fn stdout(&self) -> &str {
        &self.stdout
    }

    /// Everything the command wrote to stderr, including a rendered
    /// error envelope.
    pub fn stderr(&self) -> &str {
        &self.stderr
    }

    /// Stdout parsed as JSON. Panics, with the run's context, when it
    /// is not valid JSON.
    pub fn stdout_json(&self) -> serde_json::Value {
        match serde_json::from_str(&self.stdout) {
            Ok(v) => v,
            Err(e) => self.fail(&format!("stdout is not JSON: {e}")),
        }
    }

    /// Asserts the exit code is `code`.
    #[track_caller]
    pub fn assert_exit(&self, code: i32) -> &Self {
        if self.code != code {
            self.fail(&format!("expected exit code {code}"));
        }
        self
    }

    /// Asserts the exit code is 0.
    #[track_caller]
    pub fn assert_success(&self) -> &Self {
        self.assert_exit(0)
    }

    /// Asserts the exit code is not 0.
    #[track_caller]
    pub fn assert_failed(&self) -> &Self {
        if self.code == 0 {
            self.fail("expected a non-zero exit code");
        }
        self
    }

    /// Asserts stdout contains `needle`.
    #[track_caller]
    pub fn assert_stdout_contains(&self, needle: &str) -> &Self {
        if !self.stdout.contains(needle) {
            self.fail(&format!("expected stdout to contain {needle:?}"));
        }
        self
    }

    /// Asserts stderr contains `needle`.
    #[track_caller]
    pub fn assert_stderr_contains(&self, needle: &str) -> &Self {
        if !self.stderr.contains(needle) {
            self.fail(&format!("expected stderr to contain {needle:?}"));
        }
        self
    }

    /// Asserts stdout is empty.
    #[track_caller]
    pub fn assert_stdout_empty(&self) -> &Self {
        if !self.stdout.is_empty() {
            self.fail("expected empty stdout");
        }
        self
    }

    /// Asserts stderr is empty.
    #[track_caller]
    pub fn assert_stderr_empty(&self) -> &Self {
        if !self.stderr.is_empty() {
            self.fail("expected empty stderr");
        }
        self
    }

    /// Asserts both streams are empty.
    #[track_caller]
    pub fn assert_no_output(&self) -> &Self {
        if !self.stdout.is_empty() || !self.stderr.is_empty() {
            self.fail("expected no output");
        }
        self
    }

    #[track_caller]
    fn fail(&self, what: &str) -> ! {
        panic!(
            "{what}\n  argv: {}\n  exit code: {}\n  stdout: {:?}\n  stderr: {:?}",
            self.argv.join(" "),
            self.code,
            self.stdout,
            self.stderr
        )
    }
}

#[cfg(test)]
mod tests {
    use super::*;
    use crate::cli::{CommandSpec, Config, PromptSource, Root};
    use crate::output::CliError;

    fn root() -> Root {
        let mut cfg = Config::new("demo", "1.0.0", "demo tool");
        cfg.disable_validate = true;
        let mut root = Root::with_config(cfg);
        root.with_prompt_source(PromptSource::none());
        root.add_command(
            CommandSpec::new("hello")
                .about("greet")
                .side_effect("read")
                .handler(|inv, out, err| {
                    inv.render(out, &serde_json::json!({"greeting": "hi"}))?;
                    writeln!(err, "note: greeted").ok();
                    Ok(())
                }),
        );
        root.add_command(
            CommandSpec::new("fail")
                .about("always fails")
                .side_effect("read")
                .handler(|_, _, _| Err(CliError::generic("boom"))),
        );
        root.add_command(
            CommandSpec::new("quiet")
                .about("prints nothing")
                .side_effect("read")
                .handler(|_, _, _| Ok(())),
        );
        root.add_command(
            CommandSpec::new("purge")
                .about("destructive")
                .side_effect("destructive")
                .handler(|_, out, _| {
                    writeln!(out, "purged").ok();
                    Ok(())
                }),
        );
        root
    }

    #[test]
    fn captures_streams_separately_and_chains() {
        let o = run(&root(), ["demo", "hello", "--format", "json"]);
        o.assert_success()
            .assert_exit(0)
            .assert_stdout_contains("greeting")
            .assert_stderr_contains("greeted");
        assert_eq!(o.exit_code(), 0);
        assert!(!o.stdout().contains("greeted"));
        assert!(!o.stderr().contains("greeting"));
        assert_eq!(o.stdout_json()["greeting"], "hi");
    }

    #[test]
    fn failure_carries_exit_code_and_envelope_on_stderr() {
        let o = run(&root(), ["demo", "fail"]);
        o.assert_failed()
            .assert_exit(1)
            .assert_stderr_contains("boom");
        assert_eq!(o.stdout(), "");
    }

    #[test]
    fn no_output_passes_on_silent_command() {
        run(&root(), ["demo", "quiet"])
            .assert_success()
            .assert_no_output();
    }

    #[test]
    #[should_panic(expected = "demo fail")]
    fn assertion_failure_names_argv() {
        run(&root(), ["demo", "fail"]).assert_success();
    }

    #[test]
    #[should_panic(expected = "boom")]
    fn assertion_failure_shows_streams() {
        run(&root(), ["demo", "fail"]).assert_exit(0);
    }

    #[test]
    #[should_panic(expected = "exit code")]
    fn failed_assertion_on_success_panics() {
        run(&root(), ["demo", "quiet"]).assert_failed();
    }

    #[test]
    #[should_panic(expected = "stdout is not JSON")]
    fn stdout_json_panics_on_non_json() {
        run(&root(), ["demo", "purge", "--confirm", "yes"]).stdout_json();
    }

    #[test]
    fn scripted_answers_drive_the_confirm_prompt() {
        let mut r = root();
        run_with_answers(&mut r, ["demo", "purge"], ["y"])
            .assert_success()
            .assert_stdout_contains("purged");
        run_with_answers(&mut r, ["demo", "purge"], ["n"])
            .assert_failed()
            .assert_stderr_contains("aborted");
    }

    #[test]
    fn answers_do_not_outlive_the_call() {
        let mut r = root();
        run_with_answers(&mut r, ["demo", "purge"], ["y", "y"]).assert_success();
        // the scripted source is gone: no terminal, so the gate refuses
        run(&r, ["demo", "purge"]).assert_failed();
    }
}
