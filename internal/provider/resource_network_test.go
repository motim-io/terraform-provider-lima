package provider_test

import (
	"context"
	"fmt"
	"maps"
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

	"github.com/motim/terraform-provider-lima/internal/domain"
	"github.com/motim/terraform-provider-lima/internal/helpers"
	limaProvider "github.com/motim/terraform-provider-lima/internal/provider"
)

func networkAttrs(overrides map[string]any) map[string]any {
	attrs := map[string]any{
		attrName:           netName,
		networkModeMode:    networkModeUserV2,
		networkModeGateway: netGateway,
	}

	maps.Copy(attrs, overrides)

	return attrs
}

func TestNetworkMetadata(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	p := limaProvider.New(nil, "0.1.0")
	res := p.Resources(context.Background())[2]()

	var resp resource.MetadataResponse
	res.Metadata(context.Background(), resource.MetadataRequest{ProviderTypeName: providerTypeName}, &resp)

	if resp.TypeName != "lima_network" {
		t.Errorf("TypeName = %q, want %q", resp.TypeName, "lima_network")
	}
}

func TestNetworkSchema(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	p := limaProvider.New(nil, "0.1.0")
	res := p.Resources(context.Background())[2]()

	var resp resource.SchemaResponse
	res.Schema(context.Background(), resource.SchemaRequest{}, &resp)

	for _, name := range []string{
		attrName, attrHost, networkModeMode, networkModeGateway, networkInterface, networkNetmask,
	} {
		if _, ok := resp.Schema.Attributes[name]; !ok {
			t.Errorf("schema missing attribute %q", name)
		}
	}

	host := resp.Schema.Attributes[attrHost]
	if !host.IsOptional() || !host.IsComputed() {
		t.Errorf("host must be Optional+Computed: terraform rejects Default on non-Computed attributes")
	}
}

func TestNetworkCreate(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	svc := newFakeNetworkService()
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[2]()
	configureResource(t, res, newNetworkClient(svc))

	resp := createResponse(t, res)
	res.Create(context.Background(), createRequest(t, res, networkAttrs(nil)), resp)

	for _, diag := range resp.Diagnostics {
		t.Fatalf("Create() diagnostic: %s - %s", diag.Summary(), diag.Detail())
	}

	switch {
	case svc.lastCreate == nil:
		t.Fatal("CreateNetwork was not called")
	case svc.lastCreate.name != netName:
		t.Errorf("CreateNetwork name = %q, want %q", svc.lastCreate.name, netName)
	case svc.lastCreate.mode != domain.NetworkModeCreateUserV2:
		t.Errorf("CreateNetwork mode = %q, want %q", svc.lastCreate.mode, networkModeUserV2)
	case svc.lastCreate.gateway != netGateway:
		t.Errorf("CreateNetwork gateway = %q, want %q", svc.lastCreate.gateway, netGateway)
	}

	var model limaProvider.NetworkModel
	if diags := resp.State.Get(context.Background(), &model); diags.HasError() {
		t.Fatalf("state Get diagnostics: %v", diags)
	}

	if model.Name.ValueString() != netName {
		t.Errorf("state name = %q, want %q", model.Name.ValueString(), netName)
	}

	if model.Mode.ValueString() != networkModeUserV2 {
		t.Errorf("state mode = %q, want %q", model.Mode.ValueString(), networkModeUserV2)
	}
}

func TestNetworkCreateMissingName(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	svc := newFakeNetworkService()
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[2]()
	configureResource(t, res, newNetworkClient(svc))

	attrs := networkAttrs(nil)
	attrs[attrName] = nil

	resp := createResponse(t, res)
	res.Create(context.Background(), createRequest(t, res, attrs), resp)

	if !resp.Diagnostics.HasError() {
		t.Error("Create() expected error for missing name, got none")
	}

	if svc.lastCreate != nil {
		t.Error("CreateNetwork should not be called without a name")
	}
}

func TestNetworkCreateServiceError(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	svc := newFakeNetworkService()
	svc.createErr = errFakeOp
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[2]()
	configureResource(t, res, newNetworkClient(svc))

	resp := createResponse(t, res)
	res.Create(context.Background(), createRequest(t, res, networkAttrs(nil)), resp)

	if !resp.Diagnostics.HasError() {
		t.Error("Create() expected error diagnostic, got none")
	}
}

func TestNetworkCreateSSHTransportError(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	svc := newFakeNetworkService()
	svc.createErr = fmt.Errorf("ssh: exit 255: %w", domain.ErrSSHTransport)
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[2]()
	configureResource(t, res, newNetworkClient(svc))

	resp := createResponse(t, res)
	res.Create(context.Background(), createRequest(t, res, networkAttrs(nil)), resp)

	if !slices.ContainsFunc(resp.Diagnostics, func(d diag.Diagnostic) bool {
		return d.Severity() == diag.SeverityError && d.Summary() == testSummarySSHTransport
	}) {
		t.Errorf("diagnostics = %v, want an %q error", resp.Diagnostics, testSummarySSHTransport)
	}
}

func TestNetworkCreateNoService(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	p := limaProvider.New(nil, "0.1.0")
	res := p.Resources(context.Background())[2]()

	resp := createResponse(t, res)
	res.Create(context.Background(), createRequest(t, res, networkAttrs(nil)), resp)

	if !resp.Diagnostics.HasError() {
		t.Error("Create() expected error diagnostic without service, got none")
	}
}

func TestNetworkRead(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	svc := newFakeNetworkService()
	network := baseNetwork()
	network.Name = netName
	network.Mode = domain.NetworkModeCreateHost
	network.Gateway = netGateway
	network.Netmask = netNetmask
	network.Interface = netInterface
	svc.networks[netName] = network
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[2]()
	configureResource(t, res, newNetworkClient(svc))

	resp := readResponse(t, res, networkAttrs(nil))
	res.Read(context.Background(), readRequest(t, res, networkAttrs(nil)), resp)

	for _, diag := range resp.Diagnostics {
		t.Fatalf("Read() diagnostic: %s - %s", diag.Summary(), diag.Detail())
	}

	var model limaProvider.NetworkModel
	if diags := resp.State.Get(context.Background(), &model); diags.HasError() {
		t.Fatalf("state Get diagnostics: %v", diags)
	}

	if model.Mode.ValueString() != networkModeHost {
		t.Errorf("state mode = %q, want %q", model.Mode.ValueString(), networkModeHost)
	}

	if model.Netmask.ValueString() != netNetmask {
		t.Errorf("state netmask = %q, want %q", model.Netmask.ValueString(), netNetmask)
	}

	if model.Interface.ValueString() != netInterface {
		t.Errorf("state interface = %q, want %q", model.Interface.ValueString(), netInterface)
	}

	if model.ID.ValueString() != hostNameLocal+"/"+netName {
		t.Errorf("state id = %q, want %q", model.ID.ValueString(), hostNameLocal+"/"+netName)
	}
}

func TestNetworkReadNotFound(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	svc := newFakeNetworkService()
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[2]()
	configureResource(t, res, newNetworkClient(svc))

	resp := readResponse(t, res, networkAttrs(nil))
	res.Read(context.Background(), readRequest(t, res, networkAttrs(nil)), resp)

	if resp.Diagnostics.HasError() {
		t.Errorf("Read() should not report error for not-found network, got %v", resp.Diagnostics)
	}
}

func TestNetworkReadError(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	svc := newFakeNetworkService()
	svc.listErr = errFakeOp
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[2]()
	configureResource(t, res, newNetworkClient(svc))

	resp := readResponse(t, res, networkAttrs(nil))
	res.Read(context.Background(), readRequest(t, res, networkAttrs(nil)), resp)

	if !resp.Diagnostics.HasError() {
		t.Error("Read() expected error diagnostic, got none")
	}
}

func TestNetworkUpdate(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	svc := newFakeNetworkService()
	svc.networks[netName] = baseNetwork()
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[2]()
	configureResource(t, res, newNetworkClient(svc))

	planAttrs := networkAttrs(nil)
	stateAttrs := networkAttrs(nil)

	resp := updateResponse(t, res)
	res.Update(context.Background(), updateRequest(t, res, planAttrs, stateAttrs), resp)

	for _, diag := range resp.Diagnostics {
		t.Fatalf("Update() diagnostic: %s - %s", diag.Summary(), diag.Detail())
	}

	var model limaProvider.NetworkModel
	if diags := resp.State.Get(context.Background(), &model); diags.HasError() {
		t.Fatalf("state Get diagnostics: %v", diags)
	}

	if model.ID.ValueString() != hostNameLocal+"/"+netName {
		t.Errorf("state id = %q, want %q", model.ID.ValueString(), hostNameLocal+"/"+netName)
	}
}

func TestNetworkUpdateNoService(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	p := limaProvider.New(nil, "0.1.0")
	res := p.Resources(context.Background())[2]()

	resp := updateResponse(t, res)
	res.Update(context.Background(), updateRequest(t, res, networkAttrs(nil), networkAttrs(nil)), resp)

	if !resp.Diagnostics.HasError() {
		t.Error("Update() expected error diagnostic without service, got none")
	}
}

func TestNetworkDelete(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	svc := newFakeNetworkService()
	svc.networks[netName] = baseNetwork()
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[2]()
	configureResource(t, res, newNetworkClient(svc))

	resp := deleteResponse(t, res)
	res.Delete(context.Background(), deleteRequest(t, res, networkAttrs(nil)), resp)

	for _, diag := range resp.Diagnostics {
		t.Fatalf("Delete() diagnostic: %s - %s", diag.Summary(), diag.Detail())
	}

	if _, ok := svc.networks[netName]; ok {
		t.Error("network should have been deleted")
	}
}

func TestNetworkDeleteNotFound(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	svc := newFakeNetworkService()
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[2]()
	configureResource(t, res, newNetworkClient(svc))

	resp := deleteResponse(t, res)
	res.Delete(context.Background(), deleteRequest(t, res, networkAttrs(nil)), resp)

	if resp.Diagnostics.HasError() {
		t.Errorf("Delete() should be silent when network is gone, got %v", resp.Diagnostics)
	}
}

func TestNetworkDeleteError(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	svc := newFakeNetworkService()
	svc.deleteErr = errFakeOp
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[2]()
	configureResource(t, res, newNetworkClient(svc))

	resp := deleteResponse(t, res)
	res.Delete(context.Background(), deleteRequest(t, res, networkAttrs(nil)), resp)

	if !resp.Diagnostics.HasError() {
		t.Error("Delete() expected error diagnostic, got none")
	}
}

func TestNetworkDeleteNoService(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	p := limaProvider.New(nil, "0.1.0")
	res := p.Resources(context.Background())[2]()

	resp := deleteResponse(t, res)
	res.Delete(context.Background(), deleteRequest(t, res, networkAttrs(nil)), resp)

	if !resp.Diagnostics.HasError() {
		t.Error("Delete() expected error diagnostic without service, got none")
	}
}

func TestNetworkImportState(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	svc := newFakeNetworkService()
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[2]()
	configureResource(t, res, newNetworkClient(svc))

	importID := hostNameLocal + "/" + networkImport

	assertImportedState(t, res, importID, networkImport,
		func(t *testing.T, resp *resource.ImportStateResponse) (string, string) {
			t.Helper()

			var model limaProvider.NetworkModel
			if diags := resp.State.Get(context.Background(), &model); diags.HasError() {
				t.Fatalf("state Get diagnostics: %v", diags)
			}

			return model.ID.ValueString(), model.Name.ValueString()
		})
}

func TestNetworkCreatePlanDecodeError(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	svc := newFakeNetworkService()
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[2]()
	configureResource(t, res, newNetworkClient(svc))

	resp := createResponse(t, res)
	res.Create(context.Background(), resource.CreateRequest{Plan: malformedPlan(t, res)}, resp)

	if !resp.Diagnostics.HasError() {
		t.Error("Create() expected diagnostic for undecodable plan, got none")
	}

	if svc.lastCreate != nil {
		t.Error("CreateNetwork should not be called for undecodable plan")
	}
}

func TestNetworkCreateWithInterface(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	svc := newFakeNetworkService()
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[2]()
	configureResource(t, res, newNetworkClient(svc))

	resp := createResponse(t, res)
	attrs := networkAttrs(map[string]any{networkInterface: netInterface})
	res.Create(context.Background(), createRequest(t, res, attrs), resp)

	for _, diag := range resp.Diagnostics {
		t.Fatalf("Create() diagnostic: %s - %s", diag.Summary(), diag.Detail())
	}

	if svc.lastCreate == nil {
		t.Fatal("CreateNetwork was not called")
	}

	if svc.lastCreate.iface != netInterface {
		t.Errorf("CreateNetwork iface = %q, want %q", svc.lastCreate.iface, netInterface)
	}
}

func TestNetworkCreateRefreshFailure(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	svc := newFakeNetworkService()
	svc.listErr = errFakeOp // refresh must silently no-op
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[2]()
	configureResource(t, res, newNetworkClient(svc))

	assertCreateSurvivesRefreshFailure(t, res, networkAttrs(nil), netName,
		func(t *testing.T, resp *resource.CreateResponse) string {
			t.Helper()

			var model limaProvider.NetworkModel
			if diags := resp.State.Get(context.Background(), &model); diags.HasError() {
				t.Fatalf("state Get diagnostics: %v", diags)
			}

			return model.Name.ValueString()
		})
}

func TestNetworkReadNilService(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	p := limaProvider.New(nil, "0.1.0")
	res := p.Resources(context.Background())[2]()

	resp := readResponse(t, res, networkAttrs(nil))
	res.Read(context.Background(), readRequest(t, res, networkAttrs(nil)), resp)

	if !resp.Diagnostics.HasError() {
		t.Error("Read() expected error diagnostic without service, got none")
	}
}

func TestNetworkReadStateDecodeError(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	svc := newFakeNetworkService()
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[2]()
	configureResource(t, res, newNetworkClient(svc))

	state := malformedState(t, res)
	resp := &resource.ReadResponse{State: state}
	res.Read(context.Background(), resource.ReadRequest{State: state}, resp)

	if !resp.Diagnostics.HasError() {
		t.Error("Read() expected diagnostic for undecodable state, got none")
	}
}

func TestNetworkUpdatePlanDecodeError(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	svc := newFakeNetworkService()
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[2]()
	configureResource(t, res, newNetworkClient(svc))

	resp := updateResponse(t, res)
	res.Update(context.Background(), resource.UpdateRequest{Plan: malformedPlan(t, res)}, resp)

	if !resp.Diagnostics.HasError() {
		t.Error("Update() expected diagnostic for undecodable plan, got none")
	}
}

func TestNetworkDeleteStateDecodeError(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	svc := newFakeNetworkService()
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[2]()
	configureResource(t, res, newNetworkClient(svc))

	resp := deleteResponse(t, res)
	res.Delete(context.Background(), resource.DeleteRequest{State: malformedState(t, res)}, resp)

	if !resp.Diagnostics.HasError() {
		t.Error("Delete() expected diagnostic for undecodable state, got none")
	}
}

func TestNetworkCreateWithHost(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	remoteSvc := newFakeNetworkService()
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[2]()
	configureResource(t, res, newNetworkClientWithRemote(newFakeNetworkService(), remoteSvc, hostNameCI))

	createModel(t, res, networkAttrs(map[string]any{attrHost: hostNameCI}),
		func(model limaProvider.NetworkModel) {
			if remoteSvc.lastCreate == nil {
				t.Fatal("remote network service did not receive CreateNetwork")
			}

			if model.ID.ValueString() != hostNameCI+"/"+netName {
				t.Errorf("state id = %q, want %q", model.ID.ValueString(), hostNameCI+"/"+netName)
			}
		})
}

func TestNetworkCreateUnknownHost(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[2]()
	configureResource(t, res, newNetworkClient(newFakeNetworkService()))

	assertCreateUnknownHost(t, res, networkAttrs(map[string]any{attrHost: unknownHost}))
}

func TestNetworkImportRemote(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	svc := newFakeNetworkService()
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[2]()
	configureResource(t, res, newNetworkClientWithRemote(svc, newFakeNetworkService(), hostNameCI))

	importID := hostNameCI + "/" + networkImport

	importRemoteModel(t, res, importID, func(model limaProvider.NetworkModel) {
		if model.ID.ValueString() != importID {
			t.Errorf("state id = %q, want %q", model.ID.ValueString(), importID)
		}

		if model.Host.ValueString() != hostNameCI {
			t.Errorf("state host = %q, want %q", model.Host.ValueString(), hostNameCI)
		}

		if model.Name.ValueString() != networkImport {
			t.Errorf("state name = %q, want %q", model.Name.ValueString(), networkImport)
		}
	})
}

func TestNetworkImportInvalidID(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[2]()
	configureResource(t, res, newNetworkClient(newFakeNetworkService()))

	assertImportInvalid(t, res, nosepID)
}

func TestNetworkReadUnknownHost(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[2]()
	configureResource(t, res, newNetworkClient(newFakeNetworkService()))

	assertReadUnknownHost(t, res, networkAttrs(map[string]any{attrHost: unknownHost}))
}

func TestNetworkUpdateUnknownHost(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[2]()
	configureResource(t, res, newNetworkClient(newFakeNetworkService()))

	assertUpdateUnknownHost(t, res,
		networkAttrs(map[string]any{attrHost: unknownHost}), networkAttrs(nil))
}

func TestNetworkDeleteUnknownHost(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[2]()
	configureResource(t, res, newNetworkClient(newFakeNetworkService()))

	assertDeleteUnknownHost(t, res, networkAttrs(map[string]any{attrHost: unknownHost}))
}

// validateNetworkConfigWith runs the network resource's ValidateConfig with
// the given config value and returns the response.
func validateNetworkConfigWith(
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

// validateNetworkConfig runs the network resource's ValidateConfig against
// attrs and returns the response.
func validateNetworkConfig(t *testing.T, res resource.Resource, attrs map[string]any) *resource.ValidateConfigResponse {
	t.Helper()

	var schemaResp resource.SchemaResponse
	res.Schema(context.Background(), resource.SchemaRequest{}, &schemaResp)

	config := tfsdk.Config{Schema: schemaResp.Schema, Raw: planValue(t, res, attrs)}

	return validateNetworkConfigWith(t, res, config)
}

// networkModeCase describes one B14 mode/gateway/interface validation
// scenario. wantErrAttr "" means the configuration is valid; otherwise an
// error diagnostic on that attribute path is required.
type networkModeCase struct {
	name        string
	attrs       map[string]any
	wantErrAttr string
}

// modeAttrs builds network attrs for an explicit mode/gateway/interface
// triple; nil values become null attributes.
func modeAttrs(mode, gateway, iface any) map[string]any {
	return networkAttrs(map[string]any{
		networkModeMode:    mode,
		networkModeGateway: gateway,
		networkInterface:   iface,
	})
}

// TestNetworkModeValidation pins the B14 cross-validation: bridged requires
// interface and rejects gateway; every other mode (including Lima's default
// user-v2 for an unset mode) requires gateway and rejects interface — the
// same rules Lima's network create enforces at CLI time
// (cmd/limactl/network.go), surfaced here at validate time.
func TestNetworkModeValidation(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[2]()

	testCases := []networkModeCase{
		{name: "valid user-v2", attrs: networkAttrs(nil), wantErrAttr: ""},
		{name: "valid bridged", attrs: modeAttrs(networkModeBridged, nil, netInterface), wantErrAttr: ""},
		{name: "bridged without interface", attrs: modeAttrs(networkModeBridged, nil, nil), wantErrAttr: networkInterface},
		{name: "bridged with gateway",
			attrs:       modeAttrs(networkModeBridged, netGateway, netInterface),
			wantErrAttr: networkModeGateway},
		{name: "user-v2 without gateway", attrs: modeAttrs(networkModeUserV2, nil, nil), wantErrAttr: networkModeGateway},
		{name: "user-v2 with interface",
			attrs:       modeAttrs(networkModeUserV2, netGateway, netInterface),
			wantErrAttr: networkInterface},
		{name: "host without gateway", attrs: modeAttrs(networkModeHost, nil, nil), wantErrAttr: networkModeGateway},
		{name: "host with interface",
			attrs:       modeAttrs(networkModeHost, netGateway, netInterface),
			wantErrAttr: networkInterface},
		{name: "shared without gateway", attrs: modeAttrs(networkModeShared, nil, nil), wantErrAttr: networkModeGateway},
		{name: "null mode defaults to user-v2", attrs: modeAttrs(nil, nil, nil), wantErrAttr: networkModeGateway},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			assertNetworkValidateConfig(t, res, testCase.attrs, testCase.wantErrAttr)
		})
	}
}

// assertNetworkValidateConfig runs ValidateConfig against attrs and asserts
// the expected outcome: wantErrAttr "" means no error is expected; otherwise
// an error diagnostic on that attribute path is required.
func assertNetworkValidateConfig(t *testing.T, res resource.Resource, attrs map[string]any, wantErrAttr string) {
	t.Helper()

	resp := validateNetworkConfig(t, res, attrs)

	if wantErrAttr == "" {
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

		if item.Severity() == diag.SeverityError && withPath.Path().Equal(path.Root(wantErrAttr)) {
			found = true
		}
	}

	if !found {
		t.Errorf("ValidateConfig() diagnostics = %v, want an error on attribute %q",
			resp.Diagnostics, wantErrAttr)
	}
}

// TestNetworkValidateConfigDecodeError pins the decode-failure guard: an
// undecodable config surfaces the decode diagnostic and skips validation.
func TestNetworkValidateConfigDecodeError(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[2]()

	resp := validateNetworkConfigWith(t, res, malformedConfig(t, res))

	if !resp.Diagnostics.HasError() {
		t.Error("ValidateConfig() expected diagnostic for undecodable config, got none")
	}
}

// TestNetworkModeValidationUnknownSkips pins the B14 guard: unknown values
// (e.g. derived from other resources at plan time) cannot be validated and
// must produce no diagnostics.
func TestNetworkModeValidationUnknownSkips(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[2]()

	// An otherwise-valid config with an unknown mode: nothing can be
	// validated, so no diagnostic may appear.
	modePath := tftypes.NewAttributePath().WithAttributeName(networkModeMode)

	raw, err := tftypes.Transform(planValue(t, res, networkAttrs(nil)),
		func(p *tftypes.AttributePath, value tftypes.Value) (tftypes.Value, error) {
			if p.Equal(modePath) {
				return tftypes.NewValue(tftypes.String, tftypes.UnknownValue), nil
			}

			return value, nil
		})
	if err != nil {
		t.Fatalf("transform config: %v", err)
	}

	var schemaResp resource.SchemaResponse
	res.Schema(context.Background(), resource.SchemaRequest{}, &schemaResp)

	resp := validateNetworkConfigWith(t, res, tfsdk.Config{Schema: schemaResp.Schema, Raw: raw})

	if resp.Diagnostics.HasError() {
		t.Errorf("ValidateConfig() unexpected diagnostics: %v", resp.Diagnostics)
	}
}

// TestNetworkModeValidator pins the F10 value validation: only the modes
// Lima accepts pass; null/unknown (optional or derived) values pass through,
// mirroring diskFormatValidator.
func TestNetworkModeValidator(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tests := []struct {
		name    string
		value   types.String
		wantErr bool
	}{
		{name: "user-v2 accepted", value: types.StringValue(networkModeUserV2), wantErr: false},
		{name: "host accepted", value: types.StringValue(networkModeHost), wantErr: false},
		{name: "shared accepted", value: types.StringValue(networkModeShared), wantErr: false},
		{name: "bridged accepted", value: types.StringValue(networkModeBridged), wantErr: false},
		{name: "null accepted (optional)", value: types.StringNull(), wantErr: false},
		{name: "unknown accepted", value: types.StringUnknown(), wantErr: false},
		{name: "unsupported rejected", value: types.StringValue("foo"), wantErr: true},
		{name: "empty rejected", value: types.StringValue(""), wantErr: true},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			resp := &validator.StringResponse{}
			limaProvider.NetworkModeValidator{}.ValidateString(context.Background(),
				validator.StringRequest{
					Path:        path.Root(networkModeMode),
					ConfigValue: test.value,
				}, resp)

			if got := resp.Diagnostics.HasError(); got != test.wantErr {
				t.Fatalf("ValidateString(%s) hasError = %v, want %v: %v",
					test.name, got, test.wantErr, resp.Diagnostics)
			}
		})
	}
}

// TestNetworkSchemaModeValidator pins the attachment of the mode validator
// to the mode attribute. Attribute validators run inside the providerserver's
// plan phase, so the validator behavior itself is unit-tested directly
// (TestNetworkModeValidator).
func TestNetworkSchemaModeValidator(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[2]()

	var resp resource.SchemaResponse
	res.Schema(context.Background(), resource.SchemaRequest{}, &resp)

	attr, ok := resp.Schema.Attributes[networkModeMode].(schema.StringAttribute)
	if !ok {
		t.Fatalf("mode attribute is %T, want schema.StringAttribute", resp.Schema.Attributes[networkModeMode])
	}

	if len(attr.Validators) != 1 {
		t.Fatalf("mode has %d validators, want 1 (user-v2/host/shared/bridged)", len(attr.Validators))
	}
}

// TestNetworkModeValidatorDescription pins the validator describers
// (tfplugindocs and diagnostics consume them).
func TestNetworkModeValidatorDescription(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	mod := limaProvider.NetworkModeValidator{}

	for _, desc := range []string{
		mod.Description(context.Background()),
		mod.MarkdownDescription(context.Background()),
	} {
		if desc == "" {
			t.Error("description is empty")
		}

		if strings.HasSuffix(desc, ".") {
			t.Errorf("description = %q, want no trailing period", desc)
		}
	}
}
