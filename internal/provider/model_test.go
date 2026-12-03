package provider_test

import (
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/types"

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
		imageAttrArch:     types.StringValue("aarch64"),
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

	if string(images[0].Arch) != "aarch64" {
		t.Errorf("Arch = %q, want %q", string(images[0].Arch), "aarch64")
	}

	if images[0].Digest != "sha256:abc123" {
		t.Errorf("Digest = %q, want %q", images[0].Digest, "sha256:abc123")
	}
}

func TestImagesFromListMissingLocation(t *testing.T) {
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
	t.Parallel()

	var model limaProvider.InstanceModel

	_, err := limaProvider.InstanceConfigFromModel(model)
	if err == nil {
		t.Fatal("InstanceConfigFromModel(empty) error = nil, want error")
	}

	if !strings.Contains(err.Error(), "one of template, config, or images is required") {
		t.Errorf("error = %q, want substring %q", err.Error(), "one of template, config, or images is required")
	}
}

func TestInstanceConfigFromModelRejectsTemplateWithImages(t *testing.T) {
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

	if !cfg.Plain {
		t.Errorf("Plain = false, want true")
	}

	if len(cfg.Images) != 0 {
		t.Errorf("Images = %v, want empty", cfg.Images)
	}
}

func TestInstanceConfigFromModelWithImages(t *testing.T) {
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
	t.Parallel()

	list := types.ListValueMust(types.StringType, []attr.Value{types.StringValue("not-an-object")})

	_, err := limaProvider.ImagesFromList(list)
	if err == nil {
		t.Fatal("ImagesFromList(non-object element) error = nil, want error")
	}
}

func TestImagesFromListNullObject(t *testing.T) {
	t.Parallel()

	list := types.ListValueMust(imageObjectType(), []attr.Value{
		types.ObjectNull(imageObjectType().AttrTypes),
	})

	_, err := limaProvider.ImagesFromList(list)
	if err == nil {
		t.Fatal("ImagesFromList(null object) error = nil, want error")
	}

	if !strings.Contains(err.Error(), "null or unknown image object") {
		t.Errorf("error = %q, want substring %q", err.Error(), "null or unknown image object")
	}
}

func TestImagesFromListUnknownObject(t *testing.T) {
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
		imageAttrArch:     types.StringValue("aarch64"),
		imageAttrDigest:   types.StringValue("sha256:abc123"),
	})
	list := types.ListValueMust(customType, []attr.Value{obj})

	_, err := limaProvider.ImagesFromList(list)
	if err == nil {
		t.Fatal("ImagesFromList(non-string location) error = nil, want error")
	}
}

func TestImagesFromListAbsentAttributes(t *testing.T) {
	t.Parallel()

	customType := types.ObjectType{
		AttrTypes: map[string]attr.Type{
			imageAttrLocation: types.StringType,
			imageAttrArch:     types.StringType,
			imageAttrDigest:   types.StringType,
		},
	}
	// Object with no attributes at all: attributeString must return "" and the
	// location check must reject it.
	obj := types.ObjectValueMust(customType.AttrTypes, map[string]attr.Value{})
	list := types.ListValueMust(customType, []attr.Value{obj})

	_, err := limaProvider.ImagesFromList(list)
	if err == nil {
		t.Fatal("ImagesFromList(absent attributes) error = nil, want error")
	}
}

func TestInstanceConfigFromModelInvalidImages(t *testing.T) {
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
