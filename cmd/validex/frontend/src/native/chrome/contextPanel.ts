import {
  Lifecycle,
  eventElement,
  html,
  setHTML,
  type Disposable,
} from "../../core/dom.js";
import { applicationCommands } from "../../app/commands.js";
import { icon } from "../../core/icons.js";
import {
  authorizationKind,
  basicAuthorizationValue,
  isValidBasicAuthUsername,
  parseBasicAuthorizationValue,
  type BasicAuthCredentials,
} from "../../features/requests/model/basicAuth.js";
import { subscribeLocale, t } from "../../i18n/locale.js";
import {
  isMaskedSecretValue,
  isSecretKey,
} from "../../lib/secrets.js";
import { templateVariableReferences } from "../../lib/templateVariables.js";
import type { BootstrapData, RequestTab } from "../../lib/types.js";
import { resolveWorkspaceVariables } from "../../lib/environments.js";
import { workspaceStore } from "../../stores/workspace.js";
import { copyText } from "../clipboard.js";

type ContextView = "variables" | "auth";

const contextViews: readonly ContextView[] = ["variables", "auth"];

function hasMissingVariables(
  value: string,
  variables: Record<string, string>,
): boolean {
  for (const { key } of templateVariableReferences(value)) {
    const candidate = variables[key];
    if (!candidate || isMaskedSecretValue(candidate)) return true;
  }
  return false;
}

function activeRequestTab(): RequestTab | undefined {
  const state = workspaceStore.getState();
  return state.tabs.find((tab) => tab.id === state.activeTabID);
}

function authorizationHeaders(
  tab: RequestTab | undefined,
): RequestTab["headers"] {
  return (
    tab?.headers.filter(
      (header) => header.key.trim().toLowerCase() === "authorization",
    ) ?? []
  );
}

export function mountContextPanel(
  root: HTMLElement,
  bootstrap: BootstrapData,
): Disposable {
  const lifecycle = new Lifecycle();
  let disposed = false;
  let activeView: ContextView = "variables";
  let showSecrets = false;
  let showBasicPassword = false;
  let basicDraft:
    | (BasicAuthCredentials & { tabID: string })
    | undefined;
  let updatingAuthHeader = false;
  let copyResult: "success" | "error" | undefined;
  let copyResultTimer: number | undefined;

  const replaceAuthorizationHeader = (
    tab: RequestTab,
    next:
      | Omit<RequestTab["headers"][number], "id">
      | undefined,
  ): void => {
    const existing = authorizationHeaders(tab)[0];
    const headers = tab.headers.filter(
      (header) => header.key.trim().toLowerCase() !== "authorization",
    );
    if (next) {
      const replacement = {
        id: existing?.id ?? `header-authorization-${crypto.randomUUID()}`,
        ...next,
      };
      const index = existing
        ? tab.headers.findIndex((header) => header.id === existing.id)
        : headers.length;
      headers.splice(Math.min(index, headers.length), 0, replacement);
    }
    updatingAuthHeader = true;
    try {
      workspaceStore.getState().updateTab(tab.id, {
        headers,
        dirty: true,
        error: false,
        userError: undefined,
      });
    } finally {
      updatingAuthHeader = false;
    }
  };

  const writeBasicAuth = (
    tab: RequestTab,
    credentials: BasicAuthCredentials,
  ): void => {
    basicDraft = { tabID: tab.id, ...credentials };
    replaceAuthorizationHeader(tab, {
      enabled: isValidBasicAuthUsername(credentials.username),
      key: "Authorization",
      value: basicAuthorizationValue(credentials),
      description: t("context.basicAuthGenerated"),
      source: "Generated",
    });
  };

  const maskSensitiveContext = (): void => {
    if (
      !showSecrets &&
      !showBasicPassword &&
      copyResult === undefined
    ) {
      return;
    }
    showSecrets = false;
    showBasicPassword = false;
    copyResult = undefined;
    if (copyResultTimer !== undefined) {
      window.clearTimeout(copyResultTimer);
      copyResultTimer = undefined;
    }
    render();
  };

  const render = () => {
    if (disposed) return;
    const state = workspaceStore.getState();
    const currentTab = state.tabs.find((tab) => tab.id === state.activeTabID);
    const resolvedVars = resolveWorkspaceVariables(bootstrap, state);
    const variables = resolvedVars.values;
    const variableEntries = Object.entries(variables);
    const hasSecrets = variableEntries.some(([key]) => isSecretKey(key));
    const authHeaders = authorizationHeaders(currentTab);
    const enabledAuthHeaders = authHeaders.filter((header) => header.enabled);
    const authHeader = enabledAuthHeaders[0] ?? authHeaders[0];
    const currentAuthKind = authorizationKind(currentTab?.headers ?? []);
    const decodedBasic =
      currentAuthKind === "basic"
        ? parseBasicAuthorizationValue(authHeader?.value ?? "")
        : undefined;
    if (
      currentTab &&
      currentAuthKind === "basic" &&
      basicDraft?.tabID !== currentTab.id
    ) {
      basicDraft = {
        tabID: currentTab.id,
        username: decodedBasic?.username ?? "",
        password: decodedBasic?.password ?? "",
      };
    } else if (!currentTab || currentAuthKind !== "basic") {
      basicDraft = undefined;
    }
    const basicCredentials =
      basicDraft?.tabID === currentTab?.id
        ? basicDraft
        : decodedBasic;
    const authorizationValue = authHeader?.value.trim() ?? "";
    const authorizationReady = Boolean(
      enabledAuthHeaders.length === 1 &&
        authHeader?.enabled &&
        (currentAuthKind === "basic"
          ? isValidBasicAuthUsername(basicCredentials?.username ?? "")
          : authorizationValue &&
            authorizationValue.toLowerCase() !== "bearer" &&
            !hasMissingVariables(authHeader.value, variables)),
    );
    const authorizationStatus = !currentTab
      ? t("context.noActiveRequest")
      : authorizationReady
        ? t("context.ready")
        : authHeader?.enabled
          ? t("context.authorizationMissing")
          : authHeader
            ? t("context.authorizationDisabled")
            : t("context.noAuth");
    const focused =
      document.activeElement instanceof HTMLElement &&
      root.contains(document.activeElement)
        ? document.activeElement
        : undefined;
    const focusKey = focused?.dataset.focus;

    setHTML(
      root,
      html`
        <aside class="context-panel" aria-label="${t("context.panel")}">
          <div class="context-tabs">
            <div role="tablist" aria-label="${t("context.views")}">
              <button
                type="button"
                id="context-tab-variables"
                role="tab"
                data-context-view="variables"
                data-state="${activeView === "variables"
                  ? "active"
                  : "inactive"}"
                aria-selected="${activeView === "variables"
                  ? "true"
                  : "false"}"
                aria-controls="context-content-variables"
                tabindex="${activeView === "variables" ? "0" : "-1"}"
              >
                ${icon("braces", 14)}
                ${t("context.variables")}
              </button>
              <button
                type="button"
                id="context-tab-auth"
                role="tab"
                data-context-view="auth"
                data-state="${activeView === "auth" ? "active" : "inactive"}"
                aria-selected="${activeView === "auth" ? "true" : "false"}"
                aria-controls="context-content-auth"
                tabindex="${activeView === "auth" ? "0" : "-1"}"
              >
                ${icon(authorizationReady ? "check" : "warning", 14)}
                ${t("context.auth")}
              </button>
            </div>

            <section
              id="context-content-variables"
              class="context-content"
              role="tabpanel"
              aria-labelledby="context-tab-variables"
              ${activeView === "variables" ? "" : "hidden"}
            >
              <div class="context-heading">
                <div>
                  <span>${t("context.activeEnvironment")}</span>
                  <strong>
                    ${resolvedVars.environmentID === "none"
                      ? t("chrome.noEnvironment")
                      : resolvedVars.environmentName}
                  </strong>
                </div>
              </div>
              ${variableEntries.length > 0
                ? html`
                    <div class="variable-list" role="list">
                      ${variableEntries.map(([key, value]) => {
                        const secret = isSecretKey(key);
                        return html`
                          <div class="variable-row" role="listitem">
                            <div>
                              <code>{{${key}}}</code>
                              <span
                                class="${secret && !showSecrets
                                  ? "secret-value-masked"
                                  : ""}"
                                aria-label="${secret && !showSecrets
                                  ? t("context.secretHidden")
                                  : value}"
                              >
                                ${secret && !showSecrets
                                  ? "••••••••••••"
                                  : value}
                              </span>
                            </div>
                            <button
                              type="button"
                              class="icon-button"
                              data-action="copy-variable"
                              data-variable-key="${key}"
                              data-focus="copy-variable:${key}"
                              aria-label="${t(
                                secret
                                  ? "context.copyVariableReference"
                                  : "context.copyVariable",
                                { key },
                              )}"
                              title="${t(
                                secret
                                  ? "context.copyVariableReference"
                                  : "context.copyVariable",
                                { key },
                              )}"
                            >
                              ${icon("copy", 13)}
                            </button>
                          </div>
                        `;
                      })}
                    </div>
                  `
                : html`
                    <p class="context-note">${t("context.noVariables")}</p>
                  `}
              ${hasSecrets
                ? html`
                    <button
                      type="button"
                      class="show-secrets"
                      data-action="toggle-secrets"
                      data-focus="toggle-secrets"
                      data-state="${showSecrets ? "revealed" : "masked"}"
                      aria-pressed="${showSecrets ? "true" : "false"}"
                    >
                      ${icon(showSecrets ? "eye-off" : "eye", 14)}
                      ${showSecrets
                        ? t("context.hideSecrets")
                        : t("context.showSecrets")}
                    </button>
                  `
                : ""}
              ${variableEntries.length > 0
                ? html`
                    <p class="context-note">
                      ${t("context.editVariablesHint")}
                    </p>
                  `
                : ""}
              ${copyResult
                ? html`
                    <p
                      class="context-feedback ${copyResult}"
                      role="${copyResult === "error"
                        ? "alert"
                        : "status"}"
                    >
                      ${icon(
                        copyResult === "error" ? "error" : "check",
                        13,
                      )}
                      ${t(
                        copyResult === "error"
                          ? "common.copyFailed"
                          : "common.copied",
                      )}
                    </p>
                  `
                : ""}
            </section>

            <section
              id="context-content-auth"
              class="context-content"
              role="tabpanel"
              aria-labelledby="context-tab-auth"
              ${activeView === "auth" ? "" : "hidden"}
            >
              <div class="context-heading">
                <div>
                  <span>${t("context.requestAuth")}</span>
                  <strong data-auth-heading-status>${authorizationStatus}</strong>
                </div>
                <span
                  class="auth-status ready"
                  data-auth-ready
                  ${authorizationReady ? "" : "hidden"}
                >
                  ${icon("check", 12)} ${t("context.ready")}
                </span>
              </div>

              ${!currentTab
                ? html`
                    <div class="auth-empty-state no-active-request">
                      ${icon("request", 20)}
                      <strong>${t("context.noActiveRequest")}</strong>
                      <span>${t("context.noActiveRequestDescription")}</span>
                    </div>
                    <button
                      type="button"
                      class="button primary auth-context-action"
                      data-action="new-request"
                      data-focus="auth-action"
                    >
                      ${icon("plus", 14)} ${t("chrome.newRequest")}
                    </button>
                  `
                : html`
                    <label class="auth-type-field">
                      <span>${t("context.authType")}</span>
                      <select
                        data-auth-type
                        data-focus="auth-type"
                        aria-label="${t("context.authType")}"
                      >
                        <option
                          value="none"
                          ${currentAuthKind === "none" ? "selected" : ""}
                        >
                          ${t("context.authTypeNone")}
                        </option>
                        <option
                          value="basic"
                          ${currentAuthKind === "basic" ? "selected" : ""}
                        >
                          ${t("context.authTypeBasic")}
                        </option>
                        ${currentAuthKind === "header"
                          ? html`
                              <option value="header" selected>
                                ${t("context.authTypeHeader")}
                              </option>
                            `
                          : ""}
                      </select>
                    </label>

                    ${currentAuthKind === "basic"
                      ? html`
                          <div class="basic-auth-form">
                            <label class="auth-field">
                              <span>${t("context.basicUsername")}</span>
                              <input
                                type="text"
                                data-basic-auth-field="username"
                                data-focus="basic-auth-username"
                                value="${basicCredentials?.username ?? ""}"
                                maxlength="1024"
                                autocomplete="off"
                                autocapitalize="off"
                                spellcheck="false"
                                aria-invalid="${isValidBasicAuthUsername(
                                  basicCredentials?.username ?? "",
                                )
                                  ? "false"
                                  : "true"}"
                                placeholder="${t(
                                  "context.basicUsernamePlaceholder",
                                )}"
                              />
                            </label>
                            <p
                              class="auth-field-error"
                              data-basic-username-error
                              role="alert"
                              ${(basicCredentials?.username ?? "").includes(":")
                                ? ""
                                : "hidden"}
                            >
                              ${t("context.basicUsernameInvalid")}
                            </p>
                            <label class="auth-field">
                              <span>${t("context.basicPassword")}</span>
                              <span class="auth-password-control">
                                <input
                                  type="${showBasicPassword
                                    ? "text"
                                    : "password"}"
                                  data-basic-auth-field="password"
                                  data-focus="basic-auth-password"
                                  value="${basicCredentials?.password ?? ""}"
                                  maxlength="4096"
                                  autocomplete="off"
                                  spellcheck="false"
                                  placeholder="${t(
                                    "context.basicPasswordPlaceholder",
                                  )}"
                                />
                                <button
                                  type="button"
                                  class="icon-button"
                                  data-action="toggle-basic-password"
                                  data-focus="toggle-basic-password"
                                  aria-pressed="${showBasicPassword
                                    ? "true"
                                    : "false"}"
                                  aria-label="${t(
                                    showBasicPassword
                                      ? "context.hideBasicPassword"
                                      : "context.showBasicPassword",
                                  )}"
                                  title="${t(
                                    showBasicPassword
                                      ? "context.hideBasicPassword"
                                      : "context.showBasicPassword",
                                  )}"
                                >
                                  ${icon(
                                    showBasicPassword ? "eye-off" : "eye",
                                    14,
                                  )}
                                </button>
                              </span>
                            </label>
                          </div>
                          <p class="context-note auth-security-note">
                            ${icon("info", 13)}
                            <span>${t("context.basicSessionOnly")}</span>
                          </p>
                          <button
                            type="button"
                            class="button auth-context-action"
                            data-action="open-headers"
                            data-focus="auth-action"
                          >
                            ${t("context.editInHeaders")}
                          </button>
                        `
                      : currentAuthKind === "header"
                        ? html`
                            <div class="auth-context-card">
                              ${icon(
                                authorizationReady ? "check" : "warning",
                                18,
                              )}
                              <div>
                                <strong>
                                  ${t("context.authorizationHeader")}
                                </strong>
                                <span>
                                  ${authHeader?.enabled
                                    ? authorizationReady
                                      ? t("context.authEnabledHidden")
                                      : t(
                                          "context.authEnabledIncomplete",
                                        )
                                    : t("context.authDisabledNotSent")}
                                </span>
                                <code>••••••••••••••••</code>
                              </div>
                            </div>
                            <button
                              type="button"
                              class="button auth-context-action"
                              data-action="open-headers"
                              data-focus="auth-action"
                            >
                              ${t("context.editInHeaders")}
                            </button>
                            <p class="context-note">
                              ${t("context.secretNotShown")}
                            </p>
                          `
                        : html`
                            <div class="auth-empty-state">
                              ${icon("warning", 20)}
                              <strong>${t("context.noAuth")}</strong>
                              <span>${t("context.noAuthDescription")}</span>
                            </div>
                          `}
                  `}
            </section>
          </div>
        </aside>
      `,
    );
    if (focusKey) {
      const replacement = [
        ...root.querySelectorAll<HTMLElement>("[data-focus]"),
      ].find((element) => element.dataset.focus === focusKey);
      if (replacement && !replacement.matches(":disabled")) {
        replacement.focus({ preventScroll: true });
      }
    }
  };

  const selectView = (view: ContextView, focus = false) => {
    if (view === activeView && !focus) return;
    activeView = view;
    render();
    if (focus) {
      root
        .querySelector<HTMLElement>(`[data-context-view="${view}"]`)
        ?.focus();
    }
  };

  lifecycle.listen(root, "input", (event) => {
    const input = event.target;
    if (
      !(input instanceof HTMLInputElement) ||
      !input.dataset.basicAuthField
    ) {
      return;
    }
    const tab = activeRequestTab();
    if (!tab || authorizationKind(tab.headers) !== "basic") return;
    const username =
      root.querySelector<HTMLInputElement>(
        '[data-basic-auth-field="username"]',
      )?.value ?? "";
    const password =
      root.querySelector<HTMLInputElement>(
        '[data-basic-auth-field="password"]',
      )?.value ?? "";
    writeBasicAuth(tab, { username, password });
    const usernameInput = root.querySelector<HTMLInputElement>(
      '[data-basic-auth-field="username"]',
    );
    usernameInput?.setAttribute(
      "aria-invalid",
      isValidBasicAuthUsername(username) ? "false" : "true",
    );
    const ready = isValidBasicAuthUsername(username);
    const status = root.querySelector<HTMLElement>(
      "[data-auth-heading-status]",
    );
    if (status) {
      status.textContent = t(
        ready ? "context.ready" : "context.authorizationMissing",
      );
    }
    const readyBadge = root.querySelector<HTMLElement>("[data-auth-ready]");
    if (readyBadge) readyBadge.hidden = !ready;
    const usernameError = root.querySelector<HTMLElement>(
      "[data-basic-username-error]",
    );
    if (usernameError) usernameError.hidden = !username.includes(":");
  });

  lifecycle.listen(root, "change", (event) => {
    const select = event.target;
    if (
      !(select instanceof HTMLSelectElement) ||
      !select.hasAttribute("data-auth-type")
    ) {
      return;
    }
    const tab = activeRequestTab();
    if (!tab) return;
    if (select.value === "none") {
      basicDraft = undefined;
      showBasicPassword = false;
      replaceAuthorizationHeader(tab, undefined);
    } else if (select.value === "basic") {
      showBasicPassword = false;
      writeBasicAuth(tab, { username: "", password: "" });
    }
    render();
    root
      .querySelector<HTMLElement>(
        select.value === "basic"
          ? '[data-basic-auth-field="username"]'
          : "[data-auth-type]",
      )
      ?.focus({ preventScroll: true });
  });

  lifecycle.listen(root, "click", async (event) => {
    const viewTarget = eventElement<HTMLElement>(event, "[data-context-view]");
    const view = viewTarget?.dataset.contextView as ContextView | undefined;
    if (view && contextViews.includes(view)) {
      selectView(view);
      return;
    }

    const actionTarget = eventElement<HTMLElement>(event, "[data-action]");
    const action = actionTarget?.dataset.action;
    if (!action) return;
    if (action === "toggle-secrets") {
      showSecrets = !showSecrets;
      copyResult = undefined;
      render();
      return;
    }
    if (action === "toggle-basic-password") {
      showBasicPassword = !showBasicPassword;
      render();
      root
        .querySelector<HTMLInputElement>(
          '[data-basic-auth-field="password"]',
        )
        ?.focus({ preventScroll: true });
      return;
    }
    if (action === "copy-variable") {
      const key = actionTarget?.dataset.variableKey;
      if (!key) return;
      const state = workspaceStore.getState();
      const variables = resolveWorkspaceVariables(bootstrap, state).values;
      const value = variables[key];
      if (value === undefined) return;
      const copied = await copyText(
        isSecretKey(key) ? `{{${key}}}` : value,
      );
      if (disposed) return;
      copyResult = copied ? "success" : "error";
      if (copyResultTimer !== undefined) {
        window.clearTimeout(copyResultTimer);
      }
      if (actionTarget.isConnected) {
        actionTarget.focus({ preventScroll: true });
      }
      render();
      copyResultTimer = window.setTimeout(() => {
        copyResult = undefined;
        copyResultTimer = undefined;
        render();
      }, 2500);
      return;
    }
    if (action === "new-request") {
      applicationCommands.openRequestDraft({
        name: t("chrome.untitledRequest"),
      });
      return;
    }
    if (action === "open-headers") {
      const tab = activeRequestTab();
      if (tab) {
        workspaceStore.getState().updateTab(tab.id, {
          requestSection: "headers",
        });
      }
      return;
    }
  });

  lifecycle.listen(root, "keydown", (event) => {
    const target = eventElement<HTMLElement>(event, "[data-context-view]");
    const current = target?.dataset.contextView as ContextView | undefined;
    if (!current || !contextViews.includes(current)) return;
    const index = contextViews.indexOf(current);
    let next: ContextView | undefined;
    if (event.key === "ArrowRight" || event.key === "ArrowDown") {
      next = contextViews[(index + 1) % contextViews.length];
    } else if (event.key === "ArrowLeft" || event.key === "ArrowUp") {
      next =
        contextViews[
          (index - 1 + contextViews.length) % contextViews.length
        ];
    } else if (event.key === "Home") {
      next = contextViews[0];
    } else if (event.key === "End") {
      next = contextViews[contextViews.length - 1];
    }
    if (!next) return;
    event.preventDefault();
    selectView(next, true);
  });

  lifecycle.add(
    workspaceStore.subscribe((state, previous) => {
      if (state.activeTabID !== previous.activeTabID) {
        basicDraft = undefined;
        showBasicPassword = false;
      }
      if (
        state.activeEnvironmentID !== previous.activeEnvironmentID ||
        (state.activeView !== previous.activeView &&
          state.activeView !== "requests") ||
        (state.rightVisible !== previous.rightVisible && !state.rightVisible)
      ) {
        maskSensitiveContext();
      }
      const activeHeaders = state.tabs.find(
        (tab) => tab.id === state.activeTabID,
      )?.headers;
      const previousActiveHeaders = previous.tabs.find(
        (tab) => tab.id === previous.activeTabID,
      )?.headers;
      if (
        state.activeEnvironmentID !== previous.activeEnvironmentID ||
        state.environmentVariables !== previous.environmentVariables ||
        state.customEnvironments !== previous.customEnvironments ||
        state.globalVariables !== previous.globalVariables ||
        state.activeTabID !== previous.activeTabID ||
        activeHeaders !== previousActiveHeaders
      ) {
        if (
          updatingAuthHeader &&
          state.activeEnvironmentID === previous.activeEnvironmentID &&
          state.environmentVariables === previous.environmentVariables &&
          state.customEnvironments === previous.customEnvironments &&
          state.globalVariables === previous.globalVariables &&
          state.activeTabID === previous.activeTabID
        ) {
          return;
        }
        if (activeHeaders !== previousActiveHeaders) {
          basicDraft = undefined;
        }
        render();
      }
    }),
  );
  lifecycle.add(subscribeLocale(render));
  lifecycle.listen(window, "blur", maskSensitiveContext);
  const rightPanel = root.closest<HTMLElement>("[data-right-panel]");
  if (rightPanel && typeof MutationObserver !== "undefined") {
    const visibilityObserver = new MutationObserver(() => {
      if (
        rightPanel.hasAttribute("inert") ||
        rightPanel.getAttribute("aria-hidden") === "true"
      ) {
        maskSensitiveContext();
      }
    });
    visibilityObserver.observe(rightPanel, {
      attributes: true,
      attributeFilter: ["aria-hidden", "inert"],
    });
    lifecycle.add(() => visibilityObserver.disconnect());
  }
  render();

  return {
    dispose() {
      disposed = true;
      if (copyResultTimer !== undefined) {
        window.clearTimeout(copyResultTimer);
      }
      lifecycle.dispose();
      root.replaceChildren();
    },
  };
}
