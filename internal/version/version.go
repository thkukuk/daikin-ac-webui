// Package version holds build-time metadata set via -ldflags.
package version

import "fmt"

// Name and Version are set via -ldflags at build time by meson.build.
var (
	Name    = "daikin-ac-webui"
	Version = "unreleased"
)

// Print writes "<name> <version>" to stdout.
func Print() {
	fmt.Printf("%s %s\n", Name, Version)
}
