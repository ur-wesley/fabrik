/* oxlint-disable eslint/max-lines -- ChatCenterPane composes the thread header, stream console, cockpit strip and composer in one place; splitting would scatter one tightly coupled layout. */
import {
  createEffect,
  createMemo,
  For,
  Show,
  Suspense,
  lazy,
  splitProps,
  untrack,
  type JSX,
} from 'solid-js';
import { Dynamic } from 'solid-js/web';
import { useAppContext } from '../../context/app-context';
import {
  type CanvasAccessMode,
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
import { createChatHandoff } from './chat-center-handoff';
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
import { appliedEventIds, collectLatestPendingPatches } from './build-flow/pending-patches';
import { useChatFlow } from './build-flow/use-chat-flow';
import { ChatFlowBars } from './build-flow/chat-flow-bars';
import { BUILD_STAGE_LABEL } from './build-flow/build-flow-model';
import { STAGE_PLACEHOLDER, turnEnded, useStageAgent } from './build-flow/stage-agent';
import { useAgentHandoff } from './build-flow/agent-handoff';
import { threadWroteCanvas, useAutoAnchor } from './build-flow/auto-anchor';
import { slashSubmitDecision } from './slash-commands';
import { useChatCenterState } from './use-chat-center-state';
import { useChatPaneActions } from './use-chat-pane-actions';
import { createChatTurnReviewHost } from './chat-turn-review-host';
import { useWorkbenchStore } from '../../stores/workbench-prefs';

export type { ChatCenterPaneProps, ScopedThoughtSummary };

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
const NOOP_ACCEPT_PLAN = async (): Promise<void> => {};

export function ChatCenterPane(props: ChatCenterPaneProps): JSX.Element {
  const [local] = splitProps(props, [
    'boardId',
    'repoPath',
    'thoughtId',
    'sessionId',
    'sessionTitle',
    'archived',
    'compact',
    'homeMode',
    'scopeThoughtIds',
    'scopedThoughtsSummary',
    'initialAgent',
    'initialPrompt',
    'onArchive',
    'onDelete',
    'onRename',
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
  let handleAcceptPlanFn: () => Promise<void> = NOOP_ACCEPT_PLAN;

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

  const chatFlow = useChatFlow({
    boardId: () => local.boardId,
    sessionId: () => local.sessionId,
    repoPath: () => local.repoPath ?? null,
    sending: () => state.sending(),
    pendingPatchCount: () =>
      collectLatestPendingPatches(state.events(), state.appliedPatchIds()).length,
    appActions,
    sendPrompt: (prompt) => {
      void stream.sendMessage(prompt);
    },
    acceptPlan: () => handleAcceptPlanFn(),
    switchAgent: (agent) => switchAgent(agent),
    compact: () => local.compact === true,
    intent: () => {
      if (state.turnCount() === 0) {
        return false;
      }
      const agent = state.agent();
      return (
        agent === 'architect' ||
        agent === 'dispatch' ||
        agent === 'build' ||
        threadWroteCanvas(state.events())
      );
    },
    chatProvider: () => state.provider(),
    chatModel: () => state.model(),
  });
  const { flow, view, runStep } = chatFlow;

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
    runBuildFlow: runStep,
    reloadHistory: (sessionId) => void stream.loadHistory(sessionId),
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

  handleThinkingChangeFn = actions.handleThinkingChange;
  handleAgentChangeFn = actions.handleAgentChange;
  handleAccessModeChangeFn = actions.handleAccessModeChange;
  handleAcceptPlanFn = actions.handleAcceptPlan;

  registerCenterPaneBridges({
    initialPrompt: () => local.initialPrompt,
    getDraft: () => state.draft(),
    setDraft: (next) => state.setDraft(next),
    onInsertMentionReady: () => local.onInsertMentionReady,
  });

  const handoff = createChatHandoff({
    getAgent: () => state.agent(),
    setAgent: (next) => state.setAgent(next),
    getSessionId: () => local.sessionId,
    handleAgentChange: (next) => actions.handleAgentChange(next),
    sendMessage: (prompt) => stream.sendMessage(prompt),
    runBuildStep: (name) => runStep({ name, target: null }),
  });
  const switchAgent = handoff.switchAgent;
  const autoHandoff = handoff.autoHandoff;

  async function runSlashDecision(
    decision: Parameters<typeof handoff.runSlashDecision>[0],
    text: string,
  ): Promise<void> {
    return handoff.runSlashDecision(decision, text);
  }

  useAutoAnchor({
    sessionId: () => local.sessionId,
    boardId: () => local.boardId,
    needsRoot: () => flow.state().rootId === null || flow.state().stage === 'done',
    anchorSince: () => {
      const s = flow.state();
      // After Ship & archive, only cards created after the shipped root's archive time are candidates.
      if (s.stage !== 'done') {
        return null;
      }
      return s.subtree[0]?.archived_at || null;
    },
    events: () => state.events(),
    sending: () => state.sending(),
    loading: () => flow.loading(),
    onAnchored: () => flow.refresh(),
  });

  useStageAgent({
    sessionId: () => local.sessionId,
    stage: () => view().current ?? 'done',
    loading: () => flow.loading(),
    sending: () => state.sending(),
    agent: () => state.agent(),
    handoff: (next, stage) => void autoHandoff(next, `${BUILD_STAGE_LABEL[stage]} stage`),
  });

  useAgentHandoff({
    sessionId: () => local.sessionId,
    sending: () => state.sending(),
    events: () => state.events(),
    agent: () => state.agent(),
    handoff: (next, reason) => void autoHandoff(next, reason ?? 'Direction set automatically'),
  });

  // Re-read the build flow when an agent turn ends, so board changes show even if an event was missed.
  let wasSending = false;
  createEffect(() => {
    const sending = state.sending();
    if (turnEnded(wasSending, sending)) {
      untrack(() => flow.refresh());
    }
    wasSending = sending;
  });

  const composerPlaceholder = (): string =>
    local.sessionId === null ? STAGE_PLACEHOLDER.shape : STAGE_PLACEHOLDER[flow.state().stage];

  /** Native capability matrix for the active provider; drives the Ask-mode gate. */
  const accessModeCapabilities = createMemo((): ProviderCapabilities | null => {
    const found = state
      .discovery()
      .find((entry) => entry.provider === state.provider() && entry.enabled);
    return found?.capabilities ?? null;
  });

  const promptBusy = (): boolean => state.promptReplyMachine.status() === 'submitting';
  const starterPrompts = (): readonly string[] =>
    local.homeMode === true
      ? HOME_STARTER_PROMPTS
      : buildStarterPrompts(local.scopedThoughtsSummary ?? []);

  const handleCockpitAcceptPlan = (): void => {
    if (local.onAcceptPlan !== undefined) {
      void local.onAcceptPlan();
      return;
    }
    void actions.handleAcceptPlan();
  };

  const handleCockpitAcceptAndBuild = (): void => {
    if (local.onAcceptAndBuild !== undefined) {
      void local.onAcceptAndBuild();
      return;
    }
    void actions
      .handleAcceptPlan()
      .then(() => {
        runStep({ name: 'build_subtree', target: null });
      })
      .catch(() => {
        /* toast already surfaced by handleAcceptPlan */
      });
  };

  const handleHeaderWorkbenchTab = (tab: ChatWorkbenchTab): void => {
    if (local.onWorkbenchTab !== undefined) {
      local.onWorkbenchTab(tab);
      return;
    }
    if (tab === 'diff' || tab === 'terminal') {
      workbench.openTabForScreen('tracker', tab);
      appActions.setScreen('tracker');
    }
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
        onStartRename={actions.startRename}
        onRenameDraftChange={state.setRenameDraft}
        onCommitRename={() => actions.commitRename()}
        onCancelRename={actions.cancelRename}
        onClearConfirmDelete={() => state.deleteChatGate.disarm()}
        onArmConfirmDelete={() => state.deleteChatGate.arm('delete')}
        onDelete={local.onDelete}
        onArchive={local.onArchive}
        onCancel={() => void stream.handleCancel()}
        onCopyTranscript={() => void actions.handleCopyTranscript()}
        onRegenerateTitle={() => void actions.handleRegenerateTitle()}
        onOpenThought={local.onOpenThought}
        flowSuggest={chatFlow.tier() === 'suggest'}
        flowBarShown={chatFlow.tier() === 'full' || chatFlow.tier() === 'done'}
        onStartFlow={chatFlow.startFlow}
        onDismissFlowSuggest={chatFlow.dismissSuggest}
        onToggleFlowBar={chatFlow.toggleBar}
        onOpenCanvas={
          local.onWorkbenchTab !== undefined
            ? () => local.onWorkbenchTab?.('canvas')
            : () => appActions.setScreen('graph')
        }
        onOpenBuilds={
          local.onWorkbenchTab !== undefined
            ? () => local.onWorkbenchTab?.('builds')
            : () => appActions.setScreen('tracker')
        }
        onOpenWorkbenchTab={handleHeaderWorkbenchTab}
      />
      <ChatFlowBars chatFlow={chatFlow} busy={state.sending() || actions.acceptingPlan()} />
      <turnReview.Host />
      {actions.RewindHost()}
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
              onReviewTurn={turnReview.openReview}
              events={state.events()}
              streaming={state.sending()}
              modelLabel={state.model()}
              provider={state.provider()}
              class="min-h-0 flex-1"
              showTurnRail={local.compact !== true}
              centeredLayout={true}
              onSuggestedAction={actions.handleSuggestedAction}
              onWidgetChatAction={(prompt, mode) =>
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
                All ACP providers are disabled in Settings — enable a provider to start chatting.
              </p>
            </Show>
            <Show
              when={
                !state.allProvidersDisabled() &&
                state.discovery().length > 0 &&
                state.models().length === 0
              }
            >
              <p
                role="note"
                class="surface-banner pointer-events-auto mx-auto mb-1 w-full max-w-3xl rounded-control px-2 py-1.5 text-meta text-muted"
              >
                No enabled models for {state.provider()} — enable models in Settings.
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
              busy={state.sending() || actions.busy()}
              onAcceptPlan={handleCockpitAcceptPlan}
              onAcceptAndBuild={handleCockpitAcceptAndBuild}
              onFocusMiniCanvas={local.onFocusMiniCanvas}
              onInspectDiff={local.onInspectDiff}
              onInspectDelegate={local.onInspectDelegate}
            />
            <ChatTodoChecklist state={state.todos()} />
            <ChatQueueStrip queue={stream.queue} running={state.sending()} />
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
              onAccessModeChange={(value) => void actions.handleAccessModeChange(value)}
              accessModeCapabilities={accessModeCapabilities()}
              provider={state.provider()}
              onProviderChange={(value) => {
                void actions.handleProviderChange(value);
              }}
              providerOptions={state.providerOptions()}
              providerLocked={state.sending()}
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
              thinkingLevel={state.thinkingLevel()}
              onThinkingChange={(value) => void actions.handleThinkingChange(value)}
              thinkingOptions={state.thinkingOptions()}
              sending={state.sending()}
              canSend={state.canSend() && !actions.busy()}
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
              onSpinDiscuss={(topic) => void stream.handleSpinDiscuss(topic)}
              onCopyTranscript={() => void actions.handleCopyTranscript()}
              onCommitRename={(title) => actions.commitRename(title)}
              onBuildFlow={(name) => runStep({ name, target: null })}
              onSlashSubmit={(decision, text) => void runSlashDecision(decision, text)}
              onFlowCommand={chatFlow.onFlowCommand}
              placeholder={composerPlaceholder()}
              attachments={state.attachments()}
              onAddAttachments={(items) => state.setAttachments((prev) => [...prev, ...items])}
              onRemoveAttachment={(id) =>
                state.setAttachments((prev) => prev.filter((item) => item.id !== id))
              }
            />
            <ChatOfflineBanner
              discovery={state.discovery()}
              onOpenProviderSettings={() => appActions.openSettings('provider')}
            />
          </div>
        </div>
      </Show>
    </div>
  );
}
