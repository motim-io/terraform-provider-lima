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

// socketPathTestHome is a short home path used by the boundary cases: 5
// chars, so the boundary trio's totals read off easily.
const socketPathTestHome = "/lima"

// socketPathNameOverLimit is the instance name length that puts the socket
// path one character over helpers.UnixPathMax for the "/lima" test home:
// 5 + 1 + 73 + 1 + 9 + 16 = 105.
const socketPathNameOverLimit = 73

// socketPathNameAtLimit is the instance name length that puts the socket path
// exactly at helpers.UnixPathMax for the "/lima" test home: 5 + 1 + 72 + 1 +
// 9 + 16 = 104. The check rejects total >= UnixPathMax, so this name still
// fails.
const socketPathNameAtLimit = 72

// socketPathNameUnderLimit is the instance name length that puts the socket
// path one character under helpers.UnixPathMax for the "/lima" test home:
// 5 + 1 + 71 + 1 + 9 + 16 = 103. This name fits.
const socketPathNameUnderLimit = 71

// socketPathExcessTests returns the SocketPathExcess cases: they mirror the
// apply-time validation cases in internal/lima, plus the boundary trio — one
// under the limit (fits), exactly at UnixPathMax (the first rejected value),
// and one over it.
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
			name: "one under the limit",
			home: socketPathTestHome,
			inst: strings.Repeat("n", socketPathNameUnderLimit),
		},
		{
			name: "one over the limit",
			home: socketPathTestHome,
			inst: strings.Repeat("n", socketPathNameOverLimit),
		},
		{
			name: "exactly at the limit",
			home: socketPathTestHome,
			inst: strings.Repeat("n", socketPathNameAtLimit),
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

// socketPathWantExcess computes the expected SocketPathExcess for (home,
// inst) by mirroring Lima's own measurement: Lima checks
// len(filepath.Join(instDir, LongestSock)) where instDir =
// filepath.Join(limaDir, name) and LongestSock is "ssh.sock." + 16 random
// characters, against UnixPathMax. filepath.Join cleans the path, so the
// oracle builds the cleaned join rather than raw arithmetic (which
// over-measures non-canonical homes: trailing slashes, repeated slashes,
// "." segments).
func socketPathWantExcess(home, inst string) int {
	sock := helpers.SSHSockSuffix + strings.Repeat("0", helpers.SSHSockRandomLen)
	total := len(filepath.Join(filepath.Join(home, inst), sock))

	if total >= helpers.UnixPathMax {
		return total - helpers.UnixPathMax + 1
	}

	return 0
}

// TestSocketPathExcess pins the shared socket-path budget contract: how many
// characters Lima's SSH socket path must be shortened by to fit inside
// UNIX_PATH_MAX, or zero when it fits. The lima library's apply-time guard
// and the provider's plan-time check share this one implementation, so the
// cases mirror the apply-time validation tests.
func TestSocketPathExcess(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	for _, testCase := range socketPathExcessTests() {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			want := socketPathWantExcess(testCase.home, testCase.inst)
			got := helpers.SocketPathExcess(testCase.home, testCase.inst)

			if got != want {
				t.Errorf("SocketPathExcess(%q, %q) = %d, want %d", testCase.home, testCase.inst, got, want)
			}
		})
	}
}

// TestSocketPathExcessNonCanonicalHomes pins that filepath.Join cleans the
// home exactly as Lima does: a trailing slash, a repeated slash, or a "."
// segment must not change the measured budget. Each name below totals 104
// under raw arithmetic (the first rejected value) but fits under Lima's
// cleaned measurement.
func TestSocketPathExcessNonCanonicalHomes(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tests := []struct {
		name string
		home string
		inst string
	}{
		{
			name: "home with trailing slash",
			home: "/lima/",
			inst: strings.Repeat("n", 71),
		},
		{
			name: "home with repeated slash",
			home: "/li//ma",
			inst: strings.Repeat("n", 70),
		},
		{
			name: "home with dot segment",
			home: "/li/ma/.",
			inst: strings.Repeat("n", 69),
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			want := socketPathWantExcess(testCase.home, testCase.inst)
			got := helpers.SocketPathExcess(testCase.home, testCase.inst)

			if got != want {
				t.Errorf("SocketPathExcess(%q, %q) = %d, want %d", testCase.home, testCase.inst, got, want)
			}
		})
	}
}

// TestSocketPathConstants pins the literal values of the socket-path budget
// constants: the SSH socket suffix, its random-suffix length, and the macOS
// UNIX path limit. The budget arithmetic in comments and callers derives
// from these values, so pinning them literally prevents comment/code drift
// and makes the constants' contract explicit.
func TestSocketPathConstants(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	if helpers.SSHSockSuffix != "ssh.sock." {
		t.Errorf("SSHSockSuffix = %q, want %q", helpers.SSHSockSuffix, "ssh.sock.")
	}

	if helpers.SSHSockRandomLen != 16 {
		t.Errorf("SSHSockRandomLen = %d, want 16", helpers.SSHSockRandomLen)
	}

	if helpers.UnixPathMax != 104 {
		t.Errorf("UnixPathMax = %d, want 104", helpers.UnixPathMax)
	}
}

// TestSocketPathExcessBoundary pins the >= boundary with hand-computed
// absolute values — not derived from the implementation's constants — so a
// change to the formula or the constants that shifts the boundary fails this
// test. For the "/lima" home (5 chars): total = 5 + 1 + len(name) + 1 + 9 +
// 16 = len(name) + 32, so a 71-char name totals 103 (fits), 72 totals 104
// (the first rejected value, excess 1), and 73 totals 105 (excess 2).
func TestSocketPathExcessBoundary(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	home := socketPathTestHome

	for _, testCase := range []struct {
		nameLen int
		want    int
	}{
		{nameLen: 71, want: 0},
		{nameLen: 72, want: 1},
		{nameLen: 73, want: 2},
	} {
		name := strings.Repeat("n", testCase.nameLen)
		if got := helpers.SocketPathExcess(home, name); got != testCase.want {
			t.Errorf("SocketPathExcess(%q, %d-char name) = %d, want %d",
				home, testCase.nameLen, got, testCase.want)
		}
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
