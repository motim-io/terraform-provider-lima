package provider_test

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/resource"

	"github.com/motim/terraform-provider-lima/internal/domain"
	"github.com/motim/terraform-provider-lima/internal/helpers"
	limaProvider "github.com/motim/terraform-provider-lima/internal/provider"
)

// runRenameUpdate registers inst under instanceName, drives Update with a plan
// renaming it to instanceRenamed, and returns the response.
func runRenameUpdate(
	t *testing.T, svc *fakeInstanceService, inst domain.Instance,
) *resource.UpdateResponse {
	t.Helper()

	svc.instances[instanceName] = inst
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[0]()
	configureResource(t, res, newInstanceClient(svc))

	planAttrs := instanceAttrs(map[string]any{attrName: instanceRenamed})
	stateAttrs := instanceAttrs(nil)

	resp := updateResponse(t, res)
	res.Update(context.Background(), updateRequest(t, res, planAttrs, stateAttrs), resp)

	return resp
}

// renamedID is the state ID a rename to instanceRenamed must produce.
func renamedID() string { return hostNameLocal + "/" + instanceRenamed }

// TestRenameInPlace pins F20: a name change renames the instance in place —
// RenameInstance is called with the prior and new names, the VM is not
// destroyed, and the state ID follows the new name. A stopped instance is
// renamed without power-state orchestration.
func TestRenameInPlace(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	svc := newFakeInstanceService()
	inst := baseInstance()
	inst.Status = instanceStatusStopped

	resp := runRenameUpdate(t, svc, inst)

	for _, di := range resp.Diagnostics {
		t.Fatalf("Update() diagnostic: %s - %s", di.Summary(), di.Detail())
	}

	if svc.renameFrom != instanceName || svc.renameTo != instanceRenamed {
		t.Errorf("RenameInstance(%q, %q), want (%q, %q)",
			svc.renameFrom, svc.renameTo, instanceName, instanceRenamed)
	}

	if slices.Contains(svc.calls, "DeleteInstance") {
		t.Errorf("calls = %v, want no DeleteInstance (rename is in place)", svc.calls)
	}

	if slices.Contains(svc.calls, "StopInstance") || slices.Contains(svc.calls, "StartInstance") {
		t.Errorf("calls = %v, want no power orchestration for a stopped instance", svc.calls)
	}

	var model limaProvider.InstanceModel
	if diags := resp.State.Get(context.Background(), &model); diags.HasError() {
		t.Fatalf("state Get diagnostics: %v", diags)
	}

	if model.ID.ValueString() != renamedID() {
		t.Errorf("state id = %q, want %q", model.ID.ValueString(), renamedID())
	}
}

// TestRenameRunningPreservesPower pins that renaming a running instance
// orchestrates stop → rename → start, in that order, and the VM ends running
// (its prior power state is preserved).
func TestRenameRunningPreservesPower(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	svc := newFakeInstanceService()

	resp := runRenameUpdate(t, svc, baseInstance())

	for _, di := range resp.Diagnostics {
		t.Fatalf("Update() diagnostic: %s - %s", di.Summary(), di.Detail())
	}

	stopIdx := slices.Index(svc.calls, "StopInstance")
	renameIdx := slices.Index(svc.calls, "RenameInstance")
	startIdx := slices.Index(svc.calls, "StartInstance")

	if stopIdx == -1 || renameIdx == -1 || startIdx == -1 ||
		stopIdx >= renameIdx || renameIdx >= startIdx {
		t.Errorf("calls = %v, want StopInstance before RenameInstance before StartInstance",
			svc.calls)
	}

	var model limaProvider.InstanceModel
	if diags := resp.State.Get(context.Background(), &model); diags.HasError() {
		t.Fatalf("state Get diagnostics: %v", diags)
	}

	if !model.Running.ValueBool() {
		t.Error("state running = false, want true (prior power state preserved)")
	}

	if model.ID.ValueString() != renamedID() {
		t.Errorf("state id = %q, want %q", model.ID.ValueString(), renamedID())
	}
}

// TestRenameListError pins that a failed pre-rename inspection reports
// "Unable to Rename Instance" and skips the rename.
func TestRenameListError(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	svc := newFakeInstanceService()
	svc.listErr = errFakeOp

	resp := runRenameUpdate(t, svc, baseInstance())

	assertDiagSummary(t, resp.Diagnostics, diag.SeverityError, "Unable to Rename Instance")

	if svc.renameFrom != "" {
		t.Errorf("RenameInstance called (%q, %q), want none after a failed inspection",
			svc.renameFrom, svc.renameTo)
	}
}

// TestRenameStopError pins that a failed stop (for a running instance) reports
// "Unable to Rename Instance", skips the rename, and attempts no power restore.
func TestRenameStopError(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	svc := newFakeInstanceService()
	svc.stopErr = errFakeOp

	resp := runRenameUpdate(t, svc, baseInstance())

	assertDiagSummary(t, resp.Diagnostics, diag.SeverityError, "Unable to Rename Instance")

	if svc.renameFrom != "" {
		t.Errorf("RenameInstance called (%q, %q), want none after a failed stop",
			svc.renameFrom, svc.renameTo)
	}

	if slices.Contains(svc.calls, "StartInstance") {
		t.Errorf("calls = %v, want no power restore after a failed stop", svc.calls)
	}
}

// TestRenameError pins that a failed rename best-effort restores the prior
// power state and reports "Unable to Rename Instance"; the instance keeps its
// old name.
func TestRenameError(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	svc := newFakeInstanceService()
	svc.renameErr = errFakeOp

	resp := runRenameUpdate(t, svc, baseInstance())

	assertDiagSummary(t, resp.Diagnostics, diag.SeverityError, "Unable to Rename Instance")

	if !slices.ContainsFunc(resp.Diagnostics, func(d diag.Diagnostic) bool {
		return d.Severity() == diag.SeverityError &&
			strings.Contains(d.Detail(), "Power state was restored")
	}) {
		t.Errorf("diagnostics = %v, want the rename error detail to say power was restored",
			resp.Diagnostics)
	}

	if _, ok := svc.instances[instanceName]; !ok {
		t.Errorf("instances = %v, want the instance still under its old name", svc.instances)
	}
}

// TestRenameErrorRestoreDegraded pins that a failed rename whose power restore
// was degraded warns: the error detail says power was restored degraded and a
// degraded-start warning accompanies it.
func TestRenameErrorRestoreDegraded(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	svc := newFakeInstanceService()
	svc.renameErr = errFakeOp
	svc.startErr = errFakeOp
	svc.startDegraded = true

	resp := runRenameUpdate(t, svc, baseInstance())

	assertDiagSummary(t, resp.Diagnostics, diag.SeverityError, "Unable to Rename Instance")

	if !slices.ContainsFunc(resp.Diagnostics, func(d diag.Diagnostic) bool {
		return d.Severity() == diag.SeverityError &&
			strings.Contains(d.Detail(), "degraded")
	}) {
		t.Errorf("diagnostics = %v, want the rename error detail to say power was restored degraded",
			resp.Diagnostics)
	}

	if !slices.ContainsFunc(resp.Diagnostics, func(d diag.Diagnostic) bool {
		return d.Severity() == diag.SeverityWarning &&
			strings.Contains(d.Summary(), "Degraded")
	}) {
		t.Errorf("diagnostics = %v, want a degraded-start warning", resp.Diagnostics)
	}
}

// TestRenameRestartFailed pins that a rename which succeeded but whose restart
// failed records the truthful stopped state (new name, running=false) and
// reports "Instance Updated but Restart Failed".
func TestRenameRestartFailed(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	svc := newFakeInstanceService()
	svc.startErr = errFakeOp

	resp := runRenameUpdate(t, svc, baseInstance())

	assertDiagSummary(t, resp.Diagnostics, diag.SeverityError, testSummaryRestartFailed)

	if !slices.ContainsFunc(resp.Diagnostics, func(d diag.Diagnostic) bool {
		return d.Severity() == diag.SeverityError &&
			strings.Contains(d.Detail(), "was renamed")
	}) {
		t.Errorf("diagnostics = %v, want the restart-failed detail to say the instance was renamed",
			resp.Diagnostics)
	}

	if resp.State.Raw.IsNull() {
		t.Fatal("Update() should record the renamed instance as stopped after a failed restart")
	}

	var model limaProvider.InstanceModel
	if diags := resp.State.Get(context.Background(), &model); diags.HasError() {
		t.Fatalf("state Get diagnostics: %v", diags)
	}

	if model.Running.ValueBool() {
		t.Error("state running = true, want false after a failed restart")
	}

	if model.ID.ValueString() != renamedID() {
		t.Errorf("state id = %q, want %q", model.ID.ValueString(), renamedID())
	}
}

// TestRenameRestartDegraded pins that a degraded restart after a rename warns
// instead of failing: the VM is running, so the update completes.
func TestRenameRestartDegraded(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	svc := newFakeInstanceService()
	svc.startErr = errFakeOp
	svc.startDegraded = true

	resp := runRenameUpdate(t, svc, baseInstance())

	if resp.Diagnostics.HasError() {
		t.Errorf("Update() diagnostics = %v, want no error for a degraded restart",
			resp.Diagnostics)
	}

	if !slices.ContainsFunc(resp.Diagnostics, func(d diag.Diagnostic) bool {
		return d.Severity() == diag.SeverityWarning &&
			strings.Contains(d.Summary(), "Degraded")
	}) {
		t.Errorf("diagnostics = %v, want a degraded-start warning", resp.Diagnostics)
	}

	var model limaProvider.InstanceModel
	if diags := resp.State.Get(context.Background(), &model); diags.HasError() {
		t.Fatalf("state Get diagnostics: %v", diags)
	}

	if !model.Running.ValueBool() {
		t.Error("state running = false, want true (degraded start leaves the VM running)")
	}
}
