package lima

import "context"

// CreateSnapshot runs `limactl snapshot create`, saving a snapshot of the
// instance under the given tag.
func (l Controller) CreateSnapshot(ctx context.Context, name, tag string) error {
	_, err := l.Run(ctx, "snapshot", defaultSubCommandCreate, defaultTtyFalseFlag, name, "--tag="+tag)

	return err
}

// DeleteSnapshot runs `limactl snapshot delete`, removing the snapshot with
// the given ID from the instance. Lima matches by ID so duplicate tags cannot
// make the deletion ambiguous.
func (l Controller) DeleteSnapshot(ctx context.Context, name, id string) error {
	_, err := l.Run(ctx, "snapshot", "delete", defaultTtyFalseFlag, name, "--id="+id)

	return err
}

// ListSnapshots returns every snapshot of the instance, decoding the
// one-object-per-line JSON output of `limactl snapshot list --json`.
func (l Controller) ListSnapshots(ctx context.Context, name string) ([]Snapshot, error) {
	return l.listJSONLines[Snapshot](ctx, "snapshot list", "snapshot", "list", defaultTtyFalseFlag, name, "--json")
}
