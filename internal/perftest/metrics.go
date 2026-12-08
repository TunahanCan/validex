package perftest

import (
	"container/heap"
	"math"
	"sort"
	"strconv"
	"sync"
	"time"
)

const histogramBuckets = 256

const (
	maxLiveTimeBuckets = 60
	maxLiveSamples     = 50
)

type histogram struct {
	count         uint64
	sum, min, max float64
	buckets       [histogramBuckets]uint64
}

func histogramBound(i int) float64 { return 0.01 * math.Pow(1.12, float64(i)) }
func (h *histogram) add(ms float64) {
	if ms < 0 {
		ms = 0
	}
	h.count++
	h.sum += ms
	if h.count == 1 || ms < h.min {
		h.min = ms
	}
	if ms > h.max {
		h.max = ms
	}
	i := sort.Search(histogramBuckets, func(i int) bool { return histogramBound(i) >= ms })
	if i >= histogramBuckets {
		i = histogramBuckets - 1
	}
	h.buckets[i]++
}
func (h histogram) snapshot(includeBuckets ...bool) LatencyStats {
	stride := 0
	if len(includeBuckets) > 0 && includeBuckets[0] {
		stride = 1
	}
	return h.snapshotStride(stride)
}

// snapshotStride emits canonical groups of adjacent histogram bins. Every
// worker uses the same original-bin boundaries, so compact snapshots remain
// safely mergeable while breakdown and time-series payloads stay bounded.
func (h histogram) snapshotStride(stride int) LatencyStats {
	r := LatencyStats{Count: h.count, MinMS: h.min, MaxMS: h.max}
	if h.count == 0 {
		return r
	}
	r.MeanMS = h.sum / float64(h.count)
	quantile := func(q float64) float64 {
		target := uint64(math.Ceil(float64(h.count) * q))
		var n, previous uint64
		for i, c := range h.buckets {
			n += c
			if n >= target {
				upper := math.Min(histogramBound(i), h.max)
				lower := h.min
				if i > 0 {
					lower = math.Max(lower, histogramBound(i-1))
				}
				if c == 0 || upper <= lower {
					return upper
				}
				fraction := (float64(target-previous) - .5) / float64(c)
				fraction = math.Max(0, math.Min(1, fraction))
				if lower > 0 {
					return lower * math.Pow(upper/lower, fraction)
				}
				return lower + (upper-lower)*fraction
			}
			previous = n
		}
		return h.max
	}
	r.P50MS = quantile(.50)
	r.P90MS = quantile(.90)
	r.P95MS = quantile(.95)
	r.P99MS = quantile(.99)
	if stride > 0 {
		for start := 0; start < histogramBuckets; start += stride {
			end := min(start+stride, histogramBuckets) - 1
			var count uint64
			for index := start; index <= end; index++ {
				count += h.buckets[index]
			}
			if count > 0 {
				r.Buckets = append(r.Buckets, HistogramBucket{UpperBoundMS: histogramBound(end), Count: count})
			}
		}
	}
	return r
}

type groupAccumulator struct {
	requests, wireRequests, reusedConnections, successful, failed, checks, failedChecks, bytesSent, bytesReceived uint64
	all, success, failure                                                                                         histogram
}

func (g *groupAccumulator) add(r requestMetric) {
	g.requests++
	g.wireRequests += r.wireRequests
	g.reusedConnections += r.reusedConnections
	g.checks += r.checks
	g.failedChecks += r.failedChecks
	g.bytesSent += r.bytesSent
	g.bytesReceived += r.bytesReceived
	g.all.add(r.durationMS)
	if r.success {
		g.successful++
		g.success.add(r.durationMS)
	} else {
		g.failed++
		g.failure.add(r.durationMS)
	}
}
func (g groupAccumulator) snapshot(includeBuckets bool) MetricGroup {
	stride := 0
	if includeBuckets {
		stride = 1
	}
	return g.snapshotStride(stride)
}

func (g groupAccumulator) snapshotStride(stride int) MetricGroup {
	return MetricGroup{Requests: g.requests, WireRequests: g.wireRequests, ReusedConnections: g.reusedConnections, Successful: g.successful, Failed: g.failed, Checks: g.checks, FailedChecks: g.failedChecks, BytesSent: g.bytesSent, BytesReceived: g.bytesReceived, Latency: LatencySet{All: g.all.snapshotStride(stride), Success: g.success.snapshotStride(stride), Failure: g.failure.snapshotStride(stride)}}
}

type timingAccumulator struct{ dns, connect, tls, write, ttfb, download histogram }

func (t *timingAccumulator) add(v RequestTiming) {
	if v.DNSMS > 0 {
		t.dns.add(v.DNSMS)
	}
	if v.ConnectMS > 0 {
		t.connect.add(v.ConnectMS)
	}
	if v.TLSMS > 0 {
		t.tls.add(v.TLSMS)
	}
	if v.WriteMS > 0 {
		t.write.add(v.WriteMS)
	}
	if v.TTFBMS > 0 {
		t.ttfb.add(v.TTFBMS)
	}
	if v.DownloadMS > 0 {
		t.download.add(v.DownloadMS)
	}
}
func (t timingAccumulator) snapshot() RequestTimingStats {
	return t.snapshotWithBuckets(true)
}
func (t timingAccumulator) snapshotWithBuckets(includeBuckets bool) RequestTimingStats {
	return RequestTimingStats{DNS: t.dns.snapshot(includeBuckets), Connect: t.connect.snapshot(includeBuckets), TLS: t.tls.snapshot(includeBuckets), Write: t.write.snapshot(includeBuckets), TTFB: t.ttfb.snapshot(includeBuckets), Download: t.download.snapshot(includeBuckets)}
}

type bucketAccumulator struct {
	start                                                    int64
	offered, started, completed, dropped, successful, failed uint64
	requests                                                 groupAccumulator
}
type requestMetric struct {
	at                                             time.Time
	stepID                                         string
	stageIndex                                     int
	status                                         int
	errorCode                                      string
	lifecycle                                      string
	tags                                           map[string]string
	durationMS                                     float64
	timing                                         RequestTiming
	wireRequests, reusedConnections                uint64
	success                                        bool
	checks, failedChecks, bytesSent, bytesReceived uint64
	sample                                         Sample
}

type retainedSample struct {
	priority uint64
	sample   Sample
}

// sampleMaxHeap keeps the worst retained rank at index zero so a candidate can
// be accepted or rejected in O(1), with O(log K) replacement.
type sampleMaxHeap []retainedSample

func (h sampleMaxHeap) Len() int { return len(h) }
func (h sampleMaxHeap) Less(i, j int) bool {
	return sampleRankLess(h[j].priority, h[j].sample, h[i].priority, h[i].sample)
}
func (h sampleMaxHeap) Swap(i, j int) { h[i], h[j] = h[j], h[i] }
func (h *sampleMaxHeap) Push(value any) {
	*h = append(*h, value.(retainedSample))
}
func (h *sampleMaxHeap) Pop() any {
	old := *h
	last := old[len(old)-1]
	*h = old[:len(old)-1]
	return last
}

type collector struct {
	mu                                                                 sync.Mutex
	started                                                            time.Time
	loadStarted, loadFinished                                          time.Time
	stageStarted                                                       time.Time
	offerDuration                                                      time.Duration
	offerWindowClosed                                                  bool
	limits                                                             Limits
	offered, startedIterations, completed, dropped, successful, failed uint64
	requests                                                           groupAccumulator
	byStatus, byError, byStep, byStage, byTag                          map[string]*groupAccumulator
	buckets                                                            map[int64]*bucketAccumulator
	bucketOrder                                                        []int64
	bucketsTruncated                                                   bool
	samples                                                            sampleMaxHeap
	sampleSeen                                                         uint64
	sampleSeed                                                         uint64
	activeIterations, maxActiveIterations                              uint64
	inFlightRequests, maxInFlightRequests                              uint64
	schedulingDelay                                                    histogram
	timings                                                            timingAccumulator
	lifecycleSetup, lifecycleTeardown                                  groupAccumulator
	stage                                                              *StageProgress
}

func newCollector(started time.Time, limits Limits, seed int64) *collector {
	return &collector{started: started, limits: normalizedLimits(limits), sampleSeed: uint64(seed), byStatus: map[string]*groupAccumulator{}, byError: map[string]*groupAccumulator{}, byStep: map[string]*groupAccumulator{}, byStage: map[string]*groupAccumulator{}, byTag: map[string]*groupAccumulator{}, buckets: map[int64]*bucketAccumulator{}}
}
func (c *collector) bucketLocked(t time.Time) *bucketAccumulator {
	w := c.limits.TimeBucketWidthMS
	key := (t.UnixMilli() / w) * w
	if b := c.buckets[key]; b != nil {
		return b
	}
	b := &bucketAccumulator{start: key}
	c.buckets[key] = b
	c.bucketOrder = append(c.bucketOrder, key)
	sort.Slice(c.bucketOrder, func(i, j int) bool { return c.bucketOrder[i] < c.bucketOrder[j] })
	if len(c.bucketOrder) > c.limits.MaxTimeBuckets {
		old := c.bucketOrder[0]
		c.bucketOrder = c.bucketOrder[1:]
		delete(c.buckets, old)
		c.bucketsTruncated = true
	}
	return b
}
func (c *collector) offer(t time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.offered++
	c.bucketLocked(t).offered++
	if c.stage != nil {
		c.stage.Offered++
	}
}
func (c *collector) startIteration(t time.Time, schedulingDelay time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.startedIterations++
	c.activeIterations++
	if c.activeIterations > c.maxActiveIterations {
		c.maxActiveIterations = c.activeIterations
	}
	c.schedulingDelay.add(float64(schedulingDelay) / float64(time.Millisecond))
	c.bucketLocked(t).started++
}
func (c *collector) drop(t time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.dropped++
	c.bucketLocked(t).dropped++
	if c.stage != nil {
		c.stage.Dropped++
	}
}
func (c *collector) completeIteration(t time.Time, ok bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.completed++
	if c.activeIterations > 0 {
		c.activeIterations--
	}
	b := c.bucketLocked(t)
	b.completed++
	if ok {
		c.successful++
		b.successful++
	} else {
		c.failed++
		b.failed++
	}
	if c.stage != nil {
		c.stage.Completed++
	}
}
func (c *collector) beginStage(i int, s Stage, at time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.stage = &StageProgress{Index: i, Name: s.Name, Model: s.Model, StartedAt: at}
	c.stageStarted = at
	c.offerWindowClosed = false
	if c.loadStarted.IsZero() {
		c.loadStarted = at
	}
}

func (c *collector) endOfferWindow(at time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.endOfferWindowLocked(at)
}

func (c *collector) endOfferWindowLocked(at time.Time) {
	if c.offerWindowClosed || c.stageStarted.IsZero() {
		return
	}
	if at.After(c.stageStarted) {
		c.offerDuration += at.Sub(c.stageStarted)
	}
	c.offerWindowClosed = true
}

func (c *collector) endStage() {
	c.mu.Lock()
	defer c.mu.Unlock()
	now := time.Now()
	c.endOfferWindowLocked(now)
	c.loadFinished = now
	c.stage = nil
	c.stageStarted = time.Time{}
}
func (c *collector) beginRequest() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.inFlightRequests++
	if c.inFlightRequests > c.maxInFlightRequests {
		c.maxInFlightRequests = c.inFlightRequests
	}
}
func (c *collector) endRequest() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.inFlightRequests > 0 {
		c.inFlightRequests--
	}
}
func (c *collector) record(r requestMetric) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if r.lifecycle == "setup" {
		c.lifecycleSetup.add(r)
		return
	}
	if r.lifecycle == "teardown" {
		c.lifecycleTeardown.add(r)
		return
	}
	c.requests.add(r)
	c.timings.add(r.timing)
	c.bucketLocked(r.at).requests.add(r)
	addGroup(c.byStep, r.stepID, r)
	addGroup(c.byStage, strconv.Itoa(r.stageIndex), r)
	if r.status > 0 {
		addGroup(c.byStatus, statusKey(r.status), r)
	}
	if r.errorCode != "" {
		addGroup(c.byError, r.errorCode, r)
	}
	for k, v := range r.tags {
		addGroup(c.byTag, k+"="+v, r)
	}
	c.sampleSeen++
	priority := samplePriority(c.sampleSeed, r.sample)
	if len(c.samples) < c.limits.MaxSamples {
		heap.Push(&c.samples, retainedSample{priority: priority, sample: r.sample})
	} else if c.limits.MaxSamples > 0 {
		// Keep the deterministic top-K identities. Unlike an arrival-ordered
		// reservoir, the retained set is independent of goroutine scheduling.
		if sampleRankLess(priority, r.sample, c.samples[0].priority, c.samples[0].sample) {
			c.samples[0] = retainedSample{priority: priority, sample: r.sample}
			heap.Fix(&c.samples, 0)
		}
	}
}

func samplePriority(seed uint64, sample Sample) uint64 {
	value := seed ^ sample.Iteration*0x9e3779b97f4a7c15 ^ uint64(sample.VU)*0xbf58476d1ce4e5b9 ^ uint64(sample.StageIndex+1)*0x94d049bb133111eb
	for _, char := range sample.StepID {
		value ^= uint64(char)
		value *= 1099511628211
	}
	value += 0x9e3779b97f4a7c15
	value = (value ^ (value >> 30)) * 0xbf58476d1ce4e5b9
	value = (value ^ (value >> 27)) * 0x94d049bb133111eb
	return value ^ (value >> 31)
}

func sampleRankLess(priorityA uint64, sampleA Sample, priorityB uint64, sampleB Sample) bool {
	if priorityA != priorityB {
		return priorityA < priorityB
	}
	return sampleIdentityLess(sampleA, sampleB)
}

func sampleIdentityLess(a, b Sample) bool {
	if a.StageIndex != b.StageIndex {
		return a.StageIndex < b.StageIndex
	}
	if a.Iteration != b.Iteration {
		return a.Iteration < b.Iteration
	}
	if a.StepID != b.StepID {
		return a.StepID < b.StepID
	}
	return a.VU < b.VU
}

// sampleReportLess is the canonical worker-report order. MergeReports can
// therefore perform a bounded k-way merge while preserving its established
// started-time ordering.
func sampleReportLess(a, b Sample) bool {
	if a.StartedUnixMS != b.StartedUnixMS {
		return a.StartedUnixMS < b.StartedUnixMS
	}
	return sampleIdentityLess(a, b)
}
func addGroup(m map[string]*groupAccumulator, k string, r requestMetric) {
	g := m[k]
	if g == nil {
		g = &groupAccumulator{}
		m[k] = g
	}
	g.add(r)
}
func statusKey(v int) string {
	if v < 100 {
		return "unknown"
	}
	b := []byte{'0', '0', '0'}
	b[0] = byte(v/100) + '0'
	b[1] = byte((v/10)%10) + '0'
	b[2] = byte(v%10) + '0'
	return string(b)
}

func (c *collector) snapshot(now time.Time) (MetricsSnapshot, []TimeBucket, []Sample, bool, bool, *StageProgress) {
	return c.snapshotWithMode(now, false, nil)
}

func (c *collector) snapshotForThresholds(now time.Time, thresholds []Threshold) (MetricsSnapshot, []TimeBucket, []Sample, bool, bool, *StageProgress) {
	return c.snapshotWithMode(now, false, thresholds)
}

// liveSnapshot avoids copying terminal-report detail while the generator is
// active. Polling therefore cannot repeatedly materialize thousands of
// histogram buckets or the full exemplar reservoir under the collector lock.
func (c *collector) liveSnapshot(now time.Time) (MetricsSnapshot, []TimeBucket, []Sample, bool, bool, *StageProgress) {
	return c.snapshotWithMode(now, true, nil)
}

func (c *collector) snapshotWithMode(now time.Time, live bool, thresholds []Threshold) (MetricsSnapshot, []TimeBucket, []Sample, bool, bool, *StageProgress) {
	c.mu.Lock()
	defer c.mu.Unlock()
	loadEnd := c.loadFinished
	if c.stage != nil || loadEnd.IsZero() {
		loadEnd = now
	}
	elapsed := float64(0)
	loadDurationMS := int64(0)
	if !c.loadStarted.IsZero() && loadEnd.After(c.loadStarted) {
		elapsed = loadEnd.Sub(c.loadStarted).Seconds()
		loadDurationMS = loadEnd.Sub(c.loadStarted).Milliseconds()
	}
	offerDuration := c.offerDuration
	if !c.offerWindowClosed && !c.stageStarted.IsZero() && now.After(c.stageStarted) {
		offerDuration += now.Sub(c.stageStarted)
	}
	completionDenominator := elapsed
	if completionDenominator <= 0 {
		completionDenominator = .000001
	}
	offerDenominator := offerDuration.Seconds()
	if offerDenominator <= 0 {
		offerDenominator = .000001
	}
	includeHistogramBuckets := !live
	m := MetricsSnapshot{OfferedIterations: c.offered, StartedIterations: c.startedIterations, CompletedIterations: c.completed, DroppedIterations: c.dropped, SuccessfulIterations: c.successful, FailedIterations: c.failed, LoadDurationMS: loadDurationMS, OfferDurationMS: offerDuration.Milliseconds(), OfferedRate: float64(c.offered) / offerDenominator, AchievedRate: float64(c.completed) / completionDenominator, RequestRate: float64(c.requests.requests) / completionDenominator, MaxActiveVUs: c.maxActiveIterations, MaxInFlightRequests: c.maxInFlightRequests, SchedulingDelay: c.schedulingDelay.snapshot(includeHistogramBuckets), Timings: c.timings.snapshotWithBuckets(includeHistogramBuckets), Lifecycle: LifecycleMetrics{Setup: c.lifecycleSetup.snapshot(includeHistogramBuckets), Teardown: c.lifecycleTeardown.snapshot(includeHistogramBuckets)}, Requests: c.requests.snapshot(includeHistogramBuckets)}
	if live {
		// The live workbench renders only the stage breakdown. High-cardinality
		// status/error/step/tag maps remain available in the terminal report;
		// omitting them here keeps polling from stalling metric recording.
		m.ByStage = snapshotGroupsMode(c.byStage, 0, nil)
	} else {
		exactSteps, exactStages, exactTags := exactThresholdBreakdowns(thresholds)
		m.ByStatus = snapshotGroupsMode(c.byStatus, 8, nil)
		m.ByError = snapshotGroupsMode(c.byError, 8, nil)
		m.ByStep = snapshotGroupsMode(c.byStep, 8, exactSteps)
		m.ByStage = snapshotGroupsMode(c.byStage, 8, exactStages)
		m.ByTag = snapshotGroupsMode(c.byTag, 8, exactTags)
	}
	bucketStart := 0
	if live && len(c.bucketOrder) > maxLiveTimeBuckets {
		bucketStart = len(c.bucketOrder) - maxLiveTimeBuckets
	}
	buckets := make([]TimeBucket, 0, len(c.bucketOrder)-bucketStart)
	for _, key := range c.bucketOrder[bucketStart:] {
		b := c.buckets[key]
		stride := 16
		if live {
			stride = 0
		}
		buckets = append(buckets, TimeBucket{StartUnixMS: b.start, WidthMS: c.limits.TimeBucketWidthMS, OfferedIterations: b.offered, StartedIterations: b.started, CompletedIterations: b.completed, DroppedIterations: b.dropped, SuccessfulIterations: b.successful, FailedIterations: b.failed, Requests: b.requests.snapshotStride(stride)})
	}
	samples := make([]Sample, len(c.samples))
	for index := range c.samples {
		samples[index] = c.samples[index].sample
	}
	sort.Slice(samples, func(i, j int) bool { return sampleReportLess(samples[i], samples[j]) })
	if live && len(samples) > maxLiveSamples {
		samples = append([]Sample(nil), samples[len(samples)-maxLiveSamples:]...)
	}
	var stage *StageProgress
	if c.stage != nil {
		x := *c.stage
		x.ElapsedMS = now.Sub(x.StartedAt).Milliseconds()
		stage = &x
	}
	truncated := c.sampleSeen > uint64(len(c.samples)) || live && len(c.samples) > maxLiveSamples
	return m, buckets, samples, truncated, c.bucketsTruncated, stage
}
func snapshotGroups(src map[string]*groupAccumulator) map[string]MetricGroup {
	return snapshotGroupsMode(src, 8, nil)
}

func snapshotGroupsMode(src map[string]*groupAccumulator, stride int, exact map[string]bool) map[string]MetricGroup {
	if len(src) == 0 {
		return nil
	}
	dst := make(map[string]MetricGroup, len(src))
	for k, v := range src {
		groupStride := stride
		if exact[k] {
			groupStride = 1
		}
		dst[k] = v.snapshotStride(groupStride)
	}
	return dst
}

func exactThresholdBreakdowns(thresholds []Threshold) (map[string]bool, map[string]bool, map[string]bool) {
	steps := map[string]bool{}
	stages := map[string]bool{}
	tags := map[string]bool{}
	for _, threshold := range thresholds {
		if threshold.Scope.StepID != "" {
			steps[threshold.Scope.StepID] = true
		}
		if threshold.Scope.StageIndex != nil {
			stages[strconv.Itoa(*threshold.Scope.StageIndex)] = true
		}
		if threshold.Scope.TagKey != "" {
			tags[threshold.Scope.TagKey+"="+protectedTagValue(threshold.Scope.TagValue)] = true
		}
	}
	return steps, stages, tags
}
