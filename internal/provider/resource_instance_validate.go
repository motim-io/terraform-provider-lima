package provider

import (
	"context"
	"fmt"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// ValidateConfig enforces the cross-attribute rules the schema cannot
// express: each networks entry carries exactly one of name/socket; port
// forward ranges do not invert start/end; autostart_user is only honored
// under the boot autostart condition; the instance name matches Lima's shape
// rules (alphanumeric segments joined by single ., _ or - separators, at most
// instanceNameMaxLen characters, no .yml/.yaml suffix); mounts entries do not
// repeat a location; port_forwards entries do not repeat a guest-side
// identity; and plain mode warns when it ignores mounts or port forwards.
// Without these, misconfigurations surface only at apply or pass silently,
// and duplicate identities make the edit path's list matching ambiguous.
func (r *instanceResource) ValidateConfig(
	ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse,
) {
	var model InstanceModel

	diags := req.Config.Get(ctx, &model)
	resp.Diagnostics.Append(diags...)

	if resp.Diagnostics.HasError() {
		return
	}

	validateNetworksExclusivity(&model, &resp.Diagnostics)
	validatePortForwardRanges(&model, &resp.Diagnostics)
	validateAutostartUser(&model, &resp.Diagnostics)
	validateNameShape(&model, &resp.Diagnostics)
	validateDuplicateMounts(&model, &resp.Diagnostics)
	validateDuplicatePortForwards(&model, &resp.Diagnostics)
	validatePlainMode(&model, &resp.Diagnostics)
}

// validateNetworksExclusivity enforces that each networks entry carries
// exactly one of name/socket: `name` references a managed lima_network
// resource, `socket` is a raw QEMU socket. Unknown values (e.g. derived from
// other resources) cannot be validated and are skipped.
func validateNetworksExclusivity(model *InstanceModel, diags *diag.Diagnostics) {
	if model.Networks.IsNull() || model.Networks.IsUnknown() {
		return
	}

	networksPath := path.Root(attrNetworks)

	for idx, element := range model.Networks.Elements() {
		checkNetworkEntryExclusivity(element, networksPath.AtListIndex(idx), diags)
	}
}

// checkNetworkEntryExclusivity validates one networks entry: exactly one of
// name/socket must carry a known, non-blank value. An entry whose name or
// socket is unknown (e.g. derived from another resource) cannot be evaluated
// and is skipped.
func checkNetworkEntryExclusivity(element attr.Value, entryPath path.Path, diags *diag.Diagnostics) {
	obj, ok := element.(types.Object)
	if !ok || obj.IsNull() || obj.IsUnknown() {
		return
	}

	attributes := obj.Attributes()
	nameValue := attributes[attrName]
	socketValue := attributes[attrSocket]

	if isUnknownString(nameValue) || isUnknownString(socketValue) {
		return
	}

	name := knownNonEmptyString(nameValue)
	socket := knownNonEmptyString(socketValue)

	switch {
	case name && socket:
		diags.AddAttributeError(entryPath.AtName(attrSocket), summaryInvalidInstanceConfig,
			"networks entries set both `name` and `socket`; exactly one is required")

	case !name && !socket:
		diags.AddAttributeError(entryPath.AtName(attrName), summaryInvalidInstanceConfig,
			"networks entries require exactly one of `name` or `socket`")
	}
}

// isUnknownString reports whether an attribute value is an unknown string.
// A missing attribute (nil) fails the type assertion and reads as not
// unknown: absence is "not set", which the exclusivity check rejects.
func isUnknownString(value attr.Value) bool {
	s, ok := value.(types.String)

	return ok && s.IsUnknown()
}

// knownNonEmptyString reports whether an attribute value carries a known,
// non-blank string.
func knownNonEmptyString(value attr.Value) bool {
	s, ok := value.(types.String)
	if !ok || s.IsNull() || s.IsUnknown() {
		return false
	}

	return strings.TrimSpace(s.ValueString()) != ""
}

// validatePortForwardRanges rejects port forward ranges whose start exceeds
// their end: Lima decodes these into a [2]int and fails at apply. Element
// count is rejected at decode time; unknown values are skipped.
func validatePortForwardRanges(model *InstanceModel, diags *diag.Diagnostics) {
	if model.PortForwards.IsNull() || model.PortForwards.IsUnknown() {
		return
	}

	forwardsPath := path.Root(attrPortForwards)

	for idx, element := range model.PortForwards.Elements() {
		obj, ok := element.(types.Object)
		if !ok || obj.IsNull() || obj.IsUnknown() {
			continue
		}

		attributes := obj.Attributes()
		entryPath := forwardsPath.AtListIndex(idx)

		checkPortRange(attributes, attrGuestPortRange, entryPath, diags)
		checkPortRange(attributes, attrHostPortRange, entryPath, diags)
	}
}

// checkPortRange validates one optional port-range attribute of a port
// forward entry: when present with exactly two elements, the start must not
// exceed the end.
func checkPortRange(
	attributes map[string]attr.Value, name string, entryPath path.Path, diags *diag.Diagnostics,
) {
	values := intsFromAttrs(attributes, name)
	if values == nil || len(values) != portForwardRangeElementCount {
		return
	}

	if values[0] > values[1] {
		diags.AddAttributeError(entryPath.AtName(name), summaryInvalidInstanceConfig,
			fmt.Sprintf("port range start %d exceeds end %d", values[0], values[1]))
	}
}

// validateAutostartUser warns when autostart_user is set but the autostart
// condition is not "boot": Lima honors the --user flag only under the boot
// condition, so the configured user would be silently ignored. An unknown
// condition cannot be evaluated yet and is skipped; the warning is best-effort
// and never fails the plan.
func validateAutostartUser(model *InstanceModel, diags *diag.Diagnostics) {
	user := model.AutostartUser
	condition := model.AutostartCondition

	userSet := !user.IsNull() && !user.IsUnknown() && user.ValueString() != ""
	if !userSet || condition.IsUnknown() {
		return
	}

	if condition.ValueString() != autostartConditionBoot {
		diags.AddWarning("Autostart User Ignored", fmt.Sprintf(
			"autostart_user is only honored when autostart_condition = %q; "+
				"the instance will run as the default user instead", autostartConditionBoot))
	}
}

// validateNameShape enforces Lima's instance naming rules at plan time: a
// name is alphanumeric segments joined by single ., _ or - separators, at
// most instanceNameMaxLen characters long, and never ends in .yml or .yaml.
// Without this, malformed names fail only at apply. Null or unknown names
// cannot be validated and are skipped.
func validateNameShape(model *InstanceModel, diags *diag.Diagnostics) {
	if model.Name.IsNull() || model.Name.IsUnknown() {
		return
	}

	trimmed := strings.TrimSpace(model.Name.ValueString())
	lower := strings.ToLower(trimmed)

	switch {
	case trimmed == "":
		diags.AddAttributeError(path.Root(attrName), summaryInvalidInstanceConfig,
			"instance name must not be empty")

	case len(trimmed) > instanceNameMaxLen:
		diags.AddAttributeError(path.Root(attrName), summaryInvalidInstanceConfig,
			fmt.Sprintf("instance name must be at most %d characters", instanceNameMaxLen))

	case !instanceNameRe.MatchString(trimmed):
		diags.AddAttributeError(path.Root(attrName), summaryInvalidInstanceConfig,
			"instance name must consist of alphanumeric segments joined by single ., _ or - separators")

	case strings.HasSuffix(lower, ".yml") || strings.HasSuffix(lower, ".yaml"):
		diags.AddAttributeError(path.Root(attrName), summaryInvalidInstanceConfig,
			"instance name must not end in .yml or .yaml")
	}
}

// validateDuplicateMounts rejects two mounts entries whose locations normalize
// to the same path: the normalized location is the mount identity (see
// mountIdentity), so a repeated location duplicates the host path and makes
// the identity-based list matching ambiguous. Malformed entries are skipped:
// they belong to the config-decode path, not this check.
func validateDuplicateMounts(model *InstanceModel, diags *diag.Diagnostics) {
	if model.Mounts.IsNull() || model.Mounts.IsUnknown() {
		return
	}

	mounts, err := MountsFromList(model.Mounts)
	if err != nil {
		return
	}

	seen := make(map[string]struct{}, len(mounts))

	for _, mount := range mounts {
		identity := mountIdentity(mount)

		if _, duplicate := seen[identity]; duplicate {
			diags.AddAttributeError(path.Root(attrMounts), summaryInvalidInstanceConfig,
				fmt.Sprintf("mounts entries share the same location %q", identity))

			return
		}

		seen[identity] = struct{}{}
	}
}

// validateDuplicatePortForwards rejects two port_forwards entries sharing a
// guest-side identity (see portForwardIdentity): the identity is the key the
// edit path matches entries by, so a duplicate shadows the first entry and
// makes reconciliation ambiguous. Malformed entries are skipped: they belong
// to the config-decode path, not this check.
func validateDuplicatePortForwards(model *InstanceModel, diags *diag.Diagnostics) {
	if model.PortForwards.IsNull() || model.PortForwards.IsUnknown() {
		return
	}

	forwards, err := PortForwardsFromList(model.PortForwards)
	if err != nil {
		return
	}

	seen := make(map[string]struct{}, len(forwards))

	for _, forward := range forwards {
		identity := portForwardIdentity(forward)

		if _, duplicate := seen[identity]; duplicate {
			diags.AddAttributeError(path.Root(attrPortForwards), summaryInvalidInstanceConfig,
				"port_forwards entries share the same "+portForwardSharedDetail(identity))

			return
		}

		seen[identity] = struct{}{}
	}
}

// portForwardSharedDetail names the guest-side attribute two duplicate
// port_forwards entries share, for user-facing diagnostics: the identity is
// the internal matching key ("socket:<path>", "port:<n>", "range:<n>", see
// portForwardViewIdentity), the detail translates it into what the user
// configured. An identity with no guest-side attribute — both entries set no
// guest socket, port, or range — keeps a generic wording.
func portForwardSharedDetail(identity string) string {
	switch {
	case strings.HasPrefix(identity, "socket:"):
		return fmt.Sprintf("guest socket %q", strings.TrimPrefix(identity, "socket:"))
	case strings.HasPrefix(identity, "port:"):
		return "guest port " + strings.TrimPrefix(identity, "port:")
	case strings.HasPrefix(identity, "range:"):
		return "guest port range starting at " + strings.TrimPrefix(identity, "range:")
	default:
		return "guest-side identity (no guest socket, port, or range)"
	}
}

// validatePlainMode warns when plain mode is enabled alongside mounts or port
// forwards: Lima's plain mode ignores both, so the configured entries would be
// silently dropped. The warning is best-effort and never fails the plan. A
// false, null, or unknown plain value skips the check.
func validatePlainMode(model *InstanceModel, diags *diag.Diagnostics) {
	if model.Plain.IsNull() || model.Plain.IsUnknown() || !model.Plain.ValueBool() {
		return
	}

	mounts := model.Mounts
	if !mounts.IsNull() && !mounts.IsUnknown() && len(mounts.Elements()) > 0 {
		diags.AddWarning("Plain Mode Ignores Mounts",
			"plain mode is enabled; mounts will be ignored")
	}

	forwards := model.PortForwards
	if !forwards.IsNull() && !forwards.IsUnknown() && len(forwards.Elements()) > 0 {
		diags.AddWarning("Plain Mode Ignores Port Forwards",
			"plain mode is enabled; port_forwards will be ignored")
	}
}
