package helpers_test

import (
	"testing"

	"github.com/motim/terraform-provider-lima/internal/helpers"
	"github.com/motim/terraform-provider-lima/internal/lima"
)

func TestParseJSONLines(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tests := parseJSONLinesTests()
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			got, err := helpers.ParseJSONLines[Item](test.input)
			if test.wantErr {
				if err == nil {
					t.Error("ParseJSONLines() expected error, got nil")
				}

				return
			}

			if err != nil {
				t.Fatalf("ParseJSONLines() unexpected error: %v", err)
			}

			if len(got) != len(test.want) {
				t.Fatalf("ParseJSONLines() length = %d, want %d", len(got), len(test.want))
			}

			for i, w := range test.want {
				if got[i] != w {
					t.Errorf("ParseJSONLines()[%d] = %+v, want %+v", i, got[i], w)
				}
			}
		})
	}
}

type Item struct {
	Name  string `json:"name"`
	Value int    `json:"value"`
}

func parseJSONLinesTests() []struct {
	name    string
	input   string
	want    []Item
	wantErr bool
} {
	return []struct {
		name    string
		input   string
		want    []Item
		wantErr bool
	}{
		{
			name:    "single line",
			input:   `{"name":"a","value":1}`,
			want:    []Item{{Name: "a", Value: 1}},
			wantErr: false,
		},
		{
			name:  "multiple lines",
			input: `{"name":"a","value":1}` + "\n" + `{"name":"b","value":2}`,
			want: []Item{
				{Name: "a", Value: 1},
				{Name: "b", Value: 2},
			},
			wantErr: false,
		},
		{
			name:  "empty lines",
			input: `{"name":"a","value":1}` + "\n\n" + `{"name":"b","value":2}`,
			want: []Item{
				{Name: "a", Value: 1},
				{Name: "b", Value: 2},
			},
			wantErr: false,
		},
		{
			name:    lima.TestEmptyStringName,
			input:   "",
			want:    []Item{},
			wantErr: false,
		},
		{
			name:    "invalid json",
			input:   `not json`,
			want:    nil,
			wantErr: true,
		},
	}
}
