import { type JSX, createEffect, createMemo, createSignal, For, Show } from 'solid-js';
import { toast } from 'solid-sonner';
import { useAppContext } from '../../context/app-context';
import { api } from '../../lib/api';
import { isLocalEnv } from '../../lib/api/env-runtime';
import {
  getServerInfo,
  suggestServerDirectories,
  type ServerDirSuggestions,
  type ServerInfo,
} from '../../lib/api/server-info';
import { createDebouncedSearchPreset } from '../../lib/decision-machine';
import { suggestFuzzy } from '../../lib/fuzzy';
import { appendPathSeparator, normalizeRepoPath, repoPathKey, toRecentRepo } from '../../lib/repo';
import type { DirectoryEntry, DirectorySuggestions, RecentRepo } from '../../types/workspace';
import { FastTip } from '../../components/ui/action-tooltip';
import { Button } from '../../components/ui/button';
import {
  CommandDialog,
  CommandEmpty,
  CommandGroup,
  CommandInput,
  CommandList,
} from '../../components/ui/command';
import { CloneRepoForm } from './clone-repo-form';
import { PickerRow } from './project-picker-row';
import { Kbd } from '../../components/ui/kbd';
import { Spinner } from '../../components/ui/spinner';
import { EmptyState } from '../../components/ui/empty-state';
import { useRemotePermissions } from '../environments/use-remote-permissions';
import { Capability } from '../../../bindings/github.com/ur-wesley/fabrik/gui/internal/remoteserver/models';

interface DirSearchInput {
  readonly input: string;
  readonly fallbackRoot: string;
}

function emptyDirSuggestions(): DirectorySuggestions {
  return {
    base_dir: '',
    entries: [],
    exact_entry: null,
    exact_exists: false,
    normalized_input: '',
  };
}

// Windows drive, UNC or POSIX absolute path.
const ABSOLUTE_PATH = /^(?:\/|\\\\|[A-Za-z]:[\\/])/;

// remoteSuggestInput sends an absolute query as typed. A plain name is searched inside the first
// shared folder (root), so the server only ever sees paths it can check.
export function remoteSuggestInput(query: string, root: string): string {
  const trimmed = query.trim();
  if (ABSOLUTE_PATH.test(trimmed) || root === '') {
    return trimmed;
  }
  return `${appendPathSeparator(root)}${trimmed}`;
}

function remoteDirSuggestions(res: ServerDirSuggestions): DirectorySuggestions {
  return {
    normalized_input: '',
    base_dir: res.base,
    exact_exists: false,
    exact_entry: null,
    entries: res.entries.map((entry) => ({
      path: entry.path,
      name: entry.name,
      parent: res.base,
      is_fabrik: false,
      is_git: entry.is_git_repo,
    })),
  };
}

function filterRepoList(items: readonly RecentRepo[], rawQuery: string): readonly RecentRepo[] {
  const trimmed = rawQuery.trim();
  if (trimmed === '') {
    return items;
  }
  const normalized = normalizeRepoPath(trimmed);
  const direct = suggestFuzzy(trimmed, items);
  if (normalized === '' || normalized === trimmed) {
    return direct;
  }
  const seen = new Set(direct.map((item) => repoPathKey(item.path)));
  const extra = suggestFuzzy(normalized, items).filter((item) => !seen.has(repoPathKey(item.path)));
  return [...direct, ...extra];
}

export function ProjectPicker(): JSX.Element {
  const perms = useRemotePermissions();
  const [state, actions] = useAppContext();
  const [browsing, setBrowsing] = createSignal(false);
  // A remote server has no OS folder dialog: folders come from its roots and repos are cloned there.
  const remote = !isLocalEnv();
  const [serverInfo, setServerInfo] = createSignal<ServerInfo | null>(null);
  const [serverInfoError, setServerInfoError] = createSignal('');
  const [cloning, setCloning] = createSignal(false);
  const remoteRoot = (): string => serverInfo()?.roots[0] ?? '';
  const loadServerInfo = (): void => {
    void getServerInfo().then((res) => {
      if (res.isOk()) {
        setServerInfoError('');
        setServerInfo(res.value);
      } else {
        setServerInfoError(res.error.message);
      }
    });
  };
  if (remote) {
    loadServerInfo();
  }
  const [selectedValue, setSelectedValue] = createSignal('');
  let inputEl: HTMLInputElement | undefined;

  // The server's refusal for the last remote query, shown inline. Empty when the last query worked.
  const [dirError, setDirError] = createSignal('');

  const dirSearch = createDebouncedSearchPreset<DirSearchInput, DirectorySuggestions>({
    debounceMs: 60,
    id: 'project-picker-dirs',
    initialData: emptyDirSuggestions(),
    run: async ({ fallbackRoot, input }) => {
      if (remote) {
        const res = await suggestServerDirectories(remoteSuggestInput(input, fallbackRoot), 25);
        if (res.isOk()) {
          setDirError('');
          return remoteDirSuggestions(res.value);
        }
        setDirError(res.error.message);
        return emptyDirSuggestions();
      }
      const res = await api.suggestDirectories(input, fallbackRoot, 25);
      return res.isOk() ? res.value : emptyDirSuggestions();
    },
  });

  createEffect(() => {
    const query = state.pickerQuery.trim();
    if (!state.pickerOpen || query === '') {
      setDirError('');
      dirSearch.clear();
      return;
    }
    const root = remote ? remoteRoot() : (state.currentRepo ?? '');
    dirSearch.search({ fallbackRoot: root, input: state.pickerQuery });
  });

  const tabRepos = createMemo(() => state.openTabs.map(toRecentRepo));
  const poolRepos = createMemo(() => {
    const tabKeys = new Set(state.openTabs.map(repoPathKey));
    return state.recentRepos.filter((repo) => !tabKeys.has(repoPathKey(repo.path)));
  });

  const filteredTabs = createMemo(() => filterRepoList(tabRepos(), state.pickerQuery));
  const filteredPools = createMemo(() => filterRepoList(poolRepos(), state.pickerQuery));

  const renderedRepoKeys = createMemo(() => {
    const keys = new Set<string>();
    for (const repo of filteredTabs()) {
      keys.add(repoPathKey(repo.path));
    }
    for (const repo of filteredPools()) {
      keys.add(repoPathKey(repo.path));
    }
    return keys;
  });

  const dirEntries = createMemo((): readonly DirectoryEntry[] => {
    if (state.pickerQuery.trim() === '') {
      return [];
    }
    const known = renderedRepoKeys();
    return dirSearch.data().entries.filter((entry) => !known.has(repoPathKey(entry.path)));
  });

  const exactFolder = createMemo((): DirectoryEntry | null => {
    if (state.pickerQuery.trim() === '') {
      return null;
    }
    const data = dirSearch.data();
    if (!data.exact_exists || data.exact_entry === null) {
      return null;
    }
    const key = repoPathKey(data.exact_entry.path);
    if (renderedRepoKeys().has(key)) {
      return null;
    }
    if (dirEntries().some((entry) => repoPathKey(entry.path) === key)) {
      return null;
    }
    return data.exact_entry;
  });

  const selectablePaths = createMemo((): readonly string[] => {
    const out: string[] = [];
    const exact = exactFolder();
    if (exact !== null) {
      out.push(exact.path);
    }
    for (const repo of filteredTabs()) {
      out.push(repo.path);
    }
    for (const repo of filteredPools()) {
      out.push(repo.path);
    }
    for (const entry of dirEntries()) {
      out.push(entry.path);
    }
    return out;
  });

  createEffect(() => {
    const paths = selectablePaths();
    const current = selectedValue();
    if (paths.length === 0) {
      if (current !== '') {
        setSelectedValue('');
      }
      return;
    }
    if (current === '' || !paths.includes(current)) {
      setSelectedValue(paths[0] ?? '');
    }
  });

  const activeKey = (): string => repoPathKey(state.currentRepo ?? '');

  const choose = (path: string): void => {
    actions.setCurrentRepo(normalizeRepoPath(path));
  };

  const removeRecent = (path: string): void => {
    actions.removeRecentRepo(path);
  };

  const completeDirectory = (path: string): void => {
    const nextQuery = appendPathSeparator(path);
    actions.setPickerQuery(nextQuery);
    queueMicrotask(() => {
      if (inputEl !== undefined) {
        inputEl.focus();
        inputEl.setSelectionRange(nextQuery.length, nextQuery.length);
      }
    });
  };

  const handleBrowseDir = async (): Promise<void> => {
    if (remote || browsing()) {
      return;
    }
    setBrowsing(true);
    try {
      const typed = state.pickerQuery.trim();
      const initialDir = typed !== '' ? normalizeRepoPath(typed) : (state.currentRepo ?? '');
      const res = await api.selectDirectory(initialDir);
      if (!res.isOk()) {
        toast.error(res.error.message);
        inputEl?.focus();
        return;
      }
      if (res.value !== '') {
        choose(res.value);
        return;
      }
      inputEl?.focus();
    } finally {
      setBrowsing(false);
    }
  };

  const handleKeyDown = (event: KeyboardEvent): void => {
    if ((event.ctrlKey || event.metaKey) && !event.altKey && event.key.toLowerCase() === 'o') {
      event.preventDefault();
      void handleBrowseDir();
      return;
    }
    if (
      event.key === 'Tab' &&
      !event.shiftKey &&
      !event.ctrlKey &&
      !event.metaKey &&
      !event.altKey
    ) {
      const paths = selectablePaths();
      const target =
        selectedValue() !== '' && paths.includes(selectedValue())
          ? selectedValue()
          : (paths[0] ?? '');
      if (target !== '') {
        event.preventDefault();
        completeDirectory(target);
      }
    }
  };

  const dirGroupHeading = (): string => {
    const base = dirSearch.data().base_dir;
    return base !== '' ? `Directories in ${base}` : 'Directories';
  };

  const emptyMessage = (): string => {
    const query = state.pickerQuery.trim();
    if (query === '') {
      return 'No recent projects — type a path or browse for a folder';
    }
    const normalized = dirSearch.data().normalized_input || normalizeRepoPath(query);
    return normalized !== ''
      ? `No matching projects or directories at ${normalized}`
      : 'No matching projects or directories';
  };

  return (
    <CommandDialog
      open={state.pickerOpen}
      onOpenChange={actions.setPicker}
      value={selectedValue()}
      onValueChange={setSelectedValue}
      shouldFilter={false}
      label="Switch project"
    >
      <div onKeyDown={handleKeyDown}>
        <CommandInput
          ref={(el) => {
            inputEl = el;
          }}
          value={state.pickerQuery}
          onValueChange={actions.setPickerQuery}
          placeholder="Filter projects or type a folder path (Tab to complete)…"
          aria-label="Filter projects"
          rightSlot={
            <Show when={!remote}>
              <FastTip label="Browse folder…" kbd="Mod+O" disabled={browsing()}>
                <Button
                  variant="ghost"
                  size="icon"
                  aria-label="Select directory"
                  disabled={browsing()}
                  onClick={() => {
                    void handleBrowseDir();
                  }}
                  class="size-8 shrink-0 text-muted hover:text-fg"
                >
                  <Show
                    when={browsing()}
                    fallback={<span class="size-4 i-mdi-folder-open-outline" aria-hidden="true" />}
                  >
                    <Spinner size="md" />
                  </Show>
                </Button>
              </FastTip>
            </Show>
          }
        />

        <Show when={remote && dirError() !== ''}>
          <div role="alert" class="px-3 pt-2 text-meta text-danger">
            <span class="block min-w-0 truncate">{dirError()}</span>
          </div>
        </Show>

        <Show when={remote && serverInfoError() !== ''}>
          <div
            role="alert"
            class="flex items-center justify-between gap-2 px-3 pt-2 text-meta text-danger"
          >
            <span class="min-w-0 truncate">
              Could not load the server's folders: {serverInfoError()}
            </span>
            <Button type="button" variant="ghost" size="sm" onClick={loadServerInfo}>
              Retry
            </Button>
          </div>
        </Show>

        <Show
          when={!cloning()}
          fallback={
            <CloneRepoForm
              roots={serverInfo()?.roots ?? []}
              onCloned={(path) => {
                setCloning(false);
                choose(path);
              }}
              onCancel={() => setCloning(false)}
            />
          }
        >
          <CommandList>
            <Show when={!dirSearch.loading()}>
              <CommandEmpty>
                <EmptyState variant="compact" title={emptyMessage()} />
              </CommandEmpty>
            </Show>

            <Show when={exactFolder()}>
              {(entry) => (
                <CommandGroup heading="Current folder">
                  <PickerRow
                    path={entry().path}
                    name={entry().name}
                    parent={entry().parent}
                    kind="exact"
                    isActive={activeKey() === repoPathKey(entry().path)}
                    isFabrik={entry().is_fabrik}
                    isGit={entry().is_git}
                    onChoose={choose}
                  />
                </CommandGroup>
              )}
            </Show>

            <Show when={filteredTabs().length > 0}>
              <CommandGroup heading="Open tabs">
                <For each={filteredTabs()}>
                  {(repo) => (
                    <PickerRow
                      path={repo.path}
                      name={repo.name}
                      parent={repo.parent}
                      kind="tab"
                      isActive={activeKey() === repoPathKey(repo.path)}
                      onChoose={choose}
                    />
                  )}
                </For>
              </CommandGroup>
            </Show>

            <Show when={filteredPools().length > 0}>
              <CommandGroup heading="Recent">
                <For each={filteredPools()}>
                  {(repo) => (
                    <PickerRow
                      path={repo.path}
                      name={repo.name}
                      parent={repo.parent}
                      kind="recent"
                      isActive={activeKey() === repoPathKey(repo.path)}
                      onChoose={choose}
                      onRemove={removeRecent}
                    />
                  )}
                </For>
              </CommandGroup>
            </Show>

            <Show when={dirEntries().length > 0}>
              <CommandGroup heading={dirGroupHeading()}>
                <For each={dirEntries()}>
                  {(entry) => (
                    <PickerRow
                      path={entry.path}
                      name={entry.name}
                      parent={entry.parent}
                      kind="dir"
                      isActive={activeKey() === repoPathKey(entry.path)}
                      isFabrik={entry.is_fabrik}
                      isGit={entry.is_git}
                      onChoose={choose}
                      onDrillIn={completeDirectory}
                    />
                  )}
                </For>
              </CommandGroup>
            </Show>

            <Show when={dirSearch.loading()}>
              <div class="flex items-center gap-2 px-3 py-2 text-meta">
                <Spinner size="sm" />
                <span>Searching directories…</span>
              </div>
            </Show>
          </CommandList>
        </Show>

        <Show when={remote && perms.can(Capability.CapAddProjects)}>
          <div class="flex justify-end px-3 pt-2">
            <Button type="button" variant="ghost" size="sm" onClick={() => setCloning(!cloning())}>
              {cloning() ? 'Back to projects' : 'Clone from git URL…'}
            </Button>
          </div>
        </Show>

        <div class="flex items-center justify-between gap-2 border-t border-pop-line bg-panel/40 px-3 py-1.5 text-meta">
          <span>↑↓ navigate · ↵ open · Tab complete folder</span>
          <span class="hidden font-mono sm:inline">
            <Kbd combo="Mod+O" variant="inline" /> browse
          </span>
        </div>
      </div>
    </CommandDialog>
  );
}
