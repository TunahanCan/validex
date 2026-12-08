import {
  type BootstrapData,
  type ChooseDataDirectoryInput,
  type ChooseDataDirectoryResult,
  type CollectionFileExportInput,
  type CollectionFileExportResult,
  type CollectionFileImportResult,
  type CollectionLibraryLoadResult,
  type CollectionLibrarySaveResult,
  type CollectionRunInput,
  type CollectionRunResult,
  type ContractCheckInput,
  type ContractCheckResult,
  type CryptoInput,
  type CryptoResult,
  type DataDirectoryInfo,
  type ImportSpecResult,
  type JWTVerificationInput,
  type JWTVerificationResult,
  type MCPCallInput,
  type MCPCallResult,
  type MCPInspectResult,
  type MCPServerTarget,
  type MockRoute,
  type MockServerSnapshot,
  type NetworkInspectInput,
  type NetworkInspectResult,
  type OpenAPILintResult,
  type RequestInput,
  type SafeAIBundleInput,
  type SafeAIBundleResult,
  type SaveWorkspaceFilesInput,
  type SaveWorkspaceFilesResult,
  type SendResult,
  type SSEInput,
  type SSEResult,
  type UpdateCheckInput,
  type UpdateCheckResult,
  type UpdateInstallInput,
  type UpdateInstallResult,
  type WebhookCatcherStatus,
  type WebhookReplayInput,
  type WebhookReplayResult,
  type WebhookSampleResult,
  type WebhookVerifyHMACInput,
  type WebhookVerifyHMACResult,
  type WorkspaceFilesSnapshot,
} from "./types.js";
import {
  normalizeContractCheckResult,
  normalizeImportSpecResult,
  normalizeJWTVerificationResult,
  normalizeMockServerSnapshot,
  normalizeSendResult,
  normalizeSSEResult,
} from "./bridge-contract.js";
import { t } from "../i18n/locale.js";
import type { TranslationKey } from "../i18n/messages.js";
import { localizedBootstrapData } from "./bootstrap.js";
import type { PerformancePlan } from "../features/performance/engine.js";
import type {
  PerformanceReportResult,
  PerformanceSnapshotResult,
  PerformanceStartResult,
  PerformanceStopResult,
} from "../features/performance/service.js";

interface CanbridgeAPI {
  Bootstrap(): Promise<BootstrapData>;
  LoadCollectionLibrary(): Promise<CollectionLibraryLoadResult>;
  SaveCollectionLibrary(data: string): Promise<CollectionLibrarySaveResult>;
  ImportCollectionFile(): Promise<CollectionFileImportResult>;
  ExportCollectionFile(
    input: CollectionFileExportInput,
  ): Promise<CollectionFileExportResult>;
  SendRequest(input: RequestInput): Promise<SendResult>;
  CancelRequest(requestID: string): Promise<boolean>;
  ImportOpenAPI(): Promise<ImportSpecResult>;
  ValidateOpenAPIResponse(
    input: ContractCheckInput,
  ): Promise<ContractCheckResult>;
  GetMockServer(): Promise<MockServerSnapshot>;
  UpdateMockRoutes(routes: MockRoute[]): Promise<MockServerSnapshot>;
  StartMockServer(input: {
    port: number;
    enableCors: boolean;
  }): Promise<MockServerSnapshot>;
  StopMockServer(): Promise<MockServerSnapshot>;
  ClearMockHits(): Promise<MockServerSnapshot>;
  ImportMockOpenAPI(): Promise<MockServerSnapshot>;
  RunSSE(input: SSEInput): Promise<SSEResult>;
  CancelToolOperation(operationID: string): Promise<boolean>;
  InspectMCP(input: MCPServerTarget): Promise<MCPInspectResult>;
  CallMCP(input: MCPCallInput): Promise<MCPCallResult>;
  GetWebhookCatcher(): Promise<WebhookCatcherStatus>;
  StartWebhookCatcher(input: { port: number }): Promise<WebhookCatcherStatus>;
  StopWebhookCatcher(): Promise<WebhookCatcherStatus>;
  ClearWebhookEvents(): Promise<WebhookCatcherStatus>;
  SendSampleWebhook(input: {
    provider: string;
    secret?: string;
  }): Promise<WebhookSampleResult>;
  VerifyWebhookHMAC(
    input: WebhookVerifyHMACInput,
  ): Promise<WebhookVerifyHMACResult>;
  ReplayWebhook(input: WebhookReplayInput): Promise<WebhookReplayResult>;
  VerifyJWT(input: JWTVerificationInput): Promise<JWTVerificationResult>;
  ComputeCrypto(input: CryptoInput): Promise<CryptoResult>;
  BuildSafeAIBundle(input: SafeAIBundleInput): Promise<SafeAIBundleResult>;
  RunCollection(input: CollectionRunInput): Promise<CollectionRunResult>;
  AnalyzeNetwork(input: NetworkInspectInput): Promise<NetworkInspectResult>;
  StartPerformanceRun(input: { plan: PerformancePlan }): Promise<PerformanceStartResult>;
  GetPerformanceSnapshot(input: { runId: string }): Promise<PerformanceSnapshotResult>;
  StopPerformanceRun(input: { runId: string }): Promise<PerformanceStopResult>;
  GetPerformanceReport(input: { runId: string }): Promise<PerformanceReportResult>;
  LintOpenAPI(): Promise<OpenAPILintResult>;
  CheckForUpdates(input: UpdateCheckInput): Promise<UpdateCheckResult>;
  InstallUpdate(input: UpdateInstallInput): Promise<UpdateInstallResult>;
  GetDataDirectory(): Promise<DataDirectoryInfo>;
  ChooseDataDirectory(
    input: ChooseDataDirectoryInput,
  ): Promise<ChooseDataDirectoryResult>;
  OpenDataDirectory(): Promise<boolean>;
  LoadWorkspaceFiles(): Promise<WorkspaceFilesSnapshot>;
  SaveWorkspaceFiles(
    input: SaveWorkspaceFilesInput,
  ): Promise<SaveWorkspaceFilesResult>;
}

interface DesktopAPI extends CanbridgeAPI {
  WriteClipboardText(value: string): Promise<boolean>;
}

declare const __VALIDEX_VERSION__: string | undefined;

declare global {
  interface Window {
    __VALIDEX_DEV__?: boolean;
    canbridge?: {
      Bridge?: DesktopAPI;
    };
  }
}

function developmentBootstrap(): BootstrapData {
  const version =
    typeof __VALIDEX_VERSION__ === "string" && __VALIDEX_VERSION__.trim()
      ? `${__VALIDEX_VERSION__.trim()}-dev`
      : "dev";
  return {
    appVersion: version,
    workspaceId: "validex-workspace",
    workspaceName: t("backend.bootstrap.workspaceName"),
    environments: [
      {
        id: "none",
        name: t("backend.bootstrap.environment.none"),
        variables: {},
      },
      {
        id: "local",
        name: t("backend.bootstrap.environment.local"),
        variables: { baseUrl: "http://localhost:8080" },
      },
    ],
    collections: [],
    history: [],
    recentUrls: [],
    onboardingSteps: [
      t("backend.bootstrap.onboarding.sendRequest"),
      t("backend.bootstrap.onboarding.reviewContract"),
      t("backend.bootstrap.onboarding.startMockServer"),
    ],
  };
}

function nativeBridge(): CanbridgeAPI | undefined {
  return window.canbridge?.Bridge;
}

export const backend = {
  hasNativeCollectionLibrary(): boolean {
    const native = nativeBridge();
    return Boolean(
      native?.LoadCollectionLibrary && native.SaveCollectionLibrary,
    );
  },

  async bootstrap(): Promise<BootstrapData> {
    const native = nativeBridge();
    if (native) return localizedBootstrapData(await native.Bootstrap());
    if (window.__VALIDEX_DEV__) {
      return localizedBootstrapData(developmentBootstrap());
    }
    throw new Error(t("backend.error.bindingUnavailable"));
  },

  async loadCollectionLibrary(): Promise<CollectionLibraryLoadResult> {
    const native = nativeBridge();
    if (native) return native.LoadCollectionLibrary();
    return {
      data: "",
      found: false,
      error: backendUnavailable("backend.feature.collectionStorage"),
    };
  },

  async saveCollectionLibrary(
    data: string,
  ): Promise<CollectionLibrarySaveResult> {
    const native = nativeBridge();
    if (native) return native.SaveCollectionLibrary(data);
    void data;
    return {
      saved: false,
      error: backendUnavailable("backend.feature.collectionStorage"),
    };
  },

  async importCollectionFile(): Promise<CollectionFileImportResult> {
    const native = nativeBridge();
    if (native?.ImportCollectionFile) {
      return native.ImportCollectionFile();
    }
    return {
      data: "",
      path: "",
      canceled: false,
      error: backendUnavailable("backend.feature.collectionImport"),
    };
  },

  async exportCollectionFile(
    input: CollectionFileExportInput,
  ): Promise<CollectionFileExportResult> {
    const native = nativeBridge();
    if (native?.ExportCollectionFile) {
      return native.ExportCollectionFile(input);
    }
    void input;
    return {
      exported: false,
      path: "",
      canceled: false,
      error: backendUnavailable("backend.feature.collectionExport"),
    };
  },

  async sendRequest(input: RequestInput): Promise<SendResult> {
    const native = nativeBridge();
    if (native) return normalizeSendResult(await native.SendRequest(input));
    return {
      error: {
        code: "backend_unavailable",
        title: t("backend.error.request.title"),
        message: t("backend.error.request.message"),
        hint: t("backend.error.request.hint"),
      },
    };
  },

  async cancelRequest(requestID: string): Promise<boolean> {
    const native = nativeBridge();
    if (native) return native.CancelRequest(requestID);
    void requestID;
    return false;
  },

  async importOpenAPI(): Promise<ImportSpecResult> {
    const native = nativeBridge();
    if (native) {
      return normalizeImportSpecResult(await native.ImportOpenAPI());
    }
    return {
      specId: "",
      path: "",
      title: "",
      version: "",
      baseUrl: "",
      endpoints: [],
      canceled: false,
      error: {
        code: "backend_unavailable",
        title: t("backend.error.openAPIImport.title"),
        message: t("backend.error.openAPIImport.message"),
        hint: t("backend.error.openAPIImport.hint"),
      },
    };
  },

  async validateOpenAPIResponse(
    input: ContractCheckInput,
  ): Promise<ContractCheckResult> {
    const native = nativeBridge();
    if (native) {
      return normalizeContractCheckResult(
        await native.ValidateOpenAPIResponse(input),
      );
    }
    return {
      available: false,
      ok: false,
      truncated: false,
      method: input.method,
      path: input.path,
      findings: [],
      error: {
        code: "backend_unavailable",
        title: t("backend.error.contractValidation.title"),
        message: t("backend.error.contractValidation.message"),
      },
    };
  },

  async getMockServer(): Promise<MockServerSnapshot> {
    const native = nativeBridge();
    if (native) {
      return normalizeMockServerSnapshot(await native.GetMockServer());
    }
    throw new Error(t("backend.error.mock.desktopOnly"));
  },

  async updateMockRoutes(routes: MockRoute[]): Promise<MockServerSnapshot> {
    const native = nativeBridge();
    if (native) {
      return normalizeMockServerSnapshot(
        await native.UpdateMockRoutes(routes),
      );
    }
    return unavailableMockSnapshot("backend.error.mock.routesUnavailable");
  },

  async startMockServer(input: {
    port: number;
    enableCors: boolean;
  }): Promise<MockServerSnapshot> {
    const native = nativeBridge();
    if (native) {
      return normalizeMockServerSnapshot(await native.StartMockServer(input));
    }
    return unavailableMockSnapshot("backend.error.mock.startUnavailable");
  },

  async stopMockServer(): Promise<MockServerSnapshot> {
    const native = nativeBridge();
    if (native) {
      return normalizeMockServerSnapshot(await native.StopMockServer());
    }
    return unavailableMockSnapshot("backend.error.mock.stopUnavailable");
  },

  async clearMockHits(): Promise<MockServerSnapshot> {
    const native = nativeBridge();
    if (native) {
      return normalizeMockServerSnapshot(await native.ClearMockHits());
    }
    return unavailableMockSnapshot("backend.error.mock.hitsUnavailable");
  },

  async importMockOpenAPI(): Promise<MockServerSnapshot> {
    const native = nativeBridge();
    if (native) {
      return normalizeMockServerSnapshot(await native.ImportMockOpenAPI());
    }
    return unavailableMockSnapshot("backend.error.mock.importUnavailable");
  },

  async runSSE(input: SSEInput): Promise<SSEResult> {
    const native = nativeBridge();
    if (native) return normalizeSSEResult(await native.RunSSE(input));
    return {
      statusCode: 0,
      headers: {},
      events: [],
      durationMs: 0,
      error: backendUnavailable("backend.feature.sseClient"),
    };
  },

  async cancelToolOperation(operationID: string): Promise<boolean> {
    const native = nativeBridge();
    if (native) return native.CancelToolOperation(operationID);
    void operationID;
    return false;
  },

  async inspectMCP(input: MCPServerTarget): Promise<MCPInspectResult> {
    const native = nativeBridge();
    if (native) return native.InspectMCP(input);
    return {
      ok: false,
      transport: input.transport,
      durationMs: 0,
      tools: [],
      resources: [],
      prompts: [],
      transcript: [],
      error: "Validex backend is unavailable",
    };
  },

  async callMCP(input: MCPCallInput): Promise<MCPCallResult> {
    const native = nativeBridge();
    if (native) return native.CallMCP(input);
    return {
      ok: false,
      kind: input.kind,
      target: input.name || input.uri || "",
      durationMs: 0,
      transcript: [],
      error: "Validex backend is unavailable",
    };
  },

  async getWebhookCatcher(): Promise<WebhookCatcherStatus> {
    const native = nativeBridge();
    if (native) return native.GetWebhookCatcher();
    return { running: false, port: 0, totalCount: 0, events: [] };
  },

  async startWebhookCatcher(port = 0): Promise<WebhookCatcherStatus> {
    const native = nativeBridge();
    if (native) return native.StartWebhookCatcher({ port });
    return {
      running: false,
      port: 0,
      totalCount: 0,
      events: [],
      error: "Validex backend is unavailable",
    };
  },

  async stopWebhookCatcher(): Promise<WebhookCatcherStatus> {
    const native = nativeBridge();
    if (native) return native.StopWebhookCatcher();
    return { running: false, port: 0, totalCount: 0, events: [] };
  },

  async clearWebhookEvents(): Promise<WebhookCatcherStatus> {
    const native = nativeBridge();
    if (native) return native.ClearWebhookEvents();
    return { running: false, port: 0, totalCount: 0, events: [] };
  },

  async sendSampleWebhook(
    provider: string,
    secret?: string,
  ): Promise<WebhookSampleResult> {
    const native = nativeBridge();
    if (native) return native.SendSampleWebhook({ provider, secret });
    return { ok: false, error: "Validex backend is unavailable" };
  },

  async verifyWebhookHMAC(
    input: WebhookVerifyHMACInput,
  ): Promise<WebhookVerifyHMACResult> {
    const native = nativeBridge();
    if (native) return native.VerifyWebhookHMAC(input);
    return {
      valid: false,
      algorithm: input.algorithm || "sha256",
      encoding: input.encoding || "hex",
      expected: "",
      provided: input.signature,
      error: "Validex backend is unavailable",
    };
  },

  async replayWebhook(input: WebhookReplayInput): Promise<WebhookReplayResult> {
    const native = nativeBridge();
    if (native) return native.ReplayWebhook(input);
    return {
      ok: false,
      targetUrl: input.targetUrl,
      count: input.count || 1,
      idempotentConsistent: false,
      attempts: [],
      error: "Validex backend is unavailable",
    };
  },

  async verifyJWT(input: JWTVerificationInput): Promise<JWTVerificationResult> {
    const native = nativeBridge();
    if (native) return normalizeJWTVerificationResult(await native.VerifyJWT(input));
    return {
      status: "failed",
      signatureVerified: false,
      claimsMatched: false,
      findings: [],
      error: backendUnavailable("backend.feature.jwtVerification"),
    };
  },

  async computeCrypto(input: CryptoInput): Promise<CryptoResult> {
    const native = nativeBridge();
    if (native) return native.ComputeCrypto(input);
    return {
      ok: false,
      operation: input.operation,
      output: "",
      error: "Validex backend is unavailable",
    };
  },

  async buildSafeAIBundle(
    input: SafeAIBundleInput,
  ): Promise<SafeAIBundleResult> {
    const native = nativeBridge();
    if (native) return native.BuildSafeAIBundle(input);
    return {
      ok: false,
      redactedText: input.rawText,
      markdown: input.rawText,
      totalMasked: 0,
      hits: [],
    };
  },

  async runCollection(input: CollectionRunInput): Promise<CollectionRunResult> {
    const native = nativeBridge();
    if (native) return native.RunCollection(input);
    return { error: backendUnavailable("backend.feature.collectionRunner") };
  },

  async analyzeNetwork(
    input: NetworkInspectInput,
  ): Promise<NetworkInspectResult> {
    const native = nativeBridge();
    if (native) return native.AnalyzeNetwork(input);
    return { error: backendUnavailable("backend.feature.networkAnalysis") };
  },

  async startPerformanceRun(
    plan: PerformancePlan,
  ): Promise<PerformanceStartResult> {
    const native = nativeBridge();
    if (native?.StartPerformanceRun) return native.StartPerformanceRun({ plan });
    return { error: backendUnavailable("backend.feature.performanceTesting") };
  },

  async getPerformanceSnapshot(
    runId: string,
  ): Promise<PerformanceSnapshotResult> {
    const native = nativeBridge();
    if (native?.GetPerformanceSnapshot) {
      return native.GetPerformanceSnapshot({ runId });
    }
    return { error: backendUnavailable("backend.feature.performanceTesting") };
  },

  async stopPerformanceRun(runId: string): Promise<PerformanceStopResult> {
    const native = nativeBridge();
    if (native?.StopPerformanceRun) return native.StopPerformanceRun({ runId });
    return {
      stopped: false,
      error: backendUnavailable("backend.feature.performanceTesting"),
    };
  },

  async getPerformanceReport(runId: string): Promise<PerformanceReportResult> {
    const native = nativeBridge();
    if (native?.GetPerformanceReport) return native.GetPerformanceReport({ runId });
    return { error: backendUnavailable("backend.feature.performanceTesting") };
  },

  async lintOpenAPI(): Promise<OpenAPILintResult> {
    const native = nativeBridge();
    if (native) return native.LintOpenAPI();
    return {
      path: "",
      canceled: false,
      error: backendUnavailable("backend.feature.openAPILint"),
    };
  },

  async checkForUpdates(
    input: UpdateCheckInput = {},
  ): Promise<UpdateCheckResult> {
    const native = nativeBridge();
    if (native?.CheckForUpdates) {
      return native.CheckForUpdates(input);
    }
    return {
      currentVersion:
        typeof __VALIDEX_VERSION__ === "string" ? __VALIDEX_VERSION__ : "dev",
      latestVersion: "",
      updateAvailable: false,
      platform: "web",
      canSelfUpdate: false,
      manifestUrl: input.manifestUrl ?? "",
      checkedAt: new Date().toISOString(),
      error: "Desktop update runtime unavailable.",
    };
  },

  async installUpdate(
    input: UpdateInstallInput = {},
  ): Promise<UpdateInstallResult> {
    const native = nativeBridge();
    if (native?.InstallUpdate) {
      return native.InstallUpdate(input);
    }
    return {
      installed: false,
      restartRequired: false,
      restarting: false,
      error: "Desktop update runtime unavailable.",
    };
  },

  hasNativeDataDirectory(): boolean {
    const native = nativeBridge();
    return Boolean(
      native?.GetDataDirectory &&
        native.ChooseDataDirectory &&
        native.LoadWorkspaceFiles &&
        native.SaveWorkspaceFiles,
    );
  },

  async getDataDirectory(): Promise<DataDirectoryInfo> {
    const native = nativeBridge();
    if (native?.GetDataDirectory) {
      return native.GetDataDirectory();
    }
    return {
      path: "",
      configured: true,
      portable: false,
      files: [
        "collection-library.json",
        "environments.json",
        "workspace-settings.json",
      ],
    };
  },

  async chooseDataDirectory(
    input: ChooseDataDirectoryInput = {},
  ): Promise<ChooseDataDirectoryResult> {
    const native = nativeBridge();
    if (native?.ChooseDataDirectory) {
      return native.ChooseDataDirectory(input);
    }
    return {
      path: "",
      configured: false,
      canceled: false,
      loadedExisting: false,
      error: "Native folder picker is only available in the desktop app.",
    };
  },

  async openDataDirectory(): Promise<boolean> {
    const native = nativeBridge();
    if (native?.OpenDataDirectory) {
      return native.OpenDataDirectory();
    }
    return false;
  },

  async loadWorkspaceFiles(): Promise<WorkspaceFilesSnapshot> {
    const native = nativeBridge();
    if (native?.LoadWorkspaceFiles) {
      return native.LoadWorkspaceFiles();
    }
    return {
      path: "",
      configured: true,
    };
  },

  async saveWorkspaceFiles(
    input: SaveWorkspaceFilesInput,
  ): Promise<SaveWorkspaceFilesResult> {
    const native = nativeBridge();
    if (native?.SaveWorkspaceFiles) {
      return native.SaveWorkspaceFiles(input);
    }
    void input;
    return {
      saved: false,
    };
  },
};

function backendUnavailable(featureKey: TranslationKey) {
  const feature = t(featureKey);
  return {
    code: "backend_unavailable",
    title: t("backend.error.unavailable.title", { feature }),
    message: t("backend.error.unavailable.message"),
    hint: t("backend.error.unavailable.hint"),
  };
}

function unavailableMockSnapshot(
  messageKey: TranslationKey,
): MockServerSnapshot {
  return {
    state: {
      running: false,
      host: "127.0.0.1",
      port: 0,
      baseUrl: "",
      routeCount: 0,
      enabledCount: 0,
      hitCount: 0,
      totalHits: 0,
    },
    routes: [],
    hits: [],
    canceled: false,
    error: {
      ...backendUnavailable("backend.feature.mockServer"),
      message: t(messageKey),
    },
  };
}
