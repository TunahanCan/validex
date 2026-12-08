package cli

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"io"
	"math"
	"strconv"
	"strings"
	"unicode"

	"validex/internal/perftest"
)

const maxPerformanceBaselineBytes = int64(64 << 20)

type performanceMetricDelta struct {
	Baseline float64  `json:"baseline"`
	Current  float64  `json:"current"`
	Absolute float64  `json:"absolute"`
	Percent  *float64 `json:"percent,omitempty"`
}

type performanceBaselineComparison struct {
	Fingerprint          string                 `json:"fingerprint"`
	ExecutionFingerprint string                 `json:"executionFingerprint,omitempty"`
	BaselineRunID        perftest.RunID         `json:"baselineRunId,omitempty"`
	CurrentRunID         perftest.RunID         `json:"currentRunId,omitempty"`
	LatencyP95MS         performanceMetricDelta `json:"latencyP95Ms"`
	AchievedRate         performanceMetricDelta `json:"achievedRate"`
	ErrorRate            performanceMetricDelta `json:"errorRate"`
}

type performanceJSONReport struct {
	perftest.Report
	Schema   string                         `json:"$schema,omitempty"`
	Baseline *performanceBaselineComparison `json:"baseline,omitempty"`
}

func supportedPerformanceReportFormat(value string) bool {
	switch value {
	case "text", "json", "junit", "html", "ndjson", "csv":
		return true
	default:
		return false
	}
}

func loadPerformanceBaseline(
	ctx context.Context,
	path string,
	stdin io.Reader,
) (perftest.Report, error) {
	input, err := openInput(ctx, path, stdin)
	if err != nil {
		return perftest.Report{}, fmt.Errorf("open baseline: %w", err)
	}
	defer input.Close()
	data, err := readAllContext(ctx, input, maxPerformanceBaselineBytes)
	if err != nil {
		return perftest.Report{}, fmt.Errorf("read baseline: %w", err)
	}
	if int64(len(data)) > maxPerformanceBaselineBytes {
		return perftest.Report{}, fmt.Errorf(
			"baseline exceeds %d bytes",
			maxPerformanceBaselineBytes,
		)
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	var document performanceJSONReport
	if err := decoder.Decode(&document); err != nil {
		return perftest.Report{}, fmt.Errorf("decode baseline: %w", err)
	}
	var trailing any
	if err := decoder.Decode(&trailing); err != io.EOF {
		if err == nil {
			return perftest.Report{}, errors.New("decode baseline: multiple JSON values")
		}
		return perftest.Report{}, fmt.Errorf("decode baseline: %w", err)
	}
	if err := validatePerformanceBaselineStructure(data); err != nil {
		return perftest.Report{}, fmt.Errorf("validate baseline: %w", err)
	}
	report := document.Report
	if err := validatePerformanceBaseline(report); err != nil {
		return perftest.Report{}, fmt.Errorf("validate baseline: %w", err)
	}
	return report, nil
}

func validatePerformanceBaseline(report perftest.Report) error {
	if report.Status != perftest.StatusCompleted {
		return fmt.Errorf(
			"baseline status must be %q, got %q",
			perftest.StatusCompleted,
			report.Status,
		)
	}
	if report.RunID == "" || len(report.RunID) > 256 {
		return errors.New("runId must contain 1-256 bytes")
	}
	if !validPerformanceFingerprint(report.Fingerprint) {
		return errors.New("fingerprint must be 64 lowercase hexadecimal characters")
	}
	if report.ExecutionFingerprint != "" &&
		!validPerformanceFingerprint(report.ExecutionFingerprint) {
		return errors.New("executionFingerprint must be 64 lowercase hexadecimal characters")
	}
	if report.StartedAt.IsZero() || report.FinishedAt == nil ||
		report.FinishedAt.Before(report.StartedAt) {
		return errors.New("completed baseline must have a valid start and finish time")
	}
	if report.ElapsedMS < 0 || report.DurationMS < 0 ||
		report.DurationMS != report.ElapsedMS {
		return errors.New("durationMs and elapsedMs must be equal non-negative values")
	}
	if report.Generator.Scope == "" {
		return errors.New("generator.scope is required")
	}
	if report.Plan.Version != perftest.CurrentPlanVersion ||
		len(report.Plan.Scenario.Steps) == 0 ||
		len(report.Plan.Workload.Stages) == 0 {
		return errors.New("plan must contain a supported version, scenario, and workload")
	}
	for index, step := range report.Plan.Scenario.Steps {
		if step.ID == "" || step.Request.Method == "" || step.Request.URL == "" {
			return fmt.Errorf("plan scenario step %d is incomplete", index)
		}
	}
	for index, stage := range report.Plan.Workload.Stages {
		if stage.Model == "" || stage.DurationMS <= 0 && stage.Iterations <= 0 {
			return fmt.Errorf("plan workload stage %d is incomplete", index)
		}
	}

	metrics := report.Metrics
	if metrics.LoadDurationMS < 0 || metrics.OfferDurationMS < 0 ||
		metrics.OfferDurationMS > metrics.LoadDurationMS ||
		metrics.LoadDurationMS > report.ElapsedMS {
		return errors.New("load and offer durations are inconsistent")
	}
	for name, value := range map[string]float64{
		"offeredRate":  metrics.OfferedRate,
		"achievedRate": metrics.AchievedRate,
		"requestRate":  metrics.RequestRate,
	} {
		if !finiteNonNegativePerformanceMetric(value) {
			return fmt.Errorf("metrics.%s must be finite and non-negative", name)
		}
	}
	if !uint64SumEquals(
		metrics.StartedIterations,
		metrics.DroppedIterations,
		metrics.OfferedIterations,
	) {
		return errors.New("offered iteration counters are inconsistent")
	}
	if metrics.StartedIterations != metrics.CompletedIterations {
		return errors.New("completed baseline must not contain unfinished iterations")
	}
	if !uint64SumEquals(
		metrics.SuccessfulIterations,
		metrics.FailedIterations,
		metrics.CompletedIterations,
	) {
		return errors.New("completed iteration counters are inconsistent")
	}
	if err := validatePerformanceBaselineMetricGroup(
		"metrics.requests",
		metrics.Requests,
	); err != nil {
		return err
	}
	return nil
}

func validatePerformanceBaselineMetricGroup(
	path string,
	group perftest.MetricGroup,
) error {
	if !uint64SumEquals(group.Successful, group.Failed, group.Requests) ||
		group.FailedChecks > group.Checks ||
		group.ReusedConnections > group.WireRequests ||
		group.Latency.All.Count != group.Requests ||
		group.Latency.Success.Count != group.Successful ||
		group.Latency.Failure.Count != group.Failed {
		return fmt.Errorf("%s counters are inconsistent", path)
	}
	for name, latency := range map[string]perftest.LatencyStats{
		"all":     group.Latency.All,
		"success": group.Latency.Success,
		"failure": group.Latency.Failure,
	} {
		if err := validatePerformanceBaselineLatency(path+".latency."+name, latency); err != nil {
			return err
		}
	}
	return nil
}

func validatePerformanceBaselineLatency(
	path string,
	latency perftest.LatencyStats,
) error {
	values := []float64{
		latency.MinMS,
		latency.MaxMS,
		latency.MeanMS,
		latency.P50MS,
		latency.P90MS,
		latency.P95MS,
		latency.P99MS,
	}
	for _, value := range values {
		if !finiteNonNegativePerformanceMetric(value) {
			return fmt.Errorf("%s values must be finite and non-negative", path)
		}
	}
	if latency.Count == 0 {
		for _, value := range values {
			if value != 0 {
				return fmt.Errorf("%s must be zero when count is zero", path)
			}
		}
		return nil
	}
	if latency.MinMS > latency.MaxMS ||
		latency.MeanMS < latency.MinMS || latency.MeanMS > latency.MaxMS ||
		latency.P50MS < latency.MinMS || latency.P50MS > latency.MaxMS ||
		latency.P90MS < latency.P50MS || latency.P90MS > latency.MaxMS ||
		latency.P95MS < latency.P90MS || latency.P95MS > latency.MaxMS ||
		latency.P99MS < latency.P95MS || latency.P99MS > latency.MaxMS {
		return fmt.Errorf("%s values are inconsistent", path)
	}
	return nil
}

func finiteNonNegativePerformanceMetric(value float64) bool {
	return value >= 0 && !math.IsNaN(value) && !math.IsInf(value, 0)
}

func uint64SumEquals(first uint64, second uint64, total uint64) bool {
	return first <= ^uint64(0)-second && first+second == total
}

func validPerformanceFingerprint(value string) bool {
	if len(value) != 64 {
		return false
	}
	for _, character := range value {
		if character < '0' || character > '9' {
			if character < 'a' || character > 'f' {
				return false
			}
		}
	}
	return true
}

func validatePerformanceBaselineStructure(data []byte) error {
	var root map[string]json.RawMessage
	if err := json.Unmarshal(data, &root); err != nil {
		return err
	}
	if root == nil {
		return errors.New("report must be a JSON object")
	}
	if err := requirePerformanceJSONFields(root, "report",
		"runId", "status", "fingerprint", "startedAt", "finishedAt",
		"elapsedMs", "metrics", "generator", "plan", "durationMs",
	); err != nil {
		return err
	}
	metrics, err := performanceJSONObject(root["metrics"], "metrics")
	if err != nil {
		return err
	}
	if err := requirePerformanceJSONFields(metrics, "metrics",
		"offeredIterations", "startedIterations", "completedIterations",
		"droppedIterations", "successfulIterations", "failedIterations",
		"loadDurationMs", "offerDurationMs", "offeredRate", "achievedRate",
		"requestRate", "maxActiveVUs", "maxInFlightRequests",
		"schedulingDelay", "timings", "lifecycle", "requests",
	); err != nil {
		return err
	}
	if err := validatePerformanceLatencyStructure(metrics["schedulingDelay"], "metrics.schedulingDelay"); err != nil {
		return err
	}
	timings, err := performanceJSONObject(metrics["timings"], "metrics.timings")
	if err != nil {
		return err
	}
	for _, name := range []string{"dns", "connect", "tls", "write", "ttfb", "download"} {
		if _, ok := timings[name]; !ok {
			return fmt.Errorf("metrics.timings.%s is required", name)
		}
		if err := validatePerformanceLatencyStructure(timings[name], "metrics.timings."+name); err != nil {
			return err
		}
	}
	lifecycle, err := performanceJSONObject(metrics["lifecycle"], "metrics.lifecycle")
	if err != nil {
		return err
	}
	for _, name := range []string{"setup", "teardown"} {
		raw, ok := lifecycle[name]
		if !ok {
			return fmt.Errorf("metrics.lifecycle.%s is required", name)
		}
		if err := validatePerformanceMetricGroupStructure(raw, "metrics.lifecycle."+name); err != nil {
			return err
		}
	}
	if err := validatePerformanceMetricGroupStructure(metrics["requests"], "metrics.requests"); err != nil {
		return err
	}
	generator, err := performanceJSONObject(root["generator"], "generator")
	if err != nil {
		return err
	}
	if err := requirePerformanceJSONFields(generator, "generator",
		"scope", "capturedUnixMs", "goroutines", "heapAllocBytes",
		"heapInUseBytes", "sysBytes", "numGc",
	); err != nil {
		return err
	}
	plan, err := performanceJSONObject(root["plan"], "plan")
	if err != nil {
		return err
	}
	return requirePerformanceJSONFields(plan, "plan", "version", "scenario", "workload")
}

func validatePerformanceMetricGroupStructure(raw json.RawMessage, path string) error {
	group, err := performanceJSONObject(raw, path)
	if err != nil {
		return err
	}
	if err := requirePerformanceJSONFields(group, path,
		"requests", "wireRequests", "reusedConnections", "successful",
		"failed", "checks", "failedChecks", "bytesSent", "bytesReceived",
		"latency",
	); err != nil {
		return err
	}
	latency, err := performanceJSONObject(group["latency"], path+".latency")
	if err != nil {
		return err
	}
	for _, name := range []string{"all", "success", "failure"} {
		rawLatency, ok := latency[name]
		if !ok {
			return fmt.Errorf("%s.latency.%s is required", path, name)
		}
		if err := validatePerformanceLatencyStructure(rawLatency, path+".latency."+name); err != nil {
			return err
		}
	}
	return nil
}

func validatePerformanceLatencyStructure(raw json.RawMessage, path string) error {
	latency, err := performanceJSONObject(raw, path)
	if err != nil {
		return err
	}
	return requirePerformanceJSONFields(latency, path,
		"count", "minMs", "maxMs", "meanMs", "p50Ms", "p90Ms", "p95Ms", "p99Ms",
	)
}

func performanceJSONObject(raw json.RawMessage, path string) (map[string]json.RawMessage, error) {
	var object map[string]json.RawMessage
	if len(raw) == 0 || json.Unmarshal(raw, &object) != nil || object == nil {
		return nil, fmt.Errorf("%s must be an object", path)
	}
	return object, nil
}

func requirePerformanceJSONFields(
	object map[string]json.RawMessage,
	path string,
	fields ...string,
) error {
	for _, field := range fields {
		if _, exists := object[field]; !exists {
			return fmt.Errorf("%s.%s is required", path, field)
		}
	}
	return nil
}

func comparePerformanceBaseline(
	baseline perftest.Report,
	current perftest.Report,
) performanceBaselineComparison {
	return performanceBaselineComparison{
		Fingerprint:          current.Fingerprint,
		ExecutionFingerprint: current.ExecutionFingerprint,
		BaselineRunID:        baseline.RunID,
		CurrentRunID:         current.RunID,
		LatencyP95MS: metricDelta(
			baseline.Metrics.Requests.Latency.All.P95MS,
			current.Metrics.Requests.Latency.All.P95MS,
		),
		AchievedRate: metricDelta(
			baseline.Metrics.AchievedRate,
			current.Metrics.AchievedRate,
		),
		ErrorRate: metricDelta(
			performanceErrorRate(baseline),
			performanceErrorRate(current),
		),
	}
}

func metricDelta(baseline float64, current float64) performanceMetricDelta {
	absolute := current - baseline
	result := performanceMetricDelta{
		Baseline: baseline,
		Current:  current,
		Absolute: absolute,
	}
	if baseline != 0 {
		percent := absolute / baseline * 100
		result.Percent = &percent
	}
	return result
}

func performanceErrorRate(report perftest.Report) float64 {
	if report.Metrics.Requests.Requests == 0 {
		return 0
	}
	return float64(report.Metrics.Requests.Failed) /
		float64(report.Metrics.Requests.Requests)
}

func writePerformanceJSON(
	writer io.Writer,
	report perftest.Report,
	comparison *performanceBaselineComparison,
) error {
	return writeJSON(writer, performanceJSONReport{
		Report:   report,
		Baseline: comparison,
	})
}

func writePerformanceNDJSON(
	writer io.Writer,
	report perftest.Report,
	comparison *performanceBaselineComparison,
) error {
	encoder := json.NewEncoder(writer)
	if err := encoder.Encode(map[string]any{
		"type": "run",
		"run": map[string]any{
			"runId":                report.RunID,
			"name":                 report.Name,
			"status":               report.Status,
			"fingerprint":          report.Fingerprint,
			"executionFingerprint": report.ExecutionFingerprint,
			"durationMs":           report.DurationMS,
			"generator":            report.Generator,
		},
	}); err != nil {
		return err
	}
	if err := encoder.Encode(map[string]any{
		"type":    "metrics",
		"metrics": report.Metrics,
	}); err != nil {
		return err
	}
	for _, threshold := range report.Thresholds {
		if err := encoder.Encode(map[string]any{
			"type":      "threshold",
			"threshold": threshold,
		}); err != nil {
			return err
		}
	}
	for _, sample := range report.Samples {
		if err := encoder.Encode(map[string]any{
			"type":   "sample",
			"sample": sample,
		}); err != nil {
			return err
		}
	}
	if comparison != nil {
		if err := encoder.Encode(map[string]any{
			"type":       "baseline",
			"comparison": comparison,
		}); err != nil {
			return err
		}
	}
	return nil
}

func writePerformanceCSV(
	writer io.Writer,
	report perftest.Report,
	comparison *performanceBaselineComparison,
) error {
	csvWriter := csv.NewWriter(writer)
	if err := csvWriter.Write([]string{
		"record_type",
		"name",
		"current",
		"baseline",
		"delta",
		"delta_percent",
		"operator",
		"target",
		"passed",
		"unit",
		"error",
	}); err != nil {
		return err
	}
	rows := [][]string{
		performanceCSVMetric("metric", "latency_p95", report.Metrics.Requests.Latency.All.P95MS, "ms", nil),
		performanceCSVMetric("metric", "achieved_rate", report.Metrics.AchievedRate, "iterations/s", nil),
		performanceCSVMetric("metric", "request_rate", report.Metrics.RequestRate, "requests/s", nil),
		performanceCSVMetric("metric", "error_rate", performanceErrorRate(report), "ratio", nil),
		performanceCSVMetric("metric", "scheduling_delay_p95", report.Metrics.SchedulingDelay.P95MS, "ms", nil),
		performanceCSVMetric("metric", "dns_p95", report.Metrics.Timings.DNS.P95MS, "ms", nil),
		performanceCSVMetric("metric", "connect_p95", report.Metrics.Timings.Connect.P95MS, "ms", nil),
		performanceCSVMetric("metric", "tls_p95", report.Metrics.Timings.TLS.P95MS, "ms", nil),
		performanceCSVMetric("metric", "ttfb_p95", report.Metrics.Timings.TTFB.P95MS, "ms", nil),
	}
	if comparison != nil {
		rows = append(rows,
			performanceCSVMetric("baseline", "latency_p95", comparison.LatencyP95MS.Current, "ms", &comparison.LatencyP95MS),
			performanceCSVMetric("baseline", "achieved_rate", comparison.AchievedRate.Current, "iterations/s", &comparison.AchievedRate),
			performanceCSVMetric("baseline", "error_rate", comparison.ErrorRate.Current, "ratio", &comparison.ErrorRate),
		)
	}
	for _, row := range rows {
		if err := csvWriter.Write(row); err != nil {
			return err
		}
	}
	for _, result := range report.Thresholds {
		passed := result.Passed && result.Error == ""
		name := result.Threshold.Name
		if name == "" {
			name = string(result.Threshold.Metric)
		}
		name = spreadsheetSafeCell(name)
		if err := csvWriter.Write([]string{
			"threshold",
			name,
			formatPerformanceFloat(result.Actual),
			"",
			"",
			"",
			string(result.Threshold.Operator),
			formatPerformanceFloat(result.Threshold.Value),
			strconv.FormatBool(passed),
			performanceMetricUnit(result.Threshold.Metric),
			spreadsheetSafeCell(result.Error),
		}); err != nil {
			return err
		}
	}
	csvWriter.Flush()
	return csvWriter.Error()
}

func performanceCSVMetric(
	recordType string,
	name string,
	current float64,
	unit string,
	delta *performanceMetricDelta,
) []string {
	row := []string{
		recordType,
		name,
		formatPerformanceFloat(current),
		"",
		"",
		"",
		"",
		"",
		"",
		unit,
		"",
	}
	if delta != nil {
		row[3] = formatPerformanceFloat(delta.Baseline)
		row[4] = formatPerformanceFloat(delta.Absolute)
		if delta.Percent != nil {
			row[5] = formatPerformanceFloat(*delta.Percent)
		}
	}
	return row
}

func formatPerformanceFloat(value float64) string {
	return strconv.FormatFloat(value, 'f', -1, 64)
}

func performanceMetricUnit(metric perftest.ThresholdMetric) string {
	if strings.HasPrefix(string(metric), "latency_") {
		return "ms"
	}
	switch metric {
	case perftest.MetricErrorRate,
		perftest.MetricSuccessRate,
		perftest.MetricCheckFailureRate:
		return "ratio"
	case perftest.MetricThroughputPerSec:
		return "requests/s"
	case perftest.MetricDroppedIterations:
		return "count"
	default:
		return ""
	}
}

const performanceHTMLTemplate = `<!doctype html>
<html lang="en">
<head>
  <meta charset="utf-8">
  <meta name="viewport" content="width=device-width, initial-scale=1">
  <meta http-equiv="Content-Security-Policy" content="default-src 'none'; style-src 'unsafe-inline'">
  <title>{{.Name}} — Validex performance report</title>
  <style>
    :root { color-scheme: light dark; font-family: system-ui, sans-serif; }
    body { max-width: 72rem; margin: 2rem auto; padding: 0 1rem; }
    table { border-collapse: collapse; width: 100%; margin: 1rem 0 2rem; }
    th, td { border-bottom: 1px solid #8886; padding: .55rem; text-align: left; }
    .pass { color: #16803a; } .fail { color: #c62828; }
    code { overflow-wrap: anywhere; }
  </style>
</head>
<body>
  <h1>{{.Name}}</h1>
  <p>Status: <strong>{{.Report.Status}}</strong> · Duration: {{.Report.DurationMS}} ms</p>
  <p>Run <code>{{.Report.RunID}}</code> · Fingerprint <code>{{.Report.Fingerprint}}</code></p>
  <h2>Summary</h2>
  <table><tbody>
    <tr><th>Completed iterations</th><td>{{.Report.Metrics.CompletedIterations}}</td></tr>
    <tr><th>Failed iterations</th><td>{{.Report.Metrics.FailedIterations}}</td></tr>
    <tr><th>Dropped iterations</th><td>{{.Report.Metrics.DroppedIterations}}</td></tr>
    <tr><th>Achieved rate</th><td>{{printf "%.2f" .Report.Metrics.AchievedRate}}/s</td></tr>
    <tr><th>Request p95</th><td>{{printf "%.2f" .Report.Metrics.Requests.Latency.All.P95MS}} ms</td></tr>
    <tr><th>Scheduling delay p95</th><td>{{printf "%.2f" .Report.Metrics.SchedulingDelay.P95MS}} ms</td></tr>
    <tr><th>TTFB p95</th><td>{{printf "%.2f" .Report.Metrics.Timings.TTFB.P95MS}} ms</td></tr>
    <tr><th>Wire requests / reused connections</th><td>{{.Report.Metrics.Requests.WireRequests}} / {{.Report.Metrics.Requests.ReusedConnections}}</td></tr>
  </tbody></table>
  <h2>Thresholds</h2>
  <table><thead><tr><th>Name</th><th>Rule</th><th>Actual</th><th>Result</th><th>Error</th></tr></thead><tbody>
  {{range .Report.Thresholds}}
    <tr><td>{{if .Threshold.Name}}{{.Threshold.Name}}{{else}}{{.Threshold.Metric}}{{end}}</td><td>{{.Threshold.Metric}} {{.Threshold.Operator}} {{.Threshold.Value}}</td><td>{{printf "%.4g" .Actual}}</td><td class="{{if and .Passed (not .Error)}}pass{{else}}fail{{end}}">{{if and .Passed (not .Error)}}PASS{{else}}FAIL{{end}}</td><td>{{if .Error}}{{.Error}}{{else}}—{{end}}</td></tr>
  {{else}}<tr><td colspan="5">No thresholds configured.</td></tr>{{end}}
  </tbody></table>
  {{with .Comparison}}
  <h2>Baseline delta</h2>
  <table><thead><tr><th>Metric</th><th>Baseline</th><th>Current</th><th>Delta</th></tr></thead><tbody>
    <tr><td>p95 latency</td><td>{{printf "%.2f" .LatencyP95MS.Baseline}} ms</td><td>{{printf "%.2f" .LatencyP95MS.Current}} ms</td><td>{{printf "%+.2f" .LatencyP95MS.Absolute}} ms</td></tr>
    <tr><td>Achieved rate</td><td>{{printf "%.2f" .AchievedRate.Baseline}}/s</td><td>{{printf "%.2f" .AchievedRate.Current}}/s</td><td>{{printf "%+.2f" .AchievedRate.Absolute}}/s</td></tr>
    <tr><td>Error rate</td><td>{{printf "%.4f" .ErrorRate.Baseline}}</td><td>{{printf "%.4f" .ErrorRate.Current}}</td><td>{{printf "%+.4f" .ErrorRate.Absolute}}</td></tr>
  </tbody></table>
  {{end}}
</body>
</html>
`

func writePerformanceHTML(
	writer io.Writer,
	report perftest.Report,
	comparison *performanceBaselineComparison,
) error {
	name := report.Name
	if name == "" {
		name = "Validex performance report"
	}
	tmpl, err := template.New("performance-report").Parse(performanceHTMLTemplate)
	if err != nil {
		return err
	}
	return tmpl.Execute(writer, struct {
		Name       string
		Report     perftest.Report
		Comparison *performanceBaselineComparison
	}{
		Name:       name,
		Report:     report,
		Comparison: comparison,
	})
}

func writePerformanceDryRun(
	writer io.Writer,
	format string,
	plan perftest.Plan,
	fingerprint string,
) error {
	result := performanceValidationResult{Valid: true, Fingerprint: fingerprint}
	switch format {
	case "json":
		return writeJSON(writer, result)
	case "ndjson":
		return json.NewEncoder(writer).Encode(map[string]any{
			"type":        "dry-run",
			"valid":       true,
			"fingerprint": fingerprint,
			"name":        plan.Name,
		})
	case "junit":
		return writePerformanceJUnit(writer, perftest.Report{
			Snapshot: perftest.Snapshot{
				Name:        plan.Name,
				Status:      perftest.StatusCompleted,
				Fingerprint: fingerprint,
			},
		})
	case "csv":
		csvWriter := csv.NewWriter(writer)
		_ = csvWriter.Write([]string{"record_type", "valid", "fingerprint", "name"})
		_ = csvWriter.Write([]string{"dry-run", "true", fingerprint, spreadsheetSafeCell(plan.Name)})
		csvWriter.Flush()
		return csvWriter.Error()
	case "html":
		tmpl, err := template.New("dry-run").Parse(`<!doctype html>
<html lang="en"><head><meta charset="utf-8"><meta http-equiv="Content-Security-Policy" content="default-src 'none'"><title>Validex dry run</title></head>
<body><h1>Valid performance plan</h1><p>{{.Name}}</p><p><code>{{.Fingerprint}}</code></p></body></html>
`)
		if err != nil {
			return err
		}
		return tmpl.Execute(writer, struct {
			Name        string
			Fingerprint string
		}{plan.Name, fingerprint})
	default:
		_, err := fmt.Fprintf(
			writer,
			"Dry run valid: %s\nFingerprint: %s\n",
			terminalSafeText(plan.Name),
			fingerprint,
		)
		return err
	}
}

func spreadsheetSafeCell(value string) string {
	first := true
	formula := false
	for _, character := range value {
		if first && (character == '\t' || character == '\r' || character == '\n') {
			formula = true
		}
		first = false
		if unicode.IsSpace(character) || unicode.IsControl(character) {
			continue
		}
		formula = formula || strings.ContainsRune("=+-@", character)
		break
	}
	if formula {
		return "'" + value
	}
	return value
}

func terminalSafeText(value string) string {
	return strings.Map(func(character rune) rune {
		if unicode.IsControl(character) {
			return -1
		}
		return character
	}, value)
}
