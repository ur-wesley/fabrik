import { z } from 'zod';
import { STORAGE_WORKSPACE_KEY } from '../core/constants';
import { readString } from '../core/storage';
import {
  loadZodPersistedOrLegacy,
  saveZodPersisted,
  type PersistenceConfig,
} from '../lib/decision-machine';
import { normalizeRepoPath, repoPathKey } from '../lib/repo';

export interface PersistedWorkspace {
  readonly recents: readonly string[];
  readonly openTabs: readonly string[];
  readonly selectedTab: string | null;
  readonly collapsedLanes: readonly string[];
  readonly memFilterProject: boolean;
}

export const PersistedWorkspaceSchema = z.object({
  recents: z.array(z.string()),
  openTabs: z.array(z.string()),
  selectedTab: z.string().nullable(),
  collapsedLanes: z.array(z.string()),
  memFilterProject: z.boolean(),
});

const LegacyWorkspaceSchema = z.object({
  recents: z.array(z.unknown()).optional(),
  openTabs: z.array(z.unknown()).optional(),
  selectedTab: z.unknown().optional(),
  collapsedLanes: z.array(z.unknown()).optional(),
  memFilterProject: z.unknown().optional(),
  initApps: z.array(z.unknown()).optional(),
});

export const WORKSPACE_PERSISTENCE_CONFIG: PersistenceConfig<'ready', PersistedWorkspace> = {
  storageKey: STORAGE_WORKSPACE_KEY,
  version: 1,
  statusSchema: z.literal('ready'),
  contextSchema: PersistedWorkspaceSchema,
};

export function persistedWorkspaceDefaults(): PersistedWorkspace {
  return {
    recents: [],
    openTabs: [],
    selectedTab: null,
    collapsedLanes: [],
    memFilterProject: true,
  };
}

function stringListFrom(value: readonly unknown[] | undefined): readonly string[] {
  if (value === undefined) {
    return [];
  }
  return value.filter((item): item is string => typeof item === 'string');
}

function normalizeRepoList(paths: readonly string[]): readonly string[] {
  const seen = new Set<string>();
  const out: string[] = [];
  for (const raw of paths) {
    const normalized = normalizeRepoPath(raw);
    const key = repoPathKey(normalized);
    if (key === '' || seen.has(key)) {
      continue;
    }
    seen.add(key);
    out.push(normalized);
  }
  return out;
}

function sanitizeWorkspace(raw: PersistedWorkspace): PersistedWorkspace {
  const selected =
    raw.selectedTab !== null && raw.selectedTab !== '' ? normalizeRepoPath(raw.selectedTab) : null;
  return {
    recents: normalizeRepoList(raw.recents),
    openTabs: normalizeRepoList(raw.openTabs),
    selectedTab: selected !== null && selected !== '' ? selected : null,
    collapsedLanes: raw.collapsedLanes,
    memFilterProject: raw.memFilterProject,
  };
}

export function loadPersistedWorkspace(now = Date.now()): PersistedWorkspace {
  return sanitizeWorkspace(
    loadZodPersistedOrLegacy({
      config: WORKSPACE_PERSISTENCE_CONFIG,
      fallback: persistedWorkspaceDefaults,
      now,
      parseLegacy: (rawJson) => {
        const legacy = LegacyWorkspaceSchema.safeParse(rawJson);
        if (!legacy.success) {
          return null;
        }
        return {
          recents: stringListFrom(legacy.data.recents),
          openTabs: stringListFrom(legacy.data.openTabs),
          selectedTab: typeof legacy.data.selectedTab === 'string' ? legacy.data.selectedTab : null,
          collapsedLanes: stringListFrom(legacy.data.collapsedLanes),
          memFilterProject: legacy.data.memFilterProject !== false,
        };
      },
    }),
  );
}

export function hasPersistedWorkspace(): boolean {
  const raw = readString(STORAGE_WORKSPACE_KEY, null);
  return raw !== null && raw.trim() !== '';
}

export function resolveInitialSelectedRepo(initial: PersistedWorkspace): string | null {
  if (initial.openTabs.length === 0) {
    return null;
  }
  if (initial.selectedTab !== null) {
    const selectedKey = repoPathKey(initial.selectedTab);
    const matched = initial.openTabs.find((tab) => repoPathKey(tab) === selectedKey);
    if (matched !== undefined) {
      return matched;
    }
  }
  return initial.openTabs[0] ?? null;
}

export function savePersistedWorkspace(snapshot: PersistedWorkspace, now = Date.now()): void {
  saveZodPersisted(WORKSPACE_PERSISTENCE_CONFIG, sanitizeWorkspace(snapshot), now);
}
