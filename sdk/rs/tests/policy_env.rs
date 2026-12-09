//! Fail-closed principal resolution. Own file: it mutates the process
//! environment, so one test owns both variables.
#![cfg(all(feature = "policy", not(target_arch = "wasm32")))]

use hop_top_kit::bus::{Context, Event};
use hop_top_kit::policy::{
    default_principal_resolver, parse_config, with_principal, Engine, Principal,
    REASON_PRINCIPAL_RESOLUTION,
};

const ADMIN_ONLY: &str = r#"policies:
  - name: admin-only
    on: kit.runtime.entity.pre_validated
    when: 'principal.role == "admin"'
    effect: allow
    otherwise: deny
    message: admin only
"#;

const OTHER_TOPIC: &str = r#"policies:
  - name: other-topic
    on: kit.runtime.entity.pre_persisted
    when: 'principal.role == "admin"'
    effect: allow
    otherwise: deny
"#;

fn event() -> Event {
    Event::new(
        "kit.runtime.entity.pre_validated",
        "test",
        serde_json::json!({}),
    )
}

#[test]
fn fail_closed() {
    // SAFETY: this file holds the only test, so nothing reads the
    // environment concurrently.
    unsafe {
        std::env::set_var("KIT_POLICY_ROLE", "admin");
        std::env::set_var("USER", "mallory");
    }

    // Default: the env grants nothing.
    let got = default_principal_resolver(&Context::background());
    assert_eq!(got.role, "");
    assert_eq!(got.id, "");
    assert_eq!(got.source, "none");
    let cfg = parse_config(ADMIN_ONLY.as_bytes()).unwrap();
    let eng = Engine::with_cel(&cfg).unwrap();
    assert!(eng.on_event(&Context::background(), &event()).is_err());

    // Opt-in: env role is honoured, source "env".
    let eng = Engine::builder().cel().env_principal().build(&cfg).unwrap();
    assert!(eng.on_event(&Context::background(), &event()).is_ok());

    // Opt-in refused in server mode, either order.
    assert!(Engine::builder()
        .cel()
        .env_principal()
        .server_mode()
        .build(&cfg)
        .is_err());
    assert!(Engine::builder()
        .cel()
        .server_mode()
        .env_principal()
        .build(&cfg)
        .is_err());
    assert!(Engine::builder().cel().server_mode().build(&cfg).is_ok());

    // A resolution error denies even when no rule matches the topic.
    let cfg = parse_config(OTHER_TOPIC.as_bytes()).unwrap();
    let eng = Engine::with_cel(&cfg).unwrap();
    let ctx = with_principal(
        &Context::background(),
        Principal {
            role: "admin".into(),
            err: Some("membership lookup down".into()),
            ..Principal::default()
        },
    );
    let denied = eng.on_event(&ctx, &event()).unwrap_err();
    assert_eq!(denied.policy_name, REASON_PRINCIPAL_RESOLUTION);
    assert!(denied.message.contains("membership lookup down"));
    assert!(eng.on_event(&Context::background(), &event()).is_ok());
}
