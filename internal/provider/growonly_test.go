package provider_test

import (
	"context"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/motim/terraform-provider-lima/internal/helpers"
	limaProvider "github.com/motim/terraform-provider-lima/internal/provider"
)

// growOnlyRequest builds a plan-modifier request for the size attribute.
func growOnlyRequest(state, plan types.String) planmodifier.StringRequest {
	return planmodifier.StringRequest{
		StateValue: state,
		PlanValue:  plan,
		Path:       path.Root("size"),
	}
}

// Size values used across the grow-only modifier tests.
const (
	testSizeSmall = "20GiB"
	testSizeLarge = "50GiB"
)

func TestGrowOnlySizeShrink(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	resp := &planmodifier.StringResponse{}
	limaProvider.GrowOnlySize{}.PlanModifyString(context.Background(),
		growOnlyRequest(types.StringValue(testSizeLarge), types.StringValue(testSizeSmall)), resp)

	if !resp.Diagnostics.HasError() {
		t.Fatal("PlanModifyString() expected error diagnostic for shrink, got none")
	}

	diag := resp.Diagnostics.Errors()[0]

	if diag.Summary() != "Size Cannot Shrink" {
		t.Errorf("summary = %q, want %q", diag.Summary(), "Size Cannot Shrink")
	}

	for _, fragment := range []string{testSizeLarge, testSizeSmall, "shrink"} {
		if !strings.Contains(diag.Detail(), fragment) {
			t.Errorf("detail = %q, want it to contain %q", diag.Detail(), fragment)
		}
	}
}

func TestGrowOnlySizeGrowAndEqual(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	for _, sizes := range [][2]string{
		{testSizeSmall, testSizeLarge},
		{testSizeLarge, testSizeLarge},
		{testSizeLarge, "51200MiB"}, // Equal to 50GiB via a different unit.
	} {
		resp := &planmodifier.StringResponse{}
		limaProvider.GrowOnlySize{}.PlanModifyString(context.Background(),
			growOnlyRequest(types.StringValue(sizes[0]), types.StringValue(sizes[1])), resp)

		if resp.Diagnostics.HasError() {
			t.Errorf("PlanModifyString(%s -> %s) unexpected diagnostics: %v",
				sizes[0], sizes[1], resp.Diagnostics)
		}
	}
}

func TestGrowOnlySizeSkips(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	cases := []struct {
		name       string
		state, new types.String
	}{
		{"state null (create)", types.StringNull(), types.StringValue(testSizeSmall)},
		{"plan null (destroy)", types.StringValue(testSizeLarge), types.StringNull()},
		{"state unknown", types.StringUnknown(), types.StringValue(testSizeSmall)},
		{"plan unknown", types.StringValue(testSizeLarge), types.StringUnknown()},
		{"malformed state size", types.StringValue("big"), types.StringValue(testSizeSmall)},
		{"malformed plan size", types.StringValue(testSizeLarge), types.StringValue("big")},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			resp := &planmodifier.StringResponse{}
			limaProvider.GrowOnlySize{}.PlanModifyString(context.Background(),
				growOnlyRequest(testCase.state, testCase.new), resp)

			if resp.Diagnostics.HasError() {
				t.Errorf("PlanModifyString() unexpected diagnostics: %v", resp.Diagnostics)
			}
		})
	}
}

func TestGrowOnlySizeDescription(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	mod := limaProvider.GrowOnlySize{}

	for name, desc := range map[string]string{
		"Description":         mod.Description(context.Background()),
		"MarkdownDescription": mod.MarkdownDescription(context.Background()),
	} {
		if desc == "" {
			t.Errorf("%s is empty", name)
		}

		if strings.HasSuffix(desc, ".") {
			t.Errorf("%s = %q, want no trailing period", name, desc)
		}
	}
}
