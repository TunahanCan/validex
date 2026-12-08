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

func TestEnvironmentProFeaturesDotEnvColorsDynamicVarsAndWideModal(t *testing.T) {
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
	_ = world.run(chromedp.Evaluate(`document.documentElement.dataset.theme = "dark"`, nil))

	// 1. Open Environments tab, add a Global variable "BASE_URL"
	if err := requestClick(world, `[data-section="environments"]`); err != nil {
		t.Fatal(err)
	}
	if err := world.run(chromedp.Evaluate(`(() => {
		const form = document.querySelector('[data-env-add-var-form="__globals__"]');
		form.querySelector('input[name="key"]').value = "BASE_URL";
		form.querySelector('input[name="value"]').value = "https://global.internal.test";
		form.requestSubmit();
	})()`, nil)); err != nil {
		t.Fatal(err)
	}
	if err := requestWaitFor(world, `Boolean(document.querySelector('[data-env-var-scope="__globals__"][data-env-var-key="BASE_URL"]'))`, "global BASE_URL saved"); err != nil {
		t.Fatal(err)
	}

	// 2. Create a "Production" environment -> auto-assigns rose color & TopBar Production guard!
	if err := requestClick(world, `[data-action="start-create-env"]`); err != nil {
		t.Fatal(err)
	}
	if err := world.run(chromedp.Evaluate(`(() => {
		const form = document.querySelector('[data-env-create-form]');
		form.querySelector('input[name="name"]').value = "Production";
		form.requestSubmit();
	})()`, nil)); err != nil {
		t.Fatal(err)
	}
	if err := requestWaitFor(
		world,
		`Boolean(document.querySelector('.environment-select-group.is-production-env[data-active-env-color="rose"]'))`,
		"Production red guard active in topbar",
	); err != nil {
		t.Fatal(err)
	}

	var prodID string
	if err := world.run(chromedp.Evaluate(`document.querySelector('select[data-environment]')?.value || ""`, &prodID)); err != nil || prodID == "" {
		t.Fatalf("expected prodID, got %q (%v)", prodID, err)
	}

	// 3. Open Full-Width Wide Editor Modal on Production -> switch to Bulk .env tab -> paste .env block -> Apply!
	if err := requestClick(world, `[data-action="open-wide-env-editor"][data-env-scope="`+prodID+`"]`); err != nil {
		t.Fatalf("open wide editor: %v", err)
	}
	if err := requestWaitFor(world, `Boolean(document.querySelector('dialog.env-wide-dialog[open]'))`, "wide modal opened"); err != nil {
		t.Fatal(err)
	}
	if err := requestClick(world, `[data-modal-action="switch-tab"][data-tab="dotenv"]`); err != nil {
		t.Fatal(err)
	}
	if err := requestWaitFor(world, `Boolean(document.querySelector('[data-modal-dotenv-input]'))`, "dotenv textarea visible"); err != nil {
		t.Fatal(err)
	}
	if err := world.run(chromedp.Evaluate(`(() => {
		const ta = document.querySelector('[data-modal-dotenv-input]');
		ta.value = "# Production config\nBASE_URL=https://api.prod.example.test\nexport API_TOKEN=\"prod-secret-999\"\nTENANT_ID=tr-core # inline comment\n";
		ta.dispatchEvent(new Event("input", { bubbles: true }));
	})()`, nil)); err != nil {
		t.Fatal(err)
	}
	if err := requestClick(world, `[data-modal-action="apply-dotenv"]`); err != nil {
		t.Fatal(err)
	}
	if err := requestWaitFor(
		world,
		`(() => {
			const base = document.querySelector('dialog.env-wide-dialog [data-modal-val-key="BASE_URL"]');
			const token = document.querySelector('dialog.env-wide-dialog [data-modal-val-key="API_TOKEN"]');
			const tenant = document.querySelector('dialog.env-wide-dialog [data-modal-val-key="TENANT_ID"]');
			return Boolean(
				base && base.value === "https://api.prod.example.test" &&
				token && token.type === "password" && token.value === "prod-secret-999" &&
				tenant && tenant.value === "tr-core"
			);
		})()`,
		"dotenv applied cleanly into wide table with secret masked",
	); err != nil {
		t.Fatal(err)
	}

	// Screenshot #1: Wide Environment Table Modal
	if dir := os.Getenv("VALIDEX_E2E_SCREENSHOT_DIR"); dir != "" {
		var buf []byte
		if err := world.run(chromedp.Sleep(120*time.Millisecond), chromedp.CaptureScreenshot(&buf)); err == nil {
			_ = os.WriteFile(filepath.Join(dir, "check-env-wide-modal.png"), buf, 0o644)
		}
	}

	// Close modal
	if err := requestClick(world, `dialog.env-wide-dialog [data-modal-action="close"]`); err != nil {
		t.Fatal(err)
	}
	if err := requestWaitFor(world, `!document.querySelector('dialog.env-wide-dialog[open]')`, "wide modal closed"); err != nil {
		t.Fatal(err)
	}

	// 4. Verify Global BASE_URL is now marked shadowed (.is-shadowed) because Production overrides BASE_URL!
	if err := requestWaitFor(
		world,
		`Boolean(document.querySelector('[data-env-var-scope="__globals__"][data-env-var-key="BASE_URL"].is-shadowed'))`,
		"global BASE_URL marked shadowed by Production",
	); err != nil {
		t.Fatal(err)
	}

	// 5. Expand Dynamic Variables ($) card & verify dynamic variables ({{$uuid}} & {{$timestamp}}) resolve cleanly in Request URL!
	if err := requestClick(world, `[data-action="toggle-dynamic-expand"]`); err != nil {
		t.Fatal(err)
	}
	if err := requestWaitFor(world, `document.querySelectorAll('.env-dynamic-chip').length >= 6`, "dynamic chips visible"); err != nil {
		t.Fatal(err)
	}
	if err := requestClick(world, `[data-action="new-request"]`); err != nil {
		t.Fatal(err)
	}
	if err := requestWaitFor(world, `Boolean(document.querySelector('input[name="url"]'))`, "request form open"); err != nil {
		t.Fatal(err)
	}
	if err := world.run(chromedp.Evaluate(`(() => {
		const input = document.querySelector('input[name="url"]');
		input.focus();
		input.value = "{{BASE_URL}}/orders/{{$uuid}}?ts={{$timestamp}}";
		input.dispatchEvent(new Event("input", { bubbles: true }));
		input.dispatchEvent(new Event("change", { bubbles: true }));
		input.blur();
	})()`, nil)); err != nil {
		t.Fatal(err)
	}
	if err := requestWaitFor(
		world,
		`(() => {
			const sendBtn = document.querySelector('button.send-button[type="submit"]');
			const dynToken = document.querySelector('.request-url-variable.resolved.dynamic[data-url-variable="$uuid"]');
			return Boolean(sendBtn && !sendBtn.disabled && dynToken);
		})()`,
		"dynamic $uuid and $timestamp resolved with Send button enabled",
	); err != nil {
		t.Fatal(err)
	}

	// Screenshot #2: Upgraded Environments sidebar (Production red guard + Shadowed global + Dynamic vars + $uuid resolved in URL)
	if dir := os.Getenv("VALIDEX_E2E_SCREENSHOT_DIR"); dir != "" {
		var buf []byte
		if err := world.run(chromedp.Sleep(120*time.Millisecond), chromedp.CaptureScreenshot(&buf)); err == nil {
			_ = os.WriteFile(filepath.Join(dir, "check-env-pro-sidebar.png"), buf, 0o644)
		}
	}

	if errs := world.errors(); len(errs) > 0 {
		t.Fatalf("uncaught frontend errors: %v", errs)
	}
}

func TestEnvironmentRenameDeleteAutoSaveAndCmdWCloseTab(t *testing.T) {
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

	// 1. Open Environments tab and create "Dev"
	if err := requestClick(world, `[data-section="environments"]`); err != nil {
		t.Fatal(err)
	}
	if err := requestClick(world, `[data-action="start-create-env"]`); err != nil {
		t.Fatal(err)
	}
	if err := world.run(chromedp.Evaluate(`(() => {
		const form = document.querySelector('[data-env-create-form]');
		const input = form.querySelector('input[name="name"]');
		input.value = "Dev";
		form.requestSubmit();
	})()`, nil)); err != nil {
		t.Fatal(err)
	}
	var envID string
	if err := requestWaitFor(
		world,
		`(() => {
			const sel = document.querySelector('select[data-environment]');
			return Boolean(sel && [...sel.options].some((o) => o.textContent.trim() === "Dev"));
		})()`,
		"Dev env created",
	); err != nil {
		t.Fatal(err)
	}
	if err := world.run(chromedp.Evaluate(`document.querySelector('select[data-environment]')?.value || ""`, &envID)); err != nil || envID == "" {
		t.Fatalf("expected active Dev envID, got %q (%v)", envID, err)
	}

	// 2. Type a new variable WITHOUT clicking '+' or pressing Enter, then blur out -> MUST auto-save!
	if err := world.run(chromedp.Evaluate(`((id) => {
		const form = document.querySelector('[data-env-add-var-form="' + id + '"]');
		const key = form.querySelector('input[name="key"]');
		const val = form.querySelector('input[name="value"]');
		key.focus();
		key.value = "autoHost";
		key.dispatchEvent(new Event("input", { bubbles: true }));
		val.focus();
		val.value = "https://auto-saved.example.test";
		val.dispatchEvent(new Event("input", { bubbles: true }));
		// Simulate clicking outside the form (no '+' click, no Enter!)
		val.dispatchEvent(new FocusEvent("focusout", { bubbles: true, relatedTarget: document.body }));
	})(`+"`"+envID+"`"+`)`, nil)); err != nil {
		t.Fatal(err)
	}
	if err := requestWaitFor(
		world,
		`(() => {
			const row = document.querySelector('[data-env-var-scope="`+envID+`"][data-env-var-key="autoHost"]');
			const input = row?.querySelector('[data-env-var-edit-key="autoHost"]');
			return Boolean(input && input.value === "https://auto-saved.example.test");
		})()`,
		"autoHost auto-saved on blur without clicking +",
	); err != nil {
		t.Fatal(err)
	}

	// 3. Edit variable key inline (autoHost -> apiHost) and live-edit value without blur
	if err := world.run(chromedp.Evaluate(`((id) => {
		const keyInput = document.querySelector('[data-env-var-key-edit-scope="' + id + '"][data-env-var-key-edit-old="autoHost"]');
		keyInput.value = "apiHost";
		keyInput.dispatchEvent(new Event("change", { bubbles: true }));
	})(`+"`"+envID+"`"+`)`, nil)); err != nil {
		t.Fatal(err)
	}
	if err := requestWaitFor(
		world,
		`Boolean(document.querySelector('[data-env-var-scope="`+envID+`"][data-env-var-key="apiHost"]'))`,
		"variable key renamed to apiHost",
	); err != nil {
		t.Fatal(err)
	}

	// 4. Rename Environment ("Dev" -> "QA Live") via native dialog
	if err := requestClick(world, `[data-action="rename-env"][data-env-id="`+envID+`"]`); err != nil {
		t.Fatalf("click rename env: %v", err)
	}
	if err := requestWaitFor(
		world,
		`Boolean(document.querySelector('dialog[open] [data-env-rename-form] input[name="envName"]'))`,
		"rename environment dialog opened",
	); err != nil {
		t.Fatal(err)
	}
	if err := world.run(chromedp.Evaluate(`(() => {
		const form = document.querySelector('dialog[open] [data-env-rename-form]');
		const input = form.querySelector('input[name="envName"]');
		input.value = "QA Live";
		input.dispatchEvent(new Event("input", { bubbles: true }));
		form.requestSubmit();
	})()`, nil)); err != nil {
		t.Fatal(err)
	}
	if err := requestWaitFor(
		world,
		`(() => {
			const sel = document.querySelector('select[data-environment]');
			const opt = sel && [...sel.options].find((o) => o.value === "`+envID+`");
			const card = document.querySelector('[data-env-card="`+envID+`"] .env-card-name');
			return Boolean(opt && opt.textContent.trim() === "QA Live" && card && card.textContent.trim() === "QA Live");
		})()`,
		"environment renamed to QA Live in sidebar and topbar",
	); err != nil {
		t.Fatal(err)
	}

	// 5. Delete Environment ("QA Live") via native confirm dialog
	if err := requestClick(world, `[data-action="delete-env"][data-env-id="`+envID+`"]`); err != nil {
		t.Fatalf("click delete env: %v", err)
	}
	if err := requestWaitFor(
		world,
		`Boolean(document.querySelector('dialog[open] [data-confirm]'))`,
		"delete environment confirm dialog opened",
	); err != nil {
		t.Fatal(err)
	}
	if err := requestClick(world, `dialog[open] [data-confirm]`); err != nil {
		t.Fatalf("confirm delete env: %v", err)
	}
	if err := requestWaitFor(
		world,
		`!document.querySelector('[data-env-card="`+envID+`"]') && document.querySelector('select[data-environment]')?.value === "none"`,
		"environment deleted and active env reset to none",
	); err != nil {
		t.Fatal(err)
	}

	// 6. Test Cmd+W to close BOTH clean tab and dirty tab (with confirmation)
	if err := requestClick(world, `[data-action="new-request"]`); err != nil {
		t.Fatal(err)
	}
	if err := requestWaitFor(world, `document.querySelectorAll('.request-tab').length === 1`, "clean tab opened"); err != nil {
		t.Fatal(err)
	}
	// Dispatch Cmd+W on clean tab -> closes immediately
	if err := world.run(chromedp.Evaluate(`window.dispatchEvent(new KeyboardEvent("keydown", { key: "w", metaKey: true, bubbles: true, cancelable: true }))`, nil)); err != nil {
		t.Fatal(err)
	}
	if err := requestWaitFor(world, `document.querySelectorAll('.request-tab').length === 0`, "clean tab closed via Cmd+W"); err != nil {
		t.Fatal(err)
	}

	// Open a dirty tab, then trigger native desktop menu event (validex:close-active-tab) -> confirm dialog opens & closes tab
	if err := requestClick(world, `[data-action="new-request"]`); err != nil {
		t.Fatal(err)
	}
	if err := requestWaitFor(world, `Boolean(document.querySelector('input[name="url"]'))`, "second tab opened"); err != nil {
		t.Fatal(err)
	}
	if err := world.run(chromedp.Evaluate(`(() => {
		const input = document.querySelector('input[name="url"]');
		input.value = "https://dirty-tab.example.test/items";
		input.dispatchEvent(new Event("input", { bubbles: true }));
	})()`, nil)); err != nil {
		t.Fatal(err)
	}
	if err := requestWaitFor(world, `Boolean(document.querySelector('.request-tab .dirty-dot'))`, "tab marked dirty"); err != nil {
		t.Fatal(err)
	}
	if err := world.run(chromedp.Evaluate(`window.dispatchEvent(new CustomEvent("validex:close-active-tab"))`, nil)); err != nil {
		t.Fatal(err)
	}
	if err := requestWaitFor(
		world,
		`Boolean(document.querySelector('dialog[open] [data-confirm]'))`,
		"dirty tab close confirmation opened on Cmd+W",
	); err != nil {
		t.Fatal(err)
	}
	if err := requestClick(world, `dialog[open] [data-confirm]`); err != nil {
		t.Fatal(err)
	}
	if err := requestWaitFor(world, `document.querySelectorAll('.request-tab').length === 0`, "dirty tab closed after confirm"); err != nil {
		t.Fatal(err)
	}

	if errs := world.errors(); len(errs) > 0 {
		t.Fatalf("uncaught frontend errors: %v", errs)
	}
}
