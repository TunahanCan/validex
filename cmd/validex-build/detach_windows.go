//go:build windows

package main

import (
	"os"
	"os/exec"
	"syscall"
)

const (
	winDetachedProcess         = 0x00000008
	winCreateNoWindow          = 0x08000000
	winProcessQueryLimitedInfo = 0x1000
	winStillActive             = 259
)

// configureDetachedProcess starts the background server without allocating a
// console window or wrapping through cmd.exe/powershell.exe (EDR-friendly).
func configureDetachedProcess(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{
		CreationFlags: winDetachedProcess | winCreateNoWindow,
	}
}

// isProcessAlive checks whether a Windows PID is still active using
// PROCESS_QUERY_LIMITED_INFORMATION (works for standard non-admin users)
// and closes the process handle immediately to prevent leaks.
func isProcessAlive(pid int) bool {
	if pid <= 0 {
		return false
	}
	handle, err := syscall.OpenProcess(winProcessQueryLimitedInfo, false, uint32(pid))
	if err != nil {
		return false
	}
	defer syscall.CloseHandle(handle)

	var exitCode uint32
	if err := syscall.GetExitCodeProcess(handle, &exitCode); err != nil {
		return false
	}
	return exitCode == winStillActive
}

func terminateProcessFallback(pid int) {
	if pid <= 0 {
		return
	}
	if proc, err := os.FindProcess(pid); err == nil && proc != nil {
		_ = proc.Kill()
		_ = proc.Release()
	}
}
