//go:build !windows

// Package service contains OS service integration for rdd-daemon:
// Windows Service (x/sys/windows/svc), systemd unit, launchd plist.
package service

import (
	"context"
	"errors"
)

// Name is the service name (systemd unit / launchd label).
const Name = "anducore-rdd"

// IsService is always false outside Windows (systemd/launchd detection TODO).
func IsService() bool { return false }

// Run is not supported outside Windows yet.
func Run(serve func(ctx context.Context) error) error {
	return errors.New("service: run not supported on this OS yet (use systemd/launchd unit)")
}

// Install is not supported outside Windows yet.
func Install() error { return errors.New("service: install not supported on this OS yet") }

// Remove is not supported outside Windows yet.
func Remove() error { return errors.New("service: remove not supported on this OS yet") }
