import type { AgentStreamEvent } from '../agent-stream-console';
import { htmlRenderSafeBody, isHtmlRenderTool } from '../html-render-events';
import { parseStepBody } from '../stream-live-status';
import { formatStepDuration, maxIsoTimestamp } from '../work-summary';
import {
  isRunningStatus,
  normalizeStatus,
  trimmed,
  type MutableStep,
  type StreamDisplayItem,
  type StreamWorkStep,
} from './types';

function combineBodies(prev: string, next: string): string {
  if (prev === '') {
    return next;
  }
  if (next === '') {
    return prev;
  }
  if (prev === next || prev.includes(next)) {
    return prev;
  }
  if (next.includes(prev)) {
    return next;
  }
  const seen = new Set<string>();
  for (const line of prev.split('\n')) {
    seen.add(line.trim());
  }
  const fresh: string[] = [];
  for (const line of next.split('\n')) {
    const key = line.trim();
    if (key !== '' && !seen.has(key)) {
      seen.add(key);
      fresh.push(line);
    }
  }
  if (fresh.length === 0) {
    return prev;
  }
  return `${prev}\n${fresh.join('\n')}`;
}

/**
 * Strips common MCP/provider prefixes so `mcp__fabrik__subagent_run`,
 * `fabrik_subagent_run`, and `tools.fabrik.subagent_run` all normalize to
 * `subagent_run`. Mirrors Go `normalizeSubagentToolName`
 * (cli/internal/canvasacp/stream_format.go); keep the two in sync.
 */
export function normalizeSubagentToolName(tool: string | undefined): string {
  let name = trimmed(tool).toLowerCase();
  const doubleUnderscore = name.lastIndexOf('__');
  if (doubleUnderscore >= 0) {
    name = name.slice(doubleUnderscore + 2);
  }
  const dot = name.lastIndexOf('.');
  if (dot >= 0) {
    name = name.slice(dot + 1);
  }
  if (name.startsWith('fabrik_')) {
    name = name.slice('fabrik_'.length);
  }
  return name.trim();
}

export function isSubagentToolName(tool: string | undefined): boolean {
  return /^(task|agent|invoke_subagent|subagent|spawn_agent|call_agent|subagent_run)$/u.test(
    normalizeSubagentToolName(tool),
  );
}

export function isSubagentLike(agent: string | undefined, tool: string | undefined): boolean {
  if (trimmed(agent) !== '') {
    return true;
  }
  return isSubagentToolName(tool);
}

export function richerLabel(oldLabel: string, newLabel: string, tool: string | undefined): string {
  const oldT = oldLabel.trim();
  const newT = newLabel.trim();
  if (oldT === '') {
    return newT;
  }
  if (newT === '' || oldT === newT) {
    return oldT;
  }
  const toolLower = trimmed(tool).toLowerCase();
  const oldIsBare = oldT.toLowerCase() === toolLower;
  const newIsBare = newT.toLowerCase() === toolLower;
  if (oldIsBare && !newIsBare) {
    return newT;
  }
  return newT.length > oldT.length ? newT : oldT;
}

export function stepKindFor(event: AgentStreamEvent): MutableStep['stepKind'] {
  if (event.kind === 'thinking') {
    return 'thinking';
  }
  if (event.kind === 'error') {
    return 'error';
  }
  if (event.kind === 'activity') {
    return 'activity';
  }
  if (isSubagentLike(event.agent, event.tool)) {
    return 'subagent';
  }
  return 'tool';
}

export function isStepFinishEvent(event: AgentStreamEvent): boolean {
  return event.kind === 'activity' && trimmed(event.status).toLowerCase() === 'finish';
}

/**
 * True for labels the backend emits when an agent session starts, e.g.
 * "Starting agent", "Claude Code session", "Cursor session", "Antigravity session".
 * Must stay in sync with sessionStartTitle() in cli/internal/canvasacp/stream_decoder.go.
 */
export function isSessionLifecycleLabel(label: string | undefined): boolean {
  const normalized = trimmed(label).toLowerCase();
  return normalized === 'starting agent' || normalized.endsWith(' session');
}

export function isRedundantStepStart(event: AgentStreamEvent, hasSteps: boolean): boolean {
  if (!hasSteps || event.kind !== 'activity' || trimmed(event.status).toLowerCase() !== 'start') {
    return false;
  }
  const label = trimmed(event.label).toLowerCase();
  const body = event.body.trim().toLowerCase();
  return (
    label === 'step' ||
    label.includes('starting agent') ||
    body.includes('starting agent') ||
    (isSessionLifecycleLabel(event.label) && body === '') ||
    (label === '' && body === '')
  );
}

export function isUserEvent(event: AgentStreamEvent): boolean {
  return event.role === 'user' || event.label === 'You';
}

function matchesTaskId(stepTask: string | undefined, incomingTask: string): boolean {
  if (incomingTask === '') {
    return false;
  }
  const a = trimmed(stepTask);
  return a !== '' && a === incomingTask;
}

function matchesToolOrLabel(step: MutableStep, tool: string, label: string): boolean {
  const toolLower = tool.toLowerCase();
  if (toolLower !== '') {
    const stepTool = trimmed(step.tool).toLowerCase();
    if (stepTool !== '' && stepTool === toolLower) {
      return true;
    }
  }
  const labelTrim = label.trim();
  return labelTrim !== '' && step.label.trim().toLowerCase() === labelTrim.toLowerCase();
}

function findMatchingOpen(
  steps: readonly MutableStep[],
  matches: (step: MutableStep) => boolean,
): MutableStep | null {
  for (let i = steps.length - 1; i >= 0; i -= 1) {
    const step = steps[i];
    if (step !== undefined && isRunningStatus(step.status) && matches(step)) {
      return step;
    }
  }
  for (let i = steps.length - 1; i >= 0; i -= 1) {
    const step = steps[i];
    if (step === undefined) {
      continue;
    }
    const found = findMatchingOpen(step.children, matches);
    if (found !== null) {
      return found;
    }
  }
  return null;
}

export function findOpenStep(
  steps: readonly MutableStep[],
  taskId: string,
  tool: string,
  label: string,
): MutableStep | null {
  if (taskId !== '') {
    return findMatchingOpen(steps, (step) => matchesTaskId(step.taskId, taskId));
  }
  return findMatchingOpen(steps, (step) => matchesToolOrLabel(step, tool, label));
}

function collectSteps(steps: readonly MutableStep[], out: MutableStep[]): void {
  for (const step of steps) {
    out.push(step);
    if (step.children.length > 0) {
      collectSteps(step.children, out);
    }
  }
}

/**
 * Resolves the subagent step that owns a nested event.
 *
 * A `parentTaskId`/`taskId` hit wins. Otherwise the event belongs to a subagent
 * step carrying the same `agent`: a still-running one if any, else the most
 * recent one. Only `stepKind === 'subagent'` steps qualify, so a live child
 * event never attaches onto a plain tool step, and a second invocation of the
 * same agent attaches to the step that is running right now instead of an
 * earlier finished sibling.
 */
export function findParentSubagent(
  steps: readonly MutableStep[],
  taskId: string,
  agent: string,
  parentTaskId?: string,
): MutableStep | null {
  const needle = trimmed(parentTaskId ?? taskId);
  if (needle !== '') {
    const found = findStepByTaskIdRecursive(steps, needle);
    if (found !== null) {
      return found;
    }
  }
  const agentLower = trimmed(agent).toLowerCase();
  if (agentLower === '') {
    return null;
  }
  const flat: MutableStep[] = [];
  collectSteps(steps, flat);
  const candidates = flat.filter(
    (step) => step.stepKind === 'subagent' && trimmed(step.agent).toLowerCase() === agentLower,
  );
  for (let i = candidates.length - 1; i >= 0; i -= 1) {
    const step = candidates[i];
    if (step !== undefined && isRunningStatus(step.status)) {
      return step;
    }
  }
  return candidates.at(-1) ?? null;
}

function findStepByTaskIdRecursive(
  steps: readonly MutableStep[],
  needle: string,
): MutableStep | null {
  for (let i = steps.length - 1; i >= 0; i -= 1) {
    const step = steps[i];
    if (step === undefined) {
      continue;
    }
    if (trimmed(step.taskId) === needle) {
      return step;
    }
    if (step.children.length > 0) {
      const found = findStepByTaskIdRecursive(step.children, needle);
      if (found !== null) {
        return found;
      }
    }
  }
  return null;
}

export function freezeStep(step: MutableStep): StreamWorkStep {
  const frozenChildren: StreamWorkStep[] = [];
  for (const child of step.children) {
    frozenChildren.push(freezeStep(child));
  }
  const isRenderStep = isHtmlRenderTool(step.tool ?? step.label);
  const parsed = parseStepBody(
    step.stepKind,
    step.label,
    isRenderStep ? htmlRenderSafeBody(step.body) : step.body,
  );
  const duration =
    parsed.duration ??
    (step.durationMs !== undefined ? formatStepDuration(step.durationMs) : undefined);
  return {
    id: step.id,
    stepKind: step.stepKind,
    label: step.label,
    body: step.body,
    preview: parsed.preview,
    ...(duration !== undefined ? { duration } : {}),
    ...(step.durationMs !== undefined ? { durationMs: step.durationMs } : {}),
    inputSummary: parsed.inputSummary,
    outputBody: parsed.outputBody,
    tool: step.tool,
    toolKind: step.toolKind,
    parentTaskId: step.parentTaskId,
    agent: step.agent,
    taskId: step.taskId,
    edit: step.edit,
    exec: step.exec,
    locations: step.locations,
    status: step.status,
    timestamp: step.timestamp,
    endTimestamp: step.endTimestamp,
    ...(step.htmlRender !== undefined ? { htmlRender: step.htmlRender } : {}),
    role: step.role,
    children: frozenChildren,
  };
}

export function activityLabel(label: string | undefined, body: string): string {
  const clean = trimmed(label);
  if (clean !== '') {
    return clean;
  }
  const text = body.trim();
  return text === '' ? 'activity' : text;
}

export function toMutableStep(event: AgentStreamEvent, status: string): MutableStep {
  return {
    id: event.id,
    stepKind: stepKindFor(event),
    label: (event.label ?? event.kind).trim() === '' ? event.kind : (event.label ?? event.kind),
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
    status,
    timestamp: event.timestamp,
    role: event.role,
    children: [],
  };
}

/** A status that closes a step, so its merging event time is the step's end. */
function isTerminalStatus(status: string): boolean {
  const normalized = normalizeStatus('', status);
  return normalized === 'completed' || normalized === 'failed' || normalized === 'cancelled';
}

export function mergeIntoStep(
  target: MutableStep,
  incoming: AgentStreamEvent,
  nextStatus: string,
): void {
  target.status = nextStatus;
  if (isTerminalStatus(nextStatus)) {
    target.endTimestamp = maxIsoTimestamp(target.endTimestamp, incoming.timestamp);
  }
  target.label = richerLabel(target.label, incoming.label ?? '', target.tool);
  target.body = combineBodies(target.body, incoming.body);
  if (trimmed(target.tool) === '' && trimmed(incoming.tool) !== '') {
    target.tool = incoming.tool;
  }
  if (trimmed(target.toolKind) === '' && trimmed(incoming.toolKind) !== '') {
    target.toolKind = incoming.toolKind;
  }
  if (trimmed(target.parentTaskId) === '' && trimmed(incoming.parentTaskId) !== '') {
    target.parentTaskId = incoming.parentTaskId;
  }
  if (target.durationMs === undefined && incoming.durationMs !== undefined) {
    target.durationMs = incoming.durationMs;
  } else if (incoming.durationMs !== undefined) {
    target.durationMs = incoming.durationMs;
  }
  if (incoming.edit !== undefined) {
    target.edit = incoming.edit;
  }
  if (incoming.exec !== undefined) {
    if (target.exec !== undefined) {
      target.exec = {
        ...target.exec,
        ...incoming.exec,
        command: incoming.exec.command ?? target.exec.command,
        cwd: incoming.exec.cwd ?? target.exec.cwd,
      };
    } else {
      target.exec = incoming.exec;
    }
  }
  if (incoming.locations !== undefined && incoming.locations.length > 0) {
    target.locations = incoming.locations;
  }
  if (trimmed(target.agent) === '' && trimmed(incoming.agent) !== '') {
    target.agent = incoming.agent;
  }
  if (trimmed(target.taskId) === '' && trimmed(incoming.taskId) !== '') {
    target.taskId = incoming.taskId;
  }
  if (target.stepKind === 'tool' && isSubagentLike(target.agent, target.tool)) {
    target.stepKind = 'subagent';
  }
}

export function attachLateTokenSummary(out: StreamDisplayItem[], detail: string): boolean {
  for (let i = out.length - 1; i >= 0; i -= 1) {
    const item = out[i];
    if (item === undefined) {
      continue;
    }
    if (item.kind !== 'step_group' && isUserEvent(item)) {
      return false;
    }
    if (item.kind === 'step_group') {
      const nextToken =
        item.tokenSummary.trim() === '' ? detail : `${item.tokenSummary} · ${detail}`;
      out[i] = { ...item, tokenSummary: nextToken };
      return true;
    }
  }
  return false;
}

export function finalizeRunningSteps(steps: readonly MutableStep[], terminalStatus: string): void {
  for (const step of steps) {
    if (isRunningStatus(step.status)) {
      step.status = terminalStatus;
    }
    if (step.children.length > 0) {
      finalizeRunningSteps(step.children, terminalStatus);
    }
  }
}
