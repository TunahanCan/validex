import { html, type TrustedHTMLFragment } from "../../core/dom.js";
import { icon } from "../../core/icons.js";
import { t } from "../../i18n/locale.js";
import { localizedBootstrapEnvironmentName } from "../../lib/bootstrap.js";
import {
  allWorkspaceEnvironments,
  ENVIRONMENT_COLORS,
  environmentVariablesForEntry,
  resolveWorkspaceVariables,
  type ResolvedEnvironmentEntry,
} from "../../lib/environments.js";
import { isSecretKey } from "../../lib/secrets.js";
import { DYNAMIC_VARIABLE_SPECS } from "../../lib/templateVariables.js";
import type { BootstrapData } from "../../lib/types.js";
import type {
  EnvironmentColor,
  WorkspaceState,
} from "../../stores/workspace.js";

export interface EnvVarDraft {
  key: string;
  value: string;
}

export interface SidebarEnvironmentsUIState {
  expandedEnvIds: ReadonlySet<string>;
  globalsExpanded: boolean;
  dynamicExpanded: boolean;
  creatingEnv: boolean;
  creatingEnvColor: EnvironmentColor;
  revealedSecrets: ReadonlySet<string>;
  drafts: ReadonlyMap<string, EnvVarDraft>;
  search: string;
}

function variableRowMarkup(
  scope: string,
  key: string,
  value: string,
  revealedSecrets: ReadonlySet<string>,
  options: {
    keyEditable: boolean;
    removable: boolean;
    shadowedBy?: string;
  },
): TrustedHTMLFragment {
  const secret = isSecretKey(key);
  const secretID = `${scope}:${key}`;
  const revealed = revealedSecrets.has(secretID);
  const inputType = secret && !revealed ? "password" : "text";
  const shadowed = Boolean(options.shadowedBy);

  return html`
    <div
      class="env-var-row${shadowed ? " is-shadowed" : ""}"
      data-env-var-scope="${scope}"
      data-env-var-key="${key}"
      title="${shadowed
        ? t("sidebar.env.overriddenBy", { env: options.shadowedBy ?? "" })
        : ""}"
    >
      <div class="env-var-head">
        ${options.keyEditable
          ? html`
              <input
                type="text"
                class="env-var-key-input"
                value="${key}"
                title="${shadowed
                  ? t("sidebar.env.overriddenBy", {
                      env: options.shadowedBy ?? "",
                    })
                  : key}"
                data-env-var-key-edit-scope="${scope}"
                data-env-var-key-edit-old="${key}"
                data-focus="env:key:${scope}:${key}"
                aria-label="${t("sidebar.env.varKeyPlaceholder")}"
                spellcheck="false"
                autocomplete="off"
              />
            `
          : html`<span class="env-var-key" title="${key}">${key}</span>`}
        <div class="env-var-actions">
          <button
            type="button"
            class="icon-button env-var-icon-btn env-var-copy-btn"
            data-action="copy-env-token"
            data-var-key="${key}"
            aria-label="${t("sidebar.env.copyToken", { key })}"
            title="${t("sidebar.env.copyToken", { key })}"
          >
            ${icon("copy", 11)}
          </button>
          ${secret
            ? html`
                <button
                  type="button"
                  class="icon-button env-var-icon-btn"
                  data-action="toggle-env-secret"
                  data-secret-id="${secretID}"
                  aria-label="${revealed
                    ? t("sidebar.env.hideValue")
                    : t("sidebar.env.revealValue")}"
                  title="${revealed
                    ? t("sidebar.env.hideValue")
                    : t("sidebar.env.revealValue")}"
                >
                  ${icon(revealed ? "eye-off" : "eye", 12)}
                </button>
              `
            : ""}
          ${options.removable
            ? html`
                <button
                  type="button"
                  class="icon-button env-var-icon-btn env-var-remove-btn"
                  data-action="remove-env-var"
                  data-env-var-scope="${scope}"
                  data-env-var-key="${key}"
                  aria-label="${t("sidebar.env.removeVariable")}"
                  title="${t("sidebar.env.removeVariable")}"
                >
                  ${icon("close", 12)}
                </button>
              `
            : ""}
        </div>
      </div>
      <div class="env-var-value-wrap">
        <input
          type="${inputType}"
          class="env-var-input"
          value="${value}"
          title="${secret && !revealed ? "" : value}"
          data-env-var-edit-scope="${scope}"
          data-env-var-edit-key="${key}"
          data-focus="env:val:${scope}:${key}"
          aria-label="${key}"
          spellcheck="false"
          autocomplete="off"
        />
      </div>
    </div>
  `;
}

function addVariableFormMarkup(
  scope: string,
  draft?: EnvVarDraft,
): TrustedHTMLFragment {
  return html`
    <form
      class="env-var-add-form"
      data-env-add-var-form="${scope}"
    >
      <input
        type="text"
        name="key"
        value="${draft?.key ?? ""}"
        class="env-var-add-input"
        data-env-draft-scope="${scope}"
        data-env-draft-field="key"
        data-focus="env:draft-key:${scope}"
        placeholder="${t("sidebar.env.varKeyPlaceholder")}"
        aria-label="${t("sidebar.env.varKeyPlaceholder")}"
        spellcheck="false"
        autocomplete="off"
      />
      <div class="env-var-add-value-row">
        <input
          type="text"
          name="value"
          value="${draft?.value ?? ""}"
          class="env-var-add-input"
          data-env-draft-scope="${scope}"
          data-env-draft-field="value"
          data-focus="env:draft-val:${scope}"
          placeholder="${t("sidebar.env.varValuePlaceholder")}"
          aria-label="${t("sidebar.env.varValuePlaceholder")}"
          spellcheck="false"
          autocomplete="off"
        />
        <button
          type="submit"
          class="env-var-add-submit"
          aria-label="${t("sidebar.env.addVariable")}"
          title="${t("sidebar.env.addVariable")}"
        >
          ${icon("plus", 13)}
        </button>
      </div>
    </form>
  `;
}

function matchesEnvQuery(
  query: string,
  key: string,
  value: string,
): boolean {
  if (!query) return true;
  if (key.toLowerCase().includes(query)) return true;
  if (!isSecretKey(key) && value.toLowerCase().includes(query)) return true;
  return false;
}

function environmentCardMarkup(
  entry: ResolvedEnvironmentEntry,
  workspace: WorkspaceState,
  ui: SidebarEnvironmentsUIState,
  normalizedQuery: string,
): TrustedHTMLFragment | "" {
  const isActive = workspace.activeEnvironmentID === entry.id;
  const displayName = entry.isCustom
    ? entry.name
    : localizedBootstrapEnvironmentName(entry);
  const vars = environmentVariablesForEntry(
    entry,
    workspace.environmentVariables,
  );
  const allEntries = Object.entries(vars);
  const nameMatches =
    !normalizedQuery || displayName.toLowerCase().includes(normalizedQuery);
  const filteredEntries = nameMatches
    ? allEntries
    : allEntries.filter(([k, v]) => matchesEnvQuery(normalizedQuery, k, v));

  if (normalizedQuery && !nameMatches && filteredEntries.length === 0) {
    return "";
  }

  const isNone = entry.id === "none";
  const isExpanded =
    !isNone &&
    (ui.expandedEnvIds.has(entry.id) ||
      (Boolean(normalizedQuery) && filteredEntries.length > 0));
  const builtInDefaults = entry.isCustom ? {} : (entry.variables ?? {});
  const overrides = workspace.environmentVariables[entry.id] ?? {};

  return html`
    <div
      class="env-card env-tone-${entry.color}${isActive
        ? " is-active"
        : ""}${isExpanded ? " is-expanded" : ""}"
      data-env-card="${entry.id}"
      data-env-color="${entry.color}"
    >
      <div class="env-card-header">
        ${!isNone
          ? html`
              <button
                type="button"
                class="env-card-expand"
                data-action="toggle-env-expand"
                data-env-id="${entry.id}"
                aria-expanded="${isExpanded ? "true" : "false"}"
                aria-label="${displayName}"
              >
                ${icon(isExpanded ? "chevron-down" : "chevron-right", 13)}
              </button>
            `
          : html`<span class="env-card-expand-spacer" aria-hidden="true"></span>`}
        <button
          type="button"
          class="env-card-select"
          data-action="activate-env"
          data-env-id="${entry.id}"
          title="${isActive
            ? t("sidebar.env.active")
            : t("sidebar.env.setActive")}"
        >
          <span
            class="env-active-dot env-color-${entry.color}${isActive
              ? " active"
              : ""}"
            aria-hidden="true"
          ></span>
          <span class="env-card-name" title="${displayName}">${displayName}</span>
          ${!isNone
            ? html`<span class="env-var-count">${allEntries.length}</span>`
            : ""}
        </button>
        ${!isNone
          ? html`
              <div class="env-card-actions">
                <button
                  type="button"
                  class="icon-button env-card-action-btn"
                  data-action="open-wide-env-editor"
                  data-env-scope="${entry.id}"
                  aria-label="${t("sidebar.env.openWideEditor")}"
                  title="${t("sidebar.env.openWideEditor")}"
                >
                  ${icon("maximize", 11)}
                </button>
                <button
                  type="button"
                  class="icon-button env-card-action-btn"
                  data-action="duplicate-env"
                  data-env-id="${entry.id}"
                  aria-label="${t("sidebar.env.duplicate")}"
                  title="${t("sidebar.env.duplicate")}"
                >
                  ${icon("copy", 12)}
                </button>
                ${entry.isCustom
                  ? html`
                      <button
                        type="button"
                        class="icon-button env-card-action-btn"
                        data-action="rename-env"
                        data-env-id="${entry.id}"
                        aria-label="${t("sidebar.env.rename")}"
                        title="${t("sidebar.env.rename")}"
                      >
                        ${icon("edit", 12)}
                      </button>
                      <button
                        type="button"
                        class="icon-button env-card-action-btn env-card-delete-btn"
                        data-action="delete-env"
                        data-env-id="${entry.id}"
                        aria-label="${t("sidebar.env.delete")}"
                        title="${t("sidebar.env.delete")}"
                      >
                        ${icon("trash", 12)}
                      </button>
                    `
                  : ""}
              </div>
            `
          : ""}
      </div>
      ${isExpanded && !isNone
        ? html`
            <div class="env-card-body">
              ${filteredEntries.length > 0
                ? html`
                    <div class="env-var-list">
                      ${filteredEntries.map(([key, value]) => {
                        const isBuiltInDefault =
                          Object.prototype.hasOwnProperty.call(
                            builtInDefaults,
                            key,
                          );
                        const isOverridden =
                          Object.prototype.hasOwnProperty.call(overrides, key);
                        return variableRowMarkup(
                          entry.id,
                          key,
                          value,
                          ui.revealedSecrets,
                          {
                            keyEditable: entry.isCustom || !isBuiltInDefault,
                            removable:
                              entry.isCustom ||
                              !isBuiltInDefault ||
                              isOverridden,
                          },
                        );
                      })}
                    </div>
                  `
                : html`
                    <p class="env-var-empty">
                      ${t("sidebar.env.noVariables")}
                    </p>
                  `}
              ${addVariableFormMarkup(entry.id, ui.drafts.get(entry.id))}
            </div>
          `
        : ""}
    </div>
  `;
}

export function environmentsPanelMarkup(
  bootstrap: BootstrapData,
  workspace: WorkspaceState,
  ui: SidebarEnvironmentsUIState,
): TrustedHTMLFragment {
  const environments = allWorkspaceEnvironments(bootstrap, workspace);
  const resolved = resolveWorkspaceVariables(bootstrap, workspace);
  const normalizedQuery = ui.search.trim().toLowerCase();
  const allGlobalEntries = Object.entries(workspace.globalVariables ?? {});
  const filteredGlobalEntries = normalizedQuery
    ? allGlobalEntries.filter(([k, v]) =>
        matchesEnvQuery(normalizedQuery, k, v),
      )
    : allGlobalEntries;
  const activeEnvName =
    resolved.environmentID !== "none" ? resolved.environmentName : "";
  const globalsShownExpanded =
    ui.globalsExpanded ||
    (Boolean(normalizedQuery) && filteredGlobalEntries.length > 0);

  return html`
    <div class="sidebar-env-panel" data-scroll-kind="environments">
      <div class="env-search-row">
        <label class="sidebar-search">
          ${icon("search", 13)}
          <input
            type="search"
            value="${ui.search}"
            placeholder="${t("sidebar.env.searchPlaceholder")}"
            aria-label="${t("sidebar.env.searchPlaceholder")}"
            data-env-search
            data-focus="env:search"
          />
        </label>
      </div>

      <div class="env-transfer-bar">
        <button
          type="button"
          class="button secondary env-transfer-btn"
          data-action="import-environments"
          data-focus="env:import"
          title="${t("sidebar.env.importTooltip")}"
        >
          ${icon("import", 13)}
          <span>${t("sidebar.env.import")}</span>
        </button>
        <button
          type="button"
          class="button secondary env-transfer-btn"
          data-action="export-environments"
          data-focus="env:export"
        >
          ${icon("export", 13)}
          <span>${t("sidebar.env.export")}</span>
        </button>
        <button
          type="button"
          class="button secondary env-guide-icon-btn"
          data-action="open-env-help"
          aria-label="${t("sidebar.env.guideButton")}"
          title="${t("sidebar.env.guideButton")}"
        >
          ${icon("info", 14)}
        </button>
      </div>

      <section
        class="env-globals-card${globalsShownExpanded ? " is-expanded" : ""}"
        data-env-globals-card
      >
        <div class="env-globals-header-row">
          <button
            type="button"
            class="env-globals-header"
            data-action="toggle-globals-expand"
            aria-expanded="${globalsShownExpanded ? "true" : "false"}"
            title="${t("sidebar.env.globalsHint")}"
          >
            ${icon(globalsShownExpanded ? "chevron-down" : "chevron-right", 13)}
            ${icon("globe", 13)}
            <span class="env-globals-title"
              >${t("sidebar.env.globalsTitle")}</span
            >
            <span class="env-var-count">${allGlobalEntries.length}</span>
          </button>
          <button
            type="button"
            class="icon-button env-card-action-btn"
            data-action="open-wide-env-editor"
            data-env-scope="__globals__"
            aria-label="${t("sidebar.env.openWideEditor")}"
            title="${t("sidebar.env.openWideEditor")}"
          >
            ${icon("maximize", 11)}
          </button>
        </div>
        ${globalsShownExpanded
          ? html`
              <div class="env-card-body">
                ${filteredGlobalEntries.length > 0
                  ? html`
                      <div class="env-var-list">
                        ${filteredGlobalEntries.map(([key, value]) =>
                          variableRowMarkup(
                            "__globals__",
                            key,
                            value,
                            ui.revealedSecrets,
                            {
                              keyEditable: true,
                              removable: true,
                              shadowedBy:
                                activeEnvName &&
                                resolved.shadowedGlobalKeys.has(key)
                                  ? activeEnvName
                                  : undefined,
                            },
                          ),
                        )}
                      </div>
                    `
                  : html`
                      <p class="env-var-empty">
                        ${t("sidebar.env.globalsEmpty")}
                      </p>
                    `}
                ${addVariableFormMarkup(
                  "__globals__",
                  ui.drafts.get("__globals__"),
                )}
              </div>
            `
          : ""}
      </section>

      <div class="env-section-heading">
        <span>${t("sidebar.env.listTitle")}</span>
        <span class="env-var-count"
          >${environments.filter((e) => e.id !== "none").length}</span
        >
      </div>

      <div class="env-card-list">
        ${environments.map((entry) =>
          environmentCardMarkup(entry, workspace, ui, normalizedQuery),
        )}
      </div>

      ${ui.creatingEnv
        ? html`
            <form class="env-create-form" data-env-create-form>
              <input
                type="text"
                name="name"
                class="env-create-input"
                placeholder="${t("sidebar.env.newNamePlaceholder")}"
                aria-label="${t("sidebar.env.newNamePlaceholder")}"
                data-focus="env:create-input"
                autocomplete="off"
                spellcheck="false"
                required
              />
              <div class="env-preset-chips">
                <button
                  type="button"
                  class="env-preset-chip"
                  data-action="env-preset"
                  data-preset="Development"
                  data-color="emerald"
                >
                  <span class="env-chip-dot env-color-emerald"></span>Development
                </button>
                <button
                  type="button"
                  class="env-preset-chip"
                  data-action="env-preset"
                  data-preset="Staging"
                  data-color="amber"
                >
                  <span class="env-chip-dot env-color-amber"></span>Staging
                </button>
                <button
                  type="button"
                  class="env-preset-chip"
                  data-action="env-preset"
                  data-preset="Production"
                  data-color="rose"
                >
                  <span class="env-chip-dot env-color-rose"></span>Production
                </button>
              </div>
              <div class="env-create-footer">
                <div
                  class="env-color-picker"
                  role="group"
                  aria-label="${t("sidebar.env.colorLabel")}"
                >
                  ${ENVIRONMENT_COLORS.map(
                    (color) => html`
                      <button
                        type="button"
                        class="env-color-swatch env-color-${color}${ui.creatingEnvColor ===
                        color
                          ? " selected"
                          : ""}"
                        data-action="pick-create-env-color"
                        data-color="${color}"
                        aria-label="${color}"
                        aria-pressed="${ui.creatingEnvColor === color
                          ? "true"
                          : "false"}"
                      ></button>
                    `,
                  )}
                </div>
                <div class="env-create-actions">
                  <button type="submit" class="button primary button-sm">
                    ${t("sidebar.env.create")}
                  </button>
                  <button
                    type="button"
                    class="button secondary button-sm"
                    data-action="cancel-create-env"
                  >
                    ${t("sidebar.env.cancel")}
                  </button>
                </div>
              </div>
            </form>
          `
        : html`
            <button
              type="button"
              class="env-add-cta"
              data-action="start-create-env"
              data-focus="env:add"
            >
              ${icon("plus", 14)}
              <span>${t("sidebar.env.addEnvironment")}</span>
            </button>
          `}

      <section
        class="env-dynamic-card${ui.dynamicExpanded ? " is-expanded" : ""}"
        data-env-dynamic-card
      >
        <button
          type="button"
          class="env-globals-header"
          data-action="toggle-dynamic-expand"
          aria-expanded="${ui.dynamicExpanded ? "true" : "false"}"
          title="${t("sidebar.env.dynamicHint")}"
        >
          ${icon(ui.dynamicExpanded ? "chevron-down" : "chevron-right", 13)}
          ${icon("zap", 13)}
          <span class="env-globals-title">${t("sidebar.env.dynamicTitle")}</span>
          <span class="env-var-count">${DYNAMIC_VARIABLE_SPECS.length}</span>
        </button>
        ${ui.dynamicExpanded
          ? html`
              <div class="env-card-body">
                <div class="env-dynamic-chips">
                  ${DYNAMIC_VARIABLE_SPECS.map(
                    (spec) => html`
                      <button
                        type="button"
                        class="env-dynamic-chip"
                        data-action="copy-env-token"
                        data-var-key="${spec.key}"
                        title="${spec.token} → ${spec.sample()}"
                      >
                        <code>${spec.token}</code>
                      </button>
                    `,
                  )}
                </div>
              </div>
            `
          : ""}
      </section>
    </div>
  `;
}
