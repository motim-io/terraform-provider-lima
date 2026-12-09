package provider_test

import (
	"context"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"

	"github.com/motim/terraform-provider-lima/internal/helpers"
	limaProvider "github.com/motim/terraform-provider-lima/internal/provider"
)

// The replaceOnRealChange modifier (A5-CRIT) must NOT destroy a resource on
// null transitions: adopting an imported resource (null → value) or removing an
// attribute from configuration (value → null) are not "real changes". Only a
// change between two known, different values replaces. These tests pin that
// behaviour for every attribute type the modifier is attached to.

// Transition-case names shared by the per-type modifier tests.
const (
	rcCaseCreate    = "create (state raw null)"
	rcCaseDestroy   = "destroy (plan raw null)"
	rcCaseAdopt     = "state null (import adoption)"
	rcCaseUnmanage  = "config null (un-managing)"
	rcCaseUnknown   = "config unknown"
	rcCaseEqual     = "equal known values"
	rcCaseDifferent = "different known values"
)

// Distinct known values used by the "different known values" cases.
const (
	rcValueA = "value-a"
	rcValueB = "value-b"
)

// ── request builders ──────────────────────────────────────────────────────

// nonNullRaw builds a non-null placeholder for State.Raw/Plan.Raw. The modifier
// only inspects Raw for nullness (the create/destroy guard), so the concrete
// type is irrelevant; see TestDiskSourceRequiresReplace for the same pattern.
func nonNullRaw() tftypes.Value {
	return tftypes.NewValue(tftypes.String, "non-null")
}

// rcStringReq builds a string plan-modifier request. stateRawNull / planRawNull
// model the create (State.Raw null) and destroy (Plan.Raw null) guards; update
// scenarios pass false for both.
func rcStringReq(state, config types.String, stateRawNull, planRawNull bool) planmodifier.StringRequest {
	req := planmodifier.StringRequest{
		StateValue:  state,
		ConfigValue: config,
		PlanValue:   config,
		Path:        path.Root("attr"),
	}

	if !stateRawNull {
		req.State.Raw = nonNullRaw()
	}

	if !planRawNull {
		req.Plan.Raw = nonNullRaw()
	}

	return req
}

// rcBoolReq builds a bool plan-modifier request.
func rcBoolReq(state, config types.Bool, stateRawNull, planRawNull bool) planmodifier.BoolRequest {
	req := planmodifier.BoolRequest{
		StateValue:  state,
		ConfigValue: config,
		PlanValue:   config,
		Path:        path.Root("attr"),
	}

	if !stateRawNull {
		req.State.Raw = nonNullRaw()
	}

	if !planRawNull {
		req.Plan.Raw = nonNullRaw()
	}

	return req
}

// rcListReq builds a list plan-modifier request.
func rcListReq(state, config types.List, stateRawNull, planRawNull bool) planmodifier.ListRequest {
	req := planmodifier.ListRequest{
		StateValue:  state,
		ConfigValue: config,
		PlanValue:   config,
		Path:        path.Root("attr"),
	}

	if !stateRawNull {
		req.State.Raw = nonNullRaw()
	}

	if !planRawNull {
		req.Plan.Raw = nonNullRaw()
	}

	return req
}

// rcMapReq builds a map plan-modifier request.
func rcMapReq(state, config types.Map, stateRawNull, planRawNull bool) planmodifier.MapRequest {
	req := planmodifier.MapRequest{
		StateValue:  state,
		ConfigValue: config,
		PlanValue:   config,
		Path:        path.Root("attr"),
	}

	if !stateRawNull {
		req.State.Raw = nonNullRaw()
	}

	if !planRawNull {
		req.Plan.Raw = nonNullRaw()
	}

	return req
}

// rcObjectReq builds an object plan-modifier request.
func rcObjectReq(state, config types.Object, stateRawNull, planRawNull bool) planmodifier.ObjectRequest {
	req := planmodifier.ObjectRequest{
		StateValue:  state,
		ConfigValue: config,
		PlanValue:   config,
		Path:        path.Root("attr"),
	}

	if !stateRawNull {
		req.State.Raw = nonNullRaw()
	}

	if !planRawNull {
		req.Plan.Raw = nonNullRaw()
	}

	return req
}

// ── value constructors ────────────────────────────────────────────────────
//
// Kept short so every case-table entry stays within the line-length limit.

// rcStringNull builds a null string value.
func rcStringNull() types.String { return types.StringNull() }

// rcStringValue builds a known string value.
func rcStringValue(v string) types.String { return types.StringValue(v) }

// rcStringUnknown builds an unknown string value.
func rcStringUnknown() types.String { return types.StringUnknown() }

// rcBoolNull builds a null bool value.
func rcBoolNull() types.Bool { return types.BoolNull() }

// rcBoolValue builds a known bool value.
func rcBoolValue(v bool) types.Bool { return types.BoolValue(v) }

// rcBoolUnknown builds an unknown bool value.
func rcBoolUnknown() types.Bool { return types.BoolUnknown() }

// rcListNull builds a null list-of-strings value.
func rcListNull() types.List { return types.ListNull(types.StringType) }

// rcListUnknown builds an unknown list-of-strings value.
func rcListUnknown() types.List { return types.ListUnknown(types.StringType) }

// rcListValue builds a list-of-strings value.
func rcListValue(values ...string) types.List {
	elems := make([]attr.Value, len(values))

	for i, v := range values {
		elems[i] = types.StringValue(v)
	}

	return types.ListValueMust(types.StringType, elems)
}

// rcMapNull builds a null map-of-strings value.
func rcMapNull() types.Map { return types.MapNull(types.StringType) }

// rcMapUnknown builds an unknown map-of-strings value.
func rcMapUnknown() types.Map { return types.MapUnknown(types.StringType) }

// rcMapValue builds a single-entry map-of-strings value.
func rcMapValue(val string) types.Map {
	return types.MapValueMust(types.StringType, map[string]attr.Value{"k": types.StringValue(val)})
}

// rcObjectAttrTypes returns the attribute types of the minimal object used by
// the object-modifier tests.
func rcObjectAttrTypes() map[string]attr.Type {
	return map[string]attr.Type{"enabled": types.BoolType}
}

// rcObjectNull builds a null object value.
func rcObjectNull() types.Object { return types.ObjectNull(rcObjectAttrTypes()) }

// rcObjectUnknown builds an unknown object value.
func rcObjectUnknown() types.Object { return types.ObjectUnknown(rcObjectAttrTypes()) }

// rcObjectValue builds an object value.
func rcObjectValue(enabled bool) types.Object {
	return types.ObjectValueMust(rcObjectAttrTypes(),
		map[string]attr.Value{"enabled": types.BoolValue(enabled)})
}

// ── generic runner ────────────────────────────────────────────────────────

// realChangeCase pairs a named transition scenario with a plan-modifier request
// and the expected RequiresReplace outcome.
type realChangeCase[T any] struct {
	name string
	req  T
	want bool
}

// runRealChangeCases runs every case through apply and asserts RequiresReplace.
func runRealChangeCases[T any](t *testing.T, cases []realChangeCase[T], apply func(T) bool) {
	t.Helper()

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			if got := apply(testCase.req); got != testCase.want {
				t.Errorf("RequiresReplace = %v, want %v", got, testCase.want)
			}
		})
	}
}

// ── apply adapters ────────────────────────────────────────────────────────

// rcApplyString runs the string modifier and reports RequiresReplace.
func rcApplyString(req planmodifier.StringRequest) bool {
	resp := &planmodifier.StringResponse{}
	limaProvider.ReplaceOnRealChangeString{}.PlanModifyString(context.Background(), req, resp)

	return resp.RequiresReplace
}

// rcApplyBool runs the bool modifier and reports RequiresReplace.
func rcApplyBool(req planmodifier.BoolRequest) bool {
	resp := &planmodifier.BoolResponse{}
	limaProvider.ReplaceOnRealChangeBool{}.PlanModifyBool(context.Background(), req, resp)

	return resp.RequiresReplace
}

// rcApplyList runs the list modifier and reports RequiresReplace.
func rcApplyList(req planmodifier.ListRequest) bool {
	resp := &planmodifier.ListResponse{}
	limaProvider.ReplaceOnRealChangeList{}.PlanModifyList(context.Background(), req, resp)

	return resp.RequiresReplace
}

// rcApplyMap runs the map modifier and reports RequiresReplace.
func rcApplyMap(req planmodifier.MapRequest) bool {
	resp := &planmodifier.MapResponse{}
	limaProvider.ReplaceOnRealChangeMap{}.PlanModifyMap(context.Background(), req, resp)

	return resp.RequiresReplace
}

// rcApplyObject runs the object modifier and reports RequiresReplace.
func rcApplyObject(req planmodifier.ObjectRequest) bool {
	resp := &planmodifier.ObjectResponse{}
	limaProvider.ReplaceOnRealChangeObject{}.PlanModifyObject(context.Background(), req, resp)

	return resp.RequiresReplace
}

// ── modifier behaviour ────────────────────────────────────────────────────

func TestReplaceOnRealChangeSkipsNullTransitions(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	runRealChangeCases(t, []realChangeCase[planmodifier.StringRequest]{
		{rcCaseCreate, rcStringReq(rcStringNull(), rcStringValue(rcValueA), true, false), false},
		{rcCaseDestroy, rcStringReq(rcStringValue(rcValueA), rcStringNull(), false, true), false},
		{rcCaseAdopt, rcStringReq(rcStringNull(), rcStringValue(rcValueA), false, false), false},
		{rcCaseUnmanage, rcStringReq(rcStringValue(rcValueA), rcStringNull(), false, false), false},
		{rcCaseUnknown, rcStringReq(rcStringValue(rcValueA), rcStringUnknown(), false, false), false},
		{rcCaseEqual, rcStringReq(rcStringValue(rcValueA), rcStringValue(rcValueA), false, false), false},
		{rcCaseDifferent, rcStringReq(rcStringValue(rcValueA), rcStringValue(rcValueB), false, false), true},
	}, rcApplyString)
}

func TestReplaceOnRealChangeBoolSkipsNullTransitions(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	runRealChangeCases(t, []realChangeCase[planmodifier.BoolRequest]{
		{rcCaseCreate, rcBoolReq(rcBoolNull(), rcBoolValue(true), true, false), false},
		{rcCaseDestroy, rcBoolReq(rcBoolValue(true), rcBoolNull(), false, true), false},
		{rcCaseAdopt, rcBoolReq(rcBoolNull(), rcBoolValue(true), false, false), false},
		{rcCaseUnmanage, rcBoolReq(rcBoolValue(true), rcBoolNull(), false, false), false},
		{rcCaseUnknown, rcBoolReq(rcBoolValue(true), rcBoolUnknown(), false, false), false},
		{rcCaseEqual, rcBoolReq(rcBoolValue(true), rcBoolValue(true), false, false), false},
		{rcCaseDifferent, rcBoolReq(rcBoolValue(true), rcBoolValue(false), false, false), true},
	}, rcApplyBool)
}

func TestReplaceOnRealChangeListSkipsNullTransitions(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	runRealChangeCases(t, []realChangeCase[planmodifier.ListRequest]{
		{rcCaseCreate, rcListReq(rcListNull(), rcListValue(rcValueA), true, false), false},
		{rcCaseDestroy, rcListReq(rcListValue(rcValueA), rcListNull(), false, true), false},
		{rcCaseAdopt, rcListReq(rcListNull(), rcListValue(rcValueA), false, false), false},
		{rcCaseUnmanage, rcListReq(rcListValue(rcValueA), rcListNull(), false, false), false},
		{rcCaseUnknown, rcListReq(rcListValue(rcValueA), rcListUnknown(), false, false), false},
		{rcCaseEqual, rcListReq(rcListValue(rcValueA), rcListValue(rcValueA), false, false), false},
		{rcCaseDifferent, rcListReq(rcListValue(rcValueA), rcListValue(rcValueB), false, false), true},
	}, rcApplyList)
}

func TestReplaceOnRealChangeMapSkipsNullTransitions(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	runRealChangeCases(t, []realChangeCase[planmodifier.MapRequest]{
		{rcCaseCreate, rcMapReq(rcMapNull(), rcMapValue(rcValueA), true, false), false},
		{rcCaseDestroy, rcMapReq(rcMapValue(rcValueA), rcMapNull(), false, true), false},
		{rcCaseAdopt, rcMapReq(rcMapNull(), rcMapValue(rcValueA), false, false), false},
		{rcCaseUnmanage, rcMapReq(rcMapValue(rcValueA), rcMapNull(), false, false), false},
		{rcCaseUnknown, rcMapReq(rcMapValue(rcValueA), rcMapUnknown(), false, false), false},
		{rcCaseEqual, rcMapReq(rcMapValue(rcValueA), rcMapValue(rcValueA), false, false), false},
		{rcCaseDifferent, rcMapReq(rcMapValue(rcValueA), rcMapValue(rcValueB), false, false), true},
	}, rcApplyMap)
}

func TestReplaceOnRealChangeObjectSkipsNullTransitions(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	runRealChangeCases(t, []realChangeCase[planmodifier.ObjectRequest]{
		{rcCaseCreate, rcObjectReq(rcObjectNull(), rcObjectValue(true), true, false), false},
		{rcCaseDestroy, rcObjectReq(rcObjectValue(true), rcObjectNull(), false, true), false},
		{rcCaseAdopt, rcObjectReq(rcObjectNull(), rcObjectValue(true), false, false), false},
		{rcCaseUnmanage, rcObjectReq(rcObjectValue(true), rcObjectNull(), false, false), false},
		{rcCaseUnknown, rcObjectReq(rcObjectValue(true), rcObjectUnknown(), false, false), false},
		{rcCaseEqual, rcObjectReq(rcObjectValue(true), rcObjectValue(true), false, false), false},
		{rcCaseDifferent, rcObjectReq(rcObjectValue(true), rcObjectValue(false), false, false), true},
	}, rcApplyObject)
}

func TestReplaceOnRealChangeDescriptions(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	modifiers := map[string]planmodifier.Describer{
		"String": limaProvider.ReplaceOnRealChangeString{},
		"Bool":   limaProvider.ReplaceOnRealChangeBool{},
		"List":   limaProvider.ReplaceOnRealChangeList{},
		"Map":    limaProvider.ReplaceOnRealChangeMap{},
		"Object": limaProvider.ReplaceOnRealChangeObject{},
	}

	for name, mod := range modifiers {
		for descName, desc := range map[string]string{
			"Description":         mod.Description(context.Background()),
			"MarkdownDescription": mod.MarkdownDescription(context.Background()),
		} {
			if desc == "" {
				t.Errorf("%s.%s is empty", name, descName)
			}

			if strings.HasSuffix(desc, ".") {
				t.Errorf("%s.%s = %q, want no trailing period", name, descName, desc)
			}
		}
	}
}

// ── schema wiring (A5-CRIT regression guard) ────────────────────────────────

// instanceSchema returns the lima_instance schema.
func instanceSchema(t *testing.T) schema.Schema {
	t.Helper()

	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[0]()

	var resp resource.SchemaResponse
	res.Schema(context.Background(), resource.SchemaRequest{}, &resp)

	return resp.Schema
}

// diskSchema returns the lima_disk schema.
func diskSchema(t *testing.T) schema.Schema {
	t.Helper()

	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[1]()

	var resp resource.SchemaResponse
	res.Schema(context.Background(), resource.SchemaRequest{}, &resp)

	return resp.Schema
}

// networkSchema returns the lima_network schema.
func networkSchema(t *testing.T) schema.Schema {
	t.Helper()

	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[2]()

	var resp resource.SchemaResponse
	res.Schema(context.Background(), resource.SchemaRequest{}, &resp)

	return resp.Schema
}

// assertRealChangeModifier reports whether any attached modifier is the
// replace-on-real-change one and compares against want. When want is true the
// attribute must carry exactly that one modifier; when false it may carry the
// plain RequiresReplace / RequiresReplaceIfConfigured it had before, or none.
func assertRealChangeModifier[T any](
	t *testing.T, name string, mods []T, want bool, isRealChange func(T) bool,
) {
	t.Helper()

	found := false

	for _, mod := range mods {
		if isRealChange(mod) {
			found = true
		}
	}

	if found != want {
		t.Errorf("attr %q: ReplaceOnRealChange modifier present = %v, want %v", name, found, want)
	}

	if want && len(mods) != 1 {
		t.Errorf("attr %q: %d plan modifiers, want exactly 1 (replace-on-real-change)", name, len(mods))
	}
}

// checkStringModifier asserts whether a string attribute carries the
// replace-on-real-change modifier.
func checkStringModifier(t *testing.T, sch schema.Schema, name string, want bool) {
	t.Helper()

	attr, ok := sch.Attributes[name].(schema.StringAttribute)
	if !ok {
		t.Fatalf("attr %q: expected StringAttribute, got %T", name, sch.Attributes[name])
	}

	assertRealChangeModifier(t, name, attr.PlanModifiers, want, func(mod planmodifier.String) bool {
		_, isRealChange := mod.(limaProvider.ReplaceOnRealChangeString)

		return isRealChange
	})
}

// checkBoolModifier asserts whether a bool attribute carries the
// replace-on-real-change modifier.
func checkBoolModifier(t *testing.T, sch schema.Schema, name string, want bool) {
	t.Helper()

	attr, ok := sch.Attributes[name].(schema.BoolAttribute)
	if !ok {
		t.Fatalf("attr %q: expected BoolAttribute, got %T", name, sch.Attributes[name])
	}

	assertRealChangeModifier(t, name, attr.PlanModifiers, want, func(mod planmodifier.Bool) bool {
		_, isRealChange := mod.(limaProvider.ReplaceOnRealChangeBool)

		return isRealChange
	})
}

// checkListModifier asserts whether a list attribute carries the
// replace-on-real-change modifier.
func checkListModifier(t *testing.T, sch schema.Schema, name string, want bool) {
	t.Helper()

	var mods []planmodifier.List

	switch typed := sch.Attributes[name].(type) {
	case schema.ListAttribute:
		mods = typed.PlanModifiers
	case schema.ListNestedAttribute:
		mods = typed.PlanModifiers
	default:
		t.Fatalf("attr %q: expected List attribute, got %T", name, sch.Attributes[name])
	}

	assertRealChangeModifier(t, name, mods, want, func(mod planmodifier.List) bool {
		_, isRealChange := mod.(limaProvider.ReplaceOnRealChangeList)

		return isRealChange
	})
}

// checkMapModifier asserts whether a map attribute carries the
// replace-on-real-change modifier.
func checkMapModifier(t *testing.T, sch schema.Schema, name string, want bool) {
	t.Helper()

	attr, ok := sch.Attributes[name].(schema.MapAttribute)
	if !ok {
		t.Fatalf("attr %q: expected MapAttribute, got %T", name, sch.Attributes[name])
	}

	assertRealChangeModifier(t, name, attr.PlanModifiers, want, func(mod planmodifier.Map) bool {
		_, isRealChange := mod.(limaProvider.ReplaceOnRealChangeMap)

		return isRealChange
	})
}

// checkObjectModifier asserts whether a single-nested attribute carries the
// replace-on-real-change modifier.
func checkObjectModifier(t *testing.T, sch schema.Schema, name string, want bool) {
	t.Helper()

	attr, ok := sch.Attributes[name].(schema.SingleNestedAttribute)
	if !ok {
		t.Fatalf("attr %q: expected SingleNestedAttribute, got %T", name, sch.Attributes[name])
	}

	assertRealChangeModifier(t, name, attr.PlanModifiers, want, func(mod planmodifier.Object) bool {
		_, isRealChange := mod.(limaProvider.ReplaceOnRealChangeObject)

		return isRealChange
	})
}

func TestInstanceSchemaReplaceOnRealChange(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	sch := instanceSchema(t)

	// Optional-only + Replace scalars switch to replace-on-real-change.
	for _, name := range []string{
		attrTemplate, "config", attrCloneFrom, "arch", "timezone",
		"minimum_lima_version", "os", "guest_install_prefix",
	} {
		checkStringModifier(t, sch, name, true)
	}

	// Bools.
	for _, name := range []string{
		"upgrade_packages", "propagate_proxy_env", "tpm", "plain",
	} {
		checkBoolModifier(t, sch, name, true)
	}

	// Lists (plain and nested).
	for _, name := range []string{"mount_types_unsupported", attrImages} {
		checkListModifier(t, sch, name, true)
	}

	for _, name := range []string{"provision", "probes", "copy_to_host"} {
		checkListModifier(t, sch, name, true)
	}

	// Maps.
	for _, name := range []string{"env"} {
		checkMapModifier(t, sch, name, true)
	}

	// Single-nested objects.
	for _, name := range []string{
		"firmware", "audio", "containerd", "host_resolver",
		"network_opts", "ca_certs", attrUser, "os_opts",
	} {
		checkObjectModifier(t, sch, name, true)
	}

	// NOT touched: name/host keep plain RequiresReplace, message keeps
	// RequiresReplaceIfConfigured, in-place lists keep no modifier.
	checkStringModifier(t, sch, "name", false)
	checkStringModifier(t, sch, "host", false)
	checkStringModifier(t, sch, "message", false)
	checkListModifier(t, sch, "mounts", false)
	checkListModifier(t, sch, "port_forwards", false)
	checkListModifier(t, sch, "additional_disks", false)

	// A4-1 audit (2026-12-09): these attributes are editable in place via
	// `limactl edit`, so they carry no replacement modifier.
	checkBoolModifier(t, sch, "mount_inotify", false)
	checkBoolModifier(t, sch, "nested_virtualization", false)
	checkListModifier(t, sch, "dns", false)
	checkListModifier(t, sch, "block_devices", false)
	checkListModifier(t, sch, "networks", false)
	checkMapModifier(t, sch, "param", false)
	checkObjectModifier(t, sch, "video", false)
	checkObjectModifier(t, sch, "vm_opts", false)
	checkObjectModifier(t, sch, "ssh", false)
}

func TestDiskSchemaReplaceOnRealChange(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	sch := diskSchema(t)

	// format switches to replace-on-real-change (null transition plausible on
	// import/removal).
	checkStringModifier(t, sch, "format", true)

	// NOT touched: name/host keep plain RequiresReplace, source keeps
	// RequiresReplace (create-only, pinned by TestDiskSourceRequiresReplace).
	checkStringModifier(t, sch, "name", false)
	checkStringModifier(t, sch, "host", false)
	checkStringModifier(t, sch, "source", false)
}

func TestNetworkSchemaReplaceOnRealChange(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	sch := networkSchema(t)

	// mode/gateway/interface switch to replace-on-real-change.
	checkStringModifier(t, sch, "mode", true)
	checkStringModifier(t, sch, "gateway", true)
	checkStringModifier(t, sch, "interface", true)

	// NOT touched: name/host keep plain RequiresReplace.
	checkStringModifier(t, sch, "name", false)
	checkStringModifier(t, sch, "host", false)
}

// TestInstanceImportAdoptionDoesNotReplace characterizes A5-CRIT end to end
// against the real schema: after import (state has only id/host/name, template
// null), declaring template must NOT mark replacement; removing it must NOT
// either; a genuine change still does.
func TestInstanceImportAdoptionDoesNotReplace(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	sch := instanceSchema(t)

	attr, ok := sch.Attributes[attrTemplate].(schema.StringAttribute)
	if !ok {
		t.Fatalf("template attribute is %T, want schema.StringAttribute", sch.Attributes[attrTemplate])
	}

	if len(attr.PlanModifiers) != 1 {
		t.Fatalf("template has %d plan modifiers, want 1", len(attr.PlanModifiers))
	}

	mod := attr.PlanModifiers[0]

	// Import adoption: template null in state, declared in config.
	adoptResp := &planmodifier.StringResponse{}
	mod.PlanModifyString(context.Background(),
		rcStringReq(rcStringNull(), rcStringValue(instanceTemplate), false, false), adoptResp)

	if adoptResp.RequiresReplace {
		t.Error("import adoption (template null -> value) must not require replacement")
	}

	// Un-managing: template removed from config.
	unmanageResp := &planmodifier.StringResponse{}
	mod.PlanModifyString(context.Background(),
		rcStringReq(rcStringValue(instanceTemplate), rcStringNull(), false, false), unmanageResp)

	if unmanageResp.RequiresReplace {
		t.Error("removing template (value -> null) must not require replacement")
	}

	// Genuine change between two known values still replaces.
	changeResp := &planmodifier.StringResponse{}
	mod.PlanModifyString(context.Background(),
		rcStringReq(rcStringValue(instanceTemplate), rcStringValue("template:debian"), false, false), changeResp)

	if !changeResp.RequiresReplace {
		t.Error("template change between two known values must require replacement")
	}
}
