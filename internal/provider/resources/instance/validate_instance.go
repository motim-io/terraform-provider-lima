package instance

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/motim/terraform-provider-lima/internal/helpers"
	"github.com/motim/terraform-provider-lima/internal/lima"
)

var errDuplicatePortForward = errors.New("duplicate port forward")
var errDuplicateMountLocation = errors.New("duplicate mount location")

// ValidateResourceConfig implements resource.ResourceWithValidateConfig.
func ValidateResourceConfig(ctx context.Context,
	req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse,
) {
	if req.Config.Raw.IsNull() {
		return
	}

	var model Model
	resp.Diagnostics.Append(req.Config.Get(ctx, &model)...)

	if resp.Diagnostics.HasError() {
		return
	}

	validateName(&model, &resp.Diagnostics)
	validateInstanceSource(&model, &resp.Diagnostics)
	validateTemplateConfig(&model, &resp.Diagnostics)
	validatePlainMode(&model, &resp.Diagnostics)
	validateKnownValue(&model, &resp.Diagnostics)
	validateConfigYAML(&model, &resp.Diagnostics)
	validateConfigOverridesYAML(&model, &resp.Diagnostics)

	err := validateDuplicatePortForwards(ctx, &model)
	if err != nil {
		resp.Diagnostics.AddAttributeError(
			path.Root("port_forwards"),
			"Duplicate port forward", err.Error())
	}

	err = validateDuplicateMounts(ctx, &model)
	if err != nil {
		resp.Diagnostics.AddAttributeError(
			path.Root("mounts"),
			"Duplicate mount", err.Error())
	}
}

// validateTemplateConfig checks mutual exclusion between template and raw_config.
func validateTemplateConfig(model *Model, diags *diag.Diagnostics) {
	templateSet := !model.Template.IsNull() && !model.Template.IsUnknown()
	rawConfigSet := !model.RawConfig.IsNull() && !model.RawConfig.IsUnknown()

	if templateSet && rawConfigSet {
		diags.AddAttributeError(
			path.Root("raw_config"),
			"Mutually exclusive attributes",
			"`template` and `raw_config` are mutually exclusive; set at most one.",
		)
	}
}

// validatePlainMode warns if mounts or port_forwards are set alongside plain mode.
func validatePlainMode(model *Model, diags *diag.Diagnostics) {
	if !hasMountsOrPortForwards(model) {
		return
	}

	warnPlainModeYAML("config", model.Config, diags)
	warnPlainModeYAML("config_overrides", model.ConfigOverrides, diags)
}

// hasMountsOrPortForwards returns true if mounts or port_forwards are set.
func hasMountsOrPortForwards(model *Model) bool {
	return !model.Mount.IsNull() && !model.Mount.IsUnknown() ||
		!model.PortForward.IsNull() && !model.PortForward.IsUnknown()
}

// warnPlainModeYAML checks if the given attribute value indicates plain mode.
func warnPlainModeYAML(attributeName string, value types.String, diags *diag.Diagnostics) {
	if value.IsNull() || value.IsUnknown() {
		return
	}

	if !lima.PlainMode([]byte(value.ValueString())) {
		return
	}

	diags.AddAttributeWarning(
		path.Root(attributeName),
		"Plain mode ignores mounts and port forwarding",
		fmt.Sprintf("`%s` sets plain: true, so Lima ignores the mounts and port_forwards "+
			"declared here and does not start the guest agent that implements forwarding. "+
			"They will apply cleanly and have no effect.\n\n"+
			"Remove plain: true to use them, or drop the entries.", attributeName),
	)
}

// validateInstanceSource warns if neither template nor raw_config is set
// but typed attributes are present, suggesting the user should pin a source.
func validateInstanceSource(model *Model, diags *diag.Diagnostics) {
	if hasInstanceSource(model) {
		return
	}

	if !hasTypedAttributes(model) {
		return
	}

	diags.AddWarning(
		"No template or config set",
		"Neither \"template\" nor \"config\" is set, so the instance relies entirely on Lima's built-in defaults. "+
			"Set \"template\" to pin the base image explicitly.\n\n"+
			"Run `limactl create --list-templates` to see the available templates.",
	)
}

// hasInstanceSource returns true if either template or raw_config is set.
func hasInstanceSource(model *Model) bool {
	if !model.Template.IsNull() && !model.Template.IsUnknown() {
		return true
	}

	return !model.RawConfig.IsNull() && !model.RawConfig.IsUnknown()
}

// hasTypedAttributes returns true if any typed configuration attribute is set.
func hasTypedAttributes(model *Model) bool {
	return !model.VMType.IsNull() || !model.Arch.IsNull() || !model.CPUs.IsNull() ||
		!model.Memory.IsNull() || !model.Disk.IsNull() ||
		!model.Mount.IsNull() || !model.PortForward.IsNull() ||
		!model.ConfigOverrides.IsNull()
}

// validateDuplicatePortForwards checks for duplicate guest_port+protocol combinations.
func validateDuplicatePortForwards(ctx context.Context, model *Model) error {
	forwards := model.GetPortForwards(ctx)
	seen := make(map[string]bool, len(forwards))

	for _, fwd := range forwards {
		key := fmt.Sprintf("%d:%s:%s", fwd.GuestPort.ValueInt64(), fwd.Protocol.ValueString(), fwd.GuestIP.ValueString())
		if seen[key] {
			return fmt.Errorf("%w: port %d, protocol %s, guest IP %s",
				errDuplicatePortForward,
				fwd.GuestPort.ValueInt64(), fwd.Protocol.ValueString(), fwd.GuestIP.ValueString())
		}

		seen[key] = true
	}

	return nil
}

// validateDuplicateMounts checks for duplicate location entries.
func validateDuplicateMounts(ctx context.Context, model *Model) error {
	mounts := model.GetMounts(ctx)
	seen := make(map[string]bool, len(mounts))

	for _, mount := range mounts {
		loc := mount.Location.ValueString()
		if seen[loc] {
			return fmt.Errorf("%w: %s", errDuplicateMountLocation, loc)
		}

		seen[loc] = true
	}

	return nil
}

// validateConfigYAML checks that config attribute contains valid YAML.
func validateConfigYAML(model *Model, diags *diag.Diagnostics) {
	if model.Config.IsNull() || model.Config.IsUnknown() {
		return
	}

	config := model.Config.ValueString()
	if config == "" {
		return
	}

	err := lima.ValidateYAML([]byte(config))
	if err != nil {
		diags.AddAttributeError(
			path.Root("config"),
			"Invalid YAML",
			fmt.Sprintf("Config must be valid YAML: %s", err),
		)
	}
}

// validateKnownValue adds warnings for unrecognized vm_type and arch values.
func validateKnownValue(model *Model, diags *diag.Diagnostics) {
	if !model.VMType.IsNull() && !model.VMType.IsUnknown() {
		warnKnownValue(model.VMType.ValueString(),
			[]string{"qemu", "vz", "wsl2"}, "vm_type", diags)
	}

	if !model.Arch.IsNull() && !model.Arch.IsUnknown() {
		warnKnownValue(model.Arch.ValueString(),
			[]string{"x86_64", "aarch64", "riscv64", "armv7l", "s390x", "ppc64le"}, "arch", diags)
	}
}

// warnKnownValue adds a warning if the value is not in the known list.
func warnKnownValue(value string, known []string, attributeName string, diags *diag.Diagnostics) {
	if slices.Contains(known, value) {
		return
	}

	diags.AddAttributeWarning(
		path.Root(attributeName),
		fmt.Sprintf("Unknown %s value", attributeName),
		fmt.Sprintf("Value %q is not in the known list %v. Lima may reject it.", value, known),
	)
}

// validateName checks that the instance name is a valid Lima identifier
// and that the resulting socket path fits inside UNIX_PATH_MAX.
func validateName(model *Model, diags *diag.Diagnostics) {
	if model.Name.IsNull() || model.Name.IsUnknown() {
		return
	}

	name := model.Name.ValueString()

	err := helpers.ValidateIdentifier(name)
	if err != nil {
		diags.AddAttributeError(
			path.Root(lima.AttrName),
			"Invalid Lima instance name",
			err.Error(),
		)
	}

	// Check that the SSH socket path will fit inside macOS's UNIX_PATH_MAX (104).
	// Lima only enforces this at create time, so we catch it at plan to give
	// an actionable error with a suggested fix.
	socketErr := lima.ValidateSocketPath(name, "")
	if socketErr != nil {
		diags.AddAttributeWarning(
			path.Root(lima.AttrName),
			"Instance name may be too long",
			socketErr.Error(),
		)
	}
}

// validateConfigOverridesYAML checks that config_overrides attribute contains valid YAML.
func validateConfigOverridesYAML(model *Model, diags *diag.Diagnostics) {
	if model.ConfigOverrides.IsNull() || model.ConfigOverrides.IsUnknown() {
		return
	}

	overrides := model.ConfigOverrides.ValueString()
	if overrides == "" {
		return
	}

	err := lima.ValidateYAML([]byte(overrides))
	if err != nil {
		diags.AddAttributeError(
			path.Root("config_overrides"),
			"Invalid YAML",
			fmt.Sprintf("Config overrides must be valid YAML: %s", err),
		)
	}
}
