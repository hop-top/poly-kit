//! The bus network adapter: Go's `NetworkAdapter` over a native
//! WebSocket. Gated behind the `bus-network` feature.
//!
//! A [`NetworkAdapter`] bridges a bus to remote peers. Events published
//! locally go to every connected peer the [`TopicFilter`] lets through;
//! events read from a peer are published locally, marked so they are not
//! forwarded again. Every frame carries the origin id of the adapter that
//! first published it, which stops loops; with relay on, a hub forwards
//! inbound events to every other peer, so a star of peers sees each
//! event once.
//!
//! [`DynBus::builder().with_network(addrs)`](crate::bus::DynBusBuilder::with_network)
//! attaches one and dials each address, as Go's `WithNetwork` does.
//!
//! # Wire
//!
//! JSON text frames, the same as Go's links without streams: an optional
//! auth frame `{"auth":"<token>", "caps":...}` answered by an ack, then
//! event frames in the negotiated format: kit frames `{topic, source,
//! timestamp, payload, origin, workspace_id?, id?}` or, wire v2,
//! CloudEvents 1.0 structured-mode documents (see
//! [`NetworkOptions::frames`]). Inbound frames are read in either
//! format. The dialer's auth frame carries the caps of this adapter
//! (both formats decoded, no stream links); an acceptor answers a dialer
//! that sent caps with an extended ack naming its own, and a dialer that
//! sent none with the plain `{"type":"auth_ok"}`. A format is used for a
//! peer only when its caps list it, so Go and Rust peers mix in either
//! role. Pinned by `contracts/bus-v1/streams/wire/plain_ack.jsonl` and
//! `contracts/bus-v1/cloudevents`.
//!
//! # Streams
//!
//! An adapter whose bus can report accepted events in order
//! ([`Adapter::observe_published`](crate::bus::Adapter::observe_published);
//! every bus this crate builds) logs each event it forwards in a ring
//! ([`NetworkOptions::stream_log`]) and speaks stream links as a dialer,
//! with an authenticator, to an acceptor that does:
//!
//! - **resume**: the dialer keeps its position per address
//!   ([`NetworkAdapter::position`]) and asks the acceptor to replay from
//!   it after a reconnect, so a dropped link loses nothing and repeats
//!   nothing. When that is impossible (the log evicted the events, the
//!   acceptor restarted, the position is ahead) the acceptor resets, and
//!   the adapter publishes `kit.runtime.stream.invalidated` with the
//!   reason: mark every view fed by that peer stale and refetch.
//!   [`NetworkOptions::resume_from`] seeds a persisted position;
//!   handlers read an event's position with
//!   [`StreamPosition::from_context`](crate::bus::stream::StreamPosition::from_context).
//! - **remote subscribe**: [`NetworkAdapter::subscribe`],
//!   [`unsubscribe`](NetworkAdapter::unsubscribe) and
//!   [`set_scope`](NetworkAdapter::set_scope) change what the acceptor
//!   sends on a live link; the set survives reconnects.
//!   [`NetworkOptions::subscribe`] and [`scope`](NetworkOptions::scope)
//!   set it for the handshake.
//! - **outbox**: [`NetworkOptions::outbox`] keeps events published while
//!   an address is down and sends them, in order, when it is back; the log
//!   size bounds it and the oldest are dropped first and counted
//!   ([`NetworkAdapter::outbox_dropped`]).
//! - **liveness**: a stream link that hears nothing for three heartbeat
//!   intervals is closed (`kit.runtime.link.disconnected`, `code`
//!   `timeout`) and redialed.
//!
//! The rules are the I/O-free core in [`crate::bus::stream`]; this module
//! moves the bytes, so a browser transport can reuse the core. A bus
//! without the publish hook gets no streams: its caps say so and it
//! forwards through an async subscriber, unordered, as Go does.
//!
//! This adapter's own acceptor serves links without streams (it answers
//! a stream-capable dialer's caps with an ack that names no stream, and
//! the dialer reads the link as a legacy one); it has no per-link log,
//! subscriptions or resume. Go's `WithLog`, `WithHeartbeat`,
//! `WithSubscribeAuthorizer`, `WithLinkFilter` and acknowledged
//! publishes are acceptor-side or ack features and are not ported.
//!
//! # Behaviour, as in Go
//!
//! - Connect checks the context's [`NetPolicy`](crate::netpolicy::NetPolicy)
//!   before dialing; an offline policy is remembered for reconnects.
//! - Auth: the token goes out first and `auth_ok` must come back within
//!   10 s; refusals close with 1008, internal failures with 1011.
//! - Writes time out after 5 s; three failures in a row evict the link,
//!   and an outbound one reconnects.
//! - A dropped outbound link reconnects with jittered backoff (100 ms to
//!   30 s), each attempt bounded by 10 s, one loop per address, until it
//!   connects, the address is disconnected, or the adapter closes. The
//!   redial waits the backoff first, and links that drop within the
//!   stability window (the maximum backoff) keep growing it, so a peer
//!   that closes every link at once is not hammered.
//! - Close sends 1001 to every peer and waits for the readers.
//! - The adapter publishes its own events on the local bus, never
//!   forwarded: `kit.runtime.link.connected` (`peer`, `stream` empty,
//!   `resume` `unsupported`, `format` the negotiated one) when an outbound link comes
//!   up, `kit.runtime.link.disconnected` (`peer`, `final`, `code` when
//!   known: `auth`, `timeout`, `protocol`, or the acceptor's session
//!   error code) when one goes down or a handshake is refused (once per
//!   change of code), and `kit.runtime.stream.invalidated` when events
//!   may have gone by while the link was down (`reason` `unsupported`
//!   on a link without positions; on a stream link the reason the
//!   acceptor gave).
//! - Errors no caller can receive (a reconnect's refused handshake) go to
//!   [`NetworkOptions::error_func`].
//! - Relay never sends an event back on the link it arrived on; a frame
//!   without an origin takes the link's, else this adapter's; a second
//!   inbound link under a linked address is refused (1000 `duplicate`).
//! - The acceptor applies coder/websocket's default checks, the Origin
//!   check included ([`check_upgrade`]).
//!
//! # Differences from Go
//!
//! - The I/O runs on a dedicated runtime thread (see [`TokioSpawn`] for
//!   the executor seam); blocking methods have `_async` twins.
//! - Accepting is [`NetworkAdapter::listen`], [`NetworkAdapter::accept_upgraded`]
//!   after [`check_upgrade`], or the axum handler (`bus-network-axum`),
//!   in place of an `http.Handler`.
//! - `wss://` trusts the platform's roots by default (Go: the default
//!   transport); [`NetworkOptions::tls_config`] takes a rustls config,
//!   which Android needs. Feature `bus-network-webpki-roots` adds
//!   Mozilla's roots to the defaults.
//! - Not yet ported: binary CloudEvents data inbound, a stream
//!   acceptor and acknowledged publishes (see Streams), the browser
//!   transport.
//!   Inbound frames on the adapter's own topics are dropped, as Go does.

mod accept;
mod adapter;
mod auth;
#[cfg(feature = "bus-network-axum")]
mod axum;
mod conn;
mod ctx;
mod error;
mod filter;
mod options;
mod outbox;
mod reconnect;
mod relay;
mod resume;
mod runtime;
mod session;
mod subscribe;
mod sync;
mod upgrade;
mod wire;

#[cfg(test)]
mod tests;

pub use adapter::{NetworkAdapter, NetworkOptions};
#[cfg(not(all(target_arch = "wasm32", target_os = "unknown")))]
pub use auth::auth_from_env;
pub use auth::{Authenticator, OpenAuth, StaticTokenAuth};
pub use error::{AuthError, NetworkError};
pub use filter::TopicFilter;
pub use runtime::TokioSpawn;
pub use upgrade::{check_upgrade, Rejection, Upgrade};
