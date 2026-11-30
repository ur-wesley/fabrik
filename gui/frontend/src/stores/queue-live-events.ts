import type { AgentStreamEvent } from '../components/agent-stream/agent-stream-console';
import { joinThinkingBlocks } from '../components/agent-stream/stream-coalescer';
import {
  CanvasPatchOp,
  type CanvasPatchEvent,
  type CanvasQueueStreamEnvelope,
} from '../types/canvas';
import { patchToStreamEvent } from '../features/chats/canvas-chat-text';
import { isPatchReplyChunk } from '../features/chats/chats-types';

export function appendQueueLivePatch(
  prev: readonly AgentStreamEvent[],
  jobId: string,
  index: number,
  raw: CanvasPatchEvent,
): readonly AgentStreamEvent[] {
  const stamp = new Date().toISOString();
  if (isPatchReplyChunk(raw)) {
    const delta = typeof raw.reply === 'string' ? raw.reply : '';
    if (delta === '') {
      return prev;
    }
    const last = prev[prev.length - 1];
    if (last !== undefined && last.kind === 'text' && last.label === 'Assistant live') {
      const next = [...prev];
      next[next.length - 1] = { ...last, body: `${last.body}${delta}` };
      return next;
    }
    return [
      ...prev,
      {
        id: `${jobId}-stream-${index}`,
        kind: 'text',
        label: 'Assistant live',
        body: delta,
        role: 'assistant',
        timestamp: stamp,
      },
    ];
  }
  const mapped = patchToStreamEvent(raw, `${jobId}-stream-${index}`);
  if (mapped === null) {
    return prev;
  }
  if (mapped.kind === 'thinking') {
    if (mapped.body.trim() === '') {
      return prev;
    }
    const last = prev[prev.length - 1];
    if (last !== undefined && last.kind === 'thinking') {
      const next = [...prev];
      next[next.length - 1] = { ...last, body: joinThinkingBlocks(last.body, mapped.body) };
      return next;
    }
  }
  return [...prev, { ...mapped, role: 'assistant', timestamp: stamp }];
}

export interface QueueUpdatedPayload {
  readonly board_id?: string;
  readonly repo_path?: string;
  readonly job_id?: string;
  readonly event?: string;
  readonly status?: string;
  readonly message?: string;
  readonly title?: string;
  readonly kind?: string;
  readonly lane?: string;
  readonly run_id?: string;
  readonly wave?: number;
  readonly blocked_by_job_id?: string;
  readonly depends_on_job_ids?: readonly string[];
  readonly paused?: boolean;
  readonly tokens_in?: number;
  readonly tokens_out?: number;
}

function isPlainObject(raw: unknown): raw is Record<string, unknown> {
  return typeof raw === 'object' && raw !== null && !Array.isArray(raw);
}

function readOptionalString(rec: Record<string, unknown>, key: string): string | undefined {
  const val = rec[key];
  return typeof val === 'string' ? val : undefined;
}

function readOptionalNumber(rec: Record<string, unknown>, key: string): number | undefined {
  const val = rec[key];
  return typeof val === 'number' ? val : undefined;
}

function readOptionalBoolean(rec: Record<string, unknown>, key: string): boolean | undefined {
  const val = rec[key];
  return typeof val === 'boolean' ? val : undefined;
}

function readOptionalStringArray(
  rec: Record<string, unknown>,
  key: string,
): readonly string[] | undefined {
  const val = rec[key];
  if (!Array.isArray(val)) {
    return undefined;
  }
  return val.filter((item): item is string => typeof item === 'string');
}

const PATCH_OPS_BY_VALUE: ReadonlyMap<string, CanvasPatchOp> = new Map(
  Object.values(CanvasPatchOp).map((val) => [val, val] as const),
);

function parsePatchOp(raw: string | undefined): CanvasPatchOp | undefined {
  return raw === undefined ? undefined : PATCH_OPS_BY_VALUE.get(raw);
}

function parseCanvasPatchEvent(raw: unknown): CanvasPatchEvent | undefined {
  if (!isPlainObject(raw)) {
    return undefined;
  }
  return {
    kind: readOptionalString(raw, 'kind'),
    task_id: readOptionalString(raw, 'task_id'),
    agent: readOptionalString(raw, 'agent'),
    tool: readOptionalString(raw, 'tool'),
    title: readOptionalString(raw, 'title'),
    status: readOptionalString(raw, 'status'),
    detail: readOptionalString(raw, 'detail'),
    tokens_in: readOptionalNumber(raw, 'tokens_in'),
    tokens_out: readOptionalNumber(raw, 'tokens_out'),
    confirm: readOptionalBoolean(raw, 'confirm'),
    reply: readOptionalString(raw, 'reply'),
    op: parsePatchOp(readOptionalString(raw, 'op')),
  };
}

export function parseQueueUpdatedPayload(raw: unknown): QueueUpdatedPayload {
  if (!isPlainObject(raw)) {
    return {};
  }
  return {
    board_id: readOptionalString(raw, 'board_id'),
    repo_path: readOptionalString(raw, 'repo_path'),
    job_id: readOptionalString(raw, 'job_id'),
    event: readOptionalString(raw, 'event'),
    status: readOptionalString(raw, 'status'),
    message: readOptionalString(raw, 'message'),
    title: readOptionalString(raw, 'title'),
    kind: readOptionalString(raw, 'kind'),
    lane: readOptionalString(raw, 'lane'),
    run_id: readOptionalString(raw, 'run_id'),
    wave: readOptionalNumber(raw, 'wave'),
    blocked_by_job_id: readOptionalString(raw, 'blocked_by_job_id'),
    depends_on_job_ids: readOptionalStringArray(raw, 'depends_on_job_ids'),
    paused: readOptionalBoolean(raw, 'paused'),
    tokens_in: readOptionalNumber(raw, 'tokens_in'),
    tokens_out: readOptionalNumber(raw, 'tokens_out'),
  };
}

export function parseQueueStreamEnvelope(raw: unknown): CanvasQueueStreamEnvelope | undefined {
  if (!isPlainObject(raw)) {
    return undefined;
  }
  const boardId = readOptionalString(raw, 'board_id');
  const jobId = readOptionalString(raw, 'job_id');
  const index = readOptionalNumber(raw, 'index');
  if (boardId === undefined || jobId === undefined || index === undefined) {
    return undefined;
  }
  return {
    board_id: boardId,
    job_id: jobId,
    index,
    phase: readOptionalString(raw, 'phase'),
    provider: readOptionalString(raw, 'provider'),
    model: readOptionalString(raw, 'model'),
    queue_index: readOptionalNumber(raw, 'queue_index'),
    queue_total: readOptionalNumber(raw, 'queue_total'),
    tokens_in: readOptionalNumber(raw, 'tokens_in'),
    tokens_out: readOptionalNumber(raw, 'tokens_out'),
    event: parseCanvasPatchEvent(raw.event),
  };
}
