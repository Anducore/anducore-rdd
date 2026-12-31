//go:build !windows && !darwin

package config

func systemBase() string { return "/var/lib" }
