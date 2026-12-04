import { Show, createEffect, createSignal, type JSX } from 'solid-js';
import { toast } from 'solid-sonner';
import { Badge } from '../../components/ui/badge';
import { Button } from '../../components/ui/button';
import { EmptyState } from '../../components/ui/empty-state';
import { Input } from '../../components/ui/input';
import { SelectField } from '../../components/ui/select';
import { Switch } from '../../components/ui/switch';
import { useAppContext } from '../../context/app-context';
import { api, type ProjectConfig } from '../../lib/api';
import { cn } from '../../lib/utils';
import { getPathDisplayPrefsStore } from '../../stores/path-display-prefs';
import {
  createSettingsLoadMachine,
  DEFAULT_PROJECT,
  DEFAULT_SESSION,
  DEFAULT_WIKI,
  parseApps,
  repoName,
  SYNC_SUCCESS_MESSAGES,
  syncBadge,
  WIKI_MODES,
  type ProjectSection,
  type SessionSection,
  type SyncAction,
  type WikiConfig,
} from './project-settings-helpers';
import { GroupLabel, PaneTitle, SettingCard, SettingRow, sectionById } from './settings-ui';

export function ProjectSettingsPane(props: { readonly repo?: string }): JSX.Element {
  const [state] = useAppContext();
  const pathStore = getPathDisplayPrefsStore();
  const machine = createSettingsLoadMachine();
  const cfg = (): ProjectConfig | null => machine.context().config;
  const status = () => machine.context().status;
  const loading = (): boolean => machine.snapshot().status === 'loading';
  const error = (): string | null => machine.context().error;
  const [saving, setSaving] = createSignal(false);
  const [busy, setBusy] = createSignal<SyncAction>('');

  const repo = (): string => (props.repo ?? state.currentRepo ?? '').trim();
  const configPath = (): string => `${repo()}/.fabrik/config.toml`;

  const load = (target: string): void => {
    if (target === '') {
      machine.send({ type: 'CLEAR' });
      return;
    }
    machine.send({ type: 'LOAD', repo: target });
  };

  createEffect(() => {
    load(repo());
  });

  const refreshStatus = (): void => {
    const target = repo();
    if (target !== '') {
      machine.send({ type: 'REFRESH_STATUS', repo: target });
    }
  };

  const persist = async (update: (current: ProjectConfig) => ProjectConfig): Promise<void> => {
    const current = cfg();
    const target = repo();
    if (current === null || target === '') {
      return;
    }
    const next = update(structuredClone(current));
    machine.send({ type: 'SET_CONFIG', config: next });
    setSaving(true);
    machine.send({ type: 'SET_ERROR', error: null });
    const result = await api.projectConfigSave(target, next);
    if (result.isErr()) {
      machine.send({ type: 'SET_ERROR', error: result.error.message });
      toast.error(`Could not save .fabrik/config.toml: ${result.error.message}`);
    } else {
      machine.send({ type: 'SET_CONFIG', config: result.value });
      refreshStatus();
    }
    setSaving(false);
  };

  const runSync = async (action: Exclude<SyncAction, ''>): Promise<void> => {
    const target = repo();
    if (target === '') {
      return;
    }
    setBusy(action);
    machine.send({ type: 'SET_ERROR', error: null });
    let result;
    if (action === 'pull') {
      result = await api.syncPull(target);
    } else if (action === 'push') {
      result = await api.syncPush(target);
    } else {
      result = await api.syncNow(target);
    }
    if (result.isErr()) {
      machine.send({ type: 'SET_ERROR', error: result.error.message });
      toast.error(`Sync failed: ${result.error.message}`);
    } else {
      toast.success(SYNC_SUCCESS_MESSAGES[action]);
      refreshStatus();
    }
    setBusy('');
  };

  const wiki = (): WikiConfig => cfg()?.wiki ?? DEFAULT_WIKI;
  const project = (): ProjectSection => cfg()?.project ?? DEFAULT_PROJECT;
  const session = (): SessionSection => cfg()?.session ?? DEFAULT_SESSION;

  const setSyncFlag = (
    key: 'issues' | 'memory' | 'canvas' | 'auto_import' | 'auto_export',
    value: boolean,
  ): void => {
    void persist((current) => ({
      ...current,
      sync: { ...current.sync, [key]: value },
    }));
  };

  const setSessionFlag = (key: 'auto_lock' | 'auto_commit', value: boolean): void => {
    void persist((current) => ({
      ...current,
      session: {
        auto_lock: current.session?.auto_lock ?? false,
        auto_commit: current.session?.auto_commit ?? false,
        [key]: value,
      },
    }));
  };

  const setWiki = (patch: Partial<WikiConfig>): void => {
    void persist((current) => ({
      ...current,
      wiki: {
        dir: current.wiki?.dir ?? '',
        mode: current.wiki?.mode ?? 'auto',
        site: current.wiki?.site ?? true,
        root_llms_txt: current.wiki?.root_llms_txt ?? false,
        ...patch,
      },
    }));
  };

  const appsValue = (): string => (project().apps ?? []).join(', ');

  return (
    <section data-testid="settings-project">
      <PaneTitle
        section={sectionById('project')}
        actions={
          <Button
            variant="ghost"
            size="sm"
            disabled={repo() === '' || loading()}
            onClick={() => {
              load(repo());
            }}
            data-testid="project-reload"
          >
            <span class="i-mdi-refresh size-3.5" aria-hidden="true" />
            <span>Reload</span>
          </Button>
        }
      />

      <Show
        when={repo() !== ''}
        fallback={
          <EmptyState
            variant="compact"
            title="No project open"
            hint="Open a repository to edit its .fabrik/config.toml and sync settings."
          />
        }
      >
        <div class="mb-4 flex flex-wrap items-center justify-between gap-2 rounded-card border border-line bg-sunken px-3 py-2 text-meta">
          <span class="flex min-w-0 items-center gap-2">
            <span class="i-mdi-folder-cog-outline size-4 text-muted" aria-hidden="true" />
            <span class="truncate text-body-strong text-fg" data-testid="project-repo-name">
              {repoName(repo())}
            </span>
          </span>
          <span class="truncate text-code text-muted" data-testid="project-config-path">
            {pathStore.formatPath(configPath())}
          </span>
        </div>

        <Show when={error() !== null}>
          <p class="mb-4 text-meta text-danger" data-testid="project-error">
            {error()}
          </p>
        </Show>

        <div>
          <div class="mb-2 flex items-center justify-between gap-2">
            <GroupLabel>Git Data Sharing</GroupLabel>
            <Badge
              variant={syncBadge(status()).variant}
              data-testid="project-sync-status"
              class="shrink-0"
            >
              {syncBadge(status()).label}
            </Badge>
          </div>
          <SettingCard>
            <SettingRow
              label="Sync issues"
              hint="Share this repository issue tracker through the Fabrik snapshot"
              searchKeywords="issues tracker sync git"
            >
              <Switch
                aria-label="Sync issues"
                checked={cfg()?.sync.issues ?? false}
                disabled={saving()}
                onChange={(checked) => setSyncFlag('issues', checked)}
              />
            </SettingRow>
            <SettingRow
              label="Sync memory"
              hint="Share project memory observations through the Fabrik snapshot"
              searchKeywords="memory observations sync git"
            >
              <Switch
                aria-label="Sync memory"
                checked={cfg()?.sync.memory ?? false}
                disabled={saving()}
                onChange={(checked) => setSyncFlag('memory', checked)}
              />
            </SettingRow>
            <SettingRow
              label="Sync canvas"
              hint="Share boards and thoughts through the Fabrik snapshot"
              searchKeywords="canvas boards thoughts sync git"
            >
              <Switch
                aria-label="Sync canvas"
                checked={cfg()?.sync.canvas ?? false}
                disabled={saving()}
                onChange={(checked) => setSyncFlag('canvas', checked)}
              />
            </SettingRow>
            <SettingRow
              label="Auto-import after pull"
              hint="Hash-gated import of changed .fabrik/export snapshots"
              searchKeywords="import pull auto hash"
            >
              <Switch
                aria-label="Auto-import after pull"
                checked={cfg()?.sync.auto_import ?? false}
                disabled={saving()}
                onChange={(checked) => setSyncFlag('auto_import', checked)}
              />
            </SettingRow>
            <SettingRow
              label="Auto-export before push"
              hint="Export enabled stores before committing the snapshot"
              searchKeywords="export push commit auto"
            >
              <Switch
                aria-label="Auto-export before push"
                checked={cfg()?.sync.auto_export ?? false}
                disabled={saving()}
                onChange={(checked) => setSyncFlag('auto_export', checked)}
              />
            </SettingRow>
            <SettingRow
              label="Sync branch"
              hint="Optional orphan branch for the snapshot; empty uses the current branch"
              searchKeywords="branch orphan ref sync"
            >
              <Input
                aria-label="Sync branch"
                value={cfg()?.sync.branch ?? ''}
                placeholder="current branch"
                disabled={saving()}
                onChange={(event) => {
                  const value = event.currentTarget.value.trim();
                  void persist((current) => ({
                    ...current,
                    sync: { ...current.sync, branch: value },
                  }));
                }}
                class="h-8 w-full max-w-48 text-code"
              />
            </SettingRow>
            <SettingRow
              label="Sync now"
              hint={
                status()?.remote
                  ? `${status()?.remote} · ${status()?.branch ?? 'current branch'} · ${status()?.mode ?? 'current_branch'}`
                  : 'Run the repository snapshot sync'
              }
              searchKeywords="sync now pull push status remote branch"
            >
              <div class="flex flex-wrap items-center justify-end gap-2">
                <Button
                  variant="secondary"
                  size="sm"
                  disabled={saving() || busy() !== ''}
                  onClick={() => {
                    void runSync('pull');
                  }}
                  data-testid="project-pull"
                >
                  <span class="i-mdi-arrow-down size-3.5" aria-hidden="true" />
                  <span>{busy() === 'pull' ? 'Pulling…' : 'Pull'}</span>
                </Button>
                <Button
                  variant="secondary"
                  size="sm"
                  disabled={saving() || busy() !== ''}
                  onClick={() => {
                    void runSync('push');
                  }}
                  data-testid="project-push"
                >
                  <span class="i-mdi-arrow-up size-3.5" aria-hidden="true" />
                  <span>{busy() === 'push' ? 'Pushing…' : 'Push'}</span>
                </Button>
                <Button
                  variant="primary"
                  size="sm"
                  disabled={saving() || busy() !== ''}
                  onClick={() => {
                    void runSync('sync');
                  }}
                  data-testid="project-sync-now"
                >
                  <span class="i-mdi-sync size-3.5" aria-hidden="true" />
                  <span>{busy() === 'sync' ? 'Syncing…' : 'Sync now'}</span>
                </Button>
              </div>
            </SettingRow>
          </SettingCard>
          <p class="mt-2 px-1 text-meta text-muted" data-testid="project-quickreach-note">
            <span class="i-mdi-lock-outline mr-1 align-[-2px] size-3.5" aria-hidden="true" />
            Quick Reach is local-only and is never synced.
          </p>
        </div>

        <div class="mt-6">
          <GroupLabel>Project Defaults</GroupLabel>
          <SettingCard>
            <SettingRow
              label="Wiki directory"
              hint="Where generated wiki pages and site assets are written"
              searchKeywords="wiki docs directory"
            >
              <Input
                aria-label="Wiki directory"
                value={wiki().dir ?? ''}
                placeholder=".fabrik/wiki"
                disabled={saving()}
                onChange={(event) => {
                  const value = event.currentTarget.value.trim();
                  setWiki({ dir: value });
                }}
                class="h-8 w-full max-w-60 text-code"
              />
            </SettingRow>
            <SettingRow
              label="Wiki mode"
              hint="Auto, deterministic, or AI generation"
              searchKeywords="wiki auto deterministic ai mode"
            >
              <SelectField
                class="w-full max-w-40"
                aria-label="Wiki mode"
                value={wiki().mode ?? 'auto'}
                onChange={(value) => {
                  setWiki({ mode: value });
                }}
                options={WIKI_MODES.map((mode) => ({ value: mode, label: mode }))}
              />
            </SettingRow>
            <SettingRow
              label="Generate wiki site"
              hint="Write a browsable site alongside wiki pages"
              searchKeywords="wiki site html"
            >
              <Switch
                aria-label="Generate wiki site"
                checked={wiki().site ?? true}
                disabled={saving()}
                onChange={(checked) => setWiki({ site: checked })}
              />
            </SettingRow>
            <SettingRow
              label="Root llms.txt"
              hint="Write a root llms.txt for agents"
              searchKeywords="wiki llms txt agents"
            >
              <Switch
                aria-label="Root llms.txt"
                checked={wiki().root_llms_txt ?? false}
                disabled={saving()}
                onChange={(checked) => setWiki({ root_llms_txt: checked })}
              />
            </SettingRow>
            <SettingRow
              label="Default agent"
              hint="Agent used when starting sessions in this project"
              searchKeywords="agent default"
            >
              <Input
                aria-label="Default agent"
                value={project().agent ?? ''}
                placeholder="build"
                disabled={saving()}
                onChange={(event) => {
                  const value = event.currentTarget.value.trim();
                  void persist((current) => ({
                    ...current,
                    project: { ...current.project, agent: value },
                  }));
                }}
                class="h-8 w-full max-w-48 text-code"
              />
            </SettingRow>
            <SettingRow
              label="Project apps"
              hint="Comma-separated app names this project exposes"
              searchKeywords="apps applications"
            >
              <Input
                aria-label="Project apps"
                value={appsValue()}
                placeholder="app-one, app-two"
                disabled={saving()}
                onChange={(event) => {
                  const apps = parseApps(event.currentTarget.value);
                  void persist((current) => ({
                    ...current,
                    project: { ...current.project, apps },
                  }));
                }}
                class="h-8 w-full max-w-60 text-code"
              />
            </SettingRow>
            <SettingRow
              label="Session auto-lock"
              hint="Lock agent sessions automatically when idle"
              searchKeywords="session lock auto"
            >
              <Switch
                aria-label="Session auto-lock"
                checked={session().auto_lock}
                disabled={saving()}
                onChange={(checked) => setSessionFlag('auto_lock', checked)}
              />
            </SettingRow>
            <SettingRow
              label="Session auto-commit"
              hint="Commit agent changes automatically after a session"
              searchKeywords="session commit auto"
            >
              <Switch
                aria-label="Session auto-commit"
                checked={session().auto_commit}
                disabled={saving()}
                onChange={(checked) => setSessionFlag('auto_commit', checked)}
              />
            </SettingRow>
          </SettingCard>
        </div>

        <Show when={loading()}>
          <p class="mt-4 text-meta text-muted" data-testid="project-loading">
            Loading .fabrik/config.toml…
          </p>
        </Show>
        <p class={cn('mt-4 text-meta text-muted', loading() && 'hidden')}>
          Changes save directly to <code class="text-code">{'.fabrik/config.toml'}</code>.
        </p>
      </Show>
    </section>
  );
}
