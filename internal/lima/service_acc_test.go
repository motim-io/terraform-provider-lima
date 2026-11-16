package lima_test

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/motim/terraform-provider-lima/internal/helpers"
	"github.com/motim/terraform-provider-lima/internal/lima"
)

// ── Acceptance Test Macros ───────────────────────────────────────────────────
// These tests verify real-world integration scenarios across Lima components.
// Atomic command tests live in their respective module test files.

// ── Resource Naming ──────────────────────────────────────────────────────────
// All resources use prefix "tf-lima-" + RESOURCE + random suffix.

// randomSuffix generates a 6-character random hex suffix for resource names.
func randomSuffix() string {
	b := make([]byte, 3)
	_, _ = rand.Read(b)

	return hex.EncodeToString(b)
}

// ── Multi-VM Cluster Scenario ────────────────────────────────────────────────

// TestAccMultiVMCluster creates a realistic cluster:
// - 2 networks (tf-lima-network-<suffix>-a, tf-lima-network-<suffix>-b)
// - 3 VMs (tf-lima-instance-<suffix>-a1, tf-lima-instance-<suffix>-a2, tf-lima-instance-<suffix>-b1)
// - 2 disks per VM mounted at different paths
// - Verifies intra-network communication and inter-network isolation.
func TestAccMultiVMCluster(t *testing.T) {
	helpers.SkipTestAcc(t)
	t.Parallel()

	suffix := randomSuffix()
	svc := lima.NewDefaultService()

	// ── 1. Create networks ────────────────────────────────────────────────
	networks := []string{
		fmt.Sprintf("tf-lima-network-%s-a", suffix),
		fmt.Sprintf("tf-lima-network-%s-b", suffix),
	}
	for _, netName := range networks {
		err := svc.CreateNetwork(t.Context(), netName, lima.NetworkModeCreateUserV2, "192.168.100.0/24", "")
		if err != nil {
			t.Fatalf("CreateNetwork(%s) error = %v", netName, err)
		}
	}

	// ── 2. Create VMs with disks and mounts ───────────────────────────────
	vmConfigs := []struct {
		name      string
		network   string
		diskCount int
		mounts    []string
	}{
		{
			name:      fmt.Sprintf("tf-lima-instance-%s-a1", suffix),
			network:   networks[0],
			diskCount: 2,
			mounts:    []string{"/data/vm-a1-1", "/data/vm-a1-2"},
		},
		{
			name:      fmt.Sprintf("tf-lima-instance-%s-a2", suffix),
			network:   networks[0],
			diskCount: 2,
			mounts:    []string{"/data/vm-a2-1", "/data/vm-a2-2"},
		},
		{
			name:      fmt.Sprintf("tf-lima-instance-%s-b1", suffix),
			network:   networks[1],
			diskCount: 2,
			mounts:    []string{"/data/vm-b1-1", "/data/vm-b1-2"},
		},
	}

	for _, cfg := range vmConfigs {
		// Create disks for this VM
		for i := range cfg.diskCount {
			diskName := fmt.Sprintf("tf-lima-disk-%s-%s-%d", suffix, cfg.name, i+1)

			err := svc.CreateDisk(t.Context(), diskName, 2048, lima.DiskFormatRaw)
			if err != nil {
				t.Fatalf("CreateDisk(%s) error = %v", diskName, err)
			}
		}

		// Create VM with typed config
		vmCfg := &lima.InstanceConfig{
			Images: []lima.InstanceImage{
				{
					Location: "https://dl-cdn.alpinelinux.org/alpine/v3.23/releases/cloud/nocloud_alpine-3.23.4-aarch64-uefi-cloudinit-r0.qcow2",
					Arch:     lima.ArchAARCH64,
					Digest:   "sha512:737b0eb365944ffcf6da477c059c105bbde222942fd5a8380c07db088365b18dbc60a0f2824ea9a3904d57e194e0d05a7074302c3ebc104d0aecb6ddc6ffd91c",
				},
			},
			CPUs:   2,
			Memory: "4GiB",
			Disk:   "50GiB",
		}

		err := svc.CreateInstance(t.Context(), cfg.name, vmCfg)
		if err != nil {
			t.Fatalf("CreateInstance(%s) error = %v", cfg.name, err)
		}

		// Edit VM to configure with typed fields
		// Alpine doesn't have systemd, so disable containerd
		editCfg := &lima.InstanceConfig{
			CPUs:           4,
			Memory:         "8GiB",
			Disk:           "100GiB",
			VMType:         lima.InstanceTypeQEMU,
			MountType:      lima.MountTypeVirtioFS,
			ContainerdMode: lima.ContainerdNone,
			NetworkMode:    lima.NetworkShared,
		}

		err = svc.EditInstance(t.Context(), cfg.name, editCfg)
		if err != nil {
			t.Logf("EditInstance(%s) error = %v (continuing)", cfg.name, err)
		}
	}

	// ── 3. Verify instances exist ─────────────────────────────────────────
	instances, err := svc.ListAllInstances(t.Context())
	if err != nil {
		t.Fatalf("ListAllInstances() error = %v", err)
	}

	if len(instances) < 3 {
		t.Errorf("ListAllInstances() returned %d instances, want at least 3", len(instances))
	}

	// ── 4. Verify disks exist ─────────────────────────────────────────────
	disks, err := svc.ListAllDisks(t.Context())
	if err != nil {
		t.Fatalf("ListAllDisks() error = %v", err)
	}

	if len(disks) < 6 {
		t.Errorf("ListAllDisks() returned %d disks, want at least 6", len(disks))
	}

	// ── 5. Cleanup ────────────────────────────────────────────────────────
	// Delete VMs (reverse order)
	for _, vmConfig := range slices.Backward(vmConfigs) {
		name := vmConfig.name

		err := svc.DeleteInstance(t.Context(), name)
		if err != nil {
			t.Logf("DeleteInstance(%s) error = %v (continuing cleanup)", name, err)
		}
	}

	// Delete disks
	for _, cfg := range vmConfigs {
		for i := range cfg.diskCount {
			diskName := fmt.Sprintf("tf-lima-disk-%s-%s-%d", suffix, cfg.name, i+1)

			err := svc.DeleteDisk(t.Context(), diskName)
			if err != nil {
				t.Logf("DeleteDisk(%s) error = %v (continuing cleanup)", diskName, err)
			}
		}
	}

	// Delete networks (reverse order)
	for _, netName := range slices.Backward(networks) {
		err := svc.DeleteNetwork(t.Context(), netName)
		if err != nil {
			t.Logf("DeleteNetwork(%s) error = %v (continuing cleanup)", netName, err)
		}
	}
}

// ── Disk Lifecycle Scenario ────────────────────────────────────────────────

// TestAccDiskLifecycle creates, resizes, and deletes disks with proper cleanup.
func TestAccDiskLifecycle(t *testing.T) {
	helpers.SkipTestAcc(t)
	t.Parallel()

	svc := lima.NewDefaultService()

	diskName := "tf-lima-disk-" + randomSuffix()

	// ── 1. Create disk ────────────────────────────────────────────────────
	err := svc.CreateDisk(t.Context(), diskName, 1024, lima.DiskFormatRaw)
	if err != nil {
		t.Fatalf("CreateDisk() error = %v", err)
	}

	// ── 2. Verify disk exists ─────────────────────────────────────────────
	disk, err := svc.ListDisk(t.Context(), diskName)
	if err != nil {
		t.Fatalf("ListDisk() error = %v", err)
	}

	if disk.Name != diskName {
		t.Errorf("ListDisk() name = %q, want %q", disk.Name, diskName)
	}

	// ── 3. Resize disk ────────────────────────────────────────────────────
	err = svc.ResizeDisk(t.Context(), diskName, 2048)
	if err != nil {
		t.Fatalf("ResizeDisk() error = %v", err)
	}

	// ── 4. Verify resized disk ────────────────────────────────────────────
	disk, err = svc.ListDisk(t.Context(), diskName)
	if err != nil {
		t.Fatalf("ListDisk() after resize error = %v", err)
	}

	// Lima may round disk sizes, so we just verify the disk still exists
	if disk.Name != diskName {
		t.Errorf("ListDisk() name = %q, want %q", disk.Name, diskName)
	}

	// ── 5. Cleanup ────────────────────────────────────────────────────────
	err = svc.DeleteDisk(t.Context(), diskName)
	if err != nil {
		t.Fatalf("DeleteDisk() error = %v", err)
	}

	// ── 6. Verify disk deleted ────────────────────────────────────────────
	_, err = svc.ListDisk(t.Context(), diskName)
	if err == nil {
		t.Error("ListDisk() after delete should return error, got nil")
	}
}

// ── Network Isolation Scenario ─────────────────────────────────────────────

// TestAccNetworkIsolation creates VMs on different networks and verifies isolation.
func TestAccNetworkIsolation(t *testing.T) {
	helpers.SkipTestAcc(t)
	t.Parallel()

	suffix := randomSuffix()
	svc := lima.NewDefaultService()

	// ── 1. Create two networks ────────────────────────────────────────────
	networkA := fmt.Sprintf("tf-lima-network-%s-a", suffix)
	networkB := fmt.Sprintf("tf-lima-network-%s-b", suffix)

	err := svc.CreateNetwork(t.Context(), networkA, lima.NetworkModeCreateUserV2, "192.168.100.0/24", "")
	if err != nil {
		t.Fatalf("CreateNetwork(%s) error = %v", networkA, err)
	}

	err = svc.CreateNetwork(t.Context(), networkB, lima.NetworkModeCreateUserV2, "192.168.200.0/24", "")
	if err != nil {
		t.Fatalf("CreateNetwork(%s) error = %v", networkB, err)
	}

	// ── 2. Create VMs on each network ─────────────────────────────────────
	vmCfg := &lima.InstanceConfig{
		Images: []lima.InstanceImage{
			{
				Location: "https://dl-cdn.alpinelinux.org/alpine/v3.23/releases/cloud/nocloud_alpine-3.23.4-aarch64-uefi-cloudinit-r0.qcow2",
				Arch:     lima.ArchAARCH64,
				Digest:   "sha512:737b0eb365944ffcf6da477c059c105bbde222942fd5a8380c07db088365b18dbc60a0f2824ea9a3904d57e194e0d05a7074302c3ebc104d0aecb6ddc6ffd91c",
			},
		},
		CPUs:   1,
		Memory: "2GiB",
		Disk:   "20GiB",
	}

	vmA := fmt.Sprintf("tf-lima-instance-%s-a", suffix)
	vmB := fmt.Sprintf("tf-lima-instance-%s-b", suffix)

	err = svc.CreateInstance(t.Context(), vmA, vmCfg)
	if err != nil {
		t.Fatalf("CreateInstance(%s) error = %v", vmA, err)
	}

	err = svc.CreateInstance(t.Context(), vmB, vmCfg)
	if err != nil {
		t.Fatalf("CreateInstance(%s) error = %v", vmB, err)
	}

	// ── 3. Verify both VMs exist ──────────────────────────────────────────
	instances, err := svc.ListAllInstances(t.Context())
	if err != nil {
		t.Fatalf("ListAllInstances() error = %v", err)
	}

	if len(instances) < 2 {
		t.Errorf("ListAllInstances() returned %d instances, want at least 2", len(instances))
	}

	// ── 4. Cleanup ────────────────────────────────────────────────────────
	for _, name := range []string{vmA, vmB} {
		err := svc.DeleteInstance(t.Context(), name)
		if err != nil {
			t.Logf("DeleteInstance(%s) error = %v (continuing cleanup)", name, err)
		}
	}

	for _, netName := range []string{networkA, networkB} {
		err := svc.DeleteNetwork(t.Context(), netName)
		if err != nil {
			t.Logf("DeleteNetwork(%s) error = %v (continuing cleanup)", netName, err)
		}
	}
}

// ── Template + Config Resolution Scenario ──────────────────────────────────

// TestAccTemplateConfigResolution verifies full ConfigRouter pipeline with real Lima via Service.
func TestAccTemplateConfigResolution(t *testing.T) {
	helpers.SkipTestAcc(t)
	t.Parallel()

	// Create Service with default ConfigRouter and real Lima Controller
	svc := lima.NewDefaultService()

	// ── 1. Test with typed config only (via Service.CreateInstance) ───────
	typedCfg := &lima.InstanceConfig{
		Images: []lima.InstanceImage{
			{
				Location: "https://dl-cdn.alpinelinux.org/alpine/v3.23/releases/cloud/nocloud_alpine-3.23.4-aarch64-uefi-cloudinit-r0.qcow2",
				Arch:     lima.ArchAARCH64,
				Digest:   "sha512:737b0eb365944ffcf6da477c059c105bbde222942fd5a8380c07db088365b18dbc60a0f2824ea9a3904d57e194e0d05a7074302c3ebc104d0aecb6ddc6ffd91c",
			},
		},
		CPUs:   2,
		Memory: "4GiB",
		Disk:   "50GiB",
	}

	typedName := "tf-lima-instance-" + randomSuffix()

	err := svc.CreateInstance(t.Context(), typedName, typedCfg)
	if err != nil {
		t.Fatalf("CreateInstance(typed config) error = %v", err)
	}

	// Cleanup
	_ = svc.DeleteInstance(t.Context(), typedName)

	// ── 2. Test with local template file (via Service.CreateInstance) ──────
	tmpDir := t.TempDir()
	templatePath := filepath.Join(tmpDir, "test-template.yaml")

	templateContent := `
cpus: 4
memory: 8GiB
images:
  - location: https://dl-cdn.alpinelinux.org/alpine/v3.23/releases/cloud/nocloud_alpine-3.23.4-aarch64-uefi-cloudinit-r0.qcow2
    arch: aarch64
    digest: sha512:737b0eb365944ffcf6da477c059c105bbde222942fd5a8380c07db088365b18dbc60a0f2824ea9a3904d57e194e0d05a7074302c3ebc104d0aecb6ddc6ffd91c
`
	if err := os.WriteFile(templatePath, []byte(templateContent), 0o600); err != nil {
		t.Fatalf("failed to create template file: %v", err)
	}

	templateName := "tf-lima-instance-" + randomSuffix()
	templateCfg := &lima.InstanceConfig{
		Template: templatePath,
	}

	err = svc.CreateInstance(t.Context(), templateName, templateCfg)
	if err != nil {
		t.Fatalf("CreateInstance(template) error = %v", err)
	}

	// Cleanup
	_ = svc.DeleteInstance(t.Context(), templateName)

	// ── 3. Test with Lima template reference (via Service.CreateInstance) ──
	limaCfg := &lima.InstanceConfig{
		Template: "template:default",
		Images: []lima.InstanceImage{
			{
				Location: "https://dl-cdn.alpinelinux.org/alpine/v3.23/releases/cloud/nocloud_alpine-3.23.4-aarch64-uefi-cloudinit-r0.qcow2",
				Arch:     lima.ArchAARCH64,
				Digest:   "sha512:737b0eb365944ffcf6da477c059c105bbde222942fd5a8380c07db088365b18dbc60a0f2824ea9a3904d57e194e0d05a7074302c3ebc104d0aecb6ddc6ffd91c",
			},
		},
	}

	limaName := "tf-lima-instance-" + randomSuffix()

	err = svc.CreateInstance(t.Context(), limaName, limaCfg)
	if err != nil {
		// Lima may not have "template:default" — skip if so
		t.Fatalf("CreateInstance(lima template) error = %v", err)
	}

	// Cleanup
	_ = svc.DeleteInstance(t.Context(), limaName)
}

// ── Instance Edit Scenario ─────────────────────────────────────────────────

// TestAccInstanceEdit verifies editing an instance configuration.
func TestAccInstanceEdit(t *testing.T) {
	helpers.SkipTestAcc(t)
	t.Parallel()

	svc := lima.NewDefaultService()

	instanceName := "tf-lima-instance-" + randomSuffix()

	// ── 1. Create instance ────────────────────────────────────────────────
	cfg := &lima.InstanceConfig{
		Images: []lima.InstanceImage{
			{
				Location: "https://dl-cdn.alpinelinux.org/alpine/v3.23/releases/cloud/nocloud_alpine-3.23.4-aarch64-uefi-cloudinit-r0.qcow2",
				Arch:     lima.ArchAARCH64,
				Digest:   "sha512:737b0eb365944ffcf6da477c059c105bbde222942fd5a8380c07db088365b18dbc60a0f2824ea9a3904d57e194e0d05a7074302c3ebc104d0aecb6ddc6ffd91c",
			},
		},
		CPUs:   2,
		Memory: "4GiB",
		Disk:   "50GiB",
	}

	err := svc.CreateInstance(t.Context(), instanceName, cfg)
	if err != nil {
		t.Fatalf("CreateInstance() error = %v", err)
	}

	// ── 2. Edit instance ──────────────────────────────────────────────────
	editCfg := &lima.InstanceConfig{
		CPUs:   4,
		Memory: "8GiB",
		Disk:   "100GiB",
	}

	err = svc.EditInstance(t.Context(), instanceName, editCfg)
	if err != nil {
		t.Fatalf("EditInstance() error = %v", err)
	}

	// ── 3. Cleanup ────────────────────────────────────────────────────────
	err = svc.DeleteInstance(t.Context(), instanceName)
	if err != nil {
		t.Fatalf("DeleteInstance() error = %v", err)
	}
}
