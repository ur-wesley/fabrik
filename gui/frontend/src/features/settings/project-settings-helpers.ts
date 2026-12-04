import type { BadgeVariant } from '../../components/ui/badge';
import type { ProjectConfig, RepoSyncStatus } from '../../lib/api';
import { api } from '../../lib/api';
import {
  cancelEffect,
  createDecisionMachine,
  invokeTask,
  type MachineSnapshot,
} from '../../lib/decision-machine';

export const WIKI_MODES = ['auto', 'deterministic', 'ai'] as const;

export function repoName(repo: string): string {
  const parts = repo.split(/[\\/]+/).filter((part) => part !== '');
  return parts[parts.length - 1] ?? repo;
}

export function syncBadge(status: RepoSyncStatus | null): {
  readonly variant: BadgeVariant;
  readonly label: string;
} {
  if (status === null) {
    return { variant: 'neutral', label: 'unknown' };
  }
  if (!status.has_remote) {
    return { variant: 'warning', label: 'no remote' };
  }
  if (status.dirty) {
    return { variant: 'warning', label: 'uncommitted changes' };
  }
  return { variant: 'success', label: 'ready' };
}

export function parseApps(raw: string): string[] {
  return raw
    .split(',')
    .map((entry) => entry.trim())
    .filter((entry) => entry !== '');
}

export type SyncAction = 'sync' | 'pull' | 'push' | '';
export type ProjectSyncAction = Exclude<SyncAction, ''>;
export type WikiConfig = NonNullable<ProjectConfig['wiki']>;
export type ProjectSection = NonNullable<ProjectConfig['project']>;
export type SessionSection = NonNullable<ProjectConfig['session']>;

export const DEFAULT_WIKI: WikiConfig = { dir: '', mode: 'auto', site: true, root_llms_txt: false };
export const DEFAULT_PROJECT: ProjectSection = {};
export const DEFAULT_SESSION: SessionSection = { auto_lock: false, auto_commit: false };

export const SYNC_SUCCESS_MESSAGES: Record<ProjectSyncAction, string> = {
  pull: 'Pulled project snapshot',
  push: 'Pushed project snapshot',
  sync: 'Project sync complete',
};

type SettingsLoadState = 'idle' | 'loading' | 'ready';

export interface SettingsLoadContext {
  readonly repo: string;
  readonly config: ProjectConfig | null;
  readonly status: RepoSyncStatus | null;
  readonly error: string | null;
}

type SettingsLoadEvent =
  | { readonly type: 'LOAD'; readonly repo: string }
  | { readonly type: 'REFRESH_STATUS'; readonly repo: string }
  | { readonly type: 'CLEAR' }
  | { readonly type: 'SET_CONFIG'; readonly config: ProjectConfig | null }
  | { readonly type: 'SET_ERROR'; readonly error: string | null }
  | {
      readonly type: '$LOADED';
      readonly config: ProjectConfig | null;
      readonly status: RepoSyncStatus | null;
      readonly error: string | null;
    }
  | { readonly type: '$STATUS'; readonly repo: string; readonly status: RepoSyncStatus | null };

const LOAD_ID = 'project-settings:load';
const STATUS_ID = 'project-settings:status';

interface LoadedPayload {
  readonly config: ProjectConfig | null;
  readonly status: RepoSyncStatus | null;
  readonly error: string | null;
}

function emptySettingsContext(repo = ''): SettingsLoadContext {
  return { repo, config: null, status: null, error: null };
}

export function createSettingsLoadMachine() {
  const loadTask = () =>
    invokeTask<SettingsLoadContext, SettingsLoadEvent, LoadedPayload>({
      id: LOAD_ID,
      cancelPrevious: true,
      run: async (ctx): Promise<LoadedPayload> => {
        const [configRes, statusRes] = await Promise.all([
          api.projectConfigGet(ctx.repo),
          api.syncStatus(ctx.repo),
        ]);
        return {
          config: configRes.isOk() ? configRes.value : null,
          status: statusRes.isOk() ? statusRes.value : null,
          error: configRes.isErr() ? configRes.error.message : null,
        };
      },
      onOk: (payload) => ({ type: '$LOADED', ...payload }),
    });

  const statusTask = () =>
    invokeTask<SettingsLoadContext, SettingsLoadEvent, RepoSyncStatus | null>({
      id: STATUS_ID,
      cancelPrevious: true,
      run: async (ctx) => {
        const res = await api.syncStatus(ctx.repo);
        return res.isOk() ? res.value : null;
      },
      onOk: (status, ctx) => ({ type: '$STATUS', repo: ctx.repo, status }),
      onErr: (_err, ctx) => ({ type: '$STATUS', repo: ctx.repo, status: null }),
    });

  const loadRule = {
    target: 'loading' as const,
    reenter: true,
    reduce: (
      snap: MachineSnapshot<SettingsLoadState, SettingsLoadContext>,
      ev: Extract<SettingsLoadEvent, { readonly type: 'LOAD' }>,
    ) => ({
      context: { ...snap.context, repo: ev.repo, error: null },
      effects: [loadTask()],
    }),
  };

  return createDecisionMachine<SettingsLoadState, SettingsLoadContext, SettingsLoadEvent>({
    id: 'project-settings:load',
    initial: 'idle',
    initialContext: () => emptySettingsContext(),
    states: {
      idle: { on: { LOAD: loadRule } },
      loading: {
        on: {
          LOAD: loadRule,
          $LOADED: {
            target: 'ready',
            reduce: (
              snap: MachineSnapshot<SettingsLoadState, SettingsLoadContext>,
              ev: Extract<SettingsLoadEvent, { readonly type: '$LOADED' }>,
            ) => ({
              context: {
                ...snap.context,
                config: ev.config,
                status: ev.status,
                error: ev.error,
              },
            }),
          },
        },
      },
      ready: { on: { LOAD: loadRule } },
    },
    onAny: {
      CLEAR: {
        target: 'idle',
        reenter: true,
        reduce: () => ({
          context: emptySettingsContext(),
          effects: [cancelEffect(LOAD_ID), cancelEffect(STATUS_ID)],
        }),
      },
      REFRESH_STATUS: {
        guard: (
          snap: MachineSnapshot<SettingsLoadState, SettingsLoadContext>,
          ev: Extract<SettingsLoadEvent, { readonly type: 'REFRESH_STATUS' }>,
        ) => ev.repo === snap.context.repo,
        reduce: () => ({ effects: [statusTask()] }),
      },
      SET_CONFIG: {
        reduce: (
          snap: MachineSnapshot<SettingsLoadState, SettingsLoadContext>,
          ev: Extract<SettingsLoadEvent, { readonly type: 'SET_CONFIG' }>,
        ) => ({ context: { ...snap.context, config: ev.config } }),
      },
      SET_ERROR: {
        reduce: (
          snap: MachineSnapshot<SettingsLoadState, SettingsLoadContext>,
          ev: Extract<SettingsLoadEvent, { readonly type: 'SET_ERROR' }>,
        ) => ({ context: { ...snap.context, error: ev.error } }),
      },
      $STATUS: {
        reduce: (
          snap: MachineSnapshot<SettingsLoadState, SettingsLoadContext>,
          ev: Extract<SettingsLoadEvent, { readonly type: '$STATUS' }>,
        ) => ({ context: { ...snap.context, status: ev.status } }),
      },
    },
  });
}
