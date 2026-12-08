package updater

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// DefaultManifestURL points to the optional default release manifest URL.
// It can be set at build time via -ldflags -X or at runtime via VALIDEX_UPDATE_URL.
var DefaultManifestURL = ""

// DefaultDownloadPage points to an optional fallback releases page URL.
var DefaultDownloadPage = ""

const ManifestSchemaVersion = 1

// Manifest describes the latest published Validex release and platform assets.
type Manifest struct {
	SchemaVersion int                   `json:"schemaVersion"`
	Version       string                `json:"version"`
	PublishedAt   string                `json:"publishedAt"`
	Notes         string                `json:"notes"`
	DownloadPage  string                `json:"downloadPage,omitempty"`
	Assets        map[string]AssetEntry `json:"assets"`
}

// AssetEntry describes one downloadable platform binary or archive.
type AssetEntry struct {
	File   string `json:"file"`
	URL    string `json:"url,omitempty"`
	SHA256 string `json:"sha256"`
	Size   int64  `json:"size"`
	Kind   string `json:"kind"` // "exe" | "macos-app-zip" | "binary"
}

// EffectiveManifestURL returns the configured update manifest URL.
func EffectiveManifestURL(override string) string {
	if trimmed := strings.TrimSpace(override); trimmed != "" {
		return trimmed
	}
	if envURL := strings.TrimSpace(os.Getenv("VALIDEX_UPDATE_URL")); envURL != "" {
		return envURL
	}
	return DefaultManifestURL
}

// ResolveAssetURL resolves an asset's download URL either from its explicit URL
// or relative to the manifest URL (preserving query parameters such as
// ?at=refs%2Fheads%2Fmaster).
func ResolveAssetURL(manifestURL string, asset AssetEntry) (string, error) {
	if explicit := strings.TrimSpace(asset.URL); explicit != "" {
		parsed, err := url.Parse(explicit)
		if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") {
			return "", fmt.Errorf("invalid asset url %q", explicit)
		}
		return parsed.String(), nil
	}
	fileName := strings.TrimSpace(asset.File)
	if fileName == "" {
		return "", fmt.Errorf("asset has neither url nor file")
	}
	base, err := url.Parse(strings.TrimSpace(manifestURL))
	if err != nil || (base.Scheme != "http" && base.Scheme != "https") {
		return "", fmt.Errorf("invalid manifest url %q", manifestURL)
	}
	resolved := *base
	dir := path.Dir(base.Path)
	if dir == "." || dir == "/" {
		resolved.Path = "/" + strings.TrimPrefix(fileName, "/")
	} else {
		resolved.Path = dir + "/" + strings.TrimPrefix(fileName, "/")
	}
	return resolved.String(), nil
}

// CompareVersions compares two semantic version strings (e.g. "2.0.0" vs "2.1.0").
// Returns -1 if a < b, 0 if equal, +1 if a > b.
func CompareVersions(a, b string) int {
	pa, okA := parseSemver(a)
	pb, okB := parseSemver(b)
	if !okA && !okB {
		return strings.Compare(strings.TrimSpace(a), strings.TrimSpace(b))
	}
	if !okA {
		return -1
	}
	if !okB {
		return 1
	}
	if pa.major != pb.major {
		return cmpInt(pa.major, pb.major)
	}
	if pa.minor != pb.minor {
		return cmpInt(pa.minor, pb.minor)
	}
	if pa.patch != pb.patch {
		return cmpInt(pa.patch, pb.patch)
	}
	// Release version > pre-release version (e.g. 2.1.0 > 2.1.0-rc.1)
	if pa.prerelease == "" && pb.prerelease != "" {
		return 1
	}
	if pa.prerelease != "" && pb.prerelease == "" {
		return -1
	}
	return strings.Compare(pa.prerelease, pb.prerelease)
}

type semver struct {
	major      int
	minor      int
	patch      int
	prerelease string
}

func parseSemver(raw string) (semver, bool) {
	s := strings.TrimSpace(raw)
	s = strings.TrimPrefix(s, "v")
	s = strings.TrimPrefix(s, "V")
	if s == "" {
		return semver{}, false
	}
	if plusIdx := strings.IndexByte(s, '+'); plusIdx >= 0 {
		s = s[:plusIdx]
	}
	var prerelease string
	if dashIdx := strings.IndexByte(s, '-'); dashIdx >= 0 {
		prerelease = s[dashIdx+1:]
		s = s[:dashIdx]
	}
	parts := strings.Split(s, ".")
	if len(parts) < 2 || len(parts) > 3 {
		return semver{}, false
	}
	major, err := strconv.Atoi(parts[0])
	if err != nil || major < 0 {
		return semver{}, false
	}
	minor, err := strconv.Atoi(parts[1])
	if err != nil || minor < 0 {
		return semver{}, false
	}
	patch := 0
	if len(parts) == 3 {
		patch, err = strconv.Atoi(parts[2])
		if err != nil || patch < 0 {
			return semver{}, false
		}
	}
	return semver{major: major, minor: minor, patch: patch, prerelease: prerelease}, true
}

func cmpInt(a, b int) int {
	if a < b {
		return -1
	}
	if a > b {
		return 1
	}
	return 0
}

// GenerateManifestOptions configures generation of build/bin/release.json.
type GenerateManifestOptions struct {
	BinDir       string
	Version      string
	Notes        string
	DownloadPage string
	OutputPath   string
}

// GenerateManifest inspects build/bin artifacts, hashes them with SHA-256,
// and writes release.json.
func GenerateManifest(opts GenerateManifestOptions) (Manifest, error) {
	binDir := strings.TrimSpace(opts.BinDir)
	if binDir == "" {
		binDir = filepath.Join("build", "bin")
	}
	version := strings.TrimSpace(opts.Version)
	if version == "" {
		return Manifest{}, fmt.Errorf("release version is required")
	}
	downloadPage := strings.TrimSpace(opts.DownloadPage)
	if downloadPage == "" {
		downloadPage = DefaultDownloadPage
	}

	candidates := []struct {
		platform string
		files    []string
		kind     string
	}{
		{
			"darwin-arm64",
			[]string{
				"macos/" + fmt.Sprintf("Validex-portable-%s-darwin-arm64.zip", version),
				fmt.Sprintf("Validex-portable-%s-darwin-arm64.zip", version),
			},
			"macos-app-zip",
		},
		{
			"darwin-amd64",
			[]string{
				"macos/" + fmt.Sprintf("Validex-portable-%s-darwin-amd64.zip", version),
				fmt.Sprintf("Validex-portable-%s-darwin-amd64.zip", version),
			},
			"macos-app-zip",
		},
		{
			"windows-amd64",
			[]string{
				"windows/validex.exe",
				"validex.exe",
			},
			"exe",
		},
		{
			"windows-arm64",
			[]string{
				"windows/" + fmt.Sprintf("validex-%s-windows-arm64.exe", version),
				fmt.Sprintf("validex-%s-windows-arm64.exe", version),
			},
			"exe",
		},
		{
			"linux-amd64",
			[]string{
				"linux/validex",
				"linux/validex-server",
				"validex-linux-amd64",
			},
			"binary",
		},
		{
			"linux-arm64",
			[]string{
				"linux/validex-arm64",
				"linux/validex-server-arm64",
			},
			"binary",
		},
	}

	assets := make(map[string]AssetEntry)
	for _, candidate := range candidates {
		for _, relFile := range candidate.files {
			fullPath := filepath.Join(binDir, filepath.FromSlash(relFile))
			info, err := os.Stat(fullPath)
			if err != nil || info.IsDir() {
				continue
			}
			digest, err := fileSHA256(fullPath)
			if err != nil {
				return Manifest{}, fmt.Errorf("hash %s: %w", relFile, err)
			}
			assets[candidate.platform] = AssetEntry{
				File:   relFile,
				SHA256: digest,
				Size:   info.Size(),
				Kind:   candidate.kind,
			}
			break
		}
	}

	manifest := Manifest{
		SchemaVersion: ManifestSchemaVersion,
		Version:       version,
		PublishedAt:   time.Now().UTC().Format(time.RFC3339),
		Notes:         strings.TrimSpace(opts.Notes),
		DownloadPage:  downloadPage,
		Assets:        assets,
	}

	outPath := strings.TrimSpace(opts.OutputPath)
	if outPath == "" {
		outPath = filepath.Join(binDir, "release.json")
	}
	encoded, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return Manifest{}, fmt.Errorf("marshal release manifest: %w", err)
	}
	encoded = append(encoded, '\n')
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return Manifest{}, fmt.Errorf("create manifest directory: %w", err)
	}
	if err := os.WriteFile(outPath, encoded, 0o644); err != nil {
		return Manifest{}, fmt.Errorf("write release manifest: %w", err)
	}
	return manifest, nil
}

func fileSHA256(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	hasher := sha256.New()
	if _, err := io.Copy(hasher, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(hasher.Sum(nil)), nil
}
