package uibuild

import (
	"archive/zip"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBuildFrontendBundlesTypeScriptAndCSSWithGoEsbuild(t *testing.T) {
	root := t.TempDir()
	srcDir := filepath.Join(root, "src")
	pubDir := filepath.Join(root, "public")
	outDir := filepath.Join(root, "dist")
	if err := os.MkdirAll(srcDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(pubDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(srcDir, "helper.ts"), []byte("export const greeting: string = 'Validex';\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(srcDir, "main.ts"), []byte("import { greeting } from './helper.js';\nconsole.log(greeting);\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(srcDir, "styles.css"), []byte("/* comment */\nbody { margin: 0; padding: 4px; }\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pubDir, "appicon.svg"), []byte("<svg/>"), 0o644); err != nil {
		t.Fatal(err)
	}

	res, err := BuildFrontend(Options{
		FrontendDir: root,
		OutputDir:   outDir,
		Development: false,
	})
	if err != nil {
		t.Fatalf("BuildFrontend() error = %v", err)
	}
	if res.JSBytes == 0 || res.CSSBytes == 0 {
		t.Fatalf("expected non-empty JS and CSS output: %+v", res)
	}

	indexHTML, err := os.ReadFile(filepath.Join(outDir, "index.html"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(indexHTML), `./assets/bridge.js`) || !strings.Contains(string(indexHTML), `./assets/app.js`) {
		t.Fatalf("unexpected index.html: %s", string(indexHTML))
	}

	bridgeJS, err := os.ReadFile(filepath.Join(outDir, "assets", "bridge.js"))
	if err != nil {
		t.Fatal(err)
	}
	for _, method := range []string{"Bootstrap", "SendRequest", "CheckForUpdates", "InstallUpdate"} {
		if !strings.Contains(string(bridgeJS), `"`+method+`"`) {
			t.Fatalf("bridge.js is missing method %q", method)
		}
	}

	css, err := os.ReadFile(filepath.Join(outDir, "assets", "styles.css"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(css), "comment") {
		t.Fatalf("expected minified CSS without comments, got: %s", string(css))
	}
}

func TestBuildPortableCreatesSelfContainedFolderAndArchive(t *testing.T) {
	root := t.TempDir()
	appBin := filepath.Join(root, "validex")
	cliBin := filepath.Join(root, "validex-cli")
	notices := filepath.Join(root, "THIRD_PARTY_NOTICES.md")
	if err := os.WriteFile(appBin, []byte("desktop"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(cliBin, []byte("cli"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(notices, []byte("notices"), 0o644); err != nil {
		t.Fatal(err)
	}

	outDir := filepath.Join(root, "Validex-portable-2.0.0-linux-amd64")
	archive, err := BuildPortable(PortableOptions{
		AppPath:       appBin,
		CLIPath:       cliBin,
		NoticesPath:   notices,
		OutputDir:     outDir,
		Version:       "2.0.0",
		TargetOS:      "linux",
		TargetArch:    "amd64",
		CreateArchive: true,
	})
	if err != nil {
		t.Fatalf("BuildPortable() error = %v", err)
	}
	if !strings.HasSuffix(archive, ".tar.gz") {
		t.Fatalf("expected .tar.gz archive, got %s", archive)
	}
	for _, rel := range []string{"data", ".validex-portable", "PORTABLE-README.txt", "validex-portable.sh", "validex", "validex-cli"} {
		if _, err := os.Stat(filepath.Join(outDir, rel)); err != nil {
			t.Fatalf("missing portable entry %s: %v", rel, err)
		}
	}
}

func TestBuildPortableServerCreatesClickToRunPackages(t *testing.T) {
	root := t.TempDir()
	bin := filepath.Join(root, "validex-server.exe")
	notices := filepath.Join(root, "THIRD_PARTY_NOTICES.md")
	if err := os.WriteFile(bin, []byte("server-exe"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(notices, []byte("notices"), 0o644); err != nil {
		t.Fatal(err)
	}

	winDir := filepath.Join(root, "Validex-server-portable-2.0.0-windows-amd64")
	archive, err := BuildPortableServer(PortableServerOptions{
		ServerBinaryPath: bin,
		NoticesPath:      notices,
		OutputDir:        winDir,
		Version:          "2.0.0",
		TargetOS:         "windows",
		TargetArch:       "amd64",
		CreateArchive:    true,
	})
	if err != nil {
		t.Fatalf("BuildPortableServer(windows) error = %v", err)
	}
	if !strings.HasSuffix(archive, ".zip") {
		t.Fatalf("expected .zip archive, got %s", archive)
	}
	for _, rel := range []string{"data", ".validex-portable", "PORTABLE-README.txt", "validex-server.exe"} {
		if _, err := os.Stat(filepath.Join(winDir, rel)); err != nil {
			t.Fatalf("missing windows portable server entry %s: %v", rel, err)
		}
	}

	zr, err := zip.OpenReader(archive)
	if err != nil {
		t.Fatalf("open zip archive: %v", err)
	}
	defer zr.Close()

	var hasDataDir, hasExecBit bool
	for _, f := range zr.File {
		if strings.HasSuffix(f.Name, "/data/") {
			hasDataDir = true
		}
		if strings.HasSuffix(f.Name, "/validex-server.exe") && f.Mode()&0o111 != 0 {
			hasExecBit = true
		}
	}
	if !hasDataDir {
		t.Fatal("expected zip archive to preserve empty data/ directory entry")
	}
	if !hasExecBit {
		t.Fatal("expected zip archive to preserve executable permission bits")
	}
}
