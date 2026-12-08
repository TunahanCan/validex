package canbridge

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestWorkspaceDataDirectoryChooseSaveAndLoad(t *testing.T) {
	root := t.TempDir()
	initialDir := filepath.Join(root, "initial")
	chosenDir := filepath.Join(root, "my-validex-workspace")
	existingDir := filepath.Join(root, "team-workspace")
	cfgPath := filepath.Join(root, "config", "storage-config.json")

	if err := os.MkdirAll(initialDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(initialDir, collectionLibraryFilename), []byte(`{"version":1,"collections":[]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv(collectionLibraryDataDirEnv, initialDir)

	b := NewBridge()
	b.storageConfigPathFn = func() (string, error) { return cfgPath, nil }

	var changedTo string
	var openedDir string
	b.SetDataDirectoryCallbacks(
		func(dir string) error { openedDir = dir; return nil },
		func(dir string) { changedTo = dir },
	)

	info := b.GetDataDirectory()
	if info.Configured || info.Path != initialDir {
		t.Fatalf("unexpected initial DataDirectoryInfo: %+v", info)
	}

	// Pick a brand-new folder -> should migrate collection-library.json and write environments.json + workspace-settings.json
	b.SetFileDialogs(FileDialogCallbacks{
		ChooseDirectory: func(_ context.Context, _, _ string) (string, error) {
			return chosenDir, nil
		},
	})
	res := b.ChooseDataDirectory(ChooseDataDirectoryInput{
		Mode:             "pick",
		EnvironmentsJSON: `{"activeEnvironmentID":"prod","globalVariables":{"REGION":"tr"}}`,
		SettingsJSON:     `{"theme":"dark","defaultTimeoutMs":600000}`,
	})
	if res.Error != "" || res.Canceled || !res.Configured || res.Path != chosenDir {
		t.Fatalf("ChooseDataDirectory failed: %+v", res)
	}
	if changedTo != chosenDir {
		t.Fatalf("onDataDirChanged got %q, want %q", changedTo, chosenDir)
	}
	for _, name := range []string{collectionLibraryFilename, environmentsFileName, workspaceSettingsFileName} {
		if _, err := os.Stat(filepath.Join(chosenDir, name)); err != nil {
			t.Fatalf("expected %s in chosen folder: %v", name, err)
		}
	}
	if saved, ok := readSavedDataDirFromFile(cfgPath); !ok || saved != chosenDir {
		t.Fatalf("expected persisted storage-config %q, got %q (ok=%v)", chosenDir, saved, ok)
	}

	// Save updated workspace JSON and verify LoadWorkspaceFiles returns it
	saveRes := b.SaveWorkspaceFiles(SaveWorkspaceFilesInput{
		EnvironmentsJSON: `{"activeEnvironmentID":"staging","globalVariables":{"REGION":"eu"}}`,
	})
	if !saveRes.Saved || saveRes.Error != "" {
		t.Fatalf("SaveWorkspaceFiles failed: %+v", saveRes)
	}
	snap := b.LoadWorkspaceFiles()
	if snap.Error != "" || !strings.Contains(snap.EnvironmentsJSON, `"staging"`) {
		t.Fatalf("unexpected LoadWorkspaceFiles: %+v", snap)
	}

	// OpenDataDirectory invokes OS callback with active dir
	if !b.OpenDataDirectory() || openedDir != chosenDir {
		t.Fatalf("expected OpenDataDirectory to open %q, got %q", chosenDir, openedDir)
	}

	// Switch to an already-populated team folder -> should load its JSON instead of overwriting
	if err := os.MkdirAll(existingDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(existingDir, environmentsFileName), []byte(`{"activeEnvironmentID":"team-prod"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	b.SetFileDialogs(FileDialogCallbacks{
		ChooseDirectory: func(_ context.Context, _, _ string) (string, error) {
			return existingDir, nil
		},
	})
	teamRes := b.ChooseDataDirectory(ChooseDataDirectoryInput{
		Mode:             "pick",
		EnvironmentsJSON: `{"activeEnvironmentID":"should-not-overwrite"}`,
	})
	if teamRes.Error != "" || !teamRes.LoadedExisting || !strings.Contains(teamRes.EnvironmentsJSON, `"team-prod"`) {
		t.Fatalf("expected existing folder JSON to load, got %+v", teamRes)
	}
}
