package e2e

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/chromedp/chromedp"
)

func TestReadmeScreenshots(t *testing.T) {
	if os.Getenv("VALIDEX_README_SCREENSHOTS") != "1" {
		t.Skip("set VALIDEX_README_SCREENSHOTS=1 to generate README screenshots")
	}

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

	root, err := repositoryRoot()
	if err != nil {
		t.Fatal(err)
	}
	outputDir := filepath.Join(root, "docs", "images", "screenshots")
	if err := os.MkdirAll(outputDir, 0o755); err != nil {
		t.Fatal(err)
	}

	if err := world.run(chromedp.Evaluate(
		`(() => {
			document.documentElement.dataset.theme = "dark";
			const wsTitle = document.querySelector(".workspace-name, .topbar-workspace-name");
			if (wsTitle && wsTitle.textContent?.includes("E2E")) wsTitle.textContent = "Validex Workspace";
			const verBtn = document.querySelector(".statusbar-version-btn");
			if (verBtn && verBtn.textContent?.includes("2.0.0-e2e")) verBtn.textContent = "Validex 3.0.0";
		})()`,
		nil,
	)); err != nil {
		t.Fatal(err)
	}

	capture := func(workspaceID, filename string, prepare func() error) {
		t.Helper()
		if err := world.selectWorkspace(workspaceID); err != nil {
			t.Fatalf("select %s workspace: %v", workspaceID, err)
		}
		if err := world.workspaceIsActiveAndVisible(workspaceID); err != nil {
			t.Fatalf("verify %s workspace: %v", workspaceID, err)
		}
		if prepare != nil {
			if err := prepare(); err != nil {
				t.Fatalf("prepare %s screenshot: %v", workspaceID, err)
			}
		}
		time.Sleep(220 * time.Millisecond)
		_ = world.run(chromedp.Evaluate(`(() => {
			for (const el of document.querySelectorAll(".workspace-name, .topbar-workspace-name, .topbar-workspace, .workspace-title")) {
				if (el.textContent?.includes("E2E")) el.textContent = "Validex Workspace";
			}
			const verBtn = document.querySelector(".statusbar-version-btn");
			if (verBtn && verBtn.textContent?.includes("2.0.0-e2e")) verBtn.textContent = "Validex 3.0.0";
		})()`, nil))

		var screenshot []byte
		if err := world.run(chromedp.CaptureScreenshot(&screenshot)); err != nil {
			t.Fatalf("capture %s screenshot: %v", workspaceID, err)
		}
		if len(screenshot) == 0 {
			t.Fatalf("empty screenshot for %s", workspaceID)
		}

		path := filepath.Join(outputDir, filename)
		if err := os.WriteFile(path, screenshot, 0o644); err != nil {
			t.Fatalf("write %s: %v", path, err)
		}
		t.Logf("wrote %s (%d bytes)", path, len(screenshot))
	}

	// 1. Requests: populated POST JSON body + colorful response
	capture("requests", "requests.png", func() error {
		if err := requestEnsureEditable(world); err != nil {
			return err
		}
		if err := world.run(
			chromedp.Evaluate(`(() => {
				const respBody = JSON.stringify({
					id: "ord-2026-042",
					status: "CONFIRMED",
					createdAt: "2026-04-12T10:24:18Z",
					customer: { id: "cust_901", tier: "enterprise", region: "eu-central" },
					totals: { subtotal: 348.0, tax: 62.64, grandTotal: 410.64, currency: "USD" },
					fulfillment: { priority: "express", warehouse: "IST-01", estimatedDispatchHours: 4 }
				}, null, 2);
				globalThis.__VALIDEX_E2E__.configure({
					overrides: {
						SendRequest: {
							response: {
								requestId: "req-readme-01",
								statusCode: 201,
								status: "Created",
								protocol: "HTTP/2",
								contentType: "application/json; charset=utf-8",
								durationMs: 42,
								sizeBytes: respBody.length,
								body: respBody,
								rawBody: respBody,
								bodyEncoding: "utf8",
								bodyKind: "json",
								bodyFormatted: true,
								resolvedUrl: "https://api.example.test/v1/orders",
								headers: {
									"content-type": ["application/json; charset=utf-8"],
									"x-request-id": ["req_01J9VALIDEX42"],
									"x-ratelimit-remaining": ["1198"]
								},
								cookies: [],
								timeline: [
									{ id: "dns", label: "DNS", durationMs: 3, percent: 7, description: "Resolved api.example.test" },
									{ id: "connect", label: "Connect", durationMs: 7, percent: 17, description: "TCP + TLS 1.3" },
									{ id: "ttfb", label: "TTFB", durationMs: 28, percent: 67, description: "Server processing" },
									{ id: "download", label: "Download", durationMs: 4, percent: 9, description: "Response payload" }
								]
							}
						}
					}
				});
			})()`, nil),
		); err != nil {
			return err
		}
		if err := requestSetValue(world, `[name="method"]`, "POST", true); err != nil {
			return err
		}
		if err := requestSetValue(world, `[name="url"]`, "https://api.example.test/v1/orders", false); err != nil {
			return err
		}
		if err := requestClick(world, `[data-request-section="body"]`); err != nil {
			return err
		}
		if err := requestWaitVisible(world, `[data-request-body-input]`); err != nil {
			return err
		}
		reqBody := "{\n  \"orderId\": \"ord-2026-042\",\n  \"customer\": {\n    \"id\": \"cust_901\",\n    \"tier\": \"enterprise\",\n    \"verified\": true\n  },\n  \"items\": [\n    { \"sku\": \"PRO-ANNUAL\", \"quantity\": 2, \"unitPrice\": 149.50 },\n    { \"sku\": \"EDGE-ADDON\", \"quantity\": 1, \"unitPrice\": 49.00 }\n  ],\n  \"currency\": \"USD\",\n  \"idempotencyKey\": \"idem_7f9a2c4e\"\n}"
		if err := requestSetValue(world, `[data-request-body-input]`, reqBody, false); err != nil {
			return err
		}
		if err := requestClick(world, `[data-request-form] .send-button[type="submit"]`); err != nil {
			return err
		}
		return requestWaitFor(
			world,
			`Boolean(document.querySelector(".response-code"))`,
			"response status badge",
		)
	})

	// 2. Environments Pro: Production red guard + Wide Table modal with secrets & Bulk .env
	capture("requests", "environments.png", func() error {
		if err := requestClick(world, `[data-section="environments"]`); err != nil {
			return err
		}
		if err := world.run(chromedp.Evaluate(`(() => {
			const form = document.querySelector('[data-env-add-var-form="__globals__"]');
			if (form) {
				form.querySelector('input[name="key"]').value = "BASE_URL";
				form.querySelector('input[name="value"]').value = "https://global.api.example.test";
				form.requestSubmit();
			}
		})()`, nil)); err != nil {
			return err
		}
		if err := requestWaitFor(world, `Boolean(document.querySelector('[data-env-var-scope="__globals__"][data-env-var-key="BASE_URL"]'))`, "global var"); err != nil {
			return err
		}
		if err := requestClick(world, `[data-action="start-create-env"]`); err != nil {
			return err
		}
		if err := world.run(chromedp.Evaluate(`(() => {
			const form = document.querySelector('[data-env-create-form]');
			if (form) {
				form.querySelector('input[name="name"]').value = "Production";
				form.requestSubmit();
			}
		})()`, nil)); err != nil {
			return err
		}
		if err := requestWaitFor(world, `Boolean(document.querySelector('.environment-select-group.is-production-env'))`, "production env"); err != nil {
			return err
		}
		var prodID string
		if err := world.run(chromedp.Evaluate(`document.querySelector('select[data-environment]')?.value || ""`, &prodID)); err != nil {
			return err
		}
		if err := requestClick(world, `[data-action="open-wide-env-editor"][data-env-scope="`+prodID+`"]`); err != nil {
			return err
		}
		if err := requestWaitFor(world, `Boolean(document.querySelector('dialog.env-wide-dialog[open]'))`, "wide env dialog"); err != nil {
			return err
		}
		if err := requestClick(world, `[data-modal-action="switch-tab"][data-tab="dotenv"]`); err != nil {
			return err
		}
		if err := requestWaitFor(world, `Boolean(document.querySelector('[data-modal-dotenv-input]'))`, "dotenv input"); err != nil {
			return err
		}
		if err := world.run(chromedp.Evaluate(`(() => {
			const ta = document.querySelector('[data-modal-dotenv-input]');
			ta.value = "BASE_URL=https://api.prod.example.test\nAPI_TOKEN=\"prod-live-secret-9421\"\nTENANT_ID=tr-core\nTRACE_ID={{$uuid}}\n";
			ta.dispatchEvent(new Event("input", { bubbles: true }));
		})()`, nil)); err != nil {
			return err
		}
		if err := requestClick(world, `[data-modal-action="apply-dotenv"]`); err != nil {
			return err
		}
		return requestWaitFor(world, `Boolean(document.querySelector('dialog.env-wide-dialog [data-modal-val-key="API_TOKEN"]'))`, "wide env rows rendered")
	})

	// 3. History + Stacked (Alt alta) layout
	capture("requests", "history.png", func() error {
		_ = requestClick(world, `dialog.env-wide-dialog [data-modal-action="close"]`)
		_ = requestWaitFor(world, `!document.querySelector('dialog.env-wide-dialog[open]')`, "wide modal closed")
		if err := requestClick(world, `[data-section="history"]`); err != nil {
			return err
		}
		if err := requestClick(world, `[data-action="set-response-placement"][data-placement="vertical"]`); err != nil {
			return err
		}
		return requestWaitFor(world, `document.querySelector('.request-workbench')?.classList.contains('response-vertical') && document.querySelectorAll('.history-item').length >= 1`, "stacked layout with history")
	})

	// 4. Mock Server: populated routes from OpenAPI
	capture("mock", "mock-server.png", func() error {
		if err := requestClick(world, `[data-action="import-openapi"]`); err != nil {
			return err
		}
		return requestWaitFor(
			world,
			`document.querySelectorAll(".mock-route-path").length >= 1`,
			"imported mock routes",
		)
	})

	// 5. JSON Lab: formatted colorful JSON
	capture("json", "json-lab.png", func() error {
		return world.run(
			chromedp.Evaluate(`(() => {
				const input = document.querySelector('[data-json-control="source"]');
				if (input) {
					input.value = '{"service":"validex","version":"3.0.0","workspaces":["requests","environments","history","mock","json","backend-lab","performance"],"features":{"environmentsPro":true,"dynamicVars":["$uuid","$timestamp"],"mcpInspector":true,"webhookReplay":true,"inAppUpdater":true},"latency":{"p50Ms":14.2,"p95Ms":38.6,"p99Ms":64.1}}';
					input.dispatchEvent(new Event("input", { bubbles: true }));
				}
				const formatBtn = document.querySelector('[data-json-action="format"]');
				if (formatBtn) formatBtn.click();
			})()`, nil),
		)
	})

	// 4. Backend Lab: MCP Inspector connected with tools, auto-form, and call result
	capture("diagnostics", "diagnostics.png", func() error {
		if err := world.diagnosticsMCPConnectAndInspect(); err != nil {
			return err
		}
		if err := requestClick(world, `[data-diag-action="mcp-call"]`); err != nil {
			return err
		}
		return requestWaitFor(
			world,
			`Boolean(document.querySelector(".diag-result-box"))`,
			"MCP call result box",
		)
	})

	// 5. Performance Lab: Load Test Engine with Workload curve + rich multi-bucket completed dashboard
	capture("performance", "performance.png", func() error {
		if err := world.run(
			chromedp.Evaluate(`(() => {
				const makeLat = (count, p50, p95, p99) => ({
					count,
					minMs: Math.max(4, p50 * 0.45),
					meanMs: p50 * 1.08,
					maxMs: p99 * 1.25,
					p50Ms: p50,
					p90Ms: p50 + (p95 - p50) * 0.72,
					p95Ms: p95,
					p99Ms: p99,
					buckets: [
						{ upperBoundMs: 25, count: Math.round(count * 0.28) },
						{ upperBoundMs: 50, count: Math.round(count * 0.44) },
						{ upperBoundMs: 100, count: Math.round(count * 0.19) },
						{ upperBoundMs: 250, count: Math.round(count * 0.07) },
						{ upperBoundMs: 500, count: Math.max(1, Math.round(count * 0.02)) }
					]
				});
				const makeGroup = (reqs, failed, p50, p95, p99) => ({
					requests: reqs,
					wireRequests: reqs,
					reusedConnections: Math.max(0, reqs - 10),
					successful: reqs - failed,
					failed,
					checks: reqs,
					failedChecks: failed,
					bytesSent: reqs * 340,
					bytesReceived: reqs * 1420,
					latency: {
						all: makeLat(reqs, p50, p95, p99),
						success: makeLat(reqs - failed, p50 * 0.96, p95 * 0.94, p99 * 0.92),
						failure: makeLat(failed, p95 * 1.15, p99 * 1.2, p99 * 1.35)
					}
				});
				const bucketSeries = [
					[18, 0, 18, 34, 48], [32, 0, 21, 41, 58], [46, 0, 25, 48, 68], [58, 1, 29, 58, 82],
					[64, 0, 31, 63, 91], [66, 1, 34, 71, 108], [68, 2, 38, 84, 129], [65, 1, 35, 76, 114],
					[62, 0, 32, 66, 96], [56, 0, 28, 55, 81], [38, 0, 22, 43, 62], [20, 0, 17, 32, 45]
				];
				const buckets = bucketSeries.map(([reqs, failed, p50, p95, p99], idx) => ({
					startUnixMs: 1790157600000 + idx * 1000,
					widthMs: 1000,
					offeredIterations: reqs,
					startedIterations: reqs,
					completedIterations: reqs,
					droppedIterations: 0,
					successfulIterations: reqs - failed,
					failedIterations: failed,
					requests: makeGroup(reqs, failed, p50, p95, p99)
				}));
				const totalReqs = bucketSeries.reduce((s, r) => s + r[0], 0);
				const totalFail = bucketSeries.reduce((s, r) => s + r[1], 0);
				const reqGroup = makeGroup(totalReqs, totalFail, 29.4, 68.2, 112.5);
				const okGroup = makeGroup(totalReqs - totalFail, 0, 28.6, 63.4, 98.0);
				const rateLimitGroup = makeGroup(totalFail, totalFail, 94.0, 128.0, 141.0);
				const richSnapshot = {
					runId: "perf-readme-01",
					status: "completed",
					name: "Orders API Load Test",
					fingerprint: "a84f2c9011d84e3b9f12c6509a2b1c44e70a3210b85f412c9d7e01f3a6b4c812",
					executionFingerprint: "c310a7f902e541ab8d34e6720f91a234b56c7890d12e345f67890123456789ab",
					startedAt: "2026-04-12T10:30:00.000Z",
					finishedAt: "2026-04-12T10:30:12.000Z",
					elapsedMs: 12000,
					stage: { index: 2, name: "ramp-down", model: "ramping-vus", startedAt: "2026-04-12T10:30:10.000Z", elapsedMs: 2000, offered: totalReqs, completed: totalReqs, dropped: 0 },
					metrics: {
						offeredIterations: totalReqs,
						startedIterations: totalReqs,
						completedIterations: totalReqs,
						droppedIterations: 0,
						successfulIterations: totalReqs - totalFail,
						failedIterations: totalFail,
						loadDurationMs: 12000,
						offerDurationMs: 12000,
						offeredRate: 49.4,
						achievedRate: 49.4,
						requestRate: 49.4,
						maxActiveVUs: 10,
						maxInFlightRequests: 10,
						schedulingDelay: makeLat(totalReqs, 0.3, 0.8, 1.4),
						timings: {
							dns: makeLat(10, 1.8, 3.2, 4.1),
							connect: makeLat(10, 3.4, 5.8, 7.2),
							tls: makeLat(10, 5.1, 8.4, 10.2),
							write: makeLat(totalReqs, 0.4, 0.9, 1.3),
							ttfb: makeLat(totalReqs, 24.8, 58.6, 97.4),
							download: makeLat(totalReqs, 2.9, 5.4, 8.1)
						},
						requests: reqGroup,
						lifecycle: {
							setup: makeGroup(0, 0, 0, 0, 0),
							teardown: makeGroup(0, 0, 0, 0, 0)
						},
						byStatus: { "200": okGroup, "429": rateLimitGroup },
						byStep: { "list-orders": reqGroup },
						byStage: { "0": reqGroup }
					},
					buckets,
					samples: [
						{ iteration: 412, vu: 7, stageIndex: 1, stageName: "steady", stepId: "list-orders", stepName: "List orders", startedUnixMs: 1790157606200, durationMs: 128.4, schedulingDelayMs: 0.4, wireRequests: 1, reusedConnections: 1, timing: { dnsMs: 0, connectMs: 0, tlsMs: 0, writeMs: 0.5, ttfbMs: 124.2, downloadMs: 3.7 }, statusCode: 429, success: false, workerIndex: 2, error: "HTTP 429 Too Many Requests" },
						{ iteration: 318, vu: 4, stageIndex: 1, stageName: "steady", stepId: "list-orders", stepName: "List orders", startedUnixMs: 1790157605100, durationMs: 31.2, schedulingDelayMs: 0.3, wireRequests: 1, reusedConnections: 1, timing: { dnsMs: 0, connectMs: 0, tlsMs: 0, writeMs: 0.4, ttfbMs: 28.0, downloadMs: 2.8 }, statusCode: 200, success: true, workerIndex: 1 }
					],
					thresholds: [
						{ threshold: { metric: "latency_p95_ms", operator: "lte", value: 250 }, actual: 68.2, passed: true },
						{ threshold: { metric: "error_rate", operator: "lte", value: 0.02 }, actual: 0.0084, passed: true },
						{ threshold: { metric: "dropped_iterations", operator: "lte", value: 0 }, actual: 0, passed: true }
					],
					generator: { scope: "process", capturedUnixMs: 1790157612000, workerCount: 4, goroutines: 26, heapAllocBytes: 6291456, heapInUseBytes: 9437184, sysBytes: 18874368, numGc: 4 }
				};
				window.confirm = () => true;
				globalThis.__VALIDEX_E2E__.configure({
					overrides: {
						StartPerformanceRun: { runId: "perf-readme-01", snapshot: richSnapshot },
						GetPerformanceSnapshot: { snapshot: richSnapshot },
						GetPerformanceReport: { report: { ...richSnapshot, durationMs: 12000 } }
					}
				});
			})()`, nil),
		); err != nil {
			return err
		}
		if err := requestWaitVisible(world, `[data-performance-action="start"]`); err != nil {
			return err
		}
		if err := requestClick(world, `[data-perf-tab="workload"]`); err != nil {
			return err
		}
		if err := requestClick(world, `[data-load-profile="load"]`); err != nil {
			return err
		}
		if err := requestClick(world, `[data-performance-action="start"]`); err != nil {
			return err
		}
		if err := requestWaitFor(
			world,
			`document.querySelector('.performance-engine-result-header .tool-eyebrow')?.textContent?.trim()?.toUpperCase() === "COMPLETED"`,
			"performance completed dashboard",
		); err != nil {
			return err
		}
		return world.run(chromedp.Evaluate(`(() => {
			for (const el of document.querySelectorAll('.performance-workspace, .performance-engine-lab, .workspace-shell')) {
				el.scrollTop = 0;
			}
			const lab = document.querySelector('.performance-engine-lab');
			if (lab) lab.scrollTop = 140;
		})()`, nil))
	})

	// 8. In-App Auto-Updater Dialog
	capture("requests", "updates.png", func() error {
		if err := requestConfigureBridgeCall(
			world,
			"CheckForUpdates",
			map[string]any{
				"currentVersion":  "3.0.0",
				"latestVersion":   "3.1.0",
				"updateAvailable": true,
				"publishedAt":     "2026-12-07T14:00:00Z",
				"notes":           "Ortam renk etiketleri, Bulk .env, $uuid dinamik değişkenler, History, Alt alta düzen, Cmd+W ve tek tıkla SHA-256 doğrulamalı otomatik güncelleme.",
				"platform":        "darwin-arm64",
				"assetFile":       "macos/Validex-portable-3.1.0-darwin-arm64.zip",
				"assetUrl":        "https://releases.example.test/validex/raw/build/bin/macos/Validex-portable-3.1.0-darwin-arm64.zip?at=refs%2Fheads%2Fmaster",
				"assetSize":       10619811,
				"assetSha256":     "aadb73ebdc4ece61b320b4f0cc7ad3f168e2551a7002e2e43eb440b3c729755b",
				"downloadPage":    "https://releases.example.test/validex/browse/build/bin",
				"canSelfUpdate":   true,
				"manifestUrl":     "https://releases.example.test/validex/raw/build/bin/release.json?at=refs%2Fheads%2Fmaster",
				"checkedAt":       "2026-12-07T14:00:01Z",
			},
		); err != nil {
			return err
		}
		if err := requestClick(world, `.statusbar-version-btn`); err != nil {
			return err
		}
		return requestWaitFor(
			world,
			`Boolean(document.querySelector('dialog.update-dialog[open] [data-update-action="install"]'))`,
			"update dialog open",
		)
	})
}

func TestLiveLayoutOverlapAudit(t *testing.T) {
	if os.Getenv("VALIDEX_LAYOUT_AUDIT") != "1" {
		t.Skip("set VALIDEX_LAYOUT_AUDIT=1 to run live layout overlap audit")
	}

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

	// Audit 1: Requests workspace at narrow 1024x720 with long horizontal JSON scrolled right
	if err := world.responsiveSetViewport("1024x720"); err != nil {
		t.Fatal(err)
	}
	if err := world.selectWorkspace("requests"); err != nil {
		t.Fatal(err)
	}
	if err := requestEnsureEditable(world); err != nil {
		t.Fatal(err)
	}
	var reqAudit struct {
		OverflowPx        float64 `json:"overflowPx"`
		GutterRight       float64 `json:"gutterRight"`
		StageLeft         float64 `json:"stageLeft"`
		ScrollLeftApplied float64 `json:"scrollLeftApplied"`
		HasThemePicker    bool    `json:"hasThemePicker"`
	}
	if err := requestSetValue(world, `[name="method"]`, "POST", true); err != nil {
		t.Fatal(err)
	}
	if err := requestClick(world, `[data-request-section="body"]`); err != nil {
		t.Fatal(err)
	}
	if err := requestWaitVisible(world, `[data-request-body-input]`); err != nil {
		t.Fatal(err)
	}
	if err := world.run(
		chromedp.Evaluate(`(() => {
			const input = document.querySelector('[data-request-body-input]');
			input.value = JSON.stringify({
				longLine: "https://api.enterprise.example.internal/v2/payments/settlements/reconcile?tenant=global-eu-01&cursor=eyJwYWdlIjoxLCJsaW1pdCI6MTAwLCJzb3J0IjoiZGVzYyJ9&signature=9f8e7d6c5b4a3210fedcba9876543210",
				nested: { status: "ok", items: [1, 2, 3, 4, 5] }
			}, null, 2);
			input.dispatchEvent(new Event("input", { bubbles: true }));
			input.scrollLeft = 360;
			input.dispatchEvent(new Event("scroll"));
		})()`, nil),
		chromedp.Evaluate(`(() => {
			const gutter = document.querySelector('[data-request-body-lines]')?.getBoundingClientRect();
			const stage = document.querySelector('.request-body-code-stage')?.getBoundingClientRect();
			const input = document.querySelector('[data-request-body-input]');
			return {
				overflowPx: document.documentElement.scrollWidth - window.innerWidth,
				gutterRight: gutter ? gutter.right : -1,
				stageLeft: stage ? stage.left : -1,
				scrollLeftApplied: input ? input.scrollLeft : 0,
				hasThemePicker: Boolean(document.querySelector('[data-body-json-theme]'))
			};
		})()`, &reqAudit),
	); err != nil {
		t.Fatal(err)
	}
	if reqAudit.OverflowPx > 1 {
		t.Errorf("Requests 1024x720 horizontal overflow: %.1fpx", reqAudit.OverflowPx)
	}
	if reqAudit.GutterRight > reqAudit.StageLeft+1 {
		t.Errorf("Request body gutter (right=%.1f) overlaps code stage (left=%.1f)", reqAudit.GutterRight, reqAudit.StageLeft)
	}
	if reqAudit.HasThemePicker {
		t.Errorf("Unexpected inline JSON theme picker in Request Body toolbar")
	}
	t.Logf("Requests 1024x720 audit OK: %+v", reqAudit)

	// Audit 2: Backend Lab & Performance across 1024x720 and 1440x900
	for _, vp := range []string{"1024x720", "1440x900"} {
		if err := world.responsiveSetViewport(vp); err != nil {
			t.Fatal(err)
		}
		for _, ws := range []string{"diagnostics", "performance"} {
			if err := world.selectWorkspace(ws); err != nil {
				t.Fatal(err)
			}
			var overflow float64
			if err := world.run(chromedp.Evaluate(
				`document.documentElement.scrollWidth - window.innerWidth`,
				&overflow,
			)); err != nil {
				t.Fatal(err)
			}
			if overflow > 1 {
				t.Errorf("%s at %s overflows viewport by %.1fpx", ws, vp, overflow)
			}
			t.Logf("%s @ %s overflow=%.1fpx OK", ws, vp, overflow)
		}
	}

	if out := os.Getenv("VALIDEX_AUDIT_PERF_SCENARIO"); out != "" {
		if err := world.responsiveSetViewport("1440x900"); err != nil {
			t.Fatal(err)
		}
		if err := world.run(
			chromedp.Evaluate(`localStorage.setItem("validex:performance:history:v1", JSON.stringify([
				{ runId: "r1", status: "completed", fingerprint: "fp1", savedAt: new Date().toISOString(), name: "Orders API load test", p95Ms: 40.5, errorRate: 0, achievedRate: 28.5 },
				{ runId: "r2", status: "completed", fingerprint: "fp2", savedAt: new Date().toISOString(), name: "Orders API load test", p95Ms: 108.3, errorRate: 0, achievedRate: 85.8 }
			]))`, nil),
		); err != nil {
			t.Fatal(err)
		}
		if err := world.openPage(); err != nil {
			t.Fatal(err)
		}
		if err := world.applicationShellIsReady(); err != nil {
			t.Fatal(err)
		}
		if err := world.selectWorkspace("performance"); err != nil {
			t.Fatal(err)
		}
		var png []byte
		if err := world.run(
			chromedp.Evaluate(`document.documentElement.dataset.theme = "dark"`, nil),
			chromedp.Poll(`Boolean(document.querySelector('.perf-lifecycle-bar'))`, nil, chromedp.WithPollingTimeout(5*time.Second)),
			chromedp.CaptureScreenshot(&png),
		); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(out, png, 0o644); err != nil {
			t.Fatal(err)
		}
	}

	if errs := world.errors(); len(errs) > 0 {
		t.Errorf("Uncaught frontend errors during layout audit: %s", fmt.Sprint(errs))
	}
}
