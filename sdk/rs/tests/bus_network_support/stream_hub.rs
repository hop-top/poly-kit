//! A scripted stream acceptor for the dialer-side tests: the acceptor half
//! of Go's stream links, built on the stream core's primitives, over a
//! real WebSocket. Not a product feature: this crate's adapter accepts
//! links without streams. The Go hub is exercised by the cross-language
//! gate (`bus_network_crosslang.rs`).
//!
//! What it does, as Go's acceptor does: reads the auth frame, answers it
//! (a plain ack, an extended ack without a stream, or the stream ack with
//! the resume decision), then runs one writer per link over its log with
//! the link's subscriptions, and applies the dialer's subscribe and
//! unsubscribe requests in order with the events. It also records every
//! event frame a dialer sends it.

#![allow(dead_code)]

use std::sync::atomic::{AtomicBool, AtomicU64, Ordering};
use std::sync::{Arc, Condvar, Mutex, PoisonError};
use std::thread;
use std::time::Duration;

use futures_util::{SinkExt, StreamExt};
use hop_top_kit::bus::cloudevents::FrameFormat;
use hop_top_kit::bus::stream::{
    acceptor_control, classify_frame, decide_resume, decode_event_frame, encode_ack,
    encode_ack_reply, encode_error_reply, encode_event_frame, encode_position,
    encode_session_error, entry_delivers, parse_auth_frame, AcceptorControl, AuthFrameError,
    FrameKind, LogEntry, PositionInfo, RingLog, StreamCaps, StreamError, StreamInfo, StreamLog,
    SubState, STREAMS_VERSION,
};
use hop_top_kit::bus::Event;
use serde_json::Value;
use tokio::net::TcpListener;
use tokio::sync::Notify;
use tokio_tungstenite::tungstenite::protocol::frame::coding::CloseCode;
use tokio_tungstenite::tungstenite::protocol::CloseFrame;
use tokio_tungstenite::tungstenite::Message;

/// What the hub does.
#[derive(Clone)]
pub struct HubOpts {
    /// Ring log size.
    pub log_size: usize,
    /// Wait for an auth frame and answer it. Without it the first frame
    /// is already an event and links are legacy.
    pub handshake: bool,
    /// Speak streams to a dialer that asks. Off: a dialer's caps are
    /// answered without a stream.
    pub streams: bool,
    /// The heartbeat interval advertised in the ack (1000..).
    pub heartbeat_ms: u64,
    /// The cap on one link's subscribed patterns.
    pub max_subscriptions: usize,
    /// Never answer a subscribe request that names this pattern.
    pub mute_pattern: Option<String>,
}

impl Default for HubOpts {
    fn default() -> Self {
        HubOpts {
            log_size: 1024,
            handshake: true,
            streams: true,
            heartbeat_ms: 15_000,
            max_subscriptions: 1000,
            mute_pattern: None,
        }
    }
}

/// An event frame a dialer sent the hub.
#[derive(Clone, Debug)]
pub struct Received {
    pub event: Event,
    pub origin: String,
}

#[derive(Default)]
struct Gate {
    /// Handshakes wait while armed.
    armed: bool,
    /// Handshakes are refused (1008) once released.
    reject: bool,
}

struct Shared {
    opts: HubOpts,
    log: Mutex<RingLog>,
    appended: Notify,
    gate: Mutex<Gate>,
    gate_changed: Notify,
    drop_links: Notify,
    /// Counts `drop_links` calls: `Notify::notify_waiters` is lost on a
    /// link between two selects, the count is not.
    drops: AtomicU64,
    tick: Notify,
    ticks: AtomicU64,
    raw: Mutex<Vec<String>>,
    received: Mutex<Vec<Received>>,
    received_cv: Condvar,
    requests: Mutex<Vec<String>>,
    handshakes: Mutex<Vec<Value>>,
    stop: AtomicBool,
    stopped: Notify,
}

/// A running hub.
pub struct StreamHub {
    pub url: String,
    shared: Arc<Shared>,
    thread: Option<thread::JoinHandle<()>>,
}

impl StreamHub {
    pub fn start(opts: HubOpts) -> StreamHub {
        let listener = std::net::TcpListener::bind("127.0.0.1:0").expect("bind");
        let addr = listener.local_addr().unwrap();
        Self::start_on(listener, opts, &format!("ws://{addr}/"))
    }

    /// Starts on a listener the caller bound (a fixed port).
    pub fn start_on(listener: std::net::TcpListener, opts: HubOpts, url: &str) -> StreamHub {
        listener.set_nonblocking(true).unwrap();
        let shared = Arc::new(Shared {
            log: Mutex::new(RingLog::new("stm_hub", opts.log_size)),
            opts,
            appended: Notify::new(),
            gate: Mutex::new(Gate::default()),
            gate_changed: Notify::new(),
            drop_links: Notify::new(),
            drops: AtomicU64::new(0),
            tick: Notify::new(),
            ticks: AtomicU64::new(0),
            raw: Mutex::new(Vec::new()),
            received: Mutex::new(Vec::new()),
            received_cv: Condvar::new(),
            requests: Mutex::new(Vec::new()),
            handshakes: Mutex::new(Vec::new()),
            stop: AtomicBool::new(false),
            stopped: Notify::new(),
        });
        let s = Arc::clone(&shared);
        let thread = thread::spawn(move || {
            let rt = tokio::runtime::Builder::new_multi_thread()
                .worker_threads(2)
                .enable_all()
                .build()
                .unwrap();
            rt.block_on(async move {
                let listener = TcpListener::from_std(listener).unwrap();
                loop {
                    let (tcp, _) = tokio::select! {
                        () = s.stopped.notified() => return,
                        r = listener.accept() => match r { Ok(x) => x, Err(_) => continue },
                    };
                    let s = Arc::clone(&s);
                    tokio::spawn(async move {
                        if let Ok(ws) = tokio_tungstenite::accept_async(tcp).await {
                            serve(s, ws).await;
                        }
                    });
                }
            });
        });
        StreamHub {
            url: url.to_string(),
            shared,
            thread: Some(thread),
        }
    }

    /// The hub's stream id.
    pub fn stream_id(&self) -> String {
        self.log().id().to_string()
    }

    pub fn head(&self) -> u64 {
        self.log().head()
    }

    fn log(&self) -> std::sync::MutexGuard<'_, RingLog> {
        self.shared
            .log
            .lock()
            .unwrap_or_else(PoisonError::into_inner)
    }

    /// Appends an event with origin `hub` to the log; returns its offset.
    pub fn publish(&self, topic: &str) -> u64 {
        self.publish_event(Event::new(topic, "hub", serde_json::json!({})))
    }

    pub fn publish_event(&self, e: Event) -> u64 {
        let off = self.log().append(LogEntry {
            offset: 0,
            event: e,
            origin: "hub".into(),
            marker: false,
            via: 0,
        });
        self.shared.appended.notify_waiters();
        off
    }

    /// Holds every handshake until [`release`](Self::release).
    pub fn arm(&self) {
        self.shared.gate.lock().unwrap().armed = true;
    }

    /// Refuses (1008) the handshakes held or arriving until
    /// [`release`](Self::release) with `reject` false.
    pub fn set_reject(&self, reject: bool) {
        self.shared.gate.lock().unwrap().reject = reject;
    }

    pub fn release(&self) {
        {
            let mut g = self.shared.gate.lock().unwrap();
            g.armed = false;
            g.reject = false;
        }
        self.shared.gate_changed.notify_waiters();
    }

    /// Closes every link (1001), as a dropped connection.
    pub fn drop_links(&self) {
        self.shared.drops.fetch_add(1, Ordering::SeqCst);
        self.shared.drop_links.notify_waiters();
    }

    /// Sends a position frame on every stream link, as the acceptor's
    /// heartbeat does on a quiet link.
    pub fn tick(&self) {
        self.shared.ticks.fetch_add(1, Ordering::SeqCst);
        self.shared.tick.notify_waiters();
    }

    /// Sends `frame` as it is to every link, in order with the events.
    pub fn send_raw(&self, frame: &str) {
        self.shared.raw.lock().unwrap().push(frame.to_string());
        self.shared.appended.notify_waiters();
    }

    /// Waits for an event frame on `topic` a dialer sent.
    pub fn recv_topic(&self, topic: &str, within: Duration) -> Option<Received> {
        let mut g = self.shared.received.lock().unwrap();
        let deadline = std::time::Instant::now() + within;
        loop {
            if let Some(i) = g.iter().position(|r| r.event.topic.as_str() == topic) {
                return Some(g.remove(i));
            }
            let left = deadline.checked_duration_since(std::time::Instant::now())?;
            g = self.shared.received_cv.wait_timeout(g, left).unwrap().0;
        }
    }

    /// The topics a dialer sent, in arrival order, not yet taken.
    pub fn received_topics(&self) -> Vec<String> {
        let g = self.shared.received.lock().unwrap();
        g.iter()
            .map(|r| r.event.topic.as_str().to_string())
            .collect()
    }

    /// The subscribe/unsubscribe requests the hub applied, as
    /// `type:patterns` text.
    pub fn requests(&self) -> Vec<String> {
        self.shared.requests.lock().unwrap().clone()
    }

    /// The auth frames dialers sent, as JSON.
    pub fn handshakes(&self) -> Vec<Value> {
        self.shared.handshakes.lock().unwrap().clone()
    }

    pub fn stop(&mut self) {
        self.shared.stop.store(true, Ordering::SeqCst);
        self.shared.stopped.notify_waiters();
        // A permit for a waiter that has not registered yet.
        self.shared.stopped.notify_one();
        self.shared.drops.fetch_add(1, Ordering::SeqCst);
        self.shared.drop_links.notify_waiters();
        if let Some(t) = self.thread.take() {
            let _ = t.join();
        }
    }
}

impl Drop for StreamHub {
    fn drop(&mut self) {
        self.stop();
    }
}

fn caps(streams: u64) -> StreamCaps {
    StreamCaps {
        streams,
        frames: vec![FrameFormat::Kit, FrameFormat::CloudEvents],
        acks: 0,
    }
}

type Ws = tokio_tungstenite::WebSocketStream<tokio::net::TcpStream>;

async fn read_text(source: &mut futures_util::stream::SplitStream<Ws>) -> Option<String> {
    loop {
        match source.next().await? {
            Ok(Message::Text(t)) => return Some(t.to_string()),
            Ok(Message::Binary(b)) => return Some(String::from_utf8_lossy(&b).into_owned()),
            Ok(Message::Close(_)) | Err(_) => return None,
            Ok(_) => {}
        }
    }
}

async fn close_with(
    sink: &mut futures_util::stream::SplitSink<Ws, Message>,
    code: u16,
    reason: &str,
) {
    let _ = sink
        .send(Message::Close(Some(CloseFrame {
            code: CloseCode::from(code),
            reason: reason.to_string().into(),
        })))
        .await;
}

async fn serve(s: Arc<Shared>, ws: Ws) {
    let (mut sink, mut source) = ws.split();
    let mut subs = SubState::new();
    let mut peer_origin = String::new();
    let mut stream = false;
    let mut cursor;
    // Drops and ticks before this link existed are not its own.
    let drops_seen = s.drops.load(Ordering::SeqCst);
    let mut ticks_seen = s.ticks.load(Ordering::SeqCst);
    {
        let log = s.log.lock().unwrap_or_else(PoisonError::into_inner);
        cursor = log.head();
    }
    if s.opts.handshake {
        let Some(first) = tokio::time::timeout(Duration::from_secs(10), read_text(&mut source))
            .await
            .ok()
            .flatten()
        else {
            return;
        };
        if let Ok(v) = serde_json::from_str::<Value>(&first) {
            s.handshakes.lock().unwrap().push(v);
        }
        // The gate holds the handshake until released.
        loop {
            let changed = s.gate_changed.notified();
            tokio::pin!(changed);
            changed.as_mut().enable();
            let (armed, reject) = {
                let g = s.gate.lock().unwrap();
                (g.armed, g.reject)
            };
            if reject {
                close_with(&mut sink, 1008, "auth failed").await;
                return;
            }
            if !armed {
                break;
            }
            changed.await;
        }
        let (af, refused) = match parse_auth_frame(first.as_bytes()) {
            Ok(af) => (af, None),
            Err(AuthFrameError::InvalidAuth(_)) => {
                close_with(&mut sink, 1008, "invalid auth").await;
                return;
            }
            Err(AuthFrameError::Session { frame, error }) => (*frame, Some(error)),
        };
        if let Some(e) = refused {
            let _ = sink
                .send(Message::text(
                    String::from_utf8_lossy(&encode_session_error(&e)).into_owned(),
                ))
                .await;
            close_with(&mut sink, 1008, "invalid session").await;
            return;
        }
        peer_origin = af.origin.clone();
        let dialer_streams = af.caps.as_ref().map_or(0, |c| c.streams);
        stream = s.opts.streams && dialer_streams >= 1;
        let ack = if stream {
            let sess = af.session.clone().unwrap_or_default();
            if let Some(p) = &sess.subscribe {
                subs = subs.with_patterns(p.iter().cloned());
            }
            subs.scope = sess.scope.clone();
            let log = s.log.lock().unwrap_or_else(PoisonError::into_inner);
            let (outcome, at) =
                decide_resume(log.id(), log.oldest(), log.head(), sess.resume.as_ref());
            cursor = at;
            let si = StreamInfo {
                id: log.id().to_string(),
                oldest: log.oldest(),
                head: log.head(),
                heartbeat_ms: s.opts.heartbeat_ms,
            };
            encode_ack(
                true,
                &caps(STREAMS_VERSION),
                "hub",
                Some(&si),
                outcome.as_ref(),
            )
        } else {
            encode_ack(af.caps.is_some(), &caps(0), "hub", None, None)
        };
        if sink
            .send(Message::text(String::from_utf8_lossy(&ack).into_owned()))
            .await
            .is_err()
        {
            return;
        }
    }

    let mut wrote = false;
    let mut raw_sent = s.raw.lock().unwrap().len();
    loop {
        // Everything after the cursor that the link's subscriptions pass.
        loop {
            let entries = {
                let log = s.log.lock().unwrap_or_else(PoisonError::into_inner);
                log.read_after(cursor, 256)
            };
            if entries.is_empty() {
                break;
            }
            for e in entries {
                cursor = e.offset;
                if !entry_delivers(&subs, &peer_origin, &e) {
                    continue;
                }
                let frame = encode_event_frame(
                    FrameFormat::Kit,
                    &e.event,
                    &e.origin,
                    stream.then_some(e.offset),
                )
                .expect("encode");
                if sink.send(Message::text(frame)).await.is_err() {
                    return;
                }
                wrote = true;
            }
        }
        // Raw frames go out after the events published before them.
        let raws: Vec<String> = {
            let r = s.raw.lock().unwrap();
            r[raw_sent..].to_vec()
        };
        raw_sent += raws.len();
        for r in raws {
            if sink.send(Message::text(r)).await.is_err() {
                return;
            }
        }
        let _ = wrote;

        let appended = s.appended.notified();
        let drop_links = s.drop_links.notified();
        let tick = s.tick.notified();
        tokio::pin!(appended, drop_links, tick);
        appended.as_mut().enable();
        drop_links.as_mut().enable();
        tick.as_mut().enable();
        // A drop or tick, an append between the drain above and the
        // registration.
        if s.drops.load(Ordering::SeqCst) != drops_seen {
            close_with(&mut sink, 1001, "dropped").await;
            return;
        }
        let pending_tick = s.ticks.load(Ordering::SeqCst) != ticks_seen;
        {
            let log = s.log.lock().unwrap_or_else(PoisonError::into_inner);
            if log.head() > cursor || s.raw.lock().unwrap().len() > raw_sent {
                continue;
            }
        }
        tokio::select! {
            () = std::future::ready(()), if pending_tick => {
                ticks_seen = s.ticks.load(Ordering::SeqCst);
                if stream {
                    let id = s.log.lock().unwrap_or_else(PoisonError::into_inner).id().to_string();
                    let p = encode_position(&PositionInfo { stream: id, offset: cursor });
                    let _ = sink.send(Message::text(String::from_utf8_lossy(&p).into_owned())).await;
                }
            }
            () = &mut appended => {}
            () = &mut drop_links => {
                close_with(&mut sink, 1001, "dropped").await;
                return;
            }
            () = &mut tick => {
                ticks_seen = s.ticks.load(Ordering::SeqCst);
                if stream {
                    let id = s.log.lock().unwrap_or_else(PoisonError::into_inner).id().to_string();
                    let p = encode_position(&PositionInfo { stream: id, offset: cursor });
                    let _ = sink.send(Message::text(String::from_utf8_lossy(&p).into_owned())).await;
                }
            }
            msg = read_text(&mut source) => {
                let Some(data) = msg else { return };
                let (kind, members) = classify_frame(data.as_bytes(), stream);
                match (kind, members) {
                    (FrameKind::Control, Some(m)) => match acceptor_control(&m) {
                        AcceptorControl::Request(r) => {
                            let muted = s.opts.mute_pattern.as_ref().is_some_and(|p| {
                                r.patterns.as_ref().is_some_and(|ps| ps.contains(p))
                            });
                            if muted {
                                s.requests.lock().unwrap().push(format!("muted:{}", r.id));
                                continue;
                            }
                            match subs.apply(&r, s.opts.max_subscriptions) {
                                Ok(next) => {
                                    subs = next;
                                    s.requests.lock().unwrap().push(format!(
                                        "{}:{}",
                                        r.typ.as_str(),
                                        r.patterns.clone().unwrap_or_default().join(",")
                                    ));
                                    let a = encode_ack_reply(&r.id, cursor);
                                    let _ = sink.send(Message::text(String::from_utf8_lossy(&a).into_owned())).await;
                                }
                                Err(e) => {
                                    let e = hop_top_kit::bus::stream::CtlError { id: r.id.clone(), error: e };
                                    let a = encode_error_reply(&e);
                                    let _ = sink.send(Message::text(String::from_utf8_lossy(&a).into_owned())).await;
                                }
                            }
                        }
                        AcceptorControl::Reply(e) => {
                            let a = encode_error_reply(&e);
                            let _ = sink.send(Message::text(String::from_utf8_lossy(&a).into_owned())).await;
                        }
                        AcceptorControl::Ignore => {}
                    },
                    (FrameKind::Kit | FrameKind::CloudEvents, Some(_)) => {
                        if let Ok(f) = decode_event_frame(data.as_bytes(), false) {
                            s.received.lock().unwrap().push(Received {
                                event: f.frame.event,
                                origin: f.frame.origin,
                            });
                            s.received_cv.notify_all();
                        }
                    }
                    _ => {}
                }
            }
        }
    }
}

/// A [`StreamError`] helper for assertions.
pub fn code_of(e: &StreamError) -> &str {
    &e.code
}
