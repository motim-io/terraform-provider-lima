package provider_test

import (
	"context"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/motim/terraform-provider-lima/internal/helpers"
	"github.com/motim/terraform-provider-lima/internal/provider"
)

// Live Lima config JSON fixtures for reconciliation tests: realistic
// DEFAULTED configs (writable filled, mountPoint = location, template "~"
// entry), the shape `limactl list --json` reports.
const (
	recTplMount = `{"location": "~", "mountPoint": "/Users/tester"}`

	recLiveMountDefaulted = `{"plain": false, "mounts": [{"location": "` + listMountSrc +
		`", "mountPoint": "` + listMountSrc + `", "writable": false}]}`

	recLiveMountTpl = `{"plain": false, "mounts": [{"location": "` + listMountSrc +
		`", "mountPoint": "` + listMountSrc + `", "writable": false}, ` + recTplMount + `]}`

	recLiveMountSSHFS = `{"plain": false, "mounts": [{"location": "` + listMountSrc +
		`", "sshfs": {"cache": false}}]}`
	recLiveMountSSHFSBare = `{"plain": false, "mounts": [{"location": "` + listMountSrc + `"}]}`
	recLiveMountBlocks    = `{"plain": false, "mounts": [{"location": "` + listMountSrc +
		`", "9p": {"securityModel": "` + recSecModelPassthrough + `"}, "virtiofs": {"queueSize": 256}}]}`
	recTplMountLocation = "/Users/tester/{{ .Home }}/src"
	recLivePFDrift      = `{"plain": false, "portForwards": [{"guestPort": 8080, "hostPort": 9090, ` +
		`"proto": "` + listProtoUDP + `", "reverse": false}]}`
	recLivePFDefaults = `{"plain": false, "portForwards": [{"guestPort": 8080, "hostPort": 9090, ` +
		`"proto": "` + listProtoUDP + `", "guestIP": "127.0.0.1"}]}`
	recLivePFSocket  = `{"plain": false, "portForwards": [{"guestSocket": "/tmp/other.sock"}]}`
	recLiveDiskDrift = `{"plain": false, "additionalDisks": [{"name": "` + listDiskData +
		`", "fsType": "` + diskFS + `", "mountPoint": "/mnt/data", "format": true}]}`
	recLiveDiskArgs = `{"plain": false, "additionalDisks": [{"name": "` + listDiskData +
		`", "fsType": "` + diskFS + `", "fsArgs": ["` + listFSArgs + `"], "format": false}]}`
	recLiveDiskKept = `{"plain": false, "additionalDisks": [{"name": "` + listDiskData + `"}]}`

	recLiveDiskOtherArgs = `{"plain": false, "additionalDisks": [{"name": "` + listDiskData +
		`", "fsArgs": ["` + recLiveOtherArgValue + `"]}]}`
	recLiveOtherArgValue = "-o dio=ext4"
	recLivePlainDisks    = `{"plain": true, "additionalDisks": [{"name": "` + listDiskData +
		`", "fsType": "` + diskFS + `"}]}`
	recSecModelNone        = "none"
	recSecModelPassthrough = "passthrough"
)

// ── builders ─────────────────────────────────────────────────────────────────

func recMountElem() types.ObjectType {
	return types.ObjectType{AttrTypes: mountType()}
}

func recPortForwardElem() types.ObjectType {
	return types.ObjectType{AttrTypes: portForwardType()}
}

func recDiskElem() types.ObjectType {
	return types.ObjectType{AttrTypes: additionalDiskType()}
}

func recSrcMountWritable(t *testing.T) types.List {
	t.Helper()

	return types.ListValueMust(recMountElem(), []attr.Value{
		obj(t, mountType(), map[string]attr.Value{
			imageAttrLocation: types.StringValue(listMountSrc),
			attrWritable:      types.BoolValue(true),
		}),
	})
}

// ── status gating ────────────────────────────────────────────────────────────

func TestReconcilableStatus(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	if !provider.ReconcilableStatus(instanceStatus) {
		t.Error("ReconcilableStatus(Running) = false, want true")
	}

	if !provider.ReconcilableStatus(instanceStatusStopped) {
		t.Error("ReconcilableStatus(Stopped) = false, want true")
	}

	if provider.ReconcilableStatus("Broken") {
		t.Error("ReconcilableStatus(Broken) = true, want false")
	}

	if provider.ReconcilableStatus("Provisioning") {
		t.Error("ReconcilableStatus(Provisioning) = true, want false")
	}
}

// ── mounts ───────────────────────────────────────────────────────────────────

func TestReconcileMountsNoDrift(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	original := types.ListValueMust(recMountElem(), []attr.Value{
		obj(t, mountType(), map[string]attr.Value{
			imageAttrLocation: types.StringValue(listMountSrc),
		}),
	})

	model := new(provider.InstanceModel)
	model.Mounts = original

	// Live carries the declared entry (defaulted writable) plus the base
	// template's "~": state must stay byte-equivalent, "~" never added, and
	// the declared-null writable stays null despite the live default.
	inst := baseInstanceWithConfig(recLiveMountTpl)

	provider.ReconcileInstanceLists(context.Background(), model, inst)

	if !model.Mounts.Equal(original) {
		t.Errorf("state mounts = %v, want byte-equivalent original %v", model.Mounts, original)
	}

	mounts, err := provider.MountsFromList(model.Mounts)
	if err != nil {
		t.Fatalf("MountsFromList() error = %v", err)
	}

	if len(mounts) != 1 {
		t.Fatalf("mounts length = %d, want 1 (template entry never added)", len(mounts))
	}

	if mounts[0].Writable != nil {
		t.Errorf("writable = %v, want nil (declared null stays null)", *mounts[0].Writable)
	}
}

func TestReconcileMountsWritableDrift(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	model := new(provider.InstanceModel)
	model.Mounts = recSrcMountWritable(t)

	provider.ReconcileInstanceLists(context.Background(), model, baseInstanceWithConfig(recLiveMountDefaulted))

	mounts, err := provider.MountsFromList(model.Mounts)
	if err != nil {
		t.Fatalf("MountsFromList() error = %v", err)
	}

	if len(mounts) != 1 || mounts[0].Writable == nil || *mounts[0].Writable {
		t.Errorf("mounts = %+v, want writable false (live value)", mounts)
	}
}

func TestReconcileMountsMountPointDrift(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	model := new(provider.InstanceModel)
	model.Mounts = types.ListValueMust(recMountElem(), []attr.Value{
		obj(t, mountType(), map[string]attr.Value{
			imageAttrLocation: types.StringValue(listMountSrc),
			attrMountPoint:    types.StringValue(listMountForeign),
		}),
	})

	provider.ReconcileInstanceLists(context.Background(), model, baseInstanceWithConfig(recLiveMountDefaulted))

	mounts, err := provider.MountsFromList(model.Mounts)
	if err != nil {
		t.Fatalf("MountsFromList() error = %v", err)
	}

	if len(mounts) != 1 || mounts[0].MountPoint == nil || *mounts[0].MountPoint != listMountSrc {
		t.Errorf("mount point = %v, want %q (live value)", mounts[0].MountPoint, listMountSrc)
	}
}

func TestReconcileMountsDropRemoved(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	model := new(provider.InstanceModel)
	model.Mounts = types.ListValueMust(recMountElem(), []attr.Value{
		obj(t, mountType(), map[string]attr.Value{
			imageAttrLocation: types.StringValue(listMountSrc),
		}),
		obj(t, mountType(), map[string]attr.Value{
			imageAttrLocation: types.StringValue(listMountForeign),
		}),
	})

	// Only the src entry survives live: the foreign entry was removed
	// externally and must drop from state.
	inst := baseInstanceWithConfig(recLiveMountDefaulted)

	provider.ReconcileInstanceLists(context.Background(), model, inst)

	mounts, err := provider.MountsFromList(model.Mounts)
	if err != nil {
		t.Fatalf("MountsFromList() error = %v", err)
	}

	if len(mounts) != 1 || mounts[0].Location != listMountSrc {
		t.Errorf("mounts = %+v, want only the src entry", mounts)
	}
}

func TestReconcileMountsSkipsUnsettledStatus(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	model := new(provider.InstanceModel)
	model.Mounts = recSrcMountWritable(t)

	original := model.Mounts

	inst := baseInstanceWithConfig(recLiveMountDefaulted)
	inst.Status = "Broken"

	provider.ReconcileInstanceLists(context.Background(), model, inst)

	if !model.Mounts.Equal(original) {
		t.Error("mounts changed despite unsettled status")
	}
}

func TestReconcileMountsSkipsEmptyLists(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	nullModel := new(provider.InstanceModel)
	nullModel.Mounts = types.ListNull(recMountElem())

	emptyModel := new(provider.InstanceModel)
	emptyModel.Mounts = types.ListValueMust(recMountElem(), []attr.Value{})

	inst := baseInstanceWithConfig(recLiveMountDefaulted)

	provider.ReconcileInstanceLists(context.Background(), nullModel, inst)
	provider.ReconcileInstanceLists(context.Background(), emptyModel, inst)

	if !nullModel.Mounts.IsNull() {
		t.Error("null mounts list changed")
	}

	if len(emptyModel.Mounts.Elements()) != 0 {
		t.Error("empty mounts list changed")
	}
}

func TestReconcileMountsSkipsBadInputs(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	model := new(provider.InstanceModel)
	model.Mounts = recSrcMountWritable(t)

	original := model.Mounts

	broken := baseInstanceWithConfig("{not-json")
	provider.ReconcileInstanceLists(context.Background(), model, broken)

	if !model.Mounts.Equal(original) {
		t.Error("mounts changed despite unparseable config")
	}

	malformed := new(provider.InstanceModel)
	malformed.Mounts = types.ListValueMust(types.StringType, []attr.Value{
		types.StringValue(listMountSrc),
	})

	provider.ReconcileInstanceLists(context.Background(), malformed,
		baseInstanceWithConfig(recLiveMountDefaulted))

	if len(malformed.Mounts.Elements()) != 1 {
		t.Error("malformed state list should be kept untouched")
	}
}

func TestReconcileMountsTemplateExprSkipped(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	// A declared location with a Go template expression: Lima executes it, so
	// comparison is unreliable — the entry is neither dropped nor updated.
	model := new(provider.InstanceModel)
	model.Mounts = types.ListValueMust(recMountElem(), []attr.Value{
		obj(t, mountType(), map[string]attr.Value{
			imageAttrLocation: types.StringValue(recTplMountLocation),
			attrWritable:      types.BoolValue(true),
		}),
	})

	provider.ReconcileInstanceLists(context.Background(), model, baseInstanceWithConfig(recLiveMountDefaulted))

	mounts, err := provider.MountsFromList(model.Mounts)
	if err != nil {
		t.Fatalf("MountsFromList() error = %v", err)
	}

	if len(mounts) != 1 || mounts[0].Location != recTplMountLocation {
		t.Errorf("mounts = %+v, want the template-expression entry kept", mounts)
	}

	if mounts[0].Writable == nil || !*mounts[0].Writable {
		t.Errorf("writable = %v, want true (untouched)", mounts[0].Writable)
	}
}

func TestReconcileMountSSHFSDrift(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	sshfsTypes := objectAttrTypes(t, mountType(), attrSshfs)

	model := new(provider.InstanceModel)
	model.Mounts = types.ListValueMust(recMountElem(), []attr.Value{
		obj(t, mountType(), map[string]attr.Value{
			imageAttrLocation: types.StringValue(listMountSrc),
			attrSshfs: obj(t, sshfsTypes, map[string]attr.Value{
				attrCache: types.BoolValue(true),
			}),
		}),
	})

	provider.ReconcileInstanceLists(context.Background(), model, baseInstanceWithConfig(recLiveMountSSHFS))

	mounts, err := provider.MountsFromList(model.Mounts)
	if err != nil {
		t.Fatalf("MountsFromList() error = %v", err)
	}

	if len(mounts) != 1 || mounts[0].SSHFS == nil || mounts[0].SSHFS.Cache == nil ||
		*mounts[0].SSHFS.Cache {
		t.Errorf("sshfs cache = %v, want false (live value)", mounts[0].SSHFS)
	}
}

func TestReconcileMountSSHFSNilLiveBlock(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	sshfsTypes := objectAttrTypes(t, mountType(), attrSshfs)

	model := new(provider.InstanceModel)
	model.Mounts = types.ListValueMust(recMountElem(), []attr.Value{
		obj(t, mountType(), map[string]attr.Value{
			imageAttrLocation: types.StringValue(listMountSrc),
			attrSshfs: obj(t, sshfsTypes, map[string]attr.Value{
				attrCache: types.BoolValue(true),
			}),
		}),
	})

	// Live carries no sshfs block: the declared block must survive.
	provider.ReconcileInstanceLists(context.Background(), model, baseInstanceWithConfig(recLiveMountSSHFSBare))

	mounts, err := provider.MountsFromList(model.Mounts)
	if err != nil {
		t.Fatalf("MountsFromList() error = %v", err)
	}

	if len(mounts) != 1 || mounts[0].SSHFS == nil || mounts[0].SSHFS.Cache == nil ||
		!*mounts[0].SSHFS.Cache {
		t.Error("declared sshfs block against nil live block must keep the declared block")
	}
}

func TestReconcileMountNinePAndVirtiofsDrift(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	ninePTypes := objectAttrTypes(t, mountType(), attrNineP)
	virtiofsTypes := objectAttrTypes(t, mountType(), attrVirtiofs)

	model := new(provider.InstanceModel)
	model.Mounts = types.ListValueMust(recMountElem(), []attr.Value{
		obj(t, mountType(), map[string]attr.Value{
			imageAttrLocation: types.StringValue(listMountSrc),
			attrNineP: obj(t, ninePTypes, map[string]attr.Value{
				attrSecurityModel: types.StringValue(recSecModelNone),
			}),
			attrVirtiofs: obj(t, virtiofsTypes, map[string]attr.Value{}),
		}),
	})

	provider.ReconcileInstanceLists(context.Background(), model, baseInstanceWithConfig(recLiveMountBlocks))

	mounts, err := provider.MountsFromList(model.Mounts)
	if err != nil {
		t.Fatalf("MountsFromList() error = %v", err)
	}

	if len(mounts) != 1 {
		t.Fatalf("mounts length = %d, want 1", len(mounts))
	}

	if mounts[0].NineP == nil || mounts[0].NineP.SecurityModel == nil ||
		*mounts[0].NineP.SecurityModel != recSecModelPassthrough {
		t.Errorf("9p security model = %v, want passthrough (live value)", mounts[0].NineP)
	}

	if mounts[0].Virtiofs == nil || mounts[0].Virtiofs.QueueSize != nil {
		t.Errorf("virtiofs queue size = %v, want nil (declared null stays null)",
			mounts[0].Virtiofs)
	}
}

// ── port forwards ────────────────────────────────────────────────────────────

func TestReconcilePortForwardDriftUpdatesFields(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	model := new(provider.InstanceModel)
	model.PortForwards = types.ListValueMust(recPortForwardElem(), []attr.Value{
		obj(t, portForwardType(), map[string]attr.Value{
			attrGuestPort:      types.Int64Value(8080),
			attrHostPort:       types.Int64Value(8080),
			attrProto:          types.StringValue(listProtoTCP),
			attrReverse:        types.BoolValue(true),
			attrGuestPortRange: intList(8000, 8001),
		}),
	})

	provider.ReconcileInstanceLists(context.Background(), model, baseInstanceWithConfig(recLivePFDrift))

	forwards, err := provider.PortForwardsFromList(model.PortForwards)
	if err != nil {
		t.Fatalf("PortForwardsFromList() error = %v", err)
	}

	if len(forwards) != 1 {
		t.Fatalf("forwards length = %d, want 1", len(forwards))
	}

	forward := forwards[0]

	if forward.HostPort == nil || *forward.HostPort != 9090 {
		t.Errorf("host port = %v, want 9090 (live value)", forward.HostPort)
	}

	if forward.Proto != listProtoUDP {
		t.Errorf("proto = %q, want %q (live value)", forward.Proto, listProtoUDP)
	}

	if forward.Reverse {
		t.Error("reverse = true, want false (live value)")
	}

	if forward.GuestPort == nil || *forward.GuestPort != 8080 {
		t.Errorf("guest port = %v, want 8080 (identity, unchanged)", forward.GuestPort)
	}
}

func TestReconcilePortForwardNullsStayNull(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	model := new(provider.InstanceModel)
	model.PortForwards = types.ListValueMust(recPortForwardElem(), []attr.Value{
		obj(t, portForwardType(), map[string]attr.Value{
			attrGuestPort: types.Int64Value(8080),
			attrHostPort:  types.Int64Value(8080),
		}),
	})

	// Live defaults proto and guest IP: the rebuilt entry must keep them
	// null because the user never declared them.
	provider.ReconcileInstanceLists(context.Background(), model, baseInstanceWithConfig(recLivePFDefaults))

	forwards, err := provider.PortForwardsFromList(model.PortForwards)
	if err != nil {
		t.Fatalf("PortForwardsFromList() error = %v", err)
	}

	if len(forwards) != 1 {
		t.Fatalf("forwards length = %d, want 1", len(forwards))
	}

	forward := forwards[0]

	if forward.Proto != "" {
		t.Errorf("proto = %q, want empty (declared null stays null)", forward.Proto)
	}

	if forward.GuestIP != "" {
		t.Errorf("guest IP = %q, want empty (declared null stays null)", forward.GuestIP)
	}

	if forward.HostPort == nil || *forward.HostPort != 9090 {
		t.Errorf("host port = %v, want 9090 (live value)", forward.HostPort)
	}
}

func TestReconcilePortForwardsSocketDrop(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	// Socket identity changed externally: the declared forward no longer
	// matches any live entry and drops from state.
	model := new(provider.InstanceModel)
	model.PortForwards = types.ListValueMust(recPortForwardElem(), []attr.Value{
		obj(t, portForwardType(), map[string]attr.Value{
			attrGuestSocket: types.StringValue(listGuestSocket),
			attrHostPort:    types.Int64Value(8080),
		}),
	})

	provider.ReconcileInstanceLists(context.Background(), model, baseInstanceWithConfig(recLivePFSocket))

	forwards, err := provider.PortForwardsFromList(model.PortForwards)
	if err != nil {
		t.Fatalf("PortForwardsFromList() error = %v", err)
	}

	if len(forwards) != 0 {
		t.Errorf("forwards = %+v, want empty (socket identity vanished)", forwards)
	}
}

// ── additional disks ─────────────────────────────────────────────────────────

func TestReconcileDiskFSTypeDrift(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	model := new(provider.InstanceModel)
	model.AdditionalDisks = types.ListValueMust(recDiskElem(), []attr.Value{
		obj(t, additionalDiskType(), map[string]attr.Value{
			attrName:   types.StringValue(listDiskData),
			attrFsType: types.StringValue(fsTypeXFS),
		}),
	})

	provider.ReconcileInstanceLists(context.Background(), model, baseInstanceWithConfig(recLiveDiskDrift))

	disks, err := provider.AdditionalDisksFromList(model.AdditionalDisks)
	if err != nil {
		t.Fatalf("AdditionalDisksFromList() error = %v", err)
	}

	if len(disks) != 1 {
		t.Fatalf("disks length = %d, want 1", len(disks))
	}

	if disks[0].FSType == nil || *disks[0].FSType != diskFS {
		t.Errorf("fs type = %v, want %s (live value)", disks[0].FSType, diskFS)
	}

	if disks[0].MountPoint != nil || disks[0].Format != nil {
		t.Error("declared-null mount point/format must stay null despite live values")
	}
}

func TestReconcileDiskDeclaredFieldDrift(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	model := new(provider.InstanceModel)
	model.AdditionalDisks = types.ListValueMust(recDiskElem(), []attr.Value{
		obj(t, additionalDiskType(), map[string]attr.Value{
			attrName:   types.StringValue(listDiskData),
			attrFsType: types.StringValue(fsTypeXFS),
			attrFSArgs: strList(listFSArgs),
			attrFormat: types.BoolValue(true),
		}),
	})

	provider.ReconcileInstanceLists(context.Background(), model, baseInstanceWithConfig(recLiveDiskArgs))

	disks, err := provider.AdditionalDisksFromList(model.AdditionalDisks)
	if err != nil {
		t.Fatalf("AdditionalDisksFromList() error = %v", err)
	}

	if len(disks) != 1 {
		t.Fatalf("disks length = %d, want 1", len(disks))
	}

	disk := disks[0]

	if disk.FSType == nil || *disk.FSType != diskFS {
		t.Errorf("fs type = %v, want %s (live value)", disk.FSType, diskFS)
	}

	if len(disk.FSArgs) != 1 || disk.FSArgs[0] != listFSArgs {
		t.Errorf("fs args = %v, want [%q] (unchanged)", disk.FSArgs, listFSArgs)
	}

	if disk.Format == nil || *disk.Format {
		t.Error("format = true, want false (live value)")
	}
}

func TestReconcileDiskFSArgsDrift(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	model := new(provider.InstanceModel)
	model.AdditionalDisks = types.ListValueMust(recDiskElem(), []attr.Value{
		obj(t, additionalDiskType(), map[string]attr.Value{
			attrName:   types.StringValue(listDiskData),
			attrFsType: types.StringValue(fsTypeXFS),
			attrFSArgs: strList(listFSArgs),
		}),
	})

	// Live carries different fs args for the same disk: the declared slice
	// drifts and must be updated from live.
	provider.ReconcileInstanceLists(context.Background(), model, baseInstanceWithConfig(recLiveDiskOtherArgs))

	disks, err := provider.AdditionalDisksFromList(model.AdditionalDisks)
	if err != nil {
		t.Fatalf("AdditionalDisksFromList() error = %v", err)
	}

	if len(disks) != 1 || len(disks[0].FSArgs) != 1 || disks[0].FSArgs[0] != recLiveOtherArgValue {
		t.Errorf("fs args = %+v, want [%s] (live value)", disks, recLiveOtherArgValue)
	}
}

func TestReconcileDiskRemovedDrops(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	model := new(provider.InstanceModel)
	model.AdditionalDisks = types.ListValueMust(recDiskElem(), []attr.Value{
		obj(t, additionalDiskType(), map[string]attr.Value{
			attrName: types.StringValue(listDiskData),
		}),
		obj(t, additionalDiskType(), map[string]attr.Value{
			attrName: types.StringValue(listDiskLogs),
		}),
	})

	provider.ReconcileInstanceLists(context.Background(), model, baseInstanceWithConfig(recLiveDiskKept))

	disks, err := provider.AdditionalDisksFromList(model.AdditionalDisks)
	if err != nil {
		t.Fatalf("AdditionalDisksFromList() error = %v", err)
	}

	if len(disks) != 1 || disks[0].Name != listDiskData {
		t.Errorf("disks = %+v, want only the kept disk", disks)
	}
}

// ── plain mode ───────────────────────────────────────────────────────────────

func TestReconcilePlainModeSkipsMountsAndForwards(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	model := new(provider.InstanceModel)
	model.Mounts = recSrcMountWritable(t)
	model.PortForwards = types.ListValueMust(recPortForwardElem(), []attr.Value{
		obj(t, portForwardType(), map[string]attr.Value{
			attrGuestPort: types.Int64Value(8080),
			attrHostPort:  types.Int64Value(8080),
		}),
	})

	provider.ReconcileInstanceLists(context.Background(), model, baseInstanceWithConfig(recLivePlainDisks))

	mounts, err := provider.MountsFromList(model.Mounts)
	if err != nil {
		t.Fatalf("MountsFromList() error = %v", err)
	}

	if len(mounts) != 1 || mounts[0].Writable == nil || !*mounts[0].Writable {
		t.Error("plain mode must skip mounts reconciliation")
	}

	forwards, err := provider.PortForwardsFromList(model.PortForwards)
	if err != nil {
		t.Fatalf("PortForwardsFromList() error = %v", err)
	}

	if len(forwards) != 1 || forwards[0].HostPort == nil || *forwards[0].HostPort != 8080 {
		t.Error("plain mode must skip port forwards reconciliation")
	}
}

func TestReconcilePlainModeReconcilesDisks(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	model := new(provider.InstanceModel)
	model.AdditionalDisks = types.ListValueMust(recDiskElem(), []attr.Value{
		obj(t, additionalDiskType(), map[string]attr.Value{
			attrName:   types.StringValue(listDiskData),
			attrFsType: types.StringValue(fsTypeXFS),
		}),
	})

	provider.ReconcileInstanceLists(context.Background(), model, baseInstanceWithConfig(recLivePlainDisks))

	disks, err := provider.AdditionalDisksFromList(model.AdditionalDisks)
	if err != nil {
		t.Fatalf("AdditionalDisksFromList() error = %v", err)
	}

	if len(disks) != 1 || disks[0].FSType == nil || *disks[0].FSType != diskFS {
		t.Errorf("disks = %+v, want fs type %s (disks reconcile in plain mode)", disks, diskFS)
	}
}

// ── end-to-end through Read ──────────────────────────────────────────────────

func TestInstanceReadReconcilesDrift(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	svc := newFakeInstanceService()
	svc.instances[instanceName] = baseInstanceWithConfig(recLiveMountDefaulted)

	res := provider.New(nil, "0.1.0").Resources(context.Background())[0]()
	configureResource(t, res, newInstanceClient(svc))

	attrs := instanceAttrs(map[string]any{
		attrMounts: []any{map[string]any{
			imageAttrLocation: listMountSrc,
			attrWritable:      true,
		}},
	})

	resp := readResponse(t, res, attrs)
	res.Read(context.Background(), readRequest(t, res, attrs), resp)

	for _, diag := range resp.Diagnostics {
		t.Fatalf("Read() diagnostic: %s - %s", diag.Summary(), diag.Detail())
	}

	var model provider.InstanceModel
	if diags := resp.State.Get(context.Background(), &model); diags.HasError() {
		t.Fatalf("state Get diagnostics: %v", diags)
	}

	mounts, err := provider.MountsFromList(model.Mounts)
	if err != nil {
		t.Fatalf("MountsFromList() error = %v", err)
	}

	if len(mounts) != 1 || mounts[0].Writable == nil || *mounts[0].Writable {
		t.Errorf("state mounts = %+v, want writable false (live drifted)", mounts)
	}
}
