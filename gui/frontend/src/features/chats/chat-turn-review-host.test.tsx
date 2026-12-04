import { afterEach, describe, expect, spyOn, test } from 'bun:test';
import { okAsync } from '@ur-wesley/ts-prelude/result';
import { createRoot, createSignal } from 'solid-js';
import { render } from 'solid-js/web';
import { TurnChangesCard } from '../../components/agent-stream/turn-changes-card';
import { invalidateTurnChanges } from '../../components/agent-stream/turn-changes-cache';
import { api } from '../../lib/api';
import type { CanvasChangedFile, CanvasTurnChanges } from '../../lib/api/canvas-chat-turns';
import { createChatTurnReviewHost } from './chat-turn-review-host';

interface RestorableSpy {
  readonly mockRestore: () => void;
}

const spies: RestorableSpy[] = [];
const disposers: Array<() => void> = [];
const REPO = 'c:/work/repo';

const DIFF = [
  'diff --git a/src/app.ts b/src/app.ts',
  '--- a/src/app.ts',
  '+++ b/src/app.ts',
  '@@ -1,2 +1,2 @@',
  '-run();',
  '+setup();',
].join('\n');

afterEach(() => {
  for (const dispose of disposers.splice(0)) {
    dispose();
  }
  for (const spy of spies.splice(0)) {
    spy.mockRestore();
  }
  invalidateTurnChanges('cas-host');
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

function turnChanges(): CanvasTurnChanges {
  return {
    available: true,
    files: [{ path: 'src/app.ts', status: 'M', adds: 1, dels: 1 }],
    diff: DIFF,
    truncated: false,
    repo_root: '',
  };
}

function buttonByText(scope: ParentNode, label: string): HTMLButtonElement | undefined {
  return Array.from(scope.querySelectorAll<HTMLButtonElement>('button')).find(
    (el) => el.textContent?.trim() === label,
  );
}

function mountHost(): {
  readonly host: { readonly openReview: (userMessageId: string) => void };
  readonly setSession: (next: string) => void;
} {
  const root = document.createElement('div');
  document.body.appendChild(root);
  const [sessionId, setSessionId] = createSignal('cas-host');
  const host = createRoot((disposeRoot) => {
    const created = createChatTurnReviewHost({ sessionId, repoPath: () => REPO });
    const Host = created.Host;
    const disposeRender = render(() => <Host />, root);
    disposers.push(() => {
      disposeRender();
      disposeRoot();
    });
    return created;
  });
  return { host, setSession: (next) => setSessionId(next) };
}

describe('ChatTurnReviewHost', () => {
  test('openReview opens the dialog for that turn and repo path', async () => {
    const changes = spyOn(api, 'canvasChatTurnChanges').mockImplementation(() =>
      okAsync<CanvasTurnChanges, Error>(turnChanges()),
    );
    const applyPatch = spyOn(api, 'gitApplyPatch').mockImplementation(() =>
      okAsync<void, Error>(undefined),
    );
    spies.push(changes, applyPatch);
    const { host } = mountHost();

    expect(document.body.querySelector('[data-testid="review-file"]')).toBeNull();

    host.openReview('m1');
    const row = await waitFor(() =>
      document.body.querySelector<HTMLElement>('[data-testid="review-file"]'),
    );
    expect(row.textContent).toContain('src/app.ts');
    expect(changes.mock.calls[0]).toEqual(['cas-host', 'm1']);

    // The repo path reaches the per-hunk reverse apply.
    buttonByText(row, 'Reject hunk')?.click();
    await waitFor(() => (applyPatch.mock.calls.length > 0 ? true : null));
    expect(applyPatch.mock.calls[0]?.[0]).toBe(REPO);
  });

  test('the card Review changes opens the dialog for that turn', async () => {
    const changes = spyOn(api, 'canvasChatTurnChanges').mockImplementation(() =>
      okAsync<CanvasTurnChanges, Error>(turnChanges()),
    );
    spies.push(changes);
    const { host } = mountHost();
    const cardRoot = document.createElement('div');
    document.body.appendChild(cardRoot);
    disposers.push(
      render(
        () => (
          <TurnChangesCard
            sessionId="cas-host"
            userMessageId="m1"
            onReview={(userMessageId) => host.openReview(userMessageId)}
          />
        ),
        cardRoot,
      ),
    );

    const card = await waitFor(() =>
      cardRoot.querySelector<HTMLElement>('[data-testid="turn-changes-card"]'),
    );
    buttonByText(card, 'Review changes')?.click();

    const row = await waitFor(() =>
      document.body.querySelector<HTMLElement>('[data-testid="review-file"]'),
    );
    expect(row.textContent).toContain('src/app.ts');
    // The card read the turn; opening the review forces one fresh read of the same turn.
    expect(new Set(changes.mock.calls.map((call) => call[1]))).toEqual(new Set(['m1']));
    expect(changes.mock.calls.length).toBe(2);
  });

  test('undoing a file in the dialog updates the mounted card', async () => {
    let files: CanvasChangedFile[] = [
      { path: 'src/app.ts', status: 'M', adds: 1, dels: 1 },
      { path: 'src/util.ts', status: 'M', adds: 2, dels: 0 },
    ];
    const changes = spyOn(api, 'canvasChatTurnChanges').mockImplementation(() =>
      okAsync<CanvasTurnChanges, Error>({ ...turnChanges(), files }),
    );
    const undo = spyOn(api, 'canvasChatUndoTurn').mockImplementation(() => {
      files = files.filter((file) => file.path !== 'src/app.ts');
      return okAsync<readonly string[], Error>(['src/app.ts']);
    });
    spies.push(changes, undo);
    const { host } = mountHost();
    const cardRoot = document.createElement('div');
    document.body.appendChild(cardRoot);
    disposers.push(
      render(
        () => (
          <TurnChangesCard
            sessionId="cas-host"
            userMessageId="m1"
            onReview={(userMessageId) => host.openReview(userMessageId)}
          />
        ),
        cardRoot,
      ),
    );

    const card = await waitFor(() =>
      cardRoot.querySelector<HTMLElement>('[data-testid="turn-changes-card"]'),
    );
    expect(card.textContent).toContain('2 files changed');

    buttonByText(card, 'Review changes')?.click();
    const rows = await waitFor(() => {
      const found = Array.from(
        document.body.querySelectorAll<HTMLElement>('[data-testid="review-file"]'),
      );
      return found.length === 2 ? found : null;
    });
    buttonByText(rows[0] ?? document.body, 'Undo file')?.click();

    // No remount: the card the stream rendered re-reads the turn it is showing.
    await waitFor(() =>
      cardRoot
        .querySelector<HTMLElement>('[data-testid="turn-changes-card"]')
        ?.textContent?.includes('1 file changed') === true
        ? true
        : null,
    );
    expect(cardRoot.querySelector('[data-testid="turn-changes-card"]')).toBe(card);
    expect(undo.mock.calls[0]).toEqual(['cas-host', 'm1', ['src/app.ts']]);
  });

  test('opening a second turn swaps the dialog to that turn', async () => {
    const changes = spyOn(api, 'canvasChatTurnChanges').mockImplementation(() =>
      okAsync<CanvasTurnChanges, Error>(turnChanges()),
    );
    spies.push(changes);
    const { host } = mountHost();

    host.openReview('m1');
    await waitFor(() => (changes.mock.calls.length > 0 ? true : null));
    host.openReview('m2');
    await waitFor(() => (changes.mock.calls.length > 1 ? true : null));

    expect(changes.mock.calls.map((call) => call[1])).toEqual(['m1', 'm2']);
  });

  test('switching the focused thread closes the review', async () => {
    const changes = spyOn(api, 'canvasChatTurnChanges').mockImplementation(() =>
      okAsync<CanvasTurnChanges, Error>(turnChanges()),
    );
    spies.push(changes);
    const { host, setSession } = mountHost();

    host.openReview('m1');
    await waitFor(() => document.body.querySelector<HTMLElement>('[data-testid="review-file"]'));
    setSession('cas-other');
    await waitFor(() =>
      document.body.querySelector('[data-testid="review-file"]') === null ? true : null,
    );
  });
});
