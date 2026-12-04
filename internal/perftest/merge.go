package perftest

import (
	"container/heap"
	"errors"
	"fmt"
	"math"
	"reflect"
	"sort"
	"time"
)

const (
	maxMergedMetricGroups     = 4096
	maxWorkerHistogramBuckets = histogramBuckets
)

var (
	ErrInvalidWorkerReport = errors.New("performance worker report is invalid")
	ErrIncompleteWorkerSet = errors.New("performance worker report set is incomplete")
	ErrIncompatibleReports = errors.New("performance worker reports are incompatible")
	ErrMetricOverflow      = errors.New("performance metric counter overflow")
)

type MergeOptions struct {
	AllowPartial              bool   `json:"allowPartial,omitempty"`
	MaxSamples                int    `json:"maxSamples,omitempty"`
	MaxTimeBuckets            int    `json:"maxTimeBuckets,omitempty"`
	ExpectedGroupID           string `json:"expectedGroupId,omitempty"`
	ExpectedSourceFingerprint string `json:"expectedSourceFingerprint,omitempty"`
}

type WorkerResult struct {
	Index      int        `json:"index"`
	RunID      RunID      `json:"runId"`
	Status     RunStatus  `json:"status"`
	StartedAt  time.Time  `json:"startedAt"`
	FinishedAt *time.Time `json:"finishedAt,omitempty"`
	DurationMS int64      `json:"durationMs"`
	Error      string     `json:"error,omitempty"`
}

// AggregateReport is the safe merge result for locally obtained worker
// reports. It deliberately does not claim to be a source Report: partitioned
// worker plans cannot reconstruct coordinator-owned lifecycle configuration.
type AggregateReport struct {
	Snapshot
	GroupID                     string         `json:"groupId"`
	Partial                     bool           `json:"partial,omitempty"`
	ConcurrencyPeaksUpperBounds bool           `json:"concurrencyPeaksUpperBounds"`
	Workers                     []WorkerResult `json:"workers"`
}

// MergeReports validates shard identity, uniqueness, completeness, execution
// fingerprints, bounded cardinality, and mergeable histograms before combining
// worker reports. It performs no remote communication.
func MergeReports(reports []Report, options MergeOptions) (AggregateReport, error) {
	if len(reports) == 0 {
		return AggregateReport{}, fmt.Errorf("%w: no reports", ErrInvalidWorkerReport)
	}
	if options.MaxSamples == 0 {
		options.MaxSamples = DefaultLimits().MaxSamples
	}
	if options.MaxTimeBuckets == 0 {
		options.MaxTimeBuckets = DefaultLimits().MaxTimeBuckets
	}
	if options.MaxSamples < 0 || options.MaxSamples > 100_000 || options.MaxTimeBuckets < 1 || options.MaxTimeBuckets > 100_000 {
		return AggregateReport{}, fmt.Errorf("%w: merge limits are out of range", ErrInvalidWorkerReport)
	}
	firstShard := reports[0].Plan.Shard
	if firstShard == nil {
		return AggregateReport{}, fmt.Errorf("%w: report has no shard metadata", ErrInvalidWorkerReport)
	}
	if firstShard.Count < 1 || firstShard.Count > MaxWorkerShards || !validGroupID(firstShard.GroupID) || !validFingerprint(firstShard.SourceFingerprint) {
		return AggregateReport{}, fmt.Errorf("%w: source shard metadata is invalid", ErrInvalidWorkerReport)
	}
	if options.ExpectedGroupID != "" && options.ExpectedGroupID != firstShard.GroupID {
		return AggregateReport{}, fmt.Errorf("%w: group id does not match coordinator expectation", ErrIncompatibleReports)
	}
	if options.ExpectedSourceFingerprint != "" && options.ExpectedSourceFingerprint != firstShard.SourceFingerprint {
		return AggregateReport{}, fmt.Errorf("%w: source fingerprint does not match coordinator expectation", ErrIncompatibleReports)
	}
	if len(reports) > firstShard.Count {
		return AggregateReport{}, fmt.Errorf("%w: received more reports than shards", ErrInvalidWorkerReport)
	}

	seenIndexes := make(map[int]struct{}, len(reports))
	seenRuns := make(map[RunID]struct{}, len(reports))
	workers := make([]WorkerResult, 0, len(reports))
	workerLimits := DefaultLimits()
	for i := range reports {
		report := &reports[i]
		shard := report.Plan.Shard
		if shard == nil || shard.GroupID != firstShard.GroupID || shard.Count != firstShard.Count || shard.SourceFingerprint != firstShard.SourceFingerprint || report.Plan.Version != reports[0].Plan.Version {
			return AggregateReport{}, fmt.Errorf("%w: shard identity mismatch", ErrIncompatibleReports)
		}
		if shard.Index < 0 || shard.Index >= shard.Count || !validFingerprint(shard.ExecutionFingerprint) || report.ExecutionFingerprint != shard.ExecutionFingerprint || report.Fingerprint != shard.SourceFingerprint {
			return AggregateReport{}, fmt.Errorf("%w: worker %d fingerprint mismatch", ErrInvalidWorkerReport, shard.Index)
		}
		if _, exists := seenIndexes[shard.Index]; exists {
			return AggregateReport{}, fmt.Errorf("%w: duplicate worker index %d", ErrInvalidWorkerReport, shard.Index)
		}
		if _, exists := seenRuns[report.RunID]; exists {
			return AggregateReport{}, fmt.Errorf("%w: duplicate run id", ErrInvalidWorkerReport)
		}
		if report.Status != StatusCompleted && report.Status != StatusCanceled && report.Status != StatusFailed {
			return AggregateReport{}, fmt.Errorf("%w: worker %d is not terminal", ErrInvalidWorkerReport, shard.Index)
		}
		if report.RunID == "" || report.FinishedAt == nil || report.FinishedAt.Before(report.StartedAt) {
			return AggregateReport{}, fmt.Errorf("%w: worker %d run identity or time range is invalid", ErrInvalidWorkerReport, shard.Index)
		}
		if len(report.Buckets) > workerLimits.MaxTimeBuckets || len(report.Samples) > workerLimits.MaxSamples {
			return AggregateReport{}, fmt.Errorf("%w: worker %d detail cardinality exceeds canonical limits", ErrInvalidWorkerReport, shard.Index)
		}
		if !reflect.DeepEqual(report.Plan.Thresholds, reports[0].Plan.Thresholds) {
			return AggregateReport{}, fmt.Errorf("%w: threshold definitions differ", ErrIncompatibleReports)
		}
		seenIndexes[shard.Index] = struct{}{}
		seenRuns[report.RunID] = struct{}{}
		workers = append(workers, WorkerResult{Index: shard.Index, RunID: report.RunID, Status: report.Status, StartedAt: report.StartedAt, FinishedAt: report.FinishedAt, DurationMS: report.DurationMS, Error: report.Error})
	}
	partial := len(reports) != firstShard.Count
	if partial && !options.AllowPartial {
		return AggregateReport{}, fmt.Errorf("%w: got %d of %d workers", ErrIncompleteWorkerSet, len(reports), firstShard.Count)
	}
	sort.Slice(workers, func(i, j int) bool { return workers[i].Index < workers[j].Index })

	started, finished := mergedTimes(reports)
	elapsed := finished.Sub(started).Milliseconds()
	metrics, err := mergeMetrics(reports, elapsed)
	if err != nil {
		return AggregateReport{}, err
	}
	buckets, bucketsTruncated, err := mergeTimeBuckets(reports, options.MaxTimeBuckets)
	if err != nil {
		return AggregateReport{}, err
	}
	samples, samplesTruncated, err := mergeSamples(reports, options.MaxSamples)
	if err != nil {
		return AggregateReport{}, err
	}
	generator, err := mergeGeneratorTelemetry(reports)
	if err != nil {
		return AggregateReport{}, err
	}
	status := mergedStatus(reports, partial)
	snapshot := Snapshot{
		RunID:            RunID(firstShard.GroupID),
		Status:           status,
		Name:             reports[0].Name,
		Fingerprint:      firstShard.SourceFingerprint,
		StartedAt:        started,
		FinishedAt:       &finished,
		ElapsedMS:        elapsed,
		Metrics:          metrics,
		Buckets:          buckets,
		Samples:          samples,
		SamplesTruncated: samplesTruncated,
		Generator:        generator,
	}
	if bucketsTruncated {
		markTruncated(&snapshot, "merged_time_buckets")
	}
	if len(reports) > 1 && hasMetricBreakdowns(metrics) {
		markTruncated(&snapshot, "distributed_breakdown_percentile_resolution")
	}
	for _, report := range reports {
		if !report.DetailsTruncated {
			continue
		}
		if len(report.TruncatedDetails) == 0 {
			markTruncated(&snapshot, "worker_details")
			continue
		}
		for _, detail := range report.TruncatedDetails {
			markTruncated(&snapshot, detail)
		}
	}
	snapshot.Thresholds = evaluateThresholds(reports[0].Plan.Thresholds, metrics, elapsed)
	if status == StatusFailed || status == StatusCanceled || status == StatusPartial {
		snapshot.Error = "one or more worker shards did not complete successfully"
	}
	return AggregateReport{Snapshot: snapshot, GroupID: firstShard.GroupID, Partial: partial, ConcurrencyPeaksUpperBounds: true, Workers: workers}, nil
}

func mergedStatus(reports []Report, partial bool) RunStatus {
	if partial {
		return StatusPartial
	}
	status := StatusCompleted
	for _, report := range reports {
		if report.Status == StatusFailed {
			return StatusFailed
		}
		if report.Status == StatusCanceled {
			status = StatusCanceled
		}
	}
	return status
}

func mergedTimes(reports []Report) (time.Time, time.Time) {
	started := reports[0].StartedAt
	finished := *reports[0].FinishedAt
	for i := 1; i < len(reports); i++ {
		if reports[i].StartedAt.Before(started) {
			started = reports[i].StartedAt
		}
		if reports[i].FinishedAt.After(finished) {
			finished = *reports[i].FinishedAt
		}
	}
	return started, finished
}

func mergeMetrics(reports []Report, aggregateDurationMS int64) (MetricsSnapshot, error) {
	var out MetricsSnapshot
	for _, report := range reports {
		value := report.Metrics
		if err := validateIterationCounters(
			value.OfferedIterations,
			value.StartedIterations,
			value.CompletedIterations,
			value.DroppedIterations,
			value.SuccessfulIterations,
			value.FailedIterations,
			true,
		); err != nil {
			return MetricsSnapshot{}, err
		}
		for _, pair := range []struct {
			dst *uint64
			src uint64
		}{
			{&out.OfferedIterations, value.OfferedIterations}, {&out.StartedIterations, value.StartedIterations},
			{&out.CompletedIterations, value.CompletedIterations}, {&out.DroppedIterations, value.DroppedIterations},
			{&out.SuccessfulIterations, value.SuccessfulIterations}, {&out.FailedIterations, value.FailedIterations},
			{&out.MaxActiveVUs, value.MaxActiveVUs}, {&out.MaxInFlightRequests, value.MaxInFlightRequests},
		} {
			if err := checkedAdd(pair.dst, pair.src); err != nil {
				return MetricsSnapshot{}, err
			}
		}
		var err error
		if out.SchedulingDelay, err = mergeLatency(out.SchedulingDelay, value.SchedulingDelay); err != nil {
			return MetricsSnapshot{}, err
		}
		if out.Timings, err = mergeTimingStats(out.Timings, value.Timings); err != nil {
			return MetricsSnapshot{}, err
		}
		if out.Lifecycle.Setup, err = mergeMetricGroup(out.Lifecycle.Setup, value.Lifecycle.Setup); err != nil {
			return MetricsSnapshot{}, err
		}
		if out.Lifecycle.Teardown, err = mergeMetricGroup(out.Lifecycle.Teardown, value.Lifecycle.Teardown); err != nil {
			return MetricsSnapshot{}, err
		}
		if out.Requests, err = mergeMetricGroup(out.Requests, value.Requests); err != nil {
			return MetricsSnapshot{}, err
		}
		if out.ByStatus, err = mergeMetricMap(out.ByStatus, value.ByStatus); err != nil {
			return MetricsSnapshot{}, err
		}
		if out.ByError, err = mergeMetricMap(out.ByError, value.ByError); err != nil {
			return MetricsSnapshot{}, err
		}
		if out.ByStep, err = mergeMetricMap(out.ByStep, value.ByStep); err != nil {
			return MetricsSnapshot{}, err
		}
		if out.ByStage, err = mergeMetricMap(out.ByStage, value.ByStage); err != nil {
			return MetricsSnapshot{}, err
		}
		if out.ByTag, err = mergeMetricMap(out.ByTag, value.ByTag); err != nil {
			return MetricsSnapshot{}, err
		}
	}
	out.LoadDurationMS = aggregateDurationMS
	// Worker offer windows are local durations and cannot be added or reduced
	// with max once workers start at different times. Normalize every aggregate
	// rate to the same coordinator-visible wall window instead.
	out.OfferDurationMS = aggregateDurationMS
	if aggregateDurationMS > 0 {
		seconds := float64(aggregateDurationMS) / 1000
		out.OfferedRate = float64(out.OfferedIterations) / seconds
		out.AchievedRate = float64(out.CompletedIterations) / seconds
		out.RequestRate = float64(out.Requests.Requests) / seconds
	}
	return out, nil
}

func mergeMetricMap(out map[string]MetricGroup, source map[string]MetricGroup) (map[string]MetricGroup, error) {
	if len(source) == 0 {
		return out, nil
	}
	if len(source) > maxMergedMetricGroups {
		return nil, fmt.Errorf("%w: metric group cardinality exceeds %d", ErrInvalidWorkerReport, maxMergedMetricGroups)
	}
	if out == nil {
		out = make(map[string]MetricGroup, len(source))
	}
	newKeys := 0
	for key := range source {
		if _, exists := out[key]; !exists {
			newKeys++
		}
	}
	if len(out)+newKeys > maxMergedMetricGroups {
		return nil, fmt.Errorf("%w: metric group cardinality exceeds %d", ErrInvalidWorkerReport, maxMergedMetricGroups)
	}
	for key, value := range source {
		merged, err := mergeMetricGroup(out[key], value)
		if err != nil {
			return nil, err
		}
		out[key] = merged
	}
	return out, nil
}

func mergeMetricGroup(out, value MetricGroup) (MetricGroup, error) {
	if err := validateMetricGroup(value); err != nil {
		return MetricGroup{}, err
	}
	for _, pair := range []struct {
		dst *uint64
		src uint64
	}{
		{&out.Requests, value.Requests}, {&out.WireRequests, value.WireRequests}, {&out.ReusedConnections, value.ReusedConnections},
		{&out.Successful, value.Successful}, {&out.Failed, value.Failed}, {&out.Checks, value.Checks},
		{&out.FailedChecks, value.FailedChecks}, {&out.BytesSent, value.BytesSent}, {&out.BytesReceived, value.BytesReceived},
	} {
		if err := checkedAdd(pair.dst, pair.src); err != nil {
			return MetricGroup{}, err
		}
	}
	var err error
	if out.Latency.All, err = mergeLatency(out.Latency.All, value.Latency.All); err != nil {
		return MetricGroup{}, err
	}
	if out.Latency.Success, err = mergeLatency(out.Latency.Success, value.Latency.Success); err != nil {
		return MetricGroup{}, err
	}
	if out.Latency.Failure, err = mergeLatency(out.Latency.Failure, value.Latency.Failure); err != nil {
		return MetricGroup{}, err
	}
	return out, nil
}

func validateMetricGroup(value MetricGroup) error {
	if value.Successful > math.MaxUint64-value.Failed || value.Successful+value.Failed != value.Requests ||
		value.FailedChecks > value.Checks || value.ReusedConnections > value.WireRequests ||
		value.Latency.All.Count != value.Requests || value.Latency.Success.Count != value.Successful || value.Latency.Failure.Count != value.Failed {
		return fmt.Errorf("%w: metric group counters are inconsistent", ErrInvalidWorkerReport)
	}
	return nil
}

func mergeTimingStats(out, value RequestTimingStats) (RequestTimingStats, error) {
	pairs := []struct {
		dst *LatencyStats
		src LatencyStats
	}{
		{&out.DNS, value.DNS}, {&out.Connect, value.Connect}, {&out.TLS, value.TLS},
		{&out.Write, value.Write}, {&out.TTFB, value.TTFB}, {&out.Download, value.Download},
	}
	for _, pair := range pairs {
		merged, err := mergeLatency(*pair.dst, pair.src)
		if err != nil {
			return RequestTimingStats{}, err
		}
		*pair.dst = merged
	}
	return out, nil
}

func mergeLatency(out, value LatencyStats) (LatencyStats, error) {
	if err := validateLatencyForMerge(value); err != nil {
		return LatencyStats{}, err
	}
	if value.Count == 0 {
		return out, nil
	}
	if out.Count > 0 && len(out.Buckets) == 0 {
		return LatencyStats{}, fmt.Errorf("%w: accumulated latency histogram buckets are missing", ErrIncompatibleReports)
	}
	if out.Count == 0 {
		value.Buckets = append([]HistogramBucket(nil), value.Buckets...)
		return value, nil
	}
	oldCount := out.Count
	if err := checkedAdd(&out.Count, value.Count); err != nil {
		return LatencyStats{}, err
	}
	if oldCount == 0 || value.MinMS < out.MinMS {
		out.MinMS = value.MinMS
	}
	out.MaxMS = math.Max(out.MaxMS, value.MaxMS)
	out.MeanMS = (out.MeanMS*float64(oldCount) + value.MeanMS*float64(value.Count)) / float64(out.Count)
	if math.IsNaN(out.MeanMS) || math.IsInf(out.MeanMS, 0) {
		return LatencyStats{}, fmt.Errorf("%w: non-finite latency", ErrInvalidWorkerReport)
	}
	var err error
	out.Buckets, err = mergeCanonicalHistogramBuckets(out.Buckets, value.Buckets)
	if err != nil {
		return LatencyStats{}, err
	}
	out.P50MS = bucketQuantile(out, .50)
	out.P90MS = bucketQuantile(out, .90)
	out.P95MS = bucketQuantile(out, .95)
	out.P99MS = bucketQuantile(out, .99)
	return out, nil
}

func validateLatencyForMerge(value LatencyStats) error {
	if value.Count == 0 {
		if len(value.Buckets) > 0 {
			return fmt.Errorf("%w: empty latency contains buckets", ErrInvalidWorkerReport)
		}
		return nil
	}
	if !finiteNonNegative(value.MinMS) || !finiteNonNegative(value.MaxMS) || !finiteNonNegative(value.MeanMS) || value.MaxMS < value.MinMS || value.MeanMS < value.MinMS || value.MeanMS > value.MaxMS ||
		!validReportedQuantile(value.P50MS, value) || !validReportedQuantile(value.P90MS, value) || !validReportedQuantile(value.P95MS, value) || !validReportedQuantile(value.P99MS, value) {
		return fmt.Errorf("%w: latency values are invalid", ErrInvalidWorkerReport)
	}
	if len(value.Buckets) == 0 {
		return fmt.Errorf("%w: latency histogram buckets are missing", ErrIncompatibleReports)
	}
	if len(value.Buckets) > maxWorkerHistogramBuckets {
		return fmt.Errorf("%w: latency histogram exceeds %d canonical buckets", ErrInvalidWorkerReport, maxWorkerHistogramBuckets)
	}
	var total uint64
	previous := -1.0
	for _, bucket := range value.Buckets {
		if bucket.Count == 0 || !finiteNonNegative(bucket.UpperBoundMS) || bucket.UpperBoundMS <= previous || !canonicalHistogramBound(bucket.UpperBoundMS) {
			return fmt.Errorf("%w: latency histogram geometry is invalid", ErrInvalidWorkerReport)
		}
		if err := checkedAdd(&total, bucket.Count); err != nil {
			return err
		}
		previous = bucket.UpperBoundMS
	}
	if total != value.Count {
		return fmt.Errorf("%w: latency histogram count mismatch", ErrInvalidWorkerReport)
	}
	if value.Buckets[0].UpperBoundMS < value.MinMS || value.Buckets[len(value.Buckets)-1].UpperBoundMS < value.MaxMS {
		return fmt.Errorf("%w: latency histogram does not cover its reported range", ErrInvalidWorkerReport)
	}
	return nil
}

func canonicalHistogramBound(value float64) bool {
	index := sort.Search(histogramBuckets, func(index int) bool { return histogramBound(index) >= value })
	return index < histogramBuckets && histogramBound(index) == value
}

func mergeCanonicalHistogramBuckets(left, right []HistogramBucket) ([]HistogramBucket, error) {
	merged := make([]HistogramBucket, 0, min(histogramBuckets, len(left)+len(right)))
	for leftIndex, rightIndex := 0, 0; leftIndex < len(left) || rightIndex < len(right); {
		switch {
		case rightIndex >= len(right) || leftIndex < len(left) && left[leftIndex].UpperBoundMS < right[rightIndex].UpperBoundMS:
			merged = append(merged, left[leftIndex])
			leftIndex++
		case leftIndex >= len(left) || right[rightIndex].UpperBoundMS < left[leftIndex].UpperBoundMS:
			merged = append(merged, right[rightIndex])
			rightIndex++
		default:
			bucket := left[leftIndex]
			if err := checkedAdd(&bucket.Count, right[rightIndex].Count); err != nil {
				return nil, err
			}
			merged = append(merged, bucket)
			leftIndex++
			rightIndex++
		}
	}
	if len(merged) > histogramBuckets {
		return nil, fmt.Errorf("%w: merged latency histogram exceeds canonical geometry", ErrInvalidWorkerReport)
	}
	return merged, nil
}

func validReportedQuantile(value float64, stats LatencyStats) bool {
	return finiteNonNegative(value) && value >= stats.MinMS && value <= stats.MaxMS
}

func finiteNonNegative(value float64) bool {
	return value >= 0 && !math.IsNaN(value) && !math.IsInf(value, 0)
}

func bucketQuantile(stats LatencyStats, quantile float64) float64 {
	target := uint64(math.Ceil(float64(stats.Count) * quantile))
	var seen, previous uint64
	for index, bucket := range stats.Buckets {
		seen += bucket.Count
		if seen >= target {
			lower := stats.MinMS
			if index > 0 {
				lower = math.Max(lower, stats.Buckets[index-1].UpperBoundMS)
			}
			upper := math.Min(bucket.UpperBoundMS, stats.MaxMS)
			if bucket.Count == 0 || upper <= lower {
				return upper
			}
			fraction := (float64(target-previous) - .5) / float64(bucket.Count)
			fraction = math.Max(0, math.Min(1, fraction))
			if lower > 0 {
				return lower * math.Pow(upper/lower, fraction)
			}
			return lower + (upper-lower)*fraction
		}
		previous = seen
	}
	return stats.MaxMS
}

type timeBucketMergeCursor struct {
	report int
	detail int
	worker int
}

type timeBucketMergeHeap struct {
	reports []Report
	items   []*timeBucketMergeCursor
}

func (h timeBucketMergeHeap) Len() int { return len(h.items) }
func (h timeBucketMergeHeap) Less(i, j int) bool {
	left, right := h.items[i], h.items[j]
	leftStart := h.reports[left.report].Buckets[left.detail].StartUnixMS
	rightStart := h.reports[right.report].Buckets[right.detail].StartUnixMS
	if leftStart != rightStart {
		return leftStart < rightStart
	}
	if left.worker != right.worker {
		return left.worker < right.worker
	}
	return left.report < right.report
}
func (h timeBucketMergeHeap) Swap(i, j int) { h.items[i], h.items[j] = h.items[j], h.items[i] }
func (h *timeBucketMergeHeap) Push(value any) {
	h.items = append(h.items, value.(*timeBucketMergeCursor))
}
func (h *timeBucketMergeHeap) Pop() any {
	last := len(h.items) - 1
	value := h.items[last]
	h.items[last] = nil
	h.items = h.items[:last]
	return value
}

type latencyMergeSummary struct {
	count uint64
	mean  float64
}

func (s *latencyMergeSummary) add(value LatencyStats) error {
	if err := validateLatencyForMerge(value); err != nil {
		return err
	}
	if value.Count == 0 {
		return nil
	}
	if s.count == 0 {
		s.count = value.Count
		s.mean = value.MeanMS
		return nil
	}
	oldCount := s.count
	if err := checkedAdd(&s.count, value.Count); err != nil {
		return err
	}
	s.mean = (s.mean*float64(oldCount) + value.MeanMS*float64(value.Count)) / float64(s.count)
	if math.IsNaN(s.mean) || math.IsInf(s.mean, 0) {
		return fmt.Errorf("%w: non-finite latency", ErrInvalidWorkerReport)
	}
	return nil
}

type metricGroupMergeValidator struct {
	value                 MetricGroup
	all, success, failure latencyMergeSummary
}

func (v *metricGroupMergeValidator) add(value MetricGroup) error {
	if err := validateMetricGroup(value); err != nil {
		return err
	}
	for _, pair := range []struct {
		dst *uint64
		src uint64
	}{
		{&v.value.Requests, value.Requests}, {&v.value.WireRequests, value.WireRequests},
		{&v.value.ReusedConnections, value.ReusedConnections}, {&v.value.Successful, value.Successful},
		{&v.value.Failed, value.Failed}, {&v.value.Checks, value.Checks},
		{&v.value.FailedChecks, value.FailedChecks}, {&v.value.BytesSent, value.BytesSent},
		{&v.value.BytesReceived, value.BytesReceived},
	} {
		if err := checkedAdd(pair.dst, pair.src); err != nil {
			return err
		}
	}
	for _, pair := range []struct {
		dst *latencyMergeSummary
		src LatencyStats
	}{
		{&v.all, value.Latency.All}, {&v.success, value.Latency.Success}, {&v.failure, value.Latency.Failure},
	} {
		if err := pair.dst.add(pair.src); err != nil {
			return err
		}
	}
	return nil
}

type timeBucketMergeValidator struct {
	offered, started, completed, dropped, successful, failed uint64
	requests                                                 metricGroupMergeValidator
}

func (v *timeBucketMergeValidator) add(bucket TimeBucket) error {
	// Offers and starts/drops share one timestamp, as do completions and
	// their success/failure outcome. A completion can legitimately land in a
	// later bucket, so completed <= started is not required per bucket.
	if err := validateIterationCounters(
		bucket.OfferedIterations,
		bucket.StartedIterations,
		bucket.CompletedIterations,
		bucket.DroppedIterations,
		bucket.SuccessfulIterations,
		bucket.FailedIterations,
		false,
	); err != nil {
		return err
	}
	for _, pair := range []struct {
		dst *uint64
		src uint64
	}{
		{&v.offered, bucket.OfferedIterations}, {&v.started, bucket.StartedIterations},
		{&v.completed, bucket.CompletedIterations}, {&v.dropped, bucket.DroppedIterations},
		{&v.successful, bucket.SuccessfulIterations}, {&v.failed, bucket.FailedIterations},
	} {
		if err := checkedAdd(pair.dst, pair.src); err != nil {
			return err
		}
	}
	return v.requests.add(bucket.Requests)
}

func mergeWorkerIndex(report Report, fallback int) int {
	if report.Plan.Shard != nil {
		return report.Plan.Shard.Index
	}
	return fallback
}

func validateTimeBucketMergeInput(reports []Report) error {
	var width int64
	for reportIndex := range reports {
		buckets := reports[reportIndex].Buckets
		for detailIndex, bucket := range buckets {
			if bucket.WidthMS <= 0 {
				return fmt.Errorf("%w: worker %d time bucket width is invalid", ErrInvalidWorkerReport, mergeWorkerIndex(reports[reportIndex], reportIndex))
			}
			if width != 0 && width != bucket.WidthMS {
				return fmt.Errorf("%w: time bucket widths differ", ErrIncompatibleReports)
			}
			width = bucket.WidthMS
			if detailIndex > 0 && bucket.StartUnixMS <= buckets[detailIndex-1].StartUnixMS {
				return fmt.Errorf("%w: worker %d time buckets are not strictly ordered", ErrInvalidWorkerReport, mergeWorkerIndex(reports[reportIndex], reportIndex))
			}
		}
	}
	return nil
}

func newTimeBucketMergeHeap(reports []Report) *timeBucketMergeHeap {
	h := &timeBucketMergeHeap{reports: reports, items: make([]*timeBucketMergeCursor, 0, len(reports))}
	for reportIndex := range reports {
		if len(reports[reportIndex].Buckets) == 0 {
			continue
		}
		h.items = append(h.items, &timeBucketMergeCursor{
			report: reportIndex,
			worker: mergeWorkerIndex(reports[reportIndex], reportIndex),
		})
	}
	heap.Init(h)
	return h
}

func advanceTimeBucketCursor(h *timeBucketMergeHeap) timeBucketMergeCursor {
	cursor := heap.Pop(h).(*timeBucketMergeCursor)
	consumed := *cursor
	cursor.detail++
	if cursor.detail < len(h.reports[cursor.report].Buckets) {
		heap.Push(h, cursor)
	}
	return consumed
}

// consumeTimeBucketGroup advances over one union timestamp. Validation and
// materialization are separate so the cardinality pass allocates no histogram
// slices for buckets that the output limit will later discard.
func consumeTimeBucketGroup(h *timeBucketMergeHeap, validate, materialize bool) (TimeBucket, error) {
	firstCursor := h.items[0]
	first := h.reports[firstCursor.report].Buckets[firstCursor.detail]
	start := first.StartUnixMS
	out := TimeBucket{StartUnixMS: start, WidthMS: first.WidthMS}
	var validator timeBucketMergeValidator
	for h.Len() > 0 {
		cursor := h.items[0]
		bucket := h.reports[cursor.report].Buckets[cursor.detail]
		if bucket.StartUnixMS != start {
			break
		}
		consumed := advanceTimeBucketCursor(h)
		bucket = h.reports[consumed.report].Buckets[consumed.detail]
		if validate {
			if err := validator.add(bucket); err != nil {
				return TimeBucket{}, err
			}
		}
		if materialize {
			for _, pair := range []struct {
				dst *uint64
				src uint64
			}{
				{&out.OfferedIterations, bucket.OfferedIterations}, {&out.StartedIterations, bucket.StartedIterations},
				{&out.CompletedIterations, bucket.CompletedIterations}, {&out.DroppedIterations, bucket.DroppedIterations},
				{&out.SuccessfulIterations, bucket.SuccessfulIterations}, {&out.FailedIterations, bucket.FailedIterations},
			} {
				if err := checkedAdd(pair.dst, pair.src); err != nil {
					return TimeBucket{}, err
				}
			}
			var err error
			out.Requests, err = mergeMetricGroup(out.Requests, bucket.Requests)
			if err != nil {
				return TimeBucket{}, err
			}
		}
	}
	return out, nil
}

func mergeTimeBuckets(reports []Report, limit int) ([]TimeBucket, bool, error) {
	if limit < 0 {
		return nil, false, fmt.Errorf("%w: time bucket merge limit is negative", ErrInvalidWorkerReport)
	}
	if err := validateTimeBucketMergeInput(reports); err != nil {
		return nil, false, err
	}
	firstPass := newTimeBucketMergeHeap(reports)
	unionCount := 0
	for firstPass.Len() > 0 {
		if _, err := consumeTimeBucketGroup(firstPass, true, false); err != nil {
			return nil, false, err
		}
		unionCount++
	}
	truncated := unionCount > limit
	outputCount := min(unionCount, limit)
	if outputCount == 0 {
		return nil, truncated, nil
	}

	out := make([]TimeBucket, outputCount)
	secondPass := newTimeBucketMergeHeap(reports)
	outputIndex := 0
	for unionIndex := 0; secondPass.Len() > 0; unionIndex++ {
		selected := unionCount <= limit || outputCount == 1 && unionIndex == 0
		if !selected && outputIndex < outputCount {
			selected = unionIndex == outputIndex*(unionCount-1)/(outputCount-1)
		}
		bucket, err := consumeTimeBucketGroup(secondPass, false, selected)
		if err != nil {
			return nil, false, err
		}
		if selected {
			out[outputIndex] = bucket
			outputIndex++
		}
	}
	return out, truncated, nil
}

func hasMetricBreakdowns(metrics MetricsSnapshot) bool {
	return len(metrics.ByStatus) > 0 || len(metrics.ByError) > 0 || len(metrics.ByStep) > 0 || len(metrics.ByStage) > 0 || len(metrics.ByTag) > 0
}

type sampleMergeCursor struct {
	report int
	detail int
	worker int
}

type sampleMergeHeap struct {
	reports []Report
	items   []*sampleMergeCursor
}

func (h sampleMergeHeap) Len() int { return len(h.items) }
func (h sampleMergeHeap) Less(i, j int) bool {
	left, right := h.items[i], h.items[j]
	leftSample := h.reports[left.report].Samples[left.detail]
	rightSample := h.reports[right.report].Samples[right.detail]
	if leftSample.StartedUnixMS != rightSample.StartedUnixMS {
		return leftSample.StartedUnixMS < rightSample.StartedUnixMS
	}
	if left.worker != right.worker {
		return left.worker < right.worker
	}
	if sampleIdentityLess(leftSample, rightSample) {
		return true
	}
	if sampleIdentityLess(rightSample, leftSample) {
		return false
	}
	return left.report < right.report
}
func (h sampleMergeHeap) Swap(i, j int)   { h.items[i], h.items[j] = h.items[j], h.items[i] }
func (h *sampleMergeHeap) Push(value any) { h.items = append(h.items, value.(*sampleMergeCursor)) }
func (h *sampleMergeHeap) Pop() any {
	last := len(h.items) - 1
	value := h.items[last]
	h.items[last] = nil
	h.items = h.items[:last]
	return value
}

func validateSampleMergeInput(reports []Report) (int, bool, error) {
	total := 0
	truncated := false
	for reportIndex := range reports {
		report := &reports[reportIndex]
		worker := mergeWorkerIndex(*report, reportIndex)
		truncated = truncated || report.SamplesTruncated
		if len(report.Samples) > math.MaxInt-total {
			return 0, false, fmt.Errorf("%w: merged sample cardinality overflows", ErrInvalidWorkerReport)
		}
		total += len(report.Samples)
		for detailIndex := range report.Samples {
			sample := report.Samples[detailIndex]
			if sample.WorkerIndex != nil {
				return 0, false, fmt.Errorf("%w: worker %d sample contains aggregate worker metadata", ErrInvalidWorkerReport, worker)
			}
			if detailIndex > 0 && !sampleReportLess(report.Samples[detailIndex-1], sample) {
				return 0, false, fmt.Errorf("%w: worker %d samples are not strictly ordered", ErrInvalidWorkerReport, worker)
			}
		}
	}
	return total, truncated, nil
}

func newSampleMergeHeap(reports []Report) *sampleMergeHeap {
	h := &sampleMergeHeap{reports: reports, items: make([]*sampleMergeCursor, 0, len(reports))}
	for reportIndex := range reports {
		if len(reports[reportIndex].Samples) == 0 {
			continue
		}
		h.items = append(h.items, &sampleMergeCursor{
			report: reportIndex,
			worker: mergeWorkerIndex(reports[reportIndex], reportIndex),
		})
	}
	heap.Init(h)
	return h
}

func mergeSamples(reports []Report, limit int) ([]Sample, bool, error) {
	if limit < 0 {
		return nil, false, fmt.Errorf("%w: sample merge limit is negative", ErrInvalidWorkerReport)
	}
	total, truncated, err := validateSampleMergeInput(reports)
	if err != nil {
		return nil, false, err
	}
	if total > limit {
		truncated = true
	}
	outputCount := min(total, limit)
	if outputCount == 0 {
		return nil, truncated, nil
	}
	out := make([]Sample, outputCount)
	workerIndexes := make([]int, len(reports))
	for reportIndex := range reports {
		workerIndexes[reportIndex] = mergeWorkerIndex(reports[reportIndex], reportIndex)
	}
	h := newSampleMergeHeap(reports)
	outputIndex := 0
	for mergedIndex := 0; h.Len() > 0; mergedIndex++ {
		cursor := heap.Pop(h).(*sampleMergeCursor)
		selected := total <= limit || outputCount == 1 && mergedIndex == 0
		if !selected && outputIndex < outputCount {
			selected = mergedIndex == outputIndex*(total-1)/(outputCount-1)
		}
		if selected {
			value := reports[cursor.report].Samples[cursor.detail]
			value.WorkerIndex = &workerIndexes[cursor.report]
			out[outputIndex] = value
			outputIndex++
		}
		cursor.detail++
		if cursor.detail < len(reports[cursor.report].Samples) {
			heap.Push(h, cursor)
		}
	}
	return out, truncated, nil
}

func mergeGeneratorTelemetry(reports []Report) (GeneratorTelemetry, error) {
	out := GeneratorTelemetry{Scope: "worker-process-sum", WorkerCount: len(reports)}
	for _, report := range reports {
		value := report.Generator
		out.CapturedUnixMS = max(out.CapturedUnixMS, value.CapturedUnixMS)
		for _, pair := range []struct {
			dst *uint64
			src uint64
		}{
			{&out.Goroutines, value.Goroutines}, {&out.HeapAllocBytes, value.HeapAllocBytes},
			{&out.HeapInUseBytes, value.HeapInUseBytes}, {&out.SysBytes, value.SysBytes},
		} {
			if err := checkedAdd(pair.dst, pair.src); err != nil {
				return GeneratorTelemetry{}, err
			}
		}
		if math.MaxUint32-out.NumGC >= value.NumGC {
			out.NumGC += value.NumGC
		} else {
			return GeneratorTelemetry{}, ErrMetricOverflow
		}
	}
	return out, nil
}

func checkedAdd(target *uint64, value uint64) error {
	if math.MaxUint64-*target < value {
		return ErrMetricOverflow
	}
	*target += value
	return nil
}

func validateIterationCounters(offered, started, completed, dropped, successful, failed uint64, enforceCompletionBound bool) error {
	if !counterSumMatches(successful, failed, completed) {
		return fmt.Errorf("%w: successful and failed iteration counters do not match completed iterations", ErrInvalidWorkerReport)
	}
	if !counterSumMatches(started, dropped, offered) {
		return fmt.Errorf("%w: started and dropped iteration counters do not match offered iterations", ErrInvalidWorkerReport)
	}
	if enforceCompletionBound && completed > started {
		return fmt.Errorf("%w: completed iterations exceed started iterations", ErrInvalidWorkerReport)
	}
	return nil
}

// counterSumMatches compares a+b with total without ever evaluating an
// overflowing unsigned addition.
func counterSumMatches(a, b, total uint64) bool {
	return a <= total && b == total-a
}
