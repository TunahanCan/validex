import {
  delegate,
  eventElement,
  html,
  Lifecycle,
  optionalElement,
  setHTML,
  type Disposable,
  type TrustedHTMLFragment,
} from "../../core/dom.js";
import { icon, type IconName } from "../../core/icons.js";
import {
  presentDialog,
  type DialogHandle,
} from "../../core/overlays.js";
import {
  getLocale,
  subscribeLocale,
  t,
} from "../../i18n/locale.js";
import { backend } from "../../lib/backend.js";
import { workspaceStore } from "../../stores/workspace.js";
import { subscribeWhenWorkspaceActive } from "../workspaceSubscriptions.js";
import {
  bridgeIssue,
  errorText,
  formatURLPerformanceDuration,
  resultIssue,
  urlPerformanceLimits,
  urlPerformanceStatistics,
  validateURLPerformanceOptions,
  validateURLPerformanceTarget,
  type DiagnosticsNotice,
  type PendingOperation,
  type URLPerformanceSummary,
} from "../../features/diagnostics/model.js";
import {
  emptyToolResult,
  toolPageHeader,
} from "../tool.js";
import { createWorkspaceActivityScope } from "../chrome/workspaceActivity.js";
import {
  defaultPerformanceOptions,
  performancePresets,
  validatePerformanceOptions,
  type PerformanceOptions,
} from "../../features/performance/model.js";
import {
  runPerformanceTest,
  type PerformanceRunHandle,
} from "../../features/performance/runner.js";
import {
  performanceExportCSV,
  performanceExportJSON,
  performanceSummaryText,
  type PerformanceRunRecord,
} from "../../features/performance/analysis.js";
import {
  performanceInsights,
  renderPerformanceHistory,
} from "./performance-insights.js";
import {
  performanceControls,
  performanceOptionLabels,
  performanceSampleControls,
  type PerformanceSampleFilter,
  type PerformanceSampleOrder,
} from "./performance-controls.js";
import { copyText } from "../clipboard.js";

interface PerformanceSavedRun extends PerformanceRunRecord {
  options: PerformanceOptions;
  sampleCount: number;
  timeoutMs: number;
  status: "completed" | "canceled";
}

interface NetworkProbeState {
  busy: string;
  notice: DiagnosticsNotice | null;
  performanceURL: string;
  performanceTimeout: number;
  performanceSampleCount: number;
  performanceOptions: PerformanceOptions;
  performanceProfile: string;
  performancePhase: "idle" | "warmup" | "running";
  performanceWarmupCompleted: number;
  performanceActiveRequests: number;
  performanceElapsedMs: number;
  performanceCompletedSamples: number;
  performanceCanceling: boolean;
  performanceStartedAt: string;
  performanceFilter: PerformanceSampleFilter;
  performanceOrder: PerformanceSampleOrder;
  performanceBaseline: URLPerformanceSummary | null;
  performanceHistory: PerformanceSavedRun[];
  performanceResult: URLPerformanceSummary | null;
}

function button(
  label: string,
  action: string,
  options: {
    variant?: "primary" | "secondary" | "ghost";
    icon?: IconName;
    busy?: boolean;
    disabled?: boolean;
    title?: string;
  } = {},
): TrustedHTMLFragment {
  const iconName = options.busy ? "spinner" : options.icon;
  return html`
    <button
      type="button"
      class="button button-${options.variant ?? "secondary"} button-md"
      data-diagnostics-action="${action}"
      aria-busy="${options.busy ? "true" : "false"}"
      ${options.disabled ? "disabled" : ""}
      ${options.title ? html`title="${options.title}"` : ""}
    >
      ${iconName ? icon(iconName, 14, options.busy ? "spin" : "") : ""}
      ${label}
    </button>
  `;
}

function diagnosticsNotice(
  notice: DiagnosticsNotice | null,
): TrustedHTMLFragment {
  if (!notice) return html``;
  const iconName =
    notice.tone === "error"
      ? "warning"
      : notice.tone === "success"
        ? "check"
        : "activity";
  return html`
    <div
      class="tool-notice tool-notice-row ${notice.tone}"
      role="${notice.tone === "error" ? "alert" : "status"}"
      aria-live="${notice.tone === "error" ? "assertive" : "polite"}"
    >
      ${icon(iconName, 14)}
      <div class="tool-notice-content">
        ${notice.title ? html`<strong>${notice.title}</strong>` : ""}
        <span>${notice.text}</span>
        ${notice.hint ? html`<small>${notice.hint}</small>` : ""}
        ${notice.technical
          ? html`
              <details>
                <summary>${t("common.technicalDetails")}</summary>
                <code>${notice.technical}</code>
              </details>
            `
          : ""}
      </div>
    </div>
  `;
}

function activeRequest() {
  const workspace = workspaceStore.getState();
  return workspace.tabs.find((tab) => tab.id === workspace.activeTabID);
}

function performanceResult(
  result: URLPerformanceSummary,
  state: NetworkProbeState,
): TrustedHTMLFragment {
  const locale = getLocale();
  const statistics = urlPerformanceStatistics(result);
  const samples = result.samples.filter((sample) =>
    state.performanceFilter === "errors"
      ? !sample.success
      : state.performanceFilter === "slow"
        ? sample.durationMs > state.performanceOptions.p95TargetMs
        : true,
  );
  if (state.performanceOrder !== "original") {
    samples.sort((a, b) =>
      state.performanceOrder === "slowest"
        ? b.durationMs - a.durationMs
        : a.durationMs - b.durationMs,
    );
  }
  const formatNumber = (value: number, maximumFractionDigits = 2) =>
    value.toLocaleString(locale, { maximumFractionDigits });
  const sampleDetailLabel =
    result.samples.length < result.completedSamples
      ? t("diagnostics.performance.retainedSamples", {
          shown: result.samples.length,
          total: result.completedSamples,
        })
      : t("diagnostics.performance.durationScale");
  const metricCards = [
    {
      label: t("diagnostics.performance.average"),
      value: formatURLPerformanceDuration(result.averageMs, locale),
      primary: true,
    },
    {
      label: t("diagnostics.performance.p95"),
      value: formatURLPerformanceDuration(statistics.p95Ms, locale),
      primary: false,
    },
    {
      label: t("diagnostics.performance.errorRate"),
      value: `${formatNumber(statistics.errorRate)}%`,
      primary: false,
    },
    {
      label: t("diagnostics.performance.throughput"),
      value: t("diagnostics.performance.requestsPerSecond", {
        value: formatNumber(statistics.throughputPerSecond),
      }),
      primary: false,
    },
    {
      label: t("diagnostics.performance.completedSamples"),
      value: result.completedSamples.toLocaleString(locale),
      primary: false,
    },
  ];
  const percentiles = [
    ["P50", statistics.medianMs],
    ["P90", statistics.p90Ms],
    ["P95", statistics.p95Ms],
    ["P99", statistics.p99Ms],
  ] as const;
  const statusLabel = (status: string) => {
    if (/^\d+$/.test(status)) return `HTTP ${status}`;
    if (status === "network-error") {
      return t("diagnostics.performance.networkError");
    }
    return t("diagnostics.performance.errorCode", { code: status });
  };
  const statusEntries = Object.entries(result.statusCounts).sort(
    ([left], [right]) => {
      const leftIsHTTP = /^\d+$/.test(left);
      const rightIsHTTP = /^\d+$/.test(right);
      if (leftIsHTTP && rightIsHTTP) return Number(left) - Number(right);
      if (leftIsHTTP) return -1;
      if (rightIsHTTP) return 1;
      return left.localeCompare(right, locale);
    },
  );
  const percentileScope = statistics.percentilesTruncated
    ? t("diagnostics.performance.percentileScopeLimited", {
        shown: statistics.percentileSampleCount,
        total: result.completedSamples,
      })
    : t("diagnostics.performance.percentileScopeAll", {
        count: statistics.percentileSampleCount,
      });

  return html`
    <section
      class="diagnostics-performance-result"
      aria-labelledby="diagnostics-performance-result-title"
    >
      <header class="diagnostics-performance-result-header">
        <div>
          <h2 id="diagnostics-performance-result-title">
            ${t("diagnostics.performance.aggregateTitle")}
          </h2>
          <p>${t("diagnostics.performance.resultDescription")}</p>
          ${result.completedSamples < state.performanceSampleCount
            ? html`
                <small>${t("performance.controls.partial", {
                  completed: result.completedSamples,
                  total: state.performanceSampleCount,
                })}</small>
              `
            : null}
        </div>
      </header>

      <div
        class="diagnostics-runtime-cards diagnostics-performance-cards"
        aria-label="${t("diagnostics.performance.metricsLabel")}"
      >
        ${metricCards.map(
          (summary) => html`
            <article class="${summary.primary ? "is-primary" : ""}">
              <span class="tool-eyebrow">${summary.label}</span>
              <strong class="diagnostics-big-value">
                ${summary.value}
              </strong>
            </article>
          `,
        )}
      </div>

      ${performanceInsights(result, state.performanceOptions, state.performanceBaseline)}

      <div class="diagnostics-performance-analysis-grid">
        <section
          class="diagnostics-performance-analysis-card"
          aria-labelledby="diagnostics-performance-percentiles-title"
        >
          <header>
            <div>
              <h3 id="diagnostics-performance-percentiles-title">
                ${t("diagnostics.performance.percentilesTitle")}
              </h3>
              <p>${percentileScope}</p>
            </div>
          </header>
          <div class="diagnostics-performance-percentiles">
            ${percentiles.map(([label, value]) => {
              const ratio =
                result.slowestMs > 0
                  ? Math.max(3, Math.min(100, (value / result.slowestMs) * 100))
                  : 100;
              return html`
                <div>
                  <strong>${label}</strong>
                  <span aria-hidden="true">
                    <i style="width: ${ratio.toFixed(1)}%"></i>
                  </span>
                  <code>${formatURLPerformanceDuration(value, locale)}</code>
                </div>
              `;
            })}
          </div>
        </section>

        <section
          class="diagnostics-performance-analysis-card"
          aria-labelledby="diagnostics-performance-run-title"
        >
          <header>
            <div>
              <h3 id="diagnostics-performance-run-title">
                ${t("diagnostics.performance.runSummaryTitle")}
              </h3>
              <p>${t("diagnostics.performance.runSummaryDescription")}</p>
            </div>
          </header>
          <dl class="diagnostics-performance-facts">
            <div>
              <dt>${t("diagnostics.performance.successfulSamples")}</dt>
              <dd>${result.successfulSamples.toLocaleString(locale)}</dd>
            </div>
            <div>
              <dt>${t("diagnostics.performance.failedSamples")}</dt>
              <dd>${result.failedSamples.toLocaleString(locale)}</dd>
            </div>
            <div>
              <dt>${t("diagnostics.performance.standardDeviation")}</dt>
              <dd>${formatURLPerformanceDuration(statistics.standardDeviationMs, locale)}</dd>
            </div>
            <div>
              <dt>${t("diagnostics.performance.totalDuration")}</dt>
              <dd>${formatURLPerformanceDuration(result.elapsedTimeMs ?? result.totalDurationMs, locale)}</dd>
            </div>
            <div>
              <dt>${t("diagnostics.performance.averageDNS")}</dt>
              <dd>${formatURLPerformanceDuration(statistics.averageDNSMs, locale)}</dd>
            </div>
            <div>
              <dt>${t("diagnostics.performance.averageRequest")}</dt>
              <dd>${formatURLPerformanceDuration(statistics.averageRequestMs, locale)}</dd>
            </div>
            <div>
              <dt>${t("diagnostics.performance.redirectedSamples")}</dt>
              <dd>${result.redirectedSamples.toLocaleString(locale)}</dd>
            </div>
            <div>
              <dt>${t("diagnostics.performance.fallbackSamples")}</dt>
              <dd>${result.fallbackSamples.toLocaleString(locale)}</dd>
            </div>
          </dl>
          <div class="diagnostics-performance-statuses">
            <strong>${t("diagnostics.performance.statusDistribution")}</strong>
            <div>
              ${statusEntries.map(
                ([status, count]) => html`
                  <span>
                    ${statusLabel(status)}
                    <strong>${count.toLocaleString(locale)}</strong>
                  </span>
                `,
              )}
            </div>
          </div>
        </section>
      </div>

      <section
        class="diagnostics-performance-aggregate"
        aria-labelledby="diagnostics-performance-aggregate-title"
      >
        <header>
          <h3 id="diagnostics-performance-aggregate-title">
            ${t("diagnostics.performance.aggregateReport")}
          </h3>
          <span>
            ${t("diagnostics.performance.aggregateHint", { scope: percentileScope })}
          </span>
        </header>
        <div class="diagnostics-table-wrap">
          <table class="diagnostics-table">
            <thead>
              <tr>
                <th scope="col">${t("diagnostics.performance.label")}</th>
                <th scope="col">${t("diagnostics.performance.sampleCount")}</th>
                <th scope="col">${t("diagnostics.performance.average")}</th>
                <th scope="col">${t("diagnostics.performance.median")}</th>
                <th scope="col">P90</th>
                <th scope="col">P95</th>
                <th scope="col">P99</th>
                <th scope="col">${t("diagnostics.performance.fastest")}</th>
                <th scope="col">${t("diagnostics.performance.slowest")}</th>
                <th scope="col">${t("diagnostics.performance.deviationShort")}</th>
                <th scope="col">${t("diagnostics.performance.errorRate")}</th>
                <th scope="col">${t("diagnostics.performance.throughput")}</th>
              </tr>
            </thead>
            <tbody>
              <tr>
                <th scope="row" data-label="${t("diagnostics.performance.label")}">${t("diagnostics.performance.totalLabel")}</th>
                <td data-label="${t("diagnostics.performance.sampleCount")}">${result.completedSamples.toLocaleString(locale)}</td>
                <td data-label="${t("diagnostics.performance.average")}">${formatURLPerformanceDuration(result.averageMs, locale)}</td>
                <td data-label="${t("diagnostics.performance.median")}">${formatURLPerformanceDuration(statistics.medianMs, locale)}</td>
                <td data-label="P90">${formatURLPerformanceDuration(statistics.p90Ms, locale)}</td>
                <td data-label="P95">${formatURLPerformanceDuration(statistics.p95Ms, locale)}</td>
                <td data-label="P99">${formatURLPerformanceDuration(statistics.p99Ms, locale)}</td>
                <td data-label="${t("diagnostics.performance.fastest")}">${formatURLPerformanceDuration(result.fastestMs, locale)}</td>
                <td data-label="${t("diagnostics.performance.slowest")}">${formatURLPerformanceDuration(result.slowestMs, locale)}</td>
                <td data-label="${t("diagnostics.performance.deviationShort")}">${formatURLPerformanceDuration(statistics.standardDeviationMs, locale)}</td>
                <td data-label="${t("diagnostics.performance.errorRate")}">${formatNumber(statistics.errorRate)}%</td>
                <td data-label="${t("diagnostics.performance.throughput")}">${t("diagnostics.performance.requestsPerSecond", { value: formatNumber(statistics.throughputPerSecond) })}</td>
              </tr>
            </tbody>
          </table>
        </div>
      </section>

      <section
        class="diagnostics-performance-samples"
        aria-labelledby="diagnostics-performance-samples-title"
      >
        <header>
          <h3 id="diagnostics-performance-samples-title">
            ${t("diagnostics.performance.sampleBreakdown")}
          </h3>
          <span>${sampleDetailLabel}</span>
        </header>
        ${performanceSampleControls(state.performanceFilter, state.performanceOrder)}
        ${samples.length === 0 ? html`<p class="performance-no-samples">${t("performance.controls.noSamples")}</p>` : null}
        <div class="diagnostics-table-wrap">
          <table class="diagnostics-table">
            <thead>
              <tr>
                <th scope="col">${t("diagnostics.performance.sample")}</th>
                <th scope="col">${t("diagnostics.performance.status")}</th>
                <th scope="col">${t("diagnostics.performance.duration")}</th>
                <th scope="col">${t("diagnostics.performance.dns")}</th>
                <th scope="col">${t("diagnostics.performance.requestTime")}</th>
                <th scope="col">${t("diagnostics.performance.redirects")}</th>
                <th scope="col">${t("diagnostics.performance.method")}</th>
                <th scope="col">${t("diagnostics.performance.finalURL")}</th>
              </tr>
            </thead>
            <tbody>
              ${samples.map((sample) => {
                const ratio =
                  result.slowestMs > 0
                    ? Math.max(4, Math.min(100, (sample.durationMs / result.slowestMs) * 100))
                    : 100;
                const statusClass =
                  sample.success
                    ? "is-success"
                    : sample.statusCode >= 400 && sample.statusCode < 500
                      ? "is-warning"
                      : "is-error";
                return html`
                  <tr>
                    <td data-label="${t("diagnostics.performance.sample")}" data-performance-field="sample">${sample.number.toLocaleString(locale)}</td>
                    <td data-label="${t("diagnostics.performance.status")}" data-performance-field="status">
                      <span class="diagnostics-status ${statusClass}" title="${sample.error ?? ""}">
                        ${sample.statusCode > 0
                          ? `HTTP ${sample.statusCode}`
                          : statusLabel(sample.failureCategory ?? "network-error")}
                      </span>
                    </td>
                    <td data-label="${t("diagnostics.performance.duration")}" data-performance-field="duration">
                      <div class="diagnostics-performance-duration">
                        <strong>${formatURLPerformanceDuration(sample.durationMs, locale)}</strong>
                        <span aria-hidden="true"><i style="width: ${ratio.toFixed(1)}%"></i></span>
                      </div>
                    </td>
                    <td data-label="${t("diagnostics.performance.dns")}" data-performance-field="dns">${formatURLPerformanceDuration(sample.dnsDurationMs, locale)}</td>
                    <td data-label="${t("diagnostics.performance.requestTime")}" data-performance-field="request">${formatURLPerformanceDuration(sample.requestDurationMs, locale)}</td>
                    <td data-label="${t("diagnostics.performance.redirects")}" data-performance-field="redirects">${sample.redirectCount.toLocaleString(locale)}</td>
                    <td data-label="${t("diagnostics.performance.method")}" data-performance-field="method">
                      <code>${sample.usedGetFallback ? t("diagnostics.performance.headToGet") : sample.method}</code>
                    </td>
                    <td data-label="${t("diagnostics.performance.finalURL")}" data-performance-field="url">
                      <code title="${sample.finalURL}">${sample.finalURL}</code>
                      ${sample.error
                        ? html`<small class="diagnostics-performance-sample-error">${sample.error}</small>`
                        : ""}
                    </td>
                  </tr>
                `;
              })}
            </tbody>
          </table>
        </div>
      </section>
    </section>
  `;
}

function performancePanel(state: NetworkProbeState): TrustedHTMLFragment {
  const running = state.busy === "performance";
  const stopping = running && state.performanceCanceling;
  return html`
    <div class="diagnostics-result-stack diagnostics-performance-workspace">
      <section
        class="diagnostics-performance-console"
        aria-labelledby="diagnostics-performance-target-title"
        aria-busy="${running ? "true" : "false"}"
      >
        <header class="diagnostics-performance-console-header">
          <div>
            <h2 id="diagnostics-performance-target-title">
              ${t("diagnostics.performance.targetTitle")}
            </h2>
            <p>${t("performance.controls.targetDescription")}</p>
          </div>
          <div
            class="diagnostics-performance-method"
            title="${t("diagnostics.performance.urlHelp")}"
          >
            ${icon("request", 15)}
            <span>${t("diagnostics.performance.methodLabel")}</span>
            <strong>${t("diagnostics.performance.methodValue")}</strong>
          </div>
        </header>

        <div class="diagnostics-performance-url-row">
          <div class="diagnostics-field diagnostics-performance-url-field">
            <div class="diagnostics-performance-url-header">
              <label for="diagnostics-performance-url">${t("diagnostics.performance.url")}</label>
              <button
                type="button"
                class="button button-ghost button-sm diagnostics-performance-from-request"
                data-diagnostics-action="performance-from-request"
                ${running ? html`disabled` : null}
              >${icon("request", 13)} ${t("performance.controls.fromRequest")}</button>
            </div>
            <input
              id="diagnostics-performance-url"
              type="url"
              value="${state.performanceURL}"
              data-diagnostics-control="performance-url"
              placeholder="https://api.example.test/health"
              aria-describedby="diagnostics-performance-url-help"
              autocomplete="url"
              required
              ${state.busy ? "disabled" : ""}
            />
            <small id="diagnostics-performance-url-help" class="sr-only">
              ${t("diagnostics.performance.urlHelp")}
            </small>
          </div>
          <div class="diagnostics-performance-primary-action">
            ${running
              ? button(
                  stopping
                    ? t("diagnostics.performance.stopping")
                    : t("diagnostics.performance.stop"),
                  "performance-stop",
                  {
                    variant: "secondary",
                    icon: "stop",
                    disabled: stopping,
                  },
                )
              : button(
                  t("diagnostics.performance.run"),
                  "performance-run",
                  {
                    variant: "primary",
                    icon: "play",
                    disabled: Boolean(state.busy),
                  },
                )}
          </div>
        </div>

        <div class="diagnostics-performance-settings">
          <div class="diagnostics-performance-settings-fields">
            <label class="diagnostics-field">
              <span>${t("diagnostics.performance.samples")}</span>
              <span class="diagnostics-performance-unit-input">
                <input
                  type="number"
                  min="${urlPerformanceLimits.minimumSamples}"
                  max="${urlPerformanceLimits.maximumSamples}"
                  step="1"
                  value="${state.performanceSampleCount}"
                  data-diagnostics-control="performance-samples"
                  ${state.busy ? "disabled" : ""}
                />
                <span aria-hidden="true">${t("diagnostics.performance.samplesUnit")}</span>
              </span>
            </label>
            <label class="diagnostics-field">
              <span>${t("diagnostics.performance.timeout")}</span>
              <span class="diagnostics-performance-unit-input">
                <input
                  type="number"
                  min="${urlPerformanceLimits.minimumTimeoutMs}"
                  step="1"
                  value="${state.performanceTimeout}"
                  data-diagnostics-control="performance-timeout"
                  aria-describedby="diagnostics-performance-timeout-unit"
                  ${state.busy ? "disabled" : ""}
                />
                <span aria-hidden="true">ms</span>
                <span id="diagnostics-performance-timeout-unit" class="sr-only">
                  ${t("diagnostics.performance.timeoutUnit")}
                </span>
              </span>
            </label>
          </div>
          <p class="diagnostics-performance-safety">
            ${icon("info", 14)}
            <span>${t("performance.controls.limitHint")}</span>
          </p>
        </div>
        ${performanceControls(state.performanceOptions, state.performanceProfile, state.performanceSampleCount, running)}
        ${running
          ? html`
              <div class="diagnostics-performance-progress" aria-live="polite">
                <div>
                  <span data-performance-phase>${state.performancePhase === "warmup"
                    ? t("performance.controls.warming", { completed: state.performanceWarmupCompleted, total: state.performanceOptions.warmupSamples })
                    : t("diagnostics.performance.progress")}</span>
                  <strong data-performance-progress-label>
                    ${t("diagnostics.performance.progressValue", {
                      completed: state.performanceCompletedSamples,
                      total: state.performanceSampleCount,
                    })}
                  </strong>
                </div>
                <progress
                  data-performance-progress
                  value="${state.performanceCompletedSamples}"
                  max="${state.performanceSampleCount}"
                  aria-label="${t("diagnostics.performance.progress")}">
                </progress>
                <small data-performance-live>${t("performance.controls.live", {
                  active: state.performanceActiveRequests,
                  elapsed: (state.performanceElapsedMs / 1000).toFixed(1),
                })}</small>
              </div>
            `
          : ""}
      </section>
      <div data-performance-results>
        ${state.performanceResult
          ? performanceResult(state.performanceResult, state)
          : html`
              <section class="diagnostics-performance-empty">
                ${emptyToolResult(
                  "activity",
                  t("diagnostics.performance.emptyTitle"),
                  t("diagnostics.performance.emptyDescription"),
                )}
              </section>
            `}
      </div>
      ${renderPerformanceHistory(state.performanceHistory)}
    </div>
  `;
}

function pageMarkup(state: NetworkProbeState): TrustedHTMLFragment {
  const titleID = "performance-title";
  return html`
    <section
      class="tool-page diagnostics-lab performance-lab"
      aria-labelledby="${titleID}"
    >
      ${toolPageHeader({
        id: titleID,
        eyebrow: t("diagnostics.performance.eyebrow"),
        title: t("workspace.performance.label"),
        description: t("performance.controls.workspace"),
        meta: html`
          <strong>${t("diagnostics.performance.benchmarkType")}</strong>
          <span>
            ${state.busy
              ? t("diagnostics.status.busy")
              : t("diagnostics.status.ready")}
          </span>
        `,
      })}
      ${state.busy
        ? html`
            <div
              class="tool-notice tool-notice-row info diagnostics-progress"
              role="status"
              aria-live="polite"
            >
              ${icon("spinner", 14, "spin")}
              <div class="tool-notice-content">
                <strong>${t("diagnostics.status.busy")}</strong>
                <span>${t("diagnostics.status.busyDetail")}</span>
              </div>
            </div>
          `
        : ""}
      <div data-diagnostics-slot="notice">
        ${diagnosticsNotice(state.notice)}
      </div>
      <div
        id="diagnostics-panel-performance"
        role="group"
        aria-labelledby="${titleID}"
        aria-busy="${state.busy ? "true" : "false"}"
      >
        ${performancePanel(state)}
      </div>
    </section>
  `;
}

function asyncInputSignature(state: NetworkProbeState): string {
  return JSON.stringify({
    performanceURL: state.performanceURL,
    performanceTimeout: state.performanceTimeout,
    performanceSampleCount: state.performanceSampleCount,
    performanceOptions: state.performanceOptions,
  });
}

export function mountPerformanceLab(root: HTMLElement): Disposable {
  const lifecycle = new Lifecycle();
  const activityScope = lifecycle.child(
    createWorkspaceActivityScope("performance"),
  );
  const state: NetworkProbeState = {
    busy: "",
    notice: null,
    performanceURL: activeRequest()?.url || "http://localhost:8080/actuator/health",
    performanceTimeout: 5_000,
    performanceSampleCount: 3,
    performanceOptions: { ...defaultPerformanceOptions },
    performanceProfile: "custom",
    performancePhase: "idle",
    performanceWarmupCompleted: 0,
    performanceActiveRequests: 0,
    performanceElapsedMs: 0,
    performanceCompletedSamples: 0,
    performanceCanceling: false,
    performanceStartedAt: "",
    performanceFilter: "all",
    performanceOrder: "original",
    performanceBaseline: null,
    performanceHistory: [],
    performanceResult: null,
  };
  let disposed = false;
  let operationSequence = 0;
  const operationActivities = new Map<
    number,
    ReturnType<typeof activityScope.begin>
  >();
  let performanceRun: PerformanceRunHandle | undefined;
  let performanceUpdateTimer: number | undefined;
  let performanceConfirmationDialog: DialogHandle | undefined;
  let pendingFocus:
    | {
        kind: "control" | "action";
        value: string;
        selection?: {
          start: number | null;
          end: number | null;
          direction: "forward" | "backward" | "none" | null;
        };
      }
    | undefined;

  const render = () => {
    if (disposed) return;
    const active =
      document.activeElement instanceof HTMLElement &&
      root.contains(document.activeElement)
        ? document.activeElement
        : undefined;
    const focusKey = active?.dataset.diagnosticsControl
      ? { kind: "control" as const, value: active.dataset.diagnosticsControl }
      : active?.dataset.diagnosticsAction
        ? { kind: "action" as const, value: active.dataset.diagnosticsAction }
        : undefined;
    if (focusKey) {
      pendingFocus = {
        ...focusKey,
        ...(active instanceof HTMLTextAreaElement ||
        (active instanceof HTMLInputElement &&
          ["text", "search", "url", "tel", "password", "email"].includes(active.type))
          ? {
              selection: {
                start: active.selectionStart,
                end: active.selectionEnd,
                direction: active.selectionDirection,
              },
            }
          : {}),
      };
    }

    setHTML(root, pageMarkup(state));

    const restore = focusKey ? pendingFocus : state.busy ? undefined : pendingFocus;
    if (!restore) return;
    const candidates = root.querySelectorAll<HTMLElement>(
      "[data-diagnostics-control],[data-diagnostics-action]",
    );
    const replacement = [...candidates].find((element) =>
      restore.kind === "control"
        ? element.dataset.diagnosticsControl === restore.value
        : element.dataset.diagnosticsAction === restore.value,
    );
    if (!replacement || replacement.matches(":disabled")) return;
    replacement.focus({ preventScroll: true });
    if (
      restore.selection &&
      (replacement instanceof HTMLInputElement ||
        replacement instanceof HTMLTextAreaElement)
    ) {
      replacement.setSelectionRange(
        restore.selection.start,
        restore.selection.end,
        restore.selection.direction ?? undefined,
      );
    }
    pendingFocus = undefined;
  };

  const cancelActivePerformanceOperation = () => {
    performanceRun?.dispose();
    performanceRun = undefined;
    if (performanceUpdateTimer !== undefined) {
      window.clearTimeout(performanceUpdateTimer);
      performanceUpdateTimer = undefined;
    }
  };

  const invalidatePendingOperation = (): boolean => {
    operationSequence += 1;
    for (const activity of operationActivities.values()) activity.dispose();
    operationActivities.clear();
    cancelActivePerformanceOperation();
    state.performanceCanceling = false;
    state.performanceActiveRequests = 0;
    if (!state.busy) return false;
    state.busy = "";
    state.notice = { tone: "info", text: t("diagnostics.operation.stale") };
    return true;
  };

  const startOperation = (name: string): PendingOperation => {
    operationSequence += 1;
    const operation: PendingOperation = {
      id: operationSequence,
      inputSignature: asyncInputSignature(state),
    };
    state.busy = name;
    operationActivities.set(operation.id, activityScope.begin());
    state.notice = null;
    render();
    return operation;
  };

  const isCurrentOperation = (operation: PendingOperation): boolean =>
    !disposed &&
    operation.id === operationSequence &&
    operation.inputSignature === asyncInputSignature(state);

  const finishOperation = (operation: PendingOperation) => {
    operationActivities.get(operation.id)?.dispose();
    operationActivities.delete(operation.id);
    if (!isCurrentOperation(operation)) return;
    state.busy = "";
    render();
  };

  const showValidationError = (message: string) => {
    state.notice = { tone: "error", text: message };
    render();
  };

  const confirmLargePerformanceRun = async (sampleCount: number): Promise<boolean> => {
    if (sampleCount <= urlPerformanceLimits.largeRunConfirmationSamples) {
      return true;
    }
    const trigger =
      root.querySelector<HTMLElement>('[data-diagnostics-action="performance-run"]') ??
      undefined;
    performanceConfirmationDialog?.dispose();
    const dialog = presentDialog(
      html`
        <div class="dialog-header performance-confirmation-header">
          <span class="dialog-icon" aria-hidden="true">${icon("warning", 17)}</span>
          <div>
            <h2>${t("diagnostics.performance.confirmLargeRun.title")}</h2>
            <p id="performance-large-run-description">
              ${t("diagnostics.performance.confirmLargeRun.description", { count: sampleCount })}
            </p>
          </div>
        </div>
        <div class="performance-confirmation-note">
          ${icon("info", 15)}
          <span>${t("diagnostics.performance.confirmLargeRun.hint")}</span>
        </div>
        <div class="dialog-actions">
          <button type="button" class="button button-secondary button-md" data-dialog-close="cancel" data-performance-confirm-cancel>
            ${t("sidebar.cancel")}
          </button>
          <button type="button" class="button button-primary button-md" data-dialog-close="run" data-performance-confirm-run>
            ${icon("play", 14)}
            ${t("diagnostics.performance.confirmLargeRun.confirm", { count: sampleCount })}
          </button>
        </div>
      `,
      {
        className: "performance-confirmation-dialog",
        trigger,
        initialFocus: "[data-performance-confirm-cancel]",
        describedBy: "performance-large-run-description",
      },
    );
    performanceConfirmationDialog = dialog;
    const choice = await dialog.closed;
    if (performanceConfirmationDialog === dialog) {
      performanceConfirmationDialog = undefined;
    }
    return !disposed && choice === "run";
  };

  const updatePerformanceProgress = () => {
    const progress = optionalElement<HTMLProgressElement>(root, "[data-performance-progress]");
    if (progress) progress.value = state.performanceCompletedSamples;
    const label = optionalElement<HTMLElement>(root, "[data-performance-progress-label]");
    if (label) {
      label.textContent = t("diagnostics.performance.progressValue", {
        completed: state.performanceCompletedSamples,
        total: state.performanceSampleCount,
      });
    }
    const phase = optionalElement<HTMLElement>(root, "[data-performance-phase]");
    if (phase) {
      phase.textContent =
        state.performancePhase === "warmup"
          ? t("performance.controls.warming", {
              completed: state.performanceWarmupCompleted,
              total: state.performanceOptions.warmupSamples,
            })
          : t("diagnostics.performance.progress");
    }
    const live = optionalElement<HTMLElement>(root, "[data-performance-live]");
    if (live) {
      live.textContent = t("performance.controls.live", {
        active: state.performanceActiveRequests,
        elapsed: (state.performanceElapsedMs / 1000).toFixed(1),
      });
    }
  };

  const runURLPerformanceTest = async () => {
    if (state.busy) return;
    let targetURL: string;
    const sampleCount = state.performanceSampleCount;
    const timeoutMs = state.performanceTimeout;
    const options = { ...state.performanceOptions };
    try {
      targetURL = validateURLPerformanceTarget(state.performanceURL, t);
      validateURLPerformanceOptions(sampleCount, timeoutMs, t);
      const issue = validatePerformanceOptions(options);
      if (issue) {
        throw new Error(
          t("performance.controls.validation", {
            field: t(performanceOptionLabels[issue.field]),
            min: issue.min,
            max: issue.max,
          }),
        );
      }
    } catch (error) {
      showValidationError(errorText(error));
      return;
    }
    if (!(await confirmLargePerformanceRun(sampleCount + options.warmupSamples))) return;
    if (disposed || state.busy) return;

    state.performanceResult = null;
    state.performanceCompletedSamples = 0;
    state.performanceWarmupCompleted = 0;
    state.performanceActiveRequests = 0;
    state.performanceElapsedMs = 0;
    state.performanceCanceling = false;
    state.performancePhase = options.warmupSamples ? "warmup" : "running";
    state.performanceFilter = "all";
    state.performanceStartedAt = new Date().toISOString();
    const startedAt = state.performanceStartedAt;
    const operation = startOperation("performance");
    let progressObservedAt = window.performance.now();
    let progressElapsedMs = 0;
    const heartbeat = window.setInterval(() => {
      if (!isCurrentOperation(operation) || state.performancePhase === "warmup") return;
      state.performanceElapsedMs = progressElapsedMs + window.performance.now() - progressObservedAt;
      updatePerformanceProgress();
    }, 500);
    const updateLiveResults = () => {
      performanceUpdateTimer = undefined;
      if (!isCurrentOperation(operation)) return;
      const container = optionalElement<HTMLElement>(root, "[data-performance-results]");
      if (container && state.performanceResult && !container.contains(document.activeElement)) {
        setHTML(container, performanceResult(state.performanceResult, state));
      }
    };
    try {
      const run = runPerformanceTest({
        url: targetURL,
        sampleCount,
        timeoutMs,
        options,
        analyze: (input) => backend.analyzeNetwork(input),
        cancel: (id) => backend.cancelToolOperation(id),
        describeUnexpectedStatus: (expected, actual) =>
          t("performance.controls.unexpectedStatus", { expected, actual }),
        describeFailure: (result) => {
          const failure = resultIssue(result, t, {
            title: "diagnostics.performance.errorTitle",
            message: "diagnostics.performance.failure",
            hint: "diagnostics.performance.errorHint",
          });
          return failure
            ? [...new Set([failure.text, failure.technical].filter(Boolean))].join(" · ")
            : t("diagnostics.performance.sampleFailure");
        },
        onProgress: (progress) => {
          if (!isCurrentOperation(operation)) return;
          state.performanceResult = progress.summary ?? null;
          state.performanceCompletedSamples = progress.completedSamples;
          state.performanceWarmupCompleted = progress.warmupCompleted;
          state.performanceActiveRequests = progress.activeRequests;
          state.performancePhase = progress.phase;
          state.performanceElapsedMs = progress.elapsedTimeMs;
          progressObservedAt = window.performance.now();
          progressElapsedMs = progress.elapsedTimeMs;
          updatePerformanceProgress();
          if (performanceUpdateTimer === undefined) {
            performanceUpdateTimer = window.setTimeout(updateLiveResults, 250);
          }
        },
      });
      performanceRun = run;
      const result = await run.completion;
      if (!isCurrentOperation(operation)) return;
      state.performanceResult = result.summary ?? null;
      state.performanceCompletedSamples = result.completedSamples;
      state.performanceElapsedMs = result.elapsedTimeMs;
      state.performanceActiveRequests = 0;
      if (result.summary) {
        state.performanceHistory = [
          {
            id: `run-${Date.now()}-${operation.id}`,
            startedAt,
            url: targetURL,
            summary: result.summary,
            options,
            sampleCount,
            timeoutMs,
            status: result.status,
          },
          ...state.performanceHistory,
        ].slice(0, 5);
      }
      state.notice =
        result.status === "canceled"
          ? { tone: "info", text: t("diagnostics.performance.canceled") }
          : result.summary?.failedSamples
            ? {
                tone: "info",
                text: t("diagnostics.performance.completedWithErrors", {
                  count: result.completedSamples,
                  failed: result.summary.failedSamples,
                }),
              }
            : {
                tone: "success",
                text: t("diagnostics.performance.success", {
                  count: result.completedSamples,
                }),
              };
    } catch (error) {
      if (isCurrentOperation(operation)) {
        state.notice = bridgeIssue(error, t("diagnostics.performance.failure"), t);
      }
    } finally {
      window.clearInterval(heartbeat);
      if (isCurrentOperation(operation)) {
        performanceRun = undefined;
        state.performanceCanceling = false;
        if (performanceUpdateTimer !== undefined) window.clearTimeout(performanceUpdateTimer);
        performanceUpdateTimer = undefined;
      }
      finishOperation(operation);
    }
  };

  const stopURLPerformanceTest = async () => {
    const run = performanceRun;
    if (state.busy !== "performance" || state.performanceCanceling || !run) return;
    state.performanceCanceling = true;
    state.notice = null;
    render();
    try {
      const accepted = await run.stop();
      if (disposed || performanceRun !== run || state.busy !== "performance") return;
      if (!accepted) {
        state.performanceCanceling = false;
        state.notice = {
          tone: "error",
          title: t("diagnostics.performance.cancelRejectedTitle"),
          text: t("diagnostics.performance.cancelRejectedMessage"),
          hint: t("diagnostics.performance.cancelRejectedHint"),
        };
        render();
      }
    } catch (error) {
      if (disposed || performanceRun !== run || state.busy !== "performance") return;
      state.performanceCanceling = false;
      state.notice = bridgeIssue(error, t("diagnostics.performance.cancelFailure"), t);
      render();
    }
  };

  const exportPerformance = (format: "json" | "csv") => {
    const summary = state.performanceResult;
    if (!summary) return;
    const metadata = { url: state.performanceURL, startedAt: state.performanceStartedAt };
    const contents =
      format === "json"
        ? JSON.stringify(
            {
              ...JSON.parse(performanceExportJSON(summary, state.performanceOptions, metadata)),
              configuration: {
                url: state.performanceURL,
                sampleCount: state.performanceSampleCount,
                timeoutMs: state.performanceTimeout,
                ...state.performanceOptions,
              },
              partial: state.busy === "performance" || summary.completedSamples < state.performanceSampleCount,
            },
            null,
            2,
          )
        : performanceExportCSV(summary);
    const url = URL.createObjectURL(
      new Blob([contents], {
        type: format === "json" ? "application/json;charset=utf-8" : "text/csv;charset=utf-8",
      }),
    );
    const link = document.createElement("a");
    link.href = url;
    link.download = `validex-performance-${new Date().toISOString().replace(/[:.]/g, "-")}.${format}`;
    document.body.append(link);
    link.click();
    link.remove();
    window.setTimeout(() => URL.revokeObjectURL(url), 1000);
    state.notice = { tone: "success", text: t("performance.controls.downloaded") };
    render();
  };

  const copyPerformanceSummary = async () => {
    if (!state.performanceResult) return;
    const copied = await copyText(
      performanceSummaryText(state.performanceResult, state.performanceOptions, {
        url: state.performanceURL,
        startedAt: state.performanceStartedAt,
      }),
    );
    if (disposed) return;
    state.notice = {
      tone: copied ? "success" : "error",
      text: t(copied ? "performance.controls.copied" : "performance.controls.copyFailed"),
    };
    render();
  };

  const clearPerformanceInputResult = (): boolean => {
    const changed = Boolean(
      state.performanceResult ||
        state.performanceCompletedSamples ||
        state.notice ||
        state.busy,
    );
    state.performanceResult = null;
    state.performanceCompletedSamples = 0;
    state.notice = null;
    return invalidatePendingOperation() || changed;
  };

  const handleControl = (event: Event) => {
    const element = event.target;
    if (
      !(
        element instanceof HTMLInputElement ||
        element instanceof HTMLTextAreaElement ||
        element instanceof HTMLSelectElement
      )
    ) {
      return;
    }
    const control = element.dataset.diagnosticsControl;
    if (!control) return;
    let shouldRender = false;

    if (control.startsWith("performance-option-")) {
      if (state.busy) return;
      const key = control.slice("performance-option-".length) as keyof PerformanceOptions;
      if (!Object.prototype.hasOwnProperty.call(performanceOptionLabels, key)) return;
      state.performanceOptions = { ...state.performanceOptions, [key]: Number(element.value) };
      state.performanceProfile = "custom";
      if (key !== "p95TargetMs" && key !== "errorBudgetPercent") clearPerformanceInputResult();
      if (event.type === "change") render();
      return;
    }

    switch (control) {
      case "performance-url":
        if (state.busy) return;
        state.performanceURL = element.value;
        shouldRender = clearPerformanceInputResult();
        break;
      case "performance-timeout": {
        if (state.busy) return;
        const timeout = Number(element.value);
        state.performanceTimeout = Number.isFinite(timeout) ? timeout : 0;
        state.performanceProfile = "custom";
        shouldRender = clearPerformanceInputResult() || event.type === "change";
        break;
      }
      case "performance-samples": {
        if (state.busy) return;
        const samples = Number(element.value);
        state.performanceSampleCount = Number.isFinite(samples) ? samples : 0;
        state.performanceProfile = "custom";
        shouldRender = clearPerformanceInputResult() || event.type === "change";
        break;
      }
      case "performance-filter":
        if (["all", "errors", "slow"].includes(element.value)) {
          state.performanceFilter = element.value as PerformanceSampleFilter;
          shouldRender = true;
        }
        break;
      case "performance-order":
        if (["original", "slowest", "fastest"].includes(element.value)) {
          state.performanceOrder = element.value as PerformanceSampleOrder;
          shouldRender = true;
        }
        break;
    }
    if (shouldRender) render();
  };

  lifecycle.listen(root, "input", handleControl);
  lifecycle.listen(root, "change", handleControl);

  delegate(lifecycle, root, "click", "[data-performance-history]", (_event, element) => {
    if (state.busy) return;
    const run = state.performanceHistory.find(
      (entry) => entry.id === element.dataset.performanceHistory,
    );
    if (!run) return;
    state.performanceURL = run.url;
    state.performanceStartedAt = run.startedAt;
    state.performanceTimeout = run.timeoutMs;
    state.performanceSampleCount = run.sampleCount;
    state.performanceOptions = { ...run.options };
    state.performanceProfile = "custom";
    state.performanceResult = run.summary;
    state.performanceCompletedSamples = run.summary.completedSamples;
    state.performanceElapsedMs = run.summary.elapsedTimeMs ?? 0;
    state.performanceFilter = "all";
    state.performanceOrder = "original";
    state.notice = { tone: "info", text: t("performance.controls.loadedRun") };
    render();
  });

  lifecycle.listen(root, "click", (event) => {
    const element = eventElement<HTMLElement>(event, "[data-diagnostics-action]");
    const action = element?.dataset.diagnosticsAction;
    switch (action) {
      case "performance-run":
        void runURLPerformanceTest();
        break;
      case "performance-stop":
        void stopURLPerformanceTest();
        break;
      case "performance-profile": {
        if (state.busy) break;
        const preset = performancePresets.find(
          (item) => item.id === element?.dataset.performanceProfile,
        );
        if (!preset) break;
        clearPerformanceInputResult();
        state.performanceProfile = preset.id;
        state.performanceSampleCount = preset.sampleCount;
        state.performanceTimeout = preset.timeoutMs;
        state.performanceOptions = { ...preset.options };
        render();
        break;
      }
      case "performance-from-request": {
        if (state.busy) break;
        const url = activeRequest()?.url;
        if (!url?.trim()) {
          showValidationError(t("performance.controls.noRequest"));
          break;
        }
        clearPerformanceInputResult();
        state.performanceURL = url;
        render();
        break;
      }
      case "performance-baseline":
        if (state.performanceResult) {
          state.performanceBaseline = state.performanceResult;
          state.notice = { tone: "success", text: t("performance.controls.savedBaseline") };
          render();
        }
        break;
      case "performance-clear-baseline":
        state.performanceBaseline = null;
        state.notice = { tone: "info", text: t("performance.controls.clearedBaseline") };
        render();
        break;
      case "performance-clear-history":
        state.performanceHistory = [];
        state.notice = { tone: "info", text: t("perfLab.historyCleared") };
        render();
        break;
      case "performance-export-json":
        exportPerformance("json");
        break;
      case "performance-export-csv":
        exportPerformance("csv");
        break;
      case "performance-copy-summary":
        void copyPerformanceSummary();
        break;
    }
  });

  lifecycle.add(
    subscribeLocale(() => {
      const stale = invalidatePendingOperation();
      if (!stale) state.notice = null;
      render();
    }),
  );
  lifecycle.add(
    subscribeWhenWorkspaceActive("performance", () => {
      render();
    }),
  );
  lifecycle.add(() => {
    for (const activity of operationActivities.values()) activity.dispose();
    operationActivities.clear();
    performanceConfirmationDialog?.dispose();
    performanceConfirmationDialog = undefined;
    cancelActivePerformanceOperation();
    disposed = true;
    operationSequence += 1;
    root.replaceChildren();
  });

  render();
  return lifecycle;
}
