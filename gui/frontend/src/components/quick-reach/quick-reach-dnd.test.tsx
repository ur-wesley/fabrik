import { afterAll, beforeAll, beforeEach, describe, expect, test } from 'bun:test';
import { render } from 'solid-js/web';
import {
  getMockCopyCallsForTest,
  resetMockQuickReachDB,
} from '../../lib/api/mock/mock-quick-reach';
import { resetQuickReachStoreForTest, useQuickReachStore } from '../../stores/quick-reach-store';
import type { QuickReachGroup, QuickReachItem } from '../../types/quick-reach';
import {
  moveQuickReachItemToGroup,
  shuffleQuickReachGroups,
  shuffleQuickReachItemOverItem,
} from './quick-reach-dnd';
import { QuickReachPanel } from './quick-reach-panel';

const origDocGetAnimations = Reflect.get(document, 'getAnimations');
const origElGetAnimations = Reflect.get(Element.prototype, 'getAnimations');
const origElAnimate = Reflect.get(Element.prototype, 'animate');
const origKeyframeEffect = Reflect.get(globalThis, 'KeyframeEffect');
const origSetPointerCapture = Reflect.get(Element.prototype, 'setPointerCapture');
const origReleasePointerCapture = Reflect.get(Element.prototype, 'releasePointerCapture');

beforeAll(() => {
  if (typeof Reflect.get(document, 'getAnimations') !== 'function') {
    Reflect.set(document, 'getAnimations', () => []);
  }
  if (typeof Reflect.get(Element.prototype, 'getAnimations') !== 'function') {
    Reflect.set(Element.prototype, 'getAnimations', () => []);
  }
  Reflect.set(Element.prototype, 'animate', () => ({
    finished: Promise.resolve(),
    cancel: () => undefined,
  }));
  if (typeof Reflect.get(globalThis, 'KeyframeEffect') !== 'function') {
    Reflect.set(globalThis, 'KeyframeEffect', function KeyframeEffect() {
      return undefined;
    });
  }
  if (typeof Reflect.get(Element.prototype, 'setPointerCapture') !== 'function') {
    Reflect.set(Element.prototype, 'setPointerCapture', () => undefined);
  }
  if (typeof Reflect.get(Element.prototype, 'releasePointerCapture') !== 'function') {
    Reflect.set(Element.prototype, 'releasePointerCapture', () => undefined);
  }
});

afterAll(() => {
  Reflect.set(document, 'getAnimations', origDocGetAnimations);
  Reflect.set(Element.prototype, 'getAnimations', origElGetAnimations);
  Reflect.set(Element.prototype, 'animate', origElAnimate);
  Reflect.set(globalThis, 'KeyframeEffect', origKeyframeEffect);
  Reflect.set(Element.prototype, 'setPointerCapture', origSetPointerCapture);
  Reflect.set(Element.prototype, 'releasePointerCapture', origReleasePointerCapture);
});

const flush = async (ms = 30): Promise<void> => {
  await new Promise((resolve) => setTimeout(resolve, ms));
};

function makeItem(
  id: string,
  sortOrder: number,
  groupId = 'g1',
  kind: QuickReachItem['kind'] = 'file',
): QuickReachItem {
  return {
    id,
    label: id,
    kind,
    target: `/tmp/${id}`,
    args: '',
    working_dir: '',
    open_with: 'default',
    group_id: groupId,
    stack_id: '',
    project_key: '',
    icon: '',
    color: 'default',
    pinned_to_rail: false,
    sort_order: sortOrder,
    use_count: 0,
    last_used_at: '',
    created_at: '',
    updated_at: '',
  };
}

function makeGroup(id: string, sortOrder: number): QuickReachGroup {
  return {
    id,
    name: id,
    icon: 'i-mdi-folder-outline',
    color: 'default',
    collapsed: false,
    sort_order: sortOrder,
    project_key: '',
    created_at: '',
    updated_at: '',
  };
}

function readTranslateOffset(el: HTMLElement): { readonly x: number; readonly y: number } {
  const raw = el.style.getPropertyValue('--dnd-translate').trim();
  if (raw === '') {
    return { x: 0, y: 0 };
  }
  const parts = raw.split(/\s+/u);
  const x = Number.parseFloat(parts[0] ?? '0');
  const y = Number.parseFloat(parts[1] ?? '0');
  return {
    x: Number.isFinite(x) ? x : 0,
    y: Number.isFinite(y) ? y : 0,
  };
}

function readPxVar(el: HTMLElement, name: string, fallback = 0): number {
  const raw = el.style.getPropertyValue(name).trim();
  if (raw === '') {
    return fallback;
  }
  const parsed = Number.parseFloat(raw);
  return Number.isFinite(parsed) ? parsed : fallback;
}

function makeRect(left: number, top: number, width: number, height: number): DOMRect {
  return {
    left,
    top,
    right: left + width,
    bottom: top + height,
    width,
    height,
    x: left,
    y: top,
    toJSON: () => ({}),
  } as DOMRect;
}

function patchOverlayRect(overlay: HTMLElement): void {
  overlay.getBoundingClientRect = () => {
    const offset = readTranslateOffset(overlay);
    const left = readPxVar(overlay, '--dnd-left', 8) + offset.x;
    const top = readPxVar(overlay, '--dnd-top', 0) + offset.y;
    const width = readPxVar(overlay, '--dnd-width', 240);
    const height = readPxVar(overlay, '--dnd-height', 44);
    return makeRect(left, top, width, height);
  };
}

function mockVerticalQuickReachRects(host: HTMLElement): () => void {
  const panelRect = makeRect(0, 0, 280, 600);
  document.body.getBoundingClientRect = () => panelRect;
  host.getBoundingClientRect = () => panelRect;

  const layoutElements = (): void => {
    for (const el of host.querySelectorAll<HTMLElement>('section, div, ul')) {
      if (
        el.hasAttribute('data-quick-reach-group') ||
        el.hasAttribute('data-quick-reach-row') ||
        el.hasAttribute('data-dnd-overlay')
      ) {
        continue;
      }
      el.getBoundingClientRect = () => panelRect;
    }

    let cursorY = 12;
    const groupEls = [...host.querySelectorAll<HTMLElement>('[data-quick-reach-group]')];
    for (const grp of groupEls) {
      const grpTop = cursorY;
      cursorY += 32; // group header height
      const rows = [...grp.querySelectorAll<HTMLElement>('[data-quick-reach-row]')];
      for (const row of rows) {
        const rowTop = cursorY;
        row.getBoundingClientRect = () => {
          const offset = readTranslateOffset(row);
          return makeRect(12 + offset.x, rowTop + offset.y, 240, 44);
        };
        cursorY += 48;
      }
      if (rows.length === 0) {
        cursorY += 24;
      }
      const grpHeight = cursorY - grpTop;
      grp.getBoundingClientRect = () => {
        const offset = readTranslateOffset(grp);
        return makeRect(8 + offset.x, grpTop + offset.y, 256, grpHeight);
      };
      cursorY += 12;
    }
  };

  layoutElements();

  const existingOverlay = host.querySelector<HTMLElement>('[data-dnd-overlay]');
  if (existingOverlay !== null) {
    patchOverlayRect(existingOverlay);
  }
  const observer = new MutationObserver(() => {
    layoutElements();
    const overlay = host.querySelector<HTMLElement>('[data-dnd-overlay]');
    if (overlay !== null) {
      patchOverlayRect(overlay);
    }
  });
  observer.observe(host, { childList: true, subtree: true });
  return () => observer.disconnect();
}

function rowIds(host: HTMLElement): string[] {
  return [...host.querySelectorAll<HTMLElement>('[data-quick-reach-row]')].map(
    (el) => el.getAttribute('data-quick-reach-row') ?? '',
  );
}

function groupIds(host: HTMLElement): string[] {
  return [...host.querySelectorAll<HTMLElement>('[data-quick-reach-group]')].map(
    (el) => el.getAttribute('data-quick-reach-group') ?? '',
  );
}

describe('quick-reach-dnd helpers', () => {
  test('shuffles items within and across custom groups while respecting kind/flat modes', () => {
    const items = [
      makeItem('a', 0, 'g1', 'file'),
      makeItem('b', 1, 'g1', 'dir'),
      makeItem('c', 2, 'g2', 'file'),
    ];
    const known = new Set(['g1', 'g2']);

    const sameGroup = shuffleQuickReachItemOverItem(items, {
      sourceItemId: 'a',
      targetItemId: 'b',
      groupMode: 'custom',
      knownGroupIds: known,
    });
    expect(sameGroup?.map((it) => `${it.id}:${it.group_id}:${it.sort_order}`)).toEqual([
      'b:g1:0',
      'a:g1:1',
      'c:g2:2',
    ]);

    const crossGroup = shuffleQuickReachItemOverItem(items, {
      sourceItemId: 'a',
      targetItemId: 'c',
      groupMode: 'custom',
      knownGroupIds: known,
    });
    expect(crossGroup?.map((it) => `${it.id}:${it.group_id}:${it.sort_order}`)).toEqual([
      'b:g1:0',
      'c:g2:1',
      'a:g2:2',
    ]);

    const crossKindBlocked = shuffleQuickReachItemOverItem(items, {
      sourceItemId: 'a',
      targetItemId: 'b',
      groupMode: 'kind',
      knownGroupIds: known,
    });
    expect(crossKindBlocked).toBeNull();

    const flatKeepGroup = shuffleQuickReachItemOverItem(items, {
      sourceItemId: 'a',
      targetItemId: 'c',
      groupMode: 'flat',
      knownGroupIds: known,
    });
    expect(flatKeepGroup?.map((it) => `${it.id}:${it.group_id}`)).toEqual(['b:g1', 'c:g2', 'a:g1']);
  });

  test('moves items into empty/ungrouped sections and shuffles groups', () => {
    const items = [makeItem('a', 0, 'g1'), makeItem('b', 1, 'g1')];
    const known = new Set(['g1', 'g2']);
    const moved = moveQuickReachItemToGroup(items, {
      sourceItemId: 'a',
      targetGroupId: 'g2',
      knownGroupIds: known,
    });
    expect(moved?.map((it) => `${it.id}:${it.group_id}:${it.sort_order}`)).toEqual([
      'b:g1:0',
      'a:g2:1',
    ]);

    const groups = [makeGroup('g1', 0), makeGroup('g2', 1), makeGroup('g3', 2)];
    const shuffledGroups = shuffleQuickReachGroups(groups, 'g1', 'g3');
    expect(shuffledGroups?.map((g) => `${g.id}:${g.sort_order}`)).toEqual(['g2:0', 'g3:1', 'g1:2']);
  });
});

describe('QuickReachPanel dnd-kit ordering with ghost preview and preview shuffling', () => {
  beforeEach(() => {
    localStorage.clear();
    resetMockQuickReachDB();
    resetQuickReachStoreForTest();
  });

  test('pointer drags an item with floating overlay, ghost row, live preview shuffle, and click suppression', async () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => <QuickReachPanel repoPath="C:\\Arbeit\\fabrik" activeProjectLabel="fabrik" />,
      host,
    );
    const stopRectMock = mockVerticalQuickReachRects(host);
    try {
      await flush(30);
      expect(rowIds(host)).toEqual(['qri-repo', 'qri-design']);

      const repoRow = host.querySelector<HTMLElement>('[data-quick-reach-row="qri-repo"]');
      const repoLaunchBtn = repoRow?.querySelector<HTMLButtonElement>(
        'button[aria-label="Launch Fabrik Workspace"]',
      );
      expect(repoRow).not.toBeNull();
      expect(repoLaunchBtn).not.toBeNull();

      const store = useQuickReachStore();
      const beforeUseCount = store.state.items().find((it) => it.id === 'qri-repo')?.use_count ?? 0;

      // Start pointer drag from inside RowButton (y=108 is inside first row 100..144)
      const repoRect = repoRow?.getBoundingClientRect();
      const designRow = host.querySelector<HTMLElement>('[data-quick-reach-row="qri-design"]');
      const designRect = designRow?.getBoundingClientRect();
      expect(repoRect).toBeDefined();
      expect(designRect).toBeDefined();

      const startY = (repoRect?.top ?? 100) + 20;
      const targetY = (designRect?.top ?? 150) + 20;

      repoLaunchBtn?.dispatchEvent(
        new PointerEvent('pointerdown', {
          bubbles: true,
          button: 0,
          isPrimary: true,
          pointerId: 1,
          clientX: 80,
          clientY: startY,
        }),
      );
      repoLaunchBtn?.dispatchEvent(
        new PointerEvent('pointermove', {
          bubbles: true,
          isPrimary: true,
          pointerId: 1,
          clientX: 80,
          clientY: startY + 8,
        }),
      );
      await flush(30);

      repoLaunchBtn?.dispatchEvent(
        new PointerEvent('pointermove', {
          bubbles: true,
          isPrimary: true,
          pointerId: 1,
          clientX: 80,
          clientY: targetY,
        }),
      );
      await flush(60);

      // Ghost preview + floating overlay + live preview shuffling BEFORE pointerup
      const overlayEl = host.querySelector<HTMLElement>('[data-dnd-overlay]');
      expect(overlayEl?.getBoundingClientRect().top).toBeGreaterThan(130);
      expect(
        host
          .querySelector('[data-quick-reach-item-overlay]')
          ?.getAttribute('data-quick-reach-item-overlay'),
      ).toBe('qri-repo');
      expect(
        host.querySelector('[data-quick-reach-row="qri-repo"]')?.getAttribute('data-ghost'),
      ).toBe('true');
      expect(rowIds(host)).toEqual(['qri-design', 'qri-repo']);

      repoLaunchBtn?.dispatchEvent(
        new PointerEvent('pointerup', {
          bubbles: true,
          button: 0,
          isPrimary: true,
          pointerId: 1,
          clientX: 80,
          clientY: targetY,
        }),
      );
      repoLaunchBtn?.click();
      await flush(120);

      expect(rowIds(host)).toEqual(['qri-design', 'qri-repo']);
      expect(store.state.items().map((it) => it.id)).toEqual(['qri-design', 'qri-repo']);
      expect(store.state.items().find((it) => it.id === 'qri-repo')?.use_count).toBe(
        beforeUseCount,
      );
      expect(host.querySelector('[data-quick-reach-item-overlay]') === null).toBe(true);
      expect(
        host.querySelector('[data-quick-reach-row="qri-repo"]')?.getAttribute('data-ghost'),
      ).toBeNull();
    } finally {
      stopRectMock();
      dispose();
      host.remove();
    }
  });

  test('supports keyboard sorting with live preview shuffling and restores order on Escape cancel', async () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => <QuickReachPanel repoPath="C:\\Arbeit\\fabrik" activeProjectLabel="fabrik" />,
      host,
    );
    const stopRectMock = mockVerticalQuickReachRects(host);
    try {
      await flush(30);
      expect(rowIds(host)).toEqual(['qri-repo', 'qri-design']);

      const repoRow = host.querySelector<HTMLElement>('[data-quick-reach-row="qri-repo"]');
      expect(repoRow).not.toBeNull();
      repoRow?.focus();
      repoRow?.dispatchEvent(new KeyboardEvent('keydown', { key: ' ', bubbles: true }));
      await flush(30);

      document.dispatchEvent(new KeyboardEvent('keydown', { key: 'ArrowDown', bubbles: true }));
      await flush(50);

      expect(
        host
          .querySelector('[data-quick-reach-item-overlay]')
          ?.getAttribute('data-quick-reach-item-overlay'),
      ).toBe('qri-repo');
      expect(repoRow?.getAttribute('data-ghost')).toBe('true');
      expect(rowIds(host)).toEqual(['qri-design', 'qri-repo']);

      // Cancel with Escape -> reverts preview shuffle
      document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }));
      await flush(120);

      expect(rowIds(host)).toEqual(['qri-repo', 'qri-design']);
      const store = useQuickReachStore();
      expect(store.state.items().map((it) => it.id)).toEqual(['qri-repo', 'qri-design']);

      // Re-run and commit with Space
      repoRow?.focus();
      repoRow?.dispatchEvent(new KeyboardEvent('keydown', { key: ' ', bubbles: true }));
      await flush(30);
      document.dispatchEvent(new KeyboardEvent('keydown', { key: 'ArrowDown', bubbles: true }));
      await flush(50);
      document.dispatchEvent(new KeyboardEvent('keydown', { key: ' ', bubbles: true }));
      await flush(120);

      expect(rowIds(host)).toEqual(['qri-design', 'qri-repo']);
      expect(store.state.items().map((it) => it.id)).toEqual(['qri-design', 'qri-repo']);
    } finally {
      stopRectMock();
      dispose();
      host.remove();
    }
  });

  test('moves item into empty or collapsed group and reorders custom groups with ghost preview', async () => {
    const store = useQuickReachStore();
    await store.actions.ensureLoaded();

    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => <QuickReachPanel repoPath="C:\\Arbeit\\fabrik" activeProjectLabel="fabrik" />,
      host,
    );
    const stopRectMock = mockVerticalQuickReachRects(host);
    try {
      await flush(30);
      expect(groupIds(host)).toEqual(['qrg-tools', 'qrg-folders']);

      // 1. Drag qri-repo up into empty qrg-tools group
      const repoRow = host.querySelector<HTMLElement>('[data-quick-reach-row="qri-repo"]');
      const toolsGroup = host.querySelector<HTMLElement>('[data-quick-reach-group="qrg-tools"]');
      expect(repoRow).not.toBeNull();
      expect(toolsGroup).not.toBeNull();

      const repoRect = repoRow?.getBoundingClientRect();
      const toolsRect = toolsGroup?.getBoundingClientRect();
      const startY = (repoRect?.top ?? 100) + 20;
      const toolsY = (toolsRect?.top ?? 12) + 16;

      repoRow?.dispatchEvent(
        new PointerEvent('pointerdown', {
          bubbles: true,
          button: 0,
          isPrimary: true,
          pointerId: 2,
          clientX: 80,
          clientY: startY,
        }),
      );
      repoRow?.dispatchEvent(
        new PointerEvent('pointermove', {
          bubbles: true,
          isPrimary: true,
          pointerId: 2,
          clientX: 80,
          clientY: startY - 8,
        }),
      );
      await flush(30);
      repoRow?.dispatchEvent(
        new PointerEvent('pointermove', {
          bubbles: true,
          isPrimary: true,
          pointerId: 2,
          clientX: 80,
          clientY: toolsY,
        }),
      );
      await flush(60);

      // Preview moved qri-repo into qrg-tools!
      expect(toolsGroup?.querySelector('[data-quick-reach-row="qri-repo"]') !== null).toBe(true);

      document.dispatchEvent(
        new PointerEvent('pointerup', {
          bubbles: true,
          button: 0,
          isPrimary: true,
          pointerId: 2,
          clientX: 80,
          clientY: toolsY,
        }),
      );
      await flush(120);

      expect(store.state.items().find((it) => it.id === 'qri-repo')?.group_id).toBe('qrg-tools');

      // 2. Collapse qrg-tools, then drag qri-design over collapsed qrg-tools -> highlight & move on drop
      store.actions.toggleGroupCollapsed('qrg-tools');
      await flush(40);

      const designRow = host.querySelector<HTMLElement>('[data-quick-reach-row="qri-design"]');
      const designRect = designRow?.getBoundingClientRect();
      const collapsedToolsRect = toolsGroup?.getBoundingClientRect();
      const dStartY = (designRect?.top ?? 100) + 20;
      const collapsedY = (collapsedToolsRect?.top ?? 12) + 16;

      designRow?.dispatchEvent(
        new PointerEvent('pointerdown', {
          bubbles: true,
          button: 0,
          isPrimary: true,
          pointerId: 3,
          clientX: 80,
          clientY: dStartY,
        }),
      );
      designRow?.dispatchEvent(
        new PointerEvent('pointermove', {
          bubbles: true,
          isPrimary: true,
          pointerId: 3,
          clientX: 80,
          clientY: dStartY - 8,
        }),
      );
      await flush(30);
      designRow?.dispatchEvent(
        new PointerEvent('pointermove', {
          bubbles: true,
          isPrimary: true,
          pointerId: 3,
          clientX: 80,
          clientY: collapsedY,
        }),
      );
      await flush(60);

      expect(toolsGroup?.getAttribute('data-drop-target')).toBe('true');
      expect(host.querySelector('[data-quick-reach-row="qri-design"]')).not.toBeNull();

      designRow?.dispatchEvent(
        new PointerEvent('pointerup', {
          bubbles: true,
          button: 0,
          isPrimary: true,
          pointerId: 3,
          clientX: 80,
          clientY: collapsedY,
        }),
      );
      await flush(120);

      expect(store.state.items().find((it) => it.id === 'qri-design')?.group_id).toBe('qrg-tools');

      // 3. Drag custom group qrg-tools header down over qrg-folders -> ghost + preview shuffle + persist
      const toolsHeader = toolsGroup?.firstElementChild as HTMLElement | null;
      const foldersGroup = host.querySelector<HTMLElement>(
        '[data-quick-reach-group="qrg-folders"]',
      );
      expect(toolsHeader).not.toBeNull();
      expect(foldersGroup).not.toBeNull();

      const gStartY = (toolsGroup?.getBoundingClientRect().top ?? 12) + 12;
      const gTargetY = (foldersGroup?.getBoundingClientRect().top ?? 120) + 12;

      toolsHeader?.dispatchEvent(
        new PointerEvent('pointerdown', {
          bubbles: true,
          button: 0,
          isPrimary: true,
          pointerId: 4,
          clientX: 60,
          clientY: gStartY,
        }),
      );
      toolsHeader?.dispatchEvent(
        new PointerEvent('pointermove', {
          bubbles: true,
          isPrimary: true,
          pointerId: 4,
          clientX: 60,
          clientY: gStartY + 8,
        }),
      );
      await flush(30);
      toolsHeader?.dispatchEvent(
        new PointerEvent('pointermove', {
          bubbles: true,
          isPrimary: true,
          pointerId: 4,
          clientX: 60,
          clientY: gTargetY,
        }),
      );
      await flush(60);

      expect(groupIds(host)).toEqual(['qrg-folders', 'qrg-tools']);
      expect(
        host
          .querySelector('[data-quick-reach-group-overlay]')
          ?.getAttribute('data-quick-reach-group-overlay'),
      ).toBe('qrg-tools');
      expect(toolsGroup?.getAttribute('data-ghost')).toBe('true');

      toolsHeader?.dispatchEvent(
        new PointerEvent('pointerup', {
          bubbles: true,
          button: 0,
          isPrimary: true,
          pointerId: 4,
          clientX: 60,
          clientY: gTargetY,
        }),
      );
      await flush(120);

      expect(groupIds(host)).toEqual(['qrg-folders', 'qrg-tools']);
      expect(store.state.groups().map((g) => g.id)).toEqual(['qrg-folders', 'qrg-tools']);
    } finally {
      stopRectMock();
      dispose();
      host.remove();
    }
  });

  test('disables dnd-kit sorting when sort mode is not manual', async () => {
    const store = useQuickReachStore();
    store.actions.setSortMode('name');

    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => <QuickReachPanel repoPath="C:\\Arbeit\\fabrik" activeProjectLabel="fabrik" />,
      host,
    );
    const stopRectMock = mockVerticalQuickReachRects(host);
    try {
      await flush(30);
      const designRow = host.querySelector<HTMLElement>('[data-quick-reach-row="qri-design"]');
      const repoRow = host.querySelector<HTMLElement>('[data-quick-reach-row="qri-repo"]');
      const startY = (designRow?.getBoundingClientRect().top ?? 80) + 20;
      const targetY = (repoRow?.getBoundingClientRect().top ?? 140) + 20;

      designRow?.dispatchEvent(
        new PointerEvent('pointerdown', {
          bubbles: true,
          button: 0,
          isPrimary: true,
          pointerId: 5,
          clientX: 80,
          clientY: startY,
        }),
      );
      designRow?.dispatchEvent(
        new PointerEvent('pointermove', {
          bubbles: true,
          isPrimary: true,
          pointerId: 5,
          clientX: 80,
          clientY: targetY,
        }),
      );
      await flush(60);

      expect(host.querySelector('[data-quick-reach-item-overlay]') === null).toBe(true);
      expect(rowIds(host)).toEqual(['qri-design', 'qri-repo']);
    } finally {
      stopRectMock();
      dispose();
      host.remove();
    }
  });

  test('sorts a file up to the first place over a dir item without copying, and copies only when Ctrl/Alt is held', async () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => <QuickReachPanel repoPath="C:\\Arbeit\\fabrik" activeProjectLabel="fabrik" />,
      host,
    );
    const stopRectMock = mockVerticalQuickReachRects(host);
    try {
      await flush(30);
      expect(rowIds(host)).toEqual(['qri-repo', 'qri-design']);

      const store = useQuickReachStore();
      const repoRow = host.querySelector<HTMLElement>('[data-quick-reach-row="qri-repo"]');
      const designRow = host.querySelector<HTMLElement>('[data-quick-reach-row="qri-design"]');
      const repoY = (repoRow?.getBoundingClientRect().top ?? 112) + 20;
      const designY = (designRow?.getBoundingClientRect().top ?? 160) + 20;

      // 1. Default drag of qri-design (file) up onto qri-repo (dir at index 0) -> reorders to first place
      designRow?.dispatchEvent(
        new PointerEvent('pointerdown', {
          bubbles: true,
          button: 0,
          isPrimary: true,
          pointerId: 6,
          clientX: 80,
          clientY: designY,
        }),
      );
      designRow?.dispatchEvent(
        new PointerEvent('pointermove', {
          bubbles: true,
          isPrimary: true,
          pointerId: 6,
          clientX: 80,
          clientY: designY - 8,
        }),
      );
      await flush(30);
      designRow?.dispatchEvent(
        new PointerEvent('pointermove', {
          bubbles: true,
          isPrimary: true,
          pointerId: 6,
          clientX: 80,
          clientY: repoY,
        }),
      );
      await flush(60);

      expect(rowIds(host)).toEqual(['qri-design', 'qri-repo']);

      document.dispatchEvent(
        new PointerEvent('pointerup', {
          bubbles: true,
          button: 0,
          isPrimary: true,
          pointerId: 6,
          clientX: 80,
          clientY: repoY,
        }),
      );
      await flush(120);

      expect(store.state.items().map((it) => it.id)).toEqual(['qri-design', 'qri-repo']);
      expect(getMockCopyCallsForTest()).toEqual([]);

      // 2. Ctrl+drag qri-design onto qri-repo (dir) -> copies instead of reordering
      const updatedDesign = host.querySelector<HTMLElement>('[data-quick-reach-row="qri-design"]');
      const updatedRepo = host.querySelector<HTMLElement>('[data-quick-reach-row="qri-repo"]');
      const d2StartY = (updatedDesign?.getBoundingClientRect().top ?? 112) + 20;
      const r2TargetY = (updatedRepo?.getBoundingClientRect().top ?? 160) + 20;

      updatedDesign?.dispatchEvent(
        new PointerEvent('pointerdown', {
          bubbles: true,
          button: 0,
          isPrimary: true,
          pointerId: 7,
          ctrlKey: true,
          clientX: 80,
          clientY: d2StartY,
        }),
      );
      updatedDesign?.dispatchEvent(
        new PointerEvent('pointermove', {
          bubbles: true,
          isPrimary: true,
          pointerId: 7,
          ctrlKey: true,
          clientX: 80,
          clientY: d2StartY + 8,
        }),
      );
      await flush(30);
      updatedDesign?.dispatchEvent(
        new PointerEvent('pointermove', {
          bubbles: true,
          isPrimary: true,
          pointerId: 7,
          ctrlKey: true,
          clientX: 80,
          clientY: r2TargetY,
        }),
      );
      await flush(60);

      expect(rowIds(host)).toEqual(['qri-design', 'qri-repo']);

      document.dispatchEvent(
        new PointerEvent('pointerup', {
          bubbles: true,
          button: 0,
          isPrimary: true,
          pointerId: 7,
          ctrlKey: true,
          clientX: 80,
          clientY: r2TargetY,
        }),
      );
      await flush(120);

      expect(store.state.items().map((it) => it.id)).toEqual(['qri-design', 'qri-repo']);
      expect(getMockCopyCallsForTest()).toEqual([
        {
          itemId: 'qri-repo',
          sources: ['C:\\Arbeit\\fabrik\\DESIGN.md'],
          repoPath: 'C:\\\\Arbeit\\\\fabrik',
          conflict: 'ask',
        },
      ]);
    } finally {
      stopRectMock();
      dispose();
      host.remove();
    }
  });
});
