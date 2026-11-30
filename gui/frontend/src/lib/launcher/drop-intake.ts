import { Events } from '@wailsio/runtime';
import { z } from 'zod';
import { isWailsRuntime } from '../api';

export const FABRIK_DROP_MIME = 'application/x-fabrik-drop' as const;
export const FABRIK_FILE_REF_MIME = 'application/x-fabrik-file-ref' as const;
export const WAILS_FILES_DROPPED_EVENT = 'desktop:files-dropped' as const;

const INTERNAL_QUICK_REACH_MIMES: readonly string[] = [
  'application/x-fabrik-quickreach-item',
  'application/x-fabrik-quickreach-group',
];

const WailsFilesDroppedSchema = z.object({
  zone: z.string().optional().default(''),
  group_id: z.string().optional().default(''),
  pin_to_rail: z.boolean().optional().default(false),
  files: z.array(z.string()).optional().default([]),
});

export interface WailsFilesDroppedPayload {
  readonly zone: string;
  readonly group_id: string;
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
