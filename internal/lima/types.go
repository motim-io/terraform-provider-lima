package lima

import (
	"github.com/motim/terraform-provider-lima/internal/domain"
)

// ── Domain types ─────────────────────────────────────────────────────────────
// Internal re-exports of internal/domain types, used throughout internal/lima.
// They are aliases (not copies), so they follow domain automatically; no
// package outside internal/lima consumes them.

type (
	// Arch enumerates the supported CPU architectures.
	Arch = domain.Arch
	// MountType enumerates the host-guest mount mechanisms.
	MountType = domain.MountType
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
	// Snapshot mirrors one line of `limactl snapshot list --json` output.
	Snapshot = domain.Snapshot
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
	// FileImage is one image file reference (location + optional arch/digest).
	FileImage = domain.FileImage
	// KernelImage is a file reference plus a kernel cmdline argument.
	KernelImage = domain.KernelImage
	// InstanceImage is one disk image entry in a Lima instance configuration.
	InstanceImage = domain.InstanceImage
	// AdditionalDisk mirrors one entry of the additionalDisks list.
	AdditionalDisk = domain.AdditionalDisk
	// LocatorWithDigest is a URL plus an optional digest (provision/probe files).
	LocatorWithDigest = domain.LocatorWithDigest
	// FirmwareImage is one UEFI image entry.
	FirmwareImage = domain.FirmwareImage
	// FirmwareShape configures Lima's UEFI firmware images.
	FirmwareShape = domain.FirmwareShape
	// SSHFSShape configures reverse-sshfs mounts.
	SSHFSShape = domain.SSHFSShape
	// NinePShape configures 9P mounts.
	NinePShape = domain.NinePShape
	// VirtiofsShape configures virtiofs mounts.
	VirtiofsShape = domain.VirtiofsShape
	// MountShape is one host-guest mount entry.
	MountShape = domain.MountShape
	// AudioShape configures Lima's audio device.
	AudioShape = domain.AudioShape
	// VNCShape configures the VNC display inside a VideoShape.
	VNCShape = domain.VNCShape
	// VideoShape configures Lima's video output.
	VideoShape = domain.VideoShape
	// ProvisionShape is one provisioning step entry.
	ProvisionShape = domain.ProvisionShape
	// ContainerdConfig configures Lima's built-in containerd installer.
	ContainerdConfig = domain.ContainerdConfig
	// ProbeShape is one readiness probe entry.
	ProbeShape = domain.ProbeShape
	// PortForwardShape is one port forward entry.
	PortForwardShape = domain.PortForwardShape
	// CopyToHostShape is one copy-to-host entry.
	CopyToHostShape = domain.CopyToHostShape
	// InstanceNetwork is one network entry in a Lima instance.
	InstanceNetwork = domain.InstanceNetwork
	// HostResolverShape configures Lima's host resolver.
	HostResolverShape = domain.HostResolverShape
	// NetworkOptsShape configures Lima's network options.
	NetworkOptsShape = domain.NetworkOptsShape
	// CACertificatesShape configures the CA certificates Lima installs in the guest.
	CACertificatesShape = domain.CACertificatesShape
	// UserShape configures the guest user account.
	UserShape = domain.UserShape
	// QEMUOptsShape configures QEMU-specific VM options.
	QEMUOptsShape = domain.QEMUOptsShape
	// RosettaShape enables Rosetta binary translation for VZ guests (arm64).
	RosettaShape = domain.RosettaShape
	// VZOptsShape configures VZ-specific VM options.
	VZOptsShape = domain.VZOptsShape
	// VMOptsShape holds QEMU and VZ-specific VM options.
	VMOptsShape = domain.VMOptsShape
	// DarwinOptsShape holds Darwin-specific OS options.
	DarwinOptsShape = domain.DarwinOptsShape
	// WindowsOptsShape holds Windows-specific OS options.
	WindowsOptsShape = domain.WindowsOptsShape
	// OsOptsShape holds per-guest-OS options.
	OsOptsShape = domain.OsOptsShape
	// SSHShape configures the guest SSH server.
	SSHShape = domain.SSHShape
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

	// MountTypeReverseSSHFS uses reverse SSHFS for host mounts.
	MountTypeReverseSSHFS MountType = domain.MountTypeReverseSSHFS
	// MountType9P uses 9P for host mounts.
	MountType9P MountType = domain.MountType9P
	// MountTypeVirtioFS uses VirtioFS for host mounts.
	MountTypeVirtioFS MountType = domain.MountTypeVirtioFS
	// MountTypeWSL uses WSL2 for host mounts.
	MountTypeWSL MountType = domain.MountTypeWSL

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
	// ErrInstanceExists is returned when an instance with the given name
	// already exists. The controller wraps the limactl collision error with it.
	ErrInstanceExists = domain.ErrInstanceExists
	// ErrInstanceProtected is returned when trying to delete a protected instance.
	ErrInstanceProtected = domain.ErrInstanceProtected
	// ErrInstanceBroken is returned when an instance is in the broken state:
	// Lima registered it but the VM failed to come up, so it is unusable.
	ErrInstanceBroken = domain.ErrInstanceBroken
	// ErrPostCreateFailure is returned when an instance was created but a
	// post-create step failed.
	ErrPostCreateFailure = domain.ErrPostCreateFailure
	// ErrDiskNotFound is returned when a disk is not found.
	ErrDiskNotFound = domain.ErrDiskNotFound
	// ErrDiskExists is returned when a disk with the given name already
	// exists. The controller wraps the limactl collision error with it.
	ErrDiskExists = domain.ErrDiskExists
	// ErrDiskShrink is returned when trying to shrink a disk. The controller
	// wraps the limactl shrink refusal with it.
	ErrDiskShrink = domain.ErrDiskShrink
	// ErrDiskInUse is returned when Lima refuses because a disk is held:
	// resizing a disk used by a running instance, or starting an instance
	// whose additional disk is locked by another instance. The controller
	// wraps the limactl refusal with it.
	ErrDiskInUse = domain.ErrDiskInUse
	// ErrNetworkNotFound is returned when a network is not found.
	ErrNetworkNotFound = domain.ErrNetworkNotFound
	// ErrNetworkExists is returned when a network with the given name already
	// exists. The controller wraps the limactl collision error with it.
	ErrNetworkExists = domain.ErrNetworkExists
	// ErrSnapshotNotFound is returned when a snapshot is not found.
	ErrSnapshotNotFound = domain.ErrSnapshotNotFound
	// ErrSnapshotTagAmbiguous is returned when a snapshot tag matches
	// multiple snapshots and cannot be disambiguated.
	ErrSnapshotTagAmbiguous = domain.ErrSnapshotTagAmbiguous
)
