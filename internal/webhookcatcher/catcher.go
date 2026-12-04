// Package webhookcatcher provides a loopback-only local HTTP webhook inbox,
// constant-time HMAC signature verification (Stripe, GitHub, generic), and
// single or concurrent double-delivery (idempotency) webhook replay.
package webhookcatcher

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"hash"
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const (
	maxCapturedEvents = 100
	maxEventBodyBytes = 2 << 20 // 2 MiB
	maxReplayCount    = 5
	defaultReplayMS   = 15_000
)

type Event struct {
	ID          string              `json:"id"`
	ReceivedAt  string              `json:"receivedAt"`
	Method      string              `json:"method"`
	Path        string              `json:"path"`
	Query       string              `json:"query,omitempty"`
	Headers     map[string][]string `json:"headers"`
	Body        string              `json:"body"`
	ContentType string              `json:"contentType,omitempty"`
	SizeBytes   int64               `json:"sizeBytes"`
	RemoteAddr  string              `json:"remoteAddr,omitempty"`
}

type Status struct {
	Running    bool    `json:"running"`
	URL        string  `json:"url,omitempty"`
	Port       int     `json:"port"`
	TotalCount int     `json:"totalCount"`
	Events     []Event `json:"events"`
	Error      string  `json:"error,omitempty"`
}

type VerifyHMACInput struct {
	Payload   string `json:"payload"`
	Secret    string `json:"secret"`
	Signature string `json:"signature"`
	Algorithm string `json:"algorithm,omitempty"` // sha256 | sha512 | sha1
	Encoding  string `json:"encoding,omitempty"`  // hex | base64
}

type VerifyHMACResult struct {
	Valid         bool   `json:"valid"`
	Algorithm     string `json:"algorithm"`
	Encoding      string `json:"encoding"`
	Expected      string `json:"expected"`
	Provided      string `json:"provided"`
	MatchedFormat string `json:"matchedFormat,omitempty"`
	Error         string `json:"error,omitempty"`
}

type ReplayInput struct {
	TargetURL string            `json:"targetUrl"`
	Method    string            `json:"method,omitempty"`
	Headers   map[string]string `json:"headers,omitempty"`
	Body      string            `json:"body"`
	Count     int               `json:"count,omitempty"` // 1 = single replay, 2 = concurrent double-delivery
	TimeoutMS int               `json:"timeoutMs,omitempty"`
}

type ReplayAttempt struct {
	Attempt     int    `json:"attempt"`
	StatusCode  int    `json:"statusCode"`
	Status      string `json:"status"`
	DurationMS  int64  `json:"durationMs"`
	BodyPreview string `json:"bodyPreview,omitempty"`
	Error       string `json:"error,omitempty"`
}

type ReplayResult struct {
	OK                   bool            `json:"ok"`
	TargetURL            string          `json:"targetUrl"`
	Count                int             `json:"count"`
	IdempotentConsistent bool            `json:"idempotentConsistent"`
	Attempts             []ReplayAttempt `json:"attempts"`
	Error                string          `json:"error,omitempty"`
}

type Catcher struct {
	mu         sync.RWMutex
	running    bool
	url        string
	port       int
	server     *http.Server
	listener   net.Listener
	events     []Event
	totalCount int
	nextID     atomic.Uint64
	httpClient *http.Client
}

func New() *Catcher {
	return &Catcher{
		events:     []Event{},
		httpClient: &http.Client{},
	}
}

func (c *Catcher) Status() Status {
	c.mu.RLock()
	defer c.mu.RUnlock()
	copied := make([]Event, len(c.events))
	copy(copied, c.events)
	return Status{
		Running:    c.running,
		URL:        c.url,
		Port:       c.port,
		TotalCount: c.totalCount,
		Events:     copied,
	}
}

func (c *Catcher) Start(port int) (Status, error) {
	if port < 0 || port > 65535 {
		return c.Status(), fmt.Errorf("invalid port %d (expected 0-65535)", port)
	}

	c.mu.Lock()
	if c.running {
		st := c.statusLocked()
		c.mu.Unlock()
		return st, nil
	}

	ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", port))
	if err != nil {
		st := c.statusLocked()
		c.mu.Unlock()
		return st, fmt.Errorf("bind webhook catcher: %w", err)
	}
	tcpAddr, _ := ln.Addr().(*net.TCPAddr)
	actualPort := port
	if tcpAddr != nil {
		actualPort = tcpAddr.Port
	}

	srv := &http.Server{
		Handler:           http.HandlerFunc(c.handleIncoming),
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	c.running = true
	c.port = actualPort
	c.url = fmt.Sprintf("http://127.0.0.1:%d/webhook", actualPort)
	c.server = srv
	c.listener = ln
	st := c.statusLocked()
	c.mu.Unlock()

	go func() {
		_ = srv.Serve(ln)
	}()
	return st, nil
}

func (c *Catcher) Stop() Status {
	c.mu.Lock()
	srv := c.server
	c.running = false
	c.url = ""
	c.port = 0
	c.server = nil
	c.listener = nil
	c.mu.Unlock()

	if srv != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_ = srv.Shutdown(ctx)
	}
	return c.Status()
}

func (c *Catcher) Shutdown() {
	c.Stop()
	if c.httpClient != nil {
		c.httpClient.CloseIdleConnections()
	}
}

func (c *Catcher) Clear() Status {
	c.mu.Lock()
	c.events = []Event{}
	c.totalCount = 0
	st := c.statusLocked()
	c.mu.Unlock()
	return st
}

func (c *Catcher) statusLocked() Status {
	copied := make([]Event, len(c.events))
	copy(copied, c.events)
	return Status{
		Running:    c.running,
		URL:        c.url,
		Port:       c.port,
		TotalCount: c.totalCount,
		Events:     copied,
	}
}

func (c *Catcher) handleIncoming(w http.ResponseWriter, r *http.Request) {
	bodyBytes, _ := io.ReadAll(io.LimitReader(r.Body, maxEventBodyBytes+1))
	if len(bodyBytes) > maxEventBodyBytes {
		bodyBytes = bodyBytes[:maxEventBodyBytes]
	}

	headers := make(map[string][]string, len(r.Header))
	for k, vals := range r.Header {
		copied := make([]string, len(vals))
		copy(copied, vals)
		headers[k] = copied
	}

	ev := Event{
		ID:          fmt.Sprintf("wh-%d", c.nextID.Add(1)),
		ReceivedAt:  time.Now().UTC().Format(time.RFC3339Nano),
		Method:      r.Method,
		Path:        r.URL.Path,
		Query:       r.URL.RawQuery,
		Headers:     headers,
		Body:        string(bodyBytes),
		ContentType: r.Header.Get("Content-Type"),
		SizeBytes:   int64(len(bodyBytes)),
		RemoteAddr:  r.RemoteAddr,
	}
	c.recordEvent(ev)

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "id": ev.ID})
}

func (c *Catcher) recordEvent(ev Event) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.totalCount++
	c.events = append([]Event{ev}, c.events...)
	if len(c.events) > maxCapturedEvents {
		c.events = c.events[:maxCapturedEvents]
	}
}

// SendSample dispatches a realistic signed webhook directly into the local catcher
// (in-memory if called without live socket, or over HTTP when running) so users
// can verify HMAC & Replay flows in one click.
func (c *Catcher) SendSample(provider, secret string) (Event, error) {
	c.mu.RLock()
	running := c.running
	c.mu.RUnlock()
	if !running {
		return Event{}, errors.New("webhook catcher is not running; start it first")
	}

	provider = strings.ToLower(strings.TrimSpace(provider))
	if secret == "" {
		secret = "whsec_validex_demo_secret"
	}
	now := time.Now().UTC()
	var (
		path    string
		payload string
		headers = map[string][]string{
			"Content-Type": {"application/json"},
			"User-Agent":   {"Validex-Webhook-Simulator/2.0"},
		}
	)

	switch provider {
	case "github":
		path = "/webhook/github"
		payload = fmt.Sprintf(`{"action":"opened","repository":{"full_name":"acme/payments-api"},"pull_request":{"number":142,"title":"Add idempotency key validation"},"sent_at":"%s"}`, now.Format(time.RFC3339))
		sig := computeHMACString(payload, secret, "sha256", "hex")
		headers["X-GitHub-Event"] = []string{"pull_request"}
		headers["X-GitHub-Delivery"] = []string{fmt.Sprintf("gh-%d", now.UnixNano())}
		headers["X-Hub-Signature-256"] = []string{"sha256=" + sig}
	default:
		path = "/webhook/stripe"
		payload = fmt.Sprintf(`{"id":"evt_%d","type":"payment_intent.succeeded","created":%d,"data":{"object":{"id":"pi_3QxValidex42","amount":4900,"currency":"try","status":"succeeded"}}}`, now.Unix(), now.Unix())
		ts := strconv.FormatInt(now.Unix(), 10)
		sig := computeHMACString(ts+"."+payload, secret, "sha256", "hex")
		headers["Stripe-Signature"] = []string{fmt.Sprintf("t=%s,v1=%s", ts, sig)}
		headers["X-Idempotency-Key"] = []string{fmt.Sprintf("idem_%d", now.Unix())}
	}

	ev := Event{
		ID:          fmt.Sprintf("wh-%d", c.nextID.Add(1)),
		ReceivedAt:  now.Format(time.RFC3339Nano),
		Method:      http.MethodPost,
		Path:        path,
		Headers:     headers,
		Body:        payload,
		ContentType: "application/json",
		SizeBytes:   int64(len(payload)),
		RemoteAddr:  "127.0.0.1:simulator",
	}
	c.recordEvent(ev)
	return ev, nil
}

// VerifyHMAC validates webhook signatures in constant time, supporting raw hex/base64,
// prefixed headers (`sha256=...`, `sha512=...`, `sha1=...`), and Stripe's `t=<ts>,v1=<sig>`.
func VerifyHMAC(input VerifyHMACInput) VerifyHMACResult {
	alg := strings.ToLower(strings.TrimSpace(input.Algorithm))
	if alg == "" {
		alg = "sha256"
	}
	enc := strings.ToLower(strings.TrimSpace(input.Encoding))
	if enc == "" {
		enc = "hex"
	}
	out := VerifyHMACResult{
		Algorithm: alg,
		Encoding:  enc,
		Provided:  strings.TrimSpace(input.Signature),
	}
	if _, ok := hashFactory(alg); !ok {
		out.Error = fmt.Sprintf("unsupported HMAC algorithm %q (use sha256, sha512, or sha1)", alg)
		return out
	}
	if enc != "hex" && enc != "base64" {
		out.Error = fmt.Sprintf("unsupported encoding %q (use hex or base64)", enc)
		return out
	}
	if input.Secret == "" {
		out.Error = "shared secret is required"
		return out
	}

	// Detect Stripe-style "t=1700000000,v1=abcdef..." signature format.
	if ts, v1s, ok := parseStripeSignatureHeader(out.Provided); ok {
		expected := computeHMACString(ts+"."+input.Payload, input.Secret, alg, enc)
		out.Expected = expected
		out.MatchedFormat = "stripe-v1"
		for _, candidate := range v1s {
			if constantTimeEqual(expected, candidate, enc) {
				out.Valid = true
				return out
			}
		}
		return out
	}

	expected := computeHMACString(input.Payload, input.Secret, alg, enc)
	out.Expected = expected
	if out.Provided == "" {
		return out
	}

	cleaned := stripSignaturePrefix(out.Provided)
	if cleaned != out.Provided {
		out.MatchedFormat = "prefixed"
	} else {
		out.MatchedFormat = "raw"
	}
	out.Valid = constantTimeEqual(expected, cleaned, enc)
	return out
}

func (c *Catcher) Replay(ctx context.Context, input ReplayInput) ReplayResult {
	targetURL := strings.TrimSpace(input.TargetURL)
	count := input.Count
	if count <= 0 {
		count = 1
	}
	if count > maxReplayCount {
		count = maxReplayCount
	}
	out := ReplayResult{
		TargetURL: targetURL,
		Count:     count,
		Attempts:  make([]ReplayAttempt, count),
	}
	if targetURL == "" || (!strings.HasPrefix(strings.ToLower(targetURL), "http://") && !strings.HasPrefix(strings.ToLower(targetURL), "https://")) {
		out.Error = "target URL must start with http:// or https://"
		return out
	}
	method := strings.ToUpper(strings.TrimSpace(input.Method))
	if method == "" {
		method = http.MethodPost
	}
	timeoutMS := input.TimeoutMS
	if timeoutMS <= 0 {
		timeoutMS = defaultReplayMS
	}
	if timeoutMS > 60_000 {
		timeoutMS = 60_000
	}
	opCtx, cancel := context.WithTimeout(ctx, time.Duration(timeoutMS)*time.Millisecond)
	defer cancel()

	var wg sync.WaitGroup
	for i := 0; i < count; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			started := time.Now()
			attempt := ReplayAttempt{Attempt: idx + 1}

			req, err := http.NewRequestWithContext(opCtx, method, targetURL, bytes.NewBufferString(input.Body))
			if err != nil {
				attempt.Error = err.Error()
				out.Attempts[idx] = attempt
				return
			}
			for k, v := range input.Headers {
				key := strings.TrimSpace(k)
				lower := strings.ToLower(key)
				if key == "" || lower == "host" || lower == "content-length" || lower == "connection" || lower == "transfer-encoding" {
					continue
				}
				req.Header.Set(key, v)
			}
			if req.Header.Get("Content-Type") == "" && strings.TrimSpace(input.Body) != "" {
				req.Header.Set("Content-Type", "application/json")
			}

			resp, err := c.httpClient.Do(req)
			attempt.DurationMS = time.Since(started).Milliseconds()
			if err != nil {
				attempt.Error = err.Error()
				out.Attempts[idx] = attempt
				return
			}
			defer resp.Body.Close()

			body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
			attempt.StatusCode = resp.StatusCode
			attempt.Status = resp.Status
			attempt.BodyPreview = strings.TrimSpace(string(body))
			out.Attempts[idx] = attempt
		}(i)
	}
	wg.Wait()

	allSucceeded := true
	consistent := true
	firstStatus := 0
	for i, a := range out.Attempts {
		if a.Error != "" {
			allSucceeded = false
			consistent = false
			continue
		}
		if i == 0 {
			firstStatus = a.StatusCode
		} else if a.StatusCode != firstStatus {
			consistent = false
		}
	}
	out.OK = allSucceeded
	out.IdempotentConsistent = consistent && allSucceeded
	return out
}

func hashFactory(alg string) (func() hash.Hash, bool) {
	switch alg {
	case "sha256":
		return sha256.New, true
	case "sha512":
		return sha512.New, true
	case "sha1":
		return sha1.New, true
	default:
		return nil, false
	}
}

func computeHMACString(payload, secret, alg, enc string) string {
	fn, ok := hashFactory(alg)
	if !ok {
		return ""
	}
	mac := hmac.New(fn, []byte(secret))
	_, _ = mac.Write([]byte(payload))
	sum := mac.Sum(nil)
	if enc == "base64" {
		return base64.StdEncoding.EncodeToString(sum)
	}
	return hex.EncodeToString(sum)
}

func stripSignaturePrefix(sig string) string {
	lower := strings.ToLower(sig)
	for _, prefix := range []string{"sha256=", "sha512=", "sha1="} {
		if strings.HasPrefix(lower, prefix) {
			return strings.TrimSpace(sig[len(prefix):])
		}
	}
	return sig
}

func parseStripeSignatureHeader(header string) (timestamp string, v1 []string, ok bool) {
	if !strings.Contains(header, "t=") || !strings.Contains(header, "v1=") {
		return "", nil, false
	}
	parts := strings.Split(header, ",")
	for _, part := range parts {
		kv := strings.SplitN(strings.TrimSpace(part), "=", 2)
		if len(kv) != 2 {
			continue
		}
		switch kv[0] {
		case "t":
			timestamp = strings.TrimSpace(kv[1])
		case "v1":
			if val := strings.TrimSpace(kv[1]); val != "" {
				v1 = append(v1, val)
			}
		}
	}
	return timestamp, v1, timestamp != "" && len(v1) > 0
}

func constantTimeEqual(expected, provided, enc string) bool {
	if enc == "hex" {
		expected = strings.ToLower(strings.TrimSpace(expected))
		provided = strings.ToLower(strings.TrimSpace(provided))
	} else {
		expected = strings.TrimSpace(expected)
		provided = strings.TrimSpace(provided)
	}
	return hmac.Equal([]byte(expected), []byte(provided))
}
