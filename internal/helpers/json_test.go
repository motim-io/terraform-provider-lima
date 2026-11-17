package helpers

import (
	"testing"
)

func TestJSONString(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		input any
		want  string
	}{
		{
			name:  "string",
			input: "hello",
			want:  `"hello"`,
		},
		{
			name:  "number",
			input: 42,
			want:  `42`,
		},
		{
			name:  "bool",
			input: true,
			want:  `true`,
		},
		{
			name:  "nil",
			input: nil,
			want:  `null`,
		},
		{
			name:  "map",
			input: map[string]any{"key": "value"},
			want:  `{"key":"value"}`,
		},
		{
			name:  "slice",
			input: []any{1, 2, 3},
			want:  `[1,2,3]`,
		},
		{
			name:  "cyclic reference returns null",
			input: struct{ Self any }{Self: nil},
			want:  `{"Self":null}`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got := JSONString(tt.input)
			if got != tt.want {
				t.Errorf("JSONString() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestParseJSONLines(t *testing.T) {
	t.Parallel()

	type Item struct {
		Name  string `json:"name"`
		Value int    `json:"value"`
	}

	tests := []struct {
		name    string
		input   string
		want    []Item
		wantErr bool
	}{
		{
			name:  "single line",
			input: `{"name":"a","value":1}`,
			want:  []Item{{Name: "a", Value: 1}},
		},
		{
			name:  "multiple lines",
			input: `{"name":"a","value":1}` + "\n" + `{"name":"b","value":2}`,
			want: []Item{
				{Name: "a", Value: 1},
				{Name: "b", Value: 2},
			},
		},
		{
			name:  "empty lines",
			input: `{"name":"a","value":1}` + "\n\n" + `{"name":"b","value":2}`,
			want: []Item{
				{Name: "a", Value: 1},
				{Name: "b", Value: 2},
			},
		},
		{
			name:  "empty string",
			input: "",
			want:  []Item{},
		},
		{
			name:    "invalid json",
			input:   `not json`,
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := ParseJSONLines[Item](tt.input)
			if tt.wantErr {
				if err == nil {
					t.Error("ParseJSONLines() expected error, got nil")
				}

				return
			}

			if err != nil {
				t.Fatalf("ParseJSONLines() unexpected error: %v", err)
			}

			if len(got) != len(tt.want) {
				t.Fatalf("ParseJSONLines() length = %d, want %d", len(got), len(tt.want))
			}

			for i, w := range tt.want {
				if got[i] != w {
					t.Errorf("ParseJSONLines()[%d] = %+v, want %+v", i, got[i], w)
				}
			}
		})
	}
}
