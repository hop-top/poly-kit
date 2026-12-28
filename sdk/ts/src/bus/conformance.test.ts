/**
 * Runs the shared corpora in contracts/bus-v1. Go is canonical: a failure
 * means this port drifted, not that a vector is wrong.
 */
import { readFileSync } from "node:fs";
import { describe, expect, it } from "vitest";

import { decodeCloudEvent, encodeCloudEvent, parseCloudEvent, toWire } from "./cloudevents";
import { newEventId, type Event } from "./event";
import { matchTopic, validate, validateTopic } from "./topic";

const load = (name: string): any =>
  JSON.parse(readFileSync(new URL(`../../../../contracts/bus-v1/${name}`, import.meta.url), "utf8"));

const errorOf = (fn: () => unknown): string | undefined => {
  try {
    fn();
  } catch (e) {
    return (e as Error).message;
  }
  return undefined;
};

const checkError = (got: string | undefined, c: any): void => {
  if (c.ok) expect(got).toBeUndefined();
  else if (c.error !== undefined) expect(got).toBe(c.error);
  else {
    expect(c.error_contains, "failing case without expectation").toBeDefined();
    for (const part of [c.error_contains].flat()) expect(got).toContain(part);
  }
};

/** A vector event (Go field names) as this package's Event. */
function vectorEvent(v: any): Event {
  const e: Event = { topic: v.topic ?? "", source: v.source ?? "" };
  if (v.id !== undefined) e.id = v.id;
  if (v.timestamp !== undefined) e.timestamp = v.timestamp;
  if (v.subject !== undefined) e.subject = v.subject;
  if (v.datacontenttype !== undefined) e.dataContentType = v.datacontenttype;
  if (v.dataschema !== undefined) e.dataSchema = v.dataschema;
  if (v.workspace_id !== undefined) e.workspaceId = v.workspace_id;
  if (v.extensions !== undefined) e.extensions = v.extensions;
  if (v.payload !== undefined) e.payload = v.payload;
  if (v.payload_base64 !== undefined) e.payload = Buffer.from(v.payload_base64, "base64");
  return e;
}

describe("match.json", () => {
  it.each(load("match.json").cases as any[])("$name", (c) => {
    expect(matchTopic(c.topic, c.pattern)).toBe(c.match);
  });
});

describe("validate.json", () => {
  it.each(load("validate.json").cases as any[])("$name", (c) => {
    checkError(errorOf(() => validate(c.topic)), c);
  });
});

describe("validate_topic.json", () => {
  it.each(load("validate_topic.json").cases as any[])("$name", (c) => {
    checkError(errorOf(() => validateTopic(c.topic)), c);
  });
});

describe("event_id.json", () => {
  const spec = load("event_id.json");
  it("mints evt_ TypeIDs over UUIDv7", () => {
    const ids = Array.from({ length: spec.distinct }, () => newEventId());
    expect(new Set(ids).size).toBe(spec.distinct);
    for (const id of ids) {
      expect(id.startsWith(spec.prefix)).toBe(true);
      const suffix = id.slice(spec.prefix.length);
      expect(suffix).toHaveLength(spec.suffix_length);
      expect(suffix[0]! <= spec.first_char_max).toBe(true);
      let n = 0n;
      for (const ch of suffix) {
        const v = spec.alphabet.indexOf(ch);
        expect(v).toBeGreaterThanOrEqual(0);
        n = (n << 5n) | BigInt(v);
      }
      expect(Number((n >> 76n) & 0xfn)).toBe(spec.uuid_version);
      expect(Number((n >> 62n) & 0x3n)).toBe(2);
    }
  });
});

describe("event_extensions.json", () => {
  // A JavaScript number has one form: 1.0 and 1e3 are the integers 1 and
  // 1000 once parsed, so these two cases cannot be told apart here.
  const pending = new Set(["float with zero fraction", "exponent literal"]);
  const cases = load("event_extensions.json").cases as any[];
  it.each(cases.filter((c) => !pending.has(c.name)))("$name", (c) => {
    const event = vectorEvent({ topic: "a.b.c.created", source: "s", ...c });
    delete event.payload;
    checkError(errorOf(() => encodeCloudEvent(event)), { ...c, ok: c.error === undefined });
  });
  it("skips only cases that still cannot pass", () => {
    for (const name of pending) {
      const c = cases.find((x) => x.name === name);
      expect(c?.error).toBeDefined();
      expect(errorOf(() => encodeCloudEvent({ topic: "a.b.c.created", source: "s", extensions: c.extensions }))).toBeUndefined();
    }
  });
});

describe("cloudevents/encode.json", () => {
  it.each(load("cloudevents/encode.json").cases as any[])("$name", (c) => {
    let text = "";
    const error = errorOf(() => (text = encodeCloudEvent(vectorEvent(c.event))));
    checkError(error, c);
    if (!c.ok) return;
    const got = JSON.parse(text);
    if (c.mint_id) {
      expect(got.id).toMatch(/^evt_[0-9a-hjkmnp-tv-z]{26}$/);
      delete got.id;
    }
    expect(got).toEqual(c.cloudevent);
    if (c.text !== undefined) expect(text).toBe(c.text);
  });
});

describe("cloudevents/decode.json", () => {
  it.each(load("cloudevents/decode.json").cases as any[])("$name", (c) => {
    let wire: unknown;
    const error = errorOf(() => (wire = toWire(parseCloudEvent(c.input))));
    checkError(error, c);
    if (!c.ok) return;
    if (c.canonical !== undefined) expect(wire).toEqual(c.canonical);
    if (c.event_error !== undefined) {
      expect(errorOf(() => decodeCloudEvent(c.input))).toBe(c.event_error);
    } else if (c.event !== undefined) {
      const got = decodeCloudEvent(c.input);
      const want = vectorEvent(c.event);
      // Timestamps compare as instants.
      const instant = (t?: string): number | undefined => (t === undefined ? undefined : Date.parse(t));
      expect(instant(got.timestamp)).toBe(instant(want.timestamp));
      delete got.timestamp;
      delete want.timestamp;
      if (got.payload instanceof Uint8Array) got.payload = Buffer.from(got.payload);
      expect(got).toEqual(want);
    }
  });
});
