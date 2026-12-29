//go:build windows

package main

import (
	"os"
	"os/exec"
	"strconv"
	"syscall"
)

// setupProcess starts the command in a new process group; on timeout the
// whole process tree is killed with taskkill.
func setupProcess(c *exec.Cmd) {
	c.SysProcAttr = &syscall.SysProcAttr{CreationFlags: syscall.CREATE_NEW_PROCESS_GROUP}
	c.Cancel = func() error {
		if c.Process == nil {
			return nil
		}
		kill := exec.Command("taskkill", "/T", "/F", "/PID", strconv.Itoa(c.Process.Pid))
		if err := kill.Run(); err != nil {
			return c.Process.Kill()
		}
		return nil
	}
}

// isAlive says if a process is still running. In doubt, it is.
func isAlive(pid int) bool {
	const queryLimitedInformation, stillActive = 0x1000, 259
	h, err := syscall.OpenProcess(queryLimitedInformation, false, uint32(pid))
	if err != nil {
		return err != syscall.Errno(87) // ERROR_INVALID_PARAMETER: there is none
	}
	defer syscall.CloseHandle(h)
	var code uint32
	return syscall.GetExitCodeProcess(h, &code) != nil || code == stillActive
}

// isNull: what is written to f is lost, as with > NUL. os.SameFile can't tell:
// for it NUL, a pipe and the console are all the same file.
func isNull(f *os.File) bool {
	h := syscall.Handle(f.Fd())
	if kind, err := syscall.GetFileType(h); err != nil || kind != syscall.FILE_TYPE_CHAR {
		return false
	}
	var mode uint32
	return syscall.GetConsoleMode(h, &mode) != nil
}
