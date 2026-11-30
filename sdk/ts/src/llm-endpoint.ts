/**
 * Where credentials may go: URI redaction, endpoint parsing, the
 * plain-http and trusted-origin gates, and adapter declarations.
 * Re-exported from `@hop-top/kit/llm`; mirrors Go `llm` (`RedactURI`,
 * `CheckKeyEndpoint`, `CredentialsTrusted`).
 *
 * @internal
 */

import { KeyEndpointError } from "./llm-errors";
import { providerBlock, readLLMFile } from "./llm-file";
import { isLoopback } from "./netpolicy";

// ─── Redaction ───────────────────────────────────────────────────────────────

const REDACTED = "REDACTED";

/**
 * Masks the credentials in a provider URI or URL: the value of every
 * credential-named query param (`api_key`, `key`, `*_token`, ...) and
 * userinfo before an `@`. Tolerates malformed input; a `name@version`
 * model id is kept.
 */
export function redactURI(raw: string): string {
  let out = "";
  for (;;) {
    const m = /[?&]/.exec(raw);
    if (!m) return out + redactSegment(raw);
    out += redactSegment(raw.slice(0, m.index)) + m[0];
    raw = raw.slice(m.index + 1);
  }
}

function redactSegment(seg: string): string {
  const eq = seg.indexOf("=");
  if (eq < 0) return redactUserinfo(seg, false);
  const k = seg.slice(0, eq);
  const v = seg.slice(eq + 1);
  if (k.includes("://")) return redactUserinfo(seg, false);
  if (credentialParam(k)) return v === "" ? seg : `${k}=${REDACTED}`;
  return `${k}=${redactUserinfo(v, true)}`;
}

function redactUserinfo(s: string, strict: boolean): string {
  let start = 0;
  let scheme = "";
  const i = s.indexOf("://");
  if (i >= 0) {
    start = i + 3;
    scheme = s.slice(0, i).toLowerCase();
  }
  const rest = s.slice(start);
  let end = rest.indexOf("/");
  const hasPath = end >= 0;
  if (!hasPath) end = rest.length;
  const at = rest.slice(0, end).lastIndexOf("@");
  if (at <= 0) return s;
  const credential =
    strict ||
    scheme === "http" ||
    scheme === "https" ||
    (hasPath && start > 0) ||
    rest.slice(0, at).includes(":");
  if (!credential) return s; // a "name@version" model id
  return s.slice(0, start) + REDACTED + rest.slice(at);
}

const CREDENTIAL_NAMES = new Set([
  "key", "apikey", "token", "secret", "password", "passwd", "pwd",
  "auth", "authorization", "signature", "sig", "credential", "credentials",
]);
const CREDENTIAL_SUFFIXES = [
  "_key", "apikey", "_token", "_secret", "_password",
  "_signature", "_credential", "_credentials",
];

/** @internal Whether a param named `name` carries a credential. */
export function credentialParam(name: string): boolean {
  try {
    name = decodeURIComponent(name.replace(/\+/g, " "));
  } catch {
    // keep the raw name
  }
  name = name.trim().toLowerCase().replace(/-/g, "_");
  if (CREDENTIAL_NAMES.has(name)) return true;
  return CREDENTIAL_SUFFIXES.some((s) => name.endsWith(s));
}

/**
 * Returns `msg` with every secret replaced by `REDACTED`. Blank secrets
 * are ignored.
 */
export function scrubSecrets(msg: string, secrets: readonly string[]): string {
  for (const s of secrets) {
    if (s.trim() !== "") msg = msg.split(s).join(REDACTED);
  }
  return msg;
}

// ─── Endpoints ───────────────────────────────────────────────────────────────

/** @internal */
export interface Endpoint {
  scheme: string;
  host: string;
  port: string;
}

/**
 * Parses `raw` for a credential check with the WHATWG URL parser fetch
 * uses. Undefined, and no credential may go to `raw`, when it does not
 * parse, has no host, or carries userinfo, a backslash, a
 * percent-escape, whitespace or a control character: forms where
 * parsers disagree on the host.
 */
export function parseEndpoint(raw: string): Endpoint | undefined {
  if (/[\\%]/.test(raw) || /[\u0000- \u007f\s]/.test(raw)) {
    return undefined;
  }
  let u: URL;
  try {
    u = new URL(raw);
  } catch {
    return undefined;
  }
  const authority = raw.slice(raw.indexOf("//") + 2).split(/[/?#]/)[0] ?? "";
  if (!u.host || !u.hostname || u.username || u.password || authority.includes("@")) {
    return undefined;
  }
  const scheme = u.protocol.replace(/:$/, "").toLowerCase();
  let port = u.port;
  if (port === "") {
    if (scheme === "https") port = "443";
    else if (scheme === "http") port = "80";
  }
  return { scheme, host: u.hostname.toLowerCase(), port };
}

/** @internal */
export function origin(e: Endpoint): string {
  return `${e.scheme}://${e.host}:${e.port}`;
}

/** @internal A key that is empty or only whitespace: no key. */
export function blankKey(key: string | undefined): boolean {
  return (key ?? "").trim() === "";
}

/**
 * Throws a {@link KeyEndpointError} for a non-blank `key` bound for a
 * malformed endpoint, or over plain http to a host other than loopback.
 * Adapters call it on the base URL they settle on.
 */
export function checkKeyEndpoint(
  scheme: string,
  key: string | undefined,
  baseURL: string
): void {
  if (blankKey(key) || baseURL === "") return;
  const e = parseEndpoint(baseURL);
  if (!e) {
    throw new KeyEndpointError(scheme, redactURI(baseURL), { malformed: true });
  }
  if (e.scheme === "http" && !isLoopback(e.host)) {
    throw new KeyEndpointError(scheme, redactURI(baseURL), { insecure: true });
  }
}

// ─── Declarations ────────────────────────────────────────────────────────────

/**
 * A scheme's credential: the variables holding its key, highest
 * precedence first. `optional` marks a key a provider runs without
 * (a local runtime): `LLM_API_KEY` is then not lent to it. No
 * `envVars` and `optional` is a scheme that takes no key at all.
 */
export interface ProviderKey {
  envVars: string[];
  optional?: boolean;
}

/**
 * What an adapter states about its scheme: the endpoints credentials
 * kit resolved itself may go to (see {@link credentialsTrusted}), and
 * its credential when the `<SCHEME>_API_KEY` convention does not fit.
 */
export interface Declaration {
  endpoints?: string[];
  key?: ProviderKey;
  /** The scheme's default endpoint; see {@link keyBoundToDefault}. */
  baseURL?: string;
  /**
   * Makes the scheme's ambient credentials (its provider variables and
   * `LLM_API_KEY`) belong to {@link baseURL} alone. When the URI names
   * another endpoint (a host or `base_url` param), or `LLM_BASE_URL` or
   * the llm.yaml block's `base_url` does, none of them is lent: only a
   * key the caller set for that endpoint resolves, namely the URI's
   * `api_key`, llm.yaml `api_key`, or the variable llm.yaml
   * `api_key_env` names. No key then is no error: a compatible server
   * may take none. An endpoint sharing `baseURL`'s origin counts as the
   * default; one that does not parse counts as custom. Needs
   * `baseURL`; set it for adapters whose hosted key must not reach a
   * self-hosted compatible server.
   */
  keyBoundToDefault?: boolean;
}

const declarations = new Map<string, Declaration>();
const registered = new Set<string>();

/** @internal Records that `scheme` has an adapter; `register` calls it. */
export function setDeclaration(scheme: string, decl?: Declaration): void {
  registered.add(scheme);
  if (decl) declarations.set(scheme, decl);
}

/** @internal */
export function clearDeclarations(): void {
  declarations.clear();
  registered.clear();
}

/** The declaration `scheme` registered with, if any. */
export function declarationOf(scheme: string): Declaration | undefined {
  return declarations.get(scheme);
}

/** @internal Whether an adapter is registered for `scheme`. */
export function isRegistered(scheme: string): boolean {
  return registered.has(scheme);
}

/**
 * Reports whether credentials kit resolved itself, not taken from the
 * URI (an env or llm.yaml key, a bearer token, a workspace header), may
 * go to `baseURL` for `scheme`: it is loopback, or shares an origin
 * with the scheme's declared endpoints, its llm.yaml `base_url`,
 * `LLM_BASE_URL` or one of `extra` (the adapter's default endpoint and
 * its own base URL variable). Every credential path decides here.
 */
export function credentialsTrusted(
  scheme: string,
  baseURL: string,
  ...extra: string[]
): boolean {
  return trustedOrigin(scheme, baseURL, extra, true);
}

/**
 * @internal {@link credentialsTrusted}; `ambient` false (hermetic)
 * consults neither `LLM_BASE_URL` nor llm.yaml.
 */
export function trustedOrigin(
  scheme: string,
  baseURL: string,
  extra: readonly string[],
  ambient: boolean
): boolean {
  const e = parseEndpoint(baseURL);
  if (!e) return false;
  if (isLoopback(e.host)) return true;
  const decl = declarations.get(scheme);
  const trusted = [...(decl?.baseURL ? [decl.baseURL] : []), ...(decl?.endpoints ?? []), ...extra];
  if (ambient) {
    const file = providerBlock(readLLMFile(), scheme)?.baseURL;
    if (file) trusted.push(file);
    const env = process.env["LLM_BASE_URL"];
    if (env) trusted.push(env);
  }
  return trusted.some((t) => {
    const te = t ? parseEndpoint(t) : undefined;
    return te !== undefined && origin(te) === origin(e);
  });
}
