//! Go and Rust peers on one bus network: a Go hub with a Rust client, a
//! Rust hub with a Go client (each with and without auth), and a
//! three-node relay mixing both, under each hub. Every event must arrive
//! exactly once where it should and never echo back.
//!
//! The Go peer is `sdk/tests/cross-lang/bus-network/gonode`, built once
//! with `go build`. Set `BUS_NETWORK_CROSSLANG=1` to run (`make
//! test-parity-bus-network` does); without it each test returns early, so
//! a plain `cargo test` needs no Go toolchain.

#![cfg(feature = "bus-network")]

mod bus_network_support;

use std::io::{BufRead, BufReader, Write};
use std::path::{Path, PathBuf};
use std::process::{Child, ChildStdin, Command, Stdio};
use std::sync::atomic::Ordering;
use std::sync::{mpsc, Arc, Mutex, OnceLock};
use std::thread;
use std::time::Duration;

use bus_network_support::*;
use hop_top_kit::bus::cloudevents::FrameFormat;
use hop_top_kit::bus::network::{NetworkOptions, StaticTokenAuth};
use serde_json::{json, Value};

const FROM_GO: &str = "xlang.go.event.published";
const FROM_RS: &str = "xlang.rust.event.published";
/// How long a settled count must hold: echoes and duplicates show up
/// well within it.
const SETTLE: u64 = 400;

fn enabled() -> bool {
    let on = std::env::var("BUS_NETWORK_CROSSLANG").is_ok_and(|v| !v.is_empty());
    if !on {
        eprintln!("set BUS_NETWORK_CROSSLANG=1 to run the Go/Rust bus network gate");
    }
    on
}

fn repo_root() -> PathBuf {
    Path::new(env!("CARGO_MANIFEST_DIR")).join("../..")
}

/// Builds the Go peer once per test binary.
fn gonode_bin() -> PathBuf {
    static BIN: OnceLock<PathBuf> = OnceLock::new();
    BIN.get_or_init(|| {
        let out = std::env::temp_dir().join(format!("kit-bus-gonode-{}", std::process::id()));
        let status = Command::new("go")
            .args(["build", "-o"])
            .arg(&out)
            .arg("./sdk/tests/cross-lang/bus-network/gonode")
            .current_dir(repo_root())
            .status()
            .expect("run go build");
        assert!(status.success(), "go build gonode failed");
        out
    })
    .clone()
}

/// A running Go peer.
struct GoNode {
    child: Child,
    stdin: ChildStdin,
    url: String,
    got: Arc<Mutex<Vec<Value>>>,
}

impl GoNode {
    fn start(args: &[&str]) -> GoNode {
        let mut child = Command::new(gonode_bin())
            .args(args)
            .stdin(Stdio::piped())
            .stdout(Stdio::piped())
            .stderr(Stdio::inherit())
            .spawn()
            .expect("start gonode");
        let stdin = child.stdin.take().unwrap();
        let stdout = child.stdout.take().unwrap();
        let got = Arc::new(Mutex::new(Vec::new()));
        let (ready_tx, ready_rx) = mpsc::channel();
        let g = Arc::clone(&got);
        thread::spawn(move || {
            for line in BufReader::new(stdout).lines().map_while(Result::ok) {
                let v: Value = serde_json::from_str(&line).expect("gonode line");
                match v["event"].as_str() {
                    Some("ready") => {
                        let _ = ready_tx.send(v["url"].as_str().unwrap_or_default().to_string());
                    }
                    Some("got") => g.lock().unwrap().push(v),
                    _ => panic!("unexpected gonode line {line}"),
                }
            }
        });
        let url = ready_rx
            .recv_timeout(WATCHDOG)
            .expect("gonode never became ready");
        GoNode {
            child,
            stdin,
            url,
            got,
        }
    }

    fn hub_on(addr: &str, origin: &str, extra: &[&str]) -> GoNode {
        let mut args = vec!["-listen", addr];
        args.extend_from_slice(extra);
        GoNode::hub(origin, &args)
    }

    fn hub(origin: &str, extra: &[&str]) -> GoNode {
        let mut args = vec!["-mode", "hub", "-origin", origin];
        args.extend_from_slice(extra);
        GoNode::start(&args)
    }

    fn client(origin: &str, url: &str, extra: &[&str]) -> GoNode {
        let mut args = vec!["-mode", "client", "-origin", origin, "-connect", url];
        args.extend_from_slice(extra);
        GoNode::start(&args)
    }

    fn publish(&mut self, topic: &str, source: &str, payload: Value) {
        let cmd = json!({"cmd": "publish", "topic": topic, "source": source, "payload": payload});
        writeln!(self.stdin, "{cmd}").expect("gonode stdin");
    }

    /// Publishes with the CloudEvents-shaped members set.
    fn publish_event(&mut self, e: &hop_top_kit::bus::Event) {
        let cmd = json!({
            "cmd": "publish", "topic": e.topic.as_str(), "source": e.source,
            "payload": e.payload, "workspace_id": e.workspace_id,
            "subject": e.subject, "extensions": e.extensions,
        });
        writeln!(self.stdin, "{cmd}").expect("gonode stdin");
    }

    /// Controls: drop every accepted connection, hold or release the
    /// handshakes at auth.
    fn control(&mut self, cmd: &str) {
        writeln!(self.stdin, r#"{{"cmd":"{cmd}"}}"#).expect("gonode stdin");
    }

    /// The payloads of `topic` the Go bus delivered, in order.
    fn payloads(&self, topic: &str) -> Vec<Value> {
        self.got
            .lock()
            .unwrap()
            .iter()
            .filter(|v| v["topic"] == topic)
            .map(|v| v["payload"].clone())
            .collect()
    }

    /// Kills the process, as a crash: no close, no goodbye.
    fn kill(mut self) {
        let _ = self.child.kill();
        let _ = self.child.wait();
    }

    /// The first delivery of `topic`, whole.
    fn got(&self, topic: &str) -> Option<Value> {
        self.got
            .lock()
            .unwrap()
            .iter()
            .find(|v| v["topic"] == topic)
            .cloned()
    }

    /// Events of `topic` from `source` the Go bus delivered.
    fn count(&self, topic: &str, source: &str) -> usize {
        self.got
            .lock()
            .unwrap()
            .iter()
            .filter(|v| v["topic"] == topic && v["source"] == source)
            .count()
    }

    fn payload_of(&self, topic: &str) -> Option<Value> {
        self.got
            .lock()
            .unwrap()
            .iter()
            .find(|v| v["topic"] == topic)
            .map(|v| v["payload"].clone())
    }
}

impl Drop for GoNode {
    fn drop(&mut self) {
        let _ = writeln!(self.stdin, r#"{{"cmd":"quit"}}"#);
        let deadline = std::time::Instant::now() + Duration::from_secs(10);
        while std::time::Instant::now() < deadline {
            if let Ok(Some(_)) = self.child.try_wait() {
                return;
            }
            thread::sleep(Duration::from_millis(20));
        }
        let _ = self.child.kill();
        let _ = self.child.wait();
    }
}

/// Counts deliveries of `topic` from `source` on a Rust bus.
fn rs_count(
    bus: &hop_top_kit::bus::DynBus,
    topic: &str,
    source: &str,
) -> Arc<std::sync::atomic::AtomicUsize> {
    let n = Arc::new(std::sync::atomic::AtomicUsize::new(0));
    let (c, s) = (Arc::clone(&n), source.to_string());
    bus.subscribe(topic, move |e| {
        if e.source == s {
            c.fetch_add(1, Ordering::SeqCst);
        }
        Ok(())
    });
    n
}

fn settle_exactly(what: &str, want: usize, count: impl Fn() -> usize) {
    assert!(
        eventually(DELIVERY, || count() >= want),
        "{what}: got {} of {want}",
        count()
    );
    sleep_ms(SETTLE);
    assert_eq!(
        count(),
        want,
        "{what}: exactly {want}, no echo or duplicate"
    );
}

fn opts(origin: &str, token: Option<&str>) -> NetworkOptions {
    let o = NetworkOptions::new().origin_id(origin);
    match token {
        Some(t) => o.auth(StaticTokenAuth::new(t)),
        None => o,
    }
}

fn go_hub_rust_client(token: Option<&str>) {
    let extra: Vec<&str> = token.map(|t| vec!["-token", t]).unwrap_or_default();
    let mut go = GoNode::hub("go-hub", &extra);
    let rs = Peer::new(opts("rs-client", token));
    rs.connect(&go.url)
        .expect("Rust client connects to the Go hub");
    let rs_from_go = rs_count(&rs.bus, FROM_GO, "go");
    let rs_from_rs = rs_count(&rs.bus, FROM_RS, "rs");

    publish(&rs.bus, ev(FROM_RS, "rs", json!({"n": 1, "who": "rust"})));
    settle_exactly("Go hub gets the Rust event", 1, || go.count(FROM_RS, "rs"));
    assert_eq!(go.payload_of(FROM_RS), Some(json!({"n": 1, "who": "rust"})));

    go.publish(FROM_GO, "go", json!({"n": 2}));
    settle_exactly("Rust client gets the Go event", 1, || {
        rs_from_go.load(Ordering::SeqCst)
    });
    assert_eq!(go.count(FROM_GO, "go"), 1, "no echo back to the Go hub");
    assert_eq!(rs_from_rs.load(Ordering::SeqCst), 1, "no echo back to Rust");
}

fn rust_hub_go_client(token: Option<&str>) {
    let hub = Hub::start(opts("rs-hub", token));
    let extra: Vec<&str> = token.map(|t| vec!["-token", t]).unwrap_or_default();
    let mut go = GoNode::client("go-client", &hub.url, &extra);
    let rs_from_go = rs_count(&hub.bus, FROM_GO, "go");
    let rs_from_rs = rs_count(&hub.bus, FROM_RS, "rs");

    go.publish(FROM_GO, "go", json!({"n": 1}));
    settle_exactly("Rust hub gets the Go event", 1, || {
        rs_from_go.load(Ordering::SeqCst)
    });

    publish(&hub.bus, ev(FROM_RS, "rs", json!({"n": 2})));
    settle_exactly("Go client gets the Rust event", 1, || {
        go.count(FROM_RS, "rs")
    });
    assert_eq!(go.count(FROM_GO, "go"), 1, "no echo back to Go");
    assert_eq!(
        rs_from_rs.load(Ordering::SeqCst),
        1,
        "no echo back to the Rust hub"
    );
}

#[test]
fn go_hub_rust_client_bidirectional() {
    if enabled() {
        go_hub_rust_client(None);
    }
}

#[test]
fn go_hub_rust_client_with_auth() {
    if enabled() {
        go_hub_rust_client(Some("xlang-secret"));
    }
}

#[test]
fn rust_hub_go_client_bidirectional() {
    if enabled() {
        rust_hub_go_client(None);
    }
}

/// The Go dialer advertises stream caps in its auth frame; the Rust hub
/// answers with the plain ack and the link runs without streams.
#[test]
fn rust_hub_go_client_with_auth() {
    if enabled() {
        rust_hub_go_client(Some("xlang-secret"));
    }
}

#[test]
fn rust_hub_refuses_a_go_client_with_the_wrong_token() {
    if !enabled() {
        return;
    }
    let hub = Hub::start(opts("rs-hub", Some("right")));
    let out = Command::new(gonode_bin())
        .args([
            "-mode", "client", "-origin", "go", "-connect", &hub.url, "-token", "wrong",
        ])
        .stdin(Stdio::null())
        .output()
        .expect("run gonode");
    assert!(!out.status.success(), "Go client must fail to connect");
    let err = String::from_utf8_lossy(&out.stderr);
    assert!(err.contains("bus: network auth failed"), "{err}");
}

/// Rust hub relaying between a Go leaf and a Rust leaf.
fn mixed_relay_under_a_rust_hub(token: Option<&str>) {
    let extra: Vec<&str> = token.map(|t| vec!["-token", t]).unwrap_or_default();
    let hub = Hub::start(opts("rs-hub", token).relay(true));
    let mut go = GoNode::client("go-leaf", &hub.url, &extra);
    let rs = Peer::new(opts("rs-leaf", token));
    rs.connect(&hub.url).expect("Rust leaf connects");
    let rs_from_go = rs_count(&rs.bus, FROM_GO, "go");
    let rs_from_rs = rs_count(&rs.bus, FROM_RS, "rs");
    let hub_from_go = rs_count(&hub.bus, FROM_GO, "go");

    go.publish(FROM_GO, "go", json!({"n": 1}));
    settle_exactly("Rust leaf gets the Go leaf's event via the hub", 1, || {
        rs_from_go.load(Ordering::SeqCst)
    });
    assert_eq!(
        hub_from_go.load(Ordering::SeqCst),
        1,
        "the hub sees it once"
    );
    assert_eq!(go.count(FROM_GO, "go"), 1, "no echo to the Go leaf");

    publish(&rs.bus, ev(FROM_RS, "rs", json!({"n": 2})));
    settle_exactly("Go leaf gets the Rust leaf's event via the hub", 1, || {
        go.count(FROM_RS, "rs")
    });
    assert_eq!(
        rs_from_rs.load(Ordering::SeqCst),
        1,
        "no echo to the Rust leaf"
    );
}

/// Go hub relaying between a Rust leaf and a Go leaf. With a token the
/// Go leaf's link runs streams and the Rust leaf's does not, on one hub.
fn mixed_relay_under_a_go_hub(token: Option<&str>) {
    let extra: Vec<&str> = token.map(|t| vec!["-token", t]).unwrap_or_default();
    let mut hub_args = vec!["-relay"];
    hub_args.extend_from_slice(&extra);
    let hub = GoNode::hub("go-hub", &hub_args);
    let mut go = GoNode::client("go-leaf", &hub.url, &extra);
    let rs = Peer::new(opts("rs-leaf", token));
    rs.connect(&hub.url)
        .expect("Rust leaf connects to the Go hub");
    let rs_from_go = rs_count(&rs.bus, FROM_GO, "go");
    let rs_from_rs = rs_count(&rs.bus, FROM_RS, "rs");

    publish(&rs.bus, ev(FROM_RS, "rs", json!({"n": 1})));
    settle_exactly(
        "Go leaf gets the Rust leaf's event via the Go hub",
        1,
        || go.count(FROM_RS, "rs"),
    );
    assert_eq!(hub.count(FROM_RS, "rs"), 1, "the Go hub sees it once");
    assert_eq!(
        rs_from_rs.load(Ordering::SeqCst),
        1,
        "no echo to the Rust leaf"
    );

    go.publish(FROM_GO, "go", json!({"n": 2}));
    settle_exactly(
        "Rust leaf gets the Go leaf's event via the Go hub",
        1,
        || rs_from_go.load(Ordering::SeqCst),
    );
    assert_eq!(go.count(FROM_GO, "go"), 1, "no echo to the Go leaf");
}

#[test]
fn mixed_relay_rust_hub() {
    if enabled() {
        mixed_relay_under_a_rust_hub(None);
    }
}

#[test]
fn mixed_relay_rust_hub_with_auth() {
    if enabled() {
        mixed_relay_under_a_rust_hub(Some("xlang-secret"));
    }
}

#[test]
fn mixed_relay_go_hub() {
    if enabled() {
        mixed_relay_under_a_go_hub(None);
    }
}

#[test]
fn mixed_relay_go_hub_with_auth() {
    if enabled() {
        mixed_relay_under_a_go_hub(Some("xlang-secret"));
    }
}

/// Wire v2 across languages: both ends ask for CloudEvents frames,
/// negotiate them in the handshake, and an event with a workspace, a
/// subject and extensions survives each way.
#[test]
fn go_hub_rust_client_negotiate_cloudevents() {
    if !enabled() {
        return;
    }
    let mut go = GoNode::hub(
        "go-hub",
        &["-token", "xlang-secret", "-frames", "cloudevents"],
    );
    let rs = Peer::new(opts("rs-client", Some("xlang-secret")).frames(FrameFormat::CloudEvents));
    rs.connect(&go.url)
        .expect("Rust client connects to the Go hub");
    assert_eq!(
        rs.net.link_state(&go.url).map(|s| s.format),
        Some(FrameFormat::CloudEvents),
        "the Go hub advertises CloudEvents, so the link negotiates them"
    );
    let (tx, rx) = mpsc::channel();
    let tx = Mutex::new(tx);
    rs.bus.subscribe(FROM_GO, move |e| {
        let _ = tx.lock().unwrap().send(e.clone());
        Ok(())
    });

    let sent = hop_top_kit::bus::Event::new(FROM_RS, "rs", json!({"n": 1}))
        .with_workspace_id("ws_1")
        .with_subject("deal/1")
        .with_extension("traceid", "t-1")
        .with_extension("retries", 2)
        .with_extension("urgent", true);
    publish(&rs.bus, sent.clone());
    settle_exactly("Go hub gets the Rust event", 1, || go.count(FROM_RS, "rs"));
    let got = go.got(FROM_RS).expect("delivered");
    assert_eq!(got["workspace_id"], "ws_1");
    assert_eq!(got["subject"], "deal/1");
    assert_eq!(
        got["extensions"],
        json!({"traceid": "t-1", "retries": 2, "urgent": true})
    );

    let from_go = hop_top_kit::bus::Event::new(FROM_GO, "go", json!({"n": 2}))
        .with_workspace_id("ws_2")
        .with_subject("deal/2")
        .with_extension("traceid", "t-2");
    go.publish_event(&from_go);
    let e = rx
        .recv_timeout(WATCHDOG)
        .expect("Rust client gets the Go event");
    assert_eq!(e.workspace_id, "ws_2");
    assert_eq!(e.subject, "deal/2");
    assert_eq!(e.extensions, from_go.extensions);
    assert_eq!(e.payload, json!({"n": 2}));
}

/// The reverse: a Rust hub and a Go client, both asking for CloudEvents.
#[test]
fn rust_hub_go_client_negotiate_cloudevents() {
    if !enabled() {
        return;
    }
    let hub = Hub::start(opts("rs-hub", Some("xlang-secret")).frames(FrameFormat::CloudEvents));
    let mut go = GoNode::client(
        "go-client",
        &hub.url,
        &["-token", "xlang-secret", "-frames", "cloudevents"],
    );
    let (tx, rx) = mpsc::channel();
    let tx = Mutex::new(tx);
    hub.bus.subscribe(FROM_GO, move |e| {
        let _ = tx.lock().unwrap().send(e.clone());
        Ok(())
    });

    let from_go = hop_top_kit::bus::Event::new(FROM_GO, "go", json!({"n": 1}))
        .with_workspace_id("ws_1")
        .with_subject("deal/1")
        .with_extension("traceid", "t-1")
        .with_extension("retries", 4);
    go.publish_event(&from_go);
    let e = rx
        .recv_timeout(WATCHDOG)
        .expect("Rust hub gets the Go event");
    assert_eq!(
        (e.workspace_id.as_str(), e.subject.as_str()),
        ("ws_1", "deal/1")
    );
    assert_eq!(e.extensions, from_go.extensions);

    let sent = hop_top_kit::bus::Event::new(FROM_RS, "rs", json!({"n": 2}))
        .with_workspace_id("ws_2")
        .with_extension("urgent", false);
    publish(&hub.bus, sent);
    settle_exactly("Go client gets the Rust event", 1, || {
        go.count(FROM_RS, "rs")
    });
    let got = go.got(FROM_RS).expect("delivered");
    assert_eq!(got["workspace_id"], "ws_2");
    assert_eq!(got["extensions"], json!({"urgent": false}));
}

// --- streams: a Go hub, a Rust client, kill and reconnect ---------------

const SECRET: &str = "xlang-secret";

fn stream_client(origin: &str) -> Peer {
    Peer::new(
        opts(origin, Some(SECRET)).backoff(Duration::from_millis(20), Duration::from_millis(50)),
    )
}

/// What a client saw: events with their stream positions, and the
/// adapter's link events.
struct Seen {
    rx: mpsc::Receiver<(String, Value, Option<u64>)>,
}

fn seen(bus: &hop_top_kit::bus::DynBus, pattern: &str) -> Seen {
    let (tx, rx) = mpsc::channel();
    let tx = Mutex::new(tx);
    bus.subscribe_ctx(pattern, move |ctx, e| {
        let pos = hop_top_kit::bus::stream::StreamPosition::from_context(ctx).map(|p| p.offset);
        let _ = tx
            .lock()
            .unwrap()
            .send((e.topic.as_str().to_string(), e.payload.clone(), pos));
        Ok(())
    });
    Seen { rx }
}

impl Seen {
    fn next(&self, want: &str) -> (Value, Option<u64>) {
        let (t, p, pos) = self
            .rx
            .recv_timeout(WATCHDOG)
            .unwrap_or_else(|_| panic!("timeout waiting for {want}"));
        assert_eq!(t, want, "payload {p}");
        (p, pos)
    }

    fn quiet(&self) {
        if let Ok((t, p, _)) = self.rx.recv_timeout(Duration::from_millis(400)) {
            panic!("unexpected {t} {p}");
        }
    }
}

const LINK_UP: &str = "kit.runtime.link.connected";
const LINK_DOWN: &str = "kit.runtime.link.disconnected";
const GAP: &str = "kit.runtime.stream.invalidated";

/// Go hub, Rust client: the link drops, the hub publishes while it is
/// down, and the client resumes with every missed event in order, once,
/// each with its position.
#[test]
fn go_hub_rust_client_resume_replays_missed_in_order() {
    if !enabled() {
        return;
    }
    let mut go = GoNode::hub("go-hub", &["-token", SECRET]);
    let rs = stream_client("rs-client");
    let events = seen(&rs.bus, "#");
    rs.connect(&go.url).expect("connect");
    let (up, _) = events.next(LINK_UP);
    assert_eq!(up["format"], "kit");
    assert!(
        up["stream"].as_str().is_some_and(|s| s.starts_with("stm_")),
        "{up}"
    );
    let stream = up["stream"].as_str().unwrap().to_string();
    for n in 1..=2 {
        go.publish("acme.crm.deal.created", "go", json!({"n": n}));
    }
    assert_eq!(
        events.next("acme.crm.deal.created"),
        (json!({"n": 1}), Some(1))
    );
    assert_eq!(
        events.next("acme.crm.deal.created"),
        (json!({"n": 2}), Some(2))
    );

    go.control("hold");
    go.control("drop");
    events.next(LINK_DOWN);
    for n in 3..=4 {
        go.publish("acme.crm.deal.created", "go", json!({"n": n}));
    }
    go.control("release");
    let (up, _) = events.next(LINK_UP);
    assert_eq!(up["resume"], "replaying", "{up}");
    assert_eq!(up["stream"], stream.as_str(), "the same stream");
    go.publish("acme.crm.deal.created", "go", json!({"n": 5}));
    for n in 3..=5 {
        let (p, pos) = events.next("acme.crm.deal.created");
        assert_eq!((p, pos), (json!({"n": n}), Some(n)), "in order, once");
    }
    events.quiet();
    let pos = rs.net.position(&go.url).expect("position");
    assert_eq!((pos.offset, pos.stream.as_str()), (5, stream.as_str()));
}

/// The hub's log is smaller than what was missed: a reset and the gap
/// signal, then live events resume.
#[test]
fn go_hub_rust_client_out_of_range_sends_reset() {
    if !enabled() {
        return;
    }
    let mut go = GoNode::hub("go-hub", &["-token", SECRET, "-log", "2"]);
    let rs = stream_client("rs-client");
    let events = seen(&rs.bus, "#");
    rs.connect(&go.url).expect("connect");
    events.next(LINK_UP);
    go.publish("acme.crm.deal.created", "go", json!({"n": 1}));
    events.next("acme.crm.deal.created");

    go.control("hold");
    go.control("drop");
    events.next(LINK_DOWN);
    for n in 2..=6 {
        go.publish("acme.crm.deal.updated", "go", json!({"n": n}));
    }
    go.control("release");
    let (up, _) = events.next(LINK_UP);
    assert_eq!(up["resume"], "reset", "{up}");
    let (gap, _) = events.next(GAP);
    assert_eq!(gap["reason"], "evicted", "{gap}");
    assert_eq!(
        (gap["after"].as_str(), gap["head"].as_str()),
        (Some("1"), Some("6"))
    );
    go.publish("acme.crm.deal.closed", "go", json!({"n": 7}));
    let (_, pos) = events.next("acme.crm.deal.closed");
    assert_eq!(pos, Some(7));
}

/// The Go hub process is killed and a new one takes its address: a new
/// stream, so the client resets instead of resuming into the wrong log.
#[test]
fn go_hub_killed_and_restarted_resets_the_stream() {
    if !enabled() {
        return;
    }
    let port = {
        let l = std::net::TcpListener::bind("127.0.0.1:0").unwrap();
        l.local_addr().unwrap().port()
    };
    let addr = format!("127.0.0.1:{port}");
    let mut go = GoNode::hub_on(&addr, "go-hub", &["-token", SECRET]);
    let rs = stream_client("rs-client");
    let events = seen(&rs.bus, "#");
    rs.connect(&go.url).expect("connect");
    let (up, _) = events.next(LINK_UP);
    let first = up["stream"].as_str().unwrap().to_string();
    go.publish("acme.crm.deal.created", "go", json!({"n": 1}));
    events.next("acme.crm.deal.created");

    let url = go.url.clone();
    go.kill();
    events.next(LINK_DOWN);
    let mut go2 = GoNode::hub_on(&addr, "go-hub", &["-token", SECRET]);
    assert_eq!(go2.url, url);
    // The client's redial loop finds the new process.
    let mut up = None;
    while up.is_none() {
        let (t, p, _) = events.rx.recv_timeout(WATCHDOG).expect("reconnect");
        match t.as_str() {
            LINK_UP => up = Some(p),
            LINK_DOWN => {}
            other => panic!("unexpected {other} {p}"),
        }
    }
    let up = up.unwrap();
    assert_eq!(up["resume"], "reset", "{up}");
    assert_ne!(up["stream"], first.as_str(), "a new stream id");
    let (gap, _) = events.next(GAP);
    assert_eq!(gap["reason"], "stream", "{gap}");
    go2.publish("acme.crm.deal.updated", "go", json!({"n": 2}));
    let (p, pos) = events.next("acme.crm.deal.updated");
    assert_eq!((p, pos), (json!({"n": 2}), Some(1)));
}

/// The Rust client's outbox: events published while the link is down
/// reach the Go hub, in order, when it comes back.
#[test]
fn go_hub_rust_client_outbox_flushes_in_order() {
    if !enabled() {
        return;
    }
    let mut go = GoNode::hub("go-hub", &["-token", SECRET]);
    let rs = Peer::new(
        opts("rs-client", Some(SECRET))
            .outbox()
            .backoff(Duration::from_millis(20), Duration::from_millis(50)),
    );
    let events = seen(&rs.bus, "kit.runtime.link.#");
    rs.connect(&go.url).expect("connect");
    events.next(LINK_UP);
    publish(&rs.bus, ev("acme.crm.deal.created", "rs", json!({"n": 0})));
    settle_exactly("the first event arrives", 1, || {
        go.count("acme.crm.deal.created", "rs")
    });

    go.control("hold");
    go.control("drop");
    events.next(LINK_DOWN);
    for n in 1..=3 {
        publish(&rs.bus, ev("acme.crm.deal.created", "rs", json!({"n": n})));
    }
    sleep_ms(200);
    assert_eq!(
        go.count("acme.crm.deal.created", "rs"),
        1,
        "held while down"
    );
    go.control("release");
    events.next(LINK_UP);
    publish(&rs.bus, ev("acme.crm.deal.created", "rs", json!({"n": 4})));
    settle_exactly("the outbox flushes", 5, || {
        go.count("acme.crm.deal.created", "rs")
    });
    assert_eq!(
        go.payloads("acme.crm.deal.created"),
        (0..=4).map(|n| json!({"n": n})).collect::<Vec<_>>(),
        "in order, once each"
    );
}

/// Remote subscribe against the Go hub: the new set applies after the
/// ack's offset.
#[test]
fn go_hub_rust_client_subscribe_filters() {
    if !enabled() {
        return;
    }
    let mut go = GoNode::hub("go-hub", &["-token", SECRET]);
    let rs = stream_client("rs-client");
    let events = seen(&rs.bus, "#");
    rs.connect(&go.url).expect("connect");
    events.next(LINK_UP);
    let (n, url) = (rs.net.clone(), go.url.clone());
    let at = within(move || {
        n.subscribe(
            &hop_top_kit::bus::Context::background(),
            &url,
            ["acme.billing.#"],
        )
    })
    .expect("subscribe");
    assert_eq!(
        at, 0,
        "nothing was published yet: the ack's offset is the head"
    );
    go.publish("acme.crm.deal.created", "go", json!({"n": 1}));
    go.publish("acme.billing.invoice.paid", "go", json!({"n": 2}));
    let (p, pos) = events.next("acme.billing.invoice.paid");
    assert_eq!((p, pos), (json!({"n": 2}), Some(2)));
    events.quiet();
}
