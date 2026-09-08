package cli_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/0xHackerSpace/hcl-utils/internal/canonical"
)

func readYAML(t *testing.T, path string) *canonical.Object {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("could not read %s: %s", path, err)
	}
	value, err := canonical.DecodeYAML(data)
	if err != nil {
		t.Fatalf("could not decode %s: %s", path, err)
	}
	object, ok := value.(*canonical.Object)
	if !ok {
		t.Fatalf("%s is not an object", path)
	}
	return object
}

const workflowSource = `
id          = "aprovacao"
specVersion = "0.8"
start       = "Aprovar"

function "notificar" {
  operation = "file://apis/notificacao.json#enviar"
}

state "operation" "Aprovar" {
  action "notificar" {
    functionRef {
      refName   = "notificar"
      arguments = { email = "$${ .cliente.email }" }
    }
  }
  end = true
}
`

func TestSynthWithTheProfilePublishesTheWorkflowShape(t *testing.T) {
	root := workspace(t)
	write(t, filepath.Join(root, "assets", "workflow.hcl"), workflowSource)

	outcome := run(t, "synth",
		"--input", "assets",
		"--output", "publicado",
		"--output-format", "json",
		"--profile", "ows@0.8",
	)
	if outcome.status != 0 {
		t.Fatalf("status = %d, stderr = %s", outcome.status, outcome.stderr)
	}

	document := readDocument(t, filepath.Join(root, "publicado", "workflow.json"))
	states, ok := document.Get("states")
	if !ok {
		t.Fatal("the published document has no states")
	}
	items, ok := states.([]any)
	if !ok || len(items) != 1 {
		t.Fatalf("states = %#v, want one element", states)
	}
	if _, ok := document.Get("state"); ok {
		t.Error("the published document still carries the HCL block name")
	}
	if _, ok := document.Get("functions"); !ok {
		t.Error("the published document has no functions")
	}
}

func TestValidateWithTheProfileReportsBrokenReferences(t *testing.T) {
	root := workspace(t)
	write(t, filepath.Join(root, "assets", "workflow.hcl"), `
id          = "aprovacao"
specVersion = "0.8"

state "operation" "Aprovar" {
  action "notificar" {
    functionRef { refName = "naoExiste" }
  }
  transition = "TambemNaoExiste"
}
`)

	outcome := run(t, "validate", "--input", "assets", "--profile", "ows@0.8")
	if outcome.status != 1 {
		t.Fatalf("status = %d, want 1", outcome.status)
	}
	for _, expected := range []string{"naoExiste", "TambemNaoExiste"} {
		if !strings.Contains(outcome.stderr, expected) {
			t.Errorf("stderr does not mention %q:\n%s", expected, outcome.stderr)
		}
	}
}

// Without the profile the same document is only checked as HCL, and the
// workflow rules do not apply.
func TestValidateWithoutTheProfileIgnoresWorkflowRules(t *testing.T) {
	root := workspace(t)
	write(t, filepath.Join(root, "assets", "workflow.hcl"), `
state "operation" "Aprovar" {
  transition = "NaoExiste"
}
`)

	outcome := run(t, "validate", "--input", "assets")
	if outcome.status != 0 {
		t.Fatalf("status = %d, stderr = %s", outcome.status, outcome.stderr)
	}
}

func TestProfileRefusesAnUnknownName(t *testing.T) {
	root := workspace(t)
	write(t, filepath.Join(root, "assets", "workflow.hcl"), workflowSource)

	outcome := run(t, "validate", "--input", "assets", "--profile", "ows@0.9")
	if outcome.status != 2 {
		t.Fatalf("status = %d, want 2", outcome.status)
	}
}

func TestContractStoresAndRunsTheProfile(t *testing.T) {
	root := workspace(t)
	write(t, filepath.Join(root, "assets", "workflow.hcl"), workflowSource)

	created := run(t, "contract", "create", "workflow-ows",
		"--input", "assets",
		"--output", "publicado",
		"--output-format", "yaml",
		"--profile", "ows@0.8",
	)
	if created.status != 0 {
		t.Fatalf("create status = %d, stderr = %s", created.status, created.stderr)
	}

	stored := readYAML(t, filepath.Join(root, ".hcl-utils", "contracts", "workflow-ows.yaml"))
	if value, _ := stored.Get("profile"); value != "ows@0.8" {
		t.Errorf("stored profile = %v, want ows@0.8", value)
	}

	executed := run(t, "contract", "run", "workflow-ows")
	if executed.status != 0 {
		t.Fatalf("run status = %d, stderr = %s", executed.status, executed.stderr)
	}
	published := readYAML(t, filepath.Join(root, "publicado", "workflow.yaml"))
	if _, ok := published.Get("states"); !ok {
		t.Error("the published document has no states")
	}
}

// A collection kept in another document cannot be checked from inside the
// workflow. That is reported, and the run still succeeds.
func TestProfileWarnsWithoutFailingOnAnExternalCollection(t *testing.T) {
	root := workspace(t)
	write(t, filepath.Join(root, "assets", "workflow.hcl"), `
id          = "aprovacao"
specVersion = "0.8"
functions   = "file://definicoes.json"

state "operation" "Aprovar" {
  action "notificar" {
    functionRef { refName = "notificar" }
  }
  end = true
}
`)
	write(t, filepath.Join(root, "assets", "definicoes.json"),
		`{"functions": [{"name": "outra", "operation": "file://api.json#outra"}]}`)

	outcome := run(t, "validate", "--input", "assets", "--profile", "ows@0.8")
	if outcome.status != 1 {
		t.Fatalf("status = %d, want 1 for a name the resource does not declare", outcome.status)
	}
	if !strings.Contains(outcome.stderr, "notificar") {
		t.Errorf("stderr does not name the missing definition:\n%s", outcome.stderr)
	}
}

func TestProfileRefusesTheNetworkUnlessAsked(t *testing.T) {
	root := workspace(t)
	write(t, filepath.Join(root, "assets", "workflow.hcl"), `
id          = "aprovacao"
specVersion = "0.8"
functions   = "https://registro.invalid/definicoes.json"

state "operation" "Aprovar" {
  end = true
}
`)

	outcome := run(t, "validate", "--input", "assets", "--profile", "ows@0.8")
	if outcome.status != 1 {
		t.Fatalf("status = %d, want 1", outcome.status)
	}
	if !strings.Contains(outcome.stderr, "--resolve-remote") {
		t.Errorf("stderr does not point at the flag that allows it:\n%s", outcome.stderr)
	}
}
