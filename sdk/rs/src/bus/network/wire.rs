//! What goes over a link: the handshake caps, event frames in the
//! negotiated format and the inbound decoder.
//!
//! The handshake is the stream core's ([`crate::bus::stream`]): the
//! dialer's first frame is `{"auth":"<token>"}` plus its caps, the
//! acceptor answers the plain `{"type":"auth_ok"}` to a dialer that sent
//! none. Event frames use the shared codec in [`crate::bus::cloudevents`]:
//! the negotiated format out, either format in, as Go's links do.

use crate::bus::cloudevents::{decode_frame, encode_frame, FrameError, FrameFormat};
use crate::bus::event::Event;
use crate::bus::stream::StreamCaps;

/// The caps this adapter advertises. It decodes both frame formats; it
/// does not accept stream links, so `streams` is 0 on the acceptor side.
pub(crate) fn caps(streams: u64) -> StreamCaps {
    StreamCaps {
        streams,
        frames: vec![FrameFormat::Kit, FrameFormat::CloudEvents],
        acks: 0,
    }
}

/// One outbound frame for `e` in `format`, stamped with `origin`.
pub(crate) fn encode_event(
    format: FrameFormat,
    e: &Event,
    origin: &str,
) -> Result<String, FrameError> {
    encode_frame(format, e, origin)
}

/// One inbound frame, kit or CloudEvents, with its wire origin. `None`
/// drops it, as Go does for any frame it cannot decode.
pub(crate) fn decode_event(data: &[u8]) -> Option<(Event, String)> {
    let f = decode_frame(data).ok()?;
    Some((f.event, f.origin))
}
