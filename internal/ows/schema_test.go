package ows

import "testing"

func TestLoadSchemaCompilesEveryStateType(t *testing.T) {
	schema, err := LoadSchema()
	if err != nil {
		t.Fatalf("LoadSchema() error = %v", err)
	}
	if schema.workflow == nil {
		t.Fatal("workflow schema is nil")
	}
	for _, stateType := range StateTypes() {
		if schema.states[stateType] == nil {
			t.Errorf("state type %q has no compiled schema", stateType)
		}
	}
}

// The mapping decides array versus single object by property name alone. That
// only holds while the specification never uses one name for both, so the
// index is checked instead of assumed.
func TestPropertyKindsNeverMixArrayAndObject(t *testing.T) {
	schema, err := LoadSchema()
	if err != nil {
		t.Fatalf("LoadSchema() error = %v", err)
	}
	for name, kinds := range schema.kinds {
		if kinds["array"] && kinds["object"] {
			t.Errorf("property %q is both array and object", name)
		}
	}
}

func TestPropertyKindsCoverTheDocumentedShapes(t *testing.T) {
	schema, err := LoadSchema()
	if err != nil {
		t.Fatalf("LoadSchema() error = %v", err)
	}
	arrays := []string{"states", "actions", "onErrors", "onEvents", "branches", "dataConditions"}
	for _, name := range arrays {
		if !schema.isArrayField(name) {
			t.Errorf("%q should be an array field", name)
		}
	}
	objects := []string{"functionRef", "transition", "actionDataFilter", "defaultCondition"}
	for _, name := range objects {
		if schema.isArrayField(name) {
			t.Errorf("%q should not be an array field", name)
		}
		if !schema.knowsField(name) {
			t.Errorf("%q should be known to the specification", name)
		}
	}
	if schema.knowsField("naoExisteNaEspecificacao") {
		t.Error("unknown property reported as known")
	}
}
