package provider_test

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/motim/terraform-provider-lima/internal/helpers"
	limaProvider "github.com/motim/terraform-provider-lima/internal/provider"
)

// assertAttrTypesEqual compares two attr.Type maps by attribute name using
// attr.Type.Equal (ObjectType holds a map, so == is not usable).
func assertAttrTypesEqual(t *testing.T, got, want map[string]attr.Type) {
	t.Helper()

	if len(got) != len(want) {
		t.Fatalf("attr types length = %d, want %d", len(got), len(want))
	}

	for name, wantType := range want {
		gotType, ok := got[name]
		if !ok {
			t.Errorf("attr type %q missing", name)

			continue
		}

		if !gotType.Equal(wantType) {
			t.Errorf("attr type %q = %v, want %v", name, gotType, wantType)
		}
	}
}

// TestAttrTypesMatchAttributes asserts the encode-side attr types derived in
// model_encode.go describe the same schema as the nested schema functions in
// resource_instance_schema.go. The expected maps pin the derivation output
// independently of both sides, so a schema change that alters the derived
// types fails here until the expectation is consciously updated.
func TestAttrTypesMatchAttributes(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	t.Run("mount", func(t *testing.T) {
		t.Parallel()

		assertAttrTypesEqual(t, limaProvider.MountAttrTypes(), mountType())
	})

	t.Run("sshfs", func(t *testing.T) {
		t.Parallel()

		assertAttrTypesEqual(t, limaProvider.SSHFSAttrTypes(), objectAttrTypes(t, mountType(), attrSshfs))
	})

	t.Run("ninep", func(t *testing.T) {
		t.Parallel()

		assertAttrTypesEqual(t, limaProvider.NinePAttrTypes(), objectAttrTypes(t, mountType(), attrNineP))
	})

	t.Run("virtiofs", func(t *testing.T) {
		t.Parallel()

		assertAttrTypesEqual(t, limaProvider.VirtiofsAttrTypes(), objectAttrTypes(t, mountType(), attrVirtiofs))
	})

	t.Run("port_forward", func(t *testing.T) {
		t.Parallel()

		assertAttrTypesEqual(t, limaProvider.PortForwardAttrTypes(), portForwardType())
	})

	t.Run("additional_disk", func(t *testing.T) {
		t.Parallel()

		assertAttrTypesEqual(t, limaProvider.AdditionalDiskAttrTypes(), additionalDiskType())
	})
}

// attrTypeCase is one case of the attr-type derivation tables: a single
// schema attribute and the attr.Type the derivation must produce for it.
type attrTypeCase struct {
	name      string
	attribute schema.Attribute
	want      attr.Type
	wantOK    bool
}

// runAttrTypeCases derives each case's attribute through the exported
// derivation entry point and checks the produced type.
func runAttrTypeCases(t *testing.T, tests []attrTypeCase) {
	t.Helper()

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			got, deriveOK := limaProvider.AttrTypesFromSchemaAttributes(map[string]schema.Attribute{
				"alpha": testCase.attribute,
			})
			if deriveOK != testCase.wantOK {
				t.Fatalf("ok = %v, want %v", deriveOK, testCase.wantOK)
			}

			if !deriveOK {
				if got != nil {
					t.Errorf("attr types = %v, want nil", got)
				}

				return
			}

			gotType, hasKey := got["alpha"]
			if !hasKey {
				t.Fatal("derived attr type missing")
			}

			if !gotType.Equal(testCase.want) {
				t.Errorf("attr type = %v, want %v", gotType, testCase.want)
			}
		})
	}
}

// TestAttrTypeOfSchemaAttribute covers the primitive and list/map kinds the
// derivation supports.
func TestAttrTypeOfSchemaAttribute(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	runAttrTypeCases(t, []attrTypeCase{
		{
			name:      "string attribute",
			attribute: schema.StringAttribute{},
			want:      types.StringType,
			wantOK:    true,
		},
		{
			name:      "bool attribute",
			attribute: schema.BoolAttribute{},
			want:      types.BoolType,
			wantOK:    true,
		},
		{
			name:      "int64 attribute",
			attribute: schema.Int64Attribute{},
			want:      types.Int64Type,
			wantOK:    true,
		},
		{
			name:      "list attribute",
			attribute: schema.ListAttribute{ElementType: types.StringType},
			want:      types.ListType{ElemType: types.StringType},
			wantOK:    true,
		},
		{
			name:      "map attribute",
			attribute: schema.MapAttribute{ElementType: types.StringType},
			want:      types.MapType{ElemType: types.StringType},
			wantOK:    true,
		},
	})
}

// TestAttrTypeOfSchemaAttributeNested covers the nested object kinds,
// including a nested child the derivation does not support.
func TestAttrTypeOfSchemaAttributeNested(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	runAttrTypeCases(t, []attrTypeCase{
		{
			name: "single nested attribute",
			attribute: schema.SingleNestedAttribute{
				Attributes: map[string]schema.Attribute{
					"beta": schema.StringAttribute{},
				},
			},
			want: types.ObjectType{AttrTypes: map[string]attr.Type{
				"beta": types.StringType,
			}},
			wantOK: true,
		},
		{
			name: "list nested attribute",
			attribute: schema.ListNestedAttribute{
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"gamma": schema.Int64Attribute{},
					},
				},
			},
			want: types.ObjectType{AttrTypes: map[string]attr.Type{
				"gamma": types.Int64Type,
			}},
			wantOK: true,
		},
		{
			name: "single nested with unsupported child",
			attribute: schema.SingleNestedAttribute{
				Attributes: map[string]schema.Attribute{
					"delta": schema.NumberAttribute{},
				},
			},
			want:   nil,
			wantOK: false,
		},
		{
			name: "list nested with unsupported child",
			attribute: schema.ListNestedAttribute{
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"epsilon": schema.NumberAttribute{},
					},
				},
			},
			want:   nil,
			wantOK: false,
		},
	})
}

// TestAttrTypeOfSchemaAttributeUnsupported covers the top-level failure path.
func TestAttrTypeOfSchemaAttributeUnsupported(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	runAttrTypeCases(t, []attrTypeCase{
		{
			name:      "unsupported attribute kind",
			attribute: schema.NumberAttribute{},
			want:      nil,
			wantOK:    false,
		},
	})
}

// TestAttrTypesFromSchemaAttributes covers the map-level derivation: empty
// input, multiple attributes, and failure propagation from a single
// unsupported attribute.
func TestAttrTypesFromSchemaAttributes(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	t.Run("empty map", func(t *testing.T) {
		t.Parallel()

		got, ok := limaProvider.AttrTypesFromSchemaAttributes(map[string]schema.Attribute{})
		if !ok {
			t.Fatal("ok = false, want true")
		}

		if len(got) != 0 {
			t.Errorf("attr types = %v, want empty", got)
		}
	})

	t.Run("multiple attributes", func(t *testing.T) {
		t.Parallel()

		got, ok := limaProvider.AttrTypesFromSchemaAttributes(map[string]schema.Attribute{
			"zeta":  schema.BoolAttribute{},
			"eta":   schema.Int64Attribute{},
			"theta": schema.StringAttribute{},
		})
		if !ok {
			t.Fatal("ok = false, want true")
		}

		assertAttrTypesEqual(t, got, map[string]attr.Type{
			"zeta":  types.BoolType,
			"eta":   types.Int64Type,
			"theta": types.StringType,
		})
	})

	t.Run("unsupported attribute fails the whole map", func(t *testing.T) {
		t.Parallel()

		got, ok := limaProvider.AttrTypesFromSchemaAttributes(map[string]schema.Attribute{
			"iota":  schema.BoolAttribute{},
			"kappa": schema.NumberAttribute{},
		})
		if ok {
			t.Fatal("ok = true, want false")
		}

		if got != nil {
			t.Errorf("attr types = %v, want nil", got)
		}
	})
}
