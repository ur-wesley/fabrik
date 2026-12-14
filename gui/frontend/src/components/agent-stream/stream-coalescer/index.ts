import type { AgentStreamEvent } from '../agent-stream-console';
import { isHtmlRenderTool, type HtmlRenderRef } from '../html-render-events';
import { minIsoTimestamp } from '../work-summary';
import { buildStepGroup } from './group-summary';
import {
  activityLabel,
  attachLateTokenSummary,
  finalizeRunningSteps,
  findOpenStep,
  findParentSubagent,
  isRedundantStepStart,
  isStepFinishEvent,
  isSubagentToolName,
  isUserEvent,
  mergeIntoStep,
  richerLabel,
  toMutableStep,
} from './step-helpers';
import {
  isRunningStatus,
  isStepGroup,
  joinThinkingBlocks,
  trimmed,
  type CoalesceStreamOptions,
  type MutableStep,
  type StreamDisplayItem,
  type TurnDisplayItem,
} from './types';

export {
  isAssistantTurn,
  isErrorStatus,
  isRunningStatus,
  isStepGroup,
  joinThinkingBlocks,
  type AssistantTurn,
  type CoalesceStreamOptions,
  type StepGroupPhase,
  type StreamDisplayItem,
  type StreamStepGroup,
  type StreamToolCount,
  type StreamWorkStep,
  type TurnDisplayItem,
} from './types';

interface CoalesceState {
  readonly out: StreamDisplayItem[];
  work: MutableStep[];
  tokens: string[];
  /** Published pages, held back so a page never splits the work fold around it. */
  pages: StreamDisplayItem[];
  lastPushedThinkingStep: MutableStep | null;
  lastThinkingHadExplicitStatus: boolean;
}

function appendThinkingToStep(
  target: MutableStep,
  event: AgentStreamEvent,
  state: CoalesceState,
  hasExplicitStatus: boolean,
): void {
  target.body = joinThinkingBlocks(target.body, event.body);
  if (trimmed(target.label) === '') {
    target.label = trimmed(event.label) !== '' ? (event.label ?? 'Thinking') : 'Thinking';
  } else {
    target.label = richerLabel(target.label, event.label ?? '', target.tool);
  }
  state.lastPushedThinkingStep = target;
  state.lastThinkingHadExplicitStatus = state.lastThinkingHadExplicitStatus || hasExplicitStatus;
}

function handleThinkingEvent(event: AgentStreamEvent, state: CoalesceState): void {
  if (event.body.trim() === '') {
    return;
  }
  const hasExplicitStatus = trimmed(event.status) !== '';
  const status = hasExplicitStatus ? (event.status ?? 'done') : 'done';
  const parent = findParentSubagent(
    state.work,
    trimmed(event.taskId),
    trimmed(event.agent),
    trimmed(event.parentTaskId ?? ''),
  );
  if (parent !== null) {
    const lastChild = parent.children[parent.children.length - 1];
    if (lastChild !== undefined && lastChild.stepKind === 'thinking') {
      appendThinkingToStep(lastChild, event, state, hasExplicitStatus);
      return;
    }
    const child = toMutableStep(event, status);
    parent.children.push(child);
    state.lastPushedThinkingStep = child;
    state.lastThinkingHadExplicitStatus = hasExplicitStatus;
    return;
  }
  const last = state.work[state.work.length - 1];
  if (last !== undefined && last.stepKind === 'thinking') {
    appendThinkingToStep(last, event, state, hasExplicitStatus);
    return;
  }
  const step = toMutableStep(event, status);
  state.work.push(step);
  state.lastPushedThinkingStep = step;
  state.lastThinkingHadExplicitStatus = hasExplicitStatus;
}

function handleToolStartEvent(event: AgentStreamEvent, state: CoalesceState): void {
  const taskId = trimmed(event.taskId);
  const nextStatus = trimmed(event.status) !== '' ? (event.status ?? 'running') : 'running';
  if (taskId !== '') {
    const existing = findOpenStep(
      state.work,
      taskId,
      trimmed(event.tool).toLowerCase(),
      trimmed(event.label),
    );
    if (existing !== null) {
      mergeIntoStep(existing, event, nextStatus);
      return;
    }
  }
  const agent = trimmed(event.agent);
  const isLauncher = isSubagentToolName(event.tool) || (agent !== '' && trimmed(event.tool) === '');
  if (!isLauncher) {
    const parent = findParentSubagent(state.work, taskId, agent, trimmed(event.parentTaskId ?? ''));
    if (parent !== null) {
      const child = toMutableStep(event, nextStatus);
      child.stepKind = 'tool';
      parent.children.push(child);
      return;
    }
  }
  state.work.push(toMutableStep(event, nextStatus));
}

function handleToolEndOrErrorEvent(event: AgentStreamEvent, state: CoalesceState): void {
  const taskId = trimmed(event.taskId);
  const tool = trimmed(event.tool).toLowerCase();
  const label = trimmed(event.label);
  const defaultStatus = event.kind === 'tool_end' ? 'done' : 'error';
  const resolvedStatus =
    trimmed(event.status) !== '' ? (event.status ?? defaultStatus) : defaultStatus;
  const open = findOpenStep(state.work, taskId, tool, label);
  if (open !== null) {
    mergeIntoStep(open, event, resolvedStatus);
    return;
  }
  if (!isStepFinishEvent(event) && event.kind === 'error' && taskId === '' && tool === '') {
    state.work.push(toMutableStep(event, 'error'));
    return;
  }
  const agent = trimmed(event.agent);
  const isLauncher = isSubagentToolName(event.tool) || (agent !== '' && tool === '');
  if (!isLauncher) {
    const parent = findParentSubagent(state.work, taskId, agent, trimmed(event.parentTaskId ?? ''));
    if (parent !== null) {
      const child = toMutableStep(event, resolvedStatus);
      child.stepKind = event.kind === 'error' ? 'error' : 'tool';
      parent.children.push(child);
      return;
    }
  }
  state.work.push(toMutableStep(event, resolvedStatus));
}

/**
 * Names the page on the tool step that published it, so its one-line note can show the title
 * the backend reported instead of anything the provider put in the tool output.
 */
function attachHtmlRenderToStep(steps: readonly MutableStep[], ref: HtmlRenderRef): boolean {
  for (let i = steps.length - 1; i >= 0; i -= 1) {
    const step = steps[i];
    if (step === undefined) {
      continue;
    }
    if (attachHtmlRenderToStep(step.children, ref)) {
      return true;
    }
    if (isHtmlRenderTool(step.tool ?? step.label) && step.htmlRender === undefined) {
      step.htmlRender = ref;
      return true;
    }
  }
  return false;
}

function handleActivityEvent(event: AgentStreamEvent, state: CoalesceState): void {
  if (isStepFinishEvent(event)) {
    const detail = event.body.trim();
    if (detail === '') {
      return;
    }
    if (state.work.length > 0) {
      state.tokens.push(detail);
    } else {
      attachLateTokenSummary(state.out, detail);
    }
    return;
  }
  if (isRedundantStepStart(event, state.work.length > 0)) {
    return;
  }
  const step: MutableStep = {
    id: event.id,
    stepKind: 'activity',
    label: activityLabel(event.label, event.body),
    body: event.body,
    tool: event.tool,
    toolKind: event.toolKind,
    parentTaskId: event.parentTaskId,
    durationMs: event.durationMs,
    edit: event.edit,
    exec: event.exec,
    locations: event.locations,
    agent: event.agent,
    taskId: event.taskId,
    status: trimmed(event.status) !== '' ? (event.status ?? 'activity') : 'activity',
    timestamp: event.timestamp,
    role: event.role,
    children: [],
  };
  const parent = findParentSubagent(
    state.work,
    trimmed(event.taskId),
    trimmed(event.agent),
    trimmed(event.parentTaskId ?? ''),
  );
  if (parent !== null) {
    parent.children.push(step);
    return;
  }
  state.work.push(step);
}

export function coalesceStreamItems(
  events: readonly AgentStreamEvent[],
  options?: CoalesceStreamOptions,
): readonly StreamDisplayItem[] {
  const state: CoalesceState = {
    out: [],
    work: [],
    tokens: [],
    pages: [],
    lastPushedThinkingStep: null,
    lastThinkingHadExplicitStatus: false,
  };

  const flush = (isFinalFlush = false): void => {
    if (
      isFinalFlush &&
      options?.streaming === true &&
      state.work.length > 0 &&
      state.lastPushedThinkingStep !== null &&
      !state.lastThinkingHadExplicitStatus &&
      !state.work.some((step) => isRunningStatus(step.status)) &&
      trimmed(state.lastPushedThinkingStep.status) === 'done'
    ) {
      state.lastPushedThinkingStep.status = 'running';
    }
    if (options?.streaming === false) {
      finalizeRunningSteps(state.work, 'cancelled');
    }
    const group = buildStepGroup(state.work, state.tokens);
    if (group !== null) {
      state.out.push(group);
    }
    // Pages follow the fold they were reported after, in arrival order.
    for (const page of state.pages) {
      state.out.push(page);
    }
    state.pages = [];
    state.work = [];
    state.tokens = [];
    state.lastPushedThinkingStep = null;
    state.lastThinkingHadExplicitStatus = false;
  };

  for (const event of events) {
    if (event.kind === 'todos' || event.kind === 'focus') {
      continue;
    }
    if (event.kind === 'compaction') {
      flush();
      state.out.push({
        ...event,
        status: isRunningStatus(event.status) ? 'running' : 'completed',
        body: event.body ?? '',
      });
      continue;
    }
    if (isUserEvent(event) || event.kind === 'text' || event.kind === 'patch') {
      flush();
      state.out.push(event);
      continue;
    }
    if (event.kind === 'html_render') {
      // A page names the step that published it and waits for that fold, so it never renders
      // a row of its own and never splits the work the turn did in two.
      const ref = event.htmlRender;
      if (ref !== undefined) {
        attachHtmlRenderToStep(state.work, ref);
      }
      if (state.work.length === 0 && state.tokens.length === 0) {
        state.out.push(event);
      } else {
        state.pages.push(event);
      }
      continue;
    }
    if (event.kind === 'thinking') {
      handleThinkingEvent(event, state);
      continue;
    }
    state.lastPushedThinkingStep = null;
    state.lastThinkingHadExplicitStatus = false;
    if (event.kind === 'tool_start') {
      handleToolStartEvent(event, state);
      continue;
    }
    if (event.kind === 'tool_end' || event.kind === 'error') {
      handleToolEndOrErrorEvent(event, state);
      continue;
    }
    if (event.kind === 'activity') {
      handleActivityEvent(event, state);
      continue;
    }
    flush();
    state.out.push(event);
  }
  flush(true);
  return state.out;
}

interface SharedCoalesceEntry {
  live?: readonly StreamDisplayItem[];
  settled?: readonly StreamDisplayItem[];
}

// Keyed by event-array identity: the stream console, the chat center state and
// the context sidebar all read the same `events()` array, so one coalesce pass
// serves every consumer instead of three.
const sharedCoalesceCache = new WeakMap<readonly AgentStreamEvent[], SharedCoalesceEntry>();

/**
 * Memoized `coalesceStreamItems` shared by every consumer of one event array.
 * Suggested-action events are dropped before coalescing, exactly how the stream
 * console renders them, so all consumers group steps identically.
 */
export function coalesceStreamItemsShared(
  events: readonly AgentStreamEvent[],
  options?: CoalesceStreamOptions,
): readonly StreamDisplayItem[] {
  const streaming = options?.streaming === true;
  let entry = sharedCoalesceCache.get(events);
  if (entry === undefined) {
    entry = {};
    sharedCoalesceCache.set(events, entry);
  }
  const cached = streaming ? entry.live : entry.settled;
  if (cached !== undefined) {
    return cached;
  }
  const source = events.some((event) => event.kind === 'suggested_actions')
    ? events.filter((event) => event.kind !== 'suggested_actions')
    : events;
  const items = coalesceStreamItems(source, { streaming });
  if (streaming) {
    entry.live = items;
  } else {
    entry.settled = items;
  }
  return items;
}

export function groupAssistantTurns(
  items: readonly StreamDisplayItem[],
  options?: { readonly streaming?: boolean },
): readonly TurnDisplayItem[] {
  const out: TurnDisplayItem[] = [];
  let bucket: StreamDisplayItem[] = [];
  let lastUserPromptAt: string | undefined;
  let lastUserMessageId: string | undefined;

  const flushAssistant = (isTrailing = false): void => {
    if (bucket.length === 0) {
      return;
    }
    const first = bucket[0];
    const id = first !== undefined ? first.id : `turn-${out.length}`;
    let timestamp: string | undefined;
    let startedAt: string | undefined;
    let endedAt: string | undefined;
    let isLive = isTrailing && options?.streaming === true;
    const prose: string[] = [];
    for (const part of bucket) {
      if (isStepGroup(part)) {
        if (part.running) {
          isLive = true;
        }
        startedAt ??= part.startedAt;
        if (part.endedAt !== undefined) {
          endedAt = part.endedAt;
        }
        continue;
      }
      timestamp ??= part.timestamp;
      if (part.label === 'Assistant live') {
        isLive = true;
      }
      if (part.kind === 'text' && part.body.trim() !== '') {
        prose.push(part.body.trim());
      }
      if (part.timestamp !== undefined) {
        startedAt ??= part.timestamp;
        endedAt = part.timestamp;
      }
    }
    // A turn made only of step groups has no direct event timestamp; use its first step start.
    timestamp ??= startedAt;
    startedAt ??= timestamp;
    endedAt ??= timestamp;
    if (lastUserPromptAt !== undefined) {
      startedAt = minIsoTimestamp(startedAt, lastUserPromptAt);
    }
    out.push({
      kind: 'assistant_turn',
      id,
      parts: bucket,
      ...(lastUserMessageId !== undefined ? { userMessageId: lastUserMessageId } : {}),
      timestamp,
      startedAt,
      endedAt,
      isLive,
      copyText: prose.join('\n\n'),
    });
    bucket = [];
  };

  for (const item of items) {
    if (!isStepGroup(item) && isUserEvent(item)) {
      flushAssistant();
      if (item.timestamp !== undefined && item.timestamp.trim() !== '') {
        lastUserPromptAt = item.timestamp;
      }
      const messageId = trimmed(item.messageId);
      lastUserMessageId = messageId !== '' ? messageId : undefined;
      out.push(item);
      continue;
    }
    bucket.push(item);
  }
  flushAssistant(true);
  return out;
}
