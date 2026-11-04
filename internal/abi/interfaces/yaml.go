// Package abi provides abstraction interfaces for external libraries.
package interfaces

// YAML abstracts for dependency injection.
type YAML interface {
	Marshal(v any) ([]byte, error)
	Unmarshal(data []byte, v any) error
	MarshalWithOptions(v any, opts ...any) ([]byte, error)
}
