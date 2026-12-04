import {
  createPersistedStore,
  localStorageStateStorage,
} from "../core/store.js";
import type {
  DensityPreference,
  EnvironmentSummary,
  HTTPMethod,
  ImportSpecResult,
  ImportedEndpoint,
  KeyValue,
  RequestTab,
  ResponsePlacement,
  ThemePreference,
  WorkspaceView,
} from "../lib/types.js";
import { isWorkspaceView } from "../lib/types.js";
import {
  isSecretKey,
  isSafeSecretReference,
} from "../lib/secrets.js";
import { responseSizeDefault } from "../features/requests/model/responseLayout.js";

export const workspaceStorageKey = "validex:workspace:validex-workspace";
export const workspaceStorageVersion = 10;
const maxRequestHistoryEntries = 100;

const previousResponseSizeDefault = 36;

const legacyWorkspaceStorageKeys = [
  "validex:workspace:sample-workspace",
  "lazytest:workspace:sample-workspace",
];

function sanitizePersistedWorkspace(rawWorkspace: string): string | undefined {
  try {
    const persisted = JSON.parse(rawWorkspace) as {
      state?: Partial<WorkspaceState>;
      version?: number;
    };
    if (
      !persisted ||
      typeof persisted !== "object" ||
      !persisted.state ||
      typeof persisted.state !== "object"
    ) {
      return undefined;
    }

    const state = persisted.state;
    const tabs = persistedTabs(state.tabs);
    const recentlyClosed = persistedTabs(state.recentlyClosed);
    return JSON.stringify({
      ...persisted,
      state: {
        ...state,
        environmentVariables: withoutSecretVariables(
          state.environmentVariables ?? {},
        ),
        tabs,
        activeTabID: persistedActiveTabID(state.activeTabID, tabs),
        recentlyClosed,
      },
    });
  } catch {
    return undefined;
  }
}

function removeLegacyWorkspaceStorage(storage: Storage): void {
  for (const legacyKey of legacyWorkspaceStorageKeys) {
    storage.removeItem(legacyKey);
  }
}

export function migrateLegacyWorkspaceStorage(storage: Storage): void {
  const currentWorkspace = storage.getItem(workspaceStorageKey);
  if (currentWorkspace !== null) {
    const sanitizedWorkspace = sanitizePersistedWorkspace(currentWorkspace);
    if (sanitizedWorkspace === undefined) return;
    storage.setItem(workspaceStorageKey, sanitizedWorkspace);
    if (storage.getItem(workspaceStorageKey) !== sanitizedWorkspace) return;
    removeLegacyWorkspaceStorage(storage);
    return;
  }

  for (const legacyKey of legacyWorkspaceStorageKeys) {
    const legacyWorkspace = storage.getItem(legacyKey);
    if (legacyWorkspace === null) continue;
    const sanitizedWorkspace = sanitizePersistedWorkspace(legacyWorkspace);
    if (sanitizedWorkspace === undefined) continue;
    storage.setItem(workspaceStorageKey, sanitizedWorkspace);
    if (storage.getItem(workspaceStorageKey) !== sanitizedWorkspace) return;
    removeLegacyWorkspaceStorage(storage);
    return;
  }
}

if (typeof localStorage !== "undefined") {
  migrateLegacyWorkspaceStorage(localStorage);
}

function withoutSecretVariables(
  environments: Record<string, Record<string, string>>,
) {
  return Object.fromEntries(
    Object.entries(environments).map(([environmentID, variables]) => [
      environmentID,
      Object.fromEntries(
        Object.entries(variables).filter(([key]) => !isSecretKey(key)),
      ),
    ]),
  );
}

function isLegacyDefaultHeader(
  header: RequestTab["headers"][number],
): boolean {
  return (
    (header.id === "header-accept" &&
      header.enabled === true &&
      header.key === "Accept" &&
      header.value === "application/json" &&
      header.source === "Generated") ||
    (header.id === "header-auth" &&
      header.enabled === false &&
      header.key === "Authorization" &&
      header.value === "Bearer {{token}}" &&
      header.source === "Environment")
  );
}

function persistedTab(tab: RequestTab): RequestTab {
  const requestSection = [
    "params",
    "headers",
    "body",
    "variables",
  ].includes(tab.requestSection)
    ? tab.requestSection
    : "params";
  const responseSection = [
    "body",
    "headers",
    "cookies",
    "timeline",
    "contract",
    "raw",
  ].includes(tab.responseSection)
    ? tab.responseSection
    : "body";
  const persisted: RequestTab = {
    ...tab,
    insecureSkipVerify:
      tab.insecureSkipVerify === true ? true : undefined,
    running: false,
    error: false,
    response: undefined,
    userError: undefined,
    openApi: undefined,
    requestSection,
    responseSection,
    headers: (tab.headers ?? [])
      .filter((header) => !isLegacyDefaultHeader(header))
      .map((header) => {
        if (!isSecretKey(header.key) || isSafeSecretReference(header.value)) {
          return header;
        }
        return { ...header, enabled: false, value: "" };
      }),
  };
  delete persisted.sessionOnly;
  return persisted;
}

function persistedTabs(value: unknown): RequestTab[] {
  if (!Array.isArray(value)) return [];
  return value
    .filter(
      (tab): tab is RequestTab =>
        typeof tab === "object" &&
        tab !== null &&
        (tab as Partial<RequestTab>).sessionOnly !== true,
    )
    .map(persistedTab);
}

function persistedActiveTabID(
  activeTabID: unknown,
  tabs: readonly RequestTab[],
): string {
  return typeof activeTabID === "string" &&
    tabs.some((tab) => tab.id === activeTabID)
    ? activeTabID
    : (tabs[0]?.id ?? "");
}

export function createRequestTab(
  overrides: Partial<RequestTab> = {},
): RequestTab {
  const id = overrides.id ?? crypto.randomUUID();
  return {
    id,
    name: "Untitled request",
    method: "GET",
    url: "",
    body: "",
    headers: [],
    dirty: false,
    running: false,
    error: false,
    pinned: false,
    requestSection: "params",
    responseSection: "body",
    ...overrides,
  };
}

export interface ImportedSpecWorkspace {
  specId: string;
  title: string;
  baseUrl: string;
  endpoints: ImportedEndpoint[];
}

export interface SavedRequestLink {
  id: string;
  collectionId: string;
  literalValues?: boolean;
  insecureSkipVerify?: boolean;
  name: string;
  method: HTTPMethod;
  url: string;
  headers: RequestTab["headers"];
  body: string;
}

export type SidebarSection = "requests" | "environments" | "history" | "apis";

export interface CustomEnvironment {
  id: string;
  name: string;
  variables: Record<string, string>;
  createdAt: string;
  updatedAt: string;
}

export interface RequestHistoryEntry {
  id: string;
  timestamp: string;
  name: string;
  method: HTTPMethod;
  url: string;
  resolvedUrl?: string;
  headers: KeyValue[];
  body: string;
  insecureSkipVerify?: boolean;
  literalValues?: boolean;
  environmentId?: string;
  environmentName?: string;
  statusCode?: number;
  statusText?: string;
  durationMs?: number;
  sizeBytes?: number;
  errorMessage?: string;
}

function sanitizeStringRecord(value: unknown): Record<string, string> {
  if (!value || typeof value !== "object" || Array.isArray(value)) return {};
  const result: Record<string, string> = {};
  for (const [key, entry] of Object.entries(value as Record<string, unknown>)) {
    const trimmed = key.trim();
    if (!trimmed) continue;
    result[trimmed] = typeof entry === "string" ? entry : String(entry ?? "");
  }
  return result;
}

function persistedCustomEnvironments(value: unknown): CustomEnvironment[] {
  if (!Array.isArray(value)) return [];
  const now = new Date().toISOString();
  const seen = new Set<string>();
  const environments: CustomEnvironment[] = [];
  for (const item of value) {
    if (!item || typeof item !== "object" || Array.isArray(item)) continue;
    const candidate = item as Partial<CustomEnvironment>;
    const id = typeof candidate.id === "string" ? candidate.id.trim() : "";
    const name =
      typeof candidate.name === "string" ? candidate.name.trim() : "";
    if (!id || !name || seen.has(id)) continue;
    seen.add(id);
    environments.push({
      id,
      name,
      variables: sanitizeStringRecord(candidate.variables),
      createdAt:
        typeof candidate.createdAt === "string" ? candidate.createdAt : now,
      updatedAt:
        typeof candidate.updatedAt === "string" ? candidate.updatedAt : now,
    });
  }
  return environments;
}

function persistedHistoryHeaders(headers: unknown): KeyValue[] {
  if (!Array.isArray(headers)) return [];
  return headers
    .filter(
      (header): header is KeyValue =>
        typeof header === "object" &&
        header !== null &&
        typeof (header as Partial<KeyValue>).key === "string",
    )
    .map((header) => {
      if (!isSecretKey(header.key) || isSafeSecretReference(header.value)) {
        return { ...header };
      }
      return { ...header, enabled: false, value: "" };
    });
}

function persistedRequestHistory(value: unknown): RequestHistoryEntry[] {
  if (!Array.isArray(value)) return [];
  const entries: RequestHistoryEntry[] = [];
  for (const item of value) {
    if (!item || typeof item !== "object" || Array.isArray(item)) continue;
    const candidate = item as Partial<RequestHistoryEntry>;
    if (
      typeof candidate.id !== "string" ||
      typeof candidate.url !== "string" ||
      typeof candidate.method !== "string"
    ) {
      continue;
    }
    entries.push({
      id: candidate.id,
      timestamp:
        typeof candidate.timestamp === "string"
          ? candidate.timestamp
          : new Date().toISOString(),
      name:
        typeof candidate.name === "string" && candidate.name.trim()
          ? candidate.name
          : candidate.url,
      method: candidate.method,
      url: candidate.url,
      resolvedUrl:
        typeof candidate.resolvedUrl === "string"
          ? candidate.resolvedUrl
          : undefined,
      headers: persistedHistoryHeaders(candidate.headers),
      body: typeof candidate.body === "string" ? candidate.body : "",
      insecureSkipVerify:
        candidate.insecureSkipVerify === true ? true : undefined,
      literalValues: candidate.literalValues === true ? true : undefined,
      environmentId:
        typeof candidate.environmentId === "string"
          ? candidate.environmentId
          : undefined,
      environmentName:
        typeof candidate.environmentName === "string"
          ? candidate.environmentName
          : undefined,
      statusCode:
        typeof candidate.statusCode === "number"
          ? candidate.statusCode
          : undefined,
      statusText:
        typeof candidate.statusText === "string"
          ? candidate.statusText
          : undefined,
      durationMs:
        typeof candidate.durationMs === "number"
          ? candidate.durationMs
          : undefined,
      sizeBytes:
        typeof candidate.sizeBytes === "number"
          ? candidate.sizeBytes
          : undefined,
      errorMessage:
        typeof candidate.errorMessage === "string"
          ? candidate.errorMessage
          : undefined,
    });
    if (entries.length >= maxRequestHistoryEntries) break;
  }
  return entries;
}

export interface WorkspaceState {
  workspaceID: string;
  activeEnvironmentID: string;
  environmentVariables: Record<string, Record<string, string>>;
  customEnvironments: CustomEnvironment[];
  globalVariables: Record<string, string>;
  requestHistory: RequestHistoryEntry[];
  tabs: RequestTab[];
  activeTabID: string;
  recentlyClosed: RequestTab[];
  leftVisible: boolean;
  rightVisible: boolean;
  leftWidth: number;
  rightWidth: number;
  responseSize: number;
  responsePlacement: ResponsePlacement;
  activeView: WorkspaceView;
  theme: ThemePreference;
  density: DensityPreference;
  commandPaletteOpen: boolean;
  sidebarSection: SidebarSection;
  latestImportedSpec?: ImportedSpecWorkspace;
  setEnvironment: (id: string) => void;
  setEnvironmentVariable: (
    environmentID: string,
    key: string,
    value: string,
  ) => void;
  removeEnvironmentVariable: (environmentID: string, key: string) => void;
  createEnvironment: (
    name: string,
    variables?: Record<string, string>,
  ) => CustomEnvironment;
  renameEnvironment: (id: string, name: string) => void;
  duplicateEnvironment: (
    sourceID: string,
    copyName: string,
    bootstrapEnvironments?: readonly EnvironmentSummary[],
  ) => CustomEnvironment | undefined;
  deleteEnvironment: (id: string) => void;
  importEnvironments: (payload: {
    environments: Array<{ name: string; variables: Record<string, string> }>;
    globals: Record<string, string>;
  }) => { environments: CustomEnvironment[]; globalsCount: number };
  setGlobalVariable: (key: string, value: string) => void;
  removeGlobalVariable: (key: string) => void;
  clearGlobalVariables: () => void;
  recordRequestHistory: (
    entry: Omit<RequestHistoryEntry, "id" | "timestamp"> & {
      id?: string;
      timestamp?: string;
    },
  ) => void;
  deleteRequestHistoryEntry: (id: string) => void;
  clearRequestHistory: () => void;
  setActiveTab: (id: string) => void;
  openTab: (tab?: Partial<RequestTab>) => void;
  closeTab: (id: string, force?: boolean) => boolean;
  closeOtherTabs: (id: string) => void;
  closeTabsToRight: (id: string) => void;
  reopenClosedTab: () => void;
  duplicateTab: (id: string, name: string) => void;
  reorderTab: (fromID: string, toID: string) => void;
  updateTab: (id: string, patch: Partial<RequestTab>) => void;
  setMethod: (id: string, method: HTTPMethod) => void;
  togglePin: (id: string) => void;
  toggleLeft: () => void;
  toggleRight: () => void;
  setLeftWidth: (width: number) => void;
  setRightWidth: (width: number) => void;
  setResponseSize: (size: number) => void;
  setResponsePlacement: (placement: ResponsePlacement) => void;
  setActiveView: (view: WorkspaceView) => void;
  resetLayout: () => void;
  setTheme: (theme: ThemePreference) => void;
  setDensity: (density: DensityPreference) => void;
  setCommandPaletteOpen: (open: boolean) => void;
  setSidebarSection: (section: WorkspaceState["sidebarSection"]) => void;
  setImportedSpec: (result: ImportSpecResult) => void;
  reconcileSavedRequestLinks: (links: SavedRequestLink[]) => void;
}

export function createPersistedWorkspaceState(state: WorkspaceState) {
  const tabs = persistedTabs(state.tabs);
  const recentlyClosed = persistedTabs(state.recentlyClosed);
  return {
    workspaceID: state.workspaceID,
    activeEnvironmentID: state.activeEnvironmentID,
    environmentVariables: withoutSecretVariables(
      state.environmentVariables,
    ),
    customEnvironments: persistedCustomEnvironments(state.customEnvironments),
    globalVariables: sanitizeStringRecord(state.globalVariables),
    requestHistory: persistedRequestHistory(state.requestHistory),
    tabs,
    activeTabID: persistedActiveTabID(state.activeTabID, tabs),
    recentlyClosed,
    leftVisible: state.leftVisible,
    rightVisible: state.rightVisible,
    leftWidth: state.leftWidth,
    rightWidth: state.rightWidth,
    responseSize: state.responseSize,
    responsePlacement: state.responsePlacement,
    activeView: state.activeView,
    theme: state.theme,
    density: state.density,
  };
}

function reconcileTabWithSavedRequests(
  tab: RequestTab,
  links: ReadonlyMap<string, SavedRequestLink>,
): RequestTab {
  if (!tab.savedRequestId) return tab;
  const link = links.get(tab.savedRequestId);
  if (!link) {
    return {
      ...tab,
      savedRequestId: undefined,
      collectionId: undefined,
      dirty: true,
    };
  }
  const linkedFields = tab.dirty
    ? {
        name: link.name,
        method: tab.method,
        url: tab.url,
        body: tab.body,
        literalValues: tab.literalValues,
        insecureSkipVerify: tab.insecureSkipVerify,
      }
    : {
        name: link.name,
        method: link.method,
        url: link.url,
        body: link.body,
        literalValues: link.literalValues,
        insecureSkipVerify: link.insecureSkipVerify,
      };
  const headersChanged =
    !tab.dirty &&
    JSON.stringify(tab.headers) !== JSON.stringify(link.headers);
  const requestDefinitionChanged =
    !tab.dirty &&
    (tab.method !== link.method ||
      tab.url !== link.url ||
      tab.body !== link.body ||
      Boolean(tab.literalValues) !== Boolean(link.literalValues) ||
      Boolean(tab.insecureSkipVerify) !==
        Boolean(link.insecureSkipVerify) ||
      headersChanged);
  if (
    tab.collectionId === link.collectionId &&
    tab.name === linkedFields.name &&
    tab.method === linkedFields.method &&
    tab.url === linkedFields.url &&
    tab.body === linkedFields.body &&
    Boolean(tab.literalValues) === Boolean(linkedFields.literalValues) &&
    Boolean(tab.insecureSkipVerify) ===
      Boolean(linkedFields.insecureSkipVerify) &&
    !headersChanged
  ) {
    return tab;
  }
  return {
    ...tab,
    collectionId: link.collectionId,
    ...linkedFields,
    headers: headersChanged
      ? link.headers.map((header) => ({ ...header }))
      : tab.headers,
    response: requestDefinitionChanged ? undefined : tab.response,
    error: requestDefinitionChanged ? false : tab.error,
    userError: requestDefinitionChanged
      ? undefined
      : tab.userError,
  };
}

function isUntouchedLegacyDemoRequest(tabs: RequestTab[] | undefined): boolean {
  if (tabs?.length !== 1) return false;
  const [tab] = tabs;
  return (
    tab.id === "request-list-users" &&
    tab.name === "List users" &&
    tab.url === "{{baseUrl}}/v1/users" &&
    tab.body.includes("Ada Lovelace") &&
    !tab.dirty
  );
}

function isUntouchedStarterRequest(tabs: RequestTab[] | undefined): boolean {
  if (tabs?.length !== 1) return false;
  const [tab] = tabs;
  return (
    tab.id === "request-list-users" &&
    tab.name === "Untitled request" &&
    tab.url === "" &&
    tab.body === "" &&
    !tab.dirty &&
    !tab.response
  );
}

export const workspaceStore = createPersistedStore<WorkspaceState>(
  (set, get) => ({
      workspaceID: "validex-workspace",
      activeEnvironmentID: "none",
      environmentVariables: {},
      customEnvironments: [],
      globalVariables: {},
      requestHistory: [],
      tabs: [],
      activeTabID: "",
      recentlyClosed: [],
      leftVisible: true,
      rightVisible: false,
      leftWidth: 264,
      rightWidth: 292,
      responseSize: responseSizeDefault,
      responsePlacement: "horizontal",
      activeView: "requests",
      theme: "system",
      density: "compact",
      commandPaletteOpen: false,
      sidebarSection: "requests",
      latestImportedSpec: undefined,
      setEnvironment: (id) => set({ activeEnvironmentID: id }),
      setEnvironmentVariable: (environmentID, key, value) =>
        set((state) => {
          const trimmedKey = key.trim();
          if (!trimmedKey) return state;
          const isCustom = state.customEnvironments.some(
            (env) => env.id === environmentID,
          );
          const now = new Date().toISOString();
          const tabs = state.tabs.map((tab) => ({
            ...tab,
            error: false,
            userError: undefined,
          }));
          if (isCustom) {
            return {
              customEnvironments: state.customEnvironments.map((env) =>
                env.id === environmentID
                  ? {
                      ...env,
                      variables: { ...env.variables, [trimmedKey]: value },
                      updatedAt: now,
                    }
                  : env,
              ),
              tabs,
            };
          }
          return {
            environmentVariables: {
              ...state.environmentVariables,
              [environmentID]: {
                ...(state.environmentVariables[environmentID] ?? {}),
                [trimmedKey]: value,
              },
            },
            tabs,
          };
        }),
      removeEnvironmentVariable: (environmentID, key) =>
        set((state) => {
          const isCustom = state.customEnvironments.some(
            (env) => env.id === environmentID,
          );
          const tabs = state.tabs.map((tab) => ({
            ...tab,
            error: false,
            userError: undefined,
          }));
          if (isCustom) {
            const now = new Date().toISOString();
            const customEnvironments = state.customEnvironments.map((env) => {
              if (env.id !== environmentID) return env;
              const nextVars = { ...env.variables };
              delete nextVars[key];
              return { ...env, variables: nextVars, updatedAt: now };
            });
            const environmentVariables = { ...state.environmentVariables };
            if (environmentVariables[environmentID]) {
              const current = { ...environmentVariables[environmentID] };
              delete current[key];
              if (Object.keys(current).length > 0) {
                environmentVariables[environmentID] = current;
              } else {
                delete environmentVariables[environmentID];
              }
            }
            return { customEnvironments, environmentVariables, tabs };
          }
          const current = {
            ...(state.environmentVariables[environmentID] ?? {}),
          };
          delete current[key];
          const environmentVariables = { ...state.environmentVariables };
          if (Object.keys(current).length > 0) {
            environmentVariables[environmentID] = current;
          } else {
            delete environmentVariables[environmentID];
          }
          return {
            environmentVariables,
            tabs,
          };
        }),
      createEnvironment: (name, variables = {}) => {
        const now = new Date().toISOString();
        const trimmedName = name.trim() || "Environment";
        const created: CustomEnvironment = {
          id: `env-${crypto.randomUUID()}`,
          name: trimmedName,
          variables: sanitizeStringRecord(variables),
          createdAt: now,
          updatedAt: now,
        };
        set((state) => ({
          customEnvironments: [...state.customEnvironments, created],
          activeEnvironmentID: created.id,
        }));
        return created;
      },
      renameEnvironment: (id, name) =>
        set((state) => {
          const trimmed = name.trim();
          if (!trimmed) return state;
          const now = new Date().toISOString();
          return {
            customEnvironments: state.customEnvironments.map((env) =>
              env.id === id ? { ...env, name: trimmed, updatedAt: now } : env,
            ),
          };
        }),
      duplicateEnvironment: (sourceID, copyName, bootstrapEnvironments = []) => {
        const state = get();
        const customSource = state.customEnvironments.find(
          (env) => env.id === sourceID,
        );
        const builtInSource = bootstrapEnvironments.find(
          (env) => env.id === sourceID,
        );
        if (!customSource && !builtInSource) return undefined;
        const mergedVariables: Record<string, string> = {
          ...(builtInSource?.variables ?? {}),
          ...(customSource?.variables ?? {}),
          ...(state.environmentVariables[sourceID] ?? {}),
        };
        const now = new Date().toISOString();
        const created: CustomEnvironment = {
          id: `env-${crypto.randomUUID()}`,
          name: copyName.trim() || `${customSource?.name ?? builtInSource?.name ?? "Environment"} (Copy)`,
          variables: sanitizeStringRecord(mergedVariables),
          createdAt: now,
          updatedAt: now,
        };
        set((current) => ({
          customEnvironments: [...current.customEnvironments, created],
          activeEnvironmentID: created.id,
        }));
        return created;
      },
      deleteEnvironment: (id) =>
        set((state) => {
          const customEnvironments = state.customEnvironments.filter(
            (env) => env.id !== id,
          );
          const environmentVariables = { ...state.environmentVariables };
          delete environmentVariables[id];
          return {
            customEnvironments,
            environmentVariables,
            activeEnvironmentID:
              state.activeEnvironmentID === id
                ? "none"
                : state.activeEnvironmentID,
          };
        }),
      importEnvironments: (payload) => {
        const now = new Date().toISOString();
        const created: CustomEnvironment[] = payload.environments.map(
          (entry) => ({
            id: `env-${crypto.randomUUID()}`,
            name: entry.name.trim() || "Imported Environment",
            variables: sanitizeStringRecord(entry.variables),
            createdAt: now,
            updatedAt: now,
          }),
        );
        const importedGlobals = sanitizeStringRecord(payload.globals);
        const globalsCount = Object.keys(importedGlobals).length;
        set((state) => ({
          customEnvironments: [...state.customEnvironments, ...created],
          globalVariables: { ...state.globalVariables, ...importedGlobals },
          activeEnvironmentID:
            created[0]?.id ?? state.activeEnvironmentID,
          tabs: state.tabs.map((tab) => ({
            ...tab,
            error: false,
            userError: undefined,
          })),
        }));
        return { environments: created, globalsCount };
      },
      setGlobalVariable: (key, value) =>
        set((state) => {
          const trimmedKey = key.trim();
          if (!trimmedKey) return state;
          return {
            globalVariables: {
              ...state.globalVariables,
              [trimmedKey]: value,
            },
            tabs: state.tabs.map((tab) => ({
              ...tab,
              error: false,
              userError: undefined,
            })),
          };
        }),
      removeGlobalVariable: (key) =>
        set((state) => {
          const globalVariables = { ...state.globalVariables };
          delete globalVariables[key];
          return {
            globalVariables,
            tabs: state.tabs.map((tab) => ({
              ...tab,
              error: false,
              userError: undefined,
            })),
          };
        }),
      clearGlobalVariables: () =>
        set((state) => ({
          globalVariables: {},
          tabs: state.tabs.map((tab) => ({
            ...tab,
            error: false,
            userError: undefined,
          })),
        })),
      recordRequestHistory: (entry) =>
        set((state) => {
          const next: RequestHistoryEntry = {
            ...entry,
            id: entry.id ?? `hist-${crypto.randomUUID()}`,
            timestamp: entry.timestamp ?? new Date().toISOString(),
            headers: entry.headers.map((header) => ({ ...header })),
          };
          return {
            requestHistory: [next, ...state.requestHistory].slice(
              0,
              maxRequestHistoryEntries,
            ),
          };
        }),
      deleteRequestHistoryEntry: (id) =>
        set((state) => ({
          requestHistory: state.requestHistory.filter(
            (entry) => entry.id !== id,
          ),
        })),
      clearRequestHistory: () => set({ requestHistory: [] }),
      setActiveTab: (id) => set({ activeTabID: id, activeView: "requests" }),
      openTab: (tab = {}) =>
        set((state) => {
          if (tab.savedRequestId) {
            const existingSavedRequest = state.tabs.find(
              (candidate) =>
                candidate.savedRequestId === tab.savedRequestId,
            );
            if (existingSavedRequest) {
              return {
                activeTabID: existingSavedRequest.id,
                activeView: "requests",
              };
            }
          }
          if (tab.id) {
            const existing = state.tabs.find((candidate) => candidate.id === tab.id);
            if (existing) {
              return { activeTabID: existing.id, activeView: "requests" };
            }
          }
          const next = createRequestTab(tab);
          return {
            tabs: [...state.tabs, next],
            activeTabID: next.id,
            activeView: "requests",
          };
        }),
      closeTab: (id, force = false) => {
        const state = get();
        const tab = state.tabs.find((candidate) => candidate.id === id);
        if (!tab || tab.running || (tab.dirty && !force)) return false;
        const index = state.tabs.findIndex((candidate) => candidate.id === id);
        const tabs = state.tabs.filter((candidate) => candidate.id !== id);
        const fallback = tabs[Math.min(index, tabs.length - 1)];
        const closedTab = {
          ...tab,
          running: false,
          error: false,
          userError: undefined,
        };
        set({
          tabs,
          activeTabID:
            state.activeTabID === id ? (fallback?.id ?? "") : state.activeTabID,
          recentlyClosed: [closedTab, ...state.recentlyClosed].slice(0, 10),
        });
        return true;
      },
      closeOtherTabs: (id) =>
        set((state) => {
          const closing = state.tabs.filter(
            (tab) =>
              tab.id !== id && !tab.pinned && !tab.dirty && !tab.running,
          );
          return {
            tabs: state.tabs.filter(
              (tab) => tab.id === id || tab.pinned || tab.dirty || tab.running,
            ),
            activeTabID: id,
            recentlyClosed: [
              ...closing.reverse(),
              ...state.recentlyClosed,
            ].slice(0, 10),
          };
        }),
      closeTabsToRight: (id) =>
        set((state) => {
          const index = state.tabs.findIndex((tab) => tab.id === id);
          if (index < 0) return state;
          const closing = state.tabs.filter(
            (tab, tabIndex) =>
              tabIndex > index && !tab.pinned && !tab.dirty && !tab.running,
          );
          return {
            tabs: state.tabs.filter(
              (tab, tabIndex) =>
                tabIndex <= index || tab.pinned || tab.dirty || tab.running,
            ),
            recentlyClosed: [
              ...closing.reverse(),
              ...state.recentlyClosed,
            ].slice(0, 10),
            activeTabID: closing.some(
              (tab) => tab.id === state.activeTabID,
            )
              ? id
              : state.activeTabID,
          };
        }),
      reopenClosedTab: () =>
        set((state) => {
          const [tab, ...rest] = state.recentlyClosed;
          if (!tab) return state;
          const existing = state.tabs.find(
            (candidate) =>
              candidate.id === tab.id ||
              (tab.savedRequestId &&
                candidate.savedRequestId === tab.savedRequestId),
          );
          if (existing) {
            return {
              activeTabID: existing.id,
              recentlyClosed: rest,
              activeView: "requests",
            };
          }
          return {
            tabs: [...state.tabs, tab],
            activeTabID: tab.id,
            recentlyClosed: rest,
            activeView: "requests",
          };
        }),
      duplicateTab: (id, name) => {
        const tab = get().tabs.find((candidate) => candidate.id === id);
        if (tab)
          get().openTab({
            ...tab,
            id: crypto.randomUUID(),
            savedRequestId: undefined,
            collectionId: undefined,
            name,
            headers: tab.headers.map((header) => ({ ...header })),
            dirty: true,
            running: false,
            error: false,
            userError: undefined,
            response: undefined,
            responseSection: "body",
            pinned: false,
          });
      },
      reorderTab: (fromID, toID) =>
        set((state) => {
          const from = state.tabs.findIndex((tab) => tab.id === fromID);
          const to = state.tabs.findIndex((tab) => tab.id === toID);
          if (from < 0 || to < 0 || from === to) return state;
          const tabs = [...state.tabs];
          const [moved] = tabs.splice(from, 1);
          tabs.splice(to, 0, moved);
          return { tabs };
        }),
      updateTab: (id, patch) =>
        set((state) => ({
          tabs: state.tabs.map((tab) =>
            tab.id === id ? { ...tab, ...patch } : tab,
          ),
        })),
      setMethod: (id, method) => get().updateTab(id, { method, dirty: true }),
      togglePin: (id) =>
        set((state) => ({
          tabs: state.tabs.map((tab) =>
            tab.id === id ? { ...tab, pinned: !tab.pinned } : tab,
          ),
        })),
      toggleLeft: () => set((state) => ({ leftVisible: !state.leftVisible })),
      toggleRight: () => set((state) => ({ rightVisible: !state.rightVisible })),
      setLeftWidth: (leftWidth) => set({ leftWidth }),
      setRightWidth: (rightWidth) => set({ rightWidth }),
      setResponseSize: (responseSize) => set({ responseSize }),
      setResponsePlacement: (responsePlacement) => set({ responsePlacement }),
      setActiveView: (activeView) => set({ activeView }),
      resetLayout: () =>
        set({
          leftVisible: true,
          rightVisible: false,
          leftWidth: 264,
          rightWidth: 292,
          responseSize: responseSizeDefault,
          responsePlacement: "horizontal",
        }),
      setTheme: (theme) => set({ theme }),
      setDensity: (density) =>
        set({
          density: density === "comfortable" ? "comfortable" : "compact",
        }),
      setCommandPaletteOpen: (commandPaletteOpen) =>
        set({ commandPaletteOpen }),
      setSidebarSection: (sidebarSection) => set({ sidebarSection }),
      setImportedSpec: (result) =>
        set({
          latestImportedSpec: {
            specId: result.specId,
            title: result.title,
            baseUrl: result.baseUrl,
            endpoints: result.endpoints,
          },
          sidebarSection: "apis",
          leftVisible: true,
          activeView: "requests",
        }),
      reconcileSavedRequestLinks: (links) =>
        set((state) => {
          const byID = new Map(links.map((link) => [link.id, link]));
          let changed = false;
          const reconcile = (tab: RequestTab) => {
            const next = reconcileTabWithSavedRequests(tab, byID);
            if (next !== tab) changed = true;
            return next;
          };
          const tabs = state.tabs.map(reconcile);
          const recentlyClosed = state.recentlyClosed.map(reconcile);
          return changed ? { tabs, recentlyClosed } : state;
        }),
    }),
  {
    name: workspaceStorageKey,
    version: workspaceStorageVersion,
    storage: localStorageStateStorage(),
    migrate: migratePersistedWorkspaceState,
    partialize: createPersistedWorkspaceState,
  },
);

export function migratePersistedWorkspaceState(
  persistedState: unknown,
  persistedVersion: number,
): Partial<WorkspaceState> {
  const state = persistedState as Partial<WorkspaceState>;
  const resetLegacyDemo =
    persistedVersion === 0 && isUntouchedLegacyDemoRequest(state.tabs);
  const resetBlankStarter =
    persistedVersion < 4 && isUntouchedStarterRequest(state.tabs);
  const resetToWelcome = resetLegacyDemo || resetBlankStarter;
  const adoptSpaciousResponseLayout =
    persistedVersion < 8 &&
    (state.responsePlacement === undefined ||
      state.responsePlacement === "vertical") &&
    (state.responseSize === undefined || state.responseSize === 32);
  const adoptBalancedResponseSize =
    persistedVersion < workspaceStorageVersion &&
    state.responseSize === previousResponseSizeDefault;
  const adoptSpaciousPanelLayout =
    adoptSpaciousResponseLayout &&
    state.leftVisible === true &&
    state.rightVisible === true;
  const tabs = resetToWelcome ? [] : persistedTabs(state.tabs);
  return {
    ...state,
    workspaceID: "validex-workspace",
    activeEnvironmentID: resetToWelcome
      ? "none"
      : (state.activeEnvironmentID ?? "none"),
    environmentVariables: withoutSecretVariables(
      state.environmentVariables ?? {},
    ),
    customEnvironments: persistedCustomEnvironments(state.customEnvironments),
    globalVariables: sanitizeStringRecord(state.globalVariables),
    requestHistory: persistedRequestHistory(state.requestHistory),
    tabs,
    activeTabID: resetToWelcome
      ? ""
      : persistedActiveTabID(state.activeTabID, tabs),
    recentlyClosed: persistedTabs(state.recentlyClosed),
    activeView: isWorkspaceView(state.activeView)
      ? state.activeView
      : "requests",
    leftVisible: state.leftVisible ?? true,
    rightVisible: resetToWelcome
      ? false
      : adoptSpaciousPanelLayout
        ? false
        : (state.rightVisible ?? false),
    responseSize:
      adoptSpaciousResponseLayout || adoptBalancedResponseSize
        ? responseSizeDefault
        : (state.responseSize ?? responseSizeDefault),
    responsePlacement: adoptSpaciousResponseLayout
      ? "horizontal"
      : state.responsePlacement === "vertical" ||
          state.responsePlacement === "horizontal"
        ? state.responsePlacement
        : "horizontal",
    density:
      state.density === "comfortable" ? "comfortable" : "compact",
    sidebarSection: "requests",
    latestImportedSpec: undefined,
  };
}
