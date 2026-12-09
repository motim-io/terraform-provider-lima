package helpers

// export_test.go exports internal symbols for use by the helpers_test package.
// This file is in package helpers (not helpers_test) so it can access private
// symbols.

// DecimalBytesFunc exposes decimalBytes for unit testing. The public
// ParseSize regex gates unit suffixes before they reach decimalBytes, so the
// unknown-suffix defense branch is only reachable through this hook.
func DecimalBytesFunc(value float64, unit string) (int64, error) {
	return decimalBytes(value, unit)
}
