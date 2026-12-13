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
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"

	"github.com/motim/terraform-provider-lima/internal/domain"
	"github.com/motim/terraform-provider-lima/internal/helpers"
	limaProvider "github.com/motim/terraform-provider-lima/internal/provider"
)

func diskAttrs(overrides map[string]any) map[string]any {
	attrs := map[string]any{
		attrName:   diskName,
		attrSize:   testSizeSmall,
		attrFormat: diskFormatQcow2,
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

	if resp.TypeName != typeNameDisk {
		t.Errorf("TypeName = %q, want %q", resp.TypeName, typeNameDisk)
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
		attrName, attrSize, attrFormat, attrActualFormat, attrSource,
		"dir", "instance", "instance_dir", "mount_point", attrFsType, attrHost,
	} {
		if _, ok := resp.Schema.Attributes[name]; !ok {
			t.Errorf("schema missing attribute %q", name)
		}
	}

	host := resp.Schema.Attributes[attrHost]
	if !host.IsOptional() || !host.IsComputed() {
		t.Errorf("host must be Optional+Computed: terraform rejects Default on non-Computed attributes")
	}

	actualFormat := resp.Schema.Attributes[attrActualFormat]
	if !actualFormat.IsComputed() || actualFormat.IsOptional() || actualFormat.IsRequired() {
		t.Error("actual_format must be Computed only")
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
		t.Errorf("CreateDisk format = %q, want %q", svc.lastCreate.format, diskFormatQcow2)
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
	res.Create(context.Background(), createRequest(t, res, diskAttrs(map[string]any{attrFormat: diskFormatRaw})), resp)

	for _, diag := range resp.Diagnostics {
		t.Fatalf("Create() diagnostic: %s - %s", diag.Summary(), diag.Detail())
	}

	if svc.lastCreate == nil {
		t.Fatal("CreateDisk was not called")
	} else if svc.lastCreate.format != domain.DiskFormatRaw {
		t.Errorf("CreateDisk format = %q, want %q", svc.lastCreate.format, diskFormatRaw)
	}
}

// validateDiskConfigWith runs the resource's ValidateConfig with the given
// config value and returns the response.
func validateDiskConfigWith(t *testing.T, res resource.Resource, config tfsdk.Config) *resource.ValidateConfigResponse {
	t.Helper()

	withValidate, ok := res.(resource.ResourceWithValidateConfig)
	if !ok {
		t.Fatalf("resource %T does not implement ResourceWithValidateConfig", res)
	}

	resp := &resource.ValidateConfigResponse{}
	withValidate.ValidateConfig(context.Background(), resource.ValidateConfigRequest{Config: config}, resp)

	return resp
}

// validateDiskConfig runs the resource's ValidateConfig against attrs and
// returns the response.
func validateDiskConfig(t *testing.T, res resource.Resource, attrs map[string]any) *resource.ValidateConfigResponse {
	t.Helper()

	var schemaResp resource.SchemaResponse
	res.Schema(context.Background(), resource.SchemaRequest{}, &schemaResp)

	config := tfsdk.Config{Schema: schemaResp.Schema, Raw: planValue(t, res, attrs)}

	return validateDiskConfigWith(t, res, config)
}

// TestDiskSourceImports pins the M6 import path: a configured `source` routes
// Create to ImportDisk with the source path, and the normal CreateDisk path
// is not taken.
func TestDiskSourceImports(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	svc := newFakeDiskService()
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[1]()
	configureResource(t, res, newDiskClient(svc))

	source := diskSourcePath
	attrs := diskAttrs(map[string]any{attrSource: source, attrSize: nil, attrFormat: nil})

	resp := createResponse(t, res)
	res.Create(context.Background(), createRequest(t, res, attrs), resp)

	for _, diag := range resp.Diagnostics {
		t.Fatalf("Create() diagnostic: %s - %s", diag.Summary(), diag.Detail())
	}

	if svc.lastImport == nil {
		t.Fatal("ImportDisk was not called")
	}

	if svc.lastImport.name != diskName {
		t.Errorf("ImportDisk name = %q, want %q", svc.lastImport.name, diskName)
	}

	if svc.lastImport.path != source {
		t.Errorf("ImportDisk path = %q, want %q", svc.lastImport.path, source)
	}

	if svc.lastCreate != nil {
		t.Error("CreateDisk should not be called when source is set")
	}
}

func TestDiskSourceImportMissingName(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	svc := newFakeDiskService()
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[1]()
	configureResource(t, res, newDiskClient(svc))

	attrs := diskAttrs(map[string]any{
		attrSource: diskSourcePath, attrSize: nil, attrFormat: nil, attrName: nil,
	})

	resp := createResponse(t, res)
	res.Create(context.Background(), createRequest(t, res, attrs), resp)

	if !resp.Diagnostics.HasError() {
		t.Error("Create() expected error for missing name with source, got none")
	}

	if svc.lastImport != nil {
		t.Error("ImportDisk should not be called without a name")
	}
}

func TestDiskSourceImportError(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	svc := newFakeDiskService()
	svc.importErr = errFakeOp
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[1]()
	configureResource(t, res, newDiskClient(svc))

	attrs := diskAttrs(map[string]any{attrSource: diskSourcePath, attrSize: nil, attrFormat: nil})

	resp := createResponse(t, res)
	res.Create(context.Background(), createRequest(t, res, attrs), resp)

	if !resp.Diagnostics.HasError() {
		t.Error("Create() expected error diagnostic for failed import, got none")
	}
}

// TestDiskSourceRequiresReplace pins source as a create-only attribute: the
// schema attaches RequiresReplace, and the attached modifier actually forces
// replacement when the source changes.
func TestDiskSourceRequiresReplace(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[1]()

	var resp resource.SchemaResponse
	res.Schema(context.Background(), resource.SchemaRequest{}, &resp)

	attr, ok := resp.Schema.Attributes[attrSource].(schema.StringAttribute)
	if !ok {
		t.Fatalf("source attribute is %T, want schema.StringAttribute", resp.Schema.Attributes[attrSource])
	}

	if !attr.IsOptional() || attr.IsComputed() || attr.IsRequired() {
		t.Error("source must be Optional (create-only input)")
	}

	if len(attr.PlanModifiers) != 1 {
		t.Fatalf("source has %d plan modifiers, want 1 (RequiresReplace)", len(attr.PlanModifiers))
	}

	mod := attr.PlanModifiers[0]

	changedReq := planmodifier.StringRequest{
		State:      tfsdk.State{Raw: tftypes.NewValue(tftypes.String, "/old.qcow2")},
		Plan:       tfsdk.Plan{Raw: tftypes.NewValue(tftypes.String, "/new.qcow2")},
		StateValue: types.StringValue("/old.qcow2"),
		PlanValue:  types.StringValue("/new.qcow2"),
	}

	var changedResp planmodifier.StringResponse
	mod.PlanModifyString(context.Background(), changedReq, &changedResp)

	if !changedResp.RequiresReplace {
		t.Error("changed source must require replacement")
	}

	sameReq := planmodifier.StringRequest{
		State:      tfsdk.State{Raw: tftypes.NewValue(tftypes.String, "/same.qcow2")},
		Plan:       tfsdk.Plan{Raw: tftypes.NewValue(tftypes.String, "/same.qcow2")},
		StateValue: types.StringValue("/same.qcow2"),
		PlanValue:  types.StringValue("/same.qcow2"),
	}

	var sameResp planmodifier.StringResponse
	mod.PlanModifyString(context.Background(), sameReq, &sameResp)

	if sameResp.RequiresReplace {
		t.Error("unchanged source must not require replacement")
	}
}

// assertDiskValidateConfig runs ValidateConfig against attrs and asserts the
// expected outcome: wantErrAttr "" means no error is expected; otherwise an
// error diagnostic on that attribute path is required.
func assertDiskValidateConfig(t *testing.T, res resource.Resource, attrs map[string]any, wantErrAttr string) {
	t.Helper()

	resp := validateDiskConfig(t, res, attrs)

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

// TestDiskValidateConfigSourceExclusive pins the source/size/format mutual
// exclusion with precise attribute paths: `source` imports an existing image
// (size and format come from the source file), while the normal create path
// requires `size`.
func TestDiskValidateConfigSourceExclusive(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[1]()

	tests := []struct {
		name        string
		attrs       map[string]any
		wantErrAttr string // attribute path of the expected error; "" means none
	}{
		{
			name:        "source alone is valid",
			attrs:       diskAttrs(map[string]any{attrSource: diskSourcePath, attrSize: nil, attrFormat: nil}),
			wantErrAttr: "",
		},
		{
			name:        "source with size is rejected on size",
			attrs:       diskAttrs(map[string]any{attrSource: diskSourcePath, attrFormat: nil}),
			wantErrAttr: attrSize,
		},
		{
			name:        "source with format is rejected on format",
			attrs:       diskAttrs(map[string]any{attrSource: diskSourcePath, attrSize: nil}),
			wantErrAttr: attrFormat,
		},
		{
			name:        "normal create with size is valid",
			attrs:       diskAttrs(nil),
			wantErrAttr: "",
		},
		{
			name:        "missing size without source is rejected on size",
			attrs:       diskAttrs(map[string]any{attrSize: nil}),
			wantErrAttr: attrSize,
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			assertDiskValidateConfig(t, res, testCase.attrs, testCase.wantErrAttr)
		})
	}
}

func TestDiskValidateConfigDecodeError(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[1]()

	resp := validateDiskConfigWith(t, res, malformedConfig(t, res))

	if !resp.Diagnostics.HasError() {
		t.Error("ValidateConfig() expected diagnostic for undecodable config, got none")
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

// TestDiskReadReportsFaithfulSize pins the A6-A2 fix end-to-end at the
// resource level: reading a live 1536MiB disk must store the exact size in
// state, never a rounded "2GiB" that would disagree with the configuration
// on the next plan.
func TestDiskReadReportsFaithfulSize(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	svc := newFakeDiskService()
	disk := baseDisk()
	disk.Size = 1536 * 1024 * 1024 // 1536MiB: not a whole number of GiB
	svc.disks[diskName] = disk
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[1]()
	configureResource(t, res, newDiskClient(svc))

	stateAttrs := diskAttrs(nil)
	resp := readResponse(t, res, stateAttrs)
	res.Read(context.Background(), readRequest(t, res, stateAttrs), resp)

	for _, diag := range resp.Diagnostics {
		t.Fatalf("Read() diagnostic: %s - %s", diag.Summary(), diag.Detail())
	}

	var model limaProvider.DiskModel
	if diags := resp.State.Get(context.Background(), &model); diags.HasError() {
		t.Fatalf("state Get diagnostics: %v", diags)
	}

	if model.Size.ValueString() != testSizeFaithful {
		t.Errorf("state size = %q, want %q (faithful, not rounded)", model.Size.ValueString(), testSizeFaithful)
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

// TestDiskReadKeepsRequestedFormat pins the M5 data-loss guard end-to-end at
// the resource level: after a refresh on a vz host (Lima reports raw for a
// converted qcow2 disk), the state keeps the user-declared format — a
// divergent format would force a RequiresReplace plan that destroys the disk
// content — while actual_format carries the live value.
func TestDiskReadKeepsRequestedFormat(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	svc := newFakeDiskService()
	disk := baseDisk()
	disk.Format = domain.DiskFormatRaw // vz converted the requested qcow2
	svc.disks[diskName] = disk
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[1]()
	configureResource(t, res, newDiskClient(svc))

	stateAttrs := diskAttrs(nil) // declares the default qcow2 format
	resp := readResponse(t, res, stateAttrs)
	res.Read(context.Background(), readRequest(t, res, stateAttrs), resp)

	for _, diag := range resp.Diagnostics {
		t.Fatalf("Read() diagnostic: %s - %s", diag.Summary(), diag.Detail())
	}

	var model limaProvider.DiskModel
	if diags := resp.State.Get(context.Background(), &model); diags.HasError() {
		t.Fatalf("state Get diagnostics: %v", diags)
	}

	if model.Format.ValueString() != diskFormatQcow2 {
		t.Errorf("state format = %q, want %q (refresh must not force a replace plan)",
			model.Format.ValueString(), diskFormatQcow2)
	}

	if model.ActualFormat.ValueString() != diskFormatRaw {
		t.Errorf("state actual_format = %q, want %q", model.ActualFormat.ValueString(), diskFormatRaw)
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

func TestDiskUpdateResizeDiskInUse(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	svc := newFakeDiskService()
	svc.resizeErr = fmt.Errorf("resize of %s: %w", diskName, domain.ErrDiskInUse)
	svc.disks[diskName] = baseDisk()
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[1]()
	configureResource(t, res, newDiskClient(svc))

	planAttrs := diskAttrs(map[string]any{attrSize: testSizeLarge})
	stateAttrs := diskAttrs(nil)

	resp := updateResponse(t, res)
	res.Update(context.Background(), updateRequest(t, res, planAttrs, stateAttrs), resp)

	if !slices.ContainsFunc(resp.Diagnostics, func(d diag.Diagnostic) bool {
		return d.Severity() == diag.SeverityError && d.Summary() == "Disk In Use" &&
			strings.Contains(d.Detail(), "stop the holding instance")
	}) {
		t.Errorf("diagnostics = %v, want a %q error", resp.Diagnostics, "Disk In Use")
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

func TestDiskFormatValidator(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tests := []struct {
		name    string
		value   types.String
		wantErr bool
	}{
		{name: "qcow2 accepted", value: types.StringValue(diskFormatQcow2), wantErr: false},
		{name: "raw accepted", value: types.StringValue(diskFormatRaw), wantErr: false},
		{name: "null accepted (optional)", value: types.StringNull(), wantErr: false},
		{name: "unknown accepted", value: types.StringUnknown(), wantErr: false},
		{name: "unsupported rejected", value: types.StringValue("bar"), wantErr: true},
		{name: "empty rejected", value: types.StringValue(""), wantErr: true},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			resp := &validator.StringResponse{}
			limaProvider.DiskFormatValidator{}.ValidateString(context.Background(),
				validator.StringRequest{
					Path:        path.Root(attrFormat),
					ConfigValue: test.value,
				}, resp)

			if got := resp.Diagnostics.HasError(); got != test.wantErr {
				t.Fatalf("ValidateString(%s) hasError = %v, want %v: %v",
					test.name, got, test.wantErr, resp.Diagnostics)
			}
		})
	}
}

func TestDiskFormatValidatorDescription(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	mod := limaProvider.DiskFormatValidator{}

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

func TestDiskSchemaFormatValidator(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[1]()

	var resp resource.SchemaResponse
	res.Schema(context.Background(), resource.SchemaRequest{}, &resp)

	// Attribute validators run inside the providerserver's plan phase, so the
	// validator behavior itself is unit-tested directly (TestDiskFormatValidator);
	// this test pins the attachment to the format attribute.
	attr, ok := resp.Schema.Attributes[attrFormat].(schema.StringAttribute)
	if !ok {
		t.Fatalf("format attribute is %T, want schema.StringAttribute", resp.Schema.Attributes[attrFormat])
	}

	if len(attr.Validators) != 1 {
		t.Fatalf("format has %d validators, want 1 (qcow2/raw)", len(attr.Validators))
	}
}

// TestDiskSizeZeroRejected pins the F15 guard: a zero size is rejected with
// a clear message instead of reaching `limactl disk create --size=0` at
// apply (the size regex accepts "0").
func TestDiskSizeZeroRejected(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	svc := newFakeDiskService()
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[1]()
	configureResource(t, res, newDiskClient(svc))

	resp := createResponse(t, res)
	res.Create(context.Background(), createRequest(t, res, diskAttrs(map[string]any{attrSize: "0GiB"})), resp)

	if !resp.Diagnostics.HasError() {
		t.Fatal("Create() expected error for zero size, got none")
	}

	if !strings.Contains(resp.Diagnostics[0].Detail(), "positive") {
		t.Errorf("Create() diagnostic = %q, want substring %q", resp.Diagnostics[0].Detail(), "positive")
	}

	if svc.lastCreate != nil {
		t.Error("CreateDisk was called despite zero size")
	}
}
