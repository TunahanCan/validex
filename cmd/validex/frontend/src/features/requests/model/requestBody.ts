import { methodAllowsBody } from "../../../lib/http.js";
import type { HTTPMethod, KeyValue } from "../../../lib/types.js";

export const AUTOMATIC_JSON_CONTENT_TYPE = "application/json";
export const AUTOMATIC_JSON_HEADER_ID_PREFIX = "auto-json-content-type-";
export const REQUEST_BODY_LIVE_MAX_CHARACTERS = 256 << 10;
export const REQUEST_BODY_LIVE_MAX_LINES = 10_000;

export type RequestBodyKind = "empty" | "json" | "raw";
export type RequestBodyValidity =
  | "empty"
  | "valid"
  | "invalid"
  | "neutral"
  | "skipped";

export interface RequestBodyAnalysis {
  kind: RequestBodyKind;
  validity: RequestBodyValidity;
  lineCount: number;
  characterCount: number;
  byteCount: number;
  previewLimited: boolean;
}

export interface AutomaticJSONHeaderOptions {
  method: HTTPMethod;
  body: string;
  id: string;
  description?: string;
  maxJSONCharacters?: number;
}

function trimmedHeaderName(header: Pick<KeyValue, "key">): string {
  return header.key.trim().toLowerCase();
}

export function isContentTypeHeader(
  header: Pick<KeyValue, "key">,
): boolean {
  return trimmedHeaderName(header) === "content-type";
}

export function effectiveContentTypeHeader(
  headers: readonly KeyValue[],
): KeyValue | undefined {
  return (
    headers.find((header) => header.enabled && isContentTypeHeader(header)) ??
    headers.find(isContentTypeHeader)
  );
}

export function isAutomaticJSONContentTypeHeader(header: KeyValue): boolean {
  return (
    header.id.startsWith(AUTOMATIC_JSON_HEADER_ID_PREFIX) &&
    header.source === "Generated" &&
    isContentTypeHeader(header) &&
    header.value.trim().toLowerCase() === AUTOMATIC_JSON_CONTENT_TYPE
  );
}

export function isValidJSONBody(body: string): boolean {
  const trimmed = body.trim();
  if (!trimmed) return false;
  try {
    JSON.parse(trimmed);
    return true;
  } catch {
    return false;
  }
}

function limitedAnalysis(
  body: string,
  firstCharacter = "",
): RequestBodyAnalysis {
  return {
    kind:
      firstCharacter === "{" || firstCharacter === "[" ? "json" : "raw",
    validity: "skipped",
    lineCount: 1,
    characterCount: body.length,
    byteCount: body.length,
    previewLimited: true,
  };
}

export function analyzeRequestBody(body: string): RequestBodyAnalysis {
  if (body.length > REQUEST_BODY_LIVE_MAX_CHARACTERS) {
    const sample = body.slice(0, 4_096).trimStart();
    return limitedAnalysis(body, sample[0]);
  }

  let characterCount = 0;
  let lineCount = 1;
  let firstCharacter = "";
  for (let index = 0; index < body.length; index += 1) {
    const code = body.charCodeAt(index);
    if (
      !firstCharacter &&
      code !== 9 &&
      code !== 10 &&
      code !== 13 &&
      code !== 32
    ) {
      firstCharacter = body[index] ?? "";
    }
    if (code === 13) {
      lineCount += 1;
    } else if (code === 10 && body.charCodeAt(index - 1) !== 13) {
      lineCount += 1;
    }
    if (code >= 0xd800 && code <= 0xdbff) {
      const next = body.charCodeAt(index + 1);
      if (next >= 0xdc00 && next <= 0xdfff) index += 1;
    }
    characterCount += 1;
    if (lineCount > REQUEST_BODY_LIVE_MAX_LINES) {
      return limitedAnalysis(body, firstCharacter);
    }
  }

  const byteCount = new TextEncoder().encode(body).byteLength;
  if (!firstCharacter) {
    return {
      kind: "empty",
      validity: "empty",
      lineCount,
      characterCount,
      byteCount,
      previewLimited: false,
    };
  }
  if (isValidJSONBody(body)) {
    return {
      kind: "json",
      validity: "valid",
      lineCount,
      characterCount,
      byteCount,
      previewLimited: false,
    };
  }
  const looksLikeJSON = firstCharacter === "{" || firstCharacter === "[";
  return {
    kind: looksLikeJSON ? "json" : "raw",
    validity: looksLikeJSON ? "invalid" : "neutral",
    lineCount,
    characterCount,
    byteCount,
    previewLimited: false,
  };
}

/**
 * Keeps the inspectable Generated header in sync with a JSON request body.
 * Any user-controlled Content-Type row, including a disabled one, wins and
 * prevents an implicit replacement.
 */
export function synchronizeAutomaticJSONContentType(
  headers: readonly KeyValue[],
  options: AutomaticJSONHeaderOptions,
): KeyValue[] {
  const automatic = headers.filter(isAutomaticJSONContentTypeHeader);
  const explicit = headers.some(
    (header) =>
      isContentTypeHeader(header) &&
      !isAutomaticJSONContentTypeHeader(header),
  );

  if (explicit) {
    return automatic.length === 0
      ? headers.map((header) => ({ ...header }))
      : headers
          .filter((header) => !isAutomaticJSONContentTypeHeader(header))
          .map((header) => ({ ...header }));
  }

  if (!methodAllowsBody(options.method)) {
    return headers
      .filter(
        (header) =>
          !isAutomaticJSONContentTypeHeader(header) || header.enabled === false,
      )
      .map((header) => ({ ...header }));
  }
  if (
    options.maxJSONCharacters !== undefined &&
    options.body.length > options.maxJSONCharacters
  ) {
    return headers.map((header) => ({ ...header }));
  }

  const shouldGenerate = isValidJSONBody(options.body);
  if (shouldGenerate) {
    if (automatic.length > 0) return headers.map((header) => ({ ...header }));
    return [
      ...headers.map((header) => ({ ...header })),
      {
        id: options.id,
        enabled: true,
        key: "Content-Type",
        value: AUTOMATIC_JSON_CONTENT_TYPE,
        description: options.description,
        source: "Generated",
      },
    ];
  }

  return headers
    .filter(
      (header) =>
        !isAutomaticJSONContentTypeHeader(header) || header.enabled === false,
    )
    .map((header) => ({ ...header }));
}

const singletonRequestHeaderNames = new Set([
  "content-type",
  "authorization",
  "user-agent",
  "referer",
  "origin",
]);

/**
 * Automatically removes redundant duplicate enabled headers (singleton headers
 * like Content-Type/Authorization keep the last enabled entry; identical
 * key+value duplicates are collapsed) while leaving disabled rows untouched.
 */
export function deduplicateEnabledHeaders(
  headers: readonly KeyValue[],
): KeyValue[] {
  const lastEnabledSingletonIndex = new Map<string, number>();
  headers.forEach((header, index) => {
    if (!header.enabled) return;
    const key = header.key.trim().toLowerCase();
    if (!key) return;
    if (singletonRequestHeaderNames.has(key)) {
      lastEnabledSingletonIndex.set(key, index);
    }
  });

  const seenExact = new Set<string>();
  const result: KeyValue[] = [];
  headers.forEach((header, index) => {
    if (!header.enabled) {
      result.push({ ...header });
      return;
    }
    const key = header.key.trim().toLowerCase();
    if (!key) {
      result.push({ ...header });
      return;
    }
    if (singletonRequestHeaderNames.has(key)) {
      if (lastEnabledSingletonIndex.get(key) !== index) return;
      result.push({ ...header });
      return;
    }
    const exactKey = `${key}\u0000${header.value.trim()}`;
    if (seenExact.has(exactKey)) return;
    seenExact.add(exactKey);
    result.push({ ...header });
  });
  return result;
}
