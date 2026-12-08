package lima_test

import (
	"context"
	"os/exec"
	"slices"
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
		Home:          accHome(t),
		NamePrefix:    testVMName,
		WaitDelay:     30 * time.Second,
		MinVersion:    testParsedMinVersion(),
		MaxVersion:    testParsedMinVersion(),
		Environment:   nil,
		VersionParser: testVersionFactory(),
		Transport:     nil,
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

	// Private per-test home: nothing is stored in the real ~/.lima.
	client := buildLinkedResourcesController(path, accHome(t))

	// Register cleanups in LIFO reverse order: instances are deleted first,
	// then disks, then networks. Registration happens before the creates so a
	// failure mid-test still deletes whatever was created.
	registerControllerNetworkCleanup(t, client, &networkName)
	registerControllerDiskCleanup(t, client, &diskName)
	registerControllerInstanceCleanup(t, client, &instanceName)

	err = client.CreateNetwork(t.Context(), networkName, lima.NetworkModeCreateUserV2, "192.168.100.0/24", "")
	if err != nil {
		t.Fatalf("CreateNetwork(%s) error = %v", networkName, err)
	}

	err = client.CreateDisk(t.Context(), diskName, 1024, lima.DiskFormatRaw)
	if err != nil {
		t.Fatalf("CreateDisk(%s) error = %v", diskName, err)
	}

	yamlContent := buildLinkedResourcesYAML(suffix)
	resolvedCfg := &lima.ResolvedConfig{
		YAML:           []byte(yamlContent),
		RequiredFlags:  []string{"--tty=false"},
		OverrideFlags:  nil,
		SetExpressions: nil,
		Hash:           ""}

	err = client.CreateInstance(t.Context(), instanceName, resolvedCfg)
	if err != nil {
		t.Fatalf("CreateInstance(%s) error = %v", instanceName, err)
	}

	// Verify all resources exist
	verifyInstanceExists(t, client, instanceName)
	verifyDiskExists(t, client, diskName)
	verifyNetworkExists(t, client, networkName)
}

func buildLinkedResourcesController(path, home string) lima.Controller {
	return lima.Controller{
		Path:          path,
		Home:          home,
		NamePrefix:    testVMName,
		WaitDelay:     30 * time.Second,
		MinVersion:    testParsedMinVersion(),
		MaxVersion:    testParsedMinVersion(),
		Environment:   nil,
		VersionParser: testVersionFactory(),
		Transport:     nil,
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

// registerControllerInstanceCleanup registers a cleanup that deletes the
// instance named *name through the Controller. The cleanup is a no-op when
// the instance is already gone and reports real delete failures via t.Errorf.
func registerControllerInstanceCleanup(t *testing.T, client lima.Controller, name *string) {
	t.Helper()

	t.Cleanup(func() {
		resourceName := *name
		if resourceName == "" {
			return
		}

		ctx, cancel := context.WithTimeout(context.Background(), cleanupTimeout)
		defer cancel()

		instances, err := client.ListAllInstances(ctx)
		if err != nil {
			t.Errorf("cleanup: ListAllInstances() error = %v", err)

			return
		}

		if !slices.ContainsFunc(instances, func(instance lima.Instance) bool {
			return instance.Name == resourceName
		}) {
			return
		}

		err = client.DeleteInstance(ctx, resourceName)
		if err != nil {
			t.Errorf("cleanup: DeleteInstance(%s) error = %v", resourceName, err)
		}
	})
}

// registerControllerDiskCleanup registers a cleanup that deletes the disk
// named *name through the Controller. The cleanup is a no-op when the disk is
// already gone and reports real delete failures via t.Errorf.
func registerControllerDiskCleanup(t *testing.T, client lima.Controller, name *string) {
	t.Helper()

	t.Cleanup(func() {
		resourceName := *name
		if resourceName == "" {
			return
		}

		ctx, cancel := context.WithTimeout(context.Background(), cleanupTimeout)
		defer cancel()

		disks, err := client.ListAllDisks(ctx)
		if err != nil {
			t.Errorf("cleanup: ListAllDisks() error = %v", err)

			return
		}

		if !slices.ContainsFunc(disks, func(disk lima.Disk) bool {
			return disk.Name == resourceName
		}) {
			return
		}

		err = client.DeleteDisk(ctx, resourceName)
		if err != nil {
			t.Errorf("cleanup: DeleteDisk(%s) error = %v", resourceName, err)
		}
	})
}

// registerControllerNetworkCleanup registers a cleanup that deletes the
// network named *name through the Controller. The cleanup is a no-op when
// the network is already gone and reports real delete failures via t.Errorf.
func registerControllerNetworkCleanup(t *testing.T, client lima.Controller, name *string) {
	t.Helper()

	t.Cleanup(func() {
		resourceName := *name
		if resourceName == "" {
			return
		}

		ctx, cancel := context.WithTimeout(context.Background(), cleanupTimeout)
		defer cancel()

		networks, err := client.ListAllNetworks(ctx)
		if err != nil {
			t.Errorf("cleanup: ListAllNetworks() error = %v", err)

			return
		}

		if !slices.ContainsFunc(networks, func(network lima.Network) bool {
			return network.Name == resourceName
		}) {
			return
		}

		err = client.DeleteNetwork(ctx, resourceName)
		if err != nil {
			t.Errorf("cleanup: DeleteNetwork(%s) error = %v", resourceName, err)
		}
	})
}
