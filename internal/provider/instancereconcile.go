package provider

import (
	"context"
	"slices"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/motim/terraform-provider-lima/internal/domain"
)

// Read reconciliation flows out-of-Terraform changes into state so the next
// plan shows ordinary diffs. Read MUST NOT fail on reconciliation problems:
// every failure mode skips silently and keeps the previous state list.

// listReconciler bundles the per-list callbacks reconcileModelList needs:
// the shared comparison matcher (identity keys and field comparator — the
// same ones the edit no-op guard uses), the live entries to reconcile
// against, the state-list unpacker and the object rebuild.
type listReconciler[E, V any] struct {
	listMatcher[E, V]

	live    []V
	unpack  func(types.List) ([]E, error)
	rebuild func(E, types.Object) (types.Object, bool)
}

// reconcileInstanceLists updates the model's mounts, port_forwards and
// additional_disks state from the live instance config. Only DECLARED entries
// are reconciled: entries Lima's templates contributed (e.g. the base "~"
// mount) are neither added to state nor removed from it. Skips silently when
// the instance status is not a settled one, the live config is absent or
// unparseable, a state list is null/empty, or a list cannot be rebuilt.
func reconcileInstanceLists(ctx context.Context, model *InstanceModel, inst domain.Instance) {
	if !reconcilableStatus(inst.Status) {
		return
	}

	view, ok := parseConfigView(inst)
	if !ok {
		return
	}

	plain := view.Plain != nil && *view.Plain

	reconcileModelList(ctx, &model.Mounts, plain, listReconciler[domain.MountShape, domain.MountView]{
		listMatcher: newMountMatcher(),
		live:        view.Mounts,
		unpack:      MountsFromList,
		rebuild: func(mount domain.MountShape, _ types.Object) (types.Object, bool) {
			return mountShapeToObject(mount)
		},
	})

	reconcileModelList(ctx, &model.PortForwards, plain, listReconciler[domain.PortForwardShape, domain.PortForwardView]{
		listMatcher: newPortForwardMatcher(),
		live:        view.PortForwards,
		unpack:      PortForwardsFromList,
		rebuild:     portForwardShapeToObject,
	})

	// Additional disks are not affected by plain mode: Lima keeps them there.
	reconcileModelList(ctx, &model.AdditionalDisks, false, listReconciler[domain.AdditionalDisk, domain.AdditionalDisk]{
		listMatcher: newDiskMatcher(),
		live:        view.AdditionalDisks,
		unpack:      AdditionalDisksFromList,
		rebuild: func(disk domain.AdditionalDisk, _ types.Object) (types.Object, bool) {
			return additionalDiskShapeToObject(disk)
		},
	})
}

// reconcilableStatus reports whether Lima reports a settled status: drift
// reconciliation only makes sense against a config that is not mid-transition.
func reconcilableStatus(status string) bool {
	normalized := normalizeStatus(status)

	return normalized == normalizedRunning || normalized == normalizedStopped
}

// reconcileModelList reconciles one declared list of the model in place
// against the live config entries. Per entry: a declared identity that
// vanished from the live config is dropped (removed externally); a declared
// field that drifted is updated from the live value; unchanged entries — and
// entries whose identity contains a Go template expression (Lima executes
// them, so comparison is unreliable) — keep their original object, which
// keeps the state list byte-equivalent when nothing drifted.
func reconcileModelList[E, V any](
	ctx context.Context,
	list *types.List,
	plain bool,
	rec listReconciler[E, V],
) {
	if list.IsNull() || list.IsUnknown() || len(list.Elements()) == 0 {
		return
	}

	if plain {
		return
	}

	declared, err := rec.unpack(*list)
	if err != nil {
		return
	}

	elements, ok := reconcileEntries(list.Elements(), declared, rec)
	if !ok {
		// coverage: reconcileEntries only fails on branches that cannot
		// happen (see the coverage notes inside it).
		return
	}

	values, diags := types.ListValue(list.ElementType(ctx), elements)
	if diags.HasError() {
		// coverage: the element type comes from the list itself and every
		// element was built for it, so ListValue never reports errors here.
		return
	}

	*list = values
}

// reconcileEntries rebuilds the state list element-wise. The bool result is
// false when an entry cannot be rebuilt and the caller must keep the previous
// list value.
func reconcileEntries[E, V any](
	elements []attr.Value,
	declared []E,
	rec listReconciler[E, V],
) ([]attr.Value, bool) {
	out := make([]attr.Value, 0, len(declared))

	for i, entry := range declared {
		original, isObject := elements[i].(types.Object)
		if !isObject {
			// coverage: unpack succeeded, so every element is a non-null object.
			return nil, false
		}

		value, keep, ok := reconcileEntry(original, entry, rec)
		if !ok {
			// coverage: reconcileEntry only fails when a rebuild fails,
			// which cannot happen (see the coverage note inside it).
			return nil, false
		}

		if keep {
			out = append(out, value)
		}
	}

	return out, true
}

// reconcileEntry applies the per-entry rule: it reports the value to store,
// whether the entry stays in the list (false drops entries removed
// externally), and whether the caller can continue (false aborts the whole
// list rebuild).
func reconcileEntry[E, V any](original types.Object, entry E, rec listReconciler[E, V]) (types.Object, bool, bool) {
	identity := rec.identityOf(entry)

	if strings.Contains(identity, templateExprMarker) {
		return original, true, true
	}

	liveEntry := findLiveEntry(rec.live, rec.viewIdentity, identity)
	if liveEntry == nil {
		return types.Object{}, false, true
	}

	updated, changed := rec.fields(entry, *liveEntry)
	if !changed {
		return original, true, true
	}

	object, ok := rec.rebuild(updated, original)
	if !ok {
		// coverage: the shape builders use attr types that mirror the
		// schema exactly, so rebuilding a well-formed shape never fails.
		return types.Object{}, false, false
	}

	return object, true, true
}

// findLiveEntry returns the live entry carrying the given identity, or nil.
func findLiveEntry[V any](live []V, viewIdentityOf func(V) string, identity string) *V {
	for i := range live {
		if viewIdentityOf(live[i]) == identity {
			return &live[i]
		}
	}

	return nil
}

// reconcilePtr applies the declared-pointer rule: a declared (non-nil) field
// whose live value differs is updated from live; a declared-nil field stays
// nil (Lima defaults it).
func reconcilePtr[T comparable](live *T, declared *T) (*T, bool) {
	if declared == nil {
		return nil, false
	}

	if live != nil && *live == *declared {
		return declared, false
	}

	return live, true
}

// reconcileString applies the declared-string rule: a declared (non-empty)
// string that differs is updated from live; an empty declared string is not a
// declaration.
func reconcileString(declared, live string) (string, bool) {
	if declared == "" || declared == live {
		return declared, false
	}

	return live, true
}

// reconcileFlag applies the declared-flag rule: a flag declared true that
// live lost is updated from live.
func reconcileFlag(declared, live bool) (bool, bool) {
	if !declared || live {
		return declared, false
	}

	return live, true
}

// reconcileMountFields is the single source of truth for the mount
// declared-vs-live comparison — the edit no-op guard derives from it through
// listmatch.go. It updates every declared (non-null) mount field whose live
// value differs. A declared option block against a nil live block keeps the
// declared block (the comparison treats that as a match).
func reconcileMountFields(declared domain.MountShape, live domain.MountView) (domain.MountShape, bool) {
	out := declared
	changed := false

	var fieldChanged bool

	out.MountPoint, fieldChanged = reconcilePtr(live.MountPoint, declared.MountPoint)
	changed = changed || fieldChanged

	out.Writable, fieldChanged = reconcilePtr(live.Writable, declared.Writable)
	changed = changed || fieldChanged

	out.SSHFS, fieldChanged = reconcileSSHFS(declared.SSHFS, live.SSHFS)
	changed = changed || fieldChanged

	out.NineP, fieldChanged = reconcileNineP(declared.NineP, live.NineP)
	changed = changed || fieldChanged

	out.Virtiofs, fieldChanged = reconcileVirtiofs(declared.Virtiofs, live.Virtiofs)
	changed = changed || fieldChanged

	return out, changed
}

func reconcileSSHFS(declared *domain.SSHFSShape, live *domain.SSHFSShape) (*domain.SSHFSShape, bool) {
	if declared == nil || live == nil {
		return declared, false
	}

	out := *declared
	changed := false

	var fieldChanged bool

	out.Cache, fieldChanged = reconcilePtr(live.Cache, declared.Cache)
	changed = changed || fieldChanged

	out.FollowSymlinks, fieldChanged = reconcilePtr(live.FollowSymlinks, declared.FollowSymlinks)
	changed = changed || fieldChanged

	out.SFTPDriver, fieldChanged = reconcilePtr(live.SFTPDriver, declared.SFTPDriver)
	changed = changed || fieldChanged

	return &out, changed
}

func reconcileNineP(declared *domain.NinePShape, live *domain.NinePShape) (*domain.NinePShape, bool) {
	if declared == nil || live == nil {
		return declared, false
	}

	out := *declared
	changed := false

	var fieldChanged bool

	out.SecurityModel, fieldChanged = reconcilePtr(live.SecurityModel, declared.SecurityModel)
	changed = changed || fieldChanged

	out.ProtocolVersion, fieldChanged = reconcilePtr(live.ProtocolVersion, declared.ProtocolVersion)
	changed = changed || fieldChanged

	out.Msize, fieldChanged = reconcilePtr(live.Msize, declared.Msize)
	changed = changed || fieldChanged

	out.Cache, fieldChanged = reconcilePtr(live.Cache, declared.Cache)
	changed = changed || fieldChanged

	return &out, changed
}

func reconcileVirtiofs(declared *domain.VirtiofsShape, live *domain.VirtiofsShape) (*domain.VirtiofsShape, bool) {
	if declared == nil || live == nil {
		return declared, false
	}

	out := *declared

	queueSize, changed := reconcilePtr(live.QueueSize, declared.QueueSize)
	out.QueueSize = queueSize

	return &out, changed
}

// reconcilePortForwardFields is the single source of truth for the
// port-forward declared-vs-live comparison — the edit no-op guard derives
// from it through listmatch.go. It updates every declared field whose live
// value differs. Declared port ranges are never compared: Lima expands ranges
// into individual entries.
func reconcilePortForwardFields(declared domain.PortForwardShape,
	live domain.PortForwardView,
) (domain.PortForwardShape, bool) {
	out := declared

	changed := reconcilePortForwardPorts(&out, declared, live)
	flagChanged := reconcilePortForwardProtoFlags(&out, declared, live)

	return out, changed || flagChanged
}

func reconcilePortForwardPorts(out *domain.PortForwardShape,
	declared domain.PortForwardShape,
	live domain.PortForwardView,
) bool {
	changed := false

	var fieldChanged bool

	out.GuestIPMustBeZero, fieldChanged = reconcilePtr(live.GuestIPMustBeZero, declared.GuestIPMustBeZero)
	changed = changed || fieldChanged

	out.GuestIP, fieldChanged = reconcileString(declared.GuestIP, live.GuestIP)
	changed = changed || fieldChanged

	out.GuestPort, fieldChanged = reconcilePtr(live.GuestPort, declared.GuestPort)
	changed = changed || fieldChanged

	out.GuestSocket, fieldChanged = reconcileString(declared.GuestSocket, live.GuestSocket)
	changed = changed || fieldChanged

	out.HostIP, fieldChanged = reconcileString(declared.HostIP, live.HostIP)
	changed = changed || fieldChanged

	out.HostPort, fieldChanged = reconcilePtr(live.HostPort, declared.HostPort)
	changed = changed || fieldChanged

	out.HostSocket, fieldChanged = reconcileString(declared.HostSocket, live.HostSocket)
	changed = changed || fieldChanged

	return changed
}

func reconcilePortForwardProtoFlags(out *domain.PortForwardShape,
	declared domain.PortForwardShape,
	live domain.PortForwardView,
) bool {
	changed := false

	var fieldChanged bool

	out.Proto, fieldChanged = reconcileString(declared.Proto, live.Proto)
	changed = changed || fieldChanged

	out.Reverse, fieldChanged = reconcileFlag(declared.Reverse, live.Reverse)
	changed = changed || fieldChanged

	out.Ignore, fieldChanged = reconcileFlag(declared.Ignore, live.Ignore)
	changed = changed || fieldChanged

	out.Static, fieldChanged = reconcileFlag(declared.Static, live.Static)
	changed = changed || fieldChanged

	return changed
}

// reconcileDiskFields is the single source of truth for the additional-disk
// declared-vs-live comparison — the edit no-op guard derives from it through
// listmatch.go. It updates every declared field whose live value differs.
func reconcileDiskFields(declared domain.AdditionalDisk, live domain.AdditionalDisk) (domain.AdditionalDisk, bool) {
	out := declared
	changed := false

	var fieldChanged bool

	out.Format, fieldChanged = reconcilePtr(live.Format, declared.Format)
	changed = changed || fieldChanged

	out.FSType, fieldChanged = reconcilePtr(live.FSType, declared.FSType)
	changed = changed || fieldChanged

	out.Mount, fieldChanged = reconcilePtr(live.Mount, declared.Mount)
	changed = changed || fieldChanged

	out.MountPoint, fieldChanged = reconcilePtr(live.MountPoint, declared.MountPoint)
	changed = changed || fieldChanged

	if len(declared.FSArgs) > 0 && !slices.Equal(declared.FSArgs, live.FSArgs) {
		out.FSArgs = live.FSArgs
		changed = true
	}

	return out, changed
}
