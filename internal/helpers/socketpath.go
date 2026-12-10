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
	// are added by the formula below, so the constant carries no leading
	// slash — matching Lima's own LongestSock ("ssh.sock." + random).
	SSHSockSuffix = "ssh.sock."

	// SSHSockRandomLen is the length of the random suffix appended to
	// Lima's SSH socket path (e.g. ssh.sock.1a2b3c4d5e6f7g8h).
	SSHSockRandomLen = 16

	// UnixPathMax is the macOS limit for Unix socket paths.
	UnixPathMax = 104
)

// SocketPathExcess returns how many characters Lima's SSH socket path
// (<home>/<name>/ssh.sock.<random>) exceeds UnixPathMax by, or a non-positive
// value when it fits. A leading "~" or "~/..." in home expands to the real
// home directory; "~user" and any other form stays literal — Lima does not
// expand them.
func SocketPathExcess(home, name string) int {
	// Expand "~" and "~/..." to the real home directory. "~user" and any
	// other form is treated as a literal path — Lima does not expand them.
	if home == "~" || strings.HasPrefix(home, "~/") {
		expanded, err := os.UserHomeDir()
		if err == nil {
			home = filepath.Join(expanded, strings.TrimPrefix(home, "~"))
		}
	}

	// The path is: <LIMA_HOME>/<name>/ssh.sock.<random>
	// Counting characters: home + "/" + name + "/" + SSHSockSuffix (no
	// leading slash) + random(16) — exactly Lima's own path length.
	total := len(home) + 1 + len(name) + 1 + len(SSHSockSuffix) + SSHSockRandomLen
	if total >= UnixPathMax {
		return total - UnixPathMax + 1
	}

	return 0
}
