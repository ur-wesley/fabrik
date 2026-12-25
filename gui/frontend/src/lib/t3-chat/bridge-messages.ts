/**
 * Message shapes of the frame contract v1 between Fabrik and the T3 fork's web app.
 *
 * Child -> parent: ready, selection (cause user|host)
 * Parent -> child: context, open-thread, new-thread
 */

import { isPlainRecord } from '../record-utils';

export const T3_CHAT_CHILD_SOURCE = 't3-chat' as const;
export const T3_CHAT_HOST_SOURCE = 'fabrik-host' as const;
export const T3_CHAT_VERSION = 1 as const;

export type T3ChatTheme = 'dark' | 'light';
export type T3ChatSelectionCause = 'user' | 'host';

export interface T3ChatChildReady {
  readonly source: typeof T3_CHAT_CHILD_SOURCE;
  readonly v: typeof T3_CHAT_VERSION;
  readonly type: 'ready';
}

export interface T3ChatChildSelection {
  readonly source: typeof T3_CHAT_CHILD_SOURCE;
  readonly v: typeof T3_CHAT_VERSION;
  readonly type: 'selection';
  readonly cause: T3ChatSelectionCause;
  readonly threadId: string | null;
  readonly projectPath: string | null;
}

export type T3ChatChildMessage = T3ChatChildReady | T3ChatChildSelection;

interface NullableString {
  readonly ok: boolean;
  readonly value: string | null;
}

function parseNullableString(value: unknown): NullableString {
  if (value === null) {
    return { ok: true, value: null };
  }
  if (typeof value !== 'string') {
    return { ok: false, value: null };
  }
  const trimmed = value.trim();
  return { ok: true, value: trimmed === '' ? null : trimmed };
}

/** Narrows a child message to the exact contract shape; null for anything else. */
export function parseT3ChatChildMessage(data: unknown): T3ChatChildMessage | null {
  if (!isPlainRecord(data)) {
    return null;
  }
  if (data['source'] !== T3_CHAT_CHILD_SOURCE || data['v'] !== T3_CHAT_VERSION) {
    return null;
  }
  if (data['type'] === 'ready') {
    return {
      source: T3_CHAT_CHILD_SOURCE,
      v: T3_CHAT_VERSION,
      type: 'ready',
    };
  }
  if (data['type'] !== 'selection') {
    return null;
  }
  const cause = data['cause'];
  if (cause !== 'user' && cause !== 'host') {
    return null;
  }
  const threadId = parseNullableString(data['threadId']);
  const projectPath = parseNullableString(data['projectPath']);
  if (!threadId.ok || !projectPath.ok) {
    return null;
  }
  return {
    source: T3_CHAT_CHILD_SOURCE,
    v: T3_CHAT_VERSION,
    type: 'selection',
    cause,
    threadId: threadId.value,
    projectPath: projectPath.value,
  };
}

export function t3ChatContextMessage(
  theme: T3ChatTheme,
  projectPath: string | null,
): Readonly<Record<string, unknown>> {
  const clean = projectPath !== null && projectPath.trim() !== '' ? projectPath.trim() : null;
  return {
    source: T3_CHAT_HOST_SOURCE,
    v: T3_CHAT_VERSION,
    type: 'context',
    theme,
    projectPath: clean,
  };
}

export function t3ChatOpenThreadMessage(threadId: string): Readonly<Record<string, unknown>> {
  return {
    source: T3_CHAT_HOST_SOURCE,
    v: T3_CHAT_VERSION,
    type: 'open-thread',
    threadId: threadId.trim(),
  };
}

export function t3ChatNewThreadMessage(projectPath: string): Readonly<Record<string, unknown>> {
  return {
    source: T3_CHAT_HOST_SOURCE,
    v: T3_CHAT_VERSION,
    type: 'new-thread',
    projectPath: projectPath.trim(),
  };
}
