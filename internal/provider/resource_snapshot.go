package provider

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	stringplanmodifier "github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/motim/terraform-provider-lima/internal/domain"
)

// snapshotResource implements the lima_snapshot resource.
type snapshotResource struct {
	service   domain.SnapshotService
	instances domain.InstanceReader
}

// Metadata returns the full resource type name.
func (r *snapshotResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_snapshot"
}

// Schema defines the snapshot attributes.
func (r *snapshotResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Manages a Lima instance snapshot. Snapshots are created with " +
			"`limactl snapshot create` and removed with `limactl snapshot delete`. The VM " +
			"backend must support snapshots: QEMU guests with a qcow2 disk work, while " +
			"Virtualization.framework (`vz`) guests do not and the provider warns at plan " +
			"time. Restoring a snapshot (`limactl snapshot apply`) is an operational " +
			"action and is not modeled. Import with an ID of `<instance>/<tag>`.",
		Attributes: map[string]schema.Attribute{
			attrID: schema.StringAttribute{
				Computed:    true,
				Description: "Snapshot identifier assigned by Lima. This is the resource identifier.",
			},
			attrInstance: schema.StringAttribute{
				Required:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
				Description:   "Name of the instance to snapshot.",
			},
			attrTag: schema.StringAttribute{
				Required:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
				Description: "Snapshot tag, passed to `limactl snapshot create --tag`. " +
					"Should be unique within the instance.",
			},
			attrCreatedAt: schema.StringAttribute{
				Computed:    true,
				Description: "Snapshot creation time (RFC3339), when reported by the VM backend.",
			},
		},
	}
}

// Configure receives the provider-configured client.
func (r *snapshotResource) Configure(
	_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse,
) {
	client := resourceClient(req, resp)
	if client == nil {
		return
	}

	r.service = client.Local.Snapshot
	r.instances = client.Local.Instance
}

// Create saves a new snapshot of the instance and records its Lima ID.
func (r *snapshotResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	if r.service == nil {
		resp.Diagnostics.AddError("Provider Not Configured", "The Lima provider was not configured.")

		return
	}

	var model SnapshotModel

	diags := req.Plan.Get(ctx, &model)
	resp.Diagnostics.Append(diags...)

	if resp.Diagnostics.HasError() {
		return
	}

	cfg, err := snapshotInputFromModel(&model)
	if err != nil {
		resp.Diagnostics.AddError("Invalid Snapshot Configuration", err.Error())

		return
	}

	err = r.service.CreateSnapshot(ctx, cfg.instance, cfg.tag)
	if err != nil {
		resp.Diagnostics.AddError("Unable to Create Snapshot", err.Error())

		return
	}

	// Lima assigns the snapshot ID internally; resolve it back from the tag.
	snap, err := r.service.FindSnapshotByTag(ctx, cfg.instance, cfg.tag)
	if err != nil {
		resp.Diagnostics.AddError("Unable to Read Created Snapshot", err.Error())

		return
	}

	model.ApplySnapshot(snap)
	resp.State.Set(ctx, &model)
}

// Read refreshes the Terraform state from the live snapshots. A snapshot
// Lima no longer knows about (or an instance that is gone) is removed.
func (r *snapshotResource) Read(ctx context.Context, _ resource.ReadRequest, resp *resource.ReadResponse) {
	if r.service == nil {
		resp.Diagnostics.AddError("Provider Not Configured", "The Lima provider was not configured.")

		return
	}

	var model SnapshotModel

	diags := resp.State.Get(ctx, &model)
	resp.Diagnostics.Append(diags...)

	if resp.Diagnostics.HasError() {
		return
	}

	instance := model.Instance.ValueString()

	snapshots, err := r.service.ListSnapshots(ctx, instance)
	if err != nil {
		if r.instanceGone(ctx, instance) {
			resp.State.RemoveResource(ctx)

			return
		}

		resp.Diagnostics.AddError("Unable to Read Snapshot", err.Error())

		return
	}

	idx := findSnapshotIndex(snapshots, model.ID.ValueString())
	if idx < 0 {
		resp.State.RemoveResource(ctx)

		return
	}

	model.ApplySnapshot(snapshots[idx])
	resp.State.Set(ctx, &model)
}

// Update refreshes the live snapshot state. Snapshots are immutable here:
// the whole resource is replaced on attribute change (see PlanModifiers).
func (r *snapshotResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	if r.service == nil {
		resp.Diagnostics.AddError("Provider Not Configured", "The Lima provider was not configured.")

		return
	}

	var model SnapshotModel

	diags := req.Plan.Get(ctx, &model)
	resp.Diagnostics.Append(diags...)

	if resp.Diagnostics.HasError() {
		return
	}

	r.refreshSnapshot(ctx, &model)
	resp.State.Set(ctx, &model)
}

// Delete removes the snapshot from Lima.
func (r *snapshotResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	if r.service == nil {
		resp.Diagnostics.AddError("Provider Not Configured", "The Lima provider was not configured.")

		return
	}

	var model SnapshotModel

	diags := req.State.Get(ctx, &model)
	resp.Diagnostics.Append(diags...)

	if resp.Diagnostics.HasError() {
		return
	}

	instance := model.Instance.ValueString()

	err := r.service.DeleteSnapshot(ctx, instance, model.ID.ValueString())
	if err != nil {
		if errors.Is(err, domain.ErrSnapshotNotFound) {
			// Already gone; remove from state.
			return
		}

		if r.instanceGone(ctx, instance) {
			// The snapshot died with the instance.
			return
		}

		resp.Diagnostics.AddError("Unable to Delete Snapshot", err.Error())

		return
	}
}

// ImportState adopts an existing snapshot. The import ID is `<instance>/<tag>`.
func (r *snapshotResource) ImportState(
	ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse,
) {
	if r.service == nil {
		resp.Diagnostics.AddError("Provider Not Configured", "The Lima provider was not configured.")

		return
	}

	instance, tag, ok := strings.Cut(req.ID, "/")
	if !ok || instance == "" || tag == "" {
		resp.Diagnostics.AddError(
			"Invalid Import ID",
			fmt.Sprintf("expected <instance>/<tag>, got %q", req.ID),
		)

		return
	}

	snap, err := r.service.FindSnapshotByTag(ctx, instance, tag)
	if err != nil {
		resp.Diagnostics.AddError("Unable to Import Snapshot", err.Error())

		return
	}

	var model SnapshotModel

	model.Instance = types.StringValue(instance)
	model.Tag = types.StringValue(tag)
	model.ApplySnapshot(snap)

	diags := resp.State.Set(ctx, &model)
	resp.Diagnostics.Append(diags...)
}

// ModifyPlan warns at plan time when the target instance's VM backend cannot
// take snapshots. Lima exposes no host-level capability flag for snapshot
// support — the Virtualization.framework driver reports "unimplemented" — so
// the check reads the instance's vmType from `limactl list`. It is
// best-effort: an instance that does not exist yet (created in the same
// apply) or an unreachable limactl silently skip the check.
func (r *snapshotResource) ModifyPlan(
	ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse,
) {
	resp.Plan = req.Plan

	// A destroy plan creates no snapshot.
	if req.Plan.Raw.IsNull() {
		return
	}

	// Only a planned create can hit an unsupported backend: a snapshot
	// already in state exists, so re-warning about it would be noise.
	if !req.State.Raw.IsNull() && req.Plan.Raw.Equal(req.State.Raw) {
		return
	}

	if r.instances == nil {
		return
	}

	var model SnapshotModel

	diags := req.Plan.Get(ctx, &model)
	resp.Diagnostics.Append(diags...)

	if diags.HasError() {
		return
	}

	if model.Instance.IsNull() || model.Instance.IsUnknown() {
		return
	}

	instance := model.Instance.ValueString()

	inst, err := r.instances.ListInstance(ctx, instance)
	if err != nil {
		return
	}

	if inst.Type != domain.InstanceTypeVZ {
		return
	}

	resp.Diagnostics.AddWarning(
		"Snapshot Not Supported By VM Backend",
		fmt.Sprintf("instance %q uses the %q VM backend, which does not support snapshots; "+
			"applying this resource will fail. Create the instance with vm_type = %q and a "+
			"qcow2 disk instead.", instance, inst.Type, domain.InstanceTypeQEMU),
	)
}

// refreshSnapshot re-reads live state and fills the model. Not fatal on failure.
func (r *snapshotResource) refreshSnapshot(ctx context.Context, model *SnapshotModel) {
	snap, err := r.service.FindSnapshotByTag(ctx, model.Instance.ValueString(), model.Tag.ValueString())
	if err != nil {
		return
	}

	model.ApplySnapshot(snap)
}

// instanceGone reports whether the instance no longer exists, which makes
// every snapshot of it unreadable.
func (r *snapshotResource) instanceGone(ctx context.Context, instance string) bool {
	_, err := r.instances.ListInstance(ctx, instance)

	return errors.Is(err, domain.ErrInstanceNotFound)
}

// findSnapshotIndex returns the index of the snapshot with the given ID,
// or -1 when no snapshot matches.
func findSnapshotIndex(snapshots []domain.Snapshot, id string) int {
	for idx, snap := range snapshots {
		if snap.ID == id {
			return idx
		}
	}

	return -1
}

// snapshotInput is the validated create input for a lima_snapshot resource.
type snapshotInput struct {
	instance string
	tag      string
}

// snapshotInputFromModel validates the Terraform model.
func snapshotInputFromModel(model *SnapshotModel) (snapshotInput, error) {
	var cfg snapshotInput

	if model.Instance.IsNull() || model.Instance.IsUnknown() || model.Instance.ValueString() == "" {
		return cfg, errMissingSnapshotInstance
	}

	cfg.instance = model.Instance.ValueString()

	if model.Tag.IsNull() || model.Tag.IsUnknown() || model.Tag.ValueString() == "" {
		return cfg, errMissingSnapshotTag
	}

	cfg.tag = model.Tag.ValueString()

	return cfg, nil
}
