package provider_test

import (
	"context"
	"maps"
	"slices"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/resource"

	"github.com/motim/terraform-provider-lima/internal/domain"
	"github.com/motim/terraform-provider-lima/internal/helpers"
	limaProvider "github.com/motim/terraform-provider-lima/internal/provider"
)

func instanceAttrs(overrides map[string]any) map[string]any {
	attrs := map[string]any{
		attrName:     instanceName,
		attrTemplate: instanceTemplate,
		attrCPUs:     4,
		"memory":     instanceMemoryFlag,
	}

	maps.Copy(attrs, overrides)

	return attrs
}

func TestInstanceMetadata(t *testing.T) {
	t.Parallel()

	p := limaProvider.New(nil, "0.1.0")
	res := p.Resources(context.Background())[0]()

	var resp resource.MetadataResponse
	res.Metadata(context.Background(), resource.MetadataRequest{ProviderTypeName: providerTypeName}, &resp)

	if resp.TypeName != "lima_instance" {
		t.Errorf("TypeName = %q, want %q", resp.TypeName, "lima_instance")
	}
}

func TestInstanceSchema(t *testing.T) {
	t.Parallel()

	p := limaProvider.New(nil, "0.1.0")
	res := p.Resources(context.Background())[0]()

	var resp resource.SchemaResponse
	res.Schema(context.Background(), resource.SchemaRequest{}, &resp)

	for _, name := range []string{
		attrName, attrTemplate, "config", attrImages, attrCPUs, "memory", "disk", imageAttrArch,
		attrVMType, "mount_type", attrProtected, attrAutostart,
		"plain", "status", "hostname", "dir", "ssh_address", "ssh_config_file", "ssh_local_port", "message",
	} {
		if _, ok := resp.Schema.Attributes[name]; !ok {
			t.Errorf("schema missing attribute %q", name)
		}
	}
}

func TestInstanceConfigure(t *testing.T) {
	t.Parallel()

	svc := newFakeInstanceService()
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[0]()
	configureResource(t, res, newInstanceClient(svc))

	if res == nil {
		t.Fatal("Configure returned nil resource")
	}
}

func TestInstanceCreate(t *testing.T) {
	t.Parallel()

	svc := newFakeInstanceService()
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[0]()
	configureResource(t, res, newInstanceClient(svc))

	resp := createResponse(t, res)
	res.Create(context.Background(), createRequest(t, res, instanceAttrs(nil)), resp)

	for _, diag := range resp.Diagnostics {
		t.Fatalf("Create() diagnostic: %s - %s", diag.Summary(), diag.Detail())
	}

	switch {
	case svc.createCfg == nil:
		t.Error("CreateInstance was not called")
	case svc.createCfg.Template != instanceTemplate:
		t.Errorf("CreateInstance config template = %q, want %q", svc.createCfg.Template, instanceTemplate)
	case svc.createCfg.CPUs != 4:
		t.Errorf("CreateInstance config CPUs = %d, want 4", svc.createCfg.CPUs)
	case svc.createCfg.Memory != instanceMemoryFlag:
		t.Errorf("CreateInstance config memory = %q, want %q", svc.createCfg.Memory, instanceMemoryFlag)
	}

	var model limaProvider.InstanceModel

	diags := resp.State.Get(context.Background(), &model)
	if diags.HasError() {
		t.Fatalf("state Get diagnostics: %v", diags)
	}

	if model.Name.ValueString() != instanceName {
		t.Errorf("state name = %q, want %q", model.Name.ValueString(), instanceName)
	}

	if model.Status.ValueString() != instanceStatus {
		t.Errorf("state status = %q, want %q (refresh should fill it)", model.Status.ValueString(), instanceStatus)
	}
}

func TestInstanceCreateWithImages(t *testing.T) {
	t.Parallel()

	svc := newFakeInstanceService()
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[0]()
	configureResource(t, res, newInstanceClient(svc))

	images := []any{
		map[string]any{
			imageAttrLocation: imageURL,
			imageAttrArch:     archAarch64,
			imageAttrDigest:   imageDigest,
		},
	}

	attrs := instanceAttrs(map[string]any{
		attrTemplate: nil,
		attrImages:   images,
	})

	resp := createResponse(t, res)
	res.Create(context.Background(), createRequest(t, res, attrs), resp)

	for _, diag := range resp.Diagnostics {
		t.Fatalf("Create() diagnostic: %s - %s", diag.Summary(), diag.Detail())
	}

	if svc.createCfg == nil {
		t.Fatal("CreateInstance was not called")
	}

	if len(svc.createCfg.Images) != 1 {
		t.Fatalf("config images length = %d, want 1", len(svc.createCfg.Images))
	}

	if svc.createCfg.Images[0].Location != imageURL {
		t.Errorf("image location = %q, want %q", svc.createCfg.Images[0].Location, imageURL)
	}

	if svc.createCfg.Images[0].Arch != domain.Arch(archAarch64) {
		t.Errorf("image arch = %q, want %q", svc.createCfg.Images[0].Arch, archAarch64)
	}

	if svc.createCfg.Images[0].Digest != imageDigest {
		t.Errorf("image digest = %q, want %q", svc.createCfg.Images[0].Digest, imageDigest)
	}
}

func TestInstanceCreateMissingName(t *testing.T) {
	t.Parallel()

	svc := newFakeInstanceService()
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[0]()
	configureResource(t, res, newInstanceClient(svc))

	attrs := instanceAttrs(nil)
	attrs[attrName] = nil

	resp := createResponse(t, res)
	res.Create(context.Background(), createRequest(t, res, attrs), resp)

	if !resp.Diagnostics.HasError() {
		t.Error("Create() expected error for missing name, got none")
	}

	if svc.createCfg != nil {
		t.Error("CreateInstance should not be called without a name")
	}
}

func TestInstanceCreateWhitespaceName(t *testing.T) {
	t.Parallel()

	svc := newFakeInstanceService()
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[0]()
	configureResource(t, res, newInstanceClient(svc))

	attrs := instanceAttrs(nil)
	attrs[attrName] = "   "

	resp := createResponse(t, res)
	res.Create(context.Background(), createRequest(t, res, attrs), resp)

	if !resp.Diagnostics.HasError() {
		t.Error("Create() expected error for whitespace name, got none")
	}

	if svc.createCfg != nil {
		t.Error("CreateInstance should not be called with a whitespace name")
	}
}

func TestInstanceCreateMissingSource(t *testing.T) {
	t.Parallel()

	svc := newFakeInstanceService()
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[0]()
	configureResource(t, res, newInstanceClient(svc))

	attrs := instanceAttrs(nil)
	attrs[attrTemplate] = nil
	attrs["config"] = nil

	resp := createResponse(t, res)
	res.Create(context.Background(), createRequest(t, res, attrs), resp)

	if !resp.Diagnostics.HasError() {
		t.Error("Create() expected error for missing template/config/images, got none")
	}
}

func TestInstanceCreateTemplateImagesConflict(t *testing.T) {
	t.Parallel()

	svc := newFakeInstanceService()
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[0]()
	configureResource(t, res, newInstanceClient(svc))

	attrs := instanceAttrs(map[string]any{
		attrImages: []any{
			map[string]any{imageAttrLocation: imageURL},
		},
	})

	resp := createResponse(t, res)
	res.Create(context.Background(), createRequest(t, res, attrs), resp)

	if !resp.Diagnostics.HasError() {
		t.Error("Create() expected conflict error for template+images, got none")
	}
}

func TestInstanceCreateCloneFrom(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	svc := newFakeInstanceService()
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[0]()
	configureResource(t, res, newInstanceClient(svc))

	attrs := instanceAttrs(map[string]any{
		attrTemplate: nil,
		"clone_from": "source-instance",
		attrCPUs:     8,
	})

	resp := createResponse(t, res)
	res.Create(context.Background(), createRequest(t, res, attrs), resp)

	for _, diag := range resp.Diagnostics {
		t.Fatalf("Create() diagnostic: %s - %s", diag.Summary(), diag.Detail())
	}

	// Verify clone was called (CloneInstance records in calls).
	if !slices.Contains(svc.calls, "CloneInstance") {
		t.Error("CloneInstance was not called for clone_from")
	}
}

func TestInstanceCreateCloneFromConflict(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	svc := newFakeInstanceService()
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[0]()
	configureResource(t, res, newInstanceClient(svc))

	// clone_from + template should conflict.
	attrs := instanceAttrs(map[string]any{
		"clone_from": "source-instance",
	})

	resp := createResponse(t, res)
	res.Create(context.Background(), createRequest(t, res, attrs), resp)

	if !resp.Diagnostics.HasError() {
		t.Error("Create() expected conflict error for clone_from+template, got none")
	}
}

func TestInstanceCreateServiceError(t *testing.T) {
	t.Parallel()

	svc := newFakeInstanceService()
	svc.createErr = errFakeOp
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[0]()
	configureResource(t, res, newInstanceClient(svc))

	resp := createResponse(t, res)
	res.Create(context.Background(), createRequest(t, res, instanceAttrs(nil)), resp)

	if !resp.Diagnostics.HasError() {
		t.Error("Create() expected error diagnostic, got none")
	}
}

func TestInstanceCreateNoService(t *testing.T) {
	t.Parallel()

	p := limaProvider.New(nil, "0.1.0")
	res := p.Resources(context.Background())[0]()

	resp := createResponse(t, res)
	res.Create(context.Background(), createRequest(t, res, instanceAttrs(nil)), resp)

	if !resp.Diagnostics.HasError() {
		t.Error("Create() expected error diagnostic without service, got none")
	}
}

func TestInstanceRead(t *testing.T) {
	t.Parallel()

	svc := newFakeInstanceService()
	ported := 22
	inst := baseInstance()
	inst.SSHLocalPort = &ported
	svc.instances[instanceName] = inst
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[0]()
	configureResource(t, res, newInstanceClient(svc))

	attrs := instanceAttrs(map[string]any{})
	attrs["status"] = instanceStatusStopped

	resp := readResponse(t, res, attrs)
	res.Read(context.Background(), readRequest(t, res, attrs), resp)

	for _, diag := range resp.Diagnostics {
		t.Fatalf("Read() diagnostic: %s - %s", diag.Summary(), diag.Detail())
	}

	var model limaProvider.InstanceModel
	if diags := resp.State.Get(context.Background(), &model); diags.HasError() {
		t.Fatalf("state Get diagnostics: %v", diags)
	}

	if model.Status.ValueString() != instanceStatus {
		t.Errorf("state status = %q, want %q", model.Status.ValueString(), instanceStatus)
	}

	if model.Hostname.ValueString() != instanceHostname {
		t.Errorf("state hostname = %q, want %q", model.Hostname.ValueString(), instanceHostname)
	}

	if model.Dir.ValueString() != instanceDir {
		t.Errorf("state dir = %q, want %q", model.Dir.ValueString(), instanceDir)
	}

	if !model.Protected.ValueBool() {
		t.Error("state protected = false, want true")
	}

	if model.ID.ValueString() != instanceName {
		t.Errorf("state id = %q, want %q", model.ID.ValueString(), instanceName)
	}
}

func TestInstanceReadSSHAndMessage(t *testing.T) {
	t.Parallel()

	svc := newFakeInstanceService()
	ported := 22
	inst := baseInstance()
	inst.SSHLocalPort = &ported
	svc.instances[instanceName] = inst
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[0]()
	configureResource(t, res, newInstanceClient(svc))

	attrs := instanceAttrs(map[string]any{})
	attrs["status"] = instanceStatusStopped

	resp := readResponse(t, res, attrs)
	res.Read(context.Background(), readRequest(t, res, attrs), resp)

	for _, diag := range resp.Diagnostics {
		t.Fatalf("Read() diagnostic: %s - %s", diag.Summary(), diag.Detail())
	}

	var model limaProvider.InstanceModel
	if diags := resp.State.Get(context.Background(), &model); diags.HasError() {
		t.Fatalf("state Get diagnostics: %v", diags)
	}

	if model.SSHLocalPort.ValueInt64() != 22 {
		t.Errorf("state ssh_local_port = %d, want 22", model.SSHLocalPort.ValueInt64())
	}

	if model.Message.ValueString() != "ok" {
		t.Errorf("state message = %q, want %q", model.Message.ValueString(), "ok")
	}
}

func TestInstanceReadNotFound(t *testing.T) {
	t.Parallel()

	svc := newFakeInstanceService()
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[0]()
	configureResource(t, res, newInstanceClient(svc))

	attrs := instanceAttrs(nil)

	resp := readResponse(t, res, attrs)
	res.Read(context.Background(), readRequest(t, res, attrs), resp)

	if resp.Diagnostics.HasError() {
		t.Errorf("Read() should not report error for not-found instance, got %v", resp.Diagnostics)
	}
}

func TestInstanceReadError(t *testing.T) {
	t.Parallel()

	svc := newFakeInstanceService()
	svc.listErr = errFakeOp
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[0]()
	configureResource(t, res, newInstanceClient(svc))

	attrs := instanceAttrs(nil)

	resp := readResponse(t, res, attrs)
	res.Read(context.Background(), readRequest(t, res, attrs), resp)

	if !resp.Diagnostics.HasError() {
		t.Error("Read() expected error diagnostic, got none")
	}
}

func TestInstanceDelete(t *testing.T) {
	t.Parallel()

	svc := newFakeInstanceService()
	svc.instances[instanceName] = baseInstance()
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[0]()
	configureResource(t, res, newInstanceClient(svc))

	resp := deleteResponse(t, res)
	res.Delete(context.Background(), deleteRequest(t, res, instanceAttrs(nil)), resp)

	for _, diag := range resp.Diagnostics {
		t.Fatalf("Delete() diagnostic: %s - %s", diag.Summary(), diag.Detail())
	}

	if _, ok := svc.instances[instanceName]; ok {
		t.Error("instance should have been deleted")
	}
}

func TestInstanceDeleteNotFound(t *testing.T) {
	t.Parallel()

	svc := newFakeInstanceService()
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[0]()
	configureResource(t, res, newInstanceClient(svc))

	resp := deleteResponse(t, res)
	res.Delete(context.Background(), deleteRequest(t, res, instanceAttrs(nil)), resp)

	if resp.Diagnostics.HasError() {
		t.Errorf("Delete() should be silent when instance is gone, got %v", resp.Diagnostics)
	}
}

func TestInstanceDeleteError(t *testing.T) {
	t.Parallel()

	svc := newFakeInstanceService()
	svc.deleteErr = errFakeOp
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[0]()
	configureResource(t, res, newInstanceClient(svc))

	resp := deleteResponse(t, res)
	res.Delete(context.Background(), deleteRequest(t, res, instanceAttrs(nil)), resp)

	if !resp.Diagnostics.HasError() {
		t.Error("Delete() expected error diagnostic, got none")
	}
}

func TestInstanceDeleteNoService(t *testing.T) {
	t.Parallel()

	p := limaProvider.New(nil, "0.1.0")
	res := p.Resources(context.Background())[0]()

	resp := deleteResponse(t, res)
	res.Delete(context.Background(), deleteRequest(t, res, instanceAttrs(nil)), resp)

	if !resp.Diagnostics.HasError() {
		t.Error("Delete() expected error diagnostic without service, got none")
	}
}

func TestInstanceImportState(t *testing.T) {
	t.Parallel()

	svc := newFakeInstanceService()
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[0]()
	configureResource(t, res, newInstanceClient(svc))

	assertImportedState(t, res, instanceImport, func(t *testing.T, resp *resource.ImportStateResponse) (string, string) {
		t.Helper()

		var model limaProvider.InstanceModel
		if diags := resp.State.Get(context.Background(), &model); diags.HasError() {
			t.Fatalf("state Get diagnostics: %v", diags)
		}

		return model.ID.ValueString(), model.Name.ValueString()
	})
}

func TestInstanceUpdate(t *testing.T) {
	t.Parallel()

	svc := newFakeInstanceService()
	svc.instances[instanceName] = baseInstance()
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[0]()
	configureResource(t, res, newInstanceClient(svc))

	planAttrs := instanceAttrs(map[string]any{attrCPUs: 8})
	stateAttrs := instanceAttrs(map[string]any{})

	resp := updateResponse(t, res)
	res.Update(context.Background(), updateRequest(t, res, planAttrs, stateAttrs), resp)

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
	svc.instances[instanceName] = baseInstance()
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[0]()
	configureResource(t, res, newInstanceClient(svc))

	planAttrs := instanceAttrs(nil)
	stateAttrs := instanceAttrs(nil)

	resp := updateResponse(t, res)
	res.Update(context.Background(), updateRequest(t, res, planAttrs, stateAttrs), resp)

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
	inst := baseInstance()
	inst.Protected = false
	svc.instances[instanceName] = inst
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[0]()
	configureResource(t, res, newInstanceClient(svc))

	planAttrs := instanceAttrs(map[string]any{attrProtected: true})
	stateAttrs := instanceAttrs(map[string]any{attrProtected: false})

	resp := updateResponse(t, res)
	res.Update(context.Background(), updateRequest(t, res, planAttrs, stateAttrs), resp)

	for _, diag := range resp.Diagnostics {
		t.Fatalf("Update() diagnostic: %s - %s", diag.Summary(), diag.Detail())
	}

	inst, ok := svc.instances[instanceName]
	if !ok {
		t.Fatal("instance should still exist")
	}

	if !inst.Protected {
		t.Error("ProtectInstance should have run")
	}
}

func TestInstanceUpdateProtectionError(t *testing.T) {
	t.Parallel()

	svc := newFakeInstanceService()
	svc.protectErr = errFakeOp
	inst := baseInstance()
	inst.Protected = false
	svc.instances[instanceName] = inst
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[0]()
	configureResource(t, res, newInstanceClient(svc))

	planAttrs := instanceAttrs(map[string]any{attrProtected: true})
	stateAttrs := instanceAttrs(map[string]any{attrProtected: false})

	resp := updateResponse(t, res)
	res.Update(context.Background(), updateRequest(t, res, planAttrs, stateAttrs), resp)

	if !resp.Diagnostics.HasError() {
		t.Error("Update() expected protection error diagnostic, got none")
	}
}

func TestInstanceUpdateUnprotect(t *testing.T) {
	t.Parallel()

	svc := newFakeInstanceService()
	svc.instances[instanceName] = baseInstance()
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[0]()
	configureResource(t, res, newInstanceClient(svc))

	planAttrs := instanceAttrs(map[string]any{attrProtected: false})
	stateAttrs := instanceAttrs(map[string]any{attrProtected: true})

	resp := updateResponse(t, res)
	res.Update(context.Background(), updateRequest(t, res, planAttrs, stateAttrs), resp)

	for _, diag := range resp.Diagnostics {
		t.Fatalf("Update() diagnostic: %s - %s", diag.Summary(), diag.Detail())
	}

	if svc.instances[instanceName].Protected {
		t.Error("UnprotectInstance should have run")
	}
}

func TestInstanceUpdateAutostart(t *testing.T) {
	t.Parallel()

	svc := newFakeInstanceService()
	svc.instances[instanceName] = baseInstance()
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[0]()
	configureResource(t, res, newInstanceClient(svc))

	planAttrs := instanceAttrs(map[string]any{attrAutostart: true})
	stateAttrs := instanceAttrs(map[string]any{attrAutostart: false})

	resp := updateResponse(t, res)
	res.Update(context.Background(), updateRequest(t, res, planAttrs, stateAttrs), resp)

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
	svc.instances[instanceName] = baseInstance()
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[0]()
	configureResource(t, res, newInstanceClient(svc))

	planAttrs := instanceAttrs(map[string]any{attrAutostart: true})
	stateAttrs := instanceAttrs(map[string]any{attrAutostart: false})

	resp := updateResponse(t, res)
	res.Update(context.Background(), updateRequest(t, res, planAttrs, stateAttrs), resp)

	if !resp.Diagnostics.HasError() {
		t.Error("Update() expected autostart error diagnostic, got none")
	}
}

func TestInstanceUpdateAutostartDisable(t *testing.T) {
	t.Parallel()

	svc := newFakeInstanceService()
	svc.instances[instanceName] = baseInstance()
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[0]()
	configureResource(t, res, newInstanceClient(svc))

	planAttrs := instanceAttrs(map[string]any{attrAutostart: false})
	stateAttrs := instanceAttrs(map[string]any{attrAutostart: true})

	resp := updateResponse(t, res)
	res.Update(context.Background(), updateRequest(t, res, planAttrs, stateAttrs), resp)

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
	svc.instances[instanceName] = baseInstance()
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[0]()
	configureResource(t, res, newInstanceClient(svc))

	planAttrs := instanceAttrs(map[string]any{attrAutostart: false})
	stateAttrs := instanceAttrs(map[string]any{attrAutostart: true})

	resp := updateResponse(t, res)
	res.Update(context.Background(), updateRequest(t, res, planAttrs, stateAttrs), resp)

	if !resp.Diagnostics.HasError() {
		t.Error("Update() expected autostart disable error diagnostic, got none")
	}
}

func TestInstanceUpdateEditError(t *testing.T) {
	t.Parallel()

	svc := newFakeInstanceService()
	svc.editErr = errFakeOp
	svc.instances[instanceName] = baseInstance()
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[0]()
	configureResource(t, res, newInstanceClient(svc))

	planAttrs := instanceAttrs(map[string]any{attrCPUs: 8})
	stateAttrs := instanceAttrs(map[string]any{})

	resp := updateResponse(t, res)
	res.Update(context.Background(), updateRequest(t, res, planAttrs, stateAttrs), resp)

	if !resp.Diagnostics.HasError() {
		t.Error("Update() expected edit error diagnostic, got none")
	}
}

func TestInstanceUpdateNoService(t *testing.T) {
	t.Parallel()

	p := limaProvider.New(nil, "0.1.0")
	res := p.Resources(context.Background())[0]()

	planAttrs := instanceAttrs(nil)
	stateAttrs := instanceAttrs(nil)

	resp := updateResponse(t, res)
	res.Update(context.Background(), updateRequest(t, res, planAttrs, stateAttrs), resp)

	if !resp.Diagnostics.HasError() {
		t.Error("Update() expected error diagnostic without service, got none")
	}
}

func TestInstanceCreateAfterCreateRefreshFailure(t *testing.T) {
	t.Parallel()

	svc := newFakeInstanceService()
	svc.listErr = errFakeOp // refresh must silently no-op
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[0]()
	configureResource(t, res, newInstanceClient(svc))

	assertCreateSurvivesRefreshFailure(t, res, instanceAttrs(nil), instanceName,
		func(t *testing.T, resp *resource.CreateResponse) string {
			t.Helper()

			var model limaProvider.InstanceModel
			if diags := resp.State.Get(context.Background(), &model); diags.HasError() {
				t.Fatalf("state Get diagnostics: %v", diags)
			}

			return model.Name.ValueString()
		})
}

func TestInstanceCreatePlanDecodeError(t *testing.T) {
	t.Parallel()

	svc := newFakeInstanceService()
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[0]()
	configureResource(t, res, newInstanceClient(svc))

	resp := createResponse(t, res)
	res.Create(context.Background(), resource.CreateRequest{Plan: malformedPlan(t, res)}, resp)

	if !resp.Diagnostics.HasError() {
		t.Error("Create() expected diagnostic for undecodable plan, got none")
	}

	if svc.createCfg != nil {
		t.Error("CreateInstance should not be called for undecodable plan")
	}
}

func TestInstanceReadNilService(t *testing.T) {
	t.Parallel()

	p := limaProvider.New(nil, "0.1.0")
	res := p.Resources(context.Background())[0]()

	resp := readResponse(t, res, instanceAttrs(nil))
	res.Read(context.Background(), readRequest(t, res, instanceAttrs(nil)), resp)

	if !resp.Diagnostics.HasError() {
		t.Error("Read() expected error diagnostic without service, got none")
	}
}

func TestInstanceReadStateDecodeError(t *testing.T) {
	t.Parallel()

	svc := newFakeInstanceService()
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[0]()
	configureResource(t, res, newInstanceClient(svc))

	state := malformedState(t, res)
	resp := &resource.ReadResponse{State: state}
	res.Read(context.Background(), resource.ReadRequest{State: state}, resp)

	if !resp.Diagnostics.HasError() {
		t.Error("Read() expected diagnostic for undecodable state, got none")
	}
}

func TestInstanceUpdatePlanDecodeError(t *testing.T) {
	t.Parallel()

	svc := newFakeInstanceService()
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[0]()
	configureResource(t, res, newInstanceClient(svc))

	resp := updateResponse(t, res)
	res.Update(context.Background(),
		resource.UpdateRequest{Plan: malformedPlan(t, res), State: stateWith(t, res, instanceAttrs(nil))},
		resp)

	if !resp.Diagnostics.HasError() {
		t.Error("Update() expected diagnostic for undecodable plan, got none")
	}
}

func TestInstanceUpdateStateDecodeError(t *testing.T) {
	t.Parallel()

	svc := newFakeInstanceService()
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[0]()
	configureResource(t, res, newInstanceClient(svc))

	resp := updateResponse(t, res)
	res.Update(context.Background(),
		resource.UpdateRequest{
			Plan:  tfsdkPlan(t, res, instanceAttrs(map[string]any{attrCPUs: 8})),
			State: malformedState(t, res),
		},
		resp)

	if !resp.Diagnostics.HasError() {
		t.Error("Update() expected diagnostic for undecodable state, got none")
	}
}

func TestInstanceDeleteStateDecodeError(t *testing.T) {
	t.Parallel()

	svc := newFakeInstanceService()
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[0]()
	configureResource(t, res, newInstanceClient(svc))

	resp := deleteResponse(t, res)
	res.Delete(context.Background(), resource.DeleteRequest{State: malformedState(t, res)}, resp)

	if !resp.Diagnostics.HasError() {
		t.Error("Delete() expected diagnostic for undecodable state, got none")
	}
}
