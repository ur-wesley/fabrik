export type PreviewKind =
  | 'code'
  | 'markdown'
  | 'svg'
  | 'csv'
  | 'tsv'
  | 'json'
  | 'jsonl'
  | 'image'
  | 'pdf'
  | 'binary';

function asPreviewKind(raw: string): PreviewKind | null {
  switch (raw) {
    case 'code':
    case 'markdown':
    case 'svg':
    case 'csv':
    case 'tsv':
    case 'json':
    case 'jsonl':
    case 'image':
    case 'pdf':
    case 'binary':
      return raw;
    default:
      return null;
  }
}

const IMAGE_EXT_RE = /\.(?:png|jpe?g|gif|webp|ico|avif|bmp)$/iu;
const PDF_EXT_RE = /\.pdf$/iu;
const SVG_EXT_RE = /\.svg$/iu;
const MARKDOWN_EXT_RE = /\.(?:md|mdx|markdown)$/iu;
const CSV_EXT_RE = /\.csv$/iu;
const TSV_EXT_RE = /\.tsv$/iu;
const JSON_EXT_RE = /\.(?:json|jsonc)$/iu;
const JSONL_EXT_RE = /\.(?:jsonl|ndjson)$/iu;

export function stripFileRefLineSuffix(fileRef: string): string {
  return fileRef.trim().replace(/:(\d+)(?::\d+)?$/u, '');
}

export function resolveFilePreviewKind(
  path: string,
  options?: {
    readonly previewKind?: string | null;
    readonly mimeType?: string | null;
    readonly binary?: boolean | null;
  },
): PreviewKind {
  const hint = asPreviewKind((options?.previewKind ?? '').trim().toLowerCase());
  if (hint !== null) {
    return hint;
  }

  const mime = (options?.mimeType ?? '').trim().toLowerCase();
  if (mime === 'application/pdf') return 'pdf';
  if (mime === 'image/svg+xml') return 'svg';
  if (mime.startsWith('image/')) return 'image';
  if (mime === 'text/csv') return 'csv';
  if (mime === 'text/tab-separated-values') return 'tsv';
  if (mime === 'application/x-ndjson') return 'jsonl';
  if (mime === 'application/json') return 'json';
  if (mime === 'text/markdown') return 'markdown';

  const clean = stripFileRefLineSuffix(path);
  if (IMAGE_EXT_RE.test(clean)) return 'image';
  if (PDF_EXT_RE.test(clean)) return 'pdf';
  if (options?.binary === true) return 'binary';
  if (SVG_EXT_RE.test(clean)) return 'svg';
  if (MARKDOWN_EXT_RE.test(clean)) return 'markdown';
  if (CSV_EXT_RE.test(clean)) return 'csv';
  if (TSV_EXT_RE.test(clean)) return 'tsv';
  if (JSONL_EXT_RE.test(clean)) return 'jsonl';
  if (JSON_EXT_RE.test(clean)) return 'json';
  return 'code';
}

export function hasRichTextPreviewMode(kind: PreviewKind): boolean {
  return (
    kind === 'markdown' ||
    kind === 'svg' ||
    kind === 'csv' ||
    kind === 'tsv' ||
    kind === 'json' ||
    kind === 'jsonl'
  );
}

export function isBinaryPreviewKind(kind: PreviewKind): boolean {
  return kind === 'image' || kind === 'pdf' || kind === 'binary';
}

export function isPreviewableBinaryKind(kind: PreviewKind): boolean {
  return kind === 'image' || kind === 'pdf';
}

export function defaultViewModeForRef(kind: PreviewKind, focusLine: number): 'preview' | 'code' {
  if (!hasRichTextPreviewMode(kind)) {
    return 'code';
  }
  return focusLine > 0 ? 'code' : 'preview';
}

export function decodeBase64ToBytes(base64: string): Uint8Array {
  const clean = base64.trim();
  if (clean === '') {
    return new Uint8Array(0);
  }
  const binary = atob(clean);
  const bytes = new Uint8Array(binary.length);
  for (let i = 0; i < binary.length; i += 1) {
    bytes[i] = binary.charCodeAt(i);
  }
  return bytes;
}

export function inferImageMimeType(path: string, mimeType?: string | null): string {
  const mime = (mimeType ?? '').trim();
  if (mime !== '' && mime !== 'application/octet-stream') {
    return mime;
  }
  const lower = stripFileRefLineSuffix(path).toLowerCase();
  if (lower.endsWith('.svg')) return 'image/svg+xml';
  if (lower.endsWith('.jpg') || lower.endsWith('.jpeg')) return 'image/jpeg';
  if (lower.endsWith('.gif')) return 'image/gif';
  if (lower.endsWith('.webp')) return 'image/webp';
  if (lower.endsWith('.ico')) return 'image/x-icon';
  if (lower.endsWith('.avif')) return 'image/avif';
  if (lower.endsWith('.bmp')) return 'image/bmp';
  return 'image/png';
}
