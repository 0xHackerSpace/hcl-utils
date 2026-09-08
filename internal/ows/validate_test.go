package ows

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/0xHackerSpace/hcl-utils/internal/core"
)

func validateHCL(t *testing.T, source string) []Problem {
	t.Helper()
	mapped, problems := mapHCL(t, source)
	if len(problems) > 0 {
		t.Fatalf("Map() problems = %v", problems)
	}
	return loadSchema(t).Validate(mapped)
}

func TestValidateAcceptsTheDocumentedExample(t *testing.T) {
	document, err := core.ParseDocument(filepath.Join(exampleDirectory, "aprovacao-pedido.hcl"), "hcl")
	if err != nil {
		t.Fatalf("ParseDocument() error = %v", err)
	}
	schema := loadSchema(t)
	mapped, problems := schema.Map(document)
	if len(problems) > 0 {
		t.Fatalf("Map() problems = %v", problems)
	}
	if problems := schema.Validate(mapped); len(problems) > 0 {
		t.Fatalf("Validate() problems = %v", problems)
	}
}

func TestValidateReportsUnknownStateType(t *testing.T) {
	problems := validateHCL(t, `
id          = "x"
specVersion = "0.8"

state "aprovacao" "A" {
  end = true
}
`)
	requireProblem(t, problems, "tipo de estado \"aprovacao\" não existe")
}

// A wrong field inside one state used to fail every one of the eight state
// schemas at once. The report has to stay about the state that was written.
func TestValidateKeepsStateDiagnosticsNarrow(t *testing.T) {
	problems := validateHCL(t, `
id          = "x"
specVersion = "0.8"

state "switch" "A" {
  dataCondition "c" {
    condition  = 123
    transition = "A"
  }
  defaultCondition { transition = "A" }
}
`)
	if len(problems) > 4 {
		t.Errorf("Validate() returned %d problems, want a short report:\n%v", len(problems), problems)
	}
	requireProblem(t, problems, "want string")
	for _, problem := range problems {
		if strings.Contains(problem.Message, "eventConditions") {
			t.Errorf("report mentions a state type the document never used: %s", problem.Format())
		}
	}
}

func TestValidateResolvesReferences(t *testing.T) {
	problems := validateHCL(t, `
id          = "x"
specVersion = "0.8"

state "operation" "A" {
  action "a" {
    functionRef { refName = "naoExiste" }
  }
  transition = "NaoExiste"
}
`)
	requireProblem(t, problems, "\"naoExiste\" não corresponde a nada declarado em functions")
	requireProblem(t, problems, "\"NaoExiste\" não corresponde a nada declarado em states")
}

func TestValidateReportsDuplicateStateNames(t *testing.T) {
	problems := validateHCL(t, `
id          = "x"
specVersion = "0.8"
start       = "A"

state "operation" "A" {
  action "a" {
    functionRef { refName = "f" }
  }
  transition = "B"
}

state "operation" "B" {
  action "b" {
    functionRef { refName = "f" }
  }
  end = true
}

state "operation" "B" {
  action "c" {
    functionRef { refName = "f" }
  }
  end = true
}

function "f" { operation = "file://api.json#f" }
`)
	requireProblem(t, problems, "declarado mais de uma vez")
}

func TestValidateRejectsExpressionInsideALargerString(t *testing.T) {
	problems := validateHCL(t, `
id          = "x"
specVersion = "0.8"

function "f" { operation = "file://api.json#f" }

state "operation" "A" {
  action "a" {
    functionRef {
      refName   = "f"
      arguments = { saudacao = "Ola, $${ .nome }" }
    }
  }
  end = true
}
`)
	requireProblem(t, problems, "expressão precisa ser o valor inteiro")
}

// A collection declared by URI is not in the document, so its references
// cannot be checked. That is reported, and it does not fail the run.
func TestValidateWarnsWhenACollectionLivesOutsideTheDocument(t *testing.T) {
	problems := validateHCL(t, `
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
	requireProblem(t, problems, "declarado fora do documento")
	if Blocks(problems) {
		t.Errorf("an unchecked reference should not fail the run: %v", problems)
	}
}
