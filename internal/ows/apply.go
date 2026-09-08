package ows

import (
	"sync"

	"github.com/0xHackerSpace/hcl-utils/internal/canonical"
)

var (
	once   sync.Once
	shared *Schema
	loaded error
)

// Shared returns the compiled specification, compiling it on first use. The
// schemas are embedded and immutable, so one compilation serves the process.
func Shared() (*Schema, error) {
	once.Do(func() { shared, loaded = LoadSchema() })
	return shared, loaded
}

// Apply runs the whole profile over one document and returns the workflow it
// describes: blocks mapped onto the specification's shape, collections kept in
// another resource spliced back in, and every rule checked.
//
// The document is returned even when problems are found, so a caller that only
// reports diagnostics still sees what the mapping made of the input.
func Apply(document *canonical.Object, resolution Resolution) (*canonical.Object, []Problem) {
	schema, err := Shared()
	if err != nil {
		return document, []Problem{{Pointer: "$", Message: err.Error()}}
	}

	mapped, problems := schema.Map(document)
	if Blocks(problems) {
		return mapped, problems
	}

	resolved, found := schema.Resolve(mapped, resolution)
	problems = append(problems, found...)
	if Blocks(problems) {
		return mapped, problems
	}

	// The resolved collections exist only to check references. What is written
	// out is the document the author wrote, with its URIs intact.
	return mapped, append(problems, schema.Validate(resolved)...)
}
