import { Events } from '@wailsio/runtime';
import { afterEach, beforeEach, describe, expect, it, setSystemTime, spyOn } from 'bun:test';
import { render } from 'solid-js/web';
import { api } from '../../lib/api';
import {
  WIKI_EVENT_BUILD_PROGRESS,
  type WikiBuildProgressEvent,
  type WikiBuildStage,
} from '../../lib/api/wiki';
import { resetWikiBuildStoreForTest, useWikiBuild } from './wiki-build-store';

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
  onSpy = spyOn(Events, 'On').mockImplementation((eventName, cb) => {
    if (eventName === WIKI_EVENT_BUILD_PROGRESS) {
      progressHandler = cb as ProgressHandler;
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
});
