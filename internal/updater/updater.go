package updater

import (
	"archive/zip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"validex/internal/appidentity"
)

const (
	maxManifestBytes = 1 << 20   // 1 MiB
	maxAssetBytes    = 256 << 20 // 256 MiB
	checkTimeout     = 10 * time.Second
	downloadTimeout  = 5 * time.Minute
)

// CheckInput configures a release check.
type CheckInput struct {
	ManifestURL string `json:"manifestUrl,omitempty"`
}

// CheckResult reports the latest release state relative to this binary.
type CheckResult struct {
	CurrentVersion  string `json:"currentVersion"`
	LatestVersion   string `json:"latestVersion"`
	UpdateAvailable bool   `json:"updateAvailable"`
	PublishedAt     string `json:"publishedAt,omitempty"`
	Notes           string `json:"notes,omitempty"`
	Platform        string `json:"platform"`
	AssetFile       string `json:"assetFile,omitempty"`
	AssetURL        string `json:"assetUrl,omitempty"`
	AssetSize       int64  `json:"assetSize,omitempty"`
	AssetSHA256     string `json:"assetSha256,omitempty"`
	DownloadPage    string `json:"downloadPage,omitempty"`
	CanSelfUpdate   bool   `json:"canSelfUpdate"`
	ManifestURL     string `json:"manifestUrl"`
	CheckedAt       string `json:"checkedAt"`
	Error           string `json:"error,omitempty"`
}

// InstallInput configures downloading and applying an update.
type InstallInput struct {
	ManifestURL string `json:"manifestUrl,omitempty"`
}

// InstallResult reports the outcome of downloading and staging an update.
type InstallResult struct {
	Installed       bool   `json:"installed"`
	Version         string `json:"version,omitempty"`
	RestartRequired bool   `json:"restartRequired"`
	Restarting      bool   `json:"restarting"`
	Message         string `json:"message,omitempty"`
	Error           string `json:"error,omitempty"`
}

// Service fetches release manifests and applies verified self-updates.
type Service struct {
	HTTPClient     *http.Client
	CurrentVersion func() string
	ExecutablePath func() (string, error)
	Platform       func() (string, string)
	OnQuit         func()
}

// NewService creates a Service wired to the running Validex binary.
func NewService() *Service {
	return &Service{
		HTTPClient: &http.Client{
			Timeout: downloadTimeout,
		},
		CurrentVersion: appidentity.CurrentVersion,
		ExecutablePath: os.Executable,
		Platform: func() (string, string) {
			return runtime.GOOS, runtime.GOARCH
		},
	}
}

// CleanupOldBinary removes any leftover .old executable from a prior Windows
// self-update. Errors are ignored because cleanup is best-effort.
func CleanupOldBinary() {
	exe, err := os.Executable()
	if err != nil || strings.TrimSpace(exe) == "" {
		return
	}
	_ = os.Remove(exe + ".old")
}

func (s *Service) currentVersion() string {
	if s.CurrentVersion != nil {
		if v := strings.TrimSpace(s.CurrentVersion()); v != "" {
			return v
		}
	}
	return appidentity.CurrentVersion()
}

func (s *Service) platformKey() (string, string, string) {
	goos, goarch := runtime.GOOS, runtime.GOARCH
	if s.Platform != nil {
		goos, goarch = s.Platform()
	}
	return goos, goarch, goos + "-" + goarch
}

func (s *Service) httpClient() *http.Client {
	if s.HTTPClient != nil {
		return s.HTTPClient
	}
	return &http.Client{Timeout: downloadTimeout}
}

func (s *Service) fetchManifest(ctx context.Context, manifestURL string) (Manifest, error) {
	if strings.TrimSpace(manifestURL) == "" {
		return Manifest{}, fmt.Errorf("update manifest URL is not configured (set VALIDEX_UPDATE_URL or provide a feed URL)")
	}
	reqCtx, cancel := context.WithTimeout(ctx, checkTimeout)
	defer cancel()

	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, manifestURL, nil)
	if err != nil {
		return Manifest{}, fmt.Errorf("invalid update URL: %w", err)
	}
	req.Header.Set("Accept", "application/json, text/plain, */*")
	req.Header.Set("User-Agent", "Validex/"+s.currentVersion())
	req.Header.Set("Cache-Control", "no-cache")

	resp, err := s.httpClient().Do(req)
	if err != nil {
		return Manifest{}, fmt.Errorf("could not reach update server: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusNotFound {
		return Manifest{}, fmt.Errorf("release.json not published on update server yet or requires access (HTTP %d)", resp.StatusCode)
	}
	if resp.StatusCode != http.StatusOK {
		return Manifest{}, fmt.Errorf("update server returned HTTP %d", resp.StatusCode)
	}

	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxManifestBytes+1))
	if err != nil {
		return Manifest{}, fmt.Errorf("read update manifest: %w", err)
	}
	if int64(len(raw)) > maxManifestBytes {
		return Manifest{}, fmt.Errorf("update manifest exceeds maximum size")
	}
	trimmed := strings.TrimSpace(string(raw))
	if strings.HasPrefix(trimmed, "<") {
		return Manifest{}, fmt.Errorf("update URL returned HTML instead of release.json (check authentication or URL)")
	}

	var manifest Manifest
	if err := json.Unmarshal(raw, &manifest); err != nil {
		return Manifest{}, fmt.Errorf("parse release.json: %w", err)
	}
	if strings.TrimSpace(manifest.Version) == "" {
		return Manifest{}, fmt.Errorf("release.json is missing version")
	}
	return manifest, nil
}

// Check queries release.json and reports whether a newer version is available.
func (s *Service) Check(ctx context.Context, input CheckInput) CheckResult {
	goos, _, platform := s.platformKey()
	manifestURL := EffectiveManifestURL(input.ManifestURL)
	result := CheckResult{
		CurrentVersion: s.currentVersion(),
		Platform:       platform,
		ManifestURL:    manifestURL,
		DownloadPage:   DefaultDownloadPage,
		CheckedAt:      time.Now().UTC().Format(time.RFC3339),
	}

	manifest, err := s.fetchManifest(ctx, manifestURL)
	if err != nil {
		result.Error = err.Error()
		return result
	}

	result.LatestVersion = strings.TrimSpace(manifest.Version)
	result.PublishedAt = manifest.PublishedAt
	result.Notes = manifest.Notes
	if strings.TrimSpace(manifest.DownloadPage) != "" {
		result.DownloadPage = manifest.DownloadPage
	}
	result.UpdateAvailable = CompareVersions(result.CurrentVersion, result.LatestVersion) < 0

	if asset, ok := manifest.Assets[platform]; ok {
		result.AssetFile = asset.File
		result.AssetSize = asset.Size
		result.AssetSHA256 = asset.SHA256
		if resolvedURL, urlErr := ResolveAssetURL(manifestURL, asset); urlErr == nil {
			result.AssetURL = resolvedURL
			result.CanSelfUpdate = canSelfUpdateAsset(goos, asset)
		}
	}
	return result
}

func canSelfUpdateAsset(goos string, asset AssetEntry) bool {
	if strings.TrimSpace(asset.SHA256) == "" {
		return false
	}
	switch goos {
	case "windows":
		return asset.Kind == "exe" || strings.HasSuffix(strings.ToLower(asset.File), ".exe")
	case "darwin":
		return asset.Kind == "macos-app-zip" || asset.Kind == "binary"
	case "linux":
		return asset.Kind == "binary"
	default:
		return false
	}
}

// Install downloads the latest asset for the current platform, verifies its
// SHA-256 checksum, applies the platform-appropriate atomic replacement, and
// schedules a restart.
func (s *Service) Install(ctx context.Context, input InstallInput) InstallResult {
	goos, _, platform := s.platformKey()
	manifestURL := EffectiveManifestURL(input.ManifestURL)

	manifest, err := s.fetchManifest(ctx, manifestURL)
	if err != nil {
		return InstallResult{Error: err.Error()}
	}
	asset, ok := manifest.Assets[platform]
	if !ok {
		return InstallResult{
			Error: fmt.Sprintf("no update package published for %s", platform),
		}
	}
	if !canSelfUpdateAsset(goos, asset) {
		return InstallResult{
			Error: fmt.Sprintf("automatic install is not supported for %s (%s)", platform, asset.Kind),
		}
	}
	assetURL, err := ResolveAssetURL(manifestURL, asset)
	if err != nil {
		return InstallResult{Error: err.Error()}
	}

	tmpDir, err := os.MkdirTemp("", "validex-update-*")
	if err != nil {
		return InstallResult{Error: fmt.Sprintf("create staging directory: %v", err)}
	}
	keepTmpDir := false
	defer func() {
		if !keepTmpDir {
			_ = os.RemoveAll(tmpDir)
		}
	}()

	downloadPath := filepath.Join(tmpDir, filepath.Base(asset.File))
	if err := s.downloadVerified(ctx, assetURL, downloadPath, asset.SHA256); err != nil {
		return InstallResult{Error: err.Error()}
	}

	exePath, err := s.executablePath()
	if err != nil {
		return InstallResult{Error: fmt.Sprintf("locate running executable: %v", err)}
	}

	switch goos {
	case "windows":
		if err := applyWindowsBinaryUpdate(exePath, downloadPath, s.OnQuit != nil); err != nil {
			return InstallResult{Error: err.Error()}
		}
	case "darwin":
		stagedHelper, err := applyDarwinUpdate(exePath, downloadPath, tmpDir, asset.Kind, s.OnQuit != nil)
		if err != nil {
			return InstallResult{Error: err.Error()}
		}
		if stagedHelper {
			// Helper script deletes tmpDir after swapping Validex.app
			keepTmpDir = true
		}
	default:
		if err := applyUnixBinaryUpdate(exePath, downloadPath, s.OnQuit != nil); err != nil {
			return InstallResult{Error: err.Error()}
		}
	}

	restarting := false
	if s.OnQuit != nil {
		restarting = true
		go func() {
			time.Sleep(450 * time.Millisecond)
			s.OnQuit()
		}()
	}

	return InstallResult{
		Installed:       true,
		Version:         manifest.Version,
		RestartRequired: true,
		Restarting:      restarting,
		Message:         fmt.Sprintf("Validex %s verified and staged for restart.", manifest.Version),
	}
}

func (s *Service) executablePath() (string, error) {
	fn := s.ExecutablePath
	if fn == nil {
		fn = os.Executable
	}
	raw, err := fn()
	if err != nil {
		return "", err
	}
	resolved, err := filepath.EvalSymlinks(raw)
	if err == nil && resolved != "" {
		return resolved, nil
	}
	return raw, nil
}

func (s *Service) downloadVerified(ctx context.Context, assetURL, destPath, expectedSHA256 string) error {
	expected := strings.ToLower(strings.TrimSpace(expectedSHA256))
	if len(expected) != 64 {
		return errors.New("manifest asset is missing a valid SHA-256 checksum")
	}

	reqCtx, cancel := context.WithTimeout(ctx, downloadTimeout)
	defer cancel()

	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, assetURL, nil)
	if err != nil {
		return fmt.Errorf("invalid asset URL: %w", err)
	}
	req.Header.Set("User-Agent", "Validex/"+s.currentVersion())

	resp, err := s.httpClient().Do(req)
	if err != nil {
		return fmt.Errorf("download update package: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("download update package returned HTTP %d", resp.StatusCode)
	}

	out, err := os.OpenFile(destPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755)
	if err != nil {
		return fmt.Errorf("create staged update file: %w", err)
	}
	hasher := sha256.New()
	written, copyErr := io.Copy(io.MultiWriter(out, hasher), io.LimitReader(resp.Body, maxAssetBytes+1))
	closeErr := out.Close()
	if copyErr != nil {
		return fmt.Errorf("write update package: %w", copyErr)
	}
	if closeErr != nil {
		return fmt.Errorf("close update package: %w", closeErr)
	}
	if written > maxAssetBytes {
		return fmt.Errorf("update package exceeds maximum allowed size")
	}

	actual := hex.EncodeToString(hasher.Sum(nil))
	if actual != expected {
		return fmt.Errorf("SHA-256 checksum mismatch (expected %s, got %s)", expected[:12], actual[:12])
	}
	return nil
}

func applyWindowsBinaryUpdate(exePath, newBinaryPath string, relaunch bool) error {
	dir := filepath.Dir(exePath)
	stagedPath := filepath.Join(dir, filepath.Base(exePath)+".new")
	if err := copyFile(newBinaryPath, stagedPath, 0o755); err != nil {
		return fmt.Errorf("stage Windows executable (folder may be read-only): %w", err)
	}

	backupPath := exePath + ".old"
	_ = os.Remove(backupPath)
	if err := os.Rename(exePath, backupPath); err != nil {
		_ = os.Remove(stagedPath)
		return fmt.Errorf("backup running executable: %w", err)
	}
	if err := os.Rename(stagedPath, exePath); err != nil {
		_ = os.Rename(backupPath, exePath)
		_ = os.Remove(stagedPath)
		return fmt.Errorf("replace Windows executable: %w", err)
	}

	if relaunch {
		// Wait briefly for current process to exit, then relaunch new exe.
		script := fmt.Sprintf(`ping 127.0.0.1 -n 2 > NUL & start "" "%s"`, exePath)
		cmd := exec.Command("cmd", "/C", script)
		_ = cmd.Start()
	}
	return nil
}

func applyUnixBinaryUpdate(exePath, newBinaryPath string, relaunch bool) error {
	dir := filepath.Dir(exePath)
	stagedPath := filepath.Join(dir, "."+filepath.Base(exePath)+".new")
	if err := copyFile(newBinaryPath, stagedPath, 0o755); err != nil {
		return fmt.Errorf("stage binary: %w", err)
	}
	if err := os.Rename(stagedPath, exePath); err != nil {
		_ = os.Remove(stagedPath)
		return fmt.Errorf("replace binary: %w", err)
	}
	if relaunch {
		script := fmt.Sprintf(`sleep 1; exec %s >/dev/null 2>&1 &`, shellQuote(exePath))
		cmd := exec.Command("/bin/sh", "-c", script)
		_ = cmd.Start()
	}
	return nil
}

func findMacAppBundle(exePath string) (string, bool) {
	cleaned := filepath.Clean(exePath)
	// Standard layout: /Applications/Validex.app/Contents/MacOS/validex
	macOSDir := filepath.Dir(cleaned)
	contentsDir := filepath.Dir(macOSDir)
	bundleDir := filepath.Dir(contentsDir)
	if filepath.Base(macOSDir) == "MacOS" &&
		filepath.Base(contentsDir) == "Contents" &&
		strings.HasSuffix(bundleDir, ".app") {
		return bundleDir, true
	}
	return "", false
}

func findMacAppExecutable(appBundle string) (string, error) {
	candidates := []string{
		filepath.Join(appBundle, "Contents", "MacOS", "Validex"),
		filepath.Join(appBundle, "Contents", "MacOS", "validex"),
	}
	for _, candidate := range candidates {
		info, err := os.Stat(candidate)
		if err == nil && !info.IsDir() {
			return candidate, nil
		}
	}
	return "", fmt.Errorf("extracted %s is missing Contents/MacOS/Validex executable", filepath.Base(appBundle))
}

func applyDarwinUpdate(exePath, downloadedPath, tmpDir, kind string, relaunch bool) (bool, error) {
	appBundle, inBundle := findMacAppBundle(exePath)
	if kind == "binary" {
		return false, applyUnixBinaryUpdate(exePath, downloadedPath, relaunch)
	}

	extractDir := filepath.Join(tmpDir, "extracted")
	if err := unzipArchive(downloadedPath, extractDir); err != nil {
		return false, fmt.Errorf("extract macOS update archive: %w", err)
	}

	newAppBundle, err := locateAppBundle(extractDir)
	if err != nil {
		return false, err
	}
	newBinary, err := findMacAppExecutable(newAppBundle)
	if err != nil {
		return false, err
	}
	if err := os.Chmod(newBinary, 0o755); err != nil {
		return false, fmt.Errorf("mark extracted macOS executable runnable: %w", err)
	}

	// If launched as a standalone Mach-O binary (outside Validex.app), replace
	// the binary directly using the extracted Mach-O executable, never the .zip.
	if !inBundle {
		return false, applyUnixBinaryUpdate(exePath, newBinary, relaunch)
	}

	// Verify whether the parent folder (e.g. ~/Applications or admin /Applications)
	// is writable, or whether we can update Validex.app/Contents in-place (common
	// on corporate macOS where /Applications is root:admin 775 while Validex.app
	// itself is owned by the current user).
	parentDir := filepath.Dir(appBundle)
	parentErr := probeDirWritable(parentDir)
	inPlaceContentsSwap := false
	if parentErr != nil {
		if bundleErr := probeDirWritable(appBundle); bundleErr == nil {
			inPlaceContentsSwap = true
		} else {
			return false, fmt.Errorf("cannot write to %s or %s (move Validex.app to ~/Applications for automatic updates): %w", parentDir, appBundle, parentErr)
		}
	}

	if !relaunch {
		// In non-relaunching unit tests or CLI mode, swap synchronously.
		if inPlaceContentsSwap {
			oldContents := filepath.Join(appBundle, "Contents")
			newContents := filepath.Join(newAppBundle, "Contents")
			stagedContents := filepath.Join(appBundle, "Contents.new")
			backupContents := filepath.Join(appBundle, "Contents.bak")
			_ = os.RemoveAll(stagedContents)
			_ = os.RemoveAll(backupContents)
			if err := moveDir(newContents, stagedContents); err != nil {
				_ = os.RemoveAll(stagedContents)
				return false, fmt.Errorf("stage updated app Contents: %w", err)
			}
			if err := os.Rename(oldContents, backupContents); err != nil {
				_ = os.RemoveAll(stagedContents)
				return false, fmt.Errorf("backup existing app Contents: %w", err)
			}
			if err := os.Rename(stagedContents, oldContents); err != nil {
				_ = os.Rename(backupContents, oldContents)
				_ = os.RemoveAll(stagedContents)
				return false, fmt.Errorf("install updated app Contents: %w", err)
			}
			_ = os.RemoveAll(backupContents)
			return false, nil
		}

		backup := appBundle + ".bak"
		_ = os.RemoveAll(backup)
		if err := os.Rename(appBundle, backup); err != nil {
			return false, fmt.Errorf("backup existing app bundle: %w", err)
		}
		if err := moveDir(newAppBundle, appBundle); err != nil {
			_ = os.Rename(backup, appBundle)
			return false, fmt.Errorf("install new app bundle: %w", err)
		}
		_ = os.RemoveAll(backup)
		return false, nil
	}

	// Spawn a detached shell script that waits for this PID to exit,
	// swaps Validex.app (or Validex.app/Contents when /Applications is read-only)
	// with automatic rollback on failure, clears quarantine, and reopens the app.
	pid := os.Getpid()
	var helperScript string
	if inPlaceContentsSwap {
		oldContents := filepath.Join(appBundle, "Contents")
		newContents := filepath.Join(newAppBundle, "Contents")
		stagedContents := filepath.Join(appBundle, "Contents.new")
		backupContents := filepath.Join(appBundle, "Contents.bak")
		helperScript = fmt.Sprintf(`
PID=%d
APP=%s
OLD_CONTENTS=%s
NEW_CONTENTS=%s
STAGED_CONTENTS=%s
BACKUP_CONTENTS=%s
TMPDIR_CLEAN=%s
TRIES=0
while kill -0 "$PID" 2>/dev/null; do
  TRIES=$((TRIES + 1))
  if [ "$TRIES" -ge 300 ]; then
    exit 1
  fi
  sleep 0.2
done
sleep 0.3
rm -rf "$STAGED_CONTENTS" "$BACKUP_CONTENTS"
if (ditto "$NEW_CONTENTS" "$STAGED_CONTENTS" 2>/dev/null || cp -Rp "$NEW_CONTENTS" "$STAGED_CONTENTS"); then
  if mv "$OLD_CONTENTS" "$BACKUP_CONTENTS"; then
    if mv "$STAGED_CONTENTS" "$OLD_CONTENTS"; then
      rm -rf "$BACKUP_CONTENTS"
    else
      mv "$BACKUP_CONTENTS" "$OLD_CONTENTS" 2>/dev/null || true
      rm -rf "$STAGED_CONTENTS" "$TMPDIR_CLEAN"
      exit 1
    fi
  else
    rm -rf "$STAGED_CONTENTS" "$TMPDIR_CLEAN"
    exit 1
  fi
else
  rm -rf "$STAGED_CONTENTS" "$TMPDIR_CLEAN"
  exit 1
fi
xattr -dr com.apple.quarantine "$APP" 2>/dev/null || true
touch "$APP" 2>/dev/null || true
rm -rf "$TMPDIR_CLEAN"
open -n "$APP"
`,
			pid,
			shellQuote(appBundle),
			shellQuote(oldContents),
			shellQuote(newContents),
			shellQuote(stagedContents),
			shellQuote(backupContents),
			shellQuote(tmpDir),
		)
	} else {
		backup := appBundle + ".bak"
		helperScript = fmt.Sprintf(`
PID=%d
APP=%s
NEW_APP=%s
BACKUP=%s
TMPDIR_CLEAN=%s
TRIES=0
while kill -0 "$PID" 2>/dev/null; do
  TRIES=$((TRIES + 1))
  if [ "$TRIES" -ge 300 ]; then
    exit 1
  fi
  sleep 0.2
done
sleep 0.3
rm -rf "$BACKUP"
if mv "$APP" "$BACKUP"; then
  if mv "$NEW_APP" "$APP"; then
    rm -rf "$BACKUP"
  else
    mv "$BACKUP" "$APP" 2>/dev/null || true
    rm -rf "$TMPDIR_CLEAN"
    exit 1
  fi
else
  rm -rf "$TMPDIR_CLEAN"
  exit 1
fi
xattr -dr com.apple.quarantine "$APP" 2>/dev/null || true
touch "$APP" 2>/dev/null || true
rm -rf "$TMPDIR_CLEAN"
open -n "$APP"
`,
			pid,
			shellQuote(appBundle),
			shellQuote(newAppBundle),
			shellQuote(backup),
			shellQuote(tmpDir),
		)
	}
	cmd := exec.Command("/bin/sh", "-c", helperScript)
	if err := cmd.Start(); err != nil {
		return false, fmt.Errorf("launch macOS update swap helper: %w", err)
	}
	return true, nil
}

func probeDirWritable(dir string) error {
	probe, err := os.CreateTemp(dir, ".validex-update-check-*")
	if err != nil {
		return err
	}
	name := probe.Name()
	_ = probe.Close()
	_ = os.Remove(name)
	return nil
}

func moveDir(src, dst string) error {
	if err := os.Rename(src, dst); err == nil {
		return nil
	}
	cmd := exec.Command("/bin/mv", src, dst)
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("move %s to %s: %w (%s)", src, dst, err, strings.TrimSpace(string(out)))
	}
	return nil
}

func locateAppBundle(root string) (string, error) {
	var found string
	err := filepath.WalkDir(root, func(p string, d os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return nil
		}
		if d.IsDir() {
			name := d.Name()
			if name == "__MACOSX" {
				return filepath.SkipDir
			}
			if strings.HasSuffix(name, ".app") && !strings.HasPrefix(name, "._") {
				if _, execErr := findMacAppExecutable(p); execErr == nil {
					found = p
					return filepath.SkipAll
				}
			}
		}
		return nil
	})
	if err != nil {
		return "", err
	}
	if found == "" {
		return "", errors.New("update archive does not contain a valid Validex.app bundle")
	}
	return found, nil
}

func unzipArchive(zipPath, destDir string) error {
	reader, err := zip.OpenReader(zipPath)
	if err != nil {
		return err
	}
	defer reader.Close()

	cleanDest := filepath.Clean(destDir) + string(os.PathSeparator)
	for _, f := range reader.File {
		target := filepath.Join(destDir, f.Name)
		cleanTarget := filepath.Clean(target)
		if !strings.HasPrefix(cleanTarget, cleanDest) && cleanTarget != filepath.Clean(destDir) {
			return fmt.Errorf("illegal path in update archive: %q", f.Name)
		}
		if f.FileInfo().IsDir() {
			if err := os.MkdirAll(cleanTarget, f.Mode()|0o755); err != nil {
				return err
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(cleanTarget), 0o755); err != nil {
			return err
		}
		rc, err := f.Open()
		if err != nil {
			return err
		}
		mode := f.Mode()
		if mode == 0 {
			mode = 0o644
		}
		out, err := os.OpenFile(cleanTarget, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode)
		if err != nil {
			_ = rc.Close()
			return err
		}
		_, copyErr := io.Copy(out, io.LimitReader(rc, maxAssetBytes))
		closeErr := out.Close()
		_ = rc.Close()
		if copyErr != nil {
			return copyErr
		}
		if closeErr != nil {
			return closeErr
		}
	}
	return nil
}

func copyFile(src, dst string, mode os.FileMode) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		_ = out.Close()
		_ = os.Remove(dst)
		return err
	}
	return out.Close()
}

func shellQuote(value string) string {
	return "'" + strings.ReplaceAll(value, "'", `'\''`) + "'"
}
