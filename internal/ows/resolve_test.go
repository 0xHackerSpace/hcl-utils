package ows

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/0xHackerSpace/hcl-utils/internal/canonical"
	"github.com/0xHackerSpace/hcl-utils/internal/core"
)

func mapInRoot(t *testing.T, root string, source string) *canonical.Object {
	t.Helper()
	path := filepath.Join(root, "workflow.hcl")
	if err := os.WriteFile(path, []byte(source), 0o600); err != nil {
		t.Fatalf("could not write input: %v", err)
	}
	document, err := core.ParseDocument(path, "hcl")
	if err != nil {
		t.Fatalf("ParseDocument() error = %v", err)
	}
	mapped, problems := loadSchema(t).Map(document)
	if len(problems) > 0 {
		t.Fatalf("Map() problems = %v", problems)
	}
	return mapped
}

func TestResolveReadsACollectionFromTheProject(t *testing.T) {
	root := t.TempDir()
	resource := `{"functions": [{"name": "f", "operation": "file://api.json#f"}]}`
	if err := os.WriteFile(filepath.Join(root, "definicoes.json"), []byte(resource), 0o600); err != nil {
		t.Fatalf("could not write resource: %v", err)
	}
	document := mapInRoot(t, root, `
id          = "x"
specVersion = "0.8"
functions   = "file://definicoes.json"

state "operation" "A" {
  action "a" {
    functionRef { refName = "f" }
  }
  end = true
}
`)
	schema := loadSchema(t)
	resolved, problems := schema.Resolve(document, Resolution{Root: root})
	if len(problems) > 0 {
		t.Fatalf("Resolve() problems = %v", problems)
	}
	if problems := schema.Validate(resolved); len(problems) > 0 {
		t.Fatalf("Validate() problems = %v", problems)
	}
}

func TestResolveRefusesAPathOutsideTheProject(t *testing.T) {
	root := t.TempDir()
	document := mapInRoot(t, root, `
id          = "x"
specVersion = "0.8"
functions   = "file://../definicoes.json"

state "operation" "A" {
  end = true
}
`)
	_, problems := loadSchema(t).Resolve(document, Resolution{Root: root})
	requireProblem(t, problems, "sai da raiz do projeto")
}

func TestResolveRefusesTheNetworkUnlessAsked(t *testing.T) {
	root := t.TempDir()
	document := mapInRoot(t, root, `
id          = "x"
specVersion = "0.8"
functions   = "https://registro.invalid/definicoes.json"

state "operation" "A" {
  end = true
}
`)
	_, problems := loadSchema(t).Resolve(document, Resolution{Root: root})
	requireProblem(t, problems, "--resolve-remote")
}

func TestResolveReportsAResourceWithoutTheCollection(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "vazio.json"), []byte(`{"outra": []}`), 0o600); err != nil {
		t.Fatalf("could not write resource: %v", err)
	}
	document := mapInRoot(t, root, `
id          = "x"
specVersion = "0.8"
functions   = "file://vazio.json"

state "operation" "A" {
  end = true
}
`)
	_, problems := loadSchema(t).Resolve(document, Resolution{Root: root})
	requireProblem(t, problems, "precisa declarar \"functions\" na raiz")
}
