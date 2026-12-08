import {
  eventElement,
  html,
  Lifecycle,
  setHTML,
  type Disposable,
  type TrustedHTMLFragment,
} from "../../core/dom.js";
import { icon } from "../../core/icons.js";
import { getLocale, subscribeLocale, t } from "../../i18n/locale.js";
import { backend } from "../../lib/backend.js";
import { analyzeJWT, type JWTAnalysis } from "../../lib/developerTools.js";
import type {
  CryptoInput,
  CryptoResult,
  JWTVerificationResult,
  MCPCallResult,
  MCPInspectResult,
  MCPPromptInfo,
  MCPResourceInfo,
  MCPToolInfo,
  MCPTransport,
  SafeAIBundleResult,
  WebhookCatcherStatus,
  WebhookEvent,
  WebhookReplayResult,
  WebhookVerifyHMACResult,
} from "../../lib/types.js";
import { workspaceStore } from "../../stores/workspace.js";
import { copyText } from "../clipboard.js";
import { noticeMarkup, type ToolNotice } from "../tool.js";

type DiagnosticsTab = "mcp" | "webhook" | "auth-lab";
type MCPCatalogTab = "tools" | "resources" | "prompts";
type AuthSubTab = "safe-ai" | "jwt" | "crypto";

interface SchemaField {
  name: string;
  type: string;
  description: string;
  required: boolean;
  enumValues?: string[];
  defaultValue?: unknown;
}

interface DiagnosticsState {
  tab: DiagnosticsTab;
  notice: ToolNotice | null;

  // --- 1. MCP Inspector ---
  mcpTransport: MCPTransport;
  mcpURL: string;
  mcpHeadersText: string;
  mcpCommand: string;
  mcpArgsText: string;
  mcpEnvText: string;
  mcpTimeoutMs: number;
  mcpBusy: boolean;
  mcpInspect: MCPInspectResult | null;
  mcpCatalogTab: MCPCatalogTab;
  mcpSelectedName: string;
  mcpArgMode: "form" | "json";
  mcpFormValues: Record<string, string>;
  mcpRawArgs: string;
  mcpCallBusy: boolean;
  mcpCallResult: MCPCallResult | null;
  mcpShowWire: boolean;

  // --- 2. Webhook Catcher & Replay ---
  whPort: string;
  whBusy: boolean;
  whStatus: WebhookCatcherStatus;
  whSelectedId: string;
  whEditBody: string;
  whHmacSecret: string;
  whHmacSignature: string;
  whHmacAlgo: "sha256" | "sha512" | "sha1";
  whHmacEncoding: "hex" | "base64";
  whHmacResult: WebhookVerifyHMACResult | null;
  whReplayUrl: string;
  whReplayBusy: boolean;
  whReplayResult: WebhookReplayResult | null;

  // --- 3. Auth / Crypto Lab + Safe AI Bundle ---
  authSubTab: AuthSubTab;
  // Safe AI
  safeTitle: string;
  safeRawText: string;
  safeMaskTokens: boolean;
  safeMaskSecrets: boolean;
  safeMaskPII: boolean;
  safeMaskIPs: boolean;
  safeIncludePrompt: boolean;
  safeResult: SafeAIBundleResult | null;
  // JWT
  jwtToken: string;
  jwtDecoded: JWTAnalysis | null;
  jwtPEM: string;
  jwtJWKSURL: string;
  jwtIssuer: string;
  jwtAudience: string;
  jwtAllowRemoteJWKS: boolean;
  jwtBusy: boolean;
  jwtVerifyResult: JWTVerificationResult | null;
  // Crypto & Dev Utils
  cryptoOp: CryptoInput["operation"];
  cryptoInput: string;
  cryptoSecret: string;
  cryptoEncoding: "hex" | "base64";
  cryptoResult: CryptoResult | null;
  devUUID: string;
  devULID: string;
  devEpochInput: string;
  devCronInput: string;
}

const isTR = () => getLocale() === "tr";

function parseKeyValueLines(raw: string, sep: ":" | "="): Record<string, string> {
  const out: Record<string, string> = {};
  for (const line of raw.split(/\r?\n/)) {
    const trimmed = line.trim();
    if (!trimmed || trimmed.startsWith("#")) continue;
    const idx = trimmed.indexOf(sep);
    if (idx <= 0) continue;
    const k = trimmed.slice(0, idx).trim();
    const v = trimmed.slice(idx + 1).trim();
    if (k) out[k] = v;
  }
  return out;
}

function splitCommandArgs(raw: string): string[] {
  const args: string[] = [];
  let current = "";
  let quote: '"' | "'" | null = null;
  for (let i = 0; i < raw.length; i += 1) {
    const ch = raw[i];
    if (quote) {
      if (ch === quote) quote = null;
      else current += ch;
      continue;
    }
    if (ch === '"' || ch === "'") {
      quote = ch;
    } else if (/\s/.test(ch)) {
      if (current) {
        args.push(current);
        current = "";
      }
    } else {
      current += ch;
    }
  }
  if (current) args.push(current);
  return args;
}

function extractSchemaFields(schema?: Record<string, unknown>): SchemaField[] {
  if (!schema || typeof schema !== "object") return [];
  const props = schema.properties;
  if (!props || typeof props !== "object") return [];
  const requiredSet = new Set(
    Array.isArray(schema.required)
      ? schema.required.filter((x): x is string => typeof x === "string")
      : [],
  );
  const fields: SchemaField[] = [];
  for (const [name, rawDef] of Object.entries(props as Record<string, unknown>)) {
    const def = (rawDef && typeof rawDef === "object"
      ? rawDef
      : {}) as Record<string, unknown>;
    const rawType = Array.isArray(def.type)
      ? String(def.type[0] ?? "string")
      : String(def.type ?? "string");
    const enumValues = Array.isArray(def.enum)
      ? def.enum.map((v) => String(v))
      : undefined;
    fields.push({
      name,
      type: rawType,
      description: typeof def.description === "string" ? def.description : "",
      required: requiredSet.has(name),
      enumValues,
      defaultValue: def.default,
    });
  }
  return fields;
}

function buildArgumentsFromForm(
  fields: SchemaField[],
  values: Record<string, string>,
): Record<string, unknown> {
  const args: Record<string, unknown> = {};
  for (const field of fields) {
    const raw = (values[field.name] ?? "").trim();
    if (!raw && !field.required) continue;
    if (field.type === "number" || field.type === "integer") {
      const n = Number(raw);
      args[field.name] = Number.isFinite(n) && raw !== "" ? n : raw;
    } else if (field.type === "boolean") {
      args[field.name] = raw === "true";
    } else if (field.type === "object" || field.type === "array") {
      try {
        args[field.name] = JSON.parse(raw);
      } catch {
        args[field.name] = raw;
      }
    } else {
      args[field.name] = values[field.name] ?? "";
    }
  }
  return args;
}

function detectSignatureHeader(event?: WebhookEvent): string {
  if (!event) return "";
  const preferred = [
    "stripe-signature",
    "x-hub-signature-256",
    "x-signature-256",
    "x-webhook-signature",
    "x-signature",
    "x-hub-signature",
  ];
  const lowerMap = new Map<string, string>();
  for (const [k, vals] of Object.entries(event.headers || {})) {
    if (vals && vals[0]) lowerMap.set(k.toLowerCase(), vals[0]);
  }
  for (const name of preferred) {
    const found = lowerMap.get(name);
    if (found) return found;
  }
  return "";
}

function prettyJSON(value: unknown): string {
  if (typeof value === "string") {
    try {
      return JSON.stringify(JSON.parse(value), null, 2);
    } catch {
      return value;
    }
  }
  try {
    return JSON.stringify(value, null, 2);
  } catch {
    return String(value ?? "");
  }
}

function generateUUIDv4(): string {
  if (typeof crypto !== "undefined" && typeof crypto.randomUUID === "function") {
    return crypto.randomUUID();
  }
  const bytes = new Uint8Array(16);
  for (let i = 0; i < 16; i += 1) bytes[i] = Math.floor(Math.random() * 256);
  bytes[6] = (bytes[6] & 0x0f) | 0x40;
  bytes[8] = (bytes[8] & 0x3f) | 0x80;
  const hex = [...bytes].map((b) => b.toString(16).padStart(2, "0")).join("");
  return `${hex.slice(0, 8)}-${hex.slice(8, 12)}-${hex.slice(12, 16)}-${hex.slice(16, 20)}-${hex.slice(20)}`;
}

function generateULID(): string {
  const alphabet = "0123456789ABCDEFGHJKMNPQRSTVWXYZ";
  let now = Date.now();
  let timePart = "";
  for (let i = 0; i < 10; i += 1) {
    timePart = alphabet[now % 32] + timePart;
    now = Math.floor(now / 32);
  }
  let randPart = "";
  for (let i = 0; i < 16; i += 1) {
    randPart += alphabet[Math.floor(Math.random() * 32)];
  }
  return timePart + randPart;
}

function describeEpoch(raw: string): { iso: string; local: string; seconds: string; millis: string; valid: boolean } {
  const trimmed = raw.trim();
  if (!trimmed) return { iso: "", local: "", seconds: "", millis: "", valid: false };
  let ms: number;
  if (/^-?\d+$/.test(trimmed)) {
    const n = Number(trimmed);
    ms = Math.abs(n) < 1e12 ? n * 1000 : n;
  } else {
    ms = Date.parse(trimmed);
  }
  if (!Number.isFinite(ms)) return { iso: "", local: "", seconds: "", millis: "", valid: false };
  const date = new Date(ms);
  return {
    iso: date.toISOString(),
    local: date.toLocaleString(isTR() ? "tr-TR" : "en-US"),
    seconds: String(Math.floor(ms / 1000)),
    millis: String(ms),
    valid: true,
  };
}

function explainCron(raw: string): string {
  const parts = raw.trim().split(/\s+/);
  if (parts.length !== 5) {
    return t("backendLab.expected5FieldCron");
  }
  const [min, hour, dom, month, dow] = parts;
  if (min === "*" && hour === "*" && dom === "*" && month === "*" && dow === "*") {
    return t("backendLab.runsEveryMinute");
  }
  if (min.startsWith("*/") && hour === "*" && dom === "*" && month === "*" && dow === "*") {
    const n = min.slice(2);
    return t("backendLab.runsEveryMinutes", { n: n });
  }
  if (/^\d+$/.test(min) && hour.startsWith("*/") && dom === "*" && month === "*" && dow === "*") {
    const h = hour.slice(2);
    return t("backendLab.runsEveryHoursAt", { h: h, min: min.padStart(2, "0") });
  }
  if (/^\d+$/.test(min) && /^\d+$/.test(hour) && dom === "*" && month === "*" && dow === "*") {
    return t("backendLab.runsDailyAt", { hour: hour.padStart(2, "0"), min: min.padStart(2, "0") });
  }
  if (/^\d+$/.test(min) && /^\d+$/.test(hour) && dom === "*" && month === "*" && dow === "1-5") {
    return t("backendLab.runsWeekdaysMonFri", { hour: hour.padStart(2, "0"), min: min.padStart(2, "0") });
  }
  return t("backendLab.minuteHourDayMonth", { min: min, hour: hour, dom: dom, month: month, dow: dow });
}

function captureActiveRequestText(): string {
  const ws = workspaceStore.getState();
  const active = ws.tabs.find((tab) => tab.id === ws.activeTabID);
  if (!active) return "";
  const lines: string[] = [
    `${active.method} ${active.url}`,
  ];
  for (const h of active.headers) {
    if (h.enabled && h.key.trim()) {
      lines.push(`${h.key.trim()}: ${h.value}`);
    }
  }
  if (active.body.trim()) {
    lines.push("", "--- Request Body ---", active.body.trim());
  }
  if (active.response) {
    lines.push(
      "",
      `--- Response: ${active.response.statusCode} ${active.response.status} (${active.response.durationMs} ms) ---`,
    );
    for (const [k, vals] of Object.entries(active.response.headers || {})) {
      lines.push(`${k}: ${vals.join(", ")}`);
    }
    if (active.response.body) {
      lines.push("", active.response.body.slice(0, 6000));
    }
  }
  return lines.join("\n");
}

export function mountDiagnosticsLab(root: HTMLElement): Disposable {
  const lifecycle = new Lifecycle();
  let disposed = false;
  let whPollTimer: number | undefined;

  const state: DiagnosticsState = {
    tab: "mcp",
    notice: null,

    mcpTransport: "http",
    mcpURL: "http://127.0.0.1:8080/mcp",
    mcpHeadersText: "",
    mcpCommand: "",
    mcpArgsText: "",
    mcpEnvText: "",
    mcpTimeoutMs: 15_000,
    mcpBusy: false,
    mcpInspect: null,
    mcpCatalogTab: "tools",
    mcpSelectedName: "",
    mcpArgMode: "form",
    mcpFormValues: {},
    mcpRawArgs: "{}",
    mcpCallBusy: false,
    mcpCallResult: null,
    mcpShowWire: false,

    whPort: "0",
    whBusy: false,
    whStatus: { running: false, port: 0, totalCount: 0, events: [] },
    whSelectedId: "",
    whEditBody: "",
    whHmacSecret: "whsec_validex_demo_secret",
    whHmacSignature: "",
    whHmacAlgo: "sha256",
    whHmacEncoding: "hex",
    whHmacResult: null,
    whReplayUrl: "http://127.0.0.1:8080/webhooks",
    whReplayBusy: false,
    whReplayResult: null,

    authSubTab: "safe-ai",
    safeTitle: "",
    safeRawText: "",
    safeMaskTokens: true,
    safeMaskSecrets: true,
    safeMaskPII: true,
    safeMaskIPs: true,
    safeIncludePrompt: true,
    safeResult: null,

    jwtToken: "",
    jwtDecoded: null,
    jwtPEM: "",
    jwtJWKSURL: "",
    jwtIssuer: "",
    jwtAudience: "",
    jwtAllowRemoteJWKS: false,
    jwtBusy: false,
    jwtVerifyResult: null,

    cryptoOp: "hmac-sha256",
    cryptoInput: "",
    cryptoSecret: "",
    cryptoEncoding: "hex",
    cryptoResult: null,
    devUUID: generateUUIDv4(),
    devULID: generateULID(),
    devEpochInput: String(Math.floor(Date.now() / 1000)),
    devCronInput: "*/15 * * * *",
  };

  const selectedWebhook = (): WebhookEvent | undefined =>
    state.whStatus.events.find((e) => e.id === state.whSelectedId) ??
    state.whStatus.events[0];

  const selectWebhookEvent = (ev?: WebhookEvent) => {
    if (!ev) {
      state.whSelectedId = "";
      state.whEditBody = "";
      state.whHmacSignature = "";
      state.whHmacResult = null;
      return;
    }
    state.whSelectedId = ev.id;
    state.whEditBody = ev.body;
    state.whHmacSignature = detectSignatureHeader(ev);
    state.whHmacResult = null;
  };

  const stopWebhookPolling = () => {
    if (whPollTimer !== undefined) {
      window.clearInterval(whPollTimer);
      whPollTimer = undefined;
    }
  };

  const startWebhookPolling = () => {
    stopWebhookPolling();
    whPollTimer = window.setInterval(async () => {
      if (disposed || !state.whStatus.running) return;
      try {
        const prevCount = state.whStatus.totalCount;
        const fresh = await backend.getWebhookCatcher();
        if (disposed) return;
        state.whStatus = fresh;
        if (!fresh.running) stopWebhookPolling();
        if (fresh.totalCount !== prevCount) {
          if (!state.whSelectedId && fresh.events[0]) {
            selectWebhookEvent(fresh.events[0]);
          }
          render();
        }
      } catch {
        // Ignore transient poll errors.
      }
    }, 2000);
  };

  const syncWebhookStatus = async () => {
    try {
      const fresh = await backend.getWebhookCatcher();
      if (disposed) return;
      state.whStatus = fresh;
      if (fresh.running) startWebhookPolling();
      if (!state.whSelectedId && fresh.events[0]) {
        selectWebhookEvent(fresh.events[0]);
      }
      render();
    } catch {
      // Ignore initial sync failure.
    }
  };

  const selectedTool = (): MCPToolInfo | undefined =>
    state.mcpInspect?.tools.find((item) => item.name === state.mcpSelectedName) ??
    state.mcpInspect?.tools[0];

  const selectedResource = (): MCPResourceInfo | undefined =>
    state.mcpInspect?.resources.find((item) => item.uri === state.mcpSelectedName) ??
    state.mcpInspect?.resources[0];

  const selectedPrompt = (): MCPPromptInfo | undefined =>
    state.mcpInspect?.prompts.find((item) => item.name === state.mcpSelectedName) ??
    state.mcpInspect?.prompts[0];

  const initMCPFormForSelection = () => {
    state.mcpFormValues = {};
    state.mcpCallResult = null;
    if (state.mcpCatalogTab === "tools") {
      const tool = selectedTool();
      if (tool) {
        state.mcpSelectedName = tool.name;
        const fields = extractSchemaFields(tool.inputSchema);
        const seed: Record<string, unknown> = {};
        for (const f of fields) {
          if (f.defaultValue !== undefined) {
            state.mcpFormValues[f.name] = String(f.defaultValue);
            seed[f.name] = f.defaultValue;
          } else {
            state.mcpFormValues[f.name] = "";
          }
        }
        state.mcpRawArgs = JSON.stringify(seed, null, 2);
      }
    } else if (state.mcpCatalogTab === "resources") {
      const res = selectedResource();
      state.mcpSelectedName = res?.uri ?? "";
    } else {
      const pr = selectedPrompt();
      state.mcpSelectedName = pr?.name ?? "";
      if (pr?.arguments) {
        for (const arg of pr.arguments) state.mcpFormValues[arg.name] = "";
      }
    }
  };

  // --- Render Helpers ---

  const renderMCPTab = (): TrustedHTMLFragment => {
    const inspect = state.mcpInspect;
    const tools = inspect?.tools ?? [];
    const resources = inspect?.resources ?? [];
    const prompts = inspect?.prompts ?? [];

    const activeTool = state.mcpCatalogTab === "tools" ? selectedTool() : undefined;
    const activeResource = state.mcpCatalogTab === "resources" ? selectedResource() : undefined;
    const activePrompt = state.mcpCatalogTab === "prompts" ? selectedPrompt() : undefined;
    const toolFields = activeTool ? extractSchemaFields(activeTool.inputSchema) : [];

    return html`
      <section class="diag-panel" aria-label="MCP Inspector">
        <div class="diag-card">
          <div class="diag-card-row">
            <div class="diag-segmented" role="group" aria-label="${t("backendLab.transport")}">
              <button
                type="button"
                class="diag-seg-btn ${state.mcpTransport === "http" ? "active" : ""}"
                data-diag-action="mcp-transport"
                data-value="http"
              >HTTP / SSE</button>
              <button
                type="button"
                class="diag-seg-btn ${state.mcpTransport === "stdio" ? "active" : ""}"
                data-diag-action="mcp-transport"
                data-value="stdio"
              >Stdio (Local)</button>
            </div>

            ${state.mcpTransport === "http"
              ? html`
                  <input
                    type="url"
                    class="diag-input diag-grow"
                    data-diag-input="mcp-url"
                    value="${state.mcpURL}"
                    placeholder="http://127.0.0.1:8080/mcp"
                    aria-label="MCP Server URL"
                  />
                `
              : html`
                  <input
                    type="text"
                    class="diag-input"
                    style="flex: 0 1 170px; width: 170px;"
                    data-diag-input="mcp-command"
                    value="${state.mcpCommand}"
                    placeholder="${t("backendLab.commandEGGo")}"
                    aria-label="MCP Command"
                  />
                  <input
                    type="text"
                    class="diag-input diag-grow"
                    data-diag-input="mcp-args"
                    value="${state.mcpArgsText}"
                    placeholder="${t("backendLab.argsEGRun")}"
                    aria-label="MCP Arguments"
                  />
                `}

            <button
              type="button"
              class="button primary"
              data-diag-action="mcp-inspect"
              ${state.mcpBusy ? "disabled" : ""}
            >
              ${icon(state.mcpBusy ? "spinner" : "play", 14)}
              ${state.mcpBusy
                ? t("backendLab.connecting")
                : t("backendLab.connectInspect")}
            </button>
          </div>

          <details class="diag-details">
            <summary>${t("backendLab.advancedHeadersEnvTimeout")}</summary>
            <div class="diag-grid-2" style="margin-top: 8px;">
              ${state.mcpTransport === "http"
                ? html`
                    <label class="diag-field">
                      <span>${t("backendLab.httpHeadersKeyValue")}</span>
                      <textarea class="diag-textarea" rows="2" data-diag-input="mcp-headers" placeholder="Authorization: Bearer ...">${state.mcpHeadersText}</textarea>
                    </label>
                  `
                : html`
                    <label class="diag-field">
                      <span>${t("backendLab.environmentVariablesKeyValue")}</span>
                      <textarea class="diag-textarea" rows="2" data-diag-input="mcp-env" placeholder="API_KEY=...">${state.mcpEnvText}</textarea>
                    </label>
                  `}
              <label class="diag-field">
                <span>${t("backendLab.timeoutMs")}</span>
                <input type="number" class="diag-input" min="1000" max="60000" data-diag-input="mcp-timeout" value="${state.mcpTimeoutMs}" />
              </label>
            </div>
          </details>
        </div>

        ${inspect
          ? html`
              <div class="diag-status-strip ${inspect.ok ? "ok" : "err"}">
                <div>
                  <strong>${inspect.serverName || "MCP Server"} ${inspect.serverVersion ? `v${inspect.serverVersion}` : ""}</strong>
                  ${inspect.protocolVersion ? html`<span class="diag-pill">MCP ${inspect.protocolVersion}</span>` : ""}
                  ${inspect.sessionId ? html`<span class="diag-pill">Session: ${inspect.sessionId.slice(0, 12)}</span>` : ""}
                  <span class="diag-pill">${inspect.durationMs} ms</span>
                </div>
                <button type="button" class="button secondary button-sm" data-diag-action="mcp-toggle-wire">
                  ${icon("code", 13)} ${t("backendLab.jsonRpcWire")} (${inspect.transcript.length + (state.mcpCallResult?.transcript.length ?? 0)})
                </button>
              </div>
            `
          : ""}

        ${inspect?.ok
          ? html`
              <div class="diag-split">
                <div class="diag-card diag-list-pane">
                  <div class="diag-subtabs">
                    <button type="button" class="diag-subtab ${state.mcpCatalogTab === "tools" ? "active" : ""}" data-diag-action="mcp-cat" data-value="tools">Tools (${tools.length})</button>
                    <button type="button" class="diag-subtab ${state.mcpCatalogTab === "resources" ? "active" : ""}" data-diag-action="mcp-cat" data-value="resources">Resources (${resources.length})</button>
                    <button type="button" class="diag-subtab ${state.mcpCatalogTab === "prompts" ? "active" : ""}" data-diag-action="mcp-cat" data-value="prompts">Prompts (${prompts.length})</button>
                  </div>
                  <div class="diag-list">
                    ${state.mcpCatalogTab === "tools"
                      ? tools.length === 0
                        ? html`<div class="diag-empty">${t("backendLab.noToolsExposed")}</div>`
                        : tools.map(
                            (tool) => html`
                              <button
                                type="button"
                                class="diag-list-item ${activeTool?.name === tool.name ? "active" : ""}"
                                data-diag-action="mcp-select"
                                data-value="${tool.name}"
                              >
                                <strong>${tool.name}</strong>
                                ${tool.description ? html`<span>${tool.description}</span>` : ""}
                              </button>
                            `,
                          )
                      : state.mcpCatalogTab === "resources"
                        ? resources.length === 0
                          ? html`<div class="diag-empty">${t("backendLab.noResourcesExposed")}</div>`
                          : resources.map(
                              (res) => html`
                                <button
                                  type="button"
                                  class="diag-list-item ${activeResource?.uri === res.uri ? "active" : ""}"
                                  data-diag-action="mcp-select"
                                  data-value="${res.uri}"
                                >
                                  <strong>${res.name || res.uri}</strong>
                                  <span>${res.uri}</span>
                                </button>
                              `,
                            )
                        : prompts.length === 0
                          ? html`<div class="diag-empty">${t("backendLab.noPromptsExposed")}</div>`
                          : prompts.map(
                              (pr) => html`
                                <button
                                  type="button"
                                  class="diag-list-item ${activePrompt?.name === pr.name ? "active" : ""}"
                                  data-diag-action="mcp-select"
                                  data-value="${pr.name}"
                                >
                                  <strong>${pr.name}</strong>
                                  ${pr.description ? html`<span>${pr.description}</span>` : ""}
                                </button>
                              `,
                            )}
                  </div>
                </div>

                <div class="diag-card diag-detail-pane">
                  ${activeTool
                    ? html`
                        <div class="diag-detail-head">
                          <div>
                            <h3>${activeTool.name}</h3>
                            ${activeTool.description ? html`<p>${activeTool.description}</p>` : ""}
                          </div>
                          <div class="diag-segmented">
                            <button type="button" class="diag-seg-btn ${state.mcpArgMode === "form" ? "active" : ""}" data-diag-action="mcp-arg-mode" data-value="form">Form</button>
                            <button type="button" class="diag-seg-btn ${state.mcpArgMode === "json" ? "active" : ""}" data-diag-action="mcp-arg-mode" data-value="json">JSON</button>
                          </div>
                        </div>

                        ${state.mcpArgMode === "form"
                          ? toolFields.length === 0
                            ? html`<p class="diag-muted">${t("backendLab.thisToolTakesNo")}</p>`
                            : html`
                                <div class="diag-form-grid">
                                  ${toolFields.map(
                                    (f) => html`
                                      <label class="diag-field">
                                        <span>${f.name} ${f.required ? html`<em class="diag-req">*</em>` : ""} <small>(${f.type})</small></span>
                                        ${f.enumValues
                                          ? html`
                                              <select class="diag-input" data-mcp-field="${f.name}">
                                                <option value="">—</option>
                                                ${f.enumValues.map(
                                                  (opt) => html`<option value="${opt}" ${state.mcpFormValues[f.name] === opt ? "selected" : ""}>${opt}</option>`,
                                                )}
                                              </select>
                                            `
                                          : f.type === "boolean"
                                            ? html`
                                                <select class="diag-input" data-mcp-field="${f.name}">
                                                  <option value="">—</option>
                                                  <option value="true" ${state.mcpFormValues[f.name] === "true" ? "selected" : ""}>true</option>
                                                  <option value="false" ${state.mcpFormValues[f.name] === "false" ? "selected" : ""}>false</option>
                                                </select>
                                              `
                                            : html`
                                                <input
                                                  type="${f.type === "number" || f.type === "integer" ? "number" : "text"}"
                                                  class="diag-input"
                                                  data-mcp-field="${f.name}"
                                                  value="${state.mcpFormValues[f.name] ?? ""}"
                                                  placeholder="${f.description || f.type}"
                                                />
                                              `}
                                      </label>
                                    `,
                                  )}
                                </div>
                              `
                          : html`
                              <label class="diag-field">
                                <span>${t("backendLab.rawJsonArguments")}</span>
                                <textarea class="diag-textarea diag-mono" rows="5" data-diag-input="mcp-raw-args">${state.mcpRawArgs}</textarea>
                              </label>
                            `}

                        <div class="diag-actions-row">
                          <button type="button" class="button primary" data-diag-action="mcp-call" ${state.mcpCallBusy ? "disabled" : ""}>
                            ${icon(state.mcpCallBusy ? "spinner" : "play", 14)}
                            ${state.mcpCallBusy ? t("backendLab.running") : "tools/call"}
                          </button>
                        </div>
                      `
                    : activeResource
                      ? html`
                          <div class="diag-detail-head">
                            <div>
                              <h3>${activeResource.name || activeResource.uri}</h3>
                              <p class="diag-mono">${activeResource.uri} ${activeResource.mimeType ? `· ${activeResource.mimeType}` : ""}</p>
                              ${activeResource.description ? html`<p>${activeResource.description}</p>` : ""}
                            </div>
                          </div>
                          <div class="diag-actions-row">
                            <button type="button" class="button primary" data-diag-action="mcp-call" ${state.mcpCallBusy ? "disabled" : ""}>
                              ${icon("play", 14)} resources/read
                            </button>
                          </div>
                        `
                      : activePrompt
                        ? html`
                            <div class="diag-detail-head">
                              <div>
                                <h3>${activePrompt.name}</h3>
                                ${activePrompt.description ? html`<p>${activePrompt.description}</p>` : ""}
                              </div>
                            </div>
                            ${activePrompt.arguments?.length
                              ? html`
                                  <div class="diag-form-grid">
                                    ${activePrompt.arguments.map(
                                      (arg) => html`
                                        <label class="diag-field">
                                          <span>${arg.name} ${arg.required ? html`<em class="diag-req">*</em>` : ""}</span>
                                          <input type="text" class="diag-input" data-mcp-field="${arg.name}" value="${state.mcpFormValues[arg.name] ?? ""}" placeholder="${arg.description || ""}" />
                                        </label>
                                      `,
                                    )}
                                  </div>
                                `
                              : ""}
                            <div class="diag-actions-row">
                              <button type="button" class="button primary" data-diag-action="mcp-call" ${state.mcpCallBusy ? "disabled" : ""}>
                                ${icon("play", 14)} prompts/get
                              </button>
                            </div>
                          `
                        : html`<div class="diag-empty">${t("backendLab.selectAnItemFrom")}</div>`}

                  ${state.mcpCallResult
                    ? html`
                        <div class="diag-result-box">
                          <div class="diag-result-head">
                            <span class="diag-badge ${state.mcpCallResult.ok && !state.mcpCallResult.isError ? "ok" : "err"}">
                              ${state.mcpCallResult.ok && !state.mcpCallResult.isError ? "OK" : "ERROR"}
                            </span>
                            <span class="diag-pill">${state.mcpCallResult.durationMs} ms</span>
                            <button type="button" class="button secondary button-sm" data-diag-action="copy-mcp-result">
                              ${icon("copy", 13)} ${t("backendLab.copy")}
                            </button>
                          </div>
                          <pre class="diag-code">${state.mcpCallResult.error || prettyJSON(state.mcpCallResult.result)}</pre>
                        </div>
                      `
                    : ""}
                </div>
              </div>
            `
          : html`
              <div class="diag-card diag-onboarding">
                <h3>${t("backendLab.zeroNpmModelContext")}</h3>
                <p>${t("backendLab.connectToLocalStdio")}</p>
              </div>
            `}

        ${state.mcpShowWire && inspect
          ? html`
              <div class="diag-card">
                <h4 style="margin: 0 0 8px;">${t("backendLab.rawJsonRpc2")}</h4>
                ${[...inspect.transcript, ...(state.mcpCallResult?.transcript ?? [])].map(
                  (entry) => html`
                    <div class="diag-wire-row">
                      <div class="diag-wire-meta">
                        <strong>${entry.method}</strong>
                        <span class="diag-pill">${entry.durationMs} ms</span>
                        ${entry.error ? html`<span class="diag-badge err">${entry.error}</span>` : ""}
                      </div>
                      <pre class="diag-code">→ ${entry.request}\n← ${entry.response || "(empty)"}</pre>
                    </div>
                  `,
                )}
                ${inspect.stderr ? html`<pre class="diag-code">stderr:\n${inspect.stderr}</pre>` : ""}
              </div>
            `
          : ""}
      </section>
    `;
  };

  const renderWebhookTab = (): TrustedHTMLFragment => {
    const st = state.whStatus;
    const active = selectedWebhook();

    return html`
      <section class="diag-panel" aria-label="Webhook Catcher & Replay">
        <div class="diag-card">
          <div class="diag-card-row">
            <span class="diag-badge ${st.running ? "ok" : ""}">
              ${st.running ? t("backendLab.listening") : t("backendLab.stopped")}
            </span>
            ${st.running && st.url
              ? html`
                  <code class="diag-url-chip">${st.url}</code>
                  <button type="button" class="button secondary button-sm" data-diag-action="wh-copy-url">
                    ${icon("copy", 13)} ${t("backendLab.copyUrl")}
                  </button>
                  <button type="button" class="button secondary button-sm" data-diag-action="wh-sample" data-value="stripe">
                    ${icon("play", 13)} ${t("backendLab.sampleStripe")}
                  </button>
                  <button type="button" class="button secondary button-sm" data-diag-action="wh-sample" data-value="github">
                    ${icon("play", 13)} ${t("backendLab.sampleGithub")}
                  </button>
                  <button type="button" class="button secondary button-sm" data-diag-action="wh-clear">
                    ${icon("trash", 13)} ${t("backendLab.clear")}
                  </button>
                  <button type="button" class="button secondary" data-diag-action="wh-stop" ${state.whBusy ? "disabled" : ""}>
                    ${icon("stop", 14)} ${t("backendLab.stop")}
                  </button>
                `
              : html`
                  <label class="diag-inline-field">
                    <span>Port</span>
                    <input type="number" class="diag-input" style="width: 96px;" min="0" max="65535" data-diag-input="wh-port" value="${state.whPort}" title="${t("backendLab.0AutomaticFreePort")}" />
                  </label>
                  <button type="button" class="button primary" data-diag-action="wh-start" ${state.whBusy ? "disabled" : ""}>
                    ${icon("play", 14)} ${t("backendLab.startCatcher")}
                  </button>
                `}
          </div>
        </div>

        <div class="diag-split">
          <div class="diag-card diag-list-pane">
            <div class="diag-pane-title">
              <strong>${t("backendLab.capturedWebhooks")} (${st.totalCount})</strong>
            </div>
            <div class="diag-list">
              ${st.events.length === 0
                ? html`<div class="diag-empty">${t("backendLab.noWebhooksCapturedYet")}</div>`
                : st.events.map(
                    (ev) => html`
                      <button
                        type="button"
                        class="diag-list-item ${active?.id === ev.id ? "active" : ""}"
                        data-diag-action="wh-select"
                        data-value="${ev.id}"
                      >
                        <div class="diag-item-line">
                          <span class="diag-method">${ev.method}</span>
                          <strong>${ev.path}</strong>
                        </div>
                        <span>${ev.sizeBytes} B · ${ev.receivedAt.slice(11, 19)} UTC</span>
                      </button>
                    `,
                  )}
            </div>
          </div>

          <div class="diag-card diag-detail-pane">
            ${active
              ? html`
                  <div class="diag-detail-head">
                    <div>
                      <h3><span class="diag-method">${active.method}</span> ${active.path}${active.query ? `?${active.query}` : ""}</h3>
                      <p class="diag-muted">${active.receivedAt} · ${active.sizeBytes} B · ${active.remoteAddr || "local"}</p>
                    </div>
                  </div>

                  <details class="diag-details" open>
                    <summary>${t("backendLab.headers")} (${Object.keys(active.headers || {}).length})</summary>
                    <pre class="diag-code">${Object.entries(active.headers || {})
                      .map(([k, v]) => `${k}: ${v.join(", ")}`)
                      .join("\n")}</pre>
                  </details>

                  <label class="diag-field">
                    <span>${t("backendLab.payloadEditableForReplay")}</span>
                    <textarea class="diag-textarea diag-mono" rows="6" data-diag-input="wh-body">${state.whEditBody}</textarea>
                  </label>

                  <div class="diag-subcard">
                    <h4>${t("backendLab.hmacSignatureVerificationStripe")}</h4>
                    <div class="diag-grid-2">
                      <label class="diag-field">
                        <span>${t("backendLab.signatureHeaderValue")}</span>
                        <input type="text" class="diag-input diag-mono" data-diag-input="wh-sig" value="${state.whHmacSignature}" placeholder="sha256=... or t=...,v1=..." />
                      </label>
                      <label class="diag-field">
                        <span>${t("backendLab.sharedSecret")}</span>
                        <input type="text" class="diag-input diag-mono" data-diag-input="wh-secret" value="${state.whHmacSecret}" placeholder="whsec_..." />
                      </label>
                    </div>
                    <div class="diag-card-row" style="margin-top: 8px;">
                      <select class="diag-input" style="width: 110px;" data-diag-input="wh-algo" aria-label="HMAC Algorithm">
                        <option value="sha256" ${state.whHmacAlgo === "sha256" ? "selected" : ""}>SHA-256</option>
                        <option value="sha512" ${state.whHmacAlgo === "sha512" ? "selected" : ""}>SHA-512</option>
                        <option value="sha1" ${state.whHmacAlgo === "sha1" ? "selected" : ""}>SHA-1</option>
                      </select>
                      <select class="diag-input" style="width: 100px;" data-diag-input="wh-enc" aria-label="HMAC Encoding">
                        <option value="hex" ${state.whHmacEncoding === "hex" ? "selected" : ""}>Hex</option>
                        <option value="base64" ${state.whHmacEncoding === "base64" ? "selected" : ""}>Base64</option>
                      </select>
                      <button type="button" class="button secondary" data-diag-action="wh-verify">
                        ${icon("check", 14)} ${t("backendLab.verifySignature")}
                      </button>
                      ${state.whHmacResult
                        ? html`
                            <span class="diag-badge ${state.whHmacResult.valid ? "ok" : "err"}">
                              ${state.whHmacResult.valid
                                ? t("backendLab.verified", { ok: state.whHmacResult.matchedFormat || "ok" })
                                : t("backendLab.invalidSignature")}
                            </span>
                          `
                        : ""}
                    </div>
                    ${state.whHmacResult?.expected
                      ? html`<p class="diag-muted diag-mono" style="margin: 6px 0 0; word-break: break-all;">${t("backendLab.expected")}: ${state.whHmacResult.expected}</p>`
                      : ""}
                  </div>

                  <div class="diag-subcard">
                    <h4>${t("backendLab.replayToLocalBackend")}</h4>
                    <div class="diag-card-row">
                      <input type="url" class="diag-input diag-grow diag-mono" data-diag-input="wh-replay-url" value="${state.whReplayUrl}" placeholder="http://127.0.0.1:8080/webhooks/stripe" aria-label="Replay target URL" />
                      <button type="button" class="button primary" data-diag-action="wh-replay" data-value="1" ${state.whReplayBusy ? "disabled" : ""}>
                        ${icon("play", 14)} ${t("backendLab.replay1")}
                      </button>
                      <button type="button" class="button secondary" data-diag-action="wh-replay" data-value="2" ${state.whReplayBusy ? "disabled" : ""}>
                        ${icon("refresh", 14)} ${t("backendLab.doubleDelivery2")}
                      </button>
                    </div>
                    ${state.whReplayResult
                      ? html`
                          <div class="diag-replay-results">
                            ${state.whReplayResult.count > 1
                              ? html`
                                  <span class="diag-badge ${state.whReplayResult.idempotentConsistent ? "ok" : "err"}">
                                    ${state.whReplayResult.idempotentConsistent
                                      ? t("backendLab.idempotencyBothDeliveriesReturned")
                                      : t("backendLab.idempotencyWarningResponsesDiffered")}
                                  </span>
                                `
                              : ""}
                            ${state.whReplayResult.attempts.map(
                              (a) => html`
                                <div class="diag-attempt-row">
                                  <strong>#${a.attempt}</strong>
                                  <span class="diag-badge ${!a.error && a.statusCode < 400 ? "ok" : "err"}">
                                    ${a.error ? t("backendLab.error") : `${a.statusCode}`}
                                  </span>
                                  <span class="diag-pill">${a.durationMs} ms</span>
                                  <span class="diag-mono">${a.error || a.bodyPreview || a.status}</span>
                                </div>
                              `,
                            )}
                          </div>
                        `
                      : ""}
                  </div>
                `
              : html`<div class="diag-empty">${t("backendLab.selectACapturedWebhook")}</div>`}
          </div>
        </div>
      </section>
    `;
  };

  const renderAuthLabTab = (): TrustedHTMLFragment => {
    const epochInfo = describeEpoch(state.devEpochInput);
    return html`
      <section class="diag-panel" aria-label="Auth, Crypto & Safe AI Export">
        <div class="diag-subtabs" style="margin-bottom: 10px;">
          <button type="button" class="diag-subtab ${state.authSubTab === "safe-ai" ? "active" : ""}" data-diag-action="auth-sub" data-value="safe-ai">
            ${t("backendLab.safeAiDebugExport")}
          </button>
          <button type="button" class="diag-subtab ${state.authSubTab === "jwt" ? "active" : ""}" data-diag-action="auth-sub" data-value="jwt">
            JWT ${t("backendLab.decodeVerify")}
          </button>
          <button type="button" class="diag-subtab ${state.authSubTab === "crypto" ? "active" : ""}" data-diag-action="auth-sub" data-value="crypto">
            ${t("backendLab.cryptoHashUuidCron")}
          </button>
        </div>

        ${state.authSubTab === "safe-ai"
          ? html`
              <div class="diag-card">
                <div class="diag-card-row" style="justify-content: space-between; margin-bottom: 8px;">
                  <div>
                    <strong>${t("backendLab.100LocalSecretRedaction")}</strong>
                  </div>
                  <button type="button" class="button secondary button-sm" data-diag-action="safe-from-request">
                    ${icon("request", 13)} ${t("backendLab.loadActiveRequest")}
                  </button>
                </div>

                <div class="diag-toggle-row">
                  <label class="diag-check"><input type="checkbox" data-diag-check="safe-tokens" ${state.safeMaskTokens ? "checked" : ""} /> <span>Bearer / JWT / Cookie</span></label>
                  <label class="diag-check"><input type="checkbox" data-diag-check="safe-secrets" ${state.safeMaskSecrets ? "checked" : ""} /> <span>API Key &amp; Secret</span></label>
                  <label class="diag-check"><input type="checkbox" data-diag-check="safe-pii" ${state.safeMaskPII ? "checked" : ""} /> <span>${t("backendLab.emailCard")}</span></label>
                  <label class="diag-check"><input type="checkbox" data-diag-check="safe-ips" ${state.safeMaskIPs ? "checked" : ""} /> <span>${t("backendLab.ipAddresses")}</span></label>
                  <label class="diag-check"><input type="checkbox" data-diag-check="safe-prompt" ${state.safeIncludePrompt ? "checked" : ""} /> <span>${t("backendLab.includeAiPrompt")}</span></label>
                </div>

                <div class="diag-grid-2" style="margin-top: 8px;">
                  <label class="diag-field">
                    <span class="diag-field-head">${t("backendLab.rawLogHttpTrace")}</span>
                    <textarea class="diag-textarea diag-mono" rows="11" data-diag-input="safe-raw" placeholder="POST https://api.example.com/v1/orders&#10;Authorization: Bearer eyJ...&#10;X-Api-Key: sk-...">${state.safeRawText}</textarea>
                  </label>
                  <div class="diag-field">
                    <div class="diag-card-row diag-field-head" style="justify-content: space-between;">
                      <span>${t("backendLab.redactedOutputMarkdown")}</span>
                      ${state.safeResult
                        ? html`
                            <div class="diag-card-row">
                              <span class="diag-badge ok">${t("backendLab.masked", { totalMasked: state.safeResult.totalMasked })}</span>
                              <button type="button" class="button primary button-sm" data-diag-action="safe-copy">
                                ${icon("copy", 13)} ${t("backendLab.copyForAi")}
                              </button>
                            </div>
                          `
                        : ""}
                    </div>
                    <pre class="diag-code diag-tall">${state.safeResult?.markdown || t("backendLab.redactedAiSafeMarkdown")}</pre>
                  </div>
                </div>

                <div class="diag-actions-row">
                  <button type="button" class="button primary" data-diag-action="safe-run">
                    ${icon("check", 14)} ${t("backendLab.redactBuildBundle")}
                  </button>
                </div>
              </div>
            `
          : state.authSubTab === "jwt"
            ? html`
                <div class="diag-card">
                  <label class="diag-field">
                    <span>JWT Token (${t("backendLab.decodedOfflineInstantly")})</span>
                    <textarea class="diag-textarea diag-mono" rows="3" data-diag-input="jwt-token" placeholder="eyJhbGciOiJSUzI1NiIsInR5cCI6IkpXVCJ9...">${state.jwtToken}</textarea>
                  </label>

                  ${state.jwtDecoded
                    ? html`
                        <div class="diag-grid-2" style="margin-top: 10px;">
                          <div>
                            <div class="diag-muted" style="margin-bottom: 4px;">Header (${state.jwtDecoded.algorithm || "?"})</div>
                            <pre class="diag-code">${prettyJSON(state.jwtDecoded.header)}</pre>
                          </div>
                          <div>
                            <div class="diag-muted" style="margin-bottom: 4px;">Payload ${state.jwtDecoded.expired ? html`<span class="diag-badge err">${t("backendLab.expired")}</span>` : html`<span class="diag-badge ok">${t("backendLab.active")}</span>`}</div>
                            <pre class="diag-code">${prettyJSON(state.jwtDecoded.payload)}</pre>
                          </div>
                        </div>
                      `
                    : ""}

                  <details class="diag-details" style="margin-top: 10px;">
                    <summary>${t("backendLab.signatureClaimsVerificationPem")}</summary>
                    <div class="diag-grid-2" style="margin-top: 8px;">
                      <label class="diag-field">
                        <span>Public Key (PEM)</span>
                        <textarea class="diag-textarea diag-mono" rows="3" data-diag-input="jwt-pem" placeholder="-----BEGIN PUBLIC KEY-----">${state.jwtPEM}</textarea>
                      </label>
                      <div style="display: grid; gap: 6px;">
                        <label class="diag-field">
                          <span>JWKS URL</span>
                          <input type="url" class="diag-input diag-mono" data-diag-input="jwt-jwks" value="${state.jwtJWKSURL}" placeholder="http://127.0.0.1:8080/.well-known/jwks.json" />
                        </label>
                        <div class="diag-grid-2">
                          <label class="diag-field">
                            <span>Expected Issuer (iss)</span>
                            <input type="text" class="diag-input" data-diag-input="jwt-iss" value="${state.jwtIssuer}" />
                          </label>
                          <label class="diag-field">
                            <span>Expected Audience (aud)</span>
                            <input type="text" class="diag-input" data-diag-input="jwt-aud" value="${state.jwtAudience}" />
                          </label>
                        </div>
                        <label class="diag-check"><input type="checkbox" data-diag-check="jwt-remote" ${state.jwtAllowRemoteJWKS ? "checked" : ""} /> <span>${t("backendLab.allowRemoteHttpsJwks")}</span></label>
                      </div>
                    </div>
                    <div class="diag-actions-row">
                      <button type="button" class="button primary" data-diag-action="jwt-verify" ${state.jwtBusy ? "disabled" : ""}>
                        ${icon("check", 14)} ${t("backendLab.verifySignature")}
                      </button>
                      ${state.jwtVerifyResult
                        ? html`
                            <span class="diag-badge ${state.jwtVerifyResult.signatureVerified && state.jwtVerifyResult.claimsMatched ? "ok" : "err"}">
                              ${state.jwtVerifyResult.status}
                            </span>
                          `
                        : ""}
                    </div>
                    ${state.jwtVerifyResult?.findings?.length
                      ? html`<pre class="diag-code">${state.jwtVerifyResult.findings.join("\n")}</pre>`
                      : ""}
                  </details>
                </div>
              `
            : html`
                <div class="diag-grid-2">
                  <div class="diag-card">
                    <h4 style="margin: 0 0 8px;">${t("backendLab.offlineHashHmacBase64")}</h4>
                    <div class="diag-card-row" style="margin-bottom: 8px;">
                      <select class="diag-input diag-grow" data-diag-input="crypto-op" aria-label="Crypto Operation">
                        <option value="hmac-sha256" ${state.cryptoOp === "hmac-sha256" ? "selected" : ""}>HMAC-SHA256</option>
                        <option value="hmac-sha512" ${state.cryptoOp === "hmac-sha512" ? "selected" : ""}>HMAC-SHA512</option>
                        <option value="sha256" ${state.cryptoOp === "sha256" ? "selected" : ""}>SHA-256</option>
                        <option value="sha512" ${state.cryptoOp === "sha512" ? "selected" : ""}>SHA-512</option>
                        <option value="base64-encode" ${state.cryptoOp === "base64-encode" ? "selected" : ""}>Base64 Encode</option>
                        <option value="base64-decode" ${state.cryptoOp === "base64-decode" ? "selected" : ""}>Base64 Decode</option>
                        <option value="base64url-encode" ${state.cryptoOp === "base64url-encode" ? "selected" : ""}>Base64URL Encode</option>
                        <option value="base64url-decode" ${state.cryptoOp === "base64url-decode" ? "selected" : ""}>Base64URL Decode</option>
                      </select>
                      <select class="diag-input" style="width: 96px;" data-diag-input="crypto-enc" aria-label="Output Encoding">
                        <option value="hex" ${state.cryptoEncoding === "hex" ? "selected" : ""}>Hex</option>
                        <option value="base64" ${state.cryptoEncoding === "base64" ? "selected" : ""}>Base64</option>
                      </select>
                    </div>
                    <label class="diag-field">
                      <span>${t("backendLab.input")}</span>
                      <textarea class="diag-textarea diag-mono" rows="4" data-diag-input="crypto-input" placeholder="${t("backendLab.textOrPayload")}">${state.cryptoInput}</textarea>
                    </label>
                    ${state.cryptoOp.startsWith("hmac-")
                      ? html`
                          <label class="diag-field" style="margin-top: 6px;">
                            <span>Secret</span>
                            <input type="text" class="diag-input diag-mono" data-diag-input="crypto-secret" value="${state.cryptoSecret}" />
                          </label>
                        `
                      : ""}
                    <div class="diag-actions-row">
                      <button type="button" class="button primary" data-diag-action="crypto-run">${icon("play", 14)} ${t("backendLab.compute")}</button>
                      ${state.cryptoResult?.ok
                        ? html`<button type="button" class="button secondary button-sm" data-diag-action="crypto-copy">${icon("copy", 13)} ${t("backendLab.copy")}</button>`
                        : ""}
                    </div>
                    ${state.cryptoResult
                      ? html`<pre class="diag-code">${state.cryptoResult.ok ? state.cryptoResult.output : state.cryptoResult.error}</pre>`
                      : ""}
                  </div>

                  <div class="diag-card" style="display: grid; gap: 12px; align-content: start;">
                    <div>
                      <h4 style="margin: 0 0 6px;">UUID v4 &amp; ULID</h4>
                      <div class="diag-kv-line">
                        <span>UUID v4</span>
                        <code class="diag-mono">${state.devUUID}</code>
                        <button type="button" class="button secondary button-sm" data-diag-action="copy-text" data-value="${state.devUUID}">${icon("copy", 12)}</button>
                      </div>
                      <div class="diag-kv-line" style="margin-top: 4px;">
                        <span>ULID</span>
                        <code class="diag-mono">${state.devULID}</code>
                        <button type="button" class="button secondary button-sm" data-diag-action="copy-text" data-value="${state.devULID}">${icon("copy", 12)}</button>
                      </div>
                      <button type="button" class="button secondary button-sm" style="margin-top: 6px;" data-diag-action="regen-ids">
                        ${icon("refresh", 12)} ${t("backendLab.regenerate")}
                      </button>
                    </div>

                    <div>
                      <h4 style="margin: 0 0 6px;">${t("backendLab.epochIso8601Timestamp")}</h4>
                      <div class="diag-card-row">
                        <input type="text" class="diag-input diag-grow diag-mono" data-diag-input="dev-epoch" value="${state.devEpochInput}" placeholder="1733300000 or 2026-12-04T08:00:00Z" />
                        <button type="button" class="button secondary button-sm" data-diag-action="epoch-now">${t("backendLab.now")}</button>
                      </div>
                      ${epochInfo.valid
                        ? html`
                            <div class="diag-muted diag-mono" style="margin-top: 6px; font-size: 11px; line-height: 1.6;">
                              ISO: ${epochInfo.iso}<br />
                              ${t("backendLab.local")}: ${epochInfo.local}<br />
                              s: ${epochInfo.seconds} · ms: ${epochInfo.millis}
                            </div>
                          `
                        : html`<div class="diag-muted" style="margin-top: 4px;">${t("backendLab.invalidTimestamp")}</div>`}
                    </div>

                    <div>
                      <h4 style="margin: 0 0 6px;">${t("backendLab.cronExpressionExplainer")}</h4>
                      <input type="text" class="diag-input diag-mono" data-diag-input="dev-cron" value="${state.devCronInput}" placeholder="*/15 * * * *" />
                      <p class="diag-muted" style="margin: 6px 0 0;">${explainCron(state.devCronInput)}</p>
                    </div>
                  </div>
                </div>
              `}
      </section>
    `;
  };

  const render = () => {
    if (disposed) return;
    setHTML(
      root,
      html`
        <div class="tool-workspace diag-workbench" data-diagnostics-workspace>
          <header class="diag-topbar">
            <div class="diag-topbar-title">
              <h1>${t("backendLab.backendLab")}</h1>
              <p>${t("backendLab.mcpInspectorWebhookCatcher")}</p>
            </div>
            <nav class="diag-mode-tabs" role="tablist" aria-label="Diagnostics tools">
              <button
                type="button"
                role="tab"
                aria-selected="${state.tab === "mcp"}"
                class="diag-mode-tab ${state.tab === "mcp" ? "active" : ""}"
                data-diag-action="tab"
                data-value="mcp"
              >${icon("terminal", 14)} MCP Inspector</button>
              <button
                type="button"
                role="tab"
                aria-selected="${state.tab === "webhook"}"
                class="diag-mode-tab ${state.tab === "webhook" ? "active" : ""}"
                data-diag-action="tab"
                data-value="webhook"
              >${icon("protocols", 14)} Webhook Catcher ${state.whStatus.running ? html`<span class="diag-dot"></span>` : ""}</button>
              <button
                type="button"
                role="tab"
                aria-selected="${state.tab === "auth-lab"}"
                class="diag-mode-tab ${state.tab === "auth-lab" ? "active" : ""}"
                data-diag-action="tab"
                data-value="auth-lab"
              >${icon("activity", 14)} ${t("backendLab.safeAiAuthLab")}</button>
            </nav>
          </header>

          ${noticeMarkup(state.notice)}

          <div class="diag-body">
            ${state.tab === "mcp"
              ? renderMCPTab()
              : state.tab === "webhook"
                ? renderWebhookTab()
                : renderAuthLabTab()}
          </div>
        </div>
      `,
    );
  };

  // --- Event Handlers ---

  lifecycle.listen(root, "input", (event) => {
    const target = event.target;
    if (!(target instanceof HTMLInputElement || target instanceof HTMLTextAreaElement || target instanceof HTMLSelectElement)) {
      return;
    }
    const mcpField = target.dataset.mcpField;
    if (mcpField) {
      state.mcpFormValues[mcpField] = target.value;
      const tool = selectedTool();
      if (tool) {
        const fields = extractSchemaFields(tool.inputSchema);
        state.mcpRawArgs = JSON.stringify(buildArgumentsFromForm(fields, state.mcpFormValues), null, 2);
      }
      return;
    }

    switch (target.dataset.diagInput) {
      case "mcp-url": state.mcpURL = target.value; break;
      case "mcp-headers": state.mcpHeadersText = target.value; break;
      case "mcp-command": state.mcpCommand = target.value; break;
      case "mcp-args": state.mcpArgsText = target.value; break;
      case "mcp-env": state.mcpEnvText = target.value; break;
      case "mcp-timeout": state.mcpTimeoutMs = Number(target.value) || 15_000; break;
      case "mcp-raw-args": state.mcpRawArgs = target.value; break;
      case "wh-port": state.whPort = target.value; break;
      case "wh-body": state.whEditBody = target.value; break;
      case "wh-sig": state.whHmacSignature = target.value; break;
      case "wh-secret": state.whHmacSecret = target.value; break;
      case "wh-algo": state.whHmacAlgo = target.value as DiagnosticsState["whHmacAlgo"]; break;
      case "wh-enc": state.whHmacEncoding = target.value as DiagnosticsState["whHmacEncoding"]; break;
      case "wh-replay-url": state.whReplayUrl = target.value; break;
      case "safe-raw": state.safeRawText = target.value; break;
      case "jwt-token":
        state.jwtToken = target.value;
        try {
          state.jwtDecoded = target.value.trim() ? analyzeJWT(target.value.trim()) : null;
        } catch {
          state.jwtDecoded = null;
        }
        render();
        break;
      case "jwt-pem": state.jwtPEM = target.value; break;
      case "jwt-jwks": state.jwtJWKSURL = target.value; break;
      case "jwt-iss": state.jwtIssuer = target.value; break;
      case "jwt-aud": state.jwtAudience = target.value; break;
      case "crypto-op":
        state.cryptoOp = target.value as CryptoInput["operation"];
        render();
        break;
      case "crypto-enc": state.cryptoEncoding = target.value as "hex" | "base64"; break;
      case "crypto-input": state.cryptoInput = target.value; break;
      case "crypto-secret": state.cryptoSecret = target.value; break;
      case "dev-epoch": state.devEpochInput = target.value; render(); break;
      case "dev-cron": state.devCronInput = target.value; render(); break;
    }
  });

  lifecycle.listen(root, "change", (event) => {
    const target = event.target;
    if (!(target instanceof HTMLInputElement)) return;
    switch (target.dataset.diagCheck) {
      case "safe-tokens": state.safeMaskTokens = target.checked; break;
      case "safe-secrets": state.safeMaskSecrets = target.checked; break;
      case "safe-pii": state.safeMaskPII = target.checked; break;
      case "safe-ips": state.safeMaskIPs = target.checked; break;
      case "safe-prompt": state.safeIncludePrompt = target.checked; break;
      case "jwt-remote": state.jwtAllowRemoteJWKS = target.checked; break;
    }
  });

  lifecycle.listen(root, "click", async (event) => {
    const btn = eventElement<HTMLElement>(event, "[data-diag-action]");
    if (!btn) return;
    const action = btn.dataset.diagAction;
    const value = btn.dataset.value ?? "";
    state.notice = null;

    switch (action) {
      case "tab":
        state.tab = value as DiagnosticsTab;
        if (state.tab === "webhook") void syncWebhookStatus();
        render();
        return;
      case "mcp-transport":
        state.mcpTransport = value as MCPTransport;
        render();
        return;
      case "mcp-cat":
        state.mcpCatalogTab = value as MCPCatalogTab;
        state.mcpSelectedName = "";
        initMCPFormForSelection();
        render();
        return;
      case "mcp-select":
        state.mcpSelectedName = value;
        initMCPFormForSelection();
        render();
        return;
      case "mcp-arg-mode":
        state.mcpArgMode = value as "form" | "json";
        render();
        return;
      case "mcp-toggle-wire":
        state.mcpShowWire = !state.mcpShowWire;
        render();
        return;
      case "mcp-inspect": {
        state.mcpBusy = true;
        render();
        try {
          const res = await backend.inspectMCP({
            transport: state.mcpTransport,
            url: state.mcpURL.trim(),
            headers: parseKeyValueLines(state.mcpHeadersText, ":"),
            command: state.mcpCommand.trim(),
            args: splitCommandArgs(state.mcpArgsText),
            env: parseKeyValueLines(state.mcpEnvText, "="),
            timeoutMs: state.mcpTimeoutMs,
          });
          if (disposed) return;
          state.mcpInspect = res;
          if (!res.ok) {
            state.notice = { tone: "error", text: res.error || t("backendLab.mcpConnectionFailed") };
          } else {
            state.mcpCatalogTab = res.tools.length > 0 ? "tools" : res.resources.length > 0 ? "resources" : "prompts";
            state.mcpSelectedName = "";
            initMCPFormForSelection();
          }
        } catch (err) {
          state.notice = { tone: "error", text: String(err) };
        } finally {
          state.mcpBusy = false;
          render();
        }
        return;
      }
      case "mcp-call": {
        const kind = state.mcpCatalogTab === "tools" ? "tool" : state.mcpCatalogTab === "resources" ? "resource" : "prompt";
        let args: Record<string, unknown> = {};
        if (kind === "tool") {
          if (state.mcpArgMode === "json") {
            try {
              args = JSON.parse(state.mcpRawArgs || "{}");
            } catch {
              state.notice = { tone: "error", text: t("backendLab.invalidJsonArguments") };
              render();
              return;
            }
          } else {
            const tool = selectedTool();
            args = buildArgumentsFromForm(extractSchemaFields(tool?.inputSchema), state.mcpFormValues);
          }
        } else if (kind === "prompt") {
          args = { ...state.mcpFormValues };
        }
        state.mcpCallBusy = true;
        render();
        try {
          const res = await backend.callMCP({
            transport: state.mcpTransport,
            url: state.mcpURL.trim(),
            headers: parseKeyValueLines(state.mcpHeadersText, ":"),
            command: state.mcpCommand.trim(),
            args: splitCommandArgs(state.mcpArgsText),
            env: parseKeyValueLines(state.mcpEnvText, "="),
            timeoutMs: state.mcpTimeoutMs,
            kind,
            name: kind !== "resource" ? state.mcpSelectedName : undefined,
            uri: kind === "resource" ? state.mcpSelectedName : undefined,
            arguments: args,
          });
          if (disposed) return;
          state.mcpCallResult = res;
        } catch (err) {
          state.notice = { tone: "error", text: String(err) };
        } finally {
          state.mcpCallBusy = false;
          render();
        }
        return;
      }
      case "copy-mcp-result":
        if (state.mcpCallResult) {
          await copyText(state.mcpCallResult.error || prettyJSON(state.mcpCallResult.result));
          state.notice = { tone: "success", text: t("backendLab.mcpResultCopied") };
          render();
        }
        return;

      // --- Webhook Catcher ---
      case "wh-start": {
        state.whBusy = true;
        render();
        try {
          const res = await backend.startWebhookCatcher(Number(state.whPort) || 0);
          if (disposed) return;
          state.whStatus = res;
          if (res.error) state.notice = { tone: "error", text: res.error };
          else startWebhookPolling();
        } finally {
          state.whBusy = false;
          render();
        }
        return;
      }
      case "wh-stop":
        stopWebhookPolling();
        state.whStatus = await backend.stopWebhookCatcher();
        render();
        return;
      case "wh-clear":
        state.whStatus = await backend.clearWebhookEvents();
        selectWebhookEvent(undefined);
        state.whReplayResult = null;
        render();
        return;
      case "wh-copy-url":
        if (state.whStatus.url) {
          await copyText(state.whStatus.url);
          state.notice = { tone: "success", text: t("backendLab.webhookUrlCopied") };
          render();
        }
        return;
      case "wh-sample": {
        const res = await backend.sendSampleWebhook(value, state.whHmacSecret);
        if (!res.ok) {
          state.notice = { tone: "error", text: res.error || t("backendLab.failedToSendSample") };
        } else {
          state.whStatus = await backend.getWebhookCatcher();
          if (res.event) selectWebhookEvent(res.event);
        }
        render();
        return;
      }
      case "wh-select": {
        const found = state.whStatus.events.find((e) => e.id === value);
        selectWebhookEvent(found);
        state.whReplayResult = null;
        render();
        return;
      }
      case "wh-verify": {
        state.whHmacResult = await backend.verifyWebhookHMAC({
          payload: state.whEditBody,
          secret: state.whHmacSecret,
          signature: state.whHmacSignature,
          algorithm: state.whHmacAlgo,
          encoding: state.whHmacEncoding,
        });
        if (state.whHmacResult.error) {
          state.notice = { tone: "error", text: state.whHmacResult.error };
        }
        render();
        return;
      }
      case "wh-replay": {
        const ev = selectedWebhook();
        const headers: Record<string, string> = {};
        if (ev) {
          for (const [k, vals] of Object.entries(ev.headers || {})) {
            if (vals[0]) headers[k] = vals[0];
          }
        }
        state.whReplayBusy = true;
        render();
        try {
          state.whReplayResult = await backend.replayWebhook({
            targetUrl: state.whReplayUrl.trim(),
            method: ev?.method || "POST",
            headers,
            body: state.whEditBody,
            count: Number(value) || 1,
          });
          if (state.whReplayResult.error) {
            state.notice = { tone: "error", text: state.whReplayResult.error };
          }
        } finally {
          state.whReplayBusy = false;
          render();
        }
        return;
      }

      // --- Auth / Crypto / Safe AI ---
      case "auth-sub":
        state.authSubTab = value as AuthSubTab;
        render();
        return;
      case "safe-from-request": {
        const text = captureActiveRequestText();
        if (!text) {
          state.notice = { tone: "info", text: t("backendLab.noActiveRequestTab") };
        } else {
          state.safeRawText = text;
        }
        render();
        return;
      }
      case "safe-run":
        if (!state.safeRawText.trim()) {
          state.notice = { tone: "info", text: t("backendLab.enterTextOrLoad") };
          render();
          return;
        }
        state.safeResult = await backend.buildSafeAIBundle({
          title: state.safeTitle,
          rawText: state.safeRawText,
          maskTokens: state.safeMaskTokens,
          maskSecrets: state.safeMaskSecrets,
          maskPII: state.safeMaskPII,
          maskIPs: state.safeMaskIPs,
          locale: getLocale(),
          includePrompt: state.safeIncludePrompt,
        });
        render();
        return;
      case "safe-copy":
        if (state.safeResult?.markdown) {
          await copyText(state.safeResult.markdown);
          state.notice = { tone: "success", text: t("backendLab.redactedAiBundleCopied") };
          render();
        }
        return;
      case "jwt-verify": {
        state.jwtBusy = true;
        render();
        try {
          state.jwtVerifyResult = await backend.verifyJWT({
            operationId: `jwt-${Date.now()}`,
            token: state.jwtToken.trim(),
            pem: state.jwtPEM.trim(),
            jwksUrl: state.jwtJWKSURL.trim(),
            expectedIssuer: state.jwtIssuer.trim(),
            expectedAudience: state.jwtAudience.trim(),
            allowRemoteJwks: state.jwtAllowRemoteJWKS,
            timeoutMs: 10_000,
          });
        } finally {
          state.jwtBusy = false;
          render();
        }
        return;
      }
      case "crypto-run":
        state.cryptoResult = await backend.computeCrypto({
          operation: state.cryptoOp,
          input: state.cryptoInput,
          secret: state.cryptoSecret,
          encoding: state.cryptoEncoding,
        });
        render();
        return;
      case "crypto-copy":
        if (state.cryptoResult?.output) {
          await copyText(state.cryptoResult.output);
          state.notice = { tone: "success", text: t("backendLab.resultCopied") };
          render();
        }
        return;
      case "regen-ids":
        state.devUUID = generateUUIDv4();
        state.devULID = generateULID();
        render();
        return;
      case "epoch-now":
        state.devEpochInput = String(Math.floor(Date.now() / 1000));
        render();
        return;
      case "copy-text":
        if (value) {
          await copyText(value);
          state.notice = { tone: "success", text: t("backendLab.copiedToClipboard") };
          render();
        }
        return;
    }
  });

  lifecycle.add(subscribeLocale(() => render()));
  lifecycle.add(() => {
    disposed = true;
    stopWebhookPolling();
    root.replaceChildren();
  });

  render();
  return lifecycle;
}
