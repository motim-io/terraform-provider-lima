package instance

import (
	"context"
	"fmt"
	"strings"

	int32validator "github.com/hashicorp/terraform-plugin-framework-validators/int32validator"
	int64validator "github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	stringvalidator "github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/boolplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/listplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/motim/terraform-provider-lima/internal/helpers"
	"github.com/motim/terraform-provider-lima/internal/lima"
)

// maxPort is the maximum valid TCP/UDP port number.
const maxPort = 65535

// Schema implements resource.Resource.
// (description, validators, plan modifiers). Splitting into helpers would hurt readability.
//
//nolint:funlen,maintidx // The instance resource has 50+ attributes, each requiring multiple fields
func (r *Resource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Manages a Lima virtual machine on the macOS host via the lima.ctl CLI.",
		Attributes: map[string]schema.Attribute{
			lima.AttrName: schema.StringAttribute{
				Required:    true,
				Description: "Name of the Lima instance. Must be unique on the host.",
				Validators:  []validator.String{nameValidator{}},
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplaceIf(
						IsNameChanged(),
						"",
						"Name change triggers an in-place rename via `lima.ctl rename`; "+
							"replacing the resource would destroy the existing instance",
					),
				},
			},
			"clone_from": schema.StringAttribute{
				Optional: true,
				Description: "Clone an existing instance by name. Mutually exclusive with `template`. " +
					"Requires replacement when changed.",
				PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"template": schema.StringAttribute{
				Optional: true,
				Description: "Base template: built-in name (e.g. ubuntu-24.04), local YAML path, " +
					"or template URL. Mutually exclusive with `raw_config`. Requires replacement when changed.",
				PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplaceIf(ReplaceOnRealChange(), "",
					"Template change triggers an in-place edit; replacing would destroy the existing instance")},
				Validators: []validator.String{nonEmptyValidator{}},
			},
			"raw_config": schema.StringAttribute{
				Optional: true,
				Computed: true,
				Description: "Full YAML instance configuration. Mutually exclusive with `template`. " +
					"Written verbatim to the Lima instance YAML; typed attributes still override via yq.",
			},
			"config_overrides": schema.StringAttribute{
				Optional: true,
				Description: "Additional yq expressions appended after typed attributes. " +
					"Last-resort mechanism for Lima features not yet mapped to schema attributes.",
			},
			"running": schema.BoolAttribute{
				Optional:    true,
				Computed:    true,
				Default:     booldefault.StaticBool(false),
				Description: "Whether the VM should be started. Defaults to false (instance is created stopped).",
			},
			"arch": schema.StringAttribute{
				Optional:      true,
				Computed:      true,
				Description:   "Machine architecture (x86_64, aarch64, ...). Requires replacement when changed.",
				PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"audio_device": schema.StringAttribute{
				Optional:      true,
				Description:   "Audio device backend (e.g. pa, coreaudio, none). Requires replacement when changed.",
				PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"audio_interface": schema.StringAttribute{
				Optional:      true,
				Description:   "Audio virtual hardware interface (hda or virtio). Requires replacement when changed.",
				PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"containerd": schema.StringAttribute{
				Optional:      true,
				Description:   "containerd mode (user, system, user+system, none). Requires replacement when changed.",
				PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"cpus": schema.Int32Attribute{
				Optional:    true,
				Computed:    true,
				Description: "Number of CPUs.",
				Validators:  []validator.Int32{int32validator.AtLeast(1)},
			},
			lima.AttrDisk: schema.Float64Attribute{
				Optional:    true,
				Computed:    true,
				Description: "Primary disk size in GiB. Only growing is supported in place.",
			},
			"dns": schema.ListAttribute{
				Optional:    true,
				ElementType: types.StringType,
				Description: "Custom DNS servers (disables the host resolver).",
			},
			"image_variant": schema.StringAttribute{
				Optional:      true,
				Description:   "Image variant. Requires replacement when changed.",
				PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"memory": schema.Float64Attribute{
				Optional:    true,
				Computed:    true,
				Description: "Memory in GiB.",
			},
			"mounts": schema.ListNestedAttribute{
				Optional:    true,
				Description: "Host directories shared into the guest. Requires replacement when changed.",
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"location": schema.StringAttribute{
							Required:    true,
							Description: "Absolute host path to share.",
							Validators:  []validator.String{absolutePathValidator{}},
						},
						"mount_point": schema.StringAttribute{
							Optional:    true,
							Description: "Guest path to mount at. Defaults to location.",
							Validators:  []validator.String{absolutePathValidator{}},
						},
						"writable": schema.BoolAttribute{
							Optional:    true,
							Computed:    true,
							Default:     booldefault.StaticBool(false),
							Description: "Whether the guest may write to the mount. Defaults to false.",
						},
					},
				},
			},
			"mount_inotify": schema.BoolAttribute{
				Optional:      true,
				Description:   "Enable inotify for mounts. Disabling requires replacement.",
				PlanModifiers: []planmodifier.Bool{boolplanmodifier.RequiresReplaceIf(RequiresReplaceOnFalse(), "", "")},
			},
			"mount_none": schema.BoolAttribute{
				Optional:      true,
				Description:   "Remove all mounts. Disabling requires replacement.",
				PlanModifiers: []planmodifier.Bool{boolplanmodifier.RequiresReplaceIf(RequiresReplaceOnFalse(), "", "")},
			},
			"mount_only": schema.ListAttribute{
				Optional:    true,
				ElementType: types.StringType,
				Description: "Directories to mount, overriding the existing mounts.",
			},
			"mount_type": schema.StringAttribute{
				Optional:    true,
				Description: "Mount type (reverse-sshfs, 9p, virtiofs).",
			},
			"mount_writable": schema.BoolAttribute{
				Optional:      true,
				Description:   "Make all mounts writable. Disabling requires replacement.",
				PlanModifiers: []planmodifier.Bool{boolplanmodifier.RequiresReplaceIf(RequiresReplaceOnFalse(), "", "")},
			},
			"nested_virt": schema.BoolAttribute{
				Optional:      true,
				Description:   "Enable nested virtualization. Disabling requires replacement.",
				PlanModifiers: []planmodifier.Bool{boolplanmodifier.RequiresReplaceIf(RequiresReplaceOnFalse(), "", "")},
			},
			lima.AttrNetwork: schema.ListAttribute{
				Optional:    true,
				ElementType: types.StringType,
				Description: "Additional networks (e.g. vzNAT, lima:shared, or a lima_network name).",
			},
			"param": schema.ListAttribute{
				Optional:    true,
				ElementType: types.StringType,
				Description: "Template parameters as name=value entries.",
			},
			"plain": schema.BoolAttribute{
				Optional: true,
				Description: "Plain mode: disables mounts, port forwarding, containerd, etc. " +
					"Requires replacement when changed.",
				PlanModifiers: []planmodifier.Bool{boolplanmodifier.RequiresReplace()},
			},
			"port_forwards": schema.ListNestedAttribute{
				Optional:    true,
				Description: "Guest ports forwarded to the host. Requires replacement when changed.",
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"guest_port": schema.Int64Attribute{
							Required:    true,
							Description: "Port inside the guest.",
							Validators:  []validator.Int64{int64validator.Between(1, maxPort)},
						},
						"host_port": schema.Int64Attribute{
							Optional:    true,
							Description: "Port on the host. Defaults to Lima's choice.",
							Validators:  []validator.Int64{int64validator.Between(1, maxPort)},
						},
						"protocol": schema.StringAttribute{
							Optional:    true,
							Computed:    true,
							Default:     stringdefault.StaticString("tcp"),
							Description: "Protocol (tcp or udp). Defaults to tcp.",
							Validators:  []validator.String{stringvalidator.OneOf("tcp", "udp")},
						},
						"guest_ip": schema.StringAttribute{
							Optional:    true,
							Description: "Guest-side bind address.",
						},
						"host_ip": schema.StringAttribute{
							Optional:    true,
							Description: "Host-side bind address.",
						},
					},
				},
			},
			"rosetta": schema.BoolAttribute{
				Optional:      true,
				Description:   "Enable Rosetta (vz instances). Disabling requires replacement.",
				PlanModifiers: []planmodifier.Bool{boolplanmodifier.RequiresReplaceIf(RequiresReplaceOnFalse(), "", "")},
			},
			"set": schema.ListAttribute{
				Optional:    true,
				ElementType: types.StringType,
				Description: "Raw yq expressions applied to the template. Last resort for values without a dedicated flag.",
			},
			"provisions": schema.ListNestedAttribute{
				Optional:      true,
				Description:   "Native Lima provisioning steps. Requires replacement when changed.",
				PlanModifiers: []planmodifier.List{listplanmodifier.RequiresReplace()},
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"mode": schema.StringAttribute{
							Optional:    true,
							Computed:    true,
							Default:     stringdefault.StaticString("system"),
							Description: "Provisioning mode (system or user). Defaults to system.",
							Validators: []validator.String{
								stringvalidator.OneOf("system", "user", "boot", "dependency", "ansible", "data"),
							},
						},
						"script": schema.StringAttribute{
							Required:    true,
							Sensitive:   true,
							Description: "Script body to provision the instance.",
							Validators:  []validator.String{stringvalidator.LengthAtLeast(1)},
						},
						"rerun_token": schema.StringAttribute{
							Optional:    true,
							Description: "Arbitrary token to force re-provisioning.",
						},
					},
				},
			},
			"auto_start": schema.BoolAttribute{
				Optional: true,
				Computed: true,
				Default:  booldefault.StaticBool(false),
				Description: "Auto-start the VM on host login. Written via `lima.ctl autostart " +
					"enable/disable`; drift is invisible (last-applied value).",
			},
			"shell": schema.StringAttribute{
				Optional:    true,
				Description: "User login shell in the guest (e.g. /bin/bash).",
			},
			"ssh_port": schema.Int32Attribute{
				Optional:    true,
				Description: "SSH port on the host (0 for random).",
				Validators:  []validator.Int32{sshPortValidator{}},
			},
			"vm_type": schema.StringAttribute{
				Optional:    true,
				Computed:    true,
				Description: "Virtual machine type (vz, qemu, ...).",
			},
			"video": schema.BoolAttribute{
				Optional: true,
				Description: "Enable video output (has negative performance impact on QEMU). " +
					"Disabling requires replacement.",
				PlanModifiers: []planmodifier.Bool{boolplanmodifier.RequiresReplaceIf(RequiresReplaceOnFalse(), "", "")},
			},
			"status": schema.StringAttribute{
				Computed:    true,
				Description: "Instance status as reported by lima.ctl (e.g. Running, Stopped).",
			},
			"raw_status": schema.StringAttribute{
				Computed:    true,
				Description: "The instance status exactly as Lima reported it.",
			},
			"instance_name": schema.StringAttribute{
				Computed:    true,
				Description: "The real Lima instance name (name_prefix + name).",
			},
			"ssh_user": schema.StringAttribute{
				Computed:    true,
				Description: "Guest login name.",
			},
			lima.AttrDir: schema.StringAttribute{
				Computed:    true,
				Description: "Host directory containing the instance data.",
			},
			"hostname": schema.StringAttribute{
				Computed:    true,
				Description: "Guest hostname.",
			},
			"lima_version": schema.StringAttribute{
				Computed:    true,
				Description: "Lima version the instance was created with.",
			},
			"message": schema.StringAttribute{
				Computed:    true,
				Description: "Last instance message from Lima.",
			},
			"ssh_address": schema.StringAttribute{
				Computed:    true,
				Description: "SSH address on the host.",
			},
			"ssh_config": schema.StringAttribute{
				Computed:    true,
				Description: "Path to the SSH configuration file for the instance.",
			},
			"ssh_local_port": schema.Int32Attribute{
				Computed:    true,
				Description: "SSH port on the host. Null while the instance is stopped.",
			},
			"driver_pid": schema.Int32Attribute{
				Computed:    true,
				Description: "VM driver process ID. Null while the instance is stopped.",
			},
			"host_agent_pid": schema.Int32Attribute{
				Computed:    true,
				Description: "Host agent process ID. Null while the instance is stopped.",
			},
			"auto_started_identifier": schema.StringAttribute{
				Computed:    true,
				Description: "Identifier of an autostart rule that started the instance, when any.",
			},
			"protected": schema.BoolAttribute{
				Computed:    true,
				Description: "Whether the instance is protected against removal.",
			},
			"protect": schema.BoolAttribute{
				Optional:    true,
				Computed:    true,
				Description: "Whether Lima deletion protection is enabled. Defaults to false.",
			},
			"config_hash": schema.StringAttribute{
				Computed:    true,
				Description: "SHA-256 hash of the effective Lima configuration document.",
			},
			"config": schema.StringAttribute{
				Computed:    true,
				Description: "Full instance configuration as JSON (verbatim lima.ctl list field).",
			},
			"networks": schema.StringAttribute{
				Computed:    true,
				Description: "Instance networks as JSON (verbatim lima.ctl list field).",
			},
			"additional_disks": schema.ListAttribute{
				Optional:    true,
				Computed:    true,
				ElementType: types.StringType,
				Description: "Names of additional disks attached to the instance (see lima_disk). " +
					"Attach and detach in place; the instance must be stopped. " +
					"Setting an empty list detaches all disks.",
			},
			"additional_disks_mounts": schema.ListAttribute{
				Optional:    true,
				ElementType: types.StringType,
				Description: "Mount points for additional disks. Format: 'diskname:mountpoint' " +
					"(e.g. [\"mydisk:/mnt/data\"]). Uses yq to configure mounts.",
			},
			"time_zone": schema.StringAttribute{
				Optional:    true,
				Description: "Guest OS timezone (e.g. 'America/Sao_Paulo').",
			},
			"env": schema.ListAttribute{
				Optional:    true,
				ElementType: types.StringType,
				Description: "Environment variables for the guest as 'key=value' entries.",
			},
			"propagate_proxy_env": schema.BoolAttribute{
				Optional:    true,
				Description: "Propagate HTTP_PROXY, HTTPS_PROXY, NO_PROXY to the guest.",
			},
			"os": schema.StringAttribute{
				Optional:    true,
				Description: "Guest OS type (Linux, Darwin, FreeBSD, Windows).",
			},
			"ssh_forward_agent": schema.BoolAttribute{
				Optional:    true,
				Description: "Enable SSH agent forwarding in the guest.",
			},
			"ssh_forward_x11": schema.BoolAttribute{
				Optional:    true,
				Description: "Enable X11 forwarding in the guest.",
			},
			"ssh_forward_x11_trusted": schema.BoolAttribute{
				Optional:    true,
				Description: "Enable trusted X11 forwarding in the guest.",
			},
			"ssh_load_dot_ssh_pub_keys": schema.BoolAttribute{
				Optional:    true,
				Description: "Load ~/.ssh/*.pub keys in addition to $LIMA_HOME/_config/user.pub.",
			},
			"ssh_over_vsock": schema.BoolAttribute{
				Optional:    true,
				Description: "Use vsock for SSH instead of TCP.",
			},
			"host_resolver_enabled": schema.BoolAttribute{
				Optional:    true,
				Description: "Enable the host resolver (DNS) in the guest.",
			},
			"host_resolver_ipv6": schema.BoolAttribute{
				Optional:    true,
				Description: "Enable IPv6 for the host resolver. Defaults to 'false' if host is IPv4-only.",
			},
			"host_resolver_hosts": schema.ListAttribute{
				Optional:    true,
				ElementType: types.StringType,
				Description: "HostResolver hosts as 'host:IP' entries.",
			},
			"ca_certs_remove_defaults": schema.BoolAttribute{
				Optional:    true,
				Description: "Remove default CA certificates from the guest.",
			},
			"ca_certs_files": schema.ListAttribute{
				Optional:    true,
				ElementType: types.StringType,
				Description: "Paths to CA certificate files to add to the guest.",
			},
			"ca_certs_certs": schema.ListAttribute{
				Optional:    true,
				ElementType: types.StringType,
				Description: "PEM certificate content to add to the guest.",
			},
			"user_name": schema.StringAttribute{
				Optional:    true,
				Description: "Guest user name.",
			},
			"user_comment": schema.StringAttribute{
				Optional:    true,
				Description: "Guest user comment/GECOS field.",
			},
			"user_home": schema.StringAttribute{
				Optional:    true,
				Description: "Guest user home directory.",
			},
			"user_shell": schema.StringAttribute{
				Optional:    true,
				Description: "Guest user login shell.",
			},
			"user_uid": schema.Int32Attribute{
				Optional:    true,
				Description: "Guest user UID.",
			},
			"user_passwordless_sudo": schema.BoolAttribute{
				Optional:    true,
				Description: "Grant passwordless sudo to the guest user.",
			},
			"firmware_legacy_bios": schema.BoolAttribute{
				Optional:    true,
				Description: "Use legacy BIOS firmware instead of UEFI (QEMU only).",
			},
			"errors": schema.StringAttribute{
				Computed:    true,
				Description: "Pending instance errors as JSON (verbatim lima.ctl list field).",
			},
		},
	}
}

// absolutePathValidator validates that a string is an absolute path.
type absolutePathValidator struct{}

// Description returns the validator description.
func (v absolutePathValidator) Description(_ context.Context) string {
	return "must be an absolute path"
}

// MarkdownDescription returns the markdown validator description.
func (v absolutePathValidator) MarkdownDescription(_ context.Context) string {
	return "must be an absolute path starting with '/' or '~'"
}

// ValidateString checks that the value is an absolute path.
func (v absolutePathValidator) ValidateString(_ context.Context, req validator.StringRequest,
	resp *validator.StringResponse,
) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}

	err := helpers.ValidateAbsolutePath(req.ConfigValue.ValueString())
	if err != nil {
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid path", err.Error())
	}
}

// sshPortValidator validates that an SSH port is 0 or in range 1-65535.
type sshPortValidator struct{}

// Description returns the validator description.
func (v sshPortValidator) Description(_ context.Context) string {
	return "SSH port must be 0 (random) or between 1 and 65535"
}

// MarkdownDescription returns the markdown validator description.
func (v sshPortValidator) MarkdownDescription(_ context.Context) string {
	return "SSH port must be 0 (random) or between 1 and 65535"
}

// ValidateInt32 checks that the SSH port value is valid.
func (v sshPortValidator) ValidateInt32(_ context.Context, req validator.Int32Request,
	resp *validator.Int32Response,
) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}

	port := req.ConfigValue.ValueInt32()
	if port != 0 && (port < 1 || port > maxPort) {
		resp.Diagnostics.AddAttributeError(req.Path,
			"Invalid SSH port",
			fmt.Sprintf("SSH port must be 0 (random) or between 1 and 65535, got %d.", port))
	}
}

// nameValidator validates that a string is a valid Lima instance name.
type nameValidator struct{}

// Description returns the validator description.
func (v nameValidator) Description(_ context.Context) string {
	return "must be a valid Lima instance name"
}

// MarkdownDescription returns the markdown validator description.
func (v nameValidator) MarkdownDescription(_ context.Context) string {
	return "must be a valid Lima instance name (alphanumeric, <= 76 chars)"
}

// ValidateString checks that the name is a valid Lima identifier.
func (v nameValidator) ValidateString(_ context.Context, req validator.StringRequest,
	resp *validator.StringResponse,
) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}

	err := helpers.ValidateIdentifier(req.ConfigValue.ValueString())
	if err != nil {
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid Lima instance name", err.Error())
	}
}

// nonEmptyValidator rejects empty and whitespace-only strings.
type nonEmptyValidator struct{}

func (v nonEmptyValidator) Description(_ context.Context) string {
	return "must not be empty or contain only whitespace"
}

func (v nonEmptyValidator) MarkdownDescription(_ context.Context) string {
	return "must not be empty or contain only whitespace"
}

func (v nonEmptyValidator) ValidateString(_ context.Context, req validator.StringRequest,
	resp *validator.StringResponse,
) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}

	if strings.TrimSpace(req.ConfigValue.ValueString()) == "" {
		resp.Diagnostics.AddAttributeError(req.Path, "Empty template",
			"The template attribute must not be empty or contain only whitespace.")
	}
}
