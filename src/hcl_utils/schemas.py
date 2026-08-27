"""Loading and Draft 2020-12 validation for contract schemas."""

from __future__ import annotations

import json
from dataclasses import dataclass
from pathlib import Path
from typing import Any, Iterable

import hcl2
import yaml
from jsonschema import Draft202012Validator
from jsonschema.exceptions import SchemaError as JsonSchemaError

from .core import native_hcl_to_canonical


SCHEMA_SUFFIXES = {".json", ".yaml", ".yml", ".hcl"}


class SchemaError(Exception):
    """A schema cannot be loaded or is not a valid JSON Schema."""

    def __init__(self, message: str, path: Path):
        super().__init__(message)
        self.path = path


@dataclass(frozen=True)
class SchemaViolation:
    source: Path
    path: str
    message: str

    def format(self) -> str:
        return f"{self.path}: {self.message}"


def load_schema(path: Path) -> Draft202012Validator:
    """Load JSON Schema data from JSON, YAML, or HCL and check its schema."""
    suffix = path.suffix.lower()
    if suffix not in SCHEMA_SUFFIXES:
        raise SchemaError("schema extension must be .json, .yaml, .yml, or .hcl", path)
    try:
        if suffix == ".json":
            schema = json.loads(path.read_text(encoding="utf-8"))
        elif suffix in {".yaml", ".yml"}:
            schema = yaml.safe_load(path.read_text(encoding="utf-8"))
        else:
            with path.open(encoding="utf-8") as stream:
                schema = native_hcl_to_canonical(hcl2.load(stream))
    except (OSError, ValueError, yaml.YAMLError, Exception) as exc:
        if isinstance(exc, (KeyboardInterrupt, SystemExit)):
            raise
        raise SchemaError(f"could not load schema: {exc}", path) from exc
    if not isinstance(schema, dict):
        raise SchemaError("schema root must be an object/map", path)
    try:
        Draft202012Validator.check_schema(schema)
    except JsonSchemaError as exc:
        raise SchemaError(f"invalid Draft 2020-12 schema: {exc.message}", path) from exc
    return Draft202012Validator(schema)


def validate_documents(
    validator: Draft202012Validator, documents: Iterable[tuple[Path, dict[str, Any]]]
) -> list[SchemaViolation]:
    """Collect all Draft 2020-12 violations across all input documents."""
    violations: list[SchemaViolation] = []
    for source, document in documents:
        for error in sorted(validator.iter_errors(document), key=lambda item: list(item.absolute_path)):
            path = "$" + "".join(f"[{part}]" if isinstance(part, int) else f".{part}" for part in error.absolute_path)
            violations.append(SchemaViolation(source, path, error.message))
    return violations
