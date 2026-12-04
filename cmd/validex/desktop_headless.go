//go:build serveronly

package main

import (
	"log"
	"os"
)

// runDesktopApp in a serveronly build starts directly in zero-privilege
// loopback server mode without linking Wails, WebView2, GTK, or any GUI/DLL
// dependencies — ideal for locked-down corporate Windows/Linux/macOS machines.
// When launched interactively (double-clicked without --no-open or --state-file),
// it automatically opens the user's default browser to the allocated local URL.
func runDesktopApp(portableCfg portableConfig) {
	cfg, err := parseServerConfig(os.Args[1:])
	if err != nil {
		log.Fatalf("validex-server: %v", err)
	}
	cfg.Enabled = true
	if !cfg.NoOpen && cfg.StateFile == "" {
		cfg.OpenURL = true
	}
	if err := runServerMode(cfg, portableCfg, os.Stdout); err != nil {
		log.Fatalf("validex-server: %v", err)
	}
}
