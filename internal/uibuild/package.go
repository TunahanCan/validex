package uibuild

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"encoding/binary"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"validex/internal/appidentity"
)

type MacAppOptions struct {
	BinaryPath      string
	IconPNGPath     string
	NoticesPath     string
	OutputAppPath   string
	AppName         string
	BundleID        string
	Version         string
	SigningIdentity string
}

type MacDMGOptions struct {
	AppPath       string
	OutputDMGPath string
	VolumeName    string
	NoticesPath   string
}

type PortableOptions struct {
	AppPath       string
	CLIPath       string
	NoticesPath   string
	OutputDir     string
	Version       string
	TargetOS      string
	TargetArch    string
	CreateArchive bool
}

type PortableServerOptions struct {
	ServerBinaryPath string
	NoticesPath      string
	OutputDir        string
	Version          string
	TargetOS         string
	TargetArch       string
	CreateArchive    bool
}

// BuildICNS packs resized PNG icons into an Apple ICNS container without
// relying on Node.js or CoreServices XPC.
func BuildICNS(sourcePNG, outputICNS string) error {
	pngData, err := os.ReadFile(sourcePNG)
	if err != nil {
		return fmt.Errorf("read source icon: %w", err)
	}
	tmpDir, err := os.MkdirTemp("", "validex-icns-*")
	if err != nil {
		return fmt.Errorf("create temp dir: %w", err)
	}
	defer os.RemoveAll(tmpDir)

	type iconEntry struct {
		osType string
		pixels int
	}
	entries := []iconEntry{
		{"icp4", 16},
		{"ic11", 32},
		{"icp5", 32},
		{"ic12", 64},
		{"ic07", 128},
		{"ic13", 256},
		{"ic08", 256},
		{"ic14", 512},
		{"ic09", 512},
		{"ic10", 1024},
	}

	var buf bytes.Buffer
	buf.WriteString("icns")
	buf.Write(make([]byte, 4)) // placeholder for total length

	hasSips := false
	if _, err := exec.LookPath("sips"); err == nil && runtime.GOOS == "darwin" {
		hasSips = true
	}

	for _, entry := range entries {
		var chunkPNG []byte
		if entry.pixels == 1024 || !hasSips {
			if entry.pixels != 1024 && !hasSips {
				continue
			}
			chunkPNG = pngData
		} else {
			resized := filepath.Join(tmpDir, fmt.Sprintf("icon_%d.png", entry.pixels))
			if _, statErr := os.Stat(resized); statErr != nil {
				cmd := exec.Command("sips", "-z", fmt.Sprintf("%d", entry.pixels), fmt.Sprintf("%d", entry.pixels), sourcePNG, "--out", resized)
				if out, runErr := cmd.CombinedOutput(); runErr != nil {
					return fmt.Errorf("sips resize %d failed: %w (%s)", entry.pixels, runErr, strings.TrimSpace(string(out)))
				}
			}
			chunkPNG, err = os.ReadFile(resized)
			if err != nil {
				return fmt.Errorf("read resized icon: %w", err)
			}
		}
		buf.WriteString(entry.osType)
		var size [4]byte
		binary.BigEndian.PutUint32(size[:], uint32(8+len(chunkPNG)))
		buf.Write(size[:])
		buf.Write(chunkPNG)
	}

	raw := buf.Bytes()
	binary.BigEndian.PutUint32(raw[4:8], uint32(len(raw)))
	if err := os.MkdirAll(filepath.Dir(outputICNS), 0o755); err != nil {
		return err
	}
	return os.WriteFile(outputICNS, raw, 0o644)
}

func BuildMacApp(opts MacAppOptions) error {
	if opts.AppName == "" {
		opts.AppName = "Validex"
	}
	if opts.BundleID == "" {
		opts.BundleID = "com.validex.Validex"
	}
	if opts.Version == "" {
		opts.Version = appidentity.DefaultVersion()
	}
	if opts.SigningIdentity == "" {
		opts.SigningIdentity = "-"
	}

	if err := os.RemoveAll(opts.OutputAppPath); err != nil {
		return fmt.Errorf("clean previous app bundle: %w", err)
	}
	contents := filepath.Join(opts.OutputAppPath, "Contents")
	macOSDir := filepath.Join(contents, "MacOS")
	resDir := filepath.Join(contents, "Resources")
	for _, dir := range []string{macOSDir, resDir} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fmt.Errorf("mkdir %s: %w", dir, err)
		}
	}

	execDst := filepath.Join(macOSDir, opts.AppName)
	if err := copyFile(opts.BinaryPath, execDst, 0o755); err != nil {
		return err
	}
	if err := BuildICNS(opts.IconPNGPath, filepath.Join(resDir, "validex.icns")); err != nil {
		return err
	}
	if opts.NoticesPath != "" {
		if err := copyFile(opts.NoticesPath, filepath.Join(resDir, "THIRD_PARTY_NOTICES.md"), 0o644); err != nil {
			return err
		}
	}

	plist := fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>CFBundleDevelopmentRegion</key>
  <string>en</string>
  <key>CFBundleDisplayName</key>
  <string>%s</string>
  <key>CFBundleExecutable</key>
  <string>%s</string>
  <key>CFBundleIconFile</key>
  <string>validex.icns</string>
  <key>CFBundleIdentifier</key>
  <string>%s</string>
  <key>CFBundleInfoDictionaryVersion</key>
  <string>6.0</string>
  <key>CFBundleName</key>
  <string>%s</string>
  <key>CFBundlePackageType</key>
  <string>APPL</string>
  <key>CFBundleShortVersionString</key>
  <string>%s</string>
  <key>CFBundleVersion</key>
  <string>%s</string>
  <key>LSApplicationCategoryType</key>
  <string>public.app-category.developer-tools</string>
  <key>LSMinimumSystemVersion</key>
  <string>12.0</string>
  <key>NSHighResolutionCapable</key>
  <true/>
  <key>NSAppTransportSecurity</key>
  <dict>
    <key>NSAllowsLocalNetworking</key>
    <true/>
  </dict>
</dict>
</plist>
`, opts.AppName, opts.AppName, opts.BundleID, opts.AppName, opts.Version, opts.Version)

	if err := os.WriteFile(filepath.Join(contents, "Info.plist"), []byte(plist), 0o644); err != nil {
		return fmt.Errorf("write Info.plist: %w", err)
	}
	if err := os.WriteFile(filepath.Join(contents, "PkgInfo"), []byte("APPL????"), 0o644); err != nil {
		return fmt.Errorf("write PkgInfo: %w", err)
	}

	if runtime.GOOS == "darwin" {
		args := []string{"--force", "--deep", "--sign", opts.SigningIdentity, "--identifier", opts.BundleID}
		if opts.SigningIdentity == "-" {
			args = append(args, "--timestamp=none")
		} else {
			args = append(args, "--timestamp")
		}
		args = append(args, opts.OutputAppPath)
		if out, err := exec.Command("codesign", args...).CombinedOutput(); err != nil {
			return fmt.Errorf("codesign failed: %w (%s)", err, strings.TrimSpace(string(out)))
		}
		if out, err := exec.Command("codesign", "--verify", "--deep", "--strict", opts.OutputAppPath).CombinedOutput(); err != nil {
			return fmt.Errorf("codesign verify failed: %w (%s)", err, strings.TrimSpace(string(out)))
		}
	}
	return nil
}

// BuildMacDMG creates a compressed macOS UDZO disk image containing Validex.app
// and an /Applications drop symlink using Apple's native hdiutil.
func BuildMacDMG(opts MacDMGOptions) error {
	if runtime.GOOS != "darwin" {
		return fmt.Errorf("DMG packaging requires macOS (current OS: %s)", runtime.GOOS)
	}
	if opts.VolumeName == "" {
		opts.VolumeName = "Validex"
	}
	if _, err := os.Stat(opts.AppPath); err != nil {
		return fmt.Errorf("stat app bundle %s: %w", opts.AppPath, err)
	}

	stageDir, err := os.MkdirTemp("", "validex-dmg-*")
	if err != nil {
		return fmt.Errorf("create DMG staging directory: %w", err)
	}
	defer os.RemoveAll(stageDir)

	appDst := filepath.Join(stageDir, filepath.Base(opts.AppPath))
	if err := copyDir(opts.AppPath, appDst); err != nil {
		return fmt.Errorf("stage app bundle for DMG: %w", err)
	}
	if err := os.Symlink("/Applications", filepath.Join(stageDir, "Applications")); err != nil {
		return fmt.Errorf("create Applications symlink: %w", err)
	}
	if opts.NoticesPath != "" {
		_ = copyFile(opts.NoticesPath, filepath.Join(stageDir, "THIRD_PARTY_NOTICES.md"), 0o644)
	}

	if err := os.MkdirAll(filepath.Dir(opts.OutputDMGPath), 0o755); err != nil {
		return err
	}
	_ = os.Remove(opts.OutputDMGPath)

	cmd := exec.Command(
		"hdiutil", "create",
		"-volname", opts.VolumeName,
		"-srcfolder", stageDir,
		"-ov",
		"-format", "UDZO",
		"-imagekey", "zlib-level=9",
		opts.OutputDMGPath,
	)
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("hdiutil create failed: %w (%s)", err, strings.TrimSpace(string(out)))
	}
	return nil
}

func BuildPortable(opts PortableOptions) (string, error) {
	if opts.TargetOS == "" {
		opts.TargetOS = runtime.GOOS
	}
	if opts.TargetArch == "" {
		opts.TargetArch = runtime.GOARCH
	}
	if opts.Version == "" {
		opts.Version = appidentity.DefaultVersion()
	}

	if err := os.RemoveAll(opts.OutputDir); err != nil {
		return "", fmt.Errorf("clean portable dir: %w", err)
	}
	if err := os.MkdirAll(opts.OutputDir, 0o755); err != nil {
		return "", fmt.Errorf("create portable dir: %w", err)
	}

	dataFolder := "data"
	if opts.TargetOS == "darwin" {
		dataFolder = "ValidexData"
	}
	if err := os.MkdirAll(filepath.Join(opts.OutputDir, dataFolder), 0o755); err != nil {
		return "", err
	}

	info, err := os.Stat(opts.AppPath)
	if err != nil {
		return "", fmt.Errorf("stat app path: %w", err)
	}
	appTarget := filepath.Join(opts.OutputDir, filepath.Base(opts.AppPath))
	if info.IsDir() {
		if err := copyDir(opts.AppPath, appTarget); err != nil {
			return "", err
		}
	} else {
		if err := copyFile(opts.AppPath, appTarget, 0o755); err != nil {
			return "", err
		}
	}

	cliName := "validex-cli"
	if opts.TargetOS == "windows" {
		cliName = "validex-cli.exe"
	}
	if opts.CLIPath != "" {
		if err := copyFile(opts.CLIPath, filepath.Join(opts.OutputDir, cliName), 0o755); err != nil {
			return "", err
		}
	}
	if opts.NoticesPath != "" {
		if err := copyFile(opts.NoticesPath, filepath.Join(opts.OutputDir, "THIRD_PARTY_NOTICES.md"), 0o644); err != nil {
			return "", err
		}
	}

	if err := os.WriteFile(filepath.Join(opts.OutputDir, ".validex-portable"), []byte("# Validex portable marker\n"), 0o644); err != nil {
		return "", err
	}

	readme := fmt.Sprintf(`Validex %s Portable (%s/%s) — Native Go + Wails v3
============================================================

TR — Taşınabilir (Portable) Kullanım
------------------------------------------------------------
Bu paket sıfır harici çalışma zamanı (Node/npm/Electron yok) ile
çalışır. Koleksiyonlarınız, pencere ayarlarınız ve verileriniz bu
klasördeki "%s/" dizininde saklanır.

• Doğrudan uygulamayı veya başlatıcı betiği çalıştırın.
• Farklı veri dizini için "--data-dir=/yol" veya "VALIDEX_DATA_DIR=/yol" kullanabilirsiniz.
• Otomasyon için "%s" ikilisi paket içindedir.

EN — Portable Usage
------------------------------------------------------------
Self-contained native build (zero Node/npm/Electron runtime).
Collections, window state, and data stay inside "%s/".

• Launch Validex directly or via the included launcher script.
• Override data location with "--data-dir=/path" or "VALIDEX_DATA_DIR=/path".
• "%s" is bundled alongside the desktop app for CLI automation.
`, opts.Version, opts.TargetOS, opts.TargetArch, dataFolder, cliName, dataFolder, cliName)

	if err := os.WriteFile(filepath.Join(opts.OutputDir, "PORTABLE-README.txt"), []byte(readme), 0o644); err != nil {
		return "", err
	}

	if err := writePortableLauncher(opts.OutputDir, opts.TargetOS, dataFolder); err != nil {
		return "", err
	}

	if !opts.CreateArchive {
		return "", nil
	}

	if opts.TargetOS == "linux" {
		archive := opts.OutputDir + ".tar.gz"
		if err := createTarGz(opts.OutputDir, archive); err != nil {
			return "", err
		}
		return archive, nil
	}
	archive := opts.OutputDir + ".zip"
	if runtime.GOOS == "darwin" && opts.TargetOS == "darwin" {
		if out, err := exec.Command("ditto", "-c", "-k", "--sequesterRsrc", "--keepParent", opts.OutputDir, archive).CombinedOutput(); err != nil {
			return "", fmt.Errorf("ditto zip failed: %w (%s)", err, strings.TrimSpace(string(out)))
		}
		return archive, nil
	}
	if err := createZip(opts.OutputDir, archive); err != nil {
		return "", err
	}
	return archive, nil
}

func writePortableLauncher(dir, targetOS, dataFolder string) error {
	switch targetOS {
	case "darwin":
		content := fmt.Sprintf("#!/bin/bash\nset -euo pipefail\nSCRIPT_DIR=\"$(cd \"$(dirname \"$0\")\" && pwd)\"\nexec \"$SCRIPT_DIR/Validex.app/Contents/MacOS/Validex\" --portable --data-dir=\"$SCRIPT_DIR/%s\" \"$@\"\n", dataFolder)
		return os.WriteFile(filepath.Join(dir, "Start-Validex-Portable.command"), []byte(content), 0o755)
	case "windows":
		content := fmt.Sprintf("@echo off\r\nsetlocal\r\nset \"SCRIPT_DIR=%%~dp0\"\r\nstart \"\" \"%%SCRIPT_DIR%%validex.exe\" --portable --data-dir=\"%%SCRIPT_DIR%%%s\" %%*\r\n", dataFolder)
		return os.WriteFile(filepath.Join(dir, "Start-Validex-Portable.bat"), []byte(content), 0o644)
	default:
		content := fmt.Sprintf("#!/usr/bin/env sh\nset -eu\nSCRIPT_DIR=\"$(CDPATH= cd -- \"$(dirname -- \"$0\")\" && pwd)\"\nexec \"$SCRIPT_DIR/validex\" --portable --data-dir=\"$SCRIPT_DIR/%s\" \"$@\"\n", dataFolder)
		return os.WriteFile(filepath.Join(dir, "validex-portable.sh"), []byte(content), 0o755)
	}
}

// BuildPortableServer packages a click-to-run, zero-privilege, zero-DLL
// portable server bundle for any OS/arch (Windows, macOS, Linux).
// Launching the binary or launcher opens the app automatically in the user's
// default browser on a free loopback port (127.0.0.1:0).
func BuildPortableServer(opts PortableServerOptions) (string, error) {
	if opts.TargetOS == "" {
		opts.TargetOS = runtime.GOOS
	}
	if opts.TargetArch == "" {
		opts.TargetArch = runtime.GOARCH
	}
	if opts.Version == "" {
		opts.Version = appidentity.DefaultVersion()
	}

	if err := os.RemoveAll(opts.OutputDir); err != nil {
		return "", fmt.Errorf("clean portable server dir: %w", err)
	}
	if err := os.MkdirAll(opts.OutputDir, 0o755); err != nil {
		return "", fmt.Errorf("create portable server dir: %w", err)
	}

	dataFolder := "data"
	if opts.TargetOS == "darwin" {
		dataFolder = "ValidexData"
	}
	if err := os.MkdirAll(filepath.Join(opts.OutputDir, dataFolder), 0o755); err != nil {
		return "", err
	}

	binName := "validex-server"
	if opts.TargetOS == "windows" {
		binName = "validex-server.exe"
	}
	if err := copyFile(opts.ServerBinaryPath, filepath.Join(opts.OutputDir, binName), 0o755); err != nil {
		return "", err
	}
	if opts.NoticesPath != "" {
		if err := copyFile(opts.NoticesPath, filepath.Join(opts.OutputDir, "THIRD_PARTY_NOTICES.md"), 0o644); err != nil {
			return "", err
		}
	}
	if err := os.WriteFile(filepath.Join(opts.OutputDir, ".validex-portable"), []byte("# Validex portable server marker\n"), 0o644); err != nil {
		return "", err
	}

	var startHintTR, startHintEN string
	switch opts.TargetOS {
	case "windows":
		// Windows corporate PCs often block .bat scripts; the standalone .exe
		// itself is click-to-run with zero DLLs, zero UAC, and zero firewall popup.
		startHintTR = "validex-server.exe dosyasina cift tiklayin -> bos porttan acilir ve varsayilan tarayiciyi otomatik acar."
		startHintEN = "Double-click validex-server.exe -> binds a free loopback port and opens your default browser automatically."
	case "darwin":
		content := fmt.Sprintf("#!/bin/bash\nset -euo pipefail\nSCRIPT_DIR=\"$(cd \"$(dirname \"$0\")\" && pwd)\"\nexec \"$SCRIPT_DIR/%s\" --portable --data-dir=\"$SCRIPT_DIR/%s\" \"$@\"\n", binName, dataFolder)
		if err := os.WriteFile(filepath.Join(opts.OutputDir, "Start-Validex.command"), []byte(content), 0o755); err != nil {
			return "", err
		}
		startHintTR = "Start-Validex.command dosyasina cift tiklayin -> bos porttan acilir ve tarayiciyi otomatik acar."
		startHintEN = "Double-click Start-Validex.command -> binds a free loopback port and opens your browser automatically."
	default:
		content := fmt.Sprintf("#!/usr/bin/env sh\nset -eu\nSCRIPT_DIR=\"$(CDPATH= cd -- \"$(dirname -- \"$0\")\" && pwd)\"\nexec \"$SCRIPT_DIR/%s\" --portable --data-dir=\"$SCRIPT_DIR/%s\" \"$@\"\n", binName, dataFolder)
		if err := os.WriteFile(filepath.Join(opts.OutputDir, "Start-Validex.sh"), []byte(content), 0o755); err != nil {
			return "", err
		}
		startHintTR = "./Start-Validex.sh (veya ./validex-server) calistirin -> bos porttan acilir ve tarayiciyi otomatik acar."
		startHintEN = "Run ./Start-Validex.sh (or ./validex-server) -> binds a free loopback port and opens your browser automatically."
	}

	readme := fmt.Sprintf(`Validex %s Portable Server (%s/%s) — Tikla Calistir / Click-to-Run
======================================================================

TR — Taşınabilir Yerel Sunucu
----------------------------------------------------------------------
• %s
• Kurulum ve ek bağımlılık gerektirmez; tek Go ikilisi olarak çalışır.
• Yalnızca yerel 127.0.0.1 adresini dinler.
• Tüm verileriniz bu klasördeki "%s/" dizininde saklanır.
• Kapatmak için açık pencereyi kapatın veya Ctrl+C tuşlayın.
• İsteğe bağlı: "--port 8080" veya "--no-open" parametreleri verilebilir.

EN — Portable Local Server
----------------------------------------------------------------------
• %s
• Self-contained single Go binary with no install or extra dependencies.
• Binds strictly to local 127.0.0.1 loopback.
• All data stays inside "%s/" next to the binary.
• Close the window or press Ctrl+C to shut down cleanly.
• Optional flags: "--port 8080", "--no-open".
`, opts.Version, opts.TargetOS, opts.TargetArch, startHintTR, dataFolder, startHintEN, dataFolder)

	if err := os.WriteFile(filepath.Join(opts.OutputDir, "PORTABLE-README.txt"), []byte(readme), 0o644); err != nil {
		return "", err
	}

	if !opts.CreateArchive {
		return "", nil
	}

	if opts.TargetOS == "linux" {
		archive := opts.OutputDir + ".tar.gz"
		if err := createTarGz(opts.OutputDir, archive); err != nil {
			return "", err
		}
		return archive, nil
	}
	archive := opts.OutputDir + ".zip"
	if err := createZip(opts.OutputDir, archive); err != nil {
		return "", err
	}
	return archive, nil
}

func copyDir(src, dst string) error {
	return filepath.WalkDir(src, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)
		if entry.Type()&os.ModeSymlink != 0 {
			linkTarget, err := os.Readlink(path)
			if err != nil {
				return err
			}
			return os.Symlink(linkTarget, target)
		}
		if entry.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		return copyFile(path, target, info.Mode().Perm())
	})
}

func createZip(sourceDir, archivePath string) error {
	file, err := os.Create(archivePath)
	if err != nil {
		return err
	}
	defer file.Close()
	zw := zip.NewWriter(file)
	parent := filepath.Dir(sourceDir)
	err = filepath.WalkDir(sourceDir, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(parent, path)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		if rel == "" || rel == "." {
			return nil
		}
		header, err := zip.FileInfoHeader(info)
		if err != nil {
			return err
		}
		// Explicitly preserve POSIX file mode bits (e.g. 0755 for binaries and
		// .command/.sh launchers) when unzipping on macOS/Linux.
		header.SetMode(info.Mode())
		if entry.IsDir() {
			// Include empty directories such as data/ and ValidexData/ in the archive.
			header.Name = strings.TrimRight(rel, "/") + "/"
			header.Method = zip.Store
			_, err = zw.CreateHeader(header)
			return err
		}
		header.Name = rel
		header.Method = zip.Deflate
		writer, err := zw.CreateHeader(header)
		if err != nil {
			return err
		}
		src, err := os.Open(path)
		if err != nil {
			return err
		}
		defer src.Close()
		_, err = io.Copy(writer, src)
		return err
	})
	if err != nil {
		_ = zw.Close()
		return err
	}
	return zw.Close()
}

func createTarGz(sourceDir, archivePath string) error {
	file, err := os.Create(archivePath)
	if err != nil {
		return err
	}
	defer file.Close()
	gw := gzip.NewWriter(file)
	tw := tar.NewWriter(gw)
	parent := filepath.Dir(sourceDir)
	err = filepath.WalkDir(sourceDir, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(parent, path)
		if err != nil {
			return err
		}
		header, err := tar.FileInfoHeader(info, "")
		if err != nil {
			return err
		}
		header.Name = filepath.ToSlash(rel)
		if err := tw.WriteHeader(header); err != nil {
			return err
		}
		if entry.IsDir() {
			return nil
		}
		src, err := os.Open(path)
		if err != nil {
			return err
		}
		defer src.Close()
		_, err = io.Copy(tw, src)
		return err
	})
	if err != nil {
		_ = tw.Close()
		_ = gw.Close()
		return err
	}
	if err := tw.Close(); err != nil {
		_ = gw.Close()
		return err
	}
	return gw.Close()
}
