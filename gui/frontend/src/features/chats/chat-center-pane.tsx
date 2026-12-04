import { createEffect, createMemo, For, Show, splitProps, untrack, type JSX } from 'solid-js';
import { toast } from 'solid-sonner';
import { AgentStreamConsole } from '../../components/agent-stream/agent-stream-console';
import { useAppContext } from '../../context/app-context';
import { api } from '../../lib/api';
import {
  CANVAS_CHAT_AGENTS,
  type CanvasAccessMode,
  type CanvasChatAgentId,
} from '../../types/canvas';
import {
  buildStarterPrompts,
  computeDisabledMcpServers,
  focusComposerInput,
  type ChatCenterPaneProps,
  type ScopedThoughtSummary,
} from './chat-center-helpers';
import { ChatCenterEmptyState } from './chat-center-empty-state';
import { ChatCenterHeader } from './chat-center-header';
import { ChatOfflineBanner } from './chat-offline-banner';
import { ChatQueueStrip } from './chat-queue-chips';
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
import {
  buildFlowForSlashId,
  slashSubmitDecision,
  type SlashSubmitDecision,
} from './slash-commands';
import { useChatCenterState } from './use-chat-center-state';
import { useChatPaneActions } from './use-chat-pane-actions';
import { createChatTurnReviewHost } from './chat-turn-review-host';

export type { ChatCenterPaneProps, ScopedThoughtSummary };

const NOOP_THINKING = async (_next: string): Promise<void> => {};
const NOOP_AGENT = async (_next: CanvasChatAgentId): Promise<void> => {};
const NOOP_ACCESS = async (_next: CanvasAccessMode): Promise<void> => {};
const NOOP_ACCEPT_PLAN = async (): Promise<void> => {};
const agentLabel = (id: CanvasChatAgentId): string =>
  CANVAS_CHAT_AGENTS.find((entry) => entry.id === id)?.label ?? id;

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
  ]);

  const [, appActions] = useAppContext();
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
      return agent === 'architect' || agent === 'dispatch' || threadWroteCanvas(state.events());
    },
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

  createEffect(() => {
    const prompt = (local.initialPrompt ?? '').trim();
    if (prompt !== '' && untrack(() => state.draft().trim()) === '') {
      state.setDraft(prompt);
    }
  });

  /** User-initiated handoff (slash command): same as picking the agent in the picker. */
  const switchAgent = async (next: CanvasChatAgentId): Promise<void> => {
    if (state.agent() === next) {
      return;
    }
    await actions.handleAgentChange(next);
    toast.message(`${agentLabel(next)} agent takes over`, {
      description: 'Handed over for this step',
    });
  };

  /** Automatic handoff on stage change or agent directive; does not count as a manual pick. */
  const autoHandoff = async (next: CanvasChatAgentId, description: string): Promise<void> => {
    state.setAgent(next);
    toast.message(`${agentLabel(next)} agent takes over`, { description });
    const sid = local.sessionId;
    if (sid === null) return;
    const res = await api.canvasChatSetAgent(sid, next);
    if (!res.isOk()) toast.error(`Agent update failed: ${res.error.message}`);
  };

  async function runSlashDecision(decision: SlashSubmitDecision, text: string): Promise<void> {
    if (decision.kind === 'flow') {
      if (decision.agent !== null) {
        await switchAgent(decision.agent);
      }
      const name = buildFlowForSlashId(decision.id);
      if (name !== null) {
        runStep({ name, target: null });
      }
      return;
    }
    if (decision.kind === 'agent') {
      await switchAgent(decision.agent);
      if (decision.message !== null) {
        await stream.sendMessage(decision.message);
      }
      return;
    }
    if (text !== '') {
      await stream.sendMessage(text);
    }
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

  const promptBusy = (): boolean => state.promptReplyMachine.status() === 'submitting';
  const starterPrompts = (): readonly string[] =>
    local.homeMode === true
      ? HOME_STARTER_PROMPTS
      : buildStarterPrompts(local.scopedThoughtsSummary ?? []);

  return (
    <div class="flex h-full min-h-0 w-full flex-col overflow-hidden surface-workspace">
      <ChatCenterHeader
        compact={local.compact}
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
