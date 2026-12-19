package provider_test

import (
	"context"
	"maps"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-go/tftypes"

	"github.com/motim/terraform-provider-lima/internal/domain"
	"github.com/motim/terraform-provider-lima/internal/helpers"
	limaProvider "github.com/motim/terraform-provider-lima/internal/provider"
)

// snapshotAttrs builds the base attribute map for snapshot requests.
func snapshotAttrs(overrides map[string]any) map[string]any {
	attrs := map[string]any{
		attrInstance: instanceName,
		attrTag:      snapshotTag,
	}

	maps.Copy(attrs, overrides)

	return attrs
}

// snapshotStateAttrs builds the full state attribute map for a created snapshot.
func snapshotStateAttrs() map[string]any {
	return snapshotAttrs(map[string]any{
		attrID:        hostNameLocal + "/" + snapshotID,
		attrCreatedAt: snapshotCreatedAt,
	})
}

// snapshotNullPlan builds an all-null plan value, as sent for a destroy.
func snapshotNullPlan(t *testing.T, res resource.Resource) tfsdk.Plan {
	t.Helper()

	return tfsdk.Plan(nullState(t, res))
}

func TestSnapshotMetadata(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	p := limaProvider.New(nil, "0.1.0")
	res := p.Resources(context.Background())[3]()

	var resp resource.MetadataResponse
	res.Metadata(context.Background(), resource.MetadataRequest{ProviderTypeName: providerTypeName}, &resp)

	if resp.TypeName != "lima_snapshot" {
		t.Errorf("TypeName = %q, want %q", resp.TypeName, "lima_snapshot")
	}
}

func TestSnapshotSchema(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	p := limaProvider.New(nil, "0.1.0")
	res := p.Resources(context.Background())[3]()

	var resp resource.SchemaResponse
	res.Schema(context.Background(), resource.SchemaRequest{}, &resp)

	for _, name := range []string{attrID, attrInstance, attrHost, attrTag, attrCreatedAt} {
		if _, ok := resp.Schema.Attributes[name]; !ok {
			t.Errorf("schema missing attribute %q", name)
		}
	}

	instance := resp.Schema.Attributes[attrInstance]
	if !instance.IsRequired() {
		t.Errorf("instance should be Required")
	}

	tag := resp.Schema.Attributes[attrTag]
	if !tag.IsRequired() {
		t.Errorf("tag should be Required")
	}

	host := resp.Schema.Attributes[attrHost]
	if !host.IsOptional() || !host.IsComputed() {
		t.Errorf("host must be Optional+Computed: terraform rejects Default on non-Computed attributes")
	}
}

func TestSnapshotCreate(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	svc := newFakeSnapshotService()
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[3]()
	configureResource(t, res, newSnapshotClient(svc, nil))

	resp := createResponse(t, res)
	res.Create(context.Background(), createRequest(t, res, snapshotAttrs(nil)), resp)

	for _, d := range resp.Diagnostics {
		t.Fatalf("Create() diagnostic: %s - %s", d.Summary(), d.Detail())
	}

	var model limaProvider.SnapshotModel
	if diags := resp.State.Get(context.Background(), &model); diags.HasError() {
		t.Fatalf("state Get diagnostics: %v", diags)
	}

	if model.ID.ValueString() != hostNameLocal+"/"+snapshotID {
		t.Errorf("state id = %q, want %q", model.ID.ValueString(), hostNameLocal+"/"+snapshotID)
	}

	if model.Tag.ValueString() != snapshotTag {
		t.Errorf("state tag = %q, want %q", model.Tag.ValueString(), snapshotTag)
	}

	if model.CreatedAt.ValueString() != snapshotCreatedAt {
		t.Errorf("state created_at = %q, want %q", model.CreatedAt.ValueString(), snapshotCreatedAt)
	}

	if svc.lastCreate == nil || svc.lastCreate.instance != instanceName || svc.lastCreate.tag != snapshotTag {
		t.Errorf("CreateSnapshot called with %+v, want instance %q tag %q", svc.lastCreate, instanceName, snapshotTag)
	}
}

func TestSnapshotCreateServiceError(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	svc := newFakeSnapshotService()
	svc.createErr = errConfigureBoom
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[3]()
	configureResource(t, res, newSnapshotClient(svc, nil))

	resp := createResponse(t, res)
	res.Create(context.Background(), createRequest(t, res, snapshotAttrs(nil)), resp)

	if !resp.Diagnostics.HasError() {
		t.Error("Create() expected error diagnostic, got none")
	}
}

func TestSnapshotCreateFindError(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	svc := newFakeSnapshotService()
	svc.findErr = domain.ErrSnapshotTagAmbiguous
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[3]()
	configureResource(t, res, newSnapshotClient(svc, nil))

	resp := createResponse(t, res)
	res.Create(context.Background(), createRequest(t, res, snapshotAttrs(nil)), resp)

	if !resp.Diagnostics.HasError() {
		t.Error("Create() expected error diagnostic when tag resolution fails, got none")
	}
}

func TestSnapshotCreateMissingInstance(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	svc := newFakeSnapshotService()
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[3]()
	configureResource(t, res, newSnapshotClient(svc, nil))

	resp := createResponse(t, res)
	res.Create(context.Background(),
		createRequest(t, res, snapshotAttrs(map[string]any{attrInstance: nil})), resp)

	if !resp.Diagnostics.HasError() {
		t.Error("Create() expected error diagnostic for missing instance, got none")
	}

	if svc.lastCreate != nil {
		t.Error("CreateSnapshot should not be called without an instance")
	}
}

func TestSnapshotCreateMissingTag(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	svc := newFakeSnapshotService()
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[3]()
	configureResource(t, res, newSnapshotClient(svc, nil))

	resp := createResponse(t, res)
	res.Create(context.Background(),
		createRequest(t, res, snapshotAttrs(map[string]any{attrTag: nil})), resp)

	if !resp.Diagnostics.HasError() {
		t.Error("Create() expected error diagnostic for missing tag, got none")
	}
}

func TestSnapshotCreateDecodeError(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	svc := newFakeSnapshotService()
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[3]()
	configureResource(t, res, newSnapshotClient(svc, nil))

	resp := createResponse(t, res)
	res.Create(context.Background(), resource.CreateRequest{Plan: malformedPlan(t, res)}, resp)

	if !resp.Diagnostics.HasError() {
		t.Error("Create() expected diagnostic for undecodable plan, got none")
	}
}

func TestSnapshotCreateNotConfigured(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[3]()

	resp := createResponse(t, res)
	res.Create(context.Background(), createRequest(t, res, snapshotAttrs(nil)), resp)

	if !resp.Diagnostics.HasError() {
		t.Error("Create() expected error diagnostic without service, got none")
	}
}

func TestSnapshotRead(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	svc := newFakeSnapshotService()
	svc.snapshots[instanceName] = []domain.Snapshot{baseSnapshot(snapshotID, snapshotTag)}
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[3]()
	configureResource(t, res, newSnapshotClient(svc, newFakeInstanceService()))

	resp := readResponse(t, res, snapshotStateAttrs())
	res.Read(context.Background(), readRequest(t, res, snapshotStateAttrs()), resp)

	for _, d := range resp.Diagnostics {
		t.Fatalf("Read() diagnostic: %s - %s", d.Summary(), d.Detail())
	}

	var model limaProvider.SnapshotModel
	if diags := resp.State.Get(context.Background(), &model); diags.HasError() {
		t.Fatalf("state Get diagnostics: %v", diags)
	}

	if model.ID.ValueString() != hostNameLocal+"/"+snapshotID {
		t.Errorf("state id = %q, want %q", model.ID.ValueString(), hostNameLocal+"/"+snapshotID)
	}

	if model.CreatedAt.ValueString() != snapshotCreatedAt {
		t.Errorf("state created_at = %q, want %q", model.CreatedAt.ValueString(), snapshotCreatedAt)
	}
}

func TestSnapshotReadSnapshotGone(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	svc := newFakeSnapshotService()
	svc.snapshots[instanceName] = []domain.Snapshot{}
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[3]()
	configureResource(t, res, newSnapshotClient(svc, newFakeInstanceService()))

	resp := readResponse(t, res, snapshotStateAttrs())
	res.Read(context.Background(), readRequest(t, res, snapshotStateAttrs()), resp)

	for _, d := range resp.Diagnostics {
		t.Fatalf("Read() diagnostic: %s - %s", d.Summary(), d.Detail())
	}

	if !resp.State.Raw.IsNull() {
		t.Error("state should be removed when the snapshot is gone")
	}
}

func TestSnapshotReadInstanceGone(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	svc := newFakeSnapshotService()
	svc.listErr = errConfigureBoom
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[3]()
	configureResource(t, res, newSnapshotClient(svc, newFakeInstanceService()))

	resp := readResponse(t, res, snapshotStateAttrs())
	res.Read(context.Background(), readRequest(t, res, snapshotStateAttrs()), resp)

	for _, d := range resp.Diagnostics {
		t.Fatalf("Read() diagnostic: %s - %s", d.Summary(), d.Detail())
	}

	if !resp.State.Raw.IsNull() {
		t.Error("state should be removed when the instance is gone")
	}
}

func TestSnapshotReadInstanceAliveListError(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	svc := newFakeSnapshotService()
	svc.listErr = errConfigureBoom
	inst := newFakeInstanceService()
	inst.instances[instanceName] = baseInstance()
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[3]()
	configureResource(t, res, newSnapshotClient(svc, inst))

	resp := readResponse(t, res, snapshotStateAttrs())
	res.Read(context.Background(), readRequest(t, res, snapshotStateAttrs()), resp)

	if !resp.Diagnostics.HasError() {
		t.Error("Read() expected error diagnostic when the instance exists but listing fails, got none")
	}
}

func TestSnapshotReadDecodeError(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	svc := newFakeSnapshotService()
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[3]()
	configureResource(t, res, newSnapshotClient(svc, newFakeInstanceService()))

	resp := &resource.ReadResponse{State: malformedState(t, res)}
	res.Read(context.Background(), resource.ReadRequest{State: malformedState(t, res)}, resp)

	if !resp.Diagnostics.HasError() {
		t.Error("Read() expected diagnostic for undecodable state, got none")
	}
}

func TestSnapshotReadNotConfigured(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[3]()

	resp := readResponse(t, res, snapshotStateAttrs())
	res.Read(context.Background(), readRequest(t, res, snapshotStateAttrs()), resp)

	if !resp.Diagnostics.HasError() {
		t.Error("Read() expected error diagnostic without service, got none")
	}
}

func TestSnapshotUpdate(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	svc := newFakeSnapshotService()
	svc.snapshots[instanceName] = []domain.Snapshot{baseSnapshot(snapshotID, snapshotTag)}
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[3]()
	configureResource(t, res, newSnapshotClient(svc, newFakeInstanceService()))

	req := updateRequest(t, res, snapshotAttrs(nil), snapshotStateAttrs())
	resp := updateResponse(t, res)
	res.Update(context.Background(), req, resp)

	for _, d := range resp.Diagnostics {
		t.Fatalf("Update() diagnostic: %s - %s", d.Summary(), d.Detail())
	}

	var model limaProvider.SnapshotModel
	if diags := resp.State.Get(context.Background(), &model); diags.HasError() {
		t.Fatalf("state Get diagnostics: %v", diags)
	}

	if model.ID.ValueString() != hostNameLocal+"/"+snapshotID {
		t.Errorf("state id = %q, want %q", model.ID.ValueString(), hostNameLocal+"/"+snapshotID)
	}
}

func TestSnapshotUpdateRefreshFailureIsSilent(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	svc := newFakeSnapshotService()
	svc.findErr = domain.ErrSnapshotTagAmbiguous
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[3]()
	configureResource(t, res, newSnapshotClient(svc, newFakeInstanceService()))

	req := updateRequest(t, res, snapshotAttrs(nil), snapshotStateAttrs())
	resp := updateResponse(t, res)
	res.Update(context.Background(), req, resp)

	for _, d := range resp.Diagnostics {
		t.Fatalf("Update() diagnostic: %s - %s", d.Summary(), d.Detail())
	}
}

func TestSnapshotUpdateDecodeError(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	svc := newFakeSnapshotService()
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[3]()
	configureResource(t, res, newSnapshotClient(svc, newFakeInstanceService()))

	req := resource.UpdateRequest{Plan: malformedPlan(t, res), State: nullState(t, res)}
	resp := updateResponse(t, res)
	res.Update(context.Background(), req, resp)

	if !resp.Diagnostics.HasError() {
		t.Error("Update() expected diagnostic for undecodable plan, got none")
	}
}

func TestSnapshotUpdateNotConfigured(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[3]()

	req := updateRequest(t, res, snapshotAttrs(nil), snapshotStateAttrs())
	resp := updateResponse(t, res)
	res.Update(context.Background(), req, resp)

	if !resp.Diagnostics.HasError() {
		t.Error("Update() expected error diagnostic without service, got none")
	}
}

func TestSnapshotDelete(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	svc := newFakeSnapshotService()
	svc.snapshots[instanceName] = []domain.Snapshot{baseSnapshot(snapshotID, snapshotTag)}
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[3]()
	configureResource(t, res, newSnapshotClient(svc, newFakeInstanceService()))

	resp := deleteResponse(t, res)
	res.Delete(context.Background(), deleteRequest(t, res, snapshotStateAttrs()), resp)

	for _, d := range resp.Diagnostics {
		t.Fatalf("Delete() diagnostic: %s - %s", d.Summary(), d.Detail())
	}

	if svc.lastDelete == nil || svc.lastDelete.id != snapshotID {
		t.Errorf("DeleteSnapshot called with %+v, want id %q", svc.lastDelete, snapshotID)
	}

	if len(svc.snapshots[instanceName]) != 0 {
		t.Error("snapshot should be removed from the fake store")
	}
}

func TestSnapshotDeleteAlreadyGone(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	svc := newFakeSnapshotService()
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[3]()
	configureResource(t, res, newSnapshotClient(svc, newFakeInstanceService()))

	resp := deleteResponse(t, res)
	res.Delete(context.Background(),
		deleteRequest(t, res, snapshotAttrs(map[string]any{attrID: hostNameLocal + "/snap-x"})), resp)

	for _, d := range resp.Diagnostics {
		t.Fatalf("Delete() diagnostic for already-gone snapshot: %s - %s", d.Summary(), d.Detail())
	}
}

func TestSnapshotDeleteInstanceGone(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	svc := newFakeSnapshotService()
	svc.deleteErr = errConfigureBoom
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[3]()
	configureResource(t, res, newSnapshotClient(svc, newFakeInstanceService()))

	resp := deleteResponse(t, res)
	res.Delete(context.Background(), deleteRequest(t, res, snapshotStateAttrs()), resp)

	for _, d := range resp.Diagnostics {
		t.Fatalf("Delete() diagnostic when instance is gone: %s - %s", d.Summary(), d.Detail())
	}
}

func TestSnapshotDeleteError(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	svc := newFakeSnapshotService()
	svc.deleteErr = errConfigureBoom
	inst := newFakeInstanceService()
	inst.instances[instanceName] = baseInstance()
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[3]()
	configureResource(t, res, newSnapshotClient(svc, inst))

	resp := deleteResponse(t, res)
	res.Delete(context.Background(), deleteRequest(t, res, snapshotStateAttrs()), resp)

	if !resp.Diagnostics.HasError() {
		t.Error("Delete() expected error diagnostic when the delete fails, got none")
	}
}

func TestSnapshotDeleteDecodeError(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	svc := newFakeSnapshotService()
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[3]()
	configureResource(t, res, newSnapshotClient(svc, newFakeInstanceService()))

	resp := deleteResponse(t, res)
	res.Delete(context.Background(), resource.DeleteRequest{State: malformedState(t, res)}, resp)

	if !resp.Diagnostics.HasError() {
		t.Error("Delete() expected diagnostic for undecodable state, got none")
	}
}

func TestSnapshotDeleteNotConfigured(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[3]()

	resp := deleteResponse(t, res)
	res.Delete(context.Background(), deleteRequest(t, res, snapshotStateAttrs()), resp)

	if !resp.Diagnostics.HasError() {
		t.Error("Delete() expected error diagnostic without service, got none")
	}
}

func TestSnapshotImportState(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	svc := newFakeSnapshotService()
	svc.snapshots[instanceName] = []domain.Snapshot{baseSnapshot(snapshotID, snapshotTag)}
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[3]()
	configureResource(t, res, newSnapshotClient(svc, nil))

	importID := hostNameLocal + "/" + instanceName + "/" + snapshotTag
	resp := importResponse(t, res)

	withImport, ok := res.(resource.ResourceWithImportState)
	if !ok {
		t.Fatalf("resource does not implement ResourceWithImportState (%T)", res)
	}

	withImport.ImportState(context.Background(), resource.ImportStateRequest{ID: importID}, resp)

	for _, d := range resp.Diagnostics {
		t.Fatalf("ImportState() diagnostic: %s - %s", d.Summary(), d.Detail())
	}

	var model limaProvider.SnapshotModel
	if diags := resp.State.Get(context.Background(), &model); diags.HasError() {
		t.Fatalf("state Get diagnostics: %v", diags)
	}

	if model.ID.ValueString() != hostNameLocal+"/"+snapshotID {
		t.Errorf("state id = %q, want %q", model.ID.ValueString(), hostNameLocal+"/"+snapshotID)
	}

	if model.Host.ValueString() != hostNameLocal {
		t.Errorf("state host = %q, want %q", model.Host.ValueString(), hostNameLocal)
	}

	if model.Instance.ValueString() != instanceName {
		t.Errorf("state instance = %q, want %q", model.Instance.ValueString(), instanceName)
	}

	if model.Tag.ValueString() != snapshotTag {
		t.Errorf("state tag = %q, want %q", model.Tag.ValueString(), snapshotTag)
	}
}

func TestSnapshotImportStateInvalidID(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	svc := newFakeSnapshotService()
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[3]()
	configureResource(t, res, newSnapshotClient(svc, nil))

	for _, importID := range []string{"no-slash", "/tag", instanceName + "/", slashedName, "a/b/c/d"} {
		resp := importResponse(t, res)

		withImport, ok := res.(resource.ResourceWithImportState)
		if !ok {
			t.Fatalf("resource does not implement ResourceWithImportState (%T)", res)
		}

		withImport.ImportState(context.Background(), resource.ImportStateRequest{ID: importID}, resp)

		if !resp.Diagnostics.HasError() {
			t.Errorf("ImportState(%q) expected error diagnostic, got none", importID)
		}
	}
}

func TestSnapshotImportStateNotFound(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	svc := newFakeSnapshotService()
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[3]()
	configureResource(t, res, newSnapshotClient(svc, nil))

	resp := importResponse(t, res)

	withImport, ok := res.(resource.ResourceWithImportState)
	if !ok {
		t.Fatalf("resource does not implement ResourceWithImportState (%T)", res)
	}

	withImport.ImportState(
		context.Background(),
		resource.ImportStateRequest{ID: hostNameLocal + "/" + instanceName + "/missing-tag"},
		resp,
	)

	if !resp.Diagnostics.HasError() {
		t.Error("ImportState() expected error diagnostic for unknown tag, got none")
	}
}

func TestSnapshotImportStateNotConfigured(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[3]()

	resp := importResponse(t, res)

	withImport, ok := res.(resource.ResourceWithImportState)
	if !ok {
		t.Fatalf("resource does not implement ResourceWithImportState (%T)", res)
	}

	withImport.ImportState(context.Background(), resource.ImportStateRequest{ID: slashedName}, resp)

	if !resp.Diagnostics.HasError() {
		t.Error("ImportState() expected error diagnostic without service, got none")
	}
}

func modifyPlan(t *testing.T, res resource.Resource, planAttrs map[string]any, stateAttrs map[string]any,
) *resource.ModifyPlanResponse {
	t.Helper()

	plan := tfsdkPlan(t, res, planAttrs)
	state := nullState(t, res)

	if stateAttrs != nil {
		state = stateWith(t, res, stateAttrs)
	}

	resp := &resource.ModifyPlanResponse{Plan: plan}

	withModify, ok := res.(resource.ResourceWithModifyPlan)
	if !ok {
		t.Fatalf("resource does not implement ResourceWithModifyPlan (%T)", res)
	}

	withModify.ModifyPlan(context.Background(), resource.ModifyPlanRequest{Plan: plan, State: state}, resp)

	return resp
}

func hasWarning(diagnostics diag.Diagnostics) bool {
	for _, d := range diagnostics {
		if d.Severity() == diag.SeverityWarning {
			return true
		}
	}

	return false
}

func TestSnapshotModifyPlanWarnsOnVZBackend(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	svc := newFakeSnapshotService()
	inst := newFakeInstanceService()
	inst.instances[instanceName] = baseInstance() // VZ by default.
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[3]()
	configureResource(t, res, newSnapshotClient(svc, inst))

	resp := modifyPlan(t, res, snapshotAttrs(nil), nil)

	if !hasWarning(resp.Diagnostics) {
		t.Error("ModifyPlan() expected a warning for a VZ instance, got none")
	}

	if resp.Plan.Raw.IsNull() {
		t.Error("ModifyPlan() should preserve the plan")
	}
}

func TestSnapshotModifyPlanNoWarningOnQEMU(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	svc := newFakeSnapshotService()
	inst := newFakeInstanceService()
	qemu := baseInstance()
	qemu.Type = domain.InstanceTypeQEMU
	inst.instances[instanceName] = qemu
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[3]()
	configureResource(t, res, newSnapshotClient(svc, inst))

	resp := modifyPlan(t, res, snapshotAttrs(nil), nil)

	if resp.Diagnostics.HasError() {
		t.Errorf("ModifyPlan() diagnostics: %v", resp.Diagnostics)
	}

	if hasWarning(resp.Diagnostics) {
		t.Error("ModifyPlan() should not warn for a QEMU instance")
	}
}

func TestSnapshotModifyPlanDestroy(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	svc := newFakeSnapshotService()
	inst := newFakeInstanceService()
	inst.instances[instanceName] = baseInstance()
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[3]()
	configureResource(t, res, newSnapshotClient(svc, inst))

	plan := snapshotNullPlan(t, res)
	resp := &resource.ModifyPlanResponse{Plan: plan}

	withModify, ok := res.(resource.ResourceWithModifyPlan)
	if !ok {
		t.Fatalf("resource does not implement ResourceWithModifyPlan (%T)", res)
	}

	withModify.ModifyPlan(context.Background(),
		resource.ModifyPlanRequest{Plan: plan, State: nullState(t, res)}, resp)

	if resp.Diagnostics.HasError() || hasWarning(resp.Diagnostics) {
		t.Errorf("ModifyPlan() for a destroy should be silent, got %v", resp.Diagnostics)
	}
}

func TestSnapshotModifyPlanNoChange(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	svc := newFakeSnapshotService()
	inst := newFakeInstanceService()
	inst.instances[instanceName] = baseInstance()
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[3]()
	configureResource(t, res, newSnapshotClient(svc, inst))

	resp := modifyPlan(t, res, snapshotStateAttrs(), snapshotStateAttrs())

	if hasWarning(resp.Diagnostics) {
		t.Error("ModifyPlan() should not warn when the plan equals the state")
	}
}

func TestSnapshotModifyPlanNullInstance(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	svc := newFakeSnapshotService()
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[3]()
	configureResource(t, res, newSnapshotClient(svc, newFakeInstanceService()))

	resp := modifyPlan(t, res, snapshotAttrs(map[string]any{attrInstance: nil}), nil)

	if resp.Diagnostics.HasError() || hasWarning(resp.Diagnostics) {
		t.Errorf("ModifyPlan() with a null instance should be silent, got %v", resp.Diagnostics)
	}
}

func TestSnapshotModifyPlanInstanceLookupError(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	svc := newFakeSnapshotService()
	inst := newFakeInstanceService()
	inst.listErr = errConfigureBoom
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[3]()
	configureResource(t, res, newSnapshotClient(svc, inst))

	resp := modifyPlan(t, res, snapshotAttrs(nil), nil)

	if resp.Diagnostics.HasError() || hasWarning(resp.Diagnostics) {
		t.Errorf("ModifyPlan() should skip the check when the instance lookup fails, got %v", resp.Diagnostics)
	}
}

func TestSnapshotModifyPlanNotConfigured(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[3]()

	plan := tfsdkPlan(t, res, snapshotAttrs(nil))
	resp := &resource.ModifyPlanResponse{Plan: plan}

	withModify, ok := res.(resource.ResourceWithModifyPlan)
	if !ok {
		t.Fatalf("resource does not implement ResourceWithModifyPlan (%T)", res)
	}

	withModify.ModifyPlan(context.Background(),
		resource.ModifyPlanRequest{Plan: plan, State: nullState(t, res)}, resp)

	if resp.Diagnostics.HasError() {
		t.Errorf("ModifyPlan() without service should be silent, got %v", resp.Diagnostics)
	}
}

func TestSnapshotModifyPlanDecodeError(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	svc := newFakeSnapshotService()
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[3]()
	configureResource(t, res, newSnapshotClient(svc, newFakeInstanceService()))

	// A primitive value cannot decode into the object schema, and unlike a
	// typed null it is not mistaken for a destroy plan.
	var schemaResp resource.SchemaResponse
	res.Schema(context.Background(), resource.SchemaRequest{}, &schemaResp)

	plan := tfsdk.Plan{
		Schema: schemaResp.Schema,
		Raw:    tftypes.NewValue(tftypes.String, "not-an-object"),
	}

	resp := &resource.ModifyPlanResponse{Plan: plan}

	withModify, ok := res.(resource.ResourceWithModifyPlan)
	if !ok {
		t.Fatalf("resource does not implement ResourceWithModifyPlan (%T)", res)
	}

	withModify.ModifyPlan(context.Background(),
		resource.ModifyPlanRequest{Plan: plan, State: nullState(t, res)}, resp)

	if !resp.Diagnostics.HasError() {
		t.Error("ModifyPlan() expected diagnostic for undecodable plan, got none")
	}
}

func TestSnapshotModelApplySnapshotNilCreatedAt(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	var model limaProvider.SnapshotModel
	model.ApplySnapshot(domain.Snapshot{ID: snapshotID, Tag: snapshotTag, CreatedAt: nil})

	if !model.CreatedAt.IsNull() {
		t.Errorf("CreatedAt = %v, want null when the backend reports no time", model.CreatedAt)
	}
}

func TestSnapshotCreateWithHost(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	remoteSvc := newFakeSnapshotService()
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[3]()
	configureResource(t, res,
		newSnapshotClientWithRemote(newFakeSnapshotService(), newFakeInstanceService(), remoteSvc, hostNameCI))

	createModel(t, res, snapshotAttrs(map[string]any{attrHost: hostNameCI}),
		func(model limaProvider.SnapshotModel) {
			if remoteSvc.lastCreate == nil {
				t.Fatal("remote snapshot service did not receive CreateSnapshot")
			}

			if model.ID.ValueString() != hostNameCI+"/"+snapshotID {
				t.Errorf("state id = %q, want %q", model.ID.ValueString(), hostNameCI+"/"+snapshotID)
			}
		})
}

func TestSnapshotCreateUnknownHost(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[3]()
	configureResource(t, res, newSnapshotClient(newFakeSnapshotService(), newFakeInstanceService()))

	assertCreateUnknownHost(t, res, snapshotAttrs(map[string]any{attrHost: unknownHost}))
}

func TestSnapshotReadUnknownHost(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[3]()
	configureResource(t, res, newSnapshotClient(newFakeSnapshotService(), newFakeInstanceService()))

	assertReadUnknownHost(t, res, snapshotAttrs(map[string]any{
		attrHost: unknownHost,
		attrID:   hostNameLocal + "/" + snapshotID,
	}))
}

func TestSnapshotReadInvalidStateID(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	svc := newFakeSnapshotService()
	svc.snapshots[instanceName] = []domain.Snapshot{baseSnapshot(snapshotID, snapshotTag)}
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[3]()
	configureResource(t, res, newSnapshotClient(svc, newFakeInstanceService()))

	resp := readResponse(t, res, snapshotAttrs(map[string]any{attrID: nosepID}))
	res.Read(context.Background(), readRequest(t, res, snapshotAttrs(nil)), resp)

	if !resp.Diagnostics.HasError() {
		t.Error("Read() with unqualified state ID expected error diagnostic, got none")
	}
}

func TestSnapshotUpdateUnknownHost(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[3]()
	configureResource(t, res, newSnapshotClient(newFakeSnapshotService(), newFakeInstanceService()))

	assertUpdateUnknownHost(t, res,
		snapshotAttrs(map[string]any{attrHost: unknownHost}), snapshotStateAttrs())
}

func TestSnapshotDeleteUnknownHost(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[3]()
	configureResource(t, res, newSnapshotClient(newFakeSnapshotService(), newFakeInstanceService()))

	assertDeleteUnknownHost(t, res, snapshotAttrs(map[string]any{
		attrHost: unknownHost,
		attrID:   hostNameLocal + "/" + snapshotID,
	}))
}

func TestSnapshotDeleteInvalidStateID(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[3]()
	configureResource(t, res, newSnapshotClient(newFakeSnapshotService(), newFakeInstanceService()))

	resp := deleteResponse(t, res)
	res.Delete(context.Background(),
		deleteRequest(t, res, snapshotAttrs(map[string]any{attrID: nosepID})), resp)

	if !resp.Diagnostics.HasError() {
		t.Error("Delete() with unqualified state ID expected error diagnostic, got none")
	}
}

func TestSnapshotImportRemote(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	remoteSvc := newFakeSnapshotService()
	remoteSvc.snapshots[instanceName] = []domain.Snapshot{baseSnapshot(snapshotID, snapshotTag)}
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[3]()
	configureResource(t, res,
		newSnapshotClientWithRemote(newFakeSnapshotService(), newFakeInstanceService(), remoteSvc, hostNameCI))

	importID := hostNameCI + "/" + instanceName + "/" + snapshotTag

	importRemoteModel(t, res, importID, func(model limaProvider.SnapshotModel) {
		if model.ID.ValueString() != hostNameCI+"/"+snapshotID {
			t.Errorf("state id = %q, want %q", model.ID.ValueString(), hostNameCI+"/"+snapshotID)
		}

		if model.Host.ValueString() != hostNameCI {
			t.Errorf("state host = %q, want %q", model.Host.ValueString(), hostNameCI)
		}

		if model.Instance.ValueString() != instanceName {
			t.Errorf("state instance = %q, want %q", model.Instance.ValueString(), instanceName)
		}

		if model.Tag.ValueString() != snapshotTag {
			t.Errorf("state tag = %q, want %q", model.Tag.ValueString(), snapshotTag)
		}
	})
}

func TestSnapshotImportUnknownHost(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[3]()
	configureResource(t, res, newSnapshotClient(newFakeSnapshotService(), newFakeInstanceService()))

	importID := unknownHost + "/" + instanceName + "/" + snapshotTag

	resp := importResponse(t, res)

	withImport, ok := res.(resource.ResourceWithImportState)
	if !ok {
		t.Fatalf("resource does not implement ResourceWithImportState (%T)", res)
	}

	withImport.ImportState(context.Background(), resource.ImportStateRequest{ID: importID}, resp)

	if !diagsContainInvalidHost(resp.Diagnostics) {
		t.Errorf("ImportState() diagnostics = %v, want an Invalid Host diagnostic", resp.Diagnostics)
	}
}

func TestSnapshotModifyPlanUnknownHost(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	svc := newFakeSnapshotService()
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[3]()
	configureResource(t, res, newSnapshotClient(svc, newFakeInstanceService()))

	resp := modifyPlan(t, res, snapshotAttrs(map[string]any{attrHost: unknownHost}), nil)

	if resp.Diagnostics.HasError() {
		t.Errorf("ModifyPlan() diagnostics = %v, want none (best-effort skip)", resp.Diagnostics)
	}
}

// TestSnapshotOrphanDiagnostic pins the F16 orphan-aware diagnostic: when
// the snapshot WAS created in Lima but the tag resolution fails, the
// diagnostic must say so and give the reconcile remedy (list, then delete
// by id).
func TestSnapshotOrphanDiagnostic(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	svc := newFakeSnapshotService()
	svc.findErr = domain.ErrSnapshotTagAmbiguous
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[3]()
	configureResource(t, res, newSnapshotClient(svc, nil))

	resp := createResponse(t, res)
	res.Create(context.Background(), createRequest(t, res, snapshotAttrs(nil)), resp)

	if !resp.Diagnostics.HasError() {
		t.Fatal("Create() expected error diagnostic, got none")
	}

	detail := resp.Diagnostics[0].Detail()

	for _, want := range []string{"created", instanceName, snapshotTag,
		"limactl snapshot list", "limactl snapshot delete"} {
		if !strings.Contains(detail, want) {
			t.Errorf("Create() diagnostic detail = %q, want substring %q", detail, want)
		}
	}
}
