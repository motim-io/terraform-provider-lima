package provider

import (
	"context"
	"maps"

	"github.com/hashicorp/terraform-plugin-framework-timeouts/resource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	booldefault "github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	boolplanmodifier "github.com/hashicorp/terraform-plugin-framework/resource/schema/boolplanmodifier"
	planmodifier "github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	stringdefault "github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	stringplanmodifier "github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// Schema defines the instance attributes.
func (r *instanceResource) Schema(ctx context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	attrs := instanceSchemaAttributes()
	attrs[attrTimeouts] = timeouts.AttributesAll(ctx)

	resp.Schema = schema.Schema{
		MarkdownDescription: "Manages a Lima VM instance.",
		Attributes:          attrs,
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
			Required:    true,
			Description: "Lima instance name. Changes rename the instance in place (`limactl rename`).",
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
			PlanModifiers: []planmodifier.String{replaceOnRealChangeString{}},
			Description: "Lima template reference (e.g. `template:ubuntu`) or a local template file path. " +
				"Mutually exclusive with `images`.",
		},
		attrConfig: schema.StringAttribute{
			Optional:      true,
			PlanModifiers: []planmodifier.String{replaceOnRealChangeString{}},
			Description: "Full Lima YAML document. Overlays on top of `template` when both are set. " +
				"An explicit `null` removes a key the template contributed (e.g. `mounts: null` " +
				"drops the template's mounts); a typed attribute set for the same key wins.",
		},
		attrImages: schema.ListNestedAttribute{
			Optional:      true,
			PlanModifiers: []planmodifier.List{replaceOnRealChangeList{}},
			Description:   "Disk images for the instance. Mutually exclusive with `template`.",
			NestedObject: schema.NestedAttributeObject{
				Attributes: imageAttributes(),
			},
		},
		attrCloneFrom: schema.StringAttribute{
			Optional:      true,
			PlanModifiers: []planmodifier.String{replaceOnRealChangeString{}},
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
			Validators:  []validator.Int64{newCpusValidator()},
			Description: "Number of virtual CPUs.",
		},
		attrMemory: schema.StringAttribute{
			Optional: true,
			Description: "Memory size (e.g. `4GiB`, `8192MiB`). Passed verbatim to Lima at create, " +
				"where every suffix is binary (1024-based) and case-insensitive: `4GB` equals `4GiB`, " +
				"and a bare number is bytes. In-place edits parse sizes with `lima_disk.size` " +
				"semantics (IEC 1024-based, decimal 1000-based).",
		},
		attrDisk: schema.StringAttribute{
			Optional: true,
			PlanModifiers: []planmodifier.String{
				growOnlySize{},
			},
			Description: "Root disk size (e.g. `50GiB`). Same unit semantics as `memory`. " +
				"Shrinking is blocked at plan time.",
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
			PlanModifiers: []planmodifier.String{replaceOnRealChangeString{}},
			Description:   "Machine architecture (e.g. `x86_64`, `aarch64`).",
		},
		attrTimezone: schema.StringAttribute{
			Optional:      true,
			PlanModifiers: []planmodifier.String{replaceOnRealChangeString{}},
			Description:   "Timezone (e.g. `America/Sao_Paulo`).",
		},
		attrMinimumLimaVersion: schema.StringAttribute{
			Optional:      true,
			PlanModifiers: []planmodifier.String{replaceOnRealChangeString{}},
			Description:   "Minimum required Lima version.",
		},
		attrOS: schema.StringAttribute{
			Optional:      true,
			PlanModifiers: []planmodifier.String{replaceOnRealChangeString{}},
			Description:   "Guest OS (e.g. `macOS`, `Linux`, `Windows`).",
		},
		attrGuestInstallPrefix: schema.StringAttribute{
			Optional:      true,
			PlanModifiers: []planmodifier.String{replaceOnRealChangeString{}},
			Description:   "Prefix for guest-side installs.",
		},
		attrMessage: schema.StringAttribute{
			Optional:      true,
			PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplaceIfConfigured()},
			Description:   "Lima message for the instance.",
		},
	}
}

// instanceScalarReplaceBoolAttributes returns the bool attributes. Most require
// replacement when they change; mount_inotify and nested_virtualization are
// editable in place (see applyEdit). Also carries the CLI-applied protected flag.
func instanceScalarReplaceBoolAttributes() map[string]schema.Attribute {
	return map[string]schema.Attribute{
		attrMountInotify: schema.BoolAttribute{
			Optional:    true,
			Description: "Enable inotify for host-guest mounts. Editable in place.",
		},
		attrUpgradePackages: schema.BoolAttribute{
			Optional:      true,
			PlanModifiers: []planmodifier.Bool{replaceOnRealChangeBool{}},
			Description:   "Upgrade installed packages during the first boot.",
		},
		attrPropagateProxyEnv: schema.BoolAttribute{
			Optional:      true,
			PlanModifiers: []planmodifier.Bool{replaceOnRealChangeBool{}},
			Description:   "Propagate proxy environment variables into the guest.",
		},
		attrTPM: schema.BoolAttribute{
			Optional:      true,
			PlanModifiers: []planmodifier.Bool{replaceOnRealChangeBool{}},
			Description:   "Enable /dev/tpm in the guest.",
		},
		attrNestedVirtualization: schema.BoolAttribute{
			Optional:    true,
			Description: "Enable nested virtualization. Editable in place.",
		},
		attrPlain: schema.BoolAttribute{
			Optional:      true,
			PlanModifiers: []planmodifier.Bool{replaceOnRealChangeBool{}},
			Description: "Disable Lima extra features (containerd, DNS, etc.). " +
				"Mounts and port forwards are ignored when plain mode is enabled.",
		},
		attrProtected: schema.BoolAttribute{
			Optional:      true,
			Computed:      true,
			PlanModifiers: []planmodifier.Bool{boolplanmodifier.UseStateForUnknown()},
			Description:   "Enable Lima deletion protection.",
		},
		attrRunning: schema.BoolAttribute{
			Optional:      true,
			Computed:      true,
			PlanModifiers: []planmodifier.Bool{boolplanmodifier.UseStateForUnknown()},
			Description: "Desired power state. `true` starts the VM so `on_create` runs on a booted guest; " +
				"`false` stops it. A failed graceful stop is retried once with `limactl stop --force`.",
		},
	}
}

// instanceAutostartAttributes returns the autostart attributes: the boolean
// switch plus the declarative condition/keep-alive/user flags applied through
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
		attrAutostartUser: schema.StringAttribute{
			Optional: true,
			Description: "macOS-only: the username the instance runs as when " +
				"`autostart_condition = \"boot\"`. Defaults to the current user " +
				"(`$USER`). Lima ignores it under any other condition.",
		},
	}
}

// instanceListMapAttributes returns the list/map attributes. Most require
// replacement when they change; dns, block_devices and param are editable in
// place (see applyEdit).
func instanceListMapAttributes() map[string]schema.Attribute {
	return map[string]schema.Attribute{
		attrDNS: schema.ListAttribute{
			Optional:    true,
			ElementType: types.StringType,
			Description: "DNS servers to use inside the guest. Editable in place; declaring DNS " +
				"disables Lima's host resolver (the two are mutually exclusive).",
		},
		attrBlockDevices: schema.ListAttribute{
			Optional:    true,
			ElementType: types.StringType,
			Description: "Host block devices to attach to the instance (e.g. `/dev/disk4`); " +
				"Lima attaches them to the guest rather than excluding them. Editable in place. " +
				"Requires the `vz` backend and a privileged sudoers helper — generate it with " +
				"`limactl sudoers --block-device=<device>` and install it under " +
				"`/etc/sudoers.d/`; without it, starting the instance fails.",
		},
		attrMountTypesUnsupported: schema.ListAttribute{
			Optional:      true,
			PlanModifiers: []planmodifier.List{replaceOnRealChangeList{}},
			ElementType:   types.StringType,
			Description:   "Unsupported mount types.",
		},
		attrEnv: schema.MapAttribute{
			Optional:      true,
			PlanModifiers: []planmodifier.Map{replaceOnRealChangeMap{}},
			ElementType:   types.StringType,
			Description:   "Environment variables exported to the guest.",
		},
		attrParam: schema.MapAttribute{
			Optional:    true,
			ElementType: types.StringType,
			Description: "Guest-side parameters. Editable in place; the declared map replaces " +
				"the live one wholesale.",
		},
	}
}

// instanceNestedAttributes returns the nested/list-of-object attributes. Most
// require replacement when they change; mounts, port_forwards, additional_disks,
// video, networks, vm_opts and ssh are editable in place (see applyEdit).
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
		attrFirmware: nestedObjectReplaceAttr("UEFI firmware configuration.", firmwareAttributes()),
		attrAudio:    nestedObjectReplaceAttr("Audio configuration.", audioAttributes()),
		attrVideo: nestedSingleAttr(
			"Video configuration. Editable in place; the declared block replaces the live one wholesale.",
			videoAttributes(),
		),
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
		attrNetworks: nestedListAttr(
			"Named networks for the instance. `name` refers to a managed lima_network resource or a "+
				"Lima-known network. Editable in place; the declared list replaces the live one wholesale.",
			networkAttributes(),
		),
		attrHostResolver: nestedObjectReplaceAttr("Host resolver configuration.", hostResolverAttributes()),
		attrNetworkOpts:  nestedObjectReplaceAttr("Network options.", networkOptsAttributes()),
		attrCACerts:      nestedObjectReplaceAttr("CA certificate configuration.", caCertsAttributes()),
		attrUserAccount:  nestedObjectReplaceAttr("Guest user configuration.", userAttributes()),
		attrVMOpts: nestedSingleAttr(
			"VM options (QEMU/VZ). Editable in place; the declared block replaces the live one wholesale.",
			vmOptsAttributes(),
		),
		attrOsOpts: nestedObjectReplaceAttr("OS-specific options (macOS/Windows).", osOptsAttributes()),
		attrSSH: nestedSingleAttr(
			"SSH configuration. Editable in place; the declared block replaces the live one wholesale.",
			sshAttributes(),
		),
	}
}

func instanceComputedAttributes() map[string]schema.Attribute {
	return map[string]schema.Attribute{
		attrConfigHash: computedString("SHA-256 hash of the resolved deterministic Lima configuration; " +
			"changes when the effective config drifts."),
		attrStatus: computedString("Normalized instance status: `running`, `stopped`, `creating`, " +
			"`broken`, or `unknown`."),
		attrRawStatus: computedString("Raw Lima instance status before normalization (e.g. `Running`, `Broken`)."),
		attrErrors: schema.ListAttribute{
			Computed:    true,
			ElementType: types.StringType,
			Description: "Guest errors reported by Lima for this instance.",
		},
		attrHostname:      computedString("Instance hostname."),
		attrDir:           computedString("Lima instance directory."),
		attrSSHAddress:    computedString("SSH address for the instance."),
		attrSSHConfigFile: computedString("SSH config file for the instance."),
		attrSSHLocalPort: schema.Int64Attribute{
			Computed:    true,
			Description: "Local port for the SSH connection.",
		},
		attrSSHUser:     computedString("Guest SSH user reported by Lima (config `user.name`)."),
		attrLimaVersion: computedString("Lima version that created the instance."),
		attrLifecycleCommand: schema.SingleNestedAttribute{
			Optional:    true,
			Description: "Commands to run inside the guest VM after create or update.",
			Attributes: map[string]schema.Attribute{
				attrOnCreate: schema.StringAttribute{
					Optional:    true,
					Description: "Command to run inside the guest after successful create.",
				},
				attrOnUpdate: schema.StringAttribute{
					Optional:    true,
					Description: "Command to run inside the guest after successful update (edit).",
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

// computedString builds a plain Computed string attribute.
func computedString(desc string) schema.StringAttribute {
	return schema.StringAttribute{
		Computed:    true,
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

// optionalIntValidated builds an Optional int64 attribute carrying the given
// plan-time validators.
func optionalIntValidated(desc string, validators ...validator.Int64) schema.Int64Attribute {
	attr := optionalInt(desc)
	attr.Validators = validators

	return attr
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
		PlanModifiers: []planmodifier.List{replaceOnRealChangeList{}},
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
		PlanModifiers: []planmodifier.Object{replaceOnRealChangeObject{}},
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
		attrGuestPort:       optionalIntValidated("Guest port.", newPortRangeValidator()),
		attrHostPort:        optionalIntValidated("Host port.", newPortRangeValidator()),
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
		attrName: optionalString("Name of the network (a managed lima_network resource reference). " +
			"Mutually exclusive with `socket`."),
		attrSocket:     optionalString("QEMU socket — mutually exclusive with `name`."),
		attrVZNAT:      optionalBool("Attach via vzNAT (VZ only, no root privilege required)."),
		attrMACAddress: optionalString("MAC address."),
		attrInterface:  optionalString("Interface name."),
		attrMetric:     optionalIntValidated("Routing metric.", newMetricValidator()),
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
		attrShell:            optionalString("Guest login shell (e.g. `/bin/zsh`), equivalent to `limactl edit --shell`."),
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
