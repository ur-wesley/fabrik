/* oxlint-disable eslint/max-lines -- Chat context sidebar owns tab badges, outline, artifacts and plan wiring; splitting would scatter one tightly coupled lifecycle. */
import {
  For,
  Show,
  Suspense,
  createEffect,
  createMemo,
  createSignal,
  lazy,
  onCleanup,
  splitProps,
  type JSX,
} from 'solid-js';
import { toast } from 'solid-sonner';
import type { AgentStreamEvent } from '../../../components/agent-stream/agent-stream-console';
import {
  buildChatOutline,
  countOutlineHeadings,
} from '../../../components/agent-stream/chat-outline';
import { Button } from '../../../components/ui/button';
import { RowButton } from '../../../components/ui/row-button';
import { SectionLabel } from '../../../components/ui/section-label';
import { useAppContext } from '../../../context/app-context';
import { api } from '../../../lib/api';
import { cn } from '../../../lib/utils';
import {
  createTabHotkeys,
  isDeepestTabScope,
  slotToIndex,
  stepIndex,
} from '../../../lib/tab-hotkeys';
import { useHotkeyPrefs } from '../../../stores/hotkey-prefs';
import { useTerminalStore } from '../../../stores/terminal-store';
import type { CanvasACPSession, CanvasChatMCPStatus, DelegatedTask } from '../../../types/canvas';
import { sessionAutoContinue, sessionWorktreePath } from '../../../types/canvas';
import { IconButton } from '../../../components/ui/icon-button';
import { ChatSidebar, ChatSidebarToggle } from '../chat-sidebar-shell';
import { toStreamEvents } from '../canvas-chat-text';
import { parseFileRefs } from '../chats-types';
import { CHAT_CONTEXT_PANE_ID } from '../chat-sidebars';
import { todosFromHistory } from '../chat-todos';
import { type ChatThreadItem, chatSessionTitle } from '../chats-types';
import { useThreadBuildFlow } from '../build-flow/use-thread-build-flow';
import { buildContextArtifacts, selectPlanArtifacts } from './chat-artifacts-model';
import type { ContextArtifactItem } from './chat-artifacts-model';
import { ChatContextArtifacts } from './chat-context-artifacts';
import { ChatContextBuilds } from './chat-context-builds';
import { ChatContextDelegate } from './chat-context-delegate';
import { ChatContextDiff } from './chat-context-diff';
import { ChatContextFiles } from './chat-context-files';
import {
  collectSessionTouchedFiles,
  collectUnifiedContextFiles,
  estimateMessagesTokens,
  resolveBranchConstraints,
  resolveScopedThoughts,
  type ChatLiveUsageSnapshot,
  type ContextModelMeta,
} from './chat-context-helpers';
import { ChatContextLinks } from './chat-context-links';
import { ChatContextMiniCanvas } from './chat-context-mini-canvas';
import { ChatContextOutline } from './chat-context-outline';
import { ChatContextPlan } from './chat-context-plan';
import { ChatContextScope } from './chat-context-scope';
import {
  CONTEXT_TAB_BY_ID,
  CONTEXT_TABS,
  formatContextBadgeCount,
  loadContextTab,
  saveContextTab,
  type ContextTab,
} from './chat-context-tabs';
import { ChatContextCollapsedActions } from './chat-context-collapsed-actions';
import { ChatContextTabRail } from './chat-context-tab-rail';
import { ChatContextTools } from './chat-context-tools';
import { ChatContextWindow } from './chat-context-window';
import { useChatContextData } from './use-chat-context-data';
import { Spinner } from '../../../components/ui/spinner';
import { PaneHeader } from '../../../components/ui/pane-header';

// `ghostty-web` is ~667 KB, so the terminal surface is fetched only once the
// Terminal tab is actually selected.
const LazyTerminalSurfaceArea = lazy(() =>
  import('../../terminal/terminal-surface-area').then((m) => ({ default: m.TerminalSurfaceArea })),
);

export interface ChatContextSidebarProps {
  readonly boardId: string | null;
  readonly repoPath?: string | null;
  readonly sessionId: string | null;
  readonly thread: ChatThreadItem | null;
  readonly events?: readonly AgentStreamEvent[];
  readonly streaming?: boolean;
  readonly models?: readonly ContextModelMeta[];
  readonly liveUsage?: ChatLiveUsageSnapshot | null;
  readonly draftToolsConfigJSON?: string;
  readonly onDraftToolsConfigChange?: (nextJSON: string) => void;
  readonly onMcpServersChange?: (servers: readonly CanvasChatMCPStatus[]) => void;
  readonly activeOutlineAnchorId?: string | null;
  readonly onJumpToOutline?: (anchorId: string) => void;
  readonly compact?: boolean;
  readonly collapsed?: boolean;
  /** False while the hosting screen is hidden: event-driven refreshes pause until it returns. */
  readonly active?: () => boolean;
  readonly onToggleCollapse?: () => void;
  readonly onSessionUpdated?: (session: CanvasACPSession) => void;
  readonly onInsertMention?: (filePath: string) => void;
  readonly onSessionCompacted?: () => void;
  /** Controlled external tab activation from the chat cockpit strip / header. */
  readonly requestedTab?: ContextTab | null;
  readonly requestedTabNonce?: number;
  /** Closeable delegate peer tabs opened from the cockpit strip. */
  readonly inspectedDelegates?: readonly DelegatedTask[];
  readonly activePeerTabId?: string | null;
  readonly onSelectPeerTab?: (taskId: string | null) => void;
  readonly onClosePeerTab?: (taskId: string) => void;
}

export function ChatContextSidebar(props: ChatContextSidebarProps): JSX.Element {
  const [local] = splitProps(props, [
    'boardId',
    'repoPath',
    'sessionId',
    'thread',
    'events',
    'streaming',
    'models',
    'liveUsage',
    'draftToolsConfigJSON',
    'onDraftToolsConfigChange',
    'onMcpServersChange',
    'activeOutlineAnchorId',
    'onJumpToOutline',
    'compact',
    'collapsed',
    'active',
    'onToggleCollapse',
    'onSessionUpdated',
    'onInsertMention',
    'onSessionCompacted',
    'requestedTab',
    'requestedTabNonce',
    'inspectedDelegates',
    'activePeerTabId',
    'onSelectPeerTab',
    'onClosePeerTab',
  ]);
  const [, actions] = useAppContext();
  const [toolsRefreshNonce] = createSignal(0);
  const [toolsRecheckNonce, setToolsRecheckNonce] = createSignal(0);
  const [toolsSummary, setToolsSummary] = createSignal({
    activeSkills: 0,
    activeMCP: 0,
    overrideCount: 0,
  });

  const [tab, setTab] = createSignal<ContextTab>(loadContextTab());

  /** Every fixed-section switch releases an inspected delegate peer, so the body shows the tab. */
  const handleSelectTab = (next: ContextTab): void => {
    setTab(next);
    local.onSelectPeerTab?.(null);
  };

  createTabHotkeys({
    mode: 'browser',
    isEnabled: (e) => !collapsed() && isDeepestTabScope('chat-context', e?.target),
    onCloseTab: () => local.onToggleCollapse?.(),
    onStepTab: (delta) => {
      const idx = CONTEXT_TABS.findIndex((t) => t.id === tab());
      const nextIdx = stepIndex(idx, CONTEXT_TABS.length, delta);
      const target = nextIdx >= 0 ? CONTEXT_TABS[nextIdx] : undefined;
      if (target !== undefined) {
        handleSelectTab(target.id);
      }
    },
    onSelectSlot: (slot) => {
      const idx = slotToIndex(slot, CONTEXT_TABS.length);
      const target = idx >= 0 ? CONTEXT_TABS[idx] : undefined;
      if (target !== undefined) {
        handleSelectTab(target.id);
      }
    },
  });

  createEffect(() => {
    saveContextTab(tab());
  });

  // Controlled external tab activation (cockpit strip / header toggles): a new
  // nonce selects the requested tab and releases any active delegate peer tab.
  let handledTabNonce = 0;
  createEffect(() => {
    const nonce = local.requestedTabNonce ?? 0;
    const requested = local.requestedTab ?? null;
    if (nonce !== 0 && nonce !== handledTabNonce && requested !== null) {
      handledTabNonce = nonce;
      setTab(requested);
      local.onSelectPeerTab?.(null);
    }
  });

  const terminalStore = useTerminalStore();

  // Single-mount terminal: while the Chat Workbench Terminal tab is open, the
  // only live terminal surface lives here (`placement: 'chat'`). Leaving the
  // tab (or collapsing / unmounting) restores the bottom dock placement.
  let chatTerminalActive = false;
  createEffect(() => {
    const active =
      !collapsed() &&
      tab() === 'terminal' &&
      (local.activePeerTabId ?? null) === null &&
      (terminalRepo() ?? '').trim() !== '';
    if (active && !chatTerminalActive) {
      chatTerminalActive = true;
      void terminalStore.ensureRepoTab(terminalRepo() ?? '');
      if ((terminalStore.dock().placement ?? 'bottom') !== 'chat') {
        terminalStore.setPlacement('chat');
      } else {
        terminalStore.requestFocus();
      }
    } else if (!active && chatTerminalActive) {
      chatTerminalActive = false;
      if ((terminalStore.dock().placement ?? 'bottom') === 'chat') {
        terminalStore.setPlacement('bottom');
      }
    }
  });
  onCleanup(() => {
    if ((terminalStore.dock().placement ?? 'bottom') === 'chat') {
      terminalStore.setPlacement('bottom');
    }
  });

  const peerTabs = createMemo(() => local.inspectedDelegates ?? []);
  const activePeer = createMemo(() => {
    const id = local.activePeerTabId ?? null;
    if (id === null || id === '') {
      return null;
    }
    return peerTabs().find((task) => task.id === id) ?? null;
  });

  const handleOpenCanvasNode = (thoughtId: string | null): void => {
    const bid = boardId();
    if (bid === null || bid === '') {
      return;
    }
    actions.setScreen('graph');
    actions.navigateCanvas(
      thoughtId === null || thoughtId === ''
        ? { boardId: bid, sessionId: sessionId() }
        : { boardId: bid, thoughtId, sessionId: sessionId() },
    );
  };

  const handleMentionNode = (thoughtId: string, title: string, fileRefsJSON: string): void => {
    const insert = local.onInsertMention;
    if (insert === undefined) {
      return;
    }
    const refs = parseFileRefs(fileRefsJSON);
    const first = refs[0];
    insert(first !== undefined && first !== '' ? first : `@${thoughtId || title}`);
  };

  const boardId = (): string | null => local.boardId;
  const sessionId = (): string | null => local.sessionId;
  const collapsed = (): boolean => local.collapsed === true;
  const session = (): CanvasACPSession | null => local.thread?.session ?? null;

  const {
    thoughts,
    messages,
    artifacts,
    loading,
    loadError,
    fetchBoardData,
    fetchMessages,
    fetchArtifacts,
  } = useChatContextData({
    boardId,
    sessionId,
    session,
    collapsed,
    active: () => local.active?.() ?? true,
  });

  const buildFlow = useThreadBuildFlow({
    boardId: () => local.boardId,
    sessionId: () => local.sessionId,
    pendingPatchCount: () => 0,
  });
  const buildState = buildFlow.state;

  const scopedThoughts = createMemo(() =>
    resolveScopedThoughts(session(), local.thread?.thoughtId ?? null, thoughts()),
  );

  const scopedThoughtIds = createMemo(() => scopedThoughts().map((thought) => thought.id));

  const terminalRepo = createMemo(() => {
    const isolated = sessionWorktreePath(session());
    if (isolated !== '') {
      return isolated;
    }
    return local.repoPath ?? null;
  });

  const constraints = createMemo(() => resolveBranchConstraints(scopedThoughts(), thoughts()));

  const estimatedPromptTokens = createMemo(() => estimateMessagesTokens(messages()));

  const outlineEvents = createMemo<readonly AgentStreamEvent[]>(() => {
    if (local.events !== undefined) {
      return local.events;
    }
    const out: AgentStreamEvent[] = [];
    messages().forEach((message, index) => {
      for (const item of toStreamEvents(message, index)) {
        out.push(item);
      }
    });
    return out;
  });

  const unifiedFiles = createMemo(() =>
    collectUnifiedContextFiles(scopedThoughts(), messages(), outlineEvents()),
  );

  const sessionTouchedFiles = createMemo(() => collectSessionTouchedFiles(outlineEvents()));

  const sessionEditedPaths = createMemo(() =>
    sessionTouchedFiles()
      .filter((f) => f.source === 'created' || f.source === 'edited')
      .map((f) => f.path),
  );

  const editRevision = createMemo(() => {
    let count = 0;
    for (const ev of outlineEvents()) {
      if (ev.edit !== undefined || ev.artifact !== undefined) {
        count += 1;
      }
    }
    return count;
  });

  const [compacting, setCompacting] = createSignal(false);

  const handleCompact = (): void => {
    const sid = sessionId();
    if (sid === null || sid === '' || local.streaming === true || compacting()) {
      return;
    }
    setCompacting(true);
    void api.canvasChatCompact(sid).then((res) => {
      setCompacting(false);
      if (!res.isOk()) {
        toast.error(`Compact failed: ${res.error.message}`);
        return;
      }
      local.onSessionUpdated?.(res.value);
      fetchMessages(sid, res.value.message_count ?? session()?.message_count ?? 0, true);
      local.onSessionCompacted?.();
      toast.success('Context compacted');
    });
  };

  const outlineTurns = createMemo(() =>
    buildChatOutline(outlineEvents(), local.streaming === true),
  );

  const outlineBadgeCount = createMemo(() => {
    const headings = countOutlineHeadings(outlineTurns());
    return headings > 0 ? headings : outlineTurns().length;
  });

  const toolEventsCount = createMemo(
    () => outlineEvents().filter((ev) => ev.kind === 'tool_start' || ev.kind === 'tool_end').length,
  );

  const contextArtifacts = createMemo(() =>
    buildContextArtifacts({ persisted: artifacts(), events: outlineEvents() }),
  );

  const planArtifacts = createMemo(() => selectPlanArtifacts(contextArtifacts()));

  const agentTodos = createMemo(
    () => todosFromHistory(outlineEvents(), local.streaming === true).items,
  );

  /** One count per fixed section, shared by the rail badges and the collapsed rail actions. */
  const tabBadges = createMemo<Readonly<Record<ContextTab, number>>>(() => {
    const repo = (terminalRepo() ?? '').trim();
    return {
      canvas: scopedThoughts().length,
      builds: buildState().activeCount,
      diff: sessionEditedPaths().length,
      files: unifiedFiles().length,
      terminal:
        repo !== '' ? terminalStore.runningCountForRepo(repo) : terminalStore.totalRunningTasks(),
      context: scopedThoughts().length + constraints().length + contextArtifacts().length,
      plan: buildState().taskCount + planArtifacts().length + agentTodos().length,
      outline: outlineBadgeCount(),
    };
  });

  const activeSectionMeta = () => CONTEXT_TAB_BY_ID[tab()];
  const headerIcon = (): string =>
    activePeer() !== null ? 'i-mdi-account-group-outline' : activeSectionMeta().icon;
  const headerTitle = (): string =>
    activePeer() !== null ? (activePeer()?.agent ?? 'Delegate') : activeSectionMeta().label;
  const headerBadgeCount = (): number => (activePeer() !== null ? 0 : tabBadges()[tab()]);

  const handleOpenArtifact = (item: ContextArtifactItem): void => {
    if (item.source === 'persisted') {
      actions.openArtifactViewer({
        sessionId: item.artifact.session_id,
        artifactId: item.artifact.id,
        title: item.artifact.title,
        path: item.artifact.path,
        kind: item.artifact.kind,
        scope: item.artifact.scope,
        revision: item.artifact.revision,
      });
      return;
    }
    if (item.source === 'live') {
      const repo = local.repoPath;
      if (repo !== null && repo !== undefined && repo !== '') {
        actions.openFileViewer(item.path);
      }
      return;
    }
    local.onJumpToOutline?.(item.anchorId);
  };

  const seedQuery = createMemo(() => {
    const first = scopedThoughts()[0];
    if (first !== undefined && first.title.trim() !== '') {
      return first.title.trim();
    }
    if (local.thread !== null) {
      return chatSessionTitle(local.thread);
    }
    return '';
  });

  const handleOpenThought = (thoughtId: string): void => {
    const bid = boardId();
    if (bid === null || bid === '') {
      return;
    }
    actions.setScreen('graph');
    actions.navigateCanvas({
      boardId: bid,
      thoughtId,
      sessionId: sessionId(),
    });
  };

  const handleOpenGantt = (): void => {
    const bid = boardId();
    const rootId = buildState().rootId;
    if (bid === null || bid === '' || rootId === null) {
      return;
    }
    actions.setScreen('graph');
    actions.navigateCanvas({ sub: 'gantt', boardId: bid, thoughtId: rootId });
  };

  const handleRetryFailed = async (): Promise<void> => {
    const bid = boardId();
    const runId = buildState().latestRunId;
    if (bid === null || bid === '') {
      return;
    }
    if (runId === null) {
      toast.error('No build run to retry');
      return;
    }
    const retried = await api.canvasSchedulerRetryRun(bid, runId);
    if (!retried.isOk()) {
      toast.error(`Retry failed: ${retried.error.message}`);
      return;
    }
    const started = await api.canvasSchedulerStartBoard(bid);
    if (!started.isOk()) {
      toast.error(`Failed to start builds: ${started.error.message}`);
      return;
    }
    toast.success('Retrying failed builds');
    buildFlow.refresh();
  };

  const handleJump = (): void => {
    const primary = scopedThoughts()[0];
    if (primary === undefined) {
      toast.error('No graph node linked to this thread');
      return;
    }
    handleOpenThought(primary.id);
  };

  const handleUpdateScope = (nextIds: readonly string[]): void => {
    const sid = sessionId();
    if (sid === null || sid === '') {
      return;
    }
    void api.canvasChatSetScope(sid, JSON.stringify(nextIds)).then((res) => {
      if (!res.isOk()) {
        toast.error(`Scope update failed: ${res.error.message}`);
        return;
      }
      local.onSessionUpdated?.(res.value);
      toast.success('Thread context updated');
    });
  };

  return (
    <ChatSidebar
      side="right"
      collapsed={collapsed()}
      tabScope="chat-context"
      onToggle={local.onToggleCollapse}
      paneId={CHAT_CONTEXT_PANE_ID}
      expandLabel="Expand chat context"
      collapseLabel="Collapse chat context"
      shortcut={
        useHotkeyPrefs().format('workspace.toggleChatContext', { emptyAsBlank: true }) || undefined
      }
      railIcon=""
      railActions={
        <ChatContextCollapsedActions
          activeTab={tab()}
          badges={tabBadges()}
          onOpenTab={(next) => {
            handleSelectTab(next);
            local.onToggleCollapse?.();
          }}
        />
      }
    >
      <div class="flex min-h-0 flex-1 flex-row overflow-hidden">
        <div class="flex min-h-0 min-w-0 flex-1 flex-col overflow-hidden">
          <PaneHeader divider="subtle">
            <span class={cn(headerIcon(), 'size-4 shrink-0 text-muted')} aria-hidden="true" />
            <SectionLabel class="min-w-0 truncate">{headerTitle()}</SectionLabel>
            <Show when={headerBadgeCount() > 0}>
              <span class="shrink-0 rounded-pill bg-base px-1.5 py-0.5 text-code leading-tight tabular-nums text-muted">
                {formatContextBadgeCount(headerBadgeCount())}
              </span>
            </Show>
            <span class="flex-1" />
            <Show when={loading()}>
              <Spinner size="sm" class="text-muted" />
            </Show>
            <IconButton
              label="Refresh context"
              aria-label="Refresh context"
              onClick={() => {
                const bid = boardId();
                const sid = sessionId();
                if (bid !== null && bid !== '') {
                  fetchBoardData(bid, true);
                }
                if (sid !== null && sid !== '') {
                  fetchMessages(sid, session()?.message_count ?? 0, true);
                  fetchArtifacts(sid, session()?.message_count ?? 0, true);
                }
                setToolsRecheckNonce((n) => n + 1);
              }}
              class="inline-flex size-7 cursor-pointer items-center justify-center rounded-control text-muted hover:bg-panel hover:text-fg"
            >
              <span class="i-mdi-refresh size-3.5" aria-hidden="true" />
            </IconButton>
            <Show when={local.onToggleCollapse !== undefined}>
              <ChatSidebarToggle
                collapsed={false}
                side="right"
                paneId={CHAT_CONTEXT_PANE_ID}
                expandLabel="Expand chat context"
                collapseLabel="Collapse chat context"
                shortcut={
                  useHotkeyPrefs().format('workspace.toggleChatContext', { emptyAsBlank: true }) ||
                  undefined
                }
                variant="header"
                onToggle={local.onToggleCollapse}
              />
            </Show>
          </PaneHeader>

          <Show when={peerTabs().length > 0}>
            <div
              aria-label="Delegate peer tabs"
              class="flex w-full shrink-0 flex-wrap items-center gap-1 border-b border-line-subtle bg-panel/30 px-1.5 py-1"
            >
              <For each={peerTabs()}>
                {(task) => {
                  const isActive = (): boolean => activePeer()?.id === task.id;
                  return (
                    <span
                      class={cn(
                        'inline-flex max-w-44 items-center gap-0.5 rounded-pill border',
                        isActive()
                          ? 'border-accent bg-accent-bg text-accent-text'
                          : 'border-line bg-card text-muted hover:text-fg',
                      )}
                    >
                      <RowButton
                        type="button"
                        onClick={() => local.onSelectPeerTab?.(task.id)}
                        aria-label={`Inspect delegated task ${task.agent}`}
                        aria-pressed={isActive()}
                        class="min-w-0 flex-1 cursor-pointer items-center gap-1 px-2 py-0.5 text-meta"
                      >
                        <span
                          class="i-mdi-account-group-outline size-3 shrink-0"
                          aria-hidden="true"
                        />
                        <span class="min-w-0 flex-1 truncate font-medium">{task.agent}</span>
                      </RowButton>
                      <IconButton
                        label={`Close delegate tab ${task.agent}`}
                        aria-label={`Close delegate tab ${task.agent}`}
                        onClick={() => local.onClosePeerTab?.(task.id)}
                        class="flex size-5 shrink-0 cursor-pointer items-center justify-center rounded-pill text-muted transition-colors hover:bg-panel hover:text-fg"
                      >
                        <span class="i-mdi-close size-3" aria-hidden="true" />
                      </IconButton>
                    </span>
                  );
                }}
              </For>
            </div>
          </Show>

          <div class="min-h-0 flex-1 overflow-y-auto p-2.5">
            <Show when={loadError() !== null}>
              <p
                role="alert"
                class="mb-2 rounded-card border border-card-line bg-card px-2.5 py-2 text-meta text-danger"
              >
                {loadError() ?? ''}
              </p>
            </Show>

            <Show when={activePeer()} keyed>
              {(peer) => (
                <ChatContextDelegate
                  boardId={boardId() ?? ''}
                  task={peer}
                  onClose={() => local.onClosePeerTab?.(peer.id)}
                  onCancelled={() => buildFlow.refresh()}
                />
              )}
            </Show>

            <Show when={activePeer() === null}>
              <Show when={tab() === 'canvas'}>
                <ChatContextMiniCanvas
                  boardId={boardId()}
                  thoughts={buildFlow.thoughts()}
                  edges={buildFlow.edges()}
                  scopedThoughtIds={scopedThoughtIds()}
                  rootThoughtId={buildState().rootId}
                  onBoardChanged={() => buildFlow.refresh()}
                  onOpenCanvas={handleOpenCanvasNode}
                  onMentionNode={(thought) =>
                    handleMentionNode(thought.id, thought.title, thought.file_refs_json)
                  }
                />
              </Show>

              <Show when={tab() === 'terminal'}>
                <div class="flex h-96 flex-col overflow-hidden rounded-card border border-card-line">
                  <Suspense>
                    <LazyTerminalSurfaceArea repoPath={terminalRepo()} placement="chat" />
                  </Suspense>
                </div>
              </Show>

              <Show when={tab() === 'context'}>
                <div class="flex flex-col gap-3">
                  <ChatContextWindow
                    session={session()}
                    messages={messages()}
                    scopedThoughts={scopedThoughts()}
                    constraints={constraints()}
                    models={local.models}
                    liveUsage={local.liveUsage}
                    filesCount={unifiedFiles().length}
                    toolEventsCount={toolEventsCount()}
                    activeSkillsCount={toolsSummary().activeSkills}
                    activeMCPCount={toolsSummary().activeMCP}
                    estimatedPromptTokens={estimatedPromptTokens()}
                    messageCount={messages().length || session()?.message_count || 0}
                    onCompact={handleCompact}
                    compacting={compacting()}
                  />
                  <ChatContextArtifacts
                    artifacts={contextArtifacts()}
                    onOpenArtifact={handleOpenArtifact}
                  />
                  <ChatContextTools
                    sessionId={sessionId()}
                    repoPath={local.repoPath ?? null}
                    toolsConfigJSON={
                      sessionId() !== null && sessionId() !== ''
                        ? (session()?.tools_config_json ?? '{}')
                        : (local.draftToolsConfigJSON ?? '{}')
                    }
                    refreshNonce={toolsRefreshNonce()}
                    recheckNonce={toolsRecheckNonce()}
                    onDraftToolsConfigChange={local.onDraftToolsConfigChange}
                    onSessionUpdated={local.onSessionUpdated}
                    onMcpServersChange={local.onMcpServersChange}
                    onSummaryChange={setToolsSummary}
                  />
                  <ChatContextScope
                    scopedThoughts={scopedThoughts()}
                    allThoughts={thoughts()}
                    constraints={constraints()}
                    canEditScope={sessionId() !== null && sessionId() !== ''}
                    onUpdateScope={handleUpdateScope}
                    onOpenThought={handleOpenThought}
                  />
                  <ChatContextLinks
                    scopedThoughts={scopedThoughts()}
                    seedQuery={seedQuery()}
                    repoPath={local.repoPath ?? null}
                  />
                  <Show when={local.compact !== true}>
                    <Button
                      type="button"
                      size="sm"
                      variant="secondary"
                      class="h-8 w-full"
                      disabled={scopedThoughts().length === 0}
                      onClick={handleJump}
                    >
                      <span class="i-mdi-graph-outline size-4" aria-hidden="true" />
                      <span>Open in Canvas</span>
                    </Button>
                  </Show>
                </div>
              </Show>

              <Show when={tab() === 'plan'}>
                <ChatContextPlan
                  state={buildState()}
                  onOpenThought={handleOpenThought}
                  onOpenGantt={handleOpenGantt}
                  planArtifacts={planArtifacts()}
                  onOpenArtifact={handleOpenArtifact}
                  agentTodos={agentTodos()}
                  streaming={local.streaming}
                />
              </Show>

              <Show when={tab() === 'builds'}>
                <ChatContextBuilds
                  state={buildState()}
                  boardId={boardId()}
                  sessionId={sessionId()}
                  autoContinue={sessionAutoContinue(session())}
                  onOpenJob={(jobId) => void actions.openEntity({ kind: 'queue', id: jobId })}
                  onRetry={() => void handleRetryFailed()}
                  onRefresh={() => buildFlow.refresh()}
                  onAutoContinueChange={(updated) => local.onSessionUpdated?.(updated)}
                />
              </Show>

              <Show when={tab() === 'outline'}>
                <ChatContextOutline
                  turns={outlineTurns()}
                  activeAnchorId={local.activeOutlineAnchorId}
                  onJump={(anchorId) => local.onJumpToOutline?.(anchorId)}
                />
              </Show>

              <Show when={tab() === 'files'}>
                <ChatContextFiles
                  boardId={boardId()}
                  repoPath={local.repoPath ?? null}
                  files={unifiedFiles()}
                  onInsertMention={local.onInsertMention}
                />
              </Show>

              <Show when={tab() === 'diff'}>
                <ChatContextDiff
                  repoPath={local.repoPath ?? null}
                  sessionId={sessionId()}
                  sessionTouchedPaths={sessionEditedPaths()}
                  streaming={local.streaming}
                  editRevision={editRevision()}
                />
              </Show>
            </Show>
          </div>
        </div>

        <ChatContextTabRail
          selectedTab={tab()}
          peerActive={activePeer() !== null}
          badges={tabBadges()}
          onSelectTab={handleSelectTab}
        />
      </div>
    </ChatSidebar>
  );
}
