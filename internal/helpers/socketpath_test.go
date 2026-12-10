package helpers_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/motim/terraform-provider-lima/internal/helpers"
)

// socketPathTestInst is a short instance name used across these tests.
const socketPathTestInst = "inst-1"

// socketPathNameAtLimit is the instance name length that puts the socket path
// exactly at helpers.UnixPathMax for the "/lima" test home: 5 + 1 + 72 + 1 +
// 9 + 16 = 104.
const socketPathNameAtLimit = 72

// socketPathNameUnderLimit is one character under the limit (total = 103).
const socketPathNameUnderLimit = 71

// socketPathExcessTests returns the SocketPathExcess cases: they mirror the
// apply-time validation cases in internal/lima, plus the >= boundary from
// both sides.
func socketPathExcessTests() []struct {
	name string
	home string
	inst string
} {
	return []struct {
		name string
		home string
		inst string
	}{
		{
			name: "short home short name",
			home: "/Users/dev/.lima",
			inst: socketPathTestInst,
		},
		{
			name: "empty home",
			home: "",
			inst: socketPathTestInst,
		},
		{
			name: "very long home path",
			home: "/Users/dev/some/very/long/path/to/lima/home/directory",
			inst: socketPathTestInst,
		},
		{
			name: "exactly at the limit",
			home: "/lima",
			inst: strings.Repeat("n", socketPathNameAtLimit),
		},
		{
			name: "one under the limit",
			home: "/lima",
			inst: strings.Repeat("n", socketPathNameUnderLimit),
		},
		{
			name: "extremely long home path",
			home: strings.Repeat("/segment", 20),
			inst: "this-is-a-very-long-instance-name",
		},
		{
			name: "extremely long instance name",
			home: "/Users/dev/.lima",
			inst: strings.Repeat("x", 90),
		},
		{
			name: "literal tilde-user home",
			home: "~user/" + strings.Repeat("segment/", 12),
			inst: strings.Repeat("x", 90),
		},
	}
}

// TestSocketPathExcess pins the shared socket-path budget contract: how many
// characters Lima's SSH socket path (<home>/<name>/ssh.sock.<random>) exceeds
// UNIX_PATH_MAX by, or zero when it fits. The lima library's apply-time guard
// and the provider's plan-time check share this one implementation, so the
// cases mirror the apply-time validation tests.
func TestSocketPathExcess(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	for _, testCase := range socketPathExcessTests() {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			total := len(testCase.home) + 1 + len(testCase.inst) +
				1 + len(helpers.SSHSockSuffix) + helpers.SSHSockRandomLen

			want := 0
			if total >= helpers.UnixPathMax {
				want = total - helpers.UnixPathMax + 1
			}

			got := helpers.SocketPathExcess(testCase.home, testCase.inst)
			if got != want {
				t.Errorf("SocketPathExcess(%q, %q) = %d, want %d", testCase.home, testCase.inst, got, want)
			}
		})
	}
}

// TestSocketPathExcessHomeExpansion pins the ~ expansion: a leading "~" or
// "~/..." expands to the real home directory — "~" alone to the home itself,
// "~/x" under it — while "~user" stays literal (Lima does not expand it).
func TestSocketPathExcessHomeExpansion(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	homeDir, err := os.UserHomeDir()
	if err != nil {
		t.Fatalf("UserHomeDir() error = %v", err)
	}

	// A short name under "~" and "~/x" fits: the expansion resolves to the
	// real home directory without error.
	for _, home := range []string{"~", "~/x"} {
		if got := helpers.SocketPathExcess(home, socketPathTestInst); got > 0 {
			t.Errorf("SocketPathExcess(%q, %q) = %d, want non-positive", home, socketPathTestInst, got)
		}
	}

	// The expanded form and the literal expanded path agree: "~/x" and
	// "<homeDir>/x" produce the same excess for the same name.
	longName := strings.Repeat("x", 90)
	expandedHome := filepath.Join(homeDir, "x")

	tildeExcess := helpers.SocketPathExcess("~/x", longName)
	literalExcess := helpers.SocketPathExcess(expandedHome, longName)

	if tildeExcess != literalExcess {
		t.Errorf("SocketPathExcess(~/x, long name) = %d, want %d (same as %q)",
			tildeExcess, literalExcess, expandedHome)
	}

	// A long name under "~/": the expanded home counts toward the budget, so
	// the excess is positive even though the literal home is tiny.
	if got := helpers.SocketPathExcess("~/", longName); got <= 0 {
		t.Errorf("SocketPathExcess(~/, long name) = %d, want positive", got)
	}
}
