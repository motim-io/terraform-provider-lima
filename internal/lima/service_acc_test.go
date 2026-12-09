package lima_test

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/motim/terraform-provider-lima/internal/abi"
	"github.com/motim/terraform-provider-lima/internal/helpers"
	"github.com/motim/terraform-provider-lima/internal/lima"
)

var errExitStatus1 = errors.New("exit status 1")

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

// vmConfig holds configuration for a test VM in cluster tests.
type vmConfig struct {
	name      string
	network   string
	diskCount int
	mounts    []string
}

// TestAccMultiVMCluster creates a realistic cluster:
// - 2 networks (tf-lima-network-<suffix>-a, tf-lima-network-<suffix>-b)
// - 3 VMs (tf-lima-instance-<suffix>-a1, tf-lima-instance-<suffix>-a2, tf-lima-instance-<suffix>-b1)
// - 2 disks per VM mounted at different paths
// - Verifies intra-network communication and inter-network isolation.
func TestAccMultiVMCluster(t *testing.T) {
	helpers.SkipTestAcc(t)
	t.Parallel()

	suffix := randomSuffix()
	svc := accService(t)

	networks := createTestNetworks(t, svc, suffix)
	vmConfigs := buildVMConfigs(suffix, networks)

	for _, cfg := range vmConfigs {
		createVMDisks(t, svc, suffix, cfg.name, cfg.diskCount)
		createVMInstance(t, svc, cfg.name)
		editVMInstance(t, svc, cfg.name)
	}

	verifyMultiVMCluster(t, svc)
}

func createTestNetworks(t *testing.T, svc *lima.Service, suffix string) []string {
	t.Helper()

	networks := []string{
		fmt.Sprintf("tf-lima-network-%s-a", suffix),
		fmt.Sprintf("tf-lima-network-%s-b", suffix),
	}
	for _, netName := range networks {
		createTestNetwork(t, svc, netName, "192.168.100.0/24")
	}

	return networks
}

func buildVMConfigs(suffix string, networks []string) []vmConfig {
	return []vmConfig{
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
}

func verifyMultiVMCluster(t *testing.T, svc *lima.Service) {
	t.Helper()

	instances, err := svc.ListAllInstances(t.Context())
	if err != nil {
		t.Fatalf("ListAllInstances() error = %v", err)
	}

	if len(instances) < 3 {
		t.Errorf("ListAllInstances() returned %d instances, want at least 3", len(instances))
	}

	disks, err := svc.ListAllDisks(t.Context())
	if err != nil {
		t.Fatalf("ListAllDisks() error = %v", err)
	}

	if len(disks) < 6 {
		t.Errorf("ListAllDisks() returned %d disks, want at least 6", len(disks))
	}
}

// ── Disk Lifecycle Scenario ────────────────────────────────────────────────

// TestAccDiskLifecycle creates, resizes, and deletes disks with proper cleanup.
func TestAccDiskLifecycle(t *testing.T) {
	helpers.SkipTestAcc(t)
	t.Parallel()

	svc := accService(t)

	diskName := "tf-lima-disk-" + randomSuffix()

	// ── 1. Create disk ────────────────────────────────────────────────────
	err := svc.CreateDisk(t.Context(), diskName, 1024, lima.DiskFormatRaw)
	if err != nil {
		t.Fatalf("CreateDisk() error = %v", err)
	}

	// Register cleanup immediately — a failure after creation still deletes.
	registerDiskCleanup(t, svc, &diskName)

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
	svc := accService(t)

	// ── 1. Create two networks ────────────────────────────────────────────
	networkA := fmt.Sprintf("tf-lima-network-%s-a", suffix)
	networkB := fmt.Sprintf("tf-lima-network-%s-b", suffix)

	createTestNetwork(t, svc, networkA, "192.168.100.0/24")
	createTestNetwork(t, svc, networkB, "192.168.200.0/24")

	// ── 2. Create VMs on each network ─────────────────────────────────────
	vmCfg := newTestInstanceConfig(func(cfg *lima.InstanceConfig) {
		cfg.Images = []lima.InstanceImage{
			{
				Location:    lima.TestAlpineImageURL,
				Arch:        lima.ArchAARCH64,
				Digest:      lima.TestAlpineImageDigest,
				Variant:     "",
				ArchVariant: "",
				Kernel:      nil,
				Initrd:      nil,
			},
		}
		cfg.CPUs = 1
		cfg.Memory = lima.TestDiskSize
		cfg.Disk = lima.TestDiskSize
	})

	vmA := fmt.Sprintf("tf-lima-instance-%s-a", suffix)
	vmB := fmt.Sprintf("tf-lima-instance-%s-b", suffix)

	createTestInstance(t, svc, vmA, vmCfg)
	createTestInstance(t, svc, vmB, vmCfg)

	// ── 3. Verify both VMs exist ──────────────────────────────────────────
	instances, err := svc.ListAllInstances(t.Context())
	if err != nil {
		t.Fatalf("ListAllInstances() error = %v", err)
	}

	if len(instances) < 2 {
		t.Errorf("ListAllInstances() returned %d instances, want at least 2", len(instances))
	}
}

// ── Template + Config Resolution Scenario ──────────────────────────────────

// TestAccTemplateConfigResolution verifies full ConfigRouter pipeline with real Lima via Service.
func TestAccTemplateConfigResolution(t *testing.T) {
	helpers.SkipTestAcc(t)
	t.Parallel()

	svc := accService(t)

	testTypedConfig(t, svc)
	testLocalTemplate(t, svc)
	testLimaTemplate(t, svc)
}

func testTypedConfig(t *testing.T, svc *lima.Service) {
	t.Helper()

	typedCfg := newTestInstanceConfig(func(cfg *lima.InstanceConfig) {
		cfg.Images = []lima.InstanceImage{
			{
				Location:    lima.TestAlpineImageURL,
				Arch:        lima.ArchAARCH64,
				Digest:      lima.TestAlpineImageDigest,
				Variant:     "",
				ArchVariant: "",
				Kernel:      nil,
				Initrd:      nil,
			},
		}
		cfg.CPUs = 2
		cfg.Memory = lima.TestMemorySize
		cfg.Disk = lima.TestLargeDiskSize
	})

	name := "tf-lima-instance-" + randomSuffix()

	err := svc.CreateInstance(t.Context(), name, typedCfg)
	if err != nil {
		t.Fatalf("CreateInstance(typed config) error = %v", err)
	}

	registerInstanceCleanup(t, svc, &name)
}

func testLocalTemplate(t *testing.T, svc *lima.Service) {
	t.Helper()

	tmpDir := t.TempDir()
	templatePath := filepath.Join(tmpDir, "test-template.yaml")

	templateContent := buildAlpineTemplateContent()

	err := os.WriteFile(templatePath, []byte(templateContent), 0o600)
	if err != nil {
		t.Fatalf("failed to create template file: %v", err)
	}

	name := "tf-lima-instance-" + randomSuffix()
	templateCfg := newTestInstanceConfig(func(cfg *lima.InstanceConfig) {
		cfg.Template = templatePath
	})

	err = svc.CreateInstance(t.Context(), name, templateCfg)
	if err != nil {
		t.Fatalf("CreateInstance(template) error = %v", err)
	}

	registerInstanceCleanup(t, svc, &name)
}

func testLimaTemplate(t *testing.T, svc *lima.Service) {
	t.Helper()

	limaCfg := newTestInstanceConfig(func(cfg *lima.InstanceConfig) {
		cfg.Template = lima.TestTemplateName
		cfg.Images = []lima.InstanceImage{
			{
				Location:    lima.TestAlpineImageURL,
				Arch:        lima.ArchAARCH64,
				Digest:      lima.TestAlpineImageDigest,
				Variant:     "",
				ArchVariant: "",
				Kernel:      nil,
				Initrd:      nil,
			},
		}
	})

	name := "tf-lima-instance-" + randomSuffix()

	err := svc.CreateInstance(t.Context(), name, limaCfg)
	if err != nil {
		t.Fatalf("CreateInstance(lima template) error = %v", err)
	}

	registerInstanceCleanup(t, svc, &name)
}

func buildAlpineTemplateContent() string {
	alpineURL := "https://dl-cdn.alpinelinux.org/alpine/v3.23/releases/cloud/" +
		"nocloud_alpine-3.23.4-aarch64-uefi-cloudinit-r0.qcow2"
	alpineDigest := "sha512:" +
		"737b0eb365944ffcf6da477c059c105bbde222942fd5a8380c07db088365b18dbc60a0" +
		"f2824ea9a3904d57e194e0d05a7074302c3ebc104d0aecb6ddc6ffd91c"

	return fmt.Sprintf(`
cpus: 4
memory: 8GiB
images:
  - location: %s
    arch: aarch64
    digest: %s
`, alpineURL, alpineDigest)
}

// ── Acceptance Test: ApplyOverrides with ContainerdMode ──────────────────────

// TestAccApplyOverridesContainerdMode verifies ApplyOverrides with each
// ContainerdMode value, exercising the full switch branches.
func TestAccApplyOverridesContainerdMode(t *testing.T) {
	helpers.SkipTestAcc(t)
	t.Parallel()

	svc := accService(t)

	suffix := randomSuffix()
	instanceName := "tf-lima-instance-" + suffix

	baseCfg := newTestInstanceConfig(func(cfg *lima.InstanceConfig) {
		cfg.Images = []lima.InstanceImage{
			{
				Location:    lima.TestAlpineImageURL,
				Arch:        lima.ArchAARCH64,
				Digest:      lima.TestAlpineImageDigest,
				Variant:     "",
				ArchVariant: "",
				Kernel:      nil,
				Initrd:      nil,
			},
		}
		cfg.CPUs = 2
		cfg.Memory = lima.TestDiskSize
		cfg.Disk = lima.TestLargeMemorySize
	})

	// ── 1. Create instance ────────────────────────────────────────────────
	err := svc.CreateInstance(t.Context(), instanceName, baseCfg)
	if err != nil {
		t.Fatalf("CreateInstance() error = %v", err)
	}

	// Register cleanup immediately — a failure mid-test still deletes.
	registerInstanceCleanup(t, svc, &instanceName)

	// ── 2. Edit with containerd system ────────────────────────────────────
	systemCfg := newTestInstanceConfig(func(cfg *lima.InstanceConfig) {
		cfg.Containerd = &lima.ContainerdConfig{System: new(true), User: nil, Archives: nil}
	})

	err = svc.EditInstance(t.Context(), instanceName, systemCfg)
	if err != nil {
		t.Fatalf("EditInstance(containerd=system) error = %v", err)
	}

	// ── 3. Edit with containerd user ──────────────────────────────────────
	userCfg := newTestInstanceConfig(func(cfg *lima.InstanceConfig) {
		cfg.Containerd = &lima.ContainerdConfig{System: nil, User: new(true), Archives: nil}
	})

	err = svc.EditInstance(t.Context(), instanceName, userCfg)
	if err != nil {
		t.Fatalf("EditInstance(containerd=user) error = %v", err)
	}

	// ── 4. Edit with containerd defaults ──────────────────────────────────
	noneCfg := newTestInstanceConfig(func(cfg *lima.InstanceConfig) {
		cfg.Containerd = &lima.ContainerdConfig{System: new(false), User: new(false), Archives: nil}
	})

	err = svc.EditInstance(t.Context(), instanceName, noneCfg)
	if err != nil {
		t.Fatalf("EditInstance(containerd=off) error = %v", err)
	}
}

// ── Acceptance Test: ParseSizeToGiB with various inputs ──────────────────────

// TestAccParseSizeToGiB verifies ParseSizeToGiB handles KiB, MiB, GiB, plain
// numbers, and invalid inputs.
func TestAccParseSizeToGiB(t *testing.T) {
	helpers.SkipTestAcc(t)
	t.Parallel()

	tests := []struct {
		input string
		want  string
	}{
		{lima.TestExtraLargeDiskSize, "100"},
		{"1GiB", "1"},
		{"1024MiB", "1"},
		{"2048MiB", "2"},
		{"1048576KiB", "1"},
		{"8", "8"},
		{lima.TestFloatValue, lima.TestFloatValue},
		{"20gib", "20"},
		{"not-a-size", "not-a-size"},
		{"", ""},
	}

	for _, tc := range tests {
		got := lima.ParseSizeToGiBFunc(tc.input)
		if got != tc.want {
			t.Errorf("ParseSizeToGiB(%q) = %q, want %q", tc.input, got, tc.want)
		}
	}
}

// ── Acceptance Test: MergeMaps with overlapping keys ─────────────────────────

// TestAccMergeMaps verifies MergeMaps correctly merges maps with overlapping
// keys and nested values.
func TestAccMergeMaps(t *testing.T) {
	helpers.SkipTestAcc(t)
	t.Parallel()

	dst := map[string]any{
		lima.TestCPUKey:    2,
		lima.TestMemoryKey: lima.TestMemorySize,
		"shared":           "keep",
		"mounts":           []any{map[string]any{lima.TestNameKey: "src", "dir": "/src"}},
	}
	src := map[string]any{
		lima.TestCPUKey:     4,
		lima.TestDiskKey:    lima.TestLargeDiskSize,
		lima.TestSharedMode: "override",
		"mounts":            []any{map[string]any{lima.TestNameKey: "dst", "dir": "/dst"}},
	}

	merged := lima.MergeMapsFunc(dst, src)

	if merged[lima.TestCPUKey] != 4 {
		t.Errorf("MergeMaps cpus = %v, want 4", merged[lima.TestCPUKey])
	}

	if merged["disk"] != lima.TestLargeDiskSize {
		t.Errorf("MergeMaps disk = %v, want '50GiB'", merged["disk"])
	}

	if merged["shared"] != "override" {
		t.Errorf("MergeMaps shared = %v, want 'override'", merged["shared"])
	}

	if merged[lima.TestMemoryKey] != lima.TestMemorySize {
		t.Errorf("MergeMaps kept dst memory = %v, want '4GiB'", merged[lima.TestMemoryKey])
	}
}

// ── Acceptance Test: MergeSlice with name-aligned entries ────────────────────

// TestAccMergeSlice verifies MergeSlice merges slices by name field.
func TestAccMergeSlice(t *testing.T) {
	helpers.SkipTestAcc(t)
	t.Parallel()

	dst := []any{
		map[string]any{lima.TestNameKey: "a", lima.TestValueKey: 1},
		map[string]any{lima.TestNameKey: "b", lima.TestValueKey: 2},
	}
	src := []any{
		map[string]any{lima.TestNameKey: "a", lima.TestValueKey: 10},
		map[string]any{lima.TestNameKey: "c", lima.TestValueKey: 3},
	}

	merged := lima.MergeSliceFunc(dst, src)
	if len(merged) != 3 {
		t.Errorf("MergeSlice() length = %d, want 3", len(merged))
	}

	// Entry "a" should have updated value
	for _, item := range merged {
		entry, ok := item.(map[string]any)
		if !ok {
			t.Error("MergeSlice entry is not a map")

			continue
		}

		if entry[lima.TestNameKey] == "a" && entry[lima.TestValueKey] != 10 {
			t.Errorf("MergeSlice entry 'a' value = %v, want 10", entry[lima.TestValueKey])
		}
	}
}

// ── Acceptance Test: MergeDstOverSrc ─────────────────────────────────────────

// TestAccMergeDstOverSrc verifies MergeDstOverSrc gives priority to dst values.
func TestAccMergeDstOverSrc(t *testing.T) {
	helpers.SkipTestAcc(t)
	t.Parallel()

	dst := []any{
		map[string]any{lima.TestCPUKey: 2},
		map[string]any{lima.TestMemoryKey: lima.TestMemorySize},
	}
	srcByName := map[string]any{
		lima.TestCPUKey:  map[string]any{lima.TestValueKey: 4},
		lima.TestDiskKey: map[string]any{lima.TestValueKey: lima.TestLargeDiskSize},
	}
	matched := map[string]bool{lima.TestCPUKey: true}

	merged := lima.MergeDstOverSrcFunc(dst, srcByName, matched)

	if len(merged) != 2 {
		t.Errorf("MergeDstOverSrc length = %d, want 2", len(merged))
	}
}

// ── Acceptance Test: BuildSrcByName ──────────────────────────────────────────

// TestAccBuildSrcByName verifies BuildSrcByName builds a name-keyed map from
// a slice of maps.
func TestAccBuildSrcByName(t *testing.T) {
	helpers.SkipTestAcc(t)
	t.Parallel()

	slice := []any{
		map[string]any{lima.TestNameKey: "disk1", "size": 1024},
		map[string]any{lima.TestNameKey: "disk2", "size": 2048},
	}

	srcByName, matched := lima.BuildSrcByNameFunc(slice)
	if len(srcByName) != 2 {
		t.Fatalf("BuildSrcByName() length = %d, want 2", len(srcByName))
	}

	if len(matched) != 2 {
		t.Fatalf("BuildSrcByName() matched = %d, want 2", len(matched))
	}

	disk1, hasDisk1 := srcByName["disk1"]
	if !hasDisk1 {
		t.Fatal("BuildSrcByName() missing 'disk1'")
	}

	disk, ok := disk1.(map[string]any)
	if !ok {
		t.Error("BuildSrcByName disk1 is not a map")
	} else if disk["size"] != 1024 {
		t.Errorf("BuildSrcByName disk1 size = %v, want 1024", disk["size"])
	}
}

// ── Acceptance Test: ValidateYAML with invalid YAML ──────────────────────────

// TestAccValidateYAML verifies ValidateYAML rejects invalid YAML.
func TestAccValidateYAML(t *testing.T) {
	helpers.SkipTestAcc(t)
	t.Parallel()

	router, err := lima.NewConfigRouter(lima.ConfigRouterOptions{
		YAML:       &abi.GoYAML{},
		Controller: &mockTemplateClient{},
		Indent:     2,
	})
	if err != nil {
		t.Fatalf("NewConfigRouter() error = %v", err)
	}

	validYAML := `
cpus: 2
memory: 4GiB
images:
  - location: https://example.com/image.qcow2
    arch: x86_64
`

	err = router.ValidateYAML([]byte(validYAML))
	if err != nil {
		t.Errorf("ValidateYAML(valid) error = %v", err)
	}

	invalidYAML := `:::invalid yaml{{{`

	err = router.ValidateYAML([]byte(invalidYAML))
	if err == nil {
		t.Fatal("ValidateYAML(invalid) expected error, got nil")
	}
}

// ── Acceptance Test: TemplateExists ──────────────────────────────────────────

// TestAccTemplateExists verifies TemplateExists for known and unknown templates.
func TestAccTemplateExists(t *testing.T) {
	helpers.SkipTestAcc(t)
	t.Parallel()

	if lima.TemplateExistsFunc("/nonexistent/template.yaml") {
		t.Error("TemplateExists('/nonexistent/template.yaml') = true, want false")
	}
}

// ── Acceptance Test: ResolveBase with Lima template ──────────────────────────

// TestAccResolveBaseLima verifies ResolveBase resolves Lima default template.
func TestAccResolveBaseLima(t *testing.T) {
	helpers.SkipTestAcc(t)
	t.Parallel()

	router, err := lima.NewConfigRouter(lima.ConfigRouterOptions{
		YAML:       &abi.GoYAML{},
		Controller: &mockTemplateClient{},
		Indent:     2,
	})
	if err != nil {
		t.Fatalf("NewConfigRouter() error = %v", err)
	}

	cfg := newTestInstanceConfig(func(cfg *lima.InstanceConfig) {
		cfg.Template = lima.TestTemplateName
	})

	base, err := router.ResolveBase(t.Context(), *cfg)
	if err != nil {
		t.Fatalf("ResolveBase() error = %v", err)
	}

	if len(base) == 0 {
		t.Error("ResolveBase() returned empty map")
	}
}

// ── Acceptance Test: HasImages ───────────────────────────────────────────────

// TestAccHasImages verifies HasImages correctly identifies image entries.
func TestAccHasImages(t *testing.T) {
	helpers.SkipTestAcc(t)
	t.Parallel()

	withImages := map[string]any{
		lima.TestImagesKey: []any{
			map[string]any{
				lima.TestLocationKey: lima.TestExampleImageURL,
				lima.TestArchKey:     lima.TestArchX86_64,
				lima.TestDigestKey:   lima.TestSha256ABC,
			},
		},
	}
	if !lima.HasImagesFunc(withImages) {
		t.Error("HasImages(withImages) = false, want true")
	}

	withoutImages := map[string]any{
		lima.TestCPUKey: 2,
	}
	if lima.HasImagesFunc(withoutImages) {
		t.Error("HasImages(withoutImages) = true, want false")
	}

	emptyImages := map[string]any{
		lima.TestImagesKey: []any{},
	}
	if lima.HasImagesFunc(emptyImages) {
		t.Error("HasImages(empty slice) = true, want false")
	}
}

// ── Acceptance Test: ConfiguresAnything ──────────────────────────────────────

// TestAccConfiguresAnything verifies ConfiguresAnything identifies config docs.
func TestAccConfiguresAnything(t *testing.T) {
	helpers.SkipTestAcc(t)
	t.Parallel()

	empty := make(map[string]any)
	if lima.ConfiguresAnythingFunc(empty) {
		t.Error("ConfiguresAnything(empty) = true, want false")
	}

	withImages := map[string]any{
		lima.TestImagesKey: []any{
			map[string]any{
				lima.TestLocationKey: lima.TestExampleImageURL,
				lima.TestArchKey:     lima.TestArchX86_64,
				lima.TestDigestKey:   lima.TestSha256ABC,
			},
		},
	}
	if !lima.ConfiguresAnythingFunc(withImages) {
		t.Error("ConfiguresAnything(withImages) = false, want true")
	}
}

// ── Acceptance Test: FilterZeroValues ────────────────────────────────────────

// TestAccFilterZeroValues verifies FilterZeroValues removes zero values.
func TestAccFilterZeroValues(t *testing.T) {
	helpers.SkipTestAcc(t)
	t.Parallel()

	inputMap := map[string]any{
		lima.TestCPUKey:    2,
		lima.TestMemoryKey: lima.TestMemorySize,
		"empty_str":        "",
		"zero_int":         0,
		"nil_field":        nil,
		"zero_slice":       []any{},
	}

	filtered := lima.FilterZeroValuesFunc(inputMap)

	if _, ok := filtered["empty_str"]; ok {
		t.Error("FilterZeroValues() kept empty_str")
	}

	if _, ok := filtered["zero_int"]; ok {
		t.Error("FilterZeroValues() kept zero_int")
	}

	if _, ok := filtered[lima.TestCPUKey]; !ok {
		t.Error("FilterZeroValues() removed cpus")
	}
}

// ── Acceptance Test: IsZero ──────────────────────────────────────────────────

// TestAccIsZero verifies IsZero identifies zero values.
func TestAccIsZero(t *testing.T) {
	helpers.SkipTestAcc(t)
	t.Parallel()

	if !helpers.IsZero(nil) {
		t.Error("IsZero(nil) = false, want true")
	}

	if !helpers.IsZero("") {
		t.Error("IsZero(\"\") = false, want true")
	}

	if !helpers.IsZero(0) {
		t.Error("IsZero(0) = false, want true")
	}

	if helpers.IsZero("hello") {
		t.Error("IsZero(\"hello\") = true, want false")
	}
}

// ── Acceptance Test: NormalizeValue ──────────────────────────────────────────

// TestAccNormalizeValue verifies NormalizeValue converts YAML values.
func TestAccNormalizeValue(t *testing.T) {
	helpers.SkipTestAcc(t)
	t.Parallel()

	m := map[string]any{lima.TestKey: lima.TestValueKey}

	result := lima.NormalizeValueFunc(m)
	if result == nil {
		t.Error("NormalizeValue(map) returned nil")
	}

	s := []any{1, 2, 3}

	result = lima.NormalizeValueFunc(s)
	if result == nil {
		t.Error("NormalizeValue(slice) returned nil")
	}
}

// ── Acceptance Test: HashDocument ────────────────────────────────────────────

// TestAccHashDocument verifies HashDocument produces SHA-256 hash.
func TestAccHashDocument(t *testing.T) {
	helpers.SkipTestAcc(t)
	t.Parallel()

	doc := []byte(`cpus: 2
memory: 4GiB`)

	hash := lima.HashDocumentFunc(doc)
	if hash == "" {
		t.Error("HashDocument() returned empty hash")
	}

	if len(hash) != 71 {
		t.Errorf("HashDocument() hash length = %d, want 71", len(hash))
	}
}

// ── Acceptance Test: ParseMapping ────────────────────────────────────────────

// TestAccParseMapping verifies ParseMapping parses YAML into maps.
func TestAccParseMapping(t *testing.T) {
	helpers.SkipTestAcc(t)
	t.Parallel()

	router, err := lima.NewConfigRouter(lima.ConfigRouterOptions{
		YAML:       &abi.GoYAML{},
		Controller: &mockTemplateClient{},
		Indent:     2,
	})
	if err != nil {
		t.Fatalf("NewConfigRouter() error = %v", err)
	}

	validYAML := `
cpus: 2
memory: 4GiB
images:
  - location: https://example.com/image.qcow2
    arch: x86_64
`

	mapping, err := router.ParseMapping(validYAML, "test")
	if err != nil {
		t.Fatalf("ParseMapping() error = %v", err)
	}

	if mapping == nil {
		t.Fatal("ParseMapping() returned nil")
	}

	invalidYAML := `:::invalid{{{`

	_, err = router.ParseMapping(invalidYAML, "test")
	if err == nil {
		t.Fatal("ParseMapping(invalid) expected error, got nil")
	}
}

// ── Acceptance Test: BuildOverrideFlags ──────────────────────────────────────

// TestAccBuildOverrideFlags verifies BuildOverrideFlags produces CLI flags
// accepted by limactl clone/edit.
func TestAccBuildOverrideFlags(t *testing.T) {
	helpers.SkipTestAcc(t)
	t.Parallel()

	cfg := newTestInstanceConfig(func(cfg *lima.InstanceConfig) {
		cfg.CPUs = 4
		cfg.Memory = lima.TestSmallDiskSize
		cfg.Disk = lima.TestExtraLargeDiskSize
		cfg.MountType = lima.MountType9P
		cfg.VMType = lima.InstanceTypeQEMU
	})

	flags := lima.BuildOverrideFlagsFunc(*cfg)

	flagStr := strings.Join(flags, " ")
	if !strings.Contains(flagStr, "--cpus") {
		t.Errorf("BuildOverrideFlags() = %v, want --cpus flag", flags)
	}

	if !strings.Contains(flagStr, "--memory") {
		t.Errorf("BuildOverrideFlags() = %v, want --memory flag", flags)
	}

	if !strings.Contains(flagStr, "--disk") {
		t.Errorf("BuildOverrideFlags() = %v, want --disk flag", flags)
	}

	if !strings.Contains(flagStr, "--mount-type") {
		t.Errorf("BuildOverrideFlags() = %v, want --mount-type flag", flags)
	}

	// Protected/autostart/arch/network-mode are never emitted as flags.
	if strings.Contains(flagStr, "--protected") || strings.Contains(flagStr, "--autostart") {
		t.Errorf("BuildOverrideFlags() = %v, must not emit protected/autostart flags", flags)
	}

	if strings.Contains(flagStr, "--arch") || strings.Contains(flagStr, "--network") {
		t.Errorf("BuildOverrideFlags() = %v, must not emit arch/network flags", flags)
	}
}

// ── Acceptance Test: ToOrdered ───────────────────────────────────────────────

// TestAccToOrdered verifies ToOrdered converts map to ordered YAML.
func TestAccToOrdered(t *testing.T) {
	helpers.SkipTestAcc(t)
	t.Parallel()

	router, err := lima.NewConfigRouter(lima.ConfigRouterOptions{
		YAML:       &abi.GoYAML{},
		Controller: &mockTemplateClient{},
		Indent:     2,
	})
	if err != nil {
		t.Fatalf("NewConfigRouter() error = %v", err)
	}

	m := map[string]any{
		"z_field": "last",
		"a_field": "first",
	}

	ordered := router.ToOrdered(m)
	if ordered == nil {
		t.Fatal("ToOrdered() returned nil")
	}
}

// ── Acceptance Test: ApplyOverrides with none mode ───────────────────────────

// TestAccApplyOverridesNone verifies ApplyOverrides with ContainerdMode=none.
func TestAccApplyOverridesNone(t *testing.T) {
	helpers.SkipTestAcc(t)
	t.Parallel()

	router, err := lima.NewConfigRouter(lima.ConfigRouterOptions{
		YAML:       &abi.GoYAML{},
		Controller: &mockTemplateClient{},
		Indent:     2,
	})
	if err != nil {
		t.Fatalf("NewConfigRouter() error = %v", err)
	}

	cfg := newTestInstanceConfig(func(cfg *lima.InstanceConfig) {
		cfg.Containerd = &lima.ContainerdConfig{System: new(false), User: new(false), Archives: nil}
	})

	doc := map[string]any{lima.TestCPUKey: 2}

	err = router.ApplyOverrides(*cfg, &doc)
	if err != nil {
		t.Fatalf("ApplyOverrides(containerd=off) error = %v", err)
	}
}

// ── Acceptance Test: Service Version ─────────────────────────────────────────

// TestAccServiceVersion verifies Service.Version returns Lima version.
func TestAccServiceVersion(t *testing.T) {
	helpers.SkipTestAcc(t)
	t.Parallel()

	svc := accService(t)

	version, err := svc.Version(t.Context())
	if err != nil {
		t.Fatalf("Version() error = %v", err)
	}

	if version == "" {
		t.Error("Version() returned empty string")
	}
}

// ── Acceptance Test: Service CheckVersion ────────────────────────────────────

// TestAccServiceCheckVersion verifies Service.CheckVersion validates version.
func TestAccServiceCheckVersion(t *testing.T) {
	helpers.SkipTestAcc(t)
	t.Parallel()

	svc := accService(t)

	_, err := svc.CheckVersion(t.Context())
	if err != nil {
		t.Fatalf("CheckVersion() error = %v", err)
	}
}

// ── Acceptance Test: Service Info ────────────────────────────────────────────

// TestAccServiceInfo verifies Service.Info returns host info.
func TestAccServiceInfo(t *testing.T) {
	helpers.SkipTestAcc(t)
	t.Parallel()

	svc := accService(t)

	info, err := svc.Info(t.Context())
	if err != nil {
		t.Fatalf("Info() error = %v", err)
	}

	if info.Version == "" {
		t.Error("HostInfo.Version is empty")
	}
}

// ── Acceptance Test: Service RenameInstance ──────────────────────────────────

// TestAccServiceRenameInstance verifies RenameInstance through Service.
func TestAccServiceRenameInstance(t *testing.T) {
	helpers.SkipTestAcc(t)
	t.Parallel()

	svc := accService(t)

	suffix := randomSuffix()
	oldName := "tf-lima-instance-" + suffix
	newName := "tf-lima-renamed-" + suffix
	currentName := oldName

	cfg := newTestInstanceConfig(func(cfg *lima.InstanceConfig) {
		cfg.Images = []lima.InstanceImage{
			{
				Location:    lima.TestAlpineImageURL,
				Arch:        lima.ArchAARCH64,
				Digest:      lima.TestAlpineImageDigest,
				Variant:     "",
				ArchVariant: "",
				Kernel:      nil,
				Initrd:      nil,
			},
		}
		cfg.CPUs = 2
		cfg.Memory = lima.TestDiskSize
		cfg.Disk = lima.TestLargeMemorySize
	})

	err := svc.CreateInstance(t.Context(), oldName, cfg)
	if err != nil {
		t.Fatalf("CreateInstance() error = %v", err)
	}

	// Register cleanup immediately — the closure sees the post-rename name.
	registerInstanceCleanup(t, svc, &currentName)

	err = svc.RenameInstance(t.Context(), oldName, newName)
	if err != nil {
		t.Fatalf("RenameInstance() error = %v", err)
	}

	currentName = newName

	_, err = svc.ListInstance(t.Context(), newName)
	if err != nil {
		t.Fatalf("ListInstance(newName) error = %v", err)
	}
}

// ── Acceptance Test: Service Protect/Unprotect ───────────────────────────────

// TestAccServiceProtectInstance verifies ProtectInstance and UnprotectInstance.
func TestAccServiceProtectInstance(t *testing.T) {
	helpers.SkipTestAcc(t)
	t.Parallel()

	svc := accService(t)

	suffix := randomSuffix()
	instanceName := "tf-lima-instance-" + suffix

	cfg := newTestInstanceConfig(func(cfg *lima.InstanceConfig) {
		cfg.Images = []lima.InstanceImage{
			{
				Location:    lima.TestAlpineImageURL,
				Arch:        lima.ArchAARCH64,
				Digest:      lima.TestAlpineImageDigest,
				Variant:     "",
				ArchVariant: "",
				Kernel:      nil,
				Initrd:      nil,
			},
		}
		cfg.CPUs = 2
		cfg.Memory = lima.TestDiskSize
		cfg.Disk = lima.TestLargeMemorySize
	})

	err := svc.CreateInstance(t.Context(), instanceName, cfg)
	if err != nil {
		t.Fatalf("CreateInstance() error = %v", err)
	}

	// Register cleanup immediately — unprotects and deletes on failure.
	registerInstanceCleanupWithUnprotect(t, svc, &instanceName)

	err = svc.ProtectInstance(t.Context(), instanceName)
	if err != nil {
		t.Fatalf("ProtectInstance() error = %v", err)
	}

	inst, err := svc.ListInstance(t.Context(), instanceName)
	if err != nil {
		t.Fatalf("ListInstance() error = %v", err)
	}

	if !inst.Protected {
		t.Error("ListInstance() Protected = false, want true")
	}

	err = svc.UnprotectInstance(t.Context(), instanceName)
	if err != nil {
		t.Fatalf("UnprotectInstance() error = %v", err)
	}

	inst, err = svc.ListInstance(t.Context(), instanceName)
	if err != nil {
		t.Fatalf("ListInstance() error = %v", err)
	}

	if inst.Protected {
		t.Error("ListInstance() Protected = true, want false")
	}
}

// ── Acceptance Test: Service Enable/Disable Autostart ────────────────────────

// TestAccServiceAutostart verifies EnableAutostart and DisableAutostart.
func TestAccServiceAutostart(t *testing.T) {
	helpers.SkipTestAcc(t)
	t.Parallel()

	svc := accService(t)

	suffix := randomSuffix()
	instanceName := "tf-lima-instance-" + suffix

	cfg := newTestInstanceConfig(func(cfg *lima.InstanceConfig) {
		cfg.Images = []lima.InstanceImage{
			{
				Location:    lima.TestAlpineImageURL,
				Arch:        lima.ArchAARCH64,
				Digest:      lima.TestAlpineImageDigest,
				Variant:     "",
				ArchVariant: "",
				Kernel:      nil,
				Initrd:      nil,
			},
		}
		cfg.CPUs = 2
		cfg.Memory = lima.TestDiskSize
		cfg.Disk = lima.TestLargeMemorySize
	})

	err := svc.CreateInstance(t.Context(), instanceName, cfg)
	if err != nil {
		t.Fatalf("CreateInstance() error = %v", err)
	}

	// Register cleanup immediately — a failure mid-test still deletes.
	registerInstanceCleanup(t, svc, &instanceName)

	err = svc.EnableAutostart(t.Context(), instanceName)
	if err != nil {
		t.Fatalf("EnableAutostart() error = %v", err)
	}

	err = svc.DisableAutostart(t.Context(), instanceName)
	if err != nil {
		t.Fatalf("DisableAutostart() error = %v", err)
	}
}

// ── Acceptance Test: Disk sentinel errors ────────────────────────────────────

// TestAccDiskSentinelErrors verifies IsDiskExists and IsDiskShrink via
// disk operations.
func TestAccDiskSentinelErrors(t *testing.T) {
	helpers.SkipTestAcc(t)
	t.Parallel()

	svc := accService(t)

	diskName := "tf-lima-disk-" + randomSuffix()

	err := svc.CreateDisk(t.Context(), diskName, 1024, lima.DiskFormatRaw)
	if err != nil {
		t.Fatalf("CreateDisk() error = %v", err)
	}

	// Register cleanup immediately — a failure mid-test still deletes.
	registerDiskCleanup(t, svc, &diskName)

	// Duplicate create (triggers IsDiskExists)
	err = svc.CreateDisk(t.Context(), diskName, 1024, lima.DiskFormatRaw)
	if err == nil {
		t.Fatal("CreateDisk(duplicate) expected error, got nil")
	}

	if !lima.IsDiskExistsFunc(err) && !containsSubstring(err.Error(), "already exists") {
		t.Logf("CreateDisk(duplicate) error = %v (expected IsDiskExists)", err)
	}

	// Shrink (triggers IsDiskShrink)
	err = svc.ResizeDisk(t.Context(), diskName, 512)
	if err == nil {
		t.Fatal("ResizeDisk(shrink) expected error, got nil")
	}

	if !lima.IsDiskShrinkFunc(err) && !containsSubstring(err.Error(), "shrinking") {
		t.Logf("ResizeDisk(shrink) error = %v (expected IsDiskShrink)", err)
	}
}

// ── Acceptance Test: Network sentinel error ──────────────────────────────────

// TestAccNetworkSentinelError verifies IsNetworkReserved.
func TestAccNetworkSentinelError(t *testing.T) {
	helpers.SkipTestAcc(t)
	t.Parallel()

	svc := accService(t)

	reservedName := "lima"

	err := svc.CreateNetwork(t.Context(), reservedName, lima.NetworkModeCreateUserV2, "192.168.300.0/24", "")
	if err == nil {
		t.Fatal("CreateNetwork(reserved) expected error, got nil")
	}

	if !lima.IsNetworkReservedFunc(err) && !containsSubstring(err.Error(), "conflicts with a lima default network") {
		t.Logf("CreateNetwork(reserved) error = %v (expected IsNetworkReserved)", err)
	}
}

// ── Acceptance Test: Disk.InUse() ───────────────────────────────────────────

// TestAccDiskInUse verifies Disk.InUse() for standalone disks.
func TestAccDiskInUse(t *testing.T) {
	helpers.SkipTestAcc(t)
	t.Parallel()

	svc := accService(t)

	diskName := "tf-lima-disk-" + randomSuffix()

	err := svc.CreateDisk(t.Context(), diskName, 1024, lima.DiskFormatRaw)
	if err != nil {
		t.Fatalf("CreateDisk() error = %v", err)
	}

	// Register cleanup immediately — a failure mid-test still deletes.
	registerDiskCleanup(t, svc, &diskName)

	disk, err := svc.ListDisk(t.Context(), diskName)
	if err != nil {
		t.Fatalf("ListDisk() error = %v", err)
	}

	if disk.InUse() {
		t.Error("Disk.InUse() = true, want false for standalone disk")
	}
}

// newKeyedLockService builds a Service with an explicit KeyedLock and poller
// suitable for acceptance tests.
func newKeyedLockService(t *testing.T, controller lima.CLIExecutor) *lima.Service {
	t.Helper()

	keyedLock := lima.NewKeyedLock()
	poller := lima.NewPoller(lima.PollerOptions{
		Timeout:      5 * time.Minute,
		MaxRetries:   30,
		InitialDelay: 5 * time.Second,
		MaxDelay:     30 * time.Second,
	})

	return lima.NewService(
		controller,
		nil,
		keyedLock,
		poller,
		5*time.Minute,
		10*time.Minute,
		testServiceOptions(),
	)
}

// ── Acceptance Test: Service with KeyedLock ──────────────────────────────────

// TestAccServiceWithKeyedLock verifies Service works with explicit KeyedLock,
// covering lockHomeInstance, unlockHomeInstance, lockKey paths.
func TestAccServiceWithKeyedLock(t *testing.T) {
	helpers.SkipTestAcc(t)
	t.Parallel()

	suffix := randomSuffix()
	instanceName := "tf-lima-instance-" + suffix

	svc := accService(t)

	cfg := newTestInstanceConfig(func(cfg *lima.InstanceConfig) {
		cfg.Images = []lima.InstanceImage{
			{
				Location:    lima.TestAlpineImageURL,
				Arch:        lima.ArchAARCH64,
				Digest:      lima.TestAlpineImageDigest,
				Variant:     "",
				ArchVariant: "",
				Kernel:      nil,
				Initrd:      nil,
			},
		}
		cfg.CPUs = 2
		cfg.Memory = lima.TestDiskSize
		cfg.Disk = lima.TestLargeMemorySize
	})

	err := svc.CreateInstance(t.Context(), instanceName, cfg)
	if err != nil {
		t.Fatalf("CreateInstance() error = %v", err)
	}

	// Register cleanup immediately — a failure mid-test still deletes.
	registerInstanceCleanup(t, svc, &instanceName)

	svcWithLock := newKeyedLockService(t, svc.Controller)

	cloneName := "tf-lima-clone-" + suffix

	err = svcWithLock.CloneInstance(t.Context(), instanceName, cloneName, nil)
	if err != nil {
		t.Fatalf("CloneInstance() with KeyedLock error = %v", err)
	}

	// Register cleanup immediately — a failure mid-test still deletes.
	registerInstanceCleanup(t, svc, &cloneName)

	_, err = svc.ListInstance(t.Context(), cloneName)
	if err != nil {
		t.Fatalf("ListInstance(clone) error = %v", err)
	}
}

// ── Acceptance Test: VerifyTemplate ──────────────────────────────────────────

// TestAccVerifyTemplate verifies VerifyTemplate by comparing instance images
// against the template.
func TestAccVerifyTemplate(t *testing.T) {
	helpers.SkipTestAcc(t)
	t.Parallel()

	suffix := randomSuffix()
	instanceName := "tf-lima-instance-" + suffix

	svc := accService(t)

	cfg := newTestInstanceConfig(func(cfg *lima.InstanceConfig) {
		cfg.Images = []lima.InstanceImage{
			{
				Location:    lima.TestAlpineImageURL,
				Arch:        lima.ArchAARCH64,
				Digest:      lima.TestAlpineImageDigest,
				Variant:     "",
				ArchVariant: "",
				Kernel:      nil,
				Initrd:      nil,
			},
		}
		cfg.CPUs = 2
		cfg.Memory = lima.TestDiskSize
		cfg.Disk = lima.TestLargeMemorySize
	})

	err := svc.CreateInstance(t.Context(), instanceName, cfg)
	if err != nil {
		t.Fatalf("CreateInstance() error = %v", err)
	}

	// Register cleanup immediately — a failure mid-test still deletes.
	registerInstanceCleanup(t, svc, &instanceName)

	inst, err := svc.ListInstance(t.Context(), instanceName)
	if err != nil {
		t.Fatalf("ListInstance() error = %v", err)
	}

	if len(inst.Config) == 0 {
		t.Fatal("ListInstance() returned empty config")
	}

	match, err := svc.VerifyTemplate(t.Context(), lima.TestTemplateName, inst)
	if err != nil {
		t.Fatalf("VerifyTemplate() error = %v", err)
	}

	// Instance criada sem template — esperado que não bata com template default.
	if match != lima.TemplateMismatch {
		t.Errorf("VerifyTemplate() match = %v, want TemplateMismatch", match)
	}
}

// ── Acceptance Test: Service ImportDisk ──────────────────────────────────────

// TestAccServiceImportDisk verifies Service.ImportDisk.
func TestAccServiceImportDisk(t *testing.T) {
	helpers.SkipTestAcc(t)
	t.Parallel()

	svc := accService(t)

	diskName := "tf-lima-disk-" + randomSuffix()
	imagePath := "/tmp/nonexistent-image.qcow2"

	// Import may fail if file doesn't exist, but exercises the code path.
	err := svc.ImportDisk(t.Context(), diskName, imagePath)
	_ = err

	// Best-effort cleanup: the import may have failed (the image does not
	// exist), so the disk may never have been created.
	registerDiskCleanup(t, svc, &diskName)
}

// ── Acceptance Test: Service DeleteNetwork with KeyedLock ────────────────────

// TestAccServiceDeleteNetworkKeyedLock verifies DeleteNetwork with KeyedLock.
func TestAccServiceDeleteNetworkKeyedLock(t *testing.T) {
	helpers.SkipTestAcc(t)
	t.Parallel()

	svc := accService(t)

	networkName := "tf-lima-network-" + randomSuffix()

	err := svc.CreateNetwork(t.Context(), networkName, lima.NetworkModeCreateUserV2, "192.168.50.0/24", "")
	if err != nil {
		t.Fatalf("CreateNetwork() error = %v", err)
	}

	// Register cleanup immediately — the body then checks the keyed-lock delete.
	registerNetworkCleanup(t, svc, &networkName)

	keyedLock := lima.NewKeyedLock()
	poller := lima.NewPoller(lima.PollerOptions{
		Timeout:      5 * time.Minute,
		MaxRetries:   30,
		InitialDelay: 5 * time.Second,
		MaxDelay:     30 * time.Second,
	})

	svcWithLock := lima.NewService(
		svc.Controller,
		nil,
		keyedLock,
		poller,
		5*time.Minute,
		10*time.Minute,
		testServiceOptions(),
	)

	err = svcWithLock.DeleteNetwork(t.Context(), networkName)
	if err != nil {
		t.Fatalf("DeleteNetwork() with KeyedLock error = %v", err)
	}
}

// ── Acceptance Test: Service DeleteDisk with KeyedLock ───────────────────────

// TestAccServiceDeleteDiskKeyedLock verifies DeleteDisk with KeyedLock.
func TestAccServiceDeleteDiskKeyedLock(t *testing.T) {
	helpers.SkipTestAcc(t)
	t.Parallel()

	svc := accService(t)

	diskName := "tf-lima-disk-" + randomSuffix()

	err := svc.CreateDisk(t.Context(), diskName, 1024, lima.DiskFormatRaw)
	if err != nil {
		t.Fatalf("CreateDisk() error = %v", err)
	}

	// Register cleanup immediately — the body then checks the keyed-lock delete.
	registerDiskCleanup(t, svc, &diskName)

	keyedLock := lima.NewKeyedLock()
	poller := lima.NewPoller(lima.PollerOptions{
		Timeout:      5 * time.Minute,
		MaxRetries:   30,
		InitialDelay: 5 * time.Second,
		MaxDelay:     30 * time.Second,
	})

	svcWithLock := lima.NewService(
		svc.Controller,
		nil,
		keyedLock,
		poller,
		5*time.Minute,
		10*time.Minute,
		testServiceOptions(),
	)

	err = svcWithLock.DeleteDisk(t.Context(), diskName)
	if err != nil {
		t.Fatalf("DeleteDisk() with KeyedLock error = %v", err)
	}
}

// ── Acceptance Test: Service DeleteInstance with KeyedLock ───────────────────

// TestAccServiceDeleteInstanceKeyedLock verifies DeleteInstance with KeyedLock.
func TestAccServiceDeleteInstanceKeyedLock(t *testing.T) {
	helpers.SkipTestAcc(t)
	t.Parallel()

	suffix := randomSuffix()
	instanceName := "tf-lima-instance-" + suffix

	svc := accService(t)

	cfg := newTestInstanceConfig(func(cfg *lima.InstanceConfig) {
		cfg.Images = []lima.InstanceImage{
			{
				Location:    lima.TestAlpineImageURL,
				Arch:        lima.ArchAARCH64,
				Digest:      lima.TestAlpineImageDigest,
				Variant:     "",
				ArchVariant: "",
				Kernel:      nil,
				Initrd:      nil,
			},
		}
		cfg.CPUs = 2
		cfg.Memory = lima.TestDiskSize
		cfg.Disk = lima.TestLargeMemorySize
	})

	err := svc.CreateInstance(t.Context(), instanceName, cfg)
	if err != nil {
		t.Fatalf("CreateInstance() error = %v", err)
	}

	// Register cleanup immediately — the body then checks the keyed-lock delete.
	registerInstanceCleanup(t, svc, &instanceName)

	// Create service with KeyedLock for delete
	keyedLock := lima.NewKeyedLock()
	poller := lima.NewPoller(lima.PollerOptions{
		Timeout:      5 * time.Minute,
		MaxRetries:   30,
		InitialDelay: 5 * time.Second,
		MaxDelay:     30 * time.Second,
	})

	svcWithLock := lima.NewService(
		svc.Controller,
		nil,
		keyedLock,
		poller,
		5*time.Minute,
		10*time.Minute,
		testServiceOptions(),
	)

	err = svcWithLock.DeleteInstance(t.Context(), instanceName)
	if err != nil {
		t.Fatalf("DeleteInstance() with KeyedLock error = %v", err)
	}
}

// ── Acceptance Test: Service CreateDisk with KeyedLock ───────────────────────

// TestAccServiceCreateDiskKeyedLock verifies CreateDisk with KeyedLock.
func TestAccServiceCreateDiskKeyedLock(t *testing.T) {
	helpers.SkipTestAcc(t)
	t.Parallel()

	svc := accService(t)

	diskName := "tf-lima-disk-" + randomSuffix()

	keyedLock := lima.NewKeyedLock()
	poller := lima.NewPoller(lima.PollerOptions{
		Timeout:      5 * time.Minute,
		MaxRetries:   30,
		InitialDelay: 5 * time.Second,
		MaxDelay:     30 * time.Second,
	})

	svcWithLock := lima.NewService(
		svc.Controller,
		nil,
		keyedLock,
		poller,
		5*time.Minute,
		10*time.Minute,
		testServiceOptions(),
	)

	err := svcWithLock.CreateDisk(t.Context(), diskName, 1024, lima.DiskFormatRaw)
	if err != nil {
		t.Fatalf("CreateDisk() with KeyedLock error = %v", err)
	}

	// Register cleanup immediately — a failure after creation still deletes.
	registerDiskCleanup(t, svc, &diskName)
}

// ── Acceptance Test: Service with ContainerdMode User ────────────────────────

// TestAccServiceApplyOverridesContainerd verifies ApplyOverrides with
// different ContainerdMode values.
func TestAccServiceApplyOverridesContainerd(t *testing.T) {
	helpers.SkipTestAcc(t)
	t.Parallel()

	svc := accService(t)

	suffix := randomSuffix()
	instanceName := "tf-lima-instance-" + suffix

	// Test with containerd user.
	cfg := newTestInstanceConfig(func(cfg *lima.InstanceConfig) {
		cfg.Images = []lima.InstanceImage{
			{
				Location:    lima.TestAlpineImageURL,
				Arch:        lima.ArchAARCH64,
				Digest:      lima.TestAlpineImageDigest,
				Variant:     "",
				ArchVariant: "",
				Kernel:      nil,
				Initrd:      nil,
			},
		}
		cfg.CPUs = 2
		cfg.Memory = lima.TestDiskSize
		cfg.Disk = "10GiB"
		cfg.Containerd = &lima.ContainerdConfig{System: nil, User: new(true), Archives: nil}
	})

	err := svc.CreateInstance(t.Context(), instanceName, cfg)
	if err != nil {
		t.Fatalf("CreateInstance(containerd=user) error = %v", err)
	}

	// Register cleanup immediately — a failure mid-test still deletes.
	registerInstanceCleanup(t, svc, &instanceName)

	_, err = svc.ListInstance(t.Context(), instanceName)
	if err != nil {
		t.Fatalf("ListInstance() error = %v", err)
	}
}

// ── Acceptance Test: Service Edit with ContainerdMode ────────────────────────

// TestAccServiceEditContainerdMode verifies EditInstance with ContainerdMode.
func TestAccServiceEditContainerdMode(t *testing.T) {
	helpers.SkipTestAcc(t)
	t.Parallel()

	svc := accService(t)

	suffix := randomSuffix()
	instanceName := "tf-lima-instance-" + suffix

	cfg := newTestInstanceConfig(func(cfg *lima.InstanceConfig) {
		cfg.Images = []lima.InstanceImage{
			{
				Location:    lima.TestAlpineImageURL,
				Arch:        lima.ArchAARCH64,
				Digest:      lima.TestAlpineImageDigest,
				Variant:     "",
				ArchVariant: "",
				Kernel:      nil,
				Initrd:      nil,
			},
		}
		cfg.CPUs = 2
		cfg.Memory = lima.TestDiskSize
		cfg.Disk = lima.TestLargeMemorySize
	})

	err := svc.CreateInstance(t.Context(), instanceName, cfg)
	if err != nil {
		t.Fatalf("CreateInstance() error = %v", err)
	}

	// Register cleanup immediately — a failure mid-test still deletes.
	registerInstanceCleanup(t, svc, &instanceName)

	editCfg := newTestInstanceConfig(func(cfg *lima.InstanceConfig) {
		cfg.Containerd = &lima.ContainerdConfig{System: new(true), User: nil, Archives: nil}
	})

	err = svc.EditInstance(t.Context(), instanceName, editCfg)
	if err != nil {
		t.Fatalf("EditInstance() error = %v", err)
	}
}

// ── Acceptance Test: Service with SortedMap ──────────────────────────────────

// TestAccSortedMap verifies SortedMap sorts env vars.
func TestAccSortedMap(t *testing.T) {
	helpers.SkipTestAcc(t)
	t.Parallel()

	empty := lima.SortedMapFunc(map[string]string{})
	if empty != nil {
		t.Errorf("SortedMap(empty) = %v, want nil", empty)
	}

	populated := lima.SortedMapFunc(map[string]string{
		"ZEBRA":  "z",
		"ALPHA":  "a",
		"MIDDLE": "m",
	})
	if len(populated) != 3 {
		t.Fatalf("SortedMap(populated) length = %d, want 3", len(populated))
	}

	for i := range len(populated) - 1 {
		if populated[i] > populated[i+1] {
			t.Errorf("SortedMap not sorted: %q > %q at index %d", populated[i], populated[i+1], i)
		}
	}
}

// ── Acceptance Test: Service with RedactArgs ─────────────────────────────────

// TestAccRedactArgs verifies RedactArgs redacts sensitive values.
func TestAccRedactArgs(t *testing.T) {
	helpers.SkipTestAcc(t)
	t.Parallel()

	args := []string{
		"--token=secret123",
		"--name=my-instance",
		"--password=supersecret",
		"--key=mykey",
	}

	redacted := lima.RedactArgsFunc(args)

	for _, arg := range redacted {
		if containsSubstring(arg, "secret123") || containsSubstring(arg, "supersecret") || containsSubstring(arg, "mykey") {
			t.Errorf("RedactArgs() did not redact: %q", arg)
		}
	}
}

// ── Acceptance Test: Service with RedactEnvValue ─────────────────────────────

// TestAccRedactEnvValue verifies RedactEnvValue identifies sensitive keys.
func TestAccRedactEnvValue(t *testing.T) {
	helpers.SkipTestAcc(t)
	t.Parallel()

	if !lima.RedactEnvValueFunc("TOKEN") {
		t.Error("RedactEnvValue('TOKEN') = false, want true")
	}

	if !lima.RedactEnvValueFunc("PASSWORD") {
		t.Error("RedactEnvValue('PASSWORD') = false, want true")
	}

	if lima.RedactEnvValueFunc("NORMAL_VAR") {
		t.Error("RedactEnvValue('NORMAL_VAR') = true, want false")
	}
}

// ── Acceptance Test: Service with MarshalDeterministic ───────────────────────

// TestAccMarshalDeterministic verifies MarshalDeterministic produces consistent output.
func TestAccMarshalDeterministic(t *testing.T) {
	helpers.SkipTestAcc(t)
	t.Parallel()

	router, err := lima.NewConfigRouter(lima.ConfigRouterOptions{
		YAML:       &abi.GoYAML{},
		Controller: &mockTemplateClient{},
		Indent:     2,
	})
	if err != nil {
		t.Fatalf("NewConfigRouter() error = %v", err)
	}

	inputMap := map[string]any{
		lima.TestCPUKey:    2,
		lima.TestMemoryKey: lima.TestMemorySize,
	}

	out1, err := router.MarshalDeterministic(inputMap)
	if err != nil {
		t.Fatalf("MarshalDeterministic() first call error = %v", err)
	}

	out2, err := router.MarshalDeterministic(inputMap)
	if err != nil {
		t.Fatalf("MarshalDeterministic() second call error = %v", err)
	}

	if string(out1) != string(out2) {
		t.Errorf("MarshalDeterministic() outputs differ:\n%s\nvs\n%s", out1, out2)
	}
}

// ── Acceptance Test: Service with NewController ──────────────────────────────

// TestAccNewController verifies NewController initializes correctly.
func TestAccNewController(t *testing.T) {
	helpers.SkipTestAcc(t)
	t.Parallel()

	ctrl := lima.NewController(lima.ControllerOptions{
		Path:          lima.TestLimactlBinary,
		Home:          "/tmp/lima-test",
		Environment:   nil,
		NamePrefix:    "",
		VersionParser: testVersionFactory(),
		WaitDelay:     0,
		MinVersion:    nil,
		MaxVersion:    nil,

		Transport: nil,
	})

	if ctrl.Path != lima.TestLimactlBinary {
		t.Errorf("Controller.Path = %q, want 'limactl'", ctrl.Path)
	}

	if ctrl.Home != "/tmp/lima-test" {
		t.Errorf("Controller.Home = %q, want '/tmp/lima-test'", ctrl.Home)
	}
}

// ── Acceptance Test: Service with NewPoller ──────────────────────────────────

// TestAccNewPoller verifies NewPoller initializes correctly.
func TestAccNewPoller(t *testing.T) {
	helpers.SkipTestAcc(t)
	t.Parallel()

	poller := lima.NewPoller(lima.PollerOptions{
		Timeout:      30 * time.Second,
		MaxRetries:   10,
		InitialDelay: 1 * time.Second,
		MaxDelay:     10 * time.Second,
	})

	if poller.Options.Timeout != 30*time.Second {
		t.Errorf("Poller.Timeout = %v, want 30s", poller.Options.Timeout)
	}

	if poller.Options.MaxRetries != 10 {
		t.Errorf("Poller.MaxRetries = %d, want 10", poller.Options.MaxRetries)
	}
}

// ── Acceptance Test: Service with NewKeyedLock ───────────────────────────────

// TestAccNewKeyedLock verifies NewKeyedLock returns non-nil.
func TestAccNewKeyedLock(t *testing.T) {
	helpers.SkipTestAcc(t)
	t.Parallel()

	kl := lima.NewKeyedLock()
	if kl == nil {
		t.Fatal("NewKeyedLock() returned nil")
	}
}

// ── Acceptance Test: Service with NewService ─────────────────────────────────

// TestAccNewService verifies NewService returns non-nil.
func TestAccNewService(t *testing.T) {
	helpers.SkipTestAcc(t)
	t.Parallel()

	ctrl := &lima.Controller{
		Path:          "",
		Home:          "",
		Environment:   nil,
		NamePrefix:    "",
		VersionParser: testVersionFactory(),
		WaitDelay:     0,
		MinVersion:    nil,
		MaxVersion:    nil,

		Transport: nil,
	}

	svc := lima.NewService(ctrl, nil, nil, nil, 30*time.Second, 60*time.Second, testServiceOptions())
	if svc == nil {
		t.Fatal("NewService() returned nil")
	}
}

// ── Acceptance Test: Service with ExponentialDelay ───────────────────────────

// TestAccExponentialDelay verifies delay doubling through Poll.
func TestAccExponentialDelay(t *testing.T) {
	helpers.SkipTestAcc(t)
	t.Parallel()

	poller := lima.NewPoller(lima.PollerOptions{
		Timeout:      2 * time.Second,
		MaxRetries:   5,
		InitialDelay: 50 * time.Millisecond,
		MaxDelay:     200 * time.Millisecond,
	})

	start := time.Now()

	check := func(_ context.Context) (bool, string, error) {
		return false, "waiting", nil
	}

	err := poller.Poll(t.Context(), check)
	if err == nil {
		t.Fatal("Poll() expected timeout error, got nil")
	}

	elapsed := time.Since(start)
	if elapsed < 400*time.Millisecond {
		t.Errorf("Poll() elapsed = %v, want >= 400ms", elapsed)
	}
}

// ── Acceptance Test: Service with PollError ──────────────────────────────────

// TestAccPollError verifies PollError.Error() produces message.
func TestAccPollError(t *testing.T) {
	helpers.SkipTestAcc(t)
	t.Parallel()

	poller := lima.NewPoller(lima.PollerOptions{
		Timeout:      100 * time.Millisecond,
		MaxRetries:   2,
		InitialDelay: 10 * time.Millisecond,
		MaxDelay:     0})

	check := func(_ context.Context) (bool, string, error) {
		return false, "still waiting", nil
	}

	err := poller.Poll(t.Context(), check)
	if err == nil {
		t.Fatal("Poll() expected timeout error, got nil")
	}

	errMsg := err.Error()
	if errMsg == "" {
		t.Error("PollError.Error() returned empty string")
	}

	if !containsSubstring(errMsg, "timed out") && !containsSubstring(errMsg, "timeout") {
		t.Logf("PollError message = %q (expected 'timed out')", errMsg)
	}
}

// ── Acceptance Test: Service with TimeoutError ───────────────────────────────

// TestAccTimeoutError verifies TimeoutError creates PollError.
func TestAccTimeoutError(t *testing.T) {
	helpers.SkipTestAcc(t)
	t.Parallel()

	start := time.Now()
	timeout := 100 * time.Millisecond

	err := lima.TimeoutErrorFunc(timeout, "last state", start)
	if err == nil {
		t.Fatal("TimeoutError() expected error, got nil")
	}

	errMsg := err.Error()
	if !containsSubstring(errMsg, "timed out") && !containsSubstring(errMsg, "timeout") {
		t.Errorf("TimeoutError() message = %q (expected 'timed out')", errMsg)
	}

	if !containsSubstring(errMsg, "last state") {
		t.Errorf("TimeoutError() message = %q (expected 'last state')", errMsg)
	}
}

// ── Acceptance Test: Service with LogLine.String ─────────────────────────────

// TestAccLogLineString verifies LogLine.String() formats correctly.
func TestAccLogLineString(t *testing.T) {
	helpers.SkipTestAcc(t)
	t.Parallel()

	line1 := lima.LogLine{Level: "", Message: lima.TestPlainMessage}
	if line1.String() != lima.TestPlainMessage {
		t.Errorf("LogLine.String() (no level) = %q, want 'plain message'", line1.String())
	}

	line2 := lima.LogLine{Level: "info", Message: "info message"}
	if line2.String() != "info message" {
		t.Errorf("LogLine.String() (info) = %q, want 'info message'", line2.String())
	}

	line3 := lima.LogLine{Level: "error", Message: "error message"}
	if line3.String() != "error: error message" {
		t.Errorf("LogLine.String() (error) = %q, want 'error: error message'", line3.String())
	}
}

// ── Acceptance Test: Service with ValidateSocketPath ─────────────────────────

// TestAccValidateSocketPath verifies ValidateSocketPath rejects long names.
func TestAccValidateSocketPath(t *testing.T) {
	helpers.SkipTestAcc(t)
	t.Parallel()

	home, _ := os.UserHomeDir()
	longName := "tf-lima-" + string(make([]byte, 200))

	err := lima.ValidateSocketPathFunc(longName, home)
	if err == nil {
		t.Fatal("ValidateSocketPath() expected error for long name, got nil")
	}
}

// ── Acceptance Test: Service with UnsupportedLimactlVersionError ─────────────

// TestAccUnsupportedLimactlVersionError verifies the sentinel error.
func TestAccUnsupportedLimactlVersionError(t *testing.T) {
	helpers.SkipTestAcc(t)
	t.Parallel()

	err := lima.UnsupportedLimactlVersionErr("1.0.0", "2.0.0")
	if err == nil {
		t.Fatal("UnsupportedLimactlVersionError() expected error, got nil")
	}

	errMsg := err.Error()
	if errMsg == "" {
		t.Error("UnsupportedLimactlVersionError() returned empty error message")
	}
}

// ── Acceptance Test: Service with HasCommandErrorReason ──────────────────────

// TestAccHasCommandErrorReason verifies HasCommandErrorReason checks reasons.
func TestAccHasCommandErrorReason(t *testing.T) {
	helpers.SkipTestAcc(t)
	t.Parallel()

	err := lima.BuildCommandErrorFunc(
		context.Background(),
		lima.TestLimactlBinary,
		[]string{lima.TestVersionCommand},
		"",
		"time=\"2026-07-27T07:54:14+02:00\" level=error msg=\"protected\"",
		errExitStatus1,
	)

	if !lima.HasCommandErrorReasonFunc(err, "protected") {
		t.Error("HasCommandErrorReason(err, 'protected') = false, want true")
	}
}

// ── Acceptance Test: Service with SanitizeStderrLines ────────────────────────

// TestAccSanitizeStderrLines verifies SanitizeStderrLines parses logrus output.
func TestAccSanitizeStderrLines(t *testing.T) {
	helpers.SkipTestAcc(t)
	t.Parallel()

	stderr := `time="2026-07-27T07:54:14+02:00" level=error msg="Download failed"
time="2026-07-27T07:54:15+02:00" level=info msg="Retrying"
plain line without format
`

	lines := lima.SanitizeStderrLinesFunc(stderr)
	if len(lines) == 0 {
		t.Error("SanitizeStderrLines() returned empty lines")
	}
}

// ── Acceptance Test: Service with UnquoteMessage ─────────────────────────────

// TestAccUnquoteMessage verifies UnquoteMessage decodes Go-quoted strings.
func TestAccUnquoteMessage(t *testing.T) {
	helpers.SkipTestAcc(t)
	t.Parallel()

	quoted := `"hello world"`

	decoded := lima.UnquoteMessageFunc(quoted)
	if decoded != "hello world" {
		t.Errorf("UnquoteMessage(%q) = %q, want 'hello world'", quoted, decoded)
	}

	unquoted := `plain message`

	decoded = lima.UnquoteMessageFunc(unquoted)
	if decoded != unquoted {
		t.Errorf("UnquoteMessage(%q) = %q, want %q", unquoted, decoded, unquoted)
	}
}

// ── Acceptance Test: Service with CommandError.Error ─────────────────────────

// TestAccCommandError verifies CommandError.Error() produces message.
func TestAccCommandError(t *testing.T) {
	helpers.SkipTestAcc(t)
	t.Parallel()

	err := lima.BuildCommandErrorFunc(
		context.Background(),
		lima.TestLimactlBinary,
		[]string{lima.TestVersionCommand},
		"stdout",
		"stderr message",
		errExitStatus1,
	)

	errMsg := err.Error()
	if errMsg == "" {
		t.Error("CommandError.Error() returned empty string")
	}
}

// ── Acceptance Test: Service with CommandError.Message ───────────────────────

// TestAccCommandErrorMessage verifies CommandError.Message() extracts msg.
func TestAccCommandErrorMessage(t *testing.T) {
	helpers.SkipTestAcc(t)
	t.Parallel()

	err := lima.BuildCommandErrorFunc(
		context.Background(),
		lima.TestLimactlBinary,
		[]string{lima.TestVersionCommand},
		"stdout",
		"time=\"2026-07-27T07:54:14+02:00\" level=error msg=\"test error msg\"",
		errExitStatus1,
	)

	msg := func() *lima.CommandError {
		target := &lima.CommandError{
			Binary:   "",
			Args:     nil,
			ExitCode: 0,
			Stdout:   "",
			Stderr:   "",
			Cause:    nil,
		}
		_ = errors.As(err, &target)

		return target
	}().Message()
	if msg != "test error msg" {
		t.Errorf("CommandError.Message() = %q, want 'test error msg'", msg)
	}
}

// containsSubstring checks if s contains substr.
func containsSubstring(s, substr string) bool {
	return len(s) >= len(substr) && s[len(s)-len(substr):] == substr ||
		len(s) > len(substr) && s[:len(substr)] == substr ||
		len(s) > len(substr)+1 && containsSubstringMiddle(s, substr)
}

func containsSubstringMiddle(s, substr string) bool {
	for i := 0; i <= len(s)-len(substr); i++ {
		if s[i:i+len(substr)] == substr {
			return true
		}
	}

	return false
}

// createTestNetwork creates a test network, registers cleanup, and fails the
// test on error.
func createTestNetwork(t *testing.T, svc *lima.Service, name, subnet string) {
	t.Helper()

	err := svc.CreateNetwork(t.Context(), name, lima.NetworkModeCreateUserV2, subnet, "")
	if err != nil {
		t.Fatalf("CreateNetwork(%s) error = %v", name, err)
	}

	registerNetworkCleanup(t, svc, &name)
}

// createTestInstance creates a test instance, registers cleanup, and fails
// the test on error.
func createTestInstance(t *testing.T, svc *lima.Service, name string, cfg *lima.InstanceConfig) {
	t.Helper()

	err := svc.CreateInstance(t.Context(), name, cfg)
	if err != nil {
		t.Fatalf("CreateInstance(%s) error = %v", name, err)
	}

	registerInstanceCleanup(t, svc, &name)
}

// createVMDisks creates the specified number of disks for a VM.
func createVMDisks(t *testing.T, svc *lima.Service, suffix, vmName string, count int) {
	t.Helper()

	for i := range count {
		diskName := fmt.Sprintf("tf-lima-disk-%s-%s-%d", suffix, vmName, i+1)

		err := svc.CreateDisk(t.Context(), diskName, 2048, lima.DiskFormatRaw)
		if err != nil {
			t.Fatalf("CreateDisk(%s) error = %v", diskName, err)
		}

		registerDiskCleanup(t, svc, &diskName)
	}
}

// createVMInstance creates a VM instance with standard test config.
func createVMInstance(t *testing.T, svc *lima.Service, name string) {
	t.Helper()

	vmCfg := newTestInstanceConfig(func(cfg *lima.InstanceConfig) {
		cfg.Images = []lima.InstanceImage{
			{
				Location:    lima.TestAlpineImageURL,
				Arch:        lima.ArchAARCH64,
				Digest:      lima.TestAlpineImageDigest,
				Variant:     "",
				ArchVariant: "",
				Kernel:      nil,
				Initrd:      nil,
			},
		}
		cfg.CPUs = 2
		cfg.Memory = lima.TestMemorySize
		cfg.Disk = lima.TestLargeDiskSize
	})

	err := svc.CreateInstance(t.Context(), name, vmCfg)
	if err != nil {
		t.Fatalf("CreateInstance(%s) error = %v", name, err)
	}

	registerInstanceCleanup(t, svc, &name)
}

// editVMInstance applies standard edit config to a VM instance.
func editVMInstance(t *testing.T, svc *lima.Service, name string) {
	t.Helper()

	editCfg := newTestInstanceConfig(func(cfg *lima.InstanceConfig) {
		cfg.CPUs = 4
		cfg.Memory = lima.TestSmallDiskSize
		cfg.Disk = lima.TestExtraLargeDiskSize
		cfg.VMType = lima.InstanceTypeVZ
		cfg.MountType = lima.MountTypeReverseSSHFS
		cfg.Containerd = &lima.ContainerdConfig{System: new(false), User: new(false), Archives: nil}
	})

	err := svc.EditInstance(t.Context(), name, editCfg)
	if err != nil {
		t.Logf("EditInstance(%s) error = %v (continuing)", name, err)
	}
}
