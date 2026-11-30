"""A bound scheme's hosted key goes to its default endpoint only: Go
``Declaration.KeyBoundToDefault`` (go/ai/llm/boundkey_test.go).

Config directories are redirected into tmp_path and every server is a
loopback one, so nothing reads the host's llm.yaml or leaves the machine.
"""

from __future__ import annotations

import pytest

from hop_top_kit import llm
from tests.llm_fakeserver import Canned, serve

# Built at runtime: no literal provider-format key anywhere.
HOSTED = "-".join(["fake", "bound", "hosted", "key", "must", "not", "leak"])
OWN = "-".join(["fake", "bound", "endpoint", "key"])

_ENV_VARS = (
    "LLM_API_KEY",
    "LLM_BASE_URL",
    "LLM_PROVIDER",
    "LLM_FALLBACK",
    "OPENAI_API_KEY",
    "BOUNDKEY_API_KEY",
    "PLAINKEY_API_KEY",
    "MY_COMPAT_KEY",
)


@pytest.fixture(autouse=True)
def _isolate(monkeypatch, tmp_path):
    for k in _ENV_VARS:
        monkeypatch.delenv(k, raising=False)
    monkeypatch.setenv("HOME", str(tmp_path))
    monkeypatch.setenv("XDG_CONFIG_HOME", str(tmp_path))
    monkeypatch.setattr(llm, "_registry", dict(llm._registry))
    monkeypatch.setattr(llm, "_endpoints", dict(llm._endpoints))
    monkeypatch.setattr(llm, "_key_bound", dict(llm._key_bound))
    base = "https://api.boundkey.test/v1"
    llm.register(
        "boundkey", lambda cfg: object(), endpoints=[base], base_url=base, key_bound_to_default=True
    )
    base = "https://api.plainkey.test/v1"
    llm.register("plainkey", lambda cfg: object(), endpoints=[base], base_url=base)
    monkeypatch.setenv("BOUNDKEY_API_KEY", HOSTED)
    monkeypatch.setenv("PLAINKEY_API_KEY", HOSTED)
    monkeypatch.setenv("MY_COMPAT_KEY", OWN)
    monkeypatch.setenv("LLM_API_KEY", HOSTED)


def _yaml(tmp_path, body: str) -> None:
    d = tmp_path / "hop"
    d.mkdir(exist_ok=True)
    (d / "llm.yaml").write_text(body)


LOOP = "http://127.0.0.1:9/v1"

# (name, yaml, LLM_BASE_URL, uri, want key; "" = none)
CASES: list[tuple[str, str, str, str, str]] = [
    ("no endpoint", "", "", "boundkey://m", HOSTED),
    (
        "default as base_url",
        "",
        "",
        "boundkey://m?base_url=https://api.boundkey.test/v1",
        HOSTED,
    ),
    (
        "same origin, other path",
        "",
        "",
        "boundkey://m?base_url=https://API.boundkey.test:443/other",
        HOSTED,
    ),
    ("LLM_BASE_URL same origin", "", "https://api.boundkey.test", "boundkey://m", HOSTED),
    (
        "llm.yaml base_url same origin",
        "providers:\n  boundkey:\n    base_url: https://api.boundkey.test/v1\n",
        "",
        "boundkey://m",
        HOSTED,
    ),
    ("URI base_url loopback", "", "", f"boundkey://m?base_url={LOOP}", ""),
    ("URI host loopback", "", "", "boundkey://localhost:8000/m", ""),
    ("LLM_BASE_URL loopback", "", LOOP, "boundkey://m", ""),
    (
        "llm.yaml base_url loopback",
        f"providers:\n  boundkey:\n    base_url: {LOOP}\n",
        "",
        "boundkey://m",
        "",
    ),
    (
        "llm.yaml base_url remote",
        "providers:\n  boundkey:\n    base_url: https://llm.corp.test/v1\n",
        "",
        "boundkey://m",
        "",
    ),
    (
        "URI base_url remote https",
        "",
        "",
        "boundkey://m?base_url=https://llm.corp.test/v1",
        "",
    ),
    (
        "unparseable endpoint is custom",
        "",
        "",
        "boundkey://m?base_url=not a url",
        "",
    ),
    (
        "api_key_env on custom endpoint",
        "providers:\n  boundkey:\n    api_key_env: MY_COMPAT_KEY\n",
        "",
        f"boundkey://m?base_url={LOOP}",
        OWN,
    ),
    (
        "llm.yaml api_key on custom endpoint",
        f"providers:\n  boundkey:\n    api_key: {OWN}\n",
        "",
        f"boundkey://m?base_url={LOOP}",
        OWN,
    ),
    (
        "non-bound scheme, loopback base_url",
        "",
        "",
        f"plainkey://m?base_url={LOOP}",
        HOSTED,
    ),
    ("non-bound scheme, LLM_BASE_URL", "", LOOP, "plainkey://m", HOSTED),
]


@pytest.mark.parametrize(("name", "yaml_body", "env_base", "uri", "want"), CASES)
def test_hosted_key_only_on_default_endpoint(
    name: str, yaml_body: str, env_base: str, uri: str, want: str, monkeypatch, tmp_path
) -> None:
    if yaml_body:
        _yaml(tmp_path, yaml_body)
    if env_base:
        monkeypatch.setenv("LLM_BASE_URL", env_base)

    cfg = llm.load_config(uri)  # no key for a custom endpoint is no error
    assert cfg.provider.api_key == want

    got = llm.apply_api_key(uri)
    if want:
        assert f"api_key={want}" in got
    else:
        assert got == uri
    assert HOSTED + "&" not in got


def test_uri_key_on_custom_endpoint() -> None:
    uri = f"boundkey://m?api_key={OWN}&base_url={LOOP}"
    assert llm.apply_api_key(uri) == uri
    assert llm.load_config(uri).provider.api_key == OWN


def test_api_key_env_applies_on_default_endpoint(monkeypatch, tmp_path) -> None:
    monkeypatch.delenv("LLM_API_KEY")
    monkeypatch.delenv("BOUNDKEY_API_KEY")
    _yaml(tmp_path, "providers:\n  boundkey:\n    api_key_env: MY_COMPAT_KEY\n")
    assert llm.load_config("boundkey://m").provider.api_key == OWN


def test_register_bound_needs_base_url() -> None:
    with pytest.raises(llm.LLMError):
        llm.register("nobase", lambda cfg: object(), key_bound_to_default=True)


def test_openai_family_schemes_are_bound() -> None:
    from hop_top_kit import llm_openai

    for s in llm_openai.SCHEMES:
        assert llm.key_bound_base_url(s) == llm_openai.DEFAULT_BASE_URLS[s]
    assert llm.key_bound_base_url("anthropic") == ""


_OK = {
    "id": "x",
    "model": "m",
    "choices": [{"index": 0, "message": {"role": "assistant", "content": "ok"}}],
    "usage": {"prompt_tokens": 1, "completion_tokens": 1, "total_tokens": 2},
}


@pytest.mark.parametrize("hosted_env", ["OPENAI_API_KEY", "LLM_API_KEY"])
def test_wire_hosted_key_not_sent_to_custom_server(hosted_env, monkeypatch) -> None:
    monkeypatch.setenv(hosted_env, HOSTED)
    with serve(Canned.json(200, _OK)) as srv:
        client = llm.create_llm(f"openai://m?base_url={srv.url}/v1")
        client.complete(llm.Request(messages=[llm.Message(role="user", content="hi")]))
        req = srv.only()
    assert "authorization" not in req.headers
    assert HOSTED not in str(req.headers)


def test_wire_api_key_env_sent_to_custom_server(monkeypatch, tmp_path) -> None:
    monkeypatch.setenv("OPENAI_API_KEY", HOSTED)
    _yaml(tmp_path, "providers:\n  openai:\n    api_key_env: MY_COMPAT_KEY\n")
    with serve(Canned.json(200, _OK)) as srv:
        client = llm.create_llm(f"openai://m?base_url={srv.url}/v1")
        client.complete(llm.Request(messages=[llm.Message(role="user", content="hi")]))
        req = srv.only()
    assert req.headers["authorization"] == f"Bearer {OWN}"
