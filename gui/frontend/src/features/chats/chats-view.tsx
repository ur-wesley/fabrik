import {
  createEffect,
  createMemo,
  createSignal,
  onCleanup,
  splitProps,
  untrack,
  type JSX,
} from 'solid-js';
import { toast } from 'solid-sonner';
import type { AgentStreamEvent } from '../../components/agent-stream/agent-stream-console';
import { ResizableSplitPane } from '../../components/layout';
import { useAppContext } from '../../context/app-context';
import {
  CHAT_SIDEBARS_NARROW_QUERY,
  STORAGE_CHAT_SIDEBARS_KEY,
  splitPaneKey,
} from '../../core/constants';
import { api } from '../../lib/api';
import { createAppHotkey } from '../../lib/hotkeys';
import { onPaletteCommand } from '../../lib/palette-events';
import { consumeMoveChatRequest, peekMoveChatRequest } from '../../lib/move-chat-intent';
import { cn } from '../../lib/utils';
import type { CanvasACPSession, CanvasChatMCPStatus, SessionDiffStat } from '../../types/canvas';
import { ChatCenterPane } from './chat-center-pane';
import { ChatMiniContext } from './chat-mini-context';
import { ChatT3SetupBanner } from './chat-t3-setup-banner';
import type { ContextTab } from './context-sidebar/chat-context-tabs';
import { chatSessionTitle, sessionParentId, type ChatThreadItem } from './chats-types';
import { MoveChatDialog } from './move-chat-dialog';
import type { DelegatedTask } from '../../types/canvas';
import {
  applyToolsConfigOverride,
  type ChatLiveUsageSnapshot,
} from './context-sidebar/chat-context-helpers';
import type { ChatCenterModel } from './use-chat-center-state';
import {
  CHAT_CONTEXT_PANE_ID,
  CHAT_THREAD_LIST_PANE_ID,
  normalizeChatSidebars,
  resolveInitialChatSidebars,
  type ChatSidebarsState,
} from './chat-sidebars';
import { ChatThreadList } from './chat-thread-list';
import { readPersistedEnvelope, writePersistedEnvelope } from './persisted-envelope';
import { useChatsThreads } from './use-chats-threads';

export interface ChatsViewProps {
  readonly projectId?: string;
  readonly boardId?: string;
  readonly repoPath?: string;
  readonly initialSessionId?: string | null;
  readonly class?: string;
}

/** Both the current envelope and the legacy flat payload land in `normalizeChatSidebars`. */
function loadChatSidebars(): ChatSidebarsState | null {
  const stored = readPersistedEnvelope(STORAGE_CHAT_SIDEBARS_KEY);
  return normalizeChatSidebars(stored.found ? stored.context : stored.raw);
}

function saveChatSidebars(state: ChatSidebarsState): void {
  writePersistedEnvelope(STORAGE_CHAT_SIDEBARS_KEY, {
    leftCollapsed: state.leftCollapsed,
    rightCollapsed: state.rightCollapsed,
  });
}

/**
 * Full-screen Chats workbench: thread list, ACP chat center pane, and mini-context sidebar.
 */
export function ChatsView(props: ChatsViewProps): JSX.Element {
  const [state, appActions] = useAppContext();
  const [local] = splitProps(props, [
    'projectId',
    'boardId',
    'repoPath',
    'initialSessionId',
    'class',
  ]);

  const storedSidebars = loadChatSidebars();
  const initialSidebars = resolveInitialChatSidebars(
    storedSidebars,
    typeof window !== 'undefined' && typeof window.matchMedia === 'function'
      ? window.matchMedia(CHAT_SIDEBARS_NARROW_QUERY).matches
      : false,
  );
  const [leftCollapsed, setLeftCollapsed] = createSignal(initialSidebars.leftCollapsed);
  const [rightCollapsed, setRightCollapsed] = createSignal(initialSidebars.rightCollapsed);
  const [activeEvents, setActiveEvents] = createSignal<readonly AgentStreamEvent[]>([]);
  const [activeEventsSessionId, setActiveEventsSessionId] = createSignal<string | null>(null);
  const [activeStreaming, setActiveStreaming] = createSignal(false);
  const [activeLiveUsage, setActiveLiveUsage] = createSignal<ChatLiveUsageSnapshot | null>(null);
  const [activeLiveUsageSessionId, setActiveLiveUsageSessionId] = createSignal<string | null>(null);
  // Chat right-workbench wiring (Wave 5B-2): cockpit strip / header shortcuts
  // expand the right sidebar and activate the requested tab or delegate peer.
  const [requestedTab, setRequestedTab] = createSignal<ContextTab | null>(null);
  const [requestedTabNonce, setRequestedTabNonce] = createSignal(0);
  const [inspectedDelegates, setInspectedDelegates] = createSignal<readonly DelegatedTask[]>([]);
  const [activePeerTabId, setActivePeerTabId] = createSignal<string | null>(null);
  const [activeModels, setActiveModels] = createSignal<readonly ChatCenterModel[]>([]);
  const [draftToolsConfigJSON, setDraftToolsConfigJSON] = createSignal('{}');
  const [sessionMcpServers, setSessionMcpServers] = createSignal<readonly CanvasChatMCPStatus[]>(
    [],
  );
  const [activeOutlineAnchorId, setActiveOutlineAnchorId] = createSignal<string | null>(null);
  const [moveDialogOpen, setMoveDialogOpen] = createSignal(false);
  const [moveTarget, setMoveTarget] = createSignal<{
    readonly item: ChatThreadItem;
    readonly currentRepoPath: string;
  } | null>(null);
  let jumpToChatAnchor: ((anchorId: string) => void) | null = null;
  let insertMentionIntoComposer: ((path: string) => void) | null = null;

  const disabledMcpServers = createMemo((): ReadonlySet<string> => {
    const out = new Set<string>();
    for (const server of sessionMcpServers()) {
      if (!server.enabled) {
        out.add(server.name.trim().toLowerCase());
      }
    }
    return out;
  });

  createEffect(() => {
    saveChatSidebars({
      leftCollapsed: leftCollapsed(),
      rightCollapsed: rightCollapsed(),
    });
  });

  const handleToggleLeftCollapsed = (): void => {
    setLeftCollapsed((prev) => !prev);
  };
  const handleToggleRightCollapsed = (): void => {
    setRightCollapsed((prev) => !prev);
  };

  const openWorkbenchTab = (tab: ContextTab): void => {
    if (rightCollapsed()) {
      setRightCollapsed(false);
    }
    setRequestedTab(tab);
    setRequestedTabNonce((n) => n + 1);
  };

  const handleInspectDelegate = (task: DelegatedTask): void => {
    setInspectedDelegates((prev) =>
      prev.some((entry) => entry.id === task.id) ? prev : [...prev, task],
    );
    setActivePeerTabId(task.id);
    if (rightCollapsed()) {
      setRightCollapsed(false);
    }
  };

  const handleClosePeerTab = (taskId: string): void => {
    setInspectedDelegates((prev) => prev.filter((entry) => entry.id !== taskId));
    if (activePeerTabId() === taskId) {
      setActivePeerTabId(null);
    }
  };

  const vm = useChatsThreads({
    projectId: () => local.projectId,
    boardId: () => local.boardId,
    repoPath: () => local.repoPath,
    initialSessionId: () => local.initialSessionId,
    screen: () => state.screen,
    canvasSessionId: () => state.canvas.sessionId,
    onSessionSelected: (boardId, sessionId) => {
      const currentSessionId = untrack(() => state.canvas.sessionId);
      const currentBoardId = untrack(() => state.canvas.boardId);
      if (currentSessionId !== sessionId || (sessionId !== null && currentBoardId !== boardId)) {
        appActions.navigateCanvas(
          sessionId === null ? { sessionId: null } : { boardId: boardId ?? undefined, sessionId },
        );
      }
    },
    onToggleLeftCollapsed: handleToggleLeftCollapsed,
    onToggleRightCollapsed: handleToggleRightCollapsed,
  });

  const openMoveDialogForItem = (item: ChatThreadItem | null): void => {
    if (item === null) {
      return;
    }
    setMoveTarget({
      item,
      currentRepoPath: item.isHome ? '' : vm.resolvedRepoPath() || local.repoPath || '',
    });
    setMoveDialogOpen(true);
  };

  const openMoveDialogForSession = (sessionId: string): void => {
    const item =
      vm.threads().find((entry) => entry.session.id === sessionId) ?? vm.selectedThread();
    openMoveDialogForItem(item);
  };

  const moveSession = () => moveTarget()?.item.session ?? null;
  const moveSessionTitle = (): string | null => {
    const target = moveTarget();
    return target === null ? null : chatSessionTitle(target.item);
  };
  const moveCurrentRepoPath = (): string => moveTarget()?.currentRepoPath ?? '';

  const openMoveDialogForSelectedThread = (): boolean => {
    const selected = vm.selectedThread();
    if (selected === null) {
      return false;
    }
    openMoveDialogForItem(selected);
    return true;
  };

  createEffect(() => {
    const off = onPaletteCommand((command) => {
      if (command.type !== 'chats-move-to-project' || state.screen !== 'chats') {
        return;
      }
      const selected = untrack(() => vm.selectedThread());
      if (selected === null) {
        toast.message('Select a chat thread to move.');
        return;
      }
      openMoveDialogForItem(selected);
    });
    onCleanup(off);
  });

  // The palette may request a move before this view mounts or while it is hidden.
  createEffect(() => {
    if (state.screen !== 'chats' || !peekMoveChatRequest()) {
      return;
    }
    // Wait for a thread to be selected: the list and its selection arrive in separate updates.
    if (!openMoveDialogForSelectedThread()) {
      return;
    }
    consumeMoveChatRequest();
  });

  const selectedParentId = createMemo<string>(() =>
    sessionParentId(vm.selectedThread()?.session ?? {}),
  );
  const parentThread = createMemo(() => {
    const pid = selectedParentId();
    if (pid === '') {
      return null;
    }
    return vm.threads().find((entry) => entry.session.id === pid) ?? null;
  });
  const scopedThoughtsSummary = createMemo(() => {
    const thread = vm.selectedThread();
    if (thread?.thoughtId !== null && thread?.thoughtId !== undefined && thread.thoughtId !== '') {
      return [
        {
          id: thread.thoughtId ?? '',
          kind: thread.thoughtKind ?? 'thread',
          title: thread.thoughtTitle ?? '',
        },
      ];
    }
    return [];
  });
  const selectedDiffStat = createMemo<SessionDiffStat | null>(() => {
    const sid = vm.selectedSessionId();
    if (sid === null || sid === '') {
      return null;
    }
    return vm.diffStatsBySessionId()[sid] ?? null;
  });

  const handleSessionUpdated = (session: CanvasACPSession): void => {
    if (session.id === vm.selectedSessionId()) {
      setActiveLiveUsage(null);
    }
    vm.handleSessionUpdated(session);
  };

  const isChatSidebarShortcutEnabled = (event: KeyboardEvent | null): boolean => {
    if (state.screen !== 'chats' || document.querySelector('[role="dialog"]') !== null) {
      return false;
    }
    const target = event?.target;
    if (target instanceof HTMLElement && target.closest('[data-testid="terminal-dock"]') !== null) {
      return false;
    }
    return true;
  };

  createAppHotkey('workspace.toggleChatThreads', handleToggleLeftCollapsed, {
    isEnabled: isChatSidebarShortcutEnabled,
  });

  createAppHotkey('workspace.toggleChatContext', handleToggleRightCollapsed, {
    isEnabled: isChatSidebarShortcutEnabled,
  });

  const collapsedIndices = createMemo<readonly number[]>(() => {
    const indices: number[] = [];
    if (leftCollapsed()) {
      indices.push(0);
    }
    if (rightCollapsed()) {
      indices.push(2);
    }
    return indices;
  });

  createEffect(() => {
    vm.selectedSessionId();
    setSessionMcpServers([]);
  });

  const handleEnableMCPServer = (serverName: string): void => {
    const target = serverName.trim().toLowerCase();
    const matched = sessionMcpServers().find((s) => s.name.trim().toLowerCase() === target);
    const key = matched?.name ?? serverName.trim();
    const sid = vm.selectedSessionId();
    const currentRaw =
      sid !== null && sid !== ''
        ? (vm.selectedThread()?.session.tools_config_json ?? '{}')
        : draftToolsConfigJSON();
    const nextJSON = applyToolsConfigOverride({
      raw: currentRaw,
      kind: 'mcp',
      key,
      nextEnabled: true,
      defaultEnabled: matched?.default_enabled ?? true,
    });
    if (sid === null || sid === '') {
      setDraftToolsConfigJSON(nextJSON);
      toast.success(`Enabled @mcp:${key} for next chat`);
      return;
    }
    const activeRepo = vm.isHomeSelected() ? '' : vm.resolvedRepoPath() || (local.repoPath ?? '');
    void api.canvasChatSetSessionTools(sid, activeRepo, nextJSON).then((res) => {
      if (res.isErr()) {
        toast.error(res.error.message || `Failed to enable @mcp:${key}`);
        return;
      }
      vm.handleSessionUpdated(res.value);
      toast.success(`Enabled @mcp:${key} for this session`);
    });
  };

  return (
    <div class={cn('flex h-full min-h-0 w-full flex-col overflow-hidden bg-base', local.class)}>
      <ChatT3SetupBanner
        repoPath={vm.isHomeSelected() ? null : vm.resolvedRepoPath() || (local.repoPath ?? null)}
        onOpenSettings={() => appActions.openSettings('provider')}
      />
      <ResizableSplitPane
        storageKey={splitPaneKey('chats')}
        defaultSizes={[20, 56, 24]}
        minSize={220}
        minSizes={[200, 320, 240]}
        collapsedIndices={collapsedIndices()}
        class="min-h-0 flex-1 px-1.5 pb-1.5 pt-1"
      >
        <div
          class="flex h-full min-h-0 w-full flex-col overflow-hidden rounded-card"
          id={CHAT_THREAD_LIST_PANE_ID}
        >
          <ChatThreadList
            threads={vm.visibleThreads()}
            pinnedIds={vm.pinnedIds()}
            onTogglePin={vm.handleTogglePin}
            nowMs={vm.nowTick()}
            selectedSessionId={vm.selectedSessionId()}
            loading={vm.loading()}
            loadError={vm.loadError()}
            collapsed={leftCollapsed()}
            onToggleCollapse={handleToggleLeftCollapsed}
            archivedCount={vm.archivedCount()}
            activeCount={vm.activeCount()}
            buildsCount={vm.buildsCount()}
            diffStatsBySessionId={vm.diffStatsBySessionId()}
            viewFilter={vm.viewFilter()}
            onViewFilterChange={vm.handleViewFilterChange}
            searchQuery={vm.searchQuery()}
            onSearchChange={vm.setSearchQuery}
            onArchive={vm.handleArchive}
            onDelete={vm.handleDelete}
            onRename={vm.handleRename}
            onMoveToProject={openMoveDialogForSession}
            onStop={vm.handleStop}
            onClearArchived={vm.handleClearArchived}
            onSelect={vm.handleSelect}
            onNewThread={vm.handleNewThread}
            onNewHomeThread={() => void vm.handleNewHomeThread()}
            onRefresh={() => void vm.fetchThreads()}
            onOpenInGraph={(boardId, thoughtId) => {
              appActions.navigateCanvas({ sub: 'viewport', boardId, thoughtId });
              appActions.setScreen('graph');
            }}
          />
        </div>
        <div class="flex h-full min-h-0 w-full flex-col overflow-hidden rounded-card border border-line-subtle surface-workspace">
          <ChatCenterPane
            homeMode={vm.isHomeSelected()}
            boardId={vm.centerBoardId()}
            repoPath={
              vm.isHomeSelected() ? null : vm.resolvedRepoPath() || (local.repoPath ?? null)
            }
            thoughtId={vm.selectedThread()?.thoughtId ?? null}
            sessionId={vm.selectedSessionId()}
            session={vm.selectedThread()?.session ?? null}
            sessionTitle={vm.selectedThread()?.session.title ?? null}
            archived={vm.selectedArchived()}
            scopedThoughtsSummary={scopedThoughtsSummary()}
            parentSessionId={selectedParentId() || null}
            parentSessionTitle={(() => {
              const parent = parentThread();
              return parent !== null ? chatSessionTitle(parent) : 'Plan';
            })()}
            onSelectParent={() => {
              const parent = parentThread();
              if (parent !== null) {
                vm.handleSelect(parent.boardId, parent.session.id);
              }
            }}
            diffStat={selectedDiffStat()}
            onOpenDiff={() => openWorkbenchTab('diff')}
            onOpenThought={(thoughtId) => {
              void appActions.openEntity({ kind: 'thought', id: thoughtId });
            }}
            onArchive={vm.handleArchive}
            onDelete={vm.handleDelete}
            onRename={vm.handleRename}
            onMoveToProject={openMoveDialogForSession}
            onAutoTitle={vm.handleAutoTitle}
            draftToolsConfigJSON={draftToolsConfigJSON()}
            sessionToolsConfigJSON={vm.selectedThread()?.session.tools_config_json}
            disabledMcpServers={disabledMcpServers()}
            mcpServers={sessionMcpServers()}
            onEnableMCPServer={handleEnableMCPServer}
            onClearDraftTools={() => setDraftToolsConfigJSON('{}')}
            onSessionCreated={vm.handleSessionCreated}
            onSessionUpdated={handleSessionUpdated}
            onStreamingChange={vm.markWorking}
            onEventsSnapshot={(sid, evs, isStreaming) => {
              setActiveEventsSessionId(sid);
              setActiveEvents(evs);
              setActiveStreaming(isStreaming);
            }}
            onLiveUsageSnapshot={(sid, usage) => {
              setActiveLiveUsageSessionId(sid);
              setActiveLiveUsage(usage);
            }}
            onModelsSnapshot={(models) => setActiveModels(models)}
            onJumpAnchorReady={(jump) => {
              jumpToChatAnchor = jump;
            }}
            onWorkbenchTab={openWorkbenchTab}
            onFocusMiniCanvas={() => openWorkbenchTab('canvas')}
            onInspectDiff={() => openWorkbenchTab('diff')}
            onInspectDelegate={handleInspectDelegate}
            onInsertMentionReady={(insert) => {
              insertMentionIntoComposer = insert;
            }}
            onActiveOutlineChange={(anchorId) => setActiveOutlineAnchorId(anchorId)}
          />
        </div>
        <div
          class="flex h-full min-h-0 w-full flex-col overflow-hidden rounded-card"
          id={CHAT_CONTEXT_PANE_ID}
        >
          <ChatMiniContext
            boardId={vm.centerBoardId()}
            repoPath={
              vm.isHomeSelected() ? null : vm.resolvedRepoPath() || (local.repoPath ?? null)
            }
            sessionId={vm.selectedSessionId()}
            thread={vm.selectedThread()}
            events={activeEventsSessionId() === vm.selectedSessionId() ? activeEvents() : undefined}
            streaming={activeEventsSessionId() === vm.selectedSessionId() && activeStreaming()}
            models={activeModels()}
            liveUsage={
              activeLiveUsageSessionId() === vm.selectedSessionId() ? activeLiveUsage() : null
            }
            draftToolsConfigJSON={draftToolsConfigJSON()}
            onDraftToolsConfigChange={setDraftToolsConfigJSON}
            onMcpServersChange={setSessionMcpServers}
            activeOutlineAnchorId={activeOutlineAnchorId()}
            onJumpToOutline={(anchorId) => jumpToChatAnchor?.(anchorId)}
            onInsertMention={(path) => insertMentionIntoComposer?.(path)}
            collapsed={rightCollapsed()}
            active={() => state.screen === 'chats'}
            onToggleCollapse={handleToggleRightCollapsed}
            onSessionUpdated={handleSessionUpdated}
            onSessionCompacted={() => {
              setActiveLiveUsage(null);
              void vm.fetchThreads();
            }}
            requestedTab={requestedTab()}
            requestedTabNonce={requestedTabNonce()}
            inspectedDelegates={inspectedDelegates()}
            activePeerTabId={activePeerTabId()}
            onSelectPeerTab={setActivePeerTabId}
            onClosePeerTab={handleClosePeerTab}
          />
        </div>
      </ResizableSplitPane>
      <MoveChatDialog
        open={moveDialogOpen()}
        onOpenChange={setMoveDialogOpen}
        session={moveSession()}
        sessionTitle={moveSessionTitle()}
        currentRepoPath={moveCurrentRepoPath()}
        onMoved={(moved) => {
          if (vm.selectedSessionId() === moved.session.id) {
            vm.handleSelect(moved.board_id, moved.session.id);
          }
          void vm.fetchThreads();
        }}
      />
    </div>
  );
}
