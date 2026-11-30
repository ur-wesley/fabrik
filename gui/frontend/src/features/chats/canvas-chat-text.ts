import type { AgentStreamEvent } from '../../components/agent-stream/agent-stream-console';
import { joinThinkingBlocks } from '../../components/agent-stream/stream-coalescer';
import type {
  CanvasChatMessage,
  CanvasPatchEvent,
  CanvasPatchEventWithActions,
} from '../../types/canvas';
import { isPlainRecord, recordString } from '../../lib/record-utils';
import { parseAttachmentsJSON } from './chat-attachments';
import { canvasPatchKindOf, isPatchReplyChunk } from './chats-types';

/**
 * Chat text and event mapping helpers for `features/chats/`.
 * Pure helpers, `readonly` everywhere, zero `any`.
 */

export function canvasChatMessageBody(role: string, body: string): string {
  void role;
  return body;
}

function isPatchEventObject(raw: unknown): raw is CanvasPatchEvent {
  return typeof raw === 'object' && raw !== null && !Array.isArray(raw);
}

function isPatchEventWithActions(event: CanvasPatchEvent): event is CanvasPatchEventWithActions {
  return 'suggested_actions' in event && Array.isArray(event.suggested_actions);
}

export function parseCanvasChatActivityJSON(
  raw: string | null | undefined,
): readonly CanvasPatchEvent[] {
  if (raw === null || raw === undefined) {
    return [];
  }
  const text = raw.trim();
  if (text === '' || text === 'null' || text === '[]') {
    return [];
  }
  try {
    const value: unknown = JSON.parse(text);
    if (Array.isArray(value)) {
      const entries: readonly unknown[] = value;
      const out: CanvasPatchEvent[] = [];
      for (const entry of entries) {
        if (isPatchEventObject(entry)) {
          out.push(entry);
        }
      }
      return out;
    }
    if (isPatchEventObject(value)) {
      return [value];
    }
    return [];
  } catch {
    return [];
  }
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

export function patchToStreamEvent(event: CanvasPatchEvent, id: string): AgentStreamEvent | null {
  const kind = canvasPatchKindOf(event);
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
  if (kind === 'tool_start') {
    return {
      id,
      kind: 'tool_start',
      label: toolRowLabel(event),
      body: event.detail ?? '',
      tool: event.tool,
      taskId: event.task_id,
      agent: event.agent,
      status: defaultToolStatus(kind, event.status),
    };
  }
  if (kind === 'tool_end') {
    return {
      id,
      kind: 'tool_end',
      label: toolRowLabel(event),
      body: event.detail ?? '',
      tool: event.tool,
      taskId: event.task_id,
      agent: event.agent,
      status: defaultToolStatus(kind, event.status),
    };
  }
  if (kind === 'error') {
    return {
      id,
      kind: 'error',
      label: toolRowLabel(event),
      body: event.detail ?? '',
      tool: event.tool,
      taskId: event.task_id,
      agent: event.agent,
      status: defaultToolStatus(kind, event.status),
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

function joinTextChunks(prevBody: string, nextBody: string): string {
  if (prevBody === '') {
    return nextBody;
  }
  if (nextBody === '') {
    return prevBody;
  }
  return `${prevBody}${nextBody}`;
}

export function toStreamEvents(
  message: CanvasChatMessage,
  index: number,
): readonly AgentStreamEvent[] {
  const activity = parseCanvasChatActivityJSON(message.activity_json);
  const role = message.role === 'user' ? 'user' : 'assistant';
  const timestamp = message.created_at;
  const out: AgentStreamEvent[] = [];
  let hasActivityText = false;
  let hasActivityPatch = false;

  for (let i = 0; i < activity.length; i += 1) {
    const event = activity[i];
    if (event === undefined) {
      continue;
    }
    const mapped = patchToStreamEvent(event, `hist-${message.id}-${i}`);
    if (mapped === null) {
      continue;
    }
    if (mapped.kind === 'thinking' && mapped.body.trim() === '') {
      continue;
    }
    const stamped: AgentStreamEvent = { ...mapped, role, timestamp };
    if (stamped.kind === 'text') {
      hasActivityText = true;
    }
    if (stamped.kind === 'patch') {
      hasActivityPatch = true;
    }
    const last = out[out.length - 1];
    if (stamped.kind === 'thinking' && last !== undefined && last.kind === 'thinking') {
      out[out.length - 1] = { ...last, body: joinThinkingBlocks(last.body, stamped.body) };
      continue;
    }
    if (stamped.kind === 'text' && last !== undefined && last.kind === 'text') {
      out[out.length - 1] = { ...last, body: joinTextChunks(last.body, stamped.body) };
      continue;
    }
    out.push(stamped);
  }

  const body = canvasChatMessageBody(message.role, message.body);
  const attachments = message.role === 'user' ? parseAttachmentsJSON(message.attachments_json) : [];
  if (!hasActivityText && (body.trim() !== '' || attachments.length > 0)) {
    out.push({
      id: `hist-${message.id}-${index}-body`,
      kind: 'text',
      label: message.role === 'user' ? 'You' : 'Assistant',
      body,
      role,
      timestamp,
      ...(attachments.length > 0 ? { attachments } : {}),
    });
  }
  if (!hasActivityPatch) {
    const patches = parseCanvasChatActivityJSON(message.patch_json);
    for (let i = 0; i < patches.length; i += 1) {
      const patch = patches[i];
      if (patch === undefined) {
        continue;
      }
      const mapped = patchToStreamEvent(patch, `hist-${message.id}-patch-${i}`);
      if (mapped !== null) {
        out.push({ ...mapped, role, timestamp });
      }
    }
  }
  return out;
}
