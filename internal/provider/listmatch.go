package provider

import (
	"github.com/motim/terraform-provider-lima/internal/domain"
)

// listmatch.go: the single source of truth for the "declared vs live"
// comparison shared by the edit no-op guard and drift reconciliation (audit
// M9). Each list type declares one matcher bundling its identity keys and
// its field comparator; the edit path (matchesLive/editIsNoOp) and the
// reconcile path (listReconciler) both derive from the same comparator, so
// they cannot drift apart. Adding a field to a shape means editing the shape
// and the comparator once — never two parallel comparisons.

// listMatcher bundles the per-list comparison callbacks shared by the edit
// no-op guard and drift reconciliation: the identity keys (declared entry and
// live view) and the field comparator. fields is the single source of truth:
// it returns the reconciled entry and whether anything changed, and the
// no-op guard treats "nothing changed" as a match.
type listMatcher[E, V any] struct {
	identityOf   func(E) string
	viewIdentity func(V) string
	fields       func(declared E, live V) (E, bool)
}

// newMountMatcher returns the mounts list matcher.
func newMountMatcher() listMatcher[domain.MountShape, domain.MountView] {
	return listMatcher[domain.MountShape, domain.MountView]{
		identityOf:   mountIdentity,
		viewIdentity: mountViewIdentity,
		fields:       reconcileMountFields,
	}
}

// newPortForwardMatcher returns the port-forwards list matcher.
func newPortForwardMatcher() listMatcher[domain.PortForwardShape, domain.PortForwardView] {
	return listMatcher[domain.PortForwardShape, domain.PortForwardView]{
		identityOf:   portForwardIdentity,
		viewIdentity: portForwardViewIdentity,
		fields:       reconcilePortForwardFields,
	}
}

// newDiskMatcher returns the additional-disks list matcher.
func newDiskMatcher() listMatcher[domain.AdditionalDisk, domain.AdditionalDisk] {
	return listMatcher[domain.AdditionalDisk, domain.AdditionalDisk]{
		identityOf:   diskIdentity,
		viewIdentity: diskIdentity,
		fields:       reconcileDiskFields,
	}
}

// matchesLive reports whether the live entry already reflects every DECLARED
// field of the declared entry: the field comparator reports nothing changed.
// Declared-nil pointers, empty strings and nil slices are not declared and
// never compared — the comparator owns that rule.
func matchesLive[E, V any](matcher listMatcher[E, V], live V, declared E) bool {
	_, changed := matcher.fields(declared, live)

	return !changed
}

// findMatching reports whether any live entry carries the declared entry's
// identity and matches its declared fields.
func findMatching[E, V any](matcher listMatcher[E, V], live []V, declared E) bool {
	identity := matcher.identityOf(declared)

	for i := range live {
		if matcher.viewIdentity(live[i]) == identity && matchesLive(matcher, live[i], declared) {
			return true
		}
	}

	return false
}

// editIsNoOp reports whether every entry of final already exists in live
// under the same identity with matching declared fields, and the counts are
// equal: an extra live entry would be dropped by --set, which is a real
// change, not a no-op.
func editIsNoOp[E, V any](matcher listMatcher[E, V], final []E, live []V) bool {
	if len(final) != len(live) {
		return false
	}

	for _, entry := range final {
		if !findMatching(matcher, live, entry) {
			return false
		}
	}

	return true
}

// preservedEntries returns the live entries whose identity matches none of
// the previously declared entries — the contributions Lima's template
// machinery made (e.g. the base template's "~" mount) that `--set`, which
// replaces the whole list and does not re-run template merging, must carry
// across.
func preservedEntries[E, V any](matcher listMatcher[E, V], live []V, previous []E) []V {
	known := make(map[string]struct{}, len(previous))

	for _, entry := range previous {
		known[matcher.identityOf(entry)] = struct{}{}
	}

	var out []V

	for _, entry := range live {
		if _, declared := known[matcher.viewIdentity(entry)]; !declared {
			out = append(out, entry)
		}
	}

	return out
}

// mergeForEdit builds the full list to --set: newly declared entries first
// (matching `limactl create` order), then the preserved template
// contributions converted back to declared shapes. Lima re-defaults the
// carried entries on load, so copying the live values as-is is safe. An
// identity the user now declares must not also survive as an inherited entry,
// or it would be duplicated.
func mergeForEdit[E, V any](matcher listMatcher[E, V],
	declared []E,
	preserved []V,
	toDeclared func(V) E,
) []E {
	known := make(map[string]struct{}, len(declared))

	for _, entry := range declared {
		known[matcher.identityOf(entry)] = struct{}{}
	}

	out := make([]E, 0, len(declared)+len(preserved))
	out = append(out, declared...)

	for _, entry := range preserved {
		if _, declared := known[matcher.viewIdentity(entry)]; declared {
			continue
		}

		out = append(out, toDeclared(entry))
	}

	return out
}
