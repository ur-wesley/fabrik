import type { AgentStreamEvent } from '../../components/agent-stream/agent-stream-console';
import { joinThinkingBlocks } from '../../components/agent-stream/stream-coalescer';
import { patchToStreamEvent } from '../../lib/chat-patch-events';
import type { CanvasChatMessage, CanvasPatchEvent } from '../../types/canvas';
import { parseAttachmentsJSON } from './chat-attachments';

export { patchToStreamEvent };

/**
 * Chat text and event mapping helpers for `features/chats/`.
 * Pure helpers, `readonly` everywhere, zero `any`.
 */

export function canvasChatMessageBody(_role: string, body: string): string {
  return body;
}

function isPatchEventObject(raw: unknown): raw is CanvasPatchEvent {
  return typeof raw === 'object' && raw !== null && !Array.isArray(raw);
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
  const messageId = message.id;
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
    const stamped: AgentStreamEvent = {
      ...mapped,
      role,
      timestamp: mapped.timestamp ?? timestamp,
      messageId,
    };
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
      messageId,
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
        out.push({ ...mapped, role, timestamp: mapped.timestamp ?? timestamp, messageId });
      }
    }
  }
  return out;
}
