import { describe, expect, test } from 'bun:test';
import { T3ChatBridge, frameOriginFromUrl, type T3ChatFrameTarget } from './bridge';
import {
  T3_CHAT_CHILD_SOURCE,
  T3_CHAT_HOST_SOURCE,
  parseT3ChatChildMessage,
  t3ChatContextMessage,
  t3ChatNewThreadMessage,
  t3ChatOpenThreadMessage,
  type T3ChatChildSelection,
} from './bridge-messages';

const FRAME_URL = 'http://127.0.0.1:4567/embed/login?next=%2F&token=secret-token';
const ORIGIN = 'http://127.0.0.1:4567';

function createTarget() {
  const sent: { message: unknown; targetOrigin: string }[] = [];
  const target: T3ChatFrameTarget = {
    postMessage: (message, targetOrigin) => {
      sent.push({ message, targetOrigin });
    },
  };
  return { target, sent };
}

function childReady() {
  return { source: T3_CHAT_CHILD_SOURCE, v: 1, type: 'ready' };
}

function childSelection(
  cause: 'user' | 'host',
  threadId: string | null,
  projectPath: string | null,
) {
  return {
    source: T3_CHAT_CHILD_SOURCE,
    v: 1,
    type: 'selection',
    cause,
    threadId,
    projectPath,
  };
}

describe('frameOriginFromUrl', () => {
  test('accepts only http(s) URLs and returns their exact origin', () => {
    expect(frameOriginFromUrl(FRAME_URL)).toBe(ORIGIN);
    expect(frameOriginFromUrl('https://chat.example.test:9443/x?y=1')).toBe(
      'https://chat.example.test:9443',
    );
    expect(frameOriginFromUrl('javascript:alert(1)')).toBeNull();
    expect(frameOriginFromUrl('file:///C:/x')).toBeNull();
    expect(frameOriginFromUrl('not a url')).toBeNull();
  });
});

describe('parseT3ChatChildMessage', () => {
  test('accepts exact ready and selection shapes', () => {
    expect(parseT3ChatChildMessage(childReady())).toEqual({
      source: T3_CHAT_CHILD_SOURCE,
      v: 1,
      type: 'ready',
    });
    expect(parseT3ChatChildMessage(childSelection('user', 't-1', 'C:\\Repo'))).toEqual({
      source: T3_CHAT_CHILD_SOURCE,
      v: 1,
      type: 'selection',
      cause: 'user',
      threadId: 't-1',
      projectPath: 'C:\\Repo',
    });
    expect(parseT3ChatChildMessage(childSelection('host', null, null))).toMatchObject({
      threadId: null,
      projectPath: null,
    });
  });

  test('rejects wrong source, version, type, cause and field types', () => {
    expect(parseT3ChatChildMessage({ ...childReady(), source: 't3code' })).toBeNull();
    expect(parseT3ChatChildMessage({ ...childReady(), v: 2 })).toBeNull();
    expect(parseT3ChatChildMessage({ ...childReady(), type: 'context' })).toBeNull();
    expect(parseT3ChatChildMessage(childSelection('robot' as 'user', 't-1', null))).toBeNull();
    expect(
      parseT3ChatChildMessage({ ...childSelection('user', 't-1', null), threadId: 4 }),
    ).toBeNull();
    expect(
      parseT3ChatChildMessage({ ...childSelection('user', 't-1', null), projectPath: 4 }),
    ).toBeNull();
    expect(parseT3ChatChildMessage(null)).toBeNull();
    expect(parseT3ChatChildMessage('ready')).toBeNull();
  });
});

describe('parent message shapes', () => {
  test('match FRAME CONTRACT v1 exactly', () => {
    expect(t3ChatContextMessage('dark', 'C:\\Repo')).toEqual({
      source: T3_CHAT_HOST_SOURCE,
      v: 1,
      type: 'context',
      theme: 'dark',
      projectPath: 'C:\\Repo',
    });
    expect(t3ChatContextMessage('light', null)).toEqual({
      source: T3_CHAT_HOST_SOURCE,
      v: 1,
      type: 'context',
      theme: 'light',
      projectPath: null,
    });
    expect(t3ChatOpenThreadMessage('t-9')).toEqual({
      source: T3_CHAT_HOST_SOURCE,
      v: 1,
      type: 'open-thread',
      threadId: 't-9',
    });
    expect(t3ChatNewThreadMessage('C:\\Repo')).toEqual({
      source: T3_CHAT_HOST_SOURCE,
      v: 1,
      type: 'new-thread',
      projectPath: 'C:\\Repo',
    });
  });
});

describe('T3ChatBridge', () => {
  test('ignores wrong source, wrong origin and wrong shape', () => {
    const { target, sent } = createTarget();
    const bridge = new T3ChatBridge();
    expect(bridge.attach(target, FRAME_URL)).toBe(true);
    const wrongSource = {};
    expect(bridge.handleMessage({ data: childReady(), origin: ORIGIN, source: wrongSource })).toBe(
      'ignored',
    );
    expect(
      bridge.handleMessage({ data: childReady(), origin: 'http://127.0.0.1:9999', source: target }),
    ).toBe('ignored');
    expect(
      bridge.handleMessage({ data: { ...childReady(), v: 2 }, origin: ORIGIN, source: target }),
    ).toBe('ignored');
    expect(sent).toEqual([]);
  });

  test('invalid frame URL refuses to attach', () => {
    const { target } = createTarget();
    const bridge = new T3ChatBridge();
    expect(bridge.attach(target, 'javascript:alert(1)')).toBe(false);
    expect(bridge.isAttached()).toBe(false);
  });

  test('ready sends context with explicit targetOrigin, then dedupes unchanged context', () => {
    const { target, sent } = createTarget();
    const bridge = new T3ChatBridge();
    bridge.attach(target, FRAME_URL);
    bridge.setContext('dark', 'C:\\Repo');
    expect(sent).toEqual([]);
    expect(bridge.handleMessage({ data: childReady(), origin: ORIGIN, source: target })).toBe(
      'ready',
    );
    expect(sent).toEqual([
      { message: t3ChatContextMessage('dark', 'C:\\Repo'), targetOrigin: ORIGIN },
    ]);
    bridge.setContext('dark', 'C:\\Repo');
    expect(sent).toHaveLength(1);
    bridge.setContext('dark', 'c:/repo');
    expect(sent).toHaveLength(1);
    bridge.setContext('light', 'C:\\Repo');
    expect(sent).toHaveLength(2);
    expect(sent[1]?.message).toEqual(t3ChatContextMessage('light', 'C:\\Repo'));
    bridge.setContext('light', 'C:\\Other');
    expect(sent).toHaveLength(3);
    expect(sent[2]?.message).toEqual(t3ChatContextMessage('light', 'C:\\Other'));
    expect(sent.every((entry) => entry.targetOrigin === ORIGIN)).toBe(true);
  });

  test('keeps only the latest pending request and sends it on ready after context', () => {
    const { target, sent } = createTarget();
    const bridge = new T3ChatBridge();
    bridge.attach(target, FRAME_URL);
    bridge.setContext('dark', null);
    bridge.requestOpenThread('thread-a');
    bridge.requestNewThread('C:\\Repo');
    expect(bridge.pendingRequest()).toEqual({ type: 'new-thread', projectPath: 'C:\\Repo' });
    bridge.handleMessage({ data: childReady(), origin: ORIGIN, source: target });
    expect(sent.map((entry) => entry.message)).toEqual([
      t3ChatContextMessage('dark', null),
      t3ChatNewThreadMessage('C:\\Repo'),
    ]);
    expect(bridge.pendingRequest()).toBeNull();
    bridge.requestOpenThread('thread-b');
    expect(sent.at(-1)?.message).toEqual(t3ChatOpenThreadMessage('thread-b'));
  });

  test('user selection reaches the app and never posts a message back', () => {
    const { target, sent } = createTarget();
    const selections: T3ChatChildSelection[] = [];
    const bridge = new T3ChatBridge({ onSelection: (selection) => selections.push(selection) });
    bridge.attach(target, FRAME_URL);
    bridge.handleMessage({ data: childReady(), origin: ORIGIN, source: target });
    const before = sent.length;
    expect(
      bridge.handleMessage({
        data: childSelection('user', 't-1', 'C:\\Repo'),
        origin: ORIGIN,
        source: target,
      }),
    ).toBe('selection');
    expect(selections).toHaveLength(1);
    expect(selections[0]?.cause).toBe('user');
    expect(sent).toHaveLength(before);
    // Identical repeat is ignored (no loop).
    expect(
      bridge.handleMessage({
        data: childSelection('user', 't-1', 'C:\\Repo'),
        origin: ORIGIN,
        source: target,
      }),
    ).toBe('ignored');
    expect(selections).toHaveLength(1);
    expect(sent).toHaveLength(before);
    // Fabrik following the user's project selection does not echo context back.
    bridge.setContext('dark', 'C:\\Repo');
    expect(sent).toHaveLength(before);
    // A genuinely new project still sends context.
    bridge.setContext('dark', 'C:\\Other');
    expect(sent).toHaveLength(before + 1);
  });

  test('a thread pick in the current project does not swallow a later switch back', () => {
    const { target, sent } = createTarget();
    const bridge = new T3ChatBridge();
    bridge.attach(target, FRAME_URL);
    bridge.setContext('dark', 'C:\\Repo');
    bridge.handleMessage({ data: childReady(), origin: ORIGIN, source: target });
    bridge.handleMessage({
      data: childSelection('user', 't-2', 'C:\\Repo'),
      origin: ORIGIN,
      source: target,
    });
    const before = sent.length;
    bridge.setContext('dark', 'C:\\Other');
    bridge.setContext('dark', 'C:\\Repo');
    expect(sent).toHaveLength(before + 2);
  });

  test('host selection only updates the remembered thread and posts nothing', () => {
    const { target, sent } = createTarget();
    const selections: T3ChatChildSelection[] = [];
    const bridge = new T3ChatBridge({ onSelection: (selection) => selections.push(selection) });
    bridge.attach(target, FRAME_URL);
    bridge.handleMessage({ data: childReady(), origin: ORIGIN, source: target });
    const before = sent.length;
    bridge.handleMessage({
      data: childSelection('host', 't-host', 'C:\\Other'),
      origin: ORIGIN,
      source: target,
    });
    expect(selections).toHaveLength(1);
    expect(selections[0]?.cause).toBe('host');
    expect(selections[0]?.threadId).toBe('t-host');
    expect(sent).toHaveLength(before);
  });

  test('a theme change after a user selection is still sent', () => {
    const { target, sent } = createTarget();
    const bridge = new T3ChatBridge();
    bridge.attach(target, FRAME_URL);
    bridge.setContext('dark', 'C:\\Old');
    bridge.handleMessage({ data: childReady(), origin: ORIGIN, source: target });
    const before = sent.length;
    bridge.handleMessage({
      data: childSelection('user', 't-1', 'C:\\Repo'),
      origin: ORIGIN,
      source: target,
    });
    bridge.setContext('dark', 'C:\\Repo');
    expect(sent).toHaveLength(before);
    bridge.setContext('light', 'C:\\Repo');
    expect(sent).toHaveLength(before + 1);
    expect(sent.at(-1)?.message).toEqual(t3ChatContextMessage('light', 'C:\\Repo'));
  });

  test('detach stops accepting messages and clears readiness', () => {
    const { target, sent } = createTarget();
    const bridge = new T3ChatBridge();
    bridge.attach(target, FRAME_URL);
    bridge.handleMessage({ data: childReady(), origin: ORIGIN, source: target });
    bridge.detach();
    expect(bridge.isReady()).toBe(false);
    expect(bridge.handleMessage({ data: childReady(), origin: ORIGIN, source: target })).toBe(
      'ignored',
    );
    expect(sent).toHaveLength(1);
  });
});
