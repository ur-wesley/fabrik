import { Events } from '@wailsio/runtime';
import { createRoot, createSignal } from 'solid-js';
import { api } from '../lib/api';
import {
  emptyChatActivityState,
  isSessionWorking,
  reduceChatDone,
  reduceChatError,
  reduceChatPatch,
  reduceMarkWorking,
  type ChatActivityState,
} from './chat-activity';
import { normalizeTerminalRepoKey } from './terminal-prefs';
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

// Every chat event and every snapshot request takes the next number. A snapshot may only change a session whose
// last event came before the request was sent, so a patch or done that lands while the request is in flight wins.
let activitySeq = 0;
const lastEventSeq = new Map<string, number>();

function noteEvent(sessionId: string): void {
  activitySeq += 1;
  lastEventSeq.set(sessionId, activitySeq);
}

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
  const [sessionRepoById, setSessionRepoById] = createSignal<Readonly<Record<string, string>>>({});

  const setSessionRepo = (sessionId: string, repoPath: string | null | undefined): void => {
    const sid = sessionId.trim();
    if (sid === '' || repoPath === undefined) {
      return;
    }
    const key = normalizeTerminalRepoKey(repoPath);
    setSessionRepoById((prev) => {
      if (key === '') {
        if (!(sid in prev)) {
          return prev;
        }
        const next = { ...prev };
        delete next[sid];
        return next;
      }
      return prev[sid] === key ? prev : { ...prev, [sid]: key };
    });
  };

  const markWorking = (sessionId: string, active: boolean, repoPath?: string | null): void => {
    const sid = sessionId.trim();
    if (sid === '') {
      return;
    }
    if (repoPath !== undefined) {
      setSessionRepo(sid, repoPath);
    }
    setActivity((prev) => reduceMarkWorking(prev, sid, active));
  };

  const activeChatsByRepo = (): Readonly<Record<string, number>> => {
    const act = activity();
    const repoMap = sessionRepoById();
    const counts: Record<string, number> = {};
    for (const sid of Object.keys(act.sessions)) {
      if (!isSessionWorking(act, sid)) {
        continue;
      }
      const repoKey = repoMap[sid] ?? '';
      if (repoKey !== '') {
        counts[repoKey] = (counts[repoKey] ?? 0) + 1;
      }
    }
    return counts;
  };

  const resetForTests = (): void => {
    setActivity(emptyChatActivityState());
    setSessionRepoById({});
  };

  return { activity, setActivity, setSessionRepo, markWorking, activeChatsByRepo, resetForTests };
}

const chatActivityRoot = createRoot(useChatActivityStoreRoot);

export function useChatActivityStore(): {
  readonly activity: () => ChatActivityState;
  readonly markWorking: (sessionId: string, active: boolean, repoPath?: string | null) => void;
  readonly activeChatsByRepo: () => Readonly<Record<string, number>>;
  readonly resetForTests: () => void;
} {
  return {
    activity: chatActivityRoot.activity,
    // A marker set from outside (a local send, or a stop) is a fresh event, so a snapshot in flight does not clear it.
    markWorking: (sessionId, active, repoPath) => {
      const sid = sessionId.trim();
      if (sid !== '') {
        noteEvent(sid);
      }
      chatActivityRoot.markWorking(sessionId, active, repoPath);
    },
    activeChatsByRepo: chatActivityRoot.activeChatsByRepo,
    resetForTests: () => {
      lastEventSeq.clear();
      chatActivityRoot.resetForTests();
    },
  };
}

// Reconciles the activity markers with the backend's active chats, which may include chats another window or a
// paired device started. Markers for sessions the snapshot does not list are cleared, unless an event for that
// session arrived after the request was sent.
export async function hydrateActiveChatSessions(): Promise<void> {
  activitySeq += 1;
  const sentSeq = activitySeq;
  const res = await api.canvasChatListActiveSessions();
  if (res.isErr()) {
    return;
  }
  const { activity, setSessionRepo, markWorking } = chatActivityRoot;
  const listed = new Set(res.value.map((entry) => entry.session_id));
  const touchedSince = (sid: string): boolean => (lastEventSeq.get(sid) ?? 0) >= sentSeq;
  for (const sid of Object.keys(activity().sessions)) {
    if (!listed.has(sid) && !touchedSince(sid) && isSessionWorking(activity(), sid)) {
      markWorking(sid, false);
    }
  }
  for (const entry of res.value) {
    const sid = entry.session_id.trim();
    if (sid === '' || touchedSince(sid)) {
      continue;
    }
    setSessionRepo(sid, entry.repo_path);
    markWorking(sid, true);
  }
}

export function mountChatActivityCoordinator(): () => void {
  const { setActivity, setSessionRepo } = chatActivityRoot;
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
        noteEvent(sid);
        if ((data.repo_path ?? '').trim() !== '') {
          setSessionRepo(sid, data.repo_path);
        }
        setActivity((prev) => reduceMarkWorking(reduceChatPatch(prev, sid, data.event), sid, true));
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
        noteEvent(sid);
        if ((payload.data.repo_path ?? '').trim() !== '') {
          setSessionRepo(sid, payload.data.repo_path);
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
        // A refused send never started a turn, so the running turn is still working.
        if (data.rejected === true) {
          return;
        }
        noteEvent(sid);
        if ((data.repo_path ?? '').trim() !== '') {
          setSessionRepo(sid, data.repo_path);
        }
        setActivity((prev) => reduceChatError(prev, sid, data.error ?? ''));
      }),
    );
    // A resync means events may have been missed, so the active chats are read again.
    unsubs.push(
      Events.On('env:resync', () => {
        void hydrateActiveChatSessions();
      }),
    );
  } catch {
    /* non-Wails dev runtime */
  }
  void hydrateActiveChatSessions();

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
