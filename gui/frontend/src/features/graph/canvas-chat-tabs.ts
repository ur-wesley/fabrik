import { z } from 'zod';
import { STORAGE_GRAPH_CHAT_TABS_KEY } from '../../core/constants';
import { scopedStorageKey } from '../../context/workspace-persistence';
import {
  loadZodPersistedOrLegacy,
  saveZodPersisted,
  type PersistenceConfig,
} from '../../lib/decision-machine';
import { normalizeCanvasChatAgent, type CanvasChatAgentId } from '../../types/canvas';

export interface CanvasChatTab {
  readonly tabId: string;
  readonly boardId: string;
  readonly sessionId: string | null;
  readonly title: string;
  readonly scopeThoughtIds: readonly string[];
  readonly initialAgent: CanvasChatAgentId;
  readonly seedPrompt?: string;
}

export interface OpenChatTabRequest {
  readonly boardId: string;
  readonly sessionId: string | null;
  readonly title: string;
  readonly scopeThoughtIds: readonly string[];
  readonly initialAgent: CanvasChatAgentId;
  readonly seedPrompt?: string;
}

export type CanvasSidePanelTabId = 'node' | 'swarm' | (string & {});

interface PersistedBoardChatTabs {
  readonly tabs: readonly CanvasChatTab[];
  readonly activeTabId: string | null;
}

function sameScope(a: readonly string[], b: readonly string[]): boolean {
  if (a.length !== b.length) {
    return false;
  }
  const setA = new Set(a);
  if (setA.size !== b.length) {
    return false;
  }
  for (const item of b) {
    if (!setA.has(item)) {
      return false;
    }
  }
  return true;
}

let tabCounter = 0;

function nextTabId(): string {
  tabCounter += 1;
  return `chat-tab-${Date.now()}-${tabCounter}`;
}

export function openOrFocusChatTab(
  tabs: readonly CanvasChatTab[],
  req: OpenChatTabRequest,
): { readonly tabs: readonly CanvasChatTab[]; readonly activeTabId: string } {
  if (req.sessionId !== null && req.sessionId !== '') {
    const bySession = tabs.find(
      (tab) => tab.boardId === req.boardId && tab.sessionId === req.sessionId,
    );
    if (bySession !== undefined) {
      if ((req.seedPrompt ?? '') !== '') {
        return {
          tabs: tabs.map((t) =>
            t.tabId === bySession.tabId ? { ...t, seedPrompt: req.seedPrompt } : t,
          ),
          activeTabId: bySession.tabId,
        };
      }
      return { tabs, activeTabId: bySession.tabId };
    }
  }
  if (req.scopeThoughtIds.length > 0 && (req.sessionId === null || req.sessionId === '')) {
    const byScope = tabs.find(
      (tab) =>
        tab.boardId === req.boardId &&
        tab.sessionId === null &&
        sameScope(tab.scopeThoughtIds, req.scopeThoughtIds),
    );
    if (byScope !== undefined) {
      if ((req.seedPrompt ?? '') !== '') {
        return {
          tabs: tabs.map((t) =>
            t.tabId === byScope.tabId ? { ...t, seedPrompt: req.seedPrompt } : t,
          ),
          activeTabId: byScope.tabId,
        };
      }
      return { tabs, activeTabId: byScope.tabId };
    }
  }
  const created: CanvasChatTab = {
    tabId: nextTabId(),
    boardId: req.boardId,
    sessionId: req.sessionId,
    title: req.title.trim() !== '' ? req.title.trim() : 'Board chat',
    scopeThoughtIds: [...req.scopeThoughtIds],
    initialAgent: req.initialAgent,
    seedPrompt: req.seedPrompt,
  };
  return { tabs: [...tabs, created], activeTabId: created.tabId };
}

export function bindChatTabSession(
  tabs: readonly CanvasChatTab[],
  tabId: string,
  sessionId: string,
  title?: string,
): readonly CanvasChatTab[] {
  return tabs.map((tab) => {
    if (tab.tabId !== tabId) {
      return tab;
    }
    const cleanTitle = (title ?? '').trim();
    return {
      ...tab,
      sessionId,
      title: cleanTitle !== '' ? cleanTitle : tab.title,
    };
  });
}

export function renameChatTab(
  tabs: readonly CanvasChatTab[],
  sessionId: string,
  title: string,
): readonly CanvasChatTab[] {
  const clean = title.trim();
  if (clean === '') {
    return tabs;
  }
  return tabs.map((tab) => (tab.sessionId === sessionId ? { ...tab, title: clean } : tab));
}

export function closeChatTab(
  tabs: readonly CanvasChatTab[],
  activeTabId: CanvasSidePanelTabId,
  targetTabId: string,
): { readonly tabs: readonly CanvasChatTab[]; readonly activeTabId: CanvasSidePanelTabId } {
  const index = tabs.findIndex((tab) => tab.tabId === targetTabId);
  if (index === -1) {
    return { tabs, activeTabId };
  }
  const nextTabs = tabs.filter((tab) => tab.tabId !== targetTabId);
  if (activeTabId !== targetTabId) {
    return { tabs: nextTabs, activeTabId };
  }
  const neighbor = nextTabs[index] ?? nextTabs[index - 1];
  if (neighbor !== undefined) {
    return { tabs: nextTabs, activeTabId: neighbor.tabId };
  }
  return { tabs: nextTabs, activeTabId: 'node' };
}

const CanvasChatTabSchema = z.object({
  tabId: z.string(),
  boardId: z.string(),
  sessionId: z.string().nullable(),
  title: z.string(),
  scopeThoughtIds: z.array(z.string()),
  initialAgent: z.enum(['canvas', 'discuss', 'architect', 'dispatch', 'build']),
  seedPrompt: z.string().optional(),
});

const PersistedBoardChatTabsSchema = z.object({
  tabs: z.array(CanvasChatTabSchema),
  activeTabId: z.string().nullable(),
});

const PersistedChatTabMapSchema = z.record(z.string(), PersistedBoardChatTabsSchema);

// The chat tabs key is per environment, so a remote's canvas chats never mix with this machine's.
function chatTabsConfig(): PersistenceConfig<'ready', Record<string, PersistedBoardChatTabs>> {
  return {
    storageKey: scopedStorageKey(STORAGE_GRAPH_CHAT_TABS_KEY),
    version: 1,
    statusSchema: z.literal('ready'),
    contextSchema: PersistedChatTabMapSchema,
  };
}

const UnknownRecordSchema = z.record(z.string(), z.unknown());

function sanitizeLegacyBoardEntry(boardId: string, entry: unknown): PersistedBoardChatTabs | null {
  const parsedEntry = UnknownRecordSchema.safeParse(entry);
  if (!parsedEntry.success) {
    return null;
  }
  const rec = parsedEntry.data;
  if (!Array.isArray(rec['tabs'])) {
    return null;
  }
  const validTabs: CanvasChatTab[] = [];
  for (const rawTab of rec['tabs']) {
    const parsedTab = UnknownRecordSchema.safeParse(rawTab);
    if (!parsedTab.success) {
      continue;
    }
    const t = parsedTab.data;
    if (
      typeof t['tabId'] === 'string' &&
      t['boardId'] === boardId &&
      Array.isArray(t['scopeThoughtIds'])
    ) {
      validTabs.push({
        tabId: t['tabId'],
        boardId,
        sessionId: typeof t['sessionId'] === 'string' ? t['sessionId'] : null,
        title: typeof t['title'] === 'string' ? t['title'] : '',
        scopeThoughtIds: t['scopeThoughtIds'].filter((id): id is string => typeof id === 'string'),
        initialAgent: normalizeCanvasChatAgent(
          typeof t['initialAgent'] === 'string' ? t['initialAgent'] : null,
        ),
      });
    }
  }
  return {
    tabs: validTabs,
    activeTabId: typeof rec['activeTabId'] === 'string' ? rec['activeTabId'] : null,
  };
}

function loadAllPersistedChatTabs(): Record<string, PersistedBoardChatTabs> {
  return loadZodPersistedOrLegacy<Record<string, PersistedBoardChatTabs>>({
    config: chatTabsConfig(),
    fallback: () => ({}),
    parseLegacy: (raw) => {
      if (typeof raw !== 'object' || raw === null || Array.isArray(raw)) {
        return null;
      }
      const out: Record<string, PersistedBoardChatTabs> = {};
      for (const [bid, val] of Object.entries(raw)) {
        const clean = sanitizeLegacyBoardEntry(bid, val);
        if (clean !== null) {
          out[bid] = clean;
        }
      }
      return out;
    },
  });
}

export function loadPersistedChatTabs(boardId: string): PersistedBoardChatTabs {
  if (boardId.trim() === '') {
    return { tabs: [], activeTabId: null };
  }
  const all = loadAllPersistedChatTabs();
  const entry = all[boardId];
  if (entry === undefined) {
    return { tabs: [], activeTabId: null };
  }
  return {
    tabs: entry.tabs.filter((tab) => tab.boardId === boardId),
    activeTabId: entry.activeTabId,
  };
}

export function savePersistedChatTabs(
  boardId: string,
  tabs: readonly CanvasChatTab[],
  activeTabId: CanvasSidePanelTabId,
): void {
  if (boardId.trim() === '') {
    return;
  }
  const all = loadAllPersistedChatTabs();
  saveZodPersisted(chatTabsConfig(), {
    ...all,
    [boardId]: {
      tabs: [...tabs],
      activeTabId: activeTabId === 'node' ? null : activeTabId,
    },
  });
}
