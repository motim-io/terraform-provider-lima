package lima_test

import (
	"testing"

	"github.com/motim/terraform-provider-lima/internal/helpers"
	"github.com/motim/terraform-provider-lima/internal/lima"
)

func TestClient(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	// Controller satisfies Client.
	var _ lima.Client = (*lima.Controller)(nil)

	// Service satisfies Client.
	var _ lima.Client = (*lima.Service)(nil)
}
