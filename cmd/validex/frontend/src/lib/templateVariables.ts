const templateVariableExpression =
  /\{\{\s*(\$?[A-Za-z_][A-Za-z0-9_.-]*)\s*\}\}/g;

export interface DynamicVariableSpec {
  readonly key: string;
  readonly token: string;
  readonly sample: () => string;
}

function randomHex(byteCount: number): string {
  const bytes = new Uint8Array(byteCount);
  if (typeof crypto !== "undefined" && typeof crypto.getRandomValues === "function") {
    crypto.getRandomValues(bytes);
  } else {
    for (let i = 0; i < byteCount; i += 1) {
      bytes[i] = Math.floor(Math.random() * 256);
    }
  }
  return [...bytes].map((b) => b.toString(16).padStart(2, "0")).join("");
}

export const DYNAMIC_VARIABLE_SPECS: readonly DynamicVariableSpec[] = [
  {
    key: "$uuid",
    token: "{{$uuid}}",
    sample: () =>
      typeof crypto !== "undefined" && typeof crypto.randomUUID === "function"
        ? crypto.randomUUID()
        : `${randomHex(4)}-${randomHex(2)}-4${randomHex(2).slice(1)}-a${randomHex(2).slice(1)}-${randomHex(6)}`,
  },
  {
    key: "$guid",
    token: "{{$guid}}",
    sample: () =>
      typeof crypto !== "undefined" && typeof crypto.randomUUID === "function"
        ? crypto.randomUUID()
        : `${randomHex(4)}-${randomHex(2)}-4${randomHex(2).slice(1)}-a${randomHex(2).slice(1)}-${randomHex(6)}`,
  },
  {
    key: "$timestamp",
    token: "{{$timestamp}}",
    sample: () => String(Math.floor(Date.now() / 1000)),
  },
  {
    key: "$timestampMs",
    token: "{{$timestampMs}}",
    sample: () => String(Date.now()),
  },
  {
    key: "$isoTimestamp",
    token: "{{$isoTimestamp}}",
    sample: () => new Date().toISOString(),
  },
  {
    key: "$randomInt",
    token: "{{$randomInt}}",
    sample: () => String(Math.floor(Math.random() * 99999) + 1),
  },
  {
    key: "$randomEmail",
    token: "{{$randomEmail}}",
    sample: () => `dev-${randomHex(4)}@example.test`,
  },
  {
    key: "$randomString",
    token: "{{$randomString}}",
    sample: () => randomHex(6),
  },
];

const dynamicVariableMap = new Map<string, DynamicVariableSpec>(
  DYNAMIC_VARIABLE_SPECS.map((spec) => [spec.key, spec]),
);

export function isDynamicVariableKey(key: string): boolean {
  return dynamicVariableMap.has(key);
}

export function evaluateDynamicVariable(key: string): string | undefined {
  return dynamicVariableMap.get(key)?.sample();
}

export interface TemplateVariableTextSegment {
  kind: "text";
  value: string;
}

export interface TemplateVariableReferenceSegment {
  kind: "variable";
  raw: string;
  key: string;
  start: number;
  end: number;
}

export type TemplateVariableSegment =
  | TemplateVariableTextSegment
  | TemplateVariableReferenceSegment;

export function templateVariableSegments(
  value: string,
): TemplateVariableSegment[] {
  const segments: TemplateVariableSegment[] = [];
  let cursor = 0;

  for (const match of value.matchAll(templateVariableExpression)) {
    const start = match.index;
    if (start > cursor) {
      segments.push({ kind: "text", value: value.slice(cursor, start) });
    }
    const raw = match[0];
    segments.push({
      kind: "variable",
      raw,
      key: match[1],
      start,
      end: start + raw.length,
    });
    cursor = start + raw.length;
  }

  if (cursor < value.length) {
    segments.push({ kind: "text", value: value.slice(cursor) });
  }
  return segments;
}

export function templateVariableReferences(
  value: string,
): TemplateVariableReferenceSegment[] {
  return templateVariableSegments(value).filter(
    (segment): segment is TemplateVariableReferenceSegment =>
      segment.kind === "variable",
  );
}

export function replaceTemplateVariables(
  value: string,
  replacement: (reference: TemplateVariableReferenceSegment) => string,
): string {
  return templateVariableSegments(value)
    .map((segment) =>
      segment.kind === "text" ? segment.value : replacement(segment),
    )
    .join("");
}
