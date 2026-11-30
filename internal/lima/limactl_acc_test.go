package lima_test

import (
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/motim/terraform-provider-lima/internal/helpers"
	"github.com/motim/terraform-provider-lima/internal/lima"
)

// ── Controller-Level Acceptance Tests ──
// These tests verify real Lima integration through the Controller directly.
// They test binary verification, version parsing, and linked resource flows.

// TestAccRunVersion verifies limactl binary is accessible and responds to --version.
func TestAccRunVersion(t *testing.T) {
	helpers.SkipTestAcc(t)
	t.Parallel()

	path, err := exec.LookPath("limactl")
	if err != nil {
		t.Fatalf("limactl not found in PATH: %v", err)
	}

	client := lima.Controller{
		Path:       path,
		Home:       t.TempDir(),
		NamePrefix: testVMName,
		WaitDelay:  30 * time.Second,
		MinVersion: testParsedMinVersion(),
		MaxVersion: testParsedMinVersion(),
	}

	// Test version command
	out, err := client.Run(t.Context(), "--version")
	if err != nil {
		t.Fatalf("Run(--version) error = %v", err)
	}

	if out == "" {
		t.Fatal("Run(--version) returned empty output")
	}

	if !strings.Contains(out, "limactl") || !strings.Contains(out, "version") {
		t.Errorf("Run(--version) output = %q, want containing 'limactl' and 'version'", out)
	}
}

// TestAccControllerLinkedResources creates a VM, network, and disk linked together
// through the Controller, verifying end-to-end Lima integration.
func TestAccControllerLinkedResources(t *testing.T) {
	helpers.SkipTestAcc(t)
	t.Parallel()

	path, err := exec.LookPath("limactl")
	if err != nil {
		t.Fatalf("limactl not found in PATH: %v", err)
	}

	suffix := randomSuffix()
	networkName := "tf-lima-network-" + suffix
	instanceName := "tf-lima-instance-" + suffix
	diskName := "tf-lima-disk-" + suffix

	// Lima creates UNIX sockets at <home>/<instance>/ssh.sock.<pid>
	// UNIX_PATH_MAX=104, so we need a short home path.
	// t.TempDir() creates paths ~70 chars — too long. Use /tmp/lima-test-<suffix>.
	testHome := "/tmp/lima-test-" + suffix

	err = os.MkdirAll(testHome, 0o750)
	if err != nil {
		t.Fatalf("MkdirAll(%s) error = %v", testHome, err)
	}

	t.Cleanup(func() { _ = os.RemoveAll(testHome) })

	client := lima.Controller{
		Path:       path,
		Home:       testHome,
		NamePrefix: testVMName,
		WaitDelay:  30 * time.Second,
		MinVersion: testParsedMinVersion(),
		MaxVersion: testParsedMinVersion(),
	}

	err = client.CreateNetwork(t.Context(), networkName, lima.NetworkModeCreateUserV2, "192.168.100.0/24", "")
	if err != nil {
		t.Fatalf("CreateNetwork(%s) error = %v", networkName, err)
	}

	err = client.CreateDisk(t.Context(), diskName, 1024, lima.DiskFormatRaw)
	if err != nil {
		t.Fatalf("CreateDisk(%s) error = %v", diskName, err)
	}

	// Create instance with inline YAML config
	yamlContent := "cpus: 2\n" +
		"memory: 4GiB\n" +
		"disk: 50GiB\n" +
		"networks:\n  - lima: tf-lima-network-" + suffix + "\n" +
		"images:\n  - location: https://dl-cdn.alpinelinux.org/alpine/v3.23/releases/cloud/" +
		"nocloud_alpine-3.23.4-aarch64-uefi-cloudinit-r0.qcow2\n" +
		"    arch: aarch64\n" +
		"    digest: sha512:737b0eb365944ffcf6da477c059c105bbde222942fd5a8380c07db088365b18dbc60a0f2824ea9a3904d57e194e0d05a7074302c3ebc104d0aecb6ddc6ffd91c\n"
	resolvedCfg := &lima.ResolvedConfig{
		YAML:          []byte(yamlContent),
		RequiredFlags: []string{"--tty=false"},
	}

	err = client.CreateInstance(t.Context(), instanceName, resolvedCfg)
	if err != nil {
		t.Fatalf("CreateInstance(%s) error = %v", instanceName, err)
	}

	// Verify all resources exist
	verifyInstanceExists(t, client, instanceName)
	verifyDiskExists(t, client, diskName)
	verifyNetworkExists(t, client, networkName)

	// Cleanup
	cleanupControllerResources(t, client, instanceName, diskName, networkName)
}

// verifyInstanceExists checks that an instance exists by name.
func verifyInstanceExists(t *testing.T, client lima.Controller, name string) {
	t.Helper()

	instances, err := client.ListAllInstances(t.Context())
	if err != nil {
		t.Fatalf("ListAllInstances() error = %v", err)
	}

	for _, inst := range instances {
		if inst.Name == name {
			return
		}
	}

	t.Errorf("ListAllInstances() did not find instance %q", name)
}

// verifyDiskExists checks that a disk exists by name.
func verifyDiskExists(t *testing.T, client lima.Controller, name string) {
	t.Helper()

	disks, err := client.ListAllDisks(t.Context())
	if err != nil {
		t.Fatalf("ListAllDisks() error = %v", err)
	}

	for _, disk := range disks {
		if disk.Name == name {
			return
		}
	}

	t.Errorf("ListAllDisks() did not find disk %q", name)
}

// verifyNetworkExists checks that a network exists by name.
func verifyNetworkExists(t *testing.T, client lima.Controller, name string) {
	t.Helper()

	networks, err := client.ListAllNetworks(t.Context())
	if err != nil {
		t.Fatalf("ListAllNetworks() error = %v", err)
	}

	for _, net := range networks {
		if net.Name == name {
			return
		}
	}

	t.Errorf("ListAllNetworks() did not find network %q", name)
}

// cleanupControllerResources deletes instance, disk, and network resources.
func cleanupControllerResources(t *testing.T, client lima.Controller, instance, disk, network string) {
	t.Helper()

	var err error

	err = client.DeleteInstance(t.Context(), instance)
	if err != nil {
		t.Logf("DeleteInstance(%s) error = %v (continuing cleanup)", instance, err)
	}

	err = client.DeleteDisk(t.Context(), disk)
	if err != nil {
		t.Logf("DeleteDisk(%s) error = %v (continuing cleanup)", disk, err)
	}

	err = client.DeleteNetwork(t.Context(), network)
	if err != nil {
		t.Logf("DeleteNetwork(%s) error = %v (continuing cleanup)", network, err)
	}
}
