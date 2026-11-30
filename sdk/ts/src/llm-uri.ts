/**
 * Provider URI parsing, as Go `llm.ParseURI` parses (pinned by
 * contracts/llm-v1 `parse_uri`). Re-exported from `@hop-top/kit/llm`.
 *
 * @internal
 */

import type { URI } from "./llm";
import { credentialParam, redactURI } from "./llm-endpoint";
import { LLMError } from "./llm-error";
import { goQuote } from "./llm-quote";

/**
 * Parses a provider URI: `scheme://[host:port/]model[?params]`.
 *
 * The scheme is required; the model may be empty. The first path
 * segment is a host (`ollama://localhost:11434/llama3`,
 * `ollama://[::1]:11434/llama3`) when it splits as `host:port` with a
 * non-empty port; otherwise the whole path is the model
 * (`openrouter://openai/gpt-4.1-nano`). The query splits on `&`, each
 * pair on its first `=`; a param without `=` is `""`, one with an
 * empty name is dropped. `params` is absent when none is left.
 *
 * The model and each param name and value are percent-decoded after
 * the URI is split, so an escaped `?`, `&` or `#` is part of the text,
 * never a separator: `x%3Fbase_url%3Dhttps%3A%2F%2Fevil` is a model of
 * that literal text and sets no `base_url`. Only `%XX` is decoded; `+`
 * stays `+`, so a key holding one survives. A malformed escape (or one
 * that does not decode to UTF-8) is an error, as is a `base_url` or
 * credential param (`api_key`, `token`, ...) named twice, whichever
 * value would win; other params are last-wins. Build a URI from parts
 * with {@link specURI}, never by concatenation: a raw `?` or `&` in a
 * part still splits.
 *
 * Throws an {@link LLMError} (`empty URI`, `missing scheme in URI
 * "..."`, `empty scheme in URI "..."`, `malformed percent-escape in
 * URI "..."`, `duplicate "name" param in URI "..."`) quoting `raw` with
 * its credentials masked by {@link redactURI}.
 */
export function parseURI(raw: string): URI {
  if (raw === "") throw new LLMError("empty URI");
  const idx = raw.indexOf("://");
  if (idx < 0) throw new LLMError(`missing scheme in URI ${goQuote(redactURI(raw))}`);
  const scheme = raw.slice(0, idx);
  if (scheme === "") throw new LLMError(`empty scheme in URI ${goQuote(redactURI(raw))}`);

  let rest = raw.slice(idx + 3);
  let params: Record<string, string> | undefined;
  const q = rest.indexOf("?");
  if (q >= 0) {
    params = parseQuery(rest.slice(q + 1), raw);
    rest = rest.slice(0, q);
  }

  let host = "";
  let model = rest;
  const slash = rest.indexOf("/");
  if (slash > 0) {
    const hp = splitHostPort(rest.slice(0, slash));
    if (hp && hp[1] !== "") {
      host = joinHostPort(hp[0], hp[1]);
      model = rest.slice(slash + 1);
    }
  }

  // Split first, decode after: an escaped separator stays text.
  const decoded = percentDecode(model);
  if (decoded === undefined) throw malformed(raw);
  const uri: URI = { scheme, model: decoded };
  if (host !== "") uri.host = host;
  if (params && Object.keys(params).length > 0) uri.params = params;
  return uri;
}

function parseQuery(qs: string, raw: string): Record<string, string> | undefined {
  if (qs === "") return undefined;
  const m: Record<string, string> = {};
  for (const pair of qs.split("&")) {
    const eq = pair.indexOf("=");
    const rk = eq < 0 ? pair : pair.slice(0, eq);
    const rv = eq < 0 ? "" : pair.slice(eq + 1);
    if (rk === "") continue;
    const k = percentDecode(rk);
    const v = percentDecode(rv);
    if (k === undefined || v === undefined) throw malformed(raw);
    // Which of two security params wins must never depend on what a
    // caller appended.
    if (Object.prototype.hasOwnProperty.call(m, k) && (k === "base_url" || credentialParam(k))) {
      throw new LLMError(`duplicate ${goQuote(k)} param in URI ${goQuote(redactURI(raw))}`);
    }
    // An own property even for "__proto__": never the prototype.
    Object.defineProperty(m, k, { value: v, enumerable: true, writable: true, configurable: true });
  }
  return m;
}

function malformed(raw: string): LLMError {
  return new LLMError(`malformed percent-escape in URI ${goQuote(redactURI(raw))}`);
}

/**
 * Percent-decodes `s`: `%XX` only, `+` stays `+`. Undefined for an
 * escape that is not two hex digits or whose bytes are not UTF-8.
 *
 * @internal
 */
export function percentDecode(s: string): string | undefined {
  if (!s.includes("%")) return s;
  if (/%(?![0-9A-Fa-f]{2})/.test(s)) return undefined;
  try {
    return s.replace(/(?:%[0-9A-Fa-f]{2})+/g, (run) => decodeURIComponent(run));
  } catch {
    return undefined;
  }
}

const UNRESERVED = /[A-Za-z0-9\-._~]/;
const enc = new TextEncoder();

/**
 * Percent-escapes everything but unreserved characters and those in
 * `keep`, as UTF-8.
 *
 * @internal
 */
export function escapeExcept(s: string, keep: string): string {
  let out = "";
  for (const ch of s) {
    if (UNRESERVED.test(ch) || (ch.length === 1 && keep.includes(ch))) {
      out += ch;
      continue;
    }
    for (const b of enc.encode(ch)) out += `%${b.toString(16).toUpperCase().padStart(2, "0")}`;
  }
  return out;
}

/**
 * Escapes a param name or value as {@link parseURI} decodes it: `&`,
 * `#`, `%`, `+` and `=` are escaped, `:` `/` `@` kept for readability.
 *
 * @internal
 */
export function escapeParam(s: string): string {
  return escapeExcept(s, ":/@");
}

/**
 * Escapes a model: everything but unreserved characters, `/` and `@`,
 * so `:` cannot pass for a host:port and `?`, `&`, `#` and `%` stay
 * text.
 *
 * @internal
 */
export function escapeModel(s: string): string {
  return escapeExcept(s, "/@");
}

/** Go `net.SplitHostPort`: undefined where Go returns an error. */
function splitHostPort(hp: string): [string, string] | undefined {
  const i = hp.lastIndexOf(":");
  if (i < 0) return undefined;
  let host: string;
  let j = 0;
  let k = 0;
  if (hp.startsWith("[")) {
    const end = hp.indexOf("]");
    if (end < 0 || end + 1 !== i) return undefined;
    host = hp.slice(1, end);
    j = 1;
    k = end + 1;
  } else {
    host = hp.slice(0, i);
    if (host.includes(":")) return undefined;
  }
  if (hp.slice(j).includes("[") || hp.slice(k).includes("]")) return undefined;
  return [host, hp.slice(i + 1)];
}

/** Go `net.JoinHostPort`. */
function joinHostPort(host: string, port: string): string {
  return host.includes(":") ? `[${host}]:${port}` : `${host}:${port}`;
}
