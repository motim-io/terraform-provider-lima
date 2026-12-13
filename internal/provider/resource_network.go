package provider

import (
	"context"
	"fmt"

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
)

// networkResource implements the lima_network resource.
type networkResource struct {
	client *Client
}

// Metadata returns the full resource type name.
func (r *networkResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_network"
}

// Schema defines the network attributes.
func (r *networkResource) Schema(ctx context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Manages a Lima network.",
		Attributes: map[string]schema.Attribute{
			attrID: schema.StringAttribute{
				Computed:    true,
				Description: "Host-qualified network identifier <host>/<name>. This is the resource identifier.",
			},
			attrName: schema.StringAttribute{
				Required:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
				Description:   "Lima network name.",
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
			attrMode: schema.StringAttribute{
				Optional:      true,
				PlanModifiers: []planmodifier.String{replaceOnRealChangeString{}},
				Validators:    []validator.String{networkModeValidator{}},
				Description: "Networking mode (`user-v2`, `host`, `shared`, `bridged`). Defaults to `user-v2`. " +
					"`user-v2`, `host`, and `shared` require `gateway`; `bridged` requires `interface` and rejects `gateway`.",
			},
			attrGateway: schema.StringAttribute{
				Optional:      true,
				PlanModifiers: []planmodifier.String{replaceOnRealChangeString{}},
				Description: "Gateway, e.g. `192.168.42.1/24`. Required for `user-v2`, `host`, and `shared` modes; " +
					"rejected for `bridged`.",
			},
			attrInterface: schema.StringAttribute{
				Optional:      true,
				PlanModifiers: []planmodifier.String{replaceOnRealChangeString{}},
				Description:   "Interface for bridged mode. Required for `bridged`; rejected for every other mode.",
			},
			attrNetmask: schema.StringAttribute{
				Computed:    true,
				Description: "Network netmask.",
			},
			attrTimeouts: timeouts.AttributesAll(ctx),
		},
	}
}

// ValidateConfig cross-validates mode/gateway/interface, replicating Lima's
// network create rules (cmd/limactl/network.go): bridged requires interface
// and rejects gateway; every other mode requires gateway and rejects
// interface. Without this, invalid combinations only fail at apply time.
func (r *networkResource) ValidateConfig(
	ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse,
) {
	var model NetworkModel

	diags := req.Config.Get(ctx, &model)
	resp.Diagnostics.Append(diags...)

	if resp.Diagnostics.HasError() {
		return
	}

	validateNetworkModeCombination(&model, &resp.Diagnostics)
}

// validateNetworkModeCombination applies Lima's mode/gateway/interface rules.
// An unset mode means Lima's CLI default (user-v2). Unknown values (e.g.
// derived from other resources) cannot be validated and are skipped.
func validateNetworkModeCombination(model *NetworkModel, diags *diag.Diagnostics) {
	if model.Mode.IsUnknown() || model.Gateway.IsUnknown() || model.Interface.IsUnknown() {
		return
	}

	mode := domain.NetworkModeCreateUserV2
	if !model.Mode.IsNull() {
		mode = domain.NetworkCreateMode(model.Mode.ValueString())
	}

	if mode == domain.NetworkModeCreateBridged {
		if networkAttrSet(model.Gateway) {
			diags.AddAttributeError(path.Root(attrGateway), summaryInvalidNetworkConfig,
				`network mode "bridged" does not support specifying gateway`)
		}

		if !networkAttrSet(model.Interface) {
			diags.AddAttributeError(path.Root(attrInterface), summaryInvalidNetworkConfig,
				`network mode "bridged" requires specifying interface`)
		}

		return
	}

	if !networkAttrSet(model.Gateway) {
		diags.AddAttributeError(path.Root(attrGateway), summaryInvalidNetworkConfig,
			fmt.Sprintf("network mode %q requires specifying gateway", mode))
	}

	if networkAttrSet(model.Interface) {
		diags.AddAttributeError(path.Root(attrInterface), summaryInvalidNetworkConfig,
			fmt.Sprintf("network mode %q does not support specifying interface", mode))
	}
}

// networkAttrSet reports whether a string attribute carries a known,
// non-empty configured value.
func networkAttrSet(value types.String) bool {
	return !value.IsNull() && value.ValueString() != ""
}

// networkModeValidator rejects modes outside the set Lima accepts, so an
// invalid mode fails at plan time instead of reaching
// `limactl network create --mode` at apply. Mirrors diskFormatValidator.
type networkModeValidator struct{}

var _ validator.String = networkModeValidator{}

// Description implements the validator describer.
func (networkModeValidator) Description(context.Context) string {
	return "mode must be `user-v2`, `host`, `shared`, or `bridged`"
}

// MarkdownDescription implements the validator describer.
func (networkModeValidator) MarkdownDescription(context.Context) string {
	return "mode must be `user-v2`, `host`, `shared`, or `bridged`"
}

// ValidateString rejects modes outside the set Lima accepts. Null and
// unknown values pass through: mode is optional and defaults to Lima's CLI
// default (user-v2).
func (networkModeValidator) ValidateString(
	_ context.Context, req validator.StringRequest, resp *validator.StringResponse,
) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}

	mode := domain.NetworkCreateMode(req.ConfigValue.ValueString())

	switch mode {
	case domain.NetworkModeCreateUserV2, domain.NetworkModeCreateHost,
		domain.NetworkModeCreateShared, domain.NetworkModeCreateBridged:
		return
	}

	resp.Diagnostics.AddAttributeError(
		req.Path,
		"Invalid Network Mode",
		fmt.Sprintf("Invalid network mode %q: mode must be %q, %q, %q, or %q.",
			req.ConfigValue.ValueString(),
			domain.NetworkModeCreateUserV2, domain.NetworkModeCreateHost,
			domain.NetworkModeCreateShared, domain.NetworkModeCreateBridged),
	)
}

// Configure receives the provider-configured client.
func (r *networkResource) Configure(
	_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse,
) {
	client := resourceClient(req, resp)
	if client == nil {
		return
	}

	r.client = client
}

// Create creates the network via the lima library.
func (r *networkResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	if !requireConfiguredClient(r.client, &resp.Diagnostics) {
		return
	}

	var model NetworkModel

	diags := req.Plan.Get(ctx, &model)
	resp.Diagnostics.Append(diags...)

	if resp.Diagnostics.HasError() {
		return
	}

	ctx, cancel := applyTimeout(ctx, &resp.Diagnostics, model.Timeouts.Create, r.client.OpTimeout(defaultTimeout))
	defer cancel()

	cfg, err := networkCreateInputFromModel(&model)
	if err != nil {
		resp.Diagnostics.AddError(summaryInvalidNetworkConfig, err.Error())

		return
	}

	services, ok := resolveHostServices(r.client, model.Host, &resp.Diagnostics)
	if !ok {
		return
	}

	err = services.Network.CreateNetwork(ctx, cfg.name, cfg.mode, cfg.gateway, cfg.iface)
	if err != nil {
		sum, detail := serviceError(err, "Unable to Create Network")
		resp.Diagnostics.AddError(sum, detail)

		return
	}

	r.refreshNetwork(ctx, services, &model)
	resp.State.Set(ctx, &model)
}

// Read refreshes the Terraform state from the live network.
func (r *networkResource) Read(ctx context.Context, _ resource.ReadRequest, resp *resource.ReadResponse) {
	if !requireConfiguredClient(r.client, &resp.Diagnostics) {
		return
	}

	var model NetworkModel

	diags := resp.State.Get(ctx, &model)
	resp.Diagnostics.Append(diags...)

	if resp.Diagnostics.HasError() {
		return
	}

	readHostResource(ctx, r.client, resp, &model, model.Timeouts.Read, model.Host, model.Name.ValueString(),
		networkListFrom, domain.ErrNetworkNotFound, "Unable to Read Network", applyNetworkModel)
}

// Update refreshes the live network state. Networks are immutable here: the
// whole resource is replaced on attribute change (see PlanModifiers).
func (r *networkResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	if !requireConfiguredClient(r.client, &resp.Diagnostics) {
		return
	}

	var model NetworkModel

	diags := req.Plan.Get(ctx, &model)
	resp.Diagnostics.Append(diags...)

	if resp.Diagnostics.HasError() {
		return
	}

	ctx, cancel := applyTimeout(ctx, &resp.Diagnostics, model.Timeouts.Update, r.client.OpTimeout(defaultTimeout))
	defer cancel()

	services, ok := resolveHostServices(r.client, model.Host, &resp.Diagnostics)
	if !ok {
		return
	}

	r.refreshNetwork(ctx, services, &model)
	resp.State.Set(ctx, &model)
}

// Delete removes the network from Lima.
func (r *networkResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	if !requireConfiguredClient(r.client, &resp.Diagnostics) {
		return
	}

	var model NetworkModel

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

	deleteHostResource(ctx, model.Name.ValueString(), services.Network.DeleteNetwork,
		domain.ErrNetworkNotFound, "Unable to Delete Network", &resp.Diagnostics)
}

// ImportState sets the ID, host, and name attributes from the import ID.
func (r *networkResource) ImportState(
	ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse,
) {
	importHostQualifiedName(ctx, req, resp)
}

// refreshNetwork re-reads live state and fills the model. Not fatal on failure.
func (r *networkResource) refreshNetwork(ctx context.Context, services HostServices, model *NetworkModel) {
	refreshResource(ctx, model, networkModelName, services.Network.ListNetwork, applyNetworkModel)
}

// networkModelName extracts the network name used for the refresh lookup.
func networkModelName(model *NetworkModel) string { return model.Name.ValueString() }

// applyNetworkModel applies the live network state to the model.
func applyNetworkModel(model *NetworkModel, net domain.Network) { model.ApplyNetwork(net) }

// networkListFrom extracts the network list function from the host's services.
func networkListFrom(services HostServices) func(context.Context, string) (domain.Network, error) {
	return services.Network.ListNetwork
}

// networkCreateInput is the validated create input for a lima_network resource.
type networkCreateInput struct {
	name    string
	mode    domain.NetworkCreateMode
	gateway string
	iface   string
}

// networkCreateInputFromModel validates the Terraform model.
func networkCreateInputFromModel(model *NetworkModel) (networkCreateInput, error) {
	var cfg networkCreateInput

	if model.Name.IsNull() || model.Name.IsUnknown() {
		return cfg, errMissingResourceName
	}

	cfg.name = model.Name.ValueString()

	if !model.Mode.IsNull() && !model.Mode.IsUnknown() {
		cfg.mode = domain.NetworkCreateMode(model.Mode.ValueString())
	}

	if !model.Gateway.IsNull() && !model.Gateway.IsUnknown() {
		cfg.gateway = model.Gateway.ValueString()
	}

	if !model.Interface.IsNull() && !model.Interface.IsUnknown() {
		cfg.iface = model.Interface.ValueString()
	}

	return cfg, nil
}
