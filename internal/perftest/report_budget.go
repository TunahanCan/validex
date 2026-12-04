package perftest

import "encoding/json"

// boundReport keeps terminal reports safely below the desktop sidecar's 64 MiB
// frame ceiling. Aggregate metrics and their primary histograms are retained;
// optional detail is removed in a deterministic order and disclosed in-band.
func boundReport(report Report, maximumBytes int) (Report, int64) {
	if maximumBytes <= 0 {
		maximumBytes = maxPerformanceReportBytes
	}
	if size := encodedReportBytes(report); size <= maximumBytes {
		return report, int64(size)
	}

	if len(report.Samples) > 0 {
		report.Samples = nil
		report.SamplesTruncated = true
		markTruncated(&report.Snapshot, "samples")
	}
	if size := encodedReportBytes(report); size <= maximumBytes {
		return report, int64(size)
	}

	for index := range report.Buckets {
		stripMetricGroupBuckets(&report.Buckets[index].Requests)
	}
	markTruncated(&report.Snapshot, "time_bucket_histograms")
	if size := encodedReportBytes(report); size <= maximumBytes {
		return report, int64(size)
	}

	stripMetricMapBuckets(report.Metrics.ByStatus)
	stripMetricMapBuckets(report.Metrics.ByError)
	stripMetricMapBuckets(report.Metrics.ByStep)
	stripMetricMapBuckets(report.Metrics.ByStage)
	stripMetricMapBuckets(report.Metrics.ByTag)
	markTruncated(&report.Snapshot, "breakdown_histograms")
	if size := encodedReportBytes(report); size <= maximumBytes {
		return report, int64(size)
	}

	for len(report.Buckets) > 1 && encodedReportBytes(report) > maximumBytes {
		report.Buckets = evenlySpacedBuckets(report.Buckets, (len(report.Buckets)+1)/2)
	}
	markTruncated(&report.Snapshot, "time_buckets")
	if size := encodedReportBytes(report); size <= maximumBytes {
		return report, int64(size)
	}

	report.Metrics.ByTag = nil
	report.Metrics.ByStatus = nil
	report.Metrics.ByError = nil
	report.Metrics.ByStage = nil
	report.Metrics.ByStep = nil
	markTruncated(&report.Snapshot, "metric_breakdowns")
	if size := encodedReportBytes(report); size <= maximumBytes {
		return report, int64(size)
	}

	report.Plan = compactReportedPlan(report.Plan)
	markTruncated(&report.Snapshot, "plan_details")
	if size := encodedReportBytes(report); size <= maximumBytes {
		return report, int64(size)
	}

	// A final hard bound is preferable to a sidecar transport failure. Preserve
	// the run identity, exact aggregate request/iteration metrics, thresholds,
	// and generator telemetry; discard only secondary observations.
	report.Buckets = nil
	report.Samples = nil
	report.SamplesTruncated = true
	report.Metrics.SchedulingDelay.Buckets = nil
	stripTimingBuckets(&report.Metrics.Timings)
	stripMetricGroupBuckets(&report.Metrics.Lifecycle.Setup)
	stripMetricGroupBuckets(&report.Metrics.Lifecycle.Teardown)
	stripMetricGroupBuckets(&report.Metrics.Requests)
	markTruncated(&report.Snapshot, "histogram_buckets")
	if size := encodedReportBytes(report); size <= maximumBytes {
		return report, int64(size)
	}

	report.Thresholds = nil
	markTruncated(&report.Snapshot, "threshold_details")
	size := encodedReportBytes(report)
	if size <= maximumBytes {
		return report, int64(size)
	}

	// Defensive last resort for future additive fields: retain a minimal plan
	// identity and the already compact aggregate snapshot. Production uses a
	// 56 MiB budget, so this branch is expected only in adversarial tests or if
	// a future field bypasses its own validation bound.
	report.Plan = Plan{
		Version: report.Plan.Version,
		Name:    truncateBytes(report.Plan.Name, 256),
		Scenario: Scenario{Steps: []Step{{
			ID:      "details-truncated",
			Request: Request{Method: "GET", URL: "https://redacted.invalid/"},
		}}},
		Workload: Workload{Stages: []Stage{{Model: WorkloadConstantVUs, VUs: 1, Iterations: 1}}},
		Shard:    report.Plan.Shard,
	}
	report.Name = truncateBytes(report.Name, 256)
	report.Error = truncateBytes(report.Error, 1024)
	markTruncated(&report.Snapshot, "plan_structure")
	size = encodedReportBytes(report)
	return report, int64(size)
}

func boundSnapshot(snapshot Snapshot, maximumBytes int) Snapshot {
	report, _ := boundReport(Report{Snapshot: snapshot}, maximumBytes)
	return report.Snapshot
}

func encodedReportBytes(report Report) int {
	encoded, err := json.Marshal(report)
	if err != nil {
		return int(^uint(0) >> 1)
	}
	return len(encoded)
}

func markTruncated(snapshot *Snapshot, detail string) {
	snapshot.DetailsTruncated = true
	for _, existing := range snapshot.TruncatedDetails {
		if existing == detail {
			return
		}
	}
	snapshot.TruncatedDetails = append(snapshot.TruncatedDetails, detail)
}

func stripMetricGroupBuckets(group *MetricGroup) {
	group.Latency.All.Buckets = nil
	group.Latency.Success.Buckets = nil
	group.Latency.Failure.Buckets = nil
}

func stripMetricMapBuckets(groups map[string]MetricGroup) {
	for key, group := range groups {
		stripMetricGroupBuckets(&group)
		groups[key] = group
	}
}

func stripTimingBuckets(timings *RequestTimingStats) {
	for _, latency := range []*LatencyStats{
		&timings.DNS, &timings.Connect, &timings.TLS, &timings.Write,
		&timings.TTFB, &timings.Download,
	} {
		latency.Buckets = nil
	}
}

func evenlySpacedBuckets(input []TimeBucket, limit int) []TimeBucket {
	if limit <= 0 || len(input) == 0 {
		return nil
	}
	if len(input) <= limit {
		return input
	}
	if limit == 1 {
		return []TimeBucket{input[0]}
	}
	out := make([]TimeBucket, limit)
	for index := range out {
		selected := index * (len(input) - 1) / (limit - 1)
		out[index] = input[selected]
	}
	return out
}

func compactReportedPlan(plan Plan) Plan {
	plan.Name = truncateBytes(plan.Name, 512)
	plan.Variables = nil
	plan.Tags = nil
	plan.DataFeeder = nil
	plan.Setup = nil
	plan.Teardown = nil
	for index := range plan.Scenario.Steps {
		step := &plan.Scenario.Steps[index]
		step.Name = truncateBytes(step.Name, 256)
		step.Variables = nil
		step.Tags = nil
		step.Request.URL = truncateBytes(step.Request.URL, 4096)
		step.Request.Headers = nil
		step.Request.Body = ""
		step.Assertions = nil
		step.Extractors = nil
	}
	return plan
}

func truncateBytes(value string, limit int) string {
	if len(value) <= limit {
		return value
	}
	return value[:limit]
}
