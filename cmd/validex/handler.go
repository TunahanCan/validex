package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"mime"
	"net/http"
	"path"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"validex/internal/canbridge"
)

var invokeKeepaliveInterval = 15 * time.Second

const (
	bridgeInvokePath    = "/__validex__/invoke"
	bridgeClipboardPath = "/__validex__/clipboard"
	maxInvokeBodyBytes  = 16 << 20 // 16 MiB (matches canbridge max argument budget + envelope)
	maxClipboardBytes   = 4 << 20  // 4 MiB
)

const desktopCSP = "default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; " +
	"img-src 'self' data: blob:; font-src 'self' data:; connect-src 'self'; " +
	"object-src 'none'; base-uri 'self'; form-action 'none'; frame-ancestors 'none'"

type desktopHandler struct {
	assets       fs.FS
	runtime      *canbridge.InvocationRuntime
	setClipboard func(string) bool

	nextID    atomic.Uint64
	pendingMu sync.Mutex
	pending   map[string]chan canbridge.InvocationResponse
}

type invokeRequestEnvelope struct {
	Method string          `json:"method"`
	Args   json.RawMessage `json:"args"`
}

type invokeResponseEnvelope struct {
	Result any    `json:"result,omitempty"`
	Error  string `json:"error,omitempty"`
}

type clipboardRequestEnvelope struct {
	Text string `json:"text"`
}

func newDesktopHandler(
	ctx context.Context,
	assets fs.FS,
	bridge *canbridge.Bridge,
	setClipboard func(string) bool,
) (*desktopHandler, error) {
	if assets == nil {
		return nil, errors.New("desktop handler requires embedded frontend assets")
	}
	if bridge == nil {
		return nil, errors.New("desktop handler requires canbridge.Bridge")
	}

	h := &desktopHandler{
		assets:       assets,
		setClipboard: setClipboard,
		pending:      make(map[string]chan canbridge.InvocationResponse),
	}

	rt, err := canbridge.NewInvocationRuntime(ctx, bridge, h.deliverResponse)
	if err != nil {
		return nil, fmt.Errorf("start canbridge invocation runtime: %w", err)
	}
	h.runtime = rt
	return h, nil
}

func (h *desktopHandler) deliverResponse(resp canbridge.InvocationResponse) {
	h.pendingMu.Lock()
	ch, ok := h.pending[resp.ID]
	if ok {
		delete(h.pending, resp.ID)
	}
	h.pendingMu.Unlock()
	if ok {
		ch <- resp
		close(ch)
	}
}

func (h *desktopHandler) Close(ctx context.Context) error {
	if h == nil || h.runtime == nil {
		return nil
	}
	err := h.runtime.Close(ctx)

	h.pendingMu.Lock()
	for id, ch := range h.pending {
		delete(h.pending, id)
		ch <- canbridge.InvocationResponse{ID: id, Error: "canbridge is shutting down"}
		close(ch)
	}
	h.pendingMu.Unlock()
	return err
}

func (h *desktopHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	switch r.URL.Path {
	case bridgeInvokePath:
		h.handleInvoke(w, r)
		return
	case bridgeClipboardPath:
		h.handleClipboard(w, r)
		return
	}
	h.handleAsset(w, r)
}

func (h *desktopHandler) handleInvoke(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")

	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		_ = json.NewEncoder(w).Encode(invokeResponseEnvelope{Error: "method not allowed"})
		return
	}

	body, err := io.ReadAll(io.LimitReader(r.Body, maxInvokeBodyBytes+1))
	if err != nil {
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(invokeResponseEnvelope{Error: "failed to read request body"})
		return
	}
	if len(body) > maxInvokeBodyBytes {
		w.WriteHeader(http.StatusRequestEntityTooLarge)
		_ = json.NewEncoder(w).Encode(invokeResponseEnvelope{Error: "request payload exceeds limit"})
		return
	}

	var req invokeRequestEnvelope
	if err := json.Unmarshal(body, &req); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(invokeResponseEnvelope{Error: "invalid JSON payload"})
		return
	}
	req.Method = strings.TrimSpace(req.Method)
	if req.Method == "" {
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(invokeResponseEnvelope{Error: "missing bridge method"})
		return
	}
	if len(req.Args) == 0 {
		req.Args = json.RawMessage("[]")
	}

	id := fmt.Sprintf("v-%d", h.nextID.Add(1))
	respCh := make(chan canbridge.InvocationResponse, 1)

	h.pendingMu.Lock()
	h.pending[id] = respCh
	h.pendingMu.Unlock()

	err = h.runtime.Dispatch(canbridge.Invocation{
		ID:        id,
		Method:    req.Method,
		Arguments: string(req.Args),
	})
	if err != nil {
		h.pendingMu.Lock()
		delete(h.pending, id)
		h.pendingMu.Unlock()
		w.WriteHeader(http.StatusOK)
		_ = json.NewEncoder(w).Encode(invokeResponseEnvelope{Error: err.Error()})
		return
	}

	// Send a periodic RFC 8259 whitespace keepalive byte for slow operations
	// (e.g., API endpoints or debug breakpoints taking >60s) so WKWebView's
	// 60-second NSURLRequest resource timer never aborts /__validex__/invoke.
	keepalive := time.NewTicker(invokeKeepaliveInterval)
	defer keepalive.Stop()
	flusher, _ := w.(http.Flusher)
	headerSent := false

	for {
		select {
		case resp := <-respCh:
			if !headerSent {
				w.WriteHeader(http.StatusOK)
			}
			_ = json.NewEncoder(w).Encode(invokeResponseEnvelope{
				Result: resp.Result,
				Error:  resp.Error,
			})
			return
		case <-keepalive.C:
			if !headerSent {
				w.WriteHeader(http.StatusOK)
				headerSent = true
			}
			if _, writeErr := w.Write([]byte(" ")); writeErr != nil {
				h.pendingMu.Lock()
				delete(h.pending, id)
				h.pendingMu.Unlock()
				return
			}
			if flusher != nil {
				flusher.Flush()
			}
		case <-r.Context().Done():
			h.pendingMu.Lock()
			delete(h.pending, id)
			h.pendingMu.Unlock()
			if !headerSent {
				w.WriteHeader(http.StatusRequestTimeout)
				_ = json.NewEncoder(w).Encode(invokeResponseEnvelope{Error: "request canceled"})
			}
			return
		}
	}
}

func (h *desktopHandler) handleClipboard(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")

	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		_ = json.NewEncoder(w).Encode(map[string]any{"ok": false, "error": "method not allowed"})
		return
	}

	body, err := io.ReadAll(io.LimitReader(r.Body, maxClipboardBytes+1))
	if err != nil || len(body) > maxClipboardBytes {
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string]any{"ok": false, "error": "invalid clipboard payload"})
		return
	}

	var req clipboardRequestEnvelope
	if err := json.Unmarshal(body, &req); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string]any{"ok": false, "error": "invalid JSON payload"})
		return
	}

	ok := false
	if h.setClipboard != nil {
		ok = h.setClipboard(req.Text)
	}
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(map[string]any{"ok": ok})
}

func (h *desktopHandler) handleAsset(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	cleanPath := strings.TrimPrefix(path.Clean("/"+r.URL.Path), "/")
	if cleanPath == "" || cleanPath == "." {
		cleanPath = "index.html"
	}

	data, err := fs.ReadFile(h.assets, cleanPath)
	if err != nil {
		// SPA fallback only for extensionless routes.
		if !strings.Contains(path.Base(cleanPath), ".") {
			cleanPath = "index.html"
			data, err = fs.ReadFile(h.assets, cleanPath)
		}
		if err != nil {
			http.NotFound(w, r)
			return
		}
	}

	contentType := mimeTypeForAsset(cleanPath)
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("X-Frame-Options", "DENY")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Content-Security-Policy", desktopCSP)
	if cleanPath == "index.html" {
		w.Header().Set("Cache-Control", "no-cache")
	} else {
		w.Header().Set("Cache-Control", "public, max-age=3600")
	}

	w.WriteHeader(http.StatusOK)
	if r.Method == http.MethodHead {
		return
	}
	_, _ = w.Write(data)
}

func mimeTypeForAsset(assetPath string) string {
	switch strings.ToLower(path.Ext(assetPath)) {
	case ".html":
		return "text/html; charset=utf-8"
	case ".js", ".mjs":
		return "application/javascript; charset=utf-8"
	case ".css":
		return "text/css; charset=utf-8"
	case ".svg":
		return "image/svg+xml"
	case ".png":
		return "image/png"
	case ".ico":
		return "image/x-icon"
	case ".json":
		return "application/json; charset=utf-8"
	case ".woff2":
		return "font/woff2"
	default:
		if detected := mime.TypeByExtension(path.Ext(assetPath)); detected != "" {
			return detected
		}
		return "application/octet-stream"
	}
}
