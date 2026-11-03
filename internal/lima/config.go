package lima

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/goccy/go-yaml"
)

// Config render errors.
var (
	ErrTemplateRawExclusive = errors.New("template and raw config are mutually exclusive")
	ErrMissingTemplate      = errors.New("either template or raw config must be set")
	ErrYAMLNotMapping       = errors.New("YAML must be a mapping (key: value pairs)")
	// ErrTemplateNotFound is returned when a template file does not exist.
	ErrTemplateNotFound = errors.New("template does not exist")
)

// RenderRequest contains the layers for rendering a Lima instance configuration.
type RenderRequest struct {
	Template      string            // Template source (built-in name, URL, or YAML path)
	RawConfig     string            // Raw YAML config — replaces template entirely
	Typed         map[string]string // Typed attributes rendered as yq expressions
	Overrides     []string          // Additional yq expressions merged last
	YQExpressions []string          // Full yq expressions applied via yqlib (last step)
}

// render renders a Lima configuration document.
// Returns the rendered YAML as bytes and any error encountered.
func render(req RenderRequest) ([]byte, error) {
	err := validateRenderRequest(req)
	if err != nil {
		return nil, err
	}

	// Validate template exists if it's a local path.
	if req.Template != "" && req.RawConfig == "" && !templateExists(req.Template) {
		return nil, fmt.Errorf("%w: %q", ErrTemplateNotFound, req.Template)
	}

	doc := req.RawConfig
	if doc == "" {
		doc = req.Template
	}

	if req.Typed != nil {
		doc = mergeTypedIntoConfig(doc, req.Typed)
	}

	if len(req.Overrides) > 0 {
		doc = mergeOverrides(doc, req.Overrides)
	}

	out := []byte(doc)

	// Validate rendered YAML.
	err = validateYAML(out)
	if err != nil {
		return nil, err
	}

	return out, nil
}

// validateRenderRequest checks for mutually exclusive fields.
func validateRenderRequest(req RenderRequest) error {
	if req.RawConfig != "" && req.Template != "" {
		return ErrTemplateRawExclusive
	}

	if req.RawConfig == "" && req.Template == "" {
		return ErrMissingTemplate
	}

	return nil
}

// mergeTypedIntoConfig merges typed key-value pairs into a YAML document string.
// It performs simple key=value replacement for supported YAML structures.
func mergeTypedIntoConfig(doc string, typed map[string]string) string {
	if len(typed) == 0 {
		return doc
	}

	lines := strings.Split(doc, "\n")
	result := make([]string, 0, len(lines))

	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		matched := false

		for key, value := range typed {
			prefix := key + ":"
			if strings.HasPrefix(trimmed, prefix) || strings.HasPrefix(trimmed, key+" ") {
				indent := line[:len(line)-len(trimmed)]
				result = append(result, indent+prefix+" "+value)
				matched = true

				break
			}
		}

		if !matched {
			result = append(result, line)
		}
	}

	return strings.Join(result, "\n")
}

// mergeOverrides appends override expressions as new lines.
func mergeOverrides(doc string, overrides []string) string {
	if len(overrides) == 0 {
		return doc
	}

	separator := "\n# Provider overrides\n"
	combined := strings.Join(overrides, "\n")

	return doc + separator + combined
}

// hashDocument computes the SHA-256 hash of a document.
func hashDocument(doc []byte) string {
	hash := sha256.Sum256(doc)

	return hex.EncodeToString(hash[:])
}

// plainMode checks if the config indicates plain mode (no extra features).
// Uses YAML parsing for accurate detection, avoiding false positives from
// comments or string values containing "plain: true".
func plainMode(config []byte) bool {
	var data any

	err := yaml.Unmarshal(config, &data)
	if err != nil {
		return false
	}

	mapping, isMapping := data.(map[string]any)
	if !isMapping {
		return false
	}

	val, hasPlain := mapping["plain"]
	if !hasPlain {
		return false
	}

	_, isBool := val.(bool)

	return isBool
}

// validateYAML checks that the document is valid YAML and is a mapping.
func validateYAML(doc []byte) error {
	var data any

	err := yaml.Unmarshal(doc, &data)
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
