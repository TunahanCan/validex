package cli

import (
	"context"
	"net/url"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"validex/internal/perftest"
)

func TestPerformanceReportExampleMatchesEngineSemanticsAndRedaction(t *testing.T) {
	t.Parallel()
	path := filepath.Join("..", "..", "examples", "performance-report.sample.json")
	report, err := loadPerformanceBaseline(context.Background(), path, strings.NewReader(""))
	if err != nil {
		t.Fatalf("load example as a baseline: %v", err)
	}
	if err := perftest.ValidatePlan(report.Plan); err != nil {
		t.Fatalf("validate embedded plan: %v", err)
	}

	metrics := report.Metrics
	if metrics.DroppedIterations > 0 && !hasArrivalStage(report.Plan) {
		t.Fatal("example reports dropped iterations without an arrival-rate stage")
	}
	if metrics.Lifecycle.Setup.Requests != uint64(len(report.Plan.Setup)) ||
		metrics.Lifecycle.Teardown.Requests != uint64(len(report.Plan.Teardown)) {
		t.Fatalf(
			"lifecycle metrics do not match the embedded plan: setup=%d/%d teardown=%d/%d",
			metrics.Lifecycle.Setup.Requests,
			len(report.Plan.Setup),
			metrics.Lifecycle.Teardown.Requests,
			len(report.Plan.Teardown),
		)
	}
	if len(report.Plan.Setup)+len(report.Plan.Teardown) > 0 && report.DurationMS <= metrics.LoadDurationMS {
		t.Fatalf("lifecycle time is absent from report duration: duration=%d load=%d", report.DurationMS, metrics.LoadDurationMS)
	}

	wantRequests := metrics.CompletedIterations * uint64(len(report.Plan.Scenario.Steps))
	if metrics.Requests.Requests != wantRequests {
		t.Fatalf("logical requests=%d, want %d from completed iterations and steps", metrics.Requests.Requests, wantRequests)
	}
	assertionsPerIteration := 0
	for _, step := range report.Plan.Scenario.Steps {
		assertionsPerIteration += len(step.Assertions)
	}
	wantChecks := metrics.CompletedIterations * uint64(assertionsPerIteration)
	if metrics.Requests.Checks != wantChecks {
		t.Fatalf("checks=%d, want %d from the embedded assertions", metrics.Requests.Checks, wantChecks)
	}
	for name, timing := range map[string]perftest.LatencyStats{
		"dns": metrics.Timings.DNS, "connect": metrics.Timings.Connect,
		"tls": metrics.Timings.TLS, "write": metrics.Timings.Write,
		"ttfb": metrics.Timings.TTFB, "download": metrics.Timings.Download,
	} {
		if timing.Count > metrics.Requests.Requests {
			t.Fatalf("%s timing count=%d exceeds logical requests=%d", name, timing.Count, metrics.Requests.Requests)
		}
	}

	assertZeroBodyBytes(t, "scenario", report.Plan.Scenario.Steps, metrics.Requests.BytesSent)
	assertZeroBodyBytes(t, "setup", report.Plan.Setup, metrics.Lifecycle.Setup.BytesSent)
	assertZeroBodyBytes(t, "teardown", report.Plan.Teardown, metrics.Lifecycle.Teardown.BytesSent)
	assertExampleRedaction(t, report)
}

func hasArrivalStage(plan perftest.Plan) bool {
	for _, stage := range plan.Workload.Stages {
		if stage.Model == perftest.WorkloadConstantArrivalRate ||
			stage.Model == perftest.WorkloadRampingArrivalRate {
			return true
		}
	}
	return false
}

func assertZeroBodyBytes(t *testing.T, group string, steps []perftest.Step, bytesSent uint64) {
	t.Helper()
	for _, step := range steps {
		if step.Request.Body != "" {
			return
		}
	}
	if bytesSent != 0 {
		t.Fatalf("%s bytesSent=%d although its embedded requests have no body", group, bytesSent)
	}
}

func assertExampleRedaction(t *testing.T, report perftest.Report) {
	t.Helper()
	for key, value := range report.Plan.Variables {
		if value != "[REDACTED]" {
			t.Fatalf("plan variable %q is not redacted: %q", key, value)
		}
	}
	for _, step := range report.Plan.Scenario.Steps {
		decodedURL, err := url.PathUnescape(step.Request.URL)
		if err != nil || !strings.Contains(decodedURL, "[SHA256:") {
			t.Fatalf("reported request URL path is not hashed: %q (%v)", step.Request.URL, err)
		}
		for _, header := range step.Request.Headers {
			if header.Value != "[REDACTED]" {
				t.Fatalf("reported header %q is not redacted: %q", header.Name, header.Value)
			}
		}
		for key, value := range step.Tags {
			if value != "[REDACTED]" {
				t.Fatalf("reported plan tag %q is not redacted: %q", key, value)
			}
		}
	}

	hashMarker := regexp.MustCompile(`^\[SHA256:[0-9a-f]{64}\]$`)
	steps := make(map[string]perftest.Step, len(report.Plan.Scenario.Steps))
	for _, step := range report.Plan.Scenario.Steps {
		steps[step.ID] = step
	}
	for _, sample := range report.Samples {
		step, exists := steps[sample.StepID]
		if !exists {
			t.Fatalf("sample refers to unknown step %q", sample.StepID)
		}
		if len(sample.Assertions) != len(step.Assertions) {
			t.Fatalf("sample assertions=%d, embedded step assertions=%d", len(sample.Assertions), len(step.Assertions))
		}
		for key, value := range sample.Tags {
			if !hashMarker.MatchString(value) {
				t.Fatalf("sample tag %q is not privacy-preserving: %q", key, value)
			}
		}
	}
}
