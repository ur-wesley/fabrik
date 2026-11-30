import { afterEach, describe, expect, it } from 'bun:test';
import { render } from 'solid-js/web';
import type { WikiBuildStage } from '../../lib/api/workspace';
import type { WikiPageStatus } from '../../lib/api/wiki';
import { pageStatusSummary, WikiBuildPanel } from './overview-wiki-build-panel';
import type { WikiBuildState } from './wiki-build-store';

const disposers: Array<() => void> = [];

afterEach(() => {
  for (const dispose of disposers.splice(0)) {
    dispose();
  }
  document.body.innerHTML = '';
});

function buildState(overrides: Partial<WikiBuildState> = {}): WikiBuildState {
  return {
    runId: 'run-1',
    mode: 'ai',
    stage: 'writing',
    provider: 'opencode',
    model: 'opencode-go/hy4-flash-free',
    startedAt: 0,
    finishedAt: 0,
    pages: [],
    activity: [],
    currentSlug: '',
    currentTitle: '',
    totalPages: 18,
    completedPages: 3,
    error: '',
    warnings: [],
    counts: null,
    ...overrides,
  };
}

function renderPanel(state: WikiBuildState, elapsedMs = 103_000): HTMLElement {
  const host = document.createElement('div');
  document.body.appendChild(host);
  disposers.push(
    render(
      () => (
        <WikiBuildPanel
          state={state}
          elapsedMs={elapsedMs}
          onCancel={() => {}}
          onRetryFailed={() => {}}
        />
      ),
      host,
    ),
  );
  const panel = host.querySelector<HTMLElement>('[aria-label="Wiki build progress"]');
  if (panel === null) {
    throw new Error('build panel did not render');
  }
  return panel;
}

// The headline is the first text-body-strong element inside the panel header.
function headline(panel: HTMLElement): string {
  return panel.querySelector('.text-body-strong')?.textContent?.trim() ?? '';
}

function stageSegments(panel: HTMLElement): HTMLElement[] {
  const list = panel.querySelector<HTMLElement>('[aria-label="Build stages"]');
  return Array.from(list?.querySelectorAll<HTMLElement>(':scope > li') ?? []);
}

// Each segment's track is the rounded div in its li; the fill, when present, is its child.
function trackOf(segment: HTMLElement | undefined): HTMLElement | null {
  return segment?.querySelector<HTMLElement>('div.rounded-pill') ?? null;
}

describe('WikiBuildPanel headline', () => {
  const cases: ReadonlyArray<readonly [WikiBuildStage, string]> = [
    ['graph', 'Scanning repository'],
    ['planning', 'Planning outline'],
    ['outline', 'Planning outline'],
    ['indexing', 'Building search index'],
    ['site', 'Building search index'],
  ];

  for (const [stage, expected] of cases) {
    it(`shows "${expected}" for the ${stage} stage`, () => {
      const panel = renderPanel(buildState({ stage, totalPages: 0, completedPages: 0 }));
      expect(headline(panel)).toBe(expected);
    });
  }

  it('shows the page counter after the headline while writing', () => {
    const panel = renderPanel(buildState({ stage: 'writing', totalPages: 18, completedPages: 3 }));
    expect(headline(panel)).toBe('Writing pages · 3 of 18');
    expect(panel.textContent).not.toContain('pages · 3 / 18');
    expect(panel.textContent).not.toContain('3 / 18 pages');
  });
});

describe('WikiBuildPanel stage bar', () => {
  it('renders four segments labelled Scan, Plan, Write, Index', () => {
    const panel = renderPanel(buildState({ stage: 'writing' }));
    const segments = stageSegments(panel);
    expect(segments).toHaveLength(4);
    expect(segments.map((segment) => segment.textContent?.trim())).toEqual([
      'Scan',
      'Plan',
      'Write',
      'Index',
    ]);
  });

  it('marks only the current segment with aria-current="step"', () => {
    const panel = renderPanel(buildState({ stage: 'writing' }));
    const current = panel.querySelectorAll('[aria-current="step"]');
    expect(current).toHaveLength(1);
    expect(current[0]?.textContent?.trim()).toBe('Write');
  });

  it('fills completed segments and leaves future segments on the empty track', () => {
    const panel = renderPanel(buildState({ stage: 'writing' }));
    const [scan, plan, write, index] = stageSegments(panel);
    expect(trackOf(scan)?.querySelector('.bg-accent')).not.toBeNull();
    expect(trackOf(plan)?.querySelector('.bg-accent')).not.toBeNull();
    expect(trackOf(write)?.querySelector('.bg-accent')).not.toBeNull();
    expect(trackOf(index)?.querySelector('.bg-accent')).toBeNull();
  });

  it('fills the Write segment to the page percentage', () => {
    const panel = renderPanel(buildState({ stage: 'writing', totalPages: 4, completedPages: 1 }));
    const [, , write] = stageSegments(panel);
    const fill = write?.querySelector<HTMLElement>('div.rounded-pill > div');
    expect(fill?.style.width).toBe('25%');
  });
});

describe('WikiBuildPanel model and clock', () => {
  it('shows the model as plain text, not a badge, before the clock', () => {
    const panel = renderPanel(buildState(), 103_000);
    expect(panel.textContent).toContain('opencode-go/hy4-flash-free · 1:43');
    expect(panel.textContent).not.toContain('opencode / opencode-go');
  });

  it('falls back to the provider when the model is empty', () => {
    const panel = renderPanel(buildState({ model: '' }));
    expect(panel.textContent).toContain('opencode · 1:43');
  });

  it('keeps Cancel in the panel while active', () => {
    const panel = renderPanel(buildState());
    const cancel = Array.from(panel.querySelectorAll('button')).find(
      (b) => b.textContent?.trim() === 'Cancel',
    );
    expect(cancel).toBeDefined();
  });
});

describe('WikiBuildPanel activity line', () => {
  it('shows only the last activity line', () => {
    const panel = renderPanel(
      buildState({ activity: ['Scanning files', 'Reading markdown-pipeline.ts'] }),
    );
    expect(panel.textContent).toContain('Reading markdown-pipeline.ts');
    expect(panel.textContent).not.toContain('Scanning files');
  });

  it('hides the activity line when there is no activity', () => {
    const panel = renderPanel(buildState({ activity: [] }));
    expect(panel.querySelector('.i-mdi-subdirectory-arrow-right')).toBeNull();
  });
});

describe('pageStatusSummary', () => {
  it('counts each non-zero status after the Pages label', () => {
    const pages = [
      ...Array.from({ length: 12 }, (_, i) => ({ slug: `d${i}`, status: 'done' as const })),
      { slug: 'w1', status: 'writing' as const },
      { slug: 'w2', status: 'writing' as const },
      ...Array.from({ length: 30 }, (_, i) => ({ slug: `q${i}`, status: 'queued' as const })),
    ];
    expect(pageStatusSummary(pages)).toBe('Pages · 12 done · 2 writing · 30 queued');
  });

  it('omits statuses with a zero count', () => {
    const failed: { status: WikiPageStatus }[] = [{ status: 'failed' }];
    expect(pageStatusSummary(failed)).toBe('Pages · 1 failed');
  });

  it('includes the incremental statuses', () => {
    const pages: { status: WikiPageStatus }[] = [
      { status: 'updated' },
      { status: 'reanchored' },
      { status: 'kept' },
    ];
    expect(pageStatusSummary(pages)).toBe('Pages · 1 updated · 1 reanchored · 1 kept');
  });
});

describe('WikiBuildPanel page tree', () => {
  it('shows the status summary on the Pages toggle and numbers the list', () => {
    const panel = renderPanel(
      buildState({
        pages: [
          { slug: 'index', title: 'Overview', status: 'done' },
          { slug: 'cli', title: 'CLI', status: 'writing' },
          { slug: 'cli/graph', title: 'Graph', status: 'queued', parentSlug: 'cli' },
        ],
      }),
    );
    const toggle = panel.querySelector<HTMLElement>('[aria-expanded]');
    expect(toggle?.textContent).toContain('Pages · 1 done · 1 writing · 1 queued');

    toggle?.click();
    const items = Array.from(panel.querySelectorAll<HTMLElement>('#wiki-build-pages > li'));
    expect(
      items.map((item) => item.querySelector('[data-page-number]')?.textContent?.trim()),
    ).toEqual(['1', '2', '2.1']);
    expect(items[2]?.className).toContain('pl-4');
    expect(items[0]?.className).not.toContain('pl-4');
  });
});

describe('WikiBuildPanel accessibility', () => {
  it('keeps the live region to the headline and leaves the clock out of it', () => {
    const panel = renderPanel(buildState({ stage: 'writing', completedPages: 3, totalPages: 18 }));
    const live = panel.querySelector<HTMLElement>('[aria-live]');
    expect(live).not.toBeNull();
    expect(live?.textContent).toContain('Writing pages');
    expect(live?.textContent).not.toContain('1:43');
    const clock = Array.from(panel.querySelectorAll<HTMLElement>('span')).find(
      (span) => span.textContent === '1:43',
    );
    expect(clock).toBeDefined();
    expect(clock?.getAttribute('aria-hidden')).toBe('true');
  });

  it('puts the finished summary in the live region', () => {
    const panel = renderPanel(
      buildState({
        stage: 'done',
        startedAt: 0,
        finishedAt: 5_000,
        totalPages: 2,
        completedPages: 2,
      }),
    );
    expect(panel.querySelector('[aria-live]')?.textContent).toContain('Done in 0:05');
  });

  it('names the panel as a region', () => {
    const panel = renderPanel(buildState());
    expect(panel.getAttribute('role')).toBe('region');
    expect(panel.getAttribute('aria-label')).toBe('Wiki build progress');
  });
});

describe('WikiBuildPanel page list controls', () => {
  it('sets aria-controls only while the page list is rendered', () => {
    const panel = renderPanel(
      buildState({ pages: [{ slug: 'index', title: 'Overview', status: 'done' }] }),
    );
    const toggle = panel.querySelector<HTMLElement>('[aria-expanded]');
    expect(toggle).not.toBeNull();
    expect(toggle?.getAttribute('aria-controls')).toBeNull();

    toggle?.click();
    expect(toggle?.getAttribute('aria-controls')).toBe('wiki-build-pages');
    expect(panel.querySelector('#wiki-build-pages')).not.toBeNull();

    toggle?.click();
    expect(toggle?.getAttribute('aria-controls')).toBeNull();
  });
});

describe('WikiBuildPanel failure summary', () => {
  it('shows "Failed" without a trailing colon when there is no error text', () => {
    const panel = renderPanel(
      buildState({ stage: 'error', error: '', startedAt: 0, finishedAt: 5_000 }),
    );
    expect(panel.textContent).toContain('Failed');
    expect(panel.textContent).not.toContain('Failed:');
  });
});

describe('WikiBuildPanel incremental statuses', () => {
  it('shows updated/reanchored/kept glyphs with data-page-status', () => {
    const panel = renderPanel(
      buildState({
        pages: [
          { slug: 'a', title: 'A', status: 'updated' },
          { slug: 'b', title: 'B', status: 'reanchored' },
          { slug: 'c', title: 'C', status: 'kept' },
        ],
      }),
    );
    panel.querySelector<HTMLElement>('[aria-expanded]')?.click();
    const item = (status: string): HTMLElement | null =>
      panel.querySelector<HTMLElement>(`[data-page-status="${status}"]`);
    expect(item('updated')?.textContent).toContain('✎');
    expect(item('reanchored')?.textContent).toContain('⇅');
    expect(item('kept')?.textContent).toContain('⚠');
  });

  it('summary lists only non-zero counts', () => {
    const panel = renderPanel(
      buildState({
        stage: 'done',
        startedAt: 0,
        finishedAt: 42_000,
        counts: { written: 0, cached: 12, failed: 0, updated: 3, reanchored: 1, kept: 0 },
      }),
    );
    expect(panel.textContent).toContain('Done in 0:42 · 3 updated · 1 re-anchored · 12 unchanged');
    expect(panel.textContent).not.toContain('failed');
    expect(panel.textContent).not.toContain('kept');
  });
});
