package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"validex/internal/perftest"
)

func TestPerformancePlanSchemaMirrorsEngineBoundaries(t *testing.T) {
	t.Parallel()
	data, err := os.ReadFile(filepath.Join("..", "..", "schemas", "performance-plan.schema.json"))
	if err != nil {
		t.Fatal(err)
	}
	var schema map[string]any
	if err := json.Unmarshal(data, &schema); err != nil {
		t.Fatal(err)
	}
	description, _ := schema["description"].(string)
	if !strings.Contains(description, "100 total setup, scenario, and teardown steps") {
		t.Fatalf("schema does not disclose the cross-array step invariant: %q", description)
	}
	assertSchemaNumber(t, schema, 512, "properties", "name", "maxLength")
	assertSchemaNumber(t, schema, 9007199254740991, "properties", "seed", "maximum")
	assertSchemaNumber(t, schema, -9007199254740991, "properties", "seed", "minimum")
	assertSchemaNumber(t, schema, 65536, "$defs", "request", "properties", "url", "maxLength")
	assertSchemaNumber(t, schema, 64, "$defs", "request", "properties", "method", "maxLength")
	assertSchemaNumber(t, schema, 4096, "$defs", "step", "properties", "id", "maxLength")
	assertSchemaNumber(t, schema, 1024, "$defs", "step", "properties", "name", "maxLength")
	assertSchemaNumber(t, schema, 1024, "$defs", "stage", "properties", "name", "maxLength")
	assertSchemaNumber(t, schema, 256, "$defs", "request", "properties", "headers", "maxItems")
	assertSchemaNumber(t, schema, 256, "$defs", "header", "properties", "name", "maxLength")
	const httpTokenPattern = "^[A-Za-z0-9!#$%&'*+.^_`|~-]+$"
	assertSchemaString(t, schema, httpTokenPattern, "$defs", "request", "properties", "method", "pattern")
	assertSchemaString(t, schema, httpTokenPattern, "$defs", "header", "properties", "name", "pattern")
	assertSchemaNumber(t, schema, 0, "$defs", "stage", "properties", "durationMs", "minimum")
	assertSchemaNumber(t, schema, 0, "$defs", "stage", "properties", "iterations", "minimum")
	assertSchemaNumber(t, schema, 0, "$defs", "stage", "properties", "startRatePerSecond", "minimum")
	assertSchemaNumber(t, schema, 0, "$defs", "stage", "properties", "targetRatePerSecond", "minimum")
	assertSchemaNumber(t, schema, 16777216, "$defs", "transport", "properties", "requestBodyLimitBytes", "maximum")
	assertSchemaNumber(t, schema, 16777216, "$defs", "transport", "properties", "responseBodyLimitBytes", "maximum")
	assertSchemaNumber(t, schema, 4194304, "$defs", "transport", "properties", "responseHeaderLimitBytes", "maximum")
	assertSchemaNumber(t, schema, 4, "$defs", "transport", "properties", "maxContentEncodings", "maximum")
	assertSchemaNumber(t, schema, 256, "$defs", "httpHeaderName", "maxLength")
	assertSchemaNumber(t, schema, 128, "$defs", "workerShard", "properties", "groupId", "maxLength")
	assertSchemaNumber(t, schema, 255, "$defs", "workerShard", "properties", "index", "maximum")
	assertSchemaNumber(t, schema, 256, "$defs", "workerShard", "properties", "count", "maximum")
	assertSchemaNumber(t, schema, 1000, "$defs", "workerShard", "properties", "stageVuProfiles", "items", "properties", "targetVUs", "maximum")
	assertSchemaNumber(t, schema, 63, "$defs", "thresholdScope", "properties", "stageIndex", "maximum")
	assertGlobalThresholdScopeRule(t, schema)

	base, err := decodePerformancePlan([]byte(minimalPerformancePlanJSON))
	if err != nil {
		t.Fatal(err)
	}
	longURLPrefix := "https://example.test/"
	boundaryURL := longURLPrefix + strings.Repeat("a", 65536-len(longURLPrefix))
	headers := make([]perftest.HeaderField, 256)
	for index := range headers {
		headers[index] = perftest.HeaderField{
			Name:  strings.Repeat("X", 255) + string(rune('A'+index%26)),
			Value: "value",
		}
	}

	tests := []struct {
		name   string
		mutate func(*perftest.Plan)
	}{
		{
			name: "plan name, URL, and headers at maxima",
			mutate: func(plan *perftest.Plan) {
				plan.Name = strings.Repeat("n", 512)
				plan.Scenario.Steps[0].Request.URL = boundaryURL
				plan.Scenario.Steps[0].Request.Headers = headers
			},
		},
		{
			name: "explicit zero duration with iteration bound",
			mutate: func(plan *perftest.Plan) {
				plan.Workload.Stages[0].DurationMS = 0
				plan.Workload.Stages[0].Iterations = 1
			},
		},
		{
			name: "ramping VUs may start at zero",
			mutate: func(plan *perftest.Plan) {
				plan.Workload.Stages[0] = perftest.Stage{
					Model:      perftest.WorkloadRampingVUs,
					DurationMS: 1,
					StartVUs:   0,
					TargetVUs:  1,
				}
			},
		},
		{
			name: "ramping arrival rate may start at zero",
			mutate: func(plan *perftest.Plan) {
				plan.Workload.Stages[0] = perftest.Stage{
					Model:               perftest.WorkloadRampingArrivalRate,
					DurationMS:          1,
					StartRatePerSecond:  0,
					TargetRatePerSecond: 1,
					MaxVUs:              1,
				}
			},
		},
		{
			name: "transport limits at maxima",
			mutate: func(plan *perftest.Plan) {
				plan.Transport.RequestBodyLimitBytes = 16 << 20
				plan.Transport.ResponseBodyLimitBytes = 16 << 20
				plan.Transport.ResponseHeaderLimit = 4 << 20
				plan.Transport.MaxContentEncodings = 4
			},
		},
		{
			name: "correlation header name at maximum",
			mutate: func(plan *perftest.Plan) {
				plan.Correlation = perftest.CorrelationConfig{
					Enabled:     true,
					RunIDHeader: strings.Repeat("X", 256),
				}
			},
		},
		{
			name: "threshold scoped to first stage",
			mutate: func(plan *perftest.Plan) {
				stageIndex := 0
				plan.Thresholds = []perftest.Threshold{{
					Metric:   perftest.MetricErrorRate,
					Operator: perftest.ThresholdLTE,
					Value:    0.1,
					Scope:    perftest.ThresholdScope{StageIndex: &stageIndex},
				}}
			},
		},
		{
			name: "global throughput threshold",
			mutate: func(plan *perftest.Plan) {
				plan.Thresholds = []perftest.Threshold{{
					Metric:   perftest.MetricThroughputPerSec,
					Operator: perftest.ThresholdGTE,
					Value:    1,
				}}
			},
		},
	}
	for _, test := range tests {
		test := test
		t.Run(test.name, func(t *testing.T) {
			plan := base
			plan.Scenario.Steps = append([]perftest.Step(nil), base.Scenario.Steps...)
			plan.Workload.Stages = append([]perftest.Stage(nil), base.Workload.Stages...)
			test.mutate(&plan)
			if err := perftest.ValidatePlan(plan); err != nil {
				t.Fatalf("engine rejected schema boundary: %v", err)
			}
		})
	}

	shards, err := perftest.ShardPlans(base, 1, strings.Repeat("g", 128))
	if err != nil || len(shards) != 1 {
		t.Fatalf("engine rejected shard schema boundary: plans=%d error=%v", len(shards), err)
	}
	if err := perftest.ValidatePlan(shards[0]); err != nil {
		t.Fatalf("generated shard is invalid: %v", err)
	}

	rejected := []struct {
		name   string
		mutate func(*perftest.Plan)
	}{
		{
			name: "name above maximum",
			mutate: func(plan *perftest.Plan) {
				plan.Name = strings.Repeat("n", 513)
			},
		},
		{
			name: "URL above maximum",
			mutate: func(plan *perftest.Plan) {
				plan.Scenario.Steps[0].Request.URL = boundaryURL + "a"
			},
		},
		{
			name: "headers above maximum",
			mutate: func(plan *perftest.Plan) {
				plan.Scenario.Steps[0].Request.Headers = make([]perftest.HeaderField, 257)
			},
		},
		{
			name: "ramping arrival endpoints both zero",
			mutate: func(plan *perftest.Plan) {
				plan.Workload.Stages[0] = perftest.Stage{
					Model:      perftest.WorkloadRampingArrivalRate,
					DurationMS: 1,
					MaxVUs:     1,
				}
			},
		},
		{
			name: "transport limit above maximum",
			mutate: func(plan *perftest.Plan) {
				plan.Transport.MaxContentEncodings = 17
			},
		},
		{
			name: "throughput threshold with stage scope",
			mutate: func(plan *perftest.Plan) {
				stageIndex := 0
				plan.Thresholds = []perftest.Threshold{{
					Metric:   perftest.MetricThroughputPerSec,
					Operator: perftest.ThresholdGTE,
					Value:    1,
					Scope:    perftest.ThresholdScope{StageIndex: &stageIndex},
				}}
			},
		},
	}
	for _, test := range rejected {
		t.Run("reject "+test.name, func(t *testing.T) {
			plan := base
			plan.Scenario.Steps = append([]perftest.Step(nil), base.Scenario.Steps...)
			plan.Workload.Stages = append([]perftest.Stage(nil), base.Workload.Stages...)
			test.mutate(&plan)
			if err := perftest.ValidatePlan(plan); err == nil {
				t.Fatal("engine accepted value above the documented schema boundary")
			}
		})
	}
}

func assertGlobalThresholdScopeRule(t *testing.T, schema map[string]any) {
	t.Helper()
	definitions, ok := schema["$defs"].(map[string]any)
	if !ok {
		t.Fatal("schema $defs is missing")
	}
	threshold, ok := definitions["threshold"].(map[string]any)
	if !ok {
		t.Fatal("threshold schema is missing")
	}
	rules, ok := threshold["allOf"].([]any)
	if !ok {
		t.Fatal("threshold allOf rules are missing")
	}
	for _, rawRule := range rules {
		rule, _ := rawRule.(map[string]any)
		condition, _ := rule["if"].(map[string]any)
		properties, _ := condition["properties"].(map[string]any)
		metric, _ := properties["metric"].(map[string]any)
		values, _ := metric["enum"].([]any)
		hasThroughput := false
		hasDropped := false
		for _, value := range values {
			hasThroughput = hasThroughput || value == "throughput_per_sec"
			hasDropped = hasDropped || value == "dropped_iterations"
		}
		if !hasThroughput || !hasDropped {
			continue
		}
		thenClause, _ := rule["then"].(map[string]any)
		thenProperties, _ := thenClause["properties"].(map[string]any)
		scope, _ := thenProperties["scope"].(map[string]any)
		if scope["maxProperties"] == float64(0) {
			return
		}
	}
	t.Fatal("throughput/dropped threshold schema does not require global scope")
}

func TestPerformanceReportExampleContainsAdditiveMeasurements(t *testing.T) {
	t.Parallel()
	var reportSchema map[string]any
	for _, name := range []string{"performance-plan.schema.json", "performance-report.schema.json"} {
		data, err := os.ReadFile(filepath.Join("..", "..", "schemas", name))
		if err != nil {
			t.Fatal(err)
		}
		var schema map[string]any
		if err := json.Unmarshal(data, &schema); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if name == "performance-report.schema.json" {
			reportSchema = schema
		}
	}
	assertSchemaNumber(t, reportSchema, 255, "$defs", "sample", "properties", "workerIndex", "maximum")
	assertSchemaNumber(t, reportSchema, 8, "$defs", "sample", "properties", "assertions", "maxItems")
	assertSchemaString(
		t,
		reportSchema,
		"performance-plan.schema.json#/$defs/assertion",
		"$defs", "assertionResult", "properties", "assertion", "$ref",
	)
	assertSchemaAssertionResultShape(t, reportSchema)

	data, err := os.ReadFile(filepath.Join("..", "..", "examples", "performance-report.sample.json"))
	if err != nil {
		t.Fatal(err)
	}
	var report perftest.Report
	if err := json.Unmarshal(data, &report); err != nil {
		t.Fatal(err)
	}
	if err := perftest.ValidatePlan(report.Plan); err != nil {
		t.Fatalf("embedded plan: %v", err)
	}
	if report.Metrics.LoadDurationMS == 0 ||
		report.Metrics.MaxActiveVUs == 0 ||
		report.Metrics.MaxInFlightRequests == 0 ||
		report.Metrics.SchedulingDelay.Count == 0 ||
		report.Metrics.Timings.TTFB.Count == 0 ||
		report.Metrics.Requests.WireRequests == 0 ||
		report.Metrics.Requests.ReusedConnections == 0 ||
		report.Metrics.Lifecycle.Setup.Requests == 0 ||
		report.Metrics.Lifecycle.Teardown.Requests == 0 ||
		len(report.Metrics.ByStage) == 0 ||
		report.ExecutionFingerprint == "" ||
		report.Generator.Scope == "" ||
		report.Generator.WorkerCount == 0 ||
		len(report.Samples) == 0 ||
		report.Samples[0].Timing.TTFBMS == 0 {
		t.Fatalf("report example omits additive measurement fields: %#v", report.Metrics)
	}
}

func assertSchemaAssertionResultShape(t *testing.T, schema map[string]any) {
	t.Helper()
	definitions, ok := schema["$defs"].(map[string]any)
	if !ok {
		t.Fatal("report schema $defs is missing")
	}
	result, ok := definitions["assertionResult"].(map[string]any)
	if !ok {
		t.Fatal("report assertionResult schema is missing")
	}
	if additional, exists := result["additionalProperties"]; !exists || additional != false {
		t.Fatalf("assertionResult must reject unknown fields: %#v", additional)
	}
	required, _ := result["required"].([]any)
	for _, field := range []string{"assertion", "passed", "exists"} {
		if !containsSchemaString(required, field) {
			t.Fatalf("assertionResult does not require %q: %#v", field, required)
		}
	}
}

func TestPerformanceReportSchemaDescribesTerminalReports(t *testing.T) {
	t.Parallel()
	data, err := os.ReadFile(filepath.Join("..", "..", "schemas", "performance-report.schema.json"))
	if err != nil {
		t.Fatal(err)
	}
	var schema map[string]any
	if err := json.Unmarshal(data, &schema); err != nil {
		t.Fatal(err)
	}
	required, _ := schema["required"].([]any)
	if !containsSchemaString(required, "finishedAt") {
		t.Fatalf("terminal report schema does not require finishedAt: %#v", required)
	}
	properties, _ := schema["properties"].(map[string]any)
	status, _ := properties["status"].(map[string]any)
	values, _ := status["enum"].([]any)
	for _, want := range []string{"completed", "canceled", "failed"} {
		if !containsSchemaString(values, want) {
			t.Fatalf("terminal report status %q is missing: %#v", want, values)
		}
	}
	for _, forbidden := range []string{"pending", "running"} {
		if containsSchemaString(values, forbidden) {
			t.Fatalf("non-terminal report status %q is allowed: %#v", forbidden, values)
		}
	}
}

func containsSchemaString(values []any, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}

func assertSchemaNumber(
	t *testing.T,
	root map[string]any,
	want float64,
	path ...string,
) {
	t.Helper()
	var value any = root
	for _, component := range path {
		object, ok := value.(map[string]any)
		if !ok {
			t.Fatalf("schema path %s is not an object", strings.Join(path, "."))
		}
		value, ok = object[component]
		if !ok {
			t.Fatalf("schema path %s is missing", strings.Join(path, "."))
		}
	}
	number, ok := value.(float64)
	if !ok || number != want {
		t.Fatalf("schema path %s = %#v, want %v", strings.Join(path, "."), value, want)
	}
}

func assertSchemaString(
	t *testing.T,
	root map[string]any,
	want string,
	path ...string,
) {
	t.Helper()
	var value any = root
	for _, component := range path {
		object, ok := value.(map[string]any)
		if !ok {
			t.Fatalf("schema path %s is not an object", strings.Join(path, "."))
		}
		value, ok = object[component]
		if !ok {
			t.Fatalf("schema path %s is missing", strings.Join(path, "."))
		}
	}
	got, ok := value.(string)
	if !ok || got != want {
		t.Fatalf("schema path %s = %#v, want %q", strings.Join(path, "."), value, want)
	}
}
