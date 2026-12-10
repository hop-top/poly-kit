//! Moving events: the outbound forwarder (with relay) and the inbound
//! reader. Go's `forwardToRemotes` and `readLoop` on legacy links.

use std::sync::atomic::Ordering;
use std::sync::{Arc, PoisonError};

use futures_util::future::join_all;

use super::adapter::{Inner, NetworkOrigin};
use super::conn::{drain, is_capacity, read_next, too_big_reason, Link, Read, WsSource};
use super::conn::{STATUS_GOING_AWAY, STATUS_TOO_BIG};
use super::error::NetworkError;
use super::wire::{decode_event, encode_event};
use crate::bus::cloudevents::FrameFormat;
use crate::bus::context::Context;
use crate::bus::event::Event;
use crate::bus::stream::{
    decode_event_frame, is_reserved_topic, Delivery, DeliveryMarker, Inbound, LinkFailure,
};

impl Inner {
    /// The async `#` subscriber: forwards an accepted event to the peers.
    ///
    /// Local events go out stamped with this adapter's origin id. Events
    /// the adapter injected from the network go out only in relay mode,
    /// keeping the origin of the adapter that first published them, and
    /// never to the peer with that origin. The filter applies to both.
    ///
    /// This feeds the accepted links. Outbound links are fed from the
    /// send log by their writers (see `outbox`); a bus that cannot report
    /// publishes in order has no ordered log, so this appends to it, in
    /// whatever order the tasks run.
    pub(crate) async fn observe(&self, ctx: Context, e: Event) {
        let Some((origin, via)) = self.route(&ctx, &e) else {
            return;
        };
        if !self.ordered {
            self.append(e.clone(), origin.clone(), via, false);
        }
        let links: Vec<Arc<Link>> = self
            .state()
            .conns
            .values()
            .filter(|l| {
                let peer = l.peer_origin();
                !l.outbound && l.id != via && (peer.is_empty() || peer != origin)
            })
            .cloned()
            .collect();
        // One encoding per negotiated format; a frame that cannot be
        // encoded is reported and not sent, as in Go.
        let mut frames: Vec<(FrameFormat, Option<String>)> = Vec::new();
        let mut sends = Vec::new();
        for l in &links {
            if !frames.iter().any(|(f, _)| *f == l.format) {
                let frame = match encode_event(l.format, &e, &origin) {
                    Ok(frame) => Some(frame),
                    Err(err) => {
                        self.report_err(NetworkError::Encode(err.to_string())).await;
                        None
                    }
                };
                frames.push((l.format, frame));
            }
            if let Some((_, Some(frame))) = frames.iter().find(|(f, _)| *f == l.format) {
                sends.push(self.forward(l, frame.clone()));
            }
        }
        join_all(sends).await;
    }

    /// Writes one frame to `link`. The third failure in a row evicts the
    /// link; its reader then reconnects an outbound address.
    async fn forward(&self, link: &Arc<Link>, frame: String) {
        let fault = self
            .write_fault
            .lock()
            .unwrap_or_else(PoisonError::into_inner)
            .clone();
        let ok = match fault {
            Some(f) if f(&frame) => false,
            _ => link.write(frame).await.is_ok(),
        };
        if link.record_write(ok) {
            {
                let mut st = self.state();
                if st
                    .conns
                    .get(&link.addr)
                    .is_some_and(|l| Arc::ptr_eq(l, link))
                {
                    st.conns.remove(&link.addr);
                }
            }
            link.close(STATUS_GOING_AWAY, "write failures");
        }
    }

    /// Reads `link` until it closes, injecting events into the bus, then
    /// unregisters it and reconnects an outbound address.
    pub(crate) async fn read_loop(self: Arc<Self>, link: Arc<Link>, mut source: WsSource) {
        loop {
            let read = tokio::select! {
                biased;
                () = link.closing.wait() => break,
                r = read_next(&mut source) => r,
            };
            match read {
                Read::Data(d) => {
                    let live = if link.outbound {
                        self.on_outbound_frame(&link, &d).await
                    } else {
                        self.on_frame(&link, &d).await;
                        true
                    };
                    if !live {
                        break;
                    }
                }
                Read::Closed(_) => break,
                Read::Failed(e) => {
                    if is_capacity(&e) {
                        link.close(STATUS_TOO_BIG, &too_big_reason());
                    }
                    break;
                }
            }
        }
        link.send_close().await;
        // Keep reading so the close handshake completes either way.
        drain(&mut source).await;
        link.mark_down();
        drop(source);
        link.release().await;
        if link.outbound {
            // The writer stops with the link; its pending requests fail.
            link.wdone.wait().await;
            link.fail_pending();
        }
        // Go's linkDown: an address disconnect forgot is final.
        let down = {
            let mut st = self.state();
            if st
                .conns
                .get(&link.addr)
                .is_some_and(|l| Arc::ptr_eq(l, &link))
            {
                st.conns.remove(&link.addr);
            }
            let window = self.stable_after();
            match st.peers.get_mut(&link.addr) {
                Some(p) if link.outbound => {
                    // A link shorter than the stability window counts as
                    // a failed attempt: the redial backs off further.
                    if p.up_at.is_some_and(|t| t.elapsed() < window) {
                        p.flaps = p.flaps.saturating_add(1);
                    } else {
                        p.flaps = 0;
                    }
                    p.client.link_down()
                }
                _ => None,
            }
        };
        if link.outbound && !self.closed.load(Ordering::SeqCst) {
            match down {
                Some(d) => {
                    let n = &d.disconnected;
                    self.publish_disconnected(&link.addr, n.is_final, &n.code)
                        .await;
                    if d.reconnect {
                        self.go_reconnect_after_drop(&link.addr);
                    }
                }
                // The address was forgotten while the link was up.
                None => self.publish_disconnected(&link.addr, true, "").await,
            }
        }
        link.done.fire();
        self.tasks.done();
    }

    /// One frame of an outbound link, through the stream core: control
    /// frames settle requests, move the position or report a gap; event
    /// frames are delivered once, in offset order, with their position.
    /// False once the link must close (a protocol error).
    async fn on_outbound_frame(self: &Arc<Self>, link: &Arc<Link>, data: &[u8]) -> bool {
        let inbound = self
            .state()
            .peers
            .get_mut(&link.addr)
            .map(|p| p.client.on_frame(data));
        let inbound = match inbound {
            None => return true,
            Some(Ok(i)) => i,
            Some(Err(f)) => return self.protocol_error(link, f).await,
        };
        match inbound {
            Inbound::Ignored | Inbound::Position | Inbound::Acked(_) => true,
            Inbound::Reply { id, result } => {
                link.settle(&id, result);
                true
            }
            Inbound::Invalidated(gap) => {
                self.invalidate(&link.addr, &gap).await;
                true
            }
            Inbound::Event(frame) => {
                // An unusable frame is dropped, the link kept.
                let Ok(decoded) = decode_event_frame(data, false) else {
                    return true;
                };
                let (event, origin) = (decoded.frame.event, decoded.frame.origin);
                if !origin.is_empty() {
                    link.learn_origin(&origin);
                }
                let decision = self.state().peers.get_mut(&link.addr).map(|p| {
                    p.client
                        .on_event(frame.offset_member(), &origin, event.topic.as_str())
                });
                let position = match decision {
                    None | Some(Ok(Delivery::Drop)) => return true,
                    Some(Ok(Delivery::Deliver(p))) => p,
                    Some(Err(f)) => return self.protocol_error(link, f).await,
                };
                // A frame without an origin would slip past every loop
                // check: stamp it with the link's origin, else this
                // adapter's own, as Go does.
                let origin = if origin.is_empty() {
                    Some(link.peer_origin())
                        .filter(|o| !o.is_empty())
                        .unwrap_or_else(|| self.origin_id.clone())
                } else {
                    origin
                };
                let mut ctx = link
                    .ctx
                    .with_value(NetworkOrigin {
                        origin,
                        via: link.id,
                    })
                    .with_value(DeliveryMarker(link.addr.clone()));
                if let Some(p) = position {
                    ctx = ctx.with_value(p);
                }
                let bus = Arc::clone(&self.bus);
                let _ = tokio::task::spawn_blocking(move || {
                    let _ = bus.publish(&ctx, &event);
                })
                .await;
                true
            }
        }
    }

    /// A live link broke the stream protocol: reported, closed with 1002;
    /// the dialer reconnects and resumes.
    async fn protocol_error(&self, link: &Link, f: LinkFailure) -> bool {
        self.report_err(NetworkError::Protocol(f.error)).await;
        link.close(f.close.status, f.close.reason);
        false
    }

    /// Injects one inbound frame: learns the peer's origin, drops frames
    /// this adapter originated and the adapter's reserved topics, stamps
    /// an empty origin, and publishes the rest marked as
    /// network-originated, with the link it arrived on. The publish runs
    /// on the blocking pool: it runs bus handlers, which may block.
    async fn on_frame(&self, link: &Link, data: &[u8]) {
        let Some((event, origin)) = decode_event(data) else {
            return;
        };
        if !origin.is_empty() {
            link.learn_origin(&origin);
        }
        if origin == self.origin_id || is_reserved_topic(event.topic.as_str()) {
            return;
        }
        // A frame without an origin (a CloudEvents frame without
        // kitorigin, say) would slip past every loop check: stamp it with
        // the link's origin, else this adapter's own, as Go does.
        let origin = if origin.is_empty() {
            Some(link.peer_origin())
                .filter(|o| !o.is_empty())
                .unwrap_or_else(|| self.origin_id.clone())
        } else {
            origin
        };
        let ctx = link.ctx.with_value(NetworkOrigin {
            origin,
            via: link.id,
        });
        let bus = Arc::clone(&self.bus);
        let _ = tokio::task::spawn_blocking(move || {
            let _ = bus.publish(&ctx, &event);
        })
        .await;
    }
}
