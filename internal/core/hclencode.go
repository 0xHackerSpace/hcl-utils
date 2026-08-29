package core

import (
	"fmt"

	"github.com/0xHackerSpace/hcl-utils/internal/canonical"
	"github.com/hashicorp/hcl/v2"
	"github.com/hashicorp/hcl/v2/hclsyntax"
	"github.com/hashicorp/hcl/v2/hclwrite"
	"github.com/zclconf/go-cty/cty"
)

const expressionProbeName = "hcl_utils_expression"

// EncodeHCL renders the canonical model as native HCL. Generated HCL must
// parse before it is eligible for publication.
func EncodeHCL(document *canonical.Object) (string, error) {
	file := hclwrite.NewEmptyFile()
	if err := writeBody(file.Body(), document); err != nil {
		return "", err
	}
	content := string(hclwrite.Format(file.Bytes()))
	if _, diagnostics := hclsyntax.ParseConfig([]byte(content), "generated.hcl", hcl.InitialPos); diagnostics.HasErrors() {
		return "", fmt.Errorf("generated HCL does not parse: %s", diagnosticsMessage(diagnostics))
	}
	return content, nil
}

func writeBody(body *hclwrite.Body, object *canonical.Object) error {
	wroteAny := false
	for _, key := range object.Keys() {
		value, _ := object.Get(key)
		switch {
		case IsBlockList(value):
			for _, item := range value.([]any) {
				if wroteAny {
					body.AppendNewline()
				}
				if err := writeBlock(body, key, item.(*canonical.Object)); err != nil {
					return err
				}
				wroteAny = true
			}
		case IsBlock(value):
			if wroteAny {
				body.AppendNewline()
			}
			if err := writeBlock(body, key, value.(*canonical.Object)); err != nil {
				return err
			}
			wroteAny = true
		default:
			tokens, err := tokensForValue(value)
			if err != nil {
				return fmt.Errorf("%s: %s", key, err)
			}
			body.SetAttributeRaw(key, tokens)
			wroteAny = true
		}
	}
	return nil
}

func writeBlock(body *hclwrite.Body, blockType string, block *canonical.Object) error {
	labels, err := BlockLabels(block)
	if err != nil {
		return fmt.Errorf("%s: %s", blockType, err)
	}
	nested := body.AppendNewBlock(blockType, labels)
	inner := canonical.NewObject()
	for _, key := range block.Keys() {
		if key == keyIsBlock || key == keyLabels {
			continue
		}
		value, _ := block.Get(key)
		inner.Set(key, value)
	}
	return writeBody(nested.Body(), inner)
}

func tokensForValue(value any) (hclwrite.Tokens, error) {
	if expression, ok := Expression(value); ok {
		return tokensForExpression(expression)
	}
	switch typed := value.(type) {
	case nil:
		return hclwrite.TokensForValue(cty.NullVal(cty.DynamicPseudoType)), nil
	case bool:
		return hclwrite.TokensForValue(cty.BoolVal(typed)), nil
	case string:
		return hclwrite.TokensForValue(cty.StringVal(typed)), nil
	case int64:
		return hclwrite.TokensForValue(cty.NumberIntVal(typed)), nil
	case int:
		return hclwrite.TokensForValue(cty.NumberIntVal(int64(typed))), nil
	case float64:
		return hclwrite.TokensForValue(cty.NumberFloatVal(typed)), nil
	case []any:
		items := make([]hclwrite.Tokens, 0, len(typed))
		for _, item := range typed {
			tokens, err := tokensForValue(item)
			if err != nil {
				return nil, err
			}
			items = append(items, tokens)
		}
		return hclwrite.TokensForTuple(items), nil
	case *canonical.Object:
		attributes := make([]hclwrite.ObjectAttrTokens, 0, typed.Len())
		for _, key := range typed.Keys() {
			child, _ := typed.Get(key)
			tokens, err := tokensForValue(child)
			if err != nil {
				return nil, fmt.Errorf("%s: %s", key, err)
			}
			attributes = append(attributes, hclwrite.ObjectAttrTokens{
				Name:  tokensForObjectKey(key),
				Value: tokens,
			})
		}
		return hclwrite.TokensForObject(attributes), nil
	default:
		return nil, fmt.Errorf("unsupported value of type %T", value)
	}
}

func tokensForObjectKey(key string) hclwrite.Tokens {
	if hclsyntax.ValidIdentifier(key) {
		return hclwrite.TokensForIdentifier(key)
	}
	return hclwrite.TokensForValue(cty.StringVal(key))
}

// tokensForExpression reuses the HCL parser so an expression is validated once
// and re-emitted with the writer's own formatting.
func tokensForExpression(expression string) (hclwrite.Tokens, error) {
	probe := []byte(expressionProbeName + " = " + expression + "\n")
	file, diagnostics := hclwrite.ParseConfig(probe, "expression.hcl", hcl.InitialPos)
	if diagnostics.HasErrors() {
		return nil, fmt.Errorf("invalid expression %q: %s", expression, diagnosticsMessage(diagnostics))
	}
	attribute := file.Body().GetAttribute(expressionProbeName)
	if attribute == nil {
		return nil, fmt.Errorf("invalid expression %q", expression)
	}
	return attribute.Expr().BuildTokens(nil), nil
}
