import { createEffect, onCleanup, onMount } from 'solid-js';
import { toast } from 'solid-sonner';
import { interruptCanvasChat, subscribeCanvasChatSession } from '../../ai/client';
import type { AgentStreamEvent } from '../../components/agent-stream/agent-stream-console';
import { api } from '../../lib/api';
import { onPaletteCommand } from '../../lib/palette-events';
import {
  CANVAS_ACP_CONFIG_CHANGED_EVENT,
  isCanvasACPProvider,
  normalizeCanvasACPProvider,
  normalizeCanvasAccessMode,
  normalizeCanvasChatAgent,
  type CanvasACPDiscovery,
  type CanvasACPSession,
  type CanvasAccessMode,
  type CanvasChatAgentId,
} from '../../types/canvas';
import { toStreamEvents } from './canvas-chat-text';
import { normalizeThinkingLevel, thinkingForCard } from './chat-center-helpers';
import { extractMentionedFiles } from './chat-composer';
import { deriveChatTitle, parseFileRefs } from './chats-types';
import { createChatAcpCatalog } from './use-chat-acp-catalog';
import type { ChatCenterModel, ChatCenterStateStore } from './use-chat-center-state';
import { createLiveStreamIngestor } from './use-chat-live-stream';
import type { ChatLiveUsageSnapshot } from './context-sidebar/chat-context-helpers';

export interface UseChatStreamOptions {
  readonly state: ChatCenterStateStore;
  readonly boardId: () => string | null;
  readonly repoPath: () => string | null | undefined;
  readonly thoughtId: () => string | null | undefined;
  readonly sessionId: () => string | null;
  readonly sessionTitle: () => string | null | undefined;
  readonly scopeThoughtIds: () => readonly string[] | undefined;
  readonly initialAgent: () => CanvasChatAgentId | undefined;
  readonly draftToolsConfigJSON?: () => string;
  readonly onClearDraftTools?: () => void;
  readonly onSessionCreated: (boardId: string, session: CanvasACPSession) => void;
  readonly onSessionUpdated?: () => ((session: CanvasACPSession) => void) | undefined;
  readonly onAutoTitle: () => ((sessionId: string, title: string) => void) | undefined;
  readonly onBoardMutated: () => (() => void) | undefined;
  readonly onEventsSnapshot: () =>
    | ((sessionId: string | null, events: readonly AgentStreamEvent[], streaming: boolean) => void)
    | undefined;
  readonly onLiveUsageSnapshot?: () =>
    | ((sessionId: string | null, usage: ChatLiveUsageSnapshot | null) => void)
    | undefined;
  readonly onModelsSnapshot?: () => ((models: readonly ChatCenterModel[]) => void) | undefined;
  readonly onThinkingChange: (next: string) => Promise<void>;
  readonly onAgentChange: (next: CanvasChatAgentId) => Promise<void>;
  readonly onAccessModeChange?: (next: CanvasAccessMode) => Promise<void>;
}

function linkMentionedFilesToThought(
  linkedThoughtId: string,
  text: string,
  onBoardMutated: () => void,
): void {
  const mentionedFiles = extractMentionedFiles(text);
  if (mentionedFiles.length === 0 || linkedThoughtId === '') {
    return;
  }
  void api.canvasGetThought(linkedThoughtId).then((tRes) => {
    if (!tRes.isOk()) {
      return;
    }
    const thought = tRes.value;
    const existing = parseFileRefs(thought.file_refs_json);
    const merged = [...new Set([...existing, ...mentionedFiles])];
    if (merged.length > existing.length) {
      void api
        .canvasUpdateThought(linkedThoughtId, {
          BranchID: thought.branch_id ?? '',
          Kind: thought.kind,
          Title: thought.title,
          Body: thought.body,
          FileRefsJSON: JSON.stringify(merged),
          MetaJSON: thought.meta_json,
        })
        .then((uRes) => {
          if (uRes.isOk()) {
            window.dispatchEvent(new CustomEvent('fabrik:graph-changed'));
            onBoardMutated();
          }
        });
    }
  });
}

/**
 * Orchestrates ACP session startup, message streaming, history loading, and Wails subscriptions.
 */
export function useChatStream(opts: UseChatStreamOptions) {
  const { state } = opts;
  const live = createLiveStreamIngestor(state, opts.sessionId);
  const catalog = createChatAcpCatalog(state, opts.sessionId, opts.initialAgent);

  const loadHistory = async (id: string): Promise<void> => {
    state.setLoadError(null);
    const res = await api.canvasChatHistory(id, -1);
    if (opts.sessionId() !== id) {
      return;
    }
    if (!res.isOk()) {
      state.setLoadError(res.error.message);
      state.setEvents([]);
      return;
    }
    const out: AgentStreamEvent[] = [];
    res.value.forEach((message, index) => {
      for (const item of toStreamEvents(message, index)) {
        out.push(item);
      }
    });
    state.setEvents(out);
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

  const sendMessage = async (overrideText?: string): Promise<void> => {
    const text = (overrideText ?? state.draft()).trim();
    const pendingAttachments = overrideText === undefined ? state.attachments() : [];
    if ((text === '' && pendingAttachments.length === 0) || state.sending()) {
      return;
    }
    const target = await ensureSession();
    if (target === null) {
      return;
    }
    if ((opts.sessionTitle() ?? '').trim() === '') {
      const seed = text !== '' ? text : (pendingAttachments[0]?.name ?? '');
      const derived = deriveChatTitle(seed);
      if (derived !== '') {
        opts.onAutoTitle()?.(target, derived);
        state.autoTitleMachine.send({ type: 'START', sessionId: target, baseline: derived });
      }
    }
    if (overrideText === undefined) {
      state.setDraft('');
      state.setAttachments([]);
    }
    linkMentionedFilesToThought((opts.thoughtId() ?? '').trim(), text, () =>
      opts.onBoardMutated()?.(),
    );
    state.setSendingForSession(target, true);
    state.setEvents((prev) => [
      ...prev,
      {
        id: `user-${Date.now()}`,
        kind: 'text',
        label: 'You',
        body: text,
        role: 'user',
        timestamp: new Date().toISOString(),
        ...(pendingAttachments.length > 0 ? { attachments: pendingAttachments } : {}),
      },
    ]);
    state.flags.inFlightSendSessionId = target;
    let res: Awaited<ReturnType<typeof api.canvasChatSendStream>>;
    try {
      res =
        pendingAttachments.length > 0
          ? await api.canvasChatSendStreamWithAttachments(
              target,
              text,
              JSON.stringify(pendingAttachments),
            )
          : await api.canvasChatSendStream(target, text);
    } finally {
      state.flags.inFlightSendSessionId = null;
    }
    if (!res.isOk()) {
      toast.error(`Send failed: ${res.error.message}`);
      state.setSendingForSession(target, false);
      return;
    }
    const streamed = res.value.events ?? [];
    if (streamed.length > 0 && !state.events().some((entry) => entry.id.startsWith('live-'))) {
      for (const raw of streamed) {
        live.ingestPatch(raw);
      }
    }
    live.flushPendingDeltas();
    state.setLiveUsage(null);
    opts.onSessionUpdated?.()?.(res.value.session);
    state.setSendingForSession(target, false);
    await loadHistory(target);
  };

  const handleCancel = async (): Promise<void> => {
    const target = opts.sessionId();
    if (target === null) {
      return;
    }
    if (!(await interruptCanvasChat(target))) {
      toast.error('Stop failed');
      return;
    }
    state.setPendingQuestions([]);
    state.setPendingPermissions([]);
    state.setSendingForSession(target, false);
    toast.message('Session stopped — partial output kept');
  };

  const handleSpinDiscuss = async (): Promise<void> => {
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
      const scope = opts.scopeThoughtIds() ?? [];
      const res = await api.canvasChatStartWithOptions({
        boardID: targetBoard,
        provider: state.provider(),
        model: state.model(),
        scopeJSON: scope.length > 0 ? JSON.stringify(scope) : '[]',
        agent: state.agent(),
        thinkingLevel: state.thinkingLevel(),
        accessMode: state.accessMode(),
      });
      if (!res.isOk()) {
        toast.error(`Discuss start failed: ${res.error.message}`);
        return;
      }
      state.flags.justCreatedSessionId = res.value.id;
      state.setEvents([]);
      state.setLoadError(null);
      opts.onSessionCreated(targetBoard, res.value);
      toast.success('Discuss tangent ready');
    } finally {
      state.setStarting(false);
    }
  };

  const handleConfigChanged = (event: Event): void => {
    void catalog.fetchDefaultsConfig();
    const detail = event instanceof CustomEvent ? (event.detail as unknown) : null;
    if (Array.isArray(detail)) {
      catalog.applyDiscovery(detail as readonly CanvasACPDiscovery[]);
      void catalog.fetchModels(state.provider());
      return;
    }
    void catalog.fetchDiscovery().then(() => catalog.fetchModels(state.provider()));
  };

  onMount(() => {
    void catalog.fetchDefaultsConfig();
    void catalog.fetchDiscovery().then(() => catalog.fetchModels(state.provider()));
    window.addEventListener(CANVAS_ACP_CONFIG_CHANGED_EVENT, handleConfigChanged);
    const offChat = subscribeCanvasChatSession({
      sessionId: opts.sessionId,
      onPatch: (event) => {
        live.ingestPatch(event);
        if (event.board_dirty === true || (event.op ?? '') !== '') {
          opts.onBoardMutated()?.();
        }
      },
      onDone: (data) => {
        live.flushPendingDeltas();
        state.setLiveUsage(null);
        state.setPendingQuestions([]);
        state.setPendingPermissions([]);
        state.promptReplyMachine.send({ type: 'SYNC_SESSION', sessionId: opts.sessionId() });
        if (state.sending()) {
          state.setSendingForSession(data.session_id, false);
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
        live.flushPendingDeltas();
        state.setPendingQuestions([]);
        state.setPendingPermissions([]);
        state.promptReplyMachine.send({ type: 'SYNC_SESSION', sessionId: opts.sessionId() });
        toast.error(`Stream failed: ${data.error}`);
        state.setSendingForSession(data.session_id, false);
      },
    });
    const offPalette = onPaletteCommand((cmd) => {
      if (cmd.type === 'chats-switch-model') {
        state.setModel(cmd.model);
      } else if (cmd.type === 'chats-switch-agent') {
        void opts.onAgentChange(cmd.agent);
      } else if (cmd.type === 'chats-switch-thinking') {
        void opts.onThinkingChange(cmd.thinking);
      }
    });
    onCleanup(() => {
      live.discardPendingDeltas();
      offPalette();
      offChat();
      window.removeEventListener(CANVAS_ACP_CONFIG_CHANGED_EVENT, handleConfigChanged);
    });
  });

  createEffect(() => {
    const bid = opts.boardId();
    const prov = state.provider();
    if (bid !== null && prov === 'opencode') {
      void api.canvasChatWarmup(bid, prov);
    }
  });

  createEffect(() => {
    const next = state.provider();
    void catalog.fetchModels(next);
    if (opts.sessionId() === null) {
      const card = state.discovery().find((entry) => entry.provider === next);
      if (card !== undefined) {
        state.setThinkingLevel(thinkingForCard(card));
      }
    }
  });

  createEffect(() => {
    void opts.boardId();
    void opts.repoPath();
    state.clearComposerTransient();
  });

  createEffect(() => {
    opts.onEventsSnapshot()?.(opts.sessionId(), state.events(), state.sending());
  });

  createEffect(() => {
    opts.onLiveUsageSnapshot?.()?.(opts.sessionId(), state.liveUsage());
  });

  createEffect(() => {
    opts.onModelsSnapshot?.()?.(state.models());
  });

  createEffect(() => {
    const id = opts.sessionId();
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
      if (!res.isOk() || res.value.id !== opts.sessionId()) {
        return;
      }
      if (isCanvasACPProvider(res.value.provider)) {
        state.setProvider(res.value.provider);
      }
      if (res.value.model.trim() !== '') {
        state.setModel(res.value.model);
      }
      state.setAgent(normalizeCanvasChatAgent(res.value.agent));
      const rawAccess = (res.value.access_mode ?? '').trim();
      state.setAccessMode(
        rawAccess !== '' ? normalizeCanvasAccessMode(rawAccess) : state.defaultAccessMode(),
      );
      const raw = res.value.thinking_level ?? '';
      if (raw.trim() !== '') {
        state.setThinkingLevel(normalizeThinkingLevel(raw));
        return;
      }
      const card = state
        .discovery()
        .find((entry) => entry.provider === normalizeCanvasACPProvider(res.value.provider));
      if (card !== undefined) {
        state.setThinkingLevel(thinkingForCard(card));
      }
    });
  });

  return {
    sendMessage,
    handleCancel,
    handleSpinDiscuss,
  };
}
