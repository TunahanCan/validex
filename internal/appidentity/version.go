package appidentity

import (
	_ "embed"
	"strings"
)

//go:embed VERSION
var embeddedVersion string

// DefaultVersion returns the single canonical version stored in
// internal/appidentity/VERSION. Update that file to bump the release version
// across the Makefile, desktop/server/CLI binaries, packages, and frontend.
func DefaultVersion() string {
	v := strings.TrimSpace(embeddedVersion)
	if v == "" {
		return "0.0.0-dev"
	}
	return v
}

// CurrentVersion returns the linker-stamped Version when provided via -ldflags,
// falling back to DefaultVersion().
func CurrentVersion() string {
	if v := strings.TrimSpace(Version); v != "" && v != "development" {
		return v
	}
	return DefaultVersion()
}
