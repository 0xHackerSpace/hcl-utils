package canonical_test

import (
	"strings"
	"testing"

	"github.com/0xHackerSpace/hcl-utils/internal/canonical"
)

func object(pairs ...any) *canonical.Object {
	built := canonical.NewObject()
	for index := 0; index+1 < len(pairs); index += 2 {
		built.Set(pairs[index].(string), pairs[index+1])
	}
	return built
}

func TestSetKeepsInsertionOrderAndReplacesInPlace(t *testing.T) {
	built := object("b", int64(1), "a", int64(2))
	built.Set("b", int64(3))

	if keys := strings.Join(built.Keys(), ","); keys != "b,a" {
		t.Fatalf("expected the original order, got %s", keys)
	}
	if value, _ := built.Get("b"); value != int64(3) {
		t.Fatalf("expected the replaced value, got %v", value)
	}

	built.Delete("b")
	if keys := strings.Join(built.Keys(), ","); keys != "a" {
		t.Fatalf("expected only a, got %s", keys)
	}
}

func TestJSONRoundTripPreservesOrderAndNumbers(t *testing.T) {
	source := `{"z": 1, "a": [true, null, "text", 2.5], "n": {"deep": -3}}`

	value, err := canonical.DecodeJSON([]byte(source))
	if err != nil {
		t.Fatalf("could not decode: %s", err)
	}
	decoded := value.(*canonical.Object)
	if keys := strings.Join(decoded.Keys(), ","); keys != "z,a,n" {
		t.Fatalf("expected the source order, got %s", keys)
	}
	if first, _ := decoded.Get("z"); first != int64(1) {
		t.Fatalf("expected an integer, got %T %v", first, first)
	}

	encoded, err := canonical.EncodeJSON(decoded)
	if err != nil {
		t.Fatalf("could not encode: %s", err)
	}
	reloaded, err := canonical.DecodeJSON(encoded)
	if err != nil {
		t.Fatalf("could not decode again: %s", err)
	}
	if !canonical.Equal(decoded, reloaded) {
		t.Fatalf("the round trip changed the document:\n%s", encoded)
	}
}

func TestJSONKeepsNonASCIIAndMarkupLiteral(t *testing.T) {
	encoded, err := canonical.EncodeJSON(object("descrição", "<a> & \"b\""))
	if err != nil {
		t.Fatalf("could not encode: %s", err)
	}
	if !strings.Contains(string(encoded), `"descrição": "<a> & \"b\""`) {
		t.Fatalf("expected literal UTF-8 and markup, got:\n%s", encoded)
	}
}

func TestYAMLRoundTripPreservesOrderAndScalarTypes(t *testing.T) {
	source := "z: 1\na:\n  - true\n  - null\n  - \"10.0.0.0/16\"\n  - 2.5\nn:\n  deep: text\n"

	value, err := canonical.DecodeYAML([]byte(source))
	if err != nil {
		t.Fatalf("could not decode: %s", err)
	}
	decoded := value.(*canonical.Object)
	if keys := strings.Join(decoded.Keys(), ","); keys != "z,a,n" {
		t.Fatalf("expected the source order, got %s", keys)
	}

	encoded, err := canonical.EncodeYAML(decoded)
	if err != nil {
		t.Fatalf("could not encode: %s", err)
	}
	reloaded, err := canonical.DecodeYAML(encoded)
	if err != nil {
		t.Fatalf("could not decode again: %s", err)
	}
	if !canonical.Equal(decoded, reloaded) {
		t.Fatalf("the round trip changed the document:\n%s", encoded)
	}
}

func TestYAMLQuotesStringsThatWouldChangeType(t *testing.T) {
	encoded, err := canonical.EncodeYAML(object("version", "1.0", "enabled", "yes", "empty", ""))
	if err != nil {
		t.Fatalf("could not encode: %s", err)
	}

	value, err := canonical.DecodeYAML(encoded)
	if err != nil {
		t.Fatalf("could not decode: %s", err)
	}
	decoded := value.(*canonical.Object)
	for _, key := range decoded.Keys() {
		item, _ := decoded.Get(key)
		if _, ok := item.(string); !ok {
			t.Fatalf("expected %s to stay a string, got %T in:\n%s", key, item, encoded)
		}
	}
}

func TestToPlainAndFromPlainPreserveTheDocument(t *testing.T) {
	built := object("b", []any{object("c", int64(1))}, "a", "text")

	plain := canonical.ToPlain(built)
	if _, ok := plain.(map[string]any); !ok {
		t.Fatalf("expected a plain map, got %T", plain)
	}
	restored := canonical.FromPlain(plain).(*canonical.Object)
	if keys := strings.Join(restored.Keys(), ","); keys != "a,b" {
		t.Fatalf("expected sorted keys from a plain map, got %s", keys)
	}
}
