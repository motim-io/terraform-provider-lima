package provider

import "time"

// Schema attribute names shared across resources and data sources.
const (
	attrID               = "id"
	attrName             = "name"
	attrTemplate         = "template"
	attrConfig           = "config"
	attrImages           = "images"
	attrLocation         = "location"
	attrDigest           = "digest"
	attrCPUs             = "cpus"
	attrMemory           = "memory"
	attrDisk             = "disk"
	attrArch             = "arch"
	attrVMType           = "vm_type"
	attrContainerdMode   = "containerd_mode"
	attrMountType        = "mount_type"
	attrNetworkMode      = "network_mode"
	attrProtected        = "protected"
	attrAutostart        = "autostart"
	attrPlain            = "plain"
	attrStatus           = "status"
	attrHostname         = "hostname"
	attrDir              = "dir"
	attrSSHAddress       = "ssh_address"
	attrSSHConfigFile    = "ssh_config_file"
	attrSSHLocalPort     = "ssh_local_port"
	attrMessage          = "message"
	attrSize             = "size"
	attrFormat           = "format"
	attrInstance         = "instance"
	attrInstanceDir      = "instance_dir"
	attrMountPoint       = "mount_point"
	attrFSType           = "fs_type"
	attrMode             = "mode"
	attrGateway          = "gateway"
	attrInterface        = "interface"
	attrNetmask          = "netmask"
	attrVersion          = "version"
	attrLimaHome         = "lima_home"
	attrVMTypes          = "vm_types"
	attrHostOS           = "host_os"
	attrHostArch         = "host_arch"
	attrTemplates        = "templates"
	attrInstances        = "instances"
	attrDisks            = "disks"
	attrNetworks         = "networks"
	attrTotalCount       = "total_count"
	attrLimactlPath      = "limactl_path"
	attrStartTimeoutSecs = "start_timeout_seconds"
	attrTimeoutSecs      = "timeout_seconds"
)

// defaults applied to provider configuration when the user does not set them.
const (
	defaultTimeout       = 20 * time.Minute
	defaultStartTimeout  = 5 * time.Minute
	defaultLimactlPath   = "limactl"
	defaultLimaHomeDir   = ".lima"
	defaultTerraformAddr = "registry.opentofu.org/motim/lima"
)
