package provider

import (
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/motim/terraform-provider-lima/internal/domain"
)

// export_test.go exports internal symbols for use by provider_test package.
// This file is in package provider (not provider_test) so it can access
// private symbols.

// ── Functions exported for testing ───────────────────────────────────────────

func QualifyResourceID(host, name string) string {
	return qualifyResourceID(host, name)
}

func SplitResourceID(id string) (string, string, error) {
	return splitResourceID(id)
}

func SplitSnapshotImportID(id string) (string, string, string, error) {
	return splitSnapshotImportID(id)
}

func HostFromModel(host types.String) string {
	return hostFromModel(host)
}

func StringOrEnv(attr types.String, envKey string) string {
	return stringOrEnv(attr, envKey)
}

func Int64OrEnv(attr types.Int64, envKey string) (int64, error) {
	return int64OrEnv(attr, envKey)
}

func ServiceError(err error, summary string) (string, string) {
	return serviceError(err, summary)
}

// ── List-edit helpers (listedit.go) exported for testing ───────────────────

func NormalizeMountLocation(loc string) string {
	return normalizeMountLocation(loc)
}

func PreservedMounts(live []domain.MountView, previous []domain.MountShape) []domain.MountView {
	return preservedMounts(live, previous)
}

func PreservedPortForwards(live []domain.PortForwardView,
	previous []domain.PortForwardShape,
) []domain.PortForwardView {
	return preservedPortForwards(live, previous)
}

func PreservedDisks(live []domain.AdditionalDisk, previous []domain.AdditionalDisk) []domain.AdditionalDisk {
	return preservedDisks(live, previous)
}

func MergeMountsForEdit(declared []domain.MountShape, preserved []domain.MountView) []domain.MountShape {
	return mergeMountsForEdit(declared, preserved)
}

func MergePortForwardsForEdit(declared []domain.PortForwardShape,
	preserved []domain.PortForwardView,
) []domain.PortForwardShape {
	return mergePortForwardsForEdit(declared, preserved)
}

func MergeDisksForEdit(declared []domain.AdditionalDisk, preserved []domain.AdditionalDisk) []domain.AdditionalDisk {
	return mergeDisksForEdit(declared, preserved)
}

func MountMatchesLive(live domain.MountView, declared domain.MountShape) bool {
	return mountMatchesLive(live, declared)
}

func PortForwardMatchesLive(live domain.PortForwardView, declared domain.PortForwardShape) bool {
	return portForwardMatchesLive(live, declared)
}

func DiskMatchesLive(live domain.AdditionalDisk, declared domain.AdditionalDisk) bool {
	return diskMatchesLive(live, declared)
}

func MountsEditIsNoOp(final []domain.MountShape, live []domain.MountView) bool {
	return mountsEditIsNoOp(final, live)
}

func PortForwardsEditIsNoOp(final []domain.PortForwardShape, live []domain.PortForwardView) bool {
	return portForwardsEditIsNoOp(final, live)
}

func DisksEditIsNoOp(final []domain.AdditionalDisk, live []domain.AdditionalDisk) bool {
	return disksEditIsNoOp(final, live)
}

// ── Sentinels exported for testing ──────────────────────────────────────────

var (
	ErrInvalidResourceID     = errInvalidResourceID
	ErrInvalidSnapshotImport = errInvalidSnapshotImport
)

// ── Types exported for testing ──────────────────────────────────────────────

// GrowOnlySize exposes the grow-only size plan modifier for testing.
type GrowOnlySize = growOnlySize
