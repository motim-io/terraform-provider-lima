package lima

import (
	"context"
	"fmt"

	"github.com/motim/terraform-provider-lima/internal/helpers"
)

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
	out, err := l.Run(ctx, "snapshot", "list", defaultTtyFalseFlag, name, "--json")
	if err != nil {
		return nil, err
	}

	snapshots, err := helpers.ParseJSONLines[Snapshot](out)
	if err != nil {
		return nil, fmt.Errorf("parse Limactl snapshot list output: %w", err)
	}

	if snapshots == nil {
		return []Snapshot{}, nil
	}

	return snapshots, nil
}
