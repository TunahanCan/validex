import { html, type TrustedHTMLFragment } from "../../core/dom.js";
import { icon } from "../../core/icons.js";
import { t } from "../../i18n/locale.js";
import { localizedBootstrapEnvironmentName } from "../../lib/bootstrap.js";
import {
  allWorkspaceEnvironments,
  environmentVariablesForEntry,
  type ResolvedEnvironmentEntry,
} from "../../lib/environments.js";
import { isSecretKey } from "../../lib/secrets.js";
import type { BootstrapData } from "../../lib/types.js";
import type { WorkspaceState } from "../../stores/workspace.js";

export interface SidebarEnvironmentsUIState {
  expandedEnvIds: ReadonlySet<string>;
  globalsExpanded: boolean;
  creatingEnv: boolean;
  revealedSecrets: ReadonlySet<string>;
}

function variableRowMarkup(
  scope: string,
  key: string,
  value: string,
  revealedSecrets: ReadonlySet<string>,
): TrustedHTMLFragment {
  const secret = isSecretKey(key);
  const secretID = `${scope}:${key}`;
  const revealed = revealedSecrets.has(secretID);
  const inputType = secret && !revealed ? "password" : "text";

  return html`
    <div
      class="env-var-row"
      data-env-var-scope="${scope}"
      data-env-var-key="${key}"
    >
      <span class="env-var-key" title="${key}">${key}</span>
      <div class="env-var-value-wrap">
        <input
          type="${inputType}"
          class="env-var-input"
          value="${value}"
          data-env-var-edit-scope="${scope}"
          data-env-var-edit-key="${key}"
          aria-label="${key}"
          spellcheck="false"
          autocomplete="off"
        />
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
      </div>
    </div>
  `;
}

function addVariableFormMarkup(scope: string): TrustedHTMLFragment {
  return html`
    <form
      class="env-var-add-form"
      data-env-add-var-form="${scope}"
    >
      <input
        type="text"
        name="key"
        class="env-var-add-input"
        placeholder="${t("sidebar.env.varKeyPlaceholder")}"
        aria-label="${t("sidebar.env.varKeyPlaceholder")}"
        spellcheck="false"
        autocomplete="off"
      />
      <input
        type="text"
        name="value"
        class="env-var-add-input"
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
    </form>
  `;
}

function environmentCardMarkup(
  entry: ResolvedEnvironmentEntry,
  workspace: WorkspaceState,
  ui: SidebarEnvironmentsUIState,
): TrustedHTMLFragment {
  const isActive = workspace.activeEnvironmentID === entry.id;
  const isExpanded = ui.expandedEnvIds.has(entry.id);
  const displayName = entry.isCustom
    ? entry.name
    : localizedBootstrapEnvironmentName(entry);
  const vars = environmentVariablesForEntry(
    entry,
    workspace.environmentVariables,
  );
  const varEntries = Object.entries(vars);
  const isNone = entry.id === "none";

  return html`
    <div
      class="env-card${isActive ? " is-active" : ""}${isExpanded
        ? " is-expanded"
        : ""}"
      data-env-card="${entry.id}"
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
            class="env-active-dot${isActive ? " active" : ""}"
            aria-hidden="true"
          ></span>
          <span class="env-card-name">${displayName}</span>
          ${!isNone
            ? html`<span class="env-var-count">${varEntries.length}</span>`
            : ""}
        </button>
        ${!isNone
          ? html`
              <div class="env-card-actions">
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
                        class="icon-button env-card-action-btn"
                        data-action="export-single-env"
                        data-env-id="${entry.id}"
                        aria-label="${t("sidebar.env.exportOne")}"
                        title="${t("sidebar.env.exportOne")}"
                      >
                        ${icon("export", 12)}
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
              ${varEntries.length > 0
                ? html`
                    <div class="env-var-list">
                      ${varEntries.map(([key, value]) =>
                        variableRowMarkup(
                          entry.id,
                          key,
                          value,
                          ui.revealedSecrets,
                        ),
                      )}
                    </div>
                  `
                : html`
                    <p class="env-var-empty">
                      ${t("sidebar.env.noVariables")}
                    </p>
                  `}
              ${addVariableFormMarkup(entry.id)}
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
  const globalEntries = Object.entries(workspace.globalVariables ?? {});
  const hasCustomEnvs = (workspace.customEnvironments ?? []).length > 0;

  return html`
    <div class="sidebar-env-panel" data-scroll-kind="environments">
      <div class="env-transfer-bar">
        <button
          type="button"
          class="button secondary env-transfer-btn"
          data-action="import-environments"
          data-focus="env:import"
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
      </div>

      ${!hasCustomEnvs
        ? html`
            <div class="env-info-box">
              <strong>${t("sidebar.env.infoTitle")}</strong>
              <p>${t("sidebar.env.infoBody")}</p>
            </div>
          `
        : ""}

      <section
        class="env-globals-card${ui.globalsExpanded ? " is-expanded" : ""}"
        data-env-globals-card
      >
        <button
          type="button"
          class="env-globals-header"
          data-action="toggle-globals-expand"
          aria-expanded="${ui.globalsExpanded ? "true" : "false"}"
        >
          ${icon(ui.globalsExpanded ? "chevron-down" : "chevron-right", 13)}
          ${icon("globe", 13)}
          <span class="env-globals-title">${t("sidebar.env.globalsTitle")}</span>
          <span class="env-var-count">${globalEntries.length}</span>
        </button>
        ${ui.globalsExpanded
          ? html`
              <div class="env-card-body">
                <p class="env-globals-hint">${t("sidebar.env.globalsHint")}</p>
                ${globalEntries.length > 0
                  ? html`
                      <div class="env-var-list">
                        ${globalEntries.map(([key, value]) =>
                          variableRowMarkup(
                            "__globals__",
                            key,
                            value,
                            ui.revealedSecrets,
                          ),
                        )}
                      </div>
                    `
                  : html`
                      <p class="env-var-empty">
                        ${t("sidebar.env.globalsEmpty")}
                      </p>
                    `}
                ${addVariableFormMarkup("__globals__")}
              </div>
            `
          : ""}
      </section>

      <div class="env-section-heading">
        <span>${t("sidebar.env.listTitle")}</span>
        <span class="env-var-count">${environments.filter((e) => e.id !== "none").length}</span>
      </div>

      <div class="env-card-list">
        ${environments.map((entry) =>
          environmentCardMarkup(entry, workspace, ui),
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
                <button type="button" class="env-preset-chip" data-action="env-preset" data-preset="Development">Development</button>
                <button type="button" class="env-preset-chip" data-action="env-preset" data-preset="Staging">Staging</button>
                <button type="button" class="env-preset-chip" data-action="env-preset" data-preset="Production">Production</button>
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
    </div>
  `;
}
