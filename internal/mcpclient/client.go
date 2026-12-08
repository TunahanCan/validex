// Package mcpclient provides a zero-dependency Model Context Protocol (MCP)
// JSON-RPC 2.0 client supporting both Streamable HTTP (JSON / SSE) and local
// stdio transports for inspecting tools, resources, prompts, and executing calls.
package mcpclient

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"sync/atomic"
	"time"
)

const (
	defaultProtocolVersion = "2025-03-26"
	defaultTimeoutMS       = 15_000
	maxTimeoutMS           = 60_000
	maxResponseBytes       = 8 << 20 // 8 MiB
	maxStderrBytes         = 16 << 10
)

type Transport string

const (
	TransportHTTP  Transport = "http"
	TransportStdio Transport = "stdio"
)

type ServerTarget struct {
	Transport Transport         `json:"transport"`
	URL       string            `json:"url,omitempty"`
	Headers   map[string]string `json:"headers,omitempty"`
	Command   string            `json:"command,omitempty"`
	Args      []string          `json:"args,omitempty"`
	Env       map[string]string `json:"env,omitempty"`
	TimeoutMS int               `json:"timeoutMs,omitempty"`
}

type InspectRequest struct {
	ServerTarget
}

type CallRequest struct {
	ServerTarget
	Kind      string         `json:"kind"` // "tool" | "resource" | "prompt"
	Name      string         `json:"name,omitempty"`
	URI       string         `json:"uri,omitempty"`
	Arguments map[string]any `json:"arguments,omitempty"`
}

type ToolInfo struct {
	Name        string          `json:"name"`
	Description string          `json:"description,omitempty"`
	InputSchema json.RawMessage `json:"inputSchema,omitempty"`
}

type ResourceInfo struct {
	URI         string `json:"uri"`
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	MimeType    string `json:"mimeType,omitempty"`
}

type PromptArgument struct {
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	Required    bool   `json:"required,omitempty"`
}

type PromptInfo struct {
	Name        string           `json:"name"`
	Description string           `json:"description,omitempty"`
	Arguments   []PromptArgument `json:"arguments,omitempty"`
}

type WireEntry struct {
	Method     string `json:"method"`
	DurationMS int64  `json:"durationMs"`
	Request    string `json:"request"`
	Response   string `json:"response"`
	Error      string `json:"error,omitempty"`
}

type InspectResult struct {
	OK              bool           `json:"ok"`
	Transport       Transport      `json:"transport"`
	ServerName      string         `json:"serverName,omitempty"`
	ServerVersion   string         `json:"serverVersion,omitempty"`
	ProtocolVersion string         `json:"protocolVersion,omitempty"`
	SessionID       string         `json:"sessionId,omitempty"`
	DurationMS      int64          `json:"durationMs"`
	Tools           []ToolInfo     `json:"tools"`
	Resources       []ResourceInfo `json:"resources"`
	Prompts         []PromptInfo   `json:"prompts"`
	Transcript      []WireEntry    `json:"transcript"`
	Stderr          string         `json:"stderr,omitempty"`
	Error           string         `json:"error,omitempty"`
}

type CallResult struct {
	OK         bool            `json:"ok"`
	Kind       string          `json:"kind"`
	Target     string          `json:"target"`
	IsError    bool            `json:"isError,omitempty"`
	DurationMS int64           `json:"durationMs"`
	Result     json.RawMessage `json:"result,omitempty"`
	Transcript []WireEntry     `json:"transcript"`
	Stderr     string          `json:"stderr,omitempty"`
	Error      string          `json:"error,omitempty"`
}

type rpcRequest struct {
	JSONRPC string `json:"jsonrpc"`
	ID      int64  `json:"id,omitempty"`
	Method  string `json:"method"`
	Params  any    `json:"params,omitempty"`
}

type rpcError struct {
	Code    int             `json:"code"`
	Message string          `json:"message"`
	Data    json.RawMessage `json:"data,omitempty"`
}

type rpcResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Result  json.RawMessage `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

type session interface {
	call(ctx context.Context, method string, params any) (json.RawMessage, WireEntry, error)
	notify(ctx context.Context, method string, params any) error
	sessionID() string
	stderr() string
	close()
}

func normalizeTimeout(timeoutMS int) time.Duration {
	if timeoutMS <= 0 {
		timeoutMS = defaultTimeoutMS
	}
	if timeoutMS > maxTimeoutMS {
		timeoutMS = maxTimeoutMS
	}
	return time.Duration(timeoutMS) * time.Millisecond
}

func validateTarget(target ServerTarget) (Transport, error) {
	transport := Transport(strings.ToLower(strings.TrimSpace(string(target.Transport))))
	if transport == "" {
		if strings.TrimSpace(target.Command) != "" && strings.TrimSpace(target.URL) == "" {
			transport = TransportStdio
		} else {
			transport = TransportHTTP
		}
	}
	switch transport {
	case TransportHTTP:
		u := strings.TrimSpace(target.URL)
		if u == "" {
			return "", errors.New("MCP HTTP URL is required")
		}
		if !strings.HasPrefix(strings.ToLower(u), "http://") && !strings.HasPrefix(strings.ToLower(u), "https://") {
			return "", errors.New("MCP URL must start with http:// or https://")
		}
	case TransportStdio:
		if strings.TrimSpace(target.Command) == "" {
			return "", errors.New("MCP stdio command is required")
		}
	default:
		return "", fmt.Errorf("unsupported MCP transport %q (use http or stdio)", transport)
	}
	return transport, nil
}

func openSession(ctx context.Context, target ServerTarget, transport Transport) (session, error) {
	switch transport {
	case TransportHTTP:
		return newHTTPSession(target), nil
	case TransportStdio:
		return newStdioSession(ctx, target)
	default:
		return nil, fmt.Errorf("unsupported transport %q", transport)
	}
}

func performInitialize(ctx context.Context, s session, clientVersion string) (serverName, serverVersion, protocolVersion string, entry WireEntry, err error) {
	if clientVersion == "" {
		clientVersion = "2.0.0"
	}
	params := map[string]any{
		"protocolVersion": defaultProtocolVersion,
		"capabilities":    map[string]any{},
		"clientInfo": map[string]any{
			"name":    "Validex",
			"version": clientVersion,
		},
	}
	raw, entry, err := s.call(ctx, "initialize", params)
	if err != nil {
		return "", "", "", entry, err
	}
	var parsed struct {
		ProtocolVersion string `json:"protocolVersion"`
		ServerInfo      struct {
			Name    string `json:"name"`
			Version string `json:"version"`
		} `json:"serverInfo"`
	}
	_ = json.Unmarshal(raw, &parsed)
	_ = s.notify(ctx, "notifications/initialized", nil)
	return parsed.ServerInfo.Name, parsed.ServerInfo.Version, parsed.ProtocolVersion, entry, nil
}

// Inspect connects to an MCP server, runs the initialize handshake, and
// discovers tools, resources, and prompts along with full JSON-RPC wire logs.
func Inspect(ctx context.Context, req InspectRequest, clientVersion string) InspectResult {
	started := time.Now()
	out := InspectResult{
		Tools:      []ToolInfo{},
		Resources:  []ResourceInfo{},
		Prompts:    []PromptInfo{},
		Transcript: []WireEntry{},
	}

	transport, err := validateTarget(req.ServerTarget)
	if err != nil {
		out.Error = err.Error()
		return out
	}
	out.Transport = transport

	opCtx, cancel := context.WithTimeout(ctx, normalizeTimeout(req.TimeoutMS))
	defer cancel()

	s, err := openSession(opCtx, req.ServerTarget, transport)
	if err != nil {
		out.DurationMS = time.Since(started).Milliseconds()
		out.Error = err.Error()
		return out
	}
	defer func() {
		out.Stderr = s.stderr()
		out.SessionID = s.sessionID()
		s.close()
	}()

	name, ver, proto, initEntry, err := performInitialize(opCtx, s, clientVersion)
	out.Transcript = append(out.Transcript, initEntry)
	if err != nil {
		out.DurationMS = time.Since(started).Milliseconds()
		out.Error = fmt.Sprintf("MCP initialize failed: %v", err)
		return out
	}
	out.ServerName = name
	out.ServerVersion = ver
	out.ProtocolVersion = proto

	// Discover tools/list
	if raw, entry, callErr := s.call(opCtx, "tools/list", map[string]any{}); callErr == nil {
		out.Transcript = append(out.Transcript, entry)
		var resp struct {
			Tools []ToolInfo `json:"tools"`
		}
		if json.Unmarshal(raw, &resp) == nil && resp.Tools != nil {
			out.Tools = resp.Tools
		}
	} else {
		out.Transcript = append(out.Transcript, entry)
	}

	// Discover resources/list (optional capability)
	if raw, entry, callErr := s.call(opCtx, "resources/list", map[string]any{}); callErr == nil {
		out.Transcript = append(out.Transcript, entry)
		var resp struct {
			Resources []ResourceInfo `json:"resources"`
		}
		if json.Unmarshal(raw, &resp) == nil && resp.Resources != nil {
			out.Resources = resp.Resources
		}
	} else {
		out.Transcript = append(out.Transcript, entry)
	}

	// Discover prompts/list (optional capability)
	if raw, entry, callErr := s.call(opCtx, "prompts/list", map[string]any{}); callErr == nil {
		out.Transcript = append(out.Transcript, entry)
		var resp struct {
			Prompts []PromptInfo `json:"prompts"`
		}
		if json.Unmarshal(raw, &resp) == nil && resp.Prompts != nil {
			out.Prompts = resp.Prompts
		}
	} else {
		out.Transcript = append(out.Transcript, entry)
	}

	out.OK = true
	out.DurationMS = time.Since(started).Milliseconds()
	return out
}

// Call executes tools/call, resources/read, or prompts/get on an MCP server.
func Call(ctx context.Context, req CallRequest, clientVersion string) CallResult {
	started := time.Now()
	kind := strings.ToLower(strings.TrimSpace(req.Kind))
	if kind == "" {
		kind = "tool"
	}
	out := CallResult{
		Kind:       kind,
		Transcript: []WireEntry{},
	}

	transport, err := validateTarget(req.ServerTarget)
	if err != nil {
		out.Error = err.Error()
		return out
	}

	var method string
	var params map[string]any
	switch kind {
	case "tool":
		name := strings.TrimSpace(req.Name)
		if name == "" {
			out.Error = "tool name is required"
			return out
		}
		out.Target = name
		method = "tools/call"
		args := req.Arguments
		if args == nil {
			args = map[string]any{}
		}
		params = map[string]any{"name": name, "arguments": args}
	case "resource":
		uri := strings.TrimSpace(req.URI)
		if uri == "" {
			out.Error = "resource URI is required"
			return out
		}
		out.Target = uri
		method = "resources/read"
		params = map[string]any{"uri": uri}
	case "prompt":
		name := strings.TrimSpace(req.Name)
		if name == "" {
			out.Error = "prompt name is required"
			return out
		}
		out.Target = name
		method = "prompts/get"
		strArgs := map[string]string{}
		for k, v := range req.Arguments {
			if v != nil {
				strArgs[k] = fmt.Sprint(v)
			}
		}
		params = map[string]any{"name": name, "arguments": strArgs}
	default:
		out.Error = fmt.Sprintf("unsupported MCP call kind %q", kind)
		return out
	}

	opCtx, cancel := context.WithTimeout(ctx, normalizeTimeout(req.TimeoutMS))
	defer cancel()

	s, err := openSession(opCtx, req.ServerTarget, transport)
	if err != nil {
		out.DurationMS = time.Since(started).Milliseconds()
		out.Error = err.Error()
		return out
	}
	defer func() {
		out.Stderr = s.stderr()
		s.close()
	}()

	_, _, _, initEntry, err := performInitialize(opCtx, s, clientVersion)
	out.Transcript = append(out.Transcript, initEntry)
	if err != nil {
		out.DurationMS = time.Since(started).Milliseconds()
		out.Error = fmt.Sprintf("MCP initialize failed: %v", err)
		return out
	}

	raw, callEntry, err := s.call(opCtx, method, params)
	out.Transcript = append(out.Transcript, callEntry)
	out.DurationMS = time.Since(started).Milliseconds()
	if err != nil {
		out.Error = err.Error()
		return out
	}

	var errFlag struct {
		IsError bool `json:"isError"`
	}
	_ = json.Unmarshal(raw, &errFlag)
	out.IsError = errFlag.IsError
	out.Result = raw
	out.OK = true
	return out
}

// --- Streamable HTTP transport ---

type httpSession struct {
	url     string
	headers map[string]string
	client  *http.Client
	sid     string
	nextID  atomic.Int64
}

func newHTTPSession(target ServerTarget) *httpSession {
	return &httpSession{
		url:     strings.TrimSpace(target.URL),
		headers: target.Headers,
		client:  &http.Client{},
	}
}

func (s *httpSession) sessionID() string { return s.sid }
func (s *httpSession) stderr() string    { return "" }
func (s *httpSession) close()            { s.client.CloseIdleConnections() }

func (s *httpSession) notify(ctx context.Context, method string, params any) error {
	payload, _ := json.Marshal(rpcRequest{JSONRPC: "2.0", Method: method, Params: params})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.url, bytes.NewReader(payload))
	if err != nil {
		return err
	}
	s.applyHeaders(req)
	resp, err := s.client.Do(req)
	if err != nil {
		return err
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	_ = resp.Body.Close()
	return nil
}

func (s *httpSession) applyHeaders(req *http.Request) {
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	if s.sid != "" {
		req.Header.Set("Mcp-Session-Id", s.sid)
	}
	for k, v := range s.headers {
		if key := strings.TrimSpace(k); key != "" {
			req.Header.Set(key, v)
		}
	}
}

func (s *httpSession) call(ctx context.Context, method string, params any) (json.RawMessage, WireEntry, error) {
	started := time.Now()
	id := s.nextID.Add(1)
	reqBody, err := json.Marshal(rpcRequest{
		JSONRPC: "2.0",
		ID:      id,
		Method:  method,
		Params:  params,
	})
	entry := WireEntry{Method: method, Request: string(reqBody)}
	if err != nil {
		entry.Error = err.Error()
		return nil, entry, err
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, s.url, bytes.NewReader(reqBody))
	if err != nil {
		entry.Error = err.Error()
		return nil, entry, err
	}
	s.applyHeaders(httpReq)

	resp, err := s.client.Do(httpReq)
	entry.DurationMS = time.Since(started).Milliseconds()
	if err != nil {
		entry.Error = err.Error()
		return nil, entry, err
	}
	defer resp.Body.Close()

	if sid := strings.TrimSpace(resp.Header.Get("Mcp-Session-Id")); sid != "" {
		s.sid = sid
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes+1))
	if err != nil {
		entry.Error = err.Error()
		return nil, entry, err
	}
	if len(body) > maxResponseBytes {
		err = errors.New("MCP response exceeds 8 MiB limit")
		entry.Error = err.Error()
		return nil, entry, err
	}

	rawJSON, parseErr := extractRPCJSON(body, resp.Header.Get("Content-Type"), id)
	entry.Response = strings.TrimSpace(string(rawJSON))
	if resp.StatusCode >= 400 {
		err = fmt.Errorf("HTTP %d: %s", resp.StatusCode, truncateText(string(body), 300))
		entry.Error = err.Error()
		return nil, entry, err
	}
	if parseErr != nil {
		entry.Response = truncateText(strings.TrimSpace(string(body)), 1000)
		entry.Error = parseErr.Error()
		return nil, entry, parseErr
	}

	var envelope rpcResponse
	if err := json.Unmarshal(rawJSON, &envelope); err != nil {
		entry.Error = fmt.Sprintf("invalid JSON-RPC response: %v", err)
		return nil, entry, errors.New(entry.Error)
	}
	if envelope.Error != nil {
		err = fmt.Errorf("JSON-RPC error %d: %s", envelope.Error.Code, envelope.Error.Message)
		entry.Error = err.Error()
		return nil, entry, err
	}
	return envelope.Result, entry, nil
}

// extractRPCJSON handles both plain JSON responses and Streamable HTTP SSE streams.
func extractRPCJSON(body []byte, contentType string, expectedID int64) ([]byte, error) {
	trimmed := bytes.TrimSpace(body)
	if len(trimmed) == 0 {
		return nil, errors.New("empty MCP response body")
	}
	if !strings.Contains(strings.ToLower(contentType), "text/event-stream") && trimmed[0] == '{' {
		return trimmed, nil
	}

	scanner := bufio.NewScanner(bytes.NewReader(body))
	scanner.Buffer(make([]byte, 0, 64*1024), maxResponseBytes)
	var (
		dataLines []string
		lastJSON  []byte
		idStr     = fmt.Sprintf("%d", expectedID)
	)
	flush := func() []byte {
		if len(dataLines) == 0 {
			return nil
		}
		joined := strings.TrimSpace(strings.Join(dataLines, "\n"))
		dataLines = nil
		if joined == "" || joined[0] != '{' {
			return nil
		}
		lastJSON = []byte(joined)
		var peek struct {
			ID json.RawMessage `json:"id"`
		}
		if json.Unmarshal(lastJSON, &peek) == nil && strings.Trim(string(peek.ID), `" `) == idStr {
			return lastJSON
		}
		return nil
	}

	for scanner.Scan() {
		line := scanner.Text()
		if line == "" {
			if matched := flush(); matched != nil {
				return matched, nil
			}
			continue
		}
		if strings.HasPrefix(line, "data:") {
			dataLines = append(dataLines, strings.TrimSpace(strings.TrimPrefix(line, "data:")))
		}
	}
	if matched := flush(); matched != nil {
		return matched, nil
	}
	if len(lastJSON) > 0 {
		return lastJSON, nil
	}
	return nil, errors.New("no JSON-RPC message found in MCP response")
}

// --- Local stdio transport ---

type stdioSession struct {
	cmd    *exec.Cmd
	stdin  io.WriteCloser
	reader *bufio.Reader
	errBuf *limitedBuffer
	nextID atomic.Int64
}

type limitedBuffer struct {
	buf bytes.Buffer
	max int
}

func (b *limitedBuffer) Write(p []byte) (int, error) {
	remaining := b.max - b.buf.Len()
	if remaining > 0 {
		if len(p) > remaining {
			_, _ = b.buf.Write(p[:remaining])
		} else {
			_, _ = b.buf.Write(p)
		}
	}
	return len(p), nil
}

func newStdioSession(ctx context.Context, target ServerTarget) (*stdioSession, error) {
	cmd := exec.CommandContext(ctx, strings.TrimSpace(target.Command), target.Args...)
	if len(target.Env) > 0 {
		env := os.Environ()
		for k, v := range target.Env {
			if key := strings.TrimSpace(k); key != "" {
				env = append(env, key+"="+v)
			}
		}
		cmd.Env = env
	}
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, fmt.Errorf("open MCP stdin: %w", err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, fmt.Errorf("open MCP stdout: %w", err)
	}
	errBuf := &limitedBuffer{max: maxStderrBytes}
	cmd.Stderr = errBuf
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("start MCP command %q: %w", target.Command, err)
	}
	return &stdioSession{
		cmd:    cmd,
		stdin:  stdin,
		reader: bufio.NewReaderSize(stdout, 64*1024),
		errBuf: errBuf,
	}, nil
}

func (s *stdioSession) sessionID() string { return "" }
func (s *stdioSession) stderr() string    { return strings.TrimSpace(s.errBuf.buf.String()) }

func (s *stdioSession) close() {
	_ = s.stdin.Close()
	if s.cmd.Process != nil {
		_ = s.cmd.Process.Kill()
	}
	_ = s.cmd.Wait()
}

func (s *stdioSession) notify(_ context.Context, method string, params any) error {
	payload, err := json.Marshal(rpcRequest{JSONRPC: "2.0", Method: method, Params: params})
	if err != nil {
		return err
	}
	payload = append(payload, '\n')
	_, err = s.stdin.Write(payload)
	return err
}

func (s *stdioSession) call(ctx context.Context, method string, params any) (json.RawMessage, WireEntry, error) {
	started := time.Now()
	id := s.nextID.Add(1)
	reqBody, err := json.Marshal(rpcRequest{
		JSONRPC: "2.0",
		ID:      id,
		Method:  method,
		Params:  params,
	})
	entry := WireEntry{Method: method, Request: string(reqBody)}
	if err != nil {
		entry.Error = err.Error()
		return nil, entry, err
	}
	if _, err := s.stdin.Write(append(reqBody, '\n')); err != nil {
		entry.DurationMS = time.Since(started).Milliseconds()
		entry.Error = fmt.Sprintf("write MCP stdin: %v", err)
		return nil, entry, errors.New(entry.Error)
	}

	idStr := fmt.Sprintf("%d", id)
	type readRes struct {
		line []byte
		err  error
	}
	for {
		ch := make(chan readRes, 1)
		go func() {
			line, readErr := s.reader.ReadBytes('\n')
			ch <- readRes{line: line, err: readErr}
		}()
		select {
		case <-ctx.Done():
			entry.DurationMS = time.Since(started).Milliseconds()
			entry.Error = ctx.Err().Error()
			return nil, entry, ctx.Err()
		case res := <-ch:
			if res.err != nil && len(bytes.TrimSpace(res.line)) == 0 {
				entry.DurationMS = time.Since(started).Milliseconds()
				entry.Error = fmt.Sprintf("MCP stdout closed: %v", res.err)
				return nil, entry, errors.New(entry.Error)
			}
			trimmed := bytes.TrimSpace(res.line)
			if len(trimmed) == 0 || trimmed[0] != '{' {
				continue
			}
			var envelope rpcResponse
			if err := json.Unmarshal(trimmed, &envelope); err != nil {
				continue
			}
			// Skip server-initiated notifications (no matching id).
			if strings.Trim(string(envelope.ID), `" `) != idStr {
				continue
			}
			entry.DurationMS = time.Since(started).Milliseconds()
			entry.Response = string(trimmed)
			if envelope.Error != nil {
				err = fmt.Errorf("JSON-RPC error %d: %s", envelope.Error.Code, envelope.Error.Message)
				entry.Error = err.Error()
				return nil, entry, err
			}
			return envelope.Result, entry, nil
		}
	}
}

func truncateText(s string, max int) string {
	s = strings.TrimSpace(s)
	if len(s) <= max {
		return s
	}
	return s[:max] + "..."
}
