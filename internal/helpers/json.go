package helpers

import "encoding/json"

// JSONString marshals any value to a JSON string.
func JSONString(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		return "null"
	}

	return string(b)
}
