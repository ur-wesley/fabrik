import { Show, createEffect, createSignal, type JSX } from 'solid-js';
import { toast } from 'solid-sonner';
import { Button } from '../../components/ui/button';
import { EmptyState } from '../../components/ui/empty-state';
import { Input } from '../../components/ui/input';
import { SelectField } from '../../components/ui/select';
import { Switch } from '../../components/ui/switch';
import { Capability } from '../../../bindings/github.com/ur-wesley/fabrik/gui/internal/remoteserver/models';
import { useAppContext } from '../../context/app-context';
import {
  api,
  removeHandoffRule,
  upsertHandoffRule,
  type ColumnHandoffRule,
  type ProjectConfig,
} from '../../lib/api';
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
  WIKI_MODES,
  type ProjectSection,
  type SessionSection,
  type SyncAction,
  type WikiConfig,
} from './project-settings-helpers';
import { GroupLabel, PaneTitle, SettingCard, SettingRow, sectionById } from './settings-ui';
import { ProjectLeadFields } from './project-lead-fields';
import { ProjectHandoffsSection } from './project-handoffs-section';
import { ProjectSyncSection } from './project-sync-section';
import { useRemotePermissions } from '../environments/use-remote-permissions';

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
  // This pane writes .fabrik/config.toml and git-syncs the active machine's repo, so a remote
  // needs edit for the config and git write for pull/push/sync. Local is unrestricted.
  const perms = useRemotePermissions();
  const canEditConfig = (): boolean => perms.can(Capability.CapEdit);
  const editDenied = (): string | undefined => perms.deniedTitle(Capability.CapEdit);
  const canGitSync = (): boolean => perms.can(Capability.CapGitWrite);
  const syncDenied = (): string | undefined => perms.deniedTitle(Capability.CapGitWrite);
  const lockedReasons = (): readonly string[] => {
    const out: string[] = [];
    const edit = editDenied();
    if (edit !== undefined) {
      out.push(`${edit}: changing .fabrik/config.toml needs Edit project data.`);
    }
    const sync = syncDenied();
    if (sync !== undefined) {
      out.push(`${sync}: pulling, pushing or syncing needs Git write.`);
    }
    return out;
  };

  const repo = (): string => (props.repo ?? state.currentRepo ?? '').trim();
  const configPath = (): string => `${repo()}/.fabrik/config.toml`;

  const load = (target: string): void => {
    if (target === '') {
      machine.send({ type: 'CLEAR' });
      return;
    }
    machine.send({ type: 'LOAD', repo: target });
  };

  // The first run covers mount. Repo switches are deferred while another screen is shown: the
  // tracked screen re-runs this effect on return, so the newest repo still loads then.
  let primed = false;
  createEffect(() => {
    const target = repo();
    if (primed && state.screen !== 'settings') {
      return;
    }
    primed = true;
    load(target);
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
    if (current === null || target === '' || !canEditConfig()) {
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
    if (target === '' || !canGitSync()) {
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

  const handoffs = (): readonly ColumnHandoffRule[] => cfg()?.workflow?.handoffs ?? [];

  const saveHandoff = (rule: ColumnHandoffRule | null, laneStatus: string): void => {
    void persist((current) => {
      const currentHandoffs = current.workflow?.handoffs ?? [];
      return {
        ...current,
        workflow: {
          handoffs:
            rule === null
              ? removeHandoffRule(currentHandoffs, laneStatus)
              : upsertHandoffRule(currentHandoffs, rule),
        },
      };
    });
  };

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

        <Show when={lockedReasons().length > 0}>
          <p
            role="status"
            data-testid="project-denied-note"
            class="surface-banner mb-4 rounded-floating border-line bg-warning-bg px-4 py-3 text-body text-fg"
          >
            {lockedReasons().join(' ')}
          </p>
        </Show>

        <Show when={error() !== null}>
          <p class="mb-4 text-meta text-danger" data-testid="project-error">
            {error()}
          </p>
        </Show>

        <ProjectSyncSection
          status={status()}
          sync={
            cfg()?.sync ?? {
              issues: false,
              memory: false,
              canvas: false,
              auto_import: false,
              auto_export: false,
              branch: '',
            }
          }
          saving={saving() || !canEditConfig()}
          busy={busy()}
          gitWriteDenied={syncDenied()}
          onToggleFlag={setSyncFlag}
          onBranchChange={(value) => {
            void persist((current) => ({
              ...current,
              sync: { ...current.sync, branch: value },
            }));
          }}
          onRunSync={(action) => {
            void runSync(action);
          }}
        />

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
                disabled={saving() || !canEditConfig()}
                title={editDenied()}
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
                disabled={saving() || !canEditConfig()}
                title={editDenied()}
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
              <span class="inline-flex shrink-0" title={editDenied()}>
                <Switch
                  aria-label="Generate wiki site"
                  checked={wiki().site ?? true}
                  disabled={saving() || !canEditConfig()}
                  onChange={(checked) => setWiki({ site: checked })}
                />
              </span>
            </SettingRow>
            <SettingRow
              label="Root llms.txt"
              hint="Write a root llms.txt for agents"
              searchKeywords="wiki llms txt agents"
            >
              <span class="inline-flex shrink-0" title={editDenied()}>
                <Switch
                  aria-label="Root llms.txt"
                  checked={wiki().root_llms_txt ?? false}
                  disabled={saving() || !canEditConfig()}
                  onChange={(checked) => setWiki({ root_llms_txt: checked })}
                />
              </span>
            </SettingRow>
            <ProjectLeadFields
              repo={repo()}
              saving={saving() || !canEditConfig()}
              leadType={cfg()?.lead?.type ?? ''}
              leadID={cfg()?.lead?.id ?? ''}
              autoTriage={cfg()?.lead?.auto_triage_unassigned ?? false}
              defaultAgent={project().agent ?? ''}
              onLeadChange={(value) => {
                const [kind, ...rest] = value.split(':');
                const id = rest.join(':').trim();
                const type = kind === 'agent' || kind === 'squad' ? kind : '';
                void persist((current) => ({
                  ...current,
                  lead: {
                    type,
                    id: type === '' ? '' : id,
                    auto_triage_unassigned: current.lead?.auto_triage_unassigned ?? false,
                  },
                }));
              }}
              onAutoTriage={(value) => {
                void persist((current) => ({
                  ...current,
                  lead: {
                    type: current.lead?.type ?? '',
                    id: current.lead?.id ?? '',
                    auto_triage_unassigned: value,
                  },
                }));
              }}
              onDefaultAgent={(value) => {
                void persist((current) => ({
                  ...current,
                  project: { ...current.project, agent: value.trim() },
                }));
              }}
            />
            <SettingRow
              label="Project apps"
              hint="Comma-separated app names this project exposes"
              searchKeywords="apps applications"
            >
              <Input
                aria-label="Project apps"
                value={appsValue()}
                placeholder="app-one, app-two"
                disabled={saving() || !canEditConfig()}
                title={editDenied()}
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
              <span class="inline-flex shrink-0" title={editDenied()}>
                <Switch
                  aria-label="Session auto-lock"
                  checked={session().auto_lock}
                  disabled={saving() || !canEditConfig()}
                  onChange={(checked) => setSessionFlag('auto_lock', checked)}
                />
              </span>
            </SettingRow>
            <SettingRow
              label="Session auto-commit"
              hint="Commit agent changes automatically after a session"
              searchKeywords="session commit auto"
            >
              <span class="inline-flex shrink-0" title={editDenied()}>
                <Switch
                  aria-label="Session auto-commit"
                  checked={session().auto_commit}
                  disabled={saving() || !canEditConfig()}
                  onChange={(checked) => setSessionFlag('auto_commit', checked)}
                />
              </span>
            </SettingRow>
          </SettingCard>
        </div>

        <ProjectHandoffsSection
          handoffs={handoffs()}
          saving={saving() || !canEditConfig()}
          onSave={saveHandoff}
        />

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
