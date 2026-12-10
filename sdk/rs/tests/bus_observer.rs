//! `Adapter::observe_published`: Go's `PublishObserver`. Accepted events
//! only, in publish order, after the sync handlers and before the async
//! ones.

#![cfg(feature = "bus")]

use std::sync::{Arc, Mutex};
use std::time::{Duration, Instant};

#[path = "bus_async/exec.rs"]
mod exec;

use hop_top_kit::bus::{Adapter, BusError, Context, DynBus, Event, MemoryAdapter};
use serde_json::json;

fn ev(topic: &str) -> Event {
    Event::new(topic, "t", json!({}))
}

fn recorder() -> (Arc<Mutex<Vec<String>>>, hop_top_kit::bus::Observer) {
    let seen = Arc::new(Mutex::new(Vec::new()));
    let s = Arc::clone(&seen);
    let o: hop_top_kit::bus::Observer = Arc::new(move |_ctx: &Context, e: &Event| {
        s.lock()
            .unwrap()
            .push(format!("observe:{}", e.topic.as_str()));
    });
    (seen, o)
}

#[test]
fn observer_sees_accepted_events_in_publish_order() {
    for bus in [
        Box::new(DynBus::new()) as Box<dyn Adapter>,
        Box::new(MemoryAdapter::new()),
    ] {
        let (seen, o) = recorder();
        assert!(bus.observe_published(o).is_some());
        for t in ["a.b.c.created", "a.b.c.updated", "a.b.c.deleted"] {
            bus.publish(&Context::background(), &ev(t)).unwrap();
        }
        assert_eq!(
            *seen.lock().unwrap(),
            [
                "observe:a.b.c.created",
                "observe:a.b.c.updated",
                "observe:a.b.c.deleted"
            ]
        );
    }
}

#[test]
fn a_vetoed_event_is_never_observed() {
    let bus = DynBus::new();
    bus.subscribe("a.b.c.vetoed", |_| Err(BusError::handler("no")));
    let (seen, o) = recorder();
    bus.observe_published(o);
    assert!(bus.publish(&ev("a.b.c.vetoed")).is_err());
    bus.publish(&ev("a.b.c.created")).unwrap();
    assert_eq!(*seen.lock().unwrap(), ["observe:a.b.c.created"]);
}

#[test]
fn the_observer_runs_after_sync_handlers_and_before_async_ones() {
    let bus = DynBus::new();
    let (seen, o) = recorder();
    let s = Arc::clone(&seen);
    bus.subscribe("a.b.c.created", move |_| {
        s.lock().unwrap().push("sync".into());
        Ok(())
    });
    bus.observe_published(o);
    let s = Arc::clone(&seen);
    bus.subscribe_async("a.b.c.created", exec::threads(), move |_, _| {
        let s = Arc::clone(&s);
        async move {
            s.lock().unwrap().push("async".into());
        }
    });
    bus.publish(&ev("a.b.c.created")).unwrap();
    let deadline = Instant::now() + Duration::from_secs(5);
    while seen.lock().unwrap().len() < 3 && Instant::now() < deadline {
        std::thread::sleep(Duration::from_millis(5));
    }
    assert_eq!(
        *seen.lock().unwrap(),
        ["sync", "observe:a.b.c.created", "async"]
    );
}

#[test]
fn an_unsubscribed_observer_is_silent() {
    let bus = DynBus::new();
    let (seen, o) = recorder();
    let id = bus.observe_published(o).expect("an id");
    bus.publish(&ev("a.b.c.created")).unwrap();
    assert!(bus.unsubscribe(id));
    bus.publish(&ev("a.b.c.updated")).unwrap();
    assert_eq!(*seen.lock().unwrap(), ["observe:a.b.c.created"]);
}

/// An adapter that cannot report publishes keeps the default: `None`.
#[test]
fn the_default_adapter_cannot_observe() {
    struct Bare(MemoryAdapter);
    impl Adapter for Bare {
        fn publish(&self, ctx: &Context, e: &Event) -> Result<(), BusError> {
            Adapter::publish(&self.0, ctx, e)
        }
        fn subscribe(
            &self,
            p: &str,
            h: hop_top_kit::bus::mem::Handler,
        ) -> hop_top_kit::bus::mem::SubscriptionId {
            Adapter::subscribe(&self.0, p, h)
        }
        fn subscribe_async(
            &self,
            p: &str,
            s: Arc<dyn hop_top_kit::bus::Spawn>,
            h: hop_top_kit::bus::AsyncHandler,
        ) -> hop_top_kit::bus::mem::SubscriptionId {
            Adapter::subscribe_async(&self.0, p, s, h)
        }
        fn unsubscribe(&self, id: hop_top_kit::bus::mem::SubscriptionId) -> bool {
            Adapter::unsubscribe(&self.0, id)
        }
        fn close(&self, ctx: &Context) -> Result<(), BusError> {
            Adapter::close(&self.0, ctx)
        }
    }
    let (_, o) = recorder();
    assert!(Bare(MemoryAdapter::new()).observe_published(o).is_none());
}
