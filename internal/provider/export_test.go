package provider

import (
	"github.com/hashicorp/terraform-plugin-framework/types"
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

// ── Sentinels exported for testing ──────────────────────────────────────────

var (
	ErrInvalidResourceID     = errInvalidResourceID
	ErrInvalidSnapshotImport = errInvalidSnapshotImport
)

// ── Types exported for testing ──────────────────────────────────────────────

// GrowOnlySize exposes the grow-only size plan modifier for testing.
type GrowOnlySize = growOnlySize
