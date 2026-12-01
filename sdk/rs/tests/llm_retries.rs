//! The `max_retries` provider param (Go `llm.MaxRetriesOf`): llm.yaml
//! merge in `load_config`, URI reading in `resolve`, and the retry
//! count of the adapters that retry. Loopback servers only; keys are
//! built at runtime.

#![cfg(all(
    feature = "llm-openai",
    feature = "llm-anthropic",
    feature = "llm-routellm"
))]

mod llm_support;

use std::time::{Duration, Instant};

use hop_top_kit::llm::{
    default_registry, ConfigFile, LlmError, Message, Provider, ProviderConfig, Request,
    ResolvedConfig, Sources, Spec,
};
use llm_support::{serve, Canned};

fn fake_key() -> String {
    format!("{}-{}", "test", "key")
}

fn hi() -> Request {
    Request {
        messages: vec![Message::user("Hi")],
        ..Request::default()
    }
}

/// A 500 asking for a 1ms wait, so counted retries stay fast.
fn quick_500() -> Canned {
    Canned {
        status: 500,
        headers: vec![("retry-after-ms".into(), "1".into())],
        body: "{}".into(),
        hang: false,
    }
}

fn load(yaml: &str, uri: &str) -> Result<ResolvedConfig, LlmError> {
    let file = ConfigFile::parse(yaml).unwrap();
    let env = |_: &str| None;
    default_registry().load_config(
        &Sources {
            file: &file,
            env: &env,
            store: None,
        },
        uri,
    )
}

fn param(c: &ResolvedConfig) -> Option<&str> {
    c.provider.params.get("max_retries").map(String::as_str)
}

#[test]
fn llm_yaml_max_retries_reaches_params_and_the_uri_wins() {
    let yaml = "providers:\n  openai:\n    max_retries: 0\n";
    let k = fake_key();
    let c = load(yaml, &format!("openai://m?api_key={k}")).unwrap();
    assert_eq!(param(&c), Some("0"));
    let c = load(yaml, &format!("openai://m?api_key={k}&max_retries=4")).unwrap();
    assert_eq!(param(&c), Some("4"));
    let c = load(
        "providers:\n  openai:\n    model: x\n",
        &format!("openai://m?api_key={k}"),
    )
    .unwrap();
    assert_eq!(param(&c), None, "unset stays unset");
}

#[test]
fn invalid_llm_yaml_max_retries_fails_load_config() {
    let k = fake_key();
    for bad in ["-2", "x", "1.5"] {
        let yaml = format!("providers:\n  openai:\n    max_retries: \"{bad}\"\n");
        let e = load(&yaml, &format!("openai://m?api_key={k}")).unwrap_err();
        assert_eq!(
            e.to_string(),
            format!("llm: openai: max_retries must be a non-negative integer, got \"{bad}\"")
        );
    }
    // An invalid URI value fails too, whatever the file says.
    let e = load("", &format!("openai://m?api_key={k}&max_retries=x")).unwrap_err();
    assert!(e.to_string().contains("max_retries must be"), "{e}");
}

#[test]
fn invalid_uri_max_retries_fails_adapter_construction() {
    let k = fake_key();
    for uri in [
        format!("openai://m?api_key={k}&max_retries=x"),
        format!("anthropic://m?api_key={k}&max_retries=-1"),
        format!("routellm://m?api_key={k}&max_retries=1.5"),
    ] {
        let e = default_registry()
            .resolve(&uri)
            .err()
            .expect(&uri)
            .to_string();
        assert!(
            e.contains("max_retries must be a non-negative integer"),
            "{uri}: {e}"
        );
    }
    let e = default_registry()
        .resolve(&format!("openai://m?api_key={k}&max_retries=x"))
        .err()
        .unwrap()
        .to_string();
    assert_eq!(
        e,
        "openai: max_retries must be a non-negative integer, got \"x\""
    );
}

#[test]
fn spec_params_carry_max_retries() {
    let k = fake_key();
    let s = Spec {
        scheme: "openai".into(),
        model: "m".into(),
        api_key: k,
        params: [("max_retries".to_string(), "x".to_string())].into(),
        ..Spec::default()
    };
    let e = default_registry()
        .resolve_spec(&s)
        .err()
        .unwrap()
        .to_string();
    assert!(e.contains("max_retries must be"), "{e}");
}

/// Requests a `scheme` adapter sends against a 500 server for `uri`'s
/// `max_retries` suffix, and how long the call took.
async fn attempts(scheme: &str, suffix: &str, canned: Canned) -> (usize, Duration) {
    let srv = serve(vec![canned]).await;
    let uri = format!(
        "{scheme}://m?api_key={}&base_url={}{suffix}",
        fake_key(),
        srv.url
    );
    let p = default_registry().resolve(&uri).unwrap();
    let t = Instant::now();
    assert!(p.complete(&hi()).await.is_err());
    (srv.attempts(), t.elapsed())
}

#[tokio::test]
async fn zero_sends_once_without_sleeping() {
    for scheme in ["openai", "anthropic", "routellm"] {
        let plain = Canned::json(500, "{}");
        let (n, took) = attempts(scheme, "&max_retries=0", plain).await;
        assert_eq!(n, 1, "{scheme}");
        assert!(took < Duration::from_millis(300), "{scheme}: {took:?}");
    }
}

#[tokio::test]
async fn one_sends_twice_and_unset_keeps_the_default() {
    for scheme in ["openai", "anthropic", "routellm"] {
        let (n, _) = attempts(scheme, "&max_retries=1", quick_500()).await;
        assert_eq!(n, 2, "{scheme}");
        let (n, _) = attempts(scheme, "", quick_500()).await;
        assert_eq!(n, 3, "{scheme}: default is 2 retries");
    }
}

#[tokio::test]
async fn builder_outranks_the_param() {
    use hop_top_kit::llm::openai::Adapter;
    let srv = serve(vec![quick_500()]).await;
    let mut c = ResolvedConfig {
        provider: ProviderConfig {
            api_key: fake_key(),
            base_url: srv.url.clone(),
            model: "m".into(),
            ..ProviderConfig::default()
        },
        ..ResolvedConfig::default()
    };
    c.uri.scheme = "openai".into();
    c.provider.params.insert("max_retries".into(), "0".into());
    let a = Adapter::builder(c).max_retries(1).build().unwrap();
    assert!(a.complete(&hi()).await.is_err());
    assert_eq!(srv.attempts(), 2);
}
