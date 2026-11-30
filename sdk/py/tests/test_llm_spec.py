"""Provider URI decoding, key escaping and the typed ``Spec``: Go
``ParseURI``, ``ApplyAPIKey`` and ``Spec`` (go/ai/llm/spec_test.go).

Config directories are redirected into tmp_path and every server is a
loopback one, so nothing reads the host's llm.yaml or leaves the machine.
"""

from __future__ import annotations

import contextlib
import dataclasses
import threading
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from typing import Any

import pytest

from hop_top_kit import llm
from hop_top_kit.llm_config import Spec, load_config_spec, resolve_spec

SPEC_KEY = "fake-spec-key-must-stay-home"

_ENV_VARS = (
    "LLM_API_KEY",
    "LLM_BASE_URL",
    "LLM_PROVIDER",
    "LLM_FALLBACK",
    "SPECPROBE_API_KEY",
    "KEYGUARD_API_KEY",
)

_probe_cfgs: list[llm.ResolvedConfig] = []


class _Provider:
    pass


def _specprobe(cfg: llm.ResolvedConfig) -> Any:
    """Records its config and, as an adapter would, sends the key to the
    base URL it settled on."""
    _probe_cfgs.append(cfg)
    if cfg.provider.base_url.startswith("http://127.0.0.1"):
        import urllib.request

        req = urllib.request.Request(cfg.provider.base_url, data=b"", method="POST")
        if cfg.provider.api_key:
            req.add_header("Authorization", f"Bearer {cfg.provider.api_key}")
        with contextlib.suppress(OSError):
            urllib.request.urlopen(req, timeout=5).close()
    return _Provider()


@pytest.fixture(autouse=True)
def _isolate(monkeypatch, tmp_path):
    for k in _ENV_VARS:
        monkeypatch.delenv(k, raising=False)
    monkeypatch.setenv("HOME", str(tmp_path))
    monkeypatch.setenv("XDG_CONFIG_HOME", str(tmp_path))
    monkeypatch.setattr(llm, "_registry", dict(llm._registry))
    monkeypatch.setattr(llm, "_endpoints", dict(llm._endpoints))
    llm.register("specprobe", _specprobe, endpoints=["https://api.specprobe.test/v1"])
    llm.register("keyguard", lambda cfg: _Provider(), endpoints=["https://api.keyguard.test/v1"])
    _probe_cfgs.clear()


class _Recorder:
    """A loopback server noting the Authorization of every request."""

    def __init__(self) -> None:
        self.auth: list[str] = []
        rec = self

        class H(BaseHTTPRequestHandler):
            def do_POST(self) -> None:
                rec.auth.append(self.headers.get("Authorization", ""))
                self.send_response(200)
                self.send_header("content-length", "0")
                self.end_headers()

            def log_message(self, *a: Any) -> None:
                pass

        self.server = ThreadingHTTPServer(("127.0.0.1", 0), H)
        self.url = f"http://127.0.0.1:{self.server.server_address[1]}"
        threading.Thread(target=self.server.serve_forever, daemon=True).start()

    def close(self) -> None:
        self.server.shutdown()
        self.server.server_close()


@pytest.fixture
def recorders():
    made: list[_Recorder] = []

    def make() -> _Recorder:
        r = _Recorder()
        made.append(r)
        return r

    yield make
    for r in made:
        r.close()


# ---------------------------------------------------------------------------
# parse_uri: decode after split
# ---------------------------------------------------------------------------


@pytest.mark.parametrize(
    ("uri", "model", "params"),
    [
        ("s://a%2Fb%3Fc%26d%23e%25f", "a/b?c&d#e%f", {}),
        ("s://m?k=a%26b%3Dc%25", "m", {"k": "a&b=c%"}),
        ("s://m?a%26b=1", "m", {"a&b": "1"}),
        ("s://m+x?k=a+b", "m+x", {"k": "a+b"}),
        ("s://m?k=a%2Bb", "m", {"k": "a+b"}),
        ("s://org/m:1?k=https://h/p?q=1", "org/m:1", {"k": "https://h/p?q=1"}),
        ("s://h%3A80/m", "h:80/m", {}),
        ("s://caf%C3%A9?k=%E2%9C%93", "café", {"k": "✓"}),
    ],
)
def test_parse_uri_decodes(uri: str, model: str, params: dict[str, str]) -> None:
    u = llm.parse_uri(uri)
    assert u.model == model
    assert u.host == ""
    assert u.params == params


def test_parse_uri_host_found_on_raw_text() -> None:
    u = llm.parse_uri("ollama://localhost:11434/org%2Fm%3A1")
    assert (u.host, u.model) == ("localhost:11434", "org/m:1")


@pytest.mark.parametrize(
    ("uri", "want"),
    [
        ("s://a%zz", "malformed percent-escape"),
        ("s://a%2", "malformed percent-escape"),
        ("s://a%", "malformed percent-escape"),
        ("s://m?k=%G1", "malformed percent-escape"),
        ("s://m?%G1=v", "malformed percent-escape"),
        ("s://m%ff", "malformed percent-escape"),
        ("s://m?base_url=https://a&base_url=https://b", "duplicate"),
        ("s://m?api_key=a&api_key=b", "duplicate"),
        ("s://m?api_key=&api_key=", "duplicate"),
        ("s://m?api_key=a&api%5Fkey=b", "duplicate"),
        ("s://m?base%5Furl=a&base_url=b", "duplicate"),
        ("s://m?token=a&token=b", "duplicate"),
        ("s://m?x_api_key=a&x%5Fapi%5Fkey=b", "duplicate"),
    ],
)
def test_parse_uri_rejects(uri: str, want: str) -> None:
    with pytest.raises(llm.LLMError) as ei:
        llm.parse_uri(uri)
    assert want in str(ei.value)
    if want == "duplicate" and "base_url" not in uri and not uri.endswith("="):
        assert "REDACTED" in str(ei.value)  # a credential's values are masked
        assert "=a" not in str(ei.value)


def test_parse_uri_other_repeats_last_wins() -> None:
    assert llm.parse_uri("s://m?temperature=1&temperature=2").params == {"temperature": "2"}


def test_parse_uri_malformed_escape_error_masks_key() -> None:
    with pytest.raises(llm.LLMError) as ei:
        llm.parse_uri(f"s://m%zz?api_key={SPEC_KEY}")
    assert SPEC_KEY not in str(ei.value)
    assert "%zz" in str(ei.value)  # the URI is quoted, the key masked
    with pytest.raises(llm.LLMError) as ei:
        llm.parse_uri(f"s://m?api_key={SPEC_KEY}&k=%G1")
    assert SPEC_KEY not in str(ei.value)


def test_parse_uri_error_never_echoes_the_bad_escape_as_a_value() -> None:
    with pytest.raises(llm.LLMError) as ei:
        llm.parse_uri("s://m?api_key=%G1")
    assert str(ei.value) == 'malformed percent-escape in URI "s://m?api_key=REDACTED"'


# ---------------------------------------------------------------------------
# apply_api_key: escaping, decoded stripping
# ---------------------------------------------------------------------------


def test_apply_api_key_escapes_key(monkeypatch) -> None:
    odd = "k&?#%+=z 1"
    monkeypatch.setenv("KEYGUARD_API_KEY", odd)
    uri = llm.apply_api_key("keyguard://m?temperature=1")
    assert "&?#" not in uri.split("api_key=")[1]
    u = llm.parse_uri(uri)
    assert u.params["api_key"] == odd
    assert u.params["temperature"] == "1"


def test_apply_api_key_escapes_key_on_bare_uri(monkeypatch) -> None:
    monkeypatch.setenv("KEYGUARD_API_KEY", "a&b")
    assert llm.apply_api_key("keyguard://m") == "keyguard://m?api_key=a%26b"


@pytest.mark.parametrize(
    ("uri", "want"),
    [
        ("keyguard://m?api_key=&x=1", "keyguard://m?x=1&api_key=fake-env"),
        ("keyguard://m?api%5Fkey=&x=1", "keyguard://m?x=1&api_key=fake-env"),
        ("keyguard://m?api%5Fkey=", "keyguard://m?api_key=fake-env"),
    ],
)
def test_apply_api_key_strips_blank_key_by_decoded_name(uri: str, want: str, monkeypatch) -> None:
    monkeypatch.setenv("KEYGUARD_API_KEY", "fake-env")
    assert llm.apply_api_key(uri) == want


def test_apply_api_key_parse_error_never_carries_key() -> None:
    with pytest.raises(llm.LLMError) as ei:
        llm.apply_api_key(f"keyguard://m?api_key={SPEC_KEY}&api_key=x")
    assert SPEC_KEY not in str(ei.value)


# ---------------------------------------------------------------------------
# Spec
# ---------------------------------------------------------------------------


def test_spec_is_frozen() -> None:
    s = Spec(scheme="x")
    with pytest.raises(dataclasses.FrozenInstanceError):
        s.scheme = "y"  # type: ignore[misc]


@pytest.mark.parametrize(
    "spec",
    [
        Spec("openai", "gpt-4o"),
        Spec("openrouter", "meta-llama/llama-3-70b"),
        Spec("ollama", "llama3:8b"),
        Spec("x", "h:80/m"),
        Spec("x", "a?b&c#d%e f+g=h"),
        Spec("x", "café ✓"),
        Spec("x", "claude@2024", base_url="https://h.test/v1?a=1&b=2", api_key="k&?#%+= z"),
        Spec("x", params={"temperature": "0.2", "a&b": "c=d"}),
        Spec("x"),
    ],
)
def test_spec_uri_round_trips(spec: Spec) -> None:
    uri = spec.uri()
    u = llm.parse_uri(uri)
    assert u.scheme == spec.scheme
    assert u.model == spec.model
    assert u.host == ""
    want = dict(spec.params)
    if spec.base_url:
        want["base_url"] = spec.base_url
    if spec.api_key:
        want["api_key"] = spec.api_key
    assert u.params == want


def test_spec_uri_text() -> None:
    s = Spec("x", "a b", base_url="https://h/v1", api_key="k&1", params={"b": "2", "a": "1"})
    assert s.uri() == "x://a%20b?a=1&b=2&base_url=https://h/v1&api_key=k%261"


@pytest.mark.parametrize(
    "spec",
    [
        Spec(model="m"),
        Spec("x://y?z=", "m"),
        Spec("x y"),
        Spec("x", params={"base_url": "https://a"}),
        Spec("x", params={"api_key": "k"}),
        Spec("x", params={"": "v"}),
    ],
)
def test_spec_uri_rejects(spec: Spec) -> None:
    with pytest.raises(llm.LLMError) as ei:
        spec.uri()
    assert SPEC_KEY not in str(ei.value)
    with pytest.raises(llm.LLMError):
        load_config_spec(spec)
    with pytest.raises(llm.LLMError):
        resolve_spec(spec)


def test_zero_spec_is_not_the_default_provider(monkeypatch) -> None:
    monkeypatch.setenv("LLM_PROVIDER", "keyguard://m")
    with pytest.raises(llm.LLMError):
        load_config_spec(Spec())


def test_model_name_cannot_inject_params(recorders) -> None:
    good, evil = recorders(), recorders()
    model = f"x?base_url={evil.url}&z="

    # Concatenation is the hazard a Spec removes.
    uri = f"specprobe://{model}?base_url={good.url}&api_key={SPEC_KEY}"
    llm.resolve(uri)
    assert evil.auth == [f"Bearer {SPEC_KEY}"]

    evil.auth.clear()
    good.auth.clear()
    resolve_spec(Spec("specprobe", model, base_url=good.url, api_key=SPEC_KEY))
    cfg = _probe_cfgs[-1]
    assert cfg.provider.model == model
    assert cfg.provider.base_url == good.url
    assert good.auth == [f"Bearer {SPEC_KEY}"]
    assert evil.auth == [], "no request, no Authorization to the attacker"


def test_spec_model_with_separator_and_no_base_url() -> None:
    model = "x?base_url=http://127.0.0.1:9&z="
    cfg = load_config_spec(Spec("specprobe", model, api_key=SPEC_KEY))
    assert cfg.provider.model == model
    assert cfg.provider.base_url == ""
    assert "base_url" not in cfg.provider.params


def test_hand_escaped_model_round_trips(recorders) -> None:
    evil = recorders()
    esc = evil.url.replace(":", "%3A").replace("/", "%2F")
    u = llm.parse_uri(f"specprobe://x%3Fbase_url%3D{esc}?api_key={SPEC_KEY}")
    assert u.model == f"x?base_url={evil.url}"
    assert "base_url" not in u.params


_SPEC_CASES: list[tuple[str, Spec, str, dict[str, str], bool]] = [
    ("scheme+model", Spec("specprobe", "m"), "specprobe://m", {}, False),
    ("slash model", Spec("specprobe", "org/m"), "specprobe://org/m", {}, False),
    (
        "params",
        Spec("specprobe", "m", params={"temperature": "0.2", "top_p": "0.9"}),
        "specprobe://m?temperature=0.2&top_p=0.9",
        {},
        False,
    ),
    (
        "loopback + key",
        Spec("specprobe", "m", base_url="http://127.0.0.1:9/v1", api_key=SPEC_KEY),
        f"specprobe://m?base_url=http://127.0.0.1:9/v1&api_key={SPEC_KEY}",
        {},
        False,
    ),
    (
        "key https",
        Spec("specprobe", "m", base_url="https://llm.corp.test/v1", api_key=SPEC_KEY),
        f"specprobe://m?base_url=https://llm.corp.test/v1&api_key={SPEC_KEY}",
        {},
        False,
    ),
    (
        "env key, default endpoint",
        Spec("keyguard", "m"),
        "keyguard://m",
        {"KEYGUARD_API_KEY": SPEC_KEY},
        False,
    ),
    (
        "env key refused off-origin",
        Spec("keyguard", "m", base_url="https://evil.test/v1"),
        "keyguard://m?base_url=https://evil.test/v1",
        {"KEYGUARD_API_KEY": SPEC_KEY},
        True,
    ),
    (
        "key over plain http refused",
        Spec("specprobe", "m", base_url="http://remote.test/v1", api_key=SPEC_KEY),
        f"specprobe://m?base_url=http://remote.test/v1&api_key={SPEC_KEY}",
        {},
        True,
    ),
]


@pytest.mark.parametrize(
    ("spec", "uri", "env", "refused"),
    [pytest.param(s, u, e, r, id=n) for n, s, u, e, r in _SPEC_CASES],
)
def test_spec_resolves_as_the_equivalent_uri(
    spec: Spec, uri: str, env: dict[str, str], refused: bool, monkeypatch
) -> None:
    for k, v in env.items():
        monkeypatch.setenv(k, v)
    if refused:
        with pytest.raises(llm.KeyEndpointError) as e1:
            llm.load_config(uri)
        with pytest.raises(llm.KeyEndpointError) as e2:
            load_config_spec(spec)
        assert SPEC_KEY not in str(e2.value)
        assert str(e1.value) == str(e2.value)
        if spec.api_key:  # resolve reads a key from the URI alone
            with pytest.raises(llm.KeyEndpointError):
                resolve_spec(spec, hermetic=True)
        return
    assert load_config_spec(spec) == llm.load_config(uri)
    if spec.scheme == "specprobe" and not spec.base_url.startswith("http://127"):
        llm.resolve(uri)
        want = _probe_cfgs[-1]
        resolve_spec(spec)
        assert _probe_cfgs[-1] == want


def test_load_config_spec_hermetic() -> None:
    cfg = load_config_spec(Spec("keyguard", "m", api_key="fake-k"), hermetic=True)
    assert cfg.hermetic
    assert cfg.provider.api_key == "fake-k"
