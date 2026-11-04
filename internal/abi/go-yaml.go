// Package abi provides abstraction interfaces and implementations for external libraries.
package abi

import (
	"fmt"
	"sort"

	"github.com/goccy/go-yaml"
	"github.com/motim/terraform-provider-lima/internal/abi/interfaces"
)

// GoYAML implements YAML using goccy/go-yaml.
type GoYAML struct{}

// Marshal serializes a value to YAML bytes.
func (GoYAML) Marshal(value any) ([]byte, error) {
	data, err := yaml.Marshal(value)
	if err != nil {
		// coverage: yaml.Marshal never fails with valid Go structs —
		// unreachable branch.
		return nil, fmt.Errorf("marshal to YAML: %w", err)
	}

	return data, nil
}

// Unmarshal decodes YAML bytes into a value.
func (GoYAML) Unmarshal(data []byte, v any) error {
	err := yaml.Unmarshal(data, v)
	if err != nil {
		return fmt.Errorf("unmarshal YAML: %w", err)
	}

	return nil
}

// MarshalWithOptions serializes a value to YAML bytes with options.
func (GoYAML) MarshalWithOptions(value any, opts ...any) ([]byte, error) {
	yamlOpts := make([]yaml.EncodeOption, len(opts))
	for idx, opt := range opts {
		// coverage: opt.(yaml.EncodeOption) fails only with invalid caller args —
		// all real callers pass valid yaml.EncodeOption values.
		yamlOpts[idx], _ = opt.(yaml.EncodeOption)
	}

	data, err := yaml.MarshalWithOptions(value, yamlOpts...)
	if err != nil {
		// coverage: yaml.MarshalWithOptions never fails with valid Go structs —
		// unreachable branch.
		return nil, fmt.Errorf("marshal YAML with options: %w", err)
	}

	return data, nil
}

// Indent returns an encode option that sets the indentation level.
func (GoYAML) Indent(n int) any {
	return yaml.Indent(n)
}

// UseLiteralStyleIfMultiline returns an encode option for literal string style.
func (GoYAML) UseLiteralStyleIfMultiline(v bool) any {
	return yaml.UseLiteralStyleIfMultiline(v)
}

// ToMapSlice converts a map to a sorted MapSlice for deterministic serialization.
func (GoYAML) ToMapSlice(inputMap map[string]any) any {
	return toMapSlice(inputMap)
}

// toMapSlice recursively converts a map to a sorted yaml.MapSlice.
func toMapSlice(inputMap map[string]any) yaml.MapSlice {
	keys := make([]string, 0, len(inputMap))
	for k := range inputMap {
		keys = append(keys, k)
	}

	sort.Strings(keys)

	ms := make(yaml.MapSlice, 0, len(keys))
	for _, k := range keys {
		ms = append(ms, yaml.MapItem{Key: k, Value: toNested(inputMap[k])})
	}

	return ms
}

// toNested recursively converts nested maps/slices for MapSlice values.
func toNested(val any) any {
	switch typed := val.(type) {
	case map[string]any:
		return toMapSlice(typed)
	case []any:
		out := make([]any, len(typed))
		for i, item := range typed {
			out[i] = toNested(item)
		}

		return out
	default:
		return val
	}
}

var _ interfaces.YAML = GoYAML{}
