# @hop-top/kit-bus

## What it answers

How does a Node service publish and handle events without losing one? `publish`
resolves once the carrier has the event; a failed handler gets it again. For
in-process, fire-and-forget events: `bus` in [`@hop-top/kit`](../ts/README.md).

## Use it when

- events cross processes → `createKafkaBus` (`@hop-top/kit-bus/kafka`, with
  `kafkajs`); tests → `createMemoryBus`; only the shape → `encodeCloudEvent`

## Quick start

```ts
import { createEvent, createMemoryBus } from "@hop-top/kit-bus";

const bus = createMemoryBus();
const options = { group: "mailer", limit: { attempts: 8, then: "stop" as const } };
await bus.subscribe("shop.sales.order.*", (e) => console.log(e.topic, e.payload), options);
await bus.publish(
  createEvent("shop.sales.order.placed", "shop.checkout", { total: 3 }, { subject: "order-42" }),
);
await new Promise((resolve) => setTimeout(resolve, 100));
await bus.close();
```

With Kafka: `createKafkaBus({ ...kafkaConfigFromEnv() })` (`KAFKA_BROKERS`,
`KAFKA_TLS`, `KAFKA_TLS_CA_FILE`, `KAFKA_SASL_*`).

## Contract

- Names are `source.category.object.action`, the action past tense, the first
  two parts without wildcards, the second without `_`. A pattern no name can
  match is refused. CloudEvents 1.0 JSON, pinned to Go by
  [`contracts/bus-v1`](../../contracts/bus-v1/README.md).
- At least once, in order per `subject`. **A handler must be safe to run
  twice at the same time:** past `slowAfterMs` a rebalance can give an event
  still running to a second member.
- A group has **one pattern, the same in every process**: a member with
  another commits, unseen, what only the others wanted.
- `start` (default `"earliest"`, or `"latest"`, fixed before `ready`) applies to
  a new group.
- A failed event is retried with doubling pauses (`retry`), for ever unless
  `limit` says `"skip"` or `"stop"` (then `subscription.state` says so).
- A handler past `slowAfterMs` (60 s) is reported and stops holding back what
  need not wait. `close()` waits `closeTimeoutMs` (30 s), then reports what it
  leaves running, uncommitted. Never await it in a handler. `slowAfterMs`,
  `closeTimeoutMs` and a subscription's `retry` pauses are at most 2147453647 ms;
  `sessionTimeoutMs` and kafkajs's `retry` are not checked.
- `publish` rejects with `PublishError` (`BusClosedError` once closed):
  `"refused"` is final, as for a bad name, attribute or payload; `"unreachable"` and
  `"unknown"` are not.
- `import` and `require` load separate copies: match errors on `name`, not
  `instanceof`.
- A message the decoder refuses is reported and **committed**. So is another
  producer's event with an extension such as `tenantId` (names are a-z, 0-9;
  Go refuses it too). Unlike Go, `1e400` arrives as `Infinity`, very deep
  nesting is accepted and a lone surrogate kept.
- Reports and errors hold no payload, subject, address, login or error text:
  log a handler's error in the handler.

### Kafka

- Topic: the first two parts (`shop.sales`), one producer each. Key: `subject`.
  Topics must exist: none is created. Offsets follow the handler.
- A broker away at start or later needs no restart: `publish` rejects,
  subscriptions keep trying.
- `kafkajs` 2.2.4 is no longer maintained; known faults are worked around. It
  prints a `TimeoutNegativeWarning` on Node 24.

The memory carrier differs: a topic nobody made is fine, and no size limit.

## Neighbours

`pnpm test` needs no broker; `make test-ts-bus-broker` runs the `[broker]`
tests against two in Docker. Go bus:
[`go/runtime/bus`](../../go/runtime/bus/README.md). Topic naming:
[event-topics](../../docs/contracts/event-topics.md).
