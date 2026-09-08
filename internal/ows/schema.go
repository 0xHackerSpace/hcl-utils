package ows

import (
	"embed"
	"fmt"
	"sort"
	"strings"

	"github.com/santhosh-tekuri/jsonschema/v6"
)

//go:embed schema/*.json
var schemaFiles embed.FS

// resourceBase is the identifier the official schemas give themselves. They
// reference each other by it, so the compiler is pre-loaded under the same
// names and never reaches the network.
const resourceBase = "https://serverlessworkflow.io/schemas/0.8/"

// schemaNames are the documents published with the specification.
var schemaNames = []string{
	"workflow", "common", "functions", "events",
	"retries", "auth", "secrets", "timeouts", "errors",
}

// stateDefinitions maps a state type onto the definition that describes it.
// Validating a state against its own definition first is what keeps
// diagnostics readable: "states" is an anyOf over all eight types, so one
// wrong field otherwise fails every branch at once.
var stateDefinitions = map[string]string{
	"event":     "eventstate",
	"operation": "operationstate",
	"switch":    "switchstate",
	"sleep":     "sleepstate",
	"parallel":  "parallelstate",
	"inject":    "injectstate",
	"foreach":   "foreachstate",
	"callback":  "callbackstate",
}

// switchDefinitions splits the switch state, which the specification models as
// a choice between conditions on data and conditions on events. Picking the
// branch the document actually wrote keeps the other one out of the report.
var switchDefinitions = map[string]string{
	"dataConditions":  "databasedswitchstate",
	"eventConditions": "eventbasedswitchstate",
}

// Schema is the compiled specification: the workflow document, one schema per
// state type, and the property index the mapping uses.
type Schema struct {
	workflow *jsonschema.Schema
	states   map[string]*jsonschema.Schema
	switches map[string]*jsonschema.Schema
	kinds    map[string]map[string]bool
}

// LoadSchema compiles the embedded specification. It takes no path and opens
// no connection: everything it needs ships inside the binary.
func LoadSchema() (*Schema, error) {
	compiler := jsonschema.NewCompiler()
	documents := make(map[string]any, len(schemaNames))
	for _, name := range schemaNames {
		file, err := schemaFiles.Open("schema/" + name + ".json")
		if err != nil {
			return nil, fmt.Errorf("embedded schema %s.json is missing: %w", name, err)
		}
		document, err := jsonschema.UnmarshalJSON(file)
		closeErr := file.Close()
		if err != nil {
			return nil, fmt.Errorf("embedded schema %s.json is not valid JSON: %w", name, err)
		}
		if closeErr != nil {
			return nil, closeErr
		}
		if err := compiler.AddResource(resourceBase+name+".json", document); err != nil {
			return nil, fmt.Errorf("embedded schema %s.json could not be registered: %w", name, err)
		}
		documents[name] = document
	}

	workflow, err := compiler.Compile(resourceBase + "workflow.json")
	if err != nil {
		return nil, fmt.Errorf("embedded workflow schema could not be compiled: %w", err)
	}
	states := make(map[string]*jsonschema.Schema, len(stateDefinitions))
	for stateType, definition := range stateDefinitions {
		compiled, err := compiler.Compile(resourceBase + "workflow.json#/definitions/" + definition)
		if err != nil {
			return nil, fmt.Errorf("embedded %s schema could not be compiled: %w", stateType, err)
		}
		states[stateType] = compiled
	}
	switches := make(map[string]*jsonschema.Schema, len(switchDefinitions))
	for field, definition := range switchDefinitions {
		compiled, err := compiler.Compile(resourceBase + "workflow.json#/definitions/" + definition)
		if err != nil {
			return nil, fmt.Errorf("embedded %s schema could not be compiled: %w", definition, err)
		}
		switches[field] = compiled
	}

	return &Schema{
		workflow: workflow,
		states:   states,
		switches: switches,
		kinds:    indexKinds(documents),
	}, nil
}

// StateTypes lists the state types the specification defines, in order.
func StateTypes() []string {
	types := make([]string, 0, len(stateDefinitions))
	for stateType := range stateDefinitions {
		types = append(types, stateType)
	}
	sort.Strings(types)
	return types
}

// isArrayField reports whether the specification holds this property as an
// array. It answers the only question the mapping asks of the schema: does a
// repeated block belong in a list, or is a single object expected?
func (s *Schema) isArrayField(name string) bool {
	return s.kinds[name]["array"]
}

// knowsField reports whether the specification declares the property anywhere.
func (s *Schema) knowsField(name string) bool {
	_, ok := s.kinds[name]
	return ok
}

// indexKinds records, for every property the specification declares, the JSON
// types it may hold. The index is derived from the schemas themselves, so a
// new specification release updates it by replacing the embedded files.
//
// Property names are unambiguous across the whole specification: no name is an
// array in one place and an object in another, which is what lets the mapping
// decide by name alone.
func indexKinds(documents map[string]any) map[string]map[string]bool {
	index := map[string]map[string]bool{}
	walker := &kindWalker{documents: documents, index: index}
	for _, document := range documents {
		walker.walk(document, document)
	}
	return index
}

type kindWalker struct {
	documents map[string]any
	index     map[string]map[string]bool
}

func (w *kindWalker) walk(node any, current any) {
	switch typed := node.(type) {
	case map[string]any:
		if properties, ok := typed["properties"].(map[string]any); ok {
			for name, property := range properties {
				for kind := range w.kinds(property, current, 0) {
					if w.index[name] == nil {
						w.index[name] = map[string]bool{}
					}
					w.index[name][kind] = true
				}
			}
		}
		for _, value := range typed {
			w.walk(value, current)
		}
	case []any:
		for _, item := range typed {
			w.walk(item, current)
		}
	}
}

// kinds collects the JSON types a subschema may take, following references and
// the composition keywords the specification uses.
func (w *kindWalker) kinds(node any, current any, depth int) map[string]bool {
	found := map[string]bool{}
	object, ok := node.(map[string]any)
	if !ok || depth > 8 {
		return found
	}
	if reference, ok := object["$ref"].(string); ok {
		target, targetDocument := w.resolve(reference, current)
		for kind := range w.kinds(target, targetDocument, depth+1) {
			found[kind] = true
		}
	}
	switch declared := object["type"].(type) {
	case string:
		found[declared] = true
	case []any:
		for _, item := range declared {
			if name, ok := item.(string); ok {
				found[name] = true
			}
		}
	}
	for _, keyword := range []string{"anyOf", "oneOf", "allOf"} {
		branches, ok := object[keyword].([]any)
		if !ok {
			continue
		}
		for _, branch := range branches {
			for kind := range w.kinds(branch, current, depth+1) {
				found[kind] = true
			}
		}
	}
	return found
}

// resolve follows a reference, either inside the current document or into
// another one of the embedded schemas.
func (w *kindWalker) resolve(reference string, current any) (any, any) {
	pointer := reference
	document := current
	if !strings.HasPrefix(reference, "#") {
		file, fragment, _ := strings.Cut(reference, "#")
		name := strings.TrimSuffix(file, ".json")
		target, ok := w.documents[name]
		if !ok {
			return nil, current
		}
		document = target
		pointer = "#" + fragment
	}
	node := document
	for _, token := range strings.Split(strings.TrimPrefix(pointer, "#"), "/") {
		if token == "" {
			continue
		}
		object, ok := node.(map[string]any)
		if !ok {
			return nil, document
		}
		node, ok = object[token]
		if !ok {
			return nil, document
		}
	}
	return node, document
}
