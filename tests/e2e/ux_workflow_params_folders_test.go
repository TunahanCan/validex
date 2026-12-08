package e2e

import (
	"testing"

	"github.com/chromedp/chromedp"
)

func TestWelcomeNoWorkflowSmoothURLParamsAndNestedFolders(t *testing.T) {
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

	// 1. Welcome screen has NO unnecessary Workflow (.welcome-guide) card.
	var hasWorkflowGuide bool
	if err := world.run(chromedp.Evaluate(`Boolean(document.querySelector('.welcome-guide'))`, &hasWorkflowGuide)); err != nil {
		t.Fatal(err)
	}
	if hasWorkflowGuide {
		t.Fatal("expected unnecessary .welcome-guide workflow panel to be removed from welcome screen")
	}

	// 2. Open new request and test messy URL (missing scheme, leading/trailing spaces, fragment) + live query param editing.
	if err := requestClick(world, `[data-action="new-request"]`); err != nil {
		t.Fatal(err)
	}
	if err := requestWaitFor(world, `Boolean(document.querySelector('[name="url"]'))`, "url input ready"); err != nil {
		t.Fatal(err)
	}

	// Paste/type a messy URL without http://, with spaces and #fragment.
	if err := requestSetValue(world, `[name="url"]`, `  198.51.100.13:8081/api-web/rest/orders?dryRun=true#section  `, true); err != nil {
		t.Fatal(err)
	}

	// Send button must be immediately enabled with zero blocking validation error.
	if err := requestWaitFor(
		world,
		`(() => {
			const btn = document.querySelector('[data-request-form] .send-button[type="submit"]');
			return Boolean(btn && !btn.disabled);
		})()`,
		"send button enabled for messy URL without scheme",
	); err != nil {
		t.Fatal(err)
	}

	// Trigger blur so URL normalizes cleanly and query param row renders.
	if err := world.run(chromedp.Evaluate(`document.querySelector('[name="url"]')?.dispatchEvent(new FocusEvent('focusout', { bubbles: true }))`, nil)); err != nil {
		t.Fatal(err)
	}
	if err := requestWaitFor(
		world,
		`document.querySelector('[name="url"]')?.value === 'http://198.51.100.13:8081/api-web/rest/orders?dryRun=true'`,
		"URL auto-normalized with http://, trimmed spaces, stripped fragment",
	); err != nil {
		t.Fatal(err)
	}
	if err := requestWaitFor(
		world,
		`document.querySelector('[data-query-row="0"] [data-query-field="value"]')?.value === 'true'`,
		"query param dryRun=true parsed into Params table",
	); err != nil {
		t.Fatal(err)
	}

	// Edit query param value from true -> false and IMMEDIATELY click Send (no prior blur!).
	if err := requestSetValue(world, `[data-query-row="0"] [data-query-field="value"]`, `false`, false); err != nil {
		t.Fatal(err)
	}
	// Verify URL input updated LIVE before clicking Send.
	var liveURL string
	if err := world.run(chromedp.Evaluate(`document.querySelector('[name="url"]')?.value || ''`, &liveURL)); err != nil {
		t.Fatal(err)
	}
	if liveURL != "http://198.51.100.13:8081/api-web/rest/orders?dryRun=false" {
		t.Fatalf("expected live URL to sync query param value immediately, got %q", liveURL)
	}

	if err := requestClick(world, `[data-request-form] .send-button[type="submit"]`); err != nil {
		t.Fatal(err)
	}
	if err := requestWaitFor(
		world,
		`(() => {
			const calls = window.__VALIDEX_E2E__.calls.filter((c) => c.method === 'SendRequest');
			return calls.length > 0 && calls[calls.length - 1].input?.url === 'http://198.51.100.13:8081/api-web/rest/orders?dryRun=false';
		})()`,
		"SendRequest received updated dryRun=false query param value",
	); err != nil {
		t.Fatal(err)
	}

	// 3. Nested folders: Create collection -> create folder -> create subfolder inside folder -> save request into subfolder!
	if err := requestClick(world, `[data-action="new-collection"]`); err != nil {
		t.Fatal(err)
	}
	if err := requestWaitFor(world, `Boolean(document.querySelector('[data-create-collection-form] input[name="collectionName"]'))`, "new collection dialog"); err != nil {
		t.Fatal(err)
	}
	if err := requestSetValue(world, `[data-create-collection-form] input[name="collectionName"]`, `Payments`, false); err != nil {
		t.Fatal(err)
	}
	if err := requestClick(world, `[data-create-collection-form] button[type="submit"]`); err != nil {
		t.Fatal(err)
	}
	if err := requestWaitFor(
		world,
		`Boolean(document.querySelector('[data-library-kind="collection"] .tree-label')?.textContent?.includes('Payments'))`,
		"Payments collection created",
	); err != nil {
		t.Fatal(err)
	}

	// Open collection ... menu and click "New folder..."
	if err := requestClick(world, `[data-library-kind="collection"] [data-action="library-menu"]`); err != nil {
		t.Fatal(err)
	}
	if err := requestWaitFor(world, `Boolean(document.querySelector('.menu-content'))`, "collection menu opened"); err != nil {
		t.Fatal(err)
	}
	if err := world.run(chromedp.Evaluate(`(() => {
		const items = [...document.querySelectorAll('.menu-content [role="menuitem"]')];
		const btn = items.find((el) => /folder|klasör/i.test(el.textContent || ''));
		btn?.click();
	})()`, nil)); err != nil {
		t.Fatal(err)
	}
	if err := requestWaitFor(world, `Boolean(document.querySelector('[data-create-folder-form] input[name="folderName"]'))`, "create folder dialog"); err != nil {
		t.Fatal(err)
	}
	if err := requestSetValue(world, `[data-create-folder-form] input[name="folderName"]`, `Auth`, false); err != nil {
		t.Fatal(err)
	}
	if err := requestClick(world, `[data-create-folder-form] button[type="submit"]`); err != nil {
		t.Fatal(err)
	}
	if err := requestWaitFor(
		world,
		`Boolean([...document.querySelectorAll('[data-library-kind="folder"] .tree-label')].some((el) => el.textContent?.trim() === 'Auth'))`,
		"Auth folder appeared in tree even while empty",
	); err != nil {
		t.Fatal(err)
	}

	// Now create a SUBFOLDER ("OAuth") inside "Auth" folder!
	if err := requestClick(world, `[data-library-kind="folder"] [data-action="library-menu"]`); err != nil {
		t.Fatal(err)
	}
	if err := requestWaitFor(world, `Boolean(document.querySelector('.menu-content'))`, "folder menu opened"); err != nil {
		t.Fatal(err)
	}
	if err := world.run(chromedp.Evaluate(`(() => {
		const items = [...document.querySelectorAll('.menu-content [role="menuitem"]')];
		const btn = items.find((el) => /subfolder|alt klasör/i.test(el.textContent || ''));
		btn?.click();
	})()`, nil)); err != nil {
		t.Fatal(err)
	}
	if err := requestWaitFor(world, `Boolean(document.querySelector('[data-create-folder-form] input[name="folderName"]'))`, "create subfolder dialog"); err != nil {
		t.Fatal(err)
	}
	if err := requestSetValue(world, `[data-create-folder-form] input[name="folderName"]`, `OAuth`, false); err != nil {
		t.Fatal(err)
	}
	if err := requestClick(world, `[data-create-folder-form] button[type="submit"]`); err != nil {
		t.Fatal(err)
	}
	if err := requestWaitFor(
		world,
		`Boolean([...document.querySelectorAll('[data-library-kind="folder"] .tree-label')].some((el) => el.textContent?.trim() === 'OAuth'))`,
		"nested OAuth subfolder appeared inside Auth folder",
	); err != nil {
		t.Fatal(err)
	}

	// Save current request directly into Payments -> Auth / OAuth -> v2 (creating deeper subfolder from Save dialog!)
	if err := requestClick(world, `[data-action="save-request"]`); err != nil {
		t.Fatal(err)
	}
	if err := requestWaitFor(world, `Boolean(document.querySelector('[data-save-form] [data-save-folder-select]'))`, "save dialog shows folder select"); err != nil {
		t.Fatal(err)
	}
	if err := world.run(chromedp.Evaluate(`(() => {
		const select = document.querySelector('[data-save-form] [data-save-folder-select]');
		if (!select) return;
		const opt = [...select.options].find((o) => o.textContent?.includes('Auth / OAuth'));
		if (opt) {
			select.value = opt.value;
			select.dispatchEvent(new Event('change', { bubbles: true }));
		}
	})()`, nil)); err != nil {
		t.Fatal(err)
	}
	if err := requestSetValue(world, `[data-save-form] input[name="newFolder"]`, `v2`, false); err != nil {
		t.Fatal(err)
	}
	if err := requestClick(world, `[data-save-form] button[type="submit"]`); err != nil {
		t.Fatal(err)
	}
	if err := requestWaitFor(
		world,
		`Boolean([...document.querySelectorAll('[data-library-kind="folder"] .tree-label')].some((el) => el.textContent?.trim() === 'v2'))`,
		"deeper v2 subfolder created and visible in tree",
	); err != nil {
		t.Fatal(err)
	}
	if err := requestWaitFor(
		world,
		`Boolean(document.querySelector('[data-library-kind="request"]'))`,
		"saved request visible inside nested folder",
	); err != nil {
		t.Fatal(err)
	}
}
