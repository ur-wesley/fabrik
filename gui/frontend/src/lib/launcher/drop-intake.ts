import { Events } from '@wailsio/runtime';
import { z } from 'zod';
import { isWailsRuntime } from '../api';

export const FABRIK_DROP_MIME = 'application/x-fabrik-drop' as const;
export const FABRIK_FILE_REF_MIME = 'application/x-fabrik-file-ref' as const;
export const FABRIK_POINTER_DROP_EVENT = 'fabrik:pointer-file-drop' as const;
export const WAILS_FILES_DROPPED_EVENT = 'desktop:files-dropped' as const;

export interface PointerFileDropDetail {
  readonly sources: readonly string[];
  readonly isDir: boolean;
  readonly draggedQuickReachId: string;
}

export interface ResolvedRepoFileDragPath {
  readonly absPath: string;
  readonly relPath: string;
  readonly isDir: boolean;
}

export interface RepoFileDragAttrs {
  readonly 'data-fabrik-drag-abs'?: string;
  readonly 'data-fabrik-drag-dir'?: 'true';
  readonly draggable?: false;
}

const INTERNAL_QUICK_REACH_MIMES: readonly string[] = [
  'application/x-fabrik-quickreach-item',
  'application/x-fabrik-quickreach-group',
];

const WailsFilesDroppedSchema = z.object({
  zone: z.string().optional().default(''),
  group_id: z.string().optional().default(''),
  item_id: z.string().optional().default(''),
  pin_to_rail: z.boolean().optional().default(false),
  files: z.array(z.string()).optional().default([]),
});

export interface WailsFilesDroppedPayload {
  readonly zone: string;
  readonly group_id: string;
  readonly item_id: string;
  readonly pin_to_rail: boolean;
  readonly files: readonly string[];
}

const FileRefPayloadSchema = z.object({
  absPath: z.string().optional().default(''),
  relPath: z.string().optional().default(''),
  isDir: z.boolean().optional().default(false),
});

const DropCardPayloadSchema = z.object({
  id: z.string().optional().default(''),
  body: z.string().optional().default(''),
  kind: z.string().optional().default(''),
});

export function parseWailsFilesDroppedEvent(raw: unknown): WailsFilesDroppedPayload | null {
  const parsed = WailsFilesDroppedSchema.safeParse(raw);
  if (!parsed.success) {
    return null;
  }
  const files = parsed.data.files.map((f) => f.trim()).filter((f) => f !== '');
  if (files.length === 0) {
    return null;
  }
  return {
    zone: parsed.data.zone.trim(),
    group_id: parsed.data.group_id.trim(),
    item_id: parsed.data.item_id.trim(),
    pin_to_rail: parsed.data.pin_to_rail,
    files,
  };
}

export function subscribeWailsFilesDropped(
  zone: string,
  handler: (payload: WailsFilesDroppedPayload) => void,
): () => void {
  if (!isWailsRuntime()) {
    return () => {};
  }
  return Events.On(WAILS_FILES_DROPPED_EVENT, (ev) => {
    const raw: unknown = Array.isArray(ev.data) ? ev.data[0] : ev.data;
    const payload = parseWailsFilesDroppedEvent(raw);
    if (payload !== null && payload.zone === zone) {
      handler(payload);
    }
  });
}

export function buildRepoFileRefPayload(repoPath: string, relPath: string, isDir: boolean): string {
  const cleanRepo = repoPath.trim().replace(/[\\/]+$/u, '');
  const cleanRel = relPath.trim().replace(/^[\\/]+/u, '');
  const sep = cleanRepo.includes('\\') ? '\\' : '/';
  const absPath =
    cleanRel === ''
      ? cleanRepo
      : `${cleanRepo}${sep}${sep === '\\' ? cleanRel.replaceAll('/', '\\') : cleanRel}`;
  return JSON.stringify({ absPath, relPath: cleanRel, isDir });
}

function isAbsoluteFilePath(raw: string): boolean {
  return /^(?:[A-Za-z]:[\\/]|\\\\|\/)/u.test(raw);
}

function stripLineSuffix(raw: string): string {
  return raw.trim().replace(/:\d+(?::\d+)?$/u, '');
}

/**
 * Resolves a repo-relative or absolute file/folder reference into normalized absolute and
 * relative paths suitable for both HTML5 and pointer-driven drag operations.
 */
export function resolveRepoFileDragPath(
  repoPath: string | null | undefined,
  filePath: string,
  isDir = false,
): ResolvedRepoFileDragPath | null {
  const cleanFile = stripLineSuffix(filePath.replace(/^@+/u, ''));
  if (cleanFile === '' && !isDir) {
    return null;
  }
  const cleanRepo = (repoPath ?? '').trim().replace(/[\\/]+$/u, '');
  if (isAbsoluteFilePath(cleanFile)) {
    return { absPath: cleanFile, relPath: cleanFile, isDir };
  }
  if (cleanRepo === '') {
    return null;
  }
  const sep = cleanRepo.includes('\\') ? '\\' : '/';
  const trimmedRel = cleanFile.replace(/^[\\/]+/u, '');
  const strippedRel = trimmedRel === '.' ? '' : trimmedRel;
  const absPath =
    strippedRel === ''
      ? cleanRepo
      : `${cleanRepo}${sep}${sep === '\\' ? strippedRel.replaceAll('/', '\\') : strippedRel}`;
  return { absPath, relPath: strippedRel, isDir };
}

/**
 * Declarative attributes attached to any draggable in-app file or folder element.
 * Pointer dragging reads these on pointerdown so drags work inside WebView2 composition hosting.
 */
export function repoFileDragAttrs(
  repoPath: string | null | undefined,
  filePath: string,
  isDir = false,
): RepoFileDragAttrs {
  const resolved = resolveRepoFileDragPath(repoPath, filePath, isDir);
  if (resolved === null) {
    return {};
  }
  return {
    'data-fabrik-drag-abs': resolved.absPath,
    'data-fabrik-drag-dir': isDir ? 'true' : undefined,
    draggable: false,
  };
}

/**
 * Populates HTML5 drag DataTransfer for any repo-relative or absolute file/folder reference
 * so it can be dragged into Quick Reach shortcuts, Quick Reach directories, or Drop.
 */
export function startRepoFileDrag(
  event: DragEvent,
  repoPath: string | null | undefined,
  filePath: string,
  isDir = false,
): void {
  const dt = event.dataTransfer;
  const resolved = resolveRepoFileDragPath(repoPath, filePath, isDir);
  if (dt === null || resolved === null) {
    return;
  }
  dt.setData(
    FABRIK_FILE_REF_MIME,
    JSON.stringify({ absPath: resolved.absPath, relPath: resolved.relPath, isDir }),
  );
  dt.setData('text/plain', resolved.absPath);
  dt.effectAllowed = 'copy';
}

function fileUriToPath(uri: string): string {
  try {
    const parsed = new URL(uri);
    if (parsed.protocol !== 'file:') {
      return uri;
    }
    let pathname = decodeURIComponent(parsed.pathname);
    // Windows file URIs look like file:///C:/dir/app.exe -> /C:/dir/app.exe
    if (/^\/[A-Za-z]:\//u.test(pathname)) {
      pathname = pathname.slice(1);
    }
    return pathname;
  } catch {
    return uri;
  }
}

export function isExternalIntakeDrag(dt: DataTransfer | null): boolean {
  if (dt === null) {
    return false;
  }
  const types = Array.from(dt.types ?? []);
  if (types.some((t) => INTERNAL_QUICK_REACH_MIMES.includes(t))) {
    return false;
  }
  return (
    types.includes('Files') ||
    types.includes(FABRIK_FILE_REF_MIME) ||
    types.includes(FABRIK_DROP_MIME) ||
    types.includes('text/uri-list') ||
    types.includes('text/plain')
  );
}

export function extractDroppedEntriesFromDataTransfer(dt: DataTransfer | null): readonly string[] {
  if (dt === null) {
    return [];
  }
  const types = Array.from(dt.types ?? []);
  if (types.some((t) => INTERNAL_QUICK_REACH_MIMES.includes(t))) {
    return [];
  }

  const out: string[] = [];
  const push = (raw: string): void => {
    const clean = raw.trim();
    if (clean !== '' && !out.includes(clean)) {
      out.push(clean);
    }
  };

  const fileRefRaw = dt.getData(FABRIK_FILE_REF_MIME).trim();
  if (fileRefRaw !== '') {
    try {
      const parsed = FileRefPayloadSchema.safeParse(JSON.parse(fileRefRaw));
      if (parsed.success && parsed.data.absPath.trim() !== '') {
        push(parsed.data.absPath);
        return out;
      }
    } catch {
      // fall through
    }
  }

  const dropCardRaw = dt.getData(FABRIK_DROP_MIME).trim();
  if (dropCardRaw !== '') {
    try {
      const parsed = DropCardPayloadSchema.safeParse(JSON.parse(dropCardRaw));
      if (parsed.success && parsed.data.body.trim() !== '') {
        const body = parsed.data.body.trim();
        push(body.startsWith('@') ? body.slice(1).trim() : body);
        return out;
      }
    } catch {
      // fall through
    }
  }

  const files = dt.files !== undefined && dt.files !== null ? Array.from(dt.files) : [];
  for (const file of files) {
    const p: unknown = Reflect.get(file, 'path');
    if (typeof p === 'string' && p.trim() !== '') {
      push(p);
    }
  }
  if (out.length > 0) {
    return out;
  }

  const uriList = dt.getData('text/uri-list').trim();
  if (uriList !== '') {
    for (const line of uriList.split(/\r?\n/u)) {
      const trimmed = line.trim();
      if (trimmed === '' || trimmed.startsWith('#')) {
        continue;
      }
      push(trimmed.startsWith('file://') ? fileUriToPath(trimmed) : trimmed);
    }
    if (out.length > 0) {
      return out;
    }
  }

  const textData = dt.getData('text/plain').trim();
  if (textData !== '') {
    for (const line of textData.split(/\r?\n/u)) {
      const clean = line.trim();
      if (clean !== '') {
        push(clean.startsWith('file://') ? fileUriToPath(clean) : clean);
      }
    }
  }

  return out;
}

function isWebOrMailUri(raw: string): boolean {
  return /^(?:https?|mailto):/iu.test(raw.trim());
}

/**
 * Extracts filesystem paths suitable for copying into a Quick Reach directory.
 * Filters out web/mailto URLs and multiline plain-text prose.
 */
export function extractCopyableSourcesFromDataTransfer(dt: DataTransfer | null): readonly string[] {
  const raw = extractDroppedEntriesFromDataTransfer(dt);
  return raw
    .map((entry) => entry.trim())
    .filter((entry) => entry !== '' && !entry.includes('\n') && !isWebOrMailUri(entry));
}
