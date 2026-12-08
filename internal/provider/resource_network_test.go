package provider_test

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/resource"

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
