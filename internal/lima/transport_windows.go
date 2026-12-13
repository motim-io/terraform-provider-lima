//go:build windows

package lima

import "syscall"

// newSysProcAttr isolates the child from the console's Ctrl+C events — the
// Windows analogue of the Unix Setsid detachment. The child's stdin is an
// explicit pipe (never the terminal), so terminal reads are already
// impossible; process-group isolation covers signal propagation.
func newSysProcAttr() *syscall.SysProcAttr {
	return &syscall.SysProcAttr{CreationFlags: syscall.CREATE_NEW_PROCESS_GROUP}
}
