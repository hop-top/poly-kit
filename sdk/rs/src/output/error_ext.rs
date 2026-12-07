//! Standard path from an adopter's own error to a [`CliError`].
//!
//! [`CliResultExt`] is an extension trait on `Result<T, E>` for any
//! `E: std::error::Error`. It converts the error into the structured
//! envelope in one call, keeping the original (and its `source()` chain)
//! as the envelope's `cause`:
//!
//! ```
//! use hop_top_kit::output::{CliError, CliResultExt, CODE_NOT_FOUND};
//!
//! fn load(path: &str) -> Result<String, CliError> {
//!     std::fs::read_to_string(path).cli_wrap_as(CODE_NOT_FOUND, 3)
//! }
//! assert_eq!(load("/no/such/file").unwrap_err().exit_code, 3);
//! ```
//!
//! There is deliberately no blanket `impl<E: Error> From<E> for CliError`:
//! it would collide with the `From` impls the kit and adopters already
//! write. For a per-enum `From` impl, see [`cli_error_map!`](crate::cli_error_map).
//!
//! The method names start with `cli_` so they never collide with the
//! `context` / `with_context` / `wrap_err` methods of other error crates
//! when both traits are in scope.

use std::error::Error;

use super::error::{transience_for_code, CliError, CODE_GENERIC, EXIT_GENERIC};

/// Converts the error of a `Result` into a [`CliError`].
///
/// A message added here is for diagnostics: renderers show it as the
/// headline (`CODE: message`) and the original error as `Cause:`. When
/// the error is, or has in its `source()` chain, a [`CliError`], its
/// code, exit class, transience, fix and alternatives carry over. Any
/// other error is classed `GENERIC` (exit 1, transience unknown) unless
/// [`cli_wrap_as`](Self::cli_wrap_as) names a class.
// CliError is the crate's own envelope, returned by value everywhere.
#[allow(clippy::result_large_err)]
pub trait CliResultExt<T> {
    /// Adds `message` as the headline; the original error becomes the cause.
    fn cli_wrap(self, message: impl Into<String>) -> Result<T, CliError>;

    /// Like [`cli_wrap`](Self::cli_wrap); `message` is built only on `Err`.
    fn cli_wrap_with<M, F>(self, message: F) -> Result<T, CliError>
    where
        M: Into<String>,
        F: FnOnce() -> M;

    /// Sets the code and exit class; transience follows the code via
    /// [`transience_for_code`]. The message stays the error's own text. It
    /// overrides the class of a [`CliError`] source, so use it to
    /// reclassify on purpose.
    fn cli_wrap_as(self, code: &str, exit_code: i32) -> Result<T, CliError>;
}

#[allow(clippy::result_large_err)]
impl<T, E: Error + 'static> CliResultExt<T> for Result<T, E> {
    fn cli_wrap(self, message: impl Into<String>) -> Result<T, CliError> {
        self.map_err(|e| convert(&e, Some(message.into()), None))
    }

    fn cli_wrap_with<M, F>(self, message: F) -> Result<T, CliError>
    where
        M: Into<String>,
        F: FnOnce() -> M,
    {
        self.map_err(|e| convert(&e, Some(message().into()), None))
    }

    fn cli_wrap_as(self, code: &str, exit_code: i32) -> Result<T, CliError> {
        self.map_err(|e| classify_error(e, code, exit_code))
    }
}

/// Converts `err` into a [`CliError`] of the given code and exit class,
/// transience derived from the code. The function behind
/// [`CliResultExt::cli_wrap_as`] and [`cli_error_map!`](crate::cli_error_map);
/// call it from a `map_err` closure when the extension trait is not in scope.
pub fn classify_error<E: Error + 'static>(err: E, code: &str, exit_code: i32) -> CliError {
    convert(&err, None, Some((code, exit_code)))
}

fn convert(
    err: &(dyn Error + 'static),
    message: Option<String>,
    class: Option<(&str, i32)>,
) -> CliError {
    let mut chain = vec![err.to_string()];
    let mut found: Option<&CliError> = err.downcast_ref::<CliError>();
    let top_is_cli = found.is_some();
    let mut next = err.source();
    while let Some(src) = next {
        chain.push(src.to_string());
        if found.is_none() {
            found = src.downcast_ref::<CliError>();
        }
        next = src.source();
    }

    let mut out = match found {
        Some(c) => c.clone(),
        None => CliError::wrap(&chain[0], CODE_GENERIC, EXIT_GENERIC),
    };
    // A top-level CliError with no new message is already the answer.
    if message.is_some() || !top_is_cli {
        let skip = usize::from(message.is_none());
        let mut cause = chain[skip..].join(": ");
        // `found.cause` is not part of any Display; keep it.
        if found.is_some() && !out.cause.is_empty() {
            if !cause.is_empty() {
                cause.push_str(": ");
            }
            cause.push_str(&out.cause);
        }
        out.message = message.unwrap_or_else(|| chain[0].clone());
        out.cause = cause;
    }
    if let Some((code, exit_code)) = class {
        out.code = code.to_string();
        out.exit_code = exit_code;
        out.transience = transience_for_code(code).to_string();
    }
    out
}

/// Generates `From<$ty> for CliError` from a variant-to-class table.
///
/// Each arm is a pattern on the error and a `(code, exit_code)` pair; the
/// message is the error's `Display`, the code's transience is the
/// standard one.
///
/// ```
/// use hop_top_kit::output::{CliError, CODE_NOT_FOUND, CODE_TRANSIENT};
///
/// #[derive(Debug, thiserror::Error)]
/// enum StoreError {
///     #[error("no such key")]
///     NoKey,
///     #[error("timed out")]
///     Timeout,
/// }
///
/// hop_top_kit::cli_error_map! {
///     StoreError {
///         StoreError::NoKey => (CODE_NOT_FOUND, 3),
///         StoreError::Timeout => (CODE_TRANSIENT, 6),
///     }
/// }
///
/// let e: CliError = StoreError::Timeout.into();
/// assert_eq!(e.exit_code, 6);
/// ```
#[macro_export]
macro_rules! cli_error_map {
    ($ty:ty { $($pat:pat => ($code:expr, $exit:expr)),+ $(,)? }) => {
        impl ::core::convert::From<$ty> for $crate::output::CliError {
            fn from(err: $ty) -> Self {
                let (code, exit_code) = match &err {
                    $($pat => ($code, $exit)),+
                };
                $crate::output::classify_error(err, code, exit_code)
            }
        }
    };
}
