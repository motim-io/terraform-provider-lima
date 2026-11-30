package helpers_test

import (
	"errors"
	"testing"

	"github.com/motim/terraform-provider-lima/internal/helpers"
)

var errOriginal = errors.New("original")

func TestWrap(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		err  error
		msg  string
		want string
	}{
		{
			name: "nil error",
			err:  nil,
			msg:  "test",
			want: "",
		},
		{
			name: "wrapped error",
			err:  errOriginal,
			msg:  "context",
			want: "context: original",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got := helpers.Wrap(tt.err, tt.msg)
			if tt.want == "" {
				if got != nil {
					t.Errorf("Wrap() = %v, want nil", got)
				}

				return
			}

			if got == nil {
				t.Error("Wrap() returned nil, want error")
			}

			if got.Error() != tt.want {
				t.Errorf("Wrap() = %q, want %q", got.Error(), tt.want)
			}
		})
	}
}
