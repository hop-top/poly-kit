//! Positions and resume: Go's `peerState` cursor and `Position`, the
//! gap signal and the per-address client configuration.
//!
//! The rules (what to ask for on reconnect, how an ack's resume outcome
//! moves the position, what counts as a gap) are the stream core's
//! [`StreamClient`](crate::bus::stream::StreamClient); a dialer keeps its
//! position across reconnects and asks the acceptor to replay from it.

use std::sync::Arc;

use super::adapter::{Inner, NetworkAdapter};
use crate::bus::stream::{
    ClientConfig, GapInfo, StreamClient, StreamLog, StreamPosition, STREAMS_VERSION,
    TOPIC_STREAM_INVALIDATED,
};

impl NetworkAdapter {
    /// The dialer's position for `addr`: the last offset it handled from
    /// that peer's stream, with the stream id. `None` before the first
    /// stream link, after a link without streams, or for an address
    /// that is not registered: Go's `Position`.
    pub fn position(&self, addr: &str) -> Option<StreamPosition> {
        self.0.state().peers.get(addr)?.client.position()
    }
}

impl Inner {
    /// What this adapter asks of one outbound address.
    pub(crate) fn client_config(&self, addr: &str) -> ClientConfig {
        let mut c = ClientConfig::new(addr, self.origin_id.clone());
        c.caps = super::wire::caps(if self.ordered { STREAMS_VERSION } else { 0 });
        c.handshake = self.auth.is_some();
        c.format = self.frames;
        c.outbox = self.outbox;
        c.max_subscriptions = self.max_subscriptions;
        c.subscribe = self.subscribe.clone();
        c.scope = self.scope.clone();
        c.resume_from = self.seeds.get(addr).cloned();
        c
    }

    /// A new client for `addr`, its cursor at the log's head.
    pub(crate) fn new_client(&self, addr: &str) -> StreamClient {
        let log = self.log();
        StreamClient::new(self.client_config(addr), &*log as &dyn StreamLog)
    }

    /// Publishes the gap signal for `addr`; a relay also logs a gap
    /// marker so its own stream links learn of the hole: Go's
    /// `invalidate`.
    pub(crate) async fn invalidate(self: &Arc<Self>, addr: &str, gap: &GapInfo) {
        self.publish_from(addr, TOPIC_STREAM_INVALIDATED, gap.payload(addr))
            .await;
        if self.relay {
            self.append_marker();
        }
    }
}

/// A stream id for a new log: an `stm_` TypeID, as Go's `NewRingLog`
/// mints for an empty id.
pub(crate) fn new_stream_id() -> String {
    let mut random = [0u8; 10];
    getrandom::fill(&mut random).expect("bus: network: no random source for the stream id");
    let id = crate::bus::event::mint_event_id(std::time::SystemTime::now(), random);
    format!("stm_{}", id.strip_prefix("evt_").unwrap_or(&id))
}
