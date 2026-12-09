package provider

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/resource"

	"github.com/motim/terraform-provider-lima/internal/domain"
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
	if r.client == nil {
		resp.Diagnostics.AddError("Provider Not Configured", "The Lima provider was not configured.")

		return
	}

	var model InstanceModel

	diags := req.Plan.Get(ctx, &model)
	resp.Diagnostics.Append(diags...)

	if resp.Diagnostics.HasError() {
		return
	}

	name, nameOK := validateInstanceName(model.Name)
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

	err = r.createInstance(ctx, svc, name, cfg)
	if err != nil {
		r.reportCreateError(ctx, svc, &model, name, err, resp)

		return
	}

	degraded, err := r.startIfRunning(ctx, svc, name, model.Running)
	if err != nil {
		r.recoverPartialCreate(ctx, svc, &model, name, err, resp)

		return
	}

	if degraded {
		addDegradedStartWarning(&resp.Diagnostics, name)
	}

	r.execLifecycleOnCreate(ctx, svc, name, model.LifecycleCommand, resp)
	r.refreshInstance(ctx, svc, &model)
	resp.State.Set(ctx, &model)
}

// Read refreshes the Terraform state from the live instance.
func (r *instanceResource) Read(ctx context.Context, _ resource.ReadRequest, resp *resource.ReadResponse) {
	if r.client == nil {
		resp.Diagnostics.AddError("Provider Not Configured", "The Lima provider was not configured.")

		return
	}

	var model InstanceModel

	diags := resp.State.Get(ctx, &model)
	resp.Diagnostics.Append(diags...)

	if resp.Diagnostics.HasError() {
		return
	}

	services, ok := resolveHostServices(r.client, model.Host, &resp.Diagnostics)
	if !ok {
		return
	}

	listHostResource(ctx, resp.State, model.Name.ValueString(), services.Instance.ListInstance,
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
	if r.client == nil {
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

	services, ok := resolveHostServices(r.client, plan.Host, &resp.Diagnostics)
	if !ok {
		return
	}

	svc := services.Instance

	name := plan.Name.ValueString()

	r.applyUpdateChanges(ctx, svc, name, plan, state, resp)

	if resp.Diagnostics.HasError() {
		return
	}

	r.refreshInstance(ctx, svc, &plan)
	resp.State.Set(ctx, &plan)
}

// Delete removes the instance from Lima.
func (r *instanceResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	if r.client == nil {
		resp.Diagnostics.AddError("Provider Not Configured", "The Lima provider was not configured.")

		return
	}

	var model InstanceModel

	diags := req.State.Get(ctx, &model)
	resp.Diagnostics.Append(diags...)

	if resp.Diagnostics.HasError() {
		return
	}

	services, ok := resolveHostServices(r.client, model.Host, &resp.Diagnostics)
	if !ok {
		return
	}

	deleteHostResource(ctx, model.Name.ValueString(), services.Instance.DeleteInstance,
		domain.ErrInstanceNotFound, "Unable to Delete Instance", &resp.Diagnostics)
}

// ImportState sets the ID, host, and name attributes from the import ID.
func (r *instanceResource) ImportState(
	ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse,
) {
	importHostQualifiedName(ctx, req, resp)
}
