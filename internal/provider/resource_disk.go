package provider

import (
	"context"
	"errors"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	stringplanmodifier "github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"

	"github.com/motim/terraform-provider-lima/internal/domain"
	"github.com/motim/terraform-provider-lima/internal/helpers"
)

// diskResource implements the lima_disk resource.
type diskResource struct {
	service domain.DiskService
}

// Metadata returns the full resource type name.
func (r *diskResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_disk"
}

// Schema defines the disk attributes.
func (r *diskResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Manages a Lima disk.",
		Attributes: map[string]schema.Attribute{
			attrID: schema.StringAttribute{
				Computed:    true,
				Description: "Lima disk name. This is the resource identifier.",
			},
			attrName: schema.StringAttribute{
				Required:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
				Description:   "Lima disk name.",
			},
			attrSize: schema.StringAttribute{
				Required:    true,
				Description: "Disk size, e.g. `20GiB` or `1024MiB`.",
			},
			attrFormat: schema.StringAttribute{
				Optional:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
				Description:   "Disk format (`qcow2` or `raw`). Defaults to `qcow2`.",
			},
			attrDir: schema.StringAttribute{
				Computed:    true,
				Description: "Lima disk directory.",
			},
			attrInstance: schema.StringAttribute{
				Computed:    true,
				Description: "Name of the instance using the disk, if any.",
			},
			attrInstanceDir: schema.StringAttribute{
				Computed:    true,
				Description: "Directory of the instance using the disk, if any.",
			},
			attrMountPoint: schema.StringAttribute{
				Computed:    true,
				Description: "Mount point of the disk, if any.",
			},
			attrFSType: schema.StringAttribute{
				Computed:    true,
				Description: "Filesystem type of the disk, if any.",
			},
		},
	}
}

// Configure receives the provider-configured client.
func (r *diskResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	client := resourceClient(req, resp)
	if client == nil {
		return
	}

	r.service = client.Local.Disk
}

// Create creates the disk via the lima library.
func (r *diskResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	if r.service == nil {
		resp.Diagnostics.AddError("Provider Not Configured", "The Lima provider was not configured.")

		return
	}

	var model DiskModel

	diags := req.Plan.Get(ctx, &model)
	resp.Diagnostics.Append(diags...)

	if resp.Diagnostics.HasError() {
		return
	}

	cfg, err := diskCreateInputFromModel(&model)
	if err != nil {
		resp.Diagnostics.AddError("Invalid Disk Configuration", err.Error())

		return
	}

	err = r.service.CreateDisk(ctx, cfg.name, cfg.sizeBytes, cfg.format)
	if err != nil {
		resp.Diagnostics.AddError("Unable to Create Disk", err.Error())

		return
	}

	r.refreshDisk(ctx, &model)
	resp.State.Set(ctx, &model)
}

// Read refreshes the Terraform state from the live disk.
func (r *diskResource) Read(ctx context.Context, _ resource.ReadRequest, resp *resource.ReadResponse) {
	if r.service == nil {
		resp.Diagnostics.AddError("Provider Not Configured", "The Lima provider was not configured.")

		return
	}

	var model DiskModel

	diags := resp.State.Get(ctx, &model)
	resp.Diagnostics.Append(diags...)

	if resp.Diagnostics.HasError() {
		return
	}

	disk, err := r.service.ListDisk(ctx, model.Name.ValueString())
	if err != nil {
		if errors.Is(err, domain.ErrDiskNotFound) {
			resp.State.RemoveResource(ctx)

			return
		}

		resp.Diagnostics.AddError("Unable to Read Disk", err.Error())

		return
	}

	model.ApplyDisk(disk)
	resp.State.Set(ctx, &model)
}

// Update resizes the disk when the size changed in the plan.
func (r *diskResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	if r.service == nil {
		resp.Diagnostics.AddError("Provider Not Configured", "The Lima provider was not configured.")

		return
	}

	var plan, state DiskModel

	diags := req.Plan.Get(ctx, &plan)
	resp.Diagnostics.Append(diags...)

	if resp.Diagnostics.HasError() {
		return
	}

	diags = req.State.Get(ctx, &state)
	resp.Diagnostics.Append(diags...)

	if resp.Diagnostics.HasError() {
		return
	}

	if plan.Size.ValueString() == state.Size.ValueString() {
		// No size change: nothing to do except refresh state.
		r.refreshDisk(ctx, &plan)
		resp.State.Set(ctx, &plan)

		return
	}

	sizeBytes, err := helpers.ParseSize(plan.Size.ValueString())
	if err != nil {
		resp.Diagnostics.AddError(
			"Invalid Disk Size",
			fmt.Sprintf("Cannot parse disk size %q: %s", plan.Size.ValueString(), err.Error()),
		)

		return
	}

	err = r.service.ResizeDisk(ctx, plan.Name.ValueString(), sizeBytes)
	if err != nil {
		resp.Diagnostics.AddError("Unable to Resize Disk", err.Error())

		return
	}

	r.refreshDisk(ctx, &plan)
	resp.State.Set(ctx, &plan)
}

// Delete removes the disk from Lima.
func (r *diskResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	if r.service == nil {
		resp.Diagnostics.AddError("Provider Not Configured", "The Lima provider was not configured.")

		return
	}

	var model DiskModel

	diags := req.State.Get(ctx, &model)
	resp.Diagnostics.Append(diags...)

	if resp.Diagnostics.HasError() {
		return
	}

	err := r.service.DeleteDisk(ctx, model.Name.ValueString())
	if err != nil {
		if errors.Is(err, domain.ErrDiskNotFound) {
			// Already gone; remove from state.
			return
		}

		resp.Diagnostics.AddError("Unable to Delete Disk", err.Error())

		return
	}
}

// ImportState sets the ID (and name) attribute from the import ID.
func (r *diskResource) ImportState(
	ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse,
) {
	resource.ImportStatePassthroughID(ctx, path.Root(attrID), req, resp)
	diags := resp.State.SetAttribute(ctx, path.Root(attrName), req.ID)
	resp.Diagnostics.Append(diags...)
}

// refreshDisk re-reads live state and fills the model. Not fatal on failure.
func (r *diskResource) refreshDisk(ctx context.Context, model *DiskModel) {
	if model == nil {
		// coverage: callers always pass a non-nil model; this guard is
		// defensive against a nil argument that cannot reach this function.
		return
	}

	disk, err := r.service.ListDisk(ctx, model.Name.ValueString())
	if err != nil {
		return
	}

	model.ApplyDisk(disk)
}

// diskCreateInput is the validated create input for a lima_disk resource.
type diskCreateInput struct {
	name      string
	sizeBytes int64
	format    domain.DiskFormat
}

// diskCreateInputFromModel validates the Terraform model.
func diskCreateInputFromModel(model *DiskModel) (diskCreateInput, error) {
	var cfg diskCreateInput

	if model.Name.IsNull() || model.Name.IsUnknown() {
		return cfg, errMissingResourceName
	}

	if model.Size.IsNull() || model.Size.IsUnknown() {
		return cfg, errMissingDiskSize
	}

	sizeBytes, err := helpers.ParseSize(model.Size.ValueString())
	if err != nil {
		return cfg, fmt.Errorf("invalid disk size %q: %w", model.Size.ValueString(), err)
	}

	cfg.name = model.Name.ValueString()
	cfg.sizeBytes = sizeBytes

	if !model.Format.IsNull() && !model.Format.IsUnknown() {
		cfg.format = domain.DiskFormat(model.Format.ValueString())
	}

	return cfg, nil
}
