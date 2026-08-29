package canonical

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"strconv"
	"strings"
	"unicode/utf8"
)

// UnmarshalJSON decodes a JSON object while preserving its key order.
func (o *Object) UnmarshalJSON(data []byte) error {
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	token, err := decoder.Token()
	if err != nil {
		return err
	}
	if delimiter, ok := token.(json.Delim); !ok || delimiter != '{' {
		return fmt.Errorf("expected a JSON object")
	}
	object, err := decodeJSONObject(decoder)
	if err != nil {
		return err
	}
	*o = *object
	return nil
}

// DecodeJSON parses one JSON document into the canonical model.
func DecodeJSON(data []byte) (any, error) {
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	value, err := decodeJSONValue(decoder)
	if err != nil {
		return nil, err
	}
	if _, err := decoder.Token(); err != io.EOF {
		return nil, fmt.Errorf("unexpected trailing data after the JSON document")
	}
	return value, nil
}

func decodeJSONValue(decoder *json.Decoder) (any, error) {
	token, err := decoder.Token()
	if err != nil {
		return nil, err
	}
	return decodeJSONToken(decoder, token)
}

func decodeJSONToken(decoder *json.Decoder, token json.Token) (any, error) {
	switch typed := token.(type) {
	case json.Delim:
		switch typed {
		case '{':
			return decodeJSONObject(decoder)
		case '[':
			return decodeJSONArray(decoder)
		default:
			return nil, fmt.Errorf("unexpected %q in the JSON document", typed)
		}
	case json.Number:
		return numberFromLiteral(typed.String())
	default:
		return token, nil
	}
}

func decodeJSONObject(decoder *json.Decoder) (*Object, error) {
	object := NewObject()
	for decoder.More() {
		keyToken, err := decoder.Token()
		if err != nil {
			return nil, err
		}
		key, ok := keyToken.(string)
		if !ok {
			return nil, fmt.Errorf("JSON object keys must be strings")
		}
		value, err := decodeJSONValue(decoder)
		if err != nil {
			return nil, err
		}
		object.Set(key, value)
	}
	if _, err := decoder.Token(); err != nil {
		return nil, err
	}
	return object, nil
}

func decodeJSONArray(decoder *json.Decoder) ([]any, error) {
	items := []any{}
	for decoder.More() {
		value, err := decodeJSONValue(decoder)
		if err != nil {
			return nil, err
		}
		items = append(items, value)
	}
	if _, err := decoder.Token(); err != nil {
		return nil, err
	}
	return items, nil
}

func numberFromLiteral(literal string) (any, error) {
	if !strings.ContainsAny(literal, ".eE") {
		if value, err := strconv.ParseInt(literal, 10, 64); err == nil {
			return value, nil
		}
	}
	value, err := strconv.ParseFloat(literal, 64)
	if err != nil {
		return nil, fmt.Errorf("unsupported number: %s", literal)
	}
	return value, nil
}

// MarshalJSON writes the object with its keys in insertion order.
func (o *Object) MarshalJSON() ([]byte, error) {
	buffer := &bytes.Buffer{}
	if err := encodeJSON(buffer, o); err != nil {
		return nil, err
	}
	return buffer.Bytes(), nil
}

// EncodeJSON renders a canonical value as indented JSON. Non-ASCII characters
// are written literally, matching the canonical model's UTF-8 contract.
func EncodeJSON(value any) ([]byte, error) {
	compact := &bytes.Buffer{}
	if err := encodeJSON(compact, value); err != nil {
		return nil, err
	}
	indented := &bytes.Buffer{}
	if err := json.Indent(indented, compact.Bytes(), "", "  "); err != nil {
		return nil, err
	}
	indented.WriteByte('\n')
	return indented.Bytes(), nil
}

func encodeJSON(buffer *bytes.Buffer, value any) error {
	switch typed := value.(type) {
	case nil:
		buffer.WriteString("null")
	case *Object:
		buffer.WriteByte('{')
		for index, key := range typed.Keys() {
			if index > 0 {
				buffer.WriteByte(',')
			}
			writeJSONString(buffer, key)
			buffer.WriteByte(':')
			child, _ := typed.Get(key)
			if err := encodeJSON(buffer, child); err != nil {
				return err
			}
		}
		buffer.WriteByte('}')
	case []any:
		buffer.WriteByte('[')
		for index, item := range typed {
			if index > 0 {
				buffer.WriteByte(',')
			}
			if err := encodeJSON(buffer, item); err != nil {
				return err
			}
		}
		buffer.WriteByte(']')
	case string:
		writeJSONString(buffer, typed)
	case bool:
		buffer.WriteString(strconv.FormatBool(typed))
	case int64:
		buffer.WriteString(strconv.FormatInt(typed, 10))
	case int:
		buffer.WriteString(strconv.Itoa(typed))
	case float64:
		encoded, err := json.Marshal(typed)
		if err != nil {
			return err
		}
		buffer.Write(encoded)
	default:
		return fmt.Errorf("unsupported value of type %T", value)
	}
	return nil
}

func writeJSONString(buffer *bytes.Buffer, value string) {
	buffer.WriteByte('"')
	for _, character := range value {
		switch character {
		case '"':
			buffer.WriteString(`\"`)
		case '\\':
			buffer.WriteString(`\\`)
		case '\n':
			buffer.WriteString(`\n`)
		case '\r':
			buffer.WriteString(`\r`)
		case '\t':
			buffer.WriteString(`\t`)
		default:
			if character < 0x20 {
				fmt.Fprintf(buffer, `\u%04x`, character)
				continue
			}
			if character == utf8.RuneError {
				buffer.WriteString(`�`)
				continue
			}
			buffer.WriteRune(character)
		}
	}
	buffer.WriteByte('"')
}
