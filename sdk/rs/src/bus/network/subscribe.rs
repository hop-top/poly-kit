//! Remote subscribe: Go's `network_subscribe.go`.
//!
//! A dialer narrows what an acceptor sends it with subscribe requests on
//! the live link; the acceptor acks each with its cursor offset, so every
//! event after that offset passes the new set. The set survives
//! reconnects and is sent again in each handshake. The frames and the
//! subscription state are the stream core's.

use std::sync::Arc;

use super::adapter::{Inner, NetworkAdapter};
use super::ctx::done;
use super::runtime;
use crate::bus::context::Context;
use crate::bus::stream::{Request, RequestError, RequestType, Scope};

impl NetworkAdapter {
    /// Adds `patterns` to what the acceptor at `addr` sends this dialer.
    /// The first explicit subscription replaces the implicit `#`. Returns
    /// the ack's offset: every event after it is filtered by the new set.
    /// On a registered address that is down it only updates the set sent
    /// in the next handshake and returns 0. `addr` must be registered
    /// ([`connect`](Self::connect), [`dial`](Self::dial) or
    /// `with_network`; use [`NetworkOptions::subscribe`] for the set
    /// before the first connect): an unknown or disconnected address is
    /// [`RequestError::Disconnected`]. A link that did not negotiate
    /// streams is [`RequestError::StreamsUnsupported`].
    ///
    /// From a sync bus handler fed by the link to `addr`, pass the
    /// handler's context: the call returns [`RequestError::Reentrant`]
    /// instead of waiting for a reply only the link's reader could read.
    /// Async handlers get a context without the marker and may call it.
    ///
    /// # Panics
    ///
    /// When called on the network runtime; use
    /// [`subscribe_async`](Self::subscribe_async) there.
    ///
    /// [`NetworkOptions::subscribe`]: super::NetworkOptions::subscribe
    pub fn subscribe<I, S>(
        &self,
        ctx: &Context,
        addr: &str,
        patterns: I,
    ) -> Result<u64, RequestError>
    where
        I: IntoIterator<Item = S>,
        S: Into<String>,
    {
        let patterns: Vec<String> = patterns.into_iter().map(Into::into).collect();
        self.blocking(
            "subscribe",
            ctx,
            addr,
            RequestType::Subscribe,
            Some(patterns),
            None,
        )
    }

    /// [`subscribe`](Self::subscribe) from async code, on any executor.
    pub async fn subscribe_async<I, S>(
        &self,
        ctx: &Context,
        addr: &str,
        patterns: I,
    ) -> Result<u64, RequestError>
    where
        I: IntoIterator<Item = S>,
        S: Into<String>,
    {
        let patterns: Vec<String> = patterns.into_iter().map(Into::into).collect();
        self.run(ctx, addr, RequestType::Subscribe, Some(patterns), None)
            .await
    }

    /// Removes `patterns`; see [`subscribe`](Self::subscribe).
    pub fn unsubscribe<I, S>(
        &self,
        ctx: &Context,
        addr: &str,
        patterns: I,
    ) -> Result<u64, RequestError>
    where
        I: IntoIterator<Item = S>,
        S: Into<String>,
    {
        let patterns: Vec<String> = patterns.into_iter().map(Into::into).collect();
        self.blocking(
            "unsubscribe",
            ctx,
            addr,
            RequestType::Unsubscribe,
            Some(patterns),
            None,
        )
    }

    /// [`unsubscribe`](Self::unsubscribe) from async code.
    pub async fn unsubscribe_async<I, S>(
        &self,
        ctx: &Context,
        addr: &str,
        patterns: I,
    ) -> Result<u64, RequestError>
    where
        I: IntoIterator<Item = S>,
        S: Into<String>,
    {
        let patterns: Vec<String> = patterns.into_iter().map(Into::into).collect();
        self.run(ctx, addr, RequestType::Unsubscribe, Some(patterns), None)
            .await
    }

    /// Replaces the workspace scope the acceptor at `addr` applies; see
    /// [`subscribe`](Self::subscribe). An empty scope passes global
    /// events only.
    pub fn set_scope(&self, ctx: &Context, addr: &str, scope: Scope) -> Result<u64, RequestError> {
        self.blocking(
            "set_scope",
            ctx,
            addr,
            RequestType::Subscribe,
            None,
            Some(scope),
        )
    }

    /// [`set_scope`](Self::set_scope) from async code.
    pub async fn set_scope_async(
        &self,
        ctx: &Context,
        addr: &str,
        scope: Scope,
    ) -> Result<u64, RequestError> {
        self.run(ctx, addr, RequestType::Subscribe, None, Some(scope))
            .await
    }

    fn blocking(
        &self,
        what: &str,
        ctx: &Context,
        addr: &str,
        typ: RequestType,
        patterns: Option<Vec<String>>,
        scope: Option<Scope>,
    ) -> Result<u64, RequestError> {
        let inner = Arc::clone(&self.0);
        let (ctx, addr) = (ctx.clone(), addr.to_string());
        runtime::block_on(what, async move {
            inner.request(&ctx, &addr, typ, patterns, scope).await
        })
    }

    async fn run(
        &self,
        ctx: &Context,
        addr: &str,
        typ: RequestType,
        patterns: Option<Vec<String>>,
        scope: Option<Scope>,
    ) -> Result<u64, RequestError> {
        let inner = Arc::clone(&self.0);
        let (ctx, addr) = (ctx.clone(), addr.to_string());
        runtime::run(async move { inner.request(&ctx, &addr, typ, patterns, scope).await }).await
    }
}

impl Inner {
    /// One request to `addr`: Go's `request`. The core decides (refusals,
    /// the down-link update, the frame); this sends it and waits for the
    /// reader to hand back the reply.
    async fn request(
        &self,
        ctx: &Context,
        addr: &str,
        typ: RequestType,
        patterns: Option<Vec<String>>,
        scope: Option<Scope>,
    ) -> Result<u64, RequestError> {
        let step = {
            let mut st = self.state();
            let Some(peer) = st.peers.get_mut(addr) else {
                // Never registered, or forgotten by disconnect: not
                // brought back (a reconnect still backing off would
                // redial it).
                return Err(RequestError::Disconnected(addr.to_string()));
            };
            peer.client.request(ctx, typ, patterns, scope)?
        };
        let (id, frame) = match step {
            Request::Applied => return Ok(0),
            Request::Send { id, frame } => (id, frame),
        };
        let link = self.state().conns.get(addr).cloned();
        let Some(link) = link else {
            self.cancel_request(addr, &id);
            return Err(RequestError::LinkClosed);
        };
        // Registered before the write: the reply may beat the return.
        let reply = link.expect_reply(&id);
        let frame = String::from_utf8_lossy(&frame).into_owned();
        let wrote = tokio::select! {
            r = link.write(frame) => r.is_ok(),
            e = done(ctx) => {
                link.forget_reply(&id);
                self.cancel_request(addr, &id);
                return Err(RequestError::Canceled(e.to_string()));
            }
        };
        if !wrote {
            link.forget_reply(&id);
            self.cancel_request(addr, &id);
            return Err(RequestError::LinkClosed);
        }
        tokio::select! {
            r = reply => r.unwrap_or(Err(RequestError::LinkClosed)),
            e = done(ctx) => {
                link.forget_reply(&id);
                self.cancel_request(addr, &id);
                Err(RequestError::Canceled(e.to_string()))
            }
            // The link closed; its reader may be the caller itself,
            // blocked in a handler, so do not wait for it to fail the
            // pending requests.
            () = link.closing.wait() => {
                link.forget_reply(&id);
                self.cancel_request(addr, &id);
                Err(RequestError::LinkClosed)
            }
        }
    }

    fn cancel_request(&self, addr: &str, id: &str) {
        if let Some(p) = self.state().peers.get_mut(addr) {
            p.client.cancel_request(id);
        }
    }
}
