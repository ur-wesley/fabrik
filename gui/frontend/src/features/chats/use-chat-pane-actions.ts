import { livingPlanFromMarkdownBody } from '../../components/agent-stream/living-plan-card';
import { createSignal } from 'solid-js';
import { toast } from 'solid-sonner';
import { useAppContext } from '../../context/app-context';
import { api } from '../../lib/api';
import { parseEntityId } from '../../lib/entity-links';
import { invalidateChatHistoryQueries } from '../../lib/queries';
import {
  normalizeCanvasAccessMode,
  type CanvasAccessMode,
  type CanvasACPSession,
  type CanvasChatAgentId,
  type CanvasSuggestedAction,
} from '../../types/canvas';
import { focusComposerInput, normalizeThinkingLevel } from './chat-center-helpers';
import {
  buildFlowActionFromSuggested,
  type BuildFlowAction,
} from './build-flow/build-flow-actions';
import { sanitizeAutoTitle } from './chats-types';
import { anchorThread } from './build-flow/anchor-thread';
import {
  addAppliedPatchId,
  appliedKeysForPatch,
  collectLatestPendingPatches,
  patchContentKey,
  pickPlanRoot,
} from './build-flow/pending-patches';
import type { ChatAttachment } from '../../lib/chat-attachments';
import type { ChatCenterStateStore } from './use-chat-center-state';
import { createRewindActions } from './chat-rewind-actions';
import { createProviderSwitchActions } from './chat-provider-switch';

type ApplyOutcome =
  | { readonly ok: true; readonly createdId: string }
  | { readonly ok: false; readonly error: string };

export interface UseChatPaneActionsOptions {
  readonly state: ChatCenterStateStore;
  readonly boardId: () => string | null;
  readonly sessionId: () => string | null;
  readonly sessionTitle: () => string | null | undefined;
  readonly onRename: () => ((sessionId: string, title: string) => void | Promise<void>) | undefined;
  readonly onAutoTitle: () => ((sessionId: string, title: string) => void) | undefined;
  readonly onBoardMutated: () => (() => void) | undefined;
  readonly sendMessage: (
    overrideText?: string,
    overrideAttachments?: readonly ChatAttachment[],
  ) => Promise<void>;
  readonly handleSpinDiscuss: (topic?: string) => Promise<void>;
  readonly runBuildFlow?: (action: BuildFlowAction) => void;
  /** Routes a slash prompt (`/plan x`, `/discuss`) through the agent handoff; true when handled. */
  readonly runSlashText?: (text: string) => boolean;
  /** Reload a thread after a rewind, the way a finished turn reloads it. */
  readonly reloadHistory?: (sessionId: string) => Promise<void> | void;
  /** Select the thread a fork created. */
  readonly onForkSelected?: (session: CanvasACPSession) => void;
  readonly onSessionUpdated?: (session: CanvasACPSession) => void;
}

/**
 * Thread rename, patch application, model/agent/thinking/access mutations, and prompt replies.
 */
export function useChatPaneActions(opts: UseChatPaneActionsOptions) {
  const { state } = opts;
  const [, appActions] = useAppContext();

  const startRename = (): void => {
    if (opts.sessionId() === null) {
      return;
    }
    state.setRenameDraft(state.headerTitle());
    state.setRenaming(true);
  };

  const cancelRename = (): void => {
    state.setRenaming(false);
    state.setRenameDraft('');
  };

  const commitRename = (override?: string): void => {
    const target = opts.sessionId();
    const title = (override ?? state.renameDraft()).trim();
    state.setRenaming(false);
    state.setRenameDraft('');
    if (target !== null && title !== '') {
      void opts.onRename()?.(target, title);
    }
  };

  const [acceptingPlan, setAcceptingPlan] = createSignal(false);
  let acceptInFlight = false;

  /**
   * Applies one patch. `sid` is the session the patch belongs to: the applied id is recorded under
   * it, and the live signal is touched only while that session is still the one on screen.
   */
  const applyOne = async (
    boardId: string,
    rawPatchJSON: string,
    eventId: string,
    { quiet, sid }: { readonly quiet: boolean; readonly sid: string | null },
  ): Promise<ApplyOutcome> => {
    if (state.accessMode() === 'read-only')
      return { ok: false, error: 'Read-only access prevents publishing' };
    let createdId: string;
    try {
      const res = await api.canvasThinkApplyEvent(boardId, rawPatchJSON);
      if (!res.isOk()) {
        return { ok: false, error: res.error.message };
      }
      createdId = res.value.trim();
    } catch (error) {
      return { ok: false, error: error instanceof Error ? error.message : String(error) };
    }
    if (sid !== null) {
      addAppliedPatchId(sid, eventId, rawPatchJSON);
    }
    if (sid === null || opts.sessionId() === sid) {
      const keys = appliedKeysForPatch(eventId, rawPatchJSON);
      state.setAppliedPatchIds((prev) => {
        const next = new Set(prev);
        for (const key of keys) {
          next.add(key);
        }
        return next;
      });
    }
    // A quiet apply (plan accept) notifies once at the end of the accept instead of per patch.
    if (!quiet) {
      window.dispatchEvent(new CustomEvent('fabrik:graph-changed'));
      opts.onBoardMutated()?.();
      const jumpRef = createdId !== '' ? parseEntityId(createdId) : null;
      toast.success('Applied to Canvas', {
        action:
          jumpRef !== null
            ? { label: 'Jump', onClick: () => void appActions.openEntity(jumpRef) }
            : undefined,
      });
    }
    return { ok: true, createdId };
  };

  const handleApplyPatch = async (
    rawPatchJSON: string,
    eventId: string,
  ): Promise<string | null> => {
    const bid = opts.boardId();
    if (bid === null || bid === '') {
      toast.error('No board selected');
      return null;
    }
    const outcome = await applyOne(bid, rawPatchJSON, eventId, {
      quiet: false,
      sid: opts.sessionId(),
    });
    if (!outcome.ok) {
      toast.error(`Apply patch failed: ${outcome.error}`);
      return null;
    }
    return outcome.createdId !== '' ? outcome.createdId : null;
  };

  /** Publish only on explicit request. Focus Canvas only after the whole publish succeeds. */
  const handleSyncToCanvas = async (): Promise<boolean> => {
    if (acceptInFlight) {
      return false;
    }
    const bid = opts.boardId();
    if (bid === null || bid === '') {
      toast.error('No board selected');
      return false;
    }
    const sid = opts.sessionId();
    const events = state.events();
    const latest = events.findLast(
      (event) =>
        event.kind === 'patch' ||
        (event.kind === 'text' &&
          event.role !== 'user' &&
          event.label !== 'You' &&
          livingPlanFromMarkdownBody(event.body) !== null),
    );
    const pending = [...collectLatestPendingPatches(events, state.appliedPatchIds())];
    if (latest?.kind === 'text') {
      const body = latest.body.trim();
      const plan = livingPlanFromMarkdownBody(body);
      const rawPatchJSON = JSON.stringify({
        op: 'create',
        payload: { kind: 'spec', title: plan?.title, body },
      });
      const key = patchContentKey(rawPatchJSON);
      pending.length = 0;
      if (plan && !state.appliedPatchIds().has(key)) pending.push({ eventId: key, rawPatchJSON });
    }
    if (pending.length === 0) {
      toast.message('No pending changes to publish');
      return false;
    }
    // Once the user switches threads, stop quietly: the rest of the plan belongs to the old thread.
    const isCurrent = (): boolean => opts.sessionId() === sid && opts.boardId() === bid;
    acceptInFlight = true;
    setAcceptingPlan(true);
    try {
      const created: string[] = [];
      for (const [index, patch] of pending.entries()) {
        if (!isCurrent()) {
          return false;
        }
        const outcome = await applyOne(bid, patch.rawPatchJSON, patch.eventId, {
          quiet: true,
          sid,
        });
        if (!outcome.ok) {
          if (isCurrent()) {
            toast.error(`Published ${index} of ${pending.length} changes: ${outcome.error}`);
          }
          return false;
        }
        if (outcome.createdId !== '') {
          created.push(outcome.createdId);
        }
      }
      if (!isCurrent()) {
        return false;
      }
      toast.success(`Published to Canvas (${pending.length} changes)`);
      const thoughts = await api.canvasListThoughts(bid);
      if (!isCurrent()) {
        return false;
      }
      const rootId = pickPlanRoot(created, thoughts.isOk() ? thoughts.value : []);
      if (sid !== null && rootId !== null) {
        await anchorThread(sid, rootId, isCurrent);
      }
      return isCurrent();
    } finally {
      acceptInFlight = false;
      setAcceptingPlan(false);
      window.dispatchEvent(new CustomEvent('fabrik:graph-changed'));
      opts.onBoardMutated()?.();
    }
  };

  const [compacting, setCompacting] = createSignal(false);

  /** Compacts the active thread's context; empty instructions use the provider defaults. */
  const handleCompact = async (instructions = ''): Promise<boolean> => {
    const sid = opts.sessionId();
    if (sid === null || sid === '' || state.sending() || compacting()) {
      return false;
    }
    setCompacting(true);
    try {
      const clean = instructions.trim();
      const res =
        clean === ''
          ? await api.canvasChatCompact(sid)
          : await api.canvasChatCompactWithInstructions(sid, clean);
      if (!res.isOk()) {
        toast.error(`Compact failed: ${res.error.message}`);
        return false;
      }
      opts.onSessionUpdated?.(res.value);
      invalidateChatHistoryQueries(sid);
      if (opts.sessionId() === sid) {
        state.setLiveUsage(null);
        await opts.reloadHistory?.(sid);
      }
      toast.success('Context compacted');
      return true;
    } catch (error) {
      toast.error(`Compact failed: ${error instanceof Error ? error.message : String(error)}`);
      return false;
    } finally {
      setCompacting(false);
    }
  };

  const handleDismissCompactionPrompt = async (): Promise<void> => {
    const sid = opts.sessionId();
    if (sid === null || sid === '') {
      return;
    }
    try {
      const res = await api.canvasChatDismissCompactionPrompt(sid, true);
      if (!res.isOk()) {
        toast.error(`Dismiss failed: ${res.error.message}`);
        return;
      }
      opts.onSessionUpdated?.(res.value);
    } catch (error) {
      toast.error(`Dismiss failed: ${error instanceof Error ? error.message : String(error)}`);
    }
  };

  const handleRefinePatch = (prompt: string): void => {
    state.setDraft(prompt);
    focusComposerInput();
  };

  const handleThinkingChange = async (next: string): Promise<void> => {
    const level = normalizeThinkingLevel(next);
    state.setThinkingLevel(level);
    const target = opts.sessionId();
    if (target === null) {
      return;
    }
    const res = await api.canvasChatSetThinking(target, level);
    if (!res.isOk()) {
      toast.error(`Thinking update failed: ${res.error.message}`);
    }
  };

  const handleAgentChange = async (next: CanvasChatAgentId): Promise<void> => {
    state.flags.userTouchedAgent = true;
    const previous = state.agent();
    state.setAgent(next);
    const target = opts.sessionId();
    if (target === null) {
      return;
    }
    const res = await api.canvasChatSetAgent(target, next);
    if (!res.isOk()) {
      if (opts.sessionId() === target && state.agent() === next) state.setAgent(previous);
      toast.error(`Agent update failed: ${res.error.message}`);
    }
  };

  const handleAccessModeChange = async (next: CanvasAccessMode): Promise<void> => {
    const normalized = normalizeCanvasAccessMode(next);
    const previous = state.accessMode();
    state.flags.userTouchedAccess = true;
    state.setAccessMode(normalized);
    const target = opts.sessionId();
    if (target === null) {
      return;
    }
    const res = await api.canvasChatSetAccessMode(target, normalized);
    if (!res.isOk()) {
      if (opts.sessionId() === target && state.accessMode() === normalized)
        state.setAccessMode(previous);
      toast.error(`Access mode update failed: ${res.error.message}`);
    }
  };

  const handleRegenerateTitle = async (): Promise<void> => {
    const target = opts.sessionId();
    if (target === null) {
      toast.message('No thread selected');
      return;
    }
    const current = (opts.sessionTitle() ?? '').trim();
    const res = await api.canvasChatGenerateTitle(target, '', current);
    if (!res.isOk()) {
      toast.error(`Title refresh failed: ${res.error.message}`);
      return;
    }
    const fresh = sanitizeAutoTitle(res.value ?? '');
    if (fresh === '') {
      state.autoTitleMachine.send({ type: 'START', sessionId: target, baseline: current });
      toast.message('Refining title — check back in a few seconds');
      return;
    }
    opts.onAutoTitle()?.(target, fresh);
    toast.success('Title refined');
  };

  const handleSuggestedAction = (action: CanvasSuggestedAction, mode: 'send' | 'draft'): void => {
    const flow = buildFlowActionFromSuggested(action);
    if (flow !== null) {
      opts.runBuildFlow?.(flow);
      return;
    }
    const prompt = action.prompt.trim();
    if (prompt === '') {
      return;
    }
    if (mode === 'draft') {
      state.setDraft(prompt);
      focusComposerInput();
      return;
    }
    if (prompt === '/tangent') {
      void opts.handleSpinDiscuss();
      return;
    }
    if (prompt.startsWith('/') && opts.runSlashText?.(prompt) === true) {
      return;
    }
    void opts.sendMessage(prompt);
  };

  const handleReplyQuestion = (formID: string, answers: Record<string, unknown>): void => {
    const id = opts.sessionId();
    if (id !== null) {
      state.promptReplyMachine.send({
        type: 'SUBMIT',
        action: { kind: 'question_reply', sessionId: id, promptId: formID, answers },
      });
    }
  };

  const handleRejectQuestion = (formID: string): void => {
    const id = opts.sessionId();
    if (id !== null) {
      state.promptReplyMachine.send({
        type: 'SUBMIT',
        action: { kind: 'question_reject', sessionId: id, promptId: formID },
      });
    }
  };

  const handleReplyPermission = (
    requestID: string,
    decision: 'once' | 'always' | 'reject',
  ): void => {
    const id = opts.sessionId();
    if (id !== null) {
      state.promptReplyMachine.send({
        type: 'SUBMIT',
        action: { kind: 'permission_reply', sessionId: id, promptId: requestID, decision },
      });
    }
  };

  const handleCopyTranscript = async (): Promise<void> => {
    const lines = state
      .events()
      .filter((entry) => entry.body.trim() !== '')
      .map((entry) => `[${entry.label}]\n${entry.body}`);
    if (lines.length === 0) {
      toast.message('Nothing to copy yet');
      return;
    }
    const text = lines.join('\n\n');
    try {
      await navigator.clipboard.writeText(text);
    } catch {
      const area = document.createElement('textarea');
      area.value = text;
      document.body.appendChild(area);
      area.select();
      document.execCommand('copy');
      area.remove();
    }
    toast.success('Transcript copied');
  };

  const rewind = createRewindActions({
    state,
    sessionId: opts.sessionId,
    sendMessage: opts.sendMessage,
    reloadHistory: opts.reloadHistory,
    onForkSelected: opts.onForkSelected,
    onSessionUpdated: opts.onSessionUpdated,
  });
  const providerSwitch = createProviderSwitchActions({
    state,
    sessionId: opts.sessionId,
    reloadHistory: opts.reloadHistory,
    onSessionUpdated: opts.onSessionUpdated,
  });

  return {
    startRename,
    cancelRename,
    commitRename,
    handleApplyPatch,
    handleSyncToCanvas,
    acceptingPlan,
    compacting,
    handleCompact,
    handleDismissCompactionPrompt,
    handleRefinePatch,
    handleThinkingChange,
    handleAgentChange,
    handleAccessModeChange,
    handleRegenerateTitle,
    handleSuggestedAction,
    handleReplyQuestion,
    handleRejectQuestion,
    handleReplyPermission,
    handleCopyTranscript,
    ...rewind,
    RewindHost: rewind.Host,
    // A provider switch rewrites the whole thread: the chat stays locked while it runs.
    handleProviderChange: (value: string): Promise<CanvasACPSession | null> =>
      rewind.track(() => providerSwitch.handleProviderChange(value)),
  };
}
