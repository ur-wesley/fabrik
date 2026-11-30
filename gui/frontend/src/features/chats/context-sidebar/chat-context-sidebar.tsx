import { For, Show, createEffect, createMemo, createSignal, splitProps, type JSX } from 'solid-js';
import { toast } from 'solid-sonner';
import { z } from 'zod';
import type { AgentStreamEvent } from '../../../components/agent-stream/agent-stream-console';
import {
  buildChatOutline,
  countOutlineHeadings,
} from '../../../components/agent-stream/chat-outline';
import { Button } from '../../../components/ui/button';
import { Tabs, TabsList, TabsTrigger } from '../../../components/ui/tabs';
import { SectionLabel } from '../../../components/ui/section-label';
import { STORAGE_CHAT_CONTEXT_TAB_KEY } from '../../../core/constants';
import { useAppContext } from '../../../context/app-context';
import { api } from '../../../lib/api';
import {
  createTabHotkeys,
  isDeepestTabScope,
  slotToIndex,
  stepIndex,
} from '../../../lib/tab-hotkeys';
import {
  createAsyncDecisionPreset,
  loadZodPersistedOrLegacy,
  saveZodPersisted,
  type PersistenceConfig,
} from '../../../lib/decision-machine';
import { useHotkeyPrefs } from '../../../stores/hotkey-prefs';
import type { CanvasACPSession, CanvasChatMessage, CanvasThought } from '../../../types/canvas';
import { IconButton } from '../../../components/ui/icon-button';
import { ChatSidebar, ChatSidebarToggle } from '../chat-sidebar-shell';
import { toStreamEvents } from '../canvas-chat-text';
import { CHAT_CONTEXT_PANE_ID } from '../chat-sidebars';
import { type ChatThreadItem, chatSessionTitle } from '../chats-types';
import { useThreadBuildFlow } from '../build-flow/use-thread-build-flow';
import { ChatContextBuilds } from './chat-context-builds';
import { ChatContextDiff } from './chat-context-diff';
import { ChatContextFiles } from './chat-context-files';
import {
  collectUnifiedContextFiles,
  estimateMessagesTokens,
  resolveBranchConstraints,
  resolveScopedThoughts,
} from './chat-context-helpers';
import { ChatContextLinks } from './chat-context-links';
import { ChatContextOutline } from './chat-context-outline';
import { ChatContextPlan } from './chat-context-plan';
import { ChatContextScope } from './chat-context-scope';
import { ChatContextWindow } from './chat-context-window';
import { Spinner } from '../../../components/ui/spinner';
import { PaneHeader } from '../../../components/ui/pane-header';

type ContextTab = 'context' | 'plan' | 'builds' | 'outline' | 'files' | 'diff';

const ContextTabSchema = z.enum(['context', 'plan', 'builds', 'outline', 'files', 'diff']);

const CONTEXT_TAB_PERSISTENCE: PersistenceConfig<'ready', ContextTab> = {
  storageKey: STORAGE_CHAT_CONTEXT_TAB_KEY,
  version: 1,
  statusSchema: z.literal('ready'),
  contextSchema: ContextTabSchema,
};

export interface ChatContextSidebarProps {
  readonly boardId: string | null;
  readonly repoPath?: string | null;
  readonly sessionId: string | null;
  readonly thread: ChatThreadItem | null;
  readonly events?: readonly AgentStreamEvent[];
  readonly streaming?: boolean;
  readonly activeOutlineAnchorId?: string | null;
  readonly onJumpToOutline?: (anchorId: string) => void;
  readonly compact?: boolean;
  readonly collapsed?: boolean;
  readonly onToggleCollapse?: () => void;
  readonly onSessionUpdated?: (session: CanvasACPSession) => void;
}

const CONTEXT_TABS: readonly { readonly id: ContextTab; readonly label: string }[] = [
  { id: 'context', label: 'Context' },
  { id: 'plan', label: 'Plan' },
  { id: 'builds', label: 'Builds' },
  { id: 'outline', label: 'Outline' },
  { id: 'files', label: 'Files' },
  { id: 'diff', label: 'Diff' },
] as const;

export function ChatContextSidebar(props: ChatContextSidebarProps): JSX.Element {
  const [local] = splitProps(props, [
    'boardId',
    'repoPath',
    'sessionId',
    'thread',
    'events',
    'streaming',
    'activeOutlineAnchorId',
    'onJumpToOutline',
    'compact',
    'collapsed',
    'onToggleCollapse',
    'onSessionUpdated',
  ]);
  const [, actions] = useAppContext();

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

  const boardDataMachine = createAsyncDecisionPreset<string, readonly CanvasThought[]>({
    id: 'chat-context-sidebar:board-thoughts',
    run: async (bid) => {
      const res = await api.canvasListThoughts(bid);
      if (!res.isOk()) {
        throw new Error(res.error.message);
      }
      return res.value;
    },
  });

  const messagesMachine = createAsyncDecisionPreset<
    { readonly sid: string; readonly countKey: number },
    readonly CanvasChatMessage[]
  >({
    id: 'chat-context-sidebar:chat-messages',
    run: async ({ sid }) => {
      const res = await api.canvasChatHistory(sid, -1);
      if (!res.isOk()) {
        throw new Error(res.error.message);
      }
      return res.value;
    },
  });

  const thoughts = (): readonly CanvasThought[] => boardDataMachine.context().data ?? [];
  const messages = (): readonly CanvasChatMessage[] => messagesMachine.context().data ?? [];
  const loading = (): boolean =>
    boardDataMachine.status() === 'loading' || boardDataMachine.status() === 'revalidating';
  const loadError = (): string | null => boardDataMachine.context().error;

  const fetchBoardData = (id: string, force = false): void => {
    const cur = boardDataMachine.context().input;
    const active =
      boardDataMachine.status() === 'loading' ||
      boardDataMachine.status() === 'revalidating' ||
      boardDataMachine.status() === 'ready';
    if (!force && cur === id && active) {
      return;
    }
    boardDataMachine.send({ type: 'LOAD', input: id, force });
  };

  const fetchMessages = (sid: string, countKey: number, force = false): void => {
    const cur = messagesMachine.context().input;
    const active =
      messagesMachine.status() === 'loading' ||
      messagesMachine.status() === 'revalidating' ||
      messagesMachine.status() === 'ready';
    if (!force && cur !== null && cur.sid === sid && cur.countKey === countKey && active) {
      return;
    }
    messagesMachine.send({ type: 'LOAD', input: { sid, countKey }, force });
  };

  createEffect(() => {
    if (collapsed()) {
      boardDataMachine.send({ type: 'CANCEL' });
      messagesMachine.send({ type: 'CANCEL' });
      return;
    }
    const bid = boardId();
    if (bid === null || bid === '') {
      boardDataMachine.send({ type: 'RESET' });
    } else {
      fetchBoardData(bid);
    }
    const sid = sessionId();
    const msgCount = session()?.message_count ?? 0;
    if (sid === null || sid === '') {
      messagesMachine.send({ type: 'RESET' });
    } else {
      fetchMessages(sid, msgCount);
    }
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

  const unifiedFiles = createMemo(() => collectUnifiedContextFiles(scopedThoughts(), messages()));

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

  const outlineTurns = createMemo(() =>
    buildChatOutline(outlineEvents(), local.streaming === true),
  );

  const outlineBadgeCount = createMemo(() => {
    const headings = countOutlineHeadings(outlineTurns());
    return headings > 0 ? headings : outlineTurns().length;
  });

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
            }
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
                if (entry.id === 'context') {
                  return scopedThoughts().length + constraints().length;
                }
                if (entry.id === 'plan') {
                  return buildState().taskCount;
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
              estimatedPromptTokens={estimatedPromptTokens()}
              messageCount={messages().length || session()?.message_count || 0}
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
          />
        </Show>

        <Show when={tab() === 'diff'}>
          <ChatContextDiff repoPath={local.repoPath ?? null} />
        </Show>
      </div>
    </ChatSidebar>
  );
}
