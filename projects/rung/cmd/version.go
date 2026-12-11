// Package cmd holds the rung command line.
package cmd

const programName = "rung"

// Build metadata, set at link time with -ldflags -X.
var (
	Version   = "dev"
	GitCommit = "unknown"
	BuildDate = "unknown"
)

// VersionLine is the line printed by --version.
func VersionLine() string {
	return programName + " " + Version
}
