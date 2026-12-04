const templateVariableExpression =
  /\{\{\s*([A-Za-z_][A-Za-z0-9_.-]*)\s*\}\}/g;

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
