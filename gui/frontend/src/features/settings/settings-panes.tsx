import { For, Show, createMemo, createSignal, onCleanup, onMount, type JSX } from 'solid-js';
import { isLocalEnv } from '../../lib/api/env-runtime';
import type { EditorInfo } from '../../../bindings/github.com/ur-wesley/fabrik/gui/models';
import { FastTip, TruncateTooltip } from '../../components/ui/action-tooltip';
import { Badge } from '../../components/ui/badge';
import { Button } from '../../components/ui/button';
import { Input } from '../../components/ui/input';
import { SegmentedControl } from '../../components/ui/segmented-control';
import { SelectField } from '../../components/ui/select';
import { useAppContext } from '../../context/app-context';
import { getGuiPathsInfo } from '../../core/gui-persistence';
import { api, type GlobalSyncStatusView } from '../../lib/api';
import { readDetectedEditors, readGlobalSyncStatus } from './settings-reads';
import { tabLabel } from '../../lib/repo';
import { isThemePref, setThemePref, themePref, type ThemePref } from '../../lib/theme';
import { cn } from '../../lib/utils';
import { editorDisplayLabel, useEditorPrefs, type EditorPresetId } from '../../stores/editor-prefs';
import { getPathDisplayPrefsStore, pathDisplayStyleLabel } from '../../stores/path-display-prefs';
import { ComposerPrefsCard } from './composer-prefs-card';
import { HighlightText, searchRowClass, useSettingsSearch } from './settings-highlight';
import { matchesSearchQuery } from './settings-search';
import { GroupLabel, PaneTitle, SettingCard, SettingRow, sectionById } from './settings-ui';
import { EmptyState } from '../../components/ui/empty-state';

const EDITOR_PRESET_IDS: ReadonlySet<string> = new Set([
  'auto',
  'cursor',
  'vscode',
  'zed',
  'windsurf',
  'system',
  'custom',
]);

function isEditorPresetId(value: string): value is EditorPresetId {
  return EDITOR_PRESET_IDS.has(value);
}

/** Icon classes are `i-mdi-*` masks; the pane adds the size. */
const THEME_OPTIONS: readonly {
  readonly value: ThemePref;
  readonly label: string;
  readonly icon: string;
}[] = [
  { value: 'system', label: 'System', icon: 'i-mdi-monitor' },
  { value: 'light', label: 'Light', icon: 'i-mdi-white-balance-sunny' },
  { value: 'dark', label: 'Dark', icon: 'i-mdi-weather-night' },
];

export function WorkspacePane(): JSX.Element {
  const [state, actions] = useAppContext();
  const search = useSettingsSearch();
  const editorStore = useEditorPrefs();
  const pathStore = getPathDisplayPrefsStore();
  const [detected, setDetected] = createSignal<readonly EditorInfo[]>([]);
  const [globalSync, setGlobalSync] = createSignal<GlobalSyncStatusView | null>(null);
  const [globalRemote, setGlobalRemote] = createSignal('');
  const [globalDir, setGlobalDir] = createSignal('');
  const [globalBusy, setGlobalBusy] = createSignal(false);

  // Late replies from an earlier probe (or from an unmounted pane) must not overwrite state.
  let disposed = false;
  let syncSeq = 0;

  onCleanup(() => {
    disposed = true;
  });

  const loadGlobalSync = async (fresh = false): Promise<void> => {
    const seq = ++syncSeq;
    const result = await readGlobalSyncStatus(fresh);
    if (disposed || seq !== syncSeq) {
      return;
    }
    if (result.isOk()) {
      setGlobalSync(result.value);
      setGlobalRemote(result.value.remote);
      setGlobalDir(result.value.dir);
    }
  };

  const initGlobalSync = async (): Promise<void> => {
    setGlobalBusy(true);
    const result = await api.syncGlobalInit(globalRemote().trim(), globalDir().trim());
    if (result.isOk()) {
      await loadGlobalSync(true);
    }
    setGlobalBusy(false);
  };

  const runGlobalSync = async (): Promise<void> => {
    setGlobalBusy(true);
    const result = await api.syncGlobalNow();
    if (result.isOk()) {
      await loadGlobalSync(true);
    }
    setGlobalBusy(false);
  };

  onMount(() => {
    void loadGlobalSync();
    // Editors are installed on this machine; a remote environment has no list to show.
    if (!isLocalEnv()) {
      return;
    }
    void readDetectedEditors().then((result) => {
      if (!disposed && result.isOk()) {
        setDetected(result.value);
      }
    });
  });
  const tabs = (): readonly string[] => state.openTabs;
  const editorOptions = createMemo(() => {
    const list = detected();
    if (list.length === 0) {
      return (['auto', 'cursor', 'vscode', 'zed', 'windsurf', 'system', 'custom'] as const).map(
        (id) => ({
          value: id,
          label: editorDisplayLabel(id),
        }),
      );
    }
    return list.map((entry) => ({
      value: entry.id,
      label: entry.available ? entry.label : `${entry.label} (not installed)`,
    }));
  });

  const openRecent = (path: string): void => {
    actions.setCurrentRepo(path);
  };

  const removeRecent = (path: string): void => {
    actions.removeRecentRepo(path);
  };

  const clearRecents = (): void => {
    actions.clearRecentRepos();
  };

  const guiPaths = getGuiPathsInfo();
  const settingsFilePath =
    guiPaths.settingsPath !== '' ? guiPaths.settingsPath : 'AppData/io.w4y.fabrik/settings.toml';
  const dataDirPath = guiPaths.dataDir !== '' ? guiPaths.dataDir : 'AppData/io.w4y.fabrik';

  return (
    <section data-testid="settings-workspace">
      <PaneTitle section={sectionById('workspace')} />

      <div>
        <GroupLabel>Appearance</GroupLabel>
        <SettingCard>
          <SettingRow
            label="Theme"
            hint="System follows the OS light or dark setting"
            searchKeywords="appearance theme color colour dark light system night day mode"
          >
            <SegmentedControl
              aria-label="Theme"
              value={themePref()}
              onChange={(value) => {
                if (isThemePref(value)) {
                  setThemePref(value);
                }
              }}
              options={THEME_OPTIONS.map((option) => ({
                value: option.value,
                label: option.label,
                icon: <span class={cn(option.icon, 'size-3.5')} aria-hidden="true" />,
              }))}
            />
          </SettingRow>
        </SettingCard>
      </div>

      <div class="mt-6">
        <ComposerPrefsCard />
      </div>

      <div class="mt-6">
        <GroupLabel>Default editor</GroupLabel>
        <Show
          when={isLocalEnv()}
          fallback={
            <p class="text-meta text-muted">
              Editors are detected on this machine. Remote files open in the in-app viewer.
            </p>
          }
        >
          <SettingCard>
            <SettingRow
              label="Open file links in"
              hint="Used when clicking file paths in chat and workbench views"
              searchKeywords="default editor auto cursor vscode zed windsurf system custom external"
            >
              <SelectField
                class="w-full max-w-xs"
                aria-label="Default external editor"
                value={editorStore.prefs().preset}
                onChange={(value) => {
                  if (isEditorPresetId(value)) {
                    editorStore.setPreset(value);
                  }
                }}
                options={editorOptions()}
              />
            </SettingRow>
            <Show when={editorStore.prefs().preset === 'custom'}>
              <SettingRow
                label="Custom command"
                hint="{path} {line} {col}"
                searchKeywords="default editor goto"
              >
                <Input
                  value={editorStore.prefs().customCommand}
                  onInput={(event) => {
                    editorStore.setCustomCommand(event.currentTarget.value);
                  }}
                  placeholder='cursor --goto "{path}:{line}:{col}"'
                  spellcheck={false}
                  class="h-9 w-full max-w-md text-code"
                />
              </SettingRow>
            </Show>
          </SettingCard>
        </Show>
      </div>

      <div class="mt-6">
        <GroupLabel>Path display</GroupLabel>
        <SettingCard>
          <SettingRow
            label="Path separator style"
            hint="Viewing format across headers, pickers, and tabs; backend commands keep OS paths"
            searchKeywords="path display unix forward slash native windows backslash"
          >
            <SelectField
              class="w-full max-w-xs"
              aria-label="Path display style"
              value={pathStore.prefs().style}
              onChange={(value) => {
                if (value === 'unix' || value === 'native') {
                  pathStore.setStyle(value);
                }
              }}
              options={[
                { value: 'unix', label: pathDisplayStyleLabel('unix') },
                { value: 'native', label: pathDisplayStyleLabel('native') },
              ]}
            />
          </SettingRow>
        </SettingCard>
      </div>

      <div class="mt-6">
        <GroupLabel>Preferences &amp; data location</GroupLabel>
        <SettingCard>
          <SettingRow
            label="User preferences file"
            hint={pathStore.formatPath(settingsFilePath)}
            searchKeywords="settings.toml toml config appdata io.w4y.fabrik preferences"
          >
            <div class="flex items-center gap-2">
              <Button
                variant="outline"
                size="sm"
                onClick={() => {
                  void api.guiOpenSettingsFile();
                }}
              >
                Open settings.toml
              </Button>
              <Button
                variant="ghost"
                size="sm"
                onClick={() => {
                  void api.guiRevealDataDir();
                }}
              >
                Reveal folder
              </Button>
            </div>
          </SettingRow>
          <SettingRow
            label="Global data folder"
            hint="Stores settings.toml, canvas.db, memory.db, quick-reach.db, and open tabs"
            searchKeywords={`appdata io.w4y.fabrik ${dataDirPath}`}
          >
            <TruncateTooltip
              title={pathStore.formatPath(dataDirPath)}
              triggerClass="block max-w-xs truncate text-code text-muted"
            >
              <span>{pathStore.formatPath(dataDirPath)}</span>
            </TruncateTooltip>
          </SettingRow>
        </SettingCard>
      </div>

      <div class="mt-6">
        <GroupLabel>Open tabs</GroupLabel>
        <Show
          when={tabs().length > 0}
          fallback={<EmptyState variant="compact" title="No open tabs" />}
        >
          <SettingCard>
            <ul class="divide-y divide-line">
              <For each={tabs()}>
                {(tab) => {
                  const label = (): string => tabLabel(tabs(), tab, pathStore.prefs().style);
                  const formatted = (): string => pathStore.formatPath(tab);
                  const isMatch = (): boolean =>
                    search.query().trim() !== '' &&
                    matchesSearchQuery(search.query(), 'Open tabs', label(), formatted(), tab);
                  return (
                    <li
                      data-search-match={isMatch() ? 'true' : undefined}
                      class={cn(
                        'flex items-center gap-3 px-4 py-3',
                        searchRowClass(search.query(), isMatch()),
                      )}
                    >
                      <span
                        class={cn(
                          'size-2 shrink-0 rounded-pill',
                          tab === state.currentRepo ? 'bg-success' : 'bg-line',
                        )}
                        aria-hidden="true"
                      />
                      <span class="min-w-0 flex-1">
                        <TruncateTooltip
                          title={label()}
                          triggerClass="block truncate text-body text-fg"
                        >
                          <HighlightText text={label()} />
                        </TruncateTooltip>
                        <TruncateTooltip
                          title={formatted()}
                          triggerClass="block truncate text-code text-muted"
                        >
                          <HighlightText text={formatted()} />
                        </TruncateTooltip>
                      </span>
                      <FastTip label="Close tab">
                        <Button
                          variant="ghost"
                          size="icon"
                          aria-label={`Close ${tab}`}
                          onClick={() => {
                            actions.closeTab(tab);
                          }}
                          class="size-8 shrink-0 hover:text-fg"
                        >
                          <span class="i-mdi-close size-4" aria-hidden="true" />
                        </Button>
                      </FastTip>
                    </li>
                  );
                }}
              </For>
            </ul>
          </SettingCard>
        </Show>
      </div>

      <div class="mt-6">
        <div class="flex items-center justify-between px-1">
          <GroupLabel>Recent repositories</GroupLabel>
          <Show when={state.recentRepos.length > 0}>
            <Button variant="ghost" size="sm" onClick={clearRecents} class="h-auto px-1 py-0.5">
              Clear
            </Button>
          </Show>
        </div>
        <Show
          when={state.recentRepos.length > 0}
          fallback={<EmptyState variant="compact" title="No recent repositories" />}
        >
          <SettingCard>
            <ul class="divide-y divide-line">
              <For each={state.recentRepos}>
                {(recent) => {
                  const subPath = (): string =>
                    pathStore.formatPath(recent.parent === '' ? recent.path : recent.parent);
                  const isMatch = (): boolean =>
                    search.query().trim() !== '' &&
                    matchesSearchQuery(
                      search.query(),
                      'Recent repositories',
                      recent.name,
                      recent.path,
                      subPath(),
                    );
                  return (
                    <li
                      data-search-match={isMatch() ? 'true' : undefined}
                      class={cn(
                        'flex items-center justify-between gap-4 px-4 py-3',
                        searchRowClass(search.query(), isMatch()),
                      )}
                    >
                      <Button
                        variant="ghost"
                        size="sm"
                        aria-label={'Open '.concat(recent.path)}
                        onClick={() => openRecent(recent.path)}
                        class="h-auto min-w-0 flex-1 flex-col items-start justify-start px-1 py-0.5 text-left"
                      >
                        <span class="block w-full truncate text-body text-fg hover:underline">
                          <HighlightText text={recent.name} />
                        </span>
                        <span class="block w-full truncate text-code text-muted">
                          <HighlightText text={subPath()} />
                        </span>
                      </Button>
                      <Show when={recent.path === state.currentRepo}>
                        <span class="text-meta font-medium text-success">Open</span>
                      </Show>
                      <Show when={recent.path !== state.currentRepo}>
                        <FastTip label="Remove from recents">
                          <Button
                            variant="ghost"
                            size="icon"
                            aria-label="Remove from recents"
                            onClick={() => removeRecent(recent.path)}
                            class="size-8 shrink-0 hover:text-danger"
                          >
                            <span class="i-mdi-close size-4" aria-hidden="true" />
                          </Button>
                        </FastTip>
                      </Show>
                    </li>
                  );
                }}
              </For>
            </ul>
          </SettingCard>
        </Show>
      </div>

      <Show when={isLocalEnv()}>
        <div class="mt-6" data-testid="settings-global-sync">
          <div class="mb-2 flex items-center justify-between gap-2">
            <GroupLabel>Personal Global Sync</GroupLabel>
            <Badge
              variant={globalSync()?.enabled ? 'success' : 'neutral'}
              data-testid="global-sync-status"
              class="shrink-0"
            >
              {globalSync()?.enabled ? 'enabled' : 'off'}
            </Badge>
          </div>
          <SettingCard>
            <SettingRow
              label="Git remote"
              hint="Personal repository that carries machine-wide memory, canvas, and flows"
              searchKeywords="global sync remote git memory canvas flows"
            >
              <Input
                aria-label="Global sync remote"
                value={globalRemote()}
                placeholder="git@example.com:me/fabrik-sync.git"
                disabled={globalBusy()}
                onInput={(event) => setGlobalRemote(event.currentTarget.value)}
                class="h-8 w-full max-w-72 text-code"
              />
            </SettingRow>
            <SettingRow
              label="Local clone folder"
              hint="Managed clone under AppData/io.w4y.fabrik/global-sync by default"
              searchKeywords="global sync folder dir clone appdata"
            >
              <Input
                aria-label="Global sync folder"
                value={globalDir()}
                placeholder="AppData/io.w4y.fabrik/global-sync"
                disabled={globalBusy()}
                onInput={(event) => setGlobalDir(event.currentTarget.value)}
                class="h-8 w-full max-w-72 text-code"
              />
            </SettingRow>
            <SettingRow
              label="Sync controls"
              hint={
                globalSync()?.repo_exists
                  ? `${globalSync()?.branch ?? 'main'} · ${(globalSync()?.include ?? []).join(', ')}`
                  : 'Initialize the personal sync repo, then pull or push'
              }
              searchKeywords="global sync now init pull push include"
            >
              <div class="flex flex-wrap items-center justify-end gap-2">
                <Button
                  variant="secondary"
                  size="sm"
                  disabled={globalBusy()}
                  onClick={() => {
                    void initGlobalSync();
                  }}
                  data-testid="global-sync-init"
                >
                  <span class="i-mdi-source-branch-plus size-3.5" aria-hidden="true" />
                  <span>{globalBusy() ? 'Working…' : 'Enable & Sync'}</span>
                </Button>
                <Button
                  variant="primary"
                  size="sm"
                  disabled={globalBusy()}
                  onClick={() => {
                    void runGlobalSync();
                  }}
                  data-testid="global-sync-now"
                >
                  <span class="i-mdi-sync size-3.5" aria-hidden="true" />
                  <span>Sync now</span>
                </Button>
              </div>
            </SettingRow>
          </SettingCard>
          <p class="mt-2 px-1 text-meta text-muted" data-testid="global-sync-quickreach-note">
            <span class="i-mdi-lock-outline mr-1 align-[-2px] size-3.5" aria-hidden="true" />
            Quick Reach is local-only and excluded from global sync.
          </p>
        </div>
      </Show>
    </section>
  );
}
