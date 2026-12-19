package provider_test

import (
	"context"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework-timeouts/resource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/motim/terraform-provider-lima/internal/domain"
	"github.com/motim/terraform-provider-lima/internal/helpers"
	limaProvider "github.com/motim/terraform-provider-lima/internal/provider"
)

const (
	imageAttrLocation = "location"
	imageAttrArch     = "arch"
	imageAttrDigest   = "digest"
)

func imageObjectType() types.ObjectType {
	return types.ObjectType{
		AttrTypes: map[string]attr.Type{
			imageAttrLocation: types.StringType,
			imageAttrArch:     types.StringType,
			imageAttrDigest:   types.StringType,
		},
	}
}

func imageList(elements ...types.Object) types.List {
	values := make([]attr.Value, 0, len(elements))
	for _, element := range elements {
		values = append(values, element)
	}

	return types.ListValueMust(imageObjectType(), values)
}

func validImageObject() types.Object {
	return types.ObjectValueMust(imageObjectType().AttrTypes, map[string]attr.Value{
		imageAttrLocation: types.StringValue("https://example.com/image.qcow2"),
		imageAttrArch:     types.StringValue(archAarch64),
		imageAttrDigest:   types.StringValue("sha256:abc123"),
	})
}

func nullImageObject() types.Object {
	return types.ObjectValueMust(imageObjectType().AttrTypes, map[string]attr.Value{
		imageAttrLocation: types.StringNull(),
		imageAttrArch:     types.StringNull(),
		imageAttrDigest:   types.StringNull(),
	})
}

func TestImagesFromListNull(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	images, err := limaProvider.ImagesFromList(types.ListNull(imageObjectType()))
	if err != nil {
		t.Fatalf("ImagesFromList(null) error = %v", err)
	}

	if images != nil {
		t.Errorf("ImagesFromList(null) = %v, want nil", images)
	}
}

func TestImagesFromListValid(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	images, err := limaProvider.ImagesFromList(imageList(validImageObject()))
	if err != nil {
		t.Fatalf("ImagesFromList(valid) error = %v", err)
	}

	if len(images) != 1 {
		t.Fatalf("ImagesFromList(valid) returned %d images, want 1", len(images))
	}

	if images[0].Location != "https://example.com/image.qcow2" {
		t.Errorf("Location = %q, want %q", images[0].Location, "https://example.com/image.qcow2")
	}

	if string(images[0].Arch) != archAarch64 {
		t.Errorf("Arch = %q, want %q", string(images[0].Arch), archAarch64)
	}

	if images[0].Digest != "sha256:abc123" {
		t.Errorf("Digest = %q, want %q", images[0].Digest, "sha256:abc123")
	}
}

func TestImagesFromListMissingLocation(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	_, err := limaProvider.ImagesFromList(imageList(nullImageObject()))
	if err == nil {
		t.Fatal("ImagesFromList(missing location) error = nil, want error")
	}

	if !strings.Contains(err.Error(), "image location is required") {
		t.Errorf("error = %q, want substring %q", err.Error(), "image location is required")
	}
}

func TestInstanceConfigFromModelRequiresSource(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	var model limaProvider.InstanceModel

	_, err := limaProvider.InstanceConfigFromModel(model)
	if err == nil {
		t.Fatal("InstanceConfigFromModel(empty) error = nil, want error")
	}

	if !strings.Contains(err.Error(), "one of template, config, images, or clone_from is required") {
		t.Errorf("error = %q, want substring %q", err.Error(), "one of template, config, images, or clone_from is required")
	}
}

func TestInstanceConfigFromModelRejectsTemplateWithImages(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	var model limaProvider.InstanceModel

	model.Template = types.StringValue("template:ubuntu")
	model.Images = imageList(validImageObject())

	_, err := limaProvider.InstanceConfigFromModel(model)
	if err == nil {
		t.Fatal("InstanceConfigFromModel(template+images) error = nil, want error")
	}

	if !strings.Contains(err.Error(), "use template or images, not both") {
		t.Errorf("error = %q, want substring %q", err.Error(), "use template or images, not both")
	}
}

func TestInstanceConfigFromModelValid(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	var model limaProvider.InstanceModel

	model.Template = types.StringValue("template:ubuntu")
	model.CPUs = types.Int64Value(4)
	model.Memory = types.StringValue("4GiB")
	model.Disk = types.StringValue("50GiB")
	model.Plain = types.BoolValue(true)

	cfg, err := limaProvider.InstanceConfigFromModel(model)
	if err != nil {
		t.Fatalf("InstanceConfigFromModel(valid) error = %v", err)
	}

	if cfg.Template != "template:ubuntu" {
		t.Errorf("Template = %q, want %q", cfg.Template, "template:ubuntu")
	}

	if cfg.CPUs != 4 {
		t.Errorf("CPUs = %d, want 4", cfg.CPUs)
	}

	if cfg.Memory != "4GiB" {
		t.Errorf("Memory = %q, want %q", cfg.Memory, "4GiB")
	}

	if cfg.Disk != "50GiB" {
		t.Errorf("Disk = %q, want %q", cfg.Disk, "50GiB")
	}

	if cfg.Plain == nil || !*cfg.Plain {
		t.Errorf("Plain = %v, want true", cfg.Plain)
	}

	if len(cfg.Images) != 0 {
		t.Errorf("Images = %v, want empty", cfg.Images)
	}
}

func TestInstanceConfigFromModelWithImages(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	var model limaProvider.InstanceModel

	model.Images = imageList(validImageObject())
	model.Plain = types.BoolValue(false)

	cfg, err := limaProvider.InstanceConfigFromModel(model)
	if err != nil {
		t.Fatalf("InstanceConfigFromModel(images) error = %v", err)
	}

	if len(cfg.Images) != 1 {
		t.Fatalf("Images = %v, want 1 image", cfg.Images)
	}

	if cfg.Images[0].Location != "https://example.com/image.qcow2" {
		t.Errorf("Images[0].Location = %q, want %q", cfg.Images[0].Location, "https://example.com/image.qcow2")
	}
}

func TestImagesFromListInvalidElement(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	list := types.ListValueMust(types.StringType, []attr.Value{types.StringValue("not-an-object")})

	_, err := limaProvider.ImagesFromList(list)
	if err == nil {
		t.Fatal("ImagesFromList(non-object element) error = nil, want error")
	}
}

func TestImagesFromListNullObject(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	list := types.ListValueMust(imageObjectType(), []attr.Value{
		types.ObjectNull(imageObjectType().AttrTypes),
	})

	_, err := limaProvider.ImagesFromList(list)
	if err == nil {
		t.Fatal("ImagesFromList(null object) error = nil, want error")
	}

	if !strings.Contains(err.Error(), "unknown image object") {
		t.Errorf("error = %q, want substring %q", err.Error(), "unknown image object")
	}
}

func TestImagesFromListUnknownObject(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	list := types.ListValueMust(imageObjectType(), []attr.Value{
		types.ObjectUnknown(imageObjectType().AttrTypes),
	})

	_, err := limaProvider.ImagesFromList(list)
	if err == nil {
		t.Fatal("ImagesFromList(unknown object) error = nil, want error")
	}
}

func TestImagesFromListNonStringLocation(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	// An object whose location attribute is not a string: attributeString must
	// return "" and the location check must reject it.
	customType := types.ObjectType{
		AttrTypes: map[string]attr.Type{
			imageAttrLocation: types.Int64Type,
			imageAttrArch:     types.StringType,
			imageAttrDigest:   types.StringType,
		},
	}
	obj := types.ObjectValueMust(customType.AttrTypes, map[string]attr.Value{
		imageAttrLocation: types.Int64Value(123),
		imageAttrArch:     types.StringValue(archAarch64),
		imageAttrDigest:   types.StringValue("sha256:abc123"),
	})
	list := types.ListValueMust(customType, []attr.Value{obj})

	_, err := limaProvider.ImagesFromList(list)
	if err == nil {
		t.Fatal("ImagesFromList(non-string location) error = nil, want error")
	}
}

func TestInstanceConfigFromModelInvalidImages(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	var model limaProvider.InstanceModel

	model.Template = types.StringValue("template:ubuntu")
	model.Images = imageList(nullImageObject())

	_, err := limaProvider.InstanceConfigFromModel(model)
	if err == nil {
		t.Fatal("InstanceConfigFromModel(invalid images) error = nil, want error")
	}

	if !strings.Contains(err.Error(), "invalid images") {
		t.Errorf("error = %q, want substring %q", err.Error(), "invalid images")
	}
}

// ── lifecycle_command ────────────────────────────────────────────────────────

// lifecycleAttrTypes declares the attribute types of a lifecycle_command block.
func lifecycleAttrTypes() map[string]attr.Type {
	return map[string]attr.Type{
		attrOnCreate: types.StringType,
		attrOnUpdate: types.StringType,
	}
}

// lifecycleCommandObject builds a lifecycle_command object with the given values.
func lifecycleCommandObject(onCreate, onUpdate attr.Value) types.Object {
	return types.ObjectValueMust(lifecycleAttrTypes(), map[string]attr.Value{
		attrOnCreate: onCreate,
		attrOnUpdate: onUpdate,
	})
}

func TestLifecycleCommandFromObjectNull(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	cmdObj := types.ObjectNull(lifecycleAttrTypes())

	lifecycle := limaProvider.LifecycleCommandFromObject(cmdObj)
	if lifecycle != nil {
		t.Errorf("LifecycleCommandFromObject(null) = %v, want nil", lifecycle)
	}
}

func TestLifecycleCommandFromObjectUnknown(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	cmdObj := types.ObjectUnknown(lifecycleAttrTypes())

	lifecycle := limaProvider.LifecycleCommandFromObject(cmdObj)
	if lifecycle != nil {
		t.Errorf("LifecycleCommandFromObject(unknown) = %v, want nil", lifecycle)
	}
}

func TestLifecycleCommandFromObjectEmpty(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	nullAttrs := lifecycleCommandObject(types.StringNull(), types.StringNull())

	lifecycle := limaProvider.LifecycleCommandFromObject(nullAttrs)
	if lifecycle != nil {
		t.Errorf("LifecycleCommandFromObject(null attrs) = %v, want nil", lifecycle)
	}

	blankAttrs := lifecycleCommandObject(types.StringValue(""), types.StringValue(""))

	lifecycle = limaProvider.LifecycleCommandFromObject(blankAttrs)
	if lifecycle != nil {
		t.Errorf("LifecycleCommandFromObject(empty strings) = %v, want nil", lifecycle)
	}
}

func TestLifecycleCommandFromObjectOnlyOnCreate(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	cmdObj := lifecycleCommandObject(types.StringValue("echo created"), types.StringNull())

	lifecycle := limaProvider.LifecycleCommandFromObject(cmdObj)
	if lifecycle == nil {
		t.Fatal("LifecycleCommandFromObject(only on_create) = nil, want value")
	}

	if lifecycle.OnCreate != "echo created" {
		t.Errorf("OnCreate = %q, want %q", lifecycle.OnCreate, "echo created")
	}

	if lifecycle.OnUpdate != "" {
		t.Errorf("OnUpdate = %q, want empty", lifecycle.OnUpdate)
	}
}

func TestLifecycleCommandFromObjectOnlyOnUpdate(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	cmdObj := lifecycleCommandObject(types.StringNull(), types.StringValue("echo updated"))

	lifecycle := limaProvider.LifecycleCommandFromObject(cmdObj)
	if lifecycle == nil {
		t.Fatal("LifecycleCommandFromObject(only on_update) = nil, want value")
	}

	if lifecycle.OnUpdate != "echo updated" {
		t.Errorf("OnUpdate = %q, want %q", lifecycle.OnUpdate, "echo updated")
	}

	if lifecycle.OnCreate != "" {
		t.Errorf("OnCreate = %q, want empty", lifecycle.OnCreate)
	}
}

func TestLifecycleCommandFromObjectBothSet(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	cmdObj := lifecycleCommandObject(types.StringValue("echo created"), types.StringValue("echo updated"))

	lifecycle := limaProvider.LifecycleCommandFromObject(cmdObj)
	if lifecycle == nil {
		t.Fatal("LifecycleCommandFromObject(both set) = nil, want value")
	}

	if lifecycle.OnCreate != "echo created" {
		t.Errorf("OnCreate = %q, want %q", lifecycle.OnCreate, "echo created")
	}

	if lifecycle.OnUpdate != "echo updated" {
		t.Errorf("OnUpdate = %q, want %q", lifecycle.OnUpdate, "echo updated")
	}
}

// diskModelWithFormat builds a DiskModel whose format attribute holds the
// given value, for ApplyDisk refresh tests.
func diskModelWithFormat(format types.String) limaProvider.DiskModel {
	return limaProvider.DiskModel{
		ID:           types.StringNull(),
		Name:         types.StringValue(diskName),
		Host:         types.StringNull(),
		Size:         types.StringValue("20GiB"),
		Format:       format,
		Source:       types.StringNull(),
		ActualFormat: types.StringNull(),
		Dir:          types.StringNull(),
		Instance:     types.StringNull(),
		InstanceDir:  types.StringNull(),
		MountPoint:   types.StringNull(),
		FSType:       types.StringNull(),
		Timeouts:     timeouts.Value{},
	}
}

// TestApplyDiskDoesNotOverwriteRequestedFormat pins the M5 data-loss guard:
// on vz hosts Lima converts qcow2 → raw, and the live format must NOT
// overwrite the user's declared format in state — a divergent format would
// force a RequiresReplace plan that destroys the disk content. The live
// format belongs in ActualFormat instead.
func TestApplyDiskDoesNotOverwriteRequestedFormat(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	model := diskModelWithFormat(types.StringValue(diskFormatQcow2))

	live := baseDisk()
	live.Format = domain.DiskFormatRaw

	model.ApplyDisk(live)

	if model.Format.ValueString() != diskFormatQcow2 {
		t.Errorf("Format = %q, want %q (the user-requested format must survive refresh)",
			model.Format.ValueString(), diskFormatQcow2)
	}

	if model.ActualFormat.ValueString() != diskFormatRaw {
		t.Errorf("ActualFormat = %q, want %q", model.ActualFormat.ValueString(), diskFormatRaw)
	}
}

// TestApplyDiskLeavesUndeclaredFormatNull pins the null-format edge case:
// when the user declared no format, Format stays null across refresh (null
// config vs null state produces no diff, hence no spurious replace), while
// ActualFormat carries the live format so state is not empty.
func TestApplyDiskLeavesUndeclaredFormatNull(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	model := diskModelWithFormat(types.StringNull())

	live := baseDisk()
	live.Format = domain.DiskFormatRaw

	model.ApplyDisk(live)

	if !model.Format.IsNull() {
		t.Errorf("Format = %q, want null (undeclared format must stay null)", model.Format.ValueString())
	}

	if model.ActualFormat.ValueString() != diskFormatRaw {
		t.Errorf("ActualFormat = %q, want %q", model.ActualFormat.ValueString(), diskFormatRaw)
	}
}

// TestApplyDiskPreservesSizeNoFalseShrink pins the A6-A2 guard at the model
// boundary: a live disk of 1536MiB must land in state as a size that parses
// back to the same byte count, so the grow-only modifier does not report a
// false "Size Cannot Shrink" on the next plan while the configuration still
// declares the same size.
func TestApplyDiskPreservesSizeNoFalseShrink(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	live := baseDisk()
	live.Size = 1536 * 1024 * 1024 // 1536MiB: not a whole number of GiB

	model := diskModelWithFormat(types.StringValue(diskFormatQcow2))
	model.ApplyDisk(live)

	if model.Size.ValueString() != testSizeFaithful {
		t.Fatalf("Size = %q, want %q (faithful size, not a rounded one)",
			model.Size.ValueString(), testSizeFaithful)
	}

	// The next plan compares the configured size against the state size with
	// the grow-only modifier; equal byte counts must pass without error.
	resp := &planmodifier.StringResponse{}
	limaProvider.GrowOnlySize{}.PlanModifyString(context.Background(),
		growOnlyRequest(model.Size, types.StringValue(testSizeFaithful)), resp)

	if resp.Diagnostics.HasError() {
		t.Errorf("PlanModifyString() unexpected diagnostics for unchanged size: %v", resp.Diagnostics)
	}
}
