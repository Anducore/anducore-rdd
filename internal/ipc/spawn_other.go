//go:build !windows

package ipc

import (
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"time"
)

// spawnDaemon starts `rdd-daemon serve` in its own session.
func spawnDaemon() error {
	exe := findDaemonExe()
	if exe == "" {
		return ErrDaemonNotRunning
	}
	cmd := exec.Command(exe, "serve")
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		return err
	}
	return cmd.Process.Release()
}

func findDaemonExe() string {
	if self, err := os.Executable(); err == nil {
		sibling := filepath.Join(filepath.Dir(self), "rdd-daemon")
		if _, err := os.Stat(sibling); err == nil {
			return sibling
		}
	}
	if p, err := exec.LookPath("rdd-daemon"); err == nil {
		return p
	}
	return ""
}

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
