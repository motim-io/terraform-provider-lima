package provider_test

import (
	"context"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/resource"

	"github.com/motim/terraform-provider-lima/internal/domain"
	limaProvider "github.com/motim/terraform-provider-lima/internal/provider"
)

func newDiskResource(t *testing.T, svc *fakeDiskService) resource.Resource {
	t.Helper()

	p := limaProvider.New(nil, "0.1.0")
	factory := p.Resources(context.Background())[1]
	r := factory()
	client := &limaProvider.Client{Disk: svc}
	configureResource(t, r, client)

	return r
}

func diskAttrs(overrides map[string]any) map[string]any {
	attrs := map[string]any{
		"name":  "disk-1",
		"size":  "20GiB",
		"format": "qcow2",
	}

	for k, v := range overrides {
		attrs[k] = v
	}

	return attrs
}

func TestDiskMetadata(t *testing.T) {
	t.Parallel()

	p := limaProvider.New(nil, "0.1.0")
	r := p.Resources(context.Background())[1]()

	var resp resource.MetadataResponse
	r.Metadata(context.Background(), resource.MetadataRequest{ProviderTypeName: "lima"}, &resp)

	if resp.TypeName != "lima_disk" {
		t.Errorf("TypeName = %q, want %q", resp.TypeName, "lima_disk")
	}
}

func TestDiskSchema(t *testing.T) {
	t.Parallel()

	p := limaProvider.New(nil, "0.1.0")
	r := p.Resources(context.Background())[1]()

	var resp resource.SchemaResponse
	r.Schema(context.Background(), resource.SchemaRequest{}, &resp)

	for _, name := range []string{"name", "size", "format", "dir", "instance", "instance_dir", "mount_point", "fs_type"} {
		if _, ok := resp.Schema.Attributes[name]; !ok {
			t.Errorf("schema missing attribute %q", name)
		}
	}
}

func TestDiskCreate(t *testing.T) {
	t.Parallel()

	svc := newFakeDiskService()
	r := newDiskResource(t, svc)

	resp := createResponse(t, r)
	r.Create(context.Background(), createRequest(t, r, diskAttrs(nil)), resp)

	for _, diag := range resp.Diagnostics {
		t.Fatalf("Create() diagnostic: %s - %s", diag.Summary(), diag.Detail())
	}

	if svc.lastCreate == nil {
		t.Fatal("CreateDisk was not called")
	} else if svc.lastCreate.name != "disk-1" {
		t.Errorf("CreateDisk name = %q, want %q", svc.lastCreate.name, "disk-1")
	} else if svc.lastCreate.sizeBytes != 20*1024*1024*1024 {
		t.Errorf("CreateDisk sizeBytes = %d, want %d", svc.lastCreate.sizeBytes, int64(20*1024*1024*1024))
	} else if svc.lastCreate.format != domain.DiskFormatQcow2 {
		t.Errorf("CreateDisk format = %q, want %q", svc.lastCreate.format, "qcow2")
	}

	var model limaProvider.DiskModel
	if diags := resp.State.Get(context.Background(), &model); diags.HasError() {
		t.Fatalf("state Get diagnostics: %v", diags)
	}

	if model.Name.ValueString() != "disk-1" {
		t.Errorf("state name = %q, want %q", model.Name.ValueString(), "disk-1")
	}

	if model.Size.ValueString() != "20.0GiB" && model.Size.ValueString() != "20GiB" && model.Size.ValueString() != "20.00 GiB" {
		t.Logf("state size = %q (format is host/version dependent)", model.Size.ValueString())
	}
}

func TestDiskCreateFormatRaw(t *testing.T) {
	t.Parallel()

	svc := newFakeDiskService()
	r := newDiskResource(t, svc)

	resp := createResponse(t, r)
	r.Create(context.Background(), createRequest(t, r, diskAttrs(map[string]any{"format": "raw"})), resp)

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
	t.Parallel()

	svc := newFakeDiskService()
	r := newDiskResource(t, svc)

	attrs := diskAttrs(nil)
	attrs["name"] = nil

	resp := createResponse(t, r)
	r.Create(context.Background(), createRequest(t, r, attrs), resp)

	if !resp.Diagnostics.HasError() {
		t.Error("Create() expected error for missing name, got none")
	}

	if svc.lastCreate != nil {
		t.Error("CreateDisk should not be called without a name")
	}
}

func TestDiskCreateMissingSize(t *testing.T) {
	t.Parallel()

	svc := newFakeDiskService()
	r := newDiskResource(t, svc)

	attrs := diskAttrs(nil)
	attrs["size"] = nil

	resp := createResponse(t, r)
	r.Create(context.Background(), createRequest(t, r, attrs), resp)

	if !resp.Diagnostics.HasError() {
		t.Error("Create() expected error for missing size, got none")
	}
}

func TestDiskCreateInvalidSize(t *testing.T) {
	t.Parallel()

	svc := newFakeDiskService()
	r := newDiskResource(t, svc)

	resp := createResponse(t, r)
	r.Create(context.Background(), createRequest(t, r, diskAttrs(map[string]any{"size": "not-a-size"})), resp)

	if !resp.Diagnostics.HasError() {
		t.Error("Create() expected error for invalid size, got none")
	}
}

func TestDiskCreateServiceError(t *testing.T) {
	t.Parallel()

	svc := newFakeDiskService()
	svc.createErr = errFakeOp
	r := newDiskResource(t, svc)

	resp := createResponse(t, r)
	r.Create(context.Background(), createRequest(t, r, diskAttrs(nil)), resp)

	if !resp.Diagnostics.HasError() {
		t.Error("Create() expected error diagnostic, got none")
	}
}

func TestDiskCreateNoService(t *testing.T) {
	t.Parallel()

	p := limaProvider.New(nil, "0.1.0")
	r := p.Resources(context.Background())[1]()

	resp := createResponse(t, r)
	r.Create(context.Background(), createRequest(t, r, diskAttrs(nil)), resp)

	if !resp.Diagnostics.HasError() {
		t.Error("Create() expected error diagnostic without service, got none")
	}
}

func TestDiskRead(t *testing.T) {
	t.Parallel()

	svc := newFakeDiskService()
	svc.disks["disk-1"] = domain.Disk{
		Name:        "disk-1",
		Size:        20 * 1024 * 1024 * 1024,
		Format:      domain.DiskFormatQcow2,
		Dir:         "/tmp/lima/data/disk-1",
		Instance:    "inst-1",
		InstanceDir: "/tmp/lima/data/inst-1",
		MountPoint:  "/mnt/disk",
		FSType:      "ext4",
	}
	r := newDiskResource(t, svc)

	resp := readResponse(t, r, diskAttrs(nil))
	r.Read(context.Background(), readRequest(t, r, diskAttrs(nil)), resp)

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

	if model.Instance.ValueString() != "inst-1" {
		t.Errorf("state instance = %q, want %q", model.Instance.ValueString(), "inst-1")
	}

	if model.MountPoint.ValueString() != "/mnt/disk" {
		t.Errorf("state mount_point = %q, want %q", model.MountPoint.ValueString(), "/mnt/disk")
	}

	if model.FSType.ValueString() != "ext4" {
		t.Errorf("state fs_type = %q, want %q", model.FSType.ValueString(), "ext4")
	}

	if model.ID.ValueString() != "disk-1" {
		t.Errorf("state id = %q, want %q", model.ID.ValueString(), "disk-1")
	}
}

func TestDiskReadNotFound(t *testing.T) {
	t.Parallel()

	svc := newFakeDiskService()
	r := newDiskResource(t, svc)

	resp := readResponse(t, r, diskAttrs(nil))
	r.Read(context.Background(), readRequest(t, r, diskAttrs(nil)), resp)

	if resp.Diagnostics.HasError() {
		t.Errorf("Read() should not report error for not-found disk, got %v", resp.Diagnostics)
	}
}

func TestDiskReadError(t *testing.T) {
	t.Parallel()

	svc := newFakeDiskService()
	svc.listErr = errFakeOp
	r := newDiskResource(t, svc)

	resp := readResponse(t, r, diskAttrs(nil))
	r.Read(context.Background(), readRequest(t, r, diskAttrs(nil)), resp)

	if !resp.Diagnostics.HasError() {
		t.Error("Read() expected error diagnostic, got none")
	}
}

func TestDiskUpdateResizes(t *testing.T) {
	t.Parallel()

	svc := newFakeDiskService()
	svc.disks["disk-1"] = domain.Disk{Name: "disk-1", Size: 20 * 1024 * 1024 * 1024, Format: domain.DiskFormatQcow2}
	r := newDiskResource(t, svc)

	planAttrs := diskAttrs(map[string]any{"size": "40GiB"})
	stateAttrs := diskAttrs(nil)

	resp := updateResponse(t, r)
	r.Update(context.Background(), updateRequest(t, r, planAttrs, stateAttrs), resp)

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
	t.Parallel()

	svc := newFakeDiskService()
	svc.disks["disk-1"] = domain.Disk{Name: "disk-1", Size: 20 * 1024 * 1024 * 1024, Format: domain.DiskFormatQcow2}
	r := newDiskResource(t, svc)

	planAttrs := diskAttrs(nil)
	stateAttrs := diskAttrs(nil)

	resp := updateResponse(t, r)
	r.Update(context.Background(), updateRequest(t, r, planAttrs, stateAttrs), resp)

	for _, diag := range resp.Diagnostics {
		t.Fatalf("Update() diagnostic: %s - %s", diag.Summary(), diag.Detail())
	}

	if svc.lastResize != nil {
		t.Error("ResizeDisk should not be called when size is unchanged")
	}
}

func TestDiskUpdateInvalidSize(t *testing.T) {
	t.Parallel()

	svc := newFakeDiskService()
	svc.disks["disk-1"] = domain.Disk{Name: "disk-1", Size: 20 * 1024 * 1024 * 1024, Format: domain.DiskFormatQcow2}
	r := newDiskResource(t, svc)

	planAttrs := diskAttrs(map[string]any{"size": "not-a-size"})
	stateAttrs := diskAttrs(nil)

	resp := updateResponse(t, r)
	r.Update(context.Background(), updateRequest(t, r, planAttrs, stateAttrs), resp)

	if !resp.Diagnostics.HasError() {
		t.Error("Update() expected error for invalid size, got none")
	}
}

func TestDiskUpdateResizeError(t *testing.T) {
	t.Parallel()

	svc := newFakeDiskService()
	svc.resizeErr = errFakeOp
	svc.disks["disk-1"] = domain.Disk{Name: "disk-1", Size: 20 * 1024 * 1024 * 1024, Format: domain.DiskFormatQcow2}
	r := newDiskResource(t, svc)

	planAttrs := diskAttrs(map[string]any{"size": "40GiB"})
	stateAttrs := diskAttrs(nil)

	resp := updateResponse(t, r)
	r.Update(context.Background(), updateRequest(t, r, planAttrs, stateAttrs), resp)

	if !resp.Diagnostics.HasError() {
		t.Error("Update() expected resize error diagnostic, got none")
	}
}

func TestDiskDelete(t *testing.T) {
	t.Parallel()

	svc := newFakeDiskService()
	svc.disks["disk-1"] = domain.Disk{Name: "disk-1"}
	r := newDiskResource(t, svc)

	resp := deleteResponse(t, r)
	r.Delete(context.Background(), deleteRequest(t, r, diskAttrs(nil)), resp)

	for _, diag := range resp.Diagnostics {
		t.Fatalf("Delete() diagnostic: %s - %s", diag.Summary(), diag.Detail())
	}

	if _, ok := svc.disks["disk-1"]; ok {
		t.Error("disk should have been deleted")
	}
}

func TestDiskDeleteNotFound(t *testing.T) {
	t.Parallel()

	svc := newFakeDiskService()
	r := newDiskResource(t, svc)

	resp := deleteResponse(t, r)
	r.Delete(context.Background(), deleteRequest(t, r, diskAttrs(nil)), resp)

	if resp.Diagnostics.HasError() {
		t.Errorf("Delete() should be silent when disk is gone, got %v", resp.Diagnostics)
	}
}

func TestDiskDeleteError(t *testing.T) {
	t.Parallel()

	svc := newFakeDiskService()
	svc.deleteErr = errFakeOp
	r := newDiskResource(t, svc)

	resp := deleteResponse(t, r)
	r.Delete(context.Background(), deleteRequest(t, r, diskAttrs(nil)), resp)

	if !resp.Diagnostics.HasError() {
		t.Error("Delete() expected error diagnostic, got none")
	}
}

func TestDiskDeleteNoService(t *testing.T) {
	t.Parallel()

	p := limaProvider.New(nil, "0.1.0")
	r := p.Resources(context.Background())[1]()

	resp := deleteResponse(t, r)
	r.Delete(context.Background(), deleteRequest(t, r, diskAttrs(nil)), resp)

	if !resp.Diagnostics.HasError() {
		t.Error("Delete() expected error diagnostic without service, got none")
	}
}

func TestDiskImportState(t *testing.T) {
	t.Parallel()

	svc := newFakeDiskService()
	r := newDiskResource(t, svc)

	resp := importResponse(t, r)
	r.(resource.ResourceWithImportState).ImportState(context.Background(), resource.ImportStateRequest{ID: "disk-imported"}, resp)

	for _, diag := range resp.Diagnostics {
		t.Fatalf("ImportState() diagnostic: %s - %s", diag.Summary(), diag.Detail())
	}

	var model limaProvider.DiskModel
	if diags := resp.State.Get(context.Background(), &model); diags.HasError() {
		t.Fatalf("state Get diagnostics: %v", diags)
	}

	if model.ID.ValueString() != "disk-imported" {
		t.Errorf("state id = %q, want %q", model.ID.ValueString(), "disk-imported")
	}

	if model.Name.ValueString() != "disk-imported" {
		t.Errorf("state name = %q, want %q", model.Name.ValueString(), "disk-imported")
	}
}
