import { localizedBootstrapEnvironmentName } from "./bootstrap.js";
import { isSecretKey } from "./secrets.js";
import type { BootstrapData, EnvironmentSummary } from "./types.js";
import type { CustomEnvironment, WorkspaceState } from "../stores/workspace.js";

export interface ResolvedEnvironmentEntry extends EnvironmentSummary {
  isCustom: boolean;
}

export interface ResolvedWorkspaceVariables {
  environmentID: string;
  environmentName: string;
  isCustom: boolean;
  globalValues: Record<string, string>;
  environmentValues: Record<string, string>;
  values: Record<string, string>;
  overridden: ReadonlySet<string>;
  globalKeys: ReadonlySet<string>;
}

export function allWorkspaceEnvironments(
  bootstrap: BootstrapData,
  state: Pick<WorkspaceState, "customEnvironments">,
): ResolvedEnvironmentEntry[] {
  const builtIns: ResolvedEnvironmentEntry[] = bootstrap.environments.map(
    (environment) => ({
      ...environment,
      isCustom: false,
    }),
  );
  const custom: ResolvedEnvironmentEntry[] = (
    state.customEnvironments ?? []
  ).map((environment) => ({
    id: environment.id,
    name: environment.name,
    variables: { ...environment.variables },
    isCustom: true,
  }));
  return [...builtIns, ...custom];
}

export function environmentVariablesForEntry(
  entry: ResolvedEnvironmentEntry,
  overrides: Readonly<Record<string, Readonly<Record<string, string>>>>,
): Record<string, string> {
  return {
    ...(entry.variables ?? {}),
    ...(overrides[entry.id] ?? {}),
  };
}

export function resolveWorkspaceVariables(
  bootstrap: BootstrapData,
  state: Pick<
    WorkspaceState,
    | "activeEnvironmentID"
    | "environmentVariables"
    | "customEnvironments"
    | "globalVariables"
  >,
): ResolvedWorkspaceVariables {
  const environments = allWorkspaceEnvironments(bootstrap, state);
  const environment =
    environments.find(
      (candidate) => candidate.id === state.activeEnvironmentID,
    ) ?? environments[0];
  const environmentID = environment?.id ?? "none";
  const globalValues = { ...(state.globalVariables ?? {}) };
  const overrides = state.environmentVariables[environmentID] ?? {};
  const environmentValues = {
    ...(environment?.variables ?? {}),
    ...overrides,
  };
  const values: Record<string, string> = {
    ...globalValues,
    ...environmentValues,
  };
  const globalKeys = new Set<string>(
    Object.keys(globalValues).filter(
      (key) => !Object.prototype.hasOwnProperty.call(environmentValues, key),
    ),
  );
  const environmentName = environment
    ? environment.isCustom
      ? environment.name
      : localizedBootstrapEnvironmentName(environment)
    : "";

  return {
    environmentID,
    environmentName,
    isCustom: Boolean(environment?.isCustom),
    globalValues,
    environmentValues,
    values,
    overridden: new Set(Object.keys(overrides)),
    globalKeys,
  };
}

export interface ParsedEnvironmentTransfer {
  environments: Array<{ name: string; variables: Record<string, string> }>;
  globals: Record<string, string>;
}

function extractVariablesRecord(input: unknown): Record<string, string> {
  const result: Record<string, string> = {};
  if (Array.isArray(input)) {
    for (const item of input) {
      if (!item || typeof item !== "object") continue;
      const candidate = item as Record<string, unknown>;
      if (candidate.enabled === false) continue;
      const key = typeof candidate.key === "string" ? candidate.key.trim() : "";
      if (!key) continue;
      const value =
        typeof candidate.value === "string"
          ? candidate.value
          : candidate.value !== undefined && candidate.value !== null
            ? String(candidate.value)
            : "";
      result[key] = value;
    }
    return result;
  }
  if (input && typeof input === "object") {
    for (const [rawKey, rawValue] of Object.entries(
      input as Record<string, unknown>,
    )) {
      const key = rawKey.trim();
      if (!key) continue;
      if (
        rawValue &&
        typeof rawValue === "object" &&
        "value" in (rawValue as Record<string, unknown>)
      ) {
        const entry = rawValue as Record<string, unknown>;
        if (entry.enabled === false) continue;
        result[key] =
          typeof entry.value === "string"
            ? entry.value
            : entry.value !== undefined && entry.value !== null
              ? String(entry.value)
              : "";
      } else {
        result[key] =
          typeof rawValue === "string"
            ? rawValue
            : rawValue !== undefined && rawValue !== null
              ? String(rawValue)
              : "";
      }
    }
  }
  return result;
}

function parseSingleEnvironmentObject(
  candidate: unknown,
): { name: string; variables: Record<string, string> } | undefined {
  if (!candidate || typeof candidate !== "object" || Array.isArray(candidate)) {
    return undefined;
  }
  const obj = candidate as Record<string, unknown>;
  const name = typeof obj.name === "string" ? obj.name.trim() : "";
  if (!name) return undefined;
  if (Array.isArray(obj.values)) {
    return { name, variables: extractVariablesRecord(obj.values) };
  }
  if (obj.variables && typeof obj.variables === "object") {
    return { name, variables: extractVariablesRecord(obj.variables) };
  }
  return { name, variables: {} };
}

export function parseEnvironmentTransfer(
  rawText: string,
): ParsedEnvironmentTransfer | undefined {
  let parsed: unknown;
  try {
    parsed = JSON.parse(rawText);
  } catch {
    return undefined;
  }
  if (!parsed || typeof parsed !== "object") return undefined;

  const environments: Array<{ name: string; variables: Record<string, string> }> =
    [];
  const globals: Record<string, string> = {};

  if (Array.isArray(parsed)) {
    for (const item of parsed) {
      const env = parseSingleEnvironmentObject(item);
      if (env) environments.push(env);
    }
    return environments.length > 0 ? { environments, globals } : undefined;
  }

  const root = parsed as Record<string, unknown>;

  if (root._postman_variable_scope === "globals" && Array.isArray(root.values)) {
    Object.assign(globals, extractVariablesRecord(root.values));
    return { environments, globals };
  }

  if (root.globals && typeof root.globals === "object") {
    Object.assign(globals, extractVariablesRecord(root.globals));
  }

  if (Array.isArray(root.environments)) {
    for (const item of root.environments) {
      const env = parseSingleEnvironmentObject(item);
      if (env) environments.push(env);
    }
    if (environments.length > 0 || Object.keys(globals).length > 0) {
      return { environments, globals };
    }
  }

  const single = parseSingleEnvironmentObject(root);
  if (single) {
    environments.push(single);
    return { environments, globals };
  }

  return undefined;
}

export function serializePostmanEnvironment(
  environment: Pick<CustomEnvironment, "id" | "name" | "variables">,
): string {
  const payload = {
    id: environment.id,
    name: environment.name,
    values: Object.entries(environment.variables).map(([key, value]) => ({
      key,
      value,
      type: isSecretKey(key) ? "secret" : "default",
      enabled: true,
    })),
    _postman_variable_scope: "environment",
    _postman_exported_at: new Date().toISOString(),
    _postman_exported_using: "Validex",
  };
  return JSON.stringify(payload, null, 2);
}

export function serializeEnvironmentBundle(
  environments: readonly Pick<CustomEnvironment, "id" | "name" | "variables">[],
  globals: Readonly<Record<string, string>>,
): string {
  const payload = {
    version: 1,
    exportedAt: new Date().toISOString(),
    exportedBy: "Validex",
    globals: { ...globals },
    environments: environments.map((environment) => ({
      id: environment.id,
      name: environment.name,
      variables: { ...environment.variables },
      values: Object.entries(environment.variables).map(([key, value]) => ({
        key,
        value,
        type: isSecretKey(key) ? "secret" : "default",
        enabled: true,
      })),
    })),
  };
  return JSON.stringify(payload, null, 2);
}
