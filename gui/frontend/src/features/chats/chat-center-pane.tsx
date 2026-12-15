/* oxlint-disable eslint/max-lines -- ChatCenterPane composes the thread header, stream console, cockpit strip and composer in one place; splitting would scatter one tightly coupled layout. */
import {
  createEffect,
  createMemo,
  For,
  Show,
  Suspense,
  lazy,
  splitProps,
  type JSX,
} from 'solid-js';
import { Dynamic } from 'solid-js/web';
import { useAppContext } from '../../context/app-context';
import {
  isCanvasACPProvider,
  isCanvasChatAgentId,
  normalizeCanvasChatAgent,
  type CanvasAccessMode,
  type CanvasACPSession,
  type CanvasChatAgentId,
  type ProviderCapabilities,
} from '../../types/canvas';
import {
  buildStarterPrompts,
  computeDisabledMcpServers,
  focusComposerInput,
  registerCenterPaneBridges,
  type ChatCenterPaneProps,
  type ScopedThoughtSummary,
} from './chat-center-helpers';
import { linkMentionedFilesToThought } from './chat-stream-helpers';
import { toast } from 'solid-sonner';
import { api } from '../../lib/api';
import { createAsyncDecisionPreset } from '../../lib/decision-machine';
import { createBuildHereHandoff } from './chat-build-handoff';
import { createChatHandoff } from './chat-center-handoff';
import { planMarkdownFromEvents } from '../../components/agent-stream/living-plan-card';
import { BUILD_INLINE_PROMPT, slashSubmitDecision } from './slash-commands';
import { ChatCenterEmptyState } from './chat-center-empty-state';
import { ChatCenterHeader, type ChatWorkbenchTab } from './chat-center-header';
import { ChatOfflineBanner } from './chat-offline-banner';
import { ChatQueueStrip } from './chat-queue-chips';
import { ChatTodoChecklist } from './chat-todo-checklist';
import { ChatCockpitStrip } from './chat-cockpit-strip';
import { useChatStreamWithQueue } from './chat-queue-stream';
import { HOME_STARTER_PROMPTS } from '../home/home-prompts';
import { ChatComposer } from './chat-composer';
import { ChangeSetCard } from '../home/change-set-card';
import { InteractivePermissionCard, InteractiveQuestionCard } from './interactive-prompt-card';
import { clampThinkingLevelForModel } from './model-picker-data';
import { appliedEventIds } from './build-flow/pending-patches';
import { useChatCenterState } from './use-chat-center-state';
import { useChatPaneActions } from './use-chat-pane-actions';
import { createChatTurnReviewHost } from './chat-turn-review-host';
import { useWorkbenchStore } from '../../stores/workbench-prefs';
import { getComposerPrefsStore } from '../../stores/composer-prefs';
import { useQueuedEdit } from './use-queued-edit';
import { consumeCliDraft, pendingCliDraft } from './open-chat-handler';
import { requestProjectPickerIntent } from '../workspace/project-picker-intent';
import { compactBeforeSendTokens } from './compaction-logic';
import { useSettingsConfigStore } from '../settings/settings-config-store';

export type { ChatCenterPaneProps, ScopedThoughtSummary };

type ChatCenterPaneLocalProps = ChatCenterPaneProps & {
  readonly session?: CanvasACPSession | null;
};

/**
 * Cached lazy component: the module is fetched on the first mount, and every later mount reads the
 * resolved component synchronously, so switching threads renders with no Suspense flash.
 */
function createPreloadable<T, P extends object>(
  loader: () => Promise<T>,
  pick: (mod: T) => (props: P) => JSX.Element,
): (props: P) => JSX.Element {
  let resolved: ((props: P) => JSX.Element) | null = null;
  let pending: Promise<{ readonly default: (props: P) => JSX.Element }> | null = null;
  const load = (): Promise<{ readonly default: (props: P) => JSX.Element }> => {
    if (resolved !== null) {
      return Promise.resolve({ default: resolved });
    }
    if (pending === null) {
      pending = loader().then((mod) => {
        const comp = pick(mod);
        resolved = comp;
        return { default: comp };
      });
    }
    return pending;
  };
  const Lazy = lazy(load);
  return (props: P): JSX.Element => <Dynamic component={resolved ?? Lazy} {...props} />;
}

// The stream console carries the Markdown pipeline (~380 KB), so it is fetched on first render
// instead of with the chats route chunk.
const AgentStreamConsole = createPreloadable(
  () => import('../../components/agent-stream/agent-stream-console'),
  (m) => m.AgentStreamConsole,
);

const NOOP_THINKING = async (_next: string): Promise<void> => {};
const NOOP_AGENT = async (_next: CanvasChatAgentId): Promise<void> => {};
const NOOP_ACCESS = async (_next: CanvasAccessMode): Promise<void> => {};

export function ChatCenterPane(props: ChatCenterPaneLocalProps): JSX.Element {
  const [local] = splitProps(props, [
    'boardId',
    'repoPath',
    'thoughtId',
    'sessionId',
    'session',
    'sessionTitle',
    'archived',
    'compact',
    'homeMode',
    'scopeThoughtIds',
    'scopedThoughtsSummary',
    'parentSessionId',
    'parentSessionTitle',
    'onSelectParent',
    'diffStat',
    'onOpenDiff',
    'initialAgent',
    'initialPrompt',
    'onArchive',
    'onDelete',
    'onRename',
    'onMoveToProject',
    'onAutoTitle',
    'onBoardMutated',
    'onOpenThought',
    'draftToolsConfigJSON',
    'sessionToolsConfigJSON',
    'disabledMcpServers',
    'mcpServers',
    'onEnableMCPServer',
    'onClearDraftTools',
    'onSessionCreated',
    'onSessionUpdated',
    'onStreamingChange',
    'onEventsSnapshot',
    'onLiveUsageSnapshot',
    'onModelsSnapshot',
    'onJumpAnchorReady',
    'onActiveOutlineChange',
    'onInsertMentionReady',
    'onAcceptPlan',
    'onAcceptAndBuild',
    'onFocusMiniCanvas',
    'onInspectDiff',
    'onInspectDelegate',
    'onWorkbenchTab',
  ]);

  const [appState, appActions] = useAppContext();
  const workbench = useWorkbenchStore();
  const state = useChatCenterState({
    sessionId: () => local.sessionId,
    sessionTitle: () => local.sessionTitle,
    repoPath: () => local.repoPath,
    homeMode: () => local.homeMode,
    onDelete: () => local.onDelete,
    onAutoTitle: () => local.onAutoTitle,
    onStreamingChange: () => local.onStreamingChange,
  });

  const turnReview = createChatTurnReviewHost({
    sessionId: () => local.sessionId,
    repoPath: () => local.repoPath,
  });

  let handleThinkingChangeFn: (next: string) => Promise<void> = NOOP_THINKING;
  let handleAgentChangeFn: (next: CanvasChatAgentId) => Promise<void> = NOOP_AGENT;
  let handleAccessModeChangeFn: (next: CanvasAccessMode) => Promise<void> = NOOP_ACCESS;

  const stream = useChatStreamWithQueue({
    state,
    boardId: () => local.boardId,
    repoPath: () => local.repoPath,
    thoughtId: () => local.thoughtId,
    sessionId: () => local.sessionId,
    sessionTitle: () => local.sessionTitle,
    screen: () => appState.screen,
    scopeThoughtIds: () => local.scopeThoughtIds,
    initialAgent: () => local.initialAgent,
    draftToolsConfigJSON: () => local.draftToolsConfigJSON ?? '{}',
    onClearDraftTools: () => local.onClearDraftTools?.(),
    onSessionCreated: (bid, session) => local.onSessionCreated(bid, session),
    onSessionUpdated: () => local.onSessionUpdated,
    onAutoTitle: () => local.onAutoTitle,
    onBoardMutated: () => local.onBoardMutated,
    onEventsSnapshot: () => local.onEventsSnapshot,
    onLiveUsageSnapshot: () => local.onLiveUsageSnapshot,
    onModelsSnapshot: () => local.onModelsSnapshot,
    onThinkingChange: (next) => handleThinkingChangeFn(next),
    onAgentChange: (next) => handleAgentChangeFn(next),
    onAccessModeChange: (next) => handleAccessModeChangeFn(next),
    worktreeNewThread: () => state.worktreeNewThread(),
  });

  // Applied patch event ids, resolved by id or content key, so history reloads keep patch cards marked.
  const appliedPatchEventIds = createMemo(() =>
    appliedEventIds(state.events(), state.appliedPatchIds()),
  );

  const disabledMcpServers = createMemo((): ReadonlySet<string> =>
    computeDisabledMcpServers(
      local.disabledMcpServers,
      local.sessionId,
      local.sessionToolsConfigJSON,
      local.draftToolsConfigJSON,
    ),
  );

  const actions = useChatPaneActions({
    state,
    boardId: () => local.boardId,
    sessionId: () => local.sessionId,
    sessionTitle: () => local.sessionTitle,
    onRename: () => local.onRename,
    onAutoTitle: () => local.onAutoTitle,
    onBoardMutated: () => local.onBoardMutated,
    sendMessage: stream.sendMessage,
    handleSpinDiscuss: stream.handleSpinDiscuss,
    runBuildFlow: () => {},
    // Returns the reload: a rewind awaits it before a resend, and a dropped Promise would race
    // the truncated transcript.
    reloadHistory: (sessionId) =>
      stream.loadHistory(sessionId, { force: true, discardOptimistic: true }),
    onForkSelected: (session) => local.onSessionCreated(session.board_id, session),
    onSessionUpdated: (session) => local.onSessionUpdated?.(session),
    runSlashText: (text) => {
      const decision = slashSubmitDecision(text);
      if (decision.kind !== 'flow' && decision.kind !== 'agent') {
        return false;
      }
      void runSlashDecision(decision, text.trim());
      return true;
    },
  });

  const settingsStore = useSettingsConfigStore();
  const staleCompactTokens = createMemo(() =>
    compactBeforeSendTokens({
      session: local.session ?? null,
      usedTokens: state.liveUsage()?.contextTokens || local.session?.last_context_tokens || 0,
      discovery: state.discovery(),
      config: settingsStore.config(),
      draft: state.draft(),
      threadIdle: !state.sending(),
      hasPendingPrompt:
        state.pendingQuestions().length > 0 || state.pendingPermissions().length > 0,
    }),
  );

  const handleCompactAndSend = async (): Promise<void> => {
    const ok = await actions.handleCompact('');
    if (ok && state.draft().trim() !== '') {
      void actions.sendMessage();
    }
  };

  handleThinkingChangeFn = actions.handleThinkingChange;
  handleAgentChangeFn = actions.handleAgentChange;
  handleAccessModeChangeFn = actions.handleAccessModeChange;

  registerCenterPaneBridges({
    initialPrompt: () => local.initialPrompt,
    getDraft: () => state.draft(),
    setDraft: (next) => state.setDraft(next),
    onInsertMentionReady: () => local.onInsertMentionReady,
  });

  // A CLI open request carries `--draft` options. Consume them once the pane shows its board and
  // thread; empty provider/model values leave the composer's defaults untouched.
  createEffect(() => {
    const draft = pendingCliDraft();
    if (draft === null || local.compact === true) {
      return;
    }
    if (draft.boardId !== '' && local.boardId !== draft.boardId) {
      return;
    }
    if (draft.sessionId !== null && local.sessionId !== draft.sessionId) {
      return;
    }
    consumeCliDraft();
    if (draft.prompt !== '') {
      state.setDraft(draft.prompt);
    }
    if (draft.provider !== '' && isCanvasACPProvider(draft.provider)) {
      state.setProvider(draft.provider);
    }
    if (draft.model !== '') {
      state.setModel(draft.model);
    }
    if (draft.agent !== '' && isCanvasChatAgentId(draft.agent)) {
      state.flags.userTouchedAgent = true;
      state.setAgent(normalizeCanvasChatAgent(draft.agent));
    }
    focusComposerInput();
  });

  const handoff = createChatHandoff({
    getAgent: () => state.agent(),
    setAgent: (next) => state.setAgent(next),
    getSessionId: () => local.sessionId,
    handleAgentChange: (next) => actions.handleAgentChange(next),
    sendMessage: (prompt) => stream.sendMessage(prompt, undefined, true),
    runBuildStep: () => {},
  });

  async function runSlashDecision(
    decision: Parameters<typeof handoff.runSlashDecision>[0],
    text: string,
  ): Promise<void> {
    if (decision.kind === 'agent' && decision.id === 'build' && decision.message === null) {
      handleBuildHere(true);
      return;
    }
    const delivered = await handoff.runSlashDecision(decision, text);
    // A failed or redirected handoff must not swallow the typed turn: put it back.
    if (delivered || text === '' || state.draft() !== '') {
      return;
    }
    state.setDraft(text);
    focusComposerInput();
    toast.message('Handoff did not run — your message is back in the composer');
  }

  const composerPlaceholder = (): string => {
    const mode = state.agent();
    if (mode === 'general') return 'Ask about the project, make a plan or build something...';
    if (mode === 'discuss') return 'Bounce an idea, explore trade-offs...';
    if (mode === 'architect') return 'Describe what to plan...';
    return 'Describe what to build or fix...';
  };

  /** Native capability matrix for the active provider; drives the Ask-mode gate. */
  const accessModeCapabilities = createMemo((): ProviderCapabilities | null => {
    const found = state
      .discovery()
      .find((entry) => entry.provider === state.provider() && entry.enabled);
    return found?.capabilities ?? null;
  });

  const composerPrefs = getComposerPrefsStore();
  const canSteer = (): boolean =>
    accessModeCapabilities()?.active_steering === true || stream.queue.canSteer();
  const editBlockedReason = (): string | null =>
    state.pendingQuestions().length > 0 || state.pendingPermissions().length > 0
      ? 'Answer the pending prompt to edit queued messages'
      : null;
  const queuedEdit = useQueuedEdit({
    sessionId: () => local.sessionId,
    queue: stream.queue,
    draft: state.draft,
    setDraft: state.setDraft,
    attachments: state.attachments,
    setAttachments: state.setAttachments,
    blockedReason: editBlockedReason,
    focusInput: focusComposerInput,
  });

  const promptBusy = (): boolean => state.promptReplyMachine.status() === 'submitting';
  const starterPrompts = (): readonly string[] =>
    local.homeMode === true
      ? HOME_STARTER_PROMPTS
      : buildStarterPrompts(local.scopedThoughtsSummary ?? []);

  const handleSyncToCanvas = (): void => {
    if (state.accessMode() === 'read-only') {
      toast.error('Read-only access prevents publishing');
      return;
    }
    void actions
      .handleSyncToCanvas()
      .then((published) => {
        if (published) local.onFocusMiniCanvas?.();
      })
      .catch((err: unknown) => toast.error(String(err)));
  };

  const buildScope = (): string =>
    JSON.stringify([
      local.scopeThoughtIds,
      state.events().at(-1)?.id,
      planMarkdownFromEvents(state.events()),
    ]);
  const buildHereHandoff = createBuildHereHandoff({
    getScope: buildScope,
    getSessionId: () => local.sessionId,
    getBoardId: () => local.boardId,
    getAgent: () => state.agent(),
    switchAgent: (next) => actions.handleAgentChange(next),
    send: (text, fromComposer) => stream.sendMessage(text, undefined, fromComposer),
    prompt: BUILD_INLINE_PROMPT,
  });

  // Both entry points share one pending request. Never retry a build on reconnect.
  type BuildRequest = {
    readonly destination: 'here' | 'new';
    readonly fromComposer: boolean;
    readonly bid: typeof local.boardId;
    readonly parent: typeof local.sessionId;
    readonly scope: string;
  };
  const buildAction = createAsyncDecisionPreset<BuildRequest, string>({
    id: 'chat-build-handoff',
    autoRetryOnOnline: false,
    run: async ({ destination, fromComposer, bid, parent, scope }, signal) => {
      const current = () =>
        !signal.aborted &&
        parent === local.sessionId &&
        bid === local.boardId &&
        scope === buildScope();
      if (!current()) return 'stale';
      if (destination === 'here') return buildHereHandoff(fromComposer, signal);
      if (!bid) throw new Error('Select a project before starting a new build chat.');
      const planMarkdown = planMarkdownFromEvents(state.events());
      const scopeIds = [...(local.scopeThoughtIds ?? [])];
      const res = await api.canvasChatSpawnBuild({
        board_id: bid,
        scope_thought_ids: scopeIds.length > 0 ? scopeIds : null,
        parent_session_id: local.sessionId ?? undefined,
        plan_markdown: planMarkdown !== '' ? planMarkdown : undefined,
        provider: state.provider(),
        model: state.model() !== '' ? state.model() : undefined,
        thinking_level: state.thinkingLevel(),
        access_mode: state.accessMode(),
        isolation: 'auto',
        auto_start: true,
        thread_kind: 'build',
      });
      if (!res.isOk()) throw res.error;
      if (current()) local.onSessionCreated(bid, res.value.session);
      return 'spawned';
    },
    onTransition: (entry, snap) => {
      if (entry.eventType === '$OK' && snap.context.data === 'stale')
        toast.message('Build canceled because the thread or plan changed.');
      if (entry.eventType === '$OK' && snap.context.data === 'spawned')
        toast.success('Build thread started');
      if (snap.status === 'error') toast.error(snap.context.error ?? 'Build handoff failed');
    },
  });
  const requestBuild = (destination: BuildRequest['destination'], fromComposer: boolean): void => {
    if (buildAction.status() === 'loading' || buildAction.status() === 'revalidating') return;
    buildAction.send({
      type: 'LOAD',
      force: true,
      input: {
        destination,
        fromComposer,
        bid: local.boardId,
        parent: local.sessionId,
        scope: buildScope(),
      },
    });
  };
  const handleBuildHere = (fromComposer = false): void => requestBuild('here', fromComposer);
  const handleBuildInNewChat = (): void => requestBuild('new', false);

  const handleHeaderWorkbenchTab = (tab: ChatWorkbenchTab): void => {
    if (local.onWorkbenchTab !== undefined) {
      local.onWorkbenchTab(tab);
      return;
    }
    if (tab === 'canvas') {
      appActions.setScreen('graph');
      return;
    }
    workbench.openTabForScreen('chats', tab);
  };

  return (
    <div class="flex h-full min-h-0 w-full flex-col overflow-hidden surface-workspace">
      <ChatCenterHeader
        compact={local.compact}
        boardId={local.boardId ?? null}
        sessionId={local.sessionId}
        headerTitle={state.headerTitle()}
        archived={local.archived}
        renaming={state.renaming()}
        renameDraft={state.renameDraft()}
        confirmDelete={state.deleteChatGate.isArmed('delete')}
        liveActive={state.liveStatus().active}
        livePhaseLabel={state.liveStatus().phaseLabel}
        sending={state.sending()}
        turnCount={state.turnCount()}
        threadTokensEst={state.threadTokensEst()}
        scopedThoughtsSummary={local.scopedThoughtsSummary}
        parentSessionId={local.parentSessionId}
        parentSessionTitle={local.parentSessionTitle}
        onSelectParent={local.onSelectParent}
        diffStat={local.diffStat}
        onOpenDiff={local.onOpenDiff}
        onStartRename={actions.startRename}
        onRenameDraftChange={state.setRenameDraft}
        onCommitRename={() => actions.commitRename()}
        onCancelRename={actions.cancelRename}
        onClearConfirmDelete={() => state.deleteChatGate.disarm()}
        onArmConfirmDelete={() => state.deleteChatGate.arm('delete')}
        onDelete={local.onDelete}
        onArchive={local.onArchive}
        onMoveToProject={local.onMoveToProject}
        onCancel={() => void stream.handleCancel()}
        onCopyTranscript={() => void actions.handleCopyTranscript()}
        onRegenerateTitle={() => void actions.handleRegenerateTitle()}
        onOpenThought={local.onOpenThought}
        onOpenCanvas={
          local.onWorkbenchTab !== undefined
            ? () => local.onWorkbenchTab?.('canvas')
            : () => appActions.setScreen('graph')
        }
        onOpenWorkbenchTab={handleHeaderWorkbenchTab}
      />
      <turnReview.Host />
      <actions.RewindHost />
      <Show when={state.loadError() !== null}>
        <p
          role="alert"
          class="shrink-0 border-b border-line bg-danger-bg px-3 py-1.5 text-meta text-danger"
        >
          {state.loadError() ?? ''}
        </p>
      </Show>
      <Show
        when={local.boardId !== null || local.sessionId !== null}
        fallback={
          <div class="flex min-h-0 flex-1 items-center justify-center p-4">
            <p class="max-w-sm text-center text-body text-muted">
              Select a thread on the left or start a new thread to focus a chat here.
            </p>
          </div>
        }
      >
        <div class="relative flex min-h-0 flex-1 flex-col overflow-hidden">
          <Suspense fallback={<div class="min-h-0 flex-1" />}>
            <AgentStreamConsole
              scrollKey={local.sessionId ?? undefined}
              sessionId={local.sessionId ?? undefined}
              boardId={local.boardId ?? null}
              onReviewTurn={turnReview.openReview}
              events={state.events()}
              streaming={state.sending()}
              modelLabel={state.model()}
              provider={state.provider()}
              class="min-h-0 flex-1"
              showTurnRail={local.compact !== true}
              centeredLayout={true}
              onSuggestedAction={actions.handleSuggestedAction}
              onFrameChatAction={(prompt, mode) =>
                actions.handleSuggestedAction(
                  { label: 'MCP App action', prompt, kind: mode === 'draft' ? 'draft' : 'send' },
                  mode,
                )
              }
              onApplyPatch={actions.handleApplyPatch}
              onRefinePatch={actions.handleRefinePatch}
              turnActions={actions.turnActions()}
              appliedPatchIds={appliedPatchEventIds()}
              onJumpAnchorReady={local.onJumpAnchorReady}
              onActiveOutlineChange={local.onActiveOutlineChange}
              actionsDisabled={false}
              chatActionsDisabled={
                state.sending() ||
                actions.busy() ||
                state.starting() ||
                state.allProvidersDisabled() ||
                state.models().length === 0
              }
              disabledMcpServers={disabledMcpServers()}
              emptyState={
                <ChatCenterEmptyState
                  provider={state.provider()}
                  model={state.model()}
                  prompts={starterPrompts()}
                  onPickMode={(mode) => {
                    void actions.handleAgentChange(mode);
                    focusComposerInput();
                  }}
                  onPickPrompt={(prompt) => {
                    state.setDraft(prompt);
                    focusComposerInput();
                  }}
                />
              }
            />
          </Suspense>
          <div class="pointer-events-none absolute inset-x-0 bottom-0 z-20 flex flex-col bg-gradient-to-t from-surface via-surface/85 to-transparent pt-6">
            <Show when={state.allProvidersDisabled()}>
              <p
                role="note"
                class="surface-banner pointer-events-auto mx-auto mb-1 w-full max-w-3xl rounded-control px-2 py-1.5 text-meta text-muted"
              >
                All ACP providers are disabled in Settings â€” enable a provider to start chatting.
              </p>
            </Show>
            <Show
              when={
                !state.allProvidersDisabled() &&
                state.discovery().length > 0 &&
                state.modelsLoaded() &&
                !state.modelsLoading() &&
                state.models().length === 0
              }
            >
              <p
                role="note"
                class="surface-banner pointer-events-auto mx-auto mb-1 w-full max-w-3xl rounded-control px-2 py-1.5 text-meta text-muted"
              >
                No enabled models for {state.provider()} â€” enable models in Settings.
              </p>
            </Show>
            <For each={state.pendingQuestions()}>
              {(question) => (
                <InteractiveQuestionCard
                  question={question}
                  busy={promptBusy()}
                  recommendation={state.questionRecs()[question.id] ?? null}
                  recommending={state.questionRecLoading()[question.id] === true}
                  onSubmit={(formID, answers) => actions.handleReplyQuestion(formID, answers)}
                  onReject={(formID) => actions.handleRejectQuestion(formID)}
                />
              )}
            </For>
            <For each={state.pendingPermissions()}>
              {(permission) => (
                <InteractivePermissionCard
                  permission={permission}
                  busy={promptBusy()}
                  onReply={(requestID, decision) =>
                    actions.handleReplyPermission(requestID, decision)
                  }
                />
              )}
            </For>
            <Show when={local.homeMode === true}>
              <ChangeSetCard />
            </Show>
            <ChatCockpitStrip
              boardId={local.boardId}
              sessionId={local.sessionId}
              events={state.events()}
              appliedPatchIds={state.appliedPatchIds()}
              agent={state.agent()}
              busy={state.sending() || actions.busy()}
              onBuildInNewChat={handleBuildInNewChat}
              onBuildHere={handleBuildHere}
              onSyncToCanvas={handleSyncToCanvas}
              onInspectDelegate={local.onInspectDelegate}
            />
            <ChatTodoChecklist state={state.todos()} />
            <ChatQueueStrip
              queue={stream.queue}
              running={state.sending()}
              editingQueueId={queuedEdit.editingId()}
              editBlockedReason={editBlockedReason()}
              onBeginEdit={(item) => {
                queuedEdit.beginEdit(item);
              }}
              onCancelEdit={() => queuedEdit.cancelEdit()}
            />
            <ChatComposer
              boardId={local.boardId}
              repoPath={local.repoPath ?? null}
              sessionId={local.sessionId}
              mcpServers={local.mcpServers}
              onEnableMCPServer={local.onEnableMCPServer}
              draft={state.draft()}
              onDraftChange={state.setDraft}
              agent={state.agent()}
              onAgentChange={(value) => void actions.handleAgentChange(value)}
              accessMode={state.accessMode()}
              defaultAccessMode={state.defaultAccessMode()}
              onAccessModeChange={(value) => void actions.handleAccessModeChange(value)}
              accessModeCapabilities={accessModeCapabilities()}
              provider={state.provider()}
              onProviderChange={(value) => {
                void actions.handleProviderChange(value);
              }}
              providerOptions={state.providerOptions()}
              providerLocked={state.sending() || actions.busy()}
              model={state.model()}
              onModelChange={(value) => {
                state.setModel(value);
                // A level the new model cannot show falls back to auto.
                const clamped = clampThinkingLevelForModel(
                  state.modelOptions(),
                  value,
                  state.thinkingLevel(),
                );
                if (clamped !== state.thinkingLevel()) {
                  void actions.handleThinkingChange(clamped);
                }
              }}
              modelOptions={state.modelOptions()}
              modelsLoading={state.modelsLoading()}
              thinkingLevel={state.thinkingLevel()}
              onThinkingChange={(value) => void actions.handleThinkingChange(value)}
              thinkingOptions={state.thinkingOptions()}
              sending={state.sending()}
              canSend={state.canSend() && !actions.busy()}
              followUpBehavior={composerPrefs.prefs().followUpBehavior}
              canSteer={canSteer()}
              onSendWithMode={(mode) => void stream.sendMessage(undefined, undefined, true, mode)}
              editingQueued={queuedEdit.editingItem()}
              editingQueuedSaving={queuedEdit.saving()}
              onSaveQueuedEdit={(steerAfter) => void queuedEdit.saveEdit(steerAfter)}
              onCancelQueuedEdit={() => queuedEdit.cancelEdit()}
              onSteerNextQueued={() => {
                if (stream.queue.items().length === 0) {
                  return false;
                }
                void stream.queue.steerNext();
                return true;
              }}
              onEditLatestQueued={() => {
                const item = stream.queue.latestEditable();
                return item !== null && queuedEdit.beginEdit(item);
              }}
              allProvidersDisabled={state.allProvidersDisabled()}
              noModels={state.models().length === 0}
              turnCount={state.turnCount()}
              threadTokensEst={state.threadTokensEst()}
              discussDisabled={
                state.starting() ||
                local.boardId === null ||
                state.allProvidersDisabled() ||
                state.models().length === 0
              }
              onSend={() => void actions.sendMessage()}
              onCancel={() => void stream.handleCancel()}
              onChatCommand={(id, arg) => {
                if (id === 'accept') {
                  if (!planMarkdownFromEvents(state.events())) {
                    toast.message('No plan to approve');
                    return;
                  }
                  void stream.sendMessage(
                    'I approve the plan above. Acknowledge only. Wait for a separate request to build, publish or track it.',
                  );
                } else if (id === 'link-files') {
                  if (state.accessMode() === 'read-only') {
                    toast.error('Read-only access prevents linking files');
                    return;
                  }
                  void linkMentionedFilesToThought(
                    local.thoughtId ?? '',
                    arg,
                    local.onBoardMutated ?? (() => {}),
                  ).catch((err: unknown) => toast.error(String(err)));
                } else if (id === 'canvas' && arg === 'publish') {
                  handleSyncToCanvas();
                } else if (id === 'new-project') {
                  const activeSession = local.sessionId;
                  requestProjectPickerIntent({
                    mode: 'create',
                    projectName: arg,
                    activeChatSessionId: activeSession,
                    moveCurrentChat: activeSession !== null && activeSession !== '',
                  });
                  appActions.setPicker(true);
                } else if (local.onFocusMiniCanvas) {
                  local.onFocusMiniCanvas();
                } else toast.message('Canvas is unavailable in this chat');
              }}
              onSpinDiscuss={(topic) => void stream.handleSpinDiscuss(topic)}
              onRewind={() => {
                actions.beginRewindLatest();
              }}
              onCompact={(instructions) => void actions.handleCompact(instructions)}
              staleCompactTokens={staleCompactTokens()}
              compacting={actions.compacting()}
              onCompactAndSend={() => void handleCompactAndSend()}
              onDismissCompactionPrompt={() => void actions.handleDismissCompactionPrompt()}
              onCopyTranscript={() => void actions.handleCopyTranscript()}
              onCommitRename={(title) => actions.commitRename(title)}
              onBuildFlow={() => {}}
              onSlashSubmit={(decision, text) => void runSlashDecision(decision, text)}
              showWorktreeToggle={
                state.turnCount() === 0 && local.homeMode !== true && (local.repoPath ?? '') !== ''
              }
              worktreeNewThread={state.worktreeNewThread()}
              onWorktreeNewThreadChange={(value) => state.setWorktreeNewThread(value)}
              onFlowCommand={() => {}}
              placeholder={composerPlaceholder()}
              attachments={state.attachments()}
              onAddAttachments={(items) => state.setAttachments((prev) => [...prev, ...items])}
              onRemoveAttachment={(id) =>
                state.setAttachments((prev) => prev.filter((item) => item.id !== id))
              }
            />
            <ChatOfflineBanner
              discovery={state.discovery()}
              provider={state.provider()}
              onOpenProviderSettings={() => appActions.openSettings('provider')}
            />
          </div>
        </div>
      </Show>
    </div>
  );
}
