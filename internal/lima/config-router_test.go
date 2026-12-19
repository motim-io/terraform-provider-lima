package lima_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/motim/terraform-provider-lima/internal/abi"
	"github.com/motim/terraform-provider-lima/internal/helpers"
	"github.com/motim/terraform-provider-lima/internal/lima"
)

// defaultRouterOptions returns ConfigRouterOptions with default YAML implementation.
func defaultRouterOptions() lima.ConfigRouterOptions {
	return lima.ConfigRouterOptions{YAML: &abi.GoYAML{}, Controller: &mockTemplateClient{}, Indent: 2}
}

func TestNewConfigRouter_YAMLLoadError(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	_, err := lima.NewConfigRouter(lima.ConfigRouterOptions{YAML: nil, Controller: &mockTemplateClient{}, Indent: 2})
	if err == nil {
		t.Fatal("NewConfigRouter() expected error for nil YAML, got nil")
	}

	if !errors.Is(err, lima.ErrYAMLNotConfigured) {
		t.Errorf("NewConfigRouter() error = %v, want ErrYAMLNotConfigured", err)
	}
}

func TestNewConfigRouter_ControllerLoadError(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	_, err := lima.NewConfigRouter(lima.ConfigRouterOptions{
		YAML:       &abi.GoYAML{},
		Controller: nil,
		Indent:     2,
	})
	if err == nil {
		t.Fatal("NewConfigRouter() expected error for nil Controller, got nil")
	}

	if !errors.Is(err, lima.ErrControllerNotConfigured) {
		t.Errorf("NewConfigRouter() error = %v, want ErrControllerNotConfigured", err)
	}
}

// makeTestConfig returns an initialized InstanceConfig for tests.
// Override specific fields as needed: makeTestConfig().CPUs = 8.
func makeTestConfig() lima.InstanceConfig {
	cfg := new(lima.InstanceConfig)

	return *cfg
}

// ── Resolve ──────────────────────────────────────────────────────────

func TestResolve_TemplateOnly(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	router, _ := lima.NewConfigRouter(lima.ConfigRouterOptions{
		YAML:       &abi.GoYAML{},
		Indent:     2,
		Controller: &mockTemplateClient{},
	})
	cfg := makeTestConfig()
	cfg.Template = testTemplateName
	cfg.CPUs = 4
	cfg.Memory = testMemorySize

	resolved, err := router.Resolve(context.Background(), cfg)
	if err != nil {
		t.Fatalf("Resolve() error = %v", err)
	}

	if len(resolved.YAML) == 0 {
		t.Error("Resolve() empty YAML")
	}
}

func TestResolve_ConfigOnly(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	router, _ := lima.NewConfigRouter(defaultRouterOptions())
	cfg := makeTestConfig()
	cfg.Config = "cpus: 8\nmemory: 8GiB"

	resolved, err := router.Resolve(context.Background(), cfg)
	if err != nil {
		t.Fatalf("Resolve() error = %v", err)
	}

	if len(resolved.YAML) == 0 {
		t.Error("Resolve() empty YAML")
	}
}

func TestResolve_TemplateAndConfig(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	router, _ := lima.NewConfigRouter(lima.ConfigRouterOptions{
		YAML:       &abi.GoYAML{},
		Indent:     2,
		Controller: &mockTemplateClient{},
	})
	cfg := makeTestConfig()
	cfg.Template = testTemplateName
	cfg.Config = "cpus: 16"
	cfg.CPUs = 4

	resolved, err := router.Resolve(context.Background(), cfg)
	if err != nil {
		t.Fatalf("Resolve() error = %v", err)
	}

	if len(resolved.YAML) == 0 {
		t.Error("Resolve() empty YAML")
	}
}

func TestResolve_TypedOnly(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	router, _ := lima.NewConfigRouter(defaultRouterOptions())
	cfg := makeTestConfig()
	cfg.Images = []lima.InstanceImage{
		{
			Location:    lima.TestExampleImageURL,
			Arch:        lima.ArchAARCH64,
			Digest:      "lima.TestSha256ABC123",
			Variant:     "",
			ArchVariant: "",
			Kernel:      nil,
			Initrd:      nil,
		},
	}
	cfg.CPUs = 8
	cfg.Memory = "8GiB"
	cfg.Disk = lima.TestLargeDiskSize
	cfg.Arch = lima.ArchAARCH64
	cfg.VMType = lima.InstanceTypeVZ
	cfg.Protected = true
	cfg.Autostart = true
	cfg.Plain = new(true)
	cfg.MountType = lima.MountTypeVirtioFS
	cfg.Containerd = &lima.ContainerdConfig{System: new(true), User: nil, Archives: nil}

	resolved, err := router.Resolve(context.Background(), cfg)
	if err != nil {
		t.Fatalf("Resolve() error = %v", err)
	}

	if len(resolved.YAML) == 0 {
		t.Error("Resolve() empty YAML")
	}
}

func TestResolve_MergeArraysByName(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	router, _ := lima.NewConfigRouter(lima.ConfigRouterOptions{
		YAML:       &abi.GoYAML{},
		Indent:     2,
		Controller: &mockTemplateClient{},
	})
	cfg := makeTestConfig()
	cfg.Template = testTemplateName
	cfg.AdditionalDisks = []lima.AdditionalDisk{
		{
			Name:       testDiskName,
			Format:     new(true),
			FSType:     new("xfs"),
			FSArgs:     nil,
			Mount:      nil,
			MountPoint: nil,
		},
		{
			Name:       "backup",
			Format:     new(true),
			FSType:     new("ext4"),
			FSArgs:     nil,
			Mount:      nil,
			MountPoint: nil,
		},
	}

	resolved, err := router.Resolve(context.Background(), cfg)
	if err != nil {
		t.Fatalf("Resolve() error = %v", err)
	}

	if len(resolved.YAML) == 0 {
		t.Error("Resolve() empty YAML")
	}
}

func TestResolve_BuildFlags(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	router, _ := lima.NewConfigRouter(defaultRouterOptions())
	cfg := makeTestConfig()
	cfg.CPUs = 4
	cfg.Memory = testMemorySize
	cfg.Protected = true
	cfg.Autostart = true
	cfg.Plain = new(true)

	resolved, err := router.Resolve(context.Background(), cfg)
	if err != nil {
		t.Fatalf("Resolve() error = %v", err)
	}

	// Protected/autostart are applied as CLI side effects after create, not
	// as flags — Resolve only emits the override flags for the typed fields.
	if len(resolved.OverrideFlags) == 0 {
		t.Error("Resolve() empty OverrideFlags")
	}
}

func TestResolve_InvalidConfig(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	router, _ := lima.NewConfigRouter(defaultRouterOptions())
	cfg := makeTestConfig()
	cfg.Config = "invalid: [yaml: {{"

	_, err := router.Resolve(context.Background(), cfg)
	if err == nil {
		t.Fatal("Resolve() expected error, got nil")
	}
}

func TestResolve_LocalTemplate(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	templatePath := filepath.Join(tmpDir, "template.yaml")

	err := os.WriteFile(templatePath, []byte("cpus: 4\nmemory: 4GiB"), 0o600)
	if err != nil {
		t.Fatalf("failed to write template: %v", err)
	}

	router, _ := lima.NewConfigRouter(defaultRouterOptions())
	cfg := makeTestConfig()
	cfg.Template = templatePath

	resolved, err := router.Resolve(context.Background(), cfg)
	if err != nil {
		t.Fatalf("Resolve() error = %v", err)
	}

	if len(resolved.YAML) == 0 {
		t.Error("Resolve() empty YAML")
	}
}

// TestResolve_ConfigNullRemovesTemplateKey verifies the A5-B1 decision
// evidence: the `config` layer removes a template-contributed key with an
// explicit null, so a separate merge-last `config_overrides` layer is not
// required for that escape hatch. The typed layer stays empty here (no typed
// attribute set), so the config null survives to the final document.
func TestResolve_ConfigNullRemovesTemplateKey(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	templatePath := filepath.Join(tmpDir, "template.yaml")

	err := os.WriteFile(templatePath, []byte("cpus: 4\nmemory: 4GiB"), 0o600)
	if err != nil {
		t.Fatalf("failed to write template: %v", err)
	}

	router, _ := lima.NewConfigRouter(defaultRouterOptions())
	cfg := makeTestConfig()
	cfg.Template = templatePath
	cfg.Config = "cpus: null"

	resolved, err := router.Resolve(context.Background(), cfg)
	if err != nil {
		t.Fatalf("Resolve() error = %v", err)
	}

	yaml := string(resolved.YAML)

	if !strings.Contains(yaml, "cpus: null") {
		t.Errorf("Resolve() YAML = %q, want it to carry `cpus: null`", yaml)
	}

	if strings.Contains(yaml, "cpus: 4") {
		t.Errorf("Resolve() YAML = %q, want the template cpus removed", yaml)
	}

	if !strings.Contains(yaml, "memory: 4GiB") {
		t.Errorf("Resolve() YAML = %q, want the unrelated template key preserved", yaml)
	}
}

func TestResolve_LocalTemplate_NoReadPermission(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	templatePath := filepath.Join(tmpDir, "template.yaml")

	err := os.WriteFile(templatePath, []byte(testConfigCPUs), 0o600)
	if err != nil {
		t.Fatalf("failed to write template: %v", err)
	}

	// Remove read permission
	err = os.Chmod(templatePath, 0o000)
	if err != nil {
		t.Fatalf("failed to chmod: %v", err)
	}

	router, _ := lima.NewConfigRouter(defaultRouterOptions())
	cfg := makeTestConfig()
	cfg.Template = templatePath

	_, err = router.Resolve(context.Background(), cfg)
	if err == nil {
		t.Fatal("Resolve() expected error for unreadable template")
	}
}

func TestResolve_LocalTemplateNotFound(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	router, _ := lima.NewConfigRouter(defaultRouterOptions())
	cfg := makeTestConfig()
	cfg.Template = "/nonexistent/path/to/template.yaml"

	_, err := router.Resolve(context.Background(), cfg)
	if err == nil {
		t.Fatal("Resolve() expected error, got nil")
	}
}

// ── MergeMaps ────────────────────────────────────────────────────────

func TestMergeMaps_ArrayMergeByName(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	t.Run("sameNameMerge", mergeMapsSameNameMerge)
	t.Run("differentNamesKeepBoth", mergeMapsDifferentNamesKeepBoth)
	t.Run("addSrcElement", mergeMapsAddSrcElement)
	t.Run("fallbackNoName", mergeMapsFallbackNoName)
	t.Run("nestedObjectMerge", mergeMapsNestedObjectMerge)
	t.Run("nullRemovesKey", mergeMapsNullRemovesKey)
	t.Run("mapMergePreservesUnrelated", mergeMapsMapMergePreservesUnrelated)
	t.Run("emptyDstArrayReplaced", mergeMapsEmptyDstArrayReplaced)
	t.Run("deepNestedMerge", mergeMapsDeepNestedMerge)
}

func mergeMapsSameNameMerge(t *testing.T) {
	t.Helper()
	t.Parallel()

	dst := map[string]any{
		testMountsKey: []any{
			map[string]any{testNameKey: testHomeName, testDirKey: testMountHome, testWritableKey: false},
		},
	}
	src := map[string]any{
		testMountsKey: []any{
			map[string]any{testNameKey: testHomeName, testWritableKey: true},
		},
	}
	expected := map[string]any{
		testMountsKey: []any{
			map[string]any{testNameKey: testHomeName, testDirKey: testMountHome, testWritableKey: true},
		},
	}

	result := lima.MergeMapsFunc(dst, src)
	if !equalAny(result, expected) {
		t.Errorf("got %v, want %v", result, expected)
	}
}

func mergeMapsDifferentNamesKeepBoth(t *testing.T) {
	t.Helper()
	t.Parallel()

	dst := map[string]any{
		testMountsKey: []any{
			map[string]any{testNameKey: testHomeName, testDirKey: testMountHome, testWritableKey: false},
		},
	}
	src := map[string]any{
		testMountsKey: []any{
			map[string]any{testNameKey: testDownloadsName, testDirKey: testMountDownloads, testWritableKey: true},
		},
	}
	expected := map[string]any{
		testMountsKey: []any{
			map[string]any{testNameKey: testHomeName, testDirKey: testMountHome, testWritableKey: false},
			map[string]any{testNameKey: testDownloadsName, testDirKey: testMountDownloads, testWritableKey: true},
		},
	}

	result := lima.MergeMapsFunc(dst, src)
	if !equalAny(result, expected) {
		t.Errorf("got %v, want %v", result, expected)
	}
}

func mergeMapsAddSrcElement(t *testing.T) {
	t.Helper()
	t.Parallel()

	dst := map[string]any{
		testMountsKey: []any{
			map[string]any{testNameKey: testHomeName, testDirKey: testMountHome, testWritableKey: false},
		},
	}
	src := map[string]any{
		testMountsKey: []any{
			map[string]any{testNameKey: testHomeName, testWritableKey: true},
			map[string]any{testNameKey: testDownloadsName, testDirKey: testMountDownloads, testWritableKey: true},
		},
	}
	expected := map[string]any{
		testMountsKey: []any{
			map[string]any{testNameKey: testHomeName, testDirKey: testMountHome, testWritableKey: true},
			map[string]any{testNameKey: testDownloadsName, testDirKey: testMountDownloads, testWritableKey: true},
		},
	}

	result := lima.MergeMapsFunc(dst, src)
	if !equalAny(result, expected) {
		t.Errorf("got %v, want %v", result, expected)
	}
}

func mergeMapsFallbackNoName(t *testing.T) {
	t.Helper()
	t.Parallel()

	dst := map[string]any{
		testMountsKey: []any{
			map[string]any{testDirKey: testMountHome, testWritableKey: false},
		},
	}
	src := map[string]any{
		testMountsKey: []any{
			map[string]any{testDirKey: testMountHome, testWritableKey: true},
		},
	}
	expected := map[string]any{
		testMountsKey: []any{
			map[string]any{testDirKey: testMountHome, testWritableKey: true},
		},
	}

	result := lima.MergeMapsFunc(dst, src)
	if !equalAny(result, expected) {
		t.Errorf("got %v, want %v", result, expected)
	}
}

func mergeMapsNestedObjectMerge(t *testing.T) {
	t.Helper()
	t.Parallel()

	dst := map[string]any{
		testNetworksKey: []any{
			map[string]any{testNameKey: testNetworkName, testNetworkKey: "lima-0", "ipv4": "192.168.1.2/24"},
		},
	}
	src := map[string]any{
		testNetworksKey: []any{
			map[string]any{testNameKey: testNetworkName, "ipv6": "fd00::1/64"},
		},
	}
	expected := map[string]any{
		testNetworksKey: []any{
			map[string]any{
				testNameKey:    testNetworkName,
				testNetworkKey: "lima-0",
				"ipv4":         "192.168.1.2/24",
				"ipv6":         "fd00::1/64",
			},
		},
	}

	result := lima.MergeMapsFunc(dst, src)
	if !equalAny(result, expected) {
		t.Errorf("got %v, want %v", result, expected)
	}
}

func mergeMapsNullRemovesKey(t *testing.T) {
	t.Helper()
	t.Parallel()

	dst := map[string]any{
		testMountsKey: []any{
			map[string]any{testNameKey: testHomeName, testDirKey: testMountHome},
		},
	}
	src := map[string]any{
		testMountsKey: nil,
	}
	expected := map[string]any{
		testMountsKey: nil,
	}

	result := lima.MergeMapsFunc(dst, src)
	if !equalAny(result, expected) {
		t.Errorf("got %v, want %v", result, expected)
	}
}

func mergeMapsMapMergePreservesUnrelated(t *testing.T) {
	t.Helper()
	t.Parallel()

	dst := map[string]any{
		testCPUsKey:   4,
		testMemoryKey: testMemorySize,
		testMountsKey: []any{
			map[string]any{testNameKey: testHomeName, testDirKey: testMountHome},
		},
	}
	src := map[string]any{
		testCPUsKey: 8,
	}
	expected := map[string]any{
		testCPUsKey:   8,
		testMemoryKey: testMemorySize,
		testMountsKey: []any{
			map[string]any{testNameKey: testHomeName, testDirKey: testMountHome},
		},
	}

	result := lima.MergeMapsFunc(dst, src)
	if !equalAny(result, expected) {
		t.Errorf("got %v, want %v", result, expected)
	}
}

func mergeMapsEmptyDstArrayReplaced(t *testing.T) {
	t.Helper()
	t.Parallel()

	dst := map[string]any{
		testMountsKey: []any{},
	}
	src := map[string]any{
		testMountsKey: []any{
			map[string]any{testNameKey: testDiskName, testDirKey: testDataPath},
		},
	}
	expected := map[string]any{
		testMountsKey: []any{
			map[string]any{testNameKey: testDiskName, testDirKey: testDataPath},
		},
	}

	result := lima.MergeMapsFunc(dst, src)
	if !equalAny(result, expected) {
		t.Errorf("got %v, want %v", result, expected)
	}
}

func mergeMapsDeepNestedMerge(t *testing.T) {
	t.Helper()
	t.Parallel()

	dst := map[string]any{
		testDeepKey: map[string]any{
			testLevel1Key: map[string]any{
				testLevel2Key: map[string]any{"a": 1, "b": 2},
			},
		},
	}
	src := map[string]any{
		testDeepKey: map[string]any{
			testLevel1Key: map[string]any{
				testLevel2Key: map[string]any{"c": 3},
			},
		},
	}
	expected := map[string]any{
		testDeepKey: map[string]any{
			testLevel1Key: map[string]any{
				testLevel2Key: map[string]any{"a": 1, "b": 2, "c": 3},
			},
		},
	}

	result := lima.MergeMapsFunc(dst, src)
	if !equalAny(result, expected) {
		t.Errorf("got %v, want %v", result, expected)
	}
}

// ── ResolveBase ──────────────────────────────────────────────────────

func TestResolveBase_Empty(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	router, _ := lima.NewConfigRouter(defaultRouterOptions())
	cfg := makeTestConfig()

	doc, err := router.ResolveBase(context.Background(), cfg)
	if err != nil {
		t.Fatalf("ResolveBase() error = %v", err)
	}

	if len(doc) != 0 {
		t.Errorf("ResolveBase() expected empty doc, got %v", doc)
	}
}

func TestResolveBase_Template(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	router, _ := lima.NewConfigRouter(lima.ConfigRouterOptions{
		YAML:       &abi.GoYAML{},
		Indent:     2,
		Controller: &mockTemplateClient{},
	})
	cfg := makeTestConfig()
	cfg.Template = testTemplateName

	doc, err := router.ResolveBase(context.Background(), cfg)
	if err != nil {
		t.Fatalf("ResolveBase() error = %v", err)
	}

	if len(doc) == 0 {
		t.Error("ResolveBase() empty doc")
	}
}

func TestResolveBase_Config(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	router, _ := lima.NewConfigRouter(defaultRouterOptions())
	cfg := makeTestConfig()
	cfg.Config = "cpus: 4\nmemory: 8GiB"

	doc, err := router.ResolveBase(context.Background(), cfg)
	if err != nil {
		t.Fatalf("ResolveBase() error = %v", err)
	}

	if len(doc) == 0 {
		t.Error("ResolveBase() empty doc")
	}
}

func TestResolveBase_TemplateAndConfig(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	router, _ := lima.NewConfigRouter(lima.ConfigRouterOptions{
		YAML:       &abi.GoYAML{},
		Indent:     2,
		Controller: &mockTemplateClient{},
	})
	cfg := makeTestConfig()
	cfg.Template = testTemplateName
	cfg.Config = "cpus: 16"

	doc, err := router.ResolveBase(context.Background(), cfg)
	if err != nil {
		t.Fatalf("ResolveBase() error = %v", err)
	}

	if len(doc) == 0 {
		t.Error("ResolveBase() empty doc")
	}

	// Config should override template
	cpus, ok := doc[testCPUsKey].(uint64)
	if !ok {
		t.Fatalf("ResolveBase() cpus type = %T, want uint64", doc[testCPUsKey])
	}

	if cpus != 16 {
		t.Errorf("cpus = %v, want 16", cpus)
	}
}

// ── ParseMapping ─────────────────────────────────────────────────────

func TestParseMapping_Invalid(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	_, err := testRouter().ParseMapping("invalid: [yaml: {{", "test")
	if err == nil {
		t.Fatal("ParseMapping() expected error, got nil")
	}
}

func TestParseMapping_Empty(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	doc, err := testRouter().ParseMapping("", "test")
	if err != nil {
		t.Fatalf("ParseMapping() error = %v", err)
	}

	if len(doc) != 0 {
		t.Errorf("ParseMapping() expected empty doc, got %v", doc)
	}
}

func TestParseMapping_Scalar(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	_, err := testRouter().ParseMapping("just a string", "test")
	if err == nil {
		t.Fatal("ParseMapping() expected error for scalar, got nil")
	}
}

// ── ValidateYAML ─────────────────────────────────────────────────────

func TestValidateYAML_Invalid(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	err := testRouter().ValidateYAML([]byte("invalid: [yaml: {{"))
	if err == nil {
		t.Fatal("ValidateYAML() expected error, got nil")
	}
}

func TestValidateYAML_Scalar(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	err := testRouter().ValidateYAML([]byte("just a string"))
	if err == nil {
		t.Fatal("ValidateYAML() expected error for scalar, got nil")
	}
}

func TestValidateYAML_Valid(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	err := testRouter().ValidateYAML([]byte("cpus: 4\nmemory: 8GiB"))
	if err != nil {
		t.Fatalf("ValidateYAML() error = %v", err)
	}
}

// ── ConfiguresAnything ───────────────────────────────────────────────

func TestConfiguresAnything_Empty(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	if lima.ConfiguresAnythingFunc(map[string]any{}) {
		t.Error("lima.ConfiguresAnythingFunc() = true, want false for empty doc")
	}
}

func TestConfiguresAnything_NilValues(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	if lima.ConfiguresAnythingFunc(map[string]any{testKey: nil}) {
		t.Error("lima.ConfiguresAnythingFunc() = true, want false for nil values")
	}
}

func TestConfiguresAnything_HasValue(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	if !lima.ConfiguresAnythingFunc(map[string]any{testCPUsKey: 4}) {
		t.Error("lima.ConfiguresAnythingFunc() = false, want true")
	}
}

// ── ToTypedTree ──────────────────────────────────────────────────────

func TestToTypedTree_Empty(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	// Empty lima.InstanceConfig produces empty tree (all zero values filtered)
	tree, err := testRouter().ToTypedTree(makeTestConfig())
	if err != nil {
		t.Fatalf("ToTypedTree() error = %v", err)
	}

	if len(tree) != 0 {
		t.Errorf("ToTypedTree() len = %d, want 0", len(tree))
	}
}

func TestToTypedTree_WithValues(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	cfg := makeTestConfig()
	cfg.CPUs = 4
	cfg.Memory = testMemorySize
	cfg.Arch = lima.ArchAARCH64
	cfg.VMType = lima.InstanceTypeVZ
	cfg.Protected = true

	tree, err := testRouter().ToTypedTree(cfg)
	if err != nil {
		t.Fatalf("ToTypedTree() error = %v", err)
	}

	if len(tree) == 0 {
		t.Error("ToTypedTree() empty tree")
	}
}

// ── NormalizeValue ───────────────────────────────────────────────────

func TestNormalizeValue_MapStringAny(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	input := map[string]any{testKey: testValue}
	result := lima.NormalizeValueFunc(input)

	normalized, ok := result.(map[string]any)
	if !ok {
		t.Fatalf("lima.NormalizeValueFunc() not map[string]any, got %T", result)
	}

	if normalized["key"] != testValue {
		t.Errorf("lima.NormalizeValueFunc() key = %v, want value", normalized["key"])
	}
}

func TestNormalizeValue_MapAnyAny(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	input := map[any]any{any("key"): testValue}
	result := lima.NormalizeValueFunc(input)

	normalized, ok := result.(map[string]any)
	if !ok {
		t.Fatalf("lima.NormalizeValueFunc() not map[string]any, got %T", result)
	}

	if normalized["key"] != testValue {
		t.Errorf("lima.NormalizeValueFunc() key = %v, want value", normalized["key"])
	}
}

func TestNormalizeValue_Scalar(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	result := lima.NormalizeValueFunc(42)
	if result != 42 {
		t.Errorf("lima.NormalizeValueFunc() = %v, want 42", result)
	}
}

func TestNormalizeValue_Slice(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	input := []any{1, "two", map[string]any{"three": 3}}
	result := lima.NormalizeValueFunc(input)

	slice, ok := result.([]any)
	if !ok {
		t.Fatalf("lima.NormalizeValueFunc() not []any, got %T", result)
	}

	if len(slice) != 3 {
		t.Errorf("lima.NormalizeValueFunc() slice len = %d, want 3", len(slice))
	}
}

// ── DeepCopy ─────────────────────────────────────────────────────────

func TestDeepCopy_Map(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	input := map[string]any{lima.TestKey: testValue, "nested": map[string]any{"a": 1}}

	result, assertionOk := lima.DeepCopyFunc(input).(map[string]any)
	if !assertionOk {
		t.Fatalf("DeepCopy() returned %T, want map[string]any", lima.DeepCopyFunc(input))
	}

	// Verify it's a different map by mutating
	result["key"] = "changed"

	if input["key"] != testValue {
		t.Error("lima.DeepCopyFunc() returned same reference — mutation affected original")
	}

	if result["key"] != "changed" {
		t.Errorf("lima.DeepCopyFunc() key = %v, want changed", result["key"])
	}

	nested, assertionOk := result["nested"].(map[string]any)
	if !assertionOk {
		t.Fatal("DeepCopy() nested value is not map[string]any")
	}

	nested["a"] = 99

	originalNested, assertionOk := input["nested"].(map[string]any)
	if !assertionOk {
		t.Fatal("input nested value is not map[string]any")
	}

	if originalNested["a"] != 1 {
		t.Error("lima.DeepCopyFunc() shallow — nested mutation affected original")
	}
}

func TestDeepCopy_Slice(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	input := []any{1, "two", map[string]any{"three": 3}}

	result, assertionOk := lima.DeepCopyFunc(input).([]any)
	if !assertionOk {
		t.Fatalf("DeepCopy() returned %T, want []any", lima.DeepCopyFunc(input))
	}

	// Verify it's a different slice by mutating
	result[0] = 99

	if input[0] != 1 {
		t.Error("lima.DeepCopyFunc() returned same reference — mutation affected original")
	}

	slice := result

	if len(slice) != 3 {
		t.Errorf("lima.DeepCopyFunc() slice len = %d, want 3", len(slice))
	}

	// Verify nested map is deep-copied
	nested, assertionOk := slice[2].(map[string]any)
	if !assertionOk {
		t.Fatal("DeepCopy() slice element is not map[string]any")
	}

	nested["three"] = 99

	inputElem, assertionOk := input[2].(map[string]any)
	if !assertionOk {
		t.Fatal("input[2] is not map[string]any")
	}

	if inputElem["three"] != 3 {
		t.Error("lima.DeepCopyFunc() shallow — nested mutation affected original")
	}
}

func TestDeepCopy_Scalar(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	result := lima.DeepCopyFunc(testStringType)
	if result != testStringType {
		t.Errorf("lima.DeepCopyFunc() = %v, want string", result)
	}
}

// ── BuildSrcByName ───────────────────────────────────────────────────

func TestBuildSrcByName(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	src := []any{
		map[string]any{testNameKey: "a", testValue: 1},
		map[string]any{testNameKey: "b", testValue: 2},
	}

	srcByName, orderedNames := lima.BuildSrcByNameFunc(src)

	if len(srcByName) != 2 {
		t.Errorf("lima.BuildSrcByNameFunc() map len = %d, want 2", len(srcByName))
	}

	if len(orderedNames) != 2 {
		t.Errorf("lima.BuildSrcByNameFunc() ordered len = %d, want 2", len(orderedNames))
	}

	if orderedNames[0] != "a" || orderedNames[1] != "b" {
		t.Errorf("lima.BuildSrcByNameFunc() ordered = %v, want [a b]", orderedNames)
	}
}

func TestBuildSrcByName_NoName(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	src := []any{
		map[string]any{testValue: 1},
		map[string]any{testValue: 2},
	}

	srcByName, orderedNames := lima.BuildSrcByNameFunc(src)

	// Elements without testNameKey are indexed with "" key — second overwrites first
	if len(srcByName) != 1 {
		t.Errorf("lima.BuildSrcByNameFunc() map len = %d, want 1", len(srcByName))
	}

	if len(orderedNames) != 0 {
		t.Errorf("lima.BuildSrcByNameFunc() ordered = %v, want empty", orderedNames)
	}
}

// ── MergeSlice ───────────────────────────────────────────────────────

func TestMergeSlice_NoNameFallback(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	dst := []any{map[string]any{testDirKey: testMountHome}}
	src := []any{map[string]any{testDirKey: testDataPath}}

	result := lima.MergeSliceFunc(dst, src)

	// Without name, src replaces dst
	if len(result) != 1 {
		t.Errorf("lima.MergeSliceFunc() len = %d, want 1", len(result))
	}
}

func TestMergeSlice_SameName(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	dst := []any{map[string]any{testNameKey: testHomeName, testDirKey: testMountHome, testWritableKey: false}}
	src := []any{map[string]any{testNameKey: testHomeName, testWritableKey: true}}

	result := lima.MergeSliceFunc(dst, src)

	if len(result) != 1 {
		t.Errorf("lima.MergeSliceFunc() len = %d, want 1", len(result))
	}

	elem, ok := result[0].(map[string]any)
	if !ok {
		t.Fatalf("MergeSlice() returned %T, want map[string]any", result[0])
	}

	if elem[testDirKey] != testMountHome {
		t.Errorf("lima.MergeSliceFunc() dir = %v, want /home", elem[testDirKey])
	}

	if elem[testWritableKey] != true {
		t.Errorf("lima.MergeSliceFunc() writable = %v, want true", elem[testWritableKey])
	}
}

func TestMergeSlice_DifferentNames(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	dst := []any{map[string]any{testNameKey: testHomeName, testDirKey: testMountHome}}
	src := []any{map[string]any{testNameKey: testDiskName, testDirKey: testDataPath}}

	result := lima.MergeSliceFunc(dst, src)

	if len(result) != 2 {
		t.Errorf("lima.MergeSliceFunc() len = %d, want 2", len(result))
	}
}

func TestMergeSlice_NonMapElement(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	// src has a non-map element — should be skipped (continue path)
	dst := []any{map[string]any{testNameKey: "a", testValue: 1}}
	src := []any{42, map[string]any{testNameKey: "a", testValue: 2}}

	result := lima.MergeSliceFunc(dst, src)

	if len(result) != 1 {
		t.Errorf("lima.MergeSliceFunc() len = %d, want 1", len(result))
	}

	elem, ok := result[0].(map[string]any)
	if !ok {
		t.Fatalf("MergeSlice() returned %T, want map[string]any", result[0])
	}

	if elem[testValue] != 2 {
		t.Errorf("elem value = %v, want 2", elem[testValue])
	}
}

// ── MergeDstOverSrc ──────────────────────────────────────────────────

func TestMergeDstOverSrc_NonMapElement(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	dst := []any{42, testStringType, map[string]any{testNameKey: "a", testValue: 1}}
	srcByName := map[string]any{"a": map[string]any{testValue: 2}}
	matched := make(map[string]bool)

	result := lima.MergeDstOverSrcFunc(dst, srcByName, matched)

	if len(result) != 3 {
		t.Errorf("lima.MergeDstOverSrcFunc() len = %d, want 3", len(result))
	}

	// Non-map elements should be deep-copied as-is
	if result[0] != 42 {
		t.Errorf("result[0] = %v, want 42", result[0])
	}

	if result[1] != testStringType {
		t.Errorf("result[1] = %v, want string", result[1])
	}

	// Map element should be merged
	merged, ok := result[2].(map[string]any)
	if !ok {
		t.Fatalf("MergeDstOverSrc() returned %T, want map[string]any", result[2])
	}

	if merged[testValue] != 2 {
		t.Errorf("merged value = %v, want 2", merged[testValue])
	}

	if !matched["a"] {
		t.Error("matched['a'] should be true")
	}
}

func TestMergeDstOverSrc_SrcNotMap(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	dst := []any{map[string]any{testNameKey: "a", testValue: 1}}
	// srcByName has a non-map value for "a"
	srcByName := map[string]any{"a": "not a map"}
	matched := make(map[string]bool)

	result := lima.MergeDstOverSrcFunc(dst, srcByName, matched)

	if len(result) != 1 {
		t.Errorf("lima.MergeDstOverSrcFunc() len = %d, want 1", len(result))
	}

	// When src element is not a map, dst element should be deep-copied
	elem, ok := result[0].(map[string]any)
	if !ok {
		t.Fatalf("MergeDstOverSrc() returned %T, want map[string]any", result[0])
	}

	if elem[testValue] != 1 {
		t.Errorf("elem value = %v, want 1", elem[testValue])
	}

	if !matched["a"] {
		t.Error("matched['a'] should be true")
	}
}

func TestMergeDstOverSrc_NoMatch(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	dst := []any{map[string]any{testNameKey: "a", testValue: 1}}
	srcByName := map[string]any{"b": map[string]any{testValue: 2}}
	matched := make(map[string]bool)

	result := lima.MergeDstOverSrcFunc(dst, srcByName, matched)

	if len(result) != 1 {
		t.Errorf("lima.MergeDstOverSrcFunc() len = %d, want 1", len(result))
	}

	// Dst element with no src match should be deep-copied
	elem, ok := result[0].(map[string]any)
	if !ok {
		t.Fatalf("MergeDstOverSrc() returned %T, want map[string]any", result[0])
	}

	if elem[testValue] != 1 {
		t.Errorf("elem value = %v, want 1", elem[testValue])
	}

	if matched["a"] {
		t.Error("matched['a'] should be false")
	}
}

// ── mockTemplateClient ───────────────────────────────────────────────

type mockTemplateClient struct{}

func (m *mockTemplateClient) ResolveTemplate(_ context.Context, _ string) (lima.Template, error) {
	return lima.Template{
		Images: []lima.TemplateImage{
			{Location: "https://example.com/image.qcow2", Arch: testArchX86_64, Digest: "", Variant: "", ArchVariant: ""},
		},
	}, nil
}

// ── DocImages ────────────────────────────────────────────────────────

func TestDocImages_WithImages(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	doc := map[string]any{
		lima.TestImagesKey: []any{
			map[string]any{lima.TestLocationKey: "https://example.com/img.qcow2", "Arch": testArchX86_64},
		},
	}

	imgs := lima.DocImagesFunc(doc)
	if imgs == nil {
		t.Fatal("lima.DocImagesFunc() returned nil, want images slice")
	}

	if len(imgs) != 1 {
		t.Errorf("lima.DocImagesFunc() len = %d, want 1", len(imgs))
	}
}

func TestDocImages_Absent(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	doc := map[string]any{
		testCPUsKey: 4,
	}

	imgs := lima.DocImagesFunc(doc)
	if imgs != nil {
		t.Errorf("lima.DocImagesFunc() = %v, want nil", imgs)
	}
}

func TestDocImages_WrongType(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	doc := map[string]any{
		lima.TestImagesKey: "not a slice",
	}

	imgs := lima.DocImagesFunc(doc)
	if imgs != nil {
		t.Errorf("lima.DocImagesFunc() = %v, want nil", imgs)
	}
}

// ── ToTypedTree ──────────────────────────────────────────────────────

func TestToTypedTree_AllZero(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	// All zero-value lima.InstanceConfig should produce empty tree (zero values filtered)
	cfg := makeTestConfig()

	tree, err := testRouter().ToTypedTree(cfg)
	if err != nil {
		t.Fatalf("ToTypedTree() error = %v", err)
	}

	if len(tree) != 0 {
		t.Errorf("ToTypedTree() len = %d, want 0 (all zero values filtered)", len(tree))
	}
}

func TestToTypedTree_NilInput(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	_, err := testRouter().ToTypedTree(nil)
	if err == nil {
		t.Fatal("ToTypedTree() expected error for nil input")
	}
}

// ── MarshalDeterministic ─────────────────────────────────────────────

func TestMarshalDeterministic_SortedKeys(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	doc := map[string]any{
		"zebra":  "last",
		"apple":  "first",
		"middle": true,
	}

	out, err := testRouter().MarshalDeterministic(doc)
	if err != nil {
		t.Fatalf("MarshalDeterministic() error = %v", err)
	}

	// Keys should be sorted: apple, middle, zebra
	yamlStr := string(out)
	applePos := strings.Index(yamlStr, "apple")
	middlePos := strings.Index(yamlStr, "middle")
	zebraPos := strings.Index(yamlStr, "zebra")

	if applePos >= middlePos {
		t.Error("MarshalDeterministic() keys not sorted: apple should come before middle")
	}

	if middlePos >= zebraPos {
		t.Error("MarshalDeterministic() keys not sorted: middle should come before zebra")
	}
}

// ── resolveLimaTemplate ──────────────────────────────────────────────

func TestResolveLimaTemplate_NoImages(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	client := &mockTemplateClientNoImages{}
	router, _ := lima.NewConfigRouter(lima.ConfigRouterOptions{YAML: &abi.GoYAML{}, Indent: 2, Controller: client})
	cfg := makeTestConfig()
	cfg.Template = testTemplateName

	doc, err := router.ResolveBase(context.Background(), cfg)
	if err != nil {
		t.Fatalf("ResolveBase() error = %v", err)
	}

	if len(doc) == 0 {
		t.Error("ResolveBase() empty doc")
	}

	// Should have base but no images
	if _, hasBase := doc["base"]; !hasBase {
		t.Error("ResolveBase() missing base key")
	}

	if _, hasImages := doc[lima.TestImagesKey]; hasImages {
		t.Error("ResolveBase() should not have images key")
	}
}

// ── mockTemplateClientNoImages ───────────────────────────────────────

type mockTemplateClientNoImages struct{}

func (m *mockTemplateClientNoImages) ResolveTemplate(_ context.Context, _ string) (lima.Template, error) {
	return lima.Template{
		Images: []lima.TemplateImage{},
	}, nil
}

// ── mockTemplateClientError ──────────────────────────────────────────

type mockTemplateClientError struct{}

func (m *mockTemplateClientError) ResolveTemplate(_ context.Context, _ string) (lima.Template, error) {
	return lima.Template{}, errMockTemplateResolution
}

func TestResolveLimaTemplate_ClientError(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	router, _ := lima.NewConfigRouter(lima.ConfigRouterOptions{
		YAML:       &abi.GoYAML{},
		Indent:     2,
		Controller: &mockTemplateClientError{},
	})
	cfg := makeTestConfig()
	cfg.Template = testTemplateName

	_, err := router.ResolveBase(context.Background(), cfg)
	if err == nil {
		t.Fatal("ResolveBase() expected error for failing client")
	}
}

// ── IsZero / FilterZeroValues ────────────────────────────────────────

func TestIsZero_Int(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tests := []struct {
		name  string
		value any
		want  bool
	}{
		{"int0", int(0), true},
		{"int42", int(42), false},
		{"int8_0", int8(0), true},
		{"int8_42", int8(42), false},
		{"int16_0", int16(0), true},
		{"int16_42", int16(42), false},
		{"int32_0", int32(0), true},
		{"int32_42", int32(42), false},
		{"int64_0", int64(0), true},
		{"int64_42", int64(42), false},
		{"uint_0", uint(0), true},
		{"uint_42", uint(42), false},
		{"uint8_0", uint8(0), true},
		{"uint8_42", uint8(42), false},
		{"uint16_0", uint16(0), true},
		{"uint16_42", uint16(42), false},
		{"uint32_0", uint32(0), true},
		{"uint32_42", uint32(42), false},
		{"uint64_0", uint64(0), true},
		{"uint64_42", uint64(42), false},
		{"float32_0", float32(0), true},
		{"float32_42", float32(42), false},
		{"float64_0", float64(0), true},
		{"float64_42", float64(42), false},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			got := helpers.IsZero(testCase.value)
			if got != testCase.want {
				t.Errorf("helpers.IsZero(%v) = %v, want %v", testCase.value, got, testCase.want)
			}
		})
	}
}

func TestIsZero_String(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	if !helpers.IsZero("") {
		t.Error("helpers.IsZero(\"\") = false, want true")
	}

	if helpers.IsZero(testHello) {
		t.Error("helpers.IsZero(\"hello\") = true, want false")
	}
}

func TestIsZero_Bool(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	if !helpers.IsZero(false) {
		t.Error("helpers.IsZero(false) = false, want true")
	}

	if helpers.IsZero(true) {
		t.Error("helpers.IsZero(true) = true, want false")
	}
}

func TestIsZero_Map(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	if !helpers.IsZero(map[string]any{}) {
		t.Error("helpers.IsZero(empty map) = false, want true")
	}

	if helpers.IsZero(map[string]any{"key": testValue}) {
		t.Error("helpers.IsZero(non-empty map) = true, want false")
	}
}

func TestIsZero_Slice(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	if !helpers.IsZero([]any{}) {
		t.Error("helpers.IsZero(empty slice) = false, want true")
	}

	if helpers.IsZero([]any{1, 2}) {
		t.Error("helpers.IsZero(non-empty slice) = true, want false")
	}
}

func TestIsZero_Nil(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	if !helpers.IsZero(nil) {
		t.Error("helpers.IsZero(nil) = false, want true")
	}
}

func TestFilterZeroValues(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	input := map[string]any{
		testCPUsKey:   0,
		testMemoryKey: "",
		"protected":   false,
		testNameKey:   "test",
		"count":       4,
		"tags":        []any{"a", "b"},
		"emptyMap":    map[string]any{},
		"emptySlice":  []any{},
		"nilVal":      nil,
	}

	result := lima.FilterZeroValuesFunc(input)

	if len(result) != 3 {
		t.Errorf("lima.FilterZeroValuesFunc() len = %d, want 3", len(result))
	}

	for key, expected := range map[string]any{testNameKey: "test", "count": 4, "tags": []any{"a", "b"}} {
		val, ok := result[key]
		if !ok {
			t.Errorf("lima.FilterZeroValuesFunc() missing key %q", key)

			continue
		}

		if !equalAny(val, expected) {
			t.Errorf("lima.FilterZeroValuesFunc(%q) = %v, want %v", key, val, expected)
		}
	}

	for _, skip := range []string{testCPUsKey, testMemoryKey, "protected", "emptyMap", "emptySlice", "nilVal"} {
		if _, ok := result[skip]; ok {
			t.Errorf("lima.FilterZeroValuesFunc() should have filtered %q", skip)
		}
	}
}

// ── test helpers ─────────────────────────────────────────────────────

// testRouter returns a ConfigRouter with the default YAML implementation.
func testRouter() *lima.ConfigRouter {
	router, err := lima.NewConfigRouter(defaultRouterOptions())
	if err != nil {
		panic(err)
	}

	return router
}

// ── mockYAML ─────────────────────────────────────────────────────────

type mockYAML struct {
	marshalErr            error
	unmarshalErr          error
	marshalWithOptionsErr error
}

func (m *mockYAML) Marshal(v any) ([]byte, error) {
	if m.marshalErr != nil {
		return nil, m.marshalErr
	}

	data, err := abi.GoYAML{}.Marshal(v)
	if err != nil {
		return nil, fmt.Errorf("marshal delegate: %w", err)
	}

	return data, nil
}

func (m *mockYAML) Unmarshal(data []byte, v any) error {
	if m.unmarshalErr != nil {
		return m.unmarshalErr
	}

	err := abi.GoYAML{}.Unmarshal(data, v)
	if err != nil {
		return fmt.Errorf("unmarshal delegate: %w", err)
	}

	return nil
}

func (m *mockYAML) MarshalWithOptions(v any, opts ...any) ([]byte, error) {
	if m.marshalWithOptionsErr != nil {
		return nil, m.marshalWithOptionsErr
	}

	result, err := abi.GoYAML{}.MarshalWithOptions(v, opts...)
	if err != nil {
		return nil, fmt.Errorf("marshal options delegate: %w", err)
	}

	return result, nil
}

func (m *mockYAML) Indent(n int) any { return abi.GoYAML{}.Indent(n) }
func (m *mockYAML) UseLiteralStyleIfMultiline(v bool) any {
	return abi.GoYAML{}.UseLiteralStyleIfMultiline(v)
}
func (m *mockYAML) ToMapSlice(m2 map[string]any) any { return abi.GoYAML{}.ToMapSlice(m2) }

func TestToTypedTree_MarshalError(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	router, _ := lima.NewConfigRouter(lima.ConfigRouterOptions{YAML: &mockYAML{
		marshalErr:            errMockMarshal,
		unmarshalErr:          nil,
		marshalWithOptionsErr: nil,
	}, Indent: 2, Controller: &mockTemplateClient{}})

	cfg := makeTestConfig()
	cfg.CPUs = 4

	_, err := router.ToTypedTree(cfg)
	if err == nil {
		t.Fatal("ToTypedTree() expected error")
	}

	if !strings.Contains(err.Error(), "marshal typed config") {
		t.Errorf("ToTypedTree() error = %v, want 'marshal typed config'", err)
	}
}

func TestToTypedTree_UnmarshalError(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	router, _ := lima.NewConfigRouter(lima.ConfigRouterOptions{YAML: &mockYAML{
		marshalErr:            nil,
		unmarshalErr:          errMockUnmarshal,
		marshalWithOptionsErr: nil,
	}, Indent: 2, Controller: &mockTemplateClient{}})

	cfg := makeTestConfig()
	cfg.CPUs = 4

	_, err := router.ToTypedTree(cfg)
	if err == nil {
		t.Fatal("ToTypedTree() expected error")
	}

	if !strings.Contains(err.Error(), "unmarshal typed config") {
		t.Errorf("ToTypedTree() error = %v, want 'unmarshal typed config'", err)
	}
}

func TestApplyOverrides_MarshalError(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	router, _ := lima.NewConfigRouter(lima.ConfigRouterOptions{YAML: &mockYAML{
		marshalErr:            errMockMarshal,
		unmarshalErr:          nil,
		marshalWithOptionsErr: nil,
	}, Indent: 2, Controller: &mockTemplateClient{}})
	doc := map[string]any{testCPUsKey: 4}

	cfg := makeTestConfig()
	cfg.CPUs = 8

	err := router.ApplyOverrides(cfg, &doc)
	if err == nil {
		t.Fatal("ApplyOverrides() expected error")
	}

	if !strings.Contains(err.Error(), "encoding typed attributes") {
		t.Errorf("ApplyOverrides() error = %v, want 'encoding typed attributes'", err)
	}
}

func TestMarshalDeterministic_Error(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	router, _ := lima.NewConfigRouter(lima.ConfigRouterOptions{YAML: &mockYAML{
		marshalErr:            nil,
		unmarshalErr:          nil,
		marshalWithOptionsErr: errMockMarshalOpts,
	}, Indent: 2, Controller: &mockTemplateClient{}})

	_, err := router.MarshalDeterministic(map[string]any{testCPUsKey: 4})
	if err == nil {
		t.Fatal("MarshalDeterministic() expected error")
	}

	if !strings.Contains(err.Error(), "serialising Lima configuration") {
		t.Errorf("MarshalDeterministic() error = %v, want 'serialising Lima configuration'", err)
	}
}

func TestParseMapping_UnmarshalError(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	router, _ := lima.NewConfigRouter(lima.ConfigRouterOptions{YAML: &mockYAML{
		marshalErr:            nil,
		unmarshalErr:          errMockUnmarshal,
		marshalWithOptionsErr: nil,
	}, Indent: 2, Controller: &mockTemplateClient{}})

	_, err := router.ParseMapping(testConfigCPUs, "config")
	if err == nil {
		t.Fatal("ParseMapping() expected error")
	}

	if !strings.Contains(err.Error(), "config:") {
		t.Errorf("ParseMapping() error = %v, want 'config:'", err)
	}
}

func TestValidateYAML_UnmarshalError(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	router, _ := lima.NewConfigRouter(lima.ConfigRouterOptions{YAML: &mockYAML{
		marshalErr:            nil,
		unmarshalErr:          errMockUnmarshal,
		marshalWithOptionsErr: nil,
	}, Indent: 2, Controller: &mockTemplateClient{}})

	err := router.ValidateYAML([]byte(testConfigCPUs))
	if err == nil {
		t.Fatal("ValidateYAML() expected error")
	}

	if !strings.Contains(err.Error(), "invalid YAML") {
		t.Errorf("ValidateYAML() error = %v, want 'invalid YAML'", err)
	}
}

func TestResolve_ApplyOverridesError(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	router, _ := lima.NewConfigRouter(lima.ConfigRouterOptions{YAML: &mockYAML{
		marshalErr:            errMockMarshal,
		unmarshalErr:          nil,
		marshalWithOptionsErr: nil,
	}, Indent: 2, Controller: &mockTemplateClient{}})
	cfg := makeTestConfig()
	cfg.Config = testConfigCPUs

	_, err := router.Resolve(context.Background(), cfg)
	if err == nil {
		t.Fatal("Resolve() expected error")
	}

	if !strings.Contains(err.Error(), "encoding typed attributes") {
		t.Errorf("Resolve() error = %v, want 'encoding typed attributes'", err)
	}
}

func TestResolve_MarshalDeterministicError(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	router, _ := lima.NewConfigRouter(lima.ConfigRouterOptions{YAML: &mockYAML{
		marshalErr:            nil,
		unmarshalErr:          nil,
		marshalWithOptionsErr: errMockMarshalOpts,
	}, Indent: 2, Controller: &mockTemplateClient{}})
	cfg := makeTestConfig()
	cfg.Config = testConfigCPUs

	_, err := router.Resolve(context.Background(), cfg)
	if err == nil {
		t.Fatal("Resolve() expected error")
	}

	if !strings.Contains(err.Error(), "serialising Lima configuration") {
		t.Errorf("Resolve() error = %v, want 'serialising Lima configuration'", err)
	}
}

func TestResolve_ValidateYAMLError(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	// Resolve flow — Unmarshal calls:
	// 1. ResolveBase → ParseMapping (config YAML)
	// 2. ApplyOverrides → ToTypedTree (typed tree)
	// 3. MarshalDeterministic → MarshalWithOptions (no Unmarshal)
	// 4. ValidateYAML → Unmarshal ← falha aqui
	callCount := 0
	failingUnmarshal := &statefulYAML{
		unmarshalFn: func(data []byte, output any) error {
			callCount++

			if callCount >= 3 {
				return errMockValidate
			}

			return abi.GoYAML{}.Unmarshal(data, output)
		},
	}

	router, _ := lima.NewConfigRouter(lima.ConfigRouterOptions{
		YAML:       failingUnmarshal,
		Controller: &mockTemplateClient{},
		Indent:     2,
	})
	cfg := makeTestConfig()
	cfg.Config = testConfigCPUs

	_, err := router.Resolve(context.Background(), cfg)
	if err == nil {
		t.Fatal("Resolve() expected error")
	}

	if !strings.Contains(err.Error(), "invalid YAML") {
		t.Errorf("Resolve() error = %v, want 'invalid YAML'", err)
	}
}

func TestToOrdered_Map(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	router, _ := lima.NewConfigRouter(defaultRouterOptions())

	result := router.ToOrdered(map[string]any{testKey: testValue})

	// map[string]any → yaml.MapSlice (which is []yaml.MapEntry, implements []any via interface)
	if result == nil {
		t.Fatal("ToOrdered() result is nil")
	}
}

func TestToOrdered_Slice(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	router, _ := lima.NewConfigRouter(defaultRouterOptions())

	input := []any{map[string]any{testKey: testValue}, testValue, 42}
	result := router.ToOrdered(input)

	slice, ok := result.([]any)
	if !ok {
		t.Fatalf("ToOrdered() result type = %T, want []any", result)
	}

	if len(slice) != 3 {
		t.Fatalf("ToOrdered() slice length = %d, want 3", len(slice))
	}

	if slice[0] == nil {
		t.Fatal("ToOrdered() slice[0] is nil")
	}

	if slice[1] != testValue {
		t.Errorf("ToOrdered() slice[1] = %v, want %v", slice[1], testValue)
	}

	if slice[2] != 42 {
		t.Errorf("ToOrdered() slice[2] = %v, want 42", slice[2])
	}
}

func TestToOrdered_Scalar(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	router, _ := lima.NewConfigRouter(defaultRouterOptions())

	result := router.ToOrdered(testHello)

	if result != testHello {
		t.Errorf("ToOrdered() = %v, want 'hello'", result)
	}
}

// statefulYAML delegates to GoYAML but allows custom Unmarshal behavior.
type statefulYAML struct {
	unmarshalFn func(data []byte, v any) error
}

func (s *statefulYAML) Marshal(v any) ([]byte, error) {
	data, err := abi.GoYAML{}.Marshal(v)
	if err != nil {
		return nil, fmt.Errorf("marshal delegate: %w", err)
	}

	return data, nil
}

func (s *statefulYAML) Unmarshal(data []byte, v any) error {
	if s.unmarshalFn != nil {
		return s.unmarshalFn(data, v)
	}

	err := abi.GoYAML{}.Unmarshal(data, v)
	if err != nil {
		return fmt.Errorf("unmarshal delegate: %w", err)
	}

	return nil
}

func (s *statefulYAML) MarshalWithOptions(v any, opts ...any) ([]byte, error) {
	result, err := abi.GoYAML{}.MarshalWithOptions(v, opts...)
	if err != nil {
		return nil, fmt.Errorf("marshal options delegate: %w", err)
	}

	return result, nil
}

func (s *statefulYAML) Indent(n int) any { return abi.GoYAML{}.Indent(n) }
func (s *statefulYAML) UseLiteralStyleIfMultiline(v bool) any {
	return abi.GoYAML{}.UseLiteralStyleIfMultiline(v)
}
func (s *statefulYAML) ToMapSlice(m2 map[string]any) any { return abi.GoYAML{}.ToMapSlice(m2) }

func equalAny(actual, expected any) bool {
	if isMap(actual) && isMap(expected) {
		aMap, assertionOk := actual.(map[string]any)

		bMap, assertionOk2 := expected.(map[string]any)
		if !assertionOk || !assertionOk2 {
			return false
		}

		return equalMaps(aMap, bMap)
	}

	if isSlice(actual) && isSlice(expected) {
		aSlice, assertionOk := actual.([]any)

		bSlice, assertionOk2 := expected.([]any)
		if !assertionOk || !assertionOk2 {
			return false
		}

		return equalSlices(aSlice, bSlice)
	}

	return actual == expected
}

func isMap(v any) bool {
	_, isMapType := v.(map[string]any)

	return isMapType
}

func isSlice(v any) bool {
	_, isSliceType := v.([]any)

	return isSliceType
}

func equalMaps(actual, expected map[string]any) bool {
	if len(actual) != len(expected) {
		return false
	}

	for k, actualValue := range actual {
		expectedValue, exists := expected[k]
		if !exists {
			return false
		}

		if !equalAny(actualValue, expectedValue) {
			return false
		}
	}

	return true
}

func equalSlices(actual, expected []any) bool {
	if len(actual) != len(expected) {
		return false
	}

	for i := range actual {
		if !equalAny(actual[i], expected[i]) {
			return false
		}
	}

	return true
}

// ── ParseSizeToGiB ──────────────────────────────────────────────────────────

func TestParseSizeToGiB(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tests := parseSizeToGiBTests()
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			got := lima.ParseSizeToGiBFunc(test.input)
			if got != test.want {
				t.Errorf("ParseSizeToGiB(%q) = %q, want %q", test.input, got, test.want)
			}
		})
	}
}

func parseSizeToGiBTests() []struct {
	name  string
	input string
	want  string
} {
	return []struct {
		name  string
		input string
		want  string
	}{
		{"20 GiB", lima.TestDiskSize, "20"},
		{"1 GiB", "1GiB", "1"},
		{"1024 MiB", "1024MiB", "1"},
		{"2048 MiB", "2048MiB", "2"},
		{"1048576 KiB", "1048576KiB", "1"},
		{"plain 8", "8", "8"},
		{"plain 0.5", lima.TestFloatValue, lima.TestFloatValue},
		{"lower gib", "20gib", "20"},
		{"invalid format", lima.TestNotASize, lima.TestNotASize},
		{"empty string", "", ""},
	}
}

func TestParseSizeToGiB_precisionRejection(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tests := []struct {
		input string
		want  string
	}{
		{"3GiB", "3"},
		{"5GiB", "5"},
		{lima.TestExtraLargeDiskSize, "100"},
		{"1000MiB", "0.9765625"},
	}

	for _, test := range tests {
		t.Run(test.input, func(t *testing.T) {
			t.Parallel()

			got := lima.ParseSizeToGiBFunc(test.input)
			if got != test.want {
				t.Errorf("ParseSizeToGiB(%q) = %q, want %q", test.input, got, test.want)
			}
		})
	}
}

// ── HasImages ──────────────────────────────────────────────────────────────

func TestHasImages(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tests := hasImagesTests()
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			got := lima.HasImagesFunc(test.doc)
			if got != test.want {
				t.Errorf("HasImages() = %v, want %v", got, test.want)
			}
		})
	}
}

func hasImagesTests() []struct {
	name string
	doc  map[string]any
	want bool
} {
	validImage := map[string]any{
		lima.TestLocationKey: lima.TestImgPath, lima.TestArchKey: lima.TestArchX86_64, lima.TestDigestKey: lima.TestSha256ABC,
	}
	validImageWithLocation := map[string]any{
		lima.TestLocationKey: lima.TestImgPath, lima.TestDigestKey: "lima.TestSha256ABC",
	}
	validImageWithArch := map[string]any{
		lima.TestLocationKey: lima.TestImgPath, lima.TestArchKey: "x86_64",
	}

	return []struct {
		name string
		doc  map[string]any
		want bool
	}{
		{"no images key", map[string]any{lima.TestCPUKey: 4}, false},
		{"nil images", map[string]any{lima.TestImagesKey: nil}, false},
		{"images not a slice", map[string]any{lima.TestImagesKey: "not-a-slice"}, false},
		{"empty images slice", map[string]any{lima.TestImagesKey: []any{}}, false},
		{
			"image missing location",
			map[string]any{
				lima.TestImagesKey: []any{map[string]any{
					lima.TestArchKey: "x86_64", lima.TestDigestKey: "lima.TestSha256ABC",
				}},
			},
			false,
		},
		{"image missing arch", map[string]any{lima.TestImagesKey: []any{validImageWithLocation}}, false},
		{"image missing digest", map[string]any{lima.TestImagesKey: []any{validImageWithArch}}, false},
		{"valid image", map[string]any{lima.TestImagesKey: []any{validImage}}, true},
		{
			"mixed images — one valid",
			map[string]any{
				lima.TestImagesKey: []any{
					map[string]any{lima.TestLocationKey: "", lima.TestArchKey: ""},
					validImage,
				},
			},
			true,
		},
		{"non-map element in slice", map[string]any{lima.TestImagesKey: []any{"not-a-map"}}, false},
	}
}

// ── ApplyOverrides Containerd ─────────────────────────────────────────────

func TestApplyOverrides_Containerd(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	router, _ := lima.NewConfigRouter(lima.ConfigRouterOptions{
		YAML:       &abi.GoYAML{},
		Controller: &mockTemplateClient{},
		Indent:     2,
	})

	tests := []struct {
		name   string
		system *bool
		user   *bool
	}{
		{"system only", new(true), nil},
		{"user only", nil, new(true)},
		{"system and user", new(true), new(true)},
		{"system false", new(false), nil},
		{"both false", new(false), new(false)},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			cfg := makeTestConfig()
			cfg.Containerd = &lima.ContainerdConfig{System: test.system, User: test.user, Archives: nil}
			doc := map[string]any{lima.TestCPUKey: 4}

			err := router.ApplyOverrides(cfg, &doc)
			if err != nil {
				t.Fatalf("ApplyOverrides() error = %v", err)
			}

			verifyContainerdSettings(t, doc, test.system, test.user)
		})
	}
}

func verifyContainerdSettings(t *testing.T, doc map[string]any,
	wantSystem, wantUser *bool,
) {
	t.Helper()

	containerdRaw, hasContainerd := doc["containerd"]
	if !hasContainerd {
		t.Fatal("ApplyOverrides() did not set containerd in doc")
	}

	containerd, isMap := containerdRaw.(map[string]any)
	if !isMap {
		t.Fatalf("containerd is %T, want map[string]any", containerdRaw)
	}

	checkContainerdBool(t, containerd, "system", wantSystem)
	checkContainerdBool(t, containerd, "user", wantUser)
}

func checkContainerdBool(t *testing.T, containerd map[string]any, key string, want *bool) {
	t.Helper()

	raw, has := containerd[key]
	if want == nil {
		if has {
			t.Errorf("containerd.%s = %v, want absent", key, raw)
		}

		return
	}

	if !has {
		t.Errorf("containerd.%s not set, want %v", key, *want)

		return
	}

	got, isBool := raw.(bool)
	if !isBool {
		t.Fatalf("containerd.%s is %T, want bool", key, raw)
	}

	if got != *want {
		t.Errorf("containerd.%s = %v, want %v", key, got, *want)
	}
}

// ── ParseSizeToGiB — case-insensitive fallback path ────────────────────────

func TestParseSizeToGiB_caseInsensitive(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	// helpers.ParseSize is case-sensitive (only "GiB", "MiB", "KiB" uppercase).
	// Lowercase suffixes fall through to the case-insensitive block.
	tests := []struct {
		input string
		want  string
	}{
		{"100gib", "100"},
		{"50mib", "0.048828125"},
		{"1kib", "0.0000009536743"},
	}

	for _, test := range tests {
		t.Run(test.input, func(t *testing.T) {
			t.Parallel()

			got := lima.ParseSizeToGiBFunc(test.input)
			if got != test.want {
				t.Errorf("ParseSizeToGiB(%q) = %q, want %q", test.input, got, test.want)
			}
		})
	}
}

// ── RunWithStdin ───────────────────────────────────────────────────────────

func TestToTypedTree_ScalarInput(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	// A scalar input marshals to a scalar YAML document; the decoded value
	// is not a map, so ToTypedTree must return an empty tree rather than a
	// nil error with a nil map (callers would otherwise merge a nil map).
	tree, err := testRouter().ToTypedTree(42)
	if err != nil {
		t.Fatalf("ToTypedTree() error = %v", err)
	}

	if tree == nil {
		t.Fatal("ToTypedTree() returned nil tree, want an empty (non-nil) map")
	}

	if len(tree) != 0 {
		t.Errorf("ToTypedTree() len = %d, want 0", len(tree))
	}
}

func TestToTypedTree_ListInput(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tree, err := testRouter().ToTypedTree([]string{"a", "b"})
	if err != nil {
		t.Fatalf("ToTypedTree() error = %v", err)
	}

	if len(tree) != 0 {
		t.Errorf("ToTypedTree() len = %d, want 0", len(tree))
	}
}

// ── mockTemplateClientFullImage ───────────────────────────────────────

// mockTemplateClientFullImage returns images with every optional field set,
// plus one image with an empty location to exercise the skip branch.
type mockTemplateClientFullImage struct{}

func (m *mockTemplateClientFullImage) ResolveTemplate(_ context.Context, _ string) (lima.Template, error) {
	return lima.Template{
		Images: []lima.TemplateImage{
			{
				Location:    testUbuntuImage,
				Arch:        testArchX86_64,
				Digest:      lima.TestSha256ABC,
				Variant:     "lts",
				ArchVariant: "v8",
			},
			{Location: "", Arch: testArchX86_64, Digest: "", Variant: "", ArchVariant: ""},
		},
	}, nil
}

// ── resolveLimaTemplate ──────────────────────────────────────────────

// TestResolveLimaTemplate_FullImageFields verifies resolved template images
// carry location, arch, digest, variant and archVariant, and that images
// with an empty location are skipped.
func TestResolveLimaTemplate_FullImageFields(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	router, _ := lima.NewConfigRouter(lima.ConfigRouterOptions{
		YAML:       &abi.GoYAML{},
		Indent:     2,
		Controller: &mockTemplateClientFullImage{},
	})
	cfg := makeTestConfig()
	cfg.Template = testTemplateName

	doc, err := router.ResolveBase(context.Background(), cfg)
	if err != nil {
		t.Fatalf("ResolveBase() error = %v", err)
	}

	images, ok := doc[lima.TestImagesKey].([]any)
	if !ok {
		t.Fatalf("ResolveBase() images type = %T, want []any", doc[lima.TestImagesKey])
	}

	if len(images) != 1 {
		t.Fatalf("ResolveBase() images = %d, want 1 (empty location skipped)", len(images))
	}

	entry, entryOK := images[0].(map[string]any)
	if !entryOK {
		t.Fatalf("ResolveBase() image type = %T, want map[string]any", images[0])
	}

	if entry[lima.TestLocationKey] != testUbuntuImage {
		t.Errorf("image location = %v, want %q", entry[lima.TestLocationKey], testUbuntuImage)
	}

	if entry["variant"] != "lts" {
		t.Errorf("image variant = %v, want %q", entry["variant"], "lts")
	}

	if entry["archVariant"] != "v8" {
		t.Errorf("image archVariant = %v, want %q", entry["archVariant"], "v8")
	}
}

// TestResolveLimaTemplate_ClientErrorWrapped verifies a client resolution
// failure is wrapped with the template reference and stays errors.Is-matchable.
func TestResolveLimaTemplate_ClientErrorWrapped(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	router, _ := lima.NewConfigRouter(lima.ConfigRouterOptions{
		YAML:       &abi.GoYAML{},
		Indent:     2,
		Controller: &mockTemplateClientError{},
	})
	cfg := makeTestConfig()
	cfg.Template = testTemplateName

	_, err := router.ResolveBase(context.Background(), cfg)
	if err == nil {
		t.Fatal("ResolveBase() expected error for failing client")
	}

	if !strings.Contains(err.Error(), testTemplateName) {
		t.Errorf("ResolveBase() error = %v, want template ref %q", err, testTemplateName)
	}

	if !errors.Is(err, errMockTemplateResolution) {
		t.Errorf("ResolveBase() error = %v, want wrapped %v", err, errMockTemplateResolution)
	}
}

// TestResolveLimaTemplate_ControllerSuccess resolves a Lima template through
// the real Controller backed by a fake limactl.
func TestResolveLimaTemplate_ControllerSuccess(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	tplYAML := "images:\n  - location: ubuntu.img\n    arch: arm64\n    digest: sha256:abc\n"

	ctrl := newFakeLimactl(t, tmpDir, map[string]string{
		"template copy --fill template:default -": tplYAML,
	})

	router, _ := lima.NewConfigRouter(lima.ConfigRouterOptions{
		YAML:       &abi.GoYAML{},
		Indent:     2,
		Controller: ctrl,
	})
	cfg := makeTestConfig()
	cfg.Template = testTemplateName

	doc, err := router.ResolveBase(context.Background(), cfg)
	if err != nil {
		t.Fatalf("ResolveBase() error = %v", err)
	}

	images, ok := doc[lima.TestImagesKey].([]any)
	if !ok {
		t.Fatalf("ResolveBase() images type = %T, want []any", doc[lima.TestImagesKey])
	}

	if len(images) != 1 {
		t.Fatalf("ResolveBase() images = %d, want 1", len(images))
	}

	entry, entryOK := images[0].(map[string]any)
	if !entryOK {
		t.Fatalf("ResolveBase() image type = %T, want map[string]any", images[0])
	}

	if entry[lima.TestLocationKey] != "ubuntu.img" {
		t.Errorf("image location = %v, want %q", entry[lima.TestLocationKey], "ubuntu.img")
	}
}

// TestResolveLimaTemplate_ControllerError verifies a failing template
// resolution is reported with the template reference.
func TestResolveLimaTemplate_ControllerError(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	ctrl := newFakeFailingLimactl(t, tmpDir)

	router, _ := lima.NewConfigRouter(lima.ConfigRouterOptions{
		YAML:       &abi.GoYAML{},
		Indent:     2,
		Controller: ctrl,
	})
	cfg := makeTestConfig()
	cfg.Template = testTemplateName

	_, err := router.ResolveBase(context.Background(), cfg)
	if err == nil {
		t.Fatal("ResolveBase() expected error for failing template resolution")
	}

	if !strings.Contains(err.Error(), testTemplateName) {
		t.Errorf("ResolveBase() error = %v, want template ref %q", err, testTemplateName)
	}
}

// TestResolveLimaTemplate_ControllerYAMLError verifies invalid template YAML
// returned by the CLI is reported as a parse error.
func TestResolveLimaTemplate_ControllerYAMLError(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	ctrl := newFakeLimactl(t, tmpDir, map[string]string{
		"template copy --fill template:default -": "images: [unclosed",
	})

	router, _ := lima.NewConfigRouter(lima.ConfigRouterOptions{
		YAML:       &abi.GoYAML{},
		Indent:     2,
		Controller: ctrl,
	})
	cfg := makeTestConfig()
	cfg.Template = testTemplateName

	_, err := router.ResolveBase(context.Background(), cfg)
	if err == nil {
		t.Fatal("ResolveBase() expected error for invalid template YAML")
	}

	if !strings.Contains(err.Error(), "parse resolved template") {
		t.Errorf("ResolveBase() error = %v, want 'parse resolved template'", err)
	}
}

// sha256HexLen is the length of a SHA-256 digest rendered as lowercase hex.
const sha256HexLen = 64

// TestConfigHashStable pins the F14 config fingerprint: the same resolved
// document always hashes to the same 64-char lowercase hex SHA-256 digest.
func TestConfigHashStable(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	router, _ := lima.NewConfigRouter(defaultRouterOptions())

	doc := map[string]any{testCPUsKey: 4, "memory": "8GiB"}

	first, err := router.ConfigHash(doc)
	if err != nil {
		t.Fatalf("ConfigHash() error = %v", err)
	}

	second, err := router.ConfigHash(doc)
	if err != nil {
		t.Fatalf("ConfigHash() error = %v", err)
	}

	if first != second {
		t.Errorf("ConfigHash() unstable: %q != %q", first, second)
	}

	if len(first) != sha256HexLen {
		t.Errorf("ConfigHash() = %q, want %d chars", first, sha256HexLen)
	}

	for _, char := range first {
		if (char < '0' || char > '9') && (char < 'a' || char > 'f') {
			t.Errorf("ConfigHash() = %q, want lowercase hex", first)

			break
		}
	}
}

// TestConfigHashDiffers pins the F14 config fingerprint: different documents
// hash to different digests.
func TestConfigHashDiffers(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	router, _ := lima.NewConfigRouter(defaultRouterOptions())

	first, err := router.ConfigHash(map[string]any{testCPUsKey: 4})
	if err != nil {
		t.Fatalf("ConfigHash() error = %v", err)
	}

	second, err := router.ConfigHash(map[string]any{testCPUsKey: 8})
	if err != nil {
		t.Fatalf("ConfigHash() error = %v", err)
	}

	if first == second {
		t.Errorf("ConfigHash() collision: both documents hash to %q", first)
	}
}

// TestConfigHashMarshalError pins F14: a deterministic marshalling failure
// surfaces as a ConfigHash error instead of a digest.
func TestConfigHashMarshalError(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	router, _ := lima.NewConfigRouter(lima.ConfigRouterOptions{YAML: &mockYAML{
		marshalErr:            nil,
		unmarshalErr:          nil,
		marshalWithOptionsErr: errMockMarshal,
	}, Indent: 2, Controller: &mockTemplateClient{}})

	_, err := router.ConfigHash(map[string]any{testCPUsKey: 4})
	if err == nil {
		t.Fatal("ConfigHash() expected error for marshal failure")
	}

	if !strings.Contains(err.Error(), "serialising Lima configuration") {
		t.Errorf("ConfigHash() error = %v, want 'serialising Lima configuration'", err)
	}
}
