//go:build windows

// Package service contains OS service integration for rdd-daemon:
// Windows Service (x/sys/windows/svc), systemd unit, launchd plist.
package service

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"golang.org/x/sys/windows/svc"
	"golang.org/x/sys/windows/svc/eventlog"
	"golang.org/x/sys/windows/svc/mgr"
)

// Name is the Windows service name.
const Name = "AnducoreRDD"

// IsService reports whether the process was started by the SCM.
func IsService() bool {
	ok, _ := svc.IsWindowsService()
	return ok
}

// Run runs serve() under the SCM until the service is stopped.
func Run(serve func(ctx context.Context) error) error {
	return svc.Run(Name, &handler{serve: serve})
}

type handler struct {
	serve func(ctx context.Context) error
}

func (h *handler) Execute(args []string, r <-chan svc.ChangeRequest, s chan<- svc.Status) (bool, uint32) {
	s <- svc.Status{State: svc.StartPending}
	ctx, cancel := context.WithCancel(context.Background())
	errCh := make(chan error, 1)
	go func() { errCh <- h.serve(ctx) }()
	s <- svc.Status{State: svc.Running, Accepts: svc.AcceptStop | svc.AcceptShutdown}
	for {
		select {
		case c := <-r:
			switch c.Cmd {
			case svc.Stop, svc.Shutdown:
				s <- svc.Status{State: svc.StopPending}
				cancel()
				return false, 0
			case svc.Interrogate:
				s <- c.CurrentStatus
			}
		case err := <-errCh:
			cancel()
			if err != nil {
				return true, 1
			}
			return false, 0
		}
	}
}

// Install registers the Windows service (auto-start, runs "service run").
func Install() error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	exe, err = filepath.Abs(exe)
	if err != nil {
		return err
	}
	m, err := mgr.Connect()
	if err != nil {
		return fmt.Errorf("connect SCM (run as admin): %w", err)
	}
	defer m.Disconnect()
	s, err := m.CreateService(Name, exe, mgr.Config{
		StartType:   mgr.StartAutomatic,
		DisplayName: "Anducore Remote Data Drive",
		Description: "Mounts remote storage as local drives for all users",
	}, "service", "run")
	if err != nil {
		return fmt.Errorf("create service: %w", err)
	}
	defer s.Close()
	// eventlog registration is best-effort — the SCM still captures exit codes
	_ = eventlog.InstallAsEventCreate(Name, eventlog.Error|eventlog.Warning|eventlog.Info)
	return nil
}

// Remove stops (best-effort) and deletes the Windows service.
func Remove() error {
	m, err := mgr.Connect()
	if err != nil {
		return fmt.Errorf("connect SCM (run as admin): %w", err)
	}
	defer m.Disconnect()
	s, err := m.OpenService(Name)
	if err != nil {
		return fmt.Errorf("open service: %w", err)
	}
	defer s.Close()
	s.Control(svc.Stop) //nolint:errcheck // best-effort stop
	time.Sleep(500 * time.Millisecond)
	if err := s.Delete(); err != nil {
		return err
	}
	return eventlog.Remove(Name)
}
