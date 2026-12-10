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
// at the limit must be shortened by 1. A leading "~" or "~/..." in home
// expands to the real home directory; "~user" and any other form stays
// literal — Lima does not expand them.
func SocketPathExcess(home, name string) int {
	// Expand "~" and "~/..." to the real home directory. "~user" and any
	// other form is treated as a literal path — Lima does not expand them.
	if home == "~" || strings.HasPrefix(home, "~/") {
		expanded, err := os.UserHomeDir()
		if err == nil {
			home = filepath.Join(expanded, strings.TrimPrefix(home, "~"))
		}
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
