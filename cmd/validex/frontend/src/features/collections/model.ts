import type { HTTPMethod, KeyValue, RequestTab } from "../../lib/types.js";

export const COLLECTION_NAME_LENGTH_LIMITS = [1, 80] as const;
export const SAVED_REQUEST_NAME_LENGTH_LIMITS = [1, 120] as const;

export type NameLengthLimits =
  | typeof COLLECTION_NAME_LENGTH_LIMITS
  | typeof SAVED_REQUEST_NAME_LENGTH_LIMITS;

export interface RequestCollection {
  id: string;
  name: string;
  folders?: string[][];
  createdAt: string;
  updatedAt: string;
  sortOrder: number;
}

export interface SavedRequest {
  id: string;
  collectionId: string;
  folderPath?: string[];
  literalValues?: boolean;
  insecureSkipVerify?: boolean;
  name: string;
  method: HTTPMethod;
  url: string;
  headers: KeyValue[];
  body: string;
  createdAt: string;
  updatedAt: string;
  sortOrder: number;
}

export type SavedRequestSnapshot = Pick<
  RequestTab,
  | "name"
  | "method"
  | "url"
  | "headers"
  | "body"
  | "literalValues"
  | "insecureSkipVerify"
> & {
  folderPath?: string[];
};

export function normalizeFolderPath(value: unknown): string[] | undefined {
  if (!Array.isArray(value)) return undefined;
  const cleaned = value
    .filter((segment): segment is string => typeof segment === "string")
    .map((segment) => segment.trim().replace(/\s+/g, " ").slice(0, COLLECTION_NAME_LENGTH_LIMITS[1]))
    .filter((segment) => segment.length > 0)
    .slice(0, 10);
  return cleaned.length > 0 ? cleaned : undefined;
}

export function folderPathKey(path: readonly string[]): string {
  return JSON.stringify(path);
}

export function folderPathMatchesPrefix(
  path: readonly string[] | undefined,
  prefix: readonly string[],
): boolean {
  if (!path || prefix.length === 0 || path.length < prefix.length) {
    return false;
  }
  for (let i = 0; i < prefix.length; i += 1) {
    if (path[i] !== prefix[i]) return false;
  }
  return true;
}

export function parseFolderPathInput(raw: string): string[] | undefined {
  const segments = raw
    .split(/[\\/]+/)
    .map((segment) => segment.trim().replace(/\s+/g, " "))
    .filter((segment) => segment.length > 0);
  return normalizeFolderPath(segments);
}

export function normalizeCollectionFolders(
  value: unknown,
): string[][] | undefined {
  if (!Array.isArray(value)) return undefined;
  const seen = new Set<string>();
  const folders: string[][] = [];
  for (const item of value) {
    const normalized = normalizeFolderPath(item);
    if (!normalized) continue;
    const key = folderPathKey(normalized);
    if (seen.has(key)) continue;
    seen.add(key);
    folders.push(normalized);
  }
  return folders.length > 0 ? folders : undefined;
}

export type OpenRequestSnapshot = SavedRequestSnapshot &
  Required<Pick<RequestTab, "savedRequestId" | "collectionId">>;

export function normalizedLibraryName(
  value: string,
  limits: NameLengthLimits,
): string | undefined {
  const normalized = value.trim().replace(/\s+/g, " ");
  const [minimum, maximum] = limits;
  if (normalized.length < minimum || normalized.length > maximum) {
    return undefined;
  }
  return normalized;
}

export function duplicatedLibraryName(
  sourceName: string,
  rawSuffix: string,
  limits: NameLengthLimits,
): string | undefined {
  const suffix = rawSuffix.trim().replace(/\s+/g, " ");
  if (!suffix) return undefined;
  const maximum = limits[1];
  const availableSourceLength = maximum - suffix.length - 1;
  if (availableSourceLength < limits[0]) return undefined;
  const source = sourceName.slice(0, availableSourceLength).trimEnd();
  return normalizedLibraryName(`${source} ${suffix}`, limits);
}

export function cloneRequestHeaders(
  headers: readonly KeyValue[],
): KeyValue[] {
  return headers.map((header) => ({ ...header }));
}

export function createOpenRequestSnapshot(
  request: SavedRequest,
): OpenRequestSnapshot {
  const folderPath = normalizeFolderPath(request.folderPath);
  return {
    savedRequestId: request.id,
    collectionId: request.collectionId,
    ...(folderPath ? { folderPath } : {}),
    literalValues: request.literalValues,
    insecureSkipVerify: request.insecureSkipVerify,
    name: request.name,
    method: request.method,
    url: request.url,
    headers: cloneRequestHeaders(request.headers),
    body: request.body,
  };
}

export function bySortOrder<
  T extends Pick<RequestCollection | SavedRequest, "sortOrder" | "createdAt">,
>(left: T, right: T): number {
  return (
    left.sortOrder - right.sortOrder ||
    left.createdAt.localeCompare(right.createdAt)
  );
}
