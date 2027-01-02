// Command rdd-tray is the system-tray companion for rdd-daemon:
// shows daemon status, active mounts, an update indicator and lets the
// user apply the update, open the data folder or stop the daemon.
package main

import (
	_ "embed"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"github.com/getlantern/systray"

	"github.com/anducore/anducore-rdd/internal/config"
	"github.com/anducore/anducore-rdd/internal/ipc"
	"github.com/anducore/anducore-rdd/internal/version"
)

//go:embed icon.ico
var iconData []byte

func main() {
	log.SetFlags(0)
	systray.Run(onReady, func() {})
}

func onReady() {
	systray.SetIcon(iconData)
	systray.SetTooltip("Remote Data Drive")

	mTitle := systray.AddMenuItem("Remote Data Drive", "")
	mTitle.Disable()
	mStatus := systray.AddMenuItem("Daemon: …", "")
	mStatus.Disable()

	mMounts := systray.AddMenuItem("Mounts (0)", "Active mounts — click one to unmount")
	mountItems := map[string]*systray.MenuItem{}

	mUpdate := systray.AddMenuItem("Update available", "Download and install the new version")
	mUpdate.Hide()

	systray.AddSeparator()
	mData := systray.AddMenuItem("Open data folder", "Connections, mounts, settings")
	mStop := systray.AddMenuItem("Stop daemon", "Unmount everything and stop the daemon")
	mQuit := systray.AddMenuItem("Quit tray", "Close this indicator (daemon keeps running)")

	// status poll loop
	go func() {
		var c *ipc.Client
		for {
			var err error
			c, err = ipc.DialOrSpawn()
			if err != nil {
				mStatus.SetTitle("Daemon: stopped")
				mTitle.SetTitle("Remote Data Drive v" + version.Version)
				mMounts.SetTitle("Mounts (0)")
				mUpdate.Hide()
				time.Sleep(4 * time.Second)
				continue
			}
			st, err := c.Status()
			if err != nil {
				mStatus.SetTitle("Daemon: unreachable")
				time.Sleep(4 * time.Second)
				continue
			}
			mTitle.SetTitle("Remote Data Drive v" + st.Version)
			mStatus.SetTitle(fmt.Sprintf("Daemon: running (pid %d)", st.PID))
			mMounts.SetTitle(fmt.Sprintf("Mounts (%d)", len(st.Mounts)))

			seen := map[string]bool{}
			for _, m := range st.Mounts {
				seen[m.ID] = true
				it, ok := mountItems[m.ID]
				if !ok {
					it = mMounts.AddSubMenuItem(
						fmt.Sprintf("%s  →  %s", m.MountPoint, m.Remote),
						"Unmount "+m.MountPoint)
					mountItems[m.ID] = it
					go unmountOnClick(it, m.ID)
				}
				it.Show()
			}
			for id, it := range mountItems {
				if !seen[id] {
					it.Hide()
				}
			}

			if st.Update != nil && st.Update.Available {
				mUpdate.SetTitle(fmt.Sprintf("Update available: v%s", st.Update.Latest))
				mUpdate.Show()
			} else {
				mUpdate.Hide()
			}
			time.Sleep(4 * time.Second)
		}
	}()

	go func() {
		for range mUpdate.ClickedCh {
			if c, err := ipc.DialOrSpawn(); err == nil {
				mUpdate.SetTitle("Updating…")
				mUpdate.Disable()
				if err := c.ApplyUpdate(); err != nil {
					mUpdate.SetTitle("Update failed — " + err.Error())
				} else {
					mUpdate.Hide()
				}
				mUpdate.Enable()
			}
		}
	}()

	go func() {
		for range mData.ClickedCh {
			if dir, err := config.Dir(); err == nil {
				exec.Command("explorer", dir).Start()
			}
		}
	}()

	go func() {
		for range mStop.ClickedCh {
			if c, err := ipc.Dial(); err == nil {
				if st, err := c.Status(); err == nil {
					for _, m := range st.Mounts {
						c.Unmount(m.ID)
					}
				}
			}
			killDaemon()
		}
	}()

	go func() {
		for range mQuit.ClickedCh {
			systray.Quit()
		}
	}()
}

func unmountOnClick(it *systray.MenuItem, id string) {
	for range it.ClickedCh {
		if c, err := ipc.DialOrSpawn(); err == nil {
			c.Unmount(id)
		}
	}
}

// killDaemon terminates rdd-daemon.exe (the daemon has no IPC shutdown
// endpoint yet — taskkill is the pragmatic per-user stop).
func killDaemon() {
	self := filepath.Base(os.Args[0])
	_ = self
	exec.Command("taskkill", "/IM", "rdd-daemon.exe", "/F").Run()
}
