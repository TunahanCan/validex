import { html, type TrustedHTMLFragment } from "../../core/dom.js";
import { icon } from "../../core/icons.js";
import { t } from "../../i18n/locale.js";
import type { HTTPMethod } from "../../lib/types.js";
import type { RequestHistoryEntry } from "../../stores/workspace.js";

export interface SidebarHistoryUIState {
  search: string;
  methodFilter: string;
}

const historyMethodFilters = ["ALL", "GET", "POST", "PUT", "DELETE"] as const;

function historyDayBucket(timestamp: string): "today" | "yesterday" | "earlier" {
  const date = new Date(timestamp);
  if (Number.isNaN(date.getTime())) return "earlier";
  const now = new Date();
  const startOfToday = new Date(
    now.getFullYear(),
    now.getMonth(),
    now.getDate(),
  ).getTime();
  const startOfYesterday = startOfToday - 24 * 60 * 60 * 1000;
  const time = date.getTime();
  if (time >= startOfToday) return "today";
  if (time >= startOfYesterday) return "yesterday";
  return "earlier";
}

function formatHistoryTime(timestamp: string): string {
  const date = new Date(timestamp);
  if (Number.isNaN(date.getTime())) return "";
  return date.toLocaleTimeString([], { hour: "2-digit", minute: "2-digit" });
}

function historyStatusTone(entry: RequestHistoryEntry): string {
  if (entry.errorMessage && !entry.statusCode) return "error";
  const code = entry.statusCode ?? 0;
  if (code >= 200 && code < 300) return "ok";
  if (code >= 300 && code < 400) return "info";
  if (code >= 400 && code < 500) return "warn";
  if (code >= 500) return "error";
  return "neutral";
}

function displayURL(entry: RequestHistoryEntry): string {
  const raw = entry.url || entry.resolvedUrl || "";
  if (!raw) return entry.name;
  try {
    const parsed = new URL(raw);
    const path = `${parsed.pathname}${parsed.search}`;
    return path === "/" ? parsed.host : `${parsed.host}${path}`;
  } catch {
    return raw;
  }
}

function historyRowMarkup(entry: RequestHistoryEntry): TrustedHTMLFragment {
  const method = entry.method as HTTPMethod;
  const tone = historyStatusTone(entry);
  const statusLabel = entry.statusCode
    ? String(entry.statusCode)
    : t("sidebar.history.errorBadge");
  const durationLabel =
    typeof entry.durationMs === "number"
      ? `${Math.round(entry.durationMs)} ms`
      : "";
  const timeLabel = formatHistoryTime(entry.timestamp);
  const urlText = displayURL(entry);

  return html`
    <div class="history-item" data-history-id="${entry.id}">
      <button
        type="button"
        class="history-item-main"
        data-action="open-history-entry"
        data-history-id="${entry.id}"
        title="${entry.url || entry.name}"
      >
        <div class="history-item-top">
          <span
            class="method-badge method-${method.toLowerCase()} method-compact"
          >
            ${method}
          </span>
          <span class="history-item-url">${urlText}</span>
        </div>
        <div class="history-item-meta">
          <span class="history-status-pill tone-${tone}">${statusLabel}</span>
          ${durationLabel
            ? html`<span class="history-meta-text">${durationLabel}</span>`
            : ""}
          ${timeLabel
            ? html`<span class="history-meta-time">${timeLabel}</span>`
            : ""}
        </div>
      </button>
      <div class="history-item-actions">
        <button
          type="button"
          class="icon-button history-action-btn"
          data-action="save-history-entry"
          data-history-id="${entry.id}"
          aria-label="${t("sidebar.history.saveToCollection")}"
          title="${t("sidebar.history.saveToCollection")}"
        >
          ${icon("save", 12)}
        </button>
        <button
          type="button"
          class="icon-button history-action-btn history-delete-btn"
          data-action="delete-history-entry"
          data-history-id="${entry.id}"
          aria-label="${t("sidebar.history.delete")}"
          title="${t("sidebar.history.delete")}"
        >
          ${icon("close", 12)}
        </button>
      </div>
    </div>
  `;
}

export function historyPanelMarkup(
  entries: readonly RequestHistoryEntry[],
  ui: SidebarHistoryUIState,
): TrustedHTMLFragment {
  const normalizedQuery = ui.search.trim().toLowerCase();
  const methodFilter = ui.methodFilter || "ALL";

  const filtered = entries.filter((entry) => {
    if (methodFilter !== "ALL" && entry.method.toUpperCase() !== methodFilter) {
      return false;
    }
    if (!normalizedQuery) return true;
    const haystack = [
      entry.method,
      entry.url,
      entry.resolvedUrl ?? "",
      entry.name,
      entry.statusCode ? String(entry.statusCode) : "",
      entry.errorMessage ?? "",
    ]
      .join(" ")
      .toLowerCase();
    return haystack.includes(normalizedQuery);
  });

  const groups: Array<{
    key: "today" | "yesterday" | "earlier";
    label: string;
    items: RequestHistoryEntry[];
  }> = [
    { key: "today", label: t("sidebar.history.today"), items: [] },
    { key: "yesterday", label: t("sidebar.history.yesterday"), items: [] },
    { key: "earlier", label: t("sidebar.history.earlier"), items: [] },
  ];
  for (const entry of filtered) {
    const bucket = historyDayBucket(entry.timestamp);
    const group = groups.find((candidate) => candidate.key === bucket);
    group?.items.push(entry);
  }
  const nonEmptyGroups = groups.filter((group) => group.items.length > 0);

  return html`
    <div class="sidebar-history-panel">
      <div class="sidebar-toolbar history-toolbar">
        <label class="sidebar-search">
          ${icon("search", 13)}
          <input
            type="search"
            value="${ui.search}"
            placeholder="${t("sidebar.history.searchPlaceholder")}"
            aria-label="${t("sidebar.history.searchPlaceholder")}"
            data-history-search
            data-focus="history:search"
          />
        </label>
        ${entries.length > 0
          ? html`
              <button
                type="button"
                class="button secondary button-sm history-clear-btn"
                data-action="clear-history"
                title="${t("sidebar.history.clear")}"
              >
                ${icon("trash", 12)}
                <span>${t("sidebar.history.clear")}</span>
              </button>
            `
          : ""}
      </div>

      <div class="history-method-pills" role="group">
        ${historyMethodFilters.map(
          (method) => html`
            <button
              type="button"
              class="history-method-pill${methodFilter === method
                ? " active"
                : ""}"
              data-action="filter-history-method"
              data-method="${method}"
            >
              ${method === "ALL" ? t("sidebar.history.allMethods") : method}
            </button>
          `,
        )}
      </div>

      <div class="history-scroll" data-scroll-kind="history">
        ${entries.length === 0
          ? html`
              <div class="sidebar-empty-card">
                ${icon("history", 22)}
                <strong>${t("sidebar.history.emptyTitle")}</strong>
                <p>${t("sidebar.history.emptyBody")}</p>
              </div>
            `
          : nonEmptyGroups.length === 0
            ? html`
                <div class="sidebar-empty-card">
                  ${icon("search", 20)}
                  <strong>${t("sidebar.history.noMatchesTitle")}</strong>
                  <p>${t("sidebar.history.noMatchesBody")}</p>
                </div>
              `
            : nonEmptyGroups.map(
                (group) => html`
                  <div class="history-group">
                    <div class="history-group-heading">
                      <span>${group.label}</span>
                      <span class="env-var-count">${group.items.length}</span>
                    </div>
                    <div class="history-group-list">
                      ${group.items.map((entry) => historyRowMarkup(entry))}
                    </div>
                  </div>
                `,
              )}
      </div>
    </div>
  `;
}
