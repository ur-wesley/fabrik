import { afterEach, beforeEach, describe, expect, spyOn, test } from 'bun:test';
import { onMount, splitProps } from 'solid-js';
import { render } from 'solid-js/web';
import { fromPromise, type ResultAsync } from '@ur-wesley/ts-prelude/result';
import { api } from '../../lib/api';
import { markIdeasSettingsChanged } from '../../stores/ideas-settings-version';
import { AUTO_NUDGE_DELAY_MS } from './use-idea-nudges';
import { takeHomeChatPrompt } from '../../lib/home-chat-intent';
import type {
  Idea,
  IdeaAIStatusView,
  IdeaPosition,
  IdeaSnapshot,
  IdeaSaveOutcome,
} from '../../types/ideas';
import { useIdeasController, type IdeasController } from './use-ideas-controller';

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
    body: 'Ein Gedanke',
    label: '',
    question: '',
    promoted_kind: '',
    promoted_ref: '',
    ai_status: 'done',
    ai_provider: '',
    ai_model: '',
    visited_at: '2026-01-01T00:00:00.000Z',
    created_at: '2026-01-01T00:00:00.000Z',
    updated_at: '2026-01-01T00:00:00.000Z',
    x: 10,
    y: 20,
    tags: [],
    revision: 1,
    private: false,
    pinned: false,
    ...overrides,
  };
}

function aiStatus(): IdeaAIStatusView {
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

function Probe(props: { readonly onReady: (controller: IdeasController) => void }) {
  const [local] = splitProps(props, ['onReady']);
  const controller = useIdeasController();
  onMount(() => local.onReady(controller));
  return <div />;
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

describe('useIdeasController', () => {
  let host: HTMLDivElement;
  let dispose: (() => void) | undefined;
  let spies: Array<{ mockRestore: () => void }> = [];

  beforeEach(() => {
    host = document.createElement('div');
    document.body.appendChild(host);
  });

  afterEach(() => {
    dispose?.();
    dispose = undefined;
    host.remove();
    for (const spy of spies.toReversed()) {
      spy.mockRestore();
    }
    spies = [];
  });

  function mountController(): { readonly current: () => IdeasController } {
    let captured: IdeasController | undefined;
    dispose = render(
      () => (
        <Probe
          onReady={(controller) => {
            captured = controller;
          }}
        />
      ),
      host,
    );
    return {
      current: () => {
        if (captured === undefined) {
          throw new Error('controller not mounted');
        }
        return captured;
      },
    };
  }

  function stubBase(snapshotRef: { value: IdeaSnapshot }): void {
    spies.push(
      spyOn(api, 'ideasList').mockImplementation(() => okResult(snapshotRef.value)),
      spyOn(api, 'ideasAIStatus').mockImplementation(() => okResult(aiStatus())),
      spyOn(api, 'ideasSetPositions').mockImplementation(() => okResult(undefined)),
      spyOn(api, 'ideasGetSheet').mockImplementation((id: string) =>
        okResult({ id, revision: 1, ideas: [makeIdea({ body: 'Aus dem Sheet' })] }),
      ),
      spyOn(api, 'ideasLink').mockImplementation(() => okResult(undefined)),
      spyOn(api, 'ideasVisit').mockImplementation(() => okResult(undefined)),
      spyOn(api, 'ideasUnlink').mockImplementation(() => okResult(undefined)),
      spyOn(api, 'ideasSaveSheet').mockImplementation(() =>
        okResult<IdeaSaveOutcome>({ kind: 'conflict' }),
      ),
    );
  }

  test('places new ideas once on load and persists positions once', async () => {
    const snapshotRef = {
      value: {
        ideas: [makeIdea({ id: 'a', x: null, y: null }), makeIdea({ id: 'b', x: null, y: null })],
        links: [],
      },
    };
    stubBase(snapshotRef);
    const calls: unknown[] = [];
    spies.push(
      spyOn(api, 'ideasSetPositions').mockImplementation((positions: readonly IdeaPosition[]) => {
        calls.push(positions);
        return okResult(undefined);
      }),
    );

    const mounted = mountController();
    await waitFor(() => calls.length === 1);
    expect(mounted.current().loaded()).toBe(true);
    expect(mounted.current().snapshot().ideas[0]?.x).not.toBeNull();

    await mounted.current().loadSnapshot(true);
    expect(calls.length).toBe(1);
  });

  test('opens a sheet from getSheet and keeps the focus idea', async () => {
    const snapshotRef = { value: { ideas: [makeIdea({ body: 'Aus dem Snapshot' })], links: [] } };
    stubBase(snapshotRef);
    const mounted = mountController();
    await waitFor(() => mounted.current().loaded());

    await mounted.current().openSheetForIdea('a');
    const session = mounted.current().sheet();
    expect(session?.sheet?.ideas[0]?.body).toBe('Aus dem Sheet');
    expect(session?.focusIdeaId).toBe('a');
  });

  test('closing a sheet reloads, places new ideas, persists them and passes focus ids', async () => {
    const snapshotRef: { value: IdeaSnapshot } = {
      value: { ideas: [makeIdea({ id: 'a' })], links: [] },
    };
    stubBase(snapshotRef);
    const calls: IdeaPosition[][] = [];
    spies.push(
      spyOn(api, 'ideasSetPositions').mockImplementation((positions: readonly IdeaPosition[]) => {
        calls.push([...positions]);
        return okResult(undefined);
      }),
    );
    const mounted = mountController();
    await waitFor(() => mounted.current().loaded());
    await mounted.current().openSheetForIdea('a');
    snapshotRef.value = {
      ideas: [
        makeIdea({ id: 'a' }),
        makeIdea({ id: 'new', x: null, y: null, body: 'Neu aus dem Sheet' }),
      ],
      links: [],
    };
    mounted.current().closeSheet(['a', 'new']);
    await waitFor(() => mounted.current().focusIds().length === 2);
    expect(calls.some((call) => call.some((item) => item.id === 'new'))).toBe(true);
    expect(mounted.current().focusIds()).toEqual(['a', 'new']);
  });

  test('continues the sheet just left, otherwise the one written on last', async () => {
    const snapshotRef = {
      value: {
        ideas: [
          makeIdea({ id: 'a', sheet_id: 'is-old', updated_at: '2026-01-01T00:00:00.000Z' }),
          makeIdea({ id: 'b', sheet_id: 'is-new', updated_at: '2026-02-01T00:00:00.000Z' }),
        ],
        links: [],
      },
    };
    stubBase(snapshotRef);
    const opened: string[] = [];
    spies.push(
      spyOn(api, 'ideasGetSheet').mockImplementation((id: string) => {
        opened.push(id);
        return okResult({ id, revision: 1, ideas: [] });
      }),
    );
    const mounted = mountController();
    await waitFor(() => mounted.current().canContinue());
    await mounted.current().continueWriting();
    expect(mounted.current().sheet()?.focusIdeaId).toBeNull();
    mounted.current().closeSheet(['a']);
    await waitFor(() => mounted.current().focusIds().length === 1);
    await mounted.current().continueWriting();
    expect(opened).toEqual(['is-new', 'is-old']);
  });

  test('offers help on its own only when that is switched on', async () => {
    const snapshotRef = { value: { ideas: [makeIdea({ id: 'a' })], links: [] } };
    stubBase(snapshotRef);
    const none = { questions: [], directions: [], provider: '', model: '', problem: '' };
    const asked: string[] = [];
    let auto = false;
    spies.push(
      spyOn(api, 'ideasNudges').mockImplementation(() => okResult(none)),
      spyOn(api, 'ideasCreateNudges').mockImplementation((id: string) => {
        asked.push(id);
        return okResult({ ...none, questions: ['Was dann?'] });
      }),
      spyOn(api, 'ideasAIStatus').mockImplementation(() => {
        const base = aiStatus();
        return okResult({
          ...base,
          settings: { ...base.settings, notice_seen: true, auto_nudges: auto },
        });
      }),
    );
    const mounted = mountController();
    await waitFor(() => mounted.current().loaded() && mounted.current().aiStatus() !== null);
    mounted.current().select('a');
    await new Promise((resolve) => setTimeout(resolve, AUTO_NUDGE_DELAY_MS + 100));
    expect(asked).toEqual([]);

    auto = true;
    markIdeasSettingsChanged();
    await waitFor(() => mounted.current().nudges()?.nudges.questions.length === 1);
    expect(asked).toEqual(['a']);
    mounted.current().select(null);
    expect(mounted.current().nudges()).toBeNull();
  });

  test('a late save after the sheet closed refreshes the snapshot', async () => {
    const snapshotRef = { value: { ideas: [makeIdea()], links: [] } };
    stubBase(snapshotRef);
    let listCalls = 0;
    spies.push(
      spyOn(api, 'ideasList').mockImplementation(() => {
        listCalls += 1;
        return okResult(snapshotRef.value);
      }),
      spyOn(api, 'ideasSaveSheet').mockImplementation(() =>
        okResult<IdeaSaveOutcome>({
          kind: 'saved',
          sheet: { id: 'is-1', revision: 2, ideas: [makeIdea()] },
        }),
      ),
    );
    const mounted = mountController();
    await waitFor(() => mounted.current().loaded());
    await mounted.current().openSheetForIdea('a');
    mounted.current().closeSheet([]);
    await waitFor(() => mounted.current().sheet() === null);
    await new Promise((resolve) => setTimeout(resolve, 30));
    const before = listCalls;
    const outcome = await mounted.current().saveSheet({
      sheet_id: 'is-1',
      base_revision: 1,
      paragraphs: [{ body: 'Spät', private: false }],
    });
    expect(outcome.kind).toBe('saved');
    await waitFor(() => listCalls > before);
  });

  test('maps save errors to failed and conflicts to conflict', async () => {
    const snapshotRef = { value: { ideas: [makeIdea()], links: [] } };
    stubBase(snapshotRef);
    let result: ResultAsync<IdeaSaveOutcome, Error> = okResult<IdeaSaveOutcome>({
      kind: 'saved',
      sheet: { id: 'is-1', revision: 1, ideas: [] },
    });
    spies.push(spyOn(api, 'ideasSaveSheet').mockImplementation(() => result));
    const mounted = mountController();
    await waitFor(() => mounted.current().loaded());
    const input = { sheet_id: 'is-1', base_revision: 1, paragraphs: [] };

    result = fromPromise(Promise.reject(new Error('offline')), (cause) =>
      cause instanceof Error ? cause : new Error(String(cause)),
    );
    expect((await mounted.current().saveSheet(input)).kind).toBe('failed');

    result = okResult<IdeaSaveOutcome>({ kind: 'conflict' });
    expect((await mounted.current().saveSheet(input)).kind).toBe('conflict');
  });

  test('holds refreshes while writing and flushes after close', async () => {
    const snapshotRef = { value: { ideas: [makeIdea()], links: [] } };
    stubBase(snapshotRef);
    let listCalls = 0;
    spies.push(
      spyOn(api, 'ideasList').mockImplementation(() => {
        listCalls += 1;
        return okResult(snapshotRef.value);
      }),
    );
    const mounted = mountController();
    await waitFor(() => mounted.current().loaded());
    await mounted.current().openSheetForIdea('a');
    await new Promise((resolve) => setTimeout(resolve, 20));
    const before = listCalls;
    await mounted.current().loadSnapshot();
    expect(listCalls).toBe(before);
    mounted.current().closeSheet([]);
    await waitFor(() => listCalls > before);
  });

  test('rolls back an optimistic link when the backend fails', async () => {
    const snapshotRef = {
      value: { ideas: [makeIdea({ id: 'a' }), makeIdea({ id: 'b' })], links: [] },
    };
    stubBase(snapshotRef);
    spies.push(
      spyOn(api, 'ideasLink').mockImplementation(() =>
        fromPromise(Promise.reject(new Error('nope')), (cause) =>
          cause instanceof Error ? cause : new Error(String(cause)),
        ),
      ),
    );
    const mounted = mountController();
    await waitFor(() => mounted.current().loaded());
    mounted.current().linkPair('a', 'b');
    expect(mounted.current().snapshot().links.length).toBe(1);
    await waitFor(() => mounted.current().snapshot().links.length === 0);
    expect(mounted.current().snapshot().links.length).toBe(0);
  });

  test('a refresh that started before a change does not undo it', async () => {
    const before = { ideas: [makeIdea({ id: 'a' }), makeIdea({ id: 'b' })], links: [] };
    const snapshotRef: { value: IdeaSnapshot } = { value: before };
    stubBase(snapshotRef);
    const mounted = mountController();
    await waitFor(() => mounted.current().loaded());
    const refresh = mounted.current().loadSnapshot();
    mounted.current().linkPair('a', 'b');
    snapshotRef.value = {
      ...before,
      links: [{ a_id: 'a', b_id: 'b', state: 'own', relation: '', reason: '' }],
    };
    await refresh;
    expect(mounted.current().snapshot().links).toHaveLength(1);
  });

  test('look back keeps its three ideas and does not refill', async () => {
    const ideas = ['a', 'b', 'c', 'd'].map((id) => makeIdea({ id }));
    stubBase({ value: { ideas, links: [] } });
    spies.push(spyOn(api, 'ideasVisit').mockImplementation(() => okResult(undefined)));
    const mounted = mountController();
    await waitFor(() => mounted.current().loaded());
    mounted.current().openReview();
    mounted.current().keepReviewed('a');
    expect(
      mounted
        .current()
        .reviewList()
        .map((idea) => idea.id),
    ).toEqual(['b', 'c']);
  });

  test('think further asks for a Home chat with the prompt', async () => {
    stubBase({ value: { ideas: [makeIdea({ body: 'Ein Gedanke' })], links: [] } });
    const mounted = mountController();
    await waitFor(() => mounted.current().loaded());
    mounted.current().thinkFurther('a');
    expect(takeHomeChatPrompt()).toContain('Ein Gedanke');
  });

  test('empty snapshot opens a new sheet automatically', async () => {
    const snapshotRef = { value: { ideas: [], links: [] } };
    stubBase(snapshotRef);
    const mounted = mountController();
    await waitFor(() => mounted.current().sheet() !== null);
    expect(mounted.current().sheet()?.sheet).toBeNull();
    expect(mounted.current().sheet()?.initialText).toBe('');
  });
});
