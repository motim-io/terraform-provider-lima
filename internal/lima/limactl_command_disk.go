package lima

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// CreateDisk runs `Limactl disk create`. An empty format is omitted, leaving
// the CLI default (qcow2).
func (l Ctl) CreateDisk(ctx context.Context, name string, sizeBytes int64, format DiskFormat) error {
	args := []string{"disk", SubCommandCreate, TtyFalseFlag, name, "--size=" + strconv.FormatInt(sizeBytes, 10)}
	if format != "" {
		args = append(args, "--format="+string(format))
	}

	_, err := l.Run(ctx, args...)

	return err
}

// ResizeDisk runs `Limactl disk resize`. The CLI refuses to shrink a disk and
// to resize a disk attached to a running instance.
func (l Ctl) ResizeDisk(ctx context.Context, name string, sizeBytes int64) error {
	_, err := l.Run(ctx, "disk", "resize", TtyFalseFlag, name, "--size="+strconv.FormatInt(sizeBytes, 10))

	return err
}

// DeleteDisk runs `Limactl disk delete`.
func (l Ctl) DeleteDisk(ctx context.Context, name string) error {
	_, err := l.Run(ctx, "disk", "delete", "--force", TtyFalseFlag, name)

	return err
}

// ImportDisk runs `Limactl disk import <name> <path>`.
func (l Ctl) ImportDisk(ctx context.Context, name, path string) error {
	_, err := l.Run(ctx, "disk", "import", TtyFalseFlag, name, path)

	return err
}

// ListAllDisks lists all Lima disks, returning every entry from
// `limactl disk list --json`. Lima disk list has no name filter, so no
// filtering is applied.
func (l Ctl) ListAllDisks(ctx context.Context) ([]Disk, error) {
	out, err := l.Run(ctx, "disk", "list", "--json")
	if err != nil {
		return nil, err
	}

	var disks []Disk

	for line := range strings.SplitSeq(strings.TrimSpace(out), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}

		var disk Disk

		err := json.Unmarshal([]byte(line), &disk)
		if err != nil {
			return nil, fmt.Errorf("parse Limactl disk list output: %w: %s", err, line)
		}

		disks = append(disks, disk)
	}

	return disks, nil
}

// ListDisk looks up a single disk by name. `Limactl disk list` has no name
// filter, so the one-object-per-line JSON output is filtered here.
func (l Ctl) ListDisk(ctx context.Context, name string) (Disk, error) {
	all, err := l.ListAllDisks(ctx)
	if err != nil {
		return Disk{}, err
	}

	for _, disk := range all {
		if disk.Name == name {
			return disk, nil
		}
	}

	return Disk{}, ErrDiskNotFound
}

// IsDiskExists reports whether err indicates a disk name collision.
func IsDiskExists(err error) bool {
	if errors.Is(err, ErrDiskExists) {
		return true
	}

	return hasCommandErrorReason(err, "already exists")
}

// IsDiskInUse reports whether err indicates a disk held by a running instance.
func IsDiskInUse(err error) bool {
	if errors.Is(err, ErrDiskInUse) {
		return true
	}

	return hasCommandErrorReason(err, "in use")
}

// IsDiskShrink reports whether err is Lima refusing to shrink a disk.
func IsDiskShrink(err error) bool {
	if errors.Is(err, ErrDiskShrink) {
		return true
	}

	return hasCommandErrorReason(err, "shrinking")
}

// hasCommandErrorReason extracts the reason from a CommandError and checks
// whether it contains the given substring (case-insensitive).
func hasCommandErrorReason(err error, reason string) bool {
	var cmdErr *CommandError
	if errors.As(err, &cmdErr) == false {
		return false
	}

	msg := strings.ToLower(cmdErr.Message())

	return strings.Contains(msg, reason)
}

// InUse reports whether a running instance currently holds the disk.
func (d Disk) InUse() bool { return d.Instance != "" }

// LimaDisk mirrors one line of `Limactl disk list --json` output.
type Disk struct {
	Name        string     `json:"name"`
	Size        int64      `json:"size"`
	Format      DiskFormat `json:"format"`
	Dir         string     `json:"dir"`
	Instance    string     `json:"instance"`
	InstanceDir string     `json:"instanceDir"`
	MountPoint  string     `json:"mountPoint"`
	FSType      string     `json:"fsType"`
}
