package ows

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/0xHackerSpace/hcl-utils/internal/canonical"
	"github.com/0xHackerSpace/hcl-utils/internal/core"
)

// exampleDirectory holds the workflow the ticket documents. Mapping it here
// keeps the documented example and the implementation from drifting apart.
var exampleDirectory = filepath.Join("..", "..", "docs", "chamados", "0001-ows")

func loadSchema(t *testing.T) *Schema {
	t.Helper()
	schema, err := LoadSchema()
	if err != nil {
		t.Fatalf("LoadSchema() error = %v", err)
	}
	return schema
}

func mapHCL(t *testing.T, source string) (*canonical.Object, []Problem) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "workflow.hcl")
	if err := os.WriteFile(path, []byte(source), 0o600); err != nil {
		t.Fatalf("could not write input: %v", err)
	}
	document, err := core.ParseDocument(path, "hcl")
	if err != nil {
		t.Fatalf("ParseDocument() error = %v", err)
	}
	return loadSchema(t).Map(document)
}

func TestMapMatchesTheDocumentedExample(t *testing.T) {
	document, err := core.ParseDocument(filepath.Join(exampleDirectory, "aprovacao-pedido.hcl"), "hcl")
	if err != nil {
		t.Fatalf("ParseDocument() error = %v", err)
	}
	mapped, problems := loadSchema(t).Map(document)
	if len(problems) > 0 {
		t.Fatalf("Map() problems = %v", problems)
	}
	encoded, err := canonical.EncodeJSON(mapped)
	if err != nil {
		t.Fatalf("EncodeJSON() error = %v", err)
	}
	expected, err := os.ReadFile(filepath.Join(exampleDirectory, "aprovacao-pedido.json"))
	if err != nil {
		t.Fatalf("could not read the documented output: %v", err)
	}
	if string(encoded) != string(expected) {
		t.Errorf("mapping drifted from the documented example:\n%s", encoded)
	}
}

func TestMapMovesLabelsIntoProperties(t *testing.T) {
	mapped, problems := mapHCL(t, `
state "operation" "Greet" {
  action "greet" {
    functionRef { refName = "hello" }
  }
  end = true
}
`)
	if len(problems) > 0 {
		t.Fatalf("Map() problems = %v", problems)
	}
	states, _ := mapped.Get("states")
	items, ok := states.([]any)
	if !ok || len(items) != 1 {
		t.Fatalf("states = %#v, want one element", states)
	}
	state := items[0].(*canonical.Object)
	if value, _ := state.Get("type"); value != "operation" {
		t.Errorf("type = %v, want operation", value)
	}
	if value, _ := state.Get("name"); value != "Greet" {
		t.Errorf("name = %v, want Greet", value)
	}
	actions, _ := state.Get("actions")
	if _, ok := actions.([]any); !ok {
		t.Errorf("actions = %#v, want a list", actions)
	}
	action := actions.([]any)[0].(*canonical.Object)
	if _, ok := action.Get("functionRef"); !ok {
		t.Error("functionRef is missing")
	}
	if _, isList := mustGet(t, action, "functionRef").([]any); isList {
		t.Error("functionRef should be a single object, not a list")
	}
}

func TestMapRejectsLabelDeclaredAsAttribute(t *testing.T) {
	_, problems := mapHCL(t, `
state "operation" "Greet" {
  name = "Outro"
  end  = true
}
`)
	requireProblem(t, problems, "vem do rótulo do bloco")
}

func TestMapRejectsRepeatedSingleBlock(t *testing.T) {
	_, problems := mapHCL(t, `
state "operation" "Greet" {
  action "greet" {
    functionRef { refName = "a" }
    functionRef { refName = "b" }
  }
}
`)
	requireProblem(t, problems, "espera um único \"functionRef\"")
}

func TestMapRejectsCollectionDeclaredTwice(t *testing.T) {
	_, problems := mapHCL(t, `
functions = "file://definicoes.json"

function "hello" {
  operation = "file://api.json#hello"
}
`)
	requireProblem(t, problems, "já foi declarado")
}

func TestMapRejectsHCLExpressions(t *testing.T) {
	_, problems := mapHCL(t, `
state "operation" "Greet" {
  action "greet" {
    functionRef { refName = local.name }
  }
}
`)
	requireProblem(t, problems, "não tem significado em OWS")
}

func TestMapRejectsUnknownBlock(t *testing.T) {
	_, problems := mapHCL(t, `
resource "aws_s3_bucket" "logs" {
  bucket = "logs"
}
`)
	requireProblem(t, problems, "a especificação não define")
}

func TestMapRejectsWrongLabelCount(t *testing.T) {
	_, problems := mapHCL(t, `
state "Greet" {
  end = true
}
`)
	requireProblem(t, problems, "espera 2 rótulo(s)")
}

func mustGet(t *testing.T, object *canonical.Object, key string) any {
	t.Helper()
	value, ok := object.Get(key)
	if !ok {
		t.Fatalf("%q is missing", key)
	}
	return value
}

func requireProblem(t *testing.T, problems []Problem, fragment string) {
	t.Helper()
	for _, problem := range problems {
		if strings.Contains(problem.Message, fragment) {
			return
		}
	}
	t.Fatalf("no problem mentions %q; got %v", fragment, problems)
}
