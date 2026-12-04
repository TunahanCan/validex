package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"strings"

	"github.com/oasdiff/yaml"

	"validex/internal/perftest"
)

const performanceFormatUsage = `Usage:
  validex-cli perf fmt --file performance-plan.yaml [--format json|yaml] [--output PATH]

Options:
  --file PATH     JSON or YAML performance plan. Use - for standard input.
  --format VALUE  Canonical output format: json or yaml (default: json).
  --output PATH   Atomically write to PATH; - means stdout (default: -).
`

const performanceExplainUsage = `Usage:
  validex-cli perf explain --file performance-plan.yaml [--json] [--output PATH]

Options:
  --file PATH    JSON or YAML performance plan. Use - for standard input.
  --json         Write the explanation as JSON.
  --output PATH  Atomically write to PATH; - means stdout (default: -).
`

func executePerfFormat(
	ctx context.Context,
	args []string,
	stdin io.Reader,
	stdout io.Writer,
	stderr io.Writer,
	adapter performanceCommandAdapter,
) int {
	flags := newFlagSet("perf fmt")
	filePath := flags.String("file", "", "performance plan path")
	format := flags.String("format", "json", "canonical output format")
	outputPath := flags.String("output", "-", "formatted output path")
	ok, code := parseFlags(
		flags,
		args,
		performanceFormatUsage,
		stdout,
		stderr,
	)
	if !ok {
		return code
	}
	if strings.TrimSpace(*filePath) == "" {
		writeIgnoringError(stderr, "validex-cli perf fmt: --file is required\n\n")
		writeIgnoringError(stderr, performanceFormatUsage)
		return exitUsage
	}
	*format = strings.ToLower(strings.TrimSpace(*format))
	if *format != "json" && *format != "yaml" {
		writeIgnoringError(
			stderr,
			fmt.Sprintf("validex-cli perf fmt: unsupported format %q\n\n", *format),
		)
		writeIgnoringError(stderr, performanceFormatUsage)
		return exitUsage
	}
	if strings.TrimSpace(*outputPath) == "" {
		writeIgnoringError(stderr, "validex-cli perf fmt: --output cannot be empty\n\n")
		writeIgnoringError(stderr, performanceFormatUsage)
		return exitUsage
	}

	plan, err := loadPerformancePlan(ctx, *filePath, stdin)
	if err == nil {
		err = adapter.Validate(plan)
	}
	if err != nil {
		writeCommandError(stderr, "perf fmt", err)
		return exitFailure
	}
	payload, err := formatPerformancePlan(plan, *format)
	if err != nil {
		writeCommandError(stderr, "perf fmt", err)
		return exitFailure
	}
	if err := writePerformanceDestination(ctx, *outputPath, stdout, func(writer io.Writer) error {
		_, writeErr := writer.Write(payload)
		return writeErr
	}); err != nil {
		return writeOutputError(stderr, "perf fmt", err)
	}
	return exitSuccess
}

func formatPerformancePlan(plan perftest.Plan, format string) ([]byte, error) {
	jsonData, err := json.MarshalIndent(plan, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("encode performance plan: %w", err)
	}
	jsonData = append(jsonData, '\n')
	if format == "json" {
		return jsonData, nil
	}
	yamlData, err := yaml.JSONToYAML(jsonData)
	if err != nil {
		return nil, fmt.Errorf("encode performance plan YAML: %w", err)
	}
	if len(yamlData) == 0 || yamlData[len(yamlData)-1] != '\n' {
		yamlData = append(yamlData, '\n')
	}
	return yamlData, nil
}

type performancePlanExplanation struct {
	Version                string                        `json:"version"`
	Name                   string                        `json:"name,omitempty"`
	Fingerprint            string                        `json:"fingerprint"`
	SetupSteps             int                           `json:"setupSteps"`
	ScenarioSteps          int                           `json:"scenarioSteps"`
	TeardownSteps          int                           `json:"teardownSteps"`
	Stages                 []performanceStageExplanation `json:"stages"`
	ConfiguredDurationMS   int64                         `json:"configuredDurationMs"`
	DurationFullyBounded   bool                          `json:"durationFullyBounded"`
	ConfiguredIterations   int64                         `json:"configuredIterations"`
	IterationsFullyBounded bool                          `json:"iterationsFullyBounded"`
	MaximumVUs             int                           `json:"maximumVUs"`
	Thresholds             []perftest.Threshold          `json:"thresholds,omitempty"`
	Transport              perftest.Transport            `json:"transport"`
	Correlation            perftest.CorrelationConfig    `json:"correlation"`
	Shard                  *perftest.WorkerShard         `json:"shard,omitempty"`
	Limits                 perftest.Limits               `json:"limits"`
	Warnings               []string                      `json:"warnings,omitempty"`
}

type performanceStageExplanation struct {
	Index               int                    `json:"index"`
	Name                string                 `json:"name"`
	Model               perftest.WorkloadModel `json:"model"`
	DurationMS          int64                  `json:"durationMs,omitempty"`
	Iterations          int64                  `json:"iterations,omitempty"`
	MaximumVUs          int                    `json:"maximumVUs"`
	StartRatePerSecond  float64                `json:"startRatePerSecond,omitempty"`
	TargetRatePerSecond float64                `json:"targetRatePerSecond,omitempty"`
}

func executePerfExplain(
	ctx context.Context,
	args []string,
	stdin io.Reader,
	stdout io.Writer,
	stderr io.Writer,
	adapter performanceCommandAdapter,
) int {
	flags := newFlagSet("perf explain")
	filePath := flags.String("file", "", "performance plan path")
	jsonOutput := flags.Bool("json", false, "write JSON output")
	outputPath := flags.String("output", "-", "explanation output path")
	ok, code := parseFlags(
		flags,
		args,
		performanceExplainUsage,
		stdout,
		stderr,
	)
	if !ok {
		return code
	}
	if strings.TrimSpace(*filePath) == "" {
		writeIgnoringError(stderr, "validex-cli perf explain: --file is required\n\n")
		writeIgnoringError(stderr, performanceExplainUsage)
		return exitUsage
	}
	if strings.TrimSpace(*outputPath) == "" {
		writeIgnoringError(stderr, "validex-cli perf explain: --output cannot be empty\n\n")
		writeIgnoringError(stderr, performanceExplainUsage)
		return exitUsage
	}

	plan, err := loadPerformancePlan(ctx, *filePath, stdin)
	if err == nil {
		err = adapter.Validate(plan)
	}
	if err != nil {
		writeCommandError(stderr, "perf explain", err)
		return exitFailure
	}
	explanation, err := explainPerformancePlan(plan)
	if err != nil {
		writeCommandError(stderr, "perf explain", err)
		return exitFailure
	}
	err = writePerformanceDestination(ctx, *outputPath, stdout, func(writer io.Writer) error {
		if *jsonOutput {
			return writeJSON(writer, explanation)
		}
		return writePerformanceExplanation(writer, explanation)
	})
	if err != nil {
		return writeOutputError(stderr, "perf explain", err)
	}
	return exitSuccess
}

func explainPerformancePlan(
	plan perftest.Plan,
) (performancePlanExplanation, error) {
	fingerprint, err := perftest.Fingerprint(plan)
	if err != nil {
		return performancePlanExplanation{}, err
	}
	explanation := performancePlanExplanation{
		Version:                plan.Version,
		Name:                   plan.Name,
		Fingerprint:            fingerprint,
		SetupSteps:             len(plan.Setup),
		ScenarioSteps:          len(plan.Scenario.Steps),
		TeardownSteps:          len(plan.Teardown),
		DurationFullyBounded:   true,
		IterationsFullyBounded: true,
		Thresholds:             protectedExplainThresholds(plan.Thresholds),
		Transport:              plan.Transport,
		Correlation:            plan.Correlation,
		Limits:                 perftest.DefaultLimits(),
	}
	if plan.Shard != nil {
		shard := *plan.Shard
		explanation.Shard = &shard
	}
	for index, stage := range plan.Workload.Stages {
		maximumVUs := stageMaximumVUs(stage)
		name := stage.Name
		if name == "" {
			name = fmt.Sprintf("stage-%d", index+1)
		}
		explanation.Stages = append(explanation.Stages, performanceStageExplanation{
			Index:               index,
			Name:                name,
			Model:               stage.Model,
			DurationMS:          stage.DurationMS,
			Iterations:          stage.Iterations,
			MaximumVUs:          maximumVUs,
			StartRatePerSecond:  stageStartRate(stage),
			TargetRatePerSecond: stageTargetRate(stage),
		})
		explanation.MaximumVUs = max(explanation.MaximumVUs, maximumVUs)
		if stage.DurationMS > 0 {
			explanation.ConfiguredDurationMS += stage.DurationMS
		} else {
			explanation.DurationFullyBounded = false
		}
		if stage.Iterations > 0 {
			explanation.ConfiguredIterations += stage.Iterations
		} else {
			explanation.IterationsFullyBounded = false
		}
	}
	if len(plan.Thresholds) == 0 {
		explanation.Warnings = append(
			explanation.Warnings,
			"no thresholds are configured; request failures alone do not fail a completed run",
		)
	}
	for _, step := range allPerformanceSteps(plan) {
		if step.Request.InsecureSkipVerify {
			explanation.Warnings = append(
				explanation.Warnings,
				fmt.Sprintf("step %q disables TLS certificate verification", step.ID),
			)
		}
	}
	return explanation, nil
}

func protectedExplainThresholds(
	thresholds []perftest.Threshold,
) []perftest.Threshold {
	protected := append([]perftest.Threshold(nil), thresholds...)
	for index := range protected {
		if performanceSensitiveKey(protected[index].Scope.TagKey) {
			protected[index].Scope.TagValue = "[REDACTED]"
		}
	}
	return protected
}

func performanceSensitiveKey(key string) bool {
	normalized := strings.ToLower(strings.NewReplacer("-", "", "_", "").Replace(key))
	for _, marker := range []string{
		"authorization", "auth", "cookie", "setcookie", "apikey", "secret",
		"password", "passwd", "token", "session", "jwt", "bearer",
		"credential", "privatekey",
	} {
		if strings.Contains(normalized, marker) {
			return true
		}
	}
	return false
}

func stageMaximumVUs(stage perftest.Stage) int {
	switch stage.Model {
	case perftest.WorkloadConstantVUs:
		return stage.VUs
	case perftest.WorkloadRampingVUs:
		return max(stage.StartVUs, stage.TargetVUs)
	default:
		return stage.MaxVUs
	}
}

func stageStartRate(stage perftest.Stage) float64 {
	if stage.Model == perftest.WorkloadConstantArrivalRate {
		return stage.RatePerSecond
	}
	return stage.StartRatePerSecond
}

func stageTargetRate(stage perftest.Stage) float64 {
	if stage.Model == perftest.WorkloadConstantArrivalRate {
		return stage.RatePerSecond
	}
	return stage.TargetRatePerSecond
}

func allPerformanceSteps(plan perftest.Plan) []perftest.Step {
	steps := make([]perftest.Step, 0, len(plan.Setup)+len(plan.Scenario.Steps)+len(plan.Teardown))
	steps = append(steps, plan.Setup...)
	steps = append(steps, plan.Scenario.Steps...)
	steps = append(steps, plan.Teardown...)
	return steps
}

func writePerformanceExplanation(
	writer io.Writer,
	explanation performancePlanExplanation,
) error {
	name := explanation.Name
	if name == "" {
		name = "unnamed"
	}
	name = terminalSafeText(name)
	if _, err := fmt.Fprintf(
		writer,
		"Plan: %s (v%s)\nFingerprint: %s\nSteps: %d setup, %d scenario, %d teardown\nStages: %d, maximum %d VUs\n",
		name,
		explanation.Version,
		explanation.Fingerprint,
		explanation.SetupSteps,
		explanation.ScenarioSteps,
		explanation.TeardownSteps,
		len(explanation.Stages),
		explanation.MaximumVUs,
	); err != nil {
		return err
	}
	for _, stage := range explanation.Stages {
		if _, err := fmt.Fprintf(
			writer,
			"  %d. %s: %s, duration=%dms, iterations=%d, maxVUs=%d\n",
			stage.Index+1,
			terminalSafeText(stage.Name),
			stage.Model,
			stage.DurationMS,
			stage.Iterations,
			stage.MaximumVUs,
		); err != nil {
			return err
		}
	}
	correlation := "disabled"
	if explanation.Correlation.Enabled {
		correlation = "enabled"
	}
	if _, err := fmt.Fprintf(writer, "Correlation headers: %s\n", correlation); err != nil {
		return err
	}
	if explanation.Shard != nil {
		if _, err := fmt.Fprintf(
			writer,
			"Shard: %d/%d, group=%s\n",
			explanation.Shard.Index+1,
			explanation.Shard.Count,
			terminalSafeText(explanation.Shard.GroupID),
		); err != nil {
			return err
		}
	}
	if len(explanation.Thresholds) == 0 {
		if _, err := io.WriteString(writer, "Thresholds: none\n"); err != nil {
			return err
		}
	} else {
		if _, err := fmt.Fprintf(writer, "Thresholds: %d\n", len(explanation.Thresholds)); err != nil {
			return err
		}
		for _, threshold := range explanation.Thresholds {
			if _, err := fmt.Fprintf(
				writer,
				"  - %s %s %.4g\n",
				threshold.Metric,
				threshold.Operator,
				threshold.Value,
			); err != nil {
				return err
			}
		}
	}
	for _, warning := range explanation.Warnings {
		if _, err := fmt.Fprintf(writer, "Warning: %s\n", terminalSafeText(warning)); err != nil {
			return err
		}
	}
	return nil
}
