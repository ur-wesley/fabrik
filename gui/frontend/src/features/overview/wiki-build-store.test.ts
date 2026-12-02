import { Events } from '@wailsio/runtime';
import { afterEach, beforeEach, describe, expect, it, setSystemTime, spyOn } from 'bun:test';
import { okAsync } from '@ur-wesley/ts-prelude/result';
import { render } from 'solid-js/web';
import type { WikiBuildSnapshot } from '../../../bindings/github.com/ur-wesley/fabrik/cli/canvasapi/models';
import { api } from '../../lib/api';
import {
  WIKI_EVENT_BUILD_PROGRESS,
  type WikiBuildProgressEvent,
  type WikiBuildStage,
} from '../../lib/api/wiki';
import { hydrateWikiBuilds, resetWikiBuildStoreForTest, useWikiBuild } from './wiki-build-store';

const TEST_REPO = 'C:\\Arbeit\\fabrik';
const RUN_ID = 'mock-wiki-run-1';

type ProgressHandler = (payload: { data?: unknown }) => void;

function progress(
  stage: WikiBuildStage,
  extra: Partial<WikiBuildProgressEvent> = {},
): WikiBuildProgressEvent {
  return {
    run_id: RUN_ID,
    repo_path: TEST_REPO,
    stage,
    total_pages: 5,
    completed_pages: 0,
    elapsed_ms: 0,
    ...extra,
  };
}

let progressHandler: ProgressHandler | undefined;
let resyncHandler: (() => void) | undefined;
let onSpy: { mockRestore(): void } | undefined;

function emit(ev: WikiBuildProgressEvent): void {
  if (progressHandler === undefined) {
    throw new Error('progress subscription was not registered');
  }
  progressHandler({ data: ev });
}

// Plain DOM component: the test runner does not transpile JSX in .ts files.
function Probe(props: { readonly repo: string }): HTMLElement {
  const build = useWikiBuild(() => props.repo);
  const span = document.createElement('span');
  const s = build.state();
  span.textContent = s === null ? 'idle' : `${s.completedPages} / ${s.totalPages}`;
  return span;
}

beforeEach(() => {
  // Another test file may have left a live subscription behind; start from a clean store.
  resetWikiBuildStoreForTest();
  progressHandler = undefined;
  resyncHandler = undefined;
  onSpy = spyOn(Events, 'On').mockImplementation((eventName, cb) => {
    if (eventName === WIKI_EVENT_BUILD_PROGRESS) {
      progressHandler = cb as ProgressHandler;
    }
    if (eventName === 'env:resync') {
      resyncHandler = cb as () => void;
    }
    return () => undefined;
  });
});

afterEach(() => {
  resetWikiBuildStoreForTest();
  onSpy?.mockRestore();
  onSpy = undefined;
});

describe('wiki build store', () => {
  it('keeps progress after the consuming component unmounts and remounts', async () => {
    const build = useWikiBuild(() => TEST_REPO);
    await build.startAI({ provider: 'opencode', model: 'mock-default', fresh: false });
    emit(progress('writing', { completed_pages: 2 }));

    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(() => Probe({ repo: TEST_REPO }), host);
    expect(host.textContent).toContain('2 / 5');
    dispose();
    host.remove();

    const host2 = document.createElement('div');
    document.body.appendChild(host2);
    const dispose2 = render(() => Probe({ repo: TEST_REPO }), host2);
    try {
      expect(host2.textContent).toContain('2 / 5');
    } finally {
      dispose2();
      host2.remove();
    }
  });

  it('elapsed ticks without events', async () => {
    try {
      const build = useWikiBuild(() => TEST_REPO);
      await build.startAI({ provider: 'opencode', model: 'mock-default', fresh: false });
      setSystemTime(Date.now() + 3000);
      expect(build.elapsedMs()).toBeGreaterThanOrEqual(3000);
    } finally {
      setSystemTime();
    }
  });

  it('outline event populates page list as queued', async () => {
    const build = useWikiBuild(() => TEST_REPO);
    await build.startAI({ provider: 'opencode', model: 'mock-default', fresh: false });
    emit(
      progress('outline', {
        pages: [
          { slug: 'index', title: 'Overview' },
          { slug: 'architecture', title: 'Architecture', parent_slug: 'index' },
        ],
      }),
    );
    expect(build.state()?.pages).toEqual([
      { slug: 'index', title: 'Overview', status: 'queued' },
      { slug: 'architecture', title: 'Architecture', status: 'queued', parentSlug: 'index' },
    ]);

    emit(
      progress('writing', {
        current_slug: 'index',
        page_status: 'done',
        completed_pages: 1,
      }),
    );
    expect(build.state()?.pages[0]?.status).toBe('done');
    expect(build.state()?.pages[1]?.status).toBe('queued');
  });

  it('collects warnings from progress events', async () => {
    const build = useWikiBuild(() => TEST_REPO);
    await build.startAI({ provider: 'opencode', model: 'mock-default', fresh: false });
    emit(progress('writing', { warning: 'page auth fell back to deterministic: timeout' }));
    emit(progress('writing', { completed_pages: 1 }));
    emit(progress('writing', { warning: 'page billing fell back to deterministic: empty' }));
    expect(build.state()?.warnings).toEqual([
      'page auth fell back to deterministic: timeout',
      'page billing fell back to deterministic: empty',
    ]);
  });

  it('a failed page takes its error text from the warning, falling back to the error', async () => {
    const build = useWikiBuild(() => TEST_REPO);
    await build.startAI({ provider: 'opencode', model: 'mock-default', fresh: false });
    emit(progress('outline', { pages: [{ slug: 'auth', title: 'Auth' }] }));
    emit(
      progress('writing', {
        current_slug: 'auth',
        current_title: 'Auth',
        page_status: 'failed',
        warning: 'page auth fell back to deterministic: timeout',
      }),
    );
    expect(build.state()?.pages[0]).toEqual({
      slug: 'auth',
      title: 'Auth',
      status: 'failed',
      error: 'page auth fell back to deterministic: timeout',
    });

    emit(progress('writing', { current_slug: 'auth', page_status: 'failed', error: 'raw boom' }));
    expect(build.state()?.pages[0]?.error).toBe('raw boom');
  });

  it('records the done event counts for the summary line', async () => {
    const build = useWikiBuild(() => TEST_REPO);
    await build.startAI({ provider: 'opencode', model: 'mock-default', fresh: false });
    expect(build.state()?.counts).toBeNull();
    emit(
      progress('done', { completed_pages: 5, pages_written: 2, pages_cached: 2, pages_failed: 1 }),
    );
    expect(build.state()?.counts).toEqual({
      written: 2,
      cached: 2,
      failed: 1,
      updated: 0,
      reanchored: 0,
      kept: 0,
    });
  });

  it('records updated, re-anchored and kept counts even without pages_written', async () => {
    const build = useWikiBuild(() => TEST_REPO);
    await build.startAI({ provider: 'opencode', model: 'mock-default', fresh: false });
    emit(
      progress('done', {
        completed_pages: 5,
        pages_updated: 3,
        pages_reanchored: 1,
        pages_kept: 1,
        pages_cached: 12,
      }),
    );
    expect(build.state()?.counts).toEqual({
      written: 0,
      cached: 12,
      failed: 0,
      updated: 3,
      reanchored: 1,
      kept: 1,
    });
  });

  it('passes replan through to the start RPC only when set', async () => {
    const spy = spyOn(api, 'wikiStartBuild');
    try {
      const build = useWikiBuild(() => TEST_REPO);
      await build.startAI({ provider: 'p', model: 'm', fresh: false, replan: true });
      expect(spy).toHaveBeenCalledWith(TEST_REPO, {
        provider: 'p',
        model: 'm',
        mode: 'ai',
        fresh: false,
        replan: true,
      });
    } finally {
      spy.mockRestore();
    }
  });

  it('adopts the run id of an event that arrives before startAI resolves', async () => {
    const build = useWikiBuild(() => TEST_REPO);
    const starting = build.startAI({ provider: 'opencode', model: 'mock-default', fresh: false });
    emit(progress('graph', { run_id: 'early-run' }));
    await starting;
    expect(build.state()?.runId).toBe('early-run');
  });

  it('ignores events from another run once the run id is known', async () => {
    const build = useWikiBuild(() => TEST_REPO);
    await build.startAI({ provider: 'opencode', model: 'mock-default', fresh: false });
    emit(progress('writing', { run_id: 'other-run', completed_pages: 4 }));
    expect(build.state()?.stage).toBe('graph');
    expect(build.state()?.completedPages).toBe(0);
  });

  it('fires onFinished once, unsubscribes cleanly, and keeps the finished state for a while', async () => {
    const build = useWikiBuild(() => TEST_REPO);
    const finished: string[] = [];
    const off = build.onFinished((s) => finished.push(s.stage));
    await build.startAI({ provider: 'opencode', model: 'mock-default', fresh: false });
    emit(progress('done', { completed_pages: 5 }));
    expect(finished).toEqual(['done']);
    expect(build.active()).toBe(false);
    expect(build.state()?.stage).toBe('done');

    off();
    await build.startAI({ provider: 'opencode', model: 'mock-default', fresh: false });
    emit(progress('error', { error: 'boom' }));
    expect(finished).toEqual(['done']);
  });

  it('startQuick runs the deterministic build and reports done', async () => {
    const build = useWikiBuild(() => TEST_REPO);
    const finished: string[] = [];
    const off = build.onFinished((s) => finished.push(s.stage));
    try {
      await build.startQuick({ fresh: false });
      expect(finished).toEqual(['done']);
      expect(build.state()?.mode).toBe('deterministic');
      expect(build.state()?.result?.pages_total).toBeGreaterThanOrEqual(0);
    } finally {
      off();
    }
  });

  it('a quick build is not finished by a foreign AI build event for the same repo', async () => {
    const build = useWikiBuild(() => TEST_REPO);
    const finished: string[] = [];
    const off = build.onFinished((s) => finished.push(`${s.mode}:${s.stage}`));
    try {
      // Not awaited: the foreign event lands while the deterministic build is in flight.
      const quick = build.startQuick({ fresh: false });
      emit(progress('done', { run_id: 'foreign-ai-run', completed_pages: 5 }));
      expect(build.active()).toBe(true);
      expect(build.state()?.stage).toBe('writing');
      expect(finished).toEqual([]);

      await quick;
      expect(finished).toEqual(['deterministic:done']);
      expect(build.state()?.runId).toBe('');
    } finally {
      off();
    }
  });

  it('adopts a run started elsewhere', () => {
    const build = useWikiBuild(() => TEST_REPO);
    emit(
      progress('writing', {
        run_id: 'foreign-run',
        completed_pages: 2,
        activity: 'Writing page b',
      }),
    );
    expect(build.active()).toBe(true);
    expect(build.state()?.runId).toBe('foreign-run');
    expect(build.state()?.stage).toBe('writing');
    expect(build.state()?.completedPages).toBe(2);
    expect(build.state()?.activity).toEqual(['Writing page b']);
  });

  it('adopts a foreign run as an AI build when the event names a provider', () => {
    const build = useWikiBuild(() => TEST_REPO);
    emit(progress('graph', { run_id: 'foreign-run', provider: 'opencode', model: 'm' }));
    expect(build.state()?.mode).toBe('ai');
    expect(build.state()?.provider).toBe('opencode');
  });

  it('ignores a terminal event for a run it never saw', () => {
    const build = useWikiBuild(() => TEST_REPO);
    emit(progress('done', { run_id: 'foreign-run', completed_pages: 5 }));
    expect(build.state()).toBeNull();
    expect(build.active()).toBe(false);
  });

  it('does not duplicate its own run when a snapshot for the same run arrives', async () => {
    const build = useWikiBuild(() => TEST_REPO);
    await build.startAI({ provider: 'opencode', model: 'mock-default', fresh: false });
    emit(progress('writing', { completed_pages: 3 }));
    const spy = spyOn(api, 'wikiActiveBuilds').mockReturnValue(
      okAsync([snapshot({ run_id: RUN_ID, completed_pages: 1 })]),
    );
    try {
      await hydrateWikiBuilds();
    } finally {
      spy.mockRestore();
    }
    expect(build.state()?.runId).toBe(RUN_ID);
    expect(build.state()?.completedPages).toBe(3);
    expect(build.state()?.stage).toBe('writing');
  });

  it('hydrate restores mid-run state', async () => {
    const spy = spyOn(api, 'wikiActiveBuilds').mockReturnValue(
      okAsync([
        snapshot({
          run_id: 'snap-run',
          stage: 'writing',
          current_slug: 'b',
          current_title: 'B',
          completed_pages: 2,
          total_pages: 5,
          pages: [
            { slug: 'a', title: 'A', parent_slug: '', status: 'done' },
            { slug: 'b', title: 'B', parent_slug: 'a', status: 'writing' },
          ],
        }),
      ]),
    );
    try {
      const build = useWikiBuild(() => TEST_REPO);
      await hydrateWikiBuilds();
      expect(build.active()).toBe(true);
      expect(build.state()?.runId).toBe('snap-run');
      expect(build.state()?.stage).toBe('writing');
      expect(build.state()?.completedPages).toBe(2);
      expect(build.state()?.totalPages).toBe(5);
      expect(build.state()?.currentSlug).toBe('b');
      expect(build.state()?.pages.map((p) => [p.slug, p.status, p.parentSlug])).toEqual([
        ['a', 'done', undefined],
        ['b', 'writing', 'a'],
      ]);
      emit(progress('done', { run_id: 'snap-run', completed_pages: 5, total_pages: 5 }));
      expect(build.active()).toBe(false);
      expect(build.state()?.stage).toBe('done');
    } finally {
      spy.mockRestore();
    }
  });

  it('resync rehydrates the builds of the engine', async () => {
    const build = useWikiBuild(() => TEST_REPO);
    expect(build.state()).toBeNull();
    const spy = spyOn(api, 'wikiActiveBuilds').mockReturnValue(
      okAsync([snapshot({ run_id: 'resync-run', completed_pages: 4 })]),
    );
    try {
      expect(resyncHandler).toBeDefined();
      resyncHandler?.();
      await new Promise((resolve) => setTimeout(resolve, 0));
      expect(build.state()?.runId).toBe('resync-run');
      expect(build.state()?.completedPages).toBe(4);
    } finally {
      spy.mockRestore();
    }
  });

  it('a run that already finished locally is not restored by a stale snapshot', async () => {
    const build = useWikiBuild(() => TEST_REPO);
    emit(progress('graph', { run_id: 'late-run' }));
    emit(progress('done', { run_id: 'late-run', completed_pages: 5 }));
    const spy = spyOn(api, 'wikiActiveBuilds').mockReturnValue(
      okAsync([snapshot({ run_id: 'late-run' })]),
    );
    try {
      await hydrateWikiBuilds();
    } finally {
      spy.mockRestore();
    }
    expect(build.active()).toBe(false);
    expect(build.state()?.stage).toBe('done');
  });

  it('a quick build started elsewhere is adopted live and finished once', () => {
    const build = useWikiBuild(() => TEST_REPO);
    const finished: string[] = [];
    const off = build.onFinished((s) => finished.push(`${s.mode}:${s.stage}`));
    try {
      emit(progress('graph', { run_id: 'q-elsewhere', mode: 'deterministic' }));
      expect(build.active()).toBe(true);
      expect(build.state()?.mode).toBe('deterministic');
      emit(
        progress('writing', { run_id: 'q-elsewhere', mode: 'deterministic', completed_pages: 1 }),
      );
      expect(build.state()?.completedPages).toBe(1);
      emit(progress('done', { run_id: 'q-elsewhere', mode: 'deterministic', completed_pages: 3 }));
      expect(finished).toEqual(['deterministic:done']);
    } finally {
      off();
    }
  });

  it('an own quick build is not duplicated by its events and keeps the synchronous result', async () => {
    const build = useWikiBuild(() => TEST_REPO);
    const finished: string[] = [];
    const off = build.onFinished((s) => finished.push(`${s.runId}:${s.stage}`));
    const original = api.wikiBuild.bind(api);
    const spy = spyOn(api, 'wikiBuild').mockImplementation((repo, opts) => {
      emit(progress('graph', { run_id: 'q-own', mode: 'deterministic' }));
      emit(progress('writing', { run_id: 'q-own', mode: 'deterministic', completed_pages: 1 }));
      emit(progress('done', { run_id: 'q-own', mode: 'deterministic', completed_pages: 3 }));
      expect(build.active()).toBe(true);
      return original(repo, opts);
    });
    try {
      await build.startQuick({ fresh: false });
      expect(finished).toEqual(['q-own:done']);
      expect(build.state()?.runId).toBe('q-own');
      expect(build.state()?.result?.pages_total).toBeGreaterThanOrEqual(0);
      expect(build.state()?.result).toBeDefined();
    } finally {
      spy.mockRestore();
      off();
    }
  });

  it('clears an active run that the engine no longer lists, without a finish callback', async () => {
    const build = useWikiBuild(() => TEST_REPO);
    const finished: string[] = [];
    const off = build.onFinished((s) => finished.push(s.stage));
    emit(progress('writing', { run_id: 'gone-run', completed_pages: 2 }));
    expect(build.active()).toBe(true);
    const spy = spyOn(api, 'wikiActiveBuilds').mockReturnValue(okAsync([]));
    try {
      await hydrateWikiBuilds();
    } finally {
      spy.mockRestore();
      off();
    }
    expect(build.state()).toBeNull();
    expect(finished).toEqual([]);
  });

  it('replaces an active local run with the run the engine reports for the same repo', async () => {
    const build = useWikiBuild(() => TEST_REPO);
    await build.startAI({ provider: 'opencode', model: 'mock-default', fresh: false });
    expect(build.state()?.runId).toBe(RUN_ID);
    const spy = spyOn(api, 'wikiActiveBuilds').mockReturnValue(
      okAsync([snapshot({ run_id: 'other-run', completed_pages: 1 })]),
    );
    try {
      await hydrateWikiBuilds();
    } finally {
      spy.mockRestore();
    }
    expect(build.active()).toBe(true);
    expect(build.state()?.runId).toBe('other-run');
    expect(build.state()?.completedPages).toBe(1);
  });

  it('leaves a local build that has no run id yet alone', async () => {
    const build = useWikiBuild(() => TEST_REPO);
    const spy = spyOn(api, 'wikiActiveBuilds').mockReturnValue(okAsync([]));
    try {
      const starting = build.startAI({ provider: 'opencode', model: 'mock-default', fresh: false });
      expect(build.state()?.runId).toBe('');
      await hydrateWikiBuilds();
      expect(build.active()).toBe(true);
      await starting;
    } finally {
      spy.mockRestore();
    }
  });

  it('bounds the finished-run memory to the most recent runs', async () => {
    const build = useWikiBuild(() => TEST_REPO);
    for (let i = 0; i < 205; i += 1) {
      emit(progress('graph', { run_id: `r-${i}` }));
      emit(progress('done', { run_id: `r-${i}`, completed_pages: 1 }));
    }
    expect(build.active()).toBe(false);
    const spy = spyOn(api, 'wikiActiveBuilds').mockReturnValue(
      okAsync([snapshot({ run_id: 'r-204' }), snapshot({ run_id: 'r-0' })]),
    );
    try {
      await hydrateWikiBuilds();
    } finally {
      spy.mockRestore();
    }
    // The newest finished run stays remembered and is not restored; a run older than the cap is.
    expect(build.state()?.runId).toBe('r-0');
  });
});

function snapshot(partial: Partial<WikiBuildSnapshot>): WikiBuildSnapshot {
  return {
    repo_path: TEST_REPO,
    run_id: RUN_ID,
    mode: 'ai',
    provider: 'opencode',
    model: 'mock-default',
    stage: 'graph',
    current_slug: '',
    current_title: '',
    total_pages: 5,
    completed_pages: 0,
    started_at: new Date().toISOString(),
    pages: [],
    ...partial,
  };
}
