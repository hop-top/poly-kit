//! The send log and the outbound writer: Go's log plumbing in
//! `network_stream.go` and `link.drain`/`link.send` on outbound links.
//!
//! The adapter appends every event it would forward to one ring log
//! ([`RingLog`]); each outbound address keeps a cursor into it
//! (`StreamClient`'s writer) and one writer task per live link sends
//! what follows the cursor. With the outbox on the cursor survives
//! disconnects, so events published while the address is down are sent,
//! in order, when it comes back; the log size bounds it, the oldest are
//! dropped first and counted.
//!
//! The decisions (what to send, what was dropped or skipped, the rewind
//! after a failed write) are the stream core's; this file moves bytes.

use std::sync::{Arc, MutexGuard, PoisonError};
use std::time::Duration;

use super::adapter::{Inner, NetworkAdapter, NetworkOrigin};
use super::conn::Link;
use super::error::NetworkError;
use crate::bus::context::Context;
use crate::bus::event::Event;
use crate::bus::stream::{encode_event_frame, is_reserved_topic, LogEntry, RingLog, StreamLog};

/// Receives a count for an address: outbox drops and skipped entries.
pub(crate) type CountFunc = Arc<dyn Fn(&str, u64) + Send + Sync>;

impl NetworkAdapter {
    /// Events the outbox dropped for `addr`: evicted from the send log
    /// while the address was down. Go's `OutboxDropped`.
    pub fn outbox_dropped(&self, addr: &str) -> u64 {
        self.0
            .state()
            .peers
            .get(addr)
            .map_or(0, |p| p.client.outbox_dropped())
    }

    /// Log entries a link to `addr` skipped because they were evicted
    /// before its writer reached them. Go's `Skipped`.
    pub fn skipped(&self, addr: &str) -> u64 {
        self.0
            .state()
            .peers
            .get(addr)
            .map_or(0, |p| p.client.skipped())
    }
}

impl Inner {
    pub(crate) fn log(&self) -> MutexGuard<'_, RingLog> {
        // Every critical section is an append or a read.
        self.log.lock().unwrap_or_else(PoisonError::into_inner)
    }

    /// Whether the adapter forwards `e`, and with which origin and
    /// arrival link: Go's `observe` front half. Local events always;
    /// network events only in relay mode, with the origin they arrived
    /// with. `via` is 0 for a local event.
    pub(crate) fn route(&self, ctx: &Context, e: &Event) -> Option<(String, u64)> {
        if self.closed.load(std::sync::atomic::Ordering::SeqCst)
            || is_reserved_topic(e.topic.as_str())
        {
            return None;
        }
        let (origin, via) = match ctx.value::<NetworkOrigin>() {
            Some(n) if self.relay => (n.origin.clone(), n.via),
            Some(_) => return None,
            None => (self.origin_id.clone(), 0),
        };
        self.filter
            .matches(e.topic.as_str())
            .then_some((origin, via))
    }

    /// The publish observer: appends an accepted event to the log when
    /// the adapter would forward it, in publish order.
    pub(crate) fn on_published(&self, ctx: &Context, e: &Event) {
        if let Some((origin, via)) = self.route(ctx, e) {
            self.append(e.clone(), origin, via, false);
        }
    }

    pub(crate) fn append(&self, event: Event, origin: String, via: u64, marker: bool) {
        let head = self.log().append(LogEntry {
            offset: 0,
            event,
            origin,
            marker,
            via,
        });
        self.log_head.send_replace(head);
    }

    /// Logs a gap marker so downstream stream links learn of a hole in
    /// what this relay saw: Go's `appendMarker`.
    pub(crate) fn append_marker(&self) {
        let event = Event::new(
            "kit.runtime.stream.marker",
            crate::bus::stream::NETWORK_EVENT_SOURCE,
            serde_json::Value::Null,
        );
        self.append(event, String::new(), 0, true);
    }

    /// The writer of one outbound link: sends the log after the
    /// address's cursor, again whenever an entry is appended, until the
    /// link closes. Go's `writeLoop` on an outbound link.
    pub(crate) async fn write_loop(self: Arc<Self>, link: Arc<Link>) {
        let mut seen = self.log_head.subscribe();
        loop {
            // Anything appended after this point wakes the wait below.
            seen.borrow_and_update();
            if !self.drain(&link).await {
                break;
            }
            tokio::select! {
                biased;
                () = link.closing.wait() => break,
                r = seen.changed() => {
                    if r.is_err() {
                        break;
                    }
                }
            }
        }
        link.wdone.fire();
    }

    /// Sends every entry after the link's cursor. False once the link
    /// must stop: it closed, or a write failed.
    async fn drain(&self, link: &Arc<Link>) -> bool {
        loop {
            let step = {
                let mut st = self.state();
                let current = st
                    .conns
                    .get(&link.addr)
                    .is_some_and(|l| Arc::ptr_eq(l, link));
                let Some(peer) = st.peers.get_mut(&link.addr).filter(|_| current) else {
                    return false;
                };
                let log = self.log();
                let stream = peer.client.is_stream();
                peer.client.next_batch(&*log).map(|b| (b, stream))
            };
            let Some((batch, stream)) = step else {
                return true;
            };
            if batch.outbox_dropped > 0 {
                self.count(&self.on_outbox_drop, &link.addr, batch.outbox_dropped)
                    .await;
            }
            if batch.skipped > 0 {
                self.count(&self.on_skip, &link.addr, batch.skipped).await;
                self.report_err(NetworkError::Skipped {
                    addr: super::session::redact_addr(&link.addr),
                    count: batch.skipped,
                })
                .await;
            }
            for e in batch.send {
                // The link an event arrived on never gets it back.
                if e.via != 0 && e.via == link.id {
                    continue;
                }
                let offset = stream.then_some(e.offset);
                let frame = match encode_event_frame(link.format, &e.event, &e.origin, offset) {
                    Ok(f) => f,
                    Err(err) => {
                        self.report_err(NetworkError::Encode(err.to_string())).await;
                        continue;
                    }
                };
                if self.write_frame(link, frame).await {
                    if let Some(p) = self.state().peers.get_mut(&link.addr) {
                        p.client.write_ok();
                    }
                    continue;
                }
                let close = self
                    .state()
                    .peers
                    .get_mut(&link.addr)
                    .and_then(|p| p.client.write_failed(e.offset));
                if let Some(c) = close {
                    link.close(c.status, c.reason);
                    return false;
                }
            }
        }
    }

    /// One write, through the test seam when armed.
    async fn write_frame(&self, link: &Link, frame: String) -> bool {
        let fault = self
            .write_fault
            .lock()
            .unwrap_or_else(PoisonError::into_inner)
            .clone();
        if fault.is_some_and(|f| f(&frame)) {
            return false;
        }
        link.write(frame).await.is_ok()
    }

    /// Calls `f` with a count, on the blocking pool: it is caller code.
    async fn count(&self, f: &Option<CountFunc>, addr: &str, n: u64) {
        if let Some(f) = f.clone() {
            let addr = addr.to_string();
            let _ = tokio::task::spawn_blocking(move || f(&addr, n)).await;
        }
    }

    /// The heartbeat watchdog of an outbound stream link: every
    /// interval the core counts the frames that arrived; after three
    /// silent ones it closes the link as `timeout`.
    pub(crate) async fn watchdog(self: Arc<Self>, link: Arc<Link>, every: Duration) {
        let mut ticker = tokio::time::interval(every);
        ticker.set_missed_tick_behavior(tokio::time::MissedTickBehavior::Delay);
        ticker.tick().await;
        loop {
            tokio::select! {
                () = link.closing.wait() => return,
                _ = ticker.tick() => {}
            }
            let close = {
                let mut st = self.state();
                let current = st
                    .conns
                    .get(&link.addr)
                    .is_some_and(|l| Arc::ptr_eq(l, &link));
                st.peers
                    .get_mut(&link.addr)
                    .filter(|_| current)
                    .and_then(|p| p.client.heartbeat_tick())
            };
            if let Some(c) = close {
                link.close(c.status, c.reason);
                return;
            }
        }
    }
}
