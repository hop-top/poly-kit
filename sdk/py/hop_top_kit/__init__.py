"""
hop_top_kit — shared CLI utilities for hop-top tools (Python edition).

Requirements:
    Python >=3.11
    typer  >=0.12

Public API:
    create_app  — factory that returns a Typer app pre-configured to the
                  hop-top CLI contract.  Import from here or directly from
                  hop_top_kit.cli.
    config_dir  — XDG config directory for a named tool.
    data_dir    — XDG data directory for a named tool.
    cache_dir   — XDG cache directory for a named tool.
    state_dir   — XDG state directory for a named tool.
    must_ensure — create a directory (mode 0o750) and return its path.
    open_store   — open (or create) a SQLite KV store.
    Store        — the KV store class (hop_top_kit.sqlstore.Store).
    StoreOptions — options dataclass (hop_top_kit.sqlstore.Options).
    create_checker — factory for an upgrade Checker.
    CheckerOptions — options dataclass (hop_top_kit.upgrade.CheckerOptions).
    UpgradeCheckResult — result of ``Checker.check()``.
    UpgradeCheckError  — raised by ``Checker.check()`` on failure.
    new_id       — generate a new canonical TypeID string.
    parse_id     — parse a TypeID string into ``(prefix, uuid)``.
    TypeId       — Pydantic v2 prefix-validated string field
                   (``TypeId[Literal["task"]]``).
    Typed        — phantom-typed alias evaluating to ``str`` at runtime
                   (``Typed[Literal["task"]]``).
    TypeIdError  — base exception for TypeID failures (re-export of
                   ``hop_top_kit.id.IdError``).
    ParsedTypeId — dataclass returned by :func:`parse_id` (re-export of
                   ``hop_top_kit.id.Parsed``).

Imports are lazy (PEP 562): ``import hop_top_kit.sqlstore`` loads that
module alone, and each name above imports its defining module on first
access. ``from hop_top_kit import create_app`` works as before.

Example:
    from hop_top_kit import create_app, config_dir, must_ensure

    app = create_app(name="mytool", version="1.2.3", help="Does things")
    cfg = must_ensure(config_dir("mytool"))
"""

from __future__ import annotations

import importlib
import importlib.util
from typing import TYPE_CHECKING, Any

# Public name -> (defining module, attribute); attribute None re-exports the
# module itself. Keep this table, the TYPE_CHECKING block and __all__ in step.
_LAZY: dict[str, tuple[str, str | None]] = {
    "id": ("hop_top_kit.id", None),
    "llm": ("hop_top_kit.llm", None),
    "telemetry": ("hop_top_kit.telemetry", None),
    "tui": ("hop_top_kit.tui", None),
    "uri": ("hop_top_kit.uri", None),
    "DARK": ("hop_top_kit.cli", "DARK"),
    "NEON": ("hop_top_kit.cli", "NEON"),
    "Disable": ("hop_top_kit.cli", "Disable"),
    "GlobalFlag": ("hop_top_kit.cli", "GlobalFlag"),
    "Palette": ("hop_top_kit.cli", "Palette"),
    "Theme": ("hop_top_kit.cli", "Theme"),
    "create_app": ("hop_top_kit.cli", "create_app"),
    "ConfigOptions": ("hop_top_kit.config", "Options"),
    "load_config": ("hop_top_kit.config", "load"),
    "TypeIdError": ("hop_top_kit.id", "IdError"),
    "ParsedTypeId": ("hop_top_kit.id", "Parsed"),
    "Typed": ("hop_top_kit.id", "Typed"),
    "TypeId": ("hop_top_kit.id", "TypeId"),
    "new_id": ("hop_top_kit.id", "new"),
    "parse_id": ("hop_top_kit.id", "parse"),
    "Format": ("hop_top_kit.output", "Format"),
    "render": ("hop_top_kit.output", "render"),
    "StoreOptions": ("hop_top_kit.sqlstore", "Options"),
    "Store": ("hop_top_kit.sqlstore", "Store"),
    "open_store": ("hop_top_kit.sqlstore", "open"),
    "TelemetryClient": ("hop_top_kit.telemetry", "Client"),
    "TelemetryMode": ("hop_top_kit.telemetry", "Mode"),
    "CheckerOptions": ("hop_top_kit.upgrade", "CheckerOptions"),
    "UpgradeCheckError": ("hop_top_kit.upgrade", "UpgradeCheckError"),
    "UpgradeCheckResult": ("hop_top_kit.upgrade", "UpgradeCheckResult"),
    "create_checker": ("hop_top_kit.upgrade", "create_checker"),
    "cache_dir": ("hop_top_kit.xdg", "cache_dir"),
    "config_dir": ("hop_top_kit.xdg", "config_dir"),
    "data_dir": ("hop_top_kit.xdg", "data_dir"),
    "must_ensure": ("hop_top_kit.xdg", "must_ensure"),
    "state_dir": ("hop_top_kit.xdg", "state_dir"),
}

if TYPE_CHECKING:
    from hop_top_kit import id, llm, telemetry, tui, uri
    from hop_top_kit.cli import DARK, NEON, Disable, GlobalFlag, Palette, Theme, create_app
    from hop_top_kit.config import Options as ConfigOptions
    from hop_top_kit.config import load as load_config
    from hop_top_kit.id import IdError as TypeIdError
    from hop_top_kit.id import Parsed as ParsedTypeId
    from hop_top_kit.id import Typed, TypeId
    from hop_top_kit.id import new as new_id
    from hop_top_kit.id import parse as parse_id
    from hop_top_kit.output import Format, render
    from hop_top_kit.sqlstore import Options as StoreOptions
    from hop_top_kit.sqlstore import Store
    from hop_top_kit.sqlstore import open as open_store
    from hop_top_kit.telemetry import Client as TelemetryClient
    from hop_top_kit.telemetry import Mode as TelemetryMode
    from hop_top_kit.upgrade import (
        CheckerOptions,
        UpgradeCheckError,
        UpgradeCheckResult,
        create_checker,
    )
    from hop_top_kit.xdg import cache_dir, config_dir, data_dir, must_ensure, state_dir

__all__ = [
    "DARK",
    "NEON",
    "CheckerOptions",
    "ConfigOptions",
    "Disable",
    "Format",
    "GlobalFlag",
    "Palette",
    "ParsedTypeId",
    "Store",
    "StoreOptions",
    "TelemetryClient",
    "TelemetryMode",
    "Theme",
    "TypeId",
    "TypeIdError",
    "Typed",
    "UpgradeCheckError",
    "UpgradeCheckResult",
    "cache_dir",
    "config_dir",
    "create_app",
    "create_checker",
    "data_dir",
    "id",
    "llm",
    "load_config",
    "must_ensure",
    "new_id",
    "open_store",
    "parse_id",
    "render",
    "state_dir",
    "telemetry",
    "tui",
    "uri",
]


def __getattr__(name: str) -> Any:
    """Import a public name, or a submodule, on first access."""
    target = _LAZY.get(name)
    if target is not None:
        module = importlib.import_module(target[0])
        value = module if target[1] is None else getattr(module, target[1])
    elif not name.startswith("_") and importlib.util.find_spec(f"{__name__}.{name}") is not None:
        # A submodule reached as an attribute after a bare `import
        # hop_top_kit` (hop_top_kit.output, ...) resolves as it did when
        # the init imported its neighbours eagerly.
        value = importlib.import_module(f"{__name__}.{name}")
    else:
        raise AttributeError(f"module {__name__!r} has no attribute {name!r}")
    globals()[name] = value
    return value


def __dir__() -> list[str]:
    return sorted(set(globals()) | set(__all__))
