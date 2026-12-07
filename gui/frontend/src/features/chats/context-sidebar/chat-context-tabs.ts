import { STORAGE_CHAT_CONTEXT_TAB_KEY } from '../../../core/constants';
import { readPersistedEnvelope, writePersistedEnvelope } from '../persisted-envelope';

export type ContextTab =
  | 'canvas'
  | 'builds'
  | 'diff'
  | 'files'
  | 'terminal'
  | 'context'
  | 'plan'
  | 'outline';

export type ContextTabGroup = 'workbench' | 'thread';

export interface ContextTabMeta {
  readonly id: ContextTab;
  readonly label: string;
  readonly icon: string;
  readonly group: ContextTabGroup;
}

/** Order defines the `Mod+1..8` shortcuts: never sort or group this list. */
export const CONTEXT_TABS: readonly ContextTabMeta[] = [
  { id: 'canvas', label: 'Canvas', icon: 'i-mdi-graph-outline', group: 'workbench' },
  { id: 'builds', label: 'Builds', icon: 'i-mdi-hammer-wrench', group: 'workbench' },
  { id: 'diff', label: 'Diff', icon: 'i-mdi-file-compare', group: 'workbench' },
  { id: 'files', label: 'Files', icon: 'i-mdi-file-tree-outline', group: 'workbench' },
  { id: 'terminal', label: 'Terminal', icon: 'i-mdi-console', group: 'workbench' },
  { id: 'context', label: 'Context', icon: 'i-mdi-layers-outline', group: 'thread' },
  { id: 'plan', label: 'Plan', icon: 'i-mdi-format-list-checks', group: 'thread' },
  { id: 'outline', label: 'Outline', icon: 'i-mdi-format-list-bulleted', group: 'thread' },
];

/** Single-tab lookups (command palette, shortcut hints) without a scan of `CONTEXT_TABS`. */
export const CONTEXT_TAB_BY_ID: Readonly<Record<ContextTab, ContextTabMeta>> = {
  canvas: { id: 'canvas', label: 'Canvas', icon: 'i-mdi-graph-outline', group: 'workbench' },
  builds: { id: 'builds', label: 'Builds', icon: 'i-mdi-hammer-wrench', group: 'workbench' },
  diff: { id: 'diff', label: 'Diff', icon: 'i-mdi-file-compare', group: 'workbench' },
  files: { id: 'files', label: 'Files', icon: 'i-mdi-file-tree-outline', group: 'workbench' },
  terminal: { id: 'terminal', label: 'Terminal', icon: 'i-mdi-console', group: 'workbench' },
  context: { id: 'context', label: 'Context', icon: 'i-mdi-layers-outline', group: 'thread' },
  plan: { id: 'plan', label: 'Plan', icon: 'i-mdi-format-list-checks', group: 'thread' },
  outline: { id: 'outline', label: 'Outline', icon: 'i-mdi-format-list-bulleted', group: 'thread' },
};

/** Tab badges stay one digit wide so the strip never reflows as counts grow. */
export function formatContextBadgeCount(count: number): string {
  return count > 99 ? '99+' : String(count);
}

function isContextTab(value: unknown): value is ContextTab {
  return CONTEXT_TABS.some((entry) => entry.id === value);
}

/**
 * The selected context tab: accepted from the persisted envelope or the legacy bare id,
 * read as plain JS because this runs on every mount of the chat context sidebar.
 */
export function loadContextTab(): ContextTab {
  const stored = readPersistedEnvelope(STORAGE_CHAT_CONTEXT_TAB_KEY);
  const candidate = stored.found ? stored.context : stored.raw;
  return isContextTab(candidate) ? candidate : 'context';
}

export function saveContextTab(tab: ContextTab): void {
  writePersistedEnvelope(STORAGE_CHAT_CONTEXT_TAB_KEY, tab);
}
