"""Command-line interface for hcl-utils."""

from __future__ import annotations

import argparse
import json
import sys
from pathlib import Path
from typing import Sequence

from .core import (
    FORMATS,
    Diagnostic,
    InputError,
    PublicationError,
    build_output_plans,
    discover_sources,
    parse_document,
    publish,
)


def build_parser() -> argparse.ArgumentParser:
    parser = argparse.ArgumentParser(prog="hcl-utils")
    subcommands = parser.add_subparsers(dest="command", required=True)
    for name in ("validate", "synth"):
        command = subcommands.add_parser(name)
        command.add_argument("--input", required=True, type=Path, help="input file or directory")
        command.add_argument("--input-format", choices=sorted(FORMATS), default="hcl")
        command.add_argument("--diagnostic-format", choices=("text", "json"), default="text")
    synth = subcommands.choices["synth"]
    synth.add_argument("--output", required=True, type=Path, help="output file or directory")
    synth.add_argument("--output-format", choices=sorted(FORMATS), default="hcl")
    synth.add_argument("--overwrite", action="store_true")
    return parser


def main(argv: Sequence[str] | None = None) -> int:
    parser = build_parser()
    arguments = parser.parse_args(argv)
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


def _write_diagnostics(diagnostics: list[Diagnostic], diagnostic_format: str) -> None:
    if diagnostic_format == "json":
        print(json.dumps([diagnostic.as_dict() for diagnostic in diagnostics]), file=sys.stderr)
        return
    for diagnostic in diagnostics:
        print(f"{diagnostic.path}: {diagnostic.message}", file=sys.stderr)
