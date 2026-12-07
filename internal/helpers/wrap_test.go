package helpers_test

import (
	"errors"
	"testing"

	"github.com/motim/terraform-provider-lima/internal/helpers"
	"github.com/motim/terraform-provider-lima/internal/lima"
)

var errOriginal = errors.New("original")

func TestWrap(t *testing.T) {
	helpers.SkipTestUnit(t)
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
			msg:  lima.TestName,
			want: "",
		},
		{
			name: "wrapped error",
			err:  errOriginal,
			msg:  "context",
			want: "context: original",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			got := helpers.Wrap(test.err, test.msg)
			if test.want == "" {
				if got != nil {
					t.Errorf("Wrap() = %v, want nil", got)
				}

				return
			}

			if got == nil {
				t.Error("Wrap() returned nil, want error")
			}

			if got.Error() != test.want {
				t.Errorf("Wrap() = %q, want %q", got.Error(), test.want)
			}
		})
	}
}
