package provider_test

import (
	"context"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/motim/terraform-provider-lima/internal/helpers"
	limaProvider "github.com/motim/terraform-provider-lima/internal/provider"
)

// TestClassifyResourceAttribute pins the mutability classification of real
// resource-schema attributes: one row per concrete attribute type the schemas
// use and per classification rule, so a missed attribute type or a changed
// rule order fails loudly. Rows come from the docs-accuracy plan matrix plus
// one row for every attribute type and modifier variant the provider schemas
// actually carry.
func TestClassifyResourceAttribute(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	schemas := map[string]schema.Schema{
		typeNameDisk:     resourceSchema(t, 1),
		typeNameInstance: resourceSchema(t, 0),
	}

	type spec struct {
		resource  string
		attribute string
		want      limaProvider.Mutability
	}

	cases := []spec{
		// lima_disk: the plan matrix.
		{typeNameDisk, attrName, limaProvider.MutabilityReplace},
		{typeNameDisk, attrHost, limaProvider.MutabilityReplace},
		{typeNameDisk, attrSource, limaProvider.MutabilityReplace},
		{typeNameDisk, attrSize, limaProvider.MutabilityGrowOnly},
		{typeNameDisk, attrFormat, limaProvider.MutabilityReplaceOnChange},
		{typeNameDisk, attrActualFormat, limaProvider.MutabilityComputed},
		// lima_disk: the timeouts block (SingleNestedAttribute from the
		// timeouts package, optional, no plan modifiers).
		{typeNameDisk, "timeouts", limaProvider.MutabilityInPlace},
		// lima_instance: name renames in place (no plan modifiers).
		{typeNameInstance, attrName, limaProvider.MutabilityInPlace},
		// Int64Attribute: optional in place, computed-only otherwise.
		{typeNameInstance, attrCPUs, limaProvider.MutabilityInPlace},
		{typeNameInstance, attrSSHLocalPort, limaProvider.MutabilityComputed},
		// BoolAttribute: optional in place, replace-on-real-change, and a
		// framework modifier (UseStateForUnknown) that means replacement.
		{typeNameInstance, attrMountInotify, limaProvider.MutabilityInPlace},
		{typeNameInstance, "upgrade_packages", limaProvider.MutabilityReplaceOnChange},
		{typeNameInstance, attrProtected, limaProvider.MutabilityReplace},
		// ListAttribute: optional in place, computed-only, replace-on-real-change.
		{typeNameInstance, attrDNS, limaProvider.MutabilityInPlace},
		{typeNameInstance, "errors", limaProvider.MutabilityComputed},
		// MapAttribute: replace-on-real-change and optional in place.
		{typeNameInstance, "env", limaProvider.MutabilityReplaceOnChange},
		{typeNameInstance, attrParam, limaProvider.MutabilityInPlace},
		// ListNestedAttribute: replace-on-real-change and optional in place.
		{typeNameInstance, attrProvision, limaProvider.MutabilityReplaceOnChange},
		{typeNameInstance, attrMounts, limaProvider.MutabilityInPlace},
		// SingleNestedAttribute: replace-on-real-change and optional in place.
		{typeNameInstance, "firmware", limaProvider.MutabilityReplaceOnChange},
		{typeNameInstance, attrSSH, limaProvider.MutabilityInPlace},
		// StringAttribute with a framework modifier that is neither grow-only
		// nor replace-on-real-change: replacement.
		{typeNameInstance, attrMessage, limaProvider.MutabilityReplace},
	}

	for _, testCase := range cases {
		t.Run(testCase.resource+"/"+testCase.attribute, func(t *testing.T) {
			t.Parallel()

			sch, found := schemas[testCase.resource]
			if !found {
				t.Fatalf("no schema built for resource %q", testCase.resource)
			}

			attribute, found := sch.Attributes[testCase.attribute]
			if !found {
				t.Fatalf("%s schema has no attribute %q", testCase.resource, testCase.attribute)
			}

			if got := limaProvider.ClassifyResourceAttribute(attribute); got != testCase.want {
				t.Errorf("ClassifyResourceAttribute(%s.%s) = %q, want %q",
					testCase.resource, testCase.attribute, got, testCase.want)
			}
		})
	}
}

// TestClassifyResourceAttributeUnknownType verifies the documented fallback:
// an attribute type outside the handled set classifies as MutabilityReplace
// instead of panicking. Float64Attribute appears in no provider schema; it
// stands in for any unrecognized attribute type.
func TestClassifyResourceAttributeUnknownType(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	got := limaProvider.ClassifyResourceAttribute(schema.Float64Attribute{Computed: true})

	if got != limaProvider.MutabilityReplace {
		t.Errorf("ClassifyResourceAttribute(Float64Attribute) = %q, want %q",
			got, limaProvider.MutabilityReplace)
	}
}

// TestClassifyResourceAttributeSyntheticTypes covers the attribute types the
// provider schemas do not currently use but the classifier handles (Set and
// Object), including modifier extraction on the Object type.
func TestClassifyResourceAttributeSyntheticTypes(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	type spec struct {
		name string
		attr schema.Attribute
		want limaProvider.Mutability
	}

	cases := []spec{
		{
			"set-optional-in-place",
			schema.SetAttribute{Optional: true, ElementType: types.StringType},
			limaProvider.MutabilityInPlace,
		},
		{
			"object-replace-on-real-change",
			schema.ObjectAttribute{
				Optional:       true,
				AttributeTypes: map[string]attr.Type{"flag": types.BoolType},
				PlanModifiers:  []planmodifier.Object{limaProvider.ReplaceOnRealChangeObject{}},
			},
			limaProvider.MutabilityReplaceOnChange,
		},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			if got := limaProvider.ClassifyResourceAttribute(testCase.attr); got != testCase.want {
				t.Errorf("ClassifyResourceAttribute(%s) = %q, want %q",
					testCase.name, got, testCase.want)
			}
		})
	}
}

// TestClassifyDataSourceAttribute pins the data-source contract: every
// attribute of every data source schema is read-only.
func TestClassifyDataSourceAttribute(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	prov := limaProvider.New(nil, "docgen")

	for _, factory := range prov.DataSources(context.Background()) {
		dataSource := factory()

		var metaResp datasource.MetadataResponse
		dataSource.Metadata(context.Background(),
			datasource.MetadataRequest{ProviderTypeName: providerTypeName}, &metaResp)

		var schemaResp datasource.SchemaResponse
		dataSource.Schema(context.Background(), datasource.SchemaRequest{}, &schemaResp)

		for name := range schemaResp.Schema.Attributes {
			if got := limaProvider.ClassifyDataSourceAttribute(); got != limaProvider.MutabilityReadOnly {
				t.Errorf("%s.%s: ClassifyDataSourceAttribute() = %q, want %q",
					metaResp.TypeName, name, got, limaProvider.MutabilityReadOnly)
			}
		}
	}
}

// TestMutabilityLabels pins the exact docs labels the constants carry; the
// generated docs pages render these strings verbatim.
func TestMutabilityLabels(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	labels := map[limaProvider.Mutability]string{
		limaProvider.MutabilityInPlace:         "Editable in place",
		limaProvider.MutabilityReplace:         "Requires replacement",
		limaProvider.MutabilityReplaceOnChange: "Replaces on real change",
		limaProvider.MutabilityGrowOnly:        "Grow-only (shrinking blocked)",
		limaProvider.MutabilityComputed:        "Computed",
		limaProvider.MutabilityReadOnly:        "Read-only (data source)",
	}

	for mutability, want := range labels {
		if string(mutability) != want {
			t.Errorf("Mutability label = %q, want %q", string(mutability), want)
		}
	}
}

// resourceSchema returns the schema of the resource at the given index of the
// provider's resource list (instance, disk, network, snapshot).
func resourceSchema(t *testing.T, index int) schema.Schema {
	t.Helper()

	res := limaProvider.New(nil, "docgen").Resources(context.Background())[index]()

	var resp resource.SchemaResponse
	res.Schema(context.Background(), resource.SchemaRequest{}, &resp)

	return resp.Schema
}
