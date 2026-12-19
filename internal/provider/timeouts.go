package provider

import (
	"context"
	"time"

	"github.com/hashicorp/terraform-plugin-framework/diag"
)

// applyTimeout resolves an operation timeout from the resource timeouts block
// and returns a context carrying its deadline plus its cancel func. The
// fallback is the provider default_timeout when set, else the built-in
// per-operation default (the caller passes Client.OpTimeout(...)). A
// non-positive resolved timeout (e.g. "0s") falls back to the fallback rather
// than expiring the context immediately. Resolution diagnostics are appended
// to diags; the operation still proceeds so a malformed value fails the apply
// instead of silently using the wrong deadline.
func applyTimeout(
	ctx context.Context, diags *diag.Diagnostics,
	resolve func(context.Context, time.Duration) (time.Duration, diag.Diagnostics),
	fallback time.Duration,
) (context.Context, context.CancelFunc) {
	timeout, ddiags := resolve(ctx, fallback)
	diags.Append(ddiags...)

	if timeout <= 0 {
		timeout = fallback
	}

	return context.WithTimeout(ctx, timeout)
}
