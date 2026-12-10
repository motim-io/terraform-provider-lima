package lima

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/goccy/go-yaml"
)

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

// CreateInstance runs `Limactl create` for a new instance. A name collision
// is wrapped with ErrInstanceExists; a disk-in-use refusal with ErrDiskInUse.
func (l Controller) CreateInstance(ctx context.Context, name string, resolved *ResolvedConfig) error {
	err := validateSocketPath(name, l.Home)
	if err != nil {
		return err
	}

	if resolved != nil && len(resolved.YAML) > 0 {
		err := validateYAMLConfig(resolved.YAML)
		if err != nil {
			return err
		}
	}

	cmdArgs := []string{defaultSubCommandCreate, defaultTtyFalseFlag, "--name=" + name}

	if resolved != nil {
		cmdArgs = append(cmdArgs, "-")

		_, err := l.RunWithStdin(ctx, cmdArgs, bytes.NewReader(resolved.YAML))
		if err != nil && isInstanceExists(err) {
			return fmt.Errorf("%w: %w", ErrInstanceExists, err)
		}

		if err != nil && isDiskInUse(err) {
			return fmt.Errorf("%w: %w", ErrDiskInUse, err)
		}

		return err
	}

	return ErrCreateInstanceRequiresConfig
}

// ValidateInstance runs `Limactl validate` on the resolved config — Lima's
// authoritative template validation (full limayaml load + validate + VM type
// resolution). Lima reads a config from a file path and derives the instance
// name from that file name, so the YAML is written to a private temp directory
// first. The name is used only for error context: the provider does not
// constrain name shape, so it is not safe to embed in a file path.
func (l Controller) ValidateInstance(ctx context.Context, name string, resolved *ResolvedConfig) error {
	if resolved == nil || len(resolved.YAML) == 0 {
		return nil
	}

	dir, err := os.MkdirTemp("", validateTempDirPattern)
	if err != nil {
		// coverage: MkdirTemp fails only when the system temp dir is unwritable.
		return fmt.Errorf("validate instance %q: %w", name, err)
	}

	defer func() { _ = os.RemoveAll(dir) }()

	configPath := filepath.Join(dir, validateTempFileName)

	err = os.WriteFile(configPath, resolved.YAML, validateTempFilePerm)
	if err != nil {
		// coverage: WriteFile on a fresh file in a private dir never fails.
		return fmt.Errorf("validate instance %q: %w", name, err)
	}

	_, err = l.Run(ctx, defaultSubCommandValidate, defaultTtyFalseFlag, configPath)
	if err != nil {
		return fmt.Errorf("validate instance %q: %w", name, err)
	}

	return nil
}

// isInstanceExists reports whether err indicates an instance name collision.
func isInstanceExists(err error) bool {
	return isErrorReason(err, ErrInstanceExists, "already exists")
}

// isInstanceProtected reports whether err indicates a protected instance.
func isInstanceProtected(err error) bool {
	return isErrorReason(err, ErrInstanceProtected, "protected")
}

// StartInstance runs `Limactl start` with the given start timeout passed via
// --timeout: Lima waits for the instance to reach Running and exits
// gracefully when the timeout expires (its default is 10 minutes). A
// non-positive timeout omits the flag and keeps Lima's own default. A name
// collision is wrapped with ErrInstanceExists; a disk-in-use refusal — an
// additional disk locked by another instance — is wrapped with ErrDiskInUse.
func (l Controller) StartInstance(ctx context.Context, name string, timeout time.Duration) error {
	cmdArgs := []string{"start", name}

	if timeout > 0 {
		cmdArgs = append(cmdArgs, "--timeout="+timeout.String())
	}

	_, err := l.Run(ctx, cmdArgs...)
	if err != nil && isInstanceExists(err) {
		return fmt.Errorf("%w: %w", ErrInstanceExists, err)
	}

	if err != nil && isDiskInUse(err) {
		return fmt.Errorf("%w: %w", ErrDiskInUse, err)
	}

	return err
}

// StopInstance runs `Limactl stop`.
func (l Controller) StopInstance(ctx context.Context, name string) error {
	_, err := l.Run(ctx, "stop", name)

	return err
}

// ForceStopInstance runs `Limactl stop --force` (stop.go: "Force stop the
// instance"). The Service uses it as a retry after a failed graceful stop.
func (l Controller) ForceStopInstance(ctx context.Context, name string) error {
	_, err := l.Run(ctx, "stop", "--force", name)

	return err
}

// EditInstance runs `Limactl edit` with the given resolved config. The override
// flags (e.g. --cpus, --memory) carry the in-place changes; list values that
// have no dedicated edit flags (mounts, portForwards, additionalDisks) ride
// along as `--set` yq expressions; protected/autostart are handled via
// explicit protect/unprotect and autostart enable/disable calls because
// limactl edit does not accept those flags.
func (l Controller) EditInstance(ctx context.Context, name string, resolved *ResolvedConfig) error {
	cmdArgs := []string{"edit", defaultTtyFalseFlag}

	if resolved != nil {
		cmdArgs = append(cmdArgs, resolved.OverrideFlags...)

		for _, expr := range resolved.SetExpressions {
			cmdArgs = append(cmdArgs, "--set", expr)
		}
	}

	cmdArgs = append(cmdArgs, name)

	_, err := l.Run(ctx, cmdArgs...)

	return err
}

// DeleteInstance runs `Limactl delete`. The CLI refuses to delete a protected
// instance; that refusal is wrapped with ErrInstanceProtected.
func (l Controller) DeleteInstance(ctx context.Context, name string) error {
	_, err := l.Run(ctx, "delete", "--force", defaultTtyFalseFlag, name)
	if err != nil && isInstanceProtected(err) {
		return fmt.Errorf("%w: %w", ErrInstanceProtected, err)
	}

	return err
}

// EnableAutostart runs `Limactl autostart enable` with the declarative
// flags: `--condition=<condition>`, `--keep-alive=<keepAlive>`, and (when
// non-empty) `--user=<user>` (autostart.go: condition defaults to "login",
// keep-alive to true, user to $USER). An empty condition falls back to Lima's
// default; the user flag is only honored by Lima with the "boot" condition.
func (l Controller) EnableAutostart(ctx context.Context, name, condition string, keepAlive bool, user string) error {
	if condition == "" {
		condition = defaultAutostartCondition
	}

	args := []string{
		"autostart", "enable",
		"--condition=" + condition,
		fmt.Sprintf("--keep-alive=%t", keepAlive),
	}

	if user != "" {
		args = append(args, "--user="+user)
	}

	args = append(args, name)

	_, err := l.Run(ctx, args...)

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
	err := validateSocketPath(name, l.Home)
	if err != nil {
		return err
	}

	cmdArgs := []string{defaultSubCommandClone, defaultTtyFalseFlag, from, name}

	if resolved != nil {
		cmdArgs = append(cmdArgs, resolved.OverrideFlags...)
	}

	_, err = l.Run(ctx, cmdArgs...)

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
		if isErrorReason(err, ErrInstanceNotFound, "unmatched instances") {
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
	return l.listJSONLines[Instance](ctx, "list", "list", "--json")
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

// ExecInInstance runs a command inside the guest VM via `limactl shell`.
// The command is executed non-interactively using `sh -c`.
func (l Controller) ExecInInstance(ctx context.Context, name string, command string) error {
	_, err := l.Run(ctx, "shell", defaultTtyFalseFlag, name, "--", "sh", "-c", command)

	return err
}
