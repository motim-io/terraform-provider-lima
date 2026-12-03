package provider_test

import (
	"context"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/resource"

	"github.com/motim/terraform-provider-lima/internal/domain"
	limaProvider "github.com/motim/terraform-provider-lima/internal/provider"
)

func newInstanceResource(t *testing.T, svc *fakeInstanceService) resource.Resource {
	t.Helper()

	p := limaProvider.New(nil, "0.1.0")
	factory := p.Resources(context.Background())[0]
	r := factory()
	client := &limaProvider.Client{Instance: svc}
	configureResource(t, r, client)

	return r
}

func newConfiguredInstanceResource(t *testing.T, svc *fakeInstanceService) resource.Resource {
	t.Helper()
	return newInstanceResource(t, svc)
}

func instanceAttrs(overrides map[string]any) map[string]any {
	attrs := map[string]any{
		"name":    "inst-1",
		"template": "template:ubuntu",
		"cpus":    4,
		"memory":  "4GiB",
	}

	for k, v := range overrides {
		attrs[k] = v
	}

	return attrs
}

func TestInstanceMetadata(t *testing.T) {
	t.Parallel()

	p := limaProvider.New(nil, "0.1.0")
	r := p.Resources(context.Background())[0]()

	var resp resource.MetadataResponse
	r.Metadata(context.Background(), resource.MetadataRequest{ProviderTypeName: "lima"}, &resp)

	if resp.TypeName != "lima_instance" {
		t.Errorf("TypeName = %q, want %q", resp.TypeName, "lima_instance")
	}
}

func TestInstanceSchema(t *testing.T) {
	t.Parallel()

	p := limaProvider.New(nil, "0.1.0")
	r := p.Resources(context.Background())[0]()

	var resp resource.SchemaResponse
	r.Schema(context.Background(), resource.SchemaRequest{}, &resp)

	for _, name := range []string{"name", "template", "config", "images", "cpus", "memory", "disk", "arch", "vm_type", "containerd_mode", "mount_type", "network_mode", "protected", "autostart", "plain", "status", "hostname", "dir", "ssh_address", "ssh_config_file", "ssh_local_port", "message"} {
		if _, ok := resp.Schema.Attributes[name]; !ok {
			t.Errorf("schema missing attribute %q", name)
		}
	}
}

func TestInstanceConfigure(t *testing.T) {
	t.Parallel()

	svc := newFakeInstanceService()
	r := newConfiguredInstanceResource(t, svc)

	if r == nil {
		t.Fatal("Configure returned nil resource")
	}
}

func TestInstanceCreate(t *testing.T) {
	t.Parallel()

	svc := newFakeInstanceService()
	r := newInstanceResource(t, svc)

	resp := createResponse(t, r)
	r.Create(context.Background(), createRequest(t, r, instanceAttrs(nil)), resp)

	for _, diag := range resp.Diagnostics {
		t.Fatalf("Create() diagnostic: %s - %s", diag.Summary(), diag.Detail())
	}

	if svc.createCfg == nil {
		t.Error("CreateInstance was not called")
	} else if svc.createCfg.Template != "template:ubuntu" {
		t.Errorf("CreateInstance config template = %q, want %q", svc.createCfg.Template, "template:ubuntu")
	} else if svc.createCfg.CPUs != 4 {
		t.Errorf("CreateInstance config CPUs = %d, want 4", svc.createCfg.CPUs)
	} else if svc.createCfg.Memory != "4GiB" {
		t.Errorf("CreateInstance config memory = %q, want %q", svc.createCfg.Memory, "4GiB")
	}

	var model limaProvider.InstanceModel
	diags := resp.State.Get(context.Background(), &model)
	if diags.HasError() {
		t.Fatalf("state Get diagnostics: %v", diags)
	}

	if model.Name.ValueString() != "inst-1" {
		t.Errorf("state name = %q, want %q", model.Name.ValueString(), "inst-1")
	}

	if model.Status.ValueString() != "Running" {
		t.Errorf("state status = %q, want %q (refresh should fill it)", model.Status.ValueString(), "Running")
	}
}

func TestInstanceCreateWithImages(t *testing.T) {
	t.Parallel()

	svc := newFakeInstanceService()
	r := newInstanceResource(t, svc)

	images := []any{
		map[string]any{
			"location": "https://example.com/image.qcow2",
			"arch":     "aarch64",
			"digest":   "sha256:abc123",
		},
	}

	attrs := instanceAttrs(map[string]any{
		"template": nil,
		"images":   images,
	})

	resp := createResponse(t, r)
	r.Create(context.Background(), createRequest(t, r, attrs), resp)

	for _, diag := range resp.Diagnostics {
		t.Fatalf("Create() diagnostic: %s - %s", diag.Summary(), diag.Detail())
	}

	if svc.createCfg == nil {
		t.Fatal("CreateInstance was not called")
	}

	if len(svc.createCfg.Images) != 1 {
		t.Fatalf("config images length = %d, want 1", len(svc.createCfg.Images))
	}

	if svc.createCfg.Images[0].Location != "https://example.com/image.qcow2" {
		t.Errorf("image location = %q, want %q", svc.createCfg.Images[0].Location, "https://example.com/image.qcow2")
	}

	if svc.createCfg.Images[0].Arch != domain.Arch("aarch64") {
		t.Errorf("image arch = %q, want %q", svc.createCfg.Images[0].Arch, "aarch64")
	}

	if svc.createCfg.Images[0].Digest != "sha256:abc123" {
		t.Errorf("image digest = %q, want %q", svc.createCfg.Images[0].Digest, "sha256:abc123")
	}
}

func TestInstanceCreateMissingName(t *testing.T) {
	t.Parallel()

	svc := newFakeInstanceService()
	r := newInstanceResource(t, svc)

	attrs := instanceAttrs(nil)
	attrs["name"] = nil

	resp := createResponse(t, r)
	r.Create(context.Background(), createRequest(t, r, attrs), resp)

	if !resp.Diagnostics.HasError() {
		t.Error("Create() expected error for missing name, got none")
	}

	if svc.createCfg != nil {
		t.Error("CreateInstance should not be called without a name")
	}
}

func TestInstanceCreateMissingSource(t *testing.T) {
	t.Parallel()

	svc := newFakeInstanceService()
	r := newInstanceResource(t, svc)

	attrs := instanceAttrs(nil)
	attrs["template"] = nil
	attrs["config"] = nil

	resp := createResponse(t, r)
	r.Create(context.Background(), createRequest(t, r, attrs), resp)

	if !resp.Diagnostics.HasError() {
		t.Error("Create() expected error for missing template/config/images, got none")
	}
}

func TestInstanceCreateTemplateImagesConflict(t *testing.T) {
	t.Parallel()

	svc := newFakeInstanceService()
	r := newInstanceResource(t, svc)

	attrs := instanceAttrs(map[string]any{
		"images": []any{
			map[string]any{"location": "https://example.com/image.qcow2"},
		},
	})

	resp := createResponse(t, r)
	r.Create(context.Background(), createRequest(t, r, attrs), resp)

	if !resp.Diagnostics.HasError() {
		t.Error("Create() expected conflict error for template+images, got none")
	}
}

func TestInstanceCreateServiceError(t *testing.T) {
	t.Parallel()

	svc := newFakeInstanceService()
	svc.createErr = errFakeOp
	r := newInstanceResource(t, svc)

	resp := createResponse(t, r)
	r.Create(context.Background(), createRequest(t, r, instanceAttrs(nil)), resp)

	if !resp.Diagnostics.HasError() {
		t.Error("Create() expected error diagnostic, got none")
	}
}

func TestInstanceCreateNoService(t *testing.T) {
	t.Parallel()

	p := limaProvider.New(nil, "0.1.0")
	r := p.Resources(context.Background())[0]()

	resp := createResponse(t, r)
	r.Create(context.Background(), createRequest(t, r, instanceAttrs(nil)), resp)

	if !resp.Diagnostics.HasError() {
		t.Error("Create() expected error diagnostic without service, got none")
	}
}

func TestInstanceRead(t *testing.T) {
	t.Parallel()

	svc := newFakeInstanceService()
	ported := 22
	svc.instances["inst-1"] = domain.Instance{
		Name:           "inst-1",
		Status:         "Running",
		Hostname:       "testhost",
		Dir:            "/tmp/lima/data/inst-1",
		SSHAddress:     "192.168.0.2",
		SSHConfigFile:  "/tmp/ssh-config",
		SSHLocalPort:   &ported,
		Protected:      true,
		Message:        "ok",
		CPUs:           4,
		Memory:         4 * 1024 * 1024 * 1024,
		Disk:           50 * 1024 * 1024 * 1024,
		Type:           domain.InstanceTypeVZ,
		Arch:           domain.ArchAARCH64,
	}
	r := newInstanceResource(t, svc)

	attrs := instanceAttrs(map[string]any{})
	attrs["status"] = "Stopped"

	resp := readResponse(t, r, attrs)
	r.Read(context.Background(), readRequest(t, r, attrs), resp)

	for _, diag := range resp.Diagnostics {
		t.Fatalf("Read() diagnostic: %s - %s", diag.Summary(), diag.Detail())
	}

	var model limaProvider.InstanceModel
	if diags := resp.State.Get(context.Background(), &model); diags.HasError() {
		t.Fatalf("state Get diagnostics: %v", diags)
	}

	if model.Status.ValueString() != "Running" {
		t.Errorf("state status = %q, want %q", model.Status.ValueString(), "Running")
	}

	if model.Hostname.ValueString() != "testhost" {
		t.Errorf("state hostname = %q, want %q", model.Hostname.ValueString(), "testhost")
	}

	if model.Dir.ValueString() != "/tmp/lima/data/inst-1" {
		t.Errorf("state dir = %q, want %q", model.Dir.ValueString(), "/tmp/lima/data/inst-1")
	}

	if model.SSHLocalPort.ValueInt64() != 22 {
		t.Errorf("state ssh_local_port = %d, want 22", model.SSHLocalPort.ValueInt64())
	}

	if model.Message.ValueString() != "ok" {
		t.Errorf("state message = %q, want %q", model.Message.ValueString(), "ok")
	}

	if !model.Protected.ValueBool() {
		t.Error("state protected = false, want true")
	}

	if model.ID.ValueString() != "inst-1" {
		t.Errorf("state id = %q, want %q", model.ID.ValueString(), "inst-1")
	}
}

func TestInstanceReadNotFound(t *testing.T) {
	t.Parallel()

	svc := newFakeInstanceService()
	r := newInstanceResource(t, svc)

	attrs := instanceAttrs(nil)

	resp := readResponse(t, r, attrs)
	r.Read(context.Background(), readRequest(t, r, attrs), resp)

	if resp.Diagnostics.HasError() {
		t.Errorf("Read() should not report error for not-found instance, got %v", resp.Diagnostics)
	}
}

func TestInstanceReadError(t *testing.T) {
	t.Parallel()

	svc := newFakeInstanceService()
	svc.listErr = errFakeOp
	r := newInstanceResource(t, svc)

	attrs := instanceAttrs(nil)

	resp := readResponse(t, r, attrs)
	r.Read(context.Background(), readRequest(t, r, attrs), resp)

	if !resp.Diagnostics.HasError() {
		t.Error("Read() expected error diagnostic, got none")
	}
}

func TestInstanceDelete(t *testing.T) {
	t.Parallel()

	svc := newFakeInstanceService()
	svc.instances["inst-1"] = domain.Instance{Name: "inst-1", Status: "Running"}
	r := newInstanceResource(t, svc)

	resp := deleteResponse(t, r)
	r.Delete(context.Background(), deleteRequest(t, r, instanceAttrs(nil)), resp)

	for _, diag := range resp.Diagnostics {
		t.Fatalf("Delete() diagnostic: %s - %s", diag.Summary(), diag.Detail())
	}

	if _, ok := svc.instances["inst-1"]; ok {
		t.Error("instance should have been deleted")
	}
}

func TestInstanceDeleteNotFound(t *testing.T) {
	t.Parallel()

	svc := newFakeInstanceService()
	r := newInstanceResource(t, svc)

	resp := deleteResponse(t, r)
	r.Delete(context.Background(), deleteRequest(t, r, instanceAttrs(nil)), resp)

	if resp.Diagnostics.HasError() {
		t.Errorf("Delete() should be silent when instance is gone, got %v", resp.Diagnostics)
	}
}

func TestInstanceDeleteError(t *testing.T) {
	t.Parallel()

	svc := newFakeInstanceService()
	svc.deleteErr = errFakeOp
	r := newInstanceResource(t, svc)

	resp := deleteResponse(t, r)
	r.Delete(context.Background(), deleteRequest(t, r, instanceAttrs(nil)), resp)

	if !resp.Diagnostics.HasError() {
		t.Error("Delete() expected error diagnostic, got none")
	}
}

func TestInstanceDeleteNoService(t *testing.T) {
	t.Parallel()

	p := limaProvider.New(nil, "0.1.0")
	r := p.Resources(context.Background())[0]()

	resp := deleteResponse(t, r)
	r.Delete(context.Background(), deleteRequest(t, r, instanceAttrs(nil)), resp)

	if !resp.Diagnostics.HasError() {
		t.Error("Delete() expected error diagnostic without service, got none")
	}
}

func TestInstanceImportState(t *testing.T) {
	t.Parallel()

	svc := newFakeInstanceService()
	r := newInstanceResource(t, svc)

	resp := importResponse(t, r)
	r.(resource.ResourceWithImportState).ImportState(context.Background(), resource.ImportStateRequest{ID: "inst-imported"}, resp)

	for _, diag := range resp.Diagnostics {
		t.Fatalf("ImportState() diagnostic: %s - %s", diag.Summary(), diag.Detail())
	}

	var model limaProvider.InstanceModel
	if diags := resp.State.Get(context.Background(), &model); diags.HasError() {
		t.Fatalf("state Get diagnostics: %v", diags)
	}

	if model.ID.ValueString() != "inst-imported" {
		t.Errorf("state id = %q, want %q", model.ID.ValueString(), "inst-imported")
	}

	if model.Name.ValueString() != "inst-imported" {
		t.Errorf("state name = %q, want %q", model.Name.ValueString(), "inst-imported")
	}
}

func TestInstanceUpdate(t *testing.T) {
	t.Parallel()

	svc := newFakeInstanceService()
	svc.instances["inst-1"] = domain.Instance{Name: "inst-1", Status: "Running", CPUs: 4, Memory: 4 * 1024 * 1024 * 1024}
	r := newInstanceResource(t, svc)

	planAttrs := instanceAttrs(map[string]any{"cpus": 8})
	stateAttrs := instanceAttrs(map[string]any{})

	resp := updateResponse(t, r)
	r.Update(context.Background(), updateRequest(t, r, planAttrs, stateAttrs), resp)

	for _, diag := range resp.Diagnostics {
		t.Fatalf("Update() diagnostic: %s - %s", diag.Summary(), diag.Detail())
	}

	if svc.editCfg == nil {
		t.Error("EditInstance was not called")
	} else if svc.editCfg.CPUs != 8 {
		t.Errorf("EditInstance config CPUs = %d, want 8", svc.editCfg.CPUs)
	}
}

func TestInstanceUpdateNoEdit(t *testing.T) {
	t.Parallel()

	svc := newFakeInstanceService()
	svc.instances["inst-1"] = domain.Instance{Name: "inst-1", Status: "Running"}
	r := newInstanceResource(t, svc)

	planAttrs := instanceAttrs(nil)
	stateAttrs := instanceAttrs(nil)

	resp := updateResponse(t, r)
	r.Update(context.Background(), updateRequest(t, r, planAttrs, stateAttrs), resp)

	for _, diag := range resp.Diagnostics {
		t.Fatalf("Update() diagnostic: %s - %s", diag.Summary(), diag.Detail())
	}

	if svc.editCfg != nil {
		t.Error("EditInstance should not be called when nothing changed")
	}

	for _, call := range svc.calls {
		if call == "EditInstance" {
			t.Error("EditInstance should not be called when nothing changed")
		}
	}
}

func TestInstanceUpdateProtection(t *testing.T) {
	t.Parallel()

	svc := newFakeInstanceService()
	svc.instances["inst-1"] = domain.Instance{Name: "inst-1", Status: "Running", Protected: false}
	r := newInstanceResource(t, svc)

	planAttrs := instanceAttrs(map[string]any{"protected": true})
	stateAttrs := instanceAttrs(map[string]any{"protected": false})

	resp := updateResponse(t, r)
	r.Update(context.Background(), updateRequest(t, r, planAttrs, stateAttrs), resp)

	for _, diag := range resp.Diagnostics {
		t.Fatalf("Update() diagnostic: %s - %s", diag.Summary(), diag.Detail())
	}

	if _, ok := svc.instances["inst-1"]; !ok {
		t.Error("instance should still exist")
	} else if !svc.instances["inst-1"].Protected {
		t.Error("ProtectInstance should have run")
	}
}

func TestInstanceUpdateProtectionError(t *testing.T) {
	t.Parallel()

	svc := newFakeInstanceService()
	svc.protectErr = errFakeOp
	svc.instances["inst-1"] = domain.Instance{Name: "inst-1", Status: "Running", Protected: false}
	r := newInstanceResource(t, svc)

	planAttrs := instanceAttrs(map[string]any{"protected": true})
	stateAttrs := instanceAttrs(map[string]any{"protected": false})

	resp := updateResponse(t, r)
	r.Update(context.Background(), updateRequest(t, r, planAttrs, stateAttrs), resp)

	if !resp.Diagnostics.HasError() {
		t.Error("Update() expected protection error diagnostic, got none")
	}
}

func TestInstanceUpdateUnprotect(t *testing.T) {
	t.Parallel()

	svc := newFakeInstanceService()
	svc.instances["inst-1"] = domain.Instance{Name: "inst-1", Status: "Running", Protected: true}
	r := newInstanceResource(t, svc)

	planAttrs := instanceAttrs(map[string]any{"protected": false})
	stateAttrs := instanceAttrs(map[string]any{"protected": true})

	resp := updateResponse(t, r)
	r.Update(context.Background(), updateRequest(t, r, planAttrs, stateAttrs), resp)

	for _, diag := range resp.Diagnostics {
		t.Fatalf("Update() diagnostic: %s - %s", diag.Summary(), diag.Detail())
	}

	if svc.instances["inst-1"].Protected {
		t.Error("UnprotectInstance should have run")
	}
}

func TestInstanceUpdateAutostart(t *testing.T) {
	t.Parallel()

	svc := newFakeInstanceService()
	svc.instances["inst-1"] = domain.Instance{Name: "inst-1", Status: "Running"}
	r := newInstanceResource(t, svc)

	planAttrs := instanceAttrs(map[string]any{"autostart": true})
	stateAttrs := instanceAttrs(map[string]any{"autostart": false})

	resp := updateResponse(t, r)
	r.Update(context.Background(), updateRequest(t, r, planAttrs, stateAttrs), resp)

	for _, diag := range resp.Diagnostics {
		t.Fatalf("Update() diagnostic: %s - %s", diag.Summary(), diag.Detail())
	}

	var found bool
	for _, call := range svc.calls {
		if call == "EnableAutostart" {
			found = true
		}
	}

	if !found {
		t.Error("EnableAutostart should have been called")
	}
}

func TestInstanceUpdateAutostartError(t *testing.T) {
	t.Parallel()

	svc := newFakeInstanceService()
	svc.enableAutostartErr = errFakeOp
	svc.instances["inst-1"] = domain.Instance{Name: "inst-1", Status: "Running"}
	r := newInstanceResource(t, svc)

	planAttrs := instanceAttrs(map[string]any{"autostart": true})
	stateAttrs := instanceAttrs(map[string]any{"autostart": false})

	resp := updateResponse(t, r)
	r.Update(context.Background(), updateRequest(t, r, planAttrs, stateAttrs), resp)

	if !resp.Diagnostics.HasError() {
		t.Error("Update() expected autostart error diagnostic, got none")
	}
}

func TestInstanceUpdateAutostartDisable(t *testing.T) {
	t.Parallel()

	svc := newFakeInstanceService()
	svc.instances["inst-1"] = domain.Instance{Name: "inst-1", Status: "Running"}
	r := newInstanceResource(t, svc)

	planAttrs := instanceAttrs(map[string]any{"autostart": false})
	stateAttrs := instanceAttrs(map[string]any{"autostart": true})

	resp := updateResponse(t, r)
	r.Update(context.Background(), updateRequest(t, r, planAttrs, stateAttrs), resp)

	for _, diag := range resp.Diagnostics {
		t.Fatalf("Update() diagnostic: %s - %s", diag.Summary(), diag.Detail())
	}

	var found bool
	for _, call := range svc.calls {
		if call == "DisableAutostart" {
			found = true
		}
	}

	if !found {
		t.Error("DisableAutostart should have been called")
	}
}

func TestInstanceUpdateAutostartDisableError(t *testing.T) {
	t.Parallel()

	svc := newFakeInstanceService()
	svc.disableAutostartErr = errFakeOp
	svc.instances["inst-1"] = domain.Instance{Name: "inst-1", Status: "Running"}
	r := newInstanceResource(t, svc)

	planAttrs := instanceAttrs(map[string]any{"autostart": false})
	stateAttrs := instanceAttrs(map[string]any{"autostart": true})

	resp := updateResponse(t, r)
	r.Update(context.Background(), updateRequest(t, r, planAttrs, stateAttrs), resp)

	if !resp.Diagnostics.HasError() {
		t.Error("Update() expected autostart disable error diagnostic, got none")
	}
}

func TestInstanceUpdateEditError(t *testing.T) {
	t.Parallel()

	svc := newFakeInstanceService()
	svc.editErr = errFakeOp
	svc.instances["inst-1"] = domain.Instance{Name: "inst-1", Status: "Running", CPUs: 4}
	r := newInstanceResource(t, svc)

	planAttrs := instanceAttrs(map[string]any{"cpus": 8})
	stateAttrs := instanceAttrs(map[string]any{})

	resp := updateResponse(t, r)
	r.Update(context.Background(), updateRequest(t, r, planAttrs, stateAttrs), resp)

	if !resp.Diagnostics.HasError() {
		t.Error("Update() expected edit error diagnostic, got none")
	}
}

func TestInstanceUpdateNoService(t *testing.T) {
	t.Parallel()

	p := limaProvider.New(nil, "0.1.0")
	r := p.Resources(context.Background())[0]()

	planAttrs := instanceAttrs(nil)
	stateAttrs := instanceAttrs(nil)

	resp := updateResponse(t, r)
	r.Update(context.Background(), updateRequest(t, r, planAttrs, stateAttrs), resp)

	if !resp.Diagnostics.HasError() {
		t.Error("Update() expected error diagnostic without service, got none")
	}
}

func TestInstanceCreateAfterCreateRefreshFailure(t *testing.T) {
	t.Parallel()

	svc := newFakeInstanceService()
	svc.listErr = errFakeOp // refresh must silently no-op
	r := newInstanceResource(t, svc)

	resp := createResponse(t, r)
	r.Create(context.Background(), createRequest(t, r, instanceAttrs(nil)), resp)

	for _, diag := range resp.Diagnostics {
		t.Fatalf("Create() diagnostic: %s - %s", diag.Summary(), diag.Detail())
	}

	var model limaProvider.InstanceModel
	if diags := resp.State.Get(context.Background(), &model); diags.HasError() {
		t.Fatalf("state Get diagnostics: %v", diags)
	}

	if model.Name.ValueString() != "inst-1" {
		t.Errorf("state name = %q, want %q (plan values should survive refresh failure)", model.Name.ValueString(), "inst-1")
	}
}
