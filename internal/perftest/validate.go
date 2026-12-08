package perftest

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"validex/internal/assertions"
	"validex/internal/httpexec"
)

var (
	ErrInvalidPlan    = errors.New("performance test plan is invalid")
	ErrRunNotFound    = errors.New("performance test run was not found")
	ErrManagerClosed  = errors.New("performance test manager is closed")
	ErrRunCapacity    = errors.New("performance test run capacity reached")
	ErrMemoryCapacity = errors.New("performance test memory budget reached")
)

type Limits struct {
	MaxRuns                int     `json:"maxRuns"`
	MaxSteps               int     `json:"maxSteps"`
	MaxStages              int     `json:"maxStages"`
	MaxVUs                 int     `json:"maxVUs"`
	MaxRatePerSecond       float64 `json:"maxRatePerSecond"`
	MaxIterations          int64   `json:"maxIterations"`
	MaxDurationMS          int64   `json:"maxDurationMs"`
	MaxSamples             int     `json:"maxSamples"`
	MaxTimeBuckets         int     `json:"maxTimeBuckets"`
	TimeBucketWidthMS      int64   `json:"timeBucketWidthMs"`
	MaxVariables           int     `json:"maxVariables"`
	MaxDataRows            int     `json:"maxDataRows"`
	MaxAssertionsPerStep   int     `json:"maxAssertionsPerStep"`
	MaxExtractorsPerStep   int     `json:"maxExtractorsPerStep"`
	MaxEstimatedRunBytes   int64   `json:"maxEstimatedRunBytes"`
	MaxEstimatedTotalBytes int64   `json:"maxEstimatedTotalBytes"`
	MaxRetainedReportBytes int64   `json:"maxRetainedReportBytes"`
}

const (
	maxEncodedPlanBytes    = 8 << 20
	maxVUVariableBytes     = 256 << 10
	maxExtractedValueBytes = 64 << 10
	maxExtractorInputBytes = 4 << 20
	// MaxEncodedReportBytes leaves 8 MiB for the sidecar response envelope and
	// future additive metadata under its 64 MiB frame ceiling.
	MaxEncodedReportBytes     = 56 << 20
	maxPerformanceReportBytes = MaxEncodedReportBytes
	responseMemoryMultiplier  = 8
)

const (
	maxJSONSafeInteger   int64 = 1<<53 - 1
	defaultMaxIterations int64 = 10_000_000
)

func DefaultLimits() Limits {
	return Limits{MaxRuns: 32, MaxSteps: 100, MaxStages: 64, MaxVUs: 1000,
		MaxRatePerSecond: 100000, MaxIterations: defaultMaxIterations,
		MaxDurationMS: int64((24 * time.Hour) / time.Millisecond), MaxSamples: 500,
		MaxTimeBuckets: 3600, TimeBucketWidthMS: 1000, MaxVariables: 512,
		MaxDataRows: 100_000, MaxAssertionsPerStep: 100, MaxExtractorsPerStep: 100,
		MaxEstimatedRunBytes: 512 << 20, MaxEstimatedTotalBytes: 512 << 20,
		MaxRetainedReportBytes: 128 << 20}
}

func normalizedLimits(in Limits) Limits {
	d := DefaultLimits()
	if in.MaxRuns > 0 {
		d.MaxRuns = in.MaxRuns
	}
	if in.MaxSteps > 0 {
		d.MaxSteps = in.MaxSteps
	}
	if in.MaxStages > 0 {
		d.MaxStages = in.MaxStages
	}
	if in.MaxVUs > 0 {
		d.MaxVUs = in.MaxVUs
	}
	if in.MaxRatePerSecond > 0 {
		d.MaxRatePerSecond = in.MaxRatePerSecond
	}
	if in.MaxIterations > 0 {
		d.MaxIterations = in.MaxIterations
	}
	if in.MaxDurationMS > 0 {
		d.MaxDurationMS = in.MaxDurationMS
	}
	if in.MaxSamples > 0 {
		d.MaxSamples = in.MaxSamples
	}
	if in.MaxTimeBuckets > 0 {
		d.MaxTimeBuckets = in.MaxTimeBuckets
	}
	if in.TimeBucketWidthMS > 0 {
		d.TimeBucketWidthMS = in.TimeBucketWidthMS
	}
	if in.MaxVariables > 0 {
		d.MaxVariables = in.MaxVariables
	}
	if in.MaxDataRows > 0 {
		d.MaxDataRows = in.MaxDataRows
	}
	if in.MaxAssertionsPerStep > 0 {
		d.MaxAssertionsPerStep = in.MaxAssertionsPerStep
	}
	if in.MaxExtractorsPerStep > 0 {
		d.MaxExtractorsPerStep = in.MaxExtractorsPerStep
	}
	if in.MaxEstimatedRunBytes > 0 {
		d.MaxEstimatedRunBytes = in.MaxEstimatedRunBytes
	}
	if in.MaxEstimatedTotalBytes > 0 {
		d.MaxEstimatedTotalBytes = in.MaxEstimatedTotalBytes
	}
	if in.MaxRetainedReportBytes > 0 {
		d.MaxRetainedReportBytes = in.MaxRetainedReportBytes
	}
	return d
}

func ValidatePlan(plan Plan) error {
	owned, err := clonePlan(plan)
	if err != nil {
		return invalid("plan cannot be cloned: %v", err)
	}
	return validatePlan(normalizePlan(owned), DefaultLimits())
}

func validatePlan(plan Plan, limits Limits) error {
	limits = normalizedLimits(limits)
	if limits.MaxIterations > maxJSONSafeInteger {
		return invalid("max iteration limit must be a JSON-safe integer no greater than %d", maxJSONSafeInteger)
	}
	if plan.Version != PlanVersionV1 {
		return invalid("version must be %q", PlanVersionV1)
	}
	if plan.Seed < -maxJSONSafeInteger || plan.Seed > maxJSONSafeInteger {
		return invalid("seed must be a JSON-safe integer between %d and %d", -maxJSONSafeInteger, maxJSONSafeInteger)
	}
	if len(plan.Scenario.Steps) == 0 {
		return invalid("scenario must contain at least one step")
	}
	if len(plan.Workload.Stages) == 0 {
		return invalid("workload must contain at least one stage")
	}
	if len(plan.Setup)+len(plan.Scenario.Steps)+len(plan.Teardown) > limits.MaxSteps {
		return invalid("step count exceeds %d", limits.MaxSteps)
	}
	if len(plan.Workload.Stages) > limits.MaxStages {
		return invalid("stage count exceeds %d", limits.MaxStages)
	}
	if len(plan.Thresholds) > 256 {
		return invalid("threshold count exceeds 256")
	}
	if len(plan.Name) > 512 {
		return invalid("name exceeds 512 bytes")
	}
	encodedPlan, err := json.Marshal(plan)
	if err != nil {
		return invalid("plan cannot be encoded: %v", err)
	}
	if len(encodedPlan) > maxEncodedPlanBytes {
		return invalid("encoded plan exceeds %d bytes", maxEncodedPlanBytes)
	}
	if err := validateVariables("plan", plan.Variables, limits); err != nil {
		return err
	}
	if variableMapBytes(plan.Variables) > maxVUVariableBytes {
		return invalid("plan variables exceed per-VU budget of %d bytes", maxVUVariableBytes)
	}
	if err := validateTags("plan", plan.Tags); err != nil {
		return err
	}
	if err := validateCorrelation(plan); err != nil {
		return err
	}
	if err := validateWorkerShard(plan, limits); err != nil {
		return err
	}
	if plan.DataFeeder != nil {
		if len(plan.DataFeeder.Rows) == 0 || len(plan.DataFeeder.Rows) > limits.MaxDataRows {
			return invalid("data feeder row count must be between 1 and %d", limits.MaxDataRows)
		}
		if plan.DataFeeder.Mode != "" && plan.DataFeeder.Mode != FeederSequential && plan.DataFeeder.Mode != FeederRandom {
			return invalid("unsupported data feeder mode %q", plan.DataFeeder.Mode)
		}
		for i, row := range plan.DataFeeder.Rows {
			if err := validateVariables(fmt.Sprintf("dataFeeder.rows[%d]", i), row, limits); err != nil {
				return err
			}
			if variableMapBytes(row) > maxVUVariableBytes {
				return invalid("dataFeeder.rows[%d] exceeds per-VU variable budget of %d bytes", i, maxVUVariableBytes)
			}
		}
	}
	if variableDataBytes(plan) > 32<<20 {
		return invalid("variables and inline feeder data exceed 33554432 bytes")
	}
	ids := map[string]bool{}
	scenarioIDs := map[string]bool{}
	maxStepVariableBytes := int64(0)
	requestBodyLimit := plan.Transport.RequestBodyLimitBytes
	if requestBodyLimit == 0 {
		requestBodyLimit = 4 << 20
	}
	for group, steps := range map[string][]Step{"setup": plan.Setup, "scenario": plan.Scenario.Steps, "teardown": plan.Teardown} {
		for i, step := range steps {
			where := fmt.Sprintf("%s[%d]", group, i)
			if step.ID == "" || len(step.ID) > 4096 || strings.ContainsAny(step.ID, "\r\n") {
				return invalid("%s id must be 1-4096 bytes without line breaks", where)
			}
			if ids[step.ID] {
				return invalid("step id %q is duplicated", step.ID)
			}
			ids[step.ID] = true
			if group == "scenario" {
				scenarioIDs[step.ID] = true
			}
			if err := validateStep(where, step, limits); err != nil {
				return err
			}
			if bytes := variableMapBytes(step.Variables); bytes > maxStepVariableBytes {
				maxStepVariableBytes = bytes
			}
			if int64(len(step.Request.Body)) > requestBodyLimit {
				return invalid("%s request body exceeds %d bytes", where, requestBodyLimit)
			}
		}
	}
	maxFeederVariableBytes := int64(0)
	if plan.DataFeeder != nil {
		for _, row := range plan.DataFeeder.Rows {
			if bytes := variableMapBytes(row); bytes > maxFeederVariableBytes {
				maxFeederVariableBytes = bytes
			}
		}
	}
	if variableMapBytes(plan.Variables)+maxFeederVariableBytes+maxStepVariableBytes > maxVUVariableBytes {
		return invalid("merged plan, feeder, and step variables exceed per-VU budget of %d bytes", maxVUVariableBytes)
	}
	for i, stage := range plan.Workload.Stages {
		if err := validateStage(i, stage, limits); err != nil {
			return err
		}
	}
	iterationLimit := limits.MaxIterations
	if plan.Shard != nil {
		iterationLimit = partitionInt64(iterationLimit, plan.Shard.Index, plan.Shard.Count)
	}
	var boundedIterations int64
	for index, stage := range plan.Workload.Stages {
		stageIterations := plannedStageIterations(stage)
		if plan.Shard != nil && stage.Iterations == 0 && stageIterations > 0 {
			stageIterations = partitionRangeInt64(int64(plan.Shard.StageIterationOffsets[index]), stageIterations, plan.Shard.Index, plan.Shard.Count)
		}
		if stageIterations > iterationLimit-boundedIterations {
			return invalid("workload stages would offer more than %d total iterations (at stage[%d])", iterationLimit, index)
		}
		boundedIterations += stageIterations
	}
	if plan.Transport.ConnectionMode != "" && plan.Transport.ConnectionMode != ConnectionWarm && plan.Transport.ConnectionMode != ConnectionCold {
		return invalid("unsupported connectionMode %q", plan.Transport.ConnectionMode)
	}
	if plan.Transport.RequestBodyLimitBytes < 0 || plan.Transport.RequestBodyLimitBytes > 16<<20 || plan.Transport.ResponseBodyLimitBytes < 0 || plan.Transport.ResponseBodyLimitBytes > 16<<20 || plan.Transport.ResponseHeaderLimit < 0 || plan.Transport.ResponseHeaderLimit > 4<<20 || plan.Transport.MaxContentEncodings < 0 || plan.Transport.MaxContentEncodings > 4 {
		return invalid("transport limits are out of range")
	}
	estimatedBytes, err := estimateRunMemoryBytes(plan, len(encodedPlan))
	if err != nil {
		return invalid("memory estimate is out of range")
	}
	if estimatedBytes > limits.MaxEstimatedRunBytes {
		return invalid("estimated peak memory %d bytes exceeds run budget %d; lower VUs, response/header limits, or request body limits", estimatedBytes, limits.MaxEstimatedRunBytes)
	}
	tagPairs := map[string]bool{}
	for k, v := range plan.Tags {
		tagPairs[k+"\x00"+v] = true
	}
	for _, steps := range [][]Step{plan.Setup, plan.Scenario.Steps, plan.Teardown} {
		for _, step := range steps {
			for k, v := range step.Tags {
				tagPairs[k+"\x00"+v] = true
			}
		}
	}
	if len(tagPairs) > 512 {
		return invalid("tag breakdown cardinality exceeds 512")
	}
	if plan.Transport.DefaultTimeoutMS < 0 || plan.Transport.DefaultTimeoutMS > limits.MaxDurationMS {
		return invalid("transport defaultTimeoutMs is out of range")
	}
	for i, threshold := range plan.Thresholds {
		if len(threshold.Name) > 1024 || len(threshold.Scope.TagKey) > 128 || len(threshold.Scope.TagValue) > 1024 {
			return invalid("threshold[%d] metadata is too large", i)
		}
		if !validThresholdMetric(threshold.Metric) {
			return invalid("threshold[%d] has unsupported metric %q", i, threshold.Metric)
		}
		if !validThresholdOperator(threshold.Operator) {
			return invalid("threshold[%d] has unsupported operator %q", i, threshold.Operator)
		}
		if math.IsNaN(threshold.Value) || math.IsInf(threshold.Value, 0) {
			return invalid("threshold[%d] value must be finite", i)
		}
		if threshold.Value < 0 {
			return invalid("threshold[%d] value cannot be negative", i)
		}
		if (threshold.Metric == MetricErrorRate || threshold.Metric == MetricSuccessRate || threshold.Metric == MetricCheckFailureRate) && threshold.Value > 1 {
			return invalid("threshold[%d] rate value must be between 0 and 1", i)
		}
		if threshold.Scope.StepID != "" && !scenarioIDs[threshold.Scope.StepID] {
			return invalid("threshold[%d] references unknown scenario step %q", i, threshold.Scope.StepID)
		}
		if threshold.Scope.StageIndex != nil && (*threshold.Scope.StageIndex < 0 || *threshold.Scope.StageIndex >= len(plan.Workload.Stages)) {
			return invalid("threshold[%d] references unknown stage index %d", i, *threshold.Scope.StageIndex)
		}
		if (threshold.Scope.TagKey == "") != (threshold.Scope.TagValue == "") {
			return invalid("threshold[%d] tag scope requires tagKey and tagValue", i)
		}
		scopeCount := 0
		if threshold.Scope.StepID != "" {
			scopeCount++
		}
		if threshold.Scope.StageIndex != nil {
			scopeCount++
		}
		if threshold.Scope.TagKey != "" {
			scopeCount++
		}
		if scopeCount > 1 {
			return invalid("threshold[%d] must use only one of stepId, stageIndex, or tag scope", i)
		}
		if scopeCount > 0 && (threshold.Metric == MetricDroppedIterations || threshold.Metric == MetricThroughputPerSec) {
			return invalid("threshold[%d] metric %q only supports global scope", i, threshold.Metric)
		}
	}
	return nil
}

func validateCorrelation(plan Plan) error {
	config := plan.Correlation
	hasNames := config.RunIDHeader != "" || config.IterationHeader != "" || config.VUHeader != "" || config.StepIDHeader != "" || config.WorkerHeader != ""
	if !config.Enabled {
		if hasNames {
			return invalid("correlation header names require correlation.enabled")
		}
		return nil
	}
	config = normalizedCorrelation(config)
	names := []string{config.RunIDHeader, config.IterationHeader, config.VUHeader, config.StepIDHeader, config.WorkerHeader}
	seen := make(map[string]struct{}, len(names))
	for _, name := range names {
		if !validHeaderName(name) || sensitiveKey(name) {
			return invalid("correlation header name %q is invalid", name)
		}
		key := strings.ToLower(name)
		if _, exists := seen[key]; exists {
			return invalid("correlation header name %q is duplicated", name)
		}
		seen[key] = struct{}{}
	}
	for _, steps := range [][]Step{plan.Setup, plan.Scenario.Steps, plan.Teardown} {
		for _, step := range steps {
			for _, header := range step.Request.Headers {
				if _, exists := seen[strings.ToLower(header.Name)]; exists {
					return invalid("correlation header %q conflicts with step %q", header.Name, step.ID)
				}
			}
		}
	}
	return nil
}

func validateStep(where string, step Step, limits Limits) error {
	if len(step.Assertions) > limits.MaxAssertionsPerStep || len(step.Extractors) > limits.MaxExtractorsPerStep {
		return invalid("%s has too many assertions or extractors", where)
	}
	if err := validateVariables(where, step.Variables, limits); err != nil {
		return err
	}
	if err := validateTags(where, step.Tags); err != nil {
		return err
	}
	if step.ThinkTimeMS < 0 || step.ThinkTimeMS > limits.MaxDurationMS {
		return invalid("%s thinkTimeMs is out of range", where)
	}
	if len(step.Name) > 1024 {
		return invalid("%s name exceeds 1024 bytes", where)
	}
	method := step.Request.Method
	if method == "" {
		return invalid("%s request method is required", where)
	}
	if len(method) > 64 {
		return invalid("%s request method exceeds 64 bytes", where)
	}
	if !validHTTPToken(method) {
		return invalid("%s request method is invalid", where)
	}
	if step.Request.URL == "" {
		return invalid("%s request URL is required", where)
	}
	if len(step.Request.URL) > 64<<10 {
		return invalid("%s request URL exceeds 65536 bytes", where)
	}
	if len(step.Request.Headers) > 256 {
		return invalid("%s has more than 256 headers", where)
	}
	for j, h := range step.Request.Headers {
		if !validHeaderName(h.Name) {
			return invalid("%s header[%d] name is invalid", where, j)
		}
		if len(h.Value) > 64<<10 || !validHTTPHeaderValue(h.Value) {
			return invalid("%s header[%d] value is invalid", where, j)
		}
	}
	if err := validateLiteralSpecialHeaders(where, step.Request); err != nil {
		return err
	}
	// Templates are validated again after resolution. Validate literal URLs now.
	if !strings.Contains(step.Request.URL, "{{") {
		if err := validateURL(step.Request.URL); err != nil {
			return invalid("%s request URL: %v", where, err)
		}
	}
	if step.Request.TimeoutMS < 0 || step.Request.TimeoutMS > limits.MaxDurationMS {
		return invalid("%s timeoutMs is out of range", where)
	}
	for j, check := range step.Assertions {
		if len(check.ID) > 1024 || len(check.Name) > 1024 || len(check.Path) > 1024 {
			return invalid("%s assertion[%d] metadata exceeds 1024 bytes", where, j)
		}
		if err := assertions.Validate(check); err != nil {
			return invalid("%s assertion[%d]: %v", where, j, err)
		}
	}
	seen := map[string]bool{}
	for j, ex := range step.Extractors {
		if ex.Name == "" || !validVariableName(ex.Name) {
			return invalid("%s extractor[%d] name is invalid", where, j)
		}
		if seen[ex.Name] {
			return invalid("%s extractor name %q is duplicated", where, ex.Name)
		}
		seen[ex.Name] = true
		if ex.Default != nil && len(*ex.Default) > maxExtractedValueBytes {
			return invalid("%s extractor[%d] default exceeds %d bytes", where, j, maxExtractedValueBytes)
		}
		if len(ex.Path) > 4<<10 {
			return invalid("%s extractor[%d] path exceeds 4096 bytes", where, j)
		}
		switch ex.Source {
		case ExtractorHeader:
			if strings.TrimSpace(ex.Path) == "" {
				return invalid("%s extractor[%d] path is required", where, j)
			}
			if !validHeaderName(ex.Path) {
				return invalid("%s extractor[%d] header name is invalid", where, j)
			}
		case ExtractorCookie:
			if len(ex.Path) > 256 || (&http.Cookie{Name: ex.Path, Value: "value"}).Valid() != nil {
				return invalid("%s extractor[%d] cookie name is invalid", where, j)
			}
		case ExtractorJSONPath:
			if _, err := assertions.CompileJSONPath(ex.Path); err != nil {
				return invalid("%s extractor[%d] JSON path: %v", where, j, err)
			}
		case ExtractorRegex:
			if len(ex.Pattern) == 0 || len(ex.Pattern) > 4096 {
				return invalid("%s extractor[%d] pattern is invalid", where, j)
			}
			rx, err := regexp.Compile(ex.Pattern)
			if err != nil {
				return invalid("%s extractor[%d]: %v", where, j, err)
			}
			if ex.Group < 0 || ex.Group > rx.NumSubexp() {
				return invalid("%s extractor[%d] group is out of range", where, j)
			}
		default:
			return invalid("%s extractor[%d] source %q is unsupported", where, j, ex.Source)
		}
	}
	return nil
}

func validateLiteralSpecialHeaders(where string, request Request) error {
	var hostCount, contentLengthCount, transferEncodingCount int
	for _, header := range request.Headers {
		templated := strings.Contains(header.Value, "{{")
		switch {
		case strings.EqualFold(header.Name, "Host"):
			hostCount++
			if hostCount > 1 {
				return invalid("%s request contains more than one Host header", where)
			}
			if !templated && !httpexec.ValidHostHeaderValue(header.Value) {
				return invalid("%s Host header is invalid", where)
			}
		case strings.EqualFold(header.Name, "Content-Length"):
			contentLengthCount++
			if contentLengthCount > 1 {
				return invalid("%s request contains more than one Content-Length header", where)
			}
			if transferEncodingCount > 0 {
				return invalid("%s cannot combine Content-Length and Transfer-Encoding", where)
			}
			if templated {
				continue
			}
			declared, err := strconv.ParseUint(strings.Trim(header.Value, " \t"), 10, 63)
			if err != nil {
				return invalid("%s Content-Length must be a non-negative integer", where)
			}
			if !strings.Contains(request.Body, "{{") && declared != uint64(len(request.Body)) {
				return invalid("%s Content-Length does not match the request body", where)
			}
			if declared == 0 &&
				(strings.EqualFold(request.Method, http.MethodGet) || strings.EqualFold(request.Method, http.MethodHead)) {
				return invalid("%s cannot preserve an explicit zero Content-Length for this method", where)
			}
		case strings.EqualFold(header.Name, "Transfer-Encoding"):
			transferEncodingCount++
			if transferEncodingCount > 1 {
				return invalid("%s request contains more than one Transfer-Encoding header", where)
			}
			if contentLengthCount > 0 {
				return invalid("%s cannot combine Content-Length and Transfer-Encoding", where)
			}
			if templated {
				continue
			}
			if !strings.EqualFold(strings.Trim(header.Value, " \t"), "chunked") {
				return invalid("%s only supports chunked Transfer-Encoding", where)
			}
			if !httpexec.MethodAllowsBody(request.Method) {
				return invalid("%s method cannot use chunked Transfer-Encoding", where)
			}
		case strings.EqualFold(header.Name, "Trailer"):
			return invalid("%s Trailer headers are unsupported", where)
		}
	}
	return nil
}

func validHTTPHeaderValue(value string) bool {
	for index := 0; index < len(value); index++ {
		character := value[index]
		if character < ' ' && character != '\t' || character == 0x7f {
			return false
		}
	}
	return true
}

func validHTTPToken(value string) bool {
	if value == "" {
		return false
	}
	for index := 0; index < len(value); index++ {
		character := value[index]
		switch {
		case character >= 'a' && character <= 'z':
		case character >= 'A' && character <= 'Z':
		case character >= '0' && character <= '9':
		case strings.ContainsRune("!#$%&'*+-.^_`|~", rune(character)):
		default:
			return false
		}
	}
	return true
}

func validateStage(i int, stage Stage, limits Limits) error {
	if len(stage.Name) > 1024 {
		return invalid("stage[%d] name exceeds 1024 bytes", i)
	}
	if stage.DurationMS <= 0 && stage.Iterations <= 0 {
		return invalid("stage[%d] requires durationMs or iterations", i)
	}
	if stage.DurationMS < 0 || stage.DurationMS > limits.MaxDurationMS || stage.Iterations < 0 || stage.Iterations > limits.MaxIterations {
		return invalid("stage[%d] duration or iterations is out of range", i)
	}
	switch stage.Model {
	case WorkloadConstantVUs:
		if stage.VUs < 1 || stage.VUs > limits.MaxVUs {
			return invalid("stage[%d] vus must be between 1 and %d", i, limits.MaxVUs)
		}
	case WorkloadRampingVUs:
		if stage.DurationMS <= 0 {
			return invalid("stage[%d] ramping-vus requires durationMs", i)
		}
		if stage.StartVUs < 0 || stage.TargetVUs < 0 || stage.StartVUs > limits.MaxVUs || stage.TargetVUs > limits.MaxVUs || (stage.StartVUs == 0 && stage.TargetVUs == 0) {
			return invalid("stage[%d] VU range is invalid", i)
		}
	case WorkloadConstantArrivalRate:
		if !validRate(stage.RatePerSecond, limits) {
			return invalid("stage[%d] ratePerSecond is invalid", i)
		}
		if stage.MaxVUs < 1 || stage.MaxVUs > limits.MaxVUs {
			return invalid("stage[%d] maxVUs must be between 1 and %d", i, limits.MaxVUs)
		}
		if stage.DurationMS > 0 && stage.Iterations == 0 && stage.RatePerSecond*(float64(stage.DurationMS)/1000) > float64(limits.MaxIterations) {
			return invalid("stage[%d] would offer more than %d iterations", i, limits.MaxIterations)
		}
	case WorkloadRampingArrivalRate:
		if stage.DurationMS <= 0 {
			return invalid("stage[%d] ramping-arrival-rate requires durationMs", i)
		}
		if !validRampRate(stage.StartRatePerSecond, limits) || !validRampRate(stage.TargetRatePerSecond, limits) || (stage.StartRatePerSecond == 0 && stage.TargetRatePerSecond == 0) {
			return invalid("stage[%d] arrival-rate range is invalid", i)
		}
		if stage.MaxVUs < 1 || stage.MaxVUs > limits.MaxVUs {
			return invalid("stage[%d] maxVUs must be between 1 and %d", i, limits.MaxVUs)
		}
		if stage.Iterations == 0 && ((stage.StartRatePerSecond+stage.TargetRatePerSecond)/2)*(float64(stage.DurationMS)/1000) > float64(limits.MaxIterations) {
			return invalid("stage[%d] would offer more than %d iterations", i, limits.MaxIterations)
		}
	default:
		return invalid("stage[%d] has unsupported model %q", i, stage.Model)
	}
	return nil
}

func validRate(v float64, l Limits) bool {
	return v > 0 && v <= l.MaxRatePerSecond && !math.IsNaN(v) && !math.IsInf(v, 0)
}
func validRampRate(v float64, l Limits) bool {
	return v >= 0 && v <= l.MaxRatePerSecond && !math.IsNaN(v) && !math.IsInf(v, 0)
}
func validThresholdMetric(m ThresholdMetric) bool {
	switch m {
	case MetricLatencyP50MS, MetricLatencyP90MS, MetricLatencyP95MS, MetricLatencyP99MS, MetricLatencyMeanMS, MetricLatencyMaxMS, MetricErrorRate, MetricSuccessRate, MetricCheckFailureRate, MetricThroughputPerSec, MetricDroppedIterations:
		return true
	}
	return false
}
func validThresholdOperator(o ThresholdOperator) bool {
	return o == ThresholdLT || o == ThresholdLTE || o == ThresholdGT || o == ThresholdGTE || o == ThresholdEQ
}
func validateTags(where string, tags map[string]string) error {
	if len(tags) > 64 {
		return invalid("%s has too many tags", where)
	}
	for k := range tags {
		if !validVariableName(k) {
			return invalid("%s tag name %q is invalid", where, k)
		}
	}
	for _, v := range tags {
		if len(v) > 1024 {
			return invalid("%s tag value exceeds 1024 bytes", where)
		}
	}
	return nil
}
func validateVariables(where string, vars map[string]string, l Limits) error {
	if len(vars) > l.MaxVariables {
		return invalid("%s has too many variables", where)
	}
	for k := range vars {
		if !validVariableName(k) {
			return invalid("%s variable name %q is invalid", where, k)
		}
	}
	for _, v := range vars {
		if len(v) > 1<<20 {
			return invalid("%s variable value exceeds 1048576 bytes", where)
		}
	}
	return nil
}

func variableDataBytes(plan Plan) int64 {
	var total int64
	add := func(values map[string]string) {
		for k, v := range values {
			total += int64(len(k) + len(v))
		}
	}
	add(plan.Variables)
	if plan.DataFeeder != nil {
		for _, row := range plan.DataFeeder.Rows {
			add(row)
		}
	}
	for _, steps := range [][]Step{plan.Setup, plan.Scenario.Steps, plan.Teardown} {
		for _, step := range steps {
			add(step.Variables)
		}
	}
	return total
}

func variableMapBytes(values map[string]string) int64 {
	var total int64
	for key, value := range values {
		total += int64(len(key) + len(value))
	}
	return total
}

func peakVUs(plan Plan) int64 {
	peak := 1
	for _, stage := range plan.Workload.Stages {
		current := 0
		switch stage.Model {
		case WorkloadConstantVUs:
			current = stage.VUs
		case WorkloadRampingVUs:
			current = max(stage.StartVUs, stage.TargetVUs)
		case WorkloadConstantArrivalRate, WorkloadRampingArrivalRate:
			current = stage.MaxVUs
		}
		if current > peak {
			peak = current
		}
	}
	return int64(peak)
}

func estimateRunMemoryBytes(plan Plan, encodedPlanBytes int) (int64, error) {
	// The executor can temporarily hold encoded, decoded and parsed forms of a
	// response. Keep a deliberately conservative multiplier and include bounded
	// headers, request interpolation, and per-VU variable state.
	requestBytes := int64(0)
	for _, steps := range [][]Step{plan.Setup, plan.Scenario.Steps, plan.Teardown} {
		for _, step := range steps {
			if step.Request.Body != "" {
				requestBytes = plan.Transport.RequestBodyLimitBytes * 2
				break
			}
		}
	}
	perVU, ok := checkedMemoryAdd(0, plan.Transport.ResponseBodyLimitBytes*responseMemoryMultiplier)
	if !ok {
		return 0, errors.New("response estimate overflow")
	}
	for _, value := range []int64{plan.Transport.ResponseHeaderLimit * 2, requestBytes, maxVUVariableBytes * 2, 128 << 10} {
		perVU, ok = checkedMemoryAdd(perVU, value)
		if !ok {
			return 0, errors.New("per-VU estimate overflow")
		}
	}
	if peakVUs(plan) > math.MaxInt64/perVU {
		return 0, errors.New("run estimate overflow")
	}
	total := peakVUs(plan) * perVU
	return checkedMemoryTotal(total, int64(encodedPlanBytes)*2+(32<<20))
}

func checkedMemoryAdd(left, right int64) (int64, bool) {
	if left < 0 || right < 0 || left > math.MaxInt64-right {
		return 0, false
	}
	return left + right, true
}

func checkedMemoryTotal(left, right int64) (int64, error) {
	value, ok := checkedMemoryAdd(left, right)
	if !ok {
		return 0, errors.New("memory estimate overflow")
	}
	return value, nil
}
func validVariableName(s string) bool {
	if s == "" || len(s) > 128 {
		return false
	}
	for i, r := range s {
		if !(r == '_' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || i > 0 && r >= '0' && r <= '9') {
			return false
		}
	}
	return true
}
func validateURL(raw string) error {
	u, err := url.ParseRequestURI(raw)
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return errors.New("must be an absolute http:// or https:// address")
	}
	if u.User != nil {
		return errors.New("cannot contain user information")
	}
	if u.Fragment != "" || strings.Contains(raw, "#") {
		return errors.New("cannot contain a fragment")
	}
	return nil
}
func invalid(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ErrInvalidPlan, fmt.Sprintf(format, args...))
}

func normalizePlan(plan Plan) Plan {
	if plan.Transport.ConnectionMode == "" {
		plan.Transport.ConnectionMode = ConnectionWarm
	}
	if plan.Transport.DefaultTimeoutMS == 0 {
		plan.Transport.DefaultTimeoutMS = 30_000
	}
	if plan.Transport.RequestBodyLimitBytes == 0 {
		plan.Transport.RequestBodyLimitBytes = 4 << 20
	}
	if plan.Transport.ResponseBodyLimitBytes == 0 {
		plan.Transport.ResponseBodyLimitBytes = 4 << 20
	}
	if plan.Transport.ResponseHeaderLimit == 0 {
		plan.Transport.ResponseHeaderLimit = 1 << 20
	}
	if plan.Transport.MaxContentEncodings == 0 {
		plan.Transport.MaxContentEncodings = 4
	}
	if plan.DataFeeder != nil && plan.DataFeeder.Mode == "" {
		plan.DataFeeder.Mode = FeederSequential
	}
	plan.Correlation = normalizedCorrelation(plan.Correlation)
	for i := range plan.Workload.Stages {
		if plan.Workload.Stages[i].Name == "" {
			plan.Workload.Stages[i].Name = fmt.Sprintf("stage-%d", i+1)
		}
	}
	return plan
}

func Fingerprint(plan Plan) (string, error) {
	plan = normalizePlan(plan)
	if err := ValidatePlan(plan); err != nil {
		return "", err
	}
	return fingerprintNormalized(plan)
}
func fingerprintNormalized(plan Plan) (string, error) {
	if plan.Shard != nil {
		return plan.Shard.SourceFingerprint, nil
	}
	return executionFingerprintNormalized(plan)
}

func executionFingerprintNormalized(plan Plan) (string, error) {
	protected := fingerprintPlan(plan)
	if protected.Shard != nil {
		protected.Shard.ExecutionFingerprint = ""
	}
	data, err := json.Marshal(protected)
	if err != nil {
		return "", fmt.Errorf("encode plan fingerprint: %w", err)
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:]), nil
}

// StableKeys is useful to adapters that present maps in deterministic order.
func StableKeys[V any](values map[string]V) []string {
	keys := make([]string, 0, len(values))
	for k := range values {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
