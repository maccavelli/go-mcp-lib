package mcp

import (
	"encoding/json"
	"fmt"
	"sync"

	"github.com/maccavelli/go-mcp-lib/codec"
	"github.com/maccavelli/go-mcp-lib/internal/validation"
)

// outputValidator validates structured tool output against a declared
// output schema before emission. Schemas compile once at registration
// through the canonical adapter; validation failures reject the
// output — invalid results are never emitted silently.
type outputValidator struct {
	mu      sync.RWMutex
	schemas map[string]*validation.Compiled
}

func newOutputValidator() *outputValidator {
	return &outputValidator{
		schemas: make(map[string]*validation.Compiled),
	}
}

// check validates a structured output value against the tool's
// declared schema. No declaration means no check — absence is not a
// failure.
func (v *outputValidator) check(tool string, output any) error {
	v.mu.RLock()
	compiled, ok := v.schemas[tool]
	v.mu.RUnlock()
	if !ok {
		return nil
	}
	value, err := decodeExact(output)
	if err != nil {
		return typed(ErrToolCall,
			fmt.Sprintf("tool %q output does not decode", tool), err)
	}
	if err := compiled.Validate(value); err != nil {
		return typed(ErrToolCall,
			fmt.Sprintf("tool %q output rejected by declared schema", tool), err)
	}
	return nil
}

func (v *outputValidator) store(tool string, compiled *validation.Compiled) {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.schemas[tool] = compiled
}

func (v *outputValidator) remove(tool string) {
	v.mu.Lock()
	defer v.mu.Unlock()
	delete(v.schemas, tool)
}

// checkCompiled validates against a schema captured when the call was
// admitted, so a removal or replacement during the call cannot change it
// (FA24).
func checkCompiled(tool string, compiled *validation.Compiled, output any) error {
	value, err := decodeExact(output)
	if err != nil {
		return typed(ErrToolCall, fmt.Sprintf("tool %q output does not decode", tool), err)
	}
	if err := compiled.Validate(value); err != nil {
		return typed(ErrToolCall, fmt.Sprintf("tool %q output rejected by declared schema", tool), err)
	}
	return nil
}

func (v *outputValidator) required(tool string) bool {
	v.mu.RLock()
	defer v.mu.RUnlock()
	_, present := v.schemas[tool]
	return present
}

// decodeExact turns raw bytes, a string, a RawMessage, or a Go value
// into the exact-token decoded representation the canonical
// validator needs: numbers become json.Number, never float64.
func decodeExact(input any) (any, error) {
	var raw []byte
	switch typed := input.(type) {
	case []byte:
		raw = typed
	case string:
		raw = []byte(typed)
	case json.RawMessage:
		raw = typed
	default:
		marshaled, err := codec.Marshal(input, validation.MessageBounds())
		if err != nil {
			return nil, err
		}
		raw = marshaled
	}
	var out any
	if err := codec.Unmarshal(raw, &out, validation.MessageBounds()); err != nil {
		return nil, err
	}
	return out, nil
}
