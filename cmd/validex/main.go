// Package main is the single entrypoint for Validex desktop and server builds.
//
// Build modes (controlled by Go build tags):
//   - Default (`!serveronly`): Full Wails v3 native desktop app (desktop_wails.go)
//     with embedded TypeScript UI, OS WebView, native dialogs/menus, and optional
//     `--server` CLI mode.
//   - Headless (`-tags serveronly`): Zero-CGo, zero-WebView, zero-DLL pure-Go
//     loopback server (desktop_headless.go) for locked-down corporate PCs.
//
// Startup sequence:
//  1. Handle standalone identity flags (`--version`, `--identity`).
//  2. Resolve standard vs. portable data directory (falling back to local
//     `ValidexData/` if OS config directories are restricted).
//  3. Launch either loopback HTTP server mode or the native Wails desktop shell.
package main

import (
	"log"
	"os"
	"path/filepath"
	"runtime"
	"time"

	"validex/internal/appidentity"
	"validex/internal/canbridge"
	"validex/internal/updater"
)

func main() {
	startedAt := time.Now()
	updater.CleanupOldBinary()
	if handled, exitCode := appidentity.HandleCommand(os.Args[1:], appidentity.Desktop, startedAt, os.Stdout, os.Stderr); handled {
		os.Exit(exitCode)
	}

	exePath, _ := os.Executable()
	portableCfg, err := resolvePortableConfig(os.Args[1:], exePath, os.Getenv, runtime.GOOS)
	if err != nil {
		log.Fatalf("validex: resolve data directory: %v", err)
	}
	if !portableCfg.Portable && portableCfg.Reason == "default" {
		if savedDir, ok := canbridge.ResolveSavedDataDir(); ok {
			portableCfg.DataDir = savedDir
			portableCfg.Reason = "saved-config"
		}
	}
	if err := applyPortableEnv(portableCfg); err != nil {
		// On locked-down corporate PCs where %APPDATA% or UserConfigDir may be
		// restricted, gracefully fall back to a local ValidexData folder next to
		// the executable rather than failing startup.
		launchDir := resolvePortableLaunchDir(exePath, runtime.GOOS)
		if !portableCfg.Portable && launchDir != "" {
			fallback := portableConfig{
				Portable: true,
				DataDir:  filepath.Join(launchDir, portableDirName),
				Reason:   "fallback-local",
			}
			if fallbackErr := applyPortableEnv(fallback); fallbackErr == nil {
				portableCfg = fallback
				err = nil
			}
		}
		if err != nil {
			log.Fatalf("validex: prepare data directory: %v", err)
		}
	}

	serverCfg, err := parseServerConfig(os.Args[1:])
	if err != nil {
		log.Fatalf("validex: %v", err)
	}
	if serverCfg.Enabled {
		if err := runServerMode(serverCfg, portableCfg, os.Stdout); err != nil {
			log.Fatalf("validex server: %v", err)
		}
		return
	}

	runDesktopApp(portableCfg)
}
