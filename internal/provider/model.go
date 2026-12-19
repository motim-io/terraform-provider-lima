package provider

import (
	"fmt"
	"strings"
	"time"

	"github.com/hashicorp/terraform-plugin-framework-timeouts/resource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/motim/terraform-provider-lima/internal/domain"
	"github.com/motim/terraform-provider-lima/internal/helpers"
)

// InstanceModel holds the Terraform-visible state for a lima_instance resource.
// Config attributes are types.* so unknown plan values are handled safely.
type InstanceModel struct {
	ID                    types.String   `tfsdk:"id"`
	Name                  types.String   `tfsdk:"name"`
	Host                  types.String   `tfsdk:"host"`
	Template              types.String   `tfsdk:"template"`
	Config                types.String   `tfsdk:"config"`
	Images                types.List     `tfsdk:"images"`
	CloneFrom             types.String   `tfsdk:"clone_from"`
	CPUs                  types.Int64    `tfsdk:"cpus"`
	Memory                types.String   `tfsdk:"memory"`
	Disk                  types.String   `tfsdk:"disk"`
	VMType                types.String   `tfsdk:"vm_type"`
	MountType             types.String   `tfsdk:"mount_type"`
	Protected             types.Bool     `tfsdk:"protected"`
	Autostart             types.Bool     `tfsdk:"autostart"`
	AutostartCondition    types.String   `tfsdk:"autostart_condition"`
	AutostartKeepAlive    types.Bool     `tfsdk:"autostart_keep_alive"`
	AutostartUser         types.String   `tfsdk:"autostart_user"`
	Running               types.Bool     `tfsdk:"running"`
	Arch                  types.String   `tfsdk:"arch"`
	Timezone              types.String   `tfsdk:"timezone"`
	MinimumLimaVersion    types.String   `tfsdk:"minimum_lima_version"`
	OS                    types.String   `tfsdk:"os"`
	MountInotify          types.Bool     `tfsdk:"mount_inotify"`
	UpgradePackages       types.Bool     `tfsdk:"upgrade_packages"`
	GuestInstallPrefix    types.String   `tfsdk:"guest_install_prefix"`
	PropagateProxyEnv     types.Bool     `tfsdk:"propagate_proxy_env"`
	TPM                   types.Bool     `tfsdk:"tpm"`
	NestedVirtualization  types.Bool     `tfsdk:"nested_virtualization"`
	Plain                 types.Bool     `tfsdk:"plain"`
	Message               types.String   `tfsdk:"message"`
	DNS                   types.List     `tfsdk:"dns"`
	BlockDevices          types.List     `tfsdk:"block_devices"`
	MountTypesUnsupported types.List     `tfsdk:"mount_types_unsupported"`
	Env                   types.Map      `tfsdk:"env"`
	Param                 types.Map      `tfsdk:"param"`
	AdditionalDisks       types.List     `tfsdk:"additional_disks"`
	Mounts                types.List     `tfsdk:"mounts"`
	Firmware              types.Object   `tfsdk:"firmware"`
	Audio                 types.Object   `tfsdk:"audio"`
	Video                 types.Object   `tfsdk:"video"`
	Provision             types.List     `tfsdk:"provision"`
	Containerd            types.Object   `tfsdk:"containerd"`
	Probes                types.List     `tfsdk:"probes"`
	PortForwards          types.List     `tfsdk:"port_forwards"`
	CopyToHost            types.List     `tfsdk:"copy_to_host"`
	Networks              types.List     `tfsdk:"networks"`
	HostResolver          types.Object   `tfsdk:"host_resolver"`
	NetworkOpts           types.Object   `tfsdk:"network_opts"`
	CACerts               types.Object   `tfsdk:"ca_certs"`
	User                  types.Object   `tfsdk:"user"`
	VMOpts                types.Object   `tfsdk:"vm_opts"`
	OsOpts                types.Object   `tfsdk:"os_opts"`
	SSH                   types.Object   `tfsdk:"ssh"`
	ConfigHash            types.String   `tfsdk:"config_hash"`
	Status                types.String   `tfsdk:"status"`
	RawStatus             types.String   `tfsdk:"raw_status"`
	Errors                types.List     `tfsdk:"errors"`
	Hostname              types.String   `tfsdk:"hostname"`
	Dir                   types.String   `tfsdk:"dir"`
	SSHAddress            types.String   `tfsdk:"ssh_address"`
	SSHConfigFile         types.String   `tfsdk:"ssh_config_file"`
	SSHLocalPort          types.Int64    `tfsdk:"ssh_local_port"`
	SSHUser               types.String   `tfsdk:"ssh_user"`
	LimaVersion           types.String   `tfsdk:"lima_version"`
	LifecycleCommand      types.Object   `tfsdk:"lifecycle_command"`
	Timeouts              timeouts.Value `tfsdk:"timeouts"`
}

// DiskModel holds the Terraform-visible state for a lima_disk resource.
type DiskModel struct {
	ID           types.String   `tfsdk:"id"`
	Name         types.String   `tfsdk:"name"`
	Host         types.String   `tfsdk:"host"`
	Size         types.String   `tfsdk:"size"`
	Format       types.String   `tfsdk:"format"`
	Source       types.String   `tfsdk:"source"`
	ActualFormat types.String   `tfsdk:"actual_format"`
	Dir          types.String   `tfsdk:"dir"`
	Instance     types.String   `tfsdk:"instance"`
	InstanceDir  types.String   `tfsdk:"instance_dir"`
	MountPoint   types.String   `tfsdk:"mount_point"`
	FSType       types.String   `tfsdk:"fs_type"`
	Timeouts     timeouts.Value `tfsdk:"timeouts"`
}

// NetworkModel holds the Terraform-visible state for a lima_network resource.
type NetworkModel struct {
	ID        types.String   `tfsdk:"id"`
	Name      types.String   `tfsdk:"name"`
	Host      types.String   `tfsdk:"host"`
	Mode      types.String   `tfsdk:"mode"`
	Gateway   types.String   `tfsdk:"gateway"`
	Interface types.String   `tfsdk:"interface"`
	Netmask   types.String   `tfsdk:"netmask"`
	Timeouts  timeouts.Value `tfsdk:"timeouts"`
}

// SnapshotModel holds the Terraform-visible state for a lima_snapshot resource.
type SnapshotModel struct {
	ID        types.String   `tfsdk:"id"`
	Instance  types.String   `tfsdk:"instance"`
	Host      types.String   `tfsdk:"host"`
	Tag       types.String   `tfsdk:"tag"`
	CreatedAt types.String   `tfsdk:"created_at"`
	Timeouts  timeouts.Value `tfsdk:"timeouts"`
}

// ApplyInstance copies live instance state into the Terraform model.
func (model *InstanceModel) ApplyInstance(inst domain.Instance) {
	model.Status = types.StringValue(normalizeStatus(inst.Status))
	model.RawStatus = types.StringValue(inst.Status)
	model.Errors = types.ListValueMust(types.StringType, stringListValues(inst.Errors))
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
	cfg.AutostartUser = model.AutostartUser.ValueString()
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
