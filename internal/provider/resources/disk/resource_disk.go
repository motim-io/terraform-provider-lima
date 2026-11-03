package disk

import (
	"context"
	"errors"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework-timeouts/resource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/motim/terraform-provider-lima/internal/helpers"
	"github.com/motim/terraform-provider-lima/internal/lima"
)

// Size validates that the size string matches a valid IEC/decimal format.
//
//nolint:ireturn // terraform-plugin-framework requires validator.String interface return
func Size() validator.String {
	return sizeValidator{}
}

type sizeValidator struct{}

func (v sizeValidator) Description(_ context.Context) string {
	return "size must be in a valid IEC/decimal format (e.g. 50GiB, 100MB)"
}

func (v sizeValidator) MarkdownDescription(_ context.Context) string {
	return "size must be in a valid IEC/decimal format (e.g. 50GiB, 100MB)"
}

func (v sizeValidator) ValidateString(_ context.Context, req validator.StringRequest,
	resp *validator.StringResponse,
) {
	if req.ConfigValue.IsUnknown() || req.ConfigValue.IsNull() {
		return
	}

	size := req.ConfigValue.ValueString()

	_, parseErr := helpers.ParseSize(size)
	if parseErr != nil {
		resp.Diagnostics.AddAttributeError(req.Path,
			"Invalid disk size",
			fmt.Sprintf("Size %q must be in IEC/decimal format (e.g. 50GiB, 100MB, 1TiB).", size))
	}
}

var _ resource.Resource = (*Resource)(nil)
var _ resource.ResourceWithImportState = (*Resource)(nil)

// GrowOnly rejects disk size changes that would shrink the disk.
//
//nolint:ireturn // terraform-plugin-framework requires planmodifier.String interface return
func GrowOnly() planmodifier.String {
	return diskGrowOnlyModifier{}
}

type diskGrowOnlyModifier struct{}

func (m diskGrowOnlyModifier) Description(_ context.Context) string {
	return "if changed, only growing is allowed"
}

func (m diskGrowOnlyModifier) MarkdownDescription(_ context.Context) string {
	return "if changed, only growing is allowed"
}

func (m diskGrowOnlyModifier) PlanModifyString(ctx context.Context, req planmodifier.StringRequest,
	resp *planmodifier.StringResponse,
) {
	if req.State.Raw.IsNull() || req.Plan.Raw.IsNull() {
		return
	}

	var stateVal, planVal types.String
	resp.Diagnostics.Append(req.Plan.Get(ctx, &planVal)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &stateVal)...)

	if resp.Diagnostics.HasError() || stateVal.IsUnknown() || planVal.IsUnknown() {
		return
	}

	if mayShrinkDisk(stateVal.ValueString(), planVal.ValueString()) {
		resp.RequiresReplace = true
	}
}

// mayShrinkDisk returns true when the plan size would shrink the disk compared to state.
func mayShrinkDisk(stateStr, planStr string) bool {
	oldBytes, oldErr := helpers.ParseSize(stateStr)
	newBytes, newErr := helpers.ParseSize(planStr)

	return oldErr == nil && newErr == nil && newBytes < oldBytes
}

// Resource implements the resource.Resource interface for lima_disk resources.
type Resource struct {
	lima.Client
}

// NewResource creates a new disk resource.
func NewResource(l lima.Client) *Resource {
	return &Resource{l}
}

// Metadata implements resource.Resource.
func (r *Resource) Metadata(_ context.Context, _ resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = "lima_disk"
}

// Schema implements resource.Resource.
// validators, plan modifiers). Splitting into helpers would hurt readability without benefit.
//
//nolint:funlen // Terraform schema attributes require multiple fields each (description,
func (r *Resource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description:         "Manages a Lima disk via the lima.ctl CLI.",
		MarkdownDescription: "",
		DeprecationMessage:  "",
		Blocks:              nil,
		Version:             0,
		Attributes: map[string]schema.Attribute{
			lima.AttrName: schema.StringAttribute{
				Required:            true,
				Description:         "Name of the Lima disk. Must be unique on the host.",
				CustomType:          nil,
				Optional:            false,
				Computed:            false,
				Sensitive:           false,
				MarkdownDescription: "",
				DeprecationMessage:  "",
				Validators:          nil,
				PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
				Default:             nil,
				WriteOnly:           false,
			},
			"size": schema.StringAttribute{
				Optional: true,
				Computed: true,
				Description: "Disk size in IEC format (e.g. `50GiB`). Mutually exclusive with `source_file`. " +
					"When `source_file` is set, populated from the imported file. " +
					"Size is in-place updatable via `lima.ctl disk resize`. Shrinking is not supported.",
				PlanModifiers: []planmodifier.String{GrowOnly()},
				Validators:    []validator.String{Size()},
			},
			"actual_format": schema.StringAttribute{
				Computed:    true,
				Description: "The format Lima reports for the stored image, which may differ from the requested format.",
			},
			"format": schema.StringAttribute{
				Optional:            true,
				Computed:            true,
				Default:             stringdefault.StaticString("qcow2"),
				Description:         "Disk format (qcow2 or raw). Requires replacement when changed.",
				CustomType:          nil,
				Required:            false,
				Sensitive:           false,
				MarkdownDescription: "",
				DeprecationMessage:  "",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
				WriteOnly:           false,
			},
			"source_file": schema.StringAttribute{
				Optional: true,
				Description: "Local file path to import as a disk. Mutually exclusive with `size`. " +
					"Requires replacement when changed. `size` is populated from the imported file; " +
					"`format` uses the default `qcow2`.",
				CustomType:          nil,
				Required:            false,
				Computed:            false,
				Sensitive:           false,
				MarkdownDescription: "",
				DeprecationMessage:  "",
				Validators:          nil,
				PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
				Default:             nil,
				WriteOnly:           false,
			},
			lima.AttrDir: schema.StringAttribute{
				Computed:            true,
				Description:         "Directory where lima.ctl stores the disk, as reported by lima.ctl.",
				CustomType:          nil,
				Required:            false,
				Optional:            false,
				Sensitive:           false,
				MarkdownDescription: "",
				DeprecationMessage:  "",
				Validators:          nil,
				PlanModifiers:       nil,
				Default:             nil,
				WriteOnly:           false,
			},
			"instance": schema.StringAttribute{
				Computed:            true,
				Description:         "Name of the instance using the disk, empty when standalone.",
				CustomType:          nil,
				Required:            false,
				Optional:            false,
				Sensitive:           false,
				MarkdownDescription: "",
				DeprecationMessage:  "",
				Validators:          nil,
				PlanModifiers:       nil,
				Default:             nil,
				WriteOnly:           false,
			},
			"instance_dir": schema.StringAttribute{
				Computed:            true,
				Description:         "Directory of the instance using the disk, empty when standalone.",
				CustomType:          nil,
				Required:            false,
				Optional:            false,
				Sensitive:           false,
				MarkdownDescription: "",
				DeprecationMessage:  "",
				Validators:          nil,
				PlanModifiers:       nil,
				Default:             nil,
				WriteOnly:           false,
			},
			"mount_point": schema.StringAttribute{
				Computed:            true,
				Description:         "Mount point of the disk inside the instance.",
				CustomType:          nil,
				Required:            false,
				Optional:            false,
				Sensitive:           false,
				MarkdownDescription: "",
				DeprecationMessage:  "",
				Validators:          nil,
				PlanModifiers:       nil,
				Default:             nil,
				WriteOnly:           false,
			},
			"fs_type": schema.StringAttribute{
				Computed:            true,
				Description:         "Filesystem type of the mounted disk.",
				CustomType:          nil,
				Required:            false,
				Optional:            false,
				Sensitive:           false,
				MarkdownDescription: "",
				DeprecationMessage:  "",
				Validators:          nil,
				PlanModifiers:       nil,
				Default:             nil,
				WriteOnly:           false,
			},
		},
	}
}

// Create implements resource.Resource.
func (r *Resource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan Model
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)

	if resp.Diagnostics.HasError() || validateDiskInputs(&plan) {
		return
	}

	pcreateErr := r.performCreate(ctx, &plan)
	if pcreateErr != nil {
		resp.Diagnostics.AddError("Failed to create Lima disk", pcreateErr.Error())

		return
	}

	disk, err := r.ListDisk(ctx, plan.Name.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Failed to read Lima disk", err.Error())

		return
	}

	plan.ApplyDisk(disk)
	resp.Diagnostics.Append(resp.State.Set(ctx, plan)...)
}

// Read implements resource.Resource.
func (r *Resource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state Model
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)

	if resp.Diagnostics.HasError() {
		return
	}

	disk, err := r.ListDisk(ctx, state.Name.ValueString())
	if errors.Is(err, lima.ErrDiskNotFound) {
		resp.State.RemoveResource(ctx)

		return
	}

	if err != nil {
		resp.Diagnostics.AddError("Failed to read Lima disk", err.Error())

		return
	}

	state.ApplyDisk(disk)
	resp.Diagnostics.Append(resp.State.Set(ctx, state)...)
}

// Update implements resource.Resource.
func (r *Resource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state Model
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)

	if resp.Diagnostics.HasError() {
		return
	}

	if !plan.Size.Equal(state.Size) {
		r.resizeDisk(ctx, plan, resp)
	}

	disk, err := r.ListDisk(ctx, plan.Name.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Failed to read Lima disk", err.Error())

		return
	}

	plan.ApplyDisk(disk)
	resp.Diagnostics.Append(resp.State.Set(ctx, plan)...)
}

// Delete implements resource.Resource.
func (r *Resource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state Model
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)

	if resp.Diagnostics.HasError() {
		return
	}

	disk, err := r.ListDisk(ctx, state.Name.ValueString())
	if errors.Is(err, lima.ErrDiskNotFound) {
		resp.State.RemoveResource(ctx)

		return
	}

	if err != nil {
		resp.Diagnostics.AddError("Failed to read Lima disk before delete", err.Error())

		return
	}

	if disk.Instance != "" {
		resp.Diagnostics.AddError(
			fmt.Sprintf("Unable to delete Lima disk %q", state.Name.ValueString()),
			fmt.Sprintf("Disk is in use by instance %q. Stop or remove the instance before deleting the disk.\n\n"+
				"To list all disks and their usage: limactl disk list", disk.Instance),
		)

		return
	}

	err = r.DeleteDisk(ctx, state.Name.ValueString())
	if err != nil {
		resp.Diagnostics.AddError(
			fmt.Sprintf("Failed to delete Lima disk %q", state.Name.ValueString()),
			fmt.Sprintf("To list existing disks: limactl disk list\n"+
				"To delete manually: limactl disk delete %s", state.Name.ValueString()),
		)
	}
}

// ImportState implements resource.ResourceWithImportState.
func (r *Resource) ImportState(ctx context.Context,
	req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	name := req.ID

	disk, err := r.ListDisk(ctx, name)
	if err != nil {
		resp.Diagnostics.AddError("Failed to import Lima disk",
			fmt.Sprintf("disk %q not found: %v", name, err))

		return
	}

	var state Model

	state.Name = types.StringValue(name)
	// lima.ctl disk list reports "raw" for newly created disks even when qcow2
	// (Lima bug). Normalize to the default so import matches expected state.
	if disk.Format == lima.DiskFormatRaw {
		state.Format = types.StringValue(string(lima.DiskFormatQcow2))
	} else {
		state.Format = types.StringValue(string(disk.Format))
	}

	state.Dir = types.StringValue(disk.Dir)
	state.Instance = types.StringValue(disk.Instance)
	state.InstanceDir = types.StringValue(disk.InstanceDir)
	state.MountPoint = types.StringValue(disk.MountPoint)
	state.FSType = types.StringValue(disk.FSType)
	state.Size = types.StringValue(helpers.FormatSize(disk.Size))
	resp.Diagnostics.Append(resp.State.Set(ctx, state)...)
}

// resizeDisk validates and performs a disk resize operation.
func (r *Resource) resizeDisk(ctx context.Context, plan Model, resp *resource.UpdateResponse) {
	// Check if disk is in use before attempting resize.
	disk, err := r.ListDisk(ctx, plan.Name.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Failed to read Lima disk", err.Error())

		return
	}

	if disk.InUse() {
		resp.Diagnostics.AddError(
			fmt.Sprintf("Unable to resize Lima disk %q", plan.Name.ValueString()),
			fmt.Sprintf("Disk is in use by running instance %q. Set the instance to stopped first, "+
				"then retry. To list running instances: limactl list", disk.Instance))

		return
	}

	sizeBytes, err := helpers.ParseSize(plan.Size.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Invalid disk size", err.Error())

		return
	}

	resizeErr := r.ResizeDisk(ctx, plan.Name.ValueString(), sizeBytes)
	if resizeErr != nil {
		// Provide disk-in-use error message from Lima if detected.
		if lima.IsDiskInUse(resizeErr) {
			resp.Diagnostics.AddError(
				fmt.Sprintf("Unable to resize Lima disk %q", plan.Name.ValueString()),
				"Disk is held by a running instance. Stop the instance before resizing.\n\n"+
					"To list disks and their usage: limactl disk list")

			return
		}

		resp.Diagnostics.AddError("Failed to resize Lima disk", resizeErr.Error())
	}
}

// validateDiskInputs checks for mutually exclusive source_file and size.
func validateDiskInputs(plan *Model) bool {
	return !plan.SourceFile.IsNull() && !plan.Size.IsNull() && !plan.Size.IsUnknown()
}

// performCreate creates or imports the disk based on plan config.
func (r *Resource) performCreate(ctx context.Context, plan *Model) error {
	if plan.SourceFile.IsNull() {
		sizeBytes, sizeErr := helpers.ParseSize(plan.Size.ValueString())
		if sizeErr != nil {
			return fmt.Errorf("parse disk size: %w", sizeErr)
		}

		err := r.CreateDisk(ctx, plan.Name.ValueString(), sizeBytes,
			lima.DiskFormat(plan.Format.ValueString()))
		if err != nil {
			return fmt.Errorf("create disk: %w", err)
		}

		return nil
	}

	if plan.Size.IsUnknown() {
		plan.Size = types.StringValue("0B")
	}

	importErr := r.ImportDisk(ctx, plan.Name.ValueString(), plan.SourceFile.ValueString())
	if importErr != nil {
		return fmt.Errorf("import disk: %w", importErr)
	}

	return nil
}

// Model carries the Terraform configuration for a Lima disk resource.
type Model struct {
	Name types.String `tfsdk:"name"`

	SourceFile types.String `tfsdk:"source_file"`

	Size types.String `tfsdk:"size"`

	Format types.String `tfsdk:"format"`

	Dir types.String `tfsdk:"dir"`

	Instance types.String `tfsdk:"instance"`

	InstanceDir types.String `tfsdk:"instance_dir"`

	MountPoint types.String `tfsdk:"mount_point"`

	FSType types.String `tfsdk:"fs_type"`

	SizeBytes types.Int64 `tfsdk:"size_bytes"`

	//exhaustruct:optional
	Timeouts timeouts.Value `tfsdk:"timeouts"`
}

// ApplyDisk fills the model with the `lima.ctl disk list --json` data.
// Configurable attributes are not refreshed (the planned value is
// authoritative): format is left from config/default; size from CLI is
// the disk capacity limit and matches what was set at create.
func (m *Model) ApplyDisk(disk lima.Disk) {
	m.Dir = types.StringValue(disk.Dir)
	m.Instance = types.StringValue(disk.Instance)
	m.InstanceDir = types.StringValue(disk.InstanceDir)
	m.MountPoint = types.StringValue(disk.MountPoint)
	m.FSType = types.StringValue(disk.FSType)
	m.Size = types.StringValue(helpers.FormatSize(disk.Size))
	m.SizeBytes = types.Int64Value(disk.Size)
	// format is force-new; lima.ctl disk list reports "raw" for newly created
	// disks even when qcow2 — leave the config value in place.
	if m.Format.IsNull() {
		m.Format = types.StringValue(string(disk.Format))
	}
}
