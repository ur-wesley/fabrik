import type {
  CanvasChatQueueEvent,
  CanvasChatQueueItem,
} from '../../../../bindings/github.com/ur-wesley/fabrik/gui/models';
import type { SteerOutcome } from '../../../../bindings/github.com/ur-wesley/fabrik/cli/canvasapi/models.js';
import { rawStrArg, strArg } from './helpers';

/** In-memory queues so the vite-dev mocks behave like a session that keeps queueing work. */
const MOCK_QUEUES = new Map<string, CanvasChatQueueItem[]>();
const MOCK_PAUSED = new Set<string>();
let mockQueueCounter = 0;

function mockQueueItems(sessionID: string): CanvasChatQueueItem[] {
  const existing = MOCK_QUEUES.get(sessionID);
  if (existing !== undefined) {
    return existing;
  }
  const created: CanvasChatQueueItem[] = [];
  MOCK_QUEUES.set(sessionID, created);
  return created;
}

function renumberQueue(items: readonly CanvasChatQueueItem[]): void {
  items.forEach((entry, index) => {
    entry.position = index + 1;
  });
}

function mockQueueEvent(sessionID: string, startedID = ''): CanvasChatQueueEvent {
  return {
    session_id: sessionID,
    items: mockQueueItems(sessionID).map((entry) => ({ ...entry })),
    paused: MOCK_PAUSED.has(sessionID),
    can_steer: true,
    ...(startedID === '' ? {} : { started_id: startedID }),
  };
}

function mockQueueEntry(
  sessionID: string,
  body: string,
  attachmentsJSON: string,
  position: number,
): CanvasChatQueueItem {
  mockQueueCounter += 1;
  return {
    id: `cq-mock-${mockQueueCounter}`,
    session_id: sessionID,
    body,
    attachments_json: attachmentsJSON,
    source: 'user',
    position,
    created_at: new Date().toISOString(),
  };
}

export const CANVAS_CHAT_QUEUE_MOCK_HANDLERS = {
  CanvasChatEnqueue: (args: readonly unknown[]): CanvasChatQueueItem => {
    const sessionID = strArg(args, 0, 'cas-mock');
    const items = mockQueueItems(sessionID);
    const entry = mockQueueEntry(
      sessionID,
      rawStrArg(args, 1),
      rawStrArg(args, 2),
      items.length + 1,
    );
    items.push(entry);
    return { ...entry };
  },
  CanvasChatListQueue: (args: readonly unknown[]): CanvasChatQueueEvent =>
    mockQueueEvent(strArg(args, 0, 'cas-mock')),
  CanvasChatEditQueued: (args: readonly unknown[]): CanvasChatQueueItem => {
    const sessionID = strArg(args, 0, 'cas-mock');
    const queueID = rawStrArg(args, 1);
    const items = mockQueueItems(sessionID);
    const entry = items.find((item) => item.id === queueID);
    if (entry === undefined) {
      return {
        id: queueID,
        session_id: sessionID,
        body: rawStrArg(args, 2),
        attachments_json: '',
        source: 'user',
        position: items.length + 1,
        created_at: new Date().toISOString(),
      };
    }
    entry.body = rawStrArg(args, 2);
    return { ...entry };
  },
  CanvasChatRemoveQueued: (args: readonly unknown[]): void => {
    const items = mockQueueItems(strArg(args, 0, 'cas-mock'));
    const index = items.findIndex((entry) => entry.id === rawStrArg(args, 1));
    if (index >= 0) {
      items.splice(index, 1);
      renumberQueue(items);
    }
  },
  CanvasChatSteer: (args: readonly unknown[]): void => {
    const items = mockQueueItems(strArg(args, 0, 'cas-mock'));
    const index = items.findIndex((entry) => entry.id === rawStrArg(args, 1));
    if (index <= 0) {
      return;
    }
    const [steered] = items.splice(index, 1);
    if (steered !== undefined) {
      items.unshift(steered);
    }
    renumberQueue(items);
  },
  CanvasChatSteerDirect: (args: readonly unknown[]): SteerOutcome => {
    const sessionID = strArg(args, 0, 'cas-mock');
    const items = mockQueueItems(sessionID);
    const entry = mockQueueEntry(sessionID, rawStrArg(args, 1), rawStrArg(args, 2), 1);
    items.unshift(entry);
    renumberQueue(items);
    return { mode: 'started', start_now: true };
  },
  CanvasChatReorderQueued: (args: readonly unknown[]): void => {
    const sessionID = strArg(args, 0, 'cas-mock');
    const queueID = rawStrArg(args, 1);
    const beforeQueueID = rawStrArg(args, 2);
    const items = mockQueueItems(sessionID);
    const index = items.findIndex((entry) => entry.id === queueID);
    if (index < 0) {
      return;
    }
    const [moved] = items.splice(index, 1);
    if (moved === undefined) {
      return;
    }
    if (beforeQueueID === '') {
      items.push(moved);
    } else {
      const beforeIndex = items.findIndex((entry) => entry.id === beforeQueueID);
      if (beforeIndex < 0) {
        items.splice(index, 0, moved);
        return;
      }
      items.splice(beforeIndex, 0, moved);
    }
    renumberQueue(items);
  },
  CanvasChatResumeQueue: (args: readonly unknown[]): void => {
    MOCK_PAUSED.delete(strArg(args, 0, 'cas-mock'));
  },
  CanvasChatResumeAutoContinue: (_args: readonly unknown[]): void => undefined,
};
