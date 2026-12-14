import { createEffect, createMemo, createSignal, on, untrack } from 'solid-js';
import { toast } from 'solid-sonner';
import type { AgentStreamEvent } from '../../components/agent-stream/agent-stream-console';
import {
  coalesceStreamItemsShared,
  isStepGroup,
  type StreamStepGroup,
} from '../../components/agent-stream/stream-coalescer';
import { deriveLiveStreamStatus } from '../../components/agent-stream/stream-live-status';
import { EMPTY_CHAT_TODOS, type ChatTodosState } from './chat-todos';
import { createConfirmGatePreset } from '../../lib/decision-machine';
import { useChatActivityStore } from '../../stores/chat-activity-store';
import { useProviderUsageStore } from '../../stores/provider-usage-store';
import {
  ACP_THINKING_OPTIONS,
  CANVAS_ACP_PROVIDERS,
  isCanvasACPProvider,
  normalizeCanvasACPProvider,
  type CanvasACPDiscovery,
  type CanvasACPProvider,
  type CanvasAccessMode,
  type CanvasChatAgentId,
  type CanvasPermissionRequest,
  type CanvasQuestionRecommendation,
  type CanvasQuestionRequest,
  type ThinkingLevel,
} from '../../types/canvas';
import { isSessionWorking } from './chat-activity';
import { loadAppliedPatchIds, saveAppliedPatchIds } from './build-flow/pending-patches';
import type { ChatAttachment } from './chat-attachments';
import { providerLabel } from './chat-center-helpers';
import { createAutoTitleMachine, createPromptReplyMachine } from './chat-prompt-machines';
import type { ChatLiveUsageSnapshot } from './context-sidebar/chat-context-helpers';
import type { ModelPickerOption } from './model-picker-data';

/** A model from the backend with its reasoning and context-limit metadata, in camelCase. */
export interface ChatCenterModel {
  readonly id: string;
  readonly label: string;
  readonly reasoningMode?: string;
  readonly reasoningLevels?: readonly string[];
  readonly family?: string;
  readonly familyLabel?: string;
  readonly reasoning?: string;
  readonly contextWindow?: number;
  readonly maxOutput?: number;
}

export interface ChatPaneMutableFlags {
  userTouchedAgent: boolean;
  userTouchedAccess: boolean;
  justCreatedSessionId: string | null;
  inFlightSendSessionId: string | null;
}

export interface UseChatCenterStateOptions {
  readonly sessionId: () => string | null;
  readonly sessionTitle: () => string | null | undefined;
  readonly repoPath?: () => string | null | undefined;
  readonly homeMode?: () => boolean | undefined;
  readonly onDelete: () => ((sessionId: string) => void) | undefined;
  readonly onAutoTitle: () => ((sessionId: string, title: string) => void) | undefined;
  readonly onStreamingChange: () => ((sessionId: string, active: boolean) => void) | undefined;
}

/**
 * Shared signal store and derived status selectors for ChatCenterPane.
 */
export function useChatCenterState(opts: UseChatCenterStateOptions) {
  const [events, setEvents] = createSignal<readonly AgentStreamEvent[]>([]);
  const [draft, setDraft] = createSignal('');
  const [attachments, setAttachments] = createSignal<readonly ChatAttachment[]>([]);
  const [provider, setProvider] = createSignal<CanvasACPProvider>('opencode');
  const [discovery, setDiscovery] = createSignal<readonly CanvasACPDiscovery[]>([]);
  const [modelsByProvider, setModelsByProvider] = createSignal<
    Readonly<Record<string, readonly ChatCenterModel[]>>
  >({});
  const [loadedProviders, setLoadedProviders] = createSignal<ReadonlySet<string>>(new Set());
  const [loadingProviders, setLoadingProviders] = createSignal<ReadonlySet<string>>(new Set());
  const models = createMemo<readonly ChatCenterModel[]>(() => modelsByProvider()[provider()] ?? []);
  const modelsLoading = createMemo<boolean>(() => loadingProviders().has(provider()));
  const modelsLoaded = createMemo<boolean>(() => loadedProviders().has(provider()));
  const setModelsForProvider = (
    target: CanvasACPProvider,
    list: readonly ChatCenterModel[],
  ): void => {
    setModelsByProvider((prev) => ({ ...prev, [target]: list }));
    setLoadedProviders((prev) => new Set([...prev, target]));
  };
  const setModels = (list: readonly ChatCenterModel[]): void => {
    setModelsForProvider(untrack(provider), list);
  };
  const setProviderModelsLoading = (target: CanvasACPProvider, loading: boolean): void => {
    setLoadingProviders((prev) => {
      const next = new Set(prev);
      if (loading) {
        next.add(target);
      } else {
        next.delete(target);
      }
      return next;
    });
  };
  const resetModelsCache = (): void => {
    setModelsByProvider({});
    setLoadedProviders(new Set<string>());
    setLoadingProviders(new Set<string>());
  };
  const [model, setModel] = createSignal('');
  const [defaultAgent, setDefaultAgent] = createSignal<CanvasChatAgentId>('general');
  const [defaultAccessMode, setDefaultAccessMode] = createSignal<CanvasAccessMode>('full');
  const [agent, setAgent] = createSignal<CanvasChatAgentId>('general');
  const [accessMode, setAccessMode] = createSignal<CanvasAccessMode>('full');
  const [thinkingLevel, setThinkingLevel] = createSignal<ThinkingLevel>('auto');
  const [streamingId, setStreamingId] = createSignal<string | null>(null);
  const [starting, setStarting] = createSignal(false);
  const [loadError, setLoadError] = createSignal<string | null>(null);
  const [renaming, setRenaming] = createSignal(false);
  const [renameDraft, setRenameDraft] = createSignal('');
  const [pendingQuestions, setPendingQuestions] = createSignal<readonly CanvasQuestionRequest[]>(
    [],
  );
  const [pendingPermissions, setPendingPermissions] = createSignal<
    readonly CanvasPermissionRequest[]
  >([]);
  const [questionRecs, setQuestionRecs] = createSignal<
    Record<string, CanvasQuestionRecommendation>
  >({});
  const [questionRecLoading, setQuestionRecLoading] = createSignal<Record<string, boolean>>({});
  const [appliedPatchIds, setAppliedPatchIds] = createSignal<ReadonlySet<string>>(new Set());
  const [liveUsage, setLiveUsage] = createSignal<ChatLiveUsageSnapshot | null>(null);
  const [todos, setTodos] = createSignal<ChatTodosState>(EMPTY_CHAT_TODOS);
  const [liveFocus, setLiveFocus] = createSignal<string | null>(null);
  const [worktreeNewThread, setWorktreeNewThread] = createSignal(false);

  // Applied patch ids are per thread. The seed effect replaces the set and records which session
  // it belongs to in the same run; the save effect only writes the set to that owning session.
  let appliedOwner: string | null = null;
  createEffect(
    on(
      () => opts.sessionId(),
      (id) => {
        appliedOwner = id;
        setAppliedPatchIds(id === null ? new Set<string>() : loadAppliedPatchIds(id));
      },
    ),
  );
  createEffect(
    on(
      appliedPatchIds,
      (ids) => {
        const id = opts.sessionId();
        if (id !== null && id === appliedOwner) {
          saveAppliedPatchIds(id, ids);
        }
      },
      { defer: true },
    ),
  );

  createEffect(
    on(
      () => opts.sessionId(),
      () => {
        setTodos(EMPTY_CHAT_TODOS);
        setLiveFocus(null);
      },
    ),
  );

  const flags: ChatPaneMutableFlags = {
    userTouchedAgent: false,
    userTouchedAccess: false,
    justCreatedSessionId: null,
    inFlightSendSessionId: null,
  };

  const chatActivity = useChatActivityStore();
  const providerUsage = useProviderUsageStore();

  const sending = (): boolean => {
    const current = opts.sessionId();
    if (current === null) {
      return false;
    }
    return isSessionWorking(chatActivity.activity(), current) || streamingId() === current;
  };

  createEffect(() => {
    const sid = streamingId();
    if (sid !== null && !isSessionWorking(chatActivity.activity(), sid)) {
      setStreamingId(null);
    }
  });

  const setSendingForSession = (target: string, active: boolean): void => {
    const wasStreaming = streamingId() === target;
    const targetRepo = opts.homeMode?.() === true ? '' : opts.repoPath?.();
    chatActivity.markWorking(target, active, targetRepo);
    if (active) {
      setStreamingId(target);
    } else if (wasStreaming) {
      setStreamingId(null);
      void providerUsage.refresh(true);
    }
    opts.onStreamingChange()?.(target, active);
  };

  const deleteChatGate = createConfirmGatePreset<'delete'>({
    id: 'chat-center-delete',
    timeoutMs: 3000,
    onConfirm: () => {
      const target = opts.sessionId();
      if (target !== null) {
        opts.onDelete()?.(target);
      }
    },
  });

  const promptReplyMachine = createPromptReplyMachine({
    onResolved: (action) => {
      if (action.kind === 'permission_reply') {
        setPendingPermissions((prev) => prev.filter((item) => item.id !== action.promptId));
        return;
      }
      setPendingQuestions((prev) => prev.filter((item) => item.id !== action.promptId));
    },
    onFailed: (action, error) => {
      if (action.kind === 'question_reply') {
        toast.error(`Answer failed: ${error}`);
      } else if (action.kind === 'question_reject') {
        toast.error(`Dismiss failed: ${error}`);
      } else {
        toast.error(`Permission reply failed: ${error}`);
      }
    },
  });

  const autoTitleMachine = createAutoTitleMachine((target, fresh) => {
    opts.onAutoTitle()?.(target, fresh);
  });

  const headerTitle = (): string => {
    if (opts.sessionId() === null) {
      return 'New thread';
    }
    const custom = (opts.sessionTitle() ?? '').trim();
    return custom !== '' ? custom : 'Untitled thread';
  };

  const enabledProviders = createMemo<readonly CanvasACPDiscovery[]>(() =>
    discovery().filter((entry) => entry.enabled),
  );
  const allProvidersDisabled = createMemo<boolean>(
    () => discovery().length > 0 && enabledProviders().length === 0,
  );
  const modelOptions = createMemo<readonly ModelPickerOption[]>(() =>
    models().map((entry) => ({
      value: entry.id,
      label: entry.label,
      reasoningMode: entry.reasoningMode,
      reasoningLevels: entry.reasoningLevels,
      family: entry.family,
      familyLabel: entry.familyLabel,
      reasoning: entry.reasoning,
    })),
  );
  const providerOptions = createMemo<readonly { value: string; label: string }[]>(() => {
    if (discovery().length === 0) {
      return CANVAS_ACP_PROVIDERS.map((entry) => ({ value: entry, label: providerLabel(entry) }));
    }
    return enabledProviders()
      .filter((entry) => isCanvasACPProvider(entry.provider))
      .map((entry) => ({
        value: entry.provider,
        label: providerLabel(normalizeCanvasACPProvider(entry.provider)),
      }));
  });
  const thinkingOptions = createMemo<readonly { value: string; label: string }[]>(() =>
    ACP_THINKING_OPTIONS.map((entry) => ({ value: entry.value, label: entry.label })),
  );

  const canSend = (): boolean =>
    (draft().trim() !== '' || attachments().length > 0) &&
    !sending() &&
    !starting() &&
    !allProvidersDisabled() &&
    models().length > 0;

  const turnCount = createMemo((): number => {
    let count = 0;
    for (const entry of events()) {
      if (entry.role === 'user' || entry.label === 'You') {
        count += 1;
      }
    }
    return count;
  });

  const threadTokensEst = createMemo((): number => {
    let total = 0;
    for (const entry of events()) {
      total += entry.body.length;
    }
    return total === 0 ? 0 : Math.ceil(total / 4);
  });

  const currentTurnGroups = createMemo((): readonly StreamStepGroup[] => {
    const items = coalesceStreamItemsShared(events(), { streaming: sending() });
    const out: StreamStepGroup[] = [];
    for (let i = items.length - 1; i >= 0; i -= 1) {
      const item = items[i];
      if (item === undefined) {
        continue;
      }
      if (!isStepGroup(item) && (item.role === 'user' || item.label === 'You')) {
        break;
      }
      if (isStepGroup(item)) {
        out.unshift(item);
      }
    }
    return out;
  });

  const liveStatus = createMemo(() => {
    const base = deriveLiveStreamStatus(events(), currentTurnGroups(), sending(), starting());
    const focus = liveFocus();
    if (sending() && focus !== null && focus.trim() !== '') {
      return { ...base, active: true, phaseLabel: focus.trim() };
    }
    return base;
  });

  const clearComposerTransient = (): void => {
    setDraft('');
    setAttachments([]);
    setQuestionRecs({});
    setQuestionRecLoading({});
  };

  return {
    events,
    setEvents,
    draft,
    setDraft,
    attachments,
    setAttachments,
    provider,
    setProvider,
    discovery,
    setDiscovery,
    modelsByProvider,
    loadedProviders,
    loadingProviders,
    models,
    setModels,
    setModelsForProvider,
    setProviderModelsLoading,
    resetModelsCache,
    modelsLoading,
    modelsLoaded,
    model,
    setModel,
    defaultAgent,
    setDefaultAgent,
    defaultAccessMode,
    setDefaultAccessMode,
    agent,
    setAgent,
    accessMode,
    setAccessMode,
    thinkingLevel,
    setThinkingLevel,
    starting,
    setStarting,
    loadError,
    setLoadError,
    renaming,
    setRenaming,
    renameDraft,
    setRenameDraft,
    pendingQuestions,
    setPendingQuestions,
    pendingPermissions,
    setPendingPermissions,
    questionRecs,
    setQuestionRecs,
    questionRecLoading,
    setQuestionRecLoading,
    appliedPatchIds,
    setAppliedPatchIds,
    liveUsage,
    setLiveUsage,
    todos,
    setTodos,
    liveFocus,
    setLiveFocus,
    worktreeNewThread,
    setWorktreeNewThread,
    flags,
    sending,
    setSendingForSession,
    deleteChatGate,
    promptReplyMachine,
    autoTitleMachine,
    headerTitle,
    allProvidersDisabled,
    modelOptions,
    providerOptions,
    thinkingOptions,
    canSend,
    turnCount,
    threadTokensEst,
    liveStatus,
    clearComposerTransient,
  };
}

export type ChatCenterStateStore = ReturnType<typeof useChatCenterState>;
