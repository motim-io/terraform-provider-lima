package lima

import (
	"context"
	"fmt"
	"strconv"
)

// CreateDisk runs `Limactl disk create`. An empty format is omitted, leaving
// the CLI default (qcow2). A name collision is wrapped with ErrDiskExists.
func (l Controller) CreateDisk(ctx context.Context, name string, sizeBytes int64, format DiskFormat) error {
	args := []string{
		"disk", defaultSubCommandCreate, defaultTtyFalseFlag,
		name, "--size=" + strconv.FormatInt(sizeBytes, 10),
	}

	if format != "" {
		args = append(args, "--format="+string(format))
	}

	_, err := l.Run(ctx, args...)
	if err != nil && isDiskExists(err) {
		return fmt.Errorf("%w: %w", ErrDiskExists, err)
	}

	return err
}

// ResizeDisk runs `Limactl disk resize`. The CLI refuses to shrink a disk and
// to resize a disk attached to a running instance. A shrink refusal is wrapped
// with ErrDiskShrink; an in-use refusal with ErrDiskInUse.
func (l Controller) ResizeDisk(ctx context.Context, name string, sizeBytes int64) error {
	_, err := l.Run(ctx, "disk", "resize", defaultTtyFalseFlag, name, "--size="+strconv.FormatInt(sizeBytes, 10))
	if err != nil && isDiskShrink(err) {
		return fmt.Errorf("%w: %w", ErrDiskShrink, err)
	}

	if err != nil && isDiskInUse(err) {
		return fmt.Errorf("%w: %w", ErrDiskInUse, err)
	}

	return err
}

// DeleteDisk runs `Limactl disk delete`.
func (l Controller) DeleteDisk(ctx context.Context, name string) error {
	_, err := l.Run(ctx, "disk", "delete", "--force", defaultTtyFalseFlag, name)

	return err
}

// ImportDisk runs `Limactl disk import <name> <path>`.
func (l Controller) ImportDisk(ctx context.Context, name, path string) error {
	_, err := l.Run(ctx, "disk", "import", defaultTtyFalseFlag, name, path)

	return err
}

// ListAllDisks lists all Lima disks, returning every entry from
// `limactl disk list --json`. The CLI accepts positional name args, but we
// list-all and filter in Go for uniformity across list commands.
func (l Controller) ListAllDisks(ctx context.Context) ([]Disk, error) {
	return l.listJSONLines[Disk](ctx, "disk list", "disk", "list", "--json")
}

// ListDisk looks up a single disk by name. We list-all and filter in Go
// (see ListAllDisks).
func (l Controller) ListDisk(ctx context.Context, name string) (Disk, error) {
	all, err := l.ListAllDisks(ctx)
	if err != nil {
		return Disk{}, err
	}

	idx, ok := findIndexByName(all, name, func(d Disk) string { return d.Name })
	if !ok {
		return Disk{}, ErrDiskNotFound
	}

	return all[idx], nil
}

// isDiskExists reports whether err indicates a disk name collision.
func isDiskExists(err error) bool {
	return isErrorReason(err, ErrDiskExists, "already exists")
}

// isDiskShrink reports whether err is Lima refusing to shrink a disk.
func isDiskShrink(err error) bool {
	return isErrorReason(err, ErrDiskShrink, "shrinking")
}

// isDiskInUse reports whether err is Lima refusing an operation because a
// disk is held by an instance.
func isDiskInUse(err error) bool {
	return isErrorReason(err, ErrDiskInUse, "used by running instance") ||
		isErrorReason(err, ErrDiskInUse, "in use by instance")
}
