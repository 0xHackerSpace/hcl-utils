"""Command-line interface for hcl-utils."""

from __future__ import annotations

import argparse
import json
import sys
from pathlib import Path
from typing import Sequence

from .core import (
    Diagnostic,
    INPUT_FORMATS,
    InputError,
    OUTPUT_FORMATS,
    PublicationError,
    build_output_plans,
    discover_sources,
    parse_document,
    publish,
)
from .addons import (
    AddonContext,
    AddonDocument,
    AddonError,
    apply_addons,
    create_addon,
    list_addons,
)
from .contracts import (
    Contract,
    ContractError,
    create_contract,
    find_project_root,
    list_contracts,
    load_contract,
    resolve_contract_path,
)
from .schemas import SchemaError, load_schema, validate_documents


def build_parser() -> argparse.ArgumentParser:
    parser = argparse.ArgumentParser(prog="hcl-utils")
    subcommands = parser.add_subparsers(dest="command", required=True)
    for name in ("validate", "synth"):
        command = subcommands.add_parser(name)
        command.add_argument("--input", required=True, type=Path, help="input file or directory")
        command.add_argument("--input-format", choices=sorted(INPUT_FORMATS), default="hcl")
        command.add_argument("--diagnostic-format", choices=("text", "json"), default="text")
    synth = subcommands.choices["synth"]
    synth.add_argument("--output", required=True, type=Path, help="output file or directory")
    synth.add_argument("--output-format", choices=sorted(OUTPUT_FORMATS), default="hcl")
    synth.add_argument("--overwrite", action="store_true")

    contract = subcommands.add_parser("contract")
    contract_commands = contract.add_subparsers(dest="contract_command", required=True)
    create = contract_commands.add_parser("create")
    create.add_argument("name")
    _add_contract_synthesis_arguments(create)
    create.add_argument("--overwrite", action="store_true")
    contract_commands.add_parser("list")
    run = contract_commands.add_parser("run")
    run.add_argument("name")
    run.add_argument("--overwrite", action="store_true")
    run.add_argument("--diagnostic-format", choices=("text", "json"), default="text")

    addons = subcommands.add_parser("addons")
    addon_commands = addons.add_subparsers(dest="addon_command", required=True)
    addon_create = addon_commands.add_parser("create")
    addon_create.add_argument("name")
    addon_create.add_argument("--overwrite", action="store_true")
    addon_commands.add_parser("list")
    return parser


def main(argv: Sequence[str] | None = None) -> int:
    parser = build_parser()
    arguments = parser.parse_args(argv)
    if arguments.command == "contract":
        return _run_contract(arguments)
    if arguments.command == "addons":
        return _run_addons(arguments)
    return _run_document_command(arguments)


def _run_document_command(arguments: argparse.Namespace) -> int:
    diagnostics: list[Diagnostic] = []
    try:
        sources = discover_sources(arguments.input, arguments.input_format)
        documents = []
        for source in sources:
            try:
                documents.append(parse_document(source.path, arguments.input_format))
            except InputError as exc:
                diagnostics.append(Diagnostic(source.path, str(exc)))
        if diagnostics:
            _write_diagnostics(diagnostics, arguments.diagnostic_format)
            return 1
        if arguments.command == "validate":
            return 0

        plans = build_output_plans(
            sources,
            documents,
            arguments.output,
            input_is_directory=arguments.input.is_dir(),
            output_format=arguments.output_format,
        )
        publish(plans, overwrite=arguments.overwrite)
        return 0
    except (InputError, PublicationError) as exc:
        _write_diagnostics([Diagnostic(arguments.input, str(exc))], arguments.diagnostic_format)
        return 1


def _run_contract(arguments: argparse.Namespace) -> int:
    try:
        if arguments.contract_command == "create":
            project = find_project_root(Path.cwd(), create=True)
            contract = Contract(
                arguments.name,
                arguments.input,
                arguments.output,
                arguments.input_format,
                arguments.output_format,
                tuple(arguments.addons),
                arguments.addons_mode,
                arguments.schema,
            )
            create_contract(project, contract, overwrite=arguments.overwrite)
            return 0

        project = find_project_root(Path.cwd())
        if arguments.contract_command == "list":
            contracts, errors = list_contracts(project)
            _write_contract_table(contracts)
            if errors:
                _write_diagnostics([Diagnostic(path, message) for path, message in errors], "text")
                return 1
            return 0

        contract = load_contract(project, arguments.name)
        return _synthesize(
            resolve_contract_path(project, contract.input),
            contract.input_format,
            resolve_contract_path(project, contract.output),
            contract.output_format,
            arguments.overwrite,
            arguments.diagnostic_format,
            project_root=project,
            contract_name=contract.name,
            addon_names=contract.addons,
            addons_mode=contract.addons_mode,
            schema_path=resolve_contract_path(project, contract.schema) if contract.schema else None,
        )
    except ContractError as exc:
        _write_diagnostics([Diagnostic(Path.cwd(), str(exc))], getattr(arguments, "diagnostic_format", "text"))
        return 1


def _run_addons(arguments: argparse.Namespace) -> int:
    try:
        if arguments.addon_command == "create":
            project = find_project_root(Path.cwd(), create=True)
            create_addon(project, arguments.name, overwrite=arguments.overwrite)
            return 0
        project = find_project_root(Path.cwd())
        addons, errors = list_addons(project)
        _write_addon_table(addons)
        if errors:
            _write_diagnostics([Diagnostic(path, message) for path, message in errors], "text")
            return 1
        return 0
    except (ContractError, AddonError) as exc:
        path = exc.path if isinstance(exc, AddonError) and exc.path else Path.cwd()
        _write_diagnostics([Diagnostic(path, str(exc))], "text")
        return 1


def _synthesize(
    input_path: Path,
    input_format: str,
    output_path: Path,
    output_format: str,
    overwrite: bool,
    diagnostic_format: str,
    *,
    project_root: Path | None = None,
    contract_name: str | None = None,
    addon_names: tuple[str, ...] = (),
    addons_mode: str = "batch",
    schema_path: Path | None = None,
) -> int:
    diagnostics: list[Diagnostic] = []
    try:
        sources = discover_sources(input_path, input_format)
        documents = []
        for source in sources:
            try:
                documents.append(parse_document(source.path, input_format))
            except InputError as exc:
                diagnostics.append(Diagnostic(source.path, str(exc)))
        if diagnostics:
            _write_diagnostics(diagnostics, diagnostic_format)
            return 1
        if schema_path is not None:
            validator = load_schema(schema_path)
            violations = validate_documents(validator, ((source.path, document) for source, document in zip(sources, documents)))
            if violations:
                _write_diagnostics(
                    [Diagnostic(violation.source, violation.format()) for violation in violations], diagnostic_format
                )
                return 1
        if addon_names:
            if project_root is None or contract_name is None:
                raise ValueError("addons require a project root and contract name")
            addon_documents = [
                AddonDocument(document, source.path, source.relative_path)
                for source, document in zip(sources, documents)
            ]
            context = AddonContext(
                project_root=project_root,
                contract_name=contract_name,
                input_format=input_format,
                output_format=output_format,
                addons_mode=addons_mode,
            )
            documents = [item.data for item in apply_addons(project_root, context, addon_names, addon_documents)]
        plans = build_output_plans(
            sources,
            documents,
            output_path,
            input_is_directory=input_path.is_dir(),
            output_format=output_format,
        )
        publish(plans, overwrite=overwrite)
        return 0
    except (InputError, PublicationError, AddonError, SchemaError) as exc:
        path = exc.path if isinstance(exc, (AddonError, SchemaError)) and exc.path else input_path
        _write_diagnostics([Diagnostic(path, str(exc))], diagnostic_format)
        return 1


def _add_contract_synthesis_arguments(parser: argparse.ArgumentParser) -> None:
    parser.add_argument("--input", required=True, type=Path, help="project-relative input path")
    parser.add_argument("--output", required=True, type=Path, help="project-relative output path")
    parser.add_argument("--input-format", choices=sorted(INPUT_FORMATS), default="hcl")
    parser.add_argument("--output-format", choices=sorted(OUTPUT_FORMATS), default="hcl")
    parser.add_argument("--addons", action="append", default=[])
    parser.add_argument("--addons-mode", choices=("batch", "each"), default="batch")
    parser.add_argument("--schema", type=Path, help="project-relative JSON Schema path")


def _write_contract_table(contracts: list[Contract]) -> None:
    if not contracts:
        print("Nenhum contrato encontrado.")
        return
    rows = [(item.name, item.input.as_posix(), item.output.as_posix(), item.input_format, item.output_format) for item in contracts]
    headers = ("NAME", "INPUT", "OUTPUT", "INPUT FORMAT", "OUTPUT FORMAT")
    widths = [max(len(header), *(len(row[index]) for row in rows)) for index, header in enumerate(headers)]
    print("  ".join(header.ljust(widths[index]) for index, header in enumerate(headers)))
    for row in rows:
        print("  ".join(value.ljust(widths[index]) for index, value in enumerate(row)))


def _write_addon_table(addons: list[Path]) -> None:
    if not addons:
        print("Nenhum addon encontrado.")
        return
    print("NAME")
    for addon in addons:
        print(addon.stem)


def _write_diagnostics(diagnostics: list[Diagnostic], diagnostic_format: str) -> None:
    if diagnostic_format == "json":
        print(json.dumps([diagnostic.as_dict() for diagnostic in diagnostics]), file=sys.stderr)
        return
    for diagnostic in diagnostics:
        print(f"{diagnostic.path}: {diagnostic.message}", file=sys.stderr)
