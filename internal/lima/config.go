package lima

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/goccy/go-yaml"
	"github.com/mikefarah/yq/v4/pkg/yqlib"
)

// Config render errors.
var (
	ErrTemplateRawExclusive = errors.New("template and raw config are mutually exclusive")
	ErrMissingTemplate      = errors.New("either template or raw config must be set")
	ErrYAMLNotMapping       = errors.New("YAML must be a mapping (key: value pairs)")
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
	if req.Template != "" && req.RawConfig == "" && templateExists(req.Template) == false {
		return nil, fmt.Errorf("template %q does not exist", req.Template)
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

	// Apply yq expressions using yqlib (last step).
	if len(req.YQExpressions) > 0 {
		doc, err = applyYQExpressions(doc, req.YQExpressions)
		if err != nil {
			return nil, err
		}
	}

	out := []byte(doc)

	// Validate rendered YAML.
	if err = validateYAML(out); err != nil {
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

// applyYQExpressions evaluates yq expressions against a YAML document and returns the result.
// Each expression is applied in order, with the output of one feeding into the next.
func applyYQExpressions(doc string, expressions []string) (string, error) {
	if len(expressions) == 0 {
		return doc, nil
	}

	// Initialize yqlib expression parser.
	yqlib.InitExpressionParser()

	// Disable access to environment variables and file loading functions for security.
	yqlib.ConfiguredSecurityPreferences.DisableEnvOps = true
	yqlib.ConfiguredSecurityPreferences.DisableFileOps = true

	decoder := yqlib.NewYamlDecoder(yqlib.ConfiguredYamlPreferences)

	result := doc
	for _, expr := range expressions {
		if expr == "" {
			continue
		}

		encoder := yqlib.NewYamlEncoder(yqlib.ConfiguredYamlPreferences.Copy())
		out, err := yqlib.NewStringEvaluator().EvaluateAll(expr, result, encoder, decoder)
		if err != nil {
			return "", fmt.Errorf("apply yq expression %q: %w", expr, err)
		}

		result = out
	}

	return result, nil
}

