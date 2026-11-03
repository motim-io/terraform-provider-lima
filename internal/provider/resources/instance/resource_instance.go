package instance

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/hashicorp/terraform-plugin-framework-timeouts/resource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/boolplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/motim/terraform-provider-lima/internal/helpers"
	"github.com/motim/terraform-provider-lima/internal/lima"
)

var _ resource.Resource = (*Resource)(nil)
var _ resource.ResourceWithImportState = (*Resource)(nil)
var _ resource.ResourceWithValidateConfig = (*Resource)(nil)

// Resource implements the resource.Resource interface for lima_instance resources.
type Resource struct {
	lima.ResourceClient

	service *lima.Service
}

// NewResource creates a new VM resource.
func NewResource(l lima.ResourceClient) *Resource {
	return &Resource{
		ResourceClient: l,
		service:        lima.NewService(l, l.GetMutex(), l.GetDefaultTimeout()),
	}
}

// Metadata implements resource.Resource.
func (r *Resource) Metadata(_ context.Context, _ resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = "lima_instance"
}

// ValidateConfig implements resource.ResourceWithValidateConfig.
func (r *Resource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest,
	resp *resource.ValidateConfigResponse,
) {
	ValidateResourceConfig(ctx, req, resp)
}

// Create implements resource.Resource.
func (r *Resource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan Model
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)

	if resp.Diagnostics.HasError() || validateCreateInputs(&plan) {
		return
	}

	name := plan.Name.ValueString()

	r.performCreate(ctx, name, &plan, resp)
}

// Read implements resource.Resource.
func (r *Resource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state Model
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)

	if resp.Diagnostics.HasError() {
		return
	}

	// Use the Service layer for consistent timeout and error wrapping.
	if r.service != nil {
		inst, err := r.service.ListInstance(ctx, state.Name.ValueString())
		if errors.Is(err, lima.ErrInstanceNotFound) {
			resp.State.RemoveResource(ctx)

			return
		}

		if err != nil {
			resp.Diagnostics.AddError("Failed to read Lima VM", err.Error())

			return
		}

		state.ApplyInstance(inst)
		resp.Diagnostics.Append(resp.State.Set(ctx, state)...)

		return
	}

	inst, err := r.ListInstance(ctx, state.Name.ValueString())
	if errors.Is(err, lima.ErrInstanceNotFound) {
		resp.State.RemoveResource(ctx)

		return
	}

	if err != nil {
		resp.Diagnostics.AddError("Failed to read Lima VM", err.Error())

		return
	}

	state.ApplyInstance(inst)
	resp.Diagnostics.Append(resp.State.Set(ctx, state)...)
}

// Update implements resource.Resource.
func (r *Resource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var state, plan Model
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)

	if resp.Diagnostics.HasError() {
		return
	}

	nameChanged, wasRunning, isRunning := computeUpdateState(&state, &plan)
	flags, changed := plan.EditFlags(ctx, &state)
	disksChanged := !plan.AdditionalDisks.Equal(state.AdditionalDisks)
	autoStartChanged := lima.AttrChanged(plan.AutoStart, state.AutoStart)

	oldName := state.Name.ValueString()
	newName := plan.Name.ValueString()

	var err error

	err = r.applyUpdateChanges(ctx, state, plan, flags, oldName, newName,
		wasRunning, changed, disksChanged, nameChanged, autoStartChanged, resp)
	if err != nil {
		return
	}

	err = r.updateProtect(ctx, plan, state, newName)
	if err != nil {
		resp.Diagnostics.AddError("Failed to update protection for Lima VM", err.Error())

		return
	}

	err = r.MaybeStart(ctx, isRunning, !wasRunning, changed, disksChanged,
		nameChanged, autoStartChanged, newName)
	if err != nil {
		r.handleRestartAfterEditError(ctx, &plan, newName, err, resp)

		return
	}

	inst, err := r.getInstanceAfterUpdate(ctx, newName, isRunning)
	if err != nil {
		resp.Diagnostics.AddError("Failed to read Lima VM", err.Error())

		return
	}

	plan.ApplyInstance(inst)

	// Verify the template matches the instance when a template is declared.
	if !plan.Template.IsNull() && !plan.Template.IsUnknown() {
		r.verifyTemplate(ctx, plan.Template.ValueString(), inst, plan, resp)
	}

	plan.ConfigHash = types.StringValue(plan.computeConfigHash(ctx))
	resp.Diagnostics.Append(resp.State.Set(ctx, plan)...)
}

// Delete implements resource.Resource.
func (r *Resource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state Model
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)

	if resp.Diagnostics.HasError() {
		return
	}

	if state.Protected.ValueBool() {
		resp.Diagnostics.AddError(
			fmt.Sprintf("Unable to delete protected Lima VM %q", state.Name.ValueString()),
			fmt.Sprintf("The instance is protected against removal, so Lima refused to delete it.\n\n"+
				"To allow deletion, either set protect = false and apply first, or\n"+
				"remove protection manually: limactl unprotect %s", state.Name.ValueString()))

		return
	}

	if r.service != nil {
		err := r.service.DeleteInstance(ctx, state.Name.ValueString())
		if err != nil {
			resp.Diagnostics.AddError("Failed to delete Lima VM", err.Error())
		}

		return
	}

	err := r.DeleteInstance(ctx, state.Name.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Failed to delete Lima VM", err.Error())
	}
}

// ImportState implements resource.ResourceWithImportState.
func (r *Resource) ImportState(ctx context.Context,
	req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	importName := req.ID

	inst, err := r.ListInstance(ctx, importName)
	if err != nil {
		resp.Diagnostics.AddError("Failed to import Lima VM",
			fmt.Sprintf("instance %q not found: %v", importName, err))

		return
	}

	var state Model

	state.Name = types.StringValue(importName)
	state.ApplyInstance(inst)

	// If we have a name_prefix configured, strip it from the import ID.
	if r.GetNamePrefix() != "" && strings.HasPrefix(importName, r.GetNamePrefix()) {
		state.Name = types.StringValue(importName[len(r.GetNamePrefix()):])
	}

	state.normalizeNullLists()

	resp.Diagnostics.Append(resp.State.Set(ctx, state)...)
}

// ---- Extracted helper methods ----

// EnableAutostartIfPlan enables or disables autostart based on the plan.
func (r *Resource) EnableAutostartIfPlan(ctx context.Context, name string, enable bool) error {
	if !enable {
		return nil
	}

	return fmt.Errorf("enable autostart: %w", r.EnableAutostart(ctx, name))
}

// EditIfChanged applies configuration edits to the Lima instance if flags changed.
func (r *Resource) EditIfChanged(ctx context.Context, changed, disksChanged bool, name string,
	flags lima.InstanceFlags, plan Model,
) error {
	if !changed && !disksChanged {
		return nil
	}

	return r.editVM(ctx, name, flags, plan, disksChanged)
}

// MaybeStop stops the VM if the configuration requires it. Encapsulates the stop
// condition to keep Update's cyclomatic complexity low.
func (r *Resource) MaybeStop(ctx context.Context, wasRunning, changed, disksChanged bool,
	nameChanged, autoStartChanged, willStop bool, name string) error {
	if !wasRunning || (!changed && !disksChanged && !nameChanged && !autoStartChanged && willStop) {
		return nil
	}

	return r.stopVM(ctx, name)
}

// MaybeStart starts the VM if it should be running after updates. Encapsulates the
// start condition to keep Update's cyclomatic complexity low.
func (r *Resource) MaybeStart(ctx context.Context, isRunning, becameRunning bool,
	changed, disksChanged, nameChanged, autoStartChanged bool, name string) error {
	if !isRunning || (!becameRunning && !changed && !disksChanged && !nameChanged && !autoStartChanged) {
		return nil
	}

	return fmt.Errorf("start instance %q: %w", name, r.StartInstance(ctx, name))
}

// ApplyChanges applies rename and autostart changes to the Lima instance.
func (r *Resource) ApplyChanges(ctx context.Context, nameChanged bool, oldName, newName string,
	autoStartChanged bool, autoStartEnable bool,
) error {
	if nameChanged {
		err := r.RenameInstance(ctx, oldName, newName)
		if err != nil {
			return fmt.Errorf("rename instance %q to %q: %w", oldName, newName, err)
		}
	}

	if autoStartChanged {
		err := r.toggleAutostart(ctx, newName, autoStartEnable)
		if err != nil {
			return err
		}
	}

	return nil
}

// validateCreateInputs checks for mutually exclusive clone_from and template.
func validateCreateInputs(plan *Model) bool {
	if !plan.CloneFrom.IsNull() && !plan.Template.IsNull() {
		return true
	}

	return false
}

// performCreate orchestrates the full VM creation lifecycle.
func (r *Resource) performCreate(ctx context.Context, name string, plan *Model, resp *resource.CreateResponse) {
	var err error

	err = r.createOrClone(ctx, name, plan)
	if err != nil {
		resp.Diagnostics.AddError("Failed to create Lima VM", err.Error())

		return
	}

	err = r.startIfRunning(ctx, name, plan.Running.ValueBool())
	if err != nil {
		if r.tryRecoverPartialCreate(ctx, plan, name, err, resp) {
			return
		}

		_ = r.DeleteInstance(ctx, name)

		resp.Diagnostics.AddError("Failed to start Lima VM", err.Error())

		return
	}

	err = r.configurePostCreate(ctx, name, plan)
	if err != nil {
		resp.Diagnostics.AddError("Post-create setup failed", err.Error())

		return
	}

	plan.ConfigHash = types.StringValue(plan.computeConfigHash(ctx))
}

// configurePostCreate enables autostart, protection, and reads back the instance.
func (r *Resource) configurePostCreate(ctx context.Context, name string, plan *Model) error {
	autostartErr := r.EnableAutostartIfPlan(ctx, name, plan.AutoStart.ValueBool())
	if autostartErr != nil {
		return autostartErr
	}

	if plan.Protect.ValueBool() {
		protErr := r.ProtectInstance(ctx, name)
		if protErr != nil {
			return fmt.Errorf("enable protection: %w", protErr)
		}
	}

	inst, instErr := r.getInstanceAfterCreate(ctx, name, plan.Running.ValueBool())
	if instErr != nil {
		return instErr
	}

	plan.ApplyInstance(inst)

	return nil
}

// updateProtect toggles Lima protection based on the difference between plan and state.
func (r *Resource) updateProtect(ctx context.Context, plan, state Model, name string) error {
	if !lima.AttrChanged(plan.Protect, state.Protect) {
		return nil
	}

	if plan.Protect.ValueBool() {
		err := r.ProtectInstance(ctx, name)
		if err != nil {
			return fmt.Errorf("enable protection: %w", err)
		}
	} else {
		err := r.UnprotectInstance(ctx, name)
		if err != nil {
			return fmt.Errorf("disable protection: %w", err)
		}
	}

	return nil
}

// computeUpdateState extracts shared state from plan and state for the Update flow.
func computeUpdateState(state, plan *Model) (bool, bool, bool) {
	return state.Name.ValueString() != plan.Name.ValueString(),
		state.Running.ValueBool(),
		plan.Running.ValueBool()
}

// applyUpdateChanges executes the stop/edit/apply chain for instance updates.
func (r *Resource) applyUpdateChanges(ctx context.Context, _ Model, plan Model,
	flags lima.InstanceFlags, oldName, newName string,
	wasRunning bool, changed, disksChanged,
	nameChanged, autoStartChanged bool, resp *resource.UpdateResponse,
) error {
	var err error

	err = r.MaybeStop(ctx, wasRunning, changed, disksChanged, nameChanged,
		autoStartChanged, false, oldName)
	if err != nil {
		resp.Diagnostics.AddError("Failed to stop Lima VM", err.Error())

		return err
	}

	err = r.EditIfChanged(ctx, changed, disksChanged, oldName, flags, plan)
	if err != nil {
		resp.Diagnostics.AddError("Failed to edit Lima VM", err.Error())

		return err
	}

	err = r.ApplyChanges(ctx, nameChanged, oldName, newName, autoStartChanged,
		plan.AutoStart.ValueBool())
	if err != nil {
		resp.Diagnostics.AddError("Failed to update Lima VM", err.Error())

		return err
	}

	return nil
}

// getInstanceAfterCreate fetches the instance state after creation — waiting for
// the host agent if the VM should be running, or listing the stopped instance
// otherwise.
func (r *Resource) getInstanceAfterCreate(ctx context.Context,
	name string, running bool) (lima.Instance, error) {
	if running {
		return r.waitForHostAgent(ctx, name)
	}

	inst, err := r.ListInstance(ctx, name)
	if err != nil {
		return lima.Instance{}, fmt.Errorf("list instance %q: %w", name, err)
	}

	return inst, nil
}

// createOrClone creates a new Lima instance or clones from an existing one, based
// on whether plan.CloneFrom is set. This encapsulates the branching logic to
// reduce cyclomatic complexity in Create.
func (r *Resource) createOrClone(ctx context.Context, name string, plan *Model) error {
	mutex := r.GetMutex()
	if mutex != nil {
		mutex.LockHomeInstance(r.GetHome(), name)
		defer mutex.UnlockHomeInstance(r.GetHome(), name)
	}

	if plan.CloneFrom.IsUnknown() || plan.CloneFrom.IsNull() {
		templateRef := lima.TemplateRef(plan.Template)
		if plan.RawConfig.ValueString() != "" {
			templateRef = plan.RawConfig.ValueString()
		}

		args := plan.Flags(ctx).CreateArgs()
		// Additional disks are appended as a separate --set expression.
		if names := plan.ListFlag(ctx, plan.AdditionalDisks); names != nil {
			args = append(args, "--set="+lima.AdditionalDisksSetExpr(*names))
		}

		err := r.CreateInstance(ctx, name, templateRef, args...)
		if err != nil {
			return fmt.Errorf("create instance %q: %w", name, err)
		}
	}

	args := plan.Flags(ctx).CreateArgs()

	err := r.CloneInstance(ctx, plan.CloneFrom.ValueString(), name, args...)
	if err != nil {
		return fmt.Errorf("clone instance %q to %q: %w", plan.CloneFrom.ValueString(), name, err)
	}

	return nil
}

// startIfRunning starts the Lima instance if the plan requests it to be running.
func (r *Resource) startIfRunning(ctx context.Context, name string, running bool) error {
	if !running {
		return nil
	}

	return fmt.Errorf("start instance %q: %w", name, r.StartInstance(ctx, name))
}

// getInstanceAfterUpdate fetches the instance state after an update.
func (r *Resource) getInstanceAfterUpdate(ctx context.Context,
	name string, running bool) (lima.Instance, error) {
	if running {
		return r.waitForHostAgent(ctx, name)
	}

	inst, err := r.ListInstance(ctx, name)
	if err != nil {
		return lima.Instance{}, fmt.Errorf("list instance %q: %w", name, err)
	}

	return inst, nil
}

// tryRecoverPartialCreate attempts to save state when create succeeded but start failed.
// Returns true if recovery was successful, false to trigger full deletion.
func (r *Resource) tryRecoverPartialCreate(ctx context.Context, plan *Model,
	name string, startErr error, resp *resource.CreateResponse,
) bool {
	inst, err := r.ListInstance(ctx, name)
	if err != nil {
		return false
	}

	plan.ApplyInstance(inst)
	plan.Protect = types.BoolValue(false)

	resp.Diagnostics.AddWarning(
		"Instance created but stopped",
		fmt.Sprintf("Lima registered the instance %q, it may hold data. "+
			"Start it manually: limactl start %s. Error: %s",
			name, name, startErr),
	)
	resp.Diagnostics.Append(resp.State.Set(ctx, plan)...)

	return !resp.Diagnostics.HasError()
}

// handleRestartAfterEditError handles failures when starting after an edit succeeded.
// The config was already applied; the instance is simply stopped.
func (r *Resource) handleRestartAfterEditError(ctx context.Context, plan *Model,
	name string, startErr error, resp *resource.UpdateResponse,
) {
	inst, instErr := r.ListInstance(ctx, name)
	if instErr != nil {
		resp.Diagnostics.AddError("Failed to read Lima VM", instErr.Error())

		return
	}

	plan.ApplyInstance(inst)

	resp.Diagnostics.AddError(
		"Configuration applied, instance stopped",
		fmt.Sprintf("Lima applied the configuration changes to instance %q, "+
			"but failed to start it afterwards. The instance is now stopped.\n\n"+
			"To restart: limactl start %s\n\n"+
			"Original start error: %s", name, name, startErr),
	)
	resp.Diagnostics.Append(resp.State.Set(ctx, plan)...)
}

// verifyTemplate warns if the declared template does not match the instance images.
func (r *Resource) verifyTemplate(ctx context.Context, templateRef string, inst lima.Instance,
	plan Model, resp *resource.UpdateResponse,
) {
	match, err := lima.VerifyTemplate(ctx, r, templateRef, inst)
	if err != nil {
		resp.Diagnostics.AddAttributeWarning(path.Root("template"),
			"Could not verify the declared template",
			fmt.Sprintf("Resolving %q to compare it against instance %q failed, so the declaration "+
				"was accepted unchecked.\n\n%s", templateRef, plan.Name.ValueString(), err))

		return
	}

	if match == lima.TemplateMismatch {
		resp.Diagnostics.AddAttributeWarning(path.Root("template"),
			"Declared template does not match the instance",
			fmt.Sprintf("Instance %q uses none of the disk images that %q resolves to, so it was "+
				"almost certainly not created from that template.\n\n"+
				"The declaration has been recorded anyway, because Lima does not track which template "+
				"an instance came from and the value only takes effect if the instance is later "+
				"replaced. At that point it would be rebuilt from %q.\n\n"+
				"Compare them with:\n\n"+
				"    limactl list --format json %s\n"+
				"    limactl template copy --fill %s -",
				plan.Name.ValueString(), templateRef, templateRef,
				plan.Name.ValueString(), templateRef))
	}
}

// stopVM stops the Lima instance named name.
func (r *Resource) stopVM(ctx context.Context, name string) error {
	return fmt.Errorf("stop instance %q: %w", name, r.StopInstance(ctx, name))
}

// editVM applies config flags to the Lima instance named name.
// If disksChanged is true, it also re-attaches additional disks.
func (r *Resource) editVM(ctx context.Context, name string,
	flags lima.InstanceFlags, plan Model, disksChanged bool) error {
	args := flags.CreateArgs()

	if disksChanged {
		if names := plan.ListFlag(ctx, plan.AdditionalDisks); names != nil {
			args = append(args, "--set="+lima.AdditionalDisksSetExpr(*names))
		}
	}

	return fmt.Errorf("edit instance %q: %w", name, r.EditInstance(ctx, name, args...))
}

// toggleAutostart enables or disables autostart for the Lima instance named name.
func (r *Resource) toggleAutostart(ctx context.Context, name string, enable bool) error {
	if enable {
		return fmt.Errorf("enable autostart for %q: %w", name, r.EnableAutostart(ctx, name))
	}

	return fmt.Errorf("disable autostart for %q: %w", name, r.DisableAutostart(ctx, name))
}

var errHostAgentTimeout = errors.New("host agent did not connect for VM")

// waitForHostAgent polls `lima.ctl list` until the instance's host agent
// process is running (host_agent_pid is non-null). Returns the instance
// info as soon as the agent is ready, or an error after 2 minutes of
// unsuccessful polling.
func (r *Resource) waitForHostAgent(ctx context.Context, name string) (lima.Instance, error) {
	const (
		maxAttempts = 120
		poll        = 1 * time.Second
	)

	for range maxAttempts {
		inst, err := r.ListInstance(ctx, name)
		if err != nil {
			// Instance may temporarily be unresponsive; keep polling.
			time.Sleep(poll)

			continue
		}

		if inst.HostAgentPID != nil && *inst.HostAgentPID > 0 {
			return inst, nil
		}

		time.Sleep(poll)
	}

	return lima.Instance{}, fmt.Errorf(
		"%w: %s", errHostAgentTimeout, name)
}

// ReplaceOnRealChange triggers replacement only when both state and config values
// are known and different. This prevents unnecessary replacements during import
// (null → value) or when removing attributes (value → null).
func ReplaceOnRealChange() stringplanmodifier.RequiresReplaceIfFunc {
	return func(_ context.Context, req planmodifier.StringRequest,
		resp *stringplanmodifier.RequiresReplaceIfFuncResponse,
	) {
		// Don't replace on null → value (import adoption).
		if req.StateValue.IsNull() {
			return
		}

		// Don't replace on value → null (user removing attribute).
		if req.ConfigValue.IsNull() {
			return
		}

		// Only replace when both known and different.
		if !req.StateValue.IsUnknown() && !req.ConfigValue.IsUnknown() &&
			req.StateValue.ValueString() != req.ConfigValue.ValueString() {
			resp.RequiresReplace = true
		}
	}
}

// Model carries the Terraform configuration for a Lima VM resource.
type Model struct {
	Name types.String `tfsdk:"name"`

	//exhaustruct:optional
	CloneFrom types.String `tfsdk:"clone_from"`

	//exhaustruct:optional
	Template types.String `tfsdk:"template"`

	//exhaustruct:optional
	RawConfig types.String `tfsdk:"raw_config"`

	//exhaustruct:optional
	ConfigOverrides types.String `tfsdk:"config_overrides"`

	//exhaustruct:optional
	Running types.Bool `tfsdk:"running"`

	//exhaustruct:optional
	AutoStart types.Bool `tfsdk:"auto_start"`

	//exhaustruct:optional
	Arch types.String `tfsdk:"arch"`

	//exhaustruct:optional
	AudioDevice types.String `tfsdk:"audio_device"`

	//exhaustruct:optional
	AudioInterface types.String `tfsdk:"audio_interface"`

	//exhaustruct:optional
	Containerd types.String `tfsdk:"containerd"`

	//exhaustruct:optional
	CPUs types.Int32 `tfsdk:"cpus"`

	//exhaustruct:optional
	Disk types.Float64 `tfsdk:"disk"`

	//exhaustruct:optional
	DNS types.List `tfsdk:"dns"`

	//exhaustruct:optional
	ImageVariant types.String `tfsdk:"image_variant"`

	//exhaustruct:optional
	Memory types.Float64 `tfsdk:"memory"`

	//exhaustruct:optional
	Mount types.List `tfsdk:"mounts"`

	//exhaustruct:optional
	MountInotify types.Bool `tfsdk:"mount_inotify"`

	//exhaustruct:optional
	MountNone types.Bool `tfsdk:"mount_none"`

	//exhaustruct:optional
	MountOnly types.List `tfsdk:"mount_only"`

	//exhaustruct:optional
	MountType types.String `tfsdk:"mount_type"`

	//exhaustruct:optional
	MountWritable types.Bool `tfsdk:"mount_writable"`

	//exhaustruct:optional
	NestedVirt types.Bool `tfsdk:"nested_virt"`

	//exhaustruct:optional
	Network types.List `tfsdk:"network"`

	//exhaustruct:optional
	Param types.List `tfsdk:"param"`

	//exhaustruct:optional
	Plain types.Bool `tfsdk:"plain"`

	//exhaustruct:optional
	PortForward types.List `tfsdk:"port_forwards"`

	//exhaustruct:optional
	Rosetta types.Bool `tfsdk:"rosetta"`

	//exhaustruct:optional
	Set types.List `tfsdk:"set"`

	//exhaustruct:optional
	Shell types.String `tfsdk:"shell"`

	//exhaustruct:optional
	SSHPort types.Int32 `tfsdk:"ssh_port"`

	//exhaustruct:optional
	VMType types.String `tfsdk:"vm_type"`

	//exhaustruct:optional
	Video types.Bool `tfsdk:"video"`

	//exhaustruct:optional
	Status types.String `tfsdk:"status"`

	//exhaustruct:optional
	RawStatus types.String `tfsdk:"raw_status"`

	//exhaustruct:optional
	InstanceName types.String `tfsdk:"instance_name"`

	//exhaustruct:optional
	SSHUser types.String `tfsdk:"ssh_user"`

	//exhaustruct:optional
	Dir types.String `tfsdk:"dir"`

	//exhaustruct:optional
	Hostname types.String `tfsdk:"hostname"`

	//exhaustruct:optional
	LimaVersion types.String `tfsdk:"lima_version"`

	//exhaustruct:optional
	Message types.String `tfsdk:"message"`

	//exhaustruct:optional
	SSHAddress types.String `tfsdk:"ssh_address"`

	//exhaustruct:optional
	SSHConfig types.String `tfsdk:"ssh_config"`

	//exhaustruct:optional
	SSHLocalPort types.Int32 `tfsdk:"ssh_local_port"`

	//exhaustruct:optional
	DriverPID types.Int32 `tfsdk:"driver_pid"`

	//exhaustruct:optional
	HostAgentPID types.Int32 `tfsdk:"host_agent_pid"`

	//exhaustruct:optional
	AutoStartedIdentifier types.String `tfsdk:"auto_started_identifier"`

	//exhaustruct:optional
	Protected types.Bool `tfsdk:"protected"`

	//exhaustruct:optional
	Protect types.Bool `tfsdk:"protect"`

	//exhaustruct:optional
	Config types.String `tfsdk:"config"`

	//exhaustruct:optional
	Networks types.String `tfsdk:"networks"`

	//exhaustruct:optional
	AdditionalDisks types.List `tfsdk:"additional_disks"`

	//exhaustruct:optional
	AdditionalDisksMounts types.List `tfsdk:"additional_disks_mounts"`

	// YAML-only configurable fields (not exposed as Lima CLI flags)
	//exhaustruct:optional
	TimeZone types.String `tfsdk:"time_zone"`

	//exhaustruct:optional
	Env types.List `tfsdk:"env"`

	//exhaustruct:optional
	PropagateProxyEnv types.Bool `tfsdk:"propagate_proxy_env"`

	//exhaustruct:optional
	OS types.String `tfsdk:"os"`

	// SSH sub-block fields
	//exhaustruct:optional
	SSHForwardAgent types.Bool `tfsdk:"ssh_forward_agent"`

	//exhaustruct:optional
	SSHForwardX11 types.Bool `tfsdk:"ssh_forward_x11"`

	//exhaustruct:optional
	SSHForwardX11Trusted types.Bool `tfsdk:"ssh_forward_x11_trusted"`

	//exhaustruct:optional
	SSHLoadDotSSHPubKeys types.Bool `tfsdk:"ssh_load_dot_ssh_pub_keys"`

	//exhaustruct:optional
	SSHOversock types.Bool `tfsdk:"ssh_over_vsock"`

	// HostResolver sub-block fields
	//exhaustruct:optional
	HostResolverEnabled types.Bool `tfsdk:"host_resolver_enabled"`

	//exhaustruct:optional
	HostResolverIPv6 types.Bool `tfsdk:"host_resolver_ipv6"`

	//exhaustruct:optional
	HostResolverHosts types.List `tfsdk:"host_resolver_hosts"`

	// CACertificates sub-block fields
	//exhaustruct:optional
	CACertsRemoveDefaults types.Bool `tfsdk:"ca_certs_remove_defaults"`

	//exhaustruct:optional
	CACertsFiles types.List `tfsdk:"ca_certs_files"`

	//exhaustruct:optional
	CACertsCerts types.List `tfsdk:"ca_certs_certs"`

	// User sub-block fields
	//exhaustruct:optional
	UserName types.String `tfsdk:"user_name"`

	//exhaustruct:optional
	UserComment types.String `tfsdk:"user_comment"`

	//exhaustruct:optional
	UserHome types.String `tfsdk:"user_home"`

	//exhaustruct:optional
	UserShell types.String `tfsdk:"user_shell"`

	//exhaustruct:optional
	UserUID types.Int32 `tfsdk:"user_uid"`

	//exhaustruct:optional
	UserPasswordlessSudo types.Bool `tfsdk:"user_passwordless_sudo"`

	// Firmware sub-block fields
	//exhaustruct:optional
	FirmwareLegacyBIOS types.Bool `tfsdk:"firmware_legacy_bios"`

	//exhaustruct:optional
	Errors types.String `tfsdk:"errors"`

	//exhaustruct:optional
	ConfigHash types.String `tfsdk:"config_hash"`

	//exhaustruct:optional
	Timeouts timeouts.Value `tfsdk:"timeouts"`
}

// SSHConfigEntry is a minimal representation of Lima's config for user extraction.
type SSHConfigEntry struct {
	User *struct {
		Name string `json:"name"`
	} `json:"user"`
}

// extractSSHUser parses the Lima instance config JSON to extract the SSH user name.
// Lima stores the SSH user at .user.name in the instance configuration.
func extractSSHUser(configJSON []byte) string {
	if len(configJSON) == 0 {
		return ""
	}

	var config SSHConfigEntry

	err := json.Unmarshal(configJSON, &config)
	if err != nil {
		return ""
	}

	if config.User == nil {
		return ""
	}

	return config.User.Name
}

// ApplyInstance copies the `lima.ctl list --json` data into the model.
// Configurable attributes that are also echoed by the CLI (arch, cpus, disk,
// memory, vm_type, additional_disks) are refreshed from the real instance.
func (m *Model) ApplyInstance(inst lima.Instance) {
	m.Running = types.BoolValue(inst.Status == "Running")
	m.Status = types.StringValue(inst.Status)
	m.RawStatus = types.StringValue(inst.Status)
	m.Dir = types.StringValue(inst.Dir)
	m.Hostname = types.StringValue(inst.Hostname)
	m.Arch = types.StringValue(string(inst.Arch))
	m.VMType = types.StringValue(string(inst.VMType))
	m.CPUs = types.Int32Value(safeInt32(inst.CPUs))
	m.Memory = types.Float64Value(helpers.BytesToGiB(inst.Memory))
	m.Disk = types.Float64Value(helpers.BytesToGiB(inst.Disk))
	m.LimaVersion = types.StringValue(inst.LimaVersion)
	m.Message = types.StringValue(inst.Message)
	m.SSHAddress = types.StringValue(inst.SSHAddress)

	m.SSHConfig = types.StringValue(inst.SSHConfigFile)
	if inst.SSHLocalPort == nil {
		m.SSHLocalPort = types.Int32Null()
	} else {
		m.SSHLocalPort = types.Int32Value(safeInt32(*inst.SSHLocalPort))
	}

	if inst.DriverPID == nil {
		m.DriverPID = types.Int32Null()
	} else {
		m.DriverPID = types.Int32Value(safeInt32(*inst.DriverPID))
	}

	if inst.HostAgentPID == nil {
		m.HostAgentPID = types.Int32Null()
	} else {
		m.HostAgentPID = types.Int32Value(safeInt32(*inst.HostAgentPID))
	}

	if inst.AutoStartedIdentifier == nil {
		m.AutoStartedIdentifier = types.StringNull()
	} else {
		m.AutoStartedIdentifier = types.StringValue(*inst.AutoStartedIdentifier)
	}

	m.Protected = types.BoolValue(inst.Protected)
	m.SSHUser = types.StringValue(extractSSHUser(inst.Config))
	m.InstanceName = types.StringValue(inst.Name)
	m.Config = types.StringValue(helpers.JSONString(inst.Config))
	m.Networks = types.StringValue(helpers.JSONString(inst.Networks))
	m.Errors = types.StringValue(helpers.JSONString(inst.Errors))

	m.Param = buildParamList(inst.Param)
	m.AdditionalDisks = buildAdditionalDisksList(inst.AdditionalDisks)
}

// buildParamList creates a list of "key=value" strings from Lima's param map.
func buildParamList(param map[string]string) types.List {
	paramList := make([]attr.Value, 0, len(param))
	for k, v := range param {
		paramList = append(paramList, types.StringValue(k+"="+v))
	}

	if len(paramList) == 0 {
		return types.ListNull(types.StringType)
	}

	return types.ListValueMust(types.StringType, paramList)
}

// buildAdditionalDisksList creates a list of disk names from Lima's additional disks.
func buildAdditionalDisksList(disks []lima.AdditionalDisk) types.List {
	diskNames := make([]attr.Value, 0, len(disks))
	for _, d := range disks {
		diskNames = append(diskNames, types.StringValue(d.Name))
	}

	return types.ListValueMust(types.StringType, diskNames)
}

// RequiresReplaceOnFalse forces replacement when a bool flag is turned off:
// lima.ctl edit has no negated flag, so disabling is not expressible in place.
func RequiresReplaceOnFalse() boolplanmodifier.RequiresReplaceIfFunc {
	return func(_ context.Context, req planmodifier.BoolRequest, resp *boolplanmodifier.RequiresReplaceIfFuncResponse) {
		if req.PlanValue.ValueBool() && !req.StateValue.ValueBool() {
			resp.RequiresReplace = true
		}
	}
}

// IsNameChanged triggers an in-place rename via `lima.ctl rename` instead of
// resource replacement when the name changes.
func IsNameChanged() stringplanmodifier.RequiresReplaceIfFunc {
	return func(_ context.Context, req planmodifier.StringRequest,
		resp *stringplanmodifier.RequiresReplaceIfFuncResponse) {
		if !req.ConfigValue.IsNull() && !req.StateValue.IsNull() &&
			req.StateValue.ValueString() != req.ConfigValue.ValueString() {
			resp.RequiresReplace = false
		}
	}
}

// Mount represents a host directory shared into the guest.
type Mount struct {
	Location   types.String `tfsdk:"location"`
	MountPoint types.String `tfsdk:"mount_point"`
	Writable   types.Bool   `tfsdk:"writable"`
}

// PortForward represents a guest port forwarded to the host.
type PortForward struct {
	GuestPort types.Int64  `tfsdk:"guest_port"`
	HostPort  types.Int64  `tfsdk:"host_port"`
	Protocol  types.String `tfsdk:"protocol"`
	GuestIP   types.String `tfsdk:"guest_ip"`
	HostIP    types.String `tfsdk:"host_ip"`
}

// GetPortForwards extracts the port_forwards nested blocks from the model as a slice.
func (m *Model) GetPortForwards(ctx context.Context) []PortForward {
	var result []PortForward

	_ = m.PortForward.ElementsAs(ctx, &result, false)

	return result
}

// GetMounts extracts the mounts nested blocks from the model as a slice.
func (m *Model) GetMounts(ctx context.Context) []Mount {
	var result []Mount

	_ = m.Mount.ElementsAs(ctx, &result, false)

	return result
}

// computeConfigHash renders the Lima configuration document and returns its SHA-256 hash.
func (m *Model) computeConfigHash(ctx context.Context) string {
	var doc string
	if !m.Template.IsNull() && !m.Template.IsUnknown() {
		doc = lima.TemplateRef(m.Template)
	}

	if !m.RawConfig.IsNull() && !m.RawConfig.IsUnknown() {
		doc = m.RawConfig.ValueString()
	}

	if doc == "" {
		return ""
	}

	req := lima.RenderRequest{
		Template:  "",
		RawConfig: doc,
		Typed:     nil,
		Overrides: nil,
	}

	if !m.Template.IsNull() && !m.Template.IsUnknown() {
		req.Template = doc
		req.RawConfig = ""
	}

	if yqExprs := m.YQExpressions(ctx); len(yqExprs) > 0 {
		req.Overrides = yqExprs
	}

	rendered, err := lima.Render(req)
	if err != nil {
		return ""
	}

	return lima.HashDocument(rendered)
}

// normalizeNullLists replaces null list attributes with empty lists to avoid
// DynamicPseudoType mismatches during import verification.
func (m *Model) normalizeNullLists() {
	m.normalizeNullCoreLists()
	m.normalizeNullNetLists()
	m.normalizeNullExtraLists()
}

func (m *Model) normalizeNullCoreLists() {
	if m.DNS.IsNull() {
		m.DNS = types.ListNull(types.StringType)
	}

	if m.Mount.IsNull() {
		m.Mount = types.ListNull(types.StringType)
	}

	if m.MountOnly.IsNull() {
		m.MountOnly = types.ListNull(types.StringType)
	}

	if m.Network.IsNull() {
		m.Network = types.ListNull(types.StringType)
	}
}

func (m *Model) normalizeNullNetLists() {
	if m.Param.IsNull() {
		m.Param = types.ListNull(types.StringType)
	}

	if m.Set.IsNull() {
		m.Set = types.ListNull(types.StringType)
	}

	if m.PortForward.IsNull() {
		m.PortForward = types.ListNull(types.StringType)
	}
}

func (m *Model) normalizeNullExtraLists() {
	if m.AdditionalDisks.IsNull() {
		m.AdditionalDisks = types.ListNull(types.StringType)
	}

	if m.AdditionalDisksMounts.IsNull() {
		m.AdditionalDisksMounts = types.ListNull(types.StringType)
	}

	if m.Env.IsNull() {
		m.Env = types.ListNull(types.StringType)
	}

	if m.HostResolverHosts.IsNull() {
		m.HostResolverHosts = types.ListNull(types.StringType)
	}

	if m.CACertsFiles.IsNull() {
		m.CACertsFiles = types.ListNull(types.StringType)
	}

	if m.CACertsCerts.IsNull() {
		m.CACertsCerts = types.ListNull(types.StringType)
	}
}

// safeInt32 clamps an int to the int32 range before conversion.
func safeInt32(val int) int32 {
	if val < 0 {
		return 0
	}

	if val > math.MaxInt32 {
		return math.MaxInt32
	}

	return int32(val)
}
