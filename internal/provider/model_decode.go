package provider

import (
	"math"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/motim/terraform-provider-lima/internal/domain"
)

// decodeObjectList unpacks a types.List of objects into typed values, owning
// the skeleton every *FromList decoder shares: a null/unknown list yields no
// result, every element must be an object (a non-object element yields
// missingErr), and decode converts each object. The decode callback owns the
// per-element null/unknown check and the element's error vocabulary.
func decodeObjectList[T any](list types.List, missingErr error, decode func(types.Object) (T, error)) ([]T, error) {
	if list.IsNull() || list.IsUnknown() {
		return nil, nil
	}

	elements := list.Elements()
	out := make([]T, 0, len(elements))

	for _, element := range elements {
		obj, isObject := element.(types.Object)
		if !isObject {
			return nil, missingErr
		}

		item, err := decode(obj)
		if err != nil {
			return nil, err
		}

		out = append(out, item)
	}

	return out, nil
}

// ImagesFromList unpacks a types.List of image objects into lima image configs.
func ImagesFromList(list types.List) ([]domain.InstanceImage, error) {
	return decodeObjectList(list, errNotImageObject, imageFromObject)
}

// imageFromObject converts a single list object into a lima image config.
func imageFromObject(obj types.Object) (domain.InstanceImage, error) {
	if obj.IsNull() || obj.IsUnknown() {
		return domain.InstanceImage{}, errUnknownImageObject
	}

	attributes := obj.Attributes()
	location := attributeString(attributes, attrLocation)

	if strings.TrimSpace(location) == "" {
		return domain.InstanceImage{}, errMissingImageLocation
	}

	image := domain.InstanceImage{
		Location:    location,
		Arch:        domain.Arch(attributeString(attributes, attrArch)),
		Digest:      attributeString(attributes, attrDigest),
		Variant:     attributeString(attributes, attrVariant),
		ArchVariant: attributeString(attributes, attrArchVariant),
		Kernel:      nil,
		Initrd:      nil,
	}

	kernel, kernelPresent, err := kernelImageFromAttributes(attributes)
	if err != nil {
		return domain.InstanceImage{}, err
	}

	if kernelPresent {
		image.Kernel = kernel
	}

	initrd, initrdPresent, err := initrdFileFromAttributes(attributes)
	if err != nil {
		return domain.InstanceImage{}, err
	}

	if initrdPresent {
		image.Initrd = initrd
	}

	return image, nil
}

// kernelImageFromAttributes decodes the kernel block. The boolean result reports
// whether a kernel block was configured; a nil pointer with present=true never happens.
func kernelImageFromAttributes(attributes map[string]attr.Value) (*domain.KernelImage, bool, error) {
	kernelAttrs, kernelPresent := nestedObjectAttrs(attributes, attrKernel)
	if !kernelPresent || kernelAttrs == nil {
		return nil, false, nil
	}

	kernel := &domain.KernelImage{
		Location: attributeString(kernelAttrs, attrLocation),
		Arch:     attributeString(kernelAttrs, attrArch),
		Digest:   attributeString(kernelAttrs, attrDigest),
		Cmdline:  attributeString(kernelAttrs, attrCmdline),
	}

	if strings.TrimSpace(kernel.Location) == "" {
		return nil, false, errMissingKernelLocation
	}

	return kernel, true, nil
}

// initrdFileFromAttributes decodes the initrd block. The boolean result reports
// whether an initrd block was configured; a nil pointer with present=true never happens.
func initrdFileFromAttributes(attributes map[string]attr.Value) (*domain.FileImage, bool, error) {
	initrdAttrs, initrdPresent := nestedObjectAttrs(attributes, attrInitrd)
	if !initrdPresent || initrdAttrs == nil {
		return nil, false, nil
	}

	initrd := &domain.FileImage{
		Location: attributeString(initrdAttrs, attrLocation),
		Arch:     attributeString(initrdAttrs, attrArch),
		Digest:   attributeString(initrdAttrs, attrDigest),
	}

	if strings.TrimSpace(initrd.Location) == "" {
		return nil, false, errMissingInitrdLocation
	}

	return initrd, true, nil
}

// nestedObjectAttrs extracts a nested object's attributes map. Returns (attrs, true)
// when the attribute exists and is set, or (nil, false) when absent/null/unknown.
func nestedObjectAttrs(parent map[string]attr.Value, key string) (map[string]attr.Value, bool) {
	value, ok := parent[key]
	if !ok {
		return nil, false
	}

	obj, isObject := value.(types.Object)
	if !isObject || obj.IsNull() || obj.IsUnknown() {
		return nil, false
	}

	return obj.Attributes(), true
}

// AdditionalDisksFromList unpacks a types.List of additional disk objects.
func AdditionalDisksFromList(list types.List) ([]domain.AdditionalDisk, error) {
	return decodeObjectList(list, errMissingAdditionalDisk, func(obj types.Object) (domain.AdditionalDisk, error) {
		if obj.IsNull() || obj.IsUnknown() {
			return domain.AdditionalDisk{}, errMissingAdditionalDisk
		}

		attributes := obj.Attributes()

		name := attributeString(attributes, attrName)
		if strings.TrimSpace(name) == "" {
			return domain.AdditionalDisk{}, errMissingAdditionalDiskName
		}

		return domain.AdditionalDisk{
			Name:       name,
			Format:     boolPtrFromAttrs(attributes, attrFormat),
			FSType:     stringPtrFromAttrs(attributes, attrFSType),
			FSArgs:     stringsFromAttrs(attributes, attrFSArgs),
			Mount:      boolPtrFromAttrs(attributes, attrMount),
			MountPoint: stringPtrFromAttrs(attributes, attrMountPoint),
		}, nil
	})
}

// MountsFromList unpacks a types.List of mount objects.
func MountsFromList(list types.List) ([]domain.MountShape, error) {
	return decodeObjectList(list, errMissingMount, mountFromObject)
}

// mountFromObject converts a single list object into a mount shape.
func mountFromObject(obj types.Object) (domain.MountShape, error) {
	if obj.IsNull() || obj.IsUnknown() {
		return domain.MountShape{}, errMissingMount
	}

	attributes := obj.Attributes()

	location := attributeString(attributes, attrLocation)
	if strings.TrimSpace(location) == "" {
		return domain.MountShape{}, errMissingMountLocation
	}

	mount := domain.MountShape{
		Location:   location,
		MountPoint: stringPtrFromAttrs(attributes, attrMountPoint),
		Writable:   boolPtrFromAttrs(attributes, attrWritable),
		SSHFS:      nil,
		NineP:      nil,
		Virtiofs:   nil,
	}

	if sshfsAttrs, ok := nestedObjectAttrs(attributes, attrSSHFS); ok {
		mount.SSHFS = &domain.SSHFSShape{
			Cache:          boolPtrFromAttrs(sshfsAttrs, attrCache),
			FollowSymlinks: boolPtrFromAttrs(sshfsAttrs, attrFollowSymlinks),
			SFTPDriver:     stringPtrFromAttrs(sshfsAttrs, attrSFTPDriver),
		}
	}

	if ninepAttrs, ok := nestedObjectAttrs(attributes, attrNineP); ok {
		mount.NineP = &domain.NinePShape{
			SecurityModel:   stringPtrFromAttrs(ninepAttrs, attrSecurityModel),
			ProtocolVersion: stringPtrFromAttrs(ninepAttrs, attrProtocolVersion),
			Msize:           stringPtrFromAttrs(ninepAttrs, attrMsize),
			Cache:           stringPtrFromAttrs(ninepAttrs, attrCache),
		}
	}

	if virtiofsAttrs, ok := nestedObjectAttrs(attributes, attrVirtiofs); ok {
		mount.Virtiofs = &domain.VirtiofsShape{
			QueueSize: intPtrFromAttrs(virtiofsAttrs, attrQueueSize),
		}
	}

	return mount, nil
}

// FirmwareFromObject converts a types.Object firmware block.
// Callers must not pass a null/unknown object — absence is handled by the caller.
func FirmwareFromObject(obj types.Object) (*domain.FirmwareShape, error) {
	if obj.IsNull() || obj.IsUnknown() {
		return nil, errInvalidFirmwareObject
	}

	attributes := obj.Attributes()

	firmware := new(domain.FirmwareShape)
	firmware.LegacyBIOS = boolPtrFromAttrs(attributes, attrLegacyBIOS)
	firmware.Images = nil

	value, ok := attributes[attrImages]
	if ok {
		list, isList := value.(types.List)
		if !isList || list.IsNull() || list.IsUnknown() {
			firmware.Images = nil
		} else {
			images, err := firmwareImagesFromList(list)
			if err != nil {
				return nil, err
			}

			firmware.Images = images
		}
	}

	return firmware, nil
}

// firmwareImagesFromList unpacks a list of firmware images (location/arch/digest/vm_type).
func firmwareImagesFromList(list types.List) ([]domain.FirmwareImage, error) {
	return decodeObjectList(list, errMissingFirmwareImage, func(obj types.Object) (domain.FirmwareImage, error) {
		if obj.IsNull() || obj.IsUnknown() {
			return domain.FirmwareImage{}, errMissingFirmwareImage
		}

		attributes := obj.Attributes()

		location := attributeString(attributes, attrLocation)
		if strings.TrimSpace(location) == "" {
			return domain.FirmwareImage{}, errMissingFirmwareImageLocation
		}

		return domain.FirmwareImage{
			Location: location,
			Arch:     attributeString(attributes, attrArch),
			Digest:   attributeString(attributes, attrDigest),
			VMType:   attributeString(attributes, attrVMType),
		}, nil
	})
}

// AudioFromObject converts a types.Object audio block.
func AudioFromObject(obj types.Object) *domain.AudioShape {
	if obj.IsNull() || obj.IsUnknown() {
		return nil
	}

	attributes := obj.Attributes()

	return &domain.AudioShape{
		Device:     stringPtrFromAttrs(attributes, attrDevice),
		Interface:  stringPtrFromAttrs(attributes, attrInterface),
		Microphone: boolPtrFromAttrs(attributes, attrMicrophone),
	}
}

// VideoFromObject converts a types.Object video block.
func VideoFromObject(obj types.Object) *domain.VideoShape {
	if obj.IsNull() || obj.IsUnknown() {
		return nil
	}

	attributes := obj.Attributes()

	video := &domain.VideoShape{
		Display: stringPtrFromAttrs(attributes, attrDisplay),
		VNC:     nil,
	}

	if vncAttrs, ok := nestedObjectAttrs(attributes, attrVNC); ok {
		video.VNC = &domain.VNCShape{
			Display: stringPtrFromAttrs(vncAttrs, attrDisplay),
		}
	}

	return video
}

// provisionFileFromAttrs unpacks a provision file object.
func provisionFileFromAttrs(attrs map[string]attr.Value) *domain.LocatorWithDigest {
	url := attributeString(attrs, attrURL)
	if strings.TrimSpace(url) == "" {
		return nil
	}

	digest := stringPtrFromAttrs(attrs, attrDigest)

	return &domain.LocatorWithDigest{
		URL:    url,
		Digest: digest,
	}
}

// ProvisionFromList unpacks a types.List of provision objects.
func ProvisionFromList(list types.List) ([]domain.ProvisionShape, error) {
	return decodeObjectList(list, errMissingProvision, func(obj types.Object) (domain.ProvisionShape, error) {
		if obj.IsNull() || obj.IsUnknown() {
			return domain.ProvisionShape{}, errMissingProvision
		}

		attributes := obj.Attributes()
		provision := domain.ProvisionShape{
			File:                            nil,
			Mode:                            attributeString(attributes, attrMode),
			SkipDefaultDependencyResolution: boolPtrFromAttrs(attributes, attrSkipDefaultDep),
			Script:                          stringPtrFromAttrs(attributes, attrScript),
			Content:                         stringPtrFromAttrs(attributes, attrContent),
			Overwrite:                       boolPtrFromAttrs(attributes, attrOverwrite),
			Owner:                           stringPtrFromAttrs(attributes, attrOwner),
			Path:                            stringPtrFromAttrs(attributes, attrPath),
			Permissions:                     stringPtrFromAttrs(attributes, attrPermissions),
			Expression:                      stringPtrFromAttrs(attributes, attrExpression),
			Format:                          stringPtrFromAttrs(attributes, attrFormat),
		}

		if fileAttrs, ok := nestedObjectAttrs(attributes, attrFile); ok {
			provision.File = provisionFileFromAttrs(fileAttrs)
		}

		return provision, nil
	})
}

// ContainerdFromObject converts a types.Object containerd block.
// Callers must not pass a null/unknown object — absence is handled by the caller.
func ContainerdFromObject(obj types.Object) (*domain.ContainerdConfig, error) {
	if obj.IsNull() || obj.IsUnknown() {
		return nil, errInvalidContainerdObject
	}

	attributes := obj.Attributes()

	containerd := &domain.ContainerdConfig{
		System:   boolPtrFromAttrs(attributes, attrSystem),
		User:     boolPtrFromAttrs(attributes, attrUser),
		Archives: nil,
	}

	archivesValue, archivesPresent := attributes[attrArchives]
	if archivesPresent {
		archives, err := FileImageSliceFromList(archivesValue)
		if err != nil {
			return nil, err
		}

		containerd.Archives = archives
	}

	return containerd, nil
}

// ProbesFromList unpacks a types.List of probe objects.
func ProbesFromList(list types.List) ([]domain.ProbeShape, error) {
	return decodeObjectList(list, errMissingProbe, func(obj types.Object) (domain.ProbeShape, error) {
		if obj.IsNull() || obj.IsUnknown() {
			return domain.ProbeShape{}, errMissingProbe
		}

		attributes := obj.Attributes()
		probe := domain.ProbeShape{
			File:        nil,
			Mode:        attributeString(attributes, attrMode),
			Description: attributeString(attributes, attrDescription),
			Script:      stringPtrFromAttrs(attributes, attrScript),
			Hint:        attributeString(attributes, attrHint),
		}

		if fileAttrs, ok := nestedObjectAttrs(attributes, attrFile); ok {
			probe.File = provisionFileFromAttrs(fileAttrs)
		}

		return probe, nil
	})
}

// PortForwardsFromList unpacks a types.List of port forward objects.
func PortForwardsFromList(list types.List) ([]domain.PortForwardShape, error) {
	return decodeObjectList(list, errMissingPortForward, func(obj types.Object) (domain.PortForwardShape, error) {
		if obj.IsNull() || obj.IsUnknown() {
			return domain.PortForwardShape{}, errMissingPortForward
		}

		attributes := obj.Attributes()
		forward := domain.PortForwardShape{
			GuestPortRange:    nil,
			HostPortRange:     nil,
			GuestIPMustBeZero: boolPtrFromAttrs(attributes, attrGuestIPMustZero),
			GuestIP:           attributeString(attributes, attrGuestIP),
			GuestPort:         intPtrFromAttrs(attributes, attrGuestPort),
			GuestSocket:       attributeString(attributes, attrGuestSocket),
			HostIP:            attributeString(attributes, attrHostIP),
			HostPort:          intPtrFromAttrs(attributes, attrHostPort),
			HostSocket:        attributeString(attributes, attrHostSocket),
			Proto:             attributeString(attributes, attrProto),
			Reverse:           boolValueFromAttrs(attributes, attrReverse),
			Ignore:            boolValueFromAttrs(attributes, attrIgnore),
			Static:            boolValueFromAttrs(attributes, attrStatic),
		}

		guestRange, err := portForwardRangeFromAttrs(attributes, attrGuestPortRange)
		if err != nil {
			return domain.PortForwardShape{}, err
		}

		hostRange, err := portForwardRangeFromAttrs(attributes, attrHostPortRange)
		if err != nil {
			return domain.PortForwardShape{}, err
		}

		forward.GuestPortRange = guestRange
		forward.HostPortRange = hostRange

		return forward, nil
	})
}

// CopyToHostFromList unpacks a types.List of copy-to-host objects.
func CopyToHostFromList(list types.List) ([]domain.CopyToHostShape, error) {
	return decodeObjectList(list, errMissingCopyToHost, func(obj types.Object) (domain.CopyToHostShape, error) {
		if obj.IsNull() || obj.IsUnknown() {
			return domain.CopyToHostShape{}, errMissingCopyToHost
		}

		attributes := obj.Attributes()

		return domain.CopyToHostShape{
			Guest:         attributeString(attributes, attrGuest),
			Host:          attributeString(attributes, attrHost),
			SkipIfMissing: boolValueFromAttrs(attributes, attrSkipIfMissing),
			DeleteOnStop:  boolValueFromAttrs(attributes, attrDeleteOnStop),
		}, nil
	})
}

// NetworksFromList unpacks a types.List of network objects.
// The schema attribute `name` becomes the lima network reference (YAML `lima:`).
// The name/socket exclusivity is enforced at plan time by the instance
// resource's ValidateConfig, so decode does not require a name here.
func NetworksFromList(list types.List) ([]domain.InstanceNetwork, error) {
	return decodeObjectList(list, errMissingNetwork, func(obj types.Object) (domain.InstanceNetwork, error) {
		if obj.IsNull() || obj.IsUnknown() {
			return domain.InstanceNetwork{}, errMissingNetwork
		}

		attributes := obj.Attributes()

		return domain.InstanceNetwork{
			Lima:       attributeString(attributes, attrName),
			Socket:     attributeString(attributes, attrSocket),
			VZNAT:      boolPtrFromAttrs(attributes, attrVZNAT),
			MACAddress: attributeString(attributes, attrMACAddress),
			Interface:  attributeString(attributes, attrInterface),
			Metric:     uint32PtrFromAttrs(attributes, attrMetric),
		}, nil
	})
}

// HostResolverFromObject converts a types.Object host resolver block.
func HostResolverFromObject(obj types.Object) *domain.HostResolverShape {
	if obj.IsNull() || obj.IsUnknown() {
		return nil
	}

	attributes := obj.Attributes()

	return &domain.HostResolverShape{
		Enabled: boolPtrFromAttrs(attributes, attrEnabled),
		IPv6:    boolPtrFromAttrs(attributes, attrIPv6),
		Hosts:   stringMapFromAttrs(attributes, attrHosts),
	}
}

// NetworkOptsFromObject converts a types.Object network opts block.
func NetworkOptsFromObject(obj types.Object) *domain.NetworkOptsShape {
	if obj.IsNull() || obj.IsUnknown() {
		return nil
	}

	attributes := obj.Attributes()

	return &domain.NetworkOptsShape{
		HostLoopback: boolPtrFromAttrs(attributes, attrHostLoopback),
	}
}

// CACertificatesFromObject converts a types.Object CA certs block.
func CACertificatesFromObject(obj types.Object) *domain.CACertificatesShape {
	if obj.IsNull() || obj.IsUnknown() {
		return nil
	}

	attributes := obj.Attributes()

	return &domain.CACertificatesShape{
		RemoveDefaults: boolPtrFromAttrs(attributes, attrRemoveDefaults),
		Files:          stringsFromAttrs(attributes, attrFiles),
		Certs:          stringsFromAttrs(attributes, attrCerts),
	}
}

// UserFromObject converts a types.Object user block.
func UserFromObject(obj types.Object) *domain.UserShape {
	if obj.IsNull() || obj.IsUnknown() {
		return nil
	}

	attributes := obj.Attributes()

	return &domain.UserShape{
		Name:             stringPtrFromAttrs(attributes, attrName),
		Comment:          stringPtrFromAttrs(attributes, attrComment),
		Home:             stringPtrFromAttrs(attributes, attrHome),
		Shell:            stringPtrFromAttrs(attributes, attrShell),
		UID:              uint32PtrFromAttrs(attributes, attrUID),
		PasswordlessSudo: boolPtrFromAttrs(attributes, attrPasswordlessSudo),
	}
}

// VMOptsFromObject converts a types.Object vm_opts block.
func VMOptsFromObject(obj types.Object) *domain.VMOptsShape {
	if obj.IsNull() || obj.IsUnknown() {
		return nil
	}

	attributes := obj.Attributes()

	vmOpts := new(domain.VMOptsShape)

	if qemuAttrs, ok := nestedObjectAttrs(attributes, attrQEMU); ok {
		vmOpts.QEMU = &domain.QEMUOptsShape{
			MinimumVersion: stringPtrFromAttrs(qemuAttrs, attrMinimumVersion),
			CPUType:        stringMapFromAttrs(qemuAttrs, attrCPUType),
		}
	}

	if vzAttrs, ok := nestedObjectAttrs(attributes, attrVZ); ok {
		vzOptions := &domain.VZOptsShape{
			DiskImageFormat: stringPtrFromAttrs(vzAttrs, attrDiskImageFormat),
			Rosetta:         nil,
		}

		if rosettaAttrs, ok := nestedObjectAttrs(vzAttrs, attrRosetta); ok {
			vzOptions.Rosetta = &domain.RosettaShape{
				Enabled: boolPtrFromAttrs(rosettaAttrs, attrEnabled),
				BinFmt:  boolPtrFromAttrs(rosettaAttrs, attrBinFmt),
			}
		}

		vmOpts.VZ = vzOptions
	}

	if vmOpts.QEMU == nil && vmOpts.VZ == nil {
		return nil
	}

	return vmOpts
}

// OsOptsFromObject converts a types.Object os_opts block.
func OsOptsFromObject(obj types.Object) (*domain.OsOptsShape, error) {
	if obj.IsNull() || obj.IsUnknown() {
		return nil, errInvalidOsOptsObject
	}

	attributes := obj.Attributes()

	osOpts := new(domain.OsOptsShape)

	if darwinAttrs, ok := nestedObjectAttrs(attributes, attrDarwin); ok {
		osOpts.Darwin = &domain.DarwinOptsShape{
			SuppressFirstLoginSetup:      boolPtrFromAttrs(darwinAttrs, attrSuppressFirstLogin),
			SuppressFirstLoginSetupPlist: stringPtrFromAttrs(darwinAttrs, attrSuppressFirstLoginPlist),
		}
	}

	if windowsAttrs, ok := nestedObjectAttrs(attributes, attrWindows); ok {
		windows := new(domain.WindowsOptsShape)

		if virtioWinValue, ok := windowsAttrs[attrVirtioWin]; ok {
			virtioWinImages, err := FileImageSliceFromList(virtioWinValue)
			if err != nil {
				return nil, err
			}

			windows.VirtioWin = virtioWinImages
		}

		osOpts.Windows = windows
	}

	return osOpts, nil
}

// SSHFromObject converts a types.Object ssh block.
func SSHFromObject(obj types.Object) *domain.SSHShape {
	if obj.IsNull() || obj.IsUnknown() {
		return nil
	}

	attributes := obj.Attributes()

	return &domain.SSHShape{
		LocalPort:         intPtrFromAttrs(attributes, attrLocalPort),
		LoadDotSSHPubKeys: boolPtrFromAttrs(attributes, attrLoadDotSSHPubKeys),
		ForwardAgent:      boolPtrFromAttrs(attributes, attrForwardAgent),
		ForwardX11:        boolPtrFromAttrs(attributes, attrForwardX11),
		ForwardX11Trusted: boolPtrFromAttrs(attributes, attrForwardX11Trusted),
		OverVsock:         boolPtrFromAttrs(attributes, attrOverVsock),
	}
}

// Attribute getters for nested objects.
//
// These treat any null, unknown, or absent value as "not set" rather than an
// error — plan JSON carries null/unknown scalars freely.

// attributeString reads a named string attribute, returning "" for absent/null/unknown.
func attributeString(attributes map[string]attr.Value, name string) string {
	value, ok := attributes[name]
	if !ok {
		return ""
	}

	str, isString := value.(types.String)
	if !isString || str.IsNull() || str.IsUnknown() {
		return ""
	}

	return str.ValueString()
}

// attributeBool reads a named bool, returning (false, false) when absent/null/unknown.
func attributeBool(attributes map[string]attr.Value, name string) (bool, bool) {
	value, ok := attributes[name]
	if !ok {
		return false, false
	}

	b, isBool := value.(types.Bool)
	if !isBool || b.IsNull() || b.IsUnknown() {
		return false, false
	}

	return b.ValueBool(), true
}

// boolPtrFromTypes converts a types.Bool to *bool (nil when not set).
func boolPtrFromTypes(b types.Bool) *bool {
	if b.IsNull() || b.IsUnknown() {
		return nil
	}

	v := b.ValueBool()

	return &v
}

// boolPtrFromAttrs reads a named bool attribute, returning nil when absent/null/unknown.
func boolPtrFromAttrs(attributes map[string]attr.Value, name string) *bool {
	v, ok := attributeBool(attributes, name)
	if !ok {
		return nil
	}

	return &v
}

// boolValueFromAttrs reads a named bool attribute, returning false when absent/null/unknown.
func boolValueFromAttrs(attributes map[string]attr.Value, name string) bool {
	v, _ := attributeBool(attributes, name)

	return v
}

// attributeInt reads a named int attribute, returning (0, false) when absent/null/unknown.
func attributeInt(attributes map[string]attr.Value, name string) (int, bool) {
	value, ok := attributes[name]
	if !ok {
		return 0, false
	}

	i, isInt := value.(types.Int64)
	if !isInt || i.IsNull() || i.IsUnknown() {
		return 0, false
	}

	return int(i.ValueInt64()), true
}

// intPtrFromAttrs reads a named int attribute, returning nil when absent/null/unknown.
func intPtrFromAttrs(attributes map[string]attr.Value, name string) *int {
	v, ok := attributeInt(attributes, name)
	if !ok {
		return nil
	}

	return &v
}

// stringPtrFromAttrs reads a named string attribute, returning nil when absent/null/unknown.
func stringPtrFromAttrs(attributes map[string]attr.Value, name string) *string {
	v := attributeString(attributes, name)
	if v == "" {
		return nil
	}

	return &v
}

// uint32PtrFromAttrs reads a named uint attribute (types.Int64 in the schema), returning nil when absent/null/unknown.
func uint32PtrFromAttrs(attributes map[string]attr.Value, name string) *uint32 {
	value, ok := attributes[name]
	if !ok {
		return nil
	}

	i, isInt := value.(types.Int64)
	if !isInt || i.IsNull() || i.IsUnknown() {
		return nil
	}

	raw := i.ValueInt64()
	if raw < 0 || raw > math.MaxUint32 {
		return nil
	}

	v := uint32(raw)

	return &v
}

// intsFromAttrs unpacks a list of ints from a named attribute.
func intsFromAttrs(attributes map[string]attr.Value, name string) []int {
	value, ok := attributes[name]
	if !ok {
		return nil
	}

	list, isList := value.(types.List)
	if !isList || list.IsNull() || list.IsUnknown() {
		return nil
	}

	elements := list.Elements()

	out := make([]int, 0, len(elements))
	for _, element := range elements {
		i, isInt := element.(types.Int64)
		if !isInt || i.IsNull() || i.IsUnknown() {
			return nil
		}

		out = append(out, int(i.ValueInt64()))
	}

	return out
}

// portForwardRangeFromAttrs unpacks a named port range attribute, requiring
// exactly 2 elements (Lima decodes these into a [2]int).
func portForwardRangeFromAttrs(attributes map[string]attr.Value, name string) ([]int, error) {
	values := intsFromAttrs(attributes, name)
	if values == nil {
		return nil, nil
	}

	if len(values) != portForwardRangeElementCount {
		return nil, errInvalidPortForwardRange
	}

	return values, nil
}

// stringsFromAttrs unpacks a list attribute of strings.
func stringsFromAttrs(attributes map[string]attr.Value, name string) []string {
	value, ok := attributes[name]
	if !ok {
		return nil
	}

	list, isList := value.(types.List)
	if !isList {
		return nil
	}

	return stringsFromList(list)
}

// stringsFromList unpacks a types.List of strings.
func stringsFromList(list types.List) []string {
	if list.IsNull() || list.IsUnknown() {
		return nil
	}

	elements := list.Elements()

	out := make([]string, 0, len(elements))
	for _, element := range elements {
		s, isString := element.(types.String)
		if !isString || s.IsNull() || s.IsUnknown() {
			return nil
		}

		out = append(out, s.ValueString())
	}

	return out
}

// stringMapFromMap unpacks a types.Map of strings.
func stringMapFromMap(m types.Map) map[string]string {
	if m.IsNull() || m.IsUnknown() {
		return nil
	}

	elements := m.Elements()
	if len(elements) == 0 {
		return nil
	}

	out := make(map[string]string, len(elements))
	for key, value := range elements {
		s, isString := value.(types.String)
		if !isString || s.IsNull() || s.IsUnknown() {
			return nil
		}

		out[key] = s.ValueString()
	}

	return out
}

// stringMapFromAttrs unpacks a named map attribute.
func stringMapFromAttrs(attributes map[string]attr.Value, name string) map[string]string {
	value, ok := attributes[name]
	if !ok {
		return nil
	}

	m, isMap := value.(types.Map)
	if !isMap || m.IsNull() || m.IsUnknown() {
		return nil
	}

	return stringMapFromMap(m)
}

// FileImageSliceFromList unpacks a list attribute of file images.
func FileImageSliceFromList(value attr.Value) ([]domain.FileImage, error) {
	list, isList := value.(types.List)
	if !isList || list.IsNull() || list.IsUnknown() {
		return nil, nil
	}

	return decodeObjectList(list, errMissingFileImage, func(obj types.Object) (domain.FileImage, error) {
		if obj.IsNull() || obj.IsUnknown() {
			return domain.FileImage{}, errMissingFileImage
		}

		attributes := obj.Attributes()

		location := attributeString(attributes, attrLocation)
		if strings.TrimSpace(location) == "" {
			return domain.FileImage{}, errMissingFileImageLocation
		}

		return domain.FileImage{
			Location: location,
			Arch:     attributeString(attributes, attrArch),
			Digest:   attributeString(attributes, attrDigest),
		}, nil
	})
}

// LifecycleCommand holds the on_create and on_update commands for a lifecycle_command block.
type LifecycleCommand struct {
	OnCreate string
	OnUpdate string
}

// LifecycleCommandFromObject extracts the lifecycle_command from the model.
// Returns nil if the block is null, unknown, or absent.
func LifecycleCommandFromObject(obj types.Object) *LifecycleCommand {
	if obj.IsNull() || obj.IsUnknown() {
		return nil
	}

	attributes := obj.Attributes()
	onCreate := attributeString(attributes, attrOnCreate)
	onUpdate := attributeString(attributes, attrOnUpdate)

	if onCreate == "" && onUpdate == "" {
		return nil
	}

	return &LifecycleCommand{
		OnCreate: onCreate,
		OnUpdate: onUpdate,
	}
}
