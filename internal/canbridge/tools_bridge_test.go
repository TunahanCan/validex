package canbridge

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"validex/internal/core"
	"validex/internal/diagnostics"
	"validex/internal/mcpclient"
	"validex/internal/protocols"
	"validex/internal/webhookcatcher"

	"github.com/getkin/kin-openapi/openapi3"
)

func TestMockServerBridgeLifecycleAndHitSnapshot(t *testing.T) {
	t.Parallel()

	bridge := NewBridge()
	t.Cleanup(func() {
		Shutdown(bridge)(context.Background())
	})

	updated := bridge.UpdateMockRoutes([]MockRoute{{
		ID:      "get-order",
		Method:  http.MethodGet,
		Path:    "/orders/{id}",
		Status:  http.StatusCreated,
		Headers: map[string]string{"Content-Type": "application/json", "X-Validex-Mock": "true"},
		Body:    `{"source":"mock"}`,
		Enabled: true,
	}})
	if updated.Error != nil {
		t.Fatalf("UpdateMockRoutes() error = %#v", updated.Error)
	}
	if updated.State.RouteCount != 1 || updated.State.EnabledCount != 1 || len(updated.Routes) != 1 {
		t.Fatalf("unexpected route snapshot: %#v", updated)
	}

	started := bridge.StartMockServer(MockStartInput{Port: 0, EnableCORS: true})
	if started.Error != nil {
		t.Fatalf("StartMockServer() error = %#v", started.Error)
	}
	if !started.State.Running || started.State.Port == 0 || started.State.Host != "127.0.0.1" ||
		!strings.HasPrefix(started.State.BaseURL, "http://127.0.0.1:") {
		t.Fatalf("unexpected running state: %#v", started.State)
	}

	request, err := http.NewRequest(http.MethodGet, started.State.BaseURL+"/orders/42?expand=true", nil)
	if err != nil {
		t.Fatalf("NewRequest() error = %v", err)
	}
	request.Header.Set("Origin", "http://validex.local")
	client := &http.Client{Timeout: 2 * time.Second}
	response, err := client.Do(request)
	if err != nil {
		t.Fatalf("mock HTTP request error = %v", err)
	}
	body, readErr := io.ReadAll(response.Body)
	closeErr := response.Body.Close()
	if readErr != nil {
		t.Fatalf("reading mock response error = %v", readErr)
	}
	if closeErr != nil {
		t.Fatalf("closing mock response error = %v", closeErr)
	}
	if response.StatusCode != http.StatusCreated || string(body) != `{"source":"mock"}` {
		t.Fatalf("unexpected mock response: status=%d body=%q", response.StatusCode, body)
	}
	if response.Header.Get("X-Validex-Mock") != "true" ||
		response.Header.Get("Access-Control-Allow-Origin") != "*" {
		t.Fatalf("unexpected mock headers: %#v", response.Header)
	}

	snapshot := bridge.GetMockServer()
	if snapshot.Error != nil {
		t.Fatalf("GetMockServer() error = %#v", snapshot.Error)
	}
	if snapshot.State.HitCount != 1 || snapshot.State.TotalHits != 1 || len(snapshot.Hits) != 1 {
		t.Fatalf("unexpected hit counters: %#v", snapshot)
	}
	hit := snapshot.Hits[0]
	if !hit.Matched || hit.RouteID != "get-order" || hit.Method != http.MethodGet ||
		hit.Path != "/orders/42" || hit.RawQuery != "expand=true" ||
		hit.PathParams["id"] != "42" || hit.Status != http.StatusCreated ||
		hit.Timestamp == "" {
		t.Fatalf("unexpected mapped hit: %#v", hit)
	}

	stopped := bridge.StopMockServer()
	if stopped.Error != nil {
		t.Fatalf("StopMockServer() error = %#v", stopped.Error)
	}
	if stopped.State.Running || stopped.State.BaseURL != "" || stopped.State.RouteCount != 1 {
		t.Fatalf("unexpected stopped state: %#v", stopped.State)
	}
}

func TestMockServerBridgeSerializesConcurrentStateCommands(t *testing.T) {
	t.Parallel()

	bridge := NewBridge()
	const commandCount = 24
	results := make(chan MockServerSnapshot, commandCount)
	for index := 0; index < commandCount; index++ {
		index := index
		go func() {
			switch index % 3 {
			case 0:
				results <- bridge.UpdateMockRoutes([]MockRoute{{
					ID:      fmt.Sprintf("route-%d", index),
					Method:  http.MethodGet,
					Path:    fmt.Sprintf("/route-%d", index),
					Status:  http.StatusOK,
					Enabled: true,
				}})
			case 1:
				results <- bridge.ClearMockHits()
			default:
				results <- bridge.GetMockServer()
			}
		}()
	}

	for index := 0; index < commandCount; index++ {
		if result := <-results; result.Error != nil {
			t.Fatalf("concurrent mock command failed: %#v", result.Error)
		}
	}
	final := bridge.GetMockServer()
	if final.State.RouteCount > 1 || len(final.Routes) > 1 {
		t.Fatalf("mock command facade returned an invalid snapshot: %#v", final)
	}
}

func TestRunSSEMapsHandshakeAndEvents(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		if request.Header.Get("X-Validex-Client") != "bridge-test" {
			http.Error(response, "missing client header", http.StatusUnauthorized)
			return
		}
		response.Header().Set("Content-Type", "text/event-stream")
		response.Header().Set("X-Stream", "orders")
		response.WriteHeader(http.StatusOK)
		_, _ = io.WriteString(response, "id: event-1\n")
		_, _ = io.WriteString(response, "event: order-updated\n")
		_, _ = io.WriteString(response, "retry: 1500\n")
		_, _ = io.WriteString(response, "data: first line\n")
		_, _ = io.WriteString(response, "data: second line\n\n")
		_, _ = io.WriteString(response, "data: complete\n\n")
	}))
	t.Cleanup(server.Close)

	result := NewBridge().RunSSE(SSEInput{
		OperationID: "sse-map-events",
		URL:         server.URL,
		Headers:     map[string]string{"X-Validex-Client": "bridge-test"},
		TimeoutMS:   2_000,
		MaxEvents:   2,
	})
	if result.Error != nil {
		t.Fatalf("RunSSE() error = %#v", result.Error)
	}
	if result.StatusCode != http.StatusOK || len(result.Headers["X-Stream"]) != 1 ||
		result.Headers["X-Stream"][0] != "orders" ||
		len(result.Events) != 2 {
		t.Fatalf("unexpected SSE result: %#v", result)
	}
	first := result.Events[0]
	if first.ID != "event-1" || first.Event != "order-updated" ||
		first.Data != "first line\nsecond line" || !first.HasRetry || first.RetryMillis != 1500 {
		t.Fatalf("unexpected first SSE event: %#v", first)
	}
	if second := result.Events[1]; second.Event != "message" || second.ID != "event-1" ||
		second.Data != "complete" || !second.HasRetry || second.RetryMillis != 1500 {
		t.Fatalf("unexpected second SSE event: %#v", second)
	}
	if result.DurationMS < 0 {
		t.Fatalf("DurationMS = %d, want non-negative", result.DurationMS)
	}
}

func TestShutdownCancelsInFlightSSEBridgeOperation(t *testing.T) {
	started := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		response.Header().Set("Content-Type", "text/event-stream")
		response.WriteHeader(http.StatusOK)
		if flusher, ok := response.(http.Flusher); ok {
			flusher.Flush()
		}
		close(started)
		<-request.Context().Done()
	}))
	defer server.Close()

	bridge := NewBridge()
	resultChannel := make(chan SSEResult, 1)
	go func() {
		resultChannel <- bridge.RunSSE(SSEInput{
			OperationID: "sse-shutdown",
			URL:         server.URL,
			TimeoutMS:   10_000,
			MaxEvents:   1,
		})
	}()

	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("SSE request did not reach server")
	}
	Shutdown(bridge)(context.Background())

	select {
	case result := <-resultChannel:
		if result.Error == nil || result.Error.Code != "tool_canceled" {
			t.Fatalf("expected tool_canceled, got %#v", result.Error)
		}
	case <-time.After(time.Second):
		t.Fatal("RunSSE did not stop after bridge shutdown")
	}
}

func TestCancelToolOperationDoesNotCancelHTTPRequestWithSameID(t *testing.T) {
	sseStarted := make(chan struct{})
	requestStarted := make(chan struct{})
	releaseRequest := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		switch request.URL.Path {
		case "/events":
			response.Header().Set("Content-Type", "text/event-stream")
			response.WriteHeader(http.StatusOK)
			_, _ = io.WriteString(response, "id: partial-1\ndata: received-before-cancel\n\n")
			if flusher, ok := response.(http.Flusher); ok {
				flusher.Flush()
			}
			close(sseStarted)
			<-request.Context().Done()
		case "/request":
			close(requestStarted)
			<-releaseRequest
			response.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(response, `{"ok":true}`)
		default:
			http.NotFound(response, request)
		}
	}))
	defer server.Close()
	defer func() {
		select {
		case <-releaseRequest:
		default:
			close(releaseRequest)
		}
	}()

	bridge := NewBridge()
	defer Shutdown(bridge)(context.Background())

	sseResultChannel := make(chan SSEResult, 1)
	go func() {
		sseResultChannel <- bridge.RunSSE(SSEInput{
			OperationID: "shared-operation-id",
			URL:         server.URL + "/events",
			TimeoutMS:   10_000,
			MaxEvents:   2,
		})
	}()
	requestResultChannel := make(chan SendResult, 1)
	go func() {
		requestResultChannel <- bridge.SendRequest(RequestInput{
			ID:        "shared-operation-id",
			Method:    http.MethodGet,
			URL:       server.URL + "/request",
			TimeoutMS: 10_000,
		})
	}()

	for name, started := range map[string]<-chan struct{}{
		"SSE":     sseStarted,
		"request": requestStarted,
	} {
		select {
		case <-started:
		case <-time.After(time.Second):
			t.Fatalf("%s operation did not reach server", name)
		}
	}
	if !bridge.CancelToolOperation("shared-operation-id") {
		t.Fatal("CancelToolOperation() = false, want true")
	}
	select {
	case result := <-sseResultChannel:
		if result.Error == nil || result.Error.Code != "tool_canceled" {
			t.Fatalf("expected tool_canceled, got %#v", result.Error)
		}
	case <-time.After(time.Second):
		t.Fatal("SSE operation did not stop after targeted cancellation")
	}

	select {
	case result := <-requestResultChannel:
		t.Fatalf("HTTP request was canceled by tool cancellation: %#v", result)
	case <-time.After(50 * time.Millisecond):
	}

	close(releaseRequest)
	select {
	case result := <-requestResultChannel:
		if result.Error != nil || result.Response == nil ||
			result.Response.StatusCode != http.StatusOK {
			t.Fatalf("HTTP request did not complete normally: %#v", result)
		}
	case <-time.After(time.Second):
		t.Fatal("HTTP request did not finish after release")
	}
}

func TestMapSSEResultPreservesParsedEventsOnCancellation(t *testing.T) {
	t.Parallel()

	result := mapSSEResult(protocols.SSEResult{
		StatusCode: http.StatusOK,
		Headers:    http.Header{"Content-Type": []string{"text/event-stream"}},
		Events: []protocols.SSEEvent{{
			Event: "order.updated",
			ID:    "partial-1",
			Data:  "received-before-cancel",
		}},
		Duration: 25 * time.Millisecond,
	}, context.Canceled)
	if result.Error == nil || result.Error.Code != "tool_canceled" {
		t.Fatalf("error = %#v, want tool_canceled", result.Error)
	}
	if len(result.Events) != 1 || result.Events[0].ID != "partial-1" ||
		result.Events[0].Data != "received-before-cancel" {
		t.Fatalf("partial SSE events were not preserved: %#v", result.Events)
	}
}

func TestDuplicateToolOperationIDDoesNotReplaceRunningOperation(t *testing.T) {
	started := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		response.Header().Set("Content-Type", "text/event-stream")
		response.WriteHeader(http.StatusOK)
		if flusher, ok := response.(http.Flusher); ok {
			flusher.Flush()
		}
		close(started)
		<-request.Context().Done()
	}))
	defer server.Close()

	bridge := NewBridge()
	defer Shutdown(bridge)(context.Background())
	firstResult := make(chan SSEResult, 1)
	go func() {
		firstResult <- bridge.RunSSE(SSEInput{
			OperationID: "duplicate-id",
			URL:         server.URL,
			TimeoutMS:   10_000,
			MaxEvents:   1,
		})
	}()
	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("first SSE operation did not reach server")
	}

	duplicate := bridge.RunSSE(SSEInput{
		OperationID: "duplicate-id",
		URL:         server.URL,
		TimeoutMS:   1_000,
		MaxEvents:   1,
	})
	if duplicate.Error == nil || duplicate.Error.Code != "invalid_input" {
		t.Fatalf(
			"duplicate operation error = %#v, want invalid_input",
			duplicate.Error,
		)
	}
	if strings.Contains(duplicate.Error.Message, errInvalidToolOperation.Error()) {
		t.Fatalf(
			"duplicate operation exposed internal sentinel: %#v",
			duplicate.Error,
		)
	}
	if !bridge.CancelToolOperation("duplicate-id") {
		t.Fatal("original operation was no longer registered")
	}
	select {
	case result := <-firstResult:
		if result.Error == nil || result.Error.Code != "tool_canceled" {
			t.Fatalf("original operation error = %#v, want tool_canceled", result.Error)
		}
	case <-time.After(time.Second):
		t.Fatal("original operation did not stop")
	}
	if bridge.CancelToolOperation("duplicate-id") {
		t.Fatal("completed operation remained registered")
	}
}

func TestVerifyJWTBridgeMapsInvalidInputAndCancellation(t *testing.T) {
	t.Parallel()
	bridge := NewBridge()
	invalid := bridge.VerifyJWT(JWTVerificationInput{
		OperationID: "jwt-invalid", Token: "not-a-token", TimeoutMS: 1_000,
	})
	if invalid.Error == nil || invalid.Error.MessageKey != "backend.error.diagnostics.jwt.verify.invalidInput" || invalid.Findings == nil {
		t.Fatalf("invalid JWT bridge result = %#v", invalid)
	}

	started := make(chan struct{})
	var startedOnce sync.Once
	server := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, request *http.Request) {
		startedOnce.Do(func() { close(started) })
		<-request.Context().Done()
	}))
	t.Cleanup(server.Close)
	resultChannel := make(chan JWTVerificationResult, 1)
	go func() {
		resultChannel <- bridge.VerifyJWT(JWTVerificationInput{
			OperationID: "jwt-cancel", Token: "eyJhbGciOiJSUzI1NiJ9.e30.AA",
			JWKSURL: server.URL, TimeoutMS: 10_000,
		})
	}()
	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("JWT JWKS request did not start")
	}
	if !bridge.CancelToolOperation("jwt-cancel") {
		t.Fatal("CancelToolOperation() = false, want true")
	}
	select {
	case result := <-resultChannel:
		if result.Error == nil || result.Error.MessageKey != "backend.error.diagnostics.jwt.verify.canceled" || result.Findings == nil {
			t.Fatalf("canceled JWT bridge result = %#v", result)
		}
	case <-time.After(time.Second):
		t.Fatal("JWT verification did not stop after cancellation")
	}
}


func TestValidateOpenAPIResponseExplainsMissingJSONSchema(t *testing.T) {
	bridge := NewBridge()
	bridge.specs["schema-less"] = []core.Endpoint{{
		Path:   "/health",
		Method: http.MethodGet,
		Operation: &openapi3.Operation{
			Responses: openapi3.NewResponses(
				openapi3.WithStatus(http.StatusOK, &openapi3.ResponseRef{
					Value: openapi3.NewResponse().WithDescription("OK"),
				}),
			),
		},
	}}

	result := bridge.ValidateOpenAPIResponse(ContractCheckInput{
		SpecID:      "schema-less",
		Method:      http.MethodGet,
		Path:        "/health",
		StatusCode:  http.StatusOK,
		ContentType: "application/problem+json; charset=utf-8",
		Body:        `{"status":"UP"}`,
	})

	if result.Available || result.OK {
		t.Fatalf("result = %#v, want unavailable contract", result)
	}
	if result.Error == nil || result.Error.Code != "response_schema_unavailable" {
		t.Fatalf("error = %#v", result.Error)
	}
	if !strings.Contains(result.Error.Message, "application/problem+json; charset=utf-8") ||
		!strings.Contains(result.Error.Message, "JSON media schema") {
		t.Fatalf("missing schema message does not explain the media type: %#v", result.Error)
	}
}

func TestValidateOpenAPIResponseDecodesPresentedBase64Body(t *testing.T) {
	t.Parallel()
	bridge := NewBridge()
	bridge.specs["encoded"] = []core.Endpoint{{
		Path:   "/value",
		Method: http.MethodGet,
		Operation: &openapi3.Operation{
			Responses: openapi3.NewResponses(
				openapi3.WithStatus(http.StatusOK, &openapi3.ResponseRef{
					Value: openapi3.NewResponse().
						WithDescription("OK").
						WithJSONSchema(openapi3.NewIntegerSchema()),
				}),
			),
		},
	}}

	result := bridge.ValidateOpenAPIResponse(ContractCheckInput{
		SpecID:       "encoded",
		Method:       http.MethodGet,
		Path:         "/value",
		StatusCode:   http.StatusOK,
		ContentType:  "application/json",
		Body:         base64.StdEncoding.EncodeToString([]byte("42")),
		BodyEncoding: ResponseBodyBase64,
	})
	if !result.Available || !result.OK || len(result.Findings) != 0 {
		t.Fatalf("base64 contract result = %#v", result)
	}

	invalid := bridge.ValidateOpenAPIResponse(ContractCheckInput{
		SpecID:       "encoded",
		Method:       http.MethodGet,
		Path:         "/value",
		StatusCode:   http.StatusOK,
		ContentType:  "application/json",
		Body:         "not-base64!",
		BodyEncoding: ResponseBodyBase64,
	})
	if invalid.Error == nil ||
		invalid.Error.Code != UserErrorBodyEncodingInvalid {
		t.Fatalf("invalid base64 contract result = %#v", invalid)
	}
}

func TestValidateOpenAPIResponseMapsFindingTruncation(t *testing.T) {
	bridge := NewBridge()
	bridge.specs["bounded-contract"] = []core.Endpoint{{
		Path:   "/values",
		Method: http.MethodGet,
		Operation: &openapi3.Operation{
			Responses: openapi3.NewResponses(
				openapi3.WithStatus(http.StatusOK, &openapi3.ResponseRef{
					Value: openapi3.NewResponse().
						WithDescription("OK").
						WithJSONSchema(
							openapi3.NewArraySchema().
								WithItems(openapi3.NewStringSchema()),
						),
				}),
			),
		},
	}}
	values := make([]int, 1001)
	for index := range values {
		values[index] = index
	}
	body, err := json.Marshal(values)
	if err != nil {
		t.Fatalf("json.Marshal() error = %v", err)
	}

	result := bridge.ValidateOpenAPIResponse(ContractCheckInput{
		SpecID:      "bounded-contract",
		Method:      http.MethodGet,
		Path:        "/values",
		StatusCode:  http.StatusOK,
		ContentType: "application/json",
		Body:        string(body),
	})

	if !result.Available || result.OK || !result.Truncated ||
		len(result.Findings) != 1000 {
		t.Fatalf("bounded contract result = %#v", result)
	}
}

func TestMCPWebhookCryptoAndSafeAIBridgeMethods(t *testing.T) {
	bridge := NewBridge()
	defer Shutdown(bridge)(context.Background())

	mcpErr := bridge.InspectMCP(mcpclient.InspectRequest{
		ServerTarget: mcpclient.ServerTarget{Transport: mcpclient.TransportHTTP, URL: "ftp://bad"},
	})
	if mcpErr.OK || mcpErr.Error == "" {
		t.Fatalf("expected MCP validation error, got %+v", mcpErr)
	}

	whStart := bridge.StartWebhookCatcher(WebhookStartInput{Port: 0})
	if !whStart.Running || whStart.Port == 0 {
		t.Fatalf("StartWebhookCatcher failed: %+v", whStart)
	}
	sample := bridge.SendSampleWebhook(WebhookSampleInput{Provider: "github", Secret: "whsec_bridge"})
	if !sample.OK || sample.Event == nil {
		t.Fatalf("SendSampleWebhook failed: %+v", sample)
	}
	sig := sample.Event.Headers["X-Hub-Signature-256"][0]
	verified := bridge.VerifyWebhookHMAC(webhookcatcher.VerifyHMACInput{
		Payload:   sample.Event.Body,
		Secret:    "whsec_bridge",
		Signature: sig,
	})
	if !verified.Valid {
		t.Fatalf("VerifyWebhookHMAC failed: %+v", verified)
	}
	stopped := bridge.StopWebhookCatcher()
	if stopped.Running {
		t.Fatalf("expected stopped catcher, got %+v", stopped)
	}

	cryptoRes := bridge.ComputeCrypto(diagnostics.CryptoInput{
		Operation: "hmac-sha256",
		Input:     "hello",
		Secret:    "secret",
	})
	if !cryptoRes.OK || len(cryptoRes.Hex) != 64 {
		t.Fatalf("ComputeCrypto failed: %+v", cryptoRes)
	}

	bundle := bridge.BuildSafeAIBundle(diagnostics.SafeAIBundleInput{
		RawText:     "Authorization: Bearer tok_1234567890\nemail=dev@corp.test",
		MaskTokens:  true,
		MaskSecrets: true,
		MaskPII:     true,
		Locale:      "tr",
	})
	if !bundle.OK || bundle.TotalMasked < 2 || strings.Contains(bundle.RedactedText, "tok_1234567890") {
		t.Fatalf("BuildSafeAIBundle failed: %+v", bundle)
	}
}
