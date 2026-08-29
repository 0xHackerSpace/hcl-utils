package canonical

import (
	"bytes"
	"fmt"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

// UnmarshalYAML decodes a YAML mapping while preserving its key order.
func (o *Object) UnmarshalYAML(node *yaml.Node) error {
	value, err := fromYAMLNode(node)
	if err != nil {
		return err
	}
	object, ok := value.(*Object)
	if !ok {
		return fmt.Errorf("expected a YAML mapping")
	}
	*o = *object
	return nil
}

// DecodeYAML parses one YAML document into the canonical model. An empty
// document decodes to nil, matching PyYAML's safe_load.
func DecodeYAML(data []byte) (any, error) {
	var node yaml.Node
	if err := yaml.Unmarshal(data, &node); err != nil {
		return nil, err
	}
	if node.Kind == 0 || len(node.Content) == 0 {
		return nil, nil
	}
	return fromYAMLNode(&node)
}

func fromYAMLNode(node *yaml.Node) (any, error) {
	switch node.Kind {
	case yaml.DocumentNode:
		if len(node.Content) == 0 {
			return nil, nil
		}
		return fromYAMLNode(node.Content[0])
	case yaml.AliasNode:
		return fromYAMLNode(node.Alias)
	case yaml.MappingNode:
		object := NewObject()
		for index := 0; index+1 < len(node.Content); index += 2 {
			keyNode := node.Content[index]
			key, err := yamlKey(keyNode)
			if err != nil {
				return nil, err
			}
			value, err := fromYAMLNode(node.Content[index+1])
			if err != nil {
				return nil, err
			}
			object.Set(key, value)
		}
		return object, nil
	case yaml.SequenceNode:
		items := make([]any, 0, len(node.Content))
		for _, child := range node.Content {
			value, err := fromYAMLNode(child)
			if err != nil {
				return nil, err
			}
			items = append(items, value)
		}
		return items, nil
	case yaml.ScalarNode:
		return yamlScalar(node)
	default:
		return nil, fmt.Errorf("unsupported YAML node at line %d", node.Line)
	}
}

func yamlKey(node *yaml.Node) (string, error) {
	value, err := fromYAMLNode(node)
	if err != nil {
		return "", err
	}
	key, ok := value.(string)
	if !ok {
		return "", fmt.Errorf("mapping keys must be strings (line %d)", node.Line)
	}
	return key, nil
}

func yamlScalar(node *yaml.Node) (any, error) {
	switch node.Tag {
	case "!!null":
		return nil, nil
	case "!!bool":
		return strconv.ParseBool(strings.ToLower(node.Value))
	case "!!int":
		var value int64
		if err := node.Decode(&value); err != nil {
			var unsigned uint64
			if unsignedErr := node.Decode(&unsigned); unsignedErr == nil {
				return float64(unsigned), nil
			}
			return nil, err
		}
		return value, nil
	case "!!float":
		var value float64
		if err := node.Decode(&value); err != nil {
			return nil, err
		}
		return value, nil
	case "!!str", "":
		return node.Value, nil
	default:
		return node.Value, nil
	}
}

// MarshalYAML renders the object with its keys in insertion order.
func (o *Object) MarshalYAML() (any, error) {
	return toYAMLNode(o)
}

// EncodeYAML renders a canonical value as a YAML document.
func EncodeYAML(value any) ([]byte, error) {
	node, err := toYAMLNode(value)
	if err != nil {
		return nil, err
	}
	buffer := &bytes.Buffer{}
	encoder := yaml.NewEncoder(buffer)
	encoder.SetIndent(2)
	if err := encoder.Encode(node); err != nil {
		return nil, err
	}
	if err := encoder.Close(); err != nil {
		return nil, err
	}
	return buffer.Bytes(), nil
}

func toYAMLNode(value any) (*yaml.Node, error) {
	switch typed := value.(type) {
	case nil:
		return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!null", Value: "null"}, nil
	case *Object:
		node := &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
		for _, key := range typed.Keys() {
			child, _ := typed.Get(key)
			valueNode, err := toYAMLNode(child)
			if err != nil {
				return nil, err
			}
			node.Content = append(node.Content, yamlStringNode(key), valueNode)
		}
		return node, nil
	case []any:
		node := &yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq"}
		for _, item := range typed {
			itemNode, err := toYAMLNode(item)
			if err != nil {
				return nil, err
			}
			node.Content = append(node.Content, itemNode)
		}
		return node, nil
	case string:
		return yamlStringNode(typed), nil
	case bool:
		return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!bool", Value: strconv.FormatBool(typed)}, nil
	case int64:
		return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!int", Value: strconv.FormatInt(typed, 10)}, nil
	case int:
		return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!int", Value: strconv.Itoa(typed)}, nil
	case float64:
		return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!float", Value: strconv.FormatFloat(typed, 'g', -1, 64)}, nil
	default:
		return nil, fmt.Errorf("unsupported value of type %T", value)
	}
}

func yamlStringNode(value string) *yaml.Node {
	node := &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: value}
	// A plain scalar that YAML would read back as another type must be quoted.
	if value == "" || plainScalarIsAmbiguous(value) {
		node.Style = yaml.DoubleQuotedStyle
	}
	return node
}

func plainScalarIsAmbiguous(value string) bool {
	var probe yaml.Node
	if err := yaml.Unmarshal([]byte(value), &probe); err != nil {
		return true
	}
	if probe.Kind != yaml.DocumentNode || len(probe.Content) != 1 {
		return true
	}
	scalar := probe.Content[0]
	return scalar.Kind != yaml.ScalarNode || scalar.Tag != "!!str" || scalar.Value != value
}
