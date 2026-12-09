package provider_test

import (
	"context"
	"slices"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"

	"github.com/motim/terraform-provider-lima/internal/helpers"
	"github.com/motim/terraform-provider-lima/internal/provider"
)

// ── schema: the audit-2026-12-09 A4-1 attributes are editable in place ──────

// TestInstanceSchemaEditAttrsNoReplace asserts the attributes lima edit can
// change carry no replacement plan modifier: a change between two known values
// is applied in place, not by destroying and recreating the VM.
func TestInstanceSchemaEditAttrsNoReplace(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	p := provider.New(nil, "0.1.0")
	res := p.Resources(context.Background())[0]()

	var resp resource.SchemaResponse
	res.Schema(context.Background(), resource.SchemaRequest{}, &resp)

	// Scalars and lists/maps that ride the edit path with no plan modifier.
	for _, name := range []string{
		attrDNS, attrBlockDevices, attrParam, attrMountInotify, attrNestedVirtualization,
	} {
		attr, ok := resp.Schema.Attributes[name]
		if !ok {
			t.Fatalf("attr %q missing from schema", name)
		}

		modifiers := planModifiersOf(attr)
		if len(modifiers) != 0 {
			t.Errorf("attr %q has %d plan modifiers, want 0 (editable in place)", name, len(modifiers))
		}
	}

	// Nested objects/lists that became plain (editable) constructors.
	for _, name := range []string{attrVideo, attrVMOpts, attrSSH} {
		attr, ok := resp.Schema.Attributes[name].(schema.SingleNestedAttribute)
		if !ok {
			t.Fatalf("attr %q: expected SingleNestedAttribute, got %T", name, resp.Schema.Attributes[name])
		}

		if len(attr.PlanModifiers) != 0 {
			t.Errorf("attr %q has %d plan modifiers, want 0 (editable in place)", name, len(attr.PlanModifiers))
		}
	}

	networksAttr, ok := resp.Schema.Attributes[attrNetworks].(schema.ListNestedAttribute)
	if !ok {
		t.Fatalf("attr %q: expected ListNestedAttribute, got %T", attrNetworks, resp.Schema.Attributes[attrNetworks])
	}

	if len(networksAttr.PlanModifiers) != 0 {
		t.Errorf("attr %q has %d plan modifiers, want 0 (editable in place)", attrNetworks, len(networksAttr.PlanModifiers))
	}
}

// planModifiersOf reports the plan modifiers of any schema attribute type.
func planModifiersOf(attr schema.Attribute) []any {
	switch typed := attr.(type) {
	case schema.ListAttribute:
		out := make([]any, 0, len(typed.PlanModifiers))
		for _, m := range typed.PlanModifiers {
			out = append(out, m)
		}

		return out
	case schema.MapAttribute:
		out := make([]any, 0, len(typed.PlanModifiers))
		for _, m := range typed.PlanModifiers {
			out = append(out, m)
		}

		return out
	case schema.BoolAttribute:
		out := make([]any, 0, len(typed.PlanModifiers))
		for _, m := range typed.PlanModifiers {
			out = append(out, m)
		}

		return out
	default:
		return nil
	}
}

// ── Update-driven in-place edit tests (audit 2026-12-09 A4-1) ───────────────

// assertInPlaceEdit asserts the update edited in place: EditInstance ran, and
// the VM was never destroyed/recreated.
func assertInPlaceEdit(t *testing.T, svc *fakeInstanceService) {
	t.Helper()

	if svc.editCfg == nil {
		t.Fatal("EditInstance was not called")
	}

	for _, call := range []string{"DeleteInstance", "CreateInstance", "CloneInstance"} {
		if slices.Contains(svc.calls, call) {
			t.Errorf("call %q should not happen for an in-place edit (calls: %v)", call, svc.calls)
		}
	}
}

func TestInstanceDNSInPlaceEdit(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	svc := updateInstance(t, "",
		instanceAttrs(map[string]any{
			attrDNS:     []any{dnsPrimary, dnsSecondary},
			attrRunning: true,
		}),
		instanceAttrs(map[string]any{
			attrRunning: true,
		}),
	)

	assertInPlaceEdit(t, svc)

	if !slices.Equal(svc.editCfg.DNS, []string{dnsPrimary, dnsSecondary}) {
		t.Errorf("edit DNS = %v, want [%s %s]", svc.editCfg.DNS, dnsPrimary, dnsSecondary)
	}

	requireCallOrder(t, svc.calls, "StopInstance", "EditInstance", "StartInstance")
}

func TestInstanceDNSNullStopsManaging(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	// The plan drops dns (null): "stop managing" — nothing is edited.
	svc := updateInstance(t, "",
		instanceAttrs(nil),
		instanceAttrs(map[string]any{
			attrDNS: []any{dnsPrimary},
		}),
	)

	if svc.editCfg != nil {
		t.Error("EditInstance should not be called when dns goes null (stop managing)")
	}
}

func TestInstanceVideoInPlaceEdit(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	svc := updateInstance(t, "",
		instanceAttrs(map[string]any{
			attrVideo: map[string]any{
				attrDisplay: attrQemu,
				attrVnc:     map[string]any{attrDisplay: "0.0.0.0:51"},
			},
			attrRunning: true,
		}),
		instanceAttrs(map[string]any{attrRunning: true}),
	)

	assertInPlaceEdit(t, svc)

	video := svc.editCfg.Video
	if video == nil || video.Display == nil || *video.Display != attrQemu {
		t.Fatalf("edit video = %+v, want display %q", video, attrQemu)
	}

	if video.VNC == nil || video.VNC.Display == nil || *video.VNC.Display != "0.0.0.0:51" {
		t.Errorf("edit video.vnc = %+v, want display %q", video.VNC, "0.0.0.0:51")
	}

	requireCallOrder(t, svc.calls, "StopInstance", "EditInstance", "StartInstance")
}

func TestInstanceNetworksInPlaceEdit(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	svc := updateInstance(t, "",
		instanceAttrs(map[string]any{
			attrNetworks: []any{
				map[string]any{attrName: networkBridge, attrVZNAT: true, attrMACAddress: "52:54:00:12:34:56"},
				map[string]any{attrName: "nat"},
			},
			attrRunning: true,
		}),
		instanceAttrs(map[string]any{attrRunning: true}),
	)

	assertInPlaceEdit(t, svc)

	networks := svc.editCfg.Networks
	if len(networks) != 2 {
		t.Fatalf("edit networks length = %d, want 2", len(networks))
	}

	if networks[0].Lima != networkBridge || networks[0].VZNAT == nil || !*networks[0].VZNAT {
		t.Errorf("edit networks[0] = %+v, want lima=%s vzNAT=true", networks[0], networkBridge)
	}

	if networks[0].MACAddress != "52:54:00:12:34:56" {
		t.Errorf("edit networks[0] mac = %q, want %q", networks[0].MACAddress, "52:54:00:12:34:56")
	}

	if networks[1].Lima != "nat" {
		t.Errorf("edit networks[1] lima = %q, want %q", networks[1].Lima, "nat")
	}

	requireCallOrder(t, svc.calls, "StopInstance", "EditInstance", "StartInstance")
}

func TestInstanceVMOptsInPlaceEdit(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	svc := updateInstance(t, "",
		instanceAttrs(map[string]any{
			attrVMOpts: map[string]any{
				attrQemu: map[string]any{attrMinimumVersion: "8.2.0"},
				attrVZ: map[string]any{
					attrRosetta:         map[string]any{attrEnabled: true, attrBinFmt: false},
					attrDiskImageFormat: "raw",
				},
			},
			attrRunning: true,
		}),
		instanceAttrs(map[string]any{attrRunning: true}),
	)

	assertInPlaceEdit(t, svc)

	vmOpts := svc.editCfg.VMOpts
	if vmOpts == nil {
		t.Fatal("edit vmOpts = nil, want the declared block")
	}

	if vmOpts.QEMU == nil || vmOpts.QEMU.MinimumVersion == nil || *vmOpts.QEMU.MinimumVersion != "8.2.0" {
		t.Errorf("edit vmOpts.qemu = %+v, want minimumVersion %q", vmOpts.QEMU, "8.2.0")
	}

	assertVMOptsVZBlock(t, svc)

	requireCallOrder(t, svc.calls, "StopInstance", "EditInstance", "StartInstance")
}

// assertVMOptsVZBlock checks the vz sub-block of the edited vmOpts: the
// rosetta enabled/binfmt flags and the disk image format.
func assertVMOptsVZBlock(t *testing.T, svc *fakeInstanceService) {
	t.Helper()

	vmOpts := svc.editCfg.VMOpts
	if vmOpts == nil || vmOpts.VZ == nil || vmOpts.VZ.Rosetta == nil {
		t.Fatal("edit vmOpts.vz.rosetta = nil, want the declared block")
	}

	if vmOpts.VZ.Rosetta.Enabled == nil || !*vmOpts.VZ.Rosetta.Enabled {
		t.Error("edit vmOpts.vz.rosetta.enabled = nil/false, want true")
	}

	if vmOpts.VZ.Rosetta.BinFmt == nil || *vmOpts.VZ.Rosetta.BinFmt {
		t.Error("edit vmOpts.vz.rosetta.binfmt = nil/true, want false")
	}

	if vmOpts.VZ.DiskImageFormat == nil || *vmOpts.VZ.DiskImageFormat != "raw" {
		t.Errorf("edit vmOpts.vz.diskImageFormat = %+v, want %q", vmOpts.VZ.DiskImageFormat, "raw")
	}
}

func TestInstanceParamInPlaceEdit(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	svc := updateInstance(t, "",
		instanceAttrs(map[string]any{
			attrParam:   map[string]any{"edition": paramEditionValue},
			attrRunning: true,
		}),
		instanceAttrs(map[string]any{attrRunning: true}),
	)

	assertInPlaceEdit(t, svc)

	if svc.editCfg.Param["edition"] != paramEditionValue {
		t.Errorf("edit param = %v, want {edition: %s}", svc.editCfg.Param, paramEditionValue)
	}

	requireCallOrder(t, svc.calls, "StopInstance", "EditInstance", "StartInstance")
}

func TestInstanceSSHInPlaceEdit(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	svc := updateInstance(t, "",
		instanceAttrs(map[string]any{
			attrSSH: map[string]any{
				attrLocalPort:         2222,
				attrLoadDotSSHPubKeys: false,
				attrForwardAgent:      true,
			},
			attrRunning: true,
		}),
		instanceAttrs(map[string]any{attrRunning: true}),
	)

	assertInPlaceEdit(t, svc)

	ssh := svc.editCfg.SSH
	if ssh == nil {
		t.Fatal("edit ssh = nil, want the declared block")
	}

	if ssh.LocalPort == nil || *ssh.LocalPort != 2222 {
		t.Errorf("edit ssh.localPort = %+v, want 2222", ssh.LocalPort)
	}

	if ssh.LoadDotSSHPubKeys == nil || *ssh.LoadDotSSHPubKeys {
		t.Error("edit ssh.loadDotSSHPubKeys = nil/true, want false")
	}

	if ssh.ForwardAgent == nil || !*ssh.ForwardAgent {
		t.Error("edit ssh.forwardAgent = nil/false, want true")
	}

	requireCallOrder(t, svc.calls, "StopInstance", "EditInstance", "StartInstance")
}

func TestInstanceMountInotifyInPlaceEdit(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	svc := updateInstance(t, "",
		instanceAttrs(map[string]any{
			attrMountInotify: true,
			attrRunning:      true,
		}),
		instanceAttrs(map[string]any{attrRunning: true}),
	)

	assertInPlaceEdit(t, svc)

	if svc.editCfg.MountInotify == nil || !*svc.editCfg.MountInotify {
		t.Errorf("edit mountInotify = %+v, want true", svc.editCfg.MountInotify)
	}

	requireCallOrder(t, svc.calls, "StopInstance", "EditInstance", "StartInstance")
}

func TestInstanceNestedVirtualizationInPlaceEdit(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	svc := updateInstance(t, "",
		instanceAttrs(map[string]any{
			attrNestedVirtualization: true,
			attrRunning:              true,
		}),
		instanceAttrs(map[string]any{attrRunning: true}),
	)

	assertInPlaceEdit(t, svc)

	if svc.editCfg.NestedVirtualization == nil || !*svc.editCfg.NestedVirtualization {
		t.Errorf("edit nestedVirtualization = %+v, want true", svc.editCfg.NestedVirtualization)
	}

	requireCallOrder(t, svc.calls, "StopInstance", "EditInstance", "StartInstance")
}

func TestInstanceBlockDevicesInPlaceEdit(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	svc := updateInstance(t, "",
		instanceAttrs(map[string]any{
			attrBlockDevices: []any{blockDevicePath},
			attrRunning:      true,
		}),
		instanceAttrs(map[string]any{attrRunning: true}),
	)

	assertInPlaceEdit(t, svc)

	if !slices.Equal(svc.editCfg.BlockDevices, []string{blockDevicePath}) {
		t.Errorf("edit blockDevices = %v, want [%s]", svc.editCfg.BlockDevices, blockDevicePath)
	}

	requireCallOrder(t, svc.calls, "StopInstance", "EditInstance", "StartInstance")
}

// TestInstanceEditAttrsUnchangedNoEdit is the regression guard: when none of
// the in-place-editable attributes changes, no edit runs at all.
func TestInstanceEditAttrsUnchangedNoEdit(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	shared := map[string]any{
		attrDNS:                  []any{dnsPrimary},
		attrBlockDevices:         []any{blockDevicePath},
		attrParam:                map[string]any{"edition": paramEditionValue},
		attrMountInotify:         true,
		attrNestedVirtualization: true,
		attrVideo:                map[string]any{attrDisplay: attrQemu},
		attrSSH:                  map[string]any{attrLocalPort: 2222},
		attrNetworks:             []any{map[string]any{attrName: networkBridge}},
		attrRunning:              true,
	}

	svc := updateInstance(t, "",
		instanceAttrs(shared),
		instanceAttrs(shared),
	)

	if svc.editCfg != nil {
		t.Error("EditInstance should not be called when no editable attribute changed")
	}
}
