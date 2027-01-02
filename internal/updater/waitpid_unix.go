//go:build !windows

package updater

import (
	"os/exec"
	"syscall"
	"time"
)

// waitExit polls until pid no longer exists or timeout.
func waitExit(pid int, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if err := syscall.Kill(pid, 0); err != nil {
			return nil
		}
		time.Sleep(250 * time.Millisecond)
	}
	return errTimeout
}

// detach sets cmd into its own process group so it outlives us.
func detach(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
}
