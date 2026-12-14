import type { AgentStreamEvent } from '../agent-stream-console';
import type { HtmlRenderRef } from '../html-render-events';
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
  /** When a terminal event (tool end, failure, cancel) merged into this step. */
  readonly endTimestamp?: string;
  /** The page a `chat_render_html` step published, named by its `html_render` event. */
  readonly htmlRender?: HtmlRenderRef;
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
  endTimestamp?: string;
  htmlRender?: HtmlRenderRef;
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

export type NormalizedStatus =
  | 'pending'
  | 'running'
  | 'completed'
  | 'failed'
  | 'cancelled'
  | 'info';

/**
 * Canonical status for a stream event. Mirrors Go `canvasacp.NormalizeStatus`
 * (cli/internal/canvasacp/provider.go); keep the two tables in sync.
 */
export function normalizeStatus(
  kind: string | undefined,
  status: string | undefined,
): NormalizedStatus {
  const k = trimmed(kind).toLowerCase();
  if (k === 'error') {
    return 'failed';
  }
  const s = trimmed(status).toLowerCase();
  if (s === '') {
    if (k === 'tool_start') {
      return 'running';
    }
    if (k === 'tool_end') {
      return 'completed';
    }
    return 'info';
  }
  switch (s) {
    case 'start':
    case 'running':
    case 'in_progress':
    case 'progress':
      return 'running';
    case 'finish':
    case 'done':
    case 'completed':
    case 'compacted':
      return 'completed';
    case 'error':
    case 'failed':
    case 'failure':
      return 'failed';
    case 'cancelled':
    case 'canceled':
      return 'cancelled';
    case 'pending':
      return 'pending';
    default:
      // "updated", "info", "unknown", and anything unrecognized.
      return 'info';
  }
}

/**
 * Running in the UI sense: the canonical `running` state, plus `pending`, which the
 * UI has always treated as in-flight even though the canonical table keeps it separate.
 */
export function isRunningStatus(status: string | undefined): boolean {
  const normalized = normalizeStatus('', status);
  return normalized === 'running' || normalized === 'pending';
}

export function isErrorStatus(status: string | undefined, stepKind: string): boolean {
  if (stepKind === 'error') {
    return true;
  }
  return normalizeStatus('', status) === 'failed';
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
