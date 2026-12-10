//! Wire v2 on the network adapter: the frame format is negotiated per
//! peer in the handshake. Go's `TestFrameFormat_NegotiatedPerPeer` and
//! the CloudEvents round trip over a real link.

#![cfg(feature = "bus-network")]

mod bus_network_support;

use std::sync::mpsc;
use std::sync::{Mutex, PoisonError};
use std::time::Duration;

use bus_network_support::*;
use futures_util::{SinkExt, StreamExt};
use hop_top_kit::bus::cloudevents::FrameFormat;
use hop_top_kit::bus::network::{NetworkOptions, OpenAuth};
use hop_top_kit::bus::{DynBus, Event};
use serde_json::{json, Value};
use tokio_tungstenite::tungstenite::Message;

const CAPS_BOTH: &str = r#"{"auth":"open","caps":{"streams":1,"frames":["kit","cloudevents"]}}"#;
const CAPS_KIT: &str = r#"{"auth":"open","caps":{"streams":1,"frames":["kit"]}}"#;

/// Dials `url` raw, sends `hello`, reads the ack, then returns a closure
/// reading the next event frame.
fn raw_peer(url: &str, hello: &str) -> (std::thread::JoinHandle<Value>, mpsc::Sender<()>) {
    let (url, hello) = (url.to_string(), hello.to_string());
    let (go_tx, go_rx) = mpsc::channel::<()>();
    let (ready_tx, ready_rx) = mpsc::channel::<()>();
    let t = std::thread::spawn(move || {
        let rt = tokio::runtime::Builder::new_current_thread()
            .enable_all()
            .build()
            .unwrap();
        rt.block_on(async move {
            let (mut ws, _) = tokio_tungstenite::connect_async(url).await.unwrap();
            if !hello.is_empty() {
                ws.send(Message::text(hello)).await.unwrap();
                ws.next().await.expect("an ack").unwrap();
            }
            ready_tx.send(()).unwrap();
            let _ = go_rx;
            loop {
                match tokio::time::timeout(WATCHDOG, ws.next()).await {
                    Ok(Some(Ok(Message::Text(t)))) => return serde_json::from_str(&t).unwrap(),
                    Ok(Some(Ok(_))) => continue,
                    other => panic!("no event frame: {other:?}"),
                }
            }
        })
    });
    ready_rx.recv_timeout(WATCHDOG).expect("peer connected");
    (t, go_tx)
}

/// Go's `TestFrameFormat_NegotiatedPerPeer`.
#[test]
fn frame_format_negotiated_per_peer() {
    let hub = Hub::start(
        NetworkOptions::new()
            .auth(OpenAuth)
            .frames(FrameFormat::CloudEvents),
    );
    let kit_only = raw_peer(&hub.url, CAPS_KIT);
    let both = raw_peer(&hub.url, CAPS_BOTH);
    let legacy = raw_peer(&hub.url, r#"{"auth":"open"}"#);
    // The three links are registered once their acks went out.
    sleep_ms(200);
    publish(&hub.bus, ev("acme.crm.deal.created", "crm", json!({})));
    let m = kit_only.0.join().unwrap();
    assert!(
        m.get("specversion").is_none() && m["topic"] == "acme.crm.deal.created",
        "kit-only peer got {m}"
    );
    let m = both.0.join().unwrap();
    assert_eq!(m["specversion"], "1.0", "cloudevents peer got {m}");
    let m = legacy.0.join().unwrap();
    assert!(
        m.get("specversion").is_none(),
        "legacy handshake peer got {m}"
    );

    // Without an authenticator there is no handshake: the configured
    // format goes out as it is.
    let bare = Hub::start(NetworkOptions::new().frames(FrameFormat::CloudEvents));
    let raw = raw_peer(&bare.url, "");
    sleep_ms(200);
    publish(&bare.bus, ev("acme.crm.deal.created", "crm", json!({})));
    let m = raw.0.join().unwrap();
    assert_eq!(m["specversion"], "1.0", "no-handshake peer got {m}");
}

fn collect_events(bus: &DynBus, pattern: &str) -> mpsc::Receiver<Event> {
    let (tx, rx) = mpsc::channel();
    let tx = Mutex::new(tx);
    bus.subscribe(pattern, move |e| {
        let _ = tx
            .lock()
            .unwrap_or_else(PoisonError::into_inner)
            .send(e.clone());
        Ok(())
    });
    rx
}

/// A dialer that asks for CloudEvents gets them from a hub that decodes
/// them, and says so in `link.connected`; a hub that does not (a legacy
/// acceptor) leaves it on kit frames.
#[test]
fn dialer_negotiates_cloudevents_with_a_capable_acceptor() {
    let hub = Hub::start(NetworkOptions::new().origin_id("hub").auth(OpenAuth));
    let peer = Peer::new(
        NetworkOptions::new()
            .origin_id("peer")
            .auth(OpenAuth)
            .frames(FrameFormat::CloudEvents),
    );
    let links = collect_events(&peer.bus, "kit.runtime.link.connected");
    peer.connect(&hub.url).expect("connect");
    let connected = links.recv_timeout(DELIVERY).expect("link.connected");
    assert_eq!(connected.payload["format"], "cloudevents");
    assert_eq!(
        peer.net.link_state(&hub.url).map(|s| s.format),
        Some(FrameFormat::CloudEvents)
    );
}

/// The shape of dek's `cloudevent_roundtrip_preserves_extensions`: a
/// CloudEvents-shaped event with a subject, content type, schema and
/// extensions crosses a negotiated v2 link and arrives equal, with no
/// envelope workaround on top.
#[test]
fn cloudevent_roundtrip_preserves_extensions() {
    let hub = Hub::start(NetworkOptions::new().origin_id("hub").auth(OpenAuth));
    let peer = Peer::new(
        NetworkOptions::new()
            .origin_id("peer")
            .auth(OpenAuth)
            .frames(FrameFormat::CloudEvents),
    );
    let got = collect_events(&hub.bus, "acme.crm.deal.created");
    peer.connect(&hub.url).expect("connect");
    let sent = Event::new(
        "acme.crm.deal.created",
        "crm",
        json!({"id": 7, "tags": ["a", "b"]}),
    )
    .with_workspace_id("ws_1")
    .with_subject("deal/7")
    .with_data_schema("https://example.com/deal.json")
    .with_extension("traceid", "abc123")
    .with_extension("retries", 3)
    .with_extension("urgent", true);
    publish(&peer.bus, sent.clone());
    let e = got
        .recv_timeout(DELIVERY)
        .expect("the event crossed the link");
    assert_eq!(e.payload, sent.payload);
    assert_eq!(e.workspace_id, "ws_1");
    assert_eq!(e.subject, "deal/7");
    assert_eq!(e.data_schema, "https://example.com/deal.json");
    assert_eq!(e.extensions, sent.extensions);
    assert_eq!(e.id, sent.id);
    assert_eq!(e.timestamp, sent.timestamp);
    assert!(
        got.recv_timeout(Duration::from_millis(300)).is_err(),
        "delivered once"
    );
}

/// A peer that decodes only kit frames never gets CloudEvents, whatever
/// the dialer asked for: the extended ack lists what it decodes.
#[test]
fn a_kit_only_acceptor_keeps_the_dialer_on_kit_frames() {
    // A scripted acceptor: ack with caps naming kit only.
    let listener = std::net::TcpListener::bind("127.0.0.1:0").unwrap();
    let addr = listener.local_addr().unwrap();
    let (tx, rx) = mpsc::channel::<Value>();
    std::thread::spawn(move || {
        let (tcp, _) = listener.accept().unwrap();
        let rt = tokio::runtime::Builder::new_current_thread()
            .enable_all()
            .build()
            .unwrap();
        rt.block_on(async move {
            let mut ws = tokio_tungstenite::accept_async(
                tokio::net::TcpStream::from_std({
                    tcp.set_nonblocking(true).unwrap();
                    tcp
                })
                .unwrap(),
            )
            .await
            .unwrap();
            ws.next().await.unwrap().unwrap();
            ws.send(Message::text(
                r#"{"type":"auth_ok","caps":{"frames":["kit"]},"origin":"old"}"#,
            ))
            .await
            .unwrap();
            while let Some(Ok(m)) = ws.next().await {
                if let Message::Text(t) = m {
                    let _ = tx.send(serde_json::from_str(&t).unwrap());
                    return;
                }
            }
        });
    });
    let peer = Peer::new(
        NetworkOptions::new()
            .origin_id("peer")
            .auth(OpenAuth)
            .frames(FrameFormat::CloudEvents),
    );
    peer.connect(&format!("ws://{addr}/")).expect("connect");
    publish(
        &peer.bus,
        ev("acme.crm.deal.created", "crm", json!({"a": 1})),
    );
    let m = rx.recv_timeout(WATCHDOG).expect("a frame");
    assert!(
        m.get("specversion").is_none() && m["topic"] == "acme.crm.deal.created",
        "{m}"
    );
}
