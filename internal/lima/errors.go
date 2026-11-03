package lima

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strconv"
	"strings"

	"slices"
)

// Lima logrus stderr format:
//
//	time="2026-07-27T07:54:14+02:00" level=error msg="Download failed"
//
// The msg value is a Go-quoted string, so escaped quotes and newlines inside
// it must survive extraction intact.
var logrusLine = regexp.MustCompile(`^time="[^"]*"\s+level=(\w+)\s+msg=(.*)$`)

const (
	// MaxLines is the maximum number of stderr lines to include in error details.
	MaxLines = 20
)

// Sentinel errors — Lima resource operations.
var (
	// ErrInstanceNotFound is returned when a Lima instance is not found.
	ErrInstanceNotFound = errors.New("lima instance not found")
	// ErrDiskNotFound is returned when a disk is not found.
	ErrDiskNotFound = errors.New("lima disk not found")
	// ErrDiskExists is returned when a disk with the given name already exists.
	ErrDiskExists = errors.New("lima disk already exists")
	// ErrDiskShrink is returned when trying to shrink a disk.
	ErrDiskShrink = errors.New("lima disk shrinking is not supported")
	// ErrDiskInUse is returned when trying to delete a disk that is currently in use.
	ErrDiskInUse = errors.New("disk is in use")
	// ErrNetworkNotFound is returned when a Lima network is not found.
	ErrNetworkNotFound = errors.New("lima network not found")
	// ErrNetworkReserved is returned when a network name conflicts with a Lima default network.
	ErrNetworkReserved = errors.New("network name conflicts with a Lima default network")
	// ErrInstanceProtected is returned when trying to delete a protected instance.
	ErrInstanceProtected = errors.New("instance is protected")
	// ErrAlreadyExists is returned when a resource already exists.
	ErrAlreadyExists = errors.New("resource already exists")
)

// ParseHostInfo errors.
var (
	ErrMissingVersionField = errors.New("parsing limactl info output: missing version field")
)

// LogLine is one parsed line of Lima's stderr output.
type LogLine struct {
	Level   string
	Message string
}

func (l LogLine) String() string {
	if l.Level == "" || l.Level == "info" {
		return l.Message
	}

	return l.Level + ": " + l.Message
}

// sanitizeStderrLines parses Lima stderr into structured lines, dropping
// progress noise and decoding quoted messages. Lines that do not match Lima's
// log format are passed through verbatim.
func sanitizeStderrLines(stderr string) []LogLine {
	var out []LogLine

	for raw := range strings.SplitSeq(stderr, "\n") {
		line := strings.TrimRight(raw, "\r \t")
		if line == "" {
			continue
		}

		match := logrusLine.FindStringSubmatch(line)
		if match == nil {
			// Progress bars and carriage-return redraws are not useful.
			if strings.Contains(raw, "\r") || isProgressNoise(line) {
				continue
			}

			out = append(out, LogLine{Level: "", Message: line})

			continue
		}

		level := match[1]
		msg := unquoteMessage(match[2])

		if level == "debug" || level == "trace" {
			continue
		}

		out = append(out, LogLine{Level: level, Message: msg})
	}

	return out
}

// unquoteMessage decodes the Go-quoted msg= value. Lima escapes embedded
// quotes, backticks are left as-is, and \n becomes a real newline.
func unquoteMessage(raw string) string {
	input := strings.TrimSpace(raw)
	if len(input) < 2 || input[0] != '"' {
		return input
	}

	decoded, decodeErr := strconv.Unquote(input)
	if decodeErr == nil {
		// Unquote keeps a carriage return; the manual scan below drops it.
		return strings.ReplaceAll(decoded, "\r", "")
	}

	return decodeFallback(input)
}

// decodeFallback manually decodes a Go-quoted string up to the closing quote.
// Used when strconv.Unquote fails (e.g., truncated log lines).
func decodeFallback(input string) string {
	var builder strings.Builder

	for idx := 1; idx < len(input); idx++ {
		char := input[idx]
		if char == '"' {
			break
		}

		if char == '\\' && idx+1 < len(input) {
			idx++

			switch input[idx] {
			case 'n':
				builder.WriteByte('\n')
			case 't':
				builder.WriteByte('\t')
			case 'r':
				// drop
			default:
				builder.WriteByte(input[idx])
			}

			continue
		}

		builder.WriteByte(char)
	}

	return builder.String()
}

func isProgressNoise(line string) bool {
	// e.g. "1.23 GiB / 4.00 GiB [====>-----] 30.00%"
	return strings.Contains(line, "] ") && strings.Contains(line, "%") &&
		strings.Contains(line, "[")
}

// CommandError describes a failed limactl invocation. It carries enough
// context to build an actionable diagnostic without leaking secrets: Args are
// redacted at construction time and Stderr is sanitised of Lima's logrus
// decoration.
type CommandError struct {
	Binary   string
	Args     []string
	ExitCode int
	Stdout   string
	Stderr   string
	Cause    error
}

func (e *CommandError) Error() string {
	var builder strings.Builder
	fmt.Fprintf(&builder, "%s %s", e.Binary, strings.Join(e.Args, " "))

	if e.ExitCode != 0 {
		fmt.Fprintf(&builder, ": exit status %d", e.ExitCode)
	}

	if msg := e.Message(); msg != "" {
		fmt.Fprintf(&builder, ": %s", msg)
	}

	if e.Cause != nil && e.ExitCode == 0 {
		fmt.Fprintf(&builder, ": %v", e.Cause)
	}

	return builder.String()
}

// Message returns the most useful single line Lima produced, with logrus
// timestamps and level prefixes removed. Lima writes its fatal reason last, so
// the final fatal/error line is preferred when present.
func (e *CommandError) Message() string {
	lines := sanitizeStderrLines(e.Stderr)
	if len(lines) == 0 {
		return ""
	}

	for _, line := range slices.Backward(lines) {
		if line.Level == "fatal" || line.Level == "error" {
			return line.Message
		}
	}

	return lines[len(lines)-1].Message
}

// Details returns sanitised stderr suitable for embedding in a diagnostic,
// capped so a runaway log cannot dominate the output.
func (e *CommandError) Details() string {
	lines := sanitizeStderrLines(e.Stderr)

	if len(lines) > MaxLines {
		lines = lines[len(lines)-MaxLines:]
	}

	out := make([]string, 0, len(lines))
	for _, l := range lines {
		out = append(out, l.String())
	}

	return strings.Join(out, "\n")
}

// Unwrap implements the error interface for CommandError.
func (e *CommandError) Unwrap() error { return e.Cause }

// ParseHostInfo decodes `limactl info` output.
func ParseHostInfo(r io.Reader) (HostInfo, error) {
	var info HostInfo

	err := json.NewDecoder(r).Decode(&info)
	if err != nil {
		return HostInfo{}, fmt.Errorf("parsing limactl info output: %w", err)
	}

	if info.Version == "" {
		return HostInfo{}, ErrMissingVersionField
	}

	return info, nil
}

// CreateInstance errors.
var (
	// ErrCreateInstanceRequiresConfig is returned when CreateInstance is called
	// without an InstanceConfig and a configured ConfigRouter.
	ErrCreateInstanceRequiresConfig = errors.New("CreateInstance requires InstanceConfig")
)
