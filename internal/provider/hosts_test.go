package provider_test

import (
	"errors"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/motim/terraform-provider-lima/internal/helpers"
	limaProvider "github.com/motim/terraform-provider-lima/internal/provider"
)

// hostConfigModelFor builds a fully-populated host config model for the
// validateHost tests (exhaustruct requires every field).
func hostConfigModelFor(target string) limaProvider.HostConfigModel {
	return limaProvider.HostConfigModel{
		Host:         types.StringValue(target),
		User:         types.StringValue(""),
		Port:         types.Int64Value(0),
		IdentityFile: types.StringValue(""),
		LimactlPath:  types.StringValue(""),
		LimaHome:     types.StringValue(""),
	}
}

// hostNameCase is one host-name validation scenario.
type hostNameCase struct {
	name    string
	host    string
	wantErr bool
}

// TestValidateHostWhitespace pins the F36 stricter host-name validation:
// whitespace and ':' carry special meaning in SSH targets and <host>/<name>
// resource IDs, so a host name containing either must be rejected, while an
// ordinary name is accepted.
func TestValidateHostWhitespace(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	hostCases := []hostNameCase{
		{name: "space rejected", host: "my host", wantErr: true},
		{name: "colon rejected", host: "my:host", wantErr: true},
		{name: "tab rejected", host: "my\thost", wantErr: true},
		{name: "valid accepted", host: "web", wantErr: false},
	}

	for _, hostCase := range hostCases {
		t.Run(hostCase.name, func(t *testing.T) {
			t.Parallel()

			_, err := limaProvider.ValidateHost(hostCase.host, hostConfigModelFor("x.example.com"))

			if hostCase.wantErr && !errors.Is(err, limaProvider.ErrInvalidHostName) {
				t.Errorf("ValidateHost(%q) error = %v, want ErrInvalidHostName", hostCase.host, err)
			}

			if !hostCase.wantErr && err != nil {
				t.Errorf("ValidateHost(%q) error = %v, want nil", hostCase.host, err)
			}
		})
	}
}
