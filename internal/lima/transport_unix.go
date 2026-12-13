//go:build !windows

package lima

import "syscall"

// newSysProcAttr detaches the child process from the controlling terminal so
// Lima never reads from a terminal (which would hang Terraform). Setsid puts
// the child in a new session with no controlling terminal.
func newSysProcAttr() *syscall.SysProcAttr {
	return &syscall.SysProcAttr{Setsid: true}
}
