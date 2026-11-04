package lima

// Arch enumerates the supported CPU architectures for `limactl create --arch`.
type Arch string

// Lima CPU architectures — limactl create --help: (x86_64, aarch64, riscv64, armv7l, s390x, ppc64le).
const (
	ArchX86_64  Arch = "x86_64"
	ArchAARCH64 Arch = "aarch64"
	ArchRISCV64 Arch = "riscv64"
	ArchARMV7L  Arch = "armv7l"
	ArchS390X   Arch = "s390x"
	ArchPPC64LE Arch = "ppc64le"
)

// ContainerdMode enumerates the supported containerd modes for `limactl create --containerd`.
type ContainerdMode string

// Lima ContainerdModes — limactl create --help: (user, system, user+system, none).
const (
	ContainerdUser     ContainerdMode = "user"
	ContainerdSystem   ContainerdMode = "system"
	ContainerdUserPlus ContainerdMode = "user+system"
	ContainerdNone     ContainerdMode = "none"
)

// MountType enumerates the supported mount types for `limactl create --mount-type`.
type MountType string

// Lima mount types — limatype.MountTypes (reverse-sshfs, 9p, virtiofs, wsl2).
const (
	MountTypeReverseSSHFS MountType = "reverse-sshfs"
	MountType9P           MountType = "9p"
	MountTypeVirtioFS     MountType = "virtiofs"
	MountTypeWSL          MountType = "wsl2"
)

// NetworkMode enumerates network mode strings for `limactl create --network`.
type NetworkMode string

// Lima network mode strings — Network.Lima, Network.VZNAT (free-form, no validation).
const (
	NetworkVZNA    NetworkMode = "vzNAT"
	NetworkShared  NetworkMode = "lima:shared"
	NetworkBridged NetworkMode = "lima:bridged"
	NetworkMACVLAN NetworkMode = "lima:macvlan"
	NetworkUserV2  NetworkMode = "lima-user-v2"
	NetworkUser    NetworkMode = "user"
	NetworkSlirp   NetworkMode = "slirp4netns"
	NetworkVZ      NetworkMode = "vz"
)

// InstanceType enumerates the supported virtual machine types for `limactl create --vm-type`.
type InstanceType string

// Lima instance types — limatype.VMTypes (qemu, vz, wsl2).
const (
	InstanceTypeQEMU InstanceType = "qemu"
	InstanceTypeVZ   InstanceType = "vz"
	InstanceTypeWSL2 InstanceType = "wsl2"
)

// DiskFormat enumerates disk formats for `limactl disk create --format`.
type DiskFormat string

// Lima disk formats — limactl disk create --format: switch validates "qcow2" and "raw".
const (
	DiskFormatQcow2 DiskFormat = "qcow2"
	DiskFormatRaw   DiskFormat = "raw"
)

// NetworkCreateMode enumerates network modes for `limactl network create --mode`.
type NetworkCreateMode string

// Lima network create modes — networks.Modes (user-v2, host, shared, bridged).
const (
	NetworkModeCreateUserV2  NetworkCreateMode = "user-v2"
	NetworkModeCreateHost    NetworkCreateMode = "host"
	NetworkModeCreateShared  NetworkCreateMode = "shared"
	NetworkModeCreateBridged NetworkCreateMode = "bridged"
)
