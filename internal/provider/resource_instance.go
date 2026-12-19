package provider

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/motim/terraform-provider-lima/internal/domain"
	"github.com/motim/terraform-provider-lima/internal/helpers"
)

// instanceResource implements the lima_instance resource.
type instanceResource struct {
	client *Client
}

// Metadata returns the full resource type name.
func (r *instanceResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_instance"
}

// Configure receives the provider-configured client.
func (r *instanceResource) Configure(
	_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse,
) {
	client := resourceClient(req, resp)
	if client == nil {
		return
	}

	r.client = client
}

// Create creates the instance via the lima library.
func (r *instanceResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	if !requireConfiguredClient(r.client, &resp.Diagnostics) {
		return
	}

	var model InstanceModel

	diags := req.Plan.Get(ctx, &model)
	resp.Diagnostics.Append(diags...)

	if resp.Diagnostics.HasError() {
		return
	}

	ctx, cancel := applyTimeout(ctx, &resp.Diagnostics, model.Timeouts.Create, r.client.OpTimeout(defaultTimeout))
	defer cancel()

	logical, nameOK := validateInstanceName(model.Name)
	if !nameOK {
		resp.Diagnostics.AddError("Missing Instance Name", errMissingResourceName.Error())

		return
	}

	cfg, err := InstanceConfigFromModel(model)
	if err != nil {
		resp.Diagnostics.AddError("Invalid Instance Configuration", err.Error())

		return
	}

	services, ok := resolveHostServices(r.client, model.Host, &resp.Diagnostics)
	if !ok {
		return
	}

	svc := services.Instance

	// The provider applies the name_prefix: the domain services always see the
	// real Lima name, while the state keeps the logical name the user wrote.
	realName := effectiveName(r.client.NamePrefix, logical)

	resolved, err := r.createInstance(ctx, svc, realName, cfg)
	if resolved != nil {
		model.ConfigHash = types.StringValue(resolved.ConfigHash)
	}

	if err != nil {
		r.reportCreateError(ctx, svc, &model, realName, err, resp)

		return
	}

	r.startAfterCreate(ctx, svc, realName, &model, resp)

	if resp.Diagnostics.HasError() {
		return
	}

	r.execLifecycleOnCreate(ctx, svc, realName, model.LifecycleCommand, resp)
	r.refreshInstance(ctx, svc, &model)
	resp.State.Set(ctx, &model)
}

// Read refreshes the Terraform state from the live instance.
func (r *instanceResource) Read(ctx context.Context, _ resource.ReadRequest, resp *resource.ReadResponse) {
	if !requireConfiguredClient(r.client, &resp.Diagnostics) {
		return
	}

	var model InstanceModel

	diags := resp.State.Get(ctx, &model)
	resp.Diagnostics.Append(diags...)

	if resp.Diagnostics.HasError() {
		return
	}

	ctx, cancel, services, ok := beginHostRead(ctx, r.client, model.Host, model.Timeouts.Read, &resp.Diagnostics)
	defer cancel()

	if !ok {
		return
	}

	realName := effectiveName(r.client.NamePrefix, model.Name.ValueString())

	listHostResource(ctx, resp.State, realName, services.Instance.ListInstance,
		domain.ErrInstanceNotFound, "Unable to Read Instance",
		func(live domain.Instance) {
			model.ApplyInstance(live)
			reconcileInstanceLists(ctx, &model, live)
			resp.State.Set(ctx, &model)
		},
		&resp.Diagnostics)
}

// Update applies in-place changes supported by limactl.
func (r *instanceResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	if !requireConfiguredClient(r.client, &resp.Diagnostics) {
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

	ctx, cancel := applyTimeout(ctx, &resp.Diagnostics, plan.Timeouts.Update, r.client.OpTimeout(defaultTimeout))
	defer cancel()

	services, ok := resolveHostServices(r.client, plan.Host, &resp.Diagnostics)
	if !ok {
		return
	}

	svc := services.Instance

	logical := plan.Name.ValueString()

	// config_hash is computed, never configured: carry the previous state
	// value forward so a no-edit update keeps it; a successful edit replaces
	// it with the freshly resolved hash.
	plan.ConfigHash = state.ConfigHash

	// applyRename compares logical names and applies the prefix to the
	// service calls itself.
	r.applyRename(ctx, svc, logical, &plan, state, resp)

	if resp.Diagnostics.HasError() {
		return
	}

	realName := effectiveName(r.client.NamePrefix, logical)

	r.applyUpdateChanges(ctx, svc, realName, &plan, state, resp)

	if resp.Diagnostics.HasError() {
		return
	}

	r.refreshInstance(ctx, svc, &plan)
	resp.State.Set(ctx, &plan)
}

// Delete removes the instance from Lima.
func (r *instanceResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	if !requireConfiguredClient(r.client, &resp.Diagnostics) {
		return
	}

	var model InstanceModel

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

	realName := effectiveName(r.client.NamePrefix, model.Name.ValueString())

	deleteHostResource(ctx, realName, services.Instance.DeleteInstance,
		domain.ErrInstanceNotFound, "Unable to Delete Instance", &resp.Diagnostics)
}

// ImportState sets the ID, host, and name attributes from the import ID and
// records everything Lima reports about the live instance (F19).
func (r *instanceResource) ImportState(
	ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse,
) {
	importHostQualifiedName(ctx, req, resp)

	if resp.Diagnostics.HasError() {
		return
	}

	r.recordObservedInstance(ctx, resp)
}

// recordObservedInstance reads the live instance named in the import state and
// records everything Lima reports (F19), so a configuration matching reality
// plans clean. Desired attributes stay null: the next apply adopts the
// instance instead of replacing it.
func (r *instanceResource) recordObservedInstance(
	ctx context.Context, resp *resource.ImportStateResponse,
) {
	var model InstanceModel

	diags := resp.State.Get(ctx, &model)
	resp.Diagnostics.Append(diags...)

	if resp.Diagnostics.HasError() {
		// coverage: the framework always builds the import state from the
		// resource schema, so decoding it into the model cannot fail; this
		// guard is defensive, as in Read.
		return
	}

	services, ok := resolveHostServices(r.client, model.Host, &resp.Diagnostics)
	if !ok {
		return
	}

	// The import ID is the real Lima name (prefix included): look it up
	// directly, then record the logical name with the prefix stripped so the
	// import round-trips back to the same instance.
	realName := model.Name.ValueString()

	live, err := services.Instance.ListInstance(ctx, realName)
	if err != nil {
		reportInstanceReadError(err, &resp.Diagnostics)

		return
	}

	model.Name = types.StringValue(logicalName(r.client.NamePrefix, realName))
	model.ApplyInstance(live)
	model.CPUs = types.Int64Value(int64(live.CPUs))
	model.Memory = types.StringValue(helpers.FormatSize(live.Memory))
	model.Disk = types.StringValue(helpers.FormatSize(live.Disk))
	model.VMType = types.StringValue(string(live.Type))
	model.Arch = types.StringValue(string(live.Arch))

	resp.State.Set(ctx, &model)
}
