// Package canonical holds the document value model shared by every format.
//
// HCL, JSON, and YAML all describe the same canonical document: an ordered map
// at the root. Key order is part of the output contract, so maps are modelled
// explicitly instead of relying on Go's unordered built-in map.
package canonical

import (
	"fmt"
	"sort"
)

// Object is an insertion-ordered string map. Setting an existing key keeps its
// original position and replaces the value.
type Object struct {
	keys   []string
	values map[string]any
}

// NewObject returns an empty object.
func NewObject() *Object {
	return &Object{values: map[string]any{}}
}

// Len reports how many keys the object holds.
func (o *Object) Len() int {
	if o == nil {
		return 0
	}
	return len(o.keys)
}

// Keys returns the keys in insertion order.
func (o *Object) Keys() []string {
	if o == nil {
		return nil
	}
	out := make([]string, len(o.keys))
	copy(out, o.keys)
	return out
}

// Get returns the value stored under key.
func (o *Object) Get(key string) (any, bool) {
	if o == nil || o.values == nil {
		return nil, false
	}
	value, ok := o.values[key]
	return value, ok
}

// Has reports whether key is present.
func (o *Object) Has(key string) bool {
	_, ok := o.Get(key)
	return ok
}

// Set stores value under key, preserving the position of an existing key.
func (o *Object) Set(key string, value any) {
	if o.values == nil {
		o.values = map[string]any{}
	}
	if _, ok := o.values[key]; !ok {
		o.keys = append(o.keys, key)
	}
	o.values[key] = value
}

// Delete removes key and its value.
func (o *Object) Delete(key string) {
	if o == nil || o.values == nil {
		return
	}
	if _, ok := o.values[key]; !ok {
		return
	}
	delete(o.values, key)
	for index, existing := range o.keys {
		if existing == key {
			o.keys = append(o.keys[:index], o.keys[index+1:]...)
			break
		}
	}
}

// SortedKeys returns the keys in lexical order, for deterministic reporting.
func (o *Object) SortedKeys() []string {
	keys := o.Keys()
	sort.Strings(keys)
	return keys
}

// ToPlain converts a canonical value into the plain Go types that libraries
// working on generic documents (such as JSON Schema) expect.
func ToPlain(value any) any {
	switch typed := value.(type) {
	case *Object:
		if typed == nil {
			return map[string]any(nil)
		}
		plain := make(map[string]any, typed.Len())
		for _, key := range typed.keys {
			plain[key] = ToPlain(typed.values[key])
		}
		return plain
	case []any:
		plain := make([]any, len(typed))
		for index, item := range typed {
			plain[index] = ToPlain(item)
		}
		return plain
	default:
		return value
	}
}

// FromPlain converts plain Go types back into the canonical model. Plain maps
// have no order of their own, so their keys are sorted for stable output.
func FromPlain(value any) any {
	switch typed := value.(type) {
	case map[string]any:
		object := NewObject()
		keys := make([]string, 0, len(typed))
		for key := range typed {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		for _, key := range keys {
			object.Set(key, FromPlain(typed[key]))
		}
		return object
	case []any:
		items := make([]any, len(typed))
		for index, item := range typed {
			items[index] = FromPlain(item)
		}
		return items
	default:
		return value
	}
}

// Equal reports whether two canonical values are structurally equal, including
// key order.
func Equal(left, right any) bool {
	switch typedLeft := left.(type) {
	case *Object:
		typedRight, ok := right.(*Object)
		if !ok || typedLeft.Len() != typedRight.Len() {
			return false
		}
		leftKeys := typedLeft.Keys()
		rightKeys := typedRight.Keys()
		for index, key := range leftKeys {
			if rightKeys[index] != key {
				return false
			}
			leftValue, _ := typedLeft.Get(key)
			rightValue, _ := typedRight.Get(key)
			if !Equal(leftValue, rightValue) {
				return false
			}
		}
		return true
	case []any:
		typedRight, ok := right.([]any)
		if !ok || len(typedLeft) != len(typedRight) {
			return false
		}
		for index := range typedLeft {
			if !Equal(typedLeft[index], typedRight[index]) {
				return false
			}
		}
		return true
	default:
		return fmt.Sprintf("%T:%v", left, left) == fmt.Sprintf("%T:%v", right, right)
	}
}
