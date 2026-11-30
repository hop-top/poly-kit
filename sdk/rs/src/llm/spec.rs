//! [`Spec`]: a provider named by its parts, not by a URI string. Ports
//! Go `llm.Spec`, `ResolveSpec` and `LoadConfigSpec`.

use std::collections::BTreeMap;
use std::fmt;

use super::config::{ResolvedConfig, Sources};
use super::error::LlmError;
use super::provider::Provider;
use super::registry::{Registry, ResolveOptions};
use super::uri::{credential_param, escape_model, escape_param};

const REDACTED: &str = "REDACTED";

/// A provider named by its parts. Building
/// `"scheme://" + model + "?base_url=" + u` by hand lets a model name
/// holding `?` or `&` add params of its own, among them a `base_url`
/// that takes the API key to another host. A `Spec` keeps each part
/// where it is: [`Spec::uri`] escapes them, and
/// [`Registry::resolve_spec`] and [`Registry::load_config_spec`] then
/// run the same pipeline, with the same guards (key endpoint, base URL
/// checks), as the URI they stand for.
///
/// `Debug` masks the key and credential params.
#[derive(Clone, PartialEq, Eq, Default)]
pub struct Spec {
    pub scheme: String,
    pub model: String,
    /// The `base_url` param; empty for the provider's own.
    pub base_url: String,
    /// The `api_key` param; empty to resolve it as
    /// [`Registry::apply_api_key`] does.
    pub api_key: String,
    /// The other params. `base_url` and `api_key` belong in their own
    /// fields: naming either here is an error.
    pub params: BTreeMap<String, String>,
}

impl Spec {
    /// An escaped provider URI that [`parse_uri`](super::parse_uri) reads
    /// back as the same parts. It holds the key when `api_key` is set:
    /// never log it (see [`redact_uri`](super::redact_uri)).
    pub fn uri(&self) -> Result<String, LlmError> {
        if self.scheme.is_empty() {
            return Err(LlmError::invalid("llm: spec: empty scheme"));
        }
        if !self.scheme.chars().all(scheme_char) {
            return Err(LlmError::invalid(format!(
                "llm: spec: invalid scheme {:?}",
                self.scheme
            )));
        }
        for k in self.params.keys() {
            match k.as_str() {
                "" => return Err(LlmError::invalid("llm: spec: empty param name")),
                "base_url" => {
                    return Err(LlmError::invalid(
                        "llm: spec: set base_url in the base_url field, not params",
                    ))
                }
                "api_key" => {
                    return Err(LlmError::invalid(
                        "llm: spec: set api_key in the api_key field, not params",
                    ))
                }
                _ => {}
            }
        }
        let mut q: Vec<String> = self
            .params
            .iter()
            .map(|(k, v)| format!("{}={}", escape_param(k), escape_param(v)))
            .collect();
        if !self.base_url.is_empty() {
            q.push(format!("base_url={}", escape_param(&self.base_url)));
        }
        if !self.api_key.is_empty() {
            q.push(format!("api_key={}", escape_param(&self.api_key)));
        }
        let mut uri = format!("{}://{}", self.scheme, escape_model(&self.model));
        if !q.is_empty() {
            uri.push('?');
            uri.push_str(&q.join("&"));
        }
        Ok(uri)
    }
}

fn scheme_char(c: char) -> bool {
    c.is_ascii_alphanumeric() || matches!(c, '-' | '.' | '_' | '+')
}

impl fmt::Debug for Spec {
    fn fmt(&self, f: &mut fmt::Formatter<'_>) -> fmt::Result {
        let params: BTreeMap<&str, &str> = self
            .params
            .iter()
            .map(|(k, v)| {
                let v = if credential_param(k) && !v.is_empty() {
                    REDACTED
                } else {
                    v.as_str()
                };
                (k.as_str(), v)
            })
            .collect();
        f.debug_struct("Spec")
            .field("scheme", &self.scheme)
            .field("model", &self.model)
            .field("base_url", &super::redact_uri(&self.base_url))
            .field(
                "api_key",
                &if self.api_key.is_empty() {
                    ""
                } else {
                    REDACTED
                },
            )
            .field("params", &params)
            .finish()
    }
}

impl Registry {
    /// [`Registry::resolve`] for a [`Spec`].
    pub fn resolve_spec(&self, spec: &Spec) -> Result<Box<dyn Provider>, LlmError> {
        self.resolve_spec_with(spec, ResolveOptions::default())
    }

    /// [`Registry::resolve_with`] for a [`Spec`].
    pub fn resolve_spec_with(
        &self,
        spec: &Spec,
        opts: ResolveOptions,
    ) -> Result<Box<dyn Provider>, LlmError> {
        self.resolve_with(&spec.uri()?, opts)
    }

    /// [`Registry::load_config`] for a [`Spec`]. A zero `Spec` is not the
    /// default provider: it has no scheme, which is an error.
    pub fn load_config_spec(
        &self,
        src: &Sources<'_>,
        spec: &Spec,
    ) -> Result<ResolvedConfig, LlmError> {
        self.load_config(src, &spec.uri()?)
    }
}
