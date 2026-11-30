package lima

import (
	"github.com/motim/terraform-provider-lima/internal/domain"
)

// ── Domain types ─────────────────────────────────────────────────────────────
// Types re-exported from internal/domain so existing callers keep compiling.

type (
	// Arch enumerates the supported CPU architectures.
	Arch = domain.Arch
	// ContainerdMode enumerates the containerd installation modes.
	ContainerdMode = domain.ContainerdMode
	// MountType enumerates the host-guest mount mechanisms.
	MountType = domain.MountType
	// NetworkMode enumerates the networking modes.
	NetworkMode = domain.NetworkMode
	// InstanceType enumerates the VM backend types.
	InstanceType = domain.InstanceType
	// DiskFormat enumerates the disk formats.
	DiskFormat = domain.DiskFormat
	// NetworkCreateMode enumerates the network create modes.
	NetworkCreateMode = domain.NetworkCreateMode
	// Instance mirrors one line of `limactl list --json` output.
	Instance = domain.Instance
	// Disk mirrors one line of `limactl disk list --json` output.
	Disk = domain.Disk
	// Network mirrors one line of `limactl network list --json` output.
	Network = domain.Network
	// HostInfo is the decoded subset of `limactl info`.
	HostInfo = domain.HostInfo
	// TemplateInfo is one entry of the template catalogue.
	TemplateInfo = domain.TemplateInfo
	// Template represents a resolved Lima template configuration.
	Template = domain.Template
	// TemplateImage is one image entry in a resolved template.
	TemplateImage = domain.TemplateImage
	// Image is one resolved disk image in an instance config.
	Image = domain.Image
	// InstanceConfigView mirrors the config object from `limactl list --json` output.
	InstanceConfigView = domain.InstanceConfigView
	// TemplateMatch describes the result of verifying a template against an instance.
	TemplateMatch = domain.TemplateMatch
	// AdditionalDisk mirrors one entry of the additionalDisks list in the output.
	AdditionalDisk = domain.AdditionalDisk
	// InstanceImage is one disk image entry in a Lima instance configuration.
	InstanceImage = domain.InstanceImage
	// ContainerdConfig configures Lima's built-in containerd installer.
	ContainerdConfig = domain.ContainerdConfig
	// InstanceConfig is the typed subset of Lima configuration the provider generates.
	InstanceConfig = domain.InstanceConfig
	// ResolvedConfig is the output of the config router.
	ResolvedConfig = domain.ResolvedConfig
)

// ── Enum constants ───────────────────────────────────────────────────────────
// Enum constants re-exported from internal/domain.

const (
	// ArchX86_64 is the x86-64 architecture.
	ArchX86_64 Arch = domain.ArchX86_64
	// ArchAARCH64 is the arm64 architecture.
	ArchAARCH64 Arch = domain.ArchAARCH64
	// ArchRISCV64 is the RISC-V 64-bit architecture.
	ArchRISCV64 Arch = domain.ArchRISCV64
	// ArchARMV7L is the 32-bit ARM architecture.
	ArchARMV7L Arch = domain.ArchARMV7L
	// ArchS390X is the IBM System z architecture.
	ArchS390X Arch = domain.ArchS390X
	// ArchPPC64LE is the little-endian PowerPC 64-bit architecture.
	ArchPPC64LE Arch = domain.ArchPPC64LE

	// ContainerdUser installs containerd for the user.
	ContainerdUser ContainerdMode = domain.ContainerdUser
	// ContainerdSystem installs containerd for the system.
	ContainerdSystem ContainerdMode = domain.ContainerdSystem
	// ContainerdUserPlus installs containerd for the user and system.
	ContainerdUserPlus ContainerdMode = domain.ContainerdUserPlus
	// ContainerdNone disables containerd.
	ContainerdNone ContainerdMode = domain.ContainerdNone

	// MountTypeReverseSSHFS uses reverse SSHFS for host mounts.
	MountTypeReverseSSHFS MountType = domain.MountTypeReverseSSHFS
	// MountType9P uses 9P for host mounts.
	MountType9P MountType = domain.MountType9P
	// MountTypeVirtioFS uses VirtioFS for host mounts.
	MountTypeVirtioFS MountType = domain.MountTypeVirtioFS
	// MountTypeWSL uses WSL2 for host mounts.
	MountTypeWSL MountType = domain.MountTypeWSL

	// NetworkVZNA is the macOS-style shared NAT network.
	NetworkVZNA NetworkMode = domain.NetworkVZNA
	// NetworkShared is a shared network.
	NetworkShared NetworkMode = domain.NetworkShared
	// NetworkBridged is a bridged network.
	NetworkBridged NetworkMode = domain.NetworkBridged
	// NetworkMACVLAN is a MAC VLAN network.
	NetworkMACVLAN NetworkMode = domain.NetworkMACVLAN
	// NetworkUserV2 is a user network v2.
	NetworkUserV2 NetworkMode = domain.NetworkUserV2
	// NetworkUser is a user network.
	NetworkUser NetworkMode = domain.NetworkUser
	// NetworkSlirp is a slirp4netns network.
	NetworkSlirp NetworkMode = domain.NetworkSlirp
	// NetworkVZ is the macOS Virtualization.framework network.
	NetworkVZ NetworkMode = domain.NetworkVZ

	// InstanceTypeQEMU is the QEMU backend.
	InstanceTypeQEMU InstanceType = domain.InstanceTypeQEMU
	// InstanceTypeVZ is the Virtualization.framework backend.
	InstanceTypeVZ InstanceType = domain.InstanceTypeVZ
	// InstanceTypeWSL2 is the WSL2 backend.
	InstanceTypeWSL2 InstanceType = domain.InstanceTypeWSL2

	// DiskFormatQcow2 is the qcow2 disk format.
	DiskFormatQcow2 DiskFormat = domain.DiskFormatQcow2
	// DiskFormatRaw is the raw disk format.
	DiskFormatRaw DiskFormat = domain.DiskFormatRaw

	// NetworkModeCreateUserV2 creates a user network v2.
	NetworkModeCreateUserV2 NetworkCreateMode = domain.NetworkModeCreateUserV2
	// NetworkModeCreateHost creates a host network.
	NetworkModeCreateHost NetworkCreateMode = domain.NetworkModeCreateHost
	// NetworkModeCreateShared creates a shared network.
	NetworkModeCreateShared NetworkCreateMode = domain.NetworkModeCreateShared
	// NetworkModeCreateBridged creates a bridged network.
	NetworkModeCreateBridged NetworkCreateMode = domain.NetworkModeCreateBridged

	// TemplateUnknown is the unknown template match state.
	TemplateUnknown TemplateMatch = domain.TemplateUnknown
	// TemplateConsistent is the consistent template match state.
	TemplateConsistent TemplateMatch = domain.TemplateConsistent
	// TemplateMismatch is the mismatch template match state.
	TemplateMismatch TemplateMatch = domain.TemplateMismatch
)

// ── Sentinel errors ──────────────────────────────────────────────────────────
// Sentinel errors re-exported from internal/domain.

var (
	// ErrInstanceNotFound is returned when a Lima instance is not found.
	ErrInstanceNotFound = domain.ErrInstanceNotFound
	// ErrInstanceProtected is returned when trying to delete a protected instance.
	ErrInstanceProtected = domain.ErrInstanceProtected
	// ErrDiskNotFound is returned when a disk is not found.
	ErrDiskNotFound = domain.ErrDiskNotFound
	// ErrDiskExists is returned when a disk with the given name already exists.
	ErrDiskExists = domain.ErrDiskExists
	// ErrDiskShrink is returned when trying to shrink a disk.
	ErrDiskShrink = domain.ErrDiskShrink
	// ErrDiskInUse is returned when trying to delete a disk that is in use.
	ErrDiskInUse = domain.ErrDiskInUse
	// ErrNetworkNotFound is returned when a Lima network is not found.
	ErrNetworkNotFound = domain.ErrNetworkNotFound
	// ErrNetworkReserved is returned when a network name conflicts with a Lima default network.
	ErrNetworkReserved = domain.ErrNetworkReserved
)
