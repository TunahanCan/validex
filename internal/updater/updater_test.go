package updater

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestCompareVersions(t *testing.T) {
	cases := []struct {
		a, b string
		want int
	}{
		{"2.0.0", "2.1.0", -1},
		{"2.1.0", "2.0.0", 1},
		{"v2.0.0", "2.0.0", 0},
		{"2.0.0-e2e", "2.0.0", -1},
		{"2.0.0-rc.1", "2.0.0", -1},
		{"2.10.0", "2.2.0", 1},
		{"development", "2.0.0", -1},
	}
	for _, tc := range cases {
		if got := CompareVersions(tc.a, tc.b); got != tc.want {
			t.Errorf("CompareVersions(%q, %q) = %d, want %d", tc.a, tc.b, got, tc.want)
		}
	}
}

func TestResolveAssetURLPreservesQuery(t *testing.T) {
	manifestURL := "https://releases.example.test/validex/raw/build/bin/release.json?at=refs%2Fheads%2Fmaster"
	got, err := ResolveAssetURL(manifestURL, AssetEntry{
		File: "Validex-portable-2.1.0-darwin-arm64.zip",
	})
	if err != nil {
		t.Fatalf("ResolveAssetURL error: %v", err)
	}
	want := "https://releases.example.test/validex/raw/build/bin/Validex-portable-2.1.0-darwin-arm64.zip?at=refs%2Fheads%2Fmaster"
	if got != want {
		t.Fatalf("ResolveAssetURL = %q, want %q", got, want)
	}
}

func TestCheckAndInstallVerifiedBinaryAndRejectsBadHash(t *testing.T) {
	tmp := t.TempDir()
	existingExe := filepath.Join(tmp, "validex.exe")
	if err := os.WriteFile(existingExe, []byte("old-binary-v2.0.0"), 0o755); err != nil {
		t.Fatal(err)
	}

	newPayload := []byte("new-binary-v2.1.0-payload")
	sum := sha256.Sum256(newPayload)
	goodHash := hex.EncodeToString(sum[:])

	manifestHash := goodHash
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/bin/release.json":
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(Manifest{
				SchemaVersion: 1,
				Version:       "2.1.0",
				PublishedAt:   "2026-12-07T14:00:00Z",
				Notes:         "Auto-update & environments upgrade",
				Assets: map[string]AssetEntry{
					"windows-amd64": {
						File:   "validex.exe",
						SHA256: manifestHash,
						Size:   int64(len(newPayload)),
						Kind:   "exe",
					},
				},
			})
		case "/bin/validex.exe":
			_, _ = w.Write(newPayload)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	svc := &Service{
		HTTPClient:     srv.Client(),
		CurrentVersion: func() string { return "2.0.0" },
		ExecutablePath: func() (string, error) { return existingExe, nil },
		Platform:       func() (string, string) { return "windows", "amd64" },
	}

	// 1. Check finds update
	check := svc.Check(context.Background(), CheckInput{ManifestURL: srv.URL + "/bin/release.json?at=refs%2Fheads%2Fmaster"})
	if check.Error != "" || !check.UpdateAvailable || check.LatestVersion != "2.1.0" || !check.CanSelfUpdate {
		t.Fatalf("unexpected Check result: %+v", check)
	}

	// 2. Bad hash is rejected and leaves existing binary intact
	manifestHash = strings.Repeat("a", 64)
	badRes := svc.Install(context.Background(), InstallInput{ManifestURL: srv.URL + "/bin/release.json"})
	if badRes.Installed || !strings.Contains(badRes.Error, "SHA-256") {
		t.Fatalf("expected SHA-256 error, got %+v", badRes)
	}
	stillOld, _ := os.ReadFile(existingExe)
	if string(stillOld) != "old-binary-v2.0.0" {
		t.Fatalf("existing binary was modified on bad hash: %q", string(stillOld))
	}

	// 3. Good hash installs atomically and backs up .old
	manifestHash = goodHash
	okRes := svc.Install(context.Background(), InstallInput{ManifestURL: srv.URL + "/bin/release.json"})
	if !okRes.Installed || okRes.Error != "" || okRes.Version != "2.1.0" {
		t.Fatalf("unexpected Install result: %+v", okRes)
	}
	updated, _ := os.ReadFile(existingExe)
	if string(updated) != string(newPayload) {
		t.Fatalf("updated binary mismatch: got %q", string(updated))
	}
	backup, _ := os.ReadFile(existingExe + ".old")
	if string(backup) != "old-binary-v2.0.0" {
		t.Fatalf("expected .old backup, got %q", string(backup))
	}
}

func TestInstallDarwinAppBundleFromZip(t *testing.T) {
	tmp := t.TempDir()
	// Create existing fake Validex.app using real macOS capital-V executable name
	appBundle := filepath.Join(tmp, "Validex.app")
	oldExe := filepath.Join(appBundle, "Contents", "MacOS", "Validex")
	if err := os.MkdirAll(filepath.Dir(oldExe), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(oldExe, []byte("mac-old-3.0.0"), 0o755); err != nil {
		t.Fatal(err)
	}

	// Build a zip mirroring real macOS ditto/zip output including __MACOSX decoy bundle
	zipPath := filepath.Join(tmp, "Validex-portable-3.1.0-darwin-arm64.zip")
	zf, err := os.Create(zipPath)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(zf)
	// Decoy __MACOSX entry must be ignored by locateAppBundle
	decoy, err := zw.Create("__MACOSX/validex-portable-3.1.0-darwin-arm64/Validex.app/Contents/MacOS/._Validex")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = decoy.Write([]byte("resource-fork-metadata"))
	w, err := zw.Create("validex-portable-3.1.0-darwin-arm64/Validex.app/Contents/MacOS/Validex")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = w.Write([]byte("mac-new-3.1.0"))
	_ = zw.Close()
	_ = zf.Close()

	zipBytes, err := os.ReadFile(zipPath)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(zipBytes)
	zipHash := hex.EncodeToString(sum[:])

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/build/bin/release.json":
			_ = json.NewEncoder(w).Encode(Manifest{
				SchemaVersion: 1,
				Version:       "3.1.0",
				Assets: map[string]AssetEntry{
					"darwin-arm64": {
						File:   "macos/Validex-portable-3.1.0-darwin-arm64.zip",
						SHA256: zipHash,
						Size:   int64(len(zipBytes)),
						Kind:   "macos-app-zip",
					},
				},
			})
		case "/build/bin/macos/Validex-portable-3.1.0-darwin-arm64.zip":
			_, _ = w.Write(zipBytes)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	// 1. Inside Validex.app bundle
	svc := &Service{
		HTTPClient:     srv.Client(),
		CurrentVersion: func() string { return "3.0.0" },
		ExecutablePath: func() (string, error) { return oldExe, nil },
		Platform:       func() (string, string) { return "darwin", "arm64" },
	}
	res := svc.Install(context.Background(), InstallInput{ManifestURL: srv.URL + "/build/bin/release.json?at=refs%2Fheads%2Fmaster"})
	if !res.Installed || res.Error != "" {
		t.Fatalf("darwin bundle install failed: %+v", res)
	}
	got, _ := os.ReadFile(oldExe)
	if string(got) != "mac-new-3.1.0" {
		t.Fatalf("expected updated mac bundle binary, got %q", string(got))
	}

	// 2. Standalone macOS binary outside .app must extract Mach-O binary, not overwrite with .zip
	bareExe := filepath.Join(tmp, "validex")
	if err := os.WriteFile(bareExe, []byte("mac-bare-3.0.0"), 0o755); err != nil {
		t.Fatal(err)
	}
	bareSvc := &Service{
		HTTPClient:     srv.Client(),
		CurrentVersion: func() string { return "3.0.0" },
		ExecutablePath: func() (string, error) { return bareExe, nil },
		Platform:       func() (string, string) { return "darwin", "arm64" },
	}
	bareRes := bareSvc.Install(context.Background(), InstallInput{ManifestURL: srv.URL + "/build/bin/release.json"})
	if !bareRes.Installed || bareRes.Error != "" {
		t.Fatalf("darwin bare binary install failed: %+v", bareRes)
	}
	gotBare, _ := os.ReadFile(bareExe)
	if string(gotBare) != "mac-new-3.1.0" {
		t.Fatalf("expected extracted binary inside bareExe, got %q", string(gotBare))
	}
}

func TestCheckRejectsHTMLLoginRedirect(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte("<!doctype html><html><body>Login</body></html>"))
	}))
	defer srv.Close()

	svc := &Service{
		HTTPClient:     srv.Client(),
		CurrentVersion: func() string { return "3.0.0" },
		Platform:       func() (string, string) { return "darwin", "arm64" },
	}
	res := svc.Check(context.Background(), CheckInput{ManifestURL: srv.URL + "/release.json"})
	if res.Error == "" || !strings.Contains(res.Error, "HTML") {
		t.Fatalf("expected HTML login error, got %+v", res)
	}
}

func TestGenerateManifestHashesExistingArtifacts(t *testing.T) {
	binDir := t.TempDir()
	for _, rel := range []string{
		"windows/validex.exe",
		"macos/Validex-portable-3.0.0-darwin-arm64.zip",
		"linux/validex-server",
	} {
		p := filepath.Join(binDir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("payload-"+rel), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	manifest, err := GenerateManifest(GenerateManifestOptions{
		BinDir:  binDir,
		Version: "3.0.0",
		Notes:   "Release test",
	})
	if err != nil {
		t.Fatalf("GenerateManifest error: %v", err)
	}
	if asset := manifest.Assets["windows-amd64"]; asset.File != "windows/validex.exe" || len(asset.SHA256) != 64 {
		t.Fatalf("unexpected windows asset: %+v", asset)
	}
	if asset := manifest.Assets["darwin-arm64"]; asset.File != "macos/Validex-portable-3.0.0-darwin-arm64.zip" || len(asset.SHA256) != 64 {
		t.Fatalf("unexpected macos asset: %+v", asset)
	}
	if asset := manifest.Assets["linux-amd64"]; asset.File != "linux/validex-server" || len(asset.SHA256) != 64 {
		t.Fatalf("unexpected linux asset: %+v", asset)
	}
	if _, err := os.Stat(filepath.Join(binDir, "release.json")); err != nil {
		t.Fatalf("release.json not written: %v", err)
	}
}

func TestLiveSelfUpdateFromRealBuiltArtifacts(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("macOS real bundle verification runs on darwin")
	}
	binDir := filepath.Join("..", "..", "build", "bin")
	if _, err := os.Stat(filepath.Join(binDir, "release.json")); err != nil {
		t.Skipf("build/bin/release.json not present: %v", err)
	}

	srv := httptest.NewServer(http.StripPrefix(
		"/releases/validex/raw/build/bin/",
		http.FileServer(http.Dir(binDir)),
	))
	defer srv.Close()

	manifestURL := srv.URL + "/releases/validex/raw/build/bin/release.json?at=refs%2Fheads%2Fmaster"

	// Create a staged fake v2.9.0 Validex.app bundle and update it with the real built v3.0.0 zip
	tmpDir := t.TempDir()
	targetApp := filepath.Join(tmpDir, "Validex.app")
	targetExe := filepath.Join(targetApp, "Contents", "MacOS", "Validex")
	if err := os.MkdirAll(filepath.Dir(targetExe), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(targetExe, []byte("#!/bin/sh\necho old-2.9.0\n"), 0o755); err != nil {
		t.Fatal(err)
	}

	svc := &Service{
		HTTPClient:     srv.Client(),
		CurrentVersion: func() string { return "2.9.0" },
		ExecutablePath: func() (string, error) { return targetExe, nil },
		Platform:       func() (string, string) { return runtime.GOOS, runtime.GOARCH },
	}

	checkRes := svc.Check(context.Background(), CheckInput{ManifestURL: manifestURL})
	if checkRes.Error != "" || !checkRes.UpdateAvailable || !checkRes.CanSelfUpdate {
		t.Fatalf("unexpected real Check result: %+v", checkRes)
	}

	installRes := svc.Install(context.Background(), InstallInput{ManifestURL: manifestURL})
	if !installRes.Installed || installRes.Error != "" {
		t.Fatalf("real Install failed: %+v", installRes)
	}

	verOut, err := exec.Command(targetExe, "--version").CombinedOutput()
	if err != nil {
		t.Fatalf("updated binary --version failed: %v (%s)", err, string(verOut))
	}
	if !strings.Contains(string(verOut), checkRes.LatestVersion) {
		t.Fatalf("expected updated binary version %q, got %q", checkRes.LatestVersion, string(verOut))
	}

	if csOut, err := exec.Command("codesign", "--verify", "--deep", "--strict", targetApp).CombinedOutput(); err != nil {
		t.Fatalf("codesign verify failed on updated Validex.app: %v (%s)", err, string(csOut))
	}
}

func TestInstallMacAppInReadOnlyParentDirInPlaceContentsSwap(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX chmod read-only parent simulation")
	}

	var zipBuf bytes.Buffer
	zw := zip.NewWriter(&zipBuf)
	addZipFile := func(name, content string) {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(content)); err != nil {
			t.Fatal(err)
		}
	}
	addZipFile("Validex.app/Contents/MacOS/Validex", "NEW-MAC-BINARY-3.0.2")
	addZipFile("Validex.app/Contents/Info.plist", "<plist>3.0.2</plist>")
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	zipBytes := zipBuf.Bytes()
	sum := sha256.Sum256(zipBytes)

	manifest := Manifest{
		SchemaVersion: 1,
		Version:       "3.0.2",
		Assets: map[string]AssetEntry{
			"darwin-arm64": {
				File:   "macos/Validex-portable-3.0.2-darwin-arm64.zip",
				SHA256: hex.EncodeToString(sum[:]),
				Size:   int64(len(zipBytes)),
				Kind:   "macos-app-zip",
			},
		},
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/raw/build/bin/release.json":
			_ = json.NewEncoder(w).Encode(manifest)
		case "/raw/build/bin/macos/Validex-portable-3.0.2-darwin-arm64.zip":
			_, _ = w.Write(zipBytes)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	// Simulate corporate /Applications (0555 read-only parent) containing a user-owned Validex.app (0755).
	roParent := filepath.Join(t.TempDir(), "Applications")
	appBundle := filepath.Join(roParent, "Validex.app")
	exePath := filepath.Join(appBundle, "Contents", "MacOS", "Validex")
	if err := os.MkdirAll(filepath.Dir(exePath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(exePath, []byte("OLD-MAC-BINARY-3.0.1"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(appBundle, "Contents", "Info.plist"), []byte("<plist>3.0.1</plist>"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(roParent, 0o555); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = os.Chmod(roParent, 0o755) }()

	svc := &Service{
		CurrentVersion: func() string { return "3.0.1" },
		Platform:       func() (string, string) { return "darwin", "arm64" },
		HTTPClient:     srv.Client(),
		ExecutablePath: func() (string, error) { return exePath, nil },
	}

	res := svc.Install(context.Background(), InstallInput{
		ManifestURL: srv.URL + "/raw/build/bin/release.json",
	})
	if !res.Installed || res.Error != "" {
		t.Fatalf("expected in-place Contents swap to succeed with read-only /Applications parent, got %+v", res)
	}

	gotBin, err := os.ReadFile(exePath)
	if err != nil {
		t.Fatalf("read updated binary: %v", err)
	}
	if string(gotBin) != "NEW-MAC-BINARY-3.0.2" {
		t.Fatalf("expected updated binary, got %q", string(gotBin))
	}
	if _, err := os.Stat(filepath.Join(appBundle, "Contents.bak")); !os.IsNotExist(err) {
		t.Fatalf("expected Contents.bak cleaned up")
	}
	if _, err := os.Stat(filepath.Join(appBundle, "Contents.new")); !os.IsNotExist(err) {
		t.Fatalf("expected Contents.new cleaned up")
	}
}
