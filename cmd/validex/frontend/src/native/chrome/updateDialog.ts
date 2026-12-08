import { html, setHTML, type TrustedHTMLFragment } from "../../core/dom.js";
import { FEEDBACK_TONE, notify } from "../../core/feedback.js";
import { icon } from "../../core/icons.js";
import { presentDialog, type DialogHandle } from "../../core/overlays.js";
import { t } from "../../i18n/locale.js";
import { backend } from "../../lib/backend.js";
import type {
  UpdateCheckResult,
  UpdateInstallResult,
} from "../../lib/types.js";

const updateFeedStorageKey = "validex:update-feed-url";

let latestCheck: UpdateCheckResult | undefined;
const listeners = new Set<() => void>();

export function getSavedUpdateFeedURL(): string {
  try {
    return localStorage.getItem(updateFeedStorageKey)?.trim() ?? "";
  } catch {
    return "";
  }
}

export function setSavedUpdateFeedURL(url: string): void {
  try {
    const trimmed = url.trim();
    if (trimmed) {
      localStorage.setItem(updateFeedStorageKey, trimmed);
    } else {
      localStorage.removeItem(updateFeedStorageKey);
    }
  } catch {
    // Ignore storage restriction.
  }
}

export function getLatestUpdateCheck(): UpdateCheckResult | undefined {
  return latestCheck;
}

export function subscribeUpdateCheck(listener: () => void): () => void {
  listeners.add(listener);
  return () => listeners.delete(listener);
}

function notifyListeners(): void {
  for (const listener of listeners) listener();
}

export async function runUpdateCheck(
  manifestUrl?: string,
): Promise<UpdateCheckResult> {
  const effectiveURL =
    manifestUrl !== undefined ? manifestUrl : getSavedUpdateFeedURL();
  const result = await backend.checkForUpdates(
    effectiveURL ? { manifestUrl: effectiveURL } : {},
  );
  latestCheck = result;
  notifyListeners();
  return result;
}

function formatBytes(size?: number): string {
  if (!size || size <= 0) return "";
  if (size < 1024 * 1024) return `${(size / 1024).toFixed(0)} KiB`;
  return `${(size / (1024 * 1024)).toFixed(1)} MiB`;
}

export function openUpdatesDialog(
  currentVersion: string,
  trigger?: HTMLElement,
): DialogHandle {
  let checking = false;
  let installing = false;
  let result: UpdateCheckResult | undefined = latestCheck;
  let installResult: UpdateInstallResult | undefined;
  let customFeed = getSavedUpdateFeedURL();

  const renderBody = (): TrustedHTMLFragment => {
    const shownCurrent = result?.currentVersion || currentVersion;
    const shownLatest = result?.latestVersion || "—";
    const sizeText = formatBytes(result?.assetSize);
    const shortHash = result?.assetSha256
      ? `${result.assetSha256.slice(0, 16)}…`
      : "";

    return html`
      <div class="update-modal-shell" data-update-dialog>
        <div class="env-modal-header">
          <div class="env-modal-title-group">
            ${icon("download", 16)}
            <h2>${t("updates.modalTitle")}</h2>
          </div>
          <button
            type="button"
            class="icon-button"
            data-dialog-close="close"
            aria-label="${t("updates.close")}"
          >
            ${icon("close", 16)}
          </button>
        </div>

        <div class="update-modal-body">
          <div class="update-version-grid">
            <div class="update-version-card">
              <span>${t("updates.currentVersion")}</span>
              <strong>v${shownCurrent}</strong>
            </div>
            <div class="update-version-card">
              <span>${t("updates.latestVersion")}</span>
              <strong>${result?.latestVersion ? `v${shownLatest}` : shownLatest}</strong>
            </div>
            <div class="update-version-card">
              <span>${t("updates.platform")}</span>
              <strong>${result?.platform || "—"}</strong>
            </div>
          </div>

          ${checking
            ? html`
                <div class="update-status-banner tone-info">
                  ${icon("spinner", 15, "spin")}
                  <span>${t("updates.checking")}</span>
                </div>
              `
            : installing
              ? html`
                  <div class="update-status-banner tone-info">
                    ${icon("spinner", 15, "spin")}
                    <span>${t("updates.installing")}</span>
                  </div>
                `
              : installResult?.installed
                ? html`
                    <div class="update-status-banner tone-success">
                      ${icon("check", 15)}
                      <span>
                        ${t(
                          installResult.restarting
                            ? "updates.installedRestarting"
                            : "updates.installedManualRestart",
                          { version: installResult.version || shownLatest },
                        )}
                      </span>
                    </div>
                  `
                : installResult?.error || result?.error
                  ? html`
                      <div class="update-status-banner tone-error" role="alert">
                        ${icon("warning", 15)}
                        <span>${installResult?.error || result?.error}</span>
                      </div>
                    `
                  : result?.updateAvailable
                    ? html`
                        <div class="update-status-banner tone-accent">
                          ${icon("download", 15)}
                          <div class="update-status-copy">
                            <strong
                              >${t("updates.availableTitle", {
                                version: result.latestVersion,
                              })}</strong
                            >
                            ${result.assetFile
                              ? html`
                                  <span class="update-asset-meta">
                                    ${result.assetFile}${sizeText
                                      ? ` · ${sizeText}`
                                      : ""}${shortHash
                                      ? ` · ${t("updates.shaLabel")} ${shortHash}`
                                      : ""}
                                  </span>
                                `
                              : ""}
                          </div>
                        </div>
                        <div class="update-notes-box">
                          <span>${t("updates.notesTitle")}</span>
                          <p>${result.notes || t("updates.notesEmpty")}</p>
                        </div>
                      `
                    : result
                      ? html`
                          <div class="update-status-banner tone-success">
                            ${icon("check", 15)}
                            <div class="update-status-copy">
                              <strong>${t("updates.upToDateTitle")}</strong>
                              <span
                                >${t("updates.upToDateBody", {
                                  version: shownCurrent,
                                })}</span
                              >
                            </div>
                          </div>
                        `
                      : ""}

          <details class="update-feed-details">
            <summary>${t("updates.feedLabel")}</summary>
            <div class="update-feed-row">
              <input
                type="url"
                class="env-modal-input"
                value="${customFeed}"
                placeholder="${t("updates.feedPlaceholder")}"
                data-update-feed-input
                spellcheck="false"
                autocomplete="off"
              />
            </div>
          </details>
        </div>

        <div class="env-modal-footer">
          <div class="env-modal-export-group">
            <button
              type="button"
              class="button secondary button-sm"
              data-update-action="check"
              ${checking || installing ? "disabled" : ""}
            >
              ${icon("refresh", 13)} ${t("updates.checkAgain")}
            </button>
            ${result?.downloadPage
              ? html`
                  <a
                    class="button secondary button-sm update-download-link"
                    href="${result.downloadPage}"
                    target="_blank"
                    rel="noreferrer"
                  >
                    ${icon("export", 12)} ${t("updates.openDownloadPage")}
                  </a>
                `
              : ""}
          </div>
          <div class="env-modal-export-group">
            ${result?.updateAvailable && result.canSelfUpdate && !installResult?.installed
              ? html`
                  <button
                    type="button"
                    class="button primary button-sm"
                    data-update-action="install"
                    ${checking || installing ? "disabled" : ""}
                  >
                    ${icon("download", 13)} ${t("updates.installNow")}
                  </button>
                `
              : ""}
            <button
              type="button"
              class="button secondary button-sm"
              data-dialog-close="close"
            >
              ${t("updates.close")}
            </button>
          </div>
        </div>
      </div>
    `;
  };

  const dialog = presentDialog(renderBody(), {
    className: "update-dialog",
    trigger,
  });

  const rerender = () => {
    if (!dialog.element.isConnected) return;
    setHTML(dialog.element, renderBody());
  };

  const syncCustomFeedFromInput = () => {
    const input = dialog.element.querySelector<HTMLInputElement>(
      "[data-update-feed-input]",
    );
    if (input) {
      customFeed = input.value.trim();
      setSavedUpdateFeedURL(customFeed);
    }
  };

  const triggerCheck = async () => {
    if (checking || installing) return;
    syncCustomFeedFromInput();
    checking = true;
    installResult = undefined;
    rerender();
    try {
      result = await runUpdateCheck(customFeed);
    } catch (err) {
      result = {
        currentVersion,
        latestVersion: "",
        updateAvailable: false,
        platform: result?.platform || "",
        canSelfUpdate: false,
        manifestUrl: customFeed,
        checkedAt: new Date().toISOString(),
        error: err instanceof Error ? err.message : String(err),
      };
    } finally {
      checking = false;
      rerender();
    }
  };

  const triggerInstall = async () => {
    if (checking || installing) return;
    syncCustomFeedFromInput();
    installing = true;
    installResult = undefined;
    rerender();
    try {
      installResult = await backend.installUpdate(
        customFeed ? { manifestUrl: customFeed } : {},
      );
      if (installResult.installed) {
        notify(
          t(
            installResult.restarting
              ? "updates.installedRestarting"
              : "updates.installedManualRestart",
            { version: installResult.version || result?.latestVersion || "" },
          ),
          FEEDBACK_TONE.SUCCESS,
        );
      }
    } catch (err) {
      installResult = {
        installed: false,
        restartRequired: false,
        restarting: false,
        error: err instanceof Error ? err.message : String(err),
      };
    } finally {
      installing = false;
      rerender();
    }
  };

  dialog.element.addEventListener("input", (event) => {
    const target = event.target;
    if (
      target instanceof HTMLInputElement &&
      target.hasAttribute("data-update-feed-input")
    ) {
      customFeed = target.value.trim();
    }
  });

  dialog.element.addEventListener("change", (event) => {
    const target = event.target;
    if (
      target instanceof HTMLInputElement &&
      target.hasAttribute("data-update-feed-input")
    ) {
      customFeed = target.value.trim();
      setSavedUpdateFeedURL(customFeed);
      notify(t("updates.feedSaved"), FEEDBACK_TONE.SUCCESS);
    }
  });

  dialog.element.addEventListener("click", (event) => {
    const btn =
      event.target instanceof Element
        ? event.target.closest<HTMLElement>("[data-update-action]")
        : null;
    const action = btn?.dataset.updateAction;
    if (action === "check") {
      void triggerCheck();
    } else if (action === "install") {
      void triggerInstall();
    }
  });

  // Always run a fresh check when the user opens the modal
  void triggerCheck();
  return dialog;
}
