package provider_test

import (
	"context"
	"testing"
	"time"

	"github.com/hashicorp/terraform-plugin-framework-timeouts/resource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/motim/terraform-provider-lima/internal/helpers"
	limaProvider "github.com/motim/terraform-provider-lima/internal/provider"
)

// Timeouts block operation attribute names (keys of a resource timeouts block
// and of a timeouts.Value).
const (
	timeoutOpCreate = "create"
	timeoutOpRead   = "read"
	timeoutOpUpdate = "update"
	timeoutOpDelete = "delete"
)

// clientWithDefault builds a client whose DefaultTimeout is d. Local and
// Remotes are irrelevant to timeout resolution but required for a complete
// literal.
func clientWithDefault(d time.Duration) *limaProvider.Client {
	return &limaProvider.Client{
		DefaultTimeout: d,
		NamePrefix:     "",
		Local:          limaProvider.HostServices{Host: nil, Instance: nil, Disk: nil, Network: nil, Snapshot: nil},
		Remotes:        map[string]limaProvider.HostServices{},
	}
}

// timeoutsValue builds a timeouts.Value whose named operation attributes hold
// the given duration strings; operations absent from values are null.
func timeoutsValue(t *testing.T, values map[string]string) timeouts.Value {
	t.Helper()

	attrTypes := map[string]attr.Type{
		timeoutOpCreate: types.StringType,
		timeoutOpRead:   types.StringType,
		timeoutOpUpdate: types.StringType,
		timeoutOpDelete: types.StringType,
	}

	attrs := make(map[string]attr.Value, len(attrTypes))
	for name := range attrTypes {
		if duration, ok := values[name]; ok {
			attrs[name] = types.StringValue(duration)
		} else {
			attrs[name] = types.StringNull()
		}
	}

	obj, diags := types.ObjectValue(attrTypes, attrs)
	if diags.HasError() {
		t.Fatalf("types.ObjectValue() diagnostics: %v", diags.Errors())
	}

	return timeouts.Value{Object: obj}
}

// applyTimeoutDuration resolves a timeout via ApplyTimeout and returns the
// effective duration derived from the context deadline.
func applyTimeoutDuration(
	t *testing.T,
	resolve func(context.Context, time.Duration) (time.Duration, diag.Diagnostics),
	fallback time.Duration,
) time.Duration {
	t.Helper()

	var diags diag.Diagnostics

	start := time.Now()
	ctx, cancel := limaProvider.ApplyTimeout(context.Background(), &diags, resolve, fallback)

	defer cancel()

	if diags.HasError() {
		t.Fatalf("ApplyTimeout() diagnostics: %v", diags.Errors())
	}

	deadline, ok := ctx.Deadline()
	if !ok {
		t.Fatal("ApplyTimeout() context has no deadline")
	}

	return deadline.Sub(start)
}

// assertTimeoutNear checks got is within one second of want, absorbing the
// sub-second drift between capturing start and the deadline being set.
func assertTimeoutNear(t *testing.T, got, want time.Duration) {
	t.Helper()

	if diff := got - want; diff < -time.Second || diff > time.Second {
		t.Errorf("resolved timeout = %v, want %v", got, want)
	}
}

func TestApplyTimeout(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	t.Run("resolve value wins over fallback", func(t *testing.T) {
		t.Parallel()

		resolve := func(_ context.Context, _ time.Duration) (time.Duration, diag.Diagnostics) {
			return 45 * time.Minute, nil
		}

		assertTimeoutNear(t, applyTimeoutDuration(t, resolve, 20*time.Minute), 45*time.Minute)
	})

	t.Run("fallback used when resolve returns it", func(t *testing.T) {
		t.Parallel()

		resolve := func(_ context.Context, fallback time.Duration) (time.Duration, diag.Diagnostics) {
			return fallback, nil
		}

		assertTimeoutNear(t, applyTimeoutDuration(t, resolve, 20*time.Minute), 20*time.Minute)
	})

	t.Run("non-positive resolve falls back", func(t *testing.T) {
		t.Parallel()

		resolve := func(_ context.Context, _ time.Duration) (time.Duration, diag.Diagnostics) {
			return 0, nil
		}

		assertTimeoutNear(t, applyTimeoutDuration(t, resolve, 20*time.Minute), 20*time.Minute)
	})

	t.Run("resolve diagnostics are appended", func(t *testing.T) {
		t.Parallel()

		resolve := func(_ context.Context, _ time.Duration) (time.Duration, diag.Diagnostics) {
			return 0, diag.Diagnostics{diag.NewErrorDiagnostic("bad", "boom")}
		}

		var diags diag.Diagnostics

		_, cancel := limaProvider.ApplyTimeout(context.Background(), &diags, resolve, 20*time.Minute)

		defer cancel()

		if !diags.HasError() {
			t.Error("expected error diagnostic to be appended")
		}
	})
}

func TestOpTimeout(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	t.Run("provider default wins when set", func(t *testing.T) {
		t.Parallel()

		if got := clientWithDefault(30 * time.Minute).OpTimeout(20 * time.Minute); got != 30*time.Minute {
			t.Errorf("OpTimeout() = %v, want %v", got, 30*time.Minute)
		}
	})

	t.Run("built-in used when provider default unset", func(t *testing.T) {
		t.Parallel()

		if got := clientWithDefault(0).OpTimeout(20 * time.Minute); got != 20*time.Minute {
			t.Errorf("OpTimeout() = %v, want %v", got, 20*time.Minute)
		}
	})

	t.Run("nil client uses built-in", func(t *testing.T) {
		t.Parallel()

		var client *limaProvider.Client

		if got := client.OpTimeout(20 * time.Minute); got != 20*time.Minute {
			t.Errorf("OpTimeout() = %v, want %v", got, 20*time.Minute)
		}
	})
}

func TestResolveDefaultTimeout(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	t.Run("valid duration", func(t *testing.T) {
		t.Parallel()

		got, err := limaProvider.ResolveDefaultTimeout(types.StringValue("30m"))
		if err != nil || got != 30*time.Minute {
			t.Errorf("ResolveDefaultTimeout() = %v, %v; want 30m, nil", got, err)
		}
	})

	t.Run("null yields zero", func(t *testing.T) {
		t.Parallel()

		got, err := limaProvider.ResolveDefaultTimeout(types.StringNull())
		if err != nil || got != 0 {
			t.Errorf("ResolveDefaultTimeout(null) = %v, %v; want 0, nil", got, err)
		}
	})

	t.Run("empty yields zero", func(t *testing.T) {
		t.Parallel()

		got, err := limaProvider.ResolveDefaultTimeout(types.StringValue(""))
		if err != nil || got != 0 {
			t.Errorf("ResolveDefaultTimeout(empty) = %v, %v; want 0, nil", got, err)
		}
	})

	t.Run("invalid errors", func(t *testing.T) {
		t.Parallel()

		_, err := limaProvider.ResolveDefaultTimeout(types.StringValue("not-a-duration"))
		if err == nil {
			t.Error("expected error for invalid duration")
		}
	})

	t.Run("negative errors", func(t *testing.T) {
		t.Parallel()

		_, err := limaProvider.ResolveDefaultTimeout(types.StringValue("-5m"))
		if err == nil {
			t.Error("expected error for negative duration")
		}
	})
}

// TestResourceTimeouts verifies the timeout precedence chain: a resource
// timeouts block wins over the provider default_timeout, which wins over the
// built-in default. Each operation resolves from its own block attribute.
func TestResourceTimeouts(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	const builtIn = 20 * time.Minute

	t.Run("block attributes resolve per operation", func(t *testing.T) {
		t.Parallel()

		block := timeoutsValue(t, map[string]string{
			timeoutOpCreate: "45m", timeoutOpRead: "10m", timeoutOpUpdate: "15m", timeoutOpDelete: "25m",
		})

		cases := []struct {
			op      string
			resolve func(context.Context, time.Duration) (time.Duration, diag.Diagnostics)
			want    time.Duration
		}{
			{timeoutOpCreate, block.Create, 45 * time.Minute},
			{timeoutOpRead, block.Read, 10 * time.Minute},
			{timeoutOpUpdate, block.Update, 15 * time.Minute},
			{timeoutOpDelete, block.Delete, 25 * time.Minute},
		}

		for _, tc := range cases {
			t.Run(tc.op, func(t *testing.T) {
				t.Parallel()

				assertTimeoutNear(t, applyTimeoutDuration(t, tc.resolve, builtIn), tc.want)
			})
		}
	})

	t.Run("precedence resource over provider over built-in", func(t *testing.T) {
		t.Parallel()

		blockSet := timeoutsValue(t, map[string]string{timeoutOpCreate: "45m"})
		blockUnset := timeoutsValue(t, nil)

		providerDefault := clientWithDefault(30 * time.Minute).OpTimeout(builtIn)
		noProviderDefault := clientWithDefault(0).OpTimeout(builtIn)

		// Resource block set beats the provider default (30m) and built-in.
		assertTimeoutNear(t, applyTimeoutDuration(t, blockSet.Create, providerDefault), 45*time.Minute)

		// Block unset: the provider default (30m) applies.
		assertTimeoutNear(t, applyTimeoutDuration(t, blockUnset.Create, providerDefault), 30*time.Minute)

		// Block unset and no provider default: the built-in (20m) applies.
		assertTimeoutNear(t, applyTimeoutDuration(t, blockUnset.Create, noProviderDefault), 20*time.Minute)
	})
}
