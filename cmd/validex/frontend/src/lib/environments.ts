import { localizedBootstrapEnvironmentName } from "./bootstrap.js";
import { isSecretKey } from "./secrets.js";
import type { BootstrapData, EnvironmentSummary } from "./types.js";
import {
  defaultEnvironmentColor,
  type CustomEnvironment,
  type EnvironmentColor,
  type WorkspaceState,
} from "../stores/workspace.js";

export const ENVIRONMENT_COLORS: readonly EnvironmentColor[] = [
  "emerald",
  "sky",
  "amber",
  "rose",
  "violet",
  "slate",
];

export interface ResolvedEnvironmentEntry extends EnvironmentSummary {
  isCustom: boolean;
  color: EnvironmentColor;
}

export interface ResolvedWorkspaceVariables {
  environmentID: string;
  environmentName: string;
  environmentColor: EnvironmentColor;
  isCustom: boolean;
  globalValues: Record<string, string>;
  environmentValues: Record<string, string>;
  values: Record<string, string>;
  overridden: ReadonlySet<string>;
  globalKeys: ReadonlySet<string>;
  shadowedGlobalKeys: ReadonlySet<string>;
}

export function allWorkspaceEnvironments(
  bootstrap: BootstrapData,
  state: Pick<WorkspaceState, "customEnvironments">,
): ResolvedEnvironmentEntry[] {
  const builtIns: ResolvedEnvironmentEntry[] = bootstrap.environments.map(
    (environment) => ({
      ...environment,
      isCustom: false,
      color:
        environment.id === "none"
          ? "slate"
          : defaultEnvironmentColor(environment.name),
    }),
  );
  const custom: ResolvedEnvironmentEntry[] = (
    state.customEnvironments ?? []
  ).map((environment) => ({
    id: environment.id,
    name: environment.name,
    variables: { ...environment.variables },
    isCustom: true,
    color: environment.color ?? defaultEnvironmentColor(environment.name),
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
  const shadowedGlobalKeys = new Set<string>(
    Object.keys(globalValues).filter((key) =>
      Object.prototype.hasOwnProperty.call(environmentValues, key),
    ),
  );
  const globalKeys = new Set<string>(
    Object.keys(globalValues).filter((key) => !shadowedGlobalKeys.has(key)),
  );
  const environmentName = environment
    ? environment.isCustom
      ? environment.name
      : localizedBootstrapEnvironmentName(environment)
    : "";

  return {
    environmentID,
    environmentName,
    environmentColor: environment?.color ?? "slate",
    isCustom: Boolean(environment?.isCustom),
    globalValues,
    environmentValues,
    values,
    overridden: new Set(Object.keys(overrides)),
    globalKeys,
    shadowedGlobalKeys,
  };
}

/**
 * Parses standard `.env` / `KEY=VALUE` / `export KEY="value"` / `.properties` text
 * into a clean key-value dictionary.
 */
export function parseDotEnv(raw: string): Record<string, string> {
  const result: Record<string, string> = {};
  const lines = raw.replace(/\r\n?/g, "\n").split("\n");
  for (const rawLine of lines) {
    let line = rawLine.trim();
    if (!line || line.startsWith("#") || line.startsWith("//")) continue;
    if (/^export\s+/i.test(line)) {
      line = line.replace(/^export\s+/i, "").trim();
    }
    const sepIndex = line.indexOf("=");
    if (sepIndex <= 0) continue;
    const key = line.slice(0, sepIndex).trim();
    if (!key) continue;
    let value = line.slice(sepIndex + 1).trim();
    if (
      (value.startsWith('"') && value.endsWith('"') && value.length >= 2) ||
      (value.startsWith("'") && value.endsWith("'") && value.length >= 2)
    ) {
      const quote = value[0];
      value = value.slice(1, -1);
      if (quote === '"') {
        value = value
          .replace(/\\n/g, "\n")
          .replace(/\\r/g, "\r")
          .replace(/\\t/g, "\t")
          .replace(/\\"/g, '"')
          .replace(/\\\\/g, "\\");
      }
    } else {
      // Strip trailing unquoted `# comment` preceded by whitespace
      const commentIdx = value.search(/\s+#/);
      if (commentIdx >= 0) {
        value = value.slice(0, commentIdx).trim();
      }
    }
    result[key] = value;
  }
  return result;
}

export function serializeDotEnv(
  variables: Readonly<Record<string, string>>,
  options: { redactSecrets?: boolean } = {},
): string {
  const entries = Object.entries(variables);
  return entries
    .map(([key, rawValue]) => {
      const value =
        options.redactSecrets && isSecretKey(key) ? "" : rawValue;
      const needsQuotes =
        value.includes(" ") ||
        value.includes("#") ||
        value.includes('"') ||
        value.includes("\n") ||
        value.includes("\t");
      if (!needsQuotes) return `${key}=${value}`;
      const escaped = value
        .replace(/\\/g, "\\\\")
        .replace(/"/g, '\\"')
        .replace(/\n/g, "\\n")
        .replace(/\r/g, "\\r")
        .replace(/\t/g, "\\t");
      return `${key}="${escaped}"`;
    })
    .join("\n");
}

export interface ParsedEnvironmentTransfer {
  environments: Array<{
    name: string;
    variables: Record<string, string>;
    color?: EnvironmentColor;
  }>;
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

function parseSingleEnvironmentObject(candidate: unknown):
  | {
      name: string;
      variables: Record<string, string>;
      color?: EnvironmentColor;
    }
  | undefined {
  if (!candidate || typeof candidate !== "object" || Array.isArray(candidate)) {
    return undefined;
  }
  const obj = candidate as Record<string, unknown>;
  const name = typeof obj.name === "string" ? obj.name.trim() : "";
  if (!name) return undefined;
  const color =
    typeof obj.color === "string" &&
    ENVIRONMENT_COLORS.includes(obj.color as EnvironmentColor)
      ? (obj.color as EnvironmentColor)
      : undefined;
  if (Array.isArray(obj.values)) {
    return { name, variables: extractVariablesRecord(obj.values), color };
  }
  if (obj.variables && typeof obj.variables === "object") {
    return { name, variables: extractVariablesRecord(obj.variables), color };
  }
  return { name, variables: {}, color };
}

function envNameFromDotEnvFilename(filename?: string): string {
  if (!filename) return "DotEnv";
  const base = filename.split(/[/\\]/).pop() ?? filename;
  const cleaned = base
    .replace(/^\.env\.?/i, "")
    .replace(/\.env$/i, "")
    .replace(/\.properties$/i, "")
    .replace(/\.txt$/i, "")
    .trim();
  if (!cleaned) return "DotEnv";
  return cleaned.charAt(0).toUpperCase() + cleaned.slice(1);
}

export function parseEnvironmentTransfer(
  rawText: string,
  filename?: string,
): ParsedEnvironmentTransfer | undefined {
  let parsed: unknown;
  try {
    parsed = JSON.parse(rawText);
  } catch {
    const dotEnvVars = parseDotEnv(rawText);
    if (Object.keys(dotEnvVars).length > 0) {
      return {
        environments: [
          {
            name: envNameFromDotEnvFilename(filename),
            variables: dotEnvVars,
          },
        ],
        globals: {},
      };
    }
    return undefined;
  }
  if (!parsed || typeof parsed !== "object") return undefined;

  const environments: ParsedEnvironmentTransfer["environments"] = [];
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
  environment: Pick<CustomEnvironment, "id" | "name" | "variables" | "color">,
  options: { redactSecrets?: boolean } = {},
): string {
  const payload = {
    id: environment.id,
    name: environment.name,
    color: environment.color,
    values: Object.entries(environment.variables).map(([key, value]) => ({
      key,
      value: options.redactSecrets && isSecretKey(key) ? "" : value,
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
  environments: readonly Pick<
    CustomEnvironment,
    "id" | "name" | "variables" | "color"
  >[],
  globals: Readonly<Record<string, string>>,
  options: { redactSecrets?: boolean } = {},
): string {
  const mapVars = (vars: Readonly<Record<string, string>>) =>
    Object.fromEntries(
      Object.entries(vars).map(([k, v]) => [
        k,
        options.redactSecrets && isSecretKey(k) ? "" : v,
      ]),
    );
  const payload = {
    version: 1,
    exportedAt: new Date().toISOString(),
    exportedBy: "Validex",
    secretsRedacted: Boolean(options.redactSecrets),
    globals: mapVars(globals),
    environments: environments.map((environment) => {
      const safeVars = mapVars(environment.variables);
      return {
        id: environment.id,
        name: environment.name,
        color: environment.color,
        variables: safeVars,
        values: Object.entries(safeVars).map(([key, value]) => ({
          key,
          value,
          type: isSecretKey(key) ? "secret" : "default",
          enabled: true,
        })),
      };
    }),
  };
  return JSON.stringify(payload, null, 2);
}
