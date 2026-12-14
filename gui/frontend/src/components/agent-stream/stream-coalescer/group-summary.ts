import { cleanPreviewLine, latestPreviewLine } from '../stream-live-status';
import { htmlRenderTitleForStep, isHtmlRenderTool } from '../html-render-events';
import { collectStepTimestamps, summarizeWorkSteps } from '../work-summary';
import {
  freezeStep,
  isSessionLifecycleLabel,
  isSubagentLike,
  isSubagentToolName,
} from './step-helpers';
import {
  isErrorStatus,
  isRunningStatus,
  trimmed,
  type MutableStep,
  type StepGroupPhase,
  type StreamStepGroup,
  type StreamToolCount,
  type StreamWorkStep,
} from './types';

function flatSteps(steps: readonly MutableStep[]): MutableStep[] {
  const out: MutableStep[] = [];
  for (const step of steps) {
    out.push(step);
    for (const child of step.children) {
      out.push(child);
    }
  }
  return out;
}

function subagentDisplayName(agent: string | undefined, tool: string | undefined): string {
  const rawAgent = trimmed(agent);
  if (rawAgent !== '') {
    return rawAgent;
  }
  const rawTool = trimmed(tool);
  return rawTool !== '' ? rawTool : 'subagent';
}

function collectSubagents(all: readonly MutableStep[], runningOnly: boolean): string[] {
  const out: string[] = [];
  const seen = new Set<string>();
  for (const step of all) {
    if (!isSubagentLike(step.agent, step.tool)) {
      continue;
    }
    if (runningOnly && !isRunningStatus(step.status)) {
      continue;
    }
    const name = subagentDisplayName(step.agent, step.tool);
    const key = name.toLowerCase();
    if (!seen.has(key)) {
      seen.add(key);
      out.push(name);
    }
  }
  return out;
}

function collectToolCounts(all: readonly MutableStep[]): StreamToolCount[] {
  const counts = new Map<string, number>();
  const display = new Map<string, string>();
  for (const step of all) {
    const raw = trimmed(step.tool);
    if (raw === '' || isSubagentToolName(raw)) {
      continue;
    }
    const key = raw.toLowerCase();
    counts.set(key, (counts.get(key) ?? 0) + 1);
    if (!display.has(key)) {
      display.set(key, raw.toLowerCase());
    }
  }
  const out: StreamToolCount[] = [];
  for (const [key, count] of counts.entries()) {
    out.push({ tool: display.get(key) ?? key, count });
  }
  return out.toSorted((a, b) =>
    b.count !== a.count ? b.count - a.count : a.tool.localeCompare(b.tool),
  );
}

function singleToolTarget(only: StreamWorkStep, toolName: string): string {
  // A published page names itself by title; its input is a document, not a target.
  if (isHtmlRenderTool(only.tool ?? only.label)) {
    return htmlRenderTitleForStep(only);
  }
  if (only.inputSummary.trim() !== '') {
    return only.inputSummary.trim();
  }
  const label = only.label.trim();
  return label.toLowerCase() !== toolName.toLowerCase() ? label : '';
}

function buildSummaryHeadline(
  steps: readonly StreamWorkStep[],
  subagents: readonly string[],
): string {
  const only = steps.length === 1 ? steps[0] : undefined;
  if (only !== undefined && only.stepKind === 'thinking' && only.children.length === 0) {
    const snippet = cleanPreviewLine(only.body, 78);
    return snippet !== '' ? `Thought · ${snippet}` : 'Thought';
  }
  if (only !== undefined && only.stepKind === 'tool' && only.children.length === 0) {
    const toolName = trimmed(only.tool) || only.label.trim();
    const target = singleToolTarget(only, toolName);
    return target !== '' ? `${toolName} · ${target}` : toolName;
  }
  if (only !== undefined && only.stepKind === 'subagent') {
    const agentName = subagents[0] ?? (trimmed(only.tool) || 'subagent');
    return `@${agentName} · ${only.label}`;
  }
  if (subagents.length === 1) {
    return `${summarizeWorkSteps(steps)} · @${subagents[0] ?? 'subagent'}`;
  }
  if (subagents.length > 1) {
    return `${summarizeWorkSteps(steps)} · ${subagents.map((name) => `@${name}`).join(', ')}`;
  }
  return summarizeWorkSteps(steps);
}

export function isBarePlaceholderStep(
  step: Pick<MutableStep, 'stepKind' | 'status' | 'label' | 'body'>,
): boolean {
  if (step.stepKind !== 'activity') {
    return false;
  }
  const label = step.label.trim().toLowerCase();
  const body = step.body.trim().toLowerCase();
  // Lifecycle markers are placeholders unless they failed, so a failed "Close session"
  // stays visible. Cancelled stays hidden: finalizeRunningSteps turns an open "start"
  // marker into "cancelled" when streaming ends.
  if (isSessionLifecycleLabel(label)) {
    return body === '' && !isErrorStatus(step.status, step.stepKind);
  }
  const s = trimmed(step.status).toLowerCase();
  if (s !== 'start' && s !== 'running' && s !== 'activity') {
    return false;
  }
  if (label === 'cancelled') {
    return body === '' || body === 'cancelled' || body === 'canceled';
  }
  return (label === 'step' && body === '') || (label === '' && body === '');
}

/**
 * True for a lone step with no expandable content whose label already is the header
 * title. Rendering it as a row would print the same text twice, so the flat header
 * shows it instead.
 */
export function isLoneStepTitledLikeHeader(
  step: StreamWorkStep | undefined,
  title: string,
): boolean {
  return (
    step !== undefined &&
    step.children.length === 0 &&
    step.edit === undefined &&
    step.exec === undefined &&
    step.body.trim() === '' &&
    step.outputBody.trim() === '' &&
    step.label.trim() === title.trim()
  );
}

function idlePhase(running: boolean, hasError: boolean): StepGroupPhase {
  if (running) {
    return 'starting';
  }
  return hasError ? 'error' : 'done';
}

function resolveGroupActiveState(
  frozen: readonly StreamWorkStep[],
  running: boolean,
  hasError: boolean,
  summaryHeadline: string,
): {
  phase: StepGroupPhase;
  activeAgent?: string;
  activeTool?: string;
  activeTitle: string;
  activePreview: string;
} {
  let latestRunning: StreamWorkStep | undefined;
  let latestAny: StreamWorkStep | undefined;
  for (const step of frozen) {
    latestAny = step;
    if (isRunningStatus(step.status)) {
      latestRunning = step;
    }
    for (const child of step.children) {
      latestAny = child;
      if (isRunningStatus(child.status)) {
        latestRunning = child;
      }
    }
  }
  const target = latestRunning ?? latestAny;
  if (target === undefined) {
    return {
      phase: idlePhase(running, hasError),
      activeTitle: summaryHeadline,
      activePreview: '',
    };
  }
  const preview =
    target.stepKind === 'thinking'
      ? latestPreviewLine(target.body, 100) || target.preview
      : target.preview;
  if (!running) {
    return {
      phase: hasError ? 'error' : 'done',
      activeTitle: summaryHeadline,
      activePreview: preview,
    };
  }
  if (target.stepKind === 'subagent' || trimmed(target.agent) !== '') {
    const agent = trimmed(target.agent) || trimmed(target.tool) || 'subagent';
    return {
      phase: 'subagent',
      activeAgent: agent,
      activeTitle: target.label || `Running @${agent}`,
      activePreview: preview,
    };
  }
  if (target.stepKind === 'tool') {
    const tool = trimmed(target.tool) || 'tool';
    return {
      phase: 'tool',
      activeTool: tool,
      activeTitle: target.label || `Running ${tool}`,
      activePreview: preview,
    };
  }
  if (target.stepKind === 'thinking') {
    return {
      phase: 'thinking',
      activeTitle: preview !== '' ? `Thinking · ${preview}` : 'Thinking…',
      activePreview: preview,
    };
  }
  return {
    phase: 'starting',
    activeTitle: target.label || summaryHeadline,
    activePreview: preview,
  };
}

export function buildStepGroup(
  steps: readonly MutableStep[],
  tokenParts: readonly string[],
): StreamStepGroup | null {
  if (steps.length === 0) {
    return null;
  }
  const hasRealStep = steps.some((step) => !isBarePlaceholderStep(step));
  const filtered = hasRealStep ? steps.filter((step) => !isBarePlaceholderStep(step)) : steps;
  const frozen: StreamWorkStep[] = filtered.map((step) => freezeStep(step));
  const all = flatSteps(filtered);
  const subagents = collectSubagents(all, false);
  const activeSubagents = collectSubagents(all, true);
  const toolCounts = collectToolCounts(all);
  let running = false;
  let hasError = false;
  let thinkingCount = 0;
  for (const step of all) {
    if (isRunningStatus(step.status)) {
      running = true;
    }
    if (isErrorStatus(step.status, step.stepKind)) {
      hasError = true;
    }
    if (step.stepKind === 'thinking') {
      thinkingCount += 1;
    }
  }
  const summaryHeadline = buildSummaryHeadline(frozen, subagents);
  const activeState = resolveGroupActiveState(frozen, running, hasError, summaryHeadline);
  const first = steps[0];
  const groupId = first === undefined ? 'group-empty' : `group-${first.id}`;
  const { startedAt, endedAt } = collectStepTimestamps(frozen);
  return {
    kind: 'step_group',
    id: groupId,
    steps: frozen,
    stepCount: all.length,
    thinkingCount,
    subagents,
    activeSubagents,
    toolCounts,
    running,
    hasError,
    phase: activeState.phase,
    activeAgent: activeState.activeAgent,
    activeTool: activeState.activeTool,
    activeTitle: activeState.activeTitle,
    activePreview: activeState.activePreview,
    summaryHeadline,
    tokenSummary: tokenParts.join(' · '),
    startedAt,
    endedAt,
  };
}
