package lima_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/motim/terraform-provider-lima/internal/helpers"
	"github.com/motim/terraform-provider-lima/internal/lima"
)

const (
	testNetSubcommand  = "network"
	testNetListJSONKey = "network list --json"
)

const (
	testNetOutputCreated = "network created"
	testNetInvalidJSON   = "not valid json {"
)

var (
	errTestNetExit      = errors.New("exit status 1")
	errTestNetSomething = errors.New("something else")
)

// ── CreateNetwork ────────────────────────────────────────────────────────────

func TestCreateNetwork(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	fakeLimactl := helpers.CreateFakeCommand(t, tmpDir, "limactl", map[string]string{
		testNetSubcommand: testNetOutputCreated,
	})

	client := lima.Controller{
		Path:       fakeLimactl,
		Home:       tmpDir,
		NamePrefix: testName,
		WaitDelay:  30 * time.Second,
		MinVersion: testMinVersion,
		MaxVersion: testMinVersion,
	}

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

	client := lima.Controller{
		Path:       fakeLimactl,
		Home:       tmpDir,
		NamePrefix: testName,
		WaitDelay:  30 * time.Second,
		MinVersion: testMinVersion,
		MaxVersion: testMinVersion,
	}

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

	client := lima.Controller{
		Path:       fakeLimactl,
		Home:       tmpDir,
		NamePrefix: testName,
		WaitDelay:  30 * time.Second,
		MinVersion: testMinVersion,
		MaxVersion: testMinVersion,
	}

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

	client := lima.Controller{
		Path:       fakeLimactl,
		Home:       tmpDir,
		NamePrefix: testName,
		WaitDelay:  30 * time.Second,
		MinVersion: testMinVersion,
		MaxVersion: testMinVersion,
	}

	err := client.CreateNetwork(t.Context(), "mynet", "", "", "")
	if err != nil {
		t.Fatalf("CreateNetwork() error = %v", err)
	}
}

// ── DeleteNetwork ────────────────────────────────────────────────────────────

func TestDeleteNetwork(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	fakeLimactl := helpers.CreateFakeCommand(t, tmpDir, "limactl", map[string]string{
		testNetSubcommand: "network deleted",
	})

	client := lima.Controller{
		Path:       fakeLimactl,
		Home:       tmpDir,
		NamePrefix: testName,
		WaitDelay:  30 * time.Second,
		MinVersion: testMinVersion,
		MaxVersion: testMinVersion,
	}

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

	client := lima.Controller{
		Path:       fakeLimactl,
		Home:       tmpDir,
		NamePrefix: testName,
		WaitDelay:  30 * time.Second,
		MinVersion: testMinVersion,
		MaxVersion: testMinVersion,
	}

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

	client := lima.Controller{
		Path:       fakeLimactl,
		Home:       tmpDir,
		NamePrefix: testName,
		WaitDelay:  30 * time.Second,
		MinVersion: testMinVersion,
		MaxVersion: testMinVersion,
	}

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
		testNetListJSONKey: testNetInvalidJSON,
	})

	client := lima.Controller{
		Path:       fakeLimactl,
		Home:       tmpDir,
		NamePrefix: testName,
		WaitDelay:  30 * time.Second,
		MinVersion: testMinVersion,
		MaxVersion: testMinVersion,
	}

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

	client := lima.Controller{
		Path:       fakeLimactl,
		Home:       tmpDir,
		NamePrefix: testName,
		WaitDelay:  30 * time.Second,
		MinVersion: testMinVersion,
		MaxVersion: testMinVersion,
	}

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

	client := lima.Controller{
		Path:       fakeLimactl,
		Home:       tmpDir,
		NamePrefix: testName,
		WaitDelay:  30 * time.Second,
		MinVersion: testMinVersion,
		MaxVersion: testMinVersion,
	}

	_, err := client.ListNetwork(t.Context(), "nonexistent-net")
	if err == nil {
		t.Fatal("ListNetwork() expected error for nonexistent network, got nil")
	}

	if !errors.Is(err, lima.ErrNetworkNotFound) {
		t.Errorf("ListNetwork() error = %v, want ErrNetworkNotFound", err)
	}
}

// ── IsNetworkReserved ────────────────────────────────────────────────────────

func TestIsNetworkReserved(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tests := []struct {
		name string
		err  error
		want bool
	}{
		{
			name: "ErrNetworkReserved sentinel",
			err:  lima.ErrNetworkReserved,
			want: true,
		},
		{
			name: "CommandError with conflicts",
			err: &lima.CommandError{
				Binary:   limactl,
				Stdout:   "",
				Args:     []string{testNetSubcommand, cmdCreate},
				ExitCode: 1,
				Stderr:   `time="2026-07-27T07:54:14+02:00" level=fatal msg="network conflicts with a Lima default network"`,
				Cause:    errTestNetExit,
			},
			want: true,
		},
		{
			name: "unrelated error",
			err:  errTestNetSomething,
			want: false,
		},
		{
			name: "nil error",
			err:  nil,
			want: false,
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			got := lima.IsNetworkReserved(testCase.err)
			if got != testCase.want {
				t.Errorf("IsNetworkReserved() = %v, want %v", got, testCase.want)
			}
		})
	}
}

// ── ListAllNetworks Error ────────────────────────────────────────────────────

func TestListAllNetworks_Error(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	fakeLimactl := helpers.CreateFailingCommand(t, tmpDir, "limactl")

	client := lima.Controller{
		Path:       fakeLimactl,
		Home:       tmpDir,
		NamePrefix: testName,
		WaitDelay:  30 * time.Second,
		MinVersion: testMinVersion,
		MaxVersion: testMinVersion,
	}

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

	client := lima.Controller{
		Path:       fakeLimactl,
		Home:       tmpDir,
		NamePrefix: testName,
		WaitDelay:  30 * time.Second,
		MinVersion: testMinVersion,
		MaxVersion: testMinVersion,
	}

	_, err := client.ListNetwork(t.Context(), "any-net")
	if err == nil {
		t.Fatal("ListNetwork() expected error for failing limactl, got nil")
	}
}
