package helpers

import (
	"encoding/json"
	"strings"
)

// JSONString marshals any value to a JSON string.
func JSONString(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		return "null"
	}

	return string(b)
}

// ParseJSONLines parses a string of one JSON object per line into a slice of T.
// Empty lines are skipped. Each line is unmarshaled independently.
func ParseJSONLines[T any](input string) ([]T, error) {
	var result []T

	trimmed := strings.TrimSpace(input)
	if trimmed == "" {
		return result, nil
	}

	for line := range strings.SplitSeq(trimmed, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}

		var item T

		err := json.Unmarshal([]byte(line), &item)
		if err != nil {
			return nil, err
		}

		result = append(result, item)
	}

	return result, nil
}
