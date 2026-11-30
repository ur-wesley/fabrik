import { createSignal, onCleanup } from 'solid-js';
import { Events } from '@wailsio/runtime';
import { api } from '../lib/api';
import {
  CANVAS_EVENT_CHAT_DONE,
  CANVAS_EVENT_CHAT_ERROR,
  CANVAS_EVENT_CHAT_PATCH,
  type CanvasChatDoneEnvelope,
  type CanvasChatErrorEnvelope,
  type CanvasChatPatchEnvelope,
  type CanvasPatchEvent,
} from '../types/canvas';
import type {
  AgentStreamEvent,
  AgentStreamKind,
} from '../components/agent-stream/agent-stream-console';

export interface CanvasChatSessionHandlers {
  readonly sessionId: () => string | null;
  readonly onPatch: (event: CanvasPatchEvent, envelope: CanvasChatPatchEnvelope) => void;
  readonly onDone: (envelope: CanvasChatDoneEnvelope) => void;
  readonly onError: (envelope: CanvasChatErrorEnvelope) => void;
}

function asFieldMap(raw: unknown): ReadonlyMap<string, unknown> {
  if (typeof raw !== 'object' || raw === null || Array.isArray(raw)) {
    return new Map();
  }
  return new Map(Object.entries(raw));
}

function strField(fields: ReadonlyMap<string, unknown>, key: string): string {
  const val = fields.get(key);
  if (typeof val === 'string') return val;
  if (typeof val === 'number' || typeof val === 'boolean') return String(val);
  return '';
}

function firstStrField(
  fields: ReadonlyMap<string, unknown>,
  keys: readonly string[],
  fallback = '',
): string {
  for (const key of keys) {
    const val = strField(fields, key);
    if (val !== '') return val;
  }
  return fallback;
}

function isPatchEnvelope(raw: unknown): raw is CanvasChatPatchEnvelope {
  return typeof raw === 'object' && raw !== null && 'session_id' in raw && 'event' in raw;
}

function isDoneEnvelope(raw: unknown): raw is CanvasChatDoneEnvelope {
  return typeof raw === 'object' && raw !== null && 'session_id' in raw;
}

function isErrorEnvelope(raw: unknown): raw is CanvasChatErrorEnvelope {
  return typeof raw === 'object' && raw !== null && 'session_id' in raw;
}

export function subscribeCanvasChatSession(handlers: CanvasChatSessionHandlers): () => void {
  let offPatch: (() => void) | undefined;
  let offDone: (() => void) | undefined;
  let offError: (() => void) | undefined;
  try {
    offPatch = Events.On(CANVAS_EVENT_CHAT_PATCH, (payload) => {
      const data: unknown = payload.data;
      if (!isPatchEnvelope(data) || data.session_id !== handlers.sessionId()) {
        return;
      }
      handlers.onPatch(data.event, data);
    });
    offDone = Events.On(CANVAS_EVENT_CHAT_DONE, (payload) => {
      const data: unknown = payload.data;
      if (!isDoneEnvelope(data) || data.session_id !== handlers.sessionId()) {
        return;
      }
      handlers.onDone(data);
    });
    offError = Events.On(CANVAS_EVENT_CHAT_ERROR, (payload) => {
      const data: unknown = payload.data;
      if (!isErrorEnvelope(data) || data.session_id !== handlers.sessionId()) {
        return;
      }
      handlers.onError(data);
    });
  } catch {
    /* vite dev without Wails */
  }
  return () => {
    offPatch?.();
    offDone?.();
    offError?.();
  };
}

export function mapCanvasPatchKind(raw: string): AgentStreamKind {
  return patchToKind(raw);
}

export async function interruptCanvasChat(sessionId: string): Promise<boolean> {
  const res = await api.canvasChatInterrupt(sessionId);
  return res.isOk();
}

export interface CanvasChatStreamState {
  readonly events: readonly AgentStreamEvent[];
  readonly streaming: boolean;
  readonly error: string | null;
}

function patchToKind(raw: string): AgentStreamKind {
  switch (raw.toLowerCase()) {
    case 'thinking':
      return 'thinking';
    case 'tool_start':
      return 'tool_start';
    case 'tool_end':
      return 'tool_end';
    case 'patch':
      return 'patch';
    case 'error':
      return 'error';
    case 'activity':
      return 'activity';
    case 'suggested_actions':
      return 'suggested_actions';
    default:
      return 'text';
  }
}

function resolveRawPatchJSON(fields: ReadonlyMap<string, unknown>): string | undefined {
  const rawPatch = fields.get('rawPatchJSON');
  if (typeof rawPatch === 'string') return rawPatch;
  const patch = fields.get('patch');
  return typeof patch === 'string' ? patch : undefined;
}

function toStreamEvent(fields: ReadonlyMap<string, unknown>): AgentStreamEvent | null {
  const kind = patchToKind(firstStrField(fields, ['kind', 'type'], 'text'));
  const id = firstStrField(fields, ['id', 'seq'], crypto.randomUUID());
  const body = firstStrField(fields, ['body', 'text', 'delta']);
  if (body === '' && kind === 'text') {
    return null;
  }
  const label = fields.get('label');
  const role = fields.get('role');
  const timestamp = fields.get('timestamp');
  const tool = fields.get('tool');
  const status = fields.get('status');
  return {
    id,
    kind,
    body,
    label: typeof label === 'string' ? label : undefined,
    role: role === 'user' || role === 'assistant' ? role : undefined,
    timestamp: typeof timestamp === 'string' ? timestamp : undefined,
    tool: typeof tool === 'string' ? tool : undefined,
    status: typeof status === 'string' ? status : undefined,
    rawPatchJSON: resolveRawPatchJSON(fields),
  };
}

export function createCanvasChatStream(sessionId: () => string | null) {
  const [events, setEvents] = createSignal<readonly AgentStreamEvent[]>([]);
  const [streaming, setStreaming] = createSignal(false);
  const [error, setError] = createSignal<string | null>(null);

  let offPatch: (() => void) | undefined;
  let offDone: (() => void) | undefined;
  let offError: (() => void) | undefined;

  const matchesSession = (fields: ReadonlyMap<string, unknown>): boolean => {
    const sid = firstStrField(fields, ['session_id', 'sessionId']);
    const active = sessionId();
    return active === null || sid === '' || sid === active;
  };

  const subscribe = (): void => {
    offPatch?.();
    offDone?.();
    offError?.();
    try {
      offPatch = Events.On(CANVAS_EVENT_CHAT_PATCH, (raw) => {
        const fields = asFieldMap(raw.data);
        if (!matchesSession(fields)) return;
        const mapped = toStreamEvent(fields);
        if (mapped === null) return;
        setStreaming(true);
        setEvents((prev) => [...prev, mapped]);
      });
      offDone = Events.On(CANVAS_EVENT_CHAT_DONE, (raw) => {
        const fields = asFieldMap(raw.data);
        if (!matchesSession(fields)) return;
        setStreaming(false);
      });
      offError = Events.On(CANVAS_EVENT_CHAT_ERROR, (raw) => {
        const fields = asFieldMap(raw.data);
        if (!matchesSession(fields)) return;
        setStreaming(false);
        setError(firstStrField(fields, ['message', 'error'], 'Chat stream failed'));
      });
    } catch {
      /* vite dev */
    }
  };

  subscribe();
  onCleanup(() => {
    offPatch?.();
    offDone?.();
    offError?.();
  });

  const reset = (): void => {
    setEvents([]);
    setStreaming(false);
    setError(null);
  };

  const interrupt = async (sid: string): Promise<boolean> => {
    const res = await api.canvasChatInterrupt(sid);
    if (!res.isOk()) {
      setError(res.error.message);
      return false;
    }
    setStreaming(false);
    return true;
  };

  return {
    events,
    streaming,
    error,
    reset,
    interrupt,
    subscribe,
  };
}
