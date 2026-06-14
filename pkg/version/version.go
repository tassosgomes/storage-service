// Package version provides build-time version information.
package version

import "runtime"

var (
	// Version is set via ldflags during build.
	Version = "dev"
	// GitCommit is set via ldflags during build.
	GitCommit = "none"
	// BuildTime is set via ldflags during build.
	BuildTime = "unknown"
)

// Info returns version information as a map.
func Info() map[string]string {
	return map[string]string{
		"version":    Version,
		"git_commit": GitCommit,
		"build_time": BuildTime,
		"go_version": runtime.Version(),
		"os":         runtime.GOOS,
		"arch":       runtime.GOARCH,
	}
}
