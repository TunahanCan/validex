import type { HTTPMethod } from "./http.js";

export type { HTTPMethod } from "./http.js";

export type ThemePreference = "system" | "light" | "dark";
export type DensityPreference = "compact" | "comfortable";
export type ResponsePlacement = "vertical" | "horizontal";
export const workspaceViews = [
  "requests",
  "mock",
  "json",
  "diagnostics",
  "performance",
] as const;
export type WorkspaceView = (typeof workspaceViews)[number];

export function isWorkspaceView(value: unknown): value is WorkspaceView {
  return (
    typeof value === "string" &&
    (workspaceViews as readonly string[]).includes(value)
  );
}

export interface KeyValue {
  id: string;
  enabled: boolean;
  key: string;
  value: string;
  description?: string;
  source?: "Manual" | "OpenAPI" | "Environment" | "Extracted" | "Generated";
}

export interface RequestInput {
  id: string;
  name: string;
  method: HTTPMethod;
  url: string;
  headers: Omit<KeyValue, "id">[];
  body: string;
  variables: Record<string, string>;
  literalValues: boolean;
  timeoutMs: number;
  saveHistory: boolean;
  insecureSkipVerify: boolean;
}

export interface TimelinePhase {
  id: string;
  label: string;
  durationMs: number;
  percent: number;
  description?: string;
}

export interface ResponseCookie {
  name: string;
  value: string;
  path: string;
  domain: string;
  expires?: string;
  httpOnly: boolean;
  secure: boolean;
}

export interface ResponseEnvelope {
  requestId: string;
  statusCode: number;
  status: string;
  durationMs: number;
  sizeBytes: number;
  contentType: string;
  protocol: string;
  remoteAddr: string;
  tls: string;
  traceId: string;
  headers: Record<string, string[]>;
  cookies: ResponseCookie[];
  body: string;
  rawBody: string;
  bodyEncoding?: "utf8" | "base64";
  timeline: TimelinePhase[];
  resolvedUrl: string;
  contract?: ContractCheckResult;
}

export interface UserError {
  code: string;
  messageKey?: string;
  params?: Readonly<Record<string, string>>;
  title: string;
  message: string;
  hint?: string;
  technical?: string;
}

export interface CollectionLibraryLoadResult {
  data: string;
  found: boolean;
  error?: UserError;
}

export interface CollectionLibrarySaveResult {
  saved: boolean;
  error?: UserError;
}

export interface CollectionFileImportResult {
  data: string;
  path: string;
  canceled: boolean;
  error?: UserError;
}

export interface CollectionFileExportInput {
  suggestedName: string;
  data: string;
}

export interface CollectionFileExportResult {
  exported: boolean;
  path: string;
  canceled: boolean;
  error?: UserError;
}

export interface SendResult {
  response?: ResponseEnvelope;
  error?: UserError;
}

export interface CollectionNode {
  id: string;
  parentId?: string;
  kind:
    | "workspace"
    | "collection"
    | "folder"
    | "request"
    | "flow"
    | "operation"
    | "example"
    | "mock";
  name: string;
  method?: HTTPMethod;
  url?: string;
  depth: number;
  expanded?: boolean;
  favorite?: boolean;
}

export interface EnvironmentSummary {
  id: string;
  name: string;
  variables: Record<string, string>;
}

export interface HistoryEntry {
  id: string;
  requestName: string;
  method: HTTPMethod;
  url: string;
  statusCode: number;
  durationMs: number;
  environment: string;
  createdAt: string;
  traceId?: string;
  resolvedValues: number;
}

export interface BootstrapData {
  appVersion: string;
  workspaceId: string;
  workspaceName: string;
  portable?: boolean;
  environments: EnvironmentSummary[];
  collections: CollectionNode[];
  history: HistoryEntry[];
  recentUrls: string[];
  onboardingSteps: string[];
}

export interface ImportedEndpoint {
  id: string;
  method: HTTPMethod;
  path: string;
  summary: string;
  tags: string[];
}

export interface ImportSpecResult {
  specId: string;
  path: string;
  title: string;
  version: string;
  baseUrl: string;
  endpoints: ImportedEndpoint[];
  canceled: boolean;
  error?: UserError;
}

export interface ContractFinding {
  path: string;
  type: "missing" | "extra" | "type_mismatch" | "enum_violation";
  expected?: string;
  actual?: string;
  allowed?: string[];
}

export interface ContractCheckResult {
  available: boolean;
  ok: boolean;
  truncated: boolean;
  method: string;
  path: string;
  findings: ContractFinding[];
  error?: UserError;
}

export interface ContractCheckInput {
  specId: string;
  method: HTTPMethod;
  path: string;
  statusCode: number;
  contentType: string;
  body: string;
  bodyEncoding?: "utf8" | "base64";
}

export interface MockRoute {
  id: string;
  method: string;
  path: string;
  status: number;
  headers: Record<string, string>;
  body: string;
  delayMs: number;
  enabled: boolean;
}

export interface MockHit {
  id: number;
  routeId?: string;
  method: string;
  path: string;
  rawQuery?: string;
  status: number;
  matched: boolean;
  pathParams?: Record<string, string>;
  timestamp: string;
  durationMs: number;
}

export interface MockServerState {
  running: boolean;
  host: string;
  port: number;
  baseUrl: string;
  routeCount: number;
  enabledCount: number;
  hitCount: number;
  totalHits: number;
  startedAt?: string;
  lastError?: string;
}

export interface MockServerSnapshot {
  state: MockServerState;
  routes: MockRoute[];
  hits: MockHit[];
  importedPath?: string;
  canceled: boolean;
  error?: UserError;
}

export interface SSEInput {
  operationId: string;
  url: string;
  headers: Record<string, string>;
  timeoutMs: number;
  maxEvents: number;
  insecureSkipVerify?: boolean;
}

export interface SSEResult {
  statusCode: number;
  headers: Record<string, string[]>;
  events: Array<{
    event: string;
    id: string;
    data: string;
    retryMillis: number;
    hasRetry: boolean;
  }>;
  durationMs: number;
  error?: UserError;
}

export interface ActuatorMetricSample {
  name: string;
  description?: string;
  baseUnit?: string;
  measurements: Record<string, number>;
  availableTags?: Array<{ tag: string; values: string[] }>;
}

export interface ActuatorMetricSnapshot {
  capturedAt: string;
  metrics: Record<string, ActuatorMetricSample>;
  failures?: Record<string, string>;
}

export interface ActuatorInspectInput {
  operationId: string;
  baseUrl: string;
  headers: Record<string, string>;
  timeoutMs: number;
  metricNames: string[];
  metricQueries?: Array<{ name: string; tags?: Record<string, string> }>;
  discoverMetrics?: boolean;
  metricConcurrency?: number;
  includeMappings: boolean;
  before?: ActuatorMetricSnapshot;
}

export interface ActuatorInspectResult {
  health?: {
    status: string;
    components?: Record<string, unknown>;
    groups?: string[];
    groupDetails?: Record<
      string,
      {
        status: string;
        components?: Record<string, unknown>;
        data: Record<string, unknown>;
      }
    >;
	groupFailures?: Record<string, string>;
    data: Record<string, unknown>;
  };
  mappings?: {
    contexts?: Record<string, unknown>;
    data: Record<string, unknown>;
    routes?: Array<{
      method: string;
      path: string;
      handler?: string;
      context?: string;
      produces?: string[];
    }>;
    routesTruncated?: boolean;
  };
  metrics: ActuatorMetricSnapshot;
  availableMetricNames?: string[];
  deltas: Array<{
    metric: string;
    statistic: string;
    before?: number;
    after?: number;
    delta?: number;
    percentChange?: number;
  }>;
  truncated?: boolean;
  truncationReasons?: string[];
  error?: UserError;
}

export interface EnvironmentCompareInput {
  operationId: string;
  method: string;
  path: string;
  headers: Record<string, string[]>;
  body: string;
  targets: Array<{ name: string; baseUrl: string }>;
  ignoreJsonPaths: string[];
  ignoreHeaders: string[];
  unorderedArrays?: boolean;
  numericTolerance?: number;
  dateToleranceMs?: number;
  headerMode?: "values" | "names" | "ignore";
  textMode?: "exact" | "trim_whitespace" | "unordered_lines";
  allowUnsafe: boolean;
  timeoutMs: number;
}

export type EnvironmentComparisonOutcome = "success" | "partial" | "failed";

export type EnvironmentJSONDifferenceKind =
  | "value_mismatch"
  | "type_mismatch"
  | "extra_in_candidate"
  | "missing_in_candidate";

export interface EnvironmentCompareResult {
  method: string;
  path: string;
  outcome: EnvironmentComparisonOutcome;
  responses: Array<{
    name: string;
    url: string;
    statusCode: number;
    durationMs: number;
    headers?: Record<string, string[]>;
    body?: string;
    contentType?: string;
    truncated: boolean;
    error?: string;
  }>;
  comparisons: Array<{
    baseline: string;
    candidate: string;
    statusMatch: boolean;
    baselineStatus: number;
    candidateStatus: number;
    headerDifferences?: string[];
    headerValueDifferences?: Array<{
      name: string;
      baseline?: string[];
      candidate?: string[];
    }>;
    headerDifferencesTruncated: boolean;
    bodyEqual: boolean;
    bodyMode: string;
    jsonDifferences?: Array<{
      path: string;
      kind: EnvironmentJSONDifferenceKind;
      baseline?: unknown;
      candidate?: unknown;
    }>;
    jsonDifferencesTruncated: boolean;
    textDifferences?: Array<{
      line: number;
      baseline?: string;
      candidate?: string;
    }>;
    textDifferencesTruncated?: boolean;
    error?: string;
  }>;
  truncated?: boolean;
  truncationReasons?: string[];
  error?: UserError;
}

export interface ThreadDumpResult {
  threadCount: number;
  virtualThreads?: number;
  format?: string;
  stateCounts: Record<string, number>;
  blockedThreads?: Array<{
    name: string;
    state: string;
    clues?: string[];
    waitsForLocks?: string[];
    lockOwners?: string[];
    virtual?: boolean;
  }>;
  deadlockDetected: boolean;
  deadlockClues?: string[];
  lockRelations?: Array<{
    waitingThread: string;
    ownerThread: string;
    lockId?: string;
  }>;
  deadlockCycles?: Array<{ threads: string[]; locks?: string[] }>;
  repeatedStacks?: Array<{
    count: number;
    frames: string[];
    threads: string[];
  }>;
  truncated: boolean;
  error?: UserError;
}

export interface LogSearchResult {
  query: string;
  matches: Array<{
    lineNumber: number;
    line: string;
    beforeContext?: Array<{ lineNumber: number; line: string }>;
    afterContext?: Array<{ lineNumber: number; line: string }>;
    severity?: string;
    timestamp?: string;
  }>;
  scannedLines: number;
  truncated: boolean;
  error?: UserError;
}

export interface CoverageInput {
  known: Array<{
    method: string;
    path: string;
    expectedStatuses?: number[];
    expectedContentTypes?: string[];
  }>;
  observed: Array<{
    method: string;
    path: string;
    count: number;
    statusCode?: number;
    contentType?: string;
    error?: string;
    assertionsPassed?: number;
    assertionsFailed?: number;
  }>;
}

export interface CoverageResult {
  totalKnown: number;
  covered: number;
  coveragePercent: number;
  endpoints: Array<{
    method: string;
    path: string;
    hitCount: number;
    observedPaths?: string[];
    observedPathsTruncated: boolean;
    expectedStatuses?: number[];
    expectedContentTypes?: string[];
    missingStatuses?: number[];
    missingContentTypes?: string[];
    statusCounts?: Record<string, number>;
    contentTypeCounts?: Record<string, number>;
    errorCount?: number;
    assertionsPassed?: number;
    assertionsFailed?: number;
  }>;
  unknownObserved?: Array<{ method: string; path: string; count: number }>;
  error?: UserError;
}

export interface JWTVerificationInput {
  operationId: string;
  token: string;
  pem?: string;
  jwksUrl?: string;
  expectedIssuer?: string;
  expectedAudience?: string;
  allowRemoteJwks: boolean;
  timeoutMs: number;
}

export interface JWTVerificationResult {
  status: "verified" | "failed" | "unsupported" | "not_configured";
  signatureVerified: boolean;
  claimsMatched: boolean;
  algorithm?: string;
  keyId?: string;
  keySource?: string;
  findings: string[];
  error?: UserError;
}

export interface CollectionRunInput {
  operationId: string;
  definition: string;
  variables: Record<string, string>;
}

export interface CollectionAssertion {
  id?: string;
  name?: string;
  target: "status" | "header" | "body" | "json_path" | "duration_ms";
  operator:
    | "equals"
    | "not_equals"
    | "contains"
    | "exists"
    | "not_exists"
    | "less_than"
    | "greater_than"
    | "matches";
  path?: string;
  expected?: unknown;
}

export interface CollectionAssertionResult {
  assertion: CollectionAssertion;
  passed: boolean;
  exists: boolean;
  actual?: unknown;
  message?: string;
  error?: string;
}

export interface CollectionRequestResult {
  id?: string;
  name?: string;
  method: string;
  url: string;
  statusCode?: number;
  headers?: Record<string, string[]>;
  headersTruncated?: boolean;
  body?: string;
  bodyTruncated?: boolean;
  durationMs: number;
  assertions: CollectionAssertionResult[];
  passed: boolean;
  failure?: {
    code: string;
    message: string;
    hint?: string;
  };
}

export interface CollectionRunReport {
  name?: string;
  startedAt: string;
  durationMs: number;
  results: CollectionRequestResult[];
  passed: number;
  failed: number;
}

export interface CollectionRunResult {
  report?: CollectionRunReport;
  error?: UserError;
}

export interface NetworkInspectInput {
  operationId: string;
  url: string;
  timeoutMs: number;
  maxRedirects: number;
  insecureSkipVerify: boolean;
}

export interface DNSLookup {
  host: string;
  ips: string[];
  durationMs: number;
}

export interface RedirectHop {
  url: string;
  method: string;
  statusCode: number;
  location?: string;
  durationMs: number;
}

export interface NetworkReport {
  inputUrl: string;
  dnsLookups: DNSLookup[];
  hops: RedirectHop[];
  finalUrl?: string;
  finalStatusCode?: number;
  totalDurationMs: number;
  usedGetFallback: boolean;
}

export interface NetworkInspectResult {
  report?: NetworkReport;
  error?: UserError;
}

export interface OpenAPILintIssue {
  code: string;
  severity: "error" | "warning" | "info";
  path: string;
  message: string;
  hint?: string;
}

export interface OpenAPILintReport {
  issues: OpenAPILintIssue[];
  summary: {
    paths: number;
    operations: number;
    total: number;
    errors: number;
    warnings: number;
    infos: number;
  };
  truncated: boolean;
}

export interface OpenAPILintResult {
  path: string;
  report?: OpenAPILintReport;
  canceled: boolean;
  error?: UserError;
}

export interface RequestTab {
  id: string;
  savedRequestId?: string;
  collectionId?: string;
  folderPath?: string[];
  literalValues?: boolean;
  insecureSkipVerify?: boolean;
  timeoutMs?: number;
  sessionOnly?: boolean;
  name: string;
  method: HTTPMethod;
  url: string;
  body: string;
  headers: KeyValue[];
  dirty: boolean;
  running: boolean;
  error: boolean;
  pinned: boolean;
  requestSection: "params" | "headers" | "body" | "variables";
  responseSection:
    | "body"
    | "headers"
    | "cookies"
    | "timeline"
    | "contract"
    | "raw";
  response?: ResponseEnvelope;
  userError?: UserError;
  openApi?: {
    specId: string;
    path: string;
  };
}

export type MCPTransport = "http" | "stdio";

export interface MCPServerTarget {
  transport: MCPTransport;
  url?: string;
  headers?: Record<string, string>;
  command?: string;
  args?: string[];
  env?: Record<string, string>;
  timeoutMs?: number;
}

export interface MCPToolInfo {
  name: string;
  description?: string;
  inputSchema?: Record<string, unknown>;
}

export interface MCPResourceInfo {
  uri: string;
  name: string;
  description?: string;
  mimeType?: string;
}

export interface MCPPromptArgument {
  name: string;
  description?: string;
  required?: boolean;
}

export interface MCPPromptInfo {
  name: string;
  description?: string;
  arguments?: MCPPromptArgument[];
}

export interface MCPWireEntry {
  method: string;
  durationMs: number;
  request: string;
  response: string;
  error?: string;
}

export interface MCPInspectResult {
  ok: boolean;
  transport: MCPTransport;
  serverName?: string;
  serverVersion?: string;
  protocolVersion?: string;
  sessionId?: string;
  durationMs: number;
  tools: MCPToolInfo[];
  resources: MCPResourceInfo[];
  prompts: MCPPromptInfo[];
  transcript: MCPWireEntry[];
  stderr?: string;
  error?: string;
}

export interface MCPCallInput extends MCPServerTarget {
  kind: "tool" | "resource" | "prompt";
  name?: string;
  uri?: string;
  arguments?: Record<string, unknown>;
}

export interface MCPCallResult {
  ok: boolean;
  kind: string;
  target: string;
  isError?: boolean;
  durationMs: number;
  result?: unknown;
  transcript: MCPWireEntry[];
  stderr?: string;
  error?: string;
}

export interface WebhookEvent {
  id: string;
  receivedAt: string;
  method: string;
  path: string;
  query?: string;
  headers: Record<string, string[]>;
  body: string;
  contentType?: string;
  sizeBytes: number;
  remoteAddr?: string;
}

export interface WebhookCatcherStatus {
  running: boolean;
  url?: string;
  port: number;
  totalCount: number;
  events: WebhookEvent[];
  error?: string;
}

export interface WebhookSampleResult {
  ok: boolean;
  event?: WebhookEvent;
  error?: string;
}

export interface WebhookVerifyHMACInput {
  payload: string;
  secret: string;
  signature: string;
  algorithm?: "sha256" | "sha512" | "sha1";
  encoding?: "hex" | "base64";
}

export interface WebhookVerifyHMACResult {
  valid: boolean;
  algorithm: string;
  encoding: string;
  expected: string;
  provided: string;
  matchedFormat?: string;
  error?: string;
}

export interface WebhookReplayInput {
  targetUrl: string;
  method?: string;
  headers?: Record<string, string>;
  body: string;
  count?: number;
  timeoutMs?: number;
}

export interface WebhookReplayAttempt {
  attempt: number;
  statusCode: number;
  status: string;
  durationMs: number;
  bodyPreview?: string;
  error?: string;
}

export interface WebhookReplayResult {
  ok: boolean;
  targetUrl: string;
  count: number;
  idempotentConsistent: boolean;
  attempts: WebhookReplayAttempt[];
  error?: string;
}

export interface CryptoInput {
  operation:
    | "sha256"
    | "sha512"
    | "hmac-sha256"
    | "hmac-sha512"
    | "base64-encode"
    | "base64-decode"
    | "base64url-encode"
    | "base64url-decode";
  input: string;
  secret?: string;
  encoding?: "hex" | "base64";
}

export interface CryptoResult {
  ok: boolean;
  operation: string;
  output: string;
  hex?: string;
  base64?: string;
  error?: string;
}

export interface SafeAIBundleInput {
  title?: string;
  rawText: string;
  maskTokens: boolean;
  maskSecrets: boolean;
  maskPII: boolean;
  maskIPs: boolean;
  locale?: string;
  includePrompt: boolean;
}

export interface SafeAIBundleResult {
  ok: boolean;
  redactedText: string;
  markdown: string;
  totalMasked: number;
  hits: { category: string; count: number }[];
}

export interface UpdateCheckInput {
  manifestUrl?: string;
}

export interface UpdateCheckResult {
  currentVersion: string;
  latestVersion: string;
  updateAvailable: boolean;
  publishedAt?: string;
  notes?: string;
  platform: string;
  assetFile?: string;
  assetUrl?: string;
  assetSize?: number;
  assetSha256?: string;
  downloadPage?: string;
  canSelfUpdate: boolean;
  manifestUrl: string;
  checkedAt: string;
  error?: string;
}

export interface UpdateInstallInput {
  manifestUrl?: string;
}

export interface UpdateInstallResult {
  installed: boolean;
  version?: string;
  restartRequired: boolean;
  restarting: boolean;
  message?: string;
  error?: string;
}

export interface DataDirectoryInfo {
  path: string;
  configured: boolean;
  portable: boolean;
  files: string[];
}

export interface ChooseDataDirectoryInput {
  mode?: "pick" | "use-default";
  environmentsJson?: string;
  settingsJson?: string;
}

export interface ChooseDataDirectoryResult {
  path: string;
  configured: boolean;
  canceled: boolean;
  loadedExisting: boolean;
  environmentsJson?: string;
  settingsJson?: string;
  error?: string;
}

export interface WorkspaceFilesSnapshot {
  path: string;
  configured: boolean;
  environmentsJson?: string;
  settingsJson?: string;
  error?: string;
}

export interface SaveWorkspaceFilesInput {
  environmentsJson?: string;
  settingsJson?: string;
}

export interface SaveWorkspaceFilesResult {
  saved: boolean;
  path?: string;
  error?: string;
}
