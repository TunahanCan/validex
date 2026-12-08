package perftest

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"validex/internal/httpexec"
)

const maxHookCorrelationHeaders = 16

var errCorrelationHeaders = errors.New("correlation headers could not be prepared")

// CorrelationContext is the intentionally small, non-secret context exposed to
// a CorrelationHook. Iteration and VU are globally unique within plans produced
// by ShardPlans. StageIndex is -1 for setup and teardown.
type CorrelationContext struct {
	RunID       RunID
	Iteration   uint64
	VU          int
	StepID      string
	StageIndex  int
	StageName   string
	WorkerIndex int
	WorkerCount int
}

// CorrelationHook can add tracing-vendor headers without coupling the engine
// to a tracing SDK. Returned values are sent on the wire but are never retained
// in snapshots, reports, errors, or metrics. Implementations must be safe for
// concurrent calls.
type CorrelationHook interface {
	CorrelationHeaders(context.Context, CorrelationContext) ([]HeaderField, error)
}

// CorrelationHookFunc adapts a function to CorrelationHook.
type CorrelationHookFunc func(context.Context, CorrelationContext) ([]HeaderField, error)

func (f CorrelationHookFunc) CorrelationHeaders(ctx context.Context, correlation CorrelationContext) ([]HeaderField, error) {
	return f(ctx, correlation)
}

func normalizedCorrelation(in CorrelationConfig) CorrelationConfig {
	if !in.Enabled {
		return in
	}
	if in.RunIDHeader == "" {
		in.RunIDHeader = "X-Validex-Run-ID"
	}
	if in.IterationHeader == "" {
		in.IterationHeader = "X-Validex-Iteration"
	}
	if in.VUHeader == "" {
		in.VUHeader = "X-Validex-VU"
	}
	if in.StepIDHeader == "" {
		in.StepIDHeader = "X-Validex-Step-ID"
	}
	if in.WorkerHeader == "" {
		in.WorkerHeader = "X-Validex-Worker"
	}
	return in
}

func (e *engine) addCorrelationHeaders(ctx context.Context, prepared *httpexec.Request, correlation CorrelationContext) error {
	config := e.plan.Correlation
	if !config.Enabled {
		return nil
	}
	headers := []HeaderField{
		{Name: config.RunIDHeader, Value: string(correlation.RunID)},
		{Name: config.IterationHeader, Value: strconv.FormatUint(correlation.Iteration, 10)},
		{Name: config.VUHeader, Value: strconv.Itoa(correlation.VU)},
		{Name: config.StepIDHeader, Value: correlation.StepID},
	}
	if correlation.WorkerCount > 0 {
		headers = append(headers, HeaderField{Name: config.WorkerHeader, Value: strconv.Itoa(correlation.WorkerIndex)})
	}
	if e.correlationHook != nil {
		hookHeaders, err := safeCorrelationHook(ctx, e.correlationHook, correlation)
		if err != nil || len(hookHeaders) > maxHookCorrelationHeaders {
			return errCorrelationHeaders
		}
		headers = append(headers, hookHeaders...)
	}
	if err := appendUniqueCorrelationHeaders(prepared, headers); err != nil {
		return errCorrelationHeaders
	}
	return nil
}

func safeCorrelationHook(ctx context.Context, hook CorrelationHook, correlation CorrelationContext) (headers []HeaderField, err error) {
	defer func() {
		if recover() != nil {
			headers = nil
			err = errCorrelationHeaders
		}
	}()
	return hook.CorrelationHeaders(ctx, correlation)
}

func appendUniqueCorrelationHeaders(request *httpexec.Request, headers []HeaderField) error {
	seen := make(map[string]struct{}, len(request.Headers)+len(headers))
	for _, header := range request.Headers {
		seen[strings.ToLower(header.Name)] = struct{}{}
	}
	for _, header := range headers {
		if !validHeaderName(header.Name) || sensitiveKey(header.Name) || len(header.Value) > 4096 || strings.ContainsAny(header.Value, "\r\n") {
			return errCorrelationHeaders
		}
		key := strings.ToLower(header.Name)
		if _, exists := seen[key]; exists {
			return fmt.Errorf("%w: duplicate header", errCorrelationHeaders)
		}
		seen[key] = struct{}{}
		request.Headers = append(request.Headers, httpexec.HeaderField{Name: header.Name, Value: header.Value})
	}
	return nil
}

func validHeaderName(name string) bool {
	if name == "" || len(name) > 256 {
		return false
	}
	for _, r := range name {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || strings.ContainsRune("!#$%&'*+-.^_`|~", r)) {
			return false
		}
	}
	return true
}
