package e2e

import (
	"testing"

	"github.com/chromedp/chromedp"
)

func TestDataFolderDialogAndWorkspaceFileSync(t *testing.T) {
	harness := newTestHarness(t)
	defer func() {
		if err := harness.close(); err != nil {
			t.Errorf("close browser harness: %v", err)
		}
	}()

	world := newBrowserWorld(harness)
	if err := world.openPage(); err != nil {
		t.Fatal(err)
	}
	if err := world.applicationShellIsReady(); err != nil {
		t.Fatal(err)
	}

	// Status bar pill displays the active data folder basename.
	if err := requestWaitFor(
		world,
		`document.querySelector('.statusbar-folder-btn')?.textContent?.includes('validex-e2e-data')`,
		"status bar folder pill shows active folder name",
	); err != nil {
		t.Fatal(err)
	}

	// Clicking the pill opens the Data Folder modal showing path and JSON files.
	if err := requestClick(world, `.statusbar-folder-btn`); err != nil {
		t.Fatalf("click data folder pill: %v", err)
	}
	if err := requestWaitFor(
		world,
		`Boolean(document.querySelector('dialog.storage-dialog[open] [data-data-folder-dialog]'))`,
		"data folder dialog opened",
	); err != nil {
		t.Fatal(err)
	}

	var dialogText string
	if err := world.run(chromedp.Evaluate(`document.querySelector('dialog.storage-dialog[open]')?.textContent || ''`, &dialogText)); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"/tmp/validex-e2e-data",
		"collection-library.json",
		"environments.json",
		"workspace-settings.json",
	} {
		if !containsSubstring(dialogText, want) {
			t.Fatalf("expected data folder dialog to contain %q, got:\n%s", want, dialogText)
		}
	}

	// Clicking Choose Folder switches the active directory and updates both dialog & status bar pill.
	if err := requestClick(world, `dialog.storage-dialog[open] [data-storage-action="pick"]`); err != nil {
		t.Fatalf("click choose folder: %v", err)
	}
	if err := requestWaitFor(
		world,
		`document.querySelector('dialog.storage-dialog[open] [data-storage-path]')?.textContent?.trim() === '/tmp/validex-e2e-custom'`,
		"dialog path updated after choosing folder",
	); err != nil {
		t.Fatal(err)
	}
	if err := requestWaitFor(
		world,
		`document.querySelector('.statusbar-folder-btn')?.textContent?.includes('validex-e2e-custom')`,
		"status bar pill updated after choosing folder",
	); err != nil {
		t.Fatal(err)
	}

	// Verify ChooseDataDirectory received both environmentsJson and settingsJson payloads.
	var receivedPayloads bool
	if err := world.run(chromedp.Evaluate(`(() => {
		const calls = window.__VALIDEX_E2E__.calls.filter((c) => c.method === "ChooseDataDirectory");
		const last = calls[calls.length - 1];
		return Boolean(last && last.input && typeof last.input.environmentsJson === "string" && last.input.environmentsJson.includes("schemaVersion") && typeof last.input.settingsJson === "string" && last.input.settingsJson.includes("schemaVersion"));
	})()`, &receivedPayloads)); err != nil {
		t.Fatal(err)
	}
	if !receivedPayloads {
		t.Fatal("expected ChooseDataDirectory to receive serialized environmentsJson and settingsJson")
	}
}

func containsSubstring(haystack, needle string) bool {
	if len(needle) == 0 {
		return true
	}
	for i := 0; i+len(needle) <= len(haystack); i++ {
		if haystack[i:i+len(needle)] == needle {
			return true
		}
	}
	return false
}
