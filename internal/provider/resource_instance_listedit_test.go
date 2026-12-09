package provider_test

import (
	"context"
	"slices"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/motim/terraform-provider-lima/internal/domain"
	"github.com/motim/terraform-provider-lima/internal/helpers"
	"github.com/motim/terraform-provider-lima/internal/provider"
)

// Live Lima config JSON fixtures for the in-place list-edit tests: the
// defaulted config `limactl list --json` reports for a fake instance.
const (
	listLiveMountsSrcOnly = `{"plain": false, "mounts": [{"location": "` + listMountSrc + `"}]}`
	listLiveMountsTpl     = `{"plain": false, "mounts": [{"location": "` + listMountSrc + `"}, ` +
		`{"location": "~", "mountPoint": "/Users/tester"}]}`
	listLiveMountsTplWD = `{"plain": false, "mounts": [{"location": "` + listMountSrc + `", ` +
		`"writable": true}, {"location": "~"}]}`
	listLivePlainMounts = `{"plain": true, "mounts": [{"location": "` + listMountSrc + `"}]}`
	listLiveMixed       = `{"plain": false, "mounts": [{"location": "` + listMountSrc + `", ` +
		`"writable": true}], "additionalDisks": []}`
	listTemplateMountLoc = "~"
)

// ── builders ─────────────────────────────────────────────────────────────────

func mountObject(t *testing.T, location string) types.Object {
	t.Helper()

	return obj(t, mountType(), map[string]attr.Value{
		imageAttrLocation: types.StringValue(location),
	})
}

func mountsListValue(t *testing.T, objects ...types.Object) types.List {
	t.Helper()

	return objectList(t, mountType(), objects...)
}

func portForwardObject(t *testing.T, guestPort int, proto string) types.Object {
	t.Helper()

	return obj(t, portForwardType(), map[string]attr.Value{
		attrGuestPort: types.Int64Value(int64(guestPort)),
		attrProto:     types.StringValue(proto),
	})
}

func portForwardsListValue(t *testing.T, objects ...types.Object) types.List {
	t.Helper()

	return objectList(t, portForwardType(), objects...)
}

func diskObject(t *testing.T, name string) types.Object {
	t.Helper()

	return obj(t, additionalDiskType(), map[string]attr.Value{
		attrName: types.StringValue(name),
	})
}

func disksListValue(t *testing.T, objects ...types.Object) types.List {
	t.Helper()

	return objectList(t, additionalDiskType(), objects...)
}

// portForwardShapeAt builds an exhaustive zero-valued port-forward shape
// carrying a single guest port.
func portForwardShapeAt(port int) domain.PortForwardShape {
	forward := newPortForwardShape()
	forward.GuestPort = new(port)

	return forward
}

// portForwardShapeAtProto builds portForwardShapeAt and sets the protocol.
func portForwardShapeAtProto(port int, proto string) domain.PortForwardShape {
	forward := portForwardShapeAt(port)
	forward.Proto = proto

	return forward
}

// requireCallOrder asserts the named service calls happened, in order.
func requireCallOrder(t *testing.T, calls []string, expected ...string) {
	t.Helper()

	last := -1

	for _, name := range expected {
		idx := slices.Index(calls, name)
		if idx < 0 {
			t.Errorf("call %q not recorded in %v", name, calls)

			return
		}

		if idx <= last {
			t.Errorf("call %q out of order in %v", name, calls)

			return
		}

		last = idx
	}
}

// ── schema ───────────────────────────────────────────────────────────────────

func TestInstanceSchemaListAttrsEditable(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	p := provider.New(nil, "0.1.0")
	res := p.Resources(context.Background())[0]()

	var resp resource.SchemaResponse
	res.Schema(context.Background(), resource.SchemaRequest{}, &resp)

	for _, name := range []string{attrMounts, attrPortForwards, attrAdditionalDisks} {
		listAttr, ok := resp.Schema.Attributes[name].(schema.ListNestedAttribute)
		if !ok {
			t.Fatalf("attr %q: expected ListNestedAttribute, got %T", name, resp.Schema.Attributes[name])
		}

		if len(listAttr.PlanModifiers) != 0 {
			t.Errorf("attr %q has %d plan modifiers, want 0 (editable in place)",
				name, len(listAttr.PlanModifiers))
		}
	}

	// Guard against over-switching: other lists still require replacement.
	provisionAttr, ok := resp.Schema.Attributes[attrProvision].(schema.ListNestedAttribute)
	if !ok {
		t.Fatalf("attr %q: expected ListNestedAttribute, got %T", attrProvision, resp.Schema.Attributes[attrProvision])
	}

	if len(provisionAttr.PlanModifiers) != 1 {
		t.Errorf("attr %q has %d plan modifiers, want 1 (still requires replace)",
			attrProvision, len(provisionAttr.PlanModifiers))
	}
}

// ── change detection ─────────────────────────────────────────────────────────

func TestListAttrChanged(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	nullList := types.ListNull(types.ObjectType{AttrTypes: mountType()})
	emptyList := objectList(t, mountType())
	single := mountObject(t, listMountSrc)
	one := mountsListValue(t, single)
	other := mountsListValue(t, mountObject(t, listMountForeign))
	two := mountsListValue(t, single, mountObject(t, listMountForeign))

	tests := []struct {
		name      string
		planList  types.List
		stateList types.List
		want      bool
	}{
		{name: "null equals empty", planList: nullList, stateList: emptyList, want: false},
		{name: "empty equals null", planList: emptyList, stateList: nullList, want: false},
		{name: "null vs populated", planList: nullList, stateList: one, want: true},
		{name: "empty vs populated", planList: emptyList, stateList: one, want: true},
		{name: "populated vs null", planList: one, stateList: nullList, want: true},
		{name: "differing populations", planList: one, stateList: two, want: true},
		{name: "different entries", planList: one, stateList: other, want: true},
		{name: "equal populations", planList: one, stateList: mountsListValue(t, single), want: false},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			got := provider.ListAttrChanged(testCase.planList, testCase.stateList, provider.MountsFromList)
			if got != testCase.want {
				t.Errorf("ListAttrChanged() = %v, want %v (%s)", got, testCase.want, testCase.name)
			}
		})
	}
}

func TestListAttrChangedMalformed(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	badList := types.ListValueMust(types.StringType, []attr.Value{types.StringValue(listMountSrc)})
	goodList := mountsListValue(t, mountObject(t, listMountSrc))

	if !provider.ListAttrChanged(badList, goodList, provider.MountsFromList) {
		t.Error("ListAttrChanged() = false, want true (malformed plan list)")
	}

	if !provider.ListAttrChanged(goodList, badList, provider.MountsFromList) {
		t.Error("ListAttrChanged() = false, want true (malformed state list)")
	}
}

func TestListsDiffer(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tests := []struct {
		name string
		a    any
		b    any
		want bool
	}{
		{name: "nil vs nil", a: nil, b: nil, want: false},
		{name: "nil vs empty", a: nil, b: []domain.MountShape{}, want: false},
		{name: "entries vs nil", a: []domain.MountShape{newMountShape(listMountSrc)}, b: nil, want: true},
		{name: "equal entries",
			a:    []domain.MountShape{newMountShape(listMountSrc)},
			b:    []domain.MountShape{newMountShape(listMountSrc)},
			want: false},
		{name: "unequal entries",
			a:    []domain.MountShape{newMountShape(listMountSrc)},
			b:    []domain.MountShape{newMountShape(listMountForeign)},
			want: true},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			got := provider.ListsDiffer(testCase.a, testCase.b)
			if got != testCase.want {
				t.Errorf("ListsDiffer() = %v, want %v (%s)", got, testCase.want, testCase.name)
			}
		})
	}
}

func TestScalarEditChanged(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	var plan, state provider.InstanceModel

	if provider.ScalarEditChanged(&plan, &state) {
		t.Error("ScalarEditChanged() = true, want false (both zero)")
	}

	plan.CPUs = types.Int64Value(8)
	if !provider.ScalarEditChanged(&plan, &state) {
		t.Error("ScalarEditChanged() = false, want true (cpus)")
	}

	var plan2, state2 provider.InstanceModel

	plan2.Memory = types.StringValue(instanceMemoryFlag)
	if !provider.ScalarEditChanged(&plan2, &state2) {
		t.Error("ScalarEditChanged() = false, want true (memory)")
	}

	var plan3, state3 provider.InstanceModel

	plan3.Disk = types.StringValue("50GiB")
	if !provider.ScalarEditChanged(&plan3, &state3) {
		t.Error("ScalarEditChanged() = false, want true (disk)")
	}

	var plan4, state4 provider.InstanceModel

	plan4.VMType = types.StringValue(attrQemu)
	if !provider.ScalarEditChanged(&plan4, &state4) {
		t.Error("ScalarEditChanged() = false, want true (vm_type)")
	}

	var plan5, state5 provider.InstanceModel

	plan5.MountType = types.StringValue("reverse-sshfs")
	if !provider.ScalarEditChanged(&plan5, &state5) {
		t.Error("ScalarEditChanged() = false, want true (mount_type)")
	}
}

func TestEditNeeded(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	var plan, state provider.InstanceModel

	emptyCfg := new(domain.InstanceConfig)

	if provider.EditNeeded(&plan, &state, emptyCfg) {
		t.Error("EditNeeded() = true, want false (nothing changed)")
	}

	mountCfg := new(domain.InstanceConfig)
	mountCfg.Mounts = []domain.MountShape{newMountShape(listMountSrc)}

	if !provider.EditNeeded(&plan, &state, mountCfg) {
		t.Error("EditNeeded() = false, want true (list carried)")
	}

	var scalarPlan provider.InstanceModel

	scalarPlan.CPUs = types.Int64Value(8)

	if !provider.EditNeeded(&scalarPlan, &state, emptyCfg) {
		t.Error("EditNeeded() = false, want true (scalar changed)")
	}
}

func TestParseConfigView(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	if _, ok := provider.ParseConfigView(baseInstance()); ok {
		t.Error("ParseConfigView() ok = true, want false (absent config)")
	}

	if _, ok := provider.ParseConfigView(baseInstanceWithConfig("{not-json")); ok {
		t.Error("ParseConfigView() ok = true, want false (unparseable config)")
	}

	view, ok := provider.ParseConfigView(baseInstanceWithConfig(listLiveMountsTpl))
	if !ok {
		t.Fatal("ParseConfigView() ok = false, want true")
	}

	if len(view.Mounts) != 2 || view.Mounts[0].Location != listMountSrc {
		t.Errorf("ParseConfigView() mounts = %+v, want src then template", view.Mounts)
	}

	if view.Plain == nil || *view.Plain {
		t.Error("ParseConfigView() plain = true, want false")
	}
}

// ── edit config ──────────────────────────────────────────────────────────────

func TestEditConfigFromPlanListsCarried(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	var plan provider.InstanceModel

	plan.Mounts = mountsListValue(t, mountObject(t, listMountSrc))
	plan.PortForwards = portForwardsListValue(t, portForwardObject(t, 8080, listProtoTCP))
	plan.AdditionalDisks = disksListValue(t, diskObject(t, listDiskData))

	cfg, err := provider.EditConfigFromPlan(&plan)
	if err != nil {
		t.Fatalf("EditConfigFromPlan() error = %v", err)
	}

	if len(cfg.Mounts) != 1 || cfg.Mounts[0].Location != listMountSrc {
		t.Errorf("cfg.Mounts = %+v, want one src mount", cfg.Mounts)
	}

	if len(cfg.PortForwards) != 1 || cfg.PortForwards[0].GuestPort == nil ||
		*cfg.PortForwards[0].GuestPort != 8080 {
		t.Errorf("cfg.PortForwards = %+v, want guest port 8080", cfg.PortForwards)
	}

	if len(cfg.AdditionalDisks) != 1 || cfg.AdditionalDisks[0].Name != listDiskData {
		t.Errorf("cfg.AdditionalDisks = %+v, want one data disk", cfg.AdditionalDisks)
	}
}

func TestEditConfigFromPlanLists(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	t.Run("null lists carry nil", func(t *testing.T) {
		t.Parallel()

		var plan provider.InstanceModel

		plan.Mounts = types.ListNull(types.ObjectType{AttrTypes: mountType()})

		cfg, err := provider.EditConfigFromPlan(&plan)
		if err != nil {
			t.Fatalf("EditConfigFromPlan() error = %v", err)
		}

		if cfg.Mounts != nil || cfg.PortForwards != nil || cfg.AdditionalDisks != nil {
			t.Errorf("cfg lists = %+v/%+v/%+v, want all nil", cfg.Mounts, cfg.PortForwards, cfg.AdditionalDisks)
		}
	})

	t.Run("empty lists carry nil", func(t *testing.T) {
		t.Parallel()

		var plan provider.InstanceModel

		plan.Mounts = objectList(t, mountType())

		cfg, err := provider.EditConfigFromPlan(&plan)
		if err != nil {
			t.Fatalf("EditConfigFromPlan() error = %v", err)
		}

		if cfg.Mounts != nil {
			t.Errorf("cfg.Mounts = %+v, want nil ([] means no declared entries)", cfg.Mounts)
		}
	})
}

func TestEditConfigFromPlanMalformedLists(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	t.Run("malformed mounts error", func(t *testing.T) {
		t.Parallel()

		var plan provider.InstanceModel

		plan.Mounts = types.ListValueMust(types.StringType, []attr.Value{types.StringValue(listMountSrc)})

		_, err := provider.EditConfigFromPlan(&plan)
		if err == nil {
			t.Error("EditConfigFromPlan() error = nil, want error (malformed mounts)")
		}
	})

	t.Run("malformed port_forwards error", func(t *testing.T) {
		t.Parallel()

		var plan provider.InstanceModel

		plan.PortForwards = types.ListValueMust(types.StringType, []attr.Value{types.StringValue("8080")})

		_, err := provider.EditConfigFromPlan(&plan)
		if err == nil {
			t.Error("EditConfigFromPlan() error = nil, want error (malformed port_forwards)")
		}
	})

	t.Run("malformed additional_disks error", func(t *testing.T) {
		t.Parallel()

		var plan provider.InstanceModel

		plan.AdditionalDisks = types.ListValueMust(types.StringType, []attr.Value{types.StringValue(listDiskData)})

		_, err := provider.EditConfigFromPlan(&plan)
		if err == nil {
			t.Error("EditConfigFromPlan() error = nil, want error (malformed additional_disks)")
		}
	})

	t.Run("malformed networks error", func(t *testing.T) {
		t.Parallel()

		var plan provider.InstanceModel

		plan.Networks = types.ListValueMust(types.StringType, []attr.Value{types.StringValue(networkBridge)})

		_, err := provider.EditConfigFromPlan(&plan)
		if err == nil {
			t.Error("EditConfigFromPlan() error = nil, want error (malformed networks)")
		}
	})
}

// ── Update-driven applyEdit tests ────────────────────────────────────────────

func updateInstance(t *testing.T, cfgJSON string, planAttrs, stateAttrs map[string]any) *fakeInstanceService {
	t.Helper()

	svc := newFakeInstanceService()

	if cfgJSON != "" {
		svc.instances[instanceName] = baseInstanceWithConfig(cfgJSON)
	} else {
		svc.instances[instanceName] = baseInstance()
	}

	res := provider.New(nil, "0.1.0").Resources(context.Background())[0]()
	configureResource(t, res, newInstanceClient(svc))

	resp := updateResponse(t, res)
	res.Update(context.Background(), updateRequest(t, res, planAttrs, stateAttrs), resp)

	for _, diag := range resp.Diagnostics {
		t.Fatalf("Update() diagnostic: %s - %s", diag.Summary(), diag.Detail())
	}

	return svc
}

func TestInstanceUpdateMountsInPlace(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	svc := updateInstance(t, listLiveMountsTpl,
		instanceAttrs(map[string]any{
			attrMounts:  []any{map[string]any{imageAttrLocation: listMountSrc, attrWritable: true}},
			attrRunning: true,
		}),
		instanceAttrs(map[string]any{
			attrMounts:  []any{map[string]any{imageAttrLocation: listMountSrc}},
			attrRunning: true,
		}),
	)

	if svc.editCfg == nil {
		t.Fatal("EditInstance was not called")
	}

	mounts := svc.editCfg.Mounts
	if len(mounts) != 2 {
		t.Fatalf("edit mounts length = %d, want 2 (declared + preserved template)", len(mounts))
	}

	// Declared entries come first, then the preserved template mount.
	if mounts[0].Location != listMountSrc {
		t.Errorf("edit mounts[0] location = %q, want %q", mounts[0].Location, listMountSrc)
	}

	if mounts[0].Writable == nil || !*mounts[0].Writable {
		t.Error("edit mounts[0] writable = nil/false, want true")
	}

	if mounts[1].Location != listTemplateMountLoc {
		t.Errorf("edit mounts[1] location = %q, want %q (preserved template)", mounts[1].Location, listTemplateMountLoc)
	}

	requireCallOrder(t, svc.calls, "StopInstance", "EditInstance", "StartInstance")
}

func TestInstanceUpdateListNoOp(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	// The plan only makes explicit what Lima already defaulted: the merged
	// final list equals the live config, so nothing must be edited.
	svc := updateInstance(t, listLiveMountsTplWD,
		instanceAttrs(map[string]any{
			attrMounts: []any{map[string]any{imageAttrLocation: listMountSrc, attrWritable: true}},
		}),
		instanceAttrs(map[string]any{
			attrMounts: []any{map[string]any{imageAttrLocation: listMountSrc}},
		}),
	)

	if svc.editCfg != nil {
		t.Error("EditInstance should not be called for a no-op list edit")
	}

	for _, call := range []string{"StopInstance", "EditInstance", "StartInstance"} {
		if slices.Contains(svc.calls, call) {
			t.Errorf("call %q should not happen for a no-op list edit (calls: %v)", call, svc.calls)
		}
	}
}

func TestInstanceUpdatePlainModeDropsLists(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	// Plain mode: Lima nils mounts and port forwards there; emitting them
	// would churn, so both lists drop and nothing is edited.
	svc := updateInstance(t, listLivePlainMounts,
		instanceAttrs(map[string]any{
			attrMounts:       []any{map[string]any{imageAttrLocation: listMountSrc, attrWritable: true}},
			attrPortForwards: []any{map[string]any{attrGuestPort: 8080, attrProto: listProtoTCP}},
		}),
		instanceAttrs(map[string]any{
			attrMounts: []any{map[string]any{imageAttrLocation: listMountSrc}},
		}),
	)

	if svc.editCfg != nil {
		t.Error("EditInstance should not be called when plain mode drops all changed lists")
	}
}

func TestInstanceUpdatePlainModeEditsDisks(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	svc := updateInstance(t, `{"plain": true}`,
		instanceAttrs(map[string]any{
			attrAdditionalDisks: []any{map[string]any{attrName: listDiskData}},
		}),
		instanceAttrs(nil),
	)

	if svc.editCfg == nil {
		t.Fatal("EditInstance was not called")
	}

	if len(svc.editCfg.AdditionalDisks) != 1 || svc.editCfg.AdditionalDisks[0].Name != listDiskData {
		t.Errorf("edit additionalDisks = %+v, want one data disk", svc.editCfg.AdditionalDisks)
	}

	if svc.editCfg.Mounts != nil || svc.editCfg.PortForwards != nil {
		t.Error("edit mounts/portForwards should be nil when the plan declares none")
	}
}

func TestInstanceUpdateUnparseableConfig(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	// Unparseable live config: lists drop silently, the scalar change still
	// edits.
	svc := updateInstance(t, "{not-json",
		instanceAttrs(map[string]any{
			attrCPUs:   8,
			attrMounts: []any{map[string]any{imageAttrLocation: listMountSrc}},
		}),
		instanceAttrs(nil),
	)

	if svc.editCfg == nil {
		t.Fatal("EditInstance was not called")
	}

	if svc.editCfg.CPUs != 8 {
		t.Errorf("edit CPUs = %d, want 8", svc.editCfg.CPUs)
	}

	if svc.editCfg.Mounts != nil {
		t.Errorf("edit mounts = %+v, want nil (config unparseable)", svc.editCfg.Mounts)
	}
}

func TestInstanceUpdateMalformedListErrors(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	t.Run("mounts missing location", func(t *testing.T) {
		t.Parallel()

		svc := newFakeInstanceService()
		svc.instances[instanceName] = baseInstanceWithConfig(listLiveMountsTpl)

		res := provider.New(nil, "0.1.0").Resources(context.Background())[0]()
		configureResource(t, res, newInstanceClient(svc))

		resp := updateResponse(t, res)
		res.Update(context.Background(), updateRequest(t, res,
			instanceAttrs(map[string]any{attrMounts: []any{map[string]any{}}}),
			instanceAttrs(nil)), resp)

		if !resp.Diagnostics.HasError() {
			t.Fatal("Update() diagnostics = none, want error (malformed mounts list)")
		}
	})

	t.Run("additional disks missing name", func(t *testing.T) {
		t.Parallel()

		svc := newFakeInstanceService()
		svc.instances[instanceName] = baseInstance()

		res := provider.New(nil, "0.1.0").Resources(context.Background())[0]()
		configureResource(t, res, newInstanceClient(svc))

		resp := updateResponse(t, res)
		res.Update(context.Background(), updateRequest(t, res,
			instanceAttrs(map[string]any{attrAdditionalDisks: []any{map[string]any{}}}),
			instanceAttrs(nil)), resp)

		if !resp.Diagnostics.HasError() {
			t.Fatal("Update() diagnostics = none, want error (disk without name)")
		}
	})
}

func TestInstanceUpdateStopForEditError(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	svc := newFakeInstanceService()
	svc.instances[instanceName] = baseInstanceWithConfig(listLiveMountsTpl)
	svc.stopErr = errFakeOp

	res := provider.New(nil, "0.1.0").Resources(context.Background())[0]()
	configureResource(t, res, newInstanceClient(svc))

	resp := updateResponse(t, res)
	res.Update(context.Background(), updateRequest(t, res,
		instanceAttrs(map[string]any{
			attrMounts:  []any{map[string]any{imageAttrLocation: listMountSrc, attrWritable: true}},
			attrRunning: true,
		}),
		instanceAttrs(map[string]any{
			attrMounts: []any{map[string]any{imageAttrLocation: listMountSrc}},
		})), resp)

	if !resp.Diagnostics.HasError() {
		t.Fatal("Update() diagnostics = none, want error (stop failed)")
	}

	if svc.editCfg != nil {
		t.Error("EditInstance should not run when the stop fails")
	}
}

func TestEditListEntriesPlainMode(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	inst := baseInstanceWithConfig(`{"plain": true, "mounts": [], "portForwards": []}`)
	state := new(provider.InstanceModel)
	state.Mounts = types.ListNull(types.ObjectType{AttrTypes: mountType()})
	state.PortForwards = types.ListNull(types.ObjectType{AttrTypes: portForwardType()})

	cfg := new(domain.InstanceConfig)
	cfg.CPUs = 4
	cfg.Mounts = []domain.MountShape{newMountShape(listMountSrc)}
	cfg.PortForwards = []domain.PortForwardShape{portForwardShapeAt(8080)}
	cfg.AdditionalDisks = []domain.AdditionalDisk{newAdditionalDisk(listDiskData)}

	provider.EditListEntries(inst, state, cfg)

	if cfg.Mounts != nil {
		t.Errorf("cfg.Mounts = %+v, want nil (plain mode drops mounts)", cfg.Mounts)
	}

	if cfg.PortForwards != nil {
		t.Errorf("cfg.PortForwards = %+v, want nil (plain mode drops port forwards)", cfg.PortForwards)
	}

	if len(cfg.AdditionalDisks) != 1 || cfg.AdditionalDisks[0].Name != listDiskData {
		t.Errorf("cfg.AdditionalDisks = %+v, want disks carried (not affected by plain mode)", cfg.AdditionalDisks)
	}

	if cfg.CPUs != 4 {
		t.Errorf("cfg.CPUs = %d, want 4 (scalars untouched)", cfg.CPUs)
	}
}

func TestEditListEntriesUnparseableDropsAll(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	inst := baseInstanceWithConfig("{not-json")
	state := new(provider.InstanceModel)

	cfg := new(domain.InstanceConfig)
	cfg.Mounts = []domain.MountShape{newMountShape(listMountSrc)}
	cfg.PortForwards = []domain.PortForwardShape{portForwardShapeAt(8080)}
	cfg.AdditionalDisks = []domain.AdditionalDisk{newAdditionalDisk(listDiskData)}

	provider.EditListEntries(inst, state, cfg)

	if cfg.Mounts != nil || cfg.PortForwards != nil || cfg.AdditionalDisks != nil {
		t.Errorf("cfg lists = %+v/%+v/%+v, want all nil (unparseable config)",
			cfg.Mounts, cfg.PortForwards, cfg.AdditionalDisks)
	}
}

func TestEditListEntriesUnchangedListsDropped(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	// Both lists match the state exactly: the no-op guard drops them.
	inst := baseInstanceWithConfig(`{"plain": false, "mounts": [{"location": "` +
		listMountSrc + `"}], "additionalDisks": [{"name": "` + listDiskData + `"}]}`)

	state := new(provider.InstanceModel)
	state.Mounts = mountsListValue(t, mountObject(t, listMountSrc))
	state.AdditionalDisks = disksListValue(t, diskObject(t, listDiskData))

	cfg := new(domain.InstanceConfig)
	cfg.Mounts = []domain.MountShape{newMountShape(listMountSrc)}
	cfg.AdditionalDisks = []domain.AdditionalDisk{newAdditionalDisk(listDiskData)}

	provider.EditListEntries(inst, state, cfg)

	if cfg.Mounts != nil {
		t.Errorf("cfg.Mounts = %+v, want nil (unchanged list)", cfg.Mounts)
	}

	if cfg.AdditionalDisks != nil {
		t.Errorf("cfg.AdditionalDisks = %+v, want nil (unchanged list)", cfg.AdditionalDisks)
	}
}

func TestEditListEntriesMalformedStateKeepsDeclared(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	// A malformed state list preserves every live entry (previousOK=false);
	// the declared entry still ships, ahead of the preserved template one.
	inst := baseInstanceWithConfig(`{"plain": false, "mounts": [{"location": "~"}]}`)

	state := new(provider.InstanceModel)
	state.Mounts = types.ListValueMust(types.StringType, []attr.Value{types.StringValue(listMountSrc)})

	cfg := new(domain.InstanceConfig)
	cfg.Mounts = []domain.MountShape{newMountShape(listMountSrc)}

	provider.EditListEntries(inst, state, cfg)

	if len(cfg.Mounts) != 2 {
		t.Fatalf("cfg.Mounts = %+v, want declared + preserved live entry", cfg.Mounts)
	}

	if cfg.Mounts[0].Location != listMountSrc {
		t.Errorf("cfg.Mounts[0].Location = %q, want %q (declared first)", cfg.Mounts[0].Location, listMountSrc)
	}

	if cfg.Mounts[1].Location != listTemplateMountLoc {
		t.Errorf("cfg.Mounts[1].Location = %q, want %q (preserved template)", cfg.Mounts[1].Location, listTemplateMountLoc)
	}
}

func TestEditListEntriesPortForwardsPath(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	t.Run("declared plus preserved", func(t *testing.T) {
		t.Parallel()

		inst := baseInstanceWithConfig(`{"plain": false, "portForwards": [{"guestPort": 22, ` +
			`"proto": "tcp"}, {"guestPort": 80}]}`)

		state := new(provider.InstanceModel)
		state.PortForwards = types.ListNull(types.ObjectType{AttrTypes: portForwardType()})

		cfg := new(domain.InstanceConfig)
		cfg.PortForwards = []domain.PortForwardShape{portForwardShapeAtProto(8080, listProtoTCP)}

		provider.EditListEntries(inst, state, cfg)

		if len(cfg.PortForwards) != 3 {
			t.Fatalf("cfg.PortForwards = %+v, want declared + 2 preserved", cfg.PortForwards)
		}

		if cfg.PortForwards[0].GuestPort == nil || *cfg.PortForwards[0].GuestPort != 8080 {
			t.Errorf("cfg.PortForwards[0] = %+v, want declared first", cfg.PortForwards[0])
		}
	})

	t.Run("unchanged list dropped", func(t *testing.T) {
		t.Parallel()

		inst := baseInstanceWithConfig(`{"plain": false, "portForwards": [{"guestPort": 80}]}`)

		state := new(provider.InstanceModel)
		state.PortForwards = portForwardsListValue(t, portForwardObject(t, 80, ""))

		cfg := new(domain.InstanceConfig)
		cfg.PortForwards = []domain.PortForwardShape{portForwardShapeAt(80)}

		provider.EditListEntries(inst, state, cfg)

		if cfg.PortForwards != nil {
			t.Errorf("cfg.PortForwards = %+v, want nil (unchanged list)", cfg.PortForwards)
		}
	})
}

func TestEditListEntriesPortForwardsPlainDrops(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	inst := baseInstanceWithConfig(`{"plain": true}`)

	state := new(provider.InstanceModel)
	state.PortForwards = types.ListNull(types.ObjectType{AttrTypes: portForwardType()})

	cfg := new(domain.InstanceConfig)
	cfg.PortForwards = []domain.PortForwardShape{portForwardShapeAt(8080)}

	provider.EditListEntries(inst, state, cfg)

	if cfg.PortForwards != nil {
		t.Errorf("cfg.PortForwards = %+v, want nil (plain mode)", cfg.PortForwards)
	}
}

func TestEditListEntriesMalformedStatePortForwardsAndDisks(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	// Malformed state lists preserve every live entry (previousOK=false).
	inst := baseInstanceWithConfig(`{"plain": false, "portForwards": [{"guestPort": 80}],
		"additionalDisks": [{"name": "` + listDiskLogs + `"}]}`)

	state := new(provider.InstanceModel)
	state.PortForwards = types.ListValueMust(types.StringType, []attr.Value{types.StringValue("80")})
	state.AdditionalDisks = types.ListValueMust(types.StringType, []attr.Value{types.StringValue(listDiskLogs)})

	cfg := new(domain.InstanceConfig)
	cfg.PortForwards = []domain.PortForwardShape{portForwardShapeAt(8080)}
	cfg.AdditionalDisks = []domain.AdditionalDisk{newAdditionalDisk(listDiskData)}

	provider.EditListEntries(inst, state, cfg)

	if len(cfg.PortForwards) != 2 || cfg.PortForwards[0].GuestPort == nil ||
		*cfg.PortForwards[0].GuestPort != 8080 {
		t.Errorf("cfg.PortForwards = %+v, want declared 8080 first, then preserved 80", cfg.PortForwards)
	}

	if len(cfg.AdditionalDisks) != 2 || cfg.AdditionalDisks[0].Name != listDiskData ||
		cfg.AdditionalDisks[1].Name != listDiskLogs {
		t.Errorf("cfg.AdditionalDisks = %+v, want declared data first, then preserved logs",
			cfg.AdditionalDisks)
	}
}

func TestEditListEntriesAdoptedLiveEntryNoOp(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	// The plan adopts entries that already exist live (they were not in
	// state): the merged final list equals the live config, so the no-op
	// guards drop both lists and nothing is edited.
	inst := baseInstanceWithConfig(`{"plain": false, "portForwards": [{"guestPort": 80}],
		"additionalDisks": [{"name": "` + listDiskLogs + `"}]}`)

	state := new(provider.InstanceModel)

	cfg := new(domain.InstanceConfig)
	cfg.PortForwards = []domain.PortForwardShape{portForwardShapeAt(80)}
	cfg.AdditionalDisks = []domain.AdditionalDisk{newAdditionalDisk(listDiskLogs)}

	provider.EditListEntries(inst, state, cfg)

	if cfg.PortForwards != nil {
		t.Errorf("cfg.PortForwards = %+v, want nil (final ≡ live)", cfg.PortForwards)
	}

	if cfg.AdditionalDisks != nil {
		t.Errorf("cfg.AdditionalDisks = %+v, want nil (final ≡ live)", cfg.AdditionalDisks)
	}
}

func TestEditListEntriesNilListsUntouched(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	inst := baseInstanceWithConfig(`{"plain": false}`)
	state := new(provider.InstanceModel)

	cfg := new(domain.InstanceConfig)

	provider.EditListEntries(inst, state, cfg)

	if cfg.Mounts != nil || cfg.PortForwards != nil || cfg.AdditionalDisks != nil {
		t.Error("EditListEntries() should leave nil lists nil (nothing declared changed)")
	}
}

func TestInstanceUpdateOnlyDifferingListCarried(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	// Mounts already match the live config (no-op) while additional disks
	// differ: only the disks list is carried.
	svc := updateInstance(t, listLiveMixed,
		instanceAttrs(map[string]any{
			attrMounts:          []any{map[string]any{imageAttrLocation: listMountSrc, attrWritable: true}},
			attrAdditionalDisks: []any{map[string]any{attrName: listDiskData}},
		}),
		instanceAttrs(map[string]any{
			attrMounts: []any{map[string]any{imageAttrLocation: listMountSrc}},
		}),
	)

	if svc.editCfg == nil {
		t.Fatal("EditInstance was not called")
	}

	if svc.editCfg.Mounts != nil {
		t.Errorf("edit mounts = %+v, want nil (no-op guard)", svc.editCfg.Mounts)
	}

	if len(svc.editCfg.AdditionalDisks) != 1 || svc.editCfg.AdditionalDisks[0].Name != listDiskData {
		t.Errorf("edit additionalDisks = %+v, want one data disk", svc.editCfg.AdditionalDisks)
	}
}
