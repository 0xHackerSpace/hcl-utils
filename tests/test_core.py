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
from hcl_utils.schemas import load_schema, validate_documents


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


def test_hcl_input_ignores_python_hcl2_comment_metadata() -> None:
    import hcl2

    document = native_hcl_to_canonical(hcl2.loads('# backend settings\nname = "value"\n'))

    assert document == {"name": "value"}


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


def test_tf_output_serializes_hcl_with_tf_extension(tmp_path: Path) -> None:
    source = tmp_path / "main.tf"
    source.write_text('name = "value"\n')
    sources = discover_sources(source, "hcl")

    plans = build_output_plans(
        sources,
        [{"name": "value"}],
        tmp_path / "output",
        input_is_directory=False,
        output_format="tf",
    )

    assert plans[0].destination == (tmp_path / "output/main.tf").resolve()
    assert 'name = "value"' in plans[0].content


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


def test_contract_create_list_and_run_from_subdirectory(
    tmp_path: Path, monkeypatch: pytest.MonkeyPatch, capsys: pytest.CaptureFixture[str]
) -> None:
    (tmp_path / "assets/hcl").mkdir(parents=True)
    (tmp_path / "assets/hcl/main.tf").write_text('name = "value"\n')
    monkeypatch.chdir(tmp_path)

    assert main(
        [
            "contract",
            "create",
            "gerar-json",
            "--input",
            "assets/hcl",
            "--output",
            "assets/output",
            "--output-format",
            "json",
        ]
    ) == 0
    contract_file = tmp_path / ".hcl-utils/contracts/gerar-json.yaml"
    assert contract_file.is_file()

    assert main(["contract", "list"]) == 0
    assert "gerar-json" in capsys.readouterr().out

    child = tmp_path / "assets/hcl"
    monkeypatch.chdir(child)
    assert main(["contract", "run", "gerar-json"]) == 0
    assert (tmp_path / "assets/output/main.json").is_file()


def test_contract_create_rejects_absolute_and_duplicate_paths(
    tmp_path: Path, monkeypatch: pytest.MonkeyPatch, capsys: pytest.CaptureFixture[str]
) -> None:
    monkeypatch.chdir(tmp_path)
    assert main(
        [
            "contract",
            "create",
            "valid-contract",
            "--input",
            "input",
            "--output",
            "output",
        ]
    ) == 0
    assert main(
        [
            "contract",
            "create",
            "valid-contract",
            "--input",
            "input",
            "--output",
            "output",
        ]
    ) == 1
    assert "already exists" in capsys.readouterr().err

    assert main(
        [
            "contract",
            "create",
            "absolute-path",
            "--input",
            str(tmp_path / "input"),
            "--output",
            "output",
        ]
    ) == 1
    assert "relative" in capsys.readouterr().err


def test_contract_list_reports_invalid_recipes_and_run_reports_missing_contract(
    tmp_path: Path, monkeypatch: pytest.MonkeyPatch, capsys: pytest.CaptureFixture[str]
) -> None:
    directory = tmp_path / ".hcl-utils/contracts"
    directory.mkdir(parents=True)
    (directory / "bad.yaml").write_text("version: 99\ninput: a\noutput: b\n")
    monkeypatch.chdir(tmp_path)

    assert main(["contract", "list"]) == 1
    captured = capsys.readouterr()
    assert "version must be 1" in captured.err

    assert main(["contract", "run", "missing", "--diagnostic-format", "json"]) == 1
    errors = __import__("json").loads(capsys.readouterr().err)
    assert errors[0]["message"] == "contract not found: missing"


def test_batch_addon_transforms_all_contract_documents(
    tmp_path: Path, monkeypatch: pytest.MonkeyPatch
) -> None:
    (tmp_path / "assets/input").mkdir(parents=True)
    (tmp_path / "assets/input/one.tf").write_text('name = "one"\n')
    (tmp_path / "assets/input/two.tf").write_text('name = "two"\n')
    monkeypatch.chdir(tmp_path)
    assert main(["addons", "create", "add-batch"]) == 0
    (tmp_path / ".hcl-utils/addons/add-batch.py").write_text(
        "def run(data):\n"
        "    for document in data.documents:\n"
        "        document.data['addon'] = 'batch'\n"
        "    return data\n"
    )
    assert main(
        [
            "contract",
            "create",
            "batch-contract",
            "--input",
            "assets/input",
            "--output",
            "assets/output",
            "--output-format",
            "json",
            "--addons",
            "add-batch",
        ]
    ) == 0

    assert main(["contract", "run", "batch-contract"]) == 0
    assert __import__("json").loads((tmp_path / "assets/output/one.json").read_text())["addon"] == "batch"
    assert __import__("json").loads((tmp_path / "assets/output/two.json").read_text())["addon"] == "batch"


def test_each_addon_receives_one_document_and_preserves_output_mapping(
    tmp_path: Path, monkeypatch: pytest.MonkeyPatch
) -> None:
    (tmp_path / "assets/input").mkdir(parents=True)
    (tmp_path / "assets/input/main.tf").write_text('name = "value"\n')
    monkeypatch.chdir(tmp_path)
    assert main(["addons", "create", "add-each"]) == 0
    (tmp_path / ".hcl-utils/addons/add-each.py").write_text(
        "def run(data):\n"
        "    assert data.documents is None\n"
        "    data.document.data['relative'] = data.document.relative_path.as_posix()\n"
        "    return data\n"
    )
    assert main(
        [
            "contract",
            "create",
            "each-contract",
            "--input",
            "assets/input",
            "--output",
            "assets/output",
            "--output-format",
            "json",
            "--addons",
            "add-each",
            "--addons-mode",
            "each",
        ]
    ) == 0

    assert main(["contract", "run", "each-contract"]) == 0
    document = __import__("json").loads((tmp_path / "assets/output/main.json").read_text())
    assert document["relative"] == "main.tf"


def test_bad_addon_aborts_contract_before_publication(
    tmp_path: Path, monkeypatch: pytest.MonkeyPatch, capsys: pytest.CaptureFixture[str]
) -> None:
    (tmp_path / "assets/input").mkdir(parents=True)
    (tmp_path / "assets/input/main.tf").write_text('name = "value"\n')
    monkeypatch.chdir(tmp_path)
    assert main(["addons", "create", "bad-return"]) == 0
    (tmp_path / ".hcl-utils/addons/bad-return.py").write_text("def run(data):\n    return None\n")
    assert main(
        [
            "contract",
            "create",
            "bad-contract",
            "--input",
            "assets/input",
            "--output",
            "assets/output",
            "--output-format",
            "json",
            "--addons",
            "bad-return",
        ]
    ) == 0

    assert main(["contract", "run", "bad-contract"]) == 1
    assert "must return AddonData" in capsys.readouterr().err
    assert not (tmp_path / "assets/output/main.json").exists()


def test_addons_list_reports_invalid_modules(
    tmp_path: Path, monkeypatch: pytest.MonkeyPatch, capsys: pytest.CaptureFixture[str]
) -> None:
    directory = tmp_path / ".hcl-utils/addons"
    directory.mkdir(parents=True)
    (directory / "no-run.py").write_text("value = 1\n")
    monkeypatch.chdir(tmp_path)

    assert main(["addons", "list"]) == 1
    assert "must expose callable run" in capsys.readouterr().err


@pytest.mark.parametrize(
    ("filename", "content"),
    [
        (
            "schema.json",
            '{"type": "object", "required": ["name"], "properties": {"name": {"type": "string"}}}',
        ),
        (
            "schema.yaml",
            "type: object\nrequired: [name]\nproperties:\n  name:\n    type: string\n",
        ),
        (
            "schema.hcl",
            'type = "object"\nrequired = ["name"]\nproperties = { name = { type = "string" } }\n',
        ),
    ],
)
def test_schema_loads_json_schema_from_all_supported_formats(
    tmp_path: Path, filename: str, content: str
) -> None:
    path = tmp_path / filename
    path.write_text(content)

    validator = load_schema(path)

    assert validate_documents(validator, [(tmp_path / "valid", {"name": "value"})]) == []
    violations = validate_documents(validator, [(tmp_path / "invalid", {"name": 3})])
    assert len(violations) == 1
    assert violations[0].path == "$.name"


def test_contract_schema_blocks_addons_and_output_on_violations(
    tmp_path: Path, monkeypatch: pytest.MonkeyPatch, capsys: pytest.CaptureFixture[str]
) -> None:
    (tmp_path / "assets/input").mkdir(parents=True)
    (tmp_path / "assets/input/main.tf").write_text('wrong = "value"\n')
    schema_dir = tmp_path / ".hcl-utils/schemas"
    schema_dir.mkdir(parents=True)
    (schema_dir / "required-name.yaml").write_text("type: object\nrequired: [name]\n")
    monkeypatch.chdir(tmp_path)
    assert main(["addons", "create", "must-not-run"]) == 0
    sentinel = tmp_path / "addon-ran"
    (tmp_path / ".hcl-utils/addons/must-not-run.py").write_text(
        f"from pathlib import Path\n\ndef run(data):\n    Path({str(sentinel)!r}).write_text('ran')\n    return data\n"
    )
    assert main(
        [
            "contract",
            "create",
            "schema-contract",
            "--input",
            "assets/input",
            "--output",
            "assets/output",
            "--output-format",
            "json",
            "--schema",
            ".hcl-utils/schemas/required-name.yaml",
            "--addons",
            "must-not-run",
        ]
    ) == 0

    assert main(["contract", "run", "schema-contract"]) == 1
    assert "'name' is a required property" in capsys.readouterr().err
    assert not sentinel.exists()
    assert not (tmp_path / "assets/output/main.json").exists()
