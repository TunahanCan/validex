import { applicationCommands } from "../../app/commands.js";
import {
  Lifecycle,
  announce,
  eventElement,
  formValue,
  html,
  requiredElement,
  setHTML,
  type Disposable,
} from "../../core/dom.js";
import {
  FEEDBACK_TONE,
  notify,
} from "../../core/feedback.js";
import { icon, type IconName } from "../../core/icons.js";
import {
  confirmDialog,
  openMenu,
  presentDialog,
} from "../../core/overlays.js";
import {
  messages,
  supportedLocales,
} from "../../i18n/messages.js";
import { subscribeLocale, t } from "../../i18n/locale.js";
import { backend } from "../../lib/backend.js";
import { resolveWorkspaceVariables } from "../../lib/environments.js";
import { formatShortcut } from "../../lib/platform.js";
import {
  hasLocalizedUserError,
  localizeUserError,
} from "../../lib/userErrors.js";
import { methodAllowsBody } from "../../lib/http.js";
import { requestURLMatchesOpenAPIPath } from "../../lib/openapi.js";
import {
  missingVariables,
  normalizeRequestURL,
  REQUEST_URL_VALIDATION_CODE,
  requestURLValidationCode,
  resolveVariableReferences,
  type RequestURLValidationCode,
} from "../../lib/schemas.js";
import { isSecretKey } from "../../lib/secrets.js";
import {
  addURLQueryRow,
  parseURLQuery,
  removeURLQueryRow,
  updateURLQueryRow,
} from "../../lib/urlQuery.js";
import type {
  BootstrapData,
  HTTPMethod,
  KeyValue,
  RequestTab,
  WorkspaceView,
} from "../../lib/types.js";
import {
  CurlImportError,
  looksLikeCurlBash,
  parseCurlBash,
  type CurlImportErrorCode,
  type CurlImportWarning,
  type ImportedCurlRequest,
} from "../../features/requests/model/curlImport.js";
import { requestNameFromURL } from "../../features/requests/model/requestName.js";
import {
  AUTOMATIC_JSON_HEADER_ID_PREFIX,
  REQUEST_BODY_LIVE_MAX_CHARACTERS,
  analyzeRequestBody,
  deduplicateEnabledHeaders,
  effectiveContentTypeHeader,
  isAutomaticJSONContentTypeHeader,
  isContentTypeHeader,
  synchronizeAutomaticJSONContentType,
} from "../../features/requests/model/requestBody.js";
import {
  SAVED_REQUEST_NAME_LENGTH_LIMITS,
  duplicatedLibraryName,
  folderPathKey,
  parseFolderPathInput,
} from "../../features/collections/model.js";
import {
  collectionLibraryStore,
  listCollectionFolders,
} from "../../stores/collectionLibrary.js";
import {
  getCollectionLibraryPersistenceSnapshot,
  subscribeCollectionLibraryPersistence,
  waitForCollectionLibraryPersistence,
} from "../../stores/collectionLibraryStorage.js";
import {
  workspaceStore,
} from "../../stores/workspace.js";
import {
  cloneRequestDraft,
  isValidRequestVariableName,
  requestDraftMatchesTab,
  requestDraftPatchForFields,
  type RequestDraft,
  type RequestDraftField,
} from "./draft.js";
import {
  clampResponseSize,
  horizontalTabIndexFromKey,
  responseSizeFromKey,
  responseSizeFromPointer,
  type ResponseSplitPlacement,
} from "./interaction.js";
import {
  combineTimeoutMs,
  effectiveTabTimeoutMs,
  requestBodyHighlightMarkup,
  requestBodyLineNumbers,
  requestRenderScope,
  requestTabItemsMarkup,
  requestTabsMarkup,
  saveDefaultTimeoutMs,
  welcomeMarkup,
  workbenchMarkup,
  type TimeoutUnit,
} from "./presentation.js";
import { workspaceDefinitions } from "../workspaces.js";
import { copyText } from "../clipboard.js";

const untitledNames = new Set(
  supportedLocales.map((locale) => messages[locale]["requests.untitled"]),
);

const REQUEST_FEEDBACK_DURATION_MS = {
  ACTION_REQUIRED: 7_000,
} as const;

function curlImportErrorMessage(error: unknown): string {
  if (!(error instanceof CurlImportError)) {
    return t("requests.curlImport.error.unknown");
  }
  const keys: Record<CurlImportErrorCode, Parameters<typeof t>[0]> = {
    empty: "requests.curlImport.error.empty",
    too_large: "requests.curlImport.error.tooLarge",
    too_many_tokens: "requests.curlImport.error.tooComplex",
    unterminated_quote: "requests.curlImport.error.quote",
    unsafe_shell: "requests.curlImport.error.unsafeShell",
    not_curl: "requests.curlImport.error.notCurl",
    missing_option_value: "requests.curlImport.error.missingValue",
    unsupported_option: "requests.curlImport.error.unsupportedOption",
    unsupported_binary: "requests.curlImport.error.binary",
    unsupported_file: "requests.curlImport.error.file",
    invalid_header: "requests.curlImport.error.header",
    too_many_headers: "requests.curlImport.error.tooManyHeaders",
    missing_url: "requests.curlImport.error.url",
    multiple_urls: "requests.curlImport.error.multipleURLs",
    unsupported_method: "requests.curlImport.error.method",
    body_too_large: "requests.curlImport.error.bodyTooLarge",
    invalid_form: "requests.curlImport.error.form",
  };
  return t(keys[error.code], {
    detail:
      error.code === "unsupported_option" ||
      error.code === "missing_option_value" ||
      error.code === "unsupported_method"
        ? error.detail
        : "",
  });
}

function curlWarningLabel(warning: CurlImportWarning): string {
  const keys: Record<CurlImportWarning, Parameters<typeof t>[0]> = {
    accept_encoding: "requests.curlImport.warning.acceptEncoding",
    compressed: "requests.curlImport.warning.compressed",
    globoff: "requests.curlImport.warning.globoff",
    http_version: "requests.curlImport.warning.httpVersion",
    path_as_is: "requests.curlImport.warning.pathAsIs",
    redirect_policy: "requests.curlImport.warning.redirect",
  };
  return t(keys[warning]);
}

function localizedRequestURLValidationMessage(
  value: string,
): string | undefined {
  const code = requestURLValidationCode(value);
  if (!code) return;
  const keys: Record<
    RequestURLValidationCode,
    Parameters<typeof t>[0]
  > = {
    [REQUEST_URL_VALIDATION_CODE.REQUIRED]:
      "requests.validation.urlRequired",
    [REQUEST_URL_VALIDATION_CODE.WHITESPACE]:
      "requests.validation.urlWhitespace",
    [REQUEST_URL_VALIDATION_CODE.SCHEME]:
      "requests.validation.urlScheme",
    [REQUEST_URL_VALIDATION_CODE.HTTP_ONLY]:
      "requests.validation.httpOnly",
    [REQUEST_URL_VALIDATION_CODE.USER_INFO]:
      "requests.validation.userInfo",
    [REQUEST_URL_VALIDATION_CODE.FRAGMENT]:
      "requests.validation.fragment",
    [REQUEST_URL_VALIDATION_CODE.INVALID]:
      "requests.validation.invalidURL",
  };
  return t(keys[code]);
}

function variablesFor(
  bootstrap: BootstrapData,
): {
  environmentID: string;
  environmentName: string;
  values: Record<string, string>;
  overridden: ReadonlySet<string>;
} {
  const resolved = resolveWorkspaceVariables(
    bootstrap,
    workspaceStore.getState(),
  );
  return {
    environmentID: resolved.environmentID,
    environmentName:
      resolved.environmentName || t("requests.workbench.workspace"),
    values: resolved.values,
    overridden: resolved.overridden,
  };
}

function requestVariableResolution(
  tab: RequestTab,
  draft: RequestDraft,
  bootstrap: BootstrapData,
): {
  values: Record<string, string>;
  unresolved: string[];
  resolvedURL: string;
  resolve: (value: string) => string;
} {
  if (tab.literalValues) {
    return {
      values: {},
      unresolved: [],
      resolvedURL: draft.url,
      resolve: (value) => value,
    };
  }
  const values = variablesFor(bootstrap).values;
  return {
    values,
    unresolved: missingVariables(
      [
        draft.url,
        methodAllowsBody(draft.method) ? draft.body : "",
        ...draft.headers
          .filter((header) => header.enabled)
          .map((header) => header.value),
      ].join("\n"),
      values,
    ),
    resolvedURL: resolveVariableReferences(draft.url, values),
    resolve: (value) => resolveVariableReferences(value, values),
  };
}

function readHeaders(root: HTMLElement, current: readonly KeyValue[]): KeyValue[] {
  return [
    ...root.querySelectorAll<HTMLElement>("[data-header-row]"),
  ].map((row) => {
    const index = Number(row.dataset.headerRow);
    const previous = current[index];
    const value = (field: string) =>
      row.querySelector<HTMLInputElement>(`[data-header-field="${field}"]`)
        ?.value ?? "";
    const key = value("key");
    const headerValue = value("value");
    const description = value("description");
    const manuallyEdited = Boolean(
      previous &&
        (previous.key !== key ||
          previous.value !== headerValue ||
          (previous.description ?? "") !== description),
    );
    return {
      id: previous?.id ?? crypto.randomUUID(),
      enabled:
        row.querySelector<HTMLInputElement>('[data-header-field="enabled"]')
          ?.checked ?? true,
      key,
      value: headerValue,
      description,
      source: manuallyEdited ? "Manual" : (previous?.source ?? "Manual"),
    };
  });
}

export function mountRequestWorkspace(
  root: HTMLElement,
  bootstrap: BootstrapData,
): Disposable {
  const lifecycle = new Lifecycle();
  const drafts = new Map<string, RequestDraft>();
  const pendingDraftFields = new Map<string, Set<RequestDraftField>>();
  const requestDialogs = new Set<ReturnType<typeof presentDialog>>();
  const urlValidationTouched = new Set<string>();
  const cancelingRequests = new Set<string>();
  const requestOperationTokens = new Map<string, symbol>();
  const compactResponseMedia =
    typeof window.matchMedia === "function"
      ? window.matchMedia("(max-width: 900px)")
      : undefined;
  let disposed = false;
  let rendering = false;
  let suppressStoreRender = 0;
  let editorRenderPending = false;
  let draftFlushTimer: number | undefined;
  let queuedRenderTimer: number | undefined;
  let submitGuard = false;
  let submitGuardTimer: number | undefined;
  let workspacePointerActivationPending = false;
  let deferredFocusoutRender = false;
  let pointerReleaseTimer: number | undefined;
  let draggedTabID: string | undefined;
  let renderedActiveTabID = "";
  let responseResize:
    | {
        placement: ResponseSplitPlacement;
        startCoordinate: number;
        startSize: number;
        containerExtent: number;
      }
    | undefined;
  let importedNotice = "";
  let importedNoticeTone: "info" | "danger" = "info";
  let importingOpenAPI = false;
  const bodyEditorResizeObserver =
    typeof ResizeObserver === "function"
      ? new ResizeObserver((entries) => {
          for (const entry of entries) {
            if (entry.target instanceof HTMLTextAreaElement) {
              syncRequestBodyEditorScroll(entry.target);
            }
          }
        })
      : undefined;
  let newVariableDraft = {
    environmentID: variablesFor(bootstrap).environmentID,
    key: "",
    value: "",
  };

  lifecycle.add(() => {
    for (const dialog of requestDialogs) dialog.dispose();
    requestDialogs.clear();
  });
  lifecycle.add(() => bodyEditorResizeObserver?.disconnect());

  const activeTab = (): RequestTab | undefined => {
    const state = workspaceStore.getState();
    return state.tabs.find((tab) => tab.id === state.activeTabID);
  };

  const requestTabForElement = (
    target: EventTarget | null,
  ): RequestTab | undefined => {
    const form =
      target instanceof Element
        ? target.closest<HTMLFormElement>("[data-request-form]")
        : undefined;
    const tabID = form?.dataset.requestFormTab;
    if (!tabID) return activeTab();
    return workspaceStore
      .getState()
      .tabs.find((tab) => tab.id === tabID);
  };

  const canMutateCollectionLibrary = (): boolean => {
    const persistence = getCollectionLibraryPersistenceSnapshot();
    if (
      persistence.hydrated &&
      persistence.error?.code !== "collection_library_conflict"
    ) {
      return true;
    }
    notify({
      message: t("requests.workbench.saveWriteFailed"),
      tone: FEEDBACK_TONE.ERROR,
      durationMs: REQUEST_FEEDBACK_DURATION_MS.ACTION_REQUIRED,
    });
    return false;
  };

  const beginRequestOperation = (requestID: string): symbol => {
    const token = Symbol(requestID);
    requestOperationTokens.set(requestID, token);
    return token;
  };

  const invalidateRequestOperation = (requestID: string): void => {
    requestOperationTokens.set(requestID, Symbol(requestID));
  };

  const retireRequestRuntime = (requestID: string): void => {
    // Tokens are unique for the lifetime of this workspace. Deleting a closed
    // tab's token invalidates its pending work, while a deterministic tab ID
    // can safely be opened again with a different token.
    requestOperationTokens.delete(requestID);
    drafts.delete(requestID);
    pendingDraftFields.delete(requestID);
    urlValidationTouched.delete(requestID);
    cancelingRequests.delete(requestID);
  };

  const captureVisibleVariableValues = (): boolean => {
    const variables = variablesFor(bootstrap);
    const updates = [
      ...root.querySelectorAll<HTMLInputElement>("[data-variable-value]"),
    ].flatMap((input) => {
      const key = input.closest<HTMLElement>("[data-variable-row]")?.dataset
        .variableRow;
      return key && variables.values[key] !== input.value
        ? [{ key, value: input.value }]
        : [];
    });
    if (updates.length === 0) return false;
    suppressStoreRender += 1;
    try {
      for (const { key, value } of updates) {
        workspaceStore
          .getState()
          .setEnvironmentVariable(variables.environmentID, key, value);
      }
    } finally {
      suppressStoreRender -= 1;
    }
    return true;
  };

  const effectiveResponsePlacement = (): ResponseSplitPlacement =>
    workspaceStore.getState().responsePlacement === "horizontal" &&
    !compactResponseMedia?.matches
      ? "horizontal"
      : "vertical";

  const focusSelectorFor = (element: HTMLElement): string | undefined => {
    if (element.id) return `#${CSS.escape(element.id)}`;
    const contextualSelector = (
      rowAttribute: string,
      fieldAttribute: string,
    ): string | undefined => {
      const row = element.closest<HTMLElement>(`[${rowAttribute}]`);
      const rowValue = row?.getAttribute(rowAttribute);
      const fieldValue = element.getAttribute(fieldAttribute);
      return rowValue !== null &&
        rowValue !== undefined &&
        fieldValue !== null
        ? `[${rowAttribute}="${CSS.escape(rowValue)}"] [${fieldAttribute}="${CSS.escape(fieldValue)}"]`
        : undefined;
    };
    for (const [rowAttribute, fieldAttribute] of [
      ["data-header-row", "data-header-field"],
      ["data-query-row", "data-query-field"],
    ] as const) {
      const selector = contextualSelector(rowAttribute, fieldAttribute);
      if (selector) return selector;
    }
    const urlVariableStart = element.dataset.urlVariableStart;
    if (urlVariableStart !== undefined) {
      return `[data-url-variable-start="${CSS.escape(urlVariableStart)}"]`;
    }
    const variableRow = element.closest<HTMLElement>("[data-variable-row]");
    const variableKey = variableRow?.dataset.variableRow;
    if (variableKey) {
      if (element.hasAttribute("data-variable-value")) {
        return `[data-variable-row="${CSS.escape(variableKey)}"] [data-variable-value]`;
      }
      const action = element.dataset.action;
      if (action) {
        return `[data-variable-row="${CSS.escape(variableKey)}"] [data-action="${CSS.escape(action)}"]`;
      }
    }
    if (element.hasAttribute("data-new-variable-key")) {
      return "[data-new-variable-key]";
    }
    if (element.hasAttribute("data-new-variable-value")) {
      return "[data-new-variable-value]";
    }
    if (
      element instanceof HTMLButtonElement &&
      element.matches('.send-button[type="submit"]')
    ) {
      return '[data-request-form] .send-button[type="submit"]';
    }
    const name = element.getAttribute("name");
    if (name) return `[name="${CSS.escape(name)}"]`;
    for (const attribute of [
      "data-request-section",
      "data-response-tab",
      "data-response-view",
      "data-action",
    ]) {
      const value = element.getAttribute(attribute);
      if (value !== null) {
        return `[${attribute}="${CSS.escape(value)}"]`;
      }
    }
    return undefined;
  };

  const captureFocusedControl = ():
    | {
        selector: string;
        selection?: {
          start: number | null;
          end: number | null;
          direction?: "forward" | "backward" | "none" | null;
        };
      }
    | undefined => {
    const active =
      document.activeElement instanceof HTMLElement &&
      root.contains(document.activeElement)
        ? document.activeElement
        : undefined;
    if (!active) return undefined;
    const selector = focusSelectorFor(active);
    if (!selector) return undefined;
    const selection =
      active instanceof HTMLInputElement ||
      active instanceof HTMLTextAreaElement
        ? {
            start: active.selectionStart,
            end: active.selectionEnd,
            direction: active.selectionDirection,
          }
        : undefined;
    return { selector, selection };
  };

  const draftFor = (tab: RequestTab): RequestDraft => {
    const existing = drafts.get(tab.id);
    const hasPendingFields = (pendingDraftFields.get(tab.id)?.size ?? 0) > 0;
    if (
      !existing ||
      (!hasPendingFields && !requestDraftMatchesTab(existing, tab))
    ) {
      const next = cloneRequestDraft(tab);
      drafts.set(tab.id, next);
      return next;
    }
    return existing;
  };

  const reconcileAutomaticJSONHeader = (
    tab: RequestTab,
    draft: RequestDraft,
    resolvedBody: string,
  ): boolean => {
    const next = synchronizeAutomaticJSONContentType(draft.headers, {
      method: draft.method,
      body: resolvedBody,
      id: `${AUTOMATIC_JSON_HEADER_ID_PREFIX}${crypto.randomUUID()}`,
      description: t("requests.editor.body.generatedHeaderDescription"),
      maxJSONCharacters: REQUEST_BODY_LIVE_MAX_CHARACTERS,
    });
    if (JSON.stringify(next) === JSON.stringify(draft.headers)) return false;
    draft.headers = next;
    markDraftFields(tab.id, ["headers"]);
    return true;
  };

  const syncRequestBodyEditorScroll = (editor: HTMLTextAreaElement): void => {
    const surface = editor.closest<HTMLElement>("[data-request-body-editor]");
    const highlight = surface?.querySelector<HTMLElement>(
      "[data-request-body-highlight]",
    );
    const lines = surface?.querySelector<HTMLElement>(
      "[data-request-body-lines]",
    );
    if (highlight) {
      highlight.style.width = `${editor.clientWidth}px`;
      highlight.style.height = `${editor.clientHeight}px`;
      highlight.scrollTop = editor.scrollTop;
      highlight.scrollLeft = editor.scrollLeft;
    }
    if (lines) lines.scrollTop = editor.scrollTop;
  };

  const refreshRequestBodyEditor = (
    editor: HTMLTextAreaElement,
    draft: RequestDraft,
  ): void => {
    const surface = editor.closest<HTMLElement>("[data-request-body-editor]");
    if (!surface) return;
    const analysis = analyzeRequestBody(draft.body);
    surface.dataset.requestBodyKind = analysis.kind;
    surface.dataset.requestBodyValidity = analysis.validity;
    surface.dataset.requestBodyPreview = analysis.previewLimited
      ? "limited"
      : "syntax";
    editor.setAttribute(
      "aria-invalid",
      analysis.validity === "invalid" ? "true" : "false",
    );

    const kindLabel =
      analysis.kind === "json"
        ? t("requests.editor.body.kindJSON")
        : t("requests.editor.body.kindRaw");
    const validityLabel =
      analysis.validity === "valid"
        ? t("requests.editor.body.validJSON")
        : analysis.validity === "invalid"
          ? t("requests.editor.body.invalidJSONShort")
          : analysis.validity === "skipped"
            ? t("requests.editor.body.previewPaused")
            : analysis.validity === "empty"
              ? t("requests.editor.body.empty")
              : t("requests.editor.body.raw");
    const validityIcon: IconName =
      analysis.validity === "valid"
        ? "check"
        : analysis.validity === "invalid"
          ? "warning"
          : "info";
    const kind = surface.querySelector<HTMLElement>(
      "[data-request-body-kind-label]",
    );
    if (kind) {
      setHTML(kind, html`<span aria-hidden="true">{ }</span> ${kindLabel}`);
    }
    const validity = surface.querySelector<HTMLElement>(
      "[data-request-body-validation]",
    );
    if (validity) {
      validity.classList.remove(
        "valid",
        "invalid",
        "empty",
        "neutral",
        "skipped",
      );
      validity.classList.add(analysis.validity);
      setHTML(
        validity,
        html`${icon(validityIcon, 13)}<span data-request-body-validity-label
          >${validityLabel}</span
        >`,
      );
    }

    const contentType = effectiveContentTypeHeader(draft.headers);
    const automaticContentType = contentType
      ? isAutomaticJSONContentTypeHeader(contentType)
      : analysis.validity === "valid";
    const contentTypeState =
      contentType?.enabled === false
        ? "suppressed"
        : automaticContentType
          ? "automatic"
          : contentType
            ? "explicit"
            : "none";
    const contentTypeLabel =
      contentTypeState === "suppressed"
        ? t("requests.editor.body.contentTypeDisabled")
        : contentTypeState === "automatic"
          ? t("requests.editor.body.contentTypeAutomatic")
          : contentType
            ? t("requests.editor.body.contentTypeExplicit", {
                value: contentType.value || "—",
              })
            : t("requests.editor.body.contentTypeNone");
    surface.dataset.requestBodyContentType = contentTypeState;
    const contentTypeStatus = surface.querySelector<HTMLElement>(
      "[data-request-body-content-type-label]",
    );
    if (contentTypeStatus) {
      contentTypeStatus.classList.remove(
        "automatic",
        "explicit",
        "suppressed",
        "none",
      );
      contentTypeStatus.classList.add(contentTypeState);
      contentTypeStatus.textContent = contentTypeLabel;
      contentTypeStatus.title = contentTypeLabel;
    }

    const highlight = surface.querySelector<HTMLElement>(
      "[data-request-body-highlight]",
    );
    if (highlight) {
      setHTML(
        highlight,
        html`${requestBodyHighlightMarkup(draft.body, analysis)}${analysis.previewLimited ? "" : "\n"}`,
      );
    }
    const lines = surface.querySelector<HTMLElement>(
      "[data-request-body-lines]",
    );
    if (lines) {
      lines.textContent = analysis.previewLimited
        ? ""
        : requestBodyLineNumbers(analysis.lineCount);
    }
    const statusValidity = surface.querySelector<HTMLElement>(
      "[data-request-body-status-validity]",
    );
    if (statusValidity) statusValidity.textContent = validityLabel;
    const statusContentType = surface.querySelector<HTMLElement>(
      "[data-request-body-status-content-type]",
    );
    if (statusContentType) statusContentType.textContent = contentTypeLabel;
    const statusLines = surface.querySelector<HTMLElement>(
      "[data-request-body-status-lines]",
    );
    if (statusLines && !analysis.previewLimited) {
      statusLines.textContent = t("requests.editor.body.lineCount", {
        count: analysis.lineCount,
      });
    }
    const statusBytes = surface.querySelector<HTMLElement>(
      "[data-request-body-status-bytes]",
    );
    if (statusBytes && !analysis.previewLimited) {
      statusBytes.textContent = t("requests.editor.body.byteCount", {
        count: analysis.byteCount,
      });
    }
    syncRequestBodyEditorScroll(editor);
  };

  const scheduleDraftFlush = () => {
    if (draftFlushTimer !== undefined) {
      window.clearTimeout(draftFlushTimer);
    }
    draftFlushTimer = window.setTimeout(() => {
      draftFlushTimer = undefined;
      flushPendingDrafts();
    }, 120);
  };

  const markDraftFields = (
    tabID: string,
    fields: readonly RequestDraftField[],
  ) => {
    if (fields.length === 0) return;
    if (fields.includes("method") || fields.includes("url")) {
      // Invalidate before the buffered store flush. A validator promise can
      // settle in the same task as an input event, well before the 120 ms
      // draft timer commits the operation change.
      invalidateRequestOperation(tabID);
    }
    const pending = pendingDraftFields.get(tabID) ?? new Set<RequestDraftField>();
    for (const field of fields) pending.add(field);
    pendingDraftFields.set(tabID, pending);
    scheduleDraftFlush();
  };

  const commitDraftFields = (
    tabID: string,
    draft: RequestDraft,
    fields: ReadonlySet<RequestDraftField>,
  ): boolean => {
    const tab = workspaceStore
      .getState()
      .tabs.find((candidate) => candidate.id === tabID);
    if (!tab) return false;

    const draftPatch = requestDraftPatchForFields(draft, tab, fields);
    if (!draftPatch) return false;
    const patch: Partial<RequestTab> = { ...draftPatch };
    if (draftPatch.method !== undefined) {
      patch.openApi = undefined;
    }

    patch.dirty = true;
    patch.error = false;
    patch.userError = undefined;
    suppressStoreRender += 1;
    try {
      workspaceStore.getState().updateTab(tabID, patch);
    } finally {
      suppressStoreRender -= 1;
    }
    editorRenderPending = true;
    return true;
  };

  function flushPendingDrafts(): boolean {
    if (draftFlushTimer !== undefined) {
      window.clearTimeout(draftFlushTimer);
      draftFlushTimer = undefined;
    }
    const pendingEntries = [...pendingDraftFields.entries()];
    pendingDraftFields.clear();
    let changed = false;
    for (const [tabID, fields] of pendingEntries) {
      const draft = drafts.get(tabID);
      if (draft) changed = commitDraftFields(tabID, draft, fields) || changed;
    }
    return changed;
  }

  const readLiveRequestTimeoutMs = (tab: RequestTab): number => {
    const form = root.querySelector<HTMLFormElement>("[data-request-form]");
    if (form && requestTabForElement(form)?.id === tab.id) {
      const valueInput = form.querySelector<HTMLInputElement>(
        "[data-request-timeout-value]",
      );
      const unitSelect = form.querySelector<HTMLSelectElement>(
        "[data-request-timeout-unit]",
      );
      if (valueInput && unitSelect) {
        const parsed = Number(valueInput.value);
        const unit = (unitSelect.value as TimeoutUnit) || "m";
        if (Number.isFinite(parsed) && parsed > 0) {
          return combineTimeoutMs(parsed, unit);
        }
      }
    }
    return effectiveTabTimeoutMs(tab);
  };

  const captureDraft = (): RequestDraft | undefined => {
    const form = root.querySelector<HTMLFormElement>("[data-request-form]");
    const tab = requestTabForElement(form);
    if (!tab || !form || tab.running) return;
    const draft = draftFor(tab);
    captureVisibleVariableValues();
    const changedFields: RequestDraftField[] = [];
    const method = form.querySelector<HTMLSelectElement>('[name="method"]');
    const url = form.querySelector<HTMLInputElement>('[name="url"]');
    const body = form.querySelector<HTMLTextAreaElement>('[name="body"]');
    const verifyCertificates = form.querySelector<HTMLInputElement>(
      '[name="verifyCertificates"]',
    );
    if (method && draft.method !== method.value) {
      draft.method = method.value as HTTPMethod;
      changedFields.push("method");
    }
    if (url && draft.url !== url.value) {
      draft.url = url.value;
      changedFields.push("url");
    }
    if (body && draft.body !== body.value) {
      draft.body = body.value;
      changedFields.push("body");
    }
    if (
      verifyCertificates &&
      Boolean(draft.insecureSkipVerify) === verifyCertificates.checked
    ) {
      draft.insecureSkipVerify = !verifyCertificates.checked;
      changedFields.push("insecureSkipVerify");
    }
    if (form.querySelector("[data-header-row]")) {
      const headers = readHeaders(root, draft.headers);
      if (JSON.stringify(headers) !== JSON.stringify(draft.headers)) {
        draft.headers = headers;
        changedFields.push("headers");
      }
    }
    markDraftFields(tab.id, changedFields);
    return draft;
  };

  const render = () => {
    if (disposed || rendering) return;
    if (queuedRenderTimer !== undefined) {
      window.clearTimeout(queuedRenderTimer);
      queuedRenderTimer = undefined;
    }
    rendering = true;
    const focusedControl = captureFocusedControl();
    const previousTabScrollLeft =
      root.querySelector<HTMLElement>(".request-tabs")?.scrollLeft ?? 0;
    try {
      flushPendingDrafts();
      const state = workspaceStore.getState();
      const tab = state.tabs.find((candidate) => candidate.id === state.activeTabID);
      const draft = tab ? draftFor(tab) : undefined;
      const variables = variablesFor(bootstrap);
      const collectionPersistence =
        getCollectionLibraryPersistenceSnapshot();
      const collectionSaveDisabled =
        !collectionPersistence.hydrated ||
        collectionPersistence.error?.code ===
          "collection_library_conflict";
      if (variables.environmentID !== newVariableDraft.environmentID) {
        newVariableDraft = {
          environmentID: variables.environmentID,
          key: "",
          value: "",
        };
      }
      const variableResolution =
        tab && draft
          ? requestVariableResolution(tab, draft, bootstrap)
          : undefined;
      const validationError =
        variableResolution && variableResolution.unresolved.length === 0
          ? localizedRequestURLValidationMessage(
              normalizeRequestURL(variableResolution.resolvedURL),
            )
          : undefined;
      const welcomeTools = workspaceDefinitions
        .filter((definition) => definition.id !== "requests")
        .map((definition) => ({
          view: definition.id,
          label: t(definition.labelKey),
          description: t(definition.descriptionKey),
          icon: definition.icon,
        }));
      setHTML(
        root,
        html`
          ${importedNotice
            ? html`
                <div
                  class="tool-notice ${importedNoticeTone}"
                  role="${importedNoticeTone === "danger" ? "alert" : "status"}"
                >
                  ${icon(
                    importedNoticeTone === "danger" ? "error" : "info",
                    15,
                  )}
                  <p>${importedNotice}</p>
                  <button
                    type="button"
                    class="icon-button"
                    data-action="dismiss-import-notice"
                    aria-label="${t("requests.welcome.dismissNotice")}"
                    title="${t("requests.welcome.dismissNotice")}"
                  >
                    ${icon("close", 13)}
                  </button>
                </div>
              `
            : ""}
          ${state.tabs.length > 0
            ? requestTabsMarkup(state.tabs, state.activeTabID)
            : ""}
          ${tab && draft && variableResolution
            ? workbenchMarkup({
                tab,
                draft,
                variables,
                responsePlacement: effectiveResponsePlacement(),
                responseSize: state.responseSize,
                canceling: cancelingRequests.has(tab.id),
                collectionSaveDisabled,
                unresolvedVariables: variableResolution.unresolved,
                validationError,
                showURLValidation: urlValidationTouched.has(tab.id),
              })
            : welcomeMarkup(
                importingOpenAPI,
                welcomeTools,
                bootstrap.onboardingSteps,
              )}
        `,
      );
      const renderedTabList = root.querySelector<HTMLElement>(
        ".request-tabs",
      );
      if (renderedTabList) {
        renderedTabList.scrollLeft = previousTabScrollLeft;
        if (state.activeTabID !== renderedActiveTabID) {
          renderedActiveTabID = state.activeTabID;
          renderedTabList
            .querySelector<HTMLElement>(".request-tab.active")
            ?.scrollIntoView({ block: "nearest", inline: "nearest" });
        }
      } else {
        renderedActiveTabID = "";
      }
      const newVariableKey =
        root.querySelector<HTMLInputElement>("[data-new-variable-key]");
      const newVariableValue =
        root.querySelector<HTMLInputElement>("[data-new-variable-value]");
      if (newVariableKey) newVariableKey.value = newVariableDraft.key;
      if (newVariableValue) {
        newVariableValue.value = newVariableDraft.value;
        const secret = isSecretKey(newVariableDraft.key.trim());
        newVariableValue.type = secret ? "password" : "text";
        newVariableValue.classList.toggle("secret-value", secret);
        if (secret) {
          newVariableValue.setAttribute(
            "aria-describedby",
            "request-variables-secret-hint",
          );
        } else {
          newVariableValue.removeAttribute("aria-describedby");
        }
      }
      if (focusedControl) {
        const replacement = root.querySelector<HTMLElement>(
          focusedControl.selector,
        );
        if (replacement && !replacement.matches(":disabled")) {
          replacement.focus({ preventScroll: true });
          if (
            focusedControl.selection &&
            (replacement instanceof HTMLInputElement ||
              replacement instanceof HTMLTextAreaElement) &&
            focusedControl.selection.start !== null &&
            focusedControl.selection.end !== null
          ) {
            replacement.setSelectionRange(
              focusedControl.selection.start,
              focusedControl.selection.end,
              focusedControl.selection.direction ?? undefined,
            );
          }
        }
      }
      const renderedBodyEditor = root.querySelector<HTMLTextAreaElement>(
        "[data-request-body-input]",
      );
      bodyEditorResizeObserver?.disconnect();
      if (renderedBodyEditor) {
        syncRequestBodyEditorScroll(renderedBodyEditor);
        bodyEditorResizeObserver?.observe(renderedBodyEditor);
      }
      editorRenderPending = false;
    } finally {
      rendering = false;
    }
  };

  const renderTabsOnly = (): boolean => {
    const tabList = root.querySelector<HTMLElement>(".request-tabs");
    if (!tabList) return false;
    const active =
      document.activeElement instanceof HTMLElement &&
      tabList.contains(document.activeElement)
        ? document.activeElement
        : undefined;
    const focusSelector = active ? focusSelectorFor(active) : undefined;
    const state = workspaceStore.getState();
    setHTML(tabList, requestTabItemsMarkup(state.tabs, state.activeTabID));
    if (state.activeTabID !== renderedActiveTabID) {
      renderedActiveTabID = state.activeTabID;
      tabList
        .querySelector<HTMLElement>(".request-tab.active")
        ?.scrollIntoView({ block: "nearest", inline: "nearest" });
    }
    if (focusSelector) {
      tabList.querySelector<HTMLElement>(focusSelector)?.focus({
        preventScroll: true,
      });
    }
    return true;
  };

  const queueRender = () => {
    if (queuedRenderTimer !== undefined) return;
    queuedRenderTimer = window.setTimeout(() => {
      queuedRenderTimer = undefined;
      render();
    }, 0);
  };

  const updateDraftInStore = (
    tab: RequestTab,
    fields: readonly RequestDraftField[],
    rerender: boolean,
  ) => {
    markDraftFields(tab.id, fields);
    if (rerender) {
      render();
    } else {
      flushPendingDrafts();
    }
  };

  const syncURLInputFromDraft = (nextURL: string) => {
    const urlInput = root.querySelector<HTMLInputElement>(
      '[data-request-form] [name="url"]',
    );
    if (urlInput && urlInput.value !== nextURL) {
      urlInput.value = nextURL;
    }
    const mirror = root.querySelector<HTMLElement>(
      "[data-url-variable-mirror]",
    );
    if (mirror && !nextURL.includes("{{")) {
      mirror.remove();
    }
  };

  const syncSendButton = (tab: RequestTab, draft: RequestDraft) => {
    const resolution = requestVariableResolution(tab, draft, bootstrap);
    const unresolved = resolution.unresolved;
    const validationError =
      unresolved.length === 0
        ? localizedRequestURLValidationMessage(
            normalizeRequestURL(resolution.resolvedURL),
          )
        : undefined;
    const sendButton = root.querySelector<HTMLButtonElement>(
      '[data-request-form] .send-button[type="submit"]',
    );
    if (!sendButton) return;
    sendButton.disabled =
      unresolved.length > 0 || Boolean(validationError);
    sendButton.title =
      unresolved.length > 0
        ? t("requests.workbench.completeVariables")
        : validationError
          ? t("requests.workbench.enterValidURL")
          : t("requests.workbench.sendShortcut");
  };

  let pendingFocusFrame: number | undefined;
  const cancelPendingFocus = () => {
    if (pendingFocusFrame !== undefined) {
      window.cancelAnimationFrame(pendingFocusFrame);
      pendingFocusFrame = undefined;
    }
  };

  const focusElementAfterRender = (id: string) => {
    cancelPendingFocus();
    pendingFocusFrame = window.requestAnimationFrame(() => {
      pendingFocusFrame = undefined;
      if (!disposed) document.getElementById(id)?.focus();
    });
  };

  const focusSelectorAfterRender = (...selectors: string[]) => {
    cancelPendingFocus();
    pendingFocusFrame = window.requestAnimationFrame(() => {
      pendingFocusFrame = undefined;
      if (disposed) return;
      for (const selector of selectors) {
        const target = root.querySelector<HTMLElement>(selector);
        if (target && !target.matches(":disabled")) {
          target.focus();
          return;
        }
      }
    });
  };

  const duplicateRequestTab = (tabID: string): boolean => {
    const source = workspaceStore
      .getState()
      .tabs.find((tab) => tab.id === tabID);
    if (!source || source.running) return false;

    captureDraft();
    flushPendingDrafts();
    const current = workspaceStore
      .getState()
      .tabs.find((tab) => tab.id === tabID);
    if (!current || current.running) return false;
    const duplicateName = duplicatedLibraryName(
      current.name,
      t("requests.tabs.copySuffix"),
      SAVED_REQUEST_NAME_LENGTH_LIMITS,
    );
    if (!duplicateName) return false;
    workspaceStore.getState().duplicateTab(current.id, duplicateName);
    const duplicateID = workspaceStore.getState().activeTabID;
    if (!duplicateID || duplicateID === current.id) return false;
    focusElementAfterRender(`request-tab-${duplicateID}`);
    return true;
  };

  const focusRequestSendIfFocusWasLost = (requestID: string): void => {
    window.requestAnimationFrame(() => {
      if (
        disposed ||
        document.activeElement !== document.body ||
        workspaceStore.getState().activeTabID !== requestID
      ) {
        return;
      }
      root
        .querySelector<HTMLButtonElement>(
          '[data-request-form] .send-button[type="submit"]',
        )
        ?.focus({ preventScroll: true });
    });
  };

  const applyResponseSize = (size: number) => {
    const nextSize = clampResponseSize(size);
    if (workspaceStore.getState().responseSize !== nextSize) {
      suppressStoreRender += 1;
      try {
        workspaceStore.getState().setResponseSize(nextSize);
      } finally {
        suppressStoreRender -= 1;
      }
    }
    const workbench = root.querySelector<HTMLElement>(".request-workbench");
    workbench?.style.setProperty("--response-size", `${nextSize}%`);
    const separator =
      root.querySelector<HTMLElement>("[data-response-resizer]");
    separator?.setAttribute("aria-valuenow", String(Math.round(nextSize)));
    separator?.setAttribute(
      "aria-valuetext",
      t("requests.workbench.resizeValue", { value: Math.round(nextSize) }),
    );
  };

  const stopResponseResize = () => {
    responseResize = undefined;
    document.body.classList.remove(
      "response-resizing",
      "response-resizing-row",
      "response-resizing-column",
    );
  };
  lifecycle.add(stopResponseResize);

  const closeTab = async (tabID: string, trigger?: HTMLElement) => {
    const tab = workspaceStore
      .getState()
      .tabs.find((candidate) => candidate.id === tabID);
    if (!tab || tab.running) return;
    const isBlankDraft =
      !tab.savedRequestId &&
      !tab.url.trim() &&
      !tab.body.trim() &&
      tab.headers.length === 0;
    let force = isBlankDraft;
    if (tab.dirty && !isBlankDraft) {
      force = await confirmDialog({
        title: t("requests.tabs.closeDraftTitle"),
        description: t("requests.tabs.closeDraftDescription", { name: tab.name }),
        confirmLabel: t("requests.tabs.closeDraft"),
        cancelLabel: t("requests.tabs.cancel"),
        danger: true,
        trigger,
      });
      if (!force) return;
    }
    workspaceStore.getState().closeTab(tabID, force);
    const nextTabID = workspaceStore.getState().activeTabID;
    if (nextTabID) {
      focusElementAfterRender(`request-tab-${nextTabID}`);
    } else {
      focusSelectorAfterRender('[data-action="new-request"]');
    }
  };

  const sendRequest = async (tab: RequestTab, draft: RequestDraft) => {
    window.dispatchEvent(new CustomEvent("validex:flush-environment-drafts"));
    // Auto-commit an unfinished variable typed in the request Variables tab so
    // clicking Send never fails because the user forgot to click "+".
    const pendingVarKey = newVariableDraft.key.trim();
    if (pendingVarKey && isValidRequestVariableName(pendingVarKey)) {
      const vars = variablesFor(bootstrap);
      if (!Object.hasOwn(vars.values, pendingVarKey)) {
        workspaceStore
          .getState()
          .setEnvironmentVariable(
            vars.environmentID,
            pendingVarKey,
            newVariableDraft.value,
          );
        newVariableDraft = {
          environmentID: vars.environmentID,
          key: "",
          value: "",
        };
      }
    }
    const requestTab =
      workspaceStore
        .getState()
        .tabs.find((candidate) => candidate.id === tab.id) ?? tab;
    if (requestTab.running) return;
    cancelingRequests.delete(requestTab.id);
    const operationToken = beginRequestOperation(requestTab.id);
    const operationIsCurrent = () =>
      requestOperationTokens.get(requestTab.id) === operationToken;
    const sent = cloneRequestDraft(draft);
    const normalizedDraftURL = normalizeRequestURL(sent.url);
    if (normalizedDraftURL && normalizedDraftURL !== sent.url) {
      sent.url = normalizedDraftURL;
      draft.url = normalizedDraftURL;
      syncURLInputFromDraft(normalizedDraftURL);
    }
    const resolution = requestVariableResolution(
      requestTab,
      sent,
      bootstrap,
    );
    const normalizedResolvedURL = normalizeRequestURL(resolution.resolvedURL);
    const urlError = localizedRequestURLValidationMessage(
      normalizedResolvedURL,
    );
    const unresolved = resolution.unresolved;
    if (urlError || unresolved.length > 0) {
      urlValidationTouched.add(requestTab.id);
      announce(
        urlError ??
          t("requests.workbench.missingVariables", {
            variables: unresolved.join(", "),
          }),
      );
      render();
      return;
    }
    sent.headers = deduplicateEnabledHeaders(
      synchronizeAutomaticJSONContentType(sent.headers, {
        method: sent.method,
        body: resolution.resolve(sent.body),
        id: `${AUTOMATIC_JSON_HEADER_ID_PREFIX}${crypto.randomUUID()}`,
        description: t("requests.editor.body.generatedHeaderDescription"),
      }),
    );
    draft.headers = sent.headers.map((header) => ({ ...header }));
    workspaceStore.getState().updateTab(requestTab.id, {
      running: true,
      error: false,
      userError: undefined,
      response: undefined,
      method: sent.method,
      url: sent.url,
      body: sent.body,
      headers: sent.headers.map((header) => ({ ...header })),
      insecureSkipVerify: Boolean(sent.insecureSkipVerify),
      dirty:
        requestTab.dirty || !requestDraftMatchesTab(sent, requestTab),
    });
    focusSelectorAfterRender('[data-action="cancel-request"]');
    try {
      const wireURL =
        normalizedResolvedURL && normalizedResolvedURL !== resolution.resolvedURL
          ? normalizedResolvedURL
          : sent.url;
      const result = await backend.sendRequest({
        id: requestTab.id,
        name: requestTab.name,
        method: sent.method,
        url: wireURL,
        headers: sent.headers.map(({ id: _id, ...header }) => header),
        body: sent.body,
        variables: resolution.values,
        literalValues: Boolean(requestTab.literalValues),
        timeoutMs: readLiveRequestTimeoutMs(requestTab),
        saveHistory: true,
        insecureSkipVerify: Boolean(sent.insecureSkipVerify),
      });
      if (disposed || !operationIsCurrent()) return;
      if (result.response) {
        let response = result.response;
        if (requestTab.openApi) {
          if (!requestURLMatchesOpenAPIPath(sent.url, requestTab.openApi.path)) {
            response = {
              ...response,
              contract: {
                available: false,
                ok: false,
                truncated: false,
                method: sent.method,
                path: requestTab.openApi.path,
                findings: [],
                error: {
                  code: "operation_changed",
                  title: t("requests.error.operationChanged.title"),
                  message: t("requests.error.operationChanged.message", {
                    path: requestTab.openApi.path,
                  }),
                  hint: t("requests.error.operationChanged.hint"),
                },
              },
            };
          } else {
            workspaceStore.getState().updateTab(requestTab.id, {
              running: false,
              error: false,
              userError: undefined,
              response,
            });
            focusRequestSendIfFocusWasLost(requestTab.id);
            try {
              const contract = await backend.validateOpenAPIResponse({
                specId: requestTab.openApi.specId,
                method: sent.method,
                path: requestTab.openApi.path,
                statusCode: response.statusCode,
                contentType: response.contentType,
                body: response.rawBody,
                bodyEncoding: response.bodyEncoding ?? "utf8",
              });
              if (disposed || !operationIsCurrent()) return;
              response = { ...response, contract };
            } catch (error) {
              if (disposed || !operationIsCurrent()) return;
              response = {
                ...response,
                contract: {
                  available: false,
                  ok: false,
                  truncated: false,
                  method: sent.method,
                  path: requestTab.openApi.path,
                  findings: [],
                  error: {
                    code: "contract_check_failed",
                    title: t("requests.error.contractCheck.title"),
                    message: t("requests.error.contractCheck.message"),
                    technical:
                      error instanceof Error ? error.message : String(error),
                  },
                },
              };
            }
          }
        }
        if (!operationIsCurrent()) return;
        const envMeta = variablesFor(bootstrap);
        workspaceStore.getState().recordRequestHistory({
          name: requestTab.name,
          method: sent.method,
          url: sent.url,
          resolvedUrl: response.resolvedUrl || resolution.resolvedURL,
          headers: sent.headers,
          body: sent.body,
          insecureSkipVerify: Boolean(sent.insecureSkipVerify),
          literalValues: Boolean(requestTab.literalValues),
          environmentId: envMeta.environmentID,
          environmentName: envMeta.environmentName,
          statusCode: response.statusCode,
          statusText: response.status,
          durationMs: response.durationMs,
          sizeBytes: response.sizeBytes,
        });
        workspaceStore.getState().updateTab(requestTab.id, {
          running: false,
          error: false,
          userError: undefined,
          response,
        });
        focusRequestSendIfFocusWasLost(requestTab.id);
      } else {
        if (!operationIsCurrent()) return;
        if (result.error?.code !== "request_canceled") {
          const envMeta = variablesFor(bootstrap);
          workspaceStore.getState().recordRequestHistory({
            name: requestTab.name,
            method: sent.method,
            url: sent.url,
            resolvedUrl: resolution.resolvedURL,
            headers: sent.headers,
            body: sent.body,
            insecureSkipVerify: Boolean(sent.insecureSkipVerify),
            literalValues: Boolean(requestTab.literalValues),
            environmentId: envMeta.environmentID,
            environmentName: envMeta.environmentName,
            errorMessage: result.error?.message || result.error?.title || "Request failed",
          });
        }
        workspaceStore.getState().updateTab(requestTab.id, {
          running: false,
          error: result.error?.code !== "request_canceled",
          userError:
            result.error ?? {
              code: "empty_response",
              title: t("requests.error.emptyResponse.title"),
              message: t("requests.error.emptyResponse.message"),
              hint: t("requests.error.emptyResponse.hint"),
            },
        });
        focusRequestSendIfFocusWasLost(requestTab.id);
      }
    } catch (error) {
      if (!operationIsCurrent()) return;
      workspaceStore.getState().updateTab(requestTab.id, {
        running: false,
        error: true,
        userError: {
          code: "bridge_error",
          title: t("requests.error.bridge.title"),
          message: t("requests.error.bridge.message"),
          hint: t("requests.error.bridge.hint"),
          technical: error instanceof Error ? error.message : String(error),
        },
      });
      focusRequestSendIfFocusWasLost(requestTab.id);
    } finally {
      if (
        operationIsCurrent() &&
        cancelingRequests.delete(requestTab.id) &&
        !disposed
      ) {
        queueRender();
      }
    }
  };

  const cancelRequest = async (tab: RequestTab) => {
    if (cancelingRequests.has(tab.id)) return;
    const operationToken = requestOperationTokens.get(tab.id);
    const cancellationIsCurrent = (): boolean => {
      const current = workspaceStore
        .getState()
        .tabs.find((candidate) => candidate.id === tab.id);
      return (
        current?.running === true &&
        requestOperationTokens.get(tab.id) === operationToken
      );
    };
    cancelingRequests.add(tab.id);
    render();
    try {
      const canceled = await backend.cancelRequest(tab.id);
      if (disposed || !cancellationIsCurrent()) return;
      if (!canceled) {
        cancelingRequests.delete(tab.id);
        invalidateRequestOperation(tab.id);
        workspaceStore.getState().updateTab(tab.id, {
          running: false,
          error: true,
          userError: {
            code: "cancel_not_found",
            title: t("requests.error.cancelNotFound.title"),
            message: t("requests.error.cancelNotFound.message"),
            hint: t("requests.error.cancelNotFound.hint"),
          },
        });
        focusRequestSendIfFocusWasLost(tab.id);
      }
    } catch (error) {
      if (disposed || !cancellationIsCurrent()) return;
      cancelingRequests.delete(tab.id);
      invalidateRequestOperation(tab.id);
      workspaceStore.getState().updateTab(tab.id, {
        running: false,
        error: true,
        userError: {
          code: "cancel_failed",
          title: t("requests.error.cancelFailed.title"),
          message: t("requests.error.cancelFailed.message"),
          hint: t("requests.error.cancelFailed.hint"),
          technical: error instanceof Error ? error.message : String(error),
        },
      });
      focusRequestSendIfFocusWasLost(tab.id);
    }
  };

  lifecycle.add(
    applicationCommands.registerActiveRequestCanceler((requestID) => {
      const tab = workspaceStore
        .getState()
        .tabs.find((candidate) => candidate.id === requestID);
      if (tab?.running) void cancelRequest(tab);
    }),
  );

  const copyToClipboard = async (
    value: string,
    successMessage: string,
  ): Promise<void> => {
    const copied = await copyText(value);
    if (disposed) return;
    notify({
      message: copied ? successMessage : t("common.copyFailed"),
      tone: copied ? FEEDBACK_TONE.SUCCESS : FEEDBACK_TONE.ERROR,
    });
  };

  const copyAsCurl = (tab: RequestTab, draft: RequestDraft) => {
    const resolution = requestVariableResolution(tab, draft, bootstrap);
    const unresolved = resolution.unresolved;
    if (unresolved.length > 0) {
      notify({
        message: t("requests.workbench.missingVariables", {
          variables: unresolved.join(", "),
        }),
        tone: FEEDBACK_TONE.WARNING,
        durationMs: REQUEST_FEEDBACK_DURATION_MS.ACTION_REQUIRED,
      });
      return;
    }
    const urlError = localizedRequestURLValidationMessage(
      resolution.resolvedURL,
    );
    if (urlError) {
      notify({
        message: urlError,
        tone: FEEDBACK_TONE.WARNING,
        durationMs: REQUEST_FEEDBACK_DURATION_MS.ACTION_REQUIRED,
      });
      return;
    }
    const quote = (value: string) => `'${value.replaceAll("'", "'\\''")}'`;
    const parts = [
      "curl",
      "--request",
      draft.method,
      "--url",
      quote(resolution.resolvedURL),
    ];
    if (draft.insecureSkipVerify) {
      parts.splice(1, 0, "--insecure");
    }
    const resolvedBody = resolution.resolve(draft.body);
    const effectiveHeaders = synchronizeAutomaticJSONContentType(
      draft.headers,
      {
        method: draft.method,
        body: resolvedBody,
        id: `${AUTOMATIC_JSON_HEADER_ID_PREFIX}curl-export`,
        description: t("requests.editor.body.generatedHeaderDescription"),
      },
    );
    for (const header of effectiveHeaders) {
      if (!header.enabled || !header.key) continue;
      parts.push(
        "--header",
        quote(`${header.key}: ${resolution.resolve(header.value)}`),
      );
    }
    if (methodAllowsBody(draft.method) && draft.body) {
      if (
        !effectiveHeaders.some(
          (header) => header.enabled && isContentTypeHeader(header),
        )
      ) {
        parts.push("--header", quote("Content-Type:"));
      }
      parts.push(
        "--data-raw",
        quote(resolvedBody),
      );
    }
    void copyToClipboard(parts.join(" "), t("common.copied"));
  };

  const importedCurlHeaders = (
    request: ImportedCurlRequest,
  ): KeyValue[] =>
    request.headers.map((header) => ({
      id: crypto.randomUUID(),
      enabled: true,
      key: header.key,
      value: header.value,
      description: t("requests.curlImport.headerDescription"),
      source: "Manual",
    }));

  const setCurlImportNotice = (
    request: ImportedCurlRequest,
    headers: readonly KeyValue[],
  ) => {
    const sensitive = headers.filter((header) =>
      isSecretKey(header.key),
    ).length;
    const messages = [
      t("requests.curlImport.imported", {
        count: headers.length,
      }),
    ];
    if (sensitive > 0) {
      messages.push(
        t("requests.curlImport.importedSensitive", {
          count: sensitive,
        }),
      );
    }
    if (request.warnings.length > 0) {
      messages.push(
        t("requests.curlImport.importedWarnings", {
          warnings: request.warnings.map(curlWarningLabel).join(", "),
        }),
      );
    }
    importedNoticeTone = "info";
    importedNotice = messages.join(" ");
    announce(importedNotice);
  };

  const applyCurlImport = (request: ImportedCurlRequest) => {
    const headers = importedCurlHeaders(request);
    const requestSection =
      request.body && methodAllowsBody(request.method)
        ? "body"
        : headers.length > 0
          ? "headers"
          : "params";
    const derivedName =
      requestNameFromURL(request.url) ?? t("requests.untitled");
    setCurlImportNotice(request, headers);

    workspaceStore.getState().openTab({
      name: derivedName,
      method: request.method,
      url: request.url,
      body: request.body,
      headers,
      literalValues: true,
      insecureSkipVerify: request.insecureSkipVerify,
      sessionOnly: true,
      dirty: true,
      error: false,
      requestSection,
      responseSection: "body",
    });
  };

  const openCurlImportDialog = (
    initialSource = "",
    trigger?: HTMLElement,
    initialError?: string,
    initialRequest?: ImportedCurlRequest,
  ) => {
    const dialog = presentDialog(
      html`
        <form
          class="save-request-dialog curl-import-dialog"
          data-curl-import-form
          novalidate
          aria-labelledby="curl-import-title"
        >
          <div class="dialog-header">
            <div>
              <h2 id="curl-import-title">
                ${t("requests.curlImport.title")}
              </h2>
              <p id="curl-import-description">
                ${t("requests.curlImport.description")}
              </p>
            </div>
            <button
              type="button"
              class="icon-button"
              data-dialog-close="cancel"
              aria-label="${t("requests.curlImport.cancel")}"
              title="${t("requests.curlImport.cancel")}"
            >
              ${icon("close", 16)}
            </button>
          </div>
          <div class="curl-import-field">
            <label for="curl-import-source">
              ${t("requests.curlImport.field")}
            </label>
            <textarea
              id="curl-import-source"
              class="curl-import-source"
              name="curlSource"
              required
              spellcheck="false"
              autocapitalize="off"
              autocomplete="off"
              placeholder="${t("requests.curlImport.placeholder")}"
              aria-describedby="curl-import-help curl-import-security"
              aria-errormessage="curl-import-error"
              ${initialError ? 'aria-invalid="true"' : ""}
            >${initialSource}</textarea>
            <small id="curl-import-help">
              ${t("requests.curlImport.help")}
            </small>
          </div>
          <p class="dialog-supporting-text" id="curl-import-security">
            ${icon("warning", 14)}
            <span>${t("requests.curlImport.security")}</span>
          </p>
          <p
            id="curl-import-error"
            class="dialog-field-error"
            data-curl-import-error
            role="alert"
            ${initialError ? "" : "hidden"}
          >
            ${icon("error", 14)}
            <span>${initialError ?? ""}</span>
          </p>
          <div class="dialog-actions">
            <button
              type="button"
              class="button secondary"
              data-dialog-close="cancel"
            >
              ${t("requests.curlImport.cancel")}
            </button>
            <button type="submit" class="button primary">
              ${icon("terminal", 14)}
              ${t("requests.curlImport.confirm")}
            </button>
          </div>
        </form>
      `,
      {
        className: "curl-import-shell",
        trigger,
        initialFocus: '[name="curlSource"]',
        describedBy: "curl-import-description",
      },
    );
    requestDialogs.add(dialog);
    const dialogLifecycle = new Lifecycle();
    void dialog.closed.then(() => {
      dialogLifecycle.dispose();
      requestDialogs.delete(dialog);
    });
    const form = requiredElement<HTMLFormElement>(
      dialog.element,
      "[data-curl-import-form]",
    );
    const textarea = requiredElement<HTMLTextAreaElement>(
      form,
      '[name="curlSource"]',
    );
    const errorBox = requiredElement<HTMLElement>(
      form,
      "[data-curl-import-error]",
    );
    let preparedRequest = initialRequest;
    const showError = (message: string) => {
      const text = errorBox.querySelector<HTMLElement>("span");
      if (text) text.textContent = message;
      errorBox.hidden = false;
      textarea.setAttribute("aria-invalid", "true");
      textarea.focus();
    };
    dialogLifecycle.listen(textarea, "input", () => {
      preparedRequest = undefined;
      textarea.removeAttribute("aria-invalid");
      errorBox.hidden = true;
    });
    dialogLifecycle.listen(form, "submit", (event) => {
      event.preventDefault();
      try {
        const request =
          preparedRequest ?? parseCurlBash(textarea.value);
        applyCurlImport(request);
        dialog.close("import");
        focusSelectorAfterRender('[name="url"]');
      } catch (error) {
        showError(curlImportErrorMessage(error));
      }
    });
  };

  const persistSavedRequest = async (
    tab: RequestTab,
    draft: RequestDraft,
    collectionID: string,
    name: string,
    forceNew: boolean,
    folderPath?: readonly string[],
  ) => {
    const library = collectionLibraryStore.getState();
    const collectionName =
      library.collections.find((collection) => collection.id === collectionID)
        ?.name ?? t("requests.workbench.collection");
    const effectiveFolderPath =
      folderPath !== undefined
        ? folderPath.length > 0
          ? [...folderPath]
          : []
        : tab.folderPath;
    const snapshot = {
      name,
      ...draft,
      ...(effectiveFolderPath !== undefined
        ? { folderPath: effectiveFolderPath }
        : {}),
      literalValues: Boolean(tab.literalValues),
    };
    const requestID = forceNew
      ? library.saveRequest(collectionID, snapshot)
      : library.upsertRequest(
          collectionID,
          snapshot,
          tab.savedRequestId,
        );
    if (!requestID) {
      notify({
        message: t("requests.workbench.saveWriteFailed"),
        tone: FEEDBACK_TONE.ERROR,
        durationMs: REQUEST_FEEDBACK_DURATION_MS.ACTION_REQUIRED,
      });
      return false;
    }
    workspaceStore.getState().updateTab(tab.id, {
      savedRequestId: requestID,
      collectionId: collectionID,
      folderPath:
        effectiveFolderPath && effectiveFolderPath.length > 0
          ? [...effectiveFolderPath]
          : undefined,
      name,
      ...draft,
      literalValues: Boolean(tab.literalValues),
      sessionOnly: false,
      dirty: true,
    });
    const durable = await waitForCollectionLibraryPersistence();
    const persisted = collectionLibraryStore
      .getState()
      .requests.find((request) => request.id === requestID);
    const secretsRemoved =
      Boolean(persisted) &&
      JSON.stringify(persisted?.headers) !== JSON.stringify(draft.headers);
    const currentTab = workspaceStore
      .getState()
      .tabs.find((candidate) => candidate.id === tab.id);
    const unchanged =
      currentTab?.savedRequestId === requestID &&
      currentTab.method === draft.method &&
      currentTab.url === draft.url &&
      currentTab.body === draft.body &&
      Boolean(currentTab.insecureSkipVerify) ===
        Boolean(draft.insecureSkipVerify) &&
      JSON.stringify(currentTab.headers) === JSON.stringify(draft.headers);
    if (durable && !secretsRemoved && unchanged) {
      workspaceStore.getState().updateTab(tab.id, { dirty: false });
      notify({
        message: t("requests.workbench.savedTo", {
          collection: collectionName,
        }),
        tone: FEEDBACK_TONE.SUCCESS,
      });
    } else if (!durable) {
      notify({
        message: t("requests.workbench.saveWriteFailed"),
        tone: FEEDBACK_TONE.ERROR,
        durationMs: REQUEST_FEEDBACK_DURATION_MS.ACTION_REQUIRED,
      });
    } else if (secretsRemoved) {
      notify({
        message: t("requests.workbench.secretHeadersNotSaved"),
        tone: FEEDBACK_TONE.WARNING,
        durationMs: REQUEST_FEEDBACK_DURATION_MS.ACTION_REQUIRED,
      });
    }
    return true;
  };

  const openRenameDialog = (
    tab: RequestTab,
    trigger?: HTMLElement,
  ) => {
    if (tab.running) {
      notify({
        message: t("requests.tabs.cancelBeforeClose"),
        tone: FEEDBACK_TONE.WARNING,
      });
      return;
    }
    const dialog = presentDialog(
      html`
        <form
          class="save-request-dialog rename-request-dialog"
          data-rename-form
          aria-labelledby="rename-request-title"
          aria-describedby="rename-request-description"
        >
          <div class="dialog-header">
            <div>
              <h2 id="rename-request-title">
                ${t("requests.tabs.renameTitle")}
              </h2>
              <p id="rename-request-description">
                ${t("requests.tabs.renameDescription")}
              </p>
            </div>
            <button
              type="button"
              class="icon-button"
              data-dialog-close="cancel"
              aria-label="${t("requests.tabs.cancel")}"
              title="${t("requests.tabs.cancel")}"
            >
              ${icon("close", 16)}
            </button>
          </div>
          <label>
            <span>${t("requests.tabs.requestName")}</span>
            <input
              name="requestName"
              required
              maxlength="120"
              value="${tab.name}"
              autocomplete="off"
            />
          </label>
          <div class="dialog-actions">
            <button
              type="button"
              class="button secondary"
              data-dialog-close="cancel"
            >
              ${t("requests.tabs.cancel")}
            </button>
            <button type="submit" class="button primary">
              ${t("requests.tabs.updateName")}
            </button>
          </div>
        </form>
      `,
      { trigger, initialFocus: '[name="requestName"]' },
    );
    requestDialogs.add(dialog);
    const dialogLifecycle = new Lifecycle();
    void dialog.closed.then(() => {
      dialogLifecycle.dispose();
      requestDialogs.delete(dialog);
    });
    const form = requiredElement<HTMLFormElement>(
      dialog.element,
      "[data-rename-form]",
    );
    dialogLifecycle.listen(form, "submit", (event) => {
      event.preventDefault();
      const name = formValue(form, "requestName").trim();
      if (!name) return;
      workspaceStore.getState().updateTab(tab.id, { name, dirty: true });
      dialog.close("rename");
      announce(t("requests.tabs.nameUpdated", { name }));
    });
  };

  const openSaveDialog = async (
    tab: RequestTab,
    draft: RequestDraft,
    forceNew: boolean,
    trigger?: HTMLElement,
  ) => {
    if (!canMutateCollectionLibrary()) return;
    if (tab.savedRequestId && tab.collectionId && !forceNew) {
      await persistSavedRequest(
        tab,
        draft,
        tab.collectionId,
        tab.name,
        false,
      );
      return;
    }
    const libraryState = collectionLibraryStore.getState();
    const collections = libraryState.collections;
    const hasCollections = collections.length > 0;
    const initialCollectionID =
      (tab.collectionId &&
      collections.some((collection) => collection.id === tab.collectionId)
        ? tab.collectionId
        : collections[0]?.id) ?? "";
    const initialFolders = initialCollectionID
      ? listCollectionFolders(
          collections,
          libraryState.requests,
          initialCollectionID,
        )
      : [];
    const initialFolderKey = tab.folderPath?.length
      ? folderPathKey(tab.folderPath)
      : "";
    const collectionRequiredMessage = t(
      hasCollections
        ? "requests.workbench.collectionRequired"
        : "requests.workbench.firstCollectionRequired",
    );
    const folderOptionsMarkup = (
      colID: string,
      selectedKey: string,
    ) => {
      const folders = colID
        ? listCollectionFolders(
            collectionLibraryStore.getState().collections,
            collectionLibraryStore.getState().requests,
            colID,
          )
        : [];
      return html`
        <option value="" ${selectedKey === "" ? "selected" : ""}>
          ${t("sidebar.folder.rootLabel")}
        </option>
        ${folders.map((folder) => {
          const key = folderPathKey(folder);
          return html`
            <option value="${key}" ${selectedKey === key ? "selected" : ""}>
              ${folder.join(" / ")}
            </option>
          `;
        })}
      `;
    };
    const dialog = presentDialog(
      html`
        <form
          class="save-request-dialog"
          data-save-form
          aria-labelledby="save-request-title"
          aria-describedby="save-request-description save-request-help"
        >
          <div class="dialog-header">
            <div>
              <h2 id="save-request-title">
                ${t("requests.workbench.saveDialogTitle")}
              </h2>
              <p id="save-request-description">
                ${t("requests.workbench.saveDialogDescription")}
              </p>
            </div>
            <button
              type="button"
              class="icon-button"
              data-dialog-close="cancel"
              aria-label="${t("requests.workbench.cancelSave")}"
              title="${t("requests.workbench.cancelSave")}"
            >
              ${icon("close", 16)}
            </button>
          </div>
          <label>
            <span>${t("requests.workbench.requestName")}</span>
            <input
              name="requestName"
              required
              maxlength="120"
              value="${tab.name}"
              autocomplete="off"
            />
          </label>
          ${hasCollections
            ? html`
                <label>
                  <span>${t("requests.workbench.collection")}</span>
                  <select
                    name="collectionID"
                    aria-describedby="save-request-help save-request-error"
                  >
                    ${collections.map(
                      (collection) => html`
                        <option
                          value="${collection.id}"
                          ${collection.id === initialCollectionID ? "selected" : ""}
                        >
                          ${collection.name}
                        </option>
                      `,
                    )}
                  </select>
                </label>
                <label>
                  <span>${t("requests.workbench.folder")}</span>
                  <select name="folderPathKey" data-save-folder-select>
                    ${folderOptionsMarkup(initialCollectionID, initialFolderKey)}
                  </select>
                </label>
              `
            : ""}
          <label>
            <span>${t("requests.workbench.newFolderName")}</span>
            <input
              name="newFolder"
              maxlength="120"
              placeholder="${t("requests.workbench.newFolderPlaceholder")}"
              autocomplete="off"
            />
          </label>
          <label>
            <span>
              ${t(
                hasCollections
                  ? "requests.workbench.newCollectionName"
                  : "requests.workbench.firstCollectionName",
              )}
            </span>
            <input
              name="newCollection"
              maxlength="80"
              placeholder="${t(
                hasCollections
                  ? "requests.workbench.createNewCollection"
                  : "requests.workbench.createFirstCollection",
              )}"
              aria-describedby="save-request-help save-request-error"
              autocomplete="off"
            />
          </label>
          <p class="dialog-supporting-text" id="save-request-help">
            ${t(
              hasCollections
                ? "requests.workbench.saveDialogHelp"
                : "requests.workbench.saveDialogFirstCollectionHelp",
            )}
          </p>
          <p
            class="dialog-field-error"
            id="save-request-error"
            role="alert"
            hidden
          >
            ${collectionRequiredMessage}
          </p>
          <div class="dialog-actions">
            <button
              type="button"
              class="button secondary"
              data-dialog-close="cancel"
            >
              ${t("requests.workbench.cancelSave")}
            </button>
            <button type="submit" class="button primary">
              ${t("requests.workbench.confirmSave")}
            </button>
          </div>
        </form>
      `,
      { trigger, initialFocus: '[name="requestName"]' },
    );
    void initialFolders;
    requestDialogs.add(dialog);
    const dialogLifecycle = new Lifecycle();
    void dialog.closed.then(() => {
      dialogLifecycle.dispose();
      requestDialogs.delete(dialog);
    });
    const form = requiredElement<HTMLFormElement>(
      dialog.element,
      "[data-save-form]",
    );
    const collectionSelect = form.querySelector<HTMLSelectElement>(
      '[name="collectionID"]',
    );
    const folderSelect = form.querySelector<HTMLSelectElement>(
      "[data-save-folder-select]",
    );
    if (collectionSelect && folderSelect) {
      dialogLifecycle.listen(collectionSelect, "change", () => {
        setHTML(folderSelect, folderOptionsMarkup(collectionSelect.value, ""));
      });
    }
    dialogLifecycle.listen(form, "submit", (event) => {
      event.preventDefault();
      if (!canMutateCollectionLibrary()) {
        dialog.close("conflict");
        return;
      }
      const requestName = formValue(form, "requestName").trim();
      const newCollectionName = formValue(form, "newCollection").trim();
      const rawSelectedFolderKey = formValue(form, "folderPathKey").trim();
      const newFolderInput = formValue(form, "newFolder").trim();
      let collectionID = formValue(form, "collectionID");
      const collectionError = requiredElement<HTMLElement>(
        form,
        "#save-request-error",
      );
      if (!requestName) return;
      if (newCollectionName) {
        collectionID =
          collectionLibraryStore
            .getState()
            .createCollection(newCollectionName) ?? "";
      }
      if (!collectionID) {
        collectionError.hidden = false;
        const collectionInput = form.querySelector<HTMLElement>(
          !hasCollections
            ? '[name="newCollection"]'
            : '[name="collectionID"]',
        );
        collectionInput?.setAttribute("aria-invalid", "true");
        collectionInput?.focus();
        announce(collectionRequiredMessage);
        return;
      }
      let targetFolderPath: string[] = [];
      if (!newCollectionName && rawSelectedFolderKey) {
        try {
          const parsed = JSON.parse(rawSelectedFolderKey);
          if (Array.isArray(parsed)) {
            targetFolderPath = parsed.filter(
              (segment): segment is string => typeof segment === "string",
            );
          }
        } catch {
          targetFolderPath = [];
        }
      }
      if (newFolderInput) {
        const created = collectionLibraryStore
          .getState()
          .createFolder(collectionID, targetFolderPath, newFolderInput);
        if (created) {
          targetFolderPath = created;
        } else {
          const parsedNew = parseFolderPathInput(newFolderInput);
          if (parsedNew) {
            targetFolderPath = [...targetFolderPath, ...parsedNew];
          }
        }
      }
      dialog.close("save");
      void persistSavedRequest(
        tab,
        draft,
        collectionID,
        requestName,
        forceNew,
        targetFolderPath,
      );
    });
    const clearCollectionError = () => {
      requiredElement<HTMLElement>(
        form,
        "#save-request-error",
      ).hidden = true;
      form
        .querySelectorAll<HTMLElement>('[name="collectionID"], [name="newCollection"]')
        .forEach((element) => element.removeAttribute("aria-invalid"));
    };
    dialogLifecycle.listen(form, "input", clearCollectionError);
    dialogLifecycle.listen(form, "change", clearCollectionError);
  };

  const importOpenAPI = async () => {
    if (importingOpenAPI) return;
    importingOpenAPI = true;
    importedNotice = "";
    render();
    try {
      const result = await applicationCommands.importOpenAPI();
      if (result.canceled) return;
      if (result.error) {
        importedNoticeTone = "danger";
        const localized = localizeUserError(result.error, t);
        const knownErrors = {
          runtime_unavailable: "requests.openapiImport.runtimeUnavailable",
          file_dialog_failed: "requests.openapiImport.fileDialogFailed",
          invalid_openapi: "requests.openapiImport.invalid",
        } as const;
        const key = knownErrors[
          result.error.code as keyof typeof knownErrors
        ];
        importedNotice = hasLocalizedUserError(result.error)
          ? `${localized.title}: ${localized.message}`
          : key
          ? t(key)
          : t("requests.openapiImport.failed", {
              details: result.error.message,
            });
      } else {
        importedNoticeTone = "info";
        importedNotice = t(
          result.endpoints.length === 0
            ? "requests.openapiImport.empty"
            : result.endpoints.length === 1
              ? "requests.openapiImport.loaded.one"
              : "requests.openapiImport.loaded.many",
          { title: result.title, count: result.endpoints.length },
        );
      }
    } catch (error) {
      importedNoticeTone = "danger";
      importedNotice = t("requests.openapiImport.failed", {
        details: error instanceof Error ? error.message : String(error),
      });
    } finally {
      importingOpenAPI = false;
      render();
    }
  };

  lifecycle.listen(root, "paste", (event) => {
    const target = event.target;
    if (
      !(
        target instanceof HTMLInputElement &&
        target.name === "url" &&
        !target.disabled
      )
    ) {
      return;
    }
    const source = event.clipboardData?.getData("text/plain") ?? "";
    const tab = activeTab();
    if (!tab || tab.running) return;
    if (!looksLikeCurlBash(source)) {
      const start = target.selectionStart ?? 0;
      const end = target.selectionEnd ?? target.value.length;
      const replacingAll = start === 0 && end === target.value.length;
      const cleaned = replacingAll
        ? normalizeRequestURL(source)
        : source.replace(/[\r\n\t]+/g, "");
      if (cleaned !== source) {
        event.preventDefault();
        const nextValue =
          target.value.slice(0, start) + cleaned + target.value.slice(end);
        const finalValue = replacingAll
          ? cleaned
          : normalizeRequestURL(nextValue) || nextValue;
        target.value = finalValue;
        const caret = replacingAll
          ? finalValue.length
          : Math.min(finalValue.length, start + cleaned.length);
        target.setSelectionRange(caret, caret);
        const draft = draftFor(tab);
        if (draft.url !== finalValue) {
          draft.url = finalValue;
          markDraftFields(tab.id, ["url"]);
        }
        syncSendButton(tab, draft);
        if (replacingAll && finalValue.includes("?")) {
          flushPendingDrafts();
          queueRender();
        }
      }
      return;
    }
    event.preventDefault();
    captureDraft();
    flushPendingDrafts();
    try {
      const request = parseCurlBash(source);
      openCurlImportDialog(source, target, undefined, request);
    } catch (error) {
      openCurlImportDialog(
        error instanceof CurlImportError && error.code === "too_large"
          ? ""
          : source,
        target,
        curlImportErrorMessage(error),
      );
    }
  });

  lifecycle.listen(root, "input", (event) => {
    const target = event.target;
    const tab = requestTabForElement(target);
    if (!tab || tab.running) return;
    const draft = draftFor(tab);
    if (target instanceof HTMLSelectElement && target.name === "method") {
      if (draft.method !== target.value) {
        draft.method = target.value as HTTPMethod;
        markDraftFields(tab.id, ["method"]);
      }
    } else if (target instanceof HTMLInputElement && target.name === "url") {
      if (draft.url !== target.value) {
        draft.url = target.value;
        markDraftFields(tab.id, ["url"]);
      }
    } else if (target instanceof HTMLTextAreaElement && target.name === "body") {
      if (draft.body !== target.value) {
        draft.body = target.value;
        markDraftFields(tab.id, ["body"]);
      }
      const resolution = requestVariableResolution(tab, draft, bootstrap);
      reconcileAutomaticJSONHeader(tab, draft, resolution.resolve(draft.body));
      refreshRequestBodyEditor(target, draft);
    } else if (
      target instanceof HTMLInputElement &&
      target.dataset.headerField
    ) {
      const headers = readHeaders(root, draft.headers);
      if (JSON.stringify(headers) !== JSON.stringify(draft.headers)) {
        draft.headers = headers;
        markDraftFields(tab.id, ["headers"]);
      }
    } else if (
      target instanceof HTMLInputElement &&
      target.dataset.queryField
    ) {
      const row = target.closest<HTMLElement>("[data-query-row]");
      if (!row) return;
      const index = Number(row.dataset.queryRow);
      const key =
        row.querySelector<HTMLInputElement>('[data-query-field="key"]')?.value ??
        "";
      const value =
        row.querySelector<HTMLInputElement>('[data-query-field="value"]')
          ?.value ?? "";
      const nextURL = updateURLQueryRow(draft.url, index, { key, value });
      if (nextURL !== draft.url) {
        draft.url = nextURL;
        syncURLInputFromDraft(nextURL);
        markDraftFields(tab.id, ["url"]);
      }
    } else if (
      target instanceof HTMLInputElement &&
      target.hasAttribute("data-variable-value")
    ) {
      const key = target.closest<HTMLElement>("[data-variable-row]")?.dataset
        .variableRow;
      const variables = variablesFor(bootstrap);
      if (key && variables.values[key] !== target.value) {
        suppressStoreRender += 1;
        try {
          workspaceStore
            .getState()
            .setEnvironmentVariable(
              variables.environmentID,
              key,
              target.value,
            );
        } finally {
          suppressStoreRender -= 1;
        }
        editorRenderPending = true;
      }
    } else if (
      target instanceof HTMLInputElement &&
      target.hasAttribute("data-new-variable-key")
    ) {
      newVariableDraft.key = target.value;
      target.removeAttribute("aria-invalid");
      const valueInput = root.querySelector<HTMLInputElement>(
        "[data-new-variable-value]",
      );
      const secret = isSecretKey(target.value.trim());
      if (valueInput) {
        valueInput.type = secret ? "password" : "text";
        valueInput.classList.toggle("secret-value", secret);
        if (secret) {
          valueInput.setAttribute(
            "aria-describedby",
            "request-variables-secret-hint",
          );
        } else {
          valueInput.removeAttribute("aria-describedby");
        }
      }
    } else if (
      target instanceof HTMLInputElement &&
      target.hasAttribute("data-new-variable-value")
    ) {
      newVariableDraft.value = target.value;
    }
    syncSendButton(tab, draft);
  });

  lifecycle.listen(
    root,
    "scroll",
    (event) => {
      if (
        event.target instanceof HTMLTextAreaElement &&
        event.target.hasAttribute("data-request-body-input")
      ) {
        syncRequestBodyEditorScroll(event.target);
      }
    },
    true,
  );

  lifecycle.listen(root, "change", (event) => {
    const target = event.target;
    const tab = requestTabForElement(target);
    if (!tab || tab.running) return;
    const draft = draftFor(tab);
    if (target instanceof HTMLSelectElement && target.name === "method") {
      draft.method = target.value as HTTPMethod;
      if (draft.method !== tab.method) {
        updateDraftInStore(tab, ["method"], true);
      }
    } else if (
      target instanceof HTMLInputElement &&
      target.name === "resolveVariables"
    ) {
      const literalValues = !target.checked;
      draft.literalValues = literalValues;
      workspaceStore.getState().updateTab(tab.id, {
        literalValues,
        dirty: true,
        response: undefined,
        error: false,
        userError: undefined,
      });
      announce(
        t(
          literalValues
            ? "requests.editor.variables.literalEnabled"
            : "requests.editor.variables.resolutionEnabled",
        ),
      );
      render();
    } else if (
      (target instanceof HTMLInputElement &&
        target.hasAttribute("data-request-timeout-value")) ||
      (target instanceof HTMLSelectElement &&
        target.hasAttribute("data-request-timeout-unit"))
    ) {
      const timeoutMs = readLiveRequestTimeoutMs(tab);
      saveDefaultTimeoutMs(timeoutMs);
      workspaceStore.getState().updateTab(tab.id, { timeoutMs });
    } else if (
      target instanceof HTMLInputElement &&
      target.name === "verifyCertificates"
    ) {
      draft.insecureSkipVerify = !target.checked;
      updateDraftInStore(tab, ["insecureSkipVerify"], true);
      announce(
        t(
          target.checked
            ? "requests.workbench.tlsVerificationEnabled"
            : "requests.workbench.tlsVerificationDisabled",
        ),
      );
    } else if (
      target instanceof HTMLInputElement &&
      target.dataset.headerField
    ) {
      const headers = readHeaders(root, draft.headers);
      if (JSON.stringify(headers) !== JSON.stringify(draft.headers)) {
        draft.headers = headers;
        markDraftFields(tab.id, ["headers"]);
      }
    }
  });

  lifecycle.listen(root, "pointerdown", () => {
    if (pointerReleaseTimer !== undefined) {
      window.clearTimeout(pointerReleaseTimer);
      pointerReleaseTimer = undefined;
    }
    workspacePointerActivationPending = true;
  });

  lifecycle.listen(document, "pointerup", () => {
    if (!workspacePointerActivationPending) return;
    pointerReleaseTimer = window.setTimeout(() => {
      pointerReleaseTimer = undefined;
      workspacePointerActivationPending = false;
      if (!deferredFocusoutRender) return;
      deferredFocusoutRender = false;
      queueRender();
    }, 0);
  });

  lifecycle.listen(document, "pointercancel", () => {
    workspacePointerActivationPending = false;
    if (!deferredFocusoutRender) return;
    deferredFocusoutRender = false;
    queueRender();
  });

  lifecycle.listen(root, "focusout", (event) => {
    cancelPendingFocus();
    const target = event.target;
    const tab = requestTabForElement(target);
    if (!tab || tab.running) return;
    const draft = draftFor(tab);
    let deriveRequestName = false;
    let validationStateChanged = false;
    let stayWithinSameTable = false;
    const related =
      event.relatedTarget instanceof HTMLElement ? event.relatedTarget : null;
    if (target instanceof HTMLInputElement && target.name === "url") {
      const normalized = normalizeRequestURL(target.value);
      if (normalized && normalized !== target.value) {
        target.value = normalized;
      }
      if (target.value.trim().length > 0) {
        validationStateChanged = !urlValidationTouched.has(tab.id);
        urlValidationTouched.add(tab.id);
      }
      if (draft.url !== target.value) {
        draft.url = target.value;
        markDraftFields(tab.id, ["url"]);
      }
      deriveRequestName = true;
    } else if (
      target instanceof HTMLTextAreaElement &&
      target.name === "body"
    ) {
      if (draft.body !== target.value) {
        draft.body = target.value;
        markDraftFields(tab.id, ["body"]);
      }
    } else if (
      target instanceof HTMLInputElement &&
      target.dataset.headerField
    ) {
      const headers = readHeaders(root, draft.headers);
      if (JSON.stringify(headers) !== JSON.stringify(draft.headers)) {
        draft.headers = headers;
        markDraftFields(tab.id, ["headers"]);
      }
      if (
        related &&
        Boolean(related.closest("[data-header-row]"))
      ) {
        stayWithinSameTable = true;
      }
    } else if (
      target instanceof HTMLInputElement &&
      target.dataset.queryField
    ) {
      const row = target.closest<HTMLElement>("[data-query-row]");
      if (!row) return;
      const index = Number(row.dataset.queryRow);
      const key =
        row.querySelector<HTMLInputElement>('[data-query-field="key"]')?.value ??
        "";
      const value =
        row.querySelector<HTMLInputElement>('[data-query-field="value"]')
          ?.value ?? "";
      const nextURL = updateURLQueryRow(draft.url, index, { key, value });
      if (nextURL !== draft.url) {
        draft.url = nextURL;
        syncURLInputFromDraft(nextURL);
        markDraftFields(tab.id, ["url"]);
      }
      if (
        related &&
        Boolean(related.closest("[data-query-row]"))
      ) {
        stayWithinSameTable = true;
      }
    } else if (
      target instanceof HTMLInputElement &&
      target.hasAttribute("data-variable-value")
    ) {
      const row = target.closest<HTMLElement>("[data-variable-row]");
      const key = row?.dataset.variableRow;
      const environmentID = variablesFor(bootstrap).environmentID;
      if (key) {
        const current = variablesFor(bootstrap).values[key];
        if (current !== target.value) {
          suppressStoreRender += 1;
          try {
            workspaceStore
              .getState()
              .setEnvironmentVariable(environmentID, key, target.value);
          } finally {
            suppressStoreRender -= 1;
          }
          editorRenderPending = true;
        }
      }
    }
    let changed = flushPendingDrafts();
    if (deriveRequestName) {
      const currentTab = workspaceStore
        .getState()
        .tabs.find((candidate) => candidate.id === tab.id);
      const nextName = requestNameFromURL(draft.url);
      if (
        currentTab &&
        currentTab.dirty &&
        untitledNames.has(currentTab.name) &&
        nextName &&
        nextName !== currentTab.name
      ) {
        suppressStoreRender += 1;
        try {
          workspaceStore.getState().updateTab(tab.id, { name: nextName });
        } finally {
          suppressStoreRender -= 1;
        }
        changed = true;
      }
    }
    const renderNeeded =
      !stayWithinSameTable &&
      (changed || editorRenderPending || validationStateChanged);
    // Replacing a control after pointerdown but before click can swallow its
    // first activation. Keyboard focus changes still render immediately;
    // pointer-triggered changes wait until the click sequence has completed.
    if (renderNeeded) {
      if (workspacePointerActivationPending) {
        deferredFocusoutRender = true;
      } else {
        queueRender();
      }
    }
  });

  lifecycle.listen(root, "submit", (event) => {
    const form = event.target;
    if (!(form instanceof HTMLFormElement) || !form.matches("[data-request-form]")) {
      return;
    }
    event.preventDefault();
    if (submitGuard) return;
    // A modified Enter can produce both the explicit requestSubmit() below and
    // an implicit form submit in some WebView/browser event pipelines. Keep
    // one user activation to one request even when the native bridge resolves
    // before the implicit default action is delivered.
    submitGuard = true;
    if (submitGuardTimer !== undefined) {
      window.clearTimeout(submitGuardTimer);
    }
    submitGuardTimer = window.setTimeout(() => {
      submitGuard = false;
      submitGuardTimer = undefined;
    }, 0);
    const tab = activeTab();
    if (!tab || tab.running) return;
    urlValidationTouched.add(tab.id);
    captureDraft();
    flushPendingDrafts();
    const currentTab = activeTab();
    if (!currentTab || currentTab.id !== tab.id || currentTab.running) return;
    void sendRequest(currentTab, draftFor(currentTab));
  });

  lifecycle.listen(root, "click", (event) => {
    const target = eventElement<HTMLElement>(event, "[data-action]");
    const action = target?.dataset.action;
    if (!action) return;
    const tab = activeTab();
    if (action === "set-response-placement") {
      const placement = target?.dataset.placement;
      if (placement === "horizontal" || placement === "vertical") {
        captureDraft();
        flushPendingDrafts();
        workspaceStore.getState().setResponsePlacement(placement);
      }
      return;
    } else if (action === "new-request") {
      captureDraft();
      flushPendingDrafts();
      applicationCommands.openRequestDraft({
        name: t("requests.untitled"),
      });
      focusSelectorAfterRender('[name="url"]');
    } else if (action === "activate-tab" && target?.dataset.tabId) {
      const targetTabID = target.dataset.tabId;
      captureDraft();
      flushPendingDrafts();
      const targetTab = workspaceStore
        .getState()
        .tabs.find((candidate) => candidate.id === targetTabID);
      if (
        event instanceof MouseEvent &&
        event.detail >= 2 &&
        targetTab &&
        !targetTab.running
      ) {
        openRenameDialog(targetTab, target);
        return;
      }
      if (workspaceStore.getState().activeTabID !== targetTabID) {
        workspaceStore.getState().setActiveTab(targetTabID);
        focusElementAfterRender(`request-tab-${targetTabID}`);
      } else {
        target.focus();
      }
    } else if (action === "close-tab" && target?.dataset.tabId) {
      captureDraft();
      flushPendingDrafts();
      void closeTab(target.dataset.tabId, target);
    } else if (action === "open-tool" && target?.dataset.view) {
      captureDraft();
      flushPendingDrafts();
      workspaceStore
        .getState()
        .setActiveView(target.dataset.view as WorkspaceView);
    } else if (action === "import-curl") {
      captureDraft();
      flushPendingDrafts();
      openCurlImportDialog("", target);
    } else if (action === "import-openapi") {
      void importOpenAPI();
    } else if (action === "dismiss-import-notice") {
      importedNotice = "";
      render();
    } else if (tab) {
      const draft = draftFor(tab);
      if (
        tab.running &&
        action !== "cancel-request" &&
        action !== "copy-response" &&
        action !== "copy-raw-response" &&
        action !== "copy-trace"
      ) {
        return;
      }
      if (action === "cancel-request") {
        void cancelRequest(tab);
      } else if (action === "retry-request") {
        urlValidationTouched.add(tab.id);
        captureDraft();
        flushPendingDrafts();
        const currentTab = activeTab();
        if (currentTab?.id === tab.id && !currentTab.running) {
          void sendRequest(currentTab, draftFor(currentTab));
        }
      } else if (action === "save-request") {
        captureDraft();
        flushPendingDrafts();
        const currentTab = activeTab();
        if (currentTab?.id === tab.id) {
          void openSaveDialog(
            currentTab,
            draftFor(currentTab),
            false,
            target,
          );
        }
      } else if (action === "request-menu") {
        captureDraft();
        flushPendingDrafts();
        const currentTab = activeTab();
        if (!currentTab || currentTab.id !== tab.id) return;
        const currentDraft = draftFor(currentTab);
        openMenu({
          anchor: target,
          restoreFocus: target,
          label: t("requests.workbench.moreSendOptions"),
          entries: [
            {
              label: t("requests.curlImport.actionLong"),
              icon: "terminal",
              action: () => openCurlImportDialog("", target),
            },
            {
              label: t("requests.workbench.copyAsCurl"),
              icon: "copy",
              action: () => {
                copyAsCurl(currentTab, currentDraft);
                focusSelectorAfterRender('[data-action="request-menu"]');
              },
            },
            {
              label: t("requests.workbench.saveAs"),
              icon: "save",
              action: () => {
                captureDraft();
                flushPendingDrafts();
                const latestTab = activeTab();
                if (!latestTab || latestTab.id !== currentTab.id) return;
                return openSaveDialog(
                  latestTab,
                  draftFor(latestTab),
                  true,
                  target,
                );
              },
            },
          ],
        });
      } else if (action === "add-header") {
        captureDraft();
        draft.headers.push({
          id: crypto.randomUUID(),
          enabled: true,
          key: "",
          value: "",
          description: "",
          source: "Manual",
        });
        updateDraftInStore(tab, ["headers"], true);
        announce(t("requests.editor.headers.added"));
        focusSelectorAfterRender(
          `[data-header-row="${draft.headers.length - 1}"] [data-header-field="key"]`,
        );
      } else if (action === "remove-header") {
        captureDraft();
        const removedIndex = Number(target.dataset.index);
        draft.headers.splice(removedIndex, 1);
        updateDraftInStore(tab, ["headers"], true);
        announce(t("requests.editor.headers.removed"));
        if (draft.headers.length > 0) {
          focusSelectorAfterRender(
            `[data-header-row="${Math.min(
              removedIndex,
              draft.headers.length - 1,
            )}"] [data-header-field="key"]`,
          );
        } else {
          focusSelectorAfterRender('[data-action="add-header"]');
        }
      } else if (action === "format-body" || action === "minify-body") {
        captureDraft();
        try {
          const parsed = JSON.parse(draft.body);
          draft.body =
            action === "format-body"
              ? JSON.stringify(parsed, null, 2)
              : JSON.stringify(parsed);
          const resolution = requestVariableResolution(tab, draft, bootstrap);
          reconcileAutomaticJSONHeader(
            tab,
            draft,
            resolution.resolve(draft.body),
          );
          updateDraftInStore(tab, ["body"], true);
          notify({
            message: t(
              action === "format-body"
                ? "requests.editor.body.formatted"
                : "requests.editor.body.minified",
            ),
            tone: FEEDBACK_TONE.SUCCESS,
          });
          focusSelectorAfterRender('[name="body"]');
        } catch {
          notify({
            message: t(
              action === "format-body"
                ? "requests.editor.body.invalidJSON"
                : "requests.editor.body.minifyFailed",
            ),
            tone: FEEDBACK_TONE.ERROR,
          });
        }
      } else if (action === "add-query") {
        captureDraft();
        draft.url = addURLQueryRow(draft.url, { key: "", value: "" });
        syncURLInputFromDraft(draft.url);
        updateDraftInStore(tab, ["url"], true);
        announce(t("requests.editor.query.added"));
        const newIndex = parseURLQuery(draft.url).at(-1)?.index;
        if (newIndex !== undefined) {
          focusSelectorAfterRender(
            `[data-query-row="${newIndex}"] [data-query-field="key"]`,
          );
        }
      } else if (action === "remove-query") {
        captureDraft();
        const removedIndex = Number(target.dataset.index);
        draft.url = removeURLQueryRow(
          draft.url,
          removedIndex,
        );
        syncURLInputFromDraft(draft.url);
        updateDraftInStore(tab, ["url"], true);
        announce(t("requests.editor.query.removed"));
        const remainingRows = parseURLQuery(draft.url);
        const nextRow =
          remainingRows.find((row) => row.index >= removedIndex) ??
          remainingRows.at(-1);
        if (nextRow) {
          focusSelectorAfterRender(
            `[data-query-row="${nextRow.index}"] [data-query-field="key"]`,
          );
        } else {
          focusSelectorAfterRender('[data-action="add-query"]');
        }
      } else if (action === "edit-url-variable") {
        const urlInput = root.querySelector<HTMLInputElement>('[name="url"]');
        const start = Number(target.dataset.urlVariableStart);
        const end = Number(target.dataset.urlVariableEnd);
        if (
          urlInput &&
          Number.isInteger(start) &&
          Number.isInteger(end) &&
          start >= 0 &&
          end >= start
        ) {
          urlInput.focus({ preventScroll: true });
          urlInput.setSelectionRange(start, end);
        }
      } else if (
        action === "create-missing-variable" &&
        target.dataset.key
      ) {
        captureDraft();
        const key = target.dataset.key;
        const variables = variablesFor(bootstrap);
        const existing = Object.hasOwn(variables.values, key);
        if (!existing) {
          newVariableDraft = {
            environmentID: variables.environmentID,
            key,
            value: "",
          };
        }
        workspaceStore.getState().updateTab(tab.id, {
          requestSection: "variables",
        });
        focusSelectorAfterRender(
          existing
            ? `[data-variable-row="${CSS.escape(key)}"] [data-variable-value]`
            : "[data-new-variable-value]",
        );
      } else if (action === "add-variable") {
        const keyInput =
          root.querySelector<HTMLInputElement>("[data-new-variable-key]");
        const key = keyInput?.value.trim() ?? "";
        const value =
          root.querySelector<HTMLInputElement>("[data-new-variable-value]")
            ?.value ?? "";
        if (!isValidRequestVariableName(key)) {
          keyInput?.setAttribute("aria-invalid", "true");
          notify({
            message: t("requests.editor.variables.invalidName"),
            tone: FEEDBACK_TONE.WARNING,
          });
          keyInput?.focus();
          return;
        }
        const variables = variablesFor(bootstrap);
        if (Object.hasOwn(variables.values, key)) {
          keyInput?.setAttribute("aria-invalid", "true");
          notify({
            message: t("requests.editor.variables.duplicate"),
            tone: FEEDBACK_TONE.WARNING,
          });
          keyInput?.focus();
          return;
        }
        newVariableDraft = {
          environmentID: variables.environmentID,
          key: "",
          value: "",
        };
        workspaceStore
          .getState()
          .setEnvironmentVariable(variables.environmentID, key, value);
        notify({
          message: t("requests.editor.variables.added", { key }),
          tone: FEEDBACK_TONE.SUCCESS,
        });
        focusSelectorAfterRender("[data-new-variable-key]");
      } else if (action === "remove-variable" && target.dataset.key) {
        const key = target.dataset.key;
        const keys = Object.keys(variablesFor(bootstrap).values);
        const removedIndex = keys.indexOf(key);
        const fallbackKey =
          keys[removedIndex + 1] ?? keys[removedIndex - 1];
        workspaceStore
          .getState()
          .removeEnvironmentVariable(
            variablesFor(bootstrap).environmentID,
            key,
          );
        notify(t("requests.editor.variables.overrideRemoved", { key }));
        focusSelectorAfterRender(
          `[data-variable-row="${CSS.escape(key)}"] [data-variable-value]`,
          ...(fallbackKey
            ? [
                `[data-variable-row="${CSS.escape(fallbackKey)}"] [data-variable-value]`,
              ]
            : []),
          "[data-new-variable-key]",
        );
      } else if (
        action === "toggle-variable-secret" &&
        target.dataset.key
      ) {
        const valueInput = target
          .closest<HTMLElement>("[data-variable-row]")
          ?.querySelector<HTMLInputElement>("[data-variable-value]");
        if (!valueInput) return;
        const revealed = valueInput.type === "password";
        valueInput.type = revealed ? "text" : "password";
        target.setAttribute("aria-pressed", String(revealed));
        const label = t(
          revealed
            ? "requests.editor.variables.hideSecret"
            : "requests.editor.variables.showSecret",
          { key: target.dataset.key },
        );
        target.setAttribute("aria-label", label);
        target.setAttribute("title", label);
        const showIcon = target.querySelector<HTMLElement>(
          '[data-secret-icon="show"]',
        );
        const hideIcon = target.querySelector<HTMLElement>(
          '[data-secret-icon="hide"]',
        );
        if (showIcon) showIcon.hidden = revealed;
        if (hideIcon) hideIcon.hidden = !revealed;
        valueInput.focus({ preventScroll: true });
      } else if (action === "copy-response" && tab.response) {
        void copyToClipboard(
          tab.response.body,
          t("requests.response.copied"),
        );
      } else if (action === "copy-raw-response" && tab.response) {
        void copyToClipboard(
          tab.response.rawBody,
          t("requests.response.copied"),
        );
      } else if (action === "copy-trace" && target.dataset.trace) {
        void copyToClipboard(
          target.dataset.trace,
          t("requests.response.traceCopied"),
        );
      }
    }
  });

  lifecycle.listen(root, "click", (event) => {
    const sectionTab = eventElement<HTMLElement>(
      event,
      "[data-request-section]",
    );
    const section = sectionTab?.dataset
      .requestSection as RequestTab["requestSection"] | undefined;
    const tab = activeTab();
    if (section && tab) {
      captureDraft();
      workspaceStore.getState().updateTab(tab.id, { requestSection: section });
      if (sectionTab?.id) focusElementAfterRender(sectionTab.id);
      return;
    }
    const responseTab = eventElement<HTMLElement>(
      event,
      "[data-response-section]",
    );
    const responseSection = responseTab?.dataset
      .responseSection as RequestTab["responseSection"] | undefined;
    if (responseSection && tab) {
      workspaceStore
        .getState()
        .updateTab(tab.id, { responseSection });
      if (responseTab?.id) focusElementAfterRender(responseTab.id);
    }
  });

  const clearTabDragState = () => {
    draggedTabID = undefined;
    for (const tab of root.querySelectorAll<HTMLElement>("[data-request-tab]")) {
      tab.classList.remove("dragging", "drag-target");
    }
  };

  lifecycle.listen(root, "dragstart", (event) => {
    const tabElement = eventElement<HTMLElement>(event, "[data-request-tab]");
    const tabID = tabElement?.dataset.requestTab;
    const tab = workspaceStore
      .getState()
      .tabs.find((candidate) => candidate.id === tabID);
    if (!tabElement || !tabID || !tab || tab.pinned || tab.running) {
      event.preventDefault();
      return;
    }
    draggedTabID = tabID;
    tabElement.classList.add("dragging");
    event.dataTransfer?.setData("text/plain", tabID);
    if (event.dataTransfer) event.dataTransfer.effectAllowed = "move";
  });

  lifecycle.listen(root, "dragover", (event) => {
    const target = eventElement<HTMLElement>(event, "[data-request-tab]");
    if (!draggedTabID || !target?.dataset.requestTab) return;
    event.preventDefault();
    if (event.dataTransfer) event.dataTransfer.dropEffect = "move";
    for (const tab of root.querySelectorAll<HTMLElement>("[data-request-tab]")) {
      tab.classList.toggle("drag-target", tab === target);
    }
  });

  lifecycle.listen(root, "drop", (event) => {
    const target = eventElement<HTMLElement>(event, "[data-request-tab]");
    const targetID = target?.dataset.requestTab;
    const sourceID =
      draggedTabID || event.dataTransfer?.getData("text/plain") || undefined;
    if (!sourceID || !targetID) return;
    event.preventDefault();
    captureDraft();
    flushPendingDrafts();
    workspaceStore.getState().reorderTab(sourceID, targetID);
    clearTabDragState();
    focusElementAfterRender(`request-tab-${sourceID}`);
  });
  lifecycle.listen(root, "dragend", clearTabDragState);

  lifecycle.listen(root, "pointerdown", (event) => {
    if (event.button !== 0) return;
    const separator = eventElement<HTMLElement>(
      event,
      "[data-response-resizer]",
    );
    if (!separator) return;
    const split = separator.closest<HTMLElement>(".request-response-split");
    if (!split) return;
    const placement =
      separator.dataset.responsePlacement === "horizontal"
        ? "horizontal"
        : "vertical";
    const bounds = split.getBoundingClientRect();
    const containerExtent =
      placement === "vertical" ? bounds.height : bounds.width;
    if (containerExtent <= 0) return;
    event.preventDefault();
    stopResponseResize();
    separator.focus({ preventScroll: true });
    responseResize = {
      placement,
      startCoordinate:
        placement === "vertical" ? event.clientY : event.clientX,
      startSize: clampResponseSize(workspaceStore.getState().responseSize),
      containerExtent,
    };
    document.body.classList.add(
      "response-resizing",
      placement === "vertical"
        ? "response-resizing-row"
        : "response-resizing-column",
    );
  });

  lifecycle.listen(window, "pointermove", (event) => {
    if (!responseResize) return;
    event.preventDefault();
    const coordinate =
      responseResize.placement === "vertical" ? event.clientY : event.clientX;
    applyResponseSize(
      responseSizeFromPointer(
        responseResize.startSize,
        responseResize.startCoordinate,
        coordinate,
        responseResize.containerExtent,
      ),
    );
  });
  lifecycle.listen(window, "pointerup", stopResponseResize);
  lifecycle.listen(window, "pointercancel", stopResponseResize);
  lifecycle.listen(window, "blur", stopResponseResize);

  lifecycle.listen(root, "keydown", (event) => {
    if (event.isComposing) return;
    const keyTarget = event.target;
    if (
      event.key === "Enter" &&
      !event.altKey &&
      !event.ctrlKey &&
      !event.metaKey &&
      !event.shiftKey &&
      keyTarget instanceof HTMLInputElement &&
      (keyTarget.hasAttribute("data-new-variable-key") ||
        keyTarget.hasAttribute("data-new-variable-value"))
    ) {
      event.preventDefault();
      root.querySelector<HTMLButtonElement>('[data-action="add-variable"]')
        ?.click();
      return;
    }

    const command = event.metaKey || event.ctrlKey;
    if (command && event.key === "Enter") {
      const tab = activeTab();
      if (!tab || tab.running) return;
      event.preventDefault();
      // Keep pointer and keyboard sends on the same form-submit path. Calling
      // sendRequest here as well as handling the browser's implicit submit can
      // dispatch twice when a fast bridge response clears `running` before the
      // default action is processed.
      root
        .querySelector<HTMLFormElement>("[data-request-form]")
        ?.requestSubmit();
      return;
    }

    const separator = eventElement<HTMLElement>(
      event,
      "[data-response-resizer]",
    );
    if (separator) {
      const placement =
        separator.dataset.responsePlacement === "horizontal"
          ? "horizontal"
          : "vertical";
      const nextSize = responseSizeFromKey(
        workspaceStore.getState().responseSize,
        placement,
        event.key,
      );
      if (nextSize === undefined) return;
      event.preventDefault();
      applyResponseSize(nextSize);
      return;
    }

    const requestTab = eventElement<HTMLButtonElement>(
      event,
      "[data-request-tab-button]",
    );
    if (requestTab) {
      const buttons = [
        ...root.querySelectorAll<HTMLButtonElement>(
          "[data-request-tab-button]",
        ),
      ];
      const currentIndex = buttons.indexOf(requestTab);
      const sourceID = requestTab.dataset.tabId;
      if (
        event.altKey &&
        event.shiftKey &&
        (event.key === "ArrowLeft" || event.key === "ArrowRight")
      ) {
        event.preventDefault();
        const source = workspaceStore
          .getState()
          .tabs.find((tab) => tab.id === sourceID);
        const targetIndex =
          currentIndex + (event.key === "ArrowLeft" ? -1 : 1);
        const targetID = buttons[targetIndex]?.dataset.tabId;
        if (source && !source.pinned && !source.running && sourceID && targetID) {
          captureDraft();
          flushPendingDrafts();
          workspaceStore.getState().reorderTab(sourceID, targetID);
          focusElementAfterRender(`request-tab-${sourceID}`);
        }
        return;
      }
      if (event.key === "Delete" && sourceID) {
        const source = workspaceStore
          .getState()
          .tabs.find((tab) => tab.id === sourceID);
        if (!source || source.pinned || source.running) return;
        event.preventDefault();
        void closeTab(sourceID, requestTab);
        return;
      }
      if (event.altKey || event.ctrlKey || event.metaKey) return;
      const nextIndex = horizontalTabIndexFromKey(
        currentIndex,
        buttons.length,
        event.key,
      );
      const targetID =
        nextIndex === undefined ? undefined : buttons[nextIndex]?.dataset.tabId;
      if (!targetID) return;
      event.preventDefault();
      captureDraft();
      flushPendingDrafts();
      workspaceStore.getState().setActiveTab(targetID);
      focusElementAfterRender(`request-tab-${targetID}`);
      return;
    }

    if (event.altKey || event.ctrlKey || event.metaKey || event.shiftKey) return;
    const requestSection = eventElement<HTMLButtonElement>(
      event,
      "[data-request-section]",
    );
    if (requestSection) {
      const tabs = [
        ...root.querySelectorAll<HTMLButtonElement>("[data-request-section]"),
      ];
      const nextIndex = horizontalTabIndexFromKey(
        tabs.indexOf(requestSection),
        tabs.length,
        event.key,
      );
      const target = nextIndex === undefined ? undefined : tabs[nextIndex];
      const section = target?.dataset
        .requestSection as RequestTab["requestSection"] | undefined;
      const tab = activeTab();
      if (!target || !section || !tab) return;
      event.preventDefault();
      captureDraft();
      workspaceStore.getState().updateTab(tab.id, { requestSection: section });
      focusElementAfterRender(target.id);
      return;
    }

    const responseSection = eventElement<HTMLButtonElement>(
      event,
      "[data-response-section]",
    );
    if (!responseSection) return;
    const tabs = [
      ...root.querySelectorAll<HTMLButtonElement>("[data-response-section]"),
    ];
    const nextIndex = horizontalTabIndexFromKey(
      tabs.indexOf(responseSection),
      tabs.length,
      event.key,
    );
    const target = nextIndex === undefined ? undefined : tabs[nextIndex];
    const section = target?.dataset
      .responseSection as RequestTab["responseSection"] | undefined;
    const tab = activeTab();
    if (!target || !section || !tab) return;
    event.preventDefault();
    workspaceStore.getState().updateTab(tab.id, { responseSection: section });
    focusElementAfterRender(target.id);
  });

  lifecycle.listen(root, "contextmenu", (event) => {
    const tabElement = eventElement<HTMLElement>(event, "[data-request-tab]");
    if (!tabElement?.dataset.requestTab) return;
    event.preventDefault();
    const tabID = tabElement.dataset.requestTab;
    const tab = workspaceStore
      .getState()
      .tabs.find((candidate) => candidate.id === tabID);
    if (!tab) return;
    const tabButton = tabElement.querySelector<HTMLButtonElement>(
      "[data-request-tab-button]",
    ) ?? undefined;
    const tabs = workspaceStore.getState().tabs;
    const tabIndex = tabs.findIndex((candidate) => candidate.id === tabID);
    const closable = (candidate: RequestTab) =>
      candidate.id !== tabID &&
      !candidate.pinned &&
      !candidate.dirty &&
      !candidate.running;
    const hasClosableOther = tabs.some(closable);
    const hasClosableRight = tabs.some(
      (candidate, index) => index > tabIndex && closable(candidate),
    );
    openMenu({
      point: { x: event.clientX, y: event.clientY },
      restoreFocus: tabButton,
      label: tab.name,
      entries: [
        {
          label: t("requests.tabs.rename"),
          disabled: tab.running,
          action: () => openRenameDialog(tab, tabButton),
        },
        {
          label: tab.pinned
            ? t("requests.tabs.unpin")
            : t("requests.tabs.pin"),
          icon: "pin",
          disabled: tab.running,
          action: () => {
            workspaceStore.getState().togglePin(tabID);
            focusElementAfterRender(`request-tab-${tabID}`);
          },
        },
        {
          label: t("requests.tabs.duplicate"),
          icon: "copy",
          shortcut: formatShortcut("Mod+D"),
          disabled: tab.running,
          action: () => {
            duplicateRequestTab(tabID);
          },
        },
        { kind: "separator" },
        {
          label: t("requests.tabs.closeOtherClean"),
          disabled: !hasClosableOther,
          action: () => {
            workspaceStore.getState().closeOtherTabs(tabID);
            focusElementAfterRender(`request-tab-${tabID}`);
          },
        },
        {
          label: t("requests.tabs.closeCleanRight"),
          disabled: !hasClosableRight,
          action: () => {
            workspaceStore.getState().closeTabsToRight(tabID);
            focusElementAfterRender(`request-tab-${tabID}`);
          },
        },
        {
          label: t("requests.tabs.close"),
          icon: "close",
          danger: true,
          disabled: tab.running || tab.pinned,
          action: () => closeTab(tabID, tabButton),
        },
      ],
    });
  });

  lifecycle.listen(window, "keydown", (event) => {
    if (event.defaultPrevented || event.isComposing) return;
    const command = event.metaKey || event.ctrlKey;
    if (!command) return;
    const key = event.key.toLowerCase();
    if (key !== "s" && key !== "d") return;
    if (key === "d" && (event.altKey || event.shiftKey)) return;
    const state = workspaceStore.getState();
    if (
      state.activeView !== "requests" ||
      document.querySelector(
        'dialog[open], [role="dialog"], [role="menu"]',
      )
    ) {
      return;
    }
    const tab = activeTab();
    if (!tab || tab.running) return;
    event.preventDefault();
    if (key === "d") {
      duplicateRequestTab(tab.id);
      return;
    }
    captureDraft();
    flushPendingDrafts();
    const currentTab = activeTab();
    if (currentTab?.id === tab.id) {
      const trigger =
        document.activeElement instanceof HTMLElement
          ? document.activeElement
          : undefined;
      void openSaveDialog(
        currentTab,
        draftFor(currentTab),
        false,
        trigger,
      );
    }
  });

  lifecycle.listen(window, "validex:close-active-tab", () => {
    if (document.querySelector('dialog[open], [role="dialog"]')) return;
    const state = workspaceStore.getState();
    if (state.activeView !== "requests" || !state.activeTabID) return;
    captureDraft();
    flushPendingDrafts();
    void closeTab(state.activeTabID);
  });

  lifecycle.listen(window, "pagehide", () => {
    captureDraft();
    flushPendingDrafts();
  });
  lifecycle.listen(document, "visibilitychange", () => {
    if (document.visibilityState !== "hidden") return;
    captureDraft();
    flushPendingDrafts();
  });

  lifecycle.add(
    workspaceStore.subscribe((state, previous) => {
      const remainingTabIDs = new Set(state.tabs.map((tab) => tab.id));
      for (const tab of previous.tabs) {
        if (!remainingTabIDs.has(tab.id)) retireRequestRuntime(tab.id);
      }
      if (rendering || suppressStoreRender > 0) return;
      const scope = requestRenderScope(state, previous);
      if (scope === "none") return;
      if (scope === "tabs" && renderTabsOnly()) return;
      render();
    }),
  );
  lifecycle.add(collectionLibraryStore.subscribe(() => render()));
  lifecycle.add(subscribeCollectionLibraryPersistence(() => render()));
  if (compactResponseMedia) {
    const updateResponsePlacement = () => {
      stopResponseResize();
      render();
    };
    compactResponseMedia.addEventListener("change", updateResponsePlacement);
    lifecycle.add(() =>
      compactResponseMedia.removeEventListener(
        "change",
        updateResponsePlacement,
      ),
    );
  }
  lifecycle.add(
    subscribeLocale(() => {
      captureDraft();
      importedNotice = "";
      render();
    }),
  );
  render();

  return {
    dispose() {
      captureDraft();
      flushPendingDrafts();
      disposed = true;
      if (queuedRenderTimer !== undefined) {
        window.clearTimeout(queuedRenderTimer);
        queuedRenderTimer = undefined;
      }
      if (submitGuardTimer !== undefined) {
        window.clearTimeout(submitGuardTimer);
        submitGuardTimer = undefined;
      }
      if (pointerReleaseTimer !== undefined) {
        window.clearTimeout(pointerReleaseTimer);
        pointerReleaseTimer = undefined;
      }
      lifecycle.dispose();
      root.replaceChildren();
    },
  };
}
