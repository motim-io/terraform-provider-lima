package provider

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"unicode"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	booldefault "github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	boolplanmodifier "github.com/hashicorp/terraform-plugin-framework/resource/schema/boolplanmodifier"
	listplanmodifier "github.com/hashicorp/terraform-plugin-framework/resource/schema/listplanmodifier"
	mapplanmodifier "github.com/hashicorp/terraform-plugin-framework/resource/schema/mapplanmodifier"
	objectplanmodifier "github.com/hashicorp/terraform-plugin-framework/resource/schema/objectplanmodifier"
	planmodifier "github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	stringdefault "github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	stringplanmodifier "github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/motim/terraform-provider-lima/internal/domain"
)

// instanceResource implements the lima_instance resource.
type instanceResource struct {
	client *Client
}

// Metadata returns the full resource type name.
func (r *instanceResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_instance"
}

// Schema defines the instance attributes.
func (r *instanceResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Manages a Lima VM instance.",
		Attributes:          instanceSchemaAttributes(),
	}
}

func instanceSchemaAttributes() map[string]schema.Attribute {
	attrs := instanceIdentityAttributes()
	maps.Copy(attrs, instanceConfigAttributes())
	maps.Copy(attrs, instanceComputedAttributes())

	return attrs
}

func instanceIdentityAttributes() map[string]schema.Attribute {
	return map[string]schema.Attribute{
		attrID: schema.StringAttribute{
			Computed:    true,
			Description: "Host-qualified instance identifier <host>/<name>. This is the resource identifier.",
		},
		attrName: schema.StringAttribute{
			Required:      true,
			PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
			Description:   "Lima instance name.",
		},
		attrHost: schema.StringAttribute{
			Optional: true,
			Computed: true,
			Default:  stringdefault.StaticString(localHostName),
			PlanModifiers: []planmodifier.String{
				stringplanmodifier.RequiresReplace(),
			},
			Description: hostAttrDescription,
		},
		attrTemplate: schema.StringAttribute{
			Optional:      true,
			PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
			Description: "Lima template reference (e.g. `template:ubuntu`) or a local template file path. " +
				"Mutually exclusive with `images`.",
		},
		attrConfig: schema.StringAttribute{
			Optional:      true,
			PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
			Description:   "Full Lima YAML document. Overlays on top of `template` when both are set.",
		},
		attrImages: schema.ListNestedAttribute{
			Optional:      true,
			PlanModifiers: []planmodifier.List{listplanmodifier.RequiresReplace()},
			Description:   "Disk images for the instance. Mutually exclusive with `template`.",
			NestedObject: schema.NestedAttributeObject{
				Attributes: imageAttributes(),
			},
		},
		attrCloneFrom: schema.StringAttribute{
			Optional:      true,
			PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
			Description: "Source Lima instance name to clone from. Mutually exclusive with `template`, " +
				"`config`, and `images`. Uses `limactl clone` under the hood.",
		},
	}
}

func instanceConfigAttributes() map[string]schema.Attribute {
	attrs := instanceEditAttributes()
	maps.Copy(attrs, instanceScalarReplaceStringAttributes())
	maps.Copy(attrs, instanceScalarReplaceBoolAttributes())
	maps.Copy(attrs, instanceAutostartAttributes())
	maps.Copy(attrs, instanceListMapAttributes())
	maps.Copy(attrs, instanceNestedAttributes())

	return attrs
}

// instanceEditAttributes returns the attributes that can be changed in place via
// `limactl edit` (cpus/memory/disk/vm_type/mount_type).
func instanceEditAttributes() map[string]schema.Attribute {
	return map[string]schema.Attribute{
		attrCPUs: schema.Int64Attribute{
			Optional:    true,
			Description: "Number of virtual CPUs.",
		},
		attrMemory: schema.StringAttribute{
			Optional:    true,
			Description: "Memory size (e.g. `4GiB`, `8192MiB`).",
		},
		attrDisk: schema.StringAttribute{
			Optional: true,
			PlanModifiers: []planmodifier.String{
				growOnlySize{},
			},
			Description: "Disk size (e.g. `50GiB`).",
		},
		attrVMType: schema.StringAttribute{
			Optional:    true,
			Description: "VM backend (`qemu`, `vz`, `wsl2`).",
		},
		attrMountType: schema.StringAttribute{
			Optional:    true,
			Description: "Host-guest mount mechanism (`reverse-sshfs`, `9p`, `virtiofs`, `wsl2`).",
		},
	}
}

// instanceScalarReplaceAttributes returns scalar/bool attributes that require
// replacement when they change.
func instanceScalarReplaceStringAttributes() map[string]schema.Attribute {
	return map[string]schema.Attribute{
		attrArch: schema.StringAttribute{
			Optional:      true,
			PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
			Description:   "Machine architecture (e.g. `x86_64`, `aarch64`).",
		},
		attrTimezone: schema.StringAttribute{
			Optional:      true,
			PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
			Description:   "Timezone (e.g. `America/Sao_Paulo`).",
		},
		attrMinimumLimaVersion: schema.StringAttribute{
			Optional:      true,
			PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
			Description:   "Minimum required Lima version.",
		},
		attrOS: schema.StringAttribute{
			Optional:      true,
			PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
			Description:   "Guest OS (e.g. `macOS`, `Linux`, `Windows`).",
		},
		attrGuestInstallPrefix: schema.StringAttribute{
			Optional:      true,
			PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
			Description:   "Prefix for guest-side installs.",
		},
		attrMessage: schema.StringAttribute{
			Optional:      true,
			PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplaceIfConfigured()},
			Description:   "Lima message for the instance.",
		},
	}
}

// instanceScalarReplaceBoolAttributes returns the bool attributes that require
// replacement when they change, plus the CLI-applied protected flag.
func instanceScalarReplaceBoolAttributes() map[string]schema.Attribute {
	return map[string]schema.Attribute{
		attrMountInotify: schema.BoolAttribute{
			Optional:      true,
			PlanModifiers: []planmodifier.Bool{boolplanmodifier.RequiresReplace()},
			Description:   "Enable inotify for host-guest mounts.",
		},
		attrUpgradePackages: schema.BoolAttribute{
			Optional:      true,
			PlanModifiers: []planmodifier.Bool{boolplanmodifier.RequiresReplace()},
			Description:   "Upgrade installed packages during the first boot.",
		},
		attrPropagateProxyEnv: schema.BoolAttribute{
			Optional:      true,
			PlanModifiers: []planmodifier.Bool{boolplanmodifier.RequiresReplace()},
			Description:   "Propagate proxy environment variables into the guest.",
		},
		attrTPM: schema.BoolAttribute{
			Optional:      true,
			PlanModifiers: []planmodifier.Bool{boolplanmodifier.RequiresReplace()},
			Description:   "Enable /dev/tpm in the guest.",
		},
		attrNestedVirtualization: schema.BoolAttribute{
			Optional:      true,
			PlanModifiers: []planmodifier.Bool{boolplanmodifier.RequiresReplace()},
			Description:   "Enable nested virtualization.",
		},
		attrPlain: schema.BoolAttribute{
			Optional:      true,
			PlanModifiers: []planmodifier.Bool{boolplanmodifier.RequiresReplace()},
			Description:   "Disable Lima extra features (containerd, DNS, etc.).",
		},
		attrProtected: schema.BoolAttribute{
			Optional:    true,
			Computed:    true,
			Description: "Enable Lima deletion protection.",
		},
		attrRunning: schema.BoolAttribute{
			Optional: true,
			Computed: true,
			Description: "Desired power state. `true` starts the VM so `on_create` runs on a booted guest; " +
				"`false` stops it. A failed graceful stop is retried once with `limactl stop --force`.",
		},
	}
}

// instanceAutostartAttributes returns the autostart attributes: the boolean
// switch plus the declarative condition/keep-alive flags applied through
// `limactl autostart enable`.
func instanceAutostartAttributes() map[string]schema.Attribute {
	return map[string]schema.Attribute{
		attrAutostart: schema.BoolAttribute{
			Optional:    true,
			Description: "Start the instance at boot.",
		},
		attrAutostartCondition: schema.StringAttribute{
			Optional: true,
			Computed: true,
			Default:  stringdefault.StaticString("login"),
			Description: "Autostart trigger: `login` starts the instance when a user " +
				"session opens; `boot` starts it at system boot (headless). " +
				"Only relevant when `autostart = true`.",
		},
		attrAutostartKeepAlive: schema.BoolAttribute{
			Optional: true,
			Computed: true,
			Default:  booldefault.StaticBool(true),
			Description: "Let Lima restart the instance when the host agent exits " +
				"unexpectedly. Only relevant when `autostart = true`.",
		},
	}
}

// instanceListMapAttributes returns the list/map attributes that require
// replacement when they change.
func instanceListMapAttributes() map[string]schema.Attribute {
	return map[string]schema.Attribute{
		attrDNS: schema.ListAttribute{
			Optional:      true,
			PlanModifiers: []planmodifier.List{listplanmodifier.RequiresReplace()},
			ElementType:   types.StringType,
			Description:   "DNS servers to use inside the guest.",
		},
		attrBlockDevices: schema.ListAttribute{
			Optional:      true,
			PlanModifiers: []planmodifier.List{listplanmodifier.RequiresReplace()},
			ElementType:   types.StringType,
			Description:   "Excluded block devices.",
		},
		attrMountTypesUnsupported: schema.ListAttribute{
			Optional:      true,
			PlanModifiers: []planmodifier.List{listplanmodifier.RequiresReplace()},
			ElementType:   types.StringType,
			Description:   "Unsupported mount types.",
		},
		attrEnv: schema.MapAttribute{
			Optional:      true,
			PlanModifiers: []planmodifier.Map{mapplanmodifier.RequiresReplace()},
			ElementType:   types.StringType,
			Description:   "Environment variables exported to the guest.",
		},
		attrParam: schema.MapAttribute{
			Optional:      true,
			PlanModifiers: []planmodifier.Map{mapplanmodifier.RequiresReplace()},
			ElementType:   types.StringType,
			Description:   "Guest-side parameters.",
		},
	}
}

// instanceNestedAttributes returns the nested/list-of-object attributes. Most
// require replacement when they change; mounts, port_forwards and
// additional_disks are editable in place (see applyEdit).
func instanceNestedAttributes() map[string]schema.Attribute {
	return map[string]schema.Attribute{
		attrAdditionalDisks: nestedListAttr(
			"Additional disks attached to the instance. Editable in place; disks contributed by "+
				"Lima templates are preserved across edits; changes made outside Terraform are "+
				"reconciled into state on refresh.",
			additionalDiskAttributes(),
		),
		attrMounts: nestedListAttr(
			"Host-guest mounts. Editable in place; `null`/`[]` mean no declared mounts; entries "+
				"contributed by Lima's base template (e.g. `~`) are preserved across edits; changes "+
				"made outside Terraform are reconciled into state on refresh.",
			mountAttributes(),
		),
		attrFirmware:   nestedObjectReplaceAttr("UEFI firmware configuration.", firmwareAttributes()),
		attrAudio:      nestedObjectReplaceAttr("Audio configuration.", audioAttributes()),
		attrVideo:      nestedObjectReplaceAttr("Video configuration.", videoAttributes()),
		attrProvision:  nestedListReplaceAttr("Provisioning steps.", provisionAttributes()),
		attrContainerd: nestedObjectReplaceAttr("Built-in containerd installer configuration.", containerdAttributes()),
		attrProbes:     nestedListReplaceAttr("Guest readiness probes.", probeAttributes()),
		attrPortForwards: nestedListAttr(
			"Host-guest port forwards. Editable in place; entries contributed by Lima templates "+
				"are preserved across edits; changes made outside Terraform are reconciled into "+
				"state on refresh.",
			portForwardAttributes(),
		),
		attrCopyToHost: nestedListReplaceAttr("Copy-to-host entries.", copyToHostAttributes()),
		attrNetworks: nestedListReplaceAttr(
			"Named networks for the instance. `name` refers to a managed lima_network resource or a Lima-known network.",
			networkAttributes(),
		),
		attrHostResolver: nestedObjectReplaceAttr("Host resolver configuration.", hostResolverAttributes()),
		attrNetworkOpts:  nestedObjectReplaceAttr("Network options.", networkOptsAttributes()),
		attrCACerts:      nestedObjectReplaceAttr("CA certificate configuration.", caCertsAttributes()),
		attrUserAccount:  nestedObjectReplaceAttr("Guest user configuration.", userAttributes()),
		attrVMOpts:       nestedObjectReplaceAttr("VM options (QEMU/VZ).", vmOptsAttributes()),
		attrOsOpts:       nestedObjectReplaceAttr("OS-specific options (macOS/Windows).", osOptsAttributes()),
		attrSSH:          nestedObjectReplaceAttr("SSH configuration.", sshAttributes()),
	}
}

func instanceComputedAttributes() map[string]schema.Attribute {
	return map[string]schema.Attribute{
		attrStatus: schema.StringAttribute{
			Computed:    true,
			Description: "Current Lima instance status (e.g. `Running`, `Stopped`).",
		},
		attrHostname: schema.StringAttribute{
			Computed:    true,
			Description: "Instance hostname.",
		},
		attrDir: schema.StringAttribute{
			Computed:    true,
			Description: "Lima instance directory.",
		},
		attrSSHAddress: schema.StringAttribute{
			Computed:    true,
			Description: "SSH address for the instance.",
		},
		attrSSHConfigFile: schema.StringAttribute{
			Computed:    true,
			Description: "SSH config file for the instance.",
		},
		attrSSHLocalPort: schema.Int64Attribute{
			Computed:    true,
			Description: "Local port for the SSH connection.",
		},
		attrSSHUser: schema.StringAttribute{
			Computed:    true,
			Description: "Guest SSH user reported by Lima (config `user.name`).",
		},
		attrLimaVersion: schema.StringAttribute{
			Computed:    true,
			Description: "Lima version that created the instance.",
		},
		attrLifecycleCommand: schema.SingleNestedAttribute{
			Optional:    true,
			Description: "Commands to run inside the guest VM after create or update.",
			Attributes: map[string]schema.Attribute{
				attrOnCreate: schema.StringAttribute{
					Optional:      true,
					Description:   "Command to run inside the guest after successful create.",
					PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
				},
				attrOnUpdate: schema.StringAttribute{
					Optional:      true,
					Description:   "Command to run inside the guest after successful update (edit).",
					PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
				},
			},
		},
	}
}

// ── nested attribute constructors ──────────────────────────────────────────

// optionalString builds a plain Optional string attribute (no plan modifiers).
func optionalString(desc string) schema.StringAttribute {
	return schema.StringAttribute{
		Optional:    true,
		Description: desc,
	}
}

// optionalSensitiveString builds a plain Optional sensitive string attribute.
func optionalSensitiveString(desc string) schema.StringAttribute {
	return schema.StringAttribute{
		Optional:    true,
		Sensitive:   true,
		Description: desc,
	}
}

// requiredString builds a plain Required string attribute.
func requiredString(desc string) schema.StringAttribute {
	return schema.StringAttribute{
		Required:    true,
		Description: desc,
	}
}

// optionalBool builds a plain Optional bool attribute.
func optionalBool(desc string) schema.BoolAttribute {
	return schema.BoolAttribute{
		Optional:    true,
		Description: desc,
	}
}

// optionalInt builds a plain Optional int64 attribute.
func optionalInt(desc string) schema.Int64Attribute {
	return schema.Int64Attribute{
		Optional:    true,
		Description: desc,
	}
}

// optionalListString builds a plain Optional list-of-strings attribute.
func optionalListString(desc string) schema.ListAttribute {
	return schema.ListAttribute{
		Optional:    true,
		ElementType: types.StringType,
		Description: desc,
	}
}

// optionalListInt builds a plain Optional list-of-int64 attribute.
func optionalListInt(desc string) schema.ListAttribute {
	return schema.ListAttribute{
		Optional:    true,
		ElementType: types.Int64Type,
		Description: desc,
	}
}

// optionalMapString builds a plain Optional map-of-strings attribute.
func optionalMapString(desc string) schema.MapAttribute {
	return schema.MapAttribute{
		Optional:    true,
		ElementType: types.StringType,
		Description: desc,
	}
}

// nestedListReplace builds a Optional list nested attribute requiring replacement.
func nestedListReplaceAttr(desc string, attrs map[string]schema.Attribute) schema.ListNestedAttribute {
	return schema.ListNestedAttribute{
		Optional:      true,
		PlanModifiers: []planmodifier.List{listplanmodifier.RequiresReplace()},
		Description:   desc,
		NestedObject: schema.NestedAttributeObject{
			Attributes: attrs,
		},
	}
}

// nestedObjectReplace builds a Optional single nested attribute requiring replacement.
func nestedObjectReplaceAttr(desc string, attrs map[string]schema.Attribute) schema.SingleNestedAttribute {
	return schema.SingleNestedAttribute{
		Optional:      true,
		PlanModifiers: []planmodifier.Object{objectplanmodifier.RequiresReplace()},
		Description:   desc,
		Attributes:    attrs,
	}
}

// nestedObject builds a plain Optional single nested attribute (no plan modifiers).
func nestedSingleAttr(desc string, attrs map[string]schema.Attribute) schema.SingleNestedAttribute {
	return schema.SingleNestedAttribute{
		Optional:    true,
		Description: desc,
		Attributes:  attrs,
	}
}

// nestedList builds a plain Optional list nested attribute (no plan modifiers).
func nestedListAttr(desc string, attrs map[string]schema.Attribute) schema.ListNestedAttribute {
	return schema.ListNestedAttribute{
		Optional:    true,
		Description: desc,
		NestedObject: schema.NestedAttributeObject{
			Attributes: attrs,
		},
	}
}

// ── nested object field sets ────────────────────────────────────────────────

func imageAttributes() map[string]schema.Attribute {
	return map[string]schema.Attribute{
		attrLocation:    requiredString("URL of the disk image."),
		attrArch:        optionalString("Target architecture (e.g. `aarch64`, `x86_64`)."),
		attrDigest:      optionalString("SHA-256 digest of the image (e.g. `sha256:abc...`)."),
		attrVariant:     optionalString("Image variant (e.g. `bookworm`)."),
		attrArchVariant: optionalString("Architecture variant within the image (e.g. `v2`, `v3`)."),
		attrKernel: nestedSingleAttr("Kernel override.", map[string]schema.Attribute{
			attrLocation: requiredString("URL of the kernel."),
			attrArch:     optionalString("Target architecture."),
			attrDigest:   optionalString("SHA-256 digest of the kernel."),
			attrCmdline:  optionalString("Kernel command line."),
		}),
		attrInitrd: nestedSingleAttr("Initrd override.", map[string]schema.Attribute{
			attrLocation: requiredString("URL of the initrd."),
			attrArch:     optionalString("Target architecture."),
			attrDigest:   optionalString("SHA-256 digest of the initrd."),
		}),
	}
}

func additionalDiskAttributes() map[string]schema.Attribute {
	return map[string]schema.Attribute{
		attrName:       requiredString("Disk name (must match a lima_disk resource)."),
		attrFormat:     optionalBool("Whether the disk image has already been formatted."),
		attrFSType:     optionalString("Filesystem type."),
		attrFSArgs:     optionalListString("Filesystem creation arguments."),
		attrMount:      optionalBool("Mount the disk in the guest."),
		attrMountPoint: optionalString("Mount point inside the guest."),
	}
}

func mountAttributes() map[string]schema.Attribute {
	return map[string]schema.Attribute{
		attrLocation:   requiredString("Host path to mount into the guest."),
		attrMountPoint: optionalString("Mount point inside the guest."),
		attrWritable:   optionalBool("Mount the path writable."),
		attrSSHFS:      nestedSingleAttr("Reverse-sshfs options.", sshfsAttributes()),
		attrNineP:      nestedSingleAttr("9P options.", ninePAttributes()),
		attrVirtiofs:   nestedSingleAttr("virtiofs options.", virtiofsAttributes()),
	}
}

func sshfsAttributes() map[string]schema.Attribute {
	return map[string]schema.Attribute{
		attrCache:          optionalBool("Cache sshfs mount metadata."),
		attrFollowSymlinks: optionalBool("Follow symlinks."),
		attrSFTPDriver:     optionalString("SFTP driver (`builtin` or `openssh-sftp-server`)."),
	}
}

func ninePAttributes() map[string]schema.Attribute {
	return map[string]schema.Attribute{
		attrSecurityModel:   optionalString("9P security model."),
		attrProtocolVersion: optionalString("9P protocol version."),
		attrMsize:           optionalString("Maximum message size."),
		attrCache:           optionalString("9P cache type."),
	}
}

func virtiofsAttributes() map[string]schema.Attribute {
	return map[string]schema.Attribute{
		attrQueueSize: optionalInt("Queue size."),
	}
}

func firmwareAttributes() map[string]schema.Attribute {
	return map[string]schema.Attribute{
		attrLegacyBIOS: optionalBool("Use legacy BIOS (disable UEFI). Ignored for aarch64."),
		attrImages: nestedListAttr("UEFI images (e.g. edk2-aarch64-code.fd.gz).", map[string]schema.Attribute{
			attrLocation: requiredString("URL of the firmware image."),
			attrArch:     optionalString("Target architecture."),
			attrDigest:   optionalString("SHA-256 digest of the firmware image."),
			attrVMType:   optionalString("VM type filter (`qemu`, `vz`, `wsl2`)."),
		}),
	}
}

func audioAttributes() map[string]schema.Attribute {
	return map[string]schema.Attribute{
		attrDevice:     optionalString("QEMU audiodev string."),
		attrInterface:  optionalString("Virtual hardware presentation."),
		attrMicrophone: optionalBool("Attach an audio input stream (VZ only; the QEMU driver warns and ignores it)."),
	}
}

func videoAttributes() map[string]schema.Attribute {
	return map[string]schema.Attribute{
		attrDisplay: optionalString("QEMU display string."),
		attrVNC: nestedSingleAttr("VNC options.", map[string]schema.Attribute{
			attrDisplay: optionalString("VNC display."),
		}),
	}
}

func provisionAttributes() map[string]schema.Attribute {
	return map[string]schema.Attribute{
		attrMode:           optionalString("Provision mode (`system`, `user`, `boot`, `dependency`, `data`, `yq`)."),
		attrSkipDefaultDep: optionalBool("Skip default dependency resolution."),
		attrScript:         optionalSensitiveString("Provisioning script."),
		attrFile: nestedSingleAttr("File-based provisioning.", map[string]schema.Attribute{
			attrURL:    requiredString("URL of the script file."),
			attrDigest: optionalString("SHA-256 digest of the file."),
		}),
		attrContent:     optionalSensitiveString("Content for provisioning (mode `data`)."),
		attrOverwrite:   optionalBool("Overwrite existing files."),
		attrOwner:       optionalString("Owner (any `chown` owner string)."),
		attrPath:        optionalString("Path."),
		attrPermissions: optionalString("Permissions."),
		attrExpression:  optionalString("Expression to evaluate (mode `yq`)."),
		attrFormat:      optionalString("Output format (mode `yq`)."),
	}
}

func containerdAttributes() map[string]schema.Attribute {
	return map[string]schema.Attribute{
		attrSystem: optionalBool("Enable system-wide (rootful) containerd."),
		attrUser:   optionalBool("Enable user-scoped (rootless) containerd."),
		attrArchives: nestedListAttr("containerd archives to use instead of the built-in ones.", map[string]schema.Attribute{
			attrLocation: requiredString("URL of the archive."),
			attrArch:     optionalString("Target architecture."),
			attrDigest:   optionalString("SHA-256 digest of the archive."),
		}),
	}
}

func probeAttributes() map[string]schema.Attribute {
	return map[string]schema.Attribute{
		attrMode:        optionalString("Probe mode (`readiness`)."),
		attrDescription: optionalString("Description of the probe."),
		attrScript:      optionalSensitiveString("Probe script."),
		attrFile: nestedSingleAttr("File-based probe.", map[string]schema.Attribute{
			attrURL:    requiredString("URL of the probe file."),
			attrDigest: optionalString("SHA-256 digest of the file."),
		}),
		attrHint: optionalString("Hint shown when the probe fails."),
	}
}

func portForwardAttributes() map[string]schema.Attribute {
	return map[string]schema.Attribute{
		attrGuestPort:       optionalInt("Guest port."),
		attrHostPort:        optionalInt("Host port."),
		attrProto:           optionalString("Protocol (`tcp`, `udp`, `any`)."),
		attrGuestIP:         optionalString("Guest IP."),
		attrHostIP:          optionalString("Host IP."),
		attrGuestIPMustZero: optionalBool("Require the guest IP to be zero."),
		attrGuestPortRange:  optionalListInt("Guest port range (two ints)."),
		attrHostPortRange:   optionalListInt("Host port range (two ints)."),
		attrGuestSocket:     optionalString("Guest socket."),
		attrHostSocket:      optionalString("Host socket."),
		attrReverse:         optionalBool("Reverse the forward direction."),
		attrIgnore:          optionalBool("Ignore the forward."),
		attrStatic:          optionalBool("Use a static forward."),
	}
}

func copyToHostAttributes() map[string]schema.Attribute {
	return map[string]schema.Attribute{
		attrGuest:         optionalString("Guest path."),
		attrHost:          optionalString("Host path."),
		attrSkipIfMissing: optionalBool("Skip copying when the guest file is missing."),
		attrDeleteOnStop:  optionalBool("Delete the guest file on stop."),
	}
}

func networkAttributes() map[string]schema.Attribute {
	return map[string]schema.Attribute{
		attrName:       requiredString("Name of the network (a managed lima_network resource reference)."),
		attrSocket:     optionalString("QEMU socket — mutually exclusive with `name`."),
		attrVZNAT:      optionalBool("Attach via vzNAT (VZ only, no root privilege required)."),
		attrMACAddress: optionalString("MAC address."),
		attrInterface:  optionalString("Interface name."),
		attrMetric:     optionalInt("Routing metric."),
	}
}

func hostResolverAttributes() map[string]schema.Attribute {
	return map[string]schema.Attribute{
		attrEnabled: optionalBool("Enable host-resolver."),
		attrIPv6:    optionalBool("Enable IPv6."),
		attrHosts:   optionalMapString("Hostname → IP address overrides."),
	}
}

func networkOptsAttributes() map[string]schema.Attribute {
	return map[string]schema.Attribute{
		attrHostLoopback: optionalBool("Serve the guest on the host loopback interface."),
	}
}

func caCertsAttributes() map[string]schema.Attribute {
	return map[string]schema.Attribute{
		attrRemoveDefaults: optionalBool("Remove Lima-provided default certificates."),
		attrFiles:          optionalListString("Certificate files (e.g. PFX, PEM)."),
		attrCerts:          optionalListString("PEM certificate contents."),
	}
}

func userAttributes() map[string]schema.Attribute {
	return map[string]schema.Attribute{
		attrName:             optionalString("Username."),
		attrComment:          optionalString("User comment."),
		attrHome:             optionalString("Home directory."),
		attrShell:            optionalString("Shell."),
		attrUID:              optionalInt("UID."),
		attrPasswordlessSudo: optionalBool("Passwordless sudo."),
	}
}

func vmOptsAttributes() map[string]schema.Attribute {
	return map[string]schema.Attribute{
		attrQEMU: nestedSingleAttr("QEMU-specific VM options.", map[string]schema.Attribute{
			attrMinimumVersion: optionalString("Minimum QEMU version."),
			attrCPUType:        optionalMapString("CPU type per architecture (e.g. `x86_64` → `qemu64`)."),
		}),
		attrVZ: nestedSingleAttr("VZ-specific VM options.", map[string]schema.Attribute{
			attrRosetta: nestedSingleAttr("Rosetta binary translation options.", map[string]schema.Attribute{
				attrEnabled: optionalBool("Enable Rosetta."),
				attrBinFmt:  optionalBool("Enable binfmt."),
			}),
			attrDiskImageFormat: optionalString("Disk image format (`raw` or `asif`)."),
		}),
	}
}

func osOptsAttributes() map[string]schema.Attribute {
	return map[string]schema.Attribute{
		attrDarwin: nestedSingleAttr("Darwin-specific options.", map[string]schema.Attribute{
			attrSuppressFirstLogin: optionalBool("Suppress macOS first-login setup screens."),
			attrSuppressFirstLoginPlist: optionalString("Override the com.apple.SetupAssistant.plist content used by " +
				"suppress_first_login_setup."),
		}),
		attrWindows: nestedSingleAttr("Windows-specific options.", map[string]schema.Attribute{
			attrVirtioWin: nestedListAttr("VirtioWin images.", map[string]schema.Attribute{
				attrLocation: requiredString("URL of the virtioWin image."),
				attrArch:     optionalString("Target architecture."),
				attrDigest:   optionalString("SHA-256 digest of the image."),
			}),
		}),
	}
}

func sshAttributes() map[string]schema.Attribute {
	return map[string]schema.Attribute{
		attrLocalPort:         optionalInt("Local SSH port."),
		attrLoadDotSSHPubKeys: optionalBool("Load ~/.ssh/*.pub keys in addition to the Lima default."),
		attrForwardAgent:      optionalBool("Forward the SSH agent."),
		attrForwardX11:        optionalBool("Forward X11."),
		attrForwardX11Trusted: optionalBool("Forward X11 trusted."),
		attrOverVsock:         optionalBool("Serve SSH over vsock."),
	}
}

// Configure receives the provider-configured client.
func (r *instanceResource) Configure(
	_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse,
) {
	client := resourceClient(req, resp)
	if client == nil {
		return
	}

	r.client = client
}

// Create creates the instance via the lima library.
func (r *instanceResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	if r.client == nil {
		resp.Diagnostics.AddError("Provider Not Configured", "The Lima provider was not configured.")

		return
	}

	var model InstanceModel

	diags := req.Plan.Get(ctx, &model)
	resp.Diagnostics.Append(diags...)

	if resp.Diagnostics.HasError() {
		return
	}

	name, nameOK := validateInstanceName(model.Name)
	if !nameOK {
		resp.Diagnostics.AddError("Missing Instance Name", errMissingResourceName.Error())

		return
	}

	cfg, err := InstanceConfigFromModel(model)
	if err != nil {
		resp.Diagnostics.AddError("Invalid Instance Configuration", err.Error())

		return
	}

	services, ok := resolveHostServices(r.client, model.Host, &resp.Diagnostics)
	if !ok {
		return
	}

	svc := services.Instance

	err = r.createInstance(ctx, svc, name, cfg)
	if err != nil {
		r.reportCreateError(ctx, svc, &model, name, err, resp)

		return
	}

	degraded, err := r.startIfRunning(ctx, svc, name, model.Running)
	if err != nil {
		r.recoverPartialCreate(ctx, svc, &model, name, err, resp)

		return
	}

	if degraded {
		addDegradedStartWarning(&resp.Diagnostics, name)
	}

	r.execLifecycleOnCreate(ctx, svc, name, model.LifecycleCommand, resp)
	r.refreshInstance(ctx, svc, &model)
	resp.State.Set(ctx, &model)
}

// Read refreshes the Terraform state from the live instance.
func (r *instanceResource) Read(ctx context.Context, _ resource.ReadRequest, resp *resource.ReadResponse) {
	if r.client == nil {
		resp.Diagnostics.AddError("Provider Not Configured", "The Lima provider was not configured.")

		return
	}

	var model InstanceModel

	diags := resp.State.Get(ctx, &model)
	resp.Diagnostics.Append(diags...)

	if resp.Diagnostics.HasError() {
		return
	}

	services, ok := resolveHostServices(r.client, model.Host, &resp.Diagnostics)
	if !ok {
		return
	}

	listHostResource(ctx, resp.State, model.Name.ValueString(), services.Instance.ListInstance,
		domain.ErrInstanceNotFound, "Unable to Read Instance",
		func(live domain.Instance) {
			model.ApplyInstance(live)
			reconcileInstanceLists(ctx, &model, live)
			resp.State.Set(ctx, &model)
		},
		&resp.Diagnostics)
}

// Update applies in-place changes supported by limactl.
func (r *instanceResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	if r.client == nil {
		resp.Diagnostics.AddError("Provider Not Configured", "The Lima provider was not configured.")

		return
	}

	var plan, state InstanceModel

	diags := req.Plan.Get(ctx, &plan)
	resp.Diagnostics.Append(diags...)

	if resp.Diagnostics.HasError() {
		return
	}

	diags = req.State.Get(ctx, &state)
	resp.Diagnostics.Append(diags...)

	if resp.Diagnostics.HasError() {
		return
	}

	services, ok := resolveHostServices(r.client, plan.Host, &resp.Diagnostics)
	if !ok {
		return
	}

	svc := services.Instance

	name := plan.Name.ValueString()

	r.applyUpdateChanges(ctx, svc, name, plan, state, resp)

	if resp.Diagnostics.HasError() {
		return
	}

	r.refreshInstance(ctx, svc, &plan)
	resp.State.Set(ctx, &plan)
}

// Delete removes the instance from Lima.
func (r *instanceResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	if r.client == nil {
		resp.Diagnostics.AddError("Provider Not Configured", "The Lima provider was not configured.")

		return
	}

	var model InstanceModel

	diags := req.State.Get(ctx, &model)
	resp.Diagnostics.Append(diags...)

	if resp.Diagnostics.HasError() {
		return
	}

	services, ok := resolveHostServices(r.client, model.Host, &resp.Diagnostics)
	if !ok {
		return
	}

	deleteHostResource(ctx, model.Name.ValueString(), services.Instance.DeleteInstance,
		domain.ErrInstanceNotFound, "Unable to Delete Instance", &resp.Diagnostics)
}

// ImportState sets the ID, host, and name attributes from the import ID.
func (r *instanceResource) ImportState(
	ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse,
) {
	host, name, err := splitResourceID(req.ID)
	if err != nil {
		resp.Diagnostics.AddError("Invalid Import ID", err.Error())

		return
	}

	resource.ImportStatePassthroughID(ctx, path.Root(attrID), req, resp)
	diags := resp.State.SetAttribute(ctx, path.Root(attrHost), host)
	resp.Diagnostics.Append(diags...)
	diags = resp.State.SetAttribute(ctx, path.Root(attrName), name)
	resp.Diagnostics.Append(diags...)
}

// ModifyPlan validates the planned template at plan time: a missing template
// is an error (fail fast before any apply), a moving target is a warning
// listing its pinned versioned siblings. Best-effort like the snapshot
// check: every unreadable input silently skips validation.
func (r *instanceResource) ModifyPlan(
	ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse,
) {
	resp.Plan = req.Plan

	// A destroy plan removes the instance; there is no template to validate.
	if req.Plan.Raw.IsNull() {
		return
	}

	if r.client == nil {
		return
	}

	var plan InstanceModel

	diags := req.Plan.Get(ctx, &plan)
	resp.Diagnostics.Append(diags...)

	if diags.HasError() {
		return
	}

	ref, ok := templateToValidate(ctx, req, &plan, &resp.Diagnostics)
	if !ok {
		return
	}

	services, err := r.client.ForHost(hostFromModel(plan.Host))
	if err != nil {
		return
	}

	if services.Host == nil {
		return
	}

	info, err := services.Host.Info(ctx)
	if err != nil {
		return
	}

	validateTemplateRef(ref, info.Templates, &resp.Diagnostics)
}

// templateToValidate extracts the template reference to validate from the
// plan, or reports whether validation must be skipped. Skips: a null or
// unknown template; an unknown host (hostFromModel would coerce it to the
// local host, and validating against the wrong catalogue would produce
// false errors); an unreadable state; an unchanged template — no re-warning
// on unrelated diffs. A create has a null state, so it always validates.
func templateToValidate(
	ctx context.Context, req resource.ModifyPlanRequest, plan *InstanceModel, diags *diag.Diagnostics,
) (string, bool) {
	if plan.Template.IsNull() || plan.Template.IsUnknown() {
		return "", false
	}

	if plan.Host.IsUnknown() {
		return "", false
	}

	if !req.State.Raw.IsNull() {
		var state InstanceModel

		stateDiags := req.State.Get(ctx, &state)
		diags.Append(stateDiags...)

		if stateDiags.HasError() || plan.Template.Equal(state.Template) {
			return "", false
		}
	}

	return plan.Template.ValueString(), true
}

// validateTemplateRef checks one template reference against the host's
// catalogue. References without the template: prefix are local file paths.
// Catalogue references mirror Lima's templatestore resolution: :// refs and
// non-YAML extensions (foo.sh) are skipped — the catalogue only lists .yaml
// files — and a .yaml suffix normalizes to the catalogue name. Missing
// references are errors; moving targets are warnings listing their pinned
// versioned siblings.
func validateTemplateRef(ref string, catalogue []domain.TemplateInfo, diags *diag.Diagnostics) {
	if !strings.HasPrefix(ref, templateRefPrefix) {
		validateLocalTemplatePath(ref, diags)

		return
	}

	name := strings.TrimPrefix(ref, templateRefPrefix)

	if strings.Contains(name, "://") || skipsCatalogue(name) {
		return
	}

	validateCatalogueTemplate(ref, name, catalogue, diags)
}

// skipsCatalogue reports whether a catalogue reference resolves to a file
// the catalogue never lists. Lima's templatestore appends .yaml when the
// name has no extension or a digit extension ("ubuntu-24.04" →
// "ubuntu-24.04.yaml"); any other extension ("foo.sh") resolves as-is, and
// the catalogue only lists .yaml files. A ".yaml" extension resolves to a
// catalogue entry — the suffix normalizes away in the membership check.
func skipsCatalogue(name string) bool {
	ext := filepath.Ext(name)

	return len(ext) >= 2 && !unicode.IsDigit(rune(ext[1])) && ext != ".yaml"
}

// validateCatalogueTemplate checks that a catalogue reference exists and
// warns when it is a moving target. The reference matches when the catalogue
// lists the name as-is or with a .yaml suffix stripped (template:docker.yaml
// resolves at apply, the catalogue lists docker).
func validateCatalogueTemplate(ref, name string, catalogue []domain.TemplateInfo, diags *diag.Diagnostics) {
	normalized := strings.TrimSuffix(name, ".yaml")

	exact := catalogueContains(catalogue, name)
	pinned := catalogueContains(catalogue, normalized)

	if !exact && !pinned {
		diags.AddError("Template Not Found", fmt.Sprintf(
			"template %q is not in the host's template catalogue; "+
				"list the available templates with the lima_templates data source", ref))

		return
	}

	checkedName := name
	if !exact {
		checkedName = normalized
	}

	if movingTargetNames(catalogue)[checkedName] {
		diags.AddWarning("Template Is a Moving Target", fmt.Sprintf(
			"template %q is a moving target: Lima updates it over time; "+
				"prefer a pinned versioned sibling (%s) for reproducible plans",
			ref, strings.Join(versionedSiblings(checkedName, catalogue), ", ")))
	}
}

// catalogueContains reports whether the catalogue lists the template name.
func catalogueContains(catalogue []domain.TemplateInfo, name string) bool {
	return slices.ContainsFunc(catalogue, func(tmpl domain.TemplateInfo) bool {
		return tmpl.Name == name
	})
}

// validateLocalTemplatePath checks that a local template file exists,
// mirroring Lima's templateExists: a regular file OR a directory.
func validateLocalTemplatePath(templatePath string, diags *diag.Diagnostics) {
	if !templateFileExists(templatePath) {
		diags.AddError("Template File Not Found", fmt.Sprintf(
			"template file %q does not exist on the host", templatePath))
	}
}

// templateFileExists mirrors Lima's templateExists.
func templateFileExists(templatePath string) bool {
	info, err := os.Stat(templatePath)
	if err != nil {
		return false
	}

	return info.Mode().IsRegular() || info.IsDir()
}

// applyUpdateChanges applies the protection, autostart, and edit-or-power
// state changes to the instance. Failures are added to resp.Diagnostics;
// callers must check resp.Diagnostics.HasError() before continuing.
func (r *instanceResource) applyUpdateChanges(
	ctx context.Context,
	svc domain.InstanceService,
	name string,
	plan, state InstanceModel,
	resp *resource.UpdateResponse,
) {
	err := r.applyProtected(ctx, svc, name, plan.Protected, state.Protected)
	if err != nil {
		sum, detail := serviceError(err, "Unable to Update Instance Protection")
		resp.Diagnostics.AddError(sum, detail)

		return
	}

	err = r.applyAutostart(ctx, svc, name, plan, state)
	if err != nil {
		sum, detail := serviceError(err, "Unable to Update Instance Autostart")
		resp.Diagnostics.AddError(sum, detail)

		return
	}

	if instanceEditChanged(&plan, &state) {
		r.applyEdit(ctx, svc, name, plan, state, resp)

		return
	}

	degraded, err := r.applyRunning(ctx, svc, name, plan.Running, state.Running)
	if err != nil {
		sum, detail := serviceError(err, "Unable to Update Instance Power State")
		resp.Diagnostics.AddError(sum, detail)

		return
	}

	if degraded {
		addDegradedStartWarning(&resp.Diagnostics, name)
	}
}

// validateInstanceName checks that the name is valid and returns it trimmed.
func validateInstanceName(name types.String) (string, bool) {
	if name.IsNull() || name.IsUnknown() {
		return "", false
	}

	trimmed := strings.TrimSpace(name.ValueString())
	if trimmed == "" {
		return "", false
	}

	return trimmed, true
}

// createInstance creates or clones the instance based on the config.
func (r *instanceResource) createInstance(
	ctx context.Context, svc domain.InstanceService, name string, cfg *domain.InstanceConfig,
) error {
	var err error

	if cfg.CloneFrom != "" {
		err = svc.CloneInstance(ctx, cfg.CloneFrom, name, cfg)
	} else {
		err = svc.CreateInstance(ctx, name, cfg)
	}

	if err != nil {
		return fmt.Errorf("create instance: %w", err)
	}

	return nil
}

// execLifecycleOnCreate executes the on_create lifecycle command if set.
func (r *instanceResource) execLifecycleOnCreate(
	ctx context.Context, svc domain.InstanceService, name string, lcObj types.Object, resp *resource.CreateResponse,
) {
	lc := LifecycleCommandFromObject(lcObj)
	if lc == nil || lc.OnCreate == "" {
		return
	}

	err := svc.ExecInInstance(ctx, name, lc.OnCreate)
	if err != nil {
		resp.Diagnostics.AddWarning(
			"Lifecycle Command Failed",
			"Instance created but on_create command failed: "+err.Error(),
		)
	}
}

// execLifecycleOnUpdate executes the on_update lifecycle command if set.
func (r *instanceResource) execLifecycleOnUpdate(
	ctx context.Context, svc domain.InstanceService, name string, lcObj types.Object, resp *resource.UpdateResponse,
) {
	lc := LifecycleCommandFromObject(lcObj)
	if lc == nil || lc.OnUpdate == "" {
		return
	}

	err := svc.ExecInInstance(ctx, name, lc.OnUpdate)
	if err != nil {
		resp.Diagnostics.AddWarning(
			"Lifecycle Command Failed",
			"Instance updated but on_update command failed: "+err.Error(),
		)
	}
}

// applyEdit applies in-place edits with the power-state orchestration Lima
// requires: limactl edit refuses running instances, so the VM is stopped first
// when running, edited, and the desired power state restored. The live
// instance is inspected once, up front; list edits go through editListEntries
// (template preservation + no-op guards) and the whole stop/edit/restore cycle
// is skipped when nothing would actually change. Diagnostics are appended to
// resp; callers must check resp.Diagnostics.HasError() before continuing.
func (r *instanceResource) applyEdit(
	ctx context.Context,
	svc domain.InstanceService,
	name string,
	plan, state InstanceModel,
	resp *resource.UpdateResponse,
) {
	inst, err := svc.ListInstance(ctx, name)
	if err != nil {
		sum, detail := serviceError(err, "Unable to Edit Instance")
		resp.Diagnostics.AddError(sum, detail)

		return
	}

	editCfg, cfgErr := editConfigFromPlan(&plan)
	if cfgErr != nil {
		sum, detail := serviceError(cfgErr, "Unable to Edit Instance")
		resp.Diagnostics.AddError(sum, detail)

		return
	}

	editListEntries(inst, &state, editCfg)

	if !editNeeded(&plan, &state, editCfg) {
		return
	}

	err = r.stopForEdit(ctx, svc, inst)
	if err != nil {
		sum, detail := serviceError(err, "Unable to Edit Instance")
		resp.Diagnostics.AddError(sum, detail)

		return
	}

	err = svc.EditInstance(ctx, name, editCfg)
	if err != nil {
		r.reportEditFailure(ctx, svc, inst, name, err, resp)

		return
	}

	degraded, err := r.restoreRunning(ctx, svc, name, plan.Running, state.Running)
	if err != nil {
		r.recoverAfterFailedRestore(ctx, svc, &plan, name, err, resp)

		return
	}

	if degraded {
		addDegradedStartWarning(&resp.Diagnostics, name)
	}

	r.execLifecycleOnUpdate(ctx, svc, name, plan.LifecycleCommand, resp)
}

// refreshInstance re-reads live state and fills the model. Not fatal on failure:
// the model already holds good config values, and the next refresh fills the rest.
func (r *instanceResource) refreshInstance(ctx context.Context, svc domain.InstanceService, model *InstanceModel) {
	if model == nil {
		// coverage: callers always pass a non-nil model; this guard is
		// defensive against a nil argument that cannot reach this function.
		return
	}

	inst, err := svc.ListInstance(ctx, model.Name.ValueString())
	if err != nil {
		return
	}

	model.ApplyInstance(inst)
}

// reportCreateError turns a createInstance failure into a diagnostic: a
// post-create failure recovers the partially created instance into state
// (the VM exists); any other error — including an already-existing name —
// is reported as-is and leaves state untouched.
func (r *instanceResource) reportCreateError(
	ctx context.Context, svc domain.InstanceService, model *InstanceModel, name string,
	cause error, resp *resource.CreateResponse,
) {
	if errors.Is(cause, domain.ErrPostCreateFailure) {
		r.recoverPartialCreate(ctx, svc, model, name, cause, resp)

		return
	}

	sum, detail := serviceError(cause, "Unable to Create Instance")
	resp.Diagnostics.AddError(sum, detail)
}

// recoverPartialCreate records a partially created instance in state after a
// post-create failure. The VM exists (limactl create or clone succeeded
// moments earlier), so the plan model is written to state with running=false
// plus a best-effort refresh (live values win when readable), letting tofu
// destroy clean it up and the next apply converge. The diagnostic names the
// failed step and both remedies.
func (r *instanceResource) recoverPartialCreate(
	ctx context.Context, svc domain.InstanceService, model *InstanceModel, name string,
	cause error, resp *resource.CreateResponse,
) {
	model.ID = types.StringValue(qualifyResourceID(hostFromModel(model.Host), name))
	model.Running = types.BoolValue(false)
	r.refreshInstance(ctx, svc, model)
	resp.State.Set(ctx, model)

	resp.Diagnostics.AddError(
		"Instance Created but Post-Create Step Failed",
		fmt.Sprintf("The Lima instance %q was created, but a post-create step failed: %s. "+
			"The instance is recorded in state so 'tofu destroy' removes it; "+
			"the next apply retries the failed step.", name, cause),
	)
}

// reportEditFailure turns an EditInstance failure into a diagnostic: when the
// VM was stopped for the edit, its original power state is best-effort
// restored first and the detail says what happened. Prior state is preserved
// (the config was not applied).
func (r *instanceResource) reportEditFailure(
	ctx context.Context, svc domain.InstanceService, inst domain.Instance, name string,
	cause error, resp *resource.UpdateResponse,
) {
	sum, detail := serviceError(cause, "Unable to Edit Instance")
	detail, degraded := r.restorePowerAfterEditFailure(ctx, svc, inst, name, detail)
	resp.Diagnostics.AddError(sum, detail)

	if degraded {
		addDegradedStartWarning(&resp.Diagnostics, name)
	}
}

// restorePowerAfterEditFailure best-effort returns the VM to its original
// power state after a failed edit: the VM was stopped for the edit, so when
// the pre-fetch showed it running, start it again. Returns the detail extended
// with what happened to power, and degraded when the start was degraded.
func (r *instanceResource) restorePowerAfterEditFailure(
	ctx context.Context, svc domain.InstanceService, inst domain.Instance, name, detail string,
) (string, bool) {
	if !strings.EqualFold(inst.Status, statusRunning) {
		return detail, false
	}

	degraded, startErr := startInstanceWithTolerance(ctx, svc, name)

	switch {
	case startErr != nil:
		return detail + ". Power state could not be restored: the instance is stopped", false
	case degraded:
		return detail + ". Power state was restored in a degraded state", true
	default:
		return detail + ". Power state was restored", false
	}
}

// recoverAfterFailedRestore records truthful state after the edit was applied
// but the power-state restore failed: the plan model (the config WAS applied)
// with running=false plus a best-effort refresh (live values win when
// readable), and a dedicated error naming the remedies. The framework
// persists state set alongside an error diagnostic.
func (r *instanceResource) recoverAfterFailedRestore(
	ctx context.Context, svc domain.InstanceService, model *InstanceModel, name string,
	cause error, resp *resource.UpdateResponse,
) {
	model.ID = types.StringValue(qualifyResourceID(hostFromModel(model.Host), name))
	model.Running = types.BoolValue(false)
	r.refreshInstance(ctx, svc, model)
	resp.State.Set(ctx, model)

	resp.Diagnostics.AddError(
		"Instance Updated but Restart Failed",
		fmt.Sprintf("The Lima instance %q was edited, but the restart after the edit failed: %s. "+
			"The instance is recorded in state as stopped, so the next apply retries the start "+
			"and 'tofu destroy' removes it.", name, cause),
	)
}

// applyProtected applies the protected state change when the plan differs.
func (r *instanceResource) applyProtected(
	ctx context.Context, svc domain.InstanceService, name string, plan, state types.Bool,
) error {
	if !knownBool(plan) || !knownBool(state) || plan.ValueBool() == state.ValueBool() {
		return nil
	}

	if plan.ValueBool() {
		err := svc.ProtectInstance(ctx, name)
		if err != nil {
			return fmt.Errorf("protect instance: %w", err)
		}

		return nil
	}

	err := svc.UnprotectInstance(ctx, name)
	if err != nil {
		return fmt.Errorf("unprotect instance: %w", err)
	}

	return nil
}

// applyAutostart applies the autostart state change when the plan differs.
// Enabling also re-applies when the declarative flags (condition, keep-alive)
// changed while autostart stays on, so the flags stay truthful without a
// manual off/on toggle.
func (r *instanceResource) applyAutostart(
	ctx context.Context, svc domain.InstanceService, name string, plan, state InstanceModel,
) error {
	if !knownBool(plan.Autostart) || !knownBool(state.Autostart) {
		return nil
	}

	planOn, stateOn := plan.Autostart.ValueBool(), state.Autostart.ValueBool()

	if planOn == stateOn {
		if !planOn || autostartFlagsUnchanged(plan, state) {
			return nil
		}
	} else if !planOn {
		err := svc.DisableAutostart(ctx, name)
		if err != nil {
			return fmt.Errorf("disable autostart: %w", err)
		}

		return nil
	}

	err := svc.EnableAutostart(ctx, name,
		plan.AutostartCondition.ValueString(),
		knownBool(plan.AutostartKeepAlive) && plan.AutostartKeepAlive.ValueBool())
	if err != nil {
		return fmt.Errorf("enable autostart: %w", err)
	}

	return nil
}

// autostartFlagsUnchanged reports whether the declarative autostart flags are
// equal in plan and state.
func autostartFlagsUnchanged(plan, state InstanceModel) bool {
	return plan.AutostartCondition.Equal(state.AutostartCondition) &&
		plan.AutostartKeepAlive.Equal(state.AutostartKeepAlive)
}

// startInstanceWithTolerance starts the VM and tolerates a degraded start:
// limactl start can exit non-zero while the instance is actually running
// (e.g. a slow guest agent). In that case degraded is true and the caller
// warns instead of failing; a failed re-inspection keeps the original error.
func startInstanceWithTolerance(
	ctx context.Context, svc domain.InstanceService, name string,
) (bool, error) {
	err := svc.StartInstance(ctx, name)
	if err == nil {
		return false, nil
	}

	inst, listErr := svc.ListInstance(ctx, name)
	if listErr == nil && strings.EqualFold(inst.Status, statusRunning) {
		return true, nil
	}

	return false, fmt.Errorf("start instance: %w", err)
}

// addDegradedStartWarning records the degraded-start warning: limactl
// reported a degraded start, but the instance is running.
func addDegradedStartWarning(diags *diag.Diagnostics, name string) {
	diags.AddWarning(
		"Instance Started in Degraded State",
		fmt.Sprintf("limactl reported a degraded start for instance %q, but the instance is "+
			"running. Guest provisioning and lifecycle commands may behave unexpectedly; "+
			"investigate with 'limactl show %s'", name, name),
	)
}

// startIfRunning starts the VM when the desired running state is known and
// true. Used on create (so lifecycle on_create runs against a booted guest)
// and after in-place edits (to restore power state). Unset or false is a
// no-op. Returns degraded when the start failed but the VM is running.
func (r *instanceResource) startIfRunning(
	ctx context.Context, svc domain.InstanceService, name string, running types.Bool,
) (bool, error) {
	if !knownBool(running) || !running.ValueBool() {
		return false, nil
	}

	return startInstanceWithTolerance(ctx, svc, name)
}

// applyRunning applies the running state change when the plan differs.
// Returns degraded when a start failed but the VM is running.
func (r *instanceResource) applyRunning(
	ctx context.Context, svc domain.InstanceService, name string, plan, state types.Bool,
) (bool, error) {
	if !knownBool(plan) || !knownBool(state) || plan.ValueBool() == state.ValueBool() {
		return false, nil
	}

	if plan.ValueBool() {
		return startInstanceWithTolerance(ctx, svc, name)
	}

	err := svc.StopInstance(ctx, name)
	if err != nil {
		return false, fmt.Errorf("stop instance: %w", err)
	}

	return false, nil
}

// stopForEdit stops the VM when it is running. limactl edit refuses running
// instances, and limactl stop refuses stopped ones, so the live status is
// checked first. The caller pre-fetches the instance (one inspect per edit).
func (r *instanceResource) stopForEdit(
	ctx context.Context, svc domain.InstanceService, inst domain.Instance,
) error {
	if !strings.EqualFold(inst.Status, statusRunning) {
		return nil
	}

	err := svc.StopInstance(ctx, inst.Name)
	if err != nil {
		return fmt.Errorf("stop instance: %w", err)
	}

	return nil
}

// restoreRunning starts the VM after an in-place edit when the desired power
// state is true. The plan value wins; when it is not known, the previous state
// value is used, so an edit does not silently leave a running VM stopped.
// Returns degraded when the start failed but the VM is running.
func (r *instanceResource) restoreRunning(
	ctx context.Context, svc domain.InstanceService, name string, plan, state types.Bool,
) (bool, error) {
	desired := plan
	if !knownBool(desired) {
		desired = state
	}

	if !knownBool(desired) || !desired.ValueBool() {
		return false, nil
	}

	return startInstanceWithTolerance(ctx, svc, name)
}

// instanceEditChanged reports whether any in-place edit attribute changed:
// scalar attributes or any of the three declared lists.
func instanceEditChanged(plan, state *InstanceModel) bool {
	return scalarEditChanged(plan, state) ||
		listAttrChanged(plan.Mounts, state.Mounts, MountsFromList) ||
		listAttrChanged(plan.PortForwards, state.PortForwards, PortForwardsFromList) ||
		listAttrChanged(plan.AdditionalDisks, state.AdditionalDisks, AdditionalDisksFromList)
}

// scalarEditChanged reports whether any scalar in-place edit attribute changed.
func scalarEditChanged(plan, state *InstanceModel) bool {
	return plan.CPUs.ValueInt64() != state.CPUs.ValueInt64() ||
		plan.Memory.ValueString() != state.Memory.ValueString() ||
		plan.Disk.ValueString() != state.Disk.ValueString() ||
		plan.VMType.ValueString() != state.VMType.ValueString() ||
		plan.MountType.ValueString() != state.MountType.ValueString()
}

// listAttrChanged compares two list attributes as declared entries: null and
// [] are equivalent; unpack errors count as changed (the edit will surface the
// real error).
func listAttrChanged[T any](plan, state types.List, unpack func(types.List) ([]T, error)) bool {
	planVal, planErr := unpack(plan)
	stateVal, stateErr := unpack(state)

	if planErr != nil || stateErr != nil {
		return true
	}

	return listsDiffer(planVal, stateVal)
}

// listsDiffer compares two unpacked list values: nil and empty slices are
// equivalent; anything else is compared deeply (pointers are followed).
func listsDiffer(a, b any) bool {
	if sliceEmpty(a) && sliceEmpty(b) {
		return false
	}

	return !reflect.DeepEqual(a, b)
}

// sliceEmpty reports whether v is not a slice or is an empty slice (nil
// included): the declared-entry view of null and [].
func sliceEmpty(v any) bool {
	rv := reflect.ValueOf(v)

	return rv.Kind() != reflect.Slice || rv.Len() == 0
}

// editConfigFromPlan builds a minimal config for an in-place edit. Only
// attributes limactl edit can change are carried (cpus/memory/disk/vm_type/
// mount_type plus the declared list entries); everything else is re-rendered
// from the live instance. Null and [] lists both carry nil: no declared
// entries.
func editConfigFromPlan(plan *InstanceModel) (*domain.InstanceConfig, error) {
	cfg := new(domain.InstanceConfig)
	cfg.CPUs = int(plan.CPUs.ValueInt64())
	cfg.Memory = plan.Memory.ValueString()
	cfg.Disk = plan.Disk.ValueString()
	cfg.VMType = domain.InstanceType(plan.VMType.ValueString())
	cfg.MountType = domain.MountType(plan.MountType.ValueString())

	var err error

	cfg.Mounts, err = MountsFromList(plan.Mounts)
	if err != nil {
		return nil, fmt.Errorf("mounts: %w", err)
	}

	cfg.PortForwards, err = PortForwardsFromList(plan.PortForwards)
	if err != nil {
		return nil, fmt.Errorf("port_forwards: %w", err)
	}

	cfg.AdditionalDisks, err = AdditionalDisksFromList(plan.AdditionalDisks)
	if err != nil {
		return nil, fmt.Errorf("additional_disks: %w", err)
	}

	if len(cfg.Mounts) == 0 {
		cfg.Mounts = nil
	}

	if len(cfg.PortForwards) == 0 {
		cfg.PortForwards = nil
	}

	if len(cfg.AdditionalDisks) == 0 {
		cfg.AdditionalDisks = nil
	}

	return cfg, nil
}

// editNeeded reports whether the edit config carries anything to change: a
// scalar attribute, or a list that survived preservation and the no-op guards
// in editListEntries.
func editNeeded(plan, state *InstanceModel, cfg *domain.InstanceConfig) bool {
	return scalarEditChanged(plan, state) ||
		cfg.Mounts != nil || cfg.PortForwards != nil || cfg.AdditionalDisks != nil
}

// parseConfigView parses the live instance's defaulted Lima config. ok is
// false when the config is absent or cannot be parsed; callers then skip list
// edits silently (scalars still edit).
func parseConfigView(inst domain.Instance) (domain.InstanceConfigView, bool) {
	var view domain.InstanceConfigView

	if len(inst.Config) == 0 {
		return view, false
	}

	var parsed domain.InstanceConfigView

	err := json.Unmarshal(inst.Config, &parsed)
	if err != nil {
		return view, false
	}

	return parsed, true
}

// editListEntries rewrites the three list fields of cfg for in-place edit.
// Unchanged lists (plan ≡ state) are dropped so they never reach --set.
// Changed lists are merged with the live template contributions and guarded
// against no-op edits. An unparseable live config drops all three lists
// silently; plain-mode instances drop mounts and port forwards (Lima nils
// them there) but still edit additional disks.
func editListEntries(inst domain.Instance, state *InstanceModel, cfg *domain.InstanceConfig) {
	view, ok := parseConfigView(inst)
	if !ok {
		cfg.Mounts = nil
		cfg.PortForwards = nil
		cfg.AdditionalDisks = nil

		return
	}

	applyMountListEdit(cfg, view, state.Mounts)
	applyPortForwardListEdit(cfg, view, state.PortForwards)
	applyDiskListEdit(cfg, view, state.AdditionalDisks)
}

// applyMountListEdit finalizes cfg.Mounts: unchanged → nil; plain mode → nil;
// otherwise declared entries plus preserved template entries, dropped when the
// merged list already matches the live config.
func applyMountListEdit(cfg *domain.InstanceConfig, view domain.InstanceConfigView, stateList types.List) {
	if cfg.Mounts == nil {
		return
	}

	previous, previousOK := declaredMounts(stateList)

	if previousOK && !listsDiffer(cfg.Mounts, previous) {
		cfg.Mounts = nil

		return
	}

	if view.Plain != nil && *view.Plain {
		cfg.Mounts = nil

		return
	}

	final := mergeMountsForEdit(cfg.Mounts, preservedMounts(view.Mounts, previous))

	if mountsEditIsNoOp(final, view.Mounts) {
		cfg.Mounts = nil

		return
	}

	cfg.Mounts = final
}

func applyPortForwardListEdit(cfg *domain.InstanceConfig, view domain.InstanceConfigView, stateList types.List) {
	if cfg.PortForwards == nil {
		return
	}

	previous, previousOK := declaredPortForwards(stateList)

	if previousOK && !listsDiffer(cfg.PortForwards, previous) {
		cfg.PortForwards = nil

		return
	}

	if view.Plain != nil && *view.Plain {
		cfg.PortForwards = nil

		return
	}

	final := mergePortForwardsForEdit(cfg.PortForwards, preservedPortForwards(view.PortForwards, previous))

	if portForwardsEditIsNoOp(final, view.PortForwards) {
		cfg.PortForwards = nil

		return
	}

	cfg.PortForwards = final
}

func applyDiskListEdit(cfg *domain.InstanceConfig, view domain.InstanceConfigView, stateList types.List) {
	if cfg.AdditionalDisks == nil {
		return
	}

	previous, previousOK := declaredDisks(stateList)

	if previousOK && !listsDiffer(cfg.AdditionalDisks, previous) {
		cfg.AdditionalDisks = nil

		return
	}

	final := mergeDisksForEdit(cfg.AdditionalDisks, preservedDisks(view.AdditionalDisks, previous))

	if disksEditIsNoOp(final, view.AdditionalDisks) {
		cfg.AdditionalDisks = nil

		return
	}

	cfg.AdditionalDisks = final
}

// declaredMounts unpacks the state's declared mounts. A malformed state list
// yields nil entries (preserve everything live) and previousOK=false (the
// list counts as changed).
func declaredMounts(stateList types.List) ([]domain.MountShape, bool) {
	declared, err := MountsFromList(stateList)
	if err != nil {
		return nil, false
	}

	return declared, true
}

func declaredPortForwards(stateList types.List) ([]domain.PortForwardShape, bool) {
	declared, err := PortForwardsFromList(stateList)
	if err != nil {
		return nil, false
	}

	return declared, true
}

func declaredDisks(stateList types.List) ([]domain.AdditionalDisk, bool) {
	declared, err := AdditionalDisksFromList(stateList)
	if err != nil {
		return nil, false
	}

	return declared, true
}

// knownBool reports whether the value is neither null nor unknown.
func knownBool(b types.Bool) bool {
	return !b.IsNull() && !b.IsUnknown()
}
