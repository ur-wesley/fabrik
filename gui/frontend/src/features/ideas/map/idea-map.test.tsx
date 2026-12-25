import { describe, expect, test } from 'bun:test';
import { createSignal } from 'solid-js';
import { render } from 'solid-js/web';
import { installNativeContextMenuSuppression } from '../../../lib/native-context-menu';
import type { Idea, IdeaLink, IdeaSnapshot } from '../../../types/ideas';
import { IdeaMap, type IdeaMapProps } from './idea-map';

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
    ai_status: 'pending',
    ai_provider: '',
    ai_model: '',
    visited_at: '',
    created_at: '',
    updated_at: '',
    x: 0,
    y: 0,
    tags: [],
    revision: 1,
    private: false,
    pinned: false,
    ...overrides,
  };
}

function makeLink(a: string, b: string, extra: Partial<IdeaLink> = {}): IdeaLink {
  return { a_id: a, b_id: b, state: 'own', relation: '', reason: '', ...extra };
}

function baseSnapshot(): IdeaSnapshot {
  return {
    ideas: [
      makeIdea({ id: 'a', label: 'Erster Gedanke', x: 0, y: 0 }),
      makeIdea({
        id: 'b',
        label: 'Zweiter Gedanke',
        body: 'Der zweite Gedanke ist länger und hat mehr Worte',
        x: 300,
        y: 100,
        tags: [{ name: 'fokus', source: 'user' }],
      }),
      makeIdea({
        id: 'c',
        label: 'Dritter Gedanke',
        x: 600,
        y: 200,
        private: true,
        tags: [{ name: 'fokus', source: 'user' }],
      }),
      makeIdea({ id: 'd', label: 'Vierter Gedanke', x: 300, y: 400 }),
    ],
    links: [
      makeLink('a', 'b'),
      makeLink('b', 'c', {
        state: 'suggested',
        relation: 'builds_on',
        reason: 'Beide handeln vom Fokus.',
      }),
      makeLink('a', 'c', {
        state: 'suggested',
        relation: 'contradicts',
        reason: 'Sie widersprechen sich.',
      }),
    ],
  };
}

function baseProps(overrides: Partial<IdeaMapProps> = {}): IdeaMapProps {
  return {
    snapshot: baseSnapshot(),
    selectedId: null,
    activeTags: [],
    query: '',
    focusIds: [],
    onSelect: () => {},
    onOpenSheet: () => {},
    onMove: () => {},
    onLink: () => {},
    onUnlink: () => {},
    onTogglePrivate: () => {},
    onDelete: () => {},
    ...overrides,
  };
}

function mount(props: IdeaMapProps): {
  readonly host: HTMLDivElement;
  readonly dispose: () => void;
} {
  const host = document.createElement('div');
  document.body.appendChild(host);
  const dispose = render(() => <IdeaMap {...props} />, host);
  return { host, dispose };
}

function cleanup(host: HTMLElement, dispose: () => void): void {
  dispose();
  host.remove();
  for (const portal of Array.from(
    document.body.querySelectorAll('[role="menu"], [role="dialog"]'),
  )) {
    portal.remove();
  }
}

function pointer(type: string, init: PointerEventInit = {}): PointerEvent {
  return new PointerEvent(type, { bubbles: true, cancelable: true, button: 0, ...init });
}

function keydown(target: EventTarget, key: string): void {
  target.dispatchEvent(new KeyboardEvent('keydown', { key, bubbles: true, cancelable: true }));
}

async function waitFor<T>(find: () => T | null | undefined, label: string): Promise<T> {
  const started = Date.now();
  for (;;) {
    const found = find();
    if (found !== null && found !== undefined) {
      return found;
    }
    if (Date.now() - started > 3000) {
      throw new Error(`Timed out waiting for ${label}`);
    }
    await new Promise((resolve) => setTimeout(resolve, 10));
  }
}

function menuItemByLabel(label: string): Element {
  const item = Array.from(document.body.querySelectorAll('[role="menuitem"]')).find((candidate) =>
    (candidate.textContent ?? '').includes(label),
  );
  if (item === undefined) {
    throw new Error(`Menu item not found: ${label}`);
  }
  return item;
}

function activateMenuItem(item: Element): void {
  item.dispatchEvent(new PointerEvent('pointerup', { bubbles: true, button: 0 }));
}

describe('IdeaMap rendering', () => {
  test('renders nodes, titles, tag, private lock and link-count growth', () => {
    const { host, dispose } = mount(baseProps());
    try {
      const nodeA = host.querySelector('[data-idea-id="a"]');
      const nodeB = host.querySelector('[data-idea-id="b"]');
      const nodeC = host.querySelector('[data-idea-id="c"]');
      expect(nodeA?.textContent).toContain('Erster Gedanke');
      expect(nodeB?.textContent).toContain('Zweiter Gedanke');
      expect(nodeB?.textContent).toContain('fokus');
      expect(nodeC?.querySelector('[aria-label="Private"]')).not.toBeNull();
      const widthA = Number.parseFloat((nodeA as HTMLElement).style.width);
      const widthD = Number.parseFloat(
        (host.querySelector('[data-idea-id="d"]') as HTMLElement).style.width,
      );
      expect(widthA).toBeGreaterThan(widthD);
      expect(host.querySelectorAll('[data-link-key]').length).toBe(3);
      expect(host.querySelector('[data-contradicts-key="a|c"]')).not.toBeNull();
      expect(host.querySelector('[data-suggested-key="b|c"]')).not.toBeNull();
    } finally {
      cleanup(host, dispose);
    }
  });

  test('marks long unvisited ideas as dormant', () => {
    const snapshot: IdeaSnapshot = {
      ideas: [
        makeIdea({
          id: 'old',
          x: 0,
          y: 0,
          visited_at: '2020-01-01T00:00:00Z',
        }),
      ],
      links: [],
    };
    const { host, dispose } = mount(baseProps({ snapshot }));
    try {
      expect(host.querySelector('[data-idea-id="old"]')?.getAttribute('data-dormant')).toBe('true');
    } finally {
      cleanup(host, dispose);
    }
  });

  test('dims non-neighbours and shows the connect handle on the selected node', () => {
    const { host, dispose } = mount(baseProps({ selectedId: 'b' }));
    try {
      expect(host.querySelector('[data-idea-id="b"]')?.getAttribute('data-selected')).toBe('true');
      expect(host.querySelector('[data-idea-id="a"]')?.getAttribute('data-dimmed')).toBe('false');
      expect(host.querySelector('[data-idea-id="c"]')?.getAttribute('data-dimmed')).toBe('false');
      expect(host.querySelector('[data-idea-id="d"]')?.getAttribute('data-dimmed')).toBe('true');
      expect(host.querySelector('[data-connect-handle="b"]')).not.toBeNull();
      expect(host.querySelector('[data-connect-handle="a"]')).toBeNull();
    } finally {
      cleanup(host, dispose);
    }
  });

  test('filters by query and active tags', () => {
    const { host, dispose } = mount(baseProps({ query: 'fokus', activeTags: ['fokus'] }));
    try {
      expect(host.querySelector('[data-idea-id="a"]')).toBeNull();
      expect(host.querySelector('[data-idea-id="b"]')).not.toBeNull();
      expect(host.querySelector('[data-idea-id="c"]')).not.toBeNull();
    } finally {
      cleanup(host, dispose);
    }
  });

  test('zoom out shows island tags with counts', () => {
    const { host, dispose } = mount(baseProps());
    try {
      expect(host.querySelector('[data-island-tag="fokus"]')).toBeNull();
      const viewport = host.querySelector('[aria-label="Ideas map"]') as HTMLElement;
      viewport.dispatchEvent(
        new WheelEvent('wheel', { deltaY: 800, bubbles: true, cancelable: true }),
      );
      const label = host.querySelector('[data-island-tag="fokus"]');
      expect(label).not.toBeNull();
      expect(label?.textContent).toContain('fokus');
      expect(label?.textContent).toContain('2');
    } finally {
      cleanup(host, dispose);
    }
  });
});

describe('IdeaMap interaction', () => {
  test('pointer click selects, Enter on the selected node opens its sheet', () => {
    const selections: Array<string | null> = [];
    const opened: string[] = [];
    const { host, dispose } = mount(
      baseProps({
        selectedId: 'a',
        onSelect: (id) => selections.push(id),
        onOpenSheet: (id) => opened.push(id),
      }),
    );
    try {
      const nodeB = host.querySelector('[data-idea-id="b"]') as HTMLElement;
      nodeB.dispatchEvent(pointer('pointerdown'));
      nodeB.dispatchEvent(pointer('pointerup'));
      expect(selections).toEqual(['b']);

      const nodeA = host.querySelector('[data-idea-id="a"]') as HTMLElement;
      keydown(nodeA, 'Enter');
      expect(opened).toEqual(['a']);
    } finally {
      cleanup(host, dispose);
    }
  });

  test('dragging a node moves it and reports a pinned position', () => {
    const moves: Array<
      readonly {
        readonly id: string;
        readonly x: number;
        readonly y: number;
        readonly pinned: boolean;
      }[]
    > = [];
    const { host, dispose } = mount(baseProps({ onMove: (list) => moves.push(list) }));
    try {
      const nodeA = host.querySelector('[data-idea-id="a"]') as HTMLElement;
      nodeA.dispatchEvent(pointer('pointerdown', { clientX: 10, clientY: 10 }));
      nodeA.dispatchEvent(pointer('pointermove', { clientX: 110, clientY: 60 }));
      nodeA.dispatchEvent(pointer('pointerup', { clientX: 110, clientY: 60 }));
      expect(moves.length).toBe(1);
      const moved = moves[0]?.[0];
      expect(moved?.id).toBe('a');
      expect(moved?.pinned).toBe(true);
      expect(moved?.x).toBe(100);
      expect(moved?.y).toBe(50);
      expect(nodeA.style.transform).toContain('translate3d(100px, 50px, 0)');
    } finally {
      cleanup(host, dispose);
    }
  });

  test('a new idea in an incoming snapshot does not move an already placed node', async () => {
    const first = baseSnapshot();
    const [snapshot, setSnapshot] = createSignal<IdeaSnapshot>(first);
    const host = document.createElement('div');
    document.body.appendChild(host);
    const base = baseProps();
    const dispose = render(() => <IdeaMap {...base} snapshot={snapshot()} />, host);
    try {
      const nodeA = host.querySelector('[data-idea-id="a"]') as HTMLElement;
      expect(nodeA.style.transform).toContain('translate3d(0px, 0px, 0)');
      const next: IdeaSnapshot = {
        ideas: [...first.ideas, makeIdea({ id: 'e', label: 'Neuer Gedanke', x: null, y: null })],
        links: first.links,
      };
      setSnapshot(next);
      await new Promise((resolve) => setTimeout(resolve, 10));
      const nodeAAfter = host.querySelector('[data-idea-id="a"]') as HTMLElement;
      expect(nodeAAfter.style.transform).toContain('translate3d(0px, 0px, 0)');
      expect(host.querySelector('[data-idea-id="e"]')).not.toBeNull();
    } finally {
      cleanup(host, dispose);
    }
  });

  test('applies explicit new coordinates from the snapshot (Rearrange)', async () => {
    const first = baseSnapshot();
    const [snapshot, setSnapshot] = createSignal<IdeaSnapshot>(first);
    const host = document.createElement('div');
    document.body.appendChild(host);
    const base = baseProps();
    const dispose = render(() => <IdeaMap {...base} snapshot={snapshot()} />, host);
    try {
      setSnapshot({
        ideas: first.ideas.map((idea) => (idea.id === 'a' ? { ...idea, x: 420, y: 210 } : idea)),
        links: first.links,
      });
      await new Promise((resolve) => setTimeout(resolve, 10));
      const nodeA = host.querySelector('[data-idea-id="a"]') as HTMLElement;
      expect(nodeA.style.transform).toContain('translate3d(420px, 210px, 0)');
    } finally {
      cleanup(host, dispose);
    }
  });

  test('holds incoming snapshots back while the user drags', async () => {
    const first = baseSnapshot();
    const [snapshot, setSnapshot] = createSignal<IdeaSnapshot>(first);
    const host = document.createElement('div');
    document.body.appendChild(host);
    const base = baseProps();
    const dispose = render(() => <IdeaMap {...base} snapshot={snapshot()} />, host);
    try {
      const nodeA = host.querySelector('[data-idea-id="a"]') as HTMLElement;
      nodeA.dispatchEvent(pointer('pointerdown', { clientX: 0, clientY: 0 }));
      nodeA.dispatchEvent(pointer('pointermove', { clientX: 40, clientY: 20 }));
      setSnapshot({
        ideas: [...first.ideas, makeIdea({ id: 'e', label: 'Neu', x: null, y: null })],
        links: first.links,
      });
      await new Promise((resolve) => setTimeout(resolve, 10));
      expect(host.querySelector('[data-idea-id="e"]')).toBeNull();
      nodeA.dispatchEvent(pointer('pointerup', { clientX: 40, clientY: 20 }));
      await new Promise((resolve) => setTimeout(resolve, 10));
      expect(host.querySelector('[data-idea-id="e"]')).not.toBeNull();
    } finally {
      cleanup(host, dispose);
    }
  });

  test('a dragged node keeps its position when a stale snapshot arrives', async () => {
    const first = baseSnapshot();
    const [snapshot, setSnapshot] = createSignal<IdeaSnapshot>(first);
    const host = document.createElement('div');
    document.body.appendChild(host);
    const base = baseProps();
    const dispose = render(() => <IdeaMap {...base} snapshot={snapshot()} />, host);
    try {
      const nodeA = host.querySelector('[data-idea-id="a"]') as HTMLElement;
      nodeA.dispatchEvent(pointer('pointerdown', { clientX: 10, clientY: 10 }));
      nodeA.dispatchEvent(pointer('pointermove', { clientX: 110, clientY: 60 }));
      nodeA.dispatchEvent(pointer('pointerup', { clientX: 110, clientY: 60 }));
      expect(nodeA.style.transform).toContain('translate3d(100px, 50px, 0)');
      setSnapshot({ ideas: [...first.ideas], links: [...first.links] });
      await new Promise((resolve) => setTimeout(resolve, 10));
      expect(nodeA.style.transform).toContain('translate3d(100px, 50px, 0)');
    } finally {
      cleanup(host, dispose);
    }
  });

  test('focusIds centres the map on those ideas', async () => {
    const { host, dispose } = mount(baseProps({ focusIds: ['b'] }));
    try {
      await new Promise((resolve) => setTimeout(resolve, 10));
      const world = host.querySelector('[data-map-world="true"]') as HTMLElement;
      // viewport default 960x640, idea b at (300,100) with a 176x56 box: centre (388,128)
      expect(world.style.transform).toContain('translate3d(84px, 179px, 0)');
    } finally {
      cleanup(host, dispose);
    }
  });

  test('connect handle drag draws an own link to the target under the pointer', () => {
    const links: Array<[string, string]> = [];
    const { host, dispose } = mount(
      baseProps({ selectedId: 'a', onLink: (a, b) => links.push([a, b]) }),
    );
    try {
      const handle = host.querySelector('[data-connect-handle="a"]') as HTMLElement;
      expect(handle).not.toBeNull();
      // a centre is (88, 28); b box spans (300,100)-(476,156): delta (300,100) lands inside b.
      handle.dispatchEvent(pointer('pointerdown', { clientX: 0, clientY: 0 }));
      handle.dispatchEvent(pointer('pointermove', { clientX: 300, clientY: 100 }));
      expect(host.querySelector('line.stroke-accent')).not.toBeNull();
      handle.dispatchEvent(pointer('pointerup', { clientX: 300, clientY: 100 }));
      expect(links).toEqual([['a', 'b']]);
    } finally {
      cleanup(host, dispose);
    }
  });

  test('connect handle keyboard click enters pick mode and the next node completes the link', () => {
    const links: Array<[string, string]> = [];
    const { host, dispose } = mount(
      baseProps({ selectedId: 'a', onLink: (a, b) => links.push([a, b]) }),
    );
    try {
      const handle = host.querySelector('[data-connect-handle="a"]') as HTMLElement;
      handle.dispatchEvent(new MouseEvent('click', { bubbles: true }));
      expect(host.querySelector('[data-map-overlay="true"]')).not.toBeNull();
      const nodeB = host.querySelector('[data-idea-id="b"]') as HTMLElement;
      keydown(nodeB, 'Enter');
      expect(links).toEqual([['a', 'b']]);
      expect(host.querySelector('[data-map-overlay="true"]')).toBeNull();
    } finally {
      cleanup(host, dispose);
    }
  });

  test('context menu opens sheet, toggles private, connects and deletes', async () => {
    const opened: string[] = [];
    const privates: string[] = [];
    const deletes: string[] = [];
    const links: Array<[string, string]> = [];
    const { host, dispose } = mount(
      baseProps({
        onOpenSheet: (id) => opened.push(id),
        onTogglePrivate: (id) => privates.push(id),
        onDelete: (id) => deletes.push(id),
        onLink: (a, b) => links.push([a, b]),
      }),
    );
    const uninstall = installNativeContextMenuSuppression();
    try {
      const nodeA = host.querySelector('[data-idea-id="a"]') as HTMLElement;
      nodeA.dispatchEvent(
        new MouseEvent('contextmenu', {
          bubbles: true,
          cancelable: true,
          clientX: 20,
          clientY: 20,
        }),
      );
      await waitFor(() => document.body.querySelector('[role="menuitem"]'), 'context menu');
      expect(menuItemByLabel('Open sheet')).toBeDefined();
      activateMenuItem(menuItemByLabel('Open sheet'));
      expect(opened).toEqual(['a']);

      nodeA.dispatchEvent(
        new MouseEvent('contextmenu', {
          bubbles: true,
          cancelable: true,
          clientX: 20,
          clientY: 20,
        }),
      );
      await waitFor(() => document.body.querySelector('[role="menuitem"]'), 'context menu');
      activateMenuItem(menuItemByLabel('Make private'));
      expect(privates).toEqual(['a']);

      nodeA.dispatchEvent(
        new MouseEvent('contextmenu', {
          bubbles: true,
          cancelable: true,
          clientX: 20,
          clientY: 20,
        }),
      );
      await waitFor(() => document.body.querySelector('[role="menuitem"]'), 'context menu');
      activateMenuItem(menuItemByLabel('Connect to…'));
      expect(host.querySelector('[data-map-overlay="true"]')).not.toBeNull();
      const nodeB = host.querySelector('[data-idea-id="b"]') as HTMLElement;
      nodeB.dispatchEvent(pointer('pointerdown'));
      nodeB.dispatchEvent(pointer('pointerup'));
      expect(links).toEqual([['a', 'b']]);

      nodeA.dispatchEvent(
        new MouseEvent('contextmenu', {
          bubbles: true,
          cancelable: true,
          clientX: 20,
          clientY: 20,
        }),
      );
      await waitFor(() => document.body.querySelector('[role="menuitem"]'), 'context menu');
      activateMenuItem(menuItemByLabel('Delete'));
      expect(deletes).toEqual(['a']);
    } finally {
      cleanup(host, dispose);
      uninstall();
    }
  });
});

describe('IdeaMap link popover', () => {
  test('clicking a suggested link shows relation and reason, Keep calls onLink', async () => {
    const links: Array<[string, string]> = [];
    const unlinks: Array<[string, string]> = [];
    const { host, dispose } = mount(
      baseProps({
        onLink: (a, b) => links.push([a, b]),
        onUnlink: (a, b) => unlinks.push([a, b]),
      }),
    );
    try {
      const group = host.querySelector('[data-link-key="b|c"]') as Element;
      const hit = group.querySelectorAll('path')[1] as Element;
      hit.dispatchEvent(new MouseEvent('click', { bubbles: true }));
      const popover = await waitFor(
        () => document.body.querySelector('[data-testid="idea-link-popover"]'),
        'link popover',
      );
      expect(popover.textContent).toContain('builds on');
      expect(popover.textContent).toContain('Beide handeln vom Fokus.');
      const keep = Array.from(popover.querySelectorAll('button')).find((button) =>
        (button.textContent ?? '').includes('Keep'),
      );
      expect(keep).toBeDefined();
      keep?.dispatchEvent(new MouseEvent('click', { bubbles: true }));
      expect(links).toEqual([['b', 'c']]);
      expect(unlinks).toEqual([]);
    } finally {
      cleanup(host, dispose);
    }
  });

  test('Remove on an own link calls onUnlink', async () => {
    const links: Array<[string, string]> = [];
    const unlinks: Array<[string, string]> = [];
    const { host, dispose } = mount(
      baseProps({
        onLink: (a, b) => links.push([a, b]),
        onUnlink: (a, b) => unlinks.push([a, b]),
      }),
    );
    try {
      const group = host.querySelector('[data-link-key="a|b"]') as Element;
      const hit = group.querySelectorAll('path')[1] as Element;
      hit.dispatchEvent(new MouseEvent('click', { bubbles: true }));
      const popover = await waitFor(
        () => document.body.querySelector('[data-testid="idea-link-popover"]'),
        'link popover',
      );
      expect(popover.textContent).toContain('Connection');
      const remove = Array.from(popover.querySelectorAll('button')).find((button) =>
        (button.textContent ?? '').includes('Remove'),
      );
      remove?.dispatchEvent(new MouseEvent('click', { bubbles: true }));
      expect(unlinks).toEqual([['a', 'b']]);
      expect(links).toEqual([]);
    } finally {
      cleanup(host, dispose);
    }
  });
});
