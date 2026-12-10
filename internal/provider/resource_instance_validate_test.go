package provider_test

import (
	"context"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"

	"github.com/motim/terraform-provider-lima/internal/helpers"
	limaProvider "github.com/motim/terraform-provider-lima/internal/provider"
)

// validateInstanceConfigWith runs the instance resource's ValidateConfig with
// the given config value and returns the response.
func validateInstanceConfigWith(
	t *testing.T, res resource.Resource, config tfsdk.Config,
) *resource.ValidateConfigResponse {
	t.Helper()

	withValidate, ok := res.(resource.ResourceWithValidateConfig)
	if !ok {
		t.Fatalf("resource %T does not implement ResourceWithValidateConfig", res)
	}

	resp := &resource.ValidateConfigResponse{}
	withValidate.ValidateConfig(context.Background(), resource.ValidateConfigRequest{Config: config}, resp)

	return resp
}

// validateInstanceConfig runs the instance resource's ValidateConfig against
// attrs and returns the response.
func validateInstanceConfig(
	t *testing.T, res resource.Resource, attrs map[string]any,
) *resource.ValidateConfigResponse {
	t.Helper()

	var schemaResp resource.SchemaResponse
	res.Schema(context.Background(), resource.SchemaRequest{}, &schemaResp)

	config := tfsdk.Config{Schema: schemaResp.Schema, Raw: planValue(t, res, attrs)}

	return validateInstanceConfigWith(t, res, config)
}

// assertInstanceValidateConfig runs ValidateConfig against attrs and asserts
// the expected outcome: wantErr false means no error is expected; otherwise an
// error diagnostic on wantErrPath is required.
func assertInstanceValidateConfig(
	t *testing.T, res resource.Resource, attrs map[string]any, wantErr bool, wantErrPath path.Path,
) {
	t.Helper()

	resp := validateInstanceConfig(t, res, attrs)

	if !wantErr {
		if resp.Diagnostics.HasError() {
			t.Errorf("ValidateConfig() unexpected diagnostics: %v", resp.Diagnostics)
		}

		return
	}

	found := false

	for _, item := range resp.Diagnostics {
		withPath, ok := item.(diag.DiagnosticWithPath)
		if !ok {
			continue
		}

		if item.Severity() == diag.SeverityError && withPath.Path().Equal(wantErrPath) {
			found = true
		}
	}

	if !found {
		t.Errorf("ValidateConfig() diagnostics = %v, want an error on path %s",
			resp.Diagnostics, wantErrPath)
	}
}

// int64Attr extracts an int64 schema attribute carrying exactly one
// plan-time validator, failing the test if the attribute or validator is
// absent.
func int64Attr(t *testing.T, attrs map[string]schema.Attribute, name string) schema.Int64Attribute {
	t.Helper()

	attr, ok := attrs[name].(schema.Int64Attribute)
	if !ok || len(attr.Validators) != 1 {
		t.Fatalf("attribute %q is %T with %d validators, want schema.Int64Attribute with 1",
			name, attrs[name], len(attr.Validators))
	}

	return attr
}

// nestedListAttrFrom extracts a list nested attribute by name, failing the
// test if it is absent or of another type.
func nestedListAttrFrom(t *testing.T, attrs map[string]schema.Attribute, name string) schema.ListNestedAttribute {
	t.Helper()

	attr, ok := attrs[name].(schema.ListNestedAttribute)
	if !ok {
		t.Fatalf("attribute %q is %T, want schema.ListNestedAttribute", name, attrs[name])
	}

	return attr
}

// networksCase describes one networks name/socket exclusivity scenario.
// wantErr false means the configuration is valid; otherwise an error
// diagnostic on wantErrPath is required.
type networksCase struct {
	name        string
	networks    []any
	wantErr     bool
	wantErrPath path.Path
}

// TestNetworksExclusivity pins the F09 cross-validation: each networks entry
// carries exactly one of name/socket. A socket-only entry (the mode the
// attribute description implies) must be accepted; entries setting both or
// neither must fail at plan time instead of producing an invalid Lima
// network block at apply.
func TestNetworksExclusivity(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[0]()

	firstEntry := path.Root(attrNetworks).AtListIndex(0)

	testCases := []networksCase{
		{
			name:        "name only",
			networks:    []any{map[string]any{attrName: netName}},
			wantErr:     false,
			wantErrPath: path.Path{},
		},
		{
			name:        "socket only",
			networks:    []any{map[string]any{attrSocket: qemuSocket}},
			wantErr:     false,
			wantErrPath: path.Path{},
		},
		{
			name: "both rejected",
			networks: []any{map[string]any{
				attrName:   netName,
				attrSocket: qemuSocket,
			}},
			wantErr:     true,
			wantErrPath: firstEntry.AtName(attrSocket),
		},
		{
			name:        "neither rejected",
			networks:    []any{map[string]any{}},
			wantErr:     true,
			wantErrPath: firstEntry.AtName(attrName),
		},
		{
			name:        "null element skipped",
			networks:    []any{nil},
			wantErr:     false,
			wantErrPath: path.Path{},
		},
		{
			name: "second entry validated",
			networks: []any{
				map[string]any{attrName: netName},
				map[string]any{attrName: "net-2", attrSocket: qemuSocket},
			},
			wantErr:     true,
			wantErrPath: path.Root(attrNetworks).AtListIndex(1).AtName(attrSocket),
		},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			assertInstanceValidateConfig(t, res, map[string]any{attrNetworks: testCase.networks},
				testCase.wantErr, testCase.wantErrPath)
		})
	}
}

// runInt64Validator runs a wired int64 validator against the given value and
// reports whether it errored. Attribute validators run inside the
// providerserver's plan phase, so they are exercised directly here (the same
// pattern as TestDiskFormatValidator).
func runInt64Validator(t *testing.T, v validator.Int64, value types.Int64) bool {
	t.Helper()

	resp := &validator.Int64Response{}
	v.ValidateInt64(context.Background(), validator.Int64Request{
		Path:        path.Root("value"),
		ConfigValue: value,
	}, resp)

	return resp.Diagnostics.HasError()
}

// intRangeCase describes one wired int64 validator scenario.
type intRangeCase struct {
	name      string
	validator validator.Int64
	value     types.Int64
	wantErr   bool
}

// TestInstanceIntRanges pins the F32 range validation: cpus must be at least
// 1, ports must be within 1-65535, metrics must not be negative, and port
// forward ranges must not invert start/end.
func TestInstanceIntRanges(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[0]()

	var schemaResp resource.SchemaResponse
	res.Schema(context.Background(), resource.SchemaRequest{}, &schemaResp)

	cpusVal := int64Attr(t, schemaResp.Schema.Attributes, attrCPUs).Validators[0]
	portForwards := nestedListAttrFrom(t, schemaResp.Schema.Attributes, attrPortForwards)
	portVal := int64Attr(t, portForwards.NestedObject.Attributes, attrGuestPort).Validators[0]
	networks := nestedListAttrFrom(t, schemaResp.Schema.Attributes, attrNetworks)
	metricVal := int64Attr(t, networks.NestedObject.Attributes, attrMetric).Validators[0]

	tests := []intRangeCase{
		{name: "cpus 1 accepted", validator: cpusVal, value: types.Int64Value(1), wantErr: false},
		{name: "cpus null accepted", validator: cpusVal, value: types.Int64Null(), wantErr: false},
		{name: "cpus -1 rejected", validator: cpusVal, value: types.Int64Value(-1), wantErr: true},
		{name: "port 1 accepted", validator: portVal, value: types.Int64Value(1), wantErr: false},
		{name: "port 65535 accepted", validator: portVal, value: types.Int64Value(65535), wantErr: false},
		{name: "port 0 rejected", validator: portVal, value: types.Int64Value(0), wantErr: true},
		{name: "port 99999 rejected", validator: portVal, value: types.Int64Value(99999), wantErr: true},
		{name: "metric 0 accepted", validator: metricVal, value: types.Int64Value(0), wantErr: false},
		{name: "metric -1 rejected", validator: metricVal, value: types.Int64Value(-1), wantErr: true},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			if got := runInt64Validator(t, test.validator, test.value); got != test.wantErr {
				t.Errorf("ValidateInt64(%v) hasError = %v, want %v", test.value, got, test.wantErr)
			}
		})
	}

	// Port range order: start must not exceed end.
	assertInstanceValidateConfig(t, res, map[string]any{
		attrPortForwards: []any{map[string]any{attrGuestPortRange: []any{5, 2}}},
	}, true, path.Root(attrPortForwards).AtListIndex(0).AtName(attrGuestPortRange))

	assertInstanceValidateConfig(t, res, map[string]any{
		attrPortForwards: []any{map[string]any{attrHostPortRange: []any{5, 2}}},
	}, true, path.Root(attrPortForwards).AtListIndex(0).AtName(attrHostPortRange))

	assertInstanceValidateConfig(t, res, map[string]any{
		attrPortForwards: []any{map[string]any{attrGuestPortRange: []any{2, 5}}},
	}, false, path.Path{})

	assertInstanceValidateConfig(t, res, map[string]any{
		attrPortForwards: []any{map[string]any{attrGuestPortRange: []any{5, 5}}},
	}, false, path.Path{})
}

// assertValidateConfigSkips transforms the value at targetPath to unknown
// and asserts ValidateConfig reports no diagnostics: unknown values (e.g.
// derived from other resources) cannot be validated and must pass through.
func assertValidateConfigSkips(
	t *testing.T, res resource.Resource, attrs map[string]any, targetPath *tftypes.AttributePath,
) {
	t.Helper()

	raw, err := tftypes.Transform(planValue(t, res, attrs),
		func(p *tftypes.AttributePath, value tftypes.Value) (tftypes.Value, error) {
			if p.Equal(targetPath) {
				return tftypes.NewValue(value.Type(), tftypes.UnknownValue), nil
			}

			return value, nil
		})
	if err != nil {
		t.Fatalf("transform config: %v", err)
	}

	var schemaResp resource.SchemaResponse
	res.Schema(context.Background(), resource.SchemaRequest{}, &schemaResp)

	resp := validateInstanceConfigWith(t, res, tfsdk.Config{Schema: schemaResp.Schema, Raw: raw})

	if resp.Diagnostics.HasError() {
		t.Errorf("ValidateConfig() unexpected diagnostics: %v", resp.Diagnostics)
	}
}

// TestInstanceValidateConfigSkips covers the skip paths of the instance
// ValidateConfig: unknown elements, unknown lists, and null elements cannot
// be validated and must not produce diagnostics.
func TestInstanceValidateConfigSkips(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[0]()

	networks := map[string]any{
		attrNetworks: []any{map[string]any{attrName: netName}},
	}
	forwards := map[string]any{
		attrPortForwards: []any{map[string]any{attrGuestPort: 8080}},
	}

	networksList := tftypes.NewAttributePath().WithAttributeName(attrNetworks)
	forwardsList := tftypes.NewAttributePath().WithAttributeName(attrPortForwards)

	// Unknown networks element and unknown networks list.
	assertValidateConfigSkips(t, res, networks, networksList.WithElementKeyInt(0))
	assertValidateConfigSkips(t, res, networks, networksList)

	// Unknown port_forwards element and unknown port_forwards list.
	assertValidateConfigSkips(t, res, forwards, forwardsList.WithElementKeyInt(0))
	assertValidateConfigSkips(t, res, forwards, forwardsList)

	// Null port_forwards element.
	assertInstanceValidateConfig(t, res, map[string]any{
		attrPortForwards: []any{nil},
	}, false, path.Path{})
}

// TestInstanceValidateConfigMalformed covers the decode-error early return:
// an undecodable config must surface diagnostics instead of proceeding.
func TestInstanceValidateConfigMalformed(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[0]()

	resp := validateInstanceConfigWith(t, res, malformedConfig(t, res))

	if !resp.Diagnostics.HasError() {
		t.Error("ValidateConfig() expected diagnostics for malformed config, got none")
	}
}

// TestInstanceIntRangeDescriptions pins the describers of the wired int64
// validators (tfplugindocs and diagnostics consume them): every wired
// validator must describe itself.
func TestInstanceIntRangeDescriptions(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[0]()

	var schemaResp resource.SchemaResponse
	res.Schema(context.Background(), resource.SchemaRequest{}, &schemaResp)

	portForwards := nestedListAttrFrom(t, schemaResp.Schema.Attributes, attrPortForwards)
	networks := nestedListAttrFrom(t, schemaResp.Schema.Attributes, attrNetworks)

	validators := []validator.Int64{
		int64Attr(t, schemaResp.Schema.Attributes, attrCPUs).Validators[0],
		int64Attr(t, portForwards.NestedObject.Attributes, attrGuestPort).Validators[0],
		int64Attr(t, networks.NestedObject.Attributes, attrMetric).Validators[0],
	}

	for _, val := range validators {
		for _, desc := range []string{
			val.Description(context.Background()),
			val.MarkdownDescription(context.Background()),
		} {
			if desc == "" {
				t.Error("description is empty")
			}
		}
	}
}
