import type { AgentStreamEvent } from './agent-stream-console';
import type { StreamStepGroup } from './stream-coalescer';
import { latestPreviewLine } from './stream-step-body-parser';

export {
  cleanPreviewLine,
  latestPreviewLine,
  parseStepBody,
  type ParsedStepBody,
} from './stream-step-body-parser';

export type StreamPhase = 'idle' | 'starting' | 'thinking' | 'subagent' | 'tool' | 'responding';

export interface SubagentRosterEntry {
  readonly name: string;
  readonly status: 'running' | 'done' | 'error';
  readonly title: string;
  readonly duration?: string;
}

export interface LiveStreamStatus {
  readonly active: boolean;
  readonly phase: StreamPhase;
  readonly phaseLabel: string;
  readonly headline: string;
  readonly detail: string;
  readonly activeAgent: string | null;
  readonly activeTool: string | null;
  readonly subagents: readonly SubagentRosterEntry[];
  readonly stepCount: number;
  readonly toolCount: number;
  readonly tokenSummary: string;
  readonly boardUpdated: boolean;
}

function isUserBoundary(event: AgentStreamEvent): boolean {
  return event.role === 'user' || event.label === 'You';
}

function sliceCurrentTurnEvents(events: readonly AgentStreamEvent[]): readonly AgentStreamEvent[] {
  for (let i = events.length - 1; i >= 0; i -= 1) {
    const entry = events[i];
    if (entry !== undefined && isUserBoundary(entry)) {
      return events.slice(i + 1);
    }
  }
  return events;
}

function normalizeSubagentStatus(status: string): 'running' | 'done' | 'error' {
  const s = status.trim().toLowerCase();
  if (s === 'error' || s === 'failed' || s === 'failure') {
    return 'error';
  }
  if (s === 'done' || s === 'completed' || s === 'complete' || s === 'success') {
    return 'done';
  }
  return 'running';
}

export function collectSubagentRoster(
  groups: readonly StreamStepGroup[],
): readonly SubagentRosterEntry[] {
  const byName = new Map<string, SubagentRosterEntry>();
  for (const group of groups) {
    for (const step of group.steps) {
      if (step.stepKind !== 'subagent' && (step.agent ?? '').trim() === '') {
        continue;
      }
      const name = (step.agent ?? step.tool ?? 'subagent').trim() || 'subagent';
      const key = name.toLowerCase();
      const status = normalizeSubagentStatus(step.status);
      byName.set(key, {
        name,
        status,
        title: step.label,
        duration: step.duration,
      });
    }
  }
  return [...byName.values()];
}

export function deriveLiveStreamStatus(
  events: readonly AgentStreamEvent[],
  groups: readonly StreamStepGroup[],
  streaming: boolean,
  starting = false,
): LiveStreamStatus {
  const turnEvents = sliceCurrentTurnEvents(events);
  const subagents = collectSubagentRoster(groups);
  let stepCount = 0;
  let toolCount = 0;
  let tokenSummary = '';
  for (const group of groups) {
    stepCount += group.stepCount;
    for (const tc of group.toolCounts) {
      toolCount += tc.count;
    }
    if (group.tokenSummary.trim() !== '') {
      tokenSummary = group.tokenSummary;
    }
  }
  const boardUpdated = turnEvents.some(
    (ev) =>
      ev.kind === 'activity' &&
      ((ev.label ?? '').toLowerCase().includes('updated board') ||
        (ev.label ?? '').toLowerCase().includes('patch')),
  );

  if (!streaming && !starting) {
    return {
      active: false,
      phase: 'idle',
      phaseLabel: 'Ready',
      headline: '',
      detail: '',
      activeAgent: null,
      activeTool: null,
      subagents,
      stepCount,
      toolCount,
      tokenSummary,
      boardUpdated,
    };
  }

  if (starting || turnEvents.length === 0) {
    return {
      active: true,
      phase: 'starting',
      phaseLabel: 'Starting',
      headline: 'Launching agent session…',
      detail: 'Preparing board context and runtime tools',
      activeAgent: null,
      activeTool: null,
      subagents,
      stepCount,
      toolCount,
      tokenSummary,
      boardUpdated,
    };
  }

  const lastEvent = turnEvents.at(-1);
  if (lastEvent !== undefined && lastEvent.kind === 'text' && lastEvent.role !== 'user') {
    return {
      active: true,
      phase: 'responding',
      phaseLabel: 'Responding',
      headline: 'Writing response…',
      detail: latestPreviewLine(lastEvent.body, 110),
      activeAgent: null,
      activeTool: null,
      subagents,
      stepCount,
      toolCount,
      tokenSummary,
      boardUpdated,
    };
  }

  const lastGroup = groups.at(-1);
  const runningSubagent = subagents.find((entry) => entry.status === 'running');
  if (runningSubagent !== undefined) {
    return {
      active: true,
      phase: 'subagent',
      phaseLabel: `Subagent @${runningSubagent.name}`,
      headline: runningSubagent.title || `Running @${runningSubagent.name}`,
      detail: lastGroup?.activePreview ?? '',
      activeAgent: runningSubagent.name,
      activeTool: null,
      subagents,
      stepCount,
      toolCount,
      tokenSummary,
      boardUpdated,
    };
  }

  if (lastGroup !== undefined) {
    if (lastGroup.phase === 'subagent' && lastGroup.activeAgent !== undefined) {
      return {
        active: true,
        phase: 'subagent',
        phaseLabel: `Subagent @${lastGroup.activeAgent}`,
        headline: lastGroup.activeTitle,
        detail: lastGroup.activePreview,
        activeAgent: lastGroup.activeAgent,
        activeTool: null,
        subagents,
        stepCount,
        toolCount,
        tokenSummary,
        boardUpdated,
      };
    }
    if (lastGroup.phase === 'tool') {
      const toolName = lastGroup.activeTool ?? 'tool';
      return {
        active: true,
        phase: 'tool',
        phaseLabel: `Tool · ${toolName}`,
        headline: lastGroup.activeTitle,
        detail: lastGroup.activePreview,
        activeAgent: null,
        activeTool: toolName,
        subagents,
        stepCount,
        toolCount,
        tokenSummary,
        boardUpdated,
      };
    }
    if (lastGroup.phase === 'thinking' || lastEvent?.kind === 'thinking') {
      return {
        active: true,
        phase: 'thinking',
        phaseLabel: 'Thinking',
        headline: lastGroup.activePreview || 'Reasoning about next steps…',
        detail: lastGroup.activeTitle,
        activeAgent: null,
        activeTool: null,
        subagents,
        stepCount,
        toolCount,
        tokenSummary,
        boardUpdated,
      };
    }
  }

  if (lastEvent !== undefined && lastEvent.kind === 'thinking') {
    return {
      active: true,
      phase: 'thinking',
      phaseLabel: 'Thinking',
      headline: latestPreviewLine(lastEvent.body, 110) || 'Reasoning…',
      detail: '',
      activeAgent: null,
      activeTool: null,
      subagents,
      stepCount,
      toolCount,
      tokenSummary,
      boardUpdated,
    };
  }

  return {
    active: true,
    phase: 'starting',
    phaseLabel: 'Working',
    headline: lastGroup?.activeTitle || 'Agent working…',
    detail: lastGroup?.activePreview || '',
    activeAgent: null,
    activeTool: null,
    subagents,
    stepCount,
    toolCount,
    tokenSummary,
    boardUpdated,
  };
}
