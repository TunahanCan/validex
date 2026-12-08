import { isValidHTTPMethod } from "./http.js";
import { isMaskedSecretValue } from "./secrets.js";
import {
  evaluateDynamicVariable,
  isDynamicVariableKey,
  replaceTemplateVariables,
  templateVariableReferences,
} from "./templateVariables.js";
import type { HTTPMethod, RequestTab } from "./types.js";

export const REQUEST_URL_VALIDATION_CODE = {
  REQUIRED: "url_required",
  WHITESPACE: "url_whitespace",
  SCHEME: "url_scheme",
  HTTP_ONLY: "url_http_only",
  USER_INFO: "url_user_info",
  FRAGMENT: "url_fragment",
  INVALID: "url_invalid",
} as const;

export type RequestURLValidationCode =
  (typeof REQUEST_URL_VALIDATION_CODE)[keyof typeof REQUEST_URL_VALIDATION_CODE];

const requestURLValidationMessages: Readonly<
  Record<RequestURLValidationCode, string>
> = {
  [REQUEST_URL_VALIDATION_CODE.REQUIRED]: "Request URL gerekli.",
  [REQUEST_URL_VALIDATION_CODE.WHITESPACE]:
    "URL başında veya sonunda boşluk içeremez.",
  [REQUEST_URL_VALIDATION_CODE.SCHEME]:
    "URL açıkça http:// veya https:// ile başlamalı.",
  [REQUEST_URL_VALIDATION_CODE.HTTP_ONLY]:
    "Yalnızca HTTP ve HTTPS URL’leri desteklenir.",
  [REQUEST_URL_VALIDATION_CODE.USER_INFO]:
    "URL kullanıcı bilgisi içeremez. Kimlik doğrulamayı Headers üzerinden yönetin.",
  [REQUEST_URL_VALIDATION_CODE.FRAGMENT]:
    "URL fragment (#…) içeremez.",
  [REQUEST_URL_VALIDATION_CODE.INVALID]:
    "Geçerli bir HTTP veya HTTPS URL’si girin.",
};

function stripSurroundingQuotes(value: string): string {
  if (
    value.length >= 2 &&
    ((value.startsWith('"') && value.endsWith('"')) ||
      (value.startsWith("'") && value.endsWith("'")) ||
      (value.startsWith("`") && value.endsWith("`")))
  ) {
    return value.slice(1, -1).trim();
  }
  return value;
}

function encodeBareSpacesOutsideVariables(value: string): string {
  if (!value.includes(" ")) return value;
  const parts: string[] = [];
  let cursor = 0;
  for (const ref of templateVariableReferences(value)) {
    if (ref.start > cursor) {
      parts.push(value.slice(cursor, ref.start).replace(/ /g, "%20"));
    }
    parts.push(ref.raw);
    cursor = ref.end;
  }
  if (cursor < value.length) {
    parts.push(value.slice(cursor).replace(/ /g, "%20"));
  }
  return parts.join("");
}

function defaultSchemeForBareHost(candidate: string): "http://" | "https://" | undefined {
  if (!candidate || candidate.startsWith("{{") || candidate.startsWith("?") || candidate.startsWith("/")) {
    return undefined;
  }
  // Already has an explicit scheme like http://, https://, ftp://, ws://
  if (/^[a-zA-Z][a-zA-Z0-9+.-]*:\/\//.test(candidate)) {
    return undefined;
  }
  const authority = candidate.split(/[/?#]/, 1)[0] ?? "";
  if (!authority) return undefined;
  // Localhost, IPv4, IPv6 bracketed, or explicit host:port -> default http://
  if (
    /^localhost(?::\d+)?$/i.test(authority) ||
    /^\[[^\]]+\](?::\d+)?$/.test(authority) ||
    /^\d{1,3}(?:\.\d{1,3}){3}(?::\d+)?$/.test(authority) ||
    /^[a-zA-Z0-9-]+(?:\.[a-zA-Z0-9-]+)*:\d+$/.test(authority)
  ) {
    return "http://";
  }
  // Standard domain name (e.g. api.example.com/orders) -> default https://
  if (/^[a-zA-Z0-9-]+(?:\.[a-zA-Z0-9-]+)+$/.test(authority)) {
    return "https://";
  }
  return undefined;
}

/**
 * Cleans common copy-paste artifacts from request URLs so users never hit
 * frustrating validation errors for trailing spaces, newlines, quotes,
 * missing http(s):// on bare hosts/IPs, fragments, or unencoded spaces.
 */
export function normalizeRequestURL(raw: string): string {
  if (!raw) return "";
  let cleaned = raw.replace(/[\r\n\t]+/g, "").trim();
  cleaned = stripSurroundingQuotes(cleaned);
  if (!cleaned) return "";

  const hashIndex = cleaned.indexOf("#");
  if (hashIndex >= 0) {
    cleaned = cleaned.slice(0, hashIndex).trimEnd();
  }

  const scheme = defaultSchemeForBareHost(cleaned);
  if (scheme) {
    cleaned = `${scheme}${cleaned}`;
  }

  cleaned = encodeBareSpacesOutsideVariables(cleaned);
  return cleaned;
}

function requestURLValidationCandidate(value: string): string {
  return replaceTemplateVariables(value, (reference) =>
    reference.start === 0 ? "https://validex.invalid" : "validex",
  );
}

export function requestURLValidationCode(
  value: string,
): RequestURLValidationCode | undefined {
  const candidate = value;
  if (!candidate) return REQUEST_URL_VALIDATION_CODE.REQUIRED;
  if (candidate.trim() !== candidate) {
    return REQUEST_URL_VALIDATION_CODE.WHITESPACE;
  }
  if (!/^https?:\/\//i.test(candidate)) {
    return REQUEST_URL_VALIDATION_CODE.SCHEME;
  }
  try {
    const parsed = new URL(candidate);
    if (!["http:", "https:"].includes(parsed.protocol)) {
      return REQUEST_URL_VALIDATION_CODE.HTTP_ONLY;
    }
    if (parsed.username || parsed.password) {
      return REQUEST_URL_VALIDATION_CODE.USER_INFO;
    }
    if (candidate.includes("#")) {
      return REQUEST_URL_VALIDATION_CODE.FRAGMENT;
    }
  } catch {
    return REQUEST_URL_VALIDATION_CODE.INVALID;
  }
  return undefined;
}

// requestURLValidationMessage keeps the form-schema boundary compatible while
// presentation code consumes the stable code above and localizes it directly.
export function requestURLValidationMessage(value: string): string | undefined {
  const code = requestURLValidationCode(value);
  return code ? requestURLValidationMessages[code] : undefined;
}

const headerSources = new Set([
  "Manual",
  "OpenAPI",
  "Environment",
  "Extracted",
  "Generated",
]);

export interface RequestFormValues {
  method: HTTPMethod;
  url: string;
  body: string;
  headers: RequestTab["headers"];
  timeoutMs: number;
}

interface ValidationIssue {
  field: keyof RequestFormValues | "root";
  message: string;
}

type RequestParseResult =
  | { success: true; data: RequestFormValues }
  | { success: false; error: { issues: ValidationIssue[] } };

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === "object" && value !== null && !Array.isArray(value);
}

function requestValidationIssues(value: unknown): ValidationIssue[] {
  if (!isRecord(value)) {
    return [{ field: "root", message: "Request verisi geçersiz." }];
  }

  const issues: ValidationIssue[] = [];
  if (!isValidHTTPMethod(value.method)) {
    issues.push({ field: "method", message: "HTTP metodu geçersiz." });
  }
  if (typeof value.url !== "string") {
    issues.push({ field: "url", message: "Request URL gerekli." });
  } else {
    const message = requestURLValidationMessage(
      requestURLValidationCandidate(value.url),
    );
    if (message) issues.push({ field: "url", message });
  }
  if (typeof value.body !== "string") {
    issues.push({ field: "body", message: "Request body metin olmalı." });
  }
  if (
    !Number.isInteger(value.timeoutMs) ||
    (value.timeoutMs as number) <= 0 ||
    (value.timeoutMs as number) > 86_400_000
  ) {
    issues.push({
      field: "timeoutMs",
      message: "Timeout 1 ile 86400000 ms arasında olmalı.",
    });
  }
  if (
    !Array.isArray(value.headers) ||
    value.headers.some(
      (header) =>
        !isRecord(header) ||
        typeof header.id !== "string" ||
        typeof header.enabled !== "boolean" ||
        typeof header.key !== "string" ||
        typeof header.value !== "string" ||
        (header.description !== undefined &&
          typeof header.description !== "string") ||
        (header.source !== undefined &&
          (typeof header.source !== "string" ||
            !headerSources.has(header.source))),
    )
  ) {
    issues.push({ field: "headers", message: "Request header verisi geçersiz." });
  }
  return issues;
}

export const requestSchema = {
  safeParse(value: unknown): RequestParseResult {
    const issues = requestValidationIssues(value);
    if (issues.length > 0) return { success: false, error: { issues } };
    return { success: true, data: value as RequestFormValues };
  },
};

export function missingVariables(
  value: string,
  variables: Record<string, string>,
): string[] {
  const missing = new Set<string>();
  for (const { key } of templateVariableReferences(value)) {
    const candidate = variables[key];
    if (
      (!candidate || isMaskedSecretValue(candidate)) &&
      !isDynamicVariableKey(key)
    ) {
      missing.add(key);
    }
  }
  return [...missing].sort();
}

export function resolveVariableReferences(
  value: string,
  variables: Record<string, string>,
): string {
  return replaceTemplateVariables(
    value,
    (reference) =>
      variables[reference.key] ??
      evaluateDynamicVariable(reference.key) ??
      reference.raw,
  );
}
