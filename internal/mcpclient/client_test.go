package mcpclient

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestExtractRPCJSONSupportsPlainAndSSE(t *testing.T) {
	plain := []byte(`{"jsonrpc":"2.0","id":2,"result":{"tools":[]}}`)
	got, err := extractRPCJSON(plain, "application/json", 2)
	if err != nil {
		t.Fatalf("plain extract failed: %v", err)
	}
	if string(got) != string(plain) {
		t.Fatalf("got %s, want %s", got, plain)
	}

	sse := []byte("event: message\ndata: {\"jsonrpc\":\"2.0\",\"method\":\"notifications/progress\"}\n\nevent: message\ndata: {\"jsonrpc\":\"2.0\",\"id\":3,\"result\":{\"ok\":true}}\n\n")
	gotSSE, err := extractRPCJSON(sse, "text/event-stream", 3)
	if err != nil {
		t.Fatalf("sse extract failed: %v", err)
	}
	if !strings.Contains(string(gotSSE), `"ok":true`) {
		t.Fatalf("unexpected SSE extracted payload: %s", gotSSE)
	}
}

func TestValidateTarget(t *testing.T) {
	if _, err := validateTarget(ServerTarget{Transport: TransportHTTP, URL: "ftp://bad"}); err == nil {
		t.Fatal("expected error for non-http URL")
	}
	if _, err := validateTarget(ServerTarget{Transport: TransportStdio}); err == nil {
		t.Fatal("expected error for empty stdio command")
	}
	tr, err := validateTarget(ServerTarget{Command: "echo"})
	if err != nil || tr != TransportStdio {
		t.Fatalf("expected inferred stdio transport, got %q err=%v", tr, err)
	}
}

func TestHTTPSessionRoundTripWithoutNetworkSocket(t *testing.T) {
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req rpcRequest
		_ = json.NewDecoder(r.Body).Decode(&req)
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Mcp-Session-Id", "sess-42")
		switch req.Method {
		case "initialize":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"jsonrpc": "2.0",
				"id":      req.ID,
				"result": map[string]any{
					"protocolVersion": "2025-03-26",
					"serverInfo":      map[string]any{"name": "DemoMCP", "version": "1.2.3"},
				},
			})
		case "tools/list":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"jsonrpc": "2.0",
				"id":      req.ID,
				"result": map[string]any{
					"tools": []map[string]any{
						{"name": "get_order", "description": "Fetch order by ID"},
					},
				},
			})
		case "tools/call":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"jsonrpc": "2.0",
				"id":      req.ID,
				"result": map[string]any{
					"content": []map[string]any{{"type": "text", "text": "order-42"}},
				},
			})
		default:
			_ = json.NewEncoder(w).Encode(map[string]any{
				"jsonrpc": "2.0",
				"id":      req.ID,
				"result":  map[string]any{},
			})
		}
	})

	sess := &httpSession{
		url:    "http://mcp.local/mcp",
		client: &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, r)
			return rec.Result(), nil
		})},
	}

	name, ver, proto, _, err := performInitialize(context.Background(), sess, "2.0.0")
	if err != nil {
		t.Fatalf("performInitialize failed: %v", err)
	}
	if name != "DemoMCP" || ver != "1.2.3" || proto != "2025-03-26" || sess.sessionID() != "sess-42" {
		t.Fatalf("unexpected init values: %s %s %s sid=%s", name, ver, proto, sess.sessionID())
	}

	raw, _, err := sess.call(context.Background(), "tools/call", map[string]any{"name": "get_order"})
	if err != nil || !strings.Contains(string(raw), "order-42") {
		t.Fatalf("tools/call failed: raw=%s err=%v", raw, err)
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
