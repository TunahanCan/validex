import {
  Lifecycle,
  eventElement,
  html,
  setHTML,
  type Disposable,
  type TrustedHTMLFragment,
} from "../../core/dom.js";
import { applicationCommands } from "../../app/commands.js";
import {
  FEEDBACK_TONE,
  notify,
} from "../../core/feedback.js";
import { icon } from "../../core/icons.js";
import {
  confirmDialog,
  openMenu,
  presentDialog,
  type DialogHandle,
  type OpenMenuOptions,
  type OpenOverlay,
} from "../../core/overlays.js";
import {
  COLLECTION_NAME_LENGTH_LIMITS,
  SAVED_REQUEST_NAME_LENGTH_LIMITS,
  bySortOrder,
  folderPathKey,
  folderPathMatchesPrefix,
  type RequestCollection,
  type SavedRequest,
} from "../../features/collections/model.js";
import {
  parsePostmanCollection,
  serializePostmanCollection,
  type PostmanTransferWarning,
} from "../../features/collections/postmanTransfer.js";
import {
  getLocale,
  subscribeLocale,
  t,
} from "../../i18n/locale.js";
import { backend } from "../../lib/backend.js";
import {
  importedEndpointTabID,
  importedRequestURL,
} from "../../lib/openapi.js";
import type {
  BootstrapData,
  HTTPMethod,
  RequestTab,
} from "../../lib/types.js";
import {
  localizeUserError,
  userErrorTechnicalDetails,
} from "../../lib/userErrors.js";
import { localizedBootstrapEnvironmentName } from "../../lib/bootstrap.js";
import {
  allWorkspaceEnvironments,
  environmentVariablesForEntry,
  parseEnvironmentTransfer,
  serializeEnvironmentBundle,
  serializePostmanEnvironment,
} from "../../lib/environments.js";
import {
  collectionLibraryStore,
  listCollectionFolders,
} from "../../stores/collectionLibrary.js";
import {
  COLLECTION_LIBRARY_PERSISTENCE_PHASE,
  getCollectionLibraryPersistenceSnapshot,
  retryCollectionLibraryWrite,
  subscribeCollectionLibraryPersistence,
  waitForCollectionLibraryPersistence,
} from "../../stores/collectionLibraryStorage.js";
import {
  defaultEnvironmentColor,
  workspaceStore,
  type EnvironmentColor,
  type SidebarSection,
} from "../../stores/workspace.js";
import { copyText } from "../clipboard.js";
import {
  openEnvironmentsHelpModal,
  openWideEnvironmentModal,
} from "./sidebarEnvModal.js";
import {
  environmentsPanelMarkup,
  type EnvVarDraft,
} from "./sidebarEnvironments.js";
import { historyPanelMarkup } from "./sidebarHistory.js";
import {
  isVirtualListNavigationKey,
  virtualNavigationTarget,
  virtualWindowRange,
  type VirtualWindowRange,
} from "./sidebarVirtualization.js";
import { matchesSidebarSearch } from "./sidebarSearch.js";

const treeRowHeight = 33;
const apiOverscan = 10;

interface APINode {
  id: string;
  name: string;
  method: HTTPMethod;
  url: string;
  openApi?: RequestTab["openApi"];
}

type LibraryTreeNode =
  | {
      kind: "collection";
      id: string;
      collection: RequestCollection;
      requestCount: number;
    }
  | {
      kind: "folder";
      id: string;
      collectionId: string;
      folderPath: string[];
      name: string;
      depth: number;
      requestCount: number;
      expanded: boolean;
    }
  | {
      kind: "request";
      id: string;
      request: SavedRequest;
      depth: number;
    };

type LibraryEditTarget =
  | { kind: "collection"; id: string; name: string }
  | { kind: "request"; id: string; name: string };

type LibraryDeleteTarget =
  | {
      kind: "collection";
      id: string;
      name: string;
      requestCount: number;
    }
  | { kind: "request"; id: string; name: string };

function methodBadge(method: HTTPMethod): TrustedHTMLFragment {
  return html`
    <span
      class="method-badge method-${method.toLowerCase()} method-compact"
      aria-label="${t("common.httpMethod", { method })}"
    >
      ${method}
    </span>
  `;
}

function buildFolderTreeNodes(
  collectionId: string,
  requests: readonly SavedRequest[],
  explicitFolders: readonly (readonly string[])[],
  collapsedFolderKeys: ReadonlySet<string>,
  forceExpand: boolean,
): LibraryTreeNode[] {
  interface FolderBucket {
    key: string;
    path: string[];
    name: string;
    depth: number;
    folders: FolderBucket[];
    folderIndex: Map<string, FolderBucket>;
    requests: SavedRequest[];
    totalRequests: number;
  }

  const root: FolderBucket = {
    key: collectionId,
    path: [],
    name: "",
    depth: 0,
    folders: [],
    folderIndex: new Map(),
    requests: [],
    totalRequests: 0,
  };

  const ensureFolderPath = (path: readonly string[], incrementCount: boolean): FolderBucket => {
    let cursor = root;
    for (let i = 0; i < path.length; i += 1) {
      const seg = path[i];
      let next = cursor.folderIndex.get(seg);
      if (!next) {
        const nextPath = [...cursor.path, seg];
        next = {
          key: `${collectionId}::${folderPathKey(nextPath)}`,
          path: nextPath,
          name: seg,
          depth: i,
          folders: [],
          folderIndex: new Map(),
          requests: [],
          totalRequests: 0,
        };
        cursor.folderIndex.set(seg, next);
        cursor.folders.push(next);
      }
      if (incrementCount) {
        next.totalRequests += 1;
      }
      cursor = next;
    }
    return cursor;
  };

  for (const folder of explicitFolders) {
    if (folder.length > 0) {
      ensureFolderPath(folder, false);
    }
  }

  for (const request of requests) {
    const bucket = ensureFolderPath(request.folderPath ?? [], true);
    bucket.requests.push(request);
  }

  const output: LibraryTreeNode[] = [];
  const emit = (bucket: FolderBucket, requestDepth: number) => {
    for (const folder of bucket.folders) {
      const expanded = forceExpand || !collapsedFolderKeys.has(folder.key);
      output.push({
        kind: "folder",
        id: folder.key,
        collectionId,
        folderPath: folder.path,
        name: folder.name,
        depth: folder.depth,
        requestCount: folder.totalRequests,
        expanded,
      });
      if (expanded) {
        emit(folder, folder.depth + 1);
      }
    }
    for (const req of bucket.requests) {
      output.push({
        kind: "request",
        id: req.id,
        request: req,
        depth: requestDepth,
      });
    }
  };
  emit(root, 0);
  return output;
}

function visibleLibraryNodes(
  collections: readonly RequestCollection[],
  requests: readonly SavedRequest[],
  expandedCollectionIDs: readonly string[],
  collapsedFolderKeys: ReadonlySet<string>,
  query: string,
): LibraryTreeNode[] {
  const locale = getLocale();
  const hasQuery = query.trim().length > 0;
  const orderedRequests = [...requests].sort(bySortOrder);
  const requestsByCollection = new Map<string, SavedRequest[]>();
  for (const request of orderedRequests) {
    const grouped = requestsByCollection.get(request.collectionId);
    if (grouped) grouped.push(request);
    else requestsByCollection.set(request.collectionId, [request]);
  }

  return [...collections].sort(bySortOrder).flatMap<LibraryTreeNode>(
    (collection) => {
      const collectionRequests =
        requestsByCollection.get(collection.id) ?? [];
      const collectionMatches = matchesSidebarSearch(
        [collection.name],
        query,
        locale,
      );
      const matchingRequests = hasQuery
        ? collectionRequests.filter((request) =>
            matchesSidebarSearch(
              [request.name, request.method, request.url, ...(request.folderPath ?? [])],
              query,
              locale,
            ),
          )
        : collectionRequests;
      const matchingFolders = hasQuery
        ? (collection.folders ?? []).filter((folder) =>
            matchesSidebarSearch(folder, query, locale),
          )
        : (collection.folders ?? []);
      if (
        hasQuery &&
        !collectionMatches &&
        matchingRequests.length === 0 &&
        matchingFolders.length === 0
      ) {
        return [];
      }
      const isExpanded = expandedCollectionIDs.includes(collection.id);
      const displayedRequests = hasQuery
        ? collectionMatches
          ? collectionRequests
          : matchingRequests
        : isExpanded
          ? collectionRequests
          : [];
      const displayedFolders = hasQuery
        ? collectionMatches
          ? (collection.folders ?? [])
          : matchingFolders
        : isExpanded
          ? (collection.folders ?? [])
          : [];
      return [
        {
          kind: "collection",
          id: collection.id,
          collection,
          requestCount: collectionRequests.length,
        },
        ...(displayedRequests.length > 0 || displayedFolders.length > 0
          ? buildFolderTreeNodes(
              collection.id,
              displayedRequests,
              displayedFolders,
              collapsedFolderKeys,
              hasQuery,
            )
          : []),
      ];
    },
  );
}

/**
 * Mounts the dependency-free Collections / imported APIs sidebar.
 */
export function mountSidebar(
  root: HTMLElement,
  bootstrap: BootstrapData,
): Disposable {
  const lifecycle = new Lifecycle();
  let disposed = false;
  let rendering = false;
  let query = "";
  let collectionScrollTop = 0;
  let apiScrollTop = 0;
  let envScrollTop = 0;
  let historyScrollTop = 0;
  let apiViewportHeight = 0;
  let activeMenu: OpenOverlay | undefined;
  let activeDialog: DialogHandle | undefined;
  let collectionImportInFlight = false;
  const collectionExportsInFlight = new Set<string>();
  const collapsedFolderKeys = new Set<string>();
  const expandedEnvIds = new Set<string>();
  const revealedEnvSecrets = new Set<string>();
  const envDrafts = new Map<string, EnvVarDraft>();
  let suppressEnvStoreRender = false;
  let globalsExpanded = true;
  let dynamicExpanded = false;
  let creatingEnv = false;
  let creatingEnvColor: EnvironmentColor = "emerald";
  let creatingEnvColorTouched = false;
  let envSearch = "";
  let historySearch = "";
  let historyMethodFilter = "ALL";
  let apiResizeObserver: ResizeObserver | undefined;
  let renderedAPIList: HTMLElement | undefined;
  let renderedAPIRange: VirtualWindowRange | undefined;
  let renderedAPICount = -1;

  const persistence = () =>
    getCollectionLibraryPersistenceSnapshot();

  const section = (): SidebarSection =>
    workspaceStore.getState().sidebarSection;

  const readOnly = (): boolean =>
    persistence().error?.code === "collection_library_conflict";

  const apiNodes = (): APINode[] => {
    const importedSpec = workspaceStore.getState().latestImportedSpec;
    if (!importedSpec) return [];
    const locale = getLocale();
    return importedSpec.endpoints
      .filter((endpoint) =>
        matchesSidebarSearch(
          [
            endpoint.summary,
            endpoint.method,
            endpoint.path,
            ...endpoint.tags,
          ],
          query,
          locale,
        ),
      )
      .map((endpoint) => ({
        id: importedEndpointTabID(importedSpec.specId, endpoint.id),
        name: endpoint.summary || endpoint.path,
        method: endpoint.method,
        url: importedRequestURL(importedSpec.baseUrl, endpoint.path),
        openApi: {
          specId: importedSpec.specId,
          path: endpoint.path,
        },
      }));
  };

  const openAPINode = (nodeID: string): void => {
    const node = apiNodes().find((candidate) => candidate.id === nodeID);
    if (!node) return;
    workspaceStore.getState().openTab({
      id: node.id,
      name: node.name,
      method: node.method,
      url: node.url,
      openApi: node.openApi,
      dirty: false,
    });
  };

  const openSavedRequest = (requestID: string): void => {
    const workspace = workspaceStore.getState();
    const existing = workspace.tabs.find(
      (tab) => tab.savedRequestId === requestID,
    );
    if (existing) {
      workspace.setActiveTab(existing.id);
      return;
    }
    const snapshot = collectionLibraryStore
      .getState()
      .openRequestSnapshot(requestID);
    if (!snapshot) return;
    workspace.openTab({ ...snapshot, dirty: false });
  };

  const reconcileSavedRequestLinks = (): void => {
    if (!persistence().hydrated) return;
    workspaceStore.getState().reconcileSavedRequestLinks(
      collectionLibraryStore
        .getState()
        .requests.map(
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
        ),
    );
  };

  const apiRowsMarkup = (
    nodes: readonly APINode[],
  ): TrustedHTMLFragment => {
    const activeTabID = workspaceStore.getState().activeTabID;
    const range = virtualWindowRange({
      count: nodes.length,
      scrollTop: apiScrollTop,
      viewportHeight: apiViewportHeight,
      rowHeight: treeRowHeight,
      overscan: apiOverscan,
    });
    return html`
      ${nodes.slice(range.start, range.end).map(
        (node, offset) => {
          const active = node.id === activeTabID;
          return html`
          <button
            type="button"
            class="tree-row${active ? " active" : ""}"
            style="transform: translateY(${(range.start + offset) *
            treeRowHeight}px); padding-left: 10px"
            title="${node.url}"
            data-action="open-api"
            data-api-id="${node.id}"
            data-focus="api:${node.id}"
            data-state="${active ? "active" : "idle"}"
            aria-current="${active ? "page" : "false"}"
            aria-keyshortcuts="Shift+F10"
            aria-label="${t("sidebar.openEndpoint", {
              method: node.method,
              name: node.name,
              url: node.url,
            })}"
          >
            ${methodBadge(node.method)}
            <span class="tree-label">${node.name}</span>
          </button>
        `;
        },
      )}
    `;
  };

  const updateAPIRows = (focusNodeID?: string): void => {
    if (disposed) return;
    const list = root.querySelector<HTMLElement>("[data-api-list]");
    if (!list) return;
    const nodes = apiNodes();
    const range = virtualWindowRange({
      count: nodes.length,
      scrollTop: apiScrollTop,
      viewportHeight: apiViewportHeight,
      rowHeight: treeRowHeight,
      overscan: apiOverscan,
    });
    list.style.height = `${nodes.length * treeRowHeight}px`;
    const focusedNodeID =
      focusNodeID ??
      (document.activeElement instanceof HTMLElement &&
      list.contains(document.activeElement)
        ? document.activeElement.dataset.apiId
        : undefined);
    if (
      renderedAPIList !== list ||
      renderedAPICount !== nodes.length ||
      renderedAPIRange?.start !== range.start ||
      renderedAPIRange?.end !== range.end
    ) {
      setHTML(list, apiRowsMarkup(nodes));
      renderedAPIList = list;
      renderedAPICount = nodes.length;
      renderedAPIRange = range;
    }
    if (!focusedNodeID) return;
    [
      ...list.querySelectorAll<HTMLButtonElement>("[data-api-id]"),
    ]
      .find((candidate) => candidate.dataset.apiId === focusedNodeID)
      ?.focus({ preventScroll: true });
  };

  const navigateAPIRow = (
    nodeID: string,
    key: string,
  ): boolean => {
    if (!isVirtualListNavigationKey(key)) return false;
    const nodes = apiNodes();
    const currentIndex = nodes.findIndex(
      (candidate) => candidate.id === nodeID,
    );
    if (currentIndex < 0) return false;

    const scroll = root.querySelector<HTMLElement>(
      '[data-scroll-kind="apis"]',
    );
    if (scroll) {
      apiScrollTop = scroll.scrollTop;
      apiViewportHeight = scroll.clientHeight;
    }
    const target = virtualNavigationTarget({
      count: nodes.length,
      currentIndex,
      key,
      scrollTop: apiScrollTop,
      viewportHeight: apiViewportHeight,
      rowHeight: treeRowHeight,
      overscan: apiOverscan,
    });
    const targetNode =
      target === undefined ? undefined : nodes[target.index];
    if (!target || !targetNode) return false;

    apiScrollTop = target.scrollTop;
    if (scroll) {
      scroll.scrollTop = target.scrollTop;
      apiScrollTop = scroll.scrollTop;
    }
    updateAPIRows(targetNode.id);
    return true;
  };

  const apiBrowserMarkup = (): TrustedHTMLFragment => {
    const importedSpec = workspaceStore.getState().latestImportedSpec;
    const nodes = apiNodes();
    return html`
      ${importedSpec
        ? html`
            <div class="sidebar-source" title="${importedSpec.title}">
              <strong>
                ${importedSpec.title || t("sidebar.importedOpenAPI")}
              </strong>
              <span>
                ${t(
                  importedSpec.endpoints.length === 1
                    ? "sidebar.endpointCount.one"
                    : "sidebar.endpointCount.many",
                  { count: importedSpec.endpoints.length },
                )} · ${t("sidebar.openapiSessionOnly")}
              </span>
            </div>
          `
        : ""}
      ${(importedSpec?.endpoints.length ?? 0) > 0
        ? html`
            <div class="sidebar-toolbar">
              <label class="sidebar-search">
                ${icon("search", 14)}
                <input
                  type="search"
                  value="${query}"
                  data-sidebar-search
                  data-focus="sidebar-search"
                  placeholder="${t("sidebar.searchAPIs")}"
                  aria-label="${t("sidebar.searchAPIs")}"
                  autocomplete="off"
                  spellcheck="false"
                />
              </label>
            </div>
            ${query.trim()
              ? html`
                  <span
                    class="sr-only sidebar-search-summary"
                    role="status"
                    aria-live="polite"
                  >
                    ${t(
                      nodes.length === 1
                        ? "sidebar.searchResultCount.one"
                        : "sidebar.searchResultCount.many",
                      { count: nodes.length },
                    )}
                  </span>
                `
              : ""}
          `
        : ""}
      ${nodes.length === 0
        ? html`
            <div class="sidebar-empty">
              ${icon(query.trim() ? "search" : "protocols", 22)}
              <strong>
                ${query.trim()
                  ? t("sidebar.noAPISearchResult")
                  : importedSpec
                    ? t("sidebar.noAPIEndpoints")
                    : t("sidebar.noImportedOpenAPI")}
              </strong>
              <span>
                ${query.trim()
                  ? t("sidebar.tryDifferentSearch")
                  : importedSpec
                    ? t("sidebar.noAPIEndpointsHint")
                    : t("sidebar.importOpenAPIHint")}
              </span>
              ${query.trim()
                ? ""
                : html`
                    <button
                      type="button"
                      class="button button-primary button-sm sidebar-import-action"
                      data-action="import-openapi"
                      data-focus="import-openapi"
                    >
                      ${icon("import", 14)} ${t("chrome.importOpenAPI")}
                    </button>
                  `}
            </div>
          `
        : html`
            <div
              class="tree-scroll"
              role="region"
              aria-label="${t("sidebar.apis")}"
              data-scroll-kind="apis"
            >
              <div
                class="virtual-list"
                data-api-list
                style="height: ${nodes.length * treeRowHeight}px"
              >
                ${apiRowsMarkup(nodes)}
              </div>
            </div>
          `}
    `;
  };

  const collectionRowsMarkup = (
    nodes: readonly LibraryTreeNode[],
    expandedCollectionIDs: readonly string[],
  ): TrustedHTMLFragment => {
    const workspace = workspaceStore.getState();
    const activeTab = workspace.tabs.find(
      (tab) => tab.id === workspace.activeTabID,
    );
    return html`
    ${nodes.map((node, index) => {
      if (node.kind === "collection") {
        const expanded =
          query.trim().length > 0 ||
          expandedCollectionIDs.includes(node.collection.id);
        const requestCount = t(
          node.requestCount === 1
            ? "sidebar.collectionRequestCount.one"
            : "sidebar.collectionRequestCount.many",
          { count: node.requestCount },
        );
        return html`
          <div
            class="library-tree-row"
            style="transform: translateY(${index * treeRowHeight}px)"
            data-library-kind="collection"
            data-library-item-id="${node.collection.id}"
          >
            <button
              type="button"
              class="tree-row collection-row"
              data-action="toggle-collection"
              data-library-kind="collection"
              data-library-item-id="${node.collection.id}"
              data-focus="library:collection:${node.collection.id}"
              data-state="${expanded ? "expanded" : "collapsed"}"
              aria-expanded="${expanded ? "true" : "false"}"
              aria-keyshortcuts="Shift+F10"
              aria-label="${query.trim()
                ? node.collection.name
                : expanded
                  ? t("sidebar.collapseCollection", {
                      name: node.collection.name,
                      count: requestCount,
                    })
                  : t("sidebar.expandCollection", {
                      name: node.collection.name,
                      count: requestCount,
                    })}"
            >
              ${icon(
                "chevron-right",
                14,
                `tree-chevron${expanded ? " expanded" : ""}`,
              )}
              ${icon(expanded ? "folder-open" : "folder", 15)}
              <span class="tree-label">${node.collection.name}</span>
              <span class="collection-count">${node.requestCount}</span>
            </button>
            <button
              type="button"
              class="icon-button library-row-actions"
              data-action="library-menu"
              data-library-kind="collection"
              data-library-item-id="${node.collection.id}"
              data-request-count="${node.requestCount}"
              data-focus="menu:collection:${node.collection.id}"
              aria-haspopup="menu"
              aria-expanded="false"
              aria-label="${t("sidebar.moreActions", {
                name: node.collection.name,
              })}"
              title="${t("sidebar.moreActions", {
                name: node.collection.name,
              })}"
            >
              ${icon("more", 15)}
            </button>
          </div>
        `;
      }
      if (node.kind === "folder") {
        const serializedFolderPath = JSON.stringify(node.folderPath);
        return html`
          <div
            class="library-tree-row"
            style="transform: translateY(${index * treeRowHeight}px)"
            data-library-kind="folder"
            data-collection-id="${node.collectionId}"
            data-folder-path="${serializedFolderPath}"
            data-folder-key="${node.id}"
          >
            <button
              type="button"
              class="tree-row folder-row"
              style="padding-left: ${18 + node.depth * 14}px"
              data-action="toggle-folder"
              data-folder-key="${node.id}"
              data-focus="library:folder:${node.id}"
              data-state="${node.expanded ? "expanded" : "collapsed"}"
              aria-expanded="${node.expanded ? "true" : "false"}"
              title="${node.folderPath.join(" / ")}"
            >
              ${icon(
                "chevron-right",
                13,
                `tree-chevron${node.expanded ? " expanded" : ""}`,
              )}
              ${icon(node.expanded ? "folder-open" : "folder", 14)}
              <span class="tree-label">${node.name}</span>
              <span class="collection-count">${node.requestCount}</span>
            </button>
            <button
              type="button"
              class="icon-button library-row-actions"
              data-action="library-menu"
              data-library-kind="folder"
              data-collection-id="${node.collectionId}"
              data-folder-path="${serializedFolderPath}"
              data-request-count="${node.requestCount}"
              data-focus="menu:folder:${node.id}"
              aria-haspopup="menu"
              aria-expanded="false"
              aria-label="${t("sidebar.moreActions", {
                name: node.name,
              })}"
              title="${t("sidebar.moreActions", {
                name: node.name,
              })}"
            >
              ${icon("more", 15)}
            </button>
          </div>
        `;
      }
      const active = activeTab?.savedRequestId === node.request.id;
      return html`
        <div
          class="library-tree-row"
          style="transform: translateY(${index * treeRowHeight}px)"
          data-library-kind="request"
          data-library-item-id="${node.request.id}"
        >
          <button
            type="button"
            class="tree-row saved-request-row${active ? " active" : ""}"
            ${node.depth > 0 ? html`style="padding-left: ${26 + node.depth * 14}px"` : ""}
            title="${node.request.url || node.request.name}"
            data-action="open-saved-request"
            data-library-kind="request"
            data-library-item-id="${node.request.id}"
            data-focus="library:request:${node.request.id}"
            data-state="${active ? "active" : "idle"}"
            aria-current="${active ? "page" : "false"}"
            aria-keyshortcuts="Shift+F10"
            aria-label="${t("sidebar.openSavedRequest", {
              method: node.request.method,
              name: node.request.name,
              url: node.request.url,
            })}"
          >
            ${methodBadge(node.request.method)}
            <span class="tree-label">${node.request.name}</span>
          </button>
          <button
            type="button"
            class="icon-button library-row-actions"
            data-action="library-menu"
            data-library-kind="request"
            data-library-item-id="${node.request.id}"
            data-focus="menu:request:${node.request.id}"
            aria-haspopup="menu"
            aria-expanded="false"
            aria-label="${t("sidebar.moreActions", {
              name: node.request.name,
            })}"
            title="${t("sidebar.moreActions", {
              name: node.request.name,
            })}"
          >
            ${icon("more", 15)}
          </button>
        </div>
      `;
    })}
    `;
  };

  const collectionPanelMarkup = (): TrustedHTMLFragment => {
    const library = collectionLibraryStore.getState();
    const nodes = visibleLibraryNodes(
      library.collections,
      library.requests,
      library.expandedCollectionIds,
      collapsedFolderKeys,
      query,
    );
    const isReadOnly = readOnly();
    return html`
      <div class="sidebar-toolbar collection-toolbar${library.collections.length === 0
        ? " is-onboarding"
        : ""}">
        <label class="sidebar-search">
          ${icon("search", 14)}
          <input
            type="search"
            value="${query}"
            data-sidebar-search
            data-focus="sidebar-search"
            placeholder="${t("sidebar.searchRequests")}"
            aria-label="${t("sidebar.searchRequests")}"
            autocomplete="off"
            spellcheck="false"
          />
        </label>
        ${library.collections.length > 0
          ? html`
              <button
                type="button"
                class="icon-button collection-transfer-button"
                data-action="import-collection"
                data-focus="import-collection"
                aria-label="${t("sidebar.importCollection")}"
                aria-busy="${collectionImportInFlight ? "true" : "false"}"
                title="${isReadOnly
                  ? t("sidebar.readOnlyAction")
                  : t("sidebar.importCollectionDescription")}"
                ${isReadOnly || collectionImportInFlight ? "disabled" : ""}
              >
                ${icon(
                  collectionImportInFlight ? "spinner" : "import",
                  15,
                  collectionImportInFlight ? "spin" : "",
                )}
              </button>
              <button
                type="button"
                class="icon-button new-collection-button"
                data-action="new-collection"
                data-focus="new-collection"
                aria-label="${t("sidebar.newCollection")}"
                title="${isReadOnly
                  ? t("sidebar.readOnlyAction")
                  : t("sidebar.newCollection")}"
                ${isReadOnly ? "disabled" : ""}
              >
                ${icon("plus", 15)}
              </button>
            `
          : ""}
      </div>
      ${query.trim()
        ? html`
            <span
              class="sr-only sidebar-search-summary"
              role="status"
              aria-live="polite"
            >
              ${t(
                nodes.length === 1
                  ? "sidebar.searchResultCount.one"
                  : "sidebar.searchResultCount.many",
                { count: nodes.length },
              )}
            </span>
          `
        : ""}
      ${nodes.length === 0
        ? html`
            <div class="sidebar-empty">
              ${icon(query.trim() ? "search" : "folder", 22)}
              <strong>
                ${query.trim()
                  ? t("sidebar.noSearchResult")
                  : t("sidebar.noOpenRequest")}
              </strong>
              <span>
                ${query.trim()
                  ? t("sidebar.tryDifferentSearch")
                  : t("sidebar.createFirstRequestHint")}
              </span>
              ${query.trim()
                ? ""
                : html`
                    <button
                      type="button"
                      class="button button-primary button-sm"
                      data-action="new-collection"
                      data-focus="new-collection-empty"
                      title="${isReadOnly
                        ? t("sidebar.readOnlyAction")
                        : t("sidebar.newCollection")}"
                      ${isReadOnly ? "disabled" : ""}
                    >
                      ${icon("plus", 14)} ${t("sidebar.newCollection")}
                    </button>
                    <button
                      type="button"
                      class="button button-secondary button-sm"
                      data-action="import-collection"
                      data-focus="import-collection-empty"
                      title="${isReadOnly
                        ? t("sidebar.readOnlyAction")
                        : t("sidebar.importCollectionDescription")}"
                      ${isReadOnly || collectionImportInFlight
                        ? "disabled"
                        : ""}
                    >
                      ${icon("import", 14)}
                      ${t("sidebar.importCollection")}
                    </button>
                  `}
            </div>
          `
        : html`
            <div
              class="tree-scroll"
              role="region"
              aria-label="${t("sidebar.requests")}"
              data-scroll-kind="requests"
            >
              <div
                class="virtual-list"
                style="height: ${nodes.length * treeRowHeight}px"
              >
                ${collectionRowsMarkup(
                  nodes,
                  library.expandedCollectionIds,
                )}
              </div>
            </div>
          `}
    `;
  };

  const storageNoticeMarkup = (): TrustedHTMLFragment => {
    const snapshot = persistence();
    if (
      snapshot.phase !== COLLECTION_LIBRARY_PERSISTENCE_PHASE.ERROR ||
      !snapshot.hydrated
    ) {
      return html``;
    }
    const conflict =
      snapshot.error?.code === "collection_library_conflict";
    const storageError = snapshot.error
      ? localizeUserError(snapshot.error, t)
      : undefined;
    const technical = snapshot.error
      ? userErrorTechnicalDetails(snapshot.error)
      : undefined;
    return html`
      <div class="library-storage-notice" role="alert">
        ${icon("warning", 15)}
        <span>
          ${conflict
            ? t("sidebar.libraryConflict")
            : t("sidebar.libraryWriteFailed")}
          ${storageError?.message
            ? html`<small>${storageError.message}</small>`
            : ""}
          ${storageError?.hint
            ? html`<small>${storageError.hint}</small>`
            : ""}
          ${technical
            ? html`
                <details>
                  <summary>${t("common.technicalDetails")}</summary>
                  <code>${technical}</code>
                </details>
              `
            : ""}
        </span>
        ${conflict
          ? ""
          : html`
              <button
                type="button"
                class="button button-secondary button-sm"
                data-action="retry-storage"
              >
                ${icon("refresh", 13)} ${t("sidebar.retryStorage")}
              </button>
            `}
      </div>
    `;
  };

  const loadingMarkup = (): TrustedHTMLFragment => {
    const snapshot = persistence();
    const failed =
      snapshot.phase === COLLECTION_LIBRARY_PERSISTENCE_PHASE.ERROR;
    return html`
      <div
        class="sidebar-empty library-loading-state"
        role="${failed ? "alert" : "status"}"
        aria-live="${failed ? "assertive" : "polite"}"
        aria-busy="${snapshot.phase ===
        COLLECTION_LIBRARY_PERSISTENCE_PHASE.LOADING
          ? "true"
          : "false"}"
      >
        ${icon(failed ? "warning" : "spinner", 22, failed ? "" : "spin")}
        <strong>
          ${failed
            ? snapshot.error?.code ===
              "collection_library_newer_version"
              ? t("sidebar.libraryUpgradeRequired")
              : t("sidebar.libraryLoadFailed")
            : t("sidebar.libraryLoading")}
        </strong>
        ${failed
          ? html`
              <button
                type="button"
                class="button button-secondary button-sm"
                data-action="retry-storage"
              >
                ${icon("refresh", 13)} ${t("sidebar.retryStorage")}
              </button>
            `
          : ""}
      </div>
    `;
  };

  const sidebarMarkup = (): TrustedHTMLFragment => {
    const workspace = workspaceStore.getState();
    const library = collectionLibraryStore.getState();
    const snapshot = persistence();
    const activeSection = workspace.sidebarSection;
    const endpointCount =
      workspace.latestImportedSpec?.endpoints.length ?? 0;
    const environmentCount = allWorkspaceEnvironments(
      bootstrap,
      workspace,
    ).filter((env) => env.id !== "none").length;
    const historyCount = (workspace.requestHistory ?? []).length;
    return html`
      <aside class="sidebar" aria-label="${t("sidebar.navigation")}">
        <nav class="sidebar-sections" aria-label="${t("sidebar.sections")}">
          <button
            type="button"
            class="sidebar-section${activeSection === "requests"
              ? " active"
              : ""}"
            data-action="select-section"
            data-section="requests"
            data-focus="section:requests"
            data-state="${activeSection === "requests"
              ? "active"
              : "inactive"}"
            aria-current="${activeSection === "requests" ? "page" : "false"}"
          >
            ${icon("folder", 14)}
            <span>${t("sidebar.requests")}</span>
            <span class="section-count">${library.requests.length}</span>
          </button>
          <button
            type="button"
            class="sidebar-section${activeSection === "environments"
              ? " active"
              : ""}"
            data-action="select-section"
            data-section="environments"
            data-focus="section:environments"
            data-state="${activeSection === "environments"
              ? "active"
              : "inactive"}"
            aria-current="${activeSection === "environments"
              ? "page"
              : "false"}"
          >
            ${icon("globe", 14)}
            <span>${t("sidebar.environments")}</span>
            <span class="section-count">${environmentCount}</span>
          </button>
          <button
            type="button"
            class="sidebar-section${activeSection === "history"
              ? " active"
              : ""}"
            data-action="select-section"
            data-section="history"
            data-focus="section:history"
            data-state="${activeSection === "history"
              ? "active"
              : "inactive"}"
            aria-current="${activeSection === "history" ? "page" : "false"}"
          >
            ${icon("history", 14)}
            <span>${t("sidebar.history")}</span>
            <span class="section-count">${historyCount}</span>
          </button>
          <button
            type="button"
            class="sidebar-section${activeSection === "apis"
              ? " active"
              : ""}"
            data-action="select-section"
            data-section="apis"
            data-focus="section:apis"
            data-state="${activeSection === "apis"
              ? "active"
              : "inactive"}"
            aria-current="${activeSection === "apis" ? "page" : "false"}"
          >
            ${icon("protocols", 14)}
            <span>${t("sidebar.apis")}</span>
            <span class="section-count">${endpointCount}</span>
          </button>
        </nav>
        ${activeSection === "requests"
          ? html`
              ${storageNoticeMarkup()}
              ${snapshot.hydrated
                ? collectionPanelMarkup()
                : loadingMarkup()}
            `
          : activeSection === "environments"
            ? environmentsPanelMarkup(bootstrap, workspace, {
                expandedEnvIds,
                globalsExpanded,
                dynamicExpanded,
                creatingEnv,
                creatingEnvColor,
                revealedSecrets: revealedEnvSecrets,
                drafts: envDrafts,
                search: envSearch,
              })
            : activeSection === "history"
              ? historyPanelMarkup(workspace.requestHistory ?? [], {
                  search: historySearch,
                  methodFilter: historyMethodFilter,
                })
              : apiBrowserMarkup()}
      </aside>
    `;
  };

  const observeAPIScroll = (): void => {
    apiResizeObserver?.disconnect();
    apiResizeObserver = undefined;
    const scroll = root.querySelector<HTMLElement>(
      '[data-scroll-kind="apis"]',
    );
    if (!scroll) return;
    scroll.scrollTop = apiScrollTop;
    apiViewportHeight = scroll.clientHeight;
    updateAPIRows();
    if (typeof ResizeObserver === "undefined") return;
    apiResizeObserver = new ResizeObserver(() => {
      if (disposed || !scroll.isConnected) return;
      apiViewportHeight = scroll.clientHeight;
      updateAPIRows();
    });
    apiResizeObserver.observe(scroll);
  };

  const render = (): void => {
    if (disposed || rendering) return;
    rendering = true;
    activeMenu?.dispose();
    activeMenu = undefined;
    const currentScroll = root.querySelector<HTMLElement>(
      "[data-scroll-kind]",
    );
    if (currentScroll?.dataset.scrollKind === "requests") {
      collectionScrollTop = currentScroll.scrollTop;
    } else if (currentScroll?.dataset.scrollKind === "apis") {
      apiScrollTop = currentScroll.scrollTop;
      apiViewportHeight = currentScroll.clientHeight;
    } else if (currentScroll?.dataset.scrollKind === "environments") {
      envScrollTop = currentScroll.scrollTop;
    } else if (currentScroll?.dataset.scrollKind === "history") {
      historyScrollTop = currentScroll.scrollTop;
    }
    const focused =
      document.activeElement instanceof HTMLElement &&
      root.contains(document.activeElement)
        ? document.activeElement
        : undefined;
    const focusKey = focused?.dataset.focus;
    const selection =
      focused instanceof HTMLInputElement &&
      ["text", "search"].includes(focused.type)
        ? {
            start: focused.selectionStart,
            end: focused.selectionEnd,
            direction: focused.selectionDirection,
          }
        : undefined;
    try {
      setHTML(root, sidebarMarkup());
      const activeSection = section();
      const nextScroll = root.querySelector<HTMLElement>(
        `[data-scroll-kind="${activeSection}"]`,
      );
      if (nextScroll) {
        nextScroll.scrollTop =
          activeSection === "requests"
            ? collectionScrollTop
            : activeSection === "environments"
              ? envScrollTop
              : activeSection === "history"
                ? historyScrollTop
                : apiScrollTop;
      }
      observeAPIScroll();
      if (focusKey) {
        const replacement = [
          ...root.querySelectorAll<HTMLElement>("[data-focus]"),
        ].find((element) => element.dataset.focus === focusKey);
        if (replacement && !replacement.matches(":disabled")) {
          replacement.focus({ preventScroll: true });
          if (
            selection &&
            replacement instanceof HTMLInputElement
          ) {
            replacement.setSelectionRange(
              selection.start,
              selection.end,
              selection.direction ?? undefined,
            );
          }
        } else {
          root
            .querySelector<HTMLElement>(
              `[data-focus="section:${activeSection}"]`,
            )
            ?.focus({ preventScroll: true });
        }
      }
    } finally {
      rendering = false;
    }
  };

  const showMenu = (options: OpenMenuOptions): OpenOverlay => {
    activeMenu?.dispose();
    activeMenu = openMenu(options);
    return activeMenu;
  };

  const focusLibraryItemAfterRender = (
    kind: "collection" | "request",
    id: string,
  ): void => {
    const focusKey = `library:${kind}:${id}`;
    window.requestAnimationFrame(() => {
      if (disposed) return;
      const target = [
        ...root.querySelectorAll<HTMLElement>("[data-focus]"),
      ].find((element) => element.dataset.focus === focusKey);
      (target ??
        root.querySelector<HTMLElement>('[data-focus="section:requests"]'))
        ?.focus({ preventScroll: true });
    });
  };

  const trackDialog = (
    dialog: DialogHandle,
    trigger?: HTMLElement,
  ): DialogHandle => {
    activeDialog?.dispose();
    activeDialog = dialog;
    void dialog.closed.then(() => {
      if (activeDialog === dialog) activeDialog = undefined;
      if (
        !disposed &&
        (!trigger || !trigger.isConnected)
      ) {
        root
          .querySelector<HTMLInputElement>("[data-sidebar-search]")
          ?.focus();
      }
    });
    return dialog;
  };

  const openCreateCollectionDialog = (
    trigger?: HTMLElement,
  ): void => {
    if (readOnly()) return;
    const dialog = trackDialog(
      presentDialog(
        html`
          <form data-create-collection-form>
            <div class="dialog-header collection-dialog-header">
              <span class="dialog-icon" aria-hidden="true">
                ${icon("plus", 17)}
              </span>
              <div>
                <h2>${t("sidebar.newCollection")}</h2>
              </div>
            </div>
            <label class="dialog-field">
              ${t("sidebar.collectionName")}
              <input
                name="collectionName"
                maxlength="${COLLECTION_NAME_LENGTH_LIMITS[1]}"
                placeholder="${t("sidebar.collectionNamePlaceholder")}"
              />
            </label>
            <div class="dialog-actions">
              <button
                type="button"
                class="button button-secondary button-md"
                data-dialog-close="cancel"
              >
                ${t("sidebar.cancel")}
              </button>
              <button
                type="submit"
                class="button button-primary button-md"
                data-create-submit
                disabled
              >
                ${t("sidebar.createCollection")}
              </button>
            </div>
          </form>
        `,
        {
          className: "library-dialog",
          trigger,
          initialFocus: '[name="collectionName"]',
        },
      ),
      trigger,
    );
    const form = dialog.element.querySelector<HTMLFormElement>(
      "[data-create-collection-form]",
    );
    const input = form?.elements.namedItem("collectionName");
    const submit = form?.querySelector<HTMLButtonElement>(
      "[data-create-submit]",
    );
    if (
      !form ||
      !(input instanceof HTMLInputElement) ||
      !submit
    ) {
      dialog.close("cancel");
      return;
    }
    input.addEventListener("input", () => {
      submit.disabled = !input.value.trim();
    });
    form.addEventListener("submit", (event) => {
      event.preventDefault();
      if (readOnly()) {
        dialog.close("conflict");
        return;
      }
      if (
        collectionLibraryStore
          .getState()
          .createCollection(input.value)
      ) {
        dialog.close("create");
      }
    });
  };

  const openRenameDialog = (
    target: LibraryEditTarget,
    trigger?: HTMLElement,
  ): void => {
    if (readOnly()) return;
    const isCollection = target.kind === "collection";
    const dialog = trackDialog(
      presentDialog(
        html`
          <form data-rename-library-form>
            <div class="dialog-header">
              <div>
                <h2>
                  ${isCollection
                    ? t("sidebar.renameCollection")
                    : t("sidebar.renameRequest")}
                </h2>
              </div>
            </div>
            <label class="dialog-field">
              ${isCollection
                ? t("sidebar.collectionName")
                : t("requests.workbench.requestName")}
              <input
                name="libraryName"
                value="${target.name}"
                maxlength="${isCollection
                  ? COLLECTION_NAME_LENGTH_LIMITS[1]
                  : SAVED_REQUEST_NAME_LENGTH_LIMITS[1]}"
              />
            </label>
            <div class="dialog-actions">
              <button
                type="button"
                class="button button-secondary button-md"
                data-dialog-close="cancel"
              >
                ${t("sidebar.cancel")}
              </button>
              <button
                type="submit"
                class="button button-primary button-md"
                data-rename-submit
              >
                ${t("sidebar.saveName")}
              </button>
            </div>
          </form>
        `,
        {
          className: "library-dialog",
          trigger,
          initialFocus: '[name="libraryName"]',
        },
      ),
      trigger,
    );
    const form = dialog.element.querySelector<HTMLFormElement>(
      "[data-rename-library-form]",
    );
    const input = form?.elements.namedItem("libraryName");
    const submit = form?.querySelector<HTMLButtonElement>(
      "[data-rename-submit]",
    );
    if (
      !form ||
      !(input instanceof HTMLInputElement) ||
      !submit
    ) {
      dialog.close("cancel");
      return;
    }
    input.select();
    input.addEventListener("input", () => {
      submit.disabled = !input.value.trim();
    });
    form.addEventListener("submit", (event) => {
      event.preventDefault();
      if (readOnly()) {
        dialog.close("conflict");
        return;
      }
      const library = collectionLibraryStore.getState();
      const renamed =
        target.kind === "collection"
          ? library.renameCollection(target.id, input.value)
          : library.renameRequest(target.id, input.value);
      if (renamed) dialog.close("rename");
    });
  };

  const openDeleteDialog = async (
    target: LibraryDeleteTarget,
    trigger?: HTMLElement,
  ): Promise<void> => {
    if (readOnly()) return;
    const isCollection = target.kind === "collection";
    const dialog = trackDialog(
      presentDialog(
        html`
          <div class="dialog-header">
            <div>
              <h2>
                ${isCollection
                  ? t("sidebar.deleteCollectionTitle")
                  : t("sidebar.deleteRequestTitle")}
              </h2>
              <p>
                ${isCollection
                  ? t("sidebar.deleteCollectionDescription", {
                      name: target.name,
                      count: target.requestCount,
                    })
                  : t("sidebar.deleteRequestDescription", {
                      name: target.name,
                    })}
              </p>
            </div>
          </div>
          <div class="dialog-actions">
            <button
              type="button"
              class="button button-secondary button-md"
              data-dialog-close="cancel"
              data-cancel-delete
            >
              ${t("sidebar.cancel")}
            </button>
            <button
              type="button"
              class="button button-danger button-md"
              data-dialog-close="delete"
              data-confirm-delete
            >
              ${icon("trash", 14)} ${t("sidebar.confirmDelete")}
            </button>
          </div>
        `,
        {
          className: "library-dialog",
          trigger,
          initialFocus: "[data-cancel-delete]",
        },
      ),
      trigger,
    );
    const result = await dialog.closed;
    if (disposed || result !== "delete" || readOnly()) return;
    const library = collectionLibraryStore.getState();
    if (target.kind === "collection") {
      library.deleteCollection(target.id);
    } else {
      library.deleteRequest(target.id);
    }
    window.requestAnimationFrame(() => {
      root.querySelector<HTMLInputElement>("[data-sidebar-search]")?.focus();
    });
  };

  const openCreateFolderDialog = (
    collectionID: string,
    parentPath: readonly string[],
    trigger: HTMLElement,
  ): void => {
    if (readOnly()) return;
    const library = collectionLibraryStore.getState();
    const collection = library.collections.find((c) => c.id === collectionID);
    if (!collection) return;
    const parentLabel =
      parentPath.length > 0
        ? `${collection.name} / ${parentPath.join(" / ")}`
        : collection.name;
    const isSubfolder = parentPath.length > 0;
    const dialog = trackDialog(
      presentDialog(
        html`
          <form
            class="library-dialog"
            data-create-folder-form
            aria-labelledby="create-folder-title"
          >
            <div class="dialog-header">
              <div>
                <h2 id="create-folder-title">
                  ${t(
                    isSubfolder
                      ? "sidebar.folder.createSubfolderTitle"
                      : "sidebar.folder.createTitle",
                  )}
                </h2>
                <p>
                  ${t("sidebar.folder.createDescription", {
                    parent: parentLabel,
                  })}
                </p>
              </div>
              <button
                type="button"
                class="icon-button"
                data-dialog-close="cancel"
                aria-label="${t("sidebar.cancel")}"
                title="${t("sidebar.cancel")}"
              >
                ${icon("close", 16)}
              </button>
            </div>
            <label>
              <span>${t("sidebar.folder.nameLabel")}</span>
              <input
                name="folderName"
                required
                maxlength="120"
                placeholder="${t("sidebar.folder.namePlaceholder")}"
                autocomplete="off"
              />
            </label>
            <div class="dialog-actions">
              <button
                type="button"
                class="button secondary"
                data-dialog-close="cancel"
              >
                ${t("sidebar.cancel")}
              </button>
              <button type="submit" class="button primary">
                ${t("sidebar.folder.createConfirm")}
              </button>
            </div>
          </form>
        `,
        { trigger, initialFocus: '[name="folderName"]' },
      ),
    );
    const form = dialog.element.querySelector<HTMLFormElement>(
      "[data-create-folder-form]",
    );
    form?.addEventListener("submit", (event) => {
      event.preventDefault();
      const input = form.querySelector<HTMLInputElement>('[name="folderName"]');
      const rawName = input?.value.trim() ?? "";
      if (!rawName) return;
      const created = collectionLibraryStore
        .getState()
        .createFolder(collectionID, parentPath, rawName);
      if (!created) return;
      // Ensure parent folders stay expanded so the newly created subfolder is immediately visible.
      for (let depth = 1; depth <= created.length; depth += 1) {
        collapsedFolderKeys.delete(
          `${collectionID}::${folderPathKey(created.slice(0, depth))}`,
        );
      }
      dialog.close("create");
      notify({
        message: t("sidebar.folder.created", { path: created.join(" / ") }),
        tone: FEEDBACK_TONE.SUCCESS,
      });
    });
  };

  const openRenameFolderDialog = (
    collectionID: string,
    folderPath: readonly string[],
    trigger: HTMLElement,
  ): void => {
    if (readOnly() || folderPath.length === 0) return;
    const currentName = folderPath[folderPath.length - 1] ?? "";
    const dialog = trackDialog(
      presentDialog(
        html`
          <form
            class="library-dialog"
            data-rename-folder-form
            aria-labelledby="rename-folder-title"
          >
            <div class="dialog-header">
              <div>
                <h2 id="rename-folder-title">
                  ${t("sidebar.folder.renameTitle")}
                </h2>
              </div>
              <button
                type="button"
                class="icon-button"
                data-dialog-close="cancel"
                aria-label="${t("sidebar.cancel")}"
                title="${t("sidebar.cancel")}"
              >
                ${icon("close", 16)}
              </button>
            </div>
            <label>
              <span>${t("sidebar.folder.nameLabel")}</span>
              <input
                name="folderName"
                required
                maxlength="${COLLECTION_NAME_LENGTH_LIMITS[1]}"
                value="${currentName}"
                autocomplete="off"
              />
            </label>
            <div class="dialog-actions">
              <button
                type="button"
                class="button secondary"
                data-dialog-close="cancel"
              >
                ${t("sidebar.cancel")}
              </button>
              <button type="submit" class="button primary">
                ${t("sidebar.folder.renameConfirm")}
              </button>
            </div>
          </form>
        `,
        { trigger, initialFocus: '[name="folderName"]' },
      ),
    );
    const form = dialog.element.querySelector<HTMLFormElement>(
      "[data-rename-folder-form]",
    );
    form?.addEventListener("submit", (event) => {
      event.preventDefault();
      const input = form.querySelector<HTMLInputElement>('[name="folderName"]');
      const nextName = input?.value.trim() ?? "";
      if (!nextName) return;
      const renamed = collectionLibraryStore
        .getState()
        .renameFolder(collectionID, folderPath, nextName);
      if (!renamed) return;
      dialog.close("rename");
      notify({
        message: t("sidebar.folder.renamed", {
          name: renamed[renamed.length - 1] ?? nextName,
        }),
        tone: FEEDBACK_TONE.SUCCESS,
      });
    });
  };

  const openDeleteFolderDialog = (
    collectionID: string,
    folderPath: readonly string[],
    trigger: HTMLElement,
  ): void => {
    if (readOnly() || folderPath.length === 0) return;
    const library = collectionLibraryStore.getState();
    const nestedRequests = library.requests.filter(
      (req) =>
        req.collectionId === collectionID &&
        folderPathMatchesPrefix(req.folderPath, folderPath),
    ).length;
    const folderLabel = folderPath.join(" / ");
    void confirmDialog({
      title: t("sidebar.folder.deleteTitle"),
      message:
        nestedRequests > 0
          ? t("sidebar.folder.deleteWithRequestsMessage", {
              name: folderLabel,
              count: nestedRequests,
            })
          : t("sidebar.folder.deleteEmptyMessage", {
              name: folderLabel,
            }),
      confirmLabel: t("sidebar.delete"),
      cancelLabel: t("sidebar.cancel"),
      danger: true,
      trigger,
    }).then((confirmed) => {
      if (!confirmed) return;
      if (collectionLibraryStore.getState().deleteFolder(collectionID, folderPath)) {
        notify({
          message: t("sidebar.folder.deleted", { name: folderLabel }),
          tone: FEEDBACK_TONE.INFO,
        });
      }
    });
  };

  const openFolderMenu = (
    collectionID: string,
    folderPath: readonly string[],
    trigger: HTMLElement,
    point?: { x: number; y: number },
  ): void => {
    if (folderPath.length === 0) return;
    const folderName = folderPath[folderPath.length - 1] ?? "";
    showMenu({
      anchor: point ? undefined : trigger,
      point,
      restoreFocus: trigger,
      label: t("sidebar.moreActions", { name: folderName }),
      entries: [
        {
          label: t("sidebar.folder.newSubfolder"),
          icon: "folder",
          disabled: readOnly(),
          action: () =>
            openCreateFolderDialog(collectionID, folderPath, trigger),
        },
        {
          label: t("sidebar.folder.newRequestHere"),
          icon: "plus",
          disabled: readOnly(),
          action: () =>
            applicationCommands.openRequestDraft({
              name: t("requests.untitled"),
              url: "",
              collectionId: collectionID,
              folderPath: [...folderPath],
            }),
        },
        {
          label: t("sidebar.rename"),
          icon: "settings",
          disabled: readOnly(),
          action: () =>
            openRenameFolderDialog(collectionID, folderPath, trigger),
        },
        { kind: "separator" },
        {
          label: t("sidebar.delete"),
          icon: "trash",
          danger: true,
          disabled: readOnly(),
          action: () =>
            openDeleteFolderDialog(collectionID, folderPath, trigger),
        },
      ],
    });
  };

  const openMoveMenu = (
    requestID: string,
    anchor: HTMLElement,
  ): void => {
    const library = collectionLibraryStore.getState();
    const request = library.requests.find(
      (candidate) => candidate.id === requestID,
    );
    if (!request || readOnly()) return;
    const currentFolderKey = folderPathKey(request.folderPath ?? []);
    const entries: Array<{
      label: string;
      icon: "folder";
      action: () => void;
    }> = [];
    for (const collection of [...library.collections].sort(bySortOrder)) {
      const isCurrentRoot =
        collection.id === request.collectionId &&
        currentFolderKey === folderPathKey([]);
      if (!isCurrentRoot) {
        entries.push({
          label: collection.name,
          icon: "folder",
          action: () => {
            collectionLibraryStore
              .getState()
              .moveRequest(request.id, collection.id, []);
          },
        });
      }
      const folders = listCollectionFolders(
        library.collections,
        library.requests,
        collection.id,
      );
      for (const folder of folders) {
        const isSameTarget =
          collection.id === request.collectionId &&
          currentFolderKey === folderPathKey(folder);
        if (isSameTarget) continue;
        entries.push({
          label: `${collection.name} / ${folder.join(" / ")}`,
          icon: "folder",
          action: () => {
            collectionLibraryStore
              .getState()
              .moveRequest(request.id, collection.id, folder);
          },
        });
      }
    }
    if (entries.length === 0) return;
    showMenu({
      anchor,
      restoreFocus: anchor,
      label: t("sidebar.moveTo"),
      entries,
    });
  };

  const collectionWarningText = (
    code: PostmanTransferWarning["code"],
  ): string => {
    switch (code) {
      case "folder_hierarchy_flattened":
        return t("sidebar.collectionImportWarning.folderHierarchy");
      case "scripts_ignored":
        return t("sidebar.collectionImportWarning.scripts");
      case "variables_ignored":
        return t("sidebar.collectionImportWarning.variables");
      case "auth_ignored":
        return t("sidebar.collectionImportWarning.auth");
      case "body_ignored":
        return t("sidebar.collectionImportWarning.body");
      case "examples_ignored":
        return t("sidebar.collectionImportWarning.examples");
      case "request_ignored":
        return t("sidebar.collectionImportWarning.request");
      case "transport_ignored":
        return t("sidebar.collectionImportWarning.transport");
    }
  };

  const confirmCollectionImport = async (
    parsed: ReturnType<typeof parsePostmanCollection>,
    trigger?: HTMLElement,
  ): Promise<boolean> => {
    const collection = parsed.batch.collections[0];
    const requestCount = collection?.requests.length ?? 0;
    const warningCount = parsed.warnings.reduce(
      (total, warning) => total + warning.count,
      0,
    );
    const dialog = trackDialog(
      presentDialog(
        html`
          <div class="dialog-header collection-import-preview-header">
            <span class="dialog-icon" aria-hidden="true">
              ${icon("import", 17)}
            </span>
            <div>
              <h2>${t("sidebar.collectionImportPreview.title")}</h2>
              <p>
                ${t("sidebar.collectionImportPreview.description", {
                  name: collection?.name ?? t("sidebar.importedCollection"),
                })}
              </p>
            </div>
          </div>
          <div class="collection-import-preview-summary">
            <div>
              <span>${t("sidebar.collectionImportPreview.collection")}</span>
              <strong>${collection?.name ?? t("sidebar.importedCollection")}</strong>
            </div>
            <div>
              <span>${t("sidebar.collectionImportPreview.requests")}</span>
              <strong>${requestCount}</strong>
            </div>
            <div>
              <span>${t("sidebar.collectionImportPreview.warnings")}</span>
              <strong>${warningCount}</strong>
            </div>
          </div>
          ${parsed.warnings.length > 0
            ? html`
                <section
                  class="collection-import-warning-report"
                  aria-labelledby="collection-import-warning-title"
                >
                  <h3 id="collection-import-warning-title">
                    ${icon("warning", 15)}
                    ${t("sidebar.collectionImportPreview.reviewWarnings")}
                  </h3>
                  <p>${t("sidebar.collectionImportPreview.warningHint")}</p>
                  <ul>
                    ${parsed.warnings.map(
                      (warning) => html`
                        <li>
                          <strong aria-label="${t(
                            warning.count === 1
                              ? "sidebar.collectionImportWarnings.one"
                              : "sidebar.collectionImportWarnings.many",
                            { count: warning.count },
                          )}">${warning.count}×</strong>
                          <span>${collectionWarningText(warning.code)}</span>
                        </li>
                      `,
                    )}
                  </ul>
                </section>
              `
            : html`
                <p class="collection-import-compatible">
                  ${icon("check", 15)}
                  ${t("sidebar.collectionImportPreview.compatible")}
                </p>
              `}
          <div class="dialog-actions">
            <button
              type="button"
              class="button button-secondary button-md"
              data-dialog-close="cancel"
              data-import-preview-cancel
            >
              ${t("sidebar.cancel")}
            </button>
            <button
              type="button"
              class="button button-primary button-md"
              data-dialog-close="import"
              data-import-preview-confirm
            >
              ${icon("import", 14)}
              ${t("sidebar.collectionImportPreview.confirm")}
            </button>
          </div>
        `,
        {
          className: "library-dialog collection-import-preview-dialog",
          trigger,
          initialFocus: parsed.warnings.length > 0
            ? "[data-import-preview-cancel]"
            : "[data-import-preview-confirm]",
          describedBy: parsed.warnings.length > 0
            ? "collection-import-warning-title"
            : undefined,
        },
      ),
      trigger,
    );
    const result = await dialog.closed;
    return !disposed && result === "import";
  };

  const importCollection = async (trigger?: HTMLElement): Promise<void> => {
    if (readOnly() || collectionImportInFlight) return;
    collectionImportInFlight = true;
    render();
    try {
      const selected = await backend.importCollectionFile();
      if (selected.canceled) return;
      if (selected.error) {
        const error = localizeUserError(selected.error, t);
        notify({
          message: `${t("sidebar.collectionImportFailed")} ${
            error.message
          }`,
          tone: FEEDBACK_TONE.ERROR,
        });
        return;
      }
      const parsed = parsePostmanCollection(selected.data);
      if (!(await confirmCollectionImport(parsed, trigger))) return;
      const summary = collectionLibraryStore
        .getState()
        .importCollections(parsed.batch);
      if (!summary) {
        throw new Error(t("sidebar.collectionImportFailed"));
      }
      const persisted = await waitForCollectionLibraryPersistence();
      if (!persisted) {
        notify({
          message: t("sidebar.collectionImportFailed"),
          tone: FEEDBACK_TONE.ERROR,
        });
        return;
      }
      const importedMessage = t(
        summary.requestCount === 1
          ? "sidebar.collectionImported.one"
          : "sidebar.collectionImported.many",
        { count: summary.requestCount },
      );
      const notices: string[] = [];
      if (parsed.warnings.length > 0) {
        const warningCount = parsed.warnings.reduce(
          (total, warning) => total + warning.count,
          0,
        );
        notices.push(
          t(
            warningCount === 1
              ? "sidebar.collectionImportWarnings.one"
              : "sidebar.collectionImportWarnings.many",
            { count: warningCount },
          ),
        );
        console.warn(
          "Postman collection import warnings",
          parsed.warnings,
        );
      }
      if (summary.sanitizedSecretCount > 0) {
        notices.push(
          t(
            summary.sanitizedSecretCount === 1
              ? "sidebar.collectionImportSecrets.one"
              : "sidebar.collectionImportSecrets.many",
            { count: summary.sanitizedSecretCount },
          ),
        );
      }
      if (notices.length > 0) {
        notify({
          message: `${importedMessage} ${notices.join(" ")}`,
          tone: FEEDBACK_TONE.WARNING,
          durationMs: 7_000,
        });
      } else {
        notify({
          message: importedMessage,
          tone: FEEDBACK_TONE.SUCCESS,
        });
      }
    } catch (error) {
      notify({
        message: `${t("sidebar.collectionImportFailed")} ${
          error instanceof Error ? error.message : String(error)
        }`,
        tone: FEEDBACK_TONE.ERROR,
        durationMs: 7_000,
      });
    } finally {
      collectionImportInFlight = false;
      render();
    }
  };

  const exportCollection = async (
    collectionID: string,
  ): Promise<void> => {
    if (collectionExportsInFlight.has(collectionID)) return;
    const library = collectionLibraryStore.getState();
    const collection = library.collections.find(
      (candidate) => candidate.id === collectionID,
    );
    if (!collection) return;
    const requests = library.requests
      .filter((request) => request.collectionId === collection.id)
      .sort(bySortOrder);
    collectionExportsInFlight.add(collectionID);
    try {
      const data = serializePostmanCollection(collection, requests);
      const result = await backend.exportCollectionFile({
        suggestedName: `${collection.name}.postman_collection.json`,
        data,
      });
      if (result.canceled) return;
      if (result.exported) {
        if (result.error) {
          console.warn(
            "Collection export completed with a durability warning",
            result.error,
          );
          notify({
            message: t("sidebar.collectionExportedWithWarning", {
              name: collection.name,
            }),
            tone: FEEDBACK_TONE.WARNING,
            durationMs: 7_000,
          });
        } else {
          notify({
            message: t("sidebar.collectionExported", {
              name: collection.name,
            }),
            tone: FEEDBACK_TONE.SUCCESS,
          });
        }
        return;
      }
      const error = result.error
        ? localizeUserError(result.error, t)
        : undefined;
      notify({
        message: `${t("sidebar.collectionExportFailed")} ${
          error?.message ?? ""
        }`.trim(),
        tone: FEEDBACK_TONE.ERROR,
      });
    } catch (error) {
      notify({
        message: `${t("sidebar.collectionExportFailed")} ${
          error instanceof Error ? error.message : String(error)
        }`,
        tone: FEEDBACK_TONE.ERROR,
        durationMs: 7_000,
      });
    } finally {
      collectionExportsInFlight.delete(collectionID);
    }
  };

  const openCollectionMenu = (
    collectionID: string,
    trigger: HTMLElement,
    point?: { x: number; y: number },
  ): void => {
    const library = collectionLibraryStore.getState();
    const collection = library.collections.find(
      (candidate) => candidate.id === collectionID,
    );
    if (!collection) return;
    const requestCount = library.requests.filter(
      (request) => request.collectionId === collection.id,
    ).length;
    const target: LibraryEditTarget = {
      kind: "collection",
      id: collection.id,
      name: collection.name,
    };
    showMenu({
      anchor: point ? undefined : trigger,
      point,
      restoreFocus: trigger,
      label: t("sidebar.moreActions", { name: collection.name }),
      entries: [
        {
          label: t("sidebar.newRequestInCollection"),
          icon: "plus",
          disabled: readOnly(),
          action: () =>
            applicationCommands.openRequestDraft({
              name: t("requests.untitled"),
              url: "",
              collectionId: collection.id,
            }),
        },
        {
          label: t("sidebar.folder.newFolder"),
          icon: "folder",
          disabled: readOnly(),
          action: () => openCreateFolderDialog(collection.id, [], trigger),
        },
        {
          label: t("sidebar.rename"),
          icon: "settings",
          disabled: readOnly(),
          action: () => openRenameDialog(target, trigger),
        },
        {
          label: t("sidebar.exportCollection"),
          icon: "export",
          disabled: collectionExportsInFlight.has(collection.id),
          action: () => {
            void exportCollection(collection.id);
          },
        },
        {
          label: t("sidebar.duplicate"),
          icon: "copy",
          disabled: readOnly(),
          action: () => {
            const duplicateID = collectionLibraryStore
              .getState()
              .duplicateCollection(
                collection.id,
                t("sidebar.copySuffix"),
              );
            if (duplicateID) {
              focusLibraryItemAfterRender("collection", collection.id);
            }
          },
        },
        { kind: "separator" },
        {
          label: t("sidebar.delete"),
          icon: "trash",
          danger: true,
          disabled: readOnly(),
          action: () =>
            openDeleteDialog(
              {
                ...target,
                requestCount,
              },
              trigger,
            ),
        },
      ],
    });
  };

  const openRequestMenu = (
    requestID: string,
    trigger: HTMLElement,
    point?: { x: number; y: number },
  ): void => {
    const library = collectionLibraryStore.getState();
    const request = library.requests.find(
      (candidate) => candidate.id === requestID,
    );
    if (!request) return;
    const hasFoldersAnywhere = library.collections.some(
      (c) =>
        listCollectionFolders(library.collections, library.requests, c.id)
          .length > 0,
    );
    const moveAvailable =
      library.collections.length > 1 || hasFoldersAnywhere;
    const target: LibraryEditTarget = {
      kind: "request",
      id: request.id,
      name: request.name,
    };
    showMenu({
      anchor: point ? undefined : trigger,
      point,
      restoreFocus: trigger,
      label: t("sidebar.moreActions", { name: request.name }),
      entries: [
        {
          label: t("sidebar.openRequest"),
          icon: "request",
          action: () => openSavedRequest(request.id),
        },
        {
          label: t("sidebar.rename"),
          icon: "settings",
          disabled: readOnly(),
          action: () => openRenameDialog(target, trigger),
        },
        ...(moveAvailable
          ? [
              {
                label: t("sidebar.moveTo"),
                icon: "folder" as const,
                disabled: readOnly(),
                action: () => openMoveMenu(request.id, trigger),
              },
            ]
          : []),
        {
          label: t("sidebar.duplicate"),
          icon: "copy",
          disabled: readOnly(),
          action: () => {
            const duplicateID = collectionLibraryStore
              .getState()
              .duplicateRequest(
                request.id,
                t("sidebar.copySuffix"),
              );
            if (duplicateID) {
              focusLibraryItemAfterRender("request", request.id);
            }
          },
        },
        { kind: "separator" as const },
        {
          label: t("sidebar.delete"),
          icon: "trash",
          danger: true,
          disabled: readOnly(),
          action: () =>
            openDeleteDialog(
              {
                kind: "request",
                id: request.id,
                name: request.name,
              },
              trigger,
            ),
        },
      ],
    });
  };

  const openAPIMenu = (
    nodeID: string,
    trigger: HTMLElement,
    point?: { x: number; y: number },
  ): void => {
    const node = apiNodes().find(
      (candidate) => candidate.id === nodeID,
    );
    if (!node) return;
    showMenu({
      anchor: point ? undefined : trigger,
      point,
      restoreFocus: trigger,
      label: node.name,
      entries: [
        {
          label: t("sidebar.openRequest"),
          icon: "request",
          action: () => openAPINode(node.id),
        },
      ],
    });
  };

  const retryStorage = (): void => {
    if (persistence().operation === "write") {
      void retryCollectionLibraryWrite();
      return;
    }
    void collectionLibraryStore.persist.rehydrate();
  };

  const downloadJSONFile = (filename: string, content: string): void => {
    const blob = new Blob([content], { type: "application/json" });
    const url = URL.createObjectURL(blob);
    const link = document.createElement("a");
    link.href = url;
    link.download = filename;
    document.body.appendChild(link);
    link.click();
    link.remove();
    window.setTimeout(() => URL.revokeObjectURL(url), 1000);
  };

  const triggerImportEnvironments = (): void => {
    const input = document.createElement("input");
    input.type = "file";
    input.accept = ".json,.env,.properties,.txt,application/json,text/plain";
    input.addEventListener("change", () => {
      const file = input.files?.[0];
      if (!file) return;
      void file.text().then((raw) => {
        if (disposed) return;
        const parsed = parseEnvironmentTransfer(raw, file.name);
        if (!parsed) {
          notify(t("sidebar.env.importFailed"), FEEDBACK_TONE.ERROR);
          return;
        }
        const imported = workspaceStore.getState().importEnvironments(parsed);
        for (const env of imported.environments) {
          expandedEnvIds.add(env.id);
        }
        if (imported.globalsCount > 0) {
          globalsExpanded = true;
        }
        notify(
          t("sidebar.env.imported", {
            count: imported.environments.length,
            globals: imported.globalsCount,
          }),
          FEEDBACK_TONE.SUCCESS,
        );
      });
    });
    input.click();
  };

  const readEnvDraftFromDOM = (scope: string): EnvVarDraft | undefined => {
    const form = root.querySelector<HTMLFormElement>(
      `[data-env-add-var-form="${CSS.escape(scope)}"]`,
    );
    if (form) {
      const key =
        form.querySelector<HTMLInputElement>('input[name="key"]')?.value ?? "";
      const value =
        form.querySelector<HTMLInputElement>('input[name="value"]')?.value ??
        "";
      return { key, value };
    }
    return envDrafts.get(scope);
  };

  const commitEnvDraft = (scope: string): boolean => {
    const draft = readEnvDraftFromDOM(scope);
    const key = draft?.key.trim() ?? "";
    const value = draft?.value ?? "";
    if (!key) return false;
    envDrafts.delete(scope);
    if (scope === "__globals__") {
      workspaceStore.getState().setGlobalVariable(key, value);
    } else {
      workspaceStore.getState().setEnvironmentVariable(scope, key, value);
    }
    return true;
  };

  const flushAllEnvDrafts = (): void => {
    const scopes = new Set<string>(envDrafts.keys());
    for (const form of root.querySelectorAll<HTMLFormElement>(
      "[data-env-add-var-form]",
    )) {
      const scope = form.dataset.envAddVarForm;
      if (scope) scopes.add(scope);
    }
    for (const scope of scopes) {
      commitEnvDraft(scope);
    }
  };

  const openRenameEnvironmentDialog = (
    envID: string,
    trigger: HTMLElement,
  ): void => {
    flushAllEnvDrafts();
    const env = workspaceStore
      .getState()
      .customEnvironments.find((candidate) => candidate.id === envID);
    if (!env) return;
    const dialog = trackDialog(
      presentDialog(
        html`
          <form data-env-rename-form>
            <div class="dialog-header">
              <div>
                <h2>${t("sidebar.env.renameTitle")}</h2>
              </div>
            </div>
            <label class="dialog-field">
              ${t("sidebar.env.renameLabel")}
              <input
                type="text"
                name="envName"
                value="${env.name}"
                maxlength="80"
                autocomplete="off"
                spellcheck="false"
                required
              />
            </label>
            <div class="dialog-actions">
              <button
                type="button"
                class="button button-secondary button-md"
                data-dialog-close="cancel"
              >
                ${t("sidebar.env.cancel")}
              </button>
              <button
                type="submit"
                class="button button-primary button-md"
                data-env-rename-submit
              >
                ${t("sidebar.env.save")}
              </button>
            </div>
          </form>
        `,
        {
          className: "library-dialog",
          trigger,
          initialFocus: '[name="envName"]',
        },
      ),
      trigger,
    );
    const form = dialog.element.querySelector<HTMLFormElement>(
      "[data-env-rename-form]",
    );
    const input = form?.elements.namedItem("envName");
    const submit = form?.querySelector<HTMLButtonElement>(
      "[data-env-rename-submit]",
    );
    if (!form || !(input instanceof HTMLInputElement) || !submit) return;
    const syncSubmit = () => {
      submit.disabled = input.value.trim().length === 0;
    };
    syncSubmit();
    window.requestAnimationFrame(() => {
      if (input.isConnected) input.select();
    });
    input.addEventListener("input", syncSubmit);
    form.addEventListener("submit", (event) => {
      event.preventDefault();
      const nextName = input.value.trim();
      if (!nextName) return;
      workspaceStore.getState().renameEnvironment(envID, nextName);
      notify(
        t("sidebar.env.renamed", { name: nextName }),
        FEEDBACK_TONE.SUCCESS,
      );
      dialog.close("confirm");
    });
  };

  const openDeleteEnvironmentDialog = async (
    envID: string,
    trigger: HTMLElement,
  ): Promise<void> => {
    flushAllEnvDrafts();
    const env = workspaceStore
      .getState()
      .customEnvironments.find((candidate) => candidate.id === envID);
    if (!env) return;
    const confirmed = await confirmDialog({
      title: t("sidebar.env.deleteConfirmTitle"),
      description: t("sidebar.env.deleteConfirmMessage", { name: env.name }),
      confirmLabel: t("sidebar.env.confirmDelete"),
      cancelLabel: t("sidebar.env.cancel"),
      danger: true,
      trigger,
    });
    if (!confirmed || disposed) return;
    workspaceStore.getState().deleteEnvironment(envID);
    expandedEnvIds.delete(envID);
    envDrafts.delete(envID);
    notify(t("sidebar.env.deleted", { name: env.name }), FEEDBACK_TONE.SUCCESS);
  };

  const openHistoryEntry = (historyID: string): void => {
    const entry = workspaceStore
      .getState()
      .requestHistory.find((candidate) => candidate.id === historyID);
    if (!entry) return;
    applicationCommands.openRequestDraft({
      name: entry.name || entry.url,
      method: entry.method,
      url: entry.url,
      headers: entry.headers.map((header) => ({
        ...header,
        id: header.id || crypto.randomUUID(),
      })),
      body: entry.body,
      insecureSkipVerify: entry.insecureSkipVerify,
      literalValues: entry.literalValues,
    });
  };

  const saveHistoryEntryToCollection = (historyID: string): void => {
    const entry = workspaceStore
      .getState()
      .requestHistory.find((candidate) => candidate.id === historyID);
    if (!entry) return;
    const library = collectionLibraryStore.getState();
    let targetCollection = library.collections[0];
    if (!targetCollection) {
      const created = library.createCollection(t("sidebar.history"));
      if ("error" in created) {
        notify(created.error.message, FEEDBACK_TONE.ERROR);
        return;
      }
      targetCollection = created.collection;
    }
    const saved = library.upsertRequest({
      collectionId: targetCollection.id,
      name: entry.name || entry.url || `${entry.method} request`,
      method: entry.method,
      url: entry.url,
      headers: entry.headers,
      body: entry.body,
      insecureSkipVerify: entry.insecureSkipVerify,
      literalValues: entry.literalValues,
    });
    if ("error" in saved) {
      notify(saved.error.message, FEEDBACK_TONE.ERROR);
      return;
    }
    notify(
      t("sidebar.history.savedToCollection", {
        collection: targetCollection.name,
      }),
      FEEDBACK_TONE.SUCCESS,
    );
  };

  lifecycle.listen(root, "input", (event) => {
    const input = event.target;
    if (!(input instanceof HTMLInputElement)) return;
    if (input.hasAttribute("data-sidebar-search")) {
      query = input.value;
      if (section() === "apis") apiScrollTop = 0;
      render();
      return;
    }
    if (input.hasAttribute("data-history-search")) {
      historySearch = input.value;
      historyScrollTop = 0;
      render();
      return;
    }
    if (input.hasAttribute("data-env-search")) {
      envSearch = input.value;
      envScrollTop = 0;
      render();
      return;
    }
    const draftScope = input.dataset.envDraftScope;
    const draftField = input.dataset.envDraftField;
    if (draftScope && (draftField === "key" || draftField === "value")) {
      const existing = envDrafts.get(draftScope) ?? { key: "", value: "" };
      const next: EnvVarDraft = {
        ...existing,
        [draftField]: input.value,
      };
      if (next.key || next.value) {
        envDrafts.set(draftScope, next);
      } else {
        envDrafts.delete(draftScope);
      }
      return;
    }
    const editScope = input.dataset.envVarEditScope;
    const editKey = input.dataset.envVarEditKey;
    if (editScope && editKey) {
      suppressEnvStoreRender = true;
      try {
        if (editScope === "__globals__") {
          workspaceStore.getState().setGlobalVariable(editKey, input.value);
        } else {
          workspaceStore
            .getState()
            .setEnvironmentVariable(editScope, editKey, input.value);
        }
      } finally {
        suppressEnvStoreRender = false;
      }
      if (input.type !== "password") {
        input.title = input.value;
      }
    }
  });

  lifecycle.listen(root, "change", (event) => {
    const input = event.target;
    if (!(input instanceof HTMLInputElement)) return;
    const keyScope = input.dataset.envVarKeyEditScope;
    const oldKey = input.dataset.envVarKeyEditOld;
    if (keyScope && oldKey) {
      const nextKey = input.value.trim();
      if (!nextKey || nextKey === oldKey) {
        input.value = oldKey;
        return;
      }
      if (keyScope === "__globals__") {
        workspaceStore.getState().renameGlobalVariable(oldKey, nextKey);
      } else {
        workspaceStore
          .getState()
          .renameEnvironmentVariable(keyScope, oldKey, nextKey);
      }
      return;
    }
    const scope = input.dataset.envVarEditScope;
    const key = input.dataset.envVarEditKey;
    if (!scope || !key) return;
    if (scope === "__globals__") {
      workspaceStore.getState().setGlobalVariable(key, input.value);
    } else {
      workspaceStore.getState().setEnvironmentVariable(scope, key, input.value);
    }
  });

  lifecycle.listen(root, "focusout", (event) => {
    const target = event.target;
    if (!(target instanceof HTMLInputElement)) return;
    const form = target.closest<HTMLFormElement>("[data-env-add-var-form]");
    const scope = form?.dataset.envAddVarForm;
    if (!form || !scope) return;
    const nextFocused = (event as FocusEvent).relatedTarget;
    if (nextFocused instanceof Node && form.contains(nextFocused)) {
      return;
    }
    commitEnvDraft(scope);
  });

  lifecycle.listen(root, "submit", (event) => {
    const form = event.target;
    if (!(form instanceof HTMLFormElement)) return;
    if (form.hasAttribute("data-env-create-form")) {
      event.preventDefault();
      flushAllEnvDrafts();
      const input = form.querySelector<HTMLInputElement>('input[name="name"]');
      const name = input?.value.trim() ?? "";
      if (!name) return;
      const color = creatingEnvColorTouched
        ? creatingEnvColor
        : defaultEnvironmentColor(name);
      const created = workspaceStore
        .getState()
        .createEnvironment(name, {}, color);
      expandedEnvIds.add(created.id);
      creatingEnv = false;
      creatingEnvColorTouched = false;
      notify(t("sidebar.env.created", { name: created.name }), FEEDBACK_TONE.SUCCESS);
      render();
      return;
    }
    const addScope = form.dataset.envAddVarForm;
    if (addScope) {
      event.preventDefault();
      const keyInput = form.querySelector<HTMLInputElement>('input[name="key"]');
      const committed = commitEnvDraft(addScope);
      if (!committed) {
        keyInput?.focus();
        return;
      }
      window.requestAnimationFrame(() => {
        root
          .querySelector<HTMLInputElement>(
            `[data-env-add-var-form="${CSS.escape(addScope)}"] input[name="key"]`,
          )
          ?.focus({ preventScroll: true });
      });
    }
  });

  lifecycle.listen(root, "click", (event) => {
    const target =
      event.target instanceof Element
        ? event.target.closest<HTMLElement>("[data-action]")
        : null;
    if (!target || !root.contains(target)) return;
    if (target instanceof HTMLButtonElement && target.disabled) return;
    switch (target.dataset.action) {
      case "select-section": {
        flushAllEnvDrafts();
        const next = target.dataset.section as
          | SidebarSection
          | undefined;
        if (!next) return;
        query = "";
        collectionScrollTop = 0;
        apiScrollTop = 0;
        workspaceStore.getState().setSidebarSection(next);
        break;
      }
      case "new-collection":
        openCreateCollectionDialog(target);
        break;
      case "import-collection":
        void importCollection(target);
        break;
      case "toggle-collection": {
        const collectionID = target.dataset.libraryItemId;
        if (!collectionID) return;
        const library = collectionLibraryStore.getState();
        if (
          query.trim() &&
          !library.expandedCollectionIds.includes(collectionID)
        ) {
          library.toggleCollection(collectionID);
        }
        if (query.trim()) {
          query = "";
          render();
        } else {
          library.toggleCollection(collectionID);
        }
        break;
      }
      case "toggle-folder": {
        const folderKey = target.dataset.folderKey;
        if (!folderKey) return;
        if (collapsedFolderKeys.has(folderKey)) {
          collapsedFolderKeys.delete(folderKey);
        } else {
          collapsedFolderKeys.add(folderKey);
        }
        render();
        break;
      }
      case "open-saved-request":
        if (target.dataset.libraryItemId) {
          openSavedRequest(target.dataset.libraryItemId);
        }
        break;
      case "library-menu":
        if (
          target.dataset.libraryKind === "collection" &&
          target.dataset.libraryItemId
        ) {
          openCollectionMenu(
            target.dataset.libraryItemId,
            target,
          );
        } else if (
          target.dataset.libraryKind === "folder" &&
          target.dataset.collectionId &&
          target.dataset.folderPath
        ) {
          try {
            const parsed = JSON.parse(target.dataset.folderPath) as string[];
            openFolderMenu(target.dataset.collectionId, parsed, target);
          } catch {
            // Ignore malformed folder path metadata.
          }
        } else if (
          target.dataset.libraryKind === "request" &&
          target.dataset.libraryItemId
        ) {
          openRequestMenu(target.dataset.libraryItemId, target);
        }
        break;
      case "open-api":
        if (target.dataset.apiId) openAPINode(target.dataset.apiId);
        break;
      case "import-openapi":
        window.dispatchEvent(new CustomEvent("validex:import-openapi"));
        break;
      case "retry-storage":
        retryStorage();
        break;
      case "start-create-env":
        creatingEnv = true;
        creatingEnvColor = "emerald";
        creatingEnvColorTouched = false;
        render();
        window.requestAnimationFrame(() => {
          root
            .querySelector<HTMLInputElement>('[data-focus="env:create-input"]')
            ?.focus({ preventScroll: true });
        });
        break;
      case "cancel-create-env":
        creatingEnv = false;
        creatingEnvColorTouched = false;
        render();
        break;
      case "pick-create-env-color": {
        const color = target.dataset.color as EnvironmentColor | undefined;
        if (color) {
          const currentName =
            root.querySelector<HTMLInputElement>('[data-focus="env:create-input"]')
              ?.value ?? "";
          creatingEnvColor = color;
          creatingEnvColorTouched = true;
          render();
          window.requestAnimationFrame(() => {
            const input = root.querySelector<HTMLInputElement>(
              '[data-focus="env:create-input"]',
            );
            if (input) {
              input.value = currentName;
              input.focus({ preventScroll: true });
            }
          });
        }
        break;
      }
      case "env-preset": {
        const preset = target.dataset.preset;
        const presetColor = target.dataset.color as
          | EnvironmentColor
          | undefined;
        if (preset) {
          if (presetColor) {
            creatingEnvColor = presetColor;
            creatingEnvColorTouched = true;
            render();
          }
          window.requestAnimationFrame(() => {
            const input = root.querySelector<HTMLInputElement>(
              '[data-focus="env:create-input"]',
            );
            if (input) {
              input.value = preset;
              input.focus({ preventScroll: true });
              input.select();
            }
          });
        }
        break;
      }
      case "open-wide-env-editor": {
        flushAllEnvDrafts();
        const scope = target.dataset.envScope;
        if (scope) {
          trackDialog(
            openWideEnvironmentModal({ scope, bootstrap, trigger: target }),
            target,
          );
        }
        break;
      }
      case "open-env-help": {
        trackDialog(openEnvironmentsHelpModal(target), target);
        break;
      }
      case "copy-env-token": {
        const key = target.dataset.varKey;
        if (key) {
          void copyText(`{{${key}}}`).then((ok) => {
            if (ok) {
              notify(
                t("sidebar.env.copiedToken", { key }),
                FEEDBACK_TONE.SUCCESS,
              );
            }
          });
        }
        break;
      }
      case "toggle-dynamic-expand":
        dynamicExpanded = !dynamicExpanded;
        render();
        break;
      case "toggle-globals-expand":
        flushAllEnvDrafts();
        globalsExpanded = !globalsExpanded;
        render();
        break;
      case "toggle-env-expand": {
        flushAllEnvDrafts();
        const envID = target.dataset.envId;
        if (!envID) return;
        if (expandedEnvIds.has(envID)) {
          expandedEnvIds.delete(envID);
        } else {
          expandedEnvIds.add(envID);
        }
        render();
        break;
      }
      case "activate-env": {
        flushAllEnvDrafts();
        const envID = target.dataset.envId;
        if (!envID) return;
        workspaceStore.getState().setEnvironment(envID);
        break;
      }
      case "duplicate-env": {
        flushAllEnvDrafts();
        const envID = target.dataset.envId;
        if (!envID) return;
        const workspace = workspaceStore.getState();
        const entry = allWorkspaceEnvironments(bootstrap, workspace).find(
          (candidate) => candidate.id === envID,
        );
        if (!entry) return;
        const sourceName = entry.isCustom
          ? entry.name
          : localizedBootstrapEnvironmentName(entry);
        const copyName = t("sidebar.env.copySuffix", { name: sourceName });
        const duplicated = workspace.duplicateEnvironment(
          envID,
          copyName,
          bootstrap.environments,
        );
        if (duplicated) {
          expandedEnvIds.add(duplicated.id);
          notify(
            t("sidebar.env.duplicated", {
              name: sourceName,
              copyName: duplicated.name,
            }),
            FEEDBACK_TONE.SUCCESS,
          );
          render();
        }
        break;
      }
      case "rename-env": {
        const envID = target.dataset.envId;
        if (envID) openRenameEnvironmentDialog(envID, target);
        break;
      }
      case "delete-env": {
        const envID = target.dataset.envId;
        if (envID) void openDeleteEnvironmentDialog(envID, target);
        break;
      }
      case "export-single-env": {
        flushAllEnvDrafts();
        const envID = target.dataset.envId;
        if (!envID) return;
        const workspace = workspaceStore.getState();
        const entry = allWorkspaceEnvironments(bootstrap, workspace).find(
          (candidate) => candidate.id === envID,
        );
        if (!entry) return;
        const vars = environmentVariablesForEntry(
          entry,
          workspace.environmentVariables,
        );
        const safeName = entry.name
          .toLowerCase()
          .replace(/[^a-z0-9._-]+/g, "-")
          .replace(/^-+|-+$/g, "") || "environment";
        downloadJSONFile(
          `${safeName}.validex_environment.json`,
          serializePostmanEnvironment({
            id: entry.id,
            name: entry.name,
            variables: vars,
          }),
        );
        notify(
          t("sidebar.env.exportedOne", { name: entry.name }),
          FEEDBACK_TONE.SUCCESS,
        );
        break;
      }
      case "export-environments": {
        flushAllEnvDrafts();
        const workspace = workspaceStore.getState();
        const entries = allWorkspaceEnvironments(bootstrap, workspace)
          .filter((entry) => entry.id !== "none")
          .map((entry) => ({
            id: entry.id,
            name: entry.isCustom
              ? entry.name
              : localizedBootstrapEnvironmentName(entry),
            variables: environmentVariablesForEntry(
              entry,
              workspace.environmentVariables,
            ),
          }));
        downloadJSONFile(
          "validex-environments.json",
          serializeEnvironmentBundle(entries, workspace.globalVariables ?? {}),
        );
        notify(t("sidebar.env.exported"), FEEDBACK_TONE.SUCCESS);
        break;
      }
      case "import-environments":
        triggerImportEnvironments();
        break;
      case "toggle-env-secret": {
        const secretID = target.dataset.secretId;
        if (!secretID) return;
        if (revealedEnvSecrets.has(secretID)) {
          revealedEnvSecrets.delete(secretID);
        } else {
          revealedEnvSecrets.add(secretID);
        }
        render();
        break;
      }
      case "remove-env-var": {
        const scope = target.dataset.envVarScope;
        const key = target.dataset.envVarKey;
        if (!scope || !key) return;
        if (scope === "__globals__") {
          workspaceStore.getState().removeGlobalVariable(key);
        } else {
          workspaceStore.getState().removeEnvironmentVariable(scope, key);
        }
        break;
      }
      case "filter-history-method": {
        const method = target.dataset.method;
        if (!method) return;
        historyMethodFilter = method;
        historyScrollTop = 0;
        render();
        break;
      }
      case "open-history-entry": {
        const historyID = target.dataset.historyId;
        if (historyID) openHistoryEntry(historyID);
        break;
      }
      case "save-history-entry": {
        const historyID = target.dataset.historyId;
        if (historyID) saveHistoryEntryToCollection(historyID);
        break;
      }
      case "delete-history-entry": {
        const historyID = target.dataset.historyId;
        if (historyID) {
          workspaceStore.getState().deleteRequestHistoryEntry(historyID);
        }
        break;
      }
      case "clear-history":
        workspaceStore.getState().clearRequestHistory();
        notify(t("sidebar.history.cleared"), FEEDBACK_TONE.SUCCESS);
        break;
    }
  });

  lifecycle.listen(root, "keydown", (event) => {
    const sectionButton = eventElement<HTMLButtonElement>(
      event,
      "[data-section]",
    );
    if (sectionButton) {
      const sections = [
        ...root.querySelectorAll<HTMLButtonElement>("[data-section]"),
      ];
      const index = sections.indexOf(sectionButton);
      let nextIndex: number | undefined;
      if (event.key === "ArrowRight") {
        nextIndex = (index + 1) % sections.length;
      } else if (event.key === "ArrowLeft") {
        nextIndex = (index - 1 + sections.length) % sections.length;
      } else if (event.key === "Home") {
        nextIndex = 0;
      } else if (event.key === "End") {
        nextIndex = sections.length - 1;
      }
      if (nextIndex !== undefined) {
        event.preventDefault();
        sections[nextIndex]?.click();
      }
      return;
    }

    const row = eventElement<HTMLButtonElement>(event, ".tree-row");
    if (!row) return;
    if (
      event.key === "ContextMenu" ||
      (event.shiftKey && event.key === "F10")
    ) {
      event.preventDefault();
      if (row.dataset.apiId) {
        openAPIMenu(row.dataset.apiId, row);
      } else if (
        row.dataset.libraryKind === "collection" &&
        row.dataset.libraryItemId
      ) {
        openCollectionMenu(row.dataset.libraryItemId, row);
      } else if (
        row.dataset.libraryKind === "request" &&
        row.dataset.libraryItemId
      ) {
        openRequestMenu(row.dataset.libraryItemId, row);
      }
      return;
    }

    if (
      row.dataset.libraryKind === "collection" &&
      (event.key === "ArrowLeft" || event.key === "ArrowRight")
    ) {
      const expanded = row.getAttribute("aria-expanded") === "true";
      const shouldExpand = event.key === "ArrowRight";
      if (expanded !== shouldExpand) {
        event.preventDefault();
        row.click();
      }
      return;
    }

    if (
      row.dataset.apiId &&
      isVirtualListNavigationKey(event.key)
    ) {
      event.preventDefault();
      navigateAPIRow(row.dataset.apiId, event.key);
      return;
    }

    const rows = [
      ...root.querySelectorAll<HTMLButtonElement>(".tree-row"),
    ];
    const index = rows.indexOf(row);
    let nextIndex: number | undefined;
    if (event.key === "ArrowDown") {
      nextIndex = Math.min(rows.length - 1, index + 1);
    } else if (event.key === "ArrowUp") {
      nextIndex = Math.max(0, index - 1);
    } else if (event.key === "Home") {
      nextIndex = 0;
    } else if (event.key === "End") {
      nextIndex = rows.length - 1;
    }
    if (nextIndex === undefined || nextIndex === index) return;
    event.preventDefault();
    rows[nextIndex]?.focus({ preventScroll: true });
    rows[nextIndex]?.scrollIntoView?.({ block: "nearest" });
  });

  lifecycle.listen(root, "contextmenu", (event) => {
    const target = event.target;
    if (!(target instanceof Element)) return;
    const apiRow = target.closest<HTMLElement>("[data-api-id]");
    if (apiRow?.dataset.apiId && root.contains(apiRow)) {
      event.preventDefault();
      openAPIMenu(apiRow.dataset.apiId, apiRow, {
        x: event.clientX,
        y: event.clientY,
      });
      return;
    }
    const folderRow = target.closest<HTMLElement>(
      '[data-library-kind="folder"][data-collection-id][data-folder-path]',
    );
    if (folderRow && root.contains(folderRow)) {
      event.preventDefault();
      try {
        const parsed = JSON.parse(
          folderRow.dataset.folderPath ?? "[]",
        ) as string[];
        if (folderRow.dataset.collectionId && parsed.length > 0) {
          openFolderMenu(folderRow.dataset.collectionId, parsed, folderRow, {
            x: event.clientX,
            y: event.clientY,
          });
        }
      } catch {
        // Ignore malformed folder path metadata.
      }
      return;
    }
    const libraryRow = target.closest<HTMLElement>(
      "[data-library-kind][data-library-item-id]",
    );
    if (!libraryRow || !root.contains(libraryRow)) return;
    const itemID = libraryRow.dataset.libraryItemId;
    if (!itemID) return;
    event.preventDefault();
    const point = { x: event.clientX, y: event.clientY };
    if (libraryRow.dataset.libraryKind === "collection") {
      openCollectionMenu(itemID, libraryRow, point);
    } else {
      openRequestMenu(itemID, libraryRow, point);
    }
  });

  lifecycle.listen(
    root,
    "scroll",
    (event) => {
      const target = event.target;
      if (!(target instanceof HTMLElement)) return;
      if (target.dataset.scrollKind === "requests") {
        collectionScrollTop = target.scrollTop;
      } else if (target.dataset.scrollKind === "apis") {
        apiScrollTop = target.scrollTop;
        apiViewportHeight = target.clientHeight;
        updateAPIRows();
      } else if (target.dataset.scrollKind === "environments") {
        envScrollTop = target.scrollTop;
      } else if (target.dataset.scrollKind === "history") {
        historyScrollTop = target.scrollTop;
      }
    },
    true,
  );

  lifecycle.listen(window, "validex:flush-environment-drafts", () => {
    flushAllEnvDrafts();
  });
  lifecycle.listen(window, "pagehide", () => {
    flushAllEnvDrafts();
  });
  lifecycle.listen(document, "visibilitychange", () => {
    if (document.visibilityState === "hidden") flushAllEnvDrafts();
  });

  lifecycle.add(
    collectionLibraryStore.subscribe(() => {
      reconcileSavedRequestLinks();
      render();
    }),
  );
  lifecycle.add(
    workspaceStore.subscribe((state, previous) => {
      if (suppressEnvStoreRender) return;
      const activeSavedRequestID = state.tabs.find(
        (tab) => tab.id === state.activeTabID,
      )?.savedRequestId;
      const previousActiveSavedRequestID = previous.tabs.find(
        (tab) => tab.id === previous.activeTabID,
      )?.savedRequestId;
      if (
        state.sidebarSection !== previous.sidebarSection ||
        state.latestImportedSpec !== previous.latestImportedSpec ||
        state.activeTabID !== previous.activeTabID ||
        activeSavedRequestID !== previousActiveSavedRequestID ||
        state.activeEnvironmentID !== previous.activeEnvironmentID ||
        state.customEnvironments !== previous.customEnvironments ||
        state.environmentVariables !== previous.environmentVariables ||
        state.globalVariables !== previous.globalVariables ||
        state.requestHistory !== previous.requestHistory
      ) {
        render();
      }
    }),
  );
  lifecycle.add(
    subscribeCollectionLibraryPersistence(() => {
      reconcileSavedRequestLinks();
      render();
    }),
  );
  lifecycle.add(subscribeLocale(render));

  reconcileSavedRequestLinks();
  render();

  return {
    dispose() {
      flushAllEnvDrafts();
      if (disposed) return;
      disposed = true;
      apiResizeObserver?.disconnect();
      activeMenu?.dispose();
      activeDialog?.dispose();
      lifecycle.dispose();
      root.replaceChildren();
    },
  };
}
