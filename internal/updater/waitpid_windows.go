//go:build windows

package updater

import (
	"os/exec"
	"syscall"
	"time"
)

const processQueryLimitedInformation = 0x1000

// waitExit polls until the process pid no longer exists or timeout.
func waitExit(pid int, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		h, err := syscall.OpenProcess(processQueryLimitedInformation, false, uint32(pid))
		if err != nil {
			return nil // process gone
		}
		var code uint32
		err = syscall.GetExitCodeProcess(h, &code)
		syscall.CloseHandle(h)
		if err != nil || code != 259 { // STILL_ACTIVE
			return nil
		}
		time.Sleep(250 * time.Millisecond)
	}
	return errTimeout
}

// detach makes cmd not share our console/handles so it outlives us.
func detach(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{
		CreationFlags: 0x00000008 | 0x00000200, // DETACHED_PROCESS | CREATE_NEW_PROCESS_GROUP
	}
}
