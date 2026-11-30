package protocoltest_test

import (
	stdjson "encoding/json"
	json "encoding/json/v2"
	"slices"
	"strings"
	"testing"

	p "github.com/maccavelli/go-mcp-lib/protocol"
)

type typeCase struct {
	name, pointer string
	run           func(*testing.T, string)
}

type variantCase struct {
	name, pointer, literal string
	run                    func(*testing.T, string, string)
}

func mustMarshal(t *testing.T, value any) []byte {
	t.Helper()
	body, err := json.Marshal(value)
	if err != nil {
		t.Fatalf("marshal %T: %v", value, err)
	}
	return body
}

// checkType drives one owned type through decode, re-encode, and the schema's
// own negative space: missing required members, unknown members, wrong kinds.
func checkType[T any](t *testing.T, pointer string) {
	t.Helper()
	instance := synthesizeJSON(t, pointer)
	var value T
	if err := json.Unmarshal(instance, &value); err != nil {
		t.Fatalf("decode schema-minimal instance %s: %v", instance, err)
	}
	if got, want := canonical(t, mustMarshal(t, value)), canonical(t, instance); got != want {
		t.Fatalf("round trip changed instance:\n got %s\nwant %s", got, want)
	}

	node := deref(t, resolvePointer(t, pointer))
	switch node["type"] {
	case "object":
		checkObject[T](t, node, instance)
	case "string":
		expectDecodeError[T](t, []byte(`[]`), "array for string type")
	case "array":
		expectDecodeError[T](t, []byte(`{}`), "object for array type")
	}
}

func checkObject[T any](t *testing.T, node map[string]any, instance []byte) {
	t.Helper()
	expectDecodeError[T](t, []byte(`[]`), "array for object type")
	required, _ := node["required"].([]any)
	for _, name := range required {
		var fields map[string]stdjson.RawMessage
		if err := stdjson.Unmarshal(instance, &fields); err != nil {
			t.Fatal(err)
		}
		delete(fields, name.(string))
		body, err := stdjson.Marshal(fields)
		if err != nil {
			t.Fatal(err)
		}
		expectDecodeError[T](t, body, "missing required "+name.(string))
	}
	var fields map[string]stdjson.RawMessage
	if err := stdjson.Unmarshal(instance, &fields); err != nil {
		t.Fatal(err)
	}
	fields["zz-extra"] = stdjson.RawMessage(`7`)
	extended, err := stdjson.Marshal(fields)
	if err != nil {
		t.Fatal(err)
	}
	switch extra := node["additionalProperties"]; {
	case extra == false:
		expectDecodeError[T](t, extended, "unknown member on closed object")
	case extra == true || isEmptySchema(extra):
		var value T
		if err := json.Unmarshal(extended, &value); err != nil {
			t.Fatalf("open object rejected unknown member: %v", err)
		}
		if got, want := canonical(t, mustMarshal(t, value)), canonical(t, extended); got != want {
			t.Fatalf("unknown member not preserved:\n got %s\nwant %s", got, want)
		}
	}
	props, _ := node["properties"].(map[string]any)
	for _, name := range required {
		if constant, ok := props[name.(string)].(map[string]any)["const"]; ok {
			var zero T
			if _, err := json.Marshal(zero); err == nil {
				t.Fatalf("zero value with required const %s=%v encoded without error", name, constant)
			}
			return
		}
	}
}

func isEmptySchema(node any) bool {
	object, ok := node.(map[string]any)
	return ok && len(object) == 0
}

func expectDecodeError[T any](t *testing.T, body []byte, why string) {
	t.Helper()
	var value T
	if err := json.Unmarshal(body, &value); err == nil {
		t.Fatalf("%s: decoded without error: %s", why, body)
	}
}

// checkUnion proves the zero union and a null body are rejected unless the
// union's own schema accepts null.
func checkUnion[U any](t *testing.T, pointer string) {
	t.Helper()
	var zero U
	if body, err := json.Marshal(zero); err == nil {
		t.Fatalf("zero union encoded as %s", body)
	}
	if !acceptsNull(t, resolvePointer(t, pointer), 0) {
		expectDecodeError[U](t, []byte(`null`), "null for non-null union")
	}
}

// variantCheck constructs a branch, proves the wire form, and reads it back
// through the typed accessor, both from the constructor and from raw JSON.
func variantCheck[U, V any](from func(V) (U, error), as func(U) (V, error)) func(*testing.T, string, string) {
	return func(t *testing.T, pointer, literal string) {
		t.Helper()
		instance := []byte(literal)
		if literal == "" {
			instance = synthesizeJSON(t, pointer)
		}
		var input V
		if err := json.Unmarshal(instance, &input); err != nil {
			t.Fatalf("decode branch instance %s: %v", instance, err)
		}
		built, err := from(input)
		if err != nil {
			t.Fatalf("constructor rejected %s: %v", instance, err)
		}
		if got, want := canonical(t, mustMarshal(t, built)), canonical(t, instance); got != want {
			t.Fatalf("constructed wire form:\n got %s\nwant %s", got, want)
		}
		read, err := as(built)
		if err != nil {
			t.Fatalf("accessor rejected constructed branch: %v", err)
		}
		if got, want := canonical(t, mustMarshal(t, read)), canonical(t, instance); got != want {
			t.Fatalf("accessor value:\n got %s\nwant %s", got, want)
		}
		var decoded U
		if err := json.Unmarshal(instance, &decoded); err != nil {
			t.Fatalf("decode union from branch instance: %v", err)
		}
		if _, err := as(decoded); err != nil {
			t.Fatalf("accessor rejected decoded branch: %v", err)
		}
	}
}

func TestProtocolOwnedTypes(t *testing.T) {
	if len(typeCases) < 150 {
		t.Fatalf("generated type table shrank to %d rows", len(typeCases))
	}
	for _, c := range typeCases {
		t.Run(describe(c.name, c.pointer), func(t *testing.T) { c.run(t, c.pointer) })
	}
}

func TestProtocolUnions(t *testing.T) {
	if len(unionCases) < 20 {
		t.Fatalf("generated union table shrank to %d rows", len(unionCases))
	}
	for _, c := range unionCases {
		t.Run(describe(c.name, c.pointer), func(t *testing.T) { c.run(t, c.pointer) })
	}
}

func TestProtocolUnionVariants(t *testing.T) {
	if len(variantCases) < 90 {
		t.Fatalf("generated variant table shrank to %d rows", len(variantCases))
	}
	for _, c := range variantCases {
		t.Run(c.name, func(t *testing.T) { c.run(t, c.pointer, c.literal) })
	}
}

func TestProtocolSchemaBindings(t *testing.T) {
	bindings, err := p.SchemaBindings()
	if err != nil {
		t.Fatal(err)
	}
	if len(bindings) == 0 {
		t.Fatal("no bindings")
	}
	known := map[string]bool{}
	for _, binding := range bindings {
		if binding.Definition == "" || binding.Pointer == "" || binding.GoName == "" || binding.Disposition == "" {
			t.Fatalf("incomplete binding %+v", binding)
		}
		known[binding.GoName] = true
		if !strings.HasPrefix(binding.Pointer, "#/") {
			t.Fatalf("binding pointer %q is not a schema pointer", binding.Pointer)
		}
	}
	for _, c := range slices.Concat(typeCases, unionCases) {
		if strings.Count(c.pointer, "/") == 2 && !known[c.name] {
			t.Fatalf("owned type %s has no schema binding", c.name)
		}
	}
	// Mutating the returned slice must not change later reads.
	bindings[0].GoName = "mutated"
	again, err := p.SchemaBindings()
	if err != nil || again[0].GoName == "mutated" {
		t.Fatalf("SchemaBindings aliases internal state: %v %q", err, again[0].GoName)
	}
}

func TestProtocolNumberExactness(t *testing.T) {
	for _, token := range []string{
		"0", "-0", "1", "12345678901234567890123456789", "-9007199254740993",
		"0.1000000000000000055511151231257827", "1e400", "1.5E-3", "123456789.123456789012345678901234567890",
	} {
		number, err := p.NewNumber(token)
		if err != nil {
			t.Fatalf("NewNumber(%q): %v", token, err)
		}
		if string(number) != token {
			t.Fatalf("NewNumber(%q) = %q", token, number)
		}
		if body := mustMarshal(t, number); string(body) != token {
			t.Fatalf("marshal %q = %s", token, body)
		}
		var decoded p.Number
		if err := json.Unmarshal([]byte(token), &decoded); err != nil || string(decoded) != token {
			t.Fatalf("unmarshal %q = %q, %v", token, decoded, err)
		}
	}
	for _, token := range []string{"", " 1", "1 ", "01", "1.", "+1", "NaN", `"1"`, "[1]", "0x10", strings.Repeat("9", 1<<20)} {
		if number, err := p.NewNumber(token); err == nil {
			t.Fatalf("NewNumber(%.20q) accepted as %.20q", token, number)
		}
	}
	if _, err := json.Marshal(p.Number("bad")); err == nil {
		t.Fatal("marshal of invalid Number succeeded")
	}
	var decoded p.Number
	for _, body := range []string{`"1"`, `true`, `null`, `[1]`} {
		if err := json.Unmarshal([]byte(body), &decoded); err == nil {
			t.Fatalf("unmarshal %s into Number succeeded as %q", body, decoded)
		}
	}
}

func TestProtocolIdentifierBranches(t *testing.T) {
	huge, err := p.NewNumber("98765432109876543210987654321")
	if err != nil {
		t.Fatal(err)
	}
	id, err := p.RequestIDFromInteger(huge)
	if err != nil {
		t.Fatal(err)
	}
	if body := mustMarshal(t, id); string(body) != string(huge) {
		t.Fatalf("RequestID integer wire form %s, want exact %s", body, huge)
	}
	if got, err := id.AsInteger(); err != nil || got != huge {
		t.Fatalf("AsInteger = %q, %v", got, err)
	}
	if _, err := id.AsString(); err == nil {
		t.Fatal("integer RequestID read as string")
	}
	text, err := p.RequestIDFromString("abc")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := text.AsInteger(); err == nil {
		t.Fatal("string RequestID read as integer")
	}
	var fractional p.RequestID
	if err := json.Unmarshal([]byte(`1.5`), &fractional); err == nil {
		t.Fatal("fractional RequestID accepted")
	}
	var token p.ProgressToken
	if err := json.Unmarshal([]byte(`12345678901234567890123`), &token); err != nil {
		t.Fatal(err)
	}
	if body := mustMarshal(t, token); string(body) != `12345678901234567890123` {
		t.Fatalf("ProgressToken wire form %s", body)
	}
	if _, err := token.AsString(); err == nil {
		t.Fatal("integer ProgressToken read as string")
	}
	scalar, err := p.JSONValueVariant3FromBoolean(true)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := scalar.AsString(); err == nil {
		t.Fatal("boolean scalar read as string")
	}
	if _, err := scalar.AsInteger(); err == nil {
		t.Fatal("boolean scalar read as integer")
	}
	if got, err := scalar.AsBoolean(); err != nil || !got {
		t.Fatalf("AsBoolean = %v, %v", got, err)
	}
	// The three scalar branches share one schema pointer, so only the
	// accessor's own kind check can tell them apart.
	for name, build := range map[string]func() (p.JSONValueVariant3, error){
		"integer": func() (p.JSONValueVariant3, error) { return p.JSONValueVariant3FromInteger("1") },
		"string":  func() (p.JSONValueVariant3, error) { return p.JSONValueVariant3FromString("1") },
	} {
		value, err := build()
		if err != nil {
			t.Fatal(err)
		}
		accept := map[string]bool{"integer": name == "integer", "string": name == "string", "boolean": false}
		_, errInteger := value.AsInteger()
		_, errString := value.AsString()
		_, errBoolean := value.AsBoolean()
		if (errInteger == nil) != accept["integer"] || (errString == nil) != accept["string"] || (errBoolean == nil) != accept["boolean"] {
			t.Fatalf("%s scalar accessors: integer=%v string=%v boolean=%v", name, errInteger, errString, errBoolean)
		}
	}
	var zeroUnion p.JSONValueVariant3
	if _, err := zeroUnion.AsString(); err == nil {
		t.Fatal("zero union accessor succeeded")
	}
}

func TestProtocolFieldSemantics(t *testing.T) {
	var absent p.Field[string]
	if !absent.IsZero() || absent.IsPresent() || absent.IsNull() {
		t.Fatal("zero Field must be absent")
	}
	if _, ok := absent.Get(); ok {
		t.Fatal("absent Field reported a value")
	}
	empty := p.Present("")
	if empty.IsZero() || !empty.IsPresent() || empty.IsNull() {
		t.Fatal("Present(zero) must be present and non-null")
	}
	if value, ok := empty.Get(); !ok || value != "" {
		t.Fatalf("Present(\"\").Get = %q, %v", value, ok)
	}
	null := p.Null[string]()
	if null.IsZero() || !null.IsPresent() || !null.IsNull() {
		t.Fatal("Null must be present and null")
	}
	if _, ok := null.Get(); ok {
		t.Fatal("null Field reported a value")
	}
	if body := mustMarshal(t, absent); string(body) != "null" {
		t.Fatalf("bare absent Field encodes as %s", body)
	}

	omitted := mustMarshal(t, p.BaseMetadata{Name: "n"})
	if string(omitted) != `{"name":"n"}` {
		t.Fatalf("absent Field was not omitted: %s", omitted)
	}
	included := mustMarshal(t, p.BaseMetadata{Name: "n", Title: p.Present("")})
	if string(included) != `{"name":"n","title":""}` {
		t.Fatalf("empty present Field lost: %s", included)
	}
	if _, err := json.Marshal(p.BaseMetadata{Name: "n", Title: p.Null[string]()}); err == nil {
		t.Fatal("explicit null accepted for a non-nullable schema member")
	}
	var decoded p.BaseMetadata
	if err := json.Unmarshal([]byte(`{"name":"n","title":"t"}`), &decoded); err != nil {
		t.Fatal(err)
	}
	if title, ok := decoded.Title.Get(); !ok || title != "t" {
		t.Fatalf("decoded Title = %q, %v", title, ok)
	}
	if err := json.Unmarshal([]byte(`{"name":"n","title":5}`), &decoded); err == nil {
		t.Fatal("wrong-typed Field decoded")
	}
	var nullable p.Field[string]
	if err := json.Unmarshal([]byte(`null`), &nullable); err != nil || !nullable.IsNull() {
		t.Fatalf("null decode: %v null=%v", err, nullable.IsNull())
	}
	if err := json.Unmarshal([]byte(`"v"`), &nullable); err != nil || nullable.IsNull() {
		t.Fatalf("value decode over null: %v null=%v", err, nullable.IsNull())
	}
}
