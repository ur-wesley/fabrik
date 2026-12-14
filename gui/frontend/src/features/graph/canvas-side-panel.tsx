import { Show, createEffect, createMemo, createSignal, splitProps, type JSX } from 'solid-js';
import { Sidebar } from '../../components/layout/sidebar';
import { DEFAULT_SPLIT_WIDTHS, SPLIT_MIN_WIDTH, splitPaneKey } from '../../core/constants';
import { createTabHotkeys, isDeepestTabScope, slotToIndex, stepIndex } from '../../lib/tab-hotkeys';
import { cn } from '../../lib/utils';
import type {
  CanvasACPSession,
  CanvasChatAgentId,
  CanvasEdge,
  CanvasThought,
} from '../../types/canvas';
import { useChatActivityStore } from '../../stores/chat-activity-store';
import type { AgentStreamEvent } from '../../components/agent-stream/agent-stream-console';
import { ChatCenterPane, type ScopedThoughtSummary } from '../chats/chat-center-pane';
import { ChatContextSidebar } from '../chats/context-sidebar/chat-context-sidebar';
import type { ChatThreadItem } from '../chats/chats-types';
import type { CanvasChatTab, CanvasSidePanelTabId } from './canvas-chat-tabs';
import { CanvasSidePanelTabs } from './canvas-side-panel-tabs';
import { CanvasSwarmPanel } from './canvas-swarm-panel';
import type { CanvasQueueJob } from '../../../bindings/github.com/ur-wesley/fabrik/gui/models';
import type { ThoughtThreadSummary } from './graph-build-links';
import type { BoardSwarmOverview, SwarmTarget } from './graph-swarm-links';
import { NodeInspectorBody } from './graph-inspector-drawer';

export interface CanvasSidePanelProps {
  readonly boardId: string;
  readonly repoPath: string;
  readonly selectedThought: CanvasThought | null;
  readonly thoughtsById: ReadonlyMap<string, CanvasThought>;
  readonly edges: readonly CanvasEdge[];
  readonly sessions: readonly CanvasACPSession[];
  readonly threadSummary?: ThoughtThreadSummary;
  readonly selectedJobs?: readonly CanvasQueueJob[];
  readonly chatTabs: readonly CanvasChatTab[];
  readonly activeTabId: CanvasSidePanelTabId;
  readonly splitOpen: boolean;
  readonly hasChildren?: boolean;
  readonly isFolded?: boolean;
  readonly foldedCount?: number;
  readonly boardSwarmOverview?: BoardSwarmOverview;
  readonly swarmTargets?: readonly SwarmTarget[];
  readonly swarmFocusId?: string | null;
  readonly class?: string;
  readonly onSelectTab: (tabId: CanvasSidePanelTabId) => void;
  readonly onCloseTab: (tabId: string) => void;
  readonly onReopenTab?: () => void;
  readonly onNewBoardChat: () => void;
  readonly onOpenChatForThought: (
    thoughtId: string,
    opts?: {
      readonly sessionId?: string | null;
      readonly agent?: CanvasChatAgentId;
      readonly seedPrompt?: string;
    },
  ) => void;
  readonly onSessionCreated: (tabId: string, boardId: string, session: CanvasACPSession) => void;
  readonly onAutoTitle: (sessionId: string, title: string) => void;
  readonly onPopOutChat: (sessionId: string) => void;
  readonly onSplitOpenChange: (open: boolean) => void;
  readonly onCloseNode: () => void;
  readonly onCloseAll: () => void;
  readonly onSelectThought: (id: string) => void;
  readonly onSpinDiscuss: (thoughtId: string) => void;
  readonly onConvertKind: (thoughtId: string, nextKind: string) => void | Promise<void>;
  readonly onMaterialize: (thoughtId: string) => void;
  readonly onEnqueue: (thoughtId: string) => void;
  readonly onVerify?: (thoughtId: string) => void;
  readonly onInspectDiff?: (job: CanvasQueueJob) => void;
  readonly onAddFollowUp?: (thoughtId: string) => void;
  readonly onDebugFailed?: (thoughtId: string) => void;
  readonly onToggleFold?: (thoughtId: string) => void;
  readonly onArchive?: (
    thoughtId: string,
    opts: {
      readonly includeSubtree: boolean;
      readonly closeIssues: boolean;
      readonly archiveChats: boolean;
      readonly ship?: boolean;
    },
  ) => void;
  readonly onOpenJob?: (jobId: string) => void;
  readonly onOpenThreadSession?: (sessionId: string) => void;
  readonly onOpenIssue?: (issueId: string) => void;
  readonly onOpenGantt?: (thoughtId: string) => void;
  readonly onFocusSwarmThought?: (thoughtId: string) => void;
  readonly onOpenSwarmThread?: (sessionId: string, thoughtId?: string) => void;
  readonly onRunWithSwarm?: (thoughtId: string, agentRef: string) => void;
  readonly onClearSwarmFocus?: () => void;
  readonly onDeleteThought: (thoughtId: string) => void;
  readonly onUpdateThought: (id: string, title: string, body: string) => void | Promise<void>;
  readonly onDeleteEdge: (edgeId: string) => void | Promise<void>;
  readonly onBoardMutated: () => void;
  readonly onAfterTaskSplit?: () => void | Promise<void>;
}

const SIDE_PANEL_MAX_WIDTH = 820;

/**
 * Docked resizable Canvas right-hand workbench. Combines the selected Node's
 * stage/split/actions with tabbed live ACP chats so ideation, ping-pong, and
 * task breakdown stay alongside the spatial graph.
 */
export function CanvasSidePanel(props: CanvasSidePanelProps): JSX.Element {
  const [local] = splitProps(props, [
    'boardId',
    'repoPath',
    'selectedThought',
    'thoughtsById',
    'edges',
    'sessions',
    'threadSummary',
    'selectedJobs',
    'chatTabs',
    'activeTabId',
    'splitOpen',
    'hasChildren',
    'isFolded',
    'foldedCount',
    'boardSwarmOverview',
    'swarmTargets',
    'swarmFocusId',
    'class',
    'onSelectTab',
    'onCloseTab',
    'onReopenTab',
    'onNewBoardChat',
    'onOpenChatForThought',
    'onSessionCreated',
    'onAutoTitle',
    'onPopOutChat',
    'onSplitOpenChange',
    'onCloseNode',
    'onCloseAll',
    'onSelectThought',
    'onSpinDiscuss',
    'onConvertKind',
    'onMaterialize',
    'onEnqueue',
    'onVerify',
    'onInspectDiff',
    'onAddFollowUp',
    'onDebugFailed',
    'onToggleFold',
    'onArchive',
    'onOpenJob',
    'onOpenThreadSession',
    'onOpenIssue',
    'onOpenGantt',
    'onFocusSwarmThought',
    'onOpenSwarmThread',
    'onRunWithSwarm',
    'onClearSwarmFocus',
    'onDeleteThought',
    'onUpdateThought',
    'onDeleteEdge',
    'onBoardMutated',
    'onAfterTaskSplit',
  ]);

  const EMPTY_OVERVIEW: BoardSwarmOverview = {
    activeWorkersCount: 0,
    queuedCount: 0,
    failedCount: 0,
    activeSquadsCount: 0,
    runs: [],
    delegates: [],
  };
  const swarmOverview = (): BoardSwarmOverview => local.boardSwarmOverview ?? EMPTY_OVERVIEW;
  const isVisible = (): boolean =>
    local.selectedThought !== null || local.chatTabs.length > 0 || local.activeTabId === 'swarm';
  let panelEl: HTMLDivElement | undefined;

  const visibleTabIds = createMemo<readonly CanvasSidePanelTabId[]>(() => {
    const ids: CanvasSidePanelTabId[] = [];
    if (local.selectedThought !== null) {
      ids.push('node');
    }
    for (const tab of local.chatTabs) {
      ids.push(tab.tabId);
    }
    return ids;
  });

  createTabHotkeys({
    mode: 'browser',
    isEnabled: (e) => isVisible() && isDeepestTabScope('canvas-side-panel', e?.target),
    onNewTab: () => {
      local.onNewBoardChat();
    },
    onCloseTab: () => {
      const current = local.activeTabId;
      if (current === 'node') {
        local.onCloseNode();
        return;
      }
      if (current === 'swarm') {
        if (local.selectedThought !== null) {
          local.onSelectTab('node');
        } else if (local.chatTabs.length > 0) {
          const first = local.chatTabs[0];
          if (first !== undefined) local.onSelectTab(first.tabId);
        } else {
          local.onSelectTab('node');
          local.onCloseNode();
        }
        return;
      }
      const closingLast = local.chatTabs.length <= 1 && local.selectedThought === null;
      local.onCloseTab(current);
      if (!closingLast) {
        panelEl?.focus();
      }
    },
    onReopenTab: () => {
      local.onReopenTab?.();
    },
    onStepTab: (delta) => {
      const ids = visibleTabIds();
      const idx = ids.indexOf(local.activeTabId);
      const nextIdx = stepIndex(idx, ids.length, delta);
      const target = nextIdx >= 0 ? ids[nextIdx] : undefined;
      if (target !== undefined) {
        local.onSelectTab(target);
      }
    },
    onSelectSlot: (slot) => {
      const ids = visibleTabIds();
      const idx = slotToIndex(slot, ids.length);
      const target = idx >= 0 ? ids[idx] : undefined;
      if (target !== undefined) {
        local.onSelectTab(target);
      }
    },
  });

  const activeChatTab = createMemo<CanvasChatTab | null>(() => {
    if (local.activeTabId === 'node' || local.activeTabId === 'swarm') {
      return null;
    }
    return local.chatTabs.find((tab) => tab.tabId === local.activeTabId) ?? null;
  });

  const activeScopedSummaries = createMemo<readonly ScopedThoughtSummary[]>(() => {
    const tab = activeChatTab();
    if (tab === null) {
      return [];
    }
    const out: ScopedThoughtSummary[] = [];
    for (const id of tab.scopeThoughtIds) {
      const th = local.thoughtsById.get(id);
      if (th !== undefined) {
        out.push({ id: th.id, kind: th.kind, title: th.title });
      }
    }
    return out;
  });

  const { activity } = useChatActivityStore();
  const [showChatContext, setShowChatContext] = createSignal(false);
  const [activeChatEvents, setActiveChatEvents] = createSignal<readonly AgentStreamEvent[]>([]);
  const [activeChatSessionId, setActiveChatSessionId] = createSignal<string | null>(null);
  const [activeChatStreaming, setActiveChatStreaming] = createSignal(false);
  const [activeOutlineAnchorId, setActiveOutlineAnchorId] = createSignal<string | null>(null);
  let jumpToCanvasChatAnchor: ((anchorId: string) => void) | null = null;

  createEffect(() => {
    if (activeChatTab() === null) {
      setShowChatContext(false);
    }
  });

  const activeChatThread = createMemo<ChatThreadItem | null>(() => {
    const tab = activeChatTab();
    if (tab === null) {
      return null;
    }
    const sid = tab.sessionId ?? '';
    const session = local.sessions.find((s) => s.id === sid);
    if (session === undefined) {
      return null;
    }
    const firstScope = tab.scopeThoughtIds[0] ?? null;
    const linked = firstScope !== null ? (local.thoughtsById.get(firstScope) ?? null) : null;
    return {
      session,
      boardId: tab.boardId,
      boardTitle: '',
      projectId: '',
      projectTitle: '',
      thoughtId: linked?.id ?? firstScope,
      thoughtTitle: linked?.title ?? tab.title,
      thoughtKind: linked?.kind ?? 'thread',
      isHome: false,
    };
  });

  return (
    <Sidebar
      side="right"
      mode="docked"
      open={isVisible()}
      resizable
      defaultSize={DEFAULT_SPLIT_WIDTHS['graph-inspector'] ?? 480}
      minSize={SPLIT_MIN_WIDTH}
      maxSize={SIDE_PANEL_MAX_WIDTH}
      storageKey={splitPaneKey('graph-inspector')}
      ariaLabel="Canvas workbench"
      class={cn('h-full bg-base', local.class)}
    >
      <div
        ref={(el) => {
          panelEl = el;
        }}
        data-tab-scope="canvas-side-panel"
        tabIndex={-1}
        class="flex h-full min-h-0 w-full flex-col overflow-hidden outline-none"
      >
        <CanvasSidePanelTabs
          selectedThought={local.selectedThought}
          chatTabs={local.chatTabs}
          activeTabId={local.activeTabId}
          activity={activity()}
          activeSessionId={activeChatTab()?.sessionId ?? null}
          hasActiveChatTab={activeChatTab() !== null}
          showChatContext={showChatContext()}
          swarmActiveCount={swarmOverview().activeWorkersCount}
          onSelectTab={local.onSelectTab}
          onCloseTab={local.onCloseTab}
          onNewBoardChat={local.onNewBoardChat}
          onToggleChatContext={() => setShowChatContext((prev) => !prev)}
          onPopOutChat={local.onPopOutChat}
          onClosePanel={() => {
            if (local.activeTabId === 'swarm') {
              if (local.selectedThought !== null) {
                local.onSelectTab('node');
              } else if (local.chatTabs.length > 0) {
                const first = local.chatTabs[0];
                if (first !== undefined) {
                  local.onSelectTab(first.tabId);
                }
              } else {
                local.onSelectTab('node');
                local.onCloseNode();
              }
              return;
            }
            if (local.activeTabId === 'node') {
              local.onCloseNode();
            } else {
              local.onCloseAll();
            }
          }}
        />

        <div class="min-h-0 flex-1 overflow-hidden">
          <Show when={local.activeTabId === 'swarm'}>
            <CanvasSwarmPanel
              boardId={local.boardId}
              overview={swarmOverview()}
              selectedThought={local.selectedThought}
              thoughtsById={local.thoughtsById}
              swarmTargets={local.swarmTargets}
              focusThoughtId={local.swarmFocusId ?? null}
              onFocusThought={(thoughtId) => {
                if (local.onFocusSwarmThought !== undefined) {
                  local.onFocusSwarmThought(thoughtId);
                } else {
                  local.onSelectThought(thoughtId);
                }
              }}
              onOpenThread={(sessionId, thoughtId) =>
                local.onOpenSwarmThread?.(sessionId, thoughtId)
              }
              onRunWithSwarm={local.onRunWithSwarm}
              onClearFocus={local.onClearSwarmFocus}
              onBoardMutated={local.onBoardMutated}
            />
          </Show>
          <Show when={local.activeTabId !== 'swarm'}>
            <Show
              when={activeChatTab()}
              fallback={
                <Show when={local.selectedThought}>
                  {(thought) => (
                    <NodeInspectorBody
                      thought={thought()}
                      boardId={local.boardId}
                      repoPath={local.repoPath}
                      sessions={local.sessions}
                      threadSummary={local.threadSummary}
                      jobs={local.selectedJobs}
                      edges={local.edges}
                      thoughtsById={local.thoughtsById}
                      splitOpen={local.splitOpen}
                      hasChildren={local.hasChildren}
                      isFolded={local.isFolded}
                      foldedCount={local.foldedCount}
                      onSplitOpenChange={local.onSplitOpenChange}
                      onOpenChat={local.onOpenChatForThought}
                      onSpinDiscuss={local.onSpinDiscuss}
                      onConvertKind={local.onConvertKind}
                      onMaterialize={local.onMaterialize}
                      onEnqueue={local.onEnqueue}
                      onVerify={local.onVerify}
                      onInspectDiff={local.onInspectDiff}
                      onAddFollowUp={local.onAddFollowUp}
                      onDebugFailed={local.onDebugFailed}
                      onToggleFold={local.onToggleFold}
                      onArchive={local.onArchive}
                      onOpenJob={local.onOpenJob}
                      onOpenThreadSession={local.onOpenThreadSession}
                      onOpenIssue={local.onOpenIssue}
                      onOpenGantt={local.onOpenGantt}
                      swarmTargets={local.swarmTargets}
                      onRunWithSwarm={local.onRunWithSwarm}
                      onDelete={local.onDeleteThought}
                      onUpdateThought={local.onUpdateThought}
                      onDeleteEdge={local.onDeleteEdge}
                      onSelectThought={local.onSelectThought}
                      onBoardMutated={local.onBoardMutated}
                      onAfterTaskSplit={local.onAfterTaskSplit}
                    />
                  )}
                </Show>
              }
            >
              <Show when={showChatContext()}>
                <ChatContextSidebar
                  compact={true}
                  boardId={activeChatTab()?.boardId ?? local.boardId}
                  repoPath={local.repoPath}
                  sessionId={activeChatTab()?.sessionId ?? null}
                  thread={activeChatThread()}
                  events={
                    activeChatSessionId() === (activeChatTab()?.sessionId ?? null)
                      ? activeChatEvents()
                      : undefined
                  }
                  streaming={
                    activeChatSessionId() === (activeChatTab()?.sessionId ?? null) &&
                    activeChatStreaming()
                  }
                  activeOutlineAnchorId={activeOutlineAnchorId()}
                  onJumpToOutline={(anchorId) => {
                    setShowChatContext(false);
                    window.requestAnimationFrame(() => {
                      jumpToCanvasChatAnchor?.(anchorId);
                    });
                  }}
                  onToggleCollapse={() => setShowChatContext(false)}
                  onSessionUpdated={() => {
                    local.onBoardMutated();
                  }}
                />
              </Show>
              <div
                class={cn('h-full min-h-0 w-full overflow-hidden', showChatContext() && 'hidden')}
              >
                <ChatCenterPane
                  compact={true}
                  boardId={activeChatTab()?.boardId ?? local.boardId}
                  repoPath={local.repoPath}
                  thoughtId={activeChatTab()?.scopeThoughtIds?.[0] ?? null}
                  scopeThoughtIds={activeChatTab()?.scopeThoughtIds ?? []}
                  scopedThoughtsSummary={activeScopedSummaries()}
                  initialAgent={activeChatTab()?.initialAgent}
                  initialPrompt={activeChatTab()?.seedPrompt}
                  sessionId={activeChatTab()?.sessionId ?? null}
                  sessionTitle={activeChatTab()?.title ?? ''}
                  onSessionCreated={(bid, session) => {
                    const tabId = activeChatTab()?.tabId;
                    if (tabId === undefined) {
                      return;
                    }
                    local.onSessionCreated(tabId, bid, session);
                  }}
                  onAutoTitle={local.onAutoTitle}
                  onBoardMutated={local.onBoardMutated}
                  onOpenThought={local.onSelectThought}
                  onEventsSnapshot={(sid, evs, isStreaming) => {
                    setActiveChatSessionId(sid);
                    setActiveChatEvents(evs);
                    setActiveChatStreaming(isStreaming);
                  }}
                  onJumpAnchorReady={(jump) => {
                    jumpToCanvasChatAnchor = jump;
                  }}
                  onActiveOutlineChange={(anchorId) => {
                    setActiveOutlineAnchorId(anchorId);
                  }}
                />
              </div>
            </Show>
          </Show>
        </div>
      </div>
    </Sidebar>
  );
}
