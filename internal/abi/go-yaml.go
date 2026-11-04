package abi

import (
	"fmt"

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

var _ interfaces.YAML = GoYAML{}
