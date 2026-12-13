// Package domain holds the abstract domain model shared by the lima
// implementation (internal/lima) and the consumers (internal/provider).
//
// It is deliberately dependency-free (no imports outside the standard library)
// and carries no Lima CLI knowledge — all values are plain data.
package domain

import (
	"encoding/json"
	"time"
)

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

// MountType enumerates the supported mount types for `limactl create --mount-type`.
type MountType string

// Lima mount types — limatype.MountTypes (reverse-sshfs, 9p, virtiofs, wsl2).
const (
	MountTypeReverseSSHFS MountType = "reverse-sshfs"
	MountType9P           MountType = "9p"
	MountTypeVirtioFS     MountType = "virtiofs"
	MountTypeWSL          MountType = "wsl2"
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

// Lima instance status values as reported by `limactl list --json` — wire
// vocabulary shared by the lima and provider packages.
const (
	// StatusRunning is the instance status Lima reports while the VM is up.
	StatusRunning = "Running"
	// StatusStopped is the instance status Lima reports while the VM is down.
	StatusStopped = "Stopped"
	// StatusBroken is the instance status Lima reports when the VM failed to
	// come up: the instance is registered but unusable.
	StatusBroken = "Broken"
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

// Snapshot mirrors one line of `limactl snapshot list --json` output. The ID
// is driver-specific (a qcow2 snapshot ID for QEMU guests) and unique per
// instance when available; Tag is human-readable and not necessarily unique.
// CreatedAt is reported by backends that store snapshot timestamps.
type Snapshot struct {
	ID        string     `json:"id,omitempty"`
	Tag       string     `json:"tag"`
	CreatedAt *time.Time `json:"createdAt,omitempty"`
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

// TemplateRefPrefix marks a Lima catalogue template reference
// ("template:ubuntu") as opposed to a local template file path. It is the
// single source for the prefix shared by the provider (attribute handling)
// and the lima config router (resolution), mirroring Lima's own
// resolveTemplate convention.
const TemplateRefPrefix = "template:"

// TemplateInfo is one entry of the template catalogue.
type TemplateInfo struct {
	Name     string `json:"name"`
	Location string `json:"location"`
}

// Template represents a resolved Lima template configuration.
type Template struct {
	Images []TemplateImage `yaml:"images"`
}

// TemplateImage is one image entry in a resolved template.
type TemplateImage struct {
	Location    string `yaml:"location"`
	Arch        string `yaml:"arch"`
	Digest      string `yaml:"digest"`
	Variant     string `yaml:"variant,omitempty"`
	ArchVariant string `yaml:"archVariant,omitempty"`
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

// InstanceConfigView mirrors the config object from `limactl list --json`
// output. This is Lima's DEFAULTED config (FillDefault has run): list entries
// carry template contributions and default-filled fields, so comparisons
// against user-declared values must only look at declared fields.
type InstanceConfigView struct {
	Images []Image `json:"images"`

	// User is the guest user account as Lima reports it (the defaulted
	// config always fills user.name).
	User *UserView `json:"user,omitempty"`

	// Plain reports whether the instance was created in plain mode (Lima
	// nils mounts and port forwards there).
	Plain *bool `json:"plain,omitempty"`

	// Mounts are the live host-guest mount entries (declared plus any the
	// base templates contributed).
	Mounts []MountView `json:"mounts,omitempty"`

	// PortForwards are the live port-forward entries.
	PortForwards []PortForwardView `json:"portForwards,omitempty"`

	// AdditionalDisks are the live additional-disk entries.
	AdditionalDisks []AdditionalDisk `json:"additionalDisks,omitempty"`
}

// UserView is the guest user account as Lima reports it in the instance
// config. Name is the guest login (config.user.name).
type UserView struct {
	Name string `json:"name"`
}

// MountView is one mount entry as Lima reports it. JSON tags mirror Lima's
// own names; nested option shapes carry no tags and match case-insensitively.
type MountView struct {
	Location   string         `json:"location"`
	MountPoint *string        `json:"mountPoint,omitempty"`
	Writable   *bool          `json:"writable,omitempty"`
	SSHFS      *SSHFSShape    `json:"sshfs,omitempty"`
	NineP      *NinePShape    `json:"9p,omitempty"`
	Virtiofs   *VirtiofsShape `json:"virtiofs,omitempty"`
}

// PortForwardView is one port-forward entry as Lima reports it. guestIP and
// hostIP arrive as JSON strings (Lima marshals net.IP that way). The json
// tags use tagliatelle-compliant camel case (guestIp, not guestIP, matching
// the existing driverPid precedent); parsing relies on encoding/json's
// case-insensitive key matching against Lima's wire format.
type PortForwardView struct {
	GuestIPMustBeZero *bool  `json:"guestIpMustBeZero,omitempty"`
	GuestIP           string `json:"guestIp,omitempty"`
	GuestPort         *int   `json:"guestPort,omitempty"`
	GuestPortRange    []int  `json:"guestPortRange,omitempty"`
	GuestSocket       string `json:"guestSocket,omitempty"`
	HostIP            string `json:"hostIp,omitempty"`
	HostPort          *int   `json:"hostPort,omitempty"`
	HostPortRange     []int  `json:"hostPortRange,omitempty"`
	HostSocket        string `json:"hostSocket,omitempty"`
	Proto             string `json:"proto,omitempty"`
	Reverse           bool   `json:"reverse,omitempty"`
	Ignore            bool   `json:"ignore,omitempty"`
	Static            bool   `json:"static,omitempty"`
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

// FileImage is one image file reference (location + optional arch/digest).
type FileImage struct {
	Location string `yaml:"location"`
	Arch     string `yaml:"arch,omitempty"`
	Digest   string `yaml:"digest,omitempty"`
}

// KernelImage is a file reference plus a kernel cmdline argument.
type KernelImage struct {
	Location string `yaml:"location"`
	Arch     string `yaml:"arch,omitempty"`
	Digest   string `yaml:"digest,omitempty"`
	Cmdline  string `yaml:"cmdline,omitempty"`
}

// InstanceImage is one disk image entry in a Lima instance configuration.
type InstanceImage struct {
	Location    string       `yaml:"location"`
	Arch        Arch         `yaml:"arch,omitempty"`
	Digest      string       `yaml:"digest,omitempty"`
	Variant     string       `yaml:"variant,omitempty"`
	ArchVariant string       `yaml:"archVariant,omitempty"`
	Kernel      *KernelImage `yaml:"kernel,omitempty"`
	Initrd      *FileImage   `yaml:"initrd,omitempty"`
}

// AdditionalDisk mirrors one entry of the additionalDisks list — in the Lima
// YAML document (additionalDisks: ...) and in `limactl list --json` output.
type AdditionalDisk struct {
	Name       string   `json:"name"                 yaml:"name"`
	Format     *bool    `json:"format,omitempty"     yaml:"format,omitempty"`
	FSType     *string  `json:"fsType,omitempty"     yaml:"fsType,omitempty"`
	FSArgs     []string `json:"fsArgs,omitempty"     yaml:"fsArgs,omitempty"`
	Mount      *bool    `json:"mount,omitempty"      yaml:"mount,omitempty"`
	MountPoint *string  `json:"mountPoint,omitempty" yaml:"mountPoint,omitempty"`
}

// LocatorWithDigest is a URL plus an optional digest (used for provision files
// and probe files).
type LocatorWithDigest struct {
	URL    string  `yaml:"url"`
	Digest *string `yaml:"digest,omitempty"`
}

// FirmwareImage is one UEFI image entry — a FileImage plus a VM type filter.
type FirmwareImage struct {
	Location string `yaml:"location"`
	Arch     string `yaml:"arch,omitempty"`
	Digest   string `yaml:"digest,omitempty"`
	VMType   string `yaml:"vmType,omitempty"`
}

// FirmwareShape configures Lima's UEFI firmware images.
type FirmwareShape struct {
	LegacyBIOS *bool
	Images     []FirmwareImage
}

// MarshalYAML emits the Lima firmware block. The legacyBIOS key cannot be
// expressed with a plain field tag (Lima requires that exact casing, which
// conflicts with the camelCase tag rule), so the shape is hand-rolled.
func (f FirmwareShape) MarshalYAML() (any, error) {
	out := make(map[string]any)

	if f.LegacyBIOS != nil {
		out["legacyBIOS"] = *f.LegacyBIOS
	}

	if len(f.Images) > 0 {
		out["images"] = f.Images
	}

	return out, nil
}

// SSHFSShape configures reverse-sshfs mounts.
type SSHFSShape struct {
	Cache          *bool   `json:"cache,omitempty"          yaml:"cache,omitempty"`
	FollowSymlinks *bool   `json:"followSymlinks,omitempty" yaml:"followSymlinks,omitempty"`
	SFTPDriver     *string `json:"sftpDriver,omitempty"     yaml:"sftpDriver,omitempty"`
}

// NinePShape configures 9P mounts.
type NinePShape struct {
	SecurityModel   *string `json:"securityModel,omitempty"   yaml:"securityModel,omitempty"`
	ProtocolVersion *string `json:"protocolVersion,omitempty" yaml:"protocolVersion,omitempty"`
	Msize           *string `json:"msize,omitempty"           yaml:"msize,omitempty"`
	Cache           *string `json:"cache,omitempty"           yaml:"cache,omitempty"`
}

// VirtiofsShape configures virtiofs mounts.
type VirtiofsShape struct {
	QueueSize *int `json:"queueSize,omitempty" yaml:"queueSize,omitempty"`
}

// MountShape is one host-guest mount entry.
type MountShape struct {
	Location   string         `yaml:"location"`
	MountPoint *string        `yaml:"mountPoint,omitempty"`
	Writable   *bool          `yaml:"writable,omitempty"`
	SSHFS      *SSHFSShape    `yaml:"sshfs,omitempty"`
	NineP      *NinePShape    `yaml:"9p,omitempty"`
	Virtiofs   *VirtiofsShape `yaml:"virtiofs,omitempty"`
}

// AudioShape configures Lima's audio device.
type AudioShape struct {
	Device     *string `yaml:"device,omitempty"`
	Interface  *string `yaml:"interface,omitempty"`
	Microphone *bool   `yaml:"microphone,omitempty"`
}

// VNCShape configures the VNC display inside a VideoShape.
type VNCShape struct {
	Display *string `yaml:"display,omitempty"`
}

// VideoShape configures Lima's video output.
type VideoShape struct {
	Display *string   `yaml:"display,omitempty"`
	VNC     *VNCShape `yaml:"vnc,omitempty"`
}

// ProvisionShape is one provisioning step entry.
type ProvisionShape struct {
	Mode                            string             `yaml:"mode,omitempty"`
	SkipDefaultDependencyResolution *bool              `yaml:"skipDefaultDependencyResolution,omitempty"`
	Script                          *string            `yaml:"script,omitempty"`
	File                            *LocatorWithDigest `yaml:"file,omitempty"`
	Content                         *string            `yaml:"content,omitempty"`
	Overwrite                       *bool              `yaml:"overwrite,omitempty"`
	Owner                           *string            `yaml:"owner,omitempty"`
	Path                            *string            `yaml:"path,omitempty"`
	Permissions                     *string            `yaml:"permissions,omitempty"`
	Expression                      *string            `yaml:"expression,omitempty"`
	Format                          *string            `yaml:"format,omitempty"`
}

// ContainerdConfig configures Lima's built-in containerd installer.
// Pointer fields allow distinguishing "not set" (nil) from "explicitly false".
type ContainerdConfig struct {
	// System enables system-wide (rootful) containerd.
	System *bool `yaml:"system,omitempty"`
	// User enables user-scoped (rootless) containerd.
	// Default: true for Linux x86_64 and aarch64 guests, false otherwise.
	User *bool `yaml:"user,omitempty"`
	// Archives are containerd archives to use instead of the built-in ones.
	Archives []FileImage `yaml:"archives,omitempty"`
}

// ProbeShape is one readiness probe entry.
type ProbeShape struct {
	Mode        string             `yaml:"mode,omitempty"`
	Description string             `yaml:"description,omitempty"`
	Script      *string            `yaml:"script,omitempty"`
	File        *LocatorWithDigest `yaml:"file,omitempty"`
	Hint        string             `yaml:"hint,omitempty"`
}

// PortForwardShape is one port forward entry.
type PortForwardShape struct {
	GuestIPMustBeZero *bool
	GuestIP           string
	GuestPort         *int
	GuestPortRange    []int
	GuestSocket       string
	HostIP            string
	HostPort          *int
	HostPortRange     []int
	HostSocket        string
	Proto             string
	Reverse           bool
	Ignore            bool
	Static            bool
}

// MarshalYAML emits one Lima port-forward entry. Lima requires the exact
// guestIP / hostIP / guestIPMustBeZero keys, which cannot be expressed with
// plain camelCase field tags, so the shape is hand-rolled. Omitted zero
// values mirror the previous omitempty behaviour.
func (portForward PortForwardShape) MarshalYAML() (any, error) {
	out := make(map[string]any)

	pfSetGuest(out, portForward)
	pfSetHost(out, portForward)
	pfSetFlags(out, portForward)

	return out, nil
}

func pfSetGuest(out map[string]any, portForward PortForwardShape) {
	if portForward.GuestIPMustBeZero != nil {
		out["guestIPMustBeZero"] = *portForward.GuestIPMustBeZero
	}

	if portForward.GuestIP != "" {
		out["guestIP"] = portForward.GuestIP
	}

	if portForward.GuestPort != nil {
		out["guestPort"] = *portForward.GuestPort
	}

	if len(portForward.GuestPortRange) > 0 {
		out["guestPortRange"] = portForward.GuestPortRange
	}

	if portForward.GuestSocket != "" {
		out["guestSocket"] = portForward.GuestSocket
	}
}

func pfSetHost(out map[string]any, portForward PortForwardShape) {
	if portForward.HostIP != "" {
		out["hostIP"] = portForward.HostIP
	}

	if portForward.HostPort != nil {
		out["hostPort"] = *portForward.HostPort
	}

	if len(portForward.HostPortRange) > 0 {
		out["hostPortRange"] = portForward.HostPortRange
	}

	if portForward.HostSocket != "" {
		out["hostSocket"] = portForward.HostSocket
	}

	if portForward.Proto != "" {
		out["proto"] = portForward.Proto
	}
}

func pfSetFlags(out map[string]any, portForward PortForwardShape) {
	if portForward.Reverse {
		out["reverse"] = true
	}

	if portForward.Ignore {
		out["ignore"] = true
	}

	if portForward.Static {
		out["static"] = true
	}
}

// CopyToHostShape is one copy-to-host entry.
type CopyToHostShape struct {
	Guest         string `yaml:"guest,omitempty"`
	Host          string `yaml:"host,omitempty"`
	SkipIfMissing bool   `yaml:"skipIfMissing,omitempty"`
	DeleteOnStop  bool   `yaml:"deleteOnStop,omitempty"`
}

// InstanceNetwork is one network entry in a Lima instance — a named network
// reference plus optional QEMU override options. The Lima key holds the name
// of the network resource; the provider's schema attribute is `name`.
type InstanceNetwork struct {
	Lima       string
	Socket     string
	VZNAT      *bool
	MACAddress string
	Interface  string
	Metric     *uint32
}

// MarshalYAML emits one Lima network entry. Lima requires the exact vzNAT key,
// which cannot be expressed with a plain camelCase field tag, so the shape is
// hand-rolled.
func (n InstanceNetwork) MarshalYAML() (any, error) {
	out := make(map[string]any)

	if n.Lima != "" {
		out["lima"] = n.Lima
	}

	if n.Socket != "" {
		out["socket"] = n.Socket
	}

	if n.VZNAT != nil {
		out["vzNAT"] = *n.VZNAT
	}

	if n.MACAddress != "" {
		out["macAddress"] = n.MACAddress
	}

	if n.Interface != "" {
		out["interface"] = n.Interface
	}

	if n.Metric != nil {
		out["metric"] = *n.Metric
	}

	return out, nil
}

// HostResolverShape configures Lima's host resolver.
type HostResolverShape struct {
	Enabled *bool             `yaml:"enabled,omitempty"`
	IPv6    *bool             `yaml:"ipv6,omitempty"`
	Hosts   map[string]string `yaml:"hosts,omitempty"`
}

// NetworkOptsShape configures Lima's network options.
type NetworkOptsShape struct {
	HostLoopback *bool `yaml:"hostLoopback,omitempty"`
}

// CACertificatesShape configures the CA certificates Lima installs in the guest.
type CACertificatesShape struct {
	RemoveDefaults *bool    `yaml:"removeDefaults,omitempty"`
	Files          []string `yaml:"files,omitempty"`
	Certs          []string `yaml:"certs,omitempty"`
}

// UserShape configures the guest user account.
type UserShape struct {
	Name             *string `yaml:"name,omitempty"`
	Comment          *string `yaml:"comment,omitempty"`
	Home             *string `yaml:"home,omitempty"`
	Shell            *string `yaml:"shell,omitempty"`
	UID              *uint32 `yaml:"uid,omitempty"`
	PasswordlessSudo *bool   `yaml:"passwordlessSudo,omitempty"`
}

// QEMUOptsShape configures QEMU-specific VM options.
type QEMUOptsShape struct {
	MinimumVersion *string           `yaml:"minimumVersion,omitempty"`
	CPUType        map[string]string `yaml:"cpuType,omitempty"`
}

// RosettaShape enables Rosetta binary translation for VZ guests (arm64).
type RosettaShape struct {
	Enabled *bool `yaml:"enabled,omitempty"`
	BinFmt  *bool `yaml:"binfmt,omitempty"`
}

// VZOptsShape configures VZ-specific VM options.
type VZOptsShape struct {
	Rosetta         *RosettaShape `yaml:"rosetta,omitempty"`
	DiskImageFormat *string       `yaml:"diskImageFormat,omitempty"`
}

// VMOptsShape holds QEMU and VZ-specific VM options.
type VMOptsShape struct {
	QEMU *QEMUOptsShape `yaml:"qemu,omitempty"`
	VZ   *VZOptsShape   `yaml:"vz,omitempty"`
}

// DarwinOptsShape holds Darwin-specific OS options.
type DarwinOptsShape struct {
	SuppressFirstLoginSetup      *bool   `yaml:"suppressFirstLoginSetup,omitempty"`
	SuppressFirstLoginSetupPlist *string `yaml:"suppressFirstLoginSetupPlist,omitempty"`
}

// WindowsOptsShape holds Windows-specific OS options.
type WindowsOptsShape struct {
	VirtioWin []FileImage `yaml:"virtioWin,omitempty"`
}

// OsOptsShape holds per-guest-OS options.
type OsOptsShape struct {
	Darwin  *DarwinOptsShape  `yaml:"darwin,omitempty"`
	Windows *WindowsOptsShape `yaml:"windows,omitempty"`
}

// SSHShape configures the guest SSH server.
type SSHShape struct {
	LocalPort         *int
	LoadDotSSHPubKeys *bool
	ForwardAgent      *bool
	ForwardX11        *bool
	ForwardX11Trusted *bool
	OverVsock         *bool
}

// MarshalYAML emits the Lima ssh block. Lima requires the exact loadDotSSHPubKeys
// key, which cannot be expressed with a plain camelCase field tag, so the
// shape is hand-rolled.
func (s SSHShape) MarshalYAML() (any, error) {
	out := make(map[string]any)

	if s.LocalPort != nil {
		out["localPort"] = *s.LocalPort
	}

	if s.LoadDotSSHPubKeys != nil {
		out["loadDotSSHPubKeys"] = *s.LoadDotSSHPubKeys
	}

	if s.ForwardAgent != nil {
		out["forwardAgent"] = *s.ForwardAgent
	}

	if s.ForwardX11 != nil {
		out["forwardX11"] = *s.ForwardX11
	}

	if s.ForwardX11Trusted != nil {
		out["forwardX11Trusted"] = *s.ForwardX11Trusted
	}

	if s.OverVsock != nil {
		out["overVsock"] = *s.OverVsock
	}

	return out, nil
}

// InstanceConfig is the typed subset of Lima configuration the provider generates.
//
// Fields with the `yaml:"-"` tag are input-only (not emitted in the rendered
// YAML): Template and Config are the user-facing inputs, and Protected and
// Autostart are applied as side effects via `limactl protect`/`autostart`
// rather than through the YAML document.
type InstanceConfig struct {
	// Template is a Lima template reference such as "template:ubuntu", or a
	// path to a local template file. Mutually exclusive with Config/Images.
	Template string `yaml:"-"`

	// Config is a complete Lima YAML document supplied by the user.
	// Overlays on top of Template (if provided).
	Config string `yaml:"-"`

	// CloneFrom is the source Lima instance name to clone from. Mutually
	// exclusive with Template, Config, and Images. When set, the provider
	// uses `limactl clone` instead of `limactl create`.
	CloneFrom string `yaml:"-"`

	// CPUs is the number of virtual CPUs.
	CPUs int `yaml:"cpus,omitempty"`

	// Memory is the memory size, for example "4GiB" or "8192MiB".
	Memory string `yaml:"memory,omitempty"`

	// Disk is the primary disk size, for example "50GiB".
	Disk string `yaml:"disk,omitempty"`

	// Arch is the machine architecture (e.g. "x86_64", "aarch64").
	Arch Arch `yaml:"arch,omitempty"`

	// VMType is the VM backend, for example "vz" or "qemu".
	VMType InstanceType `yaml:"vmType,omitempty"`

	// MountType is the host-guest mount mechanism.
	MountType MountType `yaml:"mountType,omitempty"`

	// Plain disables Lima extra features (containerd, DNS, etc.).
	Plain *bool `yaml:"plain,omitempty"`

	// TimeZone is the guest timezone (e.g. "America/Sao_Paulo").
	TimeZone string `yaml:"timezone,omitempty"`

	// MinimumLimaVersion requires at least this Lima version.
	MinimumLimaVersion string `yaml:"minimumLimaVersion,omitempty"`

	// OS is the guest OS (e.g. "Linux", "Darwin", "Windows", "FreeBSD").
	OS string `yaml:"os,omitempty"`

	// MountInotify enables inotify for host-guest mounts.
	MountInotify *bool `yaml:"mountInotify,omitempty"`

	// UpgradePackages upgrades installed packages during the first boot.
	UpgradePackages *bool `yaml:"upgradePackages,omitempty"`

	// GuestInstallPrefix is the prefix for guest-side installs.
	GuestInstallPrefix string `yaml:"guestInstallPrefix,omitempty"`

	// PropagateProxyEnv propagates proxy environment variables into the guest.
	PropagateProxyEnv *bool `yaml:"propagateProxyEnv,omitempty"`

	// TPM enables /dev/tpm in the guest.
	TPM *bool `yaml:"tpm,omitempty"`

	// NestedVirtualization enables nested virtualization.
	NestedVirtualization *bool `yaml:"nestedVirtualization,omitempty"`

	// Message is a free-form message shown to the user when the instance starts.
	Message string `yaml:"message,omitempty"`

	// AdditionalDisks are Lima disks to attach to the instance.
	AdditionalDisks []AdditionalDisk `yaml:"additionalDisks,omitempty"`

	// BlockDevices are host block devices to attach (macOS VZ).
	BlockDevices []string `yaml:"blockDevices,omitempty"`

	// Mounts are host-guest mounts.
	Mounts []MountShape `yaml:"mounts,omitempty"`

	// MountTypesUnsupported lists mount types to exclude from the guest.
	MountTypesUnsupported []string `yaml:"mountTypesUnsupported,omitempty"`

	// Firmware configures Lima's UEFI firmware images.
	Firmware *FirmwareShape `yaml:"firmware,omitempty"`

	// Audio configures the Lima audio device.
	Audio *AudioShape `yaml:"audio,omitempty"`

	// Video configures Lima's video output.
	Video *VideoShape `yaml:"video,omitempty"`

	// Provision are provisioning steps.
	Provision []ProvisionShape `yaml:"provision,omitempty"`

	// Containerd configures Lima's built-in containerd installer.
	Containerd *ContainerdConfig `yaml:"containerd,omitempty"`

	// Probes are guest readiness probes.
	Probes []ProbeShape `yaml:"probes,omitempty"`

	// PortForwards are host-guest port forwards.
	PortForwards []PortForwardShape `yaml:"portForwards,omitempty"`

	// CopyToHost are copy-to-host entries.
	CopyToHost []CopyToHostShape `yaml:"copyToHost,omitempty"`

	// Networks are named networks for the instance.
	Networks []InstanceNetwork `yaml:"networks,omitempty"`

	// HostResolver configures Lima's host resolver.
	HostResolver *HostResolverShape `yaml:"hostResolver,omitempty"`

	// NetworkOpts configures network options.
	NetworkOpts *NetworkOptsShape `yaml:"networkOpts,omitempty"`

	// DNS are custom DNS servers.
	DNS []string `yaml:"dns,omitempty"`

	// Env are environment variables for the guest.
	Env map[string]string `yaml:"env,omitempty"`

	// Param are template parameters.
	Param map[string]string `yaml:"param,omitempty"`

	// CACertificates configures Lima's guest CA certificates.
	CACertificates *CACertificatesShape `yaml:"caCerts,omitempty"`

	// User configures the guest user account.
	User *UserShape `yaml:"user,omitempty"`

	// VMOpts holds QEMU and VZ-specific options.
	VMOpts *VMOptsShape `yaml:"vmOpts,omitempty"`

	// OsOpts holds per-guest-OS options.
	OsOpts *OsOptsShape `yaml:"osOpts,omitempty"`

	// SSH configures the guest SSH server.
	SSH *SSHShape `yaml:"ssh,omitempty"`

	// Images are disk images for the instance. Required when no template is provided.
	Images []InstanceImage `yaml:"images,omitempty"`

	// Protected enables Lima deletion protection. Applied via CLI, not YAML.
	Protected bool `yaml:"-"`

	// Autostart enables Lima autostart on boot. Applied via CLI, not YAML.
	Autostart bool `yaml:"-"`

	// AutostartCondition is the autostart trigger ("login" or "boot").
	// Applied via CLI (autostart enable --condition), not YAML. Empty means
	// Lima's default ("login").
	AutostartCondition string `yaml:"-"`

	// AutostartKeepAlive controls whether Lima restarts the instance when the
	// host agent exits unexpectedly. Applied via CLI (autostart enable
	// --keep-alive), not YAML. Nil means Lima's default (true).
	AutostartKeepAlive *bool `yaml:"-"`

	// AutostartUser is the macOS username the instance runs as when
	// autostarting at boot. Applied via CLI (autostart enable --user), not
	// YAML. Empty means Lima's default ($USER); only honored with the "boot"
	// condition.
	AutostartUser string `yaml:"-"`
}

// ResolvedConfig is the output of the config router.
type ResolvedConfig struct {
	// YAML is the final rendered Lima configuration document.
	YAML []byte
	// ConfigHash is the SHA-256 hex digest of the deterministic marshalling
	// of YAML — a stable fingerprint of the resolved configuration that
	// changes whenever the effective config changes.
	ConfigHash string
	// OverrideFlags are CLI flags that can override the base config (e.g. --cpus, --memory).
	// Used for clone operations where we don't provide a full YAML.
	OverrideFlags []string
	// SetExpressions are `limactl edit --set` yq expressions carrying list
	// values that have no dedicated edit flags (mounts, portForwards,
	// additionalDisks). Empty for create operations.
	SetExpressions []string
}
