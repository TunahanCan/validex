import {
  Lifecycle,
  eventElement,
  html,
  requiredElement,
  setHTML,
  type Disposable,
} from "../../core/dom.js";
import { applicationCommands } from "../../app/commands.js";
import { icon } from "../../core/icons.js";
import { closeActiveMenu } from "../../core/overlays.js";
import { subscribeLocale, t } from "../../i18n/locale.js";
import type {
  BootstrapData,
  WorkspaceView,
} from "../../lib/types.js";
import {
  collectionLibraryStore,
} from "../../stores/collectionLibrary.js";
import {
  getCollectionLibraryPersistenceSnapshot,
  subscribeCollectionLibraryPersistence,
} from "../../stores/collectionLibraryStorage.js";
import { workspaceStore } from "../../stores/workspace.js";
import { mountRequestWorkspace } from "../requests/workspace.js";
import {
  isToolWorkspaceView,
  toolWorkspaceDefinition,
  toolWorkspaceDefinitions,
  workspaceDefinition,
  type ToolWorkspaceView,
} from "../workspaces.js";
import { mountActivityBar } from "./activityBar.js";
import { mountCommandPalette } from "./commandPalette.js";
import { mountContextPanel } from "./contextPanel.js";
import { mountFeedback } from "./feedback.js";
import {
  clamp,
  fitPanelWidths,
  horizontalCenterMinWidth,
  panelCompactThresholdWidth,
  panelKeyboardStep,
  panelMaxWidth,
  panelMinWidth,
  panelResizerWidth,
  verticalCenterMinWidth,
} from "./layout.js";
import { mountSidebar } from "./sidebar.js";
import { openKeyboardShortcutsDialog } from "./shortcutsDialog.js";
import { mountStatusBar } from "./statusBar.js";
import { initWorkspaceFileSync } from "./dataFolderDialog.js";
import { mountTopBar } from "./topBar.js";
import type {
  WorkspaceLayoutCommands,
  WorkspacePanelSide,
} from "./workspaceLayoutCommands.js";

const compactPanelFocusableSelector = [
  "a[href]",
  "button:not([disabled])",
  "input:not([disabled])",
  "select:not([disabled])",
  "textarea:not([disabled])",
  "summary",
  '[contenteditable="true"]',
  '[tabindex]:not([tabindex="-1"])',
].join(",");

function savedLinks() {
  return collectionLibraryStore.getState().requests.map(
    ({
      id,
      collectionId,
      literalValues,
      insecureSkipVerify,
      name,
      method,
      url,
      headers,
      body,
    }) => ({
      id,
      collectionId,
      literalValues,
      insecureSkipVerify,
      name,
      method,
      url,
      headers,
      body,
    }),
  );
}

export function mountAppShell(
  root: HTMLElement,
  bootstrap: BootstrapData,
): Disposable {
  const lifecycle = new Lifecycle();
  const toolControllers = new Map<ToolWorkspaceView, Disposable>();
  const mountingTools = new Map<ToolWorkspaceView, Promise<void>>();
  let disposed = false;
  let compactPanel: WorkspacePanelSide | null = null;
  let compactPanelTrigger: HTMLElement | undefined;
  let workspaceWidth = window.innerWidth;
  let previousView: WorkspaceView | undefined;
  let previousCompactLayout: boolean | undefined;
  let stopActiveResize: (() => void) | undefined;

  setHTML(
    root,
    html`
      <div class="app-shell">
        <div data-topbar></div>
        <div class="application-body">
          <div data-activity></div>
          ${toolWorkspaceDefinitions.map((definition) => {
            const view = definition.id;
            return html`
              <main
                id="workspace-view-${view}"
                class="tool-workspace"
                data-tool-view="${view}"
                aria-label="${t(workspaceDefinition(view).labelKey)}"
                hidden
                aria-hidden="true"
              >
                <div
                  class="tool-workspace-loading"
                  role="status"
                  aria-live="polite"
                >
                  ${icon("spinner", 22, "spin")}
                  <span>${t("shell.workspacePreparing")}</span>
                </div>
              </main>
            `;
          })}
          <main
            id="workspace-view-requests"
            class="workspace-layout"
            data-request-layout
            aria-label="${t(workspaceDefinition("requests").labelKey)}"
          >
            <button
              type="button"
              class="mobile-panel-scrim"
              data-action="close-compact"
              aria-label="${t("shell.closeSidePanel")}"
              hidden
            ></button>
            <div
              id="request-panel"
              class="panel-slot request-panel-slot"
              data-left-panel
            >
              <button
                type="button"
                class="icon-button mobile-panel-close"
                data-action="close-compact"
                aria-label="${t("shell.closeRequestPanel")}"
                hidden
              >
                ${icon("close", 15)}
              </button>
              <div data-sidebar></div>
            </div>
            <div
              class="panel-resizer panel-resizer-left"
              data-resizer="left"
              role="separator"
              tabindex="0"
              aria-orientation="vertical"
              aria-label="${t("shell.resizeRequestPanel")}"
              aria-controls="request-panel"
            ><span></span></div>
            <div class="center-workspace" data-request-workspace></div>
            <div
              class="panel-resizer panel-resizer-right"
              data-resizer="right"
              role="separator"
              tabindex="0"
              aria-orientation="vertical"
              aria-label="${t("shell.resizeContextPanel")}"
              aria-controls="context-panel"
            ><span></span></div>
            <div
              id="context-panel"
              class="panel-slot context-panel-slot"
              data-right-panel
            >
              <button
                type="button"
                class="icon-button mobile-panel-close"
                data-action="close-compact"
                aria-label="${t("shell.closeContextPanel")}"
                hidden
              >
                ${icon("close", 15)}
              </button>
              <div data-context></div>
            </div>
            <button
              type="button"
              class="panel-restore panel-restore-left request-panel-restore"
              data-action="restore-left"
              aria-label="${t("shell.showRequestPanel")}"
              aria-controls="request-panel"
              title="${t("shell.showRequestPanel")}"
              hidden
            >
              <span class="request-panel-restore-symbol">
                ${icon("folder-open", 16)}
              </span>
              <span
                class="request-panel-restore-label"
                data-left-restore-label
              >${t("sidebar.requests")}</span>
              ${icon("chevron-right", 13, "request-panel-restore-chevron")}
            </button>
            <button
              type="button"
              class="icon-button panel-restore panel-restore-right"
              data-action="restore-right"
              aria-label="${t("shell.showContextPanel")}"
              aria-controls="context-panel"
              title="${t("shell.showContextPanel")}"
              hidden
            >
              ${icon("panel-right", 15)}
            </button>
          </main>
        </div>
        <div data-status></div>
        <div class="feedback-region" data-feedback></div>
        <div data-palette></div>
      </div>
    `,
  );

  const requestLayout = requiredElement<HTMLElement>(
    root,
    "[data-request-layout]",
  );
  const leftPanel = requiredElement<HTMLElement>(root, "[data-left-panel]");
  const rightPanel = requiredElement<HTMLElement>(root, "[data-right-panel]");
  const leftResizer = requiredElement<HTMLElement>(
    root,
    '[data-resizer="left"]',
  );
  const rightResizer = requiredElement<HTMLElement>(
    root,
    '[data-resizer="right"]',
  );
  const leftRestore = requiredElement<HTMLButtonElement>(
    root,
    '[data-action="restore-left"]',
  );
  const rightRestore = requiredElement<HTMLButtonElement>(
    root,
    '[data-action="restore-right"]',
  );
  const leftRestoreLabel = requiredElement<HTMLElement>(
    leftRestore,
    "[data-left-restore-label]",
  );
  const scrim = requiredElement<HTMLButtonElement>(
    root,
    ".mobile-panel-scrim",
  );
  const topBarHost = requiredElement<HTMLElement>(root, "[data-topbar]");
  const activityHost = requiredElement<HTMLElement>(root, "[data-activity]");
  const feedbackHost = requiredElement<HTMLElement>(root, "[data-feedback]");
  const requestWorkspaceHost = requiredElement<HTMLElement>(
    root,
    "[data-request-workspace]",
  );
  const statusHost = requiredElement<HTMLElement>(root, "[data-status]");
  const compactCloseButtons = [
    ...root.querySelectorAll<HTMLButtonElement>(".mobile-panel-close"),
  ];

  const panelElement = (side: WorkspacePanelSide) =>
    side === "left" ? leftPanel : rightPanel;
  const panelRestore = (side: WorkspacePanelSide) =>
    side === "left" ? leftRestore : rightRestore;
  const panelCloseButton = (side: WorkspacePanelSide) =>
    compactCloseButtons[side === "left" ? 0 : 1];

  const isVisibleFocusTarget = (
    element: HTMLElement | undefined,
  ): element is HTMLElement =>
    Boolean(
      element?.isConnected &&
        !element.hidden &&
        !element.closest("[inert]") &&
        element.getAttribute("aria-hidden") !== "true" &&
        element.getClientRects().length > 0,
    );

  const focusWhenReady = (
    ...candidates: Array<HTMLElement | undefined>
  ): void => {
    window.requestAnimationFrame(() => {
      if (disposed) return;
      candidates.find(isVisibleFocusTarget)?.focus({ preventScroll: true });
    });
  };

  const compactPanelFocusables = (
    side: WorkspacePanelSide,
  ): HTMLElement[] =>
    [
      ...panelElement(side).querySelectorAll<HTMLElement>(
        compactPanelFocusableSelector,
      ),
    ].filter(
      (element) => element.tabIndex >= 0 && isVisibleFocusTarget(element),
    );

  const layoutState = () => {
    const state = workspaceStore.getState();
    const requestedCenterMinWidth =
      state.responsePlacement === "horizontal"
        ? horizontalCenterMinWidth
        : verticalCenterMinWidth;
    const requestedPanelCount =
      Number(state.leftVisible) + Number(state.rightVisible);
    const requestedMinimum =
      requestedCenterMinWidth +
      requestedPanelCount *
        (panelCompactThresholdWidth + panelResizerWidth);
    const compact =
      workspaceWidth <= 720 || workspaceWidth < requestedMinimum;
    const leftVisible = compact
      ? compactPanel === "left"
      : state.leftVisible;
    const rightVisible = compact
      ? compactPanel === "right"
      : state.rightVisible;
    const centerMinimum = compact ? 0 : requestedCenterMinWidth;
    const fitted = fitPanelWidths(
      workspaceWidth,
      centerMinimum,
      leftVisible,
      rightVisible,
      state.leftWidth,
      state.rightWidth,
    );
    return {
      state,
      compact,
      leftVisible,
      rightVisible,
      centerMinimum,
      fitted,
    };
  };

  const panelBounds = (side: "left" | "right") => {
    const layout = layoutState();
    const other =
      side === "left" ? layout.fitted.right : layout.fitted.left;
    const count =
      Number(layout.leftVisible) + Number(layout.rightVisible);
    const available = Math.max(
      0,
      workspaceWidth -
        layout.centerMinimum -
        count * panelResizerWidth -
        other,
    );
    const maximum = Math.min(panelMaxWidth, Math.floor(available));
    return { min: Math.min(panelMinWidth, maximum), max: maximum };
  };

  const setPanelWidth = (side: "left" | "right", width: number) => {
    const layout = layoutState();
    const state = workspaceStore.getState();
    if (side === "left") {
      workspaceStore.setState({
        leftWidth: width,
        ...(state.rightVisible ? { rightWidth: layout.fitted.right } : {}),
      });
    } else {
      workspaceStore.setState({
        rightWidth: width,
        ...(state.leftVisible ? { leftWidth: layout.fitted.left } : {}),
      });
    }
  };

  const updateLayout = () => {
    const layout = layoutState();
    const activeElement =
      document.activeElement instanceof HTMLElement
        ? document.activeElement
        : undefined;
    const focusedPanelOnCompactTransition =
      previousCompactLayout === false && layout.compact && activeElement
        ? leftPanel.contains(activeElement)
          ? "left"
          : rightPanel.contains(activeElement)
            ? "right"
            : undefined
        : undefined;
    if (!layout.compact && compactPanel) {
      const previousSide = compactPanel;
      const previousTrigger = compactPanelTrigger;
      compactPanel = null;
      compactPanelTrigger = undefined;
      const remainsVisible =
        previousSide === "left" ? layout.leftVisible : layout.rightVisible;
      if (!remainsVisible) {
        focusWhenReady(previousTrigger, panelRestore(previousSide));
      }
    }
    const modalSide = layout.compact ? compactPanel : null;
    const modalOpen = modalSide !== null;
    requestLayout.classList.toggle("compact-layout", layout.compact);
    requestLayout.classList.toggle(
      "request-panel-collapsed",
      !layout.leftVisible,
    );
    requestLayout.classList.toggle(
      "context-panel-collapsed",
      !layout.rightVisible,
    );
    requestLayout.style.gridTemplateColumns = [
      layout.leftVisible
        ? `${layout.fitted.left}px ${panelResizerWidth}px`
        : "0px 0px",
      `minmax(${layout.centerMinimum}px, 1fr)`,
      layout.rightVisible
        ? `${panelResizerWidth}px ${layout.fitted.right}px`
        : "0px 0px",
    ].join(" ");
    leftPanel.classList.toggle("panel-hidden", !layout.leftVisible);
    rightPanel.classList.toggle("panel-hidden", !layout.rightVisible);
    leftPanel.toggleAttribute("inert", !layout.leftVisible);
    rightPanel.toggleAttribute("inert", !layout.rightVisible);
    leftPanel.setAttribute("aria-hidden", String(!layout.leftVisible));
    rightPanel.setAttribute("aria-hidden", String(!layout.rightVisible));
    for (const [side, panel] of [
      ["left", leftPanel],
      ["right", rightPanel],
    ] as const) {
      if (modalSide === side) {
        panel.setAttribute("role", "dialog");
        panel.setAttribute("aria-modal", "true");
        panel.tabIndex = -1;
        panel.setAttribute(
          "aria-label",
          t(side === "left" ? "sidebar.navigation" : "context.panel"),
        );
      } else {
        panel.removeAttribute("role");
        panel.removeAttribute("aria-modal");
        panel.removeAttribute("aria-label");
        panel.removeAttribute("tabindex");
      }
    }
    const leftResizable = layout.leftVisible && !layout.compact;
    const rightResizable = layout.rightVisible && !layout.compact;
    leftResizer.classList.toggle("panel-hidden", !leftResizable);
    rightResizer.classList.toggle("panel-hidden", !rightResizable);
    leftResizer.toggleAttribute("inert", !leftResizable);
    rightResizer.toggleAttribute("inert", !rightResizable);
    leftResizer.tabIndex = leftResizable ? 0 : -1;
    rightResizer.tabIndex = rightResizable ? 0 : -1;
    leftResizer.setAttribute("aria-hidden", String(!leftResizable));
    rightResizer.setAttribute("aria-hidden", String(!rightResizable));
    leftRestore.hidden = layout.leftVisible;
    rightRestore.hidden = layout.rightVisible;
    leftRestore.setAttribute("aria-expanded", String(layout.leftVisible));
    rightRestore.setAttribute("aria-expanded", String(layout.rightVisible));
    leftRestore.toggleAttribute("inert", modalOpen);
    rightRestore.toggleAttribute("inert", modalOpen);
    for (const background of [
      topBarHost,
      activityHost,
      feedbackHost,
      requestWorkspaceHost,
      statusHost,
    ]) {
      background.toggleAttribute("inert", modalOpen);
    }
    scrim.hidden = !modalOpen;
    if (compactCloseButtons[0]) {
      compactCloseButtons[0].hidden =
        modalSide !== "left";
    }
    if (compactCloseButtons[1]) {
      compactCloseButtons[1].hidden =
        modalSide !== "right";
    }
    const leftBounds = panelBounds("left");
    const rightBounds = panelBounds("right");
    for (const [resizer, bounds, value] of [
      [leftResizer, leftBounds, layout.fitted.left],
      [rightResizer, rightBounds, layout.fitted.right],
    ] as const) {
      resizer.setAttribute("aria-valuemin", String(bounds.min));
      resizer.setAttribute("aria-valuemax", String(bounds.max));
      resizer.setAttribute("aria-valuenow", String(value));
    }
    previousCompactLayout = layout.compact;
    if (focusedPanelOnCompactTransition && !compactPanel) {
      focusWhenReady(panelRestore(focusedPanelOnCompactTransition));
    }
  };

  const openCompactPanel = (
    side: WorkspacePanelSide,
    trigger?: HTMLElement,
  ): void => {
    compactPanel = side;
    compactPanelTrigger = trigger ?? panelRestore(side);
    updateLayout();
    focusWhenReady(
      panelCloseButton(side),
      ...compactPanelFocusables(side),
    );
  };

  const closeCompactPanel = (trigger?: HTMLElement): void => {
    const side = compactPanel;
    if (!side) return;
    const focusTarget = trigger ?? compactPanelTrigger;
    compactPanel = null;
    compactPanelTrigger = undefined;
    updateLayout();
    focusWhenReady(focusTarget, panelRestore(side));
  };

  const toggleWorkspacePanel = (
    side: WorkspacePanelSide,
    trigger?: HTMLElement,
  ): void => {
    const layout = layoutState();
    if (layout.compact) {
      if (compactPanel === side) {
        closeCompactPanel(trigger);
      } else {
        openCompactPanel(side, trigger);
      }
      return;
    }
    const state = workspaceStore.getState();
    if (side === "left") state.toggleLeft();
    else state.toggleRight();
    updateLayout();
    focusWhenReady(
      trigger,
      side === "left" ? leftResizer : rightResizer,
    );
  };

  const resetWorkspaceLayout = (trigger?: HTMLElement): void => {
    const drawerSide = compactPanel;
    const drawerTrigger = compactPanelTrigger;
    compactPanel = null;
    compactPanelTrigger = undefined;
    workspaceStore.getState().resetLayout();
    updateLayout();
    focusWhenReady(
      trigger,
      drawerTrigger,
      drawerSide ? panelRestore(drawerSide) : undefined,
    );
  };

  const layoutCommands: WorkspaceLayoutCommands = {
    togglePanel: toggleWorkspacePanel,
    resetLayout: resetWorkspaceLayout,
  };

  lifecycle.child(mountTopBar(topBarHost, bootstrap, layoutCommands));
  lifecycle.child(mountFeedback(feedbackHost));
  lifecycle.child(mountActivityBar(activityHost));
  lifecycle.child(
    mountSidebar(requiredElement(root, "[data-sidebar]"), bootstrap),
  );
  lifecycle.child(
    mountContextPanel(requiredElement(root, "[data-context]"), bootstrap),
  );
  lifecycle.child(mountRequestWorkspace(requestWorkspaceHost, bootstrap));
  lifecycle.child(mountStatusBar(statusHost, bootstrap));
  lifecycle.child(
    mountCommandPalette(
      requiredElement(root, "[data-palette]"),
      bootstrap,
      layoutCommands,
    ),
  );

  const focusViewHeading = (view: WorkspaceView) => {
    window.requestAnimationFrame(() => {
      if (disposed || workspaceStore.getState().activeView !== view) return;
      const visible = root.querySelector<HTMLElement>(
        view === "requests"
          ? ".workspace-layout:not([hidden]) h1"
          : `.tool-workspace[data-tool-view="${view}"]:not([hidden]) h1`,
      );
      if (!visible) return;
      visible.tabIndex = -1;
      visible.focus({ preventScroll: true });
    });
  };

  const renderToolLoading = (host: HTMLElement) => {
    setHTML(
      host,
      html`
        <div
          class="tool-workspace-loading"
          role="status"
          aria-live="polite"
        >
          ${icon("spinner", 22, "spin")}
          <span>${t("shell.workspacePreparing")}</span>
        </div>
      `,
    );
  };

  const ensureTool = (view: ToolWorkspaceView): Promise<void> => {
    if (toolControllers.has(view)) return Promise.resolve();
    const pending = mountingTools.get(view);
    if (pending) return pending;
    const operation = (async () => {
      const host = requiredElement<HTMLElement>(
        root,
        `[data-tool-view="${view}"]`,
      );
      try {
        const mount = await toolWorkspaceDefinition(view).load();
        if (disposed) return;
        host.replaceChildren();
        toolControllers.set(view, mount(host, bootstrap));
      } catch {
        if (disposed) return;
        setHTML(
          host,
          html`
            <section class="tool-page tool-workspace-error" role="alert">
              <h1 data-tool-load-error-title>
                ${t("shell.toolLoadFailed.title")}
              </h1>
              <p data-tool-load-error-message>
                ${t("shell.toolLoadFailed.message")}
              </p>
              <button
                type="button"
                class="button secondary"
                data-retry-tool="${view}"
                data-tool-load-error-retry
              >
                ${t("shell.toolLoadFailed.retry")}
              </button>
            </section>
          `,
        );
      }
    })().finally(() => mountingTools.delete(view));
    mountingTools.set(view, operation);
    return operation;
  };

  const updateView = () => {
    const view = workspaceStore.getState().activeView;
    const changed = view !== previousView;
    requestLayout.hidden = view !== "requests";
    requestLayout.setAttribute("aria-hidden", String(view !== "requests"));
    for (const host of root.querySelectorAll<HTMLElement>("[data-tool-view]")) {
      const active = host.dataset.toolView === view;
      host.hidden = !active;
      host.setAttribute("aria-hidden", String(!active));
    }
    if (isToolWorkspaceView(view) && changed) {
      void ensureTool(view).then(() => focusViewHeading(view));
    }
    if (changed) {
      previousView = view;
      if (view === "requests") focusViewHeading(view);
    }
  };

  const startResize = (side: "left" | "right", event: PointerEvent) => {
    event.preventDefault();
    stopActiveResize?.();
    const layout = layoutState();
    const startX = event.clientX;
    const start =
      side === "left" ? layout.fitted.left : layout.fitted.right;
    const bounds = panelBounds(side);
    document.body.classList.add("resizing");
    const move = (moveEvent: PointerEvent) => {
      const delta =
        side === "left"
          ? moveEvent.clientX - startX
          : startX - moveEvent.clientX;
      setPanelWidth(side, clamp(start + delta, bounds.min, bounds.max));
    };
    const stop = () => {
      document.body.classList.remove("resizing");
      window.removeEventListener("pointermove", move);
      window.removeEventListener("pointerup", stop);
      window.removeEventListener("pointercancel", stop);
      window.removeEventListener("blur", stop);
      if (stopActiveResize === stop) stopActiveResize = undefined;
    };
    stopActiveResize = stop;
    window.addEventListener("pointermove", move);
    window.addEventListener("pointerup", stop);
    window.addEventListener("pointercancel", stop);
    window.addEventListener("blur", stop);
  };
  lifecycle.add(() => stopActiveResize?.());

  lifecycle.listen(root, "click", (event) => {
    const retry = eventElement<HTMLElement>(event, "[data-retry-tool]");
    const view = retry?.dataset.retryTool;
    if (!isToolWorkspaceView(view)) return;
    const host = requiredElement<HTMLElement>(
      root,
      `[data-tool-view="${view}"]`,
    );
    renderToolLoading(host);
    void ensureTool(view).then(() => focusViewHeading(view));
  });

  lifecycle.listen(requestLayout, "pointerdown", (event) => {
    const resizer = eventElement<HTMLElement>(event, "[data-resizer]");
    if (resizer?.dataset.resizer) {
      startResize(resizer.dataset.resizer as "left" | "right", event);
    }
  });
  lifecycle.listen(requestLayout, "keydown", (event) => {
    const resizer = eventElement<HTMLElement>(event, "[data-resizer]");
    const side = resizer?.dataset.resizer as "left" | "right" | undefined;
    if (!side) return;
    const bounds = panelBounds(side);
    const layout = layoutState();
    const current =
      side === "left" ? layout.fitted.left : layout.fitted.right;
    const direction = side === "left" ? 1 : -1;
    let next: number | undefined;
    if (event.key === "Home") next = bounds.min;
    if (event.key === "End") next = bounds.max;
    if (event.key === "ArrowLeft") {
      next = current - panelKeyboardStep * direction;
    }
    if (event.key === "ArrowRight") {
      next = current + panelKeyboardStep * direction;
    }
    if (next === undefined) return;
    event.preventDefault();
    setPanelWidth(side, clamp(next, bounds.min, bounds.max));
  });
  lifecycle.listen(requestLayout, "click", (event) => {
    const actionTarget = eventElement<HTMLElement>(event, "[data-action]");
    const action = actionTarget?.dataset.action;
    if (action === "close-compact") {
      closeCompactPanel();
    } else if (action === "restore-left") {
      toggleWorkspacePanel("left", actionTarget);
    } else if (action === "restore-right") {
      toggleWorkspacePanel("right", actionTarget);
    }
  });

  lifecycle.listen(window, "keydown", (event) => {
    if (event.defaultPrevented) return;
    const drawerSide = layoutState().compact ? compactPanel : null;
    if (drawerSide) {
      if (document.querySelector("dialog[open]")) return;
      if (event.key === "Escape") {
        event.preventDefault();
        closeCompactPanel();
        return;
      }
      if (event.key === "Tab") {
        const focusables = compactPanelFocusables(drawerSide);
        const active =
          document.activeElement instanceof HTMLElement
            ? document.activeElement
            : undefined;
        const activeIndex = active ? focusables.indexOf(active) : -1;
        const atStart = activeIndex <= 0;
        const atEnd = activeIndex === focusables.length - 1;
        if (focusables.length === 0) {
          event.preventDefault();
          panelElement(drawerSide).focus({ preventScroll: true });
        } else if (activeIndex === -1) {
          event.preventDefault();
          focusables[event.shiftKey ? focusables.length - 1 : 0]?.focus({
            preventScroll: true,
          });
        } else if (event.shiftKey && atStart) {
          event.preventDefault();
          focusables[focusables.length - 1]?.focus({ preventScroll: true });
        } else if (!event.shiftKey && atEnd) {
          event.preventDefault();
          focusables[0]?.focus({ preventScroll: true });
        }
      }
      return;
    }
    const command = event.metaKey || event.ctrlKey;
    const state = workspaceStore.getState();
    const overlayWasOpen = Boolean(
      document.querySelector('dialog[open], [role="dialog"], [role="menu"]'),
    );
    if (
      command &&
      overlayWasOpen
    ) {
      return;
    }
    if (command && event.key.toLowerCase() === "k") {
      event.preventDefault();
      state.setCommandPaletteOpen(true);
    } else if (command && !event.shiftKey && !event.altKey && event.key === "/") {
      event.preventDefault();
      openKeyboardShortcutsDialog(
        document.activeElement instanceof HTMLElement
          ? document.activeElement
          : undefined,
      );
    } else if (command && !event.shiftKey && !event.altKey && event.key.toLowerCase() === "b") {
      if (state.activeView === "requests") {
        event.preventDefault();
        layoutCommands.togglePanel("left");
      }
    } else if (command && !event.shiftKey && !event.altKey && event.key.toLowerCase() === "l") {
      if (state.activeView !== "requests") state.setActiveView("requests");
      const urlInput = document.querySelector<HTMLInputElement>(
        ".request-url-input",
      );
      if (urlInput) {
        event.preventDefault();
        urlInput.focus();
        urlInput.select();
      }
    } else if (command && !event.shiftKey && !event.altKey && event.key.toLowerCase() === "w") {
      if (state.activeView === "requests" && state.activeTabID) {
        event.preventDefault();
        window.dispatchEvent(new CustomEvent("validex:close-active-tab"));
      }
    } else if (
      command &&
      !event.shiftKey &&
      !event.altKey &&
      /^[1-5]$/.test(event.key)
    ) {
      const views: readonly WorkspaceView[] = [
        "requests",
        "mock",
        "json",
        "diagnostics",
        "performance",
      ];
      const targetView = views[Number(event.key) - 1];
      if (targetView) {
        event.preventDefault();
        state.setActiveView(targetView);
      }
    } else if (
      command &&
      (event.key.toLowerCase() === "n" ||
        (!event.shiftKey && event.key.toLowerCase() === "t"))
    ) {
      event.preventDefault();
      applicationCommands.openRequestDraft({
        name: t("chrome.untitledRequest"),
      });
    } else if (command && event.shiftKey && event.key.toLowerCase() === "t") {
      event.preventDefault();
      state.reopenClosedTab();
    } else if (event.key === "Escape") {
      closeActiveMenu();
      const tab = state.tabs.find(
        (candidate) => candidate.id === state.activeTabID,
      );
      if (
        tab?.running &&
        !overlayWasOpen
      ) {
        event.preventDefault();
        applicationCommands.cancelActiveRequest(tab.id);
      }
    }
  });

  const measure = () => {
    workspaceWidth = requestLayout.clientWidth || window.innerWidth;
    updateLayout();
  };
  lifecycle.listen(window, "resize", measure);
  const observer =
    typeof ResizeObserver === "undefined"
      ? undefined
      : new ResizeObserver(measure);
  observer?.observe(requestLayout);
  if (observer) lifecycle.add(() => observer.disconnect());

  const reconcile = () => {
    if (!getCollectionLibraryPersistenceSnapshot().hydrated) return;
    workspaceStore.getState().reconcileSavedRequestLinks(savedLinks());
  };
  lifecycle.add(
    workspaceStore.subscribe((state, previous) => {
      if (state.activeView !== previous.activeView) updateView();
      if (
        state.activeView !== previous.activeView ||
        state.leftVisible !== previous.leftVisible ||
        state.rightVisible !== previous.rightVisible ||
        state.leftWidth !== previous.leftWidth ||
        state.rightWidth !== previous.rightWidth ||
        state.responsePlacement !== previous.responsePlacement
      ) {
        updateLayout();
      }
    }),
  );
  lifecycle.add(collectionLibraryStore.subscribe(reconcile));
  lifecycle.add(
    subscribeCollectionLibraryPersistence(() => {
      reconcile();
      updateLayout();
    }),
  );
  lifecycle.add(
    subscribeLocale(() => {
      const labels = [
        [scrim, "shell.closeSidePanel"],
        [leftResizer, "shell.resizeRequestPanel"],
        [rightResizer, "shell.resizeContextPanel"],
        [leftRestore, "shell.showRequestPanel"],
        [rightRestore, "shell.showContextPanel"],
      ] as const;
      for (const [element, key] of labels) {
        element.setAttribute("aria-label", t(key));
      }
      leftRestore.title = t("shell.showRequestPanel");
      rightRestore.title = t("shell.showContextPanel");
      leftRestoreLabel.textContent = t("sidebar.requests");
      compactCloseButtons[0]?.setAttribute(
        "aria-label",
        t("shell.closeRequestPanel"),
      );
      compactCloseButtons[1]?.setAttribute(
        "aria-label",
        t("shell.closeContextPanel"),
      );
      if (compactPanel && layoutState().compact) {
        panelElement(compactPanel).setAttribute(
          "aria-label",
          t(
            compactPanel === "left"
              ? "sidebar.navigation"
              : "context.panel",
          ),
        );
      }
      for (const loading of root.querySelectorAll<HTMLElement>(
        ".tool-workspace-loading span",
      )) {
        loading.textContent = t("shell.workspacePreparing");
      }
      for (const title of root.querySelectorAll<HTMLElement>(
        "[data-tool-load-error-title]",
      )) {
        title.textContent = t("shell.toolLoadFailed.title");
      }
      for (const message of root.querySelectorAll<HTMLElement>(
        "[data-tool-load-error-message]",
      )) {
        message.textContent = t("shell.toolLoadFailed.message");
      }
      for (const retry of root.querySelectorAll<HTMLElement>(
        "[data-tool-load-error-retry]",
      )) {
        retry.textContent = t("shell.toolLoadFailed.retry");
      }
      requestLayout.setAttribute(
        "aria-label",
        t(workspaceDefinition("requests").labelKey),
      );
      for (const host of root.querySelectorAll<HTMLElement>(
        "[data-tool-view]",
      )) {
        const view = host.dataset.toolView;
        if (isToolWorkspaceView(view)) {
          host.setAttribute(
            "aria-label",
            t(workspaceDefinition(view).labelKey),
          );
        }
      }
    }),
  );
  reconcile();
  measure();
  updateView();
  lifecycle.add(initWorkspaceFileSync());

  return {
    dispose() {
      disposed = true;
      observer?.disconnect();
      for (const controller of toolControllers.values()) controller.dispose();
      lifecycle.dispose();
      root.replaceChildren();
    },
  };
}
