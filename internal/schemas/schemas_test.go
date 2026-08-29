package schemas_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/0xHackerSpace/hcl-utils/internal/canonical"
	"github.com/0xHackerSpace/hcl-utils/internal/schemas"
)

func writeSchema(t *testing.T, name string, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("could not write %s: %s", path, err)
	}
	return path
}

func document(pairs ...any) *canonical.Object {
	object := canonical.NewObject()
	for index := 0; index+1 < len(pairs); index += 2 {
		object.Set(pairs[index].(string), pairs[index+1])
	}
	return object
}

func TestSchemaLoadsJSONSchemaFromAllSupportedFormats(t *testing.T) {
	cases := []struct {
		name    string
		content string
	}{
		{
			"schema.json",
			`{"type": "object", "required": ["name"], "properties": {"name": {"type": "string"}}}`,
		},
		{
			"schema.yaml",
			"type: object\nrequired: [name]\nproperties:\n  name:\n    type: string\n",
		},
		{
			"schema.hcl",
			"type = \"object\"\nrequired = [\"name\"]\nproperties = { name = { type = \"string\" } }\n",
		},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			path := writeSchema(t, testCase.name, testCase.content)

			validator, err := schemas.Load(path)
			if err != nil {
				t.Fatalf("could not load the schema: %s", err)
			}
			valid := validator.ValidateDocuments([]schemas.Document{
				{Source: "valid", Document: document("name", "value")},
			})
			if len(valid) != 0 {
				t.Fatalf("expected no violation, got %v", valid)
			}
			violations := validator.ValidateDocuments([]schemas.Document{
				{Source: "invalid", Document: document("name", int64(3))},
			})
			if len(violations) != 1 {
				t.Fatalf("expected one violation, got %v", violations)
			}
			if violations[0].Path != "$.name" {
				t.Fatalf("expected $.name, got %s", violations[0].Path)
			}
		})
	}
}

func TestSchemaReportsEveryViolationOfEveryDocument(t *testing.T) {
	path := writeSchema(t, "schema.yaml",
		"type: object\nrequired: [name]\nproperties:\n  ports:\n    type: array\n    items:\n      type: integer\n")
	validator, err := schemas.Load(path)
	if err != nil {
		t.Fatalf("could not load the schema: %s", err)
	}

	violations := validator.ValidateDocuments([]schemas.Document{
		{Source: "first", Document: document("ports", []any{int64(1), "two"})},
		{Source: "second", Document: document("name", "ok")},
	})

	if len(violations) != 2 {
		t.Fatalf("expected two violations, got %v", violations)
	}
	if violations[0].Source != "first" {
		t.Fatalf("expected the first document, got %s", violations[0].Source)
	}
	paths := []string{violations[0].Path, violations[1].Path}
	if !contains(paths, "$") || !contains(paths, "$.ports[1]") {
		t.Fatalf("expected the root and $.ports[1], got %v", paths)
	}
}

func TestSchemaRejectsUnsupportedExtensionAndInvalidSchema(t *testing.T) {
	path := writeSchema(t, "schema.txt", "{}")
	if _, err := schemas.Load(path); err == nil ||
		!strings.Contains(err.Error(), "schema extension must be") {
		t.Fatalf("expected an extension error, got %v", err)
	}

	invalid := writeSchema(t, "schema.yaml", "type: 3\n")
	if _, err := schemas.Load(invalid); err == nil ||
		!strings.Contains(err.Error(), "invalid Draft 2020-12 schema") {
		t.Fatalf("expected a schema error, got %v", err)
	}

	notAnObject := writeSchema(t, "schema.json", "[]")
	if _, err := schemas.Load(notAnObject); err == nil ||
		!strings.Contains(err.Error(), "schema root must be an object/map") {
		t.Fatalf("expected a root error, got %v", err)
	}
}

func contains(values []string, wanted string) bool {
	for _, value := range values {
		if value == wanted {
			return true
		}
	}
	return false
}
