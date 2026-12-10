# bus/network

## What it answers

How does a bus share events with peers in other processes, Go or Rust? `NetworkAdapter` is Go's
`NetworkAdapter` over a native WebSocket: local events go to every linked peer, peer events are
published locally, and origin ids stop loops. In-process dispatch is the parent `bus` module; the
offline marker is `hop_top_kit::netpolicy`.

## Use it when

- a bus should dial peers at build time → `DynBus::builder().with_network(addrs)`, options via `network_options`
- you dial or serve by hand → `NetworkAdapter::new(bus.clone(), NetworkOptions::new())`, then `connect`, `dial` or `listen`
- your HTTP framework owns the socket → `check_upgrade(&req)`, send `Upgrade::response()`, then `accept_upgraded(io, addr)`
- you serve with axum → `any(net.axum_handler())` (feature `bus-network-axum`)
- peers must prove a shared secret → `NetworkOptions::auth(StaticTokenAuth::new(t))`, or `auth_from_env(&names)`
- a hub bridges several peers → `NetworkOptions::relay(true)`; only some topics may leave → `TopicFilter`
- you want CloudEvents frames on the wire (wire v2) → `NetworkOptions::frames(FrameFormat::CloudEvents)`; peers that do not advertise it keep getting kit frames
- you run your own tokio runtime → `TokioSpawn` is the `Spawn` for `subscribe_async`
- you dial `wss://` on Android, or trust your own CA → `NetworkOptions::tls_config(Arc<rustls::ClientConfig>)`
- a dialer must resume after a drop, subscribe remotely or keep events while the peer is down → give it an authenticator, then `NetworkOptions::outbox`, `NetworkAdapter::subscribe`, `NetworkAdapter::position` (module docs, Streams)
- you watch links come and go → subscribe `kit.runtime.link.#`; unreturned errors → `NetworkOptions::error_func`

## Quick start

Verified by `tests/bus_network_e2e.rs` (`e2e_bidirectional`):

```rust
let a = NetworkAdapter::new(bus_a.clone(), NetworkOptions::new().origin_id("A"));
let addr = a.listen("127.0.0.1:0")?;
let b = NetworkAdapter::new(bus_b.clone(), NetworkOptions::new().origin_id("B"));
b.connect(&Context::background(), &format!("ws://{addr}/"))?;
bus_a.publish(&Event::new("crm.sales.deal.created", "crm", json!({"id": 1})))?; // reaches bus_b
```

## Contract

- Feature `bus-network`: tokio (current-thread runtime on one `kit-bus-network` thread), tokio-tungstenite,
  rustls on ring with the platform roots. Native only; the wasm32 core (`bus`, `netpolicy`) pulls none of it.
- Wire: Go's links without streams. Auth frame `{"auth":"<token>"}` plus this side's caps, ack the plain
  `{"type":"auth_ok"}` to a dialer without caps and an extended ack (caps, origin) to one with them.
  Event frames go out in the format the handshake negotiates (`NetworkOptions::frames`: kit by default,
  CloudEvents wire v2 when the peer's caps list it), in either format in. Pinned by
  [`contracts/bus-v1/streams/wire/plain_ack.jsonl`](../../../../../contracts/bus-v1/streams/wire/README.md)
  and [`contracts/bus-v1/cloudevents`](../../../../../contracts/bus-v1/cloudevents/README.md).
- Connect checks the context's `NetPolicy` before dialing; offline is remembered for reconnects.
- Auth ack within 10 s; refusals close 1008, internal failures 1011. Writes time out after 5 s; three
  failures in a row evict a link. Reads are limited to 32768 bytes (1009). Close sends 1001.
- A dropped outbound link reconnects (100 ms to 30 s jittered, 10 s per attempt, one loop per address)
  until connected, `disconnect`, or `close`, after the backoff; links shorter than the max backoff keep
  growing it. A failed `connect` starts no loop; `dial` does.
- Blocking methods panic on the network thread; use the `_async` twins from async code.
- Local events as Go: `kit.runtime.link.connected`/`disconnected`, `kit.runtime.stream.invalidated` on a
  reconnect; never forwarded. Failed handshakes go to `error_func`.
- Relay skips the arrival link; empty origins take the link's; a duplicate inbound address gets 1000.
- TLS: platform roots by default (none on Android: pass `tls_config`); `bus-network-webpki-roots` adds
  Mozilla's.
- Streams, dialer side: with an authenticator the dialer sends its caps, subscription set, scope and resume
  request in the handshake; a stream link carries offsets, position frames and heartbeats, and the adapter
  resumes from its position after a reconnect, publishing `kit.runtime.stream.invalidated` when it cannot.
  `NetworkOptions::outbox` keeps events while an address is down. The decisions are
  [`bus::stream`](../stream/README.md); `outbox.rs`, `resume.rs` and `subscribe.rs` move the bytes.
- Not yet ported: a stream acceptor (this adapter's acceptor serves links without streams), acknowledged
  publishes, binary CloudEvents data, the browser transport.
- Parity: Go's network tests ported by name in `tests/bus_network*.rs`, the stream ones
  (`tests/bus_network_streams.rs`) against a scripted stream acceptor; Go and Rust peers mixed, a Go hub
  killed and its link dropped under a Rust client, in `tests/bus_network_crosslang.rs`
  (`make test-parity-bus-network`).

## Neighbours

- `hop_top_kit::bus` (src/bus/): the bus this adapter bridges; `DynBus` composes it
- `hop_top_kit::bus::stream` (src/bus/stream/): the I/O-free stream core this transport drives
- `hop_top_kit::netpolicy` (src/netpolicy/): the offline policy `connect` enforces

## See also

- [`go/runtime/bus`](../../../../../go/runtime/bus/README.md), the Go reference
- [cross-lang harness peer](../../../../tests/cross-lang/bus-network/gonode/main.go)
