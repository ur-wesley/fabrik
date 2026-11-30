import { Events } from '@wailsio/runtime';
import { createRoot, createSignal } from 'solid-js';
import {
  emptyChatActivityState,
  reduceChatDone,
  reduceChatError,
  reduceChatPatch,
  reduceMarkWorking,
  type ChatActivityState,
} from '../features/chats/chat-activity';
import type {
  CanvasChatDoneEnvelope,
  CanvasChatErrorEnvelope,
  CanvasChatPatchEnvelope,
} from '../types/canvas';
import {
  CANVAS_EVENT_CHAT_DONE,
  CANVAS_EVENT_CHAT_ERROR,
  CANVAS_EVENT_CHAT_PATCH,
} from '../types/canvas';

function isObjectRecord(raw: unknown): raw is Record<string, unknown> {
  return typeof raw === 'object' && raw !== null;
}

function isPatchEnvelope(raw: unknown): raw is CanvasChatPatchEnvelope {
  return isObjectRecord(raw) && 'event' in raw;
}

function isDoneEnvelope(raw: unknown): raw is CanvasChatDoneEnvelope {
  return isObjectRecord(raw) && 'session_id' in raw;
}

function isErrorEnvelope(raw: unknown): raw is CanvasChatErrorEnvelope {
  return isObjectRecord(raw) && 'session_id' in raw;
}

function useChatActivityStoreRoot() {
  const [activity, setActivity] = createSignal<ChatActivityState>(emptyChatActivityState());

  const markWorking = (sessionId: string, active: boolean): void => {
    const sid = sessionId.trim();
    if (sid === '') {
      return;
    }
    setActivity((prev) => reduceMarkWorking(prev, sid, active));
  };

  return { activity, setActivity, markWorking };
}

const chatActivityRoot = createRoot(useChatActivityStoreRoot);

export function useChatActivityStore(): {
  readonly activity: () => ChatActivityState;
  readonly markWorking: (sessionId: string, active: boolean) => void;
} {
  return {
    activity: chatActivityRoot.activity,
    markWorking: chatActivityRoot.markWorking,
  };
}

export function mountChatActivityCoordinator(): () => void {
  const { setActivity } = chatActivityRoot;
  const unsubs: (() => void)[] = [];
  try {
    unsubs.push(
      Events.On(CANVAS_EVENT_CHAT_PATCH, (payload) => {
        if (!isPatchEnvelope(payload.data)) {
          return;
        }
        const data = payload.data;
        const sid = (data.session_id ?? '').trim();
        if (sid === '') {
          return;
        }
        setActivity((prev) => reduceChatPatch(prev, sid, data.event));
        const kind = (data.event.kind ?? '').trim();
        if (kind === 'question' || kind === 'permission') {
          const status = (data.event.status ?? '').trim().toLowerCase();
          if (status === 'pending') {
            setActivity((prev) => reduceMarkWorking(prev, sid, true));
          }
        }
      }),
    );
    unsubs.push(
      Events.On(CANVAS_EVENT_CHAT_DONE, (payload) => {
        if (!isDoneEnvelope(payload.data)) {
          return;
        }
        const sid = (payload.data.session_id ?? '').trim();
        if (sid === '') {
          return;
        }
        setActivity((prev) => reduceChatDone(prev, sid));
      }),
    );
    unsubs.push(
      Events.On(CANVAS_EVENT_CHAT_ERROR, (payload: { readonly data: unknown }) => {
        const data = payload.data;
        if (!isErrorEnvelope(data)) {
          return;
        }
        const sid = (data.session_id ?? '').trim();
        if (sid === '') {
          return;
        }
        setActivity((prev) => reduceChatError(prev, sid, data.error ?? ''));
      }),
    );
  } catch {
    /* non-Wails dev runtime */
  }

  return () => {
    for (const off of unsubs) {
      try {
        off();
      } catch {
        /* already unsubscribed */
      }
    }
  };
}
