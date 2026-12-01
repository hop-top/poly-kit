"""The package init is lazy: importing one submodule does not import the rest.

Each check runs in a fresh interpreter, because the test process has long
since imported everything and ``sys.modules`` would prove nothing there.
"""

from __future__ import annotations

import json
import subprocess
import sys

import pytest

# Third-party and in-package modules a storage import must not pull in.
HEAVY = [
    "typer",
    "rich",
    "questionary",
    "structlog",
    "jinja2",
    "hop_top_kit.llm",
    "hop_top_kit.tui",
    "hop_top_kit.telemetry",
    "hop_top_kit.cli",
]

STORAGE_MODULES = ["hop_top_kit.sqlstore", "hop_top_kit.sqldb", "hop_top_kit.kv"]


def run_py(code: str) -> str:
    """Run *code* in a fresh interpreter and return its stdout."""
    proc = subprocess.run(
        [sys.executable, "-c", code],
        capture_output=True,
        text=True,
        check=False,
    )
    assert proc.returncode == 0, proc.stderr
    return proc.stdout


@pytest.mark.parametrize("module", STORAGE_MODULES)
def test_storage_import_stays_light(module: str) -> None:
    out = run_py(
        f"import json, sys\nimport {module}\n"
        f"print(json.dumps([m for m in {HEAVY!r} if m in sys.modules]))"
    )
    assert json.loads(out) == []


def test_bare_package_import_stays_light() -> None:
    out = run_py(
        f"import json, sys\nimport hop_top_kit\n"
        f"print(json.dumps([m for m in {HEAVY!r} if m in sys.modules]))"
    )
    assert json.loads(out) == []


def test_every_public_name_resolves() -> None:
    out = run_py(
        "import json, hop_top_kit\n"
        "missing = [n for n in hop_top_kit.__all__ if getattr(hop_top_kit, n, None) is None]\n"
        "print(json.dumps(missing))"
    )
    assert json.loads(out) == []


def test_lazy_table_matches_all() -> None:
    import hop_top_kit

    assert set(hop_top_kit._LAZY) == set(hop_top_kit.__all__)


def test_from_import_resolves_to_defining_module() -> None:
    out = run_py(
        "from hop_top_kit import create_app, Store, open_store, llm\n"
        "import hop_top_kit.cli, hop_top_kit.sqlstore\n"
        "assert create_app is hop_top_kit.cli.create_app\n"
        "assert Store is hop_top_kit.sqlstore.Store\n"
        "assert open_store is hop_top_kit.sqlstore.open\n"
        "assert llm is __import__('sys').modules['hop_top_kit.llm']\n"
        "print('ok')"
    )
    assert out.strip() == "ok"


def test_submodule_attribute_access() -> None:
    out = run_py("import hop_top_kit\nprint(hop_top_kit.llm.__name__, hop_top_kit.output.__name__)")
    assert out.split() == ["hop_top_kit.llm", "hop_top_kit.output"]


def test_dir_lists_public_names() -> None:
    out = run_py("import json, hop_top_kit\nprint(json.dumps(dir(hop_top_kit)))")
    names = set(json.loads(out))
    import hop_top_kit

    assert set(hop_top_kit.__all__) <= names


def test_unknown_attribute_raises_attribute_error() -> None:
    out = run_py(
        "import hop_top_kit\n"
        "try:\n"
        "    hop_top_kit.no_such_name\n"
        "except AttributeError as e:\n"
        "    print('AttributeError', e)\n"
    )
    assert out.startswith("AttributeError")
    assert "no_such_name" in out
