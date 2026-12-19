package provider_test

import (
	"maps"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-framework/types/basetypes"

	"github.com/motim/terraform-provider-lima/internal/domain"
	"github.com/motim/terraform-provider-lima/internal/helpers"
	limaProvider "github.com/motim/terraform-provider-lima/internal/provider"
)

// ── generic builders ─────────────────────────────────────────────────────────

// obj builds an object whose attributes default to null and then applies the
// given overrides (which must match the declared attr types).
func obj(t *testing.T, attrTypes map[string]attr.Type, overrides map[string]attr.Value) types.Object {
	t.Helper()

	values := make(map[string]attr.Value, len(attrTypes))
	for name, typ := range attrTypes {
		switch typ := typ.(type) {
		case basetypes.StringType:
			values[name] = types.StringNull()
		case basetypes.BoolType:
			values[name] = types.BoolNull()
		case basetypes.Int64Type:
			values[name] = types.Int64Null()
		case types.ObjectType:
			values[name] = types.ObjectNull(typ.AttrTypes)
		case types.ListType:
			values[name] = types.ListNull(typ.ElementType())
		case types.MapType:
			values[name] = types.MapNull(typ.ElementType())
		default:
			t.Fatalf("unsupported attr type %T", typ)
		}
	}

	maps.Copy(values, overrides)

	return types.ObjectValueMust(attrTypes, values)
}

// objectAttrTypes extracts the AttrTypes of an object-typed attribute.
func objectAttrTypes(t *testing.T, attrTypes map[string]attr.Type, name string) map[string]attr.Type {
	t.Helper()

	objType, ok := attrTypes[name].(types.ObjectType)
	if !ok {
		t.Fatalf("attr %q: expected types.ObjectType, got %T", name, attrTypes[name])
	}

	return objType.AttrTypes
}

// listElemTypes extracts the AttrTypes of an object-typed list element.
func listElemTypes(t *testing.T, attrTypes map[string]attr.Type, name string) map[string]attr.Type {
	t.Helper()

	listType, listTypeAssertionOk := attrTypes[name].(types.ListType)
	if !listTypeAssertionOk {
		t.Fatalf("attr %q: expected types.ListType, got %T", name, attrTypes[name])
	}

	elemType, listTypeAssertionOk := listType.ElementType().(types.ObjectType)
	if !listTypeAssertionOk {
		t.Fatalf("attr %q: expected element types.ObjectType, got %T", name, listType.ElementType())
	}

	return elemType.AttrTypes
}

// objectList builds a list of objects with the given attr types.
func objectList(t *testing.T, attrTypes map[string]attr.Type, objects ...types.Object) types.List {
	t.Helper()

	elements := make([]attr.Value, 0, len(objects))
	for _, o := range objects {
		elements = append(elements, o)
	}

	return types.ListValueMust(types.ObjectType{AttrTypes: attrTypes}, elements)
}

func strList(values ...string) types.List {
	elements := make([]attr.Value, 0, len(values))
	for _, v := range values {
		elements = append(elements, types.StringValue(v))
	}

	return types.ListValueMust(types.StringType, elements)
}

func intList(values ...int) types.List {
	elements := make([]attr.Value, 0, len(values))
	for _, v := range values {
		elements = append(elements, types.Int64Value(int64(v)))
	}

	return types.ListValueMust(types.Int64Type, elements)
}

func strMap(values map[string]string) types.Map {
	m := make(map[string]attr.Value, len(values))
	for k, v := range values {
		m[k] = types.StringValue(v)
	}

	return types.MapValueMust(types.StringType, m)
}

// ── images: kernel / initrd / variant / archVariant ──────────────────────────

func kernelAndInitrdAttrTypes(kernelTypes, initrdTypes map[string]attr.Type) map[string]attr.Type {
	return map[string]attr.Type{
		imageAttrLocation: types.StringType,
		imageAttrArch:     types.StringType,
		imageAttrDigest:   types.StringType,
		attrVariant:       types.StringType,
		attrArchVariant:   types.StringType,
		attrKernel:        types.ObjectType{AttrTypes: kernelTypes},
		attrInitrd:        types.ObjectType{AttrTypes: initrdTypes},
	}
}

func kernelAndInitrdImageObject(t *testing.T, attrTypes, kernelTypes, initrdTypes map[string]attr.Type) types.Object {
	t.Helper()

	return obj(t, attrTypes, map[string]attr.Value{
		imageAttrLocation: types.StringValue("https://example.com/image.qcow2"),
		imageAttrArch:     types.StringValue(archAarch64),
		imageAttrDigest:   types.StringValue("sha256:def456"),
		attrVariant:       types.StringValue(variantUbuntu),
		attrArchVariant:   types.StringValue("ubuntu-arm64"),
		attrKernel: obj(t, kernelTypes, map[string]attr.Value{
			imageAttrLocation: types.StringValue("https://example.com/kernel.vmlinuz"),
			imageAttrArch:     types.StringValue(archAarch64),
			imageAttrDigest:   types.StringValue("sha256:kernel"),
			attrCmdline:       types.StringValue("console=ttyS0"),
		}),
		attrInitrd: obj(t, initrdTypes, map[string]attr.Value{
			imageAttrLocation: types.StringValue("https://example.com/initrd.img"),
			imageAttrArch:     types.StringValue(archAarch64),
			imageAttrDigest:   types.StringValue("sha256:initrd"),
		}),
	})
}

func assertImageVariantFields(t *testing.T, image domain.InstanceImage) {
	t.Helper()

	if image.Variant != variantUbuntu {
		t.Errorf("Variant = %q, want %q", image.Variant, variantUbuntu)
	}

	if image.ArchVariant != "ubuntu-arm64" {
		t.Errorf("ArchVariant = %q, want %q", image.ArchVariant, "ubuntu-arm64")
	}
}

func assertImageKernelAndInitrd(t *testing.T, image domain.InstanceImage) {
	t.Helper()

	if image.Kernel == nil {
		t.Fatal("Kernel = nil, want populated")
	}

	if image.Kernel.Location != "https://example.com/kernel.vmlinuz" {
		t.Errorf("Kernel.Location = %q", image.Kernel.Location)
	}

	if image.Kernel.Cmdline != "console=ttyS0" {
		t.Errorf("Kernel.Cmdline = %q, want %q", image.Kernel.Cmdline, "console=ttyS0")
	}

	if image.Initrd == nil {
		t.Fatal("Initrd = nil, want populated")
	}

	if image.Initrd.Location != "https://example.com/initrd.img" {
		t.Errorf("Initrd.Location = %q", image.Initrd.Location)
	}
}

func TestImagesFromListWithKernelAndInitrd(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	kernelTypes := map[string]attr.Type{
		imageAttrLocation: types.StringType,
		imageAttrArch:     types.StringType,
		imageAttrDigest:   types.StringType,
		attrCmdline:       types.StringType,
	}
	initrdTypes := map[string]attr.Type{
		imageAttrLocation: types.StringType,
		imageAttrArch:     types.StringType,
		imageAttrDigest:   types.StringType,
	}
	attrTypes := kernelAndInitrdAttrTypes(kernelTypes, initrdTypes)
	image := kernelAndInitrdImageObject(t, attrTypes, kernelTypes, initrdTypes)

	images, err := limaProvider.ImagesFromList(objectList(t, attrTypes, image))
	if err != nil {
		t.Fatalf("ImagesFromList(valid) error = %v", err)
	}

	if len(images) != 1 {
		t.Fatalf("ImagesFromList(valid) returned %d images, want 1", len(images))
	}

	image0 := images[0]
	assertImageVariantFields(t, image0)
	assertImageKernelAndInitrd(t, image0)
}

func TestImagesFromListKernelMissingLocation(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	kernelTypes := map[string]attr.Type{
		imageAttrLocation: types.StringType,
		imageAttrArch:     types.StringType,
		imageAttrDigest:   types.StringType,
		attrCmdline:       types.StringType,
	}
	attrTypes := map[string]attr.Type{
		imageAttrLocation: types.StringType,
		imageAttrArch:     types.StringType,
		imageAttrDigest:   types.StringType,
		attrVariant:       types.StringType,
		attrArchVariant:   types.StringType,
		attrKernel:        types.ObjectType{AttrTypes: kernelTypes},
		attrInitrd: types.ObjectType{AttrTypes: map[string]attr.Type{
			imageAttrLocation: types.StringType,
			imageAttrArch:     types.StringType,
			imageAttrDigest:   types.StringType,
		}},
	}

	image := obj(t, attrTypes, map[string]attr.Value{
		imageAttrLocation: types.StringValue("https://example.com/image.qcow2"),
		attrKernel: obj(t, kernelTypes, map[string]attr.Value{
			imageAttrLocation: types.StringValue(""),
		}),
	})

	_, err := limaProvider.ImagesFromList(objectList(t, attrTypes, image))
	if err == nil {
		t.Fatal("ImagesFromList(kernel without location) error = nil, want error")
	}

	if !strings.Contains(err.Error(), "kernel location is required") {
		t.Errorf("error = %q, want substring %q", err.Error(), "kernel location is required")
	}
}

func TestImagesFromListInitrdMissingLocation(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	initrdTypes := map[string]attr.Type{
		imageAttrLocation: types.StringType,
		imageAttrArch:     types.StringType,
		imageAttrDigest:   types.StringType,
	}
	attrTypes := map[string]attr.Type{
		imageAttrLocation: types.StringType,
		imageAttrArch:     types.StringType,
		imageAttrDigest:   types.StringType,
		attrVariant:       types.StringType,
		attrArchVariant:   types.StringType,
		attrKernel: types.ObjectType{AttrTypes: map[string]attr.Type{
			imageAttrLocation: types.StringType,
			imageAttrArch:     types.StringType,
			imageAttrDigest:   types.StringType,
			attrCmdline:       types.StringType,
		}},
		attrInitrd: types.ObjectType{AttrTypes: initrdTypes},
	}

	image := obj(t, attrTypes, map[string]attr.Value{
		imageAttrLocation: types.StringValue("https://example.com/image.qcow2"),
		attrInitrd: obj(t, initrdTypes, map[string]attr.Value{
			imageAttrLocation: types.StringValue(""),
		}),
	})

	_, err := limaProvider.ImagesFromList(objectList(t, attrTypes, image))
	if err == nil {
		t.Fatal("ImagesFromList(initrd without location) error = nil, want error")
	}

	if !strings.Contains(err.Error(), "initrd location is required") {
		t.Errorf("error = %q, want substring %q", err.Error(), "initrd location is required")
	}
}

func TestImagesFromListKernelAndInitrdNull(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	attrTypes := map[string]attr.Type{
		imageAttrLocation: types.StringType,
		imageAttrArch:     types.StringType,
		imageAttrDigest:   types.StringType,
		attrVariant:       types.StringType,
		attrArchVariant:   types.StringType,
		attrKernel:        types.ObjectType{AttrTypes: map[string]attr.Type{imageAttrLocation: types.StringType}},
		attrInitrd:        types.ObjectType{AttrTypes: map[string]attr.Type{imageAttrLocation: types.StringType}},
	}

	image := obj(t, attrTypes, map[string]attr.Value{
		imageAttrLocation: types.StringValue("https://example.com/image.qcow2"),
	})

	images, err := limaProvider.ImagesFromList(objectList(t, attrTypes, image))
	if err != nil {
		t.Fatalf("ImagesFromList(null kernel/initrd) error = %v", err)
	}

	if len(images) != 1 {
		t.Fatalf("ImagesFromList(null kernel/initrd) returned %d images, want 1", len(images))
	}

	if images[0].Kernel != nil {
		t.Errorf("Kernel = %v, want nil", images[0].Kernel)
	}

	if images[0].Initrd != nil {
		t.Errorf("Initrd = %v, want nil", images[0].Initrd)
	}
}

// ── additional_disks ─────────────────────────────────────────────────────────

func additionalDiskType() map[string]attr.Type {
	return map[string]attr.Type{
		attrName:       types.StringType,
		attrFormat:     types.BoolType,
		attrFsType:     types.StringType,
		"fs_args":      types.ListType{ElemType: types.StringType},
		"mount":        types.BoolType,
		attrMountPoint: types.StringType,
	}
}

func assertAdditionalDiskScalars(t *testing.T, disk *domain.AdditionalDisk) {
	t.Helper()

	if disk.Name != "disk-1" {
		t.Errorf("Name = %q, want %q", disk.Name, "disk-1")
	}

	if disk.Format == nil || !*disk.Format {
		t.Errorf("Format = %v, want true", disk.Format)
	}

	if disk.FSType == nil || *disk.FSType != fsTypeXFS {
		t.Errorf("FSType = %v, want %q", disk.FSType, fsTypeXFS)
	}

	if disk.Mount == nil || *disk.Mount {
		t.Errorf("Mount = %v, want false", disk.Mount)
	}

	if disk.MountPoint == nil || *disk.MountPoint != "/mnt/data" {
		t.Errorf("MountPoint = %v, want %q", disk.MountPoint, "/mnt/data")
	}
}

func assertAdditionalDiskFSArgs(t *testing.T, disk *domain.AdditionalDisk) {
	t.Helper()

	if len(disk.FSArgs) != 2 || disk.FSArgs[0] != "-o" || disk.FSArgs[1] != "size=2G" {
		t.Errorf("FSArgs = %v, want [-o size=2G]", disk.FSArgs)
	}
}

func TestAdditionalDisksFromListValid(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	attrTypes := additionalDiskType()
	disk := obj(t, attrTypes, map[string]attr.Value{
		attrName:       types.StringValue("disk-1"),
		attrFormat:     types.BoolValue(true),
		attrFsType:     types.StringValue(fsTypeXFS),
		"fs_args":      strList("-o", "size=2G"),
		"mount":        types.BoolValue(false),
		attrMountPoint: types.StringValue("/mnt/data"),
	})

	disks, err := limaProvider.AdditionalDisksFromList(objectList(t, attrTypes, disk))
	if err != nil {
		t.Fatalf("AdditionalDisksFromList() error = %v", err)
	}

	if len(disks) != 1 {
		t.Fatalf("AdditionalDisksFromList(valid) returned %d disks, want 1", len(disks))
	}

	disk0 := disks[0]
	assertAdditionalDiskScalars(t, &disk0)
	assertAdditionalDiskFSArgs(t, &disk0)
}

func TestAdditionalDisksFromListMissingName(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	attrTypes := additionalDiskType()
	disk := obj(t, attrTypes, map[string]attr.Value{
		attrName: types.StringValue(""),
	})

	_, err := limaProvider.AdditionalDisksFromList(objectList(t, attrTypes, disk))
	if err == nil {
		t.Fatal("AdditionalDisksFromList(missing name) error = nil, want error")
	}

	if !strings.Contains(err.Error(), "require a name") {
		t.Errorf("error = %q, want substring %q", err.Error(), "require a name")
	}
}

func TestAdditionalDisksFromListNullElement(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	attrTypes := additionalDiskType()
	list := objectList(t, attrTypes, types.ObjectNull(attrTypes))

	_, err := limaProvider.AdditionalDisksFromList(list)
	if err == nil {
		t.Fatal("AdditionalDisksFromList(null element) error = nil, want error")
	}

	if !strings.Contains(err.Error(), "must be objects") {
		t.Errorf("error = %q, want substring %q", err.Error(), "must be objects")
	}
}

func TestAdditionalDisksFromListNullList(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	disks, err := limaProvider.AdditionalDisksFromList(types.ListNull(types.ObjectType{AttrTypes: additionalDiskType()}))
	if err != nil {
		t.Fatalf("AdditionalDisksFromList() error = %v", err)
	}

	if disks != nil {
		t.Errorf("AdditionalDisksFromList(null) = %v, want nil", disks)
	}
}

// ── mounts ───────────────────────────────────────────────────────────────────

func mountType() map[string]attr.Type {
	return map[string]attr.Type{
		imageAttrLocation: types.StringType,
		attrMountPoint:    types.StringType,
		attrWritable:      types.BoolType,
		attrSshfs: types.ObjectType{AttrTypes: map[string]attr.Type{
			attrCache:         types.BoolType,
			"follow_symlinks": types.BoolType,
			"sftp_driver":     types.StringType,
		}},
		attrNineP: types.ObjectType{AttrTypes: map[string]attr.Type{
			"security_model":   types.StringType,
			"protocol_version": types.StringType,
			attrMsize:          types.StringType,
			attrCache:          types.StringType,
		}},
		attrVirtiofs: types.ObjectType{AttrTypes: map[string]attr.Type{
			attrQueueSize: types.Int64Type,
		}},
	}
}

func TestMountsFromListValid(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	attrTypes := mountType()
	mount := obj(t, attrTypes, map[string]attr.Value{
		imageAttrLocation: types.StringValue("/host/path"),
		attrMountPoint:    types.StringValue("/mnt/host"),
		attrWritable:      types.BoolValue(true),
		attrSshfs: obj(t, objectAttrTypes(t, attrTypes, attrSshfs), map[string]attr.Value{
			attrCache:         types.BoolValue(true),
			"follow_symlinks": types.BoolValue(false),
			"sftp_driver":     types.StringValue("fuse"),
		}),
		attrNineP: obj(t, objectAttrTypes(t, attrTypes, attrNineP), map[string]attr.Value{
			"security_model":   types.StringValue("mapped"),
			"protocol_version": types.StringValue("9p2000.L"),
			attrMsize:          types.StringValue("8192"),
			attrCache:          types.StringValue("none"),
		}),
		attrVirtiofs: obj(t, objectAttrTypes(t, attrTypes, attrVirtiofs), map[string]attr.Value{
			attrQueueSize: types.Int64Value(4),
		}),
	})

	mounts, err := limaProvider.MountsFromList(objectList(t, attrTypes, mount))
	if err != nil {
		t.Fatalf("MountsFromList() error = %v", err)
	}

	if len(mounts) != 1 {
		t.Fatalf("MountsFromList(valid) returned %d mounts, want 1", len(mounts))
	}

	mount0 := mounts[0]
	assertMountBasics(t, &mount0)
	assertMountSSHFS(t, &mount0)
	assertMountNineP(t, &mount0)
	assertMountVirtiofs(t, &mount0)
}

func assertMountBasics(t *testing.T, mount *domain.MountShape) {
	t.Helper()

	if mount.Location != "/host/path" {
		t.Errorf("Location = %q, want %q", mount.Location, "/host/path")
	}

	if mount.MountPoint == nil || *mount.MountPoint != "/mnt/host" {
		t.Errorf("MountPoint = %v, want %q", mount.MountPoint, "/mnt/host")
	}

	if mount.Writable == nil || !*mount.Writable {
		t.Errorf("Writable = %v, want true", mount.Writable)
	}
}

func assertMountSSHFS(t *testing.T, mount *domain.MountShape) {
	t.Helper()

	if mount.SSHFS == nil {
		t.Fatal("SSHFS = nil, want populated")
	}

	if mount.SSHFS.Cache == nil || !*mount.SSHFS.Cache {
		t.Errorf("SSHFS.Cache = %v, want true", mount.SSHFS.Cache)
	}

	if mount.SSHFS.FollowSymlinks == nil || *mount.SSHFS.FollowSymlinks {
		t.Errorf("SSHFS.FollowSymlinks = %v, want false", mount.SSHFS.FollowSymlinks)
	}

	if mount.SSHFS.SFTPDriver == nil || *mount.SSHFS.SFTPDriver != "fuse" {
		t.Errorf("SSHFS.SFTPDriver = %v, want %q", mount.SSHFS.SFTPDriver, "fuse")
	}
}

func assertMountNineP(t *testing.T, mount *domain.MountShape) {
	t.Helper()

	if mount.NineP == nil {
		t.Fatal("NineP = nil, want populated")
	}

	if mount.NineP.SecurityModel == nil || *mount.NineP.SecurityModel != "mapped" {
		t.Errorf("NineP.SecurityModel = %v, want %q", mount.NineP.SecurityModel, "mapped")
	}

	if mount.NineP.ProtocolVersion == nil || *mount.NineP.ProtocolVersion != "9p2000.L" {
		t.Errorf("NineP.ProtocolVersion = %v, want %q", mount.NineP.ProtocolVersion, "9p2000.L")
	}

	if mount.NineP.Msize == nil || *mount.NineP.Msize != "8192" {
		t.Errorf("NineP.Msize = %v, want %q", mount.NineP.Msize, "8192")
	}

	if mount.NineP.Cache == nil || *mount.NineP.Cache != "none" {
		t.Errorf("NineP.Cache = %v, want %q", mount.NineP.Cache, "none")
	}
}

func assertMountVirtiofs(t *testing.T, mount *domain.MountShape) {
	t.Helper()

	if mount.Virtiofs == nil {
		t.Fatal("Virtiofs = nil, want populated")
	}

	if mount.Virtiofs.QueueSize == nil || *mount.Virtiofs.QueueSize != 4 {
		t.Errorf("Virtiofs.QueueSize = %v, want 4", mount.Virtiofs.QueueSize)
	}
}

func TestMountsFromListMissingLocation(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	attrTypes := mountType()
	mount := obj(t, attrTypes, map[string]attr.Value{
		imageAttrLocation: types.StringValue(""),
	})

	_, err := limaProvider.MountsFromList(objectList(t, attrTypes, mount))
	if err == nil {
		t.Fatal("MountsFromList(missing location) error = nil, want error")
	}

	if !strings.Contains(err.Error(), "mounts entries require a location") {
		t.Errorf("error = %q, want substring %q", err.Error(), "mounts entries require a location")
	}
}

func TestMountsFromListNullElement(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	attrTypes := mountType()
	list := objectList(t, attrTypes, types.ObjectNull(attrTypes))

	_, err := limaProvider.MountsFromList(list)
	if err == nil {
		t.Fatal("MountsFromList(null element) error = nil, want error")
	}

	if !strings.Contains(err.Error(), "must be objects") {
		t.Errorf("error = %q, want substring %q", err.Error(), "must be objects")
	}
}

func TestMountsFromListNullList(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	mounts, err := limaProvider.MountsFromList(types.ListNull(types.ObjectType{AttrTypes: mountType()}))
	if err != nil {
		t.Fatalf("MountsFromList() error = %v", err)
	}

	if mounts != nil {
		t.Errorf("MountsFromList(null) = %v, want nil", mounts)
	}
}

func TestMountsFromListNullNestedObjects(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	attrTypes := mountType()
	mountObject := obj(t, attrTypes, map[string]attr.Value{
		imageAttrLocation: types.StringValue("/host/path"),
	})

	mounts, err := limaProvider.MountsFromList(objectList(t, attrTypes, mountObject))
	if err != nil {
		t.Fatalf("MountsFromList() error = %v", err)
	}

	if len(mounts) != 1 {
		t.Fatalf("MountsFromList(null nested) returned %d mounts, want 1", len(mounts))
	}

	mount := mounts[0]
	if mount.SSHFS != nil {
		t.Errorf("SSHFS = %v, want nil", mount.SSHFS)
	}

	if mount.NineP != nil {
		t.Errorf("NineP = %v, want nil", mount.NineP)
	}

	if mount.Virtiofs != nil {
		t.Errorf("Virtiofs = %v, want nil", mount.Virtiofs)
	}
}

func TestMountsFromListNonObjectNestedAttribute(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	// The attrSshfs attribute is declared as a string but the schema expects a
	// nested object; nestedObjectAttrs must treat it as absent.
	attrTypes := map[string]attr.Type{
		imageAttrLocation: types.StringType,
		attrMountPoint:    types.StringType,
		attrWritable:      types.BoolType,
		attrSshfs:         types.StringType,
		attrNineP:         types.ObjectType{AttrTypes: map[string]attr.Type{attrMsize: types.StringType}},
		attrVirtiofs:      types.ObjectType{AttrTypes: map[string]attr.Type{attrQueueSize: types.Int64Type}},
	}

	mount := obj(t, attrTypes, map[string]attr.Value{
		imageAttrLocation: types.StringValue("/host/path"),
		attrSshfs:         types.StringValue("not-an-object"),
	})

	mounts, err := limaProvider.MountsFromList(objectList(t, attrTypes, mount))
	if err != nil {
		t.Fatalf("MountsFromList() error = %v", err)
	}

	if len(mounts) != 1 {
		t.Fatalf("MountsFromList(non-object nested) returned %d mounts, want 1", len(mounts))
	}

	if mounts[0].SSHFS != nil {
		t.Errorf("SSHFS = %v, want nil", mounts[0].SSHFS)
	}
}

// ── firmware ─────────────────────────────────────────────────────────────────

func firmwareType() map[string]attr.Type {
	return map[string]attr.Type{
		attrLegacyBios: types.BoolType,
		attrImages: types.ListType{ElemType: types.ObjectType{AttrTypes: map[string]attr.Type{
			imageAttrLocation: types.StringType,
			imageAttrArch:     types.StringType,
			imageAttrDigest:   types.StringType,
			attrVMType:        types.StringType,
		}}},
	}
}

func TestFirmwareFromObjectNull(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	firmware, err := limaProvider.FirmwareFromObject(types.ObjectNull(firmwareType()))
	if err == nil {
		t.Error("FirmwareFromObject(null) error = nil, want error")
	}

	if firmware != nil {
		t.Errorf("FirmwareFromObject(null) = %v, want nil", firmware)
	}
}

func TestFirmwareFromObjectValid(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	attrTypes := firmwareType()
	imageTypes := listElemTypes(t, attrTypes, attrImages)
	firmware := obj(t, attrTypes, map[string]attr.Value{
		attrLegacyBios: types.BoolValue(false),
		attrImages: objectList(t, imageTypes,
			obj(t, imageTypes, map[string]attr.Value{
				imageAttrLocation: types.StringValue("https://example.com/bios.bin"),
				imageAttrArch:     types.StringValue(archAarch64),
				imageAttrDigest:   types.StringValue("sha256:fw"),
				attrVMType:        types.StringValue("uefi"),
			}),
		),
	})

	result, err := limaProvider.FirmwareFromObject(firmware)
	if err != nil {
		t.Fatalf("FirmwareFromObject() error = %v", err)
	}

	if result == nil {
		t.Fatal("FirmwareFromObject(valid) = nil, want populated")
	}

	if result.LegacyBIOS == nil || *result.LegacyBIOS {
		t.Errorf("LegacyBIOS = %v, want false", result.LegacyBIOS)
	}

	if len(result.Images) != 1 {
		t.Fatalf("Images = %v, want 1 image", result.Images)
	}

	if result.Images[0].Location != "https://example.com/bios.bin" {
		t.Errorf("Images[0].Location = %q", result.Images[0].Location)
	}

	if result.Images[0].VMType != "uefi" {
		t.Errorf("Images[0].VMType = %q", result.Images[0].VMType)
	}
}

func TestFirmwareFromObjectImagesNull(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	attrTypes := firmwareType()
	firmware := obj(t, attrTypes, map[string]attr.Value{
		attrLegacyBios: types.BoolValue(true),
	})

	result, err := limaProvider.FirmwareFromObject(firmware)
	if err != nil {
		t.Fatalf("FirmwareFromObject() error = %v", err)
	}

	if result == nil {
		t.Fatal("FirmwareFromObject(images null) = nil, want populated")
	}

	if len(result.Images) != 0 {
		t.Errorf("Images = %v, want empty", result.Images)
	}
}

func TestFirmwareFromObjectMissingImageLocation(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	attrTypes := firmwareType()
	imageTypes := listElemTypes(t, attrTypes, attrImages)
	firmware := obj(t, attrTypes, map[string]attr.Value{
		attrImages: objectList(t, imageTypes,
			obj(t, imageTypes, map[string]attr.Value{
				imageAttrLocation: types.StringValue(""),
			}),
		),
	})

	_, err := limaProvider.FirmwareFromObject(firmware)
	if err == nil {
		t.Fatal("FirmwareFromObject(missing location) error = nil, want error")
	}

	if !strings.Contains(err.Error(), "require a location") {
		t.Errorf("error = %q, want substring %q", err.Error(), "require a location")
	}
}

func TestFirmwareFromObjectNullImageElement(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	attrTypes := firmwareType()
	imageTypes := listElemTypes(t, attrTypes, attrImages)
	firmware := obj(t, attrTypes, map[string]attr.Value{
		attrImages: objectList(t, imageTypes, types.ObjectNull(imageTypes)),
	})

	_, err := limaProvider.FirmwareFromObject(firmware)
	if err == nil {
		t.Fatal("FirmwareFromObject(null element) error = nil, want error")
	}

	if !strings.Contains(err.Error(), "must be objects") {
		t.Errorf("error = %q, want substring %q", err.Error(), "must be objects")
	}
}

// ── audio / video ─────────────────────────────────────────────────────────────

func TestAudioFromObjectNull(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	attrTypes := map[string]attr.Type{
		attrDevice:       types.StringType,
		networkInterface: types.StringType,
		attrMicrophone:   types.BoolType,
	}

	result := limaProvider.AudioFromObject(types.ObjectNull(attrTypes))
	if result != nil {
		t.Errorf("AudioFromObject(null) = %v, want nil", result)
	}
}

func TestAudioFromObjectValid(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	attrTypes := map[string]attr.Type{
		attrDevice:       types.StringType,
		networkInterface: types.StringType,
		attrMicrophone:   types.BoolType,
	}

	result := limaProvider.AudioFromObject(obj(t, attrTypes, map[string]attr.Value{
		attrDevice:       types.StringValue("usb"),
		networkInterface: types.StringValue("audio"),
		attrMicrophone:   types.BoolValue(true),
	}))
	if result == nil {
		t.Fatal("AudioFromObject(valid) = nil, want populated")
	}

	if result.Device == nil || *result.Device != "usb" {
		t.Errorf("Device = %v, want %q", result.Device, "usb")
	}

	if result.Interface == nil || *result.Interface != "audio" {
		t.Errorf("Interface = %v, want %q", result.Interface, "audio")
	}

	if result.Microphone == nil || !*result.Microphone {
		t.Errorf("Microphone = %v, want true", result.Microphone)
	}
}

func TestAudioFromObjectEmptyStrings(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	attrTypes := map[string]attr.Type{
		attrDevice:       types.StringType,
		networkInterface: types.StringType,
		attrMicrophone:   types.BoolType,
	}

	result := limaProvider.AudioFromObject(obj(t, attrTypes, map[string]attr.Value{
		attrDevice:       types.StringValue(""),
		networkInterface: types.StringValue(""),
	}))
	if result.Device != nil {
		t.Errorf("Device = %v, want nil", result.Device)
	}

	if result.Interface != nil {
		t.Errorf("Interface = %v, want nil", result.Interface)
	}
}

func TestVideoFromObjectNull(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	attrTypes := map[string]attr.Type{
		attrDisplay: types.StringType,
		attrVnc: types.ObjectType{AttrTypes: map[string]attr.Type{
			attrDisplay: types.StringType,
		}},
	}

	result := limaProvider.VideoFromObject(types.ObjectNull(attrTypes))
	if result != nil {
		t.Errorf("VideoFromObject(null) = %v, want nil", result)
	}
}

func TestVideoFromObjectValid(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	vncTypes := map[string]attr.Type{
		attrDisplay: types.StringType,
	}
	attrTypes := map[string]attr.Type{
		attrDisplay: types.StringType,
		attrVnc:     types.ObjectType{AttrTypes: vncTypes},
	}

	result := limaProvider.VideoFromObject(obj(t, attrTypes, map[string]attr.Value{
		attrDisplay: types.StringValue("1280x720"),
		attrVnc: obj(t, vncTypes, map[string]attr.Value{
			attrDisplay: types.StringValue(":0"),
		}),
	}))
	if result == nil {
		t.Fatal("VideoFromObject(valid) = nil, want populated")
	}

	if result.Display == nil || *result.Display != "1280x720" {
		t.Errorf("Display = %v, want %q", result.Display, "1280x720")
	}

	if result.VNC == nil {
		t.Fatal("VNC = nil, want populated")
	}

	if result.VNC.Display == nil || *result.VNC.Display != ":0" {
		t.Errorf("VNC.Display = %v, want %q", result.VNC.Display, ":0")
	}
}

func TestVideoFromObjectWithoutVNC(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	attrTypes := map[string]attr.Type{
		attrDisplay: types.StringType,
		attrVnc: types.ObjectType{AttrTypes: map[string]attr.Type{
			attrDisplay: types.StringType,
		}},
	}

	result := limaProvider.VideoFromObject(obj(t, attrTypes, map[string]attr.Value{
		attrDisplay: types.StringValue("800x600"),
	}))
	if result == nil {
		t.Fatal("VideoFromObject(valid) = nil, want populated")
	}

	if result.VNC != nil {
		t.Errorf("VNC = %v, want nil", result.VNC)
	}
}

// ── provision ─────────────────────────────────────────────────────────────────

func provisionType() map[string]attr.Type {
	return map[string]attr.Type{
		networkModeMode:                      types.StringType,
		"skip_default_dependency_resolution": types.BoolType,
		attrScript:                           types.StringType,
		attrFile: types.ObjectType{AttrTypes: map[string]attr.Type{
			attrURL:         types.StringType,
			imageAttrDigest: types.StringType,
		}},
		"content":     types.StringType,
		"overwrite":   types.BoolType,
		"owner":       types.StringType,
		"path":        types.StringType,
		"permissions": types.StringType,
		"expression":  types.StringType,
		attrFormat:    types.StringType,
	}
}

func TestProvisionFromListValid(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	attrTypes := provisionType()
	fileTypes := objectAttrTypes(t, attrTypes, attrFile)
	provisionObject := obj(t, attrTypes, map[string]attr.Value{
		networkModeMode:                      types.StringValue(attrShell),
		"skip_default_dependency_resolution": types.BoolValue(true),
		attrScript:                           types.StringValue("echo hi"),
		attrFile: obj(t, fileTypes, map[string]attr.Value{
			attrURL:         types.StringValue("https://example.com/script.sh"),
			imageAttrDigest: types.StringValue("sha256:prov"),
		}),
		"content":     types.StringValue("cat file"),
		"overwrite":   types.BoolValue(true),
		"owner":       types.StringValue("root"),
		"path":        types.StringValue("/usr/local/bin/prov"),
		"permissions": types.StringValue("0755"),
		"expression":  types.StringValue("${HOME}/bin"),
		attrFormat:    types.StringValue("yaml"),
	})

	provisions, err := limaProvider.ProvisionFromList(objectList(t, attrTypes, provisionObject))
	if err != nil {
		t.Fatalf("ProvisionFromList() error = %v", err)
	}

	if len(provisions) != 1 {
		t.Fatalf("ProvisionFromList(valid) returned %d provisions, want 1", len(provisions))
	}

	provision := provisions[0]
	assertProvisionBaseFields(t, &provision)
	assertProvisionFile(t, &provision)
	assertProvisionStringFields(t, &provision)
}

func assertProvisionBaseFields(t *testing.T, provision *domain.ProvisionShape) {
	t.Helper()

	if provision.Mode != attrShell {
		t.Errorf("Mode = %q, want %q", provision.Mode, attrShell)
	}

	if provision.SkipDefaultDependencyResolution == nil || !*provision.SkipDefaultDependencyResolution {
		t.Errorf("SkipDefaultDependencyResolution = %v, want true", provision.SkipDefaultDependencyResolution)
	}

	if provision.Script == nil || *provision.Script != "echo hi" {
		t.Errorf("Script = %v, want %q", provision.Script, "echo hi")
	}

	if provision.Content == nil || *provision.Content != "cat file" {
		t.Errorf("Content = %v, want %q", provision.Content, "cat file")
	}

	if provision.Overwrite == nil || !*provision.Overwrite {
		t.Errorf("Overwrite = %v, want true", provision.Overwrite)
	}
}

func assertProvisionFile(t *testing.T, provision *domain.ProvisionShape) {
	t.Helper()

	if provision.File == nil {
		t.Fatal("File = nil, want populated")
	}

	if provision.File.URL != "https://example.com/script.sh" {
		t.Errorf("File.URL = %q", provision.File.URL)
	}

	if provision.File.Digest == nil || *provision.File.Digest != "sha256:prov" {
		t.Errorf("File.Digest = %v, want %q", provision.File.Digest, "sha256:prov")
	}
}

func assertProvisionStringFields(t *testing.T, provision *domain.ProvisionShape) {
	t.Helper()

	assertProvisionOwnerAndPath(t, provision)
	assertProvisionPermissionsExpressionFormat(t, provision)
}

func assertProvisionOwnerAndPath(t *testing.T, provision *domain.ProvisionShape) {
	t.Helper()

	if provision.Owner == nil || *provision.Owner != "root" {
		t.Errorf("Owner = %v, want %q", provision.Owner, "root")
	}

	if provision.Path == nil || *provision.Path != "/usr/local/bin/prov" {
		t.Errorf("Path = %v, want %q", provision.Path, "/usr/local/bin/prov")
	}
}

func assertProvisionPermissionsExpressionFormat(t *testing.T, provision *domain.ProvisionShape) {
	t.Helper()

	if provision.Permissions == nil || *provision.Permissions != "0755" {
		t.Errorf("Permissions = %v, want %q", provision.Permissions, "0755")
	}

	if provision.Expression == nil || *provision.Expression != "${HOME}/bin" {
		t.Errorf("Expression = %v, want %q", provision.Expression, "${HOME}/bin")
	}

	if provision.Format == nil || *provision.Format != "yaml" {
		t.Errorf("Format = %v, want %q", provision.Format, "yaml")
	}
}

func TestProvisionFromListFileWithoutURL(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	attrTypes := provisionType()
	fileTypes := objectAttrTypes(t, attrTypes, attrFile)
	provision := obj(t, attrTypes, map[string]attr.Value{
		attrFile: obj(t, fileTypes, map[string]attr.Value{
			attrURL:         types.StringValue(""),
			imageAttrDigest: types.StringValue("sha256:only-digest"),
		}),
	})

	provisions, err := limaProvider.ProvisionFromList(objectList(t, attrTypes, provision))
	if err != nil {
		t.Fatalf("ProvisionFromList() error = %v", err)
	}

	if provisions[0].File != nil {
		t.Errorf("File = %v, want nil", provisions[0].File)
	}
}

func TestProvisionFromListNullElement(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	attrTypes := provisionType()
	list := objectList(t, attrTypes, types.ObjectNull(attrTypes))

	_, err := limaProvider.ProvisionFromList(list)
	if err == nil {
		t.Fatal("ProvisionFromList(null element) error = nil, want error")
	}

	if !strings.Contains(err.Error(), "must be objects") {
		t.Errorf("error = %q, want substring %q", err.Error(), "must be objects")
	}
}

func TestProvisionFromListNullList(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	provisions, err := limaProvider.ProvisionFromList(types.ListNull(types.ObjectType{AttrTypes: provisionType()}))
	if err != nil {
		t.Fatalf("ProvisionFromList() error = %v", err)
	}

	if provisions != nil {
		t.Errorf("ProvisionFromList(null) = %v, want nil", provisions)
	}
}

// ── containerd ────────────────────────────────────────────────────────────────

func containerdType() map[string]attr.Type {
	return map[string]attr.Type{
		attrSystem: types.BoolType,
		"user":     types.BoolType,
		attrArchives: types.ListType{ElemType: types.ObjectType{AttrTypes: map[string]attr.Type{
			imageAttrLocation: types.StringType,
			imageAttrArch:     types.StringType,
			imageAttrDigest:   types.StringType,
		}}},
	}
}

func TestContainerdFromObjectNull(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	result, err := limaProvider.ContainerdFromObject(types.ObjectNull(containerdType()))
	if err == nil {
		t.Error("ContainerdFromObject(null) error = nil, want error")
	}

	if result != nil {
		t.Errorf("ContainerdFromObject(null) = %v, want nil", result)
	}
}

func TestContainerdFromObjectValid(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	attrTypes := containerdType()
	archiveTypes := listElemTypes(t, attrTypes, attrArchives)

	result, err := limaProvider.ContainerdFromObject(obj(t, attrTypes, map[string]attr.Value{
		attrSystem: types.BoolValue(true),
		"user":     types.BoolValue(false),
		attrArchives: objectList(t, archiveTypes,
			obj(t, archiveTypes, map[string]attr.Value{
				imageAttrLocation: types.StringValue("https://example.com/containerd.tar.gz"),
				imageAttrArch:     types.StringValue(archAarch64),
				imageAttrDigest:   types.StringValue("sha256:containerd"),
			}),
		),
	}))
	if err != nil {
		t.Fatalf("ContainerdFromObject() error = %v", err)
	}

	if result == nil {
		t.Fatal("ContainerdFromObject(valid) = nil, want populated")
	}

	if result.System == nil || !*result.System {
		t.Errorf("System = %v, want true", result.System)
	}

	if result.User == nil || *result.User {
		t.Errorf("User = %v, want false", result.User)
	}

	if len(result.Archives) != 1 {
		t.Fatalf("Archives = %v, want 1 archive", result.Archives)
	}

	if result.Archives[0].Location != "https://example.com/containerd.tar.gz" {
		t.Errorf("Archives[0].Location = %q", result.Archives[0].Location)
	}
}

func TestContainerdFromObjectInvalidArchive(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	attrTypes := containerdType()
	archiveTypes := listElemTypes(t, attrTypes, attrArchives)

	_, err := limaProvider.ContainerdFromObject(obj(t, attrTypes, map[string]attr.Value{
		attrSystem: types.BoolValue(true),
		attrArchives: objectList(t, archiveTypes,
			obj(t, archiveTypes, map[string]attr.Value{
				imageAttrArch: types.StringValue(archAarch64),
			}),
		),
	}))
	if err == nil {
		t.Fatal("ContainerdFromObject(invalid archive) error = nil, want error")
	}

	if !strings.Contains(err.Error(), "image entries require a location") {
		t.Errorf("error = %q, want substring %q", err.Error(), "image entries require a location")
	}
}

// ── probes ─────────────────────────────────────────────────────────────────────

func probeType() map[string]attr.Type {
	return map[string]attr.Type{
		networkModeMode: types.StringType,
		"description":   types.StringType,
		attrScript:      types.StringType,
		attrFile: types.ObjectType{AttrTypes: map[string]attr.Type{
			attrURL:         types.StringType,
			imageAttrDigest: types.StringType,
		}},
		"hint": types.StringType,
	}
}

func TestProbesFromListValid(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	attrTypes := probeType()
	fileTypes := objectAttrTypes(t, attrTypes, attrFile)
	probeObject := obj(t, attrTypes, map[string]attr.Value{
		networkModeMode: types.StringValue("http"),
		"description":   types.StringValue("ready"),
		attrScript:      types.StringValue("check"),
		attrFile: obj(t, fileTypes, map[string]attr.Value{
			attrURL:         types.StringValue("https://example.com/probe.sh"),
			imageAttrDigest: types.StringValue("sha256:probe"),
		}),
		"hint": types.StringValue("wait"),
	})

	probes, err := limaProvider.ProbesFromList(objectList(t, attrTypes, probeObject))
	if err != nil {
		t.Fatalf("ProbesFromList() error = %v", err)
	}

	if len(probes) != 1 {
		t.Fatalf("ProbesFromList(valid) returned %d probes, want 1", len(probes))
	}

	probe := probes[0]
	if probe.Mode != "http" {
		t.Errorf("Mode = %q, want %q", probe.Mode, "http")
	}

	if probe.Description != "ready" {
		t.Errorf("Description = %q, want %q", probe.Description, "ready")
	}

	if probe.Script == nil || *probe.Script != "check" {
		t.Errorf("Script = %v, want %q", probe.Script, "check")
	}

	if probe.File == nil {
		t.Fatal("File = nil, want populated")
	}

	if probe.File.URL != "https://example.com/probe.sh" {
		t.Errorf("File.URL = %q", probe.File.URL)
	}

	if probe.Hint != "wait" {
		t.Errorf("Hint = %q, want %q", probe.Hint, "wait")
	}
}

func TestProbesFromListNullElement(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	attrTypes := probeType()
	list := objectList(t, attrTypes, types.ObjectNull(attrTypes))

	_, err := limaProvider.ProbesFromList(list)
	if err == nil {
		t.Fatal("ProbesFromList(null element) error = nil, want error")
	}

	if !strings.Contains(err.Error(), "must be objects") {
		t.Errorf("error = %q, want substring %q", err.Error(), "must be objects")
	}
}

func TestProbesFromListNullList(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	probes, err := limaProvider.ProbesFromList(types.ListNull(types.ObjectType{AttrTypes: probeType()}))
	if err != nil {
		t.Fatalf("ProbesFromList() error = %v", err)
	}

	if probes != nil {
		t.Errorf("ProbesFromList(null) = %v, want nil", probes)
	}
}

// ── port_forwards ───────────────────────────────────────────────────────────────

func portForwardType() map[string]attr.Type {
	return map[string]attr.Type{
		"guest_ip_must_be_zero": types.BoolType,
		"guest_ip":              types.StringType,
		"guest_port":            types.Int64Type,
		attrGuestPortRange:      types.ListType{ElemType: types.Int64Type},
		"guest_socket":          types.StringType,
		"host_ip":               types.StringType,
		"host_port":             types.Int64Type,
		attrHostPortRange:       types.ListType{ElemType: types.Int64Type},
		"host_socket":           types.StringType,
		attrProto:               types.StringType,
		"reverse":               types.BoolType,
		"ignore":                types.BoolType,
		"static":                types.BoolType,
	}
}

func TestPortForwardsFromListValid(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	attrTypes := portForwardType()
	forwardObject := obj(t, attrTypes, map[string]attr.Value{
		"guest_ip_must_be_zero": types.BoolValue(true),
		"guest_ip":              types.StringValue("127.0.0.1"),
		"guest_port":            types.Int64Value(8080),
		attrGuestPortRange:      intList(9000, 9010),
		"guest_socket":          types.StringValue("/run/app.sock"),
		"host_ip":               types.StringValue("0.0.0.0"),
		"host_port":             types.Int64Value(80),
		attrHostPortRange:       intList(10000, 10010),
		"host_socket":           types.StringValue("/tmp/app.sock"),
		attrProto:               types.StringValue("tcp"),
		"reverse":               types.BoolValue(true),
		"ignore":                types.BoolValue(true),
		"static":                types.BoolValue(true),
	})

	forwards, err := limaProvider.PortForwardsFromList(objectList(t, attrTypes, forwardObject))
	if err != nil {
		t.Fatalf("PortForwardsFromList() error = %v", err)
	}

	if len(forwards) != 1 {
		t.Fatalf("PortForwardsFromList(valid) returned %d forwards, want 1", len(forwards))
	}

	forward := forwards[0]
	assertForwardGuestSide(t, &forward)
	assertForwardHostSide(t, &forward)
	assertForwardFlags(t, &forward)
}

func assertForwardGuestSide(t *testing.T, forward *domain.PortForwardShape) {
	t.Helper()

	if forward.GuestIPMustBeZero == nil || !*forward.GuestIPMustBeZero {
		t.Errorf("GuestIPMustBeZero = %v, want true", forward.GuestIPMustBeZero)
	}

	if forward.GuestIP != "127.0.0.1" {
		t.Errorf("GuestIP = %q, want %q", forward.GuestIP, "127.0.0.1")
	}

	if forward.GuestPort == nil || *forward.GuestPort != 8080 {
		t.Errorf("GuestPort = %v, want 8080", forward.GuestPort)
	}

	if len(forward.GuestPortRange) != 2 || forward.GuestPortRange[0] != 9000 || forward.GuestPortRange[1] != 9010 {
		t.Errorf("GuestPortRange = %v, want [9000 9010]", forward.GuestPortRange)
	}

	if forward.GuestSocket != "/run/app.sock" {
		t.Errorf("GuestSocket = %q", forward.GuestSocket)
	}
}

func assertForwardHostSide(t *testing.T, forward *domain.PortForwardShape) {
	t.Helper()

	if forward.HostIP != "0.0.0.0" {
		t.Errorf("HostIP = %q, want %q", forward.HostIP, "0.0.0.0")
	}

	if forward.HostPort == nil || *forward.HostPort != 80 {
		t.Errorf("HostPort = %v, want 80", forward.HostPort)
	}

	if len(forward.HostPortRange) != 2 || forward.HostPortRange[0] != 10000 || forward.HostPortRange[1] != 10010 {
		t.Errorf("HostPortRange = %v, want [10000 10010]", forward.HostPortRange)
	}

	if forward.HostSocket != "/tmp/app.sock" {
		t.Errorf("HostSocket = %q", forward.HostSocket)
	}
}

func assertForwardFlags(t *testing.T, forward *domain.PortForwardShape) {
	t.Helper()

	if forward.Proto != "tcp" {
		t.Errorf("Proto = %q, want %q", forward.Proto, "tcp")
	}

	if !forward.Reverse {
		t.Error("Reverse = false, want true")
	}

	if !forward.Ignore {
		t.Error("Ignore = false, want true")
	}

	if !forward.Static {
		t.Error("Static = false, want true")
	}
}

func TestPortForwardsFromListInvalidGuestRange(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	attrTypes := portForwardType()
	forward := obj(t, attrTypes, map[string]attr.Value{
		attrGuestPortRange: intList(9000, 9010, 9020),
	})

	_, err := limaProvider.PortForwardsFromList(objectList(t, attrTypes, forward))
	if err == nil {
		t.Fatal("PortForwardsFromList(3-element guest range) error = nil, want error")
	}

	if !strings.Contains(err.Error(), "exactly 2 elements") {
		t.Errorf("error = %q, want substring %q", err.Error(), "exactly 2 elements")
	}
}

func TestPortForwardsFromListInvalidHostRange(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	attrTypes := portForwardType()
	forward := obj(t, attrTypes, map[string]attr.Value{
		attrHostPortRange: intList(10000),
	})

	_, err := limaProvider.PortForwardsFromList(objectList(t, attrTypes, forward))
	if err == nil {
		t.Fatal("PortForwardsFromList(1-element host range) error = nil, want error")
	}

	if !strings.Contains(err.Error(), "exactly 2 elements") {
		t.Errorf("error = %q, want substring %q", err.Error(), "exactly 2 elements")
	}
}

func TestPortForwardsFromListNullElement(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	attrTypes := portForwardType()
	list := objectList(t, attrTypes, types.ObjectNull(attrTypes))

	_, err := limaProvider.PortForwardsFromList(list)
	if err == nil {
		t.Fatal("PortForwardsFromList(null element) error = nil, want error")
	}

	if !strings.Contains(err.Error(), "must be objects") {
		t.Errorf("error = %q, want substring %q", err.Error(), "must be objects")
	}
}

func TestPortForwardsFromListNullList(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	forwards, err := limaProvider.PortForwardsFromList(types.ListNull(types.ObjectType{AttrTypes: portForwardType()}))
	if err != nil {
		t.Fatalf("PortForwardsFromList() error = %v", err)
	}

	if forwards != nil {
		t.Errorf("PortForwardsFromList(null) = %v, want nil", forwards)
	}
}

// ── copy_to_host ─────────────────────────────────────────────────────────────

func copyToHostType() map[string]attr.Type {
	return map[string]attr.Type{
		"guest":           types.StringType,
		networkModeHost:   types.StringType,
		"skip_if_missing": types.BoolType,
		"delete_on_stop":  types.BoolType,
	}
}

func TestCopyToHostFromListValid(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	attrTypes := copyToHostType()
	copy0 := obj(t, attrTypes, map[string]attr.Value{
		"guest":           types.StringValue("/guest/path"),
		networkModeHost:   types.StringValue("/host/path"),
		"skip_if_missing": types.BoolValue(true),
		"delete_on_stop":  types.BoolValue(true),
	})

	copies, err := limaProvider.CopyToHostFromList(objectList(t, attrTypes, copy0))
	if err != nil {
		t.Fatalf("CopyToHostFromList() error = %v", err)
	}

	if len(copies) != 1 {
		t.Fatalf("CopyToHostFromList(valid) returned %d copies, want 1", len(copies))
	}

	copyEntry := copies[0]
	if copyEntry.Guest != "/guest/path" {
		t.Errorf("Guest = %q, want %q", copyEntry.Guest, "/guest/path")
	}

	if copyEntry.Host != "/host/path" {
		t.Errorf("Host = %q, want %q", copyEntry.Host, "/host/path")
	}

	if !copyEntry.SkipIfMissing {
		t.Error("SkipIfMissing = false, want true")
	}

	if !copyEntry.DeleteOnStop {
		t.Error("DeleteOnStop = false, want true")
	}
}

func TestCopyToHostFromListNullElement(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	attrTypes := copyToHostType()
	list := objectList(t, attrTypes, types.ObjectNull(attrTypes))

	_, err := limaProvider.CopyToHostFromList(list)
	if err == nil {
		t.Fatal("CopyToHostFromList(null element) error = nil, want error")
	}

	if !strings.Contains(err.Error(), "must be objects") {
		t.Errorf("error = %q, want substring %q", err.Error(), "must be objects")
	}
}

func TestCopyToHostFromListNullList(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	copies, err := limaProvider.CopyToHostFromList(types.ListNull(types.ObjectType{AttrTypes: copyToHostType()}))
	if err != nil {
		t.Fatalf("CopyToHostFromList() error = %v", err)
	}

	if copies != nil {
		t.Errorf("CopyToHostFromList(null) = %v, want nil", copies)
	}
}

// ── networks ──────────────────────────────────────────────────────────────────

func networkType() map[string]attr.Type {
	return map[string]attr.Type{
		attrName:         types.StringType,
		"socket":         types.StringType,
		"vz_nat":         types.BoolType,
		"mac_address":    types.StringType,
		networkInterface: types.StringType,
		attrMetric:       types.Int64Type,
	}
}

func TestNetworksFromListValid(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	attrTypes := networkType()
	networkObject := obj(t, attrTypes, map[string]attr.Value{
		attrName:         types.StringValue("net-1"),
		"socket":         types.StringValue("/run/net.sock"),
		"vz_nat":         types.BoolValue(true),
		"mac_address":    types.StringValue("00:00:00:00:00:01"),
		networkInterface: types.StringValue("en0"),
		attrMetric:       types.Int64Value(10),
	})

	networks, err := limaProvider.NetworksFromList(objectList(t, attrTypes, networkObject))
	if err != nil {
		t.Fatalf("NetworksFromList() error = %v", err)
	}

	if len(networks) != 1 {
		t.Fatalf("NetworksFromList(valid) returned %d networks, want 1", len(networks))
	}

	network := networks[0]
	assertNetworkIdentityFields(t, &network)
	assertNetworkConnectionFields(t, &network)
	assertNetworkMetric(t, &network)
}

func assertNetworkIdentityFields(t *testing.T, network *domain.InstanceNetwork) {
	t.Helper()

	if network.Lima != "net-1" {
		t.Errorf("Lima = %q, want %q", network.Lima, "net-1")
	}

	if network.Socket != "/run/net.sock" {
		t.Errorf("Socket = %q", network.Socket)
	}

	if network.VZNAT == nil || !*network.VZNAT {
		t.Errorf("VZNAT = %v, want true", network.VZNAT)
	}
}

func assertNetworkConnectionFields(t *testing.T, network *domain.InstanceNetwork) {
	t.Helper()

	if network.MACAddress != "00:00:00:00:00:01" {
		t.Errorf("MACAddress = %q", network.MACAddress)
	}

	if network.Interface != "en0" {
		t.Errorf("Interface = %q", network.Interface)
	}
}

func assertNetworkMetric(t *testing.T, network *domain.InstanceNetwork) {
	t.Helper()

	if network.Metric == nil || *network.Metric != 10 {
		t.Errorf("Metric = %v, want 10", network.Metric)
	}
}

func TestNetworksFromListInvalidMetric(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	attrTypes := networkType()
	network := obj(t, attrTypes, map[string]attr.Value{
		attrName:   types.StringValue("net-1"),
		attrMetric: types.Int64Value(-1),
	})

	networks, err := limaProvider.NetworksFromList(objectList(t, attrTypes, network))
	if err != nil {
		t.Fatalf("NetworksFromList() error = %v", err)
	}

	if networks[0].Metric != nil {
		t.Errorf("Metric = %v, want nil", networks[0].Metric)
	}
}

func TestNetworksFromListOverflowMetric(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	attrTypes := networkType()
	network := obj(t, attrTypes, map[string]attr.Value{
		attrName:   types.StringValue("net-1"),
		attrMetric: types.Int64Value(1 << 32),
	})

	networks, err := limaProvider.NetworksFromList(objectList(t, attrTypes, network))
	if err != nil {
		t.Fatalf("NetworksFromList() error = %v", err)
	}

	if networks[0].Metric != nil {
		t.Errorf("Metric = %v, want nil", networks[0].Metric)
	}
}

// TestNetworksFromListEmptyName pins that decode no longer requires a name:
// the name/socket exclusivity is enforced at plan time by the instance
// resource's ValidateConfig (TestNetworksExclusivity), so an empty name
// decodes to an empty Lima reference.
func TestNetworksFromListEmptyName(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	attrTypes := networkType()
	network := obj(t, attrTypes, map[string]attr.Value{
		attrName: types.StringValue(""),
	})

	networks, err := limaProvider.NetworksFromList(objectList(t, attrTypes, network))
	if err != nil {
		t.Fatalf("NetworksFromList(empty name) error = %v", err)
	}

	if networks[0].Lima != "" {
		t.Errorf("Lima = %q, want empty", networks[0].Lima)
	}
}

func TestNetworksFromListNullElement(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	attrTypes := networkType()
	list := objectList(t, attrTypes, types.ObjectNull(attrTypes))

	_, err := limaProvider.NetworksFromList(list)
	if err == nil {
		t.Fatal("NetworksFromList(null element) error = nil, want error")
	}

	if !strings.Contains(err.Error(), "must be objects") {
		t.Errorf("error = %q, want substring %q", err.Error(), "must be objects")
	}
}

func TestNetworksFromListNullList(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	networks, err := limaProvider.NetworksFromList(types.ListNull(types.ObjectType{AttrTypes: networkType()}))
	if err != nil {
		t.Fatalf("NetworksFromList() error = %v", err)
	}

	if networks != nil {
		t.Errorf("NetworksFromList(null) = %v, want nil", networks)
	}
}

// ── host_resolver ─────────────────────────────────────────────────────────────

func TestHostResolverFromObjectNull(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	attrTypes := map[string]attr.Type{
		attrEnabled: types.BoolType,
		attrIpv6:    types.BoolType,
		attrHosts:   types.MapType{ElemType: types.StringType},
	}

	result := limaProvider.HostResolverFromObject(types.ObjectNull(attrTypes))
	if result != nil {
		t.Errorf("HostResolverFromObject(null) = %v, want nil", result)
	}
}

func TestHostResolverFromObjectValid(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	attrTypes := map[string]attr.Type{
		attrEnabled: types.BoolType,
		attrIpv6:    types.BoolType,
		attrHosts:   types.MapType{ElemType: types.StringType},
	}

	result := limaProvider.HostResolverFromObject(obj(t, attrTypes, map[string]attr.Value{
		attrEnabled: types.BoolValue(true),
		attrIpv6:    types.BoolValue(true),
		attrHosts:   strMap(map[string]string{"example.com": "192.168.1.10"}),
	}))
	if result == nil {
		t.Fatal("HostResolverFromObject(valid) = nil, want populated")
	}

	if result.Enabled == nil || !*result.Enabled {
		t.Errorf("Enabled = %v, want true", result.Enabled)
	}

	if result.IPv6 == nil || !*result.IPv6 {
		t.Errorf("IPv6 = %v, want true", result.IPv6)
	}

	if result.Hosts == nil || result.Hosts["example.com"] != "192.168.1.10" {
		t.Errorf("Hosts = %v", result.Hosts)
	}
}

// ── network_opts ──────────────────────────────────────────────────────────────

func TestNetworkOptsFromObjectNull(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	attrTypes := map[string]attr.Type{
		attrHostLoopback: types.BoolType,
	}

	result := limaProvider.NetworkOptsFromObject(types.ObjectNull(attrTypes))
	if result != nil {
		t.Errorf("NetworkOptsFromObject(null) = %v, want nil", result)
	}
}

func TestNetworkOptsFromObjectValid(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	attrTypes := map[string]attr.Type{
		attrHostLoopback: types.BoolType,
	}

	result := limaProvider.NetworkOptsFromObject(obj(t, attrTypes, map[string]attr.Value{
		attrHostLoopback: types.BoolValue(true),
	}))
	if result == nil {
		t.Fatal("NetworkOptsFromObject(valid) = nil, want populated")
	}

	if result.HostLoopback == nil || !*result.HostLoopback {
		t.Errorf("HostLoopback = %v, want true", result.HostLoopback)
	}
}

// ── ca_certs ──────────────────────────────────────────────────────────────────

func TestCACertificatesFromObjectNull(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	attrTypes := map[string]attr.Type{
		attrRemoveDefaults: types.BoolType,
		attrFiles:          types.ListType{ElemType: types.StringType},
		attrCerts:          types.ListType{ElemType: types.StringType},
	}

	result := limaProvider.CACertificatesFromObject(types.ObjectNull(attrTypes))
	if result != nil {
		t.Errorf("CACertificatesFromObject(null) = %v, want nil", result)
	}
}

func TestCACertificatesFromObjectValid(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	attrTypes := map[string]attr.Type{
		attrRemoveDefaults: types.BoolType,
		attrFiles:          types.ListType{ElemType: types.StringType},
		attrCerts:          types.ListType{ElemType: types.StringType},
	}

	result := limaProvider.CACertificatesFromObject(obj(t, attrTypes, map[string]attr.Value{
		attrRemoveDefaults: types.BoolValue(true),
		attrFiles:          strList("/tmp/a.pem", "/tmp/b.pem"),
		attrCerts:          strList("cert-1"),
	}))
	if result == nil {
		t.Fatal("CACertificatesFromObject(valid) = nil, want populated")
	}

	if result.RemoveDefaults == nil || !*result.RemoveDefaults {
		t.Errorf("RemoveDefaults = %v, want true", result.RemoveDefaults)
	}

	if len(result.Files) != 2 || result.Files[0] != "/tmp/a.pem" || result.Files[1] != "/tmp/b.pem" {
		t.Errorf("Files = %v, want [/tmp/a.pem /tmp/b.pem]", result.Files)
	}

	if len(result.Certs) != 1 || result.Certs[0] != "cert-1" {
		t.Errorf("Certs = %v, want [cert-1]", result.Certs)
	}
}

// ── user ───────────────────────────────────────────────────────────────────────

func TestUserFromObjectNull(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	attrTypes := map[string]attr.Type{
		attrName:             types.StringType,
		attrComment:          types.StringType,
		attrHome:             types.StringType,
		attrShell:            types.StringType,
		attrUID:              types.Int64Type,
		attrPasswordlessSudo: types.BoolType,
	}

	result := limaProvider.UserFromObject(types.ObjectNull(attrTypes))
	if result != nil {
		t.Errorf("UserFromObject(null) = %v, want nil", result)
	}
}

func TestUserFromObjectValid(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	attrTypes := map[string]attr.Type{
		attrName:             types.StringType,
		attrComment:          types.StringType,
		attrHome:             types.StringType,
		attrShell:            types.StringType,
		attrUID:              types.Int64Type,
		attrPasswordlessSudo: types.BoolType,
	}

	result := limaProvider.UserFromObject(obj(t, attrTypes, map[string]attr.Value{
		attrName:             types.StringValue("lima"),
		attrComment:          types.StringValue("test"),
		attrHome:             types.StringValue("/home/lima"),
		attrShell:            types.StringValue("/bin/zsh"),
		attrUID:              types.Int64Value(1000),
		attrPasswordlessSudo: types.BoolValue(true),
	}))
	if result == nil {
		t.Fatal("UserFromObject(valid) = nil, want populated")
	}

	assertUserStringFields(t, result)
	assertUserUIDAndSudo(t, result)
}

func assertUserStringFields(t *testing.T, result *domain.UserShape) {
	t.Helper()

	if result.Name == nil || *result.Name != "lima" {
		t.Errorf("Name = %v, want %q", result.Name, "lima")
	}

	if result.Comment == nil || *result.Comment != "test" {
		t.Errorf("Comment = %v, want %q", result.Comment, "test")
	}

	if result.Home == nil || *result.Home != "/home/lima" {
		t.Errorf("Home = %v, want %q", result.Home, "/home/lima")
	}

	if result.Shell == nil || *result.Shell != "/bin/zsh" {
		t.Errorf("Shell = %v, want %q", result.Shell, "/bin/zsh")
	}
}

func assertUserUIDAndSudo(t *testing.T, result *domain.UserShape) {
	t.Helper()

	if result.UID == nil || *result.UID != 1000 {
		t.Errorf("UID = %v, want 1000", result.UID)
	}

	if result.PasswordlessSudo == nil || !*result.PasswordlessSudo {
		t.Errorf("PasswordlessSudo = %v, want true", result.PasswordlessSudo)
	}
}

// ── vm_opts ──────────────────────────────────────────────────────────────────

func vmOptsType() map[string]attr.Type {
	return map[string]attr.Type{
		attrQemu: types.ObjectType{AttrTypes: map[string]attr.Type{
			attrMinimumVersion: types.StringType,
			"cpu_type":         types.MapType{ElemType: types.StringType},
		}},
		"vz": types.ObjectType{AttrTypes: map[string]attr.Type{
			"disk_image_format": types.StringType,
			"rosetta": types.ObjectType{AttrTypes: map[string]attr.Type{
				attrEnabled: types.BoolType,
				"binfmt":    types.BoolType,
			}},
		}},
	}
}

func TestVMOptsFromObjectNull(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	result := limaProvider.VMOptsFromObject(types.ObjectNull(vmOptsType()))
	if result != nil {
		t.Errorf("VMOptsFromObject(null) = %v, want nil", result)
	}
}

func TestVMOptsFromObjectValid(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	attrTypes := vmOptsType()
	qemuTypes := objectAttrTypes(t, attrTypes, attrQemu)
	vzTypes := objectAttrTypes(t, attrTypes, "vz")
	rosettaTypes := objectAttrTypes(t, vzTypes, "rosetta")

	result := limaProvider.VMOptsFromObject(obj(t, attrTypes, map[string]attr.Value{
		attrQemu: obj(t, qemuTypes, map[string]attr.Value{
			attrMinimumVersion: types.StringValue("6.0"),
			"cpu_type":         strMap(map[string]string{archAarch64: "Neoverse-N1", "x86_64": networkModeHost}),
		}),
		"vz": obj(t, vzTypes, map[string]attr.Value{
			"disk_image_format": types.StringValue(diskFormatRaw),
			"rosetta": obj(t, rosettaTypes, map[string]attr.Value{
				attrEnabled: types.BoolValue(true),
				"binfmt":    types.BoolValue(false),
			}),
		}),
	}))
	if result == nil {
		t.Fatal("VMOptsFromObject(valid) = nil, want populated")
	}

	assertVMOptsQEMU(t, result)
	assertVMOptsVZ(t, result)
}

func assertVMOptsQEMU(t *testing.T, result *domain.VMOptsShape) {
	t.Helper()

	if result.QEMU == nil {
		t.Fatal("QEMU = nil, want populated")
	}

	if result.QEMU.MinimumVersion == nil || *result.QEMU.MinimumVersion != "6.0" {
		t.Errorf("QEMU.MinimumVersion = %v, want %q", result.QEMU.MinimumVersion, "6.0")
	}

	if result.QEMU.CPUType == nil ||
		result.QEMU.CPUType[archAarch64] != "Neoverse-N1" ||
		result.QEMU.CPUType["x86_64"] != networkModeHost {
		t.Errorf("QEMU.CPUType = %v", result.QEMU.CPUType)
	}
}

func assertVMOptsVZ(t *testing.T, result *domain.VMOptsShape) {
	t.Helper()

	if result.VZ == nil {
		t.Fatal("VZ = nil, want populated")
	}

	if result.VZ.DiskImageFormat == nil || *result.VZ.DiskImageFormat != diskFormatRaw {
		t.Errorf("VZ.DiskImageFormat = %v, want %q", result.VZ.DiskImageFormat, diskFormatRaw)
	}

	if result.VZ.Rosetta == nil {
		t.Fatal("VZ.Rosetta = nil, want populated")
	}

	if result.VZ.Rosetta.Enabled == nil || !*result.VZ.Rosetta.Enabled {
		t.Errorf("VZ.Rosetta.Enabled = %v, want true", result.VZ.Rosetta.Enabled)
	}

	if result.VZ.Rosetta.BinFmt == nil || *result.VZ.Rosetta.BinFmt {
		t.Errorf("VZ.Rosetta.BinFmt = %v, want false", result.VZ.Rosetta.BinFmt)
	}
}

func TestVMOptsFromObjectEmpty(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	result := limaProvider.VMOptsFromObject(obj(t, vmOptsType(), nil))
	if result != nil {
		t.Errorf("VMOptsFromObject(empty) = %v, want nil", result)
	}
}

func TestVMOptsFromObjectQemuOnly(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	attrTypes := vmOptsType()
	qemuTypes := objectAttrTypes(t, attrTypes, attrQemu)

	result := limaProvider.VMOptsFromObject(obj(t, attrTypes, map[string]attr.Value{
		attrQemu: obj(t, qemuTypes, map[string]attr.Value{
			attrMinimumVersion: types.StringValue("6.2"),
		}),
	}))
	if result == nil {
		t.Fatal("VMOptsFromObject(qemu only) = nil, want populated")
	}

	if result.QEMU == nil {
		t.Fatal("QEMU = nil, want populated")
	}

	if result.VZ != nil {
		t.Errorf("VZ = %v, want nil", result.VZ)
	}
}

// ── os_opts ──────────────────────────────────────────────────────────────────

func osOptsType() map[string]attr.Type {
	return map[string]attr.Type{
		attrDarwin: types.ObjectType{AttrTypes: map[string]attr.Type{
			attrSuppressFirstLoginSetup:        types.BoolType,
			"suppress_first_login_setup_plist": types.StringType,
		}},
		attrWindows: types.ObjectType{AttrTypes: map[string]attr.Type{
			attrVirtioWin: types.ListType{ElemType: types.ObjectType{AttrTypes: map[string]attr.Type{
				imageAttrLocation: types.StringType,
				imageAttrArch:     types.StringType,
				imageAttrDigest:   types.StringType,
			}}},
		}},
	}
}

func TestOsOptsFromObjectNull(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	result, err := limaProvider.OsOptsFromObject(types.ObjectNull(osOptsType()))
	if err == nil {
		t.Error("OsOptsFromObject(null) error = nil, want error")
	}

	if result != nil {
		t.Errorf("OsOptsFromObject(null) = %v, want nil", result)
	}
}

func TestOsOptsFromObjectValid(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	attrTypes := osOptsType()
	darwinTypes := objectAttrTypes(t, attrTypes, attrDarwin)
	windowsTypes := objectAttrTypes(t, attrTypes, attrWindows)
	virtioTypes := listElemTypes(t, windowsTypes, attrVirtioWin)

	result, err := limaProvider.OsOptsFromObject(obj(t, attrTypes, map[string]attr.Value{
		attrDarwin: obj(t, darwinTypes, map[string]attr.Value{
			attrSuppressFirstLoginSetup:        types.BoolValue(true),
			"suppress_first_login_setup_plist": types.StringValue("/Library/ManagedInstall.plist"),
		}),
		attrWindows: obj(t, windowsTypes, map[string]attr.Value{
			attrVirtioWin: objectList(t, virtioTypes,
				obj(t, virtioTypes, map[string]attr.Value{
					imageAttrLocation: types.StringValue("https://example.com/virtio.iso"),
					imageAttrArch:     types.StringValue("x86_64"),
					imageAttrDigest:   types.StringValue("sha256:vw"),
				}),
			),
		}),
	}))
	if err != nil {
		t.Fatalf("OsOptsFromObject() error = %v", err)
	}

	if result == nil {
		t.Fatal("OsOptsFromObject(valid) = nil, want populated")
	}

	assertOsOptsDarwin(t, result)
	assertOsOptsWindows(t, result)
}

func assertOsOptsDarwin(t *testing.T, result *domain.OsOptsShape) {
	t.Helper()

	if result.Darwin == nil {
		t.Fatal("Darwin = nil, want populated")
	}

	if result.Darwin.SuppressFirstLoginSetup == nil || !*result.Darwin.SuppressFirstLoginSetup {
		t.Errorf("Darwin.SuppressFirstLoginSetup = %v, want true", result.Darwin.SuppressFirstLoginSetup)
	}

	if result.Darwin.SuppressFirstLoginSetupPlist == nil ||
		*result.Darwin.SuppressFirstLoginSetupPlist != "/Library/ManagedInstall.plist" {
		t.Errorf("Darwin.SuppressFirstLoginSetupPlist = %v", result.Darwin.SuppressFirstLoginSetupPlist)
	}
}

func assertOsOptsWindows(t *testing.T, result *domain.OsOptsShape) {
	t.Helper()

	if result.Windows == nil {
		t.Fatal("Windows = nil, want populated")
	}

	if len(result.Windows.VirtioWin) != 1 {
		t.Fatalf("Windows.VirtioWin = %v, want 1 image", result.Windows.VirtioWin)
	}

	if result.Windows.VirtioWin[0].Location != "https://example.com/virtio.iso" {
		t.Errorf("Windows.VirtioWin[0].Location = %q", result.Windows.VirtioWin[0].Location)
	}
}

func TestOsOptsFromObjectEmpty(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	result, err := limaProvider.OsOptsFromObject(obj(t, osOptsType(), nil))
	if err != nil {
		t.Fatalf("OsOptsFromObject() error = %v", err)
	}

	if result == nil {
		t.Fatal("OsOptsFromObject(empty) = nil, want empty shape (caller normalizes)")
	}

	if result.Darwin != nil || result.Windows != nil {
		t.Errorf("OsOptsFromObject(empty) = %+v, want Darwin/Windows nil", result)
	}
}

func TestOsOptsFromObjectInvalidVirtioWin(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	attrTypes := osOptsType()
	windowsTypes := objectAttrTypes(t, attrTypes, attrWindows)
	virtioTypes := listElemTypes(t, windowsTypes, attrVirtioWin)

	_, err := limaProvider.OsOptsFromObject(obj(t, attrTypes, map[string]attr.Value{
		attrWindows: obj(t, windowsTypes, map[string]attr.Value{
			attrVirtioWin: objectList(t, virtioTypes,
				obj(t, virtioTypes, map[string]attr.Value{
					imageAttrArch: types.StringValue("x86_64"),
				}),
			),
		}),
	}))
	if err == nil {
		t.Fatal("OsOptsFromObject(invalid virtio_win) error = nil, want error")
	}

	if !strings.Contains(err.Error(), "image entries require a location") {
		t.Errorf("error = %q, want substring %q", err.Error(), "image entries require a location")
	}
}

// ── ssh ──────────────────────────────────────────────────────────────────────

func TestSSHFromObjectNull(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	attrTypes := map[string]attr.Type{
		attrLocalPort:         types.Int64Type,
		attrLoadDotSSHPubKeys: types.BoolType,
		attrForwardAgent:      types.BoolType,
		attrForwardX11:        types.BoolType,
		attrForwardX11Trusted: types.BoolType,
		attrOverVsock:         types.BoolType,
	}

	result := limaProvider.SSHFromObject(types.ObjectNull(attrTypes))
	if result != nil {
		t.Errorf("SSHFromObject(null) = %v, want nil", result)
	}
}

func TestSSHFromObjectValid(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	attrTypes := map[string]attr.Type{
		attrLocalPort:         types.Int64Type,
		attrLoadDotSSHPubKeys: types.BoolType,
		attrForwardAgent:      types.BoolType,
		attrForwardX11:        types.BoolType,
		attrForwardX11Trusted: types.BoolType,
		attrOverVsock:         types.BoolType,
	}

	result := limaProvider.SSHFromObject(obj(t, attrTypes, map[string]attr.Value{
		attrLocalPort:         types.Int64Value(2222),
		attrLoadDotSSHPubKeys: types.BoolValue(true),
		attrForwardAgent:      types.BoolValue(true),
		attrForwardX11:        types.BoolValue(true),
		attrForwardX11Trusted: types.BoolValue(true),
		attrOverVsock:         types.BoolValue(true),
	}))
	if result == nil {
		t.Fatal("SSHFromObject(valid) = nil, want populated")
	}

	assertSSHLocalPortAndKeys(t, result)
	assertSSHForwarding(t, result)
}

func assertSSHLocalPortAndKeys(t *testing.T, result *domain.SSHShape) {
	t.Helper()

	if result.LocalPort == nil || *result.LocalPort != 2222 {
		t.Errorf("LocalPort = %v, want 2222", result.LocalPort)
	}

	if result.LoadDotSSHPubKeys == nil || !*result.LoadDotSSHPubKeys {
		t.Errorf("LoadDotSSHPubKeys = %v, want true", result.LoadDotSSHPubKeys)
	}
}

func assertSSHForwarding(t *testing.T, result *domain.SSHShape) {
	t.Helper()

	if result.ForwardAgent == nil || !*result.ForwardAgent {
		t.Errorf("ForwardAgent = %v, want true", result.ForwardAgent)
	}

	if result.ForwardX11 == nil || !*result.ForwardX11 {
		t.Errorf("ForwardX11 = %v, want true", result.ForwardX11)
	}

	if result.ForwardX11Trusted == nil || !*result.ForwardX11Trusted {
		t.Errorf("ForwardX11Trusted = %v, want true", result.ForwardX11Trusted)
	}

	if result.OverVsock == nil || !*result.OverVsock {
		t.Errorf("OverVsock = %v, want true", result.OverVsock)
	}
}

// ── stringMapFromMap edge cases via host_resolver ─────────────────────────────

func TestHostResolverFromObjectEmptyHostsMap(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	attrTypes := map[string]attr.Type{
		attrEnabled: types.BoolType,
		attrIpv6:    types.BoolType,
		attrHosts:   types.MapType{ElemType: types.StringType},
	}

	result := limaProvider.HostResolverFromObject(obj(t, attrTypes, map[string]attr.Value{
		attrHosts: strMap(map[string]string{}),
	}))
	if result == nil {
		t.Fatal("HostResolverFromObject(empty hosts) = nil, want populated")
	}

	if result.Hosts != nil {
		t.Errorf("Hosts = %v, want nil", result.Hosts)
	}
}

// ── FileImageSliceFromList edge cases ──────────────────────────────────────────

func TestContainerdFromObjectNullArchives(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	attrTypes := containerdType()

	result, err := limaProvider.ContainerdFromObject(obj(t, attrTypes, map[string]attr.Value{
		attrSystem: types.BoolValue(true),
	}))
	if err != nil {
		t.Fatalf("ContainerdFromObject() error = %v", err)
	}

	if len(result.Archives) != 0 {
		t.Errorf("Archives = %v, want empty", result.Archives)
	}
}

func TestContainerdFromObjectNullArchiveElement(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	attrTypes := containerdType()
	archiveTypes := listElemTypes(t, attrTypes, attrArchives)

	_, err := limaProvider.ContainerdFromObject(obj(t, attrTypes, map[string]attr.Value{
		attrSystem: types.BoolValue(true),
		attrArchives: objectList(t, archiveTypes,
			types.ObjectNull(archiveTypes),
		),
	}))
	if err == nil {
		t.Fatal("ContainerdFromObject(null archive element) error = nil, want error")
	}

	if !strings.Contains(err.Error(), "must be objects") {
		t.Errorf("error = %q, want substring %q", err.Error(), "must be objects")
	}
}

// ── InstanceConfigFromModel error propagation ──────────────────────────────────

func TestInstanceConfigFromModelWrapsAdditionalDiskError(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	var model limaProvider.InstanceModel

	attrTypes := additionalDiskType()
	model.Name = types.StringValue("inst-1")
	model.AdditionalDisks = objectList(t, attrTypes,
		obj(t, attrTypes, map[string]attr.Value{
			attrName: types.StringValue(""),
		}),
	)

	_, err := limaProvider.InstanceConfigFromModel(model)
	if err == nil {
		t.Fatal("InstanceConfigFromModel(bad additional_disks) error = nil, want error")
	}

	if !strings.Contains(err.Error(), "invalid additional_disks") {
		t.Errorf("error = %q, want substring %q", err.Error(), "invalid additional_disks")
	}
}

func TestInstanceConfigFromModelWrapsMountError(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	var model limaProvider.InstanceModel

	attrTypes := mountType()
	model.Name = types.StringValue("inst-1")
	model.Mounts = objectList(t, attrTypes,
		obj(t, attrTypes, map[string]attr.Value{
			imageAttrLocation: types.StringValue(""),
		}),
	)

	_, err := limaProvider.InstanceConfigFromModel(model)
	if err == nil {
		t.Fatal("InstanceConfigFromModel(bad mounts) error = nil, want error")
	}

	if !strings.Contains(err.Error(), "invalid mounts") {
		t.Errorf("error = %q, want substring %q", err.Error(), "invalid mounts")
	}
}

func TestInstanceConfigFromModelWrapsFirmwareError(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	var model limaProvider.InstanceModel

	attrTypes := firmwareType()
	imageTypes := listElemTypes(t, attrTypes, attrImages)
	model.Name = types.StringValue("inst-1")
	model.Firmware = obj(t, attrTypes, map[string]attr.Value{
		attrImages: objectList(t, imageTypes,
			obj(t, imageTypes, map[string]attr.Value{
				imageAttrLocation: types.StringValue(""),
			}),
		),
	})

	_, err := limaProvider.InstanceConfigFromModel(model)
	if err == nil {
		t.Fatal("InstanceConfigFromModel(bad firmware) error = nil, want error")
	}

	if !strings.Contains(err.Error(), "invalid firmware") {
		t.Errorf("error = %q, want substring %q", err.Error(), "invalid firmware")
	}
}

func TestInstanceConfigFromModelWrapsProvisionError(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	var model limaProvider.InstanceModel

	attrTypes := provisionType()
	model.Name = types.StringValue("inst-1")
	model.Provision = objectList(t, attrTypes, types.ObjectNull(attrTypes))

	_, err := limaProvider.InstanceConfigFromModel(model)
	if err == nil {
		t.Fatal("InstanceConfigFromModel(bad provision) error = nil, want error")
	}

	if !strings.Contains(err.Error(), "invalid provision") {
		t.Errorf("error = %q, want substring %q", err.Error(), "invalid provision")
	}
}

func TestInstanceConfigFromModelWrapsContainerdError(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	var model limaProvider.InstanceModel

	attrTypes := containerdType()
	archiveTypes := listElemTypes(t, attrTypes, attrArchives)
	model.Name = types.StringValue("inst-1")
	model.Containerd = obj(t, attrTypes, map[string]attr.Value{
		attrArchives: objectList(t, archiveTypes,
			obj(t, archiveTypes, map[string]attr.Value{
				imageAttrLocation: types.StringValue(""),
			}),
		),
	})

	_, err := limaProvider.InstanceConfigFromModel(model)
	if err == nil {
		t.Fatal("InstanceConfigFromModel(bad containerd) error = nil, want error")
	}

	if !strings.Contains(err.Error(), "invalid containerd") {
		t.Errorf("error = %q, want substring %q", err.Error(), "invalid containerd")
	}
}

func TestInstanceConfigFromModelWrapsProbesError(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	var model limaProvider.InstanceModel

	attrTypes := probeType()
	model.Name = types.StringValue("inst-1")
	model.Probes = objectList(t, attrTypes, types.ObjectNull(attrTypes))

	_, err := limaProvider.InstanceConfigFromModel(model)
	if err == nil {
		t.Fatal("InstanceConfigFromModel(bad probes) error = nil, want error")
	}

	if !strings.Contains(err.Error(), "invalid probes") {
		t.Errorf("error = %q, want substring %q", err.Error(), "invalid probes")
	}
}

func TestInstanceConfigFromModelWrapsPortForwardsError(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	var model limaProvider.InstanceModel

	attrTypes := portForwardType()
	model.Name = types.StringValue("inst-1")
	model.PortForwards = objectList(t, attrTypes, types.ObjectNull(attrTypes))

	_, err := limaProvider.InstanceConfigFromModel(model)
	if err == nil {
		t.Fatal("InstanceConfigFromModel(bad port_forwards) error = nil, want error")
	}

	if !strings.Contains(err.Error(), "invalid port_forwards") {
		t.Errorf("error = %q, want substring %q", err.Error(), "invalid port_forwards")
	}
}

func TestInstanceConfigFromModelWrapsCopyToHostError(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	var model limaProvider.InstanceModel

	attrTypes := copyToHostType()
	model.Name = types.StringValue("inst-1")
	model.CopyToHost = objectList(t, attrTypes, types.ObjectNull(attrTypes))

	_, err := limaProvider.InstanceConfigFromModel(model)
	if err == nil {
		t.Fatal("InstanceConfigFromModel(bad copy_to_host) error = nil, want error")
	}

	if !strings.Contains(err.Error(), "invalid copy_to_host") {
		t.Errorf("error = %q, want substring %q", err.Error(), "invalid copy_to_host")
	}
}

func TestInstanceConfigFromModelWrapsNetworksError(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	var model limaProvider.InstanceModel

	attrTypes := networkType()
	model.Name = types.StringValue("inst-1")
	model.Networks = objectList(t, attrTypes, types.ObjectNull(attrTypes))

	_, err := limaProvider.InstanceConfigFromModel(model)
	if err == nil {
		t.Fatal("InstanceConfigFromModel(bad networks) error = nil, want error")
	}

	if !strings.Contains(err.Error(), "invalid networks") {
		t.Errorf("error = %q, want substring %q", err.Error(), "invalid networks")
	}
}

func TestInstanceConfigFromModelWrapsOsOptsError(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	var model limaProvider.InstanceModel

	attrTypes := osOptsType()
	windowsTypes := objectAttrTypes(t, attrTypes, attrWindows)
	virtioTypes := listElemTypes(t, windowsTypes, attrVirtioWin)
	model.Name = types.StringValue("inst-1")
	model.OsOpts = obj(t, attrTypes, map[string]attr.Value{
		attrWindows: obj(t, windowsTypes, map[string]attr.Value{
			attrVirtioWin: objectList(t, virtioTypes,
				obj(t, virtioTypes, map[string]attr.Value{
					imageAttrLocation: types.StringValue(""),
				}),
			),
		}),
	})

	_, err := limaProvider.InstanceConfigFromModel(model)
	if err == nil {
		t.Fatal("InstanceConfigFromModel(bad os_opts) error = nil, want error")
	}

	if !strings.Contains(err.Error(), "invalid os_opts") {
		t.Errorf("error = %q, want substring %q", err.Error(), "invalid os_opts")
	}
}

func TestInstanceConfigFromModelAssignsFirmware(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	var model limaProvider.InstanceModel

	attrTypes := firmwareType()
	model.Name = types.StringValue("inst-1")
	model.Config = types.StringValue("cpus: 2")
	model.Firmware = obj(t, attrTypes, map[string]attr.Value{
		attrLegacyBios: types.BoolValue(true),
	})

	cfg, err := limaProvider.InstanceConfigFromModel(model)
	if err != nil {
		t.Fatalf("InstanceConfigFromModel() error = %v", err)
	}

	if cfg.Firmware == nil {
		t.Fatal("cfg.Firmware = nil, want non-nil")
	}

	if cfg.Firmware.LegacyBIOS == nil || !*cfg.Firmware.LegacyBIOS {
		t.Errorf("LegacyBIOS = %v, want true", cfg.Firmware.LegacyBIOS)
	}
}

func TestInstanceConfigFromModelAssignsContainerd(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	var model limaProvider.InstanceModel

	attrTypes := containerdType()
	model.Name = types.StringValue("inst-1")
	model.Config = types.StringValue("cpus: 2")
	model.Containerd = obj(t, attrTypes, map[string]attr.Value{
		attrSystem: types.BoolValue(true),
	})

	cfg, err := limaProvider.InstanceConfigFromModel(model)
	if err != nil {
		t.Fatalf("InstanceConfigFromModel() error = %v", err)
	}

	if cfg.Containerd == nil {
		t.Fatal("cfg.Containerd = nil, want non-nil")
	}

	if cfg.Containerd.System == nil || !*cfg.Containerd.System {
		t.Errorf("System = %v, want true", cfg.Containerd.System)
	}
}

func TestInstanceConfigFromModelAssignsOsOpts(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	var model limaProvider.InstanceModel

	attrTypes := osOptsType()
	darwinTypes := objectAttrTypes(t, attrTypes, attrDarwin)
	model.Name = types.StringValue("inst-1")
	model.Config = types.StringValue("cpus: 2")
	model.OsOpts = obj(t, attrTypes, map[string]attr.Value{
		attrDarwin: obj(t, darwinTypes, map[string]attr.Value{
			attrSuppressFirstLoginSetup: types.BoolValue(true),
		}),
	})

	cfg, err := limaProvider.InstanceConfigFromModel(model)
	if err != nil {
		t.Fatalf("InstanceConfigFromModel() error = %v", err)
	}

	if cfg.OsOpts == nil {
		t.Fatal("cfg.OsOpts = nil, want non-nil")
	}

	if cfg.OsOpts.Darwin == nil {
		t.Fatal("cfg.OsOpts.Darwin = nil, want non-nil")
	}

	if cfg.OsOpts.Darwin.SuppressFirstLoginSetup == nil || !*cfg.OsOpts.Darwin.SuppressFirstLoginSetup {
		t.Errorf("SuppressFirstLoginSetup = %v, want true", cfg.OsOpts.Darwin.SuppressFirstLoginSetup)
	}
}

// ── InstanceConfigFromModel valid full model ──────────────────────────────────

func fullModelFixture() limaProvider.InstanceModel {
	var model limaProvider.InstanceModel

	model.Name = types.StringValue("inst-1")
	model.Config = types.StringValue("cpus: 2")
	model.CPUs = types.Int64Value(8)
	model.Memory = types.StringValue("16GiB")
	model.Disk = types.StringValue("100GiB")
	model.VMType = types.StringValue("vz")
	model.MountType = types.StringValue("9p")
	model.Arch = types.StringValue(archAarch64)
	model.Timezone = types.StringValue("America/Sao_Paulo")
	model.MinimumLimaVersion = types.StringValue("2.0")
	model.OS = types.StringValue("Linux")
	model.MountInotify = types.BoolValue(true)
	model.UpgradePackages = types.BoolValue(true)
	model.GuestInstallPrefix = types.StringValue("/home/lima")
	model.PropagateProxyEnv = types.BoolValue(true)
	model.TPM = types.BoolValue(true)
	model.NestedVirtualization = types.BoolValue(true)
	model.Plain = types.BoolValue(true)
	model.Message = types.StringValue("raw message")
	model.DNS = strList("1.1.1.1", "8.8.8.8")
	model.BlockDevices = strList("sda")
	model.MountTypesUnsupported = strList(attrSshfs)
	model.Env = strMap(map[string]string{testEnvKey: testEnvValue})
	model.Param = strMap(map[string]string{"key": "value"})
	model.Protected = types.BoolValue(true)
	model.Autostart = types.BoolValue(true)
	model.AutostartCondition = types.StringValue(autostartConditionBoot)
	model.AutostartKeepAlive = types.BoolValue(false)

	return model
}

func TestInstanceConfigFromModelFullModel(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	cfg, err := limaProvider.InstanceConfigFromModel(fullModelFixture())
	if err != nil {
		t.Fatalf("InstanceConfigFromModel() error = %v", err)
	}

	assertFullModelChecks(t, cfg)
}

func assertFullModelChecks(t *testing.T, cfg *domain.InstanceConfig) {
	t.Helper()

	assertFullModelDetailChecks(t, cfg)
	assertFullModelBoolChecks(t, cfg)
	assertFullModelListParamChecks(t, cfg)
}

func assertFullModelDetailChecks(t *testing.T, cfg *domain.InstanceConfig) {
	t.Helper()

	checks := map[string]bool{
		"Template":      cfg.Template == "",
		"Config":        cfg.Config == "cpus: 2",
		"CPUs":          cfg.CPUs == 8,
		"Memory":        cfg.Memory == "16GiB",
		"Disk":          cfg.Disk == "100GiB",
		"VMType":        string(cfg.VMType) == "vz",
		"MountType":     string(cfg.MountType) == "9p",
		"Arch":          string(cfg.Arch) == archAarch64,
		"TimeZone":      cfg.TimeZone == "America/Sao_Paulo",
		"MinLimaVer":    cfg.MinimumLimaVersion == "2.0",
		"OS":            cfg.OS == "Linux",
		"GuestInstall":  cfg.GuestInstallPrefix == "/home/lima",
		"Message":       cfg.Message == "raw message",
		"Protected":     cfg.Protected,
		"Autostart":     cfg.Autostart,
		"AutostartCond": cfg.AutostartCondition == autostartConditionBoot,
	}

	assertFullModelChecksLoop(t, checks)
}

func assertFullModelBoolChecks(t *testing.T, cfg *domain.InstanceConfig) {
	t.Helper()

	checks := map[string]bool{
		"MountInotify": cfg.MountInotify != nil && *cfg.MountInotify,
		"UpgradePkgs":  cfg.UpgradePackages != nil && *cfg.UpgradePackages,
		"ProxyEnv":     cfg.PropagateProxyEnv != nil && *cfg.PropagateProxyEnv,
		"TPM":          cfg.TPM != nil && *cfg.TPM,
		"NestedVirt":   cfg.NestedVirtualization != nil && *cfg.NestedVirtualization,
		"Plain":        cfg.Plain != nil && *cfg.Plain,
		"AutostartKA":  cfg.AutostartKeepAlive != nil && !*cfg.AutostartKeepAlive,
	}

	assertFullModelChecksLoop(t, checks)
}

func assertFullModelListParamChecks(t *testing.T, cfg *domain.InstanceConfig) {
	t.Helper()

	checks := map[string]bool{
		"DNS":         len(cfg.DNS) == 2 && cfg.DNS[0] == "1.1.1.1" && cfg.DNS[1] == "8.8.8.8",
		"BlockDevs":   len(cfg.BlockDevices) == 1 && cfg.BlockDevices[0] == "sda",
		"MtSupported": len(cfg.MountTypesUnsupported) == 1 && cfg.MountTypesUnsupported[0] == attrSshfs,
		"Env":         cfg.Env != nil && cfg.Env[testEnvKey] == testEnvValue,
		"Param":       cfg.Param != nil && cfg.Param["key"] == "value",
	}

	assertFullModelChecksLoop(t, checks)
}

func assertFullModelChecksLoop(t *testing.T, checks map[string]bool) {
	t.Helper()

	for name, ok := range checks {
		if !ok {
			t.Errorf("%s check failed", name)
		}
	}
}

func TestInstanceConfigFromModelStringMapInvalidElement(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	var model limaProvider.InstanceModel

	model.Name = types.StringValue("inst-1")
	model.Config = types.StringValue("cpus: 2")
	// Non-string map element: the decode must silently drop the whole map.
	model.Env = types.MapValueMust(types.Int64Type, map[string]attr.Value{
		"bad": types.Int64Value(1),
	})

	cfg, err := limaProvider.InstanceConfigFromModel(model)
	if err != nil {
		t.Fatalf("InstanceConfigFromModel() error = %v", err)
	}

	if cfg.Env != nil {
		t.Errorf("Env = %v, want nil", cfg.Env)
	}
}

func TestInstanceConfigFromModelDNSInvalidElement(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	var model limaProvider.InstanceModel

	model.Name = types.StringValue("inst-1")
	model.Config = types.StringValue("cpus: 2")
	// Non-string list element: the decode must silently drop the list.
	model.DNS = types.ListValueMust(types.Int64Type, []attr.Value{types.Int64Value(1)})

	cfg, err := limaProvider.InstanceConfigFromModel(model)
	if err != nil {
		t.Fatalf("InstanceConfigFromModel() error = %v", err)
	}

	if cfg.DNS != nil {
		t.Errorf("DNS = %v, want nil", cfg.DNS)
	}
}

func TestInstanceConfigFromModelUnknownProtectedAndAutostart(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	var model limaProvider.InstanceModel

	model.Name = types.StringValue("inst-1")
	model.Config = types.StringValue("cpus: 2")
	model.Protected = types.BoolUnknown()
	model.Autostart = types.BoolUnknown()

	cfg, err := limaProvider.InstanceConfigFromModel(model)
	if err != nil {
		t.Fatalf("InstanceConfigFromModel() error = %v", err)
	}

	if cfg.Protected {
		t.Error("Protected = true, want false for unknown plan values")
	}

	if cfg.Autostart {
		t.Error("Autostart = true, want false for unknown plan values")
	}
}

// ── missing-key / wrong-type / invalid-element branches of attr getters ──────

func TestUserFromObjectPartialSchemaOmitsUidAndSudo(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	// Declare only `name`: uid, passwordless_sudo and every other key are absent.
	attrTypes := map[string]attr.Type{
		attrName: types.StringType,
	}

	result := limaProvider.UserFromObject(obj(t, attrTypes, map[string]attr.Value{
		attrName: types.StringValue("lima"),
	}))

	if result == nil {
		t.Fatal("UserFromObject(partial) = nil, want populated")
	}

	if result.Name == nil || *result.Name != "lima" {
		t.Errorf("Name = %v, want %q", result.Name, "lima")
	}

	if result.UID != nil {
		t.Errorf("UID = %v, want nil (absent)", result.UID)
	}

	if result.PasswordlessSudo != nil {
		t.Errorf("PasswordlessSudo = %v, want nil (absent)", result.PasswordlessSudo)
	}
}

func TestUserFromObjectWrongTypeUID(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	// Declare `uid` as StringType: the decoder must treat it as not set.
	attrTypes := map[string]attr.Type{
		attrUID: types.StringType,
	}

	result := limaProvider.UserFromObject(obj(t, attrTypes, map[string]attr.Value{
		attrUID: types.StringValue("not-a-number"),
	}))

	if result == nil {
		t.Fatal("UserFromObject(wrong uid type) = nil, want populated")
	}

	if result.UID != nil {
		t.Errorf("UID = %v, want nil (wrong type)", result.UID)
	}
}

func TestSSHFromObjectPartialSchemaOmitsLocalPort(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	// Declare only forward_agent: local_port is absent.
	attrTypes := map[string]attr.Type{
		attrForwardAgent: types.BoolType,
	}

	result := limaProvider.SSHFromObject(obj(t, attrTypes, map[string]attr.Value{
		attrForwardAgent: types.BoolValue(true),
	}))

	if result == nil {
		t.Fatal("SSHFromObject(partial) = nil, want populated")
	}

	if result.LocalPort != nil {
		t.Errorf("LocalPort = %v, want nil (absent)", result.LocalPort)
	}

	if result.ForwardAgent == nil || !*result.ForwardAgent {
		t.Errorf("ForwardAgent = %v, want true", result.ForwardAgent)
	}
}

func TestPortForwardsFromListPartialSchemaOmitsRanges(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	// Declare only proto: guest_port_range/host_port_range are absent.
	attrTypes := map[string]attr.Type{
		attrProto: types.StringType,
	}

	forwards, err := limaProvider.PortForwardsFromList(objectList(t, attrTypes,
		obj(t, attrTypes, map[string]attr.Value{
			attrProto: types.StringValue("tcp"),
		}),
	))
	if err != nil {
		t.Fatalf("PortForwardsFromList(partial) error = %v", err)
	}

	if len(forwards) != 1 {
		t.Fatalf("PortForwardsFromList(partial) returned %d forwards, want 1", len(forwards))
	}

	if forwards[0].GuestPortRange != nil {
		t.Errorf("GuestPortRange = %v, want nil (absent)", forwards[0].GuestPortRange)
	}

	if forwards[0].HostPortRange != nil {
		t.Errorf("HostPortRange = %v, want nil (absent)", forwards[0].HostPortRange)
	}
}

func TestPortForwardsFromListNullIntElement(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	// A null Int64 element makes the whole range drop out.
	attrTypes := map[string]attr.Type{
		attrProto:          types.StringType,
		attrGuestPortRange: types.ListType{ElemType: types.Int64Type},
	}

	forwards, err := limaProvider.PortForwardsFromList(objectList(t, attrTypes,
		obj(t, attrTypes, map[string]attr.Value{
			attrProto:          types.StringValue("tcp"),
			attrGuestPortRange: types.ListValueMust(types.Int64Type, []attr.Value{types.Int64Null(), types.Int64Value(8080)}),
		}),
	))
	if err != nil {
		t.Fatalf("PortForwardsFromList(null int element) error = %v", err)
	}

	if len(forwards) != 1 {
		t.Fatalf("PortForwardsFromList(null int element) returned %d forwards, want 1", len(forwards))
	}

	if forwards[0].GuestPortRange != nil {
		t.Errorf("GuestPortRange = %v, want nil (null element)", forwards[0].GuestPortRange)
	}
}

func TestHostResolverFromObjectPartialSchemaOmitsHosts(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	// Declare only enabled: hosts and ipv6 are absent.
	attrTypes := map[string]attr.Type{
		attrEnabled: types.BoolType,
	}

	result := limaProvider.HostResolverFromObject(obj(t, attrTypes, map[string]attr.Value{
		attrEnabled: types.BoolValue(true),
	}))

	if result == nil {
		t.Fatal("HostResolverFromObject(partial) = nil, want populated")
	}

	if result.Hosts != nil {
		t.Errorf("Hosts = %v, want nil (absent)", result.Hosts)
	}

	if result.IPv6 != nil {
		t.Errorf("IPv6 = %v, want nil (absent)", result.IPv6)
	}
}

func TestCACertificatesFromObjectPartialSchemaOmitsFilesAndCerts(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	// Declare only remove_defaults: files and certs are absent.
	attrTypes := map[string]attr.Type{
		attrRemoveDefaults: types.BoolType,
	}

	result := limaProvider.CACertificatesFromObject(obj(t, attrTypes, map[string]attr.Value{
		attrRemoveDefaults: types.BoolValue(true),
	}))

	if result == nil {
		t.Fatal("CACertificatesFromObject(partial) = nil, want populated")
	}

	if result.Files != nil {
		t.Errorf("Files = %v, want nil (absent)", result.Files)
	}

	if result.Certs != nil {
		t.Errorf("Certs = %v, want nil (absent)", result.Certs)
	}
}

func TestCACertificatesFromObjectNonListFiles(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	// Declare `files` as StringType: the decoder must drop the list.
	attrTypes := map[string]attr.Type{
		attrRemoveDefaults: types.BoolType,
		attrFiles:          types.StringType,
	}

	result := limaProvider.CACertificatesFromObject(obj(t, attrTypes, map[string]attr.Value{
		attrRemoveDefaults: types.BoolValue(false),
		attrFiles:          types.StringValue("not-a-list"),
	}))

	if result == nil {
		t.Fatal("CACertificatesFromObject(non-list files) = nil, want populated")
	}

	if result.Files != nil {
		t.Errorf("Files = %v, want nil (wrong type)", result.Files)
	}
}

func TestCACertificatesFromObjectNullListFiles(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	attrTypes := map[string]attr.Type{
		attrRemoveDefaults: types.BoolType,
		attrFiles:          types.ListType{ElemType: types.StringType},
	}

	result := limaProvider.CACertificatesFromObject(obj(t, attrTypes, map[string]attr.Value{
		attrRemoveDefaults: types.BoolValue(false),
	}))

	if result == nil {
		t.Fatal("CACertificatesFromObject(null list files) = nil, want populated")
	}

	if result.Files != nil {
		t.Errorf("Files = %v, want nil (null list)", result.Files)
	}
}

func TestCACertificatesFromObjectNullStringElement(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	// A null String element makes the whole list drop out.
	attrTypes := map[string]attr.Type{
		attrRemoveDefaults: types.BoolType,
		attrFiles:          types.ListType{ElemType: types.StringType},
	}

	result := limaProvider.CACertificatesFromObject(obj(t, attrTypes, map[string]attr.Value{
		attrRemoveDefaults: types.BoolValue(false),
		attrFiles: types.ListValueMust(types.StringType, []attr.Value{
			types.StringNull(), types.StringValue("a.pem"),
		}),
	}))

	if result == nil {
		t.Fatal("CACertificatesFromObject(null element) = nil, want populated")
	}

	if result.Files != nil {
		t.Errorf("Files = %v, want nil (null element)", result.Files)
	}
}
