package core_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/0xHackerSpace/hcl-utils/internal/canonical"
	"github.com/0xHackerSpace/hcl-utils/internal/core"
)

func write(t *testing.T, path string, content string) string {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("could not create %s: %s", filepath.Dir(path), err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("could not write %s: %s", path, err)
	}
	return path
}

func decode(t *testing.T, source string) *canonical.Object {
	t.Helper()
	document, err := core.DecodeHCL([]byte(source), "input.hcl")
	if err != nil {
		t.Fatalf("could not decode HCL: %s", err)
	}
	return document
}

func TestDiscoverSourcesRecursesWithoutFollowingSymlink(t *testing.T) {
	root := t.TempDir()
	write(t, filepath.Join(root, "main.tf"), "name = \"root\"\n")
	write(t, filepath.Join(root, "nested", "variables.hcl"), "name = \"nested\"\n")
	write(t, filepath.Join(root, "ignored.json"), "{}")
	write(t, filepath.Join(root, "outside", "hidden.tf"), "name = \"outside\"\n")
	if err := os.Symlink(filepath.Join(root, "outside"), filepath.Join(root, "linked")); err != nil {
		t.Fatalf("could not create a symbolic link: %s", err)
	}

	sources, err := core.DiscoverSources(root, "hcl")
	if err != nil {
		t.Fatalf("could not discover sources: %s", err)
	}

	found := []string{}
	for _, source := range sources {
		found = append(found, filepath.ToSlash(source.RelativePath))
	}
	expected := []string{"main.tf", "nested/variables.hcl", "outside/hidden.tf"}
	if strings.Join(found, ",") != strings.Join(expected, ",") {
		t.Fatalf("expected %v, got %v", expected, found)
	}
}

func TestDiscoverSourcesRejectsUnknownExtension(t *testing.T) {
	root := t.TempDir()
	path := write(t, filepath.Join(root, "document.txt"), "name = \"value\"\n")

	if _, err := core.DiscoverSources(path, "hcl"); err == nil ||
		!strings.Contains(err.Error(), "input file must use one of") {
		t.Fatalf("expected an extension error, got %v", err)
	}
}

func TestCanonicalExpressionAndBlockAreValid(t *testing.T) {
	block := canonical.NewObject()
	block.Set("__is_block__", true)
	block.Set("__labels__", []any{"aws_s3_bucket", "logs"})
	expression := canonical.NewObject()
	expression.Set("__expression__", "var.region")
	block.Set("region", expression)
	document := canonical.NewObject()
	document.Set("resource", []any{block})

	if err := core.ValidateCanonicalDocument(document); err != nil {
		t.Fatalf("expected a valid document, got %s", err)
	}
}

func TestCanonicalHCLSerializesBlockLabelsAndExpressions(t *testing.T) {
	block := canonical.NewObject()
	block.Set("__is_block__", true)
	block.Set("__labels__", []any{"aws_s3_bucket", "logs"})
	block.Set("bucket", "logs")
	expression := canonical.NewObject()
	expression.Set("__expression__", "var.region")
	block.Set("region", expression)
	document := canonical.NewObject()
	document.Set("resource", []any{block})

	content, err := core.SerializeDocument(document, "hcl")
	if err != nil {
		t.Fatalf("could not serialize: %s", err)
	}
	for _, fragment := range []string{
		`resource "aws_s3_bucket" "logs"`,
		`bucket = "logs"`,
		`region = var.region`,
	} {
		if !strings.Contains(content, fragment) {
			t.Fatalf("expected %q in:\n%s", fragment, content)
		}
	}
}

func TestHCLInputHasCanonicalBlocksAndExpressions(t *testing.T) {
	document := decode(t, `resource "aws_s3_bucket" "logs" { region = var.region }`)

	encoded, err := canonical.EncodeJSON(document)
	if err != nil {
		t.Fatalf("could not encode: %s", err)
	}
	expected := `{
  "resource": [
    {
      "__is_block__": true,
      "__labels__": [
        "aws_s3_bucket",
        "logs"
      ],
      "region": {
        "__expression__": "var.region"
      }
    }
  ]
}
`
	if string(encoded) != expected {
		t.Fatalf("expected:\n%s\ngot:\n%s", expected, string(encoded))
	}
}

func TestHCLInputPreservesNestedBlocksAndTypeExpressions(t *testing.T) {
	document := decode(t, `provider "aws" {
  default_tags { tags = local.common_tags }
}
variable "region" { type = string }
`)

	providers, _ := document.Get("provider")
	provider := providers.([]any)[0].(*canonical.Object)
	tagBlocks, _ := provider.Get("default_tags")
	tagBlock := tagBlocks.([]any)[0].(*canonical.Object)
	if marker, _ := tagBlock.Get("__is_block__"); marker != true {
		t.Fatalf("expected a nested block, got %v", marker)
	}
	tags, _ := tagBlock.Get("tags")
	if expression, ok := core.Expression(tags); !ok || expression != "local.common_tags" {
		t.Fatalf("expected local.common_tags, got %v", tags)
	}
	variables, _ := document.Get("variable")
	variableType, _ := variables.([]any)[0].(*canonical.Object).Get("type")
	if expression, ok := core.Expression(variableType); !ok || expression != "string" {
		t.Fatalf("expected the string type expression, got %v", variableType)
	}

	regenerated, err := core.SerializeDocument(document, "hcl")
	if err != nil {
		t.Fatalf("could not serialize: %s", err)
	}
	for _, fragment := range []string{"default_tags {", "type = string"} {
		if !strings.Contains(regenerated, fragment) {
			t.Fatalf("expected %q in:\n%s", fragment, regenerated)
		}
	}
}

func TestHCLJSONHCLRoundTripPreservesNestedBlockSemantics(t *testing.T) {
	root := t.TempDir()
	original := `terraform {
  required_providers {
    aws = { source = "hashicorp/aws" }
  }
}
provider "aws" {
  region = var.region
  default_tags { tags = local.common_tags }
}
resource "aws_security_group" "app" {
  ingress { cidr_blocks = ["10.0.0.0/16"] }
}
`
	hclPath := write(t, filepath.Join(root, "example.hcl"), original)
	jsonPath := filepath.Join(root, "example.json")

	document, err := core.ParseDocument(hclPath, "hcl")
	if err != nil {
		t.Fatalf("could not parse HCL: %s", err)
	}
	encoded, err := core.SerializeDocument(document, "json")
	if err != nil {
		t.Fatalf("could not serialize JSON: %s", err)
	}
	write(t, jsonPath, encoded)

	reloaded, err := core.ParseDocument(jsonPath, "json")
	if err != nil {
		t.Fatalf("could not parse JSON: %s", err)
	}
	regenerated, err := core.SerializeDocument(reloaded, "hcl")
	if err != nil {
		t.Fatalf("could not serialize HCL: %s", err)
	}
	for _, fragment := range []string{"default_tags {", "ingress {", "region = var.region"} {
		if !strings.Contains(regenerated, fragment) {
			t.Fatalf("expected %q in:\n%s", fragment, regenerated)
		}
	}
	if !canonical.Equal(document, decode(t, regenerated)) {
		t.Fatalf("the round trip changed the document:\n%s", regenerated)
	}
}

func TestYAMLRoundTripPreservesTheCanonicalDocument(t *testing.T) {
	document := decode(t, `variable "region" {
  type    = string
  default = "us-east-1"
  ports   = [80, 443]
  ratio   = 0.25
  enabled = true
}
`)
	root := t.TempDir()
	encoded, err := core.SerializeDocument(document, "yaml")
	if err != nil {
		t.Fatalf("could not serialize YAML: %s", err)
	}
	path := write(t, filepath.Join(root, "document.yaml"), encoded)

	reloaded, err := core.ParseDocument(path, "yaml")
	if err != nil {
		t.Fatalf("could not parse YAML: %s", err)
	}
	if !canonical.Equal(document, reloaded) {
		t.Fatalf("the YAML round trip changed the document:\n%s", encoded)
	}
}

func TestHCLInputRejectsReservedAttribute(t *testing.T) {
	_, err := core.DecodeHCL([]byte(`__private = "value"`), "input.hcl")
	if err == nil || !strings.Contains(err.Error(), "reserved") {
		t.Fatalf("expected a reserved attribute error, got %v", err)
	}
}

func TestHCLInputIgnoresComments(t *testing.T) {
	document := decode(t, "# backend settings\nname = \"value\"\n")

	if document.Len() != 1 {
		t.Fatalf("expected exactly one attribute, got %v", document.Keys())
	}
	if value, _ := document.Get("name"); value != "value" {
		t.Fatalf("expected the name attribute, got %v", value)
	}
}

func TestFileInputCanTargetANewDirectory(t *testing.T) {
	root := t.TempDir()
	source := write(t, filepath.Join(root, "main.tf"), "name = \"value\"\n")
	sources, err := core.DiscoverSources(source, "hcl")
	if err != nil {
		t.Fatalf("could not discover sources: %s", err)
	}
	document := canonical.NewObject()
	document.Set("name", "value")

	plans, err := core.BuildOutputPlans(
		sources, []*canonical.Object{document}, filepath.Join(root, "new-output"), false, "json",
	)
	if err != nil {
		t.Fatalf("could not build plans: %s", err)
	}
	expected := core.ResolvePath(filepath.Join(root, "new-output", "main.json"))
	if plans[0].Destination != expected {
		t.Fatalf("expected %s, got %s", expected, plans[0].Destination)
	}
}

func TestTFOutputSerializesHCLWithTFExtension(t *testing.T) {
	root := t.TempDir()
	source := write(t, filepath.Join(root, "main.tf"), "name = \"value\"\n")
	sources, err := core.DiscoverSources(source, "hcl")
	if err != nil {
		t.Fatalf("could not discover sources: %s", err)
	}
	document := canonical.NewObject()
	document.Set("name", "value")

	plans, err := core.BuildOutputPlans(
		sources, []*canonical.Object{document}, filepath.Join(root, "output"), false, "tf",
	)
	if err != nil {
		t.Fatalf("could not build plans: %s", err)
	}
	expected := core.ResolvePath(filepath.Join(root, "output", "main.tf"))
	if plans[0].Destination != expected {
		t.Fatalf("expected %s, got %s", expected, plans[0].Destination)
	}
	if !strings.Contains(plans[0].Content, `name = "value"`) {
		t.Fatalf("expected HCL content, got:\n%s", plans[0].Content)
	}
}

func TestDirectoryInputRejectsAFileOutput(t *testing.T) {
	root := t.TempDir()
	source := filepath.Join(root, "source")
	write(t, filepath.Join(source, "main.tf"), "name = \"value\"\n")
	sources, err := core.DiscoverSources(source, "hcl")
	if err != nil {
		t.Fatalf("could not discover sources: %s", err)
	}
	document := canonical.NewObject()
	document.Set("name", "value")

	_, err = core.BuildOutputPlans(
		sources, []*canonical.Object{document}, filepath.Join(root, "combined.hcl"), true, "hcl",
	)
	if err == nil || !strings.Contains(err.Error(), "directory input") {
		t.Fatalf("expected a directory output error, got %v", err)
	}
}

func TestCanonicalRejectsUnknownReservedAttribute(t *testing.T) {
	document := canonical.NewObject()
	document.Set("__private", "value")

	if err := core.ValidateCanonicalDocument(document); err == nil ||
		!strings.Contains(err.Error(), "reserved") {
		t.Fatalf("expected a reserved attribute error, got %v", err)
	}
}

func TestCanonicalRejectsBadExpressionShape(t *testing.T) {
	expression := canonical.NewObject()
	expression.Set("__expression__", "var.name")
	expression.Set("extra", true)
	document := canonical.NewObject()
	document.Set("name", expression)

	if err := core.ValidateCanonicalDocument(document); err == nil ||
		!strings.Contains(err.Error(), "only key") {
		t.Fatalf("expected an expression shape error, got %v", err)
	}
}

func TestCanonicalRejectsLabelsWithoutBlock(t *testing.T) {
	document := canonical.NewObject()
	document.Set("__labels__", []any{"name"})

	if err := core.ValidateCanonicalDocument(document); err == nil ||
		!strings.Contains(err.Error(), "requires __is_block__") {
		t.Fatalf("expected a labels error, got %v", err)
	}
}

func TestPublishRefusesAnExistingDestinationWithoutOverwrite(t *testing.T) {
	root := t.TempDir()
	destination := write(t, filepath.Join(root, "main.json"), "{}\n")
	plans := []core.OutputPlan{{
		Source:      core.SourceFile{Path: "main.tf", RelativePath: "main.tf"},
		Destination: destination,
		Content:     "{\"name\": \"value\"}\n",
	}}

	err := core.Publish(plans, false)
	if err == nil || !strings.Contains(err.Error(), "already exists") {
		t.Fatalf("expected an overwrite error, got %v", err)
	}
	content, _ := os.ReadFile(destination)
	if string(content) != "{}\n" {
		t.Fatalf("the destination was modified: %s", content)
	}

	if err := core.Publish(plans, true); err != nil {
		t.Fatalf("could not publish with overwrite: %s", err)
	}
	content, _ = os.ReadFile(destination)
	if string(content) != "{\"name\": \"value\"}\n" {
		t.Fatalf("the destination was not replaced: %s", content)
	}
}

func TestBuildOutputPlansRejectsCollidingDestinations(t *testing.T) {
	root := t.TempDir()
	sources := []core.SourceFile{
		{Path: filepath.Join(root, "main.tf"), RelativePath: "main.tf"},
		{Path: filepath.Join(root, "main.hcl"), RelativePath: "main.hcl"},
	}
	document := canonical.NewObject()
	document.Set("name", "value")

	_, err := core.BuildOutputPlans(
		sources,
		[]*canonical.Object{document, document},
		filepath.Join(root, "output"),
		true,
		"json",
	)
	if err == nil || !strings.Contains(err.Error(), "output collision") {
		t.Fatalf("expected a collision error, got %v", err)
	}
}
