import { afterEach, describe, expect, it, jest, spyOn } from 'bun:test';
import { ResultAsync } from '@ur-wesley/ts-prelude/result';
import { createSignal } from 'solid-js';
import type { JSX } from 'solid-js';
import { render } from 'solid-js/web';
import type {
  Idea,
  IdeaContinuation,
  IdeaNudges,
  IdeaSheet as IdeaSheetData,
  SaveIdeaSheetInput,
  IdeaSaveOutcome,
} from '../../../types/ideas';
import { api } from '../../../lib/api';
import { CLOSE_FLUSH_TIMEOUT_MS, IdeaSheet } from './idea-sheet';
import { SAVE_FAILED_TEXT } from './sheet-chrome';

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

function makeSheet(overrides: Partial<IdeaSheetData> = {}): IdeaSheetData {
  return { id: 'is-1', revision: 1, ideas: [], ...overrides };
}

function saved(sheet: IdeaSheetData): IdeaSaveOutcome {
  return { kind: 'saved', sheet };
}

function savedPromise(sheet: IdeaSheetData): Promise<IdeaSaveOutcome> {
  return Promise.resolve(saved(sheet));
}

function reloadNothing(): Promise<IdeaSheetData | null> {
  return Promise.resolve(null);
}

function failedPromise(): Promise<IdeaSaveOutcome> {
  return Promise.resolve({ kind: 'failed' });
}

const noopClose = (): void => undefined;

let host: HTMLDivElement | null = null;
let dispose: (() => void) | null = null;

function mount(view: () => JSX.Element): HTMLDivElement {
  host = document.createElement('div');
  document.body.appendChild(host);
  dispose = render(view, host);
  return host;
}

function textarea(): HTMLTextAreaElement {
  const el = document.querySelector<HTMLTextAreaElement>('textarea[aria-label="Ideas sheet"]');
  if (el === null) {
    throw new Error('textarea not rendered');
  }
  return el;
}

function typeInto(value: string): void {
  const el = textarea();
  el.value = value;
  el.dispatchEvent(new Event('input', { bubbles: true }));
}

function keyEvent(init: KeyboardEventInit & { readonly isComposing?: boolean }): KeyboardEvent {
  const event = new KeyboardEvent('keydown', {
    bubbles: true,
    cancelable: true,
    ...init,
  });
  if (init.isComposing === true) {
    Object.defineProperty(event, 'isComposing', { value: true });
  }
  return event;
}

function press(label: string): void {
  const button = document.querySelector<HTMLButtonElement>(`button[aria-label="${label}"]`);
  if (button === null) {
    throw new Error(`no button ${label}`);
  }
  button.click();
}

async function settle(): Promise<void> {
  for (let i = 0; i < 12; i += 1) {
    await Promise.resolve();
  }
}

afterEach(() => {
  dispose?.();
  dispose = null;
  host?.remove();
  host = null;
  jest.useRealTimers();
});

describe('IdeaSheet rendering', () => {
  it('shows an existing sheet in a labelled textarea and puts the caret at the end of the focused idea', () => {
    const sheet = makeSheet({
      id: 'is-1',
      revision: 2,
      ideas: [makeIdea('idea-a', 'first'), makeIdea('idea-b', 'second')],
    });
    const save = (): Promise<IdeaSaveOutcome> => savedPromise(sheet);
    mount(() => (
      <IdeaSheet
        sheet={sheet}
        focusIdeaId="idea-a"
        save={save}
        reload={reloadNothing}
        onClose={noopClose}
      />
    ));

    const el = textarea();
    expect(el.value).toBe('first\n\nsecond');
    expect(document.activeElement).toBe(el);
    expect(el.selectionStart).toBe(5);
    expect(el.selectionEnd).toBe(5);
    expect(document.body.textContent).not.toContain(SAVE_FAILED_TEXT);
  });

  it('starts a new sheet with the first typed character and the caret at its end', () => {
    const saveCalls: SaveIdeaSheetInput[] = [];
    const save = (input: SaveIdeaSheetInput): Promise<IdeaSaveOutcome> => {
      saveCalls.push(input);
      return savedPromise(makeSheet({ ideas: [makeIdea('idea-1', 'H')] }));
    };
    mount(() => (
      <IdeaSheet
        sheet={null}
        initialText="H"
        save={save}
        reload={reloadNothing}
        onClose={noopClose}
      />
    ));

    const el = textarea();
    expect(el.value).toBe('H');
    expect(el.selectionStart).toBe(1);
    expect(saveCalls).toHaveLength(0);
  });

  it('never overwrites typed text when props change while open', async () => {
    const [sheet, setSheet] = createSignal<IdeaSheetData | null>(
      makeSheet({ id: 'is-1', revision: 1, ideas: [makeIdea('idea-a', 'first')] }),
    );
    const [focus, setFocus] = createSignal<string | null>('idea-a');
    const save = (): Promise<IdeaSaveOutcome> =>
      savedPromise(makeSheet({ id: 'is-1', revision: 2, ideas: [] }));
    mount(() => (
      <IdeaSheet
        sheet={sheet()}
        focusIdeaId={focus()}
        save={save}
        reload={reloadNothing}
        onClose={noopClose}
      />
    ));

    typeInto('changed by user');
    setSheet(makeSheet({ id: 'is-1', revision: 9, ideas: [makeIdea('idea-z', 'other')] }));
    setFocus('idea-z');
    await settle();

    expect(textarea().value).toBe('changed by user');
  });

  it('autosaves 500 ms after the last keystroke', () => {
    jest.useFakeTimers();
    const saveCalls: SaveIdeaSheetInput[] = [];
    const sheet = makeSheet({ id: 'is-1', revision: 1, ideas: [makeIdea('idea-a', 'first')] });
    const save = (input: SaveIdeaSheetInput): Promise<IdeaSaveOutcome> => {
      saveCalls.push(input);
      const body = input.paragraphs[0]?.body ?? '';
      return savedPromise(
        makeSheet({ id: 'is-1', revision: 2, ideas: [makeIdea('idea-a', body)] }),
      );
    };
    mount(() => (
      <IdeaSheet
        sheet={sheet}
        focusIdeaId="idea-a"
        save={save}
        reload={reloadNothing}
        onClose={noopClose}
      />
    ));

    typeInto('first edited');
    jest.advanceTimersByTime(499);
    expect(saveCalls).toHaveLength(0);
    jest.advanceTimersByTime(1);
    expect(saveCalls).toHaveLength(1);
    expect(saveCalls[0]).toEqual({
      sheet_id: 'is-1',
      base_revision: 1,
      paragraphs: [{ body: 'first edited', private: false }],
    });
  });
});

describe('IdeaSheet flushing', () => {
  it('flushes on blur and keeps the newer text', async () => {
    const saveCalls: SaveIdeaSheetInput[] = [];
    const { promise, resolve } = Promise.withResolvers<IdeaSaveOutcome>();
    const sheet = makeSheet({ id: 'is-1', revision: 1, ideas: [makeIdea('idea-a', 'first')] });
    const save = (input: SaveIdeaSheetInput): Promise<IdeaSaveOutcome> => {
      saveCalls.push(input);
      return promise;
    };
    mount(() => (
      <IdeaSheet
        sheet={sheet}
        focusIdeaId="idea-a"
        save={save}
        reload={reloadNothing}
        onClose={noopClose}
      />
    ));

    typeInto('first changed');
    textarea().dispatchEvent(new FocusEvent('blur'));
    expect(saveCalls).toHaveLength(1);
    expect(saveCalls[0]?.paragraphs).toEqual([{ body: 'first changed', private: false }]);

    typeInto('first changed more');
    resolve(
      saved(makeSheet({ id: 'is-1', revision: 2, ideas: [makeIdea('idea-a', 'first changed')] })),
    );
    await settle();
    expect(textarea().value).toBe('first changed more');
  });

  it('flushes on pagehide, visibilitychange and unmount', async () => {
    const saveCalls: SaveIdeaSheetInput[] = [];
    const sheet = makeSheet({ id: 'is-1', revision: 1, ideas: [makeIdea('idea-a', 'first')] });
    const save = (input: SaveIdeaSheetInput): Promise<IdeaSaveOutcome> => {
      saveCalls.push(input);
      return savedPromise(makeSheet({ id: 'is-1', revision: input.base_revision + 1, ideas: [] }));
    };
    mount(() => (
      <IdeaSheet
        sheet={sheet}
        focusIdeaId="idea-a"
        save={save}
        reload={reloadNothing}
        onClose={noopClose}
      />
    ));

    typeInto('one');
    window.dispatchEvent(new Event('pagehide'));
    expect(saveCalls).toHaveLength(1);
    await settle();

    typeInto('two');
    const descriptor = Object.getOwnPropertyDescriptor(document, 'visibilityState');
    Object.defineProperty(document, 'visibilityState', { configurable: true, get: () => 'hidden' });
    try {
      document.dispatchEvent(new Event('visibilitychange'));
    } finally {
      if (descriptor !== undefined) {
        Object.defineProperty(document, 'visibilityState', descriptor);
      }
    }
    expect(saveCalls).toHaveLength(2);
    await settle();

    typeInto('three');
    dispose?.();
    dispose = null;
    host?.remove();
    host = null;
    expect(saveCalls).toHaveLength(3);
    expect(saveCalls[2]?.paragraphs).toEqual([{ body: 'three', private: false }]);
  });
});

describe('IdeaSheet Escape', () => {
  it('flushes and closes with the sheet idea ids', async () => {
    const { promise, resolve } = Promise.withResolvers<IdeaSaveOutcome>();
    const closed: (readonly string[])[] = [];
    const sheet = makeSheet({ id: 'is-9', revision: 3, ideas: [makeIdea('idea-a', 'one')] });
    const save = (): Promise<IdeaSaveOutcome> => promise;
    mount(() => (
      <IdeaSheet
        sheet={sheet}
        focusIdeaId="idea-a"
        save={save}
        reload={reloadNothing}
        onClose={(ids) => closed.push(ids)}
      />
    ));

    typeInto('one changed');
    const event = keyEvent({ key: 'Escape' });
    textarea().dispatchEvent(event);
    expect(event.defaultPrevented).toBe(true);
    expect(closed).toHaveLength(0);

    resolve(
      saved(makeSheet({ id: 'is-9', revision: 4, ideas: [makeIdea('idea-a', 'one changed')] })),
    );
    await settle();
    expect(closed).toEqual([['idea-a']]);
  });

  it('keeps the sheet open and shows the save line when the flush fails, then closes after recovery', async () => {
    let attempt = 0;
    const saveCalls: SaveIdeaSheetInput[] = [];
    const closed: (readonly string[])[] = [];
    const sheet = makeSheet({ id: 'is-9', revision: 3, ideas: [makeIdea('idea-a', 'one')] });
    const save = (input: SaveIdeaSheetInput): Promise<IdeaSaveOutcome> => {
      saveCalls.push(input);
      attempt += 1;
      if (attempt === 1) {
        return Promise.resolve({ kind: 'failed' });
      }
      return savedPromise(
        makeSheet({ id: 'is-9', revision: 4, ideas: [makeIdea('idea-a', 'draft')] }),
      );
    };
    mount(() => (
      <IdeaSheet
        sheet={sheet}
        focusIdeaId="idea-a"
        save={save}
        reload={reloadNothing}
        onClose={(ids) => closed.push(ids)}
      />
    ));

    typeInto('draft');
    textarea().dispatchEvent(keyEvent({ key: 'Escape' }));
    await settle();

    expect(closed).toHaveLength(0);
    expect(textarea().value).toBe('draft');
    expect(document.body.textContent).toContain(SAVE_FAILED_TEXT);
    const line = host?.querySelector('[role="status"]');
    expect(line?.closest('footer')).not.toBeNull();

    textarea().dispatchEvent(keyEvent({ key: 'Escape' }));
    await settle();

    expect(saveCalls).toHaveLength(2);
    expect(closed).toEqual([['idea-a']]);
    expect(document.body.textContent).not.toContain(SAVE_FAILED_TEXT);
  });

  it('ignores Escape during IME composition', async () => {
    const saveCalls: SaveIdeaSheetInput[] = [];
    const sheet = makeSheet({ id: 'is-9', revision: 3, ideas: [makeIdea('idea-a', 'one')] });
    const save = (input: SaveIdeaSheetInput): Promise<IdeaSaveOutcome> => {
      saveCalls.push(input);
      return savedPromise(makeSheet({ id: 'is-9', revision: 4, ideas: [] }));
    };
    mount(() => (
      <IdeaSheet
        sheet={sheet}
        focusIdeaId="idea-a"
        save={save}
        reload={reloadNothing}
        onClose={noopClose}
      />
    ));

    typeInto('one two');
    const el = textarea();
    el.dispatchEvent(new Event('compositionstart', { bubbles: true }));
    el.dispatchEvent(keyEvent({ key: 'Escape', isComposing: true }));
    el.dispatchEvent(keyEvent({ key: 'Escape' }));
    await settle();
    expect(saveCalls).toHaveLength(0);

    el.dispatchEvent(new Event('compositionend', { bubbles: true }));
    el.dispatchEvent(keyEvent({ key: 'Escape' }));
    await settle();
    expect(saveCalls).toHaveLength(1);
  });

  it('waits at most one second for a pending flush before closing', async () => {
    jest.useFakeTimers();
    const closed: (readonly string[])[] = [];
    const { promise, resolve } = Promise.withResolvers<IdeaSaveOutcome>();
    const sheet = makeSheet({ id: 'is-9', revision: 3, ideas: [makeIdea('idea-a', 'one')] });
    const save = (): Promise<IdeaSaveOutcome> => promise;
    mount(() => (
      <IdeaSheet
        sheet={sheet}
        focusIdeaId="idea-a"
        save={save}
        reload={reloadNothing}
        onClose={(ids) => closed.push(ids)}
      />
    ));

    typeInto('draft');
    textarea().dispatchEvent(keyEvent({ key: 'Escape' }));
    jest.advanceTimersByTime(CLOSE_FLUSH_TIMEOUT_MS - 1);
    await settle();
    expect(closed).toHaveLength(0);

    jest.advanceTimersByTime(1);
    await settle();
    expect(closed).toEqual([['idea-a']]);

    resolve(saved(sheet));
    await settle();
  });

  it('closes during a pending save only after newer text is stored', async () => {
    const { promise: first, resolve: resolveFirst } = Promise.withResolvers<IdeaSaveOutcome>();
    const { promise: second, resolve: resolveSecond } = Promise.withResolvers<IdeaSaveOutcome>();
    const saveCalls: SaveIdeaSheetInput[] = [];
    const closed: (readonly string[])[] = [];
    const sheet = makeSheet({ id: 'is-9', revision: 1, ideas: [makeIdea('idea-a', 'one')] });
    const save = (input: SaveIdeaSheetInput): Promise<IdeaSaveOutcome> => {
      saveCalls.push(input);
      return saveCalls.length === 1 ? first : second;
    };
    mount(() => (
      <IdeaSheet
        sheet={sheet}
        focusIdeaId="idea-a"
        save={save}
        reload={reloadNothing}
        onClose={(ids) => closed.push(ids)}
      />
    ));

    typeInto('draft');
    textarea().dispatchEvent(new FocusEvent('blur'));
    expect(saveCalls).toHaveLength(1);

    typeInto('draft newer');
    textarea().dispatchEvent(keyEvent({ key: 'Escape' }));
    resolveFirst(
      saved(makeSheet({ id: 'is-9', revision: 2, ideas: [makeIdea('idea-a', 'draft')] })),
    );
    await settle();

    expect(saveCalls).toHaveLength(2);
    expect(saveCalls[1]).toEqual({
      sheet_id: 'is-9',
      base_revision: 2,
      paragraphs: [{ body: 'draft newer', private: false }],
    });
    expect(closed).toHaveLength(0);

    resolveSecond(
      saved(makeSheet({ id: 'is-9', revision: 3, ideas: [makeIdea('idea-a', 'draft newer')] })),
    );
    await settle();
    expect(closed).toEqual([['idea-a']]);
  });
});

describe('IdeaSheet privacy toggle', () => {
  it('toggles the paragraph at the caret with Mod+Shift+L, marks it in the margin and announces it', async () => {
    const saveCalls: SaveIdeaSheetInput[] = [];
    const sheet = makeSheet({
      id: 'is-9',
      revision: 1,
      ideas: [makeIdea('idea-a', 'first'), makeIdea('idea-b', 'second')],
    });
    const save = (input: SaveIdeaSheetInput): Promise<IdeaSaveOutcome> => {
      saveCalls.push(input);
      return savedPromise(
        makeSheet({ id: 'is-9', revision: input.base_revision + 1, ideas: sheet.ideas }),
      );
    };
    mount(() => (
      <IdeaSheet
        sheet={sheet}
        focusIdeaId="idea-b"
        save={save}
        reload={reloadNothing}
        onClose={noopClose}
      />
    ));

    const el = textarea();
    el.setSelectionRange(2, 2);

    el.dispatchEvent(keyEvent({ key: 'l', ctrlKey: true, shiftKey: true }));
    await settle();
    expect(host?.querySelector('[data-lock-index="0"]')).not.toBeNull();
    expect(host?.textContent).toContain('Paragraph 1 marked private.');

    el.dispatchEvent(new FocusEvent('blur'));
    await settle();
    expect(saveCalls).toHaveLength(1);
    expect(saveCalls[0]?.paragraphs).toEqual([
      { body: 'first', private: true },
      { body: 'second', private: false },
    ]);

    el.dispatchEvent(keyEvent({ key: 'L', metaKey: true, shiftKey: true }));
    await settle();
    expect(host?.querySelector('[data-lock-index="0"]')).toBeNull();
    expect(host?.textContent).toContain('Paragraph 1 is no longer private.');

    el.dispatchEvent(new FocusEvent('blur'));
    await settle();
    expect(saveCalls[1]?.paragraphs).toEqual([
      { body: 'first', private: false },
      { body: 'second', private: false },
    ]);
  });

  it('ignores plain L and toggles nothing on an empty sheet', () => {
    mount(() => (
      <IdeaSheet sheet={null} save={failedPromise} reload={reloadNothing} onClose={noopClose} />
    ));

    const el = textarea();
    el.dispatchEvent(keyEvent({ key: 'l', ctrlKey: true, shiftKey: true }));
    el.dispatchEvent(keyEvent({ key: 'l' }));
    expect(host?.querySelector('[data-lock-index="0"]')).toBeNull();
    expect(host?.textContent).not.toContain('private.');
  });
});

describe('IdeaSheet help', () => {
  const answer: IdeaNudges = {
    questions: ['Wo hörst du zu?'],
    directions: ['Nur ein Wort aufnehmen.'],
    provider: 'opencode',
    model: 'vendor/deepseek',
    problem: '',
  };
  const sheet = makeSheet({
    ideas: [
      makeIdea('idea-a', 'first'),
      makeIdea('idea-b', 'secret', { private: true }),
      makeIdea('idea-c', 'last'),
    ],
  });
  let asked: string[] = [];
  let spies: { mockRestore: () => void }[] = [];

  function setup(focusIdeaId: string, continuation: IdeaContinuation | null = null): void {
    asked = [];
    spies = [
      spyOn(api, 'ideasNudges').mockImplementation(() =>
        ResultAsync.fromSafePromise(
          Promise.resolve({ ...answer, questions: [], directions: [], model: '' }),
        ),
      ),
      spyOn(api, 'ideasCreateNudges').mockImplementation((id: string) => {
        asked.push(id);
        return ResultAsync.fromSafePromise(Promise.resolve(answer));
      }),
    ];
    mount(() => (
      <IdeaSheet
        sheet={sheet}
        focusIdeaId={focusIdeaId}
        continuation={continuation}
        aiLabel="OpenCode · deepseek"
        save={() => savedPromise(sheet)}
        reload={reloadNothing}
        onClose={noopClose}
      />
    ));
  }

  afterEach(() => {
    for (const spy of spies) {
      spy.mockRestore();
    }
  });

  it('names the AI in use, asks for the paragraph at the caret and takes a direction over', async () => {
    setup('idea-a');
    expect(document.body.textContent).toContain('OpenCode · deepseek');
    textarea().dispatchEvent(keyEvent({ key: 'i', ctrlKey: true }));
    await settle();
    await settle();
    expect(asked).toEqual(['idea-a']);
    expect(document.body.textContent).toContain('Wo hörst du zu?');

    press('Use: Nur ein Wort aufnehmen.');
    expect(textarea().value).toBe('first\n\nNur ein Wort aufnehmen.\n\nsecret\n\nlast');
    expect(document.body.textContent).not.toContain('Wo hörst du zu?');
  });

  it('keeps the question in view while it is being answered', async () => {
    setup('idea-c');
    textarea().dispatchEvent(keyEvent({ key: 'i', ctrlKey: true }));
    await settle();
    await settle();
    press('Answer: Wo hörst du zu?');
    expect(textarea().value).toBe('first\n\nsecret\n\nlast\n\n');
    expect(document.body.textContent).toContain('Wo hörst du zu?');
    press('Hide question');
    expect(document.body.textContent).not.toContain('Wo hörst du zu?');
  });

  it('never asks for a private paragraph, and Escape closes only the help', async () => {
    setup('idea-b');
    textarea().dispatchEvent(keyEvent({ key: 'i', ctrlKey: true }));
    await settle();
    expect(asked).toEqual([]);
    expect(document.body.textContent).toContain('This paragraph is private');
    textarea().dispatchEvent(keyEvent({ key: 'Escape' }));
    await settle();
    expect(document.body.textContent).not.toContain('This paragraph is private');
    expect(textarea()).toBeDefined();
  });

  it('opens with a new paragraph after the idea that is continued', () => {
    setup('idea-a', { text: '', question: 'Was dann?' });
    expect(textarea().value).toBe('first\n\n\n\nsecret\n\nlast');
    expect(textarea().selectionStart).toBe('first\n\n'.length);
    expect(document.body.textContent).toContain('Was dann?');
  });
});
