import { html, setHTML, type Disposable, type TrustedHTMLFragment } from "../../core/dom.js";
import { FEEDBACK_TONE, notify } from "../../core/feedback.js";
import { icon } from "../../core/icons.js";
import { presentDialog, type DialogHandle } from "../../core/overlays.js";
import { t } from "../../i18n/locale.js";
import { backend } from "../../lib/backend.js";
import type { DataDirectoryInfo } from "../../lib/types.js";
import { collectionLibraryStore } from "../../stores/collectionLibrary.js";
import {
  applyWorkspaceStorageFiles,
  serializeWorkspaceStorageFiles,
  workspaceStore,
} from "../../stores/workspace.js";
import { copyText } from "../clipboard.js";

let cachedInfo: DataDirectoryInfo | undefined;
const listeners = new Set<() => void>();
let activeDialog: DialogHandle | undefined;
let suppressAutoSave = false;
let lastSavedPayloadKey = "";

export function getCachedDataDirectory(): DataDirectoryInfo | undefined {
  return cachedInfo;
}

export function subscribeDataDirectory(listener: () => void): () => void {
  listeners.add(listener);
  return () => listeners.delete(listener);
}

function notifyListeners(): void {
  for (const listener of listeners) listener();
}

export function dataDirectoryBasename(fullPath?: string): string {
  if (!fullPath) return "";
  const normalized = fullPath.replace(/[\\/]+$/, "");
  const parts = normalized.split(/[\\/]/).filter(Boolean);
  return parts[parts.length - 1] || normalized;
}

export async function refreshDataDirectory(): Promise<DataDirectoryInfo | undefined> {
  if (!backend.hasNativeDataDirectory()) return undefined;
  const info = await backend.getDataDirectory();
  cachedInfo = info;
  notifyListeners();
  return info;
}

async function flushWorkspaceFiles(): Promise<void> {
  if (!backend.hasNativeDataDirectory() || suppressAutoSave) return;
  const payload = serializeWorkspaceStorageFiles();
  const payloadKey = `${payload.environmentsJson}\n---\n${payload.settingsJson}`;
  if (payloadKey === lastSavedPayloadKey) return;
  const result = await backend.saveWorkspaceFiles(payload);
  if (result.saved) {
    lastSavedPayloadKey = payloadKey;
  }
}

export function initWorkspaceFileSync(): Disposable {
  let disposed = false;
  let saveTimer: number | undefined;

  const scheduleSave = () => {
    if (disposed || suppressAutoSave || !backend.hasNativeDataDirectory()) {
      return;
    }
    if (saveTimer !== undefined) window.clearTimeout(saveTimer);
    saveTimer = window.setTimeout(() => {
      saveTimer = undefined;
      void flushWorkspaceFiles();
    }, 450);
  };

  const unsubscribeStore = workspaceStore.subscribe((next, previous) => {
    if (
      next.activeEnvironmentID !== previous.activeEnvironmentID ||
      next.customEnvironments !== previous.customEnvironments ||
      next.environmentVariables !== previous.environmentVariables ||
      next.globalVariables !== previous.globalVariables ||
      next.requestHistory !== previous.requestHistory ||
      next.latestImportedSpec !== previous.latestImportedSpec ||
      next.tabs !== previous.tabs ||
      next.activeTabID !== previous.activeTabID ||
      next.theme !== previous.theme ||
      next.density !== previous.density ||
      next.responsePlacement !== previous.responsePlacement ||
      next.responseSize !== previous.responseSize ||
      next.leftVisible !== previous.leftVisible ||
      next.rightVisible !== previous.rightVisible ||
      next.leftWidth !== previous.leftWidth ||
      next.rightWidth !== previous.rightWidth ||
      next.activeView !== previous.activeView
    ) {
      scheduleSave();
    }
  });

  const handleManageEvent = () => {
    openDataFolderDialog();
  };
  window.addEventListener("validex:manage-data-folder", handleManageEvent);

  const startup = async () => {
    if (!backend.hasNativeDataDirectory()) return;
    const [info, snapshot] = await Promise.all([
      backend.getDataDirectory(),
      backend.loadWorkspaceFiles(),
    ]);
    if (disposed) return;

    cachedInfo = info;
    notifyListeners();

    if (snapshot.environmentsJson || snapshot.settingsJson) {
      suppressAutoSave = true;
      try {
        applyWorkspaceStorageFiles(snapshot);
        const currentPayload = serializeWorkspaceStorageFiles();
        lastSavedPayloadKey = `${currentPayload.environmentsJson}\n---\n${currentPayload.settingsJson}`;
      } finally {
        suppressAutoSave = false;
      }
    } else if (info.configured) {
      // Ensure environments.json & workspace-settings.json exist on disk immediately.
      void flushWorkspaceFiles();
    }

    if (!info.configured && !info.portable) {
      window.setTimeout(() => {
        if (!disposed) {
          openDataFolderDialog({ firstRun: true });
        }
      }, 350);
    }
  };

  void startup();

  return {
    dispose() {
      disposed = true;
      if (saveTimer !== undefined) window.clearTimeout(saveTimer);
      unsubscribeStore();
      window.removeEventListener(
        "validex:manage-data-folder",
        handleManageEvent,
      );
    },
  };
}

export function openDataFolderDialog(options?: {
  firstRun?: boolean;
  trigger?: HTMLElement;
}): DialogHandle {
  if (activeDialog) {
    activeDialog.close("reopen");
    activeDialog = undefined;
  }

  let firstRun = Boolean(options?.firstRun);
  let busy = false;
  let errorText = "";
  let info: DataDirectoryInfo = cachedInfo ?? {
    path: "",
    configured: false,
    portable: false,
    files: [
      "collection-library.json",
      "environments.json",
      "workspace-settings.json",
    ],
  };

  const renderBody = (): TrustedHTMLFragment => {
    const fileDescriptions: Array<{ name: string; desc: string }> = [
      {
        name: "collection-library.json",
        desc: t("storage.file.collections"),
      },
      {
        name: "environments.json",
        desc: t("storage.file.environments"),
      },
      {
        name: "workspace-settings.json",
        desc: t("storage.file.settings"),
      },
    ];

    return html`
      <div class="storage-modal-shell" data-data-folder-dialog>
        <div class="env-modal-header">
          <div class="env-modal-title-group">
            ${icon("folder-open", 16)}
            <h2>
              ${t(firstRun ? "storage.firstRunTitle" : "storage.modalTitle")}
            </h2>
          </div>
          <button
            type="button"
            class="icon-button"
            data-dialog-close="close"
            aria-label="${t("storage.close")}"
          >
            ${icon("close", 16)}
          </button>
        </div>

        <div class="storage-modal-body">
          ${firstRun
            ? html`<p class="storage-modal-lead">
                ${t("storage.firstRunSubtitle")}
              </p>`
            : ""}
          ${info.portable
            ? html`
                <div class="update-status-banner tone-info">
                  ${icon("info", 15)}
                  <span>${t("storage.portableNote")}</span>
                </div>
              `
            : ""}
          ${errorText
            ? html`
                <div class="update-status-banner tone-error" role="alert">
                  ${icon("warning", 15)}
                  <span>${errorText}</span>
                </div>
              `
            : ""}

          <div class="storage-path-card">
            <div class="storage-path-header">
              <span>${t("storage.activeFolderLabel")}</span>
              <div class="storage-path-actions">
                <button
                  type="button"
                  class="button secondary button-xs"
                  data-storage-action="copy"
                  ${!info.path ? "disabled" : ""}
                >
                  ${icon("copy", 12)} ${t("storage.copyPath")}
                </button>
                <button
                  type="button"
                  class="button secondary button-xs"
                  data-storage-action="open"
                  ${!info.path ? "disabled" : ""}
                >
                  ${icon("folder-open", 12)} ${t("storage.openFolder")}
                </button>
              </div>
            </div>
            <code class="storage-path-code" data-storage-path
              >${info.path || "—"}</code
            >
          </div>

          <div class="storage-files-section">
            <span class="storage-files-heading"
              >${t("storage.filesHeading")}</span
            >
            <ul class="storage-files-list">
              ${fileDescriptions.map(
                (entry) => html`
                  <li class="storage-file-row">
                    <code>${entry.name}</code>
                    <span>${entry.desc}</span>
                  </li>
                `,
              )}
            </ul>
          </div>
        </div>

        <div class="env-modal-footer">
          <div class="env-modal-export-group">
            ${!info.portable
              ? html`
                  <button
                    type="button"
                    class="button primary button-sm"
                    data-storage-action="pick"
                    ${busy ? "disabled" : ""}
                  >
                    ${icon(busy ? "spinner" : "folder-open", 13, busy ? "spin" : "")}
                    ${t("storage.chooseFolder")}
                  </button>
                `
              : ""}
            ${firstRun && !info.portable
              ? html`
                  <button
                    type="button"
                    class="button secondary button-sm"
                    data-storage-action="use-default"
                    ${busy ? "disabled" : ""}
                  >
                    ${icon("check", 13)} ${t("storage.useDefault")}
                  </button>
                `
              : ""}
          </div>
          <button
            type="button"
            class="button secondary button-sm"
            data-dialog-close="close"
          >
            ${t("storage.close")}
          </button>
        </div>
      </div>
    `;
  };

  const dialog = presentDialog(renderBody(), {
    className: "storage-dialog",
    trigger: options?.trigger,
  });
  activeDialog = dialog;
  void dialog.closed.then(() => {
    if (activeDialog === dialog) activeDialog = undefined;
  });

  const rerender = () => {
    if (!dialog.element.isConnected) return;
    setHTML(dialog.element, renderBody());
  };

  const applySelection = async (mode: "pick" | "use-default") => {
    if (busy) return;
    busy = true;
    errorText = "";
    rerender();

    try {
      const serialized = serializeWorkspaceStorageFiles();
      const result = await backend.chooseDataDirectory({
        mode,
        environmentsJson: serialized.environmentsJson,
        settingsJson: serialized.settingsJson,
      });
      if (result.canceled) {
        return;
      }
      if (result.error) {
        errorText = result.error;
        return;
      }

      info = {
        ...info,
        path: result.path,
        configured: result.configured,
      };
      cachedInfo = info;
      firstRun = false;
      notifyListeners();

      if (result.loadedExisting) {
        suppressAutoSave = true;
        try {
          applyWorkspaceStorageFiles({
            environmentsJson: result.environmentsJson,
            settingsJson: result.settingsJson,
          });
          await collectionLibraryStore.persist.rehydrate();
          const refreshed = serializeWorkspaceStorageFiles();
          lastSavedPayloadKey = `${refreshed.environmentsJson}\n---\n${refreshed.settingsJson}`;
        } finally {
          suppressAutoSave = false;
        }
        notify(
          t("storage.switchedLoaded", { path: result.path }),
          FEEDBACK_TONE.SUCCESS,
        );
      } else {
        lastSavedPayloadKey = `${serialized.environmentsJson}\n---\n${serialized.settingsJson}`;
        notify(
          t(
            mode === "use-default"
              ? "storage.defaultConfirmed"
              : "storage.switchedSaved",
            { path: result.path },
          ),
          FEEDBACK_TONE.SUCCESS,
        );
      }

      if (mode === "use-default") {
        dialog.close("confirmed");
      }
    } finally {
      busy = false;
      rerender();
    }
  };

  dialog.element.addEventListener("click", (event) => {
    const target = event.target as HTMLElement | null;
    if (!target) return;
    const actionBtn = target.closest<HTMLElement>("[data-storage-action]");
    if (!actionBtn) return;
    const action = actionBtn.dataset.storageAction;
    if (action === "pick") {
      void applySelection("pick");
    } else if (action === "use-default") {
      void applySelection("use-default");
    } else if (action === "open") {
      void backend.openDataDirectory();
    } else if (action === "copy" && info.path) {
      void copyText(info.path).then(() => {
        notify(t("storage.copiedPath"), FEEDBACK_TONE.INFO);
      });
    }
  });

  if (!info.path && backend.hasNativeDataDirectory()) {
    void refreshDataDirectory().then((fresh) => {
      if (fresh) {
        info = fresh;
        rerender();
      }
    });
  }

  return dialog;
}
