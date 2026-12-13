package provider

import (
	"regexp"
	"time"

	"github.com/motim/terraform-provider-lima/internal/domain"
)

// Schema attribute names shared across resources and data sources.
const (
	attrID          = "id"
	attrName        = "name"
	attrTemplate    = "template"
	attrConfig      = "config"
	attrImages      = "images"
	attrCloneFrom   = "clone_from"
	attrLocation    = "location"
	attrArch        = "arch"
	attrDigest      = "digest"
	attrVariant     = "variant"
	attrArchVariant = "arch_variant"
	attrKernel      = "kernel"
	attrInitrd      = "initrd"
	attrCmdline     = "cmdline"
	// additional_disks.
	attrFormat     = "format"
	attrFSType     = "fs_type"
	attrFSArgs     = "fs_args"
	attrMount      = "mount"
	attrMountPoint = "mount_point"
	// mounts.
	attrWritable        = "writable"
	attrSSHFS           = "sshfs"
	attrCache           = "cache"
	attrFollowSymlinks  = "follow_symlinks"
	attrSFTPDriver      = "sftp_driver"
	attrNineP           = "ninep"
	attrSecurityModel   = "security_model"
	attrProtocolVersion = "protocol_version"
	attrMsize           = "msize"
	attrVirtiofs        = "virtiofs"
	attrQueueSize       = "queue_size"
	// firmware.
	attrLegacyBIOS = "legacy_bios"
	// audio.
	attrDevice     = "device"
	attrInterface  = "interface"
	attrMicrophone = "microphone"
	// video.
	attrDisplay = "display"
	attrVNC     = "vnc"
	// provision.
	attrMode           = "mode"
	attrSkipDefaultDep = "skip_default_dependency_resolution"
	attrScript         = "script"
	attrFile           = "file"
	attrURL            = "url"
	attrContent        = "content"
	attrOverwrite      = "overwrite"
	attrOwner          = "owner"
	attrPath           = "path"
	attrPermissions    = "permissions"
	attrExpression     = "expression"
	// containerd.
	attrSystem   = "system"
	attrUser     = "user"
	attrArchives = "archives"
	// probes.
	attrDescription = "description"
	attrHint        = "hint"
	// port_forwards.
	attrGuestPort       = "guest_port"
	attrHostPort        = "host_port"
	attrProto           = "proto"
	attrGuestIP         = "guest_ip"
	attrHostIP          = "host_ip"
	attrGuestIPMustZero = "guest_ip_must_be_zero"
	attrGuestPortRange  = "guest_port_range"
	attrHostPortRange   = "host_port_range"
	attrGuestSocket     = "guest_socket"
	attrHostSocket      = "host_socket"
	attrReverse         = "reverse"
	attrIgnore          = "ignore"
	attrStatic          = "static"
	// copy_to_host.
	attrGuest         = "guest"
	attrHost          = "host"
	attrSkipIfMissing = "skip_if_missing"
	attrDeleteOnStop  = "delete_on_stop"
	// networks.
	attrSocket     = "socket"
	attrVZNAT      = "vz_nat"
	attrMACAddress = "mac_address"
	attrMetric     = "metric"
	// host_resolver.
	attrEnabled = "enabled"
	attrIPv6    = "ipv6"
	attrHosts   = "hosts"
	// network_opts.
	attrHostLoopback = "host_loopback"
	// ca_certs.
	attrRemoveDefaults = "remove_defaults"
	attrFiles          = "files"
	attrCerts          = "certs"
	// user.
	attrComment          = "comment"
	attrHome             = "home"
	attrShell            = "shell"
	attrUID              = "uid"
	attrPasswordlessSudo = "passwordless_sudo"
	// vm_opts.
	attrQEMU            = "qemu"
	attrMinimumVersion  = "minimum_version"
	attrCPUType         = "cpu_type"
	attrVZ              = "vz"
	attrRosetta         = "rosetta"
	attrBinFmt          = "binfmt"
	attrDiskImageFormat = "disk_image_format"
	// os_opts.
	attrDarwin                  = "darwin"
	attrSuppressFirstLogin      = "suppress_first_login_setup"
	attrSuppressFirstLoginPlist = "suppress_first_login_setup_plist"
	attrWindows                 = "windows"
	attrVirtioWin               = "virtio_win"
	// ssh.
	attrLocalPort         = "local_port"
	attrLoadDotSSHPubKeys = "load_dot_ssh_pub_keys"
	attrForwardAgent      = "forward_agent"
	attrForwardX11        = "forward_x11"
	attrForwardX11Trusted = "forward_x11_trusted"
	attrOverVsock         = "over_vsock"
	// top-level.
	attrCPUs                  = "cpus"
	attrMemory                = "memory"
	attrDisk                  = "disk"
	attrVMType                = "vm_type"
	attrMountType             = "mount_type"
	attrTimezone              = "timezone"
	attrMinimumLimaVersion    = "minimum_lima_version"
	attrOS                    = "os"
	attrMountInotify          = "mount_inotify"
	attrUpgradePackages       = "upgrade_packages"
	attrGuestInstallPrefix    = "guest_install_prefix"
	attrPropagateProxyEnv     = "propagate_proxy_env"
	attrTPM                   = "tpm"
	attrNestedVirtualization  = "nested_virtualization"
	attrPlain                 = "plain"
	attrMessage               = "message"
	attrErrors                = "errors"
	attrProtected             = "protected"
	attrAutostart             = "autostart"
	attrAutostartCondition    = "autostart_condition"
	attrAutostartKeepAlive    = "autostart_keep_alive"
	attrAutostartUser         = "autostart_user"
	attrRunning               = "running"
	attrStatus                = "status"
	attrRawStatus             = "raw_status"
	attrConfigHash            = "config_hash"
	attrHostname              = "hostname"
	attrDir                   = "dir"
	attrSSHAddress            = "ssh_address"
	attrSSHConfigFile         = "ssh_config_file"
	attrSSHLocalPort          = "ssh_local_port"
	attrSSHUser               = "ssh_user"
	attrLimaVersion           = "lima_version"
	attrDNS                   = "dns"
	attrEnv                   = "env"
	attrParam                 = "param"
	attrBlockDevices          = "block_devices"
	attrMountTypesUnsupported = "mount_types_unsupported"
	attrAdditionalDisks       = "additional_disks"
	attrMounts                = "mounts"
	attrFirmware              = "firmware"
	attrAudio                 = "audio"
	attrVideo                 = "video"
	attrProvision             = "provision"
	attrContainerd            = "containerd"
	attrProbes                = "probes"
	attrPortForwards          = "port_forwards"
	attrCopyToHost            = "copy_to_host"
	attrNetworks              = "networks"
	attrHostResolver          = "host_resolver"
	attrNetworkOpts           = "network_opts"
	attrCACerts               = "ca_certs"
	attrUserAccount           = "user"
	attrVMOpts                = "vm_opts"
	attrOsOpts                = "os_opts"
	attrSSH                   = "ssh"
	attrLifecycleCommand      = "lifecycle_command"
	attrOnCreate              = "on_create"
	attrOnUpdate              = "on_update"
	// disk/network resource.
	attrSize             = "size"
	attrActualFormat     = "actual_format"
	attrSource           = "source"
	attrInstance         = "instance"
	attrInstanceDir      = "instance_dir"
	attrGateway          = "gateway"
	attrNetmask          = "netmask"
	attrVersion          = "version"
	attrLimaHome         = "lima_home"
	attrVMTypes          = "vm_types"
	attrHostOS           = "host_os"
	attrHostArch         = "host_arch"
	attrTemplates        = "templates"
	attrNamePrefix       = "name_prefix"
	attrIncludeInternal  = "include_internal"
	attrMovingTarget     = "moving_target"
	attrInstances        = "instances"
	attrDisks            = "disks"
	attrTotalCount       = "total_count"
	attrNames            = "names"
	attrRemoteNames      = "remote_names"
	attrLimactlPath      = "limactl_path"
	attrSSHPath          = "ssh_path"
	attrPort             = "port"
	attrIdentityFile     = "identity_file"
	attrStartTimeoutSecs = "start_timeout_seconds"
	attrTimeoutSecs      = "timeout_seconds"
	attrDefaultTimeout   = "default_timeout"
	attrTimeouts         = "timeouts"
	attrEnvironment      = "environment"
	// snapshot resource.
	attrTag       = "tag"
	attrCreatedAt = "created_at"
)

// statusRunning is the Lima instance status value reported while the VM is up,
// owned by domain (single source of truth for the wire vocabulary).
const statusRunning = domain.StatusRunning

// templateExprMarker marks Go template expressions in declared string fields
// (e.g. mount locations). Lima executes them at load, so comparing the
// rendered value against the declared expression is unreliable: entries
// containing the marker are never reconciled.
const templateExprMarker = "{{"

// summaryInvalidProviderConfig is the diagnostic summary for invalid
// provider configuration (bad hosts, malformed env values).
const summaryInvalidProviderConfig = "Invalid Lima Provider Configuration"

// summaryInvalidDiskConfig is the diagnostic summary for invalid lima_disk
// configuration (create input validation and source exclusivity).
const summaryInvalidDiskConfig = "Invalid Disk Configuration"

// summaryInvalidNetworkConfig is the diagnostic summary for invalid
// lima_network configuration (mode/gateway/interface cross-validation).
const summaryInvalidNetworkConfig = "Invalid Network Configuration"

// summaryInvalidInstanceConfig is the diagnostic summary for invalid
// lima_instance configuration (cross-attribute validation).
const summaryInvalidInstanceConfig = "Invalid Instance Configuration"

// instanceNameMaxLen is the maximum length Lima accepts for an instance name.
const instanceNameMaxLen = 76

// instanceNameRe is Lima's instance name pattern: alphanumeric segments
// joined by single ., _ or - separators.
var instanceNameRe = regexp.MustCompile(`^[A-Za-z0-9]+([._-][A-Za-z0-9]+)*$`)

// defaults applied to provider configuration when the user does not set them.
const (
	defaultTimeout      = 20 * time.Minute
	defaultStartTimeout = 5 * time.Minute

	// localHostName is the reserved host name of the implicit local host.
	// Resources referencing it (or the empty name) run against the local host.
	localHostName = "local"

	// hostAttrDescription is the shared schema description of the host
	// attribute on host-aware resources.
	hostAttrDescription = "Host where the resource lives. Defaults to the implicit local host."

	// hostQueryDescription is the shared schema description of the host
	// attribute on host-aware data sources.
	hostQueryDescription = "Host to query. Defaults to the implicit local host."

	// instanceHostnameDescription is the shared schema description of an
	// instance's hostname attribute.
	instanceHostnameDescription = "Instance hostname."

	// instanceLimaVersionDescription is the shared schema description of the
	// Lima version that created an instance.
	instanceLimaVersionDescription = "Lima version that created the instance."

	// autostartConditionBoot is Lima's boot autostart condition. It is the
	// only condition under which autostart_user (limactl --user) is honored.
	autostartConditionBoot = "boot"
)
