// Package domain holds the abstract domain model shared by the lima
// implementation (internal/lima) and the consumers (internal/provider).
//
// It is deliberately dependency-free (no imports outside the standard library)
// and carries no Lima CLI knowledge — all values are plain data.
package domain

import "encoding/json"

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

// Instance mirrors one line of `limactl list --json` output. Fields that
// are only present while the instance is running are pointers. The network
// key is singular in the CLI output, and the PIDs use uppercase "PID".
type Instance struct {
	Name                  string            `json:"name"`
	Hostname              string            `json:"hostname"`
	Status                string            `json:"status"`
	Dir                   string            `json:"dir"`
	Type                  InstanceType      `json:"vmType"`
	Arch                  Arch              `json:"arch"`
	CPUs                  int               `json:"cpus"`
	Memory                int64             `json:"memory"`
	Disk                  int64             `json:"disk"`
	SSHAddress            string            `json:"sshAddress"`
	SSHConfigFile         string            `json:"sshConfigFile"`
	SSHLocalPort          *int              `json:"sshLocalPort"`
	AutoStartedIdentifier *string           `json:"autoStartedIdentifier"`
	AdditionalDisks       []AdditionalDisk  `json:"additionalDisks"`
	Protected             bool              `json:"protected"`
	LimaVersion           string            `json:"limaVersion"`
	Param                 map[string]string `json:"param,omitempty"`
	DriverPID             *int              `json:"driverPid"`
	HostAgentPID          *int              `json:"hostAgentPid"`
	Errors                []string          `json:"errors"`
	Message               string            `json:"message"`
	Networks              []json.RawMessage `json:"network"`
	Config                json.RawMessage   `json:"config"`
}

// Disk mirrors one line of `limactl disk list --json` output.
type Disk struct {
	Name        string     `json:"name"`
	Size        int64      `json:"size"`
	Format      DiskFormat `json:"format"`
	Dir         string     `json:"dir"`
	Instance    string     `json:"instance"`
	InstanceDir string     `json:"instanceDir"`
	MountPoint  string     `json:"mountPoint"`
	FSType      string     `json:"fsType"`
}

// InUse reports whether a running instance currently holds the disk.
func (d Disk) InUse() bool { return d.Instance != "" }

// Network mirrors one line of `limactl network list --json` output.
type Network struct {
	Name      string            `json:"name"`
	Mode      NetworkCreateMode `json:"mode"`
	Gateway   string            `json:"gateway"`
	Netmask   string            `json:"netmask"`
	Interface string            `json:"interface"`
}

// HostInfo is the decoded subset of `limactl info`.
type HostInfo struct {
	Version   string         `json:"version"`
	LimaHome  string         `json:"limaHome"`
	VMTypes   []string       `json:"vmTypes"`
	HostOS    string         `json:"hostOs"`
	HostArch  string         `json:"hostArch"`
	Templates []TemplateInfo `json:"templates"`
}

// TemplateInfo is one entry of the template catalogue.
type TemplateInfo struct {
	Name     string `json:"name"`
	Location string `json:"location"`
}

// Template represents a resolved Lima template configuration.
type Template struct {
	Images []TemplateImage `json:"images"`
}

// TemplateImage is one image entry in a resolved template.
type TemplateImage struct {
	Location string `json:"location"`
	Arch     string `json:"arch"`
	Digest   string `json:"digest"`
}

// ImageLocations returns the template's disk image URLs.
func (t Template) ImageLocations() []string {
	out := make([]string, 0, len(t.Images))

	for _, img := range t.Images {
		if img.Location != "" {
			out = append(out, img.Location)
		}
	}

	return out
}

// Image is one resolved disk image in an instance config.
type Image struct {
	Location string `json:"location"`
	Arch     string `json:"arch"`
}

// InstanceConfigView mirrors the config object from `limactl list --json` output.
type InstanceConfigView struct {
	Images []Image `json:"images"`
}

// ImageLocations returns the instance's resolved disk image URLs.
func (c InstanceConfigView) ImageLocations() []string {
	out := make([]string, 0, len(c.Images))

	for _, img := range c.Images {
		if img.Location != "" {
			out = append(out, img.Location)
		}
	}

	return out
}

// TemplateMatch describes the result of verifying a template against an instance.
type TemplateMatch int

// TemplateMatch enum values.
const (
	// TemplateUnknown means the verification could not determine anything.
	TemplateUnknown TemplateMatch = iota
	// TemplateConsistent means the instance uses at least one image from the template.
	TemplateConsistent
	// TemplateMismatch means the instance uses none of the template's images.
	TemplateMismatch
)

// AdditionalDisk mirrors one entry of the additionalDisks list in the
// `limactl list --json` output.
type AdditionalDisk struct {
	Name   string `json:"name"`
	Format bool   `json:"format"`
	FSType string `json:"fsType"`
}

// InstanceImage is one disk image entry in a Lima instance configuration.
type InstanceImage struct {
	// Location is the URL of the disk image.
	Location string `yaml:"location"`
	// Arch is the target architecture (e.g. "aarch64", "x86_64").
	Arch Arch `yaml:"arch"`
	// Digest is the SHA-256 digest of the image for integrity verification.
	Digest string `yaml:"digest"`
}

// ContainerdConfig configures Lima's built-in containerd installer.
// Pointer fields allow distinguishing "not set" (nil) from "explicitly false".
type ContainerdConfig struct {
	// System enables system-wide (rootful) containerd.
	System *bool `yaml:"system,omitempty"`
	// User enables user-scoped (rootless) containerd.
	// Default: true for Linux x86_64 and aarch64 guests, false otherwise.
	User *bool `yaml:"user,omitempty"`
}

// InstanceConfig is the typed subset of Lima configuration the provider generates.
type InstanceConfig struct {
	// Template is a Lima template reference such as "template:ubuntu", or a
	// path to a local template file. Mutually exclusive with Config.
	Template string

	// Config is a complete Lima YAML document supplied by the user.
	// Overlays on top of Template (if provided).
	Config string

	// CPUs is the number of virtual CPUs.
	CPUs int

	// Memory is the memory size, for example "4GiB" or "8192MiB".
	Memory string

	// Disk is the primary disk size in GB, for example "50GiB".
	Disk string

	// Arch is the machine architecture.
	Arch Arch

	// VMType is the VM backend, for example "vz" or "qemu".
	VMType InstanceType

	// MountType is the host-guest mount mechanism.
	MountType MountType

	// ContainerdMode is the containerd installation mode.
	ContainerdMode ContainerdMode

	// Containerd configures Lima's built-in containerd installer.
	// The built-in installer requires systemd and does not support Alpine.
	// Lima default: system=false, user=true (for Linux x86_64 and aarch64).
	Containerd ContainerdConfig

	// NetworkMode is the networking mode.
	NetworkMode NetworkMode

	// AdditionalDisks are Lima disks to attach to the instance.
	AdditionalDisks []AdditionalDisk

	// Images are disk images for the instance. Required when no template is provided.
	Images []InstanceImage

	// Protected enables Lima deletion protection.
	Protected bool

	// Autostart enables Lima autostart on boot.
	Autostart bool

	// Plain disables Lima extra features (containerd, DNS, etc.).
	Plain bool
}

// ResolvedConfig is the output of the config router.
type ResolvedConfig struct {
	// YAML is the final rendered Lima configuration document.
	YAML []byte
	// RequiredFlags are CLI flags that must be passed (e.g. --name, --tty=false).
	RequiredFlags []string
	// OverrideFlags are CLI flags that can override the base config (e.g. --cpus, --memory).
	// Used for clone operations where we don't provide a full YAML.
	OverrideFlags []string
	// Hash is the SHA-256 digest of the rendered YAML for drift detection.
	Hash string
}
