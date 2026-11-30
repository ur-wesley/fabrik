import { toast } from 'solid-sonner';
import { api } from '../../../lib/api';
import { parseScopeIds } from '../chats-types';

function isPlainObject(value: unknown): value is Record<string, unknown> {
  return value !== null && typeof value === 'object' && !Array.isArray(value);
}

/** Parses a thought's meta_json as an object; anything else yields an empty object. */
export function parseMetaObject(raw: string): Record<string, unknown> {
  try {
    const value: unknown = JSON.parse(raw);
    if (isPlainObject(value)) {
      return value;
    }
  } catch {
    /* fall through to the empty object */
  }
  return {};
}

/**
 * Scopes the thread to the created root (when unscoped, or always with `replaceScope`) and
 * records the origin session on it. `isCurrent` is checked after every await; once the user has
 * moved on, no further writes happen.
 */
export async function anchorThread(
  sessionId: string,
  rootId: string,
  isCurrent: () => boolean,
  options: { readonly replaceScope?: boolean } = {},
): Promise<void> {
  const session = await api.canvasGetACPSession(sessionId);
  if (!isCurrent()) {
    return;
  }
  const shouldScope =
    options.replaceScope === true ||
    (session.isOk() && parseScopeIds(session.value.scope_json).length === 0);
  if (shouldScope) {
    const scoped = await api.canvasChatSetScope(sessionId, JSON.stringify([rootId]));
    if (!isCurrent()) {
      return;
    }
    if (!scoped.isOk()) {
      toast.error(`Thread scope update failed: ${scoped.error.message}`);
    }
  }
  const thought = await api.canvasGetThought(rootId);
  if (!isCurrent()) {
    return;
  }
  if (!thought.isOk()) {
    toast.error(`Root link failed: ${thought.error.message}`);
    return;
  }
  const current = thought.value;
  const meta = { ...parseMetaObject(current.meta_json), origin_session_id: sessionId };
  const updated = await api.canvasUpdateThought(current.id, {
    BranchID: current.branch_id ?? '',
    Kind: current.kind,
    Title: current.title,
    Body: current.body,
    FileRefsJSON: current.file_refs_json,
    MetaJSON: JSON.stringify(meta),
  });
  if (!updated.isOk()) {
    toast.error(`Root link failed: ${updated.error.message}`);
  }
}
