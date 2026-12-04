import { afterEach, beforeEach, describe, expect, spyOn, test } from 'bun:test';
import { okAsync } from '@ur-wesley/ts-prelude/result';
import { render } from 'solid-js/web';
import { api } from '../../lib/api';
import type { CanvasTurnChanges } from '../../lib/api/canvas-chat-turns';
import { TurnChangesCard } from './turn-changes-card';
import { invalidateTurnChanges, subscribeTurnChanges } from './turn-changes-cache';

interface RestorableSpy {
  readonly mockRestore: () => void;
}

const spies: RestorableSpy[] = [];

beforeEach(() => {
  invalidateTurnChanges('cas-1');
});

afterEach(() => {
  for (const spy of spies.splice(0)) {
    spy.mockRestore();
  }
  document.body.innerHTML = '';
});

async function waitFor<T>(find: () => T | null, timeoutMs = 3000): Promise<T> {
  const started = Date.now();
  for (;;) {
    const found = find();
    if (found !== null) {
      return found;
    }
    if (Date.now() - started > timeoutMs) {
      throw new Error('Timed out waiting for the turn changes card');
    }
    await new Promise((resolve) => setTimeout(resolve, 10));
  }
}

async function flush(): Promise<void> {
  await new Promise((resolve) => setTimeout(resolve, 0));
  await new Promise((resolve) => setTimeout(resolve, 0));
}

function turnChanges(overrides: Partial<CanvasTurnChanges> = {}): CanvasTurnChanges {
  return {
    available: true,
    files: [
      { path: 'src/app.ts', status: 'M', adds: 2, dels: 1 },
      { path: 'src/util.ts', status: 'M', adds: 1, dels: 0 },
    ],
    diff: '',
    truncated: false,
    repo_root: '',
    ...overrides,
  };
}

function buttonByText(scope: ParentNode, label: string): HTMLButtonElement | undefined {
  return Array.from(scope.querySelectorAll<HTMLButtonElement>('button')).find(
    (el) => el.textContent?.trim() === label,
  );
}

function mountCard(reviewed: string[]): {
  readonly host: HTMLDivElement;
  readonly dispose: () => void;
} {
  const host = document.createElement('div');
  document.body.appendChild(host);
  const dispose = render(
    () => (
      <TurnChangesCard
        sessionId="cas-1"
        userMessageId="m-1"
        onReview={(userMessageId) => reviewed.push(userMessageId)}
      />
    ),
    host,
  );
  return { host, dispose };
}

describe('TurnChangesCard', () => {
  test('summarises the turn and opens the review', async () => {
    const changes = spyOn(api, 'canvasChatTurnChanges').mockImplementation(() =>
      okAsync<CanvasTurnChanges, Error>(turnChanges()),
    );
    spies.push(changes);
    const reviewed: string[] = [];
    const { host, dispose } = mountCard(reviewed);

    try {
      const card = await waitFor(() =>
        host.querySelector<HTMLElement>('[data-testid="turn-changes-card"]'),
      );
      expect(card.textContent).toContain('2 files changed');
      expect(card.textContent).toContain('+3');
      expect(card.textContent).toContain('−1');
      expect(changes.mock.calls[0]).toEqual(['cas-1', 'm-1']);

      buttonByText(card, 'Review changes')?.click();
      expect(reviewed).toEqual(['m-1']);
      expect(buttonByText(card, 'Undo turn')).toBeDefined();
    } finally {
      dispose();
    }
  });

  test('renders nothing when the turn has no checkpoint', async () => {
    const changes = spyOn(api, 'canvasChatTurnChanges').mockImplementation(() =>
      okAsync<CanvasTurnChanges, Error>(turnChanges({ available: false, files: null })),
    );
    spies.push(changes);
    const { host, dispose } = mountCard([]);

    try {
      await flush();
      expect(host.textContent?.trim()).toBe('');
      expect(host.querySelector('[data-testid="turn-changes-card"]')).toBeNull();
    } finally {
      dispose();
    }
  });

  test('renders nothing when every changed file is already back to before', async () => {
    const changes = spyOn(api, 'canvasChatTurnChanges').mockImplementation(() =>
      okAsync<CanvasTurnChanges, Error>(turnChanges({ files: [] })),
    );
    spies.push(changes);
    const { host, dispose } = mountCard([]);

    try {
      await flush();
      expect(host.querySelector('[data-testid="turn-changes-card"]')).toBeNull();
    } finally {
      dispose();
    }
  });

  test('reloads in place when another surface invalidates this turn', async () => {
    let fileCount = 2;
    const changes = spyOn(api, 'canvasChatTurnChanges').mockImplementation(() =>
      okAsync<CanvasTurnChanges, Error>(
        turnChanges({
          files: turnChanges().files?.slice(0, fileCount) ?? null,
        }),
      ),
    );
    spies.push(changes);
    const { host, dispose } = mountCard([]);

    try {
      const card = await waitFor(() =>
        host.querySelector<HTMLElement>('[data-testid="turn-changes-card"]'),
      );
      expect(card.textContent).toContain('2 files changed');

      // The dialog undid one file: the cache drops the turn, and this card re-reads it.
      fileCount = 1;
      invalidateTurnChanges('cas-1', 'm-1');

      await waitFor(() =>
        host
          .querySelector<HTMLElement>('[data-testid="turn-changes-card"]')
          ?.textContent?.includes('1 file changed') === true
          ? true
          : null,
      );
      const reloaded = host.querySelector<HTMLElement>('[data-testid="turn-changes-card"]');
      expect(reloaded?.textContent).toContain('1 file changed');
      // Same DOM node: the card refreshed without remounting.
      expect(reloaded).toBe(card);
      expect(changes.mock.calls.length).toBe(2);
    } finally {
      dispose();
    }
  });

  test('Undo turn confirms with the paths and undoes the whole turn', async () => {
    const changes = spyOn(api, 'canvasChatTurnChanges').mockImplementation(() =>
      okAsync<CanvasTurnChanges, Error>(turnChanges()),
    );
    const undo = spyOn(api, 'canvasChatUndoTurn').mockImplementation(() =>
      okAsync<readonly string[], Error>(['src/app.ts', 'src/util.ts']),
    );
    spies.push(changes, undo);
    const { host, dispose } = mountCard([]);

    try {
      const card = await waitFor(() =>
        host.querySelector<HTMLElement>('[data-testid="turn-changes-card"]'),
      );
      buttonByText(card, 'Undo turn')?.click();

      const confirm = await waitFor(() =>
        document.body.querySelector<HTMLButtonElement>('[data-testid="turn-undo-confirm"]'),
      );
      const text = document.body.textContent ?? '';
      expect(text).toContain('src/app.ts');
      expect(text).toContain('src/util.ts');
      expect(text).toContain('Edits you made during this turn are reverted too.');

      confirm.click();
      await waitFor(() => (undo.mock.calls.length > 0 ? true : null));
      expect(undo.mock.calls[0]).toEqual(['cas-1', 'm-1', []]);
      // The card re-reads the turn after an undo, so it shrinks as files come back.
      await waitFor(() => (changes.mock.calls.length > 1 ? true : null));
    } finally {
      dispose();
    }
  });

  test('Undo turn drops every turn of the session, not just this one', async () => {
    const changes = spyOn(api, 'canvasChatTurnChanges').mockImplementation(() =>
      okAsync<CanvasTurnChanges, Error>(turnChanges()),
    );
    const undo = spyOn(api, 'canvasChatUndoTurn').mockImplementation(() =>
      okAsync<readonly string[], Error>(['src/app.ts']),
    );
    spies.push(changes, undo);
    // A later turn of the same thread: its own files may have been restored by that undo too.
    const otherTurnHeard: string[] = [];
    const stopOther = subscribeTurnChanges('cas-1', 'm-2', () => otherTurnHeard.push('m-2'));
    const { host, dispose } = mountCard([]);

    try {
      const card = await waitFor(() =>
        host.querySelector<HTMLElement>('[data-testid="turn-changes-card"]'),
      );
      buttonByText(card, 'Undo turn')?.click();
      const confirm = await waitFor(() =>
        document.body.querySelector<HTMLButtonElement>('[data-testid="turn-undo-confirm"]'),
      );
      confirm.click();
      await waitFor(() => (undo.mock.calls.length > 0 ? true : null));
      await waitFor(() => (otherTurnHeard.length > 0 ? true : null));
      expect(otherTurnHeard).toEqual(['m-2']);
    } finally {
      stopOther();
      dispose();
    }
  });
});
