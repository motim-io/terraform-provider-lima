package provider

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/motim/terraform-provider-lima/internal/domain"
)

// validatePlannedInstanceConfig runs Lima's authoritative config validation
// (`limactl validate`) on the config resolved from the plan and emits
// best-effort host-capability warnings (F17 KnownValue checks). A plan with no
// known instance source is a no-op: the missing-source error is an apply-time
// concern, and re-surfacing it at plan time would reject null-template plans.
func validatePlannedInstanceConfig(
	ctx context.Context, svc domain.InstanceService, plan *InstanceModel,
	info domain.HostInfo, diags *diag.Diagnostics,
) {
	if !hasKnownInstanceSource(plan) {
		return
	}

	cfg, err := InstanceConfigFromModel(*plan)
	if err != nil {
		diags.AddError("Invalid Instance Configuration", err.Error())

		return
	}

	warnHostCapabilityMismatch(cfg, info, diags)

	// A clone's configuration is resolved from the source instance at apply
	// time (limactl clone); the create-path resolution would carry only typed
	// overrides, so there is nothing authoritative to validate at plan time.
	if cfg.CloneFrom != "" {
		return
	}

	name, nameOK := validateInstanceName(plan.Name)
	if !nameOK {
		return
	}

	err = svc.ValidateInstance(ctx, name, cfg)
	if err != nil {
		diags.AddError("Invalid Instance Configuration", err.Error())
	}
}

// warnHostCapabilityMismatch emits best-effort warnings when known plan values
// conflict with the host's capabilities: a vm_type the host does not support,
// an architecture that differs from the host's, and a provisioning mode outside
// Lima's vocabulary. They are warnings, not errors — `limactl validate` (the
// authoritative check) still decides whether the plan fails.
func warnHostCapabilityMismatch(cfg *domain.InstanceConfig, info domain.HostInfo, diags *diag.Diagnostics) {
	warnVMTypeMismatch(cfg.VMType, info.VMTypes, diags)
	warnArchMismatch(cfg.Arch, cfg.Images, info.HostArch, diags)
	warnProvisionModeMismatch(cfg.Provision, diags)
}

// warnVMTypeMismatch warns when a configured vm_type is not among the host's
// supported VM types.
func warnVMTypeMismatch(vmType domain.InstanceType, hostVMTypes []string, diags *diag.Diagnostics) {
	if vmType != "" && len(hostVMTypes) > 0 && !slices.Contains(hostVMTypes, string(vmType)) {
		diags.AddWarning("Unsupported VM Type", fmt.Sprintf(
			"vm_type %q is not among the host's supported types (%s); "+
				"the instance may fail to start", vmType, strings.Join(hostVMTypes, ", ")))
	}
}

// warnArchMismatch warns when a configured architecture differs from the host's:
// the instance would run under emulation or fail to start. An empty host
// architecture (not reported) skips the check.
func warnArchMismatch(arch domain.Arch, images []domain.InstanceImage, hostArch string, diags *diag.Diagnostics) {
	if hostArch == "" {
		return
	}

	warnArchIfMismatch(arch, hostArch, "arch", diags)

	for i, img := range images {
		warnArchIfMismatch(img.Arch, hostArch, fmt.Sprintf("images[%d].arch", i), diags)
	}
}

// warnArchIfMismatch warns when one configured architecture differs from the
// host's. An empty architecture (not set) skips the check.
func warnArchIfMismatch(arch domain.Arch, hostArch, attr string, diags *diag.Diagnostics) {
	if arch != "" && arch != domain.Arch(hostArch) {
		diags.AddWarning("Architecture Mismatch", fmt.Sprintf(
			"%s %q differs from the host architecture %q; the instance may run "+
				"under emulation or fail to start", attr, arch, hostArch))
	}
}

// warnProvisionModeMismatch warns when a provisioning mode is outside Lima's
// authoritative set (limayaml.Validate).
func warnProvisionModeMismatch(provisions []domain.ProvisionShape, diags *diag.Diagnostics) {
	for i, prov := range provisions {
		if prov.Mode != "" && !isKnownProvisionMode(prov.Mode) {
			diags.AddWarning("Unknown Provision Mode", fmt.Sprintf(
				"provision[%d].mode %q is not a Lima provisioning mode "+
					"(system, user, boot, data, dependency, ansible, yq)", i, prov.Mode))
		}
	}
}

// isKnownProvisionMode reports whether mode is one of Lima's provisioning
// modes.
func isKnownProvisionMode(mode string) bool {
	return slices.Contains([]string{"system", "user", "boot", "data", "dependency", "ansible", "yq"}, mode)
}

// hasKnownInstanceSource reports whether the plan carries a known instance
// source (template, config, clone_from, or images). Without one there is
// nothing to resolve and validate.
func hasKnownInstanceSource(plan *InstanceModel) bool {
	return hasKnownStringSource(plan.Template) ||
		hasKnownStringSource(plan.Config) ||
		hasKnownStringSource(plan.CloneFrom) ||
		hasKnownImages(plan.Images)
}

// hasKnownStringSource reports whether a string source attribute holds a known,
// non-empty value.
func hasKnownStringSource(value types.String) bool {
	return !value.IsNull() && !value.IsUnknown() && value.ValueString() != ""
}

// hasKnownImages reports whether the images list is known and non-empty.
func hasKnownImages(images types.List) bool {
	return !images.IsNull() && !images.IsUnknown() && len(images.Elements()) > 0
}
