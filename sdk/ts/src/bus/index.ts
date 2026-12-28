/**
 * Kit's event bus: asynchronous delivery of CloudEvents, at least once. This
 * entry has the in-process carrier and loads nothing but Node; the Kafka
 * carrier is `@hop-top/kit/bus/kafka`.
 */
import type * as contract from "./bus";
import type * as events from "./event";

// Aliases, not `export type { ... } from`: these modules are shared with the
// Kafka entry, and the declaration bundler then turns such re-exports into
// values in the root namespace.
export type Bus = contract.Bus;
export type Handler = contract.Handler;
export type PublishErrorKind = contract.PublishErrorKind;
export type Report = contract.Report;
export type ReportHandler = contract.ReportHandler;
export type SubscribeOptions = contract.SubscribeOptions;
export type Subscription = contract.Subscription;
export type SubscriptionState = contract.SubscriptionState;
export type Event = events.Event;
export type ExtensionValue = events.ExtensionValue;

export { BusClosedError, PublishError } from "./bus";
export { CloudEventError, decodeCloudEvent, encodeCloudEvent } from "./cloudevents";
export { createEvent, newEventId } from "./event";
export { createMemoryBus, createMemoryCarrier } from "./memory";
export type { MemoryCarrier } from "./memory";
export { InvalidTopicError, matchTopic, validate, validateTopic } from "./topic";
