"""Storage and validation for reusable synthesis contracts."""

from __future__ import annotations

import re
from dataclasses import dataclass
from pathlib import Path
from typing import Any

import yaml

from .core import FORMATS


CONTRACT_DIRECTORY = Path(".hcl-utils") / "contracts"
CONTRACT_NAME = re.compile(r"[a-z0-9-]+\Z")


class ContractError(Exception):
    """A contract cannot be found, read, or validated."""


@dataclass(frozen=True)
class Contract:
    name: str
    input: Path
    output: Path
    input_format: str = "hcl"
    output_format: str = "hcl"

    def as_data(self) -> dict[str, object]:
        return {
            "version": 1,
            "input": self.input.as_posix(),
            "output": self.output.as_posix(),
            "input_format": self.input_format,
            "output_format": self.output_format,
        }


def find_project_root(start: Path, *, create: bool = False) -> Path:
    """Locate the nearest project containing .hcl-utils, optionally initializing it."""
    current = start.resolve()
    for candidate in (current, *current.parents):
        if (candidate / ".hcl-utils").is_dir():
            return candidate
    if create:
        return current
    raise ContractError("no contract project found (expected .hcl-utils in this directory or an ancestor)")


def validate_name(name: str) -> None:
    if not CONTRACT_NAME.fullmatch(name):
        raise ContractError("contract name must match [a-z0-9-]+")


def contract_path(project_root: Path, name: str) -> Path:
    validate_name(name)
    return project_root / CONTRACT_DIRECTORY / f"{name}.yaml"


def create_contract(project_root: Path, contract: Contract, *, overwrite: bool) -> Path:
    """Persist one validated contract without replacing it implicitly."""
    validate_contract(contract, project_root)
    path = contract_path(project_root, contract.name)
    if path.exists() and not overwrite:
        raise ContractError(f"contract already exists: {contract.name} (use --overwrite to replace it)")
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_text(yaml.safe_dump(contract.as_data(), allow_unicode=True, sort_keys=False), encoding="utf-8")
    return path


def load_contract(project_root: Path, name: str) -> Contract:
    path = contract_path(project_root, name)
    if not path.is_file():
        raise ContractError(f"contract not found: {name}")
    return load_contract_file(path, project_root)


def list_contracts(project_root: Path) -> tuple[list[Contract], list[tuple[Path, str]]]:
    """Return valid contracts and every invalid YAML contract found."""
    directory = project_root / CONTRACT_DIRECTORY
    if not directory.is_dir():
        return [], []
    contracts: list[Contract] = []
    errors: list[tuple[Path, str]] = []
    for path in sorted(directory.glob("*.yaml")):
        try:
            contracts.append(load_contract_file(path, project_root))
        except ContractError as exc:
            errors.append((path, str(exc)))
    return contracts, errors


def load_contract_file(path: Path, project_root: Path) -> Contract:
    try:
        data = yaml.safe_load(path.read_text(encoding="utf-8"))
    except (OSError, yaml.YAMLError) as exc:
        raise ContractError(str(exc)) from exc
    if not isinstance(data, dict):
        raise ContractError("contract must be a YAML object")

    expected = {"version", "input", "output", "input_format", "output_format"}
    unknown = set(data).difference(expected)
    if unknown:
        raise ContractError(f"unknown contract fields: {', '.join(sorted(unknown))}")
    if data.get("version") != 1:
        raise ContractError("contract version must be 1")
    input_value = data.get("input")
    output_value = data.get("output")
    if not isinstance(input_value, str) or not isinstance(output_value, str):
        raise ContractError("contract input and output must be strings")
    input_format = data.get("input_format", "hcl")
    output_format = data.get("output_format", "hcl")
    if input_format not in FORMATS or output_format not in FORMATS:
        raise ContractError("contract input_format and output_format must be hcl, json, or yaml")
    contract = Contract(path.stem, Path(input_value), Path(output_value), input_format, output_format)
    validate_contract(contract, project_root)
    return contract


def validate_contract(contract: Contract, project_root: Path) -> None:
    validate_name(contract.name)
    for label, value in (("input", contract.input), ("output", contract.output)):
        if value.is_absolute() or not _is_within(project_root, project_root / value):
            raise ContractError(f"contract {label} must be relative to the project")
    if contract.input_format not in FORMATS or contract.output_format not in FORMATS:
        raise ContractError("contract input_format and output_format must be hcl, json, or yaml")


def resolve_contract_path(project_root: Path, path: Path) -> Path:
    """Resolve a prevalidated contract path beneath its project root."""
    return (project_root / path).resolve(strict=False)


def _is_within(root: Path, candidate: Path) -> bool:
    try:
        candidate.resolve(strict=False).relative_to(root.resolve())
    except ValueError:
        return False
    return True
