//go:build windows

package ipc

import (
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"time"
)

// spawnDaemon starts `rdd-daemon serve` detached from the console.
func spawnDaemon() error {
	exe := findDaemonExe()
	if exe == "" {
		return ErrDaemonNotRunning
	}
	cmd := exec.Command(exe, "serve")
	cmd.SysProcAttr = &syscall.SysProcAttr{
		CreationFlags: 0x00000008 | 0x00000200, // DETACHED_PROCESS | CREATE_NEW_PROCESS_GROUP
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	return cmd.Process.Release()
}

// findDaemonExe locates rdd-daemon next to the current executable or on PATH.
func findDaemonExe() string {
	if self, err := os.Executable(); err == nil {
		sibling := filepath.Join(filepath.Dir(self), "rdd-daemon.exe")
		if _, err := os.Stat(sibling); err == nil {
			return sibling
		}
	}
	if p, err := exec.LookPath("rdd-daemon.exe"); err == nil {
		return p
	}
	return ""
}

// waitForDaemon polls for daemon.json until it appears or timeout hits.
func waitForDaemon(timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if _, err := Dial(); err == nil {
			return nil
		}
		time.Sleep(150 * time.Millisecond)
	}
	return ErrDaemonNotRunning
}
