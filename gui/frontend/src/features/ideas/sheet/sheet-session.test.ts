import { describe, expect, it } from 'bun:test';
import type { Idea, IdeaSheet, SaveIdeaSheetInput, IdeaSaveOutcome } from '../../../types/ideas';
import {
  AUTOSAVE_DELAY_MS,
  MAX_AUTOSAVE_WAIT_MS,
  RETRY_BASE_MS,
  RETRY_MAX_MS,
  createSheetSession,
  retryDelayMs,
  type SheetTimers,
} from './sheet-session';

function makeIdea(id: string, body: string, overrides: Partial<Idea> = {}): Idea {
  return {
    id,
    sheet_id: 'is-1',
    position: 0,
    body,
    label: '',
    question: '',
    promoted_kind: '',
    promoted_ref: '',
    ai_status: 'pending',
    ai_provider: '',
    ai_model: '',
    visited_at: '2026-12-01T10:00:00Z',
    created_at: '2026-12-01T10:00:00Z',
    updated_at: '2026-12-01T10:00:00Z',
    x: null,
    y: null,
    tags: [],
    revision: 1,
    private: false,
    pinned: false,
    ...overrides,
  };
}

function makeSheet(overrides: Partial<IdeaSheet> = {}): IdeaSheet {
  return { id: 'is-1', revision: 1, ideas: [], ...overrides };
}

interface Deferred<T> {
  readonly promise: Promise<T>;
  readonly resolve: (value: T) => void;
  readonly reject: (reason?: unknown) => void;
}

function deferred<T>(): Deferred<T> {
  const { promise, resolve, reject } = Promise.withResolvers<T>();
  return { promise, resolve, reject };
}

interface SaveCall {
  readonly input: SaveIdeaSheetInput;
  readonly deferred: Deferred<IdeaSaveOutcome>;
}

function manualSave(): {
  readonly calls: SaveCall[];
  readonly save: (input: SaveIdeaSheetInput) => Promise<IdeaSaveOutcome>;
} {
  const calls: SaveCall[] = [];
  const save = (input: SaveIdeaSheetInput): Promise<IdeaSaveOutcome> => {
    const pending = deferred<IdeaSaveOutcome>();
    calls.push({ input, deferred: pending });
    return pending.promise;
  };
  return { calls, save };
}

interface FakeTimers {
  readonly timers: SheetTimers;
  advance(ms: number): void;
  pending(): number;
}

function fakeTimers(): FakeTimers {
  let now = 0;
  let nextId = 1;
  const entries = new Map<number, { at: number; run: () => void }>();
  const timers: SheetTimers = {
    schedule: (run, delayMs) => {
      const id = nextId;
      nextId += 1;
      entries.set(id, { at: now + delayMs, run });
      return () => {
        entries.delete(id);
      };
    },
  };
  const advance = (ms: number): void => {
    const target = now + ms;
    for (;;) {
      let chosen: { id: number; at: number; run: () => void } | null = null;
      for (const [id, entry] of entries) {
        if (entry.at > target) {
          continue;
        }
        if (chosen === null || entry.at < chosen.at) {
          chosen = { id, at: entry.at, run: entry.run };
        }
      }
      if (chosen === null) {
        break;
      }
      entries.delete(chosen.id);
      now = chosen.at;
      chosen.run();
    }
    now = target;
  };
  return { timers, advance, pending: () => entries.size };
}

async function settle(): Promise<void> {
  for (let i = 0; i < 12; i += 1) {
    await Promise.resolve();
  }
}

describe('sheet session autosave', () => {
  it('saves a new sheet 500 ms after the last input and stores the new identity', async () => {
    const fake = fakeTimers();
    const { calls, save } = manualSave();
    const session = createSheetSession({
      sheet: null,
      save,
      reload: async () => null,
      timers: fake.timers,
    });

    session.setText('hello');
    fake.advance(AUTOSAVE_DELAY_MS - 1);
    expect(calls).toHaveLength(0);

    fake.advance(1);
    expect(calls).toHaveLength(1);
    expect(calls[0]?.input).toEqual({
      sheet_id: '',
      base_revision: 0,
      paragraphs: [{ body: 'hello', private: false }],
    });
    expect(session.state().kind).toBe('saving');

    calls[0]?.deferred.resolve({
      kind: 'saved',
      sheet: makeSheet({ id: 'is-1', revision: 1, ideas: [makeIdea('id-1', 'hello')] }),
    });
    await settle();

    expect(session.state()).toMatchObject({
      kind: 'idle',
      sheetId: 'is-1',
      revision: 1,
      text: 'hello',
      ideaIds: ['id-1'],
    });
    expect(fake.pending()).toBe(0);
  });

  it('restarts the 500 ms timer on every keystroke', () => {
    const fake = fakeTimers();
    const { calls, save } = manualSave();
    const session = createSheetSession({
      sheet: null,
      save,
      reload: async () => null,
      timers: fake.timers,
    });

    session.setText('a');
    fake.advance(400);
    session.setText('ab');
    fake.advance(400);
    expect(calls).toHaveLength(0);

    fake.advance(100);
    expect(calls).toHaveLength(1);
    expect(calls[0]?.input.paragraphs).toEqual([{ body: 'ab', private: false }]);
  });

  it('saves at the latest after 2 s while the user keeps typing', () => {
    const fake = fakeTimers();
    const { calls, save } = manualSave();
    const session = createSheetSession({
      sheet: null,
      save,
      reload: async () => null,
      timers: fake.timers,
    });

    session.setText('a');
    for (let i = 2; i <= 5; i += 1) {
      fake.advance(400);
      session.setText('a'.repeat(i));
    }
    expect(calls).toHaveLength(0);

    fake.advance(MAX_AUTOSAVE_WAIT_MS - 4 * 400);
    expect(calls).toHaveLength(1);
    expect(calls[0]?.input.paragraphs).toEqual([{ body: 'aaaaa', private: false }]);
  });

  it('never saves an empty new sheet', async () => {
    const fake = fakeTimers();
    const { calls, save } = manualSave();
    const session = createSheetSession({
      sheet: null,
      save,
      reload: async () => null,
      timers: fake.timers,
    });

    session.setText('   \n\n  ');
    fake.advance(10_000);
    expect(calls).toHaveLength(0);
    expect(await session.flush()).toBe(true);

    session.setText('draft');
    session.setText('');
    fake.advance(10_000);
    expect(calls).toHaveLength(0);
    expect(fake.pending()).toBe(0);
  });

  it('autosaves the first typed character of a new sheet', () => {
    const fake = fakeTimers();
    const { calls, save } = manualSave();
    const session = createSheetSession({
      sheet: null,
      initialText: 'A',
      save,
      reload: async () => null,
      timers: fake.timers,
    });

    expect(session.state()).toMatchObject({ kind: 'idle', text: 'A' });
    fake.advance(AUTOSAVE_DELAY_MS);
    expect(calls).toHaveLength(1);
    expect(calls[0]?.input.paragraphs).toEqual([{ body: 'A', private: false }]);
  });

  it('loads an existing sheet without dirtying it and saves when it is emptied', async () => {
    const fake = fakeTimers();
    const { calls, save } = manualSave();
    const sheet = makeSheet({
      id: 'is-9',
      revision: 3,
      ideas: [makeIdea('id-a', 'one'), makeIdea('id-b', 'two', { private: true })],
    });
    const session = createSheetSession({
      sheet,
      initialText: 'ignored',
      save,
      reload: async () => null,
      timers: fake.timers,
    });

    expect(session.state()).toMatchObject({
      kind: 'idle',
      sheetId: 'is-9',
      revision: 3,
      text: 'one\n\ntwo',
      ideaIds: ['id-a', 'id-b'],
      paragraphs: [
        { body: 'one', private: false },
        { body: 'two', private: true },
      ],
    });
    fake.advance(10_000);
    expect(calls).toHaveLength(0);
    expect(await session.flush()).toBe(true);
    expect(calls).toHaveLength(0);

    session.setText('');
    fake.advance(AUTOSAVE_DELAY_MS);
    expect(calls).toHaveLength(1);
    expect(calls[0]?.input).toEqual({ sheet_id: 'is-9', base_revision: 3, paragraphs: [] });
  });
});

describe('sheet session typing during a running save', () => {
  it('sends later text afterwards with the new revision', async () => {
    const fake = fakeTimers();
    const { calls, save } = manualSave();
    const session = createSheetSession({
      sheet: null,
      save,
      reload: async () => null,
      timers: fake.timers,
    });

    session.setText('a');
    fake.advance(AUTOSAVE_DELAY_MS);
    expect(calls).toHaveLength(1);

    session.setText('ab');
    fake.advance(AUTOSAVE_DELAY_MS);
    expect(calls).toHaveLength(1);

    calls[0]?.deferred.resolve({
      kind: 'saved',
      sheet: makeSheet({ id: 'is-1', revision: 1, ideas: [makeIdea('id-1', 'a')] }),
    });
    await settle();

    expect(calls).toHaveLength(2);
    expect(calls[1]?.input).toEqual({
      sheet_id: 'is-1',
      base_revision: 1,
      paragraphs: [{ body: 'ab', private: false }],
    });

    calls[1]?.deferred.resolve({
      kind: 'saved',
      sheet: makeSheet({ id: 'is-1', revision: 2, ideas: [makeIdea('id-1', 'ab')] }),
    });
    await settle();

    expect(session.state()).toMatchObject({ kind: 'idle', revision: 2, text: 'ab' });
  });

  it('never runs two saves at the same time', () => {
    const fake = fakeTimers();
    const { calls, save } = manualSave();
    const session = createSheetSession({
      sheet: null,
      save,
      reload: async () => null,
      timers: fake.timers,
    });

    session.setText('a');
    fake.advance(AUTOSAVE_DELAY_MS);
    session.setText('ab');
    fake.advance(MAX_AUTOSAVE_WAIT_MS);
    session.setText('abc');
    fake.advance(MAX_AUTOSAVE_WAIT_MS);
    expect(calls).toHaveLength(1);
  });
});

describe('sheet session failures', () => {
  it('keeps the text, retries with growing backoff up to 10 s forever and recovers', async () => {
    const fake = fakeTimers();
    const { calls, save } = manualSave();
    const session = createSheetSession({
      sheet: null,
      save,
      reload: async () => null,
      timers: fake.timers,
    });

    session.setText('keep me');
    const gaps: number[] = [];
    let produced = 0;
    for (let i = 0; i < 8; i += 1) {
      let waited = 0;
      while (calls.length === produced) {
        fake.advance(1);
        waited += 1;
        if (waited > 20_000) {
          throw new Error('no save attempt');
        }
      }
      gaps.push(waited);
      calls[produced]?.deferred.resolve({ kind: 'failed' });
      produced += 1;
      await settle();
      expect(session.state().kind).toBe('failed');
      expect(session.state().text).toBe('keep me');
    }

    expect(gaps).toEqual([
      AUTOSAVE_DELAY_MS,
      RETRY_BASE_MS,
      RETRY_BASE_MS * 2,
      RETRY_BASE_MS * 4,
      RETRY_BASE_MS * 8,
      RETRY_BASE_MS * 16,
      RETRY_MAX_MS,
      RETRY_MAX_MS,
    ]);

    session.setText('keep me updated');
    fake.advance(RETRY_MAX_MS);
    expect(calls).toHaveLength(9);
    expect(calls[8]?.input.paragraphs).toEqual([{ body: 'keep me updated', private: false }]);
    calls[8]?.deferred.resolve({
      kind: 'saved',
      sheet: makeSheet({ id: 'is-1', revision: 1, ideas: [makeIdea('id-1', 'keep me updated')] }),
    });
    await settle();
    expect(session.state()).toMatchObject({ kind: 'idle', text: 'keep me updated' });
  });

  it('does not hammer the backend while typing during a failure backoff', async () => {
    const fake = fakeTimers();
    const { calls, save } = manualSave();
    const session = createSheetSession({
      sheet: null,
      save,
      reload: async () => null,
      timers: fake.timers,
    });

    session.setText('first');
    fake.advance(AUTOSAVE_DELAY_MS);
    calls[0]?.deferred.resolve({ kind: 'failed' });
    await settle();

    session.setText('first more');
    fake.advance(RETRY_BASE_MS - 1);
    expect(calls).toHaveLength(1);

    fake.advance(1);
    expect(calls).toHaveLength(2);
    expect(calls[1]?.input.paragraphs).toEqual([{ body: 'first more', private: false }]);
    calls[1]?.deferred.resolve({ kind: 'failed' });
    await settle();

    fake.advance(RETRY_BASE_MS * 2);
    expect(calls).toHaveLength(3);
  });

  it('treats a rejected save as failed and keeps the text', async () => {
    const fake = fakeTimers();
    const session = createSheetSession({
      sheet: null,
      save: async () => {
        throw new Error('rpc down');
      },
      reload: async () => null,
      timers: fake.timers,
    });

    session.setText('safe');
    expect(await session.flush()).toBe(false);
    expect(session.state().kind).toBe('failed');
    expect(session.state().text).toBe('safe');
    expect(session.state().paragraphs).toEqual([{ body: 'safe', private: false }]);
  });

  it('retries immediately on flush while failed', async () => {
    const fake = fakeTimers();
    const { calls, save } = manualSave();
    const session = createSheetSession({
      sheet: null,
      save,
      reload: async () => null,
      timers: fake.timers,
    });

    session.setText('x');
    const firstFlush = (() => {
      const flushed = session.flush();
      calls[0]?.deferred.resolve({ kind: 'failed' });
      return flushed;
    })();
    expect(await firstFlush).toBe(false);

    const retry = session.flush();
    expect(calls).toHaveLength(2);
    calls[1]?.deferred.resolve({
      kind: 'saved',
      sheet: makeSheet({ id: 'is-1', revision: 1, ideas: [makeIdea('id-1', 'x')] }),
    });
    expect(await retry).toBe(true);
    expect(session.state().kind).toBe('idle');
  });
});

describe('sheet session conflict', () => {
  it('reloads the revision and saves the local text on top', async () => {
    const fake = fakeTimers();
    const { calls, save } = manualSave();
    const reloadCalls: string[] = [];
    const reload = (id: string): Promise<IdeaSheet | null> => {
      reloadCalls.push(id);
      return Promise.resolve(
        makeSheet({ id: 'is-1', revision: 7, ideas: [makeIdea('id-1', 'server text')] }),
      );
    };
    const session = createSheetSession({
      sheet: makeSheet({
        id: 'is-1',
        revision: 4,
        ideas: [makeIdea('id-1', 'old local')],
      }),
      save,
      reload,
      timers: fake.timers,
    });

    session.setText('local text');
    fake.advance(AUTOSAVE_DELAY_MS);
    expect(calls).toHaveLength(1);
    calls[0]?.deferred.resolve({ kind: 'conflict' });
    await settle();

    expect(reloadCalls).toEqual(['is-1']);
    expect(calls).toHaveLength(2);
    expect(calls[1]?.input).toEqual({
      sheet_id: 'is-1',
      base_revision: 7,
      paragraphs: [{ body: 'local text', private: false }],
    });
    expect(session.state().text).toBe('local text');

    calls[1]?.deferred.resolve({
      kind: 'saved',
      sheet: makeSheet({ id: 'is-1', revision: 8, ideas: [makeIdea('id-1', 'local text')] }),
    });
    await settle();

    expect(session.state()).toMatchObject({ kind: 'idle', revision: 8, text: 'local text' });
  });

  it('fails and retries when the reload fails', async () => {
    const fake = fakeTimers();
    const { calls, save } = manualSave();
    const session = createSheetSession({
      sheet: makeSheet({ id: 'is-1', revision: 2, ideas: [makeIdea('id-1', 'old')] }),
      save,
      reload: async () => null,
      timers: fake.timers,
    });

    session.setText('new');
    fake.advance(AUTOSAVE_DELAY_MS);
    calls[0]?.deferred.resolve({ kind: 'conflict' });
    await settle();

    expect(calls).toHaveLength(1);
    expect(session.state().kind).toBe('failed');
    expect(session.state().text).toBe('new');

    fake.advance(RETRY_BASE_MS);
    expect(calls).toHaveLength(2);
    expect(calls[1]?.input.base_revision).toBe(2);
  });

  it('gives up after repeated conflicts so a persistent conflict cannot spin forever', async () => {
    const fake = fakeTimers();
    const { calls, save } = manualSave();
    const session = createSheetSession({
      sheet: makeSheet({ id: 'is-1', revision: 2, ideas: [makeIdea('id-1', 'old')] }),
      save,
      reload: async () => makeSheet({ id: 'is-1', revision: 99, ideas: [] }),
      timers: fake.timers,
    });

    session.setText('new');
    fake.advance(AUTOSAVE_DELAY_MS);
    for (let i = 0; i < 3; i += 1) {
      calls[i]?.deferred.resolve({ kind: 'conflict' });
      await settle();
    }

    expect(calls).toHaveLength(3);
    expect(session.state().kind).toBe('failed');
  });
});

describe('sheet session flush and close', () => {
  it('flush saves immediately and resolves when done', async () => {
    const fake = fakeTimers();
    const { calls, save } = manualSave();
    const session = createSheetSession({
      sheet: null,
      save,
      reload: async () => null,
      timers: fake.timers,
    });

    session.setText('now');
    const flushed = session.flush();
    expect(calls).toHaveLength(1);
    calls[0]?.deferred.resolve({
      kind: 'saved',
      sheet: makeSheet({ id: 'is-1', revision: 1, ideas: [makeIdea('id-1', 'now')] }),
    });
    expect(await flushed).toBe(true);
    expect(session.state()).toMatchObject({ kind: 'idle', ideaIds: ['id-1'] });
  });

  it('closes during a pending save without losing newer text', async () => {
    const fake = fakeTimers();
    const { calls, save } = manualSave();
    const session = createSheetSession({
      sheet: null,
      save,
      reload: async () => null,
      timers: fake.timers,
    });

    session.setText('a');
    fake.advance(AUTOSAVE_DELAY_MS);
    session.setText('newer');
    const closed = session.flush();
    expect(calls).toHaveLength(1);

    calls[0]?.deferred.resolve({
      kind: 'saved',
      sheet: makeSheet({ id: 'is-1', revision: 1, ideas: [makeIdea('id-1', 'a')] }),
    });
    await settle();

    expect(calls).toHaveLength(2);
    expect(calls[1]?.input).toEqual({
      sheet_id: 'is-1',
      base_revision: 1,
      paragraphs: [{ body: 'newer', private: false }],
    });

    calls[1]?.deferred.resolve({
      kind: 'saved',
      sheet: makeSheet({ id: 'is-1', revision: 2, ideas: [makeIdea('id-1', 'newer')] }),
    });
    expect(await closed).toBe(true);
  });

  it('resolves flush false when the save fails so the caller can keep the sheet open', async () => {
    const fake = fakeTimers();
    const { calls, save } = manualSave();
    const session = createSheetSession({
      sheet: null,
      save,
      reload: async () => null,
      timers: fake.timers,
    });

    session.setText('unsaved');
    const flushed = session.flush();
    calls[0]?.deferred.resolve({ kind: 'failed' });
    expect(await flushed).toBe(false);
    expect(session.state()).toMatchObject({ kind: 'failed', text: 'unsaved' });
  });
});

describe('sheet session unmount', () => {
  it('a save started before dispose finishes and newer text is still stored', async () => {
    const fake = fakeTimers();
    const { calls, save } = manualSave();
    const session = createSheetSession({
      sheet: null,
      save,
      reload: async () => null,
      timers: fake.timers,
    });

    session.setText('a');
    fake.advance(AUTOSAVE_DELAY_MS);
    session.setText('ab');
    const flushed = session.flush();
    session.dispose();

    expect(calls).toHaveLength(1);
    calls[0]?.deferred.resolve({
      kind: 'saved',
      sheet: makeSheet({ id: 'is-1', revision: 1, ideas: [makeIdea('id-1', 'a')] }),
    });
    await settle();

    expect(calls).toHaveLength(2);
    expect(calls[1]?.input.paragraphs).toEqual([{ body: 'ab', private: false }]);
    calls[1]?.deferred.resolve({
      kind: 'saved',
      sheet: makeSheet({ id: 'is-1', revision: 2, ideas: [makeIdea('id-1', 'ab')] }),
    });
    expect(await flushed).toBe(true);
    expect(fake.pending()).toBe(0);
  });

  it('dispose clears pending timers and ignores later input', () => {
    const fake = fakeTimers();
    const { calls, save } = manualSave();
    const session = createSheetSession({
      sheet: null,
      save,
      reload: async () => null,
      timers: fake.timers,
    });

    session.setText('later');
    session.dispose();
    expect(fake.pending()).toBe(0);

    session.setText('ignored');
    fake.advance(10_000);
    expect(calls).toHaveLength(0);
    expect(session.state().text).toBe('later');
  });
});

const closeWithFailure = async (reload: () => Promise<IdeaSheet | null>) => {
  const fake = fakeTimers();
  const { calls, save } = manualSave();
  const session = createSheetSession({ sheet: makeSheet(), save, reload, timers: fake.timers });
  session.setText('keep me');
  void session.flush();
  session.dispose();
  calls[0]?.deferred.resolve({ kind: 'failed' });
  await settle();
  fake.advance(RETRY_BASE_MS);
  return { fake, calls };
};

describe('sheet session after closing', () => {
  it('keeps retrying text that was not stored yet', async () => {
    const { fake, calls } = await closeWithFailure(async () => null);
    expect(calls).toHaveLength(2);
    expect(calls[1]?.input.paragraphs).toEqual([{ body: 'keep me', private: false }]);
    calls[1]?.deferred.resolve({ kind: 'saved', sheet: makeSheet({ revision: 2 }) });
    await settle();
    expect(fake.pending()).toBe(0);
  });

  it('does not overwrite a sheet that was saved elsewhere meanwhile', async () => {
    const { fake, calls } = await closeWithFailure(async () => makeSheet({ revision: 9 }));
    calls[1]?.deferred.resolve({ kind: 'conflict' });
    await settle();
    fake.advance(RETRY_MAX_MS);
    expect(calls).toHaveLength(2);
    expect(fake.pending()).toBe(0);
  });
});

it('stores text typed during a running retry without another keystroke', async () => {
  const fake = fakeTimers();
  const { calls, save } = manualSave();
  const session = createSheetSession({
    sheet: makeSheet(),
    save,
    reload: async () => null,
    timers: fake.timers,
  });
  session.setText('a');
  fake.advance(AUTOSAVE_DELAY_MS);
  calls[0]?.deferred.resolve({ kind: 'failed' });
  await settle();
  fake.advance(RETRY_BASE_MS);
  expect(session.state().kind).toBe('failed');
  session.setText('ab');
  calls[1]?.deferred.resolve({ kind: 'saved', sheet: makeSheet({ revision: 2 }) });
  await settle();
  expect(calls[2]?.input).toMatchObject({ base_revision: 2, paragraphs: [{ body: 'ab' }] });
});

describe('sheet session privacy', () => {
  it('toggles the paragraph at the caret and carries the flag to replacements and insertions', () => {
    const fake = fakeTimers();
    const { save } = manualSave();
    const session = createSheetSession({
      sheet: null,
      save,
      reload: async () => null,
      timers: fake.timers,
    });

    session.setText('first\n\nsecond');
    expect(session.togglePrivate(2)).toEqual({ index: 0, isPrivate: true });
    expect(session.state().paragraphs).toEqual([
      { body: 'first', private: true },
      { body: 'second', private: false },
    ]);

    session.setText('first edited\n\nsecond');
    expect(session.state().paragraphs).toEqual([
      { body: 'first edited', private: true },
      { body: 'second', private: false },
    ]);

    session.setText('first edited\n\nsecond\n\nthird');
    expect(session.state().paragraphs[2]).toEqual({ body: 'third', private: false });

    session.setText('first edited\n\nsecond');
    expect(session.togglePrivate(4)).toEqual({ index: 0, isPrivate: false });
    expect(session.state().paragraphs[0]?.private).toBe(false);
  });

  it('returns null when there is no paragraph and keeps separators on the paragraph before', () => {
    const fake = fakeTimers();
    const { save } = manualSave();
    const session = createSheetSession({
      sheet: null,
      save,
      reload: async () => null,
      timers: fake.timers,
    });

    expect(session.togglePrivate(0)).toBeNull();
    session.setText('alpha\n\nbeta');
    expect(session.togglePrivate(5)).toEqual({ index: 0, isPrivate: true });
  });

  it('saves privacy flags and notifies subscribers of every state kind', async () => {
    const fake = fakeTimers();
    const { calls, save } = manualSave();
    const session = createSheetSession({
      sheet: null,
      save,
      reload: async () => null,
      timers: fake.timers,
    });
    const kinds: string[] = [];
    const unsubscribe = session.subscribe((state) => kinds.push(state.kind));
    session.setText('secret');
    session.togglePrivate(0);
    fake.advance(AUTOSAVE_DELAY_MS);
    expect(calls[0]?.input.paragraphs).toEqual([{ body: 'secret', private: true }]);
    calls[0]?.deferred.resolve({ kind: 'failed' });
    await settle();
    expect(kinds).toEqual(['idle', 'idle', 'saving', 'failed']);
    unsubscribe();
    session.setText('secret two');
    expect(kinds).toEqual(['idle', 'idle', 'saving', 'failed']);
  });
});

describe('retryDelayMs', () => {
  it('doubles the base delay and caps it at ten seconds', () => {
    expect([1, 2, 3, 4, 5, 6, 7].map((attempt) => retryDelayMs(attempt))).toEqual([
      500, 1000, 2000, 4000, 8000, 10_000, 10_000,
    ]);
  });
});
