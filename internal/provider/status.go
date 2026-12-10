package provider

import "strings"

// Normalized instance status vocabulary exposed by the provider. Lima's raw
// status values are mapped onto these by normalizeStatus; anything
// unrecognised becomes normalizedUnknown while raw_status keeps the original,
// so a status a newer Lima introduces cannot break a refresh.
const (
	normalizedRunning  = "running"
	normalizedStopped  = "stopped"
	normalizedCreating = "creating"
	normalizedBroken   = "broken"
	normalizedUnknown  = "unknown"
)

// normalizeStatus maps a raw Lima status string onto the normalized
// vocabulary. Casing and surrounding whitespace are tolerated. "Uninitialized"
// and "Installing" both describe an instance Lima has registered but not
// finished materialising, which is what the provider means by "creating". An
// unrecognised status degrades to normalizedUnknown.
func normalizeStatus(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "running":
		return normalizedRunning
	case "stopped":
		return normalizedStopped
	case "broken":
		return normalizedBroken
	case "uninitialized", "installing":
		return normalizedCreating
	default:
		return normalizedUnknown
	}
}
