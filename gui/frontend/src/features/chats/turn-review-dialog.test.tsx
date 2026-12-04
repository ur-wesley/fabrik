import { afterEach, beforeEach, describe, expect, spyOn, test } from 'bun:test';
import { errAsync, okAsync } from '@ur-wesley/ts-prelude/result';
import { toast } from 'solid-sonner';
import { render } from 'solid-js/web';
import { api } from '../../lib/api';
import type { CanvasTurnChanges } from '../../lib/api/canvas-chat-turns';
import { TurnReviewDialog } from './turn-review-dialog';
import {
  invalidateTurnChanges,
  loadTurnChanges,
  subscribeTurnChanges,
} from '../../components/agent-stream/turn-changes-cache';

interface RestorableSpy {
  readonly mockRestore: () => void;
}

const spies: RestorableSpy[] = [];
const REPO = 'c:/repo';

const DIFF = [
  'diff --git a/src/app.ts b/src/app.ts',
  '--- a/src/app.ts',
  '+++ b/src/app.ts',
  '@@ -1,3 +1,4 @@',
  ' export function main(): void {',
  '-  run();',
  '+  setup();',
  '+  run();',
  ' }',
  'diff --git a/src/util.ts b/src/util.ts',
  '--- a/src/util.ts',
  '+++ b/src/util.ts',
  '@@ -1 +1,2 @@',
  ' export const base = 1;',
  '+export const extra = 2;',
].join('\n');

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
      throw new Error('Timed out waiting for the turn review dialog');
    }
    await new Promise((resolve) => setTimeout(resolve, 10));
  }
}

function turnChanges(overrides: Partial<CanvasTurnChanges> = {}): CanvasTurnChanges {
  return {
    available: true,
    files: [
      { path: 'src/app.ts', status: 'M', adds: 2, dels: 1 },
      { path: 'src/util.ts', status: 'M', adds: 1, dels: 0 },
    ],
    diff: DIFF,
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

function mountDialog(): { readonly dispose: () => void } {
  const host = document.createElement('div');
  document.body.appendChild(host);
  const dispose = render(
    () => (
      <TurnReviewDialog
        open={true}
        sessionId="cas-1"
        userMessageId="m-1"
        repoPath={REPO}
        onClose={() => undefined}
      />
    ),
    host,
  );
  return { dispose };
}

function fileRows(): readonly HTMLElement[] {
  return Array.from(document.body.querySelectorAll<HTMLElement>('[data-testid="review-file"]'));
}

describe('TurnReviewDialog', () => {
  test('lists every file and undoes one file', async () => {
    const changes = spyOn(api, 'canvasChatTurnChanges').mockImplementation(() =>
      okAsync<CanvasTurnChanges, Error>(turnChanges()),
    );
    const undo = spyOn(api, 'canvasChatUndoTurn').mockImplementation(() =>
      okAsync<readonly string[], Error>(['src/app.ts']),
    );
    spies.push(changes, undo);
    const { dispose } = mountDialog();

    try {
      const rows = await waitFor(() => {
        const found = fileRows();
        return found.length === 2 ? found : null;
      });
      const app = rows[0];
      expect(app?.textContent).toContain('src/app.ts');
      expect(changes.mock.calls[0]).toEqual(['cas-1', 'm-1']);
      expect(app?.querySelector('[data-testid="review-hunk"]')).not.toBeNull();

      if (app !== undefined) {
        buttonByText(app, 'Undo file')?.click();
      }
      await waitFor(() => (undo.mock.calls.length > 0 ? true : null));
      expect(undo.mock.calls[0]).toEqual(['cas-1', 'm-1', ['src/app.ts']]);
      // The dialog re-reads the turn after an undo.
      await waitFor(() => (changes.mock.calls.length > 1 ? true : null));
    } finally {
      dispose();
    }
  });

  test('Keep collapses a file row without undoing it', async () => {
    const changes = spyOn(api, 'canvasChatTurnChanges').mockImplementation(() =>
      okAsync<CanvasTurnChanges, Error>(turnChanges()),
    );
    const undo = spyOn(api, 'canvasChatUndoTurn').mockImplementation(() =>
      okAsync<readonly string[], Error>([]),
    );
    spies.push(changes, undo);
    const { dispose } = mountDialog();

    try {
      const rows = await waitFor(() => {
        const found = fileRows();
        return found.length === 2 && found[0]?.querySelector('[data-testid="review-hunk"]') !== null
          ? found
          : null;
      });
      const app = rows[0];
      if (app === undefined) {
        throw new Error('first file row missing');
      }
      buttonByText(app, 'Keep')?.click();
      await waitFor(() =>
        app.querySelector('[data-testid="review-hunk"]') === null ? true : null,
      );
      expect(app.textContent).toContain('src/app.ts');
      expect(undo).toHaveBeenCalledTimes(0);
    } finally {
      dispose();
    }
  });

  test('Reject hunk reverse-applies just that hunk and re-reads the turn', async () => {
    const changes = spyOn(api, 'canvasChatTurnChanges').mockImplementation(() =>
      okAsync<CanvasTurnChanges, Error>(turnChanges()),
    );
    const apply = spyOn(api, 'gitApplyPatch').mockImplementation(() =>
      okAsync<void, Error>(undefined),
    );
    spies.push(changes, apply);
    const { dispose } = mountDialog();

    try {
      const rows = await waitFor(() => {
        const found = fileRows();
        return found.length === 2 && found[0]?.querySelector('[data-testid="review-hunk"]') !== null
          ? found
          : null;
      });
      const app = rows[0];
      if (app === undefined) {
        throw new Error('first file row missing');
      }
      buttonByText(app, 'Reject hunk')?.click();

      await waitFor(() => (apply.mock.calls.length > 0 ? true : null));
      const call = apply.mock.calls[0] ?? [];
      expect(call[0]).toBe(REPO);
      expect(call[2]).toBe(false);
      expect(call[3]).toBe(true);
      const patch = String(call[1]);
      expect(patch).toContain('diff --git a/src/app.ts b/src/app.ts');
      expect(patch).toContain('@@ -1,3 +1,4 @@');
      expect(patch).toContain('+  setup();');
      expect(patch).not.toContain('src/util.ts');
      await waitFor(() => (changes.mock.calls.length > 1 ? true : null));
    } finally {
      dispose();
    }
  });

  test('Reject hunk applies inside the turn checkpoint repo when the turn has one', async () => {
    const CHECKPOINT_REPO = 'c:/work/checkpoints/repo';
    const changes = spyOn(api, 'canvasChatTurnChanges').mockImplementation(() =>
      okAsync<CanvasTurnChanges, Error>(turnChanges({ repo_root: CHECKPOINT_REPO })),
    );
    const apply = spyOn(api, 'gitApplyPatch').mockImplementation(() =>
      okAsync<void, Error>(undefined),
    );
    spies.push(changes, apply);
    const { dispose } = mountDialog();

    try {
      const rows = await waitFor(() => {
        const found = fileRows();
        return found.length === 2 && found[0]?.querySelector('[data-testid="review-hunk"]') !== null
          ? found
          : null;
      });
      buttonByText(rows[0] ?? document.body, 'Reject hunk')?.click();
      await waitFor(() => (apply.mock.calls.length > 0 ? true : null));
      // The turn's own repo wins over the pane repo the chat stream runs in.
      expect(apply.mock.calls[0]?.[0]).toBe(CHECKPOINT_REPO);
    } finally {
      dispose();
    }
  });

  test('a hunk that no longer applies asks for a whole-file undo', async () => {
    const changes = spyOn(api, 'canvasChatTurnChanges').mockImplementation(() =>
      okAsync<CanvasTurnChanges, Error>(turnChanges()),
    );
    const apply = spyOn(api, 'gitApplyPatch').mockImplementation(() =>
      errAsync<void, Error>(new Error('patch does not apply')),
    );
    const toastError = spyOn(toast, 'error').mockImplementation(() => '');
    spies.push(changes, apply, toastError);
    const { dispose } = mountDialog();

    try {
      const rows = await waitFor(() => {
        const found = fileRows();
        return found.length === 2 && found[0]?.querySelector('[data-testid="review-hunk"]') !== null
          ? found
          : null;
      });
      const app = rows[0];
      if (app === undefined) {
        throw new Error('first file row missing');
      }
      buttonByText(app, 'Reject hunk')?.click();

      await waitFor(() => (toastError.mock.calls.length > 0 ? true : null));
      expect(toastError.mock.calls[0]?.[0]).toBe(
        'Hunk changed since this turn — undo the file instead',
      );
      expect(changes).toHaveBeenCalledTimes(1);
    } finally {
      dispose();
    }
  });

  test('opening the review re-reads the turn even when the memo is warm', async () => {
    const changes = spyOn(api, 'canvasChatTurnChanges').mockImplementation(() =>
      okAsync<CanvasTurnChanges, Error>(turnChanges()),
    );
    spies.push(changes);
    // The card already loaded this turn: its memo must not hide a newer checkpoint state.
    await loadTurnChanges('cas-1', 'm-1');
    expect(changes.mock.calls.length).toBe(1);

    const { dispose } = mountDialog();
    try {
      await waitFor(() => {
        const found = fileRows();
        return found.length === 2 ? found : null;
      });
      expect(changes.mock.calls.length).toBe(2);
    } finally {
      dispose();
    }
  });

  test('undoing a file drops every turn of the session', async () => {
    const changes = spyOn(api, 'canvasChatTurnChanges').mockImplementation(() =>
      okAsync<CanvasTurnChanges, Error>(turnChanges()),
    );
    const undo = spyOn(api, 'canvasChatUndoTurn').mockImplementation(() =>
      okAsync<readonly string[], Error>(['src/app.ts']),
    );
    spies.push(changes, undo);
    // A sibling turn of the same thread: an undo can move its files too.
    const otherTurnHeard: string[] = [];
    const stopOther = subscribeTurnChanges('cas-1', 'm-other', () =>
      otherTurnHeard.push('m-other'),
    );
    const { dispose } = mountDialog();

    try {
      const rows = await waitFor(() => {
        const found = fileRows();
        return found.length === 2 ? found : null;
      });
      buttonByText(rows[0] ?? document.body, 'Undo file')?.click();
      await waitFor(() => (otherTurnHeard.length > 0 ? true : null));
      expect(otherTurnHeard).toEqual(['m-other']);
    } finally {
      stopOther();
      dispose();
    }
  });

  test('rejecting a hunk drops every turn of the session', async () => {
    const changes = spyOn(api, 'canvasChatTurnChanges').mockImplementation(() =>
      okAsync<CanvasTurnChanges, Error>(turnChanges()),
    );
    const apply = spyOn(api, 'gitApplyPatch').mockImplementation(() =>
      okAsync<void, Error>(undefined),
    );
    spies.push(changes, apply);
    const otherTurnHeard: string[] = [];
    const stopOther = subscribeTurnChanges('cas-1', 'm-other', () =>
      otherTurnHeard.push('m-other'),
    );
    const { dispose } = mountDialog();

    try {
      const rows = await waitFor(() => {
        const found = fileRows();
        return found.length === 2 && found[1]?.querySelector('[data-testid="review-hunk"]') !== null
          ? found
          : null;
      });
      buttonByText(rows[1] ?? document.body, 'Reject hunk')?.click();
      await waitFor(() => (otherTurnHeard.length > 0 ? true : null));
      expect(otherTurnHeard).toEqual(['m-other']);
      expect(apply.mock.calls.length).toBe(1);
    } finally {
      stopOther();
      dispose();
    }
  });
});
