// Package version holds the build version, overridable at link time:
//
//	go build -ldflags "-X github.com/anducore/anducore-rdd/internal/version.Version=1.2.3"
package version

// Version is the semantic version of the build. Dev builds keep the
// -dev suffix so the updater can compare them against releases.
var Version = "0.1.0-dev"
