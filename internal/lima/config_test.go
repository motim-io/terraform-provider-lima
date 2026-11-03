package lima

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/motim/terraform-provider-lima/internal/helpers"
)

// ── Resolve ──────────────────────────────────────────────────────────

func TestResolve_TemplateOnly(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	router := NewConfigRouter(&mockTemplateClient{})
	cfg := InstanceConfig{
		Template: "template:default",
		CPUs:     4,
		Memory:   "4GiB",
	}

	resolved, err := router.Resolve(context.Background(), cfg)
	if err != nil {
		t.Fatalf("Resolve() error = %v", err)
	}

	if len(resolved.YAML) == 0 {
		t.Error("Resolve() empty YAML")
	}

	if resolved.Hash == "" {
		t.Error("Resolve() empty hash")
	}
}

func TestResolve_ConfigOnly(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	router := NewConfigRouter(nil)
	cfg := InstanceConfig{
		Config: "cpus: 8\nmemory: 8GiB",
	}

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

	router := NewConfigRouter(&mockTemplateClient{})
	cfg := InstanceConfig{
		Template: "template:default",
		Config:   "cpus: 16",
		CPUs:     4,
	}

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

	router := NewConfigRouter(nil)
	cfg := InstanceConfig{
		CPUs:        8,
		Memory:      "8GiB",
		Disk:        "50GiB",
		Arch:        ArchAARCH64,
		VMType:      InstanceTypeVZ,
		Protected:   true,
		Autostart:   true,
		Plain:       true,
		MountType:   MountTypeVirtioFS,
		NetworkMode: NetworkShared,
	}

	resolved, err := router.Resolve(context.Background(), cfg)
	if err != nil {
		t.Fatalf("Resolve() error = %v", err)
	}

	if len(resolved.YAML) == 0 {
		t.Error("Resolve() empty YAML")
	}

	if resolved.Hash == "" {
		t.Error("Resolve() empty hash")
	}
}

func TestResolve_MergeArraysByName(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	router := NewConfigRouter(&mockTemplateClient{})
	cfg := InstanceConfig{
		Template: "template:default",
		AdditionalDisks: []AdditionalDisk{
			{Name: "data", Format: true, FSType: "xfs"},
			{Name: "backup", Format: true, FSType: "ext4"},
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

	router := NewConfigRouter(nil)
	cfg := InstanceConfig{
		Config:      "cpus: 4",
		Protected:   true,
		Autostart:   true,
		Plain:       true,
	}

	resolved, err := router.Resolve(context.Background(), cfg)
	if err != nil {
		t.Fatalf("Resolve() error = %v", err)
	}

	if len(resolved.Flags) == 0 {
		t.Error("Resolve() empty flags")
	}
}

func TestValidateInput_NoTemplateClient(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	router := NewConfigRouter(nil)
	cfg := InstanceConfig{
		Template: "template:default",
	}

	_, err := router.Resolve(context.Background(), cfg)
	if err == nil {
		t.Fatal("Resolve() expected error, got nil")
	}

	if err != ErrNoTemplateClient {
		t.Errorf("Resolve() error = %v, want ErrNoTemplateClient", err)
	}
}

func TestResolve_EmptyConfig(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	router := NewConfigRouter(nil)
	cfg := InstanceConfig{}

	_, err := router.Resolve(context.Background(), cfg)
	if err == nil {
		t.Fatal("Resolve() expected ErrEmptyConfig for empty config")
	}

	if err != ErrEmptyConfig {
		t.Errorf("Resolve() error = %v, want ErrEmptyConfig", err)
	}
}

func TestResolve_InvalidConfig(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	router := NewConfigRouter(nil)
	cfg := InstanceConfig{
		Config: "invalid: [yaml: {{",
	}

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

	router := NewConfigRouter(nil)
	cfg := InstanceConfig{
		Template: templatePath,
	}

	resolved, err := router.Resolve(context.Background(), cfg)
	if err != nil {
		t.Fatalf("Resolve() error = %v", err)
	}

	if len(resolved.YAML) == 0 {
		t.Error("Resolve() empty YAML")
	}
}

func TestResolve_LocalTemplate_NoReadPermission(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	templatePath := filepath.Join(tmpDir, "template.yaml")

	err := os.WriteFile(templatePath, []byte("cpus: 4"), 0o600)
	if err != nil {
		t.Fatalf("failed to write template: %v", err)
	}

	// Remove read permission
	err = os.Chmod(templatePath, 0o000)
	if err != nil {
		t.Fatalf("failed to chmod: %v", err)
	}

	router := NewConfigRouter(nil)
	cfg := InstanceConfig{
		Template: templatePath,
	}

	_, err = router.Resolve(context.Background(), cfg)
	if err == nil {
		t.Fatal("Resolve() expected error for unreadable template")
	}
}

func TestResolve_LocalTemplateNotFound(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	router := NewConfigRouter(nil)
	cfg := InstanceConfig{
		Template: "/nonexistent/path/to/template.yaml",
	}

	_, err := router.Resolve(context.Background(), cfg)
	if err == nil {
		t.Fatal("Resolve() expected error, got nil")
	}
}

// ── mergeMaps ────────────────────────────────────────────────────────

func TestMergeMaps_ArrayMergeByName(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tests := []struct {
		name     string
		dst      map[string]any
		src      map[string]any
		expected map[string]any
	}{
		{
			name: "merge arrays with same name",
			dst: map[string]any{
				"mounts": []any{
					map[string]any{"name": "home", "dir": "/home", "writable": false},
				},
			},
			src: map[string]any{
				"mounts": []any{
					map[string]any{"name": "home", "writable": true},
				},
			},
			expected: map[string]any{
				"mounts": []any{
					map[string]any{"name": "home", "dir": "/home", "writable": true},
				},
			},
		},
		{
			name: "keep dst element when src has different name",
			dst: map[string]any{
				"mounts": []any{
					map[string]any{"name": "home", "dir": "/home", "writable": false},
				},
			},
			src: map[string]any{
				"mounts": []any{
					map[string]any{"name": "downloads", "dir": "/downloads", "writable": true},
				},
			},
			expected: map[string]any{
				"mounts": []any{
					map[string]any{"name": "home", "dir": "/home", "writable": false},
					map[string]any{"name": "downloads", "dir": "/downloads", "writable": true},
				},
			},
		},
		{
			name: "add src element when dst has different name",
			dst: map[string]any{
				"mounts": []any{
					map[string]any{"name": "home", "dir": "/home", "writable": false},
				},
			},
			src: map[string]any{
				"mounts": []any{
					map[string]any{"name": "home", "writable": true},
					map[string]any{"name": "downloads", "dir": "/downloads", "writable": true},
				},
			},
			expected: map[string]any{
				"mounts": []any{
					map[string]any{"name": "home", "dir": "/home", "writable": true},
					map[string]any{"name": "downloads", "dir": "/downloads", "writable": true},
				},
			},
		},
		{
			name: "fallback when element has no name",
			dst: map[string]any{
				"mounts": []any{
					map[string]any{"dir": "/home", "writable": false},
				},
			},
			src: map[string]any{
				"mounts": []any{
					map[string]any{"dir": "/home", "writable": true},
				},
			},
			expected: map[string]any{
				"mounts": []any{
					map[string]any{"dir": "/home", "writable": true},
				},
			},
		},
		{
			name: "nested object merge in array",
			dst: map[string]any{
				"networks": []any{
					map[string]any{"name": "lan", "network": "lima-0", "ipv4": "192.168.1.2/24"},
				},
			},
			src: map[string]any{
				"networks": []any{
					map[string]any{"name": "lan", "ipv6": "fd00::1/64"},
				},
			},
			expected: map[string]any{
				"networks": []any{
					map[string]any{"name": "lan", "network": "lima-0", "ipv4": "192.168.1.2/24", "ipv6": "fd00::1/64"},
				},
			},
		},
		{
			name: "null removes key",
			dst: map[string]any{
				"mounts": []any{
					map[string]any{"name": "home", "dir": "/home"},
				},
			},
			src: map[string]any{
				"mounts": nil,
			},
			expected: map[string]any{
				"mounts": nil,
			},
		},
		{
			name: "map merge preserves unrelated keys",
			dst: map[string]any{
				"cpus":   4,
				"memory": "4GiB",
				"mounts": []any{
					map[string]any{"name": "home", "dir": "/home"},
				},
			},
			src: map[string]any{
				"cpus": 8,
			},
			expected: map[string]any{
				"cpus":   8,
				"memory": "4GiB",
				"mounts": []any{
					map[string]any{"name": "home", "dir": "/home"},
				},
			},
		},
		{
			name: "empty dst array replaced by src",
			dst: map[string]any{
				"mounts": []any{},
			},
			src: map[string]any{
				"mounts": []any{
					map[string]any{"name": "data", "dir": "/data"},
				},
			},
			expected: map[string]any{
				"mounts": []any{
					map[string]any{"name": "data", "dir": "/data"},
				},
			},
		},
		{
			name: "deep nested merge",
			dst: map[string]any{
				"deep": map[string]any{
					"level1": map[string]any{
						"level2": map[string]any{"a": 1, "b": 2},
					},
				},
			},
			src: map[string]any{
				"deep": map[string]any{
					"level1": map[string]any{
						"level2": map[string]any{"c": 3},
					},
				},
			},
			expected: map[string]any{
				"deep": map[string]any{
					"level1": map[string]any{
						"level2": map[string]any{"a": 1, "b": 2, "c": 3},
					},
				},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			result := mergeMaps(tt.dst, tt.src)
			if len(result) != len(tt.expected) {
				t.Errorf("expected %d keys, got %d", len(tt.expected), len(result))

				return
			}

			for key := range tt.expected {
				expVal := tt.expected[key]
				gotVal := result[key]
				if !equalAny(expVal, gotVal) {
					t.Errorf("key %q: expected %v, got %v", key, expVal, gotVal)
				}
			}
		})
	}
}

// ── resolveBase ──────────────────────────────────────────────────────

func TestResolveBase_Empty(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	router := NewConfigRouter(nil)
	cfg := InstanceConfig{}

	doc, err := router.resolveBase(context.Background(), cfg)
	if err != nil {
		t.Fatalf("resolveBase() error = %v", err)
	}

	if len(doc) != 0 {
		t.Errorf("resolveBase() expected empty doc, got %v", doc)
	}
}

func TestResolveBase_Template(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	router := NewConfigRouter(&mockTemplateClient{})
	cfg := InstanceConfig{
		Template: "template:default",
	}

	doc, err := router.resolveBase(context.Background(), cfg)
	if err != nil {
		t.Fatalf("resolveBase() error = %v", err)
	}

	if len(doc) == 0 {
		t.Error("resolveBase() empty doc")
	}
}

func TestResolveBase_Config(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	router := NewConfigRouter(nil)
	cfg := InstanceConfig{
		Config: "cpus: 4\nmemory: 8GiB",
	}

	doc, err := router.resolveBase(context.Background(), cfg)
	if err != nil {
		t.Fatalf("resolveBase() error = %v", err)
	}

	if len(doc) == 0 {
		t.Error("resolveBase() empty doc")
	}
}

func TestResolveBase_TemplateAndConfig(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	router := NewConfigRouter(&mockTemplateClient{})
	cfg := InstanceConfig{
		Template: "template:default",
		Config:   "cpus: 16",
	}

	doc, err := router.resolveBase(context.Background(), cfg)
	if err != nil {
		t.Fatalf("resolveBase() error = %v", err)
	}

	if len(doc) == 0 {
		t.Error("resolveBase() empty doc")
	}

	// Config should override template
	cpus, ok := doc["cpus"].(uint64)
	if !ok {
		t.Fatalf("resolveBase() cpus type = %T, want uint64", doc["cpus"])
	}

	if cpus != 16 {
		t.Errorf("cpus = %v, want 16", cpus)
	}
}

// ── parseMapping ─────────────────────────────────────────────────────

func TestParseMapping_Invalid(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	_, err := parseMapping("invalid: [yaml: {{", "test")
	if err == nil {
		t.Fatal("parseMapping() expected error, got nil")
	}
}

func TestParseMapping_Empty(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	doc, err := parseMapping("", "test")
	if err != nil {
		t.Fatalf("parseMapping() error = %v", err)
	}

	if len(doc) != 0 {
		t.Errorf("parseMapping() expected empty doc, got %v", doc)
	}
}

func TestParseMapping_Scalar(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	_, err := parseMapping("just a string", "test")
	if err == nil {
		t.Fatal("parseMapping() expected error for scalar, got nil")
	}
}

// ── buildFlags ───────────────────────────────────────────────────────

func TestBuildFlags_NoFlags(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	cfg := InstanceConfig{
		Config: "cpus: 4",
	}

	flags := buildFlags(cfg)
	if len(flags) != 0 {
		t.Errorf("buildFlags() = %v, want empty", flags)
	}
}

func TestBuildFlags_AllFlags(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	cfg := InstanceConfig{
		Config:      "cpus: 4",
		Protected:   true,
		Autostart:   true,
		Plain:       true,
	}

	flags := buildFlags(cfg)
	if len(flags) != 2 {
		t.Errorf("buildFlags() = %v, want 2 flags", flags)
	}
}

// ── hashDocument ─────────────────────────────────────────────────────

func TestHashDocument(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	doc := []byte("cpus: 4\nmemory: 8GiB")
	hash := hashDocument(doc)

	if hash == "" {
		t.Error("hashDocument() empty hash")
	}

	if len(hash) != len("sha256:")+64 {
		t.Errorf("hashDocument() length = %d, want %d", len(hash), len("sha256:")+64)
	}

	if hash[:7] != "sha256:" {
		t.Errorf("hashDocument() prefix = %q, want sha256:", hash[:7])
	}
}

// ── validateYAML ─────────────────────────────────────────────────────

func TestValidateYAML_Invalid(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	err := validateYAML([]byte("invalid: [yaml: {{"))
	if err == nil {
		t.Fatal("validateYAML() expected error, got nil")
	}
}

func TestValidateYAML_Scalar(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	err := validateYAML([]byte("just a string"))
	if err == nil {
		t.Fatal("validateYAML() expected error for scalar, got nil")
	}
}

func TestValidateYAML_Valid(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	err := validateYAML([]byte("cpus: 4\nmemory: 8GiB"))
	if err != nil {
		t.Fatalf("validateYAML() error = %v", err)
	}
}

// ── configuresAnything ───────────────────────────────────────────────

func TestConfiguresAnything_Empty(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	if configuresAnything(map[string]any{}) {
		t.Error("configuresAnything() = true, want false for empty doc")
	}
}

func TestConfiguresAnything_NilValues(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	if configuresAnything(map[string]any{"key": nil}) {
		t.Error("configuresAnything() = true, want false for nil values")
	}
}

func TestConfiguresAnything_HasValue(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	if !configuresAnything(map[string]any{"cpus": 4}) {
		t.Error("configuresAnything() = false, want true")
	}
}

// ── toTypedTree ──────────────────────────────────────────────────────

func TestToTypedTree_Empty(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	// Empty InstanceConfig produces empty tree (all zero values filtered)
	tree, err := toTypedTree(InstanceConfig{})
	if err != nil {
		t.Fatalf("toTypedTree() error = %v", err)
	}

	if len(tree) != 0 {
		t.Errorf("toTypedTree() len = %d, want 0", len(tree))
	}
}

func TestToTypedTree_WithValues(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	cfg := InstanceConfig{
		CPUs:    4,
		Memory:  "4GiB",
		Arch:    ArchAARCH64,
		VMType:  InstanceTypeVZ,
		Protected: true,
	}

	tree, err := toTypedTree(cfg)
	if err != nil {
		t.Fatalf("toTypedTree() error = %v", err)
	}

	if len(tree) == 0 {
		t.Error("toTypedTree() empty tree")
	}
}

// ── normalizeValue ───────────────────────────────────────────────────

func TestNormalizeValue_MapStringAny(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	input := map[string]any{"key": "value"}
	result := normalizeValue(input)

	m, ok := result.(map[string]any)
	if !ok {
		t.Fatalf("normalizeValue() not map[string]any, got %T", result)
	}

	if m["key"] != "value" {
		t.Errorf("normalizeValue() key = %v, want value", m["key"])
	}
}

func TestNormalizeValue_MapAnyAny(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	input := map[any]any{any("key"): "value"}
	result := normalizeValue(input)

	m, ok := result.(map[string]any)
	if !ok {
		t.Fatalf("normalizeValue() not map[string]any, got %T", result)
	}

	if m["key"] != "value" {
		t.Errorf("normalizeValue() key = %v, want value", m["key"])
	}
}

func TestNormalizeValue_Scalar(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	result := normalizeValue(42)
	if result != 42 {
		t.Errorf("normalizeValue() = %v, want 42", result)
	}
}

func TestNormalizeValue_Slice(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	input := []any{1, "two", map[string]any{"three": 3}}
	result := normalizeValue(input)

	slice, ok := result.([]any)
	if !ok {
		t.Fatalf("normalizeValue() not []any, got %T", result)
	}

	if len(slice) != 3 {
		t.Errorf("normalizeValue() slice len = %d, want 3", len(slice))
	}
}

// ── deepCopy ─────────────────────────────────────────────────────────

func TestDeepCopy_Map(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	input := map[string]any{"key": "value", "nested": map[string]any{"a": 1}}
	result := deepCopy(input).(map[string]any)

	// Verify it's a different map by mutating
	result["key"] = "changed"
	if input["key"] != "value" {
		t.Error("deepCopy() returned same reference — mutation affected original")
	}

	if result["key"] != "changed" {
		t.Errorf("deepCopy() key = %v, want changed", result["key"])
	}

	nested := result["nested"].(map[string]any)
	nested["a"] = 99
	if input["nested"].(map[string]any)["a"] != 1 {
		t.Error("deepCopy() shallow — nested mutation affected original")
	}
}

func TestDeepCopy_Slice(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	input := []any{1, "two", map[string]any{"three": 3}}
	result := deepCopy(input).([]any)

	// Verify it's a different slice by mutating
	result[0] = 99
	if input[0] != 1 {
		t.Error("deepCopy() returned same reference — mutation affected original")
	}

	slice := result
	if len(slice) != 3 {
		t.Errorf("deepCopy() slice len = %d, want 3", len(slice))
	}

	// Verify nested map is deep-copied
	nested := slice[2].(map[string]any)
	nested["three"] = 99
	if input[2].(map[string]any)["three"] != 3 {
		t.Error("deepCopy() shallow — nested mutation affected original")
	}
}

func TestDeepCopy_Scalar(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	result := deepCopy("string")
	if result != "string" {
		t.Errorf("deepCopy() = %v, want string", result)
	}
}

// ── buildSrcByName ───────────────────────────────────────────────────

func TestBuildSrcByName(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	src := []any{
		map[string]any{"name": "a", "value": 1},
		map[string]any{"name": "b", "value": 2},
	}

	srcByName, orderedNames := buildSrcByName(src)

	if len(srcByName) != 2 {
		t.Errorf("buildSrcByName() map len = %d, want 2", len(srcByName))
	}

	if len(orderedNames) != 2 {
		t.Errorf("buildSrcByName() ordered len = %d, want 2", len(orderedNames))
	}

	if orderedNames[0] != "a" || orderedNames[1] != "b" {
		t.Errorf("buildSrcByName() ordered = %v, want [a b]", orderedNames)
	}
}

func TestBuildSrcByName_NoName(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	src := []any{
		map[string]any{"value": 1},
		map[string]any{"value": 2},
	}

	srcByName, orderedNames := buildSrcByName(src)

	// Elements without "name" are indexed with "" key — second overwrites first
	if len(srcByName) != 1 {
		t.Errorf("buildSrcByName() map len = %d, want 1", len(srcByName))
	}

	if len(orderedNames) != 0 {
		t.Errorf("buildSrcByName() ordered = %v, want empty", orderedNames)
	}
}

// ── mergeSlice ───────────────────────────────────────────────────────

func TestMergeSlice_NoNameFallback(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	dst := []any{map[string]any{"dir": "/home"}}
	src := []any{map[string]any{"dir": "/data"}}

	result := mergeSlice(dst, src)

	// Without name, src replaces dst
	if len(result) != 1 {
		t.Errorf("mergeSlice() len = %d, want 1", len(result))
	}
}

func TestMergeSlice_SameName(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	dst := []any{map[string]any{"name": "home", "dir": "/home", "writable": false}}
	src := []any{map[string]any{"name": "home", "writable": true}}

	result := mergeSlice(dst, src)

	if len(result) != 1 {
		t.Errorf("mergeSlice() len = %d, want 1", len(result))
	}

	m := result[0].(map[string]any)
	if m["dir"] != "/home" {
		t.Errorf("mergeSlice() dir = %v, want /home", m["dir"])
	}

	if m["writable"] != true {
		t.Errorf("mergeSlice() writable = %v, want true", m["writable"])
	}
}

func TestMergeSlice_DifferentNames(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	dst := []any{map[string]any{"name": "home", "dir": "/home"}}
	src := []any{map[string]any{"name": "data", "dir": "/data"}}

	result := mergeSlice(dst, src)

	if len(result) != 2 {
		t.Errorf("mergeSlice() len = %d, want 2", len(result))
	}
}

func TestMergeSlice_NonMapElement(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	// src has a non-map element — should be skipped (continue path)
	dst := []any{map[string]any{"name": "a", "value": 1}}
	src := []any{42, map[string]any{"name": "a", "value": 2}}

	result := mergeSlice(dst, src)

	if len(result) != 1 {
		t.Errorf("mergeSlice() len = %d, want 1", len(result))
	}

	elem := result[0].(map[string]any)
	if elem["value"] != 2 {
		t.Errorf("elem value = %v, want 2", elem["value"])
	}
}

// ── mergeDstOverSrc ──────────────────────────────────────────────────

func TestMergeDstOverSrc_NonMapElement(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	dst := []any{42, "string", map[string]any{"name": "a", "value": 1}}
	srcByName := map[string]any{"a": map[string]any{"value": 2}}
	matched := make(map[string]bool)

	result := mergeDstOverSrc(dst, srcByName, matched)

	if len(result) != 3 {
		t.Errorf("mergeDstOverSrc() len = %d, want 3", len(result))
	}

	// Non-map elements should be deep-copied as-is
	if result[0] != 42 {
		t.Errorf("result[0] = %v, want 42", result[0])
	}

	if result[1] != "string" {
		t.Errorf("result[1] = %v, want string", result[1])
	}

	// Map element should be merged
	merged := result[2].(map[string]any)
	if merged["value"] != 2 {
		t.Errorf("merged value = %v, want 2", merged["value"])
	}

	if !matched["a"] {
		t.Error("matched['a'] should be true")
	}
}

func TestMergeDstOverSrc_SrcNotMap(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	dst := []any{map[string]any{"name": "a", "value": 1}}
	// srcByName has a non-map value for "a"
	srcByName := map[string]any{"a": "not a map"}
	matched := make(map[string]bool)

	result := mergeDstOverSrc(dst, srcByName, matched)

	if len(result) != 1 {
		t.Errorf("mergeDstOverSrc() len = %d, want 1", len(result))
	}

	// When src element is not a map, dst element should be deep-copied
	elem := result[0].(map[string]any)
	if elem["value"] != 1 {
		t.Errorf("elem value = %v, want 1", elem["value"])
	}

	if !matched["a"] {
		t.Error("matched['a'] should be true")
	}
}

func TestMergeDstOverSrc_NoMatch(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	dst := []any{map[string]any{"name": "a", "value": 1}}
	srcByName := map[string]any{"b": map[string]any{"value": 2}}
	matched := make(map[string]bool)

	result := mergeDstOverSrc(dst, srcByName, matched)

	if len(result) != 1 {
		t.Errorf("mergeDstOverSrc() len = %d, want 1", len(result))
	}

	// Dst element with no src match should be deep-copied
	elem := result[0].(map[string]any)
	if elem["value"] != 1 {
		t.Errorf("elem value = %v, want 1", elem["value"])
	}

	if matched["a"] {
		t.Error("matched['a'] should be false")
	}
}

// ── mockTemplateClient ───────────────────────────────────────────────

type mockTemplateClient struct{}

func (m *mockTemplateClient) ResolveTemplate(_ context.Context, _ string) (Template, error) {
	return Template{
		Images: []TemplateImage{
			{Location: "https://example.com/image.qcow2", Arch: "x86_64"},
		},
	}, nil
}

// ── docImages ────────────────────────────────────────────────────────

func TestDocImages_WithImages(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	doc := map[string]any{
		"images": []any{
			map[string]any{"location": "https://example.com/img.qcow2", "arch": "x86_64"},
		},
	}

	imgs := docImages(doc)
	if imgs == nil {
		t.Fatal("docImages() returned nil, want images slice")
	}

	if len(imgs) != 1 {
		t.Errorf("docImages() len = %d, want 1", len(imgs))
	}
}

func TestDocImages_Absent(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	doc := map[string]any{
		"cpus": 4,
	}

	imgs := docImages(doc)
	if imgs != nil {
		t.Errorf("docImages() = %v, want nil", imgs)
	}
}

func TestDocImages_WrongType(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	doc := map[string]any{
		"images": "not a slice",
	}

	imgs := docImages(doc)
	if imgs != nil {
		t.Errorf("docImages() = %v, want nil", imgs)
	}
}

// ── validateInput ────────────────────────────────────────────────────

func TestValidateInput_LocalTemplateNoClient(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	router := NewConfigRouter(nil)
	cfg := InstanceConfig{
		Template: "/local/path/template.yaml",
	}

	err := router.validateInput(cfg)
	if err != nil {
		t.Errorf("validateInput() error = %v, want nil for local path", err)
	}
}

func TestValidateInput_LimaTemplateNoClient(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	router := NewConfigRouter(nil)
	cfg := InstanceConfig{
		Template: "template:ubuntu",
	}

	err := router.validateInput(cfg)
	if err == nil {
		t.Fatal("validateInput() expected error, got nil")
	}

	if err != ErrNoTemplateClient {
		t.Errorf("validateInput() error = %v, want ErrNoTemplateClient", err)
	}
}

func TestValidateInput_NoTemplate(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	router := NewConfigRouter(nil)
	cfg := InstanceConfig{}

	err := router.validateInput(cfg)
	if err != nil {
		t.Errorf("validateInput() error = %v, want nil", err)
	}
}

// ── toTypedTree ──────────────────────────────────────────────────────

func TestToTypedTree_AllZero(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	// All zero-value InstanceConfig should produce empty tree (zero values filtered)
	cfg := InstanceConfig{}

	tree, err := toTypedTree(cfg)
	if err != nil {
		t.Fatalf("toTypedTree() error = %v", err)
	}

	if len(tree) != 0 {
		t.Errorf("toTypedTree() len = %d, want 0 (all zero values filtered)", len(tree))
	}
}

func TestToTypedTree_NilInput(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	_, err := toTypedTree(nil)
	if err == nil {
		t.Fatal("toTypedTree() expected error for nil input")
	}
}

// ── marshalDeterministic ─────────────────────────────────────────────

func TestMarshalDeterministic_SortedKeys(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	doc := map[string]any{
		"zebra":  "last",
		"apple":  "first",
		"middle": true,
	}

	out, err := marshalDeterministic(doc)
	if err != nil {
		t.Fatalf("marshalDeterministic() error = %v", err)
	}

	// Keys should be sorted: apple, middle, zebra
	yamlStr := string(out)
	applePos := strings.Index(yamlStr, "apple")
	middlePos := strings.Index(yamlStr, "middle")
	zebraPos := strings.Index(yamlStr, "zebra")

	if applePos >= middlePos {
		t.Error("marshalDeterministic() keys not sorted: apple should come before middle")
	}

	if middlePos >= zebraPos {
		t.Error("marshalDeterministic() keys not sorted: middle should come before zebra")
	}
}

// ── resolveLimaTemplate ──────────────────────────────────────────────

func TestResolveLimaTemplate_NoImages(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	client := &mockTemplateClientNoImages{}
	router := NewConfigRouter(client)
	cfg := InstanceConfig{
		Template: "template:default",
	}

	doc, err := router.resolveBase(context.Background(), cfg)
	if err != nil {
		t.Fatalf("resolveBase() error = %v", err)
	}

	if len(doc) == 0 {
		t.Error("resolveBase() empty doc")
	}

	// Should have base but no images
	if _, hasBase := doc["base"]; !hasBase {
		t.Error("resolveBase() missing base key")
	}

	if _, hasImages := doc["images"]; hasImages {
		t.Error("resolveBase() should not have images key")
	}
}

// ── mockTemplateClientNoImages ───────────────────────────────────────

type mockTemplateClientNoImages struct{}

func (m *mockTemplateClientNoImages) ResolveTemplate(_ context.Context, _ string) (Template, error) {
	return Template{
		Images: []TemplateImage{},
	}, nil
}

// ── mockTemplateClientError ──────────────────────────────────────────

type mockTemplateClientError struct{}

func (m *mockTemplateClientError) ResolveTemplate(_ context.Context, _ string) (Template, error) {
	return Template{}, fmt.Errorf("template resolution failed")
}

func TestResolveLimaTemplate_ClientError(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	router := NewConfigRouter(&mockTemplateClientError{})
	cfg := InstanceConfig{
		Template: "template:default",
	}

	_, err := router.resolveBase(context.Background(), cfg)
	if err == nil {
		t.Fatal("resolveBase() expected error for failing client")
	}
}

// ── isZero / filterZeroValues ────────────────────────────────────────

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

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got := isZero(tt.value)
			if got != tt.want {
				t.Errorf("isZero(%v) = %v, want %v", tt.value, got, tt.want)
			}
		})
	}
}

func TestIsZero_String(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	if !isZero("") {
		t.Error("isZero(\"\") = false, want true")
	}

	if isZero("hello") {
		t.Error("isZero(\"hello\") = true, want false")
	}
}

func TestIsZero_Bool(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	if !isZero(false) {
		t.Error("isZero(false) = false, want true")
	}

	if isZero(true) {
		t.Error("isZero(true) = true, want false")
	}
}

func TestIsZero_Map(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	if !isZero(map[string]any{}) {
		t.Error("isZero(empty map) = false, want true")
	}

	if isZero(map[string]any{"key": "value"}) {
		t.Error("isZero(non-empty map) = true, want false")
	}
}

func TestIsZero_Slice(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	if !isZero([]any{}) {
		t.Error("isZero(empty slice) = false, want true")
	}

	if isZero([]any{1, 2}) {
		t.Error("isZero(non-empty slice) = true, want false")
	}
}

func TestIsZero_Nil(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	if !isZero(nil) {
		t.Error("isZero(nil) = false, want true")
	}
}

func TestFilterZeroValues(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	input := map[string]any{
		"cpus":      0,
		"memory":    "",
		"protected": false,
		"name":      "test",
		"count":     4,
		"tags":      []any{"a", "b"},
		"emptyMap":  map[string]any{},
		"emptySlice": []any{},
		"nilVal":    nil,
	}

	result := filterZeroValues(input)

	if len(result) != 3 {
		t.Errorf("filterZeroValues() len = %d, want 3", len(result))
	}

	for key, expected := range map[string]any{"name": "test", "count": 4, "tags": []any{"a", "b"}} {
		val, ok := result[key]
		if !ok {
			t.Errorf("filterZeroValues() missing key %q", key)

			continue
		}

		if !equalAny(val, expected) {
			t.Errorf("filterZeroValues(%q) = %v, want %v", key, val, expected)
		}
	}

	for _, skip := range []string{"cpus", "memory", "protected", "emptyMap", "emptySlice", "nilVal"} {
		if _, ok := result[skip]; ok {
			t.Errorf("filterZeroValues() should have filtered %q", skip)
		}
	}
}

// ── mockYAML ─────────────────────────────────────────────────────────

type mockYAML struct {
	marshalErr       error
	unmarshalErr     error
	marshalWithOptionsErr error
}

func (m *mockYAML) Marshal(v any) ([]byte, error) {
	if m.marshalErr != nil {
		return nil, m.marshalErr
	}

	return prodYAML.Marshal(v)
}

func (m *mockYAML) Unmarshal(data []byte, v any) error {
	if m.unmarshalErr != nil {
		return m.unmarshalErr
	}

	return prodYAML.Unmarshal(data, v)
}

func (m *mockYAML) MarshalWithOptions(v any, opts ...any) ([]byte, error) {
	if m.marshalWithOptionsErr != nil {
		return nil, m.marshalWithOptionsErr
	}

	return prodYAML.MarshalWithOptions(v, opts...)
}

func TestToTypedTree_MarshalError(t *testing.T) {
	helpers.SkipTestUnit(t)
	// serial — modifies shared yamlLib

	saved := yamlLib
	defer func() { yamlLib = saved }()

	yamlLib = &mockYAML{marshalErr: fmt.Errorf("marshal fail")}

	_, err := toTypedTree(InstanceConfig{CPUs: 4})
	if err == nil {
		t.Fatal("toTypedTree() expected error")
	}

	if !strings.Contains(err.Error(), "marshal typed config") {
		t.Errorf("toTypedTree() error = %v, want 'marshal typed config'", err)
	}
}

func TestToTypedTree_UnmarshalError(t *testing.T) {
	helpers.SkipTestUnit(t)
	// serial — modifies shared yamlLib

	saved := yamlLib
	defer func() { yamlLib = saved }()

	yamlLib = &mockYAML{unmarshalErr: fmt.Errorf("unmarshal fail")}

	_, err := toTypedTree(InstanceConfig{CPUs: 4})
	if err == nil {
		t.Fatal("toTypedTree() expected error")
	}

	if !strings.Contains(err.Error(), "unmarshal typed config") {
		t.Errorf("toTypedTree() error = %v, want 'unmarshal typed config'", err)
	}
}

func TestApplyOverrides_MarshalError(t *testing.T) {
	helpers.SkipTestUnit(t)
	// serial — modifies shared yamlLib

	saved := yamlLib
	defer func() { yamlLib = saved }()

	yamlLib = &mockYAML{marshalErr: fmt.Errorf("marshal fail")}

	router := NewConfigRouter(nil)
	doc := map[string]any{"cpus": 4}

	err := router.applyOverrides(InstanceConfig{CPUs: 8}, &doc)
	if err == nil {
		t.Fatal("applyOverrides() expected error")
	}

	if !strings.Contains(err.Error(), "encoding typed attributes") {
		t.Errorf("applyOverrides() error = %v, want 'encoding typed attributes'", err)
	}
}

func TestMarshalDeterministic_Error(t *testing.T) {
	helpers.SkipTestUnit(t)
	// serial — modifies shared yamlLib

	saved := yamlLib
	defer func() { yamlLib = saved }()

	yamlLib = &mockYAML{marshalWithOptionsErr: fmt.Errorf("marshal opt fail")}

	_, err := marshalDeterministic(map[string]any{"cpus": 4})
	if err == nil {
		t.Fatal("marshalDeterministic() expected error")
	}

	if !strings.Contains(err.Error(), "serialising Lima configuration") {
		t.Errorf("marshalDeterministic() error = %v, want 'serialising Lima configuration'", err)
	}
}

func TestParseMapping_UnmarshalError(t *testing.T) {
	helpers.SkipTestUnit(t)
	// serial — modifies shared yamlLib

	saved := yamlLib
	defer func() { yamlLib = saved }()

	yamlLib = &mockYAML{unmarshalErr: fmt.Errorf("unmarshal fail")}

	_, err := parseMapping("cpus: 4", "config")
	if err == nil {
		t.Fatal("parseMapping() expected error")
	}

	if !strings.Contains(err.Error(), "config:") {
		t.Errorf("parseMapping() error = %v, want 'config:'", err)
	}
}

func TestValidateYAML_UnmarshalError(t *testing.T) {
	helpers.SkipTestUnit(t)
	// serial — modifies shared yamlLib

	saved := yamlLib
	defer func() { yamlLib = saved }()

	yamlLib = &mockYAML{unmarshalErr: fmt.Errorf("unmarshal fail")}

	err := validateYAML([]byte("cpus: 4"))
	if err == nil {
		t.Fatal("validateYAML() expected error")
	}

	if !strings.Contains(err.Error(), "invalid YAML") {
		t.Errorf("validateYAML() error = %v, want 'invalid YAML'", err)
	}
}

func TestResolve_ErrEmptyConfig(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	router := NewConfigRouter(nil)
	cfg := InstanceConfig{}

	_, err := router.Resolve(context.Background(), cfg)
	if err == nil {
		t.Fatal("Resolve() expected ErrEmptyConfig")
	}

	if err != ErrEmptyConfig {
		t.Errorf("Resolve() error = %v, want ErrEmptyConfig", err)
	}
}

func equalAny(a, b any) bool {
	if isMap(a) && isMap(b) {
		return equalMaps(a.(map[string]any), b.(map[string]any))
	}

	if isSlice(a) && isSlice(b) {
		return equalSlices(a.([]any), b.([]any))
	}

	return a == b
}

func isMap(v any) bool {
	_, ok := v.(map[string]any)

	return ok
}

func isSlice(v any) bool {
	_, ok := v.([]any)

	return ok
}

func equalMaps(a, b map[string]any) bool {
	if len(a) != len(b) {
		return false
	}

	for k, av := range a {
		bv, ok := b[k]
		if !ok {
			return false
		}

		if !equalAny(av, bv) {
			return false
		}
	}

	return true
}

func equalSlices(a, b []any) bool {
	if len(a) != len(b) {
		return false
	}

	for i := range a {
		if !equalAny(a[i], b[i]) {
			return false
		}
	}

	return true
}
