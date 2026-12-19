package provider

import (
	"context"
	"fmt"
	"maps"

	"github.com/hashicorp/terraform-plugin-framework-timeouts/resource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	stringdefault "github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	stringplanmodifier "github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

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
func (r *diskResource) Schema(ctx context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	attrs := diskIdentityAttributes()
	maps.Copy(attrs, diskCreateAttributes())
	maps.Copy(attrs, diskComputedAttributes())
	attrs[attrTimeouts] = timeouts.AttributesAll(ctx)

	resp.Schema = schema.Schema{
		MarkdownDescription: "Manages a Lima disk.\n\n" +
			"If an instance was force stopped, it may leave a disk locked while not actually " +
			"using it. Such disks are recovered manually with `limactl disk unlock <name>`; " +
			"unlocking is outside this provider's declarative scope.",
		Attributes: attrs,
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

// Create creates the disk via the lima library, or imports it from the
// create-only `source` attribute when one is set.
func (r *diskResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	if !requireConfiguredClient(r.client, &resp.Diagnostics) {
		return
	}

	var model DiskModel

	diags := req.Plan.Get(ctx, &model)
	resp.Diagnostics.Append(diags...)

	if resp.Diagnostics.HasError() {
		return
	}

	ctx, cancel := applyTimeout(ctx, &resp.Diagnostics, model.Timeouts.Create, r.client.OpTimeout(defaultTimeout))
	defer cancel()

	services, ok := resolveHostServices(r.client, model.Host, &resp.Diagnostics)
	if !ok {
		return
	}

	if isSourceSet(model.Source) {
		importDiskFromModel(ctx, services, &model, &resp.Diagnostics)
	} else {
		createDiskFromModel(ctx, services, &model, &resp.Diagnostics)
	}

	if resp.Diagnostics.HasError() {
		return
	}

	r.refreshDisk(ctx, services, &model)
	resp.State.Set(ctx, &model)
}

// Read refreshes the Terraform state from the live disk.
func (r *diskResource) Read(ctx context.Context, _ resource.ReadRequest, resp *resource.ReadResponse) {
	if !requireConfiguredClient(r.client, &resp.Diagnostics) {
		return
	}

	var model DiskModel

	diags := resp.State.Get(ctx, &model)
	resp.Diagnostics.Append(diags...)

	if resp.Diagnostics.HasError() {
		return
	}

	readHostResource(ctx, r.client, resp, &model, model.Timeouts.Read, model.Host, model.Name.ValueString(),
		diskListFrom, domain.ErrDiskNotFound, "Unable to Read Disk", applyDiskModel)
}

// Update resizes the disk when the size changed in the plan.
func (r *diskResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	if !requireConfiguredClient(r.client, &resp.Diagnostics) {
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

	ctx, cancel := applyTimeout(ctx, &resp.Diagnostics, plan.Timeouts.Update, r.client.OpTimeout(defaultTimeout))
	defer cancel()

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
	if !requireConfiguredClient(r.client, &resp.Diagnostics) {
		return
	}

	var model DiskModel

	diags := req.State.Get(ctx, &model)
	resp.Diagnostics.Append(diags...)

	if resp.Diagnostics.HasError() {
		return
	}

	ctx, cancel := applyTimeout(ctx, &resp.Diagnostics, model.Timeouts.Delete, r.client.OpTimeout(defaultTimeout))
	defer cancel()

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
	importHostQualifiedName(ctx, req, resp)
}

// ValidateConfig enforces the source/size/format exclusivity the schema
// cannot express: `source` imports an existing image (size and format come
// from the source file), while the normal create path requires `size`.
func (r *diskResource) ValidateConfig(
	ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse,
) {
	var model DiskModel

	diags := req.Config.Get(ctx, &model)
	resp.Diagnostics.Append(diags...)

	if resp.Diagnostics.HasError() {
		return
	}

	validateDiskSourceExclusivity(&model, &resp.Diagnostics)
}

// refreshDisk re-reads live state and fills the model. Not fatal on failure.
func (r *diskResource) refreshDisk(ctx context.Context, services HostServices, model *DiskModel) {
	refreshResource(ctx, model, diskModelName, services.Disk.ListDisk, applyDiskModel)
}

// diskModelName extracts the disk name used for the refresh lookup.
func diskModelName(model *DiskModel) string { return model.Name.ValueString() }

// applyDiskModel applies the live disk state to the model.
func applyDiskModel(model *DiskModel, disk domain.Disk) { model.ApplyDisk(disk) }

// diskListFrom extracts the disk list function from the host's services.
func diskListFrom(services HostServices) func(context.Context, string) (domain.Disk, error) {
	return services.Disk.ListDisk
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

	if sizeBytes <= 0 {
		return cfg, fmt.Errorf("invalid disk size %q: %w", model.Size.ValueString(), errNonPositiveDiskSize)
	}

	cfg.name = model.Name.ValueString()
	cfg.sizeBytes = sizeBytes

	if !model.Format.IsNull() && !model.Format.IsUnknown() {
		cfg.format = domain.DiskFormat(model.Format.ValueString())
	}

	return cfg, nil
}

// createDiskFromModel validates the model for the normal create path and
// calls CreateDisk.
func createDiskFromModel(ctx context.Context, services HostServices, model *DiskModel, diags *diag.Diagnostics) {
	cfg, err := diskCreateInputFromModel(model)
	if err != nil {
		diags.AddError(summaryInvalidDiskConfig, err.Error())

		return
	}

	err = services.Disk.CreateDisk(ctx, cfg.name, cfg.sizeBytes, cfg.format)
	if err != nil {
		sum, detail := serviceError(err, "Unable to Create Disk")
		diags.AddError(sum, detail)
	}
}

// importDiskFromModel imports the disk from the create-only `source`
// attribute via ImportDisk.
func importDiskFromModel(ctx context.Context, services HostServices, model *DiskModel, diags *diag.Diagnostics) {
	if model.Name.IsNull() || model.Name.IsUnknown() {
		diags.AddError(summaryInvalidDiskConfig, errMissingResourceName.Error())

		return
	}

	err := services.Disk.ImportDisk(ctx, model.Name.ValueString(), model.Source.ValueString())
	if err != nil {
		sum, detail := serviceError(err, "Unable to Import Disk")
		diags.AddError(sum, detail)
	}
}

// isSourceSet reports whether the create-only source attribute carries a
// known configuration value.
func isSourceSet(source types.String) bool {
	return !source.IsNull() && !source.IsUnknown()
}

// validateDiskSourceExclusivity reports attribute-path errors for invalid
// source/size/format combinations: `source` imports an existing image, so it
// cannot be combined with `size` or `format`; the normal create path requires
// `size`.
func validateDiskSourceExclusivity(model *DiskModel, diags *diag.Diagnostics) {
	if isSourceSet(model.Source) {
		if !model.Size.IsNull() && !model.Size.IsUnknown() {
			diags.AddAttributeError(path.Root(attrSize), summaryInvalidDiskConfig, errDiskSourceWithSize.Error())
		}

		if !model.Format.IsNull() && !model.Format.IsUnknown() {
			diags.AddAttributeError(path.Root(attrFormat), summaryInvalidDiskConfig, errDiskSourceWithFormat.Error())
		}

		return
	}

	if model.Size.IsNull() {
		diags.AddAttributeError(path.Root(attrSize), summaryInvalidDiskConfig, errMissingDiskSizeUnlessSource.Error())
	}
}

// diskFormatValidator restricts the disk format at plan time to the values
// Lima accepts: `limactl disk create --format` validates the same set and
// would reject anything else only at apply time.
type diskFormatValidator struct{}

var _ validator.String = diskFormatValidator{}

// Description implements the validator describer.
func (diskFormatValidator) Description(context.Context) string {
	return "format must be `qcow2` or `raw`"
}

// MarkdownDescription implements the validator describer.
func (diskFormatValidator) MarkdownDescription(context.Context) string {
	return "format must be `qcow2` or `raw`"
}

// ValidateString rejects formats outside the set Lima accepts. Null and
// unknown values pass through: format is optional and defaults to qcow2.
func (diskFormatValidator) ValidateString(
	_ context.Context, req validator.StringRequest, resp *validator.StringResponse,
) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}

	value := req.ConfigValue.ValueString()
	if value != string(domain.DiskFormatQcow2) && value != string(domain.DiskFormatRaw) {
		resp.Diagnostics.AddAttributeError(
			req.Path,
			"Invalid Disk Format",
			fmt.Sprintf("Invalid disk format %q: format must be %q or %q.",
				value, domain.DiskFormatQcow2, domain.DiskFormatRaw),
		)
	}
}

// diskIdentityAttributes returns the identity attributes of a lima_disk.
func diskIdentityAttributes() map[string]schema.Attribute {
	return map[string]schema.Attribute{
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
	}
}

// diskCreateAttributes returns the create-input attributes of a lima_disk.
func diskCreateAttributes() map[string]schema.Attribute {
	return map[string]schema.Attribute{
		attrSize: schema.StringAttribute{
			Optional: true,
			Computed: true,
			PlanModifiers: []planmodifier.String{
				growOnlySize{},
			},
			Description: "Disk size, e.g. `20GiB` or `1024MiB`. Parsed by the provider: " +
				"IEC units (`KiB`, `MiB`, `GiB`, `TiB`, `PiB`, `EiB`) are 1024-based, decimal units " +
				"(`KB`, `MB`, `GB`, `TB`, `PB`, `EB`) are 1000-based; suffixes are case-insensitive " +
				"and a bare number is rejected. Required unless `source` is set.",
		},
		attrFormat: schema.StringAttribute{
			Optional:      true,
			PlanModifiers: []planmodifier.String{replaceOnRealChangeString{}},
			Validators:    []validator.String{diskFormatValidator{}},
			Description: "Disk format (`qcow2` or `raw`). Defaults to `qcow2`. " +
				"Lima may store a different format than requested (the vz driver requires " +
				"raw images); see `actual_format` for what Lima reports. " +
				"Mutually exclusive with `source`.",
		},
		attrSource: schema.StringAttribute{
			Optional:      true,
			PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
			Description: "Path of an existing disk image to import via `limactl disk import`. " +
				"Create-only: changing it replaces the resource. The imported disk takes its " +
				"size and format from the source file, so `size` and `format` must not be set.",
		},
	}
}

// diskComputedAttributes returns the computed attributes of a lima_disk.
func diskComputedAttributes() map[string]schema.Attribute {
	return map[string]schema.Attribute{
		attrActualFormat: schema.StringAttribute{
			Computed:    true,
			Description: "Format actually stored by Lima (may differ from requested on vz hosts).",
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
	}
}
