import type { CanvasACPSession, CanvasChatMessage, CanvasThought } from '../../../types/canvas';
import { parseFileRefs, parseScopeIds } from '../chats-types';

export interface UnifiedContextFile {
  readonly path: string;
  readonly source: 'thought' | 'mention' | 'attachment';
}

const FILE_MENTION_RE = /(?:^|\s)@([a-zA-Z0-9_./\\-]+\.[a-zA-Z0-9]{1,12})(?=\s|$|[.,;:])/gu;

export function resolveScopedThoughts(
  session: CanvasACPSession | null,
  fallbackThoughtId: string | null,
  thoughts: readonly CanvasThought[],
): readonly CanvasThought[] {
  const byId = new Map(thoughts.map((t) => [t.id, t]));
  const ids = new Set<string>(parseScopeIds(session?.scope_json));
  if (ids.size === 0 && fallbackThoughtId !== null && fallbackThoughtId !== '') {
    ids.add(fallbackThoughtId);
  }
  const out: CanvasThought[] = [];
  for (const id of ids) {
    const found = byId.get(id);
    if (found !== undefined) {
      out.push(found);
    }
  }
  return out;
}

export function resolveBranchConstraints(
  scoped: readonly CanvasThought[],
  thoughts: readonly CanvasThought[],
): readonly CanvasThought[] {
  const branchIds = new Set<string>();
  for (const t of scoped) {
    if (t.branch_id !== undefined && t.branch_id !== null && t.branch_id !== '') {
      branchIds.add(t.branch_id);
    }
  }
  return thoughts.filter(
    (entry) =>
      entry.kind === 'constraint' &&
      (branchIds.size === 0 || (entry.branch_id != null && branchIds.has(entry.branch_id))),
  );
}

export function extractMentionedFilesFromMessages(
  messages: readonly CanvasChatMessage[],
): readonly string[] {
  const seen = new Set<string>();
  const out: string[] = [];
  for (const msg of messages) {
    FILE_MENTION_RE.lastIndex = 0;
    let match = FILE_MENTION_RE.exec(msg.body);
    while (match !== null) {
      const candidate = (match[1] ?? '').trim();
      if (candidate !== '' && !seen.has(candidate)) {
        seen.add(candidate);
        out.push(candidate);
      }
      match = FILE_MENTION_RE.exec(msg.body);
    }
  }
  return out;
}

function readAttachmentEntryName(entry: unknown): string {
  if (entry === null || typeof entry !== 'object' || !('name' in entry)) {
    return '';
  }
  return typeof entry.name === 'string' ? entry.name.trim() : '';
}

export function extractAttachmentNamesFromMessages(
  messages: readonly CanvasChatMessage[],
): readonly string[] {
  const seen = new Set<string>();
  const out: string[] = [];
  for (const msg of messages) {
    const raw = (msg.attachments_json ?? '').trim();
    if (raw === '') {
      continue;
    }
    try {
      const parsed = JSON.parse(raw) as unknown;
      if (!Array.isArray(parsed)) {
        continue;
      }
      for (const entry of parsed) {
        const name = readAttachmentEntryName(entry);
        if (name !== '' && !seen.has(name)) {
          seen.add(name);
          out.push(name);
        }
      }
    } catch {
      // Ignore malformed attachment metadata.
    }
  }
  return out;
}

export function collectUnifiedContextFiles(
  scoped: readonly CanvasThought[],
  messages: readonly CanvasChatMessage[],
): readonly UnifiedContextFile[] {
  const seen = new Set<string>();
  const out: UnifiedContextFile[] = [];
  const push = (path: string, source: UnifiedContextFile['source']): void => {
    const clean = path.trim();
    if (clean === '' || seen.has(clean)) {
      return;
    }
    seen.add(clean);
    out.push({ path: clean, source });
  };
  for (const t of scoped) {
    for (const ref of parseFileRefs(t.file_refs_json)) {
      push(ref, 'thought');
    }
  }
  for (const m of extractMentionedFilesFromMessages(messages)) {
    push(m, 'mention');
  }
  for (const a of extractAttachmentNamesFromMessages(messages)) {
    push(a, 'attachment');
  }
  return out;
}

export function estimateMessagesTokens(messages: readonly CanvasChatMessage[]): number {
  let chars = 0;
  for (const msg of messages) {
    chars += msg.body.length;
  }
  return chars === 0 ? 0 : Math.ceil(chars / 4);
}
