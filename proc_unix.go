//go:build !windows

package main

import (
	"os"
	"os/exec"
	"syscall"
)

// setupProcess puts the command in its own process group so a timeout kills
// the command and everything it started.
func setupProcess(c *exec.Cmd) {
	c.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	c.Cancel = func() error {
		if c.Process != nil {
			return syscall.Kill(-c.Process.Pid, syscall.SIGKILL)
		}
		return nil
	}
}

// isAlive says if a process is still running, whoever it belongs to.
func isAlive(pid int) bool {
	err := syscall.Kill(pid, 0)
	return err == nil || err == syscall.EPERM
}

// isNull: what is written to f is lost, as with > /dev/null.
func isNull(f *os.File) bool {
	a, err := f.Stat()
	if err != nil {
		return false
	}
	b, err := os.Stat(os.DevNull)
	return err == nil && os.SameFile(a, b)
}
