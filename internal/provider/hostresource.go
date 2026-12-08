package provider

import (
	"context"
	"errors"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// resolveHostServices returns the services for the model's host attribute.
// Unknown hosts produce an Invalid Host error diagnostic and ok is false.
func resolveHostServices(client *Client, host types.String, diags *diag.Diagnostics) (HostServices, bool) {
	services, err := client.ForHost(hostFromModel(host))
	if err != nil {
		diags.AddError("Invalid Host", unknownHostRemedy(err, true))

		return HostServices{Host: nil, Instance: nil, Disk: nil, Network: nil, Snapshot: nil}, false
	}

	return services, true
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
