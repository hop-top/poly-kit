//! The dialer: Go's `connect` and `dialHandshake`, driving the stream
//! core's `StreamClient` for the address.

use std::sync::{Arc, OnceLock};
use std::time::Duration;

use futures_util::SinkExt;
use tokio::net::TcpStream;
use tokio_tungstenite::tungstenite::client::IntoClientRequest;
use tokio_tungstenite::tungstenite::Message;
use tokio_tungstenite::{client_async_tls_with_config, Connector};

use super::adapter::{policy, Inner};
use super::conn::{
    close_raw, read_next, split, ws_config, Link, Read, WsSink, WsSource, STATUS_GOING_AWAY,
    STATUS_INTERNAL, STATUS_NORMAL, STATUS_POLICY,
};
use super::ctx::done;
use super::error::NetworkError;
use super::runtime;
use crate::bus::context::Context;
use crate::bus::stream::{
    CloseFrame, HandshakeError, HandshakeFailure, HandshakeId, LinkUp, StreamClient, StreamLog,
    CLOSE_NORMAL, TOPIC_LINK_CONNECTED,
};
use crate::netpolicy::PolicyError;

/// How long the handshake waits for the peer's first frame: Go's
/// `handshakeTimeout`, on both sides.
pub(crate) const HANDSHAKE_TIMEOUT: Duration = Duration::from_secs(10);

/// How a dial ended before it became a link.
enum Shake {
    /// The handshake succeeded; the sockets and what the core decided.
    Up(WsSink, WsSource, Box<LinkUp>),
    /// No link: the dial's result, the sockets already closed.
    Over(Result<(), NetworkError>),
}

impl Inner {
    /// Dials `addr`. `from_loop` marks a reconnect, which never
    /// re-registers an address a disconnect forgot.
    pub(crate) async fn connect(
        self: &Arc<Self>,
        ctx: Context,
        addr: String,
        from_loop: bool,
    ) -> Result<(), NetworkError> {
        if self.closed.load(std::sync::atomic::Ordering::SeqCst) {
            return Err(NetworkError::Closed);
        }
        self.learn_policy(&ctx);
        {
            let st = self.state();
            if from_loop && !st.peers.contains_key(&addr) {
                return Ok(());
            }
            if st.conns.contains_key(&addr) {
                return Ok(());
            }
        }

        let (sink, source) = dial(&ctx, &addr, self.tls.clone()).await?;
        if !from_loop {
            self.register(&addr);
        }
        let (sink, source, up) = match self.handshake(&ctx, &addr, from_loop, sink, source).await {
            Shake::Up(sink, source, up) => (sink, source, up),
            Shake::Over(result) => return result,
        };

        // Register in one critical section with the checks that decide
        // whether the link may exist at all.
        let mut sink = Some(sink);
        let registered = {
            let mut st = self.state();
            if self.closed.load(std::sync::atomic::Ordering::SeqCst) {
                if let Some(p) = st.peers.get_mut(&addr) {
                    let _ = p.client.link_down();
                }
                Err((STATUS_GOING_AWAY, "closing", Err(NetworkError::Closed)))
            } else if !st.peers.contains_key(&addr) {
                // Disconnect forgot the address while we dialed.
                let r = if from_loop {
                    Ok(())
                } else {
                    Err(NetworkError::Disconnected)
                };
                Err((STATUS_NORMAL, "disconnect", r))
            } else if st.conns.contains_key(&addr) {
                // Lost a race with a reconnect.
                if let Some(p) = st.peers.get_mut(&addr) {
                    let _ = p.client.link_down();
                }
                Err((STATUS_NORMAL, "duplicate", Ok(())))
            } else {
                let sink = sink.take().expect("sink is taken once");
                let link = Link::new(addr.clone(), true, sink, String::new(), up.state.format);
                st.conns.insert(addr.clone(), Arc::clone(&link));
                if let Some(peer) = st.peers.get_mut(&addr) {
                    peer.up_at = Some(std::time::Instant::now());
                }
                self.tasks.add();
                Ok(link)
            }
        };
        let link = match registered {
            Ok(link) => link,
            Err((code, reason, result)) => {
                if let Some(sink) = sink {
                    close_raw(sink, source, code, reason).await;
                }
                return result;
            }
        };
        // Go's publishConnected, then the gap the core reports (a link
        // without positions always leaves one on a reconnect), then the
        // writer, the watchdog and the reader. A task of its own: the
        // link is registered and counted, so this must run to the end even
        // if the caller's future is dropped (a reconnect interrupted by
        // close). Connect returns once the events are out.
        let inner = Arc::clone(self);
        let (published_tx, published) = tokio::sync::oneshot::channel();
        runtime::handle().spawn(async move {
            let addr = link.addr.clone();
            inner
                .publish_from(&addr, TOPIC_LINK_CONNECTED, up.connected_payload(&addr))
                .await;
            if let Some(gap) = &up.invalidated {
                inner.invalidate(&addr, gap).await;
            }
            let _ = published_tx.send(());
            runtime::handle().spawn(Arc::clone(&inner).write_loop(Arc::clone(&link)));
            if let Some(ms) = up.heartbeat_ms {
                let every = std::time::Duration::from_millis(ms);
                runtime::handle().spawn(Arc::clone(&inner).watchdog(Arc::clone(&link), every));
            }
            inner.read_loop(link, source).await;
        });
        let _ = published.await;
        Ok(())
    }

    /// Sends the auth frame (this adapter's caps, origin and session) and
    /// waits for the ack, when an authenticator is set; the core decides
    /// what the reply means. Without one the link is legacy.
    async fn handshake(
        &self,
        ctx: &Context,
        addr: &str,
        from_loop: bool,
        mut sink: WsSink,
        mut source: WsSource,
    ) -> Shake {
        let token = match &self.auth {
            None => None,
            Some(auth) => {
                // The authenticator is caller code and may block: keep it
                // off the network thread.
                let a = Arc::clone(auth);
                let token = tokio::task::spawn_blocking(move || a.token())
                    .await
                    .unwrap_or_else(|_| Err("bus: network: authenticator panicked".into()));
                match token {
                    Ok(t) => Some(t),
                    Err(e) => {
                        close_raw(sink, source, STATUS_INTERNAL, "auth failed").await;
                        return Shake::Over(Err(self
                            .handshake_failed(addr, NetworkError::Token(Arc::from(e)))
                            .await));
                    }
                }
            }
        };
        let begun = {
            let mut st = self.state();
            match st.peers.get_mut(addr) {
                None => Err(HandshakeError::Disconnected(addr.to_string())),
                Some(p) => match &token {
                    Some(t) => p.client.begin_handshake(t).map(|(id, f)| (id, Some(f))),
                    None => p.client.begin_legacy().map(|id| (id, None)),
                },
            }
        };
        let (id, frame) = match begun {
            Ok(x) => x,
            Err(HandshakeError::Disconnected(_)) => {
                // Disconnect forgot the address while we dialed.
                close_raw(sink, source, STATUS_NORMAL, "disconnect").await;
                return Shake::Over(if from_loop {
                    Ok(())
                } else {
                    Err(NetworkError::Disconnected)
                });
            }
            // Another dial of this address is in progress: it wins.
            Err(_) => {
                close_raw(sink, source, STATUS_NORMAL, "duplicate").await;
                return Shake::Over(Ok(()));
            }
        };
        let Some(frame) = frame else {
            // No handshake: the link is legacy.
            let up = self.finish(addr, |c, log| c.link_up_legacy(id, log));
            return self.settle(addr, from_loop, up, sink, source).await;
        };
        let sent = tokio::select! {
            r = sink.send(Message::text(String::from_utf8_lossy(&frame).into_owned())) => {
                r.map_err(|e| e.to_string())
            }
            e = done(ctx) => Err(e.to_string()),
        };
        if let Err(e) = sent {
            self.abandon(addr, id);
            close_raw(sink, source, STATUS_INTERNAL, "auth write failed").await;
            return Shake::Over(Err(self
                .handshake_failed(addr, NetworkError::Write(e))
                .await));
        }
        let timeout = self.handshake_timeout();
        let ack = tokio::select! {
            r = read_next(&mut source) => Some(r),
            () = tokio::time::sleep(timeout) => None,
            _ = done(ctx) => None,
        };
        let up = match ack {
            Some(Read::Data(d)) => self.finish(addr, |c, log| c.on_ack(id, &d, log)),
            // The acceptor refused us.
            Some(Read::Closed(Some(STATUS_POLICY))) => {
                self.failed(addr, id, HandshakeError::AuthRejected)
            }
            _ => {
                let up = self.failed(addr, id, HandshakeError::AckTimeout);
                close_raw(sink, source, STATUS_POLICY, "auth ack timeout").await;
                return self.over(addr, from_loop, up).await;
            }
        };
        self.settle(addr, from_loop, up, sink, source).await
    }

    /// Runs `f` on the address's client under the state lock, with the
    /// log; a forgotten address is stale.
    fn finish(
        &self,
        addr: &str,
        f: impl FnOnce(&mut StreamClient, &dyn StreamLog) -> Result<LinkUp, HandshakeFailure>,
    ) -> Result<LinkUp, HandshakeFailure> {
        let mut st = self.state();
        let log = self.log();
        match st.peers.get_mut(addr) {
            Some(p) => f(&mut p.client, &*log),
            None => Err(HandshakeFailure {
                error: HandshakeError::Disconnected(addr.to_string()),
                close: Some(CloseFrame {
                    status: CLOSE_NORMAL,
                    reason: "disconnect",
                }),
                publish: false,
            }),
        }
    }

    fn failed(
        &self,
        addr: &str,
        id: HandshakeId,
        error: HandshakeError,
    ) -> Result<LinkUp, HandshakeFailure> {
        let mut st = self.state();
        match st.peers.get_mut(addr) {
            Some(p) => Err(p.client.handshake_failed(id, error)),
            None => Err(HandshakeFailure {
                error: HandshakeError::Disconnected(addr.to_string()),
                close: Some(CloseFrame {
                    status: CLOSE_NORMAL,
                    reason: "disconnect",
                }),
                publish: false,
            }),
        }
    }

    /// Gives the dial up without recording a failure.
    fn abandon(&self, addr: &str, id: HandshakeId) {
        if let Some(p) = self.state().peers.get_mut(addr) {
            p.client.abandon_dial(id);
        }
    }

    /// What the core decided about a reply: a link, or a failure to
    /// record and report.
    async fn settle(
        &self,
        addr: &str,
        from_loop: bool,
        up: Result<LinkUp, HandshakeFailure>,
        sink: WsSink,
        source: WsSource,
    ) -> Shake {
        match up {
            Ok(up) => Shake::Up(sink, source, Box::new(up)),
            Err(f) => {
                if let Some(c) = f.close {
                    close_raw(sink, source, c.status, c.reason).await;
                }
                Shake::Over(self.fail(addr, from_loop, f).await)
            }
        }
    }

    async fn over(
        &self,
        addr: &str,
        from_loop: bool,
        up: Result<LinkUp, HandshakeFailure>,
    ) -> Shake {
        match up {
            Ok(_) => Shake::Over(Ok(())),
            Err(f) => Shake::Over(self.fail(addr, from_loop, f).await),
        }
    }

    /// Reports a failed handshake and publishes its `link.disconnected`
    /// (once per change of code, so a retrying address does not flood
    /// the bus): Go's `handshakeFailed`. Session errors and protocol
    /// errors are final; a refused token or a missing ack is not. A stale
    /// reply or a lost race changes nothing and is no error.
    async fn fail(
        &self,
        addr: &str,
        from_loop: bool,
        f: HandshakeFailure,
    ) -> Result<(), NetworkError> {
        let err = match &f.error {
            HandshakeError::Stale | HandshakeError::Busy => return Ok(()),
            HandshakeError::Disconnected(_) => {
                return if from_loop {
                    Ok(())
                } else {
                    Err(NetworkError::Disconnected)
                };
            }
            HandshakeError::Session(e) => NetworkError::Session(e.clone()),
            HandshakeError::Protocol(p) => NetworkError::Protocol(p.clone()),
            HandshakeError::AuthRejected => NetworkError::AuthFailed,
            HandshakeError::AckTimeout => NetworkError::AckTimeout,
        };
        self.report_err(NetworkError::Handshake {
            addr: redact_addr(addr),
            source: Box::new(err.clone()),
        })
        .await;
        if let Some(d) = f.disconnected(addr) {
            self.publish_disconnected(addr, d.is_final, &d.code).await;
        }
        Err(err)
    }

    /// Reports a handshake that failed before the peer answered (the
    /// authenticator, the write); nothing is recorded on the address.
    async fn handshake_failed(&self, addr: &str, err: NetworkError) -> NetworkError {
        self.report_err(NetworkError::Handshake {
            addr: redact_addr(addr),
            source: Box::new(err.clone()),
        })
        .await;
        err
    }
}

/// Dials `addr` and completes the WebSocket upgrade, bounded by `ctx`.
/// The policy check runs first, on the address alone.
async fn dial(
    ctx: &Context,
    addr: &str,
    tls: Option<Arc<rustls::ClientConfig>>,
) -> Result<(WsSink, WsSource), NetworkError> {
    let url = ws_url(addr);
    let req = url
        .as_str()
        .into_client_request()
        .map_err(|e| NetworkError::Dial(e.to_string()))?;
    let uri = req.uri().clone();
    let secure = match uri.scheme_str() {
        Some("ws") => false,
        Some("wss") => true,
        _ => {
            return Err(NetworkError::Dial(format!(
                "unsupported URL scheme in {addr:?}"
            )))
        }
    };
    let host = uri.host().unwrap_or_default().to_string();
    let port = uri.port_u16().unwrap_or(if secure { 443 } else { 80 });
    let host_port = format!("{host}:{port}");
    let policy = policy(ctx);
    if let Some(reason) = policy.denial(&host_port) {
        // Go refuses through its guarded HTTP transport, so the refusal
        // names the upgrade request.
        let scheme = if secure { "https" } else { "http" };
        let refused = policy.refuse(
            reason,
            "GET".to_string(),
            format!("{scheme}://{host_port}{}", uri.path()),
        );
        return Err(match refused {
            PolicyError::Offline(e) => NetworkError::Offline(e),
            PolicyError::HostNotAllowed(e) => NetworkError::HostNotAllowed(e),
        });
    }
    let connect = async {
        let bare = host.trim_start_matches('[').trim_end_matches(']');
        let tcp = TcpStream::connect((bare, port))
            .await
            .map_err(|e| NetworkError::Dial(e.to_string()))?;
        let connector = if secure {
            Connector::Rustls(match tls {
                Some(c) => c,
                None => tls_config()?,
            })
        } else {
            Connector::Plain
        };
        let (ws, _) = client_async_tls_with_config(req, tcp, Some(ws_config()), Some(connector))
            .await
            .map_err(|e| NetworkError::Dial(e.to_string()))?;
        Ok(split(ws))
    };
    tokio::select! {
        r = connect => r,
        e = done(ctx) => Err(NetworkError::Dial(e.to_string())),
    }
}

/// Maps `http`/`https` to `ws`/`wss`, as coder/websocket's dial does.
fn ws_url(addr: &str) -> String {
    if let Some(rest) = addr.strip_prefix("http://") {
        format!("ws://{rest}")
    } else if let Some(rest) = addr.strip_prefix("https://") {
        format!("wss://{rest}")
    } else {
        addr.to_string()
    }
}

/// The TLS client config: rustls on the ring provider, trusting the
/// platform's roots (Go's default transport does the same), plus
/// Mozilla's with feature `bus-network-webpki-roots`.
fn tls_config() -> Result<Arc<rustls::ClientConfig>, NetworkError> {
    static CONFIG: OnceLock<Result<Arc<rustls::ClientConfig>, String>> = OnceLock::new();
    CONFIG
        .get_or_init(|| {
            let provider = Arc::new(rustls::crypto::ring::default_provider());
            rustls::ClientConfig::builder_with_provider(provider)
                .with_safe_default_protocol_versions()
                .map(|b| {
                    Arc::new(
                        b.with_root_certificates(default_roots())
                            .with_no_client_auth(),
                    )
                })
                .map_err(|e| e.to_string())
        })
        .clone()
        .map_err(NetworkError::Dial)
}

/// The default root store.
pub(crate) fn default_roots() -> rustls::RootCertStore {
    let mut roots = rustls::RootCertStore::empty();
    for cert in rustls_native_certs::load_native_certs().certs {
        let _ = roots.add(cert);
    }
    #[cfg(feature = "bus-network-webpki-roots")]
    roots.extend(webpki_roots::TLS_SERVER_ROOTS.iter().cloned());
    roots
}

/// Drops the userinfo, query and fragment of a dial address, so
/// credentials in a URL never reach the error callback or a log: Go's
/// `redactAddr`.
pub(crate) fn redact_addr(addr: &str) -> String {
    let s = &addr[..addr.find(['?', '#']).unwrap_or(addr.len())];
    let Some(i) = s.find("://") else {
        return s.to_string();
    };
    let rest = &s[i + 3..];
    let end = rest.find('/').unwrap_or(rest.len());
    let host = rest[..end]
        .rsplit_once('@')
        .map_or(&rest[..end], |(_, h)| h);
    format!("{}://{host}{}", &s[..i], &rest[end..])
}

#[cfg(test)]
mod redact_tests {
    use super::redact_addr;

    #[test]
    fn redact_addr_follows_go() {
        for (addr, want) in [
            ("ws://user:pw@host:1/bus?token=a#f", "ws://host:1/bus"),
            ("wss://host/x", "wss://host/x"),
            ("ws://host:9?x", "ws://host:9"),
            ("ws://u@[::1]:9/p", "ws://[::1]:9/p"),
        ] {
            assert_eq!(redact_addr(addr), want, "{addr}");
        }
    }
}
