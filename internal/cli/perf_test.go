package cli

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"validex/internal/perftest"
)

const minimalPerformancePlanJSON = `{
  "version": "1",
  "scenario": {
    "steps": [{
      "id": "health",
      "request": {"method": "GET", "url": "https://example.test/health"}
    }]
  },
  "workload": {
    "stages": [{"model": "constant-vus", "iterations": 1, "vus": 1}]
  }
}`

type stubPerformanceCommandAdapter struct {
	validated []perftest.Plan
	runPlans  []perftest.Plan
	validate  error
	report    perftest.Report
	run       error
}

func (adapter *stubPerformanceCommandAdapter) Validate(plan perftest.Plan) error {
	adapter.validated = append(adapter.validated, plan)
	return adapter.validate
}

func (adapter *stubPerformanceCommandAdapter) Run(
	_ context.Context,
	plan perftest.Plan,
) (perftest.Report, error) {
	adapter.runPlans = append(adapter.runPlans, plan)
	return adapter.report, adapter.run
}

func invokePerformance(
	t *testing.T,
	args []string,
	stdin string,
	adapter performanceCommandAdapter,
) invocation {
	t.Helper()
	var stdout bytes.Buffer
	var stderr bytes.Buffer
	code := executePerfWithAdapter(
		context.Background(),
		args,
		strings.NewReader(stdin),
		&stdout,
		&stderr,
		adapter,
	)
	return invocation{code: code, stdout: stdout.String(), stderr: stderr.String()}
}

func validPerformanceBaselineFixture(
	plan perftest.Plan,
	fingerprint string,
) perftest.Report {
	started := time.Date(2026, time.January, 2, 3, 4, 5, 0, time.UTC)
	finished := started.Add(time.Second)
	one := perftest.LatencyStats{Count: 1}
	report := perftest.Report{
		Snapshot: perftest.Snapshot{
			RunID:       "baseline-run",
			Status:      perftest.StatusCompleted,
			Fingerprint: fingerprint,
			StartedAt:   started,
			FinishedAt:  &finished,
			ElapsedMS:   1000,
			Metrics: perftest.MetricsSnapshot{
				OfferedIterations:    1,
				StartedIterations:    1,
				CompletedIterations:  1,
				SuccessfulIterations: 1,
				LoadDurationMS:       1000,
				OfferDurationMS:      1000,
				OfferedRate:          1,
				AchievedRate:         1,
				RequestRate:          1,
				SchedulingDelay:      one,
				Requests: perftest.MetricGroup{
					Requests:     1,
					WireRequests: 1,
					Successful:   1,
					Latency: perftest.LatencySet{
						All:     one,
						Success: one,
					},
				},
			},
			Generator: perftest.GeneratorTelemetry{Scope: "process"},
		},
		Plan:       plan,
		DurationMS: 1000,
	}
	if plan.Shard != nil {
		report.ExecutionFingerprint = plan.Shard.ExecutionFingerprint
	}
	return report
}

func performanceLatencyFixture(count uint64, value float64) perftest.LatencyStats {
	if count == 0 {
		return perftest.LatencyStats{}
	}
	return perftest.LatencyStats{
		Count:  count,
		MinMS:  value,
		MaxMS:  value,
		MeanMS: value,
		P50MS:  value,
		P90MS:  value,
		P95MS:  value,
		P99MS:  value,
	}
}

func TestPerformanceValidateAcceptsStrictJSONAndYAML(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		plan string
	}{
		{
			name: "JSON",
			plan: strings.Replace(
				minimalPerformancePlanJSON,
				`"version": "1"`,
				`"$schema": "../schemas/performance-plan.schema.json", "version": "1"`,
				1,
			),
		},
		{
			name: "YAML",
			plan: `version: "1"
scenario:
  steps:
    - id: health
      request:
        method: GET
        url: https://example.test/health
workload:
  stages:
    - model: constant-vus
      iterations: 1
      vus: 1
`,
		},
	}
	for _, test := range tests {
		test := test
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			adapter := &stubPerformanceCommandAdapter{}
			got := invokePerformance(
				t,
				[]string{"validate", "--file", "-", "--json"},
				test.plan,
				adapter,
			)
			if got.code != exitSuccess || got.stderr != "" {
				t.Fatalf("code = %d\nstdout:\n%s\nstderr:\n%s", got.code, got.stdout, got.stderr)
			}
			var output performanceValidationResult
			if err := json.Unmarshal([]byte(got.stdout), &output); err != nil {
				t.Fatalf("output JSON: %v", err)
			}
			if !output.Valid || len(output.Fingerprint) != 64 || len(adapter.validated) != 1 {
				t.Fatalf("output = %#v, validated = %d", output, len(adapter.validated))
			}
		})
	}
}

func TestPerformancePlanExamplesStayEquivalentAndValid(t *testing.T) {
	t.Parallel()
	paths := []string{
		filepath.Join("..", "..", "examples", "performance-plan.sample.json"),
		filepath.Join("..", "..", "examples", "performance-plan.sample.yaml"),
	}
	fingerprints := make([]string, 0, len(paths))
	for _, path := range paths {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		plan, err := decodePerformancePlan(data)
		if err != nil {
			t.Fatalf("%s: %v", path, err)
		}
		if err := perftest.ValidatePlan(plan); err != nil {
			t.Fatalf("%s: %v", path, err)
		}
		fingerprint, err := perftest.Fingerprint(plan)
		if err != nil {
			t.Fatalf("%s: %v", path, err)
		}
		fingerprints = append(fingerprints, fingerprint)
	}
	if fingerprints[0] != fingerprints[1] {
		t.Fatalf("example fingerprints differ: %q != %q", fingerprints[0], fingerprints[1])
	}
}

func TestPerformancePlanDecoderRejectsUnknownFieldsAndDocuments(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		plan string
		want string
	}{
		{
			name: "unknown field",
			plan: strings.Replace(
				minimalPerformancePlanJSON,
				`"version": "1"`,
				`"version": "1", "surprise": true`,
				1,
			),
			want: "unknown field",
		},
		{
			name: "top-level field uses wrong case",
			plan: strings.Replace(
				minimalPerformancePlanJSON,
				`"version": "1"`,
				`"Version": "1"`,
				1,
			),
			want: `unknown field "Version"`,
		},
		{
			name: "nested field uses wrong case",
			plan: strings.Replace(
				minimalPerformancePlanJSON,
				`"iterations": 1`,
				`"Iterations": 1`,
				1,
			),
			want: `unknown field "Iterations"`,
		},
		{
			name: "duplicate top-level field",
			plan: strings.Replace(
				minimalPerformancePlanJSON,
				`"version": "1"`,
				`"version": "1", "version": "1"`,
				1,
			),
			want: `duplicate field "version"`,
		},
		{
			name: "duplicate nested field",
			plan: strings.Replace(
				minimalPerformancePlanJSON,
				`"iterations": 1`,
				`"iterations": 1, "iterations": 2`,
				1,
			),
			want: `duplicate field "iterations"`,
		},
		{
			name: "multiple YAML documents",
			plan: minimalPerformancePlanJSON + "\n---\nversion: \"1\"\n",
			want: "multiple documents",
		},
		{
			name: "non-string schema",
			plan: strings.Replace(
				minimalPerformancePlanJSON,
				`"version": "1"`,
				`"$schema": 1, "version": "1"`,
				1,
			),
			want: "$schema must be a string",
		},
	}
	for _, test := range tests {
		test := test
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			_, err := decodePerformancePlan([]byte(test.plan))
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("error = %v, want containing %q", err, test.want)
			}
		})
	}
}

func TestPerformanceRunFormatsAndThresholdExitCode(t *testing.T) {
	t.Parallel()
	baseReport := perftest.Report{
		Snapshot: perftest.Snapshot{
			RunID:  "run-1",
			Status: perftest.StatusCompleted,
			Name:   "smoke",
			Metrics: perftest.MetricsSnapshot{
				CompletedIterations: 2,
				AchievedRate:        10,
				Requests: perftest.MetricGroup{
					Requests: 2,
					Latency: perftest.LatencySet{All: perftest.LatencyStats{
						P50MS: 10,
						P95MS: 20,
						P99MS: 25,
						MaxMS: 30,
					}},
				},
			},
			Thresholds: []perftest.ThresholdResult{{
				Threshold: perftest.Threshold{
					Name:     "p95 budget",
					Metric:   perftest.MetricLatencyP95MS,
					Operator: perftest.ThresholdLT,
					Value:    50,
				},
				Actual: 20,
				Passed: true,
			}},
		},
		DurationMS: 200,
	}

	tests := []struct {
		name       string
		format     string
		mutate     func(*perftest.Report)
		wantCode   int
		wantOutput string
	}{
		{name: "text", format: "text", wantCode: exitSuccess, wantOutput: "PASS  latency_p95_ms"},
		{name: "JSON", format: "json", wantCode: exitSuccess, wantOutput: `"runId": "run-1"`},
		{name: "JUnit", format: "junit", wantCode: exitSuccess, wantOutput: `<testsuite name="smoke"`},
		{name: "HTML", format: "html", wantCode: exitSuccess, wantOutput: "<!doctype html>"},
		{name: "NDJSON", format: "ndjson", wantCode: exitSuccess, wantOutput: `"type":"run"`},
		{name: "CSV", format: "csv", wantCode: exitSuccess, wantOutput: "record_type,name,current"},
		{
			name:   "failed threshold",
			format: "junit",
			mutate: func(report *perftest.Report) {
				report.Thresholds[0].Passed = false
			},
			wantCode:   exitFailure,
			wantOutput: `<failure message="threshold 1 failed`,
		},
	}
	for _, test := range tests {
		test := test
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			report := baseReport
			report.Thresholds = append([]perftest.ThresholdResult(nil), baseReport.Thresholds...)
			if test.mutate != nil {
				test.mutate(&report)
			}
			adapter := &stubPerformanceCommandAdapter{report: report}
			got := invokePerformance(
				t,
				[]string{"run", "--file", "-", "--format", test.format},
				minimalPerformancePlanJSON,
				adapter,
			)
			if got.code != test.wantCode || !strings.Contains(got.stdout, test.wantOutput) {
				t.Fatalf(
					"code = %d, want %d\nstdout:\n%s\nstderr:\n%s",
					got.code,
					test.wantCode,
					got.stdout,
					got.stderr,
				)
			}
			if len(adapter.validated) != 1 || len(adapter.runPlans) != 1 {
				t.Fatalf("validated = %d, runs = %d", len(adapter.validated), len(adapter.runPlans))
			}
		})
	}
}

func TestPerformanceRunDryRunSeedQuietAndNoColor(t *testing.T) {
	t.Parallel()
	adapter := &stubPerformanceCommandAdapter{}
	got := invokePerformance(
		t,
		[]string{
			"run",
			"--file", "-",
			"--dry-run",
			"--seed", "9876",
			"--format", "json",
			"--no-color",
		},
		minimalPerformancePlanJSON,
		adapter,
	)
	if got.code != exitSuccess || got.stderr != "" ||
		!strings.Contains(got.stdout, `"valid": true`) {
		t.Fatalf("code = %d\nstdout:\n%s\nstderr:\n%s", got.code, got.stdout, got.stderr)
	}
	if len(adapter.validated) != 1 || adapter.validated[0].Seed != 9876 || len(adapter.runPlans) != 0 {
		t.Fatalf("validated = %#v, runs = %d", adapter.validated, len(adapter.runPlans))
	}

	quietAdapter := &stubPerformanceCommandAdapter{}
	quiet := invokePerformance(
		t,
		[]string{"run", "--file", "-", "--dry-run", "--quiet"},
		minimalPerformancePlanJSON,
		quietAdapter,
	)
	if quiet.code != exitSuccess || quiet.stdout != "" || quiet.stderr != "" ||
		len(quietAdapter.runPlans) != 0 {
		t.Fatalf("quiet invocation = %#v, runs = %d", quiet, len(quietAdapter.runPlans))
	}
}

func TestPerformanceRunWritesAtomicPrivateOutput(t *testing.T) {
	t.Parallel()
	directory := t.TempDir()
	outputPath := filepath.Join(directory, "report.json")
	if err := os.WriteFile(outputPath, []byte("old report"), 0o644); err != nil {
		t.Fatal(err)
	}
	adapter := &stubPerformanceCommandAdapter{report: perftest.Report{
		Snapshot: perftest.Snapshot{
			RunID:  "atomic-run",
			Status: perftest.StatusCompleted,
		},
	}}
	got := invokePerformance(
		t,
		[]string{"run", "--file", "-", "--format", "json", "--output", outputPath},
		minimalPerformancePlanJSON,
		adapter,
	)
	if got.code != exitSuccess || got.stdout != "" || got.stderr != "" {
		t.Fatalf("code = %d\nstdout:\n%s\nstderr:\n%s", got.code, got.stdout, got.stderr)
	}
	data, err := os.ReadFile(outputPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), `"runId": "atomic-run"`) {
		t.Fatalf("output = %s", data)
	}
	if runtime.GOOS != "windows" {
		information, err := os.Stat(outputPath)
		if err != nil {
			t.Fatal(err)
		}
		if information.Mode().Perm() != 0o600 {
			t.Fatalf("output mode = %o, want 600", information.Mode().Perm())
		}
	}
	matches, err := filepath.Glob(filepath.Join(directory, ".validex-performance-*.tmp"))
	if err != nil || len(matches) != 0 {
		t.Fatalf("temporary files = %v, error = %v", matches, err)
	}
}

func TestPerformanceAtomicOutputPreservesOldFileOnRenderFailure(t *testing.T) {
	t.Parallel()
	directory := t.TempDir()
	outputPath := filepath.Join(directory, "report.txt")
	if err := os.WriteFile(outputPath, []byte("stable"), 0o600); err != nil {
		t.Fatal(err)
	}
	err := writePerformanceOutputAtomically(
		context.Background(),
		outputPath,
		func(writer io.Writer) error {
			_, _ = io.WriteString(writer, "partial replacement")
			return errors.New("render stopped")
		},
	)
	if err == nil || !strings.Contains(err.Error(), "render stopped") {
		t.Fatalf("error = %v", err)
	}
	data, readErr := os.ReadFile(outputPath)
	if readErr != nil || string(data) != "stable" {
		t.Fatalf("data = %q, error = %v", data, readErr)
	}
	matches, globErr := filepath.Glob(filepath.Join(directory, ".validex-performance-*.tmp"))
	if globErr != nil || len(matches) != 0 {
		t.Fatalf("temporary files = %v, error = %v", matches, globErr)
	}
}

func TestPerformanceAtomicOutputRejectsSymlink(t *testing.T) {
	t.Parallel()
	directory := t.TempDir()
	target := filepath.Join(directory, "target.txt")
	link := filepath.Join(directory, "report.txt")
	if err := os.WriteFile(target, []byte("stable"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	err := writePerformanceOutputAtomically(
		context.Background(),
		link,
		func(writer io.Writer) error {
			_, writeErr := io.WriteString(writer, "replacement")
			return writeErr
		},
	)
	if err == nil || !strings.Contains(err.Error(), "not a regular file") {
		t.Fatalf("error = %v", err)
	}
	data, readErr := os.ReadFile(target)
	if readErr != nil || string(data) != "stable" {
		t.Fatalf("target = %q, error = %v", data, readErr)
	}
}

func TestPerformanceBaselineCompatibilityAndDeltas(t *testing.T) {
	t.Parallel()
	plan, err := decodePerformancePlan([]byte(minimalPerformancePlanJSON))
	if err != nil {
		t.Fatal(err)
	}
	fingerprint, err := perftest.Fingerprint(plan)
	if err != nil {
		t.Fatal(err)
	}
	baseline := validPerformanceBaselineFixture(plan, fingerprint)
	baseline.Metrics.AchievedRate = 10
	baseline.Metrics.Requests = perftest.MetricGroup{
		Requests:     10,
		WireRequests: 10,
		Successful:   9,
		Failed:       1,
		Latency: perftest.LatencySet{
			All:     performanceLatencyFixture(10, 100),
			Success: performanceLatencyFixture(9, 100),
			Failure: performanceLatencyFixture(1, 100),
		},
	}
	baselineData, err := json.Marshal(baseline)
	if err != nil {
		t.Fatal(err)
	}
	baselinePath := writeTestFile(t, "baseline.json", string(baselineData))
	current := perftest.Report{Snapshot: perftest.Snapshot{
		RunID:       "current-run",
		Status:      perftest.StatusCompleted,
		Fingerprint: fingerprint,
		Metrics: perftest.MetricsSnapshot{
			AchievedRate: 12,
			Requests: perftest.MetricGroup{
				Requests: 20,
				Failed:   1,
				Latency:  perftest.LatencySet{All: perftest.LatencyStats{P95MS: 80}},
			},
		},
	}}
	adapter := &stubPerformanceCommandAdapter{report: current}
	got := invokePerformance(
		t,
		[]string{"run", "--file", "-", "--baseline", baselinePath, "--format", "json"},
		minimalPerformancePlanJSON,
		adapter,
	)
	if got.code != exitSuccess || got.stderr != "" {
		t.Fatalf("code = %d\nstdout:\n%s\nstderr:\n%s", got.code, got.stdout, got.stderr)
	}
	var output performanceJSONReport
	if err := json.Unmarshal([]byte(got.stdout), &output); err != nil {
		t.Fatal(err)
	}
	if output.Baseline == nil ||
		output.Baseline.LatencyP95MS.Absolute != -20 ||
		output.Baseline.AchievedRate.Absolute != 2 ||
		output.Baseline.ErrorRate.Absolute != -0.05 {
		t.Fatalf("comparison = %#v", output.Baseline)
	}

	baseline.Fingerprint = strings.Repeat("f", 64)
	if baseline.Fingerprint == fingerprint {
		baseline.Fingerprint = strings.Repeat("e", 64)
	}
	baselineData, _ = json.Marshal(baseline)
	incompatiblePath := writeTestFile(t, "incompatible.json", string(baselineData))
	incompatibleAdapter := &stubPerformanceCommandAdapter{report: current}
	incompatible := invokePerformance(
		t,
		[]string{"run", "--file", "-", "--baseline", incompatiblePath},
		minimalPerformancePlanJSON,
		incompatibleAdapter,
	)
	if incompatible.code != exitFailure ||
		!strings.Contains(incompatible.stderr, "incompatible") ||
		len(incompatibleAdapter.runPlans) != 0 {
		t.Fatalf("invocation = %#v, runs = %d", incompatible, len(incompatibleAdapter.runPlans))
	}

	textAdapter := &stubPerformanceCommandAdapter{report: current}
	textReport := invokePerformance(
		t,
		[]string{"run", "--file", "-", "--baseline", baselinePath, "--format", "text"},
		minimalPerformancePlanJSON,
		textAdapter,
	)
	if textReport.code != exitSuccess ||
		!strings.Contains(textReport.stdout, "achieved rate +2.00/s") ||
		strings.Contains(textReport.stdout, "throughput") {
		t.Fatalf("text baseline output = %#v", textReport)
	}
}

func TestPerformanceBaselineLoaderIsStrictAndValidatesInvariants(t *testing.T) {
	t.Parallel()
	plan, err := decodePerformancePlan([]byte(minimalPerformancePlanJSON))
	if err != nil {
		t.Fatal(err)
	}
	fingerprint, err := perftest.Fingerprint(plan)
	if err != nil {
		t.Fatal(err)
	}
	report := validPerformanceBaselineFixture(plan, fingerprint)
	validDocument, err := json.Marshal(performanceJSONReport{
		Report: report,
		Schema: "../schemas/performance-report.schema.json",
		Baseline: &performanceBaselineComparison{
			Fingerprint:  fingerprint,
			LatencyP95MS: performanceMetricDelta{},
			AchievedRate: performanceMetricDelta{},
			ErrorRate:    performanceMetricDelta{},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	loaded, err := loadPerformanceBaseline(
		context.Background(),
		"-",
		strings.NewReader(string(validDocument)),
	)
	if err != nil || loaded.RunID != report.RunID {
		t.Fatalf("valid additive baseline document: report=%#v error=%v", loaded, err)
	}

	mutate := func(change func(map[string]any)) string {
		t.Helper()
		var document map[string]any
		if err := json.Unmarshal(validDocument, &document); err != nil {
			t.Fatal(err)
		}
		change(document)
		encoded, err := json.Marshal(document)
		if err != nil {
			t.Fatal(err)
		}
		return string(encoded)
	}
	tests := []struct {
		name string
		data string
		want string
	}{
		{
			name: "minimal report",
			data: `{"status":"completed"}`,
			want: "is required",
		},
		{
			name: "unknown nested field",
			data: mutate(func(document map[string]any) {
				document["metrics"].(map[string]any)["surprise"] = true
			}),
			want: "unknown field",
		},
		{
			name: "missing primary metric",
			data: mutate(func(document map[string]any) {
				metrics := document["metrics"].(map[string]any)
				requests := metrics["requests"].(map[string]any)
				latency := requests["latency"].(map[string]any)
				delete(latency["all"].(map[string]any), "p95Ms")
			}),
			want: "p95Ms is required",
		},
		{
			name: "negative rate",
			data: mutate(func(document map[string]any) {
				document["metrics"].(map[string]any)["achievedRate"] = -1
			}),
			want: "finite and non-negative",
		},
		{
			name: "inconsistent counters",
			data: mutate(func(document map[string]any) {
				requests := document["metrics"].(map[string]any)["requests"].(map[string]any)
				requests["failed"] = 1
			}),
			want: "counters are inconsistent",
		},
		{
			name: "non-finite rate",
			data: strings.Replace(
				string(validDocument),
				`"achievedRate":1`,
				`"achievedRate":1e10000`,
				1,
			),
			want: "cannot unmarshal number",
		},
	}
	for _, test := range tests {
		test := test
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			_, err := loadPerformanceBaseline(
				context.Background(),
				"-",
				strings.NewReader(test.data),
			)
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("error = %v, want containing %q", err, test.want)
			}
		})
	}
}

func TestPerformanceBaselineRequiresMatchingShardExecutionFingerprint(t *testing.T) {
	t.Parallel()
	base, err := decodePerformancePlan([]byte(minimalPerformancePlanJSON))
	if err != nil {
		t.Fatal(err)
	}
	shards, err := perftest.ShardPlans(base, 1, "baseline-test")
	if err != nil {
		t.Fatal(err)
	}
	planData, err := json.Marshal(shards[0])
	if err != nil {
		t.Fatal(err)
	}

	for _, test := range []struct {
		name                 string
		executionFingerprint string
	}{
		{name: "missing"},
		{name: "different worker", executionFingerprint: strings.Repeat("f", 64)},
	} {
		test := test
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			baseline := validPerformanceBaselineFixture(
				shards[0],
				shards[0].Shard.SourceFingerprint,
			)
			baseline.ExecutionFingerprint = test.executionFingerprint
			baselineData, err := json.Marshal(baseline)
			if err != nil {
				t.Fatal(err)
			}
			baselinePath := writeTestFile(t, "baseline.json", string(baselineData))
			adapter := &stubPerformanceCommandAdapter{}
			got := invokePerformance(
				t,
				[]string{"run", "--file", "-", "--baseline", baselinePath},
				string(planData),
				adapter,
			)
			if got.code != exitFailure ||
				!strings.Contains(got.stderr, "execution fingerprint") ||
				len(adapter.runPlans) != 0 {
				t.Fatalf("invocation = %#v, runs = %d", got, len(adapter.runPlans))
			}
		})
	}
}

func TestPerformanceReportFormatsAreMachineReadableAndEscapeHTML(t *testing.T) {
	t.Parallel()
	report := perftest.Report{Snapshot: perftest.Snapshot{
		RunID:  "format-run",
		Name:   `<script>alert("x")</script>`,
		Status: perftest.StatusCompleted,
		Samples: []perftest.Sample{{
			Iteration: 1,
			StepID:    "health",
			Success:   true,
		}},
	}}

	var ndjson bytes.Buffer
	if err := writePerformanceNDJSON(&ndjson, report, nil); err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(ndjson.String()), "\n")
	if len(lines) != 3 {
		t.Fatalf("NDJSON lines = %d, want 3: %s", len(lines), ndjson.String())
	}
	for _, line := range lines {
		var record map[string]any
		if err := json.Unmarshal([]byte(line), &record); err != nil {
			t.Fatalf("NDJSON line %q: %v", line, err)
		}
	}

	var csvOutput bytes.Buffer
	if err := writePerformanceCSV(&csvOutput, report, nil); err != nil {
		t.Fatal(err)
	}
	rows, err := csv.NewReader(strings.NewReader(csvOutput.String())).ReadAll()
	if err != nil || len(rows) < 2 || len(rows[0]) != 11 {
		t.Fatalf("CSV rows = %#v, error = %v", rows, err)
	}

	var htmlOutput bytes.Buffer
	if err := writePerformanceHTML(&htmlOutput, report, nil); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(htmlOutput.String(), `<script>alert`) ||
		!strings.Contains(htmlOutput.String(), `&lt;script&gt;`) {
		t.Fatalf("HTML was not escaped: %s", htmlOutput.String())
	}
}

func TestPerformanceReportNeutralizesSpreadsheetAndTerminalControl(t *testing.T) {
	t.Parallel()
	report := perftest.Report{Snapshot: perftest.Snapshot{
		Name:   "unsafe\x1b[31m-name",
		Status: perftest.StatusCompleted,
		Thresholds: []perftest.ThresholdResult{{
			Threshold: perftest.Threshold{
				Name:     " \t=HYPERLINK(\"https://example.test\")",
				Metric:   perftest.MetricLatencyP95MS,
				Operator: perftest.ThresholdLT,
				Value:    100,
			},
			Actual: 20,
			Passed: true,
		}},
	}}
	var csvOutput bytes.Buffer
	if err := writePerformanceCSV(&csvOutput, report, nil); err != nil {
		t.Fatal(err)
	}
	rows, err := csv.NewReader(strings.NewReader(csvOutput.String())).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	thresholdRow := rows[len(rows)-1]
	if thresholdRow[0] != "threshold" || !strings.HasPrefix(thresholdRow[1], "'") {
		t.Fatalf("threshold row was not neutralized: %#v", thresholdRow)
	}
	for _, dangerous := range []string{"=SUM(1,1)", "+cmd", "-2+3", "@call", "\t=cmd", "\n+cmd", "  @cmd"} {
		if safe := spreadsheetSafeCell(dangerous); !strings.HasPrefix(safe, "'") {
			t.Errorf("spreadsheetSafeCell(%q) = %q", dangerous, safe)
		}
	}

	var textOutput bytes.Buffer
	if err := writePerformanceText(&textOutput, report, nil); err != nil {
		t.Fatal(err)
	}
	if strings.ContainsRune(textOutput.String(), '\x1b') {
		t.Fatalf("terminal control survived text output: %q", textOutput.String())
	}
}

func TestPerformanceFormatAndExplainCommands(t *testing.T) {
	t.Parallel()
	formatAdapter := &stubPerformanceCommandAdapter{}
	formatted := invokePerformance(
		t,
		[]string{"fmt", "--file", "-", "--format", "yaml"},
		minimalPerformancePlanJSON,
		formatAdapter,
	)
	if formatted.code != exitSuccess || formatted.stderr != "" ||
		!strings.Contains(formatted.stdout, "version: \"1\"") ||
		!strings.Contains(formatted.stdout, "constant-vus") {
		t.Fatalf("formatted = %#v", formatted)
	}
	formattedPlan, err := decodePerformancePlan([]byte(formatted.stdout))
	if err != nil || perftest.ValidatePlan(formattedPlan) != nil || len(formatAdapter.validated) != 1 {
		t.Fatalf("formatted plan = %#v, decode error = %v", formattedPlan, err)
	}

	explainAdapter := &stubPerformanceCommandAdapter{}
	explained := invokePerformance(
		t,
		[]string{"explain", "--file", "-", "--json"},
		minimalPerformancePlanJSON,
		explainAdapter,
	)
	if explained.code != exitSuccess || explained.stderr != "" {
		t.Fatalf("explained = %#v", explained)
	}
	var explanation performancePlanExplanation
	if err := json.Unmarshal([]byte(explained.stdout), &explanation); err != nil {
		t.Fatal(err)
	}
	if explanation.ScenarioSteps != 1 || explanation.MaximumVUs != 1 ||
		len(explanation.Stages) != 1 || len(explanation.Warnings) != 1 ||
		len(explainAdapter.runPlans) != 0 {
		t.Fatalf("explanation = %#v", explanation)
	}
}

func TestPerformanceExplainJSONRedactsSensitiveThresholdScope(t *testing.T) {
	t.Parallel()
	plan, err := decodePerformancePlan([]byte(minimalPerformancePlanJSON))
	if err != nil {
		t.Fatal(err)
	}
	plan.Correlation.Enabled = true
	plan.Thresholds = []perftest.Threshold{{
		Name:     "tenant error budget",
		Metric:   perftest.MetricErrorRate,
		Operator: perftest.ThresholdLTE,
		Value:    0.01,
		Scope: perftest.ThresholdScope{
			TagKey:   "api_token",
			TagValue: "do-not-disclose",
		},
	}}
	payload, err := json.Marshal(plan)
	if err != nil {
		t.Fatal(err)
	}

	got := invokePerformance(
		t,
		[]string{"explain", "--file", "-", "--json"},
		string(payload),
		&stubPerformanceCommandAdapter{},
	)
	if got.code != exitSuccess || got.stderr != "" {
		t.Fatalf("explain = %#v", got)
	}
	if strings.Contains(got.stdout, "do-not-disclose") {
		t.Fatalf("sensitive threshold scope leaked: %s", got.stdout)
	}
	var explanation performancePlanExplanation
	if err := json.Unmarshal([]byte(got.stdout), &explanation); err != nil {
		t.Fatal(err)
	}
	if !explanation.Correlation.Enabled || len(explanation.Thresholds) != 1 ||
		explanation.Thresholds[0].Scope.TagValue != "[REDACTED]" {
		t.Fatalf("explanation = %#v", explanation)
	}
}

func TestPerformanceRunAppliesRuntimeVariableOverrides(t *testing.T) {
	t.Parallel()
	planPath := writeTestFile(t, "performance.json", strings.Replace(
		minimalPerformancePlanJSON,
		`"version": "1"`,
		`"version": "1", "variables": {"token": "plan", "baseUrl": "plan"}`,
		1,
	))
	adapter := &stubPerformanceCommandAdapter{report: perftest.Report{
		Snapshot: perftest.Snapshot{Status: perftest.StatusCompleted},
	}}
	got := invokePerformance(
		t,
		[]string{"run", "--file", planPath, "--variables", "-", "--format", "json"},
		`{"token":"runtime"}`,
		adapter,
	)
	if got.code != exitSuccess || got.stderr != "" {
		t.Fatalf("code = %d\nstdout:\n%s\nstderr:\n%s", got.code, got.stdout, got.stderr)
	}
	if len(adapter.runPlans) != 1 ||
		adapter.runPlans[0].Variables["token"] != "runtime" ||
		adapter.runPlans[0].Variables["baseUrl"] != "plan" {
		t.Fatalf("run plans = %#v", adapter.runPlans)
	}
}

func TestPerformanceParserErrors(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		args []string
		want string
	}{
		{name: "missing subcommand", want: "perf validate"},
		{name: "unknown subcommand", args: []string{"watch"}, want: `unknown command "watch"`},
		{name: "missing file", args: []string{"run"}, want: "--file is required"},
		{
			name: "unknown format",
			args: []string{"run", "--file", "-", "--format", "parquet"},
			want: `unsupported format "parquet"`,
		},
		{
			name: "conflicting JSON flags",
			args: []string{"run", "--file", "-", "--format", "junit", "--json"},
			want: "cannot be used together",
		},
		{
			name: "two standard input sources",
			args: []string{"run", "--file", "-", "--variables", "-"},
			want: "cannot share standard input",
		},
	}
	for _, test := range tests {
		test := test
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			got := invokePerformance(t, test.args, minimalPerformancePlanJSON, &stubPerformanceCommandAdapter{})
			if got.code != exitUsage || !strings.Contains(got.stderr, test.want) {
				t.Fatalf("code = %d\nstdout:\n%s\nstderr:\n%s", got.code, got.stdout, got.stderr)
			}
		})
	}
}

func TestPerformanceAdapterFailures(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		adapter *stubPerformanceCommandAdapter
		want    string
	}{
		{
			name:    "validation",
			adapter: &stubPerformanceCommandAdapter{validate: errors.New("invalid stage")},
			want:    "invalid stage",
		},
		{
			name:    "runtime",
			adapter: &stubPerformanceCommandAdapter{run: errors.New("engine unavailable")},
			want:    "engine unavailable",
		},
	}
	for _, test := range tests {
		test := test
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			got := invokePerformance(
				t,
				[]string{"run", "--file", "-"},
				minimalPerformancePlanJSON,
				test.adapter,
			)
			if got.code != exitFailure || !strings.Contains(got.stderr, test.want) {
				t.Fatalf("code = %d\nstdout:\n%s\nstderr:\n%s", got.code, got.stdout, got.stderr)
			}
		})
	}
}
