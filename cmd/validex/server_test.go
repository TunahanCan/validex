package main

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
)

func TestParseServerConfig(t *testing.T) {
	t.Run("default free port on loopback", func(t *testing.T) {
		cfg, err := parseServerConfig([]string{"--server"})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !cfg.Enabled || cfg.Host != "127.0.0.1" || cfg.Port != 0 || cfg.OpenURL {
			t.Fatalf("unexpected config: %+v", cfg)
		}
	})

	t.Run("custom host port state-file and open flag", func(t *testing.T) {
		cfg, err := parseServerConfig([]string{
			"--server", "--host=127.0.0.1", "--port", "8085", "--state-file=/tmp/v.json", "--open",
		})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !cfg.Enabled || cfg.Host != "127.0.0.1" || cfg.Port != 8085 || cfg.StateFile != "/tmp/v.json" || !cfg.OpenURL {
			t.Fatalf("unexpected config: %+v", cfg)
		}
	})

	t.Run("rejects invalid port", func(t *testing.T) {
		if _, err := parseServerConfig([]string{"--server", "--port=99999"}); err == nil {
			t.Fatal("expected error for out-of-range port")
		}
	})
}

func TestLoopbackSecurityMiddleware(t *testing.T) {
	var shutdownCalled atomic.Bool
	inner := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})
	h := wrapServerHandler(
		inner,
		"127.0.0.1",
		45123,
		"secret-token-123",
		portableConfig{Portable: true, DataDir: "/tmp/validex"},
		func() { shutdownCalled.Store(true) },
	)

	t.Run("blocks DNS rebinding host", func(t *testing.T) {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "http://evil.example:45123/", nil)
		req.Host = "evil.example:45123"
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("status = %d, want 403", rec.Code)
		}
	})

	t.Run("blocks cross-origin bridge invoke without custom header", func(t *testing.T) {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:45123"+bridgeInvokePath, bytes.NewBufferString(`{}`))
		req.Host = "127.0.0.1:45123"
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("status = %d, want 403", rec.Code)
		}
	})

	t.Run("blocks cross-origin bridge invoke with foreign Origin", func(t *testing.T) {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:45123"+bridgeInvokePath, bytes.NewBufferString(`{}`))
		req.Host = "127.0.0.1:45123"
		req.Header.Set(headerValidexReq, "1")
		req.Header.Set("Origin", "https://attacker.example")
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("status = %d, want 403", rec.Code)
		}
	})

	t.Run("allows same-origin bridge invoke", func(t *testing.T) {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:45123"+bridgeInvokePath, bytes.NewBufferString(`{}`))
		req.Host = "127.0.0.1:45123"
		req.Header.Set(headerValidexReq, "1")
		req.Header.Set("Origin", "http://127.0.0.1:45123")
		req.Header.Set("Sec-Fetch-Site", "same-origin")
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200", rec.Code)
		}
	})

	t.Run("health endpoint works on loopback", func(t *testing.T) {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:45123"+serverHealthPath, nil)
		req.Host = "127.0.0.1:45123"
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200", rec.Code)
		}
	})

	t.Run("shutdown requires valid control token", func(t *testing.T) {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:45123"+serverShutdownPath, nil)
		req.Host = "127.0.0.1:45123"
		req.Header.Set(headerControlToken, "wrong")
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("status = %d, want 403", rec.Code)
		}

		rec2 := httptest.NewRecorder()
		req2 := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:45123"+serverShutdownPath, nil)
		req2.Host = "127.0.0.1:45123"
		req2.Header.Set(headerControlToken, "secret-token-123")
		h.ServeHTTP(rec2, req2)
		if rec2.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200", rec2.Code)
		}
	})
}
