// Package schemas loads contract schemas and validates documents against JSON
// Schema Draft 2020-12.
package schemas

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/0xHackerSpace/hcl-utils/internal/canonical"
	"github.com/0xHackerSpace/hcl-utils/internal/core"
	"github.com/santhosh-tekuri/jsonschema/v6"
	"golang.org/x/text/language"
	"golang.org/x/text/message"
)

// SupportedSuffixes are the file extensions a schema may use.
var SupportedSuffixes = []string{".json", ".yaml", ".yml", ".hcl"}

const schemaResourceURL = "https://hcl-utils.invalid/contract-schema"

var printer = message.NewPrinter(language.English)

// Error reports a schema that cannot be loaded or is not a valid JSON Schema.
type Error struct {
	Message string
	Path    string
}

func (e *Error) Error() string { return e.Message }

func schemaErrorf(path string, format string, arguments ...any) *Error {
	return &Error{Message: fmt.Sprintf(format, arguments...), Path: path}
}

// Violation is one Draft 2020-12 rule broken by one input document.
type Violation struct {
	Source  string
	Path    string
	Message string
}

// Format renders the violation as a single diagnostic message.
func (v Violation) Format() string { return fmt.Sprintf("%s: %s", v.Path, v.Message) }

// Validator is a compiled contract schema.
type Validator struct {
	schema *jsonschema.Schema
}

// Document pairs one parsed document with the file it came from.
type Document struct {
	Source   string
	Document *canonical.Object
}

// Load reads JSON Schema data from JSON, YAML, or HCL and compiles it.
func Load(path string) (*Validator, error) {
	suffix := strings.ToLower(filepath.Ext(path))
	if !supported(suffix) {
		return nil, schemaErrorf(path, "schema extension must be .json, .yaml, .yml, or .hcl")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, schemaErrorf(path, "could not load schema: %s", err)
	}

	var document any
	switch suffix {
	case ".json":
		document, err = canonical.DecodeJSON(data)
	case ".yaml", ".yml":
		document, err = canonical.DecodeYAML(data)
	default:
		document, err = core.DecodeHCL(data, path)
	}
	if err != nil {
		return nil, schemaErrorf(path, "could not load schema: %s", err)
	}
	object, ok := document.(*canonical.Object)
	if !ok {
		return nil, schemaErrorf(path, "schema root must be an object/map")
	}

	compiler := jsonschema.NewCompiler()
	compiler.DefaultDraft(jsonschema.Draft2020)
	if err := compiler.AddResource(schemaResourceURL, canonical.ToPlain(object)); err != nil {
		return nil, schemaErrorf(path, "invalid Draft 2020-12 schema: %s", err)
	}
	compiled, err := compiler.Compile(schemaResourceURL)
	if err != nil {
		return nil, schemaErrorf(path, "invalid Draft 2020-12 schema: %s", err)
	}
	return &Validator{schema: compiled}, nil
}

func supported(suffix string) bool {
	for _, candidate := range SupportedSuffixes {
		if suffix == candidate {
			return true
		}
	}
	return false
}

// ValidateDocuments collects every Draft 2020-12 violation across every input
// document, so one run reports all of them.
func (v *Validator) ValidateDocuments(documents []Document) []Violation {
	violations := []Violation{}
	for _, item := range documents {
		err := v.schema.Validate(canonical.ToPlain(item.Document))
		if err == nil {
			continue
		}
		for _, violation := range Explain(err) {
			violation.Source = item.Source
			violations = append(violations, violation)
		}
	}
	return violations
}

// Explain flattens one validation error into the leaf rules it broke, ordered
// by where they occur in the document. The Source of each violation is left to
// the caller, which knows the file the document came from.
func Explain(err error) []Violation {
	if err == nil {
		return nil
	}
	var validationError *jsonschema.ValidationError
	if !errors.As(err, &validationError) {
		return []Violation{{Path: "$", Message: err.Error()}}
	}
	leaves := collectLeaves(validationError, nil)
	sort.SliceStable(leaves, func(left, right int) bool {
		return lessLocation(leaves[left].InstanceLocation, leaves[right].InstanceLocation)
	})
	violations := make([]Violation, 0, len(leaves))
	for _, leaf := range leaves {
		violations = append(violations, Violation{
			Path:    instancePath(leaf.InstanceLocation),
			Message: leaf.ErrorKind.LocalizedString(printer),
		})
	}
	return violations
}

func collectLeaves(node *jsonschema.ValidationError, into []*jsonschema.ValidationError) []*jsonschema.ValidationError {
	if len(node.Causes) == 0 {
		return append(into, node)
	}
	for _, cause := range node.Causes {
		into = collectLeaves(cause, into)
	}
	return into
}

func lessLocation(left, right []string) bool {
	for index := 0; index < len(left) && index < len(right); index++ {
		if left[index] != right[index] {
			return left[index] < right[index]
		}
	}
	return len(left) < len(right)
}

// instancePath renders a JSON Pointer as the "$.a[0].b" notation used by every
// hcl-utils diagnostic.
func instancePath(location []string) string {
	builder := &strings.Builder{}
	builder.WriteString("$")
	for _, token := range location {
		if _, err := strconv.Atoi(token); err == nil {
			fmt.Fprintf(builder, "[%s]", token)
			continue
		}
		fmt.Fprintf(builder, ".%s", token)
	}
	return builder.String()
}
