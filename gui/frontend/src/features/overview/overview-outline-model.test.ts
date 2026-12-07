import { afterEach, beforeEach, describe, expect, it } from 'bun:test';
import type { ChatOutlineHeading } from '../../components/agent-stream/chat-outline';
import {
  latticeCol,
  latticeFloat,
  latticeLayout,
  latticeRow,
  latticeTabs,
} from '../../components/lattice/lattice-builders';
import type { LatticeWorkspaceState } from '../../components/lattice/lattice-types';
import { findTabsNodeForView, zoomIntoNode } from '../../components/lattice/lattice-tree-ops';
import { STORAGE_OVERVIEW_OUTLINE_OPEN_KEY } from '../../core/constants';
import {
  resetOverviewLayoutStoreForTest,
  useOverviewLayoutStore,
  type OverviewClassicSectionEntry,
  type OverviewSectionId,
} from './overview-layout-store';
import {
  buildClassicOverviewOutline,
  buildLatticeOverviewOutline,
  computeClassicVisibleOutline,
  focusLatticeOverviewSection,
  isOverviewSectionRenderedInClassic,
  overviewDocsOutlineScope,
  type OverviewSectionAvailability,
} from './overview-outline-model';

const ALL_AVAILABLE: OverviewSectionAvailability = {
  hasTasks: true,
  isGit: true,
  hasActivity: true,
};

const NONE_AVAILABLE: OverviewSectionAvailability = {
  hasTasks: false,
  isGit: false,
  hasActivity: false,
};

const UNCONDITIONAL_IDS: readonly OverviewSectionId[] = [
  'files',
  'docs',
  'about',
  'languages',
  'issues',
  'graph',
  'projects',
];

const DOCS_HEADINGS: readonly ChatOutlineHeading[] = [
  { anchorId: 'intro', level: 1, text: 'Intro' },
  { anchorId: 'usage', level: 2, text: 'Usage' },
];

const NO_HEADINGS: readonly ChatOutlineHeading[] = [];

function classicEntries(): readonly OverviewClassicSectionEntry[] {
  return [
    { id: 'docs', column: 'main', visible: true },
    { id: 'files', column: 'main', visible: true },
    { id: 'tasks', column: 'main', visible: true },
    { id: 'about', column: 'side', visible: true },
    { id: 'git', column: 'side', visible: true },
    { id: 'activity', column: 'side', visible: true },
    { id: 'languages', column: 'side', visible: true },
  ];
}

function itemIds(items: readonly { id: string }[]): string[] {
  return items.map((item) => item.id);
}

describe('isOverviewSectionRenderedInClassic', () => {
  it('shows tasks only when tasks exist', () => {
    expect(isOverviewSectionRenderedInClassic('tasks', ALL_AVAILABLE)).toBe(true);
    expect(isOverviewSectionRenderedInClassic('tasks', { ...ALL_AVAILABLE, hasTasks: false })).toBe(
      false,
    );
  });

  it('shows git only inside a git repo', () => {
    expect(isOverviewSectionRenderedInClassic('git', ALL_AVAILABLE)).toBe(true);
    expect(isOverviewSectionRenderedInClassic('git', { ...ALL_AVAILABLE, isGit: false })).toBe(
      false,
    );
  });

  it('shows activity only when activity exists', () => {
    expect(isOverviewSectionRenderedInClassic('activity', ALL_AVAILABLE)).toBe(true);
    expect(
      isOverviewSectionRenderedInClassic('activity', { ...ALL_AVAILABLE, hasActivity: false }),
    ).toBe(false);
  });

  it('always shows files, docs, about, languages, issues, graph, and projects', () => {
    for (const id of UNCONDITIONAL_IDS) {
      expect(isOverviewSectionRenderedInClassic(id, NONE_AVAILABLE)).toBe(true);
      expect(isOverviewSectionRenderedInClassic(id, ALL_AVAILABLE)).toBe(true);
    }
  });
});

describe('overviewDocsOutlineScope', () => {
  it('trims surrounding whitespace before scoping', () => {
    expect(overviewDocsOutlineScope('  docs/guide.md  ')).toBe('overview-doc:docs/guide.md');
  });

  it('returns an empty string for blank input', () => {
    expect(overviewDocsOutlineScope('')).toBe('');
    expect(overviewDocsOutlineScope('   ')).toBe('');
    expect(overviewDocsOutlineScope('\n\t  ')).toBe('');
  });

  it('prefixes a trimmed markdown path otherwise', () => {
    expect(overviewDocsOutlineScope('README.md')).toBe('overview-doc:README.md');
    expect(overviewDocsOutlineScope('docs/guide.md')).toBe('overview-doc:docs/guide.md');
  });
});

describe('buildClassicOverviewOutline', () => {
  it('reports classic mode with Main and Side groups', () => {
    const model = buildClassicOverviewOutline(classicEntries(), ALL_AVAILABLE, NO_HEADINGS);
    expect(model.mode).toBe('classic');
    expect(model.groups.map((group) => group.id)).toEqual(['classic-main', 'classic-side']);
    expect(model.groups.map((group) => group.label)).toEqual(['Main', 'Side']);
    expect(model.groups.every((group) => group.kind === 'classic-column')).toBe(true);
  });

  it('preserves configured section order within Main and Side groups', () => {
    const model = buildClassicOverviewOutline(classicEntries(), ALL_AVAILABLE, NO_HEADINGS);
    expect(itemIds(model.groups[0]?.items ?? [])).toEqual(['docs', 'files', 'tasks']);
    expect(itemIds(model.groups[1]?.items ?? [])).toEqual([
      'about',
      'git',
      'activity',
      'languages',
    ]);
  });

  it('excludes entries with visible: false', () => {
    const entries = classicEntries().map((entry) =>
      entry.id === 'tasks' || entry.id === 'git' ? { ...entry, visible: false } : entry,
    );
    const model = buildClassicOverviewOutline(entries, ALL_AVAILABLE, NO_HEADINGS);
    expect(itemIds(model.groups[0]?.items ?? [])).toEqual(['docs', 'files']);
    expect(itemIds(model.groups[1]?.items ?? [])).toEqual(['about', 'activity', 'languages']);
  });

  it('excludes unrendered tasks, git, and activity sections', () => {
    const model = buildClassicOverviewOutline(classicEntries(), NONE_AVAILABLE, NO_HEADINGS);
    expect(itemIds(model.groups[0]?.items ?? [])).toEqual(['docs', 'files']);
    expect(itemIds(model.groups[1]?.items ?? [])).toEqual(['about', 'languages']);
  });

  it('omits the Side group when every side section is hidden', () => {
    const entries = classicEntries().map((entry) =>
      entry.column === 'side' ? { ...entry, visible: false } : entry,
    );
    const model = buildClassicOverviewOutline(entries, ALL_AVAILABLE, NO_HEADINGS);
    expect(model.groups.map((group) => group.id)).toEqual(['classic-main']);
    expect(itemIds(model.groups[0]?.items ?? [])).toEqual(['docs', 'files', 'tasks']);
  });

  it('returns empty groups when every section is hidden', () => {
    const entries = classicEntries().map((entry) => ({ ...entry, visible: false }));
    const model = buildClassicOverviewOutline(entries, ALL_AVAILABLE, NO_HEADINGS);
    expect(model.groups).toEqual([]);
  });

  it('returns empty groups when availability filters out everything visible', () => {
    const entries: readonly OverviewClassicSectionEntry[] = [
      { id: 'tasks', column: 'main', visible: true },
      { id: 'git', column: 'side', visible: true },
      { id: 'activity', column: 'side', visible: true },
    ];
    const model = buildClassicOverviewOutline(entries, NONE_AVAILABLE, NO_HEADINGS);
    expect(model.groups).toEqual([]);
  });

  it('attaches docsHeadings ONLY to the docs item', () => {
    const model = buildClassicOverviewOutline(classicEntries(), ALL_AVAILABLE, DOCS_HEADINGS);
    for (const group of model.groups) {
      for (const item of group.items) {
        if (item.id === 'docs') {
          expect([...item.headings]).toEqual([...DOCS_HEADINGS]);
        } else {
          expect(item.headings).toEqual([]);
        }
      }
    }
    const docsItem = model.groups
      .flatMap((group) => [...group.items])
      .find((item) => item.id === 'docs');
    expect(docsItem?.title).toBe('Docs');
    expect(docsItem?.column).toBe('main');
  });
});

describe('buildLatticeOverviewOutline', () => {
  it('labels a single root tabs panel as Workspace', () => {
    const state = latticeLayout({
      root: latticeTabs(['files', 'docs'], { id: 'tabs-main' }),
      focusedNodeId: 'tabs-main',
    });
    const model = buildLatticeOverviewOutline(state, DOCS_HEADINGS);
    expect(model.mode).toBe('lattice');
    expect(model.groups.length).toBe(1);
    const group = model.groups[0];
    expect(group?.id).toBe('lattice-panel-tabs-main');
    expect(group?.label).toBe('Workspace');
    expect(group?.kind).toBe('lattice-panel');
    expect(itemIds(group?.items ?? [])).toEqual(['files', 'docs']);
  });

  it('traverses multi-panel splits in visual DFS order with Panel N labels', () => {
    const state = latticeLayout({
      root: latticeRow(
        [
          latticeTabs(['files'], { id: 'tabs-a' }),
          latticeCol(
            [
              latticeTabs(['docs', 'about'], { id: 'tabs-b', activeTab: 'about' }),
              latticeTabs(['issues'], { id: 'tabs-c' }),
            ],
            [50, 50],
            'split-right',
          ),
        ],
        [40, 60],
        'split-root',
      ),
      focusedNodeId: 'tabs-b',
    });
    const model = buildLatticeOverviewOutline(state, DOCS_HEADINGS);
    expect(model.groups.map((group) => group.label)).toEqual(['Panel 1', 'Panel 2', 'Panel 3']);
    expect(model.groups.map((group) => group.id)).toEqual([
      'lattice-panel-tabs-a',
      'lattice-panel-tabs-b',
      'lattice-panel-tabs-c',
    ]);
    // Tab order inside each panel is preserved.
    expect(itemIds(model.groups[1]?.items ?? [])).toEqual(['docs', 'about']);
  });

  it('marks isActiveTab and isFocused accurately across panels', () => {
    const state = latticeLayout({
      root: latticeRow(
        [
          latticeTabs(['files'], { id: 'tabs-a' }),
          latticeTabs(['docs', 'about'], { id: 'tabs-b', activeTab: 'about' }),
        ],
        [50, 50],
        'split-root',
      ),
      focusedNodeId: 'tabs-b',
    });
    const model = buildLatticeOverviewOutline(state, NO_HEADINGS);
    const panelA = model.groups[0];
    const panelB = model.groups[1];
    // Focused panel is tabs-b but files is the only (active) tab in tabs-a.
    expect(panelA?.items[0]).toMatchObject({ id: 'files', isActiveTab: true, isFocused: false });
    // In tabs-b the inactive docs tab is neither active nor focused.
    expect(panelB?.items[0]).toMatchObject({ id: 'docs', isActiveTab: false, isFocused: false });
    // The active tab of the focused panel is both active and focused.
    expect(panelB?.items[1]).toMatchObject({ id: 'about', isActiveTab: true, isFocused: true });
  });

  it('attaches docsHeadings ONLY to the docs item', () => {
    const state = latticeLayout({
      root: latticeTabs(['files', 'docs', 'about'], { id: 'tabs-main' }),
      focusedNodeId: 'tabs-main',
    });
    const model = buildLatticeOverviewOutline(state, DOCS_HEADINGS);
    const byId = new Map((model.groups[0]?.items ?? []).map((item) => [item.id, item]));
    expect([...(byId.get('docs')?.headings ?? [])]).toEqual([...DOCS_HEADINGS]);
    expect(byId.get('files')?.headings).toEqual([]);
    expect(byId.get('about')?.headings).toEqual([]);
  });

  it('labels a single floating window as Floating', () => {
    const state = latticeLayout({
      root: latticeTabs(['files'], { id: 'tabs-a' }),
      focusedNodeId: 'tabs-a',
      floating: [
        latticeFloat(latticeTabs(['issues'], { id: 'tabs-float' }), undefined, { id: 'win-1' }),
      ],
    });
    const model = buildLatticeOverviewOutline(state, NO_HEADINGS);
    expect(model.groups.map((group) => group.label)).toEqual(['Workspace', 'Floating']);
    const floatGroup = model.groups[1];
    expect(floatGroup?.id).toBe('lattice-float-win-1');
    expect(floatGroup?.kind).toBe('lattice-float');
    expect(itemIds(floatGroup?.items ?? [])).toEqual(['issues']);
  });

  it('numbers multiple floating windows Floating 1, Floating 2', () => {
    const state = latticeLayout({
      root: latticeTabs(['files'], { id: 'tabs-a' }),
      focusedNodeId: 'tabs-a',
      floating: [
        latticeFloat(latticeTabs(['issues'], { id: 'tabs-float-1' }), undefined, { id: 'win-1' }),
        latticeFloat(latticeTabs(['docs'], { id: 'tabs-float-2' }), undefined, { id: 'win-2' }),
      ],
    });
    const model = buildLatticeOverviewOutline(state, NO_HEADINGS);
    expect(model.groups.map((group) => group.label)).toEqual([
      'Workspace',
      'Floating 1',
      'Floating 2',
    ]);
  });

  it('prefers a custom floating window title and trims it', () => {
    const state = latticeLayout({
      root: latticeTabs(['files'], { id: 'tabs-a' }),
      focusedNodeId: 'tabs-a',
      floating: [
        latticeFloat(latticeTabs(['issues'], { id: 'tabs-float' }), undefined, {
          id: 'win-1',
          title: '  My notes  ',
        }),
      ],
    });
    const model = buildLatticeOverviewOutline(state, NO_HEADINGS);
    expect(model.groups[1]?.label).toBe('My notes');
  });

  it('falls back to Floating for a blank floating window title', () => {
    const state = latticeLayout({
      root: latticeTabs(['files'], { id: 'tabs-a' }),
      focusedNodeId: 'tabs-a',
      floating: [
        latticeFloat(latticeTabs(['issues'], { id: 'tabs-float' }), undefined, {
          id: 'win-1',
          title: '   ',
        }),
      ],
    });
    const model = buildLatticeOverviewOutline(state, NO_HEADINGS);
    expect(model.groups[1]?.label).toBe('Floating');
  });

  it('skips floating windows without overview views', () => {
    const state = latticeLayout({
      root: latticeTabs(['files'], { id: 'tabs-a' }),
      focusedNodeId: 'tabs-a',
      floating: [
        latticeFloat(latticeTabs(['some-custom-view'], { id: 'tabs-float' }), undefined, {
          id: 'win-1',
        }),
      ],
    });
    const model = buildLatticeOverviewOutline(state, NO_HEADINGS);
    expect(model.groups.map((group) => group.label)).toEqual(['Workspace']);
  });

  it('reports hiddenViewIds as a Hidden group with isHidden items', () => {
    const state = latticeLayout({
      root: latticeTabs(['files'], { id: 'tabs-a' }),
      focusedNodeId: 'tabs-a',
      hiddenViewIds: ['docs', 'issues'],
    });
    const model = buildLatticeOverviewOutline(state, DOCS_HEADINGS);
    const hidden = model.groups.find((group) => group.id === 'lattice-hidden');
    expect(hidden?.label).toBe('Hidden');
    expect(hidden?.kind).toBe('lattice-hidden');
    expect(itemIds(hidden?.items ?? [])).toEqual(['docs', 'issues']);
    expect(hidden?.items.every((item) => item.isHidden === true)).toBe(true);
    expect(hidden?.items.every((item) => item.headings.length === 0)).toBe(true);
  });

  it('ignores unknown view ids in panels, floats, and hidden ids', () => {
    const state = latticeLayout({
      root: latticeRow(
        [
          latticeTabs(['files', 'custom-view', 'docs'], { id: 'tabs-a' }),
          latticeTabs(['another-unknown'], { id: 'tabs-unknown' }),
        ],
        [50, 50],
        'split-root',
      ),
      focusedNodeId: 'tabs-a',
      floating: [
        latticeFloat(latticeTabs(['issues', 'third-party-view'], { id: 'tabs-float' }), undefined, {
          id: 'win-1',
        }),
      ],
      hiddenViewIds: ['about', 'not-an-overview-view'],
    });
    const model = buildLatticeOverviewOutline(state, NO_HEADINGS);
    // The unknown-only panel contributes no group; one overview panel stays Workspace.
    expect(model.groups.map((group) => group.label)).toEqual(['Workspace', 'Floating', 'Hidden']);
    expect(itemIds(model.groups[0]?.items ?? [])).toEqual(['files', 'docs']);
    expect(itemIds(model.groups[1]?.items ?? [])).toEqual(['issues']);
    expect(itemIds(model.groups[2]?.items ?? [])).toEqual(['about']);
  });
});

function twoPanelState(): LatticeWorkspaceState {
  return latticeLayout({
    root: latticeRow(
      [latticeTabs(['files', 'docs'], { id: 'tabs-a' }), latticeTabs(['issues'], { id: 'tabs-b' })],
      [50, 50],
      'split-root',
    ),
    focusedNodeId: 'tabs-b',
  });
}

describe('focusLatticeOverviewSection', () => {
  it('activates an inactive tab in its panel and focuses that panel', () => {
    const next = focusLatticeOverviewSection(twoPanelState(), 'docs');
    const found = findTabsNodeForView(next, 'docs');
    expect(found?.tabs.activeTab).toBe('docs');
    expect(next.focusedNodeId).toBe('tabs-a');
  });

  it('unminimizes a minimized floating window and raises/focuses it', () => {
    const state = latticeLayout({
      root: latticeTabs(['files'], { id: 'tabs-a' }),
      focusedNodeId: 'tabs-a',
      floating: [
        latticeFloat(latticeTabs(['issues'], { id: 'tabs-float' }), undefined, {
          id: 'win-issues',
          minimized: true,
          zIndex: 21,
        }),
        latticeFloat(latticeTabs(['docs'], { id: 'tabs-float-2' }), undefined, {
          id: 'win-docs',
          zIndex: 42,
        }),
      ],
    });
    const next = focusLatticeOverviewSection(state, 'issues');
    const win = next.floating.find((entry) => entry.id === 'win-issues');
    expect(win?.minimized).toBe(false);
    expect(win?.zIndex).toBeGreaterThan(42);
    expect(next.focusedNodeId).toBe('tabs-float');
    expect(findTabsNodeForView(next, 'issues')?.tabs.activeTab).toBe('issues');
  });

  it('preserves zoomStack when jumping to a tab inside the zoomed subtree', () => {
    const zoomed = zoomIntoNode(twoPanelState(), 'tabs-a');
    expect(zoomed.zoomStack).toEqual(['tabs-a']);
    const next = focusLatticeOverviewSection(zoomed, 'docs');
    expect(next.zoomStack).toEqual(['tabs-a']);
    expect(findTabsNodeForView(next, 'docs')?.tabs.activeTab).toBe('docs');
  });

  it('resets zoomStack when jumping to a panel outside the zoomed subtree', () => {
    const zoomed = zoomIntoNode(twoPanelState(), 'tabs-a');
    const next = focusLatticeOverviewSection(zoomed, 'issues');
    expect(next.zoomStack).toEqual([]);
    expect(next.focusedNodeId).toBe('tabs-b');
    expect(findTabsNodeForView(next, 'issues')?.tabs.activeTab).toBe('issues');
  });

  it('resets zoomStack when jumping to a floating window', () => {
    const state = latticeLayout({
      root: latticeTabs(['files'], { id: 'tabs-a' }),
      focusedNodeId: 'tabs-a',
      floating: [
        latticeFloat(latticeTabs(['issues'], { id: 'tabs-float' }), undefined, {
          id: 'win-issues',
        }),
      ],
    });
    const zoomed = zoomIntoNode(state, 'tabs-a');
    expect(zoomed.zoomStack).toEqual(['tabs-a']);
    const next = focusLatticeOverviewSection(zoomed, 'issues');
    expect(next.zoomStack).toEqual([]);
  });

  it('restores a view from hiddenViewIds and clears active zoom', () => {
    const hidden = latticeLayout({
      root: latticeTabs(['files'], { id: 'tabs-a' }),
      focusedNodeId: 'tabs-a',
      hiddenViewIds: ['docs'],
    });
    const zoomed = zoomIntoNode(hidden, 'tabs-a');
    const next = focusLatticeOverviewSection(zoomed, 'docs');
    expect(next.zoomStack).toEqual([]);
    expect(next.hiddenViewIds).not.toContain('docs');
    const found = findTabsNodeForView(next, 'docs');
    expect(found).not.toBeNull();
    expect(found?.tabs.activeTab).toBe('docs');
  });
});

describe('overview layout store outline state', () => {
  beforeEach(() => {
    localStorage.clear();
    resetOverviewLayoutStoreForTest();
  });

  afterEach(() => {
    localStorage.clear();
    resetOverviewLayoutStoreForTest();
  });

  it('defaults outlineOpen to true', () => {
    expect(useOverviewLayoutStore().outlineOpen()).toBe(true);
  });

  it('setOutlineOpen updates the signal and persists the envelope', () => {
    const store = useOverviewLayoutStore();
    store.setOutlineOpen(false);
    expect(store.outlineOpen()).toBe(false);
    const raw = localStorage.getItem(STORAGE_OVERVIEW_OUTLINE_OPEN_KEY);
    expect(raw).not.toBeNull();
    expect((JSON.parse(raw ?? '{}') as { context?: unknown }).context).toBe(false);

    store.setOutlineOpen(true);
    expect(store.outlineOpen()).toBe(true);
    const restored = localStorage.getItem(STORAGE_OVERVIEW_OUTLINE_OPEN_KEY);
    expect((JSON.parse(restored ?? '{}') as { context?: unknown }).context).toBe(true);
  });

  it('toggleOutlineOpen flips the current value', () => {
    const store = useOverviewLayoutStore();
    expect(store.outlineOpen()).toBe(true);
    store.toggleOutlineOpen();
    expect(store.outlineOpen()).toBe(false);
    store.toggleOutlineOpen();
    expect(store.outlineOpen()).toBe(true);
  });

  it('focusLatticeSection activates the tab and focuses its panel', () => {
    const store = useOverviewLayoutStore();
    store.setLatticeState(
      latticeLayout({
        root: latticeRow(
          [
            latticeTabs(['files', 'docs'], { id: 'tabs-a' }),
            latticeTabs(['issues'], { id: 'tabs-b' }),
          ],
          [50, 50],
          'split-root',
        ),
        focusedNodeId: 'tabs-b',
      }),
    );
    store.focusLatticeSection('docs');
    const found = findTabsNodeForView(store.latticeState(), 'docs');
    expect(found?.tabs.activeTab).toBe('docs');
    expect(store.latticeState().focusedNodeId).toBe('tabs-a');
  });
});

describe('computeClassicVisibleOutline', () => {
  it('returns null when the viewport height is collapsed', () => {
    expect(
      computeClassicVisibleOutline({
        viewportTop: 0,
        viewportBottom: 0,
        sections: [],
        headings: [],
      }),
    ).toBeNull();

    expect(
      computeClassicVisibleOutline({
        viewportTop: 0,
        viewportBottom: 8,
        sections: [],
        headings: [],
      }),
    ).toBeNull();
  });

  it('marks both Main and Side sections visible and prefers the shared top edge', () => {
    const state = computeClassicVisibleOutline({
      viewportTop: 0,
      viewportBottom: 700,
      sections: [
        { id: 'files', top: 0, bottom: 360 },
        { id: 'docs', top: 380, bottom: 1200 },
        { id: 'tasks', top: 1240, bottom: 1500 },
        { id: 'about', top: 0, bottom: 220 },
        { id: 'git', top: 230, bottom: 360 },
        { id: 'languages', top: 370, bottom: 560 },
        { id: 'issues', top: 760, bottom: 920 },
      ],
      headings: [],
    });

    expect(state).not.toBeNull();
    expect(state?.visibleSectionIds).toEqual(['files', 'docs', 'about', 'git', 'languages']);
    // Both columns intersect the viewport simultaneously.
    expect(state?.visibleSectionIds).toContain('files');
    expect(state?.visibleSectionIds).toContain('about');
    // files and about share the top edge, so the first Main section wins.
    expect(state?.visibleSectionIds).not.toContain('tasks');
    expect(state?.visibleSectionIds).not.toContain('issues');
    expect(state?.activeSectionId).toBe('files');
  });

  it('tracks visible Docs headings and activates the heading at the reading anchor', () => {
    const state = computeClassicVisibleOutline({
      viewportTop: 100,
      viewportBottom: 700,
      sections: [
        { id: 'files', top: -400, bottom: -140 },
        { id: 'docs', top: -120, bottom: 800 },
        { id: 'tasks', top: 740, bottom: 980 },
        { id: 'about', top: -400, bottom: -280 },
        { id: 'git', top: -270, bottom: -140 },
        { id: 'languages', top: -130, bottom: 160 },
        { id: 'issues', top: 200, bottom: 380 },
      ],
      headings: [
        { anchorId: 'h0', top: 40, bottom: 70 },
        { anchorId: 'h1', top: 120, bottom: 150 },
        { anchorId: 'h2', top: 400, bottom: 430 },
      ],
    });

    expect(state?.activeSectionId).toBe('docs');
    expect(state?.visibleHeadingIds).toEqual(['h1', 'h2']);
    // The reading anchor sits at 100 + 48 = 148, so h1 (120..150) wins.
    expect(state?.activeHeadingId).toBe('h1');
  });

  it('excludes sections outside the viewport, including subpixel edge overhang', () => {
    const state = computeClassicVisibleOutline({
      viewportTop: 100,
      viewportBottom: 700,
      sections: [
        { id: 'files', top: -400, bottom: -100 },
        { id: 'docs', top: 300, bottom: 600 },
        { id: 'tasks', top: 620, bottom: 690 },
        { id: 'about', top: -600, bottom: -300 },
        // Ends 2px past the tolerance edge (innerTop is 104).
        { id: 'git', top: -290, bottom: 102 },
        // Starts 2px short of the tolerance edge (innerBottom is 696).
        { id: 'languages', top: 698, bottom: 900 },
        { id: 'issues', top: -200, bottom: -150 },
        { id: 'activity', top: -140, bottom: -120 },
      ],
      headings: [],
    });

    expect(state?.visibleSectionIds).toEqual(['docs', 'tasks']);
    expect(state?.visibleSectionIds).not.toContain('files');
    expect(state?.visibleSectionIds).not.toContain('git');
    expect(state?.visibleSectionIds).not.toContain('languages');
    expect(state?.activeSectionId).toBe('docs');
  });
});
