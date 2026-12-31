// Package mount abstracts the OS filesystem-mount backend:
// WinFsp (Windows), libfuse3 (Linux), macFUSE or FUSE-T (macOS).
// It exposes one MountManager API used by the daemon.
package mount
