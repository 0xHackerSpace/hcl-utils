from pathlib import Path

import pytest

from hcl_utils.cli import main
from hcl_utils.core import (
    InputError,
    build_output_plans,
    discover_sources,
    native_hcl_to_canonical,
    parse_document,
    serialize_document,
    validate_canonical_document,
)


def test_discover_sources_recurses_without_following_symlink(tmp_path: Path) -> None:
    (tmp_path / "main.tf").write_text('name = "root"\n')
    nested = tmp_path / "nested"
    nested.mkdir()
    (nested / "variables.hcl").write_text('name = "nested"\n')
    (tmp_path / "ignored.json").write_text("{}")

    sources = discover_sources(tmp_path, "hcl")

    assert [source.relative_path for source in sources] == [Path("main.tf"), Path("nested/variables.hcl")]


def test_canonical_expression_and_block_are_valid() -> None:
    validate_canonical_document(
        {
            "resource": [
                {
                    "__is_block__": True,
                    "__labels__": ["aws_s3_bucket", "logs"],
                    "region": {"__expression__": "var.region"},
                }
            ]
        }
    )


def test_canonical_hcl_serializes_block_labels_and_expressions() -> None:
    document = {
        "resource": [
            {
                "__is_block__": True,
                "__labels__": ["aws_s3_bucket", "logs"],
                "bucket": "logs",
                "region": {"__expression__": "var.region"},
            }
        ]
    }

    hcl = serialize_document(document, "hcl")

    assert 'resource "aws_s3_bucket" "logs"' in hcl
    assert 'bucket = "logs"' in hcl
    assert "region = var.region" in hcl


def test_hcl_input_has_canonical_blocks_and_expressions() -> None:
    import hcl2

    document = native_hcl_to_canonical(
        hcl2.loads('resource "aws_s3_bucket" "logs" { region = var.region }')
    )

    assert document == {
        "resource": [
            {
                "__is_block__": True,
                "__labels__": ["aws_s3_bucket", "logs"],
                "region": {"__expression__": "var.region"},
            }
        ]
    }


def test_hcl_input_preserves_nested_blocks_and_type_expressions() -> None:
    import hcl2

    document = native_hcl_to_canonical(
        hcl2.loads(
            'provider "aws" {\n'
            '  default_tags { tags = local.common_tags }\n'
            '}\n'
            'variable "region" { type = string }\n'
        )
    )

    assert document["provider"][0]["default_tags"][0]["__is_block__"] is True
    assert document["provider"][0]["default_tags"][0]["tags"] == {
        "__expression__": "local.common_tags"
    }
    assert document["variable"][0]["type"] == {"__expression__": "string"}

    regenerated = serialize_document(document, "hcl")
    assert "default_tags {" in regenerated
    assert "type = string" in regenerated


def test_hcl_json_hcl_round_trip_preserves_nested_block_semantics(tmp_path: Path) -> None:
    import hcl2

    original_hcl = (
        'terraform {\n'
        '  required_providers {\n'
        '    aws = { source = "hashicorp/aws" }\n'
        '  }\n'
        '}\n'
        'provider "aws" {\n'
        '  region = var.region\n'
        '  default_tags { tags = local.common_tags }\n'
        '}\n'
        'resource "aws_security_group" "app" {\n'
        '  ingress { cidr_blocks = ["10.0.0.0/16"] }\n'
        '}\n'
    )
    hcl_path = tmp_path / "example.hcl"
    json_path = tmp_path / "example.json"
    hcl_path.write_text(original_hcl)

    canonical = parse_document(hcl_path, "hcl")
    json_path.write_text(serialize_document(canonical, "json"))
    reloaded_canonical = parse_document(json_path, "json")
    regenerated_hcl = serialize_document(reloaded_canonical, "hcl")

    assert 'default_tags {' in regenerated_hcl
    assert 'ingress {' in regenerated_hcl
    assert 'region = var.region' in regenerated_hcl
    assert hcl2.loads(original_hcl) == hcl2.loads(regenerated_hcl)


def test_hcl_input_rejects_reserved_attribute() -> None:
    import hcl2

    with pytest.raises(InputError, match="reserved"):
        native_hcl_to_canonical(hcl2.loads('__private = "value"'))


def test_file_input_can_target_a_new_directory(tmp_path: Path) -> None:
    source = tmp_path / "main.tf"
    source.write_text('name = "value"\n')
    sources = discover_sources(source, "hcl")

    plans = build_output_plans(
        sources,
        [{"name": "value"}],
        tmp_path / "new-output",
        input_is_directory=False,
        output_format="json",
    )

    assert plans[0].destination == (tmp_path / "new-output/main.json").resolve()


def test_directory_input_rejects_a_file_output(tmp_path: Path) -> None:
    source = tmp_path / "source"
    source.mkdir()
    (source / "main.tf").write_text('name = "value"\n')
    sources = discover_sources(source, "hcl")

    with pytest.raises(InputError, match="directory input"):
        build_output_plans(
            sources,
            [{"name": "value"}],
            tmp_path / "combined.hcl",
            input_is_directory=True,
            output_format="hcl",
        )


def test_cli_reports_every_invalid_document_as_json(tmp_path: Path, capsys: pytest.CaptureFixture[str]) -> None:
    (tmp_path / "one.json").write_text("{")
    (tmp_path / "two.json").write_text("[")

    exit_code = main(
        [
            "validate",
            "--input",
            str(tmp_path),
            "--input-format",
            "json",
            "--diagnostic-format",
            "json",
        ]
    )

    errors = __import__("json").loads(capsys.readouterr().err)
    assert exit_code == 1
    assert len(errors) == 2


def test_cli_synthesizes_canonical_yaml_to_hcl(tmp_path: Path) -> None:
    source = tmp_path / "source.yaml"
    source.write_text(
        "resource:\n"
        "  - __is_block__: true\n"
        "    __labels__: [aws_s3_bucket, logs]\n"
        "    bucket: logs\n"
    )
    destination = tmp_path / "output.hcl"

    exit_code = main(
        [
            "synth",
            "--input",
            str(source),
            "--input-format",
            "yaml",
            "--output",
            str(destination),
        ]
    )

    assert exit_code == 0
    assert 'resource "aws_s3_bucket" "logs"' in destination.read_text()


def test_canonical_rejects_unknown_reserved_attribute() -> None:
    with pytest.raises(InputError, match="reserved"):
        validate_canonical_document({"__private": "value"})


def test_canonical_rejects_bad_expression_shape() -> None:
    with pytest.raises(InputError, match="only key"):
        validate_canonical_document({"name": {"__expression__": "var.name", "extra": True}})
