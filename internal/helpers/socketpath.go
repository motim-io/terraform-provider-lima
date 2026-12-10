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

// SocketPathExcess returns how many characters Lima's SSH socket path
// (<home>/<name>/ssh.sock.<random>) must be shortened by to fit inside
// UnixPathMax, or a non-positive value when it already fits. A path exactly
// at the limit must be shortened by 1. An empty home falls back to ~/.lima,
// as Lima treats an unset LIMA_HOME. A leading "~" or "~/..." in home
// expands to the real home directory; "~user" and any other form stays
// literal — Lima does not expand them. The home is then resolved exactly as
// Lima's LimaDir does — made absolute, then symlink-resolved when it exists —
// so a relative or symlinked LIMA_HOME measures the same budget Lima sees.
func SocketPathExcess(home, name string) int {
	// An empty home means "unset", exactly as Lima treats an empty
	// LIMA_HOME: fall back to ~/.lima (Lima's dirnames.DotLima). Callers
	// resolve the default before reaching the guard; this mirrors Lima for
	// direct callers and tests.
	if home == "" {
		homeDir, err := os.UserHomeDir()
		if err == nil {
			home = filepath.Join(homeDir, ".lima")
		}
	}

	// Expand "~" and "~/..." to the real home directory. "~user" and any
	// other form is treated as a literal path — Lima does not expand them.
	if home == "~" || strings.HasPrefix(home, "~/") {
		expanded, err := os.UserHomeDir()
		if err == nil {
			home = filepath.Join(expanded, strings.TrimPrefix(home, "~"))
		}
	}

	// Mirror Lima's LimaDir resolution: filepath.Abs first, then
	// EvalSymlinks. Lima returns the absolute path untouched when the home
	// directory does not exist, and EvalSymlinks fails the same way here, so
	// the best-effort fallback below reproduces Lima's behavior for both
	// cases: a relative home resolves against the working directory and a
	// symlinked home (e.g. /tmp on macOS, a symlink to /private/tmp)
	// measures its resolved target. If EvalSymlinks fails on an existing
	// home (e.g. permissions), Lima errors out; this keeps the absolute
	// path instead — a best-effort divergence.
	abs, err := filepath.Abs(home)
	if err == nil {
		home = abs
	}

	resolved, err := filepath.EvalSymlinks(home)
	if err == nil {
		home = resolved
	}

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
