package perftest

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"math/rand"
	"net/http"
	"net/http/httptrace"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"validex/internal/assertions"
	"validex/internal/httpexec"
	"validex/internal/requesttemplate"
)

const (
	maxSampleAssertions  = 8
	maxSampleTags        = 16
	maxSampleTagValueLen = 256
	maxResolvedHeaders   = 1 << 20
	teardownCleanupLimit = 10 * time.Second
)

type engine struct {
	runID           RunID
	plan            Plan
	collector       *collector
	correlationHook CorrelationHook
	iteration       atomic.Uint64
	offered         atomic.Uint64
	mu              sync.Mutex
	executors       map[int]*httpexec.Executor
	jars            map[int]*boundedCookieJar
	sharedVariables map[string]string
	extractorRegex  map[string]*regexp.Regexp
	extractorJSON   map[string]assertions.JSONPath
}

type vuState struct {
	localID           int
	globalID          int
	variables         map[string]string
	schedulingDelayMS float64
}

func newEngine(runID RunID, plan Plan, c *collector, correlationHook CorrelationHook) *engine {
	compiled := make(map[string]*regexp.Regexp)
	jsonPaths := make(map[string]assertions.JSONPath)
	for _, steps := range [][]Step{plan.Setup, plan.Scenario.Steps, plan.Teardown} {
		for _, step := range steps {
			for _, extractor := range step.Extractors {
				if extractor.Source == ExtractorRegex {
					compiled[extractor.Pattern] = regexp.MustCompile(extractor.Pattern)
				}
				if extractor.Source == ExtractorJSONPath {
					path, err := assertions.CompileJSONPath(extractor.Path)
					if err == nil {
						jsonPaths[extractor.Path] = path
					}
				}
			}
		}
	}
	return &engine{runID: runID, plan: plan, collector: c, correlationHook: correlationHook, executors: map[int]*httpexec.Executor{}, jars: map[int]*boundedCookieJar{}, sharedVariables: cloneMap(plan.Variables), extractorRegex: compiled, extractorJSON: jsonPaths}
}

func (e *engine) close() {
	e.mu.Lock()
	defer e.mu.Unlock()
	for _, x := range e.executors {
		x.CloseIdleConnections()
	}
	e.executors = map[int]*httpexec.Executor{}
}

func (e *engine) execute(ctx context.Context) (resultErr error) {
	defer e.close()
	control := e.newVU(0)
	if ok := e.runSteps(ctx, control, -1, "setup", e.plan.Setup, 0); !ok {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return errors.New("setup step failed")
	}
	e.sharedVariables = cloneMap(control.variables)
	defer func() {
		if len(e.plan.Teardown) == 0 {
			return
		}
		cleanupCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), teardownCleanupLimit)
		defer cancel()
		control = e.newVU(0)
		if ok := e.runSteps(cleanupCtx, control, -1, "teardown", e.plan.Teardown, 0); !ok && resultErr == nil {
			if cleanupCtx.Err() != nil {
				resultErr = cleanupCtx.Err()
			} else {
				resultErr = errors.New("teardown step failed")
			}
		}
	}()
	for i, stage := range e.plan.Workload.Stages {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		e.collector.beginStage(i, stage, time.Now())
		var err error
		switch stage.Model {
		case WorkloadConstantVUs, WorkloadRampingVUs:
			err = e.runVUStage(ctx, i, stage)
		case WorkloadConstantArrivalRate, WorkloadRampingArrivalRate:
			err = e.runArrivalStage(ctx, i, stage)
		}
		e.collector.endStage()
		if err != nil {
			return err
		}
	}
	return nil
}

func (e *engine) newVU(id int) *vuState {
	return &vuState{localID: id, globalID: e.globalVU(id), variables: cloneMap(e.sharedVariables)}
}

func (e *engine) globalVU(local int) int {
	if local <= 0 || e.plan.Shard == nil {
		return local
	}
	return (local-1)*e.plan.Shard.Count + e.plan.Shard.Index + 1
}

func (e *engine) nextIteration(stageIndex int, local uint64) uint64 {
	if e.plan.Shard == nil {
		return e.iteration.Add(1)
	}
	if local == 0 || stageIndex < 0 || stageIndex >= len(e.plan.Shard.StageIterationOffsets) {
		return local
	}
	return workerGlobalIteration(e.plan.Shard.StageIterationOffsets[stageIndex], local, e.plan.Shard.Index, e.plan.Shard.Count)
}

func (e *engine) runVUStage(ctx context.Context, stageIndex int, stage Stage) error {
	maxVU := stage.VUs
	if stage.Model == WorkloadRampingVUs {
		maxVU = max(stage.StartVUs, stage.TargetVUs)
	}
	started := time.Now()
	iterationLimit := e.stageIterationLimit(stage)
	var claimed atomic.Uint64
	var wg sync.WaitGroup
	for id := 1; id <= maxVU; id++ {
		id := id
		wg.Add(1)
		go func() {
			defer wg.Done()
			vu := e.newVU(id)
			for {
				if ctx.Err() != nil {
					return
				}
				elapsed := time.Since(started)
				if stage.DurationMS > 0 && elapsed >= time.Duration(stage.DurationMS)*time.Millisecond {
					return
				}
				desired := e.desiredVUs(stageIndex, stage, elapsed)
				if id > desired {
					if !waitContext(ctx, 2*time.Millisecond) {
						return
					}
					continue
				}
				ordinal, ok := claim(&claimed, iterationLimit)
				if !ok {
					return
				}
				if !e.claimGlobalOffer() {
					return
				}
				e.collector.offer(time.Now())
				e.collector.startIteration(time.Now(), 0)
				iteration := e.nextIteration(stageIndex, ordinal)
				ok = e.runSteps(ctx, vu, stageIndex, stage.Name, e.plan.Scenario.Steps, iteration)
				e.collector.completeIteration(time.Now(), ok)
			}
		}()
	}
	wg.Wait()
	return ctx.Err()
}

func (e *engine) desiredVUs(stageIndex int, stage Stage, elapsed time.Duration) int {
	if stage.Model != WorkloadRampingVUs {
		return stage.VUs
	}
	startVUs, targetVUs := stage.StartVUs, stage.TargetVUs
	sharded := e.plan.Shard != nil && stageIndex >= 0 && stageIndex < len(e.plan.Shard.StageVUProfiles)
	if sharded {
		profile := e.plan.Shard.StageVUProfiles[stageIndex]
		startVUs, targetVUs = profile.StartVUs, profile.TargetVUs
	}
	p := math.Min(1, float64(elapsed)/float64(time.Duration(stage.DurationMS)*time.Millisecond))
	desired := int(math.Round(float64(startVUs) + (float64(targetVUs-startVUs) * p)))
	if sharded {
		return partitionInt(desired, e.plan.Shard.Index, e.plan.Shard.Count)
	}
	return desired
}

func claim(counter *atomic.Uint64, limit uint64) (uint64, bool) {
	for {
		old := counter.Load()
		if old >= limit {
			return 0, false
		}
		if counter.CompareAndSwap(old, old+1) {
			return old + 1, true
		}
	}
}

func (e *engine) runArrivalStage(ctx context.Context, stageIndex int, stage Stage) error {
	started := time.Now()
	iterationLimit := e.stageIterationLimit(stage)
	var offered uint64
	available := make(chan int, stage.MaxVUs)
	vus := make([]*vuState, stage.MaxVUs+1)
	for id := 1; id <= stage.MaxVUs; id++ {
		available <- id
		vus[id] = e.newVU(id)
	}
	var wg sync.WaitGroup
offerLoop:
	for {
		if ctx.Err() != nil {
			break
		}
		elapsed := time.Since(started)
		duration := time.Duration(stage.DurationMS) * time.Millisecond
		if stage.DurationMS > 0 && elapsed >= duration {
			break
		}
		if offered >= iterationLimit {
			break
		}
		expected := e.expectedOffers(stageIndex, stage, elapsed)
		if expected > iterationLimit {
			expected = iterationLimit
		}
		if expected <= offered {
			if !waitContext(ctx, time.Millisecond) {
				break
			}
			continue
		}
		for offered < expected {
			if !e.claimGlobalOffer() {
				break offerLoop
			}
			offered++
			iteration := e.nextIteration(stageIndex, offered)
			now := time.Now()
			e.collector.offer(now)
			select {
			case vuID := <-available:
				delay := e.schedulingDelay(stageIndex, stage, offered, time.Since(started))
				e.collector.startIteration(now, delay)
				vus[vuID].schedulingDelayMS = milliseconds(delay)
				wg.Add(1)
				go func() {
					defer wg.Done()
					defer func() { available <- vuID }()
					vu := vus[vuID]
					ok := e.runSteps(ctx, vu, stageIndex, stage.Name, e.plan.Scenario.Steps, iteration)
					e.collector.completeIteration(time.Now(), ok)
				}()
			default:
				e.collector.drop(now)
			}
			if offered >= iterationLimit {
				break
			}
		}
	}
	e.collector.endOfferWindow(time.Now())
	wg.Wait()
	return ctx.Err()
}

func (e *engine) claimGlobalOffer() bool {
	limit := e.collector.limits.MaxIterations
	if e.plan.Shard != nil {
		limit = partitionInt64(limit, e.plan.Shard.Index, e.plan.Shard.Count)
	}
	if limit <= 0 {
		return false
	}
	_, ok := claim(&e.offered, uint64(limit))
	return ok
}

func (e *engine) stageIterationLimit(stage Stage) uint64 {
	if stage.Iterations > 0 {
		return uint64(stage.Iterations)
	}
	limit := e.collector.limits.MaxIterations
	if e.plan.Shard != nil {
		limit = partitionInt64(limit, e.plan.Shard.Index, e.plan.Shard.Count)
	}
	return uint64(limit)
}

func (e *engine) expectedOffers(stageIndex int, stage Stage, elapsed time.Duration) uint64 {
	seconds := elapsed.Seconds()
	var expected float64
	if stage.Model == WorkloadConstantArrivalRate {
		expected = seconds * stage.RatePerSecond
	} else {
		duration := float64(stage.DurationMS) / 1000
		p := math.Min(1, seconds/duration)
		expected = stage.StartRatePerSecond*seconds + .5*(stage.TargetRatePerSecond-stage.StartRatePerSecond)*duration*p*p
	}
	// Offering one item at t=0 makes very short stages observable and matches
	// common open-model load-generator semantics.
	global := uint64(math.Floor(expected)) + 1
	if e.plan.Shard == nil {
		return global
	}
	offset := e.plan.Shard.StageIterationOffsets[stageIndex]
	return uint64(partitionRangeInt64(int64(offset), int64(global), e.plan.Shard.Index, e.plan.Shard.Count))
}

func (e *engine) schedulingDelay(stageIndex int, stage Stage, ordinal uint64, elapsed time.Duration) time.Duration {
	if e.plan.Shard != nil {
		offset := e.plan.Shard.StageIterationOffsets[stageIndex]
		ordinal = workerGlobalIteration(offset, ordinal, e.plan.Shard.Index, e.plan.Shard.Count) - offset
	}
	target := float64(ordinal - 1)
	var plannedSeconds float64
	if stage.Model == WorkloadConstantArrivalRate {
		plannedSeconds = target / stage.RatePerSecond
	} else {
		duration := float64(stage.DurationMS) / 1000
		slope := (stage.TargetRatePerSecond - stage.StartRatePerSecond) / duration
		if math.Abs(slope) < 1e-12 {
			plannedSeconds = target / stage.StartRatePerSecond
		} else {
			discriminant := stage.StartRatePerSecond*stage.StartRatePerSecond + 2*slope*target
			if discriminant > 0 {
				plannedSeconds = (-stage.StartRatePerSecond + math.Sqrt(discriminant)) / slope
			}
		}
	}
	delay := elapsed - time.Duration(plannedSeconds*float64(time.Second))
	if delay < 0 {
		return 0
	}
	return delay
}

func workerGlobalIteration(offset, local uint64, workerIndex, workerCount int) uint64 {
	if local == 0 || workerCount <= 0 {
		return offset
	}
	remainder := int(offset % uint64(workerCount))
	delta := (workerIndex - remainder + workerCount) % workerCount
	return offset + uint64(delta) + (local-1)*uint64(workerCount) + 1
}

func (e *engine) runSteps(ctx context.Context, vu *vuState, stageIndex int, stageName string, steps []Step, iteration uint64) bool {
	ok := true
	vars := cloneMap(vu.variables)
	mergeInto(vars, e.feederRow(vu, iteration))
	for _, step := range steps {
		if ctx.Err() != nil {
			return false
		}
		stepVars := cloneMap(vars)
		mergeInto(stepVars, step.Variables)
		result := e.runStep(ctx, vu, stageIndex, stageName, iteration, step, stepVars)
		if !result.success {
			ok = false
		}
		for k, v := range result.extracted {
			vars[k] = v
			vu.variables[k] = v
		}
		if step.ThinkTimeMS > 0 && !waitContext(ctx, time.Duration(step.ThinkTimeMS)*time.Millisecond) {
			return false
		}
	}
	return ok
}

type stepResult struct {
	success   bool
	extracted map[string]string
}

func (e *engine) runStep(ctx context.Context, vu *vuState, stageIndex int, stageName string, iteration uint64, step Step, vars map[string]string) stepResult {
	started := time.Now()
	metricTags := protectedMetricTags(mergedTags(e.plan.Tags, step.Tags))
	sampleTags, tagsTruncated := boundedSampleTags(metricTags)
	sample := Sample{Iteration: iteration, VU: vu.globalID, StageIndex: stageIndex, StageName: stageName, StepID: step.ID, StepName: step.Name, StartedUnixMS: started.UnixMilli(), SchedulingDelayMS: vu.schedulingDelayMS, Tags: sampleTags, DetailsTruncated: tagsTruncated}
	prepared, err := resolveRequest(step.Request, vars, e.plan.Transport)
	if err != nil {
		return e.finishStep(started, step, sample, metricTags, httpexec.Response{}, err, nil, nil, 0, wireMeasurement{})
	}
	correlation := CorrelationContext{RunID: e.runID, Iteration: iteration, VU: vu.globalID, StepID: step.ID, StageIndex: stageIndex, StageName: stageName}
	if e.plan.Shard != nil {
		correlation.RunID = RunID(e.plan.Shard.GroupID)
		correlation.WorkerIndex = e.plan.Shard.Index
		correlation.WorkerCount = e.plan.Shard.Count
	}
	if err := e.addCorrelationHeaders(ctx, &prepared, correlation); err != nil {
		return e.finishStep(started, step, sample, metricTags, httpexec.Response{}, err, nil, nil, uint64(len(prepared.Body)), wireMeasurement{})
	}
	if !e.plan.Transport.DisableCompression && !hasHeader(prepared.Headers, "Accept-Encoding") {
		prepared.Headers = append(prepared.Headers, httpexec.HeaderField{Name: "Accept-Encoding", Value: "gzip, deflate"})
	}
	timeout := step.Request.TimeoutMS
	if timeout <= 0 {
		timeout = e.plan.Transport.DefaultTimeoutMS
	}
	requestCtx := ctx
	cancel := func() {}
	if timeout > 0 {
		requestCtx, cancel = context.WithTimeout(ctx, time.Duration(timeout)*time.Millisecond)
	}
	defer cancel()
	executor, cold, err := e.executor(vu.localID)
	if err != nil {
		return e.finishStep(started, step, sample, metricTags, httpexec.Response{}, err, nil, nil, uint64(len(prepared.Body)), wireMeasurement{})
	}
	if cold {
		defer executor.CloseIdleConnections()
	}
	trace := newWireTrace(time.Now())
	requestCtx = httptrace.WithClientTrace(requestCtx, trace.clientTrace())
	if stageIndex >= 0 {
		e.collector.beginRequest()
	}
	response, sendErr := executor.Execute(requestCtx, prepared, httpexec.Options{RequestBodyLimit: e.plan.Transport.RequestBodyLimitBytes, ResponseBodyLimit: e.plan.Transport.ResponseBodyLimitBytes, ResponseHeaderLimit: e.plan.Transport.ResponseHeaderLimit, MaxContentEncodings: e.plan.Transport.MaxContentEncodings, RedirectPolicy: redirectPolicy(e.plan.Transport.FollowRedirects), SuppressDefaultAgent: e.plan.Transport.SuppressDefaultAgent, DisableContentDecoding: e.plan.Transport.DisableCompression, InsecureSkipVerify: step.Request.InsecureSkipVerify})
	if stageIndex >= 0 {
		e.collector.endRequest()
	}
	if cookieErr := e.cookieJarError(vu.localID); sendErr == nil && cookieErr != nil {
		sendErr = cookieErr
	}
	var checks []assertions.Result
	if sendErr == nil {
		checks = assertions.Evaluate(assertions.Input{StatusCode: response.StatusCode, Headers: response.Headers, Body: response.Body, Duration: response.Duration}, step.Assertions)
	}
	extracted, extractErr := e.extractValues(response, step.Extractors, vars)
	if sendErr == nil && extractErr != nil {
		sendErr = extractErr
	}
	return e.finishStep(started, step, sample, metricTags, response, sendErr, checks, extracted, uint64(len(prepared.Body)), trace.finish(response.Duration))
}

func (e *engine) finishStep(started time.Time, step Step, sample Sample, metricTags map[string]string, response httpexec.Response, err error, checks []assertions.Result, extracted map[string]string, bytesSent uint64, wire wireMeasurement) stepResult {
	duration := response.Duration
	if duration <= 0 {
		duration = time.Since(started)
	}
	success := err == nil
	failedChecks := uint64(0)
	statusAsserted := false
	for _, r := range checks {
		if r.Assertion.Target == assertions.TargetStatus {
			statusAsserted = true
		}
		if !r.Passed || r.Error != "" {
			success = false
			failedChecks++
		}
	}
	if err == nil && !statusAsserted && (response.StatusCode < 200 || response.StatusCode >= 400) {
		success = false
		err = fmt.Errorf("unexpected HTTP status %d", response.StatusCode)
	}
	code := classifyError(err, checks)
	sample.DurationMS = float64(duration) / float64(time.Millisecond)
	sample.StatusCode = response.StatusCode
	sample.Success = success
	sample.ErrorCode = code
	sample.WireRequests = wire.requests
	sample.ReusedConnections = wire.reused
	sample.Timing = wire.timing
	var assertionsTruncated bool
	sample.Assertions, assertionsTruncated = safeAssertionResults(checks)
	sample.DetailsTruncated = sample.DetailsTruncated || assertionsTruncated
	if !success {
		sample.Error = safeSampleError(code)
	}
	lifecycle := ""
	if sample.StageIndex < 0 {
		lifecycle = sample.StageName
	}
	metric := requestMetric{at: time.Now(), stepID: step.ID, stageIndex: sample.StageIndex, status: response.StatusCode, errorCode: code, lifecycle: lifecycle, tags: metricTags, durationMS: sample.DurationMS, success: success, checks: uint64(len(checks)), failedChecks: failedChecks, bytesSent: bytesSent, bytesReceived: uint64(len(response.Body)), wireRequests: wire.requests, reusedConnections: wire.reused, timing: wire.timing, sample: sample}
	e.collector.record(metric)
	return stepResult{success: success, extracted: extracted}
}

func (e *engine) feederRow(vu *vuState, iteration uint64) map[string]string {
	f := e.plan.DataFeeder
	if f == nil || len(f.Rows) == 0 {
		return nil
	}
	index := 0
	if f.Mode == FeederRandom {
		seed := e.plan.Seed
		// Iteration-derived randomness is independent of goroutine scheduling.
		index = rand.New(rand.NewSource(seed + int64(iteration)*1_000_003)).Intn(len(f.Rows))
	} else {
		if iteration > 0 {
			index = int((iteration - 1) % uint64(len(f.Rows)))
		}
	}
	return f.Rows[index]
}

func (e *engine) executor(vu int) (*httpexec.Executor, bool, error) {
	key := 0
	if e.plan.Transport.CookieJarPerVU {
		key = vu
	}
	e.mu.Lock()
	jar := e.jars[key]
	if jar == nil {
		var err error
		jar, err = newBoundedCookieJar()
		if err != nil {
			e.mu.Unlock()
			return nil, false, err
		}
		e.jars[key] = jar
		if key != 0 {
			if setupJar := e.jars[0]; setupJar != nil {
				for _, seed := range setupJar.Seeds() {
					jar.SetCookies(seed.url, []*http.Cookie{seed.cookie})
				}
			}
		}
	}
	if e.plan.Transport.ConnectionMode != ConnectionCold {
		if existing := e.executors[key]; existing != nil {
			e.mu.Unlock()
			return existing, false, nil
		}
	}
	e.mu.Unlock()

	makeExecutor := func() *httpexec.Executor {
		transport := http.DefaultTransport.(*http.Transport).Clone()
		transport.DisableKeepAlives = e.plan.Transport.DisableKeepAlives
		if e.plan.Transport.ForceHTTP1 {
			transport.ForceAttemptHTTP2 = false
			transport.TLSNextProto = map[string]func(string, *tls.Conn) http.RoundTripper{}
		}
		client := &http.Client{Transport: transport, Jar: jar}
		return httpexec.NewExecutor(httpexec.ExecutorConfig{Client: client, MaxResponseHeaderBytes: e.plan.Transport.ResponseHeaderLimit})
	}
	if e.plan.Transport.ConnectionMode == ConnectionCold {
		return makeExecutor(), true, nil
	}
	x := makeExecutor()
	e.mu.Lock()
	defer e.mu.Unlock()
	if existing := e.executors[key]; existing != nil {
		x.CloseIdleConnections()
		return existing, false, nil
	}
	e.executors[key] = x
	return x, false, nil
}

func (e *engine) cookieJarError(vu int) error {
	key := 0
	if e.plan.Transport.CookieJarPerVU {
		key = vu
	}
	e.mu.Lock()
	jar := e.jars[key]
	e.mu.Unlock()
	if jar == nil {
		return nil
	}
	return jar.Error()
}
func redirectPolicy(follow bool) httpexec.RedirectPolicy {
	if follow {
		return httpexec.FollowRedirects
	}
	return httpexec.StopAtFirstResponse
}

func hasHeader(headers []httpexec.HeaderField, name string) bool {
	for _, header := range headers {
		if strings.EqualFold(header.Name, name) {
			return true
		}
	}
	return false
}

func resolveRequest(in Request, vars map[string]string, transport Transport) (httpexec.Request, error) {
	resolve := func(value string, maximum int64) (string, error) {
		out, missing, err := requesttemplate.Resolve(value, vars, requesttemplate.Options{MaxBytes: maximum})
		if err != nil {
			return "", err
		}
		if len(missing) > 0 {
			return "", fmt.Errorf("unresolved variables: %s", strings.Join(missing, ", "))
		}
		return out, nil
	}
	method, err := resolve(in.Method, 64)
	if err != nil {
		return httpexec.Request{}, err
	}
	rawURL, err := resolve(in.URL, 64<<10)
	if err != nil {
		return httpexec.Request{}, err
	}
	if err = validateURL(rawURL); err != nil {
		return httpexec.Request{}, err
	}
	body, err := resolve(in.Body, transport.RequestBodyLimitBytes)
	if err != nil {
		return httpexec.Request{}, err
	}
	headers := make([]httpexec.HeaderField, len(in.Headers))
	headerBytes := int64(0)
	for i, h := range in.Headers {
		headers[i].Name = h.Name
		headers[i].Value, err = resolve(h.Value, 64<<10)
		if err != nil {
			return httpexec.Request{}, fmt.Errorf("header %q: %w", h.Name, err)
		}
		headerBytes += int64(len(h.Name) + len(headers[i].Value))
		if headerBytes > maxResolvedHeaders {
			return httpexec.Request{}, fmt.Errorf("resolved request headers exceed %d bytes", maxResolvedHeaders)
		}
	}
	return httpexec.Request{Method: strings.ToUpper(strings.TrimSpace(method)), URL: rawURL, Headers: headers, Body: []byte(body)}, nil
}

func (e *engine) extractValues(response httpexec.Response, extractors []Extractor, current map[string]string) (map[string]string, error) {
	if len(extractors) == 0 {
		return nil, nil
	}
	out := map[string]string{}
	projected := cloneMap(current)
	var jsonRoot any
	jsonLoaded := false
	jsonValid := false
	for _, ex := range extractors {
		var value string
		var found bool
		switch ex.Source {
		case ExtractorHeader:
			values, exists := response.Headers[http.CanonicalHeaderKey(ex.Path)]
			if exists && len(values) > 0 {
				value = values[0]
				found = true
			}
		case ExtractorCookie:
			for _, c := range response.Cookies {
				if c.Name == ex.Path {
					value = c.Value
					found = true
					break
				}
			}
		case ExtractorRegex:
			if len(response.Body) > maxExtractorInputBytes {
				return nil, fmt.Errorf("regex extractor input exceeds %d bytes", maxExtractorInputBytes)
			}
			m := e.extractorRegex[ex.Pattern].FindSubmatch(response.Body)
			if m != nil && ex.Group < len(m) {
				value = string(m[ex.Group])
				found = true
			}
		case ExtractorJSONPath:
			if !jsonLoaded {
				if len(response.Body) > maxExtractorInputBytes {
					return nil, fmt.Errorf("JSON extractor input exceeds %d bytes", maxExtractorInputBytes)
				}
				jsonLoaded = true
				decoder := json.NewDecoder(bytes.NewReader(response.Body))
				decoder.UseNumber()
				if decoder.Decode(&jsonRoot) == nil {
					var trailing any
					jsonValid = decoder.Decode(&trailing) == io.EOF
				}
			}
			v, ok := e.extractorJSON[ex.Path].Lookup(jsonRoot)
			ok = ok && jsonValid
			if ok {
				value = stringify(v)
				found = true
			}
		}
		if !found {
			if ex.Default != nil {
				value = *ex.Default
				found = true
			} else if ex.Required {
				return nil, fmt.Errorf("required extractor %q found no value", ex.Name)
			}
		}
		if found {
			if _, exists := current[ex.Name]; exists && !ex.Overwrite {
				continue
			}
			if len(value) > maxExtractedValueBytes {
				return nil, fmt.Errorf("extractor %q value exceeds %d bytes", ex.Name, maxExtractedValueBytes)
			}
			projected[ex.Name] = value
			if variableMapBytes(projected) > maxVUVariableBytes {
				return nil, fmt.Errorf("extractor %q exceeds per-VU variable budget of %d bytes", ex.Name, maxVUVariableBytes)
			}
			out[ex.Name] = value
		}
	}
	return out, nil
}

func stringify(v any) string {
	switch x := v.(type) {
	case string:
		return x
	case json.Number:
		return x.String()
	case nil:
		return "null"
	default:
		b, _ := json.Marshal(x)
		return string(b)
	}
}
func classifyError(err error, checks []assertions.Result) string {
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) || strings.Contains(strings.ToLower(err.Error()), "timeout") {
			return "timeout"
		}
		if errors.Is(err, context.Canceled) {
			return "canceled"
		}
		if strings.Contains(err.Error(), "unexpected HTTP status") {
			return "http_status"
		}
		if strings.Contains(err.Error(), "extractor") {
			return "extractor"
		}
		return "transport"
	}
	for _, r := range checks {
		if !r.Passed || r.Error != "" {
			return "assertion"
		}
	}
	return ""
}
func cloneMap(src map[string]string) map[string]string {
	dst := make(map[string]string, len(src))
	for k, v := range src {
		dst[k] = v
	}
	return dst
}
func mergeInto(dst, src map[string]string) {
	for k, v := range src {
		dst[k] = v
	}
}
func mergedTags(a, b map[string]string) map[string]string {
	x := cloneMap(a)
	mergeInto(x, b)
	return x
}
func waitContext(ctx context.Context, d time.Duration) bool {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-t.C:
		return true
	}
}
func safeAssertionResults(in []assertions.Result) ([]assertions.Result, bool) {
	truncated := len(in) > maxSampleAssertions
	if truncated {
		in = in[:maxSampleAssertions]
	}
	out := append([]assertions.Result(nil), in...)
	for i, r := range out {
		// Samples are routinely exported. Preserve numeric status/duration
		// evidence, but redact arbitrary response/header/JSON values even when
		// their field names do not look sensitive.
		if r.Assertion.Target != assertions.TargetStatus && r.Assertion.Target != assertions.TargetDurationMS {
			out[i].Actual = "[REDACTED]"
			out[i].Assertion.Expected = "[REDACTED]"
		}
		if !r.Passed {
			out[i].Message = "assertion failed"
		}
		if r.Error != "" {
			out[i].Error = "assertion could not be evaluated"
		}
	}
	return out, truncated
}

func boundedSampleTags(tags map[string]string) (map[string]string, bool) {
	if len(tags) == 0 {
		return nil, false
	}
	keys := StableKeys(tags)
	truncated := len(keys) > maxSampleTags
	if len(keys) > maxSampleTags {
		keys = keys[:maxSampleTags]
	}
	out := make(map[string]string, len(keys))
	for _, key := range keys {
		value := tags[key]
		if len(value) > maxSampleTagValueLen {
			value = value[:maxSampleTagValueLen]
			truncated = true
		}
		out[key] = value
	}
	return out, truncated
}

type wireMeasurement struct {
	requests uint64
	reused   uint64
	timing   RequestTiming
}

type wireTrace struct {
	mu                     sync.Mutex
	started                time.Time
	dnsStarted, tlsStarted time.Time
	connectStarted         map[string]time.Time
	gotConnection          time.Time
	firstByte              time.Time
	measurement            wireMeasurement
}

func newWireTrace(started time.Time) *wireTrace {
	return &wireTrace{started: started, connectStarted: map[string]time.Time{}}
}

func (t *wireTrace) clientTrace() *httptrace.ClientTrace {
	return &httptrace.ClientTrace{
		DNSStart: func(httptrace.DNSStartInfo) {
			t.mu.Lock()
			t.dnsStarted = time.Now()
			t.mu.Unlock()
		},
		DNSDone: func(httptrace.DNSDoneInfo) {
			t.mu.Lock()
			if !t.dnsStarted.IsZero() {
				t.measurement.timing.DNSMS += milliseconds(time.Since(t.dnsStarted))
				t.dnsStarted = time.Time{}
			}
			t.mu.Unlock()
		},
		ConnectStart: func(network, address string) {
			t.mu.Lock()
			t.connectStarted[network+"\x00"+address] = time.Now()
			t.mu.Unlock()
		},
		ConnectDone: func(network, address string, _ error) {
			t.mu.Lock()
			key := network + "\x00" + address
			if started := t.connectStarted[key]; !started.IsZero() {
				t.measurement.timing.ConnectMS += milliseconds(time.Since(started))
				delete(t.connectStarted, key)
			}
			t.mu.Unlock()
		},
		TLSHandshakeStart: func() {
			t.mu.Lock()
			t.tlsStarted = time.Now()
			t.mu.Unlock()
		},
		TLSHandshakeDone: func(_ tls.ConnectionState, _ error) {
			t.mu.Lock()
			if !t.tlsStarted.IsZero() {
				t.measurement.timing.TLSMS += milliseconds(time.Since(t.tlsStarted))
				t.tlsStarted = time.Time{}
			}
			t.mu.Unlock()
		},
		GotConn: func(info httptrace.GotConnInfo) {
			t.mu.Lock()
			t.gotConnection = time.Now()
			if info.Reused {
				t.measurement.reused++
			}
			t.mu.Unlock()
		},
		WroteRequest: func(httptrace.WroteRequestInfo) {
			t.mu.Lock()
			t.measurement.requests++
			if !t.gotConnection.IsZero() {
				t.measurement.timing.WriteMS += milliseconds(time.Since(t.gotConnection))
				t.gotConnection = time.Time{}
			}
			t.mu.Unlock()
		},
		GotFirstResponseByte: func() {
			t.mu.Lock()
			t.firstByte = time.Now()
			t.measurement.timing.TTFBMS = milliseconds(t.firstByte.Sub(t.started))
			t.mu.Unlock()
		},
	}
}

func (t *wireTrace) finish(total time.Duration) wireMeasurement {
	t.mu.Lock()
	defer t.mu.Unlock()
	if total <= 0 {
		total = time.Since(t.started)
	}
	if !t.firstByte.IsZero() {
		firstByteElapsed := t.firstByte.Sub(t.started)
		if total > firstByteElapsed {
			t.measurement.timing.DownloadMS = milliseconds(total - firstByteElapsed)
		}
	}
	return t.measurement
}

func milliseconds(duration time.Duration) float64 {
	return float64(duration) / float64(time.Millisecond)
}
