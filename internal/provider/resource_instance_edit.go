package provider

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"reflect"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/motim/terraform-provider-lima/internal/domain"
)

// applyUpdateChanges applies the protection, autostart, and edit-or-power
// state changes to the instance. The plan model is a pointer: a successful
// edit records the freshly resolved config_hash on it (the caller persists
// the model afterwards). Failures are added to resp.Diagnostics; callers
// must check resp.Diagnostics.HasError() before continuing.
func (r *instanceResource) applyUpdateChanges(
	ctx context.Context,
	svc domain.InstanceService,
	name string,
	plan *InstanceModel,
	state InstanceModel,
	resp *resource.UpdateResponse,
) {
	err := r.applyProtected(ctx, svc, name, plan.Protected, state.Protected)
	if err != nil {
		sum, detail := serviceError(err, "Unable to Update Instance Protection")
		resp.Diagnostics.AddError(sum, detail)

		return
	}

	err = r.applyAutostart(ctx, svc, name, *plan, state)
	if err != nil {
		sum, detail := serviceError(err, "Unable to Update Instance Autostart")
		resp.Diagnostics.AddError(sum, detail)

		return
	}

	if instanceEditChanged(plan, &state) {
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

// applyRename renames the instance in place when the configured name differs
// from the state name (F20). newName and the state name are logical names;
// the provider name_prefix is applied to the service calls, so the domain
// services always see real Lima names. limactl rename refuses running
// instances, so a running VM is stopped first and restored to its prior power
// state after the rename; the normal applyRunning delta then applies any
// power-state change the user also configured. A failed rename best-effort
// restores power and reports; a rename that succeeded but whose restart failed
// records the truthful stopped state. Diagnostics are appended to resp;
// callers must check resp.Diagnostics.HasError() before continuing.
func (r *instanceResource) applyRename(
	ctx context.Context,
	svc domain.InstanceService,
	newName string,
	plan *InstanceModel,
	state InstanceModel,
	resp *resource.UpdateResponse,
) {
	oldName := state.Name.ValueString()
	if oldName == newName {
		return
	}

	oldActual := effectiveName(r.client.NamePrefix, oldName)
	newActual := effectiveName(r.client.NamePrefix, newName)

	inst, err := svc.ListInstance(ctx, oldActual)
	if err != nil {
		sum, detail := serviceError(err, "Unable to Rename Instance")
		resp.Diagnostics.AddError(sum, detail)

		return
	}

	wasRunning := normalizeStatus(inst.Status) == normalizedRunning

	if wasRunning {
		err = svc.StopInstance(ctx, oldActual)
		if err != nil {
			sum, detail := serviceError(err, "Unable to Rename Instance")
			resp.Diagnostics.AddError(sum, detail)

			return
		}
	}

	err = svc.RenameInstance(ctx, oldActual, newActual)
	if err != nil {
		r.reportRenameFailure(ctx, svc, inst, err, resp)

		return
	}

	if !wasRunning {
		return
	}

	degraded, err := startInstanceWithTolerance(ctx, svc, newActual)
	if err != nil {
		r.recoverAfterFailedRestore(ctx, svc, plan, newActual, "renamed", err, resp)

		return
	}

	if degraded {
		addDegradedStartWarning(&resp.Diagnostics, newActual)
	}
}

// reportRenameFailure turns a RenameInstance failure into a diagnostic: when
// the VM was stopped for the rename, its power state is best-effort restored
// first and the detail says what happened. The rename did not take effect, so
// prior state is preserved.
func (r *instanceResource) reportRenameFailure(
	ctx context.Context, svc domain.InstanceService, inst domain.Instance,
	cause error, resp *resource.UpdateResponse,
) {
	sum, detail := serviceError(cause, "Unable to Rename Instance")
	detail, degraded := r.restorePowerAfterFailure(ctx, svc, inst, inst.Name, detail)
	resp.Diagnostics.AddError(sum, detail)

	if degraded {
		addDegradedStartWarning(&resp.Diagnostics, inst.Name)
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

// effectiveName returns the real Lima instance name for a logical name under
// the provider name_prefix. The prefix is applied by the provider only, so
// the domain services always receive real names.
func effectiveName(prefix, logical string) string {
	return prefix + logical
}

// logicalName reverses effectiveName for import: import IDs are real Lima
// names, and when one starts with the configured prefix the prefix is
// stripped so the recorded `name` matches what the user writes in
// configuration. A name that does not start with the prefix (or would strip
// to empty) is returned unchanged.
func logicalName(prefix, actual string) string {
	if prefix != "" && strings.HasPrefix(actual, prefix) {
		if trimmed := strings.TrimPrefix(actual, prefix); trimmed != "" {
			return trimmed
		}
	}

	return actual
}

// createInstance creates or clones the instance based on the config. Returns
// the resolved config whenever the service resolved it — even on a
// post-create failure — and nil otherwise.
func (r *instanceResource) createInstance(
	ctx context.Context, svc domain.InstanceService, name string, cfg *domain.InstanceConfig,
) (*domain.ResolvedConfig, error) {
	var resolved *domain.ResolvedConfig

	var err error

	if cfg.CloneFrom != "" {
		resolved, err = svc.CloneInstance(ctx, cfg.CloneFrom, name, cfg)
	} else {
		resolved, err = svc.CreateInstance(ctx, name, cfg)
	}

	if err != nil {
		return resolved, fmt.Errorf("create instance: %w", err)
	}

	return resolved, nil
}

// execLifecycleOnCreate executes the on_create lifecycle command if set.
func (r *instanceResource) execLifecycleOnCreate(
	ctx context.Context, svc domain.InstanceService, name string, lcObj types.Object, resp *resource.CreateResponse,
) {
	lc := LifecycleCommandFromObject(lcObj)
	if lc == nil || lc.OnCreate == "" {
		return
	}

	execLifecycleCommand(ctx, svc, name, lc.OnCreate, "created but on_create command failed", &resp.Diagnostics)
}

// execLifecycleOnUpdate executes the on_update lifecycle command if set.
func (r *instanceResource) execLifecycleOnUpdate(
	ctx context.Context, svc domain.InstanceService, name string, lcObj types.Object, resp *resource.UpdateResponse,
) {
	lc := LifecycleCommandFromObject(lcObj)
	if lc == nil || lc.OnUpdate == "" {
		return
	}

	execLifecycleCommand(ctx, svc, name, lc.OnUpdate, "updated but on_update command failed", &resp.Diagnostics)
}

// execLifecycleCommand runs a lifecycle command in the guest and warns on
// failure — a failed command never fails the apply. verb carries the call-site
// wording ("created but on_create command failed") so each diagnostic keeps
// its distinct message.
func execLifecycleCommand(
	ctx context.Context, svc domain.InstanceService, name, command, verb string, diags *diag.Diagnostics,
) {
	err := svc.ExecInInstance(ctx, name, command)
	if err != nil {
		diags.AddWarning("Lifecycle Command Failed", fmt.Sprintf("Instance %s: %s", verb, err))
	}
}

// applyEdit applies in-place edits with the power-state orchestration Lima
// requires: limactl edit refuses running instances, so the VM is stopped first
// when running, edited, and the desired power state restored. The live
// instance is inspected once, up front; list edits go through editListEntries
// (template preservation + no-op guards) and the whole stop/edit/restore cycle
// is skipped when nothing would actually change. A successful edit records the
// freshly resolved config_hash on the plan model. Diagnostics are appended to
// resp; callers must check resp.Diagnostics.HasError() before continuing.
func (r *instanceResource) applyEdit(
	ctx context.Context,
	svc domain.InstanceService,
	name string,
	plan *InstanceModel,
	state InstanceModel,
	resp *resource.UpdateResponse,
) {
	inst, err := svc.ListInstance(ctx, name)
	if err != nil {
		sum, detail := serviceError(err, "Unable to Edit Instance")
		resp.Diagnostics.AddError(sum, detail)

		return
	}

	editCfg, cfgErr := editConfigFromPlan(plan)
	if cfgErr != nil {
		sum, detail := serviceError(cfgErr, "Unable to Edit Instance")
		resp.Diagnostics.AddError(sum, detail)

		return
	}

	editListEntries(inst, &state, editCfg)

	if !editNeeded(plan, &state, editCfg) {
		return
	}

	err = r.stopForEdit(ctx, svc, inst)
	if err != nil {
		sum, detail := serviceError(err, "Unable to Edit Instance")
		resp.Diagnostics.AddError(sum, detail)

		return
	}

	resolved, err := svc.EditInstance(ctx, name, editCfg)
	if err != nil {
		r.reportEditFailure(ctx, svc, inst, name, err, resp)

		return
	}

	if resolved != nil {
		plan.ConfigHash = types.StringValue(resolved.ConfigHash)
	}

	degraded, err := r.restoreRunning(ctx, svc, name, plan.Running, state.Running)
	if err != nil {
		r.recoverAfterFailedRestore(ctx, svc, plan, name, "edited", err, resp)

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
	refreshResource(ctx, model, r.instanceLookupName, svc.ListInstance, applyInstanceModel)
}

// instanceLookupName returns the real Lima name for the refresh lookup: the
// model carries the logical name, the service expects the prefixed name.
func (r *instanceResource) instanceLookupName(model *InstanceModel) string {
	return effectiveName(r.client.NamePrefix, model.Name.ValueString())
}

// applyInstanceModel applies the live instance state to the model.
func applyInstanceModel(model *InstanceModel, inst domain.Instance) { model.ApplyInstance(inst) }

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
	r.recordStoppedInstance(ctx, svc, model, name, &resp.State)

	resp.Diagnostics.AddError(
		"Instance Created but Post-Create Step Failed",
		fmt.Sprintf("The Lima instance %q was created, but a post-create step failed: %s. "+
			"The instance is recorded in state so 'tofu destroy' removes it; "+
			"the next apply retries the failed step.", name, cause),
	)
}

// recordStoppedInstance records the truthful stopped state after a partial
// failure: the model gets its qualified ID and running=false, a best-effort
// refresh fills live values (they win when readable), and the model is written
// to state. The framework persists state set alongside an error diagnostic.
func (r *instanceResource) recordStoppedInstance(
	ctx context.Context, svc domain.InstanceService, model *InstanceModel, name string, state *tfsdk.State,
) {
	model.ID = types.StringValue(qualifyResourceID(hostFromModel(model.Host), name))
	model.Running = types.BoolValue(false)
	r.refreshInstance(ctx, svc, model)
	state.Set(ctx, model)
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
	detail, degraded := r.restorePowerAfterFailure(ctx, svc, inst, name, detail)
	resp.Diagnostics.AddError(sum, detail)

	if degraded {
		addDegradedStartWarning(&resp.Diagnostics, name)
	}
}

// restorePowerAfterFailure best-effort returns the VM to its original power
// state after a failed in-place change (edit or rename): the VM was stopped
// for the change, so when the pre-fetch showed it running, start it again.
// Returns the detail extended with what happened to power, and degraded when
// the start was degraded.
func (r *instanceResource) restorePowerAfterFailure(
	ctx context.Context, svc domain.InstanceService, inst domain.Instance, name, detail string,
) (string, bool) {
	if normalizeStatus(inst.Status) != normalizedRunning {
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

// recoverAfterFailedRestore records truthful state after the in-place change
// (edit or rename) was applied but the power-state restore failed: the plan
// model (the change WAS applied) with running=false plus a best-effort refresh
// (live values win when readable), and a dedicated error naming the remedies.
// verb carries the call-site wording ("edited"/"renamed"). The framework
// persists state set alongside an error diagnostic.
func (r *instanceResource) recoverAfterFailedRestore(
	ctx context.Context, svc domain.InstanceService, model *InstanceModel, name, verb string,
	cause error, resp *resource.UpdateResponse,
) {
	r.recordStoppedInstance(ctx, svc, model, name, &resp.State)

	resp.Diagnostics.AddError(
		"Instance Updated but Restart Failed",
		fmt.Sprintf("The Lima instance %q was %s, but the restart failed: %s. "+
			"The instance is recorded in state as stopped, so the next apply retries the start "+
			"and 'tofu destroy' removes it.", name, verb, cause),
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
		knownBool(plan.AutostartKeepAlive) && plan.AutostartKeepAlive.ValueBool(),
		plan.AutostartUser.ValueString())
	if err != nil {
		return fmt.Errorf("enable autostart: %w", err)
	}

	return nil
}

// autostartFlagsUnchanged reports whether the declarative autostart flags are
// equal in plan and state.
func autostartFlagsUnchanged(plan, state InstanceModel) bool {
	return plan.AutostartCondition.Equal(state.AutostartCondition) &&
		plan.AutostartKeepAlive.Equal(state.AutostartKeepAlive) &&
		plan.AutostartUser.Equal(state.AutostartUser)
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
	if listErr == nil && normalizeStatus(inst.Status) == normalizedRunning {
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

// startAfterCreate starts the instance when the desired running state is true.
// A failed start recovers the partially created instance into state (the VM
// exists); a degraded start warns. Diagnostics are appended to resp; callers
// must check resp.Diagnostics.HasError() before continuing.
func (r *instanceResource) startAfterCreate(
	ctx context.Context, svc domain.InstanceService, name string, model *InstanceModel, resp *resource.CreateResponse,
) {
	degraded, err := r.startIfRunning(ctx, svc, name, model.Running)
	if err != nil {
		r.recoverPartialCreate(ctx, svc, model, name, err, resp)

		return
	}

	if degraded {
		addDegradedStartWarning(&resp.Diagnostics, name)
	}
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
	if normalizeStatus(inst.Status) != normalizedRunning {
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
// scalar attributes, any of the declared lists, or the scalar/object/map
// attributes lima edit can set.
func instanceEditChanged(plan, state *InstanceModel) bool {
	return scalarEditChanged(plan, state) ||
		listAttrChanged(plan.Mounts, state.Mounts, MountsFromList) ||
		listAttrChanged(plan.PortForwards, state.PortForwards, PortForwardsFromList) ||
		listAttrChanged(plan.AdditionalDisks, state.AdditionalDisks, AdditionalDisksFromList) ||
		listAttrChanged(plan.Networks, state.Networks, NetworksFromList) ||
		mediaEditChanged(plan, state)
}

// mediaEditChanged reports whether any of the A4-1 audit attributes changed:
// mount_inotify, nested_virtualization, dns, block_devices, param, video,
// vm_opts and ssh. Null and [] are equivalent (the declared-entry view), and
// unpack errors count as changed (the edit surfaces the real error).
func mediaEditChanged(plan, state *InstanceModel) bool {
	return boolPtrEditChanged(plan.MountInotify, state.MountInotify) ||
		boolPtrEditChanged(plan.NestedVirtualization, state.NestedVirtualization) ||
		listsDiffer(stringsFromList(plan.DNS), stringsFromList(state.DNS)) ||
		listsDiffer(stringsFromList(plan.BlockDevices), stringsFromList(state.BlockDevices)) ||
		!maps.Equal(stringMapFromMap(plan.Param), stringMapFromMap(state.Param)) ||
		!shapesEqual(VideoFromObject(plan.Video), VideoFromObject(state.Video)) ||
		!shapesEqual(VMOptsFromObject(plan.VMOpts), VMOptsFromObject(state.VMOpts)) ||
		!shapesEqual(SSHFromObject(plan.SSH), SSHFromObject(state.SSH))
}

// boolPtrEditChanged compares two optional bools: nil and unknown both decode
// to nil, so a null↔unknown transition is not a change.
func boolPtrEditChanged(plan, state types.Bool) bool {
	return !boolPtrsEqual(boolPtrFromTypes(plan), boolPtrFromTypes(state))
}

// boolPtrsEqual reports whether two optional bools carry the same value.
func boolPtrsEqual(a, b *bool) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}

	return *a == *b
}

// shapesEqual reports whether two decoded nested-object shapes are deeply
// equal (nil equals nil; pointers are followed).
func shapesEqual[T any](a, b *T) bool {
	return reflect.DeepEqual(a, b)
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
// mount_type, the declared list entries, and the scalar/object/map attributes
// lima edit can set); everything else is re-rendered from the live instance.
// Null and [] lists both carry nil: no declared entries.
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

	cfg.Networks, err = NetworksFromList(plan.Networks)
	if err != nil {
		return nil, fmt.Errorf("networks: %w", err)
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

	if len(cfg.Networks) == 0 {
		cfg.Networks = nil
	}

	// Scalar/object/map attributes lima edit can set in place. Null and unknown
	// decode to nil/empty, which buildSetExpressions skips ("stop managing").
	cfg.DNS = normalizedStrings(stringsFromList(plan.DNS))
	cfg.BlockDevices = normalizedStrings(stringsFromList(plan.BlockDevices))
	cfg.Param = stringMapFromMap(plan.Param)
	cfg.Video = VideoFromObject(plan.Video)
	cfg.VMOpts = VMOptsFromObject(plan.VMOpts)
	cfg.SSH = SSHFromObject(plan.SSH)
	cfg.MountInotify = boolPtrFromTypes(plan.MountInotify)
	cfg.NestedVirtualization = boolPtrFromTypes(plan.NestedVirtualization)

	return cfg, nil
}

// normalizedStrings collapses an empty slice to nil so a declared [] and a
// declared null are the same "no entries" value downstream.
func normalizedStrings(values []string) []string {
	if len(values) == 0 {
		return nil
	}

	return values
}

// editNeeded reports whether the edit config carries anything to change: a
// scalar attribute, a list that survived preservation and the no-op guards in
// editListEntries, or any of the in-place-editable scalar/object/map attributes.
func editNeeded(plan, state *InstanceModel, cfg *domain.InstanceConfig) bool {
	return scalarEditChanged(plan, state) ||
		listsEditPending(cfg) ||
		shapesEditPending(cfg) ||
		flagsEditPending(cfg)
}

// listsEditPending reports whether any list field carries entries to edit.
func listsEditPending(cfg *domain.InstanceConfig) bool {
	return cfg.Mounts != nil || cfg.PortForwards != nil || cfg.AdditionalDisks != nil ||
		cfg.Networks != nil || cfg.DNS != nil || cfg.BlockDevices != nil
}

// shapesEditPending reports whether any object or map field carries a change.
func shapesEditPending(cfg *domain.InstanceConfig) bool {
	return cfg.Param != nil || cfg.Video != nil || cfg.VMOpts != nil || cfg.SSH != nil
}

// flagsEditPending reports whether either boolean flag carries a change.
func flagsEditPending(cfg *domain.InstanceConfig) bool {
	return cfg.MountInotify != nil || cfg.NestedVirtualization != nil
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

	applyListEdit(cfg, view, state.Mounts, newMountEditor())
	applyListEdit(cfg, view, state.PortForwards, newPortForwardEditor())
	applyListEdit(cfg, view, state.AdditionalDisks, newDiskEditor())
}

// listEditor bundles the per-list in-place-edit callbacks applyListEdit
// needs on top of the shared matcher: how to read the declared list out of
// cfg, the live entries to compare against, the plain-mode gate (mounts and
// port forwards drop in plain mode; disks do not) and the view→declared
// conversion for preserved entries.
type listEditor[E, V any] struct {
	listMatcher[E, V]

	plainGated bool
	declaredOf func(cfg *domain.InstanceConfig) *[]E
	liveOf     func(view domain.InstanceConfigView) []V
	toDeclared func(V) E
	unpack     func(types.List) ([]E, error)
}

// newMountEditor returns the mounts list editor.
func newMountEditor() listEditor[domain.MountShape, domain.MountView] {
	return listEditor[domain.MountShape, domain.MountView]{
		listMatcher: newMountMatcher(),
		plainGated:  true,
		declaredOf: func(cfg *domain.InstanceConfig) *[]domain.MountShape {
			return &cfg.Mounts
		},
		liveOf: func(view domain.InstanceConfigView) []domain.MountView {
			return view.Mounts
		},
		toDeclared: toMountShape,
		unpack:     MountsFromList,
	}
}

// newPortForwardEditor returns the port-forwards list editor.
func newPortForwardEditor() listEditor[domain.PortForwardShape, domain.PortForwardView] {
	return listEditor[domain.PortForwardShape, domain.PortForwardView]{
		listMatcher: newPortForwardMatcher(),
		plainGated:  true,
		declaredOf: func(cfg *domain.InstanceConfig) *[]domain.PortForwardShape {
			return &cfg.PortForwards
		},
		liveOf: func(view domain.InstanceConfigView) []domain.PortForwardView {
			return view.PortForwards
		},
		toDeclared: toPortForwardShape,
		unpack:     PortForwardsFromList,
	}
}

// newDiskEditor returns the additional-disks list editor. Disks are not
// affected by plain mode: Lima keeps them there.
func newDiskEditor() listEditor[domain.AdditionalDisk, domain.AdditionalDisk] {
	return listEditor[domain.AdditionalDisk, domain.AdditionalDisk]{
		listMatcher: newDiskMatcher(),
		plainGated:  false,
		declaredOf: func(cfg *domain.InstanceConfig) *[]domain.AdditionalDisk {
			return &cfg.AdditionalDisks
		},
		liveOf: func(view domain.InstanceConfigView) []domain.AdditionalDisk {
			return view.AdditionalDisks
		},
		toDeclared: toAdditionalDisk,
		unpack:     AdditionalDisksFromList,
	}
}

// applyListEdit finalizes one declared list of cfg: unchanged → nil; plain
// mode (for gated lists) → nil; otherwise declared entries plus preserved
// template entries, dropped when the merged list already matches the live
// config.
func applyListEdit[E, V any](cfg *domain.InstanceConfig, view domain.InstanceConfigView,
	stateList types.List,
	editor listEditor[E, V],
) {
	declared := editor.declaredOf(cfg)

	if *declared == nil {
		return
	}

	previous, previousOK := declaredEntries(stateList, editor.unpack)

	if previousOK && !listsDiffer(*declared, previous) {
		*declared = nil

		return
	}

	if editor.plainGated && view.Plain != nil && *view.Plain {
		*declared = nil

		return
	}

	final := mergeForEdit(editor.listMatcher, *declared,
		preservedEntries(editor.listMatcher, editor.liveOf(view), previous), editor.toDeclared)

	if editIsNoOp(editor.listMatcher, final, editor.liveOf(view)) {
		*declared = nil

		return
	}

	*declared = final
}

// declaredEntries unpacks the state's declared entries for a list. A
// malformed state list yields nil entries (preserve everything live) and
// false (the list counts as changed).
func declaredEntries[E any](stateList types.List, unpack func(types.List) ([]E, error)) ([]E, bool) {
	entries, err := unpack(stateList)
	if err != nil {
		return nil, false
	}

	return entries, true
}

// knownBool reports whether the value is neither null nor unknown.
func knownBool(b types.Bool) bool {
	return !b.IsNull() && !b.IsUnknown()
}
