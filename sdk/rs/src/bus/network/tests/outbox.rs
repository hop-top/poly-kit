//! The outbound writer against the adapter's own acceptor: write
//! failures keep the frame, and events logged without a link are sent
//! when one comes up.

use std::sync::atomic::{AtomicBool, Ordering};
use std::sync::{mpsc, Arc, Mutex, PoisonError};
use std::time::Duration;

use super::{close, eventually, linked, within};
use crate::bus::event::Event;
use crate::bus::network::{NetworkAdapter, NetworkOptions};
use crate::bus::DynBus;
use serde_json::json;

fn collect(bus: &DynBus, pattern: &str) -> mpsc::Receiver<String> {
    let (tx, rx) = mpsc::channel();
    let tx = Mutex::new(tx);
    bus.subscribe(pattern, move |e| {
        let _ = tx
            .lock()
            .unwrap_or_else(PoisonError::into_inner)
            .send(e.topic.as_str().to_string());
        Ok(())
    });
    rx
}

/// Go's `TestOutbox_WriteFailureKeepsTheFrame`: with the outbox on, a
/// failed write closes the link and the next link sends the frame again.
#[test]
fn outbox_write_failure_keeps_the_frame() {
    let hub_bus = DynBus::new();
    let hub = NetworkAdapter::new(hub_bus.clone(), NetworkOptions::new().origin_id("hub"));
    let cl_bus = DynBus::new();
    let cl = NetworkAdapter::new(
        cl_bus.clone(),
        NetworkOptions::new()
            .origin_id("cl")
            .outbox()
            .backoff(Duration::from_millis(1), Duration::from_millis(1)),
    );
    let failed = Arc::new(AtomicBool::new(false));
    let f = Arc::clone(&failed);
    *cl.0
        .write_fault
        .lock()
        .unwrap_or_else(PoisonError::into_inner) =
        Some(Arc::new(move |_| !f.swap(true, Ordering::SeqCst)));
    let got = collect(&hub_bus, "acme.#");
    let url = linked(&hub, &cl);
    let e = Event::new("acme.crm.deal.created", "cl", json!({}));
    within({
        let b = cl_bus.clone();
        move || b.publish(&e)
    })
    .unwrap(); // the first write fails
    assert_eq!(
        got.recv_timeout(Duration::from_secs(5)).as_deref(),
        Ok("acme.crm.deal.created"),
        "the frame is sent again by the next link"
    );
    assert!(failed.load(Ordering::SeqCst));
    assert!(eventually(Duration::from_secs(5), || cl
        .link_state(&url)
        .is_some_and(|s| s.connected)));
    assert!(
        got.recv_timeout(Duration::from_millis(300)).is_err(),
        "once"
    );
    close(&cl);
    close(&hub);
}
