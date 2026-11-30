import { afterEach, describe, expect, test } from 'bun:test';
import { render } from 'solid-js/web';
import { IconButton } from '../icon-button';
import { SelectField } from '../select';
import {
  ActionBar,
  ActionBarButton,
  ActionBarGroup,
  ActionBarSeparator,
  ActionBarSpacer,
  computeActionBarOverflow,
  type ActionBarItem,
} from './index';

let dispose: (() => void) | undefined;
let host: HTMLElement | undefined;

function mount(view: () => unknown): HTMLElement {
  host = document.createElement('div');
  document.body.appendChild(host);
  dispose = render(view as () => ReturnType<typeof ActionBar>, host);
  return host;
}

function mockWidth(el: Element, width: number): void {
  Object.defineProperty(el, 'getBoundingClientRect', {
    configurable: true,
    value: () => ({
      width,
      height: 28,
      top: 0,
      left: 0,
      right: width,
      bottom: 28,
      x: 0,
      y: 0,
      toJSON: () => ({}),
    }),
  });
}

afterEach(() => {
  dispose?.();
  host?.remove();
  dispose = undefined;
  host = undefined;
});

describe('computeActionBarOverflow', () => {
  test('keeps all items visible when total width fits container', () => {
    const res = computeActionBarOverflow({
      containerWidth: 320,
      itemWidths: [80, 70, 90],
      gap: 6,
      overflowTriggerWidth: 30,
    });
    expect(res.visibleIndices).toEqual([0, 1, 2]);
    expect(res.overflowIndices).toEqual([]);
  });

  test('keeps all items visible on exact fit without reserving overflow button', () => {
    const res = computeActionBarOverflow({
      containerWidth: 166,
      itemWidths: [80, 80],
      gap: 6,
      overflowTriggerWidth: 30,
    });
    expect(res.visibleIndices).toEqual([0, 1]);
    expect(res.overflowIndices).toEqual([]);
  });

  test('pins primary items and moves non-fitting items into overflow', () => {
    const res = computeActionBarOverflow({
      containerWidth: 230,
      itemWidths: [80, 80, 80, 90],
      pinnedIndices: new Set([3]),
      gap: 6,
      overflowTriggerWidth: 30,
    });
    // 90 (pinned) + 6 + 80 + 6 + 30 (trigger) = 212 <= 230
    expect(res.visibleIndices).toEqual([0, 3]);
    expect(res.overflowIndices).toEqual([1, 2]);
  });

  test('falls back to all visible when container width is zero or unmeasured', () => {
    const res = computeActionBarOverflow({
      containerWidth: 0,
      itemWidths: [0, 0, 0],
      gap: 6,
      overflowTriggerWidth: 30,
    });
    expect(res.visibleIndices).toEqual([0, 1, 2]);
    expect(res.overflowIndices).toEqual([]);
  });
});

describe('ActionBar', () => {
  test('renders toolbar role, variant surface, and propagates density to ActionBarButton', () => {
    const root = mount(() => (
      <ActionBar variant="bar" density="sm" aria-label="Test bar" data-testid="bar">
        <ActionBarButton label="First" icon="i-mdi-plus" />
        <ActionBarSeparator />
        <ActionBarSpacer />
        <ActionBarButton label="Run" variant="primary" />
      </ActionBar>
    ));

    const bar = root.querySelector<HTMLElement>('[data-testid="bar"]');
    expect(bar?.getAttribute('role')).toBe('toolbar');
    expect(bar?.getAttribute('data-density')).toBe('sm');
    expect(bar?.classList.contains('border-b')).toBe(true);

    const buttons = root.querySelectorAll('button');
    expect(buttons.length).toBe(2);
    expect(buttons[0]?.classList.contains('h-control-sm')).toBe(true);
    expect(buttons[1]?.classList.contains('h-control-sm')).toBe(true);
  });

  test('attached ActionBarGroup flattens button borders and radius', () => {
    const root = mount(() => (
      <ActionBar density="md" aria-label="Grouped">
        <ActionBarGroup variant="attached" label="Mode">
          <ActionBarButton label="Split" active />
          <ActionBarButton label="Unified" />
        </ActionBarGroup>
      </ActionBar>
    ));

    const group = root.querySelector('[role="group"][aria-label="Mode"]');
    expect(group?.classList.contains('rounded-control')).toBe(true);
    expect(group?.classList.contains('divide-x')).toBe(true);

    const buttons = group?.querySelectorAll('button') ?? [];
    expect(buttons[0]?.classList.contains('rounded-none')).toBe(true);
    expect(buttons[0]?.classList.contains('border-0')).toBe(true);
    expect(buttons[0]?.getAttribute('aria-pressed')).toBe('true');
    expect(buttons[1]?.classList.contains('rounded-none')).toBe(true);
  });

  test('collapses secondary icon+label buttons below compactBelow width while keeping primary labels', async () => {
    const originalRO = globalThis.ResizeObserver;
    let triggerResize: (() => void) | undefined;
    globalThis.ResizeObserver = class MockResizeObserver {
      constructor(cb: ResizeObserverCallback) {
        triggerResize = () => cb([], this as unknown as ResizeObserver);
      }
      observe(): void {}
      unobserve(): void {}
      disconnect(): void {}
    } as unknown as typeof ResizeObserver;

    try {
      const root = mount(() => (
        <ActionBar compactBelow={360} data-testid="compact-bar">
          <ActionBarButton label="Run" icon="i-mdi-play" variant="primary" />
          <ActionBarButton label="Worktree" icon="i-mdi-source-branch-plus" variant="outline" />
        </ActionBar>
      ));

      const bar = root.querySelector<HTMLElement>('[data-testid="compact-bar"]');
      expect(bar).not.toBeNull();
      if (bar !== null) {
        mockWidth(bar, 280);
      }
      triggerResize?.();
      await Promise.resolve();

      expect(bar?.getAttribute('data-compact')).toBe('true');
      const labels = Array.from(root.querySelectorAll('button > span:last-child'));
      expect(labels[0]?.classList.contains('sr-only')).toBe(false);
      expect(labels[1]?.classList.contains('sr-only')).toBe(true);
    } finally {
      globalThis.ResizeObserver = originalRO;
    }
  });

  test('moves overflowing lower-priority items into overflow menu and triggers clicked item', async () => {
    const clicked: string[] = [];
    const items: readonly ActionBarItem[] = [
      {
        id: 'chat',
        label: 'Start Chat',
        icon: 'i-mdi-forum-outline',
        variant: 'primary',
        priority: 'primary',
        onClick: () => clicked.push('chat'),
      },
      {
        id: 'discuss',
        label: 'Discuss',
        icon: 'i-mdi-call-split',
        onClick: () => clicked.push('discuss'),
      },
      {
        id: 'gantt',
        label: 'Build Gantt',
        icon: 'i-mdi-chart-gantt',
        onClick: () => clicked.push('gantt'),
      },
    ];

    const originalRO = globalThis.ResizeObserver;
    let triggerResize: (() => void) | undefined;
    globalThis.ResizeObserver = class MockResizeObserver {
      constructor(cb: ResizeObserverCallback) {
        triggerResize = () => cb([], this as unknown as ResizeObserver);
      }
      observe(): void {}
      unobserve(): void {}
      disconnect(): void {}
    } as unknown as typeof ResizeObserver;

    try {
      const root = mount(() => (
        <ActionBar
          layout="overflow"
          items={items}
          overflowLabel="More node actions"
          data-testid="overflow-bar"
        />
      ));

      const bar = root.querySelector<HTMLElement>('[data-testid="overflow-bar"]');
      expect(bar).not.toBeNull();
      if (bar !== null) {
        mockWidth(bar, 240);
      }
      const measureNodes = root.querySelectorAll<HTMLElement>('[data-measure-item]');
      for (const node of measureNodes) {
        mockWidth(node, 100);
      }

      triggerResize?.();
      await new Promise((r) => setTimeout(r, 15));

      const overflowBtn = root.querySelector<HTMLButtonElement>(
        'button[aria-label="More node actions"]',
      );
      expect(overflowBtn).not.toBeNull();
      // Chat (pinned, 100) + Discuss (100) + gap (6) + gap (6) + trigger (30) = 242 > 240, so only Chat fits!
      const visibleLabels = Array.from(root.querySelectorAll('button')).map((b) =>
        b.textContent?.trim(),
      );
      expect(visibleLabels).toContain('Start Chat');
      expect(visibleLabels).not.toContain('Build Gantt');

      overflowBtn?.dispatchEvent(
        new PointerEvent('pointerdown', {
          bubbles: true,
          cancelable: true,
          button: 0,
          pointerType: 'mouse',
        }),
      );
      await new Promise((r) => setTimeout(r, 30));

      const menuItems = Array.from(document.querySelectorAll<HTMLElement>('[role="menuitem"]'));
      const ganttItem = menuItems.find((el) => el.textContent?.includes('Build Gantt'));
      expect(ganttItem).toBeDefined();
      ganttItem?.dispatchEvent(new PointerEvent('pointerup', { bubbles: true, button: 0 }));
      expect(clicked).toEqual(['gantt']);
    } finally {
      globalThis.ResizeObserver = originalRO;
      for (const portal of Array.from(document.body.querySelectorAll('[role="menu"]'))) {
        portal.remove();
      }
    }
  });

  test('attached ActionBar blends SelectField, ActionBarButton, and IconButton into one capsule', () => {
    const root = mount(() => (
      <ActionBar variant="attached" density="md" aria-label="Unified bar">
        <SelectField
          size="sm"
          aria-label="Kind"
          value="build"
          onChange={() => undefined}
          options={[{ value: 'build', label: 'Build' }]}
        />
        <ActionBarButton label="Worktree" icon="i-mdi-source-branch-plus" active />
        <IconButton icon="i-mdi-refresh" label="Refresh" />
      </ActionBar>
    ));

    const bar = root.querySelector<HTMLElement>('[role="toolbar"][aria-label="Unified bar"]');
    expect(bar?.classList.contains('divide-x')).toBe(true);
    expect(bar?.classList.contains('border')).toBe(true);

    const selectTrigger = bar?.querySelector('button[aria-label="Kind"]');
    expect(selectTrigger?.classList.contains('rounded-none')).toBe(true);
    expect(selectTrigger?.classList.contains('border-0')).toBe(true);
    expect(selectTrigger?.classList.contains('h-control-md')).toBe(true);

    const worktreeBtn = Array.from(bar?.querySelectorAll('button') ?? []).find((b) =>
      b.textContent?.includes('Worktree'),
    );
    expect(worktreeBtn?.classList.contains('rounded-none')).toBe(true);
    expect(worktreeBtn?.classList.contains('border-0')).toBe(true);

    const iconBtn = bar?.querySelector('button[aria-label="Refresh"]');
    expect(iconBtn?.classList.contains('rounded-none')).toBe(true);
    expect(iconBtn?.classList.contains('size-control-md')).toBe(true);
  });

  test('omits inline-size container containment so w-auto bars do not collapse to zero width', () => {
    const root = mount(() => (
      <ActionBar
        variant="plain"
        density="md"
        align="end"
        class="w-auto gap-2"
        data-testid="auto-bar"
      >
        <ActionBarButton label="Ask" icon="i-mdi-chat-question-outline" />
      </ActionBar>
    ));

    const bar = root.querySelector<HTMLElement>('[data-testid="auto-bar"]');
    expect(bar).not.toBeNull();
    expect(bar?.classList.contains('w-auto')).toBe(true);
    expect(bar?.classList.contains('justify-end')).toBe(true);
    expect(bar?.classList.contains('@container/action-bar')).toBe(false);
  });

  test('joined overflow ActionBar wraps visible items and overflow trigger in one divide-x capsule', async () => {
    const items: readonly ActionBarItem[] = [
      {
        id: 'chat',
        label: 'Start Chat',
        icon: 'i-mdi-forum-outline',
        variant: 'primary',
        priority: 'primary',
        onClick: () => undefined,
      },
      {
        id: 'discuss',
        label: 'Discuss',
        icon: 'i-mdi-call-split',
        variant: 'ghost',
        onClick: () => undefined,
      },
      {
        id: 'gantt',
        label: 'Build Gantt',
        icon: 'i-mdi-chart-gantt',
        variant: 'ghost',
        onClick: () => undefined,
      },
    ];

    const originalRO = globalThis.ResizeObserver;
    let triggerResize: (() => void) | undefined;
    globalThis.ResizeObserver = class MockResizeObserver {
      constructor(cb: ResizeObserverCallback) {
        triggerResize = () => cb([], this as unknown as ResizeObserver);
      }
      observe(): void {}
      unobserve(): void {}
      disconnect(): void {}
    } as unknown as typeof ResizeObserver;

    try {
      const root = mount(() => (
        <ActionBar
          variant="bar"
          layout="overflow"
          joined
          items={items}
          overflowLabel="More joined actions"
          data-testid="joined-bar"
        />
      ));

      const bar = root.querySelector<HTMLElement>('[data-testid="joined-bar"]');
      expect(bar).not.toBeNull();
      if (bar !== null) {
        mockWidth(bar, 220);
      }
      for (const node of root.querySelectorAll<HTMLElement>('[data-measure-item]')) {
        mockWidth(node, 100);
      }

      triggerResize?.();
      await new Promise((r) => setTimeout(r, 15));

      const capsule = bar?.querySelector('div.divide-x');
      expect(capsule).not.toBeNull();
      expect(capsule?.classList.contains('rounded-control')).toBe(true);
      const overflowBtn = capsule?.querySelector('button[aria-label="More joined actions"]');
      expect(overflowBtn).not.toBeNull();
      expect(overflowBtn?.classList.contains('rounded-none')).toBe(true);
      expect(overflowBtn?.classList.contains('border-0')).toBe(true);
    } finally {
      globalThis.ResizeObserver = originalRO;
    }
  });
});
