package mcp

import (
	legacyjson "encoding/json"
	"encoding/json/jsontext"
	"fmt"
	"net/url"
	"reflect"
	"slices"
	"strings"

	"github.com/google/jsonschema-go/jsonschema"
	"github.com/maccavelli/go-mcp-lib/codec"
	"github.com/maccavelli/go-mcp-lib/internal/validation"
)

// declaredSchema owns a detached schema and the property-default projection.
// Inference supplies schema data only. The canonical adapter owns validation.
type declaredSchema struct {
	document any
	compiled *validation.Compiled
	defaults *propertyDefaults
}

type propertyDefaults struct {
	value    any
	hasValue bool
	children map[string]*propertyDefaults
}

func inferredSchema[T any](explicit any, input bool) (any, any, error) {
	if explicit != nil {
		return explicit, nil, nil
	}
	typ := reflect.TypeFor[T]()
	if typ == reflect.TypeFor[any]() {
		if input {
			return map[string]any{"type": "object"}, nil, nil
		}
		return nil, nil, nil
	}
	var zero any
	if typ.Kind() == reflect.Pointer {
		typ = typ.Elem()
		zero = reflect.Zero(typ).Interface()
	}
	if err := checkInference(typ, map[reflect.Type]bool{}); err != nil {
		return nil, nil, err
	}
	schema, err := jsonschema.ForType(typ, &jsonschema.ForOptions{TypeSchemas: map[reflect.Type]*jsonschema.Schema{reflect.TypeFor[legacyjson.Number](): {Type: "number"}}})
	return schema, zero, err
}

func checkInference(typ reflect.Type, seen map[reflect.Type]bool) error {
	if seen[typ] {
		return nil
	}
	seen[typ] = true
	marshaler := reflect.TypeFor[interface{ MarshalJSONTo(*jsontext.Encoder) error }]()
	unmarshaler := reflect.TypeFor[interface{ UnmarshalJSONFrom(*jsontext.Decoder) error }]()
	if typ.Implements(marshaler) || reflect.PointerTo(typ).Implements(marshaler) || typ.Implements(unmarshaler) || reflect.PointerTo(typ).Implements(unmarshaler) {
		return fmt.Errorf("explicit schema required for custom JSON v2 codec")
	}
	switch typ.Kind() {
	case reflect.Pointer, reflect.Slice, reflect.Array, reflect.Map:
		return checkInference(typ.Elem(), seen)
	case reflect.Struct:
		for index := 0; index < typ.NumField(); index++ {
			field := typ.Field(index)
			if !field.IsExported() || field.Tag.Get("json") == "-" {
				continue
			}
			options := strings.Split(field.Tag.Get("json"), ",")
			for _, option := range options[1:] {
				if option != "" && option != "omitempty" && option != "omitzero" {
					return fmt.Errorf("explicit schema required for JSON field encoding options")
				}
			}
			if err := checkInference(field.Type, seen); err != nil {
				return err
			}
		}
	}
	return nil
}

func prepareSchema(name, direction string, document any) (*declaredSchema, error) {
	if document == nil {
		return nil, nil
	}
	doc, err := decodeExact(document)
	if err != nil {
		return nil, typed(ErrRegistration, direction+" schema does not decode", err)
	}
	if direction == "input" {
		object, ok := doc.(map[string]any)
		// FA04: no silent patching. The pointer names where the root type
		// assertion is missing or wrong.
		if !ok {
			return nil, typed(ErrRegistration, `input schema root must be an object with "type": "object" (at /)`, nil)
		}
		if object["type"] != "object" {
			return nil, typed(ErrRegistration, `input schema root must declare "type": "object" (at /type)`, nil)
		}
		if err := checkHeaderDeclarations(object, map[string]bool{}); err != nil {
			return nil, typed(ErrRegistration, "invalid parameter header annotation", err)
		}
	}
	adapter := validation.New(256)
	uri := "https://go-mcp-lib.invalid/tools/" + url.PathEscape(name) + "/" + direction + ".json"
	compiled, err := adapter.Compile(direction, uri, doc)
	if err != nil {
		return nil, typed(ErrRegistration, direction+" schema rejected", err)
	}
	if err := adapter.Register(uri, doc); err != nil {
		return nil, typed(ErrRegistration, direction+" schema registry rejected", err)
	}
	defaults, err := collectDefaults(adapter, uri, "", doc)
	if err != nil {
		return nil, typed(ErrRegistration, direction+" schema default rejected", err)
	}
	return &declaredSchema{document: doc, compiled: compiled, defaults: defaults}, nil
}

func collectDefaults(adapter *validation.Adapter, uri, pointer string, document any) (*propertyDefaults, error) {
	schema, ok := document.(map[string]any)
	if !ok {
		return nil, nil
	}
	node := &propertyDefaults{children: map[string]*propertyDefaults{}}
	if value, present := schema["default"]; present {
		compiled, err := adapter.Compile("default:"+pointer, uri+"/defaults/"+url.PathEscape(pointer), map[string]any{"$ref": uri + "#" + pointer})
		if err != nil {
			return nil, err
		}
		if err := compiled.Validate(value); err != nil {
			return nil, err
		}
		node.value, node.hasValue = value, true
	}
	required, _ := schema["required"].([]any)
	properties, _ := schema["properties"].(map[string]any)
	for key, property := range properties {
		escaped := strings.ReplaceAll(strings.ReplaceAll(key, "~", "~0"), "/", "~1")
		child, err := collectDefaults(adapter, uri, pointer+"/properties/"+escaped, property)
		if err != nil {
			return nil, err
		}
		if slices.Contains(required, any(key)) {
			continue
		}
		if child != nil {
			node.children[key] = child
		}
	}
	// Defaults remain annotations outside object properties, but every declared
	// default must still be valid at its schema location, including required
	// properties. Walk schema positions only, never const/enum/default instances.
	for _, keyword := range []string{"$defs", "definitions", "patternProperties", "dependentSchemas"} {
		entries, _ := schema[keyword].(map[string]any)
		for name, entry := range entries {
			escaped := strings.ReplaceAll(strings.ReplaceAll(name, "~", "~0"), "/", "~1")
			if _, err := collectDefaults(adapter, uri, pointer+"/"+keyword+"/"+escaped, entry); err != nil {
				return nil, err
			}
		}
	}
	for _, keyword := range []string{"items", "additionalProperties", "unevaluatedProperties", "propertyNames", "contains", "unevaluatedItems", "not", "if", "then", "else", "contentSchema"} {
		if entry, present := schema[keyword]; present {
			if _, err := collectDefaults(adapter, uri, pointer+"/"+keyword, entry); err != nil {
				return nil, err
			}
		}
	}
	for _, keyword := range []string{"allOf", "anyOf", "oneOf", "prefixItems"} {
		entries, _ := schema[keyword].([]any)
		for index, entry := range entries {
			if _, err := collectDefaults(adapter, uri, fmt.Sprintf("%s/%s/%d", pointer, keyword, index), entry); err != nil {
				return nil, err
			}
		}
	}
	if !node.hasValue && len(node.children) == 0 {
		return nil, nil
	}
	return node, nil
}

func (d *propertyDefaults) apply(value any) error {
	if d == nil {
		return nil
	}
	object, ok := value.(map[string]any)
	if !ok {
		return nil
	}
	for key, child := range d.children {
		entry, present := object[key]
		if !present {
			if child.hasValue {
				var err error
				entry, err = cloneValue(child.value)
				if err != nil {
					return err
				}
			} else {
				entry = map[string]any{}
			}
			object[key] = entry
		}
		if err := child.apply(entry); err != nil {
			return err
		}
	}
	return nil
}

func (d *declaredSchema) normalize(raw []byte, output bool) ([]byte, error) {
	var value any
	if err := codec.Unmarshal(raw, &value, codec.DefaultBounds()); err != nil {
		return nil, err
	}
	if output && value == nil {
		if object, ok := d.document.(map[string]any); ok && object["type"] == "object" {
			value = map[string]any{}
		}
	}
	if err := d.defaults.apply(value); err != nil {
		return nil, err
	}
	if err := d.compiled.Validate(value); err != nil {
		return nil, err
	}
	return codec.Marshal(value, codec.DefaultBounds())
}

func checkHeaderDeclarations(schema map[string]any, seen map[string]bool) error {
	properties, _ := schema["properties"].(map[string]any)
	for _, raw := range properties {
		property, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		if annotation, present := property["x-mcp-header"]; present {
			name, ok := annotation.(string)
			if !ok || name == "" || !slices.Contains([]any{"string", "integer", "boolean"}, property["type"]) {
				return fmt.Errorf("header annotation requires a token name and a primitive property")
			}
			for _, char := range name {
				if (char < 'a' || char > 'z') && (char < 'A' || char > 'Z') && (char < '0' || char > '9') && !strings.ContainsRune("!#$%&'*+-.^_`|~", char) {
					return fmt.Errorf("invalid header token")
				}
			}
			lower := strings.ToLower(name)
			if seen[lower] {
				return fmt.Errorf("duplicate header token")
			}
			seen[lower] = true
		}
		if err := checkHeaderDeclarations(property, seen); err != nil {
			return err
		}
	}
	return nil
}
