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
		Path:          path,
		Home:          t.TempDir(),
		NamePrefix:    testVMName,
		WaitDelay:     30 * time.Second,
		MinVersion:    testParsedMinVersion(),
		MaxVersion:    testParsedMinVersion(),
		Environment:   nil,
		VersionParser: testVersionFactory()}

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

	testHome := "/tmp/lima-test-" + suffix

	err = os.MkdirAll(testHome, 0o750)
	if err != nil {
		t.Fatalf("MkdirAll(%s) error = %v", testHome, err)
	}

	t.Cleanup(func() { _ = os.RemoveAll(testHome) })

	client := buildLinkedResourcesController(path)

	createLinkedResources(t, client, networkName, diskName, instanceName, suffix)

	// Verify all resources exist
	verifyInstanceExists(t, client, instanceName)
	verifyDiskExists(t, client, diskName)
	verifyNetworkExists(t, client, networkName)

	// Cleanup
	cleanupControllerResources(t, client, instanceName, diskName, networkName)
}

func buildLinkedResourcesController(path string) lima.Controller {
	return lima.Controller{
		Path:          path,
		Home:          "/tmp/lima-test-" + randomSuffix(),
		NamePrefix:    testVMName,
		WaitDelay:     30 * time.Second,
		MinVersion:    testParsedMinVersion(),
		MaxVersion:    testParsedMinVersion(),
		Environment:   nil,
		VersionParser: testVersionFactory()}
}

func createLinkedResources(t *testing.T, client lima.Controller,
	networkName, diskName, instanceName, suffix string,
) {
	t.Helper()

	err := client.CreateNetwork(t.Context(), networkName, lima.NetworkModeCreateUserV2, "192.168.100.0/24", "")
	if err != nil {
		t.Fatalf("CreateNetwork(%s) error = %v", networkName, err)
	}

	err = client.CreateDisk(t.Context(), diskName, 1024, lima.DiskFormatRaw)
	if err != nil {
		t.Fatalf("CreateDisk(%s) error = %v", diskName, err)
	}

	yamlContent := buildLinkedResourcesYAML(suffix)
	resolvedCfg := &lima.ResolvedConfig{
		YAML:          []byte(yamlContent),
		RequiredFlags: []string{"--tty=false"},
		OverrideFlags: nil,
		Hash:          ""}

	err = client.CreateInstance(t.Context(), instanceName, resolvedCfg)
	if err != nil {
		t.Fatalf("CreateInstance(%s) error = %v", instanceName, err)
	}
}

func buildLinkedResourcesYAML(suffix string) string {
	imageURL := lima.TestAlpineImageURL
	imageDigest := lima.TestAlpineImageDigest

	return "cpus: 2\n" +
		"memory: 4GiB\n" +
		"disk: 50GiB\n" +
		"networks:\n  - lima: tf-lima-network-" + suffix + "\n" +
		"images:\n  - location: " + imageURL + "\n" +
		"    arch: aarch64\n" +
		"    digest: " + imageDigest + "\n"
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
