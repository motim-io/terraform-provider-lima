package provider_test

import (
	"context"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/motim/terraform-provider-lima/internal/helpers"
	limaProvider "github.com/motim/terraform-provider-lima/internal/provider"
)

// planBoolWithModifiers runs the plan modifiers of a bool schema attribute
// against a crafted request, mirroring the framework's plan cycle: the
// framework plans unconfigured Computed attributes as unknown before the
// modifiers run, and a known config value is planned as-is.
func planBoolWithModifiers(
	t *testing.T, res resource.Resource, name string,
	state tfsdk.State, stateValue, configValue, planValue types.Bool,
) types.Bool {
	t.Helper()

	var schemaResp resource.SchemaResponse
	res.Schema(context.Background(), resource.SchemaRequest{}, &schemaResp)

	boolAttr, ok := schemaResp.Schema.Attributes[name].(schema.BoolAttribute)
	if !ok {
		t.Fatalf("attribute %q is not a bool attribute (%T)", name, schemaResp.Schema.Attributes[name])
	}

	req := planmodifier.BoolRequest{
		Path:        path.Root(name),
		ConfigValue: configValue,
		PlanValue:   planValue,
		State:       state,
		StateValue:  stateValue,
	}

	resp := planmodifier.BoolResponse{PlanValue: planValue}

	for _, modifier := range boolAttr.PlanModifiers {
		modifier.PlanModifyBool(context.Background(), req, &resp)
	}

	return resp.PlanValue
}

// TestProtectedRunningUseStateForUnknown pins the null-config plan behavior:
// with a known prior state and a null config, the plan must keep the prior
// value (known), not degrade to unknown.
func TestProtectedRunningUseStateForUnknown(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[0]()
	state := stateWith(t, res, map[string]any{attrProtected: true, attrRunning: true})

	tests := []struct {
		attr string
	}{
		{attr: attrProtected},
		{attr: attrRunning},
	}

	for _, test := range tests {
		t.Run(test.attr, func(t *testing.T) {
			t.Parallel()

			// Config null: the framework plans unconfigured Computed
			// attributes as unknown before modifiers run.
			planned := planBoolWithModifiers(t, res, test.attr, state,
				types.BoolValue(true), types.BoolNull(), types.BoolUnknown())

			if planned.IsUnknown() {
				t.Fatalf("planned %s = unknown, want known true (prior state)", test.attr)
			}

			if !planned.ValueBool() {
				t.Errorf("planned %s = %v, want true (prior state)", test.attr, planned)
			}
		})
	}
}

// TestProtectedRunningExplicitChange pins that the modifier never masks a real
// change: a known config value reaches the plan unchanged.
func TestProtectedRunningExplicitChange(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[0]()
	state := stateWith(t, res, map[string]any{attrProtected: true, attrRunning: true})

	tests := []struct {
		attr string
	}{
		{attr: attrProtected},
		{attr: attrRunning},
	}

	for _, test := range tests {
		t.Run(test.attr, func(t *testing.T) {
			t.Parallel()

			// Config false is known: the framework plans the config value
			// and modifiers must not overwrite it with the prior state.
			planned := planBoolWithModifiers(t, res, test.attr, state,
				types.BoolValue(true), types.BoolValue(false), types.BoolValue(false))

			if planned.IsUnknown() {
				t.Fatalf("planned %s = unknown, want known false (explicit change)", test.attr)
			}

			if planned.ValueBool() {
				t.Errorf("planned %s = %v, want false (explicit change)", test.attr, planned)
			}
		})
	}
}
