"""Format handling, validation, path planning, and safe publication."""

from __future__ import annotations

import json
import os
import shutil
import tempfile
from dataclasses import dataclass
from pathlib import Path
from typing import Any, Iterable

import hcl2
import yaml


INPUT_SUFFIXES = {
    "hcl": {".hcl", ".tf"},
    "json": {".json"},
    "yaml": {".yaml"},
}
OUTPUT_SUFFIXES = {"hcl": ".hcl", "json": ".json", "yaml": ".yaml"}
OUTPUT_SUFFIXES["tf"] = ".tf"
INPUT_FORMATS = frozenset(INPUT_SUFFIXES)
OUTPUT_FORMATS = frozenset(OUTPUT_SUFFIXES)
RESERVED_KEYS = frozenset({"__is_block__", "__labels__", "__expression__"})
NATIVE_HCL_METADATA_KEYS = frozenset({"__is_block__", "__comments__", "__inline_comments__"})


class InputError(Exception):
    """An input document or input path is invalid."""


class PublicationError(Exception):
    """A prepared result could not be published."""


@dataclass(frozen=True)
class Diagnostic:
    path: Path
    message: str

    def as_dict(self) -> dict[str, str]:
        return {"path": str(self.path), "message": self.message}


@dataclass(frozen=True)
class SourceFile:
    path: Path
    relative_path: Path


@dataclass(frozen=True)
class OutputPlan:
    source: SourceFile
    destination: Path
    content: str


def discover_sources(input_path: Path, input_format: str) -> list[SourceFile]:
    """Find eligible files under one file or directory root without following links."""
    _check_input_format(input_format)
    if not input_path.exists():
        raise InputError(f"input path does not exist: {input_path}")

    suffixes = INPUT_SUFFIXES[input_format]
    if input_path.is_file():
        if input_path.suffix.lower() not in suffixes:
            allowed = ", ".join(sorted(suffixes))
            raise InputError(f"input file must use one of: {allowed}")
        return [SourceFile(input_path, Path(input_path.name))]

    if not input_path.is_dir():
        raise InputError(f"input path is neither a file nor a directory: {input_path}")

    sources: list[SourceFile] = []
    for directory, dirnames, filenames in os.walk(input_path, followlinks=False):
        # Do not traverse directory symlinks, even on platforms where os.walk
        # exposes them in dirnames.
        dirnames[:] = [name for name in dirnames if not (Path(directory) / name).is_symlink()]
        for filename in filenames:
            candidate = Path(directory) / filename
            if candidate.is_symlink() or candidate.suffix.lower() not in suffixes:
                continue
            sources.append(SourceFile(candidate, candidate.relative_to(input_path)))

    sources.sort(key=lambda source: str(source.relative_path))
    if not sources:
        raise InputError(f"no {input_format} files found under: {input_path}")
    return sources


def parse_document(path: Path, input_format: str) -> dict[str, Any]:
    """Load one document and enforce the map-shaped document contract."""
    _check_input_format(input_format)
    try:
        if input_format == "hcl":
            with path.open("r", encoding="utf-8") as stream:
                document = native_hcl_to_canonical(hcl2.load(stream))
        elif input_format == "json":
            document = json.loads(path.read_text(encoding="utf-8"))
        else:
            document = yaml.safe_load(path.read_text(encoding="utf-8"))
    except (OSError, ValueError, yaml.YAMLError, Exception) as exc:
        # hcl2 does not expose one stable parse exception across supported
        # releases, so parser errors are converted at the file boundary.
        if isinstance(exc, (KeyboardInterrupt, SystemExit)):
            raise
        raise InputError(str(exc)) from exc

    if not isinstance(document, dict):
        raise InputError("document root must be an object/map")
    if input_format in {"json", "yaml"}:
        validate_canonical_document(document)
    return document


def validate_canonical_document(document: dict[str, Any]) -> None:
    """Validate the explicit JSON/YAML representation of HCL-only constructs."""
    _validate_value(document, path="$")


def _validate_value(value: Any, *, path: str) -> None:
    if isinstance(value, list):
        for index, item in enumerate(value):
            _validate_value(item, path=f"{path}[{index}]")
        return
    if not isinstance(value, dict):
        return

    reserved = set(value).intersection(RESERVED_KEYS)
    if "__expression__" in reserved:
        if set(value) != {"__expression__"} or not isinstance(value["__expression__"], str):
            raise InputError(f"{path}: __expression__ must be the only key and hold a string")
        return

    if "__is_block__" in reserved:
        if value["__is_block__"] is not True:
            raise InputError(f"{path}: __is_block__ must be true")
        labels = value.get("__labels__", [])
        if not isinstance(labels, list) or not all(isinstance(label, str) for label in labels):
            raise InputError(f"{path}: __labels__ must be a list of strings")
    elif "__labels__" in reserved:
        raise InputError(f"{path}: __labels__ requires __is_block__")

    for key, child in value.items():
        if key.startswith("__") and key not in RESERVED_KEYS:
            raise InputError(f"{path}: attributes starting with '__' are reserved")
        if key in {"__is_block__", "__labels__"}:
            continue
        _validate_value(child, path=f"{path}.{key}")


def serialize_document(document: dict[str, Any], output_format: str) -> str:
    """Serialize a validated document in the requested output format."""
    _check_output_format(output_format)
    try:
        if output_format in {"hcl", "tf"}:
            content = hcl2.dumps(canonical_to_native_hcl(document))
            # Generated HCL must parse before it is eligible for publication.
            hcl2.loads(content)
            return content
        if output_format == "json":
            return json.dumps(document, indent=2, ensure_ascii=False) + "\n"
        return yaml.safe_dump(document, allow_unicode=True, sort_keys=False)
    except Exception as exc:
        if isinstance(exc, (KeyboardInterrupt, SystemExit)):
            raise
        raise InputError(f"cannot serialize as {output_format}: {exc}") from exc


def native_hcl_to_canonical(value: Any) -> Any:
    """Turn python-hcl2's lossless dict form into this project's public model."""
    if isinstance(value, list):
        return [native_hcl_to_canonical(item) for item in value]
    if not isinstance(value, dict):
        return _native_scalar_to_canonical(value)

    result: dict[str, Any] = {}
    for key, child in value.items():
        if _is_native_block_list(child):
            result[key] = [_native_block_to_canonical(block) for block in child]
        elif key in NATIVE_HCL_METADATA_KEYS:
            continue
        elif key.startswith("__"):
            raise InputError(f"attributes starting with '__' are reserved: {key}")
        else:
            result[key] = native_hcl_to_canonical(child)
    return result


def _native_block_to_canonical(value: dict[str, Any]) -> dict[str, Any]:
    labels: list[str] = []
    body: Any = value
    while isinstance(body, dict) and not body.get("__is_block__"):
        keys = [key for key in body if not key.startswith("__")]
        if len(keys) != 1:
            raise InputError("cannot determine HCL block labels")
        label = keys[0]
        labels.append(_decode_native_string(label))
        body = body[label]
    if not isinstance(body, dict) or not body.get("__is_block__"):
        raise InputError("invalid HCL block representation")

    canonical = {"__is_block__": True, "__labels__": labels}
    for key, child in body.items():
        if key in NATIVE_HCL_METADATA_KEYS:
            continue
        if key.startswith("__"):
            raise InputError(f"attributes starting with '__' are reserved: {key}")
        if _is_native_block_list(child):
            canonical[key] = [_native_block_to_canonical(block) for block in child]
        else:
            canonical[key] = native_hcl_to_canonical(child)
    return canonical


def canonical_to_native_hcl(value: Any) -> Any:
    """Adapt the public canonical model to python-hcl2's lossless dict form."""
    if isinstance(value, list):
        return [canonical_to_native_hcl(item) for item in value]
    if isinstance(value, str):
        # python-hcl2 treats an unquoted string in its lossless dict form as an
        # HCL expression. JSON quoting marks a canonical string as literal.
        return json.dumps(value, ensure_ascii=False)
    if not isinstance(value, dict):
        return value
    if set(value) == {"__expression__"}:
        return "${" + value["__expression__"] + "}"
    if value.get("__is_block__") is True:
        body = {
            "__is_block__": True,
            **{
                key: canonical_to_native_hcl(child)
                for key, child in value.items()
                if key not in {"__is_block__", "__labels__"}
            },
        }
        for label in reversed(value.get("__labels__", [])):
            body = {json.dumps(label, ensure_ascii=False): body}
        return body

    converted: dict[str, Any] = {}
    for key, child in value.items():
        if _is_canonical_block_list(child):
            converted[key] = [canonical_to_native_hcl(block) for block in child]
        else:
            converted[key] = canonical_to_native_hcl(child)
    return converted


def _native_scalar_to_canonical(value: Any) -> Any:
    if isinstance(value, str):
        if value.startswith('"') and value.endswith('"'):
            return _decode_native_string(value)
        if value.startswith("${") and value.endswith("}"):
            return {"__expression__": value[2:-1]}
        # python-hcl2 uses unquoted strings in its lossless representation for
        # HCL expressions, including Terraform type constraints such as
        # `string` and `list(string)`.
        return {"__expression__": value}
    return value


def _decode_native_string(value: str) -> str:
    if value.startswith('"') and value.endswith('"'):
        try:
            decoded = json.loads(value)
        except json.JSONDecodeError:
            return value
        if isinstance(decoded, str):
            return decoded
    return value


def _is_native_block_list(value: Any) -> bool:
    return isinstance(value, list) and bool(value) and all(
        isinstance(item, dict) and _contains_native_block_marker(item) for item in value
    )


def _contains_native_block_marker(value: dict[str, Any]) -> bool:
    if value.get("__is_block__") is True:
        return True
    return any(isinstance(child, dict) and _contains_native_block_marker(child) for child in value.values())


def _is_canonical_block_list(value: Any) -> bool:
    return isinstance(value, list) and bool(value) and all(
        isinstance(item, dict) and item.get("__is_block__") is True for item in value
    )


def build_output_plans(
    sources: Iterable[SourceFile],
    documents: Iterable[dict[str, Any]],
    output_path: Path,
    *,
    input_is_directory: bool,
    output_format: str,
) -> list[OutputPlan]:
    """Calculate all destinations and contents before changing the filesystem."""
    _check_output_format(output_format)
    source_list = list(sources)
    document_list = list(documents)
    if len(source_list) != len(document_list):
        raise ValueError("each source must have one parsed document")
    output_is_directory = (
        input_is_directory
        or output_path.is_dir()
        or (not output_path.exists() and not output_path.suffix)
    )
    if input_is_directory and (not output_path.is_dir() and output_path.suffix):
        # A suffix on a non-directory destination denotes a file path. Directory
        # input is intentionally never merged into one output file.
        raise InputError("directory input requires a directory output")

    plans: list[OutputPlan] = []
    destination_set: set[Path] = set()
    for source, document in zip(source_list, document_list):
        if output_is_directory:
            destination = output_path / source.relative_path
            destination = destination.with_suffix(OUTPUT_SUFFIXES[output_format])
        else:
            destination = output_path
        destination = destination.resolve(strict=False)
        if destination in destination_set:
            raise InputError(f"output collision: {destination}")
        destination_set.add(destination)
        plans.append(OutputPlan(source, destination, serialize_document(document, output_format)))
    return plans


def publish(plans: Iterable[OutputPlan], *, overwrite: bool) -> None:
    """Stage all output first, then publish each file using atomic replacement."""
    plan_list = list(plans)
    existing = [plan.destination for plan in plan_list if plan.destination.exists()]
    if existing and not overwrite:
        raise InputError(f"output already exists: {existing[0]} (use --overwrite to replace it)")

    staging = Path(tempfile.mkdtemp(prefix="hcl-utils-"))
    published: list[Path] = []
    try:
        staged: list[tuple[Path, Path]] = []
        for index, plan in enumerate(plan_list):
            staged_path = staging / str(index)
            staged_path.write_text(plan.content, encoding="utf-8")
            staged.append((staged_path, plan.destination))
        for staged_path, destination in staged:
            destination.parent.mkdir(parents=True, exist_ok=True)
            os.replace(staged_path, destination)
            published.append(destination)
    except OSError as exc:
        suffix = f" Published: {', '.join(map(str, published))}." if published else ""
        raise PublicationError(f"could not publish outputs: {exc}.{suffix}") from exc
    finally:
        shutil.rmtree(staging, ignore_errors=True)


def _check_input_format(format_name: str) -> None:
    if format_name not in INPUT_FORMATS:
        raise ValueError(f"unsupported format: {format_name}")


def _check_output_format(format_name: str) -> None:
    if format_name not in OUTPUT_FORMATS:
        raise ValueError(f"unsupported format: {format_name}")
