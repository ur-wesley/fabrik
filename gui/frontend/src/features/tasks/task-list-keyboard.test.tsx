import { afterEach, beforeEach, describe, expect, test } from 'bun:test';
import { createSignal } from 'solid-js';
import { render } from 'solid-js/web';
import type { Issue } from '../../types/issue';
import { COLLAPSED_LANES_KEY } from './task-list-model';
import { TaskList, type TaskListProps } from './task-list';
import type { TaskLane } from './task-model';
import type { TaskTableActions } from './task-menu-model';

const LANES: Readonly<Record<string, TaskLane>> = { B1: 'backlog', B2: 'backlog', D1: 'done' };

function issue(overrides: Partial<Issue> & { readonly id: string }): Issue {
  return {
    title: `Title ${overrides.id}`,
    status: 'open',
    priority: 2,
    kind: 'task',
    ...overrides,
  };
}

const B1 = issue({ id: 'B1', status: 'backlog', priority: 1 });
const B2 = issue({ id: 'B2', status: 'backlog', priority: 2 });
const D1 = issue({ id: 'D1', status: 'closed', priority: 3 });

interface RecordingActions extends TaskTableActions {
  readonly transitions: [string, string][];
  readonly closed: string[];
}

function makeActions(): RecordingActions {
  const transitions: [string, string][] = [];
  const closed: string[] = [];
  return {
    onClaim: () => {},
    onUnclaim: () => {},
    onEnqueue: () => {},
    onOpenRoot: () => {},
    onTransition: (id, status) => transitions.push([id, status]),
    onClose: (id) => closed.push(id),
    transitions,
    closed,
  };
}

function mount(overrides: Partial<TaskListProps> = {}): {
  host: HTMLDivElement;
  dispose: () => void;
  highlighted: string[];
  selected: string[];
  priorities: [string, number][];
  actions: RecordingActions;
} {
  const highlighted: string[] = [];
  const selected: string[] = [];
  const priorities: [string, number][] = [];
  const actions = makeActions();
  const host = document.createElement('div');
  document.body.appendChild(host);
  const props: TaskListProps = {
    issues: [B1, B2, D1],
    laneOf: (i) => LANES[i.id] ?? 'backlog',
    hasBoard: true,
    selectedId: null,
    onSelect: (id) => selected.push(id),
    onHighlight: (id) => highlighted.push(id),
    onSetPriority: (id, priority) => priorities.push([id, priority]),
    actions,
    ...overrides,
  };
  const dispose = render(() => <TaskList {...props} />, host);
  return { host, dispose, highlighted, selected, priorities, actions };
}

function listContainer(host: HTMLElement): HTMLElement {
  const el = host.querySelector('[aria-label^="Task list"]');
  if (!(el instanceof HTMLElement)) throw new Error('task list container missing');
  return el;
}

function press(target: Element, key: string, init: KeyboardEventInit = {}): void {
  target.dispatchEvent(
    new KeyboardEvent('keydown', { key, bubbles: true, cancelable: true, ...init }),
  );
}

function openRowMenu(row: HTMLElement, label: string): void {
  const trigger = row.querySelector(`[aria-label="${label}"]`);
  if (!(trigger instanceof HTMLElement)) throw new Error(`${label} trigger missing`);
  trigger.dispatchEvent(
    new PointerEvent('pointerdown', {
      bubbles: true,
      cancelable: true,
      button: 0,
      pointerType: 'mouse',
    }),
  );
}

async function waitForMenuItems(timeoutMs = 3000): Promise<Element[]> {
  const started = Date.now();
  for (;;) {
    const items = Array.from(document.body.querySelectorAll('[role="menuitem"]'));
    if (items.length > 0) return items;
    if (Date.now() - started > timeoutMs) {
      throw new Error('Timed out waiting for task menu items');
    }
    await new Promise((resolve) => setTimeout(resolve, 10));
  }
}

function findItem(items: readonly Element[], text: string): HTMLElement {
  const item = items.find((el) => (el.textContent ?? '').includes(text));
  if (!(item instanceof HTMLElement)) throw new Error(`menu item "${text}" missing`);
  return item;
}

function pickItem(item: HTMLElement): void {
  item.dispatchEvent(new PointerEvent('pointerup', { bubbles: true, button: 0 }));
}

function tick(ms = 0): Promise<void> {
  return new Promise((resolve) => setTimeout(resolve, ms));
}

function cleanupMenuPortals(): void {
  for (const portal of Array.from(document.body.querySelectorAll('[role="menu"]'))) {
    portal.remove();
  }
}

describe('TaskList keyboard navigation and in-place menus', () => {
  beforeEach(() => {
    localStorage.clear();
    document.body.innerHTML = '';
  });

  afterEach(() => {
    cleanupMenuPortals();
  });

  test('J moves highlight to next visible row, skipping collapsed groups', () => {
    localStorage.setItem(COLLAPSED_LANES_KEY, '["backlog"]');
    const { host, dispose, highlighted } = mount({ selectedId: 'D1' });
    try {
      press(listContainer(host), 'j');
      expect(highlighted).toEqual(['D1']);
    } finally {
      dispose();
      host.remove();
    }
  });

  test('J works when focus is on a row button', () => {
    const { host, dispose, highlighted } = mount({ selectedId: 'B1' });
    try {
      const trigger = host.querySelector('#task-row-B1 [aria-label="Change status"]');
      if (!(trigger instanceof HTMLElement)) throw new Error('status trigger missing');
      press(trigger, 'j');
      expect(highlighted).toEqual(['B2']);
    } finally {
      dispose();
      host.remove();
    }
  });

  test('ArrowDown on a row trigger does not move the highlight', () => {
    const { host, dispose, highlighted } = mount({ selectedId: 'B1' });
    try {
      const trigger = host.querySelector('#task-row-B1 [aria-label="Change status"]');
      if (!(trigger instanceof HTMLElement)) throw new Error('status trigger missing');
      press(trigger, 'ArrowDown');
      expect(highlighted).toEqual([]);
    } finally {
      dispose();
      host.remove();
    }
  });

  test('keys typed inside an open row menu do not move the highlight', async () => {
    const { host, dispose, highlighted } = mount({ selectedId: 'B1' });
    try {
      press(listContainer(host), 's');
      const items = await waitForMenuItems();
      press(items[0] as HTMLElement, 'j');
      expect(highlighted).toEqual([]);
    } finally {
      dispose();
      host.remove();
    }
  });

  test('Enter does not select a row hidden by a collapsed group', () => {
    localStorage.setItem(COLLAPSED_LANES_KEY, '["backlog"]');
    const { host, dispose, selected } = mount({ selectedId: 'B1' });
    try {
      press(listContainer(host), 'Enter');
      expect(selected).toEqual([]);
    } finally {
      dispose();
      host.remove();
    }
  });

  test('menu does not reopen after its row is hidden and shown again', async () => {
    const [issues, setIssues] = createSignal<readonly Issue[]>([B1, B2, D1]);
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => (
        <TaskList
          issues={issues()}
          laneOf={(i) => LANES[i.id] ?? 'backlog'}
          hasBoard={true}
          selectedId="B1"
          onSelect={() => {}}
          onHighlight={() => {}}
          onSetPriority={() => {}}
          actions={makeActions()}
        />
      ),
      host,
    );
    try {
      press(listContainer(host), 's');
      await waitForMenuItems();
      setIssues([B2, D1]);
      await tick();
      setIssues([B1, B2, D1]);
      await tick(100);
      expect(document.body.querySelectorAll('[role="menuitem"]').length).toBe(0);
    } finally {
      dispose();
      host.remove();
    }
  });

  test('J moves highlight to the next row within an expanded group', () => {
    const { host, dispose, highlighted } = mount({ selectedId: 'B1' });
    try {
      press(listContainer(host), 'J');
      expect(highlighted).toEqual(['B2']);
    } finally {
      dispose();
      host.remove();
    }
  });

  test('ArrowUp moves highlight to the previous visible row', () => {
    const { host, dispose, highlighted } = mount({ selectedId: 'B2' });
    try {
      press(listContainer(host), 'ArrowUp');
      expect(highlighted).toEqual(['B1']);
    } finally {
      dispose();
      host.remove();
    }
  });

  test('Enter selects the selected row', () => {
    const { host, dispose, selected } = mount({ selectedId: 'B2' });
    try {
      press(listContainer(host), 'Enter');
      expect(selected).toEqual(['B2']);
    } finally {
      dispose();
      host.remove();
    }
  });

  test('S opens the status menu and selecting calls onTransition', async () => {
    const { host, dispose, actions } = mount({ selectedId: 'B1' });
    try {
      press(listContainer(host), 's');
      const items = await waitForMenuItems();
      pickItem(findItem(items, 'In Review'));
      expect(actions.transitions).toEqual([['B1', 'in_review']]);
    } finally {
      dispose();
      host.remove();
    }
  });

  test('selecting Done in the status menu calls onClose', async () => {
    const { host, dispose, actions } = mount({ selectedId: 'B1' });
    try {
      press(listContainer(host), 's');
      const items = await waitForMenuItems();
      pickItem(findItem(items, 'Done'));
      expect(actions.closed).toEqual(['B1']);
      expect(actions.transitions).toEqual([]);
    } finally {
      dispose();
      host.remove();
    }
  });

  test('P opens priority menu and selecting calls onSetPriority', async () => {
    const { host, dispose, priorities } = mount({ selectedId: 'B1' });
    try {
      press(listContainer(host), 'p');
      const items = await waitForMenuItems();
      pickItem(findItem(items, 'Urgent'));
      expect(priorities).toEqual([['B1', 0]]);
    } finally {
      dispose();
      host.remove();
    }
  });

  test('S typed in an input does not open a menu', async () => {
    const { host, dispose } = mount({
      selectedId: 'B1',
      onQuickCreate: async () => {},
    });
    try {
      const addButton = host.querySelector('[aria-label="Add to Backlog"]');
      if (!(addButton instanceof HTMLElement)) throw new Error('add button missing');
      addButton.click();
      const input = host.querySelector('[aria-label="Quick add to Backlog"]');
      if (!(input instanceof HTMLElement)) throw new Error('quick-create input missing');
      press(input, 's');
      await new Promise((resolve) => setTimeout(resolve, 100));
      expect(document.body.querySelectorAll('[role="menuitem"]').length).toBe(0);
    } finally {
      dispose();
      host.remove();
    }
  });

  test('clicking the status icon does not select the row', async () => {
    const { host, dispose, selected } = mount();
    try {
      const row = host.querySelector('#task-row-B1') as HTMLElement;
      const trigger = row.querySelector('[aria-label="Change status"]');
      if (!(trigger instanceof HTMLElement)) throw new Error('status trigger missing');
      openRowMenu(row, 'Change status');
      trigger.click();
      const items = await waitForMenuItems();
      expect(items.length).toBeGreaterThan(0);
      expect(selected).toEqual([]);
    } finally {
      dispose();
      host.remove();
    }
  });
});
