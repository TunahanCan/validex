package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"encoding/xml"
	"errors"
	"flag"
	"fmt"
	"io"
	"strings"

	"github.com/oasdiff/yaml"
	yaml3 "github.com/oasdiff/yaml3"

	"validex/internal/perftest"
)

const maxPerformancePlanBytes = int64(8 << 20)

const performanceUsage = `Usage:
  validex-cli perf validate --file performance-plan.yaml [--json]
  validex-cli perf run --file performance-plan.yaml [options]
  validex-cli perf fmt --file performance-plan.yaml [--output plan.json]
  validex-cli perf explain --file performance-plan.yaml [--json]

Use --file - to read a JSON or YAML performance plan from standard input.
`

const performanceValidateUsage = `Usage:
  validex-cli perf validate --file performance-plan.yaml [--json]

Options:
  --file PATH  JSON or YAML performance plan. Use - for standard input.
  --json       Write the validation result as JSON.
`

const performanceRunUsage = `Usage:
  validex-cli perf run --file performance-plan.yaml [options]

Options:
  --file PATH        JSON or YAML performance plan. Use - for standard input.
  --variables PATH   JSON object containing runtime variable overrides.
  --format VALUE     text, json, junit, html, ndjson, or csv (default: text).
  --output PATH      Atomically write the report to PATH; - means stdout.
  --baseline PATH    Compare with a compatible JSON report.
  --seed VALUE       Override the plan's deterministic random seed.
  --dry-run          Parse and validate without sending network requests.
  --quiet            Suppress report output when --output is stdout.
  --no-color         Disable ANSI color (accepted; output is colorless by default).
  --json             Alias for --format json.
`

type performanceCommandAdapter interface {
	Validate(perftest.Plan) error
	Run(context.Context, perftest.Plan) (perftest.Report, error)
}

type managerPerformanceAdapter struct{}

func (managerPerformanceAdapter) Validate(plan perftest.Plan) error {
	return perftest.ValidatePlan(plan)
}

func (managerPerformanceAdapter) Run(
	ctx context.Context,
	plan perftest.Plan,
) (perftest.Report, error) {
	manager := perftest.NewManager(perftest.ManagerOptions{})
	defer func() { _ = manager.Close() }()

	runID, err := manager.Start(ctx, plan)
	if err != nil {
		return perftest.Report{}, err
	}
	report, err := manager.Wait(ctx, runID)
	if err != nil {
		_ = manager.Stop(runID)
		return perftest.Report{}, err
	}
	return report, nil
}

func executePerf(
	ctx context.Context,
	args []string,
	stdin io.Reader,
	stdout io.Writer,
	stderr io.Writer,
) int {
	return executePerfWithAdapter(
		ctx,
		args,
		stdin,
		stdout,
		stderr,
		managerPerformanceAdapter{},
	)
}

func executePerfWithAdapter(
	ctx context.Context,
	args []string,
	stdin io.Reader,
	stdout io.Writer,
	stderr io.Writer,
	adapter performanceCommandAdapter,
) int {
	if len(args) == 0 {
		writeIgnoringError(stderr, performanceUsage)
		return exitUsage
	}
	if args[0] == "help" || args[0] == "-h" || args[0] == "--help" {
		writeIgnoringError(stdout, performanceUsage)
		return exitSuccess
	}
	if adapter == nil {
		writeCommandError(stderr, "perf", errors.New("performance adapter is not configured"))
		return exitFailure
	}

	switch args[0] {
	case "validate":
		return executePerfValidate(ctx, args[1:], stdin, stdout, stderr, adapter)
	case "run":
		return executePerfRun(ctx, args[1:], stdin, stdout, stderr, adapter)
	case "fmt":
		return executePerfFormat(ctx, args[1:], stdin, stdout, stderr, adapter)
	case "explain":
		return executePerfExplain(ctx, args[1:], stdin, stdout, stderr, adapter)
	default:
		writeIgnoringError(
			stderr,
			fmt.Sprintf("validex-cli perf: unknown command %q\n\n", args[0]),
		)
		writeIgnoringError(stderr, performanceUsage)
		return exitUsage
	}
}

func executePerfValidate(
	ctx context.Context,
	args []string,
	stdin io.Reader,
	stdout io.Writer,
	stderr io.Writer,
	adapter performanceCommandAdapter,
) int {
	flags := newFlagSet("perf validate")
	filePath := flags.String("file", "", "performance plan path")
	jsonOutput := flags.Bool("json", false, "write JSON output")
	ok, code := parseFlags(
		flags,
		args,
		performanceValidateUsage,
		stdout,
		stderr,
	)
	if !ok {
		return code
	}
	if strings.TrimSpace(*filePath) == "" {
		writeIgnoringError(stderr, "validex-cli perf validate: --file is required\n\n")
		writeIgnoringError(stderr, performanceValidateUsage)
		return exitUsage
	}

	plan, err := loadPerformancePlan(ctx, *filePath, stdin)
	if err == nil {
		err = adapter.Validate(plan)
	}
	if err != nil {
		if *jsonOutput {
			if outputErr := writeJSON(stdout, performanceValidationResult{
				Valid: false,
				Error: err.Error(),
			}); outputErr != nil {
				return writeOutputError(stderr, "perf validate", outputErr)
			}
		} else {
			writeCommandError(stderr, "perf validate", err)
		}
		return exitFailure
	}

	fingerprint, err := perftest.Fingerprint(plan)
	if err != nil {
		writeCommandError(stderr, "perf validate", err)
		return exitFailure
	}
	if *jsonOutput {
		if err := writeJSON(stdout, performanceValidationResult{
			Valid:       true,
			Fingerprint: fingerprint,
		}); err != nil {
			return writeOutputError(stderr, "perf validate", err)
		}
		return exitSuccess
	}
	writeIgnoringError(
		stdout,
		fmt.Sprintf("Valid performance plan\nFingerprint: %s\n", fingerprint),
	)
	return exitSuccess
}

type performanceValidationResult struct {
	Valid       bool   `json:"valid"`
	Fingerprint string `json:"fingerprint,omitempty"`
	Error       string `json:"error,omitempty"`
}

func executePerfRun(
	ctx context.Context,
	args []string,
	stdin io.Reader,
	stdout io.Writer,
	stderr io.Writer,
	adapter performanceCommandAdapter,
) int {
	flags := newFlagSet("perf run")
	filePath := flags.String("file", "", "performance plan path")
	variablesPath := flags.String("variables", "", "runtime variables path")
	format := flags.String("format", "text", "report format")
	outputPath := flags.String("output", "-", "report output path")
	baselinePath := flags.String("baseline", "", "baseline JSON report path")
	seed := flags.Int64("seed", 0, "deterministic random seed")
	dryRun := flags.Bool("dry-run", false, "validate without network requests")
	quiet := flags.Bool("quiet", false, "suppress stdout report")
	noColor := flags.Bool("no-color", false, "disable ANSI color")
	jsonOutput := flags.Bool("json", false, "write JSON output")
	ok, code := parseFlags(
		flags,
		args,
		performanceRunUsage,
		stdout,
		stderr,
	)
	if !ok {
		return code
	}
	if strings.TrimSpace(*filePath) == "" {
		writeIgnoringError(stderr, "validex-cli perf run: --file is required\n\n")
		writeIgnoringError(stderr, performanceRunUsage)
		return exitUsage
	}
	stdinInputs := 0
	for _, path := range []string{*filePath, *variablesPath, *baselinePath} {
		if path == "-" {
			stdinInputs++
		}
	}
	if stdinInputs > 1 {
		writeIgnoringError(
			stderr,
			"validex-cli perf run: --file, --variables, and --baseline cannot share standard input\n\n",
		)
		writeIgnoringError(stderr, performanceRunUsage)
		return exitUsage
	}
	if strings.TrimSpace(*outputPath) == "" {
		writeIgnoringError(stderr, "validex-cli perf run: --output cannot be empty\n\n")
		writeIgnoringError(stderr, performanceRunUsage)
		return exitUsage
	}
	if *dryRun && strings.TrimSpace(*baselinePath) != "" {
		writeIgnoringError(
			stderr,
			"validex-cli perf run: --dry-run and --baseline cannot be used together\n\n",
		)
		writeIgnoringError(stderr, performanceRunUsage)
		return exitUsage
	}
	if *jsonOutput {
		if *format != "text" {
			writeIgnoringError(
				stderr,
				"validex-cli perf run: --json and --format cannot be used together\n\n",
			)
			writeIgnoringError(stderr, performanceRunUsage)
			return exitUsage
		}
		*format = "json"
	}
	*format = strings.ToLower(strings.TrimSpace(*format))
	if !supportedPerformanceReportFormat(*format) {
		writeIgnoringError(
			stderr,
			fmt.Sprintf("validex-cli perf run: unsupported format %q\n\n", *format),
		)
		writeIgnoringError(stderr, performanceRunUsage)
		return exitUsage
	}

	plan, err := loadPerformancePlan(ctx, *filePath, stdin)
	if err == nil {
		var variables map[string]string
		variables, err = loadVariables(ctx, *variablesPath, stdin)
		if err == nil && len(variables) > 0 {
			if plan.Variables == nil {
				plan.Variables = make(map[string]string, len(variables))
			}
			for name, value := range variables {
				plan.Variables[name] = value
			}
		}
	}
	seedWasSet := false
	flags.Visit(func(flagValue *flag.Flag) {
		if flagValue.Name == "seed" {
			seedWasSet = true
		}
	})
	if err == nil && seedWasSet {
		plan.Seed = *seed
	}
	if err == nil {
		err = adapter.Validate(plan)
	}
	if err != nil {
		writeCommandError(stderr, "perf run", err)
		return exitFailure
	}
	fingerprint, err := perftest.Fingerprint(plan)
	if err != nil {
		writeCommandError(stderr, "perf run", err)
		return exitFailure
	}
	executionFingerprint := fingerprint
	requireExecutionFingerprint := false
	if plan.Shard != nil {
		executionFingerprint = plan.Shard.ExecutionFingerprint
		requireExecutionFingerprint = true
	}
	var baseline *perftest.Report
	if strings.TrimSpace(*baselinePath) != "" {
		loaded, loadErr := loadPerformanceBaseline(ctx, *baselinePath, stdin)
		if loadErr != nil {
			writeCommandError(stderr, "perf run", loadErr)
			return exitFailure
		}
		if loaded.Fingerprint == "" || loaded.Fingerprint != fingerprint {
			writeCommandError(
				stderr,
				"perf run",
				fmt.Errorf(
					"baseline fingerprint %q is incompatible with plan fingerprint %q",
					loaded.Fingerprint,
					fingerprint,
				),
			)
			return exitFailure
		}
		if (requireExecutionFingerprint && loaded.ExecutionFingerprint == "") ||
			(loaded.ExecutionFingerprint != "" && loaded.ExecutionFingerprint != executionFingerprint) {
			writeCommandError(
				stderr,
				"perf run",
				fmt.Errorf(
					"baseline execution fingerprint %q is incompatible with plan execution fingerprint %q",
					loaded.ExecutionFingerprint,
					executionFingerprint,
				),
			)
			return exitFailure
		}
		baseline = &loaded
	}
	_ = noColor // Current formats intentionally contain no ANSI escape sequences.
	if *dryRun {
		if !(*quiet && *outputPath == "-") {
			err = writePerformanceDestination(ctx, *outputPath, stdout, func(writer io.Writer) error {
				return writePerformanceDryRun(writer, *format, plan, fingerprint)
			})
			if err != nil {
				return writeOutputError(stderr, "perf run", err)
			}
		}
		return exitSuccess
	}
	report, err := adapter.Run(ctx, plan)
	if err != nil {
		writeCommandError(stderr, "perf run", err)
		return exitFailure
	}
	if report.Fingerprint != "" && report.Fingerprint != fingerprint {
		writeCommandError(
			stderr,
			"perf run",
			fmt.Errorf("engine returned incompatible fingerprint %q", report.Fingerprint),
		)
		return exitFailure
	}
	if report.ExecutionFingerprint != "" && report.ExecutionFingerprint != executionFingerprint {
		writeCommandError(
			stderr,
			"perf run",
			fmt.Errorf(
				"engine returned incompatible execution fingerprint %q",
				report.ExecutionFingerprint,
			),
		)
		return exitFailure
	}
	var comparison *performanceBaselineComparison
	if baseline != nil {
		value := comparePerformanceBaseline(*baseline, report)
		if value.ExecutionFingerprint == "" {
			value.ExecutionFingerprint = executionFingerprint
		}
		comparison = &value
	}
	if !(*quiet && *outputPath == "-") {
		err = writePerformanceDestination(ctx, *outputPath, stdout, func(writer io.Writer) error {
			return writePerformanceReport(writer, *format, report, comparison)
		})
		if err != nil {
			return writeOutputError(stderr, "perf run", err)
		}
	}
	if performanceReportFailed(report) {
		return exitFailure
	}
	return exitSuccess
}

func loadPerformancePlan(
	ctx context.Context,
	path string,
	stdin io.Reader,
) (perftest.Plan, error) {
	input, err := openInput(ctx, path, stdin)
	if err != nil {
		return perftest.Plan{}, fmt.Errorf("open plan: %w", err)
	}
	defer input.Close()
	data, err := readAllContext(ctx, input, maxPerformancePlanBytes)
	if err != nil {
		return perftest.Plan{}, fmt.Errorf("read plan: %w", err)
	}
	if int64(len(data)) > maxPerformancePlanBytes {
		return perftest.Plan{}, fmt.Errorf(
			"performance plan exceeds %d bytes",
			maxPerformancePlanBytes,
		)
	}
	return decodePerformancePlan(data)
}

func decodePerformancePlan(data []byte) (perftest.Plan, error) {
	documentDecoder := yaml3.NewDecoder(bytes.NewReader(data))
	var document yaml3.Node
	if err := documentDecoder.Decode(&document); err != nil {
		return perftest.Plan{}, fmt.Errorf("decode performance plan: %w", err)
	}
	var trailingDocument yaml3.Node
	if err := documentDecoder.Decode(&trailingDocument); err != io.EOF {
		if err == nil {
			return perftest.Plan{}, errors.New(
				"decode performance plan: multiple documents are not allowed",
			)
		}
		return perftest.Plan{}, fmt.Errorf("decode performance plan: %w", err)
	}

	jsonData := data
	if !json.Valid(data) {
		converted, err := yaml.YAMLToJSON(data)
		if err != nil {
			return perftest.Plan{}, fmt.Errorf("decode performance plan: %w", err)
		}
		jsonData = converted
	}
	plan, err := perftest.DecodePlanJSON(jsonData)
	if err != nil {
		return perftest.Plan{}, fmt.Errorf("decode performance plan: %w", err)
	}
	return plan, nil
}

func performanceReportFailed(report perftest.Report) bool {
	if report.Status != perftest.StatusCompleted {
		return true
	}
	for _, threshold := range report.Thresholds {
		if !threshold.Passed || threshold.Error != "" {
			return true
		}
	}
	return false
}

func writePerformanceReport(
	writer io.Writer,
	format string,
	report perftest.Report,
	comparison *performanceBaselineComparison,
) error {
	switch format {
	case "json":
		return writePerformanceJSON(writer, report, comparison)
	case "junit":
		return writePerformanceJUnit(writer, report)
	case "html":
		return writePerformanceHTML(writer, report, comparison)
	case "ndjson":
		return writePerformanceNDJSON(writer, report, comparison)
	case "csv":
		return writePerformanceCSV(writer, report, comparison)
	default:
		return writePerformanceText(writer, report, comparison)
	}
}

func writePerformanceText(
	writer io.Writer,
	report perftest.Report,
	comparison *performanceBaselineComparison,
) error {
	name := report.Name
	if name == "" {
		name = "unnamed"
	}
	name = terminalSafeText(name)
	if _, err := fmt.Fprintf(
		writer,
		"Performance: %s\nStatus: %s\nRun: %s\nDuration: %d ms\n"+
			"Iterations: %d completed, %d failed, %d dropped\n"+
			"Requests: %d total, %.2f/s\n"+
			"Latency: p50 %.2f ms, p95 %.2f ms, p99 %.2f ms, max %.2f ms\n",
		name,
		report.Status,
		report.RunID,
		report.DurationMS,
		report.Metrics.CompletedIterations,
		report.Metrics.FailedIterations,
		report.Metrics.DroppedIterations,
		report.Metrics.Requests.Requests,
		report.Metrics.RequestRate,
		report.Metrics.Requests.Latency.All.P50MS,
		report.Metrics.Requests.Latency.All.P95MS,
		report.Metrics.Requests.Latency.All.P99MS,
		report.Metrics.Requests.Latency.All.MaxMS,
	); err != nil {
		return err
	}
	for _, threshold := range report.Thresholds {
		status := "PASS"
		if !threshold.Passed || threshold.Error != "" {
			status = "FAIL"
		}
		detail := ""
		if threshold.Error != "" {
			detail = ": " + terminalSafeText(threshold.Error)
		}
		if _, err := fmt.Fprintf(
			writer,
			"%s  %s %s %.4g (actual %.4g)%s\n",
			status,
			threshold.Threshold.Metric,
			threshold.Threshold.Operator,
			threshold.Threshold.Value,
			threshold.Actual,
			detail,
		); err != nil {
			return err
		}
	}
	if comparison != nil {
		if _, err := fmt.Fprintf(
			writer,
			"Baseline: p95 %+.2f ms, achieved rate %+.2f/s, error rate %+.4f\n",
			comparison.LatencyP95MS.Absolute,
			comparison.AchievedRate.Absolute,
			comparison.ErrorRate.Absolute,
		); err != nil {
			return err
		}
	}
	return nil
}

type performanceJUnitSuite struct {
	XMLName  xml.Name                   `xml:"testsuite"`
	Name     string                     `xml:"name,attr"`
	Tests    int                        `xml:"tests,attr"`
	Failures int                        `xml:"failures,attr"`
	Time     string                     `xml:"time,attr"`
	Cases    []performanceJUnitTestCase `xml:"testcase"`
}

type performanceJUnitTestCase struct {
	Name      string                   `xml:"name,attr"`
	Classname string                   `xml:"classname,attr"`
	Time      string                   `xml:"time,attr,omitempty"`
	Failure   *performanceJUnitFailure `xml:"failure,omitempty"`
}

type performanceJUnitFailure struct {
	Message string `xml:"message,attr"`
	Body    string `xml:",chardata"`
}

func writePerformanceJUnit(writer io.Writer, report perftest.Report) error {
	name := report.Name
	if name == "" {
		name = "validex-performance"
	}
	suite := performanceJUnitSuite{
		Name: name,
		Time: fmt.Sprintf("%.3f", float64(report.DurationMS)/1000),
	}
	if report.Status != perftest.StatusCompleted {
		failure := report.Error
		if failure == "" {
			failure = fmt.Sprintf("run ended with status %s", report.Status)
		}
		suite.Cases = append(suite.Cases, performanceJUnitTestCase{
			Name:      "performance run",
			Classname: "validex.performance",
			Time:      suite.Time,
			Failure: &performanceJUnitFailure{
				Message: failure,
				Body:    failure,
			},
		})
	}
	for index, result := range report.Thresholds {
		caseName := result.Threshold.Name
		if caseName == "" {
			caseName = fmt.Sprintf(
				"%s %s %.4g",
				result.Threshold.Metric,
				result.Threshold.Operator,
				result.Threshold.Value,
			)
		}
		testCase := performanceJUnitTestCase{
			Name:      caseName,
			Classname: "validex.performance.threshold",
		}
		if !result.Passed || result.Error != "" {
			message := result.Error
			if message == "" {
				message = fmt.Sprintf(
					"threshold %d failed: actual %.4g",
					index+1,
					result.Actual,
				)
			}
			testCase.Failure = &performanceJUnitFailure{
				Message: message,
				Body:    message,
			}
		}
		suite.Cases = append(suite.Cases, testCase)
	}
	if len(suite.Cases) == 0 {
		suite.Cases = append(suite.Cases, performanceJUnitTestCase{
			Name:      "performance run",
			Classname: "validex.performance",
			Time:      suite.Time,
		})
	}
	suite.Tests = len(suite.Cases)
	for _, testCase := range suite.Cases {
		if testCase.Failure != nil {
			suite.Failures++
		}
	}
	if _, err := io.WriteString(writer, xml.Header); err != nil {
		return err
	}
	encoder := xml.NewEncoder(writer)
	encoder.Indent("", "  ")
	if err := encoder.Encode(suite); err != nil {
		return err
	}
	_, err := io.WriteString(writer, "\n")
	return err
}
