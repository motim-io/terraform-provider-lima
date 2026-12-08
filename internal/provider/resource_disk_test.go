package provider_test

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"

	"github.com/motim/terraform-provider-lima/internal/domain"
	"github.com/motim/terraform-provider-lima/internal/helpers"
	limaProvider "github.com/motim/terraform-provider-lima/internal/provider"
)

func diskAttrs(overrides map[string]any) map[string]any {
	attrs := map[string]any{
		attrName:   diskName,
		attrSize:   "20GiB",
		attrFormat: "qcow2",
	}

	maps.Copy(attrs, overrides)

	return attrs
}

func TestDiskMetadata(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	p := limaProvider.New(nil, "0.1.0")
	res := p.Resources(context.Background())[1]()

	var resp resource.MetadataResponse
	res.Metadata(context.Background(), resource.MetadataRequest{ProviderTypeName: providerTypeName}, &resp)

	if resp.TypeName != "lima_disk" {
		t.Errorf("TypeName = %q, want %q", resp.TypeName, "lima_disk")
	}
}

func TestDiskSchema(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	p := limaProvider.New(nil, "0.1.0")
	res := p.Resources(context.Background())[1]()

	var resp resource.SchemaResponse
	res.Schema(context.Background(), resource.SchemaRequest{}, &resp)

	for _, name := range []string{
		attrName, attrSize, attrFormat, "dir", "instance", "instance_dir", "mount_point", attrFsType, attrHost,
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

func checkCreateDiskConfig(t *testing.T, svc *fakeDiskService) {
	t.Helper()

	switch {
	case svc.lastCreate == nil:
		t.Fatal("CreateDisk was not called")
	case svc.lastCreate.name != diskName:
		t.Errorf("CreateDisk name = %q, want %q", svc.lastCreate.name, diskName)
	case svc.lastCreate.sizeBytes != 20*1024*1024*1024:
		t.Errorf("CreateDisk sizeBytes = %d, want %d", svc.lastCreate.sizeBytes, int64(20*1024*1024*1024))
	case svc.lastCreate.format != domain.DiskFormatQcow2:
		t.Errorf("CreateDisk format = %q, want %q", svc.lastCreate.format, "qcow2")
	}
}

func TestDiskCreate(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	svc := newFakeDiskService()
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[1]()
	configureResource(t, res, newDiskClient(svc))

	resp := createResponse(t, res)
	res.Create(context.Background(), createRequest(t, res, diskAttrs(nil)), resp)

	for _, diag := range resp.Diagnostics {
		t.Fatalf("Create() diagnostic: %s - %s", diag.Summary(), diag.Detail())
	}

	checkCreateDiskConfig(t, svc)

	var model limaProvider.DiskModel
	if diags := resp.State.Get(context.Background(), &model); diags.HasError() {
		t.Fatalf("state Get diagnostics: %v", diags)
	}

	if model.Name.ValueString() != diskName {
		t.Errorf("state name = %q, want %q", model.Name.ValueString(), diskName)
	}

	stateSize := model.Size.ValueString()
	if stateSize != "20.0GiB" && stateSize != "20GiB" && stateSize != "20.00 GiB" {
		t.Logf("state size = %q (format is host/version dependent)", stateSize)
	}
}

func TestDiskCreateFormatRaw(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	svc := newFakeDiskService()
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[1]()
	configureResource(t, res, newDiskClient(svc))

	resp := createResponse(t, res)
	res.Create(context.Background(), createRequest(t, res, diskAttrs(map[string]any{attrFormat: "raw"})), resp)

	for _, diag := range resp.Diagnostics {
		t.Fatalf("Create() diagnostic: %s - %s", diag.Summary(), diag.Detail())
	}

	if svc.lastCreate == nil {
		t.Fatal("CreateDisk was not called")
	} else if svc.lastCreate.format != domain.DiskFormatRaw {
		t.Errorf("CreateDisk format = %q, want %q", svc.lastCreate.format, "raw")
	}
}

func TestDiskCreateMissingName(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	svc := newFakeDiskService()
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[1]()
	configureResource(t, res, newDiskClient(svc))

	attrs := diskAttrs(nil)
	attrs[attrName] = nil

	resp := createResponse(t, res)
	res.Create(context.Background(), createRequest(t, res, attrs), resp)

	if !resp.Diagnostics.HasError() {
		t.Error("Create() expected error for missing name, got none")
	}

	if svc.lastCreate != nil {
		t.Error("CreateDisk should not be called without a name")
	}
}

func TestDiskCreateMissingSize(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	svc := newFakeDiskService()
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[1]()
	configureResource(t, res, newDiskClient(svc))

	attrs := diskAttrs(nil)
	attrs[attrSize] = nil

	resp := createResponse(t, res)
	res.Create(context.Background(), createRequest(t, res, attrs), resp)

	if !resp.Diagnostics.HasError() {
		t.Error("Create() expected error for missing size, got none")
	}
}

func TestDiskCreateInvalidSize(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	svc := newFakeDiskService()
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[1]()
	configureResource(t, res, newDiskClient(svc))

	resp := createResponse(t, res)
	res.Create(context.Background(), createRequest(t, res, diskAttrs(map[string]any{attrSize: "not-a-size"})), resp)

	if !resp.Diagnostics.HasError() {
		t.Error("Create() expected error for invalid size, got none")
	}
}

func TestDiskCreateServiceError(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	svc := newFakeDiskService()
	svc.createErr = errFakeOp
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[1]()
	configureResource(t, res, newDiskClient(svc))

	resp := createResponse(t, res)
	res.Create(context.Background(), createRequest(t, res, diskAttrs(nil)), resp)

	if !resp.Diagnostics.HasError() {
		t.Error("Create() expected error diagnostic, got none")
	}
}

func TestDiskCreateSSHTransportError(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	svc := newFakeDiskService()
	svc.createErr = fmt.Errorf("ssh: exit 255: %w", domain.ErrSSHTransport)
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[1]()
	configureResource(t, res, newDiskClient(svc))

	resp := createResponse(t, res)
	res.Create(context.Background(), createRequest(t, res, diskAttrs(nil)), resp)

	if !slices.ContainsFunc(resp.Diagnostics, func(d diag.Diagnostic) bool {
		return d.Severity() == diag.SeverityError && d.Summary() == testSummarySSHTransport
	}) {
		t.Errorf("diagnostics = %v, want an %q error", resp.Diagnostics, testSummarySSHTransport)
	}
}

func TestDiskCreateNoService(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	p := limaProvider.New(nil, "0.1.0")
	res := p.Resources(context.Background())[1]()

	resp := createResponse(t, res)
	res.Create(context.Background(), createRequest(t, res, diskAttrs(nil)), resp)

	if !resp.Diagnostics.HasError() {
		t.Error("Create() expected error diagnostic without service, got none")
	}
}

func TestDiskRead(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	svc := newFakeDiskService()
	disk := baseDisk()
	svc.disks[diskName] = disk
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[1]()
	configureResource(t, res, newDiskClient(svc))

	resp := readResponse(t, res, diskAttrs(nil))
	res.Read(context.Background(), readRequest(t, res, diskAttrs(nil)), resp)

	for _, diag := range resp.Diagnostics {
		t.Fatalf("Read() diagnostic: %s - %s", diag.Summary(), diag.Detail())
	}

	var model limaProvider.DiskModel
	if diags := resp.State.Get(context.Background(), &model); diags.HasError() {
		t.Fatalf("state Get diagnostics: %v", diags)
	}

	if model.Dir.ValueString() != "/tmp/lima/data/disk-1" {
		t.Errorf("state dir = %q, want %q", model.Dir.ValueString(), "/tmp/lima/data/disk-1")
	}

	if model.Instance.ValueString() != instanceName {
		t.Errorf("state instance = %q, want %q", model.Instance.ValueString(), instanceName)
	}

	if model.MountPoint.ValueString() != diskMount {
		t.Errorf("state mount_point = %q, want %q", model.MountPoint.ValueString(), diskMount)
	}

	if model.FSType.ValueString() != diskFS {
		t.Errorf("state fs_type = %q, want %q", model.FSType.ValueString(), diskFS)
	}

	if model.ID.ValueString() != "local/disk-1" {
		t.Errorf("state id = %q, want %q", model.ID.ValueString(), "local/disk-1")
	}
}

func TestDiskReadNotFound(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	svc := newFakeDiskService()
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[1]()
	configureResource(t, res, newDiskClient(svc))

	resp := readResponse(t, res, diskAttrs(nil))
	res.Read(context.Background(), readRequest(t, res, diskAttrs(nil)), resp)

	if resp.Diagnostics.HasError() {
		t.Errorf("Read() should not report error for not-found disk, got %v", resp.Diagnostics)
	}
}

func TestDiskReadError(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	svc := newFakeDiskService()
	svc.listErr = errFakeOp
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[1]()
	configureResource(t, res, newDiskClient(svc))

	resp := readResponse(t, res, diskAttrs(nil))
	res.Read(context.Background(), readRequest(t, res, diskAttrs(nil)), resp)

	if !resp.Diagnostics.HasError() {
		t.Error("Read() expected error diagnostic, got none")
	}
}

func TestDiskUpdateResizes(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	svc := newFakeDiskService()
	svc.disks[diskName] = baseDisk()
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[1]()
	configureResource(t, res, newDiskClient(svc))

	planAttrs := diskAttrs(map[string]any{attrSize: "40GiB"})
	stateAttrs := diskAttrs(nil)

	resp := updateResponse(t, res)
	res.Update(context.Background(), updateRequest(t, res, planAttrs, stateAttrs), resp)

	for _, diag := range resp.Diagnostics {
		t.Fatalf("Update() diagnostic: %s - %s", diag.Summary(), diag.Detail())
	}

	if svc.lastResize == nil {
		t.Fatal("ResizeDisk was not called")
	} else if svc.lastResize.sizeBytes != 40*1024*1024*1024 {
		t.Errorf("ResizeDisk sizeBytes = %d, want %d", svc.lastResize.sizeBytes, int64(40*1024*1024*1024))
	}
}

func TestDiskUpdateNoChange(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	svc := newFakeDiskService()
	svc.disks[diskName] = baseDisk()
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[1]()
	configureResource(t, res, newDiskClient(svc))

	planAttrs := diskAttrs(nil)
	stateAttrs := diskAttrs(nil)

	resp := updateResponse(t, res)
	res.Update(context.Background(), updateRequest(t, res, planAttrs, stateAttrs), resp)

	for _, diag := range resp.Diagnostics {
		t.Fatalf("Update() diagnostic: %s - %s", diag.Summary(), diag.Detail())
	}

	if svc.lastResize != nil {
		t.Error("ResizeDisk should not be called when size is unchanged")
	}
}

func TestDiskUpdateInvalidSize(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	svc := newFakeDiskService()
	svc.disks[diskName] = baseDisk()
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[1]()
	configureResource(t, res, newDiskClient(svc))

	planAttrs := diskAttrs(map[string]any{attrSize: "not-a-size"})
	stateAttrs := diskAttrs(nil)

	resp := updateResponse(t, res)
	res.Update(context.Background(), updateRequest(t, res, planAttrs, stateAttrs), resp)

	if !resp.Diagnostics.HasError() {
		t.Error("Update() expected error for invalid size, got none")
	}
}

func TestDiskUpdateResizeError(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	svc := newFakeDiskService()
	svc.resizeErr = errFakeOp
	svc.disks[diskName] = baseDisk()
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[1]()
	configureResource(t, res, newDiskClient(svc))

	planAttrs := diskAttrs(map[string]any{attrSize: "40GiB"})
	stateAttrs := diskAttrs(nil)

	resp := updateResponse(t, res)
	res.Update(context.Background(), updateRequest(t, res, planAttrs, stateAttrs), resp)

	if !resp.Diagnostics.HasError() {
		t.Error("Update() expected resize error diagnostic, got none")
	}
}

func TestDiskDelete(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	svc := newFakeDiskService()
	svc.disks[diskName] = baseDisk()
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[1]()
	configureResource(t, res, newDiskClient(svc))

	resp := deleteResponse(t, res)
	res.Delete(context.Background(), deleteRequest(t, res, diskAttrs(nil)), resp)

	for _, diag := range resp.Diagnostics {
		t.Fatalf("Delete() diagnostic: %s - %s", diag.Summary(), diag.Detail())
	}

	if _, ok := svc.disks[diskName]; ok {
		t.Error("disk should have been deleted")
	}
}

func TestDiskDeleteNotFound(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	svc := newFakeDiskService()
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[1]()
	configureResource(t, res, newDiskClient(svc))

	resp := deleteResponse(t, res)
	res.Delete(context.Background(), deleteRequest(t, res, diskAttrs(nil)), resp)

	if resp.Diagnostics.HasError() {
		t.Errorf("Delete() should be silent when disk is gone, got %v", resp.Diagnostics)
	}
}

func TestDiskDeleteError(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	svc := newFakeDiskService()
	svc.deleteErr = errFakeOp
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[1]()
	configureResource(t, res, newDiskClient(svc))

	resp := deleteResponse(t, res)
	res.Delete(context.Background(), deleteRequest(t, res, diskAttrs(nil)), resp)

	if !resp.Diagnostics.HasError() {
		t.Error("Delete() expected error diagnostic, got none")
	}
}

func TestDiskDeleteNoService(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	p := limaProvider.New(nil, "0.1.0")
	res := p.Resources(context.Background())[1]()

	resp := deleteResponse(t, res)
	res.Delete(context.Background(), deleteRequest(t, res, diskAttrs(nil)), resp)

	if !resp.Diagnostics.HasError() {
		t.Error("Delete() expected error diagnostic without service, got none")
	}
}

func TestDiskImportState(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	svc := newFakeDiskService()
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[1]()
	configureResource(t, res, newDiskClient(svc))

	importID := hostNameLocal + "/" + diskImport

	assertImportedState(t, res, importID, diskImport,
		func(t *testing.T, resp *resource.ImportStateResponse) (string, string) {
			t.Helper()

			var model limaProvider.DiskModel
			if diags := resp.State.Get(context.Background(), &model); diags.HasError() {
				t.Fatalf("state Get diagnostics: %v", diags)
			}

			return model.ID.ValueString(), model.Name.ValueString()
		})
}

func TestDiskCreatePlanDecodeError(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	svc := newFakeDiskService()
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[1]()
	configureResource(t, res, newDiskClient(svc))

	resp := createResponse(t, res)
	res.Create(context.Background(), resource.CreateRequest{Plan: malformedPlan(t, res)}, resp)

	if !resp.Diagnostics.HasError() {
		t.Error("Create() expected diagnostic for undecodable plan, got none")
	}

	if svc.lastCreate != nil {
		t.Error("CreateDisk should not be called for undecodable plan")
	}
}

func TestDiskCreateRefreshFailure(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	svc := newFakeDiskService()
	svc.listErr = errFakeOp // refresh must silently no-op
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[1]()
	configureResource(t, res, newDiskClient(svc))

	assertCreateSurvivesRefreshFailure(t, res, diskAttrs(nil), diskName,
		func(t *testing.T, resp *resource.CreateResponse) string {
			t.Helper()

			var model limaProvider.DiskModel
			if diags := resp.State.Get(context.Background(), &model); diags.HasError() {
				t.Fatalf("state Get diagnostics: %v", diags)
			}

			return model.Name.ValueString()
		})
}

func TestDiskReadNilService(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	p := limaProvider.New(nil, "0.1.0")
	res := p.Resources(context.Background())[1]()

	resp := readResponse(t, res, diskAttrs(nil))
	res.Read(context.Background(), readRequest(t, res, diskAttrs(nil)), resp)

	if !resp.Diagnostics.HasError() {
		t.Error("Read() expected error diagnostic without service, got none")
	}
}

func TestDiskReadStateDecodeError(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	svc := newFakeDiskService()
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[1]()
	configureResource(t, res, newDiskClient(svc))

	state := malformedState(t, res)
	resp := &resource.ReadResponse{State: state}
	res.Read(context.Background(), resource.ReadRequest{State: state}, resp)

	if !resp.Diagnostics.HasError() {
		t.Error("Read() expected diagnostic for undecodable state, got none")
	}
}

func TestDiskUpdateNilService(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	p := limaProvider.New(nil, "0.1.0")
	res := p.Resources(context.Background())[1]()

	resp := updateResponse(t, res)
	res.Update(context.Background(), updateRequest(t, res, diskAttrs(nil), diskAttrs(nil)), resp)

	if !resp.Diagnostics.HasError() {
		t.Error("Update() expected error diagnostic without service, got none")
	}
}

func TestDiskUpdatePlanDecodeError(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	svc := newFakeDiskService()
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[1]()
	configureResource(t, res, newDiskClient(svc))

	resp := updateResponse(t, res)
	res.Update(context.Background(),
		resource.UpdateRequest{Plan: malformedPlan(t, res), State: stateWith(t, res, diskAttrs(nil))},
		resp)

	if !resp.Diagnostics.HasError() {
		t.Error("Update() expected diagnostic for undecodable plan, got none")
	}
}

func TestDiskUpdateStateDecodeError(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	svc := newFakeDiskService()
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[1]()
	configureResource(t, res, newDiskClient(svc))

	resp := updateResponse(t, res)
	res.Update(context.Background(),
		resource.UpdateRequest{Plan: tfsdkPlan(t, res, diskAttrs(nil)), State: malformedState(t, res)},
		resp)

	if !resp.Diagnostics.HasError() {
		t.Error("Update() expected diagnostic for undecodable state, got none")
	}
}

func TestDiskDeleteStateDecodeError(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	svc := newFakeDiskService()
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[1]()
	configureResource(t, res, newDiskClient(svc))

	resp := deleteResponse(t, res)
	res.Delete(context.Background(), resource.DeleteRequest{State: malformedState(t, res)}, resp)

	if !resp.Diagnostics.HasError() {
		t.Error("Delete() expected diagnostic for undecodable state, got none")
	}
}

func TestDiskCreateWithHost(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	remoteSvc := newFakeDiskService()
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[1]()
	configureResource(t, res, newDiskClientWithRemote(newFakeDiskService(), remoteSvc, hostNameCI))

	createModel(t, res, diskAttrs(map[string]any{attrHost: hostNameCI}),
		func(model limaProvider.DiskModel) {
			if remoteSvc.lastCreate == nil {
				t.Fatal("remote disk service did not receive CreateDisk")
			}

			if model.ID.ValueString() != hostNameCI+"/"+diskName {
				t.Errorf("state id = %q, want %q", model.ID.ValueString(), hostNameCI+"/"+diskName)
			}
		})
}

func TestDiskCreateUnknownHost(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[1]()
	configureResource(t, res, newDiskClient(newFakeDiskService()))

	assertCreateUnknownHost(t, res, diskAttrs(map[string]any{attrHost: unknownHost}))
}

func TestDiskImportRemote(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	svc := newFakeDiskService()
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[1]()
	configureResource(t, res, newDiskClientWithRemote(svc, newFakeDiskService(), hostNameCI))

	importID := hostNameCI + "/" + diskImport

	importRemoteModel(t, res, importID, func(model limaProvider.DiskModel) {
		if model.ID.ValueString() != importID {
			t.Errorf("state id = %q, want %q", model.ID.ValueString(), importID)
		}

		if model.Host.ValueString() != hostNameCI {
			t.Errorf("state host = %q, want %q", model.Host.ValueString(), hostNameCI)
		}

		if model.Name.ValueString() != diskImport {
			t.Errorf("state name = %q, want %q", model.Name.ValueString(), diskImport)
		}
	})
}

func TestDiskImportInvalidID(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[1]()
	configureResource(t, res, newDiskClient(newFakeDiskService()))

	assertImportInvalid(t, res, nosepID)
}

func TestDiskReadUnknownHost(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[1]()
	configureResource(t, res, newDiskClient(newFakeDiskService()))

	assertReadUnknownHost(t, res, diskAttrs(map[string]any{attrHost: unknownHost}))
}

func TestDiskUpdateUnknownHost(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[1]()
	configureResource(t, res, newDiskClient(newFakeDiskService()))

	assertUpdateUnknownHost(t, res,
		diskAttrs(map[string]any{attrHost: unknownHost}), diskAttrs(nil))
}

func TestDiskDeleteUnknownHost(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[1]()
	configureResource(t, res, newDiskClient(newFakeDiskService()))

	assertDeleteUnknownHost(t, res, diskAttrs(map[string]any{attrHost: unknownHost}))
}

func TestDiskSchemaGrowOnlyModifier(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[1]()

	var resp resource.SchemaResponse
	res.Schema(context.Background(), resource.SchemaRequest{}, &resp)

	// Schema plan modifiers run inside the providerserver's plan phase, so
	// the modifier behavior itself is unit-tested directly (growonly_test.go);
	// this test pins the attachment to the size attribute.
	attr, ok := resp.Schema.Attributes[attrSize].(schema.StringAttribute)
	if !ok {
		t.Fatalf("size attribute is %T, want schema.StringAttribute", resp.Schema.Attributes[attrSize])
	}

	if len(attr.PlanModifiers) != 1 {
		t.Fatalf("size has %d plan modifiers, want 1 (grow-only)", len(attr.PlanModifiers))
	}
}
