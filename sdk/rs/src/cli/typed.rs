//! Typed access to an [`Invocation`]'s flags and positional arguments.
//!
//! Flags are stored as text (a switch is `"true"`); these methods parse
//! on read, over that storage, so the struct is unchanged. A value that
//! does not parse is a USAGE failure (exit 2) in the text the parse
//! layer uses for a bad flag value, `invalid argument "x" for "--n"
//! flag: ...`, so a handler can propagate it with `?`. None of them
//! panic.
//!
//! ```
//! # use hop_top_kit::cli::{ArgSpec, CommandSpec, FlagSpec};
//! let _spec = CommandSpec::new("list")
//!     .flag(FlagSpec::int("limit"))
//!     .flag(FlagSpec::strings("tag"))
//!     .arg(ArgSpec::new("dir"))
//!     .handler(|inv, _out, _err| {
//!         let limit = inv.flag_as::<i64>("limit")?.unwrap_or(20);
//!         let tags = inv.flag_all::<String>("tag")?;
//!         let depth: u32 = inv.flag_required("depth")?;
//!         let dir = inv.arg_required::<std::path::PathBuf>(0)?;
//!         let _ = (limit, tags, depth, dir, inv.flag_bool("all")?);
//!         Ok(())
//!     });
//! ```

use std::fmt::Display;
use std::str::FromStr;

use super::run::Invocation;
use crate::output::CliError;

fn bad_flag(name: &str, value: &str, detail: impl Display) -> CliError {
    CliError::usage(format!(
        "invalid argument {value:?} for {:?} flag: {detail}",
        format!("--{name}")
    ))
}

impl Invocation {
    /// Flag `name` (long name, no dashes) parsed as `T`: `None` when it
    /// was not given, the last value when it was given more than once.
    ///
    /// # Errors
    ///
    /// USAGE when the value does not parse as `T`.
    pub fn flag_as<T>(&self, name: &str) -> Result<Option<T>, CliError>
    where
        T: FromStr,
        T::Err: Display,
    {
        match self.flag(name) {
            None => Ok(None),
            Some(v) => v.parse().map(Some).map_err(|e| bad_flag(name, v, e)),
        }
    }

    /// Like [`flag_as`](Self::flag_as), but an absent flag is USAGE.
    pub fn flag_required<T>(&self, name: &str) -> Result<T, CliError>
    where
        T: FromStr,
        T::Err: Display,
    {
        self.flag_as(name)?.ok_or_else(|| {
            CliError::usage(format!("missing required flag {:?}", format!("--{name}")))
        })
    }

    /// Every value of a repeated flag, in order, each parsed as `T`;
    /// empty when the flag was not given. The first value that does not
    /// parse is USAGE.
    pub fn flag_all<T>(&self, name: &str) -> Result<Vec<T>, CliError>
    where
        T: FromStr,
        T::Err: Display,
    {
        self.flags
            .get(name)
            .map(|vals| {
                vals.iter()
                    .map(|v| v.parse().map_err(|e| bad_flag(name, v, e)))
                    .collect()
            })
            .unwrap_or_else(|| Ok(Vec::new()))
    }

    /// A switch: `true` when given (stored as `"true"`), `false` when
    /// absent. A stored value other than `true` or `false` is USAGE.
    pub fn flag_bool(&self, name: &str) -> Result<bool, CliError> {
        Ok(self.flag_as::<bool>(name)?.unwrap_or(false))
    }

    /// Positional argument `index` (zero-based) parsed as `T`: `None`
    /// when fewer arguments were given. A value that does not parse is
    /// USAGE naming the index.
    pub fn arg_as<T>(&self, index: usize) -> Result<Option<T>, CliError>
    where
        T: FromStr,
        T::Err: Display,
    {
        match self.args.get(index) {
            None => Ok(None),
            Some(v) => v.parse().map(Some).map_err(|e| {
                CliError::usage(format!("invalid argument {v:?} for argument {index}: {e}"))
            }),
        }
    }

    /// Like [`arg_as`](Self::arg_as), but a missing argument is USAGE.
    pub fn arg_required<T>(&self, index: usize) -> Result<T, CliError>
    where
        T: FromStr,
        T::Err: Display,
    {
        self.arg_as(index)?
            .ok_or_else(|| CliError::usage(format!("missing required argument {index}")))
    }
}
