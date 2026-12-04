import type {
  ContractCheckResult,
  ImportSpecResult,
  JWTVerificationResult,
  MockServerSnapshot,
  ResponseEnvelope,
  SendResult,
  SSEResult,
} from "./types.js";

function listOrEmpty<T>(value: T[] | null | undefined): T[] {
  return Array.isArray(value) ? value : [];
}

function recordOrEmpty<T>(
  value: Record<string, T> | null | undefined,
): Record<string, T> {
  return value && typeof value === "object" && !Array.isArray(value)
    ? value
    : {};
}

export function normalizeSendResult(result: SendResult): SendResult {
  if (!result.response) return result;
  const response = result.response;
  const body = typeof response.body === "string" ? response.body : "";
  const rawBody = (response as Partial<ResponseEnvelope>).rawBody;
  return {
    ...result,
    response: {
      ...response,
      body,
      rawBody: typeof rawBody === "string" ? rawBody : body,
      headers: recordOrEmpty(response.headers),
      cookies: listOrEmpty(response.cookies),
      timeline: listOrEmpty(response.timeline),
    },
  };
}

// Native bridge bindings are not runtime type checks. These adapters keep
// required UI collections stable across errors and desktop/web version skew.
export function normalizeImportSpecResult(
  result: ImportSpecResult,
): ImportSpecResult {
  return {
    ...result,
    endpoints: listOrEmpty(result.endpoints).map((endpoint) => ({
      ...endpoint,
      tags: listOrEmpty(endpoint.tags),
    })),
  };
}

export function normalizeContractCheckResult(
  result: ContractCheckResult,
): ContractCheckResult {
  return { ...result, findings: listOrEmpty(result.findings) };
}

export function normalizeMockServerSnapshot(
  result: MockServerSnapshot,
): MockServerSnapshot {
  return {
    ...result,
    routes: listOrEmpty(result.routes).map((route) => ({
      ...route,
      headers: recordOrEmpty(route.headers),
    })),
    hits: listOrEmpty(result.hits),
  };
}

export function normalizeSSEResult(result: SSEResult): SSEResult {
  return {
    ...result,
    headers: recordOrEmpty(result.headers),
    events: listOrEmpty(result.events),
  };
}

export function normalizeJWTVerificationResult(
  result: JWTVerificationResult,
): JWTVerificationResult {
  const status = ["verified", "failed", "unsupported", "not_configured"].includes(
    result.status,
  )
    ? result.status
    : "failed";
  return {
    ...result,
    status: status as JWTVerificationResult["status"],
    signatureVerified: result.signatureVerified === true,
    claimsMatched: result.claimsMatched === true,
    findings: listOrEmpty(result.findings),
  };
}
