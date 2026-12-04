package e2e

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/chromedp/chromedp"
)

func TestEnvironmentsGlobalsDuplicateHistoryAndStackedLayout(t *testing.T) {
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
	if err := world.selectWorkspace("requests"); err != nil {
		t.Fatal(err)
	}

	// 1. Switch to Environments tab in sidebar
	if err := requestClick(world, `[data-section="environments"]`); err != nil {
		t.Fatalf("click environments tab: %v", err)
	}
	if err := requestWaitFor(
		world,
		`Boolean(document.querySelector('.sidebar-env-panel') && document.querySelector('[data-env-globals-card]'))`,
		"environments panel mounted",
	); err != nil {
		t.Fatal(err)
	}

	// 2. Add a Global Variable
	var addedGlobal bool
	if err := world.run(chromedp.Evaluate(`(() => {
		const form = document.querySelector('[data-env-add-var-form="__globals__"]');
		if (!form) return false;
		const key = form.querySelector('input[name="key"]');
		const val = form.querySelector('input[name="value"]');
		key.value = "globalHost";
		val.value = "https://global.example.test";
		form.requestSubmit();
		return true;
	})()`, &addedGlobal)); err != nil || !addedGlobal {
		t.Fatalf("submit global var failed: err=%v ok=%v", err, addedGlobal)
	}
	if err := requestWaitFor(
		world,
		`Boolean(document.querySelector('[data-env-var-scope="__globals__"][data-env-var-key="globalHost"]'))`,
		"globalHost variable added",
	); err != nil {
		t.Fatal(err)
	}

	// 3. Create custom environment "Staging"
	if err := requestClick(world, `[data-action="start-create-env"]`); err != nil {
		t.Fatalf("start create env: %v", err)
	}
	var createdEnv bool
	if err := world.run(chromedp.Evaluate(`(() => {
		const form = document.querySelector('[data-env-create-form]');
		if (!form) return false;
		const input = form.querySelector('input[name="name"]');
		input.value = "Staging";
		form.requestSubmit();
		return true;
	})()`, &createdEnv)); err != nil || !createdEnv {
		t.Fatalf("create Staging env failed: err=%v ok=%v", err, createdEnv)
	}
	if err := requestWaitFor(
		world,
		`(() => {
			const select = document.querySelector('select[data-environment]');
			return Boolean(select && [...select.options].some((o) => o.textContent.trim() === "Staging"));
		})()`,
		"Staging environment visible in topbar selector",
	); err != nil {
		t.Fatal(err)
	}

	// Add variable apiBase to Staging
	var stagingID string
	if err := world.run(chromedp.Evaluate(`(() => {
		const select = document.querySelector('select[data-environment]');
		return select ? select.value : "";
	})()`, &stagingID)); err != nil || stagingID == "" || stagingID == "none" {
		t.Fatalf("expected Staging to be active, got %q (err=%v)", stagingID, err)
	}

	var addedEnvVar bool
	if err := world.run(chromedp.Evaluate(`((envID) => {
		const form = document.querySelector('[data-env-add-var-form="' + envID + '"]');
		if (!form) return false;
		form.querySelector('input[name="key"]').value = "apiBase";
		form.querySelector('input[name="value"]').value = "https://staging.example.test";
		form.requestSubmit();
		return true;
	})(`+"`"+stagingID+"`"+`)`, &addedEnvVar)); err != nil || !addedEnvVar {
		t.Fatalf("add Staging var failed: err=%v ok=%v", err, addedEnvVar)
	}
	if err := requestWaitFor(
		world,
		`Boolean(document.querySelector('[data-env-var-key="apiBase"]'))`,
		"Staging apiBase variable rendered",
	); err != nil {
		t.Fatal(err)
	}

	// 4. Duplicate Staging -> "Staging (Copy)" with apiBase copied
	if err := requestClick(world, `[data-action="duplicate-env"][data-env-id="`+stagingID+`"]`); err != nil {
		t.Fatalf("click duplicate env: %v", err)
	}
	if err := requestWaitFor(
		world,
		`(() => {
			const select = document.querySelector('select[data-environment]');
			const opt = select && [...select.options].find((o) => o.textContent.includes("Staging (Copy)"));
			if (!opt) return false;
			const copyCard = document.querySelector('[data-env-card="' + opt.value + '"]');
			return Boolean(copyCard && copyCard.querySelector('[data-env-var-key="apiBase"]'));
		})()`,
		"duplicated Staging (Copy) with copied variables",
	); err != nil {
		t.Fatal(err)
	}

	// 5. Open a request using BOTH {{apiBase}} and {{globalHost}}
	if err := requestClick(world, `[data-action="new-request"]`); err != nil {
		t.Fatalf("new request: %v", err)
	}
	if err := requestWaitFor(
		world,
		`Boolean(document.querySelector('input[name="url"]'))`,
		"request workbench visible",
	); err != nil {
		t.Fatal(err)
	}

	var setURLOK bool
	if err := world.run(chromedp.Evaluate(`(() => {
		const input = document.querySelector('input[name="url"]');
		if (!input) return false;
		input.value = "{{apiBase}}/v1/health?origin={{globalHost}}";
		input.dispatchEvent(new Event("input", { bubbles: true }));
		return true;
	})()`, &setURLOK)); err != nil || !setURLOK {
		t.Fatalf("set url failed: err=%v ok=%v", err, setURLOK)
	}
	if err := requestWaitFor(
		world,
		`(() => {
			const sendBtn = document.querySelector('button.send-button[type="submit"]');
			return Boolean(sendBtn && !sendBtn.disabled);
		})()`,
		"send button enabled after resolving both env and global variables",
	); err != nil {
		t.Fatal(err)
	}

	// Save screenshot #1 (Dark theme: Environments + Globals + Duplicated env + Side-by-side workbench)
	if dir := os.Getenv("VALIDEX_E2E_SCREENSHOT_DIR"); dir != "" {
		var buf []byte
		if err := world.run(
			chromedp.Evaluate(`document.documentElement.dataset.theme = "dark"`, nil),
			chromedp.Sleep(120*time.Millisecond),
			chromedp.CaptureScreenshot(&buf),
		); err == nil {
			_ = os.WriteFile(filepath.Join(dir, "check-environments.png"), buf, 0o644)
		}
	}

	// 6. Test Side-by-side vs Stacked (Alt alta) Layout Toggle
	var horizOK bool
	if err := world.run(chromedp.Evaluate(`(() => {
		const wb = document.querySelector('.request-workbench');
		const req = document.querySelector('.request-editor');
		const res = document.querySelector('.response-pane');
		if (!wb || !req || !res) return false;
		const r1 = req.getBoundingClientRect();
		const r2 = res.getBoundingClientRect();
		return wb.classList.contains('response-horizontal') && r2.left >= r1.right - 2;
	})()`, &horizOK)); err != nil || !horizOK {
		t.Fatalf("expected horizontal side-by-side layout initially: err=%v ok=%v", err, horizOK)
	}

	if err := requestClick(world, `[data-action="set-response-placement"][data-placement="vertical"]`); err != nil {
		t.Fatalf("click stacked layout toggle: %v", err)
	}
	if err := requestWaitFor(
		world,
		`(() => {
			const wb = document.querySelector('.request-workbench');
			const req = document.querySelector('.request-editor');
			const res = document.querySelector('.response-pane');
			if (!wb || !req || !res) return false;
			const r1 = req.getBoundingClientRect();
			const r2 = res.getBoundingClientRect();
			return wb.classList.contains('response-vertical') && r2.top >= r1.bottom - 2;
		})()`,
		"stacked (vertical / alt-alta) layout applied with response below request",
	); err != nil {
		t.Fatal(err)
	}

	// 7. Send request -> verify Request History captures it
	if err := requestClick(world, `button.send-button[type="submit"]`); err != nil {
		t.Fatalf("click send request: %v", err)
	}
	if err := requestWaitFor(
		world,
		`(() => {
			const badge = document.querySelector('[data-section="history"] .section-count');
			return badge && Number(badge.textContent.trim()) >= 1;
		})()`,
		"request recorded in history badge",
	); err != nil {
		t.Fatal(err)
	}

	if err := requestClick(world, `[data-section="history"]`); err != nil {
		t.Fatalf("click history tab: %v", err)
	}
	if err := requestWaitFor(
		world,
		`document.querySelectorAll('.history-item').length >= 1`,
		"history item rendered",
	); err != nil {
		t.Fatal(err)
	}

	// Save screenshot #2 (History sidebar + Stacked alt-alta Request/Response layout!)
	if dir := os.Getenv("VALIDEX_E2E_SCREENSHOT_DIR"); dir != "" {
		var buf []byte
		if err := world.run(
			chromedp.Sleep(150*time.Millisecond),
			chromedp.CaptureScreenshot(&buf),
		); err == nil {
			_ = os.WriteFile(filepath.Join(dir, "check-history-stacked.png"), buf, 0o644)
		}
	}

	// Clear history and confirm empty state
	if err := requestClick(world, `[data-action="clear-history"]`); err != nil {
		t.Fatalf("click clear history: %v", err)
	}
	if err := requestWaitFor(
		world,
		`document.querySelectorAll('.history-item').length === 0`,
		"history cleared",
	); err != nil {
		t.Fatal(err)
	}

	if errs := world.errors(); len(errs) > 0 {
		t.Fatalf("uncaught frontend errors: %v", errs)
	}
}
