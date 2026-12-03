package provider

import (
	"fmt"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/motim/terraform-provider-lima/internal/domain"
	"github.com/motim/terraform-provider-lima/internal/helpers"
)

// InstanceModel holds the Terraform-visible state for a lima_instance resource.
// Config attributes are types.* so unknown plan values are handled safely.
type InstanceModel struct {
	ID             types.String `tfsdk:"id"`
	Name           types.String `tfsdk:"name"`
	Template       types.String `tfsdk:"template"`
	Config         types.String `tfsdk:"config"`
	Images         types.List   `tfsdk:"images"`
	CPUs           types.Int64  `tfsdk:"cpus"`
	Memory         types.String `tfsdk:"memory"`
	Disk           types.String `tfsdk:"disk"`
	Arch           types.String `tfsdk:"arch"`
	VMType         types.String `tfsdk:"vm_type"`
	ContainerdMode types.String `tfsdk:"containerd_mode"`
	MountType      types.String `tfsdk:"mount_type"`
	NetworkMode    types.String `tfsdk:"network_mode"`
	Protected      types.Bool   `tfsdk:"protected"`
	Autostart      types.Bool   `tfsdk:"autostart"`
	Plain          types.Bool   `tfsdk:"plain"`
	Status         types.String `tfsdk:"status"`
	Hostname       types.String `tfsdk:"hostname"`
	Dir            types.String `tfsdk:"dir"`
	SSHAddress     types.String `tfsdk:"ssh_address"`
	SSHConfigFile  types.String `tfsdk:"ssh_config_file"`
	SSHLocalPort   types.Int64  `tfsdk:"ssh_local_port"`
	Message        types.String `tfsdk:"message"`
}

// DiskModel holds the Terraform-visible state for a lima_disk resource.
type DiskModel struct {
	ID          types.String `tfsdk:"id"`
	Name        types.String `tfsdk:"name"`
	Size        types.String `tfsdk:"size"`
	Format      types.String `tfsdk:"format"`
	Dir         types.String `tfsdk:"dir"`
	Instance    types.String `tfsdk:"instance"`
	InstanceDir types.String `tfsdk:"instance_dir"`
	MountPoint  types.String `tfsdk:"mount_point"`
	FSType      types.String `tfsdk:"fs_type"`
}

// NetworkModel holds the Terraform-visible state for a lima_network resource.
type NetworkModel struct {
	ID        types.String `tfsdk:"id"`
	Name      types.String `tfsdk:"name"`
	Mode      types.String `tfsdk:"mode"`
	Gateway   types.String `tfsdk:"gateway"`
	Interface types.String `tfsdk:"interface"`
	Netmask   types.String `tfsdk:"netmask"`
}

// ApplyInstance copies live instance state into the Terraform model.
func (model *InstanceModel) ApplyInstance(inst domain.Instance) {
	model.Status = types.StringValue(inst.Status)
	model.Hostname = types.StringValue(inst.Hostname)
	model.Dir = types.StringValue(inst.Dir)
	model.SSHAddress = types.StringValue(inst.SSHAddress)
	model.SSHConfigFile = types.StringValue(inst.SSHConfigFile)
	model.Message = types.StringValue(inst.Message)
	model.Protected = types.BoolValue(inst.Protected)
	model.ID = types.StringValue(inst.Name)

	if inst.SSHLocalPort != nil {
		model.SSHLocalPort = types.Int64Value(int64(*inst.SSHLocalPort))
	} else {
		model.SSHLocalPort = types.Int64Null()
	}
}

// ApplyDisk copies live disk state into the Terraform model.
func (model *DiskModel) ApplyDisk(disk domain.Disk) {
	model.Dir = types.StringValue(disk.Dir)
	model.Instance = types.StringValue(disk.Instance)
	model.InstanceDir = types.StringValue(disk.InstanceDir)
	model.MountPoint = types.StringValue(disk.MountPoint)
	model.FSType = types.StringValue(disk.FSType)
	model.ID = types.StringValue(disk.Name)

	if disk.Size > 0 {
		model.Size = types.StringValue(helpers.FormatSize(disk.Size))
	}

	if disk.Format != "" {
		model.Format = types.StringValue(string(disk.Format))
	}
}

// ApplyNetwork copies live network state into the Terraform model.
func (model *NetworkModel) ApplyNetwork(net domain.Network) {
	model.Mode = types.StringValue(string(net.Mode))
	model.Gateway = types.StringValue(net.Gateway)
	model.Interface = types.StringValue(net.Interface)
	model.Netmask = types.StringValue(net.Netmask)
	model.ID = types.StringValue(net.Name)
}

// InstanceConfigFromModel converts the Terraform model into a domain.InstanceConfig.
func InstanceConfigFromModel(model InstanceModel) (*domain.InstanceConfig, error) {
	cfg := &domain.InstanceConfig{
		Template:        "",
		Config:          "",
		CPUs:            0,
		Memory:          "",
		Disk:            "",
		Arch:            "",
		VMType:          "",
		MountType:       "",
		ContainerdMode:  "",
		Containerd:      domain.ContainerdConfig{System: nil, User: nil},
		NetworkMode:     "",
		AdditionalDisks: nil,
		Images:          nil,
		Protected:       false,
		Autostart:       false,
		Plain:           false,
	}

	cfg.Template = model.Template.ValueString()
	cfg.Config = model.Config.ValueString()
	cfg.CPUs = int(model.CPUs.ValueInt64())
	cfg.Memory = model.Memory.ValueString()
	cfg.Disk = model.Disk.ValueString()
	cfg.Arch = domain.Arch(model.Arch.ValueString())
	cfg.VMType = domain.InstanceType(model.VMType.ValueString())
	cfg.MountType = domain.MountType(model.MountType.ValueString())
	cfg.ContainerdMode = domain.ContainerdMode(model.ContainerdMode.ValueString())
	cfg.NetworkMode = domain.NetworkMode(model.NetworkMode.ValueString())
	cfg.Protected = model.Protected.ValueBool()
	cfg.Autostart = model.Autostart.ValueBool()
	cfg.Plain = model.Plain.ValueBool()

	if !model.Images.IsNull() && !model.Images.IsUnknown() {
		images, err := ImagesFromList(model.Images)
		if err != nil {
			return nil, fmt.Errorf("invalid images: %w", err)
		}

		cfg.Images = images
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
	arch := attributeString(attributes, attrArch)
	digest := attributeString(attributes, attrDigest)

	if strings.TrimSpace(location) == "" {
		return domain.InstanceImage{}, errMissingImageLocation
	}

	return domain.InstanceImage{
		Location: location,
		Arch:     domain.Arch(arch),
		Digest:   digest,
	}, nil
}

// attributeString reads a named string attribute from an object, returning "" for
// absent, null, or unknown values.
func attributeString(attributes map[string]attr.Value, name string) string {
	value, ok := attributes[name]
	if !ok {
		// coverage: an ObjectValue always carries values for every declared
		// attribute (the framework rejects partial objects), so a missing key is
		// unreachable in practice.
		return ""
	}

	str, isString := value.(types.String)
	if !isString || str.IsNull() || str.IsUnknown() {
		return ""
	}

	return str.ValueString()
}
