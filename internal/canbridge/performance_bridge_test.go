package canbridge

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"validex/internal/assertions"
	"validex/internal/perftest"
)

func TestPerformanceStartInputRejectsUnknownNestedPlanFields(t *testing.T) {
	t.Parallel()
	encoded := `{"plan":{"version":"1","scenario":{"steps":[{"id":"request","request":{"method":"GET","url":"https://example.test"}}]},"workload":{"stages":[{"model":"constant-vus","vus":1,"iterations":1,"iterationz":1}]}}}`
	var input PerformanceStartInput
	err := json.Unmarshal([]byte(encoded), &input)
	if err == nil || !strings.Contains(err.Error(), "unknown field \"iterationz\"") {
		t.Fatalf("unknown performance plan field error = %v", err)
	}
}

func TestPerformanceStartInputRequiresExactUniqueJSONKeys(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		encoded string
		want    string
	}{
		{
			name:    "outer field uses wrong case",
			encoded: `{"Plan":{"version":"1"}}`,
			want:    `unknown field "Plan"`,
		},
		{
			name:    "duplicate outer plan",
			encoded: `{"plan":{"version":"1"},"plan":{"version":"1"}}`,
			want:    `duplicate field "plan"`,
		},
		{
			name:    "plan field uses wrong case",
			encoded: `{"plan":{"Version":"1"}}`,
			want:    `unknown field "Version"`,
		},
		{
			name:    "nested field uses wrong case",
			encoded: `{"plan":{"version":"1","scenario":{"Steps":[]}}}`,
			want:    `unknown field "Steps"`,
		},
		{
			name:    "duplicate plan field",
			encoded: `{"plan":{"version":"1","version":"1"}}`,
			want:    `duplicate field "version"`,
		},
		{
			name:    "duplicate nested field",
			encoded: `{"plan":{"version":"1","scenario":{"steps":[],"steps":[]}}}`,
			want:    `duplicate field "steps"`,
		},
	}
	for _, test := range tests {
		test := test
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			var input PerformanceStartInput
			err := json.Unmarshal([]byte(test.encoded), &input)
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("error = %v, want containing %q", err, test.want)
			}
		})
	}
}

func TestPerformanceStartInputAcceptsDocumentedSchemaMetadata(t *testing.T) {
	t.Parallel()
	encoded := `{"plan":{"$schema":"../../schemas/performance-plan.schema.json","version":"1","scenario":{"steps":[{"id":"request","request":{"method":"GET","url":"https://example.test"}}]},"workload":{"stages":[{"model":"constant-vus","vus":1,"iterations":1}]}}}`
	var input PerformanceStartInput
	if err := json.Unmarshal([]byte(encoded), &input); err != nil {
		t.Fatalf("documented $schema metadata was rejected: %v", err)
	}
	if input.Plan.Version != perftest.CurrentPlanVersion {
		t.Fatalf("decoded version = %q", input.Plan.Version)
	}
}

func bridgePerformancePlan(rawURL string) perftest.Plan {
	return perftest.Plan{
		Version: perftest.CurrentPlanVersion,
		Name:    "bridge performance test",
		Scenario: perftest.Scenario{Steps: []perftest.Step{{
			ID: "health",
			Request: perftest.Request{
				Method: http.MethodGet,
				URL:    rawURL,
			},
			Assertions: []assertions.Assertion{{
				Target:   assertions.TargetStatus,
				Operator: assertions.OperatorEquals,
				Expected: http.StatusNoContent,
			}},
		}}},
		Workload: perftest.Workload{Stages: []perftest.Stage{{
			Model:      perftest.WorkloadConstantVUs,
			VUs:        2,
			Iterations: 4,
		}}},
		Thresholds: []perftest.Threshold{{
			Metric:   perftest.MetricSuccessRate,
			Operator: perftest.ThresholdEQ,
			Value:    1,
		}},
	}
}

func TestPerformanceBridgeRunLifecycle(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(
		responseWriter http.ResponseWriter,
		_ *http.Request,
	) {
		responseWriter.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	bridge := NewBridge()
	Startup(bridge)(ctx)
	defer Shutdown(bridge)(context.Background())

	started := bridge.StartPerformanceRun(PerformanceStartInput{
		Plan: bridgePerformancePlan(server.URL),
	})
	if started.Error != nil || started.RunID == "" || started.Snapshot == nil {
		t.Fatalf("StartPerformanceRun() = %#v", started)
	}

	deadline := time.Now().Add(2 * time.Second)
	for {
		snapshot := bridge.GetPerformanceSnapshot(PerformanceRunInput{RunID: started.RunID})
		if snapshot.Error != nil {
			t.Fatalf("GetPerformanceSnapshot() = %#v", snapshot)
		}
		if snapshot.Snapshot != nil && snapshot.Snapshot.Status == perftest.StatusCompleted {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("performance run did not finish")
		}
		time.Sleep(time.Millisecond)
	}

	reported := bridge.GetPerformanceReport(PerformanceRunInput{
		RunID: started.RunID,
	})
	if reported.Error != nil || reported.Report == nil {
		t.Fatalf("GetPerformanceReport() = %#v", reported)
	}
	if reported.Report.Status != perftest.StatusCompleted ||
		reported.Report.Metrics.CompletedIterations != 4 ||
		len(reported.Report.Thresholds) != 1 ||
		!reported.Report.Thresholds[0].Passed {
		t.Fatalf("unexpected report: %#v", reported.Report)
	}

	snapshot := bridge.GetPerformanceSnapshot(PerformanceRunInput{
		RunID: started.RunID,
	})
	if snapshot.Error != nil || snapshot.Snapshot == nil ||
		snapshot.Snapshot.Status != perftest.StatusCompleted {
		t.Fatalf("GetPerformanceSnapshot() = %#v", snapshot)
	}
	if stopped := bridge.StopPerformanceRun(PerformanceRunInput{
		RunID: started.RunID,
	}); stopped.Error != nil || !stopped.Stopped {
		t.Fatalf("StopPerformanceRun() = %#v", stopped)
	}
}

func TestPerformanceBridgeRejectsEarlyReportWithoutBlockingSnapshots(t *testing.T) {
	t.Parallel()

	requestStarted := make(chan struct{})
	releaseRequest := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(responseWriter http.ResponseWriter, _ *http.Request) {
		close(requestStarted)
		<-releaseRequest
		responseWriter.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()
	defer close(releaseRequest)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	bridge := NewBridge()
	Startup(bridge)(ctx)
	defer Shutdown(bridge)(context.Background())

	plan := bridgePerformancePlan(server.URL)
	plan.Workload.Stages[0].VUs = 1
	plan.Workload.Stages[0].Iterations = 1
	started := bridge.StartPerformanceRun(PerformanceStartInput{Plan: plan})
	if started.Error != nil || started.RunID == "" {
		t.Fatalf("StartPerformanceRun() = %#v", started)
	}
	select {
	case <-requestStarted:
	case <-time.After(2 * time.Second):
		t.Fatal("performance request did not start")
	}

	began := time.Now()
	early := bridge.GetPerformanceReport(PerformanceRunInput{RunID: started.RunID})
	if early.Report != nil || early.Error == nil || early.Error.Code != UserErrorOperationUnavailable {
		t.Fatalf("early GetPerformanceReport() = %#v", early)
	}
	if time.Since(began) > 200*time.Millisecond {
		t.Fatalf("early report blocked for %s", time.Since(began))
	}
	snapshot := bridge.GetPerformanceSnapshot(PerformanceRunInput{RunID: started.RunID})
	if snapshot.Error != nil || snapshot.Snapshot == nil || snapshot.Snapshot.Status != perftest.StatusRunning {
		t.Fatalf("snapshot after early report = %#v", snapshot)
	}
}

func TestPerformanceBridgeReturnsSafePlanAndRunErrors(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	bridge := NewBridge()
	Startup(bridge)(ctx)
	defer Shutdown(bridge)(context.Background())

	invalid := bridge.StartPerformanceRun(PerformanceStartInput{
		Plan: perftest.Plan{Version: perftest.CurrentPlanVersion},
	})
	if invalid.Error == nil || invalid.Error.Code != UserErrorInvalidInput ||
		invalid.Error.Technical == "" {
		t.Fatalf("invalid plan result = %#v", invalid)
	}

	missing := bridge.GetPerformanceSnapshot(PerformanceRunInput{
		RunID: "missing",
	})
	if missing.Error == nil ||
		missing.Error.Code != UserErrorOperationUnavailable {
		t.Fatalf("missing run result = %#v", missing)
	}
}
