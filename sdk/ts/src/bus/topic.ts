/**
 * Kit's topic names: `source.category.object.action`, the action in the past
 * tense. Rules and error texts are pinned by contracts/bus-v1, shared with
 * the Go and Rust implementations.
 */

/** Thrown by {@link validate}. */
export class InvalidTopicError extends Error {
  constructor(
    readonly topic: string,
    readonly reason: string,
  ) {
    super(`bus: invalid topic: ${quote(topic)} (${reason})`);
    this.name = "InvalidTopicError";
  }
}

/**
 * MQTT-style match: `*` is exactly one segment, `#` (last only) is zero or
 * more trailing segments.
 */
export function matchTopic(topic: string, pattern: string): boolean {
  const t = topic.split(".");
  const p = pattern.split(".");
  let i = 0;
  for (; i < p.length; i++) {
    if (p[i] === "#") return i === p.length - 1;
    if (i >= t.length || (p[i] !== "*" && p[i] !== t[i])) return false;
  }
  return i === t.length;
}

const MAX_TOPIC_BYTES = 128;

/** Checks a published topic: four names, at most 128 bytes, no wildcards. */
export function validate(topic: string): void {
  const fail = (reason: string): never => {
    throw new InvalidTopicError(topic, reason);
  };
  if (topic === "") fail("empty topic");
  const length = Buffer.byteLength(topic);
  if (length > MAX_TOPIC_BYTES) fail(`length ${length} exceeds max ${MAX_TOPIC_BYTES}`);
  const parts = topic.split(".");
  if (parts.length !== 4) {
    fail(`expected 4 segments [Source].[Category].[Object].[Action], got ${parts.length}`);
  }
  parts.forEach((part, i) => {
    const reason = segmentFault(part);
    if (reason) fail(`segment ${i + 1} (${quote(part)}): ${reason}`);
  });
}

function segmentFault(segment: string): string | undefined {
  if (segment === "") return "empty segment";
  if (segment === "*" || segment === "#") return "wildcards are not allowed in published topics";
  let first = true;
  for (const r of segment) {
    const lower = r >= "a" && r <= "z";
    const other = (r >= "0" && r <= "9") || r === "_";
    if (!lower && !other) return `invalid character ${quoteRune(r)} (allowed: a-z, 0-9, _)`;
    if (first && other) return "must start with a lowercase letter";
    first = false;
  }
  return undefined;
}

// Past-tense actions that do not end in "ed" (go/runtime/bus/topics.go).
const PAST_TENSE = new Set(
  (
    "started ended succeeded failed canceled snoozed received sent applied selected " +
    "evaluated installed downloaded released tripped opened closed half_opened paid " +
    "made built read set put hit lost found won timed_out"
  ).split(" "),
);

/** Checks a name as Kit builds it: four segments, the action past tense. */
export function validateTopic(topic: string): void {
  if (topic === "") throw new Error("topic is empty (expected source.category.object.action)");
  const parts = topic.split(".");
  if (parts.length !== 4) {
    throw new Error(
      `topic ${quote(topic)} has ${parts.length} segments; expected 4 (source.category.object.action)`,
    );
  }
  parts.forEach((part, i) => {
    if (part === "") throw new Error(`topic ${quote(topic)} has empty segment at position ${i}`);
    if (!/^[a-z0-9_]+$/.test(part)) {
      throw new Error(
        `topic ${quote(topic)} segment ${quote(part)} must be lowercase letters, digits, or underscores`,
      );
    }
  });
  const action = parts[3]!;
  if (!action.endsWith("ed") && !PAST_TENSE.has(action)) {
    throw new Error(
      `topic ${quote(topic)} action segment ${quote(action)} is not past-tense (e.g. "started", "created")`,
    );
  }
}

const ESCAPES: Record<string, string> = {
  "\x07": "\\a",
  "\b": "\\b",
  "\f": "\\f",
  "\n": "\\n",
  "\r": "\\r",
  "\t": "\\t",
  "\v": "\\v",
  "\\": "\\\\",
};

function escapeRune(r: string, delimiter: string): string {
  if (r === delimiter) return `\\${r}`;
  const named = ESCAPES[r];
  if (named !== undefined) return named;
  if (r === " " || /[\p{L}\p{M}\p{N}\p{P}\p{S}]/u.test(r)) return r;
  const code = r.codePointAt(0)!;
  const hex = (n: number): string => code.toString(16).padStart(n, "0");
  if (code < 0x80) return `\\x${hex(2)}`;
  return code < 0x10000 ? `\\u${hex(4)}` : `\\U${hex(8)}`;
}

/** Go's %q for strings: the error texts are a cross-language contract. */
export function quote(s: string): string {
  return `"${Array.from(s, (r) => escapeRune(r, '"')).join("")}"`;
}

function quoteRune(r: string): string {
  return `'${escapeRune(r, "'")}'`;
}
