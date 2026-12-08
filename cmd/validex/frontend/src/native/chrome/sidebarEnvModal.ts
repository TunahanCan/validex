import {
  html,
  setHTML,
  type TrustedHTMLFragment,
} from "../../core/dom.js";
import { FEEDBACK_TONE, notify } from "../../core/feedback.js";
import { icon } from "../../core/icons.js";
import { presentDialog, type DialogHandle } from "../../core/overlays.js";
import { t } from "../../i18n/locale.js";
import { localizedBootstrapEnvironmentName } from "../../lib/bootstrap.js";
import {
  allWorkspaceEnvironments,
  ENVIRONMENT_COLORS,
  environmentVariablesForEntry,
  parseDotEnv,
  resolveWorkspaceVariables,
  serializeDotEnv,
  serializeEnvironmentBundle,
  serializePostmanEnvironment,
} from "../../lib/environments.js";
import { isSecretKey } from "../../lib/secrets.js";
import { DYNAMIC_VARIABLE_SPECS } from "../../lib/templateVariables.js";
import type { BootstrapData } from "../../lib/types.js";
import {
  workspaceStore,
  type EnvironmentColor,
} from "../../stores/workspace.js";
import { copyText } from "../clipboard.js";

type ModalTab = "table" | "dotenv" | "preview";

function downloadJSON(filename: string, content: string): void {
  const blob = new Blob([content], { type: "application/json" });
  const url = URL.createObjectURL(blob);
  const link = document.createElement("a");
  link.href = url;
  link.download = filename;
  document.body.appendChild(link);
  link.click();
  link.remove();
  window.setTimeout(() => URL.revokeObjectURL(url), 1000);
}

export function openWideEnvironmentModal(options: {
  scope: string; // "__globals__" or environment id
  bootstrap: BootstrapData;
  trigger?: HTMLElement;
  initialTab?: ModalTab;
}): DialogHandle {
  const { scope, bootstrap, trigger } = options;
  const isGlobals = scope === "__globals__";
  let activeTab: ModalTab = options.initialTab ?? "table";
  const revealed = new Set<string>();
  let dotEnvText = "";
  let dotEnvDirty = false;
  let draftKey = "";
  let draftValue = "";
  let suppressRender = false;

  const getCurrentContext = () => {
    const state = workspaceStore.getState();
    const resolved = resolveWorkspaceVariables(bootstrap, state);
    if (isGlobals) {
      return {
        state,
        resolved,
        title: t("sidebar.env.globalsTitle"),
        isCustom: false,
        color: "sky" as EnvironmentColor,
        variables: { ...(state.globalVariables ?? {}) },
        builtInDefaults: {} as Record<string, string>,
        overrides: {} as Record<string, string>,
      };
    }
    const entry = allWorkspaceEnvironments(bootstrap, state).find(
      (candidate) => candidate.id === scope,
    );
    const title = entry
      ? entry.isCustom
        ? entry.name
        : localizedBootstrapEnvironmentName(entry)
      : scope;
    const variables = entry
      ? environmentVariablesForEntry(entry, state.environmentVariables)
      : {};
    return {
      state,
      resolved,
      entry,
      title,
      isCustom: Boolean(entry?.isCustom),
      color: entry?.color ?? ("sky" as EnvironmentColor),
      variables,
      builtInDefaults: entry?.isCustom ? {} : (entry?.variables ?? {}),
      overrides: state.environmentVariables[scope] ?? {},
    };
  };

  const commitDraft = (): boolean => {
    const k = draftKey.trim();
    if (!k) return false;
    const v = draftValue;
    draftKey = "";
    draftValue = "";
    if (isGlobals) {
      workspaceStore.getState().setGlobalVariable(k, v);
    } else {
      workspaceStore.getState().setEnvironmentVariable(scope, k, v);
    }
    return true;
  };

  const tableMarkup = (): TrustedHTMLFragment => {
    const ctx = getCurrentContext();
    const entries = Object.entries(ctx.variables);
    const activeEnvName =
      ctx.resolved.environmentID !== "none" ? ctx.resolved.environmentName : "";

    return html`
      <div class="env-modal-table-wrap">
        <table class="env-modal-table">
          <thead>
            <tr>
              <th style="width: 34%">${t("sidebar.env.colKey")}</th>
              <th>${t("sidebar.env.colValue")}</th>
              <th style="width: 96px"></th>
            </tr>
          </thead>
          <tbody>
            ${entries.map(([key, value]) => {
              const secret = isSecretKey(key);
              const isRevealed = revealed.has(key);
              const inputType = secret && !isRevealed ? "password" : "text";
              const isBuiltInDefault =
                !isGlobals &&
                Object.prototype.hasOwnProperty.call(ctx.builtInDefaults, key);
              const isOverridden =
                !isGlobals &&
                Object.prototype.hasOwnProperty.call(ctx.overrides, key);
              const keyEditable =
                isGlobals || ctx.isCustom || !isBuiltInDefault;
              const removable =
                isGlobals || ctx.isCustom || !isBuiltInDefault || isOverridden;
              const shadowed =
                isGlobals &&
                activeEnvName !== "" &&
                ctx.resolved.shadowedGlobalKeys.has(key);

              return html`
                <tr
                  class="${shadowed ? "is-shadowed" : ""}"
                  data-modal-var-key="${key}"
                >
                  <td>
                    <div class="env-modal-key-cell">
                      ${keyEditable
                        ? html`
                            <input
                              type="text"
                              class="env-modal-input env-modal-key-input"
                              value="${key}"
                              data-modal-key-old="${key}"
                              spellcheck="false"
                              autocomplete="off"
                            />
                          `
                        : html`<span class="env-modal-static-key">${key}</span>`}
                      ${secret
                        ? html`<span class="env-pill env-pill-secret">${t("sidebar.env.secretBadge")}</span>`
                        : ""}
                      ${shadowed
                        ? html`<span class="env-pill env-pill-shadow" title="${t("sidebar.env.overriddenBy", { env: activeEnvName })}">${t("sidebar.env.overriddenBy", { env: activeEnvName })}</span>`
                        : ""}
                    </div>
                  </td>
                  <td>
                    <input
                      type="${inputType}"
                      class="env-modal-input"
                      value="${value}"
                      data-modal-val-key="${key}"
                      spellcheck="false"
                      autocomplete="off"
                    />
                  </td>
                  <td>
                    <div class="env-modal-row-actions">
                      <button
                        type="button"
                        class="icon-button"
                        data-modal-action="copy-token"
                        data-key="${key}"
                        aria-label="${t("sidebar.env.copyToken", { key })}"
                        title="${t("sidebar.env.copyToken", { key })}"
                      >
                        ${icon("copy", 13)}
                      </button>
                      ${secret
                        ? html`
                            <button
                              type="button"
                              class="icon-button"
                              data-modal-action="toggle-secret"
                              data-key="${key}"
                              aria-label="${isRevealed
                                ? t("sidebar.env.hideValue")
                                : t("sidebar.env.revealValue")}"
                              title="${isRevealed
                                ? t("sidebar.env.hideValue")
                                : t("sidebar.env.revealValue")}"
                            >
                              ${icon(isRevealed ? "eye-off" : "eye", 13)}
                            </button>
                          `
                        : ""}
                      ${removable
                        ? html`
                            <button
                              type="button"
                              class="icon-button env-card-delete-btn"
                              data-modal-action="remove-var"
                              data-key="${key}"
                              aria-label="${t("sidebar.env.removeVariable")}"
                              title="${t("sidebar.env.removeVariable")}"
                            >
                              ${icon("trash", 13)}
                            </button>
                          `
                        : ""}
                    </div>
                  </td>
                </tr>
              `;
            })}
            <tr class="env-modal-add-row" data-modal-add-row>
              <td>
                <input
                  type="text"
                  class="env-modal-input env-modal-key-input"
                  value="${draftKey}"
                  data-modal-draft="key"
                  placeholder="${t("sidebar.env.varKeyPlaceholder")}"
                  spellcheck="false"
                  autocomplete="off"
                />
              </td>
              <td>
                <input
                  type="text"
                  class="env-modal-input"
                  value="${draftValue}"
                  data-modal-draft="value"
                  placeholder="${t("sidebar.env.varValuePlaceholder")}"
                  spellcheck="false"
                  autocomplete="off"
                />
              </td>
              <td>
                <button
                  type="button"
                  class="button secondary button-sm env-modal-add-btn"
                  data-modal-action="commit-draft"
                >
                  ${icon("plus", 12)} ${t("sidebar.env.addVariable")}
                </button>
              </td>
            </tr>
          </tbody>
        </table>
      </div>
    `;
  };

  const dotEnvMarkup = (): TrustedHTMLFragment => {
    const ctx = getCurrentContext();
    if (!dotEnvDirty) {
      dotEnvText = serializeDotEnv(ctx.variables);
    }
    return html`
      <div class="env-modal-dotenv">
        <p class="env-modal-hint">${t("sidebar.env.dotEnvHint")}</p>
        <textarea
          class="env-modal-dotenv-textarea"
          data-modal-dotenv-input
          rows="11"
          spellcheck="false"
          placeholder="${t("sidebar.env.dotEnvPlaceholder")}"
        >${dotEnvText}</textarea>
        <div class="env-modal-dotenv-actions">
          <button
            type="button"
            class="button secondary button-sm"
            data-modal-action="copy-dotenv"
          >
            ${icon("copy", 13)} ${t("sidebar.env.dotEnvCopy")}
          </button>
          <button
            type="button"
            class="button primary button-sm"
            data-modal-action="apply-dotenv"
          >
            ${icon("check", 13)} ${t("sidebar.env.dotEnvApply")}
          </button>
        </div>
      </div>
    `;
  };

  const previewMarkup = (): TrustedHTMLFragment => {
    const ctx = getCurrentContext();
    const globals = ctx.state.globalVariables ?? {};
    const mergedKeys = [
      ...new Set([...Object.keys(globals), ...Object.keys(ctx.variables)]),
    ];
    return html`
      <div class="env-modal-table-wrap">
        <p class="env-modal-hint">${t("sidebar.env.previewHint")}</p>
        ${mergedKeys.length === 0
          ? html`<p class="env-var-empty">${t("sidebar.env.previewEmpty")}</p>`
          : html`
              <table class="env-modal-table">
                <thead>
                  <tr>
                    <th style="width: 30%">${t("sidebar.env.colKey")}</th>
                    <th>${t("sidebar.env.colValue")}</th>
                    <th style="width: 132px">${t("sidebar.env.colSource")}</th>
                  </tr>
                </thead>
                <tbody>
                  ${mergedKeys.map((key) => {
                    const inEnv = Object.prototype.hasOwnProperty.call(
                      ctx.variables,
                      key,
                    );
                    const inGlobal = Object.prototype.hasOwnProperty.call(
                      globals,
                      key,
                    );
                    const value = inEnv ? ctx.variables[key] : globals[key];
                    const secret = isSecretKey(key);
                    const sourceLabel =
                      inEnv && inGlobal
                        ? t("sidebar.env.sourceOverride")
                        : inEnv
                          ? t("sidebar.env.sourceEnv")
                          : t("sidebar.env.sourceGlobal");
                    const sourceClass =
                      inEnv && inGlobal
                        ? "env-pill-override"
                        : inEnv
                          ? "env-pill-env"
                          : "env-pill-global";
                    return html`
                      <tr>
                        <td>
                          <button
                            type="button"
                            class="env-modal-copy-key-btn"
                            data-modal-action="copy-token"
                            data-key="${key}"
                            title="${t("sidebar.env.copyToken", { key })}"
                          >
                            <code>${key}</code>
                          </button>
                        </td>
                        <td>
                          <code class="env-modal-preview-val"
                            >${secret ? "••••••••" : value}</code
                          >
                        </td>
                        <td>
                          <span class="env-pill ${sourceClass}"
                            >${sourceLabel}</span
                          >
                        </td>
                      </tr>
                    `;
                  })}
                </tbody>
              </table>
            `}
      </div>
    `;
  };

  const renderModalContent = (): TrustedHTMLFragment => {
    const ctx = getCurrentContext();
    const count = Object.keys(ctx.variables).length;
    return html`
      <div class="env-modal-shell" data-env-wide-modal="${scope}">
        <div class="env-modal-header">
          <div class="env-modal-title-group">
            ${isGlobals
              ? icon("globe", 16)
              : html`<span class="env-color-dot env-color-${ctx.color}"></span>`}
            <h2>${ctx.title}</h2>
            <span class="env-var-count">${count}</span>
          </div>
          ${ctx.isCustom
            ? html`
                <div
                  class="env-color-picker"
                  role="group"
                  aria-label="${t("sidebar.env.colorLabel")}"
                >
                  ${ENVIRONMENT_COLORS.map(
                    (color) => html`
                      <button
                        type="button"
                        class="env-color-swatch env-color-${color}${ctx.color ===
                        color
                          ? " selected"
                          : ""}"
                        data-modal-action="set-color"
                        data-color="${color}"
                        aria-label="${color}"
                        aria-pressed="${ctx.color === color ? "true" : "false"}"
                      ></button>
                    `,
                  )}
                </div>
              `
            : ""}
          <button
            type="button"
            class="icon-button"
            data-modal-action="close"
            aria-label="${t("sidebar.env.closeModal")}"
          >
            ${icon("close", 16)}
          </button>
        </div>

        <div class="env-modal-tabs" role="tablist">
          <button
            type="button"
            role="tab"
            class="env-modal-tab${activeTab === "table" ? " active" : ""}"
            aria-selected="${activeTab === "table" ? "true" : "false"}"
            data-modal-action="switch-tab"
            data-tab="table"
          >
            ${t("sidebar.env.tabTable")}
          </button>
          <button
            type="button"
            role="tab"
            class="env-modal-tab${activeTab === "dotenv" ? " active" : ""}"
            aria-selected="${activeTab === "dotenv" ? "true" : "false"}"
            data-modal-action="switch-tab"
            data-tab="dotenv"
          >
            ${t("sidebar.env.tabDotEnv")}
          </button>
          ${!isGlobals
            ? html`
                <button
                  type="button"
                  role="tab"
                  class="env-modal-tab${activeTab === "preview"
                    ? " active"
                    : ""}"
                  aria-selected="${activeTab === "preview" ? "true" : "false"}"
                  data-modal-action="switch-tab"
                  data-tab="preview"
                >
                  ${t("sidebar.env.tabPreview")}
                </button>
              `
            : ""}
        </div>

        <div class="env-modal-body">
          ${activeTab === "table"
            ? tableMarkup()
            : activeTab === "dotenv"
              ? dotEnvMarkup()
              : previewMarkup()}
        </div>

        <div class="dialog-actions env-modal-footer">
          <div class="env-modal-export-group">
            <button
              type="button"
              class="button secondary button-sm"
              data-modal-action="export-safe"
            >
              ${icon("export", 12)} ${t("sidebar.env.exportSafeTemplate")}
            </button>
            <button
              type="button"
              class="button secondary button-sm"
              data-modal-action="export-full"
            >
              ${icon("download", 12)} ${t("sidebar.env.exportFull")}
            </button>
          </div>
          <button
            type="button"
            class="button primary button-sm"
            data-modal-action="close"
          >
            ${t("sidebar.env.closeModal")}
          </button>
        </div>
      </div>
    `;
  };

  const dialog = presentDialog(renderModalContent(), {
    className: "env-wide-dialog",
    trigger,
    initialFocus: '[data-modal-draft="key"]',
  });

  const rerender = () => {
    if (!dialog.element.isConnected) return;
    setHTML(dialog.element, renderModalContent());
  };

  const unsubscribe = workspaceStore.subscribe(() => {
    if (suppressRender) return;
    rerender();
  });
  void dialog.closed.then(() => {
    commitDraft();
    unsubscribe();
  });

  dialog.element.addEventListener("input", (event) => {
    const target = event.target;
    if (
      target instanceof HTMLTextAreaElement &&
      target.hasAttribute("data-modal-dotenv-input")
    ) {
      dotEnvText = target.value;
      dotEnvDirty = true;
      return;
    }
    if (!(target instanceof HTMLInputElement)) return;
    const draftField = target.dataset.modalDraft;
    if (draftField === "key") {
      draftKey = target.value;
      return;
    }
    if (draftField === "value") {
      draftValue = target.value;
      return;
    }
    const valKey = target.dataset.modalValKey;
    if (valKey) {
      suppressRender = true;
      try {
        if (isGlobals) {
          workspaceStore.getState().setGlobalVariable(valKey, target.value);
        } else {
          workspaceStore
            .getState()
            .setEnvironmentVariable(scope, valKey, target.value);
        }
      } finally {
        suppressRender = false;
      }
    }
  });

  dialog.element.addEventListener("change", (event) => {
    const target = event.target;
    if (!(target instanceof HTMLInputElement)) return;
    const oldKey = target.dataset.modalKeyOld;
    if (oldKey) {
      const nextKey = target.value.trim();
      if (!nextKey || nextKey === oldKey) {
        target.value = oldKey;
        return;
      }
      if (isGlobals) {
        workspaceStore.getState().renameGlobalVariable(oldKey, nextKey);
      } else {
        workspaceStore
          .getState()
          .renameEnvironmentVariable(scope, oldKey, nextKey);
      }
    }
  });

  dialog.element.addEventListener("focusout", (event) => {
    const target = event.target;
    if (!(target instanceof HTMLInputElement) || !target.dataset.modalDraft) {
      return;
    }
    const row = target.closest("[data-modal-add-row]");
    const next = (event as FocusEvent).relatedTarget;
    if (row && next instanceof Node && row.contains(next)) return;
    if (commitDraft()) rerender();
  });

  dialog.element.addEventListener("keydown", (event) => {
    const target = event.target;
    if (
      event.key === "Enter" &&
      target instanceof HTMLInputElement &&
      target.dataset.modalDraft
    ) {
      event.preventDefault();
      if (commitDraft()) {
        rerender();
        window.requestAnimationFrame(() => {
          dialog.element
            .querySelector<HTMLInputElement>('[data-modal-draft="key"]')
            ?.focus({ preventScroll: true });
        });
      }
    }
  });

  dialog.element.addEventListener("click", (event) => {
    const btn =
      event.target instanceof Element
        ? event.target.closest<HTMLElement>("[data-modal-action]")
        : null;
    const action = btn?.dataset.modalAction;
    if (!action) return;

    if (action === "close") {
      commitDraft();
      dialog.close("done");
      return;
    }
    if (action === "switch-tab") {
      const nextTab = btn.dataset.tab as ModalTab | undefined;
      if (!nextTab || nextTab === activeTab) return;
      commitDraft();
      if (nextTab === "dotenv") dotEnvDirty = false;
      activeTab = nextTab;
      rerender();
      return;
    }
    if (action === "set-color") {
      const color = btn.dataset.color as EnvironmentColor | undefined;
      if (color && !isGlobals) {
        workspaceStore.getState().setEnvironmentColor(scope, color);
      }
      return;
    }
    if (action === "commit-draft") {
      if (commitDraft()) {
        rerender();
        window.requestAnimationFrame(() => {
          dialog.element
            .querySelector<HTMLInputElement>('[data-modal-draft="key"]')
            ?.focus({ preventScroll: true });
        });
      }
      return;
    }
    if (action === "toggle-secret") {
      const key = btn.dataset.key;
      if (!key) return;
      if (revealed.has(key)) revealed.delete(key);
      else revealed.add(key);
      rerender();
      return;
    }
    if (action === "remove-var") {
      const key = btn.dataset.key;
      if (!key) return;
      if (isGlobals) {
        workspaceStore.getState().removeGlobalVariable(key);
      } else {
        workspaceStore.getState().removeEnvironmentVariable(scope, key);
      }
      return;
    }
    if (action === "copy-token") {
      const key = btn.dataset.key;
      if (!key) return;
      void copyText(`{{${key}}}`).then((ok) => {
        if (ok) {
          notify(
            t("sidebar.env.copiedToken", { key }),
            FEEDBACK_TONE.SUCCESS,
          );
        }
      });
      return;
    }
    if (action === "copy-dotenv") {
      const ctx = getCurrentContext();
      const text = dotEnvDirty ? dotEnvText : serializeDotEnv(ctx.variables);
      void copyText(text).then((ok) => {
        if (ok) notify(t("sidebar.env.dotEnvCopied"), FEEDBACK_TONE.SUCCESS);
      });
      return;
    }
    if (action === "apply-dotenv") {
      const parsed = parseDotEnv(dotEnvText);
      const count = Object.keys(parsed).length;
      if (isGlobals) {
        workspaceStore.getState().replaceGlobalVariables(parsed);
      } else {
        workspaceStore.getState().replaceEnvironmentVariables(scope, parsed);
      }
      dotEnvDirty = false;
      activeTab = "table";
      notify(t("sidebar.env.dotEnvApplied", { count }), FEEDBACK_TONE.SUCCESS);
      rerender();
      return;
    }
    if (action === "export-safe" || action === "export-full") {
      commitDraft();
      const redactSecrets = action === "export-safe";
      const ctx = getCurrentContext();
      const safeName =
        ctx.title
          .toLowerCase()
          .replace(/[^a-z0-9._-]+/g, "-")
          .replace(/^-+|-+$/g, "") || "environment";
      if (isGlobals) {
        downloadJSON(
          redactSecrets
            ? "validex-globals.template.json"
            : "validex-globals.json",
          serializeEnvironmentBundle([], ctx.variables, { redactSecrets }),
        );
      } else {
        downloadJSON(
          redactSecrets
            ? `${safeName}.template.json`
            : `${safeName}.validex_environment.json`,
          serializePostmanEnvironment(
            {
              id: scope,
              name: ctx.title,
              color: ctx.color,
              variables: ctx.variables,
            },
            { redactSecrets },
          ),
        );
      }
      notify(
        redactSecrets
          ? t("sidebar.env.exportSafeDone")
          : t("sidebar.env.exportedOne", { name: ctx.title }),
        FEEDBACK_TONE.SUCCESS,
      );
    }
  });

  return dialog;
}

export function openEnvironmentsHelpModal(
  trigger?: HTMLElement,
): DialogHandle {
  const dialog = presentDialog(
    html`
      <div class="env-modal-shell env-guide-shell" data-env-guide-dialog>
        <div class="env-modal-header">
          <div class="env-modal-title-group">
            ${icon("info", 16)}
            <h2>${t("sidebar.env.guideButton")}</h2>
          </div>
          <button
            type="button"
            class="icon-button"
            data-dialog-close="close"
            aria-label="${t("sidebar.env.closeModal")}"
          >
            ${icon("close", 16)}
          </button>
        </div>

        <div class="env-modal-body env-guide-body">
          <section class="env-guide-card">
            <h3>${t("sidebar.env.infoTitle")}</h3>
            <p>${t("sidebar.env.infoBody")}</p>
          </section>

          <section class="env-guide-card">
            <h3>${t("sidebar.env.guideBulkTitle")}</h3>
            <p>${t("sidebar.env.guideBulkBody")}</p>
          </section>

          <section class="env-guide-card">
            <h3>${t("sidebar.env.guideSecretsTitle")}</h3>
            <p>${t("sidebar.env.guideSecretsBody")}</p>
          </section>

          <section class="env-guide-card">
            <h3>${t("sidebar.env.dynamicTitle")}</h3>
            <p>${t("sidebar.env.dynamicHint")}</p>
            <div class="env-dynamic-chips">
              ${DYNAMIC_VARIABLE_SPECS.map(
                (spec) => html`
                  <button
                    type="button"
                    class="env-dynamic-chip"
                    data-guide-copy-key="${spec.key}"
                    title="${spec.token} → ${spec.sample()}"
                  >
                    <code>${spec.token}</code>
                  </button>
                `,
              )}
            </div>
          </section>
        </div>

        <div class="dialog-actions env-modal-footer">
          <span></span>
          <button
            type="button"
            class="button primary button-sm"
            data-dialog-close="close"
          >
            ${t("sidebar.env.closeModal")}
          </button>
        </div>
      </div>
    `,
    {
      className: "env-guide-dialog",
      trigger,
    },
  );

  dialog.element.addEventListener("click", (event) => {
    const chip =
      event.target instanceof Element
        ? event.target.closest<HTMLElement>("[data-guide-copy-key]")
        : null;
    const key = chip?.dataset.guideCopyKey;
    if (key) {
      void copyText(`{{${key}}}`).then(() => {
        notify(t("sidebar.env.copiedToken", { key }), FEEDBACK_TONE.SUCCESS);
      });
    }
  });

  return dialog;
}
