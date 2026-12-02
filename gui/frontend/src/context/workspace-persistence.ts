import { z } from 'zod';
import { STORAGE_WORKSPACE_KEY } from '../core/constants';
import { readString } from '../core/storage';
import { getActiveEnv } from '../lib/api/env-runtime';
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
  readonly memFilterProject: boolean;
}

export const PersistedWorkspaceSchema = z.object({
  recents: z.array(z.string()),
  openTabs: z.array(z.string()),
  selectedTab: z.string().nullable(),
  memFilterProject: z.boolean(),
});

const LegacyWorkspaceSchema = z.object({
  recents: z.array(z.unknown()).optional(),
  openTabs: z.array(z.unknown()).optional(),
  selectedTab: z.unknown().optional(),
  memFilterProject: z.unknown().optional(),
  initApps: z.array(z.unknown()).optional(),
});

/**
 * Storage key for one environment. This machine keeps the original key, so existing state is
 * untouched; a remote environment gets its own key, so its tabs and recents never mix with local ones.
 */
export function scopedStorageKey(baseKey: string, envId: string = getActiveEnv()): string {
  return envId === 'local' ? baseKey : `${baseKey}@env:${envId}`;
}

export function workspaceStorageKey(): string {
  return scopedStorageKey(STORAGE_WORKSPACE_KEY);
}

export function workspacePersistenceConfig(): PersistenceConfig<'ready', PersistedWorkspace> {
  return {
    storageKey: workspaceStorageKey(),
    version: 1,
    statusSchema: z.literal('ready'),
    contextSchema: PersistedWorkspaceSchema,
  };
}

export function persistedWorkspaceDefaults(): PersistedWorkspace {
  return {
    recents: [],
    openTabs: [],
    selectedTab: null,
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
    memFilterProject: raw.memFilterProject,
  };
}

export function loadPersistedWorkspace(now = Date.now()): PersistedWorkspace {
  return sanitizeWorkspace(
    loadZodPersistedOrLegacy({
      config: workspacePersistenceConfig(),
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
          memFilterProject: legacy.data.memFilterProject !== false,
        };
      },
    }),
  );
}

export function hasPersistedWorkspace(): boolean {
  const raw = readString(workspaceStorageKey(), null);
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
  saveZodPersisted(workspacePersistenceConfig(), sanitizeWorkspace(snapshot), now);
}
