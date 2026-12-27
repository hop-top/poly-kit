/**
 * CloudEvents 1.0 structured-mode JSON, as kit's Go implementation reads and
 * writes it (contracts/bus-v1/cloudevents).
 */
import { newEventId, type Event, type ExtensionValue } from "./event";
import { quote } from "./topic";

/** The first CloudEvents rule an event breaks. */
export class CloudEventError extends Error {
  constructor(
    /** Offending attribute or extension; empty for the document itself. */
    readonly attribute: string,
    readonly reason: string,
  ) {
    super(attribute ? `cloudevents: ${attribute}: ${reason}` : `cloudevents: ${reason}`);
    this.name = "CloudEventError";
  }
}

const fail = (attribute: string, reason: string): never => {
  throw new CloudEventError(attribute, reason);
};

export interface CloudEvent {
  specversion: string;
  id: string;
  source: string;
  type: string;
  subject?: string;
  time?: string;
  datacontenttype?: string;
  dataschema?: string;
  extensions: [name: string, value: ExtensionValue][];
  /** The "data" member as JSON text. */
  data?: string;
  dataBase64?: Uint8Array;
}

// Decode order of the string attributes.
const STRING_ATTRS = [
  "specversion",
  "id",
  "source",
  "type",
  "subject",
  "time",
  "datacontenttype",
  "dataschema",
] as const;
const RESERVED = new Set<string>([...STRING_ATTRS, "data"]);
const NOT_EMPTY = new Set<string>(["subject", "time", "datacontenttype", "dataschema"]);
const NETWORK_EXTENSIONS: Record<string, string> = {
  kitorigin: "reserved for the network origin",
  kitoffset: "reserved for the stream offset",
};
const BAD_TIME = "invalid RFC 3339 timestamp";

const byBytes = (a: string, b: string): number => Buffer.compare(Buffer.from(a), Buffer.from(b));

/** A JSON number as written: 1.0 and 1 differ. */
interface Literal {
  literal: string;
}

function extensionValue(name: string, value: unknown): ExtensionValue {
  if (!/^[a-z0-9]+$/.test(name)) fail(name || '""', "invalid extension name");
  if (RESERVED.has(name)) fail(name, "reserved attribute name");
  if (typeof value === "string" || typeof value === "boolean") return value;
  let n: number;
  if (typeof value === "number" && Number.isInteger(value)) n = value;
  else if (typeof (value as Literal | null)?.literal === "string") {
    const { literal } = value as Literal;
    if (!/^-?(0|[1-9][0-9]*)$/.test(literal)) fail(name, "unsupported extension value type");
    n = Number(literal);
  } else return fail(name, "unsupported extension value type");
  if (n < -(2 ** 31) || n > 2 ** 31 - 1) fail(name, "integer out of range");
  return n === 0 ? 0 : n;
}

const TIME =
  /^(\d{4})-(\d\d)-(\d\d)[Tt](\d\d):(\d\d):(\d\d)(?:\.(\d{1,9}))?(?:[Zz]|([+-])(\d\d):(\d\d))$/;

/** RFC 3339 to canonical UTC; undefined for the zero instant. */
function normalizeTime(text: string): string | undefined {
  const m = TIME.exec(text) ?? fail("time", BAD_TIME);
  const [year, month, day, hour, minute, second] = m.slice(1, 7).map(Number) as number[];
  const [offsetHour, offsetMinute] = [Number(m[9] ?? 0), Number(m[10] ?? 0)];
  const date = new Date(0);
  date.setUTCFullYear(year!, month! - 1, day!);
  if (
    date.getUTCMonth() !== month! - 1 ||
    date.getUTCDate() !== day ||
    hour! > 23 ||
    minute! > 59 ||
    second! > 59 ||
    offsetHour > 23 ||
    offsetMinute > 59
  ) {
    fail("time", BAD_TIME);
  }
  const offset = (m[8] === "-" ? -1 : 1) * (offsetHour * 60 + offsetMinute);
  date.setUTCHours(hour!, minute! - offset, second!);
  const utcYear = date.getUTCFullYear();
  if (utcYear < 0 || utcYear > 9999) fail("time", BAD_TIME);
  const fraction = (m[7] ?? "").replace(/0+$/, "");
  const out = `${date.toISOString().slice(0, 19)}${fraction ? `.${fraction}` : ""}Z`;
  return out === "0001-01-01T00:00:00Z" ? undefined : out;
}

function check(c: CloudEvent): CloudEvent {
  if (!c.specversion) fail("specversion", "required");
  if (c.specversion !== "1.0") fail("specversion", `unsupported value ${quote(c.specversion)}`);
  if (!c.id) fail("id", "required");
  if (!c.source) fail("source", "required");
  if (!c.type) fail("type", "required");
  return c;
}

// Scanners over text JSON.parse has already accepted.
function skipSpace(text: string, i: number): number {
  while (" \t\n\r".includes(text[i] ?? "x")) i++;
  return i;
}

function endOfString(text: string, i: number): number {
  for (i++; text[i] !== '"'; i++) if (text[i] === "\\") i++;
  return i + 1;
}

function endOfValue(text: string, i: number): number {
  if (text[i] === '"') return endOfString(text, i);
  if (text[i] !== "{" && text[i] !== "[") {
    while (i < text.length && !",}] \t\n\r".includes(text[i]!)) i++;
    return i;
  }
  let depth = 0;
  do {
    const ch = text[i];
    if (ch === '"') {
      i = endOfString(text, i);
      continue;
    }
    if (ch === "{" || ch === "[") depth++;
    else if (ch === "}" || ch === "]") depth--;
    i++;
  } while (depth > 0);
  return i;
}

/** The object's members as raw JSON text; null members count as unset. */
function members(text: string): Map<string, string> {
  const out = new Map<string, string>();
  let i = skipSpace(text, skipSpace(text, 0) + 1);
  while (text[i] !== "}") {
    const keyEnd = endOfString(text, i);
    const key = JSON.parse(text.slice(i, keyEnd)) as string;
    const start = skipSpace(text, skipSpace(text, keyEnd) + 1);
    const end = endOfValue(text, start);
    out.set(key, text.slice(start, end));
    i = skipSpace(text, end);
    if (text[i] === ",") i = skipSpace(text, i + 1);
  }
  for (const [key, raw] of out) if (raw === "null") out.delete(key);
  return out;
}

function decodeBase64(text: string): Uint8Array {
  const bytes = Buffer.from(text, "base64");
  // Canonical form only: alphabet, padding, trailing bits, no line breaks.
  if (bytes.toString("base64") !== text) fail("data_base64", "invalid base64");
  return bytes;
}

/** Decodes a structured-mode document, shape first, then validation. */
export function parseCloudEvent(input: string | Uint8Array): CloudEvent {
  const text = typeof input === "string" ? input : new TextDecoder("utf-8", { ignoreBOM: true }).decode(input);
  let document: unknown;
  try {
    document = JSON.parse(text);
  } catch {
    fail("", "invalid JSON");
  }
  if (typeof document !== "object" || document === null || Array.isArray(document)) {
    fail("", "not a JSON object");
  }
  const raw = members(text);
  const take = (name: string): string | undefined => {
    const value = raw.get(name);
    raw.delete(name);
    return value;
  };
  const out: CloudEvent = { specversion: "", id: "", source: "", type: "", extensions: [] };
  for (const name of STRING_ATTRS) {
    const member = take(name);
    if (member === undefined) continue;
    if (member[0] !== '"') fail(name, "must be a string");
    const value = JSON.parse(member) as string;
    if (NOT_EMPTY.has(name) && value === "") fail(name, "must not be empty");
    if (name === "time") {
      const time = normalizeTime(value);
      if (time) out.time = time;
    } else out[name] = value;
  }
  const data = take("data");
  const base64 = take("data_base64");
  if (data !== undefined && base64 !== undefined) fail("data", "data and data_base64 are mutually exclusive");
  if (data !== undefined) out.data = data;
  if (base64 !== undefined) {
    if (base64[0] !== '"') fail("data_base64", "must be a string");
    out.dataBase64 = decodeBase64(JSON.parse(base64) as string);
  }
  for (const name of [...raw.keys()].sort(byBytes)) {
    const member = raw.get(name)!;
    const value = /^[-0-9]/.test(member) ? { literal: member } : (JSON.parse(member) as unknown);
    out.extensions.push([name, extensionValue(name, value)]);
  }
  return check(out);
}

/** Member name and JSON value, in the canonical order. */
function wireMembers(c: CloudEvent): [string, string][] {
  const out: [string, string][] = [];
  const str = (name: string, value: string | undefined): void => {
    if (value) out.push([name, JSON.stringify(value)]);
  };
  str("specversion", c.specversion);
  str("id", c.id);
  str("source", c.source);
  str("type", c.type);
  str("subject", c.subject);
  str("time", c.time);
  str("datacontenttype", c.datacontenttype);
  str("dataschema", c.dataschema);
  for (const [name, value] of c.extensions) out.push([name, JSON.stringify(value)]);
  if (c.data !== undefined) out.push(["data", c.data]);
  else if (c.dataBase64) out.push(["data_base64", JSON.stringify(Buffer.from(c.dataBase64).toString("base64"))]);
  return out;
}


/** The document as a JSON value. */
export function toWire(c: CloudEvent): Record<string, unknown> {
  return Object.fromEntries(wireMembers(c).map(([name, json]) => [name, JSON.parse(json)]));
}

function isJsonMediaType(contentType: string): boolean {
  const type = contentType.split(";")[0]!.trim().toLowerCase();
  const slash = type.indexOf("/");
  const sub = type.slice(slash + 1);
  return slash > 0 && (sub === "json" || sub.endsWith("+json"));
}

function stringify(value: unknown): string {
  let json: string | undefined;
  try {
    json = JSON.stringify(value, (_key, v) => {
      if (typeof v === "number" && !Number.isFinite(v)) throw new TypeError();
      // These would be written as {}.
      if (v instanceof Map || v instanceof Set || v instanceof ArrayBuffer || v instanceof DataView) {
        throw new TypeError();
      }
      return v;
    });
  } catch {
    json = undefined;
  }
  return json ?? fail("data", "payload is not JSON-encodable");
}

/** An event's text attributes, under their CloudEvents names. */
const EVENT_TEXT: [keyof Event, string][] = [
  ["topic", "type"],
  ["source", "source"],
  ["id", "id"],
  ["subject", "subject"],
  ["timestamp", "time"],
  ["dataContentType", "datacontenttype"],
  ["dataSchema", "dataschema"],
  ["workspaceId", "workspaceid"],
];

/**
 * Types hold no untyped caller: a number here would be dropped, or written as
 * a document no reader takes. null is unset, as in a document.
 */
function checkTypes(e: Event): void {
  for (const [field, attribute] of EVENT_TEXT) {
    if (e[field] != null && typeof e[field] !== "string") fail(attribute, "must be a string");
  }
  const extensions: unknown = e.extensions;
  if (extensions == null) return;
  if (typeof extensions !== "object" || Array.isArray(extensions) || extensions instanceof Map) {
    fail("extensions", "must be an object");
  }
}

/** Shapes an event as a CloudEvent. */
function toCloudEvent(e: Event): CloudEvent {
  checkTypes(e);
  const out: CloudEvent = {
    specversion: "1.0",
    id: e.id || newEventId(),
    source: e.source,
    type: e.topic,
    extensions: [],
  };
  if (e.subject) out.subject = e.subject;
  if (e.timestamp) out.time = normalizeTime(e.timestamp);
  if (e.dataContentType) out.datacontenttype = e.dataContentType;
  if (e.dataSchema) out.dataschema = e.dataSchema;
  const { payload } = e;
  if (payload instanceof Uint8Array) out.dataBase64 = payload;
  else if (typeof payload === "string") out.data = JSON.stringify(payload);
  else if (payload !== null && payload !== undefined) {
    if (e.dataContentType && !isJsonMediaType(e.dataContentType)) {
      fail("data", "non-JSON datacontenttype needs a string or binary payload");
    }
    const json = stringify(payload);
    if (json !== "null") out.data = json;
  }
  if (out.data !== undefined) out.datacontenttype ??= "application/json";
  const extensions = e.extensions ?? {};
  for (const name of Object.keys(extensions).sort(byBytes)) {
    if (name === "workspaceid") fail(name, "reserved for the workspace id");
    if (Object.hasOwn(NETWORK_EXTENSIONS, name)) fail(name, NETWORK_EXTENSIONS[name]!);
    out.extensions.push([name, extensionValue(name, extensions[name])]);
  }
  if (e.workspaceId) {
    out.extensions.push(["workspaceid", e.workspaceId]);
    out.extensions.sort(([a], [b]) => byBytes(a, b));
  }
  return check(out);
}

/** The structured-mode JSON document for an event. */
export function encodeCloudEvent(event: Event): string {
  const body = wireMembers(toCloudEvent(event)).map(([name, json]) => `${JSON.stringify(name)}:${json}`);
  return `{${body.join(",")}}`;
}

/** Reads a structured-mode JSON document back into an event. */
export function decodeCloudEvent(input: string | Uint8Array): Event {
  const c = parseCloudEvent(input);
  const e: Event = { id: c.id, topic: c.type, source: c.source };
  if (c.time) e.timestamp = c.time;
  if (c.subject) e.subject = c.subject;
  if (c.datacontenttype) e.dataContentType = c.datacontenttype;
  if (c.dataschema) e.dataSchema = c.dataschema;
  if (c.dataBase64) e.payload = c.dataBase64;
  else if (c.data !== undefined) e.payload = JSON.parse(c.data);
  for (const [name, value] of c.extensions) {
    if (Object.hasOwn(NETWORK_EXTENSIONS, name)) fail(name, NETWORK_EXTENSIONS[name]!);
    if (name === "workspaceid") {
      if (typeof value !== "string") fail(name, "must be a string");
      e.workspaceId = value as string;
    } else (e.extensions ??= {})[name] = value;
  }
  return e;
}
