import type {
  CollectionAssertion,
  CollectionAssertionResult,
  RequestTab,
} from "../../lib/types.js";
import { methodAllowsBody } from "../../lib/http.js";

export const performancePlanVersion = "1" as const;

export type PerformanceRunStatus =
  | "pending"
  | "running"
  | "completed"
  | "canceled"
  | "failed";

export type PerformanceWorkloadModel =
  | "constant-vus"
  | "ramping-vus"
  | "constant-arrival-rate"
  | "ramping-arrival-rate";

export type PerformanceThresholdMetric =
  | "latency_p50_ms"
  | "latency_p90_ms"
  | "latency_p95_ms"
  | "latency_p99_ms"
  | "latency_mean_ms"
  | "latency_max_ms"
  | "error_rate"
  | "success_rate"
  | "check_failure_rate"
  | "throughput_per_sec"
  | "dropped_iterations";

export interface PerformanceHeader {
  name: string;
  value: string;
}

export interface PerformanceRequest {
  method: string;
  url: string;
  headers?: PerformanceHeader[];
  body?: string;
  timeoutMs?: number;
  insecureSkipVerify?: boolean;
}

export interface PerformanceExtractor {
  name: string;
  source: "header" | "cookie" | "json_path" | "regex";
  path?: string;
  pattern?: string;
  group?: number;
  default?: string;
  required?: boolean;
  overwrite?: boolean;
}

export interface PerformanceStep {
  id: string;
  name?: string;
  request: PerformanceRequest;
  assertions?: CollectionAssertion[];
  extractors?: PerformanceExtractor[];
  variables?: Record<string, string>;
  tags?: Record<string, string>;
  thinkTimeMs?: number;
}

export interface PerformanceStage {
  name?: string;
  model: PerformanceWorkloadModel;
  durationMs?: number;
  iterations?: number;
  vus?: number;
  startVUs?: number;
  targetVUs?: number;
  maxVUs?: number;
  ratePerSecond?: number;
  startRatePerSecond?: number;
  targetRatePerSecond?: number;
}

export interface PerformanceTransport {
  connectionMode?: "warm" | "cold";
  cookieJarPerVu?: boolean;
  followRedirects?: boolean;
  disableCompression?: boolean;
  forceHttp1?: boolean;
  disableKeepAlives?: boolean;
  suppressDefaultAgent?: boolean;
  defaultTimeoutMs?: number;
  requestBodyLimitBytes?: number;
  responseBodyLimitBytes?: number;
  responseHeaderLimitBytes?: number;
  maxContentEncodings?: number;
}

export interface PerformanceCorrelation {
  enabled?: boolean;
  runIdHeader?: string;
  iterationHeader?: string;
  vuHeader?: string;
  stepIdHeader?: string;
  workerHeader?: string;
}

export interface PerformanceWorkerShard {
  groupId: string;
  index: number;
  count: number;
  sourceFingerprint: string;
  executionFingerprint: string;
  stageIterationOffsets: number[];
  stageVuProfiles: Array<{
    startVUs: number;
    targetVUs: number;
  }>;
}

export interface PerformanceThreshold {
  name?: string;
  metric: PerformanceThresholdMetric;
  operator: "lt" | "lte" | "gt" | "gte" | "eq";
  value: number;
  scope?: {
    stepId?: string;
    stageIndex?: number;
    tagKey?: string;
    tagValue?: string;
  };
}

export interface PerformancePlan {
  $schema?: string;
  version: typeof performancePlanVersion;
  name?: string;
  seed?: number;
  variables?: Record<string, string>;
  tags?: Record<string, string>;
  dataFeeder?: {
    mode?: "sequential" | "random";
    rows: Array<Record<string, string>>;
  };
  setup?: PerformanceStep[];
  scenario: { steps: PerformanceStep[] };
  teardown?: PerformanceStep[];
  workload: { stages: PerformanceStage[] };
  transport?: PerformanceTransport;
  correlation?: PerformanceCorrelation;
  shard?: PerformanceWorkerShard;
  thresholds?: PerformanceThreshold[];
}

export interface PerformanceHistogramBucket {
  upperBoundMs: number;
  count: number;
}

export interface PerformanceLatencyStats {
  count: number;
  minMs: number;
  maxMs: number;
  meanMs: number;
  p50Ms: number;
  p90Ms: number;
  p95Ms: number;
  p99Ms: number;
  buckets?: PerformanceHistogramBucket[];
}

export interface PerformanceMetricGroup {
  requests: number;
  wireRequests: number;
  reusedConnections: number;
  successful: number;
  failed: number;
  checks: number;
  failedChecks: number;
  bytesSent: number;
  bytesReceived: number;
  latency: {
    all: PerformanceLatencyStats;
    success: PerformanceLatencyStats;
    failure: PerformanceLatencyStats;
  };
}

export interface PerformanceRequestTiming {
  dnsMs?: number;
  connectMs?: number;
  tlsMs?: number;
  writeMs?: number;
  ttfbMs?: number;
  downloadMs?: number;
}

export interface PerformanceRequestTimingStats {
  dns: PerformanceLatencyStats;
  connect: PerformanceLatencyStats;
  tls: PerformanceLatencyStats;
  write: PerformanceLatencyStats;
  ttfb: PerformanceLatencyStats;
  download: PerformanceLatencyStats;
}

export interface PerformanceMetricsSnapshot {
  offeredIterations: number;
  startedIterations: number;
  completedIterations: number;
  droppedIterations: number;
  successfulIterations: number;
  failedIterations: number;
  loadDurationMs: number;
  offerDurationMs: number;
  offeredRate: number;
  achievedRate: number;
  requestRate: number;
  maxActiveVUs: number;
  maxInFlightRequests: number;
  schedulingDelay: PerformanceLatencyStats;
  timings: PerformanceRequestTimingStats;
  requests: PerformanceMetricGroup;
  lifecycle: {
    setup: PerformanceMetricGroup;
    teardown: PerformanceMetricGroup;
  };
  byStatus?: Record<string, PerformanceMetricGroup>;
  byError?: Record<string, PerformanceMetricGroup>;
  byStep?: Record<string, PerformanceMetricGroup>;
  byStage?: Record<string, PerformanceMetricGroup>;
  byTag?: Record<string, PerformanceMetricGroup>;
}

export interface PerformanceTimeBucket {
  startUnixMs: number;
  widthMs: number;
  offeredIterations: number;
  startedIterations: number;
  completedIterations: number;
  droppedIterations: number;
  successfulIterations: number;
  failedIterations: number;
  requests: PerformanceMetricGroup;
}

export interface PerformanceSample {
  iteration: number;
  vu: number;
  stageIndex: number;
  stageName?: string;
  stepId: string;
  stepName?: string;
  startedUnixMs: number;
  durationMs: number;
  schedulingDelayMs?: number;
  wireRequests: number;
  reusedConnections?: number;
  timing: PerformanceRequestTiming;
  statusCode?: number;
  success: boolean;
  errorCode?: string;
  error?: string;
  assertions?: CollectionAssertionResult[];
  tags?: Record<string, string>;
  detailsTruncated?: boolean;
  workerIndex?: number;
}

export interface PerformanceGeneratorTelemetry {
  scope: string;
  capturedUnixMs: number;
  workerCount?: number;
  goroutines: number;
  heapAllocBytes: number;
  heapInUseBytes: number;
  sysBytes: number;
  numGc: number;
}

export interface PerformanceThresholdResult {
  threshold: PerformanceThreshold;
  actual: number;
  passed: boolean;
  error?: string;
}

export interface PerformanceSnapshot {
  runId: string;
  status: PerformanceRunStatus;
  name?: string;
  fingerprint: string;
  executionFingerprint?: string;
  startedAt: string;
  finishedAt?: string;
  elapsedMs: number;
  stage?: {
    index: number;
    name?: string;
    model: PerformanceWorkloadModel;
    startedAt: string;
    elapsedMs: number;
    offered: number;
    completed: number;
    dropped: number;
  };
  metrics: PerformanceMetricsSnapshot;
  buckets?: PerformanceTimeBucket[];
  samples?: PerformanceSample[];
  samplesTruncated?: boolean;
  detailsTruncated?: boolean;
  truncatedDetails?: string[];
  thresholds?: PerformanceThresholdResult[];
  generator: PerformanceGeneratorTelemetry;
  error?: string;
}

export interface PerformanceReport extends PerformanceSnapshot {
  plan: PerformancePlan;
  durationMs: number;
}

export function isTerminalPerformanceStatus(
  status: PerformanceRunStatus,
): boolean {
  return status === "completed" || status === "canceled" || status === "failed";
}

export function defaultPerformancePlan(): PerformancePlan {
  return {
    version: performancePlanVersion,
    name: "API load test",
    seed: 1,
    scenario: {
      steps: [{
        id: "request",
        name: "Request",
        request: {
          method: "GET",
          url: "http://localhost:8080/health",
          timeoutMs: 30_000,
        },
        assertions: [{
          target: "status",
          operator: "less_than",
          expected: 400,
        }],
      }],
    },
    workload: {
      stages: [{
        name: "steady",
        model: "constant-vus",
        durationMs: 30_000,
        vus: 5,
      }],
    },
    transport: {
      connectionMode: "warm",
      cookieJarPerVu: true,
      followRedirects: true,
      defaultTimeoutMs: 30_000,
    },
    thresholds: [
      { name: "P95 latency", metric: "latency_p95_ms", operator: "lte", value: 500 },
      { name: "Error budget", metric: "error_rate", operator: "lte", value: 0.01 },
      { name: "No dropped work", metric: "dropped_iterations", operator: "eq", value: 0 },
    ],
  };
}

export function performancePlanFromRequest(
  tab: Pick<
    RequestTab,
    | "name"
    | "method"
    | "url"
    | "headers"
    | "body"
    | "insecureSkipVerify"
    | "literalValues"
  >,
  variables: Record<string, string> = {},
): PerformancePlan {
  if (tab.literalValues) {
    throw new Error(
      "Literal-value requests cannot be converted to a templated performance plan.",
    );
  }
  const plan = defaultPerformancePlan();
  const headers = tab.headers
    .filter((header) => header.enabled && header.key.trim())
    .map((header) => ({ name: header.key.trim(), value: header.value }));
  plan.name = `${tab.name || "Request"} load test`;
  plan.variables = { ...variables };
  plan.scenario.steps[0] = {
    ...plan.scenario.steps[0],
    id: "active-request",
    name: tab.name || "Active request",
    request: {
      method: tab.method,
      url: tab.url,
      headers,
      body: methodAllowsBody(tab.method) ? tab.body : "",
      timeoutMs: 30_000,
      insecureSkipVerify: Boolean(tab.insecureSkipVerify),
    },
  };
  return plan;
}

export function parsePerformancePlan(text: string): PerformancePlan {
  const value: unknown = JSON.parse(text);
  if (!isRecord(value)) {
    throw new Error("Performance plan must be a JSON object.");
  }
  const plan = value as Partial<PerformancePlan>;
  if (plan.version !== performancePlanVersion) {
    throw new Error(`Performance plan version must be ${performancePlanVersion}.`);
  }
  if (plan.seed !== undefined && !Number.isSafeInteger(plan.seed)) {
    throw new Error("Performance plan seed must be a JSON-safe integer.");
  }
  if (!Array.isArray(plan.scenario?.steps) || plan.scenario.steps.length === 0) {
    throw new Error("Performance plan must contain at least one scenario step.");
  }
  if (!plan.scenario.steps.every(isPerformanceStepShape)) {
    throw new Error("Every performance scenario step must contain an id and a request with method and URL.");
  }
  if (!Array.isArray(plan.workload?.stages) || plan.workload.stages.length === 0) {
    throw new Error("Performance plan must contain at least one workload stage.");
  }
  if (!plan.workload.stages.every(isPerformanceStageShape)) {
    throw new Error("Every performance workload stage must contain a supported model.");
  }
  for (const [name, steps] of [["setup", plan.setup], ["teardown", plan.teardown]] as const) {
    if (steps !== undefined && (!Array.isArray(steps) || !steps.every(isPerformanceStepShape))) {
      throw new Error(`Performance plan ${name} must contain valid request steps.`);
    }
  }
  if (
    plan.thresholds !== undefined &&
    (!Array.isArray(plan.thresholds) || !plan.thresholds.every((threshold) => (
      isRecord(threshold) && typeof threshold.metric === "string" &&
      typeof threshold.operator === "string" && typeof threshold.value === "number"
    )))
  ) {
    throw new Error("Performance plan thresholds must contain metric, operator, and numeric value fields.");
  }
  return plan as PerformancePlan;
}

function isRecord(value: unknown): value is Record<string, unknown> {
  return Boolean(value) && typeof value === "object" && !Array.isArray(value);
}

function isPerformanceStepShape(value: unknown): boolean {
  if (!isRecord(value) || typeof value.id !== "string" || !isRecord(value.request)) return false;
  return typeof value.request.method === "string" && typeof value.request.url === "string";
}

function isPerformanceStageShape(value: unknown): boolean {
  if (!isRecord(value) || typeof value.model !== "string") return false;
  return [
    "constant-vus",
    "ramping-vus",
    "constant-arrival-rate",
    "ramping-arrival-rate",
  ].includes(value.model);
}
