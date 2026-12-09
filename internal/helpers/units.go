package helpers

import (
	"errors"
	"fmt"
	"math"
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
// Unit suffixes are matched case-insensitively ("50gb" equals "50GB"); a bare
// number without a unit suffix is rejected.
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

	var err error

	switch strings.ToUpper(unit) {
	case "KIB":
		bytes, err = iecScaled(value, kib)
	case "MIB":
		bytes, err = iecScaled(value, mib)
	case "GIB":
		bytes, err = iecScaled(value, gib)
	case "TIB":
		bytes, err = iecScaled(value, tib)
	case "PIB":
		bytes, err = iecScaled(value, tib*kib)
	case "EIB":
		bytes, err = iecScaled(value, tib*mib)
	}

	if err != nil {
		return 0, err
	}

	return bytes, nil
}

// iecScaled converts a float value times a byte constant to int64.
func iecScaled(value float64, bytesPerUnit int64) (int64, error) {
	product := value * float64(bytesPerUnit)
	if product > float64(math.MaxInt64) || product < float64(math.MinInt64) {
		return 0, errSizeOverflow
	}

	return int64(product), nil
}

// decimalBytes returns bytes for a decimal (SI) unit suffix. The suffix is
// matched case-insensitively ("gb" and "GB" are the same unit); unknown
// suffixes are rejected instead of silently producing zero bytes, so a typo
// can never create a 0-byte disk.
func decimalBytes(value float64, unit string) (int64, error) {
	var bytes int64

	var err error

	switch strings.ToUpper(unit) {
	case "KB":
		bytes, err = decimalScaled(value, kilo)
	case "MB":
		bytes, err = decimalScaled(value, mega)
	case "GB":
		bytes, err = decimalScaled(value, giga)
	case "TB":
		bytes, err = decimalScaled(value, tera)
	case "PB":
		bytes, err = decimalScaled(value, peta)
	case "EB":
		bytes, err = decimalScaled(value, exa)
	default:
		return 0, errInvalidSizeFormat
	}

	if err != nil {
		return 0, err
	}

	return bytes, nil
}

// decimalScaled converts a float value times a byte constant to int64.
func decimalScaled(value float64, bytesPerUnit int64) (int64, error) {
	product := value * float64(bytesPerUnit)
	if product > float64(math.MaxInt64) || product < float64(math.MinInt64) {
		return 0, errSizeOverflow
	}

	return int64(product), nil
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

// FormatSize converts bytes to the most compact exact IEC size string like
// "50GiB".
//
// Only exactly representable units are used, so 1536MiB formats as "1536MiB"
// rather than a rounded "2GiB" that would not parse back to the same byte
// count: rounding here made the grow-only size guard reject unchanged
// configurations with a false "Size Cannot Shrink" (audit A6-A2).
func FormatSize(bytes int64) string {
	if bytes == 0 {
		return "0B"
	}

	type sizeUnit struct {
		name string
		size int64
	}

	for _, unit := range []sizeUnit{
		{"TiB", tib},
		{"GiB", gib},
		{"MiB", mib},
		{"KiB", kib},
	} {
		if bytes >= unit.size && bytes%unit.size == 0 {
			return strconv.FormatInt(bytes/unit.size, 10) + unit.name
		}
	}

	return fmt.Sprintf("%dB", bytes)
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
	if float64(float32(gib)) != gib {
		return "", fmt.Errorf(
			"%s cannot be passed to Lima exactly: its --memory and --disk flags take GiB as a 32-bit float, "+
				"and this value would be rounded. Use a size that is a whole number of MiB: %w",
			FormatSize(bytes), errGiBNotRepresentable)
	}

	return strconv.FormatFloat(gib, 'f', -1, 32), nil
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
