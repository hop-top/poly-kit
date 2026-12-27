import { randomBytes } from "node:crypto";

/** Extension attribute values CloudEvents carries (integers are int32). */
export type ExtensionValue = string | boolean | number;

/** One event, as a publisher makes it and a handler receives it. */
export interface Event {
  /** `source.category.object.action`; the CloudEvents `type`. */
  topic: string;
  /** Who emitted it. */
  source: string;
  /** `evt_` TypeID; minted when absent. */
  id?: string;
  /** RFC 3339; absent means unset. Text, so Go's nanoseconds survive. */
  timestamp?: string;
  /** What within the source the event is about; the Kafka key. */
  subject?: string;
  /** A JSON value, a string, or bytes. */
  payload?: unknown;
  dataContentType?: string;
  dataSchema?: string;
  workspaceId?: string;
  /** CloudEvents extensions; names are lowercase letters and digits. */
  extensions?: Record<string, ExtensionValue>;
}

/** Creates an event with a fresh id and the current time. */
export function createEvent(
  topic: string,
  source: string,
  payload: unknown,
  attributes: Omit<Event, "topic" | "source" | "payload"> = {},
): Event {
  return {
    id: newEventId(),
    topic,
    source,
    timestamp: new Date().toISOString().replace(/\.?0+Z$/, "Z"),
    payload,
    ...attributes,
  };
}

const ALPHABET = "0123456789abcdefghjkmnpqrstvwxyz";

/** A fresh `evt_` TypeID over a UUIDv7. */
export function newEventId(): string {
  const bytes = randomBytes(16);
  bytes.writeUIntBE(Date.now(), 0, 6);
  bytes[6] = (bytes[6]! & 0x0f) | 0x70;
  bytes[8] = (bytes[8]! & 0x3f) | 0x80;
  let n = BigInt(`0x${bytes.toString("hex")}`);
  let suffix = "";
  for (let i = 0; i < 26; i++) {
    suffix = ALPHABET[Number(n & 31n)] + suffix;
    n >>= 5n;
  }
  return `evt_${suffix}`;
}
