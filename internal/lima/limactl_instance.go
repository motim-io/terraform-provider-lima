package lima

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/goccy/go-yaml"

	"github.com/motim/terraform-provider-lima/internal/helpers"
)

// Instance mirrors one line of `Limactl list --json` output. Fields that
// are only present while the instance is running are pointers. The network
// key is singular in the CLI output, and the PIDs use uppercase "PID".
type Instance struct {
	Name                  string            `json:"name"`
	Hostname              string            `json:"hostname"`
	Status                string            `json:"status"`
	Dir                   string            `json:"dir"`
	Type                  InstanceType      `json:"vmType"`
	Arch                  Arch              `json:"arch"`
	CPUs                  int               `json:"cpus"`
	Memory                int64             `json:"memory"`
	Disk                  int64             `json:"disk"`
	SSHAddress            string            `json:"sshAddress"`
	SSHConfigFile         string            `json:"sshConfigFile"`
	SSHLocalPort          *int              `json:"sshLocalPort"`
	AutoStartedIdentifier *string           `json:"autoStartedIdentifier"`
	AdditionalDisks       []AdditionalDisk  `json:"additionalDisks"`
	Protected             bool              `json:"protected"`
	LimaVersion           string            `json:"limaVersion"`
	Param                 map[string]string `json:"param,omitempty"`
	DriverPID             *int              `json:"driverPid"`
	HostAgentPID          *int              `json:"hostAgentPid"`
	Errors                []string          `json:"errors"`
	Message               string            `json:"message"`
	Networks              []json.RawMessage `json:"network"`
	Config                json.RawMessage   `json:"config"`
}

// validateYAMLConfig checks that the YAML config is valid.
func validateYAMLConfig(yamlData []byte) error {
	var doc map[string]any

	err := yaml.Unmarshal(yamlData, &doc)
	if err != nil {
		return fmt.Errorf("unmarshal YAML: %w", err)
	}

	if !configuresAnything(doc) {
		return ErrEmptyConfig
	}

	if !hasImages(doc) {
		return ErrInstanceRequiresImages
	}

	return nil
}

// CreateInstance runs `Limactl create` for a new instance.
func (l Controller) CreateInstance(ctx context.Context, name string, resolved *ResolvedConfig) error {
	if resolved != nil && len(resolved.YAML) > 0 {
		err := validateYAMLConfig(resolved.YAML)
		if err != nil {
			return err
		}
	}

	cmdArgs := []string{defaultSubCommandCreate, defaultTtyFalseFlag, "--name=" + name}

	if resolved != nil {
		cmdArgs = append(cmdArgs, resolved.RequiredFlags...)
		cmdArgs = append(cmdArgs, "-")

		_, err := l.RunWithStdin(ctx, cmdArgs, bytes.NewReader(resolved.YAML))
		if err != nil {
			return err
		}

		return nil
	}

	return ErrCreateInstanceRequiresConfig
}

// isInstanceProtected reports whether err indicates a protected instance.
func isInstanceProtected(err error) bool {
	return isErrorReason(err, ErrInstanceProtected, "protected")
}

// StartInstance runs `Limactl start`.
// The timeout is applied by the Service via withStartTimeout.
func (l Controller) StartInstance(ctx context.Context, name string) error {
	_, err := l.Run(ctx, "start", name)

	return err
}

// StopInstance runs `Limactl stop`.
func (l Controller) StopInstance(ctx context.Context, name string) error {
	_, err := l.Run(ctx, "stop", name)

	return err
}

// EditInstance runs `Limactl edit` with the given resolved config. The override
// flags (e.g. --cpus, --memory) carry the in-place changes; protected/autostart
// are handled via explicit protect/unprotect and autostart enable/disable calls
// because limactl edit does not accept those flags.
func (l Controller) EditInstance(ctx context.Context, name string, resolved *ResolvedConfig) error {
	cmdArgs := []string{"edit", defaultTtyFalseFlag}

	if resolved != nil {
		cmdArgs = append(cmdArgs, resolved.OverrideFlags...)
	}

	cmdArgs = append(cmdArgs, name)

	_, err := l.Run(ctx, cmdArgs...)

	return err
}

// DeleteInstance runs `Limactl delete`.
func (l Controller) DeleteInstance(ctx context.Context, name string) error {
	_, err := l.Run(ctx, "delete", "--force", defaultTtyFalseFlag, name)

	return err
}

// EnableAutostart runs `Limactl autostart enable`.
func (l Controller) EnableAutostart(ctx context.Context, name string) error {
	_, err := l.Run(ctx, "autostart", "enable", name)

	return err
}

// DisableAutostart runs `Limactl autostart disable`.
func (l Controller) DisableAutostart(ctx context.Context, name string) error {
	_, err := l.Run(ctx, "autostart", "disable", name)

	return err
}

// RenameInstance runs `Limactl rename`.
func (l Controller) RenameInstance(ctx context.Context, oldName, newName string) error {
	_, err := l.Run(ctx, "rename", oldName, newName)

	return err
}

// CloneInstance runs `Limactl clone <from> <name>` with optional edit config.
func (l Controller) CloneInstance(ctx context.Context, from, name string, resolved *ResolvedConfig) error {
	cmdArgs := []string{defaultSubCommandClone, defaultTtyFalseFlag, from, name}

	if resolved != nil {
		cmdArgs = append(cmdArgs, resolved.OverrideFlags...)
	}

	_, err := l.Run(ctx, cmdArgs...)

	return err
}

// ProtectInstance runs `Limactl protect <name>`.
func (l Controller) ProtectInstance(ctx context.Context, name string) error {
	_, err := l.Run(ctx, "protect", name)

	return err
}

// UnprotectInstance runs `Limactl unprotect <name>`.
func (l Controller) UnprotectInstance(ctx context.Context, name string) error {
	_, err := l.Run(ctx, "unprotect", name)

	return err
}

// ListInstance looks up a single instance via `Limactl list --json`.
func (l Controller) ListInstance(ctx context.Context, name string) (Instance, error) {
	out, err := l.Run(ctx, "list", "--json", name)
	if err != nil {
		if strings.Contains(err.Error(), "unmatched instances") {
			return Instance{}, ErrInstanceNotFound
		}

		return Instance{}, err
	}

	trimmed := strings.TrimSpace(out)
	if trimmed == "" {
		return Instance{}, ErrInstanceNotFound
	}

	var inst Instance

	err = json.Unmarshal([]byte(trimmed), &inst)
	if err != nil {
		return Instance{}, fmt.Errorf("parse Limactl list output: %w: %s", err, trimmed)
	}

	return inst, nil
}

// ListAllInstances returns all Lima instances via `limactl list --json`.
func (l Controller) ListAllInstances(ctx context.Context) ([]Instance, error) {
	out, err := l.Run(ctx, "list", "--json")
	if err != nil {
		return nil, err
	}

	instances, err := helpers.ParseJSONLines[Instance](out)
	if err != nil {
		return nil, fmt.Errorf("parse Limactl list output: %w", err)
	}

	if instances == nil {
		return []Instance{}, nil
	}

	return instances, nil
}

// Template represents a resolved Lima template configuration.
type Template struct {
	Images []TemplateImage `json:"images"`
}

// TemplateImage is one image entry in a resolved template.
type TemplateImage struct {
	Location string `json:"location"`
	Arch     string `json:"arch"`
	Digest   string `json:"digest"`
}

// ImageLocations returns the template's disk image URLs.
func (t Template) ImageLocations() []string {
	return helpers.ImageLocations(t.Images, func(img TemplateImage) string { return img.Location })
}

// InstanceConfigView mirrors the config object from `limactl list --json` output.
type InstanceConfigView struct {
	Images []Image `json:"images"`
}

// Image is one resolved disk image in an instance config.
type Image struct {
	Location string `json:"location"`
	Arch     string `json:"arch"`
}

// ImageLocations returns the instance's resolved disk image URLs.
func (c InstanceConfigView) ImageLocations() []string {
	return helpers.ImageLocations(c.Images, func(img Image) string { return img.Location })
}

// ResolveTemplate expands a template reference into its effective YAML configuration.
//
// The reference is passed through to limactl without transformation.
func (l Controller) ResolveTemplate(ctx context.Context, ref string) (Template, error) {
	out, err := l.Run(ctx, "template", "copy", "--fill", ref, "-")
	if err != nil {
		return Template{}, fmt.Errorf("resolve template %q: %w", ref, err)
	}

	var tmpl Template

	yamlErr := yaml.Unmarshal([]byte(out), &tmpl)
	if yamlErr != nil {
		return Template{}, fmt.Errorf("parse resolved template %q: %w", ref, yamlErr)
	}

	return tmpl, nil
}

// TemplateMatch describes the result of verifying a template against an instance.
type TemplateMatch int

// VerifyTemplate checks whether an instance plausibly came from a template by
// comparing their disk image locations. A match is never proof (templates that
// share a base image cannot be distinguished), but a mismatch is definite
// evidence that the instance did not come from the claimed template.
func verifyTemplate(ctx context.Context, client TemplateClient, ref string, inst Instance) (TemplateMatch, error) {
	var config InstanceConfigView

	configErr := json.Unmarshal(inst.Config, &config)
	if configErr != nil {
		return TemplateUnknown, fmt.Errorf("parse instance config: %w", configErr)
	}

	instanceImages := config.ImageLocations()
	if len(instanceImages) == 0 {
		return TemplateUnknown, nil
	}

	tmpl, err := client.ResolveTemplate(ctx, ref)
	if err != nil {
		return TemplateUnknown, fmt.Errorf("resolve template %q: %w", ref, err)
	}

	templateImages := tmpl.ImageLocations()
	if len(templateImages) == 0 {
		return TemplateUnknown, nil
	}

	have := make(map[string]struct{}, len(instanceImages))
	for _, loc := range instanceImages {
		have[loc] = struct{}{}
	}

	for _, loc := range templateImages {
		if _, ok := have[loc]; ok {
			return TemplateConsistent, nil
		}
	}

	return TemplateMismatch, nil
}
