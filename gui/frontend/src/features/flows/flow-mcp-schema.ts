import type { MCPToolResult } from '../../../bindings/github.com/ur-wesley/fabrik/cli/internal/connectors/models';

export interface SchemaParamHint {
  readonly name: string;
  readonly type: string;
  readonly required: boolean;
  readonly description: string;
  readonly defaultValue?: unknown;
}

export function isPlainRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === 'object' && value !== null && !Array.isArray(value);
}

function parseInputSchema(raw: unknown): Record<string, unknown> | null {
  if (isPlainRecord(raw)) {
    return raw;
  }
  if (typeof raw === 'string' && raw.trim() !== '') {
    try {
      const parsed: unknown = JSON.parse(raw);
      return isPlainRecord(parsed) ? parsed : null;
    } catch {
      return null;
    }
  }
  return null;
}

function readSchemaType(propRaw: Record<string, unknown>): string {
  if (typeof propRaw['type'] === 'string') {
    return propRaw['type'];
  }
  if (Array.isArray(propRaw['type'])) {
    return propRaw['type'].filter((t): t is string => typeof t === 'string').join(' | ');
  }
  return 'any';
}

export function extractSchemaParams(rawSchema: unknown): readonly SchemaParamHint[] {
  const schema = parseInputSchema(rawSchema);
  if (schema === null || !isPlainRecord(schema['properties'])) {
    return [];
  }
  const requiredSet = new Set<string>(
    Array.isArray(schema['required'])
      ? schema['required'].filter((v): v is string => typeof v === 'string')
      : [],
  );
  const out: SchemaParamHint[] = [];
  for (const [name, propRaw] of Object.entries(schema['properties'])) {
    if (!isPlainRecord(propRaw)) {
      continue;
    }
    const type = readSchemaType(propRaw);
    const description = typeof propRaw['description'] === 'string' ? propRaw['description'] : '';
    out.push({
      name,
      type,
      required: requiredSet.has(name),
      description,
      defaultValue: propRaw['default'],
    });
  }
  return out;
}

export function buildSchemaTemplate(rawSchema: unknown): Record<string, unknown> {
  const params = extractSchemaParams(rawSchema);
  const template: Record<string, unknown> = {};
  for (const param of params) {
    if (param.defaultValue !== undefined) {
      template[param.name] = param.defaultValue;
      continue;
    }
    const primaryType = param.type.split('|')[0]?.trim().toLowerCase() ?? 'string';
    switch (primaryType) {
      case 'number':
      case 'integer':
        template[param.name] = 0;
        break;
      case 'boolean':
        template[param.name] = false;
        break;
      case 'array':
        template[param.name] = [];
        break;
      case 'object':
        template[param.name] = {};
        break;
      default:
        template[param.name] = '';
    }
  }
  return template;
}

export function formatMCPResult(result: MCPToolResult): string {
  const parts: string[] = [];
  for (const item of result.content ?? []) {
    if (item.text !== undefined && item.text !== '') {
      parts.push(item.text);
    } else if (item.uri !== undefined && item.uri !== '') {
      parts.push(`[${item.type}] ${item.uri}`);
    } else if (item.resource?.text !== undefined && item.resource.text !== '') {
      parts.push(item.resource.text);
    } else if (item.mime_type !== undefined && item.mime_type !== '') {
      parts.push(`[${item.type}: ${item.mime_type}]`);
    }
  }
  if (parts.length > 0) {
    return parts.join('\n');
  }
  if (result.structured_content !== undefined) {
    return JSON.stringify(result.structured_content, null, 2);
  }
  return '(empty result)';
}
