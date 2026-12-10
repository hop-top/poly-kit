//! The dialer half of bus network streams over a real WebSocket, against
//! a scripted stream acceptor (`bus_network_support::stream_hub`): resume
//! after a drop, the gap signal, remote subscribe, the outbox and the
//! heartbeat watchdog. Go's `network_resume_test.go`, `network_stream_test.go`
//! and `network_reentry_test.go`, ported by name; the Go acceptor itself
//! runs in `bus_network_crosslang.rs` (kill and reconnect).

#![cfg(feature = "bus-network")]

mod bus_network_support;

use std::sync::atomic::{AtomicBool, AtomicU64, AtomicUsize, Ordering};
use std::sync::{mpsc, Arc, Mutex, PoisonError};
use std::time::Duration;

use bus_network_support::stream_hub::{HubOpts, StreamHub};
use bus_network_support::*;
use hop_top_kit::bus::network::{NetworkAdapter, NetworkError, NetworkOptions, OpenAuth};
use hop_top_kit::bus::stream::{RequestError, Scope, StreamPosition};
use hop_top_kit::bus::{Context, DynBus, Event};
use serde_json::{json, Value};

const FAIL_AFTER: Duration = Duration::from_secs(5);

/// One event a collector saw.
struct Got {
    topic: String,
    payload: Value,
    pos: Option<StreamPosition>,
}

impl Got {
    fn field(&self, name: &str) -> Value {
        self.payload[name].clone()
    }
}

/// Everything `pattern` delivers on `bus`, with stream positions.
struct Collector {
    rx: mpsc::Receiver<Got>,
}

fn collect(bus: &DynBus, pattern: &str) -> Collector {
    let (tx, rx) = mpsc::channel();
    let tx = Mutex::new(tx);
    bus.subscribe_ctx(pattern, move |ctx, e| {
        let _ = tx.lock().unwrap_or_else(PoisonError::into_inner).send(Got {
            topic: e.topic.as_str().to_string(),
            payload: e.payload.clone(),
            pos: StreamPosition::from_context(ctx),
        });
        Ok(())
    });
    Collector { rx }
}

impl Collector {
    fn next_topic(&self, want: &str) -> Got {
        let g = self
            .rx
            .recv_timeout(FAIL_AFTER)
            .unwrap_or_else(|_| panic!("timeout waiting for {want}"));
        assert_eq!(g.topic, want, "payload {}", g.payload);
        g
    }

    /// Nothing more arrives within a short settle.
    fn none(&self) {
        if let Ok(g) = self.rx.recv_timeout(Duration::from_millis(300)) {
            panic!("unexpected {} {}", g.topic, g.payload);
        }
    }
}

const CONNECTED: &str = "kit.runtime.link.connected";
const DISCONNECTED: &str = "kit.runtime.link.disconnected";
const INVALIDATED: &str = "kit.runtime.stream.invalidated";

fn fast() -> NetworkOptions {
    NetworkOptions::new().backoff(Duration::from_millis(1), Duration::from_millis(1))
}

fn streaming() -> NetworkOptions {
    fast().auth(OpenAuth)
}

fn dial(p: &Peer, url: &str) {
    p.connect(url).expect("connect");
}

/// Go's `reconnectHeld`: drops the client's link and holds the
/// reconnect at the hub's gate until `while_down` has run.
fn reconnect_held(hub: &StreamHub, events: &Collector, while_down: impl FnOnce()) -> Got {
    hub.arm();
    hub.drop_links();
    events.next_topic(DISCONNECTED);
    while_down();
    hub.release();
    events.next_topic(CONNECTED)
}

#[test]
fn resume_replays_missed_in_order() {
    let hub = StreamHub::start(HubOpts::default());
    let cl = Peer::new(streaming());
    let events = collect(&cl.bus, "#");
    dial(&cl, &hub.url);
    events.next_topic(CONNECTED);
    hub.publish("acme.crm.deal.created");
    hub.publish("acme.crm.deal.updated");
    events.next_topic("acme.crm.deal.created");
    events.next_topic("acme.crm.deal.updated");

    let g = reconnect_held(&hub, &events, || {
        hub.publish("acme.crm.deal.won");
        hub.publish("acme.crm.deal.lost");
    });
    assert_eq!(g.field("resume"), "replaying", "{}", g.payload);
    hub.publish("acme.crm.deal.closed");
    for (i, want) in [
        "acme.crm.deal.won",
        "acme.crm.deal.lost",
        "acme.crm.deal.closed",
    ]
    .iter()
    .enumerate()
    {
        let g = events.next_topic(want);
        assert_eq!(g.pos.expect("a position").offset, i as u64 + 3, "{want}");
    }
    events.none();
    let p = cl.net.position(&hub.url).expect("position");
    assert_eq!((p.offset, p.stream), (5, hub.stream_id()));
}

#[test]
fn resume_out_of_range_sends_reset() {
    let hub = StreamHub::start(HubOpts {
        log_size: 2,
        ..HubOpts::default()
    });
    let cl = Peer::new(streaming());
    let events = collect(&cl.bus, "#");
    dial(&cl, &hub.url);
    events.next_topic(CONNECTED);
    hub.publish("acme.crm.deal.created");
    events.next_topic("acme.crm.deal.created");

    let g = reconnect_held(&hub, &events, || {
        for _ in 0..5 {
            hub.publish("acme.crm.deal.updated");
        }
    });
    assert_eq!(g.field("resume"), "reset", "{}", g.payload);
    let inv = events.next_topic(INVALIDATED);
    assert_eq!(inv.field("reason"), "evicted");
    assert_eq!(inv.field("after"), "1");
    assert_eq!(inv.field("head"), "6");
    assert_eq!(inv.field("peer"), hub.url.as_str());
    hub.publish("acme.crm.deal.closed");
    events.next_topic("acme.crm.deal.closed");
    events.none();
}

#[test]
fn resume_ahead_reset_moves_position_to_head() {
    let hub = StreamHub::start(HubOpts::default());
    for _ in 0..3 {
        hub.publish("acme.crm.deal.created");
    }
    let seed = StreamPosition {
        peer: hub.url.clone(),
        stream: hub.stream_id(),
        offset: 99,
    };
    let cl = Peer::new(streaming().resume_from(hub.url.clone(), seed));
    let events = collect(&cl.bus, "#");
    dial(&cl, &hub.url);
    events.next_topic(CONNECTED);
    assert_eq!(events.next_topic(INVALIDATED).field("reason"), "ahead");
    hub.publish("acme.crm.deal.updated");
    let g = events.next_topic("acme.crm.deal.updated");
    assert_eq!(g.pos.expect("a position").offset, 4);
}

#[test]
fn resume_stream_restart_sends_reset() {
    let hub = StreamHub::start(HubOpts::default());
    let seed = StreamPosition {
        peer: hub.url.clone(),
        stream: "stm_gone".into(),
        offset: 4,
    };
    let cl = Peer::new(streaming().resume_from(hub.url.clone(), seed));
    let events = collect(&cl.bus, "#");
    dial(&cl, &hub.url);
    assert_eq!(events.next_topic(CONNECTED).field("resume"), "reset");
    let g = events.next_topic(INVALIDATED);
    assert_eq!(g.field("reason"), "stream");
    assert_eq!(g.field("stream"), hub.stream_id().as_str());
}

#[test]
fn resume_first_connect_to_legacy_with_position_invalidates() {
    // No handshake: every link is legacy.
    let hub = StreamHub::start(HubOpts {
        handshake: false,
        ..HubOpts::default()
    });
    let seed = StreamPosition {
        peer: hub.url.clone(),
        stream: "stm_x".into(),
        offset: 7,
    };
    let cl = Peer::new(fast().resume_from(hub.url.clone(), seed));
    let events = collect(&cl.bus, "#");
    dial(&cl, &hub.url);
    assert_eq!(events.next_topic(CONNECTED).field("resume"), "unsupported");
    let g = events.next_topic(INVALIDATED);
    assert_eq!(g.field("reason"), "unsupported");
    assert_eq!(g.field("stream"), "");
    assert!(
        cl.net.position(&hub.url).is_none(),
        "a legacy link must clear the position"
    );
}

#[test]
fn resume_reconnect_to_legacy_invalidates() {
    let hub = StreamHub::start(HubOpts {
        handshake: false,
        ..HubOpts::default()
    });
    let cl = Peer::new(fast());
    let events = collect(&cl.bus, "#");
    dial(&cl, &hub.url);
    events.next_topic(CONNECTED);
    hub.drop_links();
    events.next_topic(DISCONNECTED);
    events.next_topic(CONNECTED);
    assert_eq!(
        events.next_topic(INVALIDATED).field("reason"),
        "unsupported"
    );
}

#[test]
fn stream_heartbeat_keeps_quiet_subscription_from_resetting() {
    let hub = StreamHub::start(HubOpts {
        log_size: 4,
        ..HubOpts::default()
    });
    let cl = Peer::new(streaming().subscribe(["acme.quiet.#"]));
    let events = collect(&cl.bus, "#");
    dial(&cl, &hub.url);
    events.next_topic(CONNECTED);
    for _ in 1..=10 {
        // The subscription filters every one of these out; the hub's
        // cursor still moves past them.
        hub.publish("acme.busy.deal.created");
        sleep_ms(20);
    }
    hub.tick();
    assert!(
        eventually(DELIVERY, || cl
            .net
            .position(&hub.url)
            .is_some_and(|p| p.offset == 10)),
        "the position follows the hub's head: {:?}",
        cl.net.position(&hub.url)
    );
    let g = reconnect_held(&hub, &events, || {});
    assert_eq!(g.field("resume"), "replaying", "a replay, not a reset");
    events.none();
}

#[test]
fn stream_dead_link_detected_after_three_silent_ticks() {
    // The hub advertises the shortest heartbeat and never sends one.
    let hub = StreamHub::start(HubOpts {
        heartbeat_ms: 1000,
        ..HubOpts::default()
    });
    let cl = Peer::new(streaming().backoff(Duration::from_secs(3600), Duration::from_secs(3600)));
    let events = collect(&cl.bus, "#");
    dial(&cl, &hub.url);
    events.next_topic(CONNECTED);
    let started = std::time::Instant::now();
    let g = events
        .rx
        .recv_timeout(Duration::from_secs(10))
        .expect("the dead link is detected");
    assert_eq!(g.topic, DISCONNECTED);
    assert_eq!(g.field("code"), "timeout");
    assert_eq!(g.field("final"), false);
    let waited = started.elapsed();
    assert!(
        waited >= Duration::from_millis(2500),
        "three silent intervals, not fewer: {waited:?}"
    );
}

#[test]
fn stream_reserved_topics_dropped_inbound() {
    let hub = StreamHub::start(HubOpts::default());
    let cl = Peer::new(streaming());
    let events = collect(&cl.bus, "#");
    dial(&cl, &hub.url);
    events.next_topic(CONNECTED);
    // Frames the adapter owns the topics of, then a real event.
    let frame = |topic: &str, off: u64| {
        format!(
            r#"{{"topic":"{topic}","source":"x","payload":{{}},"origin":"raw","offset":"{off}"}}"#
        )
    };
    hub.send_raw(&frame("kit.runtime.stream.invalidated", 1));
    hub.send_raw(&frame("kit.runtime.link.connected", 2));
    hub.send_raw(&frame("acme.crm.deal.created", 3));
    events.next_topic("acme.crm.deal.created");
    events.none();
}

#[test]
fn stream_missing_offset_is_a_protocol_error() {
    let hub = StreamHub::start(HubOpts::default());
    let cl = Peer::new(streaming());
    let events = collect(&cl.bus, "#");
    dial(&cl, &hub.url);
    events.next_topic(CONNECTED);
    hub.send_raw(r#"{"topic":"acme.crm.deal.created","source":"x","payload":{},"origin":"raw"}"#);
    let g = events.next_topic(DISCONNECTED);
    assert_eq!(g.field("code"), "protocol");
    assert_eq!(g.field("final"), false, "the dialer reconnects and resumes");
    events.next_topic(CONNECTED);
}

#[test]
fn stream_disconnect_is_final() {
    let hub = StreamHub::start(HubOpts::default());
    let cl = Peer::new(streaming());
    let events = collect(&cl.bus, "#");
    dial(&cl, &hub.url);
    events.next_topic(CONNECTED);
    let n = cl.net.clone();
    let url = hub.url.clone();
    within(move || n.disconnect(&url)).unwrap();
    assert_eq!(events.next_topic(DISCONNECTED).field("final"), true);
}

#[test]
fn outbox_flushes_in_order_after_reconnect() {
    let hub = StreamHub::start(HubOpts::default());
    let cl = Peer::new(streaming().outbox());
    let events = collect(&cl.bus, "kit.runtime.link.#");
    dial(&cl, &hub.url);
    events.next_topic(CONNECTED);
    cl.bus
        .publish(&ev("acme.crm.deal.created", "cl", json!({})))
        .unwrap();
    assert!(hub
        .recv_topic("acme.crm.deal.created", FAIL_AFTER)
        .is_some());
    reconnect_held(&hub, &events, || {
        cl.bus
            .publish(&ev("acme.crm.deal.updated", "cl", json!({})))
            .unwrap();
        cl.bus
            .publish(&ev("acme.crm.deal.won", "cl", json!({})))
            .unwrap();
    });
    cl.bus
        .publish(&ev("acme.crm.deal.closed", "cl", json!({})))
        .unwrap();
    for want in [
        "acme.crm.deal.updated",
        "acme.crm.deal.won",
        "acme.crm.deal.closed",
    ] {
        assert!(hub.recv_topic(want, FAIL_AFTER).is_some(), "{want}");
    }
    assert!(
        hub.received_topics().is_empty(),
        "each once: {:?}",
        hub.received_topics()
    );
}

#[test]
fn outbox_overflow_drops_oldest_and_counts() {
    let hub = StreamHub::start(HubOpts::default());
    let drops = Arc::new(AtomicU64::new(0));
    let d = Arc::clone(&drops);
    let cl = Peer::new(
        streaming()
            .outbox()
            .stream_log(2)
            .outbox_drop_func(move |_, n| d.store(n, Ordering::SeqCst)),
    );
    let events = collect(&cl.bus, "kit.runtime.link.#");
    dial(&cl, &hub.url);
    events.next_topic(CONNECTED);
    reconnect_held(&hub, &events, || {
        for t in ["a", "b", "c", "d"] {
            cl.bus
                .publish(&ev(&format!("acme.crm.deal.{t}"), "cl", json!({})))
                .unwrap();
        }
    });
    assert!(hub.recv_topic("acme.crm.deal.c", FAIL_AFTER).is_some());
    assert!(hub.recv_topic("acme.crm.deal.d", FAIL_AFTER).is_some());
    assert!(eventually(DELIVERY, || drops.load(Ordering::SeqCst) == 2));
    assert_eq!(cl.net.outbox_dropped(&hub.url), 2);
    assert_eq!(
        hub.received_topics(),
        Vec::<String>::new(),
        "a and b are gone"
    );
}

#[test]
fn outbox_off_keeps_drop_behaviour() {
    let hub = StreamHub::start(HubOpts::default());
    let cl = Peer::new(streaming());
    let events = collect(&cl.bus, "kit.runtime.link.#");
    dial(&cl, &hub.url);
    events.next_topic(CONNECTED);
    reconnect_held(&hub, &events, || {
        cl.bus
            .publish(&ev("acme.crm.deal.lost", "cl", json!({})))
            .unwrap();
    });
    cl.bus
        .publish(&ev("acme.crm.deal.won", "cl", json!({})))
        .unwrap();
    assert!(hub.recv_topic("acme.crm.deal.won", FAIL_AFTER).is_some());
    assert_eq!(
        hub.received_topics(),
        Vec::<String>::new(),
        "the lost one never arrives"
    );
}

#[test]
fn outbox_offline_start_keeps_events() {
    let hub = StreamHub::start(HubOpts::default());
    hub.set_reject(true);
    let bus = DynBus::builder()
        .with_network([hub.url.clone()])
        .network_options(
            streaming()
                .outbox()
                .backoff(Duration::from_millis(1), Duration::from_millis(5)),
        )
        .build();
    // The first dial is refused; events published meanwhile are kept.
    bus.publish(&ev("acme.crm.deal.created", "cl", json!({})))
        .unwrap();
    bus.publish(&ev("acme.crm.deal.updated", "cl", json!({})))
        .unwrap();
    hub.release();
    assert!(hub
        .recv_topic("acme.crm.deal.created", FAIL_AFTER)
        .is_some());
    assert!(hub
        .recv_topic("acme.crm.deal.updated", FAIL_AFTER)
        .is_some());
    let _ = bus.close();
}

#[test]
fn subscribe_replaces_implicit_all_and_ack_at() {
    let hub = StreamHub::start(HubOpts::default());
    let cl = Peer::new(streaming());
    let events = collect(&cl.bus, "acme.#");
    dial(&cl, &hub.url);
    hub.publish("acme.crm.deal.created");
    events.next_topic("acme.crm.deal.created");
    let n = cl.net.clone();
    let url = hub.url.clone();
    let at = within(move || n.subscribe(&Context::background(), &url, ["acme.billing.#"])).unwrap();
    assert_eq!(at, 1, "the ack's offset fences the new set");
    hub.publish("acme.crm.deal.updated");
    hub.publish("acme.billing.invoice.paid");
    events.next_topic("acme.billing.invoice.paid");
    events.none();
}

#[test]
fn subscribe_pattern_and_scope_filter() {
    let hub = StreamHub::start(HubOpts::default());
    let cl = Peer::new(streaming());
    let events = collect(&cl.bus, "acme.#");
    dial(&cl, &hub.url);
    let (n, url) = (cl.net.clone(), hub.url.clone());
    within(move || {
        n.subscribe(&Context::background(), &url, ["acme.crm.#"])?;
        n.set_scope(
            &Context::background(),
            &url,
            Scope {
                workspaces: vec!["ws_a".into()],
            },
        )
    })
    .unwrap();
    hub.publish_event(
        Event::new("acme.crm.deal.created", "hub", json!({})).with_workspace_id("ws_b"),
    );
    hub.publish_event(
        Event::new("acme.billing.invoice.paid", "hub", json!({})).with_workspace_id("ws_a"),
    );
    hub.publish_event(
        Event::new("acme.crm.deal.updated", "hub", json!({})).with_workspace_id("ws_a"),
    );
    hub.publish_event(Event::new("acme.crm.deal.won", "hub", json!({})));
    events.next_topic("acme.crm.deal.updated");
    events.next_topic("acme.crm.deal.won");
    events.none();
}

#[test]
fn subscribe_error_codes() {
    let hub = StreamHub::start(HubOpts {
        max_subscriptions: 2,
        ..HubOpts::default()
    });
    let cl = Peer::new(streaming());
    dial(&cl, &hub.url);
    let ask = |patterns: Vec<&'static str>| {
        let (n, url) = (cl.net.clone(), hub.url.clone());
        within(move || n.subscribe(&Context::background(), &url, patterns))
    };
    let code = |r: Result<u64, RequestError>| match r {
        Err(RequestError::Stream(e)) => e.code,
        other => panic!("want a stream error, got {other:?}"),
    };
    assert_eq!(code(ask(vec![])), "bad_request");
    assert_eq!(code(ask(vec!["acme..x"])), "invalid_pattern");
    assert_eq!(code(ask(vec!["a.#", "b.#", "c.#"])), "limit");
}

#[test]
fn subscribe_resent_on_reconnect() {
    let hub = StreamHub::start(HubOpts::default());
    let cl = Peer::new(streaming());
    let events = collect(&cl.bus, "kit.runtime.link.#");
    dial(&cl, &hub.url);
    let (n, url) = (cl.net.clone(), hub.url.clone());
    within(move || n.subscribe(&Context::background(), &url, ["acme.crm.#"])).unwrap();
    hub.drop_links();
    events.next_topic(CONNECTED);
    events.next_topic(DISCONNECTED);
    events.next_topic(CONNECTED);
    let hs = hub.handshakes();
    let last = hs.last().expect("a handshake");
    assert_eq!(
        last["session"]["subscribe"],
        json!(["acme.crm.#"]),
        "the set goes out again in the handshake"
    );
}

#[test]
fn subscribe_from_async_handler_on_link_connected() {
    let hub = StreamHub::start(HubOpts::default());
    let cl = Peer::new(streaming());
    let (tx, rx) = mpsc::channel();
    let tx = Mutex::new(tx);
    let net = cl.net.clone();
    let url = hub.url.clone();
    let once = Arc::new(AtomicBool::new(false));
    cl.bus.subscribe_async(
        CONNECTED,
        Arc::new(hop_top_kit::bus::network::TokioSpawn::new(leak_runtime())),
        move |ctx, _| {
            let (net, url, once) = (net.clone(), url.clone(), Arc::clone(&once));
            let tx = tx.lock().unwrap().clone();
            async move {
                if once.swap(true, Ordering::SeqCst) {
                    return;
                }
                let r = net.subscribe_async(&ctx, &url, ["acme.billing.#"]).await;
                let _ = tx.send(r);
            }
        },
    );
    let events = collect(&cl.bus, "acme.#");
    dial(&cl, &hub.url);
    let r = rx.recv_timeout(FAIL_AFTER).expect("the handler ran");
    assert!(r.is_ok(), "async subscribe = {r:?}, want success");
    hub.publish("acme.crm.deal.created");
    hub.publish("acme.billing.invoice.paid");
    events.next_topic("acme.billing.invoice.paid");
}

fn leak_runtime() -> tokio::runtime::Handle {
    let rt = Box::leak(Box::new(
        tokio::runtime::Builder::new_multi_thread()
            .worker_threads(1)
            .enable_all()
            .build()
            .unwrap(),
    ));
    rt.handle().clone()
}

/// A sync handler fed by the link that asks the same address with its
/// own context fails at once rather than waiting on itself.
#[test]
fn subscribe_reentrant_from_a_sync_handler_fails_fast() {
    let hub = StreamHub::start(HubOpts::default());
    let cl = Peer::new(streaming());
    let (tx, rx) = mpsc::channel();
    let tx = Mutex::new(tx);
    let (net, url) = (cl.net.clone(), hub.url.clone());
    cl.bus
        .subscribe_ctx("acme.crm.deal.created", move |ctx, _| {
            let r = net.subscribe(ctx, &url, ["acme.other.#"]);
            let _ = tx.lock().unwrap().send(r);
            Ok(())
        });
    dial(&cl, &hub.url);
    hub.publish("acme.crm.deal.created");
    let r = rx.recv_timeout(FAIL_AFTER).expect("the handler ran");
    assert!(matches!(r, Err(RequestError::Reentrant(_))), "{r:?}");
}

#[test]
fn subscribe_reentrant_with_background_unblocks_on_close() {
    // The hub never answers this request, so the call waits on the link.
    let hub = StreamHub::start(HubOpts {
        mute_pattern: Some("acme.other.#".into()),
        ..HubOpts::default()
    });
    let cl = Peer::new(streaming());
    let (tx, rx) = mpsc::channel();
    let tx = Mutex::new(tx);
    let (net, url) = (cl.net.clone(), hub.url.clone());
    cl.bus.subscribe("acme.crm.deal.created", move |_| {
        // Background hides the delivery marker: the call waits for a
        // reply only this thread could read, until the link closes.
        let r = net.subscribe(&Context::background(), &url, ["acme.other.#"]);
        let _ = tx.lock().unwrap().send(r);
        Ok(())
    });
    dial(&cl, &hub.url);
    hub.publish("acme.crm.deal.created");
    assert!(
        eventually(FAIL_AFTER, || hub
            .requests()
            .iter()
            .any(|r| r.starts_with("muted:"))),
        "the request reached the hub"
    );
    let n = cl.net.clone();
    let url = hub.url.clone();
    within(move || n.disconnect(&url)).unwrap();
    let r = rx.recv_timeout(FAIL_AFTER).expect("the call returned");
    assert!(matches!(r, Err(RequestError::LinkClosed)), "{r:?}");
}

#[test]
fn subscribe_after_disconnect_does_not_recreate_the_peer() {
    let hub = StreamHub::start(HubOpts::default());
    let cl = Peer::new(streaming());
    dial(&cl, &hub.url);
    let (n, url) = (cl.net.clone(), hub.url.clone());
    within(move || n.disconnect(&url)).unwrap();
    let (n, url) = (cl.net.clone(), hub.url.clone());
    let r = within(move || n.subscribe(&Context::background(), &url, ["acme.#"]));
    assert!(matches!(r, Err(RequestError::Disconnected(_))), "{r:?}");
    assert!(
        cl.net.link_state(&hub.url).is_none(),
        "the address stays forgotten"
    );
}

#[test]
fn handshake_advertises_caps() {
    let hub = StreamHub::start(HubOpts::default());
    let cl = Peer::new(streaming().origin_id("dialer-1"));
    dial(&cl, &hub.url);
    let hs = hub.handshakes();
    let hello = &hs[0];
    assert_eq!(hello["caps"]["streams"], 1);
    assert_eq!(hello["caps"]["frames"], json!(["kit", "cloudevents"]));
    assert_eq!(hello["origin"], "dialer-1");
}

#[test]
fn handshake_no_auth_is_legacy() {
    let hub = StreamHub::start(HubOpts {
        handshake: false,
        ..HubOpts::default()
    });
    let cl = Peer::new(fast());
    dial(&cl, &hub.url);
    let st = cl.net.link_state(&hub.url).expect("registered");
    assert!(st.connected && !st.streams, "{st:?}");
}

/// A bus that cannot report publishes in order gets no streams: its
/// handshake advertises `streams` 0 and it forwards unordered.
#[test]
fn handshake_no_hook_advertises_zero() {
    use hop_top_kit::bus::adapter::{async_handler, Adapter};
    use hop_top_kit::bus::mem::{BusError, Handler, SubscriptionId};
    use hop_top_kit::bus::{AsyncHandler, Spawn};

    struct NoHook(DynBus);
    impl Adapter for NoHook {
        fn publish(&self, ctx: &Context, e: &Event) -> Result<(), BusError> {
            self.0.publish_ctx(ctx, e)
        }
        fn subscribe(&self, p: &str, h: Handler) -> SubscriptionId {
            Adapter::subscribe(&self.0, p, h)
        }
        fn subscribe_async(&self, p: &str, s: Arc<dyn Spawn>, h: AsyncHandler) -> SubscriptionId {
            Adapter::subscribe_async(&self.0, p, s, h)
        }
        fn unsubscribe(&self, id: SubscriptionId) -> bool {
            Adapter::unsubscribe(&self.0, id)
        }
        fn close(&self, ctx: &Context) -> Result<(), BusError> {
            Adapter::close(&self.0, ctx)
        }
    }
    let _ = async_handler::<fn(Context, Event) -> std::future::Ready<()>, _>;

    let hub = StreamHub::start(HubOpts::default());
    let bus = DynBus::new();
    let net = NetworkAdapter::new(NoHook(bus.clone()), streaming());
    let (n, url) = (net.clone(), hub.url.clone());
    within(move || n.connect(&Context::background(), &url)).unwrap();
    let hello = hub.handshakes().remove(0);
    assert_eq!(hello["caps"]["streams"], 0, "{hello}");
    assert!(!net.link_state(&hub.url).unwrap().streams);
    // Forwarding still works, unordered, through the async subscriber.
    bus.publish(&ev("acme.crm.deal.created", "cl", json!({})))
        .unwrap();
    assert!(hub
        .recv_topic("acme.crm.deal.created", FAIL_AFTER)
        .is_some());
    let n = net.clone();
    let _ = within(move || n.close());
}

/// Go's `TestStream_SinglePublisherOrderAndVeto`: one publisher's events
/// reach the peer in publish order, and an event a sync handler vetoed
/// is never logged.
#[test]
fn stream_single_publisher_order_and_veto() {
    let hub = StreamHub::start(HubOpts::default());
    let cl = Peer::new(streaming());
    cl.bus.subscribe("acme.crm.deal.vetoed", |_| {
        Err(hop_top_kit::bus::BusError::Handler("no".into()))
    });
    dial(&cl, &hub.url);
    let seen = Arc::new(AtomicUsize::new(0));
    let _ = seen;
    for i in 0..50 {
        cl.bus
            .publish(&ev("acme.crm.deal.created", "cl", json!({"i": i})))
            .unwrap();
        if i % 10 == 5 {
            assert!(cl
                .bus
                .publish(&ev("acme.crm.deal.vetoed", "cl", json!({})))
                .is_err());
        }
    }
    let mut got = Vec::new();
    while got.len() < 50 {
        let r = hub
            .recv_topic("acme.crm.deal.created", FAIL_AFTER)
            .unwrap_or_else(|| panic!("only {} of 50", got.len()));
        got.push(r.event.payload["i"].as_i64().unwrap());
    }
    assert_eq!(got, (0..50).collect::<Vec<_>>(), "publish order");
    assert!(
        hub.recv_topic("acme.crm.deal.vetoed", Duration::from_millis(300))
            .is_none(),
        "a vetoed event is never sent"
    );
}

#[test]
fn handshake_ack_timeout_is_a_retryable_timeout() {
    // A server that upgrades and never answers the auth frame.
    let listener = std::net::TcpListener::bind("127.0.0.1:0").unwrap();
    let addr = listener.local_addr().unwrap();
    std::thread::spawn(move || {
        let (tcp, _) = listener.accept().unwrap();
        tcp.set_nonblocking(true).unwrap();
        let rt = tokio::runtime::Builder::new_current_thread()
            .enable_all()
            .build()
            .unwrap();
        rt.block_on(async move {
            let tcp = tokio::net::TcpStream::from_std(tcp).unwrap();
            let _ws = tokio_tungstenite::accept_async(tcp).await.unwrap();
            tokio::time::sleep(Duration::from_secs(30)).await;
        });
    });
    let cl = Peer::new(streaming());
    let url = format!("ws://{addr}/");
    // The handshake bound is 10 s, too long for a test: the context
    // bounds the dial and the handshake instead.
    let (ctx, _cancel) = Context::background().with_timeout(Duration::from_millis(300));
    let (n, u) = (cl.net.clone(), url.clone());
    let err = within(move || n.connect(&ctx, &u)).expect_err("no ack");
    assert!(matches!(err, NetworkError::AckTimeout), "{err:?}");
    assert!(err.is_auth_failed());
    assert_eq!(cl.net.link_state(&url).unwrap().code, "timeout");
}

/// Go's `TestNetworkAdapter_Relay_NoEchoToArrivalLink` for an outbound
/// link: a relay that dials a hub never sends an event back on the link
/// it arrived on, whatever origin the frame claimed.
#[test]
fn relay_does_not_echo_to_the_outbound_arrival_link() {
    let hub = Hub::start(NetworkOptions::new().origin_id("H").relay(true));
    let leaf = Peer::new(NetworkOptions::new().origin_id("Z"));
    let relay = Peer::new(NetworkOptions::new().origin_id("X").relay(true));
    leaf.connect(&hub.url).expect("leaf");
    relay.connect(&hub.url).expect("relay");
    // The relay learns the hub's own origin from the first frame the hub
    // sends it, so only the arrival link tells the Z event apart.
    let opened = count_on(&relay.bus, "acme.crm.deal.opened");
    publish(&hub.bus, ev("acme.crm.deal.opened", "h", json!({})));
    assert!(eventually(DELIVERY, || opened.load(Ordering::SeqCst) == 1));
    let at_hub = count_on(&hub.bus, "acme.crm.deal.created");
    let at_relay = count_on(&relay.bus, "acme.crm.deal.created");
    publish(&leaf.bus, ev("acme.crm.deal.created", "z", json!({})));
    assert!(eventually(DELIVERY, || at_relay.load(Ordering::SeqCst) == 1));
    sleep_ms(300);
    assert_eq!(at_relay.load(Ordering::SeqCst), 1);
    assert_eq!(at_hub.load(Ordering::SeqCst), 1, "no echo back to the hub");
}

/// The adapter's own `link.connected` and `stream.invalidated` are
/// deliveries of the link too: a sync handler asking the same address
/// with their context gets the reentrancy error, not a deadlock.
#[test]
fn subscribe_reentrant_from_link_events_fails_fast() {
    let hub = StreamHub::start(HubOpts::default());
    let seed = StreamPosition {
        peer: hub.url.clone(),
        stream: "stm_gone".into(),
        offset: 4,
    };
    let cl = Peer::new(streaming().resume_from(hub.url.clone(), seed));
    let (tx, rx) = mpsc::channel();
    let tx = Mutex::new(tx);
    let (net, url) = (cl.net.clone(), hub.url.clone());
    cl.bus.subscribe_ctx("kit.runtime.#", move |ctx, e| {
        let r = net.subscribe(ctx, &url, ["acme.other.#"]);
        let _ = tx.lock().unwrap().send((e.topic.as_str().to_string(), r));
        Ok(())
    });
    dial(&cl, &hub.url);
    for want in [CONNECTED, INVALIDATED] {
        let (topic, r) = rx.recv_timeout(FAIL_AFTER).expect("the handler ran");
        assert_eq!(topic, want);
        assert!(
            matches!(r, Err(RequestError::Reentrant(_))),
            "{want}: {r:?}"
        );
    }
}

/// A request whose context ends before the reply fails with the
/// context's text, and the address is still usable.
#[test]
fn subscribe_canceled_by_its_context() {
    let hub = StreamHub::start(HubOpts {
        mute_pattern: Some("acme.other.#".into()),
        ..HubOpts::default()
    });
    let cl = Peer::new(streaming());
    dial(&cl, &hub.url);
    let (ctx, _cancel) = Context::background().with_timeout(Duration::from_millis(200));
    let (n, url) = (cl.net.clone(), hub.url.clone());
    let r = within(move || n.subscribe(&ctx, &url, ["acme.other.#"]));
    assert!(matches!(r, Err(RequestError::Canceled(_))), "{r:?}");
    let (n, url) = (cl.net.clone(), hub.url.clone());
    within(move || n.subscribe(&Context::background(), &url, ["acme.crm.#"]))
        .expect("still usable");
}
