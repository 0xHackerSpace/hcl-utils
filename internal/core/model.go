package core

import (
	"fmt"
	"strings"

	"github.com/0xHackerSpace/hcl-utils/internal/canonical"
)

// ValidateCanonicalDocument validates the explicit JSON/YAML representation of
// HCL-only constructs.
func ValidateCanonicalDocument(document *canonical.Object) error {
	return validateValue(document, "$")
}

func validateValue(value any, path string) error {
	switch typed := value.(type) {
	case []any:
		for index, item := range typed {
			if err := validateValue(item, fmt.Sprintf("%s[%d]", path, index)); err != nil {
				return err
			}
		}
		return nil
	case *canonical.Object:
		return validateObject(typed, path)
	default:
		return nil
	}
}

func validateObject(object *canonical.Object, path string) error {
	if expression, ok := object.Get(keyExpression); ok {
		text, isString := expression.(string)
		if object.Len() != 1 || !isString {
			return inputErrorf("%s: %s must be the only key and hold a string", path, keyExpression)
		}
		_ = text
		return nil
	}

	if marker, ok := object.Get(keyIsBlock); ok {
		if marker != true {
			return inputErrorf("%s: %s must be true", path, keyIsBlock)
		}
		if labels, ok := object.Get(keyLabels); ok {
			if err := validateLabels(labels, path); err != nil {
				return err
			}
		}
	} else if object.Has(keyLabels) {
		return inputErrorf("%s: %s requires %s", path, keyLabels, keyIsBlock)
	}

	for _, key := range object.Keys() {
		if strings.HasPrefix(key, "__") && !isReservedKey(key) {
			return inputErrorf("%s: attributes starting with '__' are reserved", path)
		}
		if key == keyIsBlock || key == keyLabels {
			continue
		}
		child, _ := object.Get(key)
		if err := validateValue(child, fmt.Sprintf("%s.%s", path, key)); err != nil {
			return err
		}
	}
	return nil
}

func validateLabels(labels any, path string) error {
	items, ok := labels.([]any)
	if !ok {
		return inputErrorf("%s: %s must be a list of strings", path, keyLabels)
	}
	for _, item := range items {
		if _, ok := item.(string); !ok {
			return inputErrorf("%s: %s must be a list of strings", path, keyLabels)
		}
	}
	return nil
}

func isReservedKey(key string) bool {
	for _, reserved := range ReservedKeys {
		if key == reserved {
			return true
		}
	}
	return false
}

// BlockLabels returns the declared labels of a canonical block.
func BlockLabels(object *canonical.Object) ([]string, error) {
	raw, ok := object.Get(keyLabels)
	if !ok {
		return nil, nil
	}
	items, ok := raw.([]any)
	if !ok {
		return nil, fmt.Errorf("%s must be a list of strings", keyLabels)
	}
	labels := make([]string, 0, len(items))
	for _, item := range items {
		label, ok := item.(string)
		if !ok {
			return nil, fmt.Errorf("%s must be a list of strings", keyLabels)
		}
		labels = append(labels, label)
	}
	return labels, nil
}

// IsBlock reports whether a canonical value is a block object.
func IsBlock(value any) bool {
	object, ok := value.(*canonical.Object)
	if !ok {
		return false
	}
	marker, ok := object.Get(keyIsBlock)
	return ok && marker == true
}

// IsBlockList reports whether a canonical value is a non-empty list of blocks.
func IsBlockList(value any) bool {
	items, ok := value.([]any)
	if !ok || len(items) == 0 {
		return false
	}
	for _, item := range items {
		if !IsBlock(item) {
			return false
		}
	}
	return true
}

// Expression returns the expression source of a canonical expression object.
func Expression(value any) (string, bool) {
	object, ok := value.(*canonical.Object)
	if !ok || object.Len() != 1 {
		return "", false
	}
	raw, ok := object.Get(keyExpression)
	if !ok {
		return "", false
	}
	text, ok := raw.(string)
	return text, ok
}
