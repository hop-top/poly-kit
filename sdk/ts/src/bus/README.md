# bus

## What it answers

How does a TypeScript tool or service publish and handle events without losing
one? `publish` resolves once the carrier has the event; a failed handler gets it
again. Unlike Go's, it never vetoes: call a check before the action instead.

## Use it when

- one process, or a test → `createMemoryBus` (`@hop-top/kit/bus`)
- events cross processes, or must outlive one → `createKafkaBus`
  ([`@hop-top/kit/bus/kafka`](kafka/README.md), with `kafkajs` installed)
- only the wire form → `encodeCloudEvent`, `decodeCloudEvent`

## Quick start

```ts
import { createEvent, createMemoryBus } from "@hop-top/kit/bus";

async function main(): Promise<void> {
  const bus = createMemoryBus();
  const options = { group: "mailer", limit: { attempts: 8, then: "stop" as const } };
  await bus.subscribe("shop.sales.order.*", (e) => console.log(e.topic, e.payload), options);
  await bus.publish(
    createEvent("shop.sales.order.placed", "shop.checkout", { total: 3 }, { subject: "order-42" }),
  );
  await bus.close(); // delivers what was published
}

void main();
```

## Contract

- Names are `source.category.object.action`, the action past tense; in a name
  and a pattern the first two parts have no wildcard, the second no `_`. A
  pattern no name can match is refused. CloudEvents 1.0 JSON, pinned to Go by
  [`contracts/bus-v1`](../../../../contracts/bus-v1/README.md).
- At least once, in order per `subject`. **A handler must be safe to run twice
  at the same time:** past `slowAfterMs` a rebalance can give an event still
  running to a second member.
- A group has **one pattern, the same in every process**: a member with another
  commits, unseen, what only the others wanted. `start` (default `"earliest"`,
  or `"latest"`, fixed before `ready`) applies to a new group.
- A failed event is retried with doubling pauses (`retry`), for ever unless
  `limit` says `"skip"` or `"stop"` (then `subscription.state` says so).
- A handler past `slowAfterMs` (60 s) is reported and stops holding back what
  need not wait. `close()` waits `closeTimeoutMs` (30 s), then reports what it
  leaves running, uncommitted. Never await it in a handler. These times and
  `retry` pauses are at most 2147453647 ms.
- `publish` rejects with `PublishError` (`BusClosedError` once closed):
  `"refused"` is final, as for a bad name, attribute or payload; `"unreachable"`
  and `"unknown"` are not.
- A bundler may load kit twice: match errors on `name` where that matters.
- Reports (`onReport`, default `console.warn`) and errors hold no payload,
  subject, address, login or error text: log a handler's error in the handler.

### The memory carrier

It refuses what Kafka refuses, but any topic is fine and there is no size limit.

**Call `close()` before the process ends.** It delivers what was published,
tries each event waiting for a retry once more (an attempt that counts toward
`limit`), and reports what is left. From the call on, only a handler it waits
for may publish. A process that ends without it loses what was not handled,
with no further report: the carrier never keeps a process alive by itself.

It keeps the newest 1000 events (`createMemoryCarrier({ retain })`) for a new
group and for a group with no member. A `dropped` report says how many a group
will not get, one for each burst; what a report handler's own publish drops
waits for the next one. The event a `"stop"` limit left is kept.

Unlike Go's bus: a `group` is required, and a pattern cannot be `#` alone nor
have `_` in its second part, both of which Go accepts.

## Neighbours

Go bus: [`go/runtime/bus`](../../../../go/runtime/bus/README.md). Topic naming:
[event-topics](../../../../docs/contracts/event-topics.md).
