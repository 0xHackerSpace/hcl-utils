package ows

import (
	"fmt"

	"github.com/0xHackerSpace/hcl-utils/internal/canonical"
	"github.com/0xHackerSpace/hcl-utils/internal/core"
)

// Severity separates what stops a run from what is only reported. Everything
// the specification requires is blocking; a check the profile could not make
// because a definition lives outside the document is a warning.
type Severity int

const (
	// Blocking is a rule the document breaks. It fails the run.
	Blocking Severity = iota
	// Warning is a check that could not be made. It is reported and the run
	// continues.
	Warning
)

// Problem is one rule broken by one document, located by the same "$.a[0].b"
// pointer every hcl-utils diagnostic uses.
type Problem struct {
	Pointer  string
	Message  string
	Severity Severity
}

// Format renders the problem as a single diagnostic message.
func (p Problem) Format() string {
	if p.Severity == Warning {
		return fmt.Sprintf("%s: aviso: %s", p.Pointer, p.Message)
	}
	return fmt.Sprintf("%s: %s", p.Pointer, p.Message)
}

// Blocks reports whether any problem in the list fails the run.
func Blocks(problems []Problem) bool {
	for _, problem := range problems {
		if problem.Severity == Blocking {
			return true
		}
	}
	return false
}

// blockTarget describes a block that carries identity in its labels.
type blockTarget struct {
	field string
	// labels are the properties the labels fill, in the order they are written.
	labels []string
	// optional marks a block whose label the specification does not require.
	optional bool
}

// labelledBlocks is the whole hand-written half of the mapping. Everything
// else is derived from the schemas: a block without a label uses the exact
// name of the OWS property, and the property decides whether repeating it
// builds a list or is an error.
var labelledBlocks = map[string]blockTarget{
	"state":          {field: "states", labels: []string{"type", "name"}},
	"function":       {field: "functions", labels: []string{"name"}},
	"event":          {field: "events", labels: []string{"name"}},
	"retry":          {field: "retries", labels: []string{"name"}},
	"error":          {field: "errors", labels: []string{"name"}},
	"auth":           {field: "auth", labels: []string{"name"}},
	"action":         {field: "actions", labels: []string{"name"}, optional: true},
	"branch":         {field: "branches", labels: []string{"name"}},
	"dataCondition":  {field: "dataConditions", labels: []string{"name"}},
	"eventCondition": {field: "eventConditions", labels: []string{"name"}},
}

// Map converts a document written with HCL blocks into the workflow shape the
// specification defines. A document that already uses plain lists and objects
// passes through unchanged, which is what makes the profile work for JSON and
// YAML input as well as HCL.
func (s *Schema) Map(document *canonical.Object) (*canonical.Object, []Problem) {
	return s.mapObject(document, "$")
}

func (s *Schema) mapObject(object *canonical.Object, pointer string) (*canonical.Object, []Problem) {
	mapped := canonical.NewObject()
	problems := []Problem{}

	for _, key := range object.Keys() {
		value, _ := object.Get(key)
		if !core.IsBlockList(value) {
			converted, found := s.mapValue(value, childPointer(pointer, key))
			problems = append(problems, found...)
			if mapped.Has(key) {
				problems = append(problems, Problem{
					Pointer: childPointer(pointer, key),
					Message: fmt.Sprintf("%q já foi declarado neste documento", key),
				})
				continue
			}
			mapped.Set(key, converted)
			continue
		}

		target, labelled := labelledBlocks[key]
		field := key
		if labelled {
			field = target.field
		}
		if !s.knowsField(field) {
			problems = append(problems, Problem{
				Pointer: childPointer(pointer, key),
				Message: fmt.Sprintf("a especificação não define %q", key),
			})
			continue
		}
		if mapped.Has(field) {
			problems = append(problems, Problem{
				Pointer: childPointer(pointer, field),
				Message: fmt.Sprintf("%q já foi declarado; a especificação trata as duas formas como o mesmo campo", field),
			})
			continue
		}

		blocks, _ := value.([]any)
		items := make([]any, 0, len(blocks))
		for index, block := range blocks {
			itemPointer := childPointer(pointer, field)
			if s.isArrayField(field) {
				itemPointer = fmt.Sprintf("%s[%d]", itemPointer, index)
			}
			body, found := s.mapBlock(block.(*canonical.Object), key, target, labelled, itemPointer)
			problems = append(problems, found...)
			items = append(items, body)
		}

		if s.isArrayField(field) {
			mapped.Set(field, items)
			continue
		}
		if len(items) > 1 {
			problems = append(problems, Problem{
				Pointer: childPointer(pointer, field),
				Message: fmt.Sprintf("a especificação espera um único %q, e o documento declara %d", field, len(items)),
			})
			continue
		}
		mapped.Set(field, items[0])
	}
	return mapped, problems
}

// mapBlock turns one block into the object the specification expects, moving
// its labels into the properties they stand for.
func (s *Schema) mapBlock(
	block *canonical.Object,
	name string,
	target blockTarget,
	labelled bool,
	pointer string,
) (*canonical.Object, []Problem) {
	problems := []Problem{}
	labels, err := core.BlockLabels(block)
	if err != nil {
		return canonical.NewObject(), []Problem{{Pointer: pointer, Message: err.Error()}}
	}

	body := canonical.NewObject()
	switch {
	case !labelled && len(labels) > 0:
		problems = append(problems, Problem{
			Pointer: pointer,
			Message: fmt.Sprintf("o bloco %q não aceita rótulo", name),
		})
	case labelled && len(labels) == len(target.labels):
		for index, property := range target.labels {
			body.Set(property, labels[index])
		}
	case labelled && target.optional && len(labels) == 0:
		// The specification leaves this name optional, so no label is fine.
	case labelled:
		problems = append(problems, Problem{
			Pointer: pointer,
			Message: fmt.Sprintf(
				"o bloco %q espera %d rótulo(s) (%s) e recebeu %d",
				name, len(target.labels), joinQuoted(target.labels), len(labels),
			),
		})
	}

	for _, key := range block.Keys() {
		if isReserved(key) {
			continue
		}
		if body.Has(key) {
			problems = append(problems, Problem{
				Pointer: childPointer(pointer, key),
				Message: fmt.Sprintf("%q vem do rótulo do bloco e não pode ser declarado como atributo", key),
			})
			continue
		}
		value, _ := block.Get(key)
		if core.IsBlockList(value) {
			nested, found := s.mapObject(singleKeyObject(key, value), pointer)
			problems = append(problems, found...)
			for _, nestedKey := range nested.Keys() {
				nestedValue, _ := nested.Get(nestedKey)
				if body.Has(nestedKey) {
					problems = append(problems, Problem{
						Pointer: childPointer(pointer, nestedKey),
						Message: fmt.Sprintf("%q já foi declarado neste bloco", nestedKey),
					})
					continue
				}
				body.Set(nestedKey, nestedValue)
			}
			continue
		}
		converted, found := s.mapValue(value, childPointer(pointer, key))
		problems = append(problems, found...)
		body.Set(key, converted)
	}
	return body, problems
}

// mapValue converts an attribute value. HCL expressions have no meaning in a
// workflow definition: OWS expressions are strings written as "$${ ... }" in
// HCL, so anything the parser kept as an expression is a mistake.
func (s *Schema) mapValue(value any, pointer string) (any, []Problem) {
	switch typed := value.(type) {
	case *canonical.Object:
		if source, ok := core.Expression(typed); ok {
			return nil, []Problem{{
				Pointer: pointer,
				Message: fmt.Sprintf(
					"expressão HCL %q não tem significado em OWS; escreva a expressão como \"$${ ... }\"",
					source,
				),
			}}
		}
		return s.mapObject(typed, pointer)
	case []any:
		items := make([]any, 0, len(typed))
		problems := []Problem{}
		for index, item := range typed {
			converted, found := s.mapValue(item, fmt.Sprintf("%s[%d]", pointer, index))
			problems = append(problems, found...)
			items = append(items, converted)
		}
		return items, problems
	default:
		return value, nil
	}
}

func singleKeyObject(key string, value any) *canonical.Object {
	object := canonical.NewObject()
	object.Set(key, value)
	return object
}

func isReserved(key string) bool {
	for _, reserved := range core.ReservedKeys {
		if key == reserved {
			return true
		}
	}
	return false
}

func childPointer(pointer string, key string) string {
	return pointer + "." + key
}

func joinQuoted(values []string) string {
	quoted := make([]string, len(values))
	for index, value := range values {
		quoted[index] = fmt.Sprintf("%q", value)
	}
	out := ""
	for index, value := range quoted {
		if index > 0 {
			out += ", "
		}
		out += value
	}
	return out
}
