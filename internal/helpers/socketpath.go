package helpers

import (
	"os"
	"path/filepath"
	"strings"
)

// Socket-path budget constants. Lima places each instance's SSH socket at
// <LIMA_HOME>/<name>/ssh.sock.<random>, and the path must fit inside
// UnixPathMax. The lima library guards this at apply time and the provider
// checks it at plan time; both share this one implementation.
const (
	// SSHSockSuffix is the fixed prefix of Lima's SSH socket filename; Lima
	// appends SSHSockRandomLen random characters to it. The path separators
	// come from the join below, so the constant carries no leading slash —
	// matching Lima's own LongestSock ("ssh.sock." + random).
	SSHSockSuffix = "ssh.sock."

	// SSHSockRandomLen is the length of the random suffix appended to
	// Lima's SSH socket path (e.g. ssh.sock.1a2b3c4d5e6f7g8h).
	SSHSockRandomLen = 16

	// UnixPathMax is the macOS limit for Unix socket paths.
	UnixPathMax = 104
)

// ResolveHome resolves home the way Lima's LimaDir does, with one
// deliberate convenience divergence (tilde expansion, listed under
// divergences below), so a budget measured against it is the budget Lima
// itself measures for every non-tilde home:
//
//   - An empty home falls back to ~/.lima, as Lima treats an unset
//     LIMA_HOME (Lima's dirnames.DotLima).
//   - filepath.Abs makes the home absolute (Lima applies it to every home).
//   - filepath.EvalSymlinks resolves symlinks when the home exists (e.g.
//     /tmp on macOS is a symlink to /private/tmp). Lima returns the
//     absolute path untouched when the home directory does not exist, and
//     EvalSymlinks fails the same way here, so a missing home keeps its
//     absolute form.
//
// Divergences from Lima:
//
//   - Tilde expansion is a deliberate convenience, not Lima behavior. Lima
//     treats every tilde form literally — LIMA_HOME="~/lima" resolves
//     against the working directory — while this expands a leading "~" or
//     "~/..." to the real home directory. "~user" and any other form stays
//     literal, as in Lima. The provider passes lima_home through
//     unexpanded, so a "~/..." config reaches the guard verbatim and the
//     guard measures the expanded home, which may differ from Lima's
//     budget for that input.
//   - Best-effort degradation, effectively unreachable: Lima errors out
//     when os.UserHomeDir fails on an empty home or when filepath.Abs fails
//     (Getwd error); this keeps the empty home (which then resolves to the
//     absolute working directory) or the relative path instead, because a
//     plan-time check should report a budget rather than fail on
//     environment quirks. EvalSymlinks failing on an existing home (e.g.
//     permissions) likewise keeps the absolute path where Lima would error.
func ResolveHome(home string) string {
	// An empty home means "unset", exactly as Lima treats an empty
	// LIMA_HOME: fall back to ~/.lima. Callers resolve the default before
	// reaching the guard; this mirrors Lima for direct callers and tests.
	if home == "" {
		homeDir, err := os.UserHomeDir()
		if err == nil {
			home = filepath.Join(homeDir, ".lima")
		}
	}

	// Expand "~" and "~/..." to the real home directory — a deliberate
	// convenience divergence: Lima treats every tilde form literally.
	// "~user" and any other form stays literal, as in Lima.
	if home == "~" || strings.HasPrefix(home, "~/") {
		expanded, err := os.UserHomeDir()
		if err == nil {
			home = filepath.Join(expanded, strings.TrimPrefix(home, "~"))
		}
	}

	// Mirror Lima's LimaDir resolution: filepath.Abs first, then
	// EvalSymlinks. A relative home resolves against the working directory
	// and a symlinked home (e.g. /tmp on macOS) measures its resolved
	// target; a missing home keeps its absolute form because EvalSymlinks
	// fails on it, exactly as Lima's Stat/EvalSymlinks pair does.
	abs, err := filepath.Abs(home)
	if err == nil {
		home = abs
	}

	resolved, err := filepath.EvalSymlinks(home)
	if err == nil {
		home = resolved
	}

	return home
}

// SocketPathExcess returns how many characters Lima's SSH socket path
// (<home>/<name>/ssh.sock.<random>) must be shortened by to fit inside
// UnixPathMax, or a non-positive value when it already fits. A path exactly
// at the limit must be shortened by 1. The home is resolved by ResolveHome
// (Lima's LimaDir resolution plus a tilde-expansion convenience), so a
// relative or symlinked LIMA_HOME measures the same budget Lima sees.
func SocketPathExcess(home, name string) int {
	home = ResolveHome(home)

	// Mirror Lima's own measurement: Lima checks
	// len(filepath.Join(instDir, filenames.LongestSock)) where
	// instDir = filepath.Join(limaDir, name) and LongestSock is "ssh.sock."
	// + 16 random characters. filepath.Join cleans the path — dropping empty
	// elements, collapsing repeated slashes, removing trailing slashes and
	// "." segments — so a home like "/lima/" or "/li//ma" measures the same
	// as its cleaned form, exactly as Lima sees it. Raw concatenation (what
	// this replaced) counted those separators literally.
	sock := SSHSockSuffix + strings.Repeat("0", SSHSockRandomLen)
	instDir := filepath.Join(home, name)
	total := len(filepath.Join(instDir, sock))

	if total >= UnixPathMax {
		return total - UnixPathMax + 1
	}

	return 0
}
