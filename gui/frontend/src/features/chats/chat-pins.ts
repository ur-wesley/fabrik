import { z } from 'zod';
import {
  loadZodPersistedOrLegacy,
  saveZodPersisted,
  type PersistenceConfig,
} from '../../lib/decision-machine';

export function chatPinsKey(projectId: string): string {
  const clean = projectId.trim();
  return `fabrik.chat-pins.${clean === '' ? 'default' : clean}`;
}

const ChatPinsSchema = z.array(z.string().min(1));

function chatPinsConfig(key: string): PersistenceConfig<'ready', readonly string[]> {
  return {
    storageKey: key,
    version: 1,
    statusSchema: z.literal('ready'),
    contextSchema: ChatPinsSchema,
  };
}

function normalizePinList(raw: unknown): readonly string[] | null {
  if (!Array.isArray(raw)) {
    return null;
  }
  const seen = new Set<string>();
  const out: string[] = [];
  for (const entry of raw) {
    if (typeof entry === 'string' && entry.trim() !== '' && !seen.has(entry)) {
      seen.add(entry);
      out.push(entry);
    }
  }
  return out;
}

export function parsePins(raw: string | null | undefined): readonly string[] {
  if (typeof raw !== 'string' || raw.trim() === '') {
    return [];
  }
  try {
    const value: unknown = JSON.parse(raw);
    return normalizePinList(value) ?? [];
  } catch {
    return [];
  }
}

export function serializePins(ids: readonly string[]): string {
  return JSON.stringify([...ids]);
}

export function togglePin(pinned: readonly string[], sessionId: string): readonly string[] {
  if (pinned.includes(sessionId)) {
    return pinned.filter((id) => id !== sessionId);
  }
  return [...pinned, sessionId];
}

function readPinsStorage(key: string): readonly string[] {
  return loadZodPersistedOrLegacy<readonly string[]>({
    config: chatPinsConfig(key),
    fallback: () => [],
    parseLegacy: (raw) => normalizePinList(raw),
  });
}

export function getPinned(projectId: string): readonly string[] {
  return readPinsStorage(chatPinsKey(projectId));
}

export function isPinned(projectId: string, sessionId: string): boolean {
  return readPinsStorage(chatPinsKey(projectId)).includes(sessionId);
}

export function togglePinned(projectId: string, sessionId: string): readonly string[] {
  const key = chatPinsKey(projectId);
  const next = togglePin(readPinsStorage(key), sessionId);
  saveZodPersisted(chatPinsConfig(key), [...next]);
  return next;
}
