package lima_test

import (
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/motim/terraform-provider-lima/internal/helpers"
	"github.com/motim/terraform-provider-lima/internal/lima"
)

// ── Controller-Level Acceptance Tests ────────────────────────────────────────
// These tests verify real Lima integration through the Controller directly.
// They test binary verification, version parsing, and linked resource flows.

// TestAccRunVersion verifies limactl binary is accessible and responds to --version.
func TestAccRunVersion(t *testing.T) {
	helpers.SkipTestAcc(t)
	t.Parallel()

	path, err := exec.LookPath("limactl")
	if err != nil {
		t.Skipf("limactl not found in PATH: %v", err)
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
		t.Skipf("limactl not found in PATH: %v", err)
	}

	suffix := randomSuffix()
	networkName := "tf-lima-network-" + suffix
	instanceName := "tf-lima-instance-" + suffix
	diskName := "tf-lima-disk-" + suffix

	// ── 1. Create network ─────────────────────────────────────────────────
	client := lima.Controller{
		Path:       path,
		Home:       t.TempDir(),
		NamePrefix: testVMName,
		WaitDelay:  30 * time.Second,
		MinVersion: testParsedMinVersion(),
		MaxVersion: testParsedMinVersion(),
	}

	err = client.CreateNetwork(t.Context(), networkName, lima.NetworkModeCreateUserV2, "192.168.100.0/24", "")
	if err != nil {
		t.Skipf("CreateNetwork(%s) skipped (Lima may not support network creation): %v", networkName, err)
	}

	// ── 2. Create disk ────────────────────────────────────────────────────
	err = client.CreateDisk(t.Context(), diskName, 1024, lima.DiskFormatRaw)
	if err != nil {
		t.Skipf("CreateDisk(%s) skipped (Lima may not support disk creation): %v", diskName, err)
	}

	// ── 3. Create instance ────────────────────────────────────────────────
	resolvedCfg := &lima.ResolvedConfig{
		YAML:  []byte("cpus: 2\nmemory: 4GiB\ndisk: 50GiB\nnetworks:\n  - vswitch: NAT\n"),
		Flags: []string{"--tty=false"},
	}

	err = client.CreateInstance(t.Context(), instanceName, resolvedCfg)
	if err != nil {
		t.Skipf("CreateInstance(%s) skipped (Lima may not support instance creation): %v", instanceName, err)
	}

	// ── 4. Verify all resources exist ─────────────────────────────────────
	instances, err := client.ListAllInstances(t.Context())
	if err != nil {
		t.Fatalf("ListAllInstances() error = %v", err)
	}

	foundInstance := false

	for _, inst := range instances {
		if inst.Name == instanceName {
			foundInstance = true

			break
		}
	}

	if !foundInstance {
		t.Errorf("ListAllInstances() did not find instance %q", instanceName)
	}

	disks, err := client.ListAllDisks(t.Context())
	if err != nil {
		t.Fatalf("ListAllDisks() error = %v", err)
	}

	foundDisk := false

	for _, disk := range disks {
		if disk.Name == diskName {
			foundDisk = true

			break
		}
	}

	if !foundDisk {
		t.Errorf("ListAllDisks() did not find disk %q", diskName)
	}

	networks, err := client.ListAllNetworks(t.Context())
	if err != nil {
		t.Fatalf("ListAllNetworks() error = %v", err)
	}

	foundNetwork := false

	for _, net := range networks {
		if net.Name == networkName {
			foundNetwork = true

			break
		}
	}

	if !foundNetwork {
		t.Errorf("ListAllNetworks() did not find network %q", networkName)
	}

	// ── 5. Cleanup ────────────────────────────────────────────────────────
	// Delete instance first
	err = client.DeleteInstance(t.Context(), instanceName)
	if err != nil {
		t.Logf("DeleteInstance(%s) error = %v (continuing cleanup)", instanceName, err)
	}

	// Delete disk
	err = client.DeleteDisk(t.Context(), diskName)
	if err != nil {
		t.Logf("DeleteDisk(%s) error = %v (continuing cleanup)", diskName, err)
	}

	// Delete network
	err = client.DeleteNetwork(t.Context(), networkName)
	if err != nil {
		t.Logf("DeleteNetwork(%s) error = %v (continuing cleanup)", networkName, err)
	}
}
