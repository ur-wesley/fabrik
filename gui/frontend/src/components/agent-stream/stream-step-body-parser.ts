import type { StreamWorkStep } from './stream-coalescer';

export interface ParsedStepBody {
  readonly duration?: string;
  readonly inputSummary: string;
  readonly outputBody: string;
  readonly preview: string;
}

const DURATION_SUFFIX_RE = /^(.*?)\s*·\s*(\d+(?:\.\d+)?(?:ms|s))$/u;

export function cleanPreviewLine(raw: string, max = 120): string {
  const lines = raw
    .split('\n')
    .map((line) => line.replace(/^[#>*\-\d.)\s]+/u, '').trim())
    .filter((line) => line.length > 0);
  const candidate = lines[0] ?? '';
  const collapsed = candidate.replace(/\s+/gu, ' ').trim();
  if (collapsed.length <= max) {
    return collapsed;
  }
  return `${collapsed.slice(0, max - 1).trim()}…`;
}

export function latestPreviewLine(raw: string, max = 120): string {
  const lines = raw
    .split('\n')
    .map((line) => line.replace(/^[#>*\-\d.)\s]+/u, '').trim())
    .filter((line) => line.length > 0);
  const candidate = lines.at(-1) ?? '';
  const collapsed = candidate.replace(/\s+/gu, ' ').trim();
  if (collapsed.length <= max) {
    return collapsed;
  }
  return `${collapsed.slice(0, max - 1).trim()}…`;
}

const JSON_SUMMARY_KEYS = [
  'command',
  'cmd',
  'filePath',
  'file_path',
  'path',
  'pattern',
  'query',
  'url',
  'title',
  'description',
] as const;

const JSON_CODE_KEYS = ['code', 'script', 'expression', 'sql'] as const;
const CODE_ARG_KEYS = ['board_id', 'id', 'query', 'path', 'file_path', 'name', 'title'] as const;

function parseJsonObjectEntries(raw: string): ReadonlyMap<string, unknown> | null {
  const trimmed = raw.trim();
  if (!trimmed.startsWith('{') || !trimmed.endsWith('}')) return null;
  try {
    const parsed: unknown = JSON.parse(trimmed);
    return typeof parsed === 'object' && parsed !== null && !Array.isArray(parsed)
      ? new Map<string, unknown>(Object.entries(parsed))
      : null;
  } catch {
    return null;
  }
}

function summarizeCodeSnippet(code: string): string {
  const toolMatches = [...code.matchAll(/tools\.(\w+)\.(\w+)\s*\(([^)\n]{0,120})?/gu)];
  if (toolMatches.length > 0) {
    const calls = [...new Set(toolMatches.map((m) => `${m[1] ?? ''}.${m[2] ?? ''}`))];
    if (calls.length === 1) {
      const args = toolMatches[0]?.[3] ?? '';
      let arg = '';
      for (const key of CODE_ARG_KEYS) {
        const val =
          new RegExp(`\\b${key}\\s*:\\s*["'\`]([^"'\`]+)["'\`]`, 'u').exec(args)?.[1]?.trim() ?? '';
        if (val !== '') {
          arg = cleanPreviewLine(val, 40);
          break;
        }
      }
      return arg !== '' ? `${calls[0] ?? 'tool'}(${arg})` : `${calls[0] ?? 'tool'}()`;
    }
    return cleanPreviewLine(calls.slice(0, 3).join(', '), 96);
  }
  const searchQuery =
    /search\s*\(\s*\{[^}]*query\s*:\s*["'`]([^"'`]+)["'`]/u.exec(code)?.[1]?.trim() ?? '';
  if (searchQuery !== '') return `search("${cleanPreviewLine(searchQuery, 80)}")`;
  for (const rawLine of code.split('\n')) {
    const t = rawLine.trim();
    if (t === '' || t.startsWith('//') || t.startsWith('/*') || t.startsWith('*')) continue;
    const stripped = t
      .replace(/^(?:return\s+await|(?:const|let)\s+\w+\s*=\s*await|await|return)\s+/u, '')
      .trim();
    return cleanPreviewLine(stripped || t, 96);
  }
  return '';
}

function summarizeGenericJsonObject(rec: ReadonlyMap<string, unknown>): string {
  const parts: string[] = [];
  for (const [key, val] of rec.entries()) {
    if (typeof val === 'string' && val.trim() !== '') {
      parts.push(`${key}: ${val.trim()}`);
    } else if (typeof val === 'number' || typeof val === 'boolean') {
      parts.push(`${key}: ${String(val)}`);
    }
    if (parts.length >= 2) break;
  }
  return parts.length > 0 ? cleanPreviewLine(parts.join(', '), 100) : '';
}

function extractCodeBody(raw: string): string | null {
  const rec = parseJsonObjectEntries(raw);
  const code = rec?.get('code');
  if (rec === null || typeof code !== 'string' || code.trim() === '') return null;
  const allowed = new Set(['code', 'language', 'timeout', 'cwd']);
  return [...rec.keys()].every((k) => allowed.has(k)) ? code.trim() : null;
}

function summarizeJsonInput(raw: string): string {
  const rec = parseJsonObjectEntries(raw);
  if (rec === null) return '';
  const questions = rec.get('questions');
  if (Array.isArray(questions) && questions.length > 0) {
    return `${questions.length} ${questions.length === 1 ? 'question' : 'questions'}`;
  }
  for (const key of JSON_SUMMARY_KEYS) {
    const val = rec.get(key);
    if (typeof val === 'string' && val.trim() !== '') return cleanPreviewLine(val, 110);
  }
  for (const key of JSON_CODE_KEYS) {
    const val = rec.get(key);
    if (typeof val === 'string' && val.trim() !== '') {
      const summarized = summarizeCodeSnippet(val);
      if (summarized !== '') return summarized;
    }
  }
  return summarizeGenericJsonObject(rec);
}

export function parseStepBody(
  stepKind: StreamWorkStep['stepKind'],
  label: string,
  body: string,
): ParsedStepBody {
  const rawBody = body.trim();
  if (stepKind === 'thinking') {
    return {
      inputSummary: '',
      outputBody: rawBody,
      preview: cleanPreviewLine(rawBody, 110) || cleanPreviewLine(label, 80),
    };
  }
  if (rawBody === '') {
    return {
      inputSummary: '',
      outputBody: '',
      preview: cleanPreviewLine(label, 100),
    };
  }
  const lines = rawBody.split('\n');
  const firstLine = (lines[0] ?? '').trim();
  const restLines = lines.slice(1).join('\n').trim();
  const durationMatch = DURATION_SUFFIX_RE.exec(firstLine);
  let duration: string | undefined;
  let cleanFirst = firstLine;
  if (durationMatch !== null) {
    cleanFirst = (durationMatch[1] ?? '').trim();
    duration = durationMatch[2];
  } else if (/^\d+(?:\.\d+)?(?:ms|s)$/u.test(firstLine) && restLines !== '') {
    duration = firstLine;
    cleanFirst = '';
  }
  const labelClean = label.trim().toLowerCase();
  const firstDuplicatesLabel = cleanFirst.toLowerCase() === labelClean;
  if (restLines !== '') {
    const inputSummary = firstDuplicatesLabel ? '' : cleanFirst;
    const preview =
      inputSummary !== '' ? cleanPreviewLine(inputSummary, 100) : cleanPreviewLine(restLines, 100);
    return {
      duration,
      inputSummary,
      outputBody: restLines,
      preview,
    };
  }
  if (duration !== undefined) {
    const inputSummary = firstDuplicatesLabel ? '' : cleanFirst;
    return {
      duration,
      inputSummary,
      outputBody: '',
      preview:
        inputSummary !== '' ? cleanPreviewLine(inputSummary, 100) : cleanPreviewLine(label, 100),
    };
  }
  const jsonSummary =
    stepKind === 'tool' || stepKind === 'subagent' ? summarizeJsonInput(rawBody) : '';
  if (jsonSummary !== '') {
    return {
      inputSummary: jsonSummary,
      outputBody: extractCodeBody(rawBody) ?? rawBody,
      preview: jsonSummary,
    };
  }
  const isShortSingleLine = lines.length === 1 && firstLine.length <= 140;
  if (isShortSingleLine && (stepKind === 'tool' || stepKind === 'subagent')) {
    const inputSummary = firstDuplicatesLabel ? '' : firstLine;
    return {
      inputSummary,
      outputBody: firstDuplicatesLabel ? '' : firstLine,
      preview: cleanPreviewLine(inputSummary || label, 100),
    };
  }
  return {
    inputSummary: '',
    outputBody: rawBody,
    preview: cleanPreviewLine(rawBody, 100),
  };
}
