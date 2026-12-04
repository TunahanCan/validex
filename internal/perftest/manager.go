package perftest

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/url"
	"runtime"
	"strings"
	"sync"
	"time"

	"validex/internal/assertions"
)

type ManagerOptions struct {
	Limits          Limits          `json:"limits,omitempty"`
	CorrelationHook CorrelationHook `json:"-"`
}

type Manager struct {
	mu                  sync.Mutex
	limits              Limits
	runs                map[RunID]*runEntry
	hook                CorrelationHook
	closed              bool
	reservedBytes       int64
	retainedReportBytes int64
}
type runEntry struct {
	mu                   sync.Mutex
	id                   RunID
	plan                 Plan
	fingerprint          string
	executionFingerprint string
	status               RunStatus
	started              time.Time
	finished             *time.Time
	err                  string
	collector            *collector
	cancel               context.CancelFunc
	done                 chan struct{}
	report               *Report
	reservationBytes     int64
	reportBytes          int64
	generator            GeneratorTelemetry
	generatorCaptured    time.Time
}

func NewManager(options ManagerOptions) *Manager {
	return &Manager{limits: normalizedLimits(options.Limits), runs: map[RunID]*runEntry{}, hook: options.CorrelationHook}
}

func (m *Manager) Start(ctx context.Context, plan Plan) (RunID, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	ownedPlan, err := clonePlan(plan)
	if err != nil {
		return "", err
	}
	plan = ownedPlan
	plan = normalizePlan(plan)
	if err := validatePlan(plan, m.limits); err != nil {
		return "", err
	}
	fingerprint, err := fingerprintNormalized(plan)
	if err != nil {
		return "", err
	}
	executionFingerprint, err := executionFingerprintNormalized(plan)
	if err != nil {
		return "", err
	}
	encodedPlan, err := json.Marshal(plan)
	if err != nil {
		return "", fmt.Errorf("encode performance plan: %w", err)
	}
	reservationBytes, err := estimateRunMemoryBytes(plan, len(encodedPlan))
	if err != nil {
		return "", fmt.Errorf("estimate performance run memory: %w", err)
	}
	id, err := newRunID()
	if err != nil {
		return "", err
	}
	started := time.Now()
	runCtx, cancel := context.WithCancel(ctx)
	entry := &runEntry{id: id, plan: plan, fingerprint: fingerprint, executionFingerprint: executionFingerprint, status: StatusRunning, started: started, collector: newCollector(started, m.limits, plan.Seed), cancel: cancel, done: make(chan struct{}), reservationBytes: reservationBytes}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed {
		cancel()
		return "", ErrManagerClosed
	}
	m.pruneLocked()
	m.pruneForMemoryLocked(reservationBytes)
	if len(m.runs) >= m.limits.MaxRuns {
		cancel()
		return "", ErrRunCapacity
	}
	availableBytes := m.limits.MaxEstimatedTotalBytes - m.reservedBytes - m.retainedReportBytes
	if availableBytes < 0 || reservationBytes > availableBytes {
		cancel()
		return "", fmt.Errorf("%w: need %d bytes, %d of %d bytes reserved", ErrMemoryCapacity, reservationBytes, m.reservedBytes, m.limits.MaxEstimatedTotalBytes)
	}
	m.reservedBytes += reservationBytes
	m.runs[id] = entry
	go m.execute(runCtx, entry)
	return id, nil
}

func (m *Manager) pruneForMemoryLocked(required int64) {
	for required > m.limits.MaxEstimatedTotalBytes-m.reservedBytes-m.retainedReportBytes {
		var oldest *runEntry
		for _, entry := range m.runs {
			entry.mu.Lock()
			done := entry.report != nil
			started := entry.started
			entry.mu.Unlock()
			if done && (oldest == nil || started.Before(oldest.started)) {
				oldest = entry
			}
		}
		if oldest == nil {
			return
		}
		m.removeRunLocked(oldest.id)
	}
}

func (m *Manager) execute(ctx context.Context, e *runEntry) {
	runner := newEngine(e.id, e.plan, e.collector, m.hook)
	err := runner.execute(ctx)
	finished := time.Now()
	status := StatusCompleted
	message := ""
	if err != nil {
		if errorsIsCancellation(err) || ctx.Err() != nil {
			status = StatusCanceled
		} else {
			status = StatusFailed
			message = safeRunError(err)
		}
	}
	snapshot := e.makeSnapshot(finished)
	snapshot.Status = status
	snapshot.FinishedAt = &finished
	snapshot.Error = message
	snapshot.Thresholds = evaluateThresholds(e.plan.Thresholds, snapshot.Metrics, snapshot.ElapsedMS)
	report := Report{Snapshot: snapshot, Plan: redactPlan(e.plan), DurationMS: snapshot.ElapsedMS}
	report, reportBytes := boundReport(report, maxPerformanceReportBytes)
	m.mu.Lock()
	e.mu.Lock()
	e.status = status
	e.finished = &finished
	e.err = message
	e.report = &report
	e.reportBytes = reportBytes
	e.mu.Unlock()
	m.reservedBytes -= e.reservationBytes
	if m.reservedBytes < 0 {
		m.reservedBytes = 0
	}
	m.retainedReportBytes += reportBytes
	m.pruneReportBudgetLocked(e.id)
	m.mu.Unlock()
	close(e.done)
}

func (m *Manager) Snapshot(id RunID) (Snapshot, error) {
	e, err := m.entry(id)
	if err != nil {
		return Snapshot{}, err
	}
	e.mu.Lock()
	if e.report != nil {
		snapshot := e.report.Snapshot
		e.mu.Unlock()
		return cloneSnapshot(snapshot)
	}
	snapshot := e.makeLiveSnapshotLocked(time.Now())
	e.mu.Unlock()
	return cloneSnapshot(snapshot)
}

func (m *Manager) Stop(id RunID) error {
	e, err := m.entry(id)
	if err != nil {
		return err
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.status == StatusRunning || e.status == StatusPending {
		e.cancel()
	}
	return nil
}

func (m *Manager) Wait(ctx context.Context, id RunID) (Report, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	e, err := m.entry(id)
	if err != nil {
		return Report{}, err
	}
	select {
	case <-ctx.Done():
		return Report{}, ctx.Err()
	case <-e.done:
	}
	e.mu.Lock()
	if e.report == nil {
		e.mu.Unlock()
		return Report{}, fmt.Errorf("run %s finished without a report", id)
	}
	report := *e.report
	e.mu.Unlock()
	return cloneReport(report)
}

func (m *Manager) Close() error {
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return nil
	}
	m.closed = true
	entries := make([]*runEntry, 0, len(m.runs))
	for _, e := range m.runs {
		entries = append(entries, e)
	}
	m.mu.Unlock()
	for _, e := range entries {
		e.mu.Lock()
		if e.status == StatusRunning || e.status == StatusPending {
			e.cancel()
		}
		e.mu.Unlock()
	}
	for _, e := range entries {
		<-e.done
	}
	return nil
}

func (m *Manager) entry(id RunID) (*runEntry, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	e := m.runs[id]
	if e == nil {
		return nil, fmt.Errorf("%w: %s", ErrRunNotFound, id)
	}
	return e, nil
}
func (m *Manager) pruneLocked() {
	for len(m.runs) >= m.limits.MaxRuns {
		var oldest *runEntry
		for _, e := range m.runs {
			e.mu.Lock()
			done := e.status == StatusCompleted || e.status == StatusCanceled || e.status == StatusFailed
			started := e.started
			e.mu.Unlock()
			if done && (oldest == nil || started.Before(oldest.started)) {
				oldest = e
			}
		}
		if oldest == nil {
			return
		}
		m.removeRunLocked(oldest.id)
	}
}

func (m *Manager) pruneReportBudgetLocked(keep RunID) {
	for m.retainedReportBytes > m.limits.MaxRetainedReportBytes {
		var oldest *runEntry
		for id, entry := range m.runs {
			if id == keep {
				continue
			}
			entry.mu.Lock()
			done := entry.report != nil
			started := entry.started
			entry.mu.Unlock()
			if done && (oldest == nil || started.Before(oldest.started)) {
				oldest = entry
			}
		}
		if oldest == nil {
			return
		}
		m.removeRunLocked(oldest.id)
	}
}

func (m *Manager) removeRunLocked(id RunID) {
	entry := m.runs[id]
	if entry == nil {
		return
	}
	entry.mu.Lock()
	reportBytes := entry.reportBytes
	entry.mu.Unlock()
	delete(m.runs, id)
	m.retainedReportBytes -= reportBytes
	if m.retainedReportBytes < 0 {
		m.retainedReportBytes = 0
	}
}
func (e *runEntry) makeSnapshot(now time.Time) Snapshot {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.makeSnapshotLocked(now)
}
func (e *runEntry) makeSnapshotLocked(now time.Time) Snapshot {
	metrics, buckets, samples, samplesTruncated, bucketsTruncated, stage := e.collector.snapshotForThresholds(now, e.plan.Thresholds)
	return e.snapshotFromMetrics(now, metrics, buckets, samples, samplesTruncated, bucketsTruncated, stage, false)
}

func (e *runEntry) makeLiveSnapshotLocked(now time.Time) Snapshot {
	metrics, buckets, samples, samplesTruncated, bucketsTruncated, stage := e.collector.liveSnapshot(now)
	snapshot := e.snapshotFromMetrics(now, metrics, buckets, samples, samplesTruncated, bucketsTruncated, stage, true)
	markTruncated(&snapshot, "live_snapshot_detail")
	return snapshot
}

func (e *runEntry) snapshotFromMetrics(now time.Time, metrics MetricsSnapshot, buckets []TimeBucket, samples []Sample, samplesTruncated bool, bucketsTruncated bool, stage *StageProgress, live bool) Snapshot {
	elapsed := now.Sub(e.started).Milliseconds()
	s := Snapshot{RunID: e.id, Status: e.status, Name: e.plan.Name, Fingerprint: e.fingerprint, ExecutionFingerprint: e.executionFingerprint, StartedAt: e.started, FinishedAt: e.finished, ElapsedMS: elapsed, Stage: stage, Metrics: metrics, Buckets: buckets, Samples: samples, SamplesTruncated: samplesTruncated, Generator: e.cachedGeneratorTelemetry(now, live), Error: e.err}
	if bucketsTruncated {
		markTruncated(&s, "time_buckets_retention")
	}
	thresholds := e.plan.Thresholds
	if live {
		thresholds = liveThresholds(thresholds)
	}
	s.Thresholds = evaluateThresholds(thresholds, metrics, elapsed)
	return s
}

const generatorTelemetryRefreshInterval = 5 * time.Second

func (e *runEntry) cachedGeneratorTelemetry(now time.Time, allowCached bool) GeneratorTelemetry {
	if allowCached && !e.generatorCaptured.IsZero() && now.Sub(e.generatorCaptured) >= 0 && now.Sub(e.generatorCaptured) < generatorTelemetryRefreshInterval {
		return e.generator
	}
	e.generator = generatorTelemetry(now)
	e.generatorCaptured = now
	return e.generator
}

func liveThresholds(thresholds []Threshold) []Threshold {
	out := make([]Threshold, 0, len(thresholds))
	for _, threshold := range thresholds {
		if threshold.Scope.StepID == "" && threshold.Scope.TagKey == "" {
			out = append(out, threshold)
		}
	}
	return out
}

func generatorTelemetry(now time.Time) GeneratorTelemetry {
	var memory runtime.MemStats
	runtime.ReadMemStats(&memory)
	return GeneratorTelemetry{
		Scope:          "process",
		CapturedUnixMS: now.UnixMilli(),
		WorkerCount:    1,
		Goroutines:     uint64(runtime.NumGoroutine()),
		HeapAllocBytes: memory.HeapAlloc,
		HeapInUseBytes: memory.HeapInuse,
		SysBytes:       memory.Sys,
		NumGC:          memory.NumGC,
	}
}

func newRunID() (RunID, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("create run id: %w", err)
	}
	return RunID(hex.EncodeToString(b)), nil
}
func errorsIsCancellation(err error) bool {
	return err == context.Canceled || strings.Contains(strings.ToLower(err.Error()), "context canceled")
}

func evaluateThresholds(thresholds []Threshold, m MetricsSnapshot, elapsedMS int64) []ThresholdResult {
	out := make([]ThresholdResult, len(thresholds))
	for i, t := range thresholds {
		g := m.Requests
		if t.Scope.StepID != "" {
			g = m.ByStep[t.Scope.StepID]
		}
		if t.Scope.StageIndex != nil {
			g = m.ByStage[fmt.Sprintf("%d", *t.Scope.StageIndex)]
		}
		if t.Scope.TagKey != "" {
			tagValue := protectedTagValue(t.Scope.TagValue)
			g = m.ByTag[t.Scope.TagKey+"="+tagValue]
		}
		if t.Metric != MetricDroppedIterations && g.Requests == 0 {
			reported := t
			if reported.Scope.TagKey != "" {
				reported.Scope.TagValue = protectedTagValue(reported.Scope.TagValue)
			}
			out[i] = ThresholdResult{Threshold: reported, Passed: false, Error: "threshold scope matched no requests"}
			continue
		}
		if t.Metric == MetricCheckFailureRate && g.Checks == 0 {
			reported := t
			if reported.Scope.TagKey != "" {
				reported.Scope.TagValue = protectedTagValue(reported.Scope.TagValue)
			}
			out[i] = ThresholdResult{Threshold: reported, Passed: false, Error: "threshold scope matched no checks"}
			continue
		}
		actual := thresholdValue(t.Metric, g, m, elapsedMS)
		passed := compareThreshold(actual, t.Operator, t.Value)
		reported := t
		if reported.Scope.TagKey != "" {
			reported.Scope.TagValue = protectedTagValue(reported.Scope.TagValue)
		}
		out[i] = ThresholdResult{Threshold: reported, Actual: actual, Passed: passed}
	}
	return out
}
func thresholdValue(metric ThresholdMetric, g MetricGroup, m MetricsSnapshot, elapsedMS int64) float64 {
	switch metric {
	case MetricLatencyP50MS:
		return g.Latency.All.P50MS
	case MetricLatencyP90MS:
		return g.Latency.All.P90MS
	case MetricLatencyP95MS:
		return g.Latency.All.P95MS
	case MetricLatencyP99MS:
		return g.Latency.All.P99MS
	case MetricLatencyMeanMS:
		return g.Latency.All.MeanMS
	case MetricLatencyMaxMS:
		return g.Latency.All.MaxMS
	case MetricErrorRate:
		if g.Requests == 0 {
			return 0
		}
		return float64(g.Failed) / float64(g.Requests)
	case MetricSuccessRate:
		if g.Requests == 0 {
			return 0
		}
		return float64(g.Successful) / float64(g.Requests)
	case MetricCheckFailureRate:
		if g.Checks == 0 {
			return 0
		}
		return float64(g.FailedChecks) / float64(g.Checks)
	case MetricThroughputPerSec:
		return m.RequestRate
	case MetricDroppedIterations:
		return float64(m.DroppedIterations)
	}
	return 0
}
func compareThreshold(a float64, o ThresholdOperator, b float64) bool {
	switch o {
	case ThresholdLT:
		return a < b
	case ThresholdLTE:
		return a <= b
	case ThresholdGT:
		return a > b
	case ThresholdGTE:
		return a >= b
	case ThresholdEQ:
		return a == b
	}
	return false
}

func safeRunError(err error) string {
	if err == nil {
		return ""
	}
	s := strings.ToLower(err.Error())
	switch {
	case strings.Contains(s, "setup"):
		return "setup step failed"
	case strings.Contains(s, "teardown"):
		return "teardown step failed"
	default:
		return "performance test execution failed"
	}
}
func safeSampleError(code string) string {
	switch code {
	case "timeout":
		return "request timed out"
	case "canceled":
		return "request canceled"
	case "http_status":
		return "unexpected HTTP status"
	case "assertion":
		return "response assertion failed"
	case "extractor":
		return "response extraction failed"
	case "transport":
		return "HTTP transport failed"
	}
	return ""
}

func redactPlan(plan Plan) Plan {
	return protectedPlan(plan, false)
}

func fingerprintPlan(plan Plan) Plan {
	p := protectedPlan(plan, true)
	p.Name = ""
	return p
}

func protectedPlan(plan Plan, fingerprint bool) Plan {
	p := plan
	if plan.Shard != nil {
		shard := *plan.Shard
		p.Shard = &shard
	}
	p.Variables = protectedVariables(plan.Variables, fingerprint)
	p.Tags = protectedVariables(plan.Tags, fingerprint)
	if plan.DataFeeder != nil {
		f := *plan.DataFeeder
		f.Rows = make([]map[string]string, len(plan.DataFeeder.Rows))
		for i, row := range plan.DataFeeder.Rows {
			f.Rows[i] = protectedVariables(row, fingerprint)
		}
		p.DataFeeder = &f
	}
	p.Setup = protectedSteps(plan.Setup, fingerprint)
	p.Scenario.Steps = protectedSteps(plan.Scenario.Steps, fingerprint)
	p.Teardown = protectedSteps(plan.Teardown, fingerprint)
	p.Thresholds = append([]Threshold(nil), plan.Thresholds...)
	for i := range p.Thresholds {
		if !fingerprint && p.Thresholds[i].Scope.TagKey != "" {
			p.Thresholds[i].Scope.TagValue = protectedTagValue(p.Thresholds[i].Scope.TagValue)
		} else if fingerprint && sensitiveKey(p.Thresholds[i].Scope.TagKey) {
			p.Thresholds[i].Scope.TagValue = protectedValue(p.Thresholds[i].Scope.TagValue, true)
		}
	}
	return p
}
func protectedSteps(steps []Step, fingerprint bool) []Step {
	out := make([]Step, len(steps))
	for i, s := range steps {
		out[i] = s
		out[i].Variables = protectedVariables(s.Variables, fingerprint)
		out[i].Tags = protectedVariables(s.Tags, fingerprint)
		if s.Request.Body != "" {
			out[i].Request.Body = protectedValue(s.Request.Body, fingerprint)
		}
		out[i].Request.Headers = append([]HeaderField(nil), s.Request.Headers...)
		for j, h := range out[i].Request.Headers {
			if !fingerprint || sensitiveKey(h.Name) {
				out[i].Request.Headers[j].Value = protectedValue(h.Value, fingerprint)
			}
		}
		out[i].Request.URL = protectedURL(s.Request.URL, fingerprint)
		out[i].Assertions = append([]assertions.Assertion(nil), s.Assertions...)
		for j, a := range out[i].Assertions {
			if !fingerprint && a.Target != assertions.TargetStatus && a.Target != assertions.TargetDurationMS || fingerprint && (sensitiveKey(a.Path) || a.Target == assertions.TargetBody) {
				out[i].Assertions[j].Expected = protectedAny(a.Expected, fingerprint)
			}
		}
		out[i].Extractors = append([]Extractor(nil), s.Extractors...)
		for j, x := range out[i].Extractors {
			if x.Default != nil && (!fingerprint || sensitiveKey(x.Name) || sensitiveKey(x.Path)) {
				protected := protectedValue(*x.Default, fingerprint)
				out[i].Extractors[j].Default = &protected
			}
		}
	}
	return out
}
func protectedVariables(in map[string]string, fingerprint bool) map[string]string {
	out := cloneMap(in)
	for k := range out {
		if !fingerprint || sensitiveKey(k) {
			out[k] = protectedValue(out[k], fingerprint)
		}
	}
	return out
}
func sensitiveKey(k string) bool {
	s := strings.ToLower(strings.ReplaceAll(strings.ReplaceAll(k, "-", ""), "_", ""))
	for _, x := range []string{"authorization", "auth", "cookie", "setcookie", "apikey", "secret", "password", "passwd", "token", "session", "jwt", "bearer", "credential", "privatekey"} {
		if strings.Contains(s, x) {
			return true
		}
	}
	return false
}
func protectedURL(raw string, fingerprint bool) string {
	u, err := url.Parse(raw)
	if err != nil {
		return protectedValue(raw, true)
	}
	if u.User != nil {
		u.User = url.User(protectedValue(u.User.String(), true))
	}
	if u.Opaque != "" {
		u.Opaque = protectedValue(u.Opaque, true)
	}
	if escapedPath := u.EscapedPath(); escapedPath != "" {
		segments := strings.Split(escapedPath, "/")
		for index, segment := range segments {
			if segment != "" {
				segments[index] = protectedValue(segment, true)
			}
		}
		u.Path = strings.Join(segments, "/")
		u.RawPath = ""
	}
	q := u.Query()
	for k, v := range q {
		if fingerprint && !sensitiveKey(k) {
			continue
		}
		for i := range v {
			v[i] = protectedValue(v[i], fingerprint)
		}
		q[k] = v
	}
	u.RawQuery = q.Encode()
	if u.Fragment != "" {
		u.Fragment = protectedValue(u.Fragment, true)
		u.RawFragment = ""
	}
	return u.String()
}

func protectedMetricTags(in map[string]string) map[string]string {
	out := cloneMap(in)
	for key, value := range out {
		out[key] = protectedTagValue(value)
	}
	return out
}

func protectedTagValue(value string) string {
	const prefix = "[SHA256:"
	if len(value) == len(prefix)+sha256.Size*2+1 && strings.HasPrefix(value, prefix) && strings.HasSuffix(value, "]") {
		digest := value[len(prefix) : len(value)-1]
		if strings.ToLower(digest) == digest {
			if _, err := hex.DecodeString(digest); err == nil {
				return value
			}
		}
	}
	return protectedValue(value, true)
}

func protectedValue(value string, fingerprint bool) string {
	if !fingerprint {
		return "[REDACTED]"
	}
	sum := sha256.Sum256([]byte(value))
	return "[SHA256:" + hex.EncodeToString(sum[:]) + "]"
}

func protectedAny(value any, fingerprint bool) any {
	if !fingerprint {
		return "[REDACTED]"
	}
	encoded, _ := json.Marshal(value)
	return protectedValue(string(encoded), true)
}

func cloneSnapshot(in Snapshot) (Snapshot, error) {
	return cloneJSON(in, "performance snapshot")
}

func cloneReport(in Report) (Report, error) {
	return cloneJSON(in, "performance report")
}

func cloneJSON[T any](in T, label string) (T, error) {
	var out T
	encoded, err := json.Marshal(in)
	if err != nil {
		return out, fmt.Errorf("clone %s: %w", label, err)
	}
	decoder := json.NewDecoder(bytes.NewReader(encoded))
	decoder.UseNumber()
	if err := decoder.Decode(&out); err != nil {
		return out, fmt.Errorf("clone %s: %w", label, err)
	}
	return out, nil
}
