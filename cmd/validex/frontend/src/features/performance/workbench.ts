import { methodAllowsBody } from "../../lib/http.js";
import type { CollectionAssertion, SavedRequestRecord } from "../../lib/types.js";
import { parseCurlBash } from "../requests/model/curlImport.js";
import {
  defaultPerformancePlan,
  performancePlanVersion,
  type PerformanceExtractor,
  type PerformanceHeader,
  type PerformanceHistogramBucket,
  type PerformancePlan,
  type PerformanceReport,
  type PerformanceSample,
  type PerformanceSnapshot,
  type PerformanceStage,
  type PerformanceStep,
} from "./engine.js";

export type LoadProfileID =
  | "smoke"
  | "load"
  | "stress"
  | "spike"
  | "rps"
  | "breakpoint";

export interface LoadProfilePreset {
  id: LoadProfileID;
  labelEn: string;
  labelTr: string;
  summaryEn: string;
  summaryTr: string;
  stages: PerformanceStage[];
}

export const LOAD_PROFILE_PRESETS: readonly LoadProfilePreset[] = [
  {
    id: "smoke",
    labelEn: "Smoke",
    labelTr: "Smoke (Hızlı Kontrol)",
    summaryEn: "1 VU · 10s sanity check",
    summaryTr: "1 VU · 10sn hızlı doğrulama",
    stages: [
      { name: "smoke", model: "constant-vus", durationMs: 10_000, vus: 1 },
    ],
  },
  {
    id: "load",
    labelEn: "Steady Load",
    labelTr: "Sabit Yük (Load)",
    summaryEn: "Ramp 1→10 VUs · Hold 30s · Cool",
    summaryTr: "1→10 VU rampa · 30sn sabit · iniş",
    stages: [
      { name: "ramp-up", model: "ramping-vus", durationMs: 10_000, startVUs: 1, targetVUs: 10 },
      { name: "steady", model: "constant-vus", durationMs: 30_000, vus: 10 },
      { name: "cool-down", model: "ramping-vus", durationMs: 5_000, startVUs: 10, targetVUs: 0 },
    ],
  },
  {
    id: "stress",
    labelEn: "Stress",
    labelTr: "Stres (Kademeli Artış)",
    summaryEn: "5→25→50→0 VUs · 65s",
    summaryTr: "5→25→50→0 VU kademeli · 65sn",
    stages: [
      { name: "warm", model: "ramping-vus", durationMs: 10_000, startVUs: 1, targetVUs: 5 },
      { name: "elevated", model: "ramping-vus", durationMs: 20_000, startVUs: 5, targetVUs: 25 },
      { name: "peak-stress", model: "ramping-vus", durationMs: 25_000, startVUs: 25, targetVUs: 50 },
      { name: "recovery", model: "ramping-vus", durationMs: 10_000, startVUs: 50, targetVUs: 0 },
    ],
  },
  {
    id: "spike",
    labelEn: "Spike",
    labelTr: "Ani Patlama (Spike)",
    summaryEn: "3→40→3 VUs burst test",
    summaryTr: "3→40→3 VU ani trafik testi",
    stages: [
      { name: "baseline", model: "constant-vus", durationMs: 10_000, vus: 3 },
      { name: "spike", model: "ramping-vus", durationMs: 5_000, startVUs: 3, targetVUs: 40 },
      { name: "hold-spike", model: "constant-vus", durationMs: 15_000, vus: 40 },
      { name: "recover", model: "ramping-vus", durationMs: 10_000, startVUs: 40, targetVUs: 3 },
    ],
  },
  {
    id: "rps",
    labelEn: "Constant RPS",
    labelTr: "Sabit RPS (Arrival Rate)",
    summaryEn: "25 req/s · max 50 VUs · 30s",
    summaryTr: "25 istek/sn · maks 50 VU · 30sn",
    stages: [
      {
        name: "constant-rps",
        model: "constant-arrival-rate",
        durationMs: 30_000,
        ratePerSecond: 25,
        maxVUs: 50,
      },
    ],
  },
  {
    id: "breakpoint",
    labelEn: "Breakpoint",
    labelTr: "Kırılma Noktası (Breakpoint)",
    summaryEn: "5→100 req/s open-model ramp",
    summaryTr: "5→100 istek/sn kapasite tespiti",
    stages: [
      {
        name: "breakpoint-ramp",
        model: "ramping-arrival-rate",
        durationMs: 60_000,
        startRatePerSecond: 5,
        targetRatePerSecond: 100,
        maxVUs: 100,
      },
    ],
  },
];

export function applyLoadProfile(
  plan: PerformancePlan,
  profileId: LoadProfileID,
): PerformancePlan {
  const preset = LOAD_PROFILE_PRESETS.find((item) => item.id === profileId);
  if (!preset) return plan;
  const next = structuredClone(plan);
  next.workload = {
    stages: preset.stages.map((stage) => ({ ...stage })),
  };
  return next;
}

export function formatHeadersText(headers: PerformanceHeader[] | undefined): string {
  return (headers ?? [])
    .filter((header) => header.name.trim())
    .map((header) => `${header.name}: ${header.value}`)
    .join("\n");
}

export function parseHeadersText(text: string): PerformanceHeader[] {
  const result: PerformanceHeader[] = [];
  for (const rawLine of text.split(/\r?\n/)) {
    const line = rawLine.trim();
    if (!line || line.startsWith("#")) continue;
    const colon = line.indexOf(":");
    if (colon <= 0) continue;
    const name = line.slice(0, colon).trim();
    const value = line.slice(colon + 1).trim();
    if (name) result.push({ name, value });
  }
  return result;
}

export function formatVariablesText(variables: Record<string, string> | undefined): string {
  return Object.entries(variables ?? {})
    .map(([key, value]) => `${key}=${value}`)
    .join("\n");
}

export function parseVariablesText(text: string): Record<string, string> {
  const result: Record<string, string> = {};
  for (const rawLine of text.split(/\r?\n/)) {
    const line = rawLine.trim();
    if (!line || line.startsWith("#")) continue;
    const eq = line.indexOf("=");
    if (eq <= 0) continue;
    const key = line.slice(0, eq).trim();
    const value = line.slice(eq + 1).trim();
    if (/^[A-Za-z_][A-Za-z0-9_.-]*$/.test(key)) {
      result[key] = value;
    }
  }
  return result;
}

function splitCSVLine(line: string): string[] {
  const cells: string[] = [];
  let current = "";
  let inQuotes = false;
  for (let i = 0; i < line.length; i += 1) {
    const ch = line[i];
    if (inQuotes) {
      if (ch === '"') {
        if (line[i + 1] === '"') {
          current += '"';
          i += 1;
        } else {
          inQuotes = false;
        }
      } else {
        current += ch;
      }
    } else if (ch === '"') {
      inQuotes = true;
    } else if (ch === ",") {
      cells.push(current.trim());
      current = "";
    } else {
      current += ch;
    }
  }
  cells.push(current.trim());
  return cells;
}

export function parseDataFeederText(
  raw: string,
  mode: "sequential" | "random" = "sequential",
): { feeder?: PerformancePlan["dataFeeder"]; error?: string; columns: string[] } {
  const trimmed = raw.trim();
  if (!trimmed) return { feeder: undefined, columns: [] };

  if (trimmed.startsWith("[")) {
    try {
      const parsed: unknown = JSON.parse(trimmed);
      if (!Array.isArray(parsed) || parsed.length === 0) {
        return { error: "JSON data feeder must be a non-empty array of objects.", columns: [] };
      }
      const rows: Array<Record<string, string>> = [];
      const columns = new Set<string>();
      for (const item of parsed) {
        if (!item || typeof item !== "object" || Array.isArray(item)) {
          return { error: "Every JSON data feeder item must be an object.", columns: [] };
        }
        const row: Record<string, string> = {};
        for (const [key, value] of Object.entries(item as Record<string, unknown>)) {
          const cleanKey = key.trim();
          if (!cleanKey) continue;
          columns.add(cleanKey);
          row[cleanKey] = value === null || value === undefined ? "" : String(value);
        }
        rows.push(row);
      }
      return {
        feeder: { mode, rows },
        columns: [...columns],
      };
    } catch (error) {
      return {
        error: error instanceof Error ? error.message : "Invalid JSON array.",
        columns: [],
      };
    }
  }

  const lines = trimmed
    .split(/\r?\n/)
    .map((line) => line.trim())
    .filter((line) => line.length > 0);
  if (lines.length < 2) {
    return {
      error: "CSV data feeder needs a header row and at least one data row.",
      columns: [],
    };
  }
  const headers = splitCSVLine(lines[0]).map((h) => h.trim()).filter(Boolean);
  if (headers.length === 0) {
    return { error: "CSV header row is empty.", columns: [] };
  }
  for (const header of headers) {
    if (!/^[A-Za-z_][A-Za-z0-9_.-]*$/.test(header)) {
      return {
        error: `Invalid variable column name "${header}". Use letters, numbers, "_", "-", or ".".`,
        columns: [],
      };
    }
  }
  const rows: Array<Record<string, string>> = [];
  for (let i = 1; i < lines.length; i += 1) {
    const cells = splitCSVLine(lines[i]);
    const row: Record<string, string> = {};
    headers.forEach((header, idx) => {
      row[header] = cells[idx] ?? "";
    });
    rows.push(row);
  }
  return {
    feeder: { mode, rows },
    columns: headers,
  };
}

export function formatDataFeederCSV(feeder: PerformancePlan["dataFeeder"]): string {
  if (!feeder || feeder.rows.length === 0) return "";
  const columns: string[] = [];
  for (const row of feeder.rows) {
    for (const key of Object.keys(row)) {
      if (!columns.includes(key)) columns.push(key);
    }
  }
  if (columns.length === 0) return "";
  const escapeCell = (value: string) =>
    /[",\n\r]/.test(value) ? `"${value.replaceAll('"', '""')}"` : value;
  const lines = [columns.map(escapeCell).join(",")];
  for (const row of feeder.rows) {
    lines.push(columns.map((col) => escapeCell(row[col] ?? "")).join(","));
  }
  return lines.join("\n");
}


function sanitizeStepID(name: string, index: number, used: Set<string>): string {
  const base =
    name
      .toLowerCase()
      .replace(/[^a-z0-9]+/g, "-")
      .replace(/^-|-$/g, "")
      .slice(0, 48) || `step-${index + 1}`;
  let candidate = base;
  let counter = 2;
  while (used.has(candidate)) {
    candidate = `${base}-${counter}`;
    counter += 1;
  }
  used.add(candidate);
  return candidate;
}

export function performancePlanFromCollection(
  collectionName: string,
  requests: readonly SavedRequestRecord[],
  variables: Record<string, string> = {},
): PerformancePlan {
  const plan = defaultPerformancePlan();
  plan.name = `${collectionName || "Collection"} load test`;
  plan.variables = { ...variables };
  const used = new Set<string>();
  const steps: PerformanceStep[] = requests
    .filter((req) => req.url.trim().length > 0 && !req.literalValues)
    .map((req, index) => {
      const id = sanitizeStepID(req.name || `step-${index + 1}`, index, used);
      const headers: PerformanceHeader[] = (req.headers ?? [])
        .filter((h) => h.enabled && h.key.trim())
        .map((h) => ({ name: h.key.trim(), value: h.value }));
      const assertions: CollectionAssertion[] =
        req.assertions && req.assertions.length > 0
          ? req.assertions.map((a) => ({ ...a }))
          : [{ target: "status", operator: "less_than", expected: 400 }];
      return {
        id,
        name: req.name || `Step ${index + 1}`,
        request: {
          method: req.method || "GET",
          url: req.url,
          headers,
          body: methodAllowsBody(req.method || "GET") ? req.body : "",
          timeoutMs: 30_000,
          insecureSkipVerify: Boolean(req.insecureSkipVerify),
        },
        assertions,
      };
    });
  if (steps.length > 0) {
    plan.scenario.steps = steps;
  }
  return plan;
}

export function createEmptyStep(existingSteps: readonly PerformanceStep[]): PerformanceStep {
  const used = new Set(existingSteps.map((s) => s.id));
  const id = sanitizeStepID(`step-${existingSteps.length + 1}`, existingSteps.length, used);
  const previousUrl = existingSteps.at(-1)?.request.url || "http://localhost:8080/health";
  return {
    id,
    name: `Step ${existingSteps.length + 1}`,
    request: {
      method: "GET",
      url: previousUrl,
      timeoutMs: 30_000,
    },
    assertions: [{ target: "status", operator: "less_than", expected: 400 }],
  };
}

export function createDefaultExtractor(): PerformanceExtractor {
  return {
    name: "token",
    source: "json_path",
    path: "$.token",
    required: true,
    overwrite: true,
  };
}

export interface DiagnosticFinding {
  severity: "critical" | "warning" | "info" | "ok";
  titleEn: string;
  titleTr: string;
  detailEn: string;
  detailTr: string;
}

export interface ApdexResult {
  score: number | null;
  thresholdMs: number;
  satisfied: number;
  tolerating: number;
  frustrated: number;
  total: number;
}

export function computeEngineApdex(
  snapshot: PerformanceSnapshot,
  thresholdMs: number,
): ApdexResult {
  const T = Math.max(1, thresholdMs || 500);
  const buckets = snapshot.metrics.requests.latency.success.buckets;
  const failed = snapshot.metrics.requests.failed;
  const totalRequests = snapshot.metrics.requests.requests;
  if (totalRequests === 0) {
    return { score: null, thresholdMs: T, satisfied: 0, tolerating: 0, frustrated: 0, total: 0 };
  }
  if (buckets && buckets.length > 0) {
    let satisfied = 0;
    let tolerating = 0;
    let frustratedSuccess = 0;
    for (const bucket of buckets) {
      if (bucket.upperBoundMs <= T) satisfied += bucket.count;
      else if (bucket.upperBoundMs <= 4 * T) tolerating += bucket.count;
      else frustratedSuccess += bucket.count;
    }
    const frustrated = frustratedSuccess + failed;
    const total = satisfied + tolerating + frustrated;
    const score = total > 0 ? (satisfied + tolerating * 0.5) / total : null;
    return { score, thresholdMs: T, satisfied, tolerating, frustrated, total };
  }
  // Fallback using samples when histogram buckets are omitted
  const samples = snapshot.samples ?? [];
  if (samples.length === 0) {
    return { score: null, thresholdMs: T, satisfied: 0, tolerating: 0, frustrated: 0, total: 0 };
  }
  let satisfied = 0;
  let tolerating = 0;
  let frustrated = 0;
  for (const sample of samples) {
    if (!sample.success) frustrated += 1;
    else if (sample.durationMs <= T) satisfied += 1;
    else if (sample.durationMs <= 4 * T) tolerating += 1;
    else frustrated += 1;
  }
  const total = satisfied + tolerating + frustrated;
  return {
    score: total > 0 ? (satisfied + tolerating * 0.5) / total : null,
    thresholdMs: T,
    satisfied,
    tolerating,
    frustrated,
    total,
  };
}

export function diagnosePerformanceRun(snapshot: PerformanceSnapshot): DiagnosticFinding[] {
  const findings: DiagnosticFinding[] = [];
  const metrics = snapshot.metrics;
  const reqs = metrics.requests;
  const total = reqs.requests;
  if (total === 0) return findings;

  const p50 = reqs.latency.all.p50Ms;
  const p95 = reqs.latency.all.p95Ms;
  const p99 = reqs.latency.all.p99Ms;
  const errRate = reqs.failed / total;

  // 1. Generator saturation
  if (metrics.droppedIterations > 0 || metrics.schedulingDelay.p95Ms >= 50) {
    findings.push({
      severity: "critical",
      titleEn: "Load Generator Saturation",
      titleTr: "Yük Üretici Doygunluğu",
      detailEn: `${metrics.droppedIterations} dropped iterations · scheduling delay P95 is ${metrics.schedulingDelay.p95Ms.toFixed(1)} ms. Increase maxVUs or lower arrival rate.`,
      detailTr: `${metrics.droppedIterations} düşen iterasyon · zamanlama gecikmesi P95 ${metrics.schedulingDelay.p95Ms.toFixed(1)} ms. maxVUs değerini artırın veya hedef RPS'i düşürün.`,
    });
  }

  // 2. Rate limiting / 429 or 503 backpressure
  const count429 = metrics.byStatus?.["429"]?.requests ?? 0;
  const count503 = metrics.byStatus?.["503"]?.requests ?? 0;
  if (count429 > 0) {
    findings.push({
      severity: "warning",
      titleEn: `Rate Limiting Triggered (${count429}× HTTP 429)`,
      titleTr: `Rate Limit Tetiklendi (${count429}× HTTP 429)`,
      detailEn: `${((count429 / total) * 100).toFixed(1)}% of requests were throttled with HTTP 429 Too Many Requests.`,
      detailTr: `İsteklerin %${((count429 / total) * 100).toFixed(1)} kadarı HTTP 429 ile sınırlandırıldı.`,
    });
  }
  if (count503 > 0) {
    findings.push({
      severity: "critical",
      titleEn: `Service Backpressure (${count503}× HTTP 503)`,
      titleTr: `Servis Aşırı Yükü (${count503}× HTTP 503)`,
      detailEn: `${((count503 / total) * 100).toFixed(1)}% of requests returned 503 Service Unavailable — thread pool or upstream saturation.`,
      detailTr: `İsteklerin %${((count503 / total) * 100).toFixed(1)} kadarı 503 döndü — thread havuzu veya upstream doygunluğu.`,
    });
  }

  // 3. Error rate alert + top error
  if (errRate >= 0.05) {
    const topErr = Object.entries(metrics.byError ?? {}).sort(
      (a, b) => b[1].requests - a[1].requests,
    )[0];
    findings.push({
      severity: "critical",
      titleEn: `High Error Rate (${(errRate * 100).toFixed(1)}%)`,
      titleTr: `Yüksek Hata Oranı (%${(errRate * 100).toFixed(1)})`,
      detailEn: topErr
        ? `${reqs.failed} of ${total} requests failed. Dominant cause: ${topErr[0]} (${topErr[1].requests}×).`
        : `${reqs.failed} of ${total} requests failed during the run.`,
      detailTr: topErr
        ? `${total} isteğin ${reqs.failed} adedi başarısız oldu. Baskın neden: ${topErr[0]} (${topErr[1].requests}×).`
        : `Koşum sırasında ${total} isteğin ${reqs.failed} adedi başarısız oldu.`,
    });
  }

  // 4. Phase bottleneck attribution (TTFB vs Connect/TLS vs Download)
  if (p95 > 1) {
    const ttfbShare = metrics.timings.ttfb.p95Ms / p95;
    const handshakeShare =
      (metrics.timings.connect.p95Ms + metrics.timings.tls.p95Ms) / p95;
    const downloadShare = metrics.timings.download.p95Ms / p95;

    if (ttfbShare >= 0.65 && metrics.timings.ttfb.p95Ms >= 30) {
      findings.push({
        severity: "info",
        titleEn: `Backend Compute / DB Bottleneck (TTFB ${Math.min(100, Math.round(ttfbShare * 100))}% of P95)`,
        titleTr: `Sunucu / DB Darboğazı (TTFB, P95'in %${Math.min(100, Math.round(ttfbShare * 100))}'i)`,
        detailEn: `TTFB P95 is ${metrics.timings.ttfb.p95Ms.toFixed(1)} ms out of ${p95.toFixed(1)} ms total. Optimize SQL queries, caching, or upstream calls.`,
        detailTr: `Toplam ${p95.toFixed(1)} ms P95 süresinin ${metrics.timings.ttfb.p95Ms.toFixed(1)} ms'i TTFB'de harcanıyor. Sorgu, cache veya upstream çağrılarını inceleyin.`,
      });
    } else if (handshakeShare >= 0.3 && metrics.timings.connect.p95Ms + metrics.timings.tls.p95Ms >= 20) {
      findings.push({
        severity: "warning",
        titleEn: "Connection / TLS Overhead",
        titleTr: "Bağlantı / TLS El Sıkışma Yükü",
        detailEn: `TCP connect + TLS accounts for ${Math.min(100, Math.round(handshakeShare * 100))}% of P95 (${reqs.reusedConnections}/${reqs.wireRequests} reused). Verify keep-alive pooling.`,
        detailTr: `TCP + TLS süresi P95'in %${Math.min(100, Math.round(handshakeShare * 100))}'ini oluşturuyor (${reqs.reusedConnections}/${reqs.wireRequests} yeniden kullanım). Keep-Alive havuzunu kontrol edin.`,
      });
    } else if (downloadShare >= 0.4 && metrics.timings.download.p95Ms >= 30) {
      findings.push({
        severity: "info",
        titleEn: "Large Payload Transfer Bottleneck",
        titleTr: "Büyük Yanıt Gövdesi (Download) Yükü",
        detailEn: `Response download takes ${Math.min(100, Math.round(downloadShare * 100))}% of P95. Consider gzip/brotli compression or pagination.`,
        detailTr: `Yanıt indirme süresi P95'in %${Math.min(100, Math.round(downloadShare * 100))}'ini alıyor. Sıkıştırma veya sayfalama değerlendirin.`,
      });
    }
  }

  // 5. Tail latency amplification (P99 vs P50)
  if (p99 >= 80 && p99 / Math.max(p50, 1) >= 4) {
    const ratio = (p99 / Math.max(p50, 1)).toFixed(1);
    findings.push({
      severity: "warning",
      titleEn: `Tail Latency Amplification (${ratio}× P99/P50)`,
      titleTr: `Kuyruk Gecikme Sapması (${ratio}× P99/P50)`,
      detailEn: `Median is ${p50.toFixed(1)} ms but P99 spikes to ${p99.toFixed(1)} ms — typical of GC pauses, lock contention, or cold cache paths.`,
      detailTr: `Medyan ${p50.toFixed(1)} ms iken P99 ${p99.toFixed(1)} ms'e fırlıyor — GC duraklaması, kilit çekişmesi veya cache miss belirtisi.`,
    });
  }

  // 6. Latency degradation over time (first half vs second half of buckets)
  const buckets = snapshot.buckets ?? [];
  if (buckets.length >= 6) {
    const mid = Math.floor(buckets.length / 2);
    const avgP95 = (slice: typeof buckets) => {
      const valid = slice.filter((b) => b.requests.requests > 0);
      if (valid.length === 0) return 0;
      return valid.reduce((acc, b) => acc + b.requests.latency.all.p95Ms, 0) / valid.length;
    };
    const early = avgP95(buckets.slice(0, mid));
    const late = avgP95(buckets.slice(mid));
    if (early > 5 && late / early >= 1.8) {
      findings.push({
        severity: "warning",
        titleEn: `Progressive Latency Drift (+${Math.round((late / early - 1) * 100)}%)`,
        titleTr: `Zamanla Gecikme Artışı (+%${Math.round((late / early - 1) * 100)})`,
        detailEn: `Average P95 grew from ${early.toFixed(1)} ms in the first half to ${late.toFixed(1)} ms in the second half — check memory/connection leaks or queue buildup.`,
        detailTr: `Ortalama P95 ilk yarıda ${early.toFixed(1)} ms iken ikinci yarıda ${late.toFixed(1)} ms'e yükseldi — kuyruk birikimi veya kaynak sızıntısı olabilir.`,
      });
    }
  }

  if (findings.length === 0) {
    findings.push({
      severity: "ok",
      titleEn: "Healthy Load Profile",
      titleTr: "Sağlıklı Performans Profili",
      detailEn: `0 dropped iterations, ${(errRate * 100).toFixed(2)}% error rate, stable tail latency (P50 ${p50.toFixed(1)} ms / P95 ${p95.toFixed(1)} ms / P99 ${p99.toFixed(1)} ms).`,
      detailTr: `0 düşen iterasyon, %${(errRate * 100).toFixed(2)} hata oranı, kararlı gecikme dağılımı (P50 ${p50.toFixed(1)} ms / P95 ${p95.toFixed(1)} ms / P99 ${p99.toFixed(1)} ms).`,
    });
  }

  return findings;
}

export interface MergedHistogramBin {
  label: string;
  count: number;
  percent: number;
}

export function condenseHistogramBuckets(
  buckets: readonly PerformanceHistogramBucket[] | undefined,
  maxBins = 12,
): MergedHistogramBin[] {
  if (!buckets || buckets.length === 0) return [];
  const total = buckets.reduce((sum, b) => sum + b.count, 0);
  if (total === 0) return [];
  const groupSize = Math.max(1, Math.ceil(buckets.length / maxBins));
  const result: MergedHistogramBin[] = [];
  let prevUpper = 0;
  for (let i = 0; i < buckets.length; i += groupSize) {
    const slice = buckets.slice(i, i + groupSize);
    const count = slice.reduce((sum, b) => sum + b.count, 0);
    const upper = slice[slice.length - 1].upperBoundMs;
    const fmt = (ms: number) => (ms >= 1000 ? `${(ms / 1000).toFixed(2)}s` : `${ms < 10 ? ms.toFixed(1) : Math.round(ms)}ms`);
    result.push({
      label: `${fmt(prevUpper)}–${fmt(upper)}`,
      count,
      percent: (count / total) * 100,
    });
    prevUpper = upper;
  }
  return result;
}

export function generateK6Script(plan: PerformancePlan): string {
  const lines: string[] = [];
  lines.push(`// Generated by Validex Performance Lab (Plan v${performancePlanVersion})`);
  lines.push(`import http from "k6/http";`);
  lines.push(`import { check, sleep } from "k6";`);
  const hasFeeder = Boolean(plan.dataFeeder && plan.dataFeeder.rows.length > 0);
  if (hasFeeder) {
    lines.push(`import { SharedArray } from "k6/data";`);
  }
  lines.push("");

  if (hasFeeder) {
    lines.push(`const feederRows = new SharedArray("feeder", () => ${JSON.stringify(plan.dataFeeder!.rows, null, 2)});`);
    lines.push("");
  }

  const vars = plan.variables ?? {};
  lines.push(`const baseVars = ${JSON.stringify(vars, null, 2)};`);
  lines.push("");
  lines.push(`function renderTemplate(str, vars) {`);
  lines.push(`  return String(str || "").replace(/\\{\\{\\s*([^}]+?)\\s*\\}\\}/g, (_, k) => (vars[k] !== undefined ? String(vars[k]) : ""));`);
  lines.push(`}`);
  lines.push("");

  // Map stages into k6 scenarios/options
  const thresholds: Record<string, string[]> = {};
  for (const th of plan.thresholds ?? []) {
    const opMap = { lt: "<", lte: "<=", gt: ">", gte: ">=", eq: "==" };
    const op = opMap[th.operator] ?? "<=";
    if (th.metric === "latency_p95_ms") {
      (thresholds["http_req_duration"] ??= []).push(`p(95)${op}${th.value}`);
    } else if (th.metric === "latency_p99_ms") {
      (thresholds["http_req_duration"] ??= []).push(`p(99)${op}${th.value}`);
    } else if (th.metric === "latency_p50_ms") {
      (thresholds["http_req_duration"] ??= []).push(`med${op}${th.value}`);
    } else if (th.metric === "error_rate") {
      (thresholds["http_req_failed"] ??= []).push(`rate${op}${th.value}`);
    }
  }

  const first = plan.workload.stages[0];
  const isArrival =
    first?.model === "constant-arrival-rate" || first?.model === "ramping-arrival-rate";
  const options: Record<string, unknown> = { thresholds };
  if (isArrival) {
    options.scenarios = {
      default: {
        executor: first.model === "ramping-arrival-rate" ? "ramping-arrival-rate" : "constant-arrival-rate",
        preAllocatedVUs: Math.min(first.maxVUs ?? 10, 10),
        maxVUs: first.maxVUs ?? 20,
        ...(first.model === "constant-arrival-rate"
          ? {
              rate: Math.max(1, Math.round(first.ratePerSecond ?? 10)),
              timeUnit: "1s",
              duration: `${Math.max(1, Math.round((first.durationMs ?? 30_000) / 1000))}s`,
            }
          : {
              startRate: Math.max(0, Math.round(first.startRatePerSecond ?? 1)),
              timeUnit: "1s",
              stages: plan.workload.stages.map((s) => ({
                duration: `${Math.max(1, Math.round((s.durationMs ?? 15_000) / 1000))}s`,
                target: Math.max(0, Math.round(s.targetRatePerSecond ?? s.ratePerSecond ?? 10)),
              })),
            }),
      },
    };
  } else {
    options.stages = plan.workload.stages.map((s) => ({
      duration: `${Math.max(1, Math.round((s.durationMs ?? 30_000) / 1000))}s`,
      target: s.targetVUs ?? s.vus ?? 5,
    }));
  }
  if (plan.scenario.steps.some((step) => step.request.insecureSkipVerify)) {
    options.insecureSkipTLSVerify = true;
  }

  lines.push(`export const options = ${JSON.stringify(options, null, 2)};`);
  lines.push("");
  lines.push(`export default function () {`);
  lines.push(`  const vars = { ...baseVars };`);
  if (hasFeeder) {
    if (plan.dataFeeder?.mode === "random") {
      lines.push(`  Object.assign(vars, feederRows[Math.floor(Math.random() * feederRows.length)]);`);
    } else {
      lines.push(`  Object.assign(vars, feederRows[(__ITER + __VU - 1) % feederRows.length]);`);
    }
  }

  plan.scenario.steps.forEach((step, idx) => {
    const varName = `res${idx + 1}`;
    const headersObj: Record<string, string> = {};
    for (const h of step.request.headers ?? []) {
      headersObj[h.name] = h.value;
    }
    lines.push("");
    lines.push(`  // Step ${idx + 1}: ${step.name || step.id}`);
    lines.push(`  const url${idx + 1} = renderTemplate(${JSON.stringify(step.request.url)}, vars);`);
    lines.push(`  const headers${idx + 1} = Object.fromEntries(Object.entries(${JSON.stringify(headersObj)}).map(([k, v]) => [k, renderTemplate(v, vars)]));`);
    const hasBody = methodAllowsBody(step.request.method) && Boolean(step.request.body);
    if (hasBody) {
      lines.push(`  const body${idx + 1} = renderTemplate(${JSON.stringify(step.request.body)}, vars);`);
      lines.push(`  const ${varName} = http.request(${JSON.stringify(step.request.method)}, url${idx + 1}, body${idx + 1}, { headers: headers${idx + 1}, tags: { step: ${JSON.stringify(step.id)} } });`);
    } else {
      lines.push(`  const ${varName} = http.request(${JSON.stringify(step.request.method)}, url${idx + 1}, null, { headers: headers${idx + 1}, tags: { step: ${JSON.stringify(step.id)} } });`);
    }
    lines.push(`  check(${varName}, { "${step.id} status < 400": (r) => r.status >= 200 && r.status < 400 });`);
    for (const ex of step.extractors ?? []) {
      if (ex.source === "header" && ex.path) {
        lines.push(`  if (${varName}.headers[${JSON.stringify(ex.path)}]) vars[${JSON.stringify(ex.name)}] = ${varName}.headers[${JSON.stringify(ex.path)}];`);
      } else if (ex.source === "json_path" && ex.path) {
        const cleanPath = ex.path.replace(/^\$\.?/, "");
        lines.push(`  try { const v = ${varName}.json(${JSON.stringify(cleanPath)}); if (v !== undefined) vars[${JSON.stringify(ex.name)}] = String(v); } catch (_) {}`);
      } else if (ex.source === "regex" && ex.pattern) {
        lines.push(`  { const m = ${varName}.body.match(new RegExp(${JSON.stringify(ex.pattern)})); if (m && m[${ex.group ?? 0}]) vars[${JSON.stringify(ex.name)}] = m[${ex.group ?? 0}]; }`);
      }
    }
    if (step.thinkTimeMs && step.thinkTimeMs > 0) {
      lines.push(`  sleep(${(step.thinkTimeMs / 1000).toFixed(3)});`);
    }
  });
  lines.push(`}`);
  return lines.join("\n");
}


export function buildBucketsCSV(report: PerformanceReport): string {
  const header = [
    "timestamp_iso",
    "offered_iterations",
    "completed_iterations",
    "dropped_iterations",
    "requests",
    "successful",
    "failed",
    "mean_ms",
    "p50_ms",
    "p95_ms",
    "p99_ms",
    "max_ms",
  ].join(",");
  const rows = (report.buckets ?? []).map((b) => [
    new Date(b.startUnixMs).toISOString(),
    b.offeredIterations,
    b.completedIterations,
    b.droppedIterations,
    b.requests.requests,
    b.requests.successful,
    b.requests.failed,
    b.requests.latency.all.meanMs.toFixed(2),
    b.requests.latency.all.p50Ms.toFixed(2),
    b.requests.latency.all.p95Ms.toFixed(2),
    b.requests.latency.all.p99Ms.toFixed(2),
    b.requests.latency.all.maxMs.toFixed(2),
  ].join(","));
  return [header, ...rows].join("\n");
}

export function buildMarkdownSummary(
  report: PerformanceReport,
  locale: "tr" | "en",
): string {
  const m = report.metrics;
  const r = m.requests;
  const errPct = r.requests > 0 ? ((r.failed / r.requests) * 100).toFixed(2) : "0.00";
  const reusePct = r.wireRequests > 0 ? ((r.reusedConnections / r.wireRequests) * 100).toFixed(1) : "0.0";
  const findings = diagnosePerformanceRun(report);
  const lines: string[] = [
    `# ${report.name || "Validex Performance Report"}`,
    "",
    `- **Run ID:** \`${report.runId}\` · **Status:** \`${report.status.toUpperCase()}\` · **Duration:** ${(report.durationMs / 1000).toFixed(2)}s`,
    `- **Fingerprint:** \`${report.fingerprint}\``,
    "",
    "## Summary Metrics",
    "| Metric | Value |",
    "|---|---|",
    `| Requests (Logical / Wire) | ${r.requests} / ${r.wireRequests} (${reusePct}% reused) |`,
    `| Throughput (Achieved / Request Rate) | ${m.achievedRate.toFixed(1)} iter/s · ${m.requestRate.toFixed(1)} req/s |`,
    `| Latency (Min / P50 / P90 / P95 / P99 / Max) | ${r.latency.all.minMs.toFixed(1)} / ${r.latency.all.p50Ms.toFixed(1)} / ${r.latency.all.p90Ms.toFixed(1)} / ${r.latency.all.p95Ms.toFixed(1)} / ${r.latency.all.p99Ms.toFixed(1)} / ${r.latency.all.maxMs.toFixed(1)} ms |`,
    `| Error Rate | ${errPct}% (${r.failed} failed) |`,
    `| Dropped Iterations | ${m.droppedIterations} |`,
    `| Max VUs / In-Flight | ${m.maxActiveVUs} / ${m.maxInFlightRequests} |`,
  ];

  const statuses = Object.entries(m.byStatus ?? {}).sort((a, b) => a[0].localeCompare(b[0]));
  if (statuses.length > 0) {
    lines.push("", "## Status Codes", "| Status | Requests | P95 (ms) |", "|---|---:|---:|");
    for (const [code, group] of statuses) {
      lines.push(`| HTTP ${code} | ${group.requests} | ${group.latency.all.p95Ms.toFixed(1)} |`);
    }
  }

  if ((report.thresholds ?? []).length > 0) {
    lines.push("", "## Thresholds", "| Threshold | Actual | Result |", "|---|---:|---|");
    for (const th of report.thresholds ?? []) {
      const ok = th.passed && !th.error;
      lines.push(`| ${th.threshold.name || th.threshold.metric} | ${th.actual.toFixed(3)} | ${ok ? "PASS" : `FAIL${th.error ? ` (${th.error})` : ""}`} |`);
    }
  }

  if (findings.length > 0) {
    lines.push("", "## Automated Diagnostics");
    for (const f of findings) {
      const icon = f.severity === "critical" ? "🔴" : f.severity === "warning" ? "🟡" : f.severity === "ok" ? "🟢" : "ℹ️";
      const title = locale === "tr" ? f.titleTr : f.titleEn;
      const detail = locale === "tr" ? f.detailTr : f.detailEn;
      lines.push(`- ${icon} **${title}**: ${detail}`);
    }
  }

  return lines.join("\n");
}

/* ---------- Backend Blueprints, cURL Import, Dry Run, Verdict & CLI ---------- */

export type BackendTemplateID = "auth-chain" | "crud-flow" | "rate-limit-rps";

export interface BackendScenarioTemplate {
  id: BackendTemplateID;
  labelEn: string;
  labelTr: string;
  summaryEn: string;
  summaryTr: string;
  build: () => PerformancePlan;
}

export const BACKEND_SCENARIO_TEMPLATES: readonly BackendScenarioTemplate[] = [
  {
    id: "auth-chain",
    labelEn: "Auth Setup → Protected API",
    labelTr: "Auth Setup → Yetkili API Zinciri",
    summaryEn: "Setup login mints Bearer token once; VUs hammer authenticated endpoint",
    summaryTr: "Setup adımında 1 kez login olur, token'ı tüm VU'lara taşır",
    build: () => ({
      version: performancePlanVersion,
      name: "Auth Setup -> Protected API",
      variables: {
        base_url: "http://localhost:8080",
        username: "perf-user",
        password: "change-me",
      },
      setup: [
        {
          id: "setup-login",
          name: "Mint Auth Token",
          request: {
            method: "POST",
            url: "{{base_url}}/api/v1/auth/login",
            headers: [{ name: "Content-Type", value: "application/json" }],
            body: '{\n  "username": "{{username}}",\n  "password": "{{password}}"\n}',
            timeoutMs: 10_000,
          },
          assertions: [{ target: "status", operator: "less_than", expected: 300 }],
          extractors: [
            { name: "access_token", source: "json_path", path: "$.access_token", required: true },
          ],
        },
      ],
      scenario: {
        steps: [
          {
            id: "get-orders",
            name: "List Orders",
            request: {
              method: "GET",
              url: "{{base_url}}/api/v1/orders?limit=20",
              headers: [
                { name: "Authorization", value: "Bearer {{access_token}}" },
                { name: "Accept", value: "application/json" },
              ],
              timeoutMs: 10_000,
            },
            assertions: [
              { target: "status", operator: "equals", expected: 200 },
              { target: "duration_ms", operator: "less_than", expected: 350 },
            ],
            tags: { endpoint: "orders_list" },
          },
        ],
      },
      workload: {
        stages: [
          { name: "ramp-up", model: "ramping-vus", durationMs: 10_000, startVUs: 1, targetVUs: 10 },
          { name: "steady", model: "constant-vus", durationMs: 25_000, vus: 10 },
          { name: "cool-down", model: "ramping-vus", durationMs: 5_000, startVUs: 10, targetVUs: 0 },
        ],
      },
      transport: { connectionMode: "warm", cookieJarPerVu: true, followRedirects: true, defaultTimeoutMs: 15_000 },
      correlation: { enabled: true },
      thresholds: [
        { name: "P95 < 250ms", metric: "latency_p95_ms", operator: "lte", value: 250 },
        { name: "Error rate <= 1%", metric: "error_rate", operator: "lte", value: 0.01 },
        { name: "No dropped iterations", metric: "dropped_iterations", operator: "eq", value: 0 },
      ],
    }),
  },
  {
    id: "crud-flow",
    labelEn: "CRUD Create → Read → Delete",
    labelTr: "CRUD Oluştur → Oku → Sil Zinciri",
    summaryEn: "Extracts created resource ID across chained POST -> GET -> DELETE steps",
    summaryTr: "POST ile oluşturulan ID'yi çıkarıp GET ve DELETE adımlarına aktarır",
    build: () => ({
      version: performancePlanVersion,
      name: "CRUD Write-Read-Cleanup Flow",
      variables: { base_url: "http://localhost:8080" },
      scenario: {
        steps: [
          {
            id: "create-item",
            name: "Create Resource",
            request: {
              method: "POST",
              url: "{{base_url}}/api/v1/items",
              headers: [{ name: "Content-Type", value: "application/json" }],
              body: '{\n  "name": "load-test-item",\n  "quantity": 1\n}',
              timeoutMs: 10_000,
            },
            assertions: [{ target: "status", operator: "less_than", expected: 300 }],
            extractors: [{ name: "item_id", source: "json_path", path: "$.id", required: true }],
            thinkTimeMs: 50,
            tags: { op: "write" },
          },
          {
            id: "get-item",
            name: "Read Resource",
            request: {
              method: "GET",
              url: "{{base_url}}/api/v1/items/{{item_id}}",
              headers: [{ name: "Accept", value: "application/json" }],
              timeoutMs: 10_000,
            },
            assertions: [{ target: "status", operator: "equals", expected: 200 }],
            thinkTimeMs: 50,
            tags: { op: "read" },
          },
          {
            id: "delete-item",
            name: "Delete Resource",
            request: {
              method: "DELETE",
              url: "{{base_url}}/api/v1/items/{{item_id}}",
              timeoutMs: 10_000,
            },
            assertions: [{ target: "status", operator: "less_than", expected: 300 }],
            tags: { op: "delete" },
          },
        ],
      },
      workload: {
        stages: [
          { name: "ramp", model: "ramping-vus", durationMs: 10_000, startVUs: 1, targetVUs: 8 },
          { name: "steady", model: "constant-vus", durationMs: 20_000, vus: 8 },
        ],
      },
      transport: { connectionMode: "warm", cookieJarPerVu: false, followRedirects: true, defaultTimeoutMs: 15_000 },
      correlation: { enabled: true },
      thresholds: [
        { name: "P95 < 400ms", metric: "latency_p95_ms", operator: "lte", value: 400 },
        { name: "Error rate <= 1%", metric: "error_rate", operator: "lte", value: 0.01 },
      ],
    }),
  },
  {
    id: "rate-limit-rps",
    labelEn: "Open-Model RPS & SLA Gate",
    labelTr: "Açık Model RPS & Kapasite Testi",
    summaryEn: "Constant arrival rate (25 req/s) without coordinated omission",
    summaryTr: "Coordinated omission olmadan sabit 25 istek/sn kapasite ölçümü",
    build: () => ({
      version: performancePlanVersion,
      name: "Constant RPS Capacity Probe",
      variables: { base_url: "http://localhost:8080" },
      scenario: {
        steps: [
          {
            id: "hot-endpoint",
            name: "Hot Read Endpoint",
            request: {
              method: "GET",
              url: "{{base_url}}/health",
              headers: [{ name: "Accept", value: "application/json" }],
              timeoutMs: 5_000,
            },
            assertions: [{ target: "status", operator: "equals", expected: 200 }],
          },
        ],
      },
      workload: {
        stages: [
          {
            name: "target-rps",
            model: "constant-arrival-rate",
            durationMs: 20_000,
            ratePerSecond: 25,
            maxVUs: 40,
          },
        ],
      },
      transport: { connectionMode: "warm", followRedirects: true, defaultTimeoutMs: 5_000 },
      correlation: { enabled: true },
      thresholds: [
        { name: "P99 < 200ms", metric: "latency_p99_ms", operator: "lte", value: 200 },
        { name: "Error rate = 0%", metric: "error_rate", operator: "eq", value: 0 },
        { name: "Zero dropped iterations", metric: "dropped_iterations", operator: "eq", value: 0 },
      ],
    }),
  },
];

export function stepFromCurl(curlSource: string, index: number): PerformanceStep {
  const parsed = parseCurlBash(curlSource);
  const headers: PerformanceHeader[] = parsed.headers
    .filter((h) => h.key.trim())
    .map((h) => ({ name: h.key.trim(), value: h.value }));
  let stepName = `${parsed.method} Request`;
  try {
    const parsedUrl = new URL(parsed.url);
    const seg = parsedUrl.pathname.split("/").filter(Boolean).slice(-2).join("/");
    if (seg) stepName = `${parsed.method} /${seg}`;
  } catch {
    // Keep default name if URL contains template placeholders.
  }
  const allowBody = methodAllowsBody(parsed.method) && Boolean(parsed.body);
  return {
    id: `step-${index + 1}`,
    name: stepName,
    request: {
      method: parsed.method,
      url: parsed.url,
      ...(headers.length > 0 ? { headers } : {}),
      ...(allowBody ? { body: parsed.body } : {}),
      ...(parsed.insecureSkipVerify ? { insecureSkipVerify: true } : {}),
      timeoutMs: 30_000,
    },
    assertions: [{ target: "status", operator: "less_than", expected: 400 }],
  };
}

export function buildDryRunPlan(plan: PerformancePlan): PerformancePlan {
  const next = structuredClone(plan);
  next.name = `${plan.name?.trim() || "API load test"} (Dry Run 1x)`;
  next.workload = {
    stages: [
      {
        name: "dry-run",
        model: "constant-vus",
        iterations: 1,
        vus: 1,
      },
    ],
  };
  return next;
}

export interface ExecutiveVerdict {
  verdict: "pass" | "warn" | "fail";
  failedThresholds: number;
  passedThresholds: number;
  tailAmplification: number;
  offerEfficiencyPct: number;
  connectionReusePct: number;
  peakBucketRps: number;
  ttfbSharePct: number;
}

export function computeExecutiveVerdict(snapshot: PerformanceSnapshot): ExecutiveVerdict {
  const m = snapshot.metrics;
  const req = m.requests;
  const thresholds = snapshot.thresholds ?? [];
  const failedThresholds = thresholds.filter((th) => !th.passed || Boolean(th.error)).length;
  const passedThresholds = thresholds.length - failedThresholds;
  const p50 = req.latency.all.p50Ms;
  const p95 = req.latency.all.p95Ms;
  const p99 = req.latency.all.p99Ms;
  const tailAmplification = p50 > 0.5 ? p99 / p50 : 1;
  const offerEfficiencyPct = m.offeredRate > 0 ? Math.min(100, (m.achievedRate / m.offeredRate) * 100) : 100;
  const connectionReusePct = req.wireRequests > 0 ? (req.reusedConnections / req.wireRequests) * 100 : 0;
  const peakBucketRps = (snapshot.buckets ?? []).reduce((max, b) => {
    const rps = b.widthMs > 0 ? (b.requests.requests * 1000) / b.widthMs : b.requests.requests;
    return Math.max(max, rps);
  }, m.requestRate);
  const ttfbP95 = m.timings?.ttfb?.p95Ms ?? 0;
  const ttfbSharePct = p95 > 0 ? Math.min(100, (ttfbP95 / p95) * 100) : 0;
  const errRate = req.requests > 0 ? req.failed / req.requests : 0;
  const findings = diagnosePerformanceRun(snapshot);
  const hasCritical = findings.some((f) => f.severity === "critical");
  const hasWarning = findings.some((f) => f.severity === "warning");

  let verdict: ExecutiveVerdict["verdict"] = "pass";
  if (snapshot.status === "failed" || failedThresholds > 0 || hasCritical || errRate >= 0.05) {
    verdict = "fail";
  } else if (hasWarning || m.droppedIterations > 0 || errRate > 0.005 || tailAmplification >= 4) {
    verdict = "warn";
  }

  return {
    verdict,
    failedThresholds,
    passedThresholds,
    tailAmplification,
    offerEfficiencyPct,
    connectionReusePct,
    peakBucketRps,
    ttfbSharePct,
  };
}

export function buildValidexCLICommand(plan: PerformancePlan): string {
  const slug = (plan.name || "validex-load-test")
    .toLowerCase()
    .replace(/[^a-z0-9]+/g, "-")
    .replace(/^-|-$/g, "") || "validex-load-test";
  return `validex-cli perf run --plan ./${slug}.plan.json --report-json ./${slug}.report.json`;
}

export function buildSampleCurl(step: PerformanceStep | undefined, sample: PerformanceSample): string {
  if (!step) {
    return `# Step "${sample.stepId}" (HTTP ${sample.statusCode}, ${sample.durationMs.toFixed(1)} ms)`;
  }
  const sq = (val: string) => `'${val.replace(/'/g, "'\\''")}'`;
  const parts = [`curl -i -X ${step.request.method} ${sq(step.request.url)}`];
  for (const h of step.request.headers ?? []) {
    if (!h.name.trim()) continue;
    parts.push(`  -H ${sq(`${h.name}: ${h.value}`)}`);
  }
  if (step.request.body && methodAllowsBody(step.request.method)) {
    parts.push(`  --data-raw ${sq(step.request.body)}`);
  }
  if (step.request.insecureSkipVerify) {
    parts.push("  --insecure");
  }
  return parts.join(" \\\n");
}
