package perftest

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"net/http/httptest"
	"slices"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestSampleRetentionIsIndependentOfRecordOrder(t *testing.T) {
	started := time.Unix(1_700_000_000, 0)
	collect := func(order []int) []Sample {
		collector := newCollector(started, Limits{MaxSamples: 5}, 42)
		for _, iteration := range order {
			sample := Sample{Iteration: uint64(iteration), VU: iteration%3 + 1, StageIndex: iteration % 2, StepID: fmt.Sprintf("step-%d", iteration%4), StartedUnixMS: started.Add(time.Duration(iteration) * time.Millisecond).UnixMilli()}
			collector.record(requestMetric{at: started, stepID: sample.StepID, stageIndex: sample.StageIndex, durationMS: 1, success: true, sample: sample})
		}
		_, _, samples, truncated, _, _ := collector.snapshot(started.Add(time.Second))
		if !truncated {
			t.Fatal("expected bounded sample set to be truncated")
		}
		return samples
	}
	forward := make([]int, 30)
	reverse := make([]int, 30)
	for index := range forward {
		forward[index] = index + 1
		reverse[index] = len(reverse) - index
	}
	first, second := collect(forward), collect(reverse)
	firstJSON, _ := json.Marshal(first)
	secondJSON, _ := json.Marshal(second)
	if string(firstJSON) != string(secondJSON) {
		t.Fatalf("sample set depends on record order:\n%s\n%s", firstJSON, secondJSON)
	}
}

func TestLiveSnapshotBoundsPollingDetailWithoutChangingTerminalSnapshot(t *testing.T) {
	started := time.Unix(1_700_000_000, 0)
	collector := newCollector(started, Limits{MaxSamples: 500, MaxTimeBuckets: 3600, TimeBucketWidthMS: 1}, 42)
	collector.beginStage(0, Stage{Name: "load", Model: WorkloadConstantVUs, VUs: 1}, started)
	for index := 0; index < 100; index++ {
		at := started.Add(time.Duration(index) * time.Millisecond)
		collector.record(requestMetric{
			at:         at,
			stepID:     "request",
			stageIndex: 0,
			tags:       map[string]string{fmt.Sprintf("tag_%03d", index): "value"},
			durationMS: float64(index + 1),
			success:    true,
			sample:     Sample{Iteration: uint64(index + 1), VU: 1, StageIndex: 0, StepID: "request", StartedUnixMS: at.UnixMilli()},
		})
	}
	liveMetrics, liveBuckets, liveSamples, liveTruncated, _, _ := collector.liveSnapshot(started.Add(time.Second))
	if len(liveBuckets) != maxLiveTimeBuckets || len(liveSamples) != maxLiveSamples || !liveTruncated {
		t.Fatalf("live detail bounds: buckets=%d samples=%d truncated=%v", len(liveBuckets), len(liveSamples), liveTruncated)
	}
	if len(liveMetrics.Requests.Latency.All.Buckets) != 0 || len(liveMetrics.ByTag) != 0 || len(liveMetrics.ByStep) != 0 || len(liveMetrics.ByStage) != 1 {
		t.Fatalf("live metric detail/cardinality = %+v tags=%d steps=%d stages=%d", liveMetrics.Requests.Latency.All, len(liveMetrics.ByTag), len(liveMetrics.ByStep), len(liveMetrics.ByStage))
	}
	terminalMetrics, terminalBuckets, terminalSamples, terminalTruncated, _, _ := collector.snapshot(started.Add(time.Second))
	if len(terminalBuckets) != 100 || len(terminalSamples) != 100 || terminalTruncated || len(terminalMetrics.Requests.Latency.All.Buckets) == 0 {
		t.Fatalf("terminal detail was changed: buckets=%d samples=%d truncated=%v histogram=%d", len(terminalBuckets), len(terminalSamples), terminalTruncated, len(terminalMetrics.Requests.Latency.All.Buckets))
	}
}

func TestLiveGeneratorTelemetryIsRateLimitedAndTerminalIsFresh(t *testing.T) {
	entry := &runEntry{}
	started := time.Unix(1_700_000_000, 0)
	first := entry.cachedGeneratorTelemetry(started, true)
	cached := entry.cachedGeneratorTelemetry(started.Add(time.Second), true)
	if cached.CapturedUnixMS != first.CapturedUnixMS {
		t.Fatalf("live telemetry was refreshed inside cache interval: first=%d cached=%d", first.CapturedUnixMS, cached.CapturedUnixMS)
	}
	refreshed := entry.cachedGeneratorTelemetry(started.Add(generatorTelemetryRefreshInterval), true)
	if refreshed.CapturedUnixMS == first.CapturedUnixMS {
		t.Fatalf("live telemetry did not refresh after cache interval: %+v", refreshed)
	}
	terminal := entry.cachedGeneratorTelemetry(started.Add(generatorTelemetryRefreshInterval+time.Second), false)
	if terminal.CapturedUnixMS != started.Add(generatorTelemetryRefreshInterval+time.Second).UnixMilli() {
		t.Fatalf("terminal telemetry was not captured at completion: %+v", terminal)
	}
}

func TestCollectorDisclosesTimeBucketRetention(t *testing.T) {
	started := time.Unix(1_700_000_000, 0)
	collector := newCollector(started, Limits{MaxSamples: 1, MaxTimeBuckets: 2, TimeBucketWidthMS: 1}, 1)
	for index := 0; index < 3; index++ {
		collector.record(requestMetric{at: started.Add(time.Duration(index) * time.Millisecond), stepID: "request", stageIndex: 0, durationMS: 1, success: true, sample: Sample{Iteration: uint64(index + 1), StepID: "request"}})
	}
	_, buckets, _, _, bucketsTruncated, _ := collector.snapshot(started.Add(time.Second))
	if len(buckets) != 2 || !bucketsTruncated {
		t.Fatalf("bucket retention len=%d truncated=%v", len(buckets), bucketsTruncated)
	}
}

func TestCorrelationHeadersHookAndGeneratorTelemetry(t *testing.T) {
	type receivedHeaders struct {
		run, iteration, vu, step, trace string
	}
	var received receivedHeaders
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, request *http.Request) {
		received = receivedHeaders{
			run: request.Header.Get("X-Validex-Run-ID"), iteration: request.Header.Get("X-Validex-Iteration"),
			vu: request.Header.Get("X-Validex-VU"), step: request.Header.Get("X-Validex-Step-ID"),
			trace: request.Header.Get("Traceparent"),
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()

	plan := basePlan(server.URL)
	plan.Correlation.Enabled = true
	hookSecret := "00-secret-trace-value"
	manager := NewManager(ManagerOptions{CorrelationHook: CorrelationHookFunc(func(_ context.Context, correlation CorrelationContext) ([]HeaderField, error) {
		if correlation.Iteration != 1 || correlation.VU != 1 || correlation.StepID != "request" {
			return nil, fmt.Errorf("unexpected hook context: %+v", correlation)
		}
		return []HeaderField{{Name: "Traceparent", Value: hookSecret}}, nil
	})})
	defer manager.Close()
	runID, err := manager.Start(context.Background(), plan)
	if err != nil {
		t.Fatal(err)
	}
	report, err := manager.Wait(context.Background(), runID)
	if err != nil {
		t.Fatal(err)
	}
	if received.run != string(runID) || received.iteration != "1" || received.vu != "1" || received.step != "request" || received.trace != hookSecret {
		t.Fatalf("correlation headers are wrong: %+v run=%s", received, runID)
	}
	if report.Generator.Scope != "process" || report.Generator.WorkerCount != 1 || report.Generator.Goroutines == 0 || report.Generator.HeapAllocBytes == 0 || report.Generator.SysBytes == 0 || report.Generator.CapturedUnixMS == 0 {
		t.Fatalf("generator telemetry is incomplete: %+v", report.Generator)
	}
	encoded, err := json.Marshal(report)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(encoded), hookSecret) {
		t.Fatalf("hook header value leaked into report: %s", encoded)
	}
	if report.Plan.Correlation.RunIDHeader != "X-Validex-Run-ID" {
		t.Fatalf("normalized correlation config missing from report: %+v", report.Plan.Correlation)
	}
}

func TestCorrelationValidationAndHookErrorsAreSafe(t *testing.T) {
	plan := basePlan("https://example.test")
	plan.Correlation.Enabled = true
	plan.Scenario.Steps[0].Request.Headers = []HeaderField{{Name: "X-Validex-Run-ID", Value: "caller"}}
	if err := ValidatePlan(normalizePlan(plan)); !errors.Is(err, ErrInvalidPlan) {
		t.Fatalf("expected collision validation error, got %v", err)
	}

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) }))
	defer server.Close()
	plan = basePlan(server.URL)
	plan.Correlation.Enabled = true
	manager := NewManager(ManagerOptions{CorrelationHook: CorrelationHookFunc(func(context.Context, CorrelationContext) ([]HeaderField, error) {
		return nil, errors.New("sensitive-hook-failure")
	})})
	defer manager.Close()
	runID, err := manager.Start(context.Background(), plan)
	if err != nil {
		t.Fatal(err)
	}
	report, err := manager.Wait(context.Background(), runID)
	if err != nil {
		t.Fatal(err)
	}
	encoded, _ := json.Marshal(report)
	if strings.Contains(string(encoded), "sensitive-hook-failure") || len(report.Samples) != 1 || report.Samples[0].Error != "HTTP transport failed" {
		t.Fatalf("hook error was not safely classified: %s", encoded)
	}
}

func TestStageMetricsAndThresholdScope(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) }))
	defer server.Close()
	stageZero, stageOne := 0, 1
	plan := basePlan(server.URL)
	plan.Workload.Stages = []Stage{
		{Name: "warmup", Model: WorkloadConstantVUs, VUs: 1, Iterations: 2},
		{Name: "steady", Model: WorkloadConstantVUs, VUs: 1, Iterations: 3},
	}
	plan.Thresholds = []Threshold{
		{Metric: MetricSuccessRate, Operator: ThresholdEQ, Value: 1, Scope: ThresholdScope{StageIndex: &stageZero}},
		{Metric: MetricLatencyP99MS, Operator: ThresholdLT, Value: 1_000, Scope: ThresholdScope{StageIndex: &stageOne}},
	}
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
	if report.Metrics.ByStage["0"].Requests != 2 || report.Metrics.ByStage["1"].Requests != 3 {
		t.Fatalf("stage metrics are wrong: %+v", report.Metrics.ByStage)
	}
	if len(report.Thresholds) != 2 || !report.Thresholds[0].Passed || !report.Thresholds[1].Passed {
		t.Fatalf("stage thresholds failed: %+v", report.Thresholds)
	}

	bad := plan
	bad.Thresholds = []Threshold{{Metric: MetricDroppedIterations, Operator: ThresholdEQ, Value: 0, Scope: ThresholdScope{StageIndex: &stageZero}}}
	if err := ValidatePlan(bad); !errors.Is(err, ErrInvalidPlan) {
		t.Fatalf("scoped dropped iterations must be rejected, got %v", err)
	}
	bad.Thresholds[0].Metric = MetricThroughputPerSec
	if err := ValidatePlan(bad); !errors.Is(err, ErrInvalidPlan) {
		t.Fatalf("scoped throughput must be rejected, got %v", err)
	}
	bad = plan
	bad.Setup = []Step{{ID: "lifecycle", Request: Request{Method: http.MethodGet, URL: server.URL}}}
	bad.Thresholds = []Threshold{{Metric: MetricSuccessRate, Operator: ThresholdEQ, Value: 1, Scope: ThresholdScope{StepID: "lifecycle"}}}
	if err := ValidatePlan(bad); !errors.Is(err, ErrInvalidPlan) {
		t.Fatalf("lifecycle step threshold must be rejected, got %v", err)
	}
}

func TestShardPlansPartitionExecutionAndMerge(t *testing.T) {
	var mu sync.Mutex
	correlations := make([]string, 0, 5)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, request *http.Request) {
		mu.Lock()
		correlations = append(correlations, fmt.Sprintf("%s/%s/%s/%s", request.Header.Get("X-Validex-Run-ID"), request.Header.Get("X-Validex-Worker"), request.Header.Get("X-Validex-Iteration"), request.Header.Get("X-Validex-VU")))
		mu.Unlock()
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()

	source := basePlan(server.URL)
	source.Correlation.Enabled = true
	source.Workload.Stages[0] = Stage{Name: "iterations", Model: WorkloadConstantVUs, VUs: 2, Iterations: 5}
	shards, err := ShardPlans(source, 2, "run-group-42")
	if err != nil {
		t.Fatal(err)
	}
	if len(shards) != 2 || shards[0].Workload.Stages[0].Iterations != 3 || shards[1].Workload.Stages[0].Iterations != 2 || shards[0].Workload.Stages[0].VUs != 1 || shards[1].Workload.Stages[0].VUs != 1 {
		t.Fatalf("unexpected shard partition: %+v", shards)
	}
	if shards[0].Shard.SourceFingerprint != shards[1].Shard.SourceFingerprint || shards[0].Shard.ExecutionFingerprint == shards[1].Shard.ExecutionFingerprint {
		t.Fatalf("shard fingerprints are wrong: %+v %+v", shards[0].Shard, shards[1].Shard)
	}
	shards[0].Workload.Stages[0].Iterations++
	if err := ValidatePlan(shards[0]); !errors.Is(err, ErrInvalidPlan) {
		t.Fatalf("tampered shard should fail validation, got %v", err)
	}
	shards, err = ShardPlans(source, 2, "run-group-42")
	if err != nil {
		t.Fatal(err)
	}

	reports := make([]Report, len(shards))
	for index, shard := range shards {
		manager := NewManager(ManagerOptions{})
		runID, err := manager.Start(context.Background(), shard)
		if err != nil {
			t.Fatal(err)
		}
		reports[index], err = manager.Wait(context.Background(), runID)
		_ = manager.Close()
		if err != nil {
			t.Fatal(err)
		}
		if reports[index].Fingerprint != shard.Shard.SourceFingerprint || reports[index].ExecutionFingerprint != shard.Shard.ExecutionFingerprint {
			t.Fatalf("report fingerprint mismatch: %+v", reports[index].Snapshot)
		}
	}
	reports[0].DetailsTruncated = true
	reports[0].TruncatedDetails = []string{"time_buckets_retention"}
	aggregate, err := MergeReports(reports, MergeOptions{MaxSamples: 10})
	if err != nil {
		t.Fatal(err)
	}
	if aggregate.Status != StatusCompleted || aggregate.Partial || aggregate.Metrics.CompletedIterations != 5 || aggregate.Metrics.Requests.Requests != 5 || aggregate.Metrics.ByStage["0"].Requests != 5 || len(aggregate.Workers) != 2 {
		t.Fatalf("aggregate report is wrong: %+v", aggregate)
	}
	if !aggregate.DetailsTruncated || !slices.Contains(aggregate.TruncatedDetails, "time_buckets_retention") {
		t.Fatalf("worker truncation metadata was lost: %+v", aggregate.TruncatedDetails)
	}
	if aggregate.Generator.Scope != "worker-process-sum" || aggregate.Generator.WorkerCount != 2 || aggregate.Generator.HeapAllocBytes == 0 {
		t.Fatalf("aggregate telemetry is wrong: %+v", aggregate.Generator)
	}
	if !aggregate.ConcurrencyPeaksUpperBounds {
		t.Fatal("aggregate concurrency peak semantics were not disclosed")
	}
	if _, err := MergeReports(reports, MergeOptions{ExpectedGroupID: "different-group"}); !errors.Is(err, ErrIncompatibleReports) {
		t.Fatalf("coordinator identity mismatch should fail, got %v", err)
	}
	mu.Lock()
	gotCorrelations := append([]string(nil), correlations...)
	mu.Unlock()
	sort.Strings(gotCorrelations)
	wantCorrelations := []string{
		"run-group-42/0/1/1", "run-group-42/0/3/1", "run-group-42/0/5/1",
		"run-group-42/1/2/2", "run-group-42/1/4/2",
	}
	sort.Strings(wantCorrelations)
	if strings.Join(gotCorrelations, ",") != strings.Join(wantCorrelations, ",") {
		t.Fatalf("global shard correlation is not deterministic:\n got %v\nwant %v", gotCorrelations, wantCorrelations)
	}
	if _, err := MergeReports(reports[:1], MergeOptions{}); !errors.Is(err, ErrIncompleteWorkerSet) {
		t.Fatalf("incomplete merge should fail, got %v", err)
	}
	partial, err := MergeReports(reports[:1], MergeOptions{AllowPartial: true})
	if err != nil || partial.Status != StatusPartial || !partial.Partial {
		t.Fatalf("explicit partial merge failed: report=%+v err=%v", partial, err)
	}
	staggered := append([]Report(nil), reports...)
	windowStart := time.Unix(1_800_000_000, 0)
	firstFinish := windowStart.Add(2 * time.Second)
	secondFinish := windowStart.Add(3 * time.Second)
	staggered[0].StartedAt, staggered[0].FinishedAt = windowStart, &firstFinish
	staggered[1].StartedAt, staggered[1].FinishedAt = windowStart.Add(time.Second), &secondFinish
	staggeredAggregate, err := MergeReports(staggered, MergeOptions{})
	if err != nil {
		t.Fatal(err)
	}
	wantAchievedRate := float64(staggeredAggregate.Metrics.CompletedIterations) / 3
	wantOfferedRate := float64(staggeredAggregate.Metrics.OfferedIterations) / 3
	if staggeredAggregate.Metrics.LoadDurationMS != 3000 ||
		staggeredAggregate.Metrics.OfferDurationMS != 3000 ||
		math.Abs(staggeredAggregate.Metrics.AchievedRate-wantAchievedRate) > 1e-9 ||
		math.Abs(staggeredAggregate.Metrics.OfferedRate-wantOfferedRate) > 1e-9 {
		t.Fatalf("aggregate rate did not use the worker wall window: %+v", staggeredAggregate.Metrics)
	}
	tampered := append([]Report(nil), reports...)
	tampered[1].ExecutionFingerprint = strings.Repeat("0", 64)
	if _, err := MergeReports(tampered, MergeOptions{}); !errors.Is(err, ErrInvalidWorkerReport) {
		t.Fatalf("tampered report should fail, got %v", err)
	}
	if len(reports[0].Buckets) == 0 {
		t.Fatal("worker report unexpectedly has no time buckets")
	}
	counterTampering := []struct {
		name   string
		mutate func(*Report)
	}{
		{
			name: "iteration outcomes do not equal completions",
			mutate: func(report *Report) {
				report.Metrics.SuccessfulIterations++
			},
		},
		{
			name: "iteration outcome sum overflows",
			mutate: func(report *Report) {
				report.Metrics.CompletedIterations = math.MaxUint64
				report.Metrics.SuccessfulIterations = math.MaxUint64
				report.Metrics.FailedIterations = 1
			},
		},
		{
			name: "started and dropped do not equal offers",
			mutate: func(report *Report) {
				report.Metrics.DroppedIterations++
			},
		},
		{
			name: "completions exceed starts",
			mutate: func(report *Report) {
				report.Metrics.CompletedIterations = report.Metrics.StartedIterations + 1
				report.Metrics.SuccessfulIterations = report.Metrics.CompletedIterations
				report.Metrics.FailedIterations = 0
			},
		},
		{
			name: "bucket outcomes do not equal completions",
			mutate: func(report *Report) {
				report.Buckets[0].SuccessfulIterations++
			},
		},
		{
			name: "bucket starts and drops do not equal offers",
			mutate: func(report *Report) {
				report.Buckets[0].DroppedIterations++
			},
		},
	}
	for _, test := range counterTampering {
		t.Run(test.name, func(t *testing.T) {
			badCounters := append([]Report(nil), reports...)
			badCounters[0].Buckets = append([]TimeBucket(nil), reports[0].Buckets...)
			test.mutate(&badCounters[0])
			if _, err := MergeReports(badCounters, MergeOptions{}); !errors.Is(err, ErrInvalidWorkerReport) {
				t.Fatalf("inconsistent counters should fail, got %v", err)
			}
		})
	}
	badHistogram := append([]Report(nil), reports...)
	badHistogram[0].Metrics.ByStage = cloneMetricMap(reports[0].Metrics.ByStage)
	group := badHistogram[0].Metrics.ByStage["0"]
	group.Latency.All.Buckets = nil
	badHistogram[0].Metrics.ByStage["0"] = group
	if _, err := MergeReports(badHistogram, MergeOptions{}); !errors.Is(err, ErrIncompatibleReports) {
		t.Fatalf("missing histogram buckets should fail, got %v", err)
	}
	overflow := append([]Report(nil), reports...)
	overflow[0].Generator.SysBytes = math.MaxUint64
	if _, err := MergeReports(overflow, MergeOptions{}); !errors.Is(err, ErrMetricOverflow) {
		t.Fatalf("generator counter overflow should fail, got %v", err)
	}
}

func TestMergeReportsPreservesTagScopedThresholdSemantics(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()

	source := basePlan(server.URL)
	source.Tags = map[string]string{"tenant": "private-customer"}
	source.Workload.Stages[0] = Stage{Name: "iterations", Model: WorkloadConstantVUs, VUs: 2, Iterations: 4}
	source.Thresholds = []Threshold{{
		Name:     "tenant success",
		Metric:   MetricSuccessRate,
		Operator: ThresholdEQ,
		Value:    1,
		Scope:    ThresholdScope{TagKey: "tenant", TagValue: "private-customer"},
	}}
	shards, err := ShardPlans(source, 2, "tag-threshold-group")
	if err != nil {
		t.Fatal(err)
	}

	reports := make([]Report, len(shards))
	for index, shard := range shards {
		manager := NewManager(ManagerOptions{})
		runID, startErr := manager.Start(context.Background(), shard)
		if startErr != nil {
			t.Fatal(startErr)
		}
		reports[index], err = manager.Wait(context.Background(), runID)
		_ = manager.Close()
		if err != nil {
			t.Fatal(err)
		}
	}

	aggregate, err := MergeReports(reports, MergeOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if len(aggregate.Thresholds) != 1 || !aggregate.Thresholds[0].Passed || aggregate.Thresholds[0].Error != "" {
		t.Fatalf("tag-scoped aggregate threshold failed: %+v", aggregate.Thresholds)
	}
	if !aggregate.DetailsTruncated || !slices.Contains(aggregate.TruncatedDetails, "distributed_breakdown_percentile_resolution") {
		t.Fatalf("aggregate did not disclose compact breakdown percentile resolution: %+v", aggregate.TruncatedDetails)
	}
	encoded, err := json.Marshal(aggregate)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(encoded), "private-customer") {
		t.Fatalf("tag value leaked from merged report: %s", encoded)
	}
}

func TestSingleWorkerMergePreservesScopedLatencyThreshold(t *testing.T) {
	started := time.Unix(1_700_000_000, 0)
	threshold := Threshold{
		Name: "step p95", Metric: MetricLatencyP95MS, Operator: ThresholdLTE, Value: 1.5,
		Scope: ThresholdScope{StepID: "request"},
	}
	source := basePlan("https://example.test")
	source.Thresholds = []Threshold{threshold}
	shards, err := ShardPlans(source, 1, "percentile-parity")
	if err != nil {
		t.Fatal(err)
	}

	collector := newCollector(started, DefaultLimits(), 1)
	collector.beginStage(0, source.Workload.Stages[0], started)
	for index := 0; index < 100; index++ {
		duration := 1.01
		if index >= 95 {
			duration = 1.9
		}
		at := started.Add(time.Duration(index) * time.Millisecond)
		collector.offer(at)
		collector.startIteration(at, 0)
		collector.record(requestMetric{at: at, stepID: "request", stageIndex: 0, status: 200, durationMS: duration, success: true, sample: Sample{Iteration: uint64(index + 1), StepID: "request"}})
		collector.completeIteration(at, true)
	}
	collector.endStage()
	metrics, buckets, samples, samplesTruncated, _, _ := collector.snapshotForThresholds(started.Add(time.Second), source.Thresholds)
	directP95 := metrics.ByStep["request"].Latency.All.P95MS
	finished := started.Add(time.Second)
	report := Report{
		Snapshot: Snapshot{
			RunID: "worker-0", Status: StatusCompleted, Name: source.Name,
			Fingerprint: shards[0].Shard.SourceFingerprint, ExecutionFingerprint: shards[0].Shard.ExecutionFingerprint,
			StartedAt: started, FinishedAt: &finished, ElapsedMS: 1000, Metrics: metrics,
			Buckets: buckets, Samples: samples, SamplesTruncated: samplesTruncated,
			Generator: GeneratorTelemetry{Scope: "process", CapturedUnixMS: finished.UnixMilli(), WorkerCount: 1},
		},
		Plan: shards[0], DurationMS: 1000,
	}
	report.Thresholds = evaluateThresholds(source.Thresholds, metrics, report.ElapsedMS)
	if len(report.Thresholds) != 1 || !report.Thresholds[0].Passed {
		t.Fatalf("adversarial direct scoped threshold should pass: p95=%f result=%+v", directP95, report.Thresholds)
	}
	aggregate, err := MergeReports([]Report{report}, MergeOptions{})
	if err != nil {
		t.Fatal(err)
	}
	mergedP95 := aggregate.Metrics.ByStep["request"].Latency.All.P95MS
	if math.Abs(mergedP95-directP95) > 1e-9 {
		t.Fatalf("single-worker scoped p95 changed during merge: direct=%f merged=%f", directP95, mergedP95)
	}
	if len(aggregate.Thresholds) != 1 || aggregate.Thresholds[0].Passed != report.Thresholds[0].Passed {
		t.Fatalf("single-worker scoped threshold changed during merge: direct=%+v merged=%+v", report.Thresholds, aggregate.Thresholds)
	}
	if got, want := aggregate.Metrics.ByStatus["200"].Latency.All.P95MS, metrics.ByStatus["200"].Latency.All.P95MS; got != want {
		t.Fatalf("single-worker unscoped breakdown p95 changed during merge: got=%f want=%f", got, want)
	}
}

func TestMergeTimeBucketsBoundsStaggeredWorkerUnion(t *testing.T) {
	const limit = 3600
	reports := make([]Report, 2)
	for worker := range reports {
		reports[worker].Buckets = make([]TimeBucket, limit)
		for index := range reports[worker].Buckets {
			reports[worker].Buckets[index] = TimeBucket{
				StartUnixMS: int64(index+worker) * 1000,
				WidthMS:     1000,
			}
		}
	}
	buckets, truncated, err := mergeTimeBuckets(reports, limit)
	if err != nil {
		t.Fatal(err)
	}
	if !truncated || len(buckets) != limit || buckets[0].StartUnixMS != 0 || buckets[len(buckets)-1].StartUnixMS != int64(limit)*1000 {
		t.Fatalf("staggered bucket union was not deterministically bounded: len=%d truncated=%v first=%d last=%d", len(buckets), truncated, buckets[0].StartUnixMS, buckets[len(buckets)-1].StartUnixMS)
	}
}

func TestBoundedDetailMergePreservesEndpointsAndRejectsNonCanonicalInput(t *testing.T) {
	reports := make([]Report, 3)
	for worker := range reports {
		reports[worker].Plan.Shard = &WorkerShard{Index: worker}
		for detail := 0; detail < 2; detail++ {
			ordinal := detail*len(reports) + worker
			reports[worker].Buckets = append(reports[worker].Buckets, TimeBucket{
				StartUnixMS: int64(ordinal) * 1000,
				WidthMS:     1000,
			})
			reports[worker].Samples = append(reports[worker].Samples, Sample{
				Iteration:     uint64(ordinal + 1),
				StageIndex:    0,
				StepID:        "request",
				VU:            worker + 1,
				StartedUnixMS: int64(ordinal),
			})
		}
	}

	buckets, bucketsTruncated, err := mergeTimeBuckets(reports, 3)
	if err != nil {
		t.Fatal(err)
	}
	if !bucketsTruncated || len(buckets) != 3 || buckets[0].StartUnixMS != 0 || buckets[1].StartUnixMS != 2000 || buckets[2].StartUnixMS != 5000 {
		t.Fatalf("bounded bucket selection = %+v truncated=%v", buckets, bucketsTruncated)
	}
	samples, samplesTruncated, err := mergeSamples(reports, 3)
	if err != nil {
		t.Fatal(err)
	}
	if !samplesTruncated || len(samples) != 3 || samples[0].Iteration != 1 || samples[1].Iteration != 3 || samples[2].Iteration != 6 || *samples[0].WorkerIndex != 0 || *samples[1].WorkerIndex != 2 || *samples[2].WorkerIndex != 2 {
		t.Fatalf("bounded sample selection = %+v truncated=%v", samples, samplesTruncated)
	}

	badBuckets := append([]Report(nil), reports...)
	badBuckets[0].Buckets = append([]TimeBucket(nil), reports[0].Buckets...)
	badBuckets[0].Buckets[0], badBuckets[0].Buckets[1] = badBuckets[0].Buckets[1], badBuckets[0].Buckets[0]
	if _, _, err := mergeTimeBuckets(badBuckets, 3); !errors.Is(err, ErrInvalidWorkerReport) {
		t.Fatalf("out-of-order worker buckets were accepted: %v", err)
	}

	badSamples := append([]Report(nil), reports...)
	badSamples[0].Samples = append([]Sample(nil), reports[0].Samples...)
	badSamples[0].Samples[0], badSamples[0].Samples[1] = badSamples[0].Samples[1], badSamples[0].Samples[0]
	if _, _, err := mergeSamples(badSamples, 3); !errors.Is(err, ErrInvalidWorkerReport) {
		t.Fatalf("out-of-order worker samples were accepted: %v", err)
	}
	badSamples[0].Samples = append([]Sample(nil), reports[0].Samples...)
	badSamples[0].Samples[0].WorkerIndex = new(int)
	if _, _, err := mergeSamples(badSamples, 3); !errors.Is(err, ErrInvalidWorkerReport) {
		t.Fatalf("worker sample with aggregate metadata was accepted: %v", err)
	}
}

func TestBoundedDetailMergeAllocationsDependOnOutputLimit(t *testing.T) {
	makeReports := func(details int) []Report {
		reports := make([]Report, MaxWorkerShards)
		for worker := range reports {
			reports[worker].Plan.Shard = &WorkerShard{Index: worker}
			reports[worker].Buckets = make([]TimeBucket, details)
			reports[worker].Samples = make([]Sample, details)
			for detail := 0; detail < details; detail++ {
				ordinal := detail*len(reports) + worker
				reports[worker].Buckets[detail] = TimeBucket{StartUnixMS: int64(ordinal) * 1000, WidthMS: 1000}
				reports[worker].Samples[detail] = Sample{Iteration: uint64(ordinal + 1), StageIndex: 0, StepID: "request", VU: worker + 1, StartedUnixMS: int64(ordinal)}
			}
		}
		return reports
	}
	allocations := func(reports []Report) (float64, float64) {
		var bucketErr, sampleErr error
		bucketAllocs := testing.AllocsPerRun(3, func() {
			var buckets []TimeBucket
			buckets, _, bucketErr = mergeTimeBuckets(reports, 5)
			if len(buckets) != 5 {
				panic("unexpected bucket bound")
			}
		})
		sampleAllocs := testing.AllocsPerRun(3, func() {
			var samples []Sample
			samples, _, sampleErr = mergeSamples(reports, 5)
			if len(samples) != 5 {
				panic("unexpected sample bound")
			}
		})
		if bucketErr != nil || sampleErr != nil {
			t.Fatalf("bounded detail merge: bucket=%v sample=%v", bucketErr, sampleErr)
		}
		return bucketAllocs, sampleAllocs
	}
	smallBucketAllocs, smallSampleAllocs := allocations(makeReports(2))
	largeBucketAllocs, largeSampleAllocs := allocations(makeReports(64))
	if largeBucketAllocs > smallBucketAllocs+8 || largeSampleAllocs > smallSampleAllocs+8 {
		t.Fatalf("allocations grew with discarded input: buckets %.0f -> %.0f, samples %.0f -> %.0f", smallBucketAllocs, largeBucketAllocs, smallSampleAllocs, largeSampleAllocs)
	}
}

func TestMergeTimeBucketsAllowsCompletionInLaterBucket(t *testing.T) {
	reports := []Report{{
		Snapshot: Snapshot{Buckets: []TimeBucket{
			{StartUnixMS: 1000, WidthMS: 1000, OfferedIterations: 1, StartedIterations: 1},
			{StartUnixMS: 2000, WidthMS: 1000, CompletedIterations: 1, SuccessfulIterations: 1},
		}},
	}}
	buckets, truncated, err := mergeTimeBuckets(reports, 10)
	if err != nil {
		t.Fatal(err)
	}
	if truncated || len(buckets) != 2 {
		t.Fatalf("later completion buckets were not preserved: len=%d truncated=%v", len(buckets), truncated)
	}
}

func TestShardPlansKeepMultiStageIterationOrdinalsContiguous(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()
	source := basePlan(server.URL)
	source.Workload.Stages = []Stage{
		{Name: "first", Model: WorkloadConstantVUs, VUs: 2, Iterations: 3},
		{Name: "second", Model: WorkloadConstantVUs, VUs: 2, Iterations: 3},
	}
	shards, err := ShardPlans(source, 2, "multi-stage-ordinals")
	if err != nil {
		t.Fatal(err)
	}
	reports := make([]Report, len(shards))
	for index, shard := range shards {
		manager := NewManager(ManagerOptions{})
		runID, startErr := manager.Start(context.Background(), shard)
		if startErr != nil {
			t.Fatal(startErr)
		}
		reports[index], err = manager.Wait(context.Background(), runID)
		_ = manager.Close()
		if err != nil {
			t.Fatal(err)
		}
	}
	aggregate, err := MergeReports(reports, MergeOptions{MaxSamples: 20})
	if err != nil {
		t.Fatal(err)
	}
	iterations := make([]int, 0, len(aggregate.Samples))
	for _, sample := range aggregate.Samples {
		iterations = append(iterations, int(sample.Iteration))
	}
	sort.Ints(iterations)
	if fmt.Sprint(iterations) != "[1 2 3 4 5 6]" {
		t.Fatalf("multi-stage global iterations = %v", iterations)
	}
}

func cloneMetricMap(source map[string]MetricGroup) map[string]MetricGroup {
	out := make(map[string]MetricGroup, len(source))
	for key, value := range source {
		out[key] = value
	}
	return out
}

func TestShardPlansCoverAllWorkloadModelsAndRejectLifecycle(t *testing.T) {
	source := basePlan("https://example.test")
	source.Workload.Stages = []Stage{
		{Model: WorkloadConstantVUs, VUs: 5, Iterations: 7},
		{Model: WorkloadRampingVUs, StartVUs: 2, TargetVUs: 5, DurationMS: 100, Iterations: 8},
		{Model: WorkloadConstantArrivalRate, RatePerSecond: 13, MaxVUs: 5, DurationMS: 100, Iterations: 8},
		{Model: WorkloadRampingArrivalRate, StartRatePerSecond: 3, TargetRatePerSecond: 17, MaxVUs: 5, DurationMS: 100, Iterations: 8},
	}
	shards, err := ShardPlans(source, 2, "partition-check")
	if err != nil {
		t.Fatal(err)
	}
	for stageIndex, original := range source.Workload.Stages {
		first, second := shards[0].Workload.Stages[stageIndex], shards[1].Workload.Stages[stageIndex]
		if first.Iterations+second.Iterations != original.Iterations {
			t.Fatalf("stage %d iteration partition changed total", stageIndex)
		}
		switch original.Model {
		case WorkloadConstantVUs:
			if first.VUs+second.VUs != original.VUs {
				t.Fatalf("constant VU partition changed total")
			}
		case WorkloadRampingVUs:
			if first.StartVUs+second.StartVUs != original.StartVUs || first.TargetVUs+second.TargetVUs != original.TargetVUs {
				t.Fatalf("ramping VU partition changed total")
			}
			for _, elapsed := range []time.Duration{0, 25 * time.Millisecond, 50 * time.Millisecond, 75 * time.Millisecond, 100 * time.Millisecond} {
				globalVUs := (&engine{plan: source}).desiredVUs(stageIndex, original, elapsed)
				workerVUs := (&engine{plan: shards[0]}).desiredVUs(stageIndex, first, elapsed) + (&engine{plan: shards[1]}).desiredVUs(stageIndex, second, elapsed)
				if workerVUs != globalVUs {
					t.Fatalf("stage %d VU partition at %s: workers=%d global=%d", stageIndex, elapsed, workerVUs, globalVUs)
				}
			}
		case WorkloadConstantArrivalRate:
			if first.MaxVUs+second.MaxVUs != original.MaxVUs || first.RatePerSecond != original.RatePerSecond || second.RatePerSecond != original.RatePerSecond {
				t.Fatalf("constant arrival partition changed total")
			}
		case WorkloadRampingArrivalRate:
			if first.MaxVUs+second.MaxVUs != original.MaxVUs || first.StartRatePerSecond != original.StartRatePerSecond || second.StartRatePerSecond != original.StartRatePerSecond || first.TargetRatePerSecond != original.TargetRatePerSecond || second.TargetRatePerSecond != original.TargetRatePerSecond {
				t.Fatalf("ramping arrival partition changed total")
			}
		}
		if original.Model == WorkloadConstantArrivalRate || original.Model == WorkloadRampingArrivalRate {
			for _, elapsed := range []time.Duration{0, 25 * time.Millisecond, 75 * time.Millisecond, 100 * time.Millisecond} {
				globalOffers := (&engine{plan: source}).expectedOffers(stageIndex, original, elapsed)
				workerOffers := (&engine{plan: shards[0]}).expectedOffers(stageIndex, first, elapsed) + (&engine{plan: shards[1]}).expectedOffers(stageIndex, second, elapsed)
				if workerOffers != globalOffers {
					t.Fatalf("stage %d offer partition at %s: workers=%d global=%d", stageIndex, elapsed, workerOffers, globalOffers)
				}
			}
		}
	}
	tampered := shards[0]
	tampered.Shard.StageVUProfiles[1].TargetVUs++
	if err := ValidatePlan(tampered); !errors.Is(err, ErrInvalidPlan) {
		t.Fatalf("tampered global VU profile should fail validation, got %v", err)
	}
	source.Setup = []Step{{ID: "setup", Request: Request{Method: http.MethodGet, URL: "https://example.test"}}}
	if _, err := ShardPlans(source, 2, "lifecycle"); !errors.Is(err, ErrDistributedLifecycle) {
		t.Fatalf("distributed lifecycle should require coordinator, got %v", err)
	}
	source.Setup = nil
	source.Workload.Stages[0].VUs = 1
	if _, err := ShardPlans(source, 2, "capacity"); !errors.Is(err, ErrInsufficientShardCapacity) {
		t.Fatalf("insufficient shard capacity should fail, got %v", err)
	}
}

func TestShardValidationPartitionsDurationArrivalBudget(t *testing.T) {
	source := basePlan("https://example.test")
	source.Workload.Stages[0] = Stage{
		Model: WorkloadConstantArrivalRate, DurationMS: 100_000,
		RatePerSecond: 100_000, MaxVUs: 2,
	}
	shards, err := ShardPlans(source, 2, "arrival-budget")
	if err != nil {
		t.Fatalf("globally bounded arrival plan was not shardable: %v", err)
	}
	for index, shard := range shards {
		if err := ValidatePlan(shard); err != nil {
			t.Fatalf("worker %d plan failed its partitioned budget: %v", index, err)
		}
	}
	var counter atomic.Uint64
	if _, ok := claim(&counter, 0); ok || counter.Load() != 0 {
		t.Fatalf("zero-sized worker budget admitted an iteration: counter=%d", counter.Load())
	}
}

func TestShardStageRemaindersRespectRunGlobalIterationBudget(t *testing.T) {
	source := basePlan("https://example.test")
	source.Workload.Stages = []Stage{
		{Name: "odd", Model: WorkloadConstantVUs, VUs: 2, Iterations: 5_000_001},
		{Name: "remainder", Model: WorkloadConstantVUs, VUs: 2, Iterations: 4_999_999},
	}
	shards, err := ShardPlans(source, 2, "global-remainder-budget")
	if err != nil {
		t.Fatal(err)
	}
	for index, shard := range shards {
		var total int64
		for _, stage := range shard.Workload.Stages {
			total += stage.Iterations
		}
		if total != DefaultLimits().MaxIterations/2 {
			t.Fatalf("worker %d iteration budget = %d, want %d", index, total, DefaultLimits().MaxIterations/2)
		}
	}
}

func TestShardStageIterationOffsetsRejectUnsafeIntegerRanges(t *testing.T) {
	source := basePlan("https://example.test")
	source.Workload.Stages = []Stage{
		{Name: "first", Model: WorkloadConstantVUs, VUs: 1, Iterations: 1},
		{Name: "second", Model: WorkloadConstantVUs, VUs: 1, Iterations: 1},
	}
	shards, err := ShardPlans(source, 1, "offset-range-validation")
	if err != nil {
		t.Fatal(err)
	}
	withOffset := func(offset uint64) Plan {
		candidate, cloneErr := clonePlan(shards[0])
		if cloneErr != nil {
			t.Fatal(cloneErr)
		}
		candidate.Shard.StageIterationOffsets[1] = offset
		candidate.Shard.ExecutionFingerprint, cloneErr = executionFingerprintNormalized(candidate)
		if cloneErr != nil {
			t.Fatal(cloneErr)
		}
		return candidate
	}

	maxDefaultOffset := uint64(maxJSONSafeInteger - defaultMaxIterations)
	if err := ValidatePlan(withOffset(maxDefaultOffset)); err != nil {
		t.Fatalf("largest offset with a full execution range was rejected: %v", err)
	}
	for name, offset := range map[string]uint64{
		"execution range exceeds JSON-safe maximum": maxDefaultOffset + 1,
		"uint64 to int64 wrap":                      math.MaxUint64,
	} {
		t.Run(name, func(t *testing.T) {
			if err := ValidatePlan(withOffset(offset)); !errors.Is(err, ErrInvalidPlan) {
				t.Fatalf("unsafe offset %d was accepted: %v", offset, err)
			}
		})
	}
	if err := validatePlan(withOffset(1), Limits{MaxIterations: maxJSONSafeInteger + 1}); !errors.Is(err, ErrInvalidPlan) {
		t.Fatalf("non-JSON-safe custom iteration limit was accepted: %v", err)
	}
}

func TestShardPlansApplyMemoryAdmissionPerWorker(t *testing.T) {
	source := basePlan("https://example.test")
	source.Workload.Stages[0] = Stage{Model: WorkloadConstantVUs, VUs: 100, Iterations: 100}
	source.Transport.ResponseBodyLimitBytes = 1 << 20
	if err := ValidatePlan(source); !errors.Is(err, ErrInvalidPlan) || !strings.Contains(err.Error(), "estimated peak memory") {
		t.Fatalf("aggregate source should exceed one process: %v", err)
	}
	shards, err := ShardPlans(source, 4, "distributed-memory")
	if err != nil {
		t.Fatalf("safe worker shards were rejected: %v", err)
	}
	for index, shard := range shards {
		if shard.Workload.Stages[0].VUs != 25 {
			t.Fatalf("worker %d VUs = %d", index, shard.Workload.Stages[0].VUs)
		}
		if err := ValidatePlan(shard); err != nil {
			t.Fatalf("worker %d validation: %v", index, err)
		}
	}
}
