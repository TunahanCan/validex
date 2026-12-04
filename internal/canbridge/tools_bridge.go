package canbridge

import (
	"context"
	"errors"
	"time"

	"validex/internal/appidentity"
	"validex/internal/diagnostics"
	"validex/internal/mcpclient"
	"validex/internal/mockserver"
	"validex/internal/protocols"
	"validex/internal/webhookcatcher"
)

func (b *Bridge) GetMockServer() MockServerSnapshot {
	return b.snapshotMockServer("")
}

func (b *Bridge) UpdateMockRoutes(routes []MockRoute) MockServerSnapshot {
	b.mockMu.Lock()
	defer b.mockMu.Unlock()
	server := b.currentMockServer()
	if err := server.ReplaceRoutes(toMockRoutes(routes)); err != nil {
		return mockFailure(server, userErrorMockRoutesUpdate, err)
	}
	return mockSnapshot(server, "")
}

func (b *Bridge) StartMockServer(input MockStartInput) MockServerSnapshot {
	b.mockMu.Lock()
	defer b.mockMu.Unlock()
	current := b.currentMockServer()
	if current.Status().Running {
		return mockFailure(current, userErrorMockAlreadyRunning, nil)
	}
	routes := current.Routes()
	server := mockserver.New(mockserver.Options{EnableCORS: input.EnableCORS})
	if err := server.ReplaceRoutes(routes); err != nil {
		return mockFailure(current, userErrorMockRoutesPrepareStart, err)
	}
	if _, err := server.Start(input.Port); err != nil {
		return mockFailure(current, userErrorMockServerStart, err)
	}
	b.mu.Lock()
	b.mock = server
	b.mu.Unlock()
	return mockSnapshot(server, "")
}

func (b *Bridge) StopMockServer() MockServerSnapshot {
	b.mockMu.Lock()
	defer b.mockMu.Unlock()
	server := b.currentMockServer()
	ctx, cancel := context.WithTimeout(b.operationContext(), 3*time.Second)
	defer cancel()
	if err := server.Stop(ctx); err != nil {
		return mockFailure(server, userErrorMockServerStop, err)
	}
	return mockSnapshot(server, "")
}

func (b *Bridge) ClearMockHits() MockServerSnapshot {
	b.mockMu.Lock()
	defer b.mockMu.Unlock()
	server := b.currentMockServer()
	server.ClearHits()
	return mockSnapshot(server, "")
}

func (b *Bridge) ImportMockOpenAPI() MockServerSnapshot {
	ctx := b.runtimeContext()
	if ctx == nil {
		out := b.snapshotMockServer("")
		out.Error = newUserError(userErrorMockImportRuntimeUnavailable, nil, nil)
		return out
	}
	path, err := b.filePicker.Open(ctx, fileDialogOptions{
		Title:      "Mock route üretilecek OpenAPI dosyasını seç",
		Extensions: []string{"yaml", "yml", "json"},
	})
	if err != nil {
		out := b.snapshotMockServer("")
		out.Error = newUserError(userErrorMockImportFileDialog, nil, err)
		return out
	}
	if path == "" {
		snapshot := b.snapshotMockServer("")
		snapshot.Canceled = true
		return snapshot
	}
	routes, err := mockserver.ImportOpenAPIContext(ctx, path)
	if err != nil {
		b.mockMu.Lock()
		defer b.mockMu.Unlock()
		return mockFailure(
			b.currentMockServer(),
			userErrorMockImportInvalidOpenAPI,
			err,
		)
	}
	b.mockMu.Lock()
	defer b.mockMu.Unlock()
	server := b.currentMockServer()
	if !b.runtimeContextIsCurrent(ctx) {
		return mockFailure(
			server,
			userErrorMockImportCanceled,
			context.Canceled,
		)
	}
	if err := server.ReplaceRoutes(routes); err != nil {
		return mockFailure(server, userErrorMockImportApplyRoutes, err)
	}
	return mockSnapshot(server, path)
}

func (b *Bridge) RunSSE(input SSEInput) SSEResult {
	ctx, finish, err := b.beginToolOperation(input.OperationID)
	if err != nil {
		return SSEResult{
			Headers: map[string][]string{},
			Events:  []SSEEvent{},
			Error:   toolError(userErrorProtocolSSEStart, err),
		}
	}
	defer finish()

	result, err := protocols.ReadSSE(ctx, protocols.SSERequest{
		URL:                input.URL,
		Headers:            input.Headers,
		Timeout:            durationFromMS(input.TimeoutMS),
		MaxEvents:          input.MaxEvents,
		InsecureSkipVerify: input.InsecureSkipVerify,
	})
	return mapSSEResult(result, err)
}

func mapSSEResult(result protocols.SSEResult, err error) SSEResult {
	out := SSEResult{
		StatusCode: result.StatusCode,
		Headers:    nonNilMap(result.Headers),
		Events:     make([]SSEEvent, 0, len(result.Events)),
		DurationMS: result.Duration.Milliseconds(),
	}
	for _, event := range result.Events {
		out.Events = append(out.Events, SSEEvent{
			Event: event.Event, ID: event.ID, Data: event.Data,
			RetryMillis: event.RetryMillis, HasRetry: event.HasRetry,
		})
	}
	if err != nil {
		out.Error = toolError(userErrorProtocolSSERead, err)
	}
	return out
}

// --- MCP Inspector ---

func (b *Bridge) InspectMCP(input mcpclient.InspectRequest) mcpclient.InspectResult {
	return mcpclient.Inspect(b.operationContext(), input, appidentity.CurrentVersion())
}

func (b *Bridge) CallMCP(input mcpclient.CallRequest) mcpclient.CallResult {
	return mcpclient.Call(b.operationContext(), input, appidentity.CurrentVersion())
}

// --- Webhook Catcher & Replay ---

func (b *Bridge) currentWebhookCatcher() *webhookcatcher.Catcher {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.webhooks == nil {
		b.webhooks = webhookcatcher.New()
	}
	return b.webhooks
}

func (b *Bridge) GetWebhookCatcher() webhookcatcher.Status {
	return b.currentWebhookCatcher().Status()
}

func (b *Bridge) StartWebhookCatcher(input WebhookStartInput) webhookcatcher.Status {
	st, err := b.currentWebhookCatcher().Start(input.Port)
	if err != nil {
		st.Error = err.Error()
	}
	return st
}

func (b *Bridge) StopWebhookCatcher() webhookcatcher.Status {
	return b.currentWebhookCatcher().Stop()
}

func (b *Bridge) ClearWebhookEvents() webhookcatcher.Status {
	return b.currentWebhookCatcher().Clear()
}

func (b *Bridge) SendSampleWebhook(input WebhookSampleInput) WebhookSampleResult {
	ev, err := b.currentWebhookCatcher().SendSample(input.Provider, input.Secret)
	if err != nil {
		return WebhookSampleResult{OK: false, Error: err.Error()}
	}
	return WebhookSampleResult{OK: true, Event: &ev}
}

func (b *Bridge) VerifyWebhookHMAC(input webhookcatcher.VerifyHMACInput) webhookcatcher.VerifyHMACResult {
	return webhookcatcher.VerifyHMAC(input)
}

func (b *Bridge) ReplayWebhook(input webhookcatcher.ReplayInput) webhookcatcher.ReplayResult {
	return b.currentWebhookCatcher().Replay(b.operationContext(), input)
}

// --- Auth / Crypto Lab & Safe AI Debug Bundle ---

func (b *Bridge) VerifyJWT(input JWTVerificationInput) JWTVerificationResult {
	out := JWTVerificationResult{Status: "failed", Findings: []string{}}
	ctx, finish, err := b.beginToolOperation(input.OperationID)
	if err != nil {
		out.Error = diagnosticError(userErrorDiagnosticsJWTVerify, err)
		return out
	}
	defer finish()
	result, err := diagnostics.VerifyJWT(ctx, diagnostics.JWTVerificationRequest{
		Token: input.Token, PEM: input.PEM, JWKSURL: input.JWKSURL,
		ExpectedIssuer: input.ExpectedIssuer, ExpectedAudience: input.ExpectedAudience,
		AllowRemoteJWKS: input.AllowRemoteJWKS,
	}, diagnostics.JWTVerificationOptions{Timeout: durationFromMS(input.TimeoutMS)})
	if err != nil {
		out.Error = diagnosticError(userErrorDiagnosticsJWTVerify, err)
		return out
	}
	return JWTVerificationResult{
		Status: result.Status, SignatureVerified: result.SignatureVerified,
		ClaimsMatched: result.ClaimsMatched, Algorithm: result.Algorithm,
		KeyID: result.KeyID, KeySource: result.KeySource, Findings: result.Findings,
	}
}

func (b *Bridge) ComputeCrypto(input diagnostics.CryptoInput) diagnostics.CryptoResult {
	return diagnostics.ComputeCrypto(input)
}

func (b *Bridge) BuildSafeAIBundle(input diagnostics.SafeAIBundleInput) diagnostics.SafeAIBundleResult {
	return diagnostics.BuildSafeAIBundle(input)
}

func (b *Bridge) currentMockServer() *mockserver.Server {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.mock == nil {
		b.mock = mockserver.New(mockserver.Options{})
	}
	return b.mock
}

func (b *Bridge) snapshotMockServer(importedPath string) MockServerSnapshot {
	b.mockMu.Lock()
	defer b.mockMu.Unlock()
	return mockSnapshot(b.currentMockServer(), importedPath)
}

func toMockRoutes(routes []MockRoute) []mockserver.Route {
	result := make([]mockserver.Route, 0, len(routes))
	for _, route := range routes {
		result = append(result, mockserver.Route{
			ID: route.ID, Method: route.Method, Path: route.Path,
			Status: route.Status, Headers: route.Headers, Body: route.Body,
			DelayMS: route.DelayMS, Enabled: route.Enabled,
		})
	}
	return result
}

func mockSnapshot(server *mockserver.Server, importedPath string) MockServerSnapshot {
	state := server.Status()
	out := MockServerSnapshot{
		State: MockServerState{
			Running: state.Running, Host: state.Host, Port: state.Port,
			BaseURL: state.BaseURL, RouteCount: state.RouteCount,
			EnabledCount: state.EnabledCount, HitCount: state.HitCount,
			TotalHits: state.TotalHits, LastError: state.LastError,
		},
		Routes:       make([]MockRoute, 0),
		Hits:         make([]MockHit, 0),
		ImportedPath: importedPath,
	}
	if !state.StartedAt.IsZero() {
		out.State.StartedAt = state.StartedAt.UTC().Format(time.RFC3339Nano)
	}
	for _, route := range server.Routes() {
		out.Routes = append(out.Routes, MockRoute{
			ID: route.ID, Method: route.Method, Path: route.Path,
			Status: route.Status, Headers: nonNilMap(route.Headers), Body: route.Body,
			DelayMS: route.DelayMS, Enabled: route.Enabled,
		})
	}
	for _, hit := range server.Hits() {
		out.Hits = append(out.Hits, MockHit{
			ID: hit.ID, RouteID: hit.RouteID, Method: hit.Method, Path: hit.Path,
			RawQuery: hit.RawQuery, Status: hit.Status, Matched: hit.Matched,
			PathParams: hit.PathParams,
			Timestamp:  hit.Timestamp.UTC().Format(time.RFC3339Nano),
			DurationMS: hit.DurationMS,
		})
	}
	return out
}

func mockFailure(
	server *mockserver.Server,
	definition userErrorDefinition,
	err error,
) MockServerSnapshot {
	out := mockSnapshot(server, "")
	out.Error = newUserError(definition, nil, err)
	return out
}

func durationFromMS(value int) time.Duration {
	if value <= 0 {
		return 0
	}
	return time.Duration(value) * time.Millisecond
}

func toolError(
	definitions protocolUserErrorDefinitions,
	err error,
) *UserError {
	definition := definitions.Failed
	if errors.Is(err, context.DeadlineExceeded) {
		definition = definitions.Timeout
	} else if errors.Is(err, context.Canceled) {
		definition = definitions.Canceled
	} else if errors.Is(err, errInvalidToolOperation) ||
		errors.Is(err, protocols.ErrInvalidRequest) {
		definition = definitions.InvalidInput
	}
	return newUserError(definition, nil, err)
}

func diagnosticError(
	contextDefinition diagnosticUserErrorContext,
	err error,
) *UserError {
	class := diagnosticErrorFailed
	if errors.Is(err, context.DeadlineExceeded) {
		class = diagnosticErrorTimeout
	} else if errors.Is(err, context.Canceled) {
		class = diagnosticErrorCanceled
	} else {
		switch diagnostics.ErrorCode(err) {
		case diagnostics.CodeInvalidInput:
			class = diagnosticErrorInvalidInput
		case diagnostics.CodeUnsafeMethod:
			class = diagnosticErrorUnsafeMethod
		case diagnostics.CodeRequestFailed:
			class = diagnosticErrorRequestFailed
		case diagnostics.CodeResponseTooLarge:
			class = diagnosticErrorResponseTooLarge
		case diagnostics.CodeInvalidResponse:
			class = diagnosticErrorInvalidResponse
		case diagnostics.CodeLimitExceeded:
			class = diagnosticErrorLimitExceeded
		}
		if errors.Is(err, errInvalidToolOperation) {
			class = diagnosticErrorInvalidInput
		}
	}
	return newUserError(contextDefinition.definition(class), nil, err)
}
