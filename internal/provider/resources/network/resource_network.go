package network

import (
	"context"
	"errors"
	"fmt"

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

var _ resource.Resource = (*Resource)(nil)
var _ resource.ResourceWithImportState = (*Resource)(nil)

// Resource implements the resource.Resource interface for lima_network resources.
type Resource struct {
	lima.Client
}

// NewResource creates a new network resource.
func NewResource(l lima.Client) *Resource {
	return &Resource{l}
}

// Metadata implements resource.Resource.
func (r *Resource) Metadata(_ context.Context, _ resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = "lima_network"
}

// Schema implements resource.Resource.
func (r *Resource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description:         "Manages a Lima network via the lima.ctl CLI.",
		MarkdownDescription: "",
		DeprecationMessage:  "",
		Blocks:              nil,
		Version:             0,
		Attributes:          networkResourceAttributes(),
	}
}

// networkResourceAttributes returns the attribute map for the network resource.
func networkResourceAttributes() map[string]schema.Attribute {
	return map[string]schema.Attribute{
		lima.AttrName: schema.StringAttribute{
			Required:            true,
			Description:         "Name of the Lima network. Must be unique on the host and not a Lima default.",
			MarkdownDescription: "",
			Validators:          []validator.String{NameValidator{}},
			PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
		},
		"mode": schema.StringAttribute{
			Optional:      true,
			Computed:      true,
			Default:       stringdefault.StaticString("user-v2"),
			Description:   "Network mode (user, user-v2, slirp4netns, vz, bridged, macvlan).",
			PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
		},
		"gateway": schema.StringAttribute{
			Optional: true,
			Description: "Gateway in CIDR notation (e.g. 192.168.42.1/24). " +
				"Required for user, user-v2 and slirp4netns modes.",
			PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
		},
		"interface": schema.StringAttribute{
			Optional:      true,
			Description:   "Host interface for bridged mode.",
			PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
		},
		"netmask": schema.StringAttribute{
			Computed:    true,
			Description: "Netmask derived from the gateway, as reported by lima.ctl.",
		},
	}
}

// Create implements resource.Resource.
func (r *Resource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan Model
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)

	if resp.Diagnostics.HasError() {
		return
	}

	// Validate that the network name doesn't conflict with Lima defaults.
	validateErr := ValidateNetworkName(plan.Name.ValueString())
	if validateErr != nil {
		resp.Diagnostics.AddError("Invalid network name", validateErr.Error())

		return
	}

	err := r.CreateNetwork(ctx, plan.Name.ValueString(),
		lima.NetworkCreateMode(plan.Mode.ValueString()),
		plan.Gateway.ValueString(), plan.Iface.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Failed to create Lima network", err.Error())

		return
	}

	net, err := r.ListNetwork(ctx, plan.Name.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Failed to read Lima network", err.Error())

		return
	}

	plan.ApplyNetwork(net)
	resp.Diagnostics.Append(resp.State.Set(ctx, plan)...)
}

// Read implements resource.Resource.
func (r *Resource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state Model
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)

	if resp.Diagnostics.HasError() {
		return
	}

	net, err := r.ListNetwork(ctx, state.Name.ValueString())
	if errors.Is(err, lima.ErrNetworkNotFound) {
		resp.State.RemoveResource(ctx)

		return
	}

	if err != nil {
		resp.Diagnostics.AddError("Failed to read Lima network", err.Error())

		return
	}

	state.ApplyNetwork(net)
	resp.Diagnostics.Append(resp.State.Set(ctx, state)...)
}

// Update implements resource.Resource.
func (r *Resource) Update(_ context.Context, _ resource.UpdateRequest, resp *resource.UpdateResponse) {
	resp.Diagnostics.AddError("In-place update is not supported",
		"lima.ctl has no network edit command; all attributes of lima_network require replacement")
}

// Delete implements resource.Resource.
func (r *Resource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state Model
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)

	if resp.Diagnostics.HasError() {
		return
	}

	err := r.DeleteNetwork(ctx, state.Name.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Failed to delete Lima network", err.Error())
	}
}

// ImportState implements resource.ResourceWithImportState.
func (r *Resource) ImportState(ctx context.Context,
	req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	name := req.ID

	net, err := r.ListNetwork(ctx, name)
	if err != nil {
		resp.Diagnostics.AddError("Failed to import Lima network",
			fmt.Sprintf("network %q not found: %v", name, err))

		return
	}

	var state Model

	state.Name = types.StringValue(name)
	state.ApplyNetwork(net)
	resp.Diagnostics.Append(resp.State.Set(ctx, state)...)
}

// Model carries the Terraform configuration for a Lima network resource.
type Model struct {
	Name types.String `tfsdk:"name"`

	Mode types.String `tfsdk:"mode"`

	Gateway types.String `tfsdk:"gateway"`

	Iface types.String `tfsdk:"interface"`

	Netmask types.String `tfsdk:"netmask"`
}

// ApplyNetwork fills the model with the `lima.ctl network list --json` data.
// The gateway is configured as a CIDR but the CLI reports it split into
// gateway IP and netmask, so the CIDR is recombined for state consistency.
func (m *Model) ApplyNetwork(net lima.Network) {
	m.Mode = types.StringValue(string(net.Mode))

	m.Netmask = types.StringValue(net.Netmask)
	if net.Interface != "" {
		m.Iface = types.StringValue(net.Interface)
	}
	// Gateway is reported by the CLI as a full CIDR string (from gateway+netmask
	// passed at create). Always refresh to handle import and read.
	m.Gateway = types.StringValue(helpers.CidrFromParts(net.Gateway, net.Netmask))
}

// reservedNetworkNames lists network names pre-created by Lima.
func isReservedNetworkName(name string) bool {
	return name == "bridged" || name == "host" || name == "shared" || name == "user-v2"
}

// ValidateNetworkName returns an error if the name conflicts with a Lima default.
func ValidateNetworkName(name string) error {
	if isReservedNetworkName(name) {
		return fmt.Errorf("%w: %q", lima.ErrNetworkReserved, name)
	}

	return nil
}

// NameValidator validates that a network name is not a Lima default.
type NameValidator struct{}

// Description returns a human-readable description of the validation rule.
func (v NameValidator) Description(_ context.Context) string {
	return "network name must not be a Lima default (bridged, host, shared, user-v2)"
}

// MarkdownDescription returns a Markdown-formatted description of the validation rule.
func (v NameValidator) MarkdownDescription(_ context.Context) string {
	return "network name must not be a Lima default (bridged, host, shared, user-v2)"
}

// ValidateString validates that the network name is not a Lima default.
func (v NameValidator) ValidateString(
	_ context.Context, req validator.StringRequest, resp *validator.StringResponse,
) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}

	name := req.ConfigValue.ValueString()
	if isReservedNetworkName(name) {
		resp.Diagnostics.AddAttributeError(
			req.Path,
			"Invalid Network Name",
			fmt.Sprintf("network name %q is a Lima default and cannot be used for terraform-managed networks. "+
				"Please use a unique name.", name),
		)
	}
}
