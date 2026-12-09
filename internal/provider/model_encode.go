package provider

import (
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/motim/terraform-provider-lima/internal/domain"
)

// ── shape → object builders (reconciliation write-back) ─────────────────────
//
// The FromList helpers above collapse declared-null fields into zero values.
// These builders rebuild framework objects from shapes for the Read
// reconciliation, preserving null wherever the shape carries a pointer (or,
// for plain port-forward fields, wherever the ORIGINAL state element was
// null). Every builder reports success without surfacing diagnostics:
// reconciliation callers skip silently on failure.

// The attr type maps below mirror the resource schema exactly. If the schema
// ever drifts, types.ObjectValue fails and reconciliation skips silently.

func mountAttrTypes() map[string]attr.Type {
	return map[string]attr.Type{
		attrLocation:   types.StringType,
		attrMountPoint: types.StringType,
		attrWritable:   types.BoolType,
		attrSSHFS:      types.ObjectType{AttrTypes: sshfsAttrTypes()},
		attrNineP:      types.ObjectType{AttrTypes: ninePAttrTypes()},
		attrVirtiofs:   types.ObjectType{AttrTypes: virtiofsAttrTypes()},
	}
}

func sshfsAttrTypes() map[string]attr.Type {
	return map[string]attr.Type{
		attrCache:          types.BoolType,
		attrFollowSymlinks: types.BoolType,
		attrSFTPDriver:     types.StringType,
	}
}

func ninePAttrTypes() map[string]attr.Type {
	return map[string]attr.Type{
		attrSecurityModel:   types.StringType,
		attrProtocolVersion: types.StringType,
		attrMsize:           types.StringType,
		attrCache:           types.StringType,
	}
}

func virtiofsAttrTypes() map[string]attr.Type {
	return map[string]attr.Type{
		attrQueueSize: types.Int64Type,
	}
}

func portForwardAttrTypes() map[string]attr.Type {
	return map[string]attr.Type{
		attrGuestPort:       types.Int64Type,
		attrHostPort:        types.Int64Type,
		attrProto:           types.StringType,
		attrGuestIP:         types.StringType,
		attrHostIP:          types.StringType,
		attrGuestIPMustZero: types.BoolType,
		attrGuestPortRange:  types.ListType{ElemType: types.Int64Type},
		attrHostPortRange:   types.ListType{ElemType: types.Int64Type},
		attrGuestSocket:     types.StringType,
		attrHostSocket:      types.StringType,
		attrReverse:         types.BoolType,
		attrIgnore:          types.BoolType,
		attrStatic:          types.BoolType,
	}
}

func additionalDiskAttrTypes() map[string]attr.Type {
	return map[string]attr.Type{
		attrName:       types.StringType,
		attrFormat:     types.BoolType,
		attrFSType:     types.StringType,
		attrFSArgs:     types.ListType{ElemType: types.StringType},
		attrMount:      types.BoolType,
		attrMountPoint: types.StringType,
	}
}

// objectValue builds a framework object from exhaustive attribute values.
func objectValue(attrTypes map[string]attr.Type, attrs map[string]attr.Value) (types.Object, bool) {
	object, diags := types.ObjectValue(attrTypes, attrs)

	return object, !diags.HasError()
}

func stringPtrAttrValue(value *string) types.String {
	if value == nil {
		return types.StringNull()
	}

	return types.StringValue(*value)
}

func boolPtrAttrValue(value *bool) types.Bool {
	if value == nil {
		return types.BoolNull()
	}

	return types.BoolValue(*value)
}

func intPtrAttrValue(value *int) types.Int64 {
	if value == nil {
		return types.Int64Null()
	}

	return types.Int64Value(int64(*value))
}

// intListAttrValue rebuilds a port-range list: nil stays null, a non-nil
// slice (possibly empty) becomes a list value.
func intListAttrValue(values []int) types.List {
	if values == nil {
		return types.ListNull(types.Int64Type)
	}

	elements := make([]attr.Value, 0, len(values))
	for _, value := range values {
		elements = append(elements, types.Int64Value(int64(value)))
	}

	list, _ := types.ListValue(types.Int64Type, elements)

	return list
}

// stringListAttrValue rebuilds a string list: nil stays null, an empty
// non-nil slice becomes an empty list (the shape distinguishes the two).
func stringListAttrValue(values []string) types.List {
	if values == nil {
		return types.ListNull(types.StringType)
	}

	elements := make([]attr.Value, 0, len(values))
	for _, value := range values {
		elements = append(elements, types.StringValue(value))
	}

	list, _ := types.ListValue(types.StringType, elements)

	return list
}

// preservedNull reports whether the original state element carried null (or
// unknown) at the named attribute: the shape cannot distinguish null from the
// zero value, so plain fields consult the original element.
func preservedNull(original types.Object, name string) bool {
	value, ok := original.Attributes()[name]
	if !ok {
		// coverage: original elements come from the resource schema, which
		// declares every attribute the builders know about.
		return true
	}

	return value.IsNull() || value.IsUnknown()
}

// preservedStringAttr writes a plain string field: null when the original
// element was null there, otherwise the (possibly updated) value.
func preservedStringAttr(original types.Object, name, value string) types.String {
	if preservedNull(original, name) {
		return types.StringNull()
	}

	return types.StringValue(value)
}

// preservedBoolAttr writes a plain bool field with the same null rule.
func preservedBoolAttr(original types.Object, name string, value bool) types.Bool {
	if preservedNull(original, name) {
		return types.BoolNull()
	}

	return types.BoolValue(value)
}

func mountShapeToObject(mount domain.MountShape) (types.Object, bool) {
	attrTypes := mountAttrTypes()

	sshfs, sshfsOK := sshfsShapeToObject(mount.SSHFS)
	ninep, ninePOK := ninePShapeToObject(mount.NineP)
	virtiofs, virtiofsOK := virtiofsShapeToObject(mount.Virtiofs)

	if !sshfsOK || !ninePOK || !virtiofsOK {
		// coverage: the nested builders use attr types that mirror the
		// schema exactly, so they never fail on a well-formed shape.
		return types.ObjectNull(attrTypes), false
	}

	return objectValue(attrTypes, map[string]attr.Value{
		attrLocation:   types.StringValue(mount.Location),
		attrMountPoint: stringPtrAttrValue(mount.MountPoint),
		attrWritable:   boolPtrAttrValue(mount.Writable),
		attrSSHFS:      sshfs,
		attrNineP:      ninep,
		attrVirtiofs:   virtiofs,
	})
}

func sshfsShapeToObject(sshfs *domain.SSHFSShape) (types.Object, bool) {
	attrTypes := sshfsAttrTypes()

	if sshfs == nil {
		return types.ObjectNull(attrTypes), true
	}

	return objectValue(attrTypes, map[string]attr.Value{
		attrCache:          boolPtrAttrValue(sshfs.Cache),
		attrFollowSymlinks: boolPtrAttrValue(sshfs.FollowSymlinks),
		attrSFTPDriver:     stringPtrAttrValue(sshfs.SFTPDriver),
	})
}

func ninePShapeToObject(ninep *domain.NinePShape) (types.Object, bool) {
	attrTypes := ninePAttrTypes()

	if ninep == nil {
		return types.ObjectNull(attrTypes), true
	}

	return objectValue(attrTypes, map[string]attr.Value{
		attrSecurityModel:   stringPtrAttrValue(ninep.SecurityModel),
		attrProtocolVersion: stringPtrAttrValue(ninep.ProtocolVersion),
		attrMsize:           stringPtrAttrValue(ninep.Msize),
		attrCache:           stringPtrAttrValue(ninep.Cache),
	})
}

func virtiofsShapeToObject(virtiofs *domain.VirtiofsShape) (types.Object, bool) {
	attrTypes := virtiofsAttrTypes()

	if virtiofs == nil {
		return types.ObjectNull(attrTypes), true
	}

	return objectValue(attrTypes, map[string]attr.Value{
		attrQueueSize: intPtrAttrValue(virtiofs.QueueSize),
	})
}

// portForwardShapeToObject rebuilds a port-forward object. Plain string and
// bool fields (guest IP, sockets, proto, flags) consult the ORIGINAL state
// element to keep null wherever the user never declared a value — the shape
// collapses null and "" / false into the same zero value.
func portForwardShapeToObject(forward domain.PortForwardShape, original types.Object) (types.Object, bool) {
	return objectValue(portForwardAttrTypes(), map[string]attr.Value{
		attrGuestPort:       intPtrAttrValue(forward.GuestPort),
		attrHostPort:        intPtrAttrValue(forward.HostPort),
		attrProto:           preservedStringAttr(original, attrProto, forward.Proto),
		attrGuestIP:         preservedStringAttr(original, attrGuestIP, forward.GuestIP),
		attrHostIP:          preservedStringAttr(original, attrHostIP, forward.HostIP),
		attrGuestIPMustZero: boolPtrAttrValue(forward.GuestIPMustBeZero),
		attrGuestPortRange:  intListAttrValue(forward.GuestPortRange),
		attrHostPortRange:   intListAttrValue(forward.HostPortRange),
		attrGuestSocket:     preservedStringAttr(original, attrGuestSocket, forward.GuestSocket),
		attrHostSocket:      preservedStringAttr(original, attrHostSocket, forward.HostSocket),
		attrReverse:         preservedBoolAttr(original, attrReverse, forward.Reverse),
		attrIgnore:          preservedBoolAttr(original, attrIgnore, forward.Ignore),
		attrStatic:          preservedBoolAttr(original, attrStatic, forward.Static),
	})
}

func additionalDiskShapeToObject(disk domain.AdditionalDisk) (types.Object, bool) {
	return objectValue(additionalDiskAttrTypes(), map[string]attr.Value{
		attrName:       types.StringValue(disk.Name),
		attrFormat:     boolPtrAttrValue(disk.Format),
		attrFSType:     stringPtrAttrValue(disk.FSType),
		attrFSArgs:     stringListAttrValue(disk.FSArgs),
		attrMount:      boolPtrAttrValue(disk.Mount),
		attrMountPoint: stringPtrAttrValue(disk.MountPoint),
	})
}
