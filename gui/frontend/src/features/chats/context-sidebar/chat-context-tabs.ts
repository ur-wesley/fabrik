import { STORAGE_CHAT_CONTEXT_TAB_KEY } from '../../../core/constants';
import { readPersistedEnvelope, writePersistedEnvelope } from '../persisted-envelope';

export type ContextTab = 'diff' | 'files' | 'terminal' | 'canvas' | 'info';

export type ContextTabGroup = 'workbench' | 'thread';

export interface ContextTabMeta {
  readonly id: ContextTab;
  readonly label: string;
  readonly icon: string;
  readonly group: ContextTabGroup;
}

/** Order defines the `Mod+1..5` shortcuts: never sort or group this list. */
export const CONTEXT_TABS: readonly ContextTabMeta[] = [
  { id: 'diff', label: 'Diff', icon: 'i-mdi-file-compare', group: 'workbench' },
  { id: 'files', label: 'Files', icon: 'i-mdi-file-tree-outline', group: 'workbench' },
  { id: 'terminal', label: 'Terminal', icon: 'i-mdi-console', group: 'workbench' },
  { id: 'canvas', label: 'Canvas', icon: 'i-mdi-graph-outline', group: 'workbench' },
  { id: 'info', label: 'Info', icon: 'i-mdi-information-outline', group: 'thread' },
];

/** Single-tab lookups (command palette, shortcut hints) without a scan of `CONTEXT_TABS`. */
export const CONTEXT_TAB_BY_ID: Readonly<Record<ContextTab, ContextTabMeta>> = {
  diff: { id: 'diff', label: 'Diff', icon: 'i-mdi-file-compare', group: 'workbench' },
  files: { id: 'files', label: 'Files', icon: 'i-mdi-file-tree-outline', group: 'workbench' },
  terminal: { id: 'terminal', label: 'Terminal', icon: 'i-mdi-console', group: 'workbench' },
  canvas: { id: 'canvas', label: 'Canvas', icon: 'i-mdi-graph-outline', group: 'workbench' },
  info: { id: 'info', label: 'Info', icon: 'i-mdi-information-outline', group: 'thread' },
};

/** Tab badges stay one digit wide so the strip never reflows as counts grow. */
export function formatContextBadgeCount(count: number): string {
  return count > 99 ? '99+' : String(count);
}

function isContextTab(value: unknown): value is ContextTab {
  return CONTEXT_TABS.some((entry) => entry.id === value);
}

const LEGACY_TAB_COERCIONS: Readonly<Record<string, ContextTab>> = {
  builds: 'diff',
  context: 'info',
  plan: 'info',
  outline: 'info',
};

/**
 * The selected context tab: accepted from the persisted envelope or the legacy bare id,
 * read as plain JS because this runs on every mount of the chat context sidebar.
 * Legacy ids (`builds`, `context`, `plan`, `outline`) coerce to the Wave 4 five-tab set.
 */
export function loadContextTab(): ContextTab {
  const stored = readPersistedEnvelope(STORAGE_CHAT_CONTEXT_TAB_KEY);
  const candidate = stored.found ? stored.context : stored.raw;
  if (isContextTab(candidate)) {
    return candidate;
  }
  if (typeof candidate === 'string') {
    const coerced = LEGACY_TAB_COERCIONS[candidate.trim().toLowerCase()];
    if (coerced !== undefined) {
      return coerced;
    }
  }
  return 'info';
}

export function saveContextTab(tab: ContextTab): void {
  writePersistedEnvelope(STORAGE_CHAT_CONTEXT_TAB_KEY, tab);
}
