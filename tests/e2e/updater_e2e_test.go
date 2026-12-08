package e2e

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/chromedp/chromedp"
)

func TestInAppUpdateCheckBadgeAndInstallDialog(t *testing.T) {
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
	_ = world.run(chromedp.Evaluate(`document.documentElement.dataset.theme = "dark"`, nil))

	if err := requestConfigureBridgeCall(
		world,
		"CheckForUpdates",
		map[string]any{
			"currentVersion":  "2.0.0",
			"latestVersion":   "2.1.0",
			"updateAvailable": true,
			"publishedAt":     "2026-12-07T14:00:00Z",
			"notes":           "Environments Pro (color badges, Bulk .env, $uuid dynamic variables), History tab, Stacked layout toggle, and in-app auto-update.",
			"platform":        "darwin-arm64",
			"assetFile":       "Validex-portable-2.1.0-darwin-arm64.zip",
			"assetUrl":        "https://releases.example.test/validex/raw/build/bin/Validex-portable-2.1.0-darwin-arm64.zip?at=refs%2Fheads%2Fmaster",
			"assetSize":       6815744,
			"assetSha256":     "9f86d081884c7d659a2feaa0c55ad015a3bf4f1b2b0b822cd15d6c15b0f00a08",
			"downloadPage":    "https://releases.example.test/validex/browse/build/bin",
			"canSelfUpdate":   true,
			"manifestUrl":     "https://releases.example.test/validex/raw/build/bin/release.json?at=refs%2Fheads%2Fmaster",
			"checkedAt":       "2026-12-07T14:00:01Z",
		},
	); err != nil {
		t.Fatal(err)
	}

	// Click version button in status bar to open Updates dialog
	if err := requestClick(world, `.statusbar-version-btn`); err != nil {
		t.Fatalf("click version button: %v", err)
	}
	if err := requestWaitFor(
		world,
		`Boolean(document.querySelector('dialog.update-dialog[open] [data-update-action="install"]'))`,
		"update dialog opened with Download & Update button",
	); err != nil {
		t.Fatal(err)
	}

	// Verify status bar update pill appeared too
	if err := requestWaitFor(
		world,
		`Boolean(document.querySelector('.statusbar-update-pill'))`,
		"status bar update badge rendered",
	); err != nil {
		t.Fatal(err)
	}

	// Capture screenshot of the Updates dialog
	if dir := os.Getenv("VALIDEX_E2E_SCREENSHOT_DIR"); dir != "" {
		var buf []byte
		if err := world.run(chromedp.Sleep(120*time.Millisecond), chromedp.CaptureScreenshot(&buf)); err == nil {
			_ = os.WriteFile(filepath.Join(dir, "check-update-dialog.png"), buf, 0o644)
		}
	}

	// Click Download & Update and verify verified/restarting banner
	if err := requestClick(world, `dialog.update-dialog [data-update-action="install"]`); err != nil {
		t.Fatalf("click install update: %v", err)
	}
	if err := requestWaitFor(
		world,
		`Boolean(document.querySelector('dialog.update-dialog .update-status-banner.tone-success'))`,
		"verified and restarting success banner shown",
	); err != nil {
		t.Fatal(err)
	}

	if errs := world.errors(); len(errs) > 0 {
		t.Fatalf("uncaught frontend errors: %v", errs)
	}
}
