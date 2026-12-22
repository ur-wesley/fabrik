import { Events } from '@wailsio/runtime';
import {
  For,
  Show,
  createEffect,
  createMemo,
  createSignal,
  onCleanup,
  splitProps,
  untrack,
  type JSX,
} from 'solid-js';
import { toast } from 'solid-sonner';
import { DelegatedThreadCard } from '../../components/agent-stream/delegated-thread-card';
import {
  LivingPlanCard,
  livingPlanFromMarkdownEvents,
  livingPlanFromPatchEvents,
  type LivingPlan,
} from '../../components/agent-stream/living-plan-card';
import type { AgentStreamEvent } from '../../components/agent-stream/agent-stream-console';
import { Badge } from '../../components/ui/badge';
import { Button } from '../../components/ui/button';
import { api } from '../../lib/api';
import {
  CANVAS_EVENT_CHAT_CONTINUATION,
  CANVAS_EVENT_CHAT_PROMPT_FORWARDED,
  type DelegatedTask,
  type ForwardedPrompt,
} from '../../types/canvas';
import { collectLatestPendingPatches } from './build-flow/pending-patches';
import { InteractivePermissionCard, InteractiveQuestionCard } from './interactive-prompt-card';

export interface ChatCockpitStripProps {
  readonly boardId: string | null;
  readonly sessionId: string | null;
  readonly events: readonly AgentStreamEvent[];
  readonly appliedPatchIds: ReadonlySet<string>;
  readonly agent?: string;
  readonly busy?: boolean;
  readonly onBuildInNewChat?: () => void;
  readonly onBuildHere?: () => void;
  readonly onSyncToCanvas?: () => void;
  readonly onAcceptPlan?: () => void;
  readonly onAcceptAndBuild?: () => void;
  readonly onFocusMiniCanvas?: () => void;
  readonly onInspectDiff?: (jobId: string) => void;
  readonly onInspectDelegate?: (task: DelegatedTask) => void;
}

function isPlainRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === 'object' && value !== null && !Array.isArray(value);
}

/** Session id of a `canvas-chat-prompt-forwarded` envelope; undefined when it is not one. */
function parsePromptForwardedEnvelope(raw: unknown): { readonly session_id: string } | undefined {
  if (!isPlainRecord(raw)) {
    return undefined;
  }
  const sessionId: unknown = raw['session_id'];
  if (typeof sessionId !== 'string' || sessionId === '') {
    return undefined;
  }
  return { session_id: sessionId };
}

/** Session id of a `canvas-chat-continuation` circuit-breaker envelope; undefined otherwise. */
function parseContinuationBreakerEnvelope(
  raw: unknown,
): { readonly session_id: string } | undefined {
  if (!isPlainRecord(raw)) {
    return undefined;
  }
  const sessionId: unknown = raw['session_id'];
  if (typeof sessionId !== 'string' || sessionId === '') {
    return undefined;
  }
  if (raw['paused_reason'] !== 'circuit_breaker') {
    return undefined;
  }
  return { session_id: sessionId };
}

function sourceLabel(prompt: ForwardedPrompt): string {
  const kind = prompt.source_kind.trim().toLowerCase();
  const id = prompt.source_id.trim();
  const short = id.length > 8 ? id.slice(0, 8) : id;
  if (kind === 'job') {
    return `Build job ${short}`;
  }
  if (kind === 'delegate') {
    return `Subagent ${short}`;
  }
  return short === '' ? prompt.source_kind : `${prompt.source_kind} ${short}`;
}

/** Ordered per-field answers for `replyChatForwardedQuestion` (one entry per question field). */
export function toForwardedAnswers(
  fields: readonly { readonly key: string }[],
  answers: Record<string, unknown>,
): (string[] | null)[] {
  return fields.map((field) => {
    const value: unknown = answers[field.key];
    if (Array.isArray(value)) {
      return value.map((entry) => String(entry));
    }
    if (value === null || value === undefined) {
      return null;
    }
    if (typeof value === 'string') {
      return value === '' ? null : [value];
    }
    if (typeof value === 'number' || typeof value === 'boolean') {
      return [String(value)];
    }
    return null;
  });
}

interface ForwardedPromptCardProps {
  readonly prompt: ForwardedPrompt;
  readonly onReplyQuestion: (
    prompt: ForwardedPrompt,
    answers: Record<string, unknown>,
  ) => Promise<void>;
  readonly onReplyPermission: (
    prompt: ForwardedPrompt,
    outcome: 'once' | 'always' | 'reject',
  ) => Promise<void>;
  readonly onDismissQuestion: (prompt: ForwardedPrompt) => Promise<void>;
}

/** Pending child/job prompt rendered inline with a source badge (`Build job <id>` …). */
export function ForwardedPromptCard(props: ForwardedPromptCardProps): JSX.Element {
  const [local] = splitProps(props, [
    'prompt',
    'onReplyQuestion',
    'onReplyPermission',
    'onDismissQuestion',
  ]);
  const [busy, setBusy] = createSignal(false);
  let submitting = false;

  const startSubmit = (): boolean => {
    if (submitting) {
      return false;
    }
    submitting = true;
    setBusy(true);
    return true;
  };

  const finishSubmit = (): void => {
    submitting = false;
    setBusy(false);
  };

  const handleSubmit = (_formID: string, answers: Record<string, unknown>): void => {
    if (!startSubmit()) {
      return;
    }
    const prompt = local.prompt;
    void local.onReplyQuestion(prompt, answers).finally(finishSubmit);
  };

  const handleDismiss = (): void => {
    if (!startSubmit()) {
      return;
    }
    const prompt = local.prompt;
    void local.onDismissQuestion(prompt).finally(finishSubmit);
  };

  const handlePermission = (decision: 'once' | 'always' | 'reject'): void => {
    if (!startSubmit()) {
      return;
    }
    const prompt = local.prompt;
    void local.onReplyPermission(prompt, decision).finally(finishSubmit);
  };

  return (
    <div class="flex flex-col gap-1">
      <span class="flex items-center gap-1.5 text-meta text-muted">
        <span class="i-mdi-call-received size-3.5 shrink-0" aria-hidden="true" />
        <span class="min-w-0 flex-1 truncate">Forwarded prompt · {sourceLabel(local.prompt)}</span>
        <Badge variant="info">{local.prompt.kind}</Badge>
      </span>
      <Show when={local.prompt.question} keyed>
        {(question) => (
          <InteractiveQuestionCard
            question={question}
            busy={busy()}
            onSubmit={handleSubmit}
            onReject={handleDismiss}
          />
        )}
      </Show>
      <Show when={local.prompt.permission} keyed>
        {(permission) => (
          <InteractivePermissionCard
            permission={permission}
            busy={busy()}
            onReply={(_requestID, decision) => handlePermission(decision)}
          />
        )}
      </Show>
    </div>
  );
}

function makePlanEntry(plan: LivingPlan, source: 'patch' | 'markdown') {
  return {
    plan,
    source,
    signature: `${source}:${plan.title}:${plan.tasks.map((t) => t.title).join('|')}`,
  };
}

/**
 * Inline thread cockpit strip: forwarded child/job prompts, the auto-continue
 * circuit-breaker resume, the draft plan card, live build runs and delegated
 * subagents. Each card hides itself when it has nothing to show, so the strip
 * collapses to zero height on quiet threads.
 */
export function ChatCockpitStrip(props: ChatCockpitStripProps): JSX.Element {
  const [local] = splitProps(props, [
    'boardId',
    'sessionId',
    'events',
    'appliedPatchIds',
    'agent',
    'busy',
    'onBuildInNewChat',
    'onBuildHere',
    'onSyncToCanvas',
    'onAcceptPlan',
    'onAcceptAndBuild',
    'onFocusMiniCanvas',
    'onInspectDiff',
    'onInspectDelegate',
  ]);
  const [forwarded, setForwarded] = createSignal<readonly ForwardedPrompt[]>([]);
  const [circuitBroken, setCircuitBroken] = createSignal(false);
  const [resuming, setResuming] = createSignal(false);
  const [planMinimizedOverrides, setPlanMinimizedOverrides] = createSignal<
    ReadonlyMap<string, boolean>
  >(new Map());
  const [dismissedPlanKeys, setDismissedPlanKeys] = createSignal<ReadonlySet<string>>(new Set());

  const [minimizedDelegateSessions, setMinimizedDelegateSessions] = createSignal<
    ReadonlySet<string>
  >(new Set());

  const planSessionKey = (): string => `${local.boardId ?? ''}::${local.sessionId ?? '__draft__'}`;

  const delegatesMinimized = (): boolean => minimizedDelegateSessions().has(planSessionKey());

  const handlePlanMinimizedChange = (minimized: boolean): void => {
    const key = planSessionKey();
    setPlanMinimizedOverrides((prev) => new Map(prev).set(key, minimized));
  };
  const handleDelegatesMinimizedChange = (minimized: boolean): void => {
    const key = planSessionKey();
    setMinimizedDelegateSessions((prev) => {
      const next = new Set(prev);
      if (minimized) next.add(key);
      else next.delete(key);
      return next;
    });
  };
  const planEntry = createMemo(() => {
    const pending = collectLatestPendingPatches(local.events, local.appliedPatchIds);
    if (pending.length > 0) {
      const ids = new Set(pending.map((entry) => entry.eventId));
      const fromPatches = livingPlanFromPatchEvents(
        local.events.filter((event) => event.kind === 'patch' && ids.has(event.id)),
      );
      if (fromPatches !== null) return makePlanEntry(fromPatches, 'patch');
    }
    if ((local.agent ?? '') === 'architect' || (local.agent ?? '') === 'plan') {
      const fromMd = livingPlanFromMarkdownEvents(local.events);
      if (fromMd !== null) return makePlanEntry(fromMd, 'markdown');
    }
    return null;
  });
  const visiblePlanEntry = createMemo(() => {
    const entry = planEntry();
    if (entry === null) return null;
    return dismissedPlanKeys().has(`${planSessionKey()}::${entry.signature}`) ? null : entry;
  });
  const planMinimized = (): boolean =>
    planMinimizedOverrides().get(planSessionKey()) ?? visiblePlanEntry()?.source === 'markdown';
  const handleDismissPlan = (): void => {
    const entry = visiblePlanEntry();
    if (entry === null) return;
    const dismissKey = `${planSessionKey()}::${entry.signature}`;
    setDismissedPlanKeys((prev) => new Set(prev).add(dismissKey));
  };

  const loadForwarded = async (bid: string, sid: string): Promise<void> => {
    if (bid === '' || sid === '') {
      setForwarded([]);
      return;
    }
    const result = await api.listChatForwardedPrompts(bid, sid);
    if (result.isOk()) {
      setForwarded(result.value);
    }
  };

  createEffect(() => {
    const bid = local.boardId ?? '';
    const sid = local.sessionId ?? '';
    setCircuitBroken(false);
    if (bid === '' || sid === '') {
      setForwarded([]);
      return;
    }
    untrack(() => {
      void loadForwarded(bid, sid);
    });
  });

  createEffect(() => {
    const sid = local.sessionId;
    if (sid === null || sid === '') {
      return;
    }
    const bid = local.boardId ?? '';
    let off: (() => void) | undefined;
    try {
      off = Events.On(CANVAS_EVENT_CHAT_PROMPT_FORWARDED, (payload) => {
        const data = parsePromptForwardedEnvelope(payload.data);
        if (data === undefined || data.session_id !== sid) {
          return;
        }
        void loadForwarded(bid, sid);
      });
    } catch {
      /* browser / unit test runtime: no Wails event bus */
    }
    onCleanup(() => {
      try {
        off?.();
      } catch {
        /* ignore cleanup in non-Wails runtimes */
      }
    });
  });

  createEffect(() => {
    const sid = local.sessionId;
    if (sid === null || sid === '') {
      return;
    }
    let off: (() => void) | undefined;
    try {
      off = Events.On(CANVAS_EVENT_CHAT_CONTINUATION, (payload) => {
        const data = parseContinuationBreakerEnvelope(payload.data);
        if (data === undefined || data.session_id !== sid) {
          return;
        }
        setCircuitBroken(true);
      });
    } catch {
      /* browser / unit test runtime: no Wails event bus */
    }
    onCleanup(() => {
      try {
        off?.();
      } catch {
        /* ignore cleanup in non-Wails runtimes */
      }
    });
  });

  // A new turn (the user sent a message, or the resumed turn started) clears
  // the breaker notice: the thread is moving again.
  createEffect(() => {
    if (local.busy === true) {
      setCircuitBroken(false);
    }
  });

  const handleResumeAutoContinue = async (): Promise<void> => {
    const sid = local.sessionId;
    if (sid === null || sid === '' || resuming()) {
      return;
    }
    setResuming(true);
    try {
      const result = await api.canvasChatResumeAutoContinue(sid);
      if (result.isOk()) {
        setCircuitBroken(false);
      } else {
        toast.error(`Continue failed: ${result.error.message}`);
      }
    } finally {
      setResuming(false);
    }
  };

  const removePrompt = (requestId: string): void => {
    setForwarded((prev) => prev.filter((entry) => entry.request_id !== requestId));
  };

  const handleReplyQuestion = async (
    prompt: ForwardedPrompt,
    answers: Record<string, unknown>,
  ): Promise<void> => {
    const bid = local.boardId;
    const sid = local.sessionId;
    if (bid === null || bid === '' || sid === null || sid === '') {
      return;
    }
    const fields = prompt.question?.fields ?? [];
    const result = await api.replyChatForwardedQuestion(
      bid,
      sid,
      prompt.request_id,
      toForwardedAnswers(fields, answers),
    );
    if (result.isOk()) {
      removePrompt(prompt.request_id);
    }
  };

  const handleDismissQuestion = async (prompt: ForwardedPrompt): Promise<void> => {
    const bid = local.boardId;
    const sid = local.sessionId;
    if (bid === null || bid === '' || sid === null || sid === '') {
      return;
    }
    const result = await api.replyChatForwardedQuestion(bid, sid, prompt.request_id, null);
    if (result.isOk()) {
      removePrompt(prompt.request_id);
    }
  };

  const handleReplyPermission = async (
    prompt: ForwardedPrompt,
    outcome: 'once' | 'always' | 'reject',
  ): Promise<void> => {
    const bid = local.boardId;
    const sid = local.sessionId;
    if (bid === null || bid === '' || sid === null || sid === '') {
      return;
    }
    const result = await api.replyChatForwardedPermission(bid, sid, prompt.request_id, outcome);
    if (result.isOk()) {
      removePrompt(prompt.request_id);
    }
  };

  const hasSession = (): boolean =>
    local.boardId !== null &&
    local.boardId !== '' &&
    local.sessionId !== null &&
    local.sessionId !== '';

  return (
    <div class="pointer-events-auto mx-auto flex w-full max-w-3xl flex-col gap-1.5">
      <For each={forwarded()}>
        {(prompt) => (
          <ForwardedPromptCard
            prompt={prompt}
            onReplyQuestion={handleReplyQuestion}
            onReplyPermission={handleReplyPermission}
            onDismissQuestion={handleDismissQuestion}
          />
        )}
      </For>
      <Show when={circuitBroken() && hasSession()}>
        <div data-testid="auto-continue-resume" class="flex items-center gap-2 px-1">
          <span
            class="i-mdi-pause-octagon-outline size-3.5 shrink-0 text-muted"
            aria-hidden="true"
          />
          <span class="min-w-0 flex-1 truncate text-meta text-muted">
            Auto-continue paused · send a message or press Continue
          </span>
          <Button
            size="sm"
            variant="ghost"
            disabled={resuming()}
            onClick={() => void handleResumeAutoContinue()}
          >
            {resuming() ? 'Continuing…' : 'Continue'}
          </Button>
        </div>
      </Show>
      <Show when={visiblePlanEntry()}>
        {(entry) => (
          <LivingPlanCard
            plan={entry().plan}
            busy={local.busy}
            minimized={planMinimized()}
            onMinimizedChange={handlePlanMinimizedChange}
            onDismiss={handleDismissPlan}
            onBuildInNewChat={local.onBuildInNewChat}
            onBuildHere={local.onBuildHere}
            onSyncToCanvas={local.onSyncToCanvas}
            onAcceptPlan={local.onAcceptPlan}
            onAcceptAndBuild={local.onAcceptAndBuild}
            onFocusMiniCanvas={local.onFocusMiniCanvas}
          />
        )}
      </Show>
      <Show when={hasSession()}>
        <DelegatedThreadCard
          boardId={local.boardId ?? ''}
          parentSessionId={local.sessionId ?? ''}
          busy={local.busy}
          minimized={delegatesMinimized()}
          onMinimizedChange={handleDelegatesMinimizedChange}
          onInspect={local.onInspectDelegate}
        />
      </Show>
    </div>
  );
}
