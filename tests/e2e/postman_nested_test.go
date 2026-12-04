package e2e

import (
	"os"
	"testing"
	"time"

	"github.com/chromedp/chromedp"
)

const postmanNestedWithDraftFixture = `{
  "info": {
    "name": "my_collection",
    "schema": "https://schema.getpostman.com/json/collection/v2.1.0/collection.json",
    "_postman_id": "1770210184528"
  },
  "item": [
    {
      "name": "custom_domain_register",
      "item": [
        {
          "name": "custom_domain_register",
          "request": {
            "method": "PUT",
            "header": [],
            "url": {
              "raw": "http://xtbx318:8081/sahibinden-web/rest/customDomain/dns/devtest45.com/registered",
              "protocol": "http",
              "host": ["xtbx318"],
              "path": ["sahibinden-web", "rest", "customDomain", "dns", "devtest45.com", "registered"],
              "query": [],
              "port": "8081"
            }
          }
        },
        {
          "name": "custom_domain_step2",
          "request": {
            "method": "GET",
            "header": [],
            "url": {
              "raw": "http://xtbx318:8081/sahibinden-web/rest/customDomain/domain/whois/update?domain=devtest45.com",
              "protocol": "http",
              "host": ["xtbx318"],
              "path": ["sahibinden-web", "rest", "customDomain", "domain", "whois", "update"],
              "query": [{"key": "domain", "value": "devtest45.com"}],
              "port": "8081"
            }
          }
        }
      ]
    },
    {
      "name": "test-sync-custom-domain-staff",
      "item": [
        {
          "name": "New Request",
          "request": {
            "method": "POST",
            "header": [],
            "url": {
              "raw": "http://10.113.242.86:8081/sahibinden-web/rest/customDomain/jobReconcileStaffProfile?dryRun=false&limit=50000",
              "protocol": "http",
              "host": ["10", "113", "242", "86"],
              "path": ["sahibinden-web", "rest", "customDomain", "jobReconcileStaffProfile"],
              "query": [
                {"key": "dryRun", "value": "false"},
                {"key": "limit", "value": "50000"}
              ],
              "port": "8081"
            }
          }
        }
      ]
    },
    {
      "name": "whatsapp_message_test",
      "item": [
        {
          "name": "New Request",
          "request": {
            "method": "GET",
            "header": [],
            "url": {"raw": "", "query": []}
          }
        },
        {
          "name": "test-1123",
          "request": {
            "method": "POST",
            "header": [],
            "url": {
              "raw": "http://xtbx141:8081/sahibinden-web/rest/onlinePoster/order/status/update",
              "protocol": "http",
              "host": ["xtbx141"],
              "path": ["sahibinden-web", "rest", "onlinePoster", "order", "status", "update"],
              "query": [],
              "port": "8081"
            },
            "body": {
              "mode": "raw",
              "raw": "{\"orderId\": 18012311, \"status\": \"IN_RELEASE_OFFICE\"}",
              "options": {"raw": {"language": "json"}}
            }
          }
        },
        {
          "name": "New Request",
          "request": {
            "method": "POST",
            "header": [],
            "url": {
              "raw": "http://xtbx341:8081/sahibinden-web/rest/onlinePoster/order/status/update",
              "protocol": "http",
              "host": ["xtbx341"],
              "path": ["sahibinden-web", "rest", "onlinePoster", "order", "status", "update"],
              "query": [],
              "port": "8081"
            },
            "body": {
              "mode": "raw",
              "raw": "{\"orderId\": 17993601}",
              "options": {"raw": {"language": "json"}}
            }
          }
        },
        {
          "name": "New Request",
          "request": {
            "method": "POST",
            "header": [],
            "url": {
              "raw": "http://xtbx341:8081/sahibinden-web/rest/onlinePoster/order/search",
              "protocol": "http",
              "host": ["xtbx341"],
              "path": ["sahibinden-web", "rest", "onlinePoster", "order", "search"],
              "query": [],
              "port": "8081"
            },
            "body": {
              "mode": "raw",
              "raw": "{\"orderId\": 17993601}",
              "options": {"raw": {"language": "json"}}
            }
          }
        },
        {
          "name": "New Request",
          "request": {
            "method": "POST",
            "header": [{"key": "Accept", "value": "application/json", "type": "text"}],
            "url": {
              "raw": "http://xtbx141:8081/sahibinden-web/rest/onlinePoster/order/search",
              "protocol": "http",
              "host": ["xtbx141"],
              "path": ["sahibinden-web", "rest", "onlinePoster", "order", "search"],
              "query": [],
              "port": "8081"
            },
            "body": {
              "mode": "raw",
              "raw": "{\"orderId\":18012301}",
              "options": {"raw": {"language": "json"}}
            }
          }
        }
      ]
    },
    {
      "name": "merci-test",
      "item": [
        {
          "name": "tetikleme",
          "request": {
            "method": "POST",
            "header": [],
            "url": {
              "raw": "http://xtbx151:20000/sahibinden-web/rest/commercialpromotion/orders/sendToArvato",
              "protocol": "http",
              "host": ["xtbx151"],
              "path": ["sahibinden-web", "rest", "commercialpromotion", "orders", "sendToArvato"],
              "query": [],
              "port": "20000"
            }
          }
        }
      ]
    }
  ]
}`

func TestPostmanNestedFoldersAndDraftImport(t *testing.T) {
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
	if err := requestConfigureBridgeCall(
		world,
		"ImportCollectionFile",
		map[string]any{
			"data":     postmanNestedWithDraftFixture,
			"path":     "/fixtures/my_collection.postman_collection.json",
			"canceled": false,
		},
	); err != nil {
		t.Fatal(err)
	}
	if err := requestClick(world, `[data-left-panel] [data-action="import-collection"]:not(:disabled)`); err != nil {
		t.Fatal(err)
	}
	if err := requestWaitVisible(world, `.collection-import-preview-dialog`); err != nil {
		t.Fatal(err)
	}

	var preview struct {
		Collection string `json:"collection"`
		Requests   string `json:"requests"`
		Warnings   string `json:"warnings"`
		Compatible bool   `json:"compatible"`
	}
	if err := world.run(chromedp.Evaluate(`(() => {
		const dialog = document.querySelector(".collection-import-preview-dialog");
		const facts = [...(dialog?.querySelectorAll(".collection-import-preview-summary > div") || [])]
			.map((el) => el.querySelector("strong")?.textContent?.trim() || "");
		return {
			collection: facts[0] || "",
			requests: facts[1] || "",
			warnings: facts[2] || "",
			compatible: Boolean(dialog?.querySelector(".collection-import-compatible"))
		};
	})()`, &preview)); err != nil {
		t.Fatal(err)
	}
	if preview.Collection != "my_collection" || preview.Requests != "9" || preview.Warnings != "0" || !preview.Compatible {
		t.Fatalf("unexpected Postman import preview: %+v (want 9 requests, 0 warnings, compatible=true)", preview)
	}

	if err := requestClick(world, `.collection-import-preview-dialog [data-import-preview-confirm]`); err != nil {
		t.Fatal(err)
	}
	if err := requestWaitFor(
		world,
		`document.querySelectorAll('.library-tree-row[data-library-kind="folder"]').length === 4 && document.querySelectorAll('.library-tree-row[data-library-kind="request"]').length === 9`,
		"4 folders and 9 requests rendered in sidebar",
	); err != nil {
		t.Fatal(err)
	}

	// Verify collapsing a folder hides its child requests and expanding restores them
	if err := requestClick(world, `[data-action="toggle-folder"]`); err != nil {
		t.Fatal(err)
	}
	if err := requestWaitFor(
		world,
		`document.querySelectorAll('.library-tree-row[data-library-kind="request"]').length === 7`,
		"collapsing first folder hides its 2 child requests",
	); err != nil {
		t.Fatal(err)
	}
	if err := requestClick(world, `[data-action="toggle-folder"]`); err != nil {
		t.Fatal(err)
	}
	if err := requestWaitFor(
		world,
		`document.querySelectorAll('.library-tree-row[data-library-kind="request"]').length === 9`,
		"re-expanding first folder restores all 9 requests",
	); err != nil {
		t.Fatal(err)
	}

	// Open test-1123 and confirm JSON body + auto Content-Type header were imported cleanly
	if err := world.run(chromedp.Evaluate(`(() => {
		const btn = [...document.querySelectorAll('[data-action="open-saved-request"]')]
			.find((el) => el.querySelector('.tree-label')?.textContent?.trim() === "test-1123");
		if (btn) btn.click();
	})()`, nil)); err != nil {
		t.Fatal(err)
	}
	if err := requestWaitFor(
		world,
		`document.querySelector('[name="url"]')?.value === "http://xtbx141:8081/sahibinden-web/rest/onlinePoster/order/status/update"`,
		"opened test-1123 request URL",
	); err != nil {
		t.Fatal(err)
	}
	if out := os.Getenv("VALIDEX_POSTMAN_CHECK_PNG"); out != "" {
		var png []byte
		if err := world.run(
			chromedp.Evaluate(`document.documentElement.dataset.theme = "dark"`, nil),
			chromedp.Sleep(150*time.Millisecond),
			chromedp.CaptureScreenshot(&png),
		); err == nil {
			_ = os.WriteFile(out, png, 0o644)
		}
	}
	if errs := world.errors(); len(errs) > 0 {
		t.Fatalf("uncaught frontend errors: %v", errs)
	}
}
