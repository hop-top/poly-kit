//! [`Options`]: the sources a load reads. Ports the `Options` struct of
//! Go `loader.go`.

use std::any::Any;
use std::fmt;
use std::path::PathBuf;
use std::sync::Arc;

use serde::Serialize;

use super::env::EnvBind;
use super::migrate::{MigrateOptions, Migration};
use super::yaml::{roundtrip, Node};
use super::{Error, Map};

/// Callback run on the merged config after files, before overrides.
/// Receives the destination as `&mut dyn Any`; downcast to the type
/// passed to [`load`](super::load), or use [`Options::env_override_for`].
pub type EnvOverride = Arc<dyn Fn(&mut dyn Any) + Send + Sync>;

/// Callback run on the merged config last, after overrides (Go's
/// `Options.Finalize`): fills values computed from the merge (resolved
/// paths, derived ports, defaults that depend on other keys). An `Err`
/// fails the load as `finalize config: <err>`. Every [`load`](super::load)
/// runs it, so a [`Reloadable`](super::Reloadable) compares a resolved
/// candidate against its resolved snapshot; for the same reason it must
/// be deterministic, or every reload of an immutable field it fills is
/// refused. It must not call `reload` or `options` on a
/// [`Reloadable`](super::Reloadable) that loads through it (the reload
/// lock is held; it deadlocks). Receives the destination as `&mut dyn
/// Any`; use [`Options::finalize_for`] for a typed one.
pub type Finalize = Arc<dyn Fn(&mut dyn Any) -> Result<(), String> + Send + Sync>;

/// Load sources. Empty paths are skipped.
///
/// Go's `Viper` field has no counterpart: `env_prefix` and `env_binds`
/// feed [`Options::env_lookup`], a key/value view with viper's env
/// lookup rules (see [`EnvLookup`](super::EnvLookup)).
#[derive(Clone, Default)]
pub struct Options {
    /// System-wide file (`/etc/tool/config.yaml`). Missing is skipped.
    pub system_config_path: PathBuf,
    /// Per-user file (`~/.config/tool/config.yaml`). Missing is skipped.
    pub user_config_path: PathBuf,
    /// Project file (`.tool.yaml`). Missing is skipped.
    pub project_config_path: PathBuf,
    /// Files merged after the project file, in order. These are explicit
    /// `-c <path>` requests, so a missing one is an error.
    pub extra_config_paths: Vec<PathBuf>,
    /// Run on each file before it merges.
    pub migrations: Vec<Migration>,
    pub migrate_options: MigrateOptions,
    /// See [`EnvOverride`].
    pub env_override: Option<EnvOverride>,
    /// `-c key=value` overrides, applied after `env_override`; they win
    /// over every layer.
    pub overrides: Option<Map>,
    /// See [`Finalize`]. Runs after `overrides`.
    pub finalize: Option<Finalize>,
    /// Prefix for [`Options::env_lookup`]'s automatic mapping.
    pub env_prefix: String,
    /// Explicit key to env var bindings for [`Options::env_lookup`].
    pub env_binds: Vec<EnvBind>,
    /// Typed defaults seeded before any file; build with
    /// [`Defaults::of`] or [`Options::with_defaults`].
    pub defaults: Option<Defaults>,
}

/// Encoded defaults (Go's `Options.Defaults`), opaque.
#[derive(Clone, Debug)]
pub struct Defaults(pub(crate) Node);

impl Defaults {
    /// Encodes `defaults` (usually a value of the config struct).
    pub fn of<T: Serialize>(defaults: &T) -> Result<Defaults, Error> {
        Ok(Defaults(
            roundtrip(defaults).map_err(|e| e.wrap("marshal defaults"))?,
        ))
    }
}

impl fmt::Debug for Options {
    fn fmt(&self, f: &mut fmt::Formatter<'_>) -> fmt::Result {
        f.debug_struct("Options")
            .field("system_config_path", &self.system_config_path)
            .field("user_config_path", &self.user_config_path)
            .field("project_config_path", &self.project_config_path)
            .field("extra_config_paths", &self.extra_config_paths)
            .field("migrations", &self.migrations.len())
            .field("env_override", &self.env_override.is_some())
            .field("overrides", &self.overrides)
            .field("finalize", &self.finalize.is_some())
            .field("env_prefix", &self.env_prefix)
            .field("env_binds", &self.env_binds)
            .field("defaults", &self.defaults.is_some())
            .finish()
    }
}

impl Options {
    /// Seeds the destination with `defaults` before any file (Go's
    /// `Options.Defaults`). Merge rules are a file layer's: scalars and
    /// lists replaced, struct fields merged, map entries replaced.
    pub fn with_defaults<T: Serialize>(mut self, defaults: &T) -> Result<Options, Error> {
        self.defaults = Some(Defaults::of(defaults)?);
        Ok(self)
    }

    /// Typed [`EnvOverride`]: `f` runs only when the destination is `T`.
    pub fn env_override_for<T: 'static>(
        mut self,
        f: impl Fn(&mut T) + Send + Sync + 'static,
    ) -> Options {
        self.env_override = Some(Arc::new(move |cfg: &mut dyn Any| {
            if let Some(c) = cfg.downcast_mut::<T>() {
                f(c);
            }
        }));
        self
    }

    /// Typed [`Finalize`] (Go's `FinalizeFor`). Loading into any
    /// destination other than `T` fails (`FinalizeFor[<T>] got another
    /// type`); it is never skipped silently.
    pub fn finalize_for<T: 'static, E: fmt::Display>(
        mut self,
        f: impl Fn(&mut T) -> Result<(), E> + Send + Sync + 'static,
    ) -> Options {
        self.finalize = Some(Arc::new(move |cfg: &mut dyn Any| {
            match cfg.downcast_mut::<T>() {
                Some(c) => f(c).map_err(|e| e.to_string()),
                None => Err(format!(
                    "FinalizeFor[{}] got another type",
                    std::any::type_name::<T>()
                )),
            }
        }));
        self
    }

    /// Whether defaults are set.
    pub fn has_defaults(&self) -> bool {
        self.defaults.is_some()
    }
}
