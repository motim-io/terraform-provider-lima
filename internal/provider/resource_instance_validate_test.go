package provider_test

import (
	"context"
	"slices"
	"strings"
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

// socketPathTestPrefix is the name_prefix the socket-path budget tests attach
// to the client: the prefix consumes part of the socket-path budget.
const socketPathTestPrefix = "tf-lima-"

// socketPathTestName is a logical name that fits the socket-path budget under
// the "/tmp/lima" test home on its own (9 + 1 + 63 + 1 + 9 + 16 = 99 <
// 104), but not once socketPathTestPrefix is prepended (9 + 1 + 71 + 1 + 9
// + 16 = 107 >= 104): the pair pins that the check measures the real name,
// prefix included.
const socketPathTestName = "instance-name-without-a-prefix-fits-under-the-socket-path-limit"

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

// TestNetworksExclusivityUnknownSkips pins the skip rule of the networks
// exclusivity check: an entry whose name or socket is unknown — a
// cross-resource reference like name = lima_network.network_1.name, the
// canonical pattern the schema documents — cannot be evaluated and must
// produce no diagnostic. Known values keep validating as pinned by
// TestNetworksExclusivity.
func TestNetworksExclusivityUnknownSkips(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[0]()

	firstEntry := tftypes.NewAttributePath().WithAttributeName(attrNetworks).WithElementKeyInt(0)

	attrs := map[string]any{
		attrNetworks: []any{map[string]any{}},
	}

	// Unknown name: the canonical cross-resource reference pattern.
	assertValidateConfigSkips(t, res, attrs, firstEntry.WithAttributeName(attrName))

	// Unknown socket.
	assertValidateConfigSkips(t, res, attrs, firstEntry.WithAttributeName(attrSocket))

	// Both unknown: nothing evaluable remains.
	assertValidateConfigSkips(t, res, attrs,
		firstEntry.WithAttributeName(attrName), firstEntry.WithAttributeName(attrSocket))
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

// assertValidateConfigSkips transforms the values at targetPaths to unknown
// and asserts ValidateConfig reports no diagnostics: unknown values (e.g.
// derived from other resources) cannot be validated and must pass through.
func assertValidateConfigSkips(
	t *testing.T, res resource.Resource, attrs map[string]any, targetPaths ...*tftypes.AttributePath,
) {
	t.Helper()

	raw, err := tftypes.Transform(planValue(t, res, attrs),
		func(p *tftypes.AttributePath, value tftypes.Value) (tftypes.Value, error) {
			if slices.ContainsFunc(targetPaths, func(candidate *tftypes.AttributePath) bool {
				return p.Equal(candidate)
			}) {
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

// nameShapeCase describes one instance name shape scenario. wantErr false
// means the name is accepted; otherwise an error diagnostic on the name path
// is required.
type nameShapeCase struct {
	name    string
	value   string
	wantErr bool
}

// TestInstanceValidateConfigNameShape pins Lima's instance naming rules at
// plan time: a name is alphanumeric segments joined by single ., _ or -
// separators, at most 76 characters long, and never ends in .yml or .yaml.
// Unknown and null names cannot be validated and must pass through.
func TestInstanceValidateConfigNameShape(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[0]()

	testCases := []nameShapeCase{
		{name: "simple name", value: "ubuntu", wantErr: false},
		{name: "dashed name", value: "ubuntu-24.04", wantErr: false},
		{name: "single character", value: "a", wantErr: false},
		{name: "mixed separators", value: "my_instance.name-1", wantErr: false},
		// Lima accepts names of at most 76 characters: 76 is valid, 77 is not.
		{name: "at length limit", value: strings.Repeat("a", 76), wantErr: false},
		{name: "empty name", value: "", wantErr: true},
		{name: "space", value: "UPPER ok", wantErr: true},
		{name: "adjacent separators", value: "foo--bar", wantErr: true},
		{name: "leading separator", value: "-lead", wantErr: true},
		{name: "trailing separator", value: "trail-", wantErr: true},
		{name: "slash", value: "foo/bar", wantErr: true},
		{name: "yaml suffix", value: "name.yml", wantErr: true},
		{name: "YAML suffix", value: "NAME.YAML", wantErr: true},
		{name: "over length limit", value: strings.Repeat("a", 77), wantErr: true},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			wantErrPath := path.Path{}
			if testCase.wantErr {
				wantErrPath = path.Root(attrName)
			}

			assertInstanceValidateConfig(t, res, map[string]any{attrName: testCase.value},
				testCase.wantErr, wantErrPath)
		})
	}

	// Unknown and null names cannot be validated and must pass through.
	assertValidateConfigSkips(t, res, map[string]any{attrName: instanceName},
		tftypes.NewAttributePath().WithAttributeName(attrName))
	assertInstanceValidateConfig(t, res, map[string]any{attrName: nil}, false, path.Path{})
}

// duplicateMountCase describes one duplicate-mounts scenario. wantErr false
// means the mounts list is accepted; otherwise an error diagnostic on the
// mounts list path is required.
type duplicateMountCase struct {
	name    string
	mounts  []any
	wantErr bool
}

// duplicateMountCases covers every duplicate-mounts rule.
func duplicateMountCases() []duplicateMountCase {
	return []duplicateMountCase{
		{
			name: "identical locations rejected",
			mounts: []any{
				map[string]any{imageAttrLocation: listMountSrc},
				map[string]any{imageAttrLocation: listMountSrc},
			},
			wantErr: true,
		},
		{
			name: "normalized locations rejected",
			mounts: []any{
				map[string]any{imageAttrLocation: listMountSrc},
				map[string]any{imageAttrLocation: listMountSrc + "/"},
			},
			wantErr: true,
		},
		{
			name: "tilde locations rejected",
			mounts: []any{
				map[string]any{imageAttrLocation: listTildeMount},
				map[string]any{imageAttrLocation: listTildeMount + "/"},
			},
			wantErr: true,
		},
		{
			name: "distinct locations accepted",
			mounts: []any{
				map[string]any{imageAttrLocation: listMountSrc},
				map[string]any{imageAttrLocation: listMountForeign},
			},
			wantErr: false,
		},
		{
			name:    "empty list accepted",
			mounts:  []any{},
			wantErr: false,
		},
		{
			name: "malformed entry skips check",
			mounts: []any{
				map[string]any{imageAttrLocation: listMountSrc},
				map[string]any{imageAttrLocation: listMountSrc},
				nil,
			},
			wantErr: false,
		},
	}
}

// TestInstanceValidateConfigDuplicateMounts pins the duplicate-mount rule: two
// mounts entries whose locations normalize to the same path (Lima's mount
// identity) must fail at plan time instead of duplicating the host path.
// Distinct locations pass; empty, null and unknown lists skip the check, and
// a malformed entry defers to the config-decode path.
func TestInstanceValidateConfigDuplicateMounts(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[0]()

	for _, testCase := range duplicateMountCases() {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			wantErrPath := path.Path{}
			if testCase.wantErr {
				wantErrPath = path.Root(attrMounts)
			}

			assertInstanceValidateConfig(t, res, map[string]any{attrMounts: testCase.mounts},
				testCase.wantErr, wantErrPath)
		})
	}

	// Null and unknown lists cannot be validated and must pass through.
	assertInstanceValidateConfig(t, res, map[string]any{attrMounts: nil}, false, path.Path{})
	assertValidateConfigSkips(t, res, map[string]any{
		attrMounts: []any{map[string]any{imageAttrLocation: listMountSrc}},
	}, tftypes.NewAttributePath().WithAttributeName(attrMounts))
}

// duplicateForwardCase describes one duplicate-port-forwards scenario.
// wantErr false means the port_forwards list is accepted; otherwise an error
// diagnostic on the port_forwards list path is required.
type duplicateForwardCase struct {
	name     string
	forwards []any
	wantErr  bool
}

// duplicateForwardCases covers every duplicate-port-forwards rule: the
// rejected duplicates first, then the accepted and skipped configurations.
func duplicateForwardCases() []duplicateForwardCase {
	return slices.Concat(duplicateForwardRejectCases(), duplicateForwardAcceptCases())
}

// duplicateForwardRejectCases covers the duplicate configurations that must
// fail at plan time: a shared guest socket, guest port, or guest port range,
// and guest-less entries sharing the empty identity.
func duplicateForwardRejectCases() []duplicateForwardCase {
	return []duplicateForwardCase{
		{
			name: "duplicate guest port rejected",
			forwards: []any{
				map[string]any{attrGuestPort: 8080},
				map[string]any{attrGuestPort: 8080},
			},
			wantErr: true,
		},
		{
			name: "duplicate guest socket rejected",
			forwards: []any{
				map[string]any{attrGuestSocket: listGuestSocket},
				map[string]any{attrGuestSocket: listGuestSocket},
			},
			wantErr: true,
		},
		{
			name: "duplicate guest port range rejected",
			forwards: []any{
				map[string]any{attrGuestPortRange: []any{8000, 8001}},
				map[string]any{attrGuestPortRange: []any{8000, 8001}},
			},
			wantErr: true,
		},
		{
			name:     "duplicate guest-less entries rejected",
			forwards: []any{map[string]any{}, map[string]any{}},
			wantErr:  true,
		},
	}
}

// duplicateForwardAcceptCases covers the configurations that must pass:
// distinct guest-side identities, an empty list, and a malformed entry that
// defers to the config-decode path.
func duplicateForwardAcceptCases() []duplicateForwardCase {
	return []duplicateForwardCase{
		{
			name: "distinct guest ports accepted",
			forwards: []any{
				map[string]any{attrGuestPort: 8080},
				map[string]any{attrGuestPort: 9090},
			},
			wantErr: false,
		},
		{
			name: "socket and port entries distinct",
			forwards: []any{
				map[string]any{attrGuestSocket: listGuestSocket},
				map[string]any{attrGuestPort: 8080},
			},
			wantErr: false,
		},
		{
			name:     "empty list accepted",
			forwards: []any{},
			wantErr:  false,
		},
		{
			name: "malformed entry skips check",
			forwards: []any{
				map[string]any{attrGuestPort: 8080},
				map[string]any{attrGuestPort: 8080},
				nil,
			},
			wantErr: false,
		},
	}
}

// TestInstanceValidateConfigDuplicatePortForwards pins the duplicate-port-
// forward rule: two port_forwards entries sharing a guest-side identity
// (socket, then port, then first range port — the key the edit path matches
// entries by; guest-less entries share the empty identity) must fail at plan
// time instead of shadowing one entry. Distinct identities pass; empty, null
// and unknown lists skip the check, and a malformed entry defers to the
// config-decode path.
func TestInstanceValidateConfigDuplicatePortForwards(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[0]()

	for _, testCase := range duplicateForwardCases() {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			wantErrPath := path.Path{}
			if testCase.wantErr {
				wantErrPath = path.Root(attrPortForwards)
			}

			assertInstanceValidateConfig(t, res, map[string]any{attrPortForwards: testCase.forwards},
				testCase.wantErr, wantErrPath)
		})
	}

	// Null and unknown lists cannot be validated and must pass through.
	assertInstanceValidateConfig(t, res, map[string]any{attrPortForwards: nil}, false, path.Path{})
	assertValidateConfigSkips(t, res, map[string]any{
		attrPortForwards: []any{map[string]any{attrGuestPort: 8080}},
	}, tftypes.NewAttributePath().WithAttributeName(attrPortForwards))
}

// plainModeCase describes one plain-mode warning scenario. wantWarns lists the
// warning summaries expected; an empty list means no warning is expected.
type plainModeCase struct {
	name      string
	attrs     map[string]any
	wantWarns []string
}

// plainModeCases covers every plain-mode warning scenario.
func plainModeCases() []plainModeCase {
	mounts := []any{map[string]any{imageAttrLocation: listMountSrc}}
	forwards := []any{map[string]any{attrGuestPort: 8080}}

	return []plainModeCase{
		{
			name:      "plain with mounts warns",
			attrs:     map[string]any{attrPlain: true, attrMounts: mounts},
			wantWarns: []string{"Plain Mode Ignores Mounts"},
		},
		{
			name:      "plain with port_forwards warns",
			attrs:     map[string]any{attrPlain: true, attrPortForwards: forwards},
			wantWarns: []string{"Plain Mode Ignores Port Forwards"},
		},
		{
			name: "plain with both warns twice",
			attrs: map[string]any{
				attrPlain:        true,
				attrMounts:       mounts,
				attrPortForwards: forwards,
			},
			wantWarns: []string{"Plain Mode Ignores Mounts", "Plain Mode Ignores Port Forwards"},
		},
		{
			name:      "plain with empty lists does not warn",
			attrs:     map[string]any{attrPlain: true, attrMounts: []any{}, attrPortForwards: []any{}},
			wantWarns: nil,
		},
		{
			name:      "plain with absent lists does not warn",
			attrs:     map[string]any{attrPlain: true},
			wantWarns: nil,
		},
		{
			name: "plain false does not warn",
			attrs: map[string]any{
				attrPlain:        false,
				attrMounts:       mounts,
				attrPortForwards: forwards,
			},
			wantWarns: nil,
		},
		{
			name: "plain null does not warn",
			attrs: map[string]any{
				attrPlain:        nil,
				attrMounts:       mounts,
				attrPortForwards: forwards,
			},
			wantWarns: nil,
		},
	}
}

// TestInstanceValidateConfigPlainMode pins the plain-mode warning: Lima's plain
// mode ignores mounts and port_forwards, so configuring them under plain = true
// warns without failing the plan. A false, null, or unknown plain value skips
// the check entirely.
func TestInstanceValidateConfigPlainMode(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[0]()

	for _, testCase := range plainModeCases() {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			resp := validateInstanceConfig(t, res, testCase.attrs)

			if resp.Diagnostics.HasError() {
				t.Fatalf("ValidateConfig() unexpected errors: %v", resp.Diagnostics)
			}

			for _, summary := range testCase.wantWarns {
				assertDiagSummary(t, resp.Diagnostics, diag.SeverityWarning, summary)
			}

			if len(testCase.wantWarns) == 0 && hasWarning(resp.Diagnostics) {
				t.Errorf("ValidateConfig() unexpected warnings: %v", resp.Diagnostics)
			}
		})
	}

	// Unknown plain cannot be evaluated and must pass through.
	assertValidateConfigSkips(t, res, map[string]any{
		attrPlain:  true,
		attrMounts: []any{map[string]any{imageAttrLocation: listMountSrc}},
	}, tftypes.NewAttributePath().WithAttributeName(attrPlain))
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

// autostartUserCase describes one autostart_user/condition warning scenario.
type autostartUserCase struct {
	name     string
	attrs    map[string]any
	wantWarn bool
}

// TestAutostartUserWarning pins the F28 cross-attribute rule: Lima honors
// autostart_user only when autostart_condition = "boot"; setting it under any
// other condition (or leaving the condition at its "login" default) warns
// without failing the plan.
func TestAutostartUserWarning(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	testCases := []autostartUserCase{
		{
			name: "user under login condition warns",
			attrs: map[string]any{
				attrAutostartUser:      autostartTestUser,
				attrAutostartCondition: autostartConditionLogin,
			},
			wantWarn: true,
		},
		{
			name:     "user under default condition warns",
			attrs:    map[string]any{attrAutostartUser: autostartTestUser},
			wantWarn: true,
		},
		{
			name: "user under boot condition does not warn",
			attrs: map[string]any{
				attrAutostartUser:      autostartTestUser,
				attrAutostartCondition: autostartConditionBoot,
			},
			wantWarn: false,
		},
		{
			name:     "no user does not warn",
			attrs:    map[string]any{attrAutostartCondition: autostartConditionLogin},
			wantWarn: false,
		},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[0]()
			resp := validateInstanceConfig(t, res, testCase.attrs)

			if resp.Diagnostics.HasError() {
				t.Fatalf("ValidateConfig() unexpected errors: %v", resp.Diagnostics)
			}

			if testCase.wantWarn {
				assertDiagSummary(t, resp.Diagnostics, diag.SeverityWarning, "Autostart User Ignored")
			} else if hasWarning(resp.Diagnostics) {
				t.Errorf("ValidateConfig() unexpected warnings: %v", resp.Diagnostics)
			}
		})
	}
}

// ── Plan-time config validation (F17) ───────────────────────────────────────

// planValidateClient builds the host-capable client for the ModifyPlan
// config-validation tests: the template catalogue host info plus the given
// instance service, so ModifyPlan resolves the host and validates the config.
func planValidateClient(svc *fakeInstanceService) *limaProvider.Client {
	return newInstanceClientWithHost(svc, newFakeHostService(templateCatalogHostInfo()))
}

// TestInstancePlanValidateInvalidConfig pins the F17 plan-time validation: a
// config Lima's `limactl validate` rejects surfaces as an "Invalid Instance
// Configuration" error at plan time, naming the underlying error.
func TestInstancePlanValidateInvalidConfig(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	svc := newFakeInstanceService()
	svc.validateErr = errFakeOp
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[0]()
	configureResource(t, res, planValidateClient(svc))

	resp := modifyPlan(t, res, instanceAttrs(nil), nil)

	assertDiagSummary(t, resp.Diagnostics, diag.SeverityError, "Invalid Instance Configuration")
	assertDiagDetail(t, resp.Diagnostics, errFakeOp.Error())
}

// TestInstancePlanValidateRecordsConfig verifies a valid planned config is
// validated at plan time: no error diagnostics, and the resolved config
// reaches the service.
func TestInstancePlanValidateRecordsConfig(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	svc := newFakeInstanceService()
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[0]()
	configureResource(t, res, planValidateClient(svc))

	resp := modifyPlan(t, res, instanceAttrs(nil), nil)

	if resp.Diagnostics.HasError() {
		t.Errorf("ModifyPlan() with a valid config expected no errors, got %v", resp.Diagnostics)
	}

	if !slices.Contains(svc.calls, "ValidateInstance") {
		t.Errorf("ModifyPlan() calls = %v, want ValidateInstance recorded", svc.calls)
	}

	if svc.validateCfg == nil {
		t.Error("ModifyPlan() expected the validated config to be recorded, got nil")
	}
}

// TestInstancePlanValidateSkipsNoSource verifies a plan with no instance source
// (null template) skips config validation: the missing-source error is an
// apply-time concern, and re-surfacing it at plan time would reject
// null-template plans.
func TestInstancePlanValidateSkipsNoSource(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	svc := newFakeInstanceService()
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[0]()
	configureResource(t, res, planValidateClient(svc))

	resp := modifyPlan(t, res, instanceAttrs(map[string]any{attrTemplate: nil}), nil)

	if resp.Diagnostics.HasError() || hasWarning(resp.Diagnostics) {
		t.Errorf("ModifyPlan() with a null template expected no diagnostics, got %v", resp.Diagnostics)
	}

	if slices.Contains(svc.calls, "ValidateInstance") {
		t.Errorf("ModifyPlan() with a null template must not validate, calls = %v", svc.calls)
	}
}

// TestInstancePlanValidateCloneSkips verifies a clone plan skips `limactl
// validate`: a clone's config resolves from the source instance at apply time,
// so the create-path resolution carries nothing authoritative to validate.
func TestInstancePlanValidateCloneSkips(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	svc := newFakeInstanceService()
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[0]()
	configureResource(t, res, planValidateClient(svc))

	resp := modifyPlan(t, res, instanceAttrs(map[string]any{
		attrTemplate:  nil,
		attrCloneFrom: cloneSourceName,
	}), nil)

	if resp.Diagnostics.HasError() || hasWarning(resp.Diagnostics) {
		t.Errorf("ModifyPlan() with a clone source expected no diagnostics, got %v", resp.Diagnostics)
	}

	if slices.Contains(svc.calls, "ValidateInstance") {
		t.Errorf("ModifyPlan() with a clone source must not validate, calls = %v", svc.calls)
	}
}

// TestInstancePlanValidateCapabilityWarnings pins the F17 KnownValue warnings:
// a vm_type the host does not support, an architecture differing from the
// host's, and a provisioning mode outside Lima's vocabulary each surface a
// best-effort warning without failing the plan.
func TestInstancePlanValidateCapabilityWarnings(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	svc := newFakeInstanceService()
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[0]()
	configureResource(t, res, planValidateClient(svc))

	resp := modifyPlan(t, res, instanceAttrs(map[string]any{
		attrVMType:    "wsl2",
		imageAttrArch: archX86_64,
		attrProvision: []any{map[string]any{"mode": "bogus"}},
	}), nil)

	if resp.Diagnostics.HasError() {
		t.Errorf("ModifyPlan() capability mismatches must warn, not error, got %v", resp.Diagnostics)
	}

	assertDiagSummary(t, resp.Diagnostics, diag.SeverityWarning, "Unsupported VM Type")
	assertDiagSummary(t, resp.Diagnostics, diag.SeverityWarning, "Architecture Mismatch")
	assertDiagSummary(t, resp.Diagnostics, diag.SeverityWarning, "Unknown Provision Mode")
}

// TestInstancePlanValidateImageArchWarning verifies an image whose architecture
// differs from the host's surfaces an Architecture Mismatch warning naming the
// offending image entry.
func TestInstancePlanValidateImageArchWarning(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	svc := newFakeInstanceService()
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[0]()
	configureResource(t, res, planValidateClient(svc))

	resp := modifyPlan(t, res, instanceAttrs(map[string]any{
		attrTemplate: nil,
		attrImages: []any{map[string]any{
			imageAttrLocation: imageURL,
			imageAttrArch:     archX86_64,
		}},
	}), nil)

	if resp.Diagnostics.HasError() {
		t.Errorf("ModifyPlan() image arch mismatch must warn, not error, got %v", resp.Diagnostics)
	}

	assertDiagSummary(t, resp.Diagnostics, diag.SeverityWarning, "Architecture Mismatch")
	assertDiagDetail(t, resp.Diagnostics, "images[0].arch")
}

// TestInstancePlanValidateCapabilityMatch verifies matching vm_type, arch, and
// provisioning mode (including the image architecture) produce no capability
// warnings — no false positives on a well-formed plan.
func TestInstancePlanValidateCapabilityMatch(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	svc := newFakeInstanceService()
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[0]()
	configureResource(t, res, planValidateClient(svc))

	resp := modifyPlan(t, res, instanceAttrs(map[string]any{
		attrTemplate:  nil,
		attrVMType:    attrQemu,
		imageAttrArch: hostArch,
		attrProvision: []any{map[string]any{"mode": "boot"}},
		attrImages: []any{map[string]any{
			imageAttrLocation: imageURL,
			imageAttrArch:     hostArch,
		}},
	}), nil)

	if hasWarning(resp.Diagnostics) {
		t.Errorf("ModifyPlan() with matching capabilities expected no warnings, got %v", resp.Diagnostics)
	}
}

// TestInstancePlanValidateModelConflict verifies a plan whose sources conflict
// (clone_from plus template) surfaces an "Invalid Instance Configuration"
// error at plan time instead of proceeding to validate.
func TestInstancePlanValidateModelConflict(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	svc := newFakeInstanceService()
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[0]()
	configureResource(t, res, planValidateClient(svc))

	resp := modifyPlan(t, res, instanceAttrs(map[string]any{attrCloneFrom: cloneSourceName}), nil)

	assertDiagSummary(t, resp.Diagnostics, diag.SeverityError, "Invalid Instance Configuration")

	if slices.Contains(svc.calls, "ValidateInstance") {
		t.Errorf("ModifyPlan() with a conflicting model must not validate, calls = %v", svc.calls)
	}
}

// TestInstancePlanValidateUnknownNameSkips verifies a plan with an unknown name
// (derived from another resource) skips `limactl validate`: there is no
// instance name to anchor the validation, and the skip is silent.
func TestInstancePlanValidateUnknownNameSkips(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	svc := newFakeInstanceService()
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[0]()
	configureResource(t, res, planValidateClient(svc))

	plan := planWithUnknownAttr(t, res, instanceAttrs(nil), attrName)
	resp := modifyPlanWith(t, res, plan, nullState(t, res))

	if resp.Diagnostics.HasError() {
		t.Errorf("ModifyPlan() with an unknown name expected no errors, got %v", resp.Diagnostics)
	}

	if slices.Contains(svc.calls, "ValidateInstance") {
		t.Errorf("ModifyPlan() with an unknown name must not validate, calls = %v", svc.calls)
	}
}

// TestInstancePlanValidateEmptyHostArchSkips verifies the architecture
// cross-check is skipped when the host does not report an architecture, so a
// configured arch produces no false mismatch warning.
func TestInstancePlanValidateEmptyHostArchSkips(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	svc := newFakeInstanceService()
	info := templateCatalogHostInfo()
	info.HostArch = ""

	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[0]()
	configureResource(t, res, newInstanceClientWithHost(svc, newFakeHostService(info)))

	resp := modifyPlan(t, res, instanceAttrs(map[string]any{
		attrTemplate:  "template:docker",
		imageAttrArch: archX86_64,
	}), nil)

	if resp.Diagnostics.HasError() || hasWarning(resp.Diagnostics) {
		t.Errorf("ModifyPlan() with an unreported host arch expected no diagnostics, got %v", resp.Diagnostics)
	}
}

// ── Plan-time socket-path budget ─────────────────────────────────────────────

// TestInstanceModifyPlanSocketPathTooLong pins the plan-time socket-path
// budget check: the real name (prefix + logical) plus the host's LIMA_HOME
// pushes Lima's SSH socket path past UNIX_PATH_MAX, so ModifyPlan surfaces an
// error diagnostic instead of letting Lima fail mid-apply.
func TestInstanceModifyPlanSocketPathTooLong(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	client := planValidateClient(newFakeInstanceService())
	client.NamePrefix = socketPathTestPrefix

	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[0]()
	configureResource(t, res, client)

	resp := modifyPlan(t, res, instanceAttrs(map[string]any{attrName: socketPathTestName}), nil)

	assertDiagSummary(t, resp.Diagnostics, diag.SeverityError, "Socket Path Too Long")
	assertDiagDetail(t, resp.Diagnostics, socketPathTestPrefix+socketPathTestName)
	assertDiagDetail(t, resp.Diagnostics, limaHomeDir)
}

// TestInstanceModifyPlanSocketPathFits verifies the budget check stays silent
// when the socket path fits: the same name without the prefix stays under
// UNIX_PATH_MAX, so no error diagnostic appears.
func TestInstanceModifyPlanSocketPathFits(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[0]()
	configureResource(t, res, planValidateClient(newFakeInstanceService()))

	resp := modifyPlan(t, res, instanceAttrs(map[string]any{attrName: socketPathTestName}), nil)

	if resp.Diagnostics.HasError() {
		t.Errorf("ModifyPlan() with a fitting socket path expected no errors, got %v", resp.Diagnostics)
	}
}
