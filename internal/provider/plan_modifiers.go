package provider

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
)

// replaceOnRealChange* force replacement only for a genuine change between two
// known values (audit 2026-12-09, A5-CRIT).
//
// Plain RequiresReplace also fires on two transitions that must not destroy a
// resource:
//
//   - null → value: how an imported resource is adopted. Import leaves the
//     create-time attributes unset (Lima does not record which template an
//     instance came from, for example), and the user then writes what is
//     already true. Recreating the VM at that point would destroy data to end
//     up where it started.
//   - value → null: the user removing an attribute from configuration. That
//     means "stop managing this", not "rebuild the machine".
//
// Both are treated as no-ops. A change between two known, different values
// still replaces, which is the case that genuinely cannot be applied in place.
//
// The framework provides one plan-modifier interface per attribute type, so
// one type is defined per used type (String, Bool, List, Map, Object); the
// logic is identical. Attributes that must keep replacing on null transitions
// (host — identity — and source — create-only provisioning input) keep the
// plain RequiresReplace modifier; name changes rename the instance in place
// (Update's applyRename), so attrName carries no modifier.
const replaceOnRealChangeDescription = "replaces the resource only when this attribute changes between two known values"

// replaceOnRealChangeString is the planmodifier.String variant.
type replaceOnRealChangeString struct{}

var _ planmodifier.String = replaceOnRealChangeString{}

// Description implements the plan modifier describer.
func (replaceOnRealChangeString) Description(context.Context) string {
	return replaceOnRealChangeDescription
}

// MarkdownDescription implements the plan modifier describer.
func (replaceOnRealChangeString) MarkdownDescription(context.Context) string {
	return replaceOnRealChangeDescription
}

// PlanModifyString replaces only on a change between two known values.
func (replaceOnRealChangeString) PlanModifyString(
	_ context.Context, req planmodifier.StringRequest, resp *planmodifier.StringResponse,
) {
	// Never applies to create or destroy.
	if req.State.Raw.IsNull() || req.Plan.Raw.IsNull() {
		return
	}

	// Adoption of an imported resource, or the user un-managing the attribute.
	if req.StateValue.IsNull() || req.ConfigValue.IsNull() {
		return
	}

	// An unknown configured value cannot be compared yet.
	if req.ConfigValue.IsUnknown() {
		return
	}

	if req.StateValue.Equal(req.ConfigValue) {
		return
	}

	resp.RequiresReplace = true
}

// replaceOnRealChangeBool is the planmodifier.Bool variant.
type replaceOnRealChangeBool struct{}

var _ planmodifier.Bool = replaceOnRealChangeBool{}

// Description implements the plan modifier describer.
func (replaceOnRealChangeBool) Description(context.Context) string {
	return replaceOnRealChangeDescription
}

// MarkdownDescription implements the plan modifier describer.
func (replaceOnRealChangeBool) MarkdownDescription(context.Context) string {
	return replaceOnRealChangeDescription
}

// PlanModifyBool replaces only on a change between two known values.
func (replaceOnRealChangeBool) PlanModifyBool(
	_ context.Context, req planmodifier.BoolRequest, resp *planmodifier.BoolResponse,
) {
	if req.State.Raw.IsNull() || req.Plan.Raw.IsNull() {
		return
	}

	if req.StateValue.IsNull() || req.ConfigValue.IsNull() {
		return
	}

	if req.ConfigValue.IsUnknown() {
		return
	}

	if req.StateValue.Equal(req.ConfigValue) {
		return
	}

	resp.RequiresReplace = true
}

// replaceOnRealChangeList is the planmodifier.List variant.
type replaceOnRealChangeList struct{}

var _ planmodifier.List = replaceOnRealChangeList{}

// Description implements the plan modifier describer.
func (replaceOnRealChangeList) Description(context.Context) string {
	return replaceOnRealChangeDescription
}

// MarkdownDescription implements the plan modifier describer.
func (replaceOnRealChangeList) MarkdownDescription(context.Context) string {
	return replaceOnRealChangeDescription
}

// PlanModifyList replaces only on a change between two known values.
func (replaceOnRealChangeList) PlanModifyList(
	_ context.Context, req planmodifier.ListRequest, resp *planmodifier.ListResponse,
) {
	if req.State.Raw.IsNull() || req.Plan.Raw.IsNull() {
		return
	}

	if req.StateValue.IsNull() || req.ConfigValue.IsNull() {
		return
	}

	if req.ConfigValue.IsUnknown() {
		return
	}

	if req.StateValue.Equal(req.ConfigValue) {
		return
	}

	resp.RequiresReplace = true
}

// replaceOnRealChangeMap is the planmodifier.Map variant.
type replaceOnRealChangeMap struct{}

var _ planmodifier.Map = replaceOnRealChangeMap{}

// Description implements the plan modifier describer.
func (replaceOnRealChangeMap) Description(context.Context) string {
	return replaceOnRealChangeDescription
}

// MarkdownDescription implements the plan modifier describer.
func (replaceOnRealChangeMap) MarkdownDescription(context.Context) string {
	return replaceOnRealChangeDescription
}

// PlanModifyMap replaces only on a change between two known values.
func (replaceOnRealChangeMap) PlanModifyMap(
	_ context.Context, req planmodifier.MapRequest, resp *planmodifier.MapResponse,
) {
	if req.State.Raw.IsNull() || req.Plan.Raw.IsNull() {
		return
	}

	if req.StateValue.IsNull() || req.ConfigValue.IsNull() {
		return
	}

	if req.ConfigValue.IsUnknown() {
		return
	}

	if req.StateValue.Equal(req.ConfigValue) {
		return
	}

	resp.RequiresReplace = true
}

// replaceOnRealChangeObject is the planmodifier.Object variant.
type replaceOnRealChangeObject struct{}

var _ planmodifier.Object = replaceOnRealChangeObject{}

// Description implements the plan modifier describer.
func (replaceOnRealChangeObject) Description(context.Context) string {
	return replaceOnRealChangeDescription
}

// MarkdownDescription implements the plan modifier describer.
func (replaceOnRealChangeObject) MarkdownDescription(context.Context) string {
	return replaceOnRealChangeDescription
}

// PlanModifyObject replaces only on a change between two known values.
func (replaceOnRealChangeObject) PlanModifyObject(
	_ context.Context, req planmodifier.ObjectRequest, resp *planmodifier.ObjectResponse,
) {
	if req.State.Raw.IsNull() || req.Plan.Raw.IsNull() {
		return
	}

	if req.StateValue.IsNull() || req.ConfigValue.IsNull() {
		return
	}

	if req.ConfigValue.IsUnknown() {
		return
	}

	if req.StateValue.Equal(req.ConfigValue) {
		return
	}

	resp.RequiresReplace = true
}
