package provider_test

import (
	"context"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/resource"

	"github.com/motim/terraform-provider-lima/internal/domain"
	limaProvider "github.com/motim/terraform-provider-lima/internal/provider"
)

func newNetworkResource(t *testing.T, svc *fakeNetworkService) resource.Resource {
	t.Helper()

	p := limaProvider.New(nil, "0.1.0")
	factory := p.Resources(context.Background())[2]
	r := factory()
	client := &limaProvider.Client{Network: svc}
	configureResource(t, r, client)

	return r
}

func networkAttrs(overrides map[string]any) map[string]any {
	attrs := map[string]any{
		"name":    "net-1",
		"mode":    "user-v2",
		"gateway": "192.168.42.1/24",
	}

	for k, v := range overrides {
		attrs[k] = v
	}

	return attrs
}

func TestNetworkMetadata(t *testing.T) {
	t.Parallel()

	p := limaProvider.New(nil, "0.1.0")
	r := p.Resources(context.Background())[2]()

	var resp resource.MetadataResponse
	r.Metadata(context.Background(), resource.MetadataRequest{ProviderTypeName: "lima"}, &resp)

	if resp.TypeName != "lima_network" {
		t.Errorf("TypeName = %q, want %q", resp.TypeName, "lima_network")
	}
}

func TestNetworkSchema(t *testing.T) {
	t.Parallel()

	p := limaProvider.New(nil, "0.1.0")
	r := p.Resources(context.Background())[2]()

	var resp resource.SchemaResponse
	r.Schema(context.Background(), resource.SchemaRequest{}, &resp)

	for _, name := range []string{"name", "mode", "gateway", "interface", "netmask"} {
		if _, ok := resp.Schema.Attributes[name]; !ok {
			t.Errorf("schema missing attribute %q", name)
		}
	}
}

func TestNetworkCreate(t *testing.T) {
	t.Parallel()

	svc := newFakeNetworkService()
	r := newNetworkResource(t, svc)

	resp := createResponse(t, r)
	r.Create(context.Background(), createRequest(t, r, networkAttrs(nil)), resp)

	for _, diag := range resp.Diagnostics {
		t.Fatalf("Create() diagnostic: %s - %s", diag.Summary(), diag.Detail())
	}

	if svc.lastCreate == nil {
		t.Fatal("CreateNetwork was not called")
	} else if svc.lastCreate.name != "net-1" {
		t.Errorf("CreateNetwork name = %q, want %q", svc.lastCreate.name, "net-1")
	} else if svc.lastCreate.mode != domain.NetworkModeCreateUserV2 {
		t.Errorf("CreateNetwork mode = %q, want %q", svc.lastCreate.mode, "user-v2")
	} else if svc.lastCreate.gateway != "192.168.42.1/24" {
		t.Errorf("CreateNetwork gateway = %q, want %q", svc.lastCreate.gateway, "192.168.42.1/24")
	}

	var model limaProvider.NetworkModel
	if diags := resp.State.Get(context.Background(), &model); diags.HasError() {
		t.Fatalf("state Get diagnostics: %v", diags)
	}

	if model.Name.ValueString() != "net-1" {
		t.Errorf("state name = %q, want %q", model.Name.ValueString(), "net-1")
	}

	if model.Mode.ValueString() != "user-v2" {
		t.Errorf("state mode = %q, want %q", model.Mode.ValueString(), "user-v2")
	}
}

func TestNetworkCreateMissingName(t *testing.T) {
	t.Parallel()

	svc := newFakeNetworkService()
	r := newNetworkResource(t, svc)

	attrs := networkAttrs(nil)
	attrs["name"] = nil

	resp := createResponse(t, r)
	r.Create(context.Background(), createRequest(t, r, attrs), resp)

	if !resp.Diagnostics.HasError() {
		t.Error("Create() expected error for missing name, got none")
	}

	if svc.lastCreate != nil {
		t.Error("CreateNetwork should not be called without a name")
	}
}

func TestNetworkCreateServiceError(t *testing.T) {
	t.Parallel()

	svc := newFakeNetworkService()
	svc.createErr = errFakeOp
	r := newNetworkResource(t, svc)

	resp := createResponse(t, r)
	r.Create(context.Background(), createRequest(t, r, networkAttrs(nil)), resp)

	if !resp.Diagnostics.HasError() {
		t.Error("Create() expected error diagnostic, got none")
	}
}

func TestNetworkCreateNoService(t *testing.T) {
	t.Parallel()

	p := limaProvider.New(nil, "0.1.0")
	r := p.Resources(context.Background())[2]()

	resp := createResponse(t, r)
	r.Create(context.Background(), createRequest(t, r, networkAttrs(nil)), resp)

	if !resp.Diagnostics.HasError() {
		t.Error("Create() expected error diagnostic without service, got none")
	}
}

func TestNetworkRead(t *testing.T) {
	t.Parallel()

	svc := newFakeNetworkService()
	svc.networks["net-1"] = domain.Network{
		Name:      "net-1",
		Mode:      domain.NetworkModeCreateHost,
		Gateway:   "192.168.42.1/24",
		Netmask:   "255.255.255.0",
		Interface: "en0",
	}
	r := newNetworkResource(t, svc)

	resp := readResponse(t, r, networkAttrs(nil))
	r.Read(context.Background(), readRequest(t, r, networkAttrs(nil)), resp)

	for _, diag := range resp.Diagnostics {
		t.Fatalf("Read() diagnostic: %s - %s", diag.Summary(), diag.Detail())
	}

	var model limaProvider.NetworkModel
	if diags := resp.State.Get(context.Background(), &model); diags.HasError() {
		t.Fatalf("state Get diagnostics: %v", diags)
	}

	if model.Mode.ValueString() != "host" {
		t.Errorf("state mode = %q, want %q", model.Mode.ValueString(), "host")
	}

	if model.Netmask.ValueString() != "255.255.255.0" {
		t.Errorf("state netmask = %q, want %q", model.Netmask.ValueString(), "255.255.255.0")
	}

	if model.Interface.ValueString() != "en0" {
		t.Errorf("state interface = %q, want %q", model.Interface.ValueString(), "en0")
	}

	if model.ID.ValueString() != "net-1" {
		t.Errorf("state id = %q, want %q", model.ID.ValueString(), "net-1")
	}
}

func TestNetworkReadNotFound(t *testing.T) {
	t.Parallel()

	svc := newFakeNetworkService()
	r := newNetworkResource(t, svc)

	resp := readResponse(t, r, networkAttrs(nil))
	r.Read(context.Background(), readRequest(t, r, networkAttrs(nil)), resp)

	if resp.Diagnostics.HasError() {
		t.Errorf("Read() should not report error for not-found network, got %v", resp.Diagnostics)
	}
}

func TestNetworkReadError(t *testing.T) {
	t.Parallel()

	svc := newFakeNetworkService()
	svc.listErr = errFakeOp
	r := newNetworkResource(t, svc)

	resp := readResponse(t, r, networkAttrs(nil))
	r.Read(context.Background(), readRequest(t, r, networkAttrs(nil)), resp)

	if !resp.Diagnostics.HasError() {
		t.Error("Read() expected error diagnostic, got none")
	}
}

func TestNetworkUpdate(t *testing.T) {
	t.Parallel()

	svc := newFakeNetworkService()
	svc.networks["net-1"] = domain.Network{Name: "net-1", Mode: domain.NetworkModeCreateHost, Netmask: "255.255.255.0"}
	r := newNetworkResource(t, svc)

	planAttrs := networkAttrs(nil)
	stateAttrs := networkAttrs(nil)

	resp := updateResponse(t, r)
	r.Update(context.Background(), updateRequest(t, r, planAttrs, stateAttrs), resp)

	for _, diag := range resp.Diagnostics {
		t.Fatalf("Update() diagnostic: %s - %s", diag.Summary(), diag.Detail())
	}

	var model limaProvider.NetworkModel
	if diags := resp.State.Get(context.Background(), &model); diags.HasError() {
		t.Fatalf("state Get diagnostics: %v", diags)
	}

	if model.ID.ValueString() != "net-1" {
		t.Errorf("state id = %q, want %q", model.ID.ValueString(), "net-1")
	}
}

func TestNetworkUpdateNoService(t *testing.T) {
	t.Parallel()

	p := limaProvider.New(nil, "0.1.0")
	r := p.Resources(context.Background())[2]()

	resp := updateResponse(t, r)
	r.Update(context.Background(), updateRequest(t, r, networkAttrs(nil), networkAttrs(nil)), resp)

	if !resp.Diagnostics.HasError() {
		t.Error("Update() expected error diagnostic without service, got none")
	}
}

func TestNetworkDelete(t *testing.T) {
	t.Parallel()

	svc := newFakeNetworkService()
	svc.networks["net-1"] = domain.Network{Name: "net-1"}
	r := newNetworkResource(t, svc)

	resp := deleteResponse(t, r)
	r.Delete(context.Background(), deleteRequest(t, r, networkAttrs(nil)), resp)

	for _, diag := range resp.Diagnostics {
		t.Fatalf("Delete() diagnostic: %s - %s", diag.Summary(), diag.Detail())
	}

	if _, ok := svc.networks["net-1"]; ok {
		t.Error("network should have been deleted")
	}
}

func TestNetworkDeleteNotFound(t *testing.T) {
	t.Parallel()

	svc := newFakeNetworkService()
	r := newNetworkResource(t, svc)

	resp := deleteResponse(t, r)
	r.Delete(context.Background(), deleteRequest(t, r, networkAttrs(nil)), resp)

	if resp.Diagnostics.HasError() {
		t.Errorf("Delete() should be silent when network is gone, got %v", resp.Diagnostics)
	}
}

func TestNetworkDeleteError(t *testing.T) {
	t.Parallel()

	svc := newFakeNetworkService()
	svc.deleteErr = errFakeOp
	r := newNetworkResource(t, svc)

	resp := deleteResponse(t, r)
	r.Delete(context.Background(), deleteRequest(t, r, networkAttrs(nil)), resp)

	if !resp.Diagnostics.HasError() {
		t.Error("Delete() expected error diagnostic, got none")
	}
}

func TestNetworkDeleteNoService(t *testing.T) {
	t.Parallel()

	p := limaProvider.New(nil, "0.1.0")
	r := p.Resources(context.Background())[2]()

	resp := deleteResponse(t, r)
	r.Delete(context.Background(), deleteRequest(t, r, networkAttrs(nil)), resp)

	if !resp.Diagnostics.HasError() {
		t.Error("Delete() expected error diagnostic without service, got none")
	}
}

func TestNetworkImportState(t *testing.T) {
	t.Parallel()

	svc := newFakeNetworkService()
	r := newNetworkResource(t, svc)

	resp := importResponse(t, r)
	r.(resource.ResourceWithImportState).ImportState(context.Background(), resource.ImportStateRequest{ID: "net-imported"}, resp)

	for _, diag := range resp.Diagnostics {
		t.Fatalf("ImportState() diagnostic: %s - %s", diag.Summary(), diag.Detail())
	}

	var model limaProvider.NetworkModel
	if diags := resp.State.Get(context.Background(), &model); diags.HasError() {
		t.Fatalf("state Get diagnostics: %v", diags)
	}

	if model.ID.ValueString() != "net-imported" {
		t.Errorf("state id = %q, want %q", model.ID.ValueString(), "net-imported")
	}

	if model.Name.ValueString() != "net-imported" {
		t.Errorf("state name = %q, want %q", model.Name.ValueString(), "net-imported")
	}
}
