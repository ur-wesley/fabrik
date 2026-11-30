import { repoPathKey } from '../lib/repo';
import type {
  QuickReachItem,
  QuickReachScopeFilter,
  QuickReachSortMode,
} from '../types/quick-reach';

export const FABRIK_FOCUS_QUICK_REACH = 'fabrik:focus-quick-reach' as const;

export interface LiveLauncherLogLine {
  readonly run_id: string;
  readonly stack_id: string;
  readonly action_id: string;
  readonly level: string;
  readonly message: string;
  readonly timestamp: string;
}

export function parseLiveLogEvent(raw: unknown): LiveLauncherLogLine | null {
  if (typeof raw !== 'object' || raw === null) {
    return null;
  }
  const run_id: unknown = Reflect.get(raw, 'run_id');
  const stack_id: unknown = Reflect.get(raw, 'stack_id');
  const action_id: unknown = Reflect.get(raw, 'action_id');
  const level: unknown = Reflect.get(raw, 'level');
  const message: unknown = Reflect.get(raw, 'message');
  const timestamp: unknown = Reflect.get(raw, 'timestamp');
  if (typeof message !== 'string') {
    return null;
  }
  return {
    run_id: typeof run_id === 'string' ? run_id : '',
    stack_id: typeof stack_id === 'string' ? stack_id : '',
    action_id: typeof action_id === 'string' ? action_id : '',
    level: typeof level === 'string' ? level : 'info',
    message,
    timestamp: typeof timestamp === 'string' ? timestamp : new Date().toISOString(),
  };
}

export function nowISO(): string {
  return new Date().toISOString();
}

export function normalizeProjectKey(repoPath: string | null | undefined): string {
  if (repoPath === null || repoPath === undefined || repoPath.trim() === '') {
    return '';
  }
  return repoPathKey(repoPath);
}

const KIND_ORDER: Readonly<Record<string, number>> = {
  stack: 0,
  binary: 1,
  command: 2,
  dir: 3,
  file: 4,
  image: 5,
  url: 6,
};

export function sortQuickReachItems(
  items: readonly QuickReachItem[],
  mode: QuickReachSortMode,
): QuickReachItem[] {
  const copy = [...items];
  switch (mode) {
    case 'name':
      return copy.toSorted((a, b) => a.label.localeCompare(b.label));
    case 'kind':
      return copy.toSorted((a, b) => {
        const diff = (KIND_ORDER[a.kind] ?? 99) - (KIND_ORDER[b.kind] ?? 99);
        return diff !== 0 ? diff : a.label.localeCompare(b.label);
      });
    case 'recent':
      return copy.toSorted((a, b) => {
        const cmp = (b.last_used_at || '').localeCompare(a.last_used_at || '');
        return cmp !== 0 ? cmp : a.sort_order - b.sort_order;
      });
    case 'frequent':
      return copy.toSorted((a, b) => {
        const diff = b.use_count - a.use_count;
        return diff !== 0 ? diff : a.label.localeCompare(b.label);
      });
    case 'manual':
    default:
      return copy.toSorted((a, b) => a.sort_order - b.sort_order);
  }
}

export function filterByScope<T extends { readonly project_key: string }>(
  entries: readonly T[],
  activeRepoKey: string,
  filter: QuickReachScopeFilter,
): T[] {
  return entries.filter((entry) => {
    const key = entry.project_key.trim();
    if (filter === 'global') {
      return key === '';
    }
    if (filter === 'project') {
      return activeRepoKey !== '' && key === activeRepoKey;
    }
    return key === '' || (activeRepoKey !== '' && key === activeRepoKey);
  });
}
