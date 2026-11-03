package lima

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/goccy/go-yaml"
)

// configPerm is the file permission for Lima instance config files.
const configPerm = 0o600

// AdditionalDisk mirrors one entry of the additionalDisks list in the
// `Limactl list --json` output.
type AdditionalDisk struct {
	Name   string `json:"name"`
	Format bool   `json:"format"`
	FSType string `json:"fsType"`
}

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

// CreateInstance runs `Limactl create` for a new instance.
// The ConfigRouter (if configured) resolves InstanceConfig to YAML and flags.
func (l Ctl) CreateInstance(ctx context.Context, name string, cfg *InstanceConfig) error {
	cmdArgs := []string{SubCommandCreate, TtyFalseFlag, "--name=" + name}

	if cfg != nil && l.Router != nil {
		resolved, err := l.Router.Resolve(ctx, *cfg)
		if err != nil {
			return fmt.Errorf("resolve config: %w", err)
		}

		cmdArgs = append(cmdArgs, resolved.Flags...)
		cmdArgs = append(cmdArgs, "--config=-")

		_, err = l.Run(ctx, cmdArgs...)
		if err != nil {
			return err
		}

		// Write YAML to Lima's instance config directory.
		return l.writeConfig(name, resolved.YAML)
	}

	return ErrCreateInstanceRequiresConfig
}

// writeConfig writes the rendered YAML config to the Lima instance directory.
func (l Ctl) writeConfig(name string, config []byte) error {
	home := l.Home
	if home == "" {
		home = DefaultLimaHome
	}

	// Expand ~ to real home directory.
	if strings.HasPrefix(home, "~") {
		userDir, err := os.UserHomeDir()
		if err == nil {
			home = filepath.Join(userDir, home[2:])
		}
	}

	dir := filepath.Join(home, name)

	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("create instance directory %q: %w", dir, err)
	}

	configFile := filepath.Join(dir, "lima.yaml")

	writeErr := os.WriteFile(configFile, config, configPerm)
	if writeErr != nil {
		return fmt.Errorf("write config %q: %w", configFile, writeErr)
	}

	return nil
}

// StartInstance runs `Limactl start` with a 5-minute timeout to prevent
// hanging when the VZ driver or guest agent fails to report a running status.
func (l Ctl) StartInstance(ctx context.Context, name string) error {
	startCtx, cancel := context.WithTimeout(ctx, DefaultStartInstanceTimeout)
	defer cancel()

	_, err := l.Run(startCtx, "start", name)

	return err
}

// StopInstance runs `Limactl stop`.
func (l Ctl) StopInstance(ctx context.Context, name string) error {
	_, err := l.Run(ctx, "stop", name)

	return err
}

// EditInstance runs `Limactl edit` with the given instance config.
func (l Ctl) EditInstance(ctx context.Context, name string, cfg *InstanceConfig) error {
	cmdArgs := []string{"edit", TtyFalseFlag}

	if cfg != nil && l.Router != nil {
		resolved, err := l.Router.Resolve(ctx, *cfg)
		if err != nil {
			return fmt.Errorf("resolve config: %w", err)
		}

		cmdArgs = append(cmdArgs, resolved.Flags...)
	}

	cmdArgs = append(cmdArgs, name)

	_, err := l.Run(ctx, cmdArgs...)

	return err
}

// DeleteInstance runs `Limactl delete`.
func (l Ctl) DeleteInstance(ctx context.Context, name string) error {
	_, err := l.Run(ctx, "delete", "--force", TtyFalseFlag, name)

	return err
}

// EnableAutostart runs `Limactl autostart enable`.
func (l Ctl) EnableAutostart(ctx context.Context, name string) error {
	_, err := l.Run(ctx, "autostart", "enable", "--condition", "login", name)

	return err
}

// DisableAutostart runs `Limactl autostart disable`.
func (l Ctl) DisableAutostart(ctx context.Context, name string) error {
	_, err := l.Run(ctx, "autostart", "disable", "--condition", "login", name)

	return err
}

// RenameInstance runs `Limactl rename`.
func (l Ctl) RenameInstance(ctx context.Context, oldName, newName string) error {
	_, err := l.Run(ctx, "rename", oldName, newName)

	return err
}

// CloneInstance runs `Limactl clone <from> <name>` with optional edit config.
func (l Ctl) CloneInstance(ctx context.Context, from, name string, cfg *InstanceConfig) error {
	cmdArgs := []string{SubCommandCreate, TtyFalseFlag, from, name}

	if cfg != nil && l.Router != nil {
		resolved, err := l.Router.Resolve(ctx, *cfg)
		if err != nil {
			return fmt.Errorf("resolve config: %w", err)
		}

		cmdArgs = append(cmdArgs, resolved.Flags...)
	}

	_, err := l.Run(ctx, cmdArgs...)

	return err
}

// ProtectInstance runs `Limactl protect <name>`.
func (l Ctl) ProtectInstance(ctx context.Context, name string) error {
	_, err := l.Run(ctx, "protect", name)

	return err
}

// UnprotectInstance runs `Limactl unprotect <name>`.
func (l Ctl) UnprotectInstance(ctx context.Context, name string) error {
	_, err := l.Run(ctx, "unprotect", name)

	return err
}

// ListInstance looks up a single instance via `Limactl list --json`.
func (l Ctl) ListInstance(ctx context.Context, name string) (Instance, error) {
	out, err := l.Run(ctx, "list", "--json", name)
	if err != nil {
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
func (l Ctl) ListAllInstances(ctx context.Context) ([]Instance, error) {
	out, err := l.Run(ctx, "list", "--json")
	if err != nil {
		return nil, err
	}

	trimmed := strings.TrimSpace(out)
	if trimmed == "" {
		return []Instance{}, nil
	}

	var instances []Instance

	err = json.Unmarshal([]byte(trimmed), &instances)
	if err != nil {
		return nil, fmt.Errorf("parse Limactl list output: %w: %s", err, trimmed)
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
}

// ImageLocations returns the template's disk image URLs.
func (t Template) ImageLocations() []string {
	out := make([]string, 0, len(t.Images))
	for _, img := range t.Images {
		if img.Location != "" {
			out = append(out, img.Location)
		}
	}

	return out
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
	out := make([]string, 0, len(c.Images))
	for _, img := range c.Images {
		if img.Location != "" {
			out = append(out, img.Location)
		}
	}

	return out
}

// ResolveTemplate expands a template reference into its effective YAML configuration.
func (l Ctl) ResolveTemplate(ctx context.Context, ref string) (Template, error) {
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

const (
	// TemplateUnknown means the verification could not determine anything.
	TemplateUnknown TemplateMatch = iota
	// TemplateConsistent means the instance uses at least one image from the template.
	TemplateConsistent
	// TemplateMismatch means the instance uses none of the template's images.
	TemplateMismatch
)

// VerifyTemplate checks whether an instance plausibly came from a template by
// comparing their disk image locations. A match is never proof (templates that
// share a base image cannot be distinguished), but a mismatch is definite
// evidence that the instance did not come from the claimed template.
func VerifyTemplate(ctx context.Context, client TemplateClient, ref string, inst Instance) (TemplateMatch, error) {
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
