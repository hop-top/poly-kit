/**
 * A provider named by its parts, not by a URI string: Go `llm.Spec`.
 * Re-exported from `@hop-top/kit/llm`.
 *
 * @internal
 */

import type { ResolvedConfig } from "./llm";
import { loadConfig, type LoadOptions } from "./llm-config";
import { LLMError } from "./llm-error";
import { escapeModel, escapeParam } from "./llm-uri";
import { goQuote } from "./llm-quote";

/**
 * A provider named by its parts. Building `"scheme://" + model +
 * "?base_url=" + u` by hand lets a model name holding `?` or `&` add
 * params of its own, among them a `base_url` that takes the API key to
 * another host. A Spec keeps each part where it is: {@link specURI}
 * escapes them, and `resolveSpec` and {@link loadConfigSpec} then run
 * the same pipeline, with the same guards (key endpoint, hosted key
 * bound to its default endpoint, base URL checks), as the URI they
 * stand for.
 */
export interface Spec {
  scheme: string;
  /** The model; absent or empty for none. */
  model?: string;
  /** The `base_url` param; absent or empty for the provider's own. */
  baseURL?: string;
  /** The `api_key` param; absent or empty to resolve it as `applyAPIKey` does. */
  apiKey?: string;
  /**
   * The other params. `base_url` and `api_key` belong in `baseURL` and
   * `apiKey`: naming either here is an error.
   */
  params?: Record<string, string>;
}

const SCHEME = /^[A-Za-z0-9\-._+]+$/;

/**
 * Renders `s` as an escaped provider URI that `parseURI` reads back as
 * the same parts. It holds the key when `apiKey` is set: never log it
 * (see `redactURI`). Throws an {@link LLMError} for an empty or invalid
 * scheme and for an empty, `base_url` or `api_key` param name; the
 * error never carries the key.
 */
export function specURI(s: Spec): string {
  if (!s.scheme) throw new LLMError("llm: spec: empty scheme");
  if (!SCHEME.test(s.scheme)) {
    throw new LLMError(`llm: spec: invalid scheme ${goQuote(s.scheme)}`);
  }
  const names = Object.keys(s.params ?? {});
  for (const k of names) {
    if (k === "") throw new LLMError("llm: spec: empty param name");
    if (k === "base_url") throw new LLMError("llm: spec: set base_url in baseURL, not params");
    if (k === "api_key") throw new LLMError("llm: spec: set api_key in apiKey, not params");
  }

  const q: string[] = [];
  const add = (k: string, v: string): void => {
    q.push(`${escapeParam(k)}=${escapeParam(v)}`);
  };
  // Byte order, as Go sorts.
  names.sort((a, b) => Buffer.compare(Buffer.from(a), Buffer.from(b)));
  for (const k of names) add(k, s.params![k]!);
  if (s.baseURL) add("base_url", s.baseURL);
  if (s.apiKey) add("api_key", s.apiKey);

  const uri = `${s.scheme}://${escapeModel(s.model ?? "")}`;
  return q.length > 0 ? `${uri}?${q.join("&")}` : uri;
}

/**
 * {@link loadConfig} for a {@link Spec}. A Spec with no scheme is not
 * the default provider: it is an error.
 */
export function loadConfigSpec(s: Spec, opts: LoadOptions = {}): ResolvedConfig {
  return loadConfig(specURI(s), opts);
}
