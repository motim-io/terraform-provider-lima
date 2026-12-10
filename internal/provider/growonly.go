package provider

import (
	"context"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"

	"github.com/motim/terraform-provider-lima/internal/helpers"
)

// growOnlySize blocks shrinking of size attributes at plan time: Lima cannot
// shrink disks (`limactl disk resize` refuses; the controller wraps that
// refusal with ErrDiskShrink as the apply-time backstop). Growth, equality,
// and null/unknown transitions pass through untouched; malformed sizes are
// left to the apply-time parsers.
type growOnlySize struct{}

var _ planmodifier.String = growOnlySize{}

// Description implements the plan modifier describer.
func (growOnlySize) Description(context.Context) string {
	return "blocks shrinking the size at plan time"
}

// MarkdownDescription implements the plan modifier describer.
func (growOnlySize) MarkdownDescription(context.Context) string {
	return "blocks shrinking the size at plan time"
}

// PlanModifyString rejects a planned size decrease with an actionable error.
func (growOnlySize) PlanModifyString(
	_ context.Context, req planmodifier.StringRequest, resp *planmodifier.StringResponse,
) {
	if req.StateValue.IsNull() || req.PlanValue.IsNull() ||
		req.StateValue.IsUnknown() || req.PlanValue.IsUnknown() {
		return
	}

	oldBytes, oldErr := helpers.ParseSize(req.StateValue.ValueString())
	newBytes, newErr := helpers.ParseSize(req.PlanValue.ValueString())

	if oldErr != nil || newErr != nil {
		return
	}

	if newBytes < oldBytes {
		resp.Diagnostics.AddError(
			"Size Cannot Shrink",
			fmt.Sprintf("size cannot decrease from %s to %s: Lima cannot shrink disks. "+
				"Recreate the resource with the new size (this destroys existing data), "+
				"or keep the current size",
				req.StateValue.ValueString(), req.PlanValue.ValueString()),
		)
	}
}
