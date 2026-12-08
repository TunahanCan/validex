import { html } from "../../core/dom.js";
import { icon } from "../../core/icons.js";
import { presentDialog, type DialogHandle } from "../../core/overlays.js";
import { t } from "../../i18n/locale.js";
import { formatShortcut } from "../../lib/platform.js";

let activeShortcutsDialog: DialogHandle | undefined;

export function openKeyboardShortcutsDialog(trigger?: HTMLElement): void {
  if (activeShortcutsDialog) return;

  const navigationShortcuts = [
    { label: t("shortcuts.commandPalette"), keys: formatShortcut("Mod+K") },
    { label: t("shortcuts.switchWorkspaces"), keys: `${formatShortcut("Mod+1")} – 5` },
    { label: t("shortcuts.toggleSidebar"), keys: formatShortcut("Mod+B") },
    { label: t("shortcuts.focusURL"), keys: formatShortcut("Mod+L") },
    { label: t("shortcuts.showShortcuts"), keys: formatShortcut("Mod+/") },
  ];

  const requestShortcuts = [
    { label: t("shortcuts.newRequest"), keys: formatShortcut("Mod+T") },
    { label: t("shortcuts.sendRequest"), keys: formatShortcut("Mod+Enter") },
    { label: t("shortcuts.saveRequest"), keys: formatShortcut("Mod+S") },
    { label: t("shortcuts.duplicateTab"), keys: formatShortcut("Mod+D") },
    { label: t("shortcuts.closeTab"), keys: formatShortcut("Mod+W") },
    { label: t("shortcuts.reopenTab"), keys: formatShortcut("Mod+Shift+T") },
    { label: t("shortcuts.cancelRequest"), keys: "Esc" },
  ];

  const dialog = presentDialog(
    html`
      <div class="shortcuts-dialog-shell">
        <header class="dialog-header">
          <div class="shortcuts-dialog-title">
            <h2>${t("shortcuts.title")}</h2>
            <p>${t("shortcuts.subtitle")}</p>
          </div>
          <button
            type="button"
            class="icon-button"
            data-dialog-close
            aria-label="${t("common.dismiss")}"
            title="${t("common.dismiss")}"
          >
            ${icon("close", 15)}
          </button>
        </header>
        <div class="shortcuts-grid">
          <section class="shortcuts-group">
            <h3>${t("shortcuts.group.navigation")}</h3>
            <ul>
              ${navigationShortcuts.map(
                (item) => html`
                  <li class="shortcut-row">
                    <span>${item.label}</span>
                    <kbd>${item.keys}</kbd>
                  </li>
                `,
              )}
            </ul>
          </section>
          <section class="shortcuts-group">
            <h3>${t("shortcuts.group.requests")}</h3>
            <ul>
              ${requestShortcuts.map(
                (item) => html`
                  <li class="shortcut-row">
                    <span>${item.label}</span>
                    <kbd>${item.keys}</kbd>
                  </li>
                `,
              )}
            </ul>
          </section>
        </div>
      </div>
    `,
    {
      className: "shortcuts-dialog",
      trigger,
      initialFocus: "[data-dialog-close]",
    },
  );

  activeShortcutsDialog = dialog;
  dialog.element
    .querySelector<HTMLButtonElement>("[data-dialog-close]")
    ?.addEventListener("click", () => dialog.close("dismiss"));
  void dialog.closed.then(() => {
    if (activeShortcutsDialog === dialog) activeShortcutsDialog = undefined;
  });
}
