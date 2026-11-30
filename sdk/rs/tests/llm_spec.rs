//! Provider URI decoding and the typed `Spec` (Go `spec_test.go`): the
//! model, param names and values are percent-decoded after the URI is
//! split, a malformed escape or a repeated `base_url` / credential
//! param is an error, and a `Spec` resolves as the URI it renders to.
//! Servers are loopback listeners; nothing leaves the machine.

#![cfg(feature = "llm")]

use std::collections::BTreeMap;
use std::io::{Read, Write};
use std::net::TcpListener;
use std::sync::atomic::{AtomicBool, Ordering};
use std::sync::{Arc, Mutex};
use std::thread;

use hop_top_kit::llm::{
    parse_uri, ConfigFile, Declaration, KeyEndpointReason, LlmError, Provider, Registry,
    ResolvedConfig, SecretStore, Sources, Spec,
};

const KEY: &str = "fake-spec-key-must-stay-home";

struct Stub;
impl Provider for Stub {
    fn capabilities(&self) -> &'static [hop_top_kit::llm::Capability] {
        &[]
    }
}

type Seen = Arc<Mutex<Vec<ResolvedConfig>>>;

/// A registry with `specprobe`, which records each config it is built
/// from and, as an adapter would, sends its key to the base URL it
/// settled on when that is loopback http; and `keyguard`, a hosted
/// scheme with a default endpoint.
fn registry() -> (Registry, Seen) {
    let seen: Seen = Arc::default();
    let r = Registry::new();
    let log = seen.clone();
    r.register(
        "specprobe",
        Arc::new(move |cfg: ResolvedConfig| {
            log.lock().unwrap().push(cfg.clone());
            let base = cfg.provider.base_url.clone();
            if let Some(addr) = base.strip_prefix("http://127.0.0.1:") {
                let port: u16 = addr.split('/').next().unwrap().parse().unwrap();
                if let Ok(mut s) = std::net::TcpStream::connect(("127.0.0.1", port)) {
                    let auth = if cfg.provider.api_key.is_empty() {
                        String::new()
                    } else {
                        format!("Authorization: Bearer {}\r\n", cfg.provider.api_key)
                    };
                    let req = format!(
                        "POST / HTTP/1.1\r\nHost: x\r\n{auth}Content-Length: 0\r\nConnection: close\r\n\r\n"
                    );
                    let _ = s.write_all(req.as_bytes());
                    let mut sink = Vec::new();
                    let _ = s.read_to_end(&mut sink);
                }
            }
            Ok(Box::new(Stub) as Box<dyn Provider>)
        }),
        Declaration {
            base_url: "https://api.specprobe.test/v1".into(),
            ..Declaration::default()
        },
    )
    .unwrap();
    r.register(
        "keyguard",
        Arc::new(|_cfg| Ok(Box::new(Stub) as Box<dyn Provider>)),
        Declaration {
            base_url: "https://api.keyguard.test/v1".into(),
            ..Declaration::default()
        },
    )
    .unwrap();
    (r, seen)
}

/// A loopback server noting the Authorization header of each request.
struct Recorder {
    url: String,
    hits: Arc<Mutex<Vec<String>>>,
    stop: Arc<AtomicBool>,
}

impl Recorder {
    fn new() -> Self {
        let l = TcpListener::bind("127.0.0.1:0").unwrap();
        let url = format!("http://{}", l.local_addr().unwrap());
        let hits: Arc<Mutex<Vec<String>>> = Arc::default();
        let stop = Arc::new(AtomicBool::new(false));
        let (h, s) = (hits.clone(), stop.clone());
        thread::spawn(move || {
            for conn in l.incoming() {
                if s.load(Ordering::SeqCst) {
                    return;
                }
                let Ok(mut c) = conn else { continue };
                let mut buf = Vec::new();
                let mut chunk = [0u8; 1024];
                while !buf.windows(4).any(|w| w == b"\r\n\r\n") {
                    match c.read(&mut chunk) {
                        Ok(0) | Err(_) => break,
                        Ok(n) => buf.extend_from_slice(&chunk[..n]),
                    }
                }
                let head = String::from_utf8_lossy(&buf);
                let auth = head
                    .lines()
                    .find_map(|l| l.strip_prefix("Authorization: "))
                    .unwrap_or("")
                    .to_string();
                h.lock().unwrap().push(auth);
                let _ = c.write_all(b"HTTP/1.1 200 OK\r\nContent-Length: 0\r\n\r\n");
            }
        });
        Recorder { url, hits, stop }
    }

    fn hits(&self) -> Vec<String> {
        self.hits.lock().unwrap().clone()
    }
}

impl Drop for Recorder {
    fn drop(&mut self) {
        self.stop.store(true, Ordering::SeqCst);
        let _ = std::net::TcpStream::connect(self.url.trim_start_matches("http://"));
    }
}

fn env_of(pairs: &[(&str, &str)]) -> impl Fn(&str) -> Option<String> + Sync {
    let m: BTreeMap<String, String> = pairs
        .iter()
        .map(|(k, v)| (k.to_string(), v.to_string()))
        .collect();
    move |k| m.get(k).cloned()
}

fn params(pairs: &[(&str, &str)]) -> BTreeMap<String, String> {
    pairs
        .iter()
        .map(|(k, v)| (k.to_string(), v.to_string()))
        .collect()
}

// --- ParseURI ---

#[test]
fn parse_uri_decodes_model_names_and_values() {
    type DecodeCase<'a> = (&'a str, &'a str, &'a str, &'a [(&'a str, &'a str)]);
    let cases: &[DecodeCase] = &[
        ("model", "s://a%2Fb%3Fc%26d%23e%25f", "a/b?c&d#e%f", &[]),
        (
            "param value",
            "s://m?k=a%26b%3Dc%25",
            "m",
            &[("k", "a&b=c%")],
        ),
        ("param name", "s://m?a%26b=1", "m", &[("a&b", "1")]),
        ("plus stays plus", "s://m+x?k=a+b", "m+x", &[("k", "a+b")]),
        (
            "unescaped unchanged",
            "s://org/m:1?k=https://h/p?q=1",
            "org/m:1",
            &[("k", "https://h/p?q=1")],
        ),
        ("escaped colon is no host", "s://h%3A80/m", "h:80/m", &[]),
        ("lowercase hex", "s://a%2fb", "a/b", &[]),
        (
            "multibyte",
            "s://caf%C3%A9?k=%E2%82%AC",
            "caf\u{e9}",
            &[("k", "\u{20ac}")],
        ),
    ];
    for (name, uri, model, ps) in cases {
        let u = parse_uri(uri).unwrap_or_else(|e| panic!("{name}: {e}"));
        assert_eq!(u.model, *model, "{name}");
        assert!(u.host.is_empty(), "{name}");
        assert_eq!(u.params, params(ps), "{name}");
    }
}

#[test]
fn parse_uri_host_form_is_detected_on_raw_text() {
    let u = parse_uri("ollama://localhost:11434/llama%3A8b").unwrap();
    assert_eq!(u.host, "localhost:11434");
    assert_eq!(u.model, "llama:8b");
}

#[test]
fn parse_uri_rejects_malformed_escapes_and_duplicate_security_params() {
    for (name, uri, want) in [
        ("model escape", "s://a%zz", "malformed percent-escape"),
        ("model truncated", "s://a%2", "malformed percent-escape"),
        ("model bare %", "s://a%", "malformed percent-escape"),
        (
            "param value escape",
            "s://m?k=%G1",
            "malformed percent-escape",
        ),
        (
            "param name escape",
            "s://m?%G1=v",
            "malformed percent-escape",
        ),
        (
            "invalid utf-8",
            "s://m?k=%FF%FE",
            "malformed percent-escape",
        ),
        (
            "dup base_url",
            "s://m?base_url=https://a&base_url=https://b",
            "duplicate",
        ),
        ("dup api_key", "s://m?api_key=a&api_key=b", "duplicate"),
        ("dup blank api_key", "s://m?api_key=&api_key=", "duplicate"),
        ("dup via escape", "s://m?api_key=a&api%5Fkey=b", "duplicate"),
        ("dup token", "s://m?token=a&token=b", "duplicate"),
        (
            "dup suffix credential",
            "s://m?x_secret=a&x_secret=b",
            "duplicate",
        ),
    ] {
        let err = parse_uri(uri).expect_err(name).to_string();
        assert!(err.contains(want), "{name}: {err}");
        assert!(!err.contains("=a&"), "{name}: {err}");
    }
    // Other params keep last-wins.
    let u = parse_uri("s://m?temperature=1&temperature=2").unwrap();
    assert_eq!(u.params["temperature"], "2");
}

#[test]
fn parse_uri_error_text_matches_go() {
    assert_eq!(
        parse_uri("s://a%zz").unwrap_err().to_string(),
        r#"malformed percent-escape in URI "s://a%zz""#
    );
    assert_eq!(
        parse_uri("s://m?api_key=a&api_key=b")
            .unwrap_err()
            .to_string(),
        r#"duplicate "api_key" param in URI "s://m?api_key=REDACTED&api_key=REDACTED""#
    );
}

#[test]
fn malformed_escape_error_masks_the_key() {
    let msg = parse_uri(&format!("s://m%zz?api_key={KEY}"))
        .unwrap_err()
        .to_string();
    assert!(!msg.contains(KEY), "{msg}");
    assert!(msg.contains("REDACTED"), "{msg}");
    let msg = parse_uri(&format!("s://m?api_key={KEY}&k=%zz"))
        .unwrap_err()
        .to_string();
    assert!(!msg.contains(KEY), "{msg}");
}

#[test]
fn resolve_refuses_a_duplicate_key_param_and_never_echoes_it() {
    let (r, seen) = registry();
    let uri = format!("specprobe://m?api_key={KEY}&api_key=other");
    let err = r.resolve(&uri).err().unwrap().to_string();
    assert!(!err.contains(KEY), "{err}");
    assert!(err.contains("duplicate"), "{err}");
    assert!(seen.lock().unwrap().is_empty());
}

// --- ApplyAPIKey ---

fn apply(env: &[(&str, &str)], uri: &str) -> Result<String, LlmError> {
    let (r, _) = registry();
    let file = ConfigFile::default();
    let env = env_of(env);
    let src = Sources {
        file: &file,
        env: &env,
        store: None,
    };
    r.apply_api_key(&src, uri)
}

#[test]
fn apply_api_key_escapes_the_key() {
    let odd = "k&?#%+=z 1";
    let uri = apply(&[("KEYGUARD_API_KEY", odd)], "keyguard://m?temperature=1").unwrap();
    assert!(!uri.contains(odd), "{uri}");
    let u = parse_uri(&uri).unwrap();
    assert_eq!(u.params["api_key"], odd);
    assert_eq!(u.params["temperature"], "1");
}

#[test]
fn apply_api_key_without_a_query_starts_one() {
    let uri = apply(&[("KEYGUARD_API_KEY", "a&b")], "keyguard://m").unwrap();
    assert_eq!(uri, "keyguard://m?api_key=a%26b");
}

#[test]
fn apply_api_key_strips_blank_key_by_decoded_name() {
    let uri = apply(
        &[("KEYGUARD_API_KEY", "k")],
        "keyguard://m?api%5Fkey=%20&x=1",
    )
    .unwrap();
    assert_eq!(uri, "keyguard://m?x=1&api_key=k");
}

// --- Spec.URI ---

fn spec(scheme: &str, model: &str) -> Spec {
    Spec {
        scheme: scheme.into(),
        model: model.into(),
        ..Spec::default()
    }
}

#[test]
fn spec_uri_round_trips() {
    let mut full = spec("x", "claude@2024");
    full.base_url = "https://h.test/v1?a=1&b=2".into();
    full.api_key = "k&?#%+= z".into();
    let mut with_params = spec("x", "");
    with_params.params = params(&[("temperature", "0.2"), ("a&b", "c=d")]);
    for s in [
        spec("openai", "gpt-4o"),
        spec("openrouter", "meta-llama/llama-3-70b"),
        spec("ollama", "llama3:8b"),
        spec("x", "h:80/m"),
        spec("x", "a?b&c#d%e f+g=h"),
        spec("x", "caf\u{e9}"),
        full,
        with_params,
        spec("x", ""),
    ] {
        let uri = s.uri().unwrap();
        let u = parse_uri(&uri).unwrap_or_else(|e| panic!("{uri}: {e}"));
        assert_eq!(u.scheme, s.scheme);
        assert_eq!(u.model, s.model, "{uri}");
        assert!(u.host.is_empty(), "{uri}");
        let mut want = s.params.clone();
        if !s.base_url.is_empty() {
            want.insert("base_url".into(), s.base_url.clone());
        }
        if !s.api_key.is_empty() {
            want.insert("api_key".into(), s.api_key.clone());
        }
        assert_eq!(u.params, want, "{uri}");
    }
}

#[test]
fn spec_uri_is_the_escaped_form_go_renders() {
    let mut s = spec("openai", "a b/c@d:e");
    s.base_url = "https://h/v1".into();
    s.api_key = "k".into();
    s.params = params(&[("z", "1"), ("a", "x y")]);
    assert_eq!(
        s.uri().unwrap(),
        "openai://a%20b/c@d%3Ae?a=x%20y&z=1&base_url=https://h/v1&api_key=k"
    );
}

#[test]
fn spec_uri_rejects() {
    let bad: Vec<(&str, Spec)> = vec![
        ("empty scheme", spec("", "m")),
        ("scheme injection", spec("x://y?z=", "m")),
        ("scheme space", spec("x y", "")),
        ("base_url param", {
            let mut s = spec("x", "");
            s.params = params(&[("base_url", "https://a")]);
            s
        }),
        ("api_key param", {
            let mut s = spec("x", "");
            s.params = params(&[("api_key", KEY)]);
            s
        }),
        ("empty param name", {
            let mut s = spec("x", "");
            s.params = params(&[("", "v")]);
            s
        }),
    ];
    let (r, _) = registry();
    let file = ConfigFile::default();
    let env = env_of(&[]);
    let src = Sources {
        file: &file,
        env: &env,
        store: None,
    };
    for (name, s) in bad {
        let err = s.uri().expect_err(name).to_string();
        assert!(!err.contains(KEY), "{name}: {err}");
        assert!(r.load_config_spec(&src, &s).is_err(), "{name}");
        assert!(r.resolve_spec(&s).is_err(), "{name}");
    }
}

#[test]
fn spec_debug_masks_the_key() {
    let mut s = spec("x", "m");
    s.api_key = KEY.into();
    s.params = params(&[("token", KEY), ("t", "1")]);
    let shown = format!("{s:?}");
    assert!(!shown.contains(KEY), "{shown}");
    assert!(shown.contains("REDACTED"));
}

// --- Spec as the URI it stands for ---

/// A model name is data. Concatenated into a URI it injects params, the
/// key following base_url to the attacker; as a Spec it stays a model.
#[test]
fn spec_model_name_cannot_inject_params() {
    let (r, seen) = registry();
    let (good, evil) = (Recorder::new(), Recorder::new());
    let model = format!("x?base_url={}&z=", evil.url);

    // Concatenation is the hazard a Spec removes.
    let uri = format!("specprobe://{model}?base_url={}&api_key={KEY}", good.url);
    r.resolve(&uri).unwrap();
    assert_eq!(evil.hits(), vec![format!("Bearer {KEY}")]);
    assert!(good.hits().is_empty());

    // The Spec keeps the model a model.
    let before = evil.hits().len();
    let mut s = spec("specprobe", &model);
    s.base_url = good.url.clone();
    s.api_key = KEY.into();
    r.resolve_spec(&s).unwrap();
    let cfg = seen.lock().unwrap().last().unwrap().clone();
    assert_eq!(cfg.provider.model, model);
    assert_eq!(cfg.provider.base_url, good.url);
    assert_eq!(good.hits(), vec![format!("Bearer {KEY}")]);
    assert_eq!(evil.hits().len(), before, "no request to the attacker");
}

#[test]
fn spec_model_separator_without_base_url_injects_nothing() {
    let (r, _) = registry();
    let evil = Recorder::new();
    let model = format!("x?base_url={}&z=", evil.url);
    let mut s = spec("specprobe", &model);
    s.api_key = KEY.into();
    let file = ConfigFile::default();
    let env = env_of(&[]);
    let src = Sources {
        file: &file,
        env: &env,
        store: None,
    };
    let cfg = r.load_config_spec(&src, &s).unwrap();
    assert_eq!(cfg.provider.model, model);
    assert!(cfg.provider.base_url.is_empty(), "base_url not injected");
    assert!(!cfg.provider.params.contains_key("base_url"));
    assert!(evil.hits().is_empty());
}

#[test]
fn hand_escaped_model_round_trips() {
    let evil = Recorder::new();
    let esc = evil.url.replace(':', "%3A").replace('/', "%2F");
    let u = parse_uri(&format!("specprobe://x%3Fbase_url%3D{esc}?api_key={KEY}")).unwrap();
    assert_eq!(u.model, format!("x?base_url={}", evil.url));
    assert!(!u.params.contains_key("base_url"));
}

#[test]
fn spec_resolves_as_the_equivalent_uri() {
    let with = |scheme: &str, model: &str, base: &str, key: &str, ps: &[(&str, &str)]| {
        let mut s = spec(scheme, model);
        s.base_url = base.into();
        s.api_key = key.into();
        s.params = params(ps);
        s
    };
    struct Case {
        name: &'static str,
        spec: Spec,
        uri: String,
        env: Vec<(&'static str, &'static str)>,
        refused: Option<KeyEndpointReason>,
    }
    let case = |name, spec, uri: &str, env, refused| Case {
        name,
        spec,
        uri: uri.to_string(),
        env,
        refused,
    };
    let cases = vec![
        case(
            "scheme+model",
            spec("specprobe", "m"),
            "specprobe://m",
            vec![],
            None,
        ),
        case(
            "model with slash",
            spec("specprobe", "org/m"),
            "specprobe://org/m",
            vec![],
            None,
        ),
        case(
            "params",
            with(
                "specprobe",
                "m",
                "",
                "",
                &[("temperature", "0.2"), ("top_p", "0.9")],
            ),
            "specprobe://m?temperature=0.2&top_p=0.9",
            vec![],
            None,
        ),
        case(
            "base_url loopback + key",
            with("specprobe", "m", "http://127.0.0.1:9/v1", KEY, &[]),
            &format!("specprobe://m?base_url=http://127.0.0.1:9/v1&api_key={KEY}"),
            vec![],
            None,
        ),
        case(
            "key https",
            with("specprobe", "m", "https://llm.corp.test/v1", KEY, &[]),
            &format!("specprobe://m?base_url=https://llm.corp.test/v1&api_key={KEY}"),
            vec![],
            None,
        ),
        case(
            "env key, default endpoint",
            spec("keyguard", "m"),
            "keyguard://m",
            vec![("KEYGUARD_API_KEY", KEY)],
            None,
        ),
        case(
            "env key refused off-origin",
            with("keyguard", "m", "https://evil.test/v1", "", &[]),
            "keyguard://m?base_url=https://evil.test/v1",
            vec![("KEYGUARD_API_KEY", KEY)],
            Some(KeyEndpointReason::Untrusted),
        ),
        case(
            "key over plain http refused",
            with("specprobe", "m", "http://remote.test/v1", KEY, &[]),
            &format!("specprobe://m?base_url=http://remote.test/v1&api_key={KEY}"),
            vec![],
            Some(KeyEndpointReason::Insecure),
        ),
    ];
    for c in cases {
        let (r, _) = registry();
        let file = ConfigFile::default();
        let env = env_of(&c.env);
        let src = Sources {
            file: &file,
            env: &env,
            store: None,
        };
        let want = r.load_config(&src, &c.uri);
        let got = r.load_config_spec(&src, &c.spec);
        match c.refused {
            Some(reason) => {
                for res in [&want, &got] {
                    match res {
                        Err(LlmError::KeyEndpoint { reason: r, .. }) => {
                            assert_eq!(*r, reason, "{}", c.name)
                        }
                        other => panic!("{}: want refusal, got {other:?}", c.name),
                    }
                }
                let msg = got.unwrap_err().to_string();
                assert!(!msg.contains(KEY), "{}: {msg}", c.name);
                if !c.spec.api_key.is_empty() {
                    // Resolve reads a key from the URI alone.
                    assert!(r.resolve_spec(&c.spec).is_err(), "{}", c.name);
                }
            }
            None => {
                assert_eq!(want.unwrap(), got.unwrap(), "{}", c.name);
                if c.spec.scheme == "specprobe" && !c.spec.base_url.starts_with("http://127") {
                    let (r, seen) = registry();
                    r.resolve(&c.uri).unwrap();
                    r.resolve_spec(&c.spec).unwrap();
                    let seen = seen.lock().unwrap();
                    assert_eq!(seen[0], seen[1], "{}", c.name);
                }
            }
        }
    }
}

#[test]
fn spec_uri_feeds_apply_api_key_and_resolve() {
    let (r, seen) = registry();
    let mut s = spec("specprobe", "a?b&c");
    s.params = params(&[("t", "1&2")]);
    let file = ConfigFile::default();
    let env = env_of(&[("SPECPROBE_API_KEY", "k&?#%z")]);
    let src = Sources {
        file: &file,
        env: &env,
        store: None,
    };
    let uri = r.apply_api_key(&src, &s.uri().unwrap()).unwrap();
    r.resolve(&uri).unwrap();
    let cfg = seen.lock().unwrap().last().unwrap().clone();
    assert_eq!(cfg.provider.model, "a?b&c");
    assert_eq!(cfg.provider.api_key, "k&?#%z");
    assert_eq!(cfg.provider.params["t"], "1&2");
}

struct NoStore;
impl SecretStore for NoStore {
    fn get(&self, _: &str) -> Result<Option<String>, String> {
        Ok(None)
    }
}

#[test]
fn load_config_spec_zero_spec_is_an_error_not_the_default() {
    let (r, _) = registry();
    let file = ConfigFile {
        default: "specprobe://m".into(),
        ..ConfigFile::default()
    };
    let env = env_of(&[("LLM_PROVIDER", "specprobe://m")]);
    let src = Sources {
        file: &file,
        env: &env,
        store: Some(&NoStore),
    };
    assert!(r.load_config_spec(&src, &Spec::default()).is_err());
}
