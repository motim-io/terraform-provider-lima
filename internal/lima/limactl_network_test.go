package lima_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/motim/terraform-provider-lima/internal/helpers"
	"github.com/motim/terraform-provider-lima/internal/lima"
)

// ── CreateNetwork ────────────────────────────────────────────────────────────

func TestCreateNetwork(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	fakeLimactl := helpers.CreateFakeCommand(t, tmpDir, "limactl", map[string]string{
		testNetSubcommand: testNetOutputCreated,
	})

	client := newTestController(t, fakeLimactl)

	err := client.CreateNetwork(t.Context(), "mynet", lima.NetworkModeCreateUserV2, "", "")
	if err != nil {
		t.Fatalf("CreateNetwork() error = %v", err)
	}
}

func TestCreateNetwork_WithMode(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	fakeLimactl := helpers.CreateFakeCommand(t, tmpDir, "limactl", map[string]string{
		testNetSubcommand: testNetOutputCreated,
	})

	client := newTestController(t, fakeLimactl)

	err := client.CreateNetwork(t.Context(), "mynet", lima.NetworkModeCreateShared, "", "")
	if err != nil {
		t.Fatalf("CreateNetwork() error = %v", err)
	}
}

func TestCreateNetwork_WithBridge(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	fakeLimactl := helpers.CreateFakeCommand(t, tmpDir, "limactl", map[string]string{
		testNetSubcommand: testNetOutputCreated,
	})

	client := newTestController(t, fakeLimactl)

	err := client.CreateNetwork(t.Context(), "mynet", lima.NetworkModeCreateBridged, "192.168.1.1", "eth0")
	if err != nil {
		t.Fatalf("CreateNetwork() error = %v", err)
	}
}

func TestCreateNetwork_Empty(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	fakeLimactl := helpers.CreateFakeCommand(t, tmpDir, "limactl", map[string]string{
		testNetSubcommand: testNetOutputCreated,
	})

	client := newTestController(t, fakeLimactl)

	err := client.CreateNetwork(t.Context(), "mynet", "", "", "")
	if err != nil {
		t.Fatalf("CreateNetwork() error = %v", err)
	}
}

// TestCreateNetwork_CollisionSentinel verifies CreateNetwork wraps the
// limactl name collision with ErrNetworkExists so consumers match it via
// errors.Is, keeps the underlying CommandError matchable through the dual-%w
// wrap, and leaves unrelated failures unwrapped.
func TestCreateNetwork_CollisionSentinel(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	t.Run("collision wraps ErrNetworkExists", func(t *testing.T) {
		t.Parallel()

		tmpDir := t.TempDir()
		fake := helpers.CreateFakeScriptCommand(t, tmpDir, "limactl",
			"echo 'time=\"2026-12-09T10:00:00Z\" level=fatal msg=\"network `n` already exists\"' >&2\nexit 1\n")

		client := newTestController(t, fake)

		err := client.CreateNetwork(t.Context(), "n", lima.NetworkModeCreateUserV2, "", "")
		if err == nil {
			t.Fatal("CreateNetwork() expected error, got nil")
		}

		if !errors.Is(err, lima.ErrNetworkExists) {
			t.Errorf("CreateNetwork() error = %v, want ErrNetworkExists", err)
		}

		if _, ok := errors.AsType[*lima.CommandError](err); !ok {
			t.Errorf("CreateNetwork() error = %v, want the underlying CommandError still matchable", err)
		}
	})

	t.Run("unrelated failure stays unwrapped", func(t *testing.T) {
		t.Parallel()

		tmpDir := t.TempDir()
		fake := helpers.CreateFailingCommand(t, tmpDir, "limactl")

		client := newTestController(t, fake)

		err := client.CreateNetwork(t.Context(), "n", lima.NetworkModeCreateUserV2, "", "")
		if err == nil {
			t.Fatal("CreateNetwork() expected error, got nil")
		}

		if errors.Is(err, lima.ErrNetworkExists) {
			t.Errorf("CreateNetwork() error = %v, want no ErrNetworkExists", err)
		}
	})
}

// ── DeleteNetwork ────────────────────────────────────────────────────────────

func TestDeleteNetwork(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	fakeLimactl := helpers.CreateFakeCommand(t, tmpDir, "limactl", map[string]string{
		testNetSubcommand: "network deleted",
	})

	client := newTestController(t, fakeLimactl)

	err := client.DeleteNetwork(t.Context(), "mynet")
	if err != nil {
		t.Fatalf("DeleteNetwork() error = %v", err)
	}
}

// ── ListAllNetworks ──────────────────────────────────────────────────────────

func TestListAllNetworks(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	networkListJSON := `{"name":"lima:shared","mode":"shared","gateway":"","netmask":"","interface":"utun1"}
{"name":"mynet","mode":"user-v2","gateway":"192.168.1.1","netmask":"","interface":"eth0"}`

	fakeLimactl := helpers.CreateFakeCommand(t, tmpDir, "limactl", map[string]string{
		testNetListJSONKey: networkListJSON,
	})

	client := newTestController(t, fakeLimactl)

	networks, err := client.ListAllNetworks(t.Context())
	if err != nil {
		t.Fatalf("ListAllNetworks() error = %v", err)
	}

	if len(networks) != 2 {
		t.Fatalf("ListAllNetworks() returned %d networks, want 2", len(networks))
	}

	if networks[0].Name != "lima:shared" {
		t.Errorf("networks[0].Name = %q, want %q", networks[0].Name, "lima:shared")
	}

	if networks[1].Mode != lima.NetworkModeCreateUserV2 {
		t.Errorf("networks[1].Mode = %q, want %q", networks[1].Mode, lima.NetworkModeCreateUserV2)
	}
}

func TestListAllNetworks_Empty(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	fakeLimactl := helpers.CreateFakeCommand(t, tmpDir, "limactl", map[string]string{
		testNetListJSONKey: "",
	})

	client := newTestController(t, fakeLimactl)

	networks, err := client.ListAllNetworks(t.Context())
	if err != nil {
		t.Fatalf("ListAllNetworks() error = %v", err)
	}

	if len(networks) != 0 {
		t.Errorf("ListAllNetworks() returned %d networks, want 0", len(networks))
	}
}

func TestListAllNetworks_InvalidJSON(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	fakeLimactl := helpers.CreateFakeCommand(t, tmpDir, "limactl", map[string]string{
		testNetListJSONKey: testInvalidJSON,
	})

	client := newTestController(t, fakeLimactl)

	_, err := client.ListAllNetworks(t.Context())
	if err == nil {
		t.Fatal("ListAllNetworks() expected error for invalid JSON, got nil")
	}

	if !strings.Contains(err.Error(), "parse Limactl network list output") {
		t.Errorf("ListAllNetworks() error = %v, want error containing 'parse Limactl network list output'", err)
	}
}

// ── ListNetwork ──────────────────────────────────────────────────────────────

func TestListNetwork(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	networkListJSON := `{"name":"target-net","mode":"user-v2","gateway":"","netmask":"","interface":""}
{"name":"other-net","mode":"shared","gateway":"","netmask":"","interface":"utun1"}`

	fakeLimactl := helpers.CreateFakeCommand(t, tmpDir, "limactl", map[string]string{
		testNetListJSONKey: networkListJSON,
	})

	client := newTestController(t, fakeLimactl)

	net, err := client.ListNetwork(t.Context(), "target-net")
	if err != nil {
		t.Fatalf("ListNetwork() error = %v", err)
	}

	if net.Name != "target-net" {
		t.Errorf("ListNetwork() name = %q, want %q", net.Name, "target-net")
	}
}

func TestListNetwork_NotFound(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	networkListJSON := `{"name":"other-net","mode":"shared","gateway":"","netmask":"","interface":"utun1"}`

	fakeLimactl := helpers.CreateFakeCommand(t, tmpDir, "limactl", map[string]string{
		testNetListJSONKey: networkListJSON,
	})

	client := newTestController(t, fakeLimactl)

	_, err := client.ListNetwork(t.Context(), "nonexistent-net")
	if err == nil {
		t.Fatal("ListNetwork() expected error for nonexistent network, got nil")
	}

	if !errors.Is(err, lima.ErrNetworkNotFound) {
		t.Errorf("ListNetwork() error = %v, want ErrNetworkNotFound", err)
	}
}

// ── ListAllNetworks Error ────────────────────────────────────────────────────

func TestListAllNetworks_Error(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	fakeLimactl := helpers.CreateFailingCommand(t, tmpDir, "limactl")

	client := newTestController(t, fakeLimactl)

	_, err := client.ListAllNetworks(t.Context())
	if err == nil {
		t.Fatal("ListAllNetworks() expected error for failing limactl, got nil")
	}
}

// ── ListNetwork Error ────────────────────────────────────────────────────────

func TestListNetwork_Error(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	fakeLimactl := helpers.CreateFailingCommand(t, tmpDir, "limactl")

	client := newTestController(t, fakeLimactl)

	_, err := client.ListNetwork(t.Context(), "any-net")
	if err == nil {
		t.Fatal("ListNetwork() expected error for failing limactl, got nil")
	}
}

// ── IsNetworkExists ──────────────────────────────────────────────────────────

// TestIsNetworkExists verifies the matcher covers the limactl network create
// collision refusal (cmd/limactl/network.go: network `n` already exists) and
// rejects unrelated errors.
func TestIsNetworkExists(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tests := []struct {
		name string
		err  error
		want bool
	}{
		{
			name: "ErrNetworkExists sentinel",
			err:  lima.ErrNetworkExists,
			want: true,
		},
		{
			name: "CommandError with collision",
			err: newCommandErrorWithReason([]string{testNetSubcommand, testSubCommandCreate},
				"network `n` already exists"),
			want: true,
		},
		{
			name: "CommandError with unrelated network reason",
			err: newCommandErrorWithReason([]string{testNetSubcommand, testSubCommandCreate},
				"network not found"),
			want: false,
		},
		{
			name: testErrNil,
			err:  nil,
			want: false,
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			got := lima.IsNetworkExistsFunc(testCase.err)
			if got != testCase.want {
				t.Errorf("IsNetworkExists() = %v, want %v", got, testCase.want)
			}
		})
	}
}
