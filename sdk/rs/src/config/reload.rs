//! [`Reloadable`]: atomic in-process hot reload with an immutability
//! veto and bus events. Ports Go `reloadable.go` and `reload_events.go`.

use std::collections::BTreeMap;
use std::fmt;
use std::sync::{Arc, Mutex, RwLock};

use serde::de::DeserializeOwned;
use serde::Serialize;

use super::partition::{partition, public_paths, FieldDiff, ReloadFields};
use super::yaml::{de::from_node, ser::to_node};
use super::Value;
use super::{load, Error, ErrorKind, Options};
use crate::bus::{prefix_topics, Topic};

/// Where reload events go. The bus's [`DynBus`](crate::bus::DynBus) and
/// [`SharedBus`](crate::bus::SharedBus) implement it; Go's counterpart is `domain.EventPublisher`.
pub trait ReloadPublisher: Send + Sync {
    /// Publishes one event. Errors are dropped by [`Reloadable`].
    fn publish(&self, topic: &str, source: &str, payload: serde_json::Value) -> Result<(), String>;
}

impl ReloadPublisher for crate::bus::SharedBus {
    fn publish(&self, topic: &str, source: &str, payload: serde_json::Value) -> Result<(), String> {
        crate::bus::SharedBus::publish(self, &crate::bus::Event::new(topic, source, payload))
            .map_err(|e| e.to_string())
    }
}

impl ReloadPublisher for crate::bus::DynBus {
    fn publish(&self, topic: &str, source: &str, payload: serde_json::Value) -> Result<(), String> {
        crate::bus::DynBus::publish(self, &crate::bus::Event::new(topic, source, payload))
            .map_err(|e| e.to_string())
    }
}

/// Topics for the two reload outcomes.
#[derive(Clone, Debug, PartialEq, Eq)]
pub struct ReloadTopics {
    pub reloaded: Topic,
    pub reload_failed: Topic,
}

impl Default for ReloadTopics {
    /// `kit.config.snapshot.reloaded` / `kit.config.snapshot.reload_failed`.
    fn default() -> Self {
        ReloadTopics {
            reloaded: Topic::from("kit.config.snapshot.reloaded"),
            reload_failed: Topic::from("kit.config.snapshot.reload_failed"),
        }
    }
}

const RELOAD_ACTIONS: [&str; 2] = ["reloaded", "reload_failed"];
const DEFAULT_RELOAD_SOURCE: &str = "core.config";

/// Why a reload failed (`reason` on the failure event).
#[derive(Clone, Copy, Debug, PartialEq, Eq, Serialize)]
#[non_exhaustive]
pub enum ReloadFailReason {
    #[serde(rename = "immutable_changed")]
    ImmutableChanged,
    #[serde(rename = "load_error")]
    LoadError,
    /// The [`Reloadable::with_validate`] validator rejected the new
    /// snapshot.
    #[serde(rename = "validation_error")]
    ValidationError,
    /// [`Options::finalize`] failed on the new snapshot.
    #[serde(rename = "finalize_error")]
    FinalizeError,
    /// A reload started by `watch_signal` panicked (in finalize or the
    /// validator, say); the watcher recovered.
    #[serde(rename = "aborted")]
    Aborted,
}

impl ReloadFailReason {
    /// The fixed `error` text of a failure event, never the cause,
    /// which a decoder, finalize or a validator may fill with a config
    /// value. `None` for `immutable_changed`, whose event carries the
    /// veto text (paths only).
    fn summary(self) -> Option<&'static str> {
        match self {
            ReloadFailReason::ImmutableChanged => None,
            ReloadFailReason::LoadError => Some("config reload: load failed"),
            ReloadFailReason::ValidationError => Some("config reload: validation failed"),
            ReloadFailReason::FinalizeError => Some("config reload: finalize failed"),
            ReloadFailReason::Aborted => Some("config reload: aborted by a panic"),
        }
    }
}

/// Payload of the `reloaded` event.
///
/// Events never carry a config value unless the field opts in:
/// `changed` lists, sorted, every reloadable path whose value changed,
/// and `values` holds the before/after pair only for those marked
/// [`Field::public`](super::Field::public). `changed` may be empty (a
/// no-op reload still fires); `values` is left out when empty.
#[derive(Clone, Debug, PartialEq, Serialize)]
pub struct ReloadedPayload {
    pub changed: Vec<String>,
    #[serde(skip_serializing_if = "BTreeMap::is_empty")]
    pub values: BTreeMap<String, FieldDiff>,
    pub source_paths: Vec<String>,
}

/// Payload of the `reload_failed` event. `offending` lists the
/// immutable paths that vetoed the reload (`immutable_changed` only). It
/// carries no field values: `error` is the veto text (paths only) or a
/// fixed summary per reason (`config reload: load failed`, ...), never
/// the cause text, which only the error `reload` returns carries.
#[derive(Clone, Debug, PartialEq, Serialize)]
pub struct ReloadFailedPayload {
    pub reason: ReloadFailReason,
    #[serde(skip_serializing_if = "Vec::is_empty")]
    pub offending: Vec<String>,
    pub error: String,
    pub source_paths: Vec<String>,
}

/// The validator set with [`Reloadable::with_validate`].
type Validator<T> = Box<dyn Fn(&T) -> Result<(), String> + Send + Sync>;

/// Construction options.
#[derive(Clone, Default)]
pub struct ReloadOptions {
    publisher: Option<Arc<dyn ReloadPublisher>>,
    topics: ReloadTopics,
    source: Option<String>,
}

impl fmt::Debug for ReloadOptions {
    fn fmt(&self, f: &mut fmt::Formatter<'_>) -> fmt::Result {
        f.debug_struct("ReloadOptions")
            .field("publisher", &self.publisher.is_some())
            .field("topics", &self.topics)
            .field("source", &self.source)
            .finish()
    }
}

impl ReloadOptions {
    /// Emits reload events through `p` (opt-in; none by default).
    /// Publishing is fire-and-forget on a thread and never fails a
    /// reload.
    pub fn publisher(mut self, p: Arc<dyn ReloadPublisher>) -> Self {
        self.publisher = Some(p);
        self
    }

    /// Replaces topics; an empty one keeps its default.
    pub fn topics(mut self, t: ReloadTopics) -> Self {
        let d = ReloadTopics::default();
        self.topics = ReloadTopics {
            reloaded: if t.reloaded.0.is_empty() {
                d.reloaded
            } else {
                t.reloaded
            },
            reload_failed: if t.reload_failed.0.is_empty() {
                d.reload_failed
            } else {
                t.reload_failed
            },
        };
        self
    }

    /// Both topics from a `source.category.object` prefix. Fails with
    /// the bus validator's message for a bad prefix.
    pub fn try_topic_prefix(mut self, prefix: &str) -> Result<Self, Error> {
        let (tm, err) = prefix_topics(prefix, &RELOAD_ACTIONS);
        if let Some(e) = err {
            return Err(Error::invalid(e));
        }
        self.topics = ReloadTopics {
            reloaded: tm["reloaded"].clone(),
            reload_failed: tm["reload_failed"].clone(),
        };
        Ok(self)
    }

    /// [`try_topic_prefix`](Self::try_topic_prefix) that panics, as Go's
    /// `WithReloadTopicPrefix` does: a bad prefix is a wiring bug.
    pub fn topic_prefix(self, prefix: &str) -> Self {
        match self.try_topic_prefix(prefix) {
            Ok(o) => o,
            Err(e) => panic!(
                "config.WithReloadTopicPrefix({}): {e}",
                super::goquote::quote(prefix)
            ),
        }
    }

    /// The `source` on every event; `core.config` by default.
    pub fn source(mut self, src: impl Into<String>) -> Self {
        self.source = Some(src.into());
        self
    }
}

/// A typed config snapshot with atomic hot reload.
///
/// Readers take [`snapshot`](Self::snapshot) (an `Arc`; treat it as
/// immutable). [`reload`](Self::reload) re-runs [`load`], vetoes any
/// change to a field not marked reloadable ([`ReloadFields`]), and
/// otherwise swaps the snapshot. Reloads are serialized; readers never
/// block on one.
pub struct Reloadable<T> {
    cur: RwLock<Arc<T>>,
    opts: Mutex<Options>,
    publisher: Option<Arc<dyn ReloadPublisher>>,
    topics: ReloadTopics,
    source: String,
    validate: Option<Validator<T>>,
}

impl<T> Reloadable<T>
where
    T: Serialize + DeserializeOwned + ReloadFields + Default + Send + Sync + 'static,
{
    /// Wraps `initial` (a freshly loaded value) with the `opts` used for
    /// later reloads.
    pub fn new(initial: T, opts: Options, options: ReloadOptions) -> Self {
        Reloadable {
            cur: RwLock::new(Arc::new(initial)),
            opts: Mutex::new(opts),
            publisher: options.publisher,
            topics: options.topics,
            source: options
                .source
                .unwrap_or_else(|| DEFAULT_RELOAD_SOURCE.to_string()),
            validate: None,
        }
    }

    /// Installs a validator (Go's `WithReloadValidate`) and runs it on
    /// the current snapshot first: an `Err` there fails with
    /// [`ErrorKind::Validation`](super::ErrorKind::Validation) (`config:
    /// validate initial snapshot: <err>`), so the live snapshot is always
    /// one the validator accepted.
    ///
    /// [`reload`](Self::reload) then runs it on every candidate it loads
    /// (after [`Options::finalize`]), before the immutable-field check
    /// and the swap. It so also sees candidates the check would refuse,
    /// and its error then wins over the immutable change. An `Err`
    /// refuses the reload: the snapshot and options stay, `reload` fails
    /// with `ErrorKind::Validation` (`config reload: validate: <err>`),
    /// and `reload_failed` is published with reason `validation_error`.
    /// A later call replaces the validator.
    ///
    /// The validator runs under the reload lock: it must not call
    /// `reload` or `options` on this `Reloadable` (deadlock);
    /// `snapshot` is safe.
    pub fn with_validate<E: fmt::Display>(
        mut self,
        f: impl Fn(&T) -> Result<(), E> + Send + Sync + 'static,
    ) -> Result<Self, Error> {
        let v: Validator<T> = Box::new(move |c| f(c).map_err(|e| e.to_string()));
        if let Err(msg) = v(&self.snapshot()) {
            return Err(
                Error::new(ErrorKind::Validation, msg).wrap("config: validate initial snapshot")
            );
        }
        self.validate = Some(v);
        Ok(self)
    }

    /// The current snapshot.
    pub fn snapshot(&self) -> Arc<T> {
        self.cur.read().unwrap_or_else(|e| e.into_inner()).clone()
    }

    /// A copy of the options the next argument-less reload uses.
    pub fn options(&self) -> Options {
        self.opts.lock().unwrap_or_else(|e| e.into_inner()).clone()
    }

    /// Reloads with `new_opts` (load runs files, env, overrides, then
    /// [`Options::finalize`]; then the validator, then the immutable
    /// check): on success swaps the snapshot, keeps
    /// `new_opts` and publishes `reloaded` naming the changed reloadable
    /// paths (values for public ones only). A changed immutable field
    /// fails with
    /// [`ErrorKind::ImmutableChanged`](super::ErrorKind::ImmutableChanged);
    /// a load failure with `config reload: <cause>`; a validator
    /// rejection with [`ErrorKind::Validation`](super::ErrorKind::Validation).
    /// In each case the snapshot stays and `reload_failed` is published.
    pub fn reload(&self, new_opts: Options) -> Result<(), Error> {
        let mut held = self.opts.lock().unwrap_or_else(|e| e.into_inner());
        let old = self.snapshot();
        let mut fresh = T::default();
        // As in Go, the event carries a fixed summary for the reason;
        // only the returned error carries the cause, wrapped.
        let fail = |e: Error, ctx: &str| {
            let reason = if e.is(ErrorKind::Finalize) {
                ReloadFailReason::FinalizeError
            } else {
                ReloadFailReason::LoadError
            };
            self.failed(&new_opts, reason, Vec::new(), &e);
            e.wrap(ctx)
        };
        if let Err(e) = load(&mut fresh, &new_opts) {
            return Err(fail(e, "config reload"));
        }
        if let Some(v) = &self.validate {
            if let Err(msg) = v(&fresh) {
                let e = Error::new(ErrorKind::Validation, msg);
                self.failed(&new_opts, ReloadFailReason::ValidationError, Vec::new(), &e);
                return Err(e.wrap("config reload: validate"));
            }
        }
        let (mutable, immutable) = partition::<T>();
        let (o, n) = match to_value(old.as_ref()).and_then(|o| Ok((o, to_value(&fresh)?))) {
            Ok(v) => v,
            Err(e) => return Err(fail(e, "config reload")),
        };
        let imm =
            diff_paths(&o, &n, &immutable).map_err(|e| fail(e, "config reload: diff immutable"))?;
        if !imm.is_empty() {
            let offending: Vec<String> = imm.keys().cloned().collect();
            let e = Error::immutable(offending.clone());
            self.failed(&new_opts, ReloadFailReason::ImmutableChanged, offending, &e);
            return Err(e);
        }
        let mt =
            diff_paths(&o, &n, &mutable).map_err(|e| fail(e, "config reload: diff mutable"))?;
        *self.cur.write().unwrap_or_else(|e| e.into_inner()) = Arc::new(fresh);
        let public = public_paths::<T>();
        let payload = ReloadedPayload {
            changed: mt.keys().cloned().collect(),
            values: mt.into_iter().filter(|(p, _)| public.contains(p)).collect(),
            source_paths: source_paths(&new_opts),
        };
        *held = new_opts;
        self.publish(&self.topics.reloaded, &payload);
        Ok(())
    }

    /// Publishes `reload_failed` (reason `load_error`) for a reload that
    /// never returned, such as one that panicked.
    #[cfg(all(feature = "config-signal", unix))]
    pub(super) fn reload_aborted(&self, opts: &Options, cause: &str) {
        let e = Error::invalid(format!("config reload: {cause}"));
        self.failed(opts, ReloadFailReason::Aborted, Vec::new(), &e);
    }

    /// Publishes `reload_failed`: paths, never field values. An
    /// immutable veto's text holds paths only; every other reason
    /// publishes its fixed summary instead of the error text.
    fn failed(
        &self,
        opts: &Options,
        reason: ReloadFailReason,
        offending: Vec<String>,
        err: &Error,
    ) {
        if self.publisher.is_none() {
            return;
        }
        let error = match reason.summary() {
            Some(s) => s.to_string(),
            None => err.to_string(),
        };
        let payload = ReloadFailedPayload {
            reason,
            offending,
            error,
            source_paths: source_paths(opts),
        };
        self.publish(&self.topics.reload_failed, &payload);
    }

    fn publish<P: Serialize>(&self, topic: &Topic, payload: &P) {
        let Some(p) = self.publisher.clone() else {
            return;
        };
        if topic.0.is_empty() {
            return;
        }
        let Ok(json) = serde_json::to_value(payload) else {
            return;
        };
        let (topic, source) = (topic.0.clone(), self.source.clone());
        std::thread::spawn(move || {
            let _ = p.publish(&topic, &source, json);
        });
    }
}

/// System, user, project, then extra paths; unset slots stay as `""`.
fn source_paths(opts: &Options) -> Vec<String> {
    let mut out: Vec<String> = [
        &opts.system_config_path,
        &opts.user_config_path,
        &opts.project_config_path,
    ]
    .iter()
    .map(|p| p.display().to_string())
    .collect();
    out.extend(
        opts.extra_config_paths
            .iter()
            .map(|p| p.display().to_string()),
    );
    out
}

/// Checks `T::reload_fields()` against `T::default()` as serialized:
/// every listed field exists under that name and every serialized field
/// is listed. Call it from a test of each config type; an `Option`
/// struct that is `None` by default is not looked into.
pub fn check_reload_fields<T: ReloadFields + Serialize + Default>() -> Result<(), Error> {
    let v = to_value(&T::default())?;
    let mut out = Vec::new();
    super::partition::mismatches(&T::reload_fields(), &v, "", &mut out);
    if out.is_empty() {
        Ok(())
    } else {
        Err(Error::invalid(format!(
            "config: ReloadFields drift: {}",
            out.join("; ")
        )))
    }
}

/// Go `lookupPath`: a null on the way (an empty `Option`) resolves to
/// null; a non-mapping on the way does not resolve.
fn lookup(v: &Value, path: &str) -> Option<Value> {
    let mut cur = v;
    for seg in path.split('.') {
        match cur {
            Value::Null => return Some(Value::Null),
            Value::Map(m) => cur = m.get(seg)?,
            _ => return None,
        }
    }
    Some(cur.clone())
}

fn to_value<T: Serialize>(v: &T) -> Result<Value, Error> {
    Ok(from_node(&to_node(v)?)?)
}

/// The paths among `paths` whose values differ between `old` and
/// `fresh`.
fn diff_paths(
    old: &Value,
    fresh: &Value,
    paths: &[String],
) -> Result<BTreeMap<String, FieldDiff>, Error> {
    let mut out = BTreeMap::new();
    for p in paths {
        let (o, n) = (lookup(old, p), lookup(fresh, p));
        let (Some(o), Some(n)) = (o.clone(), n.clone()) else {
            return Err(Error::invalid(format!(
                "config.diffPaths: path {} not resolvable (old={} new={})",
                super::goquote::quote(p),
                o.is_some(),
                n.is_some()
            )));
        };
        if o != n {
            out.insert(p.clone(), FieldDiff { from: o, to: n });
        }
    }
    Ok(out)
}
