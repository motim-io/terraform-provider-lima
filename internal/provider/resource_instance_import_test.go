package provider_test

import (
	"context"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/motim/terraform-provider-lima/internal/helpers"
	limaProvider "github.com/motim/terraform-provider-lima/internal/provider"
)

// planStringRequiresReplace runs the plan modifiers of a string schema attribute
// against a crafted request, mirroring the framework's plan cycle, and reports
// whether any modifier required replacement. state and plan carry the imported
// state (both non-null); stateValue, configValue and planValue are the
// attribute values the modifiers see.
func planStringRequiresReplace(
	t *testing.T, res resource.Resource, name string,
	state tfsdk.State, plan tfsdk.Plan, stateValue, configValue, planValue types.String,
) bool {
	t.Helper()

	var schemaResp resource.SchemaResponse
	res.Schema(context.Background(), resource.SchemaRequest{}, &schemaResp)

	strAttr, ok := schemaResp.Schema.Attributes[name].(schema.StringAttribute)
	if !ok {
		t.Fatalf("attribute %q is not a string attribute (%T)", name, schemaResp.Schema.Attributes[name])
	}

	req := planmodifier.StringRequest{
		Path:        path.Root(name),
		ConfigValue: configValue,
		PlanValue:   planValue,
		State:       state,
		StateValue:  stateValue,
		Plan:        plan,
	}

	resp := planmodifier.StringResponse{PlanValue: planValue}

	for _, modifier := range strAttr.PlanModifiers {
		modifier.PlanModifyString(context.Background(), req, &resp)
	}

	return resp.RequiresReplace
}

// importInstance drives ImportState for the named live instance on the local
// host and fails on any diagnostic, returning the import response.
func importInstance(t *testing.T, res resource.Resource, name string) *resource.ImportStateResponse {
	t.Helper()

	return importRemoteState(t, res, hostNameLocal+"/"+name)
}

// runImport drives ImportState with the given import ID without asserting on
// diagnostics, for tests that expect an error diagnostic.
func runImport(t *testing.T, res resource.Resource, importID string) *resource.ImportStateResponse {
	t.Helper()

	resp := importResponse(t, res)

	withImport, ok := res.(resource.ResourceWithImportState)
	if !ok {
		t.Fatalf("resource does not implement ResourceWithImportState (%T)", res)
	}

	withImport.ImportState(context.Background(), resource.ImportStateRequest{ID: importID}, resp)

	return resp
}

// TestImportRecordsObservedState pins the F19 fix: import records everything
// Lima reports (status, cpus, memory, disk, vm_type, arch, protected, running,
// ssh_*, lima_version, hostname, dir) so a configuration matching reality
// plans clean, while desired-only attributes (template, mounts) stay null so
// the next apply adopts the instance.
func TestImportRecordsObservedState(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	inst := baseInstance()

	svc := newFakeInstanceService()
	svc.instances[instanceName] = inst
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[0]()
	configureResource(t, res, newInstanceClient(svc))

	resp := importInstance(t, res, instanceName)

	var model limaProvider.InstanceModel
	if diags := resp.State.Get(context.Background(), &model); diags.HasError() {
		t.Fatalf("state Get diagnostics: %v", diags)
	}

	// Every observed attribute must reflect the live instance; desired-only
	// attributes stay null so the next apply adopts the instance.
	checks := []struct {
		attr string
		got  any
		want any
	}{
		{attrStatus, model.Status, types.StringValue(normalizedStatusRunning)},
		{attrCPUs, model.CPUs, types.Int64Value(int64(inst.CPUs))},
		{attrMemory, model.Memory, types.StringValue(instanceMemoryFlag)},
		{attrDisk, model.Disk, types.StringValue(testSizeLarge)},
		{attrVMType, model.VMType, types.StringValue(string(inst.Type))},
		{attrArch, model.Arch, types.StringValue(string(inst.Arch))},
		{attrProtected, model.Protected, types.BoolValue(inst.Protected)},
		{attrRunning, model.Running, types.BoolValue(true)},
		{attrSSHAddress, model.SSHAddress, types.StringValue(inst.SSHAddress)},
		{attrSSHConfigFile, model.SSHConfigFile, types.StringValue(inst.SSHConfigFile)},
		{attrSSHLocalPort, model.SSHLocalPort, types.Int64Null()},
		{attrSSHUser, model.SSHUser, types.StringNull()},
		{attrLimaVersion, model.LimaVersion, types.StringValue(inst.LimaVersion)},
		{attrHostname, model.Hostname, types.StringValue(inst.Hostname)},
		{attrDir, model.Dir, types.StringValue(inst.Dir)},
		{attrMessage, model.Message, types.StringValue(inst.Message)},
		{attrTemplate, model.Template, types.StringNull()},
	}

	for _, check := range checks {
		if check.got != check.want {
			t.Errorf("%s = %v, want %v", check.attr, check.got, check.want)
		}
	}

	if !model.Mounts.IsNull() {
		t.Errorf("mounts = %v, want null (desired-only attribute)", model.Mounts)
	}
}

// TestImportThenCleanPlan pins that a configuration declaring the live values
// (no config changes) forces no replacement after import: the imported state
// already carries them, so the replace-on-change modifiers see no diff. The
// message attribute is the discriminating case — RequiresReplaceIfConfigured
// replaces when a known config value differs from a null prior state, so an
// import that did not record the message would force replacement here.
func TestImportThenCleanPlan(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	inst := baseInstance()

	svc := newFakeInstanceService()
	svc.instances[instanceName] = inst
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[0]()
	configureResource(t, res, newInstanceClient(svc))

	resp := importInstance(t, res, instanceName)

	var model limaProvider.InstanceModel
	if diags := resp.State.Get(context.Background(), &model); diags.HasError() {
		t.Fatalf("state Get diagnostics: %v", diags)
	}

	// The proposed new state for a no-change plan; the modifiers only check it
	// is non-null, mirroring the framework's plan cycle.
	plan := tfsdkPlan(t, res, nil)

	cases := []struct {
		attr  string
		state types.String
		live  string
	}{
		{attrMessage, model.Message, inst.Message},
		{attrArch, model.Arch, string(inst.Arch)},
	}

	for _, testCase := range cases {
		t.Run(testCase.attr, func(t *testing.T) {
			t.Parallel()

			configValue := types.StringValue(testCase.live)

			if planStringRequiresReplace(t, res, testCase.attr,
				resp.State, plan, testCase.state, configValue, configValue) {
				t.Errorf("plan after import requires replacement for %s", testCase.attr)
			}
		})
	}
}

// TestImportUnknownHost pins that importing an instance on a host the provider
// does not serve reports an Invalid Host diagnostic.
func TestImportUnknownHost(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[0]()
	configureResource(t, res, newInstanceClient(newFakeInstanceService()))

	resp := runImport(t, res, unknownHost+"/"+instanceName)

	if !diagsContainInvalidHost(resp.Diagnostics) {
		t.Errorf("ImportState() diagnostics = %v, want an Invalid Host diagnostic", resp.Diagnostics)
	}
}

// TestImportInstanceNotFound pins that importing a name the host does not
// serve reports an Instance Not Found diagnostic.
func TestImportInstanceNotFound(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[0]()
	configureResource(t, res, newInstanceClient(newFakeInstanceService()))

	resp := runImport(t, res, hostNameLocal+"/"+instanceImport)

	assertDiagSummary(t, resp.Diagnostics, diag.SeverityError, "Instance Not Found")
}

// TestImportInstanceReadError pins that a failing live read during import
// reports the service error.
func TestImportInstanceReadError(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	svc := newFakeInstanceService()
	svc.listErr = errFakeOp
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[0]()
	configureResource(t, res, newInstanceClient(svc))

	resp := runImport(t, res, hostNameLocal+"/"+instanceImport)

	assertDiagSummary(t, resp.Diagnostics, diag.SeverityError, "Unable to Read Instance")
}
