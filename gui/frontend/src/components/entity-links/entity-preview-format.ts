import { resolveShikiLanguage } from '../markdown/markdown-shiki';

export interface PreviewCodeLine {
  readonly lineNo: number;
  readonly code: string;
}

const GUTTER_PREFIX = /^\s*\d+\s*\|\s?/u;

const PLAIN_LANGUAGES: ReadonlySet<string> = new Set(['', 'text', 'txt', 'plain', 'plaintext']);

function toSafeText(value: unknown): string {
  if (typeof value === 'string') {
    return value;
  }
  if (typeof value === 'number' || typeof value === 'boolean' || typeof value === 'bigint') {
    return String(value);
  }
  return '';
}

function finiteOr(value: number | null | undefined, fallback: number): number {
  return typeof value === 'number' && Number.isFinite(value) ? value : fallback;
}

export function clipPreviewText(text: unknown, max: number): string {
  const collapsed = toSafeText(text).replace(/\s+/gu, ' ').trim();
  if (collapsed.length <= max) {
    return collapsed;
  }
  return `${collapsed.slice(0, max).trim()}…`;
}

export function stripLineNumberPrefix(line: unknown): string {
  return toSafeText(line).replace(GUTTER_PREFIX, '');
}

export function splitPreviewLines(
  snippet: unknown,
  startLine: number | null | undefined,
): PreviewCodeLine[] {
  const start = finiteOr(startLine, 1);
  return toSafeText(snippet)
    .split('\n')
    .map((line, index) => ({
      lineNo: start + index,
      code: stripLineNumberPrefix(line),
    }));
}

export function previewHeaderLabel(
  startLine: number | null | undefined,
  endLine: number | null | undefined,
  totalLines: number | null | undefined,
): string {
  const start = finiteOr(startLine, 0);
  const end = finiteOr(endLine, 0);
  const total = finiteOr(totalLines, 0);
  if (total > 0) {
    return `L${start}-${end}/${total}`;
  }
  return `L${start}-${end}`;
}

export function previewTruncatedNote(truncated: boolean | null | undefined): string | null {
  return truncated ? 'truncated' : null;
}

export function previewFocusIndex(
  startLine: number | null | undefined,
  endLine: number | null | undefined,
  focusLine: number | null | undefined,
): number | null {
  if (
    typeof startLine !== 'number' ||
    !Number.isFinite(startLine) ||
    typeof endLine !== 'number' ||
    !Number.isFinite(endLine) ||
    typeof focusLine !== 'number' ||
    !Number.isFinite(focusLine)
  ) {
    return null;
  }
  if (focusLine < startLine || focusLine > endLine) {
    return null;
  }
  return focusLine - startLine;
}

export function previewHighlightLanguage(
  language: unknown,
  binary: boolean | null | undefined,
): string | null {
  if (binary) {
    return null;
  }
  const normalized = toSafeText(language).trim().toLowerCase();
  if (PLAIN_LANGUAGES.has(normalized)) {
    return null;
  }
  return normalized;
}

export function resolveFilePreviewLanguage(
  path: unknown,
  language: unknown,
  binary: boolean | null | undefined,
): string | null {
  if (binary) {
    return null;
  }
  const safePath = toSafeText(path).trim();
  if (safePath !== '') {
    const fromPath = resolveShikiLanguage(safePath);
    if (fromPath !== 'text') {
      return fromPath;
    }
  }
  return previewHighlightLanguage(language, binary);
}

export function buildPreviewMarkdown(code: unknown, language: unknown): string {
  const safeCode = toSafeText(code);
  let longest = 0;
  for (const run of safeCode.match(/`+/g) ?? []) {
    longest = Math.max(longest, run.length);
  }
  const fence = '`'.repeat(Math.max(3, longest + 1));
  const safeLanguage = toSafeText(language).trim();
  return `${fence}${safeLanguage}\n${safeCode}\n${fence}`;
}
