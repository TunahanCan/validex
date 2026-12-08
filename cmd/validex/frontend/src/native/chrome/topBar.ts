import {
  Lifecycle,
  eventElement,
  html,
  setHTML,
  type Disposable,
} from "../../core/dom.js";
import { icon } from "../../core/icons.js";
import {
  openMenu,
  type OpenOverlay,
} from "../../core/overlays.js";
import { applicationCommands } from "../../app/commands.js";
import {
  getLocale,
  setLocale,
  subscribeLocale,
  t,
} from "../../i18n/locale.js";
import type {
  BootstrapData,
  DensityPreference,
  ThemePreference,
} from "../../lib/types.js";
import {
  localizedBootstrapEnvironmentName,
  localizedBootstrapWorkspaceName,
} from "../../lib/bootstrap.js";
import { allWorkspaceEnvironments } from "../../lib/environments.js";
import { formatShortcut } from "../../lib/platform.js";
import {
  hasLocalizedUserError,
  localizeUserError,
} from "../../lib/userErrors.js";
import { workspaceStore } from "../../stores/workspace.js";
import { workspaceDefinition } from "../workspaces.js";
import { openKeyboardShortcutsDialog } from "./shortcutsDialog.js";
import { openUpdatesDialog } from "./updateDialog.js";
import type { WorkspaceLayoutCommands } from "./workspaceLayoutCommands.js";

export function mountTopBar(
  root: HTMLElement,
  bootstrap: BootstrapData,
  layoutCommands: WorkspaceLayoutCommands,
): Disposable {
  const lifecycle = new Lifecycle();
  let disposed = false;
  let activeSettingsMenu: OpenOverlay | undefined;
  let importPending = false;
  let notice: { tone: "success" | "error"; message: string } | undefined;
  let rendering = false;

  const render = () => {
    if (disposed || rendering) return;
    rendering = true;
    const state = workspaceStore.getState();
    const focused =
      document.activeElement instanceof HTMLElement &&
      root.contains(document.activeElement)
        ? document.activeElement
        : undefined;
    const focusKey = focused?.dataset.focus;
    try {
      setHTML(
        root,
        html`
          <header class="topbar">
            <button
              type="button"
              class="brand"
              data-action="home"
              data-focus="home"
              aria-label="${t("chrome.validexHome")}"
              title="${t("chrome.validexHome")}"
            >
              <img
                class="brand-mark"
                src="./appicon.svg"
                width="36"
                height="36"
                alt=""
                aria-hidden="true"
              />
              <strong>Validex</strong>
            </button>
            <span class="topbar-divider"></span>
            <div class="workspace-identity">
              <span>${t("chrome.workspace")}</span>
              <strong>${localizedBootstrapWorkspaceName(bootstrap)}</strong>
            </div>
            <span
              class="mobile-workspace-context"
              title="${t(workspaceDefinition(state.activeView).labelKey)}"
              aria-hidden="true"
            >${t(workspaceDefinition(state.activeView).labelKey)}</span>
            ${(() => {
              const environments = allWorkspaceEnvironments(bootstrap, state);
              const activeEnv =
                environments.find(
                  (candidate) => candidate.id === state.activeEnvironmentID,
                ) ?? environments[0];
              const isProdGuard =
                Boolean(activeEnv) &&
                activeEnv.id !== "none" &&
                activeEnv.color === "rose";
              const activeColor =
                activeEnv && activeEnv.id !== "none"
                  ? activeEnv.color
                  : "slate";
              return html`
                <div
                  class="environment-select-group${isProdGuard
                    ? " is-production-env"
                    : ""}"
                  data-active-env-color="${activeColor}"
                  title="${isProdGuard
                    ? t("sidebar.env.prodCaution")
                    : t("chrome.environment")}"
                >
                  <label class="environment-select">
                    <span
                      class="env-topbar-dot env-color-${activeColor}"
                      aria-hidden="true"
                    ></span>
                    <span class="env-topbar-label">${t("chrome.environment")}</span>
                    <select
                      data-environment
                      data-focus="environment"
                      aria-label="${t("chrome.environment")}"
                      title="${isProdGuard
                        ? t("sidebar.env.prodCaution")
                        : t("chrome.environment")}"
                      ${environments.length === 0 ? "disabled" : ""}
                    >
                      ${environments.length > 0
                        ? environments.map(
                            (environment) => html`
                              <option
                                value="${environment.id}"
                                ${environment.id === state.activeEnvironmentID
                                  ? "selected"
                                  : ""}
                              >
                                ${environment.isCustom
                                  ? environment.name
                                  : localizedBootstrapEnvironmentName(
                                      environment,
                                    )}
                              </option>
                            `,
                          )
                        : html`
                            <option value="none" selected>
                              ${t("chrome.noEnvironment")}
                            </option>
                          `}
                    </select>
                  </label>
                  <button
                    type="button"
                    class="icon-button environment-manage-button"
                    data-action="manage-environments"
                    data-focus="manage-environments"
                    aria-label="${t("sidebar.env.manageShortcut")}"
                    title="${t("sidebar.env.manageShortcut")}"
                  >
                    ${icon("globe", 14)}
                  </button>
                </div>
              `;
            })()}
            <button
              type="button"
              class="global-search"
              data-action="palette"
              data-focus="palette"
              aria-label="${t("chrome.openCommandPalette")}"
              aria-keyshortcuts="Meta+K Control+K"
              title="${t("chrome.openCommandPalette")}"
            >
              ${icon("search", 14)}
              <span>${t("chrome.searchCommands")}</span>
              <kbd>${formatShortcut("Mod+K")}</kbd>
            </button>
            <div class="topbar-actions">
              <button
                type="button"
                class="button primary topbar-desktop-action"
                data-action="new-request"
                data-focus="new-request"
                aria-keyshortcuts="Meta+T Control+T Meta+N Control+N"
                title="${t("chrome.newRequestShortcut")}"
              >
                ${icon("plus", 14)} ${t("chrome.newRequest")}
              </button>
              <button
                type="button"
                class="button secondary topbar-import-button topbar-desktop-action"
                data-action="import"
                data-focus="import"
                aria-label="${t("chrome.importOpenAPI")}"
                aria-busy="${importPending ? "true" : "false"}"
                title="${importPending
                  ? t("chrome.importOpenAPIPending")
                  : t("chrome.importOpenAPI")}"
                ${importPending ? "disabled" : ""}
              >
                ${icon(importPending ? "spinner" : "import", 15, importPending ? "spin" : "")}
                <span>${importPending
                  ? t("chrome.importOpenAPIPending")
                  : t("chrome.importOpenAPI")}</span>
              </button>
              <button
                type="button"
                class="icon-button topbar-desktop-action"
                data-action="settings"
                data-focus="settings"
                aria-label="${t("chrome.layoutAndSettings")}"
                aria-haspopup="menu"
                title="${t("chrome.layoutAndSettings")}"
              >
                ${icon("settings", 16)}
              </button>
              <button
                type="button"
                class="icon-button mobile-more-button"
                data-action="mobile-more"
                data-focus="mobile-more"
                aria-label="${t("chrome.moreActions")}"
                aria-haspopup="menu"
                aria-expanded="false"
                title="${t("chrome.moreActions")}"
              >
                ${icon("more", 17)}
              </button>
            </div>
          </header>
          ${notice
            ? html`
                <div
                  class="toast topbar-notice ${notice.tone}"
                  role="${notice.tone === "error" ? "alert" : "status"}"
                  aria-live="${notice.tone === "error"
                    ? "assertive"
                    : "polite"}"
                  aria-atomic="true"
                >
                  ${icon(notice.tone === "error" ? "error" : "check", 15)}
                  <span>${notice.message}</span>
                  <button
                    type="button"
                    class="icon-button"
                    data-action="dismiss-notice"
                    data-focus="dismiss-notice"
                    aria-label="${t("chrome.dismissNotification")}"
                    title="${t("chrome.dismissNotification")}"
                  >
                    ${icon("close", 13)}
                  </button>
                </div>
              `
            : ""}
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
    } finally {
      rendering = false;
    }
  };

  const importOpenAPI = async (restoreFocusKey = "import") => {
    if (importPending) return;
    const restoreImportFocus =
      (document.activeElement instanceof HTMLElement &&
        document.activeElement.dataset.focus === restoreFocusKey) ||
      restoreFocusKey !== "import";
    importPending = true;
    notice = undefined;
    render();
    try {
      const result = await applicationCommands.importOpenAPI();
      if (disposed) return;
      if (result.canceled) return;
      if (result.error) {
        const localized = localizeUserError(result.error, t);
        const knownErrors = {
          runtime_unavailable: "requests.openapiImport.runtimeUnavailable",
          file_dialog_failed: "requests.openapiImport.fileDialogFailed",
          invalid_openapi: "requests.openapiImport.invalid",
        } as const;
        const key =
          knownErrors[result.error.code as keyof typeof knownErrors];
        notice = {
          tone: "error",
          message: hasLocalizedUserError(result.error)
            ? `${localized.title}: ${localized.message}`
            : key
            ? t(key)
            : t("requests.openapiImport.failed", {
                details: result.error.message,
              }),
        };
      } else {
        notice = {
          tone: "success",
          message: t(
            result.endpoints.length === 1
              ? "chrome.importSuccess.one"
              : "chrome.importSuccess.many",
            {
              title: result.title,
              version: result.version,
              count: result.endpoints.length,
            },
          ),
        };
      }
    } catch {
      if (disposed) return;
      notice = {
        tone: "error",
        message: t("requests.openapiImport.unexpected"),
      };
    } finally {
      importPending = false;
      if (disposed) return;
      render();
      if (restoreImportFocus) {
        root
          .querySelector<HTMLElement>(
            `[data-focus="${restoreFocusKey}"]`,
          )
          ?.focus({ preventScroll: true });
      }
    }
  };

  const openSettingsMenu = (
    target: HTMLElement,
    includeGlobalActions: boolean,
  ) => {
    const state = workspaceStore.getState();
    const restoreFocusKey = target.dataset.focus ?? "settings";
    const restoreSettingsFocus = () => {
      window.requestAnimationFrame(() => {
        root
          .querySelector<HTMLElement>(
            `[data-focus="${restoreFocusKey}"]`,
          )
          ?.focus({ preventScroll: true });
      });
    };
    const setTheme = (theme: ThemePreference) => {
      workspaceStore.getState().setTheme(theme);
      restoreSettingsFocus();
    };
    const setDensity = (density: DensityPreference) => {
      workspaceStore.getState().setDensity(density);
      restoreSettingsFocus();
    };
    activeSettingsMenu?.dispose();
    activeSettingsMenu = openMenu({
      anchor: target,
      align: "end",
      restoreFocus: target,
      label: includeGlobalActions
        ? t("chrome.moreActions")
        : t("chrome.layoutAndSettings"),
      entries: [
        ...(includeGlobalActions
          ? [
              {
                label: t("chrome.newRequest"),
                icon: "plus" as const,
                action: () => {
                  applicationCommands.openRequestDraft({
                    name: t("chrome.untitledRequest"),
                  });
                },
              },
              {
                label: importPending
                  ? t("chrome.importOpenAPIPending")
                  : t("chrome.importOpenAPI"),
                icon: "import" as const,
                disabled: importPending,
                action: () => void importOpenAPI(restoreFocusKey),
              },
              { kind: "separator" as const },
            ]
          : []),
        ...(state.activeView === "requests"
          ? [
              {
                label: t("chrome.toggleRequestPanel"),
                icon: "panel-left" as const,
                action: () => layoutCommands.togglePanel("left", target),
              },
              {
                label: t("chrome.toggleContextPanel"),
                icon: "panel-right" as const,
                action: () => layoutCommands.togglePanel("right", target),
              },
              {
                label: t("chrome.response", {
                  placement:
                    state.responsePlacement === "vertical"
                      ? t("chrome.responseRight")
                      : t("chrome.responseBottom"),
                }),
                action: () => {
                  workspaceStore
                    .getState()
                    .setResponsePlacement(
                      state.responsePlacement === "vertical"
                        ? "horizontal"
                        : "vertical",
                    );
                  restoreSettingsFocus();
                },
              },
              {
                label: t("chrome.resetLayout"),
                icon: "refresh" as const,
                action: () => layoutCommands.resetLayout(target),
              },
              { kind: "separator" as const },
            ]
          : []),
        {
          label: t("chrome.themeSystem"),
          icon: "settings",
          role: "menuitemradio",
          checked: state.theme === "system",
          disabled: state.theme === "system",
          action: () => setTheme("system"),
        },
        {
          label: t("chrome.themeLight"),
          icon: "sun",
          role: "menuitemradio",
          checked: state.theme === "light",
          disabled: state.theme === "light",
          action: () => setTheme("light"),
        },
        {
          label: t("chrome.themeDark"),
          icon: "moon",
          role: "menuitemradio",
          checked: state.theme === "dark",
          disabled: state.theme === "dark",
          action: () => setTheme("dark"),
        },
        { kind: "separator" },
        {
          label: t("chrome.densityCompact"),
          icon: "panel-left",
          role: "menuitemradio",
          checked: state.density !== "comfortable",
          disabled: state.density !== "comfortable",
          action: () => setDensity("compact"),
        },
        {
          label: t("chrome.densityComfortable"),
          icon: "panel-right",
          role: "menuitemradio",
          checked: state.density === "comfortable",
          disabled: state.density === "comfortable",
          action: () => setDensity("comfortable"),
        },
        { kind: "separator" },
        {
          label: "Türkçe",
          icon: "language",
          role: "menuitemradio",
          checked: getLocale() === "tr",
          disabled: getLocale() === "tr",
          action: () => {
            setLocale("tr");
            restoreSettingsFocus();
          },
        },
        {
          label: "English",
          icon: "language",
          role: "menuitemradio",
          checked: getLocale() === "en",
          disabled: getLocale() === "en",
          action: () => {
            setLocale("en");
            restoreSettingsFocus();
          },
        },
        { kind: "separator" },
        {
          label: t("updates.menuLabel"),
          icon: "download",
          action: () => openUpdatesDialog(bootstrap.appVersion, target),
        },
        {
          label: t("chrome.keyboardShortcuts"),
          icon: "terminal",
          shortcut: formatShortcut("Mod+/"),
          action: () => openKeyboardShortcutsDialog(target),
        },
      ],
    });
  };

  lifecycle.listen(root, "change", (event) => {
    const select = event.target;
    if (select instanceof HTMLSelectElement && select.matches("[data-environment]")) {
      workspaceStore.getState().setEnvironment(select.value);
    }
  });
  lifecycle.listen(root, "click", (event) => {
    const target = eventElement<HTMLElement>(event, "[data-action]");
    const action = target?.dataset.action;
    if (!action) return;
    if (action === "home") {
      workspaceStore.getState().setActiveView("requests");
    } else if (action === "palette") {
      workspaceStore.getState().setCommandPaletteOpen(true);
    } else if (action === "new-request") {
      applicationCommands.openRequestDraft({
        name: t("chrome.untitledRequest"),
      });
    } else if (action === "import") {
      void importOpenAPI();
    } else if (action === "dismiss-notice") {
      notice = undefined;
      render();
      root
        .querySelector<HTMLElement>('[data-focus="import"]')
        ?.focus({ preventScroll: true });
    } else if (action === "manage-environments") {
      const store = workspaceStore.getState();
      if (store.activeView !== "requests") store.setActiveView("requests");
      if (!store.leftVisible) store.toggleLeft();
      store.setSidebarSection("environments");
    } else if (action === "settings" && target) {
      openSettingsMenu(target, false);
    } else if (action === "mobile-more" && target) {
      openSettingsMenu(target, true);
    }
  });

  const importListener = () => void importOpenAPI();
  window.addEventListener("validex:import-openapi", importListener);
  lifecycle.add(() =>
    window.removeEventListener("validex:import-openapi", importListener),
  );
  lifecycle.add(
    workspaceStore.subscribe((state, previous) => {
      if (
        state.activeEnvironmentID !== previous.activeEnvironmentID ||
        state.customEnvironments !== previous.customEnvironments ||
        state.activeView !== previous.activeView
      ) {
        render();
      }
    }),
  );
  lifecycle.add(
    subscribeLocale(() => {
      activeSettingsMenu?.dispose();
      activeSettingsMenu = undefined;
      notice = undefined;
      render();
    }),
  );
  render();
  return {
    dispose() {
      disposed = true;
      activeSettingsMenu?.dispose();
      lifecycle.dispose();
      root.replaceChildren();
    },
  };
}
