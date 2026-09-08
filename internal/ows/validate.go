package ows

import (
	"fmt"
	"strings"

	"github.com/0xHackerSpace/hcl-utils/internal/canonical"
	"github.com/0xHackerSpace/hcl-utils/internal/schemas"
	"github.com/santhosh-tekuri/jsonschema/v6"
)

// Validate checks one mapped document against the specification. The schema
// comes first and the rules no schema expresses come after, so a document that
// is structurally wrong is not also reported as semantically wrong.
func (s *Schema) Validate(document *canonical.Object) []Problem {
	problems := s.validateSchema(document)
	if Blocks(problems) {
		return problems
	}
	return append(problems, s.lint(document)...)
}

// validateSchema validates each state against the schema of its own type
// before validating the whole document. "states" is an anyOf over all eight
// state types, so a single wrong field otherwise fails every branch and buries
// the real cause under the seven types the document never used.
func (s *Schema) validateSchema(document *canonical.Object) []Problem {
	problems := []Problem{}
	for index, state := range statesOf(document) {
		pointer := fmt.Sprintf("$.states[%d]", index)
		rawType, _ := state.Get("type")
		stateType, ok := rawType.(string)
		if !ok {
			problems = append(problems, Problem{
				Pointer: pointer + ".type",
				Message: "todo estado precisa declarar seu tipo",
			})
			continue
		}
		schema, known := s.stateSchema(stateType, state)
		if !known {
			problems = append(problems, Problem{
				Pointer: pointer + ".type",
				Message: fmt.Sprintf(
					"tipo de estado %q não existe; a especificação define %s",
					stateType, strings.Join(StateTypes(), ", "),
				),
			})
			continue
		}
		for _, violation := range schemas.Explain(schema.Validate(canonical.ToPlain(state))) {
			problems = append(problems, Problem{
				Pointer: pointer + strings.TrimPrefix(violation.Path, "$"),
				Message: violation.Message,
			})
		}
	}

	for _, violation := range schemas.Explain(s.workflow.Validate(canonical.ToPlain(document))) {
		if strings.HasPrefix(violation.Path, "$.states[") {
			continue
		}
		problems = append(problems, Problem{Pointer: violation.Path, Message: violation.Message})
	}
	return dedupe(problems)
}

// stateSchema picks the narrowest schema that describes one state. A switch
// state is a choice between conditions on data and conditions on events, so
// the branch the document wrote is preferred over reporting both.
func (s *Schema) stateSchema(stateType string, state *canonical.Object) (*jsonschema.Schema, bool) {
	if stateType == "switch" {
		for field, schema := range s.switches {
			if state.Has(field) {
				return schema, true
			}
		}
	}
	schema, known := s.states[stateType]
	return schema, known
}

// dedupe drops repeated diagnostics. One wrong value can break the same rule
// in several branches of a choice, and reporting it once is enough.
func dedupe(problems []Problem) []Problem {
	seen := map[Problem]bool{}
	unique := make([]Problem, 0, len(problems))
	for _, problem := range problems {
		if seen[problem] {
			continue
		}
		seen[problem] = true
		unique = append(unique, problem)
	}
	return unique
}

// reference is one name a document uses to point at a definition it declares
// elsewhere.
type reference struct {
	collection string
	name       string
	pointer    string
}

// referenceKeys maps the properties that hold a name onto the collection the
// name has to be found in.
var referenceKeys = map[string]string{
	"transition":      "states",
	"nextState":       "states",
	"stateName":       "states",
	"compensatedBy":   "states",
	"startAt":         "states",
	"refName":         "functions",
	"retryRef":        "retries",
	"errorRef":        "errors",
	"errorRefs":       "errors",
	"eventRef":        "events",
	"eventRefs":       "events",
	"triggerEventRef": "events",
	"resultEventRef":  "events",
}

// lint applies the rules the schemas cannot express: names that have to be
// unique, references that have to resolve, and expressions that have to be
// written in the form the specification defines.
func (s *Schema) lint(document *canonical.Object) []Problem {
	problems := []Problem{}
	declared := map[string]map[string]bool{}
	external := map[string]bool{}

	for _, collection := range []string{"states", "functions", "events", "retries", "errors"} {
		names, inline := declaredNames(document, collection)
		declared[collection] = names
		external[collection] = !inline
	}

	seen := map[string]bool{}
	for index, state := range statesOf(document) {
		name, _ := state.Get("name")
		text, ok := name.(string)
		if !ok {
			continue
		}
		if seen[text] {
			problems = append(problems, Problem{
				Pointer: fmt.Sprintf("$.states[%d].name", index),
				Message: fmt.Sprintf("o nome de estado %q está declarado mais de uma vez", text),
			})
		}
		seen[text] = true
	}

	if raw, ok := document.Get("start"); ok {
		if _, isString := raw.(string); !isString {
			if _, isObject := raw.(*canonical.Object); !isObject {
				problems = append(problems, Problem{
					Pointer: "$.start",
					Message: "start precisa ser o nome de um estado ou um objeto com stateName",
				})
			}
		}
	}

	for _, found := range collectReferences(document, "$") {
		names := declared[found.collection]
		if external[found.collection] {
			problems = append(problems, Problem{
				Pointer:  found.pointer,
				Message:  fmt.Sprintf("%q não pôde ser conferido: %s está declarado fora do documento", found.name, found.collection),
				Severity: Warning,
			})
			continue
		}
		if !names[found.name] {
			problems = append(problems, Problem{
				Pointer: found.pointer,
				Message: fmt.Sprintf("%q não corresponde a nada declarado em %s", found.name, found.collection),
			})
		}
	}

	return append(problems, checkExpressions(document, "$")...)
}

// declaredNames collects the names a collection declares. A collection given
// as a URI declares nothing here, and says so, so its references become
// warnings instead of false errors.
func declaredNames(document *canonical.Object, collection string) (map[string]bool, bool) {
	names := map[string]bool{}
	raw, ok := document.Get(collection)
	if !ok {
		return names, true
	}
	items, ok := raw.([]any)
	if !ok {
		return names, false
	}
	for _, item := range items {
		object, ok := item.(*canonical.Object)
		if !ok {
			continue
		}
		if name, ok := object.Get("name"); ok {
			if text, ok := name.(string); ok {
				names[text] = true
			}
		}
	}
	return names, true
}

// collectReferences walks a document and records every name that has to
// resolve to a definition declared somewhere else in it.
func collectReferences(value any, pointer string) []reference {
	found := []reference{}
	switch typed := value.(type) {
	case *canonical.Object:
		for _, key := range typed.Keys() {
			child, _ := typed.Get(key)
			childPointer := pointer + "." + key
			collection, isReference := referenceKeys[key]
			if isReference {
				switch reference_ := child.(type) {
				case string:
					found = append(found, reference{collection: collection, name: reference_, pointer: childPointer})
					continue
				case []any:
					for index, item := range reference_ {
						if name, ok := item.(string); ok {
							found = append(found, reference{
								collection: collection,
								name:       name,
								pointer:    fmt.Sprintf("%s[%d]", childPointer, index),
							})
						}
					}
					continue
				}
			}
			found = append(found, collectReferences(child, childPointer)...)
		}
	case []any:
		for index, item := range typed {
			found = append(found, collectReferences(item, fmt.Sprintf("%s[%d]", pointer, index))...)
		}
	}
	return found
}

// checkExpressions reports strings that carry an expression in a form the
// specification does not define. A workflow expression is the whole value,
// written as "${ ... }", never part of a larger string.
func checkExpressions(value any, pointer string) []Problem {
	problems := []Problem{}
	switch typed := value.(type) {
	case *canonical.Object:
		for _, key := range typed.Keys() {
			child, _ := typed.Get(key)
			problems = append(problems, checkExpressions(child, pointer+"."+key)...)
		}
	case []any:
		for index, item := range typed {
			problems = append(problems, checkExpressions(item, fmt.Sprintf("%s[%d]", pointer, index))...)
		}
	case string:
		if !strings.Contains(typed, "${") {
			return problems
		}
		if !strings.HasPrefix(typed, "${") || !strings.HasSuffix(typed, "}") {
			problems = append(problems, Problem{
				Pointer: pointer,
				Message: "uma expressão precisa ser o valor inteiro, na forma \"${ ... }\"",
			})
		}
	}
	return problems
}

func statesOf(document *canonical.Object) []*canonical.Object {
	raw, ok := document.Get("states")
	if !ok {
		return nil
	}
	items, ok := raw.([]any)
	if !ok {
		return nil
	}
	states := make([]*canonical.Object, 0, len(items))
	for _, item := range items {
		object, ok := item.(*canonical.Object)
		if !ok {
			return nil
		}
		states = append(states, object)
	}
	return states
}
