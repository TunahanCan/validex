package canbridge

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const (
	storageConfigFileName     = "storage-config.json"
	environmentsFileName      = "environments.json"
	workspaceSettingsFileName = "workspace-settings.json"
	maxWorkspaceFileBytes     = 16 << 20 // 16 MiB
)

type persistedStorageConfig struct {
	DataDir string `json:"dataDir"`
}

// DataDirectoryInfo describes the active folder where Validex reads and writes
// collections, environments, APIs, and workspace settings JSON files.
type DataDirectoryInfo struct {
	Path       string   `json:"path"`
	Configured bool     `json:"configured"`
	Portable   bool     `json:"portable"`
	Files      []string `json:"files"`
}

// ChooseDataDirectoryInput configures changing or confirming the data folder.
type ChooseDataDirectoryInput struct {
	Mode             string `json:"mode,omitempty"` // "pick" (default) | "use-default"
	EnvironmentsJSON string `json:"environmentsJson,omitempty"`
	SettingsJSON     string `json:"settingsJson,omitempty"`
}

// ChooseDataDirectoryResult returns the active folder and any JSON state loaded
// from an existing workspace folder.
type ChooseDataDirectoryResult struct {
	Path             string `json:"path"`
	Configured       bool   `json:"configured"`
	Canceled         bool   `json:"canceled"`
	LoadedExisting   bool   `json:"loadedExisting"`
	EnvironmentsJSON string `json:"environmentsJson,omitempty"`
	SettingsJSON     string `json:"settingsJson,omitempty"`
	Error            string `json:"error,omitempty"`
}

// WorkspaceFilesSnapshot contains JSON files stored inside the active data folder.
type WorkspaceFilesSnapshot struct {
	Path             string `json:"path"`
	Configured       bool   `json:"configured"`
	EnvironmentsJSON string `json:"environmentsJson,omitempty"`
	SettingsJSON     string `json:"settingsJson,omitempty"`
	Error            string `json:"error,omitempty"`
}

// SaveWorkspaceFilesInput holds the JSON payloads written into the active data folder.
type SaveWorkspaceFilesInput struct {
	EnvironmentsJSON string `json:"environmentsJson,omitempty"`
	SettingsJSON     string `json:"settingsJson,omitempty"`
}

// SaveWorkspaceFilesResult confirms disk persistence of workspace JSON files.
type SaveWorkspaceFilesResult struct {
	Saved bool   `json:"saved"`
	Path  string `json:"path,omitempty"`
	Error string `json:"error,omitempty"`
}

// SetDataDirectoryCallbacks wires OS folder open and directory-change hooks from
// the native desktop shell.
func (b *Bridge) SetDataDirectoryCallbacks(openDir func(string) error, onChanged func(string)) {
	if b == nil {
		return
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	b.openDir = openDir
	b.onDataDirChanged = onChanged
}

func defaultStorageConfigPath() (string, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		home, homeErr := os.UserHomeDir()
		if homeErr != nil {
			return "", err
		}
		base = filepath.Join(home, ".config")
	}
	return filepath.Join(base, collectionLibraryDirectoryName, storageConfigFileName), nil
}

func (b *Bridge) storageConfigPath() (string, error) {
	if b != nil && b.storageConfigPathFn != nil {
		return b.storageConfigPathFn()
	}
	return defaultStorageConfigPath()
}

// ResolveSavedDataDir returns the user's previously chosen data folder from
// storage-config.json, if configured and valid.
func ResolveSavedDataDir() (string, bool) {
	cfgPath, err := defaultStorageConfigPath()
	if err != nil {
		return "", false
	}
	return readSavedDataDirFromFile(cfgPath)
}

func readSavedDataDirFromFile(cfgPath string) (string, bool) {
	raw, err := os.ReadFile(cfgPath)
	if err != nil {
		return "", false
	}
	var cfg persistedStorageConfig
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return "", false
	}
	cleaned, err := cleanCollectionLibraryDataDir(cfg.DataDir)
	if err != nil {
		return "", false
	}
	return cleaned, true
}

func writeSavedDataDirToFile(cfgPath, dataDir string) error {
	cleaned, err := cleanCollectionLibraryDataDir(dataDir)
	if err != nil {
		return err
	}
	payload, err := json.MarshalIndent(persistedStorageConfig{DataDir: cleaned}, "", "  ")
	if err != nil {
		return err
	}
	payload = append(payload, '\n')
	if err := os.MkdirAll(filepath.Dir(cfgPath), 0o700); err != nil {
		return err
	}
	return atomicWriteFile(cfgPath, payload)
}

func (b *Bridge) activeDataDir() (string, error) {
	if override := strings.TrimSpace(os.Getenv(collectionLibraryDataDirEnv)); override != "" {
		return cleanCollectionLibraryDataDir(override)
	}
	cfgPath, err := b.storageConfigPath()
	if err == nil {
		if saved, ok := readSavedDataDirFromFile(cfgPath); ok {
			return saved, nil
		}
	}
	base, err := os.UserConfigDir()
	if err != nil {
		home, homeErr := os.UserHomeDir()
		if homeErr != nil {
			return "", err
		}
		base = filepath.Join(home, ".config")
	}
	return cleanCollectionLibraryDataDir(filepath.Join(base, collectionLibraryDirectoryName))
}

func (b *Bridge) isDataDirConfigured() bool {
	if isPortableModeEnv() {
		return true
	}
	cfgPath, err := b.storageConfigPath()
	if err != nil {
		return false
	}
	_, ok := readSavedDataDirFromFile(cfgPath)
	return ok
}

// GetDataDirectory returns the active storage folder path and whether the user
// has already explicitly chosen/confirmed a folder.
func (b *Bridge) GetDataDirectory() DataDirectoryInfo {
	dir, _ := b.activeDataDir()
	return DataDirectoryInfo{
		Path:       dir,
		Configured: b.isDataDirConfigured(),
		Portable:   isPortableModeEnv(),
		Files: []string{
			collectionLibraryFilename,
			environmentsFileName,
			workspaceSettingsFileName,
		},
	}
}

// OpenDataDirectory opens the active storage folder in Finder / Explorer.
func (b *Bridge) OpenDataDirectory() bool {
	dir, err := b.activeDataDir()
	if err != nil || dir == "" {
		return false
	}
	_ = os.MkdirAll(dir, 0o700)
	b.mu.Lock()
	openFn := b.openDir
	b.mu.Unlock()
	if openFn == nil {
		return false
	}
	return openFn(dir) == nil
}

// LoadWorkspaceFiles reads environments.json and workspace-settings.json from
// the active data folder if they exist.
func (b *Bridge) LoadWorkspaceFiles() WorkspaceFilesSnapshot {
	dir, err := b.activeDataDir()
	if err != nil {
		return WorkspaceFilesSnapshot{Error: err.Error()}
	}
	envJSON, err := readOptionalJSONFile(filepath.Join(dir, environmentsFileName))
	if err != nil {
		return WorkspaceFilesSnapshot{Path: dir, Configured: b.isDataDirConfigured(), Error: err.Error()}
	}
	settingsJSON, err := readOptionalJSONFile(filepath.Join(dir, workspaceSettingsFileName))
	if err != nil {
		return WorkspaceFilesSnapshot{Path: dir, Configured: b.isDataDirConfigured(), Error: err.Error()}
	}
	return WorkspaceFilesSnapshot{
		Path:             dir,
		Configured:       b.isDataDirConfigured(),
		EnvironmentsJSON: envJSON,
		SettingsJSON:     settingsJSON,
	}
}

// SaveWorkspaceFiles writes pretty-printed environments.json and
// workspace-settings.json into the active data folder.
func (b *Bridge) SaveWorkspaceFiles(input SaveWorkspaceFilesInput) SaveWorkspaceFilesResult {
	dir, err := b.activeDataDir()
	if err != nil {
		return SaveWorkspaceFilesResult{Error: err.Error()}
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return SaveWorkspaceFilesResult{Path: dir, Error: fmt.Sprintf("prepare data folder: %v", err)}
	}
	if strings.TrimSpace(input.EnvironmentsJSON) != "" {
		if err := writePrettyJSONFile(filepath.Join(dir, environmentsFileName), input.EnvironmentsJSON); err != nil {
			return SaveWorkspaceFilesResult{Path: dir, Error: fmt.Sprintf("write %s: %v", environmentsFileName, err)}
		}
	}
	if strings.TrimSpace(input.SettingsJSON) != "" {
		if err := writePrettyJSONFile(filepath.Join(dir, workspaceSettingsFileName), input.SettingsJSON); err != nil {
			return SaveWorkspaceFilesResult{Path: dir, Error: fmt.Sprintf("write %s: %v", workspaceSettingsFileName, err)}
		}
	}
	return SaveWorkspaceFilesResult{
		Saved: true,
		Path:  dir,
	}
}

// ChooseDataDirectory lets the user pick a folder (or confirm the default
// folder) where collections, environments, APIs, and settings JSON files live.
func (b *Bridge) ChooseDataDirectory(input ChooseDataDirectoryInput) ChooseDataDirectoryResult {
	currentDir, err := b.activeDataDir()
	if err != nil {
		return ChooseDataDirectoryResult{Error: err.Error()}
	}

	targetDir := currentDir
	mode := strings.ToLower(strings.TrimSpace(input.Mode))
	if mode == "" || mode == "pick" {
		b.mu.Lock()
		picker := b.dirPicker
		b.mu.Unlock()
		if picker == nil {
			return ChooseDataDirectoryResult{
				Path:       currentDir,
				Configured: b.isDataDirConfigured(),
				Error:      "Native folder picker is only available in the desktop app.",
			}
		}
		ctx := b.operationContext()
		if ctx == nil {
			ctx = context.Background()
		}
		picked, pickErr := picker(ctx, "Select Validex Data Folder", currentDir)
		if pickErr != nil {
			return ChooseDataDirectoryResult{
				Path:       currentDir,
				Configured: b.isDataDirConfigured(),
				Error:      pickErr.Error(),
			}
		}
		if strings.TrimSpace(picked) == "" {
			return ChooseDataDirectoryResult{
				Path:       currentDir,
				Configured: b.isDataDirConfigured(),
				Canceled:   true,
			}
		}
		cleaned, cleanErr := cleanCollectionLibraryDataDir(picked)
		if cleanErr != nil {
			return ChooseDataDirectoryResult{
				Path:       currentDir,
				Configured: b.isDataDirConfigured(),
				Error:      cleanErr.Error(),
			}
		}
		targetDir = cleaned
	}

	if err := os.MkdirAll(targetDir, 0o700); err != nil {
		return ChooseDataDirectoryResult{
			Path:       currentDir,
			Configured: b.isDataDirConfigured(),
			Error:      fmt.Sprintf("cannot access folder %s: %v", targetDir, err),
		}
	}

	// Verify folder is writable before committing the switch.
	probe, probeErr := os.CreateTemp(targetDir, ".validex-write-test-*")
	if probeErr != nil {
		return ChooseDataDirectoryResult{
			Path:       currentDir,
			Configured: b.isDataDirConfigured(),
			Error:      fmt.Sprintf("folder is not writable: %v", probeErr),
		}
	}
	probeName := probe.Name()
	_ = probe.Close()
	_ = os.Remove(probeName)

	// Detect whether the target folder already contains Validex workspace files.
	existingEnv, _ := readOptionalJSONFile(filepath.Join(targetDir, environmentsFileName))
	existingSettings, _ := readOptionalJSONFile(filepath.Join(targetDir, workspaceSettingsFileName))
	_, colStatErr := os.Stat(filepath.Join(targetDir, collectionLibraryFilename))
	hasExistingCollections := colStatErr == nil
	loadedExisting := existingEnv != "" || existingSettings != "" || hasExistingCollections

	// If switching to a brand-new folder, copy existing collection-library.json
	// so the user never loses their saved collections.
	if targetDir != currentDir && !hasExistingCollections {
		oldColPath := filepath.Join(currentDir, collectionLibraryFilename)
		if rawCol, readErr := os.ReadFile(oldColPath); readErr == nil && len(rawCol) > 0 {
			_ = atomicWriteFile(filepath.Join(targetDir, collectionLibraryFilename), rawCol)
		}
	}

	// Persist current environments/settings into the chosen folder if it didn't
	// already contain them, so all JSON files appear immediately.
	if existingEnv == "" && strings.TrimSpace(input.EnvironmentsJSON) != "" {
		_ = writePrettyJSONFile(filepath.Join(targetDir, environmentsFileName), input.EnvironmentsJSON)
	}
	if existingSettings == "" && strings.TrimSpace(input.SettingsJSON) != "" {
		_ = writePrettyJSONFile(filepath.Join(targetDir, workspaceSettingsFileName), input.SettingsJSON)
	}

	if err := os.Setenv(collectionLibraryDataDirEnv, targetDir); err != nil {
		return ChooseDataDirectoryResult{
			Path:       currentDir,
			Configured: b.isDataDirConfigured(),
			Error:      err.Error(),
		}
	}
	if cfgPath, cfgErr := b.storageConfigPath(); cfgErr == nil {
		_ = writeSavedDataDirToFile(cfgPath, targetDir)
	}

	b.mu.Lock()
	onChanged := b.onDataDirChanged
	b.mu.Unlock()
	if onChanged != nil {
		onChanged(targetDir)
	}

	return ChooseDataDirectoryResult{
		Path:             targetDir,
		Configured:       true,
		Canceled:         false,
		LoadedExisting:   loadedExisting,
		EnvironmentsJSON: existingEnv,
		SettingsJSON:     existingSettings,
	}
}

func readOptionalJSONFile(path string) (string, error) {
	info, err := os.Stat(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return "", nil
		}
		return "", err
	}
	if info.IsDir() {
		return "", fmt.Errorf("%s is a directory", filepath.Base(path))
	}
	if info.Size() > maxWorkspaceFileBytes {
		return "", fmt.Errorf("%s exceeds maximum allowed size", filepath.Base(path))
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(raw)), nil
}

func writePrettyJSONFile(path, rawJSON string) error {
	if len(rawJSON) > maxWorkspaceFileBytes {
		return errors.New("payload exceeds maximum allowed size")
	}
	var pretty bytes.Buffer
	if err := json.Indent(&pretty, []byte(rawJSON), "", "  "); err != nil {
		return fmt.Errorf("invalid JSON: %w", err)
	}
	pretty.WriteByte('\n')
	return atomicWriteFile(path, pretty.Bytes())
}

func atomicWriteFile(target string, data []byte) error {
	dir := filepath.Dir(target)
	tmp, err := os.CreateTemp(dir, "."+filepath.Base(target)+".*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpPath)
		return err
	}
	if err := tmp.Chmod(0o600); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpPath)
		return err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpPath)
		return err
	}
	if err := os.Rename(tmpPath, target); err != nil {
		_ = os.Remove(tmpPath)
		return err
	}
	return nil
}
