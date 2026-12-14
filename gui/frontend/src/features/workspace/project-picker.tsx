/* oxlint-disable eslint/max-lines -- Project picker owns browse, recents, clone, and OpenCode panes in one cohesive dialog module. */
import { createEffect, createMemo, createSignal, For, type JSX, on, Show, untrack } from 'solid-js';
import { toast } from 'solid-sonner';
import { Capability } from '../../../bindings/github.com/ur-wesley/fabrik/gui/internal/remoteserver/models';
import { Button } from '../../components/ui/button';
import { Dialog, DialogContent, DialogTitle } from '../../components/ui/dialog';
import { EmptyState } from '../../components/ui/empty-state';
import { Kbd } from '../../components/ui/kbd';
import { SkeletonList } from '../../components/ui/skeleton';
import { useAppContext } from '../../context/app-context';
import { api } from '../../lib/api';
import { isLocalEnv } from '../../lib/api/env-runtime';
import {
  browseServerDirectories,
  getServerInfo,
  suggestServerDirectories,
  type ServerDirBrowseResult,
  type ServerDirSuggestions,
  type ServerInfo,
} from '../../lib/api/server-info';
import { createDebouncedSearchPreset } from '../../lib/decision-machine';
import { scoreFuzzy, suggestFuzzy } from '../../lib/fuzzy';
import {
  appendPathSeparator,
  normalizeRepoPath,
  parentOf,
  repoPathKey,
  shortName,
  toRecentRepo,
} from '../../lib/repo';
import { formatCurrentDisplayPath } from '../../stores/path-display-prefs';
import type {
  DirectoryBrowseResult,
  DirectoryEntry,
  DirectorySuggestions,
  OpenCodeProject,
  QuickPlace,
  RecentRepo,
} from '../../types/workspace';
import { useRemotePermissions } from '../environments/use-remote-permissions';
import { CloneRepoForm } from './clone-repo-form';
import { NewProjectForm } from './new-project-form';
import { consumeProjectPickerIntent } from './project-picker-intent';
import type { PickerMode } from './project-picker-mode';
import { ProjectPickerOpenCodePane } from './project-picker-opencode';
import { ProjectPickerRecentPane } from './project-picker-recent';
import { ProjectPickerRow } from './project-picker-row';
import { ProjectPickerSidebar } from './project-picker-sidebar';
import { ProjectPickerToolbar } from './project-picker-toolbar';
import { useOpenCodeProjects } from './use-opencode-projects';

function isTextField(target: EventTarget | null): target is HTMLInputElement | HTMLTextAreaElement {
  return target instanceof HTMLInputElement || target instanceof HTMLTextAreaElement;
}

type CaretEdge = 'start' | 'end';

// Browse Back/Forth keys belong to the picker while the path bar is a plain path rather than an
// active edit. Once the user typed a query, the arrow keys stay in the field unless the caret
// already sits at that edge, which is what makes "type, press Left, press Right" sane.
function caretAllowsEdge(target: EventTarget | null, edge: CaretEdge): boolean {
  if (!isTextField(target)) {
    return true;
  }
  const { selectionEnd, selectionStart, value } = target;
  if (selectionStart === null || selectionEnd === null) {
    return true;
  }
  if (edge === 'start') {
    return selectionStart === 0 && selectionEnd === 0;
  }
  return selectionStart === value.length && selectionEnd === value.length;
}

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
const ABSOLUTE_PATH = /^(?:\/|\\\\|[A-Za-z]:[\\/])/u;

// A leading ~ is the caller's home folder. The server cannot expand it, so the query is forwarded
// as typed and its "enter an absolute path" hint reaches the user instead of a made-up path.
const TILDE_DRAFT = /^~(?:\/|\\|$)/u;

// remoteSuggestInput sends an absolute query as typed. A plain name is searched inside the first
// shared folder (root), so the server only ever sees paths it can check.
export function remoteSuggestInput(query: string, root: string): string {
  const trimmed = query.trim();
  if (trimmed === '' || TILDE_DRAFT.test(trimmed) || ABSOLUTE_PATH.test(trimmed) || root === '') {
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

// The path bar reads like a folder, so it keeps a trailing separator. `formatDisplayPath`
// drops it while normalizing, so it is added back for display only.
function withTrailingSeparator(path: string): string {
  if (path === '' || path.endsWith('/') || path.endsWith('\\')) {
    return path;
  }
  return `${path}${path.includes('\\') ? '\\' : '/'}`;
}

function filterEntries(
  items: readonly DirectoryEntry[],
  rawQuery: string,
): readonly DirectoryEntry[] {
  const needle = rawQuery.trim();
  if (needle === '') {
    return items;
  }
  const scored: Array<{ readonly score: number; readonly entry: DirectoryEntry }> = [];
  for (const entry of items) {
    const score = scoreFuzzy(needle, entry.name);
    if (score !== null) {
      scored.push({ score, entry });
    }
  }
  scored.sort((a, b) => b.score - a.score);
  return scored.map((row) => row.entry);
}

function filterRepos(items: readonly RecentRepo[], rawQuery: string): readonly RecentRepo[] {
  const needle = rawQuery.trim();
  if (needle === '') {
    return items;
  }
  const normalized = normalizeRepoPath(needle);
  const direct = suggestFuzzy(needle, items);
  if (normalized === '' || normalized === needle) {
    return direct;
  }
  const seen = new Set(direct.map((item) => repoPathKey(item.path)));
  const extra = suggestFuzzy(normalized, items).filter((item) => !seen.has(repoPathKey(item.path)));
  return [...direct, ...extra];
}

function filterOpenCode(
  items: readonly OpenCodeProject[],
  rawQuery: string,
): readonly OpenCodeProject[] {
  const needle = rawQuery.trim();
  if (needle === '') {
    return items;
  }
  const scored: Array<{ readonly score: number; readonly project: OpenCodeProject }> = [];
  for (const project of items) {
    const score = scoreFuzzy(needle, project.name);
    if (score !== null) {
      scored.push({ score, project });
    }
  }
  scored.sort((a, b) => b.score - a.score);
  return scored.map((row) => row.project);
}

export interface ProjectPickerProps {
  readonly initialMode?: PickerMode;
  readonly initialProjectName?: string;
  readonly initialMoveCurrentChat?: boolean;
  readonly activeChatSessionId?: string | null;
}

/**
 * The project picker: a two-pane dialog. The left column switches sources (recent projects,
 * quick places, new project, clone, OpenCode); the right pane browses folders, lists recent
 * projects, or hosts the new-project/clone forms. In browse mode a row click, Enter and
 * ArrowRight walk into the folder, the trailing Add button and Mod+Enter commit it, and
 * ArrowLeft/ArrowRight walk browse history. In the Recent and OpenCode panes a row click
 * opens that project.
 */
export function ProjectPicker(props: ProjectPickerProps = {}): JSX.Element {
  const perms = useRemotePermissions();
  const [state, actions] = useAppContext();
  const remote = !isLocalEnv();
  const opencode = useOpenCodeProjects();

  const [mode, setMode] = createSignal<PickerMode>('browse');
  const [createName, setCreateName] = createSignal('');
  const [createMoveCurrentChat, setCreateMoveCurrentChat] = createSignal(false);
  const [createActiveChatSessionId, setCreateActiveChatSessionId] = createSignal<string | null>(
    null,
  );
  const [browsing, setBrowsing] = createSignal(false);
  const [dirError, setDirError] = createSignal('');
  const [showHidden, setShowHidden] = createSignal(false);
  const [selectedIndex, setSelectedIndex] = createSignal(0);
  // Visited browse folders, oldest first, with the cursor into it. Back/forth walks this list so
  // ArrowLeft / ArrowRight feel like a real history instead of a single parent hop.
  const [history, setHistory] = createSignal<readonly string[]>([]);
  const [historyIndex, setHistoryIndex] = createSignal(-1);
  const [localBrowse, setLocalBrowse] = createSignal<DirectoryBrowseResult | null>(null);
  const [remoteBrowse, setRemoteBrowse] = createSignal<ServerDirBrowseResult | null>(null);
  const [serverInfo, setServerInfo] = createSignal<ServerInfo | null>(null);
  const [serverInfoLoading, setServerInfoLoading] = createSignal(false);
  const [serverInfoError, setServerInfoError] = createSignal('');

  const remoteRoot = (): string => serverInfo()?.roots[0] ?? '';

  const loadServerInfo = async (): Promise<void> => {
    setServerInfoLoading(true);
    try {
      const res = await getServerInfo();
      if (res.isOk()) {
        setServerInfoError('');
        setServerInfo(res.value);
      } else {
        setServerInfoError(res.error.message);
      }
    } finally {
      setServerInfoLoading(false);
    }
  };

  // Server info backs the shared roots, the clone form and the path-bar hint. It is fetched when
  // the dialog opens rather than on mount, so a picker that mounts already open looks it up once;
  // a later open retries only while no answer is cached and no lookup is in flight.
  const ensureServerInfo = (): void => {
    if (!remote || serverInfo() !== null || serverInfoLoading()) {
      return;
    }
    void loadServerInfo();
  };

  // A freshly loaded folder highlights the folder we just came from, so stepping back or up and
  // pressing Right again walks the same path forward.
  const highlightEntry = (paths: readonly string[], highlight: string | undefined): void => {
    if (highlight === undefined) {
      setSelectedIndex(0);
      return;
    }
    const key = repoPathKey(highlight);
    const index = paths.findIndex((path) => repoPathKey(path) === key);
    setSelectedIndex(index > 0 ? index : 0);
  };

  const loadBrowse = async (dir: string, highlight?: string): Promise<void> => {
    setBrowsing(true);
    setDirError('');
    try {
      if (remote) {
        const res = await browseServerDirectories(dir, showHidden());
        if (res.isOk()) {
          setRemoteBrowse(res.value);
          highlightEntry(
            res.value.entries.map((entry) => entry.path),
            highlight,
          );
        } else {
          setDirError(res.error.message);
        }
        return;
      }
      const res = await api.browseDirectories(dir, showHidden());
      if (res.isOk()) {
        setLocalBrowse(res.value);
        highlightEntry(
          res.value.entries.map((entry) => entry.path),
          highlight,
        );
      } else {
        setDirError(res.error.message);
      }
    } finally {
      setBrowsing(false);
    }
  };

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

  const currentBrowseDir = (): string =>
    remote ? (remoteBrowse()?.current_dir ?? '') : (localBrowse()?.current_dir ?? '');

  const parentDir = (): string =>
    remote ? (remoteBrowse()?.parent_dir ?? '') : (localBrowse()?.parent_dir ?? '');

  const entries = createMemo((): readonly DirectoryEntry[] => {
    if (remote) {
      const base = remoteBrowse()?.current_dir ?? '';
      return (remoteBrowse()?.entries ?? []).map((entry) => ({
        path: entry.path,
        name: entry.name,
        parent: base,
        is_fabrik: false,
        is_git: entry.is_git_repo,
      }));
    }
    return localBrowse()?.entries ?? [];
  });

  const quickPlaces = createMemo((): readonly QuickPlace[] => {
    if (remote) {
      return (serverInfo()?.roots ?? []).map((root, index) => ({
        id: `root-${index}`,
        label: shortName(root) || root,
        path: root,
        icon: 'server',
      }));
    }
    return localBrowse()?.quick_places ?? [];
  });

  const isPathDraft = (): boolean => {
    const raw = state.pickerQuery.trim();
    if (raw === '') {
      return false;
    }
    return raw.includes('/') || raw.includes('\\') || raw.startsWith('~');
  };

  // A remote never expands `~`: the path bar says so instead of guessing a folder.
  const isTildeDraft = (): boolean =>
    remote && mode() === 'browse' && TILDE_DRAFT.test(state.pickerQuery.trim());

  const usesSuggestions = (): boolean =>
    isPathDraft() &&
    repoPathKey(normalizeRepoPath(state.pickerQuery)) !== repoPathKey(currentBrowseDir());

  const visibleEntries = createMemo((): readonly DirectoryEntry[] => {
    if (usesSuggestions()) {
      return dirSearch.data().entries;
    }
    return filterEntries(entries(), isPathDraft() ? '' : state.pickerQuery);
  });

  const tabRepos = createMemo(() => state.openTabs.map(toRecentRepo));
  const poolRepos = createMemo(() => {
    const tabKeys = new Set(state.openTabs.map(repoPathKey));
    return state.recentRepos.filter((repo) => !tabKeys.has(repoPathKey(repo.path)));
  });
  const visibleTabs = createMemo(() => filterRepos(tabRepos(), state.pickerQuery));
  const visibleRecents = createMemo(() => filterRepos(poolRepos(), state.pickerQuery));
  const visibleProjects = createMemo(() => filterOpenCode(opencode.projects(), state.pickerQuery));

  const addedKeys = createMemo(() => {
    const keys = new Set<string>();
    for (const tab of state.openTabs) {
      keys.add(repoPathKey(tab));
    }
    for (const repo of state.recentRepos) {
      keys.add(repoPathKey(repo.path));
    }
    return keys;
  });

  const isAdded = (path: string): boolean => addedKeys().has(repoPathKey(path));
  const isActive = (path: string): boolean =>
    repoPathKey(state.currentRepo ?? '') === repoPathKey(path);

  const rowPaths = createMemo((): readonly string[] => {
    if (mode() === 'browse') {
      return visibleEntries().map((entry) => entry.path);
    }
    if (mode() === 'recent') {
      return [...visibleTabs(), ...visibleRecents()].map((repo) => repo.path);
    }
    if (mode() === 'opencode') {
      return visibleProjects().map((project) => project.path);
    }
    return [];
  });

  const selectedPath = (): string | undefined => rowPaths()[selectedIndex()];

  const choose = (path: string): void => {
    const normalized = normalizeRepoPath(path);
    if (normalized === '') {
      return;
    }
    actions.setCurrentRepo(normalized);
  };

  // Every visit is a history entry: pushing truncates the forward branch, so drilling somewhere
  // new after stepping back starts a fresh path instead of replaying the old one.
  const recordVisit = (dir: string): void => {
    const kept = history().slice(0, historyIndex() + 1);
    const lastDir = kept[kept.length - 1];
    if (lastDir !== undefined && repoPathKey(lastDir) === repoPathKey(dir)) {
      setHistory(kept);
      setHistoryIndex(kept.length - 1);
      return;
    }
    const next = [...kept, dir];
    setHistory(next);
    setHistoryIndex(next.length - 1);
  };

  // Navigating always clears the query, so the path bar shows the clean folder path and typing
  // immediately filters the new folder instead of continuing an old draft.
  const enterFolder = (dir: string, highlight?: string): void => {
    setMode('browse');
    actions.setPickerQuery('');
    void loadBrowse(dir, highlight);
  };

  const drillInto = (path: string): void => {
    recordVisit(path);
    enterFolder(path);
  };

  const goToFolderDraft = (): void => {
    const target = normalizeRepoPath(state.pickerQuery);
    if (target === '') {
      return;
    }
    drillInto(target);
  };

  const goUp = (): void => {
    const parent = parentDir();
    if (parent === '') {
      return;
    }
    recordVisit(parent);
    enterFolder(parent, currentBrowseDir());
  };

  const goBack = (): void => {
    const index = historyIndex();
    const target = index > 0 ? history()[index - 1] : undefined;
    if (target === undefined) {
      goUp();
      return;
    }
    setHistoryIndex(index - 1);
    enterFolder(target, currentBrowseDir());
  };

  const goForward = (): void => {
    const path = selectedPath();
    if (path !== undefined) {
      drillInto(path);
      return;
    }
    const index = historyIndex();
    const target = index >= 0 && index < history().length - 1 ? history()[index + 1] : undefined;
    if (target === undefined) {
      return;
    }
    setHistoryIndex(index + 1);
    enterFolder(target);
  };

  const toggleHidden = (): void => {
    setShowHidden((prev) => !prev);
    void loadBrowse(currentBrowseDir(), selectedPath());
  };

  const selectDirectory = async (): Promise<void> => {
    if (remote || browsing()) {
      return;
    }
    setBrowsing(true);
    try {
      const initial = currentBrowseDir() !== '' ? currentBrowseDir() : (state.currentRepo ?? '');
      const res = await api.selectDirectory(initial);
      if (res.isErr()) {
        toast.error(res.error.message);
        return;
      }
      if (res.value !== '') {
        choose(res.value);
      }
    } finally {
      setBrowsing(false);
    }
  };

  const revealInExplorer = (): void => {
    const dir = currentBrowseDir();
    if (dir === '') {
      return;
    }
    void api.revealInExplorer(dir).then((res) => {
      if (res.isErr()) {
        toast.error(res.error.message);
      }
    });
  };

  const currentFolderLabel = (): string => {
    const dir = currentBrowseDir();
    if (dir === '') {
      return '';
    }
    return shortName(dir) || dir;
  };

  const startDir = (): string => {
    if (remote) {
      return '';
    }
    return state.currentRepo === null ? '' : parentOf(state.currentRepo);
  };

  createEffect(
    on(
      () => state.pickerOpen,
      (open) => {
        if (!open) {
          return;
        }
        untrack(() => {
          const intent = consumeProjectPickerIntent();
          const nextMode: PickerMode = intent?.mode ?? props.initialMode ?? 'browse';
          setMode(nextMode);
          setCreateName(intent?.projectName ?? props.initialProjectName ?? '');
          setCreateMoveCurrentChat(
            intent?.moveCurrentChat ?? props.initialMoveCurrentChat ?? false,
          );
          setCreateActiveChatSessionId(
            intent?.activeChatSessionId ??
              props.activeChatSessionId ??
              state.canvas.sessionId ??
              null,
          );
          setSelectedIndex(0);
          setDirError('');
          setHistory([]);
          setHistoryIndex(-1);
          ensureServerInfo();
          recordVisit(startDir());
          void loadBrowse(startDir());
        });
      },
    ),
  );

  createEffect(() => {
    const active = state.pickerOpen && mode() === 'browse' && usesSuggestions();
    if (!active) {
      untrack(() => dirSearch.clear());
      return;
    }
    const input = state.pickerQuery;
    const fallbackRoot = remote ? remoteRoot() : (state.currentRepo ?? '');
    untrack(() => dirSearch.search({ fallbackRoot, input }));
  });

  createEffect(
    on(mode, (current) => {
      if (current === 'opencode' && state.pickerOpen) {
        untrack(() => opencode.load());
      }
    }),
  );

  createEffect(() => {
    const count = rowPaths().length;
    if (count === 0) {
      if (selectedIndex() !== 0) {
        setSelectedIndex(0);
      }
      return;
    }
    if (selectedIndex() > count - 1) {
      setSelectedIndex(count - 1);
    }
  });

  const inputValue = (): string => {
    if (mode() !== 'browse' || state.pickerQuery !== '') {
      return state.pickerQuery;
    }
    return withTrailingSeparator(formatCurrentDisplayPath(currentBrowseDir()));
  };

  const placeholder = (): string => {
    if (mode() === 'recent') {
      return 'Filter projects…';
    }
    if (mode() === 'opencode') {
      return 'Filter OpenCode projects…';
    }
    return 'Filter folders or type a path…';
  };

  const browseEmptyTitle = (): string => {
    const raw = state.pickerQuery.trim();
    return raw === '' ? 'No folders here' : `No folders match "${raw}"`;
  };

  // Browse Back/Forth only claim the arrow keys while the path bar is a path rather than an
  // active edit: not a text field, no query typed, or the caret already at that edge.
  const arrowFreeForBrowse = (event: KeyboardEvent, edge: CaretEdge): boolean =>
    state.pickerQuery === '' || caretAllowsEdge(event.target, edge);

  const handleKeyDown = (event: KeyboardEvent): void => {
    if (mode() === 'clone' || mode() === 'create') {
      return;
    }
    const mod = event.ctrlKey || event.metaKey;
    if (mod && !event.altKey && event.key.toLowerCase() === 'o') {
      if (remote) {
        return;
      }
      event.preventDefault();
      void selectDirectory();
      return;
    }
    // Mod+Enter commits a folder; in browse that is the folder being browsed, the same target as
    // the footer CTA, because Enter alone drills into the highlighted child folder.
    if (mod && event.key === 'Enter') {
      const target = mode() === 'browse' ? currentBrowseDir() : selectedPath();
      if (target === undefined || target === '') {
        return;
      }
      event.preventDefault();
      choose(target);
      return;
    }
    if (event.key === 'ArrowDown') {
      event.preventDefault();
      setSelectedIndex((prev) => Math.min(prev + 1, Math.max(rowPaths().length - 1, 0)));
      return;
    }
    if (event.key === 'ArrowUp') {
      event.preventDefault();
      setSelectedIndex((prev) => Math.max(prev - 1, 0));
      return;
    }
    if (event.key === 'Enter') {
      const path = selectedPath();
      if (mode() === 'browse') {
        if (path !== undefined) {
          event.preventDefault();
          drillInto(path);
          return;
        }
        if (isPathDraft()) {
          event.preventDefault();
          goToFolderDraft();
        }
        return;
      }
      if (path !== undefined) {
        event.preventDefault();
        choose(path);
      }
      return;
    }
    if (
      event.key === 'Tab' &&
      !event.shiftKey &&
      !event.ctrlKey &&
      !event.metaKey &&
      !event.altKey
    ) {
      const path = selectedPath();
      if (mode() !== 'browse' || path === undefined) {
        return;
      }
      event.preventDefault();
      drillInto(path);
      return;
    }
    if (mode() === 'browse' && event.key === 'ArrowLeft' && arrowFreeForBrowse(event, 'start')) {
      event.preventDefault();
      goBack();
      return;
    }
    if (mode() === 'browse' && event.key === 'ArrowRight' && arrowFreeForBrowse(event, 'end')) {
      event.preventDefault();
      goForward();
    }
  };

  return (
    <Dialog open={state.pickerOpen} onOpenChange={actions.setPicker}>
      <DialogContent size="lg" height="h-[min(36rem,84vh)]" class="p-0">
        <DialogTitle class="sr-only">Add project</DialogTitle>
        <div class="flex min-h-0 flex-1 overflow-hidden" onKeyDown={handleKeyDown}>
          <ProjectPickerSidebar
            mode={mode()}
            recentCount={state.openTabs.length + state.recentRepos.length}
            quickPlaces={quickPlaces()}
            currentDir={mode() === 'browse' ? currentBrowseDir() : ''}
            canClone={!remote || perms.can(Capability.CapAddProjects)}
            canCreate={!remote || perms.can(Capability.CapAddProjects)}
            showOpenCode={!remote}
            onSelectRecent={() => {
              actions.setPickerQuery('');
              setMode('recent');
              setSelectedIndex(0);
            }}
            onSelectPlace={(path) => drillInto(path)}
            onSelectClone={() => {
              actions.setPickerQuery('');
              setMode('clone');
            }}
            onSelectCreate={() => {
              actions.setPickerQuery('');
              setMode('create');
            }}
            onSelectOpenCode={() => {
              actions.setPickerQuery('');
              setMode('opencode');
              setSelectedIndex(0);
            }}
          />
          <div class="flex min-w-0 flex-1 flex-col overflow-hidden">
            <ProjectPickerToolbar
              mode={mode()}
              value={inputValue()}
              placeholder={placeholder()}
              onInput={(value) => {
                actions.setPickerQuery(value);
                setSelectedIndex(0);
              }}
              onParent={goUp}
              canGoUp={parentDir() !== ''}
              browsing={browsing()}
              onSelectDirectory={remote ? undefined : () => void selectDirectory()}
              showHidden={showHidden()}
              onToggleHidden={mode() === 'browse' ? toggleHidden : undefined}
              onClose={() => actions.setPicker(false)}
            />

            <Show when={remote && serverInfoError() !== ''}>
              <div
                role="alert"
                class="flex items-center justify-between gap-2 border-b border-line px-3 py-2 text-meta text-danger"
              >
                <span class="min-w-0 truncate">
                  Could not load the server's folders: {serverInfoError()}
                </span>
                <Button
                  type="button"
                  variant="ghost"
                  size="sm"
                  onClick={() => void loadServerInfo()}
                >
                  Retry
                </Button>
              </div>
            </Show>

            <Show when={dirError() !== ''}>
              <p
                role="alert"
                class="mx-3 mt-2 rounded-control border border-danger/30 bg-danger/10 px-2.5 py-1.5 text-meta text-danger"
              >
                {dirError()}
              </p>
            </Show>

            <Show when={isTildeDraft()}>
              <p
                class="mx-3 mt-2 rounded-control border border-line bg-panel/60 px-2.5 py-1.5 text-meta text-muted"
                data-testid="picker-tilde-hint"
              >
                <span
                  class="i-mdi-information-outline mr-1 align-[-2px] size-3.5"
                  aria-hidden="true"
                />
                {`This machine's folders are absolute paths — ~ is not expanded. Try ${remoteRoot() || 'the full path'}.`}
              </p>
            </Show>

            <div class="min-h-0 flex-1 overflow-y-auto p-2">
              <Show when={mode() === 'browse'}>
                <div class="flex flex-col gap-0.5">
                  <Show when={browsing() && visibleEntries().length === 0}>
                    <SkeletonList count={5} label="Loading folders" />
                  </Show>
                  <For each={visibleEntries()}>
                    {(entry, index) => (
                      <ProjectPickerRow
                        kind="entry"
                        path={entry.path}
                        name={entry.name}
                        isActive={isActive(entry.path)}
                        added={isAdded(entry.path)}
                        selected={selectedIndex() === index()}
                        isFabrik={entry.is_fabrik}
                        isGit={entry.is_git}
                        onChoose={drillInto}
                        onDrillIn={drillInto}
                        onAdd={choose}
                      />
                    )}
                  </For>
                  <Show when={!browsing() && visibleEntries().length === 0}>
                    <EmptyState
                      variant="compact"
                      icon="i-mdi-folder-outline"
                      title={browseEmptyTitle()}
                    />
                  </Show>
                </div>
              </Show>
              <Show when={mode() === 'recent'}>
                <ProjectPickerRecentPane
                  tabs={visibleTabs()}
                  recents={visibleRecents()}
                  isActive={isActive}
                  selectedIndex={selectedIndex()}
                  onChoose={choose}
                  onRemove={(path) => actions.removeRecentRepo(path)}
                />
              </Show>
              <Show when={mode() === 'clone'}>
                <CloneRepoForm
                  remote={remote}
                  roots={serverInfo()?.roots ?? []}
                  defaultParentDir={currentBrowseDir()}
                  onCloned={(path) => choose(path)}
                  onCancel={() => setMode('browse')}
                />
              </Show>
              <Show when={mode() === 'create'}>
                <NewProjectForm
                  remote={remote}
                  roots={serverInfo()?.roots ?? []}
                  defaultParentDir={remote ? currentBrowseDir() : undefined}
                  initialName={createName()}
                  activeChatSessionId={createActiveChatSessionId()}
                  initialMoveCurrentChat={createMoveCurrentChat()}
                  onCreated={() => actions.setPicker(false)}
                  onCancel={() => setMode('browse')}
                />
              </Show>
              <Show when={mode() === 'opencode'}>
                <ProjectPickerOpenCodePane
                  projects={visibleProjects()}
                  loading={opencode.loading()}
                  error={opencode.error()}
                  isActive={isActive}
                  isAdded={isAdded}
                  selectedIndex={selectedIndex()}
                  onChoose={choose}
                />
              </Show>
            </div>

            <Show when={mode() !== 'create'}>
              <div class="flex items-center justify-between gap-2 border-t border-line bg-sunken/50 px-3 py-2">
                <div class="flex items-center gap-2 text-meta">
                  <Show when={mode() === 'browse'}>
                    <span class="flex items-center gap-1">
                      <Kbd combo="ArrowUp" />
                      <Kbd combo="ArrowDown" />
                      <span>Select</span>
                    </span>
                    <span aria-hidden="true">·</span>
                    <span class="flex items-center gap-1">
                      <Kbd combo="ArrowLeft" />
                      <Kbd combo="ArrowRight" />
                      <span>Back/Open</span>
                    </span>
                    <span aria-hidden="true">·</span>
                    <span class="flex items-center gap-1">
                      <Kbd combo="Enter" />
                      <span>Into folder</span>
                    </span>
                    <span aria-hidden="true">·</span>
                    <span class="flex items-center gap-1">
                      <Kbd combo="Mod+Enter" />
                      <span>Add</span>
                    </span>
                  </Show>
                  <Show when={mode() === 'recent' || mode() === 'opencode'}>
                    <span class="flex items-center gap-1">
                      <Kbd combo="ArrowUp" />
                      <Kbd combo="ArrowDown" />
                      <span>Navigate</span>
                    </span>
                    <span aria-hidden="true">·</span>
                    <span class="flex items-center gap-1">
                      <Kbd combo="Enter" />
                      <span>Open</span>
                    </span>
                  </Show>
                </div>
                <div class="flex items-center gap-2">
                  <Show when={!remote && (mode() === 'browse' || mode() === 'recent')}>
                    <Button
                      variant="ghost"
                      size="sm"
                      disabled={currentBrowseDir() === ''}
                      onClick={revealInExplorer}
                    >
                      Open in File Explorer
                    </Button>
                  </Show>
                  <Show
                    when={
                      (mode() === 'browse' || mode() === 'recent') && currentFolderLabel() !== ''
                    }
                  >
                    <Button
                      variant="primary"
                      size="sm"
                      disabled={currentBrowseDir() === ''}
                      onClick={() => choose(currentBrowseDir())}
                    >
                      {`Add "${currentFolderLabel()}"`}
                    </Button>
                  </Show>
                </div>
              </div>
            </Show>
          </div>
        </div>
      </DialogContent>
    </Dialog>
  );
}
