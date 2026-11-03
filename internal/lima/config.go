package lima

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"sort"
	"strings"

	"github.com/goccy/go-yaml"
)

const (
	// defaultIndentSize is the number of spaces used for YAML indentation.
	defaultIndentSize = 2
)

// YAML is the interface for YAML serialization operations.
// It abstracts the underlying library so tests can inject mocks.
type YAML interface {
	Marshal(v any) ([]byte, error)
	Unmarshal(data []byte, v any) error
	MarshalWithOptions(v any, opts ...any) ([]byte, error)
}

// goYAML wraps goccy/go-yaml for dependency injection.
type goYAML struct{}

func (g goYAML) Marshal(v any) ([]byte, error) {
	return yaml.Marshal(v)
}

func (g goYAML) Unmarshal(data []byte, v any) error {
	return yaml.Unmarshal(data, v)
}

func (g goYAML) MarshalWithOptions(v any, opts ...any) ([]byte, error) {
	yamlOpts := make([]yaml.EncodeOption, len(opts))
	for i, opt := range opts {
		yamlOpts[i] = opt.(yaml.EncodeOption)
	}

	return yaml.MarshalWithOptions(v, yamlOpts...)
}

// Config render errors.
var (
	// ErrNoTemplateClient is returned when template resolution is requested without a client.
	ErrNoTemplateClient = errors.New("template specified but no template client available")
	// ErrEmptyConfig is returned when the rendered configuration contains no meaningful settings.
	ErrEmptyConfig = errors.New("rendered an empty Lima configuration: set template, config, or at least one VM attribute")
	// ErrYAMLInvalid is returned when YAML cannot be parsed.
	ErrYAMLInvalid = errors.New("invalid YAML")
	// ErrYAMLNotMapping is returned when YAML is not a mapping.
	ErrYAMLNotMapping = errors.New("YAML must be a mapping (key: value pairs)")
	// ErrTemplateNotFound is returned when a template file does not exist.
	ErrTemplateNotFound = errors.New("template does not exist")
)

// InstanceConfig is the typed subset of Lima configuration the provider generates.
//
// Field names and YAML keys were taken from the resolved config object that
// Lima emits in `limactl list --format json`, so they are Lima's own spelling
// rather than a guess.
type InstanceConfig struct {
	// Template is a Lima template reference such as "template:ubuntu", or a
	// path to a local template file. Mutually exclusive with Config.
	Template string

	// Config is a complete Lima YAML document supplied by the user.
	// Overlays on top of Template (if provided).
	Config string

	// CPUs is the number of virtual CPUs.
	CPUs int

	// Memory is the memory size, for example "4GiB" or "8192MiB".
	Memory string

	// Disk is the primary disk size in GB, for example "50GiB".
	Disk string

	// Arch is the machine architecture.
	Arch Arch

	// VMType is the VM backend, for example "vz" or "qemu".
	VMType InstanceType

	// MountType is the host-guest mount mechanism.
	MountType MountType

	// ContainerdMode is the containerd installation mode.
	ContainerdMode ContainerdMode

	// NetworkMode is the networking mode.
	NetworkMode NetworkMode

	// AdditionalDisks are Lima disks to attach to the instance.
	AdditionalDisks []AdditionalDisk

	// Protected enables Lima deletion protection.
	Protected bool

	// Autostart enables Lima autostart on boot.
	Autostart bool

	// Plain disables Lima extra features (containerd, DNS, etc.).
	Plain bool
}

// ResolvedConfig is the output of ConfigRouter.Resolve.
type ResolvedConfig struct {
	// YAML is the final rendered Lima configuration document.
	YAML []byte
	// Flags are CLI flags not supported via YAML (e.g. --name, --tty).
	Flags []string
	// Hash is the SHA-256 digest of the rendered YAML for drift detection.
	Hash string
}

// ConfigRouterOption configures a ConfigRouter.
type ConfigRouterOption interface {
	apply(*ConfigRouter)
}

// yamlOption is a ConfigRouterOption that sets the YAML implementation.
type yamlOption struct{ y YAML }

func (o yamlOption) apply(r *ConfigRouter) { r.yaml = o.y }

// WithYAML sets the YAML implementation on a ConfigRouter.
// Use in tests to inject mocks: NewConfigRouter(nil, WithYAML(&mockYAML{})).
func WithYAML(y YAML) ConfigRouterOption {
	return yamlOption{y: y}
}

// ConfigRouter is the single public entry point for Lima configuration generation.
//
// It resolves a template (or raw config), merges typed fields, applies overrides,
// validates the result, and returns the final YAML with any CLI flags needed.
type ConfigRouter struct {
	client TemplateClient
	yaml   YAML
}

// NewConfigRouter creates a ConfigRouter that uses the given client for
// template resolution. Pass nil to skip template resolution (raw config only).
// Optional ConfigRouterOptions can be passed to customize behavior (e.g. WithYAML for testing).
func NewConfigRouter(client TemplateClient, opts ...ConfigRouterOption) *ConfigRouter {
	r := &ConfigRouter{
		client: client,
		yaml:   goYAML{}, // production default
	}

	for _, opt := range opts {
		opt.apply(r)
	}

	return r
}

// Resolve produces the final Lima configuration from typed input.
//
// Merge cascade (lowest → highest priority):
//
//  1. Template Lima — resolvido via TemplateClient ou lido do disco. Erro se inexistente.
//
//  2. Config — YAML string ou path fornecido pelo usuário. Sobrescreve template.
//
//  3. Typed fields — campos tipados de InstanceConfig (CPUs, Memory, etc.).
//     Sobrescrevem template e config. Sempre aplicados.
//
//  4. Validação YAML + hash SHA-256.
//
//  5. Retorna ResolvedConfig com YAML final, flags CLI e hash.
func (r *ConfigRouter) Resolve(ctx context.Context, cfg InstanceConfig) (*ResolvedConfig, error) {
	err := r.validateInput(cfg)
	if err != nil {
		return nil, err
	}

	doc, err := r.resolveBase(ctx, cfg)
	if err != nil {
		return nil, err
	}

	err = r.applyOverrides(cfg, &doc)
	if err != nil {
		return nil, err
	}

	if !configuresAnything(doc) {
		return nil, ErrEmptyConfig
	}

	out, err := r.marshalDeterministic(doc)
	if err != nil {
		return nil, fmt.Errorf("serialising Lima configuration: %w", err)
	}

	err = r.validateYAML(out)
	if err != nil {
		return nil, err
	}

	return &ResolvedConfig{
		YAML:  out,
		Flags: buildFlags(cfg),
		Hash:  hashDocument(out),
	}, nil
}

// validateInput checks for configuration errors.
func (r *ConfigRouter) validateInput(cfg InstanceConfig) error {
	if strings.HasPrefix(cfg.Template, "template:") && r.client == nil {
		return ErrNoTemplateClient
	}

	return nil
}

// resolveBase merges template and config into a single document.
// Template is the base, config overlays on top.
// Returns an empty map when neither is provided.
func (r *ConfigRouter) resolveBase(ctx context.Context, cfg InstanceConfig) (map[string]any, error) {
	var doc map[string]any

	if cfg.Template != "" {
		var err error

		doc, err = r.resolveTemplate(ctx, cfg.Template)
		if err != nil {
			return nil, err
		}
	}

	if cfg.Config != "" {
		overlay, err := r.parseMapping(cfg.Config, "config")
		if err != nil {
			return nil, err
		}

		doc = mergeMaps(doc, overlay)
	}

	if doc == nil {
		doc = map[string]any{}
	}

	return doc, nil
}

// resolveTemplate resolves a template reference to a configuration map.
func (r *ConfigRouter) resolveTemplate(ctx context.Context, ref string) (map[string]any, error) {
	if !strings.HasPrefix(ref, "template:") {
		return r.resolveLocalTemplate(ref)
	}

	return r.resolveLimaTemplate(ctx, ref)
}

// resolveLocalTemplate reads a local template file.
func (r *ConfigRouter) resolveLocalTemplate(path string) (map[string]any, error) {
	if !templateExists(path) {
		return nil, fmt.Errorf("%w: %q", ErrTemplateNotFound, path)
	}

	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read template %q: %w", path, err)
	}

	return r.parseMapping(string(data), "template")
}

// resolveLimaTemplate resolves a Lima template reference via the client.
func (r *ConfigRouter) resolveLimaTemplate(ctx context.Context, ref string) (map[string]any, error) {
	tmpl, err := r.client.ResolveTemplate(ctx, ref)
	if err != nil {
		return nil, fmt.Errorf("resolve template %q: %w", ref, err)
	}

	doc := map[string]any{
		"base": []any{
			map[string]any{"url": ref},
		},
	}

	for _, img := range tmpl.Images {
		if img.Location != "" {
			doc["images"] = append(docImages(doc), map[string]any{
				"location": img.Location,
				"arch":     img.Arch,
			})
		}
	}

	return doc, nil
}

// applyOverrides merges typed fields and user overrides into the config.
func (r *ConfigRouter) applyOverrides(cfg InstanceConfig, doc *map[string]any) error {
	typedTree, err := r.toTypedTree(cfg)
	if err != nil {
		return fmt.Errorf("encoding typed attributes: %w", err)
	}

	*doc = mergeMaps(*doc, typedTree)

	return nil
}

// buildFlags produces CLI flags that limactl needs but are not represented in YAML.
func buildFlags(cfg InstanceConfig) []string {
	var flags []string

	if cfg.Protected {
		flags = append(flags, "--protected")
	}

	if cfg.Autostart {
		flags = append(flags, "--autostart")
	}

	return flags
}

// parseMapping decodes a YAML document that must be a mapping.
func (r *ConfigRouter) parseMapping(src, field string) (map[string]any, error) {
	var parsed any

	err := r.yaml.Unmarshal([]byte(src), &parsed)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", field, ErrYAMLInvalid)
	}

	if parsed == nil {
		return map[string]any{}, nil
	}

	m, ok := normalizeValue(parsed).(map[string]any)
	if !ok {
		return nil, fmt.Errorf("%s: %w", field, ErrYAMLNotMapping)
	}

	return m, nil
}

// toTypedTree round-trips a typed InstanceConfig through YAML into a generic tree.
// Zero-valued fields are filtered out so only explicitly set attributes override
// the template / config base.
func (r *ConfigRouter) toTypedTree(input any) (map[string]any, error) {
	if input == nil {
		return nil, fmt.Errorf("toTypedTree: input is nil")
	}

	marshalled, err := r.yaml.Marshal(input)
	if err != nil {
		return nil, fmt.Errorf("marshal typed config: %w", err)
	}

	var decoded any

	err = r.yaml.Unmarshal(marshalled, &decoded)
	if err != nil {
		return nil, fmt.Errorf("unmarshal typed config: %w", err)
	}

	if decoded == nil {
		return map[string]any{}, nil
	}

	m, ok := normalizeValue(decoded).(map[string]any)
	if !ok {
		return map[string]any{}, nil
	}

	return filterZeroValues(m), nil
}

// filterZeroValues removes entries whose value is the zero value for its type.
// This ensures typed overlays only touch fields the user explicitly set.
func filterZeroValues(m map[string]any) map[string]any {
	out := make(map[string]any, len(m))

	for key, value := range m {
		if !isZero(value) {
			out[key] = value
		}
	}

	return out
}

// isZero reports whether a value is the zero value for its type.
func isZero(v any) bool {
	switch val := v.(type) {
	case int:
		return val == 0
	case int8:
		return val == 0
	case int16:
		return val == 0
	case int32:
		return val == 0
	case int64:
		return val == 0
	case uint:
		return val == 0
	case uint8:
		return val == 0
	case uint16:
		return val == 0
	case uint32:
		return val == 0
	case uint64:
		return val == 0
	case float32:
		return val == 0
	case float64:
		return val == 0
	case string:
		return val == ""
	case bool:
		return !val
	case map[string]any:
		return len(val) == 0
	case []any:
		return len(val) == 0
	default:
		return v == nil
	}
}

// normalizeValue converts any map[any]any produced by the YAML decoder into
// map[string]any, recursively, so merging and marshalling have one shape to
// handle. Scalars are returned untouched: no int is coerced to string and no
// string to bool.
func normalizeValue(value any) any {
	switch typed := value.(type) {
	case map[string]any:
		out := make(map[string]any, len(typed))
		for key, val := range typed {
			out[key] = normalizeValue(val)
		}

		return out
	case map[any]any:
		out := make(map[string]any, len(typed))
		for key, val := range typed {
			out[fmt.Sprint(key)] = normalizeValue(val)
		}

		return out
	case []any:
		out := make([]any, len(typed))
		for idx, val := range typed {
			out[idx] = normalizeValue(val)
		}

		return out
	default:
		return value
	}
}

// mergeMaps returns a new tree with src merged over dst.
//
// Mappings merge key by key so an override can touch one nested field without
// discarding its siblings. Sequences are merged element-by-element when the
// elements are objects with a "name" field — matching elements are deep-merged,
// unmatched elements from either side are preserved. When elements lack a "name"
// field the source sequence replaces the destination (no identity exists for a
// meaningful merge). An explicit null removes the key, which is the only way to
// unset something a template set.
func mergeMaps(dst, src map[string]any) map[string]any {
	out := make(map[string]any, len(dst)+len(src))
	for key, value := range dst {
		out[key] = deepCopy(value)
	}

	for key, value := range src {
		if value == nil {
			out[key] = nil

			continue
		}

		existing, ok := out[key]
		if !ok {
			out[key] = deepCopy(value)

			continue
		}

		existingMap, existingIsMap := existing.(map[string]any)

		srcMap, srcIsMap := value.(map[string]any)
		if existingIsMap && srcIsMap {
			out[key] = mergeMaps(existingMap, srcMap)

			continue
		}

		existingSlice, existingIsSlice := existing.([]any)

		srcSlice, srcIsSlice := value.([]any)
		if existingIsSlice && srcIsSlice {
			out[key] = mergeSlice(existingSlice, srcSlice)

			continue
		}

		out[key] = deepCopy(value)
	}

	return out
}

// mergeSlice merges two slices of objects aligned by their "name" field.
//
// Each element is expected to be a map[string]any with an optional "name" key.
// Elements present in both slices (matched by name) are deep-merged. Elements
// present in only one slice are preserved. When any source element has no "name"
// field the source replaces the destination entirely (no identity for merging).
func mergeSlice(dst, src []any) []any {
	// Check if any source element lacks a "name" field.
	// If so, src replaces dst (fallback — no identity for merging).
	for _, elem := range src {
		elemMap, isMap := elem.(map[string]any)
		if !isMap {
			continue
		}

		if _, hasName := elemMap["name"]; !hasName {
			if copied, ok := deepCopy(src).([]any); ok {
				return copied
			}

			return src
		}
	}

	// Build a map of source elements by name.
	srcByName, orderedNames := buildSrcByName(src)

	// Track which src names have been matched.
	matched := make(map[string]bool)

	// Iterate over dst elements in order and merge.
	result := mergeDstOverSrc(dst, srcByName, matched)

	// Append any unmatched src elements.
	for _, name := range orderedNames {
		if !matched[name] {
			result = append(result, deepCopy(srcByName[name]))
		}
	}

	return result
}

// mergeDstOverSrc iterates over dst elements, merging each with its src counterpart.
func mergeDstOverSrc(dst []any, srcByName map[string]any, matched map[string]bool) []any {
	out := make([]any, 0, len(dst))

	for _, elem := range dst {
		elemMap, isMap := elem.(map[string]any)
		if !isMap {
			out = append(out, deepCopy(elem))

			continue
		}

		name, _ := elemMap["name"].(string)
		if srcElem, found := srcByName[name]; found {
			matched[name] = true

			srcMap, ok := srcElem.(map[string]any)
			if !ok {
				out = append(out, deepCopy(elem))

				continue
			}

			merged := mergeMaps(elemMap, srcMap)
			out = append(out, merged)
		} else {
			out = append(out, deepCopy(elem))
		}
	}

	return out
}

// buildSrcByName builds a name-indexed map from a slice and preserves insertion order.
func buildSrcByName(src []any) (map[string]any, []string) {
	srcByName := make(map[string]any)

	var orderedNames []string

	for _, elem := range src {
		elemMap, isMap := elem.(map[string]any)
		if !isMap {
			continue
		}

		name, _ := elemMap["name"].(string)
		srcByName[name] = elemMap

		if name != "" {
			orderedNames = append(orderedNames, name)
		}
	}

	return srcByName, orderedNames
}

// configuresAnything reports whether a rendered document sets anything at all.
func configuresAnything(doc map[string]any) bool {
	for _, value := range doc {
		if value != nil {
			return true
		}
	}

	return false
}

// deepCopy creates a deep copy of a YAML tree.
func deepCopy(input any) any {
	switch typed := input.(type) {
	case map[string]any:
		out := make(map[string]any, len(typed))
		for key, val := range typed {
			out[key] = deepCopy(val)
		}

		return out
	case []any:
		out := make([]any, len(typed))
		for idx, val := range typed {
			out[idx] = deepCopy(val)
		}

		return out
	default:
		return input
	}
}

// marshalDeterministic serialises a tree with sorted keys at every level.
func (r *ConfigRouter) marshalDeterministic(doc map[string]any) ([]byte, error) {
	ordered := toOrdered(doc)

	result, err := r.yaml.MarshalWithOptions(ordered,
		yaml.Indent(defaultIndentSize),
		yaml.UseLiteralStyleIfMultiline(true),
	)
	if err != nil {
		return nil, fmt.Errorf("serialising Lima configuration: %w", err)
	}

	return result, nil
}

// toOrdered converts maps into yaml.MapSlice with sorted keys, recursively.
func toOrdered(value any) any {
	switch typed := value.(type) {
	case map[string]any:
		keys := make([]string, 0, len(typed))
		for key := range typed {
			keys = append(keys, key)
		}

		sort.Strings(keys)

		ms := make(yaml.MapSlice, 0, len(keys))
		for _, key := range keys {
			ms = append(ms, yaml.MapItem{Key: key, Value: toOrdered(typed[key])})
		}

		return ms
	case []any:
		out := make([]any, len(typed))
		for idx, val := range typed {
			out[idx] = toOrdered(val)
		}

		return out
	default:
		return value
	}
}

// docImages returns the images slice from the doc, or nil if absent.
func docImages(doc map[string]any) []any {
	if value, ok := doc["images"]; ok {
		if imgs, ok := value.([]any); ok {
			return imgs
		}
	}

	return nil
}

// hashDocument computes the SHA-256 hash of a document, prefixed with "sha256:".
func hashDocument(doc []byte) string {
	hash := sha256.Sum256(doc)

	return "sha256:" + hex.EncodeToString(hash[:])
}

// validateYAML checks that the document is valid YAML and is a mapping.
func (r *ConfigRouter) validateYAML(doc []byte) error {
	var data any

	err := r.yaml.Unmarshal(doc, &data)
	if err != nil {
		return fmt.Errorf("invalid YAML: %w", err)
	}

	_, ok := data.(map[string]any)
	if !ok {
		return ErrYAMLNotMapping
	}

	return nil
}

// templateExists checks if a template file or directory exists.
func templateExists(path string) bool {
	info, err := os.Stat(path)
	if err != nil {
		return false
	}

	return info.Mode().IsRegular() || info.IsDir()
}
