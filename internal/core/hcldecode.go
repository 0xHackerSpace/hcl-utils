package core

import (
	"fmt"
	"math/big"
	"sort"
	"strings"

	"github.com/0xHackerSpace/hcl-utils/internal/canonical"
	"github.com/hashicorp/hcl/v2"
	"github.com/hashicorp/hcl/v2/hclsyntax"
	"github.com/zclconf/go-cty/cty"
)

// DecodeHCL parses native HCL into this project's public canonical model.
//
// Every construct HCL has and JSON/YAML lack is made explicit: a block becomes
// an object marked with __is_block__ and __labels__, and any value that is not
// a literal becomes an object holding its source under __expression__.
func DecodeHCL(source []byte, filename string) (*canonical.Object, error) {
	file, diagnostics := hclsyntax.ParseConfig(source, filename, hcl.InitialPos)
	if diagnostics.HasErrors() {
		return nil, inputErrorf("%s", diagnosticsMessage(diagnostics))
	}
	body, ok := file.Body.(*hclsyntax.Body)
	if !ok {
		return nil, inputErrorf("document root must be an object/map")
	}
	return bodyToCanonical(body, source)
}

func diagnosticsMessage(diagnostics hcl.Diagnostics) string {
	messages := make([]string, 0, len(diagnostics))
	for _, diagnostic := range diagnostics {
		if diagnostic.Severity != hcl.DiagError {
			continue
		}
		if diagnostic.Subject != nil {
			messages = append(messages, fmt.Sprintf(
				"line %d, column %d: %s: %s",
				diagnostic.Subject.Start.Line,
				diagnostic.Subject.Start.Column,
				diagnostic.Summary,
				diagnostic.Detail,
			))
			continue
		}
		messages = append(messages, fmt.Sprintf("%s: %s", diagnostic.Summary, diagnostic.Detail))
	}
	return strings.Join(messages, "; ")
}

// bodyItem keeps attributes and blocks in their original source order, which
// the canonical model preserves.
type bodyItem struct {
	offset    int
	name      string
	attribute *hclsyntax.Attribute
	block     *hclsyntax.Block
}

func bodyToCanonical(body *hclsyntax.Body, source []byte) (*canonical.Object, error) {
	items := make([]bodyItem, 0, len(body.Attributes)+len(body.Blocks))
	for name, attribute := range body.Attributes {
		items = append(items, bodyItem{
			offset:    attribute.SrcRange.Start.Byte,
			name:      name,
			attribute: attribute,
		})
	}
	for _, block := range body.Blocks {
		items = append(items, bodyItem{
			offset: block.TypeRange.Start.Byte,
			name:   block.Type,
			block:  block,
		})
	}
	sort.Slice(items, func(left, right int) bool { return items[left].offset < items[right].offset })

	object := canonical.NewObject()
	for _, item := range items {
		if strings.HasPrefix(item.name, "__") {
			return nil, inputErrorf("attributes starting with '__' are reserved: %s", item.name)
		}
		if item.attribute != nil {
			value, err := expressionToCanonical(item.attribute.Expr, source)
			if err != nil {
				return nil, err
			}
			object.Set(item.name, value)
			continue
		}
		block, err := blockToCanonical(item.block, source)
		if err != nil {
			return nil, err
		}
		existing, found := object.Get(item.name)
		if !found {
			object.Set(item.name, []any{block})
			continue
		}
		blocks, ok := existing.([]any)
		if !ok {
			return nil, inputErrorf("cannot mix attribute and block named: %s", item.name)
		}
		object.Set(item.name, append(blocks, block))
	}
	return object, nil
}

func blockToCanonical(block *hclsyntax.Block, source []byte) (*canonical.Object, error) {
	body, err := bodyToCanonical(block.Body, source)
	if err != nil {
		return nil, err
	}
	labels := make([]any, 0, len(block.Labels))
	for _, label := range block.Labels {
		labels = append(labels, label)
	}

	result := canonical.NewObject()
	result.Set(keyIsBlock, true)
	result.Set(keyLabels, labels)
	for _, key := range body.Keys() {
		value, _ := body.Get(key)
		result.Set(key, value)
	}
	return result, nil
}

func expressionToCanonical(expression hclsyntax.Expression, source []byte) (any, error) {
	switch typed := expression.(type) {
	case *hclsyntax.LiteralValueExpr:
		return valueToCanonical(typed.Val)
	case *hclsyntax.TemplateExpr:
		if value, diagnostics := typed.Value(nil); !diagnostics.HasErrors() &&
			!value.IsNull() && value.IsKnown() && value.Type() == cty.String {
			return value.AsString(), nil
		}
		return expressionObject(rangeText(source, typed.Range())), nil
	case *hclsyntax.TemplateWrapExpr:
		// A template holding one interpolation, such as "${var.region}", is the
		// expression it wraps.
		return expressionObject(rangeText(source, typed.Wrapped.Range())), nil
	case *hclsyntax.TupleConsExpr:
		items := make([]any, 0, len(typed.Exprs))
		for _, item := range typed.Exprs {
			value, err := expressionToCanonical(item, source)
			if err != nil {
				return nil, err
			}
			items = append(items, value)
		}
		return items, nil
	case *hclsyntax.ObjectConsExpr:
		object := canonical.NewObject()
		for _, item := range typed.Items {
			key, ok := objectKey(item.KeyExpr)
			if !ok {
				// A computed key cannot be represented as a canonical map, so the
				// whole object stays an expression.
				return expressionObject(rangeText(source, typed.Range())), nil
			}
			if strings.HasPrefix(key, "__") {
				return nil, inputErrorf("attributes starting with '__' are reserved: %s", key)
			}
			value, err := expressionToCanonical(item.ValueExpr, source)
			if err != nil {
				return nil, err
			}
			object.Set(key, value)
		}
		return object, nil
	default:
		return expressionObject(rangeText(source, expression.Range())), nil
	}
}

func objectKey(expression hclsyntax.Expression) (string, bool) {
	if keyword := hcl.ExprAsKeyword(expression); keyword != "" {
		return keyword, true
	}
	value, diagnostics := expression.Value(nil)
	if diagnostics.HasErrors() || value.IsNull() || !value.IsKnown() || value.Type() != cty.String {
		return "", false
	}
	return value.AsString(), true
}

func expressionObject(text string) *canonical.Object {
	object := canonical.NewObject()
	object.Set(keyExpression, text)
	return object
}

func rangeText(source []byte, sourceRange hcl.Range) string {
	start := sourceRange.Start.Byte
	end := sourceRange.End.Byte
	if start < 0 || end > len(source) || start > end {
		return ""
	}
	return string(source[start:end])
}

func valueToCanonical(value cty.Value) (any, error) {
	if value.IsNull() {
		return nil, nil
	}
	if !value.IsKnown() {
		return nil, inputErrorf("unknown values cannot be represented")
	}
	valueType := value.Type()
	switch {
	case valueType == cty.Bool:
		return value.True(), nil
	case valueType == cty.String:
		return value.AsString(), nil
	case valueType == cty.Number:
		return numberToCanonical(value.AsBigFloat()), nil
	case valueType.IsTupleType(), valueType.IsListType(), valueType.IsSetType():
		items := []any{}
		for iterator := value.ElementIterator(); iterator.Next(); {
			_, element := iterator.Element()
			converted, err := valueToCanonical(element)
			if err != nil {
				return nil, err
			}
			items = append(items, converted)
		}
		return items, nil
	case valueType.IsObjectType(), valueType.IsMapType():
		object := canonical.NewObject()
		keys := []string{}
		elements := map[string]cty.Value{}
		for iterator := value.ElementIterator(); iterator.Next(); {
			key, element := iterator.Element()
			name := key.AsString()
			keys = append(keys, name)
			elements[name] = element
		}
		sort.Strings(keys)
		for _, key := range keys {
			converted, err := valueToCanonical(elements[key])
			if err != nil {
				return nil, err
			}
			object.Set(key, converted)
		}
		return object, nil
	default:
		return nil, inputErrorf("unsupported HCL value of type %s", valueType.FriendlyName())
	}
}

func numberToCanonical(number *big.Float) any {
	if number.IsInt() {
		if integer, accuracy := number.Int64(); accuracy == big.Exact {
			return integer
		}
	}
	float, _ := number.Float64()
	return float
}
