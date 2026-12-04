import type { KeyValue } from "../../../lib/types.js";

export interface BasicAuthCredentials {
  username: string;
  password: string;
}

export type AuthorizationKind = "none" | "basic" | "header";

function utf8Base64(value: string): string {
  const bytes = new TextEncoder().encode(value);
  let binary = "";
  for (const byte of bytes) binary += String.fromCharCode(byte);
  return btoa(binary);
}

function base64UTF8(value: string): string | undefined {
  try {
    const binary = atob(value);
    const bytes = Uint8Array.from(binary, (character) =>
      character.charCodeAt(0),
    );
    return new TextDecoder("utf-8", { fatal: true }).decode(bytes);
  } catch {
    return undefined;
  }
}

export function basicAuthorizationValue(
  credentials: BasicAuthCredentials,
): string {
  return `Basic ${utf8Base64(
    `${credentials.username}:${credentials.password}`,
  )}`;
}

export function parseBasicAuthorizationValue(
  value: string,
): BasicAuthCredentials | undefined {
  const match = /^Basic\s+([^\s]+)\s*$/i.exec(value.trim());
  if (!match) return undefined;
  const decoded = base64UTF8(match[1]);
  if (decoded === undefined) return undefined;
  const separator = decoded.indexOf(":");
  if (separator < 0) return undefined;
  return {
    username: decoded.slice(0, separator),
    password: decoded.slice(separator + 1),
  };
}

export function isValidBasicAuthUsername(username: string): boolean {
  return username.length > 0 && !username.includes(":");
}

export function authorizationKind(
  headers: readonly KeyValue[],
): AuthorizationKind {
  const authorizationHeaders = headers.filter(
    (header) => header.key.trim().toLowerCase() === "authorization",
  );
  if (authorizationHeaders.length === 0) return "none";
  if (authorizationHeaders.length !== 1) return "header";
  const [header] = authorizationHeaders;
  return parseBasicAuthorizationValue(header.value) ||
    (header.source === "Generated" && header.value.trim() === "")
    ? "basic"
    : "header";
}
