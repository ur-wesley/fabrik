import type { AgentStreamEvent } from '../agent-stream-console';
import type {
  CanvasTodoItem,
  CanvasToolEditEvent,
  CanvasToolExecEvent,
  CanvasToolLocation,
} from '../../../types/canvas';

export interface StreamWorkStep {
  readonly id: string;
  readonly stepKind: 'thinking' | 'tool' | 'subagent' | 'activity' | 'error';
  readonly label: string;
  readonly body: string;
  readonly preview: string;
  readonly duration?: string;
  readonly durationMs?: number;
  readonly inputSummary: string;
  readonly outputBody: string;
  readonly tool?: string;
  readonly toolKind?: string;
  readonly parentTaskId?: string;
  readonly agent?: string;
  readonly taskId?: string;
  readonly edit?: CanvasToolEditEvent;
  readonly exec?: CanvasToolExecEvent;
  readonly locations?: readonly CanvasToolLocation[];
  readonly todos?: readonly CanvasTodoItem[];
  readonly status: string;
  readonly timestamp?: string;
  readonly role?: 'user' | 'assistant';
  readonly children: readonly StreamWorkStep[];
}

export interface StreamToolCount {
  readonly tool: string;
  readonly count: number;
}

export type StepGroupPhase = 'starting' | 'thinking' | 'subagent' | 'tool' | 'done' | 'error';

export interface StreamStepGroup {
  readonly kind: 'step_group';
  readonly id: string;
  readonly steps: readonly StreamWorkStep[];
  readonly stepCount: number;
  readonly thinkingCount: number;
  readonly subagents: readonly string[];
  readonly activeSubagents: readonly string[];
  readonly toolCounts: readonly StreamToolCount[];
  readonly running: boolean;
  readonly hasError: boolean;
  readonly phase: StepGroupPhase;
  readonly activeAgent?: string;
  readonly activeTool?: string;
  readonly activeTitle: string;
  readonly activePreview: string;
  readonly summaryHeadline: string;
  readonly tokenSummary: string;
  readonly startedAt?: string;
  readonly endedAt?: string;
}

export type StreamDisplayItem = AgentStreamEvent | StreamStepGroup;

export interface AssistantTurn {
  readonly kind: 'assistant_turn';
  readonly id: string;
  readonly parts: readonly StreamDisplayItem[];
  readonly userMessageId?: string;
  readonly timestamp?: string;
  readonly startedAt?: string;
  readonly endedAt?: string;
  readonly isLive: boolean;
  readonly copyText: string;
}

export type TurnDisplayItem = AgentStreamEvent | AssistantTurn;

export interface MutableStep {
  id: string;
  stepKind: 'thinking' | 'tool' | 'subagent' | 'activity' | 'error';
  label: string;
  body: string;
  tool?: string;
  toolKind?: string;
  parentTaskId?: string;
  durationMs?: number;
  edit?: CanvasToolEditEvent;
  exec?: CanvasToolExecEvent;
  locations?: readonly CanvasToolLocation[];
  agent?: string;
  taskId?: string;
  status: string;
  timestamp?: string;
  role?: 'user' | 'assistant';
  children: MutableStep[];
}

export interface CoalesceStreamOptions {
  readonly streaming?: boolean;
}

export function isStepGroup(item: StreamDisplayItem): item is StreamStepGroup {
  return item.kind === 'step_group';
}

export function isAssistantTurn(item: TurnDisplayItem): item is AssistantTurn {
  return item.kind === 'assistant_turn';
}

export function trimmed(value: string | undefined): string {
  return value === undefined ? '' : value.trim();
}

export function isRunningStatus(status: string | undefined): boolean {
  const s = trimmed(status).toLowerCase();
  return (
    s === 'running' || s === 'start' || s === 'pending' || s === 'in_progress' || s === 'progress'
  );
}

export function isErrorStatus(status: string | undefined, stepKind: string): boolean {
  if (stepKind === 'error') {
    return true;
  }
  const s = trimmed(status).toLowerCase();
  return s === 'error' || s === 'failed' || s === 'failure';
}

export function joinThinkingBlocks(prevBody: string, nextBody: string): string {
  if (prevBody === '') {
    return nextBody;
  }
  if (nextBody === '') {
    return prevBody;
  }
  const prevEndsSpace = /\s$/u.test(prevBody);
  const nextStartsSpace = /^\s/u.test(nextBody);
  const nextStartsPunct = /^[.,!?;:)\]}]/u.test(nextBody);
  if (prevEndsSpace || nextStartsSpace || nextStartsPunct) {
    return `${prevBody}${nextBody}`;
  }
  return `${prevBody} ${nextBody}`;
}
