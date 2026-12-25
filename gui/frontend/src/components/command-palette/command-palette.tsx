import { EmptyState } from '../ui/empty-state';
import { isLocalEnv } from '../../lib/api/env-runtime';
import { Button } from '../ui/button';
import { Kbd } from '../ui/kbd';
import { createEffect, createMemo, createSignal, For, Show, splitProps, type JSX } from 'solid-js';
import { api } from '../../lib/api';
import { isChatAvailable } from '../../lib/embed';
import { createDebouncedSearchPreset } from '../../lib/decision-machine';
import { launchQuickReachTarget } from '../../lib/launcher';
import { cn } from '../../lib/utils';
import {
  FABRIK_FOCUS_QUICK_REACH,
  filterByScope,
  normalizeProjectKey,
  useQuickReachStore,
} from '../../stores/quick-reach-store';
import type { CanvasProjectFile } from '../../types/canvas';
import type { Observation } from '../../types/memory';
import { CommandDialog } from '../ui/command/command-dialog';
import { CommandEmpty } from '../ui/command/command-empty';
import { CommandInput } from '../ui/command/command-input';
import { CommandList } from '../ui/command/command-list';
import { buildPaletteActions } from './palette-actions';
import {
  filterPaletteActions,
  filterPaletteFiles,
  filterPaletteIssues,
  filterPaletteNodes,
  filterPaletteProjects,
  filterPaletteProviders,
  filterPaletteScreens,
  filterPaletteShells,
  filterPaletteThreads,
  PALETTE_SUBPAGE_LABELS,
} from './palette-filters';
import { PaletteRootGroups } from './palette-groups';
import { loadPaletteRecents, recordPaletteRecent } from './palette-ranking';
import { PaletteSubpages } from './palette-subpages';
import {
  PALETTE_MODE_CHIPS,
  parsePaletteInput,
  type CommandPaletteProps,
  type PaletteMode,
  type PaletteSubPage,
} from './palette-types';

export type {
  CommandPaletteBoard,
  CommandPaletteBranch,
  CommandPaletteIssue,
  CommandPaletteModel,
  CommandPaletteNode,
  CommandPaletteProps,
  CommandPaletteThread,
} from './palette-types';

export function CommandPalette(props: CommandPaletteProps): JSX.Element {
  const [local, others] = splitProps(props, [
    'open',
    'onOpenChange',
    'activeScreen',
    'boardId',
    'repoPath',
    'projects',
    'nodes',
    'issues',
    'threads',
    'models',
    'activeModel',
    'activeAgent',
    'activeThinking',
    'branches',
    'activeBranchId',
    'boards',
    'activeBoardId',
    'providers',
    'activeProvider',
    'queuePaused',
    'soundsEnabled',
    'class',
    'onSelectNode',
    'onSelectIssue',
    'onSelectThread',
    'onSelectProject',
    'onOpenProjectPicker',
    'onNewProject',
    'onMoveChatToProject',
    'onSelectFile',
    'onRevealFileInExplorer',
    'onOpenFileInEditor',
    'onSelectMemory',
    'onQuickCapture',
    'onNavigate',
    'onOpenOverviewSubroute',
    'onSpinDiscuss',
    'onToggleQueue',
    'onToggleSounds',
    'onToggleNotifications',
    'onMarkAllNotificationsRead',
    'onSwitchProvider',
    'onSelectModel',
    'onSelectAgent',
    'onSelectThinking',
    'onSelectBranch',
    'onSelectBoard',
    'onNewChatThread',
    'onNewHomeChat',
    'onToggleChatThreads',
    'onToggleChatContext',
    'onNewCanvasNode',
    'onOpenBoardChat',
    'onFitCanvasView',
    'onToggleCanvasMinimap',
    'onReviewDiff',
    'onToggleTerminal',
    'onNewTerminalTab',
    'onSplitTerminal',
    'onSplitTerminalDown',
    'onCloseTerminalPane',
    'onMaximizeTerminal',
    'onToggleRightSidebar',
    'onOpenRightTab',
    'rightWorkbenchTabs',
    'shells',
    'onOpenShell',
    'onOpenAbout',
    'onCheckUpdates',
    'onReload',
    'onCreateIssue',
    'onOpenTeam',
  ]);

  const [query, setQuery] = createSignal('');
  const [explicitMode, setExplicitMode] = createSignal<PaletteMode>('all');
  const [subPage, setSubPage] = createSignal<PaletteSubPage>('root');
  const [recents, setRecents] = createSignal<readonly string[]>(loadPaletteRecents());
  const quickReach = useQuickReachStore();
  const fileSearch = createDebouncedSearchPreset<
    { readonly boardId: string; readonly repoPath: string; readonly query: string },
    readonly CanvasProjectFile[]
  >({
    id: 'palette-files',
    debounceMs: 80,
    initialData: [],
    run: async ({ boardId, repoPath, query: searchText }) => {
      const res = await api.canvasListProjectFiles(boardId, repoPath, searchText, 24);
      return res.isOk() ? res.value : [];
    },
  });
  const memSearch = createDebouncedSearchPreset<
    { readonly repoPath: string; readonly query: string },
    readonly Observation[]
  >({
    id: 'palette-memory',
    debounceMs: 120,
    initialData: [],
    run: async ({ repoPath, query: searchText }) => {
      if (searchText === '') {
        const res = await api.listMemory(repoPath, { limit: 12, offset: 0 });
        return res.isOk() ? res.value.observations : [];
      }
      const res = await api.searchMemory(repoPath, searchText, { limit: 15, offset: 0 });
      return res.isOk() ? res.value : [];
    },
  });
  const projectFiles = (): readonly CanvasProjectFile[] => fileSearch.data();
  const memoryHits = (): readonly Observation[] => memSearch.data();

  const parsed = createMemo(() => parsePaletteInput(query(), explicitMode()));
  const mode = createMemo(() => parsed().mode);
  const search = createMemo(() => parsed().search);
  const capture = createMemo(() => parsed().captureBody);

  const close = (): void => {
    setQuery('');
    setExplicitMode('all');
    setSubPage('root');
    local.onOpenChange(false);
  };

  const commitPick = (recentKey: string): void => {
    setRecents(recordPaletteRecent(recentKey));
    close();
  };

  const openSubPage = (next: PaletteSubPage): void => {
    setSubPage(next);
    setQuery('');
  };

  createEffect(() => {
    if (!local.open) {
      setQuery('');
      setExplicitMode('all');
      setSubPage('root');
    } else {
      setRecents(loadPaletteRecents());
    }
  });

  createEffect(() => {
    if (!local.open || subPage() !== 'root' || mode() !== 'files') {
      fileSearch.clear();
      return;
    }
    const bid = (local.boardId ?? '').trim();
    const repo = (local.repoPath ?? '').trim();
    if (bid === '' && repo === '') {
      fileSearch.clear();
      return;
    }
    fileSearch.search({ boardId: bid, repoPath: repo, query: search() });
  });

  createEffect(() => {
    if (!local.open || subPage() !== 'root' || mode() !== 'memory') {
      memSearch.clear();
      return;
    }
    const repo = (local.repoPath ?? '').trim();
    if (repo === '') {
      memSearch.clear();
      return;
    }
    memSearch.search({ repoPath: repo, query: search() });
  });

  const allActions = createMemo(() =>
    buildPaletteActions({
      activeScreen: local.activeScreen,
      models: local.models,
      branches: local.branches,
      boards: local.boards,
      queuePaused: local.queuePaused,
      soundsEnabled: local.soundsEnabled,
      rightWorkbenchTabs: local.rightWorkbenchTabs,
      onNewChatThread: local.onNewChatThread,
      onNewHomeChat: local.onNewHomeChat,
      onToggleChatThreads: local.onToggleChatThreads,
      onToggleChatContext: local.onToggleChatContext,
      onSelectModel: local.onSelectModel,
      onSelectAgent: local.onSelectAgent,
      onSelectThinking: local.onSelectThinking,
      onSelectBranch: local.onSelectBranch,
      onSelectBoard: local.onSelectBoard,
      onOpenBoardChat: local.onOpenBoardChat,
      onNewCanvasNode: local.onNewCanvasNode,
      onFitCanvasView: local.onFitCanvasView,
      onToggleCanvasMinimap: local.onToggleCanvasMinimap,
      onToggleQueue: local.onToggleQueue,
      onToggleSounds: local.onToggleSounds,
      onToggleNotifications: local.onToggleNotifications,
      onMarkAllNotificationsRead: local.onMarkAllNotificationsRead,
      onReviewDiff: local.onReviewDiff,
      onToggleTerminal: local.onToggleTerminal,
      onNewTerminalTab: local.onNewTerminalTab,
      onSplitTerminal: local.onSplitTerminal,
      onSplitTerminalDown: local.onSplitTerminalDown,
      onCloseTerminalPane: local.onCloseTerminalPane,
      onMaximizeTerminal: local.onMaximizeTerminal,
      onToggleRightSidebar: local.onToggleRightSidebar,
      onOpenRightTab: local.onOpenRightTab,
      onOpenOverviewSubroute: local.onOpenOverviewSubroute,
      onOpenProjectPicker: local.onOpenProjectPicker,
      onNewProject: local.onNewProject,
      onMoveChatToProject: local.onMoveChatToProject,
      onRevealRepoInExplorer:
        (local.repoPath ?? '').trim() !== '' && local.onRevealFileInExplorer !== undefined
          ? () => local.onRevealFileInExplorer?.('.')
          : undefined,
      onOpenRepoInEditor:
        (local.repoPath ?? '').trim() !== '' && local.onOpenFileInEditor !== undefined
          ? () => local.onOpenFileInEditor?.('.')
          : undefined,
      onOpenAbout: local.onOpenAbout,
      onCheckUpdates: local.onCheckUpdates,
      onReload: local.onReload,
      onCreateIssue: local.onCreateIssue,
      onOpenTeam: local.onOpenTeam,
      // Quick Reach launches apps on this machine, so a remote environment lists none.
      quickReachItems: isLocalEnv()
        ? filterByScope(quickReach.state.items(), normalizeProjectKey(local.repoPath), 'all')
        : [],
      quickReachStacks: isLocalEnv()
        ? filterByScope(quickReach.state.stacks(), normalizeProjectKey(local.repoPath), 'all')
        : [],
      onFocusQuickReach: () => {
        window.dispatchEvent(new CustomEvent(FABRIK_FOCUS_QUICK_REACH));
      },
      onLaunchQuickReachItem: (item) => {
        void launchQuickReachTarget(item, {
          repoPath: local.repoPath ?? null,
          onUsed: (id) => quickReach.actions.markItemUsed(id),
        });
      },
      onLaunchQuickReachStack: (stack) => {
        void quickReach.actions.launchStack(stack.id, local.repoPath ?? null);
      },
      openSubPage,
      commitPick,
    }),
  );

  const filterOpts = () => ({
    capture: capture(),
    mode: mode(),
    search: search(),
    recents: recents(),
  });

  const contextActions = createMemo(() =>
    filterPaletteActions(allActions(), 'context', filterOpts()),
  );
  const generalActions = createMemo(() =>
    filterPaletteActions(allActions(), 'action', filterOpts()),
  );
  const filteredScreens = createMemo(() =>
    filterPaletteScreens(capture(), mode(), search(), recents()),
  );
  const filteredProjects = createMemo(() =>
    filterPaletteProjects(local.projects ?? [], local.repoPath, filterOpts()),
  );
  const filteredThreads = createMemo(() =>
    isChatAvailable() ? filterPaletteThreads(local.threads ?? [], filterOpts()) : [],
  );
  const filteredNodes = createMemo(() => filterPaletteNodes(local.nodes ?? [], filterOpts()));
  const filteredIssues = createMemo(() => filterPaletteIssues(local.issues ?? [], filterOpts()));
  const filteredFiles = createMemo(() => filterPaletteFiles(projectFiles(), filterOpts()));
  const filteredMemory = createMemo(() => {
    if (capture() !== null || mode() !== 'memory') {
      return [];
    }
    return memoryHits().slice(0, 15);
  });
  const filteredShells = createMemo(() => filterPaletteShells(local.shells ?? [], filterOpts()));
  const filteredProviders = createMemo(() =>
    filterPaletteProviders(local.providers ?? [], filterOpts()),
  );

  const subPageLabel = (): string | null => PALETTE_SUBPAGE_LABELS[subPage()];

  return (
    <CommandDialog
      open={local.open}
      onOpenChange={local.onOpenChange}
      label="Command palette"
      shouldFilter={false}
      class={cn(local.class)}
      {...others}
    >
      <div
        onKeyDown={(event) => {
          if (event.key === 'Backspace' && query() === '') {
            if (subPage() !== 'root') {
              event.preventDefault();
              setSubPage('root');
            } else if (explicitMode() !== 'all') {
              event.preventDefault();
              setExplicitMode('all');
            }
          }
        }}
      >
        <CommandInput
          value={query()}
          onValueChange={setQuery}
          placeholder={
            subPageLabel() !== null
              ? `${subPageLabel()}…`
              : 'Search or filter with > actions, ~ projects, @ chats, # issues, / files, ? memory…'
          }
          aria-label="Command palette search"
        />

        <div class="flex flex-wrap items-center gap-1 border-b border-pop-line bg-panel/40 px-2.5 py-1.5">
          <Show
            when={subPage() === 'root'}
            fallback={
              <Button
                variant="outline"
                size="sm"
                onClick={() => setSubPage('root')}
                class="gap-1 text-body font-medium text-fg hover:bg-panel"
              >
                <span class="i-mdi-arrow-left size-3.5" aria-hidden="true" />
                <span>{subPageLabel()}</span>
              </Button>
            }
          >
            <For each={PALETTE_MODE_CHIPS}>
              {(chip) => {
                const active = () => mode() === chip.id;
                return (
                  <Button
                    variant="ghost"
                    size="sm"
                    onClick={() => setExplicitMode(chip.id)}
                    class={cn(
                      'gap-1 text-body font-medium transition-colors',
                      active()
                        ? 'bg-accent/15 text-accent-fg'
                        : 'text-muted hover:bg-panel hover:text-fg',
                    )}
                  >
                    <Show when={chip.prefix !== ''}>
                      <span class="font-mono text-muted">{chip.prefix}</span>
                    </Show>
                    <span>{chip.label}</span>
                  </Button>
                );
              }}
            </For>
          </Show>
        </div>

        <CommandList>
          <CommandEmpty>
            <EmptyState
              variant="compact"
              title={'No matches — use `> drop: text` to save straight to Drop'}
            />
          </CommandEmpty>
          <Show
            when={subPage() === 'root'}
            fallback={
              <PaletteSubpages
                subPage={subPage()}
                search={search()}
                recents={recents()}
                models={local.models}
                activeModel={local.activeModel}
                activeAgent={local.activeAgent}
                activeThinking={local.activeThinking}
                branches={local.branches}
                activeBranchId={local.activeBranchId}
                boards={local.boards}
                activeBoardId={local.activeBoardId}
                onSelectModel={local.onSelectModel}
                onSelectAgent={local.onSelectAgent}
                onSelectThinking={local.onSelectThinking}
                onSelectBranch={local.onSelectBranch}
                onSelectBoard={local.onSelectBoard}
                onCommitPick={commitPick}
              />
            }
          >
            <PaletteRootGroups
              activeScreen={local.activeScreen}
              mode={mode()}
              search={search()}
              capture={capture()}
              contextActions={contextActions()}
              generalActions={generalActions()}
              threads={filteredThreads()}
              projects={filteredProjects()}
              activeRepo={local.repoPath}
              files={filteredFiles()}
              memory={filteredMemory()}
              nodes={filteredNodes()}
              issues={filteredIssues()}
              screens={filteredScreens()}
              shells={filteredShells()}
              providers={filteredProviders()}
              activeProvider={local.activeProvider}
              hasOpenShell={local.onOpenShell !== undefined}
              onQuickCapture={local.onQuickCapture}
              onSelectThread={local.onSelectThread}
              onSelectProject={local.onSelectProject}
              onSelectFile={local.onSelectFile}
              onRevealFileInExplorer={local.onRevealFileInExplorer}
              onOpenFileInEditor={local.onOpenFileInEditor}
              onSelectMemory={local.onSelectMemory}
              onSelectNode={local.onSelectNode}
              onSelectIssue={local.onSelectIssue}
              onNavigate={local.onNavigate}
              onSpinDiscuss={local.onSpinDiscuss}
              onOpenShell={local.onOpenShell}
              onSwitchProvider={local.onSwitchProvider}
              onCommitPick={commitPick}
            />
          </Show>
        </CommandList>

        <div class="flex items-center justify-between gap-2 border-t border-pop-line bg-panel/40 px-3 py-1.5 text-meta">
          <span class="flex items-center gap-1.5">
            <Kbd combo="ArrowUp" />
            <Kbd combo="ArrowDown" />
            <span>navigate</span>
            <span aria-hidden="true">·</span>
            <Kbd combo="Enter" />
            <span>select</span>
            <span aria-hidden="true">·</span>
            <Kbd combo="Backspace" />
            <span>back</span>
          </span>
          <span class="hidden font-mono sm:inline">&gt; ~ @ # / ? modes</span>
        </div>
      </div>
    </CommandDialog>
  );
}
