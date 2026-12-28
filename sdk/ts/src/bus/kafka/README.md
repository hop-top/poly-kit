# bus/kafka

## What it answers

How do [the bus's](../README.md) events cross processes and survive them? As a
Kafka carrier with the same interface and the same promises.

## Use it when

- a service publishes or handles events another process needs → `createKafkaBus`
- brokers and login come from the environment → `kafkaConfigFromEnv()`
  (`KAFKA_BROKERS`, `KAFKA_TLS`, `KAFKA_TLS_CA_FILE`, `KAFKA_SASL_*`)

## Quick start

`kafkajs` is an optional peer: `pnpm add kafkajs@^2.2.4`.

```ts
import { createKafkaBus, kafkaConfigFromEnv } from "@hop-top/kit/bus/kafka";

const bus = createKafkaBus({ ...kafkaConfigFromEnv(), closeTimeoutMs: 8000 });
await bus.subscribe("shop.sales.order.*", handle, { group: "mailer" });
// on SIGTERM
await bus.close();
```

## Contract

- Topic: the first two parts of the name (`shop.sales`), one producer each.
  Key: `subject`. Topics must exist: none is created.
- An offset is committed after its handler succeeds.
- A broker away at start or later needs no restart: `publish` rejects,
  subscriptions keep trying. So do not wait for `ready` to start a service.
- A message the decoder refuses is reported and **committed**. So is another
  producer's event with an extension such as `tenantId` (names are a-z, 0-9;
  Go refuses it too). Unlike Go, `1e400` arrives as `Infinity`, very deep
  nesting is accepted and a lone surrogate kept.
- `sessionTimeoutMs` and kafkajs's `retry` are passed on unchecked.
- `kafkajs` 2.2.4 is no longer maintained; known faults are worked around. It
  prints a `TimeoutNegativeWarning` on Node 24.
- Broker tests: `make test-ts-bus-broker` (two brokers in Docker).

## Neighbours

The in-process carrier and the contract both keep: [`../README.md`](../README.md).
