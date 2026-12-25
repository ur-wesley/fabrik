import { afterEach, beforeEach, describe, expect, spyOn, test } from 'bun:test';
import { render } from 'solid-js/web';
import { fromPromise } from '@ur-wesley/ts-prelude/result';
import { api } from '../../lib/api';
import {
  ideasMapActive,
  ideasWriting,
  setIdeasMapActive,
  setIdeasWriting,
} from '../../stores/ideas-focus';
import type { Idea, IdeaAIStatusView, IdeaSnapshot } from '../../types/ideas';
import { IdeasView } from './ideas-view';

function okResult<T>(value: T) {
  return fromPromise(Promise.resolve(value), (cause) =>
    cause instanceof Error ? cause : new Error(String(cause)),
  );
}

function makeIdea(overrides: Partial<Idea> = {}): Idea {
  return {
    id: 'a',
    sheet_id: 'is-1',
    position: 0,
    body: 'Beim Joggen kommen mir die besten Ideen.',
    label: 'Ideen beim Joggen',
    question: '',
    promoted_kind: '',
    promoted_ref: '',
    ai_status: 'done',
    ai_provider: '',
    ai_model: '',
    visited_at: '2026-01-01T00:00:00.000Z',
    created_at: '2026-01-01T00:00:00.000Z',
    updated_at: '2026-01-01T00:00:00.000Z',
    x: 0,
    y: 0,
    tags: [{ name: 'fokus', source: 'user' }],
    revision: 1,
    private: false,
    pinned: false,
    ...overrides,
  };
}

function status(): IdeaAIStatusView {
  return {
    settings: {
      ai_enabled: true,
      notice_seen: true,
      provider: '',
      model: '',
      daily_limit: 100,
      auto_nudges: false,
    },
    resolved_provider: 'opencode',
    resolved_model: 'default',
    unavailable_reason: '',
    runs_today: 0,
    last_error: '',
  };
}

async function waitFor(check: () => boolean, timeoutMs = 3000): Promise<void> {
  const start = Date.now();
  while (Date.now() - start < timeoutMs) {
    if (check()) {
      return;
    }
    await new Promise((resolve) => setTimeout(resolve, 10));
  }
}

describe('IdeasView', () => {
  let host: HTMLDivElement;
  let dispose: (() => void) | undefined;
  let spies: Array<{ mockRestore: () => void }> = [];

  beforeEach(() => {
    setIdeasWriting(false);
    setIdeasMapActive(false);
    host = document.createElement('div');
    document.body.appendChild(host);
    const snapshot: IdeaSnapshot = { ideas: [makeIdea()], links: [] };
    spies.push(
      spyOn(api, 'ideasList').mockImplementation(() => okResult(snapshot)),
      spyOn(api, 'ideasAIStatus').mockImplementation(() => okResult(status())),
      spyOn(api, 'ideasGetSheet').mockImplementation((id: string) =>
        okResult({ id, revision: 1, ideas: [makeIdea()] }),
      ),
      spyOn(api, 'ideasSaveSheet').mockImplementation(() =>
        okResult({
          kind: 'saved' as const,
          sheet: { id: 'is-1', revision: 2, ideas: [makeIdea()] },
        }),
      ),
      spyOn(api, 'ideasSetPositions').mockImplementation(() => okResult(undefined)),
    );
  });

  afterEach(() => {
    dispose?.();
    dispose = undefined;
    host.remove();
    for (const spy of spies.toReversed()) {
      spy.mockRestore();
    }
    spies = [];
    setIdeasWriting(false);
    setIdeasMapActive(false);
  });

  function renderView(): void {
    dispose = render(() => <IdeasView />, host);
  }

  test('shows the map and sets the focus signals, resetting both on unmount', async () => {
    renderView();
    await waitFor(() => host.querySelector('[aria-label="Ideas map"]') !== null);
    expect(ideasWriting()).toBe(false);
    expect(ideasMapActive()).toBe(true);
    const map = host.querySelector('[aria-label="Ideas map"]');
    expect(map).not.toBeNull();

    dispose?.();
    dispose = undefined;
    expect(ideasWriting()).toBe(false);
    expect(ideasMapActive()).toBe(false);
  });

  test('a printable key opens the full-window sheet with that character', async () => {
    renderView();
    await waitFor(() => ideasMapActive());
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'm', bubbles: true }));
    await waitFor(() => host.querySelector('[data-testid="ideas-sheet-overlay"]') !== null);
    const overlay = host.querySelector<HTMLElement>('[data-testid="ideas-sheet-overlay"]');
    expect(overlay?.className).toContain('fixed');
    expect(overlay?.className).toContain('inset-0');
    expect(overlay?.className).toContain('bg-base');
    const textarea = overlay?.querySelector('textarea');
    expect(textarea?.value).toBe('m');
    await waitFor(() => ideasWriting());
    expect(ideasWriting()).toBe(true);
    expect(ideasMapActive()).toBe(false);
  });

  test('keeps keys for an editable field and for Space on a button', async () => {
    renderView();
    await waitFor(() => ideasMapActive());
    const input = document.createElement('input');
    document.body.appendChild(input);
    input.focus();
    input.dispatchEvent(new KeyboardEvent('keydown', { key: 'a', bubbles: true }));
    await new Promise((resolve) => setTimeout(resolve, 30));
    expect(host.querySelector('[data-testid="ideas-sheet-overlay"]')).toBeNull();
    input.remove();

    const button = document.createElement('button');
    document.body.appendChild(button);
    button.focus();
    button.dispatchEvent(new KeyboardEvent('keydown', { key: ' ', bubbles: true }));
    await new Promise((resolve) => setTimeout(resolve, 30));
    expect(host.querySelector('[data-testid="ideas-sheet-overlay"]')).toBeNull();
    button.remove();
  });

  test('a second typed key does not replace the open sheet', async () => {
    renderView();
    await waitFor(() => ideasMapActive());
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'm', bubbles: true }));
    await waitFor(() => host.querySelector('[data-testid="ideas-sheet-overlay"]') !== null);
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'z', bubbles: true }));
    await new Promise((resolve) => setTimeout(resolve, 30));
    expect(
      host.querySelector<HTMLTextAreaElement>('[data-testid="ideas-sheet-overlay"] textarea')
        ?.value,
    ).toBe('m');
  });

  test('the sheet keeps a small bar with the way back, and Mod+Enter returns to it', async () => {
    renderView();
    await waitFor(() => ideasMapActive());
    const key = { key: 'Enter', ctrlKey: true, bubbles: true, cancelable: true };
    window.dispatchEvent(new KeyboardEvent('keydown', key));
    const overlay = (): HTMLElement | null =>
      host.querySelector<HTMLElement>('[data-testid="ideas-sheet-overlay"]');
    await waitFor(() => overlay() !== null);
    expect(overlay()?.querySelector('textarea')?.value).toBe(makeIdea().body);
    expect(overlay()?.textContent).toContain('1 idea on this sheet');
    expect(overlay()?.textContent).toContain('An empty line starts a new idea');
    expect(overlay()?.querySelector('.wails-nc-caption')).not.toBeNull();

    [...(overlay()?.querySelectorAll('button') ?? [])]
      .find((button) => button.textContent?.includes('Back to ideas'))
      ?.click();
    await waitFor(() => overlay() === null);
    expect(overlay()).toBeNull();
    expect(host.textContent).toContain('Continue writing');
  });
});
