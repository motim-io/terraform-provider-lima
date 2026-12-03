package provider

import (
	"context"
	"errors"
	"maps"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	boolplanmodifier "github.com/hashicorp/terraform-plugin-framework/resource/schema/boolplanmodifier"
	listplanmodifier "github.com/hashicorp/terraform-plugin-framework/resource/schema/listplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	stringplanmodifier "github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/motim/terraform-provider-lima/internal/domain"
)

// instanceResource implements the lima_instance resource.
type instanceResource struct {
	service domain.InstanceService
}

// Metadata returns the full resource type name.
func (r *instanceResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_instance"
}

// Schema defines the instance attributes.
func (r *instanceResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Manages a Lima VM instance.",
		Attributes:          instanceSchemaAttributes(),
	}
}

func instanceSchemaAttributes() map[string]schema.Attribute {
	attrs := instanceIdentityAttributes()
	maps.Copy(attrs, instanceConfigAttributes())
	maps.Copy(attrs, instanceComputedAttributes())

	return attrs
}

func instanceIdentityAttributes() map[string]schema.Attribute {
	return map[string]schema.Attribute{
		attrID: schema.StringAttribute{
			Computed:    true,
			Description: "Lima instance name. This is the resource identifier.",
		},
		attrName: schema.StringAttribute{
			Required:      true,
			PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
			Description:   "Lima instance name.",
		},
		attrTemplate: schema.StringAttribute{
			Optional:      true,
			PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
			Description:   "Lima template reference (e.g. `template:ubuntu`) or a local template file path.",
		},
		attrConfig: schema.StringAttribute{
			Optional:      true,
			PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
			Description:   "Full Lima YAML document. Overlays on top of `template` when both are set.",
		},
		attrImages: schema.ListNestedAttribute{
			Optional:      true,
			PlanModifiers: []planmodifier.List{listplanmodifier.RequiresReplace()},
			Description:   "Disk images for the instance. Mutually exclusive with `template`.",
			NestedObject: schema.NestedAttributeObject{
				Attributes: map[string]schema.Attribute{
					attrLocation: schema.StringAttribute{
						Required:    true,
						Description: "URL of the disk image.",
					},
					attrArch: schema.StringAttribute{
						Optional:    true,
						Description: "Target architecture (e.g. `aarch64`, `x86_64`).",
					},
					attrDigest: schema.StringAttribute{
						Optional:    true,
						Description: "SHA-256 digest of the image (e.g. `sha256:abc...`).",
					},
				},
			},
		},
	}
}

func instanceConfigAttributes() map[string]schema.Attribute {
	return map[string]schema.Attribute{
		attrCPUs: schema.Int64Attribute{
			Optional:    true,
			Description: "Number of virtual CPUs.",
		},
		attrMemory: schema.StringAttribute{
			Optional:    true,
			Description: "Memory size (e.g. `4GiB`, `8192MiB`).",
		},
		attrDisk: schema.StringAttribute{
			Optional:    true,
			Description: "Disk size (e.g. `50GiB`).",
		},
		attrArch: schema.StringAttribute{
			Optional:      true,
			PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
			Description:   "Machine architecture (e.g. `x86_64`, `aarch64`).",
		},
		attrVMType: schema.StringAttribute{
			Optional:    true,
			Description: "VM backend (`qemu`, `vz`, `wsl2`).",
		},
		attrContainerdMode: schema.StringAttribute{
			Optional:      true,
			PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
			Description:   "Containerd mode (`user`, `system`, `user+system`, `none`).",
		},
		attrMountType: schema.StringAttribute{
			Optional:    true,
			Description: "Host-guest mount mechanism (`reverse-sshfs`, `9p`, `virtiofs`, `wsl2`).",
		},
		attrNetworkMode: schema.StringAttribute{
			Optional:      true,
			PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
			Description:   "Network mode (e.g. `vzNAT`, `lima:shared`, `user`).",
		},
		attrProtected: schema.BoolAttribute{
			Optional:    true,
			Computed:    true,
			Description: "Enable Lima deletion protection.",
		},
		attrAutostart: schema.BoolAttribute{
			Optional:    true,
			Description: "Start the instance at boot.",
		},
		attrPlain: schema.BoolAttribute{
			Optional:      true,
			PlanModifiers: []planmodifier.Bool{boolplanmodifier.RequiresReplace()},
			Description:   "Disable Lima extra features (containerd, DNS, etc.).",
		},
	}
}

func instanceComputedAttributes() map[string]schema.Attribute {
	return map[string]schema.Attribute{
		attrStatus: schema.StringAttribute{
			Computed:    true,
			Description: "Current Lima instance status (e.g. `Running`, `Stopped`).",
		},
		attrHostname: schema.StringAttribute{
			Computed:    true,
			Description: "Instance hostname.",
		},
		attrDir: schema.StringAttribute{
			Computed:    true,
			Description: "Lima instance directory.",
		},
		attrSSHAddress: schema.StringAttribute{
			Computed:    true,
			Description: "SSH address for the instance.",
		},
		attrSSHConfigFile: schema.StringAttribute{
			Computed:    true,
			Description: "SSH config file for the instance.",
		},
		attrSSHLocalPort: schema.Int64Attribute{
			Computed:    true,
			Description: "Local port for the SSH connection.",
		},
		attrMessage: schema.StringAttribute{
			Computed:    true,
			Description: "Lima message for the instance.",
		},
	}
}

// Configure receives the provider-configured client.
func (r *instanceResource) Configure(
	_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse,
) {
	client := resourceClient(req, resp)
	if client == nil {
		return
	}

	r.service = client.Instance
}

// Create creates the instance via the lima library.
func (r *instanceResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	if r.service == nil {
		resp.Diagnostics.AddError("Provider Not Configured", "The Lima provider was not configured.")

		return
	}

	var model InstanceModel

	diags := req.Plan.Get(ctx, &model)
	resp.Diagnostics.Append(diags...)

	if resp.Diagnostics.HasError() {
		return
	}

	if model.Name.IsNull() || model.Name.IsUnknown() {
		resp.Diagnostics.AddError("Missing Instance Name", errMissingResourceName.Error())

		return
	}

	name := model.Name.ValueString()

	cfg, err := InstanceConfigFromModel(model)
	if err != nil {
		resp.Diagnostics.AddError("Invalid Instance Configuration", err.Error())

		return
	}

	err = r.service.CreateInstance(ctx, name, cfg)
	if err != nil {
		resp.Diagnostics.AddError("Unable to Create Instance", err.Error())

		return
	}

	r.refreshInstance(ctx, &model)
	resp.State.Set(ctx, &model)
}

// Read refreshes the Terraform state from the live instance.
func (r *instanceResource) Read(ctx context.Context, _ resource.ReadRequest, resp *resource.ReadResponse) {
	if r.service == nil {
		resp.Diagnostics.AddError("Provider Not Configured", "The Lima provider was not configured.")

		return
	}

	var model InstanceModel

	diags := resp.State.Get(ctx, &model)
	resp.Diagnostics.Append(diags...)

	if resp.Diagnostics.HasError() {
		return
	}

	inst, err := r.service.ListInstance(ctx, model.Name.ValueString())
	if err != nil {
		if errors.Is(err, domain.ErrInstanceNotFound) {
			resp.State.RemoveResource(ctx)

			return
		}

		resp.Diagnostics.AddError("Unable to Read Instance", err.Error())

		return
	}

	model.ApplyInstance(inst)
	resp.State.Set(ctx, &model)
}

// Update applies in-place changes supported by limactl.
func (r *instanceResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	if r.service == nil {
		resp.Diagnostics.AddError("Provider Not Configured", "The Lima provider was not configured.")

		return
	}

	var plan, state InstanceModel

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

	name := plan.Name.ValueString()

	if !r.applyProtection(ctx, name, plan.Protected, state.Protected, resp) {
		return
	}

	if !r.applyAutostart(ctx, name, plan.Autostart, state.Autostart, resp) {
		return
	}

	if instanceEditChanged(&plan, &state) {
		// limactl edit supports cpus/memory/disk/vm_type/mount_type.
		err := r.service.EditInstance(ctx, name, editConfigFromPlan(&plan))
		if err != nil {
			resp.Diagnostics.AddError("Unable to Edit Instance", err.Error())

			return
		}
	}

	r.refreshInstance(ctx, &plan)
	resp.State.Set(ctx, &plan)
}

// Delete removes the instance from Lima.
func (r *instanceResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	if r.service == nil {
		resp.Diagnostics.AddError("Provider Not Configured", "The Lima provider was not configured.")

		return
	}

	var model InstanceModel

	diags := req.State.Get(ctx, &model)
	resp.Diagnostics.Append(diags...)

	if resp.Diagnostics.HasError() {
		return
	}

	err := r.service.DeleteInstance(ctx, model.Name.ValueString())
	if err != nil {
		if errors.Is(err, domain.ErrInstanceNotFound) {
			// Already gone; remove from state.
			return
		}

		resp.Diagnostics.AddError("Unable to Delete Instance", err.Error())

		return
	}
}

// ImportState sets the ID (and name) attribute from the import ID.
func (r *instanceResource) ImportState(
	ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse,
) {
	resource.ImportStatePassthroughID(ctx, path.Root(attrID), req, resp)
	diags := resp.State.SetAttribute(ctx, path.Root(attrName), req.ID)
	resp.Diagnostics.Append(diags...)
}

// refreshInstance re-reads live state and fills the model. Not fatal on failure:
// the model already holds good config values, and the next refresh fills the rest.
func (r *instanceResource) refreshInstance(ctx context.Context, model *InstanceModel) {
	if model == nil {
		// coverage: callers always pass a non-nil model; this guard is
		// defensive against a nil argument that cannot reach this function.
		return
	}

	inst, err := r.service.ListInstance(ctx, model.Name.ValueString())
	if err != nil {
		return
	}

	model.ApplyInstance(inst)
}

// applyProtection applies the protected state change when the plan differs.
// Returns false if the change could not be applied.
func (r *instanceResource) applyProtection(
	ctx context.Context, name string, plan, state types.Bool, resp *resource.UpdateResponse,
) bool {
	if !knownBool(plan) || !knownBool(state) || plan.ValueBool() == state.ValueBool() {
		return true
	}

	var err error

	if plan.ValueBool() {
		err = r.service.ProtectInstance(ctx, name)
	} else {
		err = r.service.UnprotectInstance(ctx, name)
	}

	if err != nil {
		resp.Diagnostics.AddError("Unable to Update Instance Protection", err.Error())

		return false
	}

	return true
}

// applyAutostart applies the autostart state change when the plan differs.
// Returns false if the change could not be applied.
func (r *instanceResource) applyAutostart(
	ctx context.Context, name string, plan, state types.Bool, resp *resource.UpdateResponse,
) bool {
	if !knownBool(plan) || !knownBool(state) || plan.ValueBool() == state.ValueBool() {
		return true
	}

	var err error

	if plan.ValueBool() {
		err = r.service.EnableAutostart(ctx, name)
	} else {
		err = r.service.DisableAutostart(ctx, name)
	}

	if err != nil {
		resp.Diagnostics.AddError("Unable to Update Instance Autostart", err.Error())

		return false
	}

	return true
}

// instanceEditChanged reports whether any in-place edit attribute changed.
func instanceEditChanged(plan, state *InstanceModel) bool {
	return plan.CPUs.ValueInt64() != state.CPUs.ValueInt64() ||
		plan.Memory.ValueString() != state.Memory.ValueString() ||
		plan.Disk.ValueString() != state.Disk.ValueString() ||
		plan.VMType.ValueString() != state.VMType.ValueString() ||
		plan.MountType.ValueString() != state.MountType.ValueString()
}

// editConfigFromPlan builds a minimal config for an in-place edit.
func editConfigFromPlan(plan *InstanceModel) *domain.InstanceConfig {
	return &domain.InstanceConfig{
		Template:        "",
		Config:          "",
		CPUs:            int(plan.CPUs.ValueInt64()),
		Memory:          plan.Memory.ValueString(),
		Disk:            plan.Disk.ValueString(),
		Arch:            "",
		VMType:          domain.InstanceType(plan.VMType.ValueString()),
		MountType:       domain.MountType(plan.MountType.ValueString()),
		ContainerdMode:  "",
		Containerd:      domain.ContainerdConfig{System: nil, User: nil},
		NetworkMode:     "",
		AdditionalDisks: nil,
		Images:          nil,
		Protected:       false,
		Autostart:       false,
		Plain:           false,
	}
}

// knownBool reports whether the value is neither null nor unknown.
func knownBool(b types.Bool) bool {
	return !b.IsNull() && !b.IsUnknown()
}
