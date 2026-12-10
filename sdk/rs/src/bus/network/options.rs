//! [`NetworkOptions`]: Go's `NetworkOption`s.

use std::fmt;
use std::sync::Arc;
use std::time::Duration;

use std::collections::HashMap;

use super::auth::Authenticator;
use super::error::NetworkError;
use super::filter::TopicFilter;
use super::outbox::CountFunc;
#[cfg(doc)]
use super::NetworkAdapter;
use crate::bus::cloudevents::FrameFormat;
use crate::bus::stream::{Scope, StreamPosition, DEFAULT_MAX_SUBSCRIPTIONS};

/// Options for a [`NetworkAdapter`]: Go's `NetworkOption`s. Later calls
/// win.
#[derive(Clone)]
pub struct NetworkOptions {
    pub(crate) filter: TopicFilter,
    pub(crate) backoff: Option<(Duration, Duration)>,
    pub(crate) origin_id: Option<String>,
    pub(crate) auth: Option<Arc<dyn Authenticator>>,
    pub(crate) relay: bool,
    pub(crate) on_error: Option<ErrorFunc>,
    pub(crate) tls: Option<Arc<rustls::ClientConfig>>,
    pub(crate) frames: FrameFormat,
    pub(crate) log_size: usize,
    pub(crate) outbox: bool,
    pub(crate) max_subscriptions: usize,
    pub(crate) subscribe: Option<Vec<String>>,
    pub(crate) scope: Option<Scope>,
    pub(crate) seeds: HashMap<String, StreamPosition>,
    pub(crate) on_outbox_drop: Option<CountFunc>,
    pub(crate) on_skip: Option<CountFunc>,
}

/// Receives errors the adapter cannot return to a caller.
pub(crate) type ErrorFunc = Arc<dyn Fn(&NetworkError) + Send + Sync>;

impl Default for NetworkOptions {
    fn default() -> Self {
        NetworkOptions {
            filter: TopicFilter::default(),
            backoff: None,
            origin_id: None,
            auth: None,
            relay: false,
            on_error: None,
            tls: None,
            frames: FrameFormat::Kit,
            log_size: 0,
            outbox: false,
            max_subscriptions: DEFAULT_MAX_SUBSCRIPTIONS,
            subscribe: None,
            scope: None,
            seeds: HashMap::new(),
            on_outbox_drop: None,
            on_skip: None,
        }
    }
}

impl NetworkOptions {
    /// The defaults: forward everything, 100 ms to 30 s jittered
    /// reconnect backoff, a random origin id, no auth, no relay.
    pub fn new() -> Self {
        Self::default()
    }

    /// Which topics are forwarded to peers: Go's `WithFilter`.
    pub fn filter(mut self, f: TopicFilter) -> Self {
        self.filter = f;
        self
    }

    /// The reconnect backoff's base delay and cap: Go's `WithBackoff`.
    pub fn backoff(mut self, base: Duration, cap: Duration) -> Self {
        self.backoff = Some((base, cap));
        self
    }

    /// The origin id stamped on forwarded events for loop prevention:
    /// Go's `WithOriginID`. Defaults to 8 random bytes in hex.
    pub fn origin_id(mut self, id: impl Into<String>) -> Self {
        self.origin_id = Some(id.into());
        self
    }

    /// The handshake credentials for both directions: Go's `WithAuth`.
    pub fn auth(mut self, a: impl Authenticator + 'static) -> Self {
        self.auth = Some(Arc::new(a));
        self
    }

    /// The outbound frame format: Go's `WithFrameFormat`. The default is
    /// [`FrameFormat::Kit`], the only format every peer reads.
    /// [`FrameFormat::CloudEvents`] (CloudEvents 1.0 structured mode, wire
    /// v2) is sent to a peer only once its handshake advertises that it
    /// decodes it; a peer that did not advertise it, or that sent no
    /// handshake at all behind an authenticator, gets kit frames. Without
    /// an authenticator there is no handshake and the configured format
    /// goes out as it is, so use it only once every peer decodes it.
    /// Inbound frames are read in either format whatever this says.
    pub fn frames(mut self, f: FrameFormat) -> Self {
        self.frames = f;
        self
    }

    /// The size of the send log, in entries: Go's `WithStreamLog`. It
    /// bounds the outbox and what an address can fall behind by; size it
    /// for the reconnect window. Below 1 means 1024.
    pub fn stream_log(mut self, size: usize) -> Self {
        self.log_size = size;
        self
    }

    /// Keeps events published while an outbound address is down and
    /// sends them, in order, when it reconnects: Go's `WithOutbox`. The
    /// log size bounds it; the oldest events are dropped first and
    /// counted ([`NetworkAdapter::outbox_dropped`]). Events published
    /// from a registered address's registration on are kept, even before
    /// its first connect.
    pub fn outbox(mut self) -> Self {
        self.outbox = true;
        self
    }

    /// Called with each batch of events the outbox dropped for an
    /// address, when the flush finds them: Go's `WithOutboxDropFunc`.
    /// Runs on the blocking pool.
    pub fn outbox_drop_func(mut self, f: impl Fn(&str, u64) + Send + Sync + 'static) -> Self {
        self.on_outbox_drop = Some(Arc::new(f));
        self
    }

    /// Called with each batch of entries a slow link skipped because the
    /// log evicted them first: Go's `WithSkipFunc`. Runs on the blocking
    /// pool.
    pub fn skip_func(mut self, f: impl Fn(&str, u64) + Send + Sync + 'static) -> Self {
        self.on_skip = Some(Arc::new(f));
        self
    }

    /// The patterns this dialer asks every acceptor for, in the
    /// handshake: Go's `WithSubscribe`. Without it a link receives every
    /// topic. Narrow or widen it on a live link with
    /// [`NetworkAdapter::subscribe`].
    pub fn subscribe<I, S>(mut self, patterns: I) -> Self
    where
        I: IntoIterator<Item = S>,
        S: Into<String>,
    {
        self.subscribe = Some(patterns.into_iter().map(Into::into).collect());
        self
    }

    /// Limits what this dialer asks every acceptor for to some
    /// workspaces (global events always pass): Go's `WithScope`.
    pub fn scope(mut self, scope: Scope) -> Self {
        self.scope = Some(scope);
        self
    }

    /// Seeds the position for `addr`, for a process that persisted it:
    /// Go's `WithResumeFrom`. The first connect then asks to resume after
    /// it.
    pub fn resume_from(mut self, addr: impl Into<String>, position: StreamPosition) -> Self {
        self.seeds.insert(addr.into(), position);
        self
    }

    /// Caps the patterns one link may subscribe: Go's
    /// `WithMaxSubscriptions`. Non-positive keeps the default (1000).
    pub fn max_subscriptions(mut self, max: usize) -> Self {
        if max > 0 {
            self.max_subscriptions = max;
        }
        self
    }

    /// Star-topology relay: Go's `WithRelay`. Inbound network events are
    /// forwarded again to every peer except the one they came from. Off
    /// by default; turn it on for a hub bridging several peers.
    pub fn relay(mut self, enabled: bool) -> Self {
        self.relay = enabled;
        self
    }

    /// Receives errors the adapter cannot return to a caller: Go's
    /// `WithNetworkErrorFunc`. On these links that is every failed
    /// handshake, including those of reconnect attempts, as
    /// [`NetworkError::Handshake`]. Runs on the blocking pool.
    pub fn error_func(mut self, f: impl Fn(&NetworkError) + Send + Sync + 'static) -> Self {
        self.on_error = Some(Arc::new(f));
        self
    }

    /// The TLS client config for `wss://` peers. Go has no such option:
    /// its dialer uses the platform's roots. By default this adapter does
    /// the same, through rustls on the ring provider with the platform's
    /// roots (plus the bundled Mozilla roots with feature
    /// `bus-network-webpki-roots`). Android has no platform store rustls
    /// can read: pass a config there, for example one built from
    /// `rustls-platform-verifier` or your own CA. The config's own crypto
    /// provider is used.
    pub fn tls_config(mut self, config: Arc<rustls::ClientConfig>) -> Self {
        self.tls = Some(config);
        self
    }
}

impl fmt::Debug for NetworkOptions {
    fn fmt(&self, f: &mut fmt::Formatter<'_>) -> fmt::Result {
        f.debug_struct("NetworkOptions")
            .field("filter", &self.filter)
            .field("backoff", &self.backoff)
            .field("origin_id", &self.origin_id)
            .field("auth", &self.auth.is_some())
            .field("frames", &self.frames)
            .field("outbox", &self.outbox)
            .field("subscribe", &self.subscribe)
            .field("scope", &self.scope)
            .field("relay", &self.relay)
            .field("error_func", &self.on_error.is_some())
            .field("tls_config", &self.tls.is_some())
            .finish()
    }
}
