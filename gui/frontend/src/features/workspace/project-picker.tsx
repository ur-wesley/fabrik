import { type JSX, createEffect, createMemo, createSignal, For, Show } from 'solid-js';
import { toast } from 'solid-sonner';
import { useAppContext } from '../../context/app-context';
import { api } from '../../lib/api';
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
import { PickerRow } from './project-picker-row';
import { Kbd } from '../../components/ui/kbd';
import { Spinner } from '../../components/ui/spinner';
import { EmptyState } from '../../components/ui/empty-state';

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
  const [state, actions] = useAppContext();
  const [browsing, setBrowsing] = createSignal(false);
  const [selectedValue, setSelectedValue] = createSignal('');
  let inputEl: HTMLInputElement | undefined;

  const dirSearch = createDebouncedSearchPreset<DirSearchInput, DirectorySuggestions>({
    debounceMs: 60,
    id: 'project-picker-dirs',
    initialData: emptyDirSuggestions(),
    run: async ({ fallbackRoot, input }) => {
      const res = await api.suggestDirectories(input, fallbackRoot, 25);
      return res.isOk() ? res.value : emptyDirSuggestions();
    },
  });

  createEffect(() => {
    const query = state.pickerQuery.trim();
    if (!state.pickerOpen || query === '') {
      dirSearch.clear();
      return;
    }
    dirSearch.search({ fallbackRoot: state.currentRepo ?? '', input: state.pickerQuery });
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
    if (browsing()) {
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
          }
        />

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
