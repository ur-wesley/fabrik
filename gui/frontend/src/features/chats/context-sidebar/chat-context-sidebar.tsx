/* oxlint-disable eslint/max-lines -- Chat context sidebar owns tab badges, outline, artifacts and plan wiring; splitting would scatter one tightly coupled lifecycle. */
import { For, Show, createEffect, createMemo, createSignal, splitProps, type JSX } from 'solid-js';
import { toast } from 'solid-sonner';
import type { AgentStreamEvent } from '../../../components/agent-stream/agent-stream-console';
import {
  buildChatOutline,
  countOutlineHeadings,
} from '../../../components/agent-stream/chat-outline';
import { Button } from '../../../components/ui/button';
import { Tabs, TabsList, TabsTrigger } from '../../../components/ui/tabs';
import { SectionLabel } from '../../../components/ui/section-label';
import { useAppContext } from '../../../context/app-context';
import { api } from '../../../lib/api';
import {
  createTabHotkeys,
  isDeepestTabScope,
  slotToIndex,
  stepIndex,
} from '../../../lib/tab-hotkeys';
import { loadZodPersistedOrLegacy, saveZodPersisted } from '../../../lib/decision-machine';
import { useHotkeyPrefs } from '../../../stores/hotkey-prefs';
import type { CanvasACPSession, CanvasChatMCPStatus } from '../../../types/canvas';
import { IconButton } from '../../../components/ui/icon-button';
import { ChatSidebar, ChatSidebarToggle } from '../chat-sidebar-shell';
import { toStreamEvents } from '../canvas-chat-text';
import { CHAT_CONTEXT_PANE_ID } from '../chat-sidebars';
import { todosFromHistory } from '../chat-todos';
import { type ChatThreadItem, chatSessionTitle } from '../chats-types';
import { useThreadBuildFlow } from '../build-flow/use-thread-build-flow';
import { buildContextArtifacts, selectPlanArtifacts } from './chat-artifacts-model';
import type { ContextArtifactItem } from './chat-artifacts-model';
import { ChatContextArtifacts } from './chat-context-artifacts';
import { ChatContextBuilds } from './chat-context-builds';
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
import { ChatContextOutline } from './chat-context-outline';
import { ChatContextPlan } from './chat-context-plan';
import { ChatContextScope } from './chat-context-scope';
import {
  CONTEXT_TABS,
  CONTEXT_TAB_PERSISTENCE,
  ContextTabSchema,
  type ContextTab,
} from './chat-context-tabs';
import { ChatContextTools } from './chat-context-tools';
import { ChatContextWindow } from './chat-context-window';
import { useChatContextData } from './use-chat-context-data';
import { Spinner } from '../../../components/ui/spinner';
import { PaneHeader } from '../../../components/ui/pane-header';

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
  readonly onToggleCollapse?: () => void;
  readonly onSessionUpdated?: (session: CanvasACPSession) => void;
  readonly onInsertMention?: (filePath: string) => void;
  readonly onSessionCompacted?: () => void;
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
    'onToggleCollapse',
    'onSessionUpdated',
    'onInsertMention',
    'onSessionCompacted',
  ]);
  const [, actions] = useAppContext();
  const [toolsRefreshNonce] = createSignal(0);
  const [toolsRecheckNonce, setToolsRecheckNonce] = createSignal(0);
  const [toolsSummary, setToolsSummary] = createSignal({
    activeSkills: 0,
    activeMCP: 0,
    overrideCount: 0,
  });

  const initialTab = loadZodPersistedOrLegacy<ContextTab>({
    config: CONTEXT_TAB_PERSISTENCE,
    fallback: () => 'context',
    parseLegacy: (raw) => {
      const parsed = ContextTabSchema.safeParse(raw);
      return parsed.success ? parsed.data : null;
    },
  });
  const [tab, setTab] = createSignal<ContextTab>(initialTab);

  createTabHotkeys({
    mode: 'browser',
    isEnabled: (e) => !collapsed() && isDeepestTabScope('chat-context', e?.target),
    onCloseTab: () => local.onToggleCollapse?.(),
    onStepTab: (delta) => {
      const idx = CONTEXT_TABS.findIndex((t) => t.id === tab());
      const nextIdx = stepIndex(idx, CONTEXT_TABS.length, delta);
      const target = nextIdx >= 0 ? CONTEXT_TABS[nextIdx] : undefined;
      if (target !== undefined) {
        setTab(target.id);
      }
    },
    onSelectSlot: (slot) => {
      const idx = slotToIndex(slot, CONTEXT_TABS.length);
      const target = idx >= 0 ? CONTEXT_TABS[idx] : undefined;
      if (target !== undefined) {
        setTab(target.id);
      }
    },
  });

  createEffect(() => {
    saveZodPersisted(CONTEXT_TAB_PERSISTENCE, tab());
  });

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
      railIcon="i-mdi-graph-outline"
      railActions={
        <IconButton
          label="Open chat outline"
          aria-label="Open chat outline"
          onClick={() => {
            setTab('outline');
            local.onToggleCollapse?.();
          }}
          class="inline-flex size-8 cursor-pointer items-center justify-center rounded-control border border-transparent bg-transparent p-0 font-medium text-muted outline-hidden transition-colors hover:bg-panel hover:text-fg focus-visible:ring-2 focus-visible:ring-accent"
        >
          <span class="i-mdi-format-list-bulleted size-4" aria-hidden="true" />
        </IconButton>
      }
    >
      <PaneHeader divider="none">
        <span class="i-mdi-layers-outline size-4 shrink-0 text-muted" aria-hidden="true" />
        <SectionLabel class="min-w-0 flex-1 truncate">Chat context</SectionLabel>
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

      <Tabs
        value={tab()}
        onChange={(next) => {
          const target = CONTEXT_TABS.find((entry) => entry.id === next);
          if (target !== undefined) {
            setTab(target.id);
          }
        }}
      >
        <TabsList
          aria-label="Chat context sections"
          class="flex w-full shrink-0 items-end px-1.5 pt-0.5"
        >
          <For each={CONTEXT_TABS}>
            {(entry) => {
              const badgeCount = () => {
                if (entry.id === 'outline') {
                  return outlineBadgeCount();
                }
                if (entry.id === 'files') {
                  return unifiedFiles().length;
                }
                if (entry.id === 'diff') {
                  return sessionEditedPaths().length;
                }
                if (entry.id === 'context') {
                  return scopedThoughts().length + constraints().length + contextArtifacts().length;
                }
                if (entry.id === 'plan') {
                  return buildState().taskCount + planArtifacts().length + agentTodos().length;
                }
                if (entry.id === 'builds') {
                  return buildState().activeCount;
                }
                return 0;
              };
              return (
                <TabsTrigger value={entry.id} class="min-w-0 flex-1 gap-1 px-1.5">
                  <span class="truncate">{entry.label}</span>
                  <Show when={badgeCount() > 0}>
                    <span class="shrink-0 text-code tabular-nums text-muted">{badgeCount()}</span>
                  </Show>
                </TabsTrigger>
              );
            }}
          </For>
        </TabsList>
      </Tabs>

      <div class="min-h-0 flex-1 overflow-y-auto p-2.5">
        <Show when={loadError() !== null}>
          <p
            role="alert"
            class="mb-2 rounded-card border border-card-line bg-card px-2.5 py-2 text-meta text-danger"
          >
            {loadError() ?? ''}
          </p>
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
            onOpenJob={(jobId) => void actions.openEntity({ kind: 'queue', id: jobId })}
            onRetry={() => void handleRetryFailed()}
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
      </div>
    </ChatSidebar>
  );
}
