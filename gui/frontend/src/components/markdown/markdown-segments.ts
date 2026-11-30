import { decodeBlockPayload } from './markdown-sanitize';

export type MarkdownSegment =
  | { readonly kind: 'markdown'; readonly content: string }
  | { readonly kind: 'mermaid'; readonly code: string }
  | { readonly kind: 'widget'; readonly html: string };

export type RenderedSegment =
  | { readonly kind: 'html'; readonly html: string }
  | { readonly kind: 'mermaid'; readonly code: string }
  | { readonly kind: 'widget'; readonly html: string };

const PLACEHOLDER_DIV_PATTERN = String.raw`<div[^>]*data-fabrik-(mermaid|widget)="([^"]*)"[^>]*>\s*<\/div>`;

export function splitMarkdownSegments(source: string): readonly MarkdownSegment[] {
  const lines = source.split('\n');
  const segments: MarkdownSegment[] = [];
  const markdown: string[] = [];
  const flushMarkdown = (): void => {
    if (markdown.length > 0) {
      segments.push({ kind: 'markdown', content: markdown.join('\n') });
      markdown.length = 0;
    }
  };
  let index = 0;
  while (index < lines.length) {
    const line = lines[index] ?? '';
    const open = line.match(/^(\s*)(`{3,}|~{3,})[ \t]*(mermaid|fabrik-widget)[ \t]*$/i);
    const fence = open?.[2] ?? '';
    const lang = (open?.[3] ?? '').toLowerCase();
    if (open !== null && fence !== '') {
      const fenceChar = fence[0] ?? '`';
      const fenceLen = fence.length;
      const closePattern = new RegExp(`^\\s*${fenceChar}{${fenceLen.toString()},}\\s*$`);
      index += 1;
      const code: string[] = [];
      while (index < lines.length) {
        const current = lines[index] ?? '';
        if (closePattern.test(current)) {
          index += 1;
          break;
        }
        code.push(current);
        index += 1;
      }
      flushMarkdown();
      if (lang === 'fabrik-widget') {
        segments.push({ kind: 'widget', html: code.join('\n').trim() });
      } else {
        segments.push({ kind: 'mermaid', code: code.join('\n').trim() });
      }
    } else {
      markdown.push(line);
      index += 1;
    }
  }
  flushMarkdown();
  return segments;
}

export function splitRenderedHtml(html: string): readonly RenderedSegment[] {
  const segments: RenderedSegment[] = [];
  const pattern = new RegExp(PLACEHOLDER_DIV_PATTERN, 'gu');
  let cursor = 0;
  let match: RegExpExecArray | null;
  while ((match = pattern.exec(html)) !== null) {
    const before = html.slice(cursor, match.index);
    if (before.trim() !== '') {
      segments.push({ kind: 'html', html: before });
    }
    const kind = match[1];
    const decoded = decodeBlockPayload(match[2] ?? '');
    if (kind === 'widget') {
      segments.push({ kind: 'widget', html: decoded });
    } else {
      segments.push({ kind: 'mermaid', code: decoded });
    }
    cursor = match.index + match[0].length;
  }
  const rest = html.slice(cursor);
  if (rest.trim() !== '') {
    segments.push({ kind: 'html', html: rest });
  }
  if (segments.length === 0 && html.trim() !== '') {
    segments.push({ kind: 'html', html });
  }
  return segments;
}

export function escapeMarkdownFallback(source: string): string {
  const escaped = source.replace(/&/gu, '&amp;').replace(/</gu, '&lt;').replace(/>/gu, '&gt;');
  return `<div class="whitespace-pre-wrap">${escaped}</div>`;
}
