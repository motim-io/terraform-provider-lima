package provider

import (
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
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

// The attr type maps below are derived from the nested schema functions in
// resource_instance_schema.go: the resource schema is the single source of
// truth, so the encode-side types cannot drift from it. Derivation reports
// failure (nil map) only when a schema attribute kind outside the supported
// set appears; the builders then fail safely and reconciliation skips.

// attrTypesFromSchemaAttributes derives the attr.Type map of a nested schema
// object. ok is false when any attribute kind is unsupported.
func attrTypesFromSchemaAttributes(attrs map[string]schema.Attribute) (map[string]attr.Type, bool) {
	out := make(map[string]attr.Type, len(attrs))

	for name, attribute := range attrs {
		if !addAttrTypeOfSchemaAttribute(out, name, attribute) {
			return nil, false
		}
	}

	return out, true
}

// addAttrTypeOfSchemaAttribute writes the attr.Type of one schema attribute
// into out. It covers the attribute kinds the instance schema uses;
// unsupported kinds report false so callers fail safely instead of building
// a wrong object.
func addAttrTypeOfSchemaAttribute(out map[string]attr.Type, name string, attribute schema.Attribute) bool {
	switch typed := attribute.(type) {
	case schema.StringAttribute:
		out[name] = types.StringType
	case schema.BoolAttribute:
		out[name] = types.BoolType
	case schema.Int64Attribute:
		out[name] = types.Int64Type
	case schema.ListAttribute:
		out[name] = types.ListType{ElemType: typed.ElementType}
	case schema.MapAttribute:
		out[name] = types.MapType{ElemType: typed.ElementType}
	case schema.SingleNestedAttribute:
		return addNestedObjectType(out, name, typed.Attributes)
	case schema.ListNestedAttribute:
		return addNestedObjectType(out, name, typed.NestedObject.Attributes)
	default:
		return false
	}

	return true
}

// addNestedObjectType writes the object type of a nested schema object into
// out.
func addNestedObjectType(out map[string]attr.Type, name string, nestedAttrs map[string]schema.Attribute) bool {
	nested, ok := attrTypesFromSchemaAttributes(nestedAttrs)
	if !ok {
		return false
	}

	out[name] = types.ObjectType{AttrTypes: nested}

	return true
}

func mountAttrTypes() map[string]attr.Type {
	attrTypes, _ := attrTypesFromSchemaAttributes(mountAttributes())

	return attrTypes
}

func sshfsAttrTypes() map[string]attr.Type {
	attrTypes, _ := attrTypesFromSchemaAttributes(sshfsAttributes())

	return attrTypes
}

func ninePAttrTypes() map[string]attr.Type {
	attrTypes, _ := attrTypesFromSchemaAttributes(ninePAttributes())

	return attrTypes
}

func virtiofsAttrTypes() map[string]attr.Type {
	attrTypes, _ := attrTypesFromSchemaAttributes(virtiofsAttributes())

	return attrTypes
}

func portForwardAttrTypes() map[string]attr.Type {
	attrTypes, _ := attrTypesFromSchemaAttributes(portForwardAttributes())

	return attrTypes
}

func additionalDiskAttrTypes() map[string]attr.Type {
	attrTypes, _ := attrTypesFromSchemaAttributes(additionalDiskAttributes())

	return attrTypes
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
