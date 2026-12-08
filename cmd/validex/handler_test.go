package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"validex/internal/canbridge"
)

func TestDesktopHandlerAssetsBridgeAndClipboard(t *testing.T) {
	t.Setenv("VALIDEX_DATA_DIR", t.TempDir())
	t.Setenv("VALIDEX_PORTABLE_MODE", "1")

	assets := fstest.MapFS{
		"index.html":    {Data: []byte("<!doctype html><html><body>Validex</body></html>")},
		"assets/app.js": {Data: []byte("console.log('validex');")},
	}

	var copied string
	bridge := canbridge.NewBridge()
	handler, err := newDesktopHandler(context.Background(), assets, bridge, func(text string) bool {
		copied = text
		return true
	})
	if err != nil {
		t.Fatalf("newDesktopHandler failed: %v", err)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_ = handler.Close(ctx)
	})

	t.Run("serves embedded index with strict CSP", func(t *testing.T) {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		handler.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200", rec.Code)
		}
		if ct := rec.Header().Get("Content-Type"); !strings.Contains(ct, "text/html") {
			t.Fatalf("unexpected Content-Type: %q", ct)
		}
		if csp := rec.Header().Get("Content-Security-Policy"); !strings.Contains(csp, "connect-src 'self'") {
			t.Fatalf("missing strict CSP: %q", csp)
		}
	})

	t.Run("invokes canbridge Bootstrap over in-memory endpoint", func(t *testing.T) {
		payload := bytes.NewBufferString(`{"method":"Bootstrap","args":[]}`)
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, bridgeInvokePath, payload)
		handler.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200, body = %s", rec.Code, rec.Body.String())
		}
		var env struct {
			Result canbridge.BootstrapData `json:"result"`
			Error  string                  `json:"error"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
			t.Fatalf("decode response failed: %v", err)
		}
		if env.Error != "" {
			t.Fatalf("unexpected bridge error: %s", env.Error)
		}
		if !env.Result.Portable || len(env.Result.Environments) == 0 {
			t.Fatalf("unexpected bootstrap result: %+v", env.Result)
		}
	})

	t.Run("invokes canbridge CheckForUpdates over in-memory endpoint", func(t *testing.T) {
		feed := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"schemaVersion":1,"version":"9.9.9","notes":"Test","assets":{}}`))
		}))
		defer feed.Close()

		payload := bytes.NewBufferString(`{"method":"CheckForUpdates","args":[{"manifestUrl":"` + feed.URL + `/release.json"}]}`)
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, bridgeInvokePath, payload)
		handler.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200, body = %s", rec.Code, rec.Body.String())
		}
		var env struct {
			Result struct {
				LatestVersion   string `json:"latestVersion"`
				UpdateAvailable bool   `json:"updateAvailable"`
				Platform        string `json:"platform"`
				Error           string `json:"error"`
			} `json:"result"`
			Error string `json:"error"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
			t.Fatalf("decode CheckForUpdates response failed: %v", err)
		}
		if env.Error != "" || env.Result.Error != "" {
			t.Fatalf("unexpected CheckForUpdates error: env=%q result=%q", env.Error, env.Result.Error)
		}
		if env.Result.LatestVersion != "9.9.9" || !env.Result.UpdateAvailable || env.Result.Platform == "web" {
			t.Fatalf("unexpected CheckForUpdates result: %+v", env.Result)
		}
	})

	t.Run("writes clipboard via native callback", func(t *testing.T) {
		payload := bytes.NewBufferString(`{"text":"hello-validex"}`)
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, bridgeClipboardPath, payload)
		handler.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200", rec.Code)
		}
		if copied != "hello-validex" {
			t.Fatalf("copied = %q, want %q", copied, "hello-validex")
		}
	})
}
