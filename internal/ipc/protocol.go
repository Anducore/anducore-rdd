// Package ipc implements the authenticated local channel between
// clients (CLI/GUI, per-user) and rdd-daemon (system service).
// Loopback HTTP on 127.0.0.1 + random bearer token in daemon.json.
package ipc

import "github.com/Superard/anducore-rdd/internal/mount"

// DaemonInfo is written to daemon.json while the daemon runs;
// clients read it to find the address and token.
type DaemonInfo struct {
	Addr    string `json:"addr"`
	Token   string `json:"token"`
	PID     int    `json:"pid"`
	Version string `json:"version"`
}

// MountRequest asks the daemon to mount a remote or saved connection.
type MountRequest struct {
	ID          string `json:"id,omitempty"`
	Remote      string `json:"remote,omitempty"`     // raw rclone remote spec
	Connection  string `json:"connection,omitempty"` // saved profile name
	MountPoint  string `json:"mountpoint"`
	VolumeName  string `json:"volume_name,omitempty"`
	ReadOnly    bool   `json:"read_only,omitempty"`
	NetworkMode bool   `json:"network_mode,omitempty"`
	CacheMode   string `json:"cache_mode,omitempty"`
}

// MountResponse returns the created mount.
type MountResponse struct {
	Mount mount.Info `json:"mount"`
}

// StatusResponse describes daemon health and mounts.
type StatusResponse struct {
	Version string       `json:"version"`
	PID     int          `json:"pid"`
	Mounts  []mount.Info `json:"mounts"`
}

// ConnectionRequest creates/updates a saved connection profile.
// Secrets are plaintext ONLY over loopback; stored in the OS vault.
type ConnectionRequest struct {
	Type    string            `json:"type"`
	Root    string            `json:"root,omitempty"`
	Options map[string]string `json:"options,omitempty"`
	Secrets map[string]string `json:"secrets,omitempty"`
}

// ConnectionResponse is the redacted view of a profile.
type ConnectionResponse struct {
	Name    string            `json:"name"`
	Type    string            `json:"type"`
	Root    string            `json:"root,omitempty"`
	Options map[string]string `json:"options,omitempty"`
	Secrets map[string]bool   `json:"secrets,omitempty"`
}

// ErrorResponse is the JSON error body.
type ErrorResponse struct {
	Error string `json:"error"`
}
