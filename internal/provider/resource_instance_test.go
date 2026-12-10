package provider_test

import (
	"context"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-go/tftypes"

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
	helpers.SkipTestUnit(t)
	t.Parallel()

	p := limaProvider.New(nil, "0.1.0")
	res := p.Resources(context.Background())[0]()

	var resp resource.MetadataResponse
	res.Metadata(context.Background(), resource.MetadataRequest{ProviderTypeName: providerTypeName}, &resp)

	if resp.TypeName != typeNameInstance {
		t.Errorf("TypeName = %q, want %q", resp.TypeName, typeNameInstance)
	}
}

func TestInstanceSchema(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	p := limaProvider.New(nil, "0.1.0")
	res := p.Resources(context.Background())[0]()

	var resp resource.SchemaResponse
	res.Schema(context.Background(), resource.SchemaRequest{}, &resp)

	for _, name := range []string{
		attrName, attrHost, attrTemplate, "config", attrImages, attrCPUs, "memory", "disk", imageAttrArch,
		attrVMType, "mount_type", attrProtected, attrAutostart, attrRunning, attrConfigHash,
		"plain", "status", "hostname", "dir", "ssh_address", "ssh_config_file", "ssh_local_port", "message",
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

func TestInstanceSchemaGrowOnlyModifier(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[0]()

	var resp resource.SchemaResponse
	res.Schema(context.Background(), resource.SchemaRequest{}, &resp)

	// See TestDiskSchemaGrowOnlyModifier: modifier behavior is unit-tested
	// directly; this pins the attachment to the disk attribute.
	attr, ok := resp.Schema.Attributes["disk"].(schema.StringAttribute)
	if !ok {
		t.Fatalf("disk attribute is %T, want schema.StringAttribute", resp.Schema.Attributes["disk"])
	}

	if len(attr.PlanModifiers) != 1 {
		t.Fatalf("disk has %d plan modifiers, want 1 (grow-only)", len(attr.PlanModifiers))
	}
}

func TestInstanceConfigure(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	svc := newFakeInstanceService()
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[0]()
	configureResource(t, res, newInstanceClient(svc))

	if res == nil {
		t.Fatal("Configure returned nil resource")
	}
}

func TestInstanceCreate(t *testing.T) {
	helpers.SkipTestUnit(t)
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

	if model.Status.ValueString() != normalizedStatusRunning {
		t.Errorf("state status = %q, want %q (refresh should fill it)", model.Status.ValueString(), normalizedStatusRunning)
	}
}

// TestInstanceCreateSetsConfigHash pins F14: the resolved config hash the
// service reports lands in state as the config_hash computed attribute.
func TestInstanceCreateSetsConfigHash(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	svc := newFakeInstanceService()
	svc.resolvedHash = configHashCreate
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[0]()
	configureResource(t, res, newInstanceClient(svc))

	resp := createResponse(t, res)
	res.Create(context.Background(), createRequest(t, res, instanceAttrs(nil)), resp)

	for _, diag := range resp.Diagnostics {
		t.Fatalf("Create() diagnostic: %s - %s", diag.Summary(), diag.Detail())
	}

	model := recoveredModel(t, resp)

	if model.ConfigHash.ValueString() != configHashCreate {
		t.Errorf("state config_hash = %q, want %q", model.ConfigHash.ValueString(), configHashCreate)
	}
}

func TestInstanceCreateWithImages(t *testing.T) {
	helpers.SkipTestUnit(t)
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
	helpers.SkipTestUnit(t)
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
	helpers.SkipTestUnit(t)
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
	helpers.SkipTestUnit(t)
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
	helpers.SkipTestUnit(t)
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
		"clone_from": cloneSourceName,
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
		"clone_from": cloneSourceName,
	})

	resp := createResponse(t, res)
	res.Create(context.Background(), createRequest(t, res, attrs), resp)

	if !resp.Diagnostics.HasError() {
		t.Error("Create() expected conflict error for clone_from+template, got none")
	}
}

func TestInstanceCreateServiceError(t *testing.T) {
	helpers.SkipTestUnit(t)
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
	helpers.SkipTestUnit(t)
	t.Parallel()

	p := limaProvider.New(nil, "0.1.0")
	res := p.Resources(context.Background())[0]()

	resp := createResponse(t, res)
	res.Create(context.Background(), createRequest(t, res, instanceAttrs(nil)), resp)

	if !resp.Diagnostics.HasError() {
		t.Error("Create() expected error diagnostic without service, got none")
	}
}

func TestInstanceCreateRunning(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	svc := newFakeInstanceService()
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[0]()
	configureResource(t, res, newInstanceClient(svc))

	attrs := instanceAttrs(map[string]any{attrRunning: true})

	resp := createResponse(t, res)
	res.Create(context.Background(), createRequest(t, res, attrs), resp)

	for _, diag := range resp.Diagnostics {
		t.Fatalf("Create() diagnostic: %s - %s", diag.Summary(), diag.Detail())
	}

	if !slices.Contains(svc.calls, "StartInstance") {
		t.Error("StartInstance should have been called for running = true")
	}

	var model limaProvider.InstanceModel
	if diags := resp.State.Get(context.Background(), &model); diags.HasError() {
		t.Fatalf("state Get diagnostics: %v", diags)
	}

	if !model.Running.ValueBool() {
		t.Error("state running = false, want true")
	}
}

func TestInstanceCreateRunningStartsBeforeOnCreate(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	svc := newFakeInstanceService()
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[0]()
	configureResource(t, res, newInstanceClient(svc))

	attrs := instanceAttrs(map[string]any{attrRunning: true})
	maps.Copy(attrs, lifecycleAttrs("echo created", nil))

	resp := createResponse(t, res)
	res.Create(context.Background(), createRequest(t, res, attrs), resp)

	for _, diag := range resp.Diagnostics {
		t.Fatalf("Create() diagnostic: %s - %s", diag.Summary(), diag.Detail())
	}

	startIdx := slices.Index(svc.calls, "StartInstance")
	execIdx := slices.Index(svc.calls, "ExecInInstance")

	if startIdx == -1 || execIdx == -1 {
		t.Fatalf("expected StartInstance and ExecInInstance calls, got %v", svc.calls)
	}

	if startIdx > execIdx {
		t.Errorf("StartInstance (%d) should run before ExecInInstance (%d)", startIdx, execIdx)
	}
}

func TestInstanceCreateRunningFalse(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	svc := newFakeInstanceService()
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[0]()
	configureResource(t, res, newInstanceClient(svc))

	attrs := instanceAttrs(map[string]any{attrRunning: false})

	resp := createResponse(t, res)
	res.Create(context.Background(), createRequest(t, res, attrs), resp)

	for _, diag := range resp.Diagnostics {
		t.Fatalf("Create() diagnostic: %s - %s", diag.Summary(), diag.Detail())
	}

	if slices.Contains(svc.calls, "StartInstance") {
		t.Error("StartInstance should not be called for running = false")
	}
}

func TestInstanceCreateRunningUnset(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	svc := newFakeInstanceService()
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[0]()
	configureResource(t, res, newInstanceClient(svc))

	attrs := instanceAttrs(nil)

	resp := createResponse(t, res)
	res.Create(context.Background(), createRequest(t, res, attrs), resp)

	for _, diag := range resp.Diagnostics {
		t.Fatalf("Create() diagnostic: %s - %s", diag.Summary(), diag.Detail())
	}

	if slices.Contains(svc.calls, "StartInstance") {
		t.Error("StartInstance should not be called when running is unset")
	}
}

func TestInstanceCreateRunningError(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	svc := newFakeInstanceService()
	svc.startErr = errFakeOp
	// A stopped instance after the failed start keeps the error path: the
	// degraded-start tolerance only applies when the VM is actually running.
	// The failed start still recovers the instance into state (the VM was
	// created moments earlier), so destroy can clean it up.
	svc.createStatus = instanceStatusStopped
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[0]()
	configureResource(t, res, newInstanceClient(svc))

	attrs := instanceAttrs(map[string]any{attrRunning: true})

	resp := createResponse(t, res)
	res.Create(context.Background(), createRequest(t, res, attrs), resp)

	if !resp.Diagnostics.HasError() {
		t.Error("Create() expected an error diagnostic when StartInstance fails, got none")
	}

	if resp.State.Raw.IsNull() {
		t.Fatal("Create() should record the partially created instance in state")
	}

	model := recoveredModel(t, resp)

	if model.Running.ValueBool() {
		t.Error("state running = true, want false after a failed start")
	}

	if model.ID.IsNull() || model.ID.IsUnknown() {
		t.Errorf("state id = %v, want a known value", model.ID)
	}
}

func TestInstanceCreateRunningDegradedStart(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	svc := newFakeInstanceService()
	svc.startErr = errFakeOp
	svc.startDegraded = true
	// CreateInstance registers the instance as Running: limactl failed but
	// the VM is up, so the apply tolerates it with a warning.
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[0]()
	configureResource(t, res, newInstanceClient(svc))

	attrs := instanceAttrs(map[string]any{attrRunning: true})

	resp := createResponse(t, res)
	res.Create(context.Background(), createRequest(t, res, attrs), resp)

	if resp.Diagnostics.HasError() {
		t.Errorf("Create() expected no error for a degraded start, got %v", resp.Diagnostics)
	}

	if !slices.ContainsFunc(resp.Diagnostics, func(d diag.Diagnostic) bool {
		return d.Severity() == diag.SeverityWarning &&
			strings.Contains(d.Summary(), "Degraded") &&
			strings.Contains(d.Detail(), instanceName)
	}) {
		t.Errorf("diagnostics = %v, want a degraded-start warning naming %q",
			resp.Diagnostics, instanceName)
	}

	if resp.State.Raw.IsNull() {
		t.Error("Create() should still set state after a degraded start")
	}
}

func TestInstanceCreateRunningStartErrorListFails(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	svc := newFakeInstanceService()
	svc.startErr = errFakeOp
	svc.listErr = errFakeOp
	svc.createStatus = instanceStatusStopped
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[0]()
	configureResource(t, res, newInstanceClient(svc))

	attrs := instanceAttrs(map[string]any{attrRunning: true})

	resp := createResponse(t, res)
	res.Create(context.Background(), createRequest(t, res, attrs), resp)

	// The re-inspection failure must not mask the start failure, and it must
	// not prevent recovery: the instance is recorded in state even when the
	// best-effort refresh cannot read it.
	if !resp.Diagnostics.HasError() {
		t.Error("Create() expected an error when start fails and re-inspection fails, got none")
	}

	if resp.State.Raw.IsNull() {
		t.Fatal("Create() should record the partially created instance in state")
	}

	model := recoveredModel(t, resp)

	if model.Running.ValueBool() {
		t.Error("state running = true, want false when the refresh fails after a failed start")
	}
}

// TestInstanceCreateSSHTransportStartErrorRecovers verifies that an SSH
// transport failure during the post-create start recovers the instance into
// state: the VM was created moments earlier, so the recovery diagnostic owns
// the error (the raw SSH cause stays in the detail).
func TestInstanceCreateSSHTransportStartErrorRecovers(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	svc := newFakeInstanceService()
	svc.startErr = fmt.Errorf("ssh: exit 255: %w", domain.ErrSSHTransport)
	// Stopped after the failed start, so the degraded-start tolerance does
	// not kick in and the recovery path records the instance.
	svc.createStatus = instanceStatusStopped
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[0]()
	configureResource(t, res, newInstanceClient(svc))

	attrs := instanceAttrs(map[string]any{attrRunning: true})

	resp := createResponse(t, res)
	res.Create(context.Background(), createRequest(t, res, attrs), resp)

	if !slices.ContainsFunc(resp.Diagnostics, func(d diag.Diagnostic) bool {
		return d.Severity() == diag.SeverityError &&
			d.Summary() == testSummaryPostCreateFailed &&
			strings.Contains(d.Detail(), "ssh: exit 255")
	}) {
		t.Errorf("diagnostics = %v, want a post-create recovery error carrying the SSH cause",
			resp.Diagnostics)
	}

	if resp.State.Raw.IsNull() {
		t.Error("Create() should record the partially created instance in state")
	}
}

func TestInstanceCreatePostCreateFailureRecovers(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	svc := newFakeInstanceService()
	svc.postCreateErr = fmt.Errorf("%w: enable protection: %w",
		domain.ErrPostCreateFailure, errFakeOp)
	svc.createStatus = instanceStatusStopped
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[0]()
	configureResource(t, res, newInstanceClient(svc))

	resp := createResponse(t, res)
	res.Create(context.Background(), createRequest(t, res, instanceAttrs(nil)), resp)

	if !slices.ContainsFunc(resp.Diagnostics, func(d diag.Diagnostic) bool {
		return d.Severity() == diag.SeverityError &&
			d.Summary() == testSummaryPostCreateFailed &&
			strings.Contains(d.Detail(), instanceName) &&
			strings.Contains(d.Detail(), "tofu destroy")
	}) {
		t.Errorf("diagnostics = %v, want a post-create recovery error naming %q",
			resp.Diagnostics, instanceName)
	}

	if resp.State.Raw.IsNull() {
		t.Fatal("Create() should record the partially created instance in state")
	}

	model := recoveredModel(t, resp)

	if model.Running.ValueBool() {
		t.Error("state running = true, want false after a failed post-create step")
	}

	if model.ID.IsNull() || model.ID.IsUnknown() {
		t.Errorf("state id = %v, want a known value", model.ID)
	}

	if model.Name.ValueString() != instanceName {
		t.Errorf("state name = %q, want %q", model.Name.ValueString(), instanceName)
	}
}

// TestInstanceCreatePostCreateFailureRecordsConfigHash pins F14: a partial
// create records the resolved config hash alongside the recovered state —
// the VM exists with that resolved config, so the fingerprint is truthful.
func TestInstanceCreatePostCreateFailureRecordsConfigHash(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	svc := newFakeInstanceService()
	svc.postCreateErr = fmt.Errorf("%w: enable protection: %w",
		domain.ErrPostCreateFailure, errFakeOp)
	svc.resolvedHash = configHashRecovered
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[0]()
	configureResource(t, res, newInstanceClient(svc))

	resp := createResponse(t, res)
	res.Create(context.Background(), createRequest(t, res, instanceAttrs(nil)), resp)

	model := recoveredModel(t, resp)

	if model.ConfigHash.ValueString() != configHashRecovered {
		t.Errorf("state config_hash = %q, want %q", model.ConfigHash.ValueString(), configHashRecovered)
	}
}

// recoveredModel reads a Create response state back into an InstanceModel.
func recoveredModel(t *testing.T, resp *resource.CreateResponse) limaProvider.InstanceModel {
	t.Helper()

	var model limaProvider.InstanceModel

	diags := resp.State.Get(context.Background(), &model)
	if diags.HasError() {
		t.Fatalf("state Get diagnostics: %v", diags)
	}

	return model
}

func TestInstanceCreatePostCreateFailureRefreshSucceeds(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	svc := newFakeInstanceService()
	svc.postCreateErr = fmt.Errorf("%w: enable autostart: %w",
		domain.ErrPostCreateFailure, errFakeOp)
	svc.createStatus = instanceStatusStopped
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[0]()
	configureResource(t, res, newInstanceClient(svc))

	resp := createResponse(t, res)
	res.Create(context.Background(), createRequest(t, res, instanceAttrs(nil)), resp)

	if resp.State.Raw.IsNull() {
		t.Fatal("Create() should record the partially created instance in state")
	}

	model := recoveredModel(t, resp)

	// The best-effort refresh succeeded (the fake registered the instance),
	// so live values win over the plan values.
	if model.Status.ValueString() != normalizedStatusStopped {
		t.Errorf("state status = %q, want %q from the live instance",
			model.Status.ValueString(), normalizedStatusStopped)
	}

	if want := "/tmp/lima/data/" + instanceName; model.Dir.ValueString() != want {
		t.Errorf("state dir = %q, want %q from the live instance", model.Dir.ValueString(), want)
	}

	if model.Running.ValueBool() {
		t.Error("state running = true, want false for a stopped live instance")
	}
}

func TestInstanceCreatePlainCreateErrorStaysStateless(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	svc := newFakeInstanceService()
	svc.createErr = errFakeOp
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[0]()
	configureResource(t, res, newInstanceClient(svc))

	resp := createResponse(t, res)
	res.Create(context.Background(), createRequest(t, res, instanceAttrs(nil)), resp)

	if !slices.ContainsFunc(resp.Diagnostics, func(d diag.Diagnostic) bool {
		return d.Severity() == diag.SeverityError &&
			d.Summary() == "Unable to Create Instance"
	}) {
		t.Errorf("diagnostics = %v, want an 'Unable to Create Instance' error", resp.Diagnostics)
	}

	if !resp.State.Raw.IsNull() {
		t.Error("Create() should not record state for a plain create failure")
	}
}

func TestInstanceCreateAlreadyExistsStaysStateless(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	svc := newFakeInstanceService()
	svc.createErr = errInstanceExists
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[0]()
	configureResource(t, res, newInstanceClient(svc))

	resp := createResponse(t, res)
	res.Create(context.Background(), createRequest(t, res, instanceAttrs(nil)), resp)

	if !resp.Diagnostics.HasError() {
		t.Error("Create() expected an error for an already-existing instance name, got none")
	}

	// False-positive guard: an externally-created instance must never enter
	// state, or a future destroy would delete someone else's VM.
	if !resp.State.Raw.IsNull() {
		t.Error("Create() should not record state when the create itself failed")
	}
}

func TestInstanceCreatePostCreateFailureStateReadable(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	svc := newFakeInstanceService()
	svc.postCreateErr = fmt.Errorf("%w: enable protection: %w",
		domain.ErrPostCreateFailure, errFakeOp)
	svc.createStatus = instanceStatusStopped
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[0]()
	configureResource(t, res, newInstanceClient(svc))

	resp := createResponse(t, res)
	res.Create(context.Background(), createRequest(t, res, instanceAttrs(nil)), resp)

	if resp.State.Raw.IsNull() {
		t.Fatal("Create() should record the partially created instance in state")
	}

	// Convergence proof: the recorded state is well-formed and the instance
	// is discoverable, so the next apply/refresh reads it cleanly.
	readResp := &resource.ReadResponse{State: resp.State}
	res.Read(context.Background(), resource.ReadRequest{State: resp.State}, readResp)

	if readResp.Diagnostics.HasError() {
		t.Errorf("Read() on recovered state expected no error, got %v", readResp.Diagnostics)
	}
}

func TestInstanceReadRemoteLimactlNotFound(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	svc := newFakeInstanceService()
	svc.listErr = fmt.Errorf("probe chain exhausted: %w", domain.ErrRemoteLimactlNotFound)
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[0]()
	configureResource(t, res, newInstanceClient(svc))

	resp := readResponse(t, res, instanceAttrs(nil))
	res.Read(context.Background(), readRequest(t, res, instanceAttrs(nil)), resp)

	if !slices.ContainsFunc(resp.Diagnostics, func(d diag.Diagnostic) bool {
		return d.Severity() == diag.SeverityError && d.Summary() == "Remote limactl Not Found"
	}) {
		t.Errorf("diagnostics = %v, want a %q error", resp.Diagnostics, "Remote limactl Not Found")
	}
}

func TestInstanceRead(t *testing.T) {
	helpers.SkipTestUnit(t)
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

	if model.Status.ValueString() != normalizedStatusRunning {
		t.Errorf("state status = %q, want %q", model.Status.ValueString(), normalizedStatusRunning)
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

	if !model.Running.ValueBool() {
		t.Error("state running = false, want true (live status is Running)")
	}

	if model.ID.ValueString() != hostNameLocal+"/"+instanceName {
		t.Errorf("state id = %q, want %q", model.ID.ValueString(), hostNameLocal+"/"+instanceName)
	}
}

// TestInstanceReadPreservesConfigHash pins F14: config_hash is derived from
// the applied configuration, not from Lima, so Read keeps the state value.
func TestInstanceReadPreservesConfigHash(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	svc := newFakeInstanceService()
	svc.instances[instanceName] = baseInstance()
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[0]()
	configureResource(t, res, newInstanceClient(svc))

	attrs := instanceAttrs(map[string]any{attrConfigHash: configHashRead})

	resp := readResponse(t, res, attrs)
	res.Read(context.Background(), readRequest(t, res, attrs), resp)

	for _, diag := range resp.Diagnostics {
		t.Fatalf("Read() diagnostic: %s - %s", diag.Summary(), diag.Detail())
	}

	var model limaProvider.InstanceModel
	if diags := resp.State.Get(context.Background(), &model); diags.HasError() {
		t.Fatalf("state Get diagnostics: %v", diags)
	}

	if model.ConfigHash.ValueString() != configHashRead {
		t.Errorf("state config_hash = %q, want %q", model.ConfigHash.ValueString(), configHashRead)
	}
}

func TestInstanceReadSSHAndMessage(t *testing.T) {
	helpers.SkipTestUnit(t)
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

// TestInstanceExposesErrors verifies the A4-3 remediation: guest errors
// reported by Lima (`list --json` "errors") are exposed as a computed
// attribute on the resource, so users can see why an instance is broken.
func TestInstanceExposesErrors(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tests := []struct {
		name   string
		errors []string
		want   []string
	}{
		{
			name:   "errors exposed",
			errors: []string{guestAgentFailed, "provisioning timed out"},
			want:   []string{guestAgentFailed, "provisioning timed out"},
		},
		{
			name:   "no errors is an empty list",
			errors: nil,
			want:   []string{},
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			svc := newFakeInstanceService()
			inst := baseInstance()
			inst.Errors = testCase.errors
			svc.instances[instanceName] = inst
			res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[0]()
			configureResource(t, res, newInstanceClient(svc))

			attrs := instanceAttrs(nil)

			resp := readResponse(t, res, attrs)
			res.Read(context.Background(), readRequest(t, res, attrs), resp)

			for _, diag := range resp.Diagnostics {
				t.Fatalf("Read() diagnostic: %s - %s", diag.Summary(), diag.Detail())
			}

			var model limaProvider.InstanceModel
			if diags := resp.State.Get(context.Background(), &model); diags.HasError() {
				t.Fatalf("state Get diagnostics: %v", diags)
			}

			if len(model.Errors.Elements()) != len(testCase.want) {
				t.Fatalf("state errors length = %d, want %d",
					len(model.Errors.Elements()), len(testCase.want))
			}

			var got []string
			if diags := model.Errors.ElementsAs(context.Background(), &got, false); diags.HasError() {
				t.Fatalf("errors ElementsAs diagnostics: %v", diags)
			}

			if !slices.Equal(got, testCase.want) {
				t.Errorf("state errors = %q, want %q", got, testCase.want)
			}
		})
	}
}

func TestInstanceReadRunningStopped(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	svc := newFakeInstanceService()
	inst := baseInstance()
	inst.Status = instanceStatusStopped
	svc.instances[instanceName] = inst
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[0]()
	configureResource(t, res, newInstanceClient(svc))

	attrs := instanceAttrs(nil)

	resp := readResponse(t, res, attrs)
	res.Read(context.Background(), readRequest(t, res, attrs), resp)

	for _, diag := range resp.Diagnostics {
		t.Fatalf("Read() diagnostic: %s - %s", diag.Summary(), diag.Detail())
	}

	var model limaProvider.InstanceModel
	if diags := resp.State.Get(context.Background(), &model); diags.HasError() {
		t.Fatalf("state Get diagnostics: %v", diags)
	}

	if model.Running.ValueBool() {
		t.Error("state running = true, want false (live status is Stopped)")
	}
}

func TestInstanceReadRunningCaseInsensitive(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	svc := newFakeInstanceService()
	inst := baseInstance()
	inst.Status = "running"
	svc.instances[instanceName] = inst
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[0]()
	configureResource(t, res, newInstanceClient(svc))

	attrs := instanceAttrs(nil)

	resp := readResponse(t, res, attrs)
	res.Read(context.Background(), readRequest(t, res, attrs), resp)

	for _, diag := range resp.Diagnostics {
		t.Fatalf("Read() diagnostic: %s - %s", diag.Summary(), diag.Detail())
	}

	var model limaProvider.InstanceModel
	if diags := resp.State.Get(context.Background(), &model); diags.HasError() {
		t.Fatalf("state Get diagnostics: %v", diags)
	}

	if !model.Running.ValueBool() {
		t.Error("state running = false, want true (status match is case-insensitive)")
	}
}

func TestInstanceReadNotFound(t *testing.T) {
	helpers.SkipTestUnit(t)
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
	helpers.SkipTestUnit(t)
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
	helpers.SkipTestUnit(t)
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
	helpers.SkipTestUnit(t)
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
	helpers.SkipTestUnit(t)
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
	helpers.SkipTestUnit(t)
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
	helpers.SkipTestUnit(t)
	t.Parallel()

	svc := newFakeInstanceService()
	inst := baseInstance()
	inst.Name = instanceImport
	svc.instances[instanceImport] = inst
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[0]()
	configureResource(t, res, newInstanceClient(svc))

	importID := hostNameLocal + "/" + instanceImport

	assertImportedState(t, res, importID, instanceImport,
		func(t *testing.T, resp *resource.ImportStateResponse) (string, string) {
			t.Helper()

			var model limaProvider.InstanceModel
			if diags := resp.State.Get(context.Background(), &model); diags.HasError() {
				t.Fatalf("state Get diagnostics: %v", diags)
			}

			return model.ID.ValueString(), model.Name.ValueString()
		})
}

func TestInstanceUpdate(t *testing.T) {
	helpers.SkipTestUnit(t)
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
	helpers.SkipTestUnit(t)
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

// TestInstanceUpdateEditSetsConfigHash pins F14: a successful in-place edit
// records the freshly resolved config hash, replacing the previous one.
func TestInstanceUpdateEditSetsConfigHash(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	svc := newFakeInstanceService()
	svc.instances[instanceName] = baseInstance()
	svc.resolvedHash = configHashEdit
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[0]()
	configureResource(t, res, newInstanceClient(svc))

	planAttrs := instanceAttrs(map[string]any{attrCPUs: 8})
	stateAttrs := instanceAttrs(map[string]any{attrConfigHash: configHashOld})

	resp := updateResponse(t, res)
	res.Update(context.Background(), updateRequest(t, res, planAttrs, stateAttrs), resp)

	for _, diag := range resp.Diagnostics {
		t.Fatalf("Update() diagnostic: %s - %s", diag.Summary(), diag.Detail())
	}

	var model limaProvider.InstanceModel

	diags := resp.State.Get(context.Background(), &model)
	if diags.HasError() {
		t.Fatalf("state Get diagnostics: %v", diags)
	}

	if model.ConfigHash.ValueString() != configHashEdit {
		t.Errorf("state config_hash = %q, want %q", model.ConfigHash.ValueString(), configHashEdit)
	}
}

// TestInstanceUpdateNoEditPreservesConfigHash pins F14: an update that
// performs no edit carries the previous state config_hash forward.
func TestInstanceUpdateNoEditPreservesConfigHash(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	svc := newFakeInstanceService()
	svc.instances[instanceName] = baseInstance()
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[0]()
	configureResource(t, res, newInstanceClient(svc))

	planAttrs := instanceAttrs(nil)
	stateAttrs := instanceAttrs(map[string]any{attrConfigHash: configHashOld})

	resp := updateResponse(t, res)
	res.Update(context.Background(), updateRequest(t, res, planAttrs, stateAttrs), resp)

	for _, diag := range resp.Diagnostics {
		t.Fatalf("Update() diagnostic: %s - %s", diag.Summary(), diag.Detail())
	}

	var model limaProvider.InstanceModel

	diags := resp.State.Get(context.Background(), &model)
	if diags.HasError() {
		t.Fatalf("state Get diagnostics: %v", diags)
	}

	if model.ConfigHash.ValueString() != configHashOld {
		t.Errorf("state config_hash = %q, want %q", model.ConfigHash.ValueString(), configHashOld)
	}
}

func TestInstanceUpdateProtection(t *testing.T) {
	helpers.SkipTestUnit(t)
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
	helpers.SkipTestUnit(t)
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
	helpers.SkipTestUnit(t)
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

func TestInstanceUpdateUnprotectError(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	svc := newFakeInstanceService()
	svc.unprotectErr = errFakeOp
	svc.instances[instanceName] = baseInstance()
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[0]()
	configureResource(t, res, newInstanceClient(svc))

	planAttrs := instanceAttrs(map[string]any{attrProtected: false})
	stateAttrs := instanceAttrs(map[string]any{attrProtected: true})

	resp := updateResponse(t, res)
	res.Update(context.Background(), updateRequest(t, res, planAttrs, stateAttrs), resp)

	if !resp.Diagnostics.HasError() {
		t.Error("Update() expected unprotect error diagnostic, got none")
	}
}

// assertAutostartUpdate is a helper that tests autostart enable/disable updates.
func assertAutostartUpdate(t *testing.T, autostart bool, expectedMethod string) {
	t.Helper()

	svc := newFakeInstanceService()
	svc.instances[instanceName] = baseInstance()
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[0]()
	configureResource(t, res, newInstanceClient(svc))

	planAttrs := instanceAttrs(map[string]any{attrAutostart: autostart})
	stateAttrs := instanceAttrs(map[string]any{attrAutostart: !autostart})

	resp := updateResponse(t, res)
	res.Update(context.Background(), updateRequest(t, res, planAttrs, stateAttrs), resp)

	for _, diag := range resp.Diagnostics {
		t.Fatalf("Update() diagnostic: %s - %s", diag.Summary(), diag.Detail())
	}

	if !slices.Contains(svc.calls, expectedMethod) {
		t.Errorf("%s should have been called", expectedMethod)
	}
}

func TestInstanceUpdateAutostart(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	assertAutostartUpdate(t, true, "EnableAutostart")
}

func TestInstanceUpdateAutostartError(t *testing.T) {
	helpers.SkipTestUnit(t)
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
	helpers.SkipTestUnit(t)
	t.Parallel()

	assertAutostartUpdate(t, false, "DisableAutostart")
}

func TestInstanceUpdateAutostartDisableError(t *testing.T) {
	helpers.SkipTestUnit(t)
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

// TestAutostartConditionFlags pins the M7 declarative autostart: the
// autostart_condition/autostart_keep_alive attributes reach the domain
// config on Create (the lima layer turns them into
// `autostart enable --condition=<c> --keep-alive=<b>` flags).
func TestAutostartConditionFlags(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	svc := newFakeInstanceService()
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[0]()
	configureResource(t, res, newInstanceClient(svc))

	attrs := instanceAttrs(map[string]any{
		attrAutostart:          true,
		attrAutostartCondition: autostartConditionBoot,
		attrAutostartKeepAlive: false,
	})

	resp := createResponse(t, res)
	res.Create(context.Background(), createRequest(t, res, attrs), resp)

	for _, diag := range resp.Diagnostics {
		t.Fatalf("Create() diagnostic: %s - %s", diag.Summary(), diag.Detail())
	}

	if svc.createCfg == nil {
		t.Fatal("CreateInstance was not called")
	}

	if !svc.createCfg.Autostart {
		t.Error("create cfg autostart = false, want true")
	}

	if svc.createCfg.AutostartCondition != autostartConditionBoot {
		t.Errorf("create cfg autostart_condition = %q, want %q",
			svc.createCfg.AutostartCondition, autostartConditionBoot)
	}

	if svc.createCfg.AutostartKeepAlive == nil || *svc.createCfg.AutostartKeepAlive {
		t.Errorf("create cfg autostart_keep_alive = %v, want pointer to false",
			svc.createCfg.AutostartKeepAlive)
	}
}

// autostartFlagCase describes one M7 autostart-flag update scenario.
type autostartFlagCase struct {
	name           string
	planOverrides  map[string]any
	stateOverrides map[string]any
	wantCalls      int
	wantCondition  string
	wantKeepAlive  bool
	wantUser       string
}

// TestInstanceUpdateAutostartFlags pins the M7 update behavior: enabling
// autostart passes the planned condition/keep-alive/user to EnableAutostart;
// changing the flags while autostart stays on re-applies them; unchanged
// flags are a no-op.
func TestInstanceUpdateAutostartFlags(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	testCases := []autostartFlagCase{
		{
			name: "enable passes planned flags",
			planOverrides: map[string]any{
				attrAutostart:          true,
				attrAutostartCondition: autostartConditionBoot,
				attrAutostartKeepAlive: false,
			},
			stateOverrides: map[string]any{attrAutostart: false},
			wantCalls:      1,
			wantCondition:  autostartConditionBoot,
			wantKeepAlive:  false,
			wantUser:       "",
		},
		{
			name: "flag change while enabled re-applies",
			planOverrides: map[string]any{
				attrAutostart:          true,
				attrAutostartCondition: autostartConditionBoot,
				attrAutostartKeepAlive: true,
			},
			stateOverrides: map[string]any{
				attrAutostart:          true,
				attrAutostartCondition: autostartConditionLogin,
				attrAutostartKeepAlive: true,
			},
			wantCalls:     1,
			wantCondition: autostartConditionBoot,
			wantKeepAlive: true,
			wantUser:      "",
		},
		{
			name: "unchanged flags are a no-op",
			planOverrides: map[string]any{
				attrAutostart:          true,
				attrAutostartCondition: autostartConditionLogin,
				attrAutostartKeepAlive: true,
			},
			stateOverrides: map[string]any{
				attrAutostart:          true,
				attrAutostartCondition: autostartConditionLogin,
				attrAutostartKeepAlive: true,
			},
			wantCalls:     0,
			wantCondition: "",
			wantKeepAlive: false,
			wantUser:      "",
		},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			runAutostartFlagCase(t, testCase)
		})
	}
}

// TestInstanceUpdateAutostartUserChange pins that changing autostart_user
// while autostart stays on re-applies the flags (the user is part of the
// declarative flag set autostartFlagsUnchanged compares).
func TestInstanceUpdateAutostartUserChange(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	runAutostartFlagCase(t, autostartFlagCase{
		name: "user change while enabled re-applies",
		planOverrides: map[string]any{
			attrAutostart:          true,
			attrAutostartCondition: autostartConditionBoot,
			attrAutostartKeepAlive: true,
			attrAutostartUser:      autostartTestUser,
		},
		stateOverrides: map[string]any{
			attrAutostart:          true,
			attrAutostartCondition: autostartConditionBoot,
			attrAutostartKeepAlive: true,
			attrAutostartUser:      "alice",
		},
		wantCalls:     1,
		wantCondition: autostartConditionBoot,
		wantKeepAlive: true,
		wantUser:      autostartTestUser,
	})
}

// runAutostartFlagCase runs one autostart-flag scenario through Update and
// asserts the EnableAutostart call count and flags.
func runAutostartFlagCase(t *testing.T, testCase autostartFlagCase) {
	t.Helper()

	svc := newFakeInstanceService()
	svc.instances[instanceName] = baseInstance()
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[0]()
	configureResource(t, res, newInstanceClient(svc))

	planAttrs := instanceAttrs(testCase.planOverrides)
	stateAttrs := instanceAttrs(testCase.stateOverrides)

	resp := updateResponse(t, res)
	res.Update(context.Background(), updateRequest(t, res, planAttrs, stateAttrs), resp)

	for _, diag := range resp.Diagnostics {
		t.Fatalf("Update() diagnostic: %s - %s", diag.Summary(), diag.Detail())
	}

	gotCalls := 0

	for _, call := range svc.calls {
		if call == "EnableAutostart" {
			gotCalls++
		}
	}

	if gotCalls != testCase.wantCalls {
		t.Fatalf("EnableAutostart calls = %d, want %d", gotCalls, testCase.wantCalls)
	}

	if testCase.wantCalls == 0 {
		return
	}

	if svc.autostartCondition != testCase.wantCondition {
		t.Errorf("EnableAutostart condition = %q, want %q",
			svc.autostartCondition, testCase.wantCondition)
	}

	if svc.autostartKeepAlive != testCase.wantKeepAlive {
		t.Errorf("EnableAutostart keep-alive = %t, want %t",
			svc.autostartKeepAlive, testCase.wantKeepAlive)
	}

	if svc.autostartUser != testCase.wantUser {
		t.Errorf("EnableAutostart user = %q, want %q",
			svc.autostartUser, testCase.wantUser)
	}
}

// TestAutostartUser pins the F28 attribute: autostart_user = "bob" together
// with autostart_condition = "boot" reaches EnableAutostart as the user flag.
func TestAutostartUser(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	svc := newFakeInstanceService()
	svc.instances[instanceName] = baseInstance()
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[0]()
	configureResource(t, res, newInstanceClient(svc))

	planAttrs := instanceAttrs(map[string]any{
		attrAutostart:          true,
		attrAutostartCondition: autostartConditionBoot,
		attrAutostartUser:      autostartTestUser,
	})
	stateAttrs := instanceAttrs(map[string]any{attrAutostart: false})

	resp := updateResponse(t, res)
	res.Update(context.Background(), updateRequest(t, res, planAttrs, stateAttrs), resp)

	for _, diag := range resp.Diagnostics {
		t.Fatalf("Update() diagnostic: %s - %s", diag.Summary(), diag.Detail())
	}

	if svc.autostartUser != autostartTestUser {
		t.Errorf("EnableAutostart user = %q, want %q", svc.autostartUser, autostartTestUser)
	}
}

// sshUserCase describes one B15 ssh_user/lima_version exposure scenario.
type sshUserCase struct {
	name        string
	cfgJSON     string
	wantSSHUser string
	wantNull    bool
}

// TestInstanceExposesSshUserAndLimaVersion pins the B15 computed attributes:
// Read exposes ssh_user from the live defaulted config (user.name) and
// lima_version from the instance listing.
func TestInstanceExposesSshUserAndLimaVersion(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	testCases := []sshUserCase{
		{
			name:        "config carries user.name",
			cfgJSON:     `{"user":{"name":"vinicius"}}`,
			wantSSHUser: sshUserGuest,
			wantNull:    false,
		},
		{
			name:        "config without user leaves ssh_user null",
			cfgJSON:     `{}`,
			wantSSHUser: "",
			wantNull:    true,
		},
		{
			name:        "absent config leaves ssh_user null",
			cfgJSON:     "",
			wantSSHUser: "",
			wantNull:    true,
		},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			runSSHUserCase(t, testCase)
		})
	}
}

// runSSHUserCase reads an instance carrying the scenario's live config and
// asserts the exposed ssh_user and lima_version.
func runSSHUserCase(t *testing.T, testCase sshUserCase) {
	t.Helper()

	svc := newFakeInstanceService()
	inst := baseInstanceWithConfig(testCase.cfgJSON)
	inst.LimaVersion = "2.3.1"
	svc.instances[instanceName] = inst
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[0]()
	configureResource(t, res, newInstanceClient(svc))

	attrs := instanceAttrs(map[string]any{})
	resp := readResponse(t, res, attrs)
	res.Read(context.Background(), readRequest(t, res, attrs), resp)

	for _, diag := range resp.Diagnostics {
		t.Fatalf("Read() diagnostic: %s - %s", diag.Summary(), diag.Detail())
	}

	var model limaProvider.InstanceModel
	if diags := resp.State.Get(context.Background(), &model); diags.HasError() {
		t.Fatalf("state Get diagnostics: %v", diags)
	}

	if model.LimaVersion.ValueString() != "2.3.1" {
		t.Errorf("state lima_version = %q, want %q",
			model.LimaVersion.ValueString(), "2.3.1")
	}

	switch {
	case testCase.wantNull && !model.SSHUser.IsNull():
		t.Errorf("state ssh_user = %v, want null", model.SSHUser)
	case !testCase.wantNull && model.SSHUser.ValueString() != testCase.wantSSHUser:
		t.Errorf("state ssh_user = %q, want %q",
			model.SSHUser.ValueString(), testCase.wantSSHUser)
	}
}

// assertRunningUpdate is a helper that tests running start/stop updates.
func assertRunningUpdate(t *testing.T, running bool, expectedMethod string) {
	t.Helper()

	svc := newFakeInstanceService()
	svc.instances[instanceName] = baseInstance()
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[0]()
	configureResource(t, res, newInstanceClient(svc))

	planAttrs := instanceAttrs(map[string]any{attrRunning: running})
	stateAttrs := instanceAttrs(map[string]any{attrRunning: !running})

	resp := updateResponse(t, res)
	res.Update(context.Background(), updateRequest(t, res, planAttrs, stateAttrs), resp)

	for _, diag := range resp.Diagnostics {
		t.Fatalf("Update() diagnostic: %s - %s", diag.Summary(), diag.Detail())
	}

	if !slices.Contains(svc.calls, expectedMethod) {
		t.Errorf("%s should have been called", expectedMethod)
	}
}

func TestInstanceUpdateRunning(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	assertRunningUpdate(t, true, "StartInstance")
}

func TestInstanceUpdateRunningStop(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	assertRunningUpdate(t, false, "StopInstance")
}

func TestInstanceUpdateRunningError(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	svc := newFakeInstanceService()
	svc.startErr = errFakeOp
	// Stopped after the failed start: the degraded-start tolerance must not
	// swallow the error (see TestInstanceUpdateRunningDegradedStart).
	stopped := baseInstance()
	stopped.Status = instanceStatusStopped
	svc.instances[instanceName] = stopped
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[0]()
	configureResource(t, res, newInstanceClient(svc))

	planAttrs := instanceAttrs(map[string]any{attrRunning: true})
	stateAttrs := instanceAttrs(map[string]any{attrRunning: false})

	resp := updateResponse(t, res)
	res.Update(context.Background(), updateRequest(t, res, planAttrs, stateAttrs), resp)

	if !resp.Diagnostics.HasError() {
		t.Error("Update() expected a running error diagnostic, got none")
	}
}

func TestInstanceUpdateRunningDegradedStart(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	svc := newFakeInstanceService()
	svc.startErr = errFakeOp
	svc.startDegraded = true
	// The instance is Running despite the failed start: tolerate with a
	// warning instead of failing the update.
	svc.instances[instanceName] = baseInstance()
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[0]()
	configureResource(t, res, newInstanceClient(svc))

	planAttrs := instanceAttrs(map[string]any{attrRunning: true})
	stateAttrs := instanceAttrs(map[string]any{attrRunning: false})

	resp := updateResponse(t, res)
	res.Update(context.Background(), updateRequest(t, res, planAttrs, stateAttrs), resp)

	if resp.Diagnostics.HasError() {
		t.Errorf("Update() expected no error for a degraded start, got %v", resp.Diagnostics)
	}

	if !slices.ContainsFunc(resp.Diagnostics, func(d diag.Diagnostic) bool {
		return d.Severity() == diag.SeverityWarning &&
			strings.Contains(d.Summary(), "Degraded")
	}) {
		t.Errorf("diagnostics = %v, want a degraded-start warning", resp.Diagnostics)
	}
}

func TestInstanceUpdateEditRestoreDegradedStart(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	svc := newFakeInstanceService()
	svc.startErr = errFakeOp
	svc.startDegraded = true
	// The instance is Running despite the failed post-edit restore start
	// (stopForEdit stopped it first; the degraded start brought it back up).
	svc.instances[instanceName] = baseInstance()
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[0]()
	configureResource(t, res, newInstanceClient(svc))

	planAttrs := instanceAttrs(map[string]any{attrCPUs: 8, attrRunning: true})
	stateAttrs := instanceAttrs(map[string]any{attrRunning: false})

	resp := updateResponse(t, res)
	res.Update(context.Background(), updateRequest(t, res, planAttrs, stateAttrs), resp)

	if resp.Diagnostics.HasError() {
		t.Errorf("Update() expected no error for a degraded post-edit start, got %v", resp.Diagnostics)
	}

	if !slices.ContainsFunc(resp.Diagnostics, func(d diag.Diagnostic) bool {
		return d.Severity() == diag.SeverityWarning &&
			strings.Contains(d.Summary(), "Degraded")
	}) {
		t.Errorf("diagnostics = %v, want a degraded-start warning", resp.Diagnostics)
	}
}

func TestInstanceUpdateRunningStopError(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	svc := newFakeInstanceService()
	svc.stopErr = errFakeOp
	svc.instances[instanceName] = baseInstance()
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[0]()
	configureResource(t, res, newInstanceClient(svc))

	planAttrs := instanceAttrs(map[string]any{attrRunning: false})
	stateAttrs := instanceAttrs(map[string]any{attrRunning: true})

	resp := updateResponse(t, res)
	res.Update(context.Background(), updateRequest(t, res, planAttrs, stateAttrs), resp)

	if !resp.Diagnostics.HasError() {
		t.Error("Update() expected a stop error diagnostic, got none")
	}
}

func TestInstanceUpdateRunningWithEdit(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	svc := newFakeInstanceService()
	svc.instances[instanceName] = baseInstance()
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[0]()
	configureResource(t, res, newInstanceClient(svc))

	planAttrs := instanceAttrs(map[string]any{attrRunning: true, attrCPUs: 8})
	maps.Copy(planAttrs, lifecycleAttrs(nil, "echo updated"))

	stateAttrs := instanceAttrs(map[string]any{attrRunning: false})

	resp := updateResponse(t, res)
	res.Update(context.Background(), updateRequest(t, res, planAttrs, stateAttrs), resp)

	for _, diag := range resp.Diagnostics {
		t.Fatalf("Update() diagnostic: %s - %s", diag.Summary(), diag.Detail())
	}

	startIdx := slices.Index(svc.calls, "StartInstance")
	execIdx := slices.Index(svc.calls, "ExecInInstance")

	if startIdx == -1 || execIdx == -1 {
		t.Fatalf("expected StartInstance and ExecInInstance calls, got %v", svc.calls)
	}

	if startIdx > execIdx {
		t.Errorf("StartInstance (%d) should run before ExecInInstance (%d)", startIdx, execIdx)
	}
}

// TestInstanceUpdateRunningEditWhileRunning pins the stop→edit→restore flow:
// limactl edit refuses running instances, so editing an edit attribute on a
// running=true instance must stop it first, edit, then restore the power state.
func TestInstanceUpdateRunningEditWhileRunning(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	svc := newFakeInstanceService()
	svc.instances[instanceName] = baseInstance()
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[0]()
	configureResource(t, res, newInstanceClient(svc))

	planAttrs := instanceAttrs(map[string]any{attrRunning: true, attrCPUs: 8})
	stateAttrs := instanceAttrs(map[string]any{attrRunning: true})

	resp := updateResponse(t, res)
	res.Update(context.Background(), updateRequest(t, res, planAttrs, stateAttrs), resp)

	for _, diag := range resp.Diagnostics {
		t.Fatalf("Update() diagnostic: %s - %s", diag.Summary(), diag.Detail())
	}

	stopIdx := slices.Index(svc.calls, "StopInstance")
	editIdx := slices.Index(svc.calls, "EditInstance")
	startIdx := slices.Index(svc.calls, "StartInstance")

	if stopIdx == -1 || editIdx == -1 || startIdx == -1 {
		t.Fatalf("expected StopInstance, EditInstance and StartInstance calls, got %v", svc.calls)
	}

	if stopIdx > editIdx || editIdx > startIdx {
		t.Errorf("expected order StopInstance(%d) < EditInstance(%d) < StartInstance(%d), got %v",
			stopIdx, editIdx, startIdx, svc.calls)
	}

	var model limaProvider.InstanceModel
	if diags := resp.State.Get(context.Background(), &model); diags.HasError() {
		t.Fatalf("state Get diagnostics: %v", diags)
	}

	if !model.Running.ValueBool() {
		t.Error("state running = false, want true (power state restored after edit)")
	}
}

func TestInstanceUpdateEditStoppedInstance(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	svc := newFakeInstanceService()
	inst := baseInstance()
	inst.Status = instanceStatusStopped
	svc.instances[instanceName] = inst
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[0]()
	configureResource(t, res, newInstanceClient(svc))

	planAttrs := instanceAttrs(map[string]any{attrCPUs: 8})
	stateAttrs := instanceAttrs(nil)

	resp := updateResponse(t, res)
	res.Update(context.Background(), updateRequest(t, res, planAttrs, stateAttrs), resp)

	for _, diag := range resp.Diagnostics {
		t.Fatalf("Update() diagnostic: %s - %s", diag.Summary(), diag.Detail())
	}

	if !slices.Contains(svc.calls, "EditInstance") {
		t.Error("EditInstance should have been called for a stopped instance")
	}

	if slices.Contains(svc.calls, "StopInstance") {
		t.Error("StopInstance should not be called when the instance is already stopped")
	}
}

func TestInstanceUpdateEditListError(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	svc := newFakeInstanceService()
	svc.listErr = errFakeOp
	svc.instances[instanceName] = baseInstance()
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[0]()
	configureResource(t, res, newInstanceClient(svc))

	planAttrs := instanceAttrs(map[string]any{attrCPUs: 8})
	stateAttrs := instanceAttrs(nil)

	resp := updateResponse(t, res)
	res.Update(context.Background(), updateRequest(t, res, planAttrs, stateAttrs), resp)

	if !resp.Diagnostics.HasError() {
		t.Error("Update() expected an error diagnostic when the pre-edit status check fails, got none")
	}
}

func TestInstanceUpdateEditStopError(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	svc := newFakeInstanceService()
	svc.stopErr = errFakeOp
	svc.instances[instanceName] = baseInstance()
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[0]()
	configureResource(t, res, newInstanceClient(svc))

	planAttrs := instanceAttrs(map[string]any{attrCPUs: 8})
	stateAttrs := instanceAttrs(nil)

	resp := updateResponse(t, res)
	res.Update(context.Background(), updateRequest(t, res, planAttrs, stateAttrs), resp)

	if !resp.Diagnostics.HasError() {
		t.Error("Update() expected an error diagnostic when the pre-edit stop fails, got none")
	}
}

func TestInstanceUpdateEditRestoreError(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	svc := newFakeInstanceService()
	svc.startErr = errFakeOp
	// Stopped after the failed start: the degraded-start tolerance must not
	// swallow the error. The failed restart now records truthful state: the
	// config WAS applied, so the plan values go to state with running=false.
	stopped := baseInstance()
	stopped.Status = instanceStatusStopped
	svc.instances[instanceName] = stopped
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[0]()
	configureResource(t, res, newInstanceClient(svc))

	planAttrs := instanceAttrs(map[string]any{attrCPUs: 8, attrRunning: true})
	stateAttrs := instanceAttrs(map[string]any{attrRunning: false})

	resp := updateResponse(t, res)
	res.Update(context.Background(), updateRequest(t, res, planAttrs, stateAttrs), resp)

	if !slices.ContainsFunc(resp.Diagnostics, func(d diag.Diagnostic) bool {
		return d.Severity() == diag.SeverityError &&
			d.Summary() == testSummaryRestartFailed
	}) {
		t.Errorf("diagnostics = %v, want a %q error", resp.Diagnostics, testSummaryRestartFailed)
	}

	if resp.State.Raw.IsNull() {
		t.Fatal("Update() should record the applied config with running=false after a failed restart")
	}

	var model limaProvider.InstanceModel

	diags := resp.State.Get(context.Background(), &model)
	if diags.HasError() {
		t.Fatalf("state Get diagnostics: %v", diags)
	}

	if model.Running.ValueBool() {
		t.Error("state running = true, want false after a failed restart")
	}

	if model.CPUs.ValueInt64() != 8 {
		t.Errorf("state cpus = %d, want 8 (the applied plan value)", model.CPUs.ValueInt64())
	}

	if model.ID.IsNull() || model.ID.IsUnknown() {
		t.Errorf("state id = %v, want a known value", model.ID)
	}
}

func TestInstanceUpdateEditRestoreFailureRefreshFails(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	svc := newFakeInstanceService()
	svc.startErr = errFakeOp
	// The pre-fetch succeeds; the re-inspection after the failed start and
	// the recovery refresh both fail (transient read failure mid-orchestration).
	svc.listErrAfterCalls = 1
	stopped := baseInstance()
	stopped.Status = instanceStatusStopped
	svc.instances[instanceName] = stopped
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[0]()
	configureResource(t, res, newInstanceClient(svc))

	planAttrs := instanceAttrs(map[string]any{attrCPUs: 8, attrRunning: true})
	stateAttrs := instanceAttrs(map[string]any{attrRunning: false})

	resp := updateResponse(t, res)
	res.Update(context.Background(), updateRequest(t, res, planAttrs, stateAttrs), resp)

	if !slices.ContainsFunc(resp.Diagnostics, func(d diag.Diagnostic) bool {
		return d.Severity() == diag.SeverityError &&
			d.Summary() == testSummaryRestartFailed
	}) {
		t.Errorf("diagnostics = %v, want a %q error", resp.Diagnostics, testSummaryRestartFailed)
	}

	// The best-effort refresh failure must not prevent the state recording.
	if resp.State.Raw.IsNull() {
		t.Fatal("Update() should record state even when the best-effort refresh fails")
	}

	var model limaProvider.InstanceModel

	diags := resp.State.Get(context.Background(), &model)
	if diags.HasError() {
		t.Fatalf("state Get diagnostics: %v", diags)
	}

	if model.Running.ValueBool() {
		t.Error("state running = true, want false when the refresh fails after a failed restart")
	}

	if model.CPUs.ValueInt64() != 8 {
		t.Errorf("state cpus = %d, want 8 (the applied plan value)", model.CPUs.ValueInt64())
	}
}

func TestInstanceUpdateEditRestoreFailureSSH(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	svc := newFakeInstanceService()
	svc.startErr = fmt.Errorf("ssh: exit 255: %w", domain.ErrSSHTransport)
	stopped := baseInstance()
	stopped.Status = instanceStatusStopped
	svc.instances[instanceName] = stopped
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[0]()
	configureResource(t, res, newInstanceClient(svc))

	planAttrs := instanceAttrs(map[string]any{attrCPUs: 8, attrRunning: true})
	stateAttrs := instanceAttrs(map[string]any{attrRunning: false})

	resp := updateResponse(t, res)
	res.Update(context.Background(), updateRequest(t, res, planAttrs, stateAttrs), resp)

	if !slices.ContainsFunc(resp.Diagnostics, func(d diag.Diagnostic) bool {
		return d.Severity() == diag.SeverityError &&
			d.Summary() == testSummaryRestartFailed &&
			strings.Contains(d.Detail(), "ssh: exit 255")
	}) {
		t.Errorf("diagnostics = %v, want a restart-failure error carrying the SSH cause",
			resp.Diagnostics)
	}

	if resp.State.Raw.IsNull() {
		t.Error("Update() should record state for an SSH-transport restart failure")
	}
}

func TestInstanceUpdateEditRestoreFailureStateReadable(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	svc := newFakeInstanceService()
	svc.startErr = errFakeOp
	stopped := baseInstance()
	stopped.Status = instanceStatusStopped
	svc.instances[instanceName] = stopped
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[0]()
	configureResource(t, res, newInstanceClient(svc))

	planAttrs := instanceAttrs(map[string]any{attrCPUs: 8, attrRunning: true})
	stateAttrs := instanceAttrs(map[string]any{attrRunning: false})

	resp := updateResponse(t, res)
	res.Update(context.Background(), updateRequest(t, res, planAttrs, stateAttrs), resp)

	if resp.State.Raw.IsNull() {
		t.Fatal("Update() should record the partially updated instance in state")
	}

	// Convergence proof: the recorded state is well-formed and the instance
	// is discoverable, so the next apply/refresh reads it cleanly.
	readResp := &resource.ReadResponse{State: resp.State}
	res.Read(context.Background(), resource.ReadRequest{State: resp.State}, readResp)

	if readResp.Diagnostics.HasError() {
		t.Errorf("Read() on recovered state expected no error, got %v", readResp.Diagnostics)
	}
}

func TestInstanceUpdateEditRestoreFailureConverges(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	svc := newFakeInstanceService()
	svc.startErr = errFakeOp
	stopped := baseInstance()
	stopped.Status = instanceStatusStopped
	svc.instances[instanceName] = stopped
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[0]()
	configureResource(t, res, newInstanceClient(svc))

	planAttrs := instanceAttrs(map[string]any{attrCPUs: 8, attrRunning: true})
	stateAttrs := instanceAttrs(map[string]any{attrRunning: false})

	resp := updateResponse(t, res)
	res.Update(context.Background(), updateRequest(t, res, planAttrs, stateAttrs), resp)

	if resp.State.Raw.IsNull() {
		t.Fatal("first Update() should record the recovered state")
	}

	// Second apply converges without re-editing: the config is already
	// applied (state cpus=8), and the running diff retries the start.
	svc.startErr = nil
	convergedState := instanceAttrs(map[string]any{attrCPUs: 8, attrRunning: false})

	resp2 := updateResponse(t, res)
	res.Update(context.Background(), updateRequest(t, res, planAttrs, convergedState), resp2)

	if resp2.Diagnostics.HasError() {
		t.Errorf("second Update() expected no error, got %v", resp2.Diagnostics)
	}

	if got := countCalls(svc.calls, "EditInstance"); got != 1 {
		t.Errorf("EditInstance call count = %d, want 1 (no re-edit on convergence)", got)
	}

	if got := countCalls(svc.calls, "StartInstance"); got != 2 {
		t.Errorf("StartInstance call count = %d, want 2 (failed restore + convergence start)", got)
	}
}

// countCalls counts how many times name appears in the fake service's call log.
func countCalls(calls []string, name string) int {
	count := 0

	for _, call := range calls {
		if call == name {
			count++
		}
	}

	return count
}

func TestInstanceUpdateEditError(t *testing.T) {
	helpers.SkipTestUnit(t)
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

	// The VM was stopped for the edit, so the failed edit best-effort
	// restores its original power state.
	if !slices.Contains(svc.calls, "StartInstance") {
		t.Errorf("calls = %v, want a best-effort StartInstance after the failed edit", svc.calls)
	}

	if !slices.ContainsFunc(resp.Diagnostics, func(d diag.Diagnostic) bool {
		return d.Severity() == diag.SeverityError &&
			strings.Contains(d.Detail(), "Power state was restored")
	}) {
		t.Errorf("diagnostics = %v, want the edit error detail to say power was restored",
			resp.Diagnostics)
	}
}

func TestInstanceUpdateEditErrorRestoreDegraded(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	svc := newFakeInstanceService()
	svc.editErr = errFakeOp
	svc.startErr = errFakeOp
	svc.startDegraded = true
	svc.instances[instanceName] = baseInstance()
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[0]()
	configureResource(t, res, newInstanceClient(svc))

	planAttrs := instanceAttrs(map[string]any{attrCPUs: 8})
	stateAttrs := instanceAttrs(map[string]any{})

	resp := updateResponse(t, res)
	res.Update(context.Background(), updateRequest(t, res, planAttrs, stateAttrs), resp)

	if !slices.ContainsFunc(resp.Diagnostics, func(d diag.Diagnostic) bool {
		return d.Severity() == diag.SeverityError &&
			strings.Contains(d.Detail(), "degraded")
	}) {
		t.Errorf("diagnostics = %v, want the edit error detail to say power was restored degraded",
			resp.Diagnostics)
	}

	if !slices.ContainsFunc(resp.Diagnostics, func(d diag.Diagnostic) bool {
		return d.Severity() == diag.SeverityWarning &&
			strings.Contains(d.Summary(), "Degraded")
	}) {
		t.Errorf("diagnostics = %v, want a degraded-start warning", resp.Diagnostics)
	}
}

func TestInstanceUpdateEditErrorRestoreFails(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	svc := newFakeInstanceService()
	svc.editErr = errFakeOp
	svc.startErr = errFakeOp
	svc.instances[instanceName] = baseInstance()
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[0]()
	configureResource(t, res, newInstanceClient(svc))

	planAttrs := instanceAttrs(map[string]any{attrCPUs: 8})
	stateAttrs := instanceAttrs(map[string]any{})

	resp := updateResponse(t, res)
	res.Update(context.Background(), updateRequest(t, res, planAttrs, stateAttrs), resp)

	if !slices.ContainsFunc(resp.Diagnostics, func(d diag.Diagnostic) bool {
		return d.Severity() == diag.SeverityError &&
			strings.Contains(d.Detail(), "could not be restored")
	}) {
		t.Errorf("diagnostics = %v, want the edit error detail to say power could not be restored",
			resp.Diagnostics)
	}

	if slices.ContainsFunc(resp.Diagnostics, func(d diag.Diagnostic) bool {
		return d.Severity() == diag.SeverityWarning
	}) {
		t.Errorf("diagnostics = %v, want no warning when the power restore hard-fails",
			resp.Diagnostics)
	}
}

func TestInstanceUpdateEditErrorStoppedInstance(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	svc := newFakeInstanceService()
	svc.editErr = errFakeOp
	stopped := baseInstance()
	stopped.Status = instanceStatusStopped
	svc.instances[instanceName] = stopped
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[0]()
	configureResource(t, res, newInstanceClient(svc))

	planAttrs := instanceAttrs(map[string]any{attrCPUs: 8})
	stateAttrs := instanceAttrs(map[string]any{})

	resp := updateResponse(t, res)
	res.Update(context.Background(), updateRequest(t, res, planAttrs, stateAttrs), resp)

	if !resp.Diagnostics.HasError() {
		t.Error("Update() expected edit error diagnostic, got none")
	}

	// The VM was never running: there is no power state to restore.
	if slices.Contains(svc.calls, "StartInstance") {
		t.Errorf("calls = %v, want no StartInstance for an instance that was never running",
			svc.calls)
	}

	if slices.ContainsFunc(resp.Diagnostics, func(d diag.Diagnostic) bool {
		return strings.Contains(d.Detail(), "Power state")
	}) {
		t.Errorf("diagnostics = %v, want no power-state remark for a stopped instance",
			resp.Diagnostics)
	}
}

func TestInstanceUpdateNoService(t *testing.T) {
	helpers.SkipTestUnit(t)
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
	helpers.SkipTestUnit(t)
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
	helpers.SkipTestUnit(t)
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
	helpers.SkipTestUnit(t)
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
	helpers.SkipTestUnit(t)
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
	helpers.SkipTestUnit(t)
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
	helpers.SkipTestUnit(t)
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
	helpers.SkipTestUnit(t)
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

// ── lifecycle command ────────────────────────────────────────────────────────

// lifecycleAttrs builds attribute overrides for a lifecycle_command block.
// A nil value leaves the corresponding field null in the plan.
func lifecycleAttrs(onCreate, onUpdate any) map[string]any {
	return map[string]any{
		"lifecycle_command": map[string]any{
			attrOnCreate: onCreate,
			attrOnUpdate: onUpdate,
		},
	}
}

// assertLifecycleExec asserts whether ExecInInstance ran for the lifecycle command.
func assertLifecycleExec(t *testing.T, svc *fakeInstanceService, want bool) {
	t.Helper()

	got := slices.Contains(svc.calls, "ExecInInstance")
	if got != want {
		t.Errorf("ExecInInstance called = %v, want %v", got, want)
	}
}

func TestInstanceCreateLifecycleOnCreate(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	svc := newFakeInstanceService()
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[0]()
	configureResource(t, res, newInstanceClient(svc))

	attrs := instanceAttrs(lifecycleAttrs("echo created", "echo updated"))

	resp := createResponse(t, res)
	res.Create(context.Background(), createRequest(t, res, attrs), resp)

	for _, diag := range resp.Diagnostics {
		t.Fatalf("Create() diagnostic: %s - %s", diag.Summary(), diag.Detail())
	}

	assertLifecycleExec(t, svc, true)
}

func TestInstanceCreateLifecycleExecError(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	svc := newFakeInstanceService()
	svc.execErr = errFakeOp
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[0]()
	configureResource(t, res, newInstanceClient(svc))

	attrs := instanceAttrs(lifecycleAttrs("echo created", nil))

	resp := createResponse(t, res)
	res.Create(context.Background(), createRequest(t, res, attrs), resp)

	if resp.Diagnostics.HasError() {
		t.Errorf("Create() should warn, not fail, on lifecycle exec error: %v", resp.Diagnostics)
	}

	warned := false

	for _, diag := range resp.Diagnostics {
		if diag.Summary() == "Lifecycle Command Failed" {
			warned = true
		}
	}

	if !warned {
		t.Error("Create() expected a Lifecycle Command Failed warning, got none")
	}
}

func TestInstanceCreateLifecycleNil(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	svc := newFakeInstanceService()
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[0]()
	configureResource(t, res, newInstanceClient(svc))

	resp := createResponse(t, res)
	res.Create(context.Background(), createRequest(t, res, instanceAttrs(nil)), resp)

	for _, diag := range resp.Diagnostics {
		t.Fatalf("Create() diagnostic: %s - %s", diag.Summary(), diag.Detail())
	}

	assertLifecycleExec(t, svc, false)
}

func TestInstanceCreateLifecycleEmptyOnCreate(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	svc := newFakeInstanceService()
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[0]()
	configureResource(t, res, newInstanceClient(svc))

	attrs := instanceAttrs(lifecycleAttrs(nil, "echo updated"))

	resp := createResponse(t, res)
	res.Create(context.Background(), createRequest(t, res, attrs), resp)

	for _, diag := range resp.Diagnostics {
		t.Fatalf("Create() diagnostic: %s - %s", diag.Summary(), diag.Detail())
	}

	assertLifecycleExec(t, svc, false)
}

func TestInstanceUpdateLifecycleOnUpdate(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	svc := newFakeInstanceService()
	svc.instances[instanceName] = baseInstance()
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[0]()
	configureResource(t, res, newInstanceClient(svc))

	planAttrs := instanceAttrs(map[string]any{attrCPUs: 8})
	maps.Copy(planAttrs, lifecycleAttrs(nil, "echo updated"))

	stateAttrs := instanceAttrs(nil)

	resp := updateResponse(t, res)
	res.Update(context.Background(), updateRequest(t, res, planAttrs, stateAttrs), resp)

	for _, diag := range resp.Diagnostics {
		t.Fatalf("Update() diagnostic: %s - %s", diag.Summary(), diag.Detail())
	}

	assertLifecycleExec(t, svc, true)
}

func TestInstanceUpdateLifecycleExecError(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	svc := newFakeInstanceService()
	svc.execErr = errFakeOp
	svc.instances[instanceName] = baseInstance()
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[0]()
	configureResource(t, res, newInstanceClient(svc))

	planAttrs := instanceAttrs(map[string]any{attrCPUs: 8})
	maps.Copy(planAttrs, lifecycleAttrs(nil, "echo updated"))

	stateAttrs := instanceAttrs(nil)

	resp := updateResponse(t, res)
	res.Update(context.Background(), updateRequest(t, res, planAttrs, stateAttrs), resp)

	if resp.Diagnostics.HasError() {
		t.Errorf("Update() should warn, not fail, on lifecycle exec error: %v", resp.Diagnostics)
	}

	warned := false

	for _, diag := range resp.Diagnostics {
		if diag.Summary() == "Lifecycle Command Failed" {
			warned = true
		}
	}

	if !warned {
		t.Error("Update() expected a Lifecycle Command Failed warning, got none")
	}
}

func TestInstanceUpdateLifecycleNil(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	svc := newFakeInstanceService()
	svc.instances[instanceName] = baseInstance()
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[0]()
	configureResource(t, res, newInstanceClient(svc))

	planAttrs := instanceAttrs(map[string]any{attrCPUs: 8})
	stateAttrs := instanceAttrs(nil)

	resp := updateResponse(t, res)
	res.Update(context.Background(), updateRequest(t, res, planAttrs, stateAttrs), resp)

	for _, diag := range resp.Diagnostics {
		t.Fatalf("Update() diagnostic: %s - %s", diag.Summary(), diag.Detail())
	}

	assertLifecycleExec(t, svc, false)
}

func TestInstanceUpdateLifecycleEmptyOnUpdate(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	svc := newFakeInstanceService()
	svc.instances[instanceName] = baseInstance()
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[0]()
	configureResource(t, res, newInstanceClient(svc))

	planAttrs := instanceAttrs(map[string]any{attrCPUs: 8})
	maps.Copy(planAttrs, lifecycleAttrs("echo created", nil))

	stateAttrs := instanceAttrs(nil)

	resp := updateResponse(t, res)
	res.Update(context.Background(), updateRequest(t, res, planAttrs, stateAttrs), resp)

	for _, diag := range resp.Diagnostics {
		t.Fatalf("Update() diagnostic: %s - %s", diag.Summary(), diag.Detail())
	}

	assertLifecycleExec(t, svc, false)
}

func TestInstanceCreateWithHost(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	remoteSvc := newFakeInstanceService()
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[0]()
	configureResource(t, res, newInstanceClientWithRemote(newFakeInstanceService(), remoteSvc, hostNameCI))

	createModel(t, res, instanceAttrs(map[string]any{attrHost: hostNameCI}),
		func(model limaProvider.InstanceModel) {
			if remoteSvc.createCfg == nil {
				t.Fatal("remote instance service did not receive CreateInstance")
			}

			if model.ID.ValueString() != hostNameCI+"/"+instanceName {
				t.Errorf("state id = %q, want %q", model.ID.ValueString(), hostNameCI+"/"+instanceName)
			}
		})
}

func TestInstanceCreateUnknownHost(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[0]()
	configureResource(t, res, newInstanceClient(newFakeInstanceService()))

	assertCreateUnknownHost(t, res, instanceAttrs(map[string]any{attrHost: unknownHost}))
}

func TestInstanceReadUnknownHost(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[0]()
	configureResource(t, res, newInstanceClient(newFakeInstanceService()))

	assertReadUnknownHost(t, res, instanceAttrs(map[string]any{attrHost: unknownHost}))
}

func TestInstanceUpdateUnknownHost(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[0]()
	configureResource(t, res, newInstanceClient(newFakeInstanceService()))

	assertUpdateUnknownHost(t, res,
		instanceAttrs(map[string]any{attrHost: unknownHost}), instanceAttrs(nil))
}

func TestInstanceDeleteUnknownHost(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[0]()
	configureResource(t, res, newInstanceClient(newFakeInstanceService()))

	assertDeleteUnknownHost(t, res, instanceAttrs(map[string]any{attrHost: unknownHost}))
}

func TestInstanceImportRemote(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	svc := newFakeInstanceService()
	remoteSvc := newFakeInstanceService()
	remoteInst := baseInstance()
	remoteInst.Name = instanceImport
	remoteSvc.instances[instanceImport] = remoteInst
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[0]()
	configureResource(t, res, newInstanceClientWithRemote(svc, remoteSvc, hostNameCI))

	importID := hostNameCI + "/" + instanceImport

	importRemoteModel(t, res, importID, func(model limaProvider.InstanceModel) {
		if model.ID.ValueString() != importID {
			t.Errorf("state id = %q, want %q", model.ID.ValueString(), importID)
		}

		if model.Host.ValueString() != hostNameCI {
			t.Errorf("state host = %q, want %q", model.Host.ValueString(), hostNameCI)
		}

		if model.Name.ValueString() != instanceImport {
			t.Errorf("state name = %q, want %q", model.Name.ValueString(), instanceImport)
		}
	})
}

func TestInstanceImportInvalidID(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[0]()
	configureResource(t, res, newInstanceClient(newFakeInstanceService()))

	assertImportInvalid(t, res, nosepID)
}

// ── ModifyPlan template validation ──────────────────────────────────────────

// templateCatalogHostInfo is the host info used by ModifyPlan template
// validation tests: a catalogue with a moving target (ubuntu), its pinned
// sibling (ubuntu-24.04), and a stable template (docker).
func templateCatalogHostInfo() domain.HostInfo {
	info := baseHostInfo()
	info.Templates = []domain.TemplateInfo{
		templateInfo(variantUbuntu),
		templateInfo("ubuntu-24.04"),
		templateInfo("docker"),
	}

	return info
}

// modifyPlanWith drives ModifyPlan with explicit plan and state values —
// the modifyPlan helper always builds a non-null plan from attrs.
func modifyPlanWith(
	t *testing.T, res resource.Resource, plan tfsdk.Plan, state tfsdk.State,
) *resource.ModifyPlanResponse {
	t.Helper()

	resp := &resource.ModifyPlanResponse{Plan: plan}

	withModify, ok := res.(resource.ResourceWithModifyPlan)
	if !ok {
		t.Fatalf("resource does not implement ResourceWithModifyPlan (%T)", res)
	}

	withModify.ModifyPlan(context.Background(), resource.ModifyPlanRequest{Plan: plan, State: state}, resp)

	return resp
}

// planWithUnknownAttr builds a plan where the named attribute is unknown —
// the JSON-based planValue helper cannot express unknown values.
func planWithUnknownAttr(
	t *testing.T, res resource.Resource, attrs map[string]any, unknownAttr string,
) tfsdk.Plan {
	t.Helper()

	var schemaResp resource.SchemaResponse
	res.Schema(context.Background(), resource.SchemaRequest{}, &schemaResp)

	tfType := schemaResp.Schema.Type().TerraformType(context.Background())

	objType, ok := tfType.(tftypes.Object)
	if !ok {
		t.Fatalf("schema type %T, want tftypes.Object", tfType)
	}

	var values map[string]tftypes.Value

	err := planValue(t, res, attrs).As(&values)
	if err != nil {
		t.Fatalf("plan As: %v", err)
	}

	values[unknownAttr] = tftypes.NewValue(objType.AttributeTypes[unknownAttr], tftypes.UnknownValue)

	return tfsdk.Plan{Schema: schemaResp.Schema, Raw: tftypes.NewValue(objType, values)}
}

func TestInstanceModifyPlanTemplateMissing(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	hostSvc := newFakeHostService(templateCatalogHostInfo())
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[0]()
	configureResource(t, res, newInstanceClientWithHost(newFakeInstanceService(), hostSvc))

	resp := modifyPlan(t, res, instanceAttrs(map[string]any{attrTemplate: templateMissingRef}), nil)

	if !resp.Diagnostics.HasError() {
		t.Fatal("ModifyPlan() expected an error for a missing template, got none")
	}

	assertDiagSummary(t, resp.Diagnostics, diag.SeverityError, "Template Not Found")
}

func TestInstanceModifyPlanTemplateMovingTarget(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	hostSvc := newFakeHostService(templateCatalogHostInfo())
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[0]()
	configureResource(t, res, newInstanceClientWithHost(newFakeInstanceService(), hostSvc))

	resp := modifyPlan(t, res, instanceAttrs(map[string]any{attrTemplate: instanceTemplate}), nil)

	if resp.Diagnostics.HasError() {
		t.Errorf("ModifyPlan() diagnostics: %v", resp.Diagnostics)
	}

	if !hasWarning(resp.Diagnostics) {
		t.Fatal("ModifyPlan() expected a warning for a moving target, got none")
	}

	assertDiagSummary(t, resp.Diagnostics, diag.SeverityWarning, "Template Is a Moving Target")
	assertDiagDetail(t, resp.Diagnostics, "ubuntu-24.04")
}

func TestInstanceModifyPlanTemplateValid(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	hostSvc := newFakeHostService(templateCatalogHostInfo())
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[0]()
	configureResource(t, res, newInstanceClientWithHost(newFakeInstanceService(), hostSvc))

	resp := modifyPlan(t, res, instanceAttrs(map[string]any{attrTemplate: "template:ubuntu-24.04"}), nil)

	if resp.Diagnostics.HasError() || hasWarning(resp.Diagnostics) {
		t.Errorf("ModifyPlan() diagnostics: %v", resp.Diagnostics)
	}
}

func TestInstanceModifyPlanLocalTemplateMissing(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	hostSvc := newFakeHostService(templateCatalogHostInfo())
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[0]()
	configureResource(t, res, newInstanceClientWithHost(newFakeInstanceService(), hostSvc))

	resp := modifyPlan(t, res, instanceAttrs(map[string]any{attrTemplate: "./nope.yaml"}), nil)

	if !resp.Diagnostics.HasError() {
		t.Fatal("ModifyPlan() expected an error for a missing local template, got none")
	}

	assertDiagSummary(t, resp.Diagnostics, diag.SeverityError, "Template File Not Found")
}

func TestInstanceModifyPlanLocalTemplateExists(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tplPath := filepath.Join(t.TempDir(), "tpl.yaml")

	err := os.WriteFile(tplPath, []byte("cpus: 4\n"), 0o600)
	if err != nil {
		t.Fatalf("write template: %v", err)
	}

	hostSvc := newFakeHostService(templateCatalogHostInfo())
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[0]()
	configureResource(t, res, newInstanceClientWithHost(newFakeInstanceService(), hostSvc))

	resp := modifyPlan(t, res, instanceAttrs(map[string]any{attrTemplate: tplPath}), nil)

	if resp.Diagnostics.HasError() || hasWarning(resp.Diagnostics) {
		t.Errorf("ModifyPlan() diagnostics: %v", resp.Diagnostics)
	}
}

func TestInstanceModifyPlanURLSkip(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	hostSvc := newFakeHostService(templateCatalogHostInfo())
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[0]()
	configureResource(t, res, newInstanceClientWithHost(newFakeInstanceService(), hostSvc))

	resp := modifyPlan(t, res, instanceAttrs(map[string]any{
		attrTemplate: "template:https://example.com/x.yaml",
	}), nil)

	if resp.Diagnostics.HasError() || hasWarning(resp.Diagnostics) {
		t.Errorf("ModifyPlan() with a URL ref expected no diagnostics, got %v", resp.Diagnostics)
	}
}

func TestInstanceModifyPlanExtensionSkip(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	hostSvc := newFakeHostService(templateCatalogHostInfo())
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[0]()
	configureResource(t, res, newInstanceClientWithHost(newFakeInstanceService(), hostSvc))

	resp := modifyPlan(t, res, instanceAttrs(map[string]any{attrTemplate: "template:foo.sh"}), nil)

	if resp.Diagnostics.HasError() || hasWarning(resp.Diagnostics) {
		t.Errorf("ModifyPlan() with a non-YAML extension expected no diagnostics, got %v", resp.Diagnostics)
	}
}

func TestInstanceModifyPlanYAMLSuffix(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	hostSvc := newFakeHostService(templateCatalogHostInfo())
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[0]()
	configureResource(t, res, newInstanceClientWithHost(newFakeInstanceService(), hostSvc))

	// docker.yaml resolves at apply; the catalogue lists docker, which is
	// stable — normalization must prevent a false "Template Not Found".
	resp := modifyPlan(t, res, instanceAttrs(map[string]any{attrTemplate: "template:docker.yaml"}), nil)

	if resp.Diagnostics.HasError() || hasWarning(resp.Diagnostics) {
		t.Errorf("ModifyPlan() diagnostics: %v", resp.Diagnostics)
	}
}

func TestInstanceModifyPlanYAMLSuffixMovingTarget(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	hostSvc := newFakeHostService(templateCatalogHostInfo())
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[0]()
	configureResource(t, res, newInstanceClientWithHost(newFakeInstanceService(), hostSvc))

	// ubuntu.yaml normalizes to ubuntu, a moving target — the warning must
	// fire on the normalized name, not only on exact catalogue matches.
	resp := modifyPlan(t, res, instanceAttrs(map[string]any{attrTemplate: "template:ubuntu.yaml"}), nil)

	if resp.Diagnostics.HasError() {
		t.Errorf("ModifyPlan() diagnostics: %v", resp.Diagnostics)
	}

	assertDiagSummary(t, resp.Diagnostics, diag.SeverityWarning, "Template Is a Moving Target")
	assertDiagDetail(t, resp.Diagnostics, "ubuntu-24.04")
}

func TestInstanceModifyPlanNullTemplate(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	hostSvc := newFakeHostService(templateCatalogHostInfo())
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[0]()
	configureResource(t, res, newInstanceClientWithHost(newFakeInstanceService(), hostSvc))

	resp := modifyPlan(t, res, instanceAttrs(map[string]any{attrTemplate: nil}), nil)

	if resp.Diagnostics.HasError() || hasWarning(resp.Diagnostics) {
		t.Errorf("ModifyPlan() with a null template expected no diagnostics, got %v", resp.Diagnostics)
	}
}

func TestInstanceModifyPlanUnknownTemplate(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	hostSvc := newFakeHostService(templateCatalogHostInfo())
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[0]()
	configureResource(t, res, newInstanceClientWithHost(newFakeInstanceService(), hostSvc))

	plan := planWithUnknownAttr(t, res, instanceAttrs(nil), attrTemplate)
	resp := modifyPlanWith(t, res, plan, nullState(t, res))

	if resp.Diagnostics.HasError() || hasWarning(resp.Diagnostics) {
		t.Errorf("ModifyPlan() with an unknown template expected no diagnostics, got %v", resp.Diagnostics)
	}
}

func TestInstanceModifyPlanNilClient(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[0]()

	resp := modifyPlan(t, res, instanceAttrs(nil), nil)

	if resp.Diagnostics.HasError() || hasWarning(resp.Diagnostics) {
		t.Errorf("ModifyPlan() with a nil client expected no diagnostics, got %v", resp.Diagnostics)
	}
}

func TestInstanceModifyPlanUnknownHost(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	hostSvc := newFakeHostService(templateCatalogHostInfo())
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[0]()
	configureResource(t, res, newInstanceClientWithHost(newFakeInstanceService(), hostSvc))

	plan := planWithUnknownAttr(t, res, instanceAttrs(map[string]any{attrTemplate: templateMissingRef}), attrHost)
	resp := modifyPlanWith(t, res, plan, nullState(t, res))

	if resp.Diagnostics.HasError() || hasWarning(resp.Diagnostics) {
		t.Errorf("ModifyPlan() with an unknown host expected no diagnostics, got %v", resp.Diagnostics)
	}
}

func TestInstanceModifyPlanRemovedHost(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	hostSvc := newFakeHostService(templateCatalogHostInfo())
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[0]()
	configureResource(t, res, newInstanceClientWithHost(newFakeInstanceService(), hostSvc))

	resp := modifyPlan(t, res, instanceAttrs(map[string]any{
		attrTemplate: templateMissingRef,
		attrHost:     unknownHost,
	}), nil)

	// A removed host no longer passes silently: validation is skipped, but
	// the skip must be visible (F35) while the plan itself stays valid.
	if resp.Diagnostics.HasError() {
		t.Errorf("ModifyPlan() with a removed host expected no error diagnostics, got %v", resp.Diagnostics)
	}

	assertDiagSummary(t, resp.Diagnostics, diag.SeverityWarning, "Template validation skipped")
}

func TestInstanceModifyPlanUnchangedTemplate(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	hostSvc := newFakeHostService(templateCatalogHostInfo())
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[0]()
	configureResource(t, res, newInstanceClientWithHost(newFakeInstanceService(), hostSvc))

	attrs := instanceAttrs(map[string]any{attrTemplate: instanceTemplate})
	resp := modifyPlan(t, res, attrs, attrs)

	if resp.Diagnostics.HasError() || hasWarning(resp.Diagnostics) {
		t.Errorf("ModifyPlan() with an unchanged template expected no diagnostics, got %v", resp.Diagnostics)
	}
}

func TestInstanceModifyPlanTemplateChanged(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	hostSvc := newFakeHostService(templateCatalogHostInfo())
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[0]()
	configureResource(t, res, newInstanceClientWithHost(newFakeInstanceService(), hostSvc))

	stateAttrs := instanceAttrs(map[string]any{attrTemplate: "template:docker"})
	planAttrs := instanceAttrs(map[string]any{attrTemplate: instanceTemplate})
	resp := modifyPlan(t, res, planAttrs, stateAttrs)

	if resp.Diagnostics.HasError() {
		t.Errorf("ModifyPlan() diagnostics: %v", resp.Diagnostics)
	}

	if !hasWarning(resp.Diagnostics) {
		t.Fatal("ModifyPlan() expected a warning when the template changed to a moving target, got none")
	}
}

func TestInstanceModifyPlanInfoFails(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	hostSvc := newFakeHostService(templateCatalogHostInfo())
	hostSvc.infoErr = errFakeOp
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[0]()
	configureResource(t, res, newInstanceClientWithHost(newFakeInstanceService(), hostSvc))

	resp := modifyPlan(t, res, instanceAttrs(map[string]any{attrTemplate: templateMissingRef}), nil)

	if resp.Diagnostics.HasError() {
		t.Errorf("ModifyPlan() on Info failure expected no error diagnostics, got %v", resp.Diagnostics)
	}

	assertDiagSummary(t, resp.Diagnostics, diag.SeverityWarning, "Template validation skipped")
}

// TestTemplateValidationWarning pins the F35 visible skip: when the host
// cannot be resolved, template validation is skipped — but the skip must be
// surfaced as a warning instead of passing silently behind a misconfigured host.
func TestTemplateValidationWarning(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[0]()
	configureResource(t, res, newInstanceClient(newFakeInstanceService()))

	resp := modifyPlan(t, res, instanceAttrs(map[string]any{
		attrTemplate: instanceTemplate,
		attrHost:     unknownHost,
	}), nil)

	if resp.Diagnostics.HasError() {
		t.Errorf("ModifyPlan() on unknown host expected no error diagnostics, got %v", resp.Diagnostics)
	}

	assertDiagSummary(t, resp.Diagnostics, diag.SeverityWarning, "Template validation skipped")
	assertDiagDetail(t, resp.Diagnostics, unknownHost)
}

func TestInstanceModifyPlanNilHostService(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[0]()
	configureResource(t, res, newInstanceClient(newFakeInstanceService()))

	resp := modifyPlan(t, res, instanceAttrs(map[string]any{attrTemplate: templateMissingRef}), nil)

	if resp.Diagnostics.HasError() || hasWarning(resp.Diagnostics) {
		t.Errorf("ModifyPlan() with a nil host service expected no diagnostics, got %v", resp.Diagnostics)
	}
}

func TestInstanceModifyPlanMalformedPlan(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	hostSvc := newFakeHostService(templateCatalogHostInfo())
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[0]()
	configureResource(t, res, newInstanceClientWithHost(newFakeInstanceService(), hostSvc))

	var schemaResp resource.SchemaResponse
	res.Schema(context.Background(), resource.SchemaRequest{}, &schemaResp)

	// A known list value cannot decode into the object schema — a null
	// value would decode as an all-null model instead.
	raw := tftypes.NewValue(tftypes.List{ElementType: tftypes.String},
		[]tftypes.Value{tftypes.NewValue(tftypes.String, "x")})
	plan := tfsdk.Plan{Schema: schemaResp.Schema, Raw: raw}

	resp := modifyPlanWith(t, res, plan, nullState(t, res))

	if !resp.Diagnostics.HasError() {
		t.Fatal("ModifyPlan() expected an error for a malformed plan, got none")
	}
}

func TestInstanceModifyPlanDestroy(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	hostSvc := newFakeHostService(templateCatalogHostInfo())
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[0]()
	configureResource(t, res, newInstanceClientWithHost(newFakeInstanceService(), hostSvc))

	resp := modifyPlanWith(t, res, nullPlan(t, res), nullState(t, res))

	if resp.Diagnostics.HasError() || hasWarning(resp.Diagnostics) {
		t.Errorf("ModifyPlan() on destroy expected no diagnostics, got %v", resp.Diagnostics)
	}
}
