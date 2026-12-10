//! [`NetworkError`]: what connect, disconnect and close return.

use std::error::Error;
use std::fmt;
use std::sync::Arc;

use crate::bus::context::ContextError;
use crate::bus::stream::{ProtocolError, StreamError};
use crate::netpolicy::{HostNotAllowedError, OfflineError};

/// The error an authenticator returns. Any error type works; the adapter
/// reports it unchanged.
pub type AuthError = Box<dyn Error + Send + Sync>;

/// Errors from the network adapter. Texts are Go's where Go has one.
/// Cheap to clone: the error callback gets a copy of what connect
/// returns.
#[derive(Clone, Debug)]
#[non_exhaustive]
pub enum NetworkError {
    /// The adapter is closed: Go's `ErrBusClosed`.
    Closed,
    /// A connect lost a race with [`disconnect`] for its address: Go's
    /// `ErrDisconnected`. No link was made.
    ///
    /// [`disconnect`]: super::NetworkAdapter::disconnect
    Disconnected,
    /// The policy refused the dial: offline, and not a loopback peer.
    /// Matches Go's `errors.Is(err, netpolicy.ErrOffline)`.
    Offline(OfflineError),
    /// The policy refused the dial: a host allowlist is in force and the
    /// peer is not on it. Matches Go's
    /// `errors.Is(err, netpolicy.ErrHostNotAllowed)`.
    HostNotAllowed(HostNotAllowedError),
    /// The WebSocket dial failed: an unusable address, a refused or
    /// failed connection, TLS, or a rejected upgrade.
    Dial(String),
    /// The peer refused the token, or sent no usable ack: Go's
    /// `ErrAuthFailed`.
    AuthFailed,
    /// The peer sent no ack before the timeout. Go's `errAckTimeout`,
    /// which wraps `ErrAuthFailed`: [`is_auth_failed`] holds for it too.
    ///
    /// [`is_auth_failed`]: NetworkError::is_auth_failed
    AckTimeout,
    /// The authenticator failed to produce a token.
    Token(Arc<dyn Error + Send + Sync>),
    /// Writing the auth frame failed.
    Write(String),
    /// The caller's context was done during the handshake.
    Context(ContextError),
    /// The acceptor refused the session (`session_error`). Final: the
    /// address is not retried until the next explicit connect.
    Session(StreamError),
    /// The acceptor's reply broke the stream protocol. Final.
    Protocol(ProtocolError),
    /// An outbound frame could not be encoded, so it was not sent.
    Encode(String),
    /// A slow link skipped entries the log evicted before its writer
    /// reached them. Reported to the error callback.
    Skipped {
        /// The link's address, without credentials.
        addr: String,
        /// How many entries.
        count: u64,
    },
    /// A failed handshake as the error callback reports it: Go's
    /// `bus: handshake with <addr>: <err>`, the address without its
    /// userinfo, query and fragment. The predicates look through it.
    Handshake {
        /// The dialed address.
        addr: String,
        /// What failed.
        source: Box<NetworkError>,
    },
}

impl NetworkError {
    /// Whether a reconnect loop stops on this error: the acceptor refused
    /// the session or broke the protocol, so retrying cannot help until
    /// the next explicit connect.
    pub(crate) fn is_final(&self) -> bool {
        matches!(
            self.inner(),
            NetworkError::Session(_) | NetworkError::Protocol(_)
        )
    }

    /// Whether this is [`NetworkError::Closed`]: Go's
    /// `err == ErrBusClosed`.
    pub fn is_closed(&self) -> bool {
        matches!(self.inner(), NetworkError::Closed)
    }

    /// The error under any [`NetworkError::Handshake`] wrapping.
    fn inner(&self) -> &NetworkError {
        match self {
            NetworkError::Handshake { source, .. } => source.inner(),
            e => e,
        }
    }

    /// Whether authentication failed: Go's
    /// `errors.Is(err, ErrAuthFailed)`, a missing ack included.
    pub fn is_auth_failed(&self) -> bool {
        matches!(
            self.inner(),
            NetworkError::AuthFailed | NetworkError::AckTimeout
        )
    }

    /// The allowlist refusal, if the dial was refused by it.
    pub fn as_host_not_allowed(&self) -> Option<&HostNotAllowedError> {
        match self.inner() {
            NetworkError::HostNotAllowed(e) => Some(e),
            _ => None,
        }
    }

    /// The policy refusal, if the dial was refused as offline.
    pub fn as_offline(&self) -> Option<&OfflineError> {
        match self.inner() {
            NetworkError::Offline(e) => Some(e),
            _ => None,
        }
    }
}

impl fmt::Display for NetworkError {
    fn fmt(&self, f: &mut fmt::Formatter<'_>) -> fmt::Result {
        match self {
            NetworkError::Closed => f.write_str("bus: publish after close"),
            NetworkError::Disconnected => f.write_str("bus: address disconnected during connect"),
            NetworkError::Offline(e) => write!(f, "failed to WebSocket dial: {e}"),
            NetworkError::HostNotAllowed(e) => write!(f, "failed to WebSocket dial: {e}"),
            NetworkError::Dial(m) => write!(f, "failed to WebSocket dial: {m}"),
            NetworkError::AuthFailed => f.write_str(AUTH_FAILED),
            NetworkError::AckTimeout => write!(f, "{AUTH_FAILED}: no ack before the timeout"),
            NetworkError::Token(e) => write!(f, "{e}"),
            NetworkError::Write(m) => write!(f, "failed to write auth frame: {m}"),
            NetworkError::Session(e) => e.fmt(f),
            NetworkError::Protocol(e) => e.fmt(f),
            NetworkError::Encode(m) => f.write_str(m),
            NetworkError::Skipped { addr, count } => {
                write!(f, "bus: link {addr} skipped {count} evicted entries")
            }
            NetworkError::Context(e) => write!(f, "{e}"),
            NetworkError::Handshake { addr, source } => {
                write!(f, "bus: handshake with {addr}: {source}")
            }
        }
    }
}

impl Error for NetworkError {
    fn source(&self) -> Option<&(dyn Error + 'static)> {
        match self {
            NetworkError::Offline(e) => Some(e),
            NetworkError::HostNotAllowed(e) => Some(e),
            NetworkError::Token(e) => Some(e.as_ref()),
            NetworkError::Context(e) => Some(e),
            NetworkError::Session(e) => Some(e),
            NetworkError::Protocol(e) => Some(e),
            NetworkError::Handshake { source, .. } => Some(source.as_ref()),
            _ => None,
        }
    }
}

/// Go's `ErrAuthFailed` text.
pub(crate) const AUTH_FAILED: &str = "bus: network auth failed";
