/* oxlint-disable eslint/max-lines -- Stream orchestrator owns session startup, history, live patches and queue handoffs in one lifecycle. */
import { createEffect, on, onCleanup, onMount, untrack } from 'solid-js';
import { toast } from 'solid-sonner';
import { Events } from '@wailsio/runtime';
import { subscribeCanvasChatSession } from '../../ai/client';
import { api } from '../../lib/api';
import { invalidateTurnChanges } from '../../components/agent-stream/turn-changes-cache';
import { invalidateSessionArtifacts } from '../../components/agent-stream/turn-artifacts-cache';
import {
  fetchCanvasChatHistoryResult,
  invalidateCanvasACPQueries,
  invalidateChatHistoryQueries,
} from '../../lib/queries';
import { onPaletteCommand } from '../../lib/palette-events';
import { CANVAS_ACP_CONFIG_CHANGED_EVENT, type CanvasACPDiscovery } from '../../types/canvas';
import {
  CANVAS_EVENT_CHAT_COMPACTED,
  CANVAS_EVENT_CHAT_HISTORY_CHANGED,
} from '../../types/canvas/events';
import { isPlainRecord, recordString } from '../../lib/record-utils';
import { subscribeEnvResync } from './chat-resync';
import {
  createBusySendQueueing,
  createComposerQueueing,
  reportSendFailure,
} from './chat-busy-send';
import { thinkingForCard } from './chat-center-helpers';
import {
  acceptBufferedPatches,
  applySessionMetadataToState,
  hasErrorSinceLastUser,
  historyStreamEvents,
  interruptOrRecoverIdleSession,
  makeInlineErrorEvent,
  mergeOptimisticUserEvents,
  replayAndDrainActiveTurn,
  reportBoardMutation,
  showRejectedSend,
  type BufferedLivePatch,
} from './chat-stream-helpers';
import { deriveChatTitle } from './chats-types';
import { createChatAcpCatalog } from './use-chat-acp-catalog';
import { createTurnGuard } from './chat-turn-guard';
import { finishTodos, todosFromHistory } from './chat-todos';
import { createLiveStreamIngestor } from './use-chat-live-stream';
import type { UseChatStreamOptions } from './use-chat-stream-options';
import type { ChatAttachment } from './chat-attachments';

export type { UseChatStreamOptions };

/**
 * Orchestrates ACP session startup, message streaming, history loading, and Wails subscriptions.
 */
export function useChatStream(opts: UseChatStreamOptions) {
  const { state } = opts;
  const live = createLiveStreamIngestor(state, opts.sessionId);
  const catalog = createChatAcpCatalog(state, opts.sessionId, opts.initialAgent);
  // Which live patches are shown: one turn at a time, ordered by index, with done or error ending a turn by id.
  const guard = createTurnGuard();
  // Active history load identity. Patches for the loading session are buffered
  // under this token and replayed once the snapshot resolves (or fails), so a
  // stale load's finally can never clear a newer load's buffer.
  let loadingHistoryFor: { readonly sessionId: string; readonly epoch: number } | null = null;
  let pendingLoadLiveBuffer: BufferedLivePatch[] = [];
  // Queues a message typed while a turn runs; it owns the double-Enter guard and the composer bookkeeping.
  const queueWhileTurnRuns = createComposerQueueing(state, opts.onQueueWhileSending);
  // Steers a message into the running turn when the user chose steer instead of queue.
  const steerWhileTurnRuns = createComposerQueueing(state, opts.onSteerWhileSending);

  // A hidden ChatsView stays mounted: config and resync events are recorded, not run,
  // and flushed once when the screen comes back.
  const isLiveScreen = (): boolean => (opts.screen?.() ?? 'chats') === 'chats';
  let configDirtyWhileHidden = false;
  let resyncDirtyWhileHidden = false;
  // Monotonic history load epoch: an older loadHistory must never overwrite a newer
  // sendMessage's optimistic event, guard, or sending flag.
  let historyLoadEpoch = 0;

  const loadHistory = async (
    id: string,
    options?: { readonly force?: boolean; readonly discardOptimistic?: boolean },
  ): Promise<void> => {
    // Never touch the shared load state for a session the user is not looking at.
    if (opts.sessionId() !== id) {
      return;
    }
    // A history load that starts while a send is in flight would overwrite the
    // optimistic bubble before the backend persists it. Skip background loads;
    // the send's own final load passes force to refresh after the write.
    if (options?.force !== true && state.flags.inFlightSendSessionId === id) {
      return;
    }
    state.setLoadError(null);
    const previousLoad = loadingHistoryFor;
    const epoch = ++historyLoadEpoch;
    loadingHistoryFor = { sessionId: id, epoch };
    // Overlapping loads of the same session keep the buffer: the newer snapshot
    // dedupes via the turn guard, while an older load must never drop patches.
    if (previousLoad === null || previousLoad.sessionId !== id) {
      pendingLoadLiveBuffer = [];
    }
    const isCurrentLoad = (): boolean =>
      loadingHistoryFor?.sessionId === id &&
      loadingHistoryFor.epoch === epoch &&
      opts.sessionId() === id;
    const takeBuffered = (): BufferedLivePatch[] => {
      if (!isCurrentLoad()) {
        return [];
      }
      const buffered = pendingLoadLiveBuffer;
      pendingLoadLiveBuffer = [];
      return buffered;
    };
    const onBoardMutated = (): void => opts.onBoardMutated()?.();
    const replayBuffered = (): void => {
      acceptBufferedPatches({
        buffered: takeBuffered(),
        accept: (entryTurnId, index) => guard.accept(entryTurnId, index),
        ingestPatch: (ev, entry) => live.ingestPatch(ev, entry.turnId),
        onBoardMutated,
      });
      live.flushPendingDeltas();
    };
    try {
      const [messages, turnRes] = await Promise.all([
        fetchCanvasChatHistoryResult(id, 150, { fresh: true }),
        api.canvasChatActiveTurn(id),
      ]);
      if (opts.sessionId() !== id || historyLoadEpoch !== epoch) {
        return;
      }
      if (!messages.ok) {
        state.setLoadError(messages.message);
        state.setEvents([]);
        state.setTodos(todosFromHistory([], false));
        // Live patches received while history was loading are still real
        // output: replay them instead of discarding them with the failed load.
        replayBuffered();
        state.setTodos(todosFromHistory(state.events(), false));
        return;
      }
      const historyEvents = historyStreamEvents(messages.value);
      if (options?.discardOptimistic === true) {
        // A rewind or cross-window refresh dropped persisted turns: stale optimistic
        // user-* bubbles must never survive, and transient pane state is cleared.
        state.setEvents(historyEvents);
        state.setPendingQuestions([]);
        state.setPendingPermissions([]);
        state.setLiveFocus(null);
        state.setLiveUsage(null);
        state.setLoadError(null);
      } else {
        // The backend write may not be visible yet: keep any optimistic user event (with its
        // attachments) that history does not contain. Read events only after the awaits: before the
        // first await this function runs inside the session effect, and a tracked read of `events`
        // there would re-run the effect on every setEvents and loop forever.
        state.setEvents(mergeOptimisticUserEvents(historyEvents, state.events()));
      }
      if (!turnRes.isOk()) {
        // History arrived but the active-turn probe failed: keep the buffered
        // live patches so they are not silently lost, then settle todos.
        replayBuffered();
        state.setTodos(todosFromHistory(state.events(), false));
        return;
      }
      const turn = turnRes.value;
      guard.adoptSnapshot({
        turnId: turn.turn_id ?? '',
        active: turn.active,
        lastIndex: turn.last_index,
      });
      state.setSendingForSession(id, turn.active);
      if (turn.active) {
        replayAndDrainActiveTurn({
          sessionId: id,
          turn,
          buffered: [],
          ingestPatch: (raw) => live.ingestPatch(raw, turn.turn_id ?? ''),
          flushPendingDeltas: () => live.flushPendingDeltas(),
          onBoardMutated,
        });
      }
      // Patches that arrived while history loaded: those already in the snapshot are dropped by the guard.
      acceptBufferedPatches({
        buffered: takeBuffered(),
        accept: (turnId, index) => guard.accept(turnId, index),
        ingestPatch: (ev, entry) => live.ingestPatch(ev, entry.turnId),
        onBoardMutated,
      });
      live.flushPendingDeltas();
      state.setTodos(todosFromHistory(state.events(), turn.active));
    } catch (err: unknown) {
      if (opts.sessionId() !== id || historyLoadEpoch !== epoch) {
        return;
      }
      state.setLoadError(err instanceof Error ? err.message : String(err));
      replayBuffered();
      state.setTodos(todosFromHistory(state.events(), false));
    } finally {
      if (loadingHistoryFor?.sessionId === id && loadingHistoryFor.epoch === epoch) {
        loadingHistoryFor = null;
        pendingLoadLiveBuffer = [];
      }
    }
  };

  const ensureSession = async (): Promise<string | null> => {
    const existing = opts.sessionId();
    if (existing !== null) {
      return existing;
    }
    if (state.allProvidersDisabled()) {
      toast.error('All ACP providers are disabled in Settings');
      return null;
    }
    if (state.models().length === 0) {
      toast.error(`No enabled models for ${state.provider()} — enable models in Settings`);
      return null;
    }
    const targetBoard = opts.boardId();
    if (targetBoard === null || state.model() === '') {
      toast.error('Pick a board and model first');
      return null;
    }
    state.setStarting(true);
    try {
      const scope = opts.scopeThoughtIds() ?? [];
      const res = await api.canvasChatStartWithOptions({
        boardID: targetBoard,
        provider: state.provider(),
        model: state.model(),
        scopeJSON: scope.length > 0 ? JSON.stringify(scope) : '[]',
        agent: state.agent(),
        thinkingLevel: state.thinkingLevel(),
        accessMode: state.accessMode(),
        toolsConfigJSON: opts.draftToolsConfigJSON?.() ?? '{}',
      });
      if (!res.isOk()) {
        toast.error(`Chat start failed: ${res.error.message}`);
        return null;
      }
      state.flags.justCreatedSessionId = res.value.id;
      opts.onClearDraftTools?.();
      opts.onSessionCreated(targetBoard, res.value);
      return res.value.id;
    } finally {
      state.setStarting(false);
    }
  };

  const queueRejectedBusySend = createBusySendQueueing(state, opts.onQueueWhileSending);

  const sendMessage = async (
    overrideText?: string,
    overrideAttachments?: readonly ChatAttachment[],
    fromComposer = false,
    followUpMode?: 'queue' | 'steer',
  ): Promise<void> => {
    const text = (overrideText ?? state.draft()).trim();
    let pendingAttachments: readonly ChatAttachment[];
    if (overrideAttachments !== undefined) {
      pendingAttachments = [...overrideAttachments];
    } else if (overrideText === undefined || fromComposer) {
      pendingAttachments = state.attachments();
    } else {
      pendingAttachments = [];
    }
    if (text === '' && pendingAttachments.length === 0) {
      return;
    }
    // A turn is already running: queue the message for after it instead of sending.
    if (state.sending()) {
      if (followUpMode === 'steer' && opts.onSteerWhileSending !== undefined) {
        await steerWhileTurnRuns(
          text,
          pendingAttachments,
          overrideText !== undefined && !fromComposer,
        );
      } else {
        await queueWhileTurnRuns(
          text,
          pendingAttachments,
          overrideText !== undefined && !fromComposer,
        );
      }
      return;
    }
    const target = await ensureSession();
    if (target === null) {
      return;
    }
    if (opts.worktreeNewThread?.() === true && state.events().length === 0) {
      const bid = opts.boardId();
      if (bid !== null && bid !== '') {
        const slug =
          deriveChatTitle(text)
            .toLowerCase()
            .replace(/[^a-z0-9]+/gu, '-')
            .replace(/^-+|-+$/gu, '')
            .slice(0, 32) || 'thread';
        const wt = await api.createChatWorktree(bid, target, slug);
        if (wt.isErr()) {
          toast.warning(`Worktree start failed, using local checkout: ${wt.error.message}`);
        } else {
          toast.success(`Worktree ready on ${wt.value.branch}`);
        }
        state.setWorktreeNewThread(false);
      }
    }
    if ((opts.sessionTitle() ?? '').trim() === '') {
      const seed = text !== '' ? text : (pendingAttachments[0]?.name ?? '');
      const derived = deriveChatTitle(seed);
      if (derived !== '') {
        opts.onAutoTitle()?.(target, derived);
        state.autoTitleMachine.send({ type: 'START', sessionId: target, baseline: derived });
      }
    }
    if (fromComposer || (overrideText === undefined && overrideAttachments === undefined)) {
      state.setDraft('');
      state.setAttachments([]);
    }
    state.setSendingForSession(target, true);
    historyLoadEpoch += 1;
    loadingHistoryFor = null;
    pendingLoadLiveBuffer = [];
    const userEventId = `user-${Date.now()}`;
    state.setEvents((prev) => [
      ...prev,
      {
        id: userEventId,
        kind: 'text',
        label: 'You',
        body: text,
        role: 'user',
        timestamp: new Date().toISOString(),
        ...(pendingAttachments.length > 0 ? { attachments: pendingAttachments } : {}),
      },
    ]);
    state.flags.inFlightSendSessionId = target;
    try {
      const res =
        pendingAttachments.length > 0
          ? await api.canvasChatSendStreamWithAttachments(
              target,
              text,
              JSON.stringify(pendingAttachments),
            )
          : await api.canvasChatSendStream(target, text);
      if (!res.isOk()) {
        state.flags.inFlightSendSessionId = null;
        if (
          await queueRejectedBusySend({
            text,
            attachments: pendingAttachments,
            userEventId,
            message: res.error.message,
          })
        ) {
          return;
        }
        reportSendFailure(state, opts.sessionId(), target, res.error.message);
        return;
      }
      const streamed = res.value.events ?? [];
      if (opts.sessionId() === target) {
        if (streamed.length > 0 && !state.events().some((entry) => entry.id.startsWith('live-'))) {
          for (const raw of streamed) {
            live.ingestPatch(raw);
          }
        }
        live.flushPendingDeltas();
        state.setLiveUsage(null);
      }
      opts.onSessionUpdated?.()?.(res.value.session);
      state.setSendingForSession(target, false);
      invalidateChatHistoryQueries(target);
      if (opts.sessionId() === target) {
        await loadHistory(target, { force: true });
      }
    } catch (err: unknown) {
      const msg = err instanceof Error ? err.message : String(err);
      if (
        await queueRejectedBusySend({
          text,
          attachments: pendingAttachments,
          userEventId,
          message: msg,
        })
      ) {
        return;
      }
      reportSendFailure(state, opts.sessionId(), target, msg);
    } finally {
      // Every exit path (rejected send, thrown error, early return, success) clears the flag here.
      if (state.flags.inFlightSendSessionId === target) {
        state.flags.inFlightSendSessionId = null;
      }
      state.setSendingForSession(target, false);
    }
  };

  const handleCancel = async (): Promise<void> => {
    const target = opts.sessionId();
    if (target === null) {
      return;
    }
    const outcome = await interruptOrRecoverIdleSession(target);
    if (outcome === 'failed') {
      return;
    }
    if (outcome === 'already_idle') {
      live.flushPendingDeltas();
      state.setLiveUsage(null);
    }
    state.setPendingQuestions([]);
    state.setPendingPermissions([]);
    state.setTodos((prev) => finishTodos(prev));
    state.setLiveFocus(null);
    state.setSendingForSession(target, false);
    if (outcome === 'already_idle' && opts.sessionId() === target) {
      await loadHistory(target);
    }
  };

  const handleSpinDiscuss = async (topic?: string): Promise<void> => {
    const targetBoard = opts.boardId();
    if (targetBoard === null) {
      toast.error('Pick a thread first');
      return;
    }
    if (state.allProvidersDisabled()) {
      toast.error('All ACP providers are disabled in Settings');
      return;
    }
    if (state.models().length === 0 || state.model() === '') {
      toast.error('Pick a model first');
      return;
    }
    state.setStarting(true);
    try {
      const sid = opts.sessionId();
      const history = sid === null ? null : await api.canvasChatHistory(sid);
      if (history !== null && !history.isOk()) {
        toast.error(history.error.message);
        return;
      }
      if (opts.sessionId() !== sid) return;
      const last = history?.value.at(-1);
      const res =
        sid !== null && last !== undefined
          ? await api.canvasChatFork(sid, last.id)
          : await api.canvasChatStartWithOptions({
              boardID: targetBoard,
              provider: state.provider(),
              model: state.model(),
              scopeJSON: JSON.stringify(opts.scopeThoughtIds() ?? []),
              agent: state.agent(),
              thinkingLevel: state.thinkingLevel(),
              accessMode: state.accessMode(),
            });
      if (!res.isOk()) {
        toast.error(`Discuss start failed: ${res.error.message}`);
        return;
      }
      if (opts.sessionId() !== sid) return;
      state.setEvents([]);
      state.setLoadError(null);
      opts.onSessionCreated(targetBoard, res.value);
      state.setDraft((topic ?? '').trim());
      toast.success('Tangent ready');
    } finally {
      state.setStarting(false);
    }
  };

  const applyConfigChanged = (detail: unknown): void => {
    invalidateCanvasACPQueries();
    state.resetModelsCache();
    void catalog.fetchDefaultsConfig({ fresh: true });
    if (Array.isArray(detail)) {
      catalog.applyDiscovery(detail as readonly CanvasACPDiscovery[]);
      void catalog.fetchModels(state.provider(), { fresh: true });
      return;
    }
    void catalog
      .fetchDiscovery({ fresh: true })
      .then(() => catalog.fetchModels(state.provider(), { fresh: true }));
  };

  const handleConfigChanged = (event: Event): void => {
    invalidateCanvasACPQueries();
    state.resetModelsCache();
    if (!isLiveScreen()) {
      configDirtyWhileHidden = true;
      return;
    }
    applyConfigChanged(event instanceof CustomEvent ? event.detail : null);
  };

  onMount(() => {
    void catalog.fetchDefaultsConfig();
    void catalog.fetchDiscovery().then(() => catalog.fetchModels(state.provider()));
    window.addEventListener(CANVAS_ACP_CONFIG_CHANGED_EVENT, handleConfigChanged);
    const offResync = subscribeEnvResync(() => {
      if (!isLiveScreen()) {
        resyncDirtyWhileHidden = true;
        return;
      }
      const id = opts.sessionId();
      if (id !== null) void loadHistory(id);
    });
    const offChat = subscribeCanvasChatSession({
      sessionId: opts.sessionId,
      onPatch: (event, envelope) => {
        if (loadingHistoryFor?.sessionId === envelope.session_id) {
          pendingLoadLiveBuffer.push({
            turnId: envelope.turn_id ?? '',
            sessionId: envelope.session_id,
            event,
            index: envelope.index,
          });
          return;
        }
        if (!guard.accept(envelope.turn_id ?? '', envelope.index)) {
          return;
        }
        const patchStatus = (event.status ?? '').trim().toLowerCase();
        const isActiveWorkPatch =
          event.kind === 'tool_start' ||
          event.kind === 'thinking' ||
          (event.kind === 'activity' && (patchStatus === 'running' || patchStatus === 'start'));
        if (!state.sending() && isActiveWorkPatch) {
          state.setSendingForSession(envelope.session_id, true);
        }
        live.ingestPatch(event, envelope.turn_id ?? '');
        reportBoardMutation(event, () => opts.onBoardMutated()?.());
        const compactionStatus = (event.status ?? '').trim().toLowerCase();
        if (
          event.kind === 'compaction' &&
          (compactionStatus === 'completed' ||
            compactionStatus === 'compacted' ||
            compactionStatus === 'done')
        ) {
          state.setLiveUsage(null);
        }
      },
      onDone: (data) => {
        guard.end(data.turn_id ?? '');
        live.flushPendingDeltas();
        state.setLiveUsage(null);
        state.setTodos((prev) => finishTodos(prev, data.turn_id ?? null));
        state.setLiveFocus(null);
        state.setPendingQuestions([]);
        state.setPendingPermissions([]);
        state.promptReplyMachine.send({ type: 'SYNC_SESSION', sessionId: opts.sessionId() });
        if (state.sending()) {
          state.setSendingForSession(data.session_id, false);
          invalidateChatHistoryQueries(data.session_id);
          // The finished turn just wrote its checkpoint: every changes card of it is stale.
          invalidateTurnChanges(data.session_id);
          if (state.flags.inFlightSendSessionId !== data.session_id) {
            void loadHistory(data.session_id);
            void api.canvasGetACPSession(data.session_id).then((sessRes) => {
              if (sessRes.isOk()) {
                opts.onSessionUpdated?.()?.(sessRes.value);
              }
            });
          }
        }
      },
      onError: (data) => {
        if (data.rejected === true) {
          // A refused send never started a turn: show why, and leave the running turn and its sending state alone.
          showRejectedSend(state, opts.sessionId(), data.session_id, data.error);
          return;
        }
        guard.end(data.turn_id ?? '');
        live.flushPendingDeltas();
        state.setTodos((prev) => finishTodos(prev, data.turn_id ?? null));
        state.setLiveFocus(null);
        state.setPendingQuestions([]);
        state.setPendingPermissions([]);
        state.promptReplyMachine.send({ type: 'SYNC_SESSION', sessionId: opts.sessionId() });
        const wasInFlightSend = state.flags.inFlightSendSessionId === data.session_id;
        if (!wasInFlightSend) {
          toast.error(`Stream failed: ${data.error}`);
        }
        if (opts.sessionId() === data.session_id && !hasErrorSinceLastUser(state.events())) {
          state.setEvents((prev) => [...prev, makeInlineErrorEvent(data.error)]);
        }
        state.setSendingForSession(data.session_id, false);
      },
    });
    const offPalette = onPaletteCommand((cmd) => {
      if (!isLiveScreen()) {
        return;
      }
      if (cmd.type === 'chats-switch-model') {
        state.setModel(cmd.model);
      } else if (cmd.type === 'chats-switch-agent') {
        void opts.onAgentChange(cmd.agent);
      } else if (cmd.type === 'chats-switch-thinking') {
        void opts.onThinkingChange(cmd.thinking);
      }
    });
    let offHistoryChanged: (() => void) | null = null;
    try {
      offHistoryChanged = Events.On(CANVAS_EVENT_CHAT_HISTORY_CHANGED, (payload) => {
        const data = (payload as { readonly data?: unknown })?.data;
        const sid = isPlainRecord(data) ? recordString(data, 'session_id') : '';
        if (sid === '' || opts.sessionId() !== sid) {
          return;
        }
        // The origin window reloads itself; a concurrent local send wins over the remote refresh.
        if (state.flags.inFlightSendSessionId === sid) {
          return;
        }
        invalidateTurnChanges(sid);
        invalidateSessionArtifacts(sid);
        invalidateChatHistoryQueries(sid);
        if (!isLiveScreen()) {
          resyncDirtyWhileHidden = true;
          return;
        }
        void loadHistory(sid, { force: true, discardOptimistic: true });
      });
    } catch {
      offHistoryChanged = null;
    }
    let offCompacted: (() => void) | null = null;
    try {
      offCompacted = Events.On(CANVAS_EVENT_CHAT_COMPACTED, (payload) => {
        const data = (payload as { readonly data?: unknown })?.data;
        const sid = isPlainRecord(data) ? recordString(data, 'session_id') : '';
        if (sid === '' || opts.sessionId() !== sid) {
          return;
        }
        state.setLiveUsage(null);
        invalidateTurnChanges(sid);
        invalidateSessionArtifacts(sid);
        invalidateChatHistoryQueries(sid);
        if (!isLiveScreen()) {
          resyncDirtyWhileHidden = true;
          return;
        }
        void loadHistory(sid, { force: true, discardOptimistic: true });
        void api.canvasGetACPSession(sid).then((res) => {
          if (res.isOk() && opts.sessionId() === sid) {
            opts.onSessionUpdated?.()?.(res.value);
          }
        });
      });
    } catch {
      offCompacted = null;
    }
    onCleanup(() => {
      live.discardPendingDeltas();
      offPalette();
      offChat();
      offResync();
      try {
        offHistoryChanged?.();
      } catch {
        /* already unsubscribed */
      }
      try {
        offCompacted?.();
      } catch {
        /* already unsubscribed */
      }
      window.removeEventListener(CANVAS_ACP_CONFIG_CHANGED_EVENT, handleConfigChanged);
    });
  });

  // One catch-up pass when the screen comes back, so nothing a hidden pane recorded is lost.
  createEffect(() => {
    if (!isLiveScreen()) {
      return;
    }
    if (resyncDirtyWhileHidden) {
      resyncDirtyWhileHidden = false;
      const id = untrack(opts.sessionId);
      if (id !== null) void loadHistory(id);
    }
    if (configDirtyWhileHidden) {
      configDirtyWhileHidden = false;
      untrack(() => applyConfigChanged(null));
    }
  });

  createEffect(() => {
    const bid = opts.boardId();
    const prov = state.provider();
    if (bid !== null && prov === 'opencode' && isLiveScreen()) {
      void api.canvasChatWarmup(bid, prov);
    }
  });

  createEffect(
    on(state.provider, (next) => {
      void catalog.fetchModels(next);
    }),
  );

  createEffect(() => {
    if (opts.sessionId() !== null) {
      return;
    }
    const next = state.provider();
    const card = state.discovery().find((entry) => entry.provider === next);
    if (card !== undefined) {
      state.setThinkingLevel(thinkingForCard(card));
    }
  });

  // Only a real board or repo change may drop the composer: a rewind refills it from the rolled
  // back turn, and a thread reload must never wipe what the user then owns. The first run carries
  // no previous scope and only seeds it; `defer` would skip that seeding in Solid's `on`.
  createEffect(
    on(
      () => [opts.boardId(), opts.repoPath()] as const,
      ([boardId, repoPath], previous) => {
        if (previous === undefined || (previous[0] === boardId && previous[1] === repoPath)) {
          return;
        }
        state.clearComposerTransient();
      },
    ),
  );

  createEffect(() => {
    opts.onEventsSnapshot()?.(opts.sessionId(), state.events(), state.sending());
  });

  createEffect(() => {
    opts.onLiveUsageSnapshot?.()?.(opts.sessionId(), state.liveUsage());
  });

  createEffect(() => {
    opts.onModelsSnapshot?.()?.(state.models());
  });

  // Tracked on the session id alone and read untracked inside: the clear below belongs to a session
  // switch, and no incidental read elsewhere in the body may replay it for the same session.
  createEffect(
    on(
      () => opts.sessionId(),
      (id) => {
        guard.reset();
        historyLoadEpoch += 1;
        loadingHistoryFor = null;
        pendingLoadLiveBuffer = [];
        state.setLiveUsage(null);
        live.discardPendingDeltas();
        state.deleteChatGate.disarm();
        state.setRenaming(false);
        state.setRenameDraft('');
        state.setPendingQuestions([]);
        state.setPendingPermissions([]);
        state.promptReplyMachine.send({ type: 'SYNC_SESSION', sessionId: id });
        if (id !== state.flags.justCreatedSessionId) {
          state.autoTitleMachine.send({ type: 'STOP' });
        }
        state.clearComposerTransient();
        if (id === null) {
          state.flags.userTouchedAgent = false;
          state.flags.userTouchedAccess = false;
          state.setAgent(opts.initialAgent() ?? state.defaultAgent());
          state.setAccessMode(state.defaultAccessMode());
          state.setEvents([]);
          state.setLoadError(null);
          return;
        }
        if (id === state.flags.justCreatedSessionId) {
          state.flags.justCreatedSessionId = null;
          return;
        }
        void loadHistory(id);
        void api.canvasGetACPSession(id).then((res) => {
          if (res.isOk() && res.value.id === opts.sessionId()) {
            applySessionMetadataToState(state, res.value);
          }
        });
      },
    ),
  );

  return {
    sendMessage,
    handleCancel,
    handleSpinDiscuss,
    loadHistory,
  };
}
