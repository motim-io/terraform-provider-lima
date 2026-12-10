package provider_test

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/motim/terraform-provider-lima/internal/helpers"
	limaProvider "github.com/motim/terraform-provider-lima/internal/provider"
)

// emptyHostServices returns a HostServices with no services wired; the
// registry tests only identify services by pointer identity.
func emptyHostServices() limaProvider.HostServices {
	return limaProvider.HostServices{
		Host:     nil,
		Instance: nil,
		Disk:     nil,
		Network:  nil,
		Snapshot: nil,
	}
}

func TestClientForHostLocal(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	svc := newFakeInstanceService()
	client := &limaProvider.Client{
		DefaultTimeout: 0,
		NamePrefix:     "",
		Local:          limaProvider.HostServices{Host: nil, Instance: svc, Disk: nil, Network: nil, Snapshot: nil},
		Remotes:        map[string]limaProvider.HostServices{},
	}

	for _, name := range []string{"", hostNameLocal} {
		services, err := client.ForHost(name)
		if err != nil {
			t.Fatalf("ForHost(%q) error = %v", name, err)
		}

		if services.Instance != svc {
			t.Errorf("ForHost(%q) Instance = %v, want the local service", name, services.Instance)
		}
	}
}

func TestClientForHostRemote(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	remote := newFakeInstanceService()
	client := &limaProvider.Client{
		DefaultTimeout: 0,
		NamePrefix:     "",
		Local:          emptyHostServices(),
		Remotes: map[string]limaProvider.HostServices{
			hostNameCI: {Host: nil, Instance: remote, Disk: nil, Network: nil, Snapshot: nil},
		},
	}

	services, err := client.ForHost(hostNameCI)
	if err != nil {
		t.Fatalf("ForHost(%q) error = %v", hostNameCI, err)
	}

	if services.Instance != remote {
		t.Errorf("ForHost(%q) Instance = %v, want the remote service", hostNameCI, services.Instance)
	}
}

func TestClientForHostUnknown(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	client := &limaProvider.Client{
		DefaultTimeout: 0,
		NamePrefix:     "",
		Local:          emptyHostServices(),
		Remotes: map[string]limaProvider.HostServices{
			hostNameCI:  emptyHostServices(),
			hostNameWeb: emptyHostServices(),
		},
	}

	_, err := client.ForHost("nope")
	if err == nil {
		t.Fatal(`ForHost("nope") error = nil, want ErrUnknownHost`)
	}

	if !errors.Is(err, limaProvider.ErrUnknownHost) {
		t.Errorf("ForHost error = %v, want ErrUnknownHost", err)
	}

	for _, want := range []string{"nope", hostNameCI, hostNameWeb, hostNameLocal} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("ForHost error = %q, want it to contain %q", err.Error(), want)
		}
	}
}

func TestClientNames(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	client := &limaProvider.Client{
		DefaultTimeout: 0,
		NamePrefix:     "",
		Local:          emptyHostServices(),
		Remotes: map[string]limaProvider.HostServices{
			hostNameWeb: emptyHostServices(),
			hostNameCI:  emptyHostServices(),
		},
	}

	wantAll := []string{hostNameLocal, hostNameCI, hostNameWeb}
	if got := client.AllNames(); !slices.Equal(got, wantAll) {
		t.Errorf("AllNames() = %q, want %q", got, wantAll)
	}

	wantRemotes := []string{hostNameCI, hostNameWeb}
	if got := client.RemoteNames(); !slices.Equal(got, wantRemotes) {
		t.Errorf("RemoteNames() = %q, want %q", got, wantRemotes)
	}

	empty := &limaProvider.Client{
		DefaultTimeout: 0,
		NamePrefix:     "",
		Local:          emptyHostServices(),
		Remotes:        map[string]limaProvider.HostServices{},
	}

	if got := empty.AllNames(); !slices.Equal(got, []string{hostNameLocal}) {
		t.Errorf("AllNames() with no remotes = %q, want [local]", got)
	}

	if got := empty.RemoteNames(); len(got) != 0 {
		t.Errorf("RemoteNames() with no remotes = %q, want []", got)
	}
}
