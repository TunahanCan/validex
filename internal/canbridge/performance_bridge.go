package canbridge

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"

	"validex/internal/perftest"
)

type PerformanceStartInput struct {
	Plan perftest.Plan `json:"plan"`
}

// UnmarshalJSON keeps the desktop's advanced-plan contract as strict as the
// CLI and JSON Schema. Without this boundary, encoding/json would silently
// discard misspelled nested plan fields before engine validation sees them.
func (input *PerformanceStartInput) UnmarshalJSON(data []byte) error {
	decoder := json.NewDecoder(bytes.NewReader(data))
	opening, err := decoder.Token()
	if err != nil {
		return fmt.Errorf("decode performance start input: %w", err)
	}
	if opening != json.Delim('{') {
		return errors.New("decode performance start input: expected a JSON object")
	}
	var rawPlan json.RawMessage
	for decoder.More() {
		token, err := decoder.Token()
		if err != nil {
			return fmt.Errorf("decode performance start input: %w", err)
		}
		name, ok := token.(string)
		if !ok {
			return errors.New("decode performance start input: object key must be a string")
		}
		if name != "plan" {
			return fmt.Errorf(
				"decode performance start input: json: unknown field %q",
				name,
			)
		}
		if rawPlan != nil {
			return errors.New(
				"decode performance start input: json: duplicate field \"plan\"",
			)
		}
		if err := decoder.Decode(&rawPlan); err != nil {
			return fmt.Errorf("decode performance start input: %w", err)
		}
	}
	closing, err := decoder.Token()
	if err != nil {
		return fmt.Errorf("decode performance start input: %w", err)
	}
	if closing != json.Delim('}') {
		return errors.New("decode performance start input: malformed JSON object")
	}
	if err := decoder.Decode(&struct{}{}); err != io.EOF {
		if err == nil {
			err = errors.New("multiple JSON values")
		}
		return fmt.Errorf("decode performance start input: %w", err)
	}
	if len(rawPlan) == 0 || string(rawPlan) == "null" {
		return errors.New("decode performance start input: plan is required")
	}
	plan, err := perftest.DecodePlanJSON(rawPlan)
	if err != nil {
		return fmt.Errorf("decode performance start input: %w", err)
	}
	*input = PerformanceStartInput{Plan: plan}
	return nil
}

type PerformanceRunInput struct {
	RunID perftest.RunID `json:"runId"`
}

type PerformanceStartResult struct {
	RunID    perftest.RunID     `json:"runId,omitempty"`
	Snapshot *perftest.Snapshot `json:"snapshot,omitempty"`
	Error    *UserError         `json:"error,omitempty"`
}

type PerformanceSnapshotResult struct {
	Snapshot *perftest.Snapshot `json:"snapshot,omitempty"`
	Error    *UserError         `json:"error,omitempty"`
}

type PerformanceStopResult struct {
	Stopped bool       `json:"stopped"`
	Error   *UserError `json:"error,omitempty"`
}

type PerformanceReportResult struct {
	Report *perftest.Report `json:"report,omitempty"`
	Error  *UserError       `json:"error,omitempty"`
}

var performancePlanInvalidError = userErrorDefinition{
	Code:    UserErrorInvalidInput,
	Title:   "Performans testi başlatılamadı",
	Message: "Performans planı geçerli değil.",
	Hint:    "Request, workload, transport ve threshold alanlarını kontrol edin.",
}

var performanceRunUnavailableError = userErrorDefinition{
	Code:    UserErrorOperationUnavailable,
	Title:   "Performans koşusu bulunamadı",
	Message: "İstenen performans koşusu artık kullanılamıyor.",
	Hint:    "Yeni bir koşu başlatın veya geçerli runId değerini kullanın.",
}

var performanceReportNotReadyError = userErrorDefinition{
	Code:    UserErrorOperationUnavailable,
	Title:   "Performans raporu henüz hazır değil",
	Message: "Koşu devam ederken terminal performans raporu alınamaz.",
	Hint:    "Koşu terminal duruma ulaştıktan sonra raporu yeniden isteyin.",
}

var performanceRunFailedError = userErrorDefinition{
	Code:    UserErrorDiagnosticFailed,
	Title:   "Performans işlemi tamamlanamadı",
	Message: "Performans motoru işlemi tamamlayamadı.",
	Hint:    "Plan sınırlarını ve hedef servisin erişilebilirliğini kontrol edin.",
}

func (b *Bridge) StartPerformanceRun(input PerformanceStartInput) PerformanceStartResult {
	ctx := b.runtimeContext()
	if ctx == nil || b.performance == nil {
		return PerformanceStartResult{Error: newUserError(
			performanceRunFailedError,
			nil,
			errors.New("performance runtime is unavailable"),
		)}
	}
	runID, err := b.performance.Start(ctx, input.Plan)
	if err != nil {
		definition := performanceRunFailedError
		if errors.Is(err, perftest.ErrInvalidPlan) {
			definition = performancePlanInvalidError
		}
		return PerformanceStartResult{Error: newUserError(definition, nil, err)}
	}
	snapshot, err := b.performance.Snapshot(runID)
	if err != nil {
		return PerformanceStartResult{
			RunID: runID,
			Error: newUserError(performanceRunFailedError, nil, err),
		}
	}
	return PerformanceStartResult{RunID: runID, Snapshot: &snapshot}
}

func (b *Bridge) GetPerformanceSnapshot(input PerformanceRunInput) PerformanceSnapshotResult {
	if b.performance == nil {
		return PerformanceSnapshotResult{Error: newUserError(
			performanceRunFailedError,
			nil,
			errors.New("performance runtime is unavailable"),
		)}
	}
	snapshot, err := b.performance.Snapshot(input.RunID)
	if err != nil {
		return PerformanceSnapshotResult{Error: performanceManagerError(err)}
	}
	return PerformanceSnapshotResult{Snapshot: &snapshot}
}

func (b *Bridge) StopPerformanceRun(input PerformanceRunInput) PerformanceStopResult {
	if b.performance == nil {
		return PerformanceStopResult{Error: newUserError(
			performanceRunFailedError,
			nil,
			errors.New("performance runtime is unavailable"),
		)}
	}
	if err := b.performance.Stop(input.RunID); err != nil {
		return PerformanceStopResult{Error: performanceManagerError(err)}
	}
	return PerformanceStopResult{Stopped: true}
}

func (b *Bridge) GetPerformanceReport(input PerformanceRunInput) PerformanceReportResult {
	ctx := b.runtimeContext()
	if ctx == nil || b.performance == nil {
		return PerformanceReportResult{Error: newUserError(
			performanceRunFailedError,
			nil,
			errors.New("performance runtime is unavailable"),
		)}
	}
	snapshot, err := b.performance.Snapshot(input.RunID)
	if err != nil {
		return PerformanceReportResult{Error: performanceManagerError(err)}
	}
	if snapshot.Status != perftest.StatusCompleted &&
		snapshot.Status != perftest.StatusCanceled &&
		snapshot.Status != perftest.StatusFailed {
		return PerformanceReportResult{Error: newUserError(
			performanceReportNotReadyError,
			nil,
			errors.New("performance run is not terminal"),
		)}
	}
	report, err := b.performance.Wait(ctx, input.RunID)
	if err != nil {
		return PerformanceReportResult{Error: performanceManagerError(err)}
	}
	return PerformanceReportResult{Report: &report}
}

func performanceManagerError(err error) *UserError {
	if errors.Is(err, perftest.ErrRunNotFound) {
		return newUserError(performanceRunUnavailableError, nil, err)
	}
	if errors.Is(err, context.Canceled) {
		return newUserError(performanceRunUnavailableError, nil, nil)
	}
	return newUserError(performanceRunFailedError, nil, err)
}
