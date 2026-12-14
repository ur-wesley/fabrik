import type { AgentStreamEvent } from '../components/agent-stream/stream-console-helpers';
import { htmlRenderRefFrom } from '../components/agent-stream/html-render-events';
import {
  CANVAS_PATCH_KIND_ACTIVITY,
  CANVAS_PATCH_KIND_BOARD_DIRTY,
  CANVAS_PATCH_KIND_COMPACTION,
  CANVAS_PATCH_KIND_CONFIRM,
  CANVAS_PATCH_KIND_ERROR,
  CANVAS_PATCH_KIND_FOCUS,
  CANVAS_PATCH_KIND_HTML_RENDER,
  CANVAS_PATCH_KIND_PATCH,
  CANVAS_PATCH_KIND_SESSION,
  CANVAS_PATCH_KIND_SUGGESTED_ACTIONS,
  CANVAS_PATCH_KIND_TEXT,
  CANVAS_PATCH_KIND_THINKING,
  CANVAS_PATCH_KIND_TODOS,
  CANVAS_PATCH_KIND_TOOL_END,
  CANVAS_PATCH_KIND_TOOL_START,
  type CanvasPatchEvent,
  type CanvasPatchEventWithActions,
} from '../types/canvas';
import { isPlainRecord, recordString } from './record-utils';

export function canvasPatchKindOf(event: CanvasPatchEvent): string {
  const kind = typeof event.kind === 'string' ? event.kind.trim() : '';
  if (kind !== '') {
    return kind;
  }
  if (event.board_dirty === true) {
    return CANVAS_PATCH_KIND_BOARD_DIRTY;
  }
  if (event.confirm === true) {
    return CANVAS_PATCH_KIND_CONFIRM;
  }
  if (typeof event.op === 'string' && event.op.length > 0) {
    return CANVAS_PATCH_KIND_PATCH;
  }
  if (
    'suggested_actions' in event &&
    Array.isArray(event.suggested_actions) &&
    event.suggested_actions.length > 0
  ) {
    return CANVAS_PATCH_KIND_SUGGESTED_ACTIONS;
  }
  if (typeof event.reply === 'string' && event.reply.trim() !== '') {
    return CANVAS_PATCH_KIND_TEXT;
  }
  return '';
}

export function isPatchReplyChunk(event: CanvasPatchEvent): boolean {
  const kind = canvasPatchKindOf(event);
  if (
    kind === CANVAS_PATCH_KIND_THINKING ||
    kind === CANVAS_PATCH_KIND_TOOL_START ||
    kind === CANVAS_PATCH_KIND_TOOL_END ||
    kind === CANVAS_PATCH_KIND_ACTIVITY ||
    kind === CANVAS_PATCH_KIND_BOARD_DIRTY ||
    kind === CANVAS_PATCH_KIND_ERROR ||
    kind === CANVAS_PATCH_KIND_CONFIRM ||
    kind === CANVAS_PATCH_KIND_SUGGESTED_ACTIONS ||
    kind === CANVAS_PATCH_KIND_TODOS ||
    kind === CANVAS_PATCH_KIND_FOCUS ||
    kind === CANVAS_PATCH_KIND_COMPACTION ||
    kind === CANVAS_PATCH_KIND_HTML_RENDER ||
    kind === CANVAS_PATCH_KIND_SESSION
  ) {
    return false;
  }
  if (kind === CANVAS_PATCH_KIND_PATCH) {
    return false;
  }
  return typeof event.reply === 'string' && event.reply !== '';
}

function isPatchEventWithActions(event: CanvasPatchEvent): event is CanvasPatchEventWithActions {
  return 'suggested_actions' in event && Array.isArray(event.suggested_actions);
}

function defaultToolStatus(kind: string, status: string | undefined): string {
  const current = (status ?? '').trim();
  if (current !== '') {
    return current;
  }
  if (kind === 'tool_end') {
    return 'done';
  }
  if (kind === 'error') {
    return 'error';
  }
  return 'running';
}

function toolRowLabel(event: CanvasPatchEvent): string {
  const title = (event.title ?? '').trim();
  if (title !== '') {
    return title;
  }
  const tool = (event.tool ?? '').trim();
  if (tool !== '') {
    return tool;
  }
  return 'tool';
}

function activityRowTitle(event: CanvasPatchEvent): string {
  const title = (event.title ?? '').trim();
  if (title !== '') {
    return title;
  }
  const tool = (event.tool ?? '').trim();
  if (tool !== '') {
    return tool;
  }
  if (event.board_dirty === true) {
    return 'Updated board';
  }
  return '';
}

function activityRowBody(event: CanvasPatchEvent): string {
  const detail = event.detail ?? '';
  if (detail !== '') {
    return detail;
  }
  if (typeof event.reply === 'string') {
    return event.reply;
  }
  return '';
}

function summarizePatchPayload(payload: unknown): string {
  if (payload === null || payload === undefined) {
    return '';
  }
  if (typeof payload === 'string') {
    return payload.trim();
  }
  if (isPlainRecord(payload)) {
    const title = recordString(payload, 'title').trim();
    const from = recordString(payload, 'from').trim();
    const to = recordString(payload, 'to').trim();
    const kind = recordString(payload, 'kind').trim();
    if (title !== '') {
      return kind !== '' ? `${kind}: ${title}` : title;
    }
    if (from !== '' && to !== '') {
      return `${from} → ${to}${kind !== '' ? ` (${kind})` : ''}`;
    }
    try {
      return JSON.stringify(payload);
    } catch {
      return '';
    }
  }
  return '';
}

/** Converts the backend `ts` (unix milliseconds) to the ISO string the stream timeline expects. */
export function patchEventTimestamp(event: CanvasPatchEvent): string | undefined {
  const ts = event.ts;
  if (typeof ts !== 'number' || !Number.isFinite(ts) || ts <= 0) {
    return undefined;
  }
  const date = new Date(ts);
  return Number.isNaN(date.getTime()) ? undefined : date.toISOString();
}

export function patchToStreamEvent(event: CanvasPatchEvent, id: string): AgentStreamEvent | null {
  const kind = canvasPatchKindOf(event);
  // Session metadata is not a timeline row; it must never produce a step or activity.
  if (kind === CANVAS_PATCH_KIND_SESSION) {
    return null;
  }
  const mapped = mapPatchEvent(event, id, kind);
  if (mapped === null) {
    return null;
  }
  const timestamp = patchEventTimestamp(event);
  return timestamp === undefined ? mapped : { ...mapped, timestamp };
}

function mapPatchEvent(event: CanvasPatchEvent, id: string, kind: string): AgentStreamEvent | null {
  if (kind === 'thinking') {
    const body = event.detail ?? event.reply ?? '';
    if (body.trim() === '') {
      return null;
    }
    return {
      id,
      kind: 'thinking',
      label: event.title ?? 'reasoning',
      body,
      taskId: event.task_id,
      agent: event.agent,
      tool: event.tool,
      status: event.status,
    };
  }
  if (kind === 'tool_start' || kind === 'tool_end') {
    return {
      id,
      kind,
      label: toolRowLabel(event),
      body: event.detail ?? '',
      tool: event.tool,
      taskId: event.task_id,
      agent: event.agent,
      status: defaultToolStatus(kind, event.status),
      toolKind: event.tool_kind ?? undefined,
      parentTaskId: event.parent_task_id ?? undefined,
      durationMs: event.duration_ms ?? undefined,
      edit: event.edit ?? undefined,
      exec: event.exec ?? undefined,
      locations: event.locations ?? undefined,
      ...(event.artifact !== undefined && event.artifact !== null
        ? { artifact: event.artifact }
        : {}),
    };
  }
  if (kind === 'error') {
    return {
      id,
      kind,
      label: toolRowLabel(event),
      body: event.detail ?? '',
      tool: event.tool,
      taskId: event.task_id,
      agent: event.agent,
      status: defaultToolStatus(kind, event.status),
      toolKind: event.tool_kind ?? undefined,
      parentTaskId: event.parent_task_id ?? undefined,
      durationMs: event.duration_ms ?? undefined,
      edit: event.edit ?? undefined,
      exec: event.exec ?? undefined,
      locations: event.locations ?? undefined,
    };
  }
  if (kind === 'patch') {
    const op = typeof event.op === 'string' ? event.op.trim() : 'patch';
    const payloadSummary = summarizePatchPayload(event.payload);
    const reply = typeof event.reply === 'string' ? event.reply.trim() : '';
    const detail = [payloadSummary, reply].filter((part) => part !== '').join('\n');
    let rawPatchJSON = '';
    try {
      rawPatchJSON = JSON.stringify(event);
    } catch {
      rawPatchJSON = '';
    }
    return {
      id,
      kind: 'patch',
      label: event.title?.trim() || `Canvas patch · ${op}`,
      body: detail,
      tool: event.tool?.trim() || `canvas_${op}`,
      taskId: event.task_id,
      agent: event.agent,
      status: 'pending',
      rawPatchJSON,
      patchOp: op,
    };
  }
  if (kind === 'confirm') {
    const title = (event.title ?? '').trim() || 'Confirmation required';
    const body = (event.detail ?? event.reply ?? '').trim();
    return {
      id,
      kind: 'activity',
      label: title,
      body,
      tool: event.tool,
      taskId: event.task_id,
      agent: event.agent,
      status: 'confirm',
    };
  }
  if (kind === 'question') {
    const title = (event.title ?? event.question?.title ?? '').trim() || 'Question';
    const status = (event.status ?? '').trim() || 'pending';
    return {
      id,
      kind: 'activity',
      label: title,
      body: (event.detail ?? '').trim(),
      tool: event.tool ?? 'question',
      taskId: event.task_id,
      agent: event.agent,
      status,
    };
  }
  if (kind === 'permission') {
    const title = (event.title ?? event.permission?.action ?? '').trim() || 'Permission';
    const status = (event.status ?? '').trim() || 'pending';
    return {
      id,
      kind: 'activity',
      label: title,
      body: (event.detail ?? event.permission?.message ?? '').trim(),
      tool: event.tool ?? 'permission',
      taskId: event.task_id,
      agent: event.agent,
      status,
    };
  }
  if (kind === 'todos') {
    return {
      id,
      kind: 'todos',
      label: event.title ?? 'Tasks',
      body: '',
      taskId: event.task_id,
      todos: event.todos ?? [],
    };
  }
  if (kind === CANVAS_PATCH_KIND_HTML_RENDER) {
    const htmlRender = htmlRenderRefFrom(event.html_render);
    if (htmlRender === null) {
      return null;
    }
    return {
      id,
      kind: 'html_render',
      label: htmlRender.title,
      body: '',
      taskId: event.task_id,
      htmlRender,
    };
  }
  if (kind === 'focus') {
    return {
      id,
      kind: 'focus',
      label: event.title ?? '',
      body: event.detail ?? '',
      taskId: event.task_id,
    };
  }
  if (kind === 'compaction') {
    return {
      id,
      kind: 'compaction',
      label: event.title ?? 'Context compacted',
      body: event.detail ?? '',
      taskId: event.task_id,
      status: event.status ?? 'done',
    };
  }
  if (kind === 'suggested_actions') {
    const actions = isPatchEventWithActions(event) ? (event.suggested_actions ?? []) : [];
    if (actions.length === 0) {
      return null;
    }
    return {
      id,
      kind: 'suggested_actions',
      label: event.title ?? 'Suggested actions',
      body: '',
      taskId: event.task_id,
      agent: event.agent,
      tool: event.tool,
      suggestedActions: actions,
    };
  }
  if (kind === 'activity' || kind === 'board_dirty') {
    const title = activityRowTitle(event);
    const body = activityRowBody(event);
    if (title.trim() === '' && body.trim() === '') {
      return null;
    }
    return {
      id,
      kind: 'activity',
      label: title === '' ? 'activity' : title,
      body,
      tool: event.tool,
      taskId: event.task_id,
      agent: event.agent,
      status: event.status,
      ...(event.board_dirty === true ? { board_dirty: true } : {}),
    };
  }
  if (isPatchReplyChunk(event)) {
    const reply = typeof event.reply === 'string' ? event.reply : '';
    if (reply === '') {
      return null;
    }
    return { id, kind: 'text', label: 'Assistant', body: reply };
  }
  return null;
}
