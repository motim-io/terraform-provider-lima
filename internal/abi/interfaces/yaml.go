// Package interfaces provides abstraction interfaces for external libraries.
package interfaces

// YAML abstracts goccy/go-yaml for dependency injection.
type YAML interface {
	Marshal(v any) ([]byte, error)
	Unmarshal(data []byte, v any) error
	MarshalWithOptions(v any, opts ...any) ([]byte, error)
	// Indent returns an encode option that sets the indentation level.
	Indent(n int) any
	// UseLiteralStyleIfMultiline returns an encode option for literal string style.
	UseLiteralStyleIfMultiline(v bool) any
	// ToMapSlice converts a map to a sorted key-value collection for deterministic serialization.
	ToMapSlice(m map[string]any) any
}
