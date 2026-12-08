package provider

import (
	"context"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	stringdefault "github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	stringplanmodifier "github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"

	"github.com/motim/terraform-provider-lima/internal/domain"
	"github.com/motim/terraform-provider-lima/internal/helpers"
)

// diskResource implements the lima_disk resource.
type diskResource struct {
	client *Client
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
				Description: "Host-qualified disk identifier <host>/<name>. This is the resource identifier.",
			},
			attrName: schema.StringAttribute{
				Required:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
				Description:   "Lima disk name.",
			},
			attrHost: schema.StringAttribute{
				Optional: true,
				Computed: true,
				Default:  stringdefault.StaticString(localHostName),
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
				Description: hostAttrDescription,
			},
			attrSize: schema.StringAttribute{
				Required: true,
				PlanModifiers: []planmodifier.String{
					growOnlySize{},
				},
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

	r.client = client
}

// Create creates the disk via the lima library.
func (r *diskResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	if r.client == nil {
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

	services, ok := resolveHostServices(r.client, model.Host, &resp.Diagnostics)
	if !ok {
		return
	}

	err = services.Disk.CreateDisk(ctx, cfg.name, cfg.sizeBytes, cfg.format)
	if err != nil {
		sum, detail := serviceError(err, "Unable to Create Disk")
		resp.Diagnostics.AddError(sum, detail)

		return
	}

	r.refreshDisk(ctx, services, &model)
	resp.State.Set(ctx, &model)
}

// Read refreshes the Terraform state from the live disk.
func (r *diskResource) Read(ctx context.Context, _ resource.ReadRequest, resp *resource.ReadResponse) {
	if r.client == nil {
		resp.Diagnostics.AddError("Provider Not Configured", "The Lima provider was not configured.")

		return
	}

	var model DiskModel

	diags := resp.State.Get(ctx, &model)
	resp.Diagnostics.Append(diags...)

	if resp.Diagnostics.HasError() {
		return
	}

	services, ok := resolveHostServices(r.client, model.Host, &resp.Diagnostics)
	if !ok {
		return
	}

	listHostResource(ctx, resp.State, model.Name.ValueString(), services.Disk.ListDisk,
		domain.ErrDiskNotFound, "Unable to Read Disk",
		func(live domain.Disk) {
			model.ApplyDisk(live)
			resp.State.Set(ctx, &model)
		},
		&resp.Diagnostics)
}

// Update resizes the disk when the size changed in the plan.
func (r *diskResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	if r.client == nil {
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

	services, ok := resolveHostServices(r.client, plan.Host, &resp.Diagnostics)
	if !ok {
		return
	}

	if plan.Size.ValueString() == state.Size.ValueString() {
		// No size change: nothing to do except refresh state.
		r.refreshDisk(ctx, services, &plan)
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

	err = services.Disk.ResizeDisk(ctx, plan.Name.ValueString(), sizeBytes)
	if err != nil {
		sum, detail := serviceError(err, "Unable to Resize Disk")
		resp.Diagnostics.AddError(sum, detail)

		return
	}

	r.refreshDisk(ctx, services, &plan)
	resp.State.Set(ctx, &plan)
}

// Delete removes the disk from Lima.
func (r *diskResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	if r.client == nil {
		resp.Diagnostics.AddError("Provider Not Configured", "The Lima provider was not configured.")

		return
	}

	var model DiskModel

	diags := req.State.Get(ctx, &model)
	resp.Diagnostics.Append(diags...)

	if resp.Diagnostics.HasError() {
		return
	}

	services, ok := resolveHostServices(r.client, model.Host, &resp.Diagnostics)
	if !ok {
		return
	}

	deleteHostResource(ctx, model.Name.ValueString(), services.Disk.DeleteDisk,
		domain.ErrDiskNotFound, "Unable to Delete Disk", &resp.Diagnostics)
}

// ImportState sets the ID, host, and name attributes from the import ID.
func (r *diskResource) ImportState(
	ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse,
) {
	host, name, err := splitResourceID(req.ID)
	if err != nil {
		resp.Diagnostics.AddError("Invalid Import ID", err.Error())

		return
	}

	resource.ImportStatePassthroughID(ctx, path.Root(attrID), req, resp)
	diags := resp.State.SetAttribute(ctx, path.Root(attrHost), host)
	resp.Diagnostics.Append(diags...)
	diags = resp.State.SetAttribute(ctx, path.Root(attrName), name)
	resp.Diagnostics.Append(diags...)
}

// refreshDisk re-reads live state and fills the model. Not fatal on failure.
func (r *diskResource) refreshDisk(ctx context.Context, services HostServices, model *DiskModel) {
	if model == nil {
		// coverage: callers always pass a non-nil model; this guard is
		// defensive against a nil argument that cannot reach this function.
		return
	}

	disk, err := services.Disk.ListDisk(ctx, model.Name.ValueString())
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
