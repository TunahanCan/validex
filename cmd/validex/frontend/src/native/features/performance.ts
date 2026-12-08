import {
  downloadText,
  escapeHTML,
  eventElement,
  html,
  Lifecycle,
  setHTML,
  type Disposable,
  type TrustedHTMLFragment,
} from "../../core/dom.js";
import { copyText } from "../clipboard.js";
import { icon } from "../../core/icons.js";
import {
  defaultPerformancePlan,
  isTerminalPerformanceStatus,
  parsePerformancePlan,
  performancePlanFromRequest,
  type PerformanceExtractor,
  type PerformanceMetricGroup,
  type PerformancePlan,
  type PerformanceReport,
  type PerformanceSnapshot,
  type PerformanceStage,
  type PerformanceStep,
  type PerformanceThreshold,
  type PerformanceThresholdMetric,
  type PerformanceWorkloadModel,
} from "../../features/performance/engine.js";
import { performanceService } from "../../features/performance/service.js";
import {
  applyLoadProfile,
  BACKEND_SCENARIO_TEMPLATES,
  buildBucketsCSV,
  buildDryRunPlan,
  buildMarkdownSummary,
  buildSampleCurl,
  buildValidexCLICommand,
  computeEngineApdex,
  computeExecutiveVerdict,
  condenseHistogramBuckets,
  createDefaultExtractor,
  createEmptyStep,
  diagnosePerformanceRun,
  formatDataFeederCSV,
  formatHeadersText,
  formatVariablesText,
  generateK6Script,
  LOAD_PROFILE_PRESETS,
  parseDataFeederText,
  parseHeadersText,
  parseVariablesText,
  performancePlanFromCollection,
  stepFromCurl,
  type BackendTemplateID,
  type LoadProfileID,
} from "../../features/performance/workbench.js";
import { getLocale, subscribeLocale, t } from "../../i18n/locale.js";
import { HTTP_METHODS, methodAllowsBody } from "../../lib/http.js";
import type { BootstrapData, CollectionAssertion, UserError } from "../../lib/types.js";
import {
  collectionLibraryStore,
  selectOrderedCollections,
  selectOrderedRequests,
} from "../../stores/collectionLibrary.js";
import { workspaceStore } from "../../stores/workspace.js";
import {
  emptyToolResult,
  noticeMarkup,
  toolPageHeader,
  type ToolNotice,
} from "../tool.js";
import { mountPerformanceLab as mountColdNetworkProbe } from "./networkProbe.js";

type PerformanceMode = "load" | "network";
type ConfigTab = "scenario" | "workload" | "data" | "sla";
type StepPhase = "setup" | "scenario" | "teardown";
type SampleFilter = "all" | "failed" | "slowest";
type ResultLens = "all" | "overview" | "network" | "sla" | "samples";

interface SavedPlanEntry {
  id: string;
  name: string;
  savedAt: string;
  plan: PerformancePlan;
}

interface StoredBaseline {
  fingerprint: string;
  executionFingerprint?: string;
  savedAt: string;
  name: string;
  p95Ms: number;
  errorRate: number;
  achievedRate: number;
}

interface StoredRun extends StoredBaseline {
  runId: string;
  status: PerformanceSnapshot["status"];
  thresholdFailures?: number;
}

interface PerformanceLoadState {
  mode: PerformanceMode;
  configTab: ConfigTab;
  stepPhase: StepPhase;
  activeProfile?: LoadProfileID;
  selectedStepIndex: number;
  sampleFilter: SampleFilter;
  resultLens: ResultLens;
  curlImportOpen: boolean;
  curlImportText: string;
  plan: PerformancePlan;
  planText: string;
  feederText: string;
  feederMode: "sequential" | "random";
  feederError?: string;
  variablesText: string;
  advancedOpen: boolean;
  runId?: string;
  snapshot?: PerformanceSnapshot;
  report?: PerformanceReport;
  starting: boolean;
  finishing: boolean;
  stopping: boolean;
  notice: ToolNotice | null;
  baseline?: StoredBaseline;
  history: StoredRun[];
  savedPlans: SavedPlanEntry[];
}

const baselineStorageKey = "validex:performance:baseline:v1";
const historyStorageKey = "validex:performance:history:v1";
const savedPlansStorageKey = "validex:performance:savedPlans:v1";
const draftPlanStorageKey = "validex:performance:draft:v1";
const pollIntervalMS = 1_000;
const maximumPollFailures = 5;
const maximumPollBackoffMS = 8_000;

const THRESHOLD_METRICS: readonly PerformanceThresholdMetric[] = [
  "latency_p95_ms",
  "latency_p99_ms",
  "latency_p50_ms",
  "latency_p90_ms",
  "latency_mean_ms",
  "latency_max_ms",
  "error_rate",
  "success_rate",
  "check_failure_rate",
  "throughput_per_sec",
  "dropped_iterations",
];

function isTR(): boolean {
  return getLocale() === "tr";
}

function writeLocalStorage(key: string, value: unknown): boolean {
  try {
    localStorage.setItem(key, JSON.stringify(value));
    return true;
  } catch {
    return false;
  }
}

function readBaseline(): StoredBaseline | undefined {
  try {
    const value = JSON.parse(localStorage.getItem(baselineStorageKey) ?? "null") as
      | Partial<StoredBaseline>
      | null;
    if (
      !value ||
      typeof value.fingerprint !== "string" ||
      typeof value.savedAt !== "string" ||
      typeof value.p95Ms !== "number" ||
      typeof value.errorRate !== "number" ||
      typeof value.achievedRate !== "number"
    ) return undefined;
    return {
      fingerprint: value.fingerprint,
      executionFingerprint: typeof value.executionFingerprint === "string" ? value.executionFingerprint : undefined,
      savedAt: value.savedAt,
      name: typeof value.name === "string" ? value.name : "Performance baseline",
      p95Ms: value.p95Ms,
      errorRate: value.errorRate,
      achievedRate: value.achievedRate,
    };
  } catch {
    return undefined;
  }
}

function readHistory(): StoredRun[] {
  try {
    const values = JSON.parse(localStorage.getItem(historyStorageKey) ?? "[]") as unknown;
    if (!Array.isArray(values)) return [];
    return values.filter((value): value is StoredRun => Boolean(
      value && typeof value === "object" &&
      typeof (value as Partial<StoredRun>).runId === "string" &&
      typeof (value as Partial<StoredRun>).fingerprint === "string" &&
      typeof (value as Partial<StoredRun>).savedAt === "string" &&
      ["completed", "canceled", "failed"].includes(String((value as Partial<StoredRun>).status)) &&
      typeof (value as Partial<StoredRun>).p95Ms === "number" &&
      typeof (value as Partial<StoredRun>).errorRate === "number" &&
      typeof (value as Partial<StoredRun>).achievedRate === "number",
    )).slice(0, 20);
  } catch {
    return [];
  }
}

function readSavedPlans(): SavedPlanEntry[] {
  try {
    const raw = JSON.parse(localStorage.getItem(savedPlansStorageKey) ?? "[]") as unknown;
    if (!Array.isArray(raw)) return [];
    return raw.filter((item): item is SavedPlanEntry => Boolean(
      item && typeof item === "object" &&
      typeof (item as Partial<SavedPlanEntry>).id === "string" &&
      typeof (item as Partial<SavedPlanEntry>).name === "string" &&
      typeof (item as Partial<SavedPlanEntry>).savedAt === "string" &&
      (item as Partial<SavedPlanEntry>).plan?.version === "1" &&
      Array.isArray((item as Partial<SavedPlanEntry>).plan?.scenario?.steps),
    )).slice(0, 25);
  } catch {
    return [];
  }
}

function readDraftPlan(): PerformancePlan | undefined {
  try {
    const raw = localStorage.getItem(draftPlanStorageKey);
    if (!raw) return undefined;
    return parsePerformancePlan(raw);
  } catch {
    return undefined;
  }
}

function getPhaseSteps(plan: PerformancePlan, phase: StepPhase): PerformanceStep[] {
  if (phase === "setup") return plan.setup ?? [];
  if (phase === "teardown") return plan.teardown ?? [];
  return plan.scenario.steps;
}

function ensurePhaseSteps(plan: PerformancePlan, phase: StepPhase): PerformanceStep[] {
  if (phase === "setup") {
    if (!plan.setup) plan.setup = [];
    return plan.setup;
  }
  if (phase === "teardown") {
    if (!plan.teardown) plan.teardown = [];
    return plan.teardown;
  }
  return plan.scenario.steps;
}

function storedRun(snapshot: PerformanceSnapshot): StoredRun {
  return {
    runId: snapshot.runId,
    status: snapshot.status,
    fingerprint: snapshot.fingerprint,
    executionFingerprint: snapshot.executionFingerprint,
    savedAt: snapshot.finishedAt || new Date().toISOString(),
    name: snapshot.name || "Performance run",
    p95Ms: snapshot.metrics.requests.latency.all.p95Ms,
    errorRate: errorRate(snapshot.metrics.requests),
    achievedRate: snapshot.metrics.achievedRate,
    thresholdFailures: failedThresholdCount(snapshot),
  };
}

function userErrorText(error: UserError | undefined, fallback: string): ToolNotice {
  if (!error) return { tone: "error", message: fallback };
  return {
    tone: "error",
    title: error.title,
    message: error.message || fallback,
    hint: error.hint,
    technical: error.technical,
  };
}

function unexpectedPerformanceError(error: unknown, fallback: string): ToolNotice {
  return {
    tone: "error",
    message: fallback,
    technical: error instanceof Error ? error.message : String(error),
  };
}

function firstStep(plan: PerformancePlan): PerformanceStep {
  return plan.scenario.steps[0] ?? defaultPerformancePlan().scenario.steps[0];
}

function planSafetyProfile(plan: PerformancePlan): {
  peakLoad: number;
  totalSeconds: number;
  iterations: number;
} {
  let peakLoad = 0;
  let totalMilliseconds = 0;
  let iterations = 0;
  for (const stage of plan.workload.stages) {
    peakLoad = Math.max(
      peakLoad,
      stage.ratePerSecond ?? 0,
      stage.startRatePerSecond ?? 0,
      stage.targetRatePerSecond ?? 0,
      stage.vus ?? 0,
      stage.startVUs ?? 0,
      stage.targetVUs ?? 0,
      stage.maxVUs ?? 0,
    );
    totalMilliseconds += stage.durationMs ?? 0;
    iterations += stage.iterations ?? 0;
  }
  return {
    peakLoad,
    totalSeconds: Math.ceil(totalMilliseconds / 1000),
    iterations,
  };
}

function plannedTotalDurationMs(plan: PerformancePlan): number {
  return plan.workload.stages.reduce((sum, stage) => sum + (stage.durationMs ?? 0), 0);
}

function thresholdValue(
  plan: PerformancePlan,
  metric: "latency_p95_ms" | "error_rate",
  fallback: number,
): number {
  return plan.thresholds?.find(
    (threshold) => threshold.metric === metric && isGlobalThreshold(threshold),
  )?.value ?? fallback;
}

function isGlobalThreshold(threshold: PerformanceThreshold): boolean {
  const scope = threshold.scope;
  return !scope || (
    !scope.stepId &&
    scope.stageIndex === undefined &&
    !scope.tagKey &&
    !scope.tagValue
  );
}

function percentage(value: number): string {
  return `${(value * 100).toFixed(value < 0.01 ? 2 : 1)}%`;
}

function errorRate(group: PerformanceMetricGroup): number {
  return group.requests > 0 ? group.failed / group.requests : 0;
}

function activeRequest() {
  const workspace = workspaceStore.getState();
  return workspace.tabs.find((tab) => tab.id === workspace.activeTabID);
}

function activeEnvironmentVariables(
  bootstrap: Pick<BootstrapData, "environments"> | undefined,
): Record<string, string> {
  const workspace = workspaceStore.getState();
  const environments = [
    ...(bootstrap?.environments ?? []),
    ...(workspace.customEnvironments ?? []),
  ];
  const environment =
    environments.find(
      (candidate) => candidate.id === workspace.activeEnvironmentID,
    ) ?? environments[0];
  const environmentID = environment?.id ?? workspace.activeEnvironmentID;
  return {
    ...(workspace.globalVariables ?? {}),
    ...(environment?.variables ?? {}),
    ...(workspace.environmentVariables[environmentID] ?? {}),
  };
}

function formatMetric(value: number, fractionDigits = 1): string {
  return Number.isFinite(value) ? value.toFixed(fractionDigits) : "0.0";
}

function formatBytes(value: number): string {
  if (!Number.isFinite(value) || value <= 0) return "0 B";
  const units = ["B", "KiB", "MiB", "GiB", "TiB"];
  const power = Math.min(units.length - 1, Math.floor(Math.log(value) / Math.log(1024)));
  return `${formatMetric(value / 1024 ** power, power === 0 ? 0 : 1)} ${units[power]}`;
}

function failedThresholdCount(snapshot: PerformanceSnapshot): number {
  return (snapshot.thresholds ?? []).filter((result) => !result.passed).length;
}

function terminalTone(snapshot: PerformanceSnapshot): ToolNotice["tone"] {
  if (snapshot.status === "completed") {
    return failedThresholdCount(snapshot) === 0 ? "success" : "error";
  }
  return snapshot.status === "canceled" ? "warning" : "error";
}

function thresholdLabel(metric: string): string {
  return metric
    .replaceAll("_", " ")
    .replace(/\b\w/g, (character) => character.toUpperCase());
}

function stageLabel(snapshot: PerformanceSnapshot): string {
  if (!snapshot.stage) return "—";
  return snapshot.stage.name || snapshot.stage.model;
}

/* ---------- Load Shape SVG Preview ---------- */

function workloadShapePreview(stages: readonly PerformanceStage[]): TrustedHTMLFragment {
  if (stages.length === 0) return html``;
  const totalMs = Math.max(
    1,
    stages.reduce((acc, s) => acc + Math.max(1000, s.durationMs ?? (s.iterations ? s.iterations * 100 : 10_000)), 0),
  );
  const points: Array<{ t: number; y: number }> = [];
  let cursor = 0;
  let maxLoad = 1;
  for (const s of stages) {
    const dur = Math.max(1000, s.durationMs ?? (s.iterations ? s.iterations * 100 : 10_000));
    let startVal = 0;
    let endVal = 0;
    if (s.model === "constant-vus") {
      startVal = s.vus ?? 1;
      endVal = startVal;
    } else if (s.model === "ramping-vus") {
      startVal = s.startVUs ?? 0;
      endVal = s.targetVUs ?? 1;
    } else if (s.model === "constant-arrival-rate") {
      startVal = s.ratePerSecond ?? 1;
      endVal = startVal;
    } else {
      startVal = s.startRatePerSecond ?? 0;
      endVal = s.targetRatePerSecond ?? 1;
    }
    maxLoad = Math.max(maxLoad, startVal, endVal);
    points.push({ t: cursor, y: startVal });
    cursor += dur;
    points.push({ t: cursor, y: endVal });
  }
  const W = 420;
  const H = 64;
  const padX = 6;
  const padY = 6;
  const coords = points.map((p) => {
    const x = padX + (p.t / totalMs) * (W - padX * 2);
    const y = H - padY - (p.y / maxLoad) * (H - padY * 2);
    return `${x.toFixed(1)},${y.toFixed(1)}`;
  });
  const lineStr = coords.join(" ");
  const areaStr = `${padX},${H - padY} ${lineStr} ${W - padX},${H - padY}`;
  const isRate = stages.some((s) => s.model.includes("arrival-rate"));
  const totalSec = Math.round(totalMs / 1000);
  return html`
    <div class="perf-shape-preview">
      <div class="perf-shape-meta">
        <span>${t("perfLab.loadCurvePreview")}</span>
        <small>${stages.length} ${t("perfLab.stageS")} · ~${totalSec}s · ${t("perfLab.peak")} ${maxLoad} ${isRate ? "RPS" : "VU"}</small>
      </div>
      <svg viewBox="0 0 ${W} ${H}" preserveAspectRatio="none" role="img" aria-label="Workload shape">
        <polygon class="perf-shape-area" points="${areaStr}" />
        <polyline class="perf-shape-line" points="${lineStr}" />
      </svg>
    </div>
  `;
}

/* ---------- Results Telemetry Components ---------- */

function summaryCards(snapshot: PerformanceSnapshot, p95TargetMs: number): TrustedHTMLFragment {
  const metrics = snapshot.metrics;
  const requests = metrics.requests;
  const failureRate = errorRate(requests);
  const apdex = computeEngineApdex(snapshot, p95TargetMs);
  const reuseRatio = requests.wireRequests > 0
    ? `${((requests.reusedConnections / requests.wireRequests) * 100).toFixed(0)}%`
    : "—";
  const cards: Array<{ label: string; value: string; sub?: string; accent?: boolean; danger?: boolean }> = [
    { label: t("performance.load.requestRate"), value: `${formatMetric(metrics.requestRate)} /s`, accent: true },
    { label: t("performance.load.p95Result"), value: `${formatMetric(requests.latency.all.p95Ms)} ms`, accent: true },
    { label: "P99", value: `${formatMetric(requests.latency.all.p99Ms)} ms` },
    { label: t("performance.load.errorResult"), value: percentage(failureRate), sub: `${requests.failed} ${t("perfLab.failed")}`, danger: failureRate > 0 },
    { label: "Apdex", value: apdex.score === null ? "—" : apdex.score.toFixed(2), sub: `T=${Math.round(apdex.thresholdMs)}ms` },
    { label: t("performance.load.offered"), value: `${formatMetric(metrics.offeredRate)} /s`, sub: `${t("perfLab.achieved")} ${formatMetric(metrics.achievedRate)} /s` },
    { label: t("performance.load.dropped"), value: String(metrics.droppedIterations), danger: metrics.droppedIterations > 0 },
    { label: t("performance.load.requests"), value: String(requests.requests) },
    { label: t("performance.load.wireRequests"), value: String(requests.wireRequests), sub: `${reuseRatio} ${t("perfLab.reused")}` },
    { label: t("perfLab.bandwidth"), value: `↓${formatBytes(requests.bytesReceived)}`, sub: `↑${formatBytes(requests.bytesSent)}` },
    { label: t("performance.load.maxVUs"), value: String(metrics.maxActiveVUs), sub: `${metrics.maxInFlightRequests} ${t("perfLab.inFlight")}` },
  ];
  const lat = requests.latency.all;
  return html`
    <div class="performance-engine-metrics" aria-label="Performance metrics">
      ${cards.map((card) => html`
        <article class="${card.danger ? "is-danger" : card.accent ? "is-accent" : ""}">
          <span>${card.label}</span>
          <strong>${card.value}</strong>
          ${card.sub ? html`<small>${card.sub}</small>` : ""}
        </article>
      `)}
    </div>
    <div class="perf-percentile-strip" aria-label="Latency percentiles">
      <span><small>Min</small><b>${formatMetric(lat.minMs)} ms</b></span>
      <span><small>Mean</small><b>${formatMetric(lat.meanMs)} ms</b></span>
      <span><small>P50</small><b>${formatMetric(lat.p50Ms)} ms</b></span>
      <span><small>P90</small><b>${formatMetric(lat.p90Ms)} ms</b></span>
      <span class="is-highlight"><small>P95</small><b>${formatMetric(lat.p95Ms)} ms</b></span>
      <span class="is-highlight"><small>P99</small><b>${formatMetric(lat.p99Ms)} ms</b></span>
      <span><small>Max</small><b>${formatMetric(lat.maxMs)} ms</b></span>
    </div>
  `;
}

function diagnosticsBanner(snapshot: PerformanceSnapshot): TrustedHTMLFragment {
  const findings = diagnosePerformanceRun(snapshot);
  if (findings.length === 0) return html``;
  return html`
    <section class="performance-engine-panel perf-diagnostics-panel">
      <header>
        <h2>${t("perfLab.automatedBottleneckHealthDiagnostics")}</h2>
        <small>${findings.length} ${t("perfLab.insightS")}</small>
      </header>
      <div class="perf-findings-list">
        ${findings.map((f) => html`
          <article class="perf-finding is-${f.severity}">
            <span class="perf-finding-dot" aria-hidden="true"></span>
            <div>
              <strong>${isTR() ? f.titleTr : f.titleEn}</strong>
              <p>${isTR() ? f.detailTr : f.detailEn}</p>
            </div>
          </article>
        `)}
      </div>
    </section>
  `;
}

function executiveVerdictBanner(snapshot: PerformanceSnapshot): TrustedHTMLFragment {
  if (!isTerminalPerformanceStatus(snapshot.status)) return html``;
  const v = computeExecutiveVerdict(snapshot);
  const titleKey = v.verdict === "pass"
    ? "perfLab.verdictPass"
    : v.verdict === "warn"
      ? "perfLab.verdictWarn"
      : "perfLab.verdictFail";
  const subtitle = v.verdict === "pass"
    ? t("perfLab.verdictPassSub", { passed: v.passedThresholds })
    : v.verdict === "warn"
      ? t("perfLab.verdictWarnSub")
      : t("perfLab.verdictFailSub", { failed: v.failedThresholds });
  return html`
    <section class="perf-verdict-banner is-${v.verdict}" aria-label="Executive performance verdict">
      <div class="perf-verdict-main">
        <span class="perf-verdict-badge">${t(titleKey)}</span>
        <p>${subtitle}</p>
      </div>
      <div class="perf-verdict-metrics">
        <div>
          <span>${t("perfLab.tailSpread")}</span>
          <strong>${v.tailAmplification.toFixed(1)}×</strong>
        </div>
        <div>
          <span>${t("perfLab.offerEfficiency")}</span>
          <strong>${v.offerEfficiencyPct.toFixed(0)}%</strong>
        </div>
        <div>
          <span>${t("perfLab.connReuse")}</span>
          <strong>${v.connectionReusePct.toFixed(0)}%</strong>
        </div>
        <div>
          <span>${t("perfLab.peakRps")}</span>
          <strong>${formatMetric(v.peakBucketRps)} /s</strong>
        </div>
        <div>
          <span>${t("perfLab.ttfbShare")}</span>
          <strong>${v.ttfbSharePct.toFixed(0)}%</strong>
        </div>
      </div>
    </section>
  `;
}

function dualTimelineCharts(snapshot: PerformanceSnapshot, p95TargetMs?: number): TrustedHTMLFragment {
  const buckets = (snapshot.buckets ?? []).slice(-60);
  if (buckets.length === 0) return html``;

  const W = 560;
  const H = 136;
  const padX = 10;
  const padY = 12;
  const innerW = W - padX * 2;
  const innerH = H - padY * 2;

  const observedMaxLatency = Math.max(
    1,
    ...buckets.map((b) => Math.max(b.requests.latency.all.p99Ms, b.requests.latency.all.p95Ms, b.requests.latency.all.p50Ms)),
  );
  const showSlaLine = Boolean(p95TargetMs && p95TargetMs > 0 && p95TargetMs <= observedMaxLatency * 1.6);
  const maxLatency = showSlaLine && p95TargetMs ? Math.max(observedMaxLatency, p95TargetMs * 1.08) : observedMaxLatency;
  const xFor = (idx: number) =>
    buckets.length === 1 ? padX + innerW / 2 : padX + (idx / (buckets.length - 1)) * innerW;
  const yLat = (ms: number) => padY + innerH - (ms / maxLatency) * innerH;

  const poly = (pick: (b: (typeof buckets)[number]) => number) =>
    buckets.map((b, i) => `${xFor(i).toFixed(1)},${yLat(pick(b)).toFixed(1)}`).join(" ");

  const p50Line = poly((b) => b.requests.latency.all.p50Ms);
  const p95Line = poly((b) => b.requests.latency.all.p95Ms);
  const p99Line = poly((b) => b.requests.latency.all.p99Ms);

  const maxRps = Math.max(
    1,
    ...buckets.map((b) => b.requests.requests / Math.max(0.1, (b.widthMs || 1000) / 1000)),
  );
  const yRps = (rps: number) => padY + innerH - (rps / maxRps) * innerH;
  const rpsPoints = buckets.map((b, i) => {
    const rps = b.requests.requests / Math.max(0.1, (b.widthMs || 1000) / 1000);
    return `${xFor(i).toFixed(1)},${yRps(rps).toFixed(1)}`;
  });
  const rpsLine = rpsPoints.join(" ");
  const rpsArea = `${xFor(0).toFixed(1)},${padY + innerH} ${rpsLine} ${xFor(buckets.length - 1).toFixed(1)},${padY + innerH}`;
  const barWidth = Math.max(3, Math.min(12, innerW / Math.max(1, buckets.length) * 0.55));
  const slaY = showSlaLine && p95TargetMs ? yLat(p95TargetMs) : 0;

  return html`
    <div class="perf-charts-grid">
      <section class="performance-engine-chart" aria-label="Latency timeline">
        <header>
          <strong>${t("perfLab.latencyOverTimeP50")}</strong>
          <small>${buckets.length}s · max ${formatMetric(observedMaxLatency)} ms</small>
        </header>
        <svg class="perf-svg-chart" viewBox="0 0 ${W} ${H}" preserveAspectRatio="none">
          <path class="perf-grid-lines" d="M${padX} ${padY}H${W - padX} M${padX} ${padY + innerH / 2}H${W - padX} M${padX} ${padY + innerH}H${W - padX}" />
          ${showSlaLine
            ? html`<line class="perf-sla-line" x1="${padX}" y1="${slaY.toFixed(1)}" x2="${W - padX}" y2="${slaY.toFixed(1)}" />`
            : ""}
          <polyline class="perf-line-p99" points="${p99Line}" />
          <polyline class="perf-line-p95" points="${p95Line}" />
          <polyline class="perf-line-p50" points="${p50Line}" />
          ${buckets.map((b, i) => {
            const lat = b.requests.latency.all;
            const tip = `${new Date(b.startUnixMs).toLocaleTimeString()} · P50 ${formatMetric(lat.p50Ms)}ms · P95 ${formatMetric(lat.p95Ms)}ms · P99 ${formatMetric(lat.p99Ms)}ms${b.requests.failed > 0 ? ` · ${b.requests.failed} failed` : ""}`;
            return b.requests.failed > 0
              ? html`<circle class="perf-dot-err" cx="${xFor(i).toFixed(1)}" cy="${yLat(lat.p95Ms).toFixed(1)}" r="3.4"><title>${tip}</title></circle>`
              : html`<circle class="perf-dot-hit" cx="${xFor(i).toFixed(1)}" cy="${yLat(lat.p95Ms).toFixed(1)}" r="4"><title>${tip}</title></circle>`;
          })}
        </svg>
        <div class="perf-chart-legend">
          <span><i class="is-p50"></i>P50</span>
          <span><i class="is-p95"></i>P95</span>
          <span><i class="is-p99"></i>P99</span>
          ${showSlaLine && p95TargetMs ? html`<span><i class="is-sla"></i>${t("perfLab.slaTargetLine")} (${formatMetric(p95TargetMs, 0)} ms)</span>` : ""}
          <span><i class="is-err"></i>${t("perfLab.errors")}</span>
        </div>
      </section>

      <section class="performance-engine-chart" aria-label="Throughput timeline">
        <header>
          <strong>${t("perfLab.throughputReqSFailures")}</strong>
          <small>${buckets.length}s · peak ${formatMetric(maxRps)} req/s</small>
        </header>
        <svg class="perf-svg-chart" viewBox="0 0 ${W} ${H}" preserveAspectRatio="none">
          <path class="perf-grid-lines" d="M${padX} ${padY}H${W - padX} M${padX} ${padY + innerH / 2}H${W - padX} M${padX} ${padY + innerH}H${W - padX}" />
          <polygon class="perf-area-rps" points="${rpsArea}" />
          <polyline class="perf-line-rps" points="${rpsLine}" />
          ${buckets.map((b, i) => {
            const rps = b.requests.requests / Math.max(0.1, (b.widthMs || 1000) / 1000);
            const tip = `${new Date(b.startUnixMs).toLocaleTimeString()} · ${formatMetric(rps)} req/s · ${b.requests.failed} errors`;
            const errRect = b.requests.failed > 0
              ? html`<rect class="perf-bar-err" x="${(xFor(i) - barWidth / 2).toFixed(1)}" y="${(padY + innerH - Math.max(4, ((b.requests.failed / Math.max(0.1, (b.widthMs || 1000) / 1000)) / maxRps) * innerH)).toFixed(1)}" width="${barWidth.toFixed(1)}" height="${Math.max(4, ((b.requests.failed / Math.max(0.1, (b.widthMs || 1000) / 1000)) / maxRps) * innerH).toFixed(1)}"><title>${tip}</title></rect>`
              : "";
            return html`${errRect}<circle class="perf-dot-hit" cx="${xFor(i).toFixed(1)}" cy="${yRps(rps).toFixed(1)}" r="4"><title>${tip}</title></circle>`;
          })}
        </svg>
        <div class="perf-chart-legend">
          <span><i class="is-rps"></i>${t("perfLab.requestsS")}</span>
          <span><i class="is-err"></i>${t("perfLab.failedS")}</span>
        </div>
      </section>
    </div>
  `;
}

function histogramPanel(snapshot: PerformanceSnapshot): TrustedHTMLFragment {
  const bins = condenseHistogramBuckets(snapshot.metrics.requests.latency.all.buckets, 10);
  if (bins.length === 0) return html``;
  const maxCount = Math.max(1, ...bins.map((b) => b.count));
  return html`
    <section class="performance-engine-panel">
      <header>
        <h2>${t("perfLab.latencyDistribution")}</h2>
        <small>${snapshot.metrics.requests.requests} ${t("perfLab.samples")}</small>
      </header>
      <div class="perf-histogram">
        ${bins.map((bin) => html`
          <div class="perf-hist-row">
            <span class="perf-hist-label">${bin.label}</span>
            <span class="perf-hist-bar"><i style="width:${Math.max(2, (bin.count / maxCount) * 100).toFixed(1)}%"></i></span>
            <strong class="perf-hist-count">${bin.count} <small>(${bin.percent.toFixed(1)}%)</small></strong>
          </div>
        `)}
      </div>
    </section>
  `;
}

function statusAndErrorPanels(snapshot: PerformanceSnapshot): TrustedHTMLFragment {
  const statuses = Object.entries(snapshot.metrics.byStatus ?? {}).sort((a, b) => a[0].localeCompare(b[0]));
  const errors = Object.entries(snapshot.metrics.byError ?? {}).sort((a, b) => b[1].requests - a[1].requests);
  if (statuses.length === 0 && errors.length === 0) return html``;
  const total = Math.max(1, snapshot.metrics.requests.requests);

  const statusTone = (code: string) => {
    if (code.startsWith("2")) return "is-2xx";
    if (code.startsWith("3")) return "is-3xx";
    if (code.startsWith("4")) return "is-4xx";
    return "is-5xx";
  };

  return html`
    <section class="performance-engine-panel">
      <header>
        <h2>${t("perfLab.httpStatusErrorBreakdown")}</h2>
        <small>${statuses.length} ${t("perfLab.codes")}${errors.length > 0 ? ` · ${errors.length} ${t("perfLab.errorTypes")}` : ""}</small>
      </header>
      ${statuses.length > 0
        ? html`
            <div class="perf-status-list">
              ${statuses.map(([code, group]) => {
                const share = (group.requests / total) * 100;
                return html`
                  <div class="perf-status-row">
                    <span class="perf-status-badge ${statusTone(code)}">HTTP ${code}</span>
                    <span class="perf-status-bar"><i class="${statusTone(code)}" style="width:${Math.max(2, share).toFixed(1)}%"></i></span>
                    <span class="perf-status-meta"><strong>${group.requests}</strong> <small>(${share.toFixed(1)}% · P95 ${formatMetric(group.latency.all.p95Ms)} ms)</small></span>
                  </div>
                `;
              })}
            </div>
          `
        : ""}
      ${errors.length > 0
        ? html`
            <div class="perf-error-breakdown">
              <h3>${t("perfLab.failureReasons")}</h3>
              <ul>
                ${errors.map(([code, group]) => html`
                  <li>
                    <code>${code}</code>
                    <strong>${group.requests}×</strong>
                    <small>${((group.requests / total) * 100).toFixed(1)}%</small>
                  </li>
                `)}
              </ul>
            </div>
          `
        : ""}
    </section>
  `;
}

function stepBreakdownTable(snapshot: PerformanceSnapshot): TrustedHTMLFragment {
  const steps = Object.entries(snapshot.metrics.byStep ?? {});
  if (steps.length <= 1) return html``;
  return html`
    <section class="performance-engine-panel">
      <header>
        <h2>${t("perfLab.perStepBreakdown")}</h2>
        <small>${steps.length} ${t("perfLab.steps")}</small>
      </header>
      <div class="performance-engine-table-wrap">
        <table>
          <thead><tr>
            <th>${t("perfLab.step")}</th>
            <th>${t("performance.load.requests")}</th>
            <th>P50</th>
            <th>P95</th>
            <th>P99</th>
            <th>${t("performance.load.errorResult")}</th>
          </tr></thead>
          <tbody>
            ${steps.map(([stepId, group]) => html`
              <tr>
                <td><code>${stepId}</code></td>
                <td>${group.requests}</td>
                <td>${formatMetric(group.latency.all.p50Ms)} ms</td>
                <td><strong>${formatMetric(group.latency.all.p95Ms)} ms</strong></td>
                <td>${formatMetric(group.latency.all.p99Ms)} ms</td>
                <td class="${group.failed > 0 ? "is-error" : ""}">${percentage(errorRate(group))}</td>
              </tr>
            `)}
          </tbody>
        </table>
      </div>
    </section>
  `;
}

function timingTable(snapshot: PerformanceSnapshot): TrustedHTMLFragment {
  const metrics = snapshot.metrics;
  const rows = [
    { key: "queue", name: t("performance.load.schedulingDelay"), stats: metrics.schedulingDelay },
    { key: "dns", name: "DNS", stats: metrics.timings.dns },
    { key: "connect", name: t("performance.load.connect"), stats: metrics.timings.connect },
    { key: "tls", name: "TLS", stats: metrics.timings.tls },
    { key: "write", name: t("performance.load.write"), stats: metrics.timings.write },
    { key: "ttfb", name: "TTFB", stats: metrics.timings.ttfb },
    { key: "download", name: t("performance.load.download"), stats: metrics.timings.download },
  ];
  const stackedTotal = Math.max(
    0.001,
    metrics.timings.dns.p95Ms +
      metrics.timings.connect.p95Ms +
      metrics.timings.tls.p95Ms +
      metrics.timings.write.p95Ms +
      metrics.timings.ttfb.p95Ms +
      metrics.timings.download.p95Ms,
  );
  const stackedParts = rows.slice(1).filter((r) => r.stats.p95Ms > 0);
  return html`
    <section class="performance-engine-panel">
      <header>
        <h2>${t("performance.load.phaseTimings")}</h2>
        <small>${t("performance.load.connectionReuse", {
          reused: metrics.requests.reusedConnections,
          wire: metrics.requests.wireRequests,
        })}</small>
      </header>
      ${stackedParts.length > 0
        ? html`
            <div class="perf-waterfall-wrap">
              <div class="perf-phase-bar" title="${t("perfLab.phaseWaterfall")}">
                ${stackedParts.map((part) => html`<i class="is-phase-${part.key}" style="width:${Math.max(2, (part.stats.p95Ms / stackedTotal) * 100).toFixed(1)}%" title="${part.name}: P95 ${formatMetric(part.stats.p95Ms)} ms (${((part.stats.p95Ms / stackedTotal) * 100).toFixed(0)}%)"></i>`)}
              </div>
              <div class="perf-phase-legend">
                ${stackedParts.map((part) => html`<span><i class="is-phase-${part.key}"></i>${part.name} <strong>${((part.stats.p95Ms / stackedTotal) * 100).toFixed(0)}%</strong></span>`)}
              </div>
            </div>
          `
        : ""}
      <div class="performance-engine-table-wrap">
        <table>
          <thead><tr>
            <th>${t("performance.load.phase")}</th>
            <th>${t("performance.load.count")}</th>
            <th>Mean</th>
            <th>P50</th>
            <th>P95</th>
            <th>Max</th>
          </tr></thead>
          <tbody>${rows.map(({ name, stats }) => html`<tr>
            <td>${name}</td>
            <td>${stats.count}</td>
            <td>${formatMetric(stats.meanMs)} ms</td>
            <td>${formatMetric(stats.p50Ms)} ms</td>
            <td>${formatMetric(stats.p95Ms)} ms</td>
            <td>${formatMetric(stats.maxMs)} ms</td>
          </tr>`)}</tbody>
        </table>
      </div>
    </section>
  `;
}

function lifecycleTable(snapshot: PerformanceSnapshot): TrustedHTMLFragment {
  const rows = [
    { name: "Setup", group: snapshot.metrics.lifecycle.setup },
    { name: "Teardown", group: snapshot.metrics.lifecycle.teardown },
  ];
  if (rows.every(({ group }) => group.requests === 0)) return html``;
  return html`
    <section class="performance-engine-panel">
      <header>
        <h2>${t("performance.load.lifecycle")}</h2>
        <small>${t("performance.load.lifecycleHint")}</small>
      </header>
      <div class="performance-engine-table-wrap"><table>
        <thead><tr>
          <th>${t("performance.load.phase")}</th>
          <th>${t("performance.load.requests")}</th>
          <th>${t("performance.load.successful")}</th>
          <th>${t("performance.load.failedCount")}</th>
          <th>P95</th>
        </tr></thead>
        <tbody>${rows.map(({ name, group }) => html`<tr>
          <td>${name}</td>
          <td>${group.requests}</td>
          <td>${group.successful}</td>
          <td>${group.failed}</td>
          <td>${formatMetric(group.latency.all.p95Ms)} ms</td>
        </tr>`)}</tbody>
      </table></div>
    </section>
  `;
}

function generatorPanel(snapshot: PerformanceSnapshot): TrustedHTMLFragment {
  const generator = snapshot.generator;
  if (!generator) {
    return html`<p class="performance-engine-generator-hint">${t("performance.load.generatorHint")}</p>`;
  }
  const cards = [
    { label: t("performance.load.generatorGoroutines"), value: String(generator.goroutines) },
    { label: t("performance.load.generatorHeapAlloc"), value: formatBytes(generator.heapAllocBytes) },
    { label: t("performance.load.generatorHeapInUse"), value: formatBytes(generator.heapInUseBytes) },
    { label: t("performance.load.generatorSystem"), value: formatBytes(generator.sysBytes) },
    { label: t("performance.load.generatorGC"), value: String(generator.numGc) },
    { label: t("performance.load.generatorWorkers"), value: String(generator.workerCount ?? 1) },
  ];
  const captured = generator.capturedUnixMs > 0
    ? new Date(generator.capturedUnixMs).toLocaleTimeString()
    : "—";
  return html`
    <section class="performance-engine-panel performance-engine-generator">
      <header>
        <div>
          <h2>${t("performance.load.generatorTitle")}</h2>
          <small>${t("performance.load.generatorScope", { scope: generator.scope, captured })}</small>
        </div>
        <span>${t("performance.load.generatorNotTarget")}</span>
      </header>
      <div class="performance-engine-generator-metrics">
        ${cards.map((card) => html`<article><span>${card.label}</span><strong>${card.value}</strong></article>`)}
      </div>
      <p>${t("performance.load.generatorHint")}</p>
    </section>
  `;
}

function stageBreakdownTable(snapshot: PerformanceSnapshot): TrustedHTMLFragment {
  const stages = Object.entries(snapshot.metrics.byStage ?? {})
    .sort(([left], [right]) => Number(left) - Number(right));
  if (stages.length === 0) return html``;
  return html`
    <section class="performance-engine-panel">
      <header><h2>${t("performance.load.stageBreakdown")}</h2></header>
      <div class="performance-engine-table-wrap"><table>
        <thead><tr>
          <th>${t("performance.load.stageColumn")}</th>
          <th>${t("performance.load.requests")}</th>
          <th>${t("performance.load.successful")}</th>
          <th>${t("performance.load.failedCount")}</th>
          <th>P95</th>
          <th>${t("performance.load.errorResult")}</th>
        </tr></thead>
        <tbody>${stages.map(([index, group]) => html`<tr>
          <td>${t("performance.load.stageNumber", { index: Number(index) + 1 })}</td>
          <td>${group.requests}</td>
          <td>${group.successful}</td>
          <td>${group.failed}</td>
          <td>${formatMetric(group.latency.all.p95Ms)} ms</td>
          <td>${percentage(errorRate(group))}</td>
        </tr>`)}</tbody>
      </table></div>
    </section>
  `;
}

function thresholdTable(snapshot: PerformanceSnapshot): TrustedHTMLFragment {
  const thresholds = snapshot.thresholds ?? [];
  if (thresholds.length === 0) return html``;
  return html`
    <section class="performance-engine-panel">
      <header><h2>${t("performance.load.thresholds")}</h2></header>
      <div class="performance-engine-table-wrap">
        <table>
          <thead><tr>
            <th>${t("performance.load.threshold")}</th>
            <th>${t("performance.load.actual")}</th>
            <th>${t("performance.load.result")}</th>
          </tr></thead>
          <tbody>
            ${thresholds.map((result) => html`
              <tr>
                <td>
                  ${result.threshold.name || thresholdLabel(result.threshold.metric)}
                  ${result.threshold.scope?.stepId ? html` <small><code>[${result.threshold.scope.stepId}]</code></small>` : ""}
                </td>
                <td><code>${formatMetric(result.actual, 3)}</code></td>
                <td>
                  <span class="performance-engine-check ${result.passed && !result.error ? "is-passed" : "is-failed"}">
                    ${result.passed && !result.error ? t("performance.load.pass") : t("performance.load.fail")}
                  </span>
                  ${result.error ? html`<small class="is-error">${result.error}</small>` : ""}
                </td>
              </tr>
            `)}
          </tbody>
        </table>
      </div>
    </section>
  `;
}

function sampleTable(snapshot: PerformanceSnapshot, filter: SampleFilter): TrustedHTMLFragment {
  const rawSamples = snapshot.samples ?? [];
  if (rawSamples.length === 0) return html``;
  let samples = [...rawSamples];
  if (filter === "failed") {
    samples = samples.filter((s) => !s.success);
  } else if (filter === "slowest") {
    samples.sort((a, b) => b.durationMs - a.durationMs);
  } else {
    samples = samples.slice(-50).reverse();
  }
  const visible = samples.slice(0, 50);
  const failedCount = rawSamples.filter((s) => !s.success).length;

  return html`
    <section class="performance-engine-panel">
      <header>
        <div>
          <h2>${t("performance.load.samples")}</h2>
          ${snapshot.samplesTruncated ? html`<small>${t("perfLab.boundedExemplarReservoir")}</small>` : ""}
        </div>
        <div class="perf-filter-pills">
          <button type="button" class="perf-pill ${filter === "all" ? "is-active" : ""}" data-sample-filter="all">${t("perfLab.latest")} (${rawSamples.length})</button>
          <button type="button" class="perf-pill ${filter === "failed" ? "is-active" : ""}" data-sample-filter="failed">${t("perfLab.failed2")} (${failedCount})</button>
          <button type="button" class="perf-pill ${filter === "slowest" ? "is-active" : ""}" data-sample-filter="slowest">${t("perfLab.slowest")}</button>
        </div>
      </header>
      ${visible.length === 0
        ? html`<p class="perf-muted-note">${t("perfLab.noSamplesMatchThis")}</p>`
        : html`
            <div class="performance-engine-table-wrap">
              <table>
                <thead><tr>
                  <th>${t("performance.load.sample")}</th>
                  <th>${t("performance.load.workerVU")}</th>
                  <th>${t("performance.load.status")}</th>
                  <th>${t("performance.load.latency")}</th>
                  <th>TTFB / ${t("performance.load.wireQueue")}</th>
                  <th>${t("performance.load.error")}</th>
                  <th></th>
                </tr></thead>
                <tbody>
                  ${visible.map((sample, idx) => html`
                    <tr>
                      <td>#${sample.iteration} · ${sample.stepName || sample.stepId}</td>
                      <td>${sample.workerIndex === undefined ? "—" : sample.workerIndex} / ${sample.vu}</td>
                      <td>${sample.statusCode || (sample.success ? "OK" : "ERR")}</td>
                      <td>${formatMetric(sample.durationMs)} ms</td>
                      <td>${formatMetric(sample.timing?.ttfbMs ?? 0)} ms · ${sample.wireRequests} / ${formatMetric(sample.schedulingDelayMs ?? 0)} ms</td>
                      <td class="${sample.success ? "" : "is-error"}">${sample.errorCode || sample.error || "—"}</td>
                      <td><button type="button" class="button button-sm button-ghost" data-copy-sample-curl="${idx}" title="${t("perfLab.copySampleCurl")}">cURL</button></td>
                    </tr>
                  `)}
                </tbody>
              </table>
            </div>
          `}
    </section>
  `;
}

function baselineComparison(
  snapshot: PerformanceSnapshot,
  baseline: StoredBaseline | undefined,
): TrustedHTMLFragment {
  if (!baseline) return html``;
  const legacyBaselineCompatible = !baseline.executionFingerprint && (
    !snapshot.executionFingerprint || snapshot.executionFingerprint === snapshot.fingerprint
  );
  const executionCompatible = legacyBaselineCompatible || (
    Boolean(baseline.executionFingerprint) &&
    baseline.executionFingerprint === snapshot.executionFingerprint
  );
  if (baseline.fingerprint !== snapshot.fingerprint || !executionCompatible) {
    return html`<p class="performance-engine-baseline-warning">${t("performance.load.baselineMismatch")}</p>`;
  }
  const p95 = snapshot.metrics.requests.latency.all.p95Ms;
  const currentErrorRate = errorRate(snapshot.metrics.requests);
  const absoluteDelta = (current: number, previous: number, unit: string) => {
    const difference = current - previous;
    return `${difference >= 0 ? "+" : ""}${formatMetric(difference)} ${unit}`;
  };
  const percentagePointDelta = (current: number, previous: number) => {
    const difference = current - previous;
    return `${difference >= 0 ? "+" : ""}${(difference * 100).toFixed(2)} pp`;
  };
  const p95Diff = p95 - baseline.p95Ms;
  const rateDiff = snapshot.metrics.achievedRate - baseline.achievedRate;
  const errDiff = currentErrorRate - baseline.errorRate;
  return html`
    <section class="performance-engine-baseline">
      <div class="perf-baseline-head">
        <strong>${t("performance.load.baselineComparison")}</strong>
        <button type="button" class="button button-sm button-ghost" data-performance-action="clear-baseline">${t("perfLab.clearBaseline")}</button>
      </div>
      <div class="perf-baseline-deltas">
        <span class="perf-delta-pill ${p95Diff <= 0 ? "is-improved" : "is-regressed"}">${t("performance.load.p95Change")}: <strong>${absoluteDelta(p95, baseline.p95Ms, "ms")}</strong></span>
        <span class="perf-delta-pill ${rateDiff >= 0 ? "is-improved" : "is-regressed"}">${t("performance.load.achieved")}: <strong>${absoluteDelta(snapshot.metrics.achievedRate, baseline.achievedRate, "/s")}</strong></span>
        <span class="perf-delta-pill ${errDiff <= 0 ? "is-improved" : "is-regressed"}">${t("performance.load.errorChange")}: <strong>${percentagePointDelta(currentErrorRate, baseline.errorRate)}</strong></span>
      </div>
    </section>
  `;
}

function historyPanel(history: readonly StoredRun[]): TrustedHTMLFragment {
  return html`
    <section class="performance-engine-panel performance-engine-history">
      <header>
        <h2>${t("performance.load.history")}</h2>
        ${history.length > 0
          ? html`<button type="button" class="button button-sm button-ghost" data-performance-action="clear-history">${t("perfLab.clearHistory")}</button>`
          : ""}
      </header>
      ${history.length === 0
        ? html`<p>${t("performance.load.historyEmpty")}</p>`
        : html`<div class="performance-engine-table-wrap"><table>
            <thead><tr><th>Name</th><th>${t("performance.load.historyResult")}</th><th>P95</th><th>Error</th><th>Rate</th><th></th></tr></thead>
            <tbody>${history.map((run) => html`<tr>
              <td><strong>${run.name}</strong><small>${new Date(run.savedAt).toLocaleString()}</small></td>
              <td>${run.status.toUpperCase()}${(run.thresholdFailures ?? 0) > 0 ? ` · ${run.thresholdFailures} ${t("performance.load.thresholdFailures")}` : ""}</td>
              <td>${formatMetric(run.p95Ms)} ms</td>
              <td>${percentage(run.errorRate)}</td>
              <td>${formatMetric(run.achievedRate)} /s</td>
              <td>
                <div class="perf-history-actions">
                  <button type="button" class="button button-sm" data-performance-history-baseline="${run.runId}" ${run.status !== "completed" ? "disabled" : ""}>${t("performance.load.useAsBaseline")}</button>
                  <button type="button" class="button button-sm button-ghost" data-delete-history-run="${run.runId}" aria-label="${t("perfLab.deleteRun")}" title="${t("perfLab.deleteRun")}">✕</button>
                </div>
              </td>
            </tr>`)}</tbody>
          </table></div>`}
    </section>
  `;
}

function results(
  state: PerformanceLoadState,
  running: boolean,
  busy: boolean,
): TrustedHTMLFragment {
  const snapshot = state.snapshot;
  const reportAvailable = Boolean(state.report);
  if (!snapshot) {
    return html`
      <section class="performance-engine-results">
        ${emptyToolResult("history", t("performance.load.ready"), t("performance.load.readyDescription"))}
        ${historyPanel(state.history)}
      </section>
    `;
  }
  const plannedMs = plannedTotalDurationMs(state.plan);
  const progressPct = running && plannedMs > 0
    ? Math.min(99, Math.max(2, Math.round((snapshot.elapsedMs / plannedMs) * 100)))
    : snapshot.status === "completed" ? 100 : 0;
  const explicitP95Target = state.plan.thresholds?.find((item) => item.metric === "latency_p95_ms" && isGlobalThreshold(item))?.value;
  const p95Target = thresholdValue(state.plan, "latency_p95_ms", 500);
  const lens = state.resultLens;
  const showOverview = lens === "all" || lens === "overview";
  const showNetwork = lens === "all" || lens === "network";
  const showSla = lens === "all" || lens === "sla";
  const showSamples = lens === "all" || lens === "samples";

  return html`
    <section class="performance-engine-results" aria-live="polite">
      <header class="performance-engine-result-header">
        <div>
          <span class="tool-eyebrow">${snapshot.status.toUpperCase()}</span>
          <h2>${running ? t("performance.load.running") : snapshot.name || t("performance.load.title")}</h2>
          <p>${t("performance.load.stage", {
            index: (snapshot.stage?.index ?? 0) + 1,
            name: stageLabel(snapshot),
          })} · ${(snapshot.elapsedMs / 1000).toFixed(1)}s${plannedMs > 0 ? ` / ${(plannedMs / 1000).toFixed(0)}s` : ""}</p>
        </div>
        <div class="performance-report-actions">
          <button type="button" class="button button-sm" data-performance-action="baseline" ${busy || snapshot.status !== "completed" ? "disabled" : ""}>${t("performance.load.saveBaseline")}</button>
          <button type="button" class="button button-sm" data-performance-action="copy-markdown" ${busy || !reportAvailable ? "disabled" : ""}>${t("perfLab.copyMd")}</button>
          <button type="button" class="button button-sm" data-performance-action="copy-cli" ${busy ? "disabled" : ""}>${t("perfLab.copyCli")}</button>
          <button type="button" class="button button-sm" data-performance-action="export-json" ${busy || !reportAvailable ? "disabled" : ""}>${t("performance.load.exportJSON")}</button>
          <button type="button" class="button button-sm" data-performance-action="export-html" ${busy || !reportAvailable ? "disabled" : ""}>${t("performance.load.exportHTML")}</button>
          <button type="button" class="button button-sm" data-performance-action="export-csv" ${busy || !reportAvailable ? "disabled" : ""}>CSV</button>
          <button type="button" class="button button-sm" data-performance-action="export-k6" ${busy ? "disabled" : ""}>k6 .js</button>
        </div>
      </header>
      ${running
        ? html`<div class="perf-live-progress" role="progressbar" aria-valuenow="${progressPct}" aria-valuemin="0" aria-valuemax="100"><i style="width:${progressPct}%"></i></div>`
        : ""}
      ${executiveVerdictBanner(snapshot)}
      <nav class="perf-lens-bar" aria-label="Result view lens">
        <button type="button" class="perf-pill ${lens === "all" ? "is-active" : ""}" data-result-lens="all">${t("perfLab.lensAll")}</button>
        <button type="button" class="perf-pill ${lens === "overview" ? "is-active" : ""}" data-result-lens="overview">${t("perfLab.lensOverview")}</button>
        <button type="button" class="perf-pill ${lens === "network" ? "is-active" : ""}" data-result-lens="network">${t("perfLab.lensNetwork")}</button>
        <button type="button" class="perf-pill ${lens === "sla" ? "is-active" : ""}" data-result-lens="sla">${t("perfLab.lensSla")}</button>
        <button type="button" class="perf-pill ${lens === "samples" ? "is-active" : ""}" data-result-lens="samples">${t("perfLab.lensSamples")}</button>
      </nav>
      ${snapshot.detailsTruncated ? html`<div class="performance-engine-safety">${icon("warning", 16)}<span>${t("performance.load.detailsTruncated", { details: snapshot.truncatedDetails?.join(", ") || "optional details" })}</span></div>` : ""}
      ${showOverview ? summaryCards(snapshot, p95Target) : ""}
      ${showOverview ? diagnosticsBanner(snapshot) : ""}
      ${showOverview || showSla ? baselineComparison(snapshot, state.baseline) : ""}
      ${showOverview ? dualTimelineCharts(snapshot, explicitP95Target) : ""}
      <div class="performance-engine-result-grid">
        ${showOverview ? histogramPanel(snapshot) : ""}
        ${showOverview ? statusAndErrorPanels(snapshot) : ""}
        ${showNetwork ? stepBreakdownTable(snapshot) : ""}
        ${showNetwork ? timingTable(snapshot) : ""}
        ${showSla ? thresholdTable(snapshot) : ""}
        ${showNetwork ? stageBreakdownTable(snapshot) : ""}
        ${showNetwork ? lifecycleTable(snapshot) : ""}
        ${showSamples ? sampleTable(snapshot, state.sampleFilter) : ""}
        ${showSamples ? generatorPanel(snapshot) : ""}
        ${showSla ? historyPanel(state.history) : ""}
      </div>
    </section>
  `;
}

/* ---------- Config Sub-Tabs ---------- */

function scenarioTabMarkup(state: PerformanceLoadState, busy: boolean): TrustedHTMLFragment {
  const phase = state.stepPhase;
  const setupCount = state.plan.setup?.length ?? 0;
  const scenarioCount = state.plan.scenario.steps.length;
  const teardownCount = state.plan.teardown?.length ?? 0;
  const steps = getPhaseSteps(state.plan, phase);
  const activeIdx = Math.min(state.selectedStepIndex, Math.max(0, steps.length - 1));
  const step = steps[activeIdx];
  const canRemoveStep = phase === "scenario" ? steps.length > 1 : steps.length > 0;

  const phaseSwitcher = html`
    <div class="perf-lifecycle-bar">
      <div class="perf-filter-pills" role="tablist" aria-label="Lifecycle phase">
        <button type="button" class="perf-pill ${phase === "setup" ? "is-active" : ""}" data-step-phase="setup" ${busy ? "disabled" : ""}>${t("perfLab.phaseSetup")} (${setupCount})</button>
        <button type="button" class="perf-pill ${phase === "scenario" ? "is-active" : ""}" data-step-phase="scenario" ${busy ? "disabled" : ""}>${t("perfLab.phaseScenario")} (${scenarioCount})</button>
        <button type="button" class="perf-pill ${phase === "teardown" ? "is-active" : ""}" data-step-phase="teardown" ${busy ? "disabled" : ""}>${t("perfLab.phaseTeardown")} (${teardownCount})</button>
      </div>
      <button type="button" class="button button-sm ${state.curlImportOpen ? "button-primary" : ""}" data-performance-action="toggle-curl" ${busy ? "disabled" : ""}>${t("perfLab.importCurl")}</button>
    </div>
    ${phase === "setup"
      ? html`<p class="perf-phase-hint">${t("perfLab.phaseSetupHint")}</p>`
      : phase === "teardown"
        ? html`<p class="perf-phase-hint">${t("perfLab.phaseTeardownHint")}</p>`
        : ""}
    ${state.curlImportOpen
      ? html`
          <div class="perf-curl-drawer">
            <textarea
              data-perf-curl-input
              rows="3"
              spellcheck="false"
              aria-label="${t("perfLab.importCurl")}"
              placeholder="${t("perfLab.curlPlaceholder")}"
              ${busy ? "disabled" : ""}
            >${state.curlImportText}</textarea>
            <div class="perf-curl-actions">
              <button type="button" class="button button-sm button-primary" data-performance-action="apply-curl" ${busy ? "disabled" : ""}>${t("perfLab.applyCurl")}</button>
              <button type="button" class="button button-sm button-ghost" data-performance-action="toggle-curl">${t("perfLab.clear")}</button>
            </div>
          </div>
        `
      : ""}
  `;

  if (!step) {
    return html`
      ${phaseSwitcher}
      <div class="perf-empty-phase">
        <p class="perf-muted-note">${t("perfLab.noLifecycleSteps")}</p>
        <button type="button" class="button button-sm" data-performance-action="add-step" ${busy ? "disabled" : ""}>+ ${t("perfLab.addStep")}</button>
      </div>
    `;
  }

  const methods = HTTP_METHODS.includes(step.request.method as (typeof HTTP_METHODS)[number])
    ? HTTP_METHODS
    : [step.request.method, ...HTTP_METHODS];
  const upperMethod = step.request.method.trim().toUpperCase();
  const allowBody = methodAllowsBody(step.request.method) && (
    !["GET", "HEAD", "OPTIONS"].includes(upperMethod) || Boolean(step.request.body?.trim())
  );

  return html`
    ${phaseSwitcher}
    <div class="perf-steps-bar">
      <div class="perf-step-pills" role="tablist">
        ${steps.map((s, idx) => html`
          <button
            type="button"
            class="perf-step-pill ${idx === activeIdx ? "is-active" : ""}"
            data-perf-select-step="${idx}"
            ${busy ? "disabled" : ""}
          >
            <span class="perf-method-tag">${s.request.method}</span>
            <span>${idx + 1}. ${s.name || s.id}</span>
          </button>
        `)}
      </div>
      <div class="perf-step-controls">
        <button type="button" class="button button-sm" data-performance-action="add-step" ${busy ? "disabled" : ""}>+ ${t("perfLab.addStep")}</button>
        <button type="button" class="button button-sm" data-performance-action="duplicate-step" ${busy ? "disabled" : ""}>${t("perfLab.clone")}</button>
        ${steps.length > 1
          ? html`
              <button type="button" class="button button-sm" data-performance-action="move-step-up" aria-label="${t("perfLab.moveUp")}" ${busy || activeIdx === 0 ? "disabled" : ""}>↑</button>
              <button type="button" class="button button-sm" data-performance-action="move-step-down" aria-label="${t("perfLab.moveDown")}" ${busy || activeIdx === steps.length - 1 ? "disabled" : ""}>↓</button>
            `
          : ""}
        ${canRemoveStep
          ? html`<button type="button" class="button button-sm" data-performance-action="remove-step" aria-label="Remove step" ${busy ? "disabled" : ""}>✕</button>`
          : ""}
      </div>
    </div>

    <div class="perf-step-editor" data-step-editor="${activeIdx}">
      <div class="perf-form-grid">
        <label>
          <span>${t("perfLab.stepName")}</span>
          <input data-step-field="name" value="${step.name ?? ""}" placeholder="Login / Fetch Order" ${busy ? "disabled" : ""} />
        </label>
        <label>
          <span>${t("perfLab.stepId")}</span>
          <input data-step-field="id" value="${step.id}" placeholder="step-1" ${busy ? "disabled" : ""} />
        </label>
        <label>
          <span>${t("perfLab.thinkTimeMs")}</span>
          <input data-step-field="thinkTimeMs" type="number" min="0" max="60000" value="${step.thinkTimeMs ?? 0}" ${busy ? "disabled" : ""} />
        </label>
        <label>
          <span>${t("perfLab.timeoutMs")}</span>
          <input data-step-field="timeoutMs" type="number" min="100" max="300000" value="${step.request.timeoutMs ?? 30_000}" ${busy ? "disabled" : ""} />
        </label>
      </div>

      <div class="perf-url-row">
        <select data-step-field="method" aria-label="Method" ${busy ? "disabled" : ""}>
          ${methods.map((method) => html`<option value="${method}" ${step.request.method === method ? "selected" : ""}>${method}</option>`)}
        </select>
        <input data-step-field="url" type="url" aria-label="${t("perfLab.requestUrl")}" value="${step.request.url}" placeholder="http://localhost:8080/api/orders/{{orderId}}" required ${busy ? "disabled" : ""} />
      </div>

      <div class="perf-split-areas">
        <label>
          <span>${t("perfLab.headersKeyValuePer")}</span>
          <textarea data-step-field="headers" rows="3" spellcheck="false" placeholder="Authorization: Bearer {{token}}&#10;Content-Type: application/json" ${busy ? "disabled" : ""}>${formatHeadersText(step.request.headers)}</textarea>
        </label>
        ${allowBody
          ? html`
              <label>
                <span>${t("perfLab.requestBodySupports")}</span>
                <textarea data-step-field="body" rows="3" spellcheck="false" placeholder='{"userId": "{{userId}}"}' ${busy ? "disabled" : ""}>${step.request.body ?? ""}</textarea>
              </label>
            `
          : ""}
      </div>

      <div class="perf-step-meta-row">
        <label class="perf-checkbox-inline">
          <input type="checkbox" data-step-field="insecureSkipVerify" ${step.request.insecureSkipVerify ? "checked" : ""} ${busy ? "disabled" : ""} />
          <span>${t("perfLab.skipTlsCertificateVerification")}</span>
        </label>
        <label class="perf-tags-inline">
          <span>${t("perfLab.stepTags")}</span>
          <input data-step-field="tags" value="${formatVariablesText(step.tags).replaceAll("\n", ", ")}" placeholder="endpoint=orders, op=read" ${busy ? "disabled" : ""} />
        </label>
      </div>

      <div class="perf-subcard">
        <header>
          <div>
            <strong>${t("perfLab.responseExtractorsRequestChaining")}</strong>
            <small>${t("perfLab.captureTokenIdFrom")}</small>
          </div>
          <button type="button" class="button button-sm" data-performance-action="add-extractor" ${busy ? "disabled" : ""}>+ ${t("perfLab.extractor")}</button>
        </header>
        ${(step.extractors ?? []).length === 0
          ? html`<p class="perf-muted-note">${t("perfLab.noExtractorsConfiguredAdd")}</p>`
          : html`
              <div class="perf-rows-stack">
                ${(step.extractors ?? []).map((ex, exIdx) => html`
                  <div class="perf-rule-card" data-extractor-row="${exIdx}">
                    <div class="perf-rule-top">
                      <input data-extractor-field="name" value="${ex.name}" placeholder="${t("perfLab.variableNameEG")}" aria-label="Variable name" ${busy ? "disabled" : ""} />
                      <select data-extractor-field="source" aria-label="Source" ${busy ? "disabled" : ""}>
                        <option value="json_path" ${ex.source === "json_path" ? "selected" : ""}>JSON Path</option>
                        <option value="header" ${ex.source === "header" ? "selected" : ""}>Header</option>
                        <option value="cookie" ${ex.source === "cookie" ? "selected" : ""}>Cookie</option>
                        <option value="regex" ${ex.source === "regex" ? "selected" : ""}>Regex</option>
                      </select>
                      <button type="button" class="button button-sm button-ghost" data-remove-extractor="${exIdx}" aria-label="Remove extractor" ${busy ? "disabled" : ""}>✕</button>
                    </div>
                    <div class="perf-rule-bottom is-single">
                      <input data-extractor-field="${ex.source === "regex" ? "pattern" : "path"}" aria-label="${ex.source === "regex" ? "Extractor pattern" : "Extractor path"}" value="${ex.source === "regex" ? (ex.pattern ?? "") : (ex.path ?? "")}" placeholder="${ex.source === "json_path" ? "$.access_token" : ex.source === "header" ? "X-Request-Id" : ex.source === "cookie" ? "JSESSIONID" : "id=([0-9]+)"}" ${busy ? "disabled" : ""} />
                    </div>
                  </div>
                `)}
              </div>
            `}
      </div>

      <div class="perf-subcard">
        <header>
          <div>
            <strong>${t("perfLab.stepAssertions")}</strong>
            <small>${t("perfLab.failedAssertionsCountToward")}</small>
          </div>
          <button type="button" class="button button-sm" data-performance-action="add-assertion" ${busy ? "disabled" : ""}>+ ${t("perfLab.assertion")}</button>
        </header>
        ${(step.assertions ?? []).length === 0
          ? html`<p class="perf-muted-note">${t("perfLab.noAssertionsHttpTransport")}</p>`
          : html`
              <div class="perf-rows-stack">
                ${(step.assertions ?? []).map((check, aIdx) => html`
                  <div class="perf-rule-card" data-assertion-row="${aIdx}">
                    <div class="perf-rule-top">
                      <select data-assertion-field="target" aria-label="Assertion target" ${busy ? "disabled" : ""}>
                        <option value="status" ${check.target === "status" ? "selected" : ""}>Status</option>
                        <option value="duration_ms" ${check.target === "duration_ms" ? "selected" : ""}>Duration (ms)</option>
                        <option value="json_path" ${check.target === "json_path" ? "selected" : ""}>JSON Path</option>
                        <option value="body" ${check.target === "body" ? "selected" : ""}>Body</option>
                        <option value="header" ${check.target === "header" ? "selected" : ""}>Header</option>
                      </select>
                      <select data-assertion-field="operator" aria-label="Assertion operator" ${busy ? "disabled" : ""}>
                        <option value="less_than" ${check.operator === "less_than" ? "selected" : ""}>&lt;</option>
                        <option value="equals" ${check.operator === "equals" ? "selected" : ""}>==</option>
                        <option value="not_equals" ${check.operator === "not_equals" ? "selected" : ""}>!=</option>
                        <option value="contains" ${check.operator === "contains" ? "selected" : ""}>contains</option>
                        <option value="exists" ${check.operator === "exists" ? "selected" : ""}>exists</option>
                      </select>
                      <button type="button" class="button button-sm button-ghost" data-remove-assertion="${aIdx}" aria-label="Remove assertion" ${busy ? "disabled" : ""}>✕</button>
                    </div>
                    ${check.target === "json_path" || check.target === "header" || check.operator !== "exists"
                      ? html`
                          <div class="perf-rule-bottom ${(check.target === "json_path" || check.target === "header") && check.operator !== "exists" ? "is-two" : "is-single"}">
                            ${check.target === "json_path" || check.target === "header"
                              ? html`<input data-assertion-field="path" aria-label="Assertion path" value="${check.path ?? ""}" placeholder="${check.target === "json_path" ? "$.status" : "Content-Type"}" ${busy ? "disabled" : ""} />`
                              : ""}
                            ${check.operator !== "exists"
                              ? html`<input data-assertion-field="expected" aria-label="Expected value" value="${check.expected === undefined ? "" : String(check.expected)}" placeholder="${t("perfLab.expectedValueEG")}" ${busy ? "disabled" : ""} />`
                              : ""}
                          </div>
                        `
                      : ""}
                  </div>
                `)}
              </div>
            `}
      </div>
    </div>
  `;
}

function workloadTabMarkup(state: PerformanceLoadState, busy: boolean): TrustedHTMLFragment {
  const stages = state.plan.workload.stages;
  return html`
    <div class="perf-presets-grid" role="group" aria-label="${t("perfLab.loadProfilePresets")}">
      ${LOAD_PROFILE_PRESETS.map((preset) => html`
        <button
          type="button"
          class="perf-preset-card ${state.activeProfile === preset.id ? "is-active" : ""}"
          data-load-profile="${preset.id}"
          ${busy ? "disabled" : ""}
        >
          <strong>${isTR() ? preset.labelTr : preset.labelEn}</strong>
          <small>${isTR() ? preset.summaryTr : preset.summaryEn}</small>
        </button>
      `)}
    </div>

    ${workloadShapePreview(stages)}

    <div class="perf-subcard">
      <header>
        <div>
          <strong>${t("perfLab.workloadStages")}</strong>
          <small>${t("perfLab.chainRampUpSteady")}</small>
        </div>
        <button type="button" class="button button-sm" data-performance-action="add-stage" ${busy ? "disabled" : ""}>+ ${t("perfLab.addStage")}</button>
      </header>
      <div class="perf-stages-list">
        ${stages.map((stage, idx) => {
          const isRampVU = stage.model === "ramping-vus";
          const isConstVU = stage.model === "constant-vus";
          const isConstRate = stage.model === "constant-arrival-rate";
          const isRampRate = stage.model === "ramping-arrival-rate";
          return html`
            <div class="perf-stage-card" data-stage-row="${idx}">
              <div class="perf-stage-head">
                <span class="perf-stage-num">#${idx + 1}</span>
                <input data-stage-field="name" value="${stage.name ?? ""}" placeholder="stage-${idx + 1}" ${busy ? "disabled" : ""} />
                <select data-stage-field="model" ${busy ? "disabled" : ""}>
                  <option value="constant-vus" ${isConstVU ? "selected" : ""}>${t("performance.load.constantVUs")}</option>
                  <option value="ramping-vus" ${isRampVU ? "selected" : ""}>${t("performance.load.rampingVUs")}</option>
                  <option value="constant-arrival-rate" ${isConstRate ? "selected" : ""}>${t("performance.load.constantRate")}</option>
                  <option value="ramping-arrival-rate" ${isRampRate ? "selected" : ""}>${t("performance.load.rampingRate")}</option>
                </select>
                ${stages.length > 1
                  ? html`<button type="button" class="button button-sm" data-remove-stage="${idx}" ${busy ? "disabled" : ""}>✕</button>`
                  : ""}
              </div>
              <div class="perf-stage-fields">
                ${isConstVU
                  ? html`<label><span>VUs</span><input data-stage-field="vus" type="number" min="1" max="1000" value="${stage.vus ?? 5}" ${busy ? "disabled" : ""} /></label>`
                  : ""}
                ${isRampVU
                  ? html`
                      <label><span>${t("perfLab.startVus")}</span><input data-stage-field="startVUs" type="number" min="0" max="1000" value="${stage.startVUs ?? 1}" ${busy ? "disabled" : ""} /></label>
                      <label><span>${t("perfLab.targetVus")}</span><input data-stage-field="targetVUs" type="number" min="0" max="1000" value="${stage.targetVUs ?? 10}" ${busy ? "disabled" : ""} /></label>
                    `
                  : ""}
                ${isConstRate
                  ? html`
                      <label><span>RPS</span><input data-stage-field="ratePerSecond" type="number" min="0.1" max="100000" step="0.5" value="${stage.ratePerSecond ?? 10}" ${busy ? "disabled" : ""} /></label>
                      <label><span>Max VUs</span><input data-stage-field="maxVUs" type="number" min="1" max="1000" value="${stage.maxVUs ?? 25}" ${busy ? "disabled" : ""} /></label>
                    `
                  : ""}
                ${isRampRate
                  ? html`
                      <label><span>${t("perfLab.startRps")}</span><input data-stage-field="startRatePerSecond" type="number" min="0" max="100000" step="0.5" value="${stage.startRatePerSecond ?? 1}" ${busy ? "disabled" : ""} /></label>
                      <label><span>${t("perfLab.targetRps")}</span><input data-stage-field="targetRatePerSecond" type="number" min="0" max="100000" step="0.5" value="${stage.targetRatePerSecond ?? 50}" ${busy ? "disabled" : ""} /></label>
                      <label><span>Max VUs</span><input data-stage-field="maxVUs" type="number" min="1" max="1000" value="${stage.maxVUs ?? 50}" ${busy ? "disabled" : ""} /></label>
                    `
                  : ""}
                <label>
                  <span>${t("perfLab.durationS")}</span>
                  <input data-stage-field="durationSec" type="number" min="0" max="86400" value="${stage.durationMs ? Math.round(stage.durationMs / 1000) : ""}" placeholder="30" ${busy ? "disabled" : ""} />
                </label>
                ${isConstVU || isConstRate
                  ? html`
                      <label>
                        <span>${t("perfLab.iterationsOpt")}</span>
                        <input data-stage-field="iterations" type="number" min="0" max="10000000" value="${stage.iterations ?? ""}" placeholder="—" ${busy ? "disabled" : ""} />
                      </label>
                    `
                  : ""}
              </div>
            </div>
          `;
        })}
      </div>
    </div>
  `;
}

function dataTabMarkup(state: PerformanceLoadState, busy: boolean): TrustedHTMLFragment {
  const feederRows = state.plan.dataFeeder?.rows.length ?? 0;
  const feederCols = state.plan.dataFeeder?.rows[0] ? Object.keys(state.plan.dataFeeder.rows[0]) : [];
  return html`
    <div class="perf-subcard">
      <header>
        <div>
          <strong>${t("perfLab.globalPlanVariables")}</strong>
          <small>${t("perfLab.keyValuePerLine")}</small>
        </div>
      </header>
      <textarea data-perf-variables rows="4" spellcheck="false" placeholder="baseUrl=http://localhost:8080&#10;tenant=staging" ${busy ? "disabled" : ""}>${state.variablesText}</textarea>
    </div>

    <div class="perf-subcard">
      <header>
        <div>
          <strong>${t("perfLab.csvJsonDataFeeder")}</strong>
          <small>${t("perfLab.injectOneRowPer")}</small>
        </div>
        <div class="perf-step-controls">
          <select data-perf-feeder-mode ${busy ? "disabled" : ""}>
            <option value="sequential" ${state.feederMode === "sequential" ? "selected" : ""}>${t("perfLab.sequential")}</option>
            <option value="random" ${state.feederMode === "random" ? "selected" : ""}>${t("perfLab.deterministicRandom")}</option>
          </select>
          <button type="button" class="button button-sm" data-performance-action="feeder-sample" ${busy ? "disabled" : ""}>${t("perfLab.sampleCsv")}</button>
          <button type="button" class="button button-sm" data-performance-action="clear-feeder" ${busy ? "disabled" : ""}>${t("perfLab.clear")}</button>
        </div>
      </header>
      <textarea data-perf-feeder rows="5" spellcheck="false" placeholder="userId,tier,region&#10;1001,pro,eu&#10;1002,free,us" ${busy ? "disabled" : ""}>${state.feederText}</textarea>
      <div class="perf-feeder-status">
        ${state.feederError
          ? html`<span class="is-error">${state.feederError}</span>`
          : feederRows > 0
            ? html`<span class="is-ok">${feederRows} ${t("perfLab.rowsActive")} · ${feederCols.map((c) => `{{${c}}}`).join(" ")}</span>`
            : html`<span class="perf-muted-note">${t("perfLab.pasteCsvWithHeader")}</span>`}
        <button type="button" class="button button-sm" data-performance-action="apply-feeder" ${busy ? "disabled" : ""}>${t("perfLab.applyFeeder")}</button>
      </div>
    </div>
  `;
}

function slaTransportTabMarkup(state: PerformanceLoadState, busy: boolean): TrustedHTMLFragment {
  const thresholds = state.plan.thresholds ?? [];
  const transport = state.plan.transport ?? {};
  const corr = state.plan.correlation ?? {};
  const steps = state.plan.scenario.steps;

  return html`
    <div class="perf-subcard">
      <header>
        <div>
          <strong>${t("perfLab.slaThresholdsPassFail")}</strong>
          <small>${t("perfLab.enforceLatencyErrorBudget")}</small>
        </div>
        <button type="button" class="button button-sm" data-performance-action="add-threshold" ${busy ? "disabled" : ""}>+ ${t("perfLab.threshold")}</button>
      </header>
      <div class="perf-rows-stack">
        ${thresholds.map((th, idx) => html`
          <div class="perf-rule-card" data-threshold-row="${idx}">
            <div class="perf-rule-top">
              <input data-threshold-field="name" value="${th.name ?? ""}" placeholder="P95 SLA" aria-label="Threshold name" ${busy ? "disabled" : ""} />
              <select data-threshold-field="metric" aria-label="Threshold metric" ${busy ? "disabled" : ""}>
                ${THRESHOLD_METRICS.map((m) => html`<option value="${m}" ${th.metric === m ? "selected" : ""}>${thresholdLabel(m)}</option>`)}
              </select>
              <button type="button" class="button button-sm button-ghost" data-remove-threshold="${idx}" aria-label="Remove threshold" ${busy ? "disabled" : ""}>✕</button>
            </div>
            <div class="perf-rule-bottom is-three">
              <select data-threshold-field="operator" aria-label="Threshold operator" ${busy ? "disabled" : ""}>
                <option value="lte" ${th.operator === "lte" ? "selected" : ""}>&lt;=</option>
                <option value="lt" ${th.operator === "lt" ? "selected" : ""}>&lt;</option>
                <option value="gte" ${th.operator === "gte" ? "selected" : ""}>&gt;=</option>
                <option value="gt" ${th.operator === "gt" ? "selected" : ""}>&gt;</option>
                <option value="eq" ${th.operator === "eq" ? "selected" : ""}>==</option>
              </select>
              <input data-threshold-field="value" type="number" step="any" value="${th.value}" aria-label="Threshold value" ${busy ? "disabled" : ""} />
              <select data-threshold-field="stepId" aria-label="Threshold scope" ${busy ? "disabled" : ""}>
                <option value="" ${!th.scope?.stepId ? "selected" : ""}>${t("perfLab.allSteps")}</option>
                ${steps.map((s) => html`<option value="${s.id}" ${th.scope?.stepId === s.id ? "selected" : ""}>${s.id}</option>`)}
              </select>
            </div>
          </div>
        `)}
      </div>
    </div>

    <div class="perf-subcard">
      <header>
        <div>
          <strong>${t("perfLab.httpTransportCorrelation")}</strong>
          <small>${t("perfLab.controlKeepAliveReuse")}</small>
        </div>
      </header>
      <div class="perf-form-grid">
        <label>
          <span>${t("performance.load.connection")}</span>
          <select data-transport-field="connectionMode" ${busy ? "disabled" : ""}>
            <option value="warm" ${transport.connectionMode !== "cold" ? "selected" : ""}>${t("performance.load.warm")}</option>
            <option value="cold" ${transport.connectionMode === "cold" ? "selected" : ""}>${t("performance.load.cold")}</option>
          </select>
        </label>
        <label>
          <span>${t("perfLab.defaultTimeoutMs")}</span>
          <input data-transport-field="defaultTimeoutMs" type="number" min="100" max="300000" value="${transport.defaultTimeoutMs ?? 30_000}" ${busy ? "disabled" : ""} />
        </label>
        <label>
          <span>${t("perfLab.deterministicSeed")}</span>
          <input data-plan-field="seed" type="number" value="${state.plan.seed ?? 1}" ${busy ? "disabled" : ""} />
        </label>
      </div>
      <div class="perf-toggles-grid">
        <label class="perf-checkbox-inline">
          <input type="checkbox" data-transport-field="cookieJarPerVu" ${transport.cookieJarPerVu !== false ? "checked" : ""} ${busy ? "disabled" : ""} />
          <span>${t("perfLab.isolatedCookieJarPer")}</span>
        </label>
        <label class="perf-checkbox-inline">
          <input type="checkbox" data-transport-field="followRedirects" ${transport.followRedirects !== false ? "checked" : ""} ${busy ? "disabled" : ""} />
          <span>${t("perfLab.followRedirects")}</span>
        </label>
        <label class="perf-checkbox-inline">
          <input type="checkbox" data-transport-field="disableCompression" ${transport.disableCompression ? "checked" : ""} ${busy ? "disabled" : ""} />
          <span>${t("perfLab.disableCompression")}</span>
        </label>
        <label class="perf-checkbox-inline">
          <input type="checkbox" data-transport-field="forceHttp1" ${transport.forceHttp1 ? "checked" : ""} ${busy ? "disabled" : ""} />
          <span>${t("perfLab.forceHttp11")}</span>
        </label>
        <label class="perf-checkbox-inline">
          <input type="checkbox" data-correlation-field="enabled" ${corr.enabled ? "checked" : ""} ${busy ? "disabled" : ""} />
          <span>${t("perfLab.injectCorrelationHeadersRun")}</span>
        </label>
      </div>
    </div>
  `;
}

function planForm(state: PerformanceLoadState): TrustedHTMLFragment {
  const running = Boolean(
    state.runId && (!state.snapshot || !isTerminalPerformanceStatus(state.snapshot.status)),
  );
  const busy = state.starting || state.finishing || running;
  const collections = selectOrderedCollections(collectionLibraryStore.getState());
  const stepCount = state.plan.scenario.steps.length;
  const hookCount = (state.plan.setup?.length ?? 0) + (state.plan.teardown?.length ?? 0);
  const stageCount = state.plan.workload.stages.length;
  const feederCount = state.plan.dataFeeder?.rows.length ?? 0;
  const thresholdCount = state.plan.thresholds?.length ?? 0;
  const safety = planSafetyProfile(state.plan);
  const hasUrl = Boolean(firstStep(state.plan).request.url.trim());

  return html`
    <section class="performance-engine-config">
      <header>
        <div>
          <h2>${t("performance.load.planTitle")}</h2>
          <p>${t("perfLab.buildMultiStepChained")}</p>
        </div>
        <div class="perf-import-actions">
          <button type="button" class="button button-sm" data-performance-action="from-request" ${busy ? "disabled" : ""}>${icon("request", 14)} ${t("performance.load.useRequest")}</button>
          <select class="perf-collection-select" data-perf-blueprint-select aria-label="${t("perfLab.blueprint")}" ${busy ? "disabled" : ""}>
            <option value="">${t("perfLab.blueprint")}</option>
            ${BACKEND_SCENARIO_TEMPLATES.map((tpl) => html`<option value="${tpl.id}">${isTR() ? tpl.labelTr : tpl.labelEn}</option>`)}
          </select>
          ${collections.length > 0
            ? html`
                <select class="perf-collection-select" data-perf-collection-select aria-label="${t("perfLab.importCollection")}" ${busy ? "disabled" : ""}>
                  <option value="">${t("perfLab.importCollection2")}</option>
                  ${collections.map((c) => html`<option value="${c.id}">${c.name}</option>`)}
                </select>
              `
            : ""}
          <button type="button" class="button button-sm" data-performance-action="import-plan-file" ${busy ? "disabled" : ""}>${t("perfLab.importJson")}</button>
          <button type="button" class="button button-sm" data-performance-action="save-plan" ${busy ? "disabled" : ""}>${t("perfLab.savePlan")}</button>
          <button type="button" class="button button-sm button-ghost" data-performance-action="reset-plan" ${busy ? "disabled" : ""}>${t("perfLab.resetPlan")}</button>
          <input type="file" accept=".json,application/json" data-perf-file-input hidden />
        </div>
      </header>

      ${state.savedPlans.length > 0
        ? html`
            <div class="perf-saved-plans" aria-label="${t("perfLab.savedPlans")}">
              <span class="perf-saved-label">${t("perfLab.savedPlans")}:</span>
              <div class="perf-saved-chips">
                ${state.savedPlans.map((entry) => html`
                  <span class="perf-saved-chip">
                    <button type="button" data-load-saved-plan="${entry.id}" ${busy ? "disabled" : ""}>${entry.name}</button>
                    <button type="button" class="perf-chip-del" data-delete-saved-plan="${entry.id}" aria-label="Delete ${entry.name}" ${busy ? "disabled" : ""}>×</button>
                  </span>
                `)}
              </div>
            </div>
          `
        : ""}

      <div class="perf-plan-name-row">
        <label>
          <span>${t("performance.load.name")}</span>
          <input data-plan-field="name" value="${state.plan.name ?? ""}" placeholder="Orders API load test" ${busy ? "disabled" : ""} />
        </label>
      </div>

      <nav class="perf-config-tabs" role="tablist">
        <button type="button" class="${state.configTab === "scenario" ? "is-active" : ""}" data-perf-tab="scenario">${t("perfLab.scenario")} <em>${stepCount}${hookCount > 0 ? `+${hookCount}` : ""}</em></button>
        <button type="button" class="${state.configTab === "workload" ? "is-active" : ""}" data-perf-tab="workload">${t("perfLab.workload")} <em>${stageCount}</em></button>
        <button type="button" class="${state.configTab === "data" ? "is-active" : ""}" data-perf-tab="data">${t("perfLab.dataVars")} ${feederCount > 0 ? html`<em>${feederCount}</em>` : ""}</button>
        <button type="button" class="${state.configTab === "sla" ? "is-active" : ""}" data-perf-tab="sla">${t("perfLab.slaTransport")} <em>${thresholdCount}</em></button>
      </nav>

      <div class="perf-config-body">
        ${state.configTab === "scenario" ? scenarioTabMarkup(state, busy) : ""}
        ${state.configTab === "workload" ? workloadTabMarkup(state, busy) : ""}
        ${state.configTab === "data" ? dataTabMarkup(state, busy) : ""}
        ${state.configTab === "sla" ? slaTransportTabMarkup(state, busy) : ""}
      </div>

      <details class="performance-engine-advanced" ${state.advancedOpen ? "open" : ""}>
        <summary>${t("performance.load.advanced")}</summary>
        <textarea data-performance-plan spellcheck="false" ${busy ? "disabled" : ""}>${state.planText}</textarea>
        <div>
          <button type="button" class="button button-sm" data-performance-action="apply-plan" ${busy ? "disabled" : ""}>${t("performance.load.applyPlan")}</button>
          <button type="button" class="button button-sm" data-performance-action="format-plan" ${busy ? "disabled" : ""}>${t("performance.load.formatPlan")}</button>
          <button type="button" class="button button-sm" data-performance-action="export-k6" ${busy ? "disabled" : ""}>${t("perfLab.exportK6Script")}</button>
        </div>
      </details>

      <div class="perf-preflight-strip">
        <span class="perf-preflight-status ${hasUrl ? "is-ready" : "is-warn"}">${hasUrl ? t("perfLab.preflightReady") : t("perfLab.preflightCheckUrl")}</span>
        <span>${stepCount} ${t("perfLab.steps")} · ${stageCount} ${t("perfLab.stageS")} · ~${safety.totalSeconds}s · ${t("perfLab.peak")} ${safety.peakLoad} · ${thresholdCount} SLA</span>
      </div>

      <div class="performance-engine-safety">${icon("warning", 16)}<span>${t("performance.load.safety")}</span></div>
      <footer class="perf-footer-actions">
        ${running
          ? html`<button type="button" class="button button-danger" data-performance-action="stop" ${state.stopping ? "disabled" : ""}>${state.stopping ? t("performance.load.stopping") : t("performance.load.stop")}</button>`
          : html`
              <button type="button" class="button button-secondary" data-performance-action="dry-run" title="${t("perfLab.dryRunHint")}" ${busy ? "disabled" : ""}>${t("perfLab.dryRun")}</button>
              <button type="button" class="button button-primary" data-performance-action="start" ${busy ? "disabled" : ""}>${busy ? t("performance.load.running") : t("performance.load.start")}</button>
            `}
      </footer>
    </section>
  `;
}

/* ---------- Redacted Executive HTML Report ---------- */

function reportHTML(report: PerformanceReport): string {
  const metrics = report.metrics;
  const req = metrics.requests;
  const lat = req.latency.all;
  const findings = diagnosePerformanceRun(report);
  const buckets = (report.buckets ?? []).slice(-120);

  let chartSVG = "";
  if (buckets.length > 0) {
    const W = 860;
    const H = 170;
    const maxLat = Math.max(1, ...buckets.map((b) => Math.max(b.requests.latency.all.p99Ms, b.requests.latency.all.p95Ms)));
    const xAt = (i: number) => (buckets.length === 1 ? W / 2 : 12 + (i / (buckets.length - 1)) * (W - 24));
    const yAt = (ms: number) => H - 14 - (ms / maxLat) * (H - 28);
    const p50 = buckets.map((b, i) => `${xAt(i).toFixed(1)},${yAt(b.requests.latency.all.p50Ms).toFixed(1)}`).join(" ");
    const p95 = buckets.map((b, i) => `${xAt(i).toFixed(1)},${yAt(b.requests.latency.all.p95Ms).toFixed(1)}`).join(" ");
    const p99 = buckets.map((b, i) => `${xAt(i).toFixed(1)},${yAt(b.requests.latency.all.p99Ms).toFixed(1)}`).join(" ");
    chartSVG = `<h2>Latency Timeline (P50 / P95 / P99 · max ${formatMetric(maxLat)} ms)</h2>
      <svg viewBox="0 0 ${W} ${H}" style="width:100%;height:180px;background:#f8fafc;border:1px solid #d7dce5;border-radius:10px">
        <polyline fill="none" stroke="#f59e0b" stroke-width="1.6" stroke-dasharray="4 3" points="${p99}"/>
        <polyline fill="none" stroke="#2563eb" stroke-width="2.2" points="${p95}"/>
        <polyline fill="none" stroke="#10b981" stroke-width="1.8" points="${p50}"/>
      </svg>`;
  }

  const thresholdRows = (report.thresholds ?? []).map((result) => `
    <tr><td>${escapeHTML(result.threshold.name || result.threshold.metric)}</td>
    <td>${escapeHTML(formatMetric(result.actual, 3))}</td>
    <td class="${result.passed && !result.error ? "pass" : "fail"}">${result.passed && !result.error ? "PASS" : "FAIL"}</td>
    <td>${escapeHTML(result.error || "—")}</td></tr>`).join("");

  const statusRows = Object.entries(metrics.byStatus ?? {})
    .sort((a, b) => a[0].localeCompare(b[0]))
    .map(([code, g]) => `<tr><td>HTTP ${escapeHTML(code)}</td><td>${g.requests}</td><td>${formatMetric(g.latency.all.p95Ms)} ms</td></tr>`)
    .join("");

  const stepRows = Object.entries(metrics.byStep ?? {})
    .map(([id, g]) => `<tr><td><code>${escapeHTML(id)}</code></td><td>${g.requests}</td><td>${formatMetric(g.latency.all.p50Ms)} ms</td><td>${formatMetric(g.latency.all.p95Ms)} ms</td><td>${percentage(errorRate(g))}</td></tr>`)
    .join("");

  const findingItems = findings
    .map((f) => `<li><strong>[${escapeHTML(f.severity.toUpperCase())}] ${escapeHTML(f.titleEn)}:</strong> ${escapeHTML(f.detailEn)}</li>`)
    .join("");

  return `<!doctype html><html lang="en"><head><meta charset="utf-8">
<meta name="viewport" content="width=device-width,initial-scale=1"><title>${escapeHTML(report.name || "Validex Performance Report")}</title>
<style>body{font:14px/1.5 system-ui,-apple-system,sans-serif;margin:36px;color:#172033;background:#fff}main{max-width:980px;margin:auto}code{font-family:ui-monospace,monospace;background:#f1f5f9;padding:1px 5px;border-radius:4px}.grid{display:grid;grid-template-columns:repeat(4,1fr);gap:12px;margin:18px 0}.card{padding:14px;border:1px solid #d7dce5;border-radius:10px;background:#f8fafc}.card strong{display:block;font-size:20px;margin-top:6px}table{width:100%;border-collapse:collapse;margin-top:14px}th,td{text-align:left;padding:9px;border-bottom:1px solid #e2e8f0}th{background:#f8fafc;font-size:12px;text-transform:uppercase;color:#475569}.pass{color:#087f5b;font-weight:600}.fail{color:#c92a2a;font-weight:600}h2{margin-top:28px;font-size:16px}@media(max-width:700px){.grid{grid-template-columns:repeat(2,1fr)}}</style></head><body><main>
<h1>${escapeHTML(report.name || "Validex Performance Report")}</h1>
<p>Run <code>${escapeHTML(report.runId)}</code> · <strong>${escapeHTML(report.status.toUpperCase())}</strong> · ${(report.durationMs / 1000).toFixed(2)}s</p>
<div class="grid">
  <div class="card">Throughput<strong>${formatMetric(metrics.requestRate)} req/s</strong></div>
  <div class="card">P50 / P95 / P99<strong>${formatMetric(lat.p50Ms)} / ${formatMetric(lat.p95Ms)} / ${formatMetric(lat.p99Ms)} ms</strong></div>
  <div class="card">Error rate<strong>${percentage(errorRate(req))}</strong></div>
  <div class="card">Achieved rate<strong>${formatMetric(metrics.achievedRate)} /s</strong></div>
  <div class="card">Logical requests<strong>${req.requests}</strong></div>
  <div class="card">Wire requests<strong>${req.wireRequests}</strong></div>
  <div class="card">Dropped iterations<strong>${metrics.droppedIterations}</strong></div>
  <div class="card">Max VUs / In-flight<strong>${metrics.maxActiveVUs} / ${metrics.maxInFlightRequests}</strong></div>
</div>
${chartSVG}
<h2>Automated Diagnostics</h2><ul>${findingItems}</ul>
<h2>Thresholds</h2><table><thead><tr><th>Threshold</th><th>Actual</th><th>Result</th><th>Error</th></tr></thead><tbody>${thresholdRows}</tbody></table>
${statusRows ? `<h2>HTTP Status Breakdown</h2><table><thead><tr><th>Status</th><th>Requests</th><th>P95</th></tr></thead><tbody>${statusRows}</tbody></table>` : ""}
${stepRows ? `<h2>Per-Step Breakdown</h2><table><thead><tr><th>Step</th><th>Requests</th><th>P50</th><th>P95</th><th>Error Rate</th></tr></thead><tbody>${stepRows}</tbody></table>` : ""}
<h2>Metadata</h2><p>Fingerprint: <code>${escapeHTML(report.fingerprint)}</code></p><p>Generated by Validex. Sensitive values are redacted by the backend report boundary.</p>
</main></body></html>`;
}

/* ---------- Mount ---------- */

export function mountPerformanceLab(
  root: HTMLElement,
  bootstrap?: Pick<BootstrapData, "environments">,
): Disposable {
  const lifecycle = new Lifecycle();
  let disposed = false;
  let pollTimer: number | undefined;
  let coldMount: Disposable | undefined;
  const savedDraft = readDraftPlan();
  const initialPlan = savedDraft ?? defaultPerformancePlan();
  const state: PerformanceLoadState = {
    mode: "load",
    configTab: "scenario",
    stepPhase: "scenario",
    selectedStepIndex: 0,
    sampleFilter: "all",
    resultLens: "all",
    curlImportOpen: false,
    curlImportText: "",
    plan: initialPlan,
    planText: JSON.stringify(initialPlan, null, 2),
    feederText: formatDataFeederCSV(initialPlan.dataFeeder),
    feederMode: initialPlan.dataFeeder?.mode ?? "sequential",
    variablesText: formatVariablesText(initialPlan.variables),
    advancedOpen: false,
    starting: false,
    finishing: false,
    stopping: false,
    notice: null,
    baseline: readBaseline(),
    history: readHistory(),
    savedPlans: readSavedPlans(),
  };
  let operationSequence = 0;

  const running = () => Boolean(
    state.runId && (!state.snapshot || !isTerminalPerformanceStatus(state.snapshot.status)),
  );

  const syncPlanText = (updateDom = true) => {
    state.planText = JSON.stringify(state.plan, null, 2);
    writeLocalStorage(draftPlanStorageKey, state.plan);
    if (updateDom) {
      const planEl = root.querySelector<HTMLTextAreaElement>("[data-performance-plan]");
      if (planEl && document.activeElement !== planEl) {
        planEl.value = state.planText;
      }
    }
  };

  const syncAuxTextsFromPlan = () => {
    state.feederText = formatDataFeederCSV(state.plan.dataFeeder);
    state.feederMode = state.plan.dataFeeder?.mode ?? "sequential";
    state.feederError = undefined;
    state.variablesText = formatVariablesText(state.plan.variables);
    state.selectedStepIndex = Math.min(state.selectedStepIndex, Math.max(0, state.plan.scenario.steps.length - 1));
    syncPlanText(false);
  };

  const render = () => {
    if (disposed) return;
    const busy = state.starting || state.finishing || running();
    coldMount?.dispose();
    coldMount = undefined;
    setHTML(root, html`
      <div class="performance-workspace">
        <nav class="tool-tabs performance-engine-tabs" aria-label="Performance modes">
          <button type="button" data-performance-mode="load" data-state="${state.mode === "load" ? "active" : "inactive"}" aria-pressed="${state.mode === "load"}" ${busy ? "disabled" : ""}>${t("performance.load.localTab")}</button>
          <button type="button" data-performance-mode="network" data-state="${state.mode === "network" ? "active" : "inactive"}" aria-pressed="${state.mode === "network"}" ${busy ? "disabled" : ""}>${t("performance.load.networkTab")}</button>
        </nav>
        ${state.mode === "network"
          ? html`<div data-cold-network-probe></div>`
          : html`<main class="performance-engine-lab" aria-busy="${busy}">
              ${toolPageHeader({ id: "performance-load-title", eyebrow: t("performance.load.eyebrow"), title: t("performance.load.title"), description: t("performance.load.description") })}
              ${noticeMarkup(state.notice)}
              <div class="performance-engine-layout">${planForm(state)}${results(state, running(), busy)}</div>
            </main>`}
      </div>
    `);
    if (state.mode === "network") {
      const target = root.querySelector<HTMLElement>("[data-cold-network-probe]");
      if (target) coldMount = mountColdNetworkProbe(target);
    }
  };

  const finishRun = async (snapshot: PerformanceSnapshot, runId: string, sequence: number) => {
    if (state.runId !== runId || operationSequence !== sequence) return;
    state.finishing = true;
    render();
    let result;
    try {
      result = await performanceService.report(runId);
    } catch (error) {
      if (!disposed && state.runId === runId && operationSequence === sequence) {
        state.notice = unexpectedPerformanceError(error, t("performance.load.snapshotFailed"));
        state.stopping = false;
        state.finishing = false;
        render();
      }
      return;
    }
    if (disposed || state.runId !== runId || operationSequence !== sequence) return;
    if (result.report) state.report = result.report;
    const completedRun = storedRun(result.report ?? snapshot);
    state.history = [
      completedRun,
      ...state.history.filter((run) => run.runId !== completedRun.runId),
    ].slice(0, 20);
    writeLocalStorage(historyStorageKey, state.history);
    if (result.error && !state.notice) {
      state.notice = userErrorText(result.error, t("performance.load.snapshotFailed"));
    } else {
      state.notice = {
        tone: terminalTone(snapshot),
        message: snapshot.status === "completed"
          ? failedThresholdCount(snapshot) > 0
            ? t("performance.load.completedThresholdFailure", { count: failedThresholdCount(snapshot) })
            : t("performance.load.completed")
          : snapshot.status === "canceled"
            ? t("performance.load.canceled")
            : t("performance.load.failed"),
        technical: snapshot.error,
      };
    }
    state.stopping = false;
    state.finishing = false;
    render();
  };

  const abandonPolling = async (
    runId: string,
    sequence: number,
    notice: ToolNotice,
    cleanupRequested: boolean,
  ) => {
    if (disposed || state.runId !== runId || operationSequence !== sequence) return;
    state.notice = notice;
    state.starting = false;
    state.finishing = false;
    if (cleanupRequested) {
      state.stopping = false;
      render();
      return;
    }
    state.stopping = true;
    render();
    try {
      const result = await performanceService.stop(runId);
      if (disposed || state.runId !== runId || operationSequence !== sequence) return;
      if (result.stopped && !result.error) {
        state.stopping = false;
        render();
        pollTimer = window.setTimeout(
          () => void poll(runId, sequence, 0, true),
          pollIntervalMS,
        );
        return;
      } else {
        state.notice = userErrorText(result.error, t("performance.load.stopFailed"));
      }
    } catch (error) {
      if (disposed || state.runId !== runId || operationSequence !== sequence) return;
      state.notice = unexpectedPerformanceError(error, t("performance.load.stopFailed"));
    }
    state.stopping = false;
    render();
  };

  const poll = async (
    runId: string,
    sequence: number,
    failures = 0,
    cleanupRequested = false,
  ) => {
    let result;
    try {
      result = await performanceService.snapshot(runId);
    } catch (error) {
      if (disposed || state.runId !== runId || operationSequence !== sequence) return;
      const notice = unexpectedPerformanceError(error, t("performance.load.snapshotFailed"));
      if (failures + 1 >= maximumPollFailures) {
        await abandonPolling(runId, sequence, notice, cleanupRequested);
        return;
      }
      state.notice = notice;
      render();
      const delay = Math.min(maximumPollBackoffMS, pollIntervalMS * 2 ** (failures + 1));
      pollTimer = window.setTimeout(() => void poll(runId, sequence, failures + 1, cleanupRequested), delay);
      return;
    }
    if (disposed || state.runId !== runId || operationSequence !== sequence) return;
    if (result.error || !result.snapshot) {
      const notice = userErrorText(result.error, t("performance.load.snapshotFailed"));
      if (failures + 1 >= maximumPollFailures) {
        await abandonPolling(runId, sequence, notice, cleanupRequested);
        return;
      }
      state.notice = notice;
      render();
      const delay = Math.min(maximumPollBackoffMS, pollIntervalMS * 2 ** (failures + 1));
      pollTimer = window.setTimeout(() => void poll(runId, sequence, failures + 1, cleanupRequested), delay);
      return;
    }
    state.snapshot = result.snapshot;
    state.starting = false;
    state.notice = null;
    render();
    if (isTerminalPerformanceStatus(result.snapshot.status)) {
      await finishRun(result.snapshot, runId, sequence);
      return;
    }
    pollTimer = window.setTimeout(() => void poll(runId, sequence, 0, cleanupRequested), pollIntervalMS);
  };

  const start = async (overridePlan?: PerformancePlan) => {
    if (state.starting || state.finishing || running()) return;
    const targetPlan = overridePlan ?? state.plan;
    if (!firstStep(targetPlan).request.url.trim()) {
      state.notice = { tone: "error", message: t("performance.load.invalidPlan") };
      render();
      return;
    }
    if (!overridePlan) {
      const safety = planSafetyProfile(targetPlan);
      if (
        (safety.peakLoad >= 50 || safety.totalSeconds >= 120 || safety.iterations >= 1_000) &&
        !window.confirm(t("performance.load.confirm", {
          rate: safety.peakLoad,
          seconds: safety.totalSeconds,
          iterations: safety.iterations,
        }))
      ) return;
    }
    const sequence = ++operationSequence;
    state.starting = true;
    state.finishing = false;
    state.notice = null;
    state.runId = undefined;
    state.snapshot = undefined;
    state.report = undefined;
    render();
    let result;
    try {
      result = await performanceService.start(targetPlan);
    } catch (error) {
      if (disposed || operationSequence !== sequence) return;
      state.starting = false;
      state.notice = unexpectedPerformanceError(error, t("performance.load.startFailed"));
      render();
      return;
    }
    if (disposed || operationSequence !== sequence) {
      if (result.runId) void performanceService.stop(result.runId).catch(() => undefined);
      return;
    }
    if (result.error || !result.runId) {
      state.starting = false;
      if (result.runId) void performanceService.stop(result.runId).catch(() => undefined);
      state.notice = userErrorText(result.error, t("performance.load.startFailed"));
      render();
      return;
    }
    state.runId = result.runId;
    state.snapshot = result.snapshot;
    const terminalSnapshot = result.snapshot && isTerminalPerformanceStatus(result.snapshot.status)
      ? result.snapshot
      : undefined;
    state.starting = !result.snapshot;
    state.finishing = Boolean(terminalSnapshot);
    render();
    if (terminalSnapshot) {
      void finishRun(terminalSnapshot, result.runId, sequence);
      return;
    }
    void poll(result.runId, sequence);
  };

  const stop = async () => {
    if (!state.runId || state.stopping) return;
    const runId = state.runId;
    const sequence = operationSequence;
    state.stopping = true;
    render();
    let result;
    try {
      result = await performanceService.stop(runId);
    } catch (error) {
      if (disposed || state.runId !== runId || operationSequence !== sequence) return;
      state.notice = unexpectedPerformanceError(error, t("performance.load.stopFailed"));
      state.stopping = false;
      render();
      return;
    }
    if (disposed || state.runId !== runId || operationSequence !== sequence) return;
    if (result.error) {
      state.notice = userErrorText(result.error, t("performance.load.stopFailed"));
      state.stopping = false;
      render();
    }
  };

  /* ---------- Event Listeners ---------- */

  lifecycle.listen(root, "toggle", (event) => {
    const target = event.target;
    if (target instanceof HTMLDetailsElement && target.classList.contains("performance-engine-advanced")) {
      state.advancedOpen = target.open;
    }
  }, true);

  const handleFieldMutation = (target: EventTarget | null, isChange: boolean) => {
    if (state.starting || state.finishing || running()) return;
    if (!(target instanceof HTMLInputElement || target instanceof HTMLSelectElement || target instanceof HTMLTextAreaElement)) return;

    // Collection import dropdown
    if (target.matches("[data-perf-collection-select]") && isChange) {
      const colId = target.value;
      if (!colId) return;
      const lib = collectionLibraryStore.getState();
      const collection = lib.collections[colId];
      if (!collection) return;
      const requests = selectOrderedRequests(lib, colId);
      if (requests.length === 0) {
        state.notice = { tone: "warning", message: t("perfLab.selectedCollectionHasNo") };
        render();
        return;
      }
      state.plan = performancePlanFromCollection(
        collection.name,
        requests,
        activeEnvironmentVariables(bootstrap),
      );
      state.selectedStepIndex = 0;
      syncAuxTextsFromPlan();
      state.notice = {
        tone: "success",
        message: t("perfLab.loadedStepSFrom", { steps: state.plan.scenario.steps.length, name: collection.name }),
      };
      render();
      return;
    }

    // Backend blueprint template import
    if (target instanceof HTMLSelectElement && target.matches("[data-perf-blueprint-select]") && isChange) {
      const templateId = target.value as BackendTemplateID;
      target.value = "";
      const tpl = BACKEND_SCENARIO_TEMPLATES.find((item) => item.id === templateId);
      if (!tpl) return;
      state.plan = tpl.build();
      state.stepPhase = "scenario";
      state.selectedStepIndex = 0;
      state.activeProfile = undefined;
      syncAuxTextsFromPlan();
      state.notice = {
        tone: "success",
        message: t("perfLab.templateLoaded", { name: isTR() ? tpl.labelTr : tpl.labelEn }),
      };
      render();
      return;
    }

    // cURL import textarea
    if (target.matches("[data-perf-curl-input]")) {
      state.curlImportText = target.value;
      return;
    }

    // File input import
    if (target instanceof HTMLInputElement && target.matches("[data-perf-file-input]") && isChange) {
      const file = target.files?.[0];
      if (!file) return;
      void file.text().then((text) => {
        if (disposed) return;
        try {
          state.plan = parsePerformancePlan(text);
          state.selectedStepIndex = 0;
          syncAuxTextsFromPlan();
          state.notice = { tone: "success", message: t("perfLab.importedPlanFrom", { name: file.name }) };
        } catch (error) {
          state.notice = {
            tone: "error",
            message: t("performance.load.invalidPlan"),
            technical: error instanceof Error ? error.message : String(error),
          };
        }
        render();
      });
      return;
    }

    // Raw plan textarea
    if (target.matches("[data-performance-plan]")) {
      state.planText = target.value;
      return;
    }

    // Plan-level fields
    const planField = target.dataset.planField;
    if (planField) {
      if (planField === "name") state.plan.name = target.value;
      if (planField === "seed") state.plan.seed = Number(target.value) || 1;
      syncPlanText(true);
      return;
    }

    // Variables textarea
    if (target.matches("[data-perf-variables]")) {
      state.variablesText = target.value;
      const vars = parseVariablesText(target.value);
      state.plan.variables = Object.keys(vars).length > 0 ? vars : undefined;
      syncPlanText(true);
      return;
    }

    // Data feeder textarea & mode
    if (target.matches("[data-perf-feeder]")) {
      state.feederText = target.value;
      return;
    }
    if (target.matches("[data-perf-feeder-mode]") && isChange) {
      state.feederMode = target.value === "random" ? "random" : "sequential";
      if (state.plan.dataFeeder) {
        state.plan.dataFeeder.mode = state.feederMode;
        syncPlanText(true);
      }
      return;
    }

    // Step fields
    const stepField = target.dataset.stepField;
    if (stepField) {
      const step = getPhaseSteps(state.plan, state.stepPhase)[state.selectedStepIndex];
      if (!step) return;
      if (stepField === "name") step.name = target.value;
      if (stepField === "id") step.id = target.value.trim() || `step-${state.selectedStepIndex + 1}`;
      if (stepField === "thinkTimeMs") step.thinkTimeMs = Math.max(0, Math.floor(Number(target.value) || 0));
      if (stepField === "timeoutMs") step.request.timeoutMs = Math.max(100, Math.floor(Number(target.value) || 30_000));
      if (stepField === "method") {
        step.request.method = target.value;
        if (!methodAllowsBody(step.request.method)) step.request.body = "";
        syncPlanText(true);
        if (isChange) render();
        return;
      }
      if (stepField === "url") step.request.url = target.value;
      if (stepField === "headers") step.request.headers = parseHeadersText(target.value);
      if (stepField === "body") step.request.body = target.value;
      if (stepField === "tags") {
        const parsedTags = parseVariablesText(target.value.replaceAll(",", "\n"));
        step.tags = Object.keys(parsedTags).length > 0 ? parsedTags : undefined;
      }
      if (stepField === "insecureSkipVerify" && target instanceof HTMLInputElement) {
        step.request.insecureSkipVerify = target.checked;
      }
      syncPlanText(true);
      return;
    }

    // Extractor fields
    const exField = target.dataset.extractorField;
    if (exField) {
      const row = target.closest<HTMLElement>("[data-extractor-row]");
      const exIdx = Number(row?.dataset.extractorRow);
      const step = getPhaseSteps(state.plan, state.stepPhase)[state.selectedStepIndex];
      const ex = step?.extractors?.[exIdx];
      if (!ex) return;
      if (exField === "name") ex.name = target.value.trim();
      if (exField === "source") {
        ex.source = target.value as PerformanceExtractor["source"];
        if (ex.source === "regex") {
          ex.pattern = ex.pattern || "id=([0-9]+)";
          delete ex.path;
        } else {
          ex.path = ex.path || (ex.source === "json_path" ? "$.id" : "X-Request-Id");
          delete ex.pattern;
        }
        syncPlanText(true);
        if (isChange) render();
        return;
      }
      if (exField === "path") ex.path = target.value;
      if (exField === "pattern") ex.pattern = target.value;
      syncPlanText(true);
      return;
    }

    // Assertion fields
    const aField = target.dataset.assertionField;
    if (aField) {
      const row = target.closest<HTMLElement>("[data-assertion-row]");
      const aIdx = Number(row?.dataset.assertionRow);
      const step = getPhaseSteps(state.plan, state.stepPhase)[state.selectedStepIndex];
      const check = step?.assertions?.[aIdx];
      if (!check) return;
      if (aField === "target") {
        check.target = target.value as CollectionAssertion["target"];
        syncPlanText(true);
        if (isChange) render();
        return;
      }
      if (aField === "path") check.path = target.value;
      if (aField === "operator") {
        check.operator = target.value as CollectionAssertion["operator"];
        syncPlanText(true);
        if (isChange) render();
        return;
      }
      if (aField === "expected") {
        const raw = target.value;
        check.expected = (check.target === "status" || check.target === "duration_ms") && raw.trim() !== "" && Number.isFinite(Number(raw))
          ? Number(raw)
          : raw;
      }
      syncPlanText(true);
      return;
    }

    // Stage fields
    const stageField = target.dataset.stageField;
    if (stageField) {
      const row = target.closest<HTMLElement>("[data-stage-row]");
      const sIdx = Number(row?.dataset.stageRow);
      const stage = state.plan.workload.stages[sIdx];
      if (!stage) return;
      state.activeProfile = undefined;
      if (stageField === "name") stage.name = target.value;
      if (stageField === "model" && isChange) {
        const model = target.value as PerformanceWorkloadModel;
        stage.model = model;
        delete stage.vus;
        delete stage.startVUs;
        delete stage.targetVUs;
        delete stage.maxVUs;
        delete stage.ratePerSecond;
        delete stage.startRatePerSecond;
        delete stage.targetRatePerSecond;
        if (!stage.durationMs || stage.durationMs <= 0) stage.durationMs = 30_000;
        if (model === "constant-vus") stage.vus = 5;
        if (model === "ramping-vus") {
          stage.startVUs = 1;
          stage.targetVUs = 10;
        }
        if (model === "constant-arrival-rate") {
          stage.ratePerSecond = 10;
          stage.maxVUs = 25;
        }
        if (model === "ramping-arrival-rate") {
          stage.startRatePerSecond = 1;
          stage.targetRatePerSecond = 25;
          stage.maxVUs = 50;
        }
        syncPlanText(true);
        render();
        return;
      }
      if (stageField === "vus") stage.vus = Math.max(1, Math.floor(Number(target.value) || 1));
      if (stageField === "startVUs") stage.startVUs = Math.max(0, Math.floor(Number(target.value) || 0));
      if (stageField === "targetVUs") stage.targetVUs = Math.max(0, Math.floor(Number(target.value) || 0));
      if (stageField === "maxVUs") stage.maxVUs = Math.max(1, Math.floor(Number(target.value) || 1));
      if (stageField === "ratePerSecond") stage.ratePerSecond = Math.max(0.1, Number(target.value) || 1);
      if (stageField === "startRatePerSecond") stage.startRatePerSecond = Math.max(0, Number(target.value) || 0);
      if (stageField === "targetRatePerSecond") stage.targetRatePerSecond = Math.max(0, Number(target.value) || 0);
      if (stageField === "durationSec") {
        const sec = Number(target.value);
        if (sec > 0) stage.durationMs = Math.round(sec * 1000);
        else delete stage.durationMs;
      }
      if (stageField === "iterations") {
        const it = Math.floor(Number(target.value));
        if (it > 0) stage.iterations = it;
        else delete stage.iterations;
      }
      syncPlanText(true);
      if (isChange) render();
      return;
    }

    // Threshold fields
    const thField = target.dataset.thresholdField;
    if (thField) {
      const row = target.closest<HTMLElement>("[data-threshold-row]");
      const thIdx = Number(row?.dataset.thresholdRow);
      const th = state.plan.thresholds?.[thIdx];
      if (!th) return;
      if (thField === "name") th.name = target.value;
      if (thField === "metric") th.metric = target.value as PerformanceThresholdMetric;
      if (thField === "operator") th.operator = target.value as PerformanceThreshold["operator"];
      if (thField === "value") th.value = Number(target.value) || 0;
      if (thField === "stepId") {
        if (target.value) th.scope = { ...th.scope, stepId: target.value };
        else if (th.scope) {
          delete th.scope.stepId;
          if (isGlobalThreshold(th)) delete th.scope;
        }
      }
      syncPlanText(true);
      return;
    }

    // Transport fields
    const trField = target.dataset.transportField;
    if (trField) {
      state.plan.transport = { ...state.plan.transport };
      if (trField === "connectionMode") {
        state.plan.transport.connectionMode = target.value === "cold" ? "cold" : "warm";
      } else if (trField === "defaultTimeoutMs") {
        state.plan.transport.defaultTimeoutMs = Math.max(100, Math.floor(Number(target.value) || 30_000));
      } else if (target instanceof HTMLInputElement) {
        if (trField === "cookieJarPerVu") state.plan.transport.cookieJarPerVu = target.checked;
        if (trField === "followRedirects") state.plan.transport.followRedirects = target.checked;
        if (trField === "disableCompression") state.plan.transport.disableCompression = target.checked;
        if (trField === "forceHttp1") state.plan.transport.forceHttp1 = target.checked;
      }
      syncPlanText(true);
      return;
    }

    // Correlation toggle
    if (target.dataset.correlationField === "enabled" && target instanceof HTMLInputElement) {
      state.plan.correlation = target.checked ? { enabled: true } : undefined;
      syncPlanText(true);
    }
  };

  lifecycle.listen(root, "input", (event) => handleFieldMutation(event.target, false));
  lifecycle.listen(root, "change", (event) => handleFieldMutation(event.target, true));

  lifecycle.listen(root, "click", (event) => {
    const busy = state.starting || state.finishing || running();

    // History baseline & individual run deletion
    const historyRunID = eventElement<HTMLButtonElement>(event, "[data-performance-history-baseline]")?.dataset.performanceHistoryBaseline;
    if (historyRunID) {
      const selected = state.history.find((run) => run.runId === historyRunID);
      if (selected?.status === "completed") {
        state.baseline = selected;
        writeLocalStorage(baselineStorageKey, selected);
        state.notice = { tone: "success", message: t("performance.load.baselineSaved") };
        render();
      }
      return;
    }

    const deleteHistoryRunID = eventElement<HTMLButtonElement>(event, "[data-delete-history-run]")?.dataset.deleteHistoryRun;
    if (deleteHistoryRunID) {
      state.history = state.history.filter((run) => run.runId !== deleteHistoryRunID);
      writeLocalStorage(historyStorageKey, state.history);
      render();
      return;
    }

    // Mode switch
    const mode = eventElement<HTMLButtonElement>(event, "[data-performance-mode]")?.dataset.performanceMode as PerformanceMode | undefined;
    if (mode) {
      if (busy) return;
      state.mode = mode;
      state.notice = null;
      render();
      return;
    }

    // Config sub-tab
    const perfTab = eventElement<HTMLButtonElement>(event, "[data-perf-tab]")?.dataset.perfTab as ConfigTab | undefined;
    if (perfTab) {
      state.configTab = perfTab;
      render();
      return;
    }

    // Sample filter
    const sampleFilter = eventElement<HTMLButtonElement>(event, "[data-sample-filter]")?.dataset.sampleFilter as SampleFilter | undefined;
    if (sampleFilter) {
      state.sampleFilter = sampleFilter;
      render();
      return;
    }

    // Result view lens
    const resultLens = eventElement<HTMLButtonElement>(event, "[data-result-lens]")?.dataset.resultLens as ResultLens | undefined;
    if (resultLens) {
      state.resultLens = resultLens;
      render();
      return;
    }

    // Lifecycle step phase switch (Setup / Scenario / Teardown)
    const stepPhase = eventElement<HTMLButtonElement>(event, "[data-step-phase]")?.dataset.stepPhase as StepPhase | undefined;
    if (stepPhase && !busy) {
      state.stepPhase = stepPhase;
      state.selectedStepIndex = 0;
      render();
      return;
    }

    // Load / Delete saved plan
    const loadSavedId = eventElement<HTMLButtonElement>(event, "[data-load-saved-plan]")?.dataset.loadSavedPlan;
    if (loadSavedId && !busy) {
      const found = state.savedPlans.find((item) => item.id === loadSavedId);
      if (found) {
        state.plan = structuredClone(found.plan);
        state.stepPhase = "scenario";
        state.selectedStepIndex = 0;
        state.activeProfile = undefined;
        syncAuxTextsFromPlan();
        state.notice = { tone: "success", message: t("perfLab.planLoaded", { name: found.name }) };
        render();
      }
      return;
    }

    const deleteSavedId = eventElement<HTMLButtonElement>(event, "[data-delete-saved-plan]")?.dataset.deleteSavedPlan;
    if (deleteSavedId && !busy) {
      const found = state.savedPlans.find((item) => item.id === deleteSavedId);
      if (found) {
        state.savedPlans = state.savedPlans.filter((item) => item.id !== deleteSavedId);
        writeLocalStorage(savedPlansStorageKey, state.savedPlans);
        state.notice = { tone: "info", message: t("perfLab.planDeleted", { name: found.name }) };
        render();
      }
      return;
    }

    // Copy reproducible cURL for a sample row
    const copySampleIdx = eventElement<HTMLButtonElement>(event, "[data-copy-sample-curl]")?.dataset.copySampleCurl;
    if (copySampleIdx !== undefined && state.snapshot?.samples) {
      let samples = [...state.snapshot.samples];
      if (state.sampleFilter === "failed") samples = samples.filter((s) => !s.success);
      else if (state.sampleFilter === "slowest") samples.sort((a, b) => b.durationMs - a.durationMs);
      else samples = samples.slice(-50).reverse();
      const sample = samples[Number(copySampleIdx)];
      if (sample) {
        const allSteps = [
          ...(state.plan.setup ?? []),
          ...state.plan.scenario.steps,
          ...(state.plan.teardown ?? []),
        ];
        const matchingStep = allSteps.find((s) => s.id === sample.stepId) ?? state.plan.scenario.steps[0];
        const curlText = buildSampleCurl(matchingStep, sample);
        void copyText(curlText).then(() => {
          if (disposed) return;
          state.notice = {
            tone: "success",
            message: t("perfLab.copiedSampleCurl", { step: sample.stepName || sample.stepId }),
          };
          render();
        });
      }
      return;
    }

    // Load profile preset
    const profileId = eventElement<HTMLButtonElement>(event, "[data-load-profile]")?.dataset.loadProfile as LoadProfileID | undefined;
    if (profileId && !busy) {
      state.plan = applyLoadProfile(state.plan, profileId);
      state.activeProfile = profileId;
      syncPlanText(false);
      render();
      return;
    }

    // Step selection
    const selectStep = eventElement<HTMLButtonElement>(event, "[data-perf-select-step]")?.dataset.perfSelectStep;
    if (selectStep !== undefined && !busy) {
      state.selectedStepIndex = Number(selectStep) || 0;
      render();
      return;
    }

    // Remove extractor / assertion / stage / threshold
    const rmEx = eventElement<HTMLButtonElement>(event, "[data-remove-extractor]")?.dataset.removeExtractor;
    if (rmEx !== undefined && !busy) {
      const step = getPhaseSteps(state.plan, state.stepPhase)[state.selectedStepIndex];
      if (step?.extractors) {
        step.extractors.splice(Number(rmEx), 1);
        if (step.extractors.length === 0) delete step.extractors;
        syncPlanText(false);
        render();
      }
      return;
    }

    const rmAs = eventElement<HTMLButtonElement>(event, "[data-remove-assertion]")?.dataset.removeAssertion;
    if (rmAs !== undefined && !busy) {
      const step = getPhaseSteps(state.plan, state.stepPhase)[state.selectedStepIndex];
      if (step?.assertions) {
        step.assertions.splice(Number(rmAs), 1);
        syncPlanText(false);
        render();
      }
      return;
    }

    const rmStage = eventElement<HTMLButtonElement>(event, "[data-remove-stage]")?.dataset.removeStage;
    if (rmStage !== undefined && !busy) {
      if (state.plan.workload.stages.length > 1) {
        state.plan.workload.stages.splice(Number(rmStage), 1);
        state.activeProfile = undefined;
        syncPlanText(false);
        render();
      }
      return;
    }

    const rmTh = eventElement<HTMLButtonElement>(event, "[data-remove-threshold]")?.dataset.removeThreshold;
    if (rmTh !== undefined && !busy) {
      state.plan.thresholds?.splice(Number(rmTh), 1);
      syncPlanText(false);
      render();
      return;
    }

    // Main actions
    const action = eventElement<HTMLElement>(event, "[data-performance-action]")?.dataset.performanceAction;
    if (!action) return;
    if (busy && action !== "stop") return;

    if (action === "start") void start();
    if (action === "dry-run") void start(buildDryRunPlan(state.plan));
    if (action === "stop") void stop();

    if (action === "save-plan") {
      const name = state.plan.name?.trim() || `Load Plan ${state.savedPlans.length + 1}`;
      state.plan.name = name;
      const existingIdx = state.savedPlans.findIndex((item) => item.name.toLowerCase() === name.toLowerCase());
      const entry: SavedPlanEntry = {
        id: existingIdx >= 0 ? state.savedPlans[existingIdx].id : `plan-${Date.now()}`,
        name,
        savedAt: new Date().toISOString(),
        plan: structuredClone(state.plan),
      };
      state.savedPlans = [entry, ...state.savedPlans.filter((item) => item.id !== entry.id)].slice(0, 25);
      writeLocalStorage(savedPlansStorageKey, state.savedPlans);
      syncPlanText(false);
      state.notice = { tone: "success", message: t("perfLab.planSaved", { name }) };
      render();
      return;
    }

    if (action === "reset-plan") {
      state.plan = defaultPerformancePlan();
      state.stepPhase = "scenario";
      state.selectedStepIndex = 0;
      state.activeProfile = undefined;
      state.curlImportOpen = false;
      state.curlImportText = "";
      try { localStorage.removeItem(draftPlanStorageKey); } catch { /* ignore */ }
      syncAuxTextsFromPlan();
      state.notice = { tone: "info", message: t("perfLab.planReset") };
      render();
      return;
    }

    if (action === "toggle-curl") {
      state.curlImportOpen = !state.curlImportOpen;
      if (!state.curlImportOpen) state.curlImportText = "";
      render();
      return;
    }

    if (action === "apply-curl") {
      const raw = state.curlImportText.trim();
      if (!raw) {
        state.notice = { tone: "error", message: t("perfLab.curlInvalid") };
        render();
        return;
      }
      try {
        const steps = ensurePhaseSteps(state.plan, state.stepPhase);
        const imported = stepFromCurl(raw, steps.length);
        const existing = steps[state.selectedStepIndex];
        if (steps.length === 1 && existing && !existing.request.url.trim()) {
          steps[0] = imported;
          state.selectedStepIndex = 0;
        } else {
          steps.push(imported);
          state.selectedStepIndex = steps.length - 1;
        }
        state.curlImportOpen = false;
        state.curlImportText = "";
        syncPlanText(false);
        state.notice = {
          tone: "success",
          message: t("perfLab.curlImported", { name: imported.name || imported.id }),
        };
      } catch (error) {
        state.notice = {
          tone: "error",
          message: t("perfLab.curlInvalid"),
          technical: error instanceof Error ? error.message : String(error),
        };
      }
      render();
      return;
    }

    if (action === "import-plan-file") {
      root.querySelector<HTMLInputElement>("[data-perf-file-input]")?.click();
      return;
    }

    if (action === "from-request") {
      const request = activeRequest();
      if (!request?.url.trim()) {
        state.notice = { tone: "error", message: t("performance.load.noActiveRequest") };
      } else if (request.literalValues) {
        state.notice = {
          tone: "error",
          message: t("performance.load.literalValuesUnsupported"),
        };
      } else {
        state.plan = performancePlanFromRequest(
          request,
          activeEnvironmentVariables(bootstrap),
        );
        state.stepPhase = "scenario";
        state.selectedStepIndex = 0;
        syncAuxTextsFromPlan();
        state.notice = { tone: "success", message: t("performance.load.planApplied") };
      }
      render();
    }

    if (action === "add-step") {
      const steps = ensurePhaseSteps(state.plan, state.stepPhase);
      const nextStep = createEmptyStep(steps);
      if (state.stepPhase !== "scenario") {
        nextStep.id = `${state.stepPhase}-${steps.length + 1}`;
        nextStep.name = `${state.stepPhase === "setup" ? "Setup" : "Teardown"} ${steps.length + 1}`;
      }
      steps.push(nextStep);
      state.selectedStepIndex = steps.length - 1;
      syncPlanText(false);
      render();
    }

    if (action === "duplicate-step") {
      const steps = ensurePhaseSteps(state.plan, state.stepPhase);
      const current = steps[state.selectedStepIndex];
      if (current) {
        const clone = structuredClone(current);
        clone.id = createEmptyStep(steps).id;
        clone.name = `${current.name || current.id} (copy)`;
        steps.splice(state.selectedStepIndex + 1, 0, clone);
        state.selectedStepIndex += 1;
        syncPlanText(false);
        render();
      }
    }

    if (action === "move-step-up" && state.selectedStepIndex > 0) {
      const steps = ensurePhaseSteps(state.plan, state.stepPhase);
      const idx = state.selectedStepIndex;
      [steps[idx - 1], steps[idx]] = [steps[idx], steps[idx - 1]];
      state.selectedStepIndex -= 1;
      syncPlanText(false);
      render();
    }

    if (action === "move-step-down") {
      const steps = ensurePhaseSteps(state.plan, state.stepPhase);
      if (state.selectedStepIndex < steps.length - 1) {
        const idx = state.selectedStepIndex;
        [steps[idx + 1], steps[idx]] = [steps[idx], steps[idx + 1]];
        state.selectedStepIndex += 1;
        syncPlanText(false);
        render();
      }
    }

    if (action === "remove-step") {
      const steps = ensurePhaseSteps(state.plan, state.stepPhase);
      const minLen = state.stepPhase === "scenario" ? 1 : 0;
      if (steps.length > minLen) {
        steps.splice(state.selectedStepIndex, 1);
        if (state.stepPhase === "setup" && steps.length === 0) delete state.plan.setup;
        if (state.stepPhase === "teardown" && steps.length === 0) delete state.plan.teardown;
        state.selectedStepIndex = Math.max(0, Math.min(state.selectedStepIndex, steps.length - 1));
        syncPlanText(false);
        render();
      }
    }

    if (action === "add-extractor") {
      const step = getPhaseSteps(state.plan, state.stepPhase)[state.selectedStepIndex];
      if (step) {
        step.extractors = [...(step.extractors ?? []), createDefaultExtractor()];
        syncPlanText(false);
        render();
      }
    }

    if (action === "add-assertion") {
      const step = getPhaseSteps(state.plan, state.stepPhase)[state.selectedStepIndex];
      if (step) {
        step.assertions = [
          ...(step.assertions ?? []),
          { target: "status", operator: "equals", expected: 200 },
        ];
        syncPlanText(false);
        render();
      }
    }

    if (action === "add-stage") {
      state.plan.workload.stages.push({
        name: `stage-${state.plan.workload.stages.length + 1}`,
        model: "constant-vus",
        durationMs: 20_000,
        vus: 10,
      });
      state.activeProfile = undefined;
      syncPlanText(false);
      render();
    }

    if (action === "feeder-sample") {
      state.feederText = "userId,tier,region\n1001,pro,eu\n1002,enterprise,us\n1003,free,tr";
      const parsed = parseDataFeederText(state.feederText, state.feederMode);
      state.plan.dataFeeder = parsed.feeder;
      state.feederError = parsed.error;
      syncPlanText(false);
      render();
    }

    if (action === "apply-feeder") {
      const parsed = parseDataFeederText(state.feederText, state.feederMode);
      if (parsed.error) {
        state.feederError = parsed.error;
      } else {
        state.feederError = undefined;
        state.plan.dataFeeder = parsed.feeder;
        syncPlanText(false);
        state.notice = {
          tone: "success",
          message: parsed.feeder
            ? t("perfLab.appliedFeederRows", { rows: parsed.feeder.rows.length })
            : t("perfLab.clearedDataFeeder"),
        };
      }
      render();
    }

    if (action === "clear-feeder") {
      state.feederText = "";
      state.feederError = undefined;
      delete state.plan.dataFeeder;
      syncPlanText(false);
      render();
    }

    if (action === "add-threshold") {
      state.plan.thresholds = [
        ...(state.plan.thresholds ?? []),
        { name: "P99 SLA", metric: "latency_p99_ms", operator: "lte", value: 1000 },
      ];
      syncPlanText(false);
      render();
    }

    if (action === "apply-plan" || action === "format-plan") {
      const textarea = root.querySelector<HTMLTextAreaElement>("[data-performance-plan]");
      try {
        state.plan = parsePerformancePlan(textarea?.value ?? state.planText);
        syncAuxTextsFromPlan();
        state.notice = { tone: "info", message: t("performance.load.planApplied") };
      } catch (error) {
        state.notice = { tone: "error", message: t("performance.load.invalidPlan"), technical: error instanceof Error ? error.message : String(error) };
      }
      render();
    }

    if (action === "baseline" && state.snapshot?.status === "completed") {
      state.baseline = {
        fingerprint: state.snapshot.fingerprint,
        executionFingerprint: state.snapshot.executionFingerprint,
        savedAt: new Date().toISOString(),
        name: state.snapshot.name || state.plan.name || "Performance baseline",
        p95Ms: state.snapshot.metrics.requests.latency.all.p95Ms,
        errorRate: errorRate(state.snapshot.metrics.requests),
        achievedRate: state.snapshot.metrics.achievedRate,
      };
      writeLocalStorage(baselineStorageKey, state.baseline);
      state.notice = { tone: "success", message: t("performance.load.baselineSaved") };
      render();
    }

    if (action === "clear-baseline") {
      state.baseline = undefined;
      try { localStorage.removeItem(baselineStorageKey); } catch { /* ignore */ }
      state.notice = { tone: "info", message: t("perfLab.baselineCleared") };
      render();
    }

    if (action === "clear-history") {
      state.history = [];
      try { localStorage.removeItem(historyStorageKey); } catch { /* ignore */ }
      state.notice = { tone: "info", message: t("perfLab.historyCleared") };
      render();
    }

    if (action === "copy-cli") {
      const cmd = buildValidexCLICommand(state.plan);
      void copyText(cmd).then(() => {
        if (disposed) return;
        state.notice = { tone: "success", message: t("perfLab.copiedCli") };
        render();
      });
    }

    if (action === "copy-markdown" && state.report) {
      const md = buildMarkdownSummary(state.report, isTR() ? "tr" : "en");
      void copyText(md).then(() => {
        if (disposed) return;
        state.notice = { tone: "success", message: t("perfLab.copiedRedactedMarkdownSummary") };
        render();
      });
    }

    if (action === "export-k6") {
      const name = (state.plan.name || "validex-load-test").toLowerCase().replace(/[^a-z0-9]+/g, "-").replace(/^-|-$/g, "") || "validex-load-test";
      downloadText(`${name}.k6.js`, generateK6Script(state.plan), "text/javascript;charset=utf-8");
      state.notice = { tone: "success", message: t("perfLab.exportedK6JsFor", { name: name }) };
      render();
    }

    if ((action === "export-json" || action === "export-html" || action === "export-csv") && state.report) {
      const report = state.report;
      const name = (report.name || "performance-report").toLowerCase().replace(/[^a-z0-9]+/g, "-").replace(/^-|-$/g, "") || "performance-report";
      if (action === "export-json") downloadText(`${name}.json`, JSON.stringify(report, null, 2), "application/json;charset=utf-8");
      else if (action === "export-html") downloadText(`${name}.html`, reportHTML(report), "text/html;charset=utf-8");
      else downloadText(`${name}-timeseries.csv`, buildBucketsCSV(report), "text/csv;charset=utf-8");
    }
  });

  lifecycle.add(subscribeLocale(render));
  render();
  return {
    dispose() {
      disposed = true;
      operationSequence += 1;
      if (pollTimer !== undefined) window.clearTimeout(pollTimer);
      if (state.runId && running()) void performanceService.stop(state.runId).catch(() => undefined);
      coldMount?.dispose();
      lifecycle.dispose();
      root.replaceChildren();
    },
  };
}
