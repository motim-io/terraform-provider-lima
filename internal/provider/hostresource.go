package provider

import (
	"context"
	"errors"
	"time"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// requireConfiguredClient guards every CRUD and data-source entry point: a nil
// client means the provider was not configured. It reports the error
// diagnostic and returns false so callers can return early.
func requireConfiguredClient(client *Client, diags *diag.Diagnostics) bool {
	if client == nil {
		diags.AddError("Provider Not Configured", "The Lima provider was not configured.")

		return false
	}

	return true
}

// importHostQualifiedName splits a host-qualified import ID <host>/<name>,
// passes the ID through to state, and sets the host and name attributes. An
// invalid import ID becomes an error diagnostic.
func importHostQualifiedName(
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

// refreshResource re-reads the live resource by name and applies it to the
// model. Not fatal on failure: the model already holds good config values, and
// the next refresh fills the rest. The nil guard is defensive: callers always
// pass a non-nil model.
func refreshResource[M any, L any](
	ctx context.Context,
	model *M,
	nameOf func(*M) string,
	list func(context.Context, string) (L, error),
	apply func(*M, L),
) {
	if model == nil {
		// coverage: callers always pass a non-nil model; this guard is
		// defensive against a nil argument that cannot reach this function.
		return
	}

	live, err := list(ctx, nameOf(model))
	if err != nil {
		return
	}

	apply(model, live)
}

// resolveHostServices returns the services for a resource model's host
// attribute. Unknown hosts produce an Invalid Host error diagnostic and ok is
// false.
func resolveHostServices(client *Client, host types.String, diags *diag.Diagnostics) (HostServices, bool) {
	return resolveHostServicesFor(client, host, diags, true)
}

// resolveDataSourceHostServices returns the services for a data source's host
// attribute. A data source has no state, so the unknown-host remedy omits the
// terraform state rm hint that resolveHostServices appends for resources.
func resolveDataSourceHostServices(client *Client, host types.String, diags *diag.Diagnostics) (HostServices, bool) {
	return resolveHostServicesFor(client, host, diags, false)
}

// resolveHostServicesFor resolves the host's services, reporting failure as
// an Invalid Host diagnostic on diags and returning ok=false. inState marks
// callers that may still reference the host from state (resources); the
// remedy then also offers terraform state rm. Data sources pass false.
func resolveHostServicesFor(
	client *Client, host types.String, diags *diag.Diagnostics, inState bool,
) (HostServices, bool) {
	services, err := client.ForHost(hostFromModel(host))
	if err != nil {
		diags.AddError("Invalid Host", unknownHostRemedy(err, inState))

		return HostServices{Host: nil, Instance: nil, Disk: nil, Network: nil, Snapshot: nil}, false
	}

	return services, true
}

// beginHostRead prepares a Read operation: it applies the resource's read
// timeout to ctx and resolves the host's services. The returned cancel func
// is always valid and must be deferred, even when ok is false. A failed host
// resolution reports an Invalid Host diagnostic and returns ok=false.
func beginHostRead(
	ctx context.Context, client *Client, host types.String,
	resolve func(context.Context, time.Duration) (time.Duration, diag.Diagnostics),
	diags *diag.Diagnostics,
) (context.Context, context.CancelFunc, HostServices, bool) {
	ctx, cancel := applyTimeout(ctx, diags, resolve, client.OpTimeout(defaultTimeout))

	services, ok := resolveHostServices(client, host, diags)

	return ctx, cancel, services, ok
}

// readHostResource applies the resource's read timeout, resolves the host's
// services, and refreshes state from the named live resource. A not-found live
// resource removes it from state; other errors become diagnostics (see
// listHostResource). The caller decodes state into model first, so host,
// resolve, and name are available here.
func readHostResource[M any, L any](
	ctx context.Context,
	client *Client,
	resp *resource.ReadResponse,
	model *M,
	resolve func(context.Context, time.Duration) (time.Duration, diag.Diagnostics),
	host types.String,
	name string,
	listOf func(HostServices) func(context.Context, string) (L, error),
	notFound error,
	summary string,
	apply func(*M, L),
) {
	ctx, cancel, services, ok := beginHostRead(ctx, client, host, resolve, &resp.Diagnostics)
	defer cancel()

	if !ok {
		return
	}

	listHostResource(ctx, resp.State, name, listOf(services), notFound, summary,
		func(live L) {
			apply(model, live)
			resp.State.Set(ctx, model)
		},
		&resp.Diagnostics)
}

// unknownHostRemedy extends an unknown-host error with actionable remedies:
// the host was never declared or was removed from the provider hosts
// configuration. inState marks resource diagnostics, where state may still
// reference the host, so terraform state rm is offered as an alternative.
// Data sources have no state and pass false.
func unknownHostRemedy(err error, inState bool) string {
	msg := err.Error() + ". Re-add the host to the provider hosts configuration"
	if inState {
		msg += ", or remove the resource from state with terraform state rm"
	}

	return msg
}

// listHostResource fetches the named live resource and hands it to onFound,
// which applies the live values and writes state. A not-found error removes
// the resource from state (it is gone); other errors become an error
// diagnostic.
func listHostResource[L any](
	ctx context.Context,
	state tfsdk.State,
	name string,
	list func(context.Context, string) (L, error),
	notFound error,
	summary string,
	onFound func(L),
	diags *diag.Diagnostics,
) {
	live, err := list(ctx, name)
	if err == nil {
		onFound(live)

		return
	}

	if errors.Is(err, notFound) {
		state.RemoveResource(ctx)

		return
	}

	sum, detail := serviceError(err, summary)
	diags.AddError(sum, detail)
}

// deleteHostResource removes the named live resource. A not-found error is
// success (already gone); other errors become an error diagnostic.
func deleteHostResource(
	ctx context.Context,
	name string,
	remove func(context.Context, string) error,
	notFound error,
	summary string,
	diags *diag.Diagnostics,
) {
	err := remove(ctx, name)
	if err == nil {
		return
	}

	if errors.Is(err, notFound) {
		// Already gone; nothing to remove.
		return
	}

	sum, detail := serviceError(err, summary)
	diags.AddError(sum, detail)
}
