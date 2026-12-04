package perftest

import (
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"validex/internal/assertions"
	"validex/internal/httpexec"
)

func basePlan(rawURL string) Plan {
	return Plan{
		Version: CurrentPlanVersion,
		Scenario: Scenario{Steps: []Step{{
			ID: "request", Request: Request{Method: http.MethodGet, URL: rawURL, TimeoutMS: 1000},
		}}},
		Workload: Workload{Stages: []Stage{{Model: WorkloadConstantVUs, VUs: 1, Iterations: 1}}},
	}
}

func TestManagerReturnsIndependentTerminalReportsAndSnapshots(t *testing.T) {
	t.Parallel()
	server := httptest.NewServer(http.HandlerFunc(func(response http.ResponseWriter, _ *http.Request) {
		response.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()

	plan := basePlan(server.URL)
	plan.Variables = map[string]string{"region": "eu"}
	plan.Tags = map[string]string{"suite": "copy-test"}
	manager := NewManager(ManagerOptions{})
	defer manager.Close()
	runID, err := manager.Start(context.Background(), plan)
	if err != nil {
		t.Fatal(err)
	}
	first, err := manager.Wait(context.Background(), runID)
	if err != nil {
		t.Fatal(err)
	}
	if len(first.Samples) == 0 || len(first.Metrics.Requests.Latency.All.Buckets) == 0 {
		t.Fatalf("terminal report lacks clone fixtures: %+v", first.Metrics)
	}

	first.Plan.Variables["region"] = "mutated"
	first.Samples[0].Tags["suite"] = "mutated"
	first.Metrics.Requests.Latency.All.Buckets[0].Count = 999
	step := first.Metrics.ByStep["request"]
	step.Requests = 999
	first.Metrics.ByStep["request"] = step

	second, err := manager.Wait(context.Background(), runID)
	if err != nil {
		t.Fatal(err)
	}
	snapshot, err := manager.Snapshot(runID)
	if err != nil {
		t.Fatal(err)
	}
	if second.Plan.Variables["region"] != "[REDACTED]" || second.Samples[0].Tags["suite"] != protectedValue("copy-test", true) {
		t.Fatalf("terminal report retained caller mutation: %+v %+v", second.Plan.Variables, second.Samples[0].Tags)
	}
	if second.Metrics.Requests.Latency.All.Buckets[0].Count == 999 || second.Metrics.ByStep["request"].Requests == 999 || snapshot.Metrics.ByStep["request"].Requests == 999 {
		t.Fatal("terminal metrics retained caller mutation")
	}
}

func TestManagerOwnsStartedPlanAndReturnsIndependentRunningSnapshots(t *testing.T) {
	t.Parallel()
	secondStarted := make(chan struct{})
	releaseSecond := make(chan struct{})
	var releaseOnce sync.Once
	release := func() { releaseOnce.Do(func() { close(releaseSecond) }) }
	var calls atomic.Int64
	server := httptest.NewServer(http.HandlerFunc(func(response http.ResponseWriter, _ *http.Request) {
		if calls.Add(1) == 2 {
			close(secondStarted)
			<-releaseSecond
		}
		response.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()

	plan := basePlan(server.URL)
	plan.Tags = map[string]string{"suite": "owned-plan"}
	plan.Workload.Stages[0].Iterations = 2
	plan.Scenario.Steps[0].Assertions = []assertions.Assertion{{
		Target: assertions.TargetStatus, Operator: assertions.OperatorEquals, Expected: http.StatusNoContent,
	}}
	manager := NewManager(ManagerOptions{})
	defer func() {
		release()
		_ = manager.Close()
	}()
	runID, err := manager.Start(context.Background(), plan)
	if err != nil {
		t.Fatal(err)
	}

	// A successful Start transfers an owned copy to the manager.
	plan.Tags["suite"] = "caller-mutation"
	plan.Scenario.Steps[0].Request.URL = "not-a-url"
	select {
	case <-secondStarted:
	case <-time.After(3 * time.Second):
		t.Fatal("second iteration did not start")
	}

	first, err := manager.Snapshot(runID)
	if err != nil {
		t.Fatal(err)
	}
	if len(first.Samples) != 1 || len(first.Samples[0].Assertions) != 1 {
		t.Fatalf("running snapshot fixtures = %#v", first.Samples)
	}
	first.Samples[0].Tags["suite"] = "snapshot-mutation"
	first.Samples[0].Assertions[0].Message = "snapshot-mutation"
	second, err := manager.Snapshot(runID)
	if err != nil {
		t.Fatal(err)
	}
	if second.Samples[0].Tags["suite"] != protectedValue("owned-plan", true) || second.Samples[0].Assertions[0].Message == "snapshot-mutation" {
		t.Fatalf("running snapshot retained caller mutation: %#v", second.Samples[0])
	}

	release()
	report, err := manager.Wait(context.Background(), runID)
	if err != nil {
		t.Fatal(err)
	}
	if report.Status != StatusCompleted || report.Metrics.CompletedIterations != 2 || report.Samples[0].Tags["suite"] != protectedValue("owned-plan", true) {
		t.Fatalf("owned plan report = %#v", report)
	}
}

func TestPlanValidationFingerprintAndSecretNormalization(t *testing.T) {
	plan := basePlan("https://example.test/path?access_token=literal")
	plan.Variables = map[string]string{"api_token": "first", "region": "eu"}
	plan.Scenario.Steps[0].Request.Headers = []HeaderField{{Name: "Authorization", Value: "Bearer first"}}
	if err := ValidatePlan(plan); err != nil {
		t.Fatalf("ValidatePlan: %v", err)
	}
	first, err := Fingerprint(plan)
	if err != nil {
		t.Fatal(err)
	}
	plan.Name = "display name does not affect execution"
	nameOnly, _ := Fingerprint(plan)
	if nameOnly != first {
		t.Fatalf("display name changed fingerprint: %s != %s", nameOnly, first)
	}
	plan.Variables["api_token"] = "second"
	plan.Scenario.Steps[0].Request.Headers[0].Value = "Bearer second"
	plan.Scenario.Steps[0].Request.URL = "https://example.test/path?access_token=another"
	second, err := Fingerprint(plan)
	if err != nil {
		t.Fatal(err)
	}
	if first == second {
		t.Fatal("hashed secret configuration change did not change fingerprint")
	}
	plan.Variables["region"] = "us"
	third, _ := Fingerprint(plan)
	if third == second {
		t.Fatal("non-secret configuration change did not change fingerprint")
	}
	plan.Scenario.Steps[0].Request.URL = "https://example.test/path?access_token=another&page=1"
	pageOne, _ := Fingerprint(plan)
	plan.Scenario.Steps[0].Request.URL = "https://example.test/path?access_token=another&page=2"
	pageTwo, _ := Fingerprint(plan)
	if pageOne == pageTwo {
		t.Fatal("non-sensitive query change did not change fingerprint")
	}
	plan.Scenario.Steps[0].Request.Body = `{"password":"first-secret"}`
	bodyOne, _ := Fingerprint(plan)
	plan.Scenario.Steps[0].Request.Body = `{"password":"second-secret"}`
	bodyTwo, _ := Fingerprint(plan)
	if bodyOne == bodyTwo {
		t.Fatal("hashed request body change did not change fingerprint")
	}

	bad := basePlan("ftp://example.test")
	if err := ValidatePlan(bad); !errors.Is(err, ErrInvalidPlan) {
		t.Fatalf("expected ErrInvalidPlan, got %v", err)
	}
	bad = basePlan("https://example.test")
	bad.Workload.Stages[0] = Stage{Model: WorkloadRampingVUs, StartVUs: 1, TargetVUs: 2, Iterations: 3}
	if err := ValidatePlan(bad); !errors.Is(err, ErrInvalidPlan) {
		t.Fatalf("expected ramp duration validation, got %v", err)
	}
}

func TestPlanValidationPreflightsHTTPTokenAndSpecialHeaders(t *testing.T) {
	t.Parallel()
	valid := []struct {
		name    string
		method  string
		body    string
		headers []HeaderField
	}{
		{
			name:   "literal host and content length",
			method: http.MethodPost,
			body:   "abc",
			headers: []HeaderField{
				{Name: "Host", Value: "api.example.test:8443"},
				{Name: "Content-Length", Value: "3"},
			},
		},
		{
			name:    "chunked extension request",
			method:  "REPORT",
			headers: []HeaderField{{Name: "Transfer-Encoding", Value: "chunked"}},
		},
		{
			name:    "templated host is checked after interpolation",
			method:  http.MethodGet,
			headers: []HeaderField{{Name: "Host", Value: "{{target_host}}"}},
		},
	}
	for _, test := range valid {
		test := test
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			plan := basePlan("https://example.test")
			plan.Scenario.Steps[0].Request.Method = test.method
			plan.Scenario.Steps[0].Request.Body = test.body
			plan.Scenario.Steps[0].Request.Headers = test.headers
			if err := ValidatePlan(plan); err != nil {
				t.Fatalf("valid request preflight failed: %v", err)
			}
		})
	}

	invalid := []struct {
		name    string
		method  string
		body    string
		headers []HeaderField
	}{
		{name: "method is not an RFC token", method: "GET/2"},
		{name: "header name is not an RFC token", method: http.MethodGet, headers: []HeaderField{{Name: "X@(Bad)", Value: "x"}}},
		{name: "header value contains control byte", method: http.MethodGet, headers: []HeaderField{{Name: "X-Test", Value: "x\x00y"}}},
		{name: "invalid literal host", method: http.MethodGet, headers: []HeaderField{{Name: "Host", Value: " bad.example"}}},
		{name: "content length mismatch", method: http.MethodPost, body: "abc", headers: []HeaderField{{Name: "Content-Length", Value: "2"}}},
		{name: "framing conflict", method: http.MethodPost, headers: []HeaderField{{Name: "Content-Length", Value: "0"}, {Name: "Transfer-Encoding", Value: "chunked"}}},
		{name: "unsupported transfer encoding", method: http.MethodPost, headers: []HeaderField{{Name: "Transfer-Encoding", Value: "gzip"}}},
		{name: "trailer is unsupported", method: http.MethodPost, headers: []HeaderField{{Name: "Trailer", Value: "X-Checksum"}}},
	}
	for _, test := range invalid {
		test := test
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			plan := basePlan("https://example.test")
			plan.Scenario.Steps[0].Request.Method = test.method
			plan.Scenario.Steps[0].Request.Body = test.body
			plan.Scenario.Steps[0].Request.Headers = test.headers
			if err := ValidatePlan(plan); !errors.Is(err, ErrInvalidPlan) {
				t.Fatalf("invalid request preflight error = %v", err)
			}
		})
	}
}

func TestManagerScenarioLifecycleVariablesCookiesAssertionsAndMetrics(t *testing.T) {
	var setup, teardown, use atomic.Int64
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/setup":
			setup.Add(1)
			http.SetCookie(w, &http.Cookie{Name: "global", Value: "setup-cookie", Path: "/"})
			w.Header().Set("X-Session-Token", "secret-session")
			w.WriteHeader(http.StatusNoContent)
		case "/login":
			http.SetCookie(w, &http.Cookie{Name: "sid", Value: "cookie-value", Path: "/"})
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"access":{"token":"iteration-token"}}`))
		case "/use":
			use.Add(1)
			cookie, err := r.Cookie("sid")
			setupCookie, setupCookieErr := r.Cookie("global")
			body, _ := io.ReadAll(r.Body)
			if err != nil || cookie.Value != "cookie-value" || setupCookieErr != nil || setupCookie.Value != "setup-cookie" || r.Method != http.MethodPut ||
				r.Header.Get("Authorization") != "Bearer iteration-token" ||
				r.Header.Get("X-Regex") != "iteration-token" ||
				r.Header.Get("X-Cookie") != "cookie-value" ||
				r.Header.Get("X-Session") != "secret-session" ||
				r.Header.Get("X-Row") == "" || !strings.Contains(string(body), r.Header.Get("X-Row")) {
				http.Error(w, "state not propagated", http.StatusUnauthorized)
				return
			}
			w.Header().Set("X-API-Key", "response-secret")
			w.WriteHeader(http.StatusAccepted)
		case "/teardown":
			if r.Header.Get("X-Session") != "secret-session" {
				http.Error(w, "setup variable not available", http.StatusUnauthorized)
				return
			}
			teardown.Add(1)
			w.WriteHeader(http.StatusNoContent)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	status := func(code int) []assertions.Assertion {
		return []assertions.Assertion{{Target: assertions.TargetStatus, Operator: assertions.OperatorEquals, Expected: code}}
	}
	plan := Plan{
		Version: CurrentPlanVersion, Name: "integration", Seed: 42,
		Variables:  map[string]string{"api_token": "plan-secret"},
		DataFeeder: &DataFeeder{Mode: FeederSequential, Rows: []map[string]string{{"row": "a"}, {"row": "b"}}},
		Setup:      []Step{{ID: "setup", Request: Request{Method: "POST", URL: server.URL + "/setup"}, Assertions: status(204), Extractors: []Extractor{{Name: "session_token", Source: ExtractorHeader, Path: "X-Session-Token", Required: true}}}},
		Scenario: Scenario{Steps: []Step{
			{ID: "login", Request: Request{Method: "POST", URL: server.URL + "/login"}, Assertions: status(200), Extractors: []Extractor{{Name: "token", Source: ExtractorJSONPath, Path: "$.access.token", Required: true, Overwrite: true}, {Name: "regex_token", Source: ExtractorRegex, Pattern: `"token":"([^"]+)"`, Group: 1, Required: true, Overwrite: true}, {Name: "cookie_value", Source: ExtractorCookie, Path: "sid", Required: true, Overwrite: true}}, Tags: map[string]string{"operation": "auth"}},
			{ID: "use", Request: Request{Method: "PUT", URL: server.URL + "/use", Headers: []HeaderField{{Name: "Authorization", Value: "Bearer {{token}}"}, {Name: "X-Regex", Value: "{{regex_token}}"}, {Name: "X-Cookie", Value: "{{cookie_value}}"}, {Name: "X-Session", Value: "{{session_token}}"}, {Name: "X-Row", Value: "{{row}}"}}, Body: `{"row":"{{row}}"}`}, Assertions: append(status(202), assertions.Assertion{Target: assertions.TargetHeader, Path: "X-API-Key", Operator: assertions.OperatorEquals, Expected: "response-secret"}), Tags: map[string]string{"operation": "use"}},
		}},
		Teardown:   []Step{{ID: "teardown", Request: Request{Method: "DELETE", URL: server.URL + "/teardown", Headers: []HeaderField{{Name: "X-Session", Value: "{{session_token}}"}}}, Assertions: status(204)}},
		Workload:   Workload{Stages: []Stage{{Model: WorkloadConstantVUs, VUs: 2, Iterations: 6}}},
		Transport:  Transport{ConnectionMode: ConnectionWarm, CookieJarPerVU: true, FollowRedirects: true, DefaultTimeoutMS: 1000},
		Thresholds: []Threshold{{Metric: MetricSuccessRate, Operator: ThresholdEQ, Value: 1, Scope: ThresholdScope{StepID: "use"}}},
	}
	manager := NewManager(ManagerOptions{Limits: Limits{MaxSamples: 4, TimeBucketWidthMS: 10}})
	defer manager.Close()
	id, err := manager.Start(context.Background(), plan)
	if err != nil {
		t.Fatal(err)
	}
	report, err := manager.Wait(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	if report.Status != StatusCompleted || report.Metrics.CompletedIterations != 6 || report.Metrics.SuccessfulIterations != 6 {
		t.Fatalf("unexpected report state: status=%s metrics=%+v error=%s", report.Status, report.Metrics, report.Error)
	}
	if setup.Load() != 1 || teardown.Load() != 1 || use.Load() != 6 {
		t.Fatalf("lifecycle calls setup=%d use=%d teardown=%d", setup.Load(), use.Load(), teardown.Load())
	}
	useTag := "operation=" + protectedValue("use", true)
	if report.Metrics.ByStep["use"].Successful != 6 || report.Metrics.ByTag[useTag].Requests != 6 {
		t.Fatalf("missing breakdowns: steps=%+v tags=%+v", report.Metrics.ByStep, report.Metrics.ByTag)
	}
	if report.Metrics.Requests.Requests != 12 || report.Metrics.Lifecycle.Setup.Requests != 1 || report.Metrics.Lifecycle.Teardown.Requests != 1 {
		t.Fatalf("lifecycle traffic was not separated: overall=%+v lifecycle=%+v", report.Metrics.Requests, report.Metrics.Lifecycle)
	}
	if _, exists := report.Metrics.ByStep["setup"]; exists {
		t.Fatalf("setup traffic leaked into load breakdown: %+v", report.Metrics.ByStep)
	}
	if report.Metrics.MaxActiveVUs != 2 || report.Metrics.MaxInFlightRequests == 0 || report.Metrics.SchedulingDelay.Count != 6 {
		t.Fatalf("concurrency/scheduling metrics are wrong: %+v", report.Metrics)
	}
	if len(report.Thresholds) != 1 || !report.Thresholds[0].Passed {
		t.Fatalf("threshold failed: %+v", report.Thresholds)
	}
	if len(report.Samples) != 4 || !report.SamplesTruncated {
		t.Fatalf("sample bound not enforced: len=%d truncated=%v", len(report.Samples), report.SamplesTruncated)
	}
	encoded, _ := json.Marshal(report)
	for _, secret := range []string{"plan-secret", "response-secret", "secret-session"} {
		if strings.Contains(string(encoded), secret) {
			t.Fatalf("report leaked %q: %s", secret, encoded)
		}
	}
	if report.Plan.Variables["api_token"] != "[REDACTED]" || report.Plan.Scenario.Steps[1].Request.Headers[0].Value != "[REDACTED]" {
		t.Fatalf("report plan was not redacted: %+v", report.Plan)
	}
	if report.Plan.Scenario.Steps[1].Request.Body != "[REDACTED]" {
		t.Fatalf("report request body was not redacted: %q", report.Plan.Scenario.Steps[1].Request.Body)
	}
}

func TestArrivalRateDropsAndCancellation(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		time.Sleep(40 * time.Millisecond)
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()
	plan := basePlan(server.URL)
	plan.Workload.Stages[0] = Stage{Model: WorkloadConstantArrivalRate, DurationMS: 120, RatePerSecond: 250, MaxVUs: 1}
	manager := NewManager(ManagerOptions{})
	defer manager.Close()
	id, err := manager.Start(context.Background(), plan)
	if err != nil {
		t.Fatal(err)
	}
	report, err := manager.Wait(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	if report.Metrics.OfferedIterations < 20 || report.Metrics.DroppedIterations == 0 || report.Metrics.StartedIterations+report.Metrics.DroppedIterations != report.Metrics.OfferedIterations {
		t.Fatalf("open-model accounting is wrong: %+v", report.Metrics)
	}
	if report.Metrics.MaxActiveVUs != 1 || report.Metrics.MaxInFlightRequests != 1 || report.Metrics.SchedulingDelay.Count != report.Metrics.StartedIterations {
		t.Fatalf("open-model concurrency metrics are wrong: %+v", report.Metrics)
	}

	cancelPlan := basePlan(server.URL)
	cancelPlan.Workload.Stages[0] = Stage{Model: WorkloadConstantVUs, DurationMS: 10_000, VUs: 2}
	id, err = manager.Start(context.Background(), cancelPlan)
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(20 * time.Millisecond)
	if err := manager.Stop(id); err != nil {
		t.Fatal(err)
	}
	if err := manager.Stop(id); err != nil {
		t.Fatalf("Stop is not idempotent: %v", err)
	}
	report, err = manager.Wait(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	if report.Status != StatusCanceled {
		t.Fatalf("status=%s, want canceled", report.Status)
	}
	if _, err := manager.Snapshot("missing"); !errors.Is(err, ErrRunNotFound) {
		t.Fatalf("unknown run error=%v", err)
	}
}

func TestCancellationRunsBoundedTeardownAfterSuccessfulSetup(t *testing.T) {
	scenarioStarted := make(chan struct{}, 1)
	var setupCalls, teardownCalls atomic.Int64
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, request *http.Request) {
		switch request.URL.Path {
		case "/setup":
			setupCalls.Add(1)
			w.WriteHeader(http.StatusNoContent)
		case "/scenario":
			select {
			case scenarioStarted <- struct{}{}:
			default:
			}
			<-request.Context().Done()
		case "/teardown":
			teardownCalls.Add(1)
			w.WriteHeader(http.StatusNoContent)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()
	plan := basePlan(server.URL + "/scenario")
	plan.Setup = []Step{{ID: "setup", Request: Request{Method: http.MethodPost, URL: server.URL + "/setup"}}}
	plan.Teardown = []Step{{ID: "teardown", Request: Request{Method: http.MethodDelete, URL: server.URL + "/teardown"}}}
	plan.Workload.Stages[0] = Stage{Model: WorkloadConstantVUs, DurationMS: 60_000, VUs: 1}
	manager := NewManager(ManagerOptions{})
	defer manager.Close()
	runID, err := manager.Start(context.Background(), plan)
	if err != nil {
		t.Fatal(err)
	}
	select {
	case <-scenarioStarted:
	case <-time.After(2 * time.Second):
		t.Fatal("scenario did not start")
	}
	if err := manager.Stop(runID); err != nil {
		t.Fatal(err)
	}
	report, err := manager.Wait(context.Background(), runID)
	if err != nil {
		t.Fatal(err)
	}
	if report.Status != StatusCanceled || setupCalls.Load() != 1 || teardownCalls.Load() != 1 || report.Metrics.Lifecycle.Teardown.Requests != 1 {
		t.Fatalf("canceled cleanup status=%s setup=%d teardown=%d lifecycle=%+v", report.Status, setupCalls.Load(), teardownCalls.Load(), report.Metrics.Lifecycle)
	}
}

func TestWarmAndColdConnectionModes(t *testing.T) {
	for _, tc := range []struct {
		name             string
		mode             ConnectionMode
		disableKeepAlive bool
		wantConnections  int
	}{{"warm", ConnectionWarm, false, 1}, {"cold", ConnectionCold, false, 4}, {"keep-alive-disabled", ConnectionWarm, true, 4}} {
		t.Run(tc.name, func(t *testing.T) {
			var mu sync.Mutex
			connections := map[string]bool{}
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				mu.Lock()
				connections[r.RemoteAddr] = true
				mu.Unlock()
				w.WriteHeader(http.StatusNoContent)
			}))
			defer server.Close()
			plan := basePlan(server.URL)
			plan.Workload.Stages[0].Iterations = 4
			plan.Transport.ConnectionMode = tc.mode
			plan.Transport.DisableKeepAlives = tc.disableKeepAlive
			manager := NewManager(ManagerOptions{})
			id, err := manager.Start(context.Background(), plan)
			if err != nil {
				t.Fatal(err)
			}
			report, err := manager.Wait(context.Background(), id)
			_ = manager.Close()
			if err != nil || report.Status != StatusCompleted {
				t.Fatalf("run: report=%+v err=%v", report, err)
			}
			mu.Lock()
			got := len(connections)
			mu.Unlock()
			if tc.mode == ConnectionWarm && !tc.disableKeepAlive && got != tc.wantConnections {
				t.Fatalf("warm connections=%d, want 1", got)
			}
			if (tc.mode == ConnectionCold || tc.disableKeepAlive) && got < tc.wantConnections {
				t.Fatalf("cold connections=%d, want at least %d", got, tc.wantConnections)
			}
		})
	}
}

func TestRedirectCompressionAndForcedHTTP1(t *testing.T) {
	var final atomic.Int64
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/redirect":
			http.Redirect(w, r, "/final", http.StatusFound)
		case "/final":
			final.Add(1)
			if r.ProtoMajor != 1 {
				http.Error(w, "not HTTP/1", http.StatusInternalServerError)
				return
			}
			if !strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") {
				http.Error(w, "compression not negotiated", http.StatusInternalServerError)
				return
			}
			w.Header().Set("Content-Encoding", "gzip")
			writer := gzip.NewWriter(w)
			_, _ = writer.Write([]byte("decoded payload"))
			_ = writer.Close()
		}
	}))
	defer server.Close()
	plan := basePlan(server.URL + "/redirect")
	plan.Scenario.Steps[0].Request.InsecureSkipVerify = true
	plan.Scenario.Steps[0].Assertions = []assertions.Assertion{
		{Target: assertions.TargetStatus, Operator: assertions.OperatorEquals, Expected: 200},
		{Target: assertions.TargetBody, Operator: assertions.OperatorEquals, Expected: "decoded payload"},
	}
	plan.Transport = Transport{ConnectionMode: ConnectionWarm, FollowRedirects: true, ForceHTTP1: true}
	m := NewManager(ManagerOptions{})
	id, err := m.Start(context.Background(), plan)
	if err != nil {
		t.Fatal(err)
	}
	r, err := m.Wait(context.Background(), id)
	_ = m.Close()
	if err != nil || r.Metrics.SuccessfulIterations != 1 || final.Load() != 1 ||
		r.Metrics.Requests.Requests != 1 || r.Metrics.Requests.WireRequests != 2 ||
		len(r.Samples) != 1 || r.Samples[0].WireRequests != 2 ||
		r.Metrics.Timings.TTFB.Count != 1 || r.Metrics.Timings.TLS.Count != 1 {
		t.Fatalf("transport options failed: report=%+v err=%v final=%d", r, err, final.Load())
	}

	plan.Transport.FollowRedirects = false
	plan.Scenario.Steps[0].Assertions = []assertions.Assertion{{Target: assertions.TargetStatus, Operator: assertions.OperatorEquals, Expected: 302}}
	m = NewManager(ManagerOptions{})
	id, err = m.Start(context.Background(), plan)
	if err != nil {
		t.Fatal(err)
	}
	r, err = m.Wait(context.Background(), id)
	_ = m.Close()
	if err != nil || r.Metrics.SuccessfulIterations != 1 || final.Load() != 1 || r.Metrics.Requests.WireRequests != 1 {
		t.Fatalf("redirect stop policy failed: report=%+v err=%v final=%d", r, err, final.Load())
	}
}

func TestRedirectTimingUsesLogicalFinalResponseBoundary(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/redirect":
			time.Sleep(35 * time.Millisecond)
			http.Redirect(w, r, "/final", http.StatusFound)
		case "/final":
			time.Sleep(35 * time.Millisecond)
			w.Header().Set("Content-Type", "text/plain")
			w.WriteHeader(http.StatusOK)
			if flusher, ok := w.(http.Flusher); ok {
				flusher.Flush()
			}
			time.Sleep(25 * time.Millisecond)
			_, _ = io.WriteString(w, "final")
		}
	}))
	defer server.Close()
	plan := basePlan(server.URL + "/redirect")
	plan.Transport.FollowRedirects = true
	manager := NewManager(ManagerOptions{})
	defer manager.Close()
	runID, err := manager.Start(context.Background(), plan)
	if err != nil {
		t.Fatal(err)
	}
	report, err := manager.Wait(context.Background(), runID)
	if err != nil {
		t.Fatal(err)
	}
	if len(report.Samples) != 1 {
		t.Fatalf("redirect samples = %d", len(report.Samples))
	}
	sample := report.Samples[0]
	if sample.WireRequests != 2 || sample.Timing.TTFBMS < 55 || sample.Timing.DownloadMS < 15 {
		t.Fatalf("redirect timing does not use final-response boundary: %+v", sample)
	}
	if sample.Timing.TTFBMS+sample.Timing.DownloadMS > sample.DurationMS+10 {
		t.Fatalf("redirect timing exceeds logical duration: timing=%+v duration=%f", sample.Timing, sample.DurationMS)
	}
}

func TestHistogramAndRampingModels(t *testing.T) {
	var h histogram
	for i := 1; i <= 100; i++ {
		h.add(float64(i))
	}
	s := h.snapshot()
	if s.Count != 100 || s.MinMS != 1 || s.MaxMS != 100 || s.MeanMS != 50.5 || s.P50MS < 45 || s.P95MS < 85 {
		t.Fatalf("bad histogram snapshot: %+v", s)
	}

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(200) }))
	defer server.Close()
	for _, stage := range []Stage{
		{Model: WorkloadRampingVUs, DurationMS: 70, StartVUs: 1, TargetVUs: 3},
		{Model: WorkloadRampingArrivalRate, DurationMS: 100, StartRatePerSecond: 10, TargetRatePerSecond: 100, MaxVUs: 4},
	} {
		plan := basePlan(server.URL)
		plan.Workload.Stages[0] = stage
		m := NewManager(ManagerOptions{Limits: Limits{TimeBucketWidthMS: 20}})
		id, err := m.Start(context.Background(), plan)
		if err != nil {
			t.Fatal(err)
		}
		r, err := m.Wait(context.Background(), id)
		_ = m.Close()
		if err != nil || r.Status != StatusCompleted || r.Metrics.OfferedIterations == 0 {
			t.Fatalf("stage %s failed: report=%+v err=%v", stage.Model, r, err)
		}
	}
}

func TestCompactHistogramIsCanonicalAndOrdered(t *testing.T) {
	var histogram histogram
	for index := 1; index <= 10_000; index++ {
		histogram.add(float64(index%1000) / 10)
	}
	stats := histogram.snapshotStride(8)
	if len(stats.Buckets) > histogramBuckets/8 {
		t.Fatalf("compact bucket count = %d", len(stats.Buckets))
	}
	if !(stats.MinMS <= stats.P50MS && stats.P50MS <= stats.P90MS && stats.P90MS <= stats.P95MS && stats.P95MS <= stats.P99MS && stats.P99MS <= stats.MaxMS) {
		t.Fatalf("unordered compact percentiles: %+v", stats)
	}
}

func TestPlanAndRuntimeMemoryBudgets(t *testing.T) {
	quick := basePlan("https://example.test")
	quick.Workload.Stages[0].VUs = 5
	if err := ValidatePlan(quick); err != nil {
		t.Fatalf("default quick plan was rejected: %v", err)
	}
	if quick.Workload.Stages[0].Name != "" {
		t.Fatal("ValidatePlan mutated the caller's stage name")
	}
	parity := basePlan("https://example.test")
	parity.Workload.Stages[0].VUs = 20
	if err := ValidatePlan(parity); !errors.Is(err, ErrInvalidPlan) || !strings.Contains(err.Error(), "estimated peak memory") {
		t.Fatalf("public validation did not apply execution defaults: %v", err)
	}
	manager := NewManager(ManagerOptions{})
	if _, err := manager.Start(context.Background(), parity); !errors.Is(err, ErrInvalidPlan) {
		t.Fatalf("manager/public validation parity error = %v", err)
	}
	_ = manager.Close()

	plan := basePlan("https://example.test")
	plan.Workload.Stages[0].VUs = 100
	plan.Transport.ResponseBodyLimitBytes = 16 << 20
	if err := ValidatePlan(plan); !errors.Is(err, ErrInvalidPlan) || !strings.Contains(err.Error(), "estimated peak memory") {
		t.Fatalf("oversized concurrency memory estimate = %v", err)
	}

	plan = basePlan("https://example.test")
	plan.DataFeeder = &DataFeeder{Rows: []map[string]string{{"payload": strings.Repeat("x", maxVUVariableBytes)}}}
	if err := ValidatePlan(plan); !errors.Is(err, ErrInvalidPlan) || !strings.Contains(err.Error(), "per-VU variable budget") {
		t.Fatalf("oversized feeder row = %v", err)
	}

	variables := map[string]string{"chunk": strings.Repeat("x", 64<<10)}
	headers := make([]HeaderField, 17)
	for index := range headers {
		headers[index] = HeaderField{Name: fmt.Sprintf("X-%d", index), Value: "{{chunk}}"}
	}
	_, err := resolveRequest(Request{Method: http.MethodGet, URL: "https://example.test", Headers: headers}, variables, normalizePlan(plan).Transport)
	if err == nil || !strings.Contains(err.Error(), "resolved request headers exceed") {
		t.Fatalf("expanded aggregate headers error = %v", err)
	}

	engine := &engine{}
	_, err = engine.extractValues(httpexec.Response{Headers: http.Header{"X-Large": {strings.Repeat("x", maxExtractedValueBytes+1)}}}, []Extractor{{Name: "value", Source: ExtractorHeader, Path: "X-Large"}}, nil)
	if err == nil || !strings.Contains(err.Error(), "value exceeds") {
		t.Fatalf("oversized extracted value error = %v", err)
	}
}

func TestJSONPathExtractorUsesBoundedSharedParserAndRejectsTrailingJSON(t *testing.T) {
	plan := basePlan("https://example.test")
	plan.Scenario.Steps[0].Extractors = []Extractor{{Name: "value", Source: ExtractorJSONPath, Path: `$["a.b"]`, Required: true}}
	if err := ValidatePlan(plan); err != nil {
		t.Fatal(err)
	}
	normalized := normalizePlan(plan)
	engine := newEngine("extractor-test", normalized, newCollector(time.Now(), DefaultLimits(), 1), nil)
	values, err := engine.extractValues(httpexec.Response{Body: []byte(`{"a.b":"found"}`)}, normalized.Scenario.Steps[0].Extractors, nil)
	if err != nil || values["value"] != "found" {
		t.Fatalf("quoted-key extraction = %#v, %v", values, err)
	}
	_, err = engine.extractValues(httpexec.Response{Body: []byte(`{"a.b":"found"} {"extra":true}`)}, normalized.Scenario.Steps[0].Extractors, nil)
	if err == nil || !strings.Contains(err.Error(), "found no value") {
		t.Fatalf("trailing JSON was accepted: %v", err)
	}

	for _, path := range []string{"$.", strings.Repeat(".segment", 129), strings.Repeat("x", 4097)} {
		invalidPlan := basePlan("https://example.test")
		invalidPlan.Scenario.Steps[0].Extractors = []Extractor{{Name: "value", Source: ExtractorJSONPath, Path: path}}
		if err := ValidatePlan(invalidPlan); !errors.Is(err, ErrInvalidPlan) {
			t.Fatalf("JSON path %q validation error = %v", path, err)
		}
	}

	invalidHeader := basePlan("https://example.test")
	invalidHeader.Scenario.Steps[0].Extractors = []Extractor{{Name: "value", Source: ExtractorHeader, Path: "Bad Header"}}
	if err := ValidatePlan(invalidHeader); !errors.Is(err, ErrInvalidPlan) {
		t.Fatalf("invalid extractor header error = %v", err)
	}
	invalidCookie := basePlan("https://example.test")
	invalidCookie.Scenario.Steps[0].Extractors = []Extractor{{Name: "value", Source: ExtractorCookie, Path: "bad;cookie"}}
	if err := ValidatePlan(invalidCookie); !errors.Is(err, ErrInvalidPlan) {
		t.Fatalf("invalid extractor cookie error = %v", err)
	}
}

func TestExtractorDistinguishesEmptyDefaultFromMissingDefault(t *testing.T) {
	empty := ""
	plan := normalizePlan(basePlan("https://example.test"))
	engine := newEngine("extractor-default-test", plan, newCollector(time.Now(), DefaultLimits(), 1), nil)
	values, err := engine.extractValues(httpexec.Response{Headers: http.Header{}}, []Extractor{{
		Name: "optional_value", Source: ExtractorHeader, Path: "X-Missing", Default: &empty, Required: true,
	}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if value, ok := values["optional_value"]; !ok || value != "" {
		t.Fatalf("empty default was not applied: %#v", values)
	}
	_, err = engine.extractValues(httpexec.Response{Headers: http.Header{}}, []Extractor{{
		Name: "required_value", Source: ExtractorHeader, Path: "X-Missing", Required: true,
	}}, nil)
	if err == nil || !strings.Contains(err.Error(), "found no value") {
		t.Fatalf("missing required extractor error = %v", err)
	}
}

func TestValidatePlanRequiresCrossRuntimeSafeSeed(t *testing.T) {
	plan := basePlan("https://example.test")
	for _, seed := range []int64{-maxJSONSafeInteger, maxJSONSafeInteger} {
		plan.Seed = seed
		if err := ValidatePlan(plan); err != nil {
			t.Fatalf("safe seed %d was rejected: %v", seed, err)
		}
	}
	for _, seed := range []int64{-maxJSONSafeInteger - 1, maxJSONSafeInteger + 1} {
		plan.Seed = seed
		if err := ValidatePlan(plan); !errors.Is(err, ErrInvalidPlan) {
			t.Fatalf("unsafe seed %d error = %v", seed, err)
		}
	}
}

func TestValidatePlanLimitsTotalLifecycleAndScenarioSteps(t *testing.T) {
	plan := basePlan("https://example.test")
	plan.Setup = make([]Step, 34)
	plan.Scenario.Steps = make([]Step, 33)
	plan.Teardown = make([]Step, 34)
	if err := ValidatePlan(plan); !errors.Is(err, ErrInvalidPlan) || !strings.Contains(err.Error(), "step count exceeds 100") {
		t.Fatalf("cross-array step limit error = %v", err)
	}
}

func TestTagThresholdUsesPrivacyPreservingBreakdownKey(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) }))
	defer server.Close()
	plan := basePlan(server.URL)
	plan.Scenario.Steps[0].Tags = map[string]string{"tenant": "customer@example.test"}
	plan.Thresholds = []Threshold{{Metric: MetricSuccessRate, Operator: ThresholdEQ, Value: 1, Scope: ThresholdScope{TagKey: "tenant", TagValue: "customer@example.test"}}}
	manager := NewManager(ManagerOptions{})
	defer manager.Close()
	runID, err := manager.Start(context.Background(), plan)
	if err != nil {
		t.Fatal(err)
	}
	report, err := manager.Wait(context.Background(), runID)
	if err != nil {
		t.Fatal(err)
	}
	if len(report.Thresholds) != 1 || !report.Thresholds[0].Passed || strings.Contains(report.Thresholds[0].Threshold.Scope.TagValue, "customer@") {
		t.Fatalf("tag threshold privacy/correctness = %+v", report.Thresholds)
	}
}

func TestTagThresholdIsIndependentOfBoundedSampleTags(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) }))
	defer server.Close()
	plan := basePlan(server.URL)
	plan.Scenario.Steps[0].Tags = make(map[string]string, maxSampleTags+1)
	for index := 0; index < maxSampleTags; index++ {
		plan.Scenario.Steps[0].Tags[fmt.Sprintf("a%02d", index)] = "value"
	}
	plan.Scenario.Steps[0].Tags["z_scoped"] = "private-customer"
	plan.Thresholds = []Threshold{{Metric: MetricSuccessRate, Operator: ThresholdEQ, Value: 1, Scope: ThresholdScope{TagKey: "z_scoped", TagValue: "private-customer"}}}
	manager := NewManager(ManagerOptions{})
	defer manager.Close()
	runID, err := manager.Start(context.Background(), plan)
	if err != nil {
		t.Fatal(err)
	}
	report, err := manager.Wait(context.Background(), runID)
	if err != nil {
		t.Fatal(err)
	}
	if len(report.Thresholds) != 1 || !report.Thresholds[0].Passed || report.Thresholds[0].Error != "" {
		t.Fatalf("tag threshold depends on bounded sample tags: %+v", report.Thresholds)
	}
	if len(report.Samples) != 1 || len(report.Samples[0].Tags) != maxSampleTags || !report.Samples[0].DetailsTruncated {
		t.Fatalf("sample tag bound was not preserved: %+v", report.Samples)
	}
}

func TestPerformanceCookieJarRejectsPublicSuffixSupercookie(t *testing.T) {
	plan := normalizePlan(basePlan("https://shop.co.uk"))
	engine := newEngine("cookie-test", plan, newCollector(time.Now(), DefaultLimits(), 1), nil)
	defer engine.close()
	if _, _, err := engine.executor(1); err != nil {
		t.Fatal(err)
	}
	shop, _ := url.Parse("https://shop.co.uk")
	other, _ := url.Parse("https://other.co.uk")
	engine.jars[0].SetCookies(shop, []*http.Cookie{{Name: "sid", Value: "bad", Domain: "co.uk", Path: "/"}})
	if cookies := engine.jars[0].Cookies(other); len(cookies) != 0 {
		t.Fatalf("public-suffix cookie crossed sites: %+v", cookies)
	}
}

func TestPerformanceCookieJarHasCumulativeBudget(t *testing.T) {
	var index atomic.Int64
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		next := index.Add(1)
		http.SetCookie(w, &http.Cookie{Name: fmt.Sprintf("cookie-%d", next), Value: strings.Repeat("v", 256), Path: "/"})
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()
	plan := basePlan(server.URL)
	plan.Workload.Stages[0].Iterations = maxCookiesPerJar + 20
	plan.Transport.CookieJarPerVU = true
	manager := NewManager(ManagerOptions{})
	defer manager.Close()
	runID, err := manager.Start(context.Background(), plan)
	if err != nil {
		t.Fatal(err)
	}
	report, err := manager.Wait(context.Background(), runID)
	if err != nil {
		t.Fatal(err)
	}
	if report.Metrics.FailedIterations == 0 || report.Metrics.ByError["transport"].Requests == 0 {
		t.Fatalf("cookie budget was not surfaced: %+v", report.Metrics)
	}
	jar, err := newBoundedCookieJar()
	if err != nil {
		t.Fatal(err)
	}
	target, _ := url.Parse("https://example.test")
	for cookieIndex := 0; cookieIndex < maxCookiesPerJar+20; cookieIndex++ {
		jar.SetCookies(target, []*http.Cookie{{Name: fmt.Sprintf("cookie-%d", cookieIndex), Value: strings.Repeat("v", 256), Path: "/"}})
	}
	if len(jar.cookies) > maxCookiesPerJar || jar.bytes > maxCookieBytesPerJar || !errors.Is(jar.Error(), errCookieJarBudget) {
		t.Fatalf("bounded cookie jar count=%d bytes=%d error=%v", len(jar.cookies), jar.bytes, jar.Error())
	}
}

func TestPerformanceCookieJarCountsImplicitDefaultPathsSeparately(t *testing.T) {
	jar, err := newBoundedCookieJar()
	if err != nil {
		t.Fatal(err)
	}
	for index := 0; index <= maxCookiesPerJar; index++ {
		target, parseErr := url.Parse(fmt.Sprintf("https://example.test/path-%03d/resource", index))
		if parseErr != nil {
			t.Fatal(parseErr)
		}
		jar.SetCookies(target, []*http.Cookie{{Name: "session", Value: "value"}})
	}
	if !errors.Is(jar.Error(), errCookieJarBudget) {
		t.Fatalf("implicit cookie paths bypassed the cumulative budget: %v", jar.Error())
	}
}

func TestSetupRedirectCookiesKeepTheirOriginWhenSeededPerVU(t *testing.T) {
	var initialOK, finalOK atomic.Bool
	finalServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, request *http.Request) {
		switch request.URL.Path {
		case "/landing":
			http.SetCookie(w, &http.Cookie{Name: "final_session", Value: "final-secret", Path: "/"})
			w.WriteHeader(http.StatusNoContent)
		case "/scenario":
			_, hasFinal := request.Cookie("final_session")
			_, hasInitial := request.Cookie("initial_session")
			finalOK.Store(hasFinal == nil && hasInitial != nil)
			if hasFinal != nil || hasInitial == nil {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			w.WriteHeader(http.StatusNoContent)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer finalServer.Close()

	initialServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, request *http.Request) {
		switch request.URL.Path {
		case "/setup":
			http.SetCookie(w, &http.Cookie{Name: "initial_session", Value: "initial-secret", Path: "/"})
			http.Redirect(w, request, finalServer.URL+"/landing", http.StatusFound)
		case "/scenario":
			_, hasInitial := request.Cookie("initial_session")
			_, hasFinal := request.Cookie("final_session")
			initialOK.Store(hasInitial == nil && hasFinal != nil)
			if hasInitial != nil || hasFinal == nil {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			w.WriteHeader(http.StatusNoContent)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer initialServer.Close()
	initialOrigin := strings.Replace(initialServer.URL, "127.0.0.1", "localhost", 1)

	plan := basePlan(initialOrigin + "/scenario")
	plan.Setup = []Step{{ID: "login", Request: Request{Method: http.MethodGet, URL: initialOrigin + "/setup"}}}
	plan.Scenario.Steps = []Step{
		{ID: "initial-origin", Request: Request{Method: http.MethodGet, URL: initialOrigin + "/scenario"}},
		{ID: "final-origin", Request: Request{Method: http.MethodGet, URL: finalServer.URL + "/scenario"}},
	}
	plan.Transport.CookieJarPerVU = true
	plan.Transport.FollowRedirects = true
	manager := NewManager(ManagerOptions{})
	defer manager.Close()
	runID, err := manager.Start(context.Background(), plan)
	if err != nil {
		t.Fatal(err)
	}
	report, err := manager.Wait(context.Background(), runID)
	if err != nil {
		t.Fatal(err)
	}
	if !initialOK.Load() || !finalOK.Load() || report.Metrics.Requests.Successful != 2 {
		t.Fatalf("redirect cookies crossed origins: initial=%v final=%v metrics=%+v", initialOK.Load(), finalOK.Load(), report.Metrics.Requests)
	}
}

func TestManagerEnforcesGlobalMemoryReservations(t *testing.T) {
	entered := make(chan struct{}, 2)
	release := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		entered <- struct{}{}
		<-release
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()
	plan := basePlan(server.URL)
	plan.Workload.Stages[0].VUs = 5
	plan.Transport.ResponseBodyLimitBytes = 8 << 20
	manager := NewManager(ManagerOptions{})
	defer manager.Close()
	first, err := manager.Start(context.Background(), plan)
	if err != nil {
		t.Fatal(err)
	}
	<-entered
	if _, err = manager.Start(context.Background(), plan); !errors.Is(err, ErrMemoryCapacity) {
		t.Fatalf("second reservation error = %v", err)
	}
	close(release)
	if _, err = manager.Wait(context.Background(), first); err != nil {
		t.Fatal(err)
	}
}

func TestArrivalOfferWindowExcludesResponseDrain(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		time.Sleep(250 * time.Millisecond)
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()
	plan := basePlan(server.URL)
	plan.Workload.Stages[0] = Stage{Model: WorkloadConstantArrivalRate, DurationMS: 100, RatePerSecond: 20, MaxVUs: 3}
	manager := NewManager(ManagerOptions{})
	defer manager.Close()
	runID, err := manager.Start(context.Background(), plan)
	if err != nil {
		t.Fatal(err)
	}
	report, err := manager.Wait(context.Background(), runID)
	if err != nil {
		t.Fatal(err)
	}
	if report.Metrics.OfferDurationMS >= report.Metrics.LoadDurationMS || report.Metrics.OfferedRate <= report.Metrics.AchievedRate {
		t.Fatalf("offer/drain windows are conflated: %+v", report.Metrics)
	}
}

func TestDurationOnlyVUStageHonorsHardIterationLimit(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) }))
	defer server.Close()
	plan := basePlan(server.URL)
	plan.Workload.Stages[0] = Stage{Model: WorkloadConstantVUs, DurationMS: 60_000, VUs: 2}
	manager := NewManager(ManagerOptions{Limits: Limits{MaxIterations: 3}})
	defer manager.Close()
	runID, err := manager.Start(context.Background(), plan)
	if err != nil {
		t.Fatal(err)
	}
	report, err := manager.Wait(context.Background(), runID)
	if err != nil {
		t.Fatal(err)
	}
	if report.Metrics.OfferedIterations != 3 || report.Metrics.CompletedIterations != 3 {
		t.Fatalf("duration-only hard cap metrics = %+v", report.Metrics)
	}
}

func TestIterationLimitAppliesAcrossAllStages(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) }))
	defer server.Close()
	plan := basePlan(server.URL)
	plan.Workload.Stages = []Stage{
		{Name: "first", Model: WorkloadConstantVUs, DurationMS: 60_000, VUs: 2},
		{Name: "second", Model: WorkloadConstantVUs, DurationMS: 60_000, VUs: 2},
	}
	manager := NewManager(ManagerOptions{Limits: Limits{MaxIterations: 3}})
	defer manager.Close()
	runID, err := manager.Start(context.Background(), plan)
	if err != nil {
		t.Fatal(err)
	}
	report, err := manager.Wait(context.Background(), runID)
	if err != nil {
		t.Fatal(err)
	}
	if report.Metrics.OfferedIterations != 3 || report.Metrics.CompletedIterations != 3 {
		t.Fatalf("run-global hard cap metrics = %+v", report.Metrics)
	}

	plan.Workload.Stages = []Stage{
		{Name: "first", Model: WorkloadConstantVUs, VUs: 1, Iterations: 2},
		{Name: "second", Model: WorkloadConstantVUs, VUs: 1, Iterations: 2},
	}
	if _, err := manager.Start(context.Background(), plan); !errors.Is(err, ErrInvalidPlan) || !strings.Contains(err.Error(), "total iterations") {
		t.Fatalf("explicit cross-stage iteration limit error = %v", err)
	}
}

func TestBoundReportDisclosesDeterministicDetailRemoval(t *testing.T) {
	report := Report{Snapshot: Snapshot{Samples: make([]Sample, 200), Metrics: MetricsSnapshot{Requests: MetricGroup{}}}, Plan: basePlan("https://example.test")}
	for index := range report.Samples {
		report.Samples[index] = Sample{Iteration: uint64(index + 1), StepID: strings.Repeat("s", 4096), StageName: strings.Repeat("n", 1024)}
	}
	bounded, size := boundReport(report, 32<<10)
	if size > 32<<10 || !bounded.DetailsTruncated || !bounded.SamplesTruncated || len(bounded.Samples) != 0 {
		t.Fatalf("bounded report size=%d details=%v truncations=%v samples=%d", size, bounded.DetailsTruncated, bounded.TruncatedDetails, len(bounded.Samples))
	}
}

func TestBoundReportHonorsBudgetAcrossFallbackLevels(t *testing.T) {
	report := Report{
		Snapshot: Snapshot{
			Name: strings.Repeat("n", 512), Error: strings.Repeat("e", 1<<20),
			Samples: make([]Sample, 200), Metrics: MetricsSnapshot{Requests: MetricGroup{}},
			Thresholds: make([]ThresholdResult, 256),
		},
		Plan: basePlan("https://example.test/" + strings.Repeat("p", 32<<10)),
	}
	for index := range report.Samples {
		report.Samples[index] = Sample{Iteration: uint64(index + 1), StepID: strings.Repeat("s", 4096), StageName: strings.Repeat("g", 1024)}
	}
	for index := range report.Thresholds {
		report.Thresholds[index] = ThresholdResult{Threshold: Threshold{Name: strings.Repeat("t", 1024), Metric: MetricLatencyP95MS, Operator: ThresholdLTE, Value: 1}, Actual: 2}
	}
	for _, budget := range []int{8 << 10, 32 << 10, 128 << 10} {
		candidate, err := cloneReport(report)
		if err != nil {
			t.Fatal(err)
		}
		bounded, size := boundReport(candidate, budget)
		if size > int64(budget) {
			t.Fatalf("boundReport exceeded %d-byte budget: size=%d truncations=%v", budget, size, bounded.TruncatedDetails)
		}
		if !bounded.DetailsTruncated {
			t.Fatalf("boundReport did not disclose fallback for %d-byte budget", budget)
		}
	}
}

func TestTimeoutFailureAndSafeSampleError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		time.Sleep(60 * time.Millisecond)
		fmt.Fprintln(w, "late")
	}))
	defer server.Close()
	plan := basePlan(server.URL + "/reset/path-secret?token=super-secret&page=1")
	plan.Scenario.Steps[0].Request.TimeoutMS = 5
	m := NewManager(ManagerOptions{})
	defer m.Close()
	id, err := m.Start(context.Background(), plan)
	if err != nil {
		t.Fatal(err)
	}
	r, err := m.Wait(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	if r.Metrics.FailedIterations != 1 || r.Metrics.ByError["timeout"].Requests != 1 || len(r.Samples) != 1 || r.Samples[0].Error != "request timed out" {
		t.Fatalf("timeout not classified safely: %+v", r)
	}
	encoded, _ := json.Marshal(r)
	for _, secret := range []string{"super-secret", "path-secret", "/reset/"} {
		if strings.Contains(string(encoded), secret) {
			t.Fatalf("URL secret %q leaked in report: %s", secret, encoded)
		}
	}
	protected := r.Plan.Scenario.Steps[0].Request.URL
	if strings.Contains(protected, "page=1") || !strings.Contains(protected, "%5BREDACTED%5D") || !strings.Contains(protected, "%5BSHA256:") {
		t.Fatalf("URL path and query values were not protected by default: %s", protected)
	}
	fragmentProtected := protectedURL("https://user:password@example.test/reset/path-secret#fragment-secret", false)
	for _, secret := range []string{"user", "password", "reset", "path-secret", "fragment-secret"} {
		if strings.Contains(fragmentProtected, secret) {
			t.Fatalf("URL component %q leaked from protected URL: %s", secret, fragmentProtected)
		}
	}
}
