package helpers

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

const gib = 1 << 30

var sizePattern = regexp.MustCompile(`(?i)^(\d+(?:\.\d+)?)\s*(KiB|MiB|GiB|TiB|PiB|EiB|KB|MB|GB|TB|PB|EB)$`)

var errInvalidSizeFormat = errors.New("invalid size format, expected e.g. 50GiB")
var errSizeOverflow = errors.New("size overflow")

// ParseSize parses an IEC/decimal size string like "50GiB" and returns bytes.
func ParseSize(s string) (int64, error) {
	matches := sizePattern.FindStringSubmatch(s)
	if matches == nil {
		return 0, errInvalidSizeFormat
	}

	value, err := strconv.ParseFloat(matches[1], 64)
	if err != nil {
		return 0, fmt.Errorf("parse size value: %w", err)
	}

	return bytesForUnit(value, matches[2])
}

// bytesForUnit returns the byte count for a numeric value and unit suffix.
func bytesForUnit(value float64, unit string) (int64, error) {
	if isIECUnit(unit) {
		return iecBytes(value, unit)
	}

	return decimalBytes(value, unit)
}

// isIECUnit returns true for binary (IEC) unit suffixes.
// Matching is case-insensitive to accept variations like "KIB", "kib", "KiB".
func isIECUnit(unit string) bool {
	switch strings.ToUpper(unit) {
	case "KIB", "MIB", "GIB", "TIB", "PIB", "EIB":
		return true
	}

	return false
}

// iecBytes returns bytes for an IEC unit (powers of 1024).
func iecBytes(value float64, unit string) (int64, error) {
	var bytes int64

	switch strings.ToUpper(unit) {
	case "KIB":
		bytes = iecScaled(value, kib)
	case "MIB":
		bytes = iecScaled(value, mib)
	case "GIB":
		bytes = iecScaled(value, gib)
	case "TIB":
		bytes = iecScaled(value, tib)
	case "PIB":
		bytes = iecScaled(value, kib*mib)
	case "EIB":
		bytes = iecScaled(value, gib*kib*kib)
	}

	if bytes < 0 {
		return 0, errSizeOverflow
	}

	return bytes, nil
}

// iecScaled converts a float value times a byte constant to int64.
func iecScaled(value float64, bytesPerUnit int64) int64 {
	return int64(value * float64(bytesPerUnit))
}

// decimalBytes returns bytes for a decimal (SI) unit suffix.
func decimalBytes(value float64, unit string) (int64, error) {
	var bytes int64

	switch unit {
	case "KB":
		bytes = decimalScaled(value, kilo)
	case "MB":
		bytes = decimalScaled(value, mega)
	case "GB":
		bytes = decimalScaled(value, giga)
	case "TB":
		bytes = decimalScaled(value, tera)
	case "PB":
		bytes = decimalScaled(value, peta)
	case "EB":
		bytes = decimalScaled(value, exa)
	}

	if bytes < 0 {
		return 0, errSizeOverflow
	}

	return bytes, nil
}

// decimalScaled converts a float value times a byte constant to int64.
func decimalScaled(value float64, bytesPerUnit int64) int64 {
	return int64(value * float64(bytesPerUnit))
}

const (
	kib  = 1024
	mib  = kib * kib
	tib  = gib * kib
	kilo = 1000
	mega = kilo * kilo
	giga = kilo * kilo * kilo
	tera = giga * 1000
	peta = tera * 1000
	exa  = peta * 1000
)

// FormatSize converts bytes to an IEC size string like "50GiB".
func FormatSize(bytes int64) string {
	if bytes == 0 {
		return "0B"
	}

	if bytes >= tib {
		return fmt.Sprintf("%.0fTiB", float64(bytes)/tib)
	}

	if bytes >= gib {
		return fmt.Sprintf("%.0fGiB", float64(bytes)/gib)
	}

	if bytes >= mib {
		return fmt.Sprintf("%.0fMiB", float64(bytes)/mib)
	}

	if bytes >= kib {
		return fmt.Sprintf("%.0fKiB", float64(bytes)/kib)
	}

	return fmt.Sprintf("%dB", bytes)
}

// BytesToGiB converts bytes to GiB.
func BytesToGiB(b int64) float64 {
	return float64(b) / gib
}

// GibToBytes converts GiB to bytes.
func GibToBytes(val float64) int64 {
	return int64(val * gib)
}

// errGiBNotRepresentable is returned when a byte size cannot be losslessly
// converted to a float32-compatible GiB string.
var errGiBNotRepresentable = errors.New("byte size cannot be represented exactly in float32 GiB")

// GiBFlagValue converts a byte count into the decimal GiB string that
// `limactl edit --memory` and `--disk` expect.
//
// Those flags are float32. The conversion is lossless for any MiB-granular
// size, because N MiB / 1024 is a dyadic rational and stays exact in float32
// while N < 2^24 (16 TiB) — verified against Lima 2.2.0 in the CLI contract.
//
// A size that cannot be represented exactly is refused, because resizing a VM
// to *almost* the requested amount would show up later as permanent drift.
func GiBFlagValue(bytes int64) (string, error) {
	if bytes <= 0 {
		return "", fmt.Errorf("size must be positive: %w", errGiBNotRepresentable)
	}

	gib := float64(bytes) / gib
	gibStr := strconv.FormatFloat(gib, 'f', -1, 32)

	parsed, parseErr := strconv.ParseFloat(gibStr, 32)
	if parseErr != nil {
		return "", fmt.Errorf("converting %s to GiB: %w", FormatSize(bytes), parseErr)
	}

	if float64(float32(parsed)) != parsed {
		return "", fmt.Errorf(
			"%s cannot be passed to Lima exactly: its --memory and --disk flags take GiB as a 32-bit float, "+
				"and this value would be rounded. Use a size that is a whole number of MiB: %w",
			FormatSize(bytes), errGiBNotRepresentable)
	}

	return gibStr, nil
}

// DeepCopy creates a deep copy of a YAML tree (map[string]any / []any).
func DeepCopy(input any) any {
	switch typed := input.(type) {
	case map[string]any:
		out := make(map[string]any, len(typed))
		for key, val := range typed {
			out[key] = DeepCopy(val)
		}

		return out
	case []any:
		out := make([]any, len(typed))
		for idx, val := range typed {
			out[idx] = DeepCopy(val)
		}

		return out
	default:
		return input
	}
}

// FilterZeroValues removes entries whose value is the zero value for its type.
func FilterZeroValues(m map[string]any) map[string]any {
	out := make(map[string]any, len(m))

	for key, value := range m {
		if !IsZero(value) {
			out[key] = value
		}
	}

	return out
}

// IsZero reports whether a value is the zero value for its type.
// Uses reflect to avoid cyclomatic complexity from switch-case.
// Maps and slices: empty (len == 0) counts as zero.
func IsZero(value any) bool {
	if value == nil {
		return true
	}

	switch val := value.(type) {
	case map[string]any:
		return len(val) == 0
	case []any:
		return len(val) == 0
	}

	rv := reflect.ValueOf(value)

	return rv.IsZero()
}

// HashDocument computes the SHA-256 hash of a document, prefixed with "sha256:".
func HashDocument(doc []byte) string {
	hash := sha256.Sum256(doc)

	return "sha256:" + hex.EncodeToString(hash[:])
}

// SortedMap returns a sorted list of "key=value" strings from a map.
// This ensures deterministic ordering.
func SortedMap(entries map[string]string) []string {
	if len(entries) == 0 {
		return nil
	}

	keys := make([]string, 0, len(entries))
	for k := range entries {
		keys = append(keys, k)
	}

	slices.Sort(keys)

	result := make([]string, 0, len(keys))
	for _, k := range keys {
		result = append(result, k+"="+entries[k])
	}

	return result
}

// ImageLocations returns the non-empty location strings from a slice of images.
func ImageLocations[T any](images []T, location func(T) string) []string {
	out := make([]string, 0, len(images))
	for _, img := range images {
		if loc := location(img); loc != "" {
			out = append(out, loc)
		}
	}

	return out
}
