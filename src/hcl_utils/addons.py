"""Project-local Python addons and their public execution API."""

from __future__ import annotations

import importlib.util
import re
from dataclasses import dataclass
from pathlib import Path
from types import ModuleType
from typing import Any, Callable, Iterable


ADDON_DIRECTORY = Path(".hcl-utils") / "addons"
ADDON_NAME = re.compile(r"[a-z0-9-]+\Z")


class AddonError(Exception):
    """An addon cannot be found, loaded, or executed safely."""

    def __init__(self, message: str, path: Path | None = None):
        super().__init__(message)
        self.path = path


@dataclass(frozen=True)
class AddonContext:
    project_root: Path
    contract_name: str
    input_format: str
    output_format: str
    addons_mode: str


@dataclass
class AddonDocument:
    data: dict[str, Any]
    source: Path
    relative_path: Path


@dataclass
class AddonData:
    context: AddonContext
    document: AddonDocument | None = None
    documents: list[AddonDocument] | None = None


def addon_path(project_root: Path, name: str) -> Path:
    validate_addon_name(name)
    return project_root / ADDON_DIRECTORY / f"{name}.py"


def validate_addon_name(name: str) -> None:
    if not ADDON_NAME.fullmatch(name):
        raise AddonError("addon name must match [a-z0-9-]+")


def create_addon(project_root: Path, name: str, *, overwrite: bool) -> Path:
    """Create a documented addon skeleton without implicit replacement."""
    path = addon_path(project_root, name)
    if path.exists() and not overwrite:
        raise AddonError(f"addon already exists: {name} (use --overwrite to replace it)", path)
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_text(_ADDON_TEMPLATE, encoding="utf-8")
    return path


def list_addons(project_root: Path) -> tuple[list[Path], list[tuple[Path, str]]]:
    """Return loadable addon files and all invalid addon diagnostics."""
    directory = project_root / ADDON_DIRECTORY
    if not directory.is_dir():
        return [], []
    addons: list[Path] = []
    errors: list[tuple[Path, str]] = []
    for path in sorted(directory.glob("*.py")):
        try:
            load_addon(path)
        except AddonError as exc:
            errors.append((path, str(exc)))
        else:
            addons.append(path)
    return addons, errors


def apply_addons(
    project_root: Path,
    context: AddonContext,
    addon_names: Iterable[str],
    documents: list[AddonDocument],
) -> list[AddonDocument]:
    """Execute addons in declared order while preserving the output mapping."""
    names = list(addon_names)
    addons = [(name, addon_path(project_root, name), load_addon(addon_path(project_root, name))) for name in names]
    if context.addons_mode == "batch":
        result = AddonData(context=context, documents=documents)
        for name, path, addon in addons:
            result = _run_addon(name, path, addon, result)
            _validate_batch_result(result, context, documents, name, path)
        return documents

    if context.addons_mode == "each":
        for document in documents:
            result = AddonData(context=context, document=document)
            for name, path, addon in addons:
                result = _run_addon(name, path, addon, result)
                _validate_each_result(result, context, document, name, path)
        return documents
    raise AddonError(f"unsupported addons mode: {context.addons_mode}")


def load_addon(path: Path) -> Callable[[AddonData], AddonData]:
    """Load one local module and return its required run callable."""
    try:
        validate_addon_name(path.stem)
    except AddonError as exc:
        raise AddonError(str(exc), path) from exc
    if not path.is_file():
        raise AddonError(f"addon not found: {path.stem}", path)
    module_name = "hcl_utils_project_addon_" + re.sub(r"[^a-zA-Z0-9_]", "_", path.stem)
    try:
        specification = importlib.util.spec_from_file_location(module_name, path)
        if specification is None or specification.loader is None:
            raise AddonError("could not create module specification", path)
        module = importlib.util.module_from_spec(specification)
        specification.loader.exec_module(module)
    except AddonError:
        raise
    except Exception as exc:
        raise AddonError(f"could not load addon: {exc}", path) from exc
    return _get_run(module, path)


def _get_run(module: ModuleType, path: Path) -> Callable[[AddonData], AddonData]:
    run = getattr(module, "run", None)
    if not callable(run):
        raise AddonError("addon must expose callable run(data)", path)
    return run


def _run_addon(
    name: str, path: Path, addon: Callable[[AddonData], AddonData], data: AddonData
) -> AddonData:
    try:
        result = addon(data)
    except Exception as exc:
        raise AddonError(f"addon {name} failed: {exc}", path) from exc
    if not isinstance(result, AddonData):
        raise AddonError(f"addon {name} must return AddonData", path)
    return result


def _validate_each_result(
    result: AddonData, context: AddonContext, original: AddonDocument, name: str, path: Path
) -> None:
    if result.context != context or result.documents is not None or result.document is None:
        raise AddonError(f"addon {name} returned incompatible data for each mode", path)
    _validate_document_identity(result.document, original, name, path)


def _validate_batch_result(
    result: AddonData, context: AddonContext, originals: list[AddonDocument], name: str, path: Path
) -> None:
    if result.context != context or result.document is not None or result.documents is None:
        raise AddonError(f"addon {name} returned incompatible data for batch mode", path)
    if len(result.documents) != len(originals):
        raise AddonError(f"addon {name} must preserve document count", path)
    for changed, original in zip(result.documents, originals):
        _validate_document_identity(changed, original, name, path)


def _validate_document_identity(changed: AddonDocument, original: AddonDocument, name: str, path: Path) -> None:
    if not isinstance(changed, AddonDocument):
        raise AddonError(f"addon {name} must preserve AddonDocument values", path)
    if changed.source != original.source or changed.relative_path != original.relative_path:
        raise AddonError(f"addon {name} must preserve source and relative_path", path)
    if not isinstance(changed.data, dict):
        raise AddonError(f"addon {name} must preserve document.data as an object", path)
    # Returning a replacement wrapper is allowed, but the pipeline continues
    # with the original wrapper so file-to-output mapping remains stable.
    original.data = changed.data


_ADDON_TEMPLATE = '''"""Project addon generated by hcl-utils."""

from hcl_utils.addons import AddonData


def run(data: AddonData) -> AddonData:
    """Validate or transform data.document/data.documents, then return data."""
    return data
'''
