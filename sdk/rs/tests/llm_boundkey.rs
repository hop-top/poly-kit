//! A bound scheme's hosted key goes to its default endpoint only: Go
//! `Declaration.KeyBoundToDefault` (go/ai/llm/boundkey_test.go). Every
//! environment is an in-memory map and every server a loopback one, so
//! nothing reads the host's llm.yaml or leaves the machine. Keys are
//! built at runtime, never literal.

#![cfg(feature = "llm")]

#[cfg(feature = "llm-openai")]
mod llm_support;

use std::collections::BTreeMap;
use std::sync::Arc;

use hop_top_kit::llm::{
    BoxFuture, Capability, ConfigFile, Declaration, Provider, Registry, SecretStore, Sources,
    FALLBACK_ENV_KEY,
};

fn hosted() -> String {
    ["fake", "bound", "hosted", "key", "must", "not", "leak"].join("-")
}

fn own() -> String {
    ["fake", "bound", "endpoint", "key"].join("-")
}

struct Stub;
impl Provider for Stub {
    fn capabilities(&self) -> &'static [Capability] {
        &[]
    }
}

/// `boundkey` keeps its hosted key (BOUNDKEY_API_KEY, LLM_API_KEY) for
/// its default endpoint; `plainkey`, declared alike but not bound, does
/// not.
fn registry() -> Registry {
    let r = Registry::new();
    let factory: hop_top_kit::llm::Factory = Arc::new(|_| Ok(Box::new(Stub) as Box<dyn Provider>));
    r.register(
        "boundkey",
        factory.clone(),
        Declaration {
            base_url: "https://api.boundkey.test/v1".into(),
            key_bound_to_default: true,
            ..Declaration::default()
        },
    )
    .unwrap();
    r.register(
        "plainkey",
        factory,
        Declaration {
            base_url: "https://api.plainkey.test/v1".into(),
            ..Declaration::default()
        },
    )
    .unwrap();
    r
}

const LOOP: &str = "http://127.0.0.1:9/v1";

fn env_map(env_base: &str) -> BTreeMap<String, String> {
    let mut m = BTreeMap::new();
    m.insert("BOUNDKEY_API_KEY".into(), hosted());
    m.insert("PLAINKEY_API_KEY".into(), hosted());
    m.insert("MY_COMPAT_KEY".into(), own());
    m.insert(FALLBACK_ENV_KEY.into(), hosted());
    if !env_base.is_empty() {
        m.insert("LLM_BASE_URL".into(), env_base.into());
    }
    m
}

fn with_src<T>(
    r: &Registry,
    yaml: &str,
    env: &BTreeMap<String, String>,
    f: impl FnOnce(&Registry, &Sources<'_>) -> T,
) -> T {
    let file = ConfigFile::parse(yaml).unwrap();
    let env = env.clone();
    let env = move |k: &str| env.get(k).cloned();
    let src = Sources {
        file: &file,
        env: &env,
        store: None,
    };
    f(r, &src)
}

/// A bound scheme's hosted key goes to its default endpoint only; a
/// custom endpoint, loopback included, gets only an explicit key.
#[test]
fn hosted_key_only_on_default_endpoint() {
    struct Case {
        name: &'static str,
        yaml: String,
        env_base: &'static str,
        uri: String,
        want: String, // "" = no key
    }
    let case = |name, yaml: &str, env_base, uri: &str, want: String| Case {
        name,
        yaml: yaml.to_string(),
        env_base,
        uri: uri.to_string(),
        want,
    };
    let h = hosted();
    let o = own();
    let loop_uri = format!("boundkey://m?base_url={LOOP}");
    let cases = vec![
        case("no endpoint", "", "", "boundkey://m", h.clone()),
        case(
            "default as base_url",
            "",
            "",
            "boundkey://m?base_url=https://api.boundkey.test/v1",
            h.clone(),
        ),
        case(
            "same origin, other path",
            "",
            "",
            "boundkey://m?base_url=https://API.boundkey.test:443/other",
            h.clone(),
        ),
        case(
            "LLM_BASE_URL same origin",
            "",
            "https://api.boundkey.test",
            "boundkey://m",
            h.clone(),
        ),
        case(
            "llm.yaml base_url same origin",
            "providers:\n  boundkey:\n    base_url: https://api.boundkey.test/v1\n",
            "",
            "boundkey://m",
            h.clone(),
        ),
        case("URI base_url loopback", "", "", &loop_uri, String::new()),
        case(
            "URI host loopback",
            "",
            "",
            "boundkey://localhost:8000/m",
            String::new(),
        ),
        case(
            "LLM_BASE_URL loopback",
            "",
            LOOP,
            "boundkey://m",
            String::new(),
        ),
        case(
            "llm.yaml base_url loopback",
            &format!("providers:\n  boundkey:\n    base_url: {LOOP}\n"),
            "",
            "boundkey://m",
            String::new(),
        ),
        case(
            "llm.yaml base_url remote",
            "providers:\n  boundkey:\n    base_url: https://llm.corp.test/v1\n",
            "",
            "boundkey://m",
            String::new(),
        ),
        case(
            "URI base_url remote https",
            "",
            "",
            "boundkey://m?base_url=https://llm.corp.test/v1",
            String::new(),
        ),
        case(
            "api_key_env on custom endpoint",
            "providers:\n  boundkey:\n    api_key_env: MY_COMPAT_KEY\n",
            "",
            &loop_uri,
            o.clone(),
        ),
        case(
            "llm.yaml api_key on custom endpoint",
            &format!("providers:\n  boundkey:\n    api_key: {o}\n"),
            "",
            &loop_uri,
            o.clone(),
        ),
        case(
            "non-bound scheme, loopback base_url",
            "",
            "",
            &format!("plainkey://m?base_url={LOOP}"),
            h.clone(),
        ),
        case(
            "non-bound scheme, LLM_BASE_URL",
            "",
            LOOP,
            "plainkey://m",
            h.clone(),
        ),
    ];
    assert_eq!(cases.len(), 15);
    let r = registry();
    for tc in &cases {
        let env = env_map(tc.env_base);
        // no key for a custom endpoint is no error
        let cfg = with_src(&r, &tc.yaml, &env, |r, src| r.load_config(src, &tc.uri))
            .unwrap_or_else(|e| panic!("{}: {e}", tc.name));
        assert_eq!(cfg.provider.api_key, tc.want, "{}", tc.name);

        let got = with_src(&r, &tc.yaml, &env, |r, src| r.apply_api_key(src, &tc.uri))
            .unwrap_or_else(|e| panic!("{}: {e}", tc.name));
        if tc.want.is_empty() {
            assert_eq!(got, tc.uri, "{}", tc.name);
        } else {
            assert!(got.contains(&format!("api_key={}", tc.want)), "{}", tc.name);
        }
        assert!(!got.contains(&format!("{h}&")), "{}", tc.name);

        let res = with_src(&r, &tc.yaml, &env, |r, src| r.resolve_api_key(src, &tc.uri))
            .unwrap_or_else(|e| panic!("{}: {e}", tc.name));
        assert_eq!(res.found(), !tc.want.is_empty(), "{}", tc.name);
    }
}

/// A key in the URI itself outranks everything on a custom endpoint.
#[test]
fn uri_key_on_custom_endpoint() {
    let r = registry();
    let uri = format!("boundkey://m?api_key={}&base_url={LOOP}", own());
    let env = env_map("");
    let got = with_src(&r, "", &env, |r, src| r.apply_api_key(src, &uri)).unwrap();
    assert_eq!(got, uri);
    let cfg = with_src(&r, "", &env, |r, src| r.load_config(src, &uri)).unwrap();
    assert_eq!(cfg.provider.api_key, own());
}

/// api_key_env also names the key on the default endpoint, ahead of the
/// scheme's own variable.
#[test]
fn api_key_env_applies_on_default_endpoint() {
    let r = registry();
    let mut env = env_map("");
    env.remove(FALLBACK_ENV_KEY);
    env.remove("BOUNDKEY_API_KEY");
    let yaml = "providers:\n  boundkey:\n    api_key_env: MY_COMPAT_KEY\n";
    let cfg = with_src(&r, yaml, &env, |r, src| r.load_config(src, "boundkey://m")).unwrap();
    assert_eq!(cfg.provider.api_key, own());
}

/// The secret store holds the hosted key too: a custom endpoint is not
/// lent it from there either.
#[test]
fn store_key_not_lent_to_custom_endpoint() {
    struct Store;
    impl SecretStore for Store {
        fn get(&self, name: &str) -> Result<Option<String>, String> {
            Ok((name == "BOUNDKEY_API_KEY").then(hosted))
        }
    }
    let r = registry();
    let file = ConfigFile::default();
    let env = |_: &str| None;
    let src = Sources {
        file: &file,
        env: &env,
        store: Some(&Store),
    };
    let custom = format!("boundkey://m?base_url={LOOP}");
    assert_eq!(r.load_config(&src, &custom).unwrap().provider.api_key, "");
    assert_eq!(
        r.load_config(&src, "boundkey://m")
            .unwrap()
            .provider
            .api_key,
        hosted()
    );
}

/// The async path asks the same names: a custom endpoint asks the store
/// for none of the hosted ones.
#[tokio::test]
async fn async_store_not_asked_hosted_names_on_custom_endpoint() {
    use hop_top_kit::llm::AsyncSecretStore;
    use std::sync::Mutex;
    struct Store(Mutex<Vec<String>>);
    impl AsyncSecretStore for Store {
        fn get<'a>(&'a self, name: &'a str) -> BoxFuture<'a, Result<Option<String>, String>> {
            self.0.lock().unwrap().push(name.to_string());
            Box::pin(async move { Ok((name == "BOUNDKEY_API_KEY").then(hosted)) })
        }
    }
    let r = registry();
    let file = ConfigFile::default();
    let env = |_: &str| None;
    let src = Sources {
        file: &file,
        env: &env,
        store: None,
    };
    let store = Store(Mutex::new(Vec::new()));
    let cfg = r
        .load_config_async(&src, &store, &format!("boundkey://m?base_url={LOOP}"))
        .await
        .unwrap();
    assert_eq!(cfg.provider.api_key, "");
    assert!(store.0.lock().unwrap().is_empty());
    let cfg = r
        .load_config_async(&src, &store, "boundkey://m")
        .await
        .unwrap();
    assert_eq!(cfg.provider.api_key, hosted());
}

#[cfg(feature = "llm-openai")]
mod openai {
    use super::*;
    use hop_top_kit::llm::{default_registry, Message, Request};

    use crate::llm_support::{serve, Canned};

    /// Every scheme the openai adapter registers is bound (Go
    /// `openai.declaration`).
    #[test]
    fn openai_family_schemes_are_bound() {
        let r = default_registry();
        let custom_suffix = format!("?base_url={LOOP}");
        for s in hop_top_kit::llm::openai::SCHEMES {
            let mut env = env_map("");
            let var = format!("{}_API_KEY", s.to_ascii_uppercase());
            env.insert(var, hosted());
            let custom = with_src(r, "", &env, |r, src| {
                r.load_config(src, &format!("{s}://m{custom_suffix}"))
            })
            .unwrap();
            assert_eq!(custom.provider.api_key, "", "{s}: custom endpoint");
            let via_env = with_src(r, "", &env_map(LOOP), |r, src| {
                r.load_config(src, &format!("{s}://m"))
            })
            .unwrap();
            assert_eq!(via_env.provider.api_key, "", "{s}: LLM_BASE_URL");
            if *s != "lmstudio" {
                let hosted_cfg = with_src(r, "", &env, |r, src| {
                    r.load_config(src, &format!("{s}://m"))
                })
                .unwrap();
                assert_eq!(hosted_cfg.provider.api_key, hosted(), "{s}: default");
            }
        }
    }

    fn hi() -> Request {
        Request {
            messages: vec![Message::user("Hi")],
            ..Request::default()
        }
    }

    fn ok_body() -> String {
        serde_json::json!({
            "id": "x", "object": "chat.completion", "created": 1, "model": "m",
            "choices": [{"index": 0, "message": {"role": "assistant", "content": "ok"}, "finish_reason": "stop"}],
            "usage": {"prompt_tokens": 1, "completion_tokens": 1, "total_tokens": 2},
        })
        .to_string()
    }

    /// URI to provider the way an adopter does it: apply the key, then
    /// resolve.
    async fn send(yaml: &str, env: &BTreeMap<String, String>, uri_for: impl Fn(&str) -> String) {
        let srv = serve(vec![Canned::json(200, &ok_body())]).await;
        let uri = uri_for(&srv.url);
        let r = default_registry();
        let applied = with_src(r, yaml, env, |r, src| r.apply_api_key(src, &uri)).unwrap();
        r.resolve(&applied).unwrap().complete(&hi()).await.unwrap();
        let got = srv.only();
        match (yaml.is_empty(), got.header("authorization")) {
            (true, auth) => {
                assert_eq!(auth, None, "hosted key sent to a custom server");
                assert!(!format!("{:?}", got.headers).contains(&hosted()));
            }
            (false, auth) => {
                assert_eq!(auth, Some(format!("Bearer {}", own()).as_str()));
            }
        }
    }

    #[tokio::test]
    async fn wire_hosted_key_not_sent_to_custom_server() {
        for var in ["OPENAI_API_KEY", FALLBACK_ENV_KEY] {
            let mut env = BTreeMap::new();
            env.insert(var.to_string(), hosted());
            send("", &env, |url| format!("openai://m?base_url={url}/v1")).await;
        }
    }

    #[tokio::test]
    async fn wire_api_key_env_sent_to_custom_server() {
        let mut env = BTreeMap::new();
        env.insert("OPENAI_API_KEY".to_string(), hosted());
        env.insert("MY_COMPAT_KEY".to_string(), own());
        let yaml = "providers:\n  openai:\n    api_key_env: MY_COMPAT_KEY\n";
        send(yaml, &env, |url| format!("openai://m?base_url={url}/v1")).await;
    }
}
