package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestResolvePortableConfigModes(t *testing.T) {
	t.Run("cli data-dir wins over everything", func(t *testing.T) {
		tmp := t.TempDir()
		customDir := filepath.Join(tmp, "custom-data")
		cfg, err := resolvePortableConfig(
			[]string{"--data-dir", customDir},
			filepath.Join(tmp, "Validex"),
			func(string) string { return "" },
			"linux",
		)
		if err != nil {
			t.Fatalf("resolvePortableConfig error: %v", err)
		}
		if !cfg.Portable || cfg.DataDir != customDir || cfg.Reason != "cli-data-dir" {
			t.Fatalf("unexpected config: %+v", cfg)
		}
	})

	t.Run("macOS app bundle detects sibling marker", func(t *testing.T) {
		tmp := t.TempDir()
		exe := filepath.Join(tmp, "Validex.app", "Contents", "MacOS", "Validex")
		if err := os.MkdirAll(filepath.Dir(exe), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(tmp, ".validex-portable"), []byte("1\n"), 0o644); err != nil {
			t.Fatal(err)
		}

		cfg, err := resolvePortableConfig(nil, exe, func(string) string { return "" }, "darwin")
		if err != nil {
			t.Fatalf("resolvePortableConfig error: %v", err)
		}
		wantDir := filepath.Join(tmp, portableDirName)
		if !cfg.Portable || cfg.DataDir != wantDir || cfg.Reason != "marker:.validex-portable" {
			t.Fatalf("unexpected config: %+v (want %s)", cfg, wantDir)
		}
	})

	t.Run("sibling ValidexData directory triggers portable mode", func(t *testing.T) {
		tmp := t.TempDir()
		dataDir := filepath.Join(tmp, "ValidexData")
		if err := os.MkdirAll(dataDir, 0o755); err != nil {
			t.Fatal(err)
		}
		cfg, err := resolvePortableConfig(nil, filepath.Join(tmp, "validex.exe"), func(string) string { return "" }, "windows")
		if err != nil {
			t.Fatalf("resolvePortableConfig error: %v", err)
		}
		if !cfg.Portable || cfg.DataDir != dataDir || cfg.Reason != "dir:ValidexData" {
			t.Fatalf("unexpected config: %+v", cfg)
		}
	})

	t.Run("rejects filesystem root as data dir", func(t *testing.T) {
		_, err := resolvePortableConfig(
			[]string{"--data-dir=/"},
			"/usr/local/bin/validex",
			func(string) string { return "" },
			"linux",
		)
		if err == nil {
			t.Fatal("expected error for root data directory")
		}
	})
}
