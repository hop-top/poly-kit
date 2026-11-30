"""
hop_top_kit.llm_config — provider URI parsing and configuration loading
for :mod:`hop_top_kit.llm`, which re-exports :func:`parse_uri`,
:func:`load_config` and :func:`apply_api_key`, and the typed :class:`Spec`
with :func:`resolve_spec` and :func:`load_config_spec`.

URIs parse as Go ``ParseURI`` (pinned by ``contracts/llm-v1``,
``parse_uri``). A key resolves from the URI's ``api_key`` param,
``LLM_API_KEY``, llm.yaml ``providers.<scheme>.api_key``, the variable its
``api_key_env`` names or ``<SCHEME>_API_KEY``, and goes only where kit trusts
it to (``key_endpoint``). A scheme registered ``key_bound_to_default`` lends
its ambient keys to its default endpoint alone.
"""

from __future__ import annotations

import os
import re
from collections.abc import Mapping
from dataclasses import dataclass, field
from typing import Any
from urllib.parse import quote, unquote

import yaml

from hop_top_kit import llm
from hop_top_kit.llm import (
    URI,
    KeyEndpointError,
    LLMError,
    ProviderConfig,
    ResolvedConfig,
    _go_quote,
    declared_endpoints,
    resolve,
)
from hop_top_kit.llm_endpoint import (
    check_key_endpoint,
    credential_param,
    credentials_trusted,
    is_blank,
    parse_endpoint,
    redact_uri,
)
from hop_top_kit.xdg import config_dir

__all__ = ["Spec", "apply_api_key", "load_config", "load_config_spec", "parse_uri", "resolve_spec"]


def parse_uri(raw: str) -> URI:
    """Parse a provider URI: ``scheme://[host:port/]model[?params]``.

    ``openai://gpt-4?temperature=0.5``, ``ollama://localhost:11434/llama3``
    (host form: a ``host:port`` before the first slash, found on the raw
    text) and slash-containing models (``openrouter://openai/gpt-4.1-nano``).

    The URI is split first; the model and each param name and value are
    percent-decoded after, so an escaped ``?``, ``&`` or ``#`` is text,
    never a separator: ``x%3Fbase_url%3Dhttps%3A%2F%2Fevil`` is a model of
    that literal text and sets no ``base_url``. Only ``%XX`` decodes;
    ``+`` stays ``+``, so a key holding one survives. A malformed escape
    is an error, as is a ``base_url`` or credential param (``api_key``,
    ``token``, ...) named twice, whatever its spelling; other repeats
    keep the last. A param without ``=`` is ``""``. Build a URI from parts
    with :meth:`Spec.uri`, never by concatenation: a raw ``?`` or ``&``
    in a part still splits.

    Errors quote *raw* with credentials masked. Go ``ParseURI``, pinned
    by ``contracts/llm-v1`` (``parse_uri``).
    """
    if not raw:
        raise LLMError("empty URI")
    idx = raw.find("://")
    if idx < 0:
        raise LLMError(f"missing scheme in URI {_go_quote(redact_uri(raw))}")
    scheme = raw[:idx]
    if not scheme:
        raise LLMError(f"empty scheme in URI {_go_quote(redact_uri(raw))}")
    rest = raw[idx + 3 :]
    params: dict[str, str] = {}
    q = rest.find("?")
    if q >= 0:
        try:
            params = _parse_query(rest[q + 1 :])
        except _QueryError as e:
            raise LLMError(f"{e} in URI {_go_quote(redact_uri(raw))}") from None
        rest = rest[:q]
    host, model = "", rest
    slash = rest.find("/")
    if slash > 0:
        hp = _split_host_port(rest[:slash])
        if hp is not None and hp[1]:
            h, port = hp
            host = f"[{h}]:{port}" if ":" in h else f"{h}:{port}"
            model = rest[slash + 1 :]
    # Split first, decode after: an escaped separator stays text.
    dm = _unescape(model)
    if dm is None:
        raise LLMError(f"{_MALFORMED} in URI {_go_quote(redact_uri(raw))}")
    return URI(scheme=scheme, model=dm, host=host, params=params)


_MALFORMED = "malformed percent-escape"
_HEX2 = re.compile(r"%[0-9A-Fa-f]{2}")


class _QueryError(Exception):
    pass


def _unescape(s: str) -> str | None:
    """Go ``url.PathUnescape``: ``%XX`` decodes, ``+`` stays; ``None`` for
    a ``%`` not followed by two hex digits (or text that is not UTF-8
    once decoded, which a Python ``str`` cannot hold)."""
    if "%" not in s:
        return s
    i = s.find("%")
    while i >= 0:
        if not _HEX2.fullmatch(s, i, i + 3):
            return None
        i = s.find("%", i + 3)
    try:
        return unquote(s, errors="strict")
    except UnicodeDecodeError:
        return None


def _parse_query(q: str) -> dict[str, str]:
    """Split ``k=v&k2=v2`` into a dict, percent-decoding names and values.
    A ``base_url`` or credential param named twice is an error: which one
    wins must never depend on what a caller appended."""
    m: dict[str, str] = {}
    for pair in q.split("&") if q else []:
        rk, _, rv = pair.partition("=")
        if not rk:
            continue
        k, v = _unescape(rk), _unescape(rv)
        if k is None or v is None:
            raise _QueryError(_MALFORMED)
        if k in m and (k == "base_url" or credential_param(k)):
            raise _QueryError(f"duplicate {_go_quote(k)} param")
        m[k] = v
    return m


def _split_host_port(hp: str) -> tuple[str, str] | None:
    """Go ``net.SplitHostPort``: ``None`` where Go returns an error."""
    i = hp.rfind(":")
    if i < 0:
        return None
    if hp.startswith("["):
        end = hp.find("]")
        if end < 0 or end + 1 != i:
            return None
        host, j, k = hp[1:end], 1, end + 1
    else:
        host = hp[:i]
        if ":" in host:
            return None
        j = k = 0
    if "[" in hp[j:] or "]" in hp[k:]:
        return None
    return host, hp[i + 1 :]


def _env_key_name(scheme: str) -> str:
    """The provider key variable for *scheme*: ``<SCHEME>_API_KEY``."""
    return scheme.upper().replace("-", "_").replace(".", "_") + "_API_KEY"


def _resolve_key(parsed: URI, section: dict[str, Any]) -> tuple[str, bool]:
    """The key for *parsed* and whether the URI itself carried it.

    Order: the URI's ``api_key`` param, ``LLM_API_KEY``, llm.yaml
    ``providers.<scheme>.api_key``, the variable its ``api_key_env``
    names, then ``<SCHEME>_API_KEY``. A blank value counts as unset.

    For a scheme declaring ``key_bound_to_default`` whose request goes to
    a custom endpoint (:func:`_custom_endpoint`), the ambient keys
    (``LLM_API_KEY``, ``<SCHEME>_API_KEY``) are not lent: only the
    URI's ``api_key``, llm.yaml ``api_key`` and ``api_key_env`` apply, and
    no key is no error.
    """
    v = parsed.params.get("api_key", "")
    if not is_blank(v):
        return v, True
    yaml_key = str(section.get("api_key", "") or "")
    env_name = str(section.get("api_key_env", "") or "").strip()
    named = os.environ.get(env_name, "") if env_name else ""
    if _custom_endpoint(parsed, section):
        cands = (yaml_key, named)
    else:
        cands = (
            os.environ.get("LLM_API_KEY", ""),
            yaml_key,
            named,
            os.environ.get(_env_key_name(parsed.scheme), ""),
        )
    for cand in cands:
        if not is_blank(cand):
            return cand, False
    return "", False


def _custom_endpoint(parsed: URI, section: dict[str, Any]) -> bool:
    """Whether a bound scheme's request goes to an endpoint other than its
    default: the one the URI names (``base_url`` param, else host), else
    ``LLM_BASE_URL``, else the llm.yaml block's ``base_url``, the order
    :func:`load_config` applies them. Origins are compared; an endpoint
    that does not parse is custom. Go ``keyPlan.customEndpoint``."""
    default = llm.key_bound_base_url(parsed.scheme)
    if not default:
        return False
    cand = (
        _uri_endpoint(parsed)
        or os.environ.get("LLM_BASE_URL", "")
        or str(section.get("base_url", "") or "")
    )
    if not cand:
        return False
    c, d = parse_endpoint(cand), parse_endpoint(default)
    return c is None or d is None or c.origin != d.origin


def _uri_endpoint(u: URI) -> str:
    """The endpoint a URI itself names: its ``base_url`` param, else its host."""
    if u.params.get("base_url"):
        return u.params["base_url"]
    return f"http://{u.host}" if u.host else ""


def _guard_key_endpoint(parsed: URI, key: str, from_uri: bool, file_base: str) -> None:
    """Refuse *key* for the endpoint the URI names unless kit may send it
    there: a URI's own key goes to any https host; any other key only to
    loopback or an origin the adapter declares, llm.yaml ``base_url`` or
    ``LLM_BASE_URL``. Plain http to a remote host is refused whatever the
    key's source."""
    endpoint = _uri_endpoint(parsed)
    if is_blank(key) or not endpoint:
        return
    check_key_endpoint(parsed.scheme, key, endpoint)
    if from_uri:
        return
    trusted = [*declared_endpoints(parsed.scheme), file_base, os.environ.get("LLM_BASE_URL", "")]
    if not credentials_trusted(endpoint, trusted):
        raise KeyEndpointError(parsed.scheme, redact_uri(endpoint))


def _drop_blank_uri_key(u: URI) -> None:
    if "api_key" in u.params and is_blank(u.params["api_key"]):
        del u.params["api_key"]


def load_config(uri: str = "", *, hermetic: bool = False) -> ResolvedConfig:
    """Load LLM configuration from env vars, YAML file, or explicit *uri*.

    Resolution order (first wins per field):
    1. Explicit *uri* argument (its ``api_key`` and ``base_url`` params
       and host form included)
    2. ``LLM_PROVIDER`` / ``LLM_API_KEY`` / ``LLM_BASE_URL`` / ``LLM_FALLBACK``
    3. ``{xdg.config_dir("hop")}/llm.yaml``
    4. ``<SCHEME>_API_KEY`` (the key only)

    Raises :class:`KeyEndpointError` when the key may not go where the
    configuration points (see :func:`_guard_key_endpoint`).

    *hermetic* reads nothing ambient: no environment variable and no
    llm.yaml. The config is *uri* alone (required): its model, params,
    ``api_key`` and ``base_url`` params and host form; no fallbacks. The
    result carries :attr:`ResolvedConfig.hermetic` for the adapter.
    """
    if hermetic:
        return _hermetic_config(uri)
    yaml_data = _load_yaml_config()

    raw_uri = uri or os.environ.get("LLM_PROVIDER", "") or yaml_data.get("default", "")
    if not raw_uri:
        raise LLMError("no LLM provider configured (set LLM_PROVIDER env or provide a URI)")

    parsed = parse_uri(raw_uri)
    _drop_blank_uri_key(parsed)

    # Look up per-provider config from YAML ``providers`` dict.
    providers_map: dict[str, Any] = yaml_data.get("providers", {}) or {}
    prov_section = providers_map.get(parsed.scheme, {}) or {}
    file_base = str(prov_section.get("base_url", "") or "")

    api_key, from_uri = _resolve_key(parsed, prov_section)
    _guard_key_endpoint(parsed, api_key, from_uri, file_base)

    # Base URL: the URI's own choice outranks the environment, which
    # outranks the file.
    base_url = os.environ.get("LLM_BASE_URL", "") or file_base
    if parsed.host:
        base_url = f"http://{parsed.host}"
    if "base_url" in parsed.params:
        base_url = parsed.params["base_url"]
    check_key_endpoint(parsed.scheme, api_key, base_url)

    fallback_env = os.environ.get("LLM_FALLBACK", "")
    if fallback_env:
        fallbacks = [f.strip() for f in fallback_env.split(",") if f.strip()]
    else:
        fallbacks = yaml_data.get("fallback", []) or []

    provider_cfg = ProviderConfig(
        api_key=api_key,
        base_url=base_url,
        model=parsed.model,
        params=dict(parsed.params),
    )

    return ResolvedConfig(uri=parsed, provider=provider_cfg, fallbacks=fallbacks)


def _hermetic_config(uri: str) -> ResolvedConfig:
    """:func:`load_config` from *uri* alone, as Go ``Resolve`` builds it."""
    if not uri:
        raise LLMError("no LLM provider URI (a hermetic config reads no LLM_PROVIDER or llm.yaml)")
    parsed = parse_uri(uri)
    _drop_blank_uri_key(parsed)
    base_url = f"http://{parsed.host}" if parsed.host else ""
    base_url = parsed.params.get("base_url", base_url)
    api_key = parsed.params.get("api_key", "")
    # A key never crosses the network in clear.
    check_key_endpoint(parsed.scheme, api_key, base_url)
    return ResolvedConfig(
        uri=parsed,
        provider=ProviderConfig(
            api_key=api_key, base_url=base_url, model=parsed.model, params=dict(parsed.params)
        ),
        hermetic=True,
    )


def apply_api_key(uri: str) -> str:
    """Return *uri* carrying the key kit resolves for it, as an
    ``api_key`` param, after the same endpoint guard as
    :func:`load_config`.

    A URI with its own non-blank ``api_key``, or for which no key
    resolves, comes back unchanged (a blank ``api_key`` param is
    dropped). The key is added percent-escaped. Go ``ApplyAPIKey`` without
    a secret store.
    """
    try:
        parsed = parse_uri(uri)
    except LLMError:
        # parse_uri quotes its input, which may carry a key.
        raise LLMError("llm: apply API key: provider URI must be scheme://model") from None
    if "api_key" in parsed.params and is_blank(parsed.params["api_key"]):
        uri = _strip_param(uri, "api_key")
        del parsed.params["api_key"]
    section = (_load_yaml_config().get("providers", {}) or {}).get(parsed.scheme, {}) or {}
    key, from_uri = _resolve_key(parsed, section)
    _guard_key_endpoint(parsed, key, from_uri, str(section.get("base_url", "") or ""))
    if from_uri or not key:
        return uri
    # The key travels escaped: parse_uri decodes it, so one holding a
    # separator or a "%" arrives intact.
    return f"{uri}{'&' if '?' in uri else '?'}api_key={_escape_param(key)}"


def _strip_param(raw: str, name: str) -> str:
    """*raw* without any param whose decoded name is *name*; the ``?`` goes
    too when nothing is left."""
    s = raw.find("://")
    q = raw.find("?", s + 3) if s >= 0 else -1
    if q < 0:
        return raw
    kept = []
    for p in raw[q + 1 :].split("&"):
        k = p.partition("=")[0]
        dk = _unescape(k)
        if (k if dk is None else dk) != name:
            kept.append(p)
    return f"{raw[:q]}?{'&'.join(kept)}" if kept else raw[:q]


def _load_yaml_config() -> dict[str, Any]:
    """Read ``{xdg.config_dir("hop")}/llm.yaml`` if it exists."""
    cfg_path = os.path.join(config_dir("hop"), "llm.yaml")
    if not os.path.isfile(cfg_path):
        return {}
    with open(cfg_path) as fh:
        data = yaml.safe_load(fh)
    return data if isinstance(data, dict) else {}


# ---------------------------------------------------------------------------
# Spec
# ---------------------------------------------------------------------------


def _escape_model(s: str) -> str:
    """Percent-escape all but unreserved characters, ``/`` and ``@``, so
    ``:`` cannot pass for a host:port and ``?``, ``&``, ``#`` and ``%``
    stay text."""
    return quote(s, safe="/@")


def _escape_param(s: str) -> str:
    """Percent-escape a param name or value as :func:`parse_uri` decodes
    it: ``&``, ``#``, ``%``, ``+`` and ``=`` are escaped, ``:`` ``/`` ``@``
    kept for readability."""
    return quote(s, safe=":/@")


def _scheme_ok(c: str) -> bool:
    return c.isascii() and (c.isalnum() or c in "-._+")


@dataclass(frozen=True)
class Spec:
    """A provider named by its parts, not by a URI string.

    Building ``"scheme://" + model + "?base_url=" + u`` by hand lets a
    model name holding ``?`` or ``&`` add params of its own, among them a
    ``base_url`` that takes the API key to another host. A ``Spec`` keeps
    each part where it is: :meth:`uri` escapes them, and
    :func:`resolve_spec` and :func:`load_config_spec` run the same
    pipeline, with the same guards (key endpoint, base URL checks), as
    the URI they stand for. Go ``Spec``.

    *base_url* is the ``base_url`` param (empty: the provider's own);
    *api_key* the ``api_key`` param (empty: resolve it as
    :func:`apply_api_key` does). *params* are the other params: naming
    ``base_url`` or ``api_key`` there is an error.
    """

    scheme: str = ""
    model: str = ""
    base_url: str = ""
    api_key: str = ""
    params: Mapping[str, str] = field(default_factory=dict)

    def uri(self) -> str:
        """Render as an escaped provider URI that :func:`parse_uri` reads
        back as the same parts. It holds the key when *api_key* is set:
        never log it (see :func:`redact_uri`)."""
        if not self.scheme:
            raise LLMError("llm: spec: empty scheme")
        if not all(_scheme_ok(c) for c in self.scheme):
            raise LLMError(f"llm: spec: invalid scheme {_go_quote(self.scheme)}")
        for k in self.params:
            if k == "":
                raise LLMError("llm: spec: empty param name")
            if k == "base_url":
                raise LLMError("llm: spec: set base_url in base_url, not params")
            if k == "api_key":
                raise LLMError("llm: spec: set api_key in api_key, not params")
        pairs = [(k, self.params[k]) for k in sorted(self.params, key=_utf8)]
        if self.base_url:
            pairs.append(("base_url", self.base_url))
        if self.api_key:
            pairs.append(("api_key", self.api_key))
        uri = f"{self.scheme}://{_escape_model(self.model)}"
        if pairs:
            uri += "?" + "&".join(f"{_escape_param(k)}={_escape_param(v)}" for k, v in pairs)
        return uri


def _utf8(s: str) -> bytes:
    """Sort key: byte order, as Go sorts strings."""
    return s.encode("utf-8", "surrogatepass")


def resolve_spec(spec: Spec, *, hermetic: bool = False) -> Any:
    """:func:`hop_top_kit.llm.resolve` for a :class:`Spec`."""
    return resolve(spec.uri(), hermetic=hermetic)


def load_config_spec(spec: Spec, *, hermetic: bool = False) -> ResolvedConfig:
    """:func:`load_config` for a :class:`Spec`. A zero ``Spec`` is not the
    default provider: it has no scheme, which is an error."""
    return load_config(spec.uri(), hermetic=hermetic)
