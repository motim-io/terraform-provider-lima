package provider

import (
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/motim/terraform-provider-lima/internal/domain"
	"github.com/motim/terraform-provider-lima/internal/helpers"
)

// InstanceModel holds the Terraform-visible state for a lima_instance resource.
// Config attributes are types.* so unknown plan values are handled safely.
type InstanceModel struct {
	ID                    types.String `tfsdk:"id"`
	Name                  types.String `tfsdk:"name"`
	Host                  types.String `tfsdk:"host"`
	Template              types.String `tfsdk:"template"`
	Config                types.String `tfsdk:"config"`
	Images                types.List   `tfsdk:"images"`
	CloneFrom             types.String `tfsdk:"clone_from"`
	CPUs                  types.Int64  `tfsdk:"cpus"`
	Memory                types.String `tfsdk:"memory"`
	Disk                  types.String `tfsdk:"disk"`
	VMType                types.String `tfsdk:"vm_type"`
	MountType             types.String `tfsdk:"mount_type"`
	Protected             types.Bool   `tfsdk:"protected"`
	Autostart             types.Bool   `tfsdk:"autostart"`
	AutostartCondition    types.String `tfsdk:"autostart_condition"`
	AutostartKeepAlive    types.Bool   `tfsdk:"autostart_keep_alive"`
	Running               types.Bool   `tfsdk:"running"`
	Arch                  types.String `tfsdk:"arch"`
	Timezone              types.String `tfsdk:"timezone"`
	MinimumLimaVersion    types.String `tfsdk:"minimum_lima_version"`
	OS                    types.String `tfsdk:"os"`
	MountInotify          types.Bool   `tfsdk:"mount_inotify"`
	UpgradePackages       types.Bool   `tfsdk:"upgrade_packages"`
	GuestInstallPrefix    types.String `tfsdk:"guest_install_prefix"`
	PropagateProxyEnv     types.Bool   `tfsdk:"propagate_proxy_env"`
	TPM                   types.Bool   `tfsdk:"tpm"`
	NestedVirtualization  types.Bool   `tfsdk:"nested_virtualization"`
	Plain                 types.Bool   `tfsdk:"plain"`
	Message               types.String `tfsdk:"message"`
	DNS                   types.List   `tfsdk:"dns"`
	BlockDevices          types.List   `tfsdk:"block_devices"`
	MountTypesUnsupported types.List   `tfsdk:"mount_types_unsupported"`
	Env                   types.Map    `tfsdk:"env"`
	Param                 types.Map    `tfsdk:"param"`
	AdditionalDisks       types.List   `tfsdk:"additional_disks"`
	Mounts                types.List   `tfsdk:"mounts"`
	Firmware              types.Object `tfsdk:"firmware"`
	Audio                 types.Object `tfsdk:"audio"`
	Video                 types.Object `tfsdk:"video"`
	Provision             types.List   `tfsdk:"provision"`
	Containerd            types.Object `tfsdk:"containerd"`
	Probes                types.List   `tfsdk:"probes"`
	PortForwards          types.List   `tfsdk:"port_forwards"`
	CopyToHost            types.List   `tfsdk:"copy_to_host"`
	Networks              types.List   `tfsdk:"networks"`
	HostResolver          types.Object `tfsdk:"host_resolver"`
	NetworkOpts           types.Object `tfsdk:"network_opts"`
	CACerts               types.Object `tfsdk:"ca_certs"`
	User                  types.Object `tfsdk:"user"`
	VMOpts                types.Object `tfsdk:"vm_opts"`
	OsOpts                types.Object `tfsdk:"os_opts"`
	SSH                   types.Object `tfsdk:"ssh"`
	Status                types.String `tfsdk:"status"`
	Hostname              types.String `tfsdk:"hostname"`
	Dir                   types.String `tfsdk:"dir"`
	SSHAddress            types.String `tfsdk:"ssh_address"`
	SSHConfigFile         types.String `tfsdk:"ssh_config_file"`
	SSHLocalPort          types.Int64  `tfsdk:"ssh_local_port"`
	SSHUser               types.String `tfsdk:"ssh_user"`
	LimaVersion           types.String `tfsdk:"lima_version"`
	LifecycleCommand      types.Object `tfsdk:"lifecycle_command"`
}

// DiskModel holds the Terraform-visible state for a lima_disk resource.
type DiskModel struct {
	ID           types.String `tfsdk:"id"`
	Name         types.String `tfsdk:"name"`
	Host         types.String `tfsdk:"host"`
	Size         types.String `tfsdk:"size"`
	Format       types.String `tfsdk:"format"`
	Source       types.String `tfsdk:"source"`
	ActualFormat types.String `tfsdk:"actual_format"`
	Dir          types.String `tfsdk:"dir"`
	Instance     types.String `tfsdk:"instance"`
	InstanceDir  types.String `tfsdk:"instance_dir"`
	MountPoint   types.String `tfsdk:"mount_point"`
	FSType       types.String `tfsdk:"fs_type"`
}

// NetworkModel holds the Terraform-visible state for a lima_network resource.
type NetworkModel struct {
	ID        types.String `tfsdk:"id"`
	Name      types.String `tfsdk:"name"`
	Host      types.String `tfsdk:"host"`
	Mode      types.String `tfsdk:"mode"`
	Gateway   types.String `tfsdk:"gateway"`
	Interface types.String `tfsdk:"interface"`
	Netmask   types.String `tfsdk:"netmask"`
}

// SnapshotModel holds the Terraform-visible state for a lima_snapshot resource.
type SnapshotModel struct {
	ID        types.String `tfsdk:"id"`
	Instance  types.String `tfsdk:"instance"`
	Host      types.String `tfsdk:"host"`
	Tag       types.String `tfsdk:"tag"`
	CreatedAt types.String `tfsdk:"created_at"`
}

// ApplyInstance copies live instance state into the Terraform model.
func (model *InstanceModel) ApplyInstance(inst domain.Instance) {
	model.Status = types.StringValue(inst.Status)
	model.Running = types.BoolValue(strings.EqualFold(inst.Status, statusRunning))
	model.Hostname = types.StringValue(inst.Hostname)
	model.Dir = types.StringValue(inst.Dir)
	model.SSHAddress = types.StringValue(inst.SSHAddress)

	model.SSHConfigFile = types.StringValue(inst.SSHConfigFile)
	if model.Message.IsNull() || model.Message.IsUnknown() {
		model.Message = types.StringValue(inst.Message)
	}
	// A raw configured message is kept as-is: Lima renders it into inst.Message.
	model.Protected = types.BoolValue(inst.Protected)
	model.LimaVersion = types.StringValue(inst.LimaVersion)
	model.ID = types.StringValue(qualifyResourceID(hostFromModel(model.Host), inst.Name))

	// ssh_user comes from the defaulted config Lima reports with the instance
	// (config.user.name); an absent or unparseable config leaves it null.
	if view, ok := parseConfigView(inst); ok && view.User != nil {
		model.SSHUser = types.StringValue(view.User.Name)
	} else {
		model.SSHUser = types.StringNull()
	}

	if inst.SSHLocalPort != nil {
		model.SSHLocalPort = types.Int64Value(int64(*inst.SSHLocalPort))
	} else {
		model.SSHLocalPort = types.Int64Null()
	}
}

// ApplyDisk copies live disk state into the Terraform model.
//
// Format records the user's declaration and is NEVER overwritten by the live
// value: on vz hosts Lima converts qcow2 → raw, and overwriting the declared
// format would diverge from the configuration and force a RequiresReplace
// plan that destroys the disk content. The live format goes to ActualFormat.
// When the user declared no format, Format stays null (null config vs null
// state produces no diff), and ActualFormat carries the live value.
func (model *DiskModel) ApplyDisk(disk domain.Disk) {
	model.Dir = types.StringValue(disk.Dir)
	model.Instance = types.StringValue(disk.Instance)
	model.InstanceDir = types.StringValue(disk.InstanceDir)
	model.MountPoint = types.StringValue(disk.MountPoint)
	model.FSType = types.StringValue(disk.FSType)
	model.ID = types.StringValue(qualifyResourceID(hostFromModel(model.Host), disk.Name))

	if disk.Size > 0 {
		model.Size = types.StringValue(helpers.FormatSize(disk.Size))
	}

	if disk.Format != "" {
		model.ActualFormat = types.StringValue(string(disk.Format))
	}
}

// ApplyNetwork copies live network state into the Terraform model.
func (model *NetworkModel) ApplyNetwork(net domain.Network) {
	model.Mode = types.StringValue(string(net.Mode))
	model.Gateway = types.StringValue(net.Gateway)
	model.Interface = types.StringValue(net.Interface)
	model.Netmask = types.StringValue(net.Netmask)
	model.ID = types.StringValue(qualifyResourceID(hostFromModel(model.Host), net.Name))
}

// ApplySnapshot copies live snapshot state into the Terraform model.
func (model *SnapshotModel) ApplySnapshot(snap domain.Snapshot) {
	model.ID = types.StringValue(qualifyResourceID(hostFromModel(model.Host), snap.ID))
	model.Tag = types.StringValue(snap.Tag)

	if snap.CreatedAt != nil {
		model.CreatedAt = types.StringValue(snap.CreatedAt.Format(time.RFC3339))
	} else {
		model.CreatedAt = types.StringNull()
	}
}

// portForwardRangeElementCount is the number of elements a port-forward range must have.
const portForwardRangeElementCount = 2

// InstanceConfigFromModel converts the Terraform model into a domain.InstanceConfig.
func InstanceConfigFromModel(model InstanceModel) (*domain.InstanceConfig, error) {
	cfg := new(domain.InstanceConfig)

	applyScalarInstanceFields(model, cfg)

	err := applyImageInstanceFields(model, cfg)
	if err != nil {
		return nil, err
	}

	err = applyListInstanceFields(model, cfg)
	if err != nil {
		return nil, err
	}

	err = applyNestedInstanceFields(model, cfg)
	if err != nil {
		return nil, err
	}

	return validateInstanceConfig(cfg)
}

// applyScalarInstanceFields copies flat scalar/map fields into cfg.
func applyScalarInstanceFields(model InstanceModel, cfg *domain.InstanceConfig) {
	cfg.Template = model.Template.ValueString()
	cfg.Config = model.Config.ValueString()
	cfg.CloneFrom = model.CloneFrom.ValueString()
	cfg.CPUs = int(model.CPUs.ValueInt64())
	cfg.Memory = model.Memory.ValueString()
	cfg.Disk = model.Disk.ValueString()
	cfg.Arch = domain.Arch(model.Arch.ValueString())
	cfg.VMType = domain.InstanceType(model.VMType.ValueString())
	cfg.MountType = domain.MountType(model.MountType.ValueString())
	cfg.Plain = boolPtrFromTypes(model.Plain)
	cfg.TimeZone = model.Timezone.ValueString()
	cfg.MinimumLimaVersion = model.MinimumLimaVersion.ValueString()
	cfg.OS = model.OS.ValueString()
	cfg.MountInotify = boolPtrFromTypes(model.MountInotify)
	cfg.UpgradePackages = boolPtrFromTypes(model.UpgradePackages)
	cfg.GuestInstallPrefix = model.GuestInstallPrefix.ValueString()
	cfg.PropagateProxyEnv = boolPtrFromTypes(model.PropagateProxyEnv)
	cfg.TPM = boolPtrFromTypes(model.TPM)
	cfg.NestedVirtualization = boolPtrFromTypes(model.NestedVirtualization)
	cfg.Message = model.Message.ValueString()
	cfg.DNS = stringsFromList(model.DNS)
	cfg.BlockDevices = stringsFromList(model.BlockDevices)
	cfg.MountTypesUnsupported = stringsFromList(model.MountTypesUnsupported)
	cfg.Env = stringMapFromMap(model.Env)
	cfg.Param = stringMapFromMap(model.Param)
	cfg.Protected = knownBool(model.Protected) && model.Protected.ValueBool()
	cfg.Autostart = knownBool(model.Autostart) && model.Autostart.ValueBool()
	cfg.AutostartCondition = model.AutostartCondition.ValueString()
	cfg.AutostartKeepAlive = boolPtrFromTypes(model.AutostartKeepAlive)
}

// applyImageInstanceFields decodes the images, additional disks, and mounts sections.
func applyImageInstanceFields(model InstanceModel, cfg *domain.InstanceConfig) error {
	images, err := ImagesFromList(model.Images)
	if err != nil {
		return fmt.Errorf("invalid images: %w", err)
	}

	cfg.Images = images

	cfg.AdditionalDisks, err = AdditionalDisksFromList(model.AdditionalDisks)
	if err != nil {
		return fmt.Errorf("invalid additional_disks: %w", err)
	}

	cfg.Mounts, err = MountsFromList(model.Mounts)
	if err != nil {
		return fmt.Errorf("invalid mounts: %w", err)
	}

	return nil
}

// applyListInstanceFields decodes the provision, probes, port forwards, copy-to-host, and networks sections.
func applyListInstanceFields(model InstanceModel, cfg *domain.InstanceConfig) error {
	var err error

	cfg.Provision, err = ProvisionFromList(model.Provision)
	if err != nil {
		return fmt.Errorf("invalid provision: %w", err)
	}

	cfg.Probes, err = ProbesFromList(model.Probes)
	if err != nil {
		return fmt.Errorf("invalid probes: %w", err)
	}

	cfg.PortForwards, err = PortForwardsFromList(model.PortForwards)
	if err != nil {
		return fmt.Errorf("invalid port_forwards: %w", err)
	}

	cfg.CopyToHost, err = CopyToHostFromList(model.CopyToHost)
	if err != nil {
		return fmt.Errorf("invalid copy_to_host: %w", err)
	}

	cfg.Networks, err = NetworksFromList(model.Networks)
	if err != nil {
		return fmt.Errorf("invalid networks: %w", err)
	}

	return nil
}

// applyNestedInstanceFields decodes firmware, audio, video, containerd, host resolver,
// network opts, CA certificates, user, VM opts, os opts, and SSH sections.
func applyNestedInstanceFields(model InstanceModel, cfg *domain.InstanceConfig) error {
	cfg.Audio = AudioFromObject(model.Audio)
	cfg.Video = VideoFromObject(model.Video)

	err := applyPresenceDecodedFields(model, cfg)
	if err != nil {
		return err
	}

	cfg.HostResolver = HostResolverFromObject(model.HostResolver)
	cfg.NetworkOpts = NetworkOptsFromObject(model.NetworkOpts)
	cfg.CACertificates = CACertificatesFromObject(model.CACerts)
	cfg.User = UserFromObject(model.User)
	cfg.VMOpts = VMOptsFromObject(model.VMOpts)
	cfg.SSH = SSHFromObject(model.SSH)

	return nil
}

// applyPresenceDecodedFields decodes the sections that require an explicit
// null check (firmware, containerd, os_opts), normalising empty shapes to nil.
func applyPresenceDecodedFields(model InstanceModel, cfg *domain.InstanceConfig) error {
	err := applyFirmwareSection(model, cfg)
	if err != nil {
		return err
	}

	err = applyContainerdSection(model, cfg)
	if err != nil {
		return err
	}

	err = applyOsOptsSection(model, cfg)
	if err != nil {
		return err
	}

	return nil
}

// applyFirmwareSection decodes the firmware block when configured.
func applyFirmwareSection(model InstanceModel, cfg *domain.InstanceConfig) error {
	if model.Firmware.IsNull() || model.Firmware.IsUnknown() {
		return nil
	}

	firmware, err := FirmwareFromObject(model.Firmware)
	if err != nil {
		return fmt.Errorf("invalid firmware: %w", err)
	}

	if firmware.LegacyBIOS != nil || len(firmware.Images) > 0 {
		cfg.Firmware = firmware
	}

	return nil
}

// applyContainerdSection decodes the containerd block when configured.
func applyContainerdSection(model InstanceModel, cfg *domain.InstanceConfig) error {
	if model.Containerd.IsNull() || model.Containerd.IsUnknown() {
		return nil
	}

	containerd, err := ContainerdFromObject(model.Containerd)
	if err != nil {
		return fmt.Errorf("invalid containerd: %w", err)
	}

	if containerd.System != nil || containerd.User != nil || len(containerd.Archives) > 0 {
		cfg.Containerd = containerd
	}

	return nil
}

// applyOsOptsSection decodes the os_opts block when configured.
func applyOsOptsSection(model InstanceModel, cfg *domain.InstanceConfig) error {
	if model.OsOpts.IsNull() || model.OsOpts.IsUnknown() {
		return nil
	}

	osOpts, err := OsOptsFromObject(model.OsOpts)
	if err != nil {
		return fmt.Errorf("invalid os_opts: %w", err)
	}

	if osOpts.Darwin != nil || osOpts.Windows != nil {
		cfg.OsOpts = osOpts
	}

	return nil
}

// validateInstanceConfig enforces the source rules for the decoded config.
func validateInstanceConfig(cfg *domain.InstanceConfig) (*domain.InstanceConfig, error) {
	// clone_from is mutually exclusive with template, config, and images.
	if cfg.CloneFrom != "" {
		if cfg.Template != "" || cfg.Config != "" || len(cfg.Images) > 0 {
			return nil, errCloneFromConflict
		}

		return cfg, nil
	}

	if cfg.Template == "" && cfg.Config == "" && len(cfg.Images) == 0 {
		return nil, errNoInstanceSource
	}

	if cfg.Template != "" && len(cfg.Images) > 0 {
		return nil, errTemplateImagesConflict
	}

	return cfg, nil
}

// ImagesFromList unpacks a types.List of image objects into lima image configs.
func ImagesFromList(list types.List) ([]domain.InstanceImage, error) {
	if list.IsNull() || list.IsUnknown() {
		return nil, nil
	}

	elements := list.Elements()
	images := make([]domain.InstanceImage, 0, len(elements))

	for _, element := range elements {
		image, err := imageFromElement(element)
		if err != nil {
			return nil, err
		}

		images = append(images, image)
	}

	return images, nil
}

// imageFromElement converts a single list element into a lima image config.
func imageFromElement(element attr.Value) (domain.InstanceImage, error) {
	obj, isObject := element.(types.Object)
	if !isObject {
		return domain.InstanceImage{}, errNotImageObject
	}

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

// nestedObject is the shared entry point for a single nested object attribute.
// It returns (attrs, true) when the user configured an object, (nil, false) when not.
func nestedObject(parent map[string]attr.Value, key string) (map[string]attr.Value, bool) {
	return nestedObjectAttrs(parent, key)
}

// AdditionalDisksFromList unpacks a types.List of additional disk objects.
func AdditionalDisksFromList(list types.List) ([]domain.AdditionalDisk, error) {
	if list.IsNull() || list.IsUnknown() {
		return nil, nil
	}

	elements := list.Elements()
	disks := make([]domain.AdditionalDisk, 0, len(elements))

	for _, element := range elements {
		obj, isObject := element.(types.Object)
		if !isObject || obj.IsNull() || obj.IsUnknown() {
			return nil, errMissingAdditionalDisk
		}

		attributes := obj.Attributes()

		name := attributeString(attributes, attrName)
		if strings.TrimSpace(name) == "" {
			return nil, errMissingAdditionalDiskName
		}

		disk := domain.AdditionalDisk{
			Name:       name,
			Format:     boolPtrFromAttrs(attributes, attrFormat),
			FSType:     stringPtrFromAttrs(attributes, attrFSType),
			FSArgs:     stringsFromAttrs(attributes, attrFSArgs),
			Mount:      boolPtrFromAttrs(attributes, attrMount),
			MountPoint: stringPtrFromAttrs(attributes, attrMountPoint),
		}

		disks = append(disks, disk)
	}

	return disks, nil
}

// MountsFromList unpacks a types.List of mount objects.
func MountsFromList(list types.List) ([]domain.MountShape, error) {
	if list.IsNull() || list.IsUnknown() {
		return nil, nil
	}

	elements := list.Elements()
	mounts := make([]domain.MountShape, 0, len(elements))

	for _, element := range elements {
		mount, err := mountFromElement(element)
		if err != nil {
			return nil, err
		}

		mounts = append(mounts, mount)
	}

	return mounts, nil
}

// mountFromElement converts a single list element into a mount shape.
func mountFromElement(element attr.Value) (domain.MountShape, error) {
	obj, isObject := element.(types.Object)
	if !isObject || obj.IsNull() || obj.IsUnknown() {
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

	if sshfsAttrs, ok := nestedObject(attributes, attrSSHFS); ok {
		mount.SSHFS = &domain.SSHFSShape{
			Cache:          boolPtrFromAttrs(sshfsAttrs, attrCache),
			FollowSymlinks: boolPtrFromAttrs(sshfsAttrs, attrFollowSymlinks),
			SFTPDriver:     stringPtrFromAttrs(sshfsAttrs, attrSFTPDriver),
		}
	}

	if ninepAttrs, ok := nestedObject(attributes, attrNineP); ok {
		mount.NineP = &domain.NinePShape{
			SecurityModel:   stringPtrFromAttrs(ninepAttrs, attrSecurityModel),
			ProtocolVersion: stringPtrFromAttrs(ninepAttrs, attrProtocolVersion),
			Msize:           stringPtrFromAttrs(ninepAttrs, attrMsize),
			Cache:           stringPtrFromAttrs(ninepAttrs, attrCache),
		}
	}

	if virtiofsAttrs, ok := nestedObject(attributes, attrVirtiofs); ok {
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
	elements := list.Elements()
	images := make([]domain.FirmwareImage, 0, len(elements))

	for _, element := range elements {
		obj, isObject := element.(types.Object)
		if !isObject || obj.IsNull() || obj.IsUnknown() {
			return nil, errMissingFirmwareImage
		}

		attributes := obj.Attributes()

		location := attributeString(attributes, attrLocation)
		if strings.TrimSpace(location) == "" {
			return nil, errMissingFirmwareImageLocation
		}

		images = append(images, domain.FirmwareImage{
			Location: location,
			Arch:     attributeString(attributes, attrArch),
			Digest:   attributeString(attributes, attrDigest),
			VMType:   attributeString(attributes, attrVMType),
		})
	}

	return images, nil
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

	if vncAttrs, ok := nestedObject(attributes, attrVNC); ok {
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
	if list.IsNull() || list.IsUnknown() {
		return nil, nil
	}

	elements := list.Elements()
	provisions := make([]domain.ProvisionShape, 0, len(elements))

	for _, element := range elements {
		obj, isObject := element.(types.Object)
		if !isObject || obj.IsNull() || obj.IsUnknown() {
			return nil, errMissingProvision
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

		if fileAttrs, ok := nestedObject(attributes, attrFile); ok {
			provision.File = provisionFileFromAttrs(fileAttrs)
		}

		provisions = append(provisions, provision)
	}

	return provisions, nil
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
	if list.IsNull() || list.IsUnknown() {
		return nil, nil
	}

	elements := list.Elements()
	probes := make([]domain.ProbeShape, 0, len(elements))

	for _, element := range elements {
		obj, isObject := element.(types.Object)
		if !isObject || obj.IsNull() || obj.IsUnknown() {
			return nil, errMissingProbe
		}

		attributes := obj.Attributes()
		probe := domain.ProbeShape{
			File:        nil,
			Mode:        attributeString(attributes, attrMode),
			Description: attributeString(attributes, attrDescription),
			Script:      stringPtrFromAttrs(attributes, attrScript),
			Hint:        attributeString(attributes, attrHint),
		}

		if fileAttrs, ok := nestedObject(attributes, attrFile); ok {
			probe.File = provisionFileFromAttrs(fileAttrs)
		}

		probes = append(probes, probe)
	}

	return probes, nil
}

// PortForwardsFromList unpacks a types.List of port forward objects.
func PortForwardsFromList(list types.List) ([]domain.PortForwardShape, error) {
	if list.IsNull() || list.IsUnknown() {
		return nil, nil
	}

	elements := list.Elements()
	forwards := make([]domain.PortForwardShape, 0, len(elements))

	for _, element := range elements {
		obj, isObject := element.(types.Object)
		if !isObject || obj.IsNull() || obj.IsUnknown() {
			return nil, errMissingPortForward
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
			return nil, err
		}

		hostRange, err := portForwardRangeFromAttrs(attributes, attrHostPortRange)
		if err != nil {
			return nil, err
		}

		forward.GuestPortRange = guestRange
		forward.HostPortRange = hostRange

		forwards = append(forwards, forward)
	}

	return forwards, nil
}

// CopyToHostFromList unpacks a types.List of copy-to-host objects.
func CopyToHostFromList(list types.List) ([]domain.CopyToHostShape, error) {
	if list.IsNull() || list.IsUnknown() {
		return nil, nil
	}

	elements := list.Elements()
	copies := make([]domain.CopyToHostShape, 0, len(elements))

	for _, element := range elements {
		obj, isObject := element.(types.Object)
		if !isObject || obj.IsNull() || obj.IsUnknown() {
			return nil, errMissingCopyToHost
		}

		attributes := obj.Attributes()
		copies = append(copies, domain.CopyToHostShape{
			Guest:         attributeString(attributes, attrGuest),
			Host:          attributeString(attributes, attrHost),
			SkipIfMissing: boolValueFromAttrs(attributes, attrSkipIfMissing),
			DeleteOnStop:  boolValueFromAttrs(attributes, attrDeleteOnStop),
		})
	}

	return copies, nil
}

// NetworksFromList unpacks a types.List of network objects.
// The schema attribute `name` becomes the lima network reference (YAML `lima:`).
func NetworksFromList(list types.List) ([]domain.InstanceNetwork, error) {
	if list.IsNull() || list.IsUnknown() {
		return nil, nil
	}

	elements := list.Elements()
	networks := make([]domain.InstanceNetwork, 0, len(elements))

	for _, element := range elements {
		obj, isObject := element.(types.Object)
		if !isObject || obj.IsNull() || obj.IsUnknown() {
			return nil, errMissingNetwork
		}

		attributes := obj.Attributes()

		name := attributeString(attributes, attrName)
		if strings.TrimSpace(name) == "" {
			return nil, errMissingNetworkName
		}

		networks = append(networks, domain.InstanceNetwork{
			Lima:       name,
			Socket:     attributeString(attributes, attrSocket),
			VZNAT:      boolPtrFromAttrs(attributes, attrVZNAT),
			MACAddress: attributeString(attributes, attrMACAddress),
			Interface:  attributeString(attributes, attrInterface),
			Metric:     uint32PtrFromAttrs(attributes, attrMetric),
		})
	}

	return networks, nil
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

	if qemuAttrs, ok := nestedObject(attributes, attrQEMU); ok {
		vmOpts.QEMU = &domain.QEMUOptsShape{
			MinimumVersion: stringPtrFromAttrs(qemuAttrs, attrMinimumVersion),
			CPUType:        stringMapFromAttrs(qemuAttrs, attrCPUType),
		}
	}

	if vzAttrs, ok := nestedObject(attributes, attrVZ); ok {
		vzOptions := &domain.VZOptsShape{
			DiskImageFormat: stringPtrFromAttrs(vzAttrs, attrDiskImageFormat),
			Rosetta:         nil,
		}

		if rosettaAttrs, ok := nestedObject(vzAttrs, attrRosetta); ok {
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

	if darwinAttrs, ok := nestedObject(attributes, attrDarwin); ok {
		osOpts.Darwin = &domain.DarwinOptsShape{
			SuppressFirstLoginSetup:      boolPtrFromAttrs(darwinAttrs, attrSuppressFirstLogin),
			SuppressFirstLoginSetupPlist: stringPtrFromAttrs(darwinAttrs, attrSuppressFirstLoginPlist),
		}
	}

	if windowsAttrs, ok := nestedObject(attributes, attrWindows); ok {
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
	if !isList || list.IsNull() || list.IsUnknown() {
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

	elements := list.Elements()
	images := make([]domain.FileImage, 0, len(elements))

	for _, element := range elements {
		obj, isObject := element.(types.Object)
		if !isObject || obj.IsNull() || obj.IsUnknown() {
			return nil, errMissingFileImage
		}

		attributes := obj.Attributes()

		location := attributeString(attributes, attrLocation)
		if strings.TrimSpace(location) == "" {
			return nil, errMissingFileImageLocation
		}

		images = append(images, domain.FileImage{
			Location: location,
			Arch:     attributeString(attributes, attrArch),
			Digest:   attributeString(attributes, attrDigest),
		})
	}

	return images, nil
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
